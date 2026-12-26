package nushell_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/completion/nushell"
)

func TestPatch_DequotesRawSpans(t *testing.T) {
	t.Parallel()

	args := []string{`"double quoted"`, `'single quoted'`, "`backtick word`", "plain", "", `"partial"word`}

	assert.Equal(t,
		[]string{"double quoted", "single quoted", "backtick word", "plain", "", "partialword"},
		nushell.Patch(args))
}

func TestPatch_ResolvesOpenQuotes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "double quoted", input: `"My D`, expected: "My D"},
		{name: "single quoted", input: "'SIGTE", expected: "SIGTE"},
		{name: "backtick quoted", input: "`My D", expected: "My D"},
		{name: "attached double quote", input: `--sig="SIGTE`, expected: "--sig=SIGTE"},
		{name: "mid-word single quote", input: "sub'/to", expected: "sub/to"},
		{name: "single quote inside double quote", input: `"it's`, expected: "it's"},
		{name: "lone double quote", input: `"`, expected: ""},
		{name: "lone single quote", input: "'", expected: ""},
		{name: "lone backtick", input: "`", expected: ""},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, []string{testCase.expected}, nushell.Patch([]string{testCase.input}))
		})
	}
}

func TestPatch_ResolvesQuotesInsideWord(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "attached double quoted value", input: `--env="my env"`, expected: "--env=my env"},
		{name: "mixed quoted segments", input: `"a b"cd'e f'`, expected: "a bcde f"},
		{name: "attached backtick value", input: "--p=`my dir`", expected: "--p=my dir"},
		{name: "inner single quoted value", input: "--k=team='co re'", expected: "--k=team=co re"},
		{name: "concatenated with unclosed tail", input: `"mid"close"quote`, expected: "midclosequote"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, []string{testCase.expected}, nushell.Patch([]string{testCase.input}))
		})
	}
}

func TestPatch_Backslashes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "escaped quote and backslash in double quotes", input: `"a\"b\\c"`, expected: `a"b\c`},
		{name: "escaped dollar in double quotes", input: `"a\$b"`, expected: `a$b`},
		{name: "literal backslash in single quotes", input: `'a\b'`, expected: `a\b`},
		{name: "literal backslash outside quotes", input: `a\b`, expected: `a\b`},
		{name: "unknown escape kept in double quotes", input: `"a\tb"`, expected: `a\tb`},
		{name: "double backslash literal in single quotes", input: `'a\\b'`, expected: `a\\b`},
		{name: "unc prefix literal outside quotes", input: `\\srv\x`, expected: `\\srv\x`},
		{name: "trailing backslash in open double quote", input: `"C:\`, expected: `C:\`},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, []string{testCase.expected}, nushell.Patch([]string{testCase.input}))
		})
	}
}

func TestPatch_MetacharacterQuotedSpans(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"a b", "x;y"}, nushell.Patch([]string{`"a b"`, `'x;y'`}))
}

func TestPatch_EmptyArgsPassThrough(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"", ""}, nushell.Patch([]string{"", ""}))
}

func TestPatch_DoesNotMutateCallerSlice(t *testing.T) {
	t.Parallel()

	original := []string{`"hello"`, "`world`"}
	copied := []string{`"hello"`, "`world`"}

	assert.Equal(t, []string{"hello", "world"}, nushell.Patch(original))
	assert.Equal(t, copied, original, "caller's slice must not be modified in-place")
}
