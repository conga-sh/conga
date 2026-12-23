package conga_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
)

type bootstrapFlagsCLI struct {
	noopRunner

	Dir     conga.OptionalFlag[string]   `bootstrap:"true" default:"."    env:"CONGA_TEST_FLAGS_DIR" name:"dir" short:"d"`
	Verbose conga.OptionalFlag[bool]     `bootstrap:"true" name:"verbose" short:"v"`
	Tags    conga.OptionalFlag[[]string] `bootstrap:"true" name:"tag"`
	Count   conga.Counter                `bootstrap:"true" name:"count"   short:"c"`
	Other   conga.OptionalFlag[string]   `name:"other"`

	seenDir      string
	seenVerbose  bool
	seenTags     []string
	seenCount    int
	seenOther    string
	seenOtherSet bool
}

func (c *bootstrapFlagsCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.seenDir = c.Dir.Get()
	c.seenVerbose = c.Verbose.Get()
	c.seenTags = c.Tags.Get()
	c.seenCount = c.Count.Get()
	c.seenOther = c.Other.Get()
	c.seenOtherSet = c.Other.IsSet()

	return nil
}

func TestBootstrapper_Flags(t *testing.T) {
	t.Parallel()

	t.Run("command line", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapFlagsCLI{}

		app := conga.New(cli).
			Args([]string{
				"-d", "cli-dir",
				"-v",
				"--tag", "one,two",
				"-ccc",
			})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "cli-dir", cli.seenDir)
		assert.True(t, cli.seenVerbose)
		assert.Equal(t, []string{"one", "two"}, cli.seenTags)
		assert.Equal(t, 3, cli.seenCount)
		assert.Equal(t, "cli-dir", cli.Dir.Get())
		assert.Equal(t, conga.SourceCLI, cli.Dir.Source())
		assert.True(t, cli.Verbose.Get())
		assert.Equal(t, []string{"one", "two"}, cli.Tags.Get())
		assert.Equal(t, 3, cli.Count.Get())
	})

	t.Run("default", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapFlagsCLI{}

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, ".", cli.seenDir)
		assert.Equal(t, ".", cli.Dir.Get())
		assert.Equal(t, conga.SourceDefault, cli.Dir.Source())
	})

	t.Run("untagged flag is unset during bootstrap", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapFlagsCLI{}

		app := conga.New(cli).
			Args([]string{"--other", "late"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "", cli.seenOther)
		assert.False(t, cli.seenOtherSet)
		assert.Equal(t, "late", cli.Other.Get())
		assert.True(t, cli.Other.IsSet())
	})
}

func TestBootstrapper_Flags_Sequential(t *testing.T) {
	t.Run("environment", func(t *testing.T) {
		t.Setenv("CONGA_TEST_FLAGS_DIR", "env-dir")

		cli := &bootstrapFlagsCLI{}

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "env-dir", cli.seenDir)
		assert.Equal(t, "env-dir", cli.Dir.Get())
		assert.Equal(t, conga.SourceEnv, cli.Dir.Source())
	})

	t.Run("command line overrides the environment", func(t *testing.T) {
		t.Setenv("CONGA_TEST_FLAGS_DIR", "env-dir-overridden")

		cli := &bootstrapFlagsCLI{}

		app := conga.New(cli).
			Args([]string{"--dir", "cli-dir"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "cli-dir", cli.seenDir)
		assert.Equal(t, "cli-dir", cli.Dir.Get())
		assert.Equal(t, conga.SourceCLI, cli.Dir.Source())
	})
}

type argBootstrapCLI struct {
	noopRunner

	First  conga.OptionalArg[string] `name:"first"`
	Second conga.OptionalArg[string] `bootstrap:"true" name:"second"`

	observedFirst    string
	observedFirstSet bool
	observedSecond   string
}

func (c *argBootstrapCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.observedFirst = c.First.Get()
	c.observedFirstSet = c.First.IsSet()
	c.observedSecond = c.Second.Get()

	return nil
}

type dashBootstrapCLI struct {
	noopRunner

	Trail         conga.DashArgs `bootstrap:"true" name:"trail"`
	observedTrail []string
}

func (c *dashBootstrapCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.observedTrail = c.Trail.Get()

	return nil
}

type rawBootstrapCLI struct {
	noopRunner

	Raw         conga.RawArgs `bootstrap:"true" name:"raw"`
	observedRaw []string
}

func (c *rawBootstrapCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.observedRaw = c.Raw.Get()

	return nil
}

