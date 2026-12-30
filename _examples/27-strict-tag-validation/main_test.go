package main

import (
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/rogpeppe/go-internal/testscript"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/_examples/internal/testutil"
	"github.com/conga-sh/conga/internal/assertx"
)

func TestMain(m *testing.M) {
	testutil.Main(m, map[string]func(){
		"strict-tag-validation": main,
	})
}

func TestScripts(t *testing.T) {
	t.Parallel()
	testscript.Run(t, testscript.Params{
		Dir: "testdata",
	})
}

func TestMisspelledTagIsRejected(t *testing.T) {
	t.Parallel()

	type contactCLI struct {
		CLI

		Phone conga.OptionalFlag[string] `help:"Contact phone" validte:"required"`
	}

	app := conga.New[contactCLI]().
		AllowTags("db", "validate").
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `struct contactCLI field Phone: unknown struct tag "validte"`, err.Error())
	assert.Equal(t, 1, app.ExitCode(err))
	assertx.NotErrorAs[*conga.UsageError](t, err)

	diagnostic := conga.DiagnosticOf(err)
	assert.Zero(t, diagnostic.Origins())
	assert.Equal(t, "", diagnostic.Note())
	assert.Equal(t, `did you mean "validate"?`, diagnostic.Hint())
}
