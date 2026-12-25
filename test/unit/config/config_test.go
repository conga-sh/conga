package config_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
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
)

var (
	// Cascading tier payloads: the same server key set split across system,
	// user, and local files.
	//go:embed testdata/fixtures/cascade_local.toml
	fixtureCascadeLocal []byte

	//go:embed testdata/fixtures/cascade_sys.toml
	fixtureCascadeSys []byte

	//go:embed testdata/fixtures/cascade_user.toml
	fixtureCascadeUser []byte

	// The same server payload in four encodings; the decoder matrix asserts
	// each decoder yields identical bindings.
	//go:embed testdata/fixtures/decoder.hcl
	fixtureDecoderHCL []byte

	//go:embed testdata/fixtures/decoder.json
	fixtureDecoderJSON []byte

	//go:embed testdata/fixtures/decoder.toml
	fixtureDecoderTOML []byte

	//go:embed testdata/fixtures/decoder.yaml
	fixtureDecoderYAML []byte

	//go:embed testdata/fixtures/excluded_field.toml
	fixtureExcludedField []byte

	// Cascading map payloads: the tags map split across system, user, and
	// local tiers, plus the subcommand-scoped tier pair.
	//go:embed testdata/fixtures/map_cascade_local.toml
	fixtureMapCascadeLocal []byte

	//go:embed testdata/fixtures/map_cascade_sub_local.toml
	fixtureMapCascadeSubLocal []byte

	//go:embed testdata/fixtures/map_cascade_sub_sys.toml
	fixtureMapCascadeSubSys []byte

	//go:embed testdata/fixtures/map_cascade_sys.toml
	fixtureMapCascadeSys []byte

	//go:embed testdata/fixtures/map_cascade_user.toml
	fixtureMapCascadeUser []byte

	// Multi-flag first-hit payloads for the lower- and higher-precedence tiers.
	//go:embed testdata/fixtures/multi_flag_first.toml
	fixtureMultiFlagFirst []byte

	//go:embed testdata/fixtures/multi_flag_second.toml
	fixtureMultiFlagSecond []byte

	// The same key set in four encodings; native map binding must agree
	// across all decoders.
	//go:embed testdata/fixtures/native_map.hcl
	fixtureNativeMapHCL []byte

	//go:embed testdata/fixtures/native_map.json
	fixtureNativeMapJSON []byte

	//go:embed testdata/fixtures/native_map.toml
	fixtureNativeMapTOML []byte

	//go:embed testdata/fixtures/native_map.yaml
	fixtureNativeMapYAML []byte

	//go:embed testdata/fixtures/nested_namespace_map.yaml
	fixtureNestedNamespaceMap []byte

	//go:embed testdata/fixtures/nested_native_map.toml
	fixtureNestedNativeMap []byte

	//go:embed testdata/fixtures/nested_subcommands.toml
	fixtureNestedSubcommands []byte

	//go:embed testdata/fixtures/preparsed.toml
	fixturePreparsed []byte

	// Cascading tier payloads shared by the multi-flag tier tests.
	//go:embed testdata/fixtures/tier_local.toml
	fixtureTierLocal []byte

	//go:embed testdata/fixtures/tier_sys.toml
	fixtureTierSys []byte

	//go:embed testdata/fixtures/unknown_field.toml
	fixtureUnknownKey []byte
)

type MultiFormatServerCLI struct {
	ConfigFile  conga.ConfigFile                  `multi:"true"`
	Port        conga.OptionalFlag[int]           `default:"8080"      help:"Server port"  name:"port"`
	Host        conga.OptionalFlag[string]        `default:"0.0.0.0"   help:"Host bind"    name:"host"`
	ClusterName conga.OptionalFlag[string]        `help:"Cluster name" name:"cluster-name"`
	Timeout     conga.OptionalFlag[time.Duration] `default:"5s"        help:"Timeout"      name:"timeout"`
	Debug       conga.OptionalFlag[bool]          `help:"Debug mode"   name:"debug"`
	SecretToken conga.OptionalFlag[string]        `config:"api_secret" help:"Secret token" name:"token"`
	InternalKey conga.OptionalFlag[string]        `config:"-"          help:"CLI only"     name:"internal-key"`
}

func (m *MultiFormatServerCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

// Subcommands hierarchy for testing nested config tables.
type HierarchicalRootCLI struct {
	Verbose conga.OptionalFlag[bool]        `help:"Global verbose"     short:"v"`
	Cluster conga.Command[ClusterConfigCmd] `summary:"Cluster command"`
}

type ClusterConfigCmd struct {
	Region conga.OptionalFlag[string]   `default:"us-east-1"    help:"Region"`
	Node   conga.Command[NodeConfigCmd] `summary:"Node command"`
}

type NodeConfigCmd struct {
	Zone  conga.OptionalFlag[string] `help:"Zone"`
	Count conga.OptionalFlag[int]    `default:"1" help:"Count"`
}

func (n *NodeConfigCmd) Run(_ context.Context, _ *conga.Session) error { return nil }

type MultiConfigFileTestCLI struct {
	Configs conga.ConfigFile           `multi:"true"        short:"c"`
	Port    conga.OptionalFlag[int]    `default:"8080"`
	Host    conga.OptionalFlag[string] `default:"localhost"`
	Env     conga.OptionalFlag[string] `default:"dev"`
	Loaded  []string
}

func (m *MultiConfigFileTestCLI) Run(_ context.Context, session *conga.Session) error {
	m.Loaded = session.LoadedConfigFiles()

	return nil
}

func TestConfig_UnregisteredDecoderRejection(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.customext")
	err := os.WriteFile(cfgPath, []byte("port = 9000\n"), 0o600)
	assert.NoError(t, err)

	app := conga.New[MultiFormatServerCLI]().
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, fmt.Sprintf("unsupported config file format \".customext\" for %q", cfgPath), err.Error())
}

func TestConfig_JSONDecoder(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	err := os.WriteFile(cfgPath, fixtureDecoderJSON, 0o600)
	assert.NoError(t, err)

	cli := new(MultiFormatServerCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 9001, cli.Port.Get())
	assert.Equal(t, "127.0.0.1", cli.Host.Get())
	assert.Equal(t, "prod-east", cli.ClusterName.Get())
	assert.Equal(t, 15*time.Second, cli.Timeout.Get())
	assert.True(t, cli.Debug.Get())
	assert.Equal(t, "tok_json_123", cli.SecretToken.Get())
	assert.Equal(t, conga.SourceConfig, cli.Port.Source())
}

func TestConfig_TOMLDecoder(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	err := os.WriteFile(cfgPath, fixtureDecoderTOML, 0o600)
	assert.NoError(t, err)

	cli := new(MultiFormatServerCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 9002, cli.Port.Get())
	assert.Equal(t, "10.0.0.1", cli.Host.Get())
	assert.Equal(t, "prod-west", cli.ClusterName.Get())
	assert.Equal(t, 30*time.Second, cli.Timeout.Get())
	assert.True(t, cli.Debug.Get())
	assert.Equal(t, "tok_toml_123", cli.SecretToken.Get())
	assert.Equal(t, conga.SourceConfig, cli.ClusterName.Source())
}

func TestConfig_YAMLDecoder(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	err := os.WriteFile(cfgPath, fixtureDecoderYAML, 0o600)
	assert.NoError(t, err)

	cli := new(MultiFormatServerCLI)
	app := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 9003, cli.Port.Get())
	assert.Equal(t, "192.168.1.1", cli.Host.Get())
	assert.Equal(t, "prod-central", cli.ClusterName.Get())
	assert.Equal(t, 45*time.Second, cli.Timeout.Get())
	assert.True(t, cli.Debug.Get())
	assert.Equal(t, "tok_yaml_123", cli.SecretToken.Get())
	assert.Equal(t, conga.SourceConfig, cli.Port.Source())
}

func TestConfig_HCLDecoder(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.hcl")
	err := os.WriteFile(cfgPath, fixtureDecoderHCL, 0o600)
	assert.NoError(t, err)

	cli := new(MultiFormatServerCLI)
	app := conga.New(cli).
		RegisterDecoder(".hcl", hcl.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 9004, cli.Port.Get())
	assert.Equal(t, "127.0.0.2", cli.Host.Get())
	assert.Equal(t, "prod-hcl", cli.ClusterName.Get())
	assert.Equal(t, time.Minute, cli.Timeout.Get())
	assert.True(t, cli.Debug.Get())
	assert.Equal(t, "tok_hcl_123", cli.SecretToken.Get())
	assert.Equal(t, conga.SourceConfig, cli.Host.Source())
}

func TestConfig_StrictUnknownKeyRejection(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	err := os.WriteFile(cfgPath, fixtureUnknownKey, 0o600)
	assert.NoError(t, err)

	app := conga.New[MultiFormatServerCLI]().
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown key "clstr_name" in command "app"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q", cfgPath)}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `did you mean "cluster-name"?`, errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestConfig_ExcludedFieldRejection(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	err := os.WriteFile(cfgPath, fixtureExcludedField, 0o600)
	assert.NoError(t, err)

	app := conga.New[MultiFormatServerCLI]().
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "unknown key \"internal_key\" in command \"app\"", err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q", cfgPath)}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestConfig_NestedSubcommandTables(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	err := os.WriteFile(cfgPath, fixtureNestedSubcommands, 0o600)
	assert.NoError(t, err)

	cli := new(HierarchicalRootCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{"cluster", "node"})

	err = app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Verbose.Get())
	assert.Equal(t, "eu-west-1", cli.Cluster.Get().Region.Get())
	assert.Equal(t, "eu-west-1a", cli.Cluster.Get().Node.Get().Zone.Get())
	assert.Equal(t, 5, cli.Cluster.Get().Node.Get().Count.Get())
	assert.Equal(t, conga.SourceConfig, cli.Cluster.Get().Node.Get().Zone.Source())
}

func TestConfig_PreParsedFlag(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "dynamic.toml")
	err := os.WriteFile(cfgPath, fixturePreparsed, 0o600)
	assert.NoError(t, err)

	cli := new(MultiFormatServerCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		Args([]string{"--config-file", cfgPath, "--debug"})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 7777, cli.Port.Get())
	assert.Equal(t, "10.10.10.10", cli.Host.Get())
	assert.True(t, cli.Debug.Get())
	assert.Equal(t, conga.SourceConfig, cli.Port.Source())
	assert.Equal(t, conga.SourceCLI, cli.Debug.Source())
}

