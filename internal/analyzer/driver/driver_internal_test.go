package driver

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"

	"github.com/conga-sh/conga/internal/assertx"
)

func TestIsVetInvocation(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		arguments []string
		want      bool
	}{
		{name: "single cfg file", arguments: []string{"vet.cfg"}, want: true},
		{name: "single package pattern", arguments: []string{"./valid"}, want: false},
		{name: "flag and cfg file", arguments: []string{"-test=false", "vet.cfg"}, want: false},
		{name: "empty arguments", arguments: nil, want: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.want, isVetInvocation(testCase.arguments))
		})
	}
}

func TestNeedFacts(t *testing.T) {
	t.Parallel()

	leaf := &analysis.Analyzer{Name: "leaf", Doc: "no facts"}
	factLeaf := &analysis.Analyzer{Name: "factleaf", Doc: "exports facts", FactTypes: []analysis.Fact{(*stubSourceFact)(nil)}}
	requiresFact := &analysis.Analyzer{Name: "reqfact", Doc: "requires facts", Requires: []*analysis.Analyzer{factLeaf}}
	requiresPlain := &analysis.Analyzer{Name: "reqplain", Doc: "requires plain", Requires: []*analysis.Analyzer{leaf}}

	testCases := []struct {
		name      string
		analyzers []*analysis.Analyzer
		want      bool
	}{
		{name: "no facts", analyzers: []*analysis.Analyzer{leaf}, want: false},
		{name: "requires analyzer without facts", analyzers: []*analysis.Analyzer{requiresPlain}, want: false},
		{name: "direct fact type", analyzers: []*analysis.Analyzer{factLeaf}, want: true},
		{name: "required analyzer has fact type", analyzers: []*analysis.Analyzer{requiresFact}, want: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.want, needFacts(testCase.analyzers))
		})
	}
}

func TestRelativePath_FileBelowDirectory(t *testing.T) {
	t.Parallel()

	relative := relativePath(filepath.FromSlash("/work/app"), filepath.FromSlash("/work/app/cmd/main.go"))

	assert.Equal(t, filepath.FromSlash("cmd/main.go"), relative)
}

func TestRelativePath_FileOutsideDirectory(t *testing.T) {
	t.Parallel()

	relative := relativePath(filepath.FromSlash("/work/app"), filepath.FromSlash("/work/other/main.go"))

	assert.Equal(t, filepath.FromSlash("/work/other/main.go"), relative)
}

func TestRelativePath_SiblingSharingNamePrefix(t *testing.T) {
	t.Parallel()

	relative := relativePath(filepath.FromSlash("/work/app"), filepath.FromSlash("/work/application/main.go"))

	assert.Equal(t, filepath.FromSlash("/work/application/main.go"), relative)
}

func TestRelativePath_ParentDirectory(t *testing.T) {
	t.Parallel()

	relative := relativePath(filepath.FromSlash("/work/app"), filepath.FromSlash("/work"))

	assert.Equal(t, filepath.FromSlash("/work"), relative)
}

func TestRunRelative_DiagnosticBeforeCleanPackage(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	cwd, err := os.Getwd()
	assert.NoError(t, err)

	condFile := relativePath(cwd, filepath.Join(cwd, "..", "..", "cond", "cond.go"))
	want := condFile + ":18:1: cond diagnostic\n"

	onlyCond := &analysis.Analyzer{
		Name: "onlycond",
		Doc:  "reports a diagnostic only on internal/cond",
		Run: func(pass *analysis.Pass) (any, error) {
			if pass.Pkg.Name() == "cond" && len(pass.Files) > 0 {
				pass.Reportf(pass.Files[0].Package, "cond diagnostic")
			}

			return nil, nil //nolint:nilnil // the analysis driver contract expects a nil result on success
		},
	}

	exitCode, handled := runRelative(onlyCond, []string{
		"-test=false",
		"github.com/conga-sh/conga/internal/cond",
		"github.com/conga-sh/conga/internal/sentinel",
	}, &buffer)

	assert.True(t, handled)
	assert.Equal(t, exitDiagnostics, exitCode)
	assert.Equal(t, want, buffer.String())
}

func TestAnalyzePatterns_ActionErrorReturnsExitFailure(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	cwd, err := os.Getwd()
	assert.NoError(t, err)

	boom := errors.New("boom")
	failing := &analysis.Analyzer{
		Name: "failing",
		Doc:  "always returns an error",
		Run: func(_ *analysis.Pass) (any, error) {
			return nil, boom
		},
	}

	exitCode := analyzePatterns(failing, []string{"github.com/conga-sh/conga/internal/cond"}, false, cwd, &buffer)

	assert.Equal(t, exitFailure, exitCode)
	assert.Equal(t, "failing: boom\n", buffer.String())
}

