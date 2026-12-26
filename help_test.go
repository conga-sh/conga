package conga_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/yaml"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/help"
	"github.com/conga-sh/conga/internal/spec"
)

type TestHelpRootCLI struct {
	Verbose conga.OptionalFlag[bool]          `help:"Verbose logging"     short:"v"`
	Cluster conga.Command[TestHelpClusterCmd] `summary:"Cluster commands"`
	Help    conga.HelpCommand
}

type TestHelpWrapCLI struct {
	noopRunner

	Rest conga.DashArgs `help:"Arguments passed to the tool"`
}

type TestHelpClusterCmd struct {
	Node conga.Command[TestHelpNodeCmd] `summary:"Node commands"`
}

type TestHelpNodeCmd struct {
	Drain conga.Command[TestHelpDrainCmd] `summary:"Drain node"`
}

type TestHelpDrainCmd struct {
	NodeID conga.RequiredArg[string]  `help:"Node ID"`
	Reason conga.RequiredFlag[string] `help:"Reason for drain"`
}

func (d *TestHelpDrainCmd) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type TestCustomHCLI struct {
	Host conga.OptionalFlag[string] `help:"Server host" short:"h"`
}

func (c *TestCustomHCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type SpecialFlagsHelpCLI struct {
	Verbose  conga.Counter                         `help:"Verbosity level"  short:"v"`
	Location conga.OptionalFlag[bool]              `help:"Follow redirects" negatable:"true" short:"L"`
	Tags     conga.OptionalFlag[map[string]string] `help:"Tags"             short:"t"`
}

type ConfigFileHelpCLI struct {
	ConfigFile conga.ConfigFile `short:"c"`
}

type ConfigFileDefaultHelpCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile
}

type MultiConfigFileDefaultHelpCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile `multi:"true"`
}

type UserHelpFlagCLI struct {
	Help conga.OptionalFlag[string] `help:"Custom help argument"`
}

func (u *UserHelpFlagCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type TestSectionTagsFlagsCLI struct {
	Verbose conga.OptionalFlag[bool]   `help:"Verbose logging"  short:"v"`
	Repo    conga.OptionalFlag[string] `help:"Repository path"  section:"Source control"`
	Quiet   conga.OptionalFlag[bool]   `help:"Suppress output"  section:"Output"         short:"q"`
	Color   conga.OptionalFlag[bool]   `help:"Colorize output"  section:"Output"`
	Config  conga.ConfigFile           `section:"Configuration"`
}

type TestSectionTagsServerCmd struct{}

func (c *TestSectionTagsServerCmd) Run(_ context.Context, _ *conga.Session) error { return nil }

type TestSectionTagsSubcommandsCLI struct {
	Deploy conga.Command[TestSectionTagsServerCmd] `section:"Lifecycle"   summary:"Deploy the application"`
	Status conga.Command[plainSubcommand]          `summary:"Show status"`
}

func TestHelpFlag_Root(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := newGoldenApp().
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpRoot, buffer.String())
}

func TestHelpFlag_DashArgsHelp(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestHelpWrapCLI]().
		Name("wrap").
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpWrap, buffer.String())
}

