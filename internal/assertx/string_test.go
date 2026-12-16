package assertx_test

import (
	"regexp/syntax"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

// stringCase is a row for an assertion over two strings: the string under test and the argument it is
// checked against (chars, affix or pattern).
type stringCase struct {
	name      string
	text, arg string
	want      []string
}

func runStringCases(t *testing.T, check func(mock *mockTB, text, arg string), cases []stringCase) {
	t.Helper()

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			check(mock, testCase.text, testCase.arg)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

func TestNotContainsAny(t *testing.T) {
	t.Parallel()

	runStringCases(t, func(mock *mockTB, text, chars string) { assertx.NotContainsAny(mock, text, chars) }, []stringCase{
		{name: "no listed char passes", text: "clean", arg: "\x1b`"},
		{name: "empty chars passes", text: "abc", arg: ""},
		{name: "empty string passes", text: "", arg: "abc"},
		{name: "a listed char fails", text: "bad`text", arg: "\x1b`", want: []string{"Expected string not to contain any of chars:\nChars:  \"\\x1b`\"\nString: \"bad`text\""}},
		{name: "a listed multi-byte rune fails", text: "a世b", arg: "世", want: []string{"Expected string not to contain any of chars:\nChars:  \"世\"\nString: \"a世b\""}},
	})
}

func TestNotHasPrefix(t *testing.T) {
	t.Parallel()

	runStringCases(t, func(mock *mockTB, text, affix string) { assertx.NotHasPrefix(mock, text, affix) }, []stringCase{
		{name: "other prefix passes", text: "foobar", arg: "bar"},
		{name: "longer affix passes", text: "ab", arg: "abc"},
		{name: "prefix fails", text: "foobar", arg: "foo", want: []string{"Expected string not to have prefix:\nPrefix: \"foo\"\nString: \"foobar\""}},
		{name: "whole string fails", text: "abc", arg: "abc", want: []string{"Expected string not to have prefix:\nPrefix: \"abc\"\nString: \"abc\""}},
		{name: "empty affix fails", text: "abc", arg: "", want: []string{"Expected string not to have prefix:\nPrefix: \"\"\nString: \"abc\""}},
	})
}

func TestNotHasSuffix(t *testing.T) {
	t.Parallel()

	runStringCases(t, func(mock *mockTB, text, affix string) { assertx.NotHasSuffix(mock, text, affix) }, []stringCase{
		{name: "other suffix passes", text: "foobar", arg: "foo"},
		{name: "longer affix passes", text: "bc", arg: "abc"},
		{name: "suffix fails", text: "foobar", arg: "bar", want: []string{"Expected string not to have suffix:\nSuffix: \"bar\"\nString: \"foobar\""}},
		{name: "empty affix fails", text: "abc", arg: "", want: []string{"Expected string not to have suffix:\nSuffix: \"\"\nString: \"abc\""}},
	})
}

func TestMatchesRegexp(t *testing.T) {
	t.Parallel()

	// regexp.Compile reports the *syntax.Error that syntax.Parse returns for the same pattern.
	_, parseErr := syntax.Parse("[unclosed", syntax.Perl)
	assert.Error(t, parseErr)

	runStringCases(t, func(mock *mockTB, text, pattern string) { assertx.MatchesRegexp(mock, text, pattern) }, []stringCase{
		{name: "anchored match passes", text: "item-42", arg: `^item-\d+$`},
		{name: "match is unanchored", text: "xx item-1 yy", arg: `item-\d`},
		{name: "empty pattern matches anything", text: "", arg: ""},
		{name: "mismatch fails", text: "item-x", arg: `^item-\d+$`, want: []string{"Expected string to match regular expression:\nPattern: \"^item-\\\\d+$\"\nString:  \"item-x\""}},
		{name: "invalid pattern fails", text: "abc", arg: `[unclosed`, want: []string{"Invalid regular expression:\nPattern: \"[unclosed\"\nError:   " + parseErr.Error()}},
	})
}

func TestValidUTF8(t *testing.T) {
	t.Parallel()

	runStringCases(t, func(mock *mockTB, text, _ string) { assertx.ValidUTF8(mock, text) }, []stringCase{
		{name: "multi-byte text passes", text: "hello 世界"},
		{name: "empty string passes", text: ""},
		{name: "invalid bytes fail", text: "\xff\xfe", want: []string{"Expected valid UTF-8 string:\nString: \"\\xff\\xfe\""}},
		{name: "a truncated rune fails", text: "a\xe4\xb8", want: []string{"Expected valid UTF-8 string:\nString: \"a\\xe4\\xb8\""}},
	})
}

func TestValidJSON(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		data []byte
		want []string
	}{
		{name: "object passes", data: []byte(`{"key": "value"}`)},
		{name: "scalar passes", data: []byte(`1`)},
		{name: "surrounding whitespace passes", data: []byte(" null \n")},
		{name: "syntax error fails", data: []byte(`{bad`), want: []string{"Expected valid JSON:\nData: \"{bad\""}},
		{name: "nil fails", data: nil, want: []string{"Expected valid JSON:\nData: \"\""}},
		{name: "trailing data fails", data: []byte(`{} {}`), want: []string{"Expected valid JSON:\nData: \"{} {}\""}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.ValidJSON(mock, testCase.data)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}
