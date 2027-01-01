package conga_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
)

type bootGateFeatures struct {
	Canary bool
	Beta   bool
	Legacy bool
	Stable bool `default:"true"`
}

// bootGateHooked is a command that counts its Bootstrap and Run calls.
type bootGateHooked struct {
	Region conga.OptionalFlag[string]

	bootstraps int
	runs       int
}

func (c *bootGateHooked) Bootstrap(context.Context, *conga.Bootstrap) error {
	c.bootstraps++

	return nil
}

func (c *bootGateHooked) Run(context.Context, *conga.Session) error {
	c.runs++

	return nil
}

type bootGateAdmin struct {
	Users conga.Command[bootGateHooked]
}

type bootGateOffCLI struct {
	Features conga.Features[bootGateFeatures] `flag:"feature-gates"`

	Deploy conga.Command[bootGateHooked] `feature:"canary"`
	Admin  conga.Command[bootGateAdmin]  `feature:"canary"`
	Purge  conga.Command[bootGateHooked] `feature:"!legacy"`
	Sync   conga.Command[bootGateHooked] `feature:"canary,!legacy"`

	bootstraps int
}

func (c *bootGateOffCLI) Bootstrap(context.Context, *conga.Bootstrap) error {
	c.bootstraps++

	return nil
}

// assertGateError asserts the usage error of a command line that names a
// gated-off command.
func assertGateError[T any](t *testing.T, app *conga.App[T], err error, message string) {
	t.Helper()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, message, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 2, app.ExitCode(err))
}

func TestFeature_BootstrapSkipsGatedOffCommand(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		args    []string
		message string
	}{
		{name: "gate on the command", args: []string{"deploy"}, message: `command "deploy" requires feature "canary"`},
		{name: "gate on the parent", args: []string{"admin", "users"}, message: `command "admin" requires feature "canary"`},
		{
			name: "negated gate", args: []string{"--feature-gates", "legacy=true", "purge"},
			message: `command "purge" requires feature "legacy" to be off`,
		},
		{
			name: "first of two terms off", args: []string{"sync"},
			message: `command "sync" requires feature "canary" on and "legacy" off`,
		},
		{
			name: "second of two terms off", args: []string{"--feature-gates", "canary=true,legacy=true", "sync"},
			message: `command "sync" requires feature "canary" on and "legacy" off`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var cli bootGateOffCLI

			app := conga.New(&cli).
				Name("tool").
				EnableFeatures().
				Args(test.args)

			err := app.RunContext(t.Context())

			assertGateError(t, app, err, test.message)
			assert.Equal(t, 1, cli.bootstraps)
			assert.Equal(t, 0, cli.Deploy.Get().bootstraps)
			assert.Equal(t, 0, cli.Admin.Get().Users.Get().bootstraps)
			assert.Equal(t, 0, cli.Purge.Get().bootstraps)
			assert.Equal(t, 0, cli.Sync.Get().bootstraps)
		})
	}
}

// bootGateDotenvDeploy loads deploy.env from its own hook.
type bootGateDotenvDeploy struct {
	Region conga.OptionalFlag[string]

	bootstraps int
	runs       int
}

func (c *bootGateDotenvDeploy) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	c.bootstraps++

	return handle.Dotenv("deploy.env")
}

func (c *bootGateDotenvDeploy) Run(context.Context, *conga.Session) error {
	c.runs++

	return nil
}

// bootGateSourcesCLI lets every source decide the gates. Its root hook supplies
// a document for --profile canary and loads .env.
type bootGateSourcesCLI struct {
	ConfigFile conga.ConfigFile
	Features   conga.Features[bootGateFeatures] `config:"experiments" env:"CONGA_TEST_BOOT_GATE" flag:"feature-gates"`

	Profile conga.OptionalFlag[string] `bootstrap:"true"`

	Deploy conga.Command[bootGateHooked]       `feature:"canary"`
	Status conga.Command[bootGateHooked]       `feature:"stable"`
	Fetch  conga.Command[bootGateDotenvDeploy] `feature:"canary"`
	Lint   conga.Command[bootGateHooked]

	bootstraps int
}

