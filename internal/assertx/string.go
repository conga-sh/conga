package assertx

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

// NotContainsAny asserts that text contains no Unicode code points from chars.
func NotContainsAny(tb testing.TB, text, chars string, msgAndArgs ...any) {
	tb.Helper()

	if !strings.ContainsAny(text, chars) {
		return
	}

	failf(tb, msgAndArgs, "Expected string not to contain any of chars:\nChars:  %q\nString: %q", chars, text)
}

// NotHasPrefix asserts that text does not start with affix.
func NotHasPrefix(tb testing.TB, text, affix string, msgAndArgs ...any) {
	tb.Helper()

	if !strings.HasPrefix(text, affix) {
		return
	}

	failf(tb, msgAndArgs, "Expected string not to have prefix:\nPrefix: %q\nString: %q", affix, text)
}

// NotHasSuffix asserts that text does not end with affix.
func NotHasSuffix(tb testing.TB, text, affix string, msgAndArgs ...any) {
	tb.Helper()

	if !strings.HasSuffix(text, affix) {
		return
	}

	failf(tb, msgAndArgs, "Expected string not to have suffix:\nSuffix: %q\nString: %q", affix, text)
}

// ValidUTF8 asserts that text consists entirely of valid UTF-8-encoded runes.
func ValidUTF8(tb testing.TB, text string, msgAndArgs ...any) {
	tb.Helper()

	if utf8.ValidString(text) {
		return
	}

	failf(tb, msgAndArgs, "Expected valid UTF-8 string:\nString: %q", text)
}

// MatchesRegexp asserts that text matches the regular expression pattern.
func MatchesRegexp(tb testing.TB, text, pattern string, msgAndArgs ...any) {
	tb.Helper()

	compiled, err := regexp.Compile(pattern)
	if err != nil {
		failf(tb, msgAndArgs, "Invalid regular expression:\nPattern: %q\nError:   %v", pattern, err)

		return
	}

	if compiled.MatchString(text) {
		return
	}

	failf(tb, msgAndArgs, "Expected string to match regular expression:\nPattern: %q\nString:  %q", pattern, text)
}

// ValidJSON asserts that data is a valid JSON encoding.
func ValidJSON(tb testing.TB, data []byte, msgAndArgs ...any) {
	tb.Helper()

	if json.Valid(data) {
		return
	}

	failf(tb, msgAndArgs, "Expected valid JSON:\nData: %q", data)
}
