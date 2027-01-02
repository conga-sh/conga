package binding_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/hcl"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/decoder/yaml"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/network"
)

var (
	// Merged far/near map key provenance rendered in text and JSON formats.
	//go:embed testdata/why/map_merged_files_json.golden
	goldenWhyMapMergedFilesJSON string

	//go:embed testdata/why/map_merged_files_text.golden
	goldenWhyMapMergedFilesText string

	//go:embed testdata/why/map_replaced_entry.golden
	goldenWhyMapReplacedEntry string
)

type noopRunner struct{}

func (*noopRunner) Run(_ context.Context, _ *conga.Session) error { return nil }

// writeConfigFile writes a JSON configuration payload to a temporary file and
// returns its path, standing in for the removed in-memory config map.
func writeConfigFile(t *testing.T, content string) string {
	t.Helper()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	assert.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))

	return cfgPath
}

type FullServerCLI struct {
	noopRunner

	Port     conga.OptionalFlag[int]           `config:"server.port" default:"8080"           env:"CONGA_TEST_PORT" name:"port" short:"p"`
	Timeout  conga.OptionalFlag[time.Duration] `default:"30s"        name:"timeout"`
	Verbose  conga.OptionalFlag[bool]          `name:"verbose"       short:"v"`
	Format   conga.OptionalFlag[string]        `default:"json"       enum:"json,yaml,table"   name:"format"`
	TCP      conga.OptionalFlag[bool]          `name:"tcp"           xor:"transport"`
	UDP      conga.OptionalFlag[bool]          `name:"udp"           xor:"transport"`
	User     conga.OptionalFlag[string]        `and:"auth"           name:"user"`
	Password conga.OptionalFlag[string]        `and:"auth"           env:"CONGA_TEST_RT_PASS" name:"pass"`
	Tags     conga.OptionalFlag[[]string]      `name:"tag"           short:"t"`
	Required conga.RequiredFlag[string]        `name:"api-key"`
	Source   conga.RequiredArg[string]         `name:"<source>"`
	Outputs  conga.OptionalArg[string]         `name:"[output]"`
}

func TestBinder_4TierResolution_CLIFlags(t *testing.T) {
	t.Parallel()

	cli := new(FullServerCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"server": {"port": "9090"}}`))).
		Args([]string{"--api-key", "secret123", "-p", "7070", "-v", "input.txt", "out.txt"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, 7070, cli.Port.Get())
	assert.Equal(t, conga.SourceCLI, cli.Port.Source())
	assert.True(t, cli.Verbose.Get())
	assert.Equal(t, conga.SourceCLI, cli.Verbose.Source())
	assert.Equal(t, "input.txt", cli.Source.Get())
	assert.Equal(t, "out.txt", cli.Outputs.Get())
	assert.Equal(t, "json", cli.Format.Get())
	assert.Equal(t, conga.SourceDefault, cli.Format.Source())
}

func TestBinder_4TierResolution_EnvVar(t *testing.T) {
	t.Setenv("CONGA_TEST_PORT", "5050")

	cli := new(FullServerCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"server": {"port": "9090"}}`))).
		Args([]string{"--api-key", "secret", "file.txt"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, 5050, cli.Port.Get())
	assert.Equal(t, conga.SourceEnv, cli.Port.Source())
}

func TestBinder_4TierResolution_ConfigFile(t *testing.T) {
	t.Parallel()

	cli := new(FullServerCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"server": {"port": "9090"}}`))).
		Args([]string{"--api-key", "secret", "file.txt"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, 9090, cli.Port.Get())
	assert.Equal(t, conga.SourceConfig, cli.Port.Source())
}

func TestBinder_Constraints(t *testing.T) {
	t.Parallel()

	t.Run("missing required flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FullServerCLI]().
			Args([]string{"file.txt"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "flag --api-key is required", err.Error())
		assertx.ErrorAs[*conga.UsageError](t, err)
	})

	t.Run("XOR mutually exclusive", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FullServerCLI]().
			Args([]string{"--api-key", "key", "--tcp", "--udp", "file.txt"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "flags --tcp and --udp are mutually exclusive", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("and group violation", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FullServerCLI]().
			Args([]string{"--api-key", "key", "--user", "admin", "file.txt"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "flag --user must be given together with --pass", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("invalid enum", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FullServerCLI]().
			Args([]string{"--api-key", "key", "--format", "invalid", "file.txt"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid value "invalid" for flag --format`, err.Error())
		assert.Equal(t, `accepted values: json, yaml, table`, errlines.Note(err))
	})
}

// Validation error attribution: value constraint errors name the environment
// variable or config key that supplied the value.

type attributionCLI struct {
	noopRunner

	Mode    conga.OptionalFlag[string]   `enum:"dev,prod" env:"CONGA_TEST_ATTRIBUTION_MODE"`
	Workers conga.OptionalFlag[int]      `range:"1..8"`
	Tags    conga.OptionalFlag[[]string] `enum:"red,blue" env:"CONGA_TEST_ATTRIBUTION_TAGS"`
}

func TestBinder_ValidationAttribution_EnvEnum(t *testing.T) {
	t.Setenv("CONGA_TEST_ATTRIBUTION_MODE", "qa")

	app := conga.New[attributionCLI]().
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid value "qa" for flag --mode`, err.Error())
	assert.Equal(t, []string{"environment variable CONGA_TEST_ATTRIBUTION_MODE"}, errlines.Origins(err))
	assert.Equal(t, `accepted values: dev, prod`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t,
		"invalid value \"qa\" for flag --mode\n"+
			"  from: environment variable CONGA_TEST_ATTRIBUTION_MODE\n"+
			"  note: accepted values: dev, prod",
		conga.DiagnosticOf(err).Render(),
	)
}

func TestBinder_ValidationAttribution_EnvSliceItem(t *testing.T) {
	t.Setenv("CONGA_TEST_ATTRIBUTION_TAGS", "red,green")

	app := conga.New[attributionCLI]().
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid value "green" for flag --tags`, err.Error())
	assert.Equal(t, []string{"environment variable CONGA_TEST_ATTRIBUTION_TAGS"}, errlines.Origins(err))
	assert.Equal(t, `accepted values: red, blue`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t,
		"invalid value \"green\" for flag --tags\n"+
			"  from: environment variable CONGA_TEST_ATTRIBUTION_TAGS\n"+
			"  note: accepted values: red, blue",
		conga.DiagnosticOf(err).Render(),
	)
}

func TestBinder_ValidationAttribution_ConfigEnum(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"mode": "qa"}`)
	app := conga.New[attributionCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid value "qa" for flag --mode`, err.Error())
	assert.Equal(t, []string{`config key "mode" in config file "` + configPath + `", line 1, column 10`}, errlines.Origins(err))
	assert.Equal(t, `accepted values: dev, prod`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t,
		"invalid value \"qa\" for flag --mode\n  from: config key \"mode\" in config file \""+configPath+"\", line 1, column 10\n  note: accepted values: dev, prod",
		conga.DiagnosticOf(err).Render(),
	)
}

func TestBinder_ValidationAttribution_ConfigRange(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"workers": 12}`)
	app := conga.New[attributionCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `value 12 is out of range [1..8] for flag --workers`, err.Error())
	assert.Equal(t, []string{`config key "workers" in config file "` + configPath + `", line 1, column 13`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t,
		"value 12 is out of range [1..8] for flag --workers\n  from: config key \"workers\" in config file \""+configPath+"\", line 1, column 13",
		conga.DiagnosticOf(err).Render(),
	)
}

func TestBinder_ValidationAttribution_CLIUnattributed(t *testing.T) {
	t.Parallel()

	app := conga.New[attributionCLI]().
		Args([]string{"--mode", "qa"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid value "qa" for flag --mode`, err.Error())
	assert.Equal(t, `accepted values: dev, prod`, errlines.Note(err))
}

// Subcommands & Lifecycle Hooks.
type RootApp struct {
	Verbose  conga.OptionalFlag[bool]  `short:"v"`
	Cluster  conga.Command[ClusterApp] `summary:"Cluster commands"`
	hookLogs []string
}

func (r *RootApp) PreRun(ctx context.Context, session *conga.Session) error {
	r.hookLogs = append(r.hookLogs, "Root.PreRun")

	return nil
}

type ClusterApp struct {
	Node conga.Command[NodeApp] `summary:"Node commands"`
}

type NodeApp struct {
	Drain conga.Command[DrainApp] `summary:"Drain node"`
}

type DrainApp struct {
	NodeID conga.RequiredArg[string] `name:"node-id"`
	Force  conga.OptionalFlag[bool]  `short:"f"`
	ran    bool
}

func (d *DrainApp) Run(ctx context.Context, session *conga.Session) error {
	d.ran = true

	return nil
}

