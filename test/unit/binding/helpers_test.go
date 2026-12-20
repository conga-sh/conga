package binding_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
)

func writeConfigFixture(t *testing.T, name string, content []byte) string {
	t.Helper()

	cfgPath := filepath.Join(t.TempDir(), name)
	assert.NoError(t, os.WriteFile(cfgPath, content, 0o600))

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

type SubcommandChildCLI struct {
	Action conga.OptionalFlag[string] `name:"action"`
}

func (s *SubcommandChildCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}