func TestBootstrapper_Arguments(t *testing.T) {
	t.Parallel()

	t.Run("positional argument", func(t *testing.T) {
		t.Parallel()

		cli := &argBootstrapCLI{}

		app := conga.New(cli).
			Args([]string{"one", "two"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "", cli.observedFirst)
		assert.False(t, cli.observedFirstSet)
		assert.Equal(t, "two", cli.observedSecond)
	})

	t.Run("dash args", func(t *testing.T) {
		t.Parallel()

		cli := &dashBootstrapCLI{}

		app := conga.New(cli).
			Args([]string{"--", "one", "two"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"one", "two"}, cli.observedTrail)
	})

	t.Run("raw args", func(t *testing.T) {
		t.Parallel()

		cli := &rawBootstrapCLI{}

		app := conga.New(cli).
			Args([]string{"build", "extra"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"build", "extra"}, cli.observedRaw)
	})

	t.Run("completion raw args match run view", func(t *testing.T) {
		t.Parallel()

		cli := &rawBootstrapCLI{}

		app := conga.New(cli).
			EnableCompletion().
			Args([]string{"__complete", "zsh", "run", "extra", ""}).
			Stdout(io.Discard)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"run", "extra"}, cli.observedRaw)
		assert.Zero(t, cli.Raw.Get())
		assert.False(t, cli.Raw.IsSet())
	})
}

type bootstrapSubcommandTarget struct {
	noopRunner

	Profile conga.OptionalFlag[string]  `bootstrap:"true"`
	Region  conga.OptionalFlag[string]  `name:"region"`
	Targets conga.OptionalArg[[]string] `bootstrap:"true" name:"target" sep:"none"`
}

type bootstrapSubcommandCLI struct {
	noopRunner

	Deploy conga.Command[bootstrapSubcommandTarget]

	seenProfile   string
	seenRegion    string
	seenRegionSet bool
	seenTargets   []string
}

func (c *bootstrapSubcommandCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.seenProfile = c.Deploy.Get().Profile.Get()
	c.seenRegion = c.Deploy.Get().Region.Get()
	c.seenRegionSet = c.Deploy.Get().Region.IsSet()
	c.seenTargets = c.Deploy.Get().Targets.Get()

	return nil
}

func TestBootstrapper_Subcommand(t *testing.T) {
	t.Parallel()

	t.Run("flags", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapSubcommandCLI{}

		app := conga.New(cli).
			Args([]string{
				"deploy",
				"--profile", "prod",
				"--region", "eu",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "prod", cli.seenProfile)
		assert.Equal(t, "", cli.seenRegion)
		assert.False(t, cli.seenRegionSet)
	})

	t.Run("positional list", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapSubcommandCLI{}

		app := conga.New(cli).
			Args([]string{"deploy", "build", "LIST=a,b"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"build", "LIST=a,b"}, cli.seenTargets)
	})

	t.Run("completion restores selection", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapSubcommandCLI{}

		app := conga.New(cli).
			EnableCompletion().
			Args([]string{
				"__complete",
				"zsh",
				"deploy",
				"--profile", "prod",
				"",
			}).
			Stdout(io.Discard)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "prod", cli.seenProfile)
		assert.False(t, cli.Deploy.IsSelected())
	})
}

type bootstrapCompletionCLI struct {
	noopRunner

	Dir   conga.OptionalFlag[string] `bootstrap:"true" default:"default-dir" name:"dir"`
	Count conga.OptionalFlag[int]    `bootstrap:"true" name:"count"`

	seenDir      string
	seenDirSet   bool
	seenCount    int
	seenCountSet bool
}

func (c *bootstrapCompletionCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.seenDir = c.Dir.Get()
	c.seenDirSet = c.Dir.IsSet()
	c.seenCount = c.Count.Get()
	c.seenCountSet = c.Count.IsSet()

	return nil
}

type bootstrapCompletionContextCLI struct {
	noopRunner

	seenContext string
}

func (c *bootstrapCompletionContextCLI) Bootstrap(ctx context.Context, _ *conga.Bootstrap) error {
	c.seenContext, _ = ctx.Value(ctxKey{}).(string)

	return nil
}

func TestBootstrapper_Completion(t *testing.T) {
	t.Parallel()

	t.Run("uses typed bootstrap fields and restores", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapCompletionCLI{}

		app := conga.New(cli).
			EnableCompletion().
			Args([]string{
				"__complete",
				"zsh",
				"--dir", "completion-dir",
				"build",
				"",
			}).
			Stdout(io.Discard)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "completion-dir", cli.seenDir)
		assert.Equal(t, "", cli.Dir.Get())
		assert.False(t, cli.Dir.IsSet())
	})

	t.Run("shows failed bootstrap field unset", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapCompletionCLI{}

		app := conga.New(cli).
			EnableCompletion().
			Args([]string{
				"__complete",
				"zsh",
				"--count", "not-a-number",
				"",
			}).
			Stdout(io.Discard)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "default-dir", cli.seenDir)
		assert.True(t, cli.seenDirSet)
		assert.Equal(t, 0, cli.seenCount)
		assert.False(t, cli.seenCountSet)
	})

	t.Run("receives caller context", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapCompletionContextCLI{}

		app := conga.New(cli).
			EnableCompletion().
			Args([]string{"__complete", "zsh", ""}).
			Stdout(io.Discard)

		ctx := context.WithValue(t.Context(), ctxKey{}, "injected-value")

		err := app.RunContext(ctx)

		assert.NoError(t, err)
		assert.Equal(t, "injected-value", cli.seenContext)
	})
}

type dotenvPrecedenceCLI struct {
	noopRunner

	Dir conga.OptionalFlag[string] `bootstrap:"true" default:"." name:"dir"`
}