func TestHelpFlag_Subcommand(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := newGoldenApp().
		Args([]string{"deploy", "--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpSubcommand, buffer.String())
}

func TestHelpFlag_PrecedenceOverRequired(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	// Calling drain without <node-id> and without --reason, but with --help
	app := conga.New[TestHelpRootCLI]().
		Name("testapp").
		Args([]string{"cluster", "node", "drain", "--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpDrainScreen, buffer.String())
}

func TestHelpCommand_Root(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := newGoldenApp().
		Args([]string{"help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpRoot, buffer.String())
}

type TestHelpAliasCLI struct {
	Help conga.HelpCommand `aliases:"h"`
}

type helpPrecedingFlagsCLI struct {
	noopRunner

	Format conga.OptionalFlag[string] `help:"Output format" name:"format"`
	Help   conga.HelpCommand
}

type flatHelpCommandCLI struct {
	Help conga.HelpCommand
}

type helpWithServeCLI struct {
	Serve conga.Command[plainSubcommand] `summary:"Serve requests"`
	Help  conga.HelpCommand
}

func TestHelpCommand_LeadingOperandErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		args      []string
		wantError string
	}{
		{name: "word before help", args: []string{"foo", "help"}, wantError: `unexpected argument "foo"`},
		{name: "negative number before help", args: []string{"-5", "help"}, wantError: `unexpected argument "-5"`},
		{name: "word before help with help flag", args: []string{"foo", "help", "--help"}, wantError: `unexpected argument "foo"`},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[flatHelpCommandCLI]().
				Name("myapp").
				Args(testCase.args)

			err := app.Run()

			assert.Error(t, err)
			assert.Equal(t, testCase.wantError, err.Error())
			assert.Equal(t, []string(nil), errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, "Usage:\n  myapp help [<command>...]\n\nRun 'myapp help --help' for more information.", app.UsageBlock(err))
		})
	}
}

func TestHelpCommand_TerminatorBeforeCommand(t *testing.T) {
	t.Parallel()

	var (
		buffer    bytes.Buffer
		refBuffer bytes.Buffer
	)

	app := conga.New[helpWithServeCLI]().
		Name("myapp").
		Stdout(&buffer).
		Args([]string{"help", "--", "serve"})

	refApp := conga.New[helpWithServeCLI]().
		Name("myapp").
		Stdout(&refBuffer).
		Args([]string{"serve", "--help"})

	err := app.Run()
	refErr := refApp.Run()

	assert.NoError(t, err)
	assert.NoError(t, refErr)
	assert.Equal(t, refBuffer.String(), buffer.String())
	assert.Equal(t, "Usage:\n  myapp serve\n", helpSection(buffer.String(), "Usage"))
}

func TestHelpCommand_PrecedingFlags(t *testing.T) {
	t.Parallel()

	t.Run("unknown flag before help is a parse error", func(t *testing.T) {
		t.Parallel()

		app := conga.New[helpPrecedingFlagsCLI]().Args([]string{"--bogus", "help"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown flag "--bogus"`, err.Error())
	})

	t.Run("terminator after a value flag is not its value before help", func(t *testing.T) {
		t.Parallel()

		app := conga.New[helpPrecedingFlagsCLI]().Args([]string{"--format", "--", "help"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "flag --format=STRING requires a value", err.Error())
	})

	t.Run("valid flag before help still renders help", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[helpPrecedingFlagsCLI]().Name("testapp").Stdout(&buffer).Args([]string{"--format", "json", "help"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpPrecedingFlags, buffer.String())
	})
}

func TestHelpCommand_AliasRouting(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestHelpAliasCLI]().
		Name("testapp").
		Args([]string{"h"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpAliasRouting, buffer.String())
}

func TestHelpCommand_SubcommandRouting(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestHelpRootCLI]().
		Name("testapp").
		Args([]string{"help", "cluster", "node", "drain"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpDrainScreen, buffer.String())
}

// nestedHelpRootCLI declares help on a subcommand, so routing enters the
// subcommand before matching help.
type nestedHelpRootCLI struct {
	Sub conga.Command[nestedHelpSubCmd] `summary:"Subcommand"`
}

type nestedHelpSubCmd struct {
	noopRunner

	Help conga.HelpCommand
}

func TestHelpCommand_NestedRouteSelectsParent(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	cli := new(nestedHelpRootCLI)
	app := conga.New(cli).Name("testapp").Args([]string{"sub", "help"}).Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Sub.IsSelected())
	assert.Equal(t, goldenHelpNestedRouteParent, buffer.String())
}

func TestHelpCommand_Path(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	cli := new(TestHelpRootCLI)
	app := conga.New(cli).Stdout(&buffer).Args([]string{"help", "cluster", "node", "drain"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{"cluster", "node", "drain"}, cli.Help.Path())
}

func TestHelpCommand_Path_DefensiveCopy(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	cli := new(TestHelpRootCLI)
	app := conga.New(cli).Stdout(&buffer).Args([]string{"help", "cluster", "node", "drain"})

	err := app.Run()

	assert.NoError(t, err)

	returned := cli.Help.Path()
	returned[0] = "mutated"

	assert.Equal(t, []string{"cluster", "node", "drain"}, cli.Help.Path())
}

func TestHelpCommand_PathNilReceiver(t *testing.T) {
	t.Parallel()

	var command *conga.HelpCommand

	assert.Zero(t, command.Path())
}

func TestHelpCommand_UnknownSubcommand(t *testing.T) {
	t.Parallel()

	app := conga.New[TestHelpRootCLI]().
		Args([]string{"help", "cluster", "bogus"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown command "bogus"`, err.Error())
}

// help <name> reports a near miss with the same error and suggestion as
// routing the name directly.
func TestHelpCommand_UnknownSubcommandSuggests(t *testing.T) {
	t.Parallel()

	t.Run("root level", func(t *testing.T) {
		t.Parallel()

		app := conga.New[TestHelpRootCLI]().
			Args([]string{"help", "clustr"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown command "clustr"`, err.Error())
		assert.Equal(t, `did you mean "cluster"?`, errlines.Hint(err))
	})

	t.Run("nested level", func(t *testing.T) {
		t.Parallel()

		app := conga.New[TestHelpRootCLI]().
			Args([]string{"help", "cluster", "nod"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown command "nod"`, err.Error())
		assert.Equal(t, `did you mean "node"?`, errlines.Hint(err))
	})

	t.Run("routed directly", func(t *testing.T) {
		t.Parallel()

		app := conga.New[TestHelpRootCLI]().
			Args([]string{"clustr"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown command "clustr"`, err.Error())
		assert.Equal(t, `did you mean "cluster"?`, errlines.Hint(err))
	})
}

func TestShortH_Unreserved(t *testing.T) {
	t.Parallel()

	app := conga.New[TestHelpRootCLI]().
		Args([]string{"-h"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "-h"`, err.Error())
	assert.Equal(t, `did you mean "--help"?`, errlines.Hint(err))
}

// Without the built-in --help flag, -h gets no hint.
func TestShortH_NoHintWithoutHelpFlag(t *testing.T) {
	t.Parallel()

	app := conga.New[TestHelpRootCLI]().
		DisableHelpFlag().
		Args([]string{"-h"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "-h"`, err.Error())
	assert.Equal(t, "", errlines.Hint(err))
}

func TestShortH_CustomFieldBinding(t *testing.T) {
	t.Parallel()

	cli := new(TestCustomHCLI)
	app := conga.New(cli).
		Args([]string{"-h", "example.com"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "example.com", cli.Host.Get())
}

func TestHelpFormatting_SpecialFlags(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[SpecialFlagsHelpCLI]().
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpSpecialFlags, buffer.String())
}

func TestHelpFormatting_ConfigFileFlag(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[ConfigFileHelpCLI]().
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpConfigFileFlag, buffer.String())
}

func TestHelpFormatting_ConfigFileDefaultHelp(t *testing.T) {
	t.Parallel()

	t.Run("single flag with decoder", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[ConfigFileDefaultHelpCLI]().
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpConfigDefaultSingle, buffer.String())
	})

	t.Run("multi flag with decoder", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[MultiConfigFileDefaultHelpCLI]().
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpConfigDefaultMulti, buffer.String())
	})

	t.Run("multiple decoders sorted", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[ConfigFileDefaultHelpCLI]().
			RegisterDecoder(".yaml", yaml.Decode).
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpConfigDefaultMultipleDecoders, buffer.String())
	})

	t.Run("single flag without decoder appends warning", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[ConfigFileDefaultHelpCLI]().
			Args([]string{"--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpConfigDefaultNoDecoder, buffer.String())
	})
}

func TestDescriptionProvider_Fallback(t *testing.T) {
	t.Parallel()

	t.Run("subcommand omitting Description falls back to summary", func(t *testing.T) {
		t.Parallel()

		type RootCLI struct {
			Deploy conga.Command[plainSubcommand] `summary:"One-line synopsis"`
		}

		var buffer bytes.Buffer

		app := conga.New[RootCLI]().
			Args([]string{"deploy", "--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpDescFallbackOmit, buffer.String())
	})

	t.Run("subcommand returning empty Description falls back to summary", func(t *testing.T) {
		t.Parallel()

		type RootCLI struct {
			Deploy conga.Command[emptyDescSubcommand] `summary:"Fallback synopsis"`
		}

		var buffer bytes.Buffer

		app := conga.New[RootCLI]().
			Args([]string{"deploy", "--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpDescFallbackEmpty, buffer.String())
	})
}

func TestDescriptionProvider_Rich(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Deploy conga.Command[richSubcommand] `summary:"Concise deploy synopsis"`
	}

	t.Run("subcommand screen renders full description", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[RootCLI]().
			Args([]string{"deploy", "--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpDescRichSubcommand, buffer.String())
	})

	t.Run("parent screen renders summary not description", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[RootCLI]().
			Args([]string{"--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpDescRichParent, buffer.String())
	})
}

func TestExampleProvider_Formatting(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Deploy conga.Command[exampleSubcommand] `summary:"Deploy a container"`
	}

	var buffer bytes.Buffer

	app := conga.New[RootCLI]().
		Args([]string{"deploy", "--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpExampleFormatting, buffer.String())
}

func TestExampleProvider_UsageError(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Deploy conga.Command[exampleSubcommand] `summary:"Deploy a container"`
	}

	t.Run("summary omits the examples", func(t *testing.T) {
		t.Parallel()

		var (
			buffer   bytes.Buffer
			exitCode = -1
		)

		app := conga.New[RootCLI]().
			Args([]string{"deploy", "--unknown"}).
			Stderr(&buffer).
			ExitFunc(func(code int) {
				exitCode = code
			})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `unknown flag "--unknown"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))

		app.Exit(err)

		assert.Equal(t, 2, exitCode)
		assert.Equal(t, goldenErrorsExampleOmitted, buffer.String())
	})

	t.Run("full usage prints them", func(t *testing.T) {
		t.Parallel()

		var (
			buffer   bytes.Buffer
			exitCode = -1
		)

		app := conga.New[RootCLI]().
			UsageOnError(conga.UsageFull).
			Args([]string{"deploy", "--unknown"}).
			Stderr(&buffer).
			ExitFunc(func(code int) {
				exitCode = code
			})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `unknown flag "--unknown"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))

		app.Exit(err)

		assert.Equal(t, 2, exitCode)
		assert.Equal(t, goldenErrorsExampleFull, buffer.String())
	})
}

func TestApp_Examples_HelpFormatting(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		noopRunner
	}

	var buffer bytes.Buffer

	app := conga.New[RootCLI]().
		Examples("\n\n# Deploy application\napp deploy --image nginx\n\n").
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpAppExamples, buffer.String())
}

func TestApp_Deprecated_HelpFormatting(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Deploy conga.Command[plainSubcommand] `summary:"Deploy command"`
	}

	t.Run("root screen renders deprecation banner at top", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[RootCLI]().
			Deprecated("use new-app instead").
			Args([]string{"--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpDeprecatedRoot, buffer.String())
	})

	t.Run("subcommand screen renders root deprecation banner", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[RootCLI]().
			Deprecated("use new-app instead").
			Args([]string{"deploy", "--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpDeprecatedSub, buffer.String())
	})
}

func TestHelpFooter_GlobalInheritance(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Deploy conga.Command[plainSubcommand] `summary:"Deploy a container"`
	}

	const footer = "Documentation: https://example.com/docs"

	t.Run("root screen renders footer", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[RootCLI]().
			HelpFooter(footer).
			Args([]string{"--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpFooterRoot, buffer.String())
	})

	t.Run("subcommand screen inherits footer", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[RootCLI]().
			HelpFooter(footer).
			Args([]string{"deploy", "--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpFooterSub, buffer.String())
	})
}

func TestHelp_CollisionWithoutDisableHelpFlag(t *testing.T) {
	t.Parallel()

	app := conga.New[UserHelpFlagCLI]().
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, "struct UserHelpFlagCLI field Help: duplicate flag --help", err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "already declared by the built-in --help flag", errlines.Note(err))
	assert.Equal(t, "use app.DisableHelpFlag() to override", errlines.Hint(err))
	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestHelp_HiddenSubcommand(t *testing.T) {
	t.Parallel()

	type hiddenSubcommandCLI struct {
		Deploy conga.Command[plainSubcommand] `summary:"Deploy service"`
		Secret conga.Command[plainSubcommand] `hidden:"true"            summary:"Internal task"`
	}

	var buffer bytes.Buffer

	app := conga.New[hiddenSubcommandCLI]().
		Name("app").
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpHiddenSubcommand, buffer.String())
}

func TestHelp_PositionalBounds(t *testing.T) {
	t.Parallel()

	type positionalBoundsCLI struct {
		noopRunner

		Count conga.RequiredArg[int]      `help:"Count" range:"1..5"`
		Items conga.OptionalArg[[]string] `items:"1..3" len:"2.."`
	}

	var buffer bytes.Buffer

	app := conga.New[positionalBoundsCLI]().
		Name("app").
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpPositionalBounds, buffer.String())
}

func TestHelp_NegatableFlags(t *testing.T) {
	t.Parallel()

	type negatableFlagsCLI struct {
		noopRunner

		Color conga.RequiredFlag[bool] `help:"Colorize output" negatable:"true"`
		Quiet conga.OptionalFlag[bool] `default:"false"        help:"Suppress output" negatable:"true"`
	}

	var buffer bytes.Buffer

	app := conga.New[negatableFlagsCLI]().
		Name("app").
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpNegatableFlags, buffer.String())
}

func TestHelp_CustomFlagWithDisableHelpFlag(t *testing.T) {
	t.Parallel()

	cli := new(UserHelpFlagCLI)
	app := conga.New(cli).
		DisableHelpFlag().
		Args([]string{"--help", "custom-topic"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "custom-topic", cli.Help.Get())
}

// requiredHelpShadowCLI reuses the freed help name on a required flag; its
// runner renders the active screen so tests can pin the synopsis and row.
type requiredHelpShadowCLI struct {
	Help conga.RequiredFlag[string] `help:"Custom help topic" placeholder:"TOPIC"`
}

func (c *requiredHelpShadowCLI) Run(_ context.Context, session *conga.Session) error {
	fmt.Fprint(session.Stdout(), session.Help())

	return nil
}

// aliasHelpShadowCLI reaches the built-in help classification through an alias
// on an ancestor flag, which must stay a regular flag on subcommand screens.
type aliasHelpShadowCLI struct {
	Assist conga.RequiredFlag[bool]               `aliases:"help"              help:"Show assistance"`
	Build  conga.Command[aliasHelpShadowBuildCmd] `summary:"Build the project"`
}

// aliasHelpShadowBuildCmd renders its own screen so the test can pin what a
// subcommand help screen shows for an ancestor flag carrying the help alias.
type aliasHelpShadowBuildCmd struct{}

func (c *aliasHelpShadowBuildCmd) Run(_ context.Context, session *conga.Session) error {
	fmt.Fprint(session.Stdout(), session.Help())

	return nil
}

// TestHelp_RequiredHelpShadowStaysFirstClass pins that a required user flag
// reusing the freed help name stays a regular flag: it renders in both the
// usage synopsis and the Flags table.
func TestHelp_RequiredHelpShadowStaysFirstClass(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[requiredHelpShadowCLI]().
		Name("app").
		DisableHelpFlag().
		Args([]string{"--help", "topic"}).
		Stdout(&buffer)

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpRequiredHelpShadow, buffer.String())
}

// TestHelp_AliasShadowStaysVisibleOnSubcommandScreen pins that an ancestor
// flag carrying the help alias is not treated as the built-in: it stays in the
// leaf synopsis and the Global Flags section.
func TestHelp_AliasShadowStaysVisibleOnSubcommandScreen(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[aliasHelpShadowCLI]().
		Name("app").
		DisableHelpFlag().
		Args([]string{"--assist", "build"}).
		Stdout(&buffer)

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpAliasHelpShadow, buffer.String())
}

// TestHelpScreen_SectionTags_Flags verifies that the section struct tag drives
// titled sections on the rendered help screen: unsectioned flags first, then
// section headings in first-appearance order, with the built-in --help flag
// closing the unsectioned Flags section.
func TestHelpScreen_SectionTags_Flags(t *testing.T) {
	t.Parallel()

	cmd, err := spec.Build(&TestSectionTagsFlagsCLI{}, "testapp", conga.SpecOptionsWithContainers(spec.Options{}))
	assert.NoError(t, err)

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenHelpSectionTagsFlags, formatted)
}

// TestHelpScreen_SectionTags_Subcommands verifies that a sectioned subcommand
// renders under its own titled Commands section, after unsectioned commands.
func TestHelpScreen_SectionTags_Subcommands(t *testing.T) {
	t.Parallel()

	cmd, err := spec.Build(&TestSectionTagsSubcommandsCLI{}, "testapp", conga.SpecOptionsWithContainers(spec.Options{}))
	assert.NoError(t, err)

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenHelpSectionTagsSubcommands, formatted)
}

func TestHelpScreen_EnvPrefixDerived(t *testing.T) {
	t.Parallel()

	type SubCmd struct {
		Target conga.RequiredFlag[string] `help:"Deployment target"`
	}

	type AppCLI struct {
		ConfigFile conga.ConfigFile           `help:"Config file"`
		Port       conga.OptionalFlag[int]    `default:"8080"              env:"CONGA_TEST_CUSTOM_PORT" help:"Port"`
		Worker     conga.OptionalFlag[int]    `default:"4"                 help:"Workers"`
		Secret     conga.OptionalFlag[string] `env:"-"                     help:"Internal secret"`
		Deploy     conga.Command[SubCmd]      `summary:"Deploy subcommand"`
	}

	t.Run("root screen renders derived env prefixes", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[AppCLI]().
			EnvPrefix("CONGA_TEST").
			Args([]string{"--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpEnvPrefixRoot, buffer.String())
	})

	t.Run("subcommand screen renders derived env prefixes", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[AppCLI]().
			EnvPrefix("CONGA_TEST").
			Args([]string{"deploy", "--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpEnvPrefixSub, buffer.String())
	})
}

type plainSubcommand struct{}

func (c *plainSubcommand) Run(_ context.Context, _ *conga.Session) error { return nil }

type emptyDescSubcommand struct{}

func (c *emptyDescSubcommand) Description() string { return "" }

func (c *emptyDescSubcommand) Run(_ context.Context, _ *conga.Session) error { return nil }

type richSubcommand struct{}

func (c *richSubcommand) Description() string {
	return "Deploy a container image.\n\nSupports rolling updates and rollbacks."
}

func (c *richSubcommand) Run(_ context.Context, _ *conga.Session) error { return nil }

type exampleSubcommand struct{}

func (c *exampleSubcommand) Examples() string {
	return "# Deploy a single container\napp deploy --image nginx:alpine"
}

func (c *exampleSubcommand) Run(_ context.Context, _ *conga.Session) error { return nil }

// TestHelp_WidthHonorsColumns pins the width plumbing: COLUMNS reaches the
// help renderer through RunContext and folds an overlong help cell under a
// continuation line aligned to the help column. It cannot run in parallel
// because t.Setenv mutates the process environment.
func TestHelp_WidthHonorsColumns(t *testing.T) {
	t.Setenv("COLUMNS", "48")

	type columnsCLI struct {
		noopRunner

		Config conga.OptionalFlag[string] `help:"Path to the configuration file used by every command" placeholder:"FILE"`
	}

	var buffer bytes.Buffer

	app := conga.New[columnsCLI]().
		Name("app").
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpWidthColumns, buffer.String())
}

type rawArgsUsageCLI struct {
	noopRunner

	Target conga.RequiredArg[string] `help:"Destination directory"`
	Rest   conga.RawArgs
}

func TestHelpFlag_RawArgsUsageLineHasNoCommand(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[rawArgsUsageCLI]().
		Name("mirror").
		Stdout(&buffer).
		Args([]string{"--help"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpRawArgsUsage, buffer.String())
}

// helpPrecedenceCLI is a branch root with a leaf, a nested branch, and a
// RawArgs leaf, so the precedence tests reach --help at every command shape.
type helpPrecedenceCLI struct {
	Name    conga.OptionalFlag[string]              `help:"Service name"`
	Deploy  conga.Command[helpPrecedenceDeployCmd]  `summary:"Deploy a service"`
	Cluster conga.Command[helpPrecedenceClusterCmd] `summary:"Cluster commands"`
	Mirror  conga.Command[helpPrecedenceMirrorCmd]  `summary:"Mirror a directory"`
}

type helpPrecedenceDeployCmd struct {
	noopRunner

	Target   conga.RequiredArg[string] `help:"Deployment target"`
	Replicas conga.OptionalFlag[int]   `help:"Number of replicas" short:"r"`
}

type helpPrecedenceClusterCmd struct {
	Node conga.Command[helpPrecedenceNodeCmd] `summary:"Node commands"`
}

type helpPrecedenceNodeCmd struct {
	noopRunner
}

type helpPrecedenceMirrorCmd struct {
	noopRunner

	Target conga.RequiredArg[string] `help:"Destination directory"`
	Rest   conga.RawArgs
}

// TestHelpFlag_PrecedenceOverParseErrors pins that a built-in --help anywhere
// before -- renders the help screen of the deepest routed command even when
// another token is an unknown flag or a flag missing its value.
func TestHelpFlag_PrecedenceOverParseErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		args     []string
		expected string
	}{
		{name: "unknown long flag after help", args: []string{"--help", "--bogus"}, expected: goldenHelpPrecedenceRoot},
		{name: "unknown long flag before help", args: []string{"--bogus", "--help"}, expected: goldenHelpPrecedenceRoot},
		{name: "unknown short flag after help", args: []string{"deploy", "--help", "-x"}, expected: goldenHelpPrecedenceDeploy},
		{name: "missing short flag value after help", args: []string{"deploy", "--help", "-r"}, expected: goldenHelpPrecedenceDeploy},
		{name: "help in place of a flag value", args: []string{"deploy", "-r", "--help"}, expected: goldenHelpPrecedenceDeploy},
		{name: "missing long flag value at end", args: []string{"--help", "--name"}, expected: goldenHelpPrecedenceRoot},
		{name: "unknown flag before help at leaf", args: []string{"deploy", "--bogus", "--help"}, expected: goldenHelpPrecedenceDeploy},
		{name: "unknown flag before help at branch", args: []string{"cluster", "--bogus", "--help"}, expected: goldenHelpPrecedenceCluster},
		{name: "unknown flag before the command", args: []string{"--bogus", "deploy", "--help"}, expected: goldenHelpPrecedenceDeploy},
		{name: "bad value before help", args: []string{"deploy", "-r", "notanint", "--help"}, expected: goldenHelpPrecedenceDeploy},
		{name: "unknown command before the command", args: []string{"typo", "deploy", "--help"}, expected: goldenHelpPrecedenceDeploy},
		{name: "help with a true value", args: []string{"--help=true"}, expected: goldenHelpPrecedenceRoot},
		{name: "unknown flag before an operand", args: []string{"--bogus", "prod", "--help"}, expected: goldenHelpPrecedenceRoot},
		{name: "unknown flag before an unknown command", args: []string{"--bogus", "prod", "deploy", "--help"}, expected: goldenHelpPrecedenceDeploy},
		{name: "unknown flag before a command name", args: []string{"--bogus", "cluster", "deploy", "--help"}, expected: goldenHelpPrecedenceCluster},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[helpPrecedenceCLI]().
				Name("app").
				Description("Precedence test app").
				Args(test.args).
				Stdout(&buffer)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, test.expected, buffer.String())
		})
	}
}

// TestHelpFlag_PrecedenceLeavesValuesAndOperands pins the tokens that never
// count as a help request: an operand after --, an attached flag value, and a
// token after the RawArgs boundary.
func TestHelpFlag_PrecedenceLeavesValuesAndOperands(t *testing.T) {
	t.Parallel()

	t.Run("operand after the terminator", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		cli := new(helpPrecedenceCLI)
		app := conga.New(cli).
			Name("app").
			Args([]string{"deploy", "--", "--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "--help", cli.Deploy.Get().Target.Get())
		assert.Equal(t, "", buffer.String())
	})

	t.Run("attached flag value", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		cli := new(helpPrecedenceCLI)
		app := conga.New(cli).
			Name("app").
			Args([]string{"--name=--help", "deploy", "prod"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "--help", cli.Name.Get())
		assert.Equal(t, "", buffer.String())
	})

	t.Run("token after the raw-args boundary", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		cli := new(helpPrecedenceCLI)
		app := conga.New(cli).
			Name("app").
			Args([]string{"mirror", "dst", "--bogus", "--help"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []string{"--bogus", "--help"}, cli.Mirror.Get().Rest.Get())
		assert.Equal(t, "", buffer.String())
	})
}

// TestHelpFlag_UserHelpFlagGetsNoPrecedence pins that a user flag reusing the
// freed help name is an ordinary flag, so an unknown flag still fails.
func TestHelpFlag_UserHelpFlagGetsNoPrecedence(t *testing.T) {
	t.Parallel()

	app := conga.New[UserHelpFlagCLI]().
		DisableHelpFlag().
		Args([]string{"--bogus", "--help", "topic"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--bogus"`, err.Error())
}

// whyCompletionPrecedenceCLI is a flat root, so it carries both the built-in
// --why and --completion flags.
type whyCompletionPrecedenceCLI struct {
	noopRunner

	Name conga.OptionalFlag[string] `help:"Service name"`
}

// TestWhyAndCompletionFlags_NoPrecedenceOverParseErrors pins that only help
// and version outrank a parse error: --why and --completion still fail.
func TestWhyAndCompletionFlags_NoPrecedenceOverParseErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "why", args: []string{"--why", "--bogus"}},
		{name: "completion", args: []string{"--completion", "bash", "--bogus"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[whyCompletionPrecedenceCLI]().
				Name("app").
				EnableWhy().
				EnableCompletion().
				Args(test.args).
				Stdout(&buffer)

			err := app.Run()

			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `unknown flag "--bogus"`, err.Error())
			assert.Equal(t, "", buffer.String())
		})
	}
}

// TestHelpFlag_ShortPrecedenceOverParseErrors pins that the configured -h
// rune outranks a parse error like --help does. A cluster binds its runes in
// order, so -hx requests help before the unknown x, while in -xh the unknown x
// may take the rest of the cluster as its value and h is never read.
func TestHelpFlag_ShortPrecedenceOverParseErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		args     []string
		expected string
	}{
		{name: "unknown long flag", args: []string{"-h", "--bogus"}, expected: goldenHelpShortPrecedenceRoot},
		{name: "missing flag value", args: []string{"deploy", "-h", "-r"}, expected: goldenHelpShortPrecedenceDeploy},
		{name: "unknown rune after h in a cluster", args: []string{"-hx"}, expected: goldenHelpShortPrecedenceRoot},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[helpPrecedenceCLI]().
				Name("app").
				Description("Precedence test app").
				HelpShortFlag('h').
				Args(test.args).
				Stdout(&buffer)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, test.expected, buffer.String())
		})
	}
}

