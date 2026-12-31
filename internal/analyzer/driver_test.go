package analyzer_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

// TestDriverDiagnostics runs the shipped conga-lint binary the way the go
// tool does (dependencies load from export data unless an imported package
// outside the patterns uses conga, which reloads), mirroring the production
// invocation. analysistest type-checks every dependency from source and
// therefore cannot detect loading-mode regressions such as resolution silently
// failing under the analysis driver.
func TestDriverDiagnostics(t *testing.T) {
	t.Parallel()

	binary := filepath.Join(t.TempDir(), "conga-lint")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}

	buildCommand := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "github.com/conga-sh/conga/cmd/conga-lint")
	if output, err := buildCommand.CombinedOutput(); err != nil {
		t.Fatalf("building conga-lint: %v\n%s", err, output)
	}

	sepPattern := regexp.QuoteMeta(string(filepath.Separator))
	invalidFile := filepath.FromSlash("invalid/invalid.go")
	earlierFile := filepath.FromSlash("earlierdeclaration/earlierdeclaration.go")
	negatableFile := filepath.FromSlash("negatable/negatable.go")
	tagspecsFile := filepath.FromSlash("tagspecs/tagspecs.go")
	tagspecsBrokenFile := filepath.FromSlash("tagspecsbrokenapp/tagspecsbrokenapp.go")

	testCases := []struct {
		name        string
		arguments   []string
		wantExit    int
		wantMessage string
		wantExact   string
		// wantPattern is a regular expression the output must match, for
		// positions whose column depends on how the package was loaded.
		wantPattern string
	}{
		{name: "invalid fixture reports a hint on its own line", arguments: []string{"./invalid"}, wantExit: 3, wantMessage: invalidFile + ":13:6: struct MissingRunner: runner not implemented\n" + invalidFile + ":13:6: \thint: implement conga.Runner: Run(context.Context, *conga.Session) error\n"},
		{name: "invalid fixture reports value-receiver lifecycle hook", arguments: []string{"./invalid"}, wantExit: 3, wantMessage: invalidFile + ":1060:6: struct ValueReceiverLeaf: lifecycle hook Run must use a pointer receiver\n"},
		{name: "invalid fixture names the embedded type declaring a value-receiver hook", arguments: []string{"./invalid"}, wantExit: 3, wantMessage: invalidFile + ":1126:6: struct ValueMixinCommand: lifecycle hook Validate must use a pointer receiver\n" + invalidFile + ":1126:6: \tnote: declared on embedded ValueMixin\n"},
		{name: "invalid fixture reports a note before its hint", arguments: []string{"./invalid"}, wantExit: 3, wantMessage: invalidFile + ":40:2: struct CounterDefaultApp field Verbose: tag \"default\" is not supported on counter flags\n" + invalidFile + ":40:2: \tnote: counters count command-line occurrences starting at 0\n" + invalidFile + ":40:2: \thint: seed a base level with an env or config-file binding, or use OptionalFlag[int] for a numeric default\n"},
		{name: "invalid fixture reports throwaway roots", arguments: []string{"./invalid"}, wantExit: 3, wantMessage: "conga.New root instance is not referenced outside the app"},
		{name: "invalid fixture reports unknown tags by default", arguments: []string{"./invalid"}, wantExit: 3, wantMessage: "unknown struct tag"},
		{name: "filterable type without a predict import is matched", arguments: []string{"./enumtarget"}, wantExit: 3, wantMessage: `tag "enum" is not supported on enumtarget.FileFilter`},
		{name: "enum next to path rules is clean", arguments: []string{"./enumtargetclean"}, wantExit: 0},
		{name: "negatable tag on non-bool flag reports the runtime message", arguments: []string{"./negatable"}, wantExit: 3, wantMessage: negatableFile + ":24:2: struct NegatableNonBoolApp field Port: tag \"negatable\" is only valid on boolean flags, got int\n"},
		{name: "already declared note points at the earlier declaration", arguments: []string{"./earlierdeclaration"}, wantExit: 3, wantMessage: earlierFile + ":53:2: struct DashArgsApp field Second: duplicate DashArgs field\n" + earlierFile + ":52:2: \tnote: already declared by field First\n"},
		{name: "already declared note points at a cross-package ancestor", arguments: []string{"./shadowanchor"}, wantExit: 3, wantPattern: `shadowanchor` + sepPattern + `shadowanchor\.go:12:9: struct Child field Verbose: duplicate flag --verbose\nshadowlib` + sepPattern + `shadowlib\.go:14:\d+: \tnote: already declared by struct Root field Verbose on an ancestor command\n`},
		{name: "custom TagSpecs imported provider reports misspelling and hint", arguments: []string{"./tagspecs"}, wantExit: 3, wantMessage: tagspecsFile + ":77:2: struct MisspellApp field Imported: unknown struct tag \"patern\"\n" + tagspecsFile + ":77:2: \thint: did you mean \"pattern\"?\n"},
		{name: "custom TagSpecs loaded by file name reports misspelling and hint", arguments: []string{"./tagspecs/tagspecs.go"}, wantExit: 3, wantMessage: tagspecsFile + ":77:2: struct MisspellApp field Imported: unknown struct tag \"patern\"\n" + tagspecsFile + ":77:2: \thint: did you mean \"pattern\"?\n"},
		{name: "clean custom TagSpecs fixture is clean", arguments: []string{"./tagspecsclean"}, wantExit: 0},
		{name: "provider with broken test file still reports only importer finding", arguments: []string{"./tagspecsbrokenapp"}, wantExit: 3, wantExact: tagspecsBrokenFile + ":14:2: struct App field Route: unknown struct tag \"patern\"\n" + tagspecsBrokenFile + ":14:2: \thint: did you mean \"pattern\"?\n"},
		{name: "valid fixture is clean", arguments: []string{"./valid"}, wantExit: 0},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			command := exec.CommandContext(t.Context(), binary, testCase.arguments...)
			command.Dir = testdataDirectory(t)

			command.Env = append(os.Environ(), "GOWORK=off")

			output, err := command.CombinedOutput()

			exitCode := 0
			if exitError, hasExitError := errors.AsType[*exec.ExitError](err); hasExitError {
				exitCode = exitError.ExitCode()
			} else if err != nil {
				t.Fatalf("running conga-lint: %v\n%s", err, output)
			}

			if exitCode != testCase.wantExit {
				t.Fatalf("exit code = %d, want %d\n%s", exitCode, testCase.wantExit, output)
			}

			if testCase.wantMessage != "" && !strings.Contains(string(output), testCase.wantMessage) {
				t.Fatalf("output missing %q:\n%s", testCase.wantMessage, output)
			}

			if testCase.wantExact != "" {
				assert.Equal(t, testCase.wantExact, string(output))
			}

			if testCase.wantPattern != "" {
				assertx.MatchesRegexp(t, string(output), testCase.wantPattern)
			}
		})
	}

	t.Run("go vet -vettool passes TagSpecs facts across packages", func(t *testing.T) {
		t.Parallel()

		command := exec.CommandContext(t.Context(), "go", "vet", "-vettool="+binary, "./tagspecs")
		command.Dir = testdataDirectory(t)

		command.Env = append(os.Environ(), "GOWORK=off")

		output, err := command.CombinedOutput()
		if exitError, hasExitError := errors.AsType[*exec.ExitError](err); !hasExitError || exitError.ExitCode() == 0 {
			t.Fatalf("expected non-zero vet exit, got err=%v\n%s", err, output)
		}

		assert.Contains(t, string(output), tagspecsFile+":77:2: struct MisspellApp field Imported: unknown struct tag \"patern\"\n"+tagspecsFile+":77:2: \thint: did you mean \"pattern\"?\n")
	})

	t.Run("clean and allow TagSpecs fixture apps run", func(t *testing.T) {
		t.Parallel()

		command := exec.CommandContext(t.Context(), "go", "test", "./tagspecsclean", "./tagspecsallow")
		command.Dir = testdataDirectory(t)

		command.Env = append(os.Environ(), "GOWORK=off")

		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("fixture tests failed: %v\n%s", err, output)
		}
	})
}