func (c *dotenvPrecedenceCLI) Bootstrap(_ context.Context, b *conga.Bootstrap) error {
	return b.Dotenv(filepath.Join(c.Dir.Get(), ".env"))
}

type dotenvExplicitCLI struct {
	noopRunner

	EnvFile conga.OptionalFlag[string] `bootstrap:"true" name:"env-file"`
}

func (c *dotenvExplicitCLI) Bootstrap(_ context.Context, b *conga.Bootstrap) error {
	return b.DotenvExplicit(c.EnvFile.Get())
}

// TestBootstrapper_Dotenv pins that both dotenv methods return their failure
// unchanged: the message carries no prefix, and the underlying I/O error stays
// reachable.
func TestBootstrapper_Dotenv(t *testing.T) {
	t.Parallel()

	t.Run("malformed", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		malformed := filepath.Join(dir, ".env")
		assert.NoError(t, os.WriteFile(malformed, []byte("BROKEN LINE\n"), 0o600))

		app := conga.New[dotenvPrecedenceCLI]().
			Args([]string{"--dir", dir})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, fmt.Sprintf(".env file %q, line 1: missing '=' in statement", malformed), err.Error())
		assertx.NotErrorAs[*conga.UsageError](t, err)
	})

	t.Run("missing explicit", func(t *testing.T) {
		t.Parallel()

		missing := filepath.Join(t.TempDir(), "missing.env")

		app := conga.New[dotenvExplicitCLI]().
			Args([]string{"--env-file", missing})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, fmt.Sprintf(".env file %q does not exist", missing), err.Error())
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.IsError(t, err, fs.ErrNotExist)
	})
}

type dotenvExplicitRepeatableCLI struct {
	noopRunner

	EnvFile conga.OptionalFlag[[]string] `bootstrap:"true"                      name:"env-file"`
	Host    conga.OptionalFlag[string]   `env:"CONGA_TEST_DOTENV_EXPLICIT_HOST" name:"host"`
	Port    conga.OptionalFlag[int]      `env:"CONGA_TEST_DOTENV_EXPLICIT_PORT" name:"port"`
}

func (c *dotenvExplicitRepeatableCLI) Bootstrap(_ context.Context, b *conga.Bootstrap) error {
	return b.DotenvExplicit(c.EnvFile.Get()...)
}

func TestBootstrapper_DotenvExplicit_RepeatableFlag(t *testing.T) {
	t.Run("no env-file returns an error without loading default files", func(t *testing.T) {
		t.Chdir(t.TempDir())

		err := os.WriteFile(".env", []byte("CONGA_TEST_DOTENV_EXPLICIT_PORT=5150\n"), 0o600)
		assert.NoError(t, err)
		err = os.WriteFile(".env.local", []byte("CONGA_TEST_DOTENV_EXPLICIT_PORT=5151\n"), 0o600)
		assert.NoError(t, err)

		app := conga.New[dotenvExplicitRepeatableCLI]().
			SetenvFunc(t.Setenv).
			Args([]string{})

		err = app.Run()

		assert.Error(t, err)
		assert.Equal(t, "Bootstrap.DotenvExplicit called with no paths", err.Error())
		assertx.NoErrorCause(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", app.UsageBlock(err))

		diagnostic := conga.DiagnosticOf(err)
		assert.Zero(t, diagnostic.Origins())
		assert.Equal(t, "", diagnostic.Note())
		assert.Equal(t, "", diagnostic.Hint())

		_, set := os.LookupEnv("CONGA_TEST_DOTENV_EXPLICIT_PORT")
		assert.False(t, set)
	})

	t.Run("multiple env-file flags load in order", func(t *testing.T) {
		t.Chdir(t.TempDir())

		err := os.WriteFile(".env", []byte("CONGA_TEST_DOTENV_EXPLICIT_PORT=5150\n"), 0o600)
		assert.NoError(t, err)
		err = os.WriteFile(".env.local", []byte("CONGA_TEST_DOTENV_EXPLICIT_PORT=5151\n"), 0o600)
		assert.NoError(t, err)
		err = os.WriteFile(
			"first.env",
			[]byte("CONGA_TEST_DOTENV_EXPLICIT_HOST=first.example\nCONGA_TEST_DOTENV_EXPLICIT_PORT=6001\n"),
			0o600,
		)
		assert.NoError(t, err)
		err = os.WriteFile("second.env", []byte("CONGA_TEST_DOTENV_EXPLICIT_PORT=6002\n"), 0o600)
		assert.NoError(t, err)

		cli := &dotenvExplicitRepeatableCLI{}
		app := conga.New(cli).
			SetenvFunc(t.Setenv).
			Args([]string{
				"--env-file", "first.env",
				"--env-file", "second.env",
			})

		err = app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "first.example", cli.Host.Get())
		assert.Equal(t, conga.SourceEnv, cli.Host.Source())
		assert.Equal(t, 6002, cli.Port.Get())
		assert.Equal(t, conga.SourceEnv, cli.Port.Source())
	})
}