func TestSubcommandRoutingAndLifecycle(t *testing.T) {
	t.Parallel()

	cli := new(RootApp)
	app := conga.New(cli).
		Args([]string{"cluster", "node", "drain", "worker-1", "-f"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, []string{"Root.PreRun"}, cli.hookLogs)
	assert.True(t, cli.Cluster.IsSelected())
	assert.True(t, cli.Cluster.Get().Node.IsSelected())

	drain := cli.Cluster.Get().Node.Get().Drain
	assert.True(t, drain.IsSelected())
	assert.Equal(t, "worker-1", drain.Get().NodeID.Get())
	assert.True(t, drain.Get().Force.Get())
	assert.True(t, drain.Get().ran)
}

func TestDashArgs(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Target  conga.RequiredArg[string] `name:"<target>"`
		Verbose conga.OptionalFlag[bool]  `short:"v"`
		Extra   conga.DashArgs
	}

	t.Run("success with explicit double dash", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"./pkg/...", "-v", "--", "-run", "TestFoo", "-count=1"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "./pkg/...", cli.Target.Get())
		assert.True(t, cli.Verbose.Get())
		assert.True(t, cli.Extra.IsSet())
		assert.Equal(t, 3, cli.Extra.Len())
		assert.Equal(t, "-run TestFoo -count=1", cli.Extra.String())
	})

	t.Run("failure when unknown flag passed without double dash", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CLI]().
			Args([]string{"./pkg/...", "--run", "TestFoo"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown flag "--run"`, err.Error())
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, "", errlines.Note(err))
	})
}

func TestRouting_TerminatorStopsRouting(t *testing.T) {
	t.Parallel()

	type SubCLI struct {
		noopRunner
	}

	type RootCLI struct {
		noopRunner

		Deploy conga.Command[SubCLI]
		Extra  conga.DashArgs
	}

	cli := new(RootCLI)
	app := conga.New(cli).Args([]string{"--", "deploy"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.False(t, cli.Deploy.IsSelected())
	assert.Equal(t, []string{"deploy"}, cli.Extra.Get())
}

func TestRouting_TerminatorStopsPlainBranchRouting(t *testing.T) {
	t.Parallel()

	t.Run("user branch", func(t *testing.T) {
		t.Parallel()

		type SubCLI struct {
			noopRunner
		}

		type RootCLI struct {
			noopRunner

			Deploy conga.Command[SubCLI]
		}

		cli := new(RootCLI)
		app := conga.New(cli).Args([]string{"--", "deploy"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unexpected argument "deploy"`, err.Error())
		assert.False(t, cli.Deploy.IsSelected())
	})

	t.Run("built-in help", func(t *testing.T) {
		t.Parallel()

		type RootCLI struct {
			noopRunner

			Help conga.HelpCommand
		}

		app := conga.New[RootCLI]().Args([]string{"--", "help"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unexpected argument "help"`, err.Error())
	})
}

func TestRawArgs(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		User    conga.OptionalFlag[string] `default:"root" short:"u"`
		Command conga.RawArgs
	}

	cli := new(CLI)
	app := conga.New(cli).
		Args([]string{"-u", "postgres", "psql", "-h", "localhost", "-U", "postgres"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "postgres", cli.User.Get())
	assert.True(t, cli.Command.IsSet())
	assert.Equal(t, 5, cli.Command.Len())
	assert.Equal(t, "psql -h localhost -U postgres", cli.Command.String())
}

type letterlessRawCLI struct {
	Exec   conga.Command[letterlessRawExec]
	Target conga.Command[letterlessRawTarget]
}

type letterlessRawExec struct {
	noopRunner

	Verbose conga.Counter `short:"v"`
	Words   conga.RawArgs
}

type letterlessRawTarget struct {
	noopRunner

	Host  conga.RequiredArg[string]
	Words conga.RawArgs
}

type letterlessImplicitRawCLI struct {
	Exec conga.Command[letterlessRawExec] `implicit:"true"`
}

func TestRawArgs_ShortFlagWithoutLetter(t *testing.T) {
	t.Parallel()

	t.Run("first word", func(t *testing.T) {
		t.Parallel()

		var cli letterlessRawCLI

		app := conga.New(&cli).Args([]string{"exec", "-=v", "x"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"-=v", "x"}, cli.Exec.Get().Words.Get())
	})

	t.Run("after a declared flag", func(t *testing.T) {
		t.Parallel()

		var cli letterlessRawCLI

		app := conga.New(&cli).Args([]string{"exec", "-v", "-=v", "-v"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"-=v", "-v"}, cli.Exec.Get().Words.Get())
		assert.Equal(t, 1, cli.Exec.Get().Verbose.Get())
	})

	t.Run("after a filled required argument", func(t *testing.T) {
		t.Parallel()

		var cli letterlessRawCLI

		app := conga.New(&cli).Args([]string{"target", "web", "-=v"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "web", cli.Target.Get().Host.Get())
		assert.Equal(t, []string{"-=v"}, cli.Target.Get().Words.Get())
	})

	t.Run("on an implicit command", func(t *testing.T) {
		t.Parallel()

		var cli letterlessImplicitRawCLI

		app := conga.New(&cli).Args([]string{"-=v", "x"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"-=v", "x"}, cli.Exec.Get().Words.Get())
	})

	t.Run("before help", func(t *testing.T) {
		t.Parallel()

		var cli letterlessRawCLI

		app := conga.New(&cli).Args([]string{"exec", "-=v", "--help"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"-=v", "--help"}, cli.Exec.Get().Words.Get())
	})
}

func TestAppConfigFile(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	err := os.WriteFile(cfgPath, []byte(`{"server": {"port": 9999, "timeout": "10s"}}`), 0644)
	assert.NoError(t, err)

	type ConfigApp struct {
		noopRunner

		Port    conga.OptionalFlag[int]           `config:"server.port"    name:"port"`
		Timeout conga.OptionalFlag[time.Duration] `config:"server.timeout" name:"timeout"`
	}

	cli := new(ConfigApp)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 9999, cli.Port.Get())
	assert.Equal(t, conga.SourceConfig, cli.Port.Source())
	assert.Equal(t, 10*time.Second, cli.Timeout.Get())
	assert.Equal(t, conga.SourceConfig, cli.Timeout.Source())
}

func TestBinder_MapFlag(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Tags    conga.OptionalFlag[map[string]string] `help:"Tags map"     short:"t"`
		GenTags conga.OptionalFlag[map[string]string] `help:"Generic tags" short:"g"`
	}

	t.Run("map multiple flag occurrences", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"-t", "category=work", "-t", "priority=high"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Tags.IsSet())
		assertx.Len(t, cli.Tags.Get(), 2)
		assert.Equal(t, "work", cli.Tags.Get()["category"])
		assert.Equal(t, "high", cli.Tags.Get()["priority"])
		assert.Equal(t, conga.SourceCLI, cli.Tags.Source())
	})

	t.Run("map comma separated pairs", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"-t", "env=prod,region=us-east"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Tags.IsSet())
		assertx.Len(t, cli.Tags.Get(), 2)
		assert.Equal(t, "prod", cli.Tags.Get()["env"])
		assert.Equal(t, "us-east", cli.Tags.Get()["region"])
	})

	t.Run("conga.Flag[map[string]string] support", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"-g", "k1=v1", "-g", "k2=v2"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.GenTags.IsSet())
		assert.Equal(t, map[string]string{"k1": "v1", "k2": "v2"}, cli.GenTags.Get())
	})
}

func TestBinder_MapFlagMergesTiers(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		ConfigFile conga.ConfigFile                      `help:"Config file"`
		Tags       conga.OptionalFlag[map[string]string] `env:"CONGA_TEST_MERGE_TAGS"     help:"Tags map"`
		Defaults   conga.OptionalFlag[map[string]string] `default:"base=1,shared=default" help:"Map with default"`
		Sizes      conga.OptionalFlag[map[string]int]    `help:"Registered map"`
	}

	t.Run("config and CLI merge per key", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"tags": {"a": "config", "shared": "config"}}`)

		cli := new(CLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--tags", "b=cli"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "config", "b": "cli", "shared": "config"}, cli.Tags.Get())
		assert.Equal(t, conga.SourceCLI, cli.Tags.Source())
	})

	t.Run("CLI overrides config per key", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"tags": {"a": "config", "shared": "config"}}`)

		cli := new(CLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--tags", "shared=cli"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "config", "shared": "cli"}, cli.Tags.Get())
	})

	t.Run("default merges below config", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"defaults": {"shared": "config"}}`)

		cli := new(CLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"base": "1", "shared": "config"}, cli.Defaults.Get())
		assert.Equal(t, conga.SourceConfig, cli.Defaults.Source())
	})

	t.Run("registered map type merges per key", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"sizes": {"small": 1, "shared": 2}}`)

		cli := new(CLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--sizes", "shared=9,large=3"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]int{"small": 1, "shared": 9, "large": 3}, cli.Sizes.Get())
	})

	t.Run("malformed config tier errors despite CLI presence", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"sizes": {"small": "notanint"}}`)

		app := conga.New[CLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--sizes", "large=3"})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `value for key "small": invalid integer value "notanint" for flag --sizes`, err.Error())
		assert.Equal(t, []string{`config key "sizes" in config file "` + configPath + `", line 1, column 21`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("no tier leaves map unset", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{}`)

		cli := new(CLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.False(t, cli.Tags.IsSet())
	})

	t.Run("empty CLI flag input fails even when config supplies keys", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"tags": {"a": "config"}}`)

		app := conga.New[CLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--tags", ""})

		err := app.Run()

		assert.EqualError(t, err, "empty value for flag --tags")
		assertx.ErrorAs[*conga.UsageError](t, err)
	})

	t.Run("empty CLI flag input fails when no tier contributes", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CLI]().
			Args([]string{"--tags", ""})

		err := app.Run()

		assert.EqualError(t, err, "empty value for flag --tags")
		assertx.ErrorAs[*conga.UsageError](t, err)
	})

	t.Run("a config map string of only separators fails at load", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"tags": ","}`)

		app := conga.New[CLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--tags", ""})

		err := app.Run()

		assert.EqualError(t, err, `empty item in "," for flag --tags`)
		assert.Equal(t, []string{`config key "tags" in config file "` + configPath + `", line 1, column 10`}, errlines.Origins(err))
	})
}

// replacedSizesCLI takes sizes from every source.
type replacedSizesCLI struct {
	noopRunner

	Sizes conga.OptionalFlag[map[string]int] `env:"CONGA_TEST_REPLACED_SIZES" help:"Sizes"`
}

// replacedDefaultCLI ships a default entry that does not parse.
type replacedDefaultCLI struct {
	noopRunner

	Sizes conga.OptionalFlag[map[string]int] `default:"a=x" help:"Sizes"`
}

// missingFileCLI defaults an attachment to a file that does not exist.
type missingFileCLI struct {
	noopRunner

	Missing conga.OptionalFlag[map[string]conga.FileContent] `default:"in=/conga-test-missing-file" help:"Missing"`
}

// stdinEntryCLI defaults an entry to stdin and has a second stdin reader.
type stdinEntryCLI struct {
	noopRunner

	Values conga.OptionalFlag[map[string]conga.FileContent] `default:"in=-" help:"Values" stdin:"true"`
	File   conga.OptionalFlag[conga.FileContent]            `help:"File"    name:"f"      stdin:"true"`
}

// documentSizesCLI supplies sizes from a document built in code.
type documentSizesCLI struct {
	noopRunner

	Sizes conga.OptionalFlag[map[string]int] `help:"Sizes"`
}

func (c *documentSizesCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("embedded").Map("sizes", map[string]string{"small": "notanint", "large": "7"})
	handle.SetConfig(document)

	return nil
}

// Typed map entries that a higher source replaces are not converted.
//
//   - Field shape: plain and named keys here and in the sibling tests, int,
//     FileContent and interface values. A map[string]string has a conversion
//     to skip only with a registered string parser, covered by the sequential
//     test. Features merge as text, so they have none. Bootstrap-tagged maps
//     are bound by the same merge.
//   - Positional maps never merge sources, because a default applies only
//     without tokens. TestBinder_PositionalTypedMapLastEntryWins covers them.
//   - Source: command line, environment, default, ConfigDocument, one config
//     file, cascading files and stdin. Every decoder hands the merge the same
//     entries, so JSON stands for YAML, TOML and HCL. A .env file sets
//     environment variables, and --sizes=k=v is the same command-line source.
//   - Command position: root only, because the command chain only selects the
//     config key and the merge that follows is the same for every command.
func TestBinder_MapFlagReplacedEntry(t *testing.T) {
	t.Parallel()

	t.Run("a bad config value replaced on the command line is ignored", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"sizes": {"small": "notanint"}}`)

		cli := new(replacedSizesCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--sizes", "small=3"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]int{"small": 3}, cli.Sizes.Get())
		assert.Equal(t, conga.SourceCLI, cli.Sizes.Source())
	})

	t.Run("a bad default value replaced on the command line is ignored", func(t *testing.T) {
		t.Parallel()

		cli := new(replacedDefaultCLI)
		app := conga.New(cli).Args([]string{"--sizes", "a=1"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]int{"a": 1}, cli.Sizes.Get())
		assert.Equal(t, conga.SourceCLI, cli.Sizes.Source())
	})

	t.Run("a bad config document value replaced on the command line is ignored", func(t *testing.T) {
		t.Parallel()

		cli := new(documentSizesCLI)
		app := conga.New(cli).Args([]string{"--sizes", "small=3"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]int{"small": 3, "large": 7}, cli.Sizes.Get())
		assert.Equal(t, conga.SourceCLI, cli.Sizes.Source())
	})

	t.Run("a bad value in the nearer cascading file replaced on the command line is ignored", func(t *testing.T) {
		t.Parallel()

		nearPath := writeConfigFile(t, `{"sizes": {"small": "notanint", "near": 1}}`)
		farPath := writeConfigFile(t, `{"sizes": {"small": 2, "far": 4}}`)

		cli := new(CascadeMapCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
			Args([]string{"--sizes", "small=3"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]int{"small": 3, "near": 1, "far": 4}, cli.Sizes.Get())
		assert.Equal(t, conga.SourceCLI, cli.Sizes.Source())
	})

	t.Run("a bad config value under a key nothing replaces fails", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"sizes": {"small": "notanint"}}`)
		expectedOrigin := `config key "sizes" in config file "` + configPath + `", line 1, column 21`

		app := conga.New[replacedSizesCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--sizes", "large=3"})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, `value for key "small": invalid integer value "notanint" for flag --sizes`, result.err.Error())
		assert.Equal(t, []string{expectedOrigin}, errlines.Origins(result.err))
		assert.Equal(t, "", errlines.Note(result.err))
		assert.Equal(t, "", errlines.Hint(result.err))
		assert.Equal(t, 1, result.exitCode)
		assert.False(t, result.usageShown)
	})

	t.Run("a bad default value under a key nothing replaces fails", func(t *testing.T) {
		t.Parallel()

		app := conga.New[replacedDefaultCLI]().Args([]string{"--sizes", "b=1"})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, `value for key "a": invalid integer value "x" for flag --sizes`, result.err.Error())
		assert.Equal(t, []string{"default value"}, errlines.Origins(result.err))
		assert.Equal(t, "", errlines.Note(result.err))
		assert.Equal(t, "", errlines.Hint(result.err))
		assert.Equal(t, 1, result.exitCode)
		assert.False(t, result.usageShown)
	})

	t.Run("a bad first occurrence on the command line fails", func(t *testing.T) {
		t.Parallel()

		app := conga.New[replacedSizesCLI]().Args([]string{"--sizes", "a=x", "--sizes", "a=1"})

		result := runClassification(t, app)

		assert.Error(t, result.err)

		usageErr := assertx.ErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, "app", usageErr.CommandPath())
		assert.Equal(t, `value for key "a": invalid integer value "x" for flag --sizes`, result.err.Error())
		assert.Zero(t, errlines.Origins(result.err))
		assert.Equal(t, "", errlines.Note(result.err))
		assert.Equal(t, "", errlines.Hint(result.err))
		assert.Equal(t, 2, result.exitCode)
		assert.False(t, result.usageShown)
	})

	t.Run("the last occurrence on the command line wins", func(t *testing.T) {
		t.Parallel()

		cli := new(replacedSizesCLI)
		app := conga.New(cli).Args([]string{"--sizes", "a=1", "--sizes", "a=2"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]int{"a": 2}, cli.Sizes.Get())
	})

	t.Run("a bad last occurrence on the command line fails", func(t *testing.T) {
		t.Parallel()

		app := conga.New[replacedSizesCLI]().Args([]string{"--sizes", "a=1", "--sizes", "a=x"})

		result := runClassification(t, app)

		assert.Error(t, result.err)

		usageErr := assertx.ErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, "app", usageErr.CommandPath())
		assert.Equal(t, `value for key "a": invalid integer value "x" for flag --sizes`, result.err.Error())
		assert.Zero(t, errlines.Origins(result.err))
		assert.Equal(t, "", errlines.Note(result.err))
		assert.Equal(t, "", errlines.Hint(result.err))
		assert.Equal(t, 2, result.exitCode)
		assert.False(t, result.usageShown)
	})

	t.Run("a missing default file replaced on the command line is not opened", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, "from file")

		cli := new(missingFileCLI)
		app := conga.New(cli).Args([]string{"--missing", "in=" + path})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]conga.FileContent{"in": "from file"}, cli.Missing.Get())
		assert.Equal(t, conga.SourceCLI, cli.Missing.Source())
	})

	t.Run("a default stdin entry replaced by a file leaves stdin unread", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, "from file")
		stdin := strings.NewReader("hello")

		cli := new(stdinEntryCLI)
		app := conga.New(cli).
			Stdin(stdin).
			Args([]string{"--values", "in=" + path})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]conga.FileContent{"in": "from file"}, cli.Values.Get())
		assert.Equal(t, 5, stdin.Len())
	})

	t.Run("a replaced default stdin entry leaves stdin to a scalar flag", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, "from file")

		cli := new(stdinEntryCLI)
		app := conga.New(cli).
			Stdin(strings.NewReader("hello")).
			Args([]string{"--values", "in=" + path, "--f", "-"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]conga.FileContent{"in": "from file"}, cli.Values.Get())
		assert.Equal(t, conga.FileContent("hello"), cli.File.Get())
	})

	t.Run("a replaced default stdin entry leaves stdin to the command line entry", func(t *testing.T) {
		t.Parallel()

		cli := new(stdinEntryCLI)
		app := conga.New(cli).
			Stdin(strings.NewReader("hello")).
			Args([]string{"--values", "in=-"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]conga.FileContent{"in": "hello"}, cli.Values.Get())
	})
}

// regionKey is a map key type whose parser rejects unknown regions.
type regionKey string

func (k *regionKey) UnmarshalText(text []byte) error {
	if string(text) != "eu" && string(text) != "us" {
		return errors.New("unknown region")
	}

	*k = regionKey(text)

	return nil
}

// quota is a limit that a nil value leaves unbounded.
type quota interface{ Limit() int }

type fixedQuota int

func (q fixedQuota) Limit() int { return int(q) }

// parseQuota parses a limit, and "unlimited" is the nil quota.
func parseQuota(text string) (quota, error) {
	if text == "unlimited" {
		return nil, nil //nolint:nilnil // a nil quota is the unlimited value under test
	}

	limit, err := strconv.Atoi(text)
	if err != nil {
		return nil, err
	}

	return fixedQuota(limit), nil
}

// parseLabel accepts a non-empty label without spaces.
func parseLabel(text string) (string, error) {
	if text == "" || strings.Contains(text, " ") {
		return "", errors.New("label is empty or contains a space")
	}

	return text, nil
}

func TestBinder_MapFlagReplacedEntry_Sequential(t *testing.T) {
	type regionCLI struct {
		noopRunner

		Regions conga.OptionalFlag[map[regionKey]int] `env:"CONGA_TEST_REPLACED_REGIONS" help:"Regions"`
	}

	type safeSizesCLI struct {
		noopRunner

		Sizes conga.OptionalFlag[map[string]int] `env:"CONGA_TEST_REPLACED_SAFE" help:"Sizes" safe:"true"`
	}

	type quotaCLI struct {
		noopRunner

		Quotas conga.OptionalFlag[map[string]quota] `env:"CONGA_TEST_REPLACED_QUOTAS" help:"Quotas"`
	}

	type labelCLI struct {
		noopRunner

		Labels conga.OptionalFlag[map[string]string] `env:"CONGA_TEST_REPLACED_LABELS" help:"Labels"`
	}

	t.Run("a bad environment value replaced on the command line is ignored", func(t *testing.T) {
		t.Setenv("CONGA_TEST_REPLACED_SIZES", "small=notanint")

		cli := new(replacedSizesCLI)
		app := conga.New(cli).Args([]string{"--sizes", "small=3"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]int{"small": 3}, cli.Sizes.Get())
		assert.Equal(t, conga.SourceCLI, cli.Sizes.Source())
	})

	t.Run("a bad config value replaced from the environment is ignored", func(t *testing.T) {
		t.Setenv("CONGA_TEST_REPLACED_SIZES", "small=3")
		configPath := writeConfigFile(t, `{"sizes": {"small": "notanint"}}`)

		cli := new(replacedSizesCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]int{"small": 3}, cli.Sizes.Get())
		assert.Equal(t, conga.SourceEnv, cli.Sizes.Source())
	})

	t.Run("a zero value from the command line replaces a bad lower value", func(t *testing.T) {
		t.Setenv("CONGA_TEST_REPLACED_SIZES", "small=notanint,large=7")

		cli := new(replacedSizesCLI)
		app := conga.New(cli).Args([]string{"--sizes", "small=0"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]int{"small": 0, "large": 7}, cli.Sizes.Get())
		assert.Equal(t, conga.SourceCLI, cli.Sizes.Source())
	})

	t.Run("a nil parser result from the command line replaces a bad lower value", func(t *testing.T) {
		t.Setenv("CONGA_TEST_REPLACED_QUOTAS", "builds=lots,jobs=2")

		cli := new(quotaCLI)
		app := conga.New(cli).
			RegisterType(parseQuota).
			Args([]string{"--quotas", "builds=unlimited"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]quota{"builds": nil, "jobs": fixedQuota(2)}, cli.Quotas.Get())
		assert.Equal(t, conga.SourceCLI, cli.Quotas.Source())
	})

	t.Run("a label the string parser rejects is ignored when replaced", func(t *testing.T) {
		t.Setenv("CONGA_TEST_REPLACED_LABELS", "team=platform infra,tier=web")

		cli := new(labelCLI)
		app := conga.New(cli).
			RegisterType(parseLabel).
			Args([]string{"--labels", "team=platform"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"team": "platform", "tier": "web"}, cli.Labels.Get())
		assert.Equal(t, conga.SourceCLI, cli.Labels.Source())
	})

	t.Run("an entry without = in a lower source still fails", func(t *testing.T) {
		t.Setenv("CONGA_TEST_REPLACED_SIZES", "small")

		app := conga.New[replacedSizesCLI]().Args([]string{"--sizes", "small=3"})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, `invalid key-value pair "small" for flag --sizes`, result.err.Error())
		assert.Equal(t, []string{"environment variable CONGA_TEST_REPLACED_SIZES"}, errlines.Origins(result.err))
		assert.Equal(t, "expected KEY=VALUE", errlines.Note(result.err))
		assert.Equal(t, "", errlines.Hint(result.err))
		assert.Equal(t, 1, result.exitCode)
		assert.False(t, result.usageShown)
	})

	t.Run("bad values under different keys report the command line", func(t *testing.T) {
		t.Setenv("CONGA_TEST_REPLACED_SIZES", "e=fromenv")

		app := conga.New[replacedSizesCLI]().Args([]string{"--sizes", "c=fromcli"})

		result := runClassification(t, app)

		assert.Error(t, result.err)

		usageErr := assertx.ErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, "app", usageErr.CommandPath())
		assert.Equal(t, `value for key "c": invalid integer value "fromcli" for flag --sizes`, result.err.Error())
		assert.Zero(t, errlines.Origins(result.err))
		assert.Equal(t, "", errlines.Note(result.err))
		assert.Equal(t, "", errlines.Hint(result.err))
		assert.Equal(t, 2, result.exitCode)
		assert.False(t, result.usageShown)
	})

	t.Run("a bad key in a lower source still fails", func(t *testing.T) {
		t.Setenv("CONGA_TEST_REPLACED_REGIONS", "moon=1")

		app := conga.New[regionCLI]().Args([]string{"--regions", "eu=2"})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, `key "moon": unknown region for flag --regions`, result.err.Error())
		assert.Equal(t, []string{"environment variable CONGA_TEST_REPLACED_REGIONS"}, errlines.Origins(result.err))
		assert.Equal(t, "", errlines.Note(result.err))
		assert.Equal(t, "", errlines.Hint(result.err))
		assert.Equal(t, 1, result.exitCode)
		assert.False(t, result.usageShown)
	})

	t.Run("a dropped entry leaves the winning source on the bound map", func(t *testing.T) {
		t.Setenv("CONGA_TEST_REPLACED_SAFE", "s=3,e=4")
		configPath := writeConfigFile(t, `{"sizes": {"s": 1, "t": 2}}`)

		cli := new(safeSizesCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--sizes", "s=5"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]int{"s": 5, "t": 2, "e": 4}, cli.Sizes.Get())
		assert.Equal(t, conga.SourceCLI, cli.Sizes.Source())
		assert.Equal(t, "--sizes", cli.Sizes.SourceDetail())
	})

	t.Run("a dropped entry does not take over its key's source in the why report", func(t *testing.T) {
		t.Setenv("CONGA_TEST_REPLACED_SAFE", "s=3,e=4")
		configPath := writeConfigFile(t, `{"sizes": {"s": 1, "t": 2}}`)

		var buffer bytes.Buffer

		app := conga.New[safeSizesCLI]().
			Name("sizes").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			EnableWhy().
			Stdout(&buffer).
			Args([]string{"--sizes", "s=5", "--why"})

		err := app.Run()

		assert.NoError(t, err)

		output := strings.ReplaceAll(buffer.String(), configPath, "<PATH>")
		assert.Equal(t, goldenWhyMapReplacedEntry, output)
	})
}

// foldedKey lowercases its text, so two spellings are one key.
type foldedKey string

func (k *foldedKey) UnmarshalText(text []byte) error {
	*k = foldedKey(strings.ToLower(string(text)))

	return nil
}

func TestBinder_MapFlagReplacedEntryMatchesConvertedKey(t *testing.T) {
	type CLI struct {
		noopRunner

		Limits conga.OptionalFlag[map[foldedKey]int] `env:"CONGA_TEST_REPLACED_LIMITS" help:"Limits"`
	}

	t.Run("another spelling of the key replaces the entry", func(t *testing.T) {
		t.Setenv("CONGA_TEST_REPLACED_LIMITS", "CPU=notanint")

		cli := new(CLI)
		app := conga.New(cli).Args([]string{"--limits", "cpu=2"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[foldedKey]int{"cpu": 2}, cli.Limits.Get())
	})

	t.Run("another key leaves the entry in place", func(t *testing.T) {
		t.Setenv("CONGA_TEST_REPLACED_LIMITS", "CPU=notanint")

		app := conga.New[CLI]().Args([]string{"--limits", "mem=2"})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, `value for key "CPU": invalid integer value "notanint" for flag --limits`, result.err.Error())
		assert.Equal(t, []string{"environment variable CONGA_TEST_REPLACED_LIMITS"}, errlines.Origins(result.err))
		assert.Equal(t, "", errlines.Note(result.err))
		assert.Equal(t, "", errlines.Hint(result.err))
		assert.Equal(t, 1, result.exitCode)
		assert.False(t, result.usageShown)
	})
}

func TestBinder_PositionalTypedMapLastEntryWins(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Sizes conga.RequiredArg[map[string]int] `name:"<sizes...>"`
	}

	cli := new(CLI)
	app := conga.New(cli).Args([]string{"a=1", "a=2"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, map[string]int{"a": 2}, cli.Sizes.Get())
}

// CascadeMapCLI exercises map flags against cascading config files with the
// environment and CLI tiers.
type CascadeMapCLI struct {
	noopRunner

	Config conga.ConfigFile                      `help:"Config file"            multi:"true"`
	Tags   conga.OptionalFlag[map[string]string] `env:"CONGA_TEST_CASCADE_TAGS" help:"Tags map"`
	Sizes  conga.OptionalFlag[map[string]int]    `help:"Registered size map"`
}

// CascadeLadderCLI exercises the full four-tier ladder with a map default.
type CascadeLadderCLI struct {
	noopRunner

	Config conga.ConfigFile                      `help:"Config file"            multi:"true"`
	Tags   conga.OptionalFlag[map[string]string] `default:"base=def,common=def" env:"CONGA_TEST_LADDER_TAGS" help:"Tags map"`
}

func writeCascadeTagsPair(t *testing.T) (string, string) {
	t.Helper()

	lowPath := writeConfigFile(t, `{"tags": {"shared": "low", "onlyLow": "1"}}`)
	highPath := writeConfigFile(t, `{"tags": {"onlyHigh": "2"}}`)

	return lowPath, highPath
}

// TestBinder_MapFlagMergesCascadingFiles pins the within-tier merge of map
// flags across cascading config files.
func TestBinder_MapFlagMergesCascadingFiles(t *testing.T) {
	t.Parallel()

	t.Run("disjoint keys across two files merge", func(t *testing.T) {
		t.Parallel()

		lowPath, highPath := writeCascadeTagsPair(t)

		cli := new(CascadeMapCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(highPath, lowPath), conga.ConfigCascading()).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"shared": "low", "onlyLow": "1", "onlyHigh": "2"}, cli.Tags.Get())
		assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
	})

	t.Run("nearest file wins overlapping key", func(t *testing.T) {
		t.Parallel()

		lowPath := writeConfigFile(t, `{"tags": {"shared": "low", "keep": "low"}}`)
		highPath := writeConfigFile(t, `{"tags": {"shared": "high"}}`)

		cli := new(CascadeMapCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(highPath, lowPath), conga.ConfigCascading()).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"shared": "high", "keep": "low"}, cli.Tags.Get())
	})

	t.Run("registered map type merges across files", func(t *testing.T) {
		t.Parallel()

		lowPath := writeConfigFile(t, `{"sizes": {"small": 1, "shared": 2}}`)
		highPath := writeConfigFile(t, `{"sizes": {"shared": 3, "large": 4}}`)

		cli := new(CascadeMapCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(highPath, lowPath), conga.ConfigCascading()).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]int{"small": 1, "shared": 3, "large": 4}, cli.Sizes.Get())
	})

	t.Run("value containing separator survives nested form", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"tags": {"note": "a,b"}}`)

		cli := new(CascadeMapCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"note": "a,b"}, cli.Tags.Get())
	})

	t.Run("registered map value containing separator survives nested form", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"tags": {"note": "a,b,c"}}`)

		type registeredMapCLI struct {
			noopRunner

			Config conga.ConfigFile                      `help:"Config file"`
			Tags   conga.OptionalFlag[map[string]string] `help:"Registered string map"`
		}

		cli := new(registeredMapCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"note": "a,b,c"}, cli.Tags.Get())
	})

	t.Run("pairless map section fails even when a later file has pairs", func(t *testing.T) {
		t.Parallel()

		lowPath := writeConfigFile(t, `{"tags": {"a": "low"}}`)
		highPath := writeConfigFile(t, `{"tags": {}}`)

		app := conga.New[CascadeMapCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(highPath, lowPath), conga.ConfigCascading()).
			Args([]string{})

		err := app.Run()

		// An empty map contributes nothing, so it fails at load even though
		// the lower file has pairs.
		assert.EqualError(t, err, "empty value for flag --tags")
		assert.Equal(t, "a map merges with lower sources, so an empty map changes nothing", errlines.Note(err))
	})

	t.Run("empty map section alone fails", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"tags": {}}`)

		app := conga.New[CascadeMapCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.Run()

		// An empty map contributes nothing, so it fails.
		assert.EqualError(t, err, "empty value for flag --tags")
		assert.Equal(t, "a map merges with lower sources, so an empty map changes nothing", errlines.Note(err))
	})

	t.Run("empty typed map section alone fails", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"sizes": {}}`)

		app := conga.New[CascadeMapCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.Run()

		// An empty map contributes nothing, so it fails.
		assert.EqualError(t, err, "empty value for flag --sizes")
		assert.Equal(t, "a map merges with lower sources, so an empty map changes nothing", errlines.Note(err))
	})

	t.Run("malformed flat string errors with config attribution", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"tags": "novalue"}`)

		app := conga.New[CascadeMapCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid key-value pair "novalue" for flag --tags`, err.Error())
		assert.Equal(t, []string{`config key "tags" in config file "` + configPath + `", line 1, column 10`}, errlines.Origins(err))
		assert.Equal(t, "expected KEY=VALUE", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})
}

// TestBinder_MapFlagCascadingTierOverrides pins how the environment and CLI
// tiers overlay cascading config files key by key. The subtests stay
// sequential: t.Setenv mutates process-wide state.
func TestBinder_MapFlagCascadingTierOverrides(t *testing.T) {
	t.Run("env overrides cascaded files per key", func(t *testing.T) {
		t.Setenv("CONGA_TEST_CASCADE_TAGS", "shared=env")

		lowPath, highPath := writeCascadeTagsPair(t)

		cli := new(CascadeMapCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(highPath, lowPath), conga.ConfigCascading()).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"shared": "env", "onlyLow": "1", "onlyHigh": "2"}, cli.Tags.Get())
		assert.Equal(t, conga.SourceEnv, cli.Tags.Source())
	})

	t.Run("CLI overrides cascaded files and env per key", func(t *testing.T) {
		t.Setenv("CONGA_TEST_CASCADE_TAGS", "env=env")

		lowPath, highPath := writeCascadeTagsPair(t)

		cli := new(CascadeMapCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(highPath, lowPath), conga.ConfigCascading()).
			Args([]string{"--tags", "shared=cli,cli=cli"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"shared": "cli", "onlyLow": "1", "onlyHigh": "2", "env": "env", "cli": "cli"}, cli.Tags.Get())
		assert.Equal(t, conga.SourceCLI, cli.Tags.Source())
	})

	t.Run("full ladder folds every tier per key", func(t *testing.T) {
		t.Setenv("CONGA_TEST_LADDER_TAGS", "env=1")

		lowPath := writeConfigFile(t, `{"tags": {"common": "low", "onlyLow": "1"}}`)
		highPath := writeConfigFile(t, `{"tags": {"common": "high", "onlyHigh": "2"}}`)

		cli := new(CascadeLadderCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(highPath, lowPath), conga.ConfigCascading()).
			Args([]string{"--tags", "cli=1"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{
			"base":     "def",
			"common":   "high",
			"onlyLow":  "1",
			"onlyHigh": "2",
			"env":      "1",
			"cli":      "1",
		}, cli.Tags.Get())
	})
}

func TestBinder_MapFlagMergesEnvTier(t *testing.T) {
	type CLI struct {
		noopRunner

		ConfigFile conga.ConfigFile                      `help:"Config file"`
		Tags       conga.OptionalFlag[map[string]string] `env:"CONGA_TEST_MERGE_TAGS" help:"Tags map"`
	}

	t.Run("env merges above config and below CLI", func(t *testing.T) {
		t.Setenv("CONGA_TEST_MERGE_TAGS", "shared=env,envkey=env")
		configPath := writeConfigFile(t, `{"tags": {"a": "config", "shared": "config"}}`)

		cli := new(CLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--tags", "shared=cli"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "config", "envkey": "env", "shared": "cli"}, cli.Tags.Get())
	})

	t.Run("env wins over config per key without CLI", func(t *testing.T) {
		t.Setenv("CONGA_TEST_MERGE_TAGS", "shared=env")
		configPath := writeConfigFile(t, `{"tags": {"a": "config", "shared": "config"}}`)

		cli := new(CLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "config", "shared": "env"}, cli.Tags.Get())
		assert.Equal(t, conga.SourceEnv, cli.Tags.Source())
	})
}

func TestBinder_CounterFlag(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Verbose conga.Counter `help:"Verbosity level" short:"v"`
	}

	t.Run("single short flag -v", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"-v"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Verbose.IsSet())
		assert.Equal(t, 1, cli.Verbose.Get())
		assert.Equal(t, conga.SourceCLI, cli.Verbose.Source())
	})

	t.Run("clustered short flags -vvv", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"-vvv"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Verbose.IsSet())
		assert.Equal(t, 3, cli.Verbose.Get())
	})

	t.Run("repeated short flags -v -v", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"-v", "-v"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Verbose.IsSet())
		assert.Equal(t, 2, cli.Verbose.Get())
	})

	t.Run("repeated long flags --verbose --verbose", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"--verbose", "--verbose"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Verbose.IsSet())
		assert.Equal(t, 2, cli.Verbose.Get())
	})

	t.Run("long flag with attached value --verbose=2 is rejected", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"--verbose=2"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `flag --verbose does not take a value`, err.Error())
		assert.Equal(t, conga.SourceNone, cli.Verbose.Source())
		assert.Equal(t, 0, cli.Verbose.Get())
	})

	t.Run("short flag with attached value -v=2 is rejected", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"-v=2"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `flag -v does not take a value`, err.Error())
		assert.Equal(t, conga.SourceNone, cli.Verbose.Source())
		assert.Equal(t, 0, cli.Verbose.Get())
	})

	t.Run("cluster ending in an attached value -vv=2 is rejected", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"-vv=2"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `flag -v does not take a value`, err.Error())
		assert.Equal(t, conga.SourceNone, cli.Verbose.Source())
		assert.Equal(t, 0, cli.Verbose.Get())
	})

	t.Run("empty attached value --verbose= is rejected", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"--verbose="})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `flag --verbose does not take a value`, err.Error())
		assert.Equal(t, conga.SourceNone, cli.Verbose.Source())
		assert.Equal(t, 0, cli.Verbose.Get())
	})

	t.Run("attached value after bare occurrences -v --verbose=2 is rejected", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"-v", "--verbose=2"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `flag --verbose does not take a value`, err.Error())
		assert.Equal(t, conga.SourceNone, cli.Verbose.Source())
		assert.Equal(t, 0, cli.Verbose.Get())
	})

	t.Run("non-integer attached value --verbose=abc is rejected", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"--verbose=abc"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `flag --verbose does not take a value`, err.Error())
		assert.Equal(t, conga.SourceNone, cli.Verbose.Source())
		assert.Equal(t, 0, cli.Verbose.Get())
	})
}

func TestBinder_CounterEnvSeed(t *testing.T) {
	t.Setenv("CONGA_TEST_VERBOSE_LEVEL", "3")

	type CLI struct {
		noopRunner

		Verbose conga.Counter `env:"CONGA_TEST_VERBOSE_LEVEL" help:"Verbosity level" short:"v"`
	}

	cli := new(CLI)
	app := conga.New(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Verbose.IsSet())
	assert.Equal(t, 3, cli.Verbose.Get())
	assert.True(t, cli.Verbose.Changed())
	assert.Equal(t, conga.SourceEnv, cli.Verbose.Source())
}

func TestBinder_CounterNegativeEnvRejected(t *testing.T) {
	t.Setenv("CONGA_TEST_VERBOSE_NEGATIVE", "-4")

	type CLI struct {
		noopRunner

		Verbose conga.Counter `env:"CONGA_TEST_VERBOSE_NEGATIVE" help:"Verbosity level" short:"v"`
	}

	cli := new(CLI)
	app := conga.New(cli).
		Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid unsigned integer value "-4" for flag --verbose`, err.Error())
	assert.Equal(t, []string{"environment variable CONGA_TEST_VERBOSE_NEGATIVE"}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t,
		"invalid unsigned integer value \"-4\" for flag --verbose\n"+
			"  from: environment variable CONGA_TEST_VERBOSE_NEGATIVE",
		conga.DiagnosticOf(err).Render(),
	)
	assert.Equal(t, conga.SourceNone, cli.Verbose.Source())
	assert.Equal(t, 0, cli.Verbose.Get())
}

