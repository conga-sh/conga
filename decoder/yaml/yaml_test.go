package yaml_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	yamlv4 "go.yaml.in/yaml/v4"

	"github.com/conga-sh/conga/decoder/yaml"
	"github.com/conga-sh/conga/internal/errlines"
)

var (
	//go:embed testdata/invalid_syntax.yaml
	fixtureInvalidSyntax []byte

	//go:embed testdata/numbers.yaml
	fixtureNumbers []byte

	//go:embed testdata/trailing_garbage.yaml
	fixtureTrailingGarbage []byte

	//go:embed testdata/valid_flat.yaml
	fixtureValidFlat []byte

	//go:embed testdata/valid_nested.yaml
	fixtureValidNested []byte
)

func TestDecode_ValidFlat(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode(fixtureValidFlat)

	assert.NoError(t, err)
	assert.Equal(t, any("testapp"), result["name"])
	assert.Equal(t, any("8080"), result["port"])
	assert.Equal(t, any("true"), result["debug"])
}

func TestDecode_ValidNested(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode(fixtureValidNested)

	assert.NoError(t, err)

	tags, ok := result["tags"].([]any)
	assert.True(t, ok)
	assert.Equal(t, 2, len(tags))
	assert.Equal(t, any("prod"), tags[0])
	assert.Equal(t, any("v2"), tags[1])

	cluster, ok := result["cluster"].(map[string]any)
	assert.True(t, ok)
	assert.Equal(t, any("us-east-1"), cluster["region"])

	node, ok := cluster["node"].(map[string]any)
	assert.True(t, ok)
	assert.Equal(t, any("us-east-1a"), node["zone"])

	config, ok := node["config"].(map[string]any)
	assert.True(t, ok)
	assert.Equal(t, any("30"), config["timeout"])
	assert.Equal(t, any("3"), config["retries"])
}

func TestDecode_InvalidSyntax(t *testing.T) {
	t.Parallel()

	wantErr := yamlv4.Load(fixtureInvalidSyntax, new(map[string]any))
	wantLoadErr, ok := errors.AsType[*yamlv4.LoadError](wantErr)
	assert.True(t, ok)

	_, err := yaml.Decode(fixtureInvalidSyntax)

	loadErr, ok := errors.AsType[*yamlv4.LoadError](err)
	assert.True(t, ok)
	assert.Equal(t, wantLoadErr.Stage, loadErr.Stage)
	assert.Equal(t, wantLoadErr.Message, loadErr.Message)
	assert.Equal(t, 2, loadErr.Mark.Line)
	assert.Equal(t, 7, loadErr.Mark.Column)
	assert.Equal(t, wantErr.Error(), err.Error())
}

func TestDecode_TrailingGarbage(t *testing.T) {
	t.Parallel()

	_, err := yaml.Decode(fixtureTrailingGarbage)

	assert.EqualError(t, err, `trailing garbage after YAML document`)
}

func TestDecode_TrailingWhitespaceSucceeds(t *testing.T) {
	t.Parallel()

	payload := []byte("name: testapp\n  \n")
	result, err := yaml.Decode(payload)

	assert.NoError(t, err)
	assert.Equal(t, any("testapp"), result["name"])
}

func TestDecode_TrailingTabLineSucceeds(t *testing.T) {
	t.Parallel()

	payload := []byte("name: testapp\n\t\n")
	result, err := yaml.Decode(payload)

	assert.NoError(t, err)
	assert.Equal(t, any("testapp"), result["name"])
}

func TestDecode_EmptyValid(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode([]byte(""))

	assert.NoError(t, err)
	assert.Zero(t, result)
}

func TestDecode_NilInput(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode(nil)

	assert.NoError(t, err)
	assert.Zero(t, result)
}

func TestDecode_NumbersKeepTheirSourceText(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode(fixtureNumbers)

	assert.NoError(t, err)
	assert.Equal(t, any("1000000"), result["million"])
	assert.Equal(t, any("18446744073709551615"), result["max_uint64"])
	assert.Equal(t, any("999999999999999999999999999999"), result["quoted"])
	assert.Equal(t, any("08"), result["leading_zero"])
	assert.Equal(t, any("1_000"), result["underscored"])
}