type dotenvExplicitRequiredCLI struct {
	noopRunner

	EnvFile conga.RequiredFlag[[]string] `bootstrap:"true"                          name:"env-file"`
	Port    conga.OptionalFlag[int]      `env:"CONGA_TEST_DOTENV_EXPLICIT_REQ_PORT" name:"port"`
}

func (c *dotenvExplicitRequiredCLI) Bootstrap(_ context.Context, b *conga.Bootstrap) error {
	return b.DotenvExplicit(c.EnvFile.Get()...)
}

type dotenvExplicitRequiredCheckedCLI struct {
	noopRunner

	EnvFile conga.RequiredFlag[[]string] `bootstrap:"true"                          name:"env-file"`
	Port    conga.OptionalFlag[int]      `env:"CONGA_TEST_DOTENV_EXPLICIT_REQ_PORT" name:"port"`
}

func (c *dotenvExplicitRequiredCheckedCLI) Bootstrap(_ context.Context, b *conga.Bootstrap) error {
	if !c.EnvFile.IsSet() {
		return nil
	}

	return b.DotenvExplicit(c.EnvFile.Get()...)
}

func TestBootstrapper_DotenvExplicit_RequiredRepeatableFlag(t *testing.T) {
	t.Run("without IsSet check fails in bootstrap", func(t *testing.T) {
		t.Chdir(t.TempDir())

		err := os.WriteFile(".env", []byte("CONGA_TEST_DOTENV_EXPLICIT_REQ_PORT=5150\n"), 0o600)
		assert.NoError(t, err)
		err = os.WriteFile(".env.local", []byte("CONGA_TEST_DOTENV_EXPLICIT_REQ_PORT=5151\n"), 0o600)
		assert.NoError(t, err)

		app := conga.New[dotenvExplicitRequiredCLI]().
			Name("app").
			SetenvFunc(t.Setenv).
			Args([]string{})

		err = app.Run()

		assert.Error(t, err)
		assert.Equal(t, "Bootstrap.DotenvExplicit called with no paths", err.Error())
		assertx.NoErrorCause(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", app.UsageBlock(err))

		diagnostic := conga.DiagnosticOf(err)
		assert.Zero(t, diagnostic.Origins())
		assert.Equal(t, "", diagnostic.Note())
		assert.Equal(t, "", diagnostic.Hint())

		_, set := os.LookupEnv("CONGA_TEST_DOTENV_EXPLICIT_REQ_PORT")
		assert.False(t, set)
	})

	t.Run("with IsSet check reports missing required flag", func(t *testing.T) {
		t.Chdir(t.TempDir())

		err := os.WriteFile(".env", []byte("CONGA_TEST_DOTENV_EXPLICIT_REQ_PORT=5150\n"), 0o600)
		assert.NoError(t, err)
		err = os.WriteFile(".env.local", []byte("CONGA_TEST_DOTENV_EXPLICIT_REQ_PORT=5151\n"), 0o600)
		assert.NoError(t, err)

		app := conga.New[dotenvExplicitRequiredCheckedCLI]().
			Name("app").
			SetenvFunc(t.Setenv).
			Args([]string{})

		err = app.Run()

		assert.Error(t, err)
		assert.Equal(t, "flag --env-file is required", err.Error())
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(
			t,
			"Usage:\n  app --env-file=STRING,... [flags]\n\nRun 'app --help' for more information.",
			app.UsageBlock(err),
		)

		_, set := os.LookupEnv("CONGA_TEST_DOTENV_EXPLICIT_REQ_PORT")
		assert.False(t, set)
	})
}

type dotenvExplicitFeatures struct {
	ForceAll bool `name:"force-all"`
}

type dotenvExplicitCompletionCLI struct {
	noopRunner

	EnvFile  conga.OptionalFlag[[]string]           `bootstrap:"true"                             name:"env-file"`
	Features conga.Features[dotenvExplicitFeatures] `envprefix:"CONGA_TEST_DOTENV_EXPLICIT_FEAT_" flag:"feature-gates"`
	ForceAll conga.OptionalFlag[bool]               `feature:"force-all"`
}

func (c *dotenvExplicitCompletionCLI) Bootstrap(_ context.Context, b *conga.Bootstrap) error {
	return b.DotenvExplicit(c.EnvFile.Get()...)
}

func TestBootstrapper_DotenvExplicit_CompletionToleratesNoPaths(t *testing.T) {
	t.Chdir(t.TempDir())

	err := os.WriteFile(".env", []byte("CONGA_TEST_DOTENV_EXPLICIT_FEAT_FORCE_ALL=1\n"), 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(".env.local", []byte("CONGA_TEST_DOTENV_EXPLICIT_FEAT_FORCE_ALL=1\n"), 0o600)
	assert.NoError(t, err)

	app := conga.New[dotenvExplicitCompletionCLI]().
		Name("app").
		EnableCompletion().
		EnableFeatures().
		SetenvFunc(t.Setenv)

	result, _ := app.CompleteForShell("bash", []string{"--"})

	values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
	assert.Equal(t, []string{"--env-file", "--feature-gates", "--help", "--version", "--completion"}, values)

	_, set := os.LookupEnv("CONGA_TEST_DOTENV_EXPLICIT_FEAT_FORCE_ALL")
	assert.False(t, set)
}

type bootstrapCWDDotenvCLI struct {
	noopRunner
}

func (c *bootstrapCWDDotenvCLI) Bootstrap(_ context.Context, b *conga.Bootstrap) error {
	return b.Dotenv()
}

type dotenvFeatures struct {
	ForceAll bool `name:"force-all"`
}

type dotenvCLI struct {
	noopRunner

	Dir conga.OptionalFlag[string] `bootstrap:"true" default:"." name:"dir"`

	Features conga.Features[dotenvFeatures] `config:"experiments" env:"CONGA_TEST_DOTENV_FEATURES" flag:"feature-gates"`
	ForceAll conga.OptionalFlag[bool]       `feature:"force-all"`

	Host conga.OptionalFlag[string] `env:"CONGA_TEST_DOTENV_HOST"`
}

func (c *dotenvCLI) Bootstrap(_ context.Context, b *conga.Bootstrap) error {
	return b.Dotenv(filepath.Join(c.Dir.Get(), ".env"))
}

// TestBootstrapper_Dotenv_Sequential pins the shared-origins rule (a file
// loaded by Bootstrap.Dotenv overrides App.Dotenv and never overwrites a host
// environment variable), the zero-argument CWD hierarchy, and --why
// attribution.
func TestBootstrapper_Dotenv_Sequential(t *testing.T) {
	t.Run("overrides a variable set by App.Dotenv", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)

		err := os.WriteFile(".env", []byte("CONGA_TEST_OVERRIDE_KEY=from-cwd\nCONGA_TEST_OVERRIDE_CWD=from-cwd\n"), 0o600)
		assert.NoError(t, err)

		err = os.MkdirAll("sub", 0o755)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join("sub", ".env"), []byte("CONGA_TEST_OVERRIDE_KEY=from-sub\n"), 0o600)
		assert.NoError(t, err)

		app := conga.New[dotenvPrecedenceCLI]().
			Dotenv().
			SetenvFunc(t.Setenv).
			Args([]string{"--dir", "sub"})

		err = app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "from-sub", os.Getenv("CONGA_TEST_OVERRIDE_KEY"))
		assert.Equal(t, "from-cwd", os.Getenv("CONGA_TEST_OVERRIDE_CWD"))
	})

	t.Run("keeps a host variable", func(t *testing.T) {
		t.Setenv("CONGA_TEST_HOST_KEPT", "host-value")
		t.Chdir(t.TempDir())

		err := os.WriteFile(".env", []byte("CONGA_TEST_HOST_KEPT=from-cwd\nCONGA_TEST_HOST_CWD=from-cwd\n"), 0o600)
		assert.NoError(t, err)

		err = os.MkdirAll("sub", 0o755)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join("sub", ".env"), []byte("CONGA_TEST_HOST_KEPT=from-sub\nCONGA_TEST_HOST_SUB=from-sub\n"), 0o600)
		assert.NoError(t, err)

		app := conga.New[dotenvPrecedenceCLI]().
			Dotenv().
			SetenvFunc(t.Setenv).
			Args([]string{"--dir", "sub"})

		err = app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "host-value", os.Getenv("CONGA_TEST_HOST_KEPT"))
		assert.Equal(t, "from-cwd", os.Getenv("CONGA_TEST_HOST_CWD"))
		assert.Equal(t, "from-sub", os.Getenv("CONGA_TEST_HOST_SUB"))
	})

	t.Run("defaults to CWD hierarchy", func(t *testing.T) {
		t.Chdir(t.TempDir())

		err := os.WriteFile(".env", []byte("CONGA_TEST_CWD_DOTENV=from-base\nCONGA_TEST_CWD_BASE=from-base\n"), 0o600)
		assert.NoError(t, err)

		err = os.WriteFile(".env.local", []byte("CONGA_TEST_CWD_DOTENV=from-local\n"), 0o600)
		assert.NoError(t, err)

		app := conga.New[bootstrapCWDDotenvCLI]().
			SetenvFunc(t.Setenv).
			Args([]string{})

		err = app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "from-local", os.Getenv("CONGA_TEST_CWD_DOTENV"))
		assert.Equal(t, "from-base", os.Getenv("CONGA_TEST_CWD_BASE"))
	})

	t.Run("feature gate attribution", func(t *testing.T) {
		t.Chdir(t.TempDir())

		err := os.WriteFile(".env", []byte("CONGA_TEST_DOTENV_FEATURES=force-all=true\nCONGA_TEST_DOTENV_HOST=from-dotenv\n"), 0o600)
		assert.NoError(t, err)

		var buffer bytes.Buffer

		cli := &dotenvCLI{}

		app := conga.New(cli).
			EnableFeatures().
			EnableWhy().
			SetenvFunc(t.Setenv).
			Stdout(&buffer).
			Args([]string{
				"--force-all",
				"--why",
			})

		err = app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Features.Get().ForceAll)
		assert.Equal(t, "from-dotenv", cli.Host.Get())
		assert.Equal(t, conga.SourceEnv, cli.Host.Source())

		lines := strings.Split(buffer.String(), "\n")
		assert.SliceContains(t, lines, "  --force-all   true     cli          -                        force-all")
		assert.SliceContains(t, lines, "  --host        ██████   env (.env)   CONGA_TEST_DOTENV_HOST   host")
		assert.SliceContains(t, lines, "  force-all   true    env (.env)")
	})
}

