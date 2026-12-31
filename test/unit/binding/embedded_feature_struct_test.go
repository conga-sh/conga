package binding_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/test/unit/binding/internal/featurelib"
)

var (
	//go:embed testdata/help/embedded_features.golden
	goldenHelpEmbeddedFeatures string

	//go:embed testdata/why/embedded_features.golden
	goldenWhyEmbeddedFeatures string
)

type featureCore struct {
	Fast  bool `default:"false" help:"Fast path"`
	Trace uint `default:"1"     enum:"1,2"       help:"Trace level"`
}

type featureMiddle struct {
	featureCore

	Retries int `enum:"1,2,3" help:"Retry level"`
}

type featureOuter struct {
	featureMiddle

	Cache bool `help:"Cache results"`
}

type embeddedDeepFeatureSet struct {
	featureOuter

	Audit bool `help:"Audit logging"`
}

type featureEnvCore struct {
	Fast bool `env:"CONGA_TEST_EMBED_FEAT_FAST" help:"Fast path"`
}

type featureEnvSet struct {
	featureEnvCore

	Cache bool `help:"Cache results"`
}

type FeatureCore struct {
	Fast  bool `default:"false" help:"Fast path"`
	Trace uint `default:"1"     enum:"1,2"       help:"Trace level"`
}

type FeatureMiddle struct {
	FeatureCore

	Retries int `enum:"1,2,3" help:"Retry level"`
}

type FeatureOuter struct {
	FeatureMiddle

	Cache bool `help:"Cache results"`
}

type ExportedFeatureSet struct {
	FeatureOuter

	Audit bool `help:"Audit logging"`
}

type embeddedFeatureCLICLI struct {
	noopRunner

	Features conga.Features[embeddedDeepFeatureSet] `config:"features" flag:"feature"`
	Turbo    conga.OptionalFlag[bool]               `feature:"fast"    help:"Turbo mode"`
}

type embeddedFeatureCombinedEnvCLI struct {
	noopRunner

	Features conga.Features[embeddedDeepFeatureSet] `env:"CONGA_TEST_EMBED_FEATURES" flag:"feature"`
}

type embeddedFeatureEnvPrefixCLI struct {
	noopRunner

	Features conga.Features[embeddedDeepFeatureSet] `envprefix:"CONGA_TEST_EMBED_F_" flag:"feature"`
}

type embeddedFeatureFieldEnvCLI struct {
	noopRunner

	Features conga.Features[featureEnvSet] `flag:"feature"`
}

type exportedEmbeddedFeatureCLI struct {
	noopRunner

	Features conga.Features[ExportedFeatureSet] `flag:"feature"`
}

