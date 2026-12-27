package render_test

import (
	"bytes"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/predict"
)

type predictedFormat string

func (predictedFormat) Predict() predict.Predictor {
	return predict.Values("alpha", "beta")
}

type predictedEqualsValue string

func (predictedEqualsValue) Predict() predict.Predictor {
	return predict.Values("a=1", "a=2").NoSpace().KeepOrder()
}

type flagValueFormsCLI struct {
	noopRunner

	Verbose   conga.Counter                                  `short:"v"`
	Format    conga.OptionalFlag[string]                     `enum:"json,yaml"    short:"f"`
	Tags      conga.OptionalFlag[[]string]                   `enum:"api,cli,docs" short:"t"`
	Pred      conga.OptionalFlag[predictedFormat]            `short:"p"`
	PredSlice conga.OptionalFlag[[]predictedFormat]          `short:"s"`
	Labels    conga.OptionalFlag[map[string]bool]            `short:"l"`
	PredMap   conga.OptionalFlag[map[string]predictedFormat] `short:"m"`
	DryRun    conga.OptionalFlag[bool]                       `short:"b"`
	Color     conga.OptionalFlag[bool]                       `negatable:"true"`
}

// Matrix A: flag value completion across shapes and invocation forms at the
// root command. Dimensions:
//   - Field shape: enum string, enum []string, Predict scalar, Predict []T
//     (no enum), map[string]bool, map[string]Predict, bool, negatable bool,
//     Counter.
//   - Form: --flag "", --flag=, -f "", -f=, -vf "", -vf= (where v is a
//     Counter), plus -fj (short attached prefix matching no enum value).
//   - Command position: root (subcommand and implicit subcommand are covered by
//     TestCompletion_FlagValuePositions).
func TestCompletion_FlagValueForms(t *testing.T) {
	t.Parallel()

	enumItems := func(prefix string) string {
		if prefix == "" {
			return `{"candidates":[{"value":"json","display":"json","tag":"values"},{"value":"yaml","display":"yaml","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		}

		return `{"candidates":[{"value":"` + prefix + `json","display":"json","tag":"values"},{"value":"` + prefix + `yaml","display":"yaml","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
	}

	sliceItems := func(prefix string) string {
		if prefix == "" {
			return `{"candidates":[{"value":"api","display":"api","tag":"values"},{"value":"cli","display":"cli","tag":"values"},{"value":"docs","display":"docs","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		}

		return `{"candidates":[{"value":"` + prefix + `api","display":"api","tag":"values"},{"value":"` + prefix + `cli","display":"cli","tag":"values"},{"value":"` + prefix + `docs","display":"docs","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
	}

	predItems := func(prefix string) string {
		if prefix == "" {
			return `{"candidates":[{"value":"alpha","display":"alpha","tag":"values"},{"value":"beta","display":"beta","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		}

		return `{"candidates":[{"value":"` + prefix + `alpha","display":"alpha","tag":"values"},{"value":"` + prefix + `beta","display":"beta","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
	}

	mapBoolItems := func(prefix string) string {
		if prefix == "" {
			return `{"candidates":[{"value":"a=true","display":"true","tag":"values"},{"value":"a=false","display":"false","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"<key>=<value>"}`
		}

		return `{"candidates":[{"value":"` + prefix + `a=true","display":"true","tag":"values"},{"value":"` + prefix + `a=false","display":"false","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"<key>=<value>"}`
	}

	mapPredItems := func(prefix string) string {
		if prefix == "" {
			return `{"candidates":[{"value":"k=alpha","display":"alpha","tag":"values"},{"value":"k=beta","display":"beta","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"<key>=<value>"}`
		}

		return `{"candidates":[{"value":"` + prefix + `k=alpha","display":"alpha","tag":"values"},{"value":"` + prefix + `k=beta","display":"beta","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"<key>=<value>"}`
	}

	const (
		emptyResult = `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		boolEqual   = `{"candidates":[{"value":"-b=true","display":"true","tag":"values"},{"value":"-b=false","display":"false","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		boolLong    = `{"candidates":[{"value":"--dry-run=true","display":"true","tag":"values"},{"value":"--dry-run=false","display":"false","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		boolCluster = `{"candidates":[{"value":"-vb=true","display":"true","tag":"values"},{"value":"-vb=false","display":"false","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		colorLong   = `{"candidates":[{"value":"--color=true","display":"true","tag":"values"},{"value":"--color=false","display":"false","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
	)

	cases := []struct {
		name     string
		words    []string
		expected string
	}{
		{name: "enum string long separate", words: []string{"--format", ""}, expected: enumItems("")},
		{name: "enum string long attached", words: []string{"--format="}, expected: enumItems("--format=")},
		{name: "enum string short separate", words: []string{"-f", ""}, expected: enumItems("")},
		{name: "enum string short attached", words: []string{"-f="}, expected: enumItems("-f=")},
		{name: "enum string cluster separate", words: []string{"-vf", ""}, expected: enumItems("")},
		{name: "enum string cluster attached", words: []string{"-vf="}, expected: enumItems("-vf=")},
		{name: "enum string short prefix offers nothing", words: []string{"-fj"}, expected: emptyResult},

		{name: "enum slice long separate", words: []string{"--tags", ""}, expected: sliceItems("")},
		{name: "enum slice long attached", words: []string{"--tags="}, expected: sliceItems("--tags=")},
		{name: "enum slice short separate", words: []string{"-t", ""}, expected: sliceItems("")},
		{name: "enum slice short attached", words: []string{"-t="}, expected: sliceItems("-t=")},
		{name: "enum slice cluster separate", words: []string{"-vt", ""}, expected: sliceItems("")},
		{name: "enum slice cluster attached", words: []string{"-vt="}, expected: sliceItems("-vt=")},

		{name: "predict scalar long separate", words: []string{"--pred", ""}, expected: predItems("")},
		{name: "predict scalar long attached", words: []string{"--pred="}, expected: predItems("--pred=")},
		{name: "predict scalar short separate", words: []string{"-p", ""}, expected: predItems("")},
		{name: "predict scalar short attached", words: []string{"-p="}, expected: predItems("-p=")},
		{name: "predict scalar cluster separate", words: []string{"-vp", ""}, expected: predItems("")},
		{name: "predict scalar cluster attached", words: []string{"-vp="}, expected: predItems("-vp=")},

		{name: "predict slice long separate", words: []string{"--pred-slice", ""}, expected: predItems("")},
		{name: "predict slice long attached", words: []string{"--pred-slice="}, expected: predItems("--pred-slice=")},
		{name: "predict slice short separate", words: []string{"-s", ""}, expected: predItems("")},
		{name: "predict slice short attached", words: []string{"-s="}, expected: predItems("-s=")},
		{name: "predict slice cluster separate", words: []string{"-vs", ""}, expected: predItems("")},
		{name: "predict slice cluster attached", words: []string{"-vs="}, expected: predItems("-vs=")},

		{name: "map bool long separate", words: []string{"--labels", "a="}, expected: mapBoolItems("")},
		{name: "map bool long attached", words: []string{"--labels=a="}, expected: mapBoolItems("--labels=")},
		{name: "map bool short separate", words: []string{"-l", "a="}, expected: mapBoolItems("")},
		{name: "map bool short attached", words: []string{"-l=a="}, expected: mapBoolItems("-l=")},
		{name: "map bool cluster separate", words: []string{"-vl", "a="}, expected: mapBoolItems("")},
		{name: "map bool cluster attached", words: []string{"-vl=a="}, expected: mapBoolItems("-vl=")},

		{name: "map predict long separate", words: []string{"--pred-map", "k="}, expected: mapPredItems("")},
		{name: "map predict long attached", words: []string{"--pred-map=k="}, expected: mapPredItems("--pred-map=")},
		{name: "map predict short separate", words: []string{"-m", "k="}, expected: mapPredItems("")},
		{name: "map predict short attached", words: []string{"-m=k="}, expected: mapPredItems("-m=")},
		{name: "map predict cluster separate", words: []string{"-vm", "k="}, expected: mapPredItems("")},
		{name: "map predict cluster attached", words: []string{"-vm=k="}, expected: mapPredItems("-vm=")},

		{name: "bool long attached", words: []string{"--dry-run="}, expected: boolLong},
		{name: "bool short attached", words: []string{"-b="}, expected: boolEqual},
		{name: "bool cluster attached", words: []string{"-vb="}, expected: boolCluster},
		{name: "negatable long attached", words: []string{"--color="}, expected: colorLong},
		{name: "negatable negated attached", words: []string{"--no-color="}, expected: emptyResult},
		{name: "counter long attached", words: []string{"--verbose="}, expected: emptyResult},
		{name: "counter short attached", words: []string{"-v="}, expected: emptyResult},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var cli flagValueFormsCLI

			got := runCompleteExport(t, &cli, testCase.words...)

			assert.Equal(t, testCase.expected, got)
		})
	}
}

type flagValuePositionsCLI struct {
	Run    conga.Command[flagValuePositionsCmd] `implicit:"true"`
	Deploy conga.Command[flagValuePositionsCmd]
}

type flagValuePositionsCmd struct {
	noopRunner

	Format conga.OptionalFlag[string]          `enum:"json,yaml"    short:"f"`
	Tags   conga.OptionalFlag[[]string]        `enum:"api,cli,docs" short:"t"`
	Labels conga.OptionalFlag[map[string]bool] `short:"l"`
}

// Matrix A command positions: scalar, slice, and map flags on an explicit
// subcommand and on an unnamed implicit subcommand, both attached and as a
// pending separate value.
func TestCompletion_FlagValuePositions(t *testing.T) {
	t.Parallel()

	const (
		enumPending   = `{"candidates":[{"value":"json","display":"json","tag":"values"},{"value":"yaml","display":"yaml","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		enumAttached  = `{"candidates":[{"value":"--format=json","display":"json","tag":"values"},{"value":"--format=yaml","display":"yaml","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		slicePending  = `{"candidates":[{"value":"api","display":"api","tag":"values"},{"value":"cli","display":"cli","tag":"values"},{"value":"docs","display":"docs","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		sliceAttached = `{"candidates":[{"value":"--tags=api","display":"api","tag":"values"},{"value":"--tags=cli","display":"cli","tag":"values"},{"value":"--tags=docs","display":"docs","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		mapPending    = `{"candidates":[{"value":"a=true","display":"true","tag":"values"},{"value":"a=false","display":"false","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"<key>=<value>"}`
		mapAttached   = `{"candidates":[{"value":"--labels=a=true","display":"true","tag":"values"},{"value":"--labels=a=false","display":"false","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"<key>=<value>"}`
	)

	cases := []struct {
		name     string
		words    []string
		expected string
	}{
		{name: "implicit unnamed scalar pending", words: []string{"--format", ""}, expected: enumPending},
		{name: "implicit unnamed scalar attached", words: []string{"--format="}, expected: enumAttached},
		{name: "implicit unnamed slice pending", words: []string{"--tags", ""}, expected: slicePending},
		{name: "implicit unnamed slice attached", words: []string{"--tags="}, expected: sliceAttached},
		{name: "implicit unnamed map pending", words: []string{"--labels", "a="}, expected: mapPending},
		{name: "implicit unnamed map attached", words: []string{"--labels=a="}, expected: mapAttached},
		{name: "subcommand scalar pending", words: []string{"deploy", "--format", ""}, expected: enumPending},
		{name: "subcommand scalar attached", words: []string{"deploy", "--format="}, expected: enumAttached},
		{name: "subcommand slice pending", words: []string{"deploy", "--tags", ""}, expected: slicePending},
		{name: "subcommand slice attached", words: []string{"deploy", "--tags="}, expected: sliceAttached},
		{name: "subcommand map pending", words: []string{"deploy", "--labels", "a="}, expected: mapPending},
		{name: "subcommand map attached", words: []string{"deploy", "--labels=a="}, expected: mapAttached},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var cli flagValuePositionsCLI

			got := runCompleteExport(t, &cli, testCase.words...)

			assert.Equal(t, testCase.expected, got)
		})
	}
}

type sliceSeparatorsCLI struct {
	noopRunner

	Raw  conga.OptionalFlag[[]string] `enum:"api,cli,docs" sep:"none"`
	Semi conga.OptionalFlag[[]string] `enum:"api,cli,docs" sep:";"`
}

// Matrix A separator variants: sep:"none" treats the whole value as a single
// element, while sep:";" splits and excludes elements around ';'.
func TestCompletion_SliceSeparators(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		words    []string
		expected string
	}{
		{
			name:     "sep none offers enum on empty value",
			words:    []string{"--raw", ""},
			expected: `{"candidates":[{"value":"api","display":"api","tag":"values"},{"value":"cli","display":"cli","tag":"values"},{"value":"docs","display":"docs","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "sep none does not split on comma",
			words:    []string{"--raw", "api,"},
			expected: `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "sep none does not split on none",
			words:    []string{"--raw", "none"},
			expected: `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "sep semicolon excludes earlier elements",
			words:    []string{"--semi=api;cli;"},
			expected: `{"candidates":[{"value":"--semi=api;cli;docs","display":"docs","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var cli sliceSeparatorsCLI

			got := runCompleteExport(t, &cli, testCase.words...)

			assert.Equal(t, testCase.expected, got)
		})
	}
}

type repeatedCollectionsCLI struct {
	noopRunner

	Tags   conga.OptionalFlag[[]string]        `enum:"api,cli,docs" short:"t"`
	Labels conga.OptionalFlag[map[string]bool] `short:"l"`
}

// Matrix A repeated collection flags: values given through an earlier
// shorthand or long form are excluded from the next attached or separate
// completion.
func TestCompletion_RepeatedCollections(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		words    []string
		expected string
	}{
		{
			name:     "slice excludes value from earlier short flag",
			words:    []string{"-t", "api", "--tags="},
			expected: `{"candidates":[{"value":"--tags=cli","display":"cli","tag":"values"},{"value":"--tags=docs","display":"docs","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "slice excludes current comma segment",
			words:    []string{"--tags", "api,"},
			expected: `{"candidates":[{"value":"api,cli","display":"cli","tag":"values"},{"value":"api,docs","display":"docs","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "slice excludes earlier long value in short attached form",
			words:    []string{"--tags", "api", "-t="},
			expected: `{"candidates":[{"value":"-t=cli","display":"cli","tag":"values"},{"value":"-t=docs","display":"docs","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "map excludes given entry on repeated attached flag",
			words:    []string{"-l", "a=true", "--labels=a="},
			expected: `{"candidates":[{"value":"--labels=a=false","display":"false","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"<key>=<value>"}`,
		},
		{
			name:     "map excludes given entry on repeated separate flag",
			words:    []string{"--labels", "a=true", "-l", "a="},
			expected: `{"candidates":[{"value":"a=false","display":"false","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"<key>=<value>"}`,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var cli repeatedCollectionsCLI

			got := runCompleteExport(t, &cli, testCase.words...)

			assert.Equal(t, testCase.expected, got)
		})
	}
}

type mapValueWithEqualsCLI struct {
	noopRunner

	Pairs conga.OptionalFlag[map[string]predictedEqualsValue]
}

// Matrix A map value containing '=': preserves both NoSpace and KeepOrder
// directives when stripping the prefix up to the last '='.
func TestCompletion_MapValueWithEquals(t *testing.T) {
	t.Parallel()

	var cli mapValueWithEqualsCLI

	got := runCompleteExport(t, &cli, "--pairs", "k=a=")

	assert.Equal(t, `{"candidates":[{"value":"k=a=1","display":"a=1","tag":"values"},{"value":"k=a=2","display":"a=2","tag":"values"}],"directives":{"keeporder":true,"messages":[],"noprefix":false,"nospace":true},"usage":"<key>=<value>"}`, got)
}

type completionFeatureGates struct {
	Turbo bool `help:"Turbo mode"`
	Lite  bool `help:"Lite mode"`
}

type featureGateFormsCLI struct {
	noopRunner

	Features conga.Features[completionFeatureGates] `flag:"feature-gates"`
}

func runFeatureGateExport(t *testing.T, words ...string) string {
	t.Helper()

	var (
		buffer bytes.Buffer
		cli    featureGateFormsCLI
	)

	args := append([]string{"__complete", "export"}, words...)
	app := conga.New(&cli).
		EnableCompletion().
		EnableFeatures().
		Name("app").
		Stdout(&buffer).
		Args(args)

	assert.NoError(t, app.RunContext(t.Context()))

	return buffer.String()
}

// Matrix A Features flag: attached key/value completion, second entry after a
// comma, and repeated flag exclusion.
func TestCompletion_FeatureGateForms(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		words    []string
		expected string
	}{
		{
			name:     "attached empty offers gate keys",
			words:    []string{"--feature-gates="},
			expected: `{"candidates":[{"value":"--feature-gates=lite=","display":"lite=","description":"Lite mode","tag":"values"},{"value":"--feature-gates=turbo=","display":"turbo=","description":"Turbo mode","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":true},"usage":"Enable or disable features (name=value)"}`,
		},
		{
			name:     "attached key equals offers bool values",
			words:    []string{"--feature-gates=turbo="},
			expected: `{"candidates":[{"value":"--feature-gates=turbo=true","display":"true","tag":"values"},{"value":"--feature-gates=turbo=false","display":"false","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"Enable or disable features (name=value)"}`,
		},
		{
			name:     "attached second entry after comma offers remaining gate",
			words:    []string{"--feature-gates=turbo=true,"},
			expected: `{"candidates":[{"value":"--feature-gates=turbo=true,lite=","display":"lite=","description":"Lite mode","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":true},"usage":"Enable or disable features (name=value)"}`,
		},
		{
			name:     "repeated flag excludes earlier gate",
			words:    []string{"--feature-gates", "turbo=true", "--feature-gates="},
			expected: `{"candidates":[{"value":"--feature-gates=lite=","display":"lite=","description":"Lite mode","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":true},"usage":"Enable or disable features (name=value)"}`,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := runFeatureGateExport(t, testCase.words...)

			assert.Equal(t, testCase.expected, got)
		})
	}
}

type stringMapVsBoolMapCLI struct {
	noopRunner

	Labels     conga.OptionalFlag[map[string]string]
	BoolLabels conga.OptionalFlag[map[string]bool]
}

// Guards hasBoolMapValue: a map[string]string without a predictor offers no
// bool values, while map[string]bool offers true and false.
func TestCompletion_StringMapOffersNoBoolValues(t *testing.T) {
	t.Parallel()

	t.Run("string map offers no candidates", func(t *testing.T) {
		t.Parallel()

		var cli stringMapVsBoolMapCLI

		got := runCompleteExport(t, &cli, "--labels", "a=")

		assert.Equal(t, `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"<key>=<value>"}`, got)
	})

	t.Run("bool map offers true and false", func(t *testing.T) {
		t.Parallel()

		var cli stringMapVsBoolMapCLI

		got := runCompleteExport(t, &cli, "--bool-labels", "a=")

		assert.Equal(t, `{"candidates":[{"value":"a=true","display":"true","tag":"values"},{"value":"a=false","display":"false","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"<key>=<value>"}`, got)
	})
}