func (c *bootGateSourcesCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	c.bootstraps++

	if c.Profile.Get() == "canary" {
		document := &conga.ConfigDocument{}
		document.From("profile").Section("experiments").Bool("canary", true)
		handle.SetConfig(document)
	}

	return handle.Dotenv()
}

// bootGateSourcesApp sets app up to run in a fresh working directory holding files, with
// that directory as the config search path.
func bootGateSourcesApp(t *testing.T, app *conga.App[bootGateSourcesCLI], files map[string]string, args []string) *conga.App[bootGateSourcesCLI] {
	t.Helper()

	dir := t.TempDir()
	t.Chdir(dir)

	for name, content := range files {
		assert.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}

	return app.
		Name("tool").
		EnvPrefix("CONGA_TEST_BOOT_").
		EnableFeatures().
		EnableCompletion().
		EnableWhy().
		SetenvFunc(t.Setenv).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(dir)).
		Args(args)
}

func TestFeature_BootstrapRunsWhenGateIsOn(t *testing.T) {
	const canaryOn = `{"experiments": {"canary": true}}`

	tests := []struct {
		name  string
		files map[string]string
		env   string
		args  []string
	}{
		{name: "config file", files: map[string]string{"config.json": canaryOn}, args: []string{"deploy"}},
		{
			name: "config file named by the root .env file",
			files: map[string]string{
				".env":        "CONGA_TEST_BOOT_CONFIG=named.json\n",
				"named.json":  canaryOn,
				"config.json": `{}`,
			},
			args: []string{"deploy"},
		},
		{name: "root document", args: []string{"--profile", "canary", "deploy"}},
		{name: "root .env file", files: map[string]string{".env": "CONGA_TEST_BOOT_GATE=canary=true\n"}, args: []string{"deploy"}},
		{name: "environment", env: "canary=true", args: []string{"deploy"}},
		{name: "command line", args: []string{"--feature-gates", "canary=true", "deploy"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.env != "" {
				t.Setenv("CONGA_TEST_BOOT_GATE", test.env)
			}

			var cli bootGateSourcesCLI

			app := bootGateSourcesApp(t, conga.New(&cli), test.files, test.args)

			err := app.RunContext(t.Context())

			assert.NoError(t, err)
			assert.Equal(t, 1, cli.bootstraps)
			assert.Equal(t, 1, cli.Deploy.Get().bootstraps)
			assert.Equal(t, 1, cli.Deploy.Get().runs)
		})
	}

	t.Run("default", func(t *testing.T) {
		var cli bootGateSourcesCLI

		app := bootGateSourcesApp(t, conga.New(&cli), nil, []string{"status"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 1, cli.bootstraps)
		assert.Equal(t, 1, cli.Status.Get().bootstraps)
		assert.Equal(t, 1, cli.Status.Get().runs)
	})
}

//nolint:paralleltest // bootGateSourcesApp changes the working directory and the environment.
func TestFeature_BootstrapCommandLineTurnsOffConfigGate(t *testing.T) {
	var cli bootGateSourcesCLI

	files := map[string]string{"config.json": `{"experiments": {"canary": true}}`}
	app := bootGateSourcesApp(t, conga.New(&cli), files, []string{"--feature-gates", "canary=false", "deploy"})

	err := app.RunContext(t.Context())

	assertGateError(t, app, err, `command "deploy" requires feature "canary"`)
	assert.Equal(t, 1, cli.bootstraps)
	assert.Equal(t, 0, cli.Deploy.Get().bootstraps)
}

type bootGateDocumentDeploy struct {
	noopRunner

	bootstraps int
}

func (c *bootGateDocumentDeploy) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	c.bootstraps++

	document := &conga.ConfigDocument{}
	document.From("deploy").Section("experiments").Bool("canary", true)
	handle.SetConfig(document)

	return nil
}

type bootGateDocumentCLI struct {
	Features conga.Features[bootGateFeatures] `config:"experiments" flag:"feature-gates"`

	Deploy conga.Command[bootGateDocumentDeploy] `feature:"canary"`
}

