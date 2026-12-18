package binding_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
)

func TestBinder_RepeatedCollectionFlags(t *testing.T) {
	t.Parallel()

	type repeatedCLI struct {
		noopRunner

		List   conga.OptionalFlag[[]string]          `name:"l"`
		Map    conga.OptionalFlag[map[string]string] `name:"m"`
		Scalar conga.OptionalFlag[string]            `name:"s" short:"s"`
	}

	t.Run("repeated slice flag appends across occurrences", func(t *testing.T) {
		t.Parallel()

		cli := new(repeatedCLI)
		app := conga.New(cli).Args([]string{
			"--l", "a",
			"--l=b",
			"--l", "c,d",
		})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"a", "b", "c", "d"}, cli.List.Get())
		assert.True(t, cli.List.IsSet())
		assert.True(t, cli.List.Changed())
		assert.Equal(t, conga.SourceCLI, cli.List.Source())
	})

	t.Run("repeated map flag merges with last key winning", func(t *testing.T) {
		t.Parallel()

		cli := new(repeatedCLI)
		app := conga.New(cli).Args([]string{
			"--m", "a=1",
			"--m", "a=2",
			"--m", "b=3",
		})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "2", "b": "3"}, cli.Map.Get())
		assert.True(t, cli.Map.IsSet())
		assert.True(t, cli.Map.Changed())
		assert.Equal(t, conga.SourceCLI, cli.Map.Source())
	})

	t.Run("repeated short scalar flag keeps last value", func(t *testing.T) {
		t.Parallel()

		cli := new(repeatedCLI)
		app := conga.New(cli).Args([]string{
			"-s", "a",
			"-s", "b",
		})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "b", cli.Scalar.Get())
		assert.True(t, cli.Scalar.IsSet())
		assert.True(t, cli.Scalar.Changed())
		assert.Equal(t, conga.SourceCLI, cli.Scalar.Source())
	})
}

// TestBinder_DashLedValuesAccepted covers attached dash-led flag values,
// dash-led slice elements, and dash-led positionals after "--".
// Separate "-n -" / "--namespace -" and "-n -5" / "--namespace -5" are already
// covered by TestMissingInputs_NegativeNumberAndLoneDashStillBind in
// test/unit/errors/missing_inputs_test.go.
func TestBinder_DashLedValuesAccepted(t *testing.T) {
	t.Parallel()

	type dashCLI struct {
		noopRunner

		Scalar conga.OptionalFlag[string]   `name:"s"     short:"s"`
		List   conga.OptionalFlag[[]string] `name:"l"`
		Arg    conga.OptionalArg[string]    `name:"[arg]"`
	}

	t.Run("long attached dash-led value", func(t *testing.T) {
		t.Parallel()

		cli := new(dashCLI)
		app := conga.New(cli).Args([]string{"--s=-x"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "-x", cli.Scalar.Get())
		assert.True(t, cli.Scalar.IsSet())
		assert.Equal(t, conga.SourceCLI, cli.Scalar.Source())
	})

	t.Run("short attached dash-led value", func(t *testing.T) {
		t.Parallel()

		cli := new(dashCLI)
		app := conga.New(cli).Args([]string{"-s-x"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "-x", cli.Scalar.Get())
		assert.True(t, cli.Scalar.IsSet())
		assert.Equal(t, conga.SourceCLI, cli.Scalar.Source())
	})

	t.Run("long attached dash-led slice elements", func(t *testing.T) {
		t.Parallel()

		cli := new(dashCLI)
		app := conga.New(cli).Args([]string{"--l=-a,-b"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"-a", "-b"}, cli.List.Get())
		assert.True(t, cli.List.IsSet())
		assert.Equal(t, conga.SourceCLI, cli.List.Source())
	})

	t.Run("positional dash-led argument after double dash", func(t *testing.T) {
		t.Parallel()

		cli := new(dashCLI)
		app := conga.New(cli).Args([]string{"--", "-x"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "-x", cli.Arg.Get())
		assert.True(t, cli.Arg.IsSet())
		assert.Equal(t, conga.SourceCLI, cli.Arg.Source())
	})
}
