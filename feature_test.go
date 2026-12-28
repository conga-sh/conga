package conga_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder"
	"github.com/conga-sh/conga/decoder/hcl"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/decoder/yaml"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
)

var (
	//go:embed testdata/fixtures/feature_camel_case.yml
	fixtureFeatureCamelCase []byte

	// Cascade payloads splitting the feature gates across a system and a
	// local config tier.
	//go:embed testdata/fixtures/feature_cascade_local.yml
	fixtureFeatureCascadeLocal []byte

	//go:embed testdata/fixtures/feature_cascade_sys.yml
	fixtureFeatureCascadeSys []byte

	// Invalid bool, signed, and unsigned feature values in HCL and TOML encodings.
	//go:embed testdata/fixtures/feature_decoders_invalid.hcl
	fixtureFeatureDecodersInvalidHCL []byte

	//go:embed testdata/fixtures/feature_decoders_invalid.toml
	fixtureFeatureDecodersInvalidTOML []byte

	//go:embed testdata/fixtures/feature_decoders_invalid_bool.hcl
	fixtureFeatureDecodersInvalidBoolHCL []byte

	//go:embed testdata/fixtures/feature_decoders_invalid_bool.toml
	fixtureFeatureDecodersInvalidBoolTOML []byte

	//go:embed testdata/fixtures/feature_decoders_invalid_signed.hcl
	fixtureFeatureDecodersInvalidSignedHCL []byte

	//go:embed testdata/fixtures/feature_decoders_invalid_signed.toml
	fixtureFeatureDecodersInvalidSignedTOML []byte

	// Unknown feature key typo in HCL and TOML encodings.
	//go:embed testdata/fixtures/feature_decoders_typo.hcl
	fixtureFeatureDecodersTypoHCL []byte

	//go:embed testdata/fixtures/feature_decoders_typo.toml
	fixtureFeatureDecodersTypoTOML []byte

	// Valid bool, signed, and unsigned features in HCL and TOML encodings.
	//go:embed testdata/fixtures/feature_decoders_valid.hcl
	fixtureFeatureDecodersValidHCL []byte

	//go:embed testdata/fixtures/feature_decoders_valid.toml
	fixtureFeatureDecodersValidTOML []byte

	//go:embed testdata/fixtures/feature_gentle_force.yml
	fixtureFeatureGentleForce []byte

	//go:embed testdata/fixtures/feature_gentle_force_flag.yml
	fixtureFeatureGentleForceFlag []byte

	//go:embed testdata/fixtures/feature_inactive_flag.yml
	fixtureFeatureInactiveFlag []byte

	//go:embed testdata/fixtures/feature_invalid_value.yml
	fixtureFeatureInvalidValue []byte

	//go:embed testdata/fixtures/feature_multi_active.yml
	fixtureFeatureMultiActive []byte

	//go:embed testdata/fixtures/feature_nested_pruned_subtree.yml
	fixtureFeatureNestedPrunedSubtree []byte

	//go:embed testdata/fixtures/feature_packages.yml
	fixtureFeaturePackages []byte

	//go:embed testdata/fixtures/feature_pruned_subtree.yml
	fixtureFeaturePrunedSubtree []byte

	//go:embed testdata/fixtures/feature_qualified_sub_key.yml
	fixtureFeatureQualifiedSubKey []byte

	//go:embed testdata/fixtures/feature_scoped_config_key.yml
	fixtureFeatureScopedConfigKey []byte

	//go:embed testdata/fixtures/feature_scoped_flag.yml
	fixtureFeatureScopedFlag []byte

	//go:embed testdata/fixtures/feature_scoped_key.yml
	fixtureFeatureScopedKey []byte

	//go:embed testdata/fixtures/feature_sibling_config_key.yml
	fixtureFeatureSiblingConfigKey []byte

	//go:embed testdata/fixtures/feature_snake_case.yml
	fixtureFeatureSnakeCase []byte

	//go:embed testdata/fixtures/feature_snake_typo.yml
	fixtureFeatureSnakeTypo []byte

	//go:embed testdata/fixtures/feature_typo.yml
	fixtureFeatureTypo []byte

	//go:embed testdata/fixtures/feature_unsigned_valid.yml
	fixtureFeatureUnsignedValid []byte

	//go:embed testdata/help/builtin_survival_root.golden
	goldenHelpBuiltinSurvivalRoot string

	//go:embed testdata/help/builtin_survival_work.golden
	goldenHelpBuiltinSurvivalWork string

	//go:embed testdata/help/feature_config_typo_package.golden
	goldenHelpFeatureConfigTypoPackage string

	//go:embed testdata/help/feature_config_typo_packages_active.golden
	goldenHelpFeatureConfigTypoPackagesActive string

	//go:embed testdata/help/feature_gated_config_file.golden
	goldenHelpFeatureGatedConfigFile string

	//go:embed testdata/why/builtin_survival_version.golden
	goldenWhyBuiltinSurvivalVersion string

	//go:embed testdata/why/feature_config_typo.golden
	goldenWhyFeatureConfigTypo string

	//go:embed testdata/why/feature_gated_config_file_env_typo.golden
	goldenWhyFeatureGatedConfigFileEnvTypo string

	//go:embed testdata/why/feature_gated_config_file_missing.golden
	goldenWhyFeatureGatedConfigFileMissing string

	//go:embed testdata/why/feature_gated_config_file_typo.golden
	goldenWhyFeatureGatedConfigFileTypo string

	//go:embed testdata/why/feature_unsigned_level_json.golden
	goldenWhyFeatureUnsignedLevelJSON string
)

type featureExperiments struct {
	GentleForce bool `default:"false"                 help:"Forces all dependent tasks"`
	Packages    bool `help:"Manage Taskfile packages"`
	Syntax      int  `enum:"1,2"                      help:"Syntax version (0 = off)"`
}

type featureTestCLI struct {
	Features conga.Features[featureExperiments] `config:"experiments" env:"CONGA_TEST_TASK_X_FEATURES" flag:"feature-gates"`

	Force    conga.OptionalFlag[bool]   `help:"Forces task execution" short:"f"`
	ForceAll conga.OptionalFlag[bool]   `feature:"gentle-force"       help:"Forces all dependent tasks"`
	V2Only   conga.OptionalFlag[string] `feature:"syntax"             help:"Syntax v2 configuration"    name:"syntax"`
	V1Only   conga.OptionalFlag[string] `feature:"syntax"             help:"Syntax v1 configuration"    name:"v1"`
	Legacy   conga.OptionalFlag[bool]   `feature:"!gentle-force"      help:"Legacy force behavior"`

	Package conga.Command[featurePackageSubcommand] `feature:"packages" summary:"Manage Taskfile packages"`

	Ran            bool
	ActiveGentle   bool
	ResolvedSyntax int
	ActivePackages bool
}

type featurePackageSubcommand struct {
	Name conga.OptionalFlag[string] `help:"Package name"`

	Ran bool
}

func (c *featureTestCLI) Run(ctx context.Context, session *conga.Session) error {
	c.Ran = true
	c.ActiveGentle = c.Features.Get().GentleForce
	c.ResolvedSyntax = c.Features.Get().Syntax
	c.ActivePackages = c.Features.Get().Packages

	return nil
}

func (s *featurePackageSubcommand) Run(ctx context.Context, session *conga.Session) error {
	s.Ran = true

	return nil
}

type featureConfigCLI struct {
	ConfigFile conga.ConfigFile `help:"Config file"`

	Features conga.Features[featureExperiments] `config:"experiments" env:"CONGA_TEST_TASK_X_FEATURES" flag:"feature-gates"`

	ForceAll conga.OptionalFlag[bool]   `feature:"gentle-force" help:"Forces all dependent tasks"`
	V2Only   conga.OptionalFlag[string] `feature:"syntax"       help:"Syntax v2 configuration"    name:"syntax"`
}

func (c *featureConfigCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

func TestFeature_CLIOverridesEnv(t *testing.T) {
	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"--feature-gates", "gentle-force=true", "--force-all"})

	t.Setenv("CONGA_TEST_TASK_X_FEATURES", "gentle-force=false")

	err := app.Run()
	assert.NoError(t, err)
	assert.True(t, cli.ActiveGentle)
}

func TestFeature_MergesSourcesPerKey(t *testing.T) {
	t.Parallel()

	writeConfig := func(t *testing.T, fixture []byte) string {
		t.Helper()

		configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
		assert.NoError(t, os.WriteFile(configPath, fixture, 0o600))

		return configPath
	}

	t.Run("config and CLI contribute different gates", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfig(t, fixtureFeatureGentleForce)

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".yaml", yaml.Decode).
			RegisterDecoder(".yml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--feature-gates", "packages=true"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Features.Get().GentleForce)
		assert.True(t, cli.Features.Get().Packages)
	})

	t.Run("CLI overrides config per key", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfig(t, fixtureFeatureGentleForce)

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".yaml", yaml.Decode).
			RegisterDecoder(".yml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--feature-gates", "gentle-force=false"})

		err := app.Run()

		assert.NoError(t, err)
		assert.False(t, cli.Features.Get().GentleForce)
	})

	t.Run("CLI same-tier later token overrides earlier token in input sequence", func(t *testing.T) {
		t.Parallel()

		var cli1 featureTestCLI

		app1 := conga.New(&cli1).
			Name("task").
			EnableFeatures().
			Args([]string{"--feature-gates", "gentle_force=false,gentle-force=true"})

		err1 := app1.Run()

		assert.NoError(t, err1)
		assert.True(t, cli1.Features.Get().GentleForce)

		var cli2 featureTestCLI

		app2 := conga.New(&cli2).
			Name("task").
			EnableFeatures().
			Args([]string{"--feature-gates", "gentle-force=true,gentle_force=false"})

		err2 := app2.Run()

		assert.NoError(t, err2)
		assert.False(t, cli2.Features.Get().GentleForce)
	})

	t.Run("why table attributes the canonical key to the CLI tier", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfig(t, fixtureFeatureGentleForce)

		var buffer bytes.Buffer

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			RegisterDecoder(".yaml", yaml.Decode).
			RegisterDecoder(".yml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Stdout(&buffer).
			EnableFeatures().
			EnableWhy().
			Args([]string{"--feature-gates", "gentle-force=false", "--why"})

		err := app.Run()

		assert.NoError(t, err)

		_, featuresSection, found := strings.Cut(buffer.String(), "Features:")
		assert.True(t, found)

		var gentleForceRows []string

		for line := range strings.SplitSeq(featuresSection, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "gentle-force") {
				gentleForceRows = append(gentleForceRows, line)
			}
		}

		assert.Equal(t, []string{"  gentle-force   false   cli"}, gentleForceRows)
	})

	t.Run("CLI override of a config key masks its invalid value", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfig(t, fixtureFeatureInvalidValue)

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".yaml", yaml.Decode).
			RegisterDecoder(".yml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--feature-gates", "syntax=1"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 1, cli.Features.Get().Syntax)
	})

	t.Run("unknown config key errors even when CLI sets the flag", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfig(t, fixtureFeatureTypo)

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".yaml", yaml.Decode).
			RegisterDecoder(".yml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--feature-gates", "packages=true"})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `unknown feature "GNTLE_FORCCE" in section "experiments"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf("config file %q, line 2, column 3", configPath)}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
	})
}

func TestFeature_MergesEnvAboveConfig(t *testing.T) {
	t.Setenv("CONGA_TEST_TASK_X_FEATURES", "packages=true")

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	assert.NoError(t, os.WriteFile(configPath, fixtureFeatureGentleForce, 0o600))

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Features.Get().GentleForce)
	assert.True(t, cli.Features.Get().Packages)
}

// featureCascadeCLI exercises feature gates against cascading config files.
type featureCascadeCLI struct {
	ConfigFile conga.ConfigFile `help:"Config file" multi:"true"`

	Features conga.Features[featureExperiments] `config:"experiments" env:"CONGA_TEST_TASK_X_FEATURES" flag:"feature-gates"`

	ForceAll conga.OptionalFlag[bool] `feature:"gentle-force" help:"Forces all dependent tasks"`

	Ran            bool
	ActiveGentle   bool
	ActivePackages bool
}

func (cli *featureCascadeCLI) Run(_ context.Context, _ *conga.Session) error {
	cli.Ran = true
	cli.ActiveGentle = cli.Features.Get().GentleForce
	cli.ActivePackages = cli.Features.Get().Packages

	return nil
}

// TestFeature_CascadingConfigMergesPerKey pins that feature gates merge key
// by key across cascading config files: a gate enabled only in a lower file
// survives alongside gates from higher files.
func TestFeature_CascadingConfigMergesPerKey(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	sysPath := filepath.Join(tempDir, "sys.yml")
	localPath := filepath.Join(tempDir, "local.yml")

	assert.NoError(t, os.WriteFile(sysPath, fixtureFeatureCascadeSys, 0o600))
	assert.NoError(t, os.WriteFile(localPath, fixtureFeatureCascadeLocal, 0o600))

	var cli featureCascadeCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigPaths(localPath, sysPath), conga.ConfigCascading()).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.ActiveGentle)
	assert.True(t, cli.ActivePackages)
}

// TestFeature_CascadingConfigNearestFileWinsGate pins that a gate declared by
// two cascading files resolves to the nearest file.
func TestFeature_CascadingConfigNearestFileWinsGate(t *testing.T) {
	t.Parallel()

	sysPath := filepath.Join(t.TempDir(), "sys.yml")
	assert.NoError(t, os.WriteFile(sysPath, fixtureFeatureCascadeSys, 0o600))

	// The local tier re-declares the sys file's gate with the opposite value.
	localPath := writeConfigFile(t, `{"experiments": {"gentle-force": "false", "packages": "true"}}`)

	var cli featureCascadeCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yml", yaml.Decode).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(localPath, sysPath), conga.ConfigCascading()).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.False(t, cli.ActiveGentle)
	assert.True(t, cli.ActivePackages)
}

// TestFeature_CascadingConfigEnvOverridesPerKey pins that the feature
// environment variable overrides one cascaded gate key without dropping the
// files' remaining gates.
func TestFeature_CascadingConfigEnvOverridesPerKey(t *testing.T) {
	t.Setenv("CONGA_TEST_TASK_X_FEATURES", "gentle-force=false")

	tempDir := t.TempDir()
	sysPath := filepath.Join(tempDir, "sys.yml")
	localPath := filepath.Join(tempDir, "local.yml")

	assert.NoError(t, os.WriteFile(sysPath, fixtureFeatureCascadeSys, 0o600))
	assert.NoError(t, os.WriteFile(localPath, fixtureFeatureCascadeLocal, 0o600))

	var cli featureCascadeCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigPaths(localPath, sysPath), conga.ConfigCascading()).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.False(t, cli.ActiveGentle)
	assert.True(t, cli.ActivePackages)
}

// TestFeature_CascadingConfigCLIOverridesPerKey pins that the feature CLI flag
// overrides one cascaded gate key without dropping the files' remaining gates.
func TestFeature_CascadingConfigCLIOverridesPerKey(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	sysPath := filepath.Join(tempDir, "sys.yml")
	localPath := filepath.Join(tempDir, "local.yml")

	assert.NoError(t, os.WriteFile(sysPath, fixtureFeatureCascadeSys, 0o600))
	assert.NoError(t, os.WriteFile(localPath, fixtureFeatureCascadeLocal, 0o600))

	var cli featureCascadeCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigPaths(localPath, sysPath), conga.ConfigCascading()).
		Args([]string{"--feature-gates", "packages=false"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.ActiveGentle)
	assert.False(t, cli.ActivePackages)
}

// TestFeature_CascadingConfigGateOffPrunesFlag pins that a gate turned off by
// the nearest cascading file prunes the gated flag's CLI invocation.
func TestFeature_CascadingConfigGateOffPrunesFlag(t *testing.T) {
	t.Parallel()

	sysPath := filepath.Join(t.TempDir(), "sys.yml")
	assert.NoError(t, os.WriteFile(sysPath, fixtureFeatureCascadeSys, 0o600))

	// The local tier turns the gate off.
	localPath := writeConfigFile(t, `{"experiments": {"gentle-force": "false"}}`)

	var cli featureCascadeCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yml", yaml.Decode).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(localPath, sysPath), conga.ConfigCascading()).
		Args([]string{"--force-all"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `flag --force-all requires feature "gentle-force"`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

// TestFeature_CascadingConfigRestrictsPrunedConfigKey pins that a gated-off
// flag's config key in a cascading file still fails the run instead of being
// silently ignored.
func TestFeature_CascadingConfigRestrictsPrunedConfigKey(t *testing.T) {
	t.Parallel()

	sysPath := filepath.Join(t.TempDir(), "sys.yml")
	assert.NoError(t, os.WriteFile(sysPath, fixtureFeatureCascadeSys, 0o600))

	// The local tier turns the gate off and declares the gated flag's key.
	localPath := writeConfigFile(t, `{"experiments": {"gentle-force": "false"}, "force-all": true}`)

	var cli featureCascadeCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yml", yaml.Decode).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(localPath, sysPath), conga.ConfigCascading()).
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `flag --force-all requires feature "gentle-force"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 44", localPath)}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeature_EnvSpellingLosesToCLI(t *testing.T) {
	t.Setenv("CONGA_TEST_TASK_X_FEATURES", "gentle_force=true")

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"--feature-gates", "gentle-force=false"})

	err := app.Run()

	assert.NoError(t, err)
	assert.False(t, cli.Features.Get().GentleForce)
	assert.Equal(t, conga.SourceCLI, cli.Features.Source())
}

type featureRootOnlyCLI struct {
	Sub conga.Command[featureRootOnlySub] `summary:"Sub"`
}

type featureRootOnlySub struct {
	Features conga.Features[featureExperiments]
}

func (s *featureRootOnlySub) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

func TestFeature_RootOnly(t *testing.T) {
	t.Parallel()

	var cli featureRootOnlyCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"sub"})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `struct featureRootOnlySub field Features: conga.Features must be declared on the root command struct`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

type featureShadowedDescendantCLI struct {
	Features conga.Features[featureExperiments] `flag:"gates"`

	Sub conga.Command[featureShadowedDescendantSub] `summary:"Sub"`
}

type featureShadowedDescendantSub struct {
	Gates conga.OptionalFlag[bool] `help:"Descendant gates"`
}

func (c *featureShadowedDescendantSub) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

func TestFeature_CLIExposedFlagShadowedByDescendant(t *testing.T) {
	t.Parallel()

	var cli featureShadowedDescendantCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures()

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `struct featureShadowedDescendantSub field Gates: duplicate flag --gates`, err.Error())
	assert.Equal(t, `already declared by struct featureShadowedDescendantCLI field Features on an ancestor command`, errlines.Note(err))
}

type featureNoCLIDescendantCLI struct {
	Features conga.Features[featureExperiments]

	Sub conga.Command[featureNoCLIDescendantSub] `summary:"Sub"`
}

type featureNoCLIDescendantSub struct {
	Features conga.OptionalFlag[bool] `help:"Child features flag"`

	Ran bool
}

func (c *featureNoCLIDescendantSub) Run(ctx context.Context, session *conga.Session) error {
	c.Ran = true

	return nil
}

func TestFeature_DefaultContainerDoesNotReserveDescendantFlag(t *testing.T) {
	t.Parallel()

	var cli featureNoCLIDescendantCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"sub", "--features"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Sub.Get().Features.Get())
	assert.True(t, cli.Sub.Get().Ran)
	assert.False(t, cli.Features.Changed())
}

type featureDuplicateCLI struct {
	Features conga.Features[featureDuplicateSet]
}

type featureDuplicateSet struct {
	First  bool `name:"dup"`
	Second bool `name:"dup"`
}

func TestFeature_DuplicateName(t *testing.T) {
	t.Parallel()

	app := conga.New[featureDuplicateCLI]().Name("task").
		EnableFeatures()

	err := app.Run()
	assert.Error(t, err)
	assert.Equal(t, `struct featureDuplicateSet field Second: duplicate feature "dup"`, err.Error())
	assert.Equal(t, `already declared by field First`, errlines.Note(err))
}

func TestFeature_FlagGating_Disabled(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"--force-all"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `flag --force-all requires feature "gentle-force"`, err.Error())
}

