package validation_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

type OneOfCLI struct {
	noopRunner

	JSON conga.OptionalFlag[bool] `name:"json" oneof:"format"`
	YAML conga.OptionalFlag[bool] `name:"yaml" oneof:"format"`
}

type OneOfEnvCLI struct {
	noopRunner

	JSON conga.OptionalFlag[bool] `env:"CONGA_TEST_ONEOF_JSON" name:"json" oneof:"format"`
	YAML conga.OptionalFlag[bool] `env:"CONGA_TEST_ONEOF_YAML" name:"yaml" oneof:"format"`
}

type OneOfConfigCLI struct {
	noopRunner

	JSON conga.OptionalFlag[bool] `config:"json" name:"json" oneof:"format"`
	YAML conga.OptionalFlag[bool] `config:"yaml" name:"yaml" oneof:"format"`
}

type OneOfSingleCLI struct {
	noopRunner

	JSON conga.OptionalFlag[bool] `name:"json" oneof:"format"`
}

type OneOfDeprecatedCLI struct {
	noopRunner

	Replicas conga.OptionalFlag[int] `deprecated:"use --count" name:"replicas" oneof:"scale"`
	Count    conga.OptionalFlag[int] `name:"count"             oneof:"scale"`
}

type OneOfAllDeprecatedCLI struct {
	noopRunner

	Replicas conga.OptionalFlag[int] `deprecated:"use --scale" name:"replicas" oneof:"scale"`
	Count    conga.OptionalFlag[int] `deprecated:"use --scale" name:"count"    oneof:"scale"`
}

type OneOfHiddenCurrentCLI struct {
	noopRunner

	Legacy conga.OptionalFlag[bool] `deprecated:"use --secret" name:"legacy" oneof:"mode"`
	Secret conga.OptionalFlag[bool] `hidden:"true"             name:"secret" oneof:"mode"`
}

type OneOfCounterCLI struct {
	noopRunner

	JSON conga.Counter `name:"json" oneof:"format"`
	YAML conga.Counter `name:"yaml" oneof:"format"`
}

type OneOfSingleCounterCLI struct {
	noopRunner

	Verbose conga.Counter `name:"verbose" oneof:"mode" short:"v"`
}

type OneOfStringCLI struct {
	noopRunner

	Format conga.OptionalFlag[string] `name:"format" oneof:"encoding"`
	Mode   conga.OptionalFlag[string] `name:"mode"   oneof:"encoding"`
}

type OneOfNegatableCLI struct {
	noopRunner

	Color conga.OptionalFlag[bool] `name:"color" negatable:"true"   oneof:"color-mode"`
	Plain conga.OptionalFlag[bool] `name:"plain" oneof:"color-mode"`
}

type OneOfHiddenCLI struct {
	noopRunner

	JSON conga.OptionalFlag[bool] `name:"json"   oneof:"format"`
	YAML conga.OptionalFlag[bool] `name:"yaml"   oneof:"format"`
	Text conga.OptionalFlag[bool] `hidden:"true" name:"text"    oneof:"format"`
}

type OneOfAllHiddenCLI struct {
	noopRunner

	JSON conga.OptionalFlag[bool] `hidden:"true" name:"json" oneof:"format"`
	YAML conga.OptionalFlag[bool] `hidden:"true" name:"yaml" oneof:"format"`
}

type OneOfAllHiddenDeprecatedCLI struct {
	noopRunner

	JSON conga.OptionalFlag[bool] `hidden:"true"           name:"json"   oneof:"format"`
	YAML conga.OptionalFlag[bool] `deprecated:"use --json" hidden:"true" name:"yaml"    oneof:"format"`
}

type OneOfRequiredCLI struct {
	noopRunner

	Key  conga.RequiredFlag[string] `name:"key"`
	JSON conga.OptionalFlag[bool]   `name:"json" oneof:"format"`
	YAML conga.OptionalFlag[bool]   `name:"yaml" oneof:"format"`
}

type OneOfSubCLI struct{}