type bootstrapConfigKeyCLI struct {
	noopRunner

	document *conga.ConfigDocument

	Profile conga.OptionalFlag[string] `bootstrap:"true"`
	Region  conga.OptionalFlag[string] `bootstrap:"true" env:"PROBE_REGION"`
	Zone    conga.OptionalFlag[string] `bootstrap:"true" env:"PROBE_ZONE,APP_ZONE"`
	Token   conga.OptionalFlag[string] `bootstrap:"true" env:"-"`
	Cluster conga.OptionalFlag[string] `bootstrap:"true" config:"-"                env:"PROBE_CLUSTER"`

	Deploy conga.Command[bootstrapConfigKeySubcommand]
}

type bootstrapConfigKeySubcommand struct {
	noopRunner

	Stage conga.OptionalFlag[string] `bootstrap:"true" env:"PROBE_STAGE"`
}

func (c *bootstrapConfigKeyCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	if c.document != nil {
		handle.SetConfig(c.document)
	}

	return nil
}

func assertBootstrapKeyError[T any](t *testing.T, app *conga.App[T], err error, key, hint string, origins []string) {
	t.Helper()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `key "`+key+`" can't be set in a config file`, err.Error())
	assert.Equal(t, "it is read before config files load", errlines.Note(err))
	assert.Equal(t, hint, errlines.Hint(err))
	assert.Equal(t, origins, errlines.Origins(err))
}

