package lifecycle_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
)

type noopRunner struct{}

func (*noopRunner) Run(_ context.Context, _ *conga.Session) error { return nil }

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	assert.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))

	return cfgPath
}

func assertUsageError(t *testing.T, err error) *conga.UsageError {
	t.Helper()

	assert.Error(t, err)

	usage, ok := errors.AsType[*conga.UsageError](err)
	assert.True(t, ok, "expected a *conga.UsageError, got %T: %v", err, err)

	return usage
}

func assertNotUsageError(t *testing.T, err error) {
	t.Helper()

	assert.Error(t, err)

	_, ok := errors.AsType[*conga.UsageError](err)
	assert.False(t, ok, "expected no *conga.UsageError, got %T: %v", err, err)
}

type SimpleAppCLI struct {
	noopRunner

	CacheEnabled conga.OptionalFlag[bool]  `default:"true" name:"cache" negatable:"true"`
	Port         conga.OptionalFlag[int]   `default:"8080" short:"p"`
	TagList      conga.OptionalFlag[[]int] `name:"tag"     short:"t"`
}

type DeprecatedAppWithSubCLI struct {
	noopRunner

	Deploy conga.Command[DeprecatedDeployCmd] `summary:"Deploy command"`
}

type DeprecatedDeployCmd struct {
	noopRunner
}
