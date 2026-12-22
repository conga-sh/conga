package assertx

import (
	"encoding/json"
	"encoding/json/jsontext"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"
)

// EqualJSON asserts that actual is the expected JSON document, comparing the exact text.
// Each key of checks is a placeholder. Where expected holds a placeholder as a whole string
// value, actual must hold a string in its place that passes the check.
func EqualJSON(tb testing.TB, expected, actual string, checks map[string]func(value string) error, msgAndArgs ...any) {
	tb.Helper()

	formattedExpected, err := formatJSON(expected)
	if err != nil {
		failf(tb, msgAndArgs, "Expected JSON is not valid:\nError: %v", err)

		return
	}

	formattedActual, err := formatJSON(actual)
	if err != nil {
		failf(tb, msgAndArgs, "Actual JSON is not valid:\nError:  %v\nActual: %q", err, actual)

		return
	}

	var placeholders map[jsontext.Pointer]jsonPlaceholder

	if len(checks) > 0 {
		var (
			missing      string
			missingFound bool
		)

		placeholders, missing, missingFound = findJSONPlaceholders(expected, checks)
		if missingFound {
			failf(tb, msgAndArgs, "Placeholder %q is not in the expected JSON", missing)

			return
		}
	}

	actualWithPlaceholders := actual

	if len(placeholders) > 0 {
		var failed bool

		actualWithPlaceholders, failed = replaceJSONPlaceholders(tb, msgAndArgs, actual, placeholders, checks)
		if failed {
			return
		}
	}

	if expected == actualWithPlaceholders {
		return
	}

	formattedReplaced, err := formatJSON(actualWithPlaceholders)
	if err != nil {
		formattedReplaced = formattedActual
	}

	if formattedReplaced == formattedExpected {
		failf(
			tb,
			msgAndArgs,
			"Expected JSON documents to have the same whitespace:\nExpected: %q\nActual:   %q",
			expected,
			actualWithPlaceholders,
		)

		return
	}

	diff := assert.Diff(formattedExpected, formattedReplaced)
	failf(tb, msgAndArgs, "Expected JSON documents to be equal:\n%s", strings.TrimSuffix(diff, "\n"))
}

// ValidJSON asserts that data is a valid JSON encoding.
func ValidJSON(tb testing.TB, data []byte, msgAndArgs ...any) {
	tb.Helper()

	if json.Valid(data) {
		return
	}

	failf(tb, msgAndArgs, "Expected valid JSON:\nData: %q", data)
}

type jsonPlaceholder struct {
	value string
	raw   string
}

type jsonReplacement struct {
	start int
	end   int
	raw   string
}

func formatJSON(text string) (string, error) {
	value := jsontext.Value(text)

	err := value.Format(
		jsontext.PreserveRawStrings(true),
		jsontext.Multiline(true),
		jsontext.WithIndent("  "),
	)
	if err != nil {
		return "", err
	}

	return string(value), nil
}

func findJSONPlaceholders(
	text string,
	checks map[string]func(value string) error,
) (map[jsontext.Pointer]jsonPlaceholder, string, bool) {
	placeholders := make(map[jsontext.Pointer]jsonPlaceholder)
	present := make(map[string]bool)

	walkJSONValues(text, func(pointer jsontext.Pointer, start, end int, token jsontext.Token) bool {
		if token.Kind() != '"' {
			return true
		}

		value := token.String()
		if _, isPlaceholder := checks[value]; !isPlaceholder {
			return true
		}

		placeholders[pointer] = jsonPlaceholder{value: value, raw: text[start:end]}
		present[value] = true

		return true
	})

	for _, placeholder := range slices.Sorted(maps.Keys(checks)) {
		if !present[placeholder] {
			return placeholders, placeholder, true
		}
	}

	return placeholders, "", false
}

func replaceJSONPlaceholders(
	tb testing.TB,
	msgAndArgs []any,
	text string,
	placeholders map[jsontext.Pointer]jsonPlaceholder,
	checks map[string]func(value string) error,
) (string, bool) {
	tb.Helper()

	replacements := make([]jsonReplacement, 0, len(placeholders))

	failed := !walkJSONValues(text, func(pointer jsontext.Pointer, start, end int, token jsontext.Token) bool {
		if token.Kind() != '"' {
			return true
		}

		placeholder, isPlaceholder := placeholders[pointer]
		if !isPlaceholder {
			return true
		}

		value := token.String()
		if err := checks[placeholder.value](value); err != nil {
			failf(
				tb,
				msgAndArgs,
				"Unexpected value for %s at %s:\nValue: %q\nError: %v",
				placeholder.value,
				pointer,
				value,
				err,
			)

			return false
		}

		replacements = append(replacements, jsonReplacement{
			start: start,
			end:   end,
			raw:   placeholder.raw,
		})

		return true
	})
	if failed {
		return "", true
	}

	return applyJSONReplacements(text, replacements), false
}

func applyJSONReplacements(text string, replacements []jsonReplacement) string {
	if len(replacements) == 0 {
		return text
	}

	var builder strings.Builder

	previous := 0
	for _, replacement := range replacements {
		builder.WriteString(text[previous:replacement.start])
		builder.WriteString(replacement.raw)
		previous = replacement.end
	}

	builder.WriteString(text[previous:])

	return builder.String()
}

func walkJSONValues(
	text string,
	visit func(pointer jsontext.Pointer, start, end int, token jsontext.Token) bool,
) bool {
	decoder := jsontext.NewDecoder(strings.NewReader(text), jsontext.PreserveRawStrings(true))
	previousEnd := int(decoder.InputOffset())

	for {
		token, err := decoder.ReadToken()
		if err != nil {
			return true
		}

		end := int(decoder.InputOffset())

		start := previousEnd
		for start < end && isJSONSeparator(text[start]) {
			start++
		}

		previousEnd = end

		kind, index := decoder.StackIndex(decoder.StackDepth())
		if kind == '{' && index%2 == 1 {
			continue
		}

		if !visit(decoder.StackPointer(), start, end, token) {
			return false
		}
	}
}

func isJSONSeparator(char byte) bool {
	switch char {
	case ' ', '\t', '\n', '\r', ',', ':':
		return true
	default:
		return false
	}
}