func TestBootstrapper_ConfigKeyRejected(t *testing.T) {
	t.Parallel()

	t.Run("flag with no environment variable", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("probe").String("profile", "prod")

		cli := &bootstrapConfigKeyCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			Args([]string{})

		err := app.Run()

		assertBootstrapKeyError(t, app, err, "profile", "use --profile", []string{"set by probe"})
	})

	t.Run("flag with one environment variable", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profiles.yaml").Scope("dev").String("region", "prod")

		cli := &bootstrapConfigKeyCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			Args([]string{})

		err := app.Run()

		assertBootstrapKeyError(t, app, err, "region", "use --region or PROBE_REGION", []string{"set by profiles.yaml › dev"})
	})

	t.Run("flag with several environment variables", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("probe").String("zone", "prod")

		cli := &bootstrapConfigKeyCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			Args([]string{})

		err := app.Run()

		assertBootstrapKeyError(t, app, err, "zone", "use --zone or PROBE_ZONE or APP_ZONE", []string{"set by probe"})
	})

	t.Run("flag with the environment excluded", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("probe").String("token", "prod")

		cli := &bootstrapConfigKeyCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			Args([]string{})

		err := app.Run()

		assertBootstrapKeyError(t, app, err, "token", "use --token", []string{"set by probe"})
	})

	t.Run("flag with the config file excluded still reports bootstrap", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("probe").String("cluster", "prod")

		cli := &bootstrapConfigKeyCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			Args([]string{})

		err := app.Run()

		assertBootstrapKeyError(t, app, err, "cluster", "use --cluster or PROBE_CLUSTER", []string{"set by probe"})
	})

	t.Run("flag of a subcommand", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("probe").Section("deploy").String("stage", "prod")

		cli := &bootstrapConfigKeyCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			Args([]string{"deploy"})

		err := app.Run()

		assertBootstrapKeyError(t, app, err, "deploy.stage", "use --stage or PROBE_STAGE", []string{"set by probe"})
	})

	t.Run("near miss of a flag name suggests nothing", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("probe").String("regio", "prod")

		cli := &bootstrapConfigKeyCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err, `unknown key "regio" in command "app"`, "", []string{"set by probe"})
	})
}

func TestBootstrapper_ConfigKeyRejected_Sequential(t *testing.T) {
	t.Run("key in a config file", func(t *testing.T) {
		t.Chdir(t.TempDir())

		assert.NoError(t, os.WriteFile("probe.json", []byte(`{"region": "prod"}`), 0o600))

		app := conga.New[bootstrapConfigKeyCLI]().
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit("probe.json")).
			Args([]string{})

		err := app.Run()

		assertBootstrapKeyError(t, app, err, "region", "use --region or PROBE_REGION", []string{`config file "probe.json", line 1, column 2`})
	})
}

type bootstrapFlagNamedSubcommand struct {
	noopRunner
}

type bootstrapFlagNamedSubcommandCLI struct {
	noopRunner

	DeployFlag conga.OptionalFlag[string] `bootstrap:"true" name:"deploy"`
	Deploy     conga.Command[bootstrapFlagNamedSubcommand]
}

func (c *bootstrapFlagNamedSubcommandCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return nil
}

func TestBootstrapper_FlagNamedLikeSubcommand(t *testing.T) {
	t.Parallel()

	cli := &bootstrapFlagNamedSubcommandCLI{}

	app := conga.New(cli).
		Name("app").
		RegisterDecoder(".json", json.Decode).
		Args([]string{
			"--deploy", "blue",
			"deploy",
		})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "blue", cli.DeployFlag.Get())
	assert.True(t, cli.Deploy.IsSelected())
}

type bootstrapFileContentCLI struct {
	noopRunner

	Seed conga.OptionalFlag[conga.FileContent] `bootstrap:"true" name:"seed"`
}

func (c *bootstrapFileContentCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return nil
}

type bootstrapFileContentSliceCLI struct {
	noopRunner

	Seeds conga.OptionalFlag[[]conga.FileContent] `bootstrap:"true" name:"seed"`
}

func (c *bootstrapFileContentSliceCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return nil
}

func TestBootstrapper_FileContentRejected(t *testing.T) {
	t.Parallel()

	t.Run("scalar", func(t *testing.T) {
		t.Parallel()

		app := conga.New[bootstrapFileContentCLI]().Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct bootstrapFileContentCLI field Seed: tag "bootstrap" is not supported on conga.FileContent`, err.Error())
		assert.Equal(t, `bootstrap fields are parsed twice and FileContent reads its file while parsing`, errlines.Note(err))
		assert.Equal(t, `use conga.File and read it in Bootstrap`, errlines.Hint(err))
	})

	t.Run("slice", func(t *testing.T) {
		t.Parallel()

		app := conga.New[bootstrapFileContentSliceCLI]().Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct bootstrapFileContentSliceCLI field Seeds: tag "bootstrap" is not supported on conga.FileContent`, err.Error())
		assert.Equal(t, `bootstrap fields are parsed twice and FileContent reads its file while parsing`, errlines.Note(err))
		assert.Equal(t, `use conga.File and read it in Bootstrap`, errlines.Hint(err))
	})
}

type taggedBootstrapEnv string

func (taggedBootstrapEnv) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "upper", Kind: conga.TagKindBool}}
}

func (e *taggedBootstrapEnv) UnmarshalText(text []byte) error {
	*e = taggedBootstrapEnv("plain:" + string(text))

	return nil
}

func (e *taggedBootstrapEnv) UnmarshalTextWithContext(text []byte, decodeContext conga.DecodeContext) error {
	if decodeContext.Tags.Bool("upper") {
		*e = taggedBootstrapEnv("UPPER:" + strings.ToUpper(string(text)))

		return nil
	}

	*e = taggedBootstrapEnv("plain:" + string(text))

	return nil
}

type bootstrapTaggedFlagsCLI struct {
	Scalar conga.OptionalFlag[taggedBootstrapEnv]            `bootstrap:"true" default:"dev"   name:"scalar" upper:"true"`
	Slice  conga.OptionalFlag[[]taggedBootstrapEnv]          `bootstrap:"true" default:"dev"   name:"slice"  upper:"true"`
	Map    conga.OptionalFlag[map[string]taggedBootstrapEnv] `bootstrap:"true" default:"k=dev" name:"map"    upper:"true"`

	bootScalar taggedBootstrapEnv
	bootSlice  []taggedBootstrapEnv
	bootMap    map[string]taggedBootstrapEnv
	runScalar  taggedBootstrapEnv
	runSlice   []taggedBootstrapEnv
	runMap     map[string]taggedBootstrapEnv
}

func (c *bootstrapTaggedFlagsCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.bootScalar = c.Scalar.Get()
	c.bootSlice = slices.Clone(c.Slice.Get())
	c.bootMap = maps.Clone(c.Map.Get())

	return nil
}

func (c *bootstrapTaggedFlagsCLI) Run(_ context.Context, _ *conga.Session) error {
	c.runScalar = c.Scalar.Get()
	c.runSlice = slices.Clone(c.Slice.Get())
	c.runMap = maps.Clone(c.Map.Get())

	return nil
}

type bootstrapTaggedScalarArgCLI struct {
	Item conga.OptionalArg[taggedBootstrapEnv] `bootstrap:"true" default:"dev" upper:"true"`

	boot taggedBootstrapEnv
	run  taggedBootstrapEnv
}

func (c *bootstrapTaggedScalarArgCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.boot = c.Item.Get()

	return nil
}

func (c *bootstrapTaggedScalarArgCLI) Run(_ context.Context, _ *conga.Session) error {
	c.run = c.Item.Get()

	return nil
}

type bootstrapTaggedSliceArgCLI struct {
	Items conga.OptionalArg[[]taggedBootstrapEnv] `bootstrap:"true" default:"dev" upper:"true"`

	boot []taggedBootstrapEnv
	run  []taggedBootstrapEnv
}

func (c *bootstrapTaggedSliceArgCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.boot = slices.Clone(c.Items.Get())

	return nil
}

