package nushell

import (
	"strings"

	"github.com/conga-sh/conga/internal/slicex"
)

// Patch dequotes nushell's raw completion spans. Nushell passes every word
// still quoted, open quotes included, while the engine expects resolved
// tokens. Quotes open anywhere in a word, and quotes may stay open at the
// end. Single quotes and backticks keep their text literal. Inside double
// quotes, \" and \\ (which Format writes) and \$ lose their backslash.
// Outside quotes, a backslash is literal.
func Patch(args []string) []string {
	return slicex.Map(args, dequote)
}

func dequote(span string) string {
	var builder strings.Builder

	quote := byte(0)

	for i := 0; i < len(span); i++ {
		char := span[i]

		switch {
		case quote == 0 && (char == '"' || char == '\'' || char == '`'):
			quote = char
		case quote != 0 && char == quote:
			quote = 0
		case quote == '"' && char == '\\' && i+1 < len(span) && strings.IndexByte(`"\$`, span[i+1]) >= 0:
			i++
			builder.WriteByte(span[i])
		default:
			builder.WriteByte(char)
		}
	}

	return builder.String()
}