func TestBinder_CounterNegativeConfigRejected(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Verbose conga.Counter `help:"Verbosity level" short:"v"`
	}

	configPath := writeConfigFile(t, `{"verbose": -2}`)
	cli := new(CLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid unsigned integer value "-2" for flag --verbose`, err.Error())
	assert.Equal(t, []string{`config key "verbose" in config file "` + configPath + `", line 1, column 13`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t,
		"invalid unsigned integer value \"-2\" for flag --verbose\n  from: config key \"verbose\" in config file \""+configPath+"\", line 1, column 13",
		conga.DiagnosticOf(err).Render(),
	)
	assert.Equal(t, conga.SourceNone, cli.Verbose.Source())
	assert.Equal(t, 0, cli.Verbose.Get())
}

func TestBinder_CounterCLIOverridesEnv(t *testing.T) {
	t.Setenv("CONGA_TEST_VERBOSE_LEVEL", "7")

	type CLI struct {
		noopRunner

		Verbose conga.Counter `env:"CONGA_TEST_VERBOSE_LEVEL" help:"Verbosity level" short:"v"`
	}

	cli := new(CLI)
	app := conga.New(cli).
		Args([]string{"-vv"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Verbose.IsSet())
	assert.Equal(t, 2, cli.Verbose.Get())
	assert.Equal(t, conga.SourceCLI, cli.Verbose.Source())
	assert.True(t, cli.Verbose.Changed())
}

func TestBinder_UnknownShortFlag(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Debug conga.OptionalFlag[bool] `help:"Debug mode" short:"d"`
	}

	t.Run("single unknown short flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CLI]().
			Args([]string{"-Z"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown flag "-Z"`, err.Error())
	})

	t.Run("unknown short flag in cluster", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CLI]().
			Args([]string{"-dZ"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown shorthand flag 'Z' in "-dZ"`, err.Error())
	})

	t.Run("unknown short flag leading cluster", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CLI]().
			Args([]string{"-Zd"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown shorthand flag 'Z' in "-Zd"`, err.Error())
	})
}

type unknownCommandDeployCmd struct {
	noopRunner
}

type unknownCommandBranchCLI struct {
	Verbose conga.Counter                          `short:"v"`
	Quiet   conga.OptionalFlag[bool]               `short:"q"`
	Deploy  conga.Command[unknownCommandDeployCmd] `name:"deploy"`
}

func TestRouting_UnknownCommandAfterShorthandCluster(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "single shorthand", args: []string{"-v", "bogus"}},
		{name: "repeated counter cluster", args: []string{"-vv", "bogus"}},
		{name: "mixed boolean cluster", args: []string{"-vq", "bogus"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[unknownCommandBranchCLI]().Name("tool").Args(test.args)

			err := app.Run()

			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `unknown command "bogus"`, err.Error())
		})
	}
}

func TestRouting_UnknownShorthandInClusterReportsUnknownFlag(t *testing.T) {
	t.Parallel()

	app := conga.New[unknownCommandBranchCLI]().Name("tool").Args([]string{"-vx", "deplo"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown shorthand flag 'x' in "-vx"`, err.Error())
}

func TestRouting_HelpRequestBeforeUnknownCommandRendersHelp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "long help", args: []string{"--help", "deplo"}},
		{name: "short help", args: []string{"-h", "deplo"}},
		{name: "short help in cluster", args: []string{"-vh", "deplo"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[unknownCommandBranchCLI]().
				Name("tool").
				HelpShortFlag('h').
				Stdout(&buffer).
				Args(test.args)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t,
				"Usage:\n"+
					"  tool <command> [flags]\n\n"+
					"Commands:\n"+
					"  deploy\n\n"+
					"Flags:\n"+
					"  -v, --verbose\n"+
					"  -q, --quiet\n"+
					"  -h, --help     Show help\n"+
					"      --version  Show version\n",
				buffer.String(),
			)
		})
	}
}

func TestBinder_SliceSepNone(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Headers conga.OptionalFlag[[]string] `help:"Headers" name:"header" sep:"none" short:"H"`
	}

	cli := new(CLI)
	app := conga.New(cli).
		Args([]string{
			"-H", "Accept: text/html,application/xhtml+xml",
			"-H", "Authorization: Bearer token123",
		})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Headers.IsSet())
	assert.Equal(t, []string{
		"Accept: text/html,application/xhtml+xml",
		"Authorization: Bearer token123",
	}, cli.Headers.Get())
}

func TestBinder_EmptyBoolValue(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Marks   conga.OptionalFlag[map[string]bool] `help:"Marks"`
		Verbose conga.OptionalFlag[bool]            `help:"Verbose" short:"v"`
	}

	t.Run("bare long flag is true", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"--verbose"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Verbose.Get())
	})

	t.Run("bare short flag is true", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"-v"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Verbose.Get())
	})

	t.Run("empty long value rejected", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"--verbose="})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid boolean value "" for flag --verbose`, err.Error())
		assert.Equal(t, `expected true or false (or 1 or 0)`, errlines.Note(err))
		assert.False(t, cli.Verbose.IsSet())
	})

	t.Run("empty short value rejected", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"-v="})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid boolean value "" for flag --verbose`, err.Error())
		assert.Equal(t, `expected true or false (or 1 or 0)`, errlines.Note(err))
		assert.False(t, cli.Verbose.IsSet())
	})

	t.Run("empty map entry value rejected", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"--marks", "a="})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `value for key "a": invalid boolean value "" for flag --marks`, err.Error())
		assert.Equal(t, `expected true or false (or 1 or 0)`, errlines.Note(err))
		assert.False(t, cli.Marks.IsSet())
	})
}

func TestBinder_NegatableBool(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Location conga.OptionalFlag[bool] `help:"Follow redirects" negatable:"true" short:"L"`
	}

	t.Run("positive long flag --location", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"--location"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Location.IsSet())
		assert.True(t, cli.Location.Get())
	})

	t.Run("negative long flag --no-location", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"--no-location"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Location.IsSet())
		assert.False(t, cli.Location.Get())
	})

	t.Run("last flag wins positive then negative", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"-L", "--no-location"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Location.IsSet())
		assert.False(t, cli.Location.Get())
	})

	t.Run("last flag wins negative then positive", func(t *testing.T) {
		t.Parallel()

		cli := new(CLI)
		app := conga.New(cli).
			Args([]string{"--no-location", "-L"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Location.IsSet())
		assert.True(t, cli.Location.Get())
	})
}

type NegatedTokenCLI struct {
	noopRunner

	Port    conga.OptionalFlag[int]  `name:"port"     short:"p"`
	NetPort conga.OptionalFlag[int]  `name:"net-port"`
	Debug   conga.OptionalFlag[bool] `name:"debug"    negatable:"true" short:"d"`
	Verbose conga.OptionalFlag[bool] `name:"verbose"  short:"v"`
	NoCache conga.OptionalFlag[bool] `name:"no-cache"`
}

func TestBinder_NegatedTokenRouting(t *testing.T) {
	t.Parallel()

	t.Run("negated form of non-negatable flag is an unknown flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[NegatedTokenCLI]().Args([]string{"--no-port"})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown flag "--no-port"`, err.Error())
	})

	t.Run("negated form of non-negatable bool flag is an unknown flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[NegatedTokenCLI]().Args([]string{"--no-verbose"})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown flag "--no-verbose"`, err.Error())
	})

	t.Run("exact match on flag starting with no- binds without negation", func(t *testing.T) {
		t.Parallel()

		cli := new(NegatedTokenCLI)
		app := conga.New(cli).Args([]string{"--no-cache"})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.NoCache.Get())
	})

	t.Run("negated form of negatable bool flag still binds", func(t *testing.T) {
		t.Parallel()

		cli := new(NegatedTokenCLI)
		app := conga.New(cli).Args([]string{"--no-debug"})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.False(t, cli.Debug.Get())
	})
}

