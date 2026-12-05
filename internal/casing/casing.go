// Package casing converts identifier strings between common casing styles.
package casing

import (
	"strings"
	"unicode"

	"github.com/conga-sh/conga/internal/builderx"
)

// Kebab converts a CamelCase, PascalCase, snake_case, or dotted string into
// kebab-case.
func Kebab(s string) string {
	return joinWords(s, "-", unicode.ToLower)
}

// Snake converts a CamelCase, PascalCase, kebab-case, or dotted string into
// snake_case.
func Snake(s string) string {
	return joinWords(s, "_", unicode.ToLower)
}

// Camel converts a kebab-case, snake_case, PascalCase, or dotted string into
// camelCase: the first word lowercased, each later word capitalized
// (api-endpoint -> apiEndpoint, int8-flag -> int8Flag).
func Camel(s string) string {
	var builder strings.Builder
	builder.Grow(len(s))

	for i, word := range strings.Split(Kebab(s), "-") {
		if i == 0 || word == "" {
			builder.WriteString(word)

			continue
		}

		runes := []rune(word)
		builderx.WriteStrings(&builder, string(unicode.ToUpper(runes[0])), string(runes[1:]))
	}

	return builder.String()
}

// UpperSnake converts a CamelCase, PascalCase, kebab-case, or dotted string
// into UPPER_SNAKE_CASE.
func UpperSnake(s string) string {
	return joinWords(s, "_", unicode.ToUpper)
}

// UppercaseWords converts a CamelCase word into uppercase, dash-separated
// tokens, grouping acronyms (HTTPMethod -> HTTP-METHOD, ExistingFile ->
// EXISTING-FILE).
func UppercaseWords(s string) string {
	return joinWords(s, "-", unicode.ToUpper)
}

// HumanWords converts a CamelCase type name into space-separated words for
// prose, keeping an all-uppercase acronym of two or more letters as it is and
// lowercasing every other word (ByteSize -> byte size, MIMEType -> MIME type,
// URL -> URL).
func HumanWords(s string) string {
	words := strings.Fields(joinWords(s, " ", func(r rune) rune { return r }))

	for i, word := range words {
		if len(word) < 2 || strings.ToUpper(word) != word {
			words[i] = strings.ToLower(word)
		}
	}

	return strings.Join(words, " ")
}

// joinWords splits s into lowercase-delimited word tokens, treating '-', '_',
// and '.' as separators and inserting a separator before an upper-case rune
// that follows a lower-case rune or precedes a lower-case rune (which groups
// acronyms: APIKey -> api-key). Every emitted rune is passed through transform
// in a single pass, so the case conversion is applied exactly once.
//
// Known limitations of the boundary heuristic:
//   - a trailing upper-case rune after a digit is not split (version2B ->
//     version2b);
//   - an acronym followed by a lowercase suffix is split (IPv4 -> i-pv4,
//     OAuth2Client -> o-auth2-client), and so is a plural acronym (UserIDs ->
//     user-i-ds, SourceURLs -> source-ur-ls).
func joinWords(s string, sep string, transform func(rune) rune) string {
	var builder strings.Builder
	builder.Grow(len(s) + len(s)/2)

	pending := false
	runes := []rune(s)

	for i, r := range runes {
		if r == '-' || r == '_' || r == '.' {
			if builder.Len() > 0 {
				pending = true
			}

			continue
		}

		if unicode.IsUpper(r) {
			if i > 0 && (unicode.IsLower(runes[i-1]) || (i+1 < len(runes) && unicode.IsLower(runes[i+1]))) {
				if builder.Len() > 0 {
					pending = true
				}
			}
		}

		if pending {
			builder.WriteString(sep)

			pending = false
		}

		builder.WriteRune(transform(r))
	}

	return builder.String()
}