func (*OneOfSubCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

type OneOfRootCLI struct {
	JSON conga.OptionalFlag[bool]   `name:"json" oneof:"format"`
	YAML conga.OptionalFlag[bool]   `name:"yaml" oneof:"format"`
	Sub  conga.Command[OneOfSubCLI] `name:"sub"`
}

type OneOfScopedSubCLI struct {
	LeafJSON conga.OptionalFlag[bool] `name:"leaf-json" oneof:"choice"`
	LeafYAML conga.OptionalFlag[bool] `name:"leaf-yaml" oneof:"choice"`
}

func (*OneOfScopedSubCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

type OneOfScopedRootCLI struct {
	RootJSON conga.OptionalFlag[bool]         `name:"root-json" oneof:"choice"`
	RootYAML conga.OptionalFlag[bool]         `name:"root-yaml" oneof:"choice"`
	Sub      conga.Command[OneOfScopedSubCLI] `name:"sub"`
}

type OneOfThreeCLI struct {
	noopRunner

	JSON conga.OptionalFlag[bool] `name:"json" oneof:"format"`
	YAML conga.OptionalFlag[bool] `name:"yaml" oneof:"format"`
	Text conga.OptionalFlag[bool] `name:"text" oneof:"format"`
}

type oneOfFeatureSet struct {
	JSON bool `help:"Enable the JSON format"`
	YAML bool `help:"Enable the YAML format"`
}

type OneOfGatedCLI struct {
	noopRunner

	Features conga.Features[oneOfFeatureSet] `flag:"feature-gates"`

	JSON conga.OptionalFlag[bool] `name:"json"    oneof:"format"`
	YAML conga.OptionalFlag[bool] `feature:"yaml" name:"yaml"    oneof:"format"`
}

type OneOfAllGatedCLI struct {
	noopRunner

	Features conga.Features[oneOfFeatureSet] `flag:"feature-gates"`

	JSON conga.OptionalFlag[bool] `feature:"json" name:"json" oneof:"format"`
	YAML conga.OptionalFlag[bool] `feature:"yaml" name:"yaml" oneof:"format"`
}

func TestOneOf_MissingGroupOmitsDeprecatedMember(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfDeprecatedCLI]().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "flag --count is required", err.Error())
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestOneOf_MissingGroupNamesEveryMemberWhenAllDeprecated(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfAllDeprecatedCLI]().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "one of --replicas or --count is required", err.Error())
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestOneOf_MissingGroupNamesOnlyDeprecatedMemberWhenReplacementHidden(t *testing.T) {
	t.Parallel()

	var (
		buffer   bytes.Buffer
		exitCode = -1
	)

	app := conga.New[OneOfHiddenCurrentCLI]().
		Name("app").
		Args([]string{}).
		Stderr(&buffer).
		ExitFunc(func(code int) { exitCode = code })

	err := app.RunContext(t.Context())
	app.Exit(err)

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "flag --legacy is required", err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 2, exitCode)
	assert.Equal(t,
		"app: error: flag --legacy is required\n\n"+
			"Usage:\n"+
			"  app --legacy\n\n"+
			"Run 'app --help' for more information.\n",
		buffer.String(),
	)
	assert.NotContains(t, buffer.String(), "--secret")
}