func TestAnalyzePatterns_NoPackagesReturnsExitFailure(t *testing.T) {
	t.Parallel()

	cwd, err := os.Getwd()
	assert.NoError(t, err)

	var buffer bytes.Buffer

	pattern := "github.com/conga-sh/conga/internal/analyzer/no-such-pkg/..."

	exitCode := analyzePatterns(newStubAnalyzer(), []string{pattern}, false, cwd, &buffer)

	assert.Equal(t, exitFailure, exitCode)
	assert.Equal(t, "stub: "+pattern+" matched no packages\n", buffer.String())
}

func TestRunRelative_PrintsRelatedInformation(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	cwd, err := os.Getwd()
	assert.NoError(t, err)

	filePath := relativePath(cwd, filepath.Join(cwd, "..", "..", "cond", "cond.go"))
	position := filePath + ":18:1: "
	want := position + "stub diagnostic\n" + position + "\tstub related note\n"

	exitCode, handled := runRelative(newStubAnalyzer(), []string{"-test=false", "github.com/conga-sh/conga/internal/cond"}, &buffer)

	assert.True(t, handled)
	assert.Equal(t, 3, exitCode)
	assert.Equal(t, want, buffer.String())
}

// newStubAnalyzer returns an analyzer reporting one diagnostic, with one
// related note, at the first file of every package it runs on.
func newStubAnalyzer() *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "stub",
		Doc:  "reports one diagnostic with related information per package",
		Run: func(pass *analysis.Pass) (any, error) {
			if len(pass.Files) == 0 {
				return nil, nil
			}

			position := pass.Files[0].Package
			pass.Report(analysis.Diagnostic{
				Pos:     position,
				Message: "stub diagnostic",
				Related: []analysis.RelatedInformation{{Pos: position, Message: "stub related note"}},
			})

			return nil, nil
		},
	}
}

type stubSourceFact struct{}

func (*stubSourceFact) AFact() {}

// newFactStubAnalyzer requires a fact-exporting prerequisite analyzer that
// reports which packages loaded from source (Syntax non-empty).
func newFactStubAnalyzer(reportDependencySource bool) *analysis.Analyzer {
	sourceFact := &analysis.Analyzer{
		Name:      "stubsource",
		Doc:       "exports a fact when a package has syntax",
		FactTypes: []analysis.Fact{(*stubSourceFact)(nil)},
		Run: func(pass *analysis.Pass) (any, error) {
			if len(pass.Files) > 0 {
				pass.ExportPackageFact(&stubSourceFact{})
			}

			imported := make(map[string]bool)
			for _, packageFact := range pass.AllPackageFacts() {
				imported[packageFact.Package.Path()] = true
			}

			return imported, nil
		},
		ResultType: reflect.TypeFor[map[string]bool](),
	}

	return &analysis.Analyzer{
		Name:     "factstub",
		Doc:      "reports when an imported package delivered a source fact",
		Requires: []*analysis.Analyzer{sourceFact},
		Run: func(pass *analysis.Pass) (any, error) {
			if !reportDependencySource || len(pass.Files) == 0 {
				return nil, nil
			}

			sourcePackages, _ := pass.ResultOf[sourceFact].(map[string]bool)
			for _, imported := range pass.Pkg.Imports() {
				if imported.Path() == congaPackagePath {
					continue
				}

				if sourcePackages[imported.Path()] {
					pass.Reportf(pass.Files[0].Package, "loaded %s from source", imported.Path())
				}
			}

			return nil, nil
		},
	}
}

