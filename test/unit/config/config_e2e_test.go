package config_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/decoder/yaml"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/signals"
	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/system"
)

var (
	//go:embed testdata/fixtures/subcommand_namespace.yaml
	fixtureSubcommandNamespace []byte

	// Golden help screens for a config-file flag with and without registered decoders.
	//go:embed testdata/help/config_file_decoderless.golden
	goldenHelpConfigFileDecoderless string

	//go:embed testdata/help/config_file_with_decoder.golden
	goldenHelpConfigFileWithDecoder string

	//go:embed testdata/why/target_malformed_env.golden
	goldenWhyTargetMalformedEnv string
)

func TestConfigFile_DefaultFlagNameAndAccessors(t *testing.T) {
	t.Parallel()

	type AppCLI struct {
		noopRunner

		ConfigFile conga.ConfigFile
		Port       conga.OptionalFlag[int]    `default:"8000"      name:"port"`
		Host       conga.OptionalFlag[string] `default:"localhost" name:"host"`
	}

	cfgPath := filepath.Join(t.TempDir(), "app.json")
	err := os.WriteFile(cfgPath, []byte(`{"port": 9090, "host": "10.0.0.1"}`), 0o600)
	assert.NoError(t, err)

	cli := new(AppCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		Args([]string{"--config-file", cfgPath})

	err = app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.ConfigFile.IsSet())
	assert.True(t, cli.ConfigFile.Changed())
	assert.Equal(t, cfgPath, cli.ConfigFile.Path())
	assert.Equal(t, conga.SourceCLI, cli.ConfigFile.Source())
	assert.Equal(t, 9090, cli.Port.Get())
	assert.Equal(t, conga.SourceConfig, cli.Port.Source())
	assert.Equal(t, "10.0.0.1", cli.Host.Get())
}

func TestConfigFile_CustomNameAndShortFlag(t *testing.T) {
	t.Parallel()

	type CustomCLI struct {
		noopRunner

		Config conga.ConfigFile        `help:"Custom config flag" name:"config" short:"c"`
		Port   conga.OptionalFlag[int] `default:"8000"            name:"port"`
	}

	cfgPath := filepath.Join(t.TempDir(), "custom.yaml")
	err := os.WriteFile(cfgPath, []byte("port: 7070\n"), 0o600)
	assert.NoError(t, err)

	cli := new(CustomCLI)
	app := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		Args([]string{"-c", cfgPath})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, cfgPath, cli.Config.Path())
	assert.Equal(t, conga.SourceCLI, cli.Config.Source())
	assert.Equal(t, 7070, cli.Port.Get())
	assert.Equal(t, conga.SourceConfig, cli.Port.Source())
}

func TestConfigFile_FourTierPrecedence(t *testing.T) {
	type PrecedenceCLI struct {
		noopRunner

		Config conga.ConfigFile        `name:"config" short:"c"`
		Port   conga.OptionalFlag[int] `config:"port" default:"8000" env:"CONGA_TEST_PRECEDENCE_PORT" name:"port"`
	}

	cfgPath := filepath.Join(t.TempDir(), "precedence.toml")
	err := os.WriteFile(cfgPath, []byte("port = 8080\n"), 0o600)
	assert.NoError(t, err)

	// Scenario A: Config file overrides default
	cliA := new(PrecedenceCLI)
	appA := conga.New(cliA).
		RegisterDecoder(".toml", toml.Decode).
		Args([]string{"-c", cfgPath})
	err = appA.Run()
	assert.NoError(t, err)
	assert.Equal(t, 8080, cliA.Port.Get())
	assert.Equal(t, conga.SourceConfig, cliA.Port.Source())

	// Scenario B: Env var overrides config file
	t.Setenv("CONGA_TEST_PRECEDENCE_PORT", "8081")

	cliB := new(PrecedenceCLI)
	appB := conga.New(cliB).
		RegisterDecoder(".toml", toml.Decode).
		Args([]string{"-c", cfgPath})
	err = appB.Run()
	assert.NoError(t, err)
	assert.Equal(t, 8081, cliB.Port.Get())
	assert.Equal(t, conga.SourceEnv, cliB.Port.Source())

	// Scenario C: CLI flag overrides env var and config file
	cliC := new(PrecedenceCLI)
	appC := conga.New(cliC).
		RegisterDecoder(".toml", toml.Decode).
		Args([]string{"-c", cfgPath, "--port", "8082"})
	err = appC.Run()
	assert.NoError(t, err)
	assert.Equal(t, 8082, cliC.Port.Get())
	assert.Equal(t, conga.SourceCLI, cliC.Port.Source())
}

func TestConfigFile_CollisionResistance(t *testing.T) {
	t.Parallel()

	type CollisionCLI struct {
		noopRunner

		ConfigFile conga.ConfigFile
		Message    conga.OptionalFlag[string] `name:"message"  short:"m"`
		Port       conga.OptionalFlag[int]    `default:"3000"  name:"port"`
		Target     conga.RequiredArg[string]  `name:"<target>"`
		Dash       conga.DashArgs
	}

	cfgPath := filepath.Join(t.TempDir(), "real.json")
	err := os.WriteFile(cfgPath, []byte(`{"port": 4545}`), 0o600)
	assert.NoError(t, err)

	// User passes flag value that literally contains "--config-file" and "--" arguments
	args := []string{
		"--message=--config-file",
		"--config-file", cfgPath,
		"my-target",
		"--",
		"--config-file", "ignored.json",
	}

	cli := new(CollisionCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		Args(args)

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, cfgPath, cli.ConfigFile.Path())
	assert.Equal(t, 4545, cli.Port.Get())
	assert.Equal(t, "--config-file", cli.Message.Get())
	assert.Equal(t, "my-target", cli.Target.Get())
	assert.Equal(t, []string{"--config-file", "ignored.json"}, cli.Dash.Get())
}

