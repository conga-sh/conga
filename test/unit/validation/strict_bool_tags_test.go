package validation_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
)

type hiddenTypoFlagCLI struct {
	noopRunner

	Debug conga.OptionalFlag[bool] `help:"Debug" hidden:"yes"`
}

type hiddenTypoSubcommandCLI struct {
	Debug conga.Command[noopRunner] `hidden:"yes"`
}

type hiddenTypoBuiltinCLI struct {
	noopRunner

	Help conga.HelpCommand `hidden:"yes"`
}

type hiddenTypoConfigFileCLI struct {
	noopRunner

	Config conga.ConfigFile `help:"Config file" hidden:"yes"`
}

type negatableTypoCLI struct {
	noopRunner

	Color conga.OptionalFlag[bool] `help:"Color" negatable:"ture"`
}

type bootstrapTypoFlagCLI struct {
	noopRunner

	Dir conga.OptionalFlag[string] `bootstrap:"yes" help:"Directory"`
}

func (*bootstrapTypoFlagCLI) Bootstrap(context.Context, *conga.Bootstrap) error { return nil }

type bootstrapTypoArgCLI struct {
	noopRunner

	Dir conga.OptionalArg[string] `bootstrap:"yes" help:"Directory"`
}

func (*bootstrapTypoArgCLI) Bootstrap(context.Context, *conga.Bootstrap) error { return nil }

func TestSchema_StrictBoolTagRejectsTypos(t *testing.T) {
	t.Parallel()

	t.Run("hidden on a flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[hiddenTypoFlagCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct hiddenTypoFlagCLI field Debug: tag "hidden" expects "true" or "false", got "yes"`, "", "")
	})

	t.Run("hidden on a subcommand", func(t *testing.T) {
		t.Parallel()

		app := conga.New[hiddenTypoSubcommandCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct hiddenTypoSubcommandCLI field Debug: tag "hidden" expects "true" or "false", got "yes"`, "", "")
	})

	t.Run("hidden on a built-in command", func(t *testing.T) {
		t.Parallel()

		app := conga.New[hiddenTypoBuiltinCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct hiddenTypoBuiltinCLI field Help: tag "hidden" expects "true" or "false", got "yes"`, "", "")
	})

	t.Run("hidden on a ConfigFile", func(t *testing.T) {
		t.Parallel()

		app := conga.New[hiddenTypoConfigFileCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct hiddenTypoConfigFileCLI field Config: tag "hidden" expects "true" or "false", got "yes"`, "", "")
	})

	t.Run("negatable on a bool flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[negatableTypoCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct negatableTypoCLI field Color: tag "negatable" expects "true" or "false", got "ture"`, "", "")
	})

	t.Run("bootstrap on a flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[bootstrapTypoFlagCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct bootstrapTypoFlagCLI field Dir: tag "bootstrap" expects "true" or "false", got "yes"`, "", "")
	})

	t.Run("bootstrap on a positional argument", func(t *testing.T) {
		t.Parallel()

		app := conga.New[bootstrapTypoArgCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct bootstrapTypoArgCLI field Dir: tag "bootstrap" expects "true" or "false", got "yes"`, "", "")
	})
}

type hiddenValuesCLI struct {
	noopRunner

	Bare     conga.OptionalFlag[bool] `help:"Bare"     hidden:""`
	True     conga.OptionalFlag[bool] `help:"True"     hidden:"true"`
	False    conga.OptionalFlag[bool] `help:"False"    hidden:"false"`
	Untagged conga.OptionalFlag[bool] `help:"Untagged"`
}

type negatableValuesCLI struct {
	noopRunner

	Bare  conga.OptionalFlag[bool] `help:"Bare"  negatable:""`
	True  conga.OptionalFlag[bool] `help:"True"  negatable:"true"`
	False conga.OptionalFlag[bool] `help:"False" negatable:"false"`
}

type bootstrapFalseCLI struct {
	noopRunner

	Dir conga.OptionalFlag[string] `bootstrap:"false" help:"Directory"`
}

func TestSchema_StrictBoolTagValues(t *testing.T) {
	t.Parallel()

	t.Run("hidden accepts bare, true, and false", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[hiddenValuesCLI]().
			Name("tool").
			Stdout(&buffer).
			Args([]string{"--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t,
			"Usage:\n"+
				"  tool [flags]\n\n"+
				"Flags:\n"+
				"      --false     False\n"+
				"      --untagged  Untagged\n"+
				"      --help      Show help\n"+
				"      --version   Show version\n",
			buffer.String(),
		)
		assert.NotContains(t, buffer.String(), "--bare")
		assert.NotContains(t, buffer.String(), "--true")
	})

	t.Run("negatable accepts bare and true", func(t *testing.T) {
		t.Parallel()

		cli := new(negatableValuesCLI)
		app := conga.New(cli).
			Args([]string{"--no-bare", "--no-true"})

		err := app.Run()

		assert.NoError(t, err)
		assert.False(t, cli.Bare.Get())
		assert.True(t, cli.Bare.IsSet())
		assert.False(t, cli.True.Get())
		assert.True(t, cli.True.IsSet())
	})

	t.Run("negatable false adds no --no- form", func(t *testing.T) {
		t.Parallel()

		app := conga.New[negatableValuesCLI]().
			Args([]string{"--no-false"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown flag "--no-false"`, err.Error())
	})

	t.Run("bootstrap false needs no Bootstrapper", func(t *testing.T) {
		t.Parallel()

		cli := new(bootstrapFalseCLI)
		app := conga.New(cli).
			Args([]string{"--dir", "x"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "x", cli.Dir.Get())
	})
}

