package render_test

import (
	"bytes"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/predict"
)

type positionalMapAfterArgCLI struct {
	noopRunner

	Target conga.RequiredArg[string] `enum:"x,y"`
	Flags  conga.OptionalArg[map[string]bool]
}

type positionalSepNoneCLI struct {
	noopRunner

	Items conga.OptionalArg[[]string] `enum:"a,b" sep:"none"`
}

type positionalNegativeEnumCLI struct {
	noopRunner

	Offset conga.RequiredArg[string] `enum:"-1,-2"`
	Next   conga.RequiredArg[string] `enum:"left,right"`
}

// Matrix B: positional shapes after the terminator, sep:"none", and negative
// enum values. Variadic positional deduplication is left out because of F4
// (#175).
func TestCompletion_PositionalShapes(t *testing.T) {
	t.Parallel()

	t.Run("map after required arg before terminator", func(t *testing.T) {
		t.Parallel()

		var cli positionalMapAfterArgCLI

		got := runCompleteExport(t, &cli, "x", "k=true,j=")

		assert.Equal(t, `{"candidates":[{"value":"k=true,j=true","display":"true","tag":"arguments"},{"value":"k=true,j=false","display":"false","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"<flags>: <key>=<value>"}`, got)
	})

	t.Run("map after required arg after terminator", func(t *testing.T) {
		t.Parallel()

		var cli positionalMapAfterArgCLI

		got := runCompleteExport(t, &cli, "x", "--", "k=true,j=")

		assert.Equal(t, `{"candidates":[{"value":"k=true,j=true","display":"true","tag":"arguments"},{"value":"k=true,j=false","display":"false","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"<flags>: <key>=<value>"}`, got)
	})

	t.Run("sep none slice offers enum on empty value", func(t *testing.T) {
		t.Parallel()

		var cli positionalSepNoneCLI

		got := runCompleteExport(t, &cli, "")

		assert.Equal(t, `{"candidates":[{"value":"a","display":"a","tag":"arguments"},{"value":"b","display":"b","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	})

	t.Run("sep none slice does not split on comma", func(t *testing.T) {
		t.Parallel()

		var cli positionalSepNoneCLI

		got := runCompleteExport(t, &cli, "a,")

		assert.Equal(t, `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	})

	t.Run("negative enum value advances to next argument", func(t *testing.T) {
		t.Parallel()

		var cli positionalNegativeEnumCLI

		got := runCompleteExport(t, &cli, "-1", "")

		assert.Equal(t, `{"candidates":[{"value":"left","display":"left","tag":"arguments"},{"value":"right","display":"right","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	})

	t.Run("negative prefix after terminator offers negative enum values", func(t *testing.T) {
		t.Parallel()

		var cli positionalNegativeEnumCLI

		got := runCompleteExport(t, &cli, "--", "-")

		assert.Equal(t, `{"candidates":[{"value":"-1","display":"-1","tag":"arguments"},{"value":"-2","display":"-2","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	})
}

type trailingRawWithPredictorCLI struct {
	noopRunner

	Host conga.RequiredArg[string]
	Rest conga.RawArgs `predictor:"extra"`
}

type trailingRawNoPredictorCLI struct {
	noopRunner

	Host conga.RequiredArg[string]
	Rest conga.RawArgs
}

type trailingDashNoPredictorCLI struct {
	noopRunner

	Host conga.RequiredArg[string]
	Rest conga.DashArgs
}

// Matrix B: trailing RawArgs and DashArgs around the '--' terminator.
// The predicted command puts a RequiredArg before RawArgs so '-- h1 ' and
// 'h1 -- ' reach completeTerminatorPositional.
func TestCompletion_TrailingArguments(t *testing.T) {
	t.Parallel()

	completeWithPredictor := func(t *testing.T, words ...string) string {
		t.Helper()

		var (
			buffer bytes.Buffer
			cli    trailingRawWithPredictorCLI
		)

		args := append([]string{"__complete", "export"}, words...)
		app := conga.New(&cli).
			EnableCompletion().
			Name("app").
			Predictor("extra", predict.Values("p1", "p2")).
			Stdout(&buffer).
			Args(args)

		assert.NoError(t, app.RunContext(t.Context()))

		return buffer.String()
	}

	const (
		extraCandidates = `{"candidates":[{"value":"p1","display":"p1","tag":"arguments"},{"value":"p2","display":"p2","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		emptyCandidates = `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
	)

	t.Run("raw args with predictor after terminator before host", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, extraCandidates, completeWithPredictor(t, "--", "h1", ""))
	})

	t.Run("raw args with predictor after host and terminator", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, extraCandidates, completeWithPredictor(t, "h1", "--", ""))
	})

	t.Run("raw args without predictor after terminator", func(t *testing.T) {
		t.Parallel()

		var cli trailingRawNoPredictorCLI

		got := runCompleteExport(t, &cli, "h1", "--", "")

		assert.Equal(t, emptyCandidates, got)
	})

	t.Run("dash args without predictor after terminator", func(t *testing.T) {
		t.Parallel()

		var cli trailingDashNoPredictorCLI

		got := runCompleteExport(t, &cli, "h1", "--", "")

		assert.Equal(t, emptyCandidates, got)
	})
}

type subcommandFlagFirstCLI struct {
	Deploy conga.Command[subcommandFlagFirstDeploy]
}

type subcommandFlagFirstDeploy struct {
	noopRunner

	Env     conga.OptionalFlag[string] `short:"e"`
	Verbose conga.Counter              `short:"v"`
	Region  conga.OptionalFlag[string] `aliases:"zone"`
}

// Matrix C: flags declared only on a subcommand typed before the subcommand
// name. A counter still offers subcommands; a value flag (via cluster or long
// alias) offers nothing for its pending value.
func TestCompletion_SubcommandFlagFirst(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		words    []string
		expected string
	}{
		{
			name:     "counter of subcommand still offers subcommands",
			words:    []string{"-v", ""},
			expected: `{"candidates":[{"value":"deploy","display":"deploy","tag":"commands"},{"value":"completion","display":"completion","description":"Generate shell completion scripts","tag":"commands"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "cluster ending in subcommand value flag offers nothing",
			words:    []string{"-ve", ""},
			expected: `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "alias of subcommand value flag offers nothing",
			words:    []string{"--zone", ""},
			expected: `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var cli subcommandFlagFirstCLI

			got := runCompleteExport(t, &cli, testCase.words...)

			assert.Equal(t, testCase.expected, got)
		})
	}
}

type groupMemberFormsCLI struct {
	noopRunner

	Alpha conga.OptionalFlag[bool] `aliases:"alt-alpha" negatable:"true" xor:"pair"`
	Beta  conga.OptionalFlag[bool] `xor:"pair"`
	Gamma conga.OptionalFlag[bool] `aliases:"alt-gamma" negatable:"true" oneof:"choice"`
	Delta conga.OptionalFlag[bool] `oneof:"choice"`
}

// Matrix D: xor and oneof group exclusion when a bool member is supplied by
// alias, negation, or attached '=false'.
func TestCompletion_GroupMemberForms(t *testing.T) {
	t.Parallel()

	const (
		xorHidden   = `{"candidates":[{"value":"--gamma","display":"--gamma","tag":"longhand flags"},{"value":"--no-gamma","display":"--no-gamma","tag":"longhand flags"},{"value":"--alt-gamma","display":"--alt-gamma","tag":"longhand flags","alias":true},{"value":"--delta","display":"--delta","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"--version","display":"--version","description":"Show version","tag":"longhand flags"},{"value":"--completion","display":"--completion","description":"Generate shell completion script","style":"blue","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		oneofHidden = `{"candidates":[{"value":"--alpha","display":"--alpha","tag":"longhand flags"},{"value":"--no-alpha","display":"--no-alpha","tag":"longhand flags"},{"value":"--alt-alpha","display":"--alt-alpha","tag":"longhand flags","alias":true},{"value":"--beta","display":"--beta","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"--version","display":"--version","description":"Show version","tag":"longhand flags"},{"value":"--completion","display":"--completion","description":"Generate shell completion script","style":"blue","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
	)

	cases := []struct {
		name     string
		words    []string
		expected string
	}{
		{name: "xor member by alias hides partner", words: []string{"--alt-alpha", "-"}, expected: xorHidden},
		{name: "xor member by negation hides partner", words: []string{"--no-alpha", "-"}, expected: xorHidden},
		{name: "xor member by equals false hides partner", words: []string{"--alpha=false", "-"}, expected: xorHidden},
		{name: "oneof member by alias hides partner", words: []string{"--alt-gamma", "-"}, expected: oneofHidden},
		{name: "oneof member by negation hides partner", words: []string{"--no-gamma", "-"}, expected: oneofHidden},
		{name: "oneof member by equals false hides partner", words: []string{"--gamma=false", "-"}, expected: oneofHidden},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var cli groupMemberFormsCLI

			got := runCompleteExport(t, &cli, testCase.words...)

			assert.Equal(t, testCase.expected, got)
		})
	}
}

type subcommandAfterTerminatorCLI struct {
	Deploy conga.Command[subcommandAfterTerminatorDeploy]
}

type subcommandAfterTerminatorDeploy struct {
	noopRunner

	Item conga.RequiredArg[string] `enum:"one,two"`
}

func TestCompletion_SubcommandNameAfterTerminatorStaysPositional(t *testing.T) {
	t.Parallel()

	t.Run("before terminator enters subcommand", func(t *testing.T) {
		t.Parallel()

		var cli subcommandAfterTerminatorCLI

		got := runCompleteExport(t, &cli, "deploy", "")

		assert.Equal(t, `{"candidates":[{"value":"one","display":"one","tag":"arguments"},{"value":"two","display":"two","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	})

	t.Run("after terminator stays on root", func(t *testing.T) {
		t.Parallel()

		var cli subcommandAfterTerminatorCLI

		got := runCompleteExport(t, &cli, "--", "deploy", "")

		assert.Equal(t, `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	})
}

type registeredDigitShorthandCLI struct {
	noopRunner

	One    conga.OptionalFlag[bool]  `short:"1"`
	Target conga.RequiredArg[string] `enum:"a,b"`
}

func TestCompletion_RegisteredDigitShorthandNotNegativeOperand(t *testing.T) {
	t.Parallel()

	var cli registeredDigitShorthandCLI

	got := runCompleteExport(t, &cli, "-1", "-")

	assert.Equal(t, `{"candidates":[{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"--version","display":"--version","description":"Show version","tag":"longhand flags"},{"value":"--completion","display":"--completion","description":"Generate shell completion script","style":"blue","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
}

type completionSubcommandRootCLI struct {
	noopRunner

	Quiet      conga.OptionalFlag[bool]
	Completion conga.CompletionCommand
}

func TestCompletion_CompletionSubcommandFlagsOnly(t *testing.T) {
	t.Parallel()

	var cli completionSubcommandRootCLI

	got := runCompleteExport(t, &cli, "completion", "-")

	assert.Equal(t, `{"candidates":[{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
}

type predictedBoolMap map[string]bool

func (predictedBoolMap) Predict() predict.Predictor {
	return predict.Values("custom=1")
}

type namedBoolMapWithPredictorCLI struct {
	noopRunner

	Flag conga.OptionalFlag[predictedBoolMap]
	Pos  conga.OptionalArg[predictedBoolMap]
}

func TestCompletion_NamedBoolMapWithPredictor(t *testing.T) {
	t.Parallel()

	t.Run("flag uses custom predictor", func(t *testing.T) {
		t.Parallel()

		var cli namedBoolMapWithPredictorCLI

		got := runCompleteExport(t, &cli, "--flag", "")

		assert.Equal(t, `{"candidates":[{"value":"custom=1","display":"custom=1","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	})

	t.Run("positional uses custom predictor", func(t *testing.T) {
		t.Parallel()

		var cli namedBoolMapWithPredictorCLI

		got := runCompleteExport(t, &cli, "")

		assert.Equal(t, `{"candidates":[{"value":"custom=1","display":"custom=1","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	})
}

type mapArgTaggedPredictorCLI struct {
	noopRunner

	Labels conga.OptionalArg[map[string]string] `predictor:"labels"`
}

func TestCompletion_MapArgumentOverridesPredictorTag(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[mapArgTaggedPredictorCLI]().
		EnableCompletion().
		Predictor("labels", predict.Values("team=core", "team=web").Tag("labels")).
		Stdout(&buffer).
		Args([]string{"__complete", "export", ""})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, `{"candidates":[{"value":"team=core","display":"team=core","tag":"arguments"},{"value":"team=web","display":"team=web","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, buffer.String())
}

type bareShortEqualsCLI struct {
	noopRunner

	Env conga.OptionalFlag[string] `enum:"dev,prod"`
}

func TestCompletion_BareShortEqualsDoesNotPanic(t *testing.T) {
	t.Parallel()

	var cli bareShortEqualsCLI

	got := runCompleteExport(t, &cli, "-=", "")

	assert.Equal(t, `{"candidates":[{"value":"--env","display":"--env","style":"blue","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"--version","display":"--version","description":"Show version","tag":"longhand flags"},{"value":"--completion","display":"--completion","description":"Generate shell completion script","style":"blue","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
}