func (c *bootstrapTaggedSliceArgCLI) Run(_ context.Context, _ *conga.Session) error {
	c.run = slices.Clone(c.Items.Get())

	return nil
}

type bootstrapTaggedMapArgCLI struct {
	Items conga.OptionalArg[map[string]taggedBootstrapEnv] `bootstrap:"true" default:"k=dev" upper:"true"`

	boot map[string]taggedBootstrapEnv
	run  map[string]taggedBootstrapEnv
}

func (c *bootstrapTaggedMapArgCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.boot = maps.Clone(c.Items.Get())

	return nil
}

func (c *bootstrapTaggedMapArgCLI) Run(_ context.Context, _ *conga.Session) error {
	c.run = maps.Clone(c.Items.Get())

	return nil
}

func TestBootstrapper_FieldTagsPreservedAcrossShapes(t *testing.T) {
	t.Parallel()

	t.Run("flags default", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapTaggedFlagsCLI{}
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, taggedBootstrapEnv("UPPER:DEV"), cli.bootScalar)
		assert.Equal(t, cli.runScalar, cli.bootScalar)
		assert.Equal(t, []taggedBootstrapEnv{"UPPER:DEV"}, cli.bootSlice)
		assert.Equal(t, cli.runSlice, cli.bootSlice)
		assert.Equal(t, map[string]taggedBootstrapEnv{"k": "UPPER:DEV"}, cli.bootMap)
		assert.Equal(t, cli.runMap, cli.bootMap)
	})

	t.Run("flags token", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapTaggedFlagsCLI{}
		app := conga.New(cli).Args([]string{
			"--scalar", "prod",
			"--slice", "prod,qa",
			"--map", "k=prod",
		})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, taggedBootstrapEnv("UPPER:PROD"), cli.bootScalar)
		assert.Equal(t, cli.runScalar, cli.bootScalar)
		assert.Equal(t, []taggedBootstrapEnv{"UPPER:PROD", "UPPER:QA"}, cli.bootSlice)
		assert.Equal(t, cli.runSlice, cli.bootSlice)
		assert.Equal(t, map[string]taggedBootstrapEnv{"k": "UPPER:PROD"}, cli.bootMap)
		assert.Equal(t, cli.runMap, cli.bootMap)
	})

	t.Run("scalar arg default", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapTaggedScalarArgCLI{}
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, taggedBootstrapEnv("UPPER:DEV"), cli.boot)
		assert.Equal(t, cli.run, cli.boot)
	})

	t.Run("scalar arg token", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapTaggedScalarArgCLI{}
		app := conga.New(cli).Args([]string{"prod"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, taggedBootstrapEnv("UPPER:PROD"), cli.boot)
		assert.Equal(t, cli.run, cli.boot)
	})

	t.Run("slice arg default", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapTaggedSliceArgCLI{}
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []taggedBootstrapEnv{"UPPER:DEV"}, cli.boot)
		assert.Equal(t, cli.run, cli.boot)
	})

	t.Run("slice arg token", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapTaggedSliceArgCLI{}
		app := conga.New(cli).Args([]string{"prod", "qa"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []taggedBootstrapEnv{"UPPER:PROD", "UPPER:QA"}, cli.boot)
		assert.Equal(t, cli.run, cli.boot)
	})

	t.Run("map arg default", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapTaggedMapArgCLI{}
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[string]taggedBootstrapEnv{"k": "UPPER:DEV"}, cli.boot)
		assert.Equal(t, cli.run, cli.boot)
	})

	t.Run("map arg token", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapTaggedMapArgCLI{}
		app := conga.New(cli).Args([]string{"k=prod"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[string]taggedBootstrapEnv{"k": "UPPER:PROD"}, cli.boot)
		assert.Equal(t, cli.run, cli.boot)
	})
}

type bootstrapIntArgCLI struct {
	Port conga.OptionalArg[int] `bootstrap:"true"`

	bootstrapped bool
}

func (c *bootstrapIntArgCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.bootstrapped = true

	return nil
}

func (c *bootstrapIntArgCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

type bootstrapIntArgDefaultCLI struct {
	Count conga.OptionalArg[int] `bootstrap:"true" default:"x"`

	bootstrapped bool
}

func (c *bootstrapIntArgDefaultCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.bootstrapped = true

	return nil
}

func (c *bootstrapIntArgDefaultCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

func TestBootstrapper_ArgConversionFailure(t *testing.T) {
	t.Parallel()

	t.Run("token", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapIntArgCLI{}
		app := conga.New(cli).Name("app").Args([]string{"abc"})

		err := app.RunContext(t.Context())

		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid integer value "abc" for argument <port>`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, "app", usage.CommandPath())
		assert.Equal(t, 2, usage.ExitCode())
		assert.Equal(t, "", app.UsageBlock(err))
		assert.False(t, cli.bootstrapped)
	})

	t.Run("default", func(t *testing.T) {
		t.Parallel()

		cli := &bootstrapIntArgDefaultCLI{}
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid integer value "x" for argument <count>`, err.Error())
		assert.Equal(t, []string{"default value"}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.False(t, cli.bootstrapped)
	})
}