func TestConfigFile_SubcommandNamespaceLoading(t *testing.T) {
	t.Parallel()

	type ServerStartCmd struct {
		noopRunner

		Port conga.OptionalFlag[int]    `default:"8080"      name:"port"`
		Host conga.OptionalFlag[string] `default:"localhost" name:"host"`
	}

	type RootCLI struct {
		ConfigFile conga.ConfigFile
		Verbose    conga.OptionalFlag[bool]      `name:"verbose" short:"v"`
		Server     conga.Command[ServerStartCmd] `name:"server"`
	}

	cfgPath := filepath.Join(t.TempDir(), "app.yaml")
	err := os.WriteFile(cfgPath, fixtureSubcommandNamespace, 0o600)
	assert.NoError(t, err)

	// Execute subcommand with config file on root: app --config-file app.yaml server --port 1234
	cli := new(RootCLI)
	app := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		Args([]string{"--config-file", cfgPath, "server", "--port", "1234"})

	err = app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Verbose.Get())
	assert.Equal(t, conga.SourceConfig, cli.Verbose.Source())
	assert.True(t, cli.Server.IsSelected())
	assert.Equal(t, 1234, cli.Server.Get().Port.Get())
	assert.Equal(t, conga.SourceCLI, cli.Server.Get().Port.Source())
	assert.Equal(t, "0.0.0.0", cli.Server.Get().Host.Get())
	assert.Equal(t, conga.SourceConfig, cli.Server.Get().Host.Source())
}

func TestConfigFile_SchemaValidation_SubcommandRejected(t *testing.T) {
	t.Parallel()

	type SubcommandWithConfig struct {
		Config conga.ConfigFile `name:"config"`
	}

	type InvalidRootCLI struct {
		Subcommand conga.Command[SubcommandWithConfig] `name:"sub"`
	}

	app := conga.New[InvalidRootCLI]().
		Args([]string{"sub"})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, "struct SubcommandWithConfig field Config: ConfigFile can only be declared on the root command", err.Error())
}

func TestConfigFile_SchemaValidation_DuplicateRejected(t *testing.T) {
	t.Parallel()

	type DuplicateConfigCLI struct {
		Config1 conga.ConfigFile `name:"config1"`
		Config2 conga.ConfigFile `name:"config2"`
	}

	app := conga.New[DuplicateConfigCLI]().
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, "struct DuplicateConfigCLI field Config2: duplicate ConfigFile field", err.Error())
	assert.Equal(t, "already declared by field Config1", errlines.Note(err))
}

func TestConfigFile_SchemaValidation_CascadingRequiresMulti(t *testing.T) {
	t.Parallel()

	type SingleConfigCLI struct {
		noopRunner

		Config conga.ConfigFile `name:"config"`
	}

	app := conga.New[SingleConfigCLI]().
		ConfigOptions(conga.ConfigCascading()).
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `the root config-file flag "config" must declare multi:"true"`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `add multi:"true" or drop conga.ConfigCascading() from app.ConfigOptions(...)`, errlines.Hint(err))
}

func TestConfigFile_SchemaValidation_CascadingWithMultiAccepted(t *testing.T) {
	t.Parallel()

	type MultiConfigCLI struct {
		noopRunner

		Config conga.ConfigFile `multi:"true" name:"config"`
	}

	app := conga.New[MultiConfigCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigCascading()).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
}

func TestConfigFile_SchemaValidation_CascadingWithoutFlagAccepted(t *testing.T) {
	t.Parallel()

	type FlaglessCLI struct {
		noopRunner

		Port conga.OptionalFlag[int] `default:"8080"`
	}

	app := conga.New[FlaglessCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigCascading()).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
}

func TestConfigFile_SchemaValidation_ReservedPseudoTagsRejected(t *testing.T) {
	t.Parallel()

	t.Run("explicit pseudo-tag", func(t *testing.T) {
		t.Parallel()

		type PseudoTagCLI struct {
			noopRunner

			Config conga.ConfigFile `name:"config" ~explicit:"config.json"`
		}

		app := conga.New[PseudoTagCLI]().
			Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct PseudoTagCLI field Config: struct tag "~explicit" is reserved for CONGA's app-level configuration settings`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `declare it via app.ConfigOptions(...) instead`, errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("cascading pseudo-tag on plain flag", func(t *testing.T) {
		t.Parallel()

		type PseudoTagFlagCLI struct {
			noopRunner

			Port conga.OptionalFlag[int] `default:"8080" ~cascading:"true"`
		}

		app := conga.New[PseudoTagFlagCLI]().
			Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct PseudoTagFlagCLI field Port: struct tag "~cascading" is reserved for CONGA's app-level configuration settings`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `declare it via app.ConfigOptions(...) instead`, errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})
}

func TestConfigFile_CounterFromConfig(t *testing.T) {
	t.Parallel()

	type CounterConfigCLI struct {
		noopRunner

		Config  conga.ConfigFile `name:"config"`
		Verbose conga.Counter    `help:"Verbosity level" short:"v"`
	}

	cfgPath := filepath.Join(t.TempDir(), "app.json")
	err := os.WriteFile(cfgPath, []byte(`{"verbose": 3}`), 0o600)
	assert.NoError(t, err)

	cli := new(CounterConfigCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		Args([]string{"--config", cfgPath})

	err = app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Verbose.IsSet())
	assert.Equal(t, 3, cli.Verbose.Get())
	assert.Equal(t, conga.SourceConfig, cli.Verbose.Source())
}

func TestConfigFile_CounterCLIOverridesConfig(t *testing.T) {
	t.Parallel()

	type CounterOverrideCLI struct {
		noopRunner

		Config  conga.ConfigFile `name:"config"`
		Verbose conga.Counter    `help:"Verbosity level" short:"v"`
	}

	cfgPath := filepath.Join(t.TempDir(), "app.json")
	err := os.WriteFile(cfgPath, []byte(`{"verbose": 5}`), 0o600)
	assert.NoError(t, err)

	cli := new(CounterOverrideCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		Args([]string{"--config", cfgPath, "-vv"})

	err = app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Verbose.IsSet())
	assert.Equal(t, 2, cli.Verbose.Get())
	assert.Equal(t, conga.SourceCLI, cli.Verbose.Source())
}

func TestConfigFile_DecoderlessHelpWarns(t *testing.T) {
	t.Parallel()

	type DecoderlessHelpCLI struct {
		noopRunner

		ConfigFile conga.ConfigFile `help:"Config file"`
	}

	var buffer bytes.Buffer

	app := conga.New[DecoderlessHelpCLI]().
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpConfigFileDecoderless, buffer.String())
}

func TestConfigFile_WithDecoderHelpOmitsWarning(t *testing.T) {
	t.Parallel()

	type DecoderHelpCLI struct {
		noopRunner

		ConfigFile conga.ConfigFile `help:"Config file"`
	}

	var buffer bytes.Buffer

	app := conga.New[DecoderHelpCLI]().
		RegisterDecoder(".json", json.Decode).
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpConfigFileWithDecoder, buffer.String())
}

