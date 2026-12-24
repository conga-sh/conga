package validation_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

func assertSchemaRejected(t *testing.T, err error, expected, note, hint string) {
	t.Helper()

	assert.Error(t, err)
	assert.Equal(t, expected, err.Error())
	assert.Equal(t, note, errlines.Note(err))
	assert.Equal(t, hint, errlines.Hint(err))
}

type noopRunner struct{}

func (*noopRunner) Run(_ context.Context, _ *conga.Session) error { return nil }

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	assert.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))

	return cfgPath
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

// rejection is what a rejected run must show: line 1, the origin, note and
// hint lines, whether the error is a usage error (with its command path), and
// the exit code.
type rejection struct {
	message     string
	from        string
	note        string
	hint        string
	usage       bool
	commandPath string
	exitCode    int
}

func assertRejection(t *testing.T, result classificationRunResult, want rejection) {
	t.Helper()

	assert.Error(t, result.err)
	assert.Equal(t, want.message, result.err.Error())

	if want.usage {
		usageErr := assertx.ErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, want.commandPath, usageErr.CommandPath())
	} else {
		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, "", want.commandPath)
	}

	if want.from != "" {
		assert.Equal(t, []string{want.from}, errlines.Origins(result.err))
	} else {
		assert.Zero(t, errlines.Origins(result.err))
	}

	assert.Equal(t, want.note, errlines.Note(result.err))
	assert.Equal(t, want.hint, errlines.Hint(result.err))
	assert.Equal(t, want.exitCode, result.exitCode)
	assert.False(t, result.usageShown)

	expectedOutput := "app: error: " + want.message + "\n"
	if want.from != "" {
		expectedOutput += "  from: " + want.from + "\n"
	}

	if want.note != "" {
		expectedOutput += "  note: " + want.note + "\n"
	}

	if want.hint != "" {
		expectedOutput += "  hint: " + want.hint + "\n"
	}

	assert.Equal(t, expectedOutput, result.output)
	assert.NotContains(t, result.output, "\nUsage:\n")
}