// TestAnalyzePatterns_ReloadBehaviorSequential exercises reloadWithCongaImports
// and analyzePatterns in-process using t.Chdir against the analyzer testdata
// module and a temporary broken module.
func TestAnalyzePatterns_ReloadBehaviorSequential(t *testing.T) {
	t.Setenv("GOWORK", "off")

	testdataDir, err := filepath.Abs(filepath.Join("..", "testdata"))
	assert.NoError(t, err)

	t.Run("no reload when no imported package outside patterns uses conga", func(t *testing.T) {
		t.Chdir(testdataDir)

		config := &packages.Config{
			Mode:  packages.LoadSyntax | packages.NeedModule,
			Tests: false,
		}

		initial, loadErr := packages.Load(config, "./valid")
		assert.NoError(t, loadErr)

		reloaded, reloadErr := reloadWithCongaImports(config, []string{"./valid"}, initial)
		assert.NoError(t, reloadErr)
		assert.Zero(t, reloaded)
	})

	t.Run("reloads imported conga provider and delivers fact", func(t *testing.T) {
		t.Chdir(testdataDir)

		var buffer bytes.Buffer

		exitCode := analyzePatterns(newFactStubAnalyzer(true), []string{"./tagspecs"}, false, testdataDir, &buffer)

		assert.Equal(t, exitDiagnostics, exitCode)
		assert.Equal(t, filepath.Join("tagspecs", "tagspecs.go")+":3:1: loaded congalint.test/fixtures/tagspecslib from source\n", buffer.String())
	})

	t.Run("reloaded clean run exits zero", func(t *testing.T) {
		t.Chdir(testdataDir)

		var buffer bytes.Buffer

		exitCode := analyzePatterns(newFactStubAnalyzer(false), []string{"./tagspecs"}, false, testdataDir, &buffer)

		assert.Zero(t, exitCode)
		assert.Equal(t, "", buffer.String())
	})

	t.Run("first-load package error skips reload", func(t *testing.T) {
		tempDir := t.TempDir()
		repoRoot, absErr := filepath.Abs(filepath.Join("..", "..", ".."))
		assert.NoError(t, absErr)

		repoGoMod, readErr := os.ReadFile(filepath.Join(repoRoot, "go.mod"))
		assert.NoError(t, readErr)

		var xSysRequire string

		for line := range strings.Lines(string(repoGoMod)) {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "golang.org/x/sys ") {
				xSysRequire = trimmed + " // indirect\n"

				break
			}
		}

		assert.NotZero(t, xSysRequire)

		goMod := "module example.com/brokendep\n\ngo 1.27\n\nrequire (\n\tgithub.com/conga-sh/conga v0.0.0\n\t" + xSysRequire + ")\n\nreplace github.com/conga-sh/conga => " + repoRoot + "\n"
		assert.NoError(t, os.WriteFile(filepath.Join(tempDir, "go.mod"), []byte(goMod), 0o600))

		repoGoSum, readSumErr := os.ReadFile(filepath.Join(repoRoot, "go.sum"))
		assert.NoError(t, readSumErr)
		assert.NoError(t, os.WriteFile(filepath.Join(tempDir, "go.sum"), repoGoSum, 0o600))
		assert.NoError(t, os.MkdirAll(filepath.Join(tempDir, "provider"), 0o750))
		assert.NoError(t, os.MkdirAll(filepath.Join(tempDir, "app"), 0o750))

		providerSource := "package provider\n\nimport _ \"github.com/conga-sh/conga\"\n\nvar Broken int = \"not-an-int\"\n"
		appSource := "package app\n\nimport _ \"example.com/brokendep/provider\"\n"

		assert.NoError(t, os.WriteFile(filepath.Join(tempDir, "provider", "provider.go"), []byte(providerSource), 0o600))
		assert.NoError(t, os.WriteFile(filepath.Join(tempDir, "app", "app.go"), []byte(appSource), 0o600))

		t.Chdir(tempDir)
		t.Setenv("GOWORK", "off")

		// Redirect os.Stderr so PrintErrors output can be checked for duplicate printing.
		originalStderr := os.Stderr
		reader, writer, pipeErr := os.Pipe()
		assert.NoError(t, pipeErr)

		os.Stderr = writer
		defer func() { os.Stderr = originalStderr }()

		var buffer bytes.Buffer

		exitCode := analyzePatterns(newFactStubAnalyzer(false), []string{"./app"}, false, tempDir, &buffer)

		_ = writer.Close()
		os.Stderr = originalStderr

		var stderrBuffer bytes.Buffer

		_, _ = stderrBuffer.ReadFrom(reader)
		_ = reader.Close()

		stderrOutput := stderrBuffer.String()
		lines := strings.Split(strings.TrimSpace(stderrOutput), "\n")

		providerFile := filepath.Join("provider", "provider.go")

		assert.Equal(t, exitFailure, exitCode)
		assertx.Len(t, lines, 3)
		assert.Equal(t, "-: # example.com/brokendep/provider", lines[0])
		assert.Contains(t, lines[1], providerFile+`:5:18: cannot use "not-an-int"`)
		assert.Contains(t, lines[2], providerFile+`:5:18: cannot use "not-an-int"`)
		assert.Equal(t, 1, strings.Count(stderrOutput, "# example.com/brokendep/provider"))
	})
}