func TestConfigFile_DecoderlessExplicitTargetErrors(t *testing.T) {
	t.Parallel()

	type DecoderlessTargetCLI struct {
		noopRunner

		Config conga.ConfigFile `name:"config"`
	}

	cfgPath := filepath.Join(t.TempDir(), "app.json")
	err := os.WriteFile(cfgPath, []byte(`{}`), 0o600)
	assert.NoError(t, err)

	app := conga.New[DecoderlessTargetCLI]().
		Args([]string{"--config", cfgPath})

	err = app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "flag --config requires a registered config decoder", err.Error())
	assert.Equal(t, "call App.RegisterDecoder with a format decoder (e.g. decoder/json)", errlines.Hint(err))
}

func TestConfig_EnvConfigVar_IgnoredWithoutConfigSupport(t *testing.T) {
	t.Setenv("CONGA_TEST_DECODERLESS_CONFIG", filepath.Join(t.TempDir(), "app.json"))

	type EnvConfigCLI struct {
		noopRunner

		Value conga.OptionalFlag[string] `name:"value"`
	}

	cli := new(EnvConfigCLI)
	app := conga.New(cli).
		EnvPrefix("CONGA_TEST_DECODERLESS_").
		Args([]string{"--value", "x"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "x", cli.Value.Get())
}

func TestConfig_EnvConfigVar_FlagBindsItWithoutConfigSupport(t *testing.T) {
	t.Setenv("CONGA_TEST_NOCFG_CONFIG", "profile-a")

	type ConfigNameCLI struct {
		noopRunner

		Config conga.OptionalFlag[string] `help:"Profile name"`
	}

	cli := new(ConfigNameCLI)
	app := conga.New(cli).
		EnvPrefix("CONGA_TEST_NOCFG_").
		Args(nil)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "profile-a", cli.Config.Get())
	assert.Equal(t, conga.SourceEnv, cli.Config.Source())
}

func TestConfig_EnvConfigVar_ConfigFileWithoutDecoderStillRequiresDecoder(t *testing.T) {
	t.Setenv("CONGA_TEST_CFGNODEC_CONFIG", filepath.Join(t.TempDir(), "app.json"))

	type ConfigFileOnlyCLI struct {
		noopRunner

		Config conga.ConfigFile `help:"Config file"`
	}

	app := conga.New[ConfigFileOnlyCLI]().
		EnvPrefix("CONGA_TEST_CFGNODEC_").
		Args(nil)

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "environment variable CONGA_TEST_CFGNODEC_CONFIG requires a registered config decoder", err.Error())
	assert.Equal(t, "call App.RegisterDecoder with a format decoder (e.g. decoder/json)", errlines.Hint(err))
}

func TestConfig_EnvConfigVar_ConfigFileEnvExcluded(t *testing.T) {
	t.Setenv("CONGA_TEST_CFGEXCL_CONFIG", filepath.Join(t.TempDir(), "missing.json"))

	type ExcludedConfigCLI struct {
		noopRunner

		Config conga.ConfigFile `env:"-" help:"Config file"`
	}

	app := conga.New[ExcludedConfigCLI]().
		EnvPrefix("CONGA_TEST_CFGEXCL_").
		RegisterDecoder(".json", json.Decode).
		Args(nil)

	err := app.Run()

	assert.NoError(t, err)
}

// configExcluded is implemented by the env:"-" ConfigFile roots below.
type configExcluded interface {
	configFile() *conga.ConfigFile
	loadedFiles() []string
}

type configExcludedSingleCLI struct {
	ConfigFile conga.ConfigFile `env:"-"`

	loaded []string
}

func (c *configExcludedSingleCLI) Run(_ context.Context, session *conga.Session) error {
	c.loaded = session.LoadedConfigFiles()

	return nil
}

func (c *configExcludedSingleCLI) configFile() *conga.ConfigFile { return &c.ConfigFile }
func (c *configExcludedSingleCLI) loadedFiles() []string         { return c.loaded }

type configExcludedMultiCLI struct {
	ConfigFile conga.ConfigFile `env:"-" multi:"true"`

	loaded []string
}

func (c *configExcludedMultiCLI) Run(_ context.Context, session *conga.Session) error {
	c.loaded = session.LoadedConfigFiles()

	return nil
}

func (c *configExcludedMultiCLI) configFile() *conga.ConfigFile { return &c.ConfigFile }
func (c *configExcludedMultiCLI) loadedFiles() []string         { return c.loaded }

type configExcludedNamedSingleCLI struct {
	Config conga.ConfigFile `env:"-" name:"config"`

	loaded []string
}

func (c *configExcludedNamedSingleCLI) Run(_ context.Context, session *conga.Session) error {
	c.loaded = session.LoadedConfigFiles()

	return nil
}

func (c *configExcludedNamedSingleCLI) configFile() *conga.ConfigFile { return &c.Config }
func (c *configExcludedNamedSingleCLI) loadedFiles() []string         { return c.loaded }

type configExcludedNamedMultiCLI struct {
	Config conga.ConfigFile `env:"-" multi:"true" name:"config"`

	loaded []string
}

func (c *configExcludedNamedMultiCLI) Run(_ context.Context, session *conga.Session) error {
	c.loaded = session.LoadedConfigFiles()

	return nil
}

