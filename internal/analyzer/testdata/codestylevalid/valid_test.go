package codestylevalid

import (
	"context"
	"os/exec"
	"testing"

	"github.com/conga-sh/conga"
)

var assert struct {
	NoError func(*testing.T, error)
}

type fixtureCmd struct{}

func (c *fixtureCmd) Run(ctx context.Context, session *conga.Session) error {
	return conga.New[CLI]().Name("nested").Args(nil).RunContext(ctx)
}

func runPositional[T any](cli *T, args ...string) error {
	return conga.New(cli).Args(args).Run()
}

func TestCodeStyle_Quiet(t *testing.T) {
	t.Parallel()

	// Packed literal in _test.go is quiet for Rule 1.
	owner := stdinOwner{name: "test", targetType: nil, tags: "x"}
	_ = owner

	// Plain variable RunContext.
	app := conga.New[CLI]().Name("app").Args(nil)

	err := app.RunContext(t.Context())
	assert.NoError(t, err)

	// Plain variable Run inside assertion.
	app2 := conga.New[CLI]().Name("app2").Args(nil)
	assert.NoError(t, app2.Run())

	// Table-row closure is exempt.
	cases := []struct {
		name string
		run  func() error
	}{
		{name: "row", run: func() error { return conga.New[CLI]().Args(nil).RunContext(t.Context()) }},
	}
	_ = cases

	// Non-conga Run is quiet.
	_ = exec.CommandContext(t.Context(), "true").Run()

	// Helper call is quiet.
	_ = runPositional(&CLI{})
}
