package bash

import (
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/completion/lex"
)

// liveOutsideQuotes is what bash acts on in an unquoted word. It is written out
// here, apart from escapedClass, so that a character missing there is found.
const liveOutsideQuotes = " \t\n\"'$`[]{}()<>;|&*?#!"

// liveInsideDoubleQuotes is what bash acts on inside double quotes.
const liveInsideDoubleQuotes = "$`!"

// FuzzBashEscape writes a sanitized value outside quotes, inside a double quote
// and inside a single quote. Each must read back as one equal word, with no
// character bash acts on left live. Reading back alone misses that: lex gives
// several of those characters no meaning.
func FuzzBashEscape(f *testing.F) {
	for _, seed := range []string{
		"a b", "it's", "$x`y`", "a\"b", "~/x", "a=b:c", "#x", "!x", "a\\b", "x&y|z;", "é ü", "a{b,c}[d]*?(e)<f>",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, input string) {
		value := sanitizeField(input)
		if value == "" {
			t.Skip()
		}

		lines := []string{
			escapeValue(value),
			`"` + continueDoubleQuote(value, true),
			"'" + continueSingleQuote(value, true),
		}

		for _, line := range lines {
			command := "app " + line

			words := lex.WordsUpTo(command, len(command))

			assert.Equal(t, []string{"app", value}, words, "%q written as %q", value, line)
			assert.Equal(t, "", liveCharacters(line), "%q written as %q", value, line)
		}
	})
}

// liveCharacters returns the characters of line that bash would act on.
func liveCharacters(line string) string {
	var (
		live  strings.Builder
		quote byte
	)

	for i := 0; i < len(line); i++ {
		character := line[i]

		switch {
		case character == '\\' && quote != '\'':
			i++
		case character == quote:
			quote = 0
		case quote == 0 && (character == '"' || character == '\''):
			quote = character
		case quote == 0 && strings.IndexByte(liveOutsideQuotes, character) >= 0,
			quote == '"' && strings.IndexByte(liveInsideDoubleQuotes, character) >= 0:
			live.WriteByte(character)
		}
	}

	return live.String()
}