func TestFeature_FlagGating_EnabledViaCLI(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"--feature-gates", "gentle-force=true", "--force-all"})

	err := app.Run()
	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.True(t, cli.ForceAll.Get())
	assert.True(t, cli.ActiveGentle)
}

func TestFeature_FlagGating_EnabledViaEnv(t *testing.T) {
	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"--force-all"})

	t.Setenv("CONGA_TEST_TASK_X_FEATURES", "gentle-force=true")

	err := app.Run()
	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.True(t, cli.ForceAll.Get())
	assert.True(t, cli.ActiveGentle)
}

func TestFeature_SubcommandGating_EnabledViaEnv(t *testing.T) {
	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"package", "--name", "lib"})

	t.Setenv("CONGA_TEST_TASK_X_FEATURES", "packages=true")

	err := app.Run()
	assert.NoError(t, err)
	assert.True(t, cli.Package.Get().Ran)
}

type featureDerivedEnvCLI struct {
	Features conga.Features[featureExperiments] `flag:"feature-gates"`

	ForceAll conga.OptionalFlag[bool] `feature:"gentle-force" help:"Forces all dependent tasks"`

	Ran bool
}

func (c *featureDerivedEnvCLI) Run(ctx context.Context, session *conga.Session) error {
	c.Ran = true

	return nil
}

// TestFeature_AppEnvPrefixNeverTouchesFeatures pins the env-tier isolation of
// the Features container: the application-level EnvPrefix applies to normal
// flags only, so a derived combined map variable like CONGA_TEST_TASK_X_FEATURE_GATES
// never reaches feature resolution, and a gated flag stays inactive.
func TestFeature_AppEnvPrefixNeverTouchesFeatures(t *testing.T) {
	var cli featureDerivedEnvCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		EnvPrefix("CONGA_TEST_TASK_X").
		Args([]string{"--force-all"})

	t.Setenv("CONGA_TEST_TASK_X_FEATURE_GATES", "gentle-force=true")

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `flag --force-all requires feature "gentle-force"`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.False(t, cli.ForceAll.IsSet())
	assert.False(t, cli.ForceAll.Get())
}

// TestFeature_EnvForInactiveGatedFlag_Ignored pins the environment-tier
// asymmetry: pruning removes a gated flag from the schema before environment
// binding, so a variable targeting it is silently ignored while a config key
// naming it is rejected.
func TestFeature_EnvForInactiveGatedFlag_Ignored(t *testing.T) {
	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		EnvPrefix("CONGA_TEST_TASK_X").
		Args([]string{})

	t.Setenv("CONGA_TEST_TASK_X_FORCE_ALL", "true")

	err := app.Run()
	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.False(t, cli.ForceAll.IsSet())
	assert.False(t, cli.ForceAll.Get())
}

// fieldEnvExperiments mirrors task's experiment surface: plain feature fields
// whose environment variables derive from the container's envprefix.
type fieldEnvExperiments struct {
	GentleForce   bool `help:"Forces all dependent tasks"`
	Packages      bool `help:"Manage Taskfile packages"`
	EnvPrecedence bool `help:"Taskfile env entries override the inherited environment"`
	Syntax        int  `enum:"1,2"                                                     help:"Syntax version (0 = off)"`
}

type featureFieldEnvCLI struct {
	Features conga.Features[fieldEnvExperiments] `config:"experiments" envprefix:"CONGA_TEST_TASK_X" flag:"feature-gates"`

	ForceAll conga.OptionalFlag[bool] `feature:"gentle-force" help:"Forces all dependent tasks"`

	Ran              bool
	ActiveGentle     bool
	ActivePrecedence bool
	ResolvedSyntax   int
}

func (c *featureFieldEnvCLI) Run(ctx context.Context, session *conga.Session) error {
	c.Ran = true
	c.ActiveGentle = c.Features.Get().GentleForce
	c.ActivePrecedence = c.Features.Get().EnvPrecedence
	c.ResolvedSyntax = c.Features.Get().Syntax

	return nil
}

// fieldEnvOverrideSet mixes explicit env tags, an excluded field, and an
// untagged field that keeps deriving from the container prefix.
type fieldEnvOverrideSet struct {
	GentleForce bool `env:"CONGA_TEST_CUSTOM_FORCE"   help:"Forces all dependent tasks"`
	Excluded    bool `env:"-"                         help:"CLI and config only"`
	Packages    bool `help:"Manage Taskfile packages"`
}

type featureFieldEnvOverrideCLI struct {
	Features conga.Features[fieldEnvOverrideSet] `envprefix:"CONGA_TEST_TASK_X" flag:"feature-gates"`

	ForceAll conga.OptionalFlag[bool] `feature:"gentle-force" help:"Forces all dependent tasks"`

	Ran            bool
	ActiveGentle   bool
	ActivePackages bool
	ActiveExcluded bool
}

func (c *featureFieldEnvOverrideCLI) Run(ctx context.Context, session *conga.Session) error {
	c.Ran = true
	c.ActiveGentle = c.Features.Get().GentleForce
	c.ActivePackages = c.Features.Get().Packages
	c.ActiveExcluded = c.Features.Get().Excluded

	return nil
}

type featureFieldEnvStandaloneCLI struct {
	Features conga.Features[fieldEnvOverrideSet] `flag:"feature-gates"`

	ForceAll conga.OptionalFlag[bool] `feature:"gentle-force" help:"Forces all dependent tasks"`

	Ran          bool
	ActiveGentle bool
}

func (c *featureFieldEnvStandaloneCLI) Run(ctx context.Context, session *conga.Session) error {
	c.Ran = true
	c.ActiveGentle = c.Features.Get().GentleForce

	return nil
}

// fieldEnvDefaultSet gives one feature a non-zero default so an environment
// override of the base value is observable.
type fieldEnvDefaultSet struct {
	GentleForce bool `default:"true" help:"Forces all dependent tasks"`
}

type featureFieldEnvDefaultCLI struct {
	Features conga.Features[fieldEnvDefaultSet] `envprefix:"CONGA_TEST_TASK_X" flag:"feature-gates"`

	Ran          bool
	ActiveGentle bool
}

func (c *featureFieldEnvDefaultCLI) Run(ctx context.Context, session *conga.Session) error {
	c.Ran = true
	c.ActiveGentle = c.Features.Get().GentleForce

	return nil
}

// featureFieldEnvSplitPrefixCLI splits the prefixes: the application prefix
// drives normal flags while the container envprefix drives features, so the
// two derivation namespaces coexist without colliding.
type featureFieldEnvSplitPrefixCLI struct {
	Features conga.Features[fieldEnvExperiments] `envprefix:"CONGA_TEST_TASK_X" flag:"feature-gates"`

	Port     conga.OptionalFlag[int]  `help:"Port"`
	ForceAll conga.OptionalFlag[bool] `feature:"gentle-force" help:"Forces all dependent tasks"`

	Ran          bool
	ActiveGentle bool
	PortValue    int
}

func (c *featureFieldEnvSplitPrefixCLI) Run(ctx context.Context, session *conga.Session) error {
	c.Ran = true
	c.ActiveGentle = c.Features.Get().GentleForce
	c.PortValue = c.Port.Get()

	return nil
}

// featureCombinedEnvCLI declares multiple combined-map variables so the
// winning variable can be distinguished from the declaration list.
type featureCombinedEnvCLI struct {
	Features conga.Features[featureExperiments] `env:"CONGA_TEST_GATES_A,CONGA_TEST_GATES_B" flag:"feature-gates"`
}

func (c *featureCombinedEnvCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

// TestFeature_FieldEnv_DerivedFromContainerEnvPrefix pins that the container
// envprefix derives one variable per feature with no field tags at all.
func TestFeature_FieldEnv_DerivedFromContainerEnvPrefix(t *testing.T) {
	var cli featureFieldEnvCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"--force-all"})

	t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "1")

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.True(t, cli.ActiveGentle)
	assert.True(t, cli.ForceAll.Get())
}

// TestFeature_FieldEnv_IntLevelViaEnv pins that a leveled integer feature
// resolves through its derived variable.
func TestFeature_FieldEnv_IntLevelViaEnv(t *testing.T) {
	var cli featureFieldEnvCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{})

	t.Setenv("CONGA_TEST_TASK_X_SYNTAX", "2")

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.Equal(t, 2, cli.ResolvedSyntax)
}

// TestFeature_FieldEnv_ExplicitOverride pins that an explicit field env tag
// replaces the derived variable and the derived name stops binding.
func TestFeature_FieldEnv_ExplicitOverride(t *testing.T) {
	t.Run("explicit variable binds", func(t *testing.T) {
		var cli featureFieldEnvOverrideCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{"--force-all"})

		t.Setenv("CONGA_TEST_CUSTOM_FORCE", "1")

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.ActiveGentle)
		assert.True(t, cli.ForceAll.Get())
	})

	t.Run("derived name no longer binds", func(t *testing.T) {
		var cli featureFieldEnvOverrideCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{})

		t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "1")

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Ran)
		assert.False(t, cli.ActiveGentle)
	})
}

// TestFeature_FieldEnv_ExcludedOptOut pins that env:"-" on a feature field
// removes its variable while untagged siblings keep deriving.
func TestFeature_FieldEnv_ExcludedOptOut(t *testing.T) {
	var cli featureFieldEnvOverrideCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{})

	t.Setenv("CONGA_TEST_TASK_X_EXCLUDED", "1")
	t.Setenv("CONGA_TEST_TASK_X_PACKAGES", "1")

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.True(t, cli.ActivePackages)
	assert.False(t, cli.ActiveExcluded)
}

// TestFeature_FieldEnv_Standalone pins that field env tags bind without any
// container tag: explicit names work and untagged fields stay env-free.
func TestFeature_FieldEnv_Standalone(t *testing.T) {
	t.Run("explicit variable binds", func(t *testing.T) {
		var cli featureFieldEnvStandaloneCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{"--force-all"})

		t.Setenv("CONGA_TEST_CUSTOM_FORCE", "1")

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.ActiveGentle)
		assert.True(t, cli.ForceAll.Get())
	})

	t.Run("untagged field binds nothing", func(t *testing.T) {
		var cli featureFieldEnvStandaloneCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{})

		t.Setenv("CONGA_TEST_TASK_X_PACKAGES", "1")

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Ran)
		assert.False(t, cli.ActiveGentle)
	})
}

// TestFeature_EnvSurfaceAbsentByDefault pins that a container without env or
// envprefix binds no environment variable: the combined-map spelling is
// ignored and the gate stays off.
func TestFeature_EnvSurfaceAbsentByDefault(t *testing.T) {
	var cli featureDerivedEnvCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"--force-all"})

	t.Setenv("CONGA_TEST_TASK_X_FEATURE_GATES", "gentle-force=true")

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `flag --force-all requires feature "gentle-force"`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.False(t, cli.ForceAll.Get())
}

// TestFeature_ContainerEnvAndPrefixConflict pins the env/envprefix
// exclusivity: the two tags name different env surfaces and fail schema build.
func TestFeature_ContainerEnvAndPrefixConflict(t *testing.T) {
	t.Parallel()

	type conflictingSet struct {
		Enabled bool
	}

	var cli struct {
		Features conga.Features[conflictingSet] `env:"CONGA_TEST_FEATURES" envprefix:"CONGA_TEST_"`
	}

	app := conga.New(&cli).Name("task").EnableFeatures().Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `struct (root) field Features: tag "env" and tag "envprefix" cannot both be declared on a conga.Features container`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

// TestFeature_FieldEnvWithContainerEnvConflict pins the one-env-surface rule:
// field env tags under a combined-map container fail schema build.
func TestFeature_FieldEnvWithContainerEnvConflict(t *testing.T) {
	t.Parallel()

	type conflictingSet struct {
		Enabled bool `env:"CONGA_TEST_TASK_X_ENABLED"`
	}

	var cli struct {
		Features conga.Features[conflictingSet] `env:"CONGA_TEST_FEATURES"`
	}

	app := conga.New(&cli).Name("task").EnableFeatures().Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `struct (root) field Features: feature field Enabled tag "env" conflicts with the Features container's "env" tag`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `use "envprefix" on the Features container for per-feature variables`, errlines.Hint(err))
}

// TestFeature_FieldEnv_MultipleNamesFirstSetWins pins the flag-convention
// multi-name rule: the first set variable wins and an empty variable falls
// through to the next name.
func TestFeature_FieldEnv_MultipleNamesFirstSetWins(t *testing.T) {
	type multiNameSet struct {
		GentleForce bool `env:"CONGA_TEST_PRIMARY_FORCE,CONGA_TEST_SECOND_FORCE"`
	}

	t.Run("first set variable wins", func(t *testing.T) {
		var cli struct {
			noopRunner

			Features conga.Features[multiNameSet]
		}

		app := conga.New(&cli).Name("task").EnableFeatures().Args([]string{})

		t.Setenv("CONGA_TEST_PRIMARY_FORCE", "false")
		t.Setenv("CONGA_TEST_SECOND_FORCE", "true")

		err := app.Run()

		assert.NoError(t, err)
		assert.False(t, cli.Features.Get().GentleForce)
	})

	t.Run("empty first variable falls through", func(t *testing.T) {
		var cli struct {
			noopRunner

			Features conga.Features[multiNameSet]
		}

		app := conga.New(&cli).Name("task").EnableFeatures().Args([]string{})

		t.Setenv("CONGA_TEST_PRIMARY_FORCE", "")
		t.Setenv("CONGA_TEST_SECOND_FORCE", "true")

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Features.Get().GentleForce)
	})
}

// TestFeature_FieldEnv_OverridesConfig pins the ladder: the per-feature env
// tier overrides the configuration tier for the same key.
func TestFeature_FieldEnv_OverridesConfig(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureGentleForce, 0o600)
	assert.NoError(t, err)

	var cli featureFieldEnvCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "false")

	err = app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.False(t, cli.ActiveGentle)
}

// TestFeature_FieldEnv_SparseMergeWithConfig pins the key-by-key merge: the
// env tier enables one key while the config tier enables another.
func TestFeature_FieldEnv_SparseMergeWithConfig(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeaturePackages, 0o600)
	assert.NoError(t, err)

	var cli featureFieldEnvCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "1")

	err = app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.True(t, cli.ActiveGentle)
	assert.True(t, cli.Features.Get().Packages)
	assert.Equal(t, conga.SourceEnv, cli.Features.Source())
	assert.Equal(t, "CONGA_TEST_TASK_X_GENTLE_FORCE", cli.Features.SourceDetail())
}

// TestFeature_FieldEnv_OverridesDefault pins that a per-feature env variable
// overrides the field default.
func TestFeature_FieldEnv_OverridesDefault(t *testing.T) {
	var cli featureFieldEnvDefaultCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{})

	t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "false")

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.False(t, cli.ActiveGentle)
	assert.Equal(t, conga.SourceEnv, cli.Features.Source())
}

// TestFeature_FieldEnv_CliWinsOneKeyEnvAnother pins that CLI and per-feature
// env contributions land on different keys: the CLI key wins and the env key
// stands.
func TestFeature_FieldEnv_CliWinsOneKeyEnvAnother(t *testing.T) {
	var cli featureFieldEnvOverrideCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"--feature-gates", "packages=false"})

	t.Setenv("CONGA_TEST_TASK_X_PACKAGES", "1")
	t.Setenv("CONGA_TEST_CUSTOM_FORCE", "1")

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.False(t, cli.ActivePackages)
	assert.True(t, cli.ActiveGentle)
}

// TestFeature_FieldEnv_EmptyValueFallsThroughToConfig pins that an empty env
// variable is unset: the configuration tier's value survives.
func TestFeature_FieldEnv_EmptyValueFallsThroughToConfig(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureGentleForce, 0o600)
	assert.NoError(t, err)

	var cli featureFieldEnvCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "")

	err = app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.True(t, cli.ActiveGentle)
}

// TestFeature_FieldEnv_CliBeatsEnv pins the top of the ladder: a command-line
// map key overrides the per-feature variable for that key.
func TestFeature_FieldEnv_CliBeatsEnv(t *testing.T) {
	var cli featureFieldEnvCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"--feature-gates", "gentle-force=false"})

	t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "1")

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.False(t, cli.ActiveGentle)
}

// TestFeature_FieldEnv_CliBeatsEnvWithRegisteredStringParser pins that a
// parser registered for string, which makes ordinary string maps parse their
// keys and values, does not do so for the engine-owned feature map, where CLI
// keys stay ahead of env values.
func TestFeature_FieldEnv_CliBeatsEnvWithRegisteredStringParser(t *testing.T) {
	var cli featureFieldEnvCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterType(func(raw string) (string, error) { return raw, nil }).
		Args([]string{"--feature-gates", "gentle-force=false"})

	t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "1")

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.False(t, cli.ActiveGentle)
}

// TestFeature_CombinedEnv_InvalidValueErrorUnderWhy pins the same attribution
// when the run also enables --why reporting.
func TestFeature_CombinedEnv_InvalidValueErrorUnderWhy(t *testing.T) {
	var (
		buffer bytes.Buffer
		cli    featureTestCLI
	)

	app := conga.New(&cli).
		Name("task").
		Stdout(&buffer).
		EnableFeatures().
		EnableWhy().
		Args([]string{"--why"})

	t.Setenv("CONGA_TEST_TASK_X_FEATURES", "syntax=3")

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `invalid value "3" for feature "syntax"`, err.Error())
	assert.Equal(t, []string{"environment variable CONGA_TEST_TASK_X_FEATURES"}, errlines.Origins(err))
	assert.Equal(t, `accepted values: 0, 1, 2`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, "", buffer.String())
}

// TestFeature_CombinedEnv_InvalidValueNamesWinningVariable pins that the
// diagnostic names the environment variable that supplied the map, not every
// variable the container declares.
func TestFeature_CombinedEnv_InvalidValueNamesWinningVariable(t *testing.T) {
	var cli featureCombinedEnvCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{})

	t.Setenv("CONGA_TEST_GATES_A", "")
	t.Setenv("CONGA_TEST_GATES_B", "syntax=3")

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `invalid value "3" for feature "syntax"`, err.Error())
	assert.Equal(t, []string{"environment variable CONGA_TEST_GATES_B"}, errlines.Origins(err))
	assert.Equal(t, `accepted values: 0, 1, 2`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

// TestFeature_FieldEnv_SourceReporting pins the container accessors when only
// per-feature env variables supply values.
func TestFeature_FieldEnv_SourceReporting(t *testing.T) {
	var cli featureFieldEnvCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{})

	t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "1")

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, conga.SourceEnv, cli.Features.Source())
	assert.Equal(t, "CONGA_TEST_TASK_X_GENTLE_FORCE", cli.Features.SourceDetail())
	assert.True(t, cli.Features.IsSet())
	assert.True(t, cli.Features.Changed())
}

// TestFeature_FieldEnv_SourceDetailJoinsVariables pins that an env-only map
// reports every contributing variable in declaration order as its source
// detail.
func TestFeature_FieldEnv_SourceDetailJoinsVariables(t *testing.T) {
	var cli featureFieldEnvOverrideCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{})

	t.Setenv("CONGA_TEST_CUSTOM_FORCE", "1")
	t.Setenv("CONGA_TEST_TASK_X_PACKAGES", "1")

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, conga.SourceEnv, cli.Features.Source())
	assert.Equal(t, "CONGA_TEST_CUSTOM_FORCE, CONGA_TEST_TASK_X_PACKAGES", cli.Features.SourceDetail())
}

// TestFeature_FieldEnv_CoexistsWithAppPrefix pins that the application prefix
// and the container envprefix coexist: normal flags derive from the
// application prefix, features from the container prefix, and no collision is
// reported.
func TestFeature_FieldEnv_CoexistsWithAppPrefix(t *testing.T) {
	var cli featureFieldEnvSplitPrefixCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		EnvPrefix("CONGA_TEST").
		Args([]string{"--force-all"})

	t.Setenv("CONGA_TEST_PORT", "8080")
	t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "1")

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.True(t, cli.ActiveGentle)
	assert.Equal(t, 8080, cli.PortValue)
}

