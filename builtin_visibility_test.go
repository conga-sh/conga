package conga_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
)

type whyRunner struct{ ran bool }

func (r *whyRunner) Run(_ context.Context, _ *conga.Session) error {
	r.ran = true

	return nil
}

type whyCLI struct {
	Port    conga.OptionalFlag[int]               `help:"Listen port"`
	Token   conga.OptionalFlag[string]            `env:"CONGA_TEST_WHY_TOKEN"  help:"API token"`
	Shown   conga.OptionalFlag[string]            `help:"Shown value"          safe:"true"`
	Region  conga.OptionalFlag[string]            `config:"region"             help:"Deployment region"`
	Headers conga.OptionalFlag[map[string]string] `help:"Headers"              safe:"true"`
	Secret  conga.OptionalFlag[string]            `help:"Hidden knob"          hidden:"true"`
	Config  conga.ConfigFile                      `env:"CONGA_TEST_WHY_CONFIG" help:"Config path"`
	Sub     conga.Command[whyRunner]              `summary:"Subcommand"`
}

type whyFlatCLI struct {
	Port conga.OptionalFlag[int] `help:"Listen port"`
}

// TestBuiltinVisibility_RootHelpScreen pairs each app-wide built-in visibility
// toggle with an absence assertion on the root help screen, so a leaked row
// (the #60 bug class) fails the suite instead of passing a presence-only check.
func TestBuiltinVisibility_RootHelpScreen(t *testing.T) {
	t.Parallel()

	t.Run("omits version flag when version is disabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newGoldenApp().DisableVersionFlag().Stdout(&buffer).Args([]string{"--help"})

		err := app.Run()

		assert.NoError(t, err)
		// The version subcommand is user-declared and remains listed; only the
		// synthesized flag is suppressed.
		assert.Equal(t, goldenHelpNoVersionRoot, buffer.String())
	})

	t.Run("omits help flag when help is disabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		// With the flag disabled the help screen is reached through the help
		// subcommand, the same surface a user would have.
		app := newGoldenApp().DisableHelpFlag().Stdout(&buffer).Args([]string{"help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpNoHelpRoot, buffer.String())
	})
}

// TestBuiltinVisibility_SubcommandHelpScreen mirrors the root sweep on a
// subcommand screen, where --version is root-only and the remaining builtins
// obey the same app-wide toggles.
func TestBuiltinVisibility_SubcommandHelpScreen(t *testing.T) {
	t.Parallel()

	t.Run("omits help flag when help is disabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newGoldenApp().DisableHelpFlag().Stdout(&buffer).Args([]string{"help", "deploy"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpNoHelpSubcommand, buffer.String())
	})

	t.Run("omits version flag when version is disabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newGoldenApp().DisableVersionFlag().Stdout(&buffer).Args([]string{"deploy", "--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpSubcommand, buffer.String())
	})
}

// TestBuiltinVisibility_UsageErrorScreen pins that usage diagnostics stop
// advertising the --help hint and the --version row when those flags are
// disabled, since the referenced invocations no longer parse.
func TestBuiltinVisibility_UsageErrorScreen(t *testing.T) {
	t.Parallel()

	t.Run("summary hint references help by default", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[SubcommandParentCLI]().
			Name("clustermgr").
			UsageOnError(conga.UsageHint).
			Args([]string{"clustr"}).
			Stderr(&buffer).
			ExitFunc(func(int) {})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `unknown command "clustr"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `did you mean "cluster"?`, errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))

		app.Exit(err)

		assert.Equal(t, goldenErrorsUsageHint, buffer.String())
	})

	t.Run("hint omits help when help is disabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[SubcommandParentCLI]().
			Name("clustermgr").
			DisableHelpFlag().
			UsageOnError(conga.UsageHint).
			Args([]string{"clustr"}).
			Stderr(&buffer).
			ExitFunc(func(int) {})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `unknown command "clustr"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `did you mean "cluster"?`, errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))

		app.Exit(err)

		assert.Equal(t, goldenErrorsUsageSilence, buffer.String())
	})

	t.Run("full usage omits version when version is disabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[SubcommandParentCLI]().
			Name("clustermgr").
			DisableVersionFlag().
			UsageOnError(conga.UsageFull).
			Args([]string{"clustr"}).
			Stderr(&buffer).
			ExitFunc(func(int) {})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `unknown command "clustr"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `did you mean "cluster"?`, errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))

		app.Exit(err)

		assert.Equal(t, goldenErrorsVisibilityUsageFullNoVersion, buffer.String())
	})
}

// TestBuiltinVisibility_VersionCommand pairs the opt-in version command help
// screen (reachable via `version --help` or `help version`) with its disabled
// configurations.
func TestBuiltinVisibility_VersionCommand(t *testing.T) {
	t.Parallel()

	t.Run("renders json and help flags by default", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newGoldenApp().Stdout(&buffer).Args([]string{"version", "--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpVersionCommand, buffer.String())
	})

	t.Run("omits help flag when help is disabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newGoldenApp().DisableHelpFlag().Stdout(&buffer).Args([]string{"help", "version"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpVersionCommandNoHelp, buffer.String())
	})

	t.Run("version --help is a usage error when help is disabled", func(t *testing.T) {
		t.Parallel()

		app := newGoldenApp().DisableHelpFlag().Args([]string{"version", "--help"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `unknown flag "--help"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
	})

	t.Run("omits version flag when version is disabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newGoldenApp().DisableVersionFlag().Stdout(&buffer).Args([]string{"version", "--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpVersionCommand, buffer.String())
	})
}