func (c *configExcludedNamedMultiCLI) configFile() *conga.ConfigFile { return &c.Config }
func (c *configExcludedNamedMultiCLI) loadedFiles() []string         { return c.loaded }

func runConfigExcluded[T any](t *testing.T, cli *T, variable, value string) {
	t.Helper()

	good := writeConfigFile(t, `{"name": "from-file"}`)
	if value == "good" {
		value = good
	}

	t.Setenv(variable, value)

	err := conga.New(cli).EnvPrefix("APP_").RegisterDecoder(".json", json.Decode).Args(nil).Run()

	assert.NoError(t, err)

	excluded := assertx.TypeAs[configExcluded](t, any(cli))

	configFile := excluded.configFile()

	assert.Equal(t, "", configFile.Path())
	assert.Zero(t, configFile.Paths())
	assert.Equal(t, conga.SourceNone, configFile.Source())
	assert.Zero(t, excluded.loadedFiles())
}

// A ConfigFile with env:"-" reads no variable: neither the one derived from
// its flag name (<PREFIX>_CONFIG_FILE, <PREFIX>_CONFIG) nor a malformed value.
func TestConfig_EnvConfigVar_ConfigFileEnvExcludedDerivedVariable(t *testing.T) {
	t.Parallel()

	t.Run("why shows no variable", func(t *testing.T) {
		t.Parallel()

		var stdout bytes.Buffer

		app := conga.New[configExcludedSingleCLI]().
			EnvPrefix("APP_").
			EnableWhy().
			RegisterDecoder(".json", json.Decode).
			Stdout(&stdout).
			Args([]string{"--why"})

		err := app.Run()

		assert.NoError(t, err)

		var line string

		for candidate := range strings.SplitSeq(stdout.String(), "\n") {
			if strings.Contains(candidate, "--config-file") {
				line = candidate
			}
		}

		assert.Equal(t, []string{"--config-file", "unset", "-", "-"}, strings.Fields(line))
	})

	t.Run("why shows a dash in the env column with a config-file flag", func(t *testing.T) {
		t.Parallel()

		good := writeConfigFixture(t, "good.json", []byte(`{}`))

		var stdout bytes.Buffer

		app := conga.New[configExcludedSingleCLI]().
			EnvPrefix("APP_").
			EnableWhy().
			RegisterDecoder(".json", json.Decode).
			Stdout(&stdout).
			Args([]string{
				"--config-file", good,
				"--why",
			})

		err := app.Run()

		assert.NoError(t, err)
		assert.NotContains(t, stdout.String(), "APP_CONFIG_FILE")

		var line string

		for candidate := range strings.SplitSeq(stdout.String(), "\n") {
			if strings.Contains(candidate, "--config-file") {
				line = candidate
			}
		}

		assert.Equal(t, []string{"--config-file", good, "cli", "-", "-"}, strings.Fields(line))
	})
}

//nolint:paralleltest // uses t.Setenv
func TestConfig_EnvConfigVar_ConfigFileEnvExcludedDerivedVariable_Sequential(t *testing.T) {
	t.Run("single with a valid path", func(t *testing.T) {
		runConfigExcluded(t, new(configExcludedSingleCLI), "APP_CONFIG_FILE", "good")
	})

	t.Run("single with a malformed list", func(t *testing.T) {
		runConfigExcluded(t, new(configExcludedSingleCLI), "APP_CONFIG_FILE", "a,")
	})

	t.Run("multi with a valid path", func(t *testing.T) {
		runConfigExcluded(t, new(configExcludedMultiCLI), "APP_CONFIG_FILE", "good")
	})

	t.Run("multi with a malformed list", func(t *testing.T) {
		runConfigExcluded(t, new(configExcludedMultiCLI), "APP_CONFIG_FILE", "a,")
	})

	t.Run("named single with a valid path", func(t *testing.T) {
		runConfigExcluded(t, new(configExcludedNamedSingleCLI), "APP_CONFIG", "good")
	})

	t.Run("named multi with a valid path", func(t *testing.T) {
		runConfigExcluded(t, new(configExcludedNamedMultiCLI), "APP_CONFIG", "good")
	})

	t.Run("single with both derived variables set", func(t *testing.T) {
		t.Setenv("APP_CONFIG", writeConfigFile(t, `{"name": "from-file"}`))

		runConfigExcluded(t, new(configExcludedSingleCLI), "APP_CONFIG_FILE", "good")
	})
}

func TestConfig_EnvConfigVar_ConfigFileEnvTagReplacesPrefixVariable(t *testing.T) {
	configPath := writeConfigFile(t, `{"value": "from-file"}`)
	t.Setenv("CONGA_TEST_CFGTAG_CFG", configPath)
	t.Setenv("CONGA_TEST_CFGTAG_CONFIG", "profile-b")

	type TaggedConfigCLI struct {
		noopRunner

		ConfigFile conga.ConfigFile           `env:"CONGA_TEST_CFGTAG_CFG" help:"Config file"`
		Config     conga.OptionalFlag[string] `help:"Profile name"`
		Value      conga.OptionalFlag[string] `help:"Value"`
	}

	cli := new(TaggedConfigCLI)
	app := conga.New(cli).
		EnvPrefix("CONGA_TEST_CFGTAG_").
		RegisterDecoder(".json", json.Decode).
		Args(nil)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "from-file", cli.Value.Get())
	assert.Equal(t, "profile-b", cli.Config.Get())
}