func TestDecode_PlainScalarsAreText(t *testing.T) {
	t.Parallel()

	input := "octal: 0755\nfloat: 1.10\nunderscore: 1_000\ndate: 2024-01-02\nexp: 1e21\nhex: 0x1F\ninf: .inf\n" +
		"huge: 999999999999999999999999999999\nhexhuge: 0xFFFFFFFFFFFFFFFFFF\nbool: True\n"

	result, err := yaml.Decode([]byte(input))

	assert.NoError(t, err)
	assert.Equal(t, map[string]any{
		"octal":      "0755",
		"float":      "1.10",
		"underscore": "1_000",
		"date":       "2024-01-02",
		"exp":        "1e21",
		"hex":        "0x1F",
		"inf":        ".inf",
		"huge":       "999999999999999999999999999999",
		"hexhuge":    "0xFFFFFFFFFFFFFFFFFF",
		"bool":       "True",
	}, result)
}

func TestDecode_NullsStayNil(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode([]byte("tilde: ~\nword: null\nbare:\nempty: ''\nlist: [a, null]\n"))

	assert.NoError(t, err)
	assert.Equal(t, map[string]any{
		"tilde": nil,
		"word":  nil,
		"bare":  nil,
		"empty": "",
		"list":  []any{"a", nil},
	}, result)
}

func TestDecode_ExplicitTagsFail(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name   string
		input  string
		tag    string
		line   int
		column int
	}{
		{"local", "a: !secret x\n", "!secret", 1, 4},
		{"local quoted", "a: !secret \"quoted\"\n", "!secret", 1, 4},
		{"int", "a: !!int 7\n", "!!int", 1, 4},
		{"empty str", "a: !!str\n", "!!str", 1, 4},
		{"float", "a: !!float 1e3\n", "!!float", 1, 4},
		{"bool", "a: !!bool true\n", "!!bool", 1, 4},
		{"null", "a: !!null\n", "!!null", 1, 4},
		{"null document", "--- !!null\n", "!!null", 1, 5},
		{"binary", "a: !!binary aGVsbG8=\n", "!!binary", 1, 4},
		{"timestamp", "a: !!timestamp 2024-01-02\n", "!!timestamp", 1, 4},
		{"verbatim", "a: !<tag:yaml.org,2002:str> x\n", "!!str", 1, 4},
		{"tagged key", "!!str k: v\n", "!!str", 1, 1},
		{"tagged list", "a: !reset [1, 2]\n", "!reset", 1, 4},
		{"tagged sequence", "a: !!seq [1]\n", "!!seq", 1, 4},
		{"tagged map", "a: !!map {b: 1}\n", "!!map", 1, 4},
		{"tagged root", "--- !foo\na: 1\n", "!foo", 1, 5},
		{"handle", "%TAG !e! tag:example.com,2000:\n---\na: !e!x y\n", "tag:example.com,2000:x", 3, 4},
		{"nested", "a:\n  b:\n    c: !secret x\n", "!secret", 3, 8},
		{"alias to tagged anchor", "x: &b !foo y\nc: *b\n", "!foo", 1, 4},
		{"bare", "a: ! 5\n", "!", 1, 4},
		{"bare empty", "a: !\n", "!", 1, 4},
		{"bare null", "a: ! ~\n", "!", 1, 4},
		{"bare list", "a: ! [1, 2]\n", "!", 1, 4},
	}

	for _, testCase := range testCases {
		_, err := yaml.Decode([]byte(testCase.input))

		want := fmt.Sprintf("line %d, column %d: YAML tag %q is not supported", testCase.line, testCase.column, testCase.tag)
		assert.EqualError(t, err, want, testCase.name)
		assert.Equal(t, "values are read as written, without resolving tags", errlines.Note(err), testCase.name)
		assert.Equal(t, "", errlines.Hint(err), testCase.name)
		assert.Zero(t, errors.Unwrap(err), testCase.name)
	}
}

func TestDecode_ListsKeepCommasAndNesting(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode([]byte("tags: [\"a,b\", c]\nnested: [[x], {k: 1}]\nempty: []\n"))

	assert.NoError(t, err)
	assert.Equal(t, map[string]any{
		"tags":   []any{"a,b", "c"},
		"nested": []any{[]any{"x"}, map[string]any{"k": "1"}},
		"empty":  []any{},
	}, result)
}

func TestDecode_AnchorsAliasesAndMerges(t *testing.T) {
	t.Parallel()

	input := "base: &base\n  port: 80\n  host: h\nsingle:\n  <<: *base\n  host: x\nlisted:\n  <<: [*base]\nref: *base\n"

	result, err := yaml.Decode([]byte(input))

	assert.NoError(t, err)
	assert.Equal(t, any(map[string]any{"port": "80", "host": "h"}), result["base"])
	assert.Equal(t, any(map[string]any{"port": "80", "host": "x"}), result["single"])
	assert.Equal(t, any(map[string]any{"port": "80", "host": "h"}), result["listed"])
	assert.Equal(t, any(map[string]any{"port": "80", "host": "h"}), result["ref"])
}