func TestFeature_BootstrapCannotTurnOnItsOwnGate(t *testing.T) {
	t.Parallel()

	t.Run("document", func(t *testing.T) {
		t.Parallel()

		var cli bootGateDocumentCLI

		app := conga.New(&cli).
			Name("tool").
			EnableFeatures().
			Args([]string{"deploy"})

		err := app.RunContext(t.Context())

		assertGateError(t, app, err, `command "deploy" requires feature "canary"`)
		assert.Equal(t, 0, cli.Deploy.Get().bootstraps)
	})
}

//nolint:paralleltest // bootGateSourcesApp changes the working directory and the environment.
func TestFeature_BootstrapCannotTurnOnItsOwnGate_Sequential(t *testing.T) {
	t.Run(".env file", func(t *testing.T) {
		var cli bootGateSourcesCLI

		files := map[string]string{"deploy.env": "CONGA_TEST_BOOT_GATE=canary=true\n"}
		app := bootGateSourcesApp(t, conga.New(&cli), files, []string{"fetch"})

		err := app.RunContext(t.Context())

		assertGateError(t, app, err, `command "fetch" requires feature "canary"`)
		assert.Equal(t, 0, cli.Fetch.Get().bootstraps)
	})
}

// TestFeature_BootstrapLoadsConfigFileNamedByGatedHook pins that the files are
// read again after the hooks, so a .env file loaded by the gated command's own
// hook can name the config file.
//
//nolint:paralleltest // bootGateSourcesApp changes the working directory and the environment.
func TestFeature_BootstrapLoadsConfigFileNamedByGatedHook(t *testing.T) {
	var cli bootGateSourcesCLI

	files := map[string]string{
		"deploy.env": "CONGA_TEST_BOOT_CONFIG=named.json\n",
		"named.json": `{"fetch": {"region": "eu"}}`,
	}
	app := bootGateSourcesApp(t, conga.New(&cli), files, []string{"--feature-gates", "canary=true", "fetch"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, 1, cli.Fetch.Get().bootstraps)
	assert.Equal(t, "eu", cli.Fetch.Get().Region.Get())
}

type bootGateUnreachableDeploy struct {
	noopRunner

	bootstraps int
}

func (c *bootGateUnreachableDeploy) Bootstrap(context.Context, *conga.Bootstrap) error {
	c.bootstraps++

	return errors.New("cannot reach the canary registry")
}

type bootGateUnreachableCLI struct {
	Features conga.Features[bootGateFeatures] `flag:"feature-gates"`

	Deploy conga.Command[bootGateUnreachableDeploy] `feature:"canary"`
}

func TestFeature_BootstrapFailureDoesNotHideGateError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "run", args: []string{"deploy"}},
		{name: "--help", args: []string{"deploy", "--help"}},
		{name: "--why", args: []string{"deploy", "--why"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var (
				buffer bytes.Buffer
				cli    bootGateUnreachableCLI
			)

			app := conga.New(&cli).
				Name("tool").
				EnableFeatures().
				EnableWhy().
				Stdout(&buffer).
				Args(test.args)

			err := app.RunContext(t.Context())

			assertGateError(t, app, err, `command "deploy" requires feature "canary"`)
			assert.Equal(t, 0, cli.Deploy.Get().bootstraps)
			assert.Equal(t, "", buffer.String())
		})
	}
}

type bootGateRevokingDeploy struct {
	noopRunner

	Migrate conga.Command[bootGateHooked]

	bootstraps int
}

func (c *bootGateRevokingDeploy) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	c.bootstraps++

	document := &conga.ConfigDocument{}
	document.From("deploy").Section("experiments").Bool("stable", false)
	handle.SetConfig(document)

	return nil
}

type bootGateRevokingCLI struct {
	Features conga.Features[bootGateFeatures] `config:"experiments" flag:"feature-gates"`

	Deploy conga.Command[bootGateRevokingDeploy] `feature:"stable"`
}