func TestHelpFlag_ShortAfterUnknownRuneFails(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[helpPrecedenceCLI]().
		Name("app").
		HelpShortFlag('h').
		Args([]string{"-xh"}).
		Stdout(&buffer)

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown shorthand flag 'x' in "-xh"`, err.Error())
	assert.Equal(t, "", buffer.String())
}

// TestHelpFlag_FalseValueIsNoRequest pins that the built-in help flag honors
// its bool value: a false value runs the command as if help were absent.
func TestHelpFlag_FalseValueIsNoRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "long flag false", args: []string{"--help=false", "deploy", "prod"}},
		{name: "long flag zero", args: []string{"deploy", "--help=0", "prod"}},
		{name: "long flag f", args: []string{"deploy", "prod", "--help=f"}},
		{name: "short flag false", args: []string{"deploy", "-h=false", "prod"}},
		{name: "last value wins", args: []string{"deploy", "--help", "--help=false", "prod"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			cli := new(helpPrecedenceCLI)
			app := conga.New(cli).
				Name("app").
				HelpShortFlag('h').
				Args(test.args).
				Stdout(&buffer)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, "prod", cli.Deploy.Get().Target.Get())
			assert.Equal(t, "", buffer.String())
		})
	}
}

// A false --help gives no precedence, so the unknown flag beside it fails.
func TestHelpFlag_FalseValueGetsNoPrecedence(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[helpPrecedenceCLI]().
		Name("app").
		Args([]string{"--bogus", "--help=false"}).
		Stdout(&buffer)

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--bogus"`, err.Error())
	assert.Equal(t, "", buffer.String())
}