// TestConfig_MultiFlagTierFirstHitWithoutCascading pins the de-entanglement of
// flag arity and tier mode: a multi:"true" config-file flag falls back to the
// first existing tier file unless Cascading() is declared; arity never
// implies merge mode.
func TestConfig_MultiFlagTierFirstHitWithoutCascading(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	firstCfg := filepath.Join(tmpDir, "first.toml")
	secondCfg := filepath.Join(tmpDir, "second.toml")

	err := os.WriteFile(firstCfg, fixtureMultiFlagFirst, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(secondCfg, fixtureMultiFlagSecond, 0o600)
	assert.NoError(t, err)

	type MultiTierCLI struct {
		noopRunner

		Config conga.ConfigFile        `multi:"true"   short:"c"`
		Port   conga.OptionalFlag[int] `default:"8080"`
	}

	cli := new(MultiTierCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigPaths(firstCfg, secondCfg)).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 7000, cli.Port.Get())
	assert.Equal(t, []string{firstCfg}, cli.Config.Paths())
	assert.Equal(t, firstCfg, cli.Config.Path())
}

// TestConfig_MultiFlagTierCascadingMerge pins that ConfigCascading() merges every
// existing tier file into the multi flag in load order (lowest precedence
// first), and that Paths() reports exactly the loaded files. The tier list is
// precedence-ordered highest first, matching first-hit mode.
func TestConfig_MultiFlagTierCascadingMerge(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	sysCfg := filepath.Join(tmpDir, "sys.toml")
	localCfg := filepath.Join(tmpDir, "local.toml")

	err := os.WriteFile(sysCfg, fixtureTierSys, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(localCfg, fixtureTierLocal, 0o600)
	assert.NoError(t, err)

	type MultiCascadeCLI struct {
		noopRunner

		Config conga.ConfigFile        `multi:"true"   short:"c"`
		Port   conga.OptionalFlag[int] `default:"8080"`
		Host   conga.OptionalFlag[string]
	}

	cli := new(MultiCascadeCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigPaths(localCfg, sysCfg), conga.ConfigCascading()).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 8001, cli.Port.Get())
	assert.Equal(t, "sys-host", cli.Host.Get())
	assert.Equal(t, []string{sysCfg, localCfg}, cli.Config.Paths())
	assert.Equal(t, localCfg, cli.Config.Path())
}

// TestConfig_CascadingScalarSourceDetailNamesFile pins that a config-sourced
// scalar records the contributing file as its source detail: the nearest file
// for a key set by several files, and the lower file for a key it alone sets.
func TestConfig_CascadingScalarSourceDetailNamesFile(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	sysCfg := filepath.Join(tmpDir, "sys.toml")
	localCfg := filepath.Join(tmpDir, "local.toml")

	err := os.WriteFile(sysCfg, fixtureTierSys, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(localCfg, fixtureTierLocal, 0o600)
	assert.NoError(t, err)

	type ScalarSourceDetailCLI struct {
		noopRunner

		Config conga.ConfigFile        `multi:"true"`
		Port   conga.OptionalFlag[int] `default:"8080"`
		Host   conga.OptionalFlag[string]
	}

	cli := new(ScalarSourceDetailCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigPaths(localCfg, sysCfg), conga.ConfigCascading()).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, conga.SourceConfig, cli.Port.Source())
	assert.Equal(t, localCfg, cli.Port.SourceDetail())
	assert.Equal(t, conga.SourceConfig, cli.Host.Source())
	assert.Equal(t, sysCfg, cli.Host.SourceDetail())
}

// TestConfigOptions_MultipleCalls_AccumulateSlots verifies that separate
// app.ConfigOptions calls accumulate independent option slots instead of
// replacing the settings declared by earlier calls.
func TestConfigOptions_MultipleCalls_AccumulateSlots(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	sysCfg := filepath.Join(tmpDir, "sys.toml")
	localCfg := filepath.Join(tmpDir, "local.toml")

	err := os.WriteFile(sysCfg, fixtureTierSys, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(localCfg, fixtureTierLocal, 0o600)
	assert.NoError(t, err)

	type SplitOptionsCLI struct {
		noopRunner

		Config conga.ConfigFile        `multi:"true"   short:"c"`
		Port   conga.OptionalFlag[int] `default:"8080"`
		Host   conga.OptionalFlag[string]
	}

	cli := new(SplitOptionsCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigPaths(localCfg, sysCfg)).
		ConfigOptions(conga.ConfigCascading()).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 8001, cli.Port.Get())
	assert.Equal(t, "sys-host", cli.Host.Get())
	assert.Equal(t, []string{sysCfg, localCfg}, cli.Config.Paths())
}

func TestConfig_SearchPathsSingleFile(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	file1 := filepath.Join(tmpDir, "missing.toml")
	file2 := filepath.Join(tmpDir, "found.toml")
	file3 := filepath.Join(tmpDir, "later.toml")

	err := os.WriteFile(file2, []byte("port = 5555\n"), 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(file3, []byte("port = 6666\n"), 0o600)
	assert.NoError(t, err)

	cli := new(MultiFormatServerCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigPaths(file1, file2, file3)).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 5555, cli.Port.Get())
	assert.Equal(t, conga.SourceConfig, cli.Port.Source())
}

func TestConfig_CascadingResolution(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	sysCfg := filepath.Join(tmpDir, "sys.toml")
	userCfg := filepath.Join(tmpDir, "user.toml")
	localCfg := filepath.Join(tmpDir, "local.toml")

	// System defaults
	err := os.WriteFile(sysCfg, fixtureCascadeSys, 0o600)
	assert.NoError(t, err)

	// User overrides
	err = os.WriteFile(userCfg, fixtureCascadeUser, 0o600)
	assert.NoError(t, err)

	// Local overrides
	err = os.WriteFile(localCfg, fixtureCascadeLocal, 0o600)
	assert.NoError(t, err)

	// Precedence order: local > user > sys
	cli := new(MultiFormatServerCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigPaths(localCfg, userCfg, sysCfg), conga.ConfigCascading()).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 9500, cli.Port.Get())              // from local.toml (highest precedence)
	assert.Equal(t, 20*time.Second, cli.Timeout.Get()) // from user.toml
	assert.Equal(t, "sys-host", cli.Host.Get())        // from sys.toml
}

// MapCascadeCLI exercises map and slice flags against cascading config files.
type MapCascadeCLI struct {
	noopRunner

	Config conga.ConfigFile                      `help:"Config file" multi:"true"`
	Tags   conga.OptionalFlag[map[string]string] `help:"Tags map"`
	Hosts  conga.OptionalFlag[[]string]          `help:"Host list"`
}

// TestConfig_CascadingMapKeyMerge pins that map flags merge key by key across
// cascading files: disjoint keys from every file survive, while scalar and
// slice flags keep nearest-file-wins semantics.
func TestConfig_CascadingMapKeyMerge(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	sysCfg := filepath.Join(tmpDir, "sys.toml")
	localCfg := filepath.Join(tmpDir, "local.toml")

	err := os.WriteFile(sysCfg, fixtureMapCascadeSys, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(localCfg, fixtureMapCascadeLocal, 0o600)
	assert.NoError(t, err)

	cli := new(MapCascadeCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigPaths(localCfg, sysCfg), conga.ConfigCascading()).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"base": "sys", "shared": "sys", "local": "local"}, cli.Tags.Get())
	assert.Equal(t, []string{"local-a"}, cli.Hosts.Get())
	assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
}

// TestConfig_CascadingMapSourceDetailListsFiles pins that a config-sourced map
// flag records every contributing file as its source detail, in configuration
// load order (lowest precedence first).
func TestConfig_CascadingMapSourceDetailListsFiles(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	sysCfg := filepath.Join(tmpDir, "sys.toml")
	localCfg := filepath.Join(tmpDir, "local.toml")

	err := os.WriteFile(sysCfg, fixtureMapCascadeSys, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(localCfg, fixtureMapCascadeLocal, 0o600)
	assert.NoError(t, err)

	cli := new(MapCascadeCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigPaths(localCfg, sysCfg), conga.ConfigCascading()).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
	assert.Equal(t, sysCfg+", "+localCfg, cli.Tags.SourceDetail())
}

// TestConfig_CascadingMapKeyNearestFileWins pins the per-key file-order rule
// across three cascading files: an overlapping key resolves to the nearest
// file and disjoint keys from lower files survive.
func TestConfig_CascadingMapKeyNearestFileWins(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	sysCfg := filepath.Join(tmpDir, "sys.toml")
	userCfg := filepath.Join(tmpDir, "user.toml")
	localCfg := filepath.Join(tmpDir, "local.toml")

	err := os.WriteFile(sysCfg, fixtureMapCascadeSys, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(userCfg, fixtureMapCascadeUser, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(localCfg, fixtureMapCascadeLocal, 0o600)
	assert.NoError(t, err)

	cli := new(MapCascadeCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigPaths(localCfg, userCfg, sysCfg), conga.ConfigCascading()).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"base": "sys", "shared": "user", "extra": "user", "local": "local"}, cli.Tags.Get())
	assert.Equal(t, []string{"local-a"}, cli.Hosts.Get())
}

// MapCascadeDeployCLI exercises a map flag declared on a subcommand against
// cascading config files nesting the section under the command path.
type MapCascadeDeployCLI struct {
	noopRunner

	Config conga.ConfigFile                `help:"Config file"       multi:"true"`
	Deploy conga.Command[MapCascadeDeploy] `summary:"Deploy command"`
}

type MapCascadeDeploy struct {
	Tags conga.OptionalFlag[map[string]string] `help:"Deploy tags"`
}

func (deploy *MapCascadeDeploy) Run(_ context.Context, _ *conga.Session) error { return nil }

// TestConfig_CascadingMapSubcommandKeyMerge pins that a subcommand-owned map
// flag merges key by key across cascading files addressing it under the
// command path.
func TestConfig_CascadingMapSubcommandKeyMerge(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	sysCfg := filepath.Join(tmpDir, "sys.toml")
	localCfg := filepath.Join(tmpDir, "local.toml")

	err := os.WriteFile(sysCfg, fixtureMapCascadeSubSys, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(localCfg, fixtureMapCascadeSubLocal, 0o600)
	assert.NoError(t, err)

	cli := new(MapCascadeDeployCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigPaths(localCfg, sysCfg), conga.ConfigCascading()).
		Args([]string{"deploy"})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"base": "sys", "shared": "sys", "local": "local"}, cli.Deploy.Get().Tags.Get())
}

// TestConfig_FirstHitMapKeepsFirstFileValue pins that without cascading a map
// flag takes its whole value from the first existing tier file.
func TestConfig_FirstHitMapKeepsFirstFileValue(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	sysCfg := filepath.Join(tmpDir, "sys.toml")
	localCfg := filepath.Join(tmpDir, "local.toml")

	err := os.WriteFile(sysCfg, fixtureMapCascadeSys, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(localCfg, fixtureMapCascadeLocal, 0o600)
	assert.NoError(t, err)

	cli := new(MapCascadeCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigPaths(localCfg, sysCfg)).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"local": "local"}, cli.Tags.Get())
	assert.Equal(t, []string{"local-a"}, cli.Hosts.Get())
	assert.Equal(t, []string{localCfg}, cli.Config.Paths())
}