func TestBinder_NegatedTokenSuggestionSuppression(t *testing.T) {
	t.Parallel()

	t.Run("no suggestion on negated non-negatable flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[NegatedTokenCLI]().Args([]string{"--no-port"})
		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown flag "--no-port"`, err.Error())
		assert.Equal(t, "", errlines.Hint(err))
	})
}

func TestBinder_CaseInsensitiveFlagSuggestion(t *testing.T) {
	t.Parallel()

	app := conga.New[NegatedTokenCLI]().Args([]string{"--PORT"})
	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--PORT"`, err.Error())
	assert.Equal(t, `did you mean "--port"?`, errlines.Hint(err))
}

func TestBinder_ShortFlagClusteringWithEqual(t *testing.T) {
	t.Parallel()

	type ShortClusterCLI struct {
		noopRunner

		All   conga.OptionalFlag[bool] `short:"a"`
		Quiet conga.OptionalFlag[bool] `short:"q"`
		Port  conga.OptionalFlag[int]  `short:"p"`
	}

	t.Run("single short flag with equal sign", func(t *testing.T) {
		t.Parallel()

		cli := new(ShortClusterCLI)
		app := conga.New(cli).Args([]string{"-p=8080"})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 8080, cli.Port.Get())
	})

	t.Run("clustered boolean flags and final flag with equal sign", func(t *testing.T) {
		t.Parallel()

		cli := new(ShortClusterCLI)
		app := conga.New(cli).Args([]string{"-aqp=9090"})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.All.Get())
		assert.True(t, cli.Quiet.Get())
		assert.Equal(t, 9090, cli.Port.Get())
	})
}

func TestBinder_UnicodeAndEmptyPositionalArgs(t *testing.T) {
	t.Parallel()

	type PosArgsCLI struct {
		noopRunner

		Arg1 conga.OptionalArg[string] `name:"<arg1>"`
		Arg2 conga.OptionalArg[string] `name:"<arg2>"`
	}

	cli := new(PosArgsCLI)
	app := conga.New(cli).Args([]string{"", "こんにちは世界 🚀"})
	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "", cli.Arg1.Get())
	assert.True(t, cli.Arg1.IsSet())
	assert.Equal(t, "こんにちは世界 🚀", cli.Arg2.Get())
}

func TestBinder_SubcommandRequired(t *testing.T) {
	t.Parallel()

	type RequiredSubParentCLI struct {
		Subcommand conga.Command[SubcommandChildCLI] `name:"sub"`
	}

	app := conga.New[RequiredSubParentCLI]().Name("app").Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `command "app" requires a subcommand`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestBinder_FlagMissingValue(t *testing.T) {
	t.Parallel()

	type MissingValCLI struct {
		Port conga.OptionalFlag[int]    `name:"port" short:"p"`
		Host conga.OptionalFlag[string] `name:"host" short:"h"`
	}

	t.Run("long flag at end of args", func(t *testing.T) {
		t.Parallel()

		app := conga.New[MissingValCLI]().Args([]string{"--port"})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "flag --port=INT requires a value", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("long flag followed by another flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[MissingValCLI]().Args([]string{"--port", "--host", "localhost"})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "flag --port=INT requires a value", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("short flag at end of args", func(t *testing.T) {
		t.Parallel()

		app := conga.New[MissingValCLI]().Args([]string{"-p"})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "flag -p INT requires a value", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("short flag cluster followed by terminator", func(t *testing.T) {
		t.Parallel()

		app := conga.New[MissingValCLI]().Args([]string{"-p", "--"})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "flag -p INT requires a value", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("long flag followed by terminator", func(t *testing.T) {
		t.Parallel()

		app := conga.New[MissingValCLI]().Args([]string{"--port", "--"})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "flag --port=INT requires a value", err.Error())
	})
}

func TestBinder_TerminatorAfterValueFlagDoesNotRouteSubcommand(t *testing.T) {
	t.Parallel()

	type ChildCLI struct {
		noopRunner
	}

	type RootCLI struct {
		noopRunner

		Port  conga.OptionalFlag[int] `name:"port"`
		Child conga.Command[ChildCLI]
	}

	app := conga.New[RootCLI]().Args([]string{"--port", "--", "child"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "flag --port=INT requires a value", err.Error())
}

func TestBinder_SliceValidationDelegation(t *testing.T) {
	t.Parallel()

	type SliceValCLI struct {
		noopRunner

		Ports conga.OptionalFlag[[]int] `items:"1..3" name:"ports" range:"1024..65535"`
	}

	t.Run("valid slice elements and count", func(t *testing.T) {
		t.Parallel()

		cli := new(SliceValCLI)
		app := conga.New(cli).Args([]string{"--ports", "8080,9090"})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []int{8080, 9090}, cli.Ports.Get())
	})

	t.Run("element out of range", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SliceValCLI]().Args([]string{"--ports", "8080,80"})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 80 is out of range [1024..65535] for flag --ports", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("too many items", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SliceValCLI]().Args([]string{"--ports", "1024,1025,1026,1027"})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "item count 4 is out of range [1..3] for flag --ports", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})
}

func TestBinder_ArgCoercionError(t *testing.T) {
	t.Parallel()

	type ArgRangeCLI struct {
		Count conga.RequiredArg[int] `name:"<count>"`
	}

	app := conga.New[ArgRangeCLI]().Args([]string{"not-a-number"})
	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid integer value "not-a-number" for argument <count>`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestBinder_PositionalMap(t *testing.T) {
	t.Parallel()

	type MapArgCLI struct {
		noopRunner

		Labels conga.RequiredArg[map[string]string] `name:"<labels...>"`
	}

	cli := new(MapArgCLI)
	app := conga.New(cli).Args([]string{"env=prod", "team=infra"})
	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assertx.Len(t, cli.Labels.Get(), 2)
	assert.Equal(t, "prod", cli.Labels.Get()["env"])
	assert.Equal(t, "infra", cli.Labels.Get()["team"])
}

func TestBinder_ShortClusterAttachedValues(t *testing.T) {
	t.Parallel()

	type FlagsCLI struct {
		noopRunner

		Verbose conga.OptionalFlag[bool]   `name:"verbose" negatable:"" short:"v"`
		Output  conga.OptionalFlag[string] `name:"output"  short:"o"`
		Format  conga.OptionalFlag[string] `name:"format"  short:"f"`
	}

	t.Run("cluster preserves attached value on embedded non-bool flag", func(t *testing.T) {
		t.Parallel()

		cli := new(FlagsCLI)
		app := conga.New(cli).Args([]string{"-vof=json"})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Verbose.Get())
		assert.Equal(t, "f=json", cli.Output.Get())
	})

	t.Run("cluster assigns attached value to terminal non-bool flag", func(t *testing.T) {
		t.Parallel()

		cli := new(FlagsCLI)
		app := conga.New(cli).Args([]string{"-vo=file.txt"})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Verbose.Get())
		assert.Equal(t, "file.txt", cli.Output.Get())
	})

	t.Run("short bool flag with attached boolean value", func(t *testing.T) {
		t.Parallel()

		cli := new(FlagsCLI)
		app := conga.New(cli).Args([]string{"-v=false"})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.False(t, cli.Verbose.Get())
		assert.True(t, cli.Verbose.IsSet())
	})

	t.Run("short bool flag with invalid attached value returns a usage error", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FlagsCLI]().Args([]string{"-v=notabool"})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid boolean value "notabool" for flag --verbose`, err.Error())
		assert.Equal(t, "expected true or false (or 1 or 0)", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("negated flag with attached value returns a usage error", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FlagsCLI]().Args([]string{"--no-verbose=true"})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `flag --no-verbose does not take a value`, err.Error())
	})
}

func TestBinder_DashArgsBare(t *testing.T) {
	t.Parallel()

	type BareDashCLI struct {
		noopRunner

		Extra conga.DashArgs `name:"options"`
	}

	t.Run("bare double dash marks DashArgs as set with empty slice", func(t *testing.T) {
		t.Parallel()

		cli := new(BareDashCLI)
		app := conga.New(cli).Args([]string{"--"})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Extra.IsSet())
		assert.Equal(t, 0, cli.Extra.Len())
	})

	t.Run("omitted double dash leaves DashArgs unset", func(t *testing.T) {
		t.Parallel()

		cli := new(BareDashCLI)
		app := conga.New(cli).Args([]string{})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.False(t, cli.Extra.IsSet())
	})
}

func TestBinder_RawArgsWithDoubleDash(t *testing.T) {
	t.Parallel()

	type RawWithDashCLI struct {
		noopRunner

		Target conga.RequiredArg[string] `name:"<target>"`
		Rest   conga.RawArgs             `name:"[rest...]"`
	}

	cli := new(RawWithDashCLI)
	app := conga.New(cli).Args([]string{"mytarget", "--", "arg1", "--flag", "arg2"})
	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "mytarget", cli.Target.Get())
	assert.True(t, cli.Rest.IsSet())
	assert.Equal(t, []string{"arg1", "--flag", "arg2"}, cli.Rest.Get())
}

func TestBinder_EmptyStringEnvFallsThrough(t *testing.T) {
	type StringEnvCLI struct {
		noopRunner

		Name conga.OptionalFlag[string] `default:"default-name" env:"CONGA_TEST_APP_NAME" name:"name"`
	}

	t.Setenv("CONGA_TEST_APP_NAME", "")

	cli := new(StringEnvCLI)
	app := conga.New(cli).Args([]string{})
	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "default-name", cli.Name.Get())
	assert.True(t, cli.Name.IsSet())
	assert.Equal(t, conga.SourceDefault, cli.Name.Source())
}

//nolint:paralleltest // t.Setenv cannot be used with t.Parallel
func TestBinder_EmptyEnvFallsThroughForEveryType(t *testing.T) {
	type namedString string

	type EmptyEnvCLI struct {
		noopRunner

		Text     conga.OptionalFlag[string]            `default:"text-default"             env:"CONGA_TEST_APP_EMPTY_TEXT"`
		Named    conga.OptionalFlag[namedString]       `default:"named-default"            env:"CONGA_TEST_APP_EMPTY_NAMED"`
		Flag     conga.OptionalFlag[bool]              `default:"true"                     env:"CONGA_TEST_APP_EMPTY_BOOL"`
		Count    conga.OptionalFlag[int]               `default:"7"                        env:"CONGA_TEST_APP_EMPTY_INT"`
		Timeout  conga.OptionalFlag[time.Duration]     `default:"3s"                       env:"CONGA_TEST_APP_EMPTY_DURATION"`
		Tags     conga.OptionalFlag[[]string]          `default:"one,two"                  env:"CONGA_TEST_APP_EMPTY_SLICE"`
		Metadata conga.OptionalFlag[map[string]string] `default:"key=value"                env:"CONGA_TEST_APP_EMPTY_MAP"`
		Occurred conga.Counter                         `env:"CONGA_TEST_APP_EMPTY_COUNTER"`
	}

	for _, key := range []string{
		"CONGA_TEST_APP_EMPTY_TEXT", "CONGA_TEST_APP_EMPTY_NAMED", "CONGA_TEST_APP_EMPTY_BOOL", "CONGA_TEST_APP_EMPTY_INT",
		"CONGA_TEST_APP_EMPTY_DURATION", "CONGA_TEST_APP_EMPTY_SLICE", "CONGA_TEST_APP_EMPTY_MAP", "CONGA_TEST_APP_EMPTY_COUNTER",
	} {
		t.Setenv(key, "")
	}

	cli := new(EmptyEnvCLI)
	app := conga.New(cli).Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "text-default", cli.Text.Get())
	assert.Equal(t, namedString("named-default"), cli.Named.Get())
	assert.True(t, cli.Flag.Get())
	assert.Equal(t, 7, cli.Count.Get())
	assert.Equal(t, 3*time.Second, cli.Timeout.Get())
	assert.Equal(t, []string{"one", "two"}, cli.Tags.Get())
	assert.Equal(t, map[string]string{"key": "value"}, cli.Metadata.Get())
	assert.False(t, cli.Occurred.IsSet())
	assert.Equal(t, conga.SourceDefault, cli.Text.Source())
	assert.Equal(t, conga.SourceDefault, cli.Named.Source())
	assert.Equal(t, conga.SourceDefault, cli.Flag.Source())
	assert.Equal(t, conga.SourceDefault, cli.Count.Source())
	assert.Equal(t, conga.SourceDefault, cli.Timeout.Source())
	assert.Equal(t, conga.SourceDefault, cli.Tags.Source())
	assert.Equal(t, conga.SourceDefault, cli.Metadata.Source())
}

func TestBinder_EmptyStringConfig(t *testing.T) {
	t.Parallel()

	type StringConfigCLI struct {
		noopRunner

		Name conga.OptionalFlag[string] `config:"name" default:"default-name" name:"name"`
	}

	cli := new(StringConfigCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"name": ""}`))).
		Args([]string{})
	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "", cli.Name.Get())
	assert.True(t, cli.Name.IsSet())
	assert.Equal(t, conga.SourceConfig, cli.Name.Source())
}

func TestBinder_CounterCoercionError(t *testing.T) {
	t.Parallel()

	type CounterCLI struct {
		noopRunner

		Verbosity conga.Counter `name:"v" short:"v"`
	}

	configPath := writeConfigFile(t, `{"v": "not-a-number"}`)
	app := conga.New[CounterCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid unsigned integer value "not-a-number" for flag --v`, err.Error())
	assert.Equal(t, []string{`config key "v" in config file "` + configPath + `", line 1, column 7`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t,
		"invalid unsigned integer value \"not-a-number\" for flag --v\n  from: config key \"v\" in config file \""+configPath+"\", line 1, column 7",
		conga.DiagnosticOf(err).Render(),
	)
}

type repeatedScalarCLI struct {
	noopRunner

	Name  conga.OptionalFlag[string] `name:"name"`
	Port  conga.OptionalFlag[int]    `name:"port"`
	Token conga.RequiredFlag[int]    `name:"token"`
}

