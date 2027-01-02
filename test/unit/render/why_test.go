package render_test

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	stdjson "encoding/json/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/decoder/yaml"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/jsonwire"
	"github.com/conga-sh/conga/internal/spec"
)

func TestBuiltinHoist_HelpWithEnvSourcedMissingConfigPath(t *testing.T) {
	var buffer bytes.Buffer

	app := conga.New[hoistConfigCLI]().
		Name("cloudctl").
		EnvPrefix("CONGA_TEST_HOIST_").
		Stdout(&buffer).
		Args([]string{"--help"})

	t.Setenv("CONGA_TEST_HOIST_CONFIG", "missing-from-env-help.yaml")

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpHoistSingleConfigHelp, buffer.String())
}

func TestBuiltinHoist_VersionWithEnvSourcedMissingConfigPath(t *testing.T) {
	var buffer bytes.Buffer

	app := conga.New[hoistConfigCLI]().
		Name("cloudctl").
		EnvPrefix("CONGA_TEST_HOIST_").
		Version("1.2.3").
		Stdout(&buffer).
		Args([]string{"--version"})

	t.Setenv("CONGA_TEST_HOIST_CONFIG", "missing-from-env-version.yaml")

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("cloudctl has version 1.2.3 built with %s\n", runtime.Version()), buffer.String())
}

func TestBuiltinHoist_BuiltinsWithBlankOrEmptyItemConfigPathEnv(t *testing.T) {
	for _, envValue := range []string{" ", "a,"} {
		for _, flag := range []string{"--help", "--version"} {
			t.Run(fmt.Sprintf("single %q %s", envValue, flag), func(t *testing.T) {
				t.Setenv("CONGA_TEST_HOIST_CONFIG", envValue)

				var buffer bytes.Buffer

				app := conga.New[hoistConfigCLI]().
					Name("cloudctl").
					EnvPrefix("CONGA_TEST_HOIST_").
					Version("1.2.3").
					Stdout(&buffer).
					Args([]string{flag})

				err := app.Run()

				assert.NoError(t, err)

				if flag == "--version" {
					assert.Equal(t, fmt.Sprintf("cloudctl has version 1.2.3 built with %s\n", runtime.Version()), buffer.String())
				} else {
					assert.Equal(t, goldenHelpHoistSingleConfigHelp, buffer.String())
				}
			})

			t.Run(fmt.Sprintf("multi %q %s", envValue, flag), func(t *testing.T) {
				t.Setenv("CONGA_TEST_HOIST_CONFIG", envValue)

				var buffer bytes.Buffer

				app := conga.New[hoistMultiConfigCLI]().
					Name("cloudctl").
					EnvPrefix("CONGA_TEST_HOIST_").
					Version("1.2.3").
					Stdout(&buffer).
					Args([]string{flag})

				err := app.Run()

				assert.NoError(t, err)

				if flag == "--version" {
					assert.Equal(t, fmt.Sprintf("cloudctl has version 1.2.3 built with %s\n", runtime.Version()), buffer.String())
				} else {
					assert.Equal(t, goldenHelpHoistMultiConfigHelp, buffer.String())
				}
			})
		}
	}
}

func TestBuiltinHoist_ExplicitMissingConfigPathWithHelp(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[hoistConfigCLI]().
		Name("cloudctl").
		Args([]string{"--config-file", "missing-explicit.yaml", "--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpHoistExplicitConfigHelp, buffer.String())
}

func TestBuiltinHoist_SubcommandHelpWithEnvSourcedMissingConfigPath(t *testing.T) {
	var buffer bytes.Buffer

	app := conga.New[hoistSubCLI]().
		Name("cloudctl").
		EnvPrefix("CONGA_TEST_HOIST_").
		Stdout(&buffer).
		Args([]string{"sub", "--help"})

	t.Setenv("CONGA_TEST_HOIST_CONFIG", "missing-from-env-subhelp.yaml")

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpHoistSubcommandHelp, buffer.String())
}

func TestBuiltinHoist_HelpSubcommandWithEnvSourcedMissingConfigPath(t *testing.T) {
	var buffer bytes.Buffer

	app := conga.New[hoistHelpCLI]().
		Name("cloudctl").
		EnvPrefix("CONGA_TEST_HOIST_").
		Stdout(&buffer).
		Args([]string{"help"})

	t.Setenv("CONGA_TEST_HOIST_CONFIG", "missing-from-env-helpcmd.yaml")

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpHoistHelpCommand, buffer.String())
}

func TestBuiltinHoist_CompletionScriptWithEnvSourcedMissingConfigPath(t *testing.T) {
	var unsetBuffer bytes.Buffer

	unsetApp := conga.New[hoistConfigCLI]().
		EnableCompletion().
		Name("cloudctl").
		EnvPrefix("CONGA_TEST_HOIST_").
		Stdout(&unsetBuffer).
		Args([]string{"--completion", "zsh"})

	err := unsetApp.Run()

	assert.NoError(t, err)

	unsetScript := unsetBuffer.String()
	assert.Contains(t, unsetScript, "#compdef cloudctl")

	t.Setenv("CONGA_TEST_HOIST_CONFIG", "missing-from-env-completion.yaml")

	var buffer bytes.Buffer

	app := conga.New[hoistConfigCLI]().
		EnableCompletion().
		Name("cloudctl").
		EnvPrefix("CONGA_TEST_HOIST_").
		Stdout(&buffer).
		Args([]string{"--completion", "zsh"})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, unsetScript, buffer.String())
}

func TestBuiltinHoist_VersionSkipsConfigResolutionWithoutFeatures(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), "app.json")
	err := os.WriteFile(configPath, []byte("{}"), 0o600)
	assert.NoError(t, err)

	decodeCount := 0
	decode := func(_ []byte) (*decoder.Object, error) {
		decodeCount++

		return decoder.NewObject(), nil
	}

	var buffer bytes.Buffer

	app := conga.New[hoistConfigCLI]().
		Name("cloudctl").
		Version("1.2.3").
		Stdout(&buffer).
		RegisterDecoder(".json", decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--version"})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 0, decodeCount)
	assert.Equal(t, fmt.Sprintf("cloudctl has version 1.2.3 built with %s\n", runtime.Version()), buffer.String())
}

func TestBuiltinHoist_HelpSkipsConfigResolutionWithoutFeatures(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), "app.json")
	err := os.WriteFile(configPath, []byte("{}"), 0o600)
	assert.NoError(t, err)

	decodeCount := 0
	decode := func(_ []byte) (*decoder.Object, error) {
		decodeCount++

		return decoder.NewObject(), nil
	}

	var buffer bytes.Buffer

	app := conga.New[hoistConfigCLI]().
		Name("cloudctl").
		Stdout(&buffer).
		RegisterDecoder(".json", decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--help"})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 0, decodeCount)
	assert.Equal(t, goldenHelpHoistDecoderHelp, buffer.String())
}

func TestBuiltinHoist_WhyResolvesConfigOnceWithoutFeatures(t *testing.T) {
	t.Chdir(t.TempDir())

	const configPath = "app.json"

	err := os.WriteFile(configPath, []byte("{}"), 0o600)
	assert.NoError(t, err)

	decodeCount := 0
	decode := func(_ []byte) (*decoder.Object, error) {
		decodeCount++

		return decoder.NewObject(), nil
	}

	var buffer bytes.Buffer

	app := conga.New[hoistConfigCLI]().
		Name("cloudctl").
		EnableWhy().
		Stdout(&buffer).
		RegisterDecoder(".json", decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--why"})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 1, decodeCount)
	assert.Equal(t, goldenWhyHoistResolvesConfigOnce, buffer.String())
}

func TestBuiltinHoist_DeprecationNotices(t *testing.T) {
	t.Parallel()

	t.Run("still emitted on normal runs", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[hoistDeprecatedCLI]().
			Name("cloudctl").
			Stderr(&buffer).
			Args([]string{"--old-flag"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "WARNING: flag '--old-flag' is deprecated: use --new-flag\n", buffer.String())
	})

	t.Run("not emitted when deprecated flag accompanies a built-in command", func(t *testing.T) {
		t.Parallel()

		var (
			stdoutBuffer bytes.Buffer
			stderrBuffer bytes.Buffer
		)

		app := conga.New[hoistDeprecatedCLI]().
			Name("cloudctl").
			Stdout(&stdoutBuffer).
			Stderr(&stderrBuffer).
			Args([]string{"--old-flag", "help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpHoistDeprecatedHelp, stdoutBuffer.String())
		assert.Equal(t, "", stderrBuffer.String())
	})
}

func TestWhy_ReportRedactionAndBadges(t *testing.T) {
	t.Setenv("CONGA_TEST_WHY_TOKEN", "s3cr3t-env-token")
	t.Chdir(t.TempDir())

	const configPath = "why-config.json"

	assert.NoError(t, os.WriteFile(configPath, []byte(`{"region": "eu-west-1"}`), 0o600))
	t.Setenv("CONGA_TEST_WHY_CONFIG", configPath)

	var buffer bytes.Buffer

	cli := new(whyCLI)
	app := conga.New(cli).
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--port", "8080", "--headers", "z=1,a=2", "--shown", "visible-value", "--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyRedactionBadges, buffer.String())

	// The command never ran: --why short-circuits execution.
	assert.False(t, cli.Sub.Get().ran)
}

type whyMergeFeatures struct {
	Alpha bool `help:"Alpha gate"`
	Beta  bool `default:"true"    help:"Beta gate"`
}

type whyMergeCLI struct {
	noopRunner

	Features conga.Features[whyMergeFeatures]      `config:"experiments"  env:"CONGA_TEST_WHY_MERGE_FEATURES" flag:"feature-gates"`
	Headers  conga.OptionalFlag[map[string]string] `help:"Headers"        safe:"true"`
	Secrets  conga.OptionalFlag[map[string]string] `help:"Secret headers"`
}

// TestWhy_MapMergePerKeyProvenance pins the per-key source attribution of a
// map flag merged across the config, environment, and CLI tiers. Relative
// config paths keep the reported origins stable across machines.
func TestWhy_MapMergePerKeyProvenance(t *testing.T) {
	t.Chdir(t.TempDir())

	configPath := "why-merge.json"

	assert.NoError(t, os.WriteFile(configPath, []byte(`{
		"experiments": {"alpha": true},
		"headers": {"region": "eu-west-1", "shared": "cfg"},
		"secrets": {"token": "abc"}
	}`), 0o600))

	var buffer bytes.Buffer

	app := conga.New[whyMergeCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Stdout(&buffer).
		EnableFeatures().
		EnableWhy().
		Args([]string{"--headers", "shared=cli,team=core", "--secrets", "clikey=xyz", "--feature-gates", "beta=false", "--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyMapMerge, buffer.String())
}

// whyCascadeCLI exercises a map flag loaded from two cascading files so the
// report can attribute each key to its contributing file.
type whyCascadeCLI struct {
	noopRunner

	Config conga.ConfigFile                      `help:"Config file" multi:"true"`
	Tags   conga.OptionalFlag[map[string]string] `help:"Tags"        safe:"true"`
}

// TestWhy_CascadingMapOriginsPerKey pins that a map flag merged across
// cascading files reports each key's contributing file in the source cell.
func TestWhy_CascadingMapOriginsPerKey(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	sysPath := "sys.json"
	localPath := "local.json"

	assert.NoError(t, os.WriteFile(sysPath, []byte(`{"tags": {"region": "eu-west-1", "shared": "sys"}}`), 0o600))
	assert.NoError(t, os.WriteFile(localPath, []byte(`{"tags": {"shared": "local", "team": "core"}}`), 0o600))

	var buffer bytes.Buffer

	app := conga.New[whyCascadeCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(localPath, sysPath), conga.ConfigCascading()).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)

	output := normalizeWhyGolden(buffer.String(), tmpDir, "<TMP>")
	assert.Equal(t, goldenWhyMapCascadeMerge, output)
}

// whyCascadeScalarCLI exercises scalar flags loaded from two cascading files
// so the report can attribute each value to its contributing file.
type whyCascadeScalarCLI struct {
	noopRunner

	Config conga.ConfigFile           `help:"Config file" multi:"true"`
	Region conga.OptionalFlag[string] `help:"Region"      safe:"true"`
	Team   conga.OptionalFlag[string] `help:"Team"        safe:"true"`
}

// TestWhy_CascadingScalarOriginsPerFile pins that a config-sourced scalar
// reports the contributing file in the source cell: the nearest file for a
// key set by several files, and the lower file for a key it alone sets.
func TestWhy_CascadingScalarOriginsPerFile(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	sysPath := "sys.json"
	localPath := "local.json"

	assert.NoError(t, os.WriteFile(sysPath, []byte(`{"region": "eu-west-1", "team": "core"}`), 0o600))
	assert.NoError(t, os.WriteFile(localPath, []byte(`{"region": "us-east-1"}`), 0o600))

	var buffer bytes.Buffer

	app := conga.New[whyCascadeScalarCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(localPath, sysPath), conga.ConfigCascading()).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)

	output := normalizeWhyGolden(buffer.String(), tmpDir, "<TMP>")
	assert.Equal(t, goldenWhyScalarCascadeMerge, output)
}

type whyMapEntryWidthCLI struct {
	noopRunner

	Secrets conga.OptionalFlag[map[string]string] `help:"Secret headers"`
}

func TestWhy_MapEntryWidensValueColumn(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyMapEntryWidthCLI]().
		Name("whyapp").
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--secrets", "token=abc", "--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyMapEntryWidth, buffer.String())
}

type whyNoCLIFeatures struct {
	Alpha bool `help:"Alpha gate"`
}

type whyNoCLIFeaturesCLI struct {
	noopRunner

	Features conga.Features[whyNoCLIFeatures] `config:"experiments"`
}

func TestWhy_NoCLIFeaturesExcludedFromFlagTable(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyNoCLIFeaturesCLI]().
		Name("whyapp").
		Stdout(&buffer).
		EnableFeatures().
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyNoCLIFeatures, buffer.String())
}

// TestWhy_FieldEnvNoDetail pins that a per-feature env variable renders the
// provenance row as source "env" with no detail, and names the variable in
// the ENV column.
func TestWhy_FieldEnvNoDetail(t *testing.T) {
	var buffer bytes.Buffer

	app := conga.New[featureFieldEnvCLI]().
		Name("whyapp").
		Stdout(&buffer).
		EnableFeatures().
		EnableWhy().
		Args([]string{"--why"})

	t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "1")

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyFieldEnvNoDetail, buffer.String())
}

// TestWhy_FieldEnvOverridesConfigClearsConfigDetail pins that an env override
// of a config-sourced key leaves no stale configuration detail: the row
// reports the env tier only.
func TestWhy_FieldEnvOverridesConfigClearsConfigDetail(t *testing.T) {
	t.Chdir(t.TempDir())

	configPath := "experiments.yml"
	err := os.WriteFile(configPath, fixtureFeatureGentleForce, 0o600)
	assert.NoError(t, err)

	var buffer bytes.Buffer

	app := conga.New[featureFieldEnvCLI]().
		Name("whyapp").
		Stdout(&buffer).
		EnableFeatures().
		EnableWhy().
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--why"})

	t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "false")

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyFieldEnvOverride, buffer.String())
}

type whyBootstrapConfigCLI struct {
	noopRunner

	Profile conga.OptionalFlag[string] `bootstrap:"true" default:"dev" env:"CONGA_TEST_WHY_BOOTSTRAP_PROFILE" safe:"true"`
	Port    conga.OptionalFlag[int]    `default:"8080"   safe:"true"`
}

func (c *whyBootstrapConfigCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error { return nil }

func TestWhy_BootstrapConfigPathDash(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyBootstrapConfigCLI]().
		Name("whyapp").
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyBootstrapConfigPathDash, buffer.String())
}

func TestWhy_BootstrapConfigPathOmittedInJSON(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyBootstrapConfigCLI]().
		Name("whyapp").
		Stdout(&buffer).
		EnableWhy(conga.WhyOptionJSON()).
		Args([]string{"--why=json"})

	err := app.Run()

	assert.NoError(t, err)
	assertx.EqualJSON(t, goldenWhyBootstrapConfigPathOmittedJSON, buffer.String(), whyJSONChecks())
}

func TestWhy_BootstrapConfigKeyFileInvalid(t *testing.T) {
	t.Chdir(t.TempDir())

	assert.NoError(t, os.WriteFile("probe.json", []byte(`{"profile": "prod"}`), 0o600))

	var buffer bytes.Buffer

	app := conga.New[whyBootstrapConfigCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit("probe.json")).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `key "profile" can't be set in a config file`, err.Error())
	assert.Equal(t, "it is read before config files load", errlines.Note(err))
	assert.Equal(t, "use --profile or CONGA_TEST_WHY_BOOTSTRAP_PROFILE", errlines.Hint(err))
	assert.Equal(t, []string{`config file "probe.json", line 1, column 2`}, errlines.Origins(err))

	assert.Equal(t, goldenWhyBootstrapConfigKeyInvalid, buffer.String())
}

func TestWhy_BootstrapConfigKeyFileInvalidJSON(t *testing.T) {
	t.Chdir(t.TempDir())

	assert.NoError(t, os.WriteFile("probe.json", []byte(`{"profile": "prod"}`), 0o600))

	var buffer bytes.Buffer

	app := conga.New[whyBootstrapConfigCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit("probe.json")).
		Stdout(&buffer).
		EnableWhy(conga.WhyOptionJSON()).
		Args([]string{"--why=json"})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, `key "profile" can't be set in a config file`, err.Error())
	assertx.EqualJSON(t, goldenWhyBootstrapConfigKeyInvalidJSON, buffer.String(), whyJSONChecks())
}

type whyFeatureEnvTagFeatures struct {
	Alpha bool `env:"WHY_ALPHA_ENV"`
	Beta  bool `env:"-"`
	Gamma bool
}

type whyFeatureEnvTagCLI struct {
	noopRunner

	Features conga.Features[whyFeatureEnvTagFeatures] `config:"experiments" flag:"feature-gates"`
}

func TestWhy_FeatureFieldEnvTagsEnvColumnAndSurface(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyFeatureEnvTagCLI]().
		Name("whyapp").
		Stdout(&buffer).
		EnableFeatures().
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)

	assert.Equal(t, goldenWhyFeatureEnvTags, buffer.String())
}

func TestWhy_FeatureFieldEnvTagsJSONSurface(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyFeatureEnvTagCLI]().
		Name("whyapp").
		Stdout(&buffer).
		EnableFeatures().
		EnableWhy(conga.WhyOptionJSON()).
		Args([]string{"--why=json"})

	err := app.Run()

	assert.NoError(t, err)
	assertx.EqualJSON(t, goldenWhyFeatureEnvTagsJSON, buffer.String(), whyJSONChecks())
}

