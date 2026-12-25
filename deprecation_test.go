package conga_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
)

type DeprecatedAppWithSubCLI struct {
	noopRunner

	Deploy conga.Command[DeprecatedDeployCmd] `summary:"Deploy command"`
}

type DeprecatedDeployCmd struct {
	noopRunner
}

type DeprecatedSubcommandCLI struct {
	noopRunner

	Legacy conga.Command[DeprecatedLegacyCmd] `deprecated:"use deploy instead" summary:"Legacy command"`
}

type DeprecatedLegacyCmd struct {
	noopRunner
}

type DeprecatedFlagCLI struct {
	noopRunner

	Legacy conga.OptionalFlag[string] `default:"old" deprecated:"use --modern instead" env:"CONGA_TEST_LEGACY_FLAG" name:"legacy"`
}

type DeprecationPurityCLI struct {
	noopRunner

	Legacy conga.OptionalFlag[string] `deprecated:"use --modern instead" name:"legacy"`
	Modern conga.OptionalFlag[string] `name:"modern"`
}

func TestDeprecation_ApplicationCascading(t *testing.T) {
	t.Parallel()

	t.Run("root invocation emits notice", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[DeprecatedAppWithSubCLI]().
			Name("testapp").
			Deprecated("use the new unified CLI").
			Stderr(&buffer).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "WARNING: testapp is deprecated: use the new unified CLI\n", buffer.String())
	})

	t.Run("subcommand invocation still emits root notice", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[DeprecatedAppWithSubCLI]().
			Name("testapp").
			Deprecated("use the new unified CLI").
			Stderr(&buffer).
			Args([]string{"deploy"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "WARNING: testapp is deprecated: use the new unified CLI\n", buffer.String())
	})
}

func TestDeprecation_SubcommandTag(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[DeprecatedSubcommandCLI]().
		Name("testapp").
		Stderr(&buffer).
		Args([]string{"legacy"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "WARNING: command 'testapp legacy' is deprecated: use deploy instead\n", buffer.String())
}

func TestDeprecation_ProvenanceGating(t *testing.T) {
	t.Parallel()

	t.Run("CLI source", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[DeprecatedFlagCLI]().
			Stderr(&buffer).
			Args([]string{"--legacy", "from-cli"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "WARNING: flag '--legacy' is deprecated: use --modern instead\n", buffer.String())
	})

	t.Run("config source", func(t *testing.T) {
		t.Parallel()

		cfgPath := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(cfgPath, []byte(`{"legacy": "from-config"}`), 0o600))

		var buffer bytes.Buffer

		app := conga.New[DeprecatedFlagCLI]().
			RegisterDecoder(".json", json.Decode).
			Stderr(&buffer).
			ConfigOptions(conga.ConfigPaths(cfgPath)).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "WARNING: config key 'legacy' is deprecated: use --modern instead\n", buffer.String())
	})

	t.Run("default source is silent", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[DeprecatedFlagCLI]().
			Stderr(&buffer).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "", buffer.String())
	})
}

func TestDeprecation_ProvenanceGating_Env(t *testing.T) {
	t.Setenv("CONGA_TEST_LEGACY_FLAG", "from-env")

	var buffer bytes.Buffer

	app := conga.New[DeprecatedFlagCLI]().
		Stderr(&buffer).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "WARNING: environment variable 'CONGA_TEST_LEGACY_FLAG' is deprecated: use --modern instead\n", buffer.String())
}

type deprecationFailingInputCLI struct {
	Legacy       conga.OptionalFlag[string] `deprecated:"use --modern instead" name:"legacy"`
	Format       conga.OptionalFlag[string] `enum:"json,yaml"                  name:"format"`
	FailValidate conga.OptionalFlag[bool]   `name:"fail-validate"`

	Target conga.RequiredArg[string]
}

func (c *deprecationFailingInputCLI) Validate(_ context.Context, _ *conga.Session) error {
	if c.FailValidate.Get() {
		return errors.New("target is locked")
	}

	return nil
}