func TestBinder_RepeatedScalarFlagLastWins(t *testing.T) {
	t.Parallel()

	t.Run("string", func(t *testing.T) {
		t.Parallel()

		cli := new(repeatedScalarCLI)
		app := conga.New(cli).
			Args([]string{"--token", "1", "--name", "first", "--name", "second"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "second", cli.Name.Get())
		assert.Equal(t, conga.SourceCLI, cli.Name.Source())
	})

	t.Run("int", func(t *testing.T) {
		t.Parallel()

		cli := new(repeatedScalarCLI)
		app := conga.New(cli).
			Args([]string{"--token", "1", "--port", "1", "--port", "2"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 2, cli.Port.Get())
		assert.Equal(t, conga.SourceCLI, cli.Port.Source())
	})

	t.Run("required flag", func(t *testing.T) {
		t.Parallel()

		cli := new(repeatedScalarCLI)
		app := conga.New(cli).
			Args([]string{"--token", "1", "--token", "3"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 3, cli.Token.Get())
		assert.Equal(t, conga.SourceCLI, cli.Token.Source())
	})
}

func TestBinder_RepeatedScalarFlagInvalidEarlierOccurrence(t *testing.T) {
	t.Parallel()

	t.Run("optional flag", func(t *testing.T) {
		t.Parallel()

		cli := new(repeatedScalarCLI)
		app := conga.New(cli).
			Args([]string{"--token", "1", "--port", "abc", "--port", "5"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid integer value "abc" for flag --port`, err.Error())
		assert.Equal(t, conga.SourceNone, cli.Port.Source())
		assert.Equal(t, 0, cli.Port.Get())
	})

	t.Run("required flag", func(t *testing.T) {
		t.Parallel()

		cli := new(repeatedScalarCLI)
		app := conga.New(cli).
			Args([]string{"--token", "x", "--token", "3"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid integer value "x" for flag --token`, err.Error())
		assert.Equal(t, conga.SourceNone, cli.Token.Source())
		assert.Equal(t, 0, cli.Token.Get())
	})
}

type quotedInputDeployCmd struct {
	noopRunner

	Target conga.OptionalFlag[string] `name:"target"`
	Quiet  conga.OptionalFlag[bool]   `name:"quiet"  negatable:"true"`
}

type quotedInputMeanCmd struct {
	noopRunner
}

type quotedInputCLI struct {
	Verbose conga.Counter                       `name:"verbose"  short:"v"`
	Loud    conga.OptionalFlag[bool]            `name:"loud"     negatable:"true"`
	Port    conga.OptionalFlag[int]             `name:"port"`
	Literal conga.OptionalFlag[bool]            `name:"no-cache"`
	Mean    conga.Command[quotedInputMeanCmd]   `name:"mean"`
	Deploy  conga.Command[quotedInputDeployCmd] `name:"deploy"`
	Secret  conga.Command[quotedInputMeanCmd]   `hidden:"true"   name:"secretive"`
}

func TestBinder_QuotesTypedInputAndSuggestions(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("é", 200)
	fifty := strings.Repeat("é", 50)

	tests := []struct {
		name    string
		args    []string
		message string
		hint    string
	}{
		{name: "long flag with suggestion", args: []string{"--prot", "1"}, message: `unknown flag "--prot"`, hint: `did you mean "--port"?`},
		{name: "long flag without suggestion", args: []string{"--zzzzzzzz"}, message: `unknown flag "--zzzzzzzz"`},
		{name: "long flag with value", args: []string{"--prot=1"}, message: `unknown flag "--prot"`, hint: `did you mean "--port"?`},
		{name: "long flag with space", args: []string{"--po rt=1"}, message: `unknown flag "--po rt"`, hint: `did you mean "--port"?`},
		{name: "long flag truncated", args: []string{"--" + long}, message: `unknown flag "--` + fifty + `…"`},
		{name: "long flag escape sequence", args: []string{"--zz\x1b[31m"}, message: `unknown flag "--zz\x1b[31m"`},
		{name: "negated token", args: []string{"--no-prot"}, message: `unknown flag "--no-prot"`},
		{name: "negated token with negatable match", args: []string{"--no-lod"}, message: `unknown flag "--no-lod"`, hint: `did you mean "--no-loud"?`},
		{name: "negated token with negatable match and value", args: []string{"--no-lod=1"}, message: `unknown flag "--no-lod"`, hint: `did you mean "--no-loud"?`},
		{name: "negated token with no negatable match", args: []string{"--no-zzzzzzzz"}, message: `unknown flag "--no-zzzzzzzz"`},
		{name: "negated token literal no- flag", args: []string{"--no-cach"}, message: `unknown flag "--no-cach"`, hint: `did you mean "--no-cache"?`},
		{name: "short flag", args: []string{"-x"}, message: `unknown flag "-x"`},
		{name: "short flag with value", args: []string{"-x=1"}, message: `unknown flag "-x"`},
		{name: "short help without help flag short", args: []string{"-h"}, message: `unknown flag "-h"`, hint: `did you mean "--help"?`},
		{name: "cluster", args: []string{"-xyz"}, message: `unknown shorthand flag 'x' in "-xyz"`},
		{name: "cluster with value", args: []string{"-xyz=1"}, message: `unknown shorthand flag 'x' in "-xyz"`},
		{name: "cluster with known rune", args: []string{"-vxz"}, message: `unknown shorthand flag 'x' in "-vxz"`},
		{name: "cluster non-ASCII rune", args: []string{"-vé"}, message: `unknown shorthand flag 'é' in "-vé"`},
		{name: "cluster control rune", args: []string{"-v\x01"}, message: `unknown shorthand flag '\x01' in "-v\x01"`},
		{name: "cluster truncated", args: []string{"-x" + long}, message: `unknown shorthand flag 'x' in "-x` + strings.Repeat("é", 49) + `…"`},
		{name: "command with suggestion", args: []string{"maen"}, message: `unknown command "maen"`, hint: `did you mean "mean"?`},
		{name: "command typo", args: []string{"deplyo"}, message: `unknown command "deplyo"`, hint: `did you mean "deploy"?`},
		{name: "command with space", args: []string{"dep loy"}, message: `unknown command "dep loy"`, hint: `did you mean "deploy"?`},
		{name: "command at the truncation limit", args: []string{fifty}, message: `unknown command "` + fifty + `"`},
		{name: "command truncated", args: []string{long}, message: `unknown command "` + fifty + `…"`},
		{name: "command escape sequence", args: []string{"deplo\x1b[31m"}, message: `unknown command "deplo\x1b[31m"`},
		{name: "counter long value", args: []string{"--verbose=2"}, message: `flag --verbose does not take a value`},
		{name: "counter short value", args: []string{"-v=2"}, message: `flag -v does not take a value`},
		{name: "counter cluster value", args: []string{"-vv=2"}, message: `flag -v does not take a value`},
		{name: "counter empty value", args: []string{"--verbose="}, message: `flag --verbose does not take a value`},
		{name: "negated bool value", args: []string{"--no-loud=true"}, message: `flag --no-loud does not take a value`},
		{name: "subcommand flag", args: []string{"deploy", "--targt", "1"}, message: `unknown flag "--targt"`, hint: `did you mean "--target"?`},
		{name: "subcommand flag without suggestion", args: []string{"deploy", "--zzzz"}, message: `unknown flag "--zzzz"`},
		{name: "subcommand flag with value", args: []string{"deploy", "--targt=1"}, message: `unknown flag "--targt"`, hint: `did you mean "--target"?`},
		{name: "subcommand flag with space", args: []string{"deploy", "--tar get=1"}, message: `unknown flag "--tar get"`, hint: `did you mean "--target"?`},
		{name: "subcommand flag truncated", args: []string{"deploy", "--" + long}, message: `unknown flag "--` + fifty + `…"`},
		{name: "subcommand flag escape sequence", args: []string{"deploy", "--zz\x1b[31m"}, message: `unknown flag "--zz\x1b[31m"`},
		{name: "subcommand negated token", args: []string{"deploy", "--no-targt"}, message: `unknown flag "--no-targt"`},
		{name: "subcommand negated token with negatable match", args: []string{"deploy", "--no-quit"}, message: `unknown flag "--no-quit"`, hint: `did you mean "--no-quiet"?`},
		{name: "subcommand negated token reaches root negatable", args: []string{"deploy", "--no-lod"}, message: `unknown flag "--no-lod"`, hint: `did you mean "--no-loud"?`},
		{name: "empty command", args: []string{""}, message: `unknown command ""`},
		{name: "hidden command not suggested", args: []string{"secretiv"}, message: `unknown command "secretiv"`},
		{name: "operand after terminator near a command name", args: []string{"--", "deplo"}, message: `unexpected argument "deplo"`},
		{name: "unexpected argument truncated", args: []string{"deploy", "--", long}, message: `unexpected argument "` + fifty + `…"`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[quotedInputCLI]().Name("tool").Args(test.args)

			err := app.Run()

			usage := assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, test.message, err.Error())
			assert.Equal(t, test.hint, usage.Hint())
			assert.Equal(t, 2, usage.ExitCode())
		})
	}
}

type suggestionOrderCLI struct {
	noopRunner

	Loud conga.OptionalFlag[bool] `name:"loud" negatable:"true"`
	Load conga.OptionalFlag[bool] `name:"load" negatable:"true"`
}

type suggestionHiddenCLI struct {
	noopRunner

	Secret conga.OptionalFlag[bool] `hidden:"true" name:"secret" negatable:"true"`
}

type suggestionHiddenCloserCLI struct {
	noopRunner

	Secret conga.OptionalFlag[bool] `hidden:"true" name:"secret"`
	Secure conga.OptionalFlag[bool] `name:"secure"`
}

type suggestionNowCLI struct {
	noopRunner

	Now conga.OptionalFlag[bool] `name:"now"`
}

type suggestionNoPrefixedCLI struct {
	noopRunner

	Color conga.OptionalFlag[bool] `name:"no-color" negatable:"true"`
}

type suggestionNoPrefixSuffixCLI struct {
	noopRunner

	NoCache conga.OptionalFlag[bool] `name:"no-cache"`
	Cached  conga.OptionalFlag[bool]
}

type suggestionNoPrefixDistanceCLI struct {
	noopRunner

	Sort    conga.OptionalFlag[bool] `name:"sort"     negatable:"true"`
	NoShort conga.OptionalFlag[bool] `name:"no-short"`
}

type suggestionCaseNoPrefixCLI struct {
	noopRunner

	Loud         conga.OptionalFlag[bool]   `name:"loud"           negatable:"true"`
	VerboseOut   conga.OptionalFlag[bool]   `name:"verbose-output" negatable:"true"`
	OutputFormat conga.OptionalFlag[string] `name:"output-format"`
}

type suggestionShadowedByHiddenNoPrefixCLI struct {
	noopRunner

	HiddenNoForce conga.OptionalFlag[bool] `hidden:"true" name:"no-force"`
	Force         conga.OptionalFlag[bool] `name:"force"  negatable:"true"`
}

type suggestionShadowedByAliasNoPrefixCLI struct {
	noopRunner

	DisableForce conga.OptionalFlag[bool] `aliases:"no-force" name:"disable-force"`
	Force        conga.OptionalFlag[bool] `name:"force"       negatable:"true"`
}

type suggestionCase struct {
	name    string
	args    []string
	message string
	hint    string
}

func runSuggestions[T any](t *testing.T, rows []suggestionCase) {
	t.Helper()

	for _, test := range rows {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[T]().Args(test.args)

			err := app.Run()

			usage := assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, test.message, err.Error())
			assert.Equal(t, test.hint, usage.Hint())
		})
	}
}

func TestBinder_FlagSuggestionOrderHiddenAndNoPrefix(t *testing.T) {
	t.Parallel()

	runSuggestions[suggestionOrderCLI](t, []suggestionCase{
		{name: "tie on negation", args: []string{"--no-lod"}, message: `unknown flag "--no-lod"`, hint: `did you mean "--no-load"?`},
		{name: "tie on plain", args: []string{"--lod"}, message: `unknown flag "--lod"`, hint: `did you mean "--load"?`},
	})
	runSuggestions[suggestionHiddenCLI](t, []suggestionCase{
		{name: "hidden plain", args: []string{"--secrt"}, message: `unknown flag "--secrt"`},
		{name: "hidden negated", args: []string{"--no-secrt"}, message: `unknown flag "--no-secrt"`},
	})
	runSuggestions[suggestionHiddenCloserCLI](t, []suggestionCase{
		{name: "hidden flag closer than a visible one", args: []string{"--secrt"}, message: `unknown flag "--secrt"`, hint: `did you mean "--secure"?`},
	})
	runSuggestions[suggestionNowCLI](t, []suggestionCase{
		{name: "bare no- prefix", args: []string{"--no-"}, message: `unknown flag "--no-"`},
	})
	runSuggestions[suggestionNoPrefixedCLI](t, []suggestionCase{
		{name: "negated literal no- flag", args: []string{"--no-colr"}, message: `unknown flag "--no-colr"`, hint: `did you mean "--no-color"?`},
		{name: "double negated literal no- flag", args: []string{"--no-no-colr"}, message: `unknown flag "--no-no-colr"`, hint: `did you mean "--no-no-color"?`},
		{name: "uppercase no- prefix on literal no- flag", args: []string{"--NO-COLR"}, message: `unknown flag "--NO-COLR"`, hint: `did you mean "--no-color"?`},
	})
	runSuggestions[suggestionNoPrefixSuffixCLI](t, []suggestionCase{
		{name: "suffix of a literal no- flag is no candidate for a plain token", args: []string{"--cache"}, message: `unknown flag "--cache"`, hint: `did you mean "--cached"?`},
	})
	runSuggestions[suggestionNoPrefixDistanceCLI](t, []suggestionCase{
		{name: "closer literal no- flag beats negatable", args: []string{"--no-shrt"}, message: `unknown flag "--no-shrt"`, hint: `did you mean "--no-short"?`},
	})
	runSuggestions[suggestionCaseNoPrefixCLI](t, []suggestionCase{
		{name: "uppercase no- prefix on short negatable", args: []string{"--NO-LOUD"}, message: `unknown flag "--NO-LOUD"`, hint: `did you mean "--no-loud"?`},
		{name: "mixed-case no- prefix on short negatable", args: []string{"--No-Loud"}, message: `unknown flag "--No-Loud"`, hint: `did you mean "--no-loud"?`},
		{name: "uppercase no- prefix on long negatable preserves polarity", args: []string{"--NO-VERBOSE-OUTPUT"}, message: `unknown flag "--NO-VERBOSE-OUTPUT"`, hint: `did you mean "--no-verbose-output"?`},
		{name: "uppercase no- prefix on non-negatable suppresses hint", args: []string{"--NO-OUTPUT-FORMAT"}, message: `unknown flag "--NO-OUTPUT-FORMAT"`},
	})
}

