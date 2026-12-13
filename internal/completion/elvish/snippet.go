package elvish

import (
	"strings"

	"github.com/conga-sh/conga/internal/builderx"
	"github.com/conga-sh/conga/internal/completion/wire"
)

// Snippet renders the elvish registration script for the given command name
// and aliases: one shared completer lambda plus one arg-completer
// registration per name and alias. The lambda sets CONGA_SHELL for the
// engine's shell-aware framing decisions, slices off the command name
// (elvish passes it in front of the arguments; the word being completed is
// the last argument, possibly an empty string), and invokes the binary's
// __complete entry point via argv only (docs/completion-wire-protocol.md).
// The payload's usage and diagnostic messages are omitted to enforce terminal
// display purity (preventing prompt displacement and scrollback pollution in
// elvish), and each candidate renders as an edit:complex-candidate with a
// styled display, a description suffix styled by the payload's
// descriptionStyle, and the codeSuffix controlling post-insert spacing.
func Snippet(name string, aliases []string, _ string) string {
	var builder strings.Builder

	builder.WriteString(`var completer~ = {|@args|
    set-env CONGA_SHELL elvish
    var cmd = ""
    try {
        set cmd = (search-external $args[0])
    } catch { }
    if (not-eq $cmd "") {
        try {
            var completion = ($cmd __complete elvish (all $args[1..]) 2>/dev/null | from-json)
            for c $completion[candidates] {
                var styling = $c[style]
                if (eq $styling "") {
                    set styling = "default"
                }
                var description = $c[description]
                if (not-eq $description "") {
                    set description = (styled " ("$description")" $completion[descriptionStyle])
                }
                edit:complex-candidate $c[value] &display=(styled $c[display] $styling)$description &code-suffix=$c[codeSuffix]
            }
        } catch { }
    }
}
`)

	for _, commandName := range append([]string{name}, aliases...) {
		builderx.WriteStrings(&builder,
			"set edit:completion:arg-completer[",
			quoteElvishWord(commandName),
			"] = $completer~\n",
		)
	}

	return builder.String()
}

// quoteElvishWord quotes a word for use as an elvish map key or command word
// unless it consists only of characters that are literal in an elvish
// bareword (elvish metacharacters such as whitespace, quotes, escapes, expansions,
// brackets, grouping, separators, redirection, globbing, and comment
// markers force quoting).
func quoteElvishWord(word string) string {
	return wire.QuoteIfUnsafe(word, " \t\n\v\"'\\`$[](){};|&<>*?#", wire.QuoteElvish)
}