func TestConfig_EnvConfigVar_ConfigFileEnvTagIgnoresPrefixConfigFile(t *testing.T) {
	type taggedConfigOnlyCLI struct {
		noopRunner

		ConfigFile conga.ConfigFile           `env:"CONGA_TEST_CFGTAG_CUSTOM" help:"Config file"`
		Value      conga.OptionalFlag[string] `default:"default-value"        help:"Value"`
	}

	t.Run("custom var set and prefix var points to valid file", func(t *testing.T) {
		customPath := writeConfigFile(t, `{"value": "from-custom"}`)
		prefixPath := writeConfigFile(t, `{"value": "from-prefix"}`)
		t.Setenv("CONGA_TEST_CFGTAG_CUSTOM", customPath)
		t.Setenv("CONGA_TEST_CFGTAG_ONLY_CONFIG", prefixPath)

		cli := new(taggedConfigOnlyCLI)
		app := conga.New(cli).
			EnvPrefix("CONGA_TEST_CFGTAG_ONLY").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, customPath, cli.ConfigFile.Path())
		assert.Equal(t, conga.SourceEnv, cli.ConfigFile.Source())
		assert.Equal(t, "from-custom", cli.Value.Get())
		assert.Equal(t, conga.SourceConfig, cli.Value.Source())
	})

	t.Run("custom var set and prefix var points to missing file", func(t *testing.T) {
		customPath := writeConfigFile(t, `{"value": "from-custom"}`)
		missingPath := filepath.Join(t.TempDir(), "missing.json")
		t.Setenv("CONGA_TEST_CFGTAG_CUSTOM", customPath)
		t.Setenv("CONGA_TEST_CFGTAG_ONLY_CONFIG", missingPath)

		cli := new(taggedConfigOnlyCLI)
		app := conga.New(cli).
			EnvPrefix("CONGA_TEST_CFGTAG_ONLY").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, customPath, cli.ConfigFile.Path())
		assert.Equal(t, conga.SourceEnv, cli.ConfigFile.Source())
		assert.Equal(t, "from-custom", cli.Value.Get())
		assert.Equal(t, conga.SourceConfig, cli.Value.Source())
	})

	t.Run("custom var unset and prefix var points to valid file", func(t *testing.T) {
		prefixPath := writeConfigFile(t, `{"value": "from-prefix"}`)
		t.Setenv("CONGA_TEST_CFGTAG_ONLY_CONFIG", prefixPath)

		cli := new(taggedConfigOnlyCLI)
		app := conga.New(cli).
			EnvPrefix("CONGA_TEST_CFGTAG_ONLY").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "", cli.ConfigFile.Path())
		assert.Equal(t, conga.SourceNone, cli.ConfigFile.Source())
		assert.Equal(t, "default-value", cli.Value.Get())
		assert.Equal(t, conga.SourceDefault, cli.Value.Source())
	})

	t.Run("custom var unset and prefix var points to missing file", func(t *testing.T) {
		missingPath := filepath.Join(t.TempDir(), "missing.json")
		t.Setenv("CONGA_TEST_CFGTAG_ONLY_CONFIG", missingPath)

		cli := new(taggedConfigOnlyCLI)
		app := conga.New(cli).
			EnvPrefix("CONGA_TEST_CFGTAG_ONLY").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "", cli.ConfigFile.Path())
		assert.Equal(t, conga.SourceNone, cli.ConfigFile.Source())
		assert.Equal(t, "default-value", cli.Value.Get())
		assert.Equal(t, conga.SourceDefault, cli.Value.Source())
	})
}

type DefaultTagConfigFileCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile `default:"/etc/decoderless/app.json"`
}

func TestConfigFile_DefaultTagRejected(t *testing.T) {
	t.Parallel()

	app := conga.New[DefaultTagConfigFileCLI]().
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `struct DefaultTagConfigFileCLI field ConfigFile: tag "default" is not supported on config-file flags`, err.Error())
	assert.Equal(t, `declare search locations with app.ConfigOptions(conga.ConfigPaths(...)) or conga.ConfigExplicit(...), or show an example value with placeholder:"..."`, errlines.Hint(err))
}

type configEnvDerivedCLI struct {
	noopRunner

	Config conga.OptionalFlag[string] `help:"Profile name"`
}

type configEnvSubcommandLeaf struct {
	noopRunner

	Name conga.OptionalFlag[string] `env:"PC_CONFIG" help:"Name"`
}

type configEnvSubcommandCLI struct {
	Deploy conga.Command[configEnvSubcommandLeaf]
}

type configEnvConfigFileCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile           `help:"Config file"`
	Config     conga.OptionalFlag[string] `help:"Profile name"`
}

type configEnvFeatureSet struct {
	Config bool `help:"Config feature"`
}

type configEnvFeatureCLI struct {
	noopRunner

	Features conga.Features[configEnvFeatureSet] `envprefix:"PC_" flag:"feature-gates"`
}

func assertConfigEnvCollision(t *testing.T, err error, expected, hint string) {
	t.Helper()

	assert.Error(t, err)
	assert.Equal(t, expected, err.Error())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, hint, errlines.Hint(err))
}

func TestSchema_ConfigEnvCollision(t *testing.T) {
	t.Parallel()

	t.Run("derived flag name", func(t *testing.T) {
		t.Parallel()

		app := conga.New[configEnvDerivedCLI]().
			EnvPrefix("PC").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.Run()

		assertConfigEnvCollision(t, err,
			`struct configEnvDerivedCLI field Config: environment variable "PC_CONFIG" is bound by both the config file variable and flag --config`,
			`give the flag another env tag or exclude it with env:"-"`,
		)
	})

	t.Run("explicit env tag on a subcommand flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[configEnvSubcommandCLI]().
			EnvPrefix("PC").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.Run()

		assertConfigEnvCollision(t, err,
			`struct configEnvSubcommandLeaf field Name: environment variable "PC_CONFIG" is bound by both the config file variable and flag --name`,
			`give the flag another env tag or exclude it with env:"-"`,
		)
	})

	t.Run("flag colliding with a ConfigFile", func(t *testing.T) {
		t.Parallel()

		app := conga.New[configEnvConfigFileCLI]().
			EnvPrefix("PC").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.Run()

		assertConfigEnvCollision(t, err,
			`struct configEnvConfigFileCLI field Config: environment variable "PC_CONFIG" is bound by both flag --config-file and flag --config`,
			`give the flag another env tag or exclude it with env:"-"`,
		)
	})

	t.Run("feature variable", func(t *testing.T) {
		t.Parallel()

		app := conga.New[configEnvFeatureCLI]().
			EnvPrefix("PC").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.Run()

		assertConfigEnvCollision(t, err,
			`struct configEnvFeatureCLI field Features: environment variable "PC_CONFIG" is bound by both the config file variable and feature "config"`,
			`give the feature another env tag or exclude it with env:"-"`,
		)
	})
}