// A literal "no-<name>" spelling beside a negatable "<name>" flag is
// rejected at schema build because the negatable flag reserves it.
func TestBinder_NoPrefixReservationRejected(t *testing.T) {
	t.Parallel()

	t.Run("hidden literal no-force", func(t *testing.T) {
		t.Parallel()

		app := conga.New[suggestionShadowedByHiddenNoPrefixCLI]().Args(nil)

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, "struct suggestionShadowedByHiddenNoPrefixCLI field Force: duplicate flag --no-force", err.Error())
		assert.Equal(t, "already declared by field HiddenNoForce", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("alias no-force", func(t *testing.T) {
		t.Parallel()

		app := conga.New[suggestionShadowedByAliasNoPrefixCLI]().Args(nil)

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, "struct suggestionShadowedByAliasNoPrefixCLI field Force: duplicate flag --no-force", err.Error())
		assert.Equal(t, "already declared by field DisableForce", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})
}

func TestBinder_PlainStringMapConfigPreservesSpaces(t *testing.T) {
	t.Parallel()

	type plainMapCLI struct {
		noopRunner

		Tags conga.OptionalFlag[map[string]string] `name:"tags"`
	}

	configPath := writeConfigFile(t, `{"tags": {" a ": " b "}}`)
	cli := new(plainMapCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args(nil)

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{" a ": " b "}, cli.Tags.Get())
	assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
}

func TestBinder_ExplicitEnvTagIgnoresAppEnvPrefix(t *testing.T) {
	t.Setenv("CONGA_TEST_APP_PORT", "9090")

	type explicitEnvCLI struct {
		noopRunner

		Port conga.OptionalFlag[int] `env:"CONGA_TEST_EXPLICIT_PORT" name:"port"`
	}

	cli := new(explicitEnvCLI)
	app := conga.New(cli).
		EnvPrefix("CONGA_TEST_APP_").
		Args(nil)

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.False(t, cli.Port.IsSet())
	assert.Equal(t, 0, cli.Port.Get())
	assert.Equal(t, conga.SourceNone, cli.Port.Source())
}

type trailingTerminatorChildCLI struct {
	Extra conga.DashArgs
	ran   bool
}

func (c *trailingTerminatorChildCLI) Run(_ context.Context, _ *conga.Session) error {
	c.ran = true

	return nil
}

type trailingTerminatorRootCLI struct {
	Verbose conga.OptionalFlag[bool]                  `short:"v"`
	Child   conga.Command[trailingTerminatorChildCLI] `implicit:"true" name:"child"`
	ran     bool
}

func (r *trailingTerminatorRootCLI) Run(_ context.Context, _ *conga.Session) error {
	r.ran = true

	return nil
}

func TestBinder_TrailingTerminatorWithoutOperandsRunsRoot(t *testing.T) {
	t.Parallel()

	cli := new(trailingTerminatorRootCLI)
	app := conga.New(cli).Args([]string{"--"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.True(t, cli.ran)
	assert.False(t, cli.Child.IsSelected())
	assert.False(t, cli.Child.Get().ran)
}

func TestBinder_ShortFlagDoesNotEnterImplicitSubcommand(t *testing.T) {
	t.Parallel()

	cli := new(trailingTerminatorRootCLI)
	app := conga.New(cli).Args([]string{"-v"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.True(t, cli.ran)
	assert.True(t, cli.Verbose.Get())
	assert.False(t, cli.Child.IsSelected())
	assert.False(t, cli.Child.Get().ran)
}

func TestBinder_UnknownShortFlagDoesNotEnterImplicitSubcommand(t *testing.T) {
	t.Parallel()

	app := conga.New[trailingTerminatorRootCLI]().Name("app").Args([]string{"-z"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	usageErr := assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "-z"`, err.Error())
	assert.Equal(t, "app", usageErr.CommandPath())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestBinder_UnknownShortFlagOnBranchCommand(t *testing.T) {
	t.Parallel()

	app := conga.New[unknownCommandBranchCLI]().Name("tool").Args([]string{"-z"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "-z"`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestBinder_StdinSecondClaimFromEnv(t *testing.T) {
	t.Setenv("CONGA_TEST_STDIN_SECOND", "-")

	type stdinConflictCLI struct {
		noopRunner

		First  conga.OptionalFlag[conga.FileContent] `name:"first"                  stdin:"true"`
		Second conga.OptionalFlag[conga.FileContent] `env:"CONGA_TEST_STDIN_SECOND" name:"second" stdin:"true"`
	}

	app := conga.New[stdinConflictCLI]().
		Stdin(strings.NewReader("payload")).
		Args([]string{"--first", "-"})

	result := runClassification(t, app)

	assert.Error(t, result.err)
	assertx.NotErrorAs[*conga.UsageError](t, result.err)
	assert.Equal(t, "stdin can only be read once", result.err.Error())
	assert.Equal(t, `--first and CONGA_TEST_STDIN_SECOND both use "-"`, errlines.Note(result.err))
	assert.Equal(t, "", errlines.Hint(result.err))
	assert.Zero(t, errlines.Origins(result.err))
	assert.Equal(t, 1, result.exitCode)
	assert.False(t, result.usageShown)
}

type lowerMapKey string

func (k *lowerMapKey) UnmarshalText(text []byte) error {
	*k = lowerMapKey(strings.ToLower(string(text)))

	return nil
}

type registeredLowerKey string

func parseRegisteredLowerKey(text string) (registeredLowerKey, error) {
	return registeredLowerKey(strings.ToLower(text)), nil
}

type mapLimitScore int

func (s *mapLimitScore) UnmarshalText(text []byte) error {
	parsed, err := strconv.Atoi(string(text))
	if err != nil {
		return err
	}

	*s = mapLimitScore(parsed)

	return nil
}

func (s mapLimitScore) Validate(_ context.Context) error {
	if s < 0 || s > 100 {
		return fmt.Errorf("score %d must be between 0 and 100", s)
	}

	return nil
}

type mapTextValue string

func (v mapTextValue) MarshalText() ([]byte, error) {
	return []byte(v), nil
}

type cascadingKeySpellingCLI struct {
	noopRunner

	Config conga.ConfigFile                        `multi:"true"  name:"config-file"`
	Limits conga.OptionalFlag[map[lowerMapKey]int] `name:"limits"`
}

type docKeySpellingCLI struct {
	noopRunner

	Config   conga.ConfigFile                        `multi:"true"  name:"config-file"`
	Limits   conga.OptionalFlag[map[lowerMapKey]int] `name:"limits"`
	document *conga.ConfigDocument
}

func (c *docKeySpellingCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	if c.document != nil {
		handle.SetConfig(c.document)
	}

	return nil
}

type docSubCmd struct {
	noopRunner

	Limits conga.OptionalFlag[map[lowerMapKey]int] `config:"res.limits" name:"limits"`
}

type docSubKeySpellingCLI struct {
	Sub      conga.Command[docSubCmd] `name:"sub"`
	document *conga.ConfigDocument
}

func (c *docSubKeySpellingCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	if c.document != nil {
		handle.SetConfig(c.document)
	}

	return nil
}

func assertDuplicateKeyError[T any](t *testing.T, app *conga.App[T], wantKey, wantFirst, wantOrigin string) {
	t.Helper()

	result := runClassification(t, app)

	assert.Error(t, result.err)
	assertx.NotErrorAs[*conga.UsageError](t, result.err)
	assert.Equal(t, fmt.Sprintf("duplicate key %q for flag --limits", wantKey), result.err.Error())
	assert.Equal(t, fmt.Sprintf("%q is the same key", wantFirst), errlines.Note(result.err))
	assert.Equal(t, []string{wantOrigin}, errlines.Origins(result.err))
	assert.Equal(t, 1, result.exitCode)
	assert.False(t, result.usageShown)
}

func TestBinder_ConfigMapNearestFileWinsKeySpelling(t *testing.T) {
	t.Parallel()

	farPath := writeConfigFixture(t, "far.json", []byte(`{"limits": {"cpu": 2}}`))
	nearPath := writeConfigFixture(t, "near.json", []byte(`{"limits": {"CPU": 1}}`))

	cli := new(cascadingKeySpellingCLI)
	app := conga.New(cli).
		Name("app").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
	assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
	assert.Equal(t, nearPath, cli.Limits.SourceDetail())
}

// Key collision matrix dimensions:
//   - Meeting point: near file over far file; document over file; two document
//     calls; one file; one document call (List, String, Text, Map).
//   - Key type (near over far, one file): own UnmarshalText that lowercases;
//     network.HTTPMethod; parser registered with App.RegisterType; plain string
//     (trimming only, one-file rows test " a" and "a " beside "a").
//   - Value type (near over far with good and bad far values): int; string (no
//     bad value); bool; time.Duration; conga.ByteSize; SelfValidator.
//   - Format (near over far, one file): JSON, YAML, TOML (no position), HCL.
//   - Form (one file; near and far in different forms): object, list, string.
//
// Every collision runs with the nearer spelling sorting first and last.
func TestBinder_ConfigMapKeySpellings_Matrix(t *testing.T) {
	t.Parallel()

	spellingOrders := []struct {
		name string
		far  string
		near string
	}{
		{name: "near sorts first", far: "CPU", near: "cpu"},
		{name: "near sorts last", far: "cpu", near: "CPU"},
	}

	t.Run("meeting points", func(t *testing.T) {
		t.Parallel()

		for _, order := range spellingOrders {
			t.Run("near file over far file/"+order.name, func(t *testing.T) {
				t.Parallel()

				farPath := writeConfigFixture(t, "far.json", []byte(fmt.Sprintf(`{"limits": {%q: 2}}`, order.far)))
				nearPath := writeConfigFixture(t, "near.json", []byte(fmt.Sprintf(`{"limits": {%q: 1}}`, order.near)))

				cli := new(cascadingKeySpellingCLI)
				app := conga.New(cli).
					Name("app").
					RegisterDecoder(".json", json.Decode).
					ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
					Args([]string{})

				assert.NoError(t, app.RunContext(t.Context()))
				assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
				assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
				assert.Equal(t, nearPath, cli.Limits.SourceDetail())
			})

			t.Run("document over file/"+order.name, func(t *testing.T) {
				t.Parallel()

				farPath := writeConfigFixture(t, "far.json", []byte(fmt.Sprintf(`{"limits": {%q: 2}}`, order.far)))

				var doc conga.ConfigDocument
				doc.From("profile").Map("limits", map[string]string{order.near: "1"})

				cli := &docKeySpellingCLI{document: &doc}
				app := conga.New(cli).
					Name("app").
					RegisterDecoder(".json", json.Decode).
					ConfigOptions(conga.ConfigPaths(farPath), conga.ConfigCascading()).
					Args([]string{})

				assert.NoError(t, app.RunContext(t.Context()))
				assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
				assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
				assert.Equal(t, "profile", cli.Limits.SourceDetail())
			})

			t.Run("document over bad file value/"+order.name, func(t *testing.T) {
				t.Parallel()

				farPath := writeConfigFixture(t, "far.json", []byte(fmt.Sprintf(`{"limits": {%q: "x"}}`, order.far)))

				var doc conga.ConfigDocument
				doc.From("profile").Map("limits", map[string]string{order.near: "1"})

				cli := &docKeySpellingCLI{document: &doc}
				app := conga.New(cli).
					Name("app").
					RegisterDecoder(".json", json.Decode).
					ConfigOptions(conga.ConfigPaths(farPath), conga.ConfigCascading()).
					Args([]string{})

				assert.NoError(t, app.RunContext(t.Context()))
				assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
				assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
				assert.Equal(t, "profile", cli.Limits.SourceDetail())
			})

			t.Run("two document calls/"+order.name, func(t *testing.T) {
				t.Parallel()

				var doc conga.ConfigDocument
				doc.From("first").Section("limits").String(order.far, "2")
				doc.From("second").Section("limits").String(order.near, "1")

				cli := &docKeySpellingCLI{document: &doc}
				app := conga.New(cli).Name("app").Args([]string{})

				assert.NoError(t, app.RunContext(t.Context()))
				assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
				assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
				assert.Equal(t, "second", cli.Limits.SourceDetail())
			})

			t.Run("one file/"+order.name, func(t *testing.T) {
				t.Parallel()

				path := writeConfigFixture(t, "both.json", []byte(fmt.Sprintf(`{"limits": {%q: 2, %q: 1}}`, order.far, order.near)))
				col := strings.Index(fmt.Sprintf(`{"limits": {%q: 2, %q: 1}}`, order.far, order.near), `"cpu":`) + len(`"cpu": `) + 1
				app := conga.New[cascadingKeySpellingCLI]().
					RegisterDecoder(".json", json.Decode).
					ConfigOptions(conga.ConfigExplicit(path)).
					Args([]string{})

				assertDuplicateKeyError(t, app, "cpu", "CPU", fmt.Sprintf(`config key "limits" in config file %s, line 1, column %d`, `"`+path+`"`, col))
			})
		}

		docCalls := []struct {
			name  string
			build func(*conga.ConfigDocument)
		}{
			{
				name: "List",
				build: func(doc *conga.ConfigDocument) {
					doc.From("profile").List("limits", []string{"cpu=2", "CPU=1"})
				},
			},
			{
				name: "String",
				build: func(doc *conga.ConfigDocument) {
					doc.From("profile").String("limits", "cpu=2,CPU=1")
				},
			},
			{
				name: "Text",
				build: func(doc *conga.ConfigDocument) {
					doc.From("profile").Text("limits", mapTextValue("cpu=2,CPU=1"))
				},
			},
			{
				name: "Map",
				build: func(doc *conga.ConfigDocument) {
					doc.From("profile").Map("limits", map[string]string{"cpu": "2", "CPU": "1"})
				},
			},
		}

		for _, call := range docCalls {
			t.Run("one document call/"+call.name, func(t *testing.T) {
				t.Parallel()

				var doc conga.ConfigDocument
				call.build(&doc)

				cli := &docKeySpellingCLI{document: &doc}
				app := conga.New(cli).Args([]string{})

				assertDuplicateKeyError(t, app, "cpu", "CPU", `config key "limits" set by profile`)
				assert.Zero(t, cli.Limits.Get())
			})
		}
	})

	t.Run("key types", func(t *testing.T) {
		t.Parallel()

		t.Run("network.HTTPMethod", func(t *testing.T) {
			t.Parallel()

			type methodCLI struct {
				noopRunner

				Config conga.ConfigFile                               `multi:"true"  name:"config-file"`
				Limits conga.OptionalFlag[map[network.HTTPMethod]int] `name:"limits"`
			}

			for _, order := range []struct{ name, far, near string }{
				{"near sorts first", "get", "GET"},
				{"near sorts last", "GET", "get"},
			} {
				t.Run("near over far/"+order.name, func(t *testing.T) {
					t.Parallel()

					farPath := writeConfigFixture(t, "far.json", []byte(fmt.Sprintf(`{"limits": {%q: 2}}`, order.far)))
					nearPath := writeConfigFixture(t, "near.json", []byte(fmt.Sprintf(`{"limits": {%q: 1}}`, order.near)))

					cli := new(methodCLI)
					app := conga.New(cli).
						Name("app").
						RegisterDecoder(".json", json.Decode).
						ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
						Args([]string{})

					assert.NoError(t, app.RunContext(t.Context()))
					assert.Equal(t, map[network.HTTPMethod]int{network.HTTPMethod("GET"): 1}, cli.Limits.Get())
					assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
					assert.Equal(t, nearPath, cli.Limits.SourceDetail())
				})

				t.Run("one file/"+order.name, func(t *testing.T) {
					t.Parallel()

					body := fmt.Sprintf(`{"limits": {%q: 2, %q: 1}}`, order.far, order.near)
					path := writeConfigFixture(t, "both.json", []byte(body))
					col := strings.Index(body, `"get":`) + len(`"get": `) + 1
					app := conga.New[methodCLI]().
						RegisterDecoder(".json", json.Decode).
						ConfigOptions(conga.ConfigExplicit(path)).
						Args([]string{})

					assertDuplicateKeyError(t, app, "get", "GET", fmt.Sprintf(`config key "limits" in config file %s, line 1, column %d`, `"`+path+`"`, col))
				})
			}
		})

		t.Run("registered parser", func(t *testing.T) {
			t.Parallel()

			type regCLI struct {
				noopRunner

				Config conga.ConfigFile                               `multi:"true"  name:"config-file"`
				Limits conga.OptionalFlag[map[registeredLowerKey]int] `name:"limits"`
			}

			for _, order := range spellingOrders {
				t.Run("near over far/"+order.name, func(t *testing.T) {
					t.Parallel()

					farPath := writeConfigFixture(t, "far.json", []byte(fmt.Sprintf(`{"limits": {%q: 2}}`, order.far)))
					nearPath := writeConfigFixture(t, "near.json", []byte(fmt.Sprintf(`{"limits": {%q: 1}}`, order.near)))

					cli := new(regCLI)
					app := conga.New(cli).
						Name("app").
						RegisterType(parseRegisteredLowerKey).
						RegisterDecoder(".json", json.Decode).
						ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
						Args([]string{})

					assert.NoError(t, app.RunContext(t.Context()))
					assert.Equal(t, map[registeredLowerKey]int{"cpu": 1}, cli.Limits.Get())
					assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
					assert.Equal(t, nearPath, cli.Limits.SourceDetail())
				})

				t.Run("one file/"+order.name, func(t *testing.T) {
					t.Parallel()

					body := fmt.Sprintf(`{"limits": {%q: 2, %q: 1}}`, order.far, order.near)
					path := writeConfigFixture(t, "both.json", []byte(body))
					col := strings.Index(body, `"cpu":`) + len(`"cpu": `) + 1
					app := conga.New[regCLI]().
						RegisterType(parseRegisteredLowerKey).
						RegisterDecoder(".json", json.Decode).
						ConfigOptions(conga.ConfigExplicit(path)).
						Args([]string{})

					assertDuplicateKeyError(t, app, "cpu", "CPU", fmt.Sprintf(`config key "limits" in config file %s, line 1, column %d`, `"`+path+`"`, col))
				})
			}
		})

		t.Run("plain string trimming", func(t *testing.T) {
			t.Parallel()

			type stringKeyCLI struct {
				noopRunner

				Config conga.ConfigFile                   `multi:"true"  name:"config-file"`
				Limits conga.OptionalFlag[map[string]int] `name:"limits"`
			}

			for _, order := range []struct{ name, far, near string }{
				{"near sorts first", "a", " a"},
				{"near sorts last", " a", "a"},
				{"trailing near sorts last", "a", "a "},
				{"trailing near sorts first", "a ", "a"},
			} {
				t.Run("near over far/"+order.name, func(t *testing.T) {
					t.Parallel()

					farPath := writeConfigFixture(t, "far.json", []byte(fmt.Sprintf(`{"limits": {%q: 2}}`, order.far)))
					nearPath := writeConfigFixture(t, "near.json", []byte(fmt.Sprintf(`{"limits": {%q: 1}}`, order.near)))

					cli := new(stringKeyCLI)
					app := conga.New(cli).
						Name("app").
						RegisterDecoder(".json", json.Decode).
						ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
						Args([]string{})

					assert.NoError(t, app.RunContext(t.Context()))
					assert.Equal(t, map[string]int{"a": 1}, cli.Limits.Get())
					assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
					assert.Equal(t, nearPath, cli.Limits.SourceDetail())
				})
			}

			for _, pair := range []struct {
				name, body, wantKey, wantFirst string
			}{
				{name: "leading space", body: `{"limits": {" a": 1, "a": 2}}`, wantKey: "a", wantFirst: " a"},
				{name: "trailing space", body: `{"limits": {"a": 1, "a ": 2}}`, wantKey: "a ", wantFirst: "a"},
			} {
				t.Run("one file/"+pair.name, func(t *testing.T) {
					t.Parallel()

					path := writeConfigFixture(t, "both.json", []byte(pair.body))
					needle := fmt.Sprintf(`%q: 2`, pair.wantKey)
					col := strings.Index(pair.body, needle) + len(fmt.Sprintf(`%q: `, pair.wantKey)) + 1
					app := conga.New[stringKeyCLI]().
						RegisterDecoder(".json", json.Decode).
						ConfigOptions(conga.ConfigExplicit(path)).
						Args([]string{})

					assertDuplicateKeyError(t, app, pair.wantKey, pair.wantFirst, fmt.Sprintf(`config key "limits" in config file %s, line 1, column %d`, `"`+path+`"`, col))
				})
			}
		})
	})

	t.Run("value types", func(t *testing.T) {
		t.Parallel()

		runValueType := func(t *testing.T, name string, goodNear, goodFar, badFar string, run func(t *testing.T, farPath, nearPath string) (string, error)) {
			t.Helper()

			for _, order := range spellingOrders {
				t.Run(name+"/good/"+order.name, func(t *testing.T) {
					t.Parallel()

					farPath := writeConfigFixture(t, "far.json", []byte(fmt.Sprintf(`{"limits": {%q: %s}}`, order.far, goodFar)))
					nearPath := writeConfigFixture(t, "near.json", []byte(fmt.Sprintf(`{"limits": {%q: %s}}`, order.near, goodNear)))

					detail, err := run(t, farPath, nearPath)
					assert.NoError(t, err)
					assert.Equal(t, nearPath, detail)
				})

				if badFar != "" {
					t.Run(name+"/bad far/"+order.name, func(t *testing.T) {
						t.Parallel()

						farPath := writeConfigFixture(t, "far.json", []byte(fmt.Sprintf(`{"limits": {%q: %s}}`, order.far, badFar)))
						nearPath := writeConfigFixture(t, "near.json", []byte(fmt.Sprintf(`{"limits": {%q: %s}}`, order.near, goodNear)))

						detail, err := run(t, farPath, nearPath)
						assert.NoError(t, err)
						assert.Equal(t, nearPath, detail)
					})
				}
			}
		}

		runValueType(t, "int", "1", "2", `"x"`, func(t *testing.T, farPath, nearPath string) (string, error) {
			t.Helper()

			cli := new(cascadingKeySpellingCLI)
			app := conga.New(cli).Name("app").RegisterDecoder(".json", json.Decode).
				ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
				Args([]string{})

			err := app.RunContext(t.Context())
			if err == nil {
				assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
				assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
			}

			return cli.Limits.SourceDetail(), err
		})

		runValueType(t, "string", `"one"`, `"two"`, "", func(t *testing.T, farPath, nearPath string) (string, error) {
			t.Helper()

			type stringValCLI struct {
				noopRunner

				Config conga.ConfigFile                           `multi:"true"  name:"config-file"`
				Limits conga.OptionalFlag[map[lowerMapKey]string] `name:"limits"`
			}

			cli := new(stringValCLI)
			app := conga.New(cli).Name("app").RegisterDecoder(".json", json.Decode).
				ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
				Args([]string{})

			err := app.RunContext(t.Context())
			if err == nil {
				assert.Equal(t, map[lowerMapKey]string{"cpu": "one"}, cli.Limits.Get())
				assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
			}

			return cli.Limits.SourceDetail(), err
		})

		runValueType(t, "bool", "true", "false", `"nope"`, func(t *testing.T, farPath, nearPath string) (string, error) {
			t.Helper()

			type boolValCLI struct {
				noopRunner

				Config conga.ConfigFile                         `multi:"true"  name:"config-file"`
				Limits conga.OptionalFlag[map[lowerMapKey]bool] `name:"limits"`
			}

			cli := new(boolValCLI)
			app := conga.New(cli).Name("app").RegisterDecoder(".json", json.Decode).
				ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
				Args([]string{})

			err := app.RunContext(t.Context())
			if err == nil {
				assert.Equal(t, map[lowerMapKey]bool{"cpu": true}, cli.Limits.Get())
				assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
			}

			return cli.Limits.SourceDetail(), err
		})

		runValueType(t, "time.Duration", `"5s"`, `"10s"`, `"soon"`, func(t *testing.T, farPath, nearPath string) (string, error) {
			t.Helper()

			type durationValCLI struct {
				noopRunner

				Config conga.ConfigFile                                  `multi:"true"  name:"config-file"`
				Limits conga.OptionalFlag[map[lowerMapKey]time.Duration] `name:"limits"`
			}

			cli := new(durationValCLI)
			app := conga.New(cli).Name("app").RegisterDecoder(".json", json.Decode).
				ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
				Args([]string{})

			err := app.RunContext(t.Context())
			if err == nil {
				assert.Equal(t, map[lowerMapKey]time.Duration{"cpu": 5 * time.Second}, cli.Limits.Get())
				assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
			}

			return cli.Limits.SourceDetail(), err
		})

		runValueType(t, "conga.ByteSize", `"2KiB"`, `"4KiB"`, `"huge"`, func(t *testing.T, farPath, nearPath string) (string, error) {
			t.Helper()

			type byteSizeValCLI struct {
				noopRunner

				Config conga.ConfigFile                                   `multi:"true"  name:"config-file"`
				Limits conga.OptionalFlag[map[lowerMapKey]conga.ByteSize] `name:"limits"`
			}

			cli := new(byteSizeValCLI)
			app := conga.New(cli).Name("app").RegisterDecoder(".json", json.Decode).
				ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
				Args([]string{})

			err := app.RunContext(t.Context())
			if err == nil {
				got := cli.Limits.Get()
				assertx.Len(t, got, 1)
				assert.Equal(t, int64(2048), got["cpu"].Bytes())
				assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
			}

			return cli.Limits.SourceDetail(), err
		})

		runValueType(t, "SelfValidator", `"42"`, `"99"`, `"999"`, func(t *testing.T, farPath, nearPath string) (string, error) {
			t.Helper()

			type selfValCLI struct {
				noopRunner

				Config conga.ConfigFile                                  `multi:"true"  name:"config-file"`
				Limits conga.OptionalFlag[map[lowerMapKey]mapLimitScore] `name:"limits"`
			}

			cli := new(selfValCLI)
			app := conga.New(cli).Name("app").RegisterDecoder(".json", json.Decode).
				ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
				Args([]string{})

			err := app.RunContext(t.Context())
			if err == nil {
				assert.Equal(t, map[lowerMapKey]mapLimitScore{"cpu": 42}, cli.Limits.Get())
				assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
			}

			return cli.Limits.SourceDetail(), err
		})

		t.Run("SelfValidator/failing near names near file", func(t *testing.T) {
			t.Parallel()

			type selfValCLI struct {
				noopRunner

				Config conga.ConfigFile                                  `multi:"true"  name:"config-file"`
				Limits conga.OptionalFlag[map[lowerMapKey]mapLimitScore] `name:"limits"`
			}

			farPath := writeConfigFixture(t, "far.json", []byte(`{"limits": {"cpu": "10"}}`))
			nearPath := writeConfigFixture(t, "near.json", []byte(`{"limits": {"CPU": "999"}}`))

			app := conga.New[selfValCLI]().
				RegisterDecoder(".json", json.Decode).
				ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
				Args([]string{})

			result := runClassification(t, app)
			assert.Error(t, result.err)
			assertx.NotErrorAs[*conga.UsageError](t, result.err)
			assert.Equal(t, `score 999 must be between 0 and 100 for flag --limits entry "cpu"`, result.err.Error())
			assert.Equal(t, []string{`config key "limits" in config file "` + nearPath + `", line 1, column 20`}, errlines.Origins(result.err))
			assert.Equal(t, 1, result.exitCode)
		})
	})

	t.Run("formats", func(t *testing.T) {
		t.Parallel()

		formats := []struct {
			name        string
			extension   string
			decode      conga.ConfigDecoder
			single      func(key string, value int) string
			both        func(a, b string) string
			wantOrigins func(orderName string) string
		}{
			{
				name:      "JSON",
				extension: ".json",
				decode:    json.Decode,
				single:    func(key string, value int) string { return fmt.Sprintf(`{"limits": {%q: %d}}`, key, value) },
				both:      func(a, b string) string { return fmt.Sprintf(`{"limits": {%q: 2, %q: 1}}`, a, b) },
				wantOrigins: func(orderName string) string {
					if orderName == "near sorts first" {
						return ", line 1, column 30"
					}

					return ", line 1, column 20"
				},
			},
			{
				name:      "YAML",
				extension: ".yaml",
				decode:    yaml.Decode,
				single:    func(key string, value int) string { return fmt.Sprintf("limits:\n  %s: %d\n", key, value) },
				both:      func(a, b string) string { return fmt.Sprintf("limits:\n  %s: 2\n  %s: 1\n", a, b) },
				wantOrigins: func(orderName string) string {
					if orderName == "near sorts first" {
						return ", line 3, column 8"
					}

					return ", line 2, column 8"
				},
			},
			{
				name:        "TOML",
				extension:   ".toml",
				decode:      toml.Decode,
				single:      func(key string, value int) string { return fmt.Sprintf("[limits]\n%s = %d\n", key, value) },
				both:        func(a, b string) string { return fmt.Sprintf("[limits]\n%s = 2\n%s = 1\n", a, b) },
				wantOrigins: func(_ string) string { return "" },
			},
			{
				name:      "HCL",
				extension: ".hcl",
				decode:    hcl.Decode,
				single:    func(key string, value int) string { return fmt.Sprintf("limits {\n  %s = %d\n}\n", key, value) },
				both:      func(a, b string) string { return fmt.Sprintf("limits {\n  %s = 2\n  %s = 1\n}\n", a, b) },
				wantOrigins: func(orderName string) string {
					if orderName == "near sorts first" {
						return ", line 3, column 9"
					}

					return ", line 2, column 9"
				},
			},
		}

		for _, format := range formats {
			for _, order := range spellingOrders {
				t.Run(format.name+"/near over far/"+order.name, func(t *testing.T) {
					t.Parallel()

					farPath := writeConfigFixture(t, "far"+format.extension, []byte(format.single(order.far, 2)))
					nearPath := writeConfigFixture(t, "near"+format.extension, []byte(format.single(order.near, 1)))

					cli := new(cascadingKeySpellingCLI)
					app := conga.New(cli).
						Name("app").
						RegisterDecoder(format.extension, format.decode).
						ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
						Args([]string{})

					assert.NoError(t, app.RunContext(t.Context()))
					assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
					assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
					assert.Equal(t, nearPath, cli.Limits.SourceDetail())
				})

				t.Run(format.name+"/one file/"+order.name, func(t *testing.T) {
					t.Parallel()

					path := writeConfigFixture(t, "both"+format.extension, []byte(format.both(order.far, order.near)))
					app := conga.New[cascadingKeySpellingCLI]().
						RegisterDecoder(format.extension, format.decode).
						ConfigOptions(conga.ConfigExplicit(path)).
						Args([]string{})

					wantOrigin := `config key "limits" in config file "` + path + `"` + format.wantOrigins(order.name)
					assertDuplicateKeyError(t, app, "cpu", "CPU", wantOrigin)
				})
			}
		}
	})

	t.Run("forms", func(t *testing.T) {
		t.Parallel()

		forms := []struct {
			name        string
			single      func(key string, value int) string
			both        func(a, b string) string
			wantOrigins func(orderName string) string
		}{
			{
				name:   "object",
				single: func(key string, value int) string { return fmt.Sprintf(`{"limits": {%q: %d}}`, key, value) },
				both:   func(a, b string) string { return fmt.Sprintf(`{"limits": {%q: 2, %q: 1}}`, a, b) },
				wantOrigins: func(orderName string) string {
					if orderName == "near sorts first" {
						return ", line 1, column 30"
					}

					return ", line 1, column 20"
				},
			},
			{
				name:   "list",
				single: func(key string, value int) string { return fmt.Sprintf(`{"limits": ["%s=%d"]}`, key, value) },
				both:   func(key1, key2 string) string { return fmt.Sprintf(`{"limits": ["%s=2", "%s=1"]}`, key1, key2) },
				wantOrigins: func(orderName string) string {
					if orderName == "near sorts first" {
						return ", line 1, column 22"
					}

					return ", line 1, column 13"
				},
			},
			{
				name:        "string",
				single:      func(key string, value int) string { return fmt.Sprintf(`{"limits": "%s=%d"}`, key, value) },
				both:        func(key1, key2 string) string { return fmt.Sprintf(`{"limits": "%s=2,%s=1"}`, key1, key2) },
				wantOrigins: func(_ string) string { return ", line 1, column 12" },
			},
		}

		for _, form := range forms {
			for _, order := range spellingOrders {
				t.Run("one file/"+form.name+"/"+order.name, func(t *testing.T) {
					t.Parallel()

					path := writeConfigFixture(t, "both.json", []byte(form.both(order.far, order.near)))
					app := conga.New[cascadingKeySpellingCLI]().
						RegisterDecoder(".json", json.Decode).
						ConfigOptions(conga.ConfigExplicit(path)).
						Args([]string{})

					wantOrigin := `config key "limits" in config file "` + path + `"` + form.wantOrigins(order.name)
					assertDuplicateKeyError(t, app, "cpu", "CPU", wantOrigin)
				})
			}
		}

		for _, farForm := range forms {
			for _, nearForm := range forms {
				if farForm.name == nearForm.name {
					continue
				}

				for _, order := range spellingOrders {
					t.Run("near "+nearForm.name+" over far "+farForm.name+"/"+order.name, func(t *testing.T) {
						t.Parallel()

						farPath := writeConfigFixture(t, "far.json", []byte(farForm.single(order.far, 2)))
						nearPath := writeConfigFixture(t, "near.json", []byte(nearForm.single(order.near, 1)))

						cli := new(cascadingKeySpellingCLI)
						app := conga.New(cli).
							Name("app").
							RegisterDecoder(".json", json.Decode).
							ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
							Args([]string{})

						assert.NoError(t, app.RunContext(t.Context()))
						assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
						assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
						assert.Equal(t, nearPath, cli.Limits.SourceDetail())
					})
				}
			}
		}
	})
}

func TestBinder_ConfigMapKeySpellings_Scenarios(t *testing.T) {
	t.Parallel()

	t.Run("three files with three spellings", func(t *testing.T) {
		t.Parallel()

		farPath := writeConfigFixture(t, "far.json", []byte(`{"limits": {"CPU": 3}}`))
		midPath := writeConfigFixture(t, "mid.json", []byte(`{"limits": {"Cpu": "x"}}`))
		nearPath := writeConfigFixture(t, "near.json", []byte(`{"limits": {"cpu": 1}}`))

		cli := new(cascadingKeySpellingCLI)
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearPath, midPath, farPath), conga.ConfigCascading()).
			Args([]string{})

		assert.NoError(t, app.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
		assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
		assert.Equal(t, nearPath, cli.Limits.SourceDetail())

		midGoodPath := writeConfigFixture(t, "mid-good.json", []byte(`{"limits": {"Cpu": 2}}`))
		nearOtherPath := writeConfigFixture(t, "near-other.json", []byte(`{"limits": {"mem": 9}}`))

		cli2 := new(cascadingKeySpellingCLI)
		app2 := conga.New(cli2).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearOtherPath, midGoodPath, farPath), conga.ConfigCascading()).
			Args([]string{})

		assert.NoError(t, app2.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 2, "mem": 9}, cli2.Limits.Get())
		assert.Equal(t, conga.SourceConfig, cli2.Limits.Source())
		assert.Equal(t, midGoodPath+", "+nearOtherPath, cli2.Limits.SourceDetail())
	})

	t.Run("document over two files", func(t *testing.T) {
		t.Parallel()

		farPath := writeConfigFixture(t, "far.json", []byte(`{"limits": {"CPU": 3}}`))
		nearPath := writeConfigFixture(t, "near.json", []byte(`{"limits": {"Cpu": 2}}`))

		var doc conga.ConfigDocument
		doc.From("profile").Map("limits", map[string]string{"cpu": "1"})

		cli := &docKeySpellingCLI{document: &doc}
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
			Args([]string{})

		assert.NoError(t, app.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
		assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
		assert.Equal(t, "profile", cli.Limits.SourceDetail())
	})

	t.Run("default under two files keeps other key", func(t *testing.T) {
		t.Parallel()

		type defaultKeySpellingCLI struct {
			noopRunner

			Config conga.ConfigFile                        `multi:"true"           name:"config-file"`
			Limits conga.OptionalFlag[map[lowerMapKey]int] `default:"Cpu=7,disk=8" name:"limits"`
		}

		farPath := writeConfigFixture(t, "far.json", []byte(`{"limits": {"cpu": 2}}`))
		nearPath := writeConfigFixture(t, "near.json", []byte(`{"limits": {"CPU": 1}}`))

		cli := new(defaultKeySpellingCLI)
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
			Args([]string{})

		assert.NoError(t, app.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 1, "disk": 8}, cli.Limits.Get())
		assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
		assert.Equal(t, nearPath, cli.Limits.SourceDetail())
	})

	t.Run("repeated --config-file flags", func(t *testing.T) {
		t.Parallel()

		firstPath := writeConfigFixture(t, "first.json", []byte(`{"limits": {"cpu": 2}}`))
		secondPath := writeConfigFixture(t, "second.json", []byte(`{"limits": {"CPU": 1}}`))

		cli := new(cascadingKeySpellingCLI)
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigCascading()).
			Args([]string{"--config-file", firstPath, "--config-file", secondPath})

		assert.NoError(t, app.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
		assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
		assert.Equal(t, secondPath, cli.Limits.SourceDetail())

		cliSame := new(cascadingKeySpellingCLI)
		appSame := conga.New(cliSame).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigCascading()).
			Args([]string{"--config-file", firstPath, "--config-file", firstPath})

		assert.NoError(t, appSame.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 2}, cliSame.Limits.Get())
		assert.Equal(t, conga.SourceConfig, cliSame.Limits.Source())
		assert.Equal(t, firstPath, cliSame.Limits.SourceDetail())
	})

	t.Run("subcommand with dotted config tag", func(t *testing.T) {
		t.Parallel()

		type subCmd struct {
			noopRunner

			Limits conga.OptionalFlag[map[lowerMapKey]int] `config:"res.limits" name:"limits"`
		}

		type rootCLI struct {
			Config conga.ConfigFile      `multi:"true" name:"config-file"`
			Sub    conga.Command[subCmd] `name:"sub"`
		}

		farPath := writeConfigFixture(t, "far.json", []byte(`{"sub": {"res": {"limits": {"cpu": 2}}}}`))
		nearPath := writeConfigFixture(t, "near.json", []byte(`{"sub": {"res": {"limits": {"CPU": 1}}}}`))

		cli := new(rootCLI)
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
			Args([]string{"sub"})

		assert.NoError(t, app.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Sub.Get().Limits.Get())
		assert.Equal(t, conga.SourceConfig, cli.Sub.Get().Limits.Source())
		assert.Equal(t, nearPath, cli.Sub.Get().Limits.SourceDetail())

		bothPath := writeConfigFixture(t, "both.json", []byte(`{"sub": {"res": {"limits": {"cpu": 2, "CPU": 1}}}}`))
		appBoth := conga.New[rootCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(bothPath)).
			Args([]string{"sub"})

		assertDuplicateKeyError(t, appBoth, "cpu", "CPU", `config key "sub.res.limits" in config file "`+bothPath+`", line 1, column 36`)
	})

	t.Run("items constraint counts one key across spellings", func(t *testing.T) {
		t.Parallel()

		type itemsCLI struct {
			noopRunner

			Config conga.ConfigFile                        `multi:"true" name:"config-file"`
			Limits conga.OptionalFlag[map[lowerMapKey]int] `items:"1"    name:"limits"`
		}

		farPath := writeConfigFixture(t, "far.json", []byte(`{"limits": {"cpu": 2}}`))
		nearPath := writeConfigFixture(t, "near.json", []byte(`{"limits": {"CPU": 1}}`))

		cli := new(itemsCLI)
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
			Args([]string{})

		assert.NoError(t, app.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
		assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
		assert.Equal(t, nearPath, cli.Limits.SourceDetail())
	})

	t.Run("merged far and near keys credited per file in why", func(t *testing.T) {
		t.Parallel()

		farPath := writeConfigFixture(t, "far.json", []byte(`{"limits": {"cpu": 2, "mem": 4}}`))
		nearPath := writeConfigFixture(t, "near.json", []byte(`{"limits": {"CPU": 1}}`))

		var whyBuffer bytes.Buffer

		app := conga.New[cascadingKeySpellingCLI]().
			Name("app").
			EnableWhy(conga.WhyOptionJSON()).
			Stdout(&whyBuffer).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
			Args([]string{"--why"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		replacer := strings.NewReplacer(farPath, "<FAR>", nearPath, "<NEAR>")
		assert.Equal(t, goldenWhyMapMergedFilesText, replacer.Replace(whyBuffer.String()))
	})

	t.Run("merged far and near keys credited per file in why=json", func(t *testing.T) {
		t.Parallel()

		farPath := writeConfigFixture(t, "far.json", []byte(`{"limits": {"cpu": 2, "mem": 4}}`))
		nearPath := writeConfigFixture(t, "near.json", []byte(`{"limits": {"CPU": 1}}`))

		var jsonBuffer bytes.Buffer

		app := conga.New[cascadingKeySpellingCLI]().
			Name("app").
			EnableWhy(conga.WhyOptionJSON()).
			Stdout(&jsonBuffer).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
			Args([]string{"--why=json"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		checks := map[string]func(string) error{
			"<FAR>": func(value string) error {
				if value == farPath {
					return nil
				}

				return fmt.Errorf("path %q is not %q", value, farPath)
			},
			"<NEAR>": func(value string) error {
				if value == nearPath {
					return nil
				}

				return fmt.Errorf("path %q is not %q", value, nearPath)
			},
			"<TIMESTAMP>": func(value string) error {
				_, err := time.Parse(time.RFC3339, value)

				return err
			},
			"<WORKDIR>": func(value string) error {
				if filepath.IsAbs(value) {
					return nil
				}

				return fmt.Errorf("expected absolute working directory, got %q", value)
			},
		}
		assertx.EqualJSON(t, goldenWhyMapMergedFilesJSON, jsonBuffer.String(), checks)
	})

	t.Run("bad values in both files report near file first", func(t *testing.T) {
		t.Parallel()

		farPath := writeConfigFixture(t, "far.json", []byte(`{"limits": {"a": "bad-far"}}`))
		nearPath := writeConfigFixture(t, "near.json", []byte(`{"limits": {"z": "bad-near"}}`))

		app := conga.New[cascadingKeySpellingCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
			Args([]string{})

		result := runClassification(t, app)
		assert.Error(t, result.err)
		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, `value for key "z": invalid integer value "bad-near" for flag --limits`, result.err.Error())
		assert.Equal(t, []string{`config key "limits" in config file "` + nearPath + `", line 1, column 18`}, errlines.Origins(result.err))
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("invalid key in far file still fails under valid near file", func(t *testing.T) {
		t.Parallel()

		type methodCLI struct {
			noopRunner

			Config conga.ConfigFile                               `multi:"true"  name:"config-file"`
			Limits conga.OptionalFlag[map[network.HTTPMethod]int] `name:"limits"`
		}

		farPath := writeConfigFixture(t, "far.json", []byte(`{"limits": {"BOGUS": 2}}`))
		nearPath := writeConfigFixture(t, "near.json", []byte(`{"limits": {"GET": 1}}`))

		app := conga.New[methodCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
			Args([]string{})

		result := runClassification(t, app)
		assert.Error(t, result.err)
		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, `key "BOGUS": unrecognized HTTP method "BOGUS" for flag --limits`, result.err.Error())
		assert.Equal(t, []string{`config key "limits" in config file "` + farPath + `", line 1, column 22`}, errlines.Origins(result.err))
		assert.Equal(t, 1, result.exitCode)
	})
}

func TestBinder_ConfigMapKeySpellings_EnvAndCLI(t *testing.T) {
	type envCLI struct {
		noopRunner

		Config conga.ConfigFile                        `multi:"true"            name:"config-file"`
		Limits conga.OptionalFlag[map[lowerMapKey]int] `env:"CONGA_TEST_SPELLS" name:"limits"`
	}

	t.Run("environment over two files", func(t *testing.T) {
		t.Setenv("CONGA_TEST_SPELLS", "cPu=5")

		farPath := writeConfigFixture(t, "far.json", []byte(`{"limits": {"cpu": 2}}`))
		nearPath := writeConfigFixture(t, "near.json", []byte(`{"limits": {"CPU": 1}}`))

		cli := new(envCLI)
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
			Args([]string{})

		assert.NoError(t, app.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 5}, cli.Limits.Get())
		assert.Equal(t, conga.SourceEnv, cli.Limits.Source())
		assert.Equal(t, "CONGA_TEST_SPELLS", cli.Limits.SourceDetail())
	})

	t.Run("command line over bad environment over bad file", func(t *testing.T) {
		t.Setenv("CONGA_TEST_SPELLS", "Cpu=bad-env")

		farPath := writeConfigFixture(t, "far.json", []byte(`{"limits": {"CPU": "bad-file"}}`))

		cli := new(envCLI)
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(farPath), conga.ConfigCascading()).
			Args([]string{"--limits", "cpu=9"})

		assert.NoError(t, app.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 9}, cli.Limits.Get())
		assert.Equal(t, conga.SourceCLI, cli.Limits.Source())
	})

	t.Run("environment and command line keep last spelling", func(t *testing.T) {
		t.Setenv("CONGA_TEST_SPELLS", "cpu=2,CPU=1")

		cliEnv := new(envCLI)
		appEnv := conga.New(cliEnv).Name("app").Args([]string{})
		assert.NoError(t, appEnv.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cliEnv.Limits.Get())

		cliArg := new(envCLI)
		appArg := conga.New(cliArg).Name("app").Args([]string{"--limits", "cpu=2,CPU=1"})
		assert.NoError(t, appArg.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cliArg.Limits.Get())
	})
}

func TestBinder_ConfigMapKeySpellings_DuplicatesAndCalls(t *testing.T) {
	t.Parallel()

	t.Run("three spellings name second in sort order and first in note", func(t *testing.T) {
		t.Parallel()

		body := `{"limits": {"cpu": 3, "CPU": 1, "Cpu": 2}}`
		path := writeConfigFixture(t, "three.json", []byte(body))
		col := strings.Index(body, `"Cpu": 2`) + len(`"Cpu": `) + 1
		app := conga.New[cascadingKeySpellingCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{})

		assertDuplicateKeyError(t, app, "Cpu", "CPU", fmt.Sprintf(`config key "limits" in config file %s, line 1, column %d`, `"`+path+`"`, col))
	})

	t.Run("two spellings with same value still fail", func(t *testing.T) {
		t.Parallel()

		body := `{"limits": {"CPU": 1, "cpu": 1}}`
		path := writeConfigFixture(t, "same.json", []byte(body))
		col := strings.Index(body, `"cpu": 1`) + len(`"cpu": `) + 1
		app := conga.New[cascadingKeySpellingCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{})

		assertDuplicateKeyError(t, app, "cpu", "CPU", fmt.Sprintf(`config key "limits" in config file %s, line 1, column %d`, `"`+path+`"`, col))
	})

	t.Run("plain string map quotes both keys untrimmed", func(t *testing.T) {
		t.Parallel()

		type stringKeyCLI struct {
			noopRunner

			Limits conga.OptionalFlag[map[string]int] `name:"limits"`
		}

		body := `{"limits": {"a": 1, "a ": 2}}`
		path := writeConfigFixture(t, "trim.json", []byte(body))
		col := strings.Index(body, `"a ": 2`) + len(`"a ": `) + 1
		app := conga.New[stringKeyCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{})

		assertDuplicateKeyError(t, app, "a ", "a", fmt.Sprintf(`config key "limits" in config file %s, line 1, column %d`, `"`+path+`"`, col))
	})

	t.Run("duplicate in far file waived by nearer file", func(t *testing.T) {
		t.Parallel()

		bothPath := writeConfigFixture(t, "both.json", []byte(`{"limits": {"CPU": 2, "cpu": 3}}`))
		nearPath := writeConfigFixture(t, "near.json", []byte(`{"limits": {"Cpu": 1}}`))

		cli := new(cascadingKeySpellingCLI)
		app := conga.New(cli).Name("app").RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearPath, bothPath), conga.ConfigCascading()).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
		assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
		assert.Equal(t, nearPath, cli.Limits.SourceDetail())
	})

	t.Run("duplicate in far file waived by later document call", func(t *testing.T) {
		t.Parallel()

		bothPath := writeConfigFixture(t, "both.json", []byte(`{"limits": {"CPU": 2, "cpu": 3}}`))

		var doc conga.ConfigDocument
		doc.From("profile").Section("limits").String("Cpu", "4")
		cli := &docKeySpellingCLI{document: &doc}
		app := conga.New(cli).Name("app").RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(bothPath), conga.ConfigCascading()).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[lowerMapKey]int{"cpu": 4}, cli.Limits.Get())
		assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
		assert.Equal(t, "profile", cli.Limits.SourceDetail())
	})

	t.Run("duplicate in far file waived by CLI", func(t *testing.T) {
		t.Parallel()

		bothPath := writeConfigFixture(t, "both.json", []byte(`{"limits": {"CPU": 2, "cpu": 3}}`))

		cli := new(cascadingKeySpellingCLI)
		app := conga.New(cli).Name("app").RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(bothPath), conga.ConfigCascading()).
			Args([]string{"--limits", "Cpu=5"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[lowerMapKey]int{"cpu": 5}, cli.Limits.Get())
		assert.Equal(t, conga.SourceCLI, cli.Limits.Source())
		assert.Equal(t, "--limits", cli.Limits.SourceDetail())
	})

	t.Run("duplicate in far file fails if unreplaced", func(t *testing.T) {
		t.Parallel()

		bothPath := writeConfigFixture(t, "both.json", []byte(`{"limits": {"CPU": 2, "cpu": 3}}`))
		nearOtherPath := writeConfigFixture(t, "near-other.json", []byte(`{"limits": {"mem": 9}}`))
		app := conga.New[cascadingKeySpellingCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearOtherPath, bothPath), conga.ConfigCascading()).
			Args([]string{})

		assertDuplicateKeyError(t, app, "cpu", "CPU", `config key "limits" in config file "`+bothPath+`", line 1, column 30`)
	})

	t.Run("same spelling twice in list binds last", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFixture(t, "repeat.json", []byte(`{"limits": ["cpu=x", "cpu=1"]}`))
		cli := new(cascadingKeySpellingCLI)
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{})

		assert.NoError(t, app.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
		assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
		assert.Equal(t, path, cli.Limits.SourceDetail())
	})

	t.Run("bad value reported before duplicate key", func(t *testing.T) {
		t.Parallel()

		for _, testCase := range []struct {
			name, body, wantKey, wantVal string
			wantCol                      int
		}{
			{"second bad", `{"limits": {"CPU": 1, "cpu": "x"}}`, "cpu", "x", 30},
			{"first bad", `{"limits": {"CPU": "x", "cpu": 1}}`, "CPU", "x", 20},
		} {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				path := writeConfigFixture(t, "bad.json", []byte(testCase.body))
				app := conga.New[cascadingKeySpellingCLI]().
					RegisterDecoder(".json", json.Decode).
					ConfigOptions(conga.ConfigExplicit(path)).
					Args([]string{})

				result := runClassification(t, app)
				assert.Error(t, result.err)
				assertx.NotErrorAs[*conga.UsageError](t, result.err)
				assert.Equal(t, fmt.Sprintf(`value for key %q: invalid integer value %q for flag --limits`, testCase.wantKey, testCase.wantVal), result.err.Error())
				assert.Equal(t, []string{fmt.Sprintf(`config key "limits" in config file %s, line 1, column %d`, `"`+path+`"`, testCase.wantCol)}, errlines.Origins(result.err))
				assert.Equal(t, 1, result.exitCode)
			})
		}
	})

	t.Run("stdin under two spellings in one file reports stdin read twice", func(t *testing.T) {
		t.Parallel()

		type stdinMapCLI struct {
			noopRunner

			Config conga.ConfigFile                                      `multi:"true" name:"config-file"`
			Files  conga.OptionalFlag[map[lowerMapKey]conga.FileContent] `name:"files" stdin:"true"`
		}

		onePath := writeConfigFixture(t, "one.json", []byte(`{"files": {"A": "-", "a": "-"}}`))
		app := conga.New[stdinMapCLI]().
			Stdin(strings.NewReader("payload")).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(onePath)).
			Args([]string{})

		result := runClassification(t, app)
		assert.Error(t, result.err)
		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, "stdin can only be read once", result.err.Error())
		assert.Equal(t, `--files uses "-" twice`, errlines.Note(result.err))
		assert.Zero(t, errlines.Origins(result.err))
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("stdin under two spellings across files succeeds", func(t *testing.T) {
		t.Parallel()

		type stdinMapCLI struct {
			noopRunner

			Config conga.ConfigFile                                      `multi:"true" name:"config-file"`
			Files  conga.OptionalFlag[map[lowerMapKey]conga.FileContent] `name:"files" stdin:"true"`
		}

		for _, order := range []struct{ name, far, near string }{
			{"near lowercase", "A", "a"},
			{"near uppercase", "a", "A"},
		} {
			t.Run(order.name, func(t *testing.T) {
				t.Parallel()

				farPath := writeConfigFixture(t, "far.json", []byte(fmt.Sprintf(`{"files": {%q: "-"}}`, order.far)))
				nearPath := writeConfigFixture(t, "near.json", []byte(fmt.Sprintf(`{"files": {%q: "-"}}`, order.near)))

				cli := new(stdinMapCLI)
				app := conga.New(cli).
					Name("app").
					Stdin(strings.NewReader("payload")).
					RegisterDecoder(".json", json.Decode).
					ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
					Args([]string{})

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, "payload", string(cli.Files.Get()["a"]))
				assert.Equal(t, conga.SourceConfig, cli.Files.Source())
				assert.Equal(t, nearPath, cli.Files.SourceDetail())
			})
		}
	})

	t.Run("YAML merge key overridden under another spelling fails", func(t *testing.T) {
		t.Parallel()

		diffPath := writeConfigFixture(t, "diff.yaml", []byte("limits: {<<: {cpu: 2}, CPU: 1}\n"))
		app := conga.New[cascadingKeySpellingCLI]().
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(diffPath)).
			Args([]string{})

		assertDuplicateKeyError(t, app, "cpu", "CPU", `config key "limits" in config file "`+diffPath+`", line 1, column 10`)
	})

	t.Run("YAML merge key overridden with same spelling binds", func(t *testing.T) {
		t.Parallel()

		samePath := writeConfigFixture(t, "same.yaml", []byte("limits: {<<: {cpu: 2}, cpu: 1}\n"))
		cli := new(cascadingKeySpellingCLI)
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(samePath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
		assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
		assert.Equal(t, samePath, cli.Limits.SourceDetail())
	})

	t.Run("--why on a file with two spellings prints the report, then the error", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFixture(t, "both.json", []byte(`{"limits": {"CPU": 1, "cpu": 2}}`))

		var stdoutBuffer bytes.Buffer

		app := conga.New[cascadingKeySpellingCLI]().
			EnableWhy().
			Stdout(&stdoutBuffer).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{"--why"})

		assertDuplicateKeyError(t, app, "cpu", "CPU", `config key "limits" in config file "`+path+`", line 1, column 30`)

		lines := strings.Split(strings.TrimSuffix(stdoutBuffer.String(), "\n"), "\n")
		for i := range lines {
			lines[i] = strings.ReplaceAll(strings.Join(strings.Fields(lines[i]), " "), path, "<config>")
		}

		assert.Equal(t, []string{
			`Value provenance for "app":`,
			"",
			"FLAG VALUE SOURCE ENV CONFIG PATH",
			"--config-file <config> config - -",
			"--limits invalid config (both.json) - limits",
			"",
			"Config decoders: .json",
			"",
			"Config paths:",
			"<config> loaded",
		}, lines)
	})

	t.Run("one Map call with two bad values reports first key in sort order", func(t *testing.T) {
		t.Parallel()

		var doc conga.ConfigDocument
		doc.From("profile").Map("limits", map[string]string{"z": "bad-z", "a": "bad-a"})

		cli := &docKeySpellingCLI{document: &doc}
		app := conga.New(cli).Args([]string{})

		result := runClassification(t, app)
		assert.Error(t, result.err)
		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, `value for key "a": invalid integer value "bad-a" for flag --limits`, result.err.Error())
		assert.Equal(t, []string{`config key "limits" set by profile`}, errlines.Origins(result.err))
		assert.Equal(t, 1, result.exitCode)
		assert.Zero(t, cli.Limits.Get())
	})

	t.Run("two Map calls merge with second winning", func(t *testing.T) {
		t.Parallel()

		var doc conga.ConfigDocument
		doc.From("first").Map("limits", map[string]string{"cpu": "2", "mem": "3"})
		doc.From("second").Map("limits", map[string]string{"CPU": "1"})

		cli := &docKeySpellingCLI{document: &doc}
		app := conga.New(cli).Name("app").Args([]string{})

		assert.NoError(t, app.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 1, "mem": 3}, cli.Limits.Get())
		assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
		assert.Equal(t, "first, second", cli.Limits.SourceDetail())
	})

	t.Run("Map call duplicate waived by later String write", func(t *testing.T) {
		t.Parallel()

		var doc conga.ConfigDocument
		doc.From("first").Map("limits", map[string]string{"CPU": "1", "cpu": "2"})
		doc.From("second").Section("limits").String("cpu", "9")

		cli := &docKeySpellingCLI{document: &doc}
		app := conga.New(cli).Name("app").Args([]string{})

		assert.NoError(t, app.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 9}, cli.Limits.Get())
		assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
		assert.Equal(t, "second", cli.Limits.SourceDetail())
	})

	t.Run("Map call bad value replaced by later String write", func(t *testing.T) {
		t.Parallel()

		var doc conga.ConfigDocument
		doc.From("first").Map("limits", map[string]string{"a": "1", "b": "bad"})
		doc.From("second").Section("limits").String("b", "5")

		cli := &docKeySpellingCLI{document: &doc}
		app := conga.New(cli).Name("app").Args([]string{})

		assert.NoError(t, app.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"a": 1, "b": 5}, cli.Limits.Get())
		assert.Equal(t, conga.SourceConfig, cli.Limits.Source())
		assert.Equal(t, "first, second", cli.Limits.SourceDetail())
	})

	t.Run("Map call replaced middle entry does not split duplicate check", func(t *testing.T) {
		t.Parallel()

		var doc conga.ConfigDocument
		doc.From("first").Map("limits", map[string]string{"CPU": "1", "a": "2", "cpu": "3"})
		doc.From("second").Section("limits").String("a", "5")

		cli := &docKeySpellingCLI{document: &doc}
		app := conga.New(cli).Args([]string{})

		assertDuplicateKeyError(t, app, "cpu", "CPU", `config key "limits" set by first`)
		assert.Zero(t, cli.Limits.Get())
	})

	t.Run("Map call after one earlier write still groups its entries", func(t *testing.T) {
		t.Parallel()

		// One prior entry makes len(entries) == 1, so len-1 would be 0 and
		// break call grouping if ConfigBuilder.Map used - instead of +.
		var doc conga.ConfigDocument
		doc.From("first").Section("limits").String("mem", "3")
		doc.From("first").Map("limits", map[string]string{"CPU": "1", "cpu": "2"})

		cli := &docKeySpellingCLI{document: &doc}
		app := conga.New(cli).Args([]string{})

		assertDuplicateKeyError(t, app, "cpu", "CPU", `config key "limits" set by first`)
		assert.Zero(t, cli.Limits.Get())
	})

	t.Run("Map with scope, empty origin, subcommand namespace, and String or List cross-calls", func(t *testing.T) {
		t.Parallel()

		t.Run("scoped Map duplicate", func(t *testing.T) {
			t.Parallel()

			var doc conga.ConfigDocument
			doc.From("profiles.yaml").Scope("dev").Map("limits", map[string]string{"CPU": "1", "cpu": "2"})

			cli := &docKeySpellingCLI{document: &doc}
			app := conga.New(cli).Args([]string{})

			assertDuplicateKeyError(t, app, "cpu", "CPU", `config key "limits" set by profiles.yaml › dev`)
			assert.Zero(t, cli.Limits.Get())
		})

		t.Run("empty origin Map duplicate", func(t *testing.T) {
			t.Parallel()

			var doc conga.ConfigDocument
			doc.From("").Map("limits", map[string]string{"CPU": "1", "cpu": "2"})

			cli := &docKeySpellingCLI{document: &doc}
			app := conga.New(cli).Args([]string{})

			assertDuplicateKeyError(t, app, "cpu", "CPU", `config key "limits"`)
			assert.Zero(t, cli.Limits.Get())
		})

		t.Run("subcommand dotted namespace Map duplicate", func(t *testing.T) {
			t.Parallel()

			var doc conga.ConfigDocument
			doc.From("profiles.yaml").Section("sub").Section("res").Map("limits", map[string]string{"CPU": "1", "cpu": "2"})

			cli := &docSubKeySpellingCLI{document: &doc}
			app := conga.New(cli).Args([]string{"sub"})

			assertDuplicateKeyError(t, app, "cpu", "CPU", `config key "sub.res.limits" set by profiles.yaml`)
			assert.Zero(t, cli.Sub.Get().Limits.Get())
		})

		t.Run("Map then String and List then Map merge across layers", func(t *testing.T) {
			t.Parallel()

			var docString conga.ConfigDocument
			docString.From("first").Map("limits", map[string]string{"cpu": "2", "mem": "3"})
			docString.From("second").String("limits", "CPU=1")

			cliString := &docKeySpellingCLI{document: &docString}
			appString := conga.New(cliString).Name("app").Args([]string{})
			assert.NoError(t, appString.RunContext(t.Context()))
			assert.Equal(t, map[lowerMapKey]int{"cpu": 1, "mem": 3}, cliString.Limits.Get())
			assert.Equal(t, conga.SourceConfig, cliString.Limits.Source())
			assert.Equal(t, "first, second", cliString.Limits.SourceDetail())

			var docList conga.ConfigDocument
			docList.From("first").List("limits", []string{"cpu=2", "mem=3"})
			docList.From("second").Map("limits", map[string]string{"CPU": "1"})

			cliList := &docKeySpellingCLI{document: &docList}
			appList := conga.New(cliList).Name("app").Args([]string{})
			assert.NoError(t, appList.RunContext(t.Context()))
			assert.Equal(t, map[lowerMapKey]int{"cpu": 1, "mem": 3}, cliList.Limits.Get())
			assert.Equal(t, conga.SourceConfig, cliList.Limits.Source())
			assert.Equal(t, "first, second", cliList.Limits.SourceDetail())
		})
	})
}