func TestWhy_UnsetRows(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyCLI]().
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyUnsetRows, buffer.String())
}

func TestWhy_DefaultValuesDisplayed(t *testing.T) {
	t.Parallel()

	type defaultCLI struct {
		Level conga.OptionalFlag[string] `default:"super-secret-level" help:"Log level"`
	}

	var buffer bytes.Buffer

	app := conga.New[defaultCLI]().
		Name("whyapp").
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyDefaults, buffer.String())
}

func TestWhy_BoolAndCounterVisibleByDefault(t *testing.T) {
	t.Parallel()

	type toggleCLI struct {
		Verbose conga.OptionalFlag[bool]   `help:"Verbose output"`
		Loud    conga.Counter              `help:"Verbosity level"`
		Token   conga.OptionalFlag[string] `help:"API token"`
	}

	var buffer bytes.Buffer

	app := conga.New[toggleCLI]().
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--verbose", "--loud", "--loud", "--token", "s3cr3t-token", "--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyBoolCounter, buffer.String())
}

func TestWhy_BoolSafeFalseOverrideRedacts(t *testing.T) {
	t.Parallel()

	type overrideCLI struct {
		Telemetry conga.OptionalFlag[bool] `help:"Enable telemetry" safe:"false"`
	}

	var buffer bytes.Buffer

	app := conga.New[overrideCLI]().
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--telemetry", "--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyBoolSafeFalse, buffer.String())
}

func TestWhy_AllVisibleRowsOmitFooter(t *testing.T) {
	t.Parallel()

	type visibleCLI struct {
		Verbose conga.OptionalFlag[bool] `help:"Verbose output"`
		Loud    conga.Counter            `help:"Verbosity level"`
	}

	var buffer bytes.Buffer

	app := conga.New[visibleCLI]().
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--verbose", "--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyAllVisible, buffer.String())
}

func TestWhy_NegatedBoolDisplaysFalse(t *testing.T) {
	t.Parallel()

	type negatableCLI struct {
		Color conga.OptionalFlag[bool] `help:"Colorize output" negatable:"true"`
	}

	var buffer bytes.Buffer

	app := conga.New[negatableCLI]().
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--no-color", "--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyNegatedBool, buffer.String())
}

func TestWhy_MapDeterminism(t *testing.T) {
	t.Parallel()

	render := func() string {
		var buffer bytes.Buffer

		app := conga.New[whyCLI]().
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--headers", "z=1,a=2,m=3", "--why"})

		err := app.Run()

		assert.NoError(t, err)

		return buffer.String()
	}

	assert.Equal(t, render(), render(), "repeated runs must be byte-identical")
}

func TestWhy_HiddenFlagMarked(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyCLI]().
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--secret", "hidden-value", "--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyHiddenFlag, buffer.String())
}

func TestWhy_MapCoercionErrorRendersReport(t *testing.T) {
	t.Parallel()

	type mapCLI struct {
		Headers conga.OptionalFlag[map[string]string] `help:"Headers" safe:"true" sep:"none"`
	}

	var buffer bytes.Buffer

	app := conga.New[mapCLI]().
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--headers", "bad1", "--headers", "bad2", "--why"})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `invalid key-value pair "bad1" for flag --headers`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "expected KEY=VALUE", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, []string{
		`Value provenance for "app":`,
		"",
		"FLAG VALUE SOURCE ENV CONFIG PATH",
		"--headers invalid cli - headers",
	}, normalizeWhyLines(buffer.String(), ""))
}

func TestWhy_ConfigFileReadFailureError(t *testing.T) {
	t.Setenv("CONGA_TEST_WHY_CONFIG", "missing-why-config.json")

	var buffer bytes.Buffer

	app := conga.New[whyCLI]().
		RegisterDecoder(".json", json.Decode).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `config file "missing-why-config.json" does not exist`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestWhy_DecoderlessEnvConfigVarError(t *testing.T) {
	missingPath := filepath.Join(t.TempDir(), "missing.json")
	t.Setenv("CONGA_TEST_DECODERLESS_CONFIG", missingPath)

	var buffer bytes.Buffer

	app := conga.New[whyExplicitConfigCLI]().
		EnvPrefix("CONGA_TEST_DECODERLESS_").
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, "environment variable CONGA_TEST_DECODERLESS_CONFIG requires a registered config decoder", err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "call App.RegisterDecoder with a format decoder (e.g. decoder/json)", errlines.Hint(err))
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, "", buffer.String())
}

func TestWhy_ConfigFileRowsRender(t *testing.T) {
	t.Run("single config file row", func(t *testing.T) {
		t.Chdir(t.TempDir())

		configPath := "app.json"
		assert.NoError(t, os.WriteFile(configPath, []byte(`{"port": 9000}`), 0o600))

		var buffer bytes.Buffer

		app := conga.New[whyCLI]().
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--config-file", configPath, "--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyConfigFileRowsSingle, buffer.String())
	})

	t.Run("multi config files row", func(t *testing.T) {
		t.Chdir(t.TempDir())

		firstPath := "a.json"
		assert.NoError(t, os.WriteFile(firstPath, []byte(`{}`), 0o600))

		secondPath := "b.json"
		assert.NoError(t, os.WriteFile(secondPath, []byte(`{}`), 0o600))

		type multiCLI struct {
			Configs conga.ConfigFile `help:"Config paths" multi:"true" name:"config-files"`
		}

		var buffer bytes.Buffer

		app := conga.New[multiCLI]().
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--config-files", firstPath, "--config-files", secondPath, "--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyConfigFileRowsMulti, buffer.String())
	})
}

func TestWhy_SliceValuesRenderedVertically(t *testing.T) {
	t.Parallel()

	type sliceCLI struct {
		noopRunner

		Single conga.OptionalFlag[[]string] `help:"Single" safe:"true"`
		Tags   conga.OptionalFlag[[]string] `help:"Tags"   safe:"true"`
		Flags  conga.OptionalFlag[[]bool]   `help:"Flags"  safe:"true"`
	}

	var buffer bytes.Buffer

	app := conga.New[sliceCLI]().
		Name("whyapp").
		Stdout(&buffer).
		EnableWhy().
		Args([]string{
			"--single", "only",
			"--tags", "go,cli,conga",
			"--flags", "true,false",
			"--why",
		})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhySliceValues, buffer.String())
}

func TestWhy_RedactedSlice(t *testing.T) {
	t.Parallel()

	type redactedSliceCLI struct {
		noopRunner

		Tokens conga.OptionalFlag[[]string] `help:"API tokens"`
	}

	t.Run("text report", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[redactedSliceCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--tokens", "alpha,beta", "--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyRedactedSlice, buffer.String())
	})

	t.Run("JSON report", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[redactedSliceCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableWhy(conga.WhyOptionJSON()).
			Args([]string{"--tokens", "alpha,beta", "--why=json"})

		err := app.Run()

		assert.NoError(t, err)
		assertx.EqualJSON(t, goldenWhyRedactedSliceJSON, buffer.String(), whyJSONChecks())
	})
}

func TestWhy_RedactedGlobalFlagOnly(t *testing.T) {
	t.Parallel()

	type subCmd struct {
		noopRunner

		Mode conga.OptionalFlag[string] `help:"Mode" safe:"true"`
	}

	type rootCLI struct {
		Token  conga.OptionalFlag[string] `help:"API token"`
		Deploy conga.Command[subCmd]      `summary:"Deploy"`
	}

	t.Run("text report", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[rootCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--token", "secret", "deploy", "--mode", "fast", "--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyRedactedGlobalFlagOnly, buffer.String())
	})

	t.Run("JSON report", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[rootCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableWhy(conga.WhyOptionJSON()).
			Args([]string{"--token", "secret", "deploy", "--mode", "fast", "--why=json"})

		err := app.Run()

		assert.NoError(t, err)
		assertx.EqualJSON(t, goldenWhyRedactedGlobalFlagOnlyJSON, buffer.String(), whyJSONChecks())
	})
}

func TestWhy_Color(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("CONGA_COLOR", "1")
	t.Setenv("CONGA_TEST_WHY_COLOR_ENV", "from-env")

	const configPath = "loaded.json"

	assert.NoError(t, os.WriteFile(configPath, []byte(`{"cfg": "from-file"}`), 0o600))

	type colorCLI struct {
		noopRunner

		Token   conga.OptionalFlag[string]            `help:"API token"`
		EnvVal  conga.OptionalFlag[string]            `env:"CONGA_TEST_WHY_COLOR_ENV" help:"Env value"     safe:"true"`
		Cfg     conga.OptionalFlag[string]            `help:"Config value"            safe:"true"`
		Def     conga.OptionalFlag[string]            `default:"fallback"             help:"Default value"`
		Unset   conga.OptionalFlag[string]            `help:"Unset value"`
		Tags    conga.OptionalFlag[[]string]          `help:"Tags"                    safe:"true"`
		Secrets conga.OptionalFlag[map[string]string] `help:"Secret map"`
	}

	var buffer bytes.Buffer

	app := conga.New[colorCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(configPath, "missing"), conga.ConfigCascading()).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{
			"--token", "s3cr3t",
			"--tags", "one,two",
			"--secrets", "api=xyz",
			"--why",
		})

	err := app.Run()

	assert.NoError(t, err)

	expected := "" +
		"Value provenance for \"whyapp\":\n" +
		"\n" +
		"  \x1b[1mFLAG\x1b[0m        \x1b[1mVALUE\x1b[0m        \x1b[1mSOURCE\x1b[0m                   \x1b[1mENV\x1b[0m                        \x1b[1mCONFIG PATH\x1b[0m\n" +
		"  \x1b[1m--token\x1b[0m     \x1b[90m██████\x1b[0m       \x1b[36m●\x1b[0m \x1b[36mcli\x1b[0m                    -                          token\n" +
		"  \x1b[1m--env-val\x1b[0m   from-env     \x1b[33m●\x1b[0m \x1b[33menv\x1b[0m                    CONGA_TEST_WHY_COLOR_ENV   env-val\n" +
		"  \x1b[1m--cfg\x1b[0m       from-file    \x1b[32m●\x1b[0m \x1b[32mconfig\x1b[0m \x1b[2m(loaded.json)\x1b[0m   -                          cfg\n" +
		"  \x1b[1m--def\x1b[0m       fallback     \x1b[90m○\x1b[0m \x1b[90mdefault\x1b[0m                -                          def\n" +
		"  \x1b[1m--unset\x1b[0m                  \x1b[2munset\x1b[0m                    -                          unset\n" +
		"  \x1b[1m--tags\x1b[0m      (2 values)   \x1b[36m●\x1b[0m \x1b[36mcli\x1b[0m                    -                          tags\n" +
		"              \x1b[2m├─ \x1b[0mone\n" +
		"              \x1b[2m└─ \x1b[0mtwo\n" +
		"  \x1b[1m--secrets\x1b[0m   (1 key)                               -                          secrets\n" +
		"              \x1b[2m└─ \x1b[0mapi=\x1b[90m██████\x1b[0m   \x1b[36m●\x1b[0m \x1b[36mcli\x1b[0m\n" +
		"\n" +
		"Config decoders: .json\n" +
		"\n" +
		"\x1b[1mConfig paths:\x1b[0m\n" +
		"  \x1b[32m●\x1b[0m loaded.json   \x1b[32mloaded\x1b[0m\n" +
		"  \x1b[90m○\x1b[0m missing       \x1b[90mdirectory does not exist\x1b[0m\n" +
		"    looked for: missing.json\n" +
		"\n" +
		"\x1b[2mvalues shown as ██████ are hidden by the application\x1b[0m\n"

	assert.Equal(t, expected, buffer.String())
}

// The pointer fields cover scalar, slice and map shapes of a named string, and a
// slice of a named int, with a nil item and a nil map value. A map key cannot be
// a pointer. Positionals never appear in the report. The command line stands for
// the other sources, because the report reads the resolved value.
func TestWhy_PointerValues(t *testing.T) {
	t.Parallel()

	type code string

	type level int

	type deployCLI struct {
		noopRunner

		Env     conga.OptionalFlag[*code]            `help:"Env"     safe:"true"`
		Regions conga.OptionalFlag[[]*code]          `help:"Regions" safe:"true"`
		Labels  conga.OptionalFlag[map[string]*code] `help:"Labels"  safe:"true"`
		Levels  conga.OptionalFlag[[]*level]         `help:"Levels"  safe:"true"`
	}

	run := func(t *testing.T, why string) string {
		t.Helper()

		var buffer bytes.Buffer

		app := conga.New[deployCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableWhy(conga.WhyOptionJSON()).
			Args([]string{"--env", "prod", "--regions", "eu,nil,us", "--labels", "owner=nil,team=core", "--levels", "1,2", why})
		app.RegisterType(func(raw string) (*code, error) {
			var pointer *code

			if raw != "nil" {
				value := code(raw)
				pointer = &value
			}

			return pointer, nil
		})
		app.RegisterType(func(raw string) (level, error) {
			number, err := strconv.Atoi(raw)

			return level(number), err
		})

		err := app.Run()

		assert.NoError(t, err)

		return buffer.String()
	}

	t.Run("text report", func(t *testing.T) {
		t.Parallel()

		output := run(t, "--why")

		assert.Equal(t, goldenWhyPointerValues, output)
	})

	t.Run("JSON report", func(t *testing.T) {
		t.Parallel()

		output := run(t, "--why=json")

		assertx.EqualJSON(t, goldenWhyPointerValuesJSON, output, whyJSONChecks())
	})
}

func TestWhy_ConfigPathsChecked_NothingFound(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	localDir := filepath.Join(tmpDir, "local")
	userDir := filepath.Join(tmpDir, "user")

	assert.NoError(t, os.MkdirAll(localDir, 0o700))
	assert.NoError(t, os.MkdirAll(userDir, 0o700))

	var buffer bytes.Buffer

	app := conga.New[whySearchPathCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(localDir, userDir), conga.ConfigCascading()).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)

	output := normalizeWhyGolden(buffer.String(), tmpDir, "<TMP>")
	expected := strings.NewReplacer(
		"<TMP>/local/config.json", filepath.FromSlash("<TMP>/local/config.json"),
		"<TMP>/local/whyapp.json", filepath.FromSlash("<TMP>/local/whyapp.json"),
		"<TMP>/user/config.json", filepath.FromSlash("<TMP>/user/config.json"),
		"<TMP>/user/whyapp.json", filepath.FromSlash("<TMP>/user/whyapp.json"),
		"<TMP>/local", filepath.FromSlash("<TMP>/local"),
		"<TMP>/user", filepath.FromSlash("<TMP>/user"),
	).Replace(goldenWhyConfigPathsMissing)
	assert.Equal(t, expected, output)
}

// TestWhy_ConfigPathsChecked_LoadedTiers pins that a loaded search tier
// reports the file that resolved it. Relative tier paths keep the reported
// origins stable across machines.
func TestWhy_ConfigPathsChecked_LoadedTiers(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	// Stem tier: "<stem>.json" is probed when the stem path does not exist.
	stemPath := filepath.Join("user", "whyapp")
	assert.NoError(t, os.MkdirAll(filepath.Dir(stemPath), 0o700))

	assert.NoError(t, os.WriteFile(stemPath+".json", []byte(`{"port": 9000}`), 0o600))

	// Directory tier: candidate config names are probed inside the directory.
	dirTier := "system"
	assert.NoError(t, os.MkdirAll(dirTier, 0o700))

	assert.NoError(t, os.WriteFile(filepath.Join(dirTier, "config.json"), []byte(`{}`), 0o600))

	var buffer bytes.Buffer

	app := conga.New[whySearchPathCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(dirTier, stemPath), conga.ConfigCascading()).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)

	output := normalizeWhyGolden(buffer.String(), tmpDir, "<TMP>")
	expected := strings.NewReplacer(
		"system/config.json", filepath.FromSlash("system/config.json"),
		"user/whyapp.json", filepath.FromSlash("user/whyapp.json"),
		"user/whyapp", filepath.FromSlash("user/whyapp"),
	).Replace(goldenWhyConfigPathsLoaded)
	assert.Equal(t, expected, output)
}

func TestWhy_ConfigPathsChecked_ExplicitPath(t *testing.T) {
	t.Parallel()

	t.Run("failing explicit path returns error", func(t *testing.T) {
		t.Parallel()

		missingPath := filepath.Join(t.TempDir(), "missing.json")

		var buffer bytes.Buffer

		app := conga.New[whyExplicitConfigCLI]().
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--config-file", missingPath, "--why"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `config file "`+missingPath+`" does not exist`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})
}

// TestWhy_ConfigPathsChecked_ExplicitPath_Sequential loads an explicit config
// file relative to the working directory, so the scenario cannot run alongside
// the parallel sweep.
func TestWhy_ConfigPathsChecked_ExplicitPath_Sequential(t *testing.T) {
	t.Run("loaded explicit path", func(t *testing.T) {
		t.Chdir(t.TempDir())

		configPath := "app.json"
		assert.NoError(t, os.WriteFile(configPath, []byte(`{}`), 0o600))

		var buffer bytes.Buffer

		app := conga.New[whyExplicitConfigCLI]().
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--config-file", configPath, "--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyConfigPathsExplicitLoaded, buffer.String())
	})
}

func TestWhy_ConfigFileRowUnset(t *testing.T) {
	t.Chdir(t.TempDir())

	missingTier := "missing"

	var buffer bytes.Buffer

	app := conga.New[whyExplicitConfigCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(missingTier)).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	expected := strings.NewReplacer(
		"missing/config.json", filepath.FromSlash("missing/config.json"),
		"missing/app.json", filepath.FromSlash("missing/app.json"),
	).Replace(goldenWhyConfigFileRowUnset)

	assert.NoError(t, err)
	assert.Equal(t, expected, buffer.String())
}

func TestWhy_ConfigPathsChecked_OmittedWithoutConfigResolution(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whySearchPathCLI]().
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyConfigPathsOmitted, buffer.String())
}

