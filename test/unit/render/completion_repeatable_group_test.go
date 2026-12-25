package render_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
)

type repeatableXorCLI struct {
	noopRunner

	Tag     conga.OptionalFlag[[]string] `short:"t" xor:"src"`
	All     conga.OptionalFlag[bool]     `xor:"src"`
	Verbose conga.Counter                `short:"v" xor:"log"`
	Quiet   conga.OptionalFlag[bool]     `xor:"log"`
}

// A given member of an xor or oneof group stays offered when its flag repeats,
// and its partners do not. The dimensions are:
//   - Field shape: slice, map and Counter repeat. A bool stands for the flags
//     that don't, which stay dropped once given.
//   - Source: command line only, as separate and short attached values and as a
//     short Counter. Completion doesn't read env, config or defaults for groups.
//   - Command position: root, and a subcommand flag typed before the
//     subcommand name.
func TestCompletion_RepeatableXorMember(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		words    []string
		expected string
	}{
		{
			name:     "slice with separate value stays offered",
			words:    []string{"--tag", "a", "-"},
			expected: `{"candidates":[{"value":"--tag","display":"--tag","style":"magenta","tag":"longhand flags"},{"value":"--verbose","display":"--verbose","style":"blue","tag":"longhand flags"},{"value":"--quiet","display":"--quiet","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"--version","display":"--version","description":"Show version","tag":"longhand flags"},{"value":"--completion","display":"--completion","description":"Generate shell completion script","style":"blue","tag":"longhand flags"},{"value":"-t","display":"-t","style":"magenta","tag":"shorthand flags"},{"value":"-v","display":"-v","style":"blue","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "slice with attached short value stays offered",
			words:    []string{"-ta", "-"},
			expected: `{"candidates":[{"value":"--tag","display":"--tag","style":"magenta","tag":"longhand flags"},{"value":"--verbose","display":"--verbose","style":"blue","tag":"longhand flags"},{"value":"--quiet","display":"--quiet","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"--version","display":"--version","description":"Show version","tag":"longhand flags"},{"value":"--completion","display":"--completion","description":"Generate shell completion script","style":"blue","tag":"longhand flags"},{"value":"-t","display":"-t","style":"magenta","tag":"shorthand flags"},{"value":"-v","display":"-v","style":"blue","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "counter stays offered",
			words:    []string{"-v", "-"},
			expected: `{"candidates":[{"value":"--tag","display":"--tag","style":"magenta","tag":"longhand flags"},{"value":"--all","display":"--all","tag":"longhand flags"},{"value":"--verbose","display":"--verbose","style":"blue","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"--version","display":"--version","description":"Show version","tag":"longhand flags"},{"value":"--completion","display":"--completion","description":"Generate shell completion script","style":"blue","tag":"longhand flags"},{"value":"-t","display":"-t","style":"magenta","tag":"shorthand flags"},{"value":"-v","display":"-v","style":"blue","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "given bool drops itself and its partner",
			words:    []string{"--all", "-"},
			expected: `{"candidates":[{"value":"--verbose","display":"--verbose","style":"blue","tag":"longhand flags"},{"value":"--quiet","display":"--quiet","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"--version","display":"--version","description":"Show version","tag":"longhand flags"},{"value":"--completion","display":"--completion","description":"Generate shell completion script","style":"blue","tag":"longhand flags"},{"value":"-v","display":"-v","style":"blue","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var cli repeatableXorCLI

			got := runCompleteExport(t, &cli, testCase.words...)

			assert.Equal(t, testCase.expected, got)
		})
	}

	t.Run("run accepts the repeated members", func(t *testing.T) {
		t.Parallel()

		var cli repeatableXorCLI

		app := conga.New(&cli).
			EnableCompletion().
			Name("app").
			Args([]string{
				"--tag", "a",
				"--tag", "b",
				"-v",
				"-v",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"a", "b"}, cli.Tag.Get())
		assert.Equal(t, 2, cli.Verbose.Get())
	})
}

type repeatableOneOfCLI struct {
	noopRunner

	Label conga.OptionalFlag[map[string]string] `oneof:"labelling"`
	None  conga.OptionalFlag[bool]              `oneof:"labelling"`
}

func TestCompletion_RepeatableOneOfMember(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		words    []string
		expected string
	}{
		{
			name:     "given map stays offered",
			words:    []string{"--label", "k=v", "-"},
			expected: `{"candidates":[{"value":"--label","display":"--label","style":"magenta","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"--version","display":"--version","description":"Show version","tag":"longhand flags"},{"value":"--completion","display":"--completion","description":"Generate shell completion script","style":"blue","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "given bool drops itself and its partner",
			words:    []string{"--none", "-"},
			expected: `{"candidates":[{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"--version","display":"--version","description":"Show version","tag":"longhand flags"},{"value":"--completion","display":"--completion","description":"Generate shell completion script","style":"blue","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var cli repeatableOneOfCLI

			got := runCompleteExport(t, &cli, testCase.words...)

			assert.Equal(t, testCase.expected, got)
		})
	}

	t.Run("run accepts the repeated map", func(t *testing.T) {
		t.Parallel()

		var cli repeatableOneOfCLI

		app := conga.New(&cli).
			EnableCompletion().
			Name("app").
			Args([]string{
				"--label", "k=v",
				"--label", "j=w",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"j": "w", "k": "v"}, cli.Label.Get())
	})
}

type soleOneOfCounterCLI struct {
	noopRunner

	Verbose conga.Counter `oneof:"log" short:"v"`
}

func TestCompletion_SoleOneOfCounter(t *testing.T) {
	t.Parallel()

	t.Run("given counter stays offered", func(t *testing.T) {
		t.Parallel()

		var cli soleOneOfCounterCLI

		got := runCompleteExport(t, &cli, "-v", "-")

		assert.Equal(t, `{"candidates":[{"value":"--verbose","display":"--verbose","style":"blue","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"--version","display":"--version","description":"Show version","tag":"longhand flags"},{"value":"--completion","display":"--completion","description":"Generate shell completion script","style":"blue","tag":"longhand flags"},{"value":"-v","display":"-v","style":"blue","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	})

	t.Run("run counts the repeated flag", func(t *testing.T) {
		t.Parallel()

		var cli soleOneOfCounterCLI

		app := conga.New(&cli).
			EnableCompletion().
			Name("app").
			Args([]string{"-v", "-v"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 2, cli.Verbose.Get())
	})
}

type repeatableBeforeSubcommandCLI struct {
	Sub conga.Command[repeatableBeforeSubcommandSub]
}

type repeatableBeforeSubcommandSub struct {
	noopRunner

	Env conga.OptionalFlag[[]string] `xor:"target"`
	Any conga.OptionalFlag[bool]     `xor:"target"`
}

func TestCompletion_RepeatableMemberBeforeSubcommand(t *testing.T) {
	t.Parallel()

	t.Run("slice typed before the subcommand stays offered", func(t *testing.T) {
		t.Parallel()

		var cli repeatableBeforeSubcommandCLI

		got := runCompleteExport(t, &cli, "--env", "p", "sub", "-")

		assert.Equal(t, `{"candidates":[{"value":"--env","display":"--env","style":"magenta","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	})

	t.Run("run accepts the slice on both sides of the subcommand", func(t *testing.T) {
		t.Parallel()

		var cli repeatableBeforeSubcommandCLI

		app := conga.New(&cli).
			EnableCompletion().
			Name("app").
			Args([]string{
				"--env", "p",
				"sub",
				"--env", "q",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"p", "q"}, cli.Sub.Get().Env.Get())
	})
}