type plainStringMapDocCLI struct {
	noopRunner

	Config   conga.ConfigFile                      `multi:"true"  name:"config-file"`
	Limits   conga.OptionalFlag[map[string]string] `name:"limits"`
	document *conga.ConfigDocument
}

func (c *plainStringMapDocCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	if c.document != nil {
		handle.SetConfig(c.document)
	}

	return nil
}

func TestBinder_ConfigMapKeySpellings_Unchanged(t *testing.T) {
	t.Parallel()

	t.Run("positional map keeps last spelling", func(t *testing.T) {
		t.Parallel()

		type posMapCLI struct {
			noopRunner

			Limits conga.RequiredArg[map[lowerMapKey]int] `name:"<limits>"`
		}

		cli := new(posMapCLI)
		app := conga.New(cli).Name("app").Args([]string{"cpu=2,CPU=1"})

		assert.NoError(t, app.RunContext(t.Context()))
		assert.Equal(t, map[lowerMapKey]int{"cpu": 1}, cli.Limits.Get())
	})

	t.Run("plain map[string]string keeps both spellings across files, in one file, and in Map", func(t *testing.T) {
		t.Parallel()

		farPath := writeConfigFixture(t, "far.json", []byte(`{"limits": {"cpu": "2"}}`))
		nearPath := writeConfigFixture(t, "near.json", []byte(`{"limits": {"CPU": "1"}}`))

		cliCascade := new(plainStringMapDocCLI)
		appCascade := conga.New(cliCascade).Name("app").RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
			Args([]string{})
		assert.NoError(t, appCascade.RunContext(t.Context()))
		assert.Equal(t, map[string]string{"cpu": "2", "CPU": "1"}, cliCascade.Limits.Get())

		bothPath := writeConfigFixture(t, "both.json", []byte(`{"limits": {"cpu": "2", "CPU": "1"}}`))
		cliOne := new(plainStringMapDocCLI)
		appOne := conga.New(cliOne).Name("app").RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(bothPath)).
			Args([]string{})
		assert.NoError(t, appOne.RunContext(t.Context()))
		assert.Equal(t, map[string]string{"cpu": "2", "CPU": "1"}, cliOne.Limits.Get())

		var doc conga.ConfigDocument
		doc.From("profile").Map("limits", map[string]string{"cpu": "2", "CPU": "1"})
		cliDoc := &plainStringMapDocCLI{document: &doc}
		appDoc := conga.New(cliDoc).Name("app").Args([]string{})
		assert.NoError(t, appDoc.RunContext(t.Context()))
		assert.Equal(t, map[string]string{"cpu": "2", "CPU": "1"}, cliDoc.Limits.Get())
	})
}