func TestWhy_BuiltinPriority(t *testing.T) {
	t.Parallel()

	t.Run("help --why renders help", func(t *testing.T) {
		t.Parallel()

		type helpWhyCLI struct {
			Port conga.OptionalFlag[int] `help:"Listen port"`
			Help conga.HelpCommand       `summary:"Show help"`
		}

		var buffer bytes.Buffer

		app := conga.New[helpWhyCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"help", "--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhyPriorityHelpCommand, buffer.String())
	})

	t.Run("--why --help renders help", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFlatCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--why", "--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhyPriorityHelp, buffer.String())
	})

	t.Run("--why --version renders version", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFlatCLI]().
			Name("whyapp").
			Version("1.0.0").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--why", "--version"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, fmt.Sprintf("whyapp has version 1.0.0 built with %s\n", runtime.Version()), buffer.String())
	})

	t.Run("--why --completion zsh renders the why report", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFlatCLI]().
			EnableCompletion().
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--why", "--completion", "zsh"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyNoPositionalArgs, buffer.String())
	})

	t.Run("--why help renders help", func(t *testing.T) {
		t.Parallel()

		type helpWhyCLI struct {
			Port conga.OptionalFlag[int] `help:"Listen port"`
			Help conga.HelpCommand       `summary:"Show help"`
		}

		var buffer bytes.Buffer

		app := conga.New[helpWhyCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--why", "help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhyPriorityHelpCommand, buffer.String())
	})

	t.Run("--why help subcommand renders subcommand help", func(t *testing.T) {
		t.Parallel()

		type helpWhySubCLI struct {
			Port   conga.OptionalFlag[int]   `help:"Listen port"`
			Deploy conga.Command[noopRunner] `summary:"Deploy service"`
			Help   conga.HelpCommand         `summary:"Show help"`
		}

		var buffer bytes.Buffer

		app := conga.New[helpWhySubCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--why", "help", "deploy"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhyPriorityHelpSubcommand, buffer.String())
	})

	t.Run("--why help nosuch reports unknown command", func(t *testing.T) {
		t.Parallel()

		type helpWhySubCLI struct {
			Deploy conga.Command[noopRunner] `summary:"Deploy service"`
			Help   conga.HelpCommand         `summary:"Show help"`
		}

		var buffer bytes.Buffer

		app := conga.New[helpWhySubCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--why", "help", "nosuch"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, `unknown command "nosuch"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, "", buffer.String())
	})

	t.Run("--why help with unparseable config renders help without features", func(t *testing.T) {
		t.Parallel()

		configPath := filepath.Join(t.TempDir(), "bad.json")
		assert.NoError(t, os.WriteFile(configPath, []byte("{bad"), 0o600))

		type helpWhyCLI struct {
			Port conga.OptionalFlag[int] `help:"Listen port"`
			Help conga.HelpCommand       `summary:"Show help"`
		}

		var (
			stdoutBuffer bytes.Buffer
			stderrBuffer bytes.Buffer
		)

		app := conga.New[helpWhyCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Stdout(&stdoutBuffer).
			Stderr(&stderrBuffer).
			EnableWhy().
			Args([]string{"--why", "help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhyPriorityHelpCommand, stdoutBuffer.String())
		assert.Equal(t, "", stderrBuffer.String())
	})

	t.Run("--why help with unparseable config renders help with features", func(t *testing.T) {
		t.Parallel()

		configPath := filepath.Join(t.TempDir(), "bad.json")
		assert.NoError(t, os.WriteFile(configPath, []byte("{bad"), 0o600))

		type helpWhyFeatures struct {
			Alpha bool `help:"Alpha gate"`
		}

		type helpWhyFeaturesCLI struct {
			Features conga.Features[helpWhyFeatures] `config:"experiments"`
			Port     conga.OptionalFlag[int]         `help:"Listen port"`
			Help     conga.HelpCommand               `summary:"Show help"`
		}

		var (
			stdoutBuffer bytes.Buffer
			stderrBuffer bytes.Buffer
		)

		app := conga.New[helpWhyFeaturesCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Stdout(&stdoutBuffer).
			Stderr(&stderrBuffer).
			EnableFeatures().
			EnableWhy().
			Args([]string{"--why", "help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhyPriorityHelpCommandFeatures, stdoutBuffer.String())
		assert.Equal(t, "", stderrBuffer.String())
	})

	t.Run("deploy bogus --why --help renders deploy help", func(t *testing.T) {
		t.Parallel()

		type helpWhySubCLI struct {
			Port   conga.OptionalFlag[int]   `help:"Listen port"`
			Deploy conga.Command[noopRunner] `summary:"Deploy service"`
		}

		var buffer bytes.Buffer

		app := conga.New[helpWhySubCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"deploy", "bogus", "--why", "--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhyPriorityHelpSubcommand, buffer.String())
	})

	t.Run("deploy --help --why bogus renders deploy help", func(t *testing.T) {
		t.Parallel()

		type helpWhySubCLI struct {
			Port   conga.OptionalFlag[int]   `help:"Listen port"`
			Deploy conga.Command[noopRunner] `summary:"Deploy service"`
		}

		var buffer bytes.Buffer

		app := conga.New[helpWhySubCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"deploy", "--help", "--why", "bogus"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhyPriorityHelpSubcommand, buffer.String())
	})

	t.Run("--why deploy bogus --help renders deploy help", func(t *testing.T) {
		t.Parallel()

		type helpWhySubCLI struct {
			Port   conga.OptionalFlag[int]   `help:"Listen port"`
			Deploy conga.Command[noopRunner] `summary:"Deploy service"`
		}

		var buffer bytes.Buffer

		app := conga.New[helpWhySubCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--why", "deploy", "bogus", "--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhyPriorityHelpSubcommand, buffer.String())
	})

	t.Run("extra --why --version renders version", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFlatCLI]().
			Name("whyapp").
			Version("1.0.0").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"extra", "--why", "--version"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, fmt.Sprintf("whyapp has version 1.0.0 built with %s\n", runtime.Version()), buffer.String())
	})

	t.Run("--version --why extra renders version", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFlatCLI]().
			Name("whyapp").
			Version("1.0.0").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--version", "--why", "extra"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, fmt.Sprintf("whyapp has version 1.0.0 built with %s\n", runtime.Version()), buffer.String())
	})

	t.Run("--completion --why renders bare completion help", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFlatCLI]().
			EnableCompletion().
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--completion", "--why"})

		err := app.Run()

		assert.NoError(t, err)

		output := buffer.String()

		assert.Equal(t, goldenHelpSectionUsageAppCompletionFlag, whySection(output, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, whySection(output, "Supported shells"))
		assert.Equal(t, goldenHelpSectionFlagsWhyHelp, whySection(output, "Flags"))
	})
}

// TestWhy_BuiltinPriority_Sequential holds the one built-in priority screen
// whose zsh setup steps depend on HOMEBREW_PREFIX, so the scenario cannot run
// alongside the parallel sweep.
func TestWhy_BuiltinPriority_Sequential(t *testing.T) {
	t.Run("--completion zsh --help --why renders completion help", func(t *testing.T) {
		// The zsh setup steps depend on HOMEBREW_PREFIX.
		t.Setenv("HOMEBREW_PREFIX", "")

		var buffer bytes.Buffer

		app := conga.New[whyFlatCLI]().
			EnableCompletion().
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--completion", "zsh", "--help", "--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhyPriorityCompletionHelp, buffer.String())
	})
}

// TestWhy_Collision pins the collision guard on the builtin --why name (every
// command offers the builtin, so a user flag named "why" collides anywhere).
func TestWhy_Collision(t *testing.T) {
	t.Parallel()

	type collidingCLI struct {
		Why conga.OptionalFlag[bool] `help:"Explain reasoning"`
	}

	app := conga.New[collidingCLI]().EnableWhy()

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, "struct collidingCLI field Why: duplicate flag --why", err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "already declared by the built-in --why flag, enabled by app.EnableWhy()", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestWhy_Collision_SubcommandUserFlag(t *testing.T) {
	t.Parallel()

	app := conga.New[whySubCollisionCLI]().EnableWhy()

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, "struct whySubCollisionRunner field Why: duplicate flag --why", err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "already declared by the built-in --why flag, enabled by app.EnableWhy()", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestWhy_UserFlagWithoutOptIn(t *testing.T) {
	t.Setenv("CONGA_TEST_TAKEOVER_TOKEN", "plain")

	var buffer bytes.Buffer

	cli := new(whyTakeoverCLI)
	app := conga.New(cli).
		Stdout(&buffer).
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Why.Get())
	assert.Equal(t, "plain", cli.Token.Get())
	assert.True(t, cli.ran)
	assert.NotContains(t, buffer.String(), "Value provenance")
}

func TestWhy_UserFlagWithoutOptIn_Subcommand(t *testing.T) {
	t.Parallel()

	cli := new(whySubTakeoverCLI)
	app := conga.New(cli).
		Args([]string{"sub", "--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Sub.Get().Why.Get())
	assert.True(t, cli.Sub.Get().ran)
}

func TestWhy_OnSubcommands(t *testing.T) {
	t.Parallel()

	t.Run("subcommand help lists --why", func(t *testing.T) {
		t.Parallel()

		var (
			buffer bytes.Buffer
		)

		app := conga.New[whyCLI]().
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"sub", "--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhySubcommandHelp, buffer.String())
	})

	t.Run("--why on a subcommand renders the invocation-wide report", func(t *testing.T) {
		t.Parallel()

		var (
			buffer bytes.Buffer
		)

		cli := new(whyLeafCLI)
		app := conga.New(cli).
			Name("whyapp").
			EnvPrefix("CONGA_TEST_WHYAPP_").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--port", "8080", "sub", "--depth", "3", "--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhySubcommandReport, buffer.String())
		assert.False(t, cli.Sub.Get().ran)
	})

	t.Run("subcommand --why --help renders help", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"sub", "--why", "--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhySubcommandHelpNamed, buffer.String())
	})

	t.Run("root help lists --why before the closing --help line", func(t *testing.T) {
		t.Parallel()

		var (
			buffer bytes.Buffer
		)

		app := conga.New[whyCLI]().
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhyRootHelp, buffer.String())
	})
}

// TestWhy_SynthesizedCompletionSubcommand pins that the auto-mounted
// completion subcommand inherits the root's built-in --why visibility: the
// flag is offered only when the app enabled app.EnableWhy(), matching the
// binder, help renderer, and completion engine.
func TestWhy_SynthesizedCompletionSubcommand(t *testing.T) {
	t.Parallel()

	t.Run("help omits --why when why is disabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyCLI]().
			EnableCompletion().
			Stdout(&buffer).
			Args([]string{"completion", "--help"})

		err := app.Run()

		assert.NoError(t, err)

		output := buffer.String()

		assert.Equal(t, goldenHelpSectionUsageAppCompletion, whySection(output, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, whySection(output, "Supported shells"))
		assert.Equal(t, goldenHelpSectionFlagsHelp, whySection(output, "Flags"))
	})

	t.Run("--why is a usage error when why is disabled", func(t *testing.T) {
		t.Parallel()

		app := conga.New[whyCLI]().
			EnableCompletion().
			Args([]string{"completion", "--why"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `unknown flag "--why"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
	})

	t.Run("help lists --why when why is enabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyCLI]().
			EnableCompletion().
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"completion", "--help"})

		err := app.Run()

		assert.NoError(t, err)

		output := buffer.String()

		assert.Equal(t, goldenHelpSectionUsageAppCompletion, whySection(output, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, whySection(output, "Supported shells"))
		assert.Equal(t, goldenHelpSectionFlagsWhyHelp, whySection(output, "Flags"))
	})

	t.Run("--why renders the report when why is enabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyCLI]().
			EnableCompletion().
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"completion", "--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhySynthesizedCompletionReport, buffer.String())
	})
}

// TestWhy_FlatCompletionHelpVisibility pins that the ephemeral flat-CLI
// completion help screen omits --why when app.EnableWhy() was not called.
func TestWhy_FlatCompletionHelpVisibility(t *testing.T) {
	t.Parallel()

	t.Run("completion help omits --why when why is disabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFlatCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"--completion", "--help"})

		err := app.Run()

		assert.NoError(t, err)

		output := buffer.String()

		assert.Equal(t, goldenHelpSectionUsageMyappCompletionFlag, whySection(output, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, whySection(output, "Supported shells"))
		assert.Equal(t, goldenHelpSectionFlagsHelp, whySection(output, "Flags"))
	})
}

func TestWhy_NoPositionalArgRows(t *testing.T) {
	t.Parallel()

	type argCLI struct {
		Target conga.RequiredArg[string] `help:"Deployment target"`
		Port   conga.OptionalFlag[int]   `help:"Listen port"`
	}

	var buffer bytes.Buffer

	app := conga.New[argCLI]().
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"prod", "--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyNoPositionalArgs, buffer.String())
}

func TestWhy_ConfigPathsChecked_DefaultXDGTier(t *testing.T) {
	t.Run("missing app directory reports absence", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("XDG_CONFIG_HOME", "xdg")

		var buffer bytes.Buffer

		app := conga.New[whySearchPathCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		expected := strings.NewReplacer(
			"xdg/whyapp/config.json", filepath.FromSlash("xdg/whyapp/config.json"),
			"xdg/whyapp/whyapp.json", filepath.FromSlash("xdg/whyapp/whyapp.json"),
			"xdg/whyapp.json", filepath.FromSlash("xdg/whyapp.json"),
			"xdg/whyapp", filepath.FromSlash("xdg/whyapp"),
		).Replace(goldenWhyConfigPathsXDGMissing)

		assert.NoError(t, err)
		assert.Equal(t, expected, buffer.String())
	})

	t.Run("loaded app directory reports the file", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("XDG_CONFIG_HOME", "xdg")

		appDir := filepath.Join("xdg", "whyapp")
		assert.NoError(t, os.MkdirAll(appDir, 0o700))

		configPath := filepath.Join(appDir, "config.json")
		assert.NoError(t, os.WriteFile(configPath, []byte(`{"port": 9000}`), 0o600))

		var buffer bytes.Buffer

		app := conga.New[whySearchPathCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		expected := strings.NewReplacer(
			"xdg/whyapp/config.json", filepath.FromSlash("xdg/whyapp/config.json"),
			"xdg/whyapp", filepath.FromSlash("xdg/whyapp"),
		).Replace(goldenWhyConfigPathsXDGLoaded)

		assert.NoError(t, err)
		assert.Equal(t, expected, buffer.String())
	})
}

func TestWhy_ConfigDecoders_HeaderSuffixListsRegisteredDecoders(t *testing.T) {
	t.Chdir(t.TempDir())

	var buffer bytes.Buffer

	app := conga.New[whySearchPathCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths("conf"), conga.ConfigCascading()).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	expected := strings.NewReplacer(
		"conf/config.json", filepath.FromSlash("conf/config.json"),
		"conf/app.json", filepath.FromSlash("conf/app.json"),
	).Replace(goldenWhyDecodersListed)

	assert.NoError(t, err)
	assert.Equal(t, expected, buffer.String())
}

func TestWhy_ConfigDecoders_OmittedWithoutRegisteredDecoders(t *testing.T) {
	t.Chdir(t.TempDir())

	var buffer bytes.Buffer

	app := conga.New[whySearchPathCLI]().
		ConfigOptions(conga.ConfigPaths("conf"), conga.ConfigCascading()).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyDecodersOmitted, buffer.String())
}

func TestWhy_ProbedFiles_DirectoryTierProbesConfigAndAppStems(t *testing.T) {
	t.Chdir(t.TempDir())

	dirTier := "conf"
	assert.NoError(t, os.MkdirAll(dirTier, 0o700))

	var buffer bytes.Buffer

	app := conga.New[whySearchPathCLI]().
		Name("whyapp").
		RegisterDecoder(".toml", toml.Decode).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(dirTier), conga.ConfigCascading()).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	expected := strings.NewReplacer(
		"conf/config.json", filepath.FromSlash("conf/config.json"),
		"conf/config.toml", filepath.FromSlash("conf/config.toml"),
		"conf/whyapp.json", filepath.FromSlash("conf/whyapp.json"),
		"conf/whyapp.toml", filepath.FromSlash("conf/whyapp.toml"),
	).Replace(goldenWhyProbedFilesDirectory)

	assert.NoError(t, err)
	assert.Equal(t, expected, buffer.String())
}

func TestWhy_ProbedFiles_LoadedTierOmitted(t *testing.T) {
	t.Chdir(t.TempDir())

	dirTier := "conf"
	assert.NoError(t, os.MkdirAll(dirTier, 0o700))

	configPath := filepath.Join(dirTier, "config.json")
	assert.NoError(t, os.WriteFile(configPath, []byte(`{}`), 0o600))

	var buffer bytes.Buffer

	app := conga.New[whySearchPathCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(dirTier), conga.ConfigCascading()).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	expected := strings.ReplaceAll(goldenWhyProbedFilesLoaded, "conf/config.json", filepath.FromSlash("conf/config.json"))

	assert.NoError(t, err)
	assert.Equal(t, expected, buffer.String())
}

func TestWhy_ConfigExamples_SuggestedWhenNothingLoaded(t *testing.T) {
	t.Chdir(t.TempDir())

	missingTier := filepath.Join("conf", "whyapp")

	var buffer bytes.Buffer

	app := conga.New[whySearchPathCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(missingTier), conga.ConfigCascading()).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	expected := strings.NewReplacer(
		"conf/whyapp/config.json", filepath.FromSlash("conf/whyapp/config.json"),
		"conf/whyapp/whyapp.json", filepath.FromSlash("conf/whyapp/whyapp.json"),
		"conf/whyapp.json", filepath.FromSlash("conf/whyapp.json"),
		"conf/whyapp", filepath.FromSlash("conf/whyapp"),
	).Replace(goldenWhyConfigExamplesSuggested)

	assert.NoError(t, err)
	assert.Equal(t, expected, buffer.String())
}

func TestWhy_ConfigExamples_ExistingDirectoryOmitsStemSibling(t *testing.T) {
	t.Chdir(t.TempDir())

	var buffer bytes.Buffer

	app := conga.New[whySearchPathCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths("."), conga.ConfigCascading()).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyConfigExamplesExisting, buffer.String())
}

type hoistConfigCLI struct {
	Config conga.ConfigFile
}

type hoistMultiConfigCLI struct {
	Config conga.ConfigFile `multi:"true"`
}

type hoistSub struct{}

func (s *hoistSub) Run(_ context.Context, _ *conga.Session) error { return nil }

type hoistSubCLI struct {
	Config conga.ConfigFile
	Sub    conga.Command[hoistSub] `summary:"Subcommand"`
}

type hoistHelpCLI struct {
	Config conga.ConfigFile
	Help   conga.HelpCommand `summary:"Show help for any command"`
}

type hoistDeprecatedCLI struct {
	OldFlag conga.OptionalFlag[bool] `deprecated:"use --new-flag"         help:"Legacy toggle"`
	Help    conga.HelpCommand        `summary:"Show help for any command"`
}

func (c *hoistDeprecatedCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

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

type whySearchPathCLI struct {
	Port conga.OptionalFlag[int] `default:"8080" help:"Listen port"`
}

type whyExplicitConfigCLI struct {
	ConfigFile conga.ConfigFile        `help:"Explicit configuration file"`
	Port       conga.OptionalFlag[int] `default:"8080"                     help:"Listen port"`
}

type whyFlatCLI struct {
	Port conga.OptionalFlag[int] `help:"Listen port"`
}

type whySubCollisionRunner struct {
	Why conga.OptionalFlag[bool] `help:"Explain reasoning"`
}

func (r *whySubCollisionRunner) Run(_ context.Context, _ *conga.Session) error { return nil }

type whySubCollisionCLI struct {
	Sub conga.Command[whySubCollisionRunner] `summary:"Subcommand"`
}

type whySubTakeoverRunner struct {
	Why conga.OptionalFlag[bool] `help:"Explain reasoning"`
	ran bool
}

func (r *whySubTakeoverRunner) Run(_ context.Context, _ *conga.Session) error {
	r.ran = true

	return nil
}

type whySubTakeoverCLI struct {
	Sub conga.Command[whySubTakeoverRunner] `summary:"Subcommand"`
}

type whyTakeoverCLI struct {
	Why   conga.OptionalFlag[bool]   `help:"Explain reasoning"`
	Token conga.OptionalFlag[string] `env:"CONGA_TEST_TAKEOVER_TOKEN" help:"Token" safe:"true"`

	ran bool
}

func (c *whyTakeoverCLI) Run(_ context.Context, _ *conga.Session) error {
	c.ran = true

	return nil
}

type whyLeafRunner struct {
	Depth  conga.OptionalFlag[int]    `help:"Nesting depth"`
	Region conga.OptionalFlag[string] `config:"region"      help:"Deployment region"`
	ran    bool
}

func (r *whyLeafRunner) Run(_ context.Context, _ *conga.Session) error {
	r.ran = true

	return nil
}

type whyLeafCLI struct {
	Port    conga.OptionalFlag[int]      `help:"Listen port"`
	CLIOnly conga.OptionalFlag[string]   `config:"-"           help:"CLI-only override"`
	Sub     conga.Command[whyLeafRunner] `summary:"Subcommand"`
}

// TestBuiltinWhy_HelpAdvertisesFormats pins the conditional --why help row:
// the optional value slot and format list appear only when the app enabled
// WhyOptionJSON, mirroring the completion candidates.
func TestBuiltinWhy_HelpAdvertisesFormats(t *testing.T) {
	t.Parallel()

	t.Run("text-only app renders a plain toggle", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyCLI]().
			Name("cloudctl").
			EnableWhy().
			Stdout(&buffer).
			Args([]string{"--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhyHelpFormatsText, buffer.String())
	})

	t.Run("json app renders the value slot and format list", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyCLI]().
			Name("cloudctl").
			EnableWhy(conga.WhyOptionJSON()).
			Stdout(&buffer).
			Args([]string{"--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpWhyHelpFormatsJSON, buffer.String())
	})
}

func TestBuiltinWhy_JSONMapAndFeatures(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyMergeCLI]().
		Name("cloudctl").
		EnableWhy(conga.WhyOptionJSON()).
		EnableFeatures().
		Stdout(&buffer).
		Args([]string{"--headers", "region=eu-central-1,env=prod", "--secrets", "api=xyz", "--feature-gates", "alpha=true", "--why=json"})

	err := app.Run()

	assert.NoError(t, err)
	assertx.EqualJSON(t, goldenWhyMapAndFeaturesJSON, buffer.String(), whyJSONChecks())
}

// TestBuiltinWhy_FieldEnvJSONSource pins that the JSON why report attributes
// a field-env feature key to the env tier.
func TestBuiltinWhy_FieldEnvJSONSource(t *testing.T) {
	var buffer bytes.Buffer

	app := conga.New[featureFieldEnvCLI]().
		Name("cloudctl").
		EnableWhy(conga.WhyOptionJSON()).
		EnableFeatures().
		Stdout(&buffer).
		Args([]string{"--why=json"})

	t.Setenv("CONGA_TEST_TASK_X_GENTLE_FORCE", "1")

	err := app.Run()

	assert.NoError(t, err)
	assertx.EqualJSON(t, goldenWhyFieldEnvSourceJSON, buffer.String(), whyJSONChecks())
}

func TestBuiltinWhy_TextFormatExplicit(t *testing.T) {
	t.Parallel()

	var bareBuffer, explicitBuffer bytes.Buffer

	app1 := conga.New[whyCLI]().
		Name("cloudctl").
		EnableWhy(conga.WhyOptionJSON()).
		Stdout(&bareBuffer).
		Args([]string{"--port", "8080", "--why"})

	err1 := app1.Run()

	assert.NoError(t, err1)

	app2 := conga.New[whyCLI]().
		Name("cloudctl").
		EnableWhy(conga.WhyOptionJSON()).
		Stdout(&explicitBuffer).
		Args([]string{"--port", "8080", "--why=text"})

	err2 := app2.Run()

	assert.NoError(t, err2)
	assert.Equal(t, bareBuffer.String(), explicitBuffer.String())
}

func TestBuiltinWhy_RepeatedFormatLastValueWins(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     []string
		wantJSON bool
	}{
		{
			name: "bare why selects text",
			args: []string{"--port", "8080", "--why"},
		},
		{
			name: "explicit text selects text",
			args: []string{"--port", "8080", "--why=text"},
		},
		{
			name:     "explicit json selects json",
			args:     []string{"--port", "8080", "--why=json"},
			wantJSON: true,
		},
		{
			name: "json then text selects text",
			args: []string{"--port", "8080", "--why=json", "--why=text"},
		},
		{
			name: "json then bare why selects text",
			args: []string{"--port", "8080", "--why=json", "--why"},
		},
		{
			name:     "bare why then json selects json",
			args:     []string{"--port", "8080", "--why", "--why=json"},
			wantJSON: true,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[whyCLI]().
				Name("cloudctl").
				EnableWhy(conga.WhyOptionJSON()).
				Stdout(&buffer).
				Args(testCase.args)

			err := app.Run()

			assert.NoError(t, err)

			output := buffer.String()
			if testCase.wantJSON {
				assertx.EqualJSON(t, goldenWhyRepeatedFormatJSON, output, whyJSONChecks())
			} else {
				assert.Equal(t, goldenWhyRepeatedFormatText, output)
			}
		})
	}
}

func TestBuiltinWhy_DisabledJSONRejectsAttachedValues(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        []string
		wantMessage string
		wantCommand string
	}{
		{
			name:        "explicit text",
			args:        []string{"--why=text"},
			wantMessage: `flag --why does not take a value`,
			wantCommand: "cloudctl",
		},
		{
			name:        "explicit json",
			args:        []string{"--port", "8080", "--why=json"},
			wantMessage: `flag --why does not take a value`,
			wantCommand: "cloudctl",
		},
		{
			name:        "explicit xml",
			args:        []string{"--why=xml"},
			wantMessage: `flag --why does not take a value`,
			wantCommand: "cloudctl",
		},
		{
			name:        "explicit false",
			args:        []string{"--why=false"},
			wantMessage: `flag --why does not take a value`,
			wantCommand: "cloudctl",
		},
		{
			name:        "explicit true",
			args:        []string{"--why=true"},
			wantMessage: `flag --why does not take a value`,
			wantCommand: "cloudctl",
		},
		{
			name:        "empty attached value",
			args:        []string{"--why="},
			wantMessage: `flag --why does not take a value`,
			wantCommand: "cloudctl",
		},
		{
			name:        "subcommand json",
			args:        []string{"sub", "--why=json"},
			wantMessage: `flag --why does not take a value`,
			wantCommand: "cloudctl sub",
		},
		{
			name:        "subcommand false",
			args:        []string{"sub", "--why=false"},
			wantMessage: `flag --why does not take a value`,
			wantCommand: "cloudctl sub",
		},
		{
			name:        "long token truncated",
			args:        []string{"--why=" + strings.Repeat("a", 194)},
			wantMessage: `flag --why does not take a value`,
			wantCommand: "cloudctl",
		},
		{
			name:        "invalid before bare why",
			args:        []string{"--why=banana", "--why"},
			wantMessage: `flag --why does not take a value`,
			wantCommand: "cloudctl",
		},
		{
			name:        "invalid before unknown flag",
			args:        []string{"--why=banana", "--bogus"},
			wantMessage: `flag --why does not take a value`,
			wantCommand: "cloudctl",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[whyCLI]().
				Name("cloudctl").
				EnableWhy().
				Stdout(&buffer).
				Args(testCase.args)

			err := app.Run()

			assert.Error(t, err)
			assert.Equal(t, testCase.wantMessage, err.Error())
			assert.Equal(t, 2, app.ExitCode(err))
			assert.NotZero(t, app.UsageBlock(err))
			assert.Equal(t, "", buffer.String())

			usage := assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, testCase.wantCommand, usage.CommandPath())

			diagnostic := conga.DiagnosticOf(err)
			assert.Equal(t, "", diagnostic.Note())
			assert.Equal(t, "", diagnostic.Hint())
		})
	}
}

func TestBuiltinWhy_EnabledJSONRejectsInvalidValues(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        []string
		wantMessage string
		wantCommand string
	}{
		{
			name:        "empty attached value",
			args:        []string{"--why="},
			wantMessage: `invalid value "" for flag --why`,
			wantCommand: "cloudctl",
		},
		{
			name:        "true",
			args:        []string{"--why=true"},
			wantMessage: `invalid value "true" for flag --why`,
			wantCommand: "cloudctl",
		},
		{
			name:        "false",
			args:        []string{"--why=false"},
			wantMessage: `invalid value "false" for flag --why`,
			wantCommand: "cloudctl",
		},
		{
			name:        "titlecase true",
			args:        []string{"--why=True"},
			wantMessage: `invalid value "True" for flag --why`,
			wantCommand: "cloudctl",
		},
		{
			name:        "zero",
			args:        []string{"--why=0"},
			wantMessage: `invalid value "0" for flag --why`,
			wantCommand: "cloudctl",
		},
		{
			name:        "one",
			args:        []string{"--why=1"},
			wantMessage: `invalid value "1" for flag --why`,
			wantCommand: "cloudctl",
		},
		{
			name:        "uppercase false",
			args:        []string{"--why=FALSE"},
			wantMessage: `invalid value "FALSE" for flag --why`,
			wantCommand: "cloudctl",
		},
		{
			name:        "uppercase true",
			args:        []string{"--why=TRUE"},
			wantMessage: `invalid value "TRUE" for flag --why`,
			wantCommand: "cloudctl",
		},
		{
			name:        "unknown format",
			args:        []string{"--why=banana"},
			wantMessage: `invalid value "banana" for flag --why`,
			wantCommand: "cloudctl",
		},
		{
			name:        "subcommand false",
			args:        []string{"sub", "--why=false"},
			wantMessage: `invalid value "false" for flag --why`,
			wantCommand: "cloudctl sub",
		},
		{
			name:        "invalid before json",
			args:        []string{"--why=banana", "--why=json"},
			wantMessage: `invalid value "banana" for flag --why`,
			wantCommand: "cloudctl",
		},
		{
			name:        "invalid before bare why",
			args:        []string{"--why=banana", "--why"},
			wantMessage: `invalid value "banana" for flag --why`,
			wantCommand: "cloudctl",
		},
		{
			name:        "invalid before unknown flag",
			args:        []string{"--why=banana", "--bogus"},
			wantMessage: `invalid value "banana" for flag --why`,
			wantCommand: "cloudctl",
		},
		{
			name:        "long value truncated",
			args:        []string{"--why=" + strings.Repeat("a", 194)},
			wantMessage: `invalid value "` + strings.Repeat("a", 50) + `…" for flag --why`,
			wantCommand: "cloudctl",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[whyCLI]().
				Name("cloudctl").
				EnableWhy(conga.WhyOptionJSON()).
				Stdout(&buffer).
				Args(testCase.args)

			err := app.Run()

			assert.Error(t, err)
			assert.Equal(t, testCase.wantMessage, err.Error())
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, "", app.UsageBlock(err))
			assert.Equal(t, "", buffer.String())

			usage := assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, testCase.wantCommand, usage.CommandPath())

			diagnostic := conga.DiagnosticOf(err)
			assert.Equal(t, "accepted values: text, json", diagnostic.Note())
			assert.Equal(t, "", diagnostic.Hint())
		})
	}
}

func TestBuiltinWhy_HelpWinsOverInvalidFormat(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		jsonEnabled bool
		args        []string
	}{
		{
			name: "json disabled help first",
			args: []string{"--help", "--why=banana"},
		},
		{
			name: "json disabled invalid why first",
			args: []string{"--why=banana", "--help"},
		},
		{
			name:        "json enabled help first",
			jsonEnabled: true,
			args:        []string{"--help", "--why=banana"},
		},
		{
			name:        "json enabled invalid why first",
			jsonEnabled: true,
			args:        []string{"--why=banana", "--help"},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[whyCLI]().
				Name("cloudctl").
				Stdout(&buffer).
				Args(testCase.args)
			if testCase.jsonEnabled {
				app.EnableWhy(conga.WhyOptionJSON())
			} else {
				app.EnableWhy()
			}

			err := app.Run()

			assert.NoError(t, err)

			if testCase.jsonEnabled {
				assert.Equal(t, goldenHelpWhyHelpFormatsJSON, buffer.String())
			} else {
				assert.Equal(t, goldenHelpWhyHelpFormatsText, buffer.String())
			}
		})
	}
}

func TestBuiltinWhy_VersionWinsOverInvalidFormat(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		jsonEnabled bool
		args        []string
	}{
		{
			name: "json disabled version first",
			args: []string{"--version", "--why=banana"},
		},
		{
			name: "json disabled invalid why first",
			args: []string{"--why=banana", "--version"},
		},
		{
			name:        "json enabled version first",
			jsonEnabled: true,
			args:        []string{"--version", "--why=banana"},
		},
		{
			name:        "json enabled invalid why first",
			jsonEnabled: true,
			args:        []string{"--why=banana", "--version"},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[whyCLI]().
				Name("cloudctl").
				Version("1.2.3").
				Stdout(&buffer).
				Args(testCase.args)
			if testCase.jsonEnabled {
				app.EnableWhy(conga.WhyOptionJSON())
			} else {
				app.EnableWhy()
			}

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, fmt.Sprintf("cloudctl has version 1.2.3 built with %s\n", runtime.Version()), buffer.String())
		})
	}
}

type whyFeaturesBootstrapCLI struct {
	noopRunner

	Features     conga.Features[whyMergeFeatures] `config:"experiments" flag:"feature-gates"`
	bootstrapped bool
}

func (c *whyFeaturesBootstrapCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.bootstrapped = true

	return nil
}

func TestBuiltinWhy_EnabledJSONInvalidBeforeBootstrapAndConfig(t *testing.T) {
	t.Parallel()

	configPath := filepath.Join(t.TempDir(), "app.json")
	assert.NoError(t, os.WriteFile(configPath, []byte(`{}`), 0o600))

	decodeCount := 0
	decode := func(_ []byte) (*decoder.Object, error) {
		decodeCount++

		return decoder.NewObject(), nil
	}

	var (
		buffer bytes.Buffer
		cli    whyFeaturesBootstrapCLI
	)

	app := conga.New(&cli).
		Name("cloudctl").
		EnableFeatures().
		EnableWhy(conga.WhyOptionJSON()).
		RegisterDecoder(".json", decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Stdout(&buffer).
		Args([]string{"--why=banana"})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `invalid value "banana" for flag --why`, err.Error())
	assert.Equal(t, 2, app.ExitCode(err))
	assert.False(t, cli.bootstrapped)
	assert.Zero(t, decodeCount)
	assert.Equal(t, "", app.UsageBlock(err))
	assert.Equal(t, "", buffer.String())

	usage := assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "cloudctl", usage.CommandPath())

	diagnostic := conga.DiagnosticOf(err)
	assert.Equal(t, "accepted values: text, json", diagnostic.Note())
	assert.Equal(t, "", diagnostic.Hint())
}

type whySessionCLI struct {
	Port conga.OptionalFlag[int] `default:"8080" help:"Listen port" safe:"true"`

	preText string
	preJSON string
	runText string
	runJSON string
}

func (c *whySessionCLI) PreRun(_ context.Context, session *conga.Session) error {
	c.preText = session.Why()
	c.preJSON = session.WhyJSON()

	return nil
}

func (c *whySessionCLI) Run(_ context.Context, session *conga.Session) error {
	c.runText = session.Why()
	c.runJSON = session.WhyJSON()

	return nil
}

func TestSessionWhy_InsideLifecycleHooks(t *testing.T) {
	t.Parallel()

	var (
		buffer bytes.Buffer
		cli    whySessionCLI
	)

	app := conga.New(&cli).
		Name("whyapp").
		Stdout(&buffer).
		EnableWhy(conga.WhyOptionJSON()).
		Args([]string{"--port", "9000"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhySessionLifecycleText, cli.preText)
	assert.Equal(t, goldenWhySessionLifecycleText, cli.runText)
	assertx.EqualJSON(t, goldenWhySessionLifecycleJSON, cli.preJSON, whyJSONChecks())
	assertx.EqualJSON(t, goldenWhySessionLifecycleJSON, cli.runJSON, whyJSONChecks())
}

type whyDisabledSessionCLI struct {
	text string
	json string
}

func (c *whyDisabledSessionCLI) Run(_ context.Context, session *conga.Session) error {
	c.text = session.Why()
	c.json = session.WhyJSON()

	return nil
}

func TestSessionWhy_Disabled(t *testing.T) {
	t.Parallel()

	t.Run("EnableWhy absent", func(t *testing.T) {
		t.Parallel()

		var cli whyDisabledSessionCLI

		app := conga.New(&cli).
			Name("whyapp").
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "", cli.text)
		assert.Equal(t, "", cli.json)
	})

	t.Run("WhyOptionJSON option absent", func(t *testing.T) {
		t.Parallel()

		var cli whyDisabledSessionCLI

		app := conga.New(&cli).
			Name("whyapp").
			EnableWhy().
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhySessionDisabledText, cli.text)
		assert.Equal(t, "", cli.json)
	})
}

type whyJSONTypesCLI struct {
	Int32     conga.OptionalFlag[int32]           `help:"Int32 value"    safe:"true"`
	Uint16    conga.OptionalFlag[uint16]          `help:"Uint16 value"   safe:"true"`
	Float32   conga.OptionalFlag[float32]         `help:"Float32 value"  safe:"true"`
	Duration  conga.OptionalFlag[time.Duration]   `help:"Duration value" safe:"true"`
	Size      conga.OptionalFlag[conga.ByteSize]  `help:"Size value"     safe:"true"`
	Flags     conga.OptionalFlag[[]bool]          `help:"Bool slice"     safe:"true"`
	Verbose   conga.Counter                       `help:"Verbosity"`
	Durations conga.OptionalFlag[[]time.Duration] `help:"Duration slice" safe:"true"`
	Counts    conga.OptionalFlag[map[string]int]  `help:"Count map"      safe:"true"`
	Toggles   conga.OptionalFlag[map[string]bool] `help:"Toggle map"     safe:"true"`
}

func (c *whyJSONTypesCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

func TestBuiltinWhy_JSONSerializesScalarAndDomainTypes(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyJSONTypesCLI]().
		Name("cloudctl").
		EnableWhy(conga.WhyOptionJSON()).
		Stdout(&buffer).
		Args([]string{
			"--int32", "42",
			"--uint16", "65000",
			"--float32", "3.14",
			"--duration", "5s",
			"--size", "1KiB",
			"--flags", "true,false",
			"--verbose", "--verbose",
			"--durations", "1s,2m",
			"--counts", "a=1,b=2",
			"--toggles", "on=true,off=false",
			"--why=json",
		})

	err := app.Run()

	assert.NoError(t, err)
	assertx.EqualJSON(t, goldenWhyScalarAndDomainTypesJSON, buffer.String(), whyJSONChecks())
}

func TestBuiltinWhy_JSONEmptyList(t *testing.T) {
	t.Chdir(t.TempDir())

	const configPath = "empty-list.json"

	assert.NoError(t, os.WriteFile(configPath, []byte(`{"tags": []}`), 0o600))

	type emptyListCLI struct {
		noopRunner

		Tags conga.OptionalFlag[[]string] `help:"Tags" safe:"true"`
	}

	var buffer bytes.Buffer

	app := conga.New[emptyListCLI]().
		Name("cloudctl").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		EnableWhy(conga.WhyOptionJSON()).
		Stdout(&buffer).
		Args([]string{"--why=json"})

	err := app.Run()

	assert.NoError(t, err)
	assertx.EqualJSON(t, goldenWhyEmptyListJSON, buffer.String(), whyJSONChecks())
}

func TestBuiltinWhy_JSONExamples(t *testing.T) {
	t.Chdir(t.TempDir())

	firstTier := filepath.Join("conf", "cloudctl")
	secondTier := filepath.Join("etc", "cloudctl")

	var buffer bytes.Buffer

	app := conga.New[whySearchPathCLI]().
		Name("cloudctl").
		RegisterDecoder(".json", json.Decode).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigPaths(firstTier, secondTier), conga.ConfigCascading()).
		EnableWhy(conga.WhyOptionJSON()).
		Stdout(&buffer).
		Args([]string{"--why=json"})

	err := app.Run()

	jsonPath := func(path string) string {
		return string(jsonwire.AppendString(nil, filepath.FromSlash(path)))
	}

	expected := normalizeWhyGolden(
		goldenWhyExamplesJSON,
		`"conf/cloudctl"`, jsonPath("conf/cloudctl"),
		`"conf/cloudctl.json"`, jsonPath("conf/cloudctl.json"),
		`"conf/cloudctl.yaml"`, jsonPath("conf/cloudctl.yaml"),
		`"etc/cloudctl"`, jsonPath("etc/cloudctl"),
		`"etc/cloudctl.json"`, jsonPath("etc/cloudctl.json"),
		`"etc/cloudctl.yaml"`, jsonPath("etc/cloudctl.yaml"),
		`"conf/cloudctl/config.json"`, jsonPath("conf/cloudctl/config.json"),
		`"conf/cloudctl/config.yaml"`, jsonPath("conf/cloudctl/config.yaml"),
		`"conf/cloudctl/cloudctl.json"`, jsonPath("conf/cloudctl/cloudctl.json"),
		`"conf/cloudctl/cloudctl.yaml"`, jsonPath("conf/cloudctl/cloudctl.yaml"),
	)

	assert.NoError(t, err)
	assertx.EqualJSON(t, expected, buffer.String(), whyJSONChecks())
}

type whyNonFiniteFloatsCLI struct {
	noopRunner

	MaxLoss    conga.OptionalFlag[float64]            `default:"inf"           help:"Stop above this loss"`
	Decay      conga.OptionalFlag[float32]            `help:"Weight decay"     safe:"true"`
	Thresholds conga.OptionalFlag[[]float64]          `help:"Alert thresholds" safe:"true"`
	Limits     conga.OptionalFlag[map[string]float64] `help:"Resource limits"  safe:"true"`
}

// TestBuiltinWhy_NonFiniteFloats reads infinite and NaN values from the command
// line and a default. These stand for the other sources, because the report reads
// the resolved value. A pointer prints as text, and positionals never appear in
// the report.
func TestBuiltinWhy_NonFiniteFloats(t *testing.T) {
	t.Parallel()

	t.Run("JSON report", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyNonFiniteFloatsCLI]().
			Name("train").
			EnableWhy(conga.WhyOptionJSON()).
			Stdout(&buffer).
			Args([]string{
				"--decay=-inf",
				"--thresholds", "0.5,nan",
				"--limits", "cpu=0.9,mem=inf",
				"--why=json",
			})

		err := app.Run()

		assert.NoError(t, err)
		assertx.EqualJSON(t, goldenWhyNonfiniteFloatsJSON, buffer.String(), whyJSONChecks())
	})

	t.Run("text report", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyNonFiniteFloatsCLI]().
			Name("train").
			EnableWhy().
			Stdout(&buffer).
			Args([]string{
				"--decay=-inf",
				"--thresholds", "0.5,nan",
				"--limits", "cpu=0.9,mem=inf",
				"--why",
			})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyNonfiniteFloats, buffer.String())
	})
}

type whyVersionMetaCLI struct {
	Port    conga.OptionalFlag[int] `default:"8080" help:"Listen port" safe:"true"`
	Version conga.VersionCommand
}

type whyCompletionMetaCLI struct {
	Port       conga.OptionalFlag[int] `default:"7070" help:"Listen port" safe:"true"`
	Completion conga.CompletionCommand
}

func TestWhy_MetaCommandsBindFlags(t *testing.T) {
	t.Parallel()

	t.Run("version command with engine-owned flag", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyVersionMetaCLI]().
			Name("whyapp").
			Version("1.0.0").
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"version", "--json", "--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyMetaVersion, buffer.String())
	})

	t.Run("completion command", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyCompletionMetaCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableCompletion().
			EnableWhy().
			Args([]string{"completion", "bash", "--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyMetaCompletion, buffer.String())
	})
}

type whyPointerTextValue struct {
	text string
}

func (v *whyPointerTextValue) UnmarshalText(text []byte) error {
	v.text = string(text)

	return nil
}

func (v *whyPointerTextValue) MarshalText() ([]byte, error) {
	return []byte(v.text), nil
}

type whyPointerTextCLI struct {
	Value conga.OptionalFlag[whyPointerTextValue] `help:"Value" safe:"true"`
}

// whyBootstrapCLI supplies its feature gate document from code through a
// Bootstrapper.
type whyBootstrapCLI struct {
	noopRunner

	Features conga.Features[whyMergeFeatures] `config:"experiments" flag:"feature-gates"`
}

func (c *whyBootstrapCLI) Bootstrap(_ context.Context, b *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("pipeline.yaml").Section("experiments").Bool("alpha", true)
	b.SetConfig(document)

	return nil
}

func TestBuiltinWhy_FeatureFlagRowReportsConfigOrigin(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyBootstrapCLI]().
		Name("whyapp").
		EnableFeatures().
		EnableWhy().
		Stdout(&buffer).
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyFeatureFlagOrigin, buffer.String())
}

func TestBuiltinWhy_JSONPointerReceiverTextMarshaler(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyPointerTextCLI]().
		Name("whyapp").
		EnableWhy(conga.WhyOptionJSON()).
		Stdout(&buffer).
		Args([]string{"--value", "hello", "--why=json"})

	err := app.Run()

	assert.NoError(t, err)
	assertx.EqualJSON(t, goldenWhyPointerTextMarshalerJSON, buffer.String(), whyJSONChecks())
}

func TestWhy_ConfigPathsChecked_FirstHitSkipsLaterTiers(t *testing.T) {
	t.Chdir(t.TempDir())

	localDir := "local"
	userDir := "user"

	for _, dir := range []string{localDir, userDir} {
		assert.NoError(t, os.MkdirAll(dir, 0o700))
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"port": 9000}`), 0o600))
	}

	var buffer bytes.Buffer

	app := conga.New[whySearchPathCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(localDir, userDir)).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	expected := strings.ReplaceAll(goldenWhyConfigPathsFirstHit, "local/config.json", filepath.FromSlash("local/config.json"))

	assert.NoError(t, err)
	assert.Equal(t, expected, buffer.String())
}

func TestWhy_ConfigPathsChecked_FirstHitSkipsLaterTiersJSON(t *testing.T) {
	t.Chdir(t.TempDir())

	localDir := "local"
	userDir := "user"

	for _, dir := range []string{localDir, userDir} {
		assert.NoError(t, os.MkdirAll(dir, 0o700))
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"port": 9000}`), 0o600))
	}

	var buffer bytes.Buffer

	app := conga.New[whySearchPathCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(localDir, userDir)).
		Stdout(&buffer).
		EnableWhy(conga.WhyOptionJSON()).
		Args([]string{"--why=json"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []whyJSONConfigPath{
		{Path: "local", Status: "loaded"},
		{Path: "user", Status: "skipped"},
	}, whyJSONPaths(t, buffer.String()))
}

// whyConfigPathsSection returns the "Config paths" block of a text report:
// its heading line and every line up to the next blank line or the end of the
// output, each with its newline.
func whyConfigPathsSection(output string) string {
	_, section, found := strings.Cut(output, "Config paths:\n")
	if !found {
		return ""
	}

	section, _, _ = strings.Cut(section, "\n\n")

	return "Config paths:\n" + strings.TrimSuffix(section, "\n") + "\n"
}

// whySection returns one section of a rendered screen: its heading line and
// every line up to the next blank line or the end of the output, each with its
// newline. An absent section returns "".
func whySection(output, heading string) string {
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

func whyJSONChecks() map[string]func(value string) error {
	return map[string]func(value string) error{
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
	}
}

// whyConfigPathLines renders the expected "Config paths" block for whole-path
// candidates, padding each path to the widest one as the report does.
func whyConfigPathLines(rows ...[2]string) string {
	width := 0
	for _, row := range rows {
		width = max(width, len(row[0]))
	}

	var builder strings.Builder

	builder.WriteString("Config paths:\n")

	for _, row := range rows {
		fmt.Fprintf(&builder, "  %-*s   %s\n", width, row[0], row[1])
	}

	return builder.String()
}

func TestWhy_ConfigPathsChecked_FlagSkipsEnvAndExplicit(t *testing.T) {
	t.Chdir(t.TempDir())

	assert.NoError(t, os.WriteFile("explicit.json", []byte(`{"port": 1}`), 0o600))
	assert.NoError(t, os.WriteFile("env.json", []byte(`{"port": 2}`), 0o600))
	assert.NoError(t, os.WriteFile("flag.json", []byte(`{"port": 3}`), 0o600))
	t.Setenv("CONGA_TEST_WHY_SKIP_FLAG_CONFIG", "env.json")

	var buffer bytes.Buffer

	app := conga.New[whyExplicitConfigCLI]().
		EnvPrefix("CONGA_TEST_WHY_SKIP_FLAG").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit("explicit.json")).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--config-file", "flag.json", "--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyConfigPathsFlagSkips, buffer.String())
}

func TestWhy_ConfigPathsChecked_FlagSkipsEnvAndExplicitJSON(t *testing.T) {
	t.Chdir(t.TempDir())

	assert.NoError(t, os.WriteFile("explicit.json", []byte(`{"port": 1}`), 0o600))
	assert.NoError(t, os.WriteFile("env.json", []byte(`{"port": 2}`), 0o600))
	assert.NoError(t, os.WriteFile("flag.json", []byte(`{"port": 3}`), 0o600))
	t.Setenv("CONGA_TEST_WHY_SKIP_JSON_CONFIG", "env.json")

	var buffer bytes.Buffer

	app := conga.New[whyExplicitConfigCLI]().
		EnvPrefix("CONGA_TEST_WHY_SKIP_JSON").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit("explicit.json")).
		Stdout(&buffer).
		EnableWhy(conga.WhyOptionJSON()).
		Args([]string{"--config-file", "flag.json", "--why=json"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []whyJSONConfigPath{
		{Path: "flag.json", Status: "loaded"},
		{Path: "env.json", Status: "skipped"},
		{Path: "explicit.json", Status: "skipped"},
	}, whyJSONPaths(t, buffer.String()))
}

func TestWhy_ConfigPathsChecked_EnvSkipsExplicit(t *testing.T) {
	t.Chdir(t.TempDir())

	assert.NoError(t, os.WriteFile("explicit.json", []byte(`{"port": 1}`), 0o600))
	assert.NoError(t, os.WriteFile("env.json", []byte(`{"port": 2}`), 0o600))
	t.Setenv("CONGA_TEST_WHY_SKIP_ENV_CONFIG", "env.json")

	var buffer bytes.Buffer

	app := conga.New[whyExplicitConfigCLI]().
		EnvPrefix("CONGA_TEST_WHY_SKIP_ENV").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit("explicit.json")).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyConfigPathsEnvSkips, buffer.String())
}

func TestWhy_ConfigPathsChecked_NamedTargetOmitsSearchTier(t *testing.T) {
	t.Chdir(t.TempDir())

	xdgHome := "xdg"
	tierDir := filepath.Join(xdgHome, "whyapp")
	assert.NoError(t, os.MkdirAll(tierDir, 0o700))
	assert.NoError(t, os.WriteFile(filepath.Join(tierDir, "config.json"), []byte(`{"port": 1}`), 0o600))
	t.Setenv("XDG_CONFIG_HOME", xdgHome)

	flagPath := "flag.json"
	assert.NoError(t, os.WriteFile(flagPath, []byte(`{"port": 2}`), 0o600))

	var buffer bytes.Buffer

	app := conga.New[whyExplicitConfigCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--config-file", flagPath, "--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenWhyConfigPathsNamedTarget, buffer.String())
}

// assertWhyConfigPathsError checks what every config search and load failure
// shares: line 1 is the whole diagnostic and it is not a usage error.
func assertWhyConfigPathsError(t *testing.T, err error) {
	t.Helper()

	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.NotErrorAs[*conga.UsageError](t, err)
}

// A file named by the flag is never searched for, so a target that is also a
// search path reads skipped without naming an earlier config file.
func TestWhy_ConfigPathsNamedTargetsOnSearchPaths(t *testing.T) {
	t.Run("first target missing", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("b.json", []byte(`{}`), 0o600))

		var buffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("a.json", "b.json")).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--config-file", "a.json", "--config-file", "b.json", "--why"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `config file "a.json" does not exist`, err.Error())
		assert.IsError(t, err, os.ErrNotExist)
		assertWhyConfigPathsError(t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, goldenWhyConfigPathsNamedSearchPathsMissing, buffer.String())
	})

	t.Run("first target malformed", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("a.json", []byte(`{bad`), 0o600))
		assert.NoError(t, os.WriteFile("b.json", []byte(`{}`), 0o600))

		var buffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("a.json", "b.json")).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--config-file", "a.json", "--config-file", "b.json", "--why"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `cannot parse config file "a.json": line 1, column 2: invalid character 'b' at start of value`, err.Error())
		syntacticErr := assertx.ErrorAs[*jsontext.SyntacticError](t, err)
		assert.Equal(t, int64(1), syntacticErr.ByteOffset)
		assertWhyConfigPathsError(t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, goldenWhyConfigPathsNamedSearchPathsMalformed, buffer.String())
	})
}

type whyGatedConfigCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile                       `env:"CONGA_TEST_WHY_GATED_CONFIG" feature:"gentle-force" help:"Config file" multi:"true"`
	Features   conga.Features[whyUnknownFeatureFlags] `config:"experiments"              flag:"feature-gates"`
}

// A gated-off config-file flag names nothing in the report, and its failure
// still leaves the search paths unsearched.
func TestWhy_ConfigPathsGatedNamedTargetsOnSearchPaths(t *testing.T) {
	t.Run("named by the flag", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("CONGA_TEST_WHY_GATED_CONFIG", "")
		assert.NoError(t, os.WriteFile("b.json", []byte(`{}`), 0o600))

		var buffer bytes.Buffer

		app := conga.New[whyGatedConfigCLI]().
			Name("whyapp").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("a.json", "b.json")).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--config-file", "a.json", "--config-file", "b.json", "--why"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `config file "a.json" does not exist`, err.Error())
		assert.IsError(t, err, os.ErrNotExist)
		assertWhyConfigPathsError(t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, goldenWhyConfigPathsGatedFlag, buffer.String())
	})

	t.Run("named by the environment variable", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("CONGA_TEST_WHY_GATED_CONFIG", "a.json,b.json")
		assert.NoError(t, os.WriteFile("b.json", []byte(`{}`), 0o600))

		var buffer bytes.Buffer

		app := conga.New[whyGatedConfigCLI]().
			Name("whyapp").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("a.json", "b.json")).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `config file "a.json" does not exist`, err.Error())
		assert.IsError(t, err, os.ErrNotExist)
		assertWhyConfigPathsError(t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, goldenWhyConfigPathsGatedEnv, buffer.String())
	})
}

// makeUnreadableSearchDir creates a "locked" directory in the working directory
// that cannot be listed and returns the listing error.
func makeUnreadableSearchDir(t *testing.T) error {
	t.Helper()

	assert.NoError(t, os.Mkdir("locked", 0o700))
	assert.NoError(t, os.Chmod("locked", 0o000))
	t.Cleanup(func() { _ = os.Chmod("locked", 0o700) })

	_, readErr := os.ReadDir("locked")
	if readErr == nil {
		t.Skip("running with privileges or platform that bypasses directory modes")
	}

	return readErr
}

func TestWhy_ConfigPathsUnreadableDirectory(t *testing.T) {
	cases := []struct {
		name    string
		options []conga.ConfigOption
		want    string
	}{
		{
			name:    "first-hit before a file",
			options: []conga.ConfigOption{conga.ConfigPaths("locked", "b.json")},
			want:    goldenWhyConfigPathsUnreadableDirFirstHit,
		},
		{
			name:    "cascading before a file",
			options: []conga.ConfigOption{conga.ConfigPaths("locked", "b.json"), conga.ConfigCascading()},
			want:    goldenWhyConfigPathsUnreadableDirCascadingBefore,
		},
		{
			name:    "cascading after a file",
			options: []conga.ConfigOption{conga.ConfigPaths("b.json", "locked"), conga.ConfigCascading()},
			want:    goldenWhyConfigPathsUnreadableDirCascadingAfter,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			assert.NoError(t, os.WriteFile("b.json", []byte(`{}`), 0o600))
			readErr := makeUnreadableSearchDir(t)

			var buffer bytes.Buffer

			app := conga.New[whyFailureMultiCLI]().
				Name("whyapp").
				RegisterDecoder(".json", json.Decode).
				ConfigOptions(testCase.options...).
				Stdout(&buffer).
				EnableWhy().
				Args([]string{"--why"})

			err := app.Run()

			assert.Error(t, err)
			assert.Equal(t, fmt.Sprintf("read dir %s: %v", `"`+"locked"+`"`, readErr), err.Error())
			assert.IsError(t, err, os.ErrPermission)
			assertWhyConfigPathsError(t, err)
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, testCase.want, buffer.String())
		})
	}

	t.Run("json", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("b.json", []byte(`{}`), 0o600))
		readErr := makeUnreadableSearchDir(t)

		var buffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("locked", "b.json")).
			Stdout(&buffer).
			EnableWhy(conga.WhyOptionJSON()).
			Args([]string{"--why=json"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, fmt.Sprintf("read dir %s: %v", `"`+"locked"+`"`, readErr), err.Error())
		assert.IsError(t, err, os.ErrPermission)
		assertWhyConfigPathsError(t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assertx.EqualJSON(t, goldenWhyConfigPathsUnreadableDirJSON, buffer.String(), whyJSONChecks())
	})

	t.Run("first-hit after a file", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("b.json", []byte(`{}`), 0o600))
		makeUnreadableSearchDir(t)

		var buffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("b.json", "locked")).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyConfigPathsUnreadableDirAfterHit, buffer.String())
	})
}

// whyFailureCLI is the config-capable shape for --why config failure tests.
type whyFailureCLI struct {
	Config conga.ConfigFile           `help:"Config path"`
	Port   conga.OptionalFlag[int]    `default:"8080"     help:"Listen port"`
	Region conga.OptionalFlag[string] `help:"Region"      safe:"true"`
}

type whyFailureMultiCLI struct {
	Config conga.ConfigFile           `help:"Config path" multi:"true"`
	Port   conga.OptionalFlag[int]    `default:"8080"     help:"Listen port"`
	Region conga.OptionalFlag[string] `help:"Region"      safe:"true"`
}

type whyFailureRenamedCLI struct {
	Config conga.ConfigFile           `help:"Config path" name:"cfg"`
	Port   conga.OptionalFlag[int]    `default:"8080"     help:"Listen port"`
	Region conga.OptionalFlag[string] `help:"Region"      safe:"true"`
}

type whyFailureEnvCLI struct {
	Config conga.ConfigFile           `env:"CONGA_TEST_WHY_FAILURE_CFG" help:"Config path"`
	Port   conga.OptionalFlag[int]    `default:"8080"                   help:"Listen port"`
	Region conga.OptionalFlag[string] `help:"Region"                    safe:"true"`
}

// whyFailureNoFlagCLI has no config-file flag, so <PREFIX>_CONFIG names the
// configuration file.
type whyFailureNoFlagCLI struct {
	Port   conga.OptionalFlag[int]    `default:"8080" help:"Listen port"`
	Region conga.OptionalFlag[string] `help:"Region"  safe:"true"`
}

type whyFailureFeatureFlags struct {
	Alpha bool `help:"Alpha gate"`
}

type whyFailureFeaturesCLI struct {
	noopRunner

	Config   conga.ConfigFile                       `help:"Config path"`
	Features conga.Features[whyFailureFeatureFlags] `flag:"feature-gates" help:"Feature gates"`
	Port     conga.OptionalFlag[int]                `default:"8080"       help:"Listen port"`
	Region   conga.OptionalFlag[string]             `help:"Region"        safe:"true"`
}

type whyFailureBootstrapCLI struct {
	noopRunner

	Config conga.ConfigFile           `help:"Config path"`
	Port   conga.OptionalFlag[int]    `default:"8080"     help:"Listen port"`
	Region conga.OptionalFlag[string] `help:"Region"      safe:"true"`
}

func (c *whyFailureBootstrapCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return errors.New("boom bootstrap")
}

type whyFailureDocumentCLI struct {
	noopRunner

	Config conga.ConfigFile           `help:"Config path"`
	Port   conga.OptionalFlag[int]    `default:"8080"     help:"Listen port"`
	Region conga.OptionalFlag[string] `help:"Region"      safe:"true"`
}

func (c *whyFailureDocumentCLI) Bootstrap(_ context.Context, b *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("pipeline.yaml").String("nope", "value")
	b.SetConfig(document)

	return nil
}

type whyFailureOutcome struct {
	output string
	err    error
	exit   int
}

type whyJSONConfigPath struct {
	Path    string  `json:"path"`
	Status  string  `json:"status"`
	NamedBy string  `json:"namedBy"`
	Loaded  *string `json:"loaded"`
}

func whyJSONPaths(t *testing.T, output string) []whyJSONConfigPath {
	t.Helper()

	var document struct {
		Config struct {
			Paths []whyJSONConfigPath `json:"paths"`
		} `json:"config"`
	}

	assert.NoError(t, stdjson.Unmarshal([]byte(output), &document))

	return document.Config.Paths
}

type whyFailureSource struct {
	name      string
	namedBy   string
	flag      string
	envVar    string
	envPrefix string
	explicit  bool
	tier      bool
}

type whyFailureKind struct {
	name      string
	status    string
	enum      string
	tierPaths []string
}

func whyFailureContent(kind string) string {
	const maxSize = 16 * 1024 * 1024

	switch kind {
	case "malformed":
		return `{"port":`
	case "unknown":
		return `{"nope": 1, "region": "eu-west-1"}`
	case "duplicate":
		return `{"port": 1, "region": "eu-west-1", "port": 2}`
	case "shape":
		return `{"port": [1], "region": "eu-west-1"}`
	case "unsupported":
		return "hello\n"
	case "size":
		return strings.Repeat(" ", maxSize+1)
	default:
		return `{}`
	}
}

func whyFailureErr(kind, path string) string {
	const maxSize = 16 * 1024 * 1024

	switch kind {
	case "missing":
		return `config file "` + path + `" does not exist`
	case "malformed":
		return `cannot parse config file "` + path + `": line 1, column 9: unexpected EOF`
	case "unknown":
		return `unknown key "nope" in command "whyapp"`
	case "duplicate":
		return `cannot parse config file "` + path + `": line 1, column 36: duplicate key "port", first declared at line 1, column 2`
	case "shape":
		return "invalid integer value for flag --port"
	case "unsupported":
		return fmt.Sprintf("unsupported config file format %q for %s", ".txt", `"`+path+`"`)
	case "size":
		return fmt.Sprintf("cannot read config file %s: file size limit exceeded: file size %d bytes exceeds maximum limit of %d bytes", `"`+path+`"`, maxSize+1, maxSize)
	case "conflict":
		return `multiple conflicting config files found in directory "` + path + `": config.json, whyapp.json`
	default:
		return ""
	}
}

func runWhyFailure[T any](t *testing.T, source whyFailureSource, named, format string) whyFailureOutcome {
	t.Helper()

	var buffer bytes.Buffer

	args := []string{format}
	if source.flag != "" {
		args = []string{source.flag, named, format}
	}

	app := conga.New[T]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		Stdout(&buffer).
		EnableWhy(conga.WhyOptionJSON()).
		Args(args)

	if source.envVar != "" {
		t.Setenv(source.envVar, named)
	}

	if source.envPrefix != "" {
		app.EnvPrefix(source.envPrefix)
	}

	if source.explicit {
		app.ConfigOptions(conga.ConfigExplicit(named))
	}

	if source.tier {
		app.ConfigOptions(conga.ConfigPaths(named))
	}

	err := app.Run()

	return whyFailureOutcome{output: buffer.String(), err: err, exit: app.ExitCode(err)}
}

func runWhyFailures[T any](t *testing.T, sources []whyFailureSource, kinds []whyFailureKind, errKind map[string]string) {
	t.Helper()

	for _, kind := range kinds {
		for _, source := range sources {
			if len(kind.tierPaths) > 0 && !slices.Contains(kind.tierPaths, source.name) {
				continue
			}

			t.Run(kind.name+" via "+source.name, func(t *testing.T) {
				dir := t.TempDir()

				// named is what the source names; file is the concrete failing
				// file (the named path itself except for a search tier, where
				// the tier holds the file; for a conflict there is none).
				var named, file string

				switch {
				case kind.name == "missing":
					named = filepath.Join(dir, "missing.json")
					file = named
				case kind.name == "conflict":
					named = filepath.Join(dir, "tier")
					assert.NoError(t, os.MkdirAll(named, 0o700))
					assert.NoError(t, os.WriteFile(filepath.Join(named, "config.json"), []byte(`{}`), 0o600))
					assert.NoError(t, os.WriteFile(filepath.Join(named, "whyapp.json"), []byte(`{}`), 0o600))

					file = ""
				case source.tier && kind.name == "unsupported format":
					named = filepath.Join(dir, "notes.txt")
					assert.NoError(t, os.WriteFile(named, []byte("hello\n"), 0o600))
					file = named
				case source.tier:
					named = filepath.Join(dir, "tier")
					assert.NoError(t, os.MkdirAll(named, 0o700))
					file = filepath.Join(named, "config.json")
					assert.NoError(t, os.WriteFile(file, []byte(whyFailureContent(errKind[kind.name])), 0o600))
				default:
					name := "config.json"
					if kind.name == "unsupported format" {
						name = "notes.txt"
					}

					named = filepath.Join(dir, name)
					assert.NoError(t, os.WriteFile(named, []byte(whyFailureContent(errKind[kind.name])), 0o600))
					file = named
				}

				errPath := file
				if errPath == "" {
					errPath = named
				}

				wantErr := whyFailureErr(errKind[kind.name], errPath)

				t.Run("text", func(t *testing.T) {
					outcome := runWhyFailure[T](t, source, named, "--why")

					assert.Equal(t, wantErr, outcome.err.Error())
					assert.Equal(t, 1, outcome.exit)

					firstLine, _, _ := strings.Cut(outcome.output, "\n")
					assert.Equal(t, `Value provenance for "whyapp":`, firstLine)

					rowStatus := kind.status
					if source.tier && file != "" && file != named {
						rowStatus += ": " + file
					}

					if source.namedBy != "" {
						rowStatus += " (named by " + source.namedBy + ")"
					}

					assert.Equal(t, whyConfigPathLines([2]string{named, rowStatus}), whyConfigPathsSection(outcome.output))
					assert.NotContains(t, outcome.output, "Create a config file at one of:")
					assert.NotContains(t, outcome.output, "eu-west-1")
				})

				t.Run("json", func(t *testing.T) {
					outcome := runWhyFailure[T](t, source, named, "--why=json")

					assert.Equal(t, wantErr, outcome.err.Error())
					assert.Equal(t, 1, outcome.exit)

					want := whyJSONConfigPath{Path: named, Status: kind.enum, NamedBy: source.namedBy}
					if kind.name != "conflict" {
						want.Loaded = &file
					}

					assert.Equal(t, []whyJSONConfigPath{want}, whyJSONPaths(t, outcome.output))

					assert.NotContains(t, outcome.output, "eu-west-1")
				})
			})
		}
	}
}

// TestWhy_ConfigFailureMatrix pins a --why report over every configuration
// failure kind from every naming source: the report renders without the
// config tier, the failing candidate is marked, the failure then returns
// with exit 1, and no config-sourced value appears.
func TestWhy_ConfigFailureMatrix(t *testing.T) { //nolint:paralleltest // uses t.Setenv
	kinds := []whyFailureKind{
		{name: "missing", status: "does not exist", enum: "not_found", tierPaths: []string{"cli flag", "flag env var", "prefix env var", "explicit option"}},
		{name: "malformed", status: "invalid", enum: "invalid"},
		{name: "unknown key", status: "invalid", enum: "invalid"},
		{name: "duplicate key", status: "invalid", enum: "invalid"},
		{name: "shape error", status: "invalid", enum: "invalid"},
		{name: "unsupported format", status: "invalid", enum: "invalid"},
		{name: "size limit", status: "cannot be read", enum: "unreadable"},
		{name: "conflict", status: "invalid", enum: "invalid", tierPaths: []string{"search tier"}},
	}

	errKind := map[string]string{
		"unknown key":        "unknown",
		"duplicate key":      "duplicate",
		"shape error":        "shape",
		"unsupported format": "unsupported",
		"size limit":         "size",
		"conflict":           "conflict",
		"malformed":          "malformed",
		"missing":            "missing",
	}

	runWhyFailures[whyFailureCLI](t, []whyFailureSource{
		{name: "cli flag", namedBy: "--config-file", flag: "--config-file"},
		{name: "explicit option", namedBy: "the application", explicit: true},
		{name: "search tier", tier: true},
	}, kinds, errKind)
	runWhyFailures[whyFailureEnvCLI](t, []whyFailureSource{
		{name: "flag env var", namedBy: "CONGA_TEST_WHY_FAILURE_CFG", envVar: "CONGA_TEST_WHY_FAILURE_CFG"},
	}, kinds, errKind)
	runWhyFailures[whyFailureNoFlagCLI](t, []whyFailureSource{
		{name: "prefix env var", namedBy: "CONGA_TEST_WHY_FAILURE_X_CONFIG", envVar: "CONGA_TEST_WHY_FAILURE_X_CONFIG", envPrefix: "CONGA_TEST_WHY_FAILURE_X_"},
	}, kinds, errKind)
}

func TestWhy_ConfigFailureFeaturesApp(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyFailureFeaturesCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		Stdout(&buffer).
		EnableFeatures().
		EnableWhy().
		Args([]string{"--config-file", "nope.json", "--why"})

	err := app.Run()

	assert.Equal(t, `config file "nope.json" does not exist`, err.Error())
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, goldenWhyConfigFailureFeatures, buffer.String())
}

type whyUnknownFeatureFlags struct {
	GentleForce bool `help:"Forces all dependent tasks"`
	Packages    bool `help:"Manage packages"`
}

type whyUnknownFeatureCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile                       `help:"Config file"     multi:"true"`
	Features   conga.Features[whyUnknownFeatureFlags] `config:"experiments"   env:"CONGA_TEST_WHY_UNKNOWN_FEATURES" flag:"feature-gates"`
	Name       conga.OptionalFlag[string]             `help:"Name"`
	Force      conga.OptionalFlag[bool]               `feature:"gentle-force" help:"Force"`
	Deploy     conga.Command[whyUnknownFeatureDeploy] `feature:"gentle-force" summary:"Deploy"`
}

type whyUnknownFeatureDeploy struct {
	noopRunner

	Target conga.OptionalFlag[string] `help:"Target"`
}

func TestWhy_ConfigFailureUnknownFeature(t *testing.T) {
	const typo = "experiments: {gntle-force: true, gentle-force: true}\n"

	const (
		unknownFeature = `unknown feature "gntle-force" in section "experiments"`
		origin         = `config file "typo.yaml", line 1, column 15`
		hint           = `did you mean "gentle-force"?`
	)

	run := func(buffer *bytes.Buffer, args ...string) (int, error) {
		app := conga.New[whyUnknownFeatureCLI]().
			Name("whyapp").
			RegisterDecoder(".yaml", yaml.Decode).
			Stdout(buffer).
			EnableFeatures().
			EnableWhy(conga.WhyOptionJSON()).
			Args(args)

		err := app.Run()

		return app.ExitCode(err), err
	}

	t.Run("json report marks the file invalid", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("typo.yaml", []byte(typo), 0o600))

		var buffer bytes.Buffer

		exit, err := run(&buffer, "--config-file", "typo.yaml", "--why=json")

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, unknownFeature, err.Error())
		assert.Equal(t, []string{origin}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, hint, errlines.Hint(err))
		assert.Equal(t, 1, exit)
		assertx.EqualJSON(t, goldenWhyConfigFailureUnknownFeatureJSON, buffer.String(), whyJSONChecks())
	})

	t.Run("the file with the unknown feature is the invalid one", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("ok.yaml", []byte("name: web\n"), 0o600))
		assert.NoError(t, os.WriteFile("typo.yaml", []byte(typo), 0o600))
		assert.NoError(t, os.WriteFile("case.yaml", []byte("experiments: {gentle_force: true}\n"), 0o600))

		var buffer bytes.Buffer

		exit, err := run(&buffer,
			"--config-file", "ok.yaml",
			"--config-file", "typo.yaml",
			"--config-file", "case.yaml",
			"--why",
		)

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, unknownFeature, err.Error())
		assert.Equal(t, []string{origin}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, hint, errlines.Hint(err))
		assert.Equal(t, 1, exit)
		assert.Equal(t, goldenWhyConfigFailureUnknownFeatureNamedFiles, buffer.String())
	})

	t.Run("environment feature shows beside the typo", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("CONGA_TEST_WHY_UNKNOWN_FEATURES", "packages=true")
		assert.NoError(t, os.WriteFile("typo.yaml", []byte(typo), 0o600))

		var buffer bytes.Buffer

		exit, err := run(&buffer, "--config-file", "typo.yaml", "--why")

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, unknownFeature, err.Error())
		assert.Equal(t, []string{origin}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, hint, errlines.Hint(err))
		assert.Equal(t, 1, exit)
		assert.Equal(t, goldenWhyConfigFailureUnknownFeatureEnvironment, buffer.String())
	})

	t.Run("unknown environment name renders no report", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("CONGA_TEST_WHY_UNKNOWN_FEATURES", "bogus=true")
		assert.NoError(t, os.WriteFile("ok.yaml", []byte("name: web\n"), 0o600))

		var buffer bytes.Buffer

		exit, err := run(&buffer, "--config-file", "ok.yaml", "--why")

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown feature "bogus"`, err.Error())
		assert.Equal(t, []string{"environment variable CONGA_TEST_WHY_UNKNOWN_FEATURES"}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, 1, exit)
		assert.Equal(t, "", buffer.String())
	})

	t.Run("bad feature value in the file renders no report", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("value.yaml", []byte("experiments: {packages: maybe}\n"), 0o600))

		var buffer bytes.Buffer

		exit, err := run(&buffer, "--config-file", "value.yaml", "--why")

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid boolean value "maybe" for feature "packages"`, err.Error())
		assert.Equal(t, []string{`config key "experiments.packages" in config file "value.yaml", line 1, column 25`}, errlines.Origins(err))
		assert.Equal(t, "expected true or false (or 1 or 0)", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, 1, exit)
		assert.Equal(t, "", buffer.String())
	})

	t.Run("gated flag", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("typo.yaml", []byte(typo), 0o600))

		var buffer bytes.Buffer

		exit, err := run(&buffer, "--config-file", "typo.yaml", "--force", "--why")

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, unknownFeature, err.Error())
		assert.Equal(t, []string{origin}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, hint, errlines.Hint(err))
		assert.Equal(t, 1, exit)
		assert.Equal(t, goldenWhyConfigFailureUnknownFeatureForce, buffer.String())
	})

	t.Run("gated command", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("typo.yaml", []byte(typo), 0o600))

		var buffer bytes.Buffer

		exit, err := run(&buffer, "--config-file", "typo.yaml", "deploy", "--why")

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, unknownFeature, err.Error())
		assert.Equal(t, []string{origin}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, hint, errlines.Hint(err))
		assert.Equal(t, 1, exit)
		assert.Equal(t, goldenWhyConfigFailureUnknownFeatureDeploy, buffer.String())
	})

	t.Run("gated flag with an unknown root key", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("typo.yaml", []byte("nope: 1\nexperiments: {gentle-force: true}\n"), 0o600))

		var buffer bytes.Buffer

		exit, err := run(&buffer, "--config-file", "typo.yaml", "--force", "--why")

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown key "nope" in command "whyapp"`, err.Error())
		assert.Equal(t, []string{`config file "typo.yaml", line 1, column 1`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `did you mean "name"?`, errlines.Hint(err))
		assert.Equal(t, 1, exit)
		assert.Equal(t, goldenWhyConfigFailureUnknownFeatureRootKey, buffer.String())
	})
}