func TestDecode_AliasCyclesFailWithoutCrashing(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name   string
		input  string
		line   int
		column int
	}{
		{"self", "t: &a [*a]\n", 1, 8},
		{"mutual", "a: &x [&y [*x, *y]]\n", 1, 12},
	}

	for _, testCase := range testCases {
		wantErr := yamlv4.Load([]byte(testCase.input), new(map[string]any))
		wantLoadErr, ok := errors.AsType[*yamlv4.LoadError](wantErr)
		assert.True(t, ok, testCase.name)

		_, err := yaml.Decode([]byte(testCase.input))

		loadErr, ok := errors.AsType[*yamlv4.LoadError](err)
		assert.True(t, ok, testCase.name)
		assert.Equal(t, wantLoadErr.Stage, loadErr.Stage, testCase.name)
		assert.Equal(t, wantLoadErr.Message, loadErr.Message, testCase.name)
		assert.Equal(t, testCase.line, loadErr.Mark.Line, testCase.name)
		assert.Equal(t, testCase.column, loadErr.Mark.Column, testCase.name)
		assert.Equal(t, wantErr.Error(), err.Error(), testCase.name)
	}
}

func TestDecode_ExcessiveAliasingFails(t *testing.T) {
	t.Parallel()

	input := "a: &a [x, x, x]\nb: &b [*a, *a, *a]\n" +
		"c: &c [*b, *b, *b, *b, *b, *b, *b, *b, *b]\nd: &d [*c, *c, *c, *c, *c, *c, *c, *c, *c]\n" +
		"e: &e [*d, *d, *d, *d, *d, *d, *d, *d, *d]\nf: &f [*e, *e, *e, *e, *e, *e, *e, *e, *e]\n" +
		"g: &g [*f, *f, *f, *f, *f, *f, *f, *f, *f]\nh: &h [*g, *g, *g, *g, *g, *g, *g, *g, *g]\n" +
		"i: [*h, *h, *h, *h, *h, *h, *h, *h, *h]\n"

	wantErr := yamlv4.Load([]byte(input), new(map[string]any))
	wantLoadErr, ok := errors.AsType[*yamlv4.LoadError](wantErr)
	assert.True(t, ok)

	_, err := yaml.Decode([]byte(input))

	loadErr, ok := errors.AsType[*yamlv4.LoadError](err)
	assert.True(t, ok)
	assert.Equal(t, wantLoadErr.Stage, loadErr.Stage)
	assert.Equal(t, wantLoadErr.Message, loadErr.Message)
	assert.Equal(t, 2, loadErr.Mark.Line)
	assert.Equal(t, 16, loadErr.Mark.Column)
	assert.Equal(t, wantErr.Error(), err.Error())
}

func TestDecode_DuplicateKeys(t *testing.T) {
	t.Parallel()

	_, err := yaml.Decode([]byte("a: 1\na: 2\n"))

	_, ok := errors.AsType[*yamlv4.LoadErrors](err)
	assert.True(t, ok)

	loadErr, ok := errors.AsType[*yamlv4.LoadError](err)
	assert.True(t, ok)
	assert.Equal(t, 2, loadErr.Mark.Line)
	assert.Equal(t, 1, loadErr.Mark.Column)
}

func TestDecode_NonMappingTopLevelFails(t *testing.T) {
	t.Parallel()

	for _, input := range []string{"[1, 2, 3]\n", "\"hello\"\n", "123\n", "hello\n", "--- !!str x\n"} {
		_, err := yaml.Decode([]byte(input))

		assert.EqualError(t, err, "top-level YAML document must be a mapping", "input %q", input)
	}
}

func TestDecode_NullAndCommentOnlyDocumentsAreEmpty(t *testing.T) {
	t.Parallel()

	for _, input := range []string{"null\n", "~\n", "# only a comment\n", "---\n", "...\n"} {
		result, err := yaml.Decode([]byte(input))

		assert.NoError(t, err, "input %q", input)
		assert.Equal(t, map[string]any{}, result, "input %q", input)
	}
}

func TestDecode_WhitespaceOnlyDocumentsAreEmpty(t *testing.T) {
	t.Parallel()

	for _, input := range []string{" \n  \n", "\r\n", "\t\n"} {
		result, err := yaml.Decode([]byte(input))

		assert.NoError(t, err, "input %q", input)
		assert.Equal(t, map[string]any{}, result, "input %q", input)
	}
}