// NamespacedMapCLI exercises a map flag addressed through a dotted config
// namespace alongside a scalar sibling.
type NamespacedMapCLI struct {
	noopRunner

	Config   conga.ConfigFile                      `help:"Config file"       multi:"true"`
	Insecure conga.OptionalFlag[bool]              `config:"remote.insecure" help:"Insecure mode"`
	Pairs    conga.OptionalFlag[map[string]string] `config:"remote.pairs"    help:"Remote pairs"`
}

// TestConfig_NamespacedMapFlagBinding pins that a map flag behind a dotted
// config namespace binds its nested section, alongside the scalar sibling in
// the same namespace.
func TestConfig_NamespacedMapFlagBinding(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "remote.yaml")
	err := os.WriteFile(cfgPath, fixtureNestedNamespaceMap, 0o600)
	assert.NoError(t, err)

	cli := new(NamespacedMapCLI)
	app := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Insecure.Get())
	assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.Pairs.Get())
	assert.Equal(t, conga.SourceConfig, cli.Pairs.Source())
}

// TestConfig_NamespacedMapFlagCascadingMerge pins that a dotted-namespace map
// flag merges key by key across cascading files.
func TestConfig_NamespacedMapFlagCascadingMerge(t *testing.T) {
	t.Parallel()

	sysCfg := filepath.Join(t.TempDir(), "remote.yaml")
	err := os.WriteFile(sysCfg, fixtureNestedNamespaceMap, 0o600)
	assert.NoError(t, err)

	localCfg := writeConfigFile(t, `{"remote": {"pairs": {"c": "3"}}}`)

	cli := new(NamespacedMapCLI)
	app := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(localCfg, sysCfg), conga.ConfigCascading()).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"a": "1", "b": "2", "c": "3"}, cli.Pairs.Get())
}

func TestConfigFiles_MultiFlag(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	basePath := filepath.Join(tmpDir, "base.json")
	err := os.WriteFile(basePath, []byte(`{"port": 9000, "host": "0.0.0.0", "env": "staging"}`), 0o600)
	assert.NoError(t, err)

	overridePath := filepath.Join(tmpDir, "override.json")
	err = os.WriteFile(overridePath, []byte(`{"port": 9999, "env": "prod"}`), 0o600)
	assert.NoError(t, err)

	cli := new(MultiConfigFileTestCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		Args([]string{"-c", basePath, "-c", overridePath})

	err = app.Run()

	assert.NoError(t, err)
	assertx.Len(t, cli.Configs.Paths(), 2)
	assert.Equal(t, []string{basePath, overridePath}, cli.Configs.Paths())
	assert.Equal(t, 9999, cli.Port.Get())
	assert.Equal(t, "0.0.0.0", cli.Host.Get())
	assert.Equal(t, "prod", cli.Env.Get())
}

func TestSession_LoadedConfigFiles(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	basePath := filepath.Join(tmpDir, "base.json")
	err := os.WriteFile(basePath, []byte(`{"port": 9000, "host": "0.0.0.0", "env": "staging"}`), 0o600)
	assert.NoError(t, err)

	overridePath := filepath.Join(tmpDir, "override.json")
	err = os.WriteFile(overridePath, []byte(`{"port": 9999, "env": "prod"}`), 0o600)
	assert.NoError(t, err)

	cli := new(MultiConfigFileTestCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		Args([]string{"-c", basePath, "-c", overridePath})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{basePath, overridePath}, cli.Loaded)
}

type NamespacedFlagAliasCLI struct {
	ConfigFile conga.ConfigFile        `short:"c"`
	Port       conga.OptionalFlag[int] `aliases:"listen-port" config:"network.port" short:"p"`
}

func (n *NamespacedFlagAliasCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

// An explicit config tag replaces the flag's name and aliases as config keys,
// so an alias inside the tag's section is an unknown key.
func TestConfig_NamespacedFlagAliasRejected(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "app.json")
	err := os.WriteFile(cfgPath, []byte(`{"network": {"listen-port": 8888}}`), 0o600)
	assert.NoError(t, err)

	cli := new(NamespacedFlagAliasCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown key "listen-port" in namespace "network"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 14", cfgPath)}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
	assert.False(t, cli.Port.IsSet())
}

// A section written for a scalar flag inside a namespace is reported the same
// way as one at the command level: the flag takes one value, and the map is
// on the note.
func TestConfig_NamespacedScalarFlagSectionRejected(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "app.json")
	err := os.WriteFile(cfgPath, []byte(`{"network": {"port": {"http": 8888}}}`), 0o600)
	assert.NoError(t, err)

	cli := new(NamespacedFlagAliasCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid integer value for flag --port`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config key "network.port" in config file %q, line 1, column 22`, cfgPath)}, errlines.Origins(err))
	assert.Equal(t, "got a map", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
	assert.False(t, cli.Port.IsSet())
}

type OtherSpellingCLI struct {
	noopRunner

	DryRun conga.OptionalFlag[bool]
}

// A key has one spelling. A file with several other spellings of it reports
// the first one it declares on every run instead of resolving in map order.
func TestConfig_OtherSpellingRejectedDeterministically(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFile(t, `{"dry-run": true, "dry_run": false, "dryRun": true}`)

	for range 20 {
		cli := new(OtherSpellingCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown key "dry_run" in command "app"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 19", cfgPath)}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `did you mean "dry-run"?`, errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.False(t, cli.DryRun.IsSet())
	}
}

func TestConfigFiles_CommaSeparated(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	basePath := filepath.Join(tmpDir, "base.json")
	err := os.WriteFile(basePath, []byte(`{"port": 9000, "host": "0.0.0.0"}`), 0o600)
	assert.NoError(t, err)

	overridePath := filepath.Join(tmpDir, "override.json")
	err = os.WriteFile(overridePath, []byte(`{"port": 7777}`), 0o600)
	assert.NoError(t, err)

	cli := new(MultiConfigFileTestCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		Args([]string{"-c", basePath + "," + overridePath})

	err = app.Run()

	assert.NoError(t, err)
	assertx.Len(t, cli.Configs.Paths(), 2)
	assert.Equal(t, []string{basePath, overridePath}, cli.Configs.Paths())
	assert.Equal(t, 7777, cli.Port.Get())
	assert.Equal(t, "0.0.0.0", cli.Host.Get())
}

func TestConfig_DirectorySearchPaths(t *testing.T) {
	t.Parallel()

	localDir := t.TempDir()
	userDir := t.TempDir()

	err := os.WriteFile(filepath.Join(userDir, "server.json"), []byte(`{"port": 8500, "host": "user-host", "timeout": "10s"}`), 0o600)
	assert.NoError(t, err)

	err = os.WriteFile(filepath.Join(localDir, "server.toml"), []byte("port = 9500\n"), 0o600)
	assert.NoError(t, err)

	cli := new(MultiFormatServerCLI)
	app := conga.New(cli).
		Name("server").
		RegisterDecoder(".toml", toml.Decode).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(localDir, userDir), conga.ConfigCascading()).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 9500, cli.Port.Get())
	assert.Equal(t, "user-host", cli.Host.Get())
	assert.Equal(t, 10*time.Second, cli.Timeout.Get())
}

func TestConfig_StemSearchPaths(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	localStem := filepath.Join(tmpDir, "local")
	userStem := filepath.Join(tmpDir, "user")

	err := os.WriteFile(userStem+".json", []byte(`{"port": 8500, "host": "user-host"}`), 0o600)
	assert.NoError(t, err)

	err = os.WriteFile(localStem+".toml", []byte("port = 9500\n"), 0o600)
	assert.NoError(t, err)

	cli := new(MultiFormatServerCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(localStem, userStem), conga.ConfigCascading()).
		Args([]string{})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 9500, cli.Port.Get())
	assert.Equal(t, "user-host", cli.Host.Get())
}

func TestConfig_MultiFormatConflict_Directory(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	err := os.WriteFile(filepath.Join(tmpDir, "server.toml"), []byte("port = 9500\n"), 0o600)
	assert.NoError(t, err)

	err = os.WriteFile(filepath.Join(tmpDir, "server.json"), []byte(`{"port": 8500}`), 0o600)
	assert.NoError(t, err)

	app := conga.New[MultiFormatServerCLI]().
		Name("server").
		RegisterDecoder(".toml", toml.Decode).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(tmpDir), conga.ConfigCascading()).
		Args([]string{})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, fmt.Sprintf("multiple conflicting config files found in directory %q: server.json, server.toml", tmpDir), err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestConfig_MultiFormatConflict_Stem(t *testing.T) {
	t.Parallel()

	cfgStem := filepath.Join(t.TempDir(), "config")

	err := os.WriteFile(cfgStem+".toml", []byte("port = 9500\n"), 0o600)
	assert.NoError(t, err)

	err = os.WriteFile(cfgStem+".hcl", []byte("port = 8500\n"), 0o600)
	assert.NoError(t, err)

	app := conga.New[MultiFormatServerCLI]().
		RegisterDecoder(".toml", toml.Decode).
		RegisterDecoder(".hcl", hcl.Decode).
		ConfigOptions(conga.ConfigPaths(cfgStem)).
		Args([]string{})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, fmt.Sprintf("multiple conflicting config files found for stem %q: config.hcl, config.toml", cfgStem), err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

type NativeMapCLI struct {
	Env conga.Command[NativeMapEnvCmd] `summary:"Environment config"`
}

type NativeMapEnvCmd struct {
	Vars   conga.OptionalFlag[map[string]string] `help:"Environment variables"`
	Labels conga.OptionalFlag[map[string]string] `help:"Resource labels"`
}

func (n *NativeMapEnvCmd) Run(_ context.Context, _ *conga.Session) error { return nil }

func TestConfig_NativeMap_TOML(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	err := os.WriteFile(cfgPath, fixtureNativeMapTOML, 0o600)
	assert.NoError(t, err)

	cli := new(NativeMapCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{"env"})

	err = app.Run()

	assert.NoError(t, err)

	vars := cli.Env.Get().Vars.Get()
	assert.Equal(t, "debug", vars["LOG_LEVEL"])
	assert.Equal(t, "production", vars["APP_ENV"])

	labels := cli.Env.Get().Labels.Get()
	assert.Equal(t, "frontend", labels["tier"])
	assert.Equal(t, "platform", labels["team"])
}

func TestConfig_NativeMap_YAML(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	err := os.WriteFile(cfgPath, fixtureNativeMapYAML, 0o600)
	assert.NoError(t, err)

	cli := new(NativeMapCLI)
	app := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{"env"})

	err = app.Run()

	assert.NoError(t, err)

	vars := cli.Env.Get().Vars.Get()
	assert.Equal(t, "debug", vars["LOG_LEVEL"])
	assert.Equal(t, "production", vars["APP_ENV"])

	labels := cli.Env.Get().Labels.Get()
	assert.Equal(t, "frontend", labels["tier"])
	assert.Equal(t, "platform", labels["team"])
}