// featureEnvSingleSet carries one explicitly env-tagged feature for the
// feature-vs-flag collision tests.
type featureEnvSingleSet struct {
	Enabled bool `env:"CONGA_TEST_SHARED_VAR"`
}

type featureEnvFlagDupCLI struct {
	Features conga.Features[featureEnvSingleSet]

	Port conga.OptionalFlag[int] `env:"CONGA_TEST_SHARED_VAR" help:"Port"`
}

func (c *featureEnvFlagDupCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

// featureEnvDerivedFlagSet names the variable the plain --port flag derives
// from the application prefix.
type featureEnvDerivedFlagSet struct {
	Enabled bool `env:"CONGA_TEST_TASK_X_PORT"`
}

type featureEnvDerivedFlagCLI struct {
	Features conga.Features[featureEnvDerivedFlagSet]

	Port conga.OptionalFlag[int] `help:"Port"`
}

func (c *featureEnvDerivedFlagCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type featureEnvMapDupCLI struct {
	Features conga.Features[featureExperiments] `env:"CONGA_TEST_SHARED_MAP_VAR" flag:"feature-gates"`

	Port conga.OptionalFlag[int] `env:"CONGA_TEST_SHARED_MAP_VAR" help:"Port"`
}

func (c *featureEnvMapDupCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type featureEnvSubSet struct {
	Enabled bool `env:"CONGA_TEST_SUB_CONGA_TEST_SHARED_VAR"`
}

type featureEnvSubcommand struct {
	Name conga.OptionalFlag[string] `env:"CONGA_TEST_SUB_CONGA_TEST_SHARED_VAR" help:"Name"`
}

func (c *featureEnvSubcommand) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type featureEnvSubCLI struct {
	Features conga.Features[featureEnvSubSet]

	Sub conga.Command[featureEnvSubcommand] `summary:"Sub"`
}

func (c *featureEnvSubCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

// TestFeature_FieldEnv_CollisionTests pins the env-name collision validator:
// two feature fields resolving to one variable, or a feature variable a flag
// also binds, fail schema build with a self-describing error.
func TestFeature_FieldEnv_CollisionTests(t *testing.T) {
	t.Parallel()

	t.Run("duplicate fields in one container", func(t *testing.T) {
		t.Parallel()

		var cli struct {
			Features conga.Features[struct {
				First  bool `env:"CONGA_TEST_SHARED_VAR"`
				Second bool `env:"CONGA_TEST_SHARED_VAR"`
			}]
		}

		app := conga.New(&cli).Name("task").EnableFeatures().Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `struct (root) field Features: environment variable "CONGA_TEST_SHARED_VAR" is bound by both feature "first" and feature "second"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("explicit field variable collides with a derived sibling", func(t *testing.T) {
		t.Parallel()

		var cli struct {
			Features conga.Features[struct {
				First  bool `env:"CONGA_TEST_TASK_X_SECOND"`
				Second bool
			}] `envprefix:"CONGA_TEST_TASK_X_"`
		}

		app := conga.New(&cli).Name("task").EnableFeatures().Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `struct (root) field Features: environment variable "CONGA_TEST_TASK_X_SECOND" is bound by both feature "first" and feature "second"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("field variable collides with a flag variable", func(t *testing.T) {
		t.Parallel()

		var cli featureEnvFlagDupCLI

		app := conga.New(&cli).Name("task").EnableFeatures().Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct featureEnvFlagDupCLI field Features: environment variable "CONGA_TEST_SHARED_VAR" is bound by both feature "enabled" and flag --port`, err.Error())
	})

	t.Run("field variable collides with a derived flag variable", func(t *testing.T) {
		t.Parallel()

		var cli featureEnvDerivedFlagCLI

		app := conga.New(&cli).Name("task").EnableFeatures().EnvPrefix("CONGA_TEST_TASK_X").Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `struct featureEnvDerivedFlagCLI field Features: environment variable "CONGA_TEST_TASK_X_PORT" is bound by both feature "enabled" and flag --port`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("combined map variable collides with a flag variable", func(t *testing.T) {
		t.Parallel()

		var cli featureEnvMapDupCLI

		app := conga.New(&cli).Name("task").EnableFeatures().Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `struct featureEnvMapDupCLI field Features: environment variable "CONGA_TEST_SHARED_MAP_VAR" is bound by both the feature map flag --feature-gates and flag --port`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("field variable collides with a subcommand flag variable", func(t *testing.T) {
		t.Parallel()

		var cli featureEnvSubCLI

		app := conga.New(&cli).Name("task").EnableFeatures().Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `struct featureEnvSubCLI field Features: environment variable "CONGA_TEST_SUB_CONGA_TEST_SHARED_VAR" is bound by both feature "enabled" and flag --name`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("flag variables do not collide with each other", func(t *testing.T) {
		t.Parallel()

		var cli struct {
			noopRunner

			Features conga.Features[struct{}]

			First  conga.OptionalFlag[int] `env:"CONGA_TEST_SHARED_FLAG" help:"First"`
			Second conga.OptionalFlag[int] `env:"CONGA_TEST_SHARED_FLAG" help:"Second"`
		}

		app := conga.New(&cli).Name("task").EnableFeatures().Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
	})
}

func TestFeature_FlagGating_EnabledViaConfig(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureGentleForce, 0o600)
	assert.NoError(t, err)

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--force-all"})

	err = app.Run()
	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.True(t, cli.ForceAll.Get())
	assert.True(t, cli.ActiveGentle)
}

func TestFeature_Config_TypoRejection(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureTypo, 0o600)
	assert.NoError(t, err)

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--force"})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `unknown feature "GNTLE_FORCCE" in section "experiments"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q, line 2, column 3", configPath)}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
}

func TestFeature_ConfigTypo_HelpStillRenders(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureTypo, 0o600)
	assert.NoError(t, err)

	var (
		buffer bytes.Buffer
		cli    featureTestCLI
	)

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Stdout(&buffer).
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--help"})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpFeaturesInactive, buffer.String())
}

func TestFeature_ConfigTypo_HelpSkipsGateChecks(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"experiments": {"gntle-force": true, "gentle-force": true, "packages": true}}`)

	run := func(t *testing.T, args ...string) string {
		t.Helper()

		var buffer bytes.Buffer

		app := conga.New[featureTestCLI]().
			Name("task").
			EnableFeatures().
			Stdout(&buffer).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args(args)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 0, app.ExitCode(err))

		return buffer.String()
	}

	t.Run("gated subcommand", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, goldenHelpFeatureConfigTypoPackage, run(t, "package", "--help"))
	})

	t.Run("gated flag", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, goldenHelpFeaturesInactive, run(t, "--force-all", "--help"))
	})
}

type featureGatedCompletionCLI struct {
	noopRunner

	Features conga.Features[featureExperiments] `config:"experiments" flag:"feature-gates"`

	Force conga.OptionalFlag[bool] `feature:"gentle-force" help:"Forces task execution"`
}

func TestFeature_ConfigError_CompletionScriptIgnoresGatedFlag(t *testing.T) {
	t.Parallel()

	run := func(t *testing.T, content string, args ...string) string {
		t.Helper()

		var buffer bytes.Buffer

		configPath := writeConfigFile(t, content)
		app := conga.New[featureGatedCompletionCLI]().
			Name("task").
			EnableFeatures().
			EnableCompletion().
			Stdout(&buffer).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args(args)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 0, app.ExitCode(err))

		return buffer.String()
	}

	script := run(t, `{"experiments": {"gentle-force": true}}`, "--completion", "bash")

	assert.Contains(t, script, "__complete bash")

	failedScript := run(t, `{"nope": 1, "experiments": {"gentle-force": true}}`, "--force", "--completion", "bash")
	assert.Equal(t, script, failedScript)
}

func TestFeature_ConfigTypo_ReportedBeforeLaterUnknownKey(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"experiments": {"gntle-force": true}, "nope": 1}`)

	app := conga.New[featureTestCLI]().
		Name("task").
		EnableFeatures().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `unknown feature "gntle-force" in section "experiments"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 18", configPath)}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
}

func TestFeature_ConfigTypo_IgnoresLaterFeatureSettings(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"experiments": {"packages": true, "gntle-force": true, "gentle-force": true}}`)

	t.Run("help keeps the settings before the typo", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[featureTestCLI]().
			Name("task").
			EnableFeatures().
			Stdout(&buffer).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpFeatureConfigTypoPackagesActive, buffer.String())
	})

	t.Run("completion ignores every setting of the file", func(t *testing.T) {
		t.Parallel()

		app := conga.New[featureTestCLI]().
			Name("task").
			EnableCompletion().
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath))

		result, _ := app.CompleteForShell("bash", []string{""})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--feature-gates", "--force", "--legacy", "--help", "--version", "-f"}, values)
	})
}

func TestFeature_ConfigTypo_FileErrorBeatsCommandLineUnknownFeature(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"experiments": {"gntle-force": true}}`)

	app := conga.New[featureTestCLI]().
		Name("task").
		EnableFeatures().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--feature-gates", "aaa=true"})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `unknown feature "gntle-force" in section "experiments"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 18", configPath)}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
}

func TestFeature_ConfigTypo_KeepsSuggestionOfGatedFlag(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"experiments": {"gntle-force": true}}`)

	app := conga.New[featureTestCLI]().
		Name("task").
		EnableFeatures().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--force-al"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `unknown flag "--force-al"`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `did you mean "--force-all"?`, errlines.Hint(err))
}

func TestFeature_ConfigTypo_VersionStillRenders(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureTypo, 0o600)
	assert.NoError(t, err)

	var (
		buffer bytes.Buffer
		cli    featureTestCLI
	)

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Stdout(&buffer).
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--version"})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("task has version dev built with %s\n", runtime.Version()), buffer.String())
}

func TestFeature_ConfigTypo_WhyRendersReport(t *testing.T) {
	t.Chdir(t.TempDir())

	assert.NoError(t, os.WriteFile("typo.yaml", fixtureFeatureTypo, 0o600))

	var (
		buffer bytes.Buffer
		cli    featureTestCLI
	)

	app := conga.New(&cli).
		Name("task").
		Stdout(&buffer).
		EnableFeatures().
		EnableWhy().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit("typo.yaml")).
		Args([]string{"--why"})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `unknown feature "GNTLE_FORCCE" in section "experiments"`, err.Error())
	assert.Equal(t, []string{`config file "typo.yaml", line 2, column 3`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
	assert.Equal(t, goldenWhyFeatureConfigTypo, buffer.String())
}

// TestFeature_Why_RejectedValueErrors pins that invalid feature values or unknown
// feature names return errors even when --why is passed.
func TestFeature_Why_RejectedValueErrors(t *testing.T) {
	t.Parallel()

	t.Run("invalid value returns error", func(t *testing.T) {
		t.Parallel()

		var (
			buffer bytes.Buffer
			cli    featureTestCLI
		)

		app := conga.New(&cli).
			Name("task").
			Stdout(&buffer).
			EnableFeatures().
			EnableWhy().
			Args([]string{"--feature-gates", "syntax=9", "--why"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, `invalid value "9" for feature "syntax"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, `accepted values: 0, 1, 2`, errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, "", buffer.String())
	})

	t.Run("unknown key returns error", func(t *testing.T) {
		t.Parallel()

		var (
			buffer bytes.Buffer
			cli    featureTestCLI
		)

		app := conga.New(&cli).
			Name("task").
			Stdout(&buffer).
			EnableFeatures().
			EnableWhy().
			Args([]string{"--feature-gates", "gentle-forse=true", "--why"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, `unknown feature "gentle-forse"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
		assert.Equal(t, "", buffer.String())
	})
}

type featureLaterFlagCLI struct {
	Features conga.Features[featureExperiments] `flag:"feature-gates"`

	Package conga.Command[featurePackageSubcommand] `feature:"packages"`
	Deploy  conga.Command[featureLaterFlagDeploy]
}

type featureLaterFlagDeploy struct {
	Force conga.OptionalFlag[bool]
}

func (c *featureLaterFlagDeploy) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

// The gate is typed after a flag that only the later command declares, and the
// unknown-command hint still sees it.
func TestFeature_UnknownCommandKeepsHintForGateTypedAfterCommandFlag(t *testing.T) {
	t.Parallel()

	app := conga.New[featureLaterFlagCLI]().
		Name("task").
		EnableFeatures().
		Args([]string{"packag", "deploy", "--force", "--feature-gates=packages=true"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown command "packag"`, err.Error())
	assert.Equal(t, `did you mean "package"?`, errlines.Hint(err))
}

func TestFeature_CLI_UnknownFeature(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"--feature-gates", "gentle-forse=true"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `unknown feature "gentle-forse"`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
}

func TestFeature_SubcommandGating_Disabled(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"package"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `command "package" requires feature "packages"`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeature_SubcommandGating_Enabled(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableCompletion().
		EnableFeatures().
		Args([]string{"--feature-gates=packages=true", "package", "--name", "lib"})

	err := app.Run()
	assert.NoError(t, err)
	assert.True(t, cli.Package.IsSelected())
	assert.True(t, cli.Package.Get().Ran)
	assert.Equal(t, "lib", cli.Package.Get().Name.Get())
}

func TestFeature_HelpExclusion(t *testing.T) {
	t.Parallel()

	t.Run("omits inactive flags and subcommands", func(t *testing.T) {
		t.Parallel()

		var (
			buffer bytes.Buffer
			cli    featureTestCLI
		)

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Stdout(&buffer).
			Args([]string{"--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpFeaturesInactive, buffer.String())
	})

	t.Run("includes active flags and subcommands", func(t *testing.T) {
		t.Parallel()

		var (
			buffer bytes.Buffer
			cli    featureTestCLI
		)

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Stdout(&buffer).
			Args([]string{"--feature-gates", "gentle-force=true,packages=true,syntax=2", "--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpFeaturesActive, buffer.String())
	})
}

func TestFeature_HelpFeaturesSection_EnvHints(t *testing.T) {
	t.Parallel()

	var (
		buffer bytes.Buffer
		cli    featureFieldEnvOverrideCLI
	)

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Stdout(&buffer).
		Args([]string{"--help"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpFeaturesEnvHints, buffer.String())
}

func TestFeature_MultiLevel(t *testing.T) {
	t.Parallel()

	t.Run("runs at level two and materializes the value", func(t *testing.T) {
		t.Parallel()

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{"--feature-gates", "syntax=2", "--syntax", "experimental"})

		err := app.Run()
		assert.NoError(t, err)
		assert.True(t, cli.Ran)
		assert.Equal(t, 2, cli.ResolvedSyntax)
		assert.Equal(t, "experimental", cli.V2Only.Get())
	})

	t.Run("runs at level one and materializes the value", func(t *testing.T) {
		t.Parallel()

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{"--feature-gates", "syntax=1", "--v1", "legacy"})

		err := app.Run()
		assert.NoError(t, err)
		assert.True(t, cli.Ran)
		assert.Equal(t, 1, cli.ResolvedSyntax)
		assert.Equal(t, "legacy", cli.V1Only.Get())
	})
}

func TestFeature_Completion(t *testing.T) {
	t.Parallel()

	t.Run("omits inactive flags and commands from completion", func(t *testing.T) {
		t.Parallel()

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableCompletion().
			EnableFeatures()

		result, _ := app.CompleteForShell("bash", []string{"--"})
		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--feature-gates", "--force", "--legacy", "--help", "--version"}, values)

		cmdResult, _ := app.CompleteForShell("bash", []string{""})
		cmdValues := slicex.Map(cmdResult.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--feature-gates", "--force", "--legacy", "--help", "--version", "-f"}, cmdValues)
	})

	t.Run("includes active flags and commands in completion", func(t *testing.T) {
		t.Parallel()

		tempDir := t.TempDir()
		configPath := filepath.Join(tempDir, ".taskrc.yml")
		err := os.WriteFile(configPath, fixtureFeatureMultiActive, 0o600)
		assert.NoError(t, err)

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableCompletion().
			EnableFeatures().
			RegisterDecoder(".yaml", yaml.Decode).
			RegisterDecoder(".yml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath))

		result, _ := app.CompleteForShell("bash", []string{"--"})
		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--feature-gates", "--force", "--force-all", "--syntax", "--v1", "--help", "--version"}, values)

		cmdResult, _ := app.CompleteForShell("bash", []string{""})
		cmdValues := slicex.Map(cmdResult.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"package", "completion"}, cmdValues)
	})

	t.Run("CLI feature gates drive flag completion", func(t *testing.T) {
		t.Parallel()

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableCompletion().
			EnableFeatures()

		for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
			result, _ := app.CompleteForShell(shell, []string{"--feature-gates=gentle-force=true", "--"})
			values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
			assert.Equal(t, []string{"--feature-gates", "--force", "--force-all", "--help", "--version"}, values)
		}
	})

	t.Run("feature key completion carries help descriptions", func(t *testing.T) {
		t.Parallel()

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableCompletion().
			EnableFeatures()

		result, _ := app.CompleteForShell("bash", []string{"--feature-gates", ""})

		assertx.Len(t, result.Items, 3)
		assert.Equal(t, "gentle-force=", result.Items[0].Value)
		assert.Equal(t, "Forces all dependent tasks", result.Items[0].Description)
		assert.Equal(t, "packages=", result.Items[1].Value)
		assert.Equal(t, "Manage Taskfile packages", result.Items[1].Description)
		assert.Equal(t, "syntax=", result.Items[2].Value)
		assert.Equal(t, "Syntax version (0 = off)", result.Items[2].Description)
	})

	t.Run("feature value completion offers the feature's domain", func(t *testing.T) {
		t.Parallel()

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableCompletion().
			EnableFeatures()

		result, _ := app.CompleteForShell("bash", []string{"--feature-gates", "syntax="})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"syntax=0", "syntax=1", "syntax=2"}, values)
	})

	t.Run("bool feature value completion offers true and false", func(t *testing.T) {
		t.Parallel()

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableCompletion().
			EnableFeatures()

		result, _ := app.CompleteForShell("bash", []string{"--feature-gates", "gentle-force="})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"gentle-force=true", "gentle-force=false"}, values)
	})

	t.Run("CLI feature gates drive subcommand completion", func(t *testing.T) {
		t.Parallel()

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableCompletion().
			EnableFeatures()

		result, _ := app.CompleteForShell("bash", []string{"--feature-gates", "packages=true", "package", "--"})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--name", "--feature-gates", "--force", "--legacy", "--help"}, values)
	})

	t.Run("config gates survive unrelated CLI gates", func(t *testing.T) {
		t.Parallel()

		tempDir := t.TempDir()
		configPath := filepath.Join(tempDir, ".taskrc.yml")
		err := os.WriteFile(configPath, fixtureFeatureGentleForce, 0o600)
		assert.NoError(t, err)

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableCompletion().
			EnableFeatures().
			RegisterDecoder(".yaml", yaml.Decode).
			RegisterDecoder(".yml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath))

		result, _ := app.CompleteForShell("bash", []string{"--feature-gates", "packages=true", "--"})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--feature-gates", "--force", "--force-all", "--help", "--version"}, values)
	})
}

// TestFeature_Completion_FieldEnvInactiveGatePruned pins that a gated flag
// stays absent from completion candidates while its feature is off.
func TestFeature_Completion_FieldEnvInactiveGatePruned(t *testing.T) {
	t.Parallel()

	var cli featureFieldEnvCLI

	app := conga.New(&cli).
		Name("task").
		EnableCompletion().
		EnableFeatures()

	result, _ := app.CompleteForShell("bash", []string{"--"})

	values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
	assert.Equal(t, []string{"--feature-gates", "--help", "--version", "--completion"}, values)
}

type completionSetConfigNoFeaturesCLI struct {
	noopRunner

	Port conga.OptionalFlag[int] `default:"8080"`

	bootstraps int
}

func (c *completionSetConfigNoFeaturesCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	c.bootstraps++

	document := &conga.ConfigDocument{}
	document.From("embedded").Int("port", 7000)
	handle.SetConfig(document)

	return nil
}

// TestFeature_Completion_SetConfigWithoutFeaturesLoadsNoConfig pins that
// completion loads no config file when there is no feature binding to prune:
// the counting decoder never runs even though the Bootstrapper supplied a
// document.
func TestFeature_Completion_SetConfigWithoutFeaturesLoadsNoConfig(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), "probe.json")
	assert.NoError(t, os.WriteFile(configPath, []byte(`{"port": 9000}`), 0o600))

	var loads atomic.Int64

	decode := func(data []byte) (*decoder.Object, error) {
		loads.Add(1)

		return json.Decode(data)
	}

	cli := &completionSetConfigNoFeaturesCLI{}

	app := conga.New(cli).
		Name("task").
		EnableCompletion().
		RegisterDecoder(".json", decode).
		ConfigOptions(conga.ConfigExplicit(configPath))

	result, _ := app.CompleteForShell("bash", []string{"--"})

	values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
	assert.Equal(t, []string{"--port", "--help", "--version", "--completion"}, values)
	assert.Equal(t, int64(0), loads.Load())
	assert.Equal(t, 1, cli.bootstraps)
}

type completionSetConfigFeatureCLI struct {
	noopRunner

	Preview  conga.OptionalFlag[bool]            `bootstrap:"true"`
	Features conga.Features[fieldEnvExperiments] `config:"experiments" flag:"feature-gates"`

	ForceAll conga.OptionalFlag[bool] `feature:"gentle-force" help:"Forces all dependent tasks"`
}

func (c *completionSetConfigFeatureCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("embedded").Section("experiments").Bool("gentle-force", c.Preview.Get())
	handle.SetConfig(document)

	return nil
}

func TestFeature_Completion_SetConfigEnablesFeature(t *testing.T) {
	t.Parallel()

	t.Run("enabled", func(t *testing.T) {
		t.Parallel()

		app := conga.New[completionSetConfigFeatureCLI]().
			Name("task").
			EnableCompletion().
			EnableFeatures()

		result, _ := app.CompleteForShell("bash", []string{"--preview", "--"})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--feature-gates", "--force-all", "--help", "--version", "--completion"}, values)
	})

	t.Run("disabled", func(t *testing.T) {
		t.Parallel()

		app := conga.New[completionSetConfigFeatureCLI]().
			Name("task").
			EnableCompletion().
			EnableFeatures()

		result, _ := app.CompleteForShell("bash", []string{"--"})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--preview", "--feature-gates", "--help", "--version", "--completion"}, values)
	})
}

// TestFeature_Completion_FieldEnvCLIBeatsEnv pins completion precedence: a
// feature key supplied on the command line keeps its value when the matching
// per-feature environment variable is also set.
func TestFeature_Completion_FieldEnvCLIBeatsEnv(t *testing.T) {
	t.Run("env enables the gate", func(t *testing.T) {
		t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "1")

		var cli featureFieldEnvCLI

		app := conga.New(&cli).
			Name("task").
			EnableCompletion().
			EnableFeatures()

		result, _ := app.CompleteForShell("bash", []string{"--"})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--feature-gates", "--force-all", "--help", "--version", "--completion"}, values)
	})

	t.Run("CLI key wins over env", func(t *testing.T) {
		t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "1")

		var cli featureFieldEnvCLI

		app := conga.New(&cli).
			Name("task").
			EnableCompletion().
			EnableFeatures()

		result, _ := app.CompleteForShell("bash", []string{"--feature-gates", "gentle-force=false", "--"})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--feature-gates", "--help", "--version", "--completion"}, values)
	})
}