func TestOneOf_MissingGroup(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfCLI]().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "one of --json or --yaml is required", err.Error())
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestOneOf_OneSupplied(t *testing.T) {
	t.Parallel()

	cli := new(OneOfCLI)
	app := conga.New(cli).Args([]string{"--json"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.True(t, cli.JSON.IsSet())
	assert.True(t, cli.JSON.Changed())
	assert.False(t, cli.YAML.IsSet())
	assert.False(t, cli.YAML.Changed())
}

func TestOneOf_Conflict(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfCLI]().Args([]string{"--json", "--yaml"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "flags --json and --yaml are mutually exclusive", err.Error())
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestOneOf_ThreeMemberConflict(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfThreeCLI]().Args([]string{"--json", "--yaml"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "flags --json and --yaml are mutually exclusive", err.Error())
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestOneOf_GatedMembers(t *testing.T) {
	t.Parallel()

	t.Run("pruned member leaves a single-member group", func(t *testing.T) {
		t.Parallel()

		app := conga.New[OneOfGatedCLI]().
			EnableFeatures().
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "flag --json is required", err.Error())
	})

	t.Run("enabling the gate restores the alternation", func(t *testing.T) {
		t.Parallel()

		app := conga.New[OneOfGatedCLI]().
			EnableFeatures().
			Args([]string{"--feature-gates", "yaml=true"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "one of --json or --yaml is required", err.Error())
	})

	t.Run("all members pruned skips the group", func(t *testing.T) {
		t.Parallel()

		app := conga.New[OneOfAllGatedCLI]().
			EnableFeatures().
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
	})
}

func TestOneOf_SingleMemberRejected(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfSingleCLI]().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `struct OneOfSingleCLI field JSON: oneof group "format" has only one member (--json)`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `use RequiredFlag for a single mandatory flag`, errlines.Hint(err))
}

func TestOneOf_SingleMemberCounterRequiresOccurrence(t *testing.T) {
	t.Parallel()

	t.Run("missing counter fails", func(t *testing.T) {
		t.Parallel()

		app := conga.New[OneOfSingleCounterCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "flag --verbose is required", err.Error())
		assertx.ErrorAs[*conga.UsageError](t, err)
	})

	t.Run("supplied counter runs", func(t *testing.T) {
		t.Parallel()

		app := conga.New[OneOfSingleCounterCLI]().Args([]string{"-v"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
	})
}

func TestOneOf_CounterMember(t *testing.T) {
	t.Parallel()

	cli := new(OneOfCounterCLI)
	app := conga.New(cli).Args([]string{"--json"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, 1, cli.JSON.Get())
	assert.True(t, cli.JSON.Changed())
	assert.False(t, cli.YAML.IsSet())
}

func TestOneOf_EnvCounts(t *testing.T) {
	t.Setenv("CONGA_TEST_ONEOF_JSON", "true")

	cli := new(OneOfEnvCLI)
	app := conga.New(cli).Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.True(t, cli.JSON.Changed())
	assert.False(t, cli.YAML.Changed())
}

func TestOneOf_EnvAndCLIConflict(t *testing.T) {
	t.Setenv("CONGA_TEST_ONEOF_YAML", "true")

	app := conga.New[OneOfEnvCLI]().Args([]string{"--json"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "flags --json and --yaml are mutually exclusive", err.Error())
	assert.Equal(t, []string{"--yaml: environment variable CONGA_TEST_ONEOF_YAML"}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t,
		"flags --json and --yaml are mutually exclusive\n"+
			"  from: --yaml: environment variable CONGA_TEST_ONEOF_YAML",
		conga.DiagnosticOf(err).Render(),
	)
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestOneOf_ConfigCounts(t *testing.T) {
	t.Parallel()

	cli := new(OneOfConfigCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"json": true}`))).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.True(t, cli.JSON.Changed())
	assert.False(t, cli.YAML.Changed())
}

func TestOneOf_HiddenMemberSatisfiesGroup(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfHiddenCLI]().Args([]string{"--text"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
}

func TestOneOf_MissingLeavesOutHiddenMembers(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfHiddenCLI]().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "one of --json or --yaml is required", err.Error())
}

func TestOneOf_MissingNamesHiddenMembersWhenAllHidden(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfAllHiddenCLI]().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "one of --json or --yaml is required", err.Error())
}

func TestOneOf_MissingLeavesOutDeprecatedMemberWhenAllHidden(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfAllHiddenDeprecatedCLI]().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "flag --json is required", err.Error())
}

func TestOneOf_AncestorGroupEnforced(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfRootCLI]().Args([]string{"sub"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "one of --json or --yaml is required", err.Error())
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestOneOf_AncestorGroupSatisfied(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfRootCLI]().Args([]string{"--json", "sub"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
}

func TestOneOf_GroupsScopedPerCommand(t *testing.T) {
	t.Parallel()

	t.Run("one member per command satisfies both groups", func(t *testing.T) {
		t.Parallel()

		app := conga.New[OneOfScopedRootCLI]().Args([]string{"--root-json", "sub", "--leaf-yaml"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
	})

	t.Run("leaf group missing is reported independently", func(t *testing.T) {
		t.Parallel()

		app := conga.New[OneOfScopedRootCLI]().Args([]string{"--root-json", "sub"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "one of --leaf-json or --leaf-yaml is required", err.Error())
	})

	t.Run("root group conflict does not involve leaf members", func(t *testing.T) {
		t.Parallel()

		app := conga.New[OneOfScopedRootCLI]().Args([]string{"--root-json", "--root-yaml", "sub", "--leaf-json"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "flags --root-json and --root-yaml are mutually exclusive", err.Error())
	})

	t.Run("leaf group conflict does not involve root members", func(t *testing.T) {
		t.Parallel()

		app := conga.New[OneOfScopedRootCLI]().Args([]string{"--root-json", "sub", "--leaf-json", "--leaf-yaml"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "flags --leaf-json and --leaf-yaml are mutually exclusive", err.Error())
	})
}

func TestOneOf_RequiredFlagAndGroupErrorsAreReportedTogether(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfRequiredCLI]().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "flag --key is required\none of --json or --yaml is required", err.Error())
}

func TestOneOf_WhyReportsMissingGroup(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[OneOfCLI]().
		EnableWhy().
		Stdout(&buffer).
		Args([]string{"--why"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "one of --json or --yaml is required", err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t,
		"Value provenance for \"app\":\n\n"+
			"  FLAG     VALUE   SOURCE   ENV   CONFIG PATH\n"+
			"  --json           unset    -     json\n"+
			"  --yaml           unset    -     yaml\n",
		buffer.String(),
	)
}

func TestOneOf_WhyRendersOnConflict(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[OneOfCLI]().
		EnableWhy().
		Stdout(&buffer).
		Args([]string{"--why", "--json", "--yaml"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "flags --json and --yaml are mutually exclusive", err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t,
		"Value provenance for \"app\":\n\n"+
			"  FLAG     VALUE   SOURCE   ENV   CONFIG PATH\n"+
			"  --json   true    cli      -     json\n"+
			"  --yaml   true    cli      -     yaml\n",
		buffer.String(),
	)
}

func TestOneOf_ExplicitFalseSatisfiesGroup(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfCLI]().Args([]string{"--json=false"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
}

func TestOneOf_ExplicitFalseConflictsWithSibling(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfCLI]().Args([]string{"--json=false", "--yaml"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "flags --json and --yaml are mutually exclusive", err.Error())
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestOneOf_CounterZeroSatisfiesGroup(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfCounterCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"json": 0}`))).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
}

func TestOneOf_CounterZeroConflictsWithSibling(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"json": 0}`)
	app := conga.New[OneOfCounterCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{"--yaml"})

	err := app.RunContext(t.Context())

	wantOrigin := `--json: config key "json" in config file "` + configPath + `", line 1, column 10`

	assert.Error(t, err)
	assert.Equal(t, `flags --json and --yaml are mutually exclusive`, err.Error())
	assert.Equal(t, []string{wantOrigin}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t,
		"flags --json and --yaml are mutually exclusive\n"+
			"  from: "+wantOrigin,
		conga.DiagnosticOf(err).Render(),
	)
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestOneOf_EmptyStringSatisfiesGroup(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfStringCLI]().Args([]string{"--format="})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
}

func TestOneOf_EmptyStringConflictsWithSibling(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfStringCLI]().Args([]string{"--format=", "--mode=json"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "flags --format and --mode are mutually exclusive", err.Error())
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestOneOf_NegatedBoolSatisfiesGroup(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfNegatableCLI]().Args([]string{"--no-color"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
}

func TestOneOf_NegatedBoolConflictsWithSibling(t *testing.T) {
	t.Parallel()

	app := conga.New[OneOfNegatableCLI]().Args([]string{"--no-color", "--plain"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "flags --no-color and --plain are mutually exclusive", err.Error())
	assertx.ErrorAs[*conga.UsageError](t, err)
}
