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
)

type bootstrapSubcommand struct {
	Profile  conga.OptionalFlag[string] `bootstrap:"true"`
	SubOther conga.OptionalFlag[string] `name:"sub-other"`
}

func (c *bootstrapSubcommand) Run(_ context.Context, _ *conga.Session) error { return nil }

// bootstrapObservation records bootstrapCLI's bootstrap-time state for
// assertions after the run.
type bootstrapObservation struct {
	dir          string
	taskfile     string
	verbose      bool
	tags         []string
	count        int
	tasks        []string
	other        string
	otherSet     bool
	profile      string
	subOther     string
	subOtherSet  bool
	self         *bootstrapCLI
	compLine     string
	compLineOK   bool
	contextValue string
}

type bootstrapCLI struct {
	obs bootstrapObservation

	Dir      conga.OptionalFlag[string]   `bootstrap:"true" env:"CONGA_TEST_BOOTSTRAP_DIR" name:"dir"      short:"d"`
	Taskfile conga.OptionalFlag[string]   `bootstrap:"true" default:"Taskfile.yml"         name:"taskfile"`
	Verbose  conga.OptionalFlag[bool]     `bootstrap:"true" name:"verbose"                 short:"v"`
	Tags     conga.OptionalFlag[[]string] `bootstrap:"true" name:"tag"`
	Count    conga.Counter                `bootstrap:"true" name:"count"                   short:"c"`
	Other    conga.OptionalFlag[string]   `name:"other"`

	Deploy conga.Command[bootstrapSubcommand]
	Task   conga.Command[bootstrapTaskCLI]
}

// bootstrapTaskCLI is the leaf that owns the task positional arguments; a
// command that branches cannot declare positionals itself.
type bootstrapTaskCLI struct {
	Tasks conga.OptionalArg[[]string] `bootstrap:"true" name:"task" sep:"none"`
}