// TestBuiltinVisibility_SynthesizedCompletionCommand pairs the auto-mounted
// completion subcommand help screen with its disabled configurations.
func TestBuiltinVisibility_SynthesizedCompletionCommand(t *testing.T) {
	t.Parallel()

	t.Run("renders help flag and footer pointer by default", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newGoldenApp().EnableCompletion().Stdout(&buffer).Args([]string{"completion", "--help"})

		err := app.Run()

		assert.NoError(t, err)

		output := buffer.String()

		assert.Equal(t, goldenHelpSectionUsageCompletionFlag, helpSection(output, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, helpSection(output, "Supported shells"))
		assert.Equal(t, goldenHelpSectionFlagsHelp, helpSection(output, "Flags"))
	})

	t.Run("renders the configured help short on the shared help row", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newGoldenApp().
			EnableCompletion().
			HelpShortFlag('h').
			VersionShortFlag('V').
			Stdout(&buffer).
			Args([]string{"completion", "--help"})

		err := app.Run()

		assert.NoError(t, err)

		output := buffer.String()

		assert.Equal(t, goldenHelpSectionUsageCompletionFlag, helpSection(output, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, helpSection(output, "Supported shells"))
		assert.Equal(t, goldenHelpSectionFlagsHelpShort, helpSection(output, "Flags"))
	})

	t.Run("configured help short parses on the completion screen", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newGoldenApp().
			EnableCompletion().
			HelpShortFlag('h').
			Stdout(&buffer).
			Args([]string{"completion", "-h"})

		err := app.Run()

		assert.NoError(t, err)

		output := buffer.String()

		assert.Equal(t, goldenHelpSectionUsageCompletionFlag, helpSection(output, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, helpSection(output, "Supported shells"))
		assert.Equal(t, goldenHelpSectionFlagsHelpShort, helpSection(output, "Flags"))
	})

	t.Run("omits help flag and footer pointer when help is disabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newGoldenApp().EnableCompletion().DisableHelpFlag().Stdout(&buffer).Args([]string{"help", "completion"})

		err := app.Run()

		assert.NoError(t, err)

		output := buffer.String()

		assert.Equal(t, goldenHelpSectionUsageCompletionFlag, helpSection(output, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, helpSection(output, "Supported shells"))
		assert.Equal(t, "", helpSection(output, "Flags"))
		assert.NotContains(t, output, "--help")
		assert.NotContains(t, output, "To enable completions for your shell, run:")
		assert.NotContains(t, output, "For persistent setups")
	})

	t.Run("completion --help is a usage error when help is disabled", func(t *testing.T) {
		t.Parallel()

		app := newGoldenApp().EnableCompletion().DisableHelpFlag().Args([]string{"completion", "--help"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `unknown flag "--help"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
	})

	t.Run("omits version flag when version is disabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newGoldenApp().EnableCompletion().DisableVersionFlag().Stdout(&buffer).Args([]string{"completion", "--help"})

		err := app.Run()

		assert.NoError(t, err)

		output := buffer.String()

		assert.Equal(t, goldenHelpSectionUsageCompletionFlag, helpSection(output, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, helpSection(output, "Supported shells"))
		assert.Equal(t, goldenHelpSectionFlagsHelp, helpSection(output, "Flags"))
	})
}

// TestBuiltinVisibility_EphemeralCompletionScreens sweeps the flat-CLI
// completion help screens built by the binder, whose footer hint previously
// advertised a disabled --help invocation.
func TestBuiltinVisibility_EphemeralCompletionScreens(t *testing.T) {
	t.Parallel()

	t.Run("bare completion renders the footer help pointer by default", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFlatCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"--completion"})

		err := app.Run()

		assert.NoError(t, err)

		output := buffer.String()

		assert.Equal(t, goldenHelpSectionUsageMyappCompletionFlag, helpSection(output, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, helpSection(output, "Supported shells"))
		assert.Equal(t, goldenHelpSectionFlagsHelp, helpSection(output, "Flags"))
	})

	t.Run("bare completion omits the footer help pointer when help is disabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFlatCLI]().
			EnableCompletion().
			DisableHelpFlag().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"--completion"})

		err := app.Run()

		assert.NoError(t, err)

		output := buffer.String()

		assert.Equal(t, goldenHelpSectionUsageMyappCompletionFlag, helpSection(output, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, helpSection(output, "Supported shells"))
		assert.Equal(t, "", helpSection(output, "Flags"))
		assert.NotContains(t, output, "--help")
		assert.NotContains(t, output, "To enable completions for your shell, run:")
		assert.NotContains(t, output, "For persistent setups")
	})

	t.Run("per-shell completion is a usage error when help is disabled", func(t *testing.T) {
		t.Parallel()

		app := conga.New[whyFlatCLI]().
			EnableCompletion().
			DisableHelpFlag().
			Name("myapp").
			Args([]string{"--completion", "zsh", "--help"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `unknown flag "--help"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
	})

	t.Run("bare completion omits version when version is disabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFlatCLI]().
			EnableCompletion().
			DisableVersionFlag().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"--completion"})

		err := app.Run()

		assert.NoError(t, err)

		output := buffer.String()

		assert.Equal(t, goldenHelpSectionUsageMyappCompletionFlag, helpSection(output, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, helpSection(output, "Supported shells"))
		assert.Equal(t, goldenHelpSectionFlagsHelp, helpSection(output, "Flags"))
	})

	t.Run("bare completion advertises only text why format without JSON", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFlatCLI]().
			EnableCompletion().
			EnableWhy().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"--completion"})

		err := app.Run()

		assert.NoError(t, err)

		output := buffer.String()

		assert.Equal(t, goldenHelpSectionUsageMyappCompletionFlag, helpSection(output, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, helpSection(output, "Supported shells"))
		assert.Equal(t, goldenHelpSectionFlagsWhyHelp, helpSection(output, "Flags"))
	})
}

