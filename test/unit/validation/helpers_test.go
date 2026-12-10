package validation_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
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

type classificationRunResult struct {
	err        error
	output     string
	exitCode   int
	usageShown bool
}

func runClassification[T any](t *testing.T, app *conga.App[T]) classificationRunResult {
	t.Helper()

	var (
		buffer   bytes.Buffer
		exitCode = -1
	)

	app.Name("app").
		Stderr(&buffer).
		ExitFunc(func(code int) { exitCode = code })

	err := app.RunContext(t.Context())

	app.Exit(err)

	output := buffer.String()

	return classificationRunResult{
		err:        err,
		output:     output,
		exitCode:   exitCode,
		usageShown: strings.Contains(output, "\nUsage:\n"),
	}
}