func (c *deprecationFailingInputCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

func TestDeprecation_SuppressionOnError(t *testing.T) {
	t.Parallel()

	t.Run("unknown flag", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[DeprecatedFlagCLI]().
			Deprecated("use the new unified CLI").
			Stderr(&buffer).
			Args([]string{"--unknown-flag"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `unknown flag "--unknown-flag"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, "", buffer.String())
	})

	cases := []struct {
		name    string
		args    []string
		message string
		note    string
		code    int
	}{
		{name: "missing argument", args: []string{"--legacy", "x"}, message: `argument <target> is required`, code: 2},
		{name: "bad enum value", args: []string{"--legacy", "x", "--format", "xml", "prod"}, message: `invalid value "xml" for flag --format`, note: "accepted values: json, yaml", code: 2},
		{name: "failing validate", args: []string{"--legacy", "x", "--fail-validate", "prod"}, message: `target is locked`, code: 1},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[deprecationFailingInputCLI]().
				Deprecated("use the new unified CLI").
				Stderr(&buffer).
				Args(testCase.args)

			err := app.Run()

			assert.Error(t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, []string(nil), errlines.Origins(err))
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Equal(t, testCase.code, app.ExitCode(err))
			assert.Equal(t, "", buffer.String())

			_, isUsage := errors.AsType[*conga.UsageError](err)
			assert.Equal(t, testCase.code == 2, isUsage)
		})
	}
}

func TestDeprecation_CompletionPurity(t *testing.T) {
	t.Parallel()

	var stdoutBuffer, stderrBuffer bytes.Buffer

	app := conga.New[DeprecationPurityCLI]().
		EnableCompletion().
		Stdout(&stdoutBuffer).
		Stderr(&stderrBuffer).
		Args([]string{"__complete", "fish", "--m"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "", stderrBuffer.String())
	assert.Equal(t, "--modern", stdoutBuffer.String())
}

type deprecationConfigFileFlagCLI struct {
	noopRunner

	Config conga.ConfigFile `deprecated:"use --config-path instead" name:"config"`
}

type deprecationConfigFilesFlagCLI struct {
	noopRunner

	Configs conga.ConfigFile `deprecated:"use --config-dir instead" multi:"true" name:"configs"`
}

func TestDeprecation_ConfigFileFlag(t *testing.T) {
	t.Parallel()

	t.Run("single config file flag", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		cfgPath := filepath.Join(tmpDir, "app.json")
		err := os.WriteFile(cfgPath, []byte("{}"), 0o600)
		assert.NoError(t, err)

		var buffer bytes.Buffer

		app := conga.New[deprecationConfigFileFlagCLI]().
			RegisterDecoder(".json", json.Decode).
			Stderr(&buffer).
			Args([]string{"--config", cfgPath})

		err = app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "WARNING: flag '--config' is deprecated: use --config-path instead\n", buffer.String())
	})

	t.Run("multi config files flag", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		cfgPath := filepath.Join(tmpDir, "app.json")
		err := os.WriteFile(cfgPath, []byte("{}"), 0o600)
		assert.NoError(t, err)

		var buffer bytes.Buffer

		app := conga.New[deprecationConfigFilesFlagCLI]().
			RegisterDecoder(".json", json.Decode).
			Stderr(&buffer).
			Args([]string{"--configs", cfgPath})

		err = app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "WARNING: flag '--configs' is deprecated: use --config-dir instead\n", buffer.String())
	})
}

type deprecationFoundConfigFileCLI struct {
	noopRunner

	Config conga.ConfigFile        `deprecated:"use --settings" name:"config"`
	Port   conga.OptionalFlag[int] `deprecated:"use --listen"`
}

func TestDeprecation_ConfigFileFlag_FoundFile(t *testing.T) {
	t.Parallel()

	t.Run("search path", func(t *testing.T) {
		t.Parallel()

		cfgPath := filepath.Join(t.TempDir(), "tool.json")
		assert.NoError(t, os.WriteFile(cfgPath, []byte(`{"port": 1}`), 0o600))

		var buffer bytes.Buffer

		app := conga.New[deprecationFoundConfigFileCLI]().
			RegisterDecoder(".json", json.Decode).
			Stderr(&buffer).
			ConfigOptions(conga.ConfigPaths(cfgPath)).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "WARNING: config key 'port' is deprecated: use --listen\n", buffer.String())
	})

	t.Run("explicit path", func(t *testing.T) {
		t.Parallel()

		cfgPath := filepath.Join(t.TempDir(), "tool.json")
		assert.NoError(t, os.WriteFile(cfgPath, []byte(`{"port": 1}`), 0o600))

		var buffer bytes.Buffer

		app := conga.New[deprecationFoundConfigFileCLI]().
			RegisterDecoder(".json", json.Decode).
			Stderr(&buffer).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "WARNING: config key 'port' is deprecated: use --listen\n", buffer.String())
	})
}

type deprecationBootstrapDocumentCLI struct {
	noopRunner

	Config conga.ConfigFile        `deprecated:"use --settings" name:"config"`
	Port   conga.OptionalFlag[int] `deprecated:"use --listen"`
}

func (c *deprecationBootstrapDocumentCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("embedded").Int("port", 1)
	handle.SetConfig(document)

	return nil
}

func TestDeprecation_ConfigFileFlag_BootstrapDocument(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[deprecationBootstrapDocumentCLI]().
		Stderr(&buffer).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "WARNING: config key 'port' is deprecated: use --listen\n", buffer.String())
}

type deprecationFilterCLI struct {
	noopRunner

	ModernFlag conga.OptionalFlag[string] `name:"modern"`
	LegacyFlag conga.OptionalFlag[string] `deprecated:"use --modern instead" name:"legacy"`

	Deploy conga.Command[deprecationFilterDeployCmd] `summary:"Deploy"`
	Legacy conga.Command[deprecationFilterLegacyCmd] `deprecated:"use deploy instead" summary:"Legacy"`
}

type deprecationFilterDeployCmd struct {
	noopRunner
}

type deprecationFilterLegacyCmd struct {
	noopRunner
}

func completionValues(t *testing.T, words []string) []string {
	t.Helper()

	app := conga.New[deprecationFilterCLI]()

	invoked, _ := app.CompleteForShell("fish", words)

	return slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
}

func TestDeprecation_CompletionFiltering(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		words []string
		want  []string
	}{
		{name: "deprecated flags are excluded from flag completion", words: []string{"--"}, want: []string{"--modern", "--help", "--version"}},
		{name: "deprecated subcommands are excluded from command completion", words: []string{""}, want: []string{"deploy"}},
		{name: "typed flag prefix of a current flag", words: []string{"--mod"}, want: []string{"--modern"}},
		{name: "typed flag prefix of a deprecated flag", words: []string{"--leg"}, want: []string{}},
		{name: "typed command prefix of a current command", words: []string{"dep"}, want: []string{"deploy"}},
		{name: "typed command prefix of a deprecated command", words: []string{"leg"}, want: []string{}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			values := completionValues(t, testCase.words)

			assert.Equal(t, testCase.want, values)
		})
	}
}

type deprecatedReqFlagCLI struct {
	noopRunner

	Token conga.RequiredFlag[string] `deprecated:"use --new-token instead" name:"token"`
}

func TestDeprecation_RequiredFlagRejected(t *testing.T) {
	t.Parallel()

	app := conga.New[deprecatedReqFlagCLI]().
		Args([]string{"--token", "abc"})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `struct deprecatedReqFlagCLI field Token: tag "deprecated" cannot be used on required flags`, err.Error())
	assert.Equal(t, "", errlines.Hint(err))
}

type deprecationRepeatedFlagCLI struct {
	noopRunner

	Count   conga.OptionalFlag[int]      `aliases:"number"                     deprecated:"use --total instead" name:"count"     short:"c"`
	Tags    conga.OptionalFlag[[]string] `deprecated:"use --label instead"     name:"tag"`
	Verbose conga.Counter                `deprecated:"use --log-level instead" name:"verbose"                   short:"v"`
	Loud    conga.OptionalFlag[bool]     `deprecated:"use --quiet instead"     name:"loud"                      negatable:"true"`
}

type deprecationBootstrapFlagCLI struct {
	noopRunner

	Dir conga.OptionalFlag[string] `bootstrap:"true" deprecated:"use --root instead" name:"dir"`
}

func (c *deprecationBootstrapFlagCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return nil
}

func TestDeprecation_WarnsOncePerFlag(t *testing.T) {
	t.Parallel()

	const (
		countNotice = "WARNING: flag '--count' is deprecated: use --total instead\n"
		tagNotice   = "WARNING: flag '--tag' is deprecated: use --label instead\n"
		verbNotice  = "WARNING: flag '--verbose' is deprecated: use --log-level instead\n"
		loudNotice  = "WARNING: flag '--loud' is deprecated: use --quiet instead\n"
	)

	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "repeated", args: []string{"--count", "1", "--count", "2"}, want: countNotice},
		{name: "alias", args: []string{"--number", "2"}, want: countNotice},
		{name: "short", args: []string{"-c", "2"}, want: countNotice},
		{name: "alias then long", args: []string{"--number", "1", "--count", "2"}, want: countNotice},
		{name: "slice", args: []string{"--tag", "a", "--tag", "b"}, want: tagNotice},
		{name: "counter", args: []string{"-v", "-v"}, want: verbNotice},
		{name: "negated", args: []string{"--no-loud"}, want: loudNotice},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[deprecationRepeatedFlagCLI]().
				Stderr(&buffer).
				Args(testCase.args)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, testCase.want, buffer.String())
		})
	}

	t.Run("bootstrap flag", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[deprecationBootstrapFlagCLI]().
			Stderr(&buffer).
			Args([]string{"--dir", "/srv"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "WARNING: flag '--dir' is deprecated: use --root instead\n", buffer.String())
	})
}

type deprecationMapCLI struct {
	noopRunner

	Labels conga.OptionalFlag[map[string]string] `deprecated:"use --tags instead" env:"CONGA_TEST_DEPRECATED_LABELS" name:"label"`
}

const deprecationMapFlagNotice = "WARNING: flag '--label' is deprecated: use --tags instead\n"

func TestDeprecation_MapNamesTheHighestSource(t *testing.T) {
	t.Parallel()

	t.Run("config plus command line", func(t *testing.T) {
		t.Parallel()

		cfgPath := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(cfgPath, []byte(`{"label": {"team": "core"}}`), 0o600))

		var buffer bytes.Buffer

		app := conga.New[deprecationMapCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(cfgPath)).
			Stderr(&buffer).
			Args([]string{"--label", "tier=web"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, deprecationMapFlagNotice, buffer.String())
	})
}

func TestDeprecation_MapNamesTheHighestSource_Sequential(t *testing.T) {
	t.Run("environment plus command line", func(t *testing.T) {
		t.Setenv("CONGA_TEST_DEPRECATED_LABELS", "team=core")

		var buffer bytes.Buffer

		app := conga.New[deprecationMapCLI]().
			Stderr(&buffer).
			Args([]string{"--label", "tier=web"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, deprecationMapFlagNotice, buffer.String())
	})

	t.Run("environment alone", func(t *testing.T) {
		t.Setenv("CONGA_TEST_DEPRECATED_LABELS", "team=core")

		var buffer bytes.Buffer

		app := conga.New[deprecationMapCLI]().
			Stderr(&buffer).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "WARNING: environment variable 'CONGA_TEST_DEPRECATED_LABELS' is deprecated: use --tags instead\n", buffer.String())
	})
}

type deprecationNestedCLI struct {
	noopRunner

	Help conga.HelpCommand                      `summary:"Show help for a command"`
	App  conga.Command[deprecationNestedAppCmd] `deprecated:"use service instead"  summary:"Manage apps"`
}

type deprecationNestedAppCmd struct {
	noopRunner

	Push conga.Command[deprecationNestedPushCmd] `deprecated:"use publish instead" summary:"Push an app"`
}

type deprecationNestedPushCmd struct {
	noopRunner

	Count conga.OptionalFlag[int] `deprecated:"use --total instead" name:"count"`
}

func TestDeprecation_ConfigKeyPath(t *testing.T) {
	t.Parallel()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	assert.NoError(t, os.WriteFile(cfgPath, []byte(`{"app": {"push": {"count": 3}}}`), 0o600))

	var buffer bytes.Buffer

	app := conga.New[deprecationNestedCLI]().
		Name("tool").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(cfgPath)).
		Stderr(&buffer).
		Args([]string{"app", "push"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenDeprecationConfigKeyPath, buffer.String())
}

func TestDeprecation_ConfigFileFlag_Env(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "tool.json")
	assert.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o600))
	t.Setenv("TOOL_CONFIG", cfgPath)

	var buffer bytes.Buffer

	app := conga.New[deprecationConfigFileFlagCLI]().
		EnvPrefix("TOOL_").
		RegisterDecoder(".json", json.Decode).
		Stderr(&buffer).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "WARNING: environment variable 'TOOL_CONFIG' is deprecated: use --config-path instead\n", buffer.String())
}

type deprecationOrderCLI struct {
	noopRunner

	Zone    conga.OptionalFlag[string]                `deprecated:"use --region instead"  name:"zone"`
	Account conga.OptionalFlag[string]                `deprecated:"use --profile instead" name:"account"`
	Release conga.Command[deprecationOrderReleaseCmd] `deprecated:"use ship instead"      summary:"Release"`
}

type deprecationOrderReleaseCmd struct {
	noopRunner

	Publish conga.Command[deprecationOrderPublishCmd] `deprecated:"use upload instead" summary:"Publish"`
}

type deprecationOrderPublishCmd struct {
	Tag conga.OptionalFlag[string] `deprecated:"use --version-tag instead" name:"tag"`
}

func (c *deprecationOrderPublishCmd) Run(_ context.Context, session *conga.Session) error {
	_, err := fmt.Fprintf(session.Stdout(), "published %s\n", c.Tag.Get())

	return err
}

func TestDeprecation_Order(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[deprecationOrderCLI]().
		Name("tool").
		Deprecated("use the new unified CLI").
		Stdout(&buffer).
		Stderr(&buffer).
		Args([]string{
			"release",
			"publish",
			"--tag", "v1",
			"--account", "ops",
			"--zone", "eu",
		})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenDeprecationOrder, buffer.String())
}

type deprecationImplicitCLI struct {
	Def conga.Command[deprecationImplicitDefCmd] `deprecated:"use run instead" implicit:"true" name:"def" summary:"Default"`
}

type deprecationImplicitDefCmd struct {
	Target conga.RequiredArg[string]
}

func (c *deprecationImplicitDefCmd) Run(_ context.Context, session *conga.Session) error {
	_, err := fmt.Fprintf(session.Stdout(), "target %s\n", c.Target.Get())

	return err
}

func TestDeprecation_ImplicitSubcommand(t *testing.T) {
	t.Parallel()

	var stdoutBuffer, stderrBuffer bytes.Buffer

	app := conga.New[deprecationImplicitCLI]().
		Name("tool").
		Stdout(&stdoutBuffer).
		Stderr(&stderrBuffer).
		Args([]string{"x"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "target x\n", stdoutBuffer.String())
	assert.Equal(t, "WARNING: command 'tool def' is deprecated: use run instead\n", stderrBuffer.String())
}

type deprecationFailedRunCLI struct {
	Legacy conga.OptionalFlag[string] `deprecated:"use --modern instead" name:"legacy"`
}

func (c *deprecationFailedRunCLI) Run(_ context.Context, _ *conga.Session) error {
	return errors.New("upload refused")
}

func TestDeprecation_FailedRun(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[deprecationFailedRunCLI]().
		Stderr(&buffer).
		Args([]string{"--legacy", "x"})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, "upload refused", err.Error())
	assert.Equal(t, "WARNING: flag '--legacy' is deprecated: use --modern instead\n", buffer.String())
}

func TestDeprecation_BuiltinRequests(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "help flag", args: []string{"app", "push", "--help"}, want: goldenDeprecationBuiltinHelp},
		{name: "help command", args: []string{"help", "app", "push"}, want: goldenDeprecationBuiltinHelp},
		{name: "why", args: []string{"app", "push", "--count", "2", "--why"}, want: goldenDeprecationBuiltinWhy},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var stdoutBuffer, stderrBuffer bytes.Buffer

			app := conga.New[deprecationNestedCLI]().
				Name("tool").
				Deprecated("use the new unified CLI").
				EnableWhy().
				Stdout(&stdoutBuffer).
				Stderr(&stderrBuffer).
				Args(testCase.args)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, testCase.want, stdoutBuffer.String())
			assert.Equal(t, "", stderrBuffer.String())
		})
	}
}