func TestFeature_BootstrapTurnsOffItsOwnGate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "the gated command", args: []string{"deploy"}},
		{name: "an ungated command below it", args: []string{"deploy", "migrate"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var cli bootGateRevokingCLI

			app := conga.New(&cli).
				Name("tool").
				EnableFeatures().
				Args(test.args)

			err := app.RunContext(t.Context())

			assertGateError(t, app, err, `command "deploy" requires feature "stable"`)
			assert.Equal(t, 1, cli.Deploy.Get().bootstraps)
			assert.Equal(t, 0, cli.Deploy.Get().Migrate.Get().bootstraps)
		})
	}
}

//nolint:paralleltest // bootGateSourcesApp changes the working directory and the environment.
func TestFeature_BootstrapWithMalformedConfigFile(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		calls int
	}{
		{name: "gate on from the command line", args: []string{"--feature-gates", "canary=true", "deploy"}, calls: 1},
		{name: "gate off", args: []string{"deploy"}, calls: 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var cli bootGateSourcesCLI

			app := bootGateSourcesApp(t, conga.New(&cli), map[string]string{"config.json": `{`}, test.args)

			err := app.RunContext(t.Context())

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)

			dir, dirErr := os.Getwd()
			assert.NoError(t, dirErr)
			assert.Equal(t, `cannot parse config file "`+filepath.Join(dir, "config.json")+`": line 1, column 2: unexpected EOF`, err.Error())
			assert.Zero(t, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, test.calls, cli.Deploy.Get().bootstraps)
		})
	}
}