// Run is the no-op task execution hook.
func (c *bootstrapTaskCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

func (c *bootstrapCLI) Bootstrap(ctx context.Context, handle *conga.Bootstrap) error {
	contextValue, _ := ctx.Value(ctxKey{}).(string)

	c.obs = bootstrapObservation{
		dir:          c.Dir.Get(),
		taskfile:     c.Taskfile.Get(),
		verbose:      c.Verbose.Get(),
		tags:         c.Tags.Get(),
		count:        c.Count.Get(),
		tasks:        c.Task.Get().Tasks.Get(),
		other:        c.Other.Get(),
		otherSet:     c.Other.IsSet(),
		profile:      c.Deploy.Get().Profile.Get(),
		subOther:     c.Deploy.Get().SubOther.Get(),
		subOtherSet:  c.Deploy.Get().SubOther.IsSet(),
		self:         c,
		contextValue: contextValue,
	}
	c.obs.compLine, c.obs.compLineOK = handle.LookupEnv("COMP_LINE")

	return nil
}

func (c *bootstrapCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

func TestBootstrapper_CompletionReceivesCallerContext(t *testing.T) {
	t.Parallel()

	root := &bootstrapCLI{}

	app := conga.New(root).
		EnableCompletion().
		Args([]string{"__complete", "zsh", ""}).
		Stdout(io.Discard)

	ctx := context.WithValue(t.Context(), ctxKey{}, "injected-value")

	err := app.RunContext(ctx)

	assert.NoError(t, err)
	assert.Equal(t, "injected-value", root.obs.contextValue)
}

func TestBootstrapper_BootstrapFlags(t *testing.T) {
	t.Setenv("CONGA_TEST_BOOTSTRAP_DIR", "env-dir-overridden")

	root := &bootstrapCLI{}

	app := conga.New(root).
		Args([]string{"--dir", "cli-dir", "-v", "--tag", "one,two", "-ccc", "--other", "hidden", "task", "build", "LIST=a,b"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "cli-dir", root.obs.dir)
	assert.Equal(t, "Taskfile.yml", root.obs.taskfile)
	assert.True(t, root.obs.verbose)
	assert.Equal(t, []string{"one", "two"}, root.obs.tags)
	assert.Equal(t, 3, root.obs.count)
	assert.Equal(t, []string{"build", "LIST=a,b"}, root.obs.tasks)
	assert.Equal(t, "", root.obs.other)
	assert.False(t, root.obs.otherSet)
}

func TestBootstrapper_BootstrapEnvFallback(t *testing.T) {
	t.Setenv("CONGA_TEST_BOOTSTRAP_DIR", "env-dir")

	root := &bootstrapCLI{}

	app := conga.New(root).
		Args([]string{"--taskfile", "Custom.yml"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "env-dir", root.obs.dir)
}

func TestBootstrapper_BootstrapSubcommand(t *testing.T) {
	t.Parallel()

	root := &bootstrapCLI{}

	app := conga.New(root).
		Args([]string{"deploy", "--profile", "prod", "--sub-other", "hidden"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "prod", root.obs.profile)
	assert.Equal(t, "", root.obs.subOther)
	assert.False(t, root.obs.subOtherSet)
}

type helpBootstrapCLI struct {
	noopRunner

	Dir   conga.OptionalFlag[string] `bootstrap:"true" default:"default-dir" name:"dir"`
	Count conga.OptionalFlag[int]    `bootstrap:"true" name:"count"`

	obs struct {
		dir        string
		dirSet     bool
		count      int
		countIsSet bool
	}
}

func (c *helpBootstrapCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.obs.dir = c.Dir.Get()
	c.obs.dirSet = c.Dir.IsSet()
	c.obs.count = c.Count.Get()
	c.obs.countIsSet = c.Count.IsSet()

	return nil
}

func TestBootstrapper_CompletionShowsFailedBootstrapFieldUnset(t *testing.T) {
	t.Parallel()

	root := &helpBootstrapCLI{}

	app := conga.New(root).
		EnableCompletion().
		Args([]string{"__complete", "zsh", "--count", "not-a-number", ""})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "default-dir", root.obs.dir)
	assert.True(t, root.obs.dirSet)
	assert.Equal(t, 0, root.obs.count)
	assert.False(t, root.obs.countIsSet)
}

func TestBootstrapper_CLIBindingErrorKeepsUsageClassification(t *testing.T) {
	t.Parallel()

	app := conga.New[helpBootstrapCLI]().
		Args([]string{"--count", "not-a-number"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid integer value "not-a-number" for flag --count`, err.Error())
}

func TestBootstrapper_CompletionUsesTypedBootstrapFieldsAndRestores(t *testing.T) {
	t.Parallel()

	root := &bootstrapCLI{}

	app := conga.New(root).
		EnableCompletion().
		Args([]string{"__complete", "zsh", "--dir", "completion-dir", "build", ""})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "completion-dir", root.obs.dir)
	assert.Equal(t, "", root.Dir.Get())
	assert.False(t, root.Dir.IsSet())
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

func TestBootstrapper_CompletionRawArgsMatchRunView(t *testing.T) {
	t.Parallel()

	root := &rawBootstrapCLI{}

	app := conga.New(root).
		EnableCompletion().
		Args([]string{"__complete", "zsh", "run", "extra", ""})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, []string{"run", "extra"}, root.observedRaw)
}

func TestBootstrapper_TypedRootReceivesCallerInstance(t *testing.T) {
	t.Parallel()

	root := &bootstrapCLI{}

	app := conga.New(root).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, root, root.obs.self)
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

func TestBootstrapper_BootstrapDashArgs(t *testing.T) {
	t.Parallel()

	root := &dashBootstrapCLI{}

	app := conga.New(root).
		Args([]string{"--", "one", "two"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, []string{"one", "two"}, root.observedTrail)
}

func TestBootstrapper_BootstrapRawArgs(t *testing.T) {
	t.Parallel()

	root := &rawBootstrapCLI{}

	app := conga.New(root).
		Args([]string{"build", "extra"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, []string{"build", "extra"}, root.observedRaw)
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

func TestBootstrapper_BootstrapArgumentPosition(t *testing.T) {
	t.Parallel()

	root := &argBootstrapCLI{}

	app := conga.New(root).
		Args([]string{"one", "two"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "", root.observedFirst)
	assert.False(t, root.observedFirstSet)
	assert.Equal(t, "two", root.observedSecond)
}

func TestBootstrapper_CompletionLookupEnvUsesInjectedLookup(t *testing.T) {
	t.Parallel()

	root := &bootstrapCLI{}

	app := conga.New(root).
		EnableCompletion()

	line := "app --dir completion-dir"

	_, _ = app.CompleteCompLineForShell("fish", line, len(line))

	assert.True(t, root.obs.compLineOK)
	assert.Equal(t, line, root.obs.compLine)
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

// TestBootstrapper_DotenvFeatureGateAttribution pins the issue #68 acceptance
// path: a bootstrap flag selects the directory, .env there enables a gated
// feature, and --why attributes the feature and the env-sourced flag to that
// .env file.
func TestBootstrapper_DotenvFeatureGateAttribution(t *testing.T) {
	t.Chdir(t.TempDir())

	err := os.WriteFile(".env", []byte("CONGA_TEST_DOTENV_FEATURES=force-all=true\nCONGA_TEST_DOTENV_HOST=from-dotenv\n"), 0o600)
	assert.NoError(t, err)

	var stdout bytes.Buffer

	cli := &dotenvCLI{}

	app := conga.New(cli).
		EnableFeatures().
		EnableWhy().
		SetenvFunc(t.Setenv).
		Stdout(&stdout).
		Args([]string{"--force-all", "--why"})

	err = app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Features.Get().ForceAll)
	assert.Equal(t, "from-dotenv", cli.Host.Get())
	assert.Equal(t, conga.SourceEnv, cli.Host.Source())

	output := stdout.String()

	assert.Contains(t, output, "--force-all")
	assert.Contains(t, output, "env (.env)")
}

type dotenvPrecedenceCLI struct {
	noopRunner

	Dir conga.OptionalFlag[string] `bootstrap:"true" default:"." name:"dir"`
}

func (c *dotenvPrecedenceCLI) Bootstrap(_ context.Context, b *conga.Bootstrap) error {
	return b.Dotenv(filepath.Join(c.Dir.Get(), ".env"))
}

// TestBootstrapper_DotenvPrecedence pins the shared-origins rule: a host
// environment variable is never overwritten, while a file loaded by
// Bootstrap.Dotenv overrides a key an earlier App.Dotenv file set.
//

func TestBootstrapper_DotenvPrecedence(t *testing.T) {
	t.Setenv("CONGA_TEST_PRECEDENCE_HOST", "host-value")

	dir := t.TempDir()
	t.Chdir(dir)

	err := os.WriteFile(".env", []byte("CONGA_TEST_PRECEDENCE_KEY=from-cwd\nCONGA_TEST_PRECEDENCE_HOST=from-cwd\n"), 0o600)
	assert.NoError(t, err)

	sub := filepath.Join(dir, "sub")
	err = os.MkdirAll(sub, 0o755)
	assert.NoError(t, err)
	err = os.WriteFile(filepath.Join(sub, ".env"), []byte("CONGA_TEST_PRECEDENCE_KEY=from-sub\n"), 0o600)
	assert.NoError(t, err)

	cli := &dotenvPrecedenceCLI{}

	app := bootstrapApp(cli).
		Dotenv().
		SetenvFunc(t.Setenv).
		Args([]string{"--dir", "sub"})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "from-sub", os.Getenv("CONGA_TEST_PRECEDENCE_KEY"))
	assert.Equal(t, "host-value", os.Getenv("CONGA_TEST_PRECEDENCE_HOST"))
}

type dotenvErrorCLI struct {
	noopRunner

	load func(*conga.Bootstrap) error
}

func (c *dotenvErrorCLI) Bootstrap(_ context.Context, b *conga.Bootstrap) error {
	return c.load(b)
}

// TestBootstrapper_DotenvErrorsReturnedAsIs pins that both dotenv methods
// return their failure unchanged. The message carries no prefix, and the
// underlying I/O error stays reachable.
func TestBootstrapper_DotenvErrorsReturnedAsIs(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing.env")

	malformed := filepath.Join(t.TempDir(), ".env")
	err := os.WriteFile(malformed, []byte("BROKEN LINE\n"), 0o600)
	assert.NoError(t, err)

	tests := []struct {
		name    string
		load    func(*conga.Bootstrap) error
		message string
		cause   error
	}{
		{
			name:    "dotenv malformed",
			load:    func(b *conga.Bootstrap) error { return b.Dotenv(malformed) },
			message: fmt.Sprintf(".env file %q, line 1: missing '=' in statement", malformed),
		},
		{
			name:    "dotenv explicit missing",
			load:    func(b *conga.Bootstrap) error { return b.DotenvExplicit(missing) },
			message: fmt.Sprintf(".env file %q does not exist", missing),
			cause:   fs.ErrNotExist,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cli := &dotenvErrorCLI{load: test.load}

			app := bootstrapApp(cli).Args([]string{})

			err := app.Run()

			assert.Error(t, err)
			assert.Equal(t, test.message, err.Error())
			assertx.NotErrorAs[*conga.UsageError](t, err)

			if test.cause != nil {
				assert.IsError(t, err, test.cause)
			}
		})
	}
}

type bootstrapCWDDotenvCLI struct {
	noopRunner
}

func (c *bootstrapCWDDotenvCLI) Bootstrap(_ context.Context, b *conga.Bootstrap) error {
	return b.Dotenv()
}

// TestBootstrapper_DotenvDefaultsToCWDHierarchy pins the documented zero-path
// behavior: an argument-less Bootstrap.Dotenv probes .env then .env.local in
// the current working directory, so the local file wins.
func TestBootstrapper_DotenvDefaultsToCWDHierarchy(t *testing.T) {
	t.Chdir(t.TempDir())

	err := os.WriteFile(".env", []byte("CONGA_TEST_CWD_DOTENV=from-base\n"), 0o600)
	assert.NoError(t, err)

	err = os.WriteFile(".env.local", []byte("CONGA_TEST_CWD_DOTENV=from-local\n"), 0o600)
	assert.NoError(t, err)

	cli := &bootstrapCWDDotenvCLI{}

	app := bootstrapApp(cli).
		SetenvFunc(t.Setenv).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "from-local", os.Getenv("CONGA_TEST_CWD_DOTENV"))
}

func TestBootstrapper_CompletionSubcommandRestoresSelection(t *testing.T) {
	t.Parallel()

	root := &bootstrapCLI{}

	app := conga.New(root).
		EnableCompletion().
		Args([]string{"__complete", "zsh", "deploy", "--profile", "prod", ""})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "prod", root.obs.profile)
	assert.False(t, root.Deploy.IsSelected())
}

type bootstrapFileContentCLI struct {
	Seed conga.OptionalFlag[conga.FileContent] `bootstrap:"true" name:"seed"`
}

func (c *bootstrapFileContentCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return nil
}

func (c *bootstrapFileContentCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type bootstrapFileContentSliceCLI struct {
	Seeds conga.OptionalFlag[[]conga.FileContent] `bootstrap:"true" name:"seed"`
}

func (c *bootstrapFileContentSliceCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return nil
}

func (c *bootstrapFileContentSliceCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func TestBootstrapper_FileContentFieldRejected(t *testing.T) {
	t.Parallel()

	app := conga.New[bootstrapFileContentCLI]().Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `struct bootstrapFileContentCLI field Seed: tag "bootstrap" is not supported on conga.FileContent`, err.Error())
	assert.Equal(t, `bootstrap fields are parsed twice and FileContent reads its file while parsing`, errlines.Note(err))
	assert.Equal(t, `use conga.File and read it in Bootstrap`, errlines.Hint(err))
}

type bootstrapConfigNoEnvCLI struct {
	noopRunner
	documentBootstrapper

	Profile conga.OptionalFlag[string] `bootstrap:"true" default:"dev"`
}

type bootstrapConfigOneEnvCLI struct {
	noopRunner
	documentBootstrapper

	Profile conga.OptionalFlag[string] `bootstrap:"true" default:"dev" env:"PROBE_PROFILE"`
}

type bootstrapConfigMultiEnvCLI struct {
	noopRunner
	documentBootstrapper

	Profile conga.OptionalFlag[string] `bootstrap:"true" default:"dev" env:"PROBE_PROFILE,APP_PROFILE"`
}

type bootstrapConfigEnvDashCLI struct {
	noopRunner
	documentBootstrapper

	Profile conga.OptionalFlag[string] `bootstrap:"true" default:"dev" env:"-"`
}

type bootstrapConfigExplicitDashCLI struct {
	noopRunner
	documentBootstrapper

	Profile conga.OptionalFlag[string] `bootstrap:"true" config:"-" default:"dev" env:"PROBE_PROFILE"`
}

func TestBootstrapper_BootstrapConfigKeyRejected(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		run     func(t *testing.T) (int, error)
		message string
		hint    string
		origins []string
	}{
		{
			name: "no env surface",
			run: func(t *testing.T) (int, error) {
				t.Helper()

				cli := &bootstrapConfigNoEnvCLI{doc: documentWith(func(document *conga.ConfigDocument) {
					document.From("probe").String("profile", "prod")
				})}
				app := bootstrapApp(cli).Name("app").Args([]string{})
				err := app.Run()

				return app.ExitCode(err), err
			},
			message: `key "profile" can't be set in a config file`,
			hint:    "use --profile",
			origins: []string{"set by probe"},
		},
		{
			name: "one env var",
			run: func(t *testing.T) (int, error) {
				t.Helper()

				cli := &bootstrapConfigOneEnvCLI{doc: documentWith(func(document *conga.ConfigDocument) {
					document.From("profiles.yaml").Scope("dev").String("profile", "prod")
				})}
				app := bootstrapApp(cli).Name("app").Args([]string{})
				err := app.Run()

				return app.ExitCode(err), err
			},
			message: `key "profile" can't be set in a config file`,
			hint:    "use --profile or PROBE_PROFILE",
			origins: []string{"set by profiles.yaml › dev"},
		},
		{
			name: "several env vars",
			run: func(t *testing.T) (int, error) {
				t.Helper()

				cli := &bootstrapConfigMultiEnvCLI{doc: documentWith(func(document *conga.ConfigDocument) {
					document.From("probe").String("profile", "prod")
				})}
				app := bootstrapApp(cli).Name("app").Args([]string{})
				err := app.Run()

				return app.ExitCode(err), err
			},
			message: `key "profile" can't be set in a config file`,
			hint:    "use --profile or PROBE_PROFILE or APP_PROFILE",
			origins: []string{"set by probe"},
		},
		{
			name: "env excluded",
			run: func(t *testing.T) (int, error) {
				t.Helper()

				cli := &bootstrapConfigEnvDashCLI{doc: documentWith(func(document *conga.ConfigDocument) {
					document.From("probe").String("profile", "prod")
				})}
				app := bootstrapApp(cli).Name("app").Args([]string{})
				err := app.Run()

				return app.ExitCode(err), err
			},
			message: `key "profile" can't be set in a config file`,
			hint:    "use --profile",
			origins: []string{"set by probe"},
		},
		{
			name: "explicit config dash still reports bootstrap",
			run: func(t *testing.T) (int, error) {
				t.Helper()

				cli := &bootstrapConfigExplicitDashCLI{doc: documentWith(func(document *conga.ConfigDocument) {
					document.From("probe").String("profile", "prod")
				})}
				app := bootstrapApp(cli).Name("app").Args([]string{})
				err := app.Run()

				return app.ExitCode(err), err
			},
			message: `key "profile" can't be set in a config file`,
			hint:    "use --profile or PROBE_PROFILE",
			origins: []string{"set by probe"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			exitCode, err := test.run(t)

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 1, exitCode)
			assert.Equal(t, test.message, err.Error())
			assert.Equal(t, "it is read before config files load", errlines.Note(err))
			assert.Equal(t, test.hint, errlines.Hint(err))
			assert.Equal(t, test.origins, errlines.Origins(err))
		})
	}
}

type bootstrapConfigSubcommand struct {
	noopRunner

	Profile conga.OptionalFlag[string] `bootstrap:"true" default:"dev" env:"PROBE_PROFILE"`
}

type bootstrapConfigSubcommandCLI struct {
	noopRunner
	documentBootstrapper

	Deploy conga.Command[bootstrapConfigSubcommand]
}

func TestBootstrapper_BootstrapConfigKeyRejectedOnSubcommand(t *testing.T) {
	t.Parallel()

	cli := &bootstrapConfigSubcommandCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("probe").Section("deploy").String("profile", "prod")
	})}

	app := bootstrapApp(cli).Name("app").Args([]string{"deploy"})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `key "deploy.profile" can't be set in a config file`, err.Error())
	assert.Equal(t, "it is read before config files load", errlines.Note(err))
	assert.Equal(t, "use --profile or PROBE_PROFILE", errlines.Hint(err))
	assert.Equal(t, []string{"set by probe"}, errlines.Origins(err))
}

