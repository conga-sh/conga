//go:build sizetest

package size_test

import (
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/conga-sh/conga/internal/assertx"
)

// initTaskHeaderSize is the size of a runtime initTask with no init functions.
const initTaskHeaderSize = 8

// optInInitGuardPackages lists the packages that must stay free of package-level
// code that runs at startup. For opt-in subsystems, a dynamic initializer emits
// an `..inittask` larger than initTaskHeaderSize that keeps the package (and
// its subsystem) linked even when the feature is disabled, and the always-linked
// leaves (internal/builderx, internal/errlines, internal/intx,
// internal/jsonwire) would run their initializers on every startup.
// Cross-package and shared error sentinels live in the always-linked
// internal/sentinel leaf (on Go 1.27 a local errors.New compiles statically,
// while cross-package re-exports do not). The guard measures each package's
// compiled `..inittask` record size with go tool nm -size.
//
//nolint:gochecknoglobals // static package policy list shared by the guard subtests
var optInInitGuardPackages = []string{
	"decoder",
	"decoder/hcl",
	"decoder/json",
	"decoder/toml",
	"decoder/yaml",
	"encoded",
	"internal/builderx",
	"internal/completion",
	"internal/completion/bash",
	"internal/completion/elvish",
	"internal/completion/export",
	"internal/completion/fish",
	"internal/completion/lex",
	"internal/completion/nushell",
	"internal/completion/powershell",
	"internal/completion/wire",
	"internal/completion/zsh",
	"internal/configdata",
	"internal/configengine",
	"internal/dotenv",
	"internal/envx",
	"internal/errlines",
	"internal/filex",
	"internal/intx",
	"internal/jsonwire",
	"internal/signals",
	"internal/style",
	"internal/why",
	"network",
	"predict",
	"system",
	"timezone",
	"uri",
}

func TestOptInPackages_HaveNoDynamicInitializers(t *testing.T) {
	t.Parallel()

	for _, packagePath := range optInInitGuardPackages {
		t.Run(packagePath, func(t *testing.T) {
			t.Parallel()

			size := initTaskSize(t, "github.com/conga-sh/conga/"+packagePath)

			assertx.LessOrEqual(
				t,
				size,
				initTaskHeaderSize,
				"package %s has ..inittask size %d (above %d): a package-level variable or func init() needs startup code; run with GODEBUG=inittrace=1 to inspect it",
				packagePath,
				size,
				initTaskHeaderSize,
			)
		})
	}
}

func TestInitTaskSize(t *testing.T) {
	t.Parallel()

	t.Run("reexported sentinel requires startup code", func(t *testing.T) {
		t.Parallel()

		size := initTaskSize(t, "./testdata/initdynamic")

		assertx.Greater(t, size, initTaskHeaderSize, "initdynamic must have an ..inittask larger than the empty header")
	})

	t.Run("function-scoped sentinel needs no startup code", func(t *testing.T) {
		t.Parallel()

		size := initTaskSize(t, "./testdata/initstatic")

		assertx.LessOrEqual(t, size, initTaskHeaderSize, "initstatic must not have an ..inittask larger than the empty header")
	})
}

// packageArchivePath returns the compiled archive path for packagePattern,
// failing the test if go list exits non-zero or prints an empty path.
func packageArchivePath(t *testing.T, packagePattern string) string {
	t.Helper()

	listCommand := exec.CommandContext(t.Context(), "go", "list", "-export", "-f", "{{.Export}}", packagePattern)

	output, err := listCommand.Output()
	if err != nil {
		t.Fatalf("go list -export %s failed: %v\nStderr: %s", packagePattern, err, commandStderr(err))
	}

	archivePath := strings.TrimSpace(string(output))
	if archivePath == "" {
		t.Fatalf("go list -export %s returned an empty archive path", packagePattern)
	}

	return archivePath
}

// initTaskSize returns the size of the inittask record in the compiled package at
// packagePattern, or 0 when the package has none.
func initTaskSize(t *testing.T, packagePattern string) int {
	t.Helper()

	archivePath := packageArchivePath(t, packagePattern)
	nmCommand := exec.CommandContext(t.Context(), "go", "tool", "nm", "-size", archivePath)

	output, err := nmCommand.Output()
	if err != nil {
		t.Fatalf("go tool nm -size %s failed: %v\nStderr: %s", archivePath, err, commandStderr(err))
	}

	for line := range strings.Lines(string(output)) {
		fields := strings.Fields(line)
		if len(fields) == 4 && fields[2] != "U" && strings.HasSuffix(fields[3], "..inittask") {
			size, err := strconv.Atoi(fields[1])
			if err != nil {
				t.Fatalf("parse ..inittask size %q for %s: %v", fields[1], packagePattern, err)
			}

			return size
		}
	}

	return 0
}

func commandStderr(err error) string {
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return string(exitErr.Stderr)
	}

	return ""
}