// featureDotenvSet backs the dotenv-in-completion tests; SetenvFunc(t.Setenv)
// restores loaded variables when each test finishes.
type featureDotenvSet struct {
	GentleForce bool `help:"Forces all dependent tasks"`
}

type featureDotenvCLI struct {
	Features conga.Features[featureDotenvSet] `envprefix:"CONGA_TEST_TASK_DOTENV_" flag:"feature-gates"`

	ForceAll conga.OptionalFlag[bool] `feature:"gentle-force" help:"Forces all dependent tasks"`
}

// TestFeature_Completion_DotenvFieldEnv pins that App.Dotenv values reach
// completion: a .env file enabling a feature un-prunes its gated flag.
//
//nolint:paralleltest // dotenv.LoadWithOrigins(t.Setenv, ...) mutates the process environment.
func TestFeature_Completion_DotenvFieldEnv(t *testing.T) {
	envPath := filepath.Join(t.TempDir(), ".env")
	err := os.WriteFile(envPath, []byte("CONGA_TEST_TASK_DOTENV_GENTLE_FORCE=1\n"), 0o600)
	assert.NoError(t, err)

	var cli featureDotenvCLI

	app := conga.New(&cli).
		Name("task").
		EnableCompletion().
		EnableFeatures().
		Dotenv(envPath).
		SetenvFunc(t.Setenv)

	result, _ := app.CompleteForShell("bash", []string{"--"})

	values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
	assert.Equal(t, []string{"--feature-gates", "--force-all", "--help", "--version", "--completion"}, values)
}

func TestFeature_Completion_DotenvDefaultFile(t *testing.T) {
	t.Chdir(t.TempDir())

	err := os.WriteFile(".env", []byte("CONGA_TEST_TASK_DOTENV_GENTLE_FORCE=1\n"), 0o600)
	assert.NoError(t, err)

	var cli featureDotenvCLI

	app := conga.New(&cli).
		Name("task").
		EnableCompletion().
		EnableFeatures().
		Dotenv().
		SetenvFunc(t.Setenv)

	result, _ := app.CompleteForShell("bash", []string{"--"})

	values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
	assert.Equal(t, []string{"--feature-gates", "--force-all", "--help", "--version", "--completion"}, values)
}

// TestFeature_Completion_DotenvErrorTolerated pins that a malformed .env does
// not abort the completion: the failure is tolerated like a bootstrap failure
// and candidates render from the remaining tiers.
//
//nolint:paralleltest // dotenv.LoadWithOrigins(t.Setenv, ...) mutates the process environment.
func TestFeature_Completion_DotenvErrorTolerated(t *testing.T) {
	envPath := filepath.Join(t.TempDir(), ".env")
	err := os.WriteFile(envPath, []byte("this is not dotenv\n"), 0o600)
	assert.NoError(t, err)

	var cli featureDotenvCLI

	app := conga.New(&cli).
		Name("task").
		EnableCompletion().
		EnableFeatures().
		Dotenv(envPath).
		SetenvFunc(t.Setenv)

	result, _ := app.CompleteForShell("bash", []string{"--"})

	values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
	assert.Equal(t, []string{"--feature-gates", "--help", "--version", "--completion"}, values)
}

func TestFeature_Completion_ExplicitConfigFile(t *testing.T) {
	t.Parallel()

	newApp := func() *conga.App[featureConfigCLI] {
		return conga.New[featureConfigCLI]().
			Name("task").
			EnableCompletion().
			EnableFeatures().
			RegisterDecoder(".yaml", yaml.Decode).
			RegisterDecoder(".yml", yaml.Decode)
	}

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureMultiActive, 0o600)
	assert.NoError(t, err)

	t.Run("detached --config-file drives flag completion", func(t *testing.T) {
		t.Parallel()

		result, _ := newApp().CompleteForShell("bash", []string{"--config-file", configPath, "--"})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--feature-gates", "--force-all", "--syntax", "--help", "--version", "--completion"}, values)
	})

	t.Run("attached --config-file drives flag completion", func(t *testing.T) {
		t.Parallel()

		result, _ := newApp().CompleteForShell("bash", []string{"--config-file=" + configPath, "--"})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--feature-gates", "--force-all", "--syntax", "--help", "--version", "--completion"}, values)
	})

	t.Run("omitted --config-file leaves gated flags pruned", func(t *testing.T) {
		t.Parallel()

		result, _ := newApp().CompleteForShell("bash", []string{"--"})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--config-file", "--feature-gates", "--help", "--version", "--completion"}, values)
	})
}

func TestFeature_WhyResolvesConfigOnce(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureMultiActive, 0o600)
	assert.NoError(t, err)

	var loads atomic.Int64

	decode := func(data []byte) (*decoder.Object, error) {
		loads.Add(1)

		return yaml.Decode(data)
	}

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		EnableWhy().
		Stdout(&bytes.Buffer{}).
		RegisterDecoder(".yaml", decode).
		RegisterDecoder(".yml", decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--why"})

	err = app.Run()
	assert.NoError(t, err)
	assert.Equal(t, int64(1), loads.Load())
	assert.True(t, cli.Features.Get().GentleForce)
}

func TestFeature_SubcommandHelp_Disabled(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"package", "--help"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `command "package" requires feature "packages"`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

// TestFeature_FlagGating_HelpRejected pins the symmetry between a gated
// subcommand and a gated flag under --help: an inactive flag on the command
// line is a usage error even when help was requested.
func TestFeature_FlagGating_HelpRejected(t *testing.T) {
	t.Parallel()

	var (
		buffer bytes.Buffer
		cli    featureTestCLI
	)

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Stdout(&buffer).
		Args([]string{"--force-all", "--help"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `flag --force-all requires feature "gentle-force"`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, "", buffer.String())
}

// TestFeature_Completion_PartialGateTokenStillPrunes pins completion pruning
// under a malformed --feature-gates token: the tolerant fallback must still
// prune inactive features rather than abort and leak gated suggestions.
func TestFeature_Completion_PartialGateTokenStillPrunes(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableCompletion().
		EnableFeatures()

	flagResult, _ := app.CompleteForShell("bash", []string{"--feature-gates", "gentle-force=true,ty", "--"})
	flagValues := slicex.Map(flagResult.Items, func(item predict.Item) string { return item.Value })
	assert.Equal(t, []string{"--feature-gates", "--force", "--legacy", "--help", "--version"}, flagValues)

	commandResult, _ := app.CompleteForShell("bash", []string{"--feature-gates", "gentle-force=true,ty", ""})
	commandValues := slicex.Map(commandResult.Items, func(item predict.Item) string { return item.Value })
	assert.Equal(t, []string{"--feature-gates", "--force", "--legacy", "--help", "--version", "-f"}, commandValues)
}

// TestFeature_Completion_NoStateLeak pins the completion observation contract:
// pruning a completion invocation must not bind the app's feature container,
// so a real execution that follows resolves features from its own tiers.
func TestFeature_Completion_NoStateLeak(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableCompletion().
		EnableFeatures().
		Args([]string{})

	result, _ := app.CompleteForShell("bash", []string{"--feature-gates", "gentle-force=true", "--"})
	values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
	assert.Equal(t, []string{"--feature-gates", "--force", "--force-all", "--help", "--version"}, values)

	err := app.Run()
	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.False(t, cli.Features.Get().GentleForce)
	assert.False(t, cli.Features.IsSet())
}

// TestFeature_VersionSkipsConfigResolution pins the version-only hoist: a lone
// --version renders from app metadata without decoding any configuration file,
// even when the app declares feature toggles.
func TestFeature_VersionSkipsConfigResolution(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureMultiActive, 0o600)
	assert.NoError(t, err)

	var loads atomic.Int64

	decode := func(data []byte) (*decoder.Object, error) {
		loads.Add(1)

		return yaml.Decode(data)
	}

	var (
		buffer bytes.Buffer
		cli    featureTestCLI
	)

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Version("1.2.3").
		Stdout(&buffer).
		RegisterDecoder(".yaml", decode).
		RegisterDecoder(".yml", decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--version"})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, int64(0), loads.Load())
	assert.Equal(t, fmt.Sprintf("task has version 1.2.3 built with %s\n", runtime.Version()), buffer.String())
}

func TestFeature_ConfigFile_InactiveFlagRejection(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureInactiveFlag, 0o600)
	assert.NoError(t, err)

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--force"})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `flag --force-all requires feature "gentle-force"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 1", configPath)}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

type featureScopedConfigCLI struct {
	Features conga.Features[featureExperiments] `flag:"feature-gates"`

	Sub conga.Command[featureScopedConfigSubcommand] `feature:"packages" summary:"Package operations"`

	Ran bool
}

type featureScopedConfigSubcommand struct {
	Name conga.OptionalFlag[string] `help:"Package name"`
	Beta conga.OptionalFlag[string] `config:"beta-key"   feature:"syntax" help:"Beta toggle"`

	Ran bool
}

func (c *featureScopedConfigCLI) Run(ctx context.Context, session *conga.Session) error {
	c.Ran = true

	return nil
}

func (s *featureScopedConfigSubcommand) Run(ctx context.Context, session *conga.Session) error {
	s.Ran = true

	return nil
}

func TestFeature_ConfigFile_InactiveScopedFlagRejection(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureScopedFlag, 0o600)
	assert.NoError(t, err)

	var cli featureScopedConfigCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--feature-gates", "packages=true", "sub"})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `flag --beta requires feature "syntax"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q, line 2, column 3", configPath)}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeature_ConfigFile_InactiveSubcommandSubtreeRejection(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeaturePrunedSubtree, 0o600)
	assert.NoError(t, err)

	var cli featureScopedConfigCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `flag --name requires feature "packages"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q, line 2, column 3", configPath)}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeature_ConfigFile_ScopedFlagBindsWhenActive(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureScopedFlag, 0o600)
	assert.NoError(t, err)

	var cli featureScopedConfigCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--feature-gates", "packages=true,syntax=2", "sub"})

	err = app.Run()
	assert.NoError(t, err)
	assert.True(t, cli.Sub.Get().Ran)
	assert.Equal(t, "hello", cli.Sub.Get().Beta.Get())
}

type featureScopedKeyConfigCLI struct {
	Features conga.Features[featureExperiments] `flag:"feature-gates"`

	Wait conga.OptionalFlag[string] `config:"timeout" help:"Root wait timeout"`

	Admin conga.Command[featureScopedKeyAdminSubcommand] `feature:"packages" summary:"Admin operations"`

	Ran bool
}

type featureScopedKeyAdminSubcommand struct {
	Timeout conga.OptionalFlag[string] `help:"Admin timeout"`

	Ran bool
}

func (c *featureScopedKeyConfigCLI) Run(ctx context.Context, session *conga.Session) error {
	c.Ran = true

	return nil
}

func (s *featureScopedKeyAdminSubcommand) Run(ctx context.Context, session *conga.Session) error {
	s.Ran = true

	return nil
}

// TestFeature_ConfigFile_PrunedSubcommandBareKey guards the bare-name config
// tier: a pruned subcommand flag must not claim the shared top-level key that a
// root flag owns, otherwise its own gating spuriously rejects the root's value.
func TestFeature_ConfigFile_PrunedSubcommandBareKey(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureScopedKey, 0o600)
	assert.NoError(t, err)

	var cli featureScopedKeyConfigCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err = app.Run()
	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.Equal(t, "30s", cli.Wait.Get())
}

type featureSharedConfigKeyCLI struct {
	Features conga.Features[featureExperiments] `flag:"feature-gates"`

	Wait conga.OptionalFlag[string] `config:"custom-key" help:"Root wait timeout"`

	Admin conga.Command[featureSharedConfigKeyAdmin] `feature:"packages" summary:"Admin operations"`

	Ran bool
}

type featureSharedConfigKeyAdmin struct {
	Beta conga.OptionalFlag[string] `config:"custom-key" help:"Beta toggle"`

	Ran bool
}

func (c *featureSharedConfigKeyCLI) Run(ctx context.Context, session *conga.Session) error {
	c.Ran = true

	return nil
}

func (s *featureSharedConfigKeyAdmin) Run(ctx context.Context, session *conga.Session) error {
	s.Ran = true

	return nil
}

// TestFeature_ConfigFile_PrunedSubcommandBareConfigKeyNotClaimed guards the
// shared explicit-config tier: a pruned subcommand flag declaring the same bare
// config key as an active root flag must not reject the root's value.
func TestFeature_ConfigFile_PrunedSubcommandBareConfigKeyNotClaimed(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureSiblingConfigKey, 0o600)
	assert.NoError(t, err)

	var cli featureSharedConfigKeyCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err = app.Run()
	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.Equal(t, "root-value", cli.Wait.Get())
}

// TestFeature_ConfigFile_PrunedSubcommandScopedConfigKeyRejection keeps the
// rejection contract for command-scoped keys: only the namespaced key belongs
// to the pruned subcommand flag, so a value targeting it is not silently
// ignored.
func TestFeature_ConfigFile_PrunedSubcommandScopedConfigKeyRejection(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	err := os.WriteFile(configPath, fixtureFeatureScopedConfigKey, 0o600)
	assert.NoError(t, err)

	var cli featureSharedConfigKeyCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `flag --beta requires feature "packages"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q, line 2, column 3", configPath)}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

type featureInvalidEnumTagCLI struct {
	Features conga.Features[featureExperiments]
	BadFlag  conga.OptionalFlag[string] `feature:"syntax=3" name:"bad"`
}

