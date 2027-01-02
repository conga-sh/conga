package spec

import (
	"slices"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/tokenizer"
)

func TestFlagTokenDepth_ConsumesNext(t *testing.T) {
	t.Parallel()

	t.Run("value flag on the routed chain", func(t *testing.T) {
		t.Parallel()

		root := &Command{Name: "tool", Flags: []*Flag{{Name: "output", Short: 'o'}}}
		chain := []*Command{root}
		tokens := tokenizer.Tokenize([]string{"--output", "value"})

		consumesNext, _ := flagTokenDepth(chain, routingLevelChains(chain), tokens[0])

		assert.True(t, consumesNext)
	})

	t.Run("value flag declared only by the implicit child", func(t *testing.T) {
		t.Parallel()

		leaf := &Command{Name: "run", Implicit: true, Flags: []*Flag{{Name: "format"}}}
		root := &Command{Name: "tool", Subcommands: []*Command{leaf}}
		chain := []*Command{root}
		tokens := tokenizer.Tokenize([]string{"--format", "json"})

		consumesNext, _ := flagTokenDepth(chain, routingLevelChains(chain), tokens[0])

		assert.True(t, consumesNext)
	})

	t.Run("root version builtin wins over an implicit value shadow", func(t *testing.T) {
		t.Parallel()

		leaf := &Command{Name: "run", Implicit: true, Flags: []*Flag{{Name: "version"}}}
		root := &Command{Name: "tool", Subcommands: []*Command{leaf}}
		chain := []*Command{root}
		tokens := tokenizer.Tokenize([]string{"--version", "script.ts"})

		consumesNext, _ := flagTokenDepth(chain, routingLevelChains(chain), tokens[0])

		assert.False(t, consumesNext)
	})

	t.Run("root version short wins over an implicit value shadow", func(t *testing.T) {
		t.Parallel()

		leaf := &Command{Name: "run", Implicit: true, Flags: []*Flag{{Name: "verbose", Short: 'V'}}}
		root := &Command{Name: "tool", VersionShort: 'V', Subcommands: []*Command{leaf}}
		chain := []*Command{root}
		tokens := tokenizer.Tokenize([]string{"-V", "script.ts"})

		consumesNext, _ := flagTokenDepth(chain, routingLevelChains(chain), tokens[0])

		assert.False(t, consumesNext)
	})

	t.Run("value-taking completion builtin consumes the shell", func(t *testing.T) {
		t.Parallel()

		root := &Command{Name: "tool"}
		chain := []*Command{root}
		tokens := tokenizer.Tokenize([]string{"--completion", "bash"})

		consumesNext, _ := flagTokenDepth(chain, routingLevelChains(chain), tokens[0])

		assert.True(t, consumesNext)
	})

	t.Run("implicit flags of a sibling-entered parent stay invisible", func(t *testing.T) {
		t.Parallel()

		leaf := &Command{Name: "run", Implicit: true, Flags: []*Flag{{Name: "format"}}}
		admin := &Command{Name: "admin"}
		root := &Command{Name: "tool", Subcommands: []*Command{leaf, admin}}
		chain := []*Command{root, admin}
		tokens := tokenizer.Tokenize([]string{"--format", "purge"})

		consumesNext, _ := flagTokenDepth(chain, routingLevelChains(chain), tokens[0])

		assert.False(t, consumesNext)
	})
}

func TestFlagTokenDepth_MatchesParserArity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		helpShort    rune
		versionShort rune
		flags        []*Flag
		args         []string
		consumesNext bool
	}{
		{
			name:         "long value flag",
			flags:        []*Flag{{Name: "output", Short: 'o'}},
			args:         []string{"--output", "value"},
			consumesNext: true,
		},
		{
			name:  "long attached value",
			flags: []*Flag{{Name: "output", Short: 'o'}},
			args:  []string{"--output=value", "next"},
		},
		{
			name:         "short value flag",
			flags:        []*Flag{{Name: "output", Short: 'o'}},
			args:         []string{"-o", "value"},
			consumesNext: true,
		},
		{
			name: "short cluster with value last",
			flags: []*Flag{
				{Name: "verbose", Short: 'v', IsBool: true},
				{Name: "output", Short: 'o'},
			},
			args:         []string{"-vo", "value"},
			consumesNext: true,
		},
		{
			name: "short cluster with value first",
			flags: []*Flag{
				{Name: "verbose", Short: 'v', IsBool: true},
				{Name: "output", Short: 'o'},
			},
			args: []string{"-ov", "value"},
		},
		{
			name:         "builtin help before value shorthand",
			helpShort:    'h',
			flags:        []*Flag{{Name: "output", Short: 'o'}},
			args:         []string{"-ho", "value"},
			consumesNext: true,
		},
		{
			name:         "builtin version before value shorthand",
			versionShort: 'V',
			flags:        []*Flag{{Name: "output", Short: 'o'}},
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

			root := &Command{
				Name:         "tool",
				HelpShort:    test.helpShort,
				VersionShort: test.versionShort,
				Flags:        test.flags,
			}
			chain := []*Command{root}
			tokens := tokenizer.Tokenize(test.args)

			_, line := ParseTokens(root, tokens)
			assert.Zero(t, line.Failure)

			consumesNext, _ := flagTokenDepth(chain, routingLevelChains(chain), tokens[0])
			parserConsumedNext := len(tokens) > 1 && !slices.Contains(line.Positionals, tokens[1].Raw)

			assert.Equal(t, test.consumesNext, consumesNext)
			assert.Equal(t, test.consumesNext, parserConsumedNext)
		})
	}
}