func TestConfig_NativeMap_JSON(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	err := os.WriteFile(cfgPath, fixtureNativeMapJSON, 0o600)
	assert.NoError(t, err)

	cli := new(NativeMapCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{"env"})

	err = app.Run()

	assert.NoError(t, err)

	vars := cli.Env.Get().Vars.Get()
	assert.Equal(t, "debug", vars["LOG_LEVEL"])
	assert.Equal(t, "production", vars["APP_ENV"])

	labels := cli.Env.Get().Labels.Get()
	assert.Equal(t, "frontend", labels["tier"])
	assert.Equal(t, "platform", labels["team"])
}

func TestConfig_NativeMap_HCL(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.hcl")
	err := os.WriteFile(cfgPath, fixtureNativeMapHCL, 0o600)
	assert.NoError(t, err)

	cli := new(NativeMapCLI)
	app := conga.New(cli).
		RegisterDecoder(".hcl", hcl.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{"env"})

	err = app.Run()

	assert.NoError(t, err)

	vars := cli.Env.Get().Vars.Get()
	assert.Equal(t, "debug", vars["LOG_LEVEL"])
	assert.Equal(t, "production", vars["APP_ENV"])

	labels := cli.Env.Get().Labels.Get()
	assert.Equal(t, "frontend", labels["tier"])
	assert.Equal(t, "platform", labels["team"])
}

type NestedNativeMapCLI struct {
	Server conga.Command[NestedNativeMapServerCmd] `summary:"Server config"`
	Env    conga.Command[NestedNativeMapEnvCmd]    `summary:"Environment config"`
}

type NestedNativeMapServerCmd struct {
	Port conga.OptionalFlag[int]    `default:"8080"      help:"Server port"`
	Host conga.OptionalFlag[string] `default:"localhost" help:"Server host"`
}

type NestedNativeMapEnvCmd struct {
	Vars   conga.OptionalFlag[map[string]string] `help:"Environment variables"`
	Labels conga.OptionalFlag[map[string]string] `help:"Resource labels"`
}

func (n *NestedNativeMapEnvCmd) Run(_ context.Context, _ *conga.Session) error { return nil }

func TestConfig_NestedNativeMap_TOML(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	err := os.WriteFile(cfgPath, fixtureNestedNativeMap, 0o600)
	assert.NoError(t, err)

	cli := new(NestedNativeMapCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{"env"})

	err = app.Run()

	assert.NoError(t, err)

	vars := cli.Env.Get().Vars.Get()
	assert.Equal(t, "true", vars["DEBUG"])
	assert.Equal(t, "test", vars["MODE"])

	labels := cli.Env.Get().Labels.Get()
	assert.Equal(t, "test", labels["env"])
	assert.Equal(t, "1.0", labels["version"])
}

func TestConfig_FileSizeLimitExceeded(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "large.json")

	f, err := os.Create(cfgPath)
	assert.NoError(t, err)
	err = f.Truncate(16*1024*1024 + 1)
	assert.NoError(t, err)
	err = f.Close()
	assert.NoError(t, err)

	type SimpleConfigCLI struct {
		Host conga.OptionalFlag[string] `default:"localhost" help:"Host"`
	}

	app := conga.New[SimpleConfigCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, fmt.Sprintf(`cannot read config file %q: file size limit exceeded: file size 16777217 bytes exceeds maximum limit of 16777216 bytes`, cfgPath), err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestConfig_MultipleEnvVarsForConfigFile(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	err := os.WriteFile(cfgPath, []byte(`{"host":"remote"}`), 0o600)
	assert.NoError(t, err)

	type MultiEnvConfigCLI struct {
		noopRunner

		Config conga.ConfigFile           `env:"CONGA_TEST_PRIMARY_CFG,CONGA_TEST_FALLBACK_CFG" name:"config"`
		Host   conga.OptionalFlag[string] `name:"host"`
	}

	t.Setenv("CONGA_TEST_PRIMARY_CFG", "")
	t.Setenv("CONGA_TEST_FALLBACK_CFG", cfgPath)

	cli := new(MultiEnvConfigCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		Args([]string{})

	err = app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "remote", cli.Host.Get())
	assert.Equal(t, conga.SourceEnv, cli.Config.Source())
}

func TestConfig_NestedSubcommandPrefixing(t *testing.T) {
	t.Parallel()

	type NodeCLI struct {
		noopRunner

		Zone conga.OptionalFlag[string] `config:"zone" name:"zone"`
	}

	type ClusterCLI struct {
		noopRunner

		Node conga.Command[NodeCLI] `name:"node"`
	}

	type RootCLI struct {
		noopRunner

		Cluster conga.Command[ClusterCLI] `name:"cluster"`
	}

	t.Run("resolves hierarchical config key for deep subcommand", func(t *testing.T) {
		t.Parallel()

		cli := new(RootCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"cluster": {"node": {"zone": "us-east-1"}}}`))).
			Args([]string{"cluster", "node"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		nodeCmd := cli.Cluster.Get().Node.Get()
		assert.Equal(t, "us-east-1", nodeCmd.Zone.Get())
		assert.Equal(t, conga.SourceConfig, nodeCmd.Zone.Source())
	})

	t.Run("subcommand flag with explicit already-namespaced config tag does not double prefix", func(t *testing.T) {
		t.Parallel()

		type ServerCLI struct {
			noopRunner

			Port conga.OptionalFlag[int] `config:"server.port" name:"port"`
		}

		type AppCLI struct {
			noopRunner

			Server conga.Command[ServerCLI] `name:"server"`
		}

		cli := new(AppCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"server": {"port": "9999"}}`))).
			Args([]string{"server"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		serverCmd := cli.Server.Get()
		assert.Equal(t, 9999, serverCmd.Port.Get())
		assert.Equal(t, conga.SourceConfig, serverCmd.Port.Source())
	})
}

func TestConfig_DefaultXDGTierLoadsConfig(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	appDir := filepath.Join(tmpDir, "xdg-server")
	err := os.MkdirAll(appDir, 0o700)
	assert.NoError(t, err)

	configPath := filepath.Join(appDir, "config.toml")
	err = os.WriteFile(configPath, []byte("port = 4444\n"), 0o600)
	assert.NoError(t, err)

	cli := new(MultiFormatServerCLI)
	app := conga.New(cli).
		Name("xdg-server").
		RegisterDecoder(".toml", toml.Decode).
		Args([]string{})

	err = app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, 4444, cli.Port.Get())
	assert.Equal(t, conga.SourceConfig, cli.Port.Source())
	assert.Equal(t, configPath, cli.ConfigFile.Path())
	assert.Equal(t, conga.SourceConfig, cli.ConfigFile.Source())
}

func TestConfig_DefaultXDGTierAppNamedFile(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	appDir := filepath.Join(tmpDir, "xdg-server")
	err := os.MkdirAll(appDir, 0o700)
	assert.NoError(t, err)

	namedPath := filepath.Join(appDir, "xdg-server.toml")
	err = os.WriteFile(namedPath, []byte("port = 5555\n"), 0o600)
	assert.NoError(t, err)

	cli := new(MultiFormatServerCLI)
	app := conga.New(cli).
		Name("xdg-server").
		RegisterDecoder(".toml", toml.Decode).
		Args([]string{})

	err = app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, 5555, cli.Port.Get())
	assert.Equal(t, namedPath, cli.ConfigFile.Path())
}

func TestConfig_AuthorSearchPathsReplaceDefaultXDGTier(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	appDir := filepath.Join(tmpDir, "xdg-server")
	err := os.MkdirAll(appDir, 0o700)
	assert.NoError(t, err)

	configPath := filepath.Join(appDir, "config.toml")
	err = os.WriteFile(configPath, []byte("port = 4444\n"), 0o600)
	assert.NoError(t, err)

	missingPath := filepath.Join(tmpDir, "missing.toml")

	cli := new(MultiFormatServerCLI)
	app := conga.New(cli).
		Name("xdg-server").
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigPaths(missingPath)).
		Args([]string{})

	err = app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, 8080, cli.Port.Get())
	assert.Equal(t, conga.SourceDefault, cli.Port.Source())
	assert.Equal(t, "", cli.ConfigFile.Path())
}

func TestConfig_DefaultXDGTierInactiveWithoutDecoder(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	appDir := filepath.Join(tmpDir, "xdg-server")
	err := os.MkdirAll(appDir, 0o700)
	assert.NoError(t, err)

	configPath := filepath.Join(appDir, "config.toml")
	err = os.WriteFile(configPath, []byte("port = 4444\n"), 0o600)
	assert.NoError(t, err)

	cli := new(MultiFormatServerCLI)
	app := conga.New(cli).
		Name("xdg-server").
		Args([]string{})

	err = app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, 8080, cli.Port.Get())
	assert.Equal(t, conga.SourceDefault, cli.Port.Source())
	assert.Equal(t, "", cli.ConfigFile.Path())
}

func TestConfig_DefaultXDGTierMissingDirectoryIsSilent(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	cli := new(MultiFormatServerCLI)
	app := conga.New(cli).
		Name("xdg-server").
		RegisterDecoder(".toml", toml.Decode).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, 8080, cli.Port.Get())
	assert.Equal(t, conga.SourceDefault, cli.Port.Source())
	assert.Equal(t, "", cli.ConfigFile.Path())
}

func TestConfig_ConfigExplicit_ConflictWithPathsOrCascading_FailsSchema(t *testing.T) {
	t.Parallel()

	type SimpleCLI struct {
		noopRunner

		Port conga.OptionalFlag[int] `name:"port"`
	}

	t.Run("explicit combined with paths", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SimpleCLI]().
			ConfigOptions(conga.ConfigExplicit("app.json"), conga.ConfigPaths("search.json")).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "conga.ConfigExplicit() names a single configuration file and cannot be combined with conga.ConfigPaths() or conga.ConfigCascading()", err.Error())
	})

	t.Run("explicit combined with cascading", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SimpleCLI]().
			ConfigOptions(conga.ConfigExplicit("app.json"), conga.ConfigCascading()).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "conga.ConfigExplicit() names a single configuration file and cannot be combined with conga.ConfigPaths() or conga.ConfigCascading()", err.Error())
	})
}

type explicitPrecedenceCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile           `help:"Config file"`
	Host       conga.OptionalFlag[string] `name:"host"`
}