func TestWhy_ConfigFailureBootstrapDocumentAndEmptyFlagRenderNoReport(t *testing.T) {
	t.Parallel()

	t.Run("bootstrapper failure", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFailureBootstrapCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.Equal(t, "boom bootstrap", err.Error())
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", buffer.String())
	})

	t.Run("setconfig document failure", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFailureDocumentCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.Equal(t, `unknown key "nope" in command "whyapp"`, err.Error())
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", buffer.String())
	})

	t.Run("empty config-file value", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFailureCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--config-file=", "--why"})

		err := app.Run()

		assert.Equal(t, "empty value for flag --config-file", err.Error())
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, "", buffer.String())
	})
}

type whyGatedBootstrapFailureCLI struct {
	noopRunner

	Features conga.Features[whyUnknownFeatureFlags] `config:"experiments"   flag:"feature-gates"`
	Force    conga.OptionalFlag[bool]               `feature:"gentle-force" help:"Force"`
}

func (c *whyGatedBootstrapFailureCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("pipeline.yaml").Section("experiments").Bool("gentle-force", true)
	handle.SetConfig(document)

	return errors.New("boom bootstrap")
}

type whyGatedDocumentTypoCLI struct {
	noopRunner

	Features conga.Features[whyUnknownFeatureFlags] `config:"experiments"   flag:"feature-gates"`
	Force    conga.OptionalFlag[bool]               `feature:"gentle-force" help:"Force"`
}

func (c *whyGatedDocumentTypoCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("pipeline.yaml").
		Section("experiments").
		Bool("gntle-force", true).
		Bool("gentle-force", true)
	handle.SetConfig(document)

	return nil
}

func TestWhy_ConfigFailureGatedFlagRendersNoReport(t *testing.T) {
	t.Parallel()

	t.Run("bootstrapper failure after a document", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyGatedBootstrapFailureCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableFeatures().
			EnableWhy().
			Args([]string{
				"--force",
				"--why",
			})

		err := app.Run()

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "boom bootstrap", err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", buffer.String())
	})

	t.Run("document with an unknown feature", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyGatedDocumentTypoCLI]().
			Name("whyapp").
			Stdout(&buffer).
			EnableFeatures().
			EnableWhy().
			Args([]string{
				"--force",
				"--why",
			})

		err := app.Run()

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown feature "gntle-force" in section "experiments"`, err.Error())
		assert.Equal(t, []string{"set by pipeline.yaml"}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", buffer.String())
	})
}

func TestWhy_ConfigFailureFeatureGatesBogusRendersNoReport(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyFailureFeaturesCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		Stdout(&buffer).
		EnableFeatures().
		EnableWhy().
		Args([]string{"--why", "--feature-gates", "bogus=true"})

	err := app.Run()

	assert.Equal(t, `unknown feature "bogus"`, err.Error())
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, "", buffer.String())
}

func TestWhy_ConfigFailureRenamedFlag(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyFailureRenamedCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		Stdout(&buffer).
		EnableWhy(conga.WhyOptionJSON()).
		Args([]string{"--cfg", "nope.json", "--why=json"})

	err := app.Run()

	assert.Equal(t, `config file "nope.json" does not exist`, err.Error())
	assert.Equal(t, 1, app.ExitCode(err))

	loaded := "nope.json"
	want := []whyJSONConfigPath{{Path: "nope.json", Status: "not_found", NamedBy: "--cfg", Loaded: &loaded}}
	assert.Equal(t, want, whyJSONPaths(t, buffer.String()))
}

func TestWhy_ConfigFailureWinsOverBadCLIValue(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[whyFailureCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--config-file", "nope.json", "--port", "abc", "--why"})

	err := app.Run()

	assert.Equal(t, `config file "nope.json" does not exist`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, []string{
		`Value provenance for "whyapp":`,
		"",
		"FLAG VALUE SOURCE ENV CONFIG PATH",
		"--config-file nope.json cli - -",
		"--port invalid cli - port",
		"--region unknown - region",
		"",
		"Config decoders: .json",
		"",
		"Config paths:",
		"nope.json does not exist (named by --config-file)",
	}, normalizeWhyLines(buffer.String(), ""))
}

func TestWhy_ConfigFailurePathMatching(t *testing.T) {
	t.Chdir(t.TempDir())

	t.Run("dot slash", func(t *testing.T) { //nolint:paralleltest // uses t.Chdir
		var buffer bytes.Buffer

		app := conga.New[whyFailureCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--config-file", "./missing.yaml", "--why"})

		err := app.Run()

		assert.Equal(t, `config file "./missing.yaml" does not exist`, err.Error())
		assert.Equal(t, whyConfigPathLines([2]string{"missing.yaml", "does not exist (named by --config-file)"}), whyConfigPathsSection(buffer.String()))
	})

	t.Run("tilde", func(t *testing.T) { //nolint:paralleltest // uses t.Chdir
		home, err := os.UserHomeDir()
		assert.NoError(t, err)

		expanded := filepath.Join(home, "missing.yaml")

		var buffer bytes.Buffer

		app := conga.New[whyFailureCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--config-file", "~/missing.yaml", "--why"})

		err = app.Run()

		assert.Equal(t, `config file "~/missing.yaml" does not exist`, err.Error())
		assert.Equal(t, whyConfigPathLines([2]string{expanded, "does not exist (named by --config-file)"}), whyConfigPathsSection(buffer.String()))
	})
}

func TestWhy_ConfigFailurePartialNamedFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	good := filepath.Join(dir, "good.json")
	bad := filepath.Join(dir, "bad.json")
	also := filepath.Join(dir, "also.json")

	assert.NoError(t, os.WriteFile(good, []byte(`{"region": "eu-west-1"}`), 0o600))
	assert.NoError(t, os.WriteFile(bad, []byte(`{"port":`), 0o600))
	assert.NoError(t, os.WriteFile(also, []byte(`{"port": 9000}`), 0o600))

	t.Run("missing middle target renders siblings skipped", func(t *testing.T) {
		t.Parallel()

		missing := filepath.Join(dir, "missing.json")

		var buffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			EnableWhy(conga.WhyOptionJSON()).
			Args([]string{"--config-file", good, "--config-file", missing, "--config-file", also, "--why=json"})

		err := app.Run()

		assert.Equal(t, `config file "`+missing+`" does not exist`, err.Error())
		assert.Equal(t, 1, app.ExitCode(err))

		want := []whyJSONConfigPath{
			{Path: good, Status: "skipped"},
			{Path: missing, Status: "not_found", NamedBy: "--config-file", Loaded: &missing},
			{Path: also, Status: "skipped"},
		}
		assert.Equal(t, want, whyJSONPaths(t, buffer.String()))
	})

	t.Run("missing middle target text renders siblings skipped", func(t *testing.T) {
		t.Parallel()

		missing := filepath.Join(dir, "missing.json")

		var buffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--config-file", good, "--config-file", missing, "--config-file", also, "--why"})

		err := app.Run()

		assert.Equal(t, `config file "`+missing+`" does not exist`, err.Error())
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, whyConfigPathLines(
			[2]string{good, "skipped"},
			[2]string{missing, "does not exist (named by --config-file)"},
			[2]string{also, "skipped"},
		), whyConfigPathsSection(buffer.String()))
		assert.NotContains(t, buffer.String(), "directory does not exist")
		assert.NotContains(t, buffer.String(), "no config file")
	})

	t.Run("three files unread renders skipped", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"--config-file", good, "--config-file", bad, "--config-file", also, "--why"})

		err := app.Run()

		assert.Equal(t, `cannot parse config file "`+bad+`": line 1, column 9: unexpected EOF`, err.Error())
		assert.Equal(t, whyConfigPathLines(
			[2]string{good, "loaded"},
			[2]string{bad, "invalid (named by --config-file)"},
			[2]string{also, "skipped"},
		), whyConfigPathsSection(buffer.String()))
	})
}

func TestWhy_ConfigFailureSuccessfulReportUnchanged(t *testing.T) {
	t.Parallel()
	configPath := writeConfigFile(t, `{"region": "eu-west-1"}`)

	var buffer bytes.Buffer

	app := conga.New[whyFailureCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		Stdout(&buffer).
		EnableWhy(conga.WhyOptionJSON()).
		Args([]string{"--config-file", configPath, "--why=json"})

	err := app.Run()

	assert.NoError(t, err)

	assert.Equal(t, []whyJSONConfigPath{{Path: configPath, Status: "loaded"}}, whyJSONPaths(t, buffer.String()))
}

// The golden failure reports run in a temporary working directory with
// relative paths, so the table widths match on every machine.

func TestWhy_ConfigFailureMissingCLIReport(t *testing.T) {
	t.Chdir(t.TempDir())

	var buffer bytes.Buffer

	app := conga.New[whyFailureCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--config-file", "nope.json", "--why"})

	err := app.Run()

	assert.Equal(t, `config file "nope.json" does not exist`, err.Error())
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, goldenWhyConfigFailureMissingCLI, buffer.String())
}

func TestWhy_ConfigFailureNamedPartialReport(t *testing.T) {
	t.Chdir(t.TempDir())

	assert.NoError(t, os.WriteFile("good.json", []byte(`{"region": "eu-west-1"}`), 0o600))
	assert.NoError(t, os.WriteFile("bad.json", []byte(`{"port":`), 0o600))

	var buffer bytes.Buffer

	app := conga.New[whyFailureMultiCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--config-file", "good.json", "--config-file", "bad.json", "--why"})

	err := app.Run()

	assert.Equal(t, `cannot parse config file "bad.json": line 1, column 9: unexpected EOF`, err.Error())
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, goldenWhyConfigFailureNamedPartial, buffer.String())
}

// ConfigPaths lists the highest-precedence tier first; cascading loads lowest
// to highest, so the lower tier loads before the upper one fails. The
// engine-set --config-file row keeps the file decoded before the failure and
// its source.
func TestWhy_ConfigFailureCascadingPartialReport(t *testing.T) {
	t.Chdir(t.TempDir())

	assert.NoError(t, os.MkdirAll("upper", 0o700))
	assert.NoError(t, os.MkdirAll("lower", 0o700))
	assert.NoError(t, os.WriteFile(filepath.Join("lower", "config.json"), []byte(`{}`), 0o600))
	assert.NoError(t, os.WriteFile(filepath.Join("upper", "config.json"), []byte(`{"nope": 1}`), 0o600))

	var buffer bytes.Buffer

	app := conga.New[whyFailureMultiCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths("upper", "lower"), conga.ConfigCascading()).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	expected := strings.NewReplacer(
		"lower/config.json", filepath.FromSlash("lower/config.json"),
		"upper/config.json", filepath.FromSlash("upper/config.json"),
	).Replace(goldenWhyConfigFailureCascadingPartial)

	assert.Equal(t, `unknown key "nope" in command "whyapp"`, err.Error())
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, expected, buffer.String())
}

// In first-hit mode a failing tier counts as the hit, so later tiers read
// skipped.
func TestWhy_ConfigFailureFirstHitTierReport(t *testing.T) {
	t.Chdir(t.TempDir())

	assert.NoError(t, os.MkdirAll("first", 0o700))
	assert.NoError(t, os.MkdirAll("second", 0o700))
	assert.NoError(t, os.WriteFile(filepath.Join("first", "config.json"), []byte(`{bad`), 0o600))
	assert.NoError(t, os.WriteFile(filepath.Join("second", "config.json"), []byte(`{}`), 0o600))

	var buffer bytes.Buffer

	app := conga.New[whyFailureCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths("first", "second")).
		Stdout(&buffer).
		EnableWhy().
		Args([]string{"--why"})

	err := app.Run()

	firstConfig := filepath.FromSlash("first/config.json")
	expected := strings.ReplaceAll(goldenWhyConfigFailureFirstHitTier, "first/config.json", firstConfig)

	assert.Equal(t, `cannot parse config file "`+firstConfig+`": line 1, column 2: invalid character 'b' at start of value`, err.Error())
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, expected, buffer.String())
}

// A search tier that loads a file other than its own path records the file
// internally, but only failure rows emit "loaded" in JSON.
func TestWhy_JSONSuccessfulTierRowsOmitLoaded(t *testing.T) {
	t.Chdir(t.TempDir())

	assert.NoError(t, os.MkdirAll("tier", 0o700))
	assert.NoError(t, os.WriteFile(filepath.Join("tier", "config.json"), []byte(`{}`), 0o600))

	var buffer bytes.Buffer

	app := conga.New[whyFailureCLI]().
		Name("whyapp").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths("tier")).
		Stdout(&buffer).
		EnableWhy(conga.WhyOptionJSON()).
		Args([]string{"--why=json"})

	err := app.Run()

	assert.NoError(t, err)

	var report struct {
		Config struct {
			Paths []map[string]any `json:"paths"`
		} `json:"config"`
	}

	assert.NoError(t, stdjson.Unmarshal(buffer.Bytes(), &report))
	assert.Equal(t, []map[string]any{{"path": "tier", "status": "loaded"}}, report.Config.Paths)
}

type whyValueFailureCLI struct {
	Config conga.ConfigFile        `help:"Config path"`
	Port   conga.OptionalFlag[int] `help:"Listen port" range:"1..100" safe:"true"`
}

// A config value that fails to convert or breaks a bound is a binding
// failure, not a config-file failure: --why prints the report, then the
// normal error, exit 1.
func TestWhy_ConfigValueFailureRendersReport(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		message string
		origin  string
	}{
		{
			name:    "parse failure",
			content: `{"port": "abc"}`,
			message: `invalid integer value "abc" for flag --port`,
			origin:  `config key "port" in config file "%s", line 1, column 10`,
		},
		{
			name:    "range bound",
			content: `{"port": 500}`,
			message: `value 500 is out of range [1..100] for flag --port`,
			origin:  `config key "port" in config file "%s", line 1, column 10`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			configPath := writeConfigFile(t, test.content)

			var buffer bytes.Buffer

			app := conga.New[whyValueFailureCLI]().
				Name("whyapp").
				RegisterDecoder(".json", json.Decode).
				Stdout(&buffer).
				EnableWhy().
				Args([]string{"--config-file", configPath, "--why"})

			err := app.Run()

			assert.Equal(t, test.message, err.Error())
			assert.Equal(t, []string{fmt.Sprintf(test.origin, configPath)}, conga.DiagnosticOf(err).Origins())
			assert.Equal(t, 1, app.ExitCode(err))

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, []string{
				`Value provenance for "whyapp":`,
				"",
				"FLAG VALUE SOURCE ENV CONFIG PATH",
				"--config-file <config> cli - -",
				"--port invalid config (config.json) - port",
				"",
				"Config decoders: .json",
				"",
				"Config paths:",
				"<config> loaded",
			}, normalizeWhyLines(buffer.String(), configPath))
		})
	}
}

func TestWhy_ConfigKeyMixupsReportUnset(t *testing.T) {
	t.Parallel()

	t.Run("A1 tag named after another flag", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Config conga.ConfigFile
			Host   conga.OptionalFlag[string] `config:"server"   safe:"true"`
			Server conga.OptionalFlag[string] `config:"upstream" safe:"true"`
		}

		configPath := writeConfigFile(t, `{"upstream":"b"}`)

		t.Run("text", func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[CLI]().
				Name("whyapp").
				RegisterDecoder(".json", json.Decode).
				Stdout(&buffer).
				EnableWhy().
				Args([]string{"--config-file", configPath, "--why"})

			err := app.RunContext(t.Context())

			assert.NoError(t, err)
			assert.Equal(t, []string{
				`Value provenance for "whyapp":`,
				"",
				"FLAG VALUE SOURCE ENV CONFIG PATH",
				"--config-file <config> cli - -",
				"--host unset - server",
				"--server b config (config.json) - upstream",
				"",
				"Config decoders: .json",
				"",
				"Config paths:",
				"<config> loaded",
			}, normalizeWhyLines(buffer.String(), configPath))
		})

		t.Run("json", func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[CLI]().
				Name("whyapp").
				RegisterDecoder(".json", json.Decode).
				Stdout(&buffer).
				EnableWhy(conga.WhyOptionJSON()).
				Args([]string{"--config-file", configPath, "--why=json"})

			err := app.RunContext(t.Context())

			assert.NoError(t, err)

			var report struct {
				Flags []struct {
					Name       string `json:"name"`
					Source     string `json:"source"`
					Detail     string `json:"detail"`
					ConfigPath string `json:"configPath"`
				} `json:"flags"`
			}

			assert.NoError(t, stdjson.Unmarshal(buffer.Bytes(), &report))

			foundHost := false
			foundServer := false

			for _, flag := range report.Flags {
				switch flag.Name {
				case "host":
					foundHost = true

					assert.Equal(t, "unset", flag.Source)
					assert.Equal(t, "", flag.Detail)
					assert.Equal(t, "server", flag.ConfigPath)
				case "server":
					foundServer = true

					assert.Equal(t, "config", flag.Source)
					assert.Equal(t, configPath, flag.Detail)
					assert.Equal(t, "upstream", flag.ConfigPath)
				}
			}

			assert.True(t, foundHost)
			assert.True(t, foundServer)
		})
	})

	t.Run("E nested command ignores same-named command section", func(t *testing.T) {
		t.Parallel()

		type nodeCmd struct {
			noopRunner

			Wait conga.OptionalFlag[string] `safe:"true"`
		}

		type clusterCmd struct {
			Node conga.Command[nodeCmd]
		}

		type CLI struct {
			Config  conga.ConfigFile
			Node    conga.Command[nodeCmd]
			Cluster conga.Command[clusterCmd]
		}

		configPath := writeConfigFile(t, `{"node":{"wait":"5"}}`)

		t.Run("text", func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[CLI]().
				Name("whyapp").
				RegisterDecoder(".json", json.Decode).
				Stdout(&buffer).
				EnableWhy().
				Args([]string{"--config-file", configPath, "cluster", "node", "--why"})

			err := app.RunContext(t.Context())

			assert.NoError(t, err)
			assert.Equal(t, []string{
				`Value provenance for "whyapp cluster node":`,
				"",
				"FLAG VALUE SOURCE ENV CONFIG PATH",
				"--wait unset - cluster.node.wait",
				"",
				"Global Flags:",
				"",
				"FLAG VALUE SOURCE ENV CONFIG PATH",
				"--config-file <config> cli - -",
				"",
				"Config decoders: .json",
				"",
				"Config paths:",
				"<config> loaded",
			}, normalizeWhyLines(buffer.String(), configPath))
		})

		t.Run("json", func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[CLI]().
				Name("whyapp").
				RegisterDecoder(".json", json.Decode).
				Stdout(&buffer).
				EnableWhy(conga.WhyOptionJSON()).
				Args([]string{"--config-file", configPath, "cluster", "node", "--why=json"})

			err := app.RunContext(t.Context())

			assert.NoError(t, err)

			var report struct {
				Flags []struct {
					Name       string `json:"name"`
					Source     string `json:"source"`
					Detail     string `json:"detail"`
					ConfigPath string `json:"configPath"`
				} `json:"flags"`
			}

			assert.NoError(t, stdjson.Unmarshal(buffer.Bytes(), &report))

			foundWait := false

			for _, flag := range report.Flags {
				if flag.Name == "wait" {
					foundWait = true

					assert.Equal(t, "unset", flag.Source)
					assert.Equal(t, "", flag.Detail)
					assert.Equal(t, "cluster.node.wait", flag.ConfigPath)
				}
			}

			assert.True(t, foundWait)
		})
	})
}

func normalizeWhyLines(output, configPath string) []string {
	rawLines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	lines := make([]string, len(rawLines))

	for i, line := range rawLines {
		replaced := line
		if configPath != "" {
			replaced = strings.ReplaceAll(line, configPath, "<config>")
		}

		lines[i] = strings.Join(strings.Fields(replaced), " ")
	}

	return lines
}

func TestWhy_ConfigPathsNameTheirOwnFile_Sequential(t *testing.T) {
	t.Run("file then its directory first hit", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("conf.json", []byte(`{"region": "file"}`), 0o600))
		assert.NoError(t, os.WriteFile("whyapp.json", []byte(`{"region": "dir"}`), 0o600))

		var stdoutBuffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("conf.json", ".")).
			Stdout(&stdoutBuffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyConfigPathsFileThenDirFirstHit, stdoutBuffer.String())
	})

	t.Run("directory then a file in it cascading", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("conf.json", []byte(`{"region": "file"}`), 0o600))
		assert.NoError(t, os.WriteFile("whyapp.json", []byte(`{"region": "dir"}`), 0o600))

		var stdoutBuffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(".", "conf.json"), conga.ConfigCascading()).
			Stdout(&stdoutBuffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyConfigPathsDirThenFileCascading, stdoutBuffer.String())
	})

	t.Run("file then its directory first hit where file does not parse", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("bad.json", []byte(`{bad`), 0o600))
		assert.NoError(t, os.WriteFile("whyapp.json", []byte(`{"region": "dir"}`), 0o600))

		var stdoutBuffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("bad.json", ".")).
			Stdout(&stdoutBuffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `cannot parse config file "bad.json": line 1, column 2: invalid character 'b' at start of value`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, goldenWhyConfigPathsFileThenDirMalformedFirstHit, stdoutBuffer.String())
	})

	t.Run("directory with two config files then its parent", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.MkdirAll("both", 0o700))
		assert.NoError(t, os.WriteFile(filepath.Join("both", "config.json"), []byte(`{}`), 0o600))
		assert.NoError(t, os.WriteFile(filepath.Join("both", "whyapp.json"), []byte(`{}`), 0o600))

		var stdoutBuffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("both", ".")).
			Stdout(&stdoutBuffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `multiple conflicting config files found in directory "both": config.json, whyapp.json`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, goldenWhyConfigPathsConflictThenParent, stdoutBuffer.String())
	})

	t.Run("conflict cascading with good location before", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.MkdirAll("both", 0o700))
		assert.NoError(t, os.MkdirAll("far", 0o700))
		assert.NoError(t, os.WriteFile(filepath.Join("both", "config.json"), []byte(`{}`), 0o600))
		assert.NoError(t, os.WriteFile(filepath.Join("both", "whyapp.json"), []byte(`{}`), 0o600))
		assert.NoError(t, os.WriteFile(filepath.Join("far", "whyapp.json"), []byte(`{}`), 0o600))

		var stdoutBuffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("./far/", "both"), conga.ConfigCascading()).
			Stdout(&stdoutBuffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `multiple conflicting config files found in directory "both": config.json, whyapp.json`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, strings.ReplaceAll(goldenWhyConfigPathsConflictCascadingGoodBefore, "far/whyapp.json", filepath.FromSlash("far/whyapp.json")), stdoutBuffer.String())
	})

	t.Run("conflict cascading with good location after", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.MkdirAll("both", 0o700))
		assert.NoError(t, os.MkdirAll("far", 0o700))
		assert.NoError(t, os.WriteFile(filepath.Join("both", "config.json"), []byte(`{}`), 0o600))
		assert.NoError(t, os.WriteFile(filepath.Join("both", "whyapp.json"), []byte(`{}`), 0o600))
		assert.NoError(t, os.WriteFile(filepath.Join("far", "whyapp.json"), []byte(`{}`), 0o600))

		var stdoutBuffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("both", "./far/"), conga.ConfigCascading()).
			Stdout(&stdoutBuffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `multiple conflicting config files found in directory "both": config.json, whyapp.json`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, strings.ReplaceAll(goldenWhyConfigPathsConflictCascadingGoodAfter, "far/whyapp.json", filepath.FromSlash("far/whyapp.json")), stdoutBuffer.String())
	})

	t.Run("file and its directory cascading same file", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("whyapp.json", []byte(`{"region": "same"}`), 0o600))

		var stdoutBuffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("whyapp.json", "."), conga.ConfigCascading()).
			Stdout(&stdoutBuffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyConfigPathsFileAndDirSameFileCascading, stdoutBuffer.String())
	})

	t.Run("file and its directory first hit same file", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("whyapp.json", []byte(`{"region": "same"}`), 0o600))

		var stdoutBuffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("whyapp.json", ".")).
			Stdout(&stdoutBuffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyConfigPathsFileAndDirSameFileFirstHit, stdoutBuffer.String())
	})

	t.Run("cli flag with dollar in expanded value malformed", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("SUB", "a$b")
		assert.NoError(t, os.MkdirAll("a$b", 0o700))
		assert.NoError(t, os.WriteFile(filepath.Join("a$b", "bad.json"), []byte(`{bad`), 0o600))

		var stdoutBuffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			Stdout(&stdoutBuffer).
			EnableWhy().
			Args([]string{"--config-file", "$SUB/bad.json", "--why"})

		err := app.Run()

		badFile := filepath.FromSlash("a$b/bad.json")

		assert.Error(t, err)
		assert.Equal(t, `cannot parse config file "`+badFile+`": line 1, column 2: invalid character 'b' at start of value`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, strings.ReplaceAll(goldenWhyConfigPathsCLIDollarMalformed, "a$b/bad.json", badFile), stdoutBuffer.String())
	})

	t.Run("malformed file reached by file then dir cascading", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("whyapp.json", []byte(`{bad`), 0o600))

		var stdoutBuffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("whyapp.json", "."), conga.ConfigCascading()).
			Stdout(&stdoutBuffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `cannot parse config file "whyapp.json": line 1, column 2: invalid character 'b' at start of value`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, goldenWhyConfigPathsMalformedSameFileCascadingFileFirst, stdoutBuffer.String())
	})

	t.Run("malformed file reached by dir then file cascading", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("whyapp.json", []byte(`{bad`), 0o600))

		var stdoutBuffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(".", "whyapp.json"), conga.ConfigCascading()).
			Stdout(&stdoutBuffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `cannot parse config file "whyapp.json": line 1, column 2: invalid character 'b' at start of value`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, goldenWhyConfigPathsMalformedSameFileCascadingDirFirst, stdoutBuffer.String())
	})

	t.Run("two conflicting directories with good location between cascading", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.MkdirAll("both", 0o700))
		assert.NoError(t, os.MkdirAll("far", 0o700))
		assert.NoError(t, os.MkdirAll("both2", 0o700))
		assert.NoError(t, os.WriteFile(filepath.Join("both", "config.json"), []byte(`{}`), 0o600))
		assert.NoError(t, os.WriteFile(filepath.Join("both", "whyapp.json"), []byte(`{}`), 0o600))
		assert.NoError(t, os.WriteFile(filepath.Join("far", "whyapp.json"), []byte(`{}`), 0o600))
		assert.NoError(t, os.WriteFile(filepath.Join("both2", "config.json"), []byte(`{}`), 0o600))
		assert.NoError(t, os.WriteFile(filepath.Join("both2", "whyapp.json"), []byte(`{}`), 0o600))

		var stdoutBuffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("both", "./far/", "both2"), conga.ConfigCascading()).
			Stdout(&stdoutBuffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `multiple conflicting config files found in directory "both": config.json, whyapp.json`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, strings.ReplaceAll(goldenWhyConfigPathsTwoConflictsCascading, "far/whyapp.json", filepath.FromSlash("far/whyapp.json")), stdoutBuffer.String())
	})

	t.Run("search path with dollar in expanded value empty dir", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("SUB", "a$b")
		assert.NoError(t, os.MkdirAll("a$b", 0o700))

		var stdoutBuffer bytes.Buffer

		app := conga.New[whyFailureMultiCLI]().
			Name("whyapp").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("$SUB")).
			Stdout(&stdoutBuffer).
			EnableWhy().
			Args([]string{"--why"})

		err := app.Run()

		expected := strings.NewReplacer(
			"a$b/config.json", filepath.FromSlash("a$b/config.json"),
			"a$b/whyapp.json", filepath.FromSlash("a$b/whyapp.json"),
		).Replace(goldenWhyConfigPathsDollarEmptyDir)

		assert.NoError(t, err)
		assert.Equal(t, expected, stdoutBuffer.String())
	})
}

type whyScaleCmd struct {
	noopRunner

	Count conga.RequiredArg[int] `help:"Replica count"`
}

type whyTagsCmd struct {
	noopRunner

	Items conga.RequiredArg[[]string] `help:"Tags"`
}

type whyLabelsCmd struct {
	noopRunner

	Pairs conga.RequiredArg[map[string]string] `help:"Labels"`
}

type whyRawCmd struct {
	noopRunner

	Rest conga.RawArgs `help:"Raw arguments"`
}

type whyDashCmd struct {
	noopRunner

	Extra conga.DashArgs `help:"Dash arguments"`
}

type whyShowCmd struct {
	noopRunner

	File conga.RequiredArg[conga.FileContent] `help:"Input file"`
}

type whyCommandWordsCLI struct {
	noopRunner

	Port       conga.OptionalFlag[int]     `default:"8080"   help:"Listen port" safe:"true"`
	Deploy     conga.Command[noopRunner]   `summary:"Deploy"`
	Scale      conga.Command[whyScaleCmd]  `summary:"Scale"`
	Tags       conga.Command[whyTagsCmd]   `summary:"Tags"`
	Labels     conga.Command[whyLabelsCmd] `summary:"Labels"`
	Raw        conga.Command[whyRawCmd]    `summary:"Raw"`
	Dash       conga.Command[whyDashCmd]   `summary:"Dash"`
	Show       conga.Command[whyShowCmd]   `summary:"Show"`
	Version    conga.VersionCommand
	Completion conga.CompletionCommand
}

func TestWhy_UnexpectedArgument(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		args    []string
		wantErr string
		useJSON bool
	}{
		{
			name:    "no-arg command with --why before",
			args:    []string{"--why", "deploy", "bogus"},
			wantErr: `unexpected argument "bogus"`,
		},
		{
			name:    "no-arg command with --why after",
			args:    []string{"deploy", "bogus", "--why"},
			wantErr: `unexpected argument "bogus"`,
		},
		{
			name:    "no-arg command with --why=json",
			args:    []string{"deploy", "bogus", "--why=json"},
			wantErr: `unexpected argument "bogus"`,
			useJSON: true,
		},
		{
			name:    "filled arg with --why before",
			args:    []string{"--why", "scale", "2", "3"},
			wantErr: `unexpected argument "3"`,
		},
		{
			name:    "filled arg with --why after",
			args:    []string{"scale", "2", "3", "--why"},
			wantErr: `unexpected argument "3"`,
		},
		{
			name:    "word after -- with --why before command",
			args:    []string{"--why", "deploy", "--", "a"},
			wantErr: `unexpected argument "a"`,
		},
		{
			name:    "word after -- with --why before --",
			args:    []string{"deploy", "--why", "--", "a"},
			wantErr: `unexpected argument "a"`,
		},
		{
			name:    "version extra with --why before",
			args:    []string{"--why", "version", "extra"},
			wantErr: `unexpected argument "extra"`,
		},
		{
			name:    "version extra with --why after",
			args:    []string{"version", "extra", "--why"},
			wantErr: `unexpected argument "extra"`,
		},
		{
			name:    "completion bash extra with --why before",
			args:    []string{"--why", "completion", "bash", "extra"},
			wantErr: `unexpected argument "extra"`,
		},
		{
			name:    "completion bash extra with --why after",
			args:    []string{"completion", "bash", "extra", "--why"},
			wantErr: `unexpected argument "extra"`,
		},
		{
			name:    "branch command word after --",
			args:    []string{"--why", "--", "a"},
			wantErr: `unexpected argument "a"`,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			var whyOptions []conga.WhyOption
			if testCase.useJSON {
				whyOptions = append(whyOptions, conga.WhyOptionJSON())
			}

			app := conga.New[whyCommandWordsCLI]().
				Name("whyapp").
				EnableCompletion().
				EnableWhy(whyOptions...).
				Stdout(&buffer).
				Args(testCase.args)

			err := app.Run()

			assert.Error(t, err)
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, testCase.wantErr, err.Error())
			assert.Zero(t, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Equal(t, "", buffer.String())
		})
	}

	autoCases := []struct {
		name     string
		args     []string
		wantErr  string
		wantNote string
	}{
		{
			name:    "auto-mounted completion bash extra",
			args:    []string{"completion", "bash", "extra", "--why"},
			wantErr: `unexpected argument "extra"`,
		},
		{
			name:     "auto-mounted completion bogus extra",
			args:     []string{"completion", "bogus", "extra", "--why"},
			wantErr:  `unknown shell "bogus"`,
			wantNote: "supported shells: bash, elvish, fish, nushell, powershell, zsh",
		},
	}

	for _, testCase := range autoCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			type autoCompletionCLI struct {
				noopRunner

				Deploy conga.Command[noopRunner] `summary:"Deploy"`
			}

			var buffer bytes.Buffer

			app := conga.New[autoCompletionCLI]().
				Name("whyapp").
				EnableCompletion().
				EnableWhy().
				Stdout(&buffer).
				Args(testCase.args)

			err := app.Run()

			assert.Error(t, err)
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, testCase.wantErr, err.Error())
			assert.Zero(t, errlines.Origins(err))
			assert.Equal(t, testCase.wantNote, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Equal(t, "", buffer.String())
		})
	}
}

func TestWhy_UnexpectedArgument_UnchangedShapes(t *testing.T) {
	t.Parallel()

	reportCases := []struct {
		name    string
		args    []string
		command string
	}{
		{
			name:    "slice positional with multiple words",
			args:    []string{"tags", "a", "b", "--why"},
			command: "tags",
		},
		{
			name:    "map positional with multiple words",
			args:    []string{"labels", "a=1", "b=2", "--why"},
			command: "labels",
		},
		{
			name:    "raw args",
			args:    []string{"raw", "--why", "extra", "--unknown"},
			command: "raw",
		},
		{
			name:    "dash args allowed",
			args:    []string{"dash", "--why", "--", "a", "b"},
			command: "dash",
		},
		{
			name:    "bare completion",
			args:    []string{"completion", "--why"},
			command: "completion",
		},
		{
			name:    "completion bash",
			args:    []string{"completion", "bash", "--why"},
			command: "completion",
		},
	}

	for _, testCase := range reportCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[whyCommandWordsCLI]().
				Name("whyapp").
				EnableCompletion().
				EnableWhy().
				Stdout(&buffer).
				Args(testCase.args)

			err := app.Run()

			expected := strings.Replace(goldenWhyCommandWordsUnchanged, "<COMMAND>", testCase.command, 1)

			assert.NoError(t, err)
			assert.Equal(t, expected, buffer.String())
		})
	}

	errCases := []struct {
		name       string
		args       []string
		wantErr    string
		wantReport []string // nil when the error prints alone
	}{
		{
			name:    "dash args rejects positional before --",
			args:    []string{"dash", "--why", "extra", "--", "a", "b"},
			wantErr: `unexpected argument "extra"`,
		},
		{
			name:    "missing file content positional rejects extra word",
			args:    []string{"show", "missing.txt", "extra", "--why"},
			wantErr: `file "missing.txt" does not exist for argument <file>`,
			wantReport: []string{
				`Value provenance for "whyapp show":`,
				"",
				"Global Flags:",
				"",
				"FLAG VALUE SOURCE ENV CONFIG PATH",
				"--port 8080 default - port",
			},
		},
	}

	for _, testCase := range errCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[whyCommandWordsCLI]().
				Name("whyapp").
				EnableCompletion().
				EnableWhy().
				Stdout(&buffer).
				Args(testCase.args)

			err := app.Run()

			assert.Error(t, err)
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, testCase.wantErr, err.Error())
			assert.Zero(t, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))

			if testCase.wantReport == nil {
				assert.Equal(t, "", buffer.String())

				return
			}

			assert.Equal(t, testCase.wantReport, normalizeWhyLines(buffer.String(), ""))
		})
	}
}

func TestWhy_UnexpectedArgumentWithConfigFailure(t *testing.T) {
	t.Chdir(t.TempDir())
	assert.NoError(t, os.WriteFile("bad.json", []byte("{bad"), 0o600))

	var (
		stdoutBuffer bytes.Buffer
		stderrBuffer bytes.Buffer
		exitCode     int
	)

	app := conga.New[whyCommandWordsCLI]().
		Name("whyapp").
		EnableCompletion().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit("bad.json")).
		Stdout(&stdoutBuffer).
		Stderr(&stderrBuffer).
		ExitFunc(func(code int) { exitCode = code }).
		EnableWhy().
		Args([]string{"deploy", "bogus", "--why"})

	err := app.Run()
	app.Exit(err)

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, exitCode)
	assert.Equal(t, `cannot parse config file "bad.json": line 1, column 2: invalid character 'b' at start of value`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, goldenWhyUnexpectedArgConfigFailure, stdoutBuffer.String())
	assert.Equal(t, "whyapp: error: cannot parse config file \"bad.json\": line 1, column 2: invalid character 'b' at start of value\n", stderrBuffer.String())
}