func (c *featureInvalidEnumTagCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

func TestFeature_ValueComparisonSyntaxRejected(t *testing.T) {
	t.Parallel()

	var cli featureInvalidEnumTagCLI

	app := conga.New(&cli).Name("task").
		EnableFeatures().
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `struct featureInvalidEnumTagCLI field BadFlag: invalid feature tag syntax "syntax=3"`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

type flagConstraintCLI struct {
	Foo conga.OptionalFlag[bool] `xor:"group"`
	Bar conga.OptionalFlag[bool] `xor:"group"`
	Num conga.RequiredArg[int]
}

func (c *flagConstraintCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

func TestFeature_FlagConstraintPrecedenceOverArgCoercion(t *testing.T) {
	t.Parallel()

	var cli flagConstraintCLI

	app := conga.New(&cli).Name("app").
		EnableFeatures().
		Args([]string{"--foo", "--bar", "notanumber"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `flags --foo and --bar are mutually exclusive`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

// TestFeature_GatedFlagErrorDeterministic pins the first-error contract when
// several inactive gated flags are supplied: targets are inspected in
// flag-name order, so the reported flag never depends on map iteration order.
func TestFeature_GatedFlagErrorDeterministic(t *testing.T) {
	t.Parallel()

	for range 20 {
		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{"--syntax", "x", "--force-all", "--v1", "y"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, `flag --force-all requires feature "gentle-force"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	}
}

func TestFeature_ConfigErrorPrecedenceOverFeatureGate(t *testing.T) {
	t.Parallel()

	payload := []byte("broken: [unclosed\n")
	configPath := filepath.Join(t.TempDir(), "broken.yaml")
	err := os.WriteFile(configPath, payload, 0o600)
	assert.NoError(t, err)

	_, decodeErr := yaml.Decode(payload)
	assert.Error(t, decodeErr)

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"package"})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)

	wantMessage := fmt.Sprintf("cannot parse config file %q: %s", configPath, decodeErr.Error())
	assert.Equal(t, wantMessage, err.Error())
	assert.NotContains(t, err.Error(), `requires feature`)
}

type badConfigFlagCLI struct {
	Features conga.Features[featureExperiments]
	Config   conga.ConfigFile                        `name:"config"`
	Package  conga.Command[featurePackageSubcommand] `feature:"packages"`
}

func (c *badConfigFlagCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

func TestFeature_ExplicitConfigExtractionErrorHalts(t *testing.T) {
	t.Parallel()

	var cli badConfigFlagCLI

	app := conga.New(&cli).Name("app").
		EnableFeatures().
		Args([]string{"package", "--config"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `flag --config=PATH requires a value`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeature_DeterministicErrorAcrossIterations(t *testing.T) {
	t.Parallel()

	for range 20 {
		var cli featureTestCLI

		app := conga.New(&cli).
			Name("app").
			EnableFeatures().
			Args([]string{"--feature-gates", "zebra=true,alpha=true,beta=true"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, `unknown feature "alpha"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	}
}

// A config section takes exact feature names. Other spellings, which the
// command line and the environment accept, are unknown keys naming the
// declared feature.
func TestFeature_ConfigOtherSpellingRejected(t *testing.T) {
	t.Parallel()

	fixtures := map[string]struct {
		fixture []byte
		key     string
	}{
		"snake_case": {fixtureFeatureSnakeCase, "gentle_force"},
		"camelCase":  {fixtureFeatureCamelCase, "gentleForce"},
	}

	for name, testCase := range fixtures {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
			assert.NoError(t, os.WriteFile(configPath, testCase.fixture, 0o600))

			var cli featureTestCLI

			app := conga.New(&cli).
				Name("task").
				EnableFeatures().
				RegisterDecoder(".yml", yaml.Decode).
				ConfigOptions(conga.ConfigExplicit(configPath)).
				Args([]string{})

			err := app.Run()

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, fmt.Sprintf(`unknown key %q in section "experiments"`, testCase.key), err.Error())
			assert.Equal(t, []string{fmt.Sprintf("config file %q, line 2, column 3", configPath)}, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
			assert.False(t, cli.Ran)
		})
	}
}

// The first error for a section with several bad spellings is the same on
// every run.
func TestFeature_ConfigOtherSpellingRejectedDeterministically(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFile(t, `{"experiments": {"gentle_force": true, "gentleForce": false, "packages": true}}`)

	for range 20 {
		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `unknown key "gentle_force" in section "experiments"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 18", cfgPath)}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
	}
}

func TestFeature_ConfigKeyCaseSpellsFeatureKeys(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFile(t, `{"experiments": {"gentle_force": true}}`)

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath), conga.ConfigKeyCase(conga.SnakeCase)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Features.Get().GentleForce)
	assert.Equal(t, conga.SourceConfig, cli.Features.Source())
}

type clusterExperiments struct {
	Experimental bool
}

type leafClusterCmd struct {
	Ran  bool
	Wait conga.OptionalFlag[string] `feature:"experimental" name:"wait"`
}

func (c *leafClusterCmd) Run(ctx context.Context, session *conga.Session) error {
	c.Ran = true

	return nil
}

type midClusterCmd struct {
	Node conga.Command[leafClusterCmd]
}

type nestedClusterCLI struct {
	Features conga.Features[clusterExperiments]
	Cluster  conga.Command[midClusterCmd]
}

func (c *nestedClusterCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

func TestFeature_ConfigFile_PrunedCommandLocalKeyRejection(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	err := os.WriteFile(configPath, []byte("cluster:\n  node:\n    wait: 30s\n"), 0o600)
	assert.NoError(t, err)

	var cli nestedClusterCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"cluster", "node"})

	err = app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `flag --wait requires feature "experimental"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q, line 3, column 5", configPath)}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeature_RequiresEnableFeatures(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).Name("task")

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `struct featureTestCLI field Features: conga.Features declared on root command requires app.EnableFeatures()`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

// An unknown feature name from the environment names the variable.
func TestFeature_EnvUnknownNameNamesVariable(t *testing.T) {
	t.Setenv("CONGA_TEST_TASK_X_FEATURES", "gentle-forse=true")

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `unknown feature "gentle-forse"`, err.Error())
	assert.Equal(t, []string{"environment variable CONGA_TEST_TASK_X_FEATURES"}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
	assert.False(t, cli.Ran)
}

// A config-sourced unknown feature is suggested in the app's config key case,
// because that is how the file must spell it.
func TestFeature_ConfigUnknownNameSuggestsConfigKeyCase(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	assert.NoError(t, os.WriteFile(configPath, fixtureFeatureSnakeTypo, 0o600))

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath), conga.ConfigKeyCase(conga.SnakeCase)).
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `unknown feature "gntle_force" in section "experiments"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q, line 2, column 3", configPath)}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `did you mean "gentle_force"?`, errlines.Hint(err))
	assert.False(t, cli.Ran)
}

// A command-line unknown feature stays kebab-case under a snake_case config
// key case.
func TestFeature_CLIUnknownNameSuggestsKebabCase(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		ConfigOptions(conga.ConfigKeyCase(conga.SnakeCase)).
		Args([]string{"--feature-gates", "gntle_force=true"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown feature "gntle_force"`, err.Error())
	assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
	assert.False(t, cli.Ran)
}

type featureGateShapes struct {
	Alpha bool `help:"Alpha"`
	Beta  bool `help:"Beta"`
	Gamma bool `help:"Gamma"`
}

type featureGateShapesCLI struct {
	Features conga.Features[featureGateShapes] `config:"features" flag:"feature-gates"`

	Solo    conga.OptionalFlag[bool] `feature:"!alpha"           help:"Negated gate"`
	Pair    conga.OptionalFlag[bool] `feature:"alpha,beta"       help:"Two-term gate"`
	Mixed   conga.OptionalFlag[bool] `feature:"alpha,!beta"      help:"Mixed gate"`
	Neither conga.OptionalFlag[bool] `feature:"!alpha,!beta"     help:"Negated pair gate"`
	Trio    conga.OptionalFlag[bool] `feature:"alpha,beta,gamma" help:"Three-term gate"`

	Ran bool
}

func (c *featureGateShapesCLI) Run(ctx context.Context, session *conga.Session) error {
	c.Ran = true

	return nil
}

// A gate that rejects a command-line flag is described in words.
func TestFeature_GateDescribedOnCLI(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		args    []string
		message string
	}{
		"negated": {
			args:    []string{"--feature-gates", "alpha=true", "--solo"},
			message: `flag --solo requires feature "alpha" to be off`,
		},
		"pair": {
			args:    []string{"--pair"},
			message: `flag --pair requires features "alpha" and "beta"`,
		},
		"mixed": {
			args:    []string{"--mixed"},
			message: `flag --mixed requires feature "alpha" on and "beta" off`,
		},
		"negated pair": {
			args:    []string{"--feature-gates", "alpha=true", "--neither"},
			message: `flag --neither requires features "alpha" and "beta" to be off`,
		},
		"three terms": {
			args:    []string{"--trio"},
			message: `flag --trio requires features "alpha", "beta", and "gamma"`,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var cli featureGateShapesCLI

			app := conga.New(&cli).
				Name("shapes").
				EnableFeatures().
				Args(testCase.args)

			err := app.Run()

			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.False(t, cli.Ran)
		})
	}
}

// A config key for a gated-off flag names the file and describes the gate.
func TestFeature_GateDescribedForConfigKey(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		document string
		message  string
		column   int
	}{
		"negated pair": {
			document: `{"features": {"alpha": true}, "neither": true}`,
			message:  `flag --neither requires features "alpha" and "beta" to be off`,
			column:   31,
		},
		"three terms": {
			document: `{"trio": true}`,
			message:  `flag --trio requires features "alpha", "beta", and "gamma"`,
			column:   2,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			configPath := writeConfigFile(t, testCase.document)

			var cli featureGateShapesCLI

			app := conga.New(&cli).
				Name("shapes").
				EnableFeatures().
				RegisterDecoder(".json", json.Decode).
				ConfigOptions(conga.ConfigExplicit(configPath)).
				Args([]string{})

			err := app.Run()

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column %d", configPath, testCase.column)}, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.False(t, cli.Ran)
		})
	}
}

// A config key for a flag whose gate the command line switched off is ignored:
// the file is consistent on its own, and the higher tier overrides it.
func TestFeature_ConfigKeyIgnoredWhenCLISwitchesGateOff(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	assert.NoError(t, os.WriteFile(configPath, fixtureFeatureGentleForceFlag, 0o600))

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--feature-gates", "gentle-force=false"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.False(t, cli.ActiveGentle)
	assert.False(t, cli.ForceAll.IsSet())
}

// A config key for a flag whose gate the environment switched off is ignored.
func TestFeature_ConfigKeyIgnoredWhenEnvSwitchesGateOff(t *testing.T) {
	t.Setenv("CONGA_TEST_TASK_X_FEATURES", "gentle-force=false")

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	assert.NoError(t, os.WriteFile(configPath, fixtureFeatureGentleForceFlag, 0o600))

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.False(t, cli.ActiveGentle)
	assert.False(t, cli.ForceAll.IsSet())
}

// The same file runs with the flag set when no higher tier switches the gate
// off.
func TestFeature_ConfigKeyBindsWhenConfigSwitchesGateOn(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), ".taskrc.yml")
	assert.NoError(t, os.WriteFile(configPath, fixtureFeatureGentleForceFlag, 0o600))

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Ran)
	assert.True(t, cli.ActiveGentle)
	assert.True(t, cli.ForceAll.Get())
}

// An unknown-flag hint that names a gated-off flag is dropped.
func TestFeature_UnknownFlagHintDroppedForGatedOffFlag(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"--force-al"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--force-al"`, err.Error())
	assert.Equal(t, "", errlines.Hint(err))
	assert.False(t, cli.Ran)
}

// An unknown-flag hint stays when a flag parsed before it switches the gate
// on.
func TestFeature_UnknownFlagHintKeptForGatedOnFlag(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"--feature-gates", "gentle-force=true", "--force-al"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--force-al"`, err.Error())
	assert.Equal(t, `did you mean "--force-all"?`, errlines.Hint(err))
	assert.False(t, cli.Ran)
}

type featureNegatableCLI struct {
	noopRunner

	Features conga.Features[featureExperiments] `config:"experiments" env:"CONGA_TEST_NEGATABLE_FEATURES" flag:"feature-gates"`

	ForceAll conga.OptionalFlag[bool] `feature:"gentle-force" help:"Forces all dependent tasks" negatable:"true"`
}