// TestFeature_BootstrapIgnoresRejectedFeatureSettings covers an unknown name and
// an invalid value from the command line, the environment, and a config file,
// each with and without another valid key turning the gate on. The run fails on
// the rejected setting either way.
func TestFeature_BootstrapIgnoresRejectedFeatureSettings(t *testing.T) {
	const (
		unknownInFile = `{"experiments": {"bogus": true}}`
		invalidInFile = `{"experiments": {"beta": "maybe"}}`

		// An unknown name discards the file, and an invalid value only itself.
		unknownBesideGate = `{"experiments": {"canary": true, "bogus": true}}`
		invalidBesideGate = `{"experiments": {"canary": true, "beta": "maybe"}}`
	)

	tests := []struct {
		name    string
		env     string
		file    string
		args    []string
		message string
		origin  string
		note    string
		usage   bool
		exit    int
		calls   int
	}{
		{
			name: "unknown name on the command line, gate off", args: []string{"--feature-gates", "bogus=true", "deploy"},
			message: `unknown feature "bogus"`, usage: true, exit: 2, calls: 0,
		},
		{
			name: "unknown name on the command line, gate on", args: []string{"--feature-gates", "bogus=true,canary=true", "deploy"},
			message: `unknown feature "bogus"`, usage: true, exit: 2, calls: 1,
		},
		{
			name: "invalid value on the command line, gate off", args: []string{"--feature-gates", "beta=maybe", "deploy"},
			message: `invalid boolean value "maybe" for feature "beta"`, note: "expected true or false (or 1 or 0)",
			usage: true, exit: 2, calls: 0,
		},
		{
			name: "invalid value on the command line, gate on", args: []string{"--feature-gates", "beta=maybe,canary=true", "deploy"},
			message: `invalid boolean value "maybe" for feature "beta"`, note: "expected true or false (or 1 or 0)",
			usage: true, exit: 2, calls: 1,
		},
		{
			name: "unknown name in the environment, gate off", env: "bogus=true", args: []string{"deploy"},
			message: `unknown feature "bogus"`, origin: "environment variable CONGA_TEST_BOOT_GATE", exit: 1, calls: 0,
		},
		{
			name: "unknown name in the environment, gate on", env: "bogus=true,canary=true", args: []string{"deploy"},
			message: `unknown feature "bogus"`, origin: "environment variable CONGA_TEST_BOOT_GATE", exit: 1, calls: 1,
		},
		{
			name: "invalid value in the environment, gate off", env: "beta=maybe", args: []string{"deploy"},
			message: `invalid boolean value "maybe" for feature "beta"`,
			origin:  "environment variable CONGA_TEST_BOOT_GATE", note: "expected true or false (or 1 or 0)",
			exit: 1, calls: 0,
		},
		{
			name: "invalid value in the environment, gate on", env: "beta=maybe,canary=true", args: []string{"deploy"},
			message: `invalid boolean value "maybe" for feature "beta"`,
			origin:  "environment variable CONGA_TEST_BOOT_GATE", note: "expected true or false (or 1 or 0)",
			exit: 1, calls: 1,
		},
		{
			name: "unknown name in a config file, gate off", file: unknownInFile, args: []string{"deploy"},
			message: `unknown feature "bogus" in section "experiments"`, origin: `config file "CONFIG_PATH", line 1, column 18`, exit: 1, calls: 0,
		},
		{
			name: "unknown name in a config file, gate on", file: unknownInFile, args: []string{"--feature-gates", "canary=true", "deploy"},
			message: `unknown feature "bogus" in section "experiments"`, origin: `config file "CONFIG_PATH", line 1, column 18`, exit: 1, calls: 1,
		},
		{
			name: "unknown name in the config file that turns the gate on", file: unknownBesideGate, args: []string{"deploy"},
			message: `unknown feature "bogus" in section "experiments"`, origin: `config file "CONFIG_PATH", line 1, column 34`, exit: 1, calls: 0,
		},
		{
			name: "invalid value in the config file that turns the gate on", file: invalidBesideGate, args: []string{"deploy"},
			message: `invalid boolean value "maybe" for feature "beta"`, note: "expected true or false (or 1 or 0)",
			origin: `config key "experiments.beta" in config file "CONFIG_PATH", line 1, column 42`,
			exit:   1, calls: 1,
		},
		{
			name: "invalid value in a config file, gate off", file: invalidInFile, args: []string{"deploy"},
			message: `invalid boolean value "maybe" for feature "beta"`, note: "expected true or false (or 1 or 0)",
			origin: `config key "experiments.beta" in config file "CONFIG_PATH", line 1, column 26`,
			exit:   1, calls: 0,
		},
		{
			name: "invalid value in a config file, gate on", file: invalidInFile, args: []string{"--feature-gates", "canary=true", "deploy"},
			message: `invalid boolean value "maybe" for feature "beta"`, note: "expected true or false (or 1 or 0)",
			origin: `config key "experiments.beta" in config file "CONFIG_PATH", line 1, column 26`,
			exit:   1, calls: 1,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.env != "" {
				t.Setenv("CONGA_TEST_BOOT_GATE", test.env)
			}

			files := map[string]string{}
			if test.file != "" {
				files["config.json"] = test.file
			}

			var cli bootGateSourcesCLI

			app := bootGateSourcesApp(t, conga.New(&cli), files, test.args)

			err := app.RunContext(t.Context())

			assert.Error(t, err)
			assert.Equal(t, test.message, err.Error())

			// CONFIG_PATH stands for the file in the temporary directory.
			dir, dirErr := os.Getwd()
			assert.NoError(t, dirErr)

			origins := strings.Join(errlines.Origins(err), "\n")
			assert.Equal(t, test.origin, strings.ReplaceAll(origins, filepath.Join(dir, "config.json"), "CONFIG_PATH"))
			assert.Equal(t, test.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			_, usage := errors.AsType[*conga.UsageError](err)
			assert.Equal(t, test.usage, usage)
			assert.Equal(t, test.exit, app.ExitCode(err))
			assert.Equal(t, test.calls, cli.Deploy.Get().bootstraps)
		})
	}
}

// bootGateLevelDeploy rejects a level above 2 in its hook.
type bootGateLevelDeploy struct {
	noopRunner

	Level conga.OptionalFlag[int] `bootstrap:"true"`

	bootstraps int
}

func (c *bootGateLevelDeploy) Bootstrap(context.Context, *conga.Bootstrap) error {
	c.bootstraps++

	if c.Level.Get() > 2 {
		return errors.New("no canary level above 2")
	}

	return nil
}

type bootGateLevelCLI struct {
	Features conga.Features[bootGateFeatures] `flag:"feature-gates"`

	Deploy conga.Command[bootGateLevelDeploy] `feature:"canary"`
}