func TestBootstrapper_BootstrapConfigFileKeyRejected(t *testing.T) {
	t.Chdir(t.TempDir())

	assert.NoError(t, os.WriteFile("probe.json", []byte(`{"profile": "prod"}`), 0o600))

	cli := &bootstrapConfigOneEnvCLI{}

	app := bootstrapApp(cli).
		Name("app").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit("probe.json")).
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `key "profile" can't be set in a config file`, err.Error())
	assert.Equal(t, "it is read before config files load", errlines.Note(err))
	assert.Equal(t, "use --profile or PROBE_PROFILE", errlines.Hint(err))
	assert.Equal(t, []string{`config file "probe.json", line 1, column 2`}, errlines.Origins(err))
}

func TestBootstrapper_BootstrapNearMissKeySuggestsNothing(t *testing.T) {
	t.Parallel()

	cli := &bootstrapConfigOneEnvCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("probe").String("profil", "prod")
	})}

	app := bootstrapApp(cli).Name("app").Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown key "profil" in command "app"`, err.Error())
	assert.Equal(t, "", errlines.Hint(err))
}

type bootstrapFlagNamedSubcommand struct {
	noopRunner
}

type bootstrapFlagNamedSubcommandCLI struct {
	noopRunner
	documentBootstrapper

	DeployFlag conga.OptionalFlag[string] `bootstrap:"true" name:"deploy"`
	Deploy     conga.Command[bootstrapFlagNamedSubcommand]
}

func TestBootstrapper_BootstrapFlagNamedLikeSubcommandAllowed(t *testing.T) {
	t.Parallel()

	cli := &bootstrapFlagNamedSubcommandCLI{}

	app := bootstrapApp(cli).
		Name("app").
		RegisterDecoder(".json", json.Decode).
		Args([]string{"deploy"})

	err := app.Run()

	assert.NoError(t, err)
}

type bootstrapBindingCLI struct {
	noopRunner

	Profile conga.OptionalFlag[string] `bootstrap:"true" default:"dev" env:"PROBE_PROFILE"`

	observed string
}

func (c *bootstrapBindingCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.observed = c.Profile.Get()

	return nil
}

func TestBootstrapper_BootstrapBindingCLIUnchanged(t *testing.T) {
	t.Parallel()

	cli := &bootstrapBindingCLI{}

	app := bootstrapApp(cli).Args([]string{"--profile", "cli-value"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "cli-value", cli.observed)
	assert.Equal(t, "cli-value", cli.Profile.Get())
	assert.Equal(t, conga.SourceCLI, cli.Profile.Source())
}

func TestBootstrapper_BootstrapBindingDefaultUnchanged(t *testing.T) {
	t.Parallel()

	cli := &bootstrapBindingCLI{}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "dev", cli.observed)
	assert.Equal(t, "dev", cli.Profile.Get())
	assert.Equal(t, conga.SourceDefault, cli.Profile.Source())
}

func TestBootstrapper_BootstrapBindingEnvUnchanged(t *testing.T) {
	t.Setenv("PROBE_PROFILE", "env-value")

	cli := &bootstrapBindingCLI{}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "env-value", cli.observed)
	assert.Equal(t, "env-value", cli.Profile.Get())
	assert.Equal(t, conga.SourceEnv, cli.Profile.Source())
}

func TestBootstrapper_FileContentSliceFieldRejected(t *testing.T) {
	t.Parallel()

	app := conga.New[bootstrapFileContentSliceCLI]().Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `struct bootstrapFileContentSliceCLI field Seeds: tag "bootstrap" is not supported on conga.FileContent`, err.Error())
	assert.Equal(t, `bootstrap fields are parsed twice and FileContent reads its file while parsing`, errlines.Note(err))
	assert.Equal(t, `use conga.File and read it in Bootstrap`, errlines.Hint(err))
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
