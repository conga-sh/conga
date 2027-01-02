package spec_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/internal/tokenizer"
)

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