type configEnvMapNoFlagCLI struct {
	noopRunner

	Features conga.Features[configEnvFeatureSet] `env:"PC_CONFIG"`
}

type configEnvMapFlagCLI struct {
	noopRunner

	Features conga.Features[configEnvFeatureSet] `env:"PC_CONFIG" flag:"feature-gates"`
}

type configEnvConfigFileFeatureCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile                    `help:"Config file"`
	Features   conga.Features[configEnvFeatureSet] `envprefix:"PC_"    flag:"feature-gates"`
}

type configEnvConfigFileNoDecoderCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile           `help:"Config file"`
	Config     conga.OptionalFlag[string] `help:"Profile name"`
}

func TestSchema_ConfigEnvCollisionFeaturesAndConfigFile(t *testing.T) {
	t.Parallel()

	t.Run("Features container without a flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[configEnvMapNoFlagCLI]().
			EnvPrefix("PC").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.Run()

		assertConfigEnvCollision(t, err,
			`struct configEnvMapNoFlagCLI field Features: environment variable "PC_CONFIG" is bound by both the config file variable and the Features container`,
			`give the Features container another env tag`,
		)
	})

	t.Run("Features container with a flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[configEnvMapFlagCLI]().
			EnvPrefix("PC").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.Run()

		assertConfigEnvCollision(t, err,
			`struct configEnvMapFlagCLI field Features: environment variable "PC_CONFIG" is bound by both the config file variable and the feature map flag --feature-gates`,
			`give the Features container another env tag`,
		)
	})

	t.Run("feature colliding with a ConfigFile", func(t *testing.T) {
		t.Parallel()

		app := conga.New[configEnvConfigFileFeatureCLI]().
			EnvPrefix("PC").
			EnableFeatures().
			Args(nil)

		err := app.Run()

		assertConfigEnvCollision(t, err,
			`struct configEnvConfigFileFeatureCLI field Features: environment variable "PC_CONFIG" is bound by both flag --config-file and feature "config"`,
			`give the feature another env tag or exclude it with env:"-"`,
		)
	})

	t.Run("ConfigFile without a decoder still reserves its variable", func(t *testing.T) {
		t.Parallel()

		app := conga.New[configEnvConfigFileNoDecoderCLI]().
			EnvPrefix("PC").
			Args(nil)

		err := app.Run()

		assertConfigEnvCollision(t, err,
			`struct configEnvConfigFileNoDecoderCLI field Config: environment variable "PC_CONFIG" is bound by both flag --config-file and flag --config`,
			`give the flag another env tag or exclude it with env:"-"`,
		)
	})
}

func TestConfig_EnvConfigVar_ConfigOptionsWithoutDecoderLeavesItToFlags(t *testing.T) {
	t.Setenv("CONGA_TEST_OPTSONLY_CONFIG", "profile-c")

	type OptionsOnlyCLI struct {
		noopRunner

		Config conga.OptionalFlag[string] `help:"Profile name"`
	}

	cli := new(OptionsOnlyCLI)
	app := conga.New(cli).
		EnvPrefix("CONGA_TEST_OPTSONLY_").
		ConfigOptions(conga.ConfigKeyCase(conga.SnakeCase)).
		Args(nil)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "profile-c", cli.Config.Get())
	assert.Equal(t, conga.SourceEnv, cli.Config.Source())
}

type configTargetSingleCLI struct {
	noopRunner

	Config conga.ConfigFile
	Name   conga.OptionalFlag[string]
}

type configTargetMultiCLI struct {
	noopRunner

	Config conga.ConfigFile `multi:"true"`
	Name   conga.OptionalFlag[string]
}

type configTargetMultiNoSepCLI struct {
	noopRunner

	Config conga.ConfigFile `multi:"true" sep:"none"`
}

type configTargetMultiBlankSepCLI struct {
	noopRunner

	Config conga.ConfigFile `multi:"true" sep:""`
}

type configTargetNamedCLI struct {
	noopRunner

	Settings conga.ConfigFile `name:"config"`
}

type configTargetNoFieldCLI struct {
	noopRunner

	Name conga.OptionalFlag[string]
}

func assertBlankConfigEnv(t *testing.T, err error, message string) {
	t.Helper()

	assert.EqualError(t, err, message)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, []string{"environment variable PROBE_CONFIG"}, errlines.Origins(err))
	assert.Equal(t, 1, conga.New[configTargetSingleCLI]().ExitCode(err))
}