func TestEmbeddedFeatureStruct_BindsPromotedFields(t *testing.T) {
	t.Parallel()

	t.Run("command line sets all embedded and sibling features", func(t *testing.T) {
		t.Parallel()

		cli := new(embeddedFeatureCLICLI)
		app := conga.New(cli).
			EnableFeatures().
			Args([]string{"--feature", "fast=true,trace=2,retries=3,cache=true,audit=true"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		got := cli.Features.Get()
		assert.True(t, got.Fast)
		assert.Equal(t, uint(2), got.Trace)
		assert.Equal(t, 3, got.Retries)
		assert.True(t, got.Cache)
		assert.True(t, got.Audit)
	})

	t.Run("command line sets only first innermost feature without corrupting sibling", func(t *testing.T) {
		t.Parallel()

		cli := new(embeddedFeatureCLICLI)
		app := conga.New(cli).
			EnableFeatures().
			Args([]string{"--feature", "fast=true"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		got := cli.Features.Get()
		assert.True(t, got.Fast)
		assert.Equal(t, uint(1), got.Trace)
		assert.Equal(t, 0, got.Retries)
		assert.False(t, got.Cache)
		assert.False(t, got.Audit)
	})

	t.Run("config file", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, `{"features":{"fast":true,"trace":2,"retries":3,"cache":true,"audit":true}}`)

		cli := new(embeddedFeatureCLICLI)
		app := conga.New(cli).
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		got := cli.Features.Get()
		assert.True(t, got.Fast)
		assert.Equal(t, uint(2), got.Trace)
		assert.Equal(t, 3, got.Retries)
		assert.True(t, got.Cache)
		assert.True(t, got.Audit)
	})

	t.Run("defaults", func(t *testing.T) {
		t.Parallel()

		cli := new(embeddedFeatureCLICLI)
		app := conga.New(cli).
			EnableFeatures().
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		got := cli.Features.Get()
		assert.False(t, got.Fast)
		assert.Equal(t, uint(1), got.Trace)
		assert.Equal(t, 0, got.Retries)
		assert.False(t, got.Cache)
		assert.False(t, got.Audit)
	})

	t.Run("exported embed", func(t *testing.T) {
		t.Parallel()

		cli := new(exportedEmbeddedFeatureCLI)
		app := conga.New(cli).
			EnableFeatures().
			Args([]string{"--feature", "fast=true,trace=2,retries=3,cache=true,audit=true"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		got := cli.Features.Get()
		assert.True(t, got.Fast)
		assert.Equal(t, uint(2), got.Trace)
		assert.Equal(t, 3, got.Retries)
		assert.True(t, got.Cache)
		assert.True(t, got.Audit)
	})
}

func TestEmbeddedFeatureStruct_BindsPromotedFields_Sequential(t *testing.T) {
	t.Run("combined env", func(t *testing.T) {
		t.Setenv("CONGA_TEST_EMBED_FEATURES", "fast=true,trace=2,retries=3,cache=true,audit=true")

		cli := new(embeddedFeatureCombinedEnvCLI)
		app := conga.New(cli).
			EnableFeatures().
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		got := cli.Features.Get()
		assert.True(t, got.Fast)
		assert.Equal(t, uint(2), got.Trace)
		assert.Equal(t, 3, got.Retries)
		assert.True(t, got.Cache)
		assert.True(t, got.Audit)
	})

	t.Run("envprefix", func(t *testing.T) {
		t.Setenv("CONGA_TEST_EMBED_F_FAST", "true")
		t.Setenv("CONGA_TEST_EMBED_F_TRACE", "2")
		t.Setenv("CONGA_TEST_EMBED_F_RETRIES", "3")
		t.Setenv("CONGA_TEST_EMBED_F_CACHE", "true")
		t.Setenv("CONGA_TEST_EMBED_F_AUDIT", "true")

		cli := new(embeddedFeatureEnvPrefixCLI)
		app := conga.New(cli).
			EnableFeatures().
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		got := cli.Features.Get()
		assert.True(t, got.Fast)
		assert.Equal(t, uint(2), got.Trace)
		assert.Equal(t, 3, got.Retries)
		assert.True(t, got.Cache)
		assert.True(t, got.Audit)
	})

	t.Run("field env tag inside embed", func(t *testing.T) {
		t.Setenv("CONGA_TEST_EMBED_FEAT_FAST", "true")

		cli := new(embeddedFeatureFieldEnvCLI)
		app := conga.New(cli).
			EnableFeatures().
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		got := cli.Features.Get()
		assert.True(t, got.Fast)
		assert.False(t, got.Cache)
	})
}

func TestEmbeddedFeatureStruct_GatesFlag(t *testing.T) {
	t.Parallel()

	t.Run("accepted when embedded feature is on", func(t *testing.T) {
		t.Parallel()

		cli := new(embeddedFeatureCLICLI)
		app := conga.New(cli).
			EnableFeatures().
			Args([]string{"--feature", "fast=true", "--turbo"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Turbo.Get())
	})

	t.Run("rejected when embedded feature is off", func(t *testing.T) {
		t.Parallel()

		app := conga.New[embeddedFeatureCLICLI]().
			EnableFeatures().
			Args([]string{"--turbo"})

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `flag --turbo requires feature "fast"`)
	})
}

func TestEmbeddedFeatureStruct_ListsFeaturesInDeclarationOrder(t *testing.T) {
	t.Parallel()

	t.Run("help Features section", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		app := conga.New[embeddedFeatureCLICLI]().
			Name("app").
			EnableFeatures().
			Stdout(&stdoutBuffer).
			Args([]string{"--help"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpEmbeddedFeatures, stdoutBuffer.String())
	})

	t.Run("why report", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		app := conga.New[embeddedFeatureCLICLI]().
			Name("app").
			EnableFeatures().
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--why"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyEmbeddedFeatures, stdoutBuffer.String())
	})
}

func TestEmbeddedFeatureStruct_CompletesFeatureKeys(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	app := conga.New[embeddedFeatureCLICLI]().
		Name("app").
		EnableFeatures().
		EnableCompletion().
		Stdout(&stdoutBuffer).
		Args([]string{"__complete", "fish", "--feature", ""})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)

	output := strings.TrimSpace(stdoutBuffer.String())
	// featureValueDomains returns a map, so completion lists keys in sorted order.
	expected := strings.Join([]string{
		"audit=\tAudit logging",
		"cache=\tCache results",
		"fast=\tFast path",
		"retries=\tRetry level",
		"trace=\tTrace level",
	}, "\n")
	assert.Equal(t, expected, output)
}

type dupEmbedExtra struct {
	Fast bool
}

type dupOuterAndEmbed struct {
	dupEmbedExtra

	Fast bool
}

type dupOuterAndEmbedCLI struct {
	noopRunner

	Features conga.Features[dupOuterAndEmbed] `flag:"feature"`
}

type dupFirstEmbed struct {
	Fast bool
}

type dupSecondEmbed struct {
	Fast bool
}

type dupTwoEmbeds struct {
	dupFirstEmbed
	dupSecondEmbed
}

type dupTwoEmbedsCLI struct {
	noopRunner

	Features conga.Features[dupTwoEmbeds] `flag:"feature"`
}

type stagedEmbed struct {
	Slow bool
}

type stagedFeatureSet struct {
	stagedEmbed

	Alpha bool `stage:"alpha"`
}

type stagedFeatureCLI struct {
	noopRunner

	Features conga.Features[stagedFeatureSet] `flag:"feature"`
}

type taggedEmbedSet struct {
	dupEmbedExtra `help:"x"`
}

type taggedEmbedCLI struct {
	noopRunner

	Features conga.Features[taggedEmbedSet] `flag:"feature"`
}

type badTypeEmbed struct {
	Name string
}

type badTypeFeatureSet struct {
	badTypeEmbed
}

type badTypeFeatureCLI struct {
	noopRunner

	Features conga.Features[badTypeFeatureSet] `flag:"feature"`
}

type noEnumEmbed struct {
	Level int
}

type noEnumFeatureSet struct {
	noEnumEmbed
}

type noEnumFeatureCLI struct {
	noopRunner

	Features conga.Features[noEnumFeatureSet] `flag:"feature"`
}

type envInsideEmbed struct {
	Fast bool `env:"CONGA_TEST_CONFLICT_FAST"`
}

type envInsideFeatureSet struct {
	envInsideEmbed
}

type envInsideFeatureCLI struct {
	noopRunner

	Features conga.Features[envInsideFeatureSet] `env:"CONGA_TEST_ALL_FEATURES" flag:"feature"`
}

type ptrExtra struct {
	Fast bool
}

type PtrExtra struct {
	Fast bool
}

type unexportedPtrEmbedSet struct {
	*ptrExtra
}

type unexportedPtrEmbedCLI struct {
	noopRunner

	Features conga.Features[unexportedPtrEmbedSet] `flag:"feature"`
}

type exportedPtrEmbedSet struct {
	*PtrExtra
}

type exportedPtrEmbedCLI struct {
	noopRunner

	Features conga.Features[exportedPtrEmbedSet] `flag:"feature"`
}

type OneCont struct {
	conga.OptionalFlag[bool]
}

type oneCont struct {
	conga.OptionalFlag[bool]
}

type exportedContainerEmbedSet struct {
	OneCont
}

type exportedContainerEmbedCLI struct {
	noopRunner

	Features conga.Features[exportedContainerEmbedSet] `flag:"feature"`
}

type unexportedContainerEmbedSet struct {
	oneCont
}

type unexportedContainerEmbedCLI struct {
	noopRunner

	Features conga.Features[unexportedContainerEmbedSet] `flag:"feature"`
}

type pointerContainerEmbedSet struct {
	*conga.OptionalFlag[bool]
}

type pointerContainerEmbedCLI struct {
	noopRunner

	Features conga.Features[pointerContainerEmbedSet] `flag:"feature"`
}

type foreignTagEmbedSet struct {
	dupEmbedExtra `json:",inline"`
}

type foreignTagEmbedCLI struct {
	noopRunner

	Features conga.Features[foreignTagEmbedSet] `flag:"feature"`
}

type unknownTagEmbedSet struct {
	dupEmbedExtra `foo:"x"`
}

type unknownTagEmbedCLI struct {
	noopRunner

	Features conga.Features[unknownTagEmbedSet] `flag:"feature"`
}

type malformedTagEmbedSet struct {
	dupEmbedExtra `bad` //nolint:govet,tagalign // intentionally malformed tag to test schema rejection
}

type malformedTagEmbedCLI struct {
	noopRunner

	Features conga.Features[malformedTagEmbedSet] `flag:"feature"`
}

type stateOnlyEmbed struct {
	count int
}

type stateOnlyFeatureSet struct {
	stateOnlyEmbed

	Fast bool
}

type stateOnlyFeatureCLI struct {
	noopRunner

	Features conga.Features[stateOnlyFeatureSet] `flag:"feature"`
}

func TestEmbeddedFeatureStruct_SchemaErrors(t *testing.T) {
	t.Parallel()

	t.Run("outer and embedded field with one name", func(t *testing.T) {
		t.Parallel()

		app := conga.New[dupOuterAndEmbedCLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, `struct dupOuterAndEmbed field Fast: duplicate feature "fast"`, "already declared by field dupEmbedExtra.Fast", "")
	})

	t.Run("two embeds with one name", func(t *testing.T) {
		t.Parallel()

		app := conga.New[dupTwoEmbedsCLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, `struct dupTwoEmbeds field dupSecondEmbed.Fast: duplicate feature "fast"`, "already declared by field dupFirstEmbed.Fast", "")
	})

	t.Run("missing stage inside embed", func(t *testing.T) {
		t.Parallel()

		app := conga.New[stagedFeatureCLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, "struct stagedFeatureSet field stagedEmbed.Slow: feature field slow does not declare the stage tag", "", "declare stage on every feature field or on none")
	})

	t.Run("CONGA tag on embed", func(t *testing.T) {
		t.Parallel()

		app := conga.New[taggedEmbedCLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, `struct taggedEmbedSet field dupEmbedExtra: tag "help" is invalid on embedded struct`, `tag "help" is only valid on flags, positional arguments, config file flags, Features containers, feature fields, and trailing-argument collectors`, "")
	})

	t.Run("bad field type inside embed", func(t *testing.T) {
		t.Parallel()

		app := conga.New[badTypeFeatureCLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, "struct badTypeFeatureSet field badTypeEmbed.Name: feature fields must be a bool or an integer, got string", "", "")
	})

	t.Run("integer without enum inside embed", func(t *testing.T) {
		t.Parallel()

		app := conga.New[noEnumFeatureCLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, `struct noEnumFeatureSet field noEnumEmbed.Level: feature "level" is an integer feature and requires an enum tag listing its positive levels`, "", "")
	})

	t.Run("field env inside embed with container env", func(t *testing.T) {
		t.Parallel()

		app := conga.New[envInsideFeatureCLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, `struct envInsideFeatureCLI field Features: feature field envInsideEmbed.Fast tag "env" conflicts with the Features container's "env" tag`, "", `use "envprefix" on the Features container for per-feature variables`)
	})

	t.Run("unexported embedded struct pointer", func(t *testing.T) {
		t.Parallel()

		app := conga.New[unexportedPtrEmbedCLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, "struct unexportedPtrEmbedSet field ptrExtra: struct embedded in a feature struct must be embedded by value", "", "")
	})

	t.Run("exported embedded struct pointer", func(t *testing.T) {
		t.Parallel()

		app := conga.New[exportedPtrEmbedCLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, "struct exportedPtrEmbedSet field PtrExtra: struct embedded in a feature struct must be embedded by value", "", "")
	})

	t.Run("exported embedded container wrapper", func(t *testing.T) {
		t.Parallel()

		app := conga.New[exportedContainerEmbedCLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, "struct exportedContainerEmbedSet field OneCont: feature fields must be a bool or an integer, got binding_test.OneCont", "", "")
	})

	t.Run("unexported embedded container wrapper", func(t *testing.T) {
		t.Parallel()

		app := conga.New[unexportedContainerEmbedCLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, "struct unexportedContainerEmbedSet field oneCont.OptionalFlag: feature fields must be a bool or an integer, got conga.OptionalFlag[bool]", "", "")
	})

	t.Run("embedded pointer to container", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerContainerEmbedCLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, "struct pointerContainerEmbedSet field OptionalFlag: struct embedded in a feature struct must be embedded by value", "", "")
	})
}