func TestFeature_BootstrapFlagErrorOutranksGate(t *testing.T) {
	t.Parallel()

	var cli bootGateLevelCLI

	app := conga.New(&cli).
		Name("tool").
		EnableFeatures().
		Args([]string{"deploy", "--level", "x"})

	err := app.RunContext(t.Context())

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid integer value "x" for flag --level`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, 0, cli.Deploy.Get().bootstraps)
}

//nolint:paralleltest // bootGateSourcesApp changes the working directory and the environment.
func TestFeature_BootstrapConfigDecodeCount(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		decodes int64
	}{
		{name: "ungated command", args: []string{"lint"}, decodes: 1},
		{name: "gated command", args: []string{"--feature-gates", "canary=true", "deploy"}, decodes: 2},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var loads atomic.Int64

			decode := func(data []byte) (*decoder.Object, error) {
				loads.Add(1)

				return json.Decode(data)
			}

			var cli bootGateSourcesCLI

			// This RegisterDecoder replaces the one bootGateSourcesApp
			// registered, so that loads counts every decode.
			app := bootGateSourcesApp(t, conga.New(&cli), map[string]string{"config.json": `{}`}, test.args).
				RegisterDecoder(".json", decode)

			err := app.RunContext(t.Context())

			assert.NoError(t, err)
			assert.Equal(t, test.decodes, loads.Load())
		})
	}
}

//nolint:paralleltest // bootGateSourcesApp changes the working directory and the environment.
func TestFeature_BootstrapCompletion_Sequential(t *testing.T) {
	tests := []struct {
		name  string
		words []string
		want  []string
		calls int
	}{
		{
			name:  "below a gated-off command",
			words: []string{"deploy", "--"},
			want:  []string{"--config-file", "--feature-gates", "--profile", "--help", "--version", "--why"},
			calls: 0,
		},
		{
			name:  "gate on",
			words: []string{"--feature-gates", "canary=true", "deploy", "--"},
			want:  []string{"--region", "--config-file", "--feature-gates", "--profile", "--help", "--why"},
			calls: 1,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var cli bootGateSourcesCLI

			app := bootGateSourcesApp(t, conga.New(&cli), nil, nil)

			result, _ := app.CompleteForShell("bash", test.words)

			values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
			assert.Equal(t, test.want, values)
			assert.Equal(t, test.calls, cli.Deploy.Get().bootstraps)
		})
	}

	t.Run("the command's own hook would turn the gate on", func(t *testing.T) {
		var cli bootGateSourcesCLI

		files := map[string]string{"deploy.env": "CONGA_TEST_BOOT_GATE=canary=true\n"}
		app := bootGateSourcesApp(t, conga.New(&cli), files, nil)

		result, _ := app.CompleteForShell("bash", []string{"fetch", "--"})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--config-file", "--feature-gates", "--profile", "--help", "--version", "--why"}, values)
		assert.Equal(t, 0, cli.Fetch.Get().bootstraps)
	})
}

func TestFeature_BootstrapCompletion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		words []string
		want  []string
		calls int
	}{
		{
			name:  "restores the bound values after a skipped hook",
			words: []string{"deploy", "--level", "3", "--"},
			want:  []string{"--feature-gates", "--help", "--version"},
			calls: 0,
		},
		{
			name:  "restores the bound values after a failed hook",
			words: []string{"--feature-gates", "canary=true", "deploy", "--level", "3", "--"},
			want:  []string{"--feature-gates", "--help"},
			calls: 1,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var cli bootGateLevelCLI

			app := conga.New(&cli).
				Name("tool").
				EnableFeatures().
				EnableCompletion()

			result, _ := app.CompleteForShell("bash", test.words)

			values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
			assert.Equal(t, test.want, values)
			assert.Equal(t, test.calls, cli.Deploy.Get().bootstraps)
			assert.False(t, cli.Deploy.Get().Level.IsSet())
			assert.Equal(t, 0, cli.Deploy.Get().Level.Get())
			assert.False(t, cli.Deploy.IsSelected())
		})
	}
}