// A negation typo that names a gated-off negatable flag drops the hint.
func TestFeature_NegationTypoHintDroppedForGatedOffFlag(t *testing.T) {
	t.Parallel()

	app := conga.New[featureNegatableCLI]().
		Name("task").
		EnableFeatures().
		Args([]string{"--no-force-al"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--no-force-al"`, err.Error())
	assert.Equal(t, "", errlines.Hint(err))
}

// A negation typo that names a gated-on negatable flag keeps the hint.
func TestFeature_NegationTypoHintKeptForGatedOnFlag(t *testing.T) {
	t.Parallel()

	app := conga.New[featureNegatableCLI]().
		Name("task").
		EnableFeatures().
		Args([]string{"--feature-gates", "gentle-force=true", "--no-force-al"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--no-force-al"`, err.Error())
	assert.Equal(t, `did you mean "--no-force-all"?`, errlines.Hint(err))
}

// A flag parsed after the unknown flag does not reach the hint check, so a
// later --feature-gates cannot switch the gate on for it.
func TestFeature_UnknownFlagHintIgnoresLaterGates(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"--force-al", "--feature-gates", "gentle-force=true"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--force-al"`, err.Error())
	assert.Equal(t, "", errlines.Hint(err))
	assert.False(t, cli.Ran)
}

// An unknown-command hint that names a gated-off subcommand is dropped.
func TestFeature_UnknownCommandHintDroppedForGatedOffCommand(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"packag"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown command "packag"`, err.Error())
	assert.Equal(t, "", errlines.Hint(err))
	assert.False(t, cli.Ran)
}

// An unknown-command hint stays when the environment switches the gate on.
func TestFeature_UnknownCommandHintKeptForGatedOnCommand(t *testing.T) {
	t.Setenv("CONGA_TEST_TASK_X_FEATURES", "packages=true")

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"packag"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown command "packag"`, err.Error())
	assert.Equal(t, `did you mean "package"?`, errlines.Hint(err))
	assert.False(t, cli.Ran)
}

// When configuration fails to resolve, the gates are unknown, so the original
// hint is kept.
func TestFeature_UnknownFlagHintKeptWhenConfigFails(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(filepath.Join(t.TempDir(), "missing.yml"))).
		Args([]string{"--force-al"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--force-al"`, err.Error())
	assert.Equal(t, `did you mean "--force-all"?`, errlines.Hint(err))
	assert.False(t, cli.Ran)
}

type featureImplicitGates struct {
	Runner bool `help:"Script runner"`
}

type featureImplicitRun struct {
	Fast   conga.OptionalFlag[bool]  `feature:"runner"     help:"Gated flag on an implicit command"`
	Script conga.RequiredArg[string] `help:"Script to run"`

	Ran bool
}

func (c *featureImplicitRun) Run(ctx context.Context, session *conga.Session) error {
	c.Ran = true

	return nil
}

type featureImplicitBuild struct{}

func (c *featureImplicitBuild) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type featureGatedImplicitCLI struct {
	Features conga.Features[featureImplicitGates] `flag:"feature-gates"`

	Run   conga.Command[featureImplicitRun]   `feature:"runner" implicit:"true" summary:"Run a script"`
	Build conga.Command[featureImplicitBuild] `summary:"Build"`
}

type featureImplicitTools struct {
	Exec conga.Command[featureImplicitRun] `implicit:"true" summary:"Run a script"`
}

type featureGatedImplicitParentCLI struct {
	Features conga.Features[featureImplicitGates] `flag:"feature-gates"`

	Tools conga.Command[featureImplicitTools] `feature:"runner" summary:"Tools"`
	Build conga.Command[featureImplicitBuild] `summary:"Build"`
}

type featureRequiredFlagCLI struct {
	Features conga.Features[featureExperiments]

	Quic conga.RequiredFlag[string] `feature:"gentle-force"`
}

// A feature tag on a required flag fails schema build.
func TestFeature_RequiredFlagGateRejected(t *testing.T) {
	t.Parallel()

	app := conga.New[featureRequiredFlagCLI]().
		Name("tool").
		EnableFeatures().
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `struct featureRequiredFlagCLI field Quic: tag "feature" cannot be used on required flags`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

// A feature tag on an implicit command fails schema build.
func TestFeature_ImplicitCommandGateRejected(t *testing.T) {
	t.Parallel()

	app := conga.New[featureGatedImplicitCLI]().
		Name("tool").
		EnableFeatures().
		Args([]string{"script.ts"})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `struct featureGatedImplicitCLI field Run: tag "feature" cannot be combined with implicit:"true"`, err.Error())
	assert.Equal(t, `an implicit command is entered without being named, so it cannot be gated`, errlines.Note(err))
	assert.Equal(t, `gate the parent, or make the command explicit`, errlines.Hint(err))
}

// Gating the parent of an implicit command, and a flag declared on it, still
// builds.
func TestFeature_ImplicitCommandParentAndFlagGatesBuild(t *testing.T) {
	t.Parallel()

	var cli featureGatedImplicitParentCLI

	app := conga.New(&cli).
		Name("tool").
		EnableFeatures().
		Args([]string{"--feature-gates", "runner=true", "tools", "--fast", "script.ts"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Tools.Get().Exec.Get().Ran)
	assert.True(t, cli.Tools.Get().Exec.Get().Fast.Get())
	assert.Equal(t, "script.ts", cli.Tools.Get().Exec.Get().Script.Get())
}

// An unknown-command hint stays when a flag before the command switches the
// gate on, although routing fails before flags are parsed.
func TestFeature_UnknownCommandHintKeptForCLIGatedOnCommand(t *testing.T) {
	t.Parallel()

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		Args([]string{"--feature-gates", "packages=true", "packag"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown command "packag"`, err.Error())
	assert.Equal(t, `did you mean "package"?`, errlines.Hint(err))
	assert.False(t, cli.Ran)
}

// A config file with no matching file still lets the gates resolve, so a hint
// for a gated-off flag is dropped.
func TestFeature_UnknownFlagHintDroppedWithoutConfigFile(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	var cli featureTestCLI

	app := conga.New(&cli).
		Name("task").
		EnableFeatures().
		RegisterDecoder(".yml", yaml.Decode).
		Args([]string{"--force-al"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--force-al"`, err.Error())
	assert.Equal(t, "", errlines.Hint(err))
	assert.False(t, cli.Ran)
}

type featureGatedSubcommandNegatable struct {
	noopRunner

	Force conga.OptionalFlag[bool] `feature:"gentle-force" negatable:"true"`
}

type featureGatedSubcommandNegatableCLI struct {
	Features conga.Features[featureExperiments] `config:"experiments" env:"CONGA_TEST_NEGATABLE_SUB_FEATURES" flag:"feature-gates"`

	Deploy conga.Command[featureGatedSubcommandNegatable] `name:"deploy"`
}

type featurePlainSubcommand struct {
	noopRunner
}

type featureGatedRootNegatableCLI struct {
	Features conga.Features[featureExperiments] `config:"experiments" env:"CONGA_TEST_NEGATABLE_ROOT_FEATURES" flag:"feature-gates"`

	Force conga.OptionalFlag[bool] `feature:"gentle-force" negatable:"true"`

	Deploy conga.Command[featurePlainSubcommand] `name:"deploy"`
}

// Negation gating applies to a negatable flag on a subcommand and to a root
// negatable flag reached from a subcommand.
func TestFeature_NegationTypoHintGatingInSubcommands(t *testing.T) {
	t.Parallel()

	const typo = "--no-forc"

	t.Run("subcommand flag off", func(t *testing.T) {
		t.Parallel()

		app := conga.New[featureGatedSubcommandNegatableCLI]().
			Name("task").
			EnableFeatures().
			Args([]string{"deploy", typo})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown flag "--no-forc"`, err.Error())
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("subcommand flag on", func(t *testing.T) {
		t.Parallel()

		app := conga.New[featureGatedSubcommandNegatableCLI]().
			Name("task").
			EnableFeatures().
			Args([]string{
				"--feature-gates", "gentle-force=true",
				"deploy",
				typo,
			})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown flag "--no-forc"`, err.Error())
		assert.Equal(t, `did you mean "--no-force"?`, errlines.Hint(err))
	})

	t.Run("root flag from subcommand off", func(t *testing.T) {
		t.Parallel()

		app := conga.New[featureGatedRootNegatableCLI]().
			Name("task").
			EnableFeatures().
			Args([]string{"deploy", typo})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown flag "--no-forc"`, err.Error())
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("root flag from subcommand on", func(t *testing.T) {
		t.Parallel()

		app := conga.New[featureGatedRootNegatableCLI]().
			Name("task").
			EnableFeatures().
			Args([]string{
				"--feature-gates", "gentle-force=true",
				"deploy",
				typo,
			})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown flag "--no-forc"`, err.Error())
		assert.Equal(t, `did you mean "--no-force"?`, errlines.Hint(err))
	})
}

type featureHiddenNoPrefixGatedForceCLI struct {
	noopRunner

	Features conga.Features[featureExperiments] `config:"experiments" env:"CONGA_TEST_HIDDEN_NOPREFIX_GATED_FEATURES" flag:"feature-gates"`

	HiddenNoForce conga.OptionalFlag[bool] `hidden:"true"          name:"no-force"`
	Force         conga.OptionalFlag[bool] `feature:"gentle-force" name:"force"    negatable:"true"`
}

type featureHiddenGatedNoPrefixForceCLI struct {
	noopRunner

	Features conga.Features[featureExperiments] `config:"experiments" env:"CONGA_TEST_HIDDEN_GATED_NOPREFIX_FEATURES" flag:"feature-gates"`

	HiddenNoForce conga.OptionalFlag[bool] `feature:"gentle-force" hidden:"true"    name:"no-force"`
	Force         conga.OptionalFlag[bool] `name:"force"           negatable:"true"`
}

type featureVisibleGatedNoPrefixForceCLI struct {
	noopRunner

	Features conga.Features[featureExperiments] `config:"experiments" env:"CONGA_TEST_VISIBLE_GATED_NOPREFIX_FEATURES" flag:"feature-gates"`

	NoForce conga.OptionalFlag[bool] `feature:"gentle-force" name:"no-force"`
	Force   conga.OptionalFlag[bool] `name:"force"           negatable:"true"`
}

// A literal "no-<name>" flag beside a negatable "<name>" flag is rejected at
// schema build: the negatable flag reserves "no-<name>", so the spelling
// cannot be declared by a second field in either declaration order.
func TestFeature_NoPrefixFlagReservationRejected(t *testing.T) {
	t.Parallel()

	t.Run("hidden ungated no-force before negatable force", func(t *testing.T) {
		t.Parallel()

		app := conga.New[featureHiddenNoPrefixGatedForceCLI]().
			Name("task").
			EnableFeatures()

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, "struct featureHiddenNoPrefixGatedForceCLI field Force: duplicate flag --no-force", err.Error())
		assert.Equal(t, "already declared by field HiddenNoForce", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("hidden gated no-force before negatable force", func(t *testing.T) {
		t.Parallel()

		app := conga.New[featureHiddenGatedNoPrefixForceCLI]().
			Name("task").
			EnableFeatures()

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, "struct featureHiddenGatedNoPrefixForceCLI field Force: duplicate flag --no-force", err.Error())
		assert.Equal(t, "already declared by field HiddenNoForce", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("visible gated no-force before negatable force", func(t *testing.T) {
		t.Parallel()

		app := conga.New[featureVisibleGatedNoPrefixForceCLI]().
			Name("task").
			EnableFeatures()

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, "struct featureVisibleGatedNoPrefixForceCLI field Force: duplicate flag --no-force", err.Error())
		assert.Equal(t, "already declared by field NoForce", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})
}

type featureNoCLIGatedDescendantSub struct {
	noopRunner

	Features conga.OptionalFlag[bool] `feature:"gentle-force" name:"features"`
}

type featureNoCLIGatedDescendantCLI struct {
	Features conga.Features[featureExperiments] `env:"CONGA_TEST_NOCLI_HINT_FEATURES"`

	Sub conga.Command[featureNoCLIGatedDescendantSub] `name:"sub"`
}

// A root NoCLI Features container does not mask a descendant flag of the same
// name when checking whether a suggestion is gated.
func TestFeature_NoCLIContainerDoesNotMaskDescendantFlagGate(t *testing.T) {
	t.Parallel()

	t.Run("gate off drops hint", func(t *testing.T) {
		t.Parallel()

		app := conga.New[featureNoCLIGatedDescendantCLI]().
			Name("task").
			EnableFeatures().
			Args([]string{"sub", "--featur"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown flag "--featur"`, err.Error())
		assert.Equal(t, "", errlines.Hint(err))
	})
}

func TestFeature_NoCLIContainerDoesNotMaskDescendantFlagGate_Sequential(t *testing.T) {
	t.Run("gate on keeps hint", func(t *testing.T) {
		t.Setenv("CONGA_TEST_NOCLI_HINT_FEATURES", "gentle-force=true")

		app := conga.New[featureNoCLIGatedDescendantCLI]().
			Name("task").
			EnableFeatures().
			Args([]string{"sub", "--featur"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown flag "--featur"`, err.Error())
		assert.Equal(t, `did you mean "--features"?`, errlines.Hint(err))
	})
}

type featureLevels struct {
	Signed   int8  `enum:"1,2" help:"Signed level (0 = off)"`
	Unsigned uint8 `enum:"1,2" help:"Unsigned level (0 = off)"`
}

type featureLevelsCombinedCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile `help:"Config file"`

	Features conga.Features[featureLevels] `config:"experiments" env:"CONGA_TEST_LEVELS_FEATURES" flag:"feature-gates"`
}

type featureLevelsPerFeatureCLI struct {
	noopRunner

	Features conga.Features[featureLevels] `envprefix:"CONGA_TEST_LEVELS" flag:"feature-gates"`
}

func TestFeature_LevelBeyondItsTypeListsTheAcceptedLevels(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		args    []string
		message string
		note    string
	}{
		{name: "signed above", args: []string{"--feature-gates", "signed=300"}, message: `invalid value "300" for feature "signed"`, note: "accepted values: 0, 1, 2"},
		{name: "signed below", args: []string{"--feature-gates", "signed=-300"}, message: `invalid value "-300" for feature "signed"`, note: "accepted values: 0, 1, 2"},
		{name: "unsigned above", args: []string{"--feature-gates", "unsigned=300"}, message: `invalid value "300" for feature "unsigned"`, note: "accepted values: 0, 1, 2"},
		{name: "beyond 64 bits", args: []string{"--feature-gates", "unsigned=99999999999999999999"}, message: `invalid value "99999999999999999999" for feature "unsigned"`, note: "accepted values: 0, 1, 2"},
		{name: "in range but not listed", args: []string{"--feature-gates", "signed=3"}, message: `invalid value "3" for feature "signed"`, note: "accepted values: 0, 1, 2"},
		{name: "in range signed negative", args: []string{"--feature-gates", "signed=-1"}, message: `invalid value "-1" for feature "signed"`, note: "accepted values: 0, 1, 2"},
		{name: "negative unsigned is a syntax failure", args: []string{"--feature-gates", "unsigned=-1"}, message: `invalid unsigned integer value "-1" for feature "unsigned"`, note: ""},
		{name: "not an integer", args: []string{"--feature-gates", "signed=abc"}, message: `invalid integer value "abc" for feature "signed"`, note: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[featureLevelsCombinedCLI]().Name("task").EnableFeatures().Args(test.args)

			err := app.RunContext(t.Context())

			assert.Error(t, err)
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, test.message, err.Error())
			assert.Equal(t, []string(nil), errlines.Origins(err))
			assert.Equal(t, test.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
		})
	}
}

func TestFeature_LevelBeyondItsTypeFromAFeatureVariable(t *testing.T) {
	t.Setenv("CONGA_TEST_LEVELS_UNSIGNED", "300")

	app := conga.New[featureLevelsPerFeatureCLI]().Name("task").EnableFeatures().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `invalid value "300" for feature "unsigned"`, err.Error())
	assert.Equal(t, []string{"environment variable CONGA_TEST_LEVELS_UNSIGNED"}, errlines.Origins(err))
	assert.Equal(t, "accepted values: 0, 1, 2", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

type featureEnumOverflowCLI struct {
	noopRunner

	Features conga.Features[featureEnumOverflow] `flag:"feature-gates"`
}

type featureEnumOverflow struct {
	Level int8 `enum:"1,300" help:"Level"`
}

type featureDefaultWithoutEnumCLI struct {
	noopRunner

	Features conga.Features[featureDefaultWithoutEnum] `flag:"feature-gates"`
}

type featureDefaultWithoutEnum struct {
	Level int `default:"5" help:"Level"`
}

type featureNegativeSignedEnumCLI struct {
	noopRunner

	Features conga.Features[featureNegativeSignedEnum] `flag:"feature-gates"`
}

type featureNegativeSignedEnum struct {
	Level int `enum:"1,-2" help:"Level"`
}

func TestFeature_EnumTagKeepsItsWordingForAnOutOfTypeLevel(t *testing.T) {
	t.Parallel()

	app := conga.New[featureEnumOverflowCLI]().Name("task").EnableFeatures().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `struct featureEnumOverflow field Level: invalid feature enum value "300"`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "is out of range for the feature's integer type", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeature_NegativeSignedEnumIsRejectedAtSchemaBuild(t *testing.T) {
	t.Parallel()

	app := conga.New[featureNegativeSignedEnumCLI]().Name("task").EnableFeatures().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `struct featureNegativeSignedEnum field Level: feature "level" enum value "-2" is below the off level 0`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeature_MissingEnumIsReportedBeforeTheDefault(t *testing.T) {
	t.Parallel()

	app := conga.New[featureDefaultWithoutEnumCLI]().Name("task").EnableFeatures().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `struct featureDefaultWithoutEnum field Level: feature "level" is an integer feature and requires an enum tag listing its positive levels`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

type featureErrorMatrixSet struct {
	HTTP3   bool  `help:"HTTP/3"`
	Tracing int8  `enum:"1,2"    help:"Tracing level"`
	Width   uint8 `enum:"1,2"    help:"Width level"`
}

type featureErrorMatrixCombinedCLI struct {
	noopRunner

	Features conga.Features[featureErrorMatrixSet] `config:"features" env:"CONGA_TEST_MATRIX_FEATURES" flag:"feature-gates"`
}

type featureErrorMatrixPerFeatureCLI struct {
	noopRunner

	Features conga.Features[featureErrorMatrixSet] `envprefix:"CONGA_TEST_MATRIX_FEATURE" flag:"feature-gates"`
}

func TestFeature_ValueErrorMatrix(t *testing.T) {
	cases := []struct {
		name              string
		feature           string
		raw               string
		jsonValue         string
		message           string
		note              string
		skipPerFeatureEnv bool
	}{
		{
			name:      "bool maybe",
			feature:   "http3",
			raw:       "maybe",
			jsonValue: `"maybe"`,
			message:   `invalid boolean value "maybe" for feature "http3"`,
			note:      `expected true or false (or 1 or 0)`,
		},
		{
			name:      "signed x",
			feature:   "tracing",
			raw:       "x",
			jsonValue: `"x"`,
			message:   `invalid integer value "x" for feature "tracing"`,
		},
		{
			name:      "unsigned -1",
			feature:   "width",
			raw:       "-1",
			jsonValue: `"-1"`,
			message:   `invalid unsigned integer value "-1" for feature "width"`,
		},
		{
			name:      "unsigned x",
			feature:   "width",
			raw:       "x",
			jsonValue: `"x"`,
			message:   `invalid unsigned integer value "x" for feature "width"`,
		},
		{
			name:      "signed leading zero",
			feature:   "tracing",
			raw:       "02",
			jsonValue: `"02"`,
			message:   `invalid integer value "02" for feature "tracing"`,
			note:      `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`,
		},
		{
			name:      "unsigned leading zero",
			feature:   "width",
			raw:       "02",
			jsonValue: `"02"`,
			message:   `invalid unsigned integer value "02" for feature "width"`,
			note:      `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`,
		},
		{
			name:      "enum violation",
			feature:   "tracing",
			raw:       "5",
			jsonValue: `5`,
			message:   `invalid value "5" for feature "tracing"`,
			note:      `accepted values: 0, 1, 2`,
		},
		{
			name:      "out of type",
			feature:   "tracing",
			raw:       "300",
			jsonValue: `300`,
			message:   `invalid value "300" for feature "tracing"`,
			note:      `accepted values: 0, 1, 2`,
		},
		{
			name:              "empty bool",
			feature:           "http3",
			raw:               "",
			jsonValue:         `""`,
			message:           `invalid boolean value "" for feature "http3"`,
			note:              `expected true or false (or 1 or 0)`,
			skipPerFeatureEnv: true,
		},
		{
			name:              "empty signed",
			feature:           "tracing",
			raw:               "",
			jsonValue:         `""`,
			message:           `invalid integer value "" for feature "tracing"`,
			skipPerFeatureEnv: true,
		},
		{
			name:              "empty unsigned",
			feature:           "width",
			raw:               "",
			jsonValue:         `""`,
			message:           `invalid unsigned integer value "" for feature "width"`,
			skipPerFeatureEnv: true,
		},
	}

	assertRendered := func(t *testing.T, err error, message, from, note string) {
		t.Helper()

		lines := []string{message}
		if from != "" {
			lines = append(lines, "  from: "+from)
		}

		if note != "" {
			lines = append(lines, "  note: "+note)
		}

		assert.Equal(t, message, err.Error())
		assert.Equal(t, note, errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, strings.Join(lines, "\n"), conga.DiagnosticOf(err).Render())
	}

	for _, testCase := range cases {
		t.Run(testCase.name+"/cli", func(t *testing.T) {
			app := conga.New[featureErrorMatrixCombinedCLI]().
				Name("task").
				EnableFeatures().
				Args([]string{"--feature-gates", testCase.feature + "=" + testCase.raw})

			err := app.RunContext(t.Context())

			assert.Error(t, err)
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 2, app.ExitCode(err))
			assertRendered(t, err, testCase.message, "", testCase.note)
		})

		t.Run(testCase.name+"/combined env", func(t *testing.T) {
			t.Setenv("CONGA_TEST_MATRIX_FEATURES", testCase.feature+"="+testCase.raw)

			app := conga.New[featureErrorMatrixCombinedCLI]().
				Name("task").
				EnableFeatures().
				Args([]string{})

			err := app.RunContext(t.Context())

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 1, app.ExitCode(err))
			assertRendered(t, err, testCase.message, "environment variable CONGA_TEST_MATRIX_FEATURES", testCase.note)
		})

		if !testCase.skipPerFeatureEnv {
			t.Run(testCase.name+"/per-feature env", func(t *testing.T) {
				envVar := "CONGA_TEST_MATRIX_FEATURE_" + strings.ToUpper(testCase.feature)
				t.Setenv(envVar, testCase.raw)

				app := conga.New[featureErrorMatrixPerFeatureCLI]().
					Name("task").
					EnableFeatures().
					Args([]string{})

				err := app.RunContext(t.Context())

				assert.Error(t, err)
				assertx.NotErrorAs[*conga.UsageError](t, err)
				assert.Equal(t, 1, app.ExitCode(err))
				assertRendered(t, err, testCase.message, "environment variable "+envVar, testCase.note)
			})
		}

		t.Run(testCase.name+"/config", func(t *testing.T) {
			configPath := writeConfigFile(t, fmt.Sprintf(`{"features": {%q: %s}}`, testCase.feature, testCase.jsonValue))
			// The value starts after `{"features": {"<feature>": `, on line 1.
			origin := fmt.Sprintf(`config key "features.%s" in config file %q, line 1, column %d`, testCase.feature, configPath, 19+len(testCase.feature))

			app := conga.New[featureErrorMatrixCombinedCLI]().
				Name("task").
				EnableFeatures().
				RegisterDecoder(".json", json.Decode).
				ConfigOptions(conga.ConfigExplicit(configPath)).
				Args([]string{})

			err := app.RunContext(t.Context())

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 1, app.ExitCode(err))
			assertRendered(t, err, testCase.message, origin, testCase.note)
		})
	}
}

func TestFeature_MalformedMapInput(t *testing.T) {
	t.Parallel()

	cliCases := []struct {
		name    string
		args    []string
		message string
		note    string
	}{
		{
			name:    "separate empty value",
			args:    []string{"--feature-gates", ""},
			message: "empty value for flag --feature-gates",
		},
		{
			name:    "separate missing equals",
			args:    []string{"--feature-gates", "x"},
			message: `invalid key-value pair "x" for flag --feature-gates`,
			note:    "expected KEY=VALUE",
		},
		{
			name:    "attached missing equals",
			args:    []string{"--feature-gates=x"},
			message: `invalid key-value pair "x" for flag --feature-gates`,
			note:    "expected KEY=VALUE",
		},
		{
			name:    "separate missing key",
			args:    []string{"--feature-gates", "=true"},
			message: `empty key in key-value pair "=true" for flag --feature-gates`,
		},
		{
			name:    "attached missing key",
			args:    []string{"--feature-gates==true"},
			message: `empty key in key-value pair "=true" for flag --feature-gates`,
		},
	}

	for _, testCase := range cliCases {
		t.Run("cli/"+testCase.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[featureErrorMatrixCombinedCLI]().
				Name("task").
				EnableFeatures().
				Args(testCase.args)

			err := app.RunContext(t.Context())

			assert.Error(t, err)
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, []string(nil), errlines.Origins(err))
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
		})
	}

	configCases := []struct {
		name     string
		document string
		message  string
		note     string
		column   int
	}{
		{
			name:     "string token missing equals",
			document: `{"features": "x"}`,
			message:  `invalid key-value pair "x" for section "features"`,
			note:     "expected KEY=VALUE",
			column:   14,
		},
		{
			name:     "list token missing equals",
			document: `{"features": ["x"]}`,
			message:  `invalid key-value pair "x" for section "features"`,
			note:     "expected KEY=VALUE",
			column:   15,
		},
	}

	for _, testCase := range configCases {
		t.Run("config/"+testCase.name, func(t *testing.T) {
			t.Parallel()

			configPath := writeConfigFile(t, testCase.document)
			app := conga.New[featureErrorMatrixCombinedCLI]().
				Name("task").
				EnableFeatures().
				RegisterDecoder(".json", json.Decode).
				ConfigOptions(conga.ConfigExplicit(configPath)).
				Args([]string{})

			err := app.RunContext(t.Context())

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, []string{fmt.Sprintf(`config key "features" in config file %q, line 1, column %d`, configPath, testCase.column)}, errlines.Origins(err))
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
		})
	}
}

func TestFeature_MalformedMapInput_Sequential(t *testing.T) {
	t.Run("combined env missing equals", func(t *testing.T) {
		t.Setenv("CONGA_TEST_MATRIX_FEATURES", "x")

		app := conga.New[featureErrorMatrixCombinedCLI]().
			Name("task").
			EnableFeatures().
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `invalid key-value pair "x" for flag --feature-gates`, err.Error())
		assert.Equal(t, []string{"environment variable CONGA_TEST_MATRIX_FEATURES"}, errlines.Origins(err))
		assert.Equal(t, "expected KEY=VALUE", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})
}

func TestFeature_CLIRepeatedFlags(t *testing.T) {
	t.Parallel()

	t.Run("combines distinct keys across separate and attached forms", func(t *testing.T) {
		t.Parallel()

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{
				"--feature-gates", "gentle-force=true",
				"--feature-gates=packages=true",
				"--force-all",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Ran)
		assert.True(t, cli.ActiveGentle)
		assert.True(t, cli.ActivePackages)
		assert.True(t, cli.ForceAll.Get())
		assert.Equal(t, conga.SourceCLI, cli.Features.Source())
	})

	t.Run("later separate flag overrides earlier attached flag", func(t *testing.T) {
		t.Parallel()

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{
				"--feature-gates=gentle-force=true",
				"--feature-gates", "gentle-force=false",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Ran)
		assert.False(t, cli.ActiveGentle)
		assert.Equal(t, conga.SourceCLI, cli.Features.Source())
	})

	t.Run("later attached flag overrides earlier separate flag", func(t *testing.T) {
		t.Parallel()

		var cli featureTestCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{
				"--feature-gates", "gentle-force=false",
				"--feature-gates=gentle-force=true",
				"--force-all",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Ran)
		assert.True(t, cli.ActiveGentle)
		assert.True(t, cli.ForceAll.Get())
		assert.Equal(t, conga.SourceCLI, cli.Features.Source())
	})
}

type featureUnsignedSet struct {
	Level uint8 `default:"1" enum:"1,2" help:"Unsigned level (0 = off)"`
}

type featureUnsignedCombinedCLI struct {
	noopRunner

	Features conga.Features[featureUnsignedSet] `config:"experiments" env:"CONGA_TEST_UNSIGNED_FEATURES" flag:"feature-gates"`

	Gated conga.OptionalFlag[string] `feature:"level" help:"Gated option"`
}

type featureUnsignedPerFeatureCLI struct {
	noopRunner

	Features conga.Features[featureUnsignedSet] `envprefix:"CONGA_TEST_UNSIGNED" flag:"feature-gates"`

	Gated conga.OptionalFlag[string] `feature:"level" help:"Gated option"`
}

type featureUnsignedDocValidCLI struct {
	noopRunner

	Features conga.Features[featureUnsignedSet] `config:"experiments" flag:"feature-gates"`

	Gated conga.OptionalFlag[string] `feature:"level" help:"Gated option"`
}

func (c *featureUnsignedDocValidCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("embedded").Section("experiments").Int("level", 2)
	handle.SetConfig(document)

	return nil
}

type featureUnsignedDocInvalidCLI struct {
	noopRunner

	Features conga.Features[featureUnsignedSet] `config:"experiments" flag:"feature-gates"`

	Gated conga.OptionalFlag[string] `feature:"level" help:"Gated option"`
}

func (c *featureUnsignedDocInvalidCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("embedded").Section("experiments").Int("level", -1)
	handle.SetConfig(document)

	return nil
}

func TestFeature_UnsignedLevel(t *testing.T) {
	t.Parallel()

	t.Run("non-zero default enables gate", func(t *testing.T) {
		t.Parallel()

		var cli featureUnsignedCombinedCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{"--gated", "on"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, uint8(1), cli.Features.Get().Level)
		assert.Equal(t, "on", cli.Gated.Get())
	})

	t.Run("cli sets level 2 and enables gate", func(t *testing.T) {
		t.Parallel()

		var cli featureUnsignedCombinedCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{
				"--feature-gates", "level=2",
				"--gated", "high",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, uint8(2), cli.Features.Get().Level)
		assert.Equal(t, conga.SourceCLI, cli.Features.Source())
		assert.Equal(t, "high", cli.Gated.Get())
	})

	t.Run("cli level 0 disables gate", func(t *testing.T) {
		t.Parallel()

		var cli featureUnsignedCombinedCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{
				"--feature-gates", "level=0",
				"--gated", "high",
			})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, `flag --gated requires feature "level"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("config document valid", func(t *testing.T) {
		t.Parallel()

		var cli featureUnsignedDocValidCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{"--gated", "doc"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, uint8(2), cli.Features.Get().Level)
		assert.Equal(t, conga.SourceConfig, cli.Features.Source())
		assert.Equal(t, "doc", cli.Gated.Get())
	})

	t.Run("config document invalid", func(t *testing.T) {
		t.Parallel()

		var cli featureUnsignedDocInvalidCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `invalid unsigned integer value "-1" for feature "level"`, err.Error())
		assert.Equal(t, []string{`config key "experiments.level" set by embedded`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("json valid", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"experiments": {"level": 2}}`)

		var cli featureUnsignedCombinedCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--gated", "json"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, uint8(2), cli.Features.Get().Level)
		assert.Equal(t, conga.SourceConfig, cli.Features.Source())
		assert.Equal(t, "json", cli.Gated.Get())
	})

	t.Run("yaml valid", func(t *testing.T) {
		t.Parallel()

		configPath := filepath.Join(t.TempDir(), "task.yml")
		assert.NoError(t, os.WriteFile(configPath, fixtureFeatureUnsignedValid, 0o600))

		var cli featureUnsignedCombinedCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".yml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"--gated", "yaml"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, uint8(2), cli.Features.Get().Level)
		assert.Equal(t, conga.SourceConfig, cli.Features.Source())
		assert.Equal(t, "yaml", cli.Gated.Get())
	})

	t.Run("why json renders active unsigned level and omits inactive gated flag", func(t *testing.T) {
		t.Parallel()

		type whyUnsignedCLI struct {
			noopRunner

			Features conga.Features[featureUnsignedSet] `config:"experiments" flag:"feature-gates"`

			Gated    conga.OptionalFlag[string] `feature:"level"  help:"Gated option"`
			Inactive conga.OptionalFlag[string] `feature:"!level" help:"Opposite option"`
		}

		var buffer bytes.Buffer

		app := conga.New[whyUnsignedCLI]().
			Name("task").
			EnableFeatures().
			EnableWhy(conga.WhyOptionJSON()).
			Stdout(&buffer).
			Args([]string{
				"--feature-gates", "level=2",
				"--why=json",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assertx.EqualJSON(
			t,
			goldenWhyFeatureUnsignedLevelJSON,
			buffer.String(),
			map[string]func(string) error{
				"<TIMESTAMP>": func(value string) error {
					_, err := time.Parse(time.RFC3339, value)

					return err
				},
				"<WORKDIR>": func(value string) error {
					if filepath.IsAbs(value) {
						return nil
					}

					return fmt.Errorf("working directory %q is not absolute", value)
				},
			},
		)
	})
}

func TestFeature_UnsignedLevel_Sequential(t *testing.T) {
	t.Run("combined env enables gate at level 2", func(t *testing.T) {
		t.Setenv("CONGA_TEST_UNSIGNED_FEATURES", "level=2")

		var cli featureUnsignedCombinedCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{"--gated", "env"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, uint8(2), cli.Features.Get().Level)
		assert.Equal(t, conga.SourceEnv, cli.Features.Source())
		assert.Equal(t, "env", cli.Gated.Get())
	})

	t.Run("combined env disables gate at level 0", func(t *testing.T) {
		t.Setenv("CONGA_TEST_UNSIGNED_FEATURES", "level=0")

		var cli featureUnsignedCombinedCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{"--gated", "env"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, `flag --gated requires feature "level"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("per-feature env enables gate at level 2", func(t *testing.T) {
		t.Setenv("CONGA_TEST_UNSIGNED_LEVEL", "2")

		var cli featureUnsignedPerFeatureCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{"--gated", "field-env"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, uint8(2), cli.Features.Get().Level)
		assert.Equal(t, conga.SourceEnv, cli.Features.Source())
		assert.Equal(t, "CONGA_TEST_UNSIGNED_LEVEL", cli.Features.SourceDetail())
		assert.Equal(t, "field-env", cli.Gated.Get())
	})

	t.Run("per-feature env disables gate at level 0", func(t *testing.T) {
		t.Setenv("CONGA_TEST_UNSIGNED_LEVEL", "0")

		var cli featureUnsignedPerFeatureCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{"--gated", "field-env"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, `flag --gated requires feature "level"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})
}

type featureSignedSet struct {
	Syntax int8 `enum:"1,2" help:"Signed syntax version (0 = off)"`
}

type featureSignedDocValidCLI struct {
	noopRunner

	Features conga.Features[featureSignedSet] `config:"experiments" flag:"feature-gates"`

	Gated conga.OptionalFlag[string] `feature:"syntax" help:"Gated option"`
}

func (c *featureSignedDocValidCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("embedded").Section("experiments").Int("syntax", int8(2))
	handle.SetConfig(document)

	return nil
}

type featureSignedDocInvalidCLI struct {
	noopRunner

	Features conga.Features[featureSignedSet] `config:"experiments" flag:"feature-gates"`

	Gated conga.OptionalFlag[string] `feature:"syntax" help:"Gated option"`
}

func (c *featureSignedDocInvalidCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("embedded").Section("experiments").Int("syntax", int8(-1))
	handle.SetConfig(document)

	return nil
}

func TestFeature_SignedLevel_ConfigDocument(t *testing.T) {
	t.Parallel()

	t.Run("config document valid", func(t *testing.T) {
		t.Parallel()

		var cli featureSignedDocValidCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{"--gated", "doc"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, int8(2), cli.Features.Get().Syntax)
		assert.Equal(t, conga.SourceConfig, cli.Features.Source())
		assert.Equal(t, "doc", cli.Gated.Get())
	})

	t.Run("config document invalid", func(t *testing.T) {
		t.Parallel()

		var cli featureSignedDocInvalidCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `invalid value "-1" for feature "syntax"`, err.Error())
		assert.Equal(t, []string{`config key "experiments.syntax" set by embedded`}, errlines.Origins(err))
		assert.Equal(t, "accepted values: 0, 1, 2", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})
}

type featureDecodersSet struct {
	GentleForce bool  `help:"Forces all dependent tasks"`
	Syntax      int8  `enum:"1,2"                        help:"Syntax version (0 = off)"`
	Quota       uint8 `enum:"1,2"                        help:"Quota level (0 = off)"`
}

type featureDecodersCLI struct {
	noopRunner

	Features conga.Features[featureDecodersSet] `config:"experiments" flag:"feature-gates"`

	ForceAll conga.OptionalFlag[bool]   `feature:"gentle-force" help:"Forces all dependent tasks"`
	SyntaxV2 conga.OptionalFlag[string] `feature:"syntax"       help:"Syntax v2 configuration"`
	MaxQuota conga.OptionalFlag[int]    `feature:"quota"        help:"Quota limit"`
}

func TestFeature_Decoders_TOMLAndHCL(t *testing.T) {
	t.Parallel()

	decoders := []struct {
		name       string
		extension  string
		decode     decoder.Func
		valid      []byte
		invalid    []byte
		invalidPos string
		typo       []byte
		typoPos    string
	}{
		{
			name:       "toml",
			extension:  ".toml",
			decode:     toml.Decode,
			valid:      fixtureFeatureDecodersValidTOML,
			invalid:    fixtureFeatureDecodersInvalidTOML,
			invalidPos: "",
			typo:       fixtureFeatureDecodersTypoTOML,
			typoPos:    "",
		},
		{
			name:       "hcl",
			extension:  ".hcl",
			decode:     hcl.Decode,
			valid:      fixtureFeatureDecodersValidHCL,
			invalid:    fixtureFeatureDecodersInvalidHCL,
			invalidPos: ", line 2, column 11",
			typo:       fixtureFeatureDecodersTypoHCL,
			typoPos:    ", line 2, column 3",
		},
	}

	for _, testCase := range decoders {
		t.Run("valid/"+testCase.name, func(t *testing.T) {
			t.Parallel()

			configPath := filepath.Join(t.TempDir(), "task"+testCase.extension)
			assert.NoError(t, os.WriteFile(configPath, testCase.valid, 0o600))

			var cli featureDecodersCLI

			app := conga.New(&cli).
				Name("task").
				EnableFeatures().
				RegisterDecoder(testCase.extension, testCase.decode).
				ConfigOptions(conga.ConfigExplicit(configPath)).
				Args([]string{})

			err := app.RunContext(t.Context())

			assert.NoError(t, err)
			assert.True(t, cli.Features.Get().GentleForce)
			assert.Equal(t, int8(2), cli.Features.Get().Syntax)
			assert.Equal(t, uint8(1), cli.Features.Get().Quota)
			assert.True(t, cli.ForceAll.Get())
			assert.Equal(t, "on", cli.SyntaxV2.Get())
			assert.Equal(t, 10, cli.MaxQuota.Get())
		})

		t.Run("invalid/"+testCase.name, func(t *testing.T) {
			t.Parallel()

			configPath := filepath.Join(t.TempDir(), "task"+testCase.extension)
			assert.NoError(t, os.WriteFile(configPath, testCase.invalid, 0o600))

			var cli featureDecodersCLI

			app := conga.New(&cli).
				Name("task").
				EnableFeatures().
				RegisterDecoder(testCase.extension, testCase.decode).
				ConfigOptions(conga.ConfigExplicit(configPath)).
				Args([]string{})

			err := app.RunContext(t.Context())

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, `invalid value "3" for feature "quota"`, err.Error())
			assert.Equal(t, []string{fmt.Sprintf(`config key "experiments.quota" in config file %q%s`, configPath, testCase.invalidPos)}, errlines.Origins(err))
			assert.Equal(t, "accepted values: 0, 1, 2", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
		})

		t.Run("typo/"+testCase.name, func(t *testing.T) {
			t.Parallel()

			configPath := filepath.Join(t.TempDir(), "task"+testCase.extension)
			assert.NoError(t, os.WriteFile(configPath, testCase.typo, 0o600))

			var cli featureDecodersCLI

			app := conga.New(&cli).
				Name("task").
				EnableFeatures().
				RegisterDecoder(testCase.extension, testCase.decode).
				ConfigOptions(conga.ConfigExplicit(configPath)).
				Args([]string{})

			err := app.RunContext(t.Context())

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, `unknown feature "gentl-force" in section "experiments"`, err.Error())
			assert.Equal(t, []string{fmt.Sprintf(`config file %q%s`, configPath, testCase.typoPos)}, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
		})
	}

	t.Run("invalid signed/toml", func(t *testing.T) {
		t.Parallel()

		configPath := filepath.Join(t.TempDir(), "task.toml")
		assert.NoError(t, os.WriteFile(configPath, fixtureFeatureDecodersInvalidSignedTOML, 0o600))

		var cli featureDecodersCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".toml", toml.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `invalid value "3" for feature "syntax"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf(`config key "experiments.syntax" in config file %q`, configPath)}, errlines.Origins(err))
		assert.Equal(t, "accepted values: 0, 1, 2", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("invalid signed/hcl", func(t *testing.T) {
		t.Parallel()

		configPath := filepath.Join(t.TempDir(), "task.hcl")
		assert.NoError(t, os.WriteFile(configPath, fixtureFeatureDecodersInvalidSignedHCL, 0o600))

		var cli featureDecodersCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".hcl", hcl.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `invalid value "3" for feature "syntax"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf(`config key "experiments.syntax" in config file %q, line 2, column 12`, configPath)}, errlines.Origins(err))
		assert.Equal(t, "accepted values: 0, 1, 2", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("invalid bool/toml", func(t *testing.T) {
		t.Parallel()

		configPath := filepath.Join(t.TempDir(), "task.toml")
		assert.NoError(t, os.WriteFile(configPath, fixtureFeatureDecodersInvalidBoolTOML, 0o600))

		var cli featureDecodersCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".toml", toml.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `invalid boolean value "maybe" for feature "gentle-force"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf(`config key "experiments.gentle-force" in config file %q`, configPath)}, errlines.Origins(err))
		assert.Equal(t, "expected true or false (or 1 or 0)", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("invalid bool/hcl", func(t *testing.T) {
		t.Parallel()

		configPath := filepath.Join(t.TempDir(), "task.hcl")
		assert.NoError(t, os.WriteFile(configPath, fixtureFeatureDecodersInvalidBoolHCL, 0o600))

		var cli featureDecodersCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".hcl", hcl.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `invalid boolean value "maybe" for feature "gentle-force"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf(`config key "experiments.gentle-force" in config file %q, line 2, column 18`, configPath)}, errlines.Origins(err))
		assert.Equal(t, "expected true or false (or 1 or 0)", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})
}

//nolint:paralleltest // dotenv.LoadWithOrigins(t.Setenv, ...) mutates the process environment.
func TestFeature_Dotenv_ErrorOrigins(t *testing.T) {
	t.Run("invalid per-feature unsigned env value names dotenv file", func(t *testing.T) {
		envPath := filepath.Join(t.TempDir(), ".env")
		assert.NoError(t, os.WriteFile(envPath, []byte("CONGA_TEST_UNSIGNED_LEVEL=300\n"), 0o600))

		app := conga.New[featureUnsignedPerFeatureCLI]().
			Name("task").
			EnableFeatures().
			Dotenv(envPath).
			SetenvFunc(t.Setenv).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `invalid value "300" for feature "level"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf("environment variable CONGA_TEST_UNSIGNED_LEVEL in .env file %q", envPath)}, errlines.Origins(err))
		assert.Equal(t, "accepted values: 0, 1, 2", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("unknown combined-env feature names dotenv file", func(t *testing.T) {
		envPath := filepath.Join(t.TempDir(), ".env")
		assert.NoError(t, os.WriteFile(envPath, []byte("CONGA_TEST_UNSIGNED_FEATURES=leval=2\n"), 0o600))

		app := conga.New[featureUnsignedCombinedCLI]().
			Name("task").
			EnableFeatures().
			Dotenv(envPath).
			SetenvFunc(t.Setenv).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `unknown feature "leval"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf("environment variable CONGA_TEST_UNSIGNED_FEATURES in .env file %q", envPath)}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `did you mean "level"?`, errlines.Hint(err))
	})
}

func TestFeature_ConfigFile_PrunedConfigKeyShapes(t *testing.T) {
	t.Parallel()

	t.Run("root flag with config dash fails as excluded key", func(t *testing.T) {
		t.Parallel()

		type excludedCLI struct {
			noopRunner

			Features conga.Features[featureExperiments] `flag:"feature-gates"`

			Excluded conga.OptionalFlag[bool] `config:"-" feature:"gentle-force" help:"Excluded flag"`
		}

		configPath := writeConfigFile(t, `{"excluded": true}`)
		app := conga.New[excludedCLI]().
			Name("task").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `key "excluded" is excluded from config files in command "task"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 2", configPath)}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.NotContains(t, err.Error(), "requires feature")
	})

	t.Run("root flag with config dash does not shadow active sibling claiming the key", func(t *testing.T) {
		t.Parallel()

		type excludedSiblingCLI struct {
			noopRunner

			Features conga.Features[featureExperiments] `flag:"feature-gates"`

			Active   conga.OptionalFlag[bool] `config:"excluded" help:"Active sibling claiming the config key"`
			Excluded conga.OptionalFlag[bool] `config:"-"        feature:"gentle-force"                        help:"Excluded flag"`
		}

		configPath := writeConfigFile(t, `{"excluded": true}`)

		var cli excludedSiblingCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Active.Get())
		assert.Equal(t, conga.SourceConfig, cli.Active.Source())
		assert.False(t, cli.Excluded.IsSet())
	})

	t.Run("root flag with explicit config key rejects custom key", func(t *testing.T) {
		t.Parallel()

		type customKeyCLI struct {
			noopRunner

			Features conga.Features[featureExperiments] `flag:"feature-gates"`

			ForceAll conga.OptionalFlag[bool] `config:"custom-key" feature:"gentle-force" help:"Custom key flag"`
		}

		configPath := writeConfigFile(t, `{"custom-key": true}`)
		app := conga.New[customKeyCLI]().
			Name("task").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `flag --force-all requires feature "gentle-force"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 2", configPath)}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("subcommand flag with already-qualified config key", func(t *testing.T) {
		t.Parallel()

		type qualifiedSubCmd struct {
			noopRunner

			Beta conga.OptionalFlag[string] `config:"sub.qualified-key" help:"Qualified key flag"`
		}

		type qualifiedCLI struct {
			noopRunner

			Features conga.Features[featureExperiments] `flag:"feature-gates"`

			Sub conga.Command[qualifiedSubCmd] `feature:"packages" summary:"Subcommand"`
		}

		configPath := filepath.Join(t.TempDir(), "task.yml")
		assert.NoError(t, os.WriteFile(configPath, fixtureFeatureQualifiedSubKey, 0o600))

		app := conga.New[qualifiedCLI]().
			Name("task").
			EnableFeatures().
			RegisterDecoder(".yml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `flag --beta requires feature "packages"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf("config file %q, line 2, column 3", configPath)}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("nested pruned subcommand subtree rejects grandchild flag key", func(t *testing.T) {
		t.Parallel()

		type leafNodeCmd struct {
			noopRunner

			Wait conga.OptionalFlag[string] `help:"Wait timeout"`
		}

		type midClusterSubCmd struct {
			Node conga.Command[leafNodeCmd] `summary:"Node"`
		}

		type nestedPrunedCLI struct {
			noopRunner

			Features conga.Features[featureExperiments] `flag:"feature-gates"`

			Cluster conga.Command[midClusterSubCmd] `feature:"packages" summary:"Cluster"`
		}

		configPath := filepath.Join(t.TempDir(), "task.yml")
		assert.NoError(t, os.WriteFile(configPath, fixtureFeatureNestedPrunedSubtree, 0o600))

		app := conga.New[nestedPrunedCLI]().
			Name("task").
			EnableFeatures().
			RegisterDecoder(".yml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `flag --wait requires feature "packages"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf("config file %q, line 3, column 5", configPath)}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("P gated sibling does not claim active sibling's config key", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Features conga.Features[featureExperiments] `flag:"feature-gates"`

			Host   conga.OptionalFlag[string] `config:"server"`
			Server conga.OptionalFlag[string] `config:"upstream" feature:"gentle-force"`
		}

		configPath := writeConfigFile(t, `{"server":"v"}`)

		var cli CLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "v", cli.Host.Get())
		assert.Equal(t, conga.SourceConfig, cli.Host.Source())
		assert.Equal(t, configPath, cli.Host.SourceDetail())
		assert.Equal(t, "", cli.Server.Get())
		assert.Equal(t, conga.SourceNone, cli.Server.Source())
	})

	t.Run("gated nested command does not claim same-named sibling section", func(t *testing.T) {
		t.Parallel()

		type nodeCmd struct {
			noopRunner

			Wait conga.OptionalFlag[string]
		}

		type clusterCmd struct {
			Node conga.Command[nodeCmd] `feature:"packages"`
		}

		type CLI struct {
			Features conga.Features[featureExperiments] `flag:"feature-gates"`

			Node    conga.Command[nodeCmd]
			Cluster conga.Command[clusterCmd]
		}

		configPath := writeConfigFile(t, `{"node":{"wait":"5"}}`)

		var cli CLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{"node"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "5", cli.Node.Get().Wait.Get())
		assert.Equal(t, conga.SourceConfig, cli.Node.Get().Wait.Source())
		assert.Equal(t, configPath, cli.Node.Get().Wait.SourceDetail())
	})

	t.Run("snake case gated subcommand rejects key spelled in snake case", func(t *testing.T) {
		t.Parallel()

		type dryRunCmd struct {
			noopRunner

			MaxWait conga.OptionalFlag[string]
		}

		type CLI struct {
			noopRunner

			Features conga.Features[featureExperiments] `flag:"feature-gates"`

			DryRun conga.Command[dryRunCmd] `feature:"packages"`
		}

		configPath := writeConfigFile(t, `{"dry_run":{"max_wait":"5"}}`)

		app := conga.New[CLI]().
			Name("task").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath), conga.ConfigKeyCase(conga.SnakeCase)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `flag --max-wait requires feature "packages"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 13", configPath)}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("excluded gated sibling declared before active sibling does not shadow key", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Features conga.Features[featureExperiments] `flag:"feature-gates"`

			Server conga.OptionalFlag[string] `config:"-"      feature:"gentle-force"`
			Host   conga.OptionalFlag[string] `config:"server"`
		}

		configPath := writeConfigFile(t, `{"server":"v"}`)

		var cli CLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "v", cli.Host.Get())
		assert.Equal(t, conga.SourceConfig, cli.Host.Source())
		assert.Equal(t, configPath, cli.Host.SourceDetail())
		assert.Equal(t, "", cli.Server.Get())
		assert.Equal(t, conga.SourceNone, cli.Server.Source())
	})

	t.Run("nested subcommand flag with config key rejects scoped key", func(t *testing.T) {
		t.Parallel()

		type nodeCmd struct {
			noopRunner

			Wait conga.OptionalFlag[string] `config:"wait-key"`
		}

		type clusterCmd struct {
			Node conga.Command[nodeCmd]
		}

		type CLI struct {
			noopRunner

			Features conga.Features[featureExperiments] `flag:"feature-gates"`

			Cluster conga.Command[clusterCmd] `feature:"packages"`
		}

		configPath := writeConfigFile(t, `{"cluster":{"node":{"wait-key":"5"}}}`)

		app := conga.New[CLI]().
			Name("task").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `flag --wait requires feature "packages"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 21", configPath)}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("subcommand flag excluded from config fails as excluded key", func(t *testing.T) {
		t.Parallel()

		type adminCmd struct {
			noopRunner

			Beta conga.OptionalFlag[string] `config:"-" feature:"packages"`
		}

		type CLI struct {
			noopRunner

			Features conga.Features[featureExperiments] `flag:"feature-gates"`

			Admin conga.Command[adminCmd]
		}

		configPath := writeConfigFile(t, `{"admin":{"beta":"x"}}`)

		app := conga.New[CLI]().
			Name("task").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `key "beta" is excluded from config files in command "admin"`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 11", configPath)}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})
}

func TestFeature_ConfigFile_SectionUnderExcludedFeatures(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Features conga.Features[featureExperiments] `flag:"features"`
		Dir      conga.OptionalFlag[string]         `config:"features.dir"`
	}

	configPath := writeConfigFile(t, `{"features":{"dir":"x"}}`)

	var cli CLI

	app := conga.New(&cli).
		Name("t").
		EnableFeatures().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "x", cli.Dir.Get())
	assert.Equal(t, conga.SourceConfig, cli.Dir.Source())
	assert.Equal(t, configPath, cli.Dir.SourceDetail())
}

type featureGatedConfigFileCLI struct {
	noopRunner

	Config conga.ConfigFile `feature:"gentle-force" help:"Config file"`

	Features conga.Features[featureExperiments] `config:"experiments" flag:"feature-gates"`

	Host conga.OptionalFlag[string] `help:"Target host"`
}

func TestFeature_GatedConfigFile(t *testing.T) {
	t.Parallel()

	t.Run("inactive help omits config file flag", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[featureGatedConfigFileCLI]().
			Name("task").
			EnableFeatures().
			Stdout(&buffer).
			Args([]string{"--help"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpFeatureGatedConfigFile, buffer.String())
		assert.NotContains(t, buffer.String(), "--config-file")
	})

	t.Run("inactive rejects config file flag on CLI", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"host": "example.com"}`)
		app := conga.New[featureGatedConfigFileCLI]().
			Name("task").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", configPath})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, `flag --config-file requires feature "gentle-force"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("inactive with explicit config binds normal flags without populating container", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"host": "explicit.example"}`)

		var cli featureGatedConfigFileCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "explicit.example", cli.Host.Get())
		assert.False(t, cli.Config.IsSet())
		assert.Equal(t, "", cli.Config.Path())
	})

	t.Run("active loads config file flag and binds flags", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"host": "active.example"}`)

		var cli featureGatedConfigFileCLI

		app := conga.New(&cli).
			Name("task").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			Args([]string{
				"--feature-gates", "gentle-force=true",
				"--config-file", configPath,
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "active.example", cli.Host.Get())
		assert.True(t, cli.Config.IsSet())
		assert.Equal(t, configPath, cli.Config.Path())
	})
}

