package codestyleinvalid

import (
	"context"
	"testing"

	"github.com/conga-sh/conga"
)

type testCLI struct {
	flag string
}

func (c *testCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

func bootstrapApp(cli *testCLI) *conga.App[testCLI] {
	cli.flag = "set"

	return conga.New(cli)
}

var assert struct {
	NoError func(*testing.T, error)
}

func TestCodeStyle_ReportedActs(t *testing.T) {
	t.Parallel()

	// A1 shape (multiline chain).
	err := conga.New[testCLI]().
		Name("app").Args([]string{"--flag", "v"}).RunContext(t.Context()) // want `^build the app in its own statement and call RunContext on the variable$`
	_ = err

	// A4 shape.
	err = bootstrapApp(&testCLI{}).Args([]string{"--a", "1", "pos"}).RunContext(t.Context()) // want `^build the app in its own statement and call RunContext on the variable$`
	_ = err

	// A6 shape.
	err = bootstrapApp(&testCLI{}).Name("app").Args([]string{}).RunContext(t.Context()) // want `^build the app in its own statement and call RunContext on the variable$`
	_ = err

	// Inside a t.Run closure in a Test... function.
	t.Run("subtest", func(t *testing.T) {
		t.Parallel()

		err := conga.New[testCLI]().Name("sub").Run() // want `^build the app in its own statement and call Run on the variable$`
		_ = err
	})

	// Passed directly to assertion.
	cli := &testCLI{}
	assert.NoError(t, bootstrapApp(cli).Args(nil).Run()) // want `^build the app in its own statement and call Run on the variable$`
}