func TestEmbeddedFeatureStruct_EmbedTagsAndStateOnlyEmbed(t *testing.T) {
	t.Parallel()

	t.Run("foreign tag passes", func(t *testing.T) {
		t.Parallel()

		cli := new(foreignTagEmbedCLI)
		app := conga.New(cli).EnableFeatures().Args([]string{"--feature", "fast=true"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Features.Get().Fast)
	})

	t.Run("unknown tag rejected with AllowTags hint", func(t *testing.T) {
		t.Parallel()

		app := conga.New[unknownTagEmbedCLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, `struct unknownTagEmbedSet field dupEmbedExtra: unknown struct tag "foo"`, "", `use app.AllowTags("foo") to permit external tags`)
	})

	t.Run("unknown tag allowed after AllowTags", func(t *testing.T) {
		t.Parallel()

		cli := new(unknownTagEmbedCLI)
		app := conga.New(cli).EnableFeatures().AllowTags("foo").Args([]string{"--feature", "fast=true"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Features.Get().Fast)
	})

	t.Run("malformed tag rejected", func(t *testing.T) {
		t.Parallel()

		app := conga.New[malformedTagEmbedCLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, `struct malformedTagEmbedSet field dupEmbedExtra: malformed struct tag "bad"`, "", "")
	})

	t.Run("embed with no exported fields stays usable as state", func(t *testing.T) {
		t.Parallel()

		cli := new(stateOnlyFeatureCLI)
		cli.Features.Get().count = 42

		app := conga.New(cli).EnableFeatures().Args([]string{"--feature", "fast=true"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Features.Get().Fast)
		assert.Equal(t, 42, cli.Features.Get().count)
	})
}

type unexpFlagAlias = conga.OptionalFlag[bool]

type unexpAliasContainerSet struct {
	unexpFlagAlias

	Fast bool
}

type unexpAliasContainerCLI struct {
	noopRunner

	Features conga.Features[unexpAliasContainerSet] `flag:"feature"`
}

type embeddedFeatureDocCLI struct {
	noopRunner

	Features conga.Features[embeddedDeepFeatureSet] `config:"features" flag:"feature"`
}

func (c *embeddedFeatureDocCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	section := document.From("bootstrap").Section("features")
	section.Bool("fast", true)
	section.Uint("trace", uint(2))
	section.Int("retries", 3)
	section.Bool("cache", true)
	section.Bool("audit", true)
	handle.SetConfig(document)

	return nil
}

type crossPkgEmbeddedFeatureCLI struct {
	noopRunner

	Features conga.Features[featurelib.CrossPkgFeatures] `flag:"feature"`
}

func TestEmbeddedFeatureStruct_AdditionalShapes(t *testing.T) {
	t.Parallel()

	t.Run("unexported alias to container is silently ignored", func(t *testing.T) {
		t.Parallel()

		cli := new(unexpAliasContainerCLI)
		app := conga.New(cli).
			EnableFeatures().
			Args([]string{"--feature", "fast=true"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Features.Get().Fast)

		rejectApp := conga.New[unexpAliasContainerCLI]().
			EnableFeatures().
			Args([]string{"--feature", "optional-flag=true"})

		rejectErr := rejectApp.RunContext(t.Context())

		assertUsageError(t, rejectErr, `unknown feature "optional-flag"`)
	})

	t.Run("ConfigDocument sets embedded features", func(t *testing.T) {
		t.Parallel()

		cli := new(embeddedFeatureDocCLI)
		app := conga.New(cli).
			EnableFeatures().
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		got := cli.Features.Get()
		assert.True(t, got.Fast)
		assert.Equal(t, uint(2), got.Trace)
		assert.Equal(t, 3, got.Retries)
		assert.True(t, got.Cache)
		assert.True(t, got.Audit)
		assert.Equal(t, conga.SourceConfig, cli.Features.Source())
	})

	t.Run("cross-package unexported embed binds promoted fields", func(t *testing.T) {
		t.Parallel()

		cli := new(crossPkgEmbeddedFeatureCLI)
		app := conga.New(cli).
			EnableFeatures().
			Args([]string{"--feature", "fast=true,cache=true"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		got := cli.Features.Get()
		assert.True(t, got.Fast)
		assert.True(t, got.Cache)
	})
}