func TestConfig_ConfigExplicit_LoadsWithConfigSource(t *testing.T) {
	t.Parallel()

	explicitPath := writeConfigFile(t, `{"host": "explicit.example.com"}`)

	cli := new(explicitPrecedenceCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(explicitPath)).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "explicit.example.com", cli.Host.Get())
	assert.Equal(t, explicitPath, cli.ConfigFile.Path())
	assert.Equal(t, conga.SourceConfig, cli.ConfigFile.Source())
}

func TestConfig_ConfigExplicit_EnvVariableOutranksExplicit(t *testing.T) {
	explicitPath := writeConfigFile(t, `{"host": "explicit.example.com"}`)
	envPath := writeConfigFile(t, `{"host": "env.example.com"}`)
	t.Setenv("CONGA_TEST_EXPLICIT_CONFIG", envPath)

	cli := new(explicitPrecedenceCLI)
	app := conga.New(cli).
		EnvPrefix("CONGA_TEST_EXPLICIT").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(explicitPath)).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "env.example.com", cli.Host.Get())
	assert.Equal(t, envPath, cli.ConfigFile.Path())
	assert.Equal(t, conga.SourceEnv, cli.ConfigFile.Source())
}

func TestConfig_ConfigExplicit_MissingFileIgnoredWhenEnvVariableNamesFile(t *testing.T) {
	missingPath := filepath.Join(t.TempDir(), "missing.json")
	envPath := writeConfigFile(t, `{"host": "env.example.com"}`)
	t.Setenv("CONGA_TEST_EXPLICIT_CONFIG", envPath)

	cli := new(explicitPrecedenceCLI)
	app := conga.New(cli).
		EnvPrefix("CONGA_TEST_EXPLICIT").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(missingPath)).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "env.example.com", cli.Host.Get())
}

func TestConfig_ConfigExplicit_FlagOutranksEnvVariableAndExplicit(t *testing.T) {
	explicitPath := writeConfigFile(t, `{"host": "explicit.example.com"}`)
	envPath := writeConfigFile(t, `{"host": "env.example.com"}`)
	flagPath := writeConfigFile(t, `{"host": "flag.example.com"}`)
	t.Setenv("CONGA_TEST_EXPLICIT_CONFIG", envPath)

	cli := new(explicitPrecedenceCLI)
	app := conga.New(cli).
		EnvPrefix("CONGA_TEST_EXPLICIT").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(explicitPath)).
		Args([]string{"--config-file", flagPath})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "flag.example.com", cli.Host.Get())
	assert.Equal(t, flagPath, cli.ConfigFile.Path())
	assert.Equal(t, conga.SourceCLI, cli.ConfigFile.Source())
}

type namedTargetSessionCLI struct {
	ConfigFile conga.ConfigFile           `help:"Config file"`
	Host       conga.OptionalFlag[string] `name:"host"`

	Loaded    []string
	Candidate []string
}

func (c *namedTargetSessionCLI) Run(_ context.Context, session *conga.Session) error {
	c.Loaded = session.LoadedConfigFiles()
	c.Candidate = session.CandidateConfigFiles()

	return nil
}

type namedTargetsMultiSessionCLI struct {
	ConfigFile conga.ConfigFile           `help:"Config files" multi:"true"`
	Host       conga.OptionalFlag[string] `name:"host"`
	Port       conga.OptionalFlag[int]    `name:"port"`

	Loaded    []string
	Candidate []string
}

func (c *namedTargetsMultiSessionCLI) Run(_ context.Context, session *conga.Session) error {
	c.Loaded = session.LoadedConfigFiles()
	c.Candidate = session.CandidateConfigFiles()

	return nil
}

func TestConfig_EnvConfigVar_SingleValueKeepsSeparator(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "a,b.json")
	assert.NoError(t, os.WriteFile(configPath, []byte(`{"host": "comma.example.com"}`), 0o600))
	t.Setenv("CONGA_TEST_NAMED_SINGLE_CONFIG", configPath)

	cli := new(namedTargetSessionCLI)
	app := conga.New(cli).
		EnvPrefix("CONGA_TEST_NAMED_SINGLE").
		RegisterDecoder(".json", json.Decode).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "comma.example.com", cli.Host.Get())
	assert.Equal(t, []string{configPath}, cli.Loaded)
	assert.Equal(t, []string{configPath}, cli.Candidate)
}

func TestConfig_EnvConfigVar_MultiValueSplitsInMergeOrder(t *testing.T) {
	dir := t.TempDir()
	firstPath := filepath.Join(dir, "a.json")
	secondPath := filepath.Join(dir, "b.json")

	assert.NoError(t, os.WriteFile(firstPath, []byte(`{"host": "first.example.com", "port": 9000}`), 0o600))
	assert.NoError(t, os.WriteFile(secondPath, []byte(`{"host": "second.example.com"}`), 0o600))
	t.Setenv("CONGA_TEST_NAMED_MULTI_CONFIG", firstPath+","+secondPath)

	cli := new(namedTargetsMultiSessionCLI)
	app := conga.New(cli).
		EnvPrefix("CONGA_TEST_NAMED_MULTI").
		RegisterDecoder(".json", json.Decode).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "second.example.com", cli.Host.Get())
	assert.Equal(t, 9000, cli.Port.Get())
	assert.Equal(t, []string{firstPath, secondPath}, cli.Loaded)
	assert.Equal(t, []string{firstPath, secondPath}, cli.Candidate)
}

func TestConfig_EnvConfigVar_MultiValueMissingEntryFails(t *testing.T) {
	presentPath := writeConfigFile(t, `{"host": "present.example.com"}`)
	missingPath := filepath.Join(t.TempDir(), "missing.json")
	t.Setenv("CONGA_TEST_NAMED_MISSING_CONFIG", presentPath+","+missingPath)

	cli := new(namedTargetsMultiSessionCLI)
	app := conga.New(cli).
		EnvPrefix("CONGA_TEST_NAMED_MISSING").
		RegisterDecoder(".json", json.Decode).
		Args([]string{})

	err := app.RunContext(t.Context())

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "config file \""+missingPath+"\" does not exist", err.Error())
	assert.Equal(t, conga.SourceNone, cli.ConfigFile.Source())
	assert.Equal(t, []string(nil), cli.ConfigFile.Paths())
	assert.Equal(t, conga.SourceNone, cli.Host.Source())
	assert.Equal(t, "", cli.Host.Get())
}

func TestConfig_EnvConfigVar_MissingFileDoesNotFallBack(t *testing.T) {
	t.Run("with valid ConfigPaths", func(t *testing.T) {
		searchPath := writeConfigFixture(t, "search.toml", []byte("port = 4444\n"))
		missingPath := filepath.Join(t.TempDir(), "missing.toml")
		t.Setenv("CONGA_TEST_NOFB_PATHS_CONFIG", missingPath)

		cli := new(MultiFormatServerCLI)
		app := conga.New(cli).
			Name("nofb-server").
			EnvPrefix("CONGA_TEST_NOFB_PATHS").
			RegisterDecoder(".toml", toml.Decode).
			ConfigOptions(conga.ConfigPaths(searchPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, fmt.Sprintf("config file %q does not exist", missingPath), err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, conga.SourceNone, cli.Port.Source())
		assert.Equal(t, 0, cli.Port.Get())
	})

	t.Run("with valid default XDG file", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", tmpDir)

		appDir := filepath.Join(tmpDir, "xdg-server")
		assert.NoError(t, os.MkdirAll(appDir, 0o700))
		assert.NoError(t, os.WriteFile(filepath.Join(appDir, "config.toml"), []byte("port = 4444\n"), 0o600))

		missingPath := filepath.Join(t.TempDir(), "missing.toml")
		t.Setenv("CONGA_TEST_NOFB_XDG_CONFIG", missingPath)

		cli := new(MultiFormatServerCLI)
		app := conga.New(cli).
			Name("xdg-server").
			EnvPrefix("CONGA_TEST_NOFB_XDG").
			RegisterDecoder(".toml", toml.Decode).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, fmt.Sprintf("config file %q does not exist", missingPath), err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, conga.SourceNone, cli.Port.Source())
		assert.Equal(t, 0, cli.Port.Get())
	})
}

func TestConfig_FlagOverridesSearchTierWithCascading(t *testing.T) {
	t.Parallel()

	t.Run("repeated --config-file flags", func(t *testing.T) {
		t.Parallel()

		tierPath := writeConfigFixture(t, "tier.toml", []byte("host = \"tier-host\"\nport = 7777\nenv = \"tier-env\"\n"))
		firstPath := writeConfigFixture(t, "f1.toml", []byte("host = \"f1-host\"\nport = 9001\n"))
		secondPath := writeConfigFixture(t, "f2.toml", []byte("port = 9002\n"))

		cli := new(MultiConfigFileTestCLI)
		app := conga.New(cli).
			RegisterDecoder(".toml", toml.Decode).
			ConfigOptions(conga.ConfigPaths(tierPath), conga.ConfigCascading()).
			Args([]string{
				"--config-file", firstPath,
				"--config-file", secondPath,
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 9002, cli.Port.Get())
		assert.Equal(t, conga.SourceConfig, cli.Port.Source())
		assert.Equal(t, "f1-host", cli.Host.Get())
		assert.Equal(t, conga.SourceConfig, cli.Host.Source())
		assert.Equal(t, "dev", cli.Env.Get())
		assert.Equal(t, conga.SourceDefault, cli.Env.Source())
		assert.Equal(t, []string{firstPath, secondPath}, cli.Configs.Paths())
		assert.Equal(t, conga.SourceCLI, cli.Configs.Source())
		assert.Equal(t, []string{firstPath, secondPath}, cli.Loaded)
	})

	t.Run("comma-separated --config-file flag", func(t *testing.T) {
		t.Parallel()

		tierPath := writeConfigFixture(t, "tier.toml", []byte("host = \"tier-host\"\nport = 7777\nenv = \"tier-env\"\n"))
		firstPath := writeConfigFixture(t, "f1.toml", []byte("host = \"f1-host\"\nport = 9001\n"))
		secondPath := writeConfigFixture(t, "f2.toml", []byte("port = 9002\n"))

		cli := new(MultiConfigFileTestCLI)
		app := conga.New(cli).
			RegisterDecoder(".toml", toml.Decode).
			ConfigOptions(conga.ConfigPaths(tierPath), conga.ConfigCascading()).
			Args([]string{"--config-file", firstPath + "," + secondPath})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 9002, cli.Port.Get())
		assert.Equal(t, conga.SourceConfig, cli.Port.Source())
		assert.Equal(t, "f1-host", cli.Host.Get())
		assert.Equal(t, conga.SourceConfig, cli.Host.Source())
		assert.Equal(t, "dev", cli.Env.Get())
		assert.Equal(t, conga.SourceDefault, cli.Env.Source())
		assert.Equal(t, []string{firstPath, secondPath}, cli.Configs.Paths())
		assert.Equal(t, conga.SourceCLI, cli.Configs.Source())
		assert.Equal(t, []string{firstPath, secondPath}, cli.Loaded)
	})
}