// TestBuiltinVisibility_EphemeralCompletionScreens_Sequential holds the one
// ephemeral screen whose zsh setup steps depend on HOMEBREW_PREFIX, so the
// scenario cannot run alongside the parallel sweep.
func TestBuiltinVisibility_EphemeralCompletionScreens_Sequential(t *testing.T) {
	t.Run("per-shell completion renders the help flag by default", func(t *testing.T) {
		// The zsh setup steps depend on HOMEBREW_PREFIX.
		t.Setenv("HOMEBREW_PREFIX", "")

		var buffer bytes.Buffer

		app := conga.New[whyFlatCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"--completion", "zsh", "--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpCompletionZsh, buffer.String())
	})
}

// TestBuiltinVisibility_CompletionCandidates pins each built-in flag candidate
// to a single scenario: a default or enabled configuration yields the
// candidate, while a suppressed configuration yields none.
func TestBuiltinVisibility_CompletionCandidates(t *testing.T) {
	t.Parallel()

	t.Run("help candidate present by default", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SimpleAppCLI]()

		result, _ := app.CompleteForShell("fish", []string{"--he"})

		assert.Equal(t, []string{"--help"}, slicex.Map(result.Items, func(item predict.Item) string { return item.Value }))
	})

	t.Run("help candidate absent when disabled", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SimpleAppCLI]().DisableHelpFlag()

		result, _ := app.CompleteForShell("fish", []string{"--he"})

		assert.Zero(t, slicex.Map(result.Items, func(item predict.Item) string { return item.Value }))
	})

	t.Run("version candidate present by default", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SimpleAppCLI]()

		result, _ := app.CompleteForShell("fish", []string{"--ver"})

		assert.Equal(t, []string{"--version"}, slicex.Map(result.Items, func(item predict.Item) string { return item.Value }))
	})

	t.Run("version candidate absent when disabled", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SimpleAppCLI]().DisableVersionFlag()

		result, _ := app.CompleteForShell("fish", []string{"--ver"})

		assert.Zero(t, slicex.Map(result.Items, func(item predict.Item) string { return item.Value }))
	})

	t.Run("why candidate present when enabled", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SimpleAppCLI]().EnableWhy()

		result, _ := app.CompleteForShell("fish", []string{"--wh"})

		assert.Equal(t, []string{"--why"}, slicex.Map(result.Items, func(item predict.Item) string { return item.Value }))
	})

	t.Run("why candidate absent by default", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SimpleAppCLI]()

		result, _ := app.CompleteForShell("fish", []string{"--wh"})

		assert.Zero(t, slicex.Map(result.Items, func(item predict.Item) string { return item.Value }))
	})

	t.Run("completion candidate present when enabled", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SimpleAppCLI]().EnableCompletion()

		result, _ := app.CompleteForShell("fish", []string{"--co"})

		assert.Equal(t, []string{"--completion"}, slicex.Map(result.Items, func(item predict.Item) string { return item.Value }))
	})

	t.Run("completion candidate absent by default", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SimpleAppCLI]()

		result, _ := app.CompleteForShell("fish", []string{"--co"})

		assert.Zero(t, slicex.Map(result.Items, func(item predict.Item) string { return item.Value }))
	})

	t.Run("hidden flag yields no candidate", func(t *testing.T) {
		t.Parallel()

		app := conga.New[whyCLI]()

		result, _ := app.CompleteForShell("fish", []string{"--sec"})

		assert.Zero(t, slicex.Map(result.Items, func(item predict.Item) string { return item.Value }))
	})
}