// testdataDirectory resolves the testdata module directory for the analysis
// driver subprocess.
func testdataDirectory(t *testing.T) string {
	t.Helper()

	directory, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatalf("resolving testdata directory: %v", err)
	}

	return directory
}

func TestStyleToolDiagnostics(t *testing.T) {
	t.Parallel()

	binDir := t.TempDir()
	buildCmd := exec.CommandContext(t.Context(), "go", "build", "-o", binDir+string(filepath.Separator), "./cmd/conga-lint", "./internal/cmd/...")
	buildCmd.Dir = filepath.Join("..", "..")

	output, err := buildCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("building lint tools: %v\n%s", err, output)
	}

	testdataDir := testdataDirectory(t)

	runTool := func(t *testing.T, name string, args ...string) (int, string, string) {
		t.Helper()

		var stdoutBuffer, stderrBuffer bytes.Buffer

		cmd := exec.CommandContext(t.Context(), filepath.Join(binDir, name), args...)
		cmd.Dir = testdataDir

		cmd.Env = append(os.Environ(), "GOWORK=off")
		cmd.Stdout = &stdoutBuffer
		cmd.Stderr = &stderrBuffer

		runErr := cmd.Run()

		exitCode := 0
		if exitError, hasExitError := errors.AsType[*exec.ExitError](runErr); hasExitError {
			exitCode = exitError.ExitCode()
		} else if runErr != nil {
			t.Fatalf("running %s: %v\n%s", name, runErr, stderrBuffer.String())
		}

		return exitCode, stdoutBuffer.String(), stderrBuffer.String()
	}

	t.Run("style tool reports style violations", func(t *testing.T) {
		t.Parallel()

		exitCode, _, stderr := runTool(t, "conga-lint-internal-style", "./codestyleinvalid")

		assert.Equal(t, 3, exitCode)
		assert.Contains(t, stderr, "put one field per line")
	})

	t.Run("builder-order tool reports order violations", func(t *testing.T) {
		t.Parallel()

		exitCode, _, stderr := runTool(t, "conga-lint-internal-builder-order", "./builderorderinvalid")

		assert.Equal(t, 3, exitCode)
		assert.Contains(t, stderr, "builder call order violation")
	})

	t.Run("conga-lint skips style and builder-order fixtures", func(t *testing.T) {
		t.Parallel()

		exitCode, stdout, stderr := runTool(t, "conga-lint", "./codestyleinvalid", "./builderorderinvalid")

		assert.Equal(t, 0, exitCode)
		assert.Equal(t, "", stdout)
		assert.Equal(t, "", stderr)
	})
}