func TestConfig_DefaultXDGTierEmptyAndUnsetFallBackToHome(t *testing.T) {
	t.Run("empty XDG_CONFIG_HOME", func(t *testing.T) {
		homeDir := t.TempDir()
		t.Setenv("HOME", homeDir)
		t.Setenv("XDG_CONFIG_HOME", "")

		appDir := filepath.Join(homeDir, ".config", "xdg-server")
		assert.NoError(t, os.MkdirAll(appDir, 0o700))

		configPath := filepath.Join(appDir, "config.toml")
		assert.NoError(t, os.WriteFile(configPath, []byte("port = 4444\n"), 0o600))

		cli := new(MultiFormatServerCLI)
		app := conga.New(cli).
			Name("xdg-server").
			RegisterDecoder(".toml", toml.Decode).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 4444, cli.Port.Get())
		assert.Equal(t, conga.SourceConfig, cli.Port.Source())
		assert.Equal(t, configPath, cli.ConfigFile.Path())
		assert.Equal(t, conga.SourceConfig, cli.ConfigFile.Source())
	})

	t.Run("unset XDG_CONFIG_HOME", func(t *testing.T) {
		homeDir := t.TempDir()
		t.Setenv("HOME", homeDir)
		t.Setenv("XDG_CONFIG_HOME", "")
		assert.NoError(t, os.Unsetenv("XDG_CONFIG_HOME"))

		appDir := filepath.Join(homeDir, ".config", "xdg-server")
		assert.NoError(t, os.MkdirAll(appDir, 0o700))

		configPath := filepath.Join(appDir, "config.toml")
		assert.NoError(t, os.WriteFile(configPath, []byte("port = 4444\n"), 0o600))

		cli := new(MultiFormatServerCLI)
		app := conga.New(cli).
			Name("xdg-server").
			RegisterDecoder(".toml", toml.Decode).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 4444, cli.Port.Get())
		assert.Equal(t, conga.SourceConfig, cli.Port.Source())
		assert.Equal(t, configPath, cli.ConfigFile.Path())
		assert.Equal(t, conga.SourceConfig, cli.ConfigFile.Source())
	})
}

// TestConfig_NamedFileReadErrors pins the described read failures of a named
// config file: the access verb for a stat-visible permission failure, the read
// verb for a stat-passing open failure, and the read verb with an is-a-directory
// note for a directory.
func TestConfig_NamedFileReadErrors(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("file mode permissions are Unix-specific")
	}

	type CLI struct {
		noopRunner

		ConfigFile conga.ConfigFile
	}

	run := func(t *testing.T, target string) error {
		t.Helper()

		app := conga.New[CLI]().
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", target})

		return app.RunContext(t.Context())
	}

	t.Run("unreadable parent directory", func(t *testing.T) {
		t.Parallel()

		parent := t.TempDir()
		path := filepath.Join(parent, "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{}`), 0o600))
		assert.NoError(t, os.Chmod(parent, 0o000))

		t.Cleanup(func() { _ = os.Chmod(parent, 0o700) })

		skipIfFileModesBypassed(t, path)

		err := run(t, path)

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, fmt.Sprintf("cannot access config file %q", path), err.Error())
		assert.Equal(t, "permission denied", errlines.Note(err))
	})

	t.Run("unreadable file", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{}`), 0o600))
		assert.NoError(t, os.Chmod(path, 0o000))

		t.Cleanup(func() { _ = os.Chmod(path, 0o600) })

		skipIfFileModesBypassed(t, path)

		err := run(t, path)

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, fmt.Sprintf("cannot read config file %q", path), err.Error())
		assert.Equal(t, "permission denied", errlines.Note(err))
	})

	t.Run("directory", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()

		err := run(t, dir)

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, fmt.Sprintf("cannot read config file %q", dir), err.Error())
		assert.Equal(t, "is a directory", errlines.Note(err))
	})
}

func TestConfig_OverlappingKeysRejected(t *testing.T) {
	t.Parallel()

	t.Run("nested key under map flag", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			ConfigFile conga.ConfigFile
			DB         conga.OptionalFlag[map[string]string]
			Host       conga.OptionalFlag[string] `config:"db.host"`
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"db":{"host":"x"}}`), 0o600))

		app := conga.New[CLI]().
			Name("app").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `command "app": flag --host (config key "db.host") collides with flag --db (config key "db")`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "ambiguous in config files", errlines.Note(err))
		assert.Equal(t, `use another config tag, or config:"-" to keep it out of config files`, errlines.Hint(err))
	})

	t.Run("flag inside implicit completion section", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			ConfigFile conga.ConfigFile
			Model      conga.OptionalFlag[string] `config:"completion.model"`
			Deploy     conga.Command[noopRunner]
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"completion":{"model":"x"}}`), 0o600))

		app := conga.New[CLI]().
			Name("app").
			RegisterDecoder(".json", json.Decode).
			EnableCompletion().
			Args([]string{"--config-file", path, "deploy"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `command "app": flag --model (config key "completion.model") collides with subcommand "completion"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "ambiguous in config files", errlines.Note(err))
		assert.Equal(t, `use another config tag, or config:"-" to keep it out of config files`, errlines.Hint(err))
	})
}