// TestHelpFlag_InvalidValueFails pins that an invalid --help value fails with
// the bool coercion error every bool flag reports.
func TestHelpFlag_InvalidValueFails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "long flag", args: []string{"--help=maybe"}},
		{name: "short flag", args: []string{"deploy", "-h=maybe"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[helpPrecedenceCLI]().
				Name("app").
				HelpShortFlag('h').
				Args(test.args).
				Stdout(&buffer)

			err := app.Run()

			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `invalid boolean value "maybe" for flag --help`, err.Error())
			assert.Equal(t, `expected true or false (or 1 or 0)`, errlines.Note(err))
			assert.Equal(t, "", buffer.String())
		})
	}
}

// TestHelpFlag_FalseValueKeepsUnknownCommandError pins that routing honors a
// false --help like the parser does, so an unknown subcommand name reports
// the unknown-command error.
func TestHelpFlag_FalseValueKeepsUnknownCommandError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "long flag false", args: []string{"nosuch", "--help=false"}},
		{name: "help switched off by a later value", args: []string{"nosuch", "--help", "--help=false"}},
		{name: "short flag false", args: []string{"nosuch", "-h=false"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[helpPrecedenceCLI]().
				Name("app").
				HelpShortFlag('h').
				Args(test.args).
				Stdout(&buffer)

			err := app.Run()

			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `unknown command "nosuch"`, err.Error())
			assert.Equal(t, "", buffer.String())
		})
	}
}

// A later true value switches help back on, so the unknown command defers to it.
func TestHelpFlag_LaterTrueValueRequestsHelp(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[helpPrecedenceCLI]().
		Name("app").
		Description("Precedence test app").
		HelpShortFlag('h').
		Args([]string{"nosuch", "-h=false", "-h"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpShortPrecedenceRoot, buffer.String())
}

// helpSection returns one section of a rendered help screen: its heading line
// and every line up to the next blank line or the end of the output, each with
// its newline. An absent section returns "".
func helpSection(output, heading string) string {
	target := heading + ":\n"

	var (
		section string
		found   bool
	)

	if after, ok := strings.CutPrefix(output, target); ok {
		section, found = after, true
	} else {
		_, section, found = strings.Cut(output, "\n"+target)
	}

	if !found {
		return ""
	}

	section, _, _ = strings.Cut(section, "\n\n")

	return target + strings.TrimSuffix(section, "\n") + "\n"
}
