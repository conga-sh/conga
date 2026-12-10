package binding_test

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

type documentBootstrapper struct {
	doc         *conga.ConfigDocument
	err         error
	onBootstrap func(handle *conga.Bootstrap) error
}

func (c *documentBootstrapper) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	if c.onBootstrap != nil {
		return c.onBootstrap(handle)
	}

	if c.err != nil {
		return c.err
	}

	if c.doc != nil {
		handle.SetConfig(c.doc)
	}

	return nil
}

type documentMapCLI struct {
	noopRunner
	documentBootstrapper

	Headers conga.OptionalFlag[map[string]string]
}

func documentWith(entries ...func(document *conga.ConfigDocument)) *conga.ConfigDocument {
	document := &conga.ConfigDocument{}
	for _, entry := range entries {
		entry(document)
	}

	return document
}

func bootstrapApp[T any](cli *T) *conga.App[T] {
	_ = cli

	return conga.New(cli)
}

type SubcommandChildCLI struct {
	Action conga.OptionalFlag[string] `name:"action"`
}

func (s *SubcommandChildCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}