func TestConfigTargets_BlankAndMalformedEnvironment(t *testing.T) {
	good := writeConfigFixture(t, "good.json", []byte(`{"name": "from-file"}`))

	t.Run("blank single", func(t *testing.T) {
		t.Setenv("PROBE_CONFIG", " ")

		app := conga.New[configTargetSingleCLI]().
			EnvPrefix("PROBE_").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.Run()

		assertBlankConfigEnv(t, err, "empty value for flag --config-file")
	})

	t.Run("blank multi", func(t *testing.T) {
		t.Setenv("PROBE_CONFIG", " ")

		app := conga.New[configTargetMultiCLI]().
			EnvPrefix("PROBE_").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.Run()

		assertBlankConfigEnv(t, err, "empty value for flag --config-file")
	})

	t.Run("blank named", func(t *testing.T) {
		t.Setenv("PROBE_CONFIG", " ")

		app := conga.New[configTargetNamedCLI]().
			EnvPrefix("PROBE_").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.Run()

		assertBlankConfigEnv(t, err, "empty value for flag --config")
	})

	t.Run("blank no decoder", func(t *testing.T) {
		t.Setenv("PROBE_CONFIG", " ")

		app := conga.New[configTargetSingleCLI]().
			EnvPrefix("PROBE_").
			Args(nil)

		err := app.Run()

		assertBlankConfigEnv(t, err, "empty value for flag --config-file")
	})

	t.Run("blank options without decoder", func(t *testing.T) {
		t.Setenv("PROBE_CONFIG", " ")

		app := conga.New[configTargetSingleCLI]().
			EnvPrefix("PROBE_").
			ConfigOptions(conga.ConfigExplicit(good)).
			Args(nil)

		err := app.Run()

		assertBlankConfigEnv(t, err, "empty value for flag --config-file")
	})

	t.Run("blank without a config-file field", func(t *testing.T) {
		t.Setenv("PROBE_CONFIG", " ")

		app := conga.New[configTargetNoFieldCLI]().
			EnvPrefix("PROBE_").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.Run()

		assert.EqualError(t, err, "empty value for environment variable PROBE_CONFIG")
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, []string(nil), errlines.Origins(err))
	})

	multiRows := map[string]struct {
		value   string
		message string
	}{
		"trailing comma": {"a.json,", `empty item in "a.json," for flag --config-file`},
		"lone comma":     {",", `empty item in "," for flag --config-file`},
		"leading comma":  {",a.json", `empty item in ",a.json" for flag --config-file`},
		"middle":         {"a.json,,b.json", `empty item in "a.json,,b.json" for flag --config-file`},
	}

	for name, row := range multiRows {
		t.Run("multi "+name, func(t *testing.T) {
			t.Setenv("PROBE_CONFIG", row.value)

			app := conga.New[configTargetMultiCLI]().
				EnvPrefix("PROBE_").
				RegisterDecoder(".json", json.Decode).
				Args(nil)

			err := app.Run()

			assert.EqualError(t, err, row.message)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, []string{"environment variable PROBE_CONFIG"}, errlines.Origins(err))

			// With no decoder the same split error comes before the decoder-required one.
			noDecoderApp := conga.New[configTargetMultiCLI]().EnvPrefix("PROBE_").Args(nil)

			err = noDecoderApp.Run()

			assert.EqualError(t, err, row.message)
		})
	}

	t.Run("single reads a comma as part of one path", func(t *testing.T) {
		t.Setenv("PROBE_CONFIG", "a,")

		app := conga.New[configTargetSingleCLI]().
			EnvPrefix("PROBE_").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `config file "a," does not exist`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("empty variable is skipped", func(t *testing.T) {
		t.Setenv("PROBE_CONFIG", "")

		app := conga.New[configTargetMultiCLI]().
			EnvPrefix("PROBE_").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.Run()

		assert.NoError(t, err)
	})

	t.Run("flag overrides a malformed variable", func(t *testing.T) {
		for _, value := range []string{"a.json,", " "} {
			t.Setenv("PROBE_CONFIG", value)

			cli := new(configTargetMultiCLI)
			app := conga.New(cli).
				EnvPrefix("PROBE_").
				RegisterDecoder(".json", json.Decode).
				Args([]string{"--config-file", good})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, []string{good}, cli.Config.Paths())
			assert.Equal(t, "from-file", cli.Name.Get())
		}
	})

	t.Run("why with a flag lists no skipped line for a malformed variable", func(t *testing.T) {
		t.Chdir(filepath.Dir(good))
		t.Setenv("PROBE_CONFIG", "a.json,")

		var buffer bytes.Buffer

		app := conga.New[configTargetMultiCLI]().
			EnvPrefix("PROBE_").
			EnableWhy().
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			Args([]string{
				"--config-file", "good.json",
				"--why",
			})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyTargetMalformedEnv, buffer.String())
	})
}

func TestConfigTargets_DotenvAttribution(t *testing.T) { //nolint:paralleltest // uses t.Setenv
	writeDotenv := func(t *testing.T, content string) string {
		t.Helper()

		path := filepath.Join(t.TempDir(), ".env")
		assert.NoError(t, os.WriteFile(path, []byte(content), 0o600))

		return path
	}

	t.Run("multi split error names the file", func(t *testing.T) { //nolint:paralleltest // uses t.Setenv
		path := writeDotenv(t, "PROBE_CONFIG=a.json,\n")

		app := conga.New[configTargetMultiCLI]().
			EnvPrefix("PROBE_").
			RegisterDecoder(".json", json.Decode).
			Dotenv(path).
			SetenvFunc(t.Setenv).
			Args(nil)

		err := app.Run()

		assert.EqualError(t, err, `empty item in "a.json," for flag --config-file`)
		assert.Equal(t, []string{`environment variable PROBE_CONFIG in .env file "` + path + `"`}, errlines.Origins(err))
	})

	t.Run("blank single value names the file", func(t *testing.T) { //nolint:paralleltest // uses t.Setenv
		path := writeDotenv(t, "PROBE_CONFIG=\" \"\n")

		app := conga.New[configTargetSingleCLI]().
			EnvPrefix("PROBE_").
			RegisterDecoder(".json", json.Decode).
			Dotenv(path).
			SetenvFunc(t.Setenv).
			Args(nil)

		err := app.Run()

		assert.EqualError(t, err, "empty value for flag --config-file")
		assert.Equal(t, []string{`environment variable PROBE_CONFIG in .env file "` + path + `"`}, errlines.Origins(err))
	})

	t.Run("no config-file field names the file only", func(t *testing.T) { //nolint:paralleltest // uses t.Setenv
		path := writeDotenv(t, "PROBE_CONFIG=\" \"\n")

		app := conga.New[configTargetNoFieldCLI]().
			EnvPrefix("PROBE_").
			RegisterDecoder(".json", json.Decode).
			Dotenv(path).
			SetenvFunc(t.Setenv).
			Args(nil)

		err := app.Run()

		assert.EqualError(t, err, "empty value for environment variable PROBE_CONFIG")
		assert.Equal(t, []string{`.env file "` + path + `"`}, errlines.Origins(err))
	})
}