func TestConfig_TagNamedAfterAnotherFlag(t *testing.T) {
	t.Parallel()

	t.Run("scalar", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config conga.ConfigFile
			Host   conga.OptionalFlag[string] `config:"server"`
			Server conga.OptionalFlag[string] `config:"upstream"`
		}

		cases := []struct {
			name             string
			content          string
			wantHost         string
			wantHostSource   conga.ValueSource
			wantServer       string
			wantServerSource conga.ValueSource
		}{
			{
				name:             "A1 upstream only",
				content:          `{"upstream":"b"}`,
				wantHostSource:   conga.SourceNone,
				wantServer:       "b",
				wantServerSource: conga.SourceConfig,
			},
			{
				name:             "A2 server only",
				content:          `{"server":"a"}`,
				wantHost:         "a",
				wantHostSource:   conga.SourceConfig,
				wantServerSource: conga.SourceNone,
			},
			{
				name:             "A3 server then upstream",
				content:          `{"server":"a","upstream":"b"}`,
				wantHost:         "a",
				wantHostSource:   conga.SourceConfig,
				wantServer:       "b",
				wantServerSource: conga.SourceConfig,
			},
			{
				name:             "A4 upstream then server",
				content:          `{"upstream":"b","server":"a"}`,
				wantHost:         "a",
				wantHostSource:   conga.SourceConfig,
				wantServer:       "b",
				wantServerSource: conga.SourceConfig,
			},
		}

		for _, testCase := range cases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				path := filepath.Join(t.TempDir(), "config.json")
				assert.NoError(t, os.WriteFile(path, []byte(testCase.content), 0o600))

				var cli CLI

				app := conga.New(&cli).
					Name("app").
					RegisterDecoder(".json", json.Decode).
					Args([]string{"--config-file", path})

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, testCase.wantHost, cli.Host.Get())
				assert.Equal(t, testCase.wantHostSource, cli.Host.Source())

				if testCase.wantHostSource == conga.SourceConfig {
					assert.Equal(t, path, cli.Host.SourceDetail())
				} else {
					assert.Equal(t, "", cli.Host.SourceDetail())
				}

				assert.Equal(t, testCase.wantServer, cli.Server.Get())
				assert.Equal(t, testCase.wantServerSource, cli.Server.Source())

				if testCase.wantServerSource == conga.SourceConfig {
					assert.Equal(t, path, cli.Server.SourceDetail())
				} else {
					assert.Equal(t, "", cli.Server.SourceDetail())
				}
			})
		}
	})

	t.Run("slice A1 upstream only", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config conga.ConfigFile
			Host   conga.OptionalFlag[[]string] `config:"server"`
			Server conga.OptionalFlag[[]string] `config:"upstream"`
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"upstream":["b"]}`), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Zero(t, cli.Host.Get())
		assert.Equal(t, conga.SourceNone, cli.Host.Source())
		assert.Equal(t, "", cli.Host.SourceDetail())
		assert.Equal(t, []string{"b"}, cli.Server.Get())
		assert.Equal(t, conga.SourceConfig, cli.Server.Source())
		assert.Equal(t, path, cli.Server.SourceDetail())
	})

	t.Run("counter A1 upstream only", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config conga.ConfigFile
			Host   conga.Counter `config:"server"`
			Server conga.Counter `config:"upstream"`
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"upstream":2}`), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 0, cli.Host.Get())
		assert.Equal(t, conga.SourceNone, cli.Host.Source())
		assert.Equal(t, "", cli.Host.SourceDetail())
		assert.Equal(t, 2, cli.Server.Get())
		assert.Equal(t, conga.SourceConfig, cli.Server.Source())
		assert.Equal(t, path, cli.Server.SourceDetail())
	})

	t.Run("snake case tag matches sibling kebab name", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config  conga.ConfigFile
			Max     conga.OptionalFlag[string] `config:"max-wait"`
			MaxWait conga.OptionalFlag[string]
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"max_wait":"2","max-wait":"1"}`), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("app").
			ConfigOptions(conga.ConfigKeyCase(conga.SnakeCase)).
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "1", cli.Max.Get())
		assert.Equal(t, conga.SourceConfig, cli.Max.Source())
		assert.Equal(t, path, cli.Max.SourceDetail())
		assert.Equal(t, "2", cli.MaxWait.Get())
		assert.Equal(t, conga.SourceConfig, cli.MaxWait.Source())
		assert.Equal(t, path, cli.MaxWait.SourceDetail())
	})
}

func TestConfig_MapTagNamedAfterAnotherFlag(t *testing.T) {
	t.Parallel()

	type mapCLI struct {
		noopRunner

		Config conga.ConfigFile
		Labels conga.OptionalFlag[map[string]string] `config:"tags"`
		Tags   conga.OptionalFlag[map[string]string] `config:"marks"`
	}

	cases := []struct {
		name             string
		content          string
		wantLabels       map[string]string
		wantLabelsSource conga.ValueSource
		wantTags         map[string]string
		wantTagsSource   conga.ValueSource
	}{
		{
			name:             "M both keys",
			content:          `{"tags":{"y":"2"},"marks":{"x":"1"}}`,
			wantLabels:       map[string]string{"y": "2"},
			wantLabelsSource: conga.SourceConfig,
			wantTags:         map[string]string{"x": "1"},
			wantTagsSource:   conga.SourceConfig,
		},
		{
			name:             "tags only",
			content:          `{"tags":{"y":"2"}}`,
			wantLabels:       map[string]string{"y": "2"},
			wantLabelsSource: conga.SourceConfig,
			wantTagsSource:   conga.SourceNone,
		},
		{
			name:             "marks only",
			content:          `{"marks":{"x":"1"}}`,
			wantLabelsSource: conga.SourceNone,
			wantTags:         map[string]string{"x": "1"},
			wantTagsSource:   conga.SourceConfig,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "config.json")
			assert.NoError(t, os.WriteFile(path, []byte(testCase.content), 0o600))

			var cli mapCLI

			app := conga.New(&cli).
				Name("app").
				RegisterDecoder(".json", json.Decode).
				Args([]string{"--config-file", path})

			err := app.RunContext(t.Context())

			assert.NoError(t, err)
			assert.Equal(t, testCase.wantLabels, cli.Labels.Get())
			assert.Equal(t, testCase.wantLabelsSource, cli.Labels.Source())

			if testCase.wantLabelsSource == conga.SourceConfig {
				assert.Equal(t, path, cli.Labels.SourceDetail())
			} else {
				assert.Equal(t, "", cli.Labels.SourceDetail())
			}

			assert.Equal(t, testCase.wantTags, cli.Tags.Get())
			assert.Equal(t, testCase.wantTagsSource, cli.Tags.Source())

			if testCase.wantTagsSource == conga.SourceConfig {
				assert.Equal(t, path, cli.Tags.SourceDetail())
			} else {
				assert.Equal(t, "", cli.Tags.SourceDetail())
			}
		})
	}

	t.Run("cascading near and far files", func(t *testing.T) {
		t.Parallel()

		type cascadeMapCLI struct {
			noopRunner

			Config conga.ConfigFile                      `multi:"true"`
			Labels conga.OptionalFlag[map[string]string] `config:"tags"`
			Tags   conga.OptionalFlag[map[string]string] `config:"marks"`
		}

		dir := t.TempDir()
		farPath := filepath.Join(dir, "far.json")
		nearPath := filepath.Join(dir, "near.json")

		assert.NoError(t, os.WriteFile(farPath, []byte(`{"tags":{"a":"far","shared":"far"},"marks":{"m":"far"}}`), 0o600))
		assert.NoError(t, os.WriteFile(nearPath, []byte(`{"tags":{"shared":"near"},"marks":{"n":"near"}}`), 0o600))

		var cli cascadeMapCLI

		app := conga.New(&cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(nearPath, farPath), conga.ConfigCascading()).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "far", "shared": "near"}, cli.Labels.Get())
		assert.Equal(t, conga.SourceConfig, cli.Labels.Source())
		assert.Equal(t, farPath+", "+nearPath, cli.Labels.SourceDetail())
		assert.Equal(t, map[string]string{"m": "far", "n": "near"}, cli.Tags.Get())
		assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
		assert.Equal(t, farPath+", "+nearPath, cli.Tags.SourceDetail())
	})
}

func TestConfig_RequiredFlagIgnoresAnotherFlagsKey(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Config conga.ConfigFile
		Host   conga.RequiredFlag[string] `config:"server"`
		Server conga.OptionalFlag[string] `config:"upstream"`
	}

	path := filepath.Join(t.TempDir(), "config.json")
	assert.NoError(t, os.WriteFile(path, []byte(`{"upstream":"b"}`), 0o600))

	app := conga.New[CLI]().
		Name("app").
		RegisterDecoder(".json", json.Decode).
		Args([]string{"--config-file", path})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, "flag --host is required", err.Error())
	assert.Zero(t, errlines.Origins(err))
}

func TestConfig_SubcommandFlagIgnoresRootKeys(t *testing.T) {
	t.Parallel()

	t.Run("B root Listen, deploy Port tag listen", func(t *testing.T) {
		t.Parallel()

		type deployCmd struct {
			noopRunner

			Port conga.OptionalFlag[string] `config:"listen"`
		}

		type CLI struct {
			Config conga.ConfigFile
			Listen conga.OptionalFlag[string]
			Deploy conga.Command[deployCmd]
		}

		cases := []struct {
			name           string
			content        string
			wantPort       string
			wantPortSource conga.ValueSource
		}{
			{
				name:           "root key only",
				content:        `{"listen":"root"}`,
				wantPortSource: conga.SourceNone,
			},
			{
				name:           "root key and own section",
				content:        `{"listen":"root","deploy":{"listen":"sub"}}`,
				wantPort:       "sub",
				wantPortSource: conga.SourceConfig,
			},
		}

		for _, testCase := range cases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				path := filepath.Join(t.TempDir(), "config.json")
				assert.NoError(t, os.WriteFile(path, []byte(testCase.content), 0o600))

				var cli CLI

				app := conga.New(&cli).
					Name("app").
					RegisterDecoder(".json", json.Decode).
					Args([]string{"--config-file", path, "deploy"})

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, "root", cli.Listen.Get())
				assert.Equal(t, conga.SourceConfig, cli.Listen.Source())
				assert.Equal(t, path, cli.Listen.SourceDetail())

				port := cli.Deploy.Get().Port
				assert.Equal(t, testCase.wantPort, port.Get())
				assert.Equal(t, testCase.wantPortSource, port.Source())

				if testCase.wantPortSource == conga.SourceConfig {
					assert.Equal(t, path, port.SourceDetail())
				} else {
					assert.Equal(t, "", port.SourceDetail())
				}
			})
		}
	})

	t.Run("C root Zone tag region, deploy Region untagged", func(t *testing.T) {
		t.Parallel()

		type deployCmd struct {
			noopRunner

			Region conga.OptionalFlag[string]
		}

		type CLI struct {
			Config conga.ConfigFile
			Zone   conga.OptionalFlag[string] `config:"region"`
			Deploy conga.Command[deployCmd]
		}

		cases := []struct {
			name             string
			content          string
			wantRegion       string
			wantRegionSource conga.ValueSource
		}{
			{
				name:             "root key only",
				content:          `{"region":"root"}`,
				wantRegionSource: conga.SourceNone,
			},
			{
				name:             "root key and own section",
				content:          `{"region":"root","deploy":{"region":"eu"}}`,
				wantRegion:       "eu",
				wantRegionSource: conga.SourceConfig,
			},
		}

		for _, testCase := range cases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				path := filepath.Join(t.TempDir(), "config.json")
				assert.NoError(t, os.WriteFile(path, []byte(testCase.content), 0o600))

				var cli CLI

				app := conga.New(&cli).
					Name("app").
					RegisterDecoder(".json", json.Decode).
					Args([]string{"--config-file", path, "deploy"})

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, "root", cli.Zone.Get())
				assert.Equal(t, conga.SourceConfig, cli.Zone.Source())
				assert.Equal(t, path, cli.Zone.SourceDetail())

				region := cli.Deploy.Get().Region
				assert.Equal(t, testCase.wantRegion, region.Get())
				assert.Equal(t, testCase.wantRegionSource, region.Source())

				if testCase.wantRegionSource == conga.SourceConfig {
					assert.Equal(t, path, region.SourceDetail())
				} else {
					assert.Equal(t, "", region.SourceDetail())
				}
			})
		}
	})
}

func TestConfig_ExcludedSubcommandFlagIgnoresRootKey(t *testing.T) {
	t.Parallel()

	type deployCmd struct {
		noopRunner

		Token conga.OptionalFlag[string] `config:"-"`
	}

	type CLI struct {
		Config conga.ConfigFile
		Bearer conga.OptionalFlag[string] `config:"token"`
		Deploy conga.Command[deployCmd]
	}

	path := filepath.Join(t.TempDir(), "config.json")
	assert.NoError(t, os.WriteFile(path, []byte(`{"token":"t"}`), 0o600))

	var cli CLI

	app := conga.New(&cli).
		Name("app").
		RegisterDecoder(".json", json.Decode).
		Args([]string{"--config-file", path, "deploy"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "t", cli.Bearer.Get())
	assert.Equal(t, conga.SourceConfig, cli.Bearer.Source())
	assert.Equal(t, path, cli.Bearer.SourceDetail())
	assert.Equal(t, "", cli.Deploy.Get().Token.Get())
	assert.Equal(t, conga.SourceNone, cli.Deploy.Get().Token.Source())
	assert.Equal(t, "", cli.Deploy.Get().Token.SourceDetail())
}

type excludedBootstrapSiblingCLI struct {
	noopRunner

	Config conga.ConfigFile
	Token  conga.OptionalFlag[string] `bootstrap:"true"`
	Bearer conga.OptionalFlag[string] `config:"token"`
}

func (c *excludedBootstrapSiblingCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return nil
}

type excludedBootstrapNamespaceCLI struct {
	noopRunner

	Config conga.ConfigFile
	DB     conga.OptionalFlag[map[string]string] `bootstrap:"true"`
	Host   conga.OptionalFlag[string]            `config:"db.host"`
}

func (c *excludedBootstrapNamespaceCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return nil
}

func TestConfig_ExcludedFlagIgnoresSiblingKey(t *testing.T) {
	t.Parallel()

	t.Run("scalar Bearer before Token", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config conga.ConfigFile
			Bearer conga.OptionalFlag[string] `config:"token"`
			Token  conga.OptionalFlag[string] `config:"-"`
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"token":"t"}`), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("t").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "t", cli.Bearer.Get())
		assert.Equal(t, conga.SourceConfig, cli.Bearer.Source())
		assert.Equal(t, path, cli.Bearer.SourceDetail())
		assert.Equal(t, "", cli.Token.Get())
		assert.Equal(t, conga.SourceNone, cli.Token.Source())
		assert.Equal(t, "", cli.Token.SourceDetail())
	})

	t.Run("map Bearer before Token", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config conga.ConfigFile
			Bearer conga.OptionalFlag[map[string]string] `config:"token"`
			Token  conga.OptionalFlag[map[string]string] `config:"-"`
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"token":{"a":"t"}}`), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("t").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "t"}, cli.Bearer.Get())
		assert.Equal(t, conga.SourceConfig, cli.Bearer.Source())
		assert.Equal(t, path, cli.Bearer.SourceDetail())
		assert.Zero(t, cli.Token.Get())
		assert.Equal(t, conga.SourceNone, cli.Token.Source())
		assert.Equal(t, "", cli.Token.SourceDetail())
	})

	t.Run("scalar Token before Bearer", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config conga.ConfigFile
			Token  conga.OptionalFlag[string] `config:"-"`
			Bearer conga.OptionalFlag[string] `config:"token"`
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"token":"t"}`), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("t").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "t", cli.Bearer.Get())
		assert.Equal(t, conga.SourceConfig, cli.Bearer.Source())
		assert.Equal(t, path, cli.Bearer.SourceDetail())
		assert.Equal(t, "", cli.Token.Get())
		assert.Equal(t, conga.SourceNone, cli.Token.Source())
		assert.Equal(t, "", cli.Token.SourceDetail())
	})

	t.Run("map Token before Bearer", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config conga.ConfigFile
			Token  conga.OptionalFlag[map[string]string] `config:"-"`
			Bearer conga.OptionalFlag[map[string]string] `config:"token"`
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"token":{"a":"t"}}`), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("t").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "t"}, cli.Bearer.Get())
		assert.Equal(t, conga.SourceConfig, cli.Bearer.Source())
		assert.Equal(t, path, cli.Bearer.SourceDetail())
		assert.Zero(t, cli.Token.Get())
		assert.Equal(t, conga.SourceNone, cli.Token.Source())
		assert.Equal(t, "", cli.Token.SourceDetail())
	})

	t.Run("subcommand Token before Bearer", func(t *testing.T) {
		t.Parallel()

		type deployCmd struct {
			noopRunner

			Token  conga.OptionalFlag[string] `config:"-"`
			Bearer conga.OptionalFlag[string] `config:"token"`
		}

		type CLI struct {
			Config conga.ConfigFile
			Deploy conga.Command[deployCmd]
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"deploy":{"token":"t"}}`), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("t").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path, "deploy"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "t", cli.Deploy.Get().Bearer.Get())
		assert.Equal(t, conga.SourceConfig, cli.Deploy.Get().Bearer.Source())
		assert.Equal(t, path, cli.Deploy.Get().Bearer.SourceDetail())
		assert.Equal(t, "", cli.Deploy.Get().Token.Get())
		assert.Equal(t, conga.SourceNone, cli.Deploy.Get().Token.Source())
		assert.Equal(t, "", cli.Deploy.Get().Token.SourceDetail())
	})

	t.Run("section under excluded map binds dotted sibling", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config conga.ConfigFile
			DB     conga.OptionalFlag[map[string]string] `config:"-"`
			Host   conga.OptionalFlag[string]            `config:"db.host"`
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"db":{"host":"x"}}`), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("t").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "x", cli.Host.Get())
		assert.Equal(t, conga.SourceConfig, cli.Host.Source())
		assert.Equal(t, path, cli.Host.SourceDetail())
		assert.Zero(t, cli.DB.Get())
		assert.Equal(t, conga.SourceNone, cli.DB.Source())
		assert.Equal(t, "", cli.DB.SourceDetail())
	})

	t.Run("unknown key in section under excluded map", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config conga.ConfigFile
			DB     conga.OptionalFlag[map[string]string] `config:"-"`
			Host   conga.OptionalFlag[string]            `config:"db.host"`
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"db":{"other":"x"}}`), 0o600))

		app := conga.New[CLI]().
			Name("t").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `unknown key "other" in namespace "db"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 8", path)}, errlines.Origins(err))
	})

	t.Run("excluded map alone keeps excluded error", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config conga.ConfigFile
			DB     conga.OptionalFlag[map[string]string] `config:"-"`
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"db":{"host":"x"}}`), 0o600))

		app := conga.New[CLI]().
			Name("t").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `key "db" is excluded from config files in command "t"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 2", path)}, errlines.Origins(err))
	})

	t.Run("bootstrap Token before Bearer", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"token":"t"}`), 0o600))

		var cli excludedBootstrapSiblingCLI

		app := conga.New(&cli).
			Name("t").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "t", cli.Bearer.Get())
		assert.Equal(t, conga.SourceConfig, cli.Bearer.Source())
		assert.Equal(t, path, cli.Bearer.SourceDetail())
		assert.Equal(t, "", cli.Token.Get())
		assert.Equal(t, conga.SourceNone, cli.Token.Source())
		assert.Equal(t, "", cli.Token.SourceDetail())
	})

	t.Run("null under excluded map beside namespace is accepted", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config conga.ConfigFile
			DB     conga.OptionalFlag[map[string]string] `config:"-"`
			Host   conga.OptionalFlag[string]            `config:"db.host"`
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"db":null}`), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("t").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "", cli.Host.Get())
		assert.Equal(t, conga.SourceNone, cli.Host.Source())
		assert.Equal(t, "", cli.Host.SourceDetail())
		assert.Zero(t, cli.DB.Get())
		assert.Equal(t, conga.SourceNone, cli.DB.Source())
		assert.Equal(t, "", cli.DB.SourceDetail())
	})

	t.Run("empty YAML section under excluded map beside namespace is accepted", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config conga.ConfigFile
			DB     conga.OptionalFlag[map[string]string] `config:"-"`
			Host   conga.OptionalFlag[string]            `config:"db.host"`
		}

		path := filepath.Join(t.TempDir(), "config.yaml")
		assert.NoError(t, os.WriteFile(path, []byte("db:\n"), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("t").
			RegisterDecoder(".yaml", yaml.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "", cli.Host.Get())
		assert.Equal(t, conga.SourceNone, cli.Host.Source())
		assert.Equal(t, "", cli.Host.SourceDetail())
		assert.Zero(t, cli.DB.Get())
		assert.Equal(t, conga.SourceNone, cli.DB.Source())
		assert.Equal(t, "", cli.DB.SourceDetail())
	})

	t.Run("scalar under excluded map beside namespace reports namespace shape error", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config conga.ConfigFile
			DB     conga.OptionalFlag[map[string]string] `config:"-"`
			Host   conga.OptionalFlag[string]            `config:"db.host"`
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"db":"scalar"}`), 0o600))

		app := conga.New[CLI]().
			Name("t").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `namespace "db" takes a section, but got a single value`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf(`config key "db" in config file %q, line 1, column 7`, path)}, errlines.Origins(err))
	})

	t.Run("null under excluded flag beside subcommand is accepted", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config     conga.ConfigFile
			DeployFlag conga.OptionalFlag[string] `config:"-" name:"deploy"`
			Deploy     conga.Command[noopRunner]
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"deploy":null}`), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("t").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "", cli.DeployFlag.Get())
		assert.Equal(t, conga.SourceNone, cli.DeployFlag.Source())
		assert.Equal(t, "", cli.DeployFlag.SourceDetail())
	})

	t.Run("scalar under excluded flag beside subcommand reports subcommand shape error", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config     conga.ConfigFile
			DeployFlag conga.OptionalFlag[string] `config:"-" name:"deploy"`
			Deploy     conga.Command[noopRunner]
		}

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"deploy":"x"}`), 0o600))

		app := conga.New[CLI]().
			Name("t").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `subcommand "deploy" takes a section, but got a single value`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf(`config key "deploy" in config file %q, line 1, column 11`, path)}, errlines.Origins(err))
	})

	t.Run("null under bootstrap map beside namespace is accepted", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"db":null}`), 0o600))

		var cli excludedBootstrapNamespaceCLI

		app := conga.New(&cli).
			Name("t").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "", cli.Host.Get())
		assert.Equal(t, conga.SourceNone, cli.Host.Source())
		assert.Equal(t, "", cli.Host.SourceDetail())
		assert.Zero(t, cli.DB.Get())
		assert.Equal(t, conga.SourceNone, cli.DB.Source())
		assert.Equal(t, "", cli.DB.SourceDetail())
	})
}

func TestConfig_RootFlagIgnoresSubcommandSection(t *testing.T) {
	t.Parallel()

	type deployCmd struct {
		noopRunner

		Target conga.OptionalFlag[string] `config:"host"`
	}

	type CLI struct {
		Config conga.ConfigFile
		Host   conga.OptionalFlag[string]
		Deploy conga.Command[deployCmd]
	}

	cases := []struct {
		name           string
		content        string
		wantHost       string
		wantHostSource conga.ValueSource
	}{
		{
			name:           "D root and subcommand section",
			content:        `{"host":"root","deploy":{"host":"sub"}}`,
			wantHost:       "root",
			wantHostSource: conga.SourceConfig,
		},
		{
			name:           "subcommand section only",
			content:        `{"deploy":{"host":"sub"}}`,
			wantHostSource: conga.SourceNone,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "config.json")
			assert.NoError(t, os.WriteFile(path, []byte(testCase.content), 0o600))

			var cli CLI

			app := conga.New(&cli).
				Name("app").
				RegisterDecoder(".json", json.Decode).
				Args([]string{"--config-file", path, "deploy"})

			err := app.RunContext(t.Context())

			assert.NoError(t, err)
			assert.Equal(t, testCase.wantHost, cli.Host.Get())
			assert.Equal(t, testCase.wantHostSource, cli.Host.Source())

			if testCase.wantHostSource == conga.SourceConfig {
				assert.Equal(t, path, cli.Host.SourceDetail())
			} else {
				assert.Equal(t, "", cli.Host.SourceDetail())
			}

			assert.Equal(t, "sub", cli.Deploy.Get().Target.Get())
			assert.Equal(t, conga.SourceConfig, cli.Deploy.Get().Target.Source())
			assert.Equal(t, path, cli.Deploy.Get().Target.SourceDetail())
		})
	}
}

func TestConfig_NestedCommandIgnoresSameNamedCommandSection(t *testing.T) {
	t.Parallel()

	type nodeCmd struct {
		noopRunner

		Wait conga.OptionalFlag[string]
	}

	type clusterCmd struct {
		Node conga.Command[nodeCmd]
	}

	type CLI struct {
		Config  conga.ConfigFile
		Node    conga.Command[nodeCmd]
		Cluster conga.Command[clusterCmd]
	}

	t.Run("E cluster node ignores node section", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"node":{"wait":"5"}}`), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path, "cluster", "node"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "", cli.Cluster.Get().Node.Get().Wait.Get())
		assert.Equal(t, conga.SourceNone, cli.Cluster.Get().Node.Get().Wait.Source())
		assert.Equal(t, "", cli.Cluster.Get().Node.Get().Wait.SourceDetail())
	})

	t.Run("cluster node reads its own section", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"node":{"wait":"5"},"cluster":{"node":{"wait":"10"}}}`), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path, "cluster", "node"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "10", cli.Cluster.Get().Node.Get().Wait.Get())
		assert.Equal(t, conga.SourceConfig, cli.Cluster.Get().Node.Get().Wait.Source())
		assert.Equal(t, path, cli.Cluster.Get().Node.Get().Wait.SourceDetail())
	})

	t.Run("node still reads node.wait", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"node":{"wait":"5"}}`), 0o600))

		var cli CLI

		app := conga.New(&cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path, "node"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "5", cli.Node.Get().Wait.Get())
		assert.Equal(t, conga.SourceConfig, cli.Node.Get().Wait.Source())
		assert.Equal(t, path, cli.Node.Get().Wait.SourceDetail())
	})
}
