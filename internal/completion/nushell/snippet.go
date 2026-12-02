package nushell

import (
	"strings"

	"github.com/conga-sh/conga/internal/builderx"
	"github.com/conga-sh/conga/internal/completion/wire"
)

// Snippet renders the nushell registration script for the given command
// name: a global external completer closure (nushell has one completer for
// all external commands, discriminated by the command name in $spans.0)
// plus a defensive merge into $env.config.completions.external that
// preserves an existing completer and the nushell #15654 enable default.
// The closure validates the span count (guarding against empty spans),
// wraps the completion invocation in try-catch for robustness, drops the
// command name (the first span), and feeds the remaining spans to the
// binary's __complete entry point (docs/completion-wire-protocol.md).
// Aliases need no separate registration: the global completer resolves the name the
// user typed from the spans. When the span before the word being completed is
// a redirection operator (redirectOperators), the closure returns null without
// invoking the binary, and nushell completes the redirect target as a file
// path.
func Snippet(name string, aliases []string, _ string) string {
	identifier := wire.SanitizeIdentifier(name)

	var builder strings.Builder

	builderx.WriteStrings(&builder,
		"let ",
		identifier,
		`_completer = {|spans|
    load-env { CONGA_SHELL: 'nushell' }
    if ($spans | length) > 1 and ($spans | last 2 | first) in [`,
		redirectOperatorList(),
		`] {
        return null
    }
    if ($spans | length) > 0 {
        try {
            let words = ($spans | skip 1)
            ^$spans.0 __complete nushell ...$words | from json
        } catch { }
    }
}

mut current = (($env | default {} config).config | default {} completions)
$current.completions = ($current.completions | default {} external)
$current.completions.external = ($current.completions.external
    | default true enable
    |# backwards compatible workaround for default, see nushell #15654
    | upsert completer { if $in == null { $`,
		identifier,
		`_completer } else { $in } })

$env.config = $current
`,
	)

	return builder.String()
}

// redirectOperators lists nushell's file redirection operators: stdout (o>,
// out>), stderr (e>, err>), and both streams (o+e>, e+o>, out+err>, err+out>),
// each in its truncating and appending (>>) form. An operator attached to its
// target (o>out) is one ordinary argument span in nushell.
func redirectOperators() []string {
	return []string{
		"o>", "out>", "e>", "err>", "o+e>", "e+o>", "out+err>", "err+out>",
		"o>>", "out>>", "e>>", "err>>", "o+e>>", "e+o>>", "out+err>>", "err+out>>",
	}
}

// redirectOperatorList renders redirectOperators as the space-separated,
// single-quoted items of a nushell list literal.
func redirectOperatorList() string {
	quoted := make([]string, 0, len(redirectOperators()))
	for _, operator := range redirectOperators() {
		quoted = append(quoted, "'"+operator+"'")
	}

	return strings.Join(quoted, " ")
}