type hiddenOnArgCLI struct {
	noopRunner

	Target conga.OptionalArg[string] `help:"Target" hidden:"yes"`
}

type negatableOnConfigFileCLI struct {
	noopRunner

	Config conga.ConfigFile `help:"Config file" negatable:"yes"`
}

type bootstrapOnSubcommandCLI struct {
	Sub conga.Command[noopRunner] `bootstrap:"yes"`
}

func (*bootstrapOnSubcommandCLI) Bootstrap(context.Context, *conga.Bootstrap) error { return nil }

type bootstrapTypoDashArgsCLI struct {
	noopRunner

	Rest conga.DashArgs `bootstrap:"yes"`
}

func (*bootstrapTypoDashArgsCLI) Bootstrap(context.Context, *conga.Bootstrap) error { return nil }

type bootstrapTypoRawArgsCLI struct {
	noopRunner

	Rest conga.RawArgs `bootstrap:"yes"`
}

func (*bootstrapTypoRawArgsCLI) Bootstrap(context.Context, *conga.Bootstrap) error { return nil }

func TestSchema_StrictBoolTagPlacementAndCollectors(t *testing.T) {
	t.Parallel()

	t.Run("hidden typo on a positional argument names the placement", func(t *testing.T) {
		t.Parallel()

		app := conga.New[hiddenOnArgCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct hiddenOnArgCLI field Target: tag "hidden" is invalid on positional argument`, `tag "hidden" is only valid on flags, subcommands, built-in commands, and config file flags`, "")
	})

	t.Run("negatable typo on a ConfigFile names the placement", func(t *testing.T) {
		t.Parallel()

		app := conga.New[negatableOnConfigFileCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct negatableOnConfigFileCLI field Config: tag "negatable" is invalid on config file flag`, `tag "negatable" is only valid on flags`, "")
	})

	t.Run("bootstrap typo on a subcommand names the placement", func(t *testing.T) {
		t.Parallel()

		app := conga.New[bootstrapOnSubcommandCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct bootstrapOnSubcommandCLI field Sub: tag "bootstrap" is invalid on subcommand`, `tag "bootstrap" is only valid on flags, positional arguments, and trailing-argument collectors`, "")
	})

	t.Run("bootstrap typo on DashArgs", func(t *testing.T) {
		t.Parallel()

		app := conga.New[bootstrapTypoDashArgsCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct bootstrapTypoDashArgsCLI field Rest: tag "bootstrap" expects "true" or "false", got "yes"`, "", "")
	})

	t.Run("bootstrap typo on RawArgs", func(t *testing.T) {
		t.Parallel()

		app := conga.New[bootstrapTypoRawArgsCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct bootstrapTypoRawArgsCLI field Rest: tag "bootstrap" expects "true" or "false", got "yes"`, "", "")
	})
}

type allowedHiddenOnArgCLI struct {
	noopRunner

	Target conga.OptionalArg[string] `help:"Target" hidden:"yes"`
}

func TestSchema_AllowedTagIsNotCheckedAsStrictBool(t *testing.T) {
	t.Parallel()

	cli := new(allowedHiddenOnArgCLI)
	app := conga.New(cli).
		AllowTags("hidden").
		Args([]string{"x"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "x", cli.Target.Get())
}

type hiddenFalseCommandsCLI struct {
	noopRunner

	Config conga.ConfigFile          `help:"Config file" hidden:"false"`
	Sub    conga.Command[noopRunner] `hidden:"false"     summary:"Sub command"`
	Help   conga.HelpCommand         `hidden:"false"`
}

func TestSchema_HiddenFalseKeepsCommandsShown(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[hiddenFalseCommandsCLI]().
		Name("tool").
		Stdout(&buffer).
		Args([]string{"--help"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t,
		"Usage:\n"+
			"  tool [<command>] [flags]\n\n"+
			"Commands:\n"+
			"  sub   Sub command\n"+
			"  help  Show help for a command\n\n"+
			"Flags:\n"+
			"      --config-file=PATH  Config file (no configuration decoder registered)\n"+
			"      --help              Show help\n"+
			"      --version           Show version\n",
		buffer.String(),
	)
}

// bootstrapSplitCLI records what its bootstrap pass saw: Early is a bootstrap
// field, Late turns bootstrap off and is bound only in the normal pass.
type bootstrapSplitCLI struct {
	noopRunner

	Early conga.OptionalFlag[string] `bootstrap:"true"  help:"Early"`
	Late  conga.OptionalFlag[string] `bootstrap:"false" help:"Late"`

	earlySeen string
	lateSeen  string
}

func (c *bootstrapSplitCLI) Bootstrap(context.Context, *conga.Bootstrap) error {
	c.earlySeen, c.lateSeen = c.Early.Get(), c.Late.Get()

	return nil
}

func TestSchema_BootstrapFalseFieldIsNotBoundForBootstrap(t *testing.T) {
	t.Parallel()

	cli := new(bootstrapSplitCLI)
	app := conga.New(cli).
		Args([]string{"--early", "a", "--late", "b"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "a", cli.earlySeen)
	assert.Equal(t, "", cli.lateSeen)
	assert.Equal(t, "b", cli.Late.Get())
}