func TestFeature_GatedConfigFile_WhyUnknownFeature(t *testing.T) {
	t.Chdir(t.TempDir())

	assert.NoError(t, os.WriteFile("typo.yaml", []byte("experiments:\n  gntle-force: true\n"), 0o600))

	var buffer bytes.Buffer

	app := conga.New[featureGatedConfigFileCLI]().
		Name("task").
		EnableFeatures().
		EnableWhy().
		Stdout(&buffer).
		RegisterDecoder(".yaml", yaml.Decode).
		Args([]string{
			"--config-file", "typo.yaml",
			"--why",
		})

	err := app.RunContext(t.Context())

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `unknown feature "gntle-force" in section "experiments"`, err.Error())
	assert.Equal(t, []string{`config file "typo.yaml", line 2, column 3`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
	assert.Equal(t, goldenWhyFeatureGatedConfigFileTypo, buffer.String())
}

type featureGatedEnvConfigFileCLI struct {
	noopRunner

	Config conga.ConfigFile `env:"CONGA_TEST_GATED_CONFIG" feature:"gentle-force" help:"Config file"`

	Features conga.Features[featureExperiments] `config:"experiments" flag:"feature-gates"`

	Host conga.OptionalFlag[string] `help:"Target host"`
}

func TestFeature_GatedConfigFile_WhyUnknownFeatureNamedByEnv(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("CONGA_TEST_GATED_CONFIG", "typo.yaml")

	assert.NoError(t, os.WriteFile("typo.yaml", []byte("experiments:\n  gntle-force: true\n"), 0o600))

	var buffer bytes.Buffer

	app := conga.New[featureGatedEnvConfigFileCLI]().
		Name("task").
		EnableFeatures().
		EnableWhy().
		Stdout(&buffer).
		RegisterDecoder(".yaml", yaml.Decode).
		Args([]string{"--why"})

	err := app.RunContext(t.Context())

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `unknown feature "gntle-force" in section "experiments"`, err.Error())
	assert.Equal(t, []string{`config file "typo.yaml", line 2, column 3`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
	assert.Equal(t, goldenWhyFeatureGatedConfigFileEnvTypo, buffer.String())
}

func TestFeature_GatedConfigFile_WhyMissingFile(t *testing.T) {
	t.Chdir(t.TempDir())

	var buffer bytes.Buffer

	app := conga.New[featureGatedConfigFileCLI]().
		Name("task").
		EnableFeatures().
		EnableWhy().
		Stdout(&buffer).
		RegisterDecoder(".yaml", yaml.Decode).
		Args([]string{
			"--config-file", "missing.yaml",
			"--why",
		})

	err := app.RunContext(t.Context())

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `config file "missing.yaml" does not exist`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, goldenWhyFeatureGatedConfigFileMissing, buffer.String())
}

type builtinSurvivalCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile                   `help:"Config file"`
	Features   conga.Features[featureExperiments] `config:"experiments" env:"CONGA_TEST_BUILTIN_FEATURES" flag:"feature-gates"`

	Prof  conga.OptionalFlag[bool] `bootstrap:"true"       help:"Profile startup"`
	Force conga.OptionalFlag[bool] `feature:"gentle-force" help:"Forces task execution"`

	Work  conga.Command[builtinSurvivalWork] `summary:"Run the tasks"`
	Gated conga.Command[builtinSurvivalWork] `feature:"packages"      summary:"Manage packages"`

	Help       conga.HelpCommand       `summary:"Show help"`
	Version    conga.VersionCommand    `summary:"Show version information"`
	Completion conga.CompletionCommand `summary:"Generate shell completion scripts"`

	Bootstraps int
}

