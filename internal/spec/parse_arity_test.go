package spec_test

import (
	"slices"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/internal/tokenizer"
)

func TestRoutingFlagConsumesNext_MatchesParserArity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		helpShort    rune
		versionShort rune
		flags        []*spec.Flag
		args         []string
		consumesNext bool
	}{
		{
			name:         "long value flag",
			flags:        []*spec.Flag{{Name: "output", Short: 'o'}},
			args:         []string{"--output", "value"},
			consumesNext: true,
		},
		{
			name:  "long attached value",
			flags: []*spec.Flag{{Name: "output", Short: 'o'}},
			args:  []string{"--output=value", "next"},
		},
		{
			name:         "short value flag",
			flags:        []*spec.Flag{{Name: "output", Short: 'o'}},
			args:         []string{"-o", "value"},
			consumesNext: true,
		},
		{
			name: "short cluster with value last",
			flags: []*spec.Flag{
				{Name: "verbose", Short: 'v', IsBool: true},
				{Name: "output", Short: 'o'},
			},
			args:         []string{"-vo", "value"},
			consumesNext: true,
		},
		{
			name: "short cluster with value first",
			flags: []*spec.Flag{
				{Name: "verbose", Short: 'v', IsBool: true},
				{Name: "output", Short: 'o'},
			},
			args: []string{"-ov", "value"},
		},
		{
			name:         "builtin help before value shorthand",
			helpShort:    'h',
			flags:        []*spec.Flag{{Name: "output", Short: 'o'}},
			args:         []string{"-ho", "value"},
			consumesNext: true,
		},
		{
			name:         "builtin version before value shorthand",
			versionShort: 'V',
			flags:        []*spec.Flag{{Name: "output", Short: 'o'}},
			args:         []string{"-Vo", "value"},
			consumesNext: true,
		},
		{
			name:      "builtin help short",
			helpShort: 'h',
			args:      []string{"-h", "value"},
		},
		{
			name:         "builtin version short",
			versionShort: 'V',
			args:         []string{"-V", "value"},
		},
		{
			name:         "builtin long completion",
			args:         []string{"--completion", "bash"},
			consumesNext: true,
		},
		{
			name: "builtin long help",
			args: []string{"--help", "value"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			root := &spec.Command{
				Name:         "tool",
				HelpShort:    test.helpShort,
				VersionShort: test.versionShort,
				Flags:        test.flags,
			}
			chain := []*spec.Command{root}
			tokens := tokenizer.Tokenize(test.args)

			_, line := spec.ParseTokens(root, tokens)
			assert.Zero(t, line.Failure)

			consumesNext := spec.RoutingFlagConsumesNext(chain, tokens[0])
			parserConsumedNext := len(tokens) > 1 && !slices.Contains(line.Positionals, tokens[1].Raw)

			assert.Equal(t, test.consumesNext, consumesNext)
			assert.Equal(t, test.consumesNext, parserConsumedNext)
		})
	}
}

func TestParseTokens_BuiltinShortRuneStaysAtRoot(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name:        "tool",
		HelpShort:   '5',
		Subcommands: []*spec.Command{{Name: "run", Implicit: true}},
	}

	route, line := spec.ParseTokens(root, tokenizer.Tokenize([]string{"-5"}))

	assert.Equal(t, []string{"tool"}, commandNames(route.Chain))
	assert.Equal(t, []string{"true"}, line.Flags[spec.BuiltinHelpFlag])
	assert.Zero(t, line.Positionals)
}
