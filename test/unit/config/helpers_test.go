package config_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

type noopRunner struct{}

func (*noopRunner) Run(_ context.Context, _ *conga.Session) error { return nil }

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	assert.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))

	return cfgPath
}

// skipIfFileModesBypassed skips a test whose chmod-based permission setup does
// not take effect: a root or container run can read path despite its mode
// bits.
func skipIfFileModesBypassed(t *testing.T, path string) {
	t.Helper()

	file, err := os.Open(path)
	if err == nil {
		_ = file.Close()

		t.Skip("running with privileges that bypass file modes")
	}
}

func assertUsageError(t *testing.T, err error) *conga.UsageError {
	t.Helper()

	assert.Error(t, err)

	usage := assertx.ErrorAs[*conga.UsageError](t, err, "expected a *conga.UsageError, got %T: %v", err, err)

	return usage
}

func assertNotUsageError(t *testing.T, err error) {
	t.Helper()

	assert.Error(t, err)

	assertx.NotErrorAs[*conga.UsageError](t, err, "expected no *conga.UsageError, got %T: %v", err, err)
}

func assertCollectionExit1(t *testing.T, err error, message, origin string) {
	t.Helper()

	assert.EqualError(t, err, message)
	assertNotUsageError(t, err)
	assert.Equal(t, 1, conga.New[struct{}]().ExitCode(err))
	assert.Equal(t, []string{origin}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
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

type level int

func parseLevel(text string) (level, error) {
	switch text {
	case "debug":
		return 0, nil
	case "info":
		return 1, nil
	default:
		return 0, fmt.Errorf("unknown level %q", text)
	}
}