func (c *builtinSurvivalCLI) Bootstrap(context.Context, *conga.Bootstrap) error {
	c.Bootstraps++

	if c.Prof.Get() {
		return errors.New("profiler unavailable")
	}

	return nil
}

type builtinSurvivalWork struct {
	noopRunner

	Jobs conga.OptionalFlag[int] `help:"Parallel jobs"`
}

func builtinSurvivalApp(app *conga.App[builtinSurvivalCLI], searchDir string, stdout *bytes.Buffer, args []string) *conga.App[builtinSurvivalCLI] {
	return app.
		Name("tool").
		Version("1.2.3").
		EnableFeatures().
		EnableCompletion().
		EnableWhy().
		Stdout(stdout).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(searchDir)).
		Args(args)
}

// builtinSurvivalScript returns the bash completion script of a run whose
// configuration loads.
func builtinSurvivalScript(t *testing.T) string {
	t.Helper()

	var buffer bytes.Buffer

	app := builtinSurvivalApp(conga.New[builtinSurvivalCLI](), t.TempDir(), &buffer, []string{"completion", "bash"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Contains(t, buffer.String(), "__complete bash")

	return buffer.String()
}

// builtinSurvivalVersion is what the version command prints.
func builtinSurvivalVersion() string {
	return fmt.Sprintf(
		"tool:\n Version:    1.2.3\n Go version: %s\n OS/Arch:    %s/%s\n",
		runtime.Version(), runtime.GOOS, runtime.GOARCH,
	)
}

type builtinSurvivalCommand struct {
	name string
	args []string
	want string
}

func builtinSurvivalCommands(t *testing.T) []builtinSurvivalCommand {
	t.Helper()

	versionJSON := fmt.Sprintf(
		`{"version":"1.2.3","gitCommit":"","built":"","goVersion":%q,"os":%q,"arch":%q,"modified":false}`+"\n",
		runtime.Version(), runtime.GOOS, runtime.GOARCH,
	)

	return []builtinSurvivalCommand{
		{name: "version", args: []string{"version"}, want: builtinSurvivalVersion()},
		{name: "version as JSON", args: []string{"version", "--json"}, want: versionJSON},
		{name: "help", args: []string{"help"}, want: goldenHelpBuiltinSurvivalRoot},
		{name: "help for a command", args: []string{"help", "work"}, want: goldenHelpBuiltinSurvivalWork},
		{name: "completion", args: []string{"completion", "bash"}, want: builtinSurvivalScript(t)},
	}
}

// TestFeature_BuiltinCommandsSurviveBrokenConfig runs the help, version and
// completion commands against each way the configuration can fail. Each
// failure also has a case showing that it stops an ordinary command.
func TestFeature_BuiltinCommandsSurviveBrokenConfig(t *testing.T) {
	t.Parallel()

	breakages := []struct {
		name       string
		args       []string
		namedFile  string
		searchFile string
		wantError  string
		wantNote   string
		wantUsage  bool
		wantExit   int
	}{
		{name: "malformed file named by the flag", namedFile: `{`, wantError: `cannot parse config file %q: line 1, column 2: unexpected EOF`, wantExit: 1},
		{name: "malformed file on the search path", searchFile: `{`, wantError: `cannot parse config file %q: line 1, column 2: unexpected EOF`, wantExit: 1},
		{name: "failing Bootstrap", args: []string{"--prof"}, wantError: "profiler unavailable", wantExit: 1},
		{
			name: "invalid bootstrap flag value", args: []string{"--prof=x"},
			wantError: `invalid boolean value "x" for flag --prof`,
			wantNote:  "expected true or false (or 1 or 0)", wantUsage: true, wantExit: 2,
		},
		{
			name: "unknown feature", args: []string{"--feature-gates", "bogus=true"},
			wantError: `unknown feature "bogus"`, wantUsage: true, wantExit: 2,
		},
	}

	for _, breakage := range breakages {
		t.Run(breakage.name, func(t *testing.T) {
			t.Parallel()

			setup := func(t *testing.T, command []string) (string, string, []string) {
				t.Helper()

				searchDir := t.TempDir()
				path := ""

				if breakage.searchFile != "" {
					path = filepath.Join(searchDir, "config.json")
					assert.NoError(t, os.WriteFile(path, []byte(breakage.searchFile), 0o600))
				}

				args := slices.Clone(breakage.args)
				if breakage.namedFile != "" {
					path = writeConfigFile(t, breakage.namedFile)
					args = append(args, "--config-file", path)
				}

				return searchDir, path, append(args, command...)
			}

			t.Run("stops an ordinary command", func(t *testing.T) {
				t.Parallel()

				var buffer bytes.Buffer

				searchDir, path, args := setup(t, []string{"work"})
				app := builtinSurvivalApp(conga.New[builtinSurvivalCLI](), searchDir, &buffer, args)

				err := app.Run()

				assert.Error(t, err)

				wantError := breakage.wantError
				if path != "" {
					wantError = fmt.Sprintf(wantError, path)
				}

				assert.Equal(t, wantError, err.Error())

				if breakage.wantUsage {
					assertx.ErrorAs[*conga.UsageError](t, err)
				} else {
					assertx.NotErrorAs[*conga.UsageError](t, err)
				}

				assert.Zero(t, errlines.Origins(err))
				assert.Equal(t, breakage.wantNote, errlines.Note(err))
				assert.Equal(t, "", errlines.Hint(err))
				assert.Equal(t, breakage.wantExit, app.ExitCode(err))
				assert.Equal(t, "", buffer.String())
			})

			for _, command := range builtinSurvivalCommands(t) {
				t.Run(command.name, func(t *testing.T) {
					t.Parallel()

					var buffer bytes.Buffer

					searchDir, _, args := setup(t, command.args)
					app := builtinSurvivalApp(conga.New[builtinSurvivalCLI](), searchDir, &buffer, args)

					err := app.Run()

					assert.NoError(t, err)
					assert.Equal(t, 0, app.ExitCode(err))
					assert.Equal(t, command.want, buffer.String())
				})
			}
		})
	}

	t.Run("gated flag before the help command with a malformed file", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		args := []string{
			"--config-file", writeConfigFile(t, `{`),
			"--force",
			"help",
		}
		app := builtinSurvivalApp(conga.New[builtinSurvivalCLI](), t.TempDir(), &buffer, args)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 0, app.ExitCode(err))
		assert.Equal(t, goldenHelpBuiltinSurvivalRoot, buffer.String())
	})
}

func TestFeature_BuiltinCommandsSurviveBrokenConfig_Sequential(t *testing.T) {
	t.Run("stops an ordinary command", func(t *testing.T) {
		t.Setenv("CONGA_TEST_BUILTIN_FEATURES", "bogus=true")

		var buffer bytes.Buffer

		app := builtinSurvivalApp(conga.New[builtinSurvivalCLI](), t.TempDir(), &buffer, []string{"work"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `unknown feature "bogus"`, err.Error())
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, []string{"environment variable CONGA_TEST_BUILTIN_FEATURES"}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", buffer.String())
	})

	for _, command := range builtinSurvivalCommands(t) {
		t.Run(command.name, func(t *testing.T) {
			t.Setenv("CONGA_TEST_BUILTIN_FEATURES", "bogus=true")

			var buffer bytes.Buffer

			app := builtinSurvivalApp(conga.New[builtinSurvivalCLI](), t.TempDir(), &buffer, command.args)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, 0, app.ExitCode(err))
			assert.Equal(t, command.want, buffer.String())
		})
	}
}

func TestFeature_BuiltinCommandsKeepTheirUsageErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		args        []string
		wantError   string
		wantNote    string
		wantCommand string
	}{
		{
			name: "invalid version flag value", args: []string{"version", "--json=bad"},
			wantError: `invalid boolean value "bad" for flag --json`, wantCommand: "tool version",
			wantNote: "expected true or false (or 1 or 0)",
		},
		{
			name: "unknown help topic", args: []string{"help", "nope"},
			wantError: `unknown command "nope"`, wantCommand: "tool",
		},
		{
			name: "unknown completion shell", args: []string{"completion", "nope"},
			wantError: `unknown shell "nope"`, wantCommand: "tool completion",
			wantNote: "supported shells: bash, elvish, fish, nushell, powershell, zsh",
		},
		{
			name: "help for a gated command", args: []string{"help", "gated"},
			wantError: `unknown command "gated"`, wantCommand: "tool",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			args := append([]string{"--config-file", writeConfigFile(t, `{`)}, test.args...)
			app := builtinSurvivalApp(conga.New[builtinSurvivalCLI](), t.TempDir(), &buffer, args)

			err := app.Run()

			usageErr := assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, test.wantError, err.Error())
			assert.Zero(t, errlines.Origins(err))
			assert.Equal(t, test.wantNote, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Equal(t, test.wantCommand, usageErr.CommandPath())
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, "", buffer.String())
		})
	}
}

func TestFeature_VersionCommandSkipsBootstrapAndConfig(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"experiments": {"gentle-force": true}}`)

	var loads atomic.Int64

	decode := func(data []byte) (*decoder.Object, error) {
		loads.Add(1)

		return json.Decode(data)
	}

	var (
		buffer bytes.Buffer
		cli    builtinSurvivalCLI
	)

	// This RegisterDecoder replaces the one builtinSurvivalApp registered, so
	// that loads counts every decode.
	app := builtinSurvivalApp(conga.New(&cli), t.TempDir(), &buffer, []string{"--config-file", configPath, "version"}).
		RegisterDecoder(".json", decode)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, int64(0), loads.Load())
	assert.Equal(t, 0, cli.Bootstraps)
	assert.Equal(t, builtinSurvivalVersion(), buffer.String())
}

// TestFeature_VersionSkipsGateChecks passes a gated flag to --version and to
// the version command, with the feature on in the config file and off.
func TestFeature_VersionSkipsGateChecks(t *testing.T) {
	t.Parallel()

	line := fmt.Sprintf("tool has version 1.2.3 built with %s\n", runtime.Version())

	tests := []struct {
		name    string
		content string
		request string
		want    string
	}{
		{name: "flag with the feature on", content: `{"experiments": {"gentle-force": true}}`, request: "--version", want: line},
		{name: "command with the feature on", content: `{"experiments": {"gentle-force": true}}`, request: "version", want: builtinSurvivalVersion()},
		{name: "flag with the feature off", content: `{}`, request: "--version", want: line},
		{name: "command with the feature off", content: `{}`, request: "version", want: builtinSurvivalVersion()},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			args := []string{
				"--config-file", writeConfigFile(t, test.content),
				"--force",
				test.request,
			}
			app := builtinSurvivalApp(conga.New[builtinSurvivalCLI](), t.TempDir(), &buffer, args)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, 0, app.ExitCode(err))
			assert.Equal(t, test.want, buffer.String())
		})
	}
}

func TestFeature_HelpCommandKeepsGateChecks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		args        []string
		wantCommand string
	}{
		{name: "help command", args: []string{"--force", "help"}, wantCommand: "tool help"},
		{name: "completion command", args: []string{"--force", "completion", "bash"}, wantCommand: "tool completion"},
		{name: "version command under --help", args: []string{"--force", "version", "--help"}, wantCommand: "tool version"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := builtinSurvivalApp(conga.New[builtinSurvivalCLI](), t.TempDir(), &buffer, test.args)

			err := app.Run()

			usageErr := assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `flag --force requires feature "gentle-force"`, err.Error())
			assert.Zero(t, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Equal(t, test.wantCommand, usageErr.CommandPath())
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, "", buffer.String())
		})
	}
}

func TestFeature_VersionCommandWhy_ConfigFails(t *testing.T) {
	t.Parallel()

	t.Run("malformed file prints the report before the error", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		searchDir := t.TempDir()
		configPath := filepath.Join(searchDir, "config.json")
		assert.NoError(t, os.WriteFile(configPath, []byte(`{`), 0o600))

		app := builtinSurvivalApp(conga.New[builtinSurvivalCLI](), searchDir, &buffer, []string{"version", "--why"})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, fmt.Sprintf("cannot parse config file %q: line 1, column 2: unexpected EOF", configPath), err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))

		report := strings.NewReplacer("SEARCH_DIR", searchDir, "CONFIG_PATH", configPath)
		assert.Equal(t, report.Replace(goldenWhyBuiltinSurvivalVersion), buffer.String())
	})

	t.Run("failing Bootstrap", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := builtinSurvivalApp(conga.New[builtinSurvivalCLI](), t.TempDir(), &buffer, []string{"--prof", "version", "--why"})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "profiler unavailable", err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", buffer.String())
	})

	t.Run("unknown feature", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		args := []string{
			"--feature-gates", "bogus=true",
			"version",
			"--why",
		}
		app := builtinSurvivalApp(conga.New[builtinSurvivalCLI](), t.TempDir(), &buffer, args)

		err := app.Run()

		usageErr := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown feature "bogus"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, "tool version", usageErr.CommandPath())
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, "", buffer.String())
	})
}