func TestConfigTargets_PathsAreTrimmed(t *testing.T) {
	t.Parallel()

	good := writeConfigFixture(t, "good.json", []byte(`{"name": "from-file"}`))
	empty := writeConfigFixture(t, "empty.json", []byte(`{}`))

	t.Run("single flag", func(t *testing.T) {
		t.Parallel()

		cli := new(configTargetSingleCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", " " + good})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, good, cli.Config.Path())
	})

	t.Run("multi flag with sep none", func(t *testing.T) {
		t.Parallel()

		cli := new(configTargetMultiNoSepCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", " " + empty})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []string{empty}, cli.Config.Paths())
	})
}

func TestConfigTargets_PathsAreTrimmed_Sequential(t *testing.T) {
	good := writeConfigFixture(t, "good.json", []byte(`{"name": "from-file"}`))
	empty := writeConfigFixture(t, "empty.json", []byte(`{}`))

	t.Run("single variable", func(t *testing.T) {
		t.Setenv("PROBE_CONFIG", " "+good)

		cli := new(configTargetSingleCLI)
		app := conga.New(cli).
			EnvPrefix("PROBE_").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, good, cli.Config.Path())
		assert.Equal(t, "from-file", cli.Name.Get())
	})

	t.Run("loaded files differ from bound paths by expansion", func(t *testing.T) {
		t.Chdir(filepath.Dir(empty))

		cli := new(configTargetLoadedCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", "./empty.json"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []string{"./empty.json"}, cli.Config.Paths())
		assert.Equal(t, []string{"empty.json"}, cli.loaded)
	})
}

type configTargetLoadedCLI struct {
	Config conga.ConfigFile `multi:"true"`
	loaded []string
}

func (c *configTargetLoadedCLI) Run(_ context.Context, session *conga.Session) error {
	c.loaded = session.LoadedConfigFiles()

	return nil
}

type configTargetFlagCase struct {
	name    string
	args    []string
	message string
}

func runConfigTargetFlagCases[T any](t *testing.T, rows []configTargetFlagCase) {
	t.Helper()

	for _, testCase := range rows {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[T]().Args(testCase.args)

			err := app.Run()

			assert.EqualError(t, err, testCase.message)
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, []string(nil), errlines.Origins(err))
		})
	}
}

func TestConfigTargets_Flag(t *testing.T) {
	t.Parallel()

	runConfigTargetFlagCases[configTargetSingleCLI](t, []configTargetFlagCase{
		{"single empty equals", []string{"--config-file="}, "empty value for flag --config-file"},
		{"single blank", []string{"--config-file", " "}, "empty value for flag --config-file"},
	})
	runConfigTargetFlagCases[configTargetMultiCLI](t, []configTargetFlagCase{
		{"multi empty equals", []string{"--config-file="}, "empty value for flag --config-file"},
		{"multi blank", []string{"--config-file", " "}, "empty value for flag --config-file"},
		{"multi repeated with an empty value", []string{"--config-file", "good.json", "--config-file", ""}, "empty value for flag --config-file"},
		{"multi trailing comma", []string{"--config-file", "a,"}, `empty item in "a," for flag --config-file`},
		{"multi middle", []string{"--config-file", "a,,b"}, `empty item in "a,,b" for flag --config-file`},
		{"multi leading", []string{"--config-file", ",a"}, `empty item in ",a" for flag --config-file`},
		{"multi lone comma", []string{"--config-file", ","}, `empty item in "," for flag --config-file`},
		{"multi reports the first bad value", []string{"--config-file", "a,", "--config-file", ""}, `empty item in "a," for flag --config-file`},
	})
	runConfigTargetFlagCases[configTargetMultiNoSepCLI](t, []configTargetFlagCase{
		{"multi sep none blank", []string{"--config-file", " "}, "empty value for flag --config-file"},
	})

	t.Run("sep empty keeps one literal path", func(t *testing.T) {
		t.Parallel()

		app := conga.New[configTargetMultiBlankSepCLI]().
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", "a,"})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `config file "a," does not exist`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("single value keeps a comma in the path", func(t *testing.T) {
		t.Parallel()

		app := conga.New[configTargetSingleCLI]().
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", "a,"})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `config file "a," does not exist`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})
}

func TestConfig_SignalAndLocaleBounds(t *testing.T) {
	t.Parallel()

	type boundsCLI struct {
		noopRunner

		Sig    conga.OptionalFlag[system.Signal] `name:"sig"`
		Locale conga.OptionalFlag[system.Locale] `name:"locale"`
	}

	runBounds := func(t *testing.T, content string) (*boundsCLI, string, error) {
		t.Helper()

		cfgPath := filepath.Join(t.TempDir(), "shop.toml")
		assert.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))

		cli := new(boundsCLI)
		app := conga.New(cli).
			Name("shop").
			RegisterDecoder(".toml", toml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})

		return cli, cfgPath, app.Run()
	}

	t.Run("toml signal in range binds", func(t *testing.T) {
		t.Parallel()

		cli, _, err := runBounds(t, "sig = \"15\"\n")

		assert.NoError(t, err)
		assert.Equal(t, system.Signal("15"), cli.Sig.Get())
		assert.Equal(t, conga.SourceConfig, cli.Sig.Source())
	})

	t.Run("toml signal out of range fails", func(t *testing.T) {
		t.Parallel()

		_, cfgPath, err := runBounds(t, "sig = \"99\"\n")

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid signal "99" for flag --sig`, err.Error())
		assert.Equal(t, fmt.Sprintf("must be between 1 and %d", signals.Max()), errlines.Note(err))
		assert.Equal(t, []string{fmt.Sprintf("config key %q in config file %s", "sig", `"`+cfgPath+`"`)}, errlines.Origins(err))
	})

	for _, value := range []string{"5", "true"} {
		t.Run("toml invalid locale "+value, func(t *testing.T) {
			t.Parallel()

			_, cfgPath, err := runBounds(t, "locale = \""+value+"\"\n")

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `invalid locale "`+value+`" for flag --locale`, err.Error())
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, []string{fmt.Sprintf("config key %q in config file %s", "locale", `"`+cfgPath+`"`)}, errlines.Origins(err))
		})
	}
}
