package yaml_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/conga-sh/conga/internal/assertx"

	_ "embed"

	yamlv4 "go.yaml.in/yaml/v4"

	"github.com/conga-sh/conga/decoder"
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

func at(line, column int) decoder.Pos {
	return decoder.Pos{Line: line, Column: column}
}

func TestDecode_ValidFlat(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode(fixtureValidFlat)

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("name").At(at(1, 7)).String("testapp")
	want.At(at(2, 1)).Set("port").At(at(2, 7)).String("8080")
	want.At(at(3, 1)).Set("debug").At(at(3, 8)).String("true")

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_ValidNested(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode(fixtureValidNested)

	config := decoder.NewObject()
	config.At(at(6, 7)).Set("timeout").At(at(6, 16)).String("30")
	config.At(at(7, 7)).Set("retries").At(at(7, 16)).String("3")

	node := decoder.NewObject()
	node.At(at(4, 5)).Set("zone").At(at(4, 11)).String("us-east-1a")
	node.At(at(5, 5)).Set("config").At(at(6, 7)).Object(config)

	cluster := decoder.NewObject()
	cluster.At(at(2, 3)).Set("region").At(at(2, 11)).String("us-east-1")
	cluster.At(at(3, 3)).Set("node").At(at(4, 5)).Object(node)

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("cluster").At(at(2, 3)).Object(cluster)
	want.At(at(8, 1)).Set("tags").At(at(9, 3)).List(decoder.String("prod").At(at(9, 5)), decoder.String("v2").At(at(10, 5)))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_InvalidSyntax(t *testing.T) {
	t.Parallel()

	wantErr := yamlv4.Load(fixtureInvalidSyntax, new(map[string]any))
	wantLoadErr, ok := errors.AsType[*yamlv4.LoadError](wantErr)
	assert.True(t, ok)

	_, err := yaml.Decode(fixtureInvalidSyntax)

	assert.EqualError(t, err, "line 2, column 7: "+wantLoadErr.Message)

	loadErr, ok := errors.AsType[*yamlv4.LoadError](err)
	assert.True(t, ok)
	assert.Equal(t, wantLoadErr.Stage, loadErr.Stage)
	assert.Equal(t, 2, loadErr.Mark.Line)
	assert.Equal(t, 7, loadErr.Mark.Column)
	assert.Equal(t, wantErr.Error(), loadErr.Error())
}

func TestDecode_LoadErrorContextIsTheNote(t *testing.T) {
	t.Parallel()

	_, err := yaml.Decode([]byte("a: [1, 2\n"))

	assert.EqualError(t, err, "line 2, column 1: did not find expected ',' or ']'")
	assert.Equal(t, "while parsing a flow sequence (at line 1, column 4)", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))

	_, ok := errors.AsType[*yamlv4.LoadError](err)
	assert.True(t, ok)
}

func TestDecode_SeveralLoadErrorsAreCounted(t *testing.T) {
	t.Parallel()

	_, err := yaml.Decode([]byte("? [a]\n: 1\nx: 2\n? {b: 1}\n: 3\n"))

	assert.EqualError(t, err, "line 1, column 3: cannot construct !!seq into string, and 1 other error(s)")
	assert.Equal(t, "", errlines.Note(err))
	assert.NotZero(t, errors.Unwrap(err))

	_, ok := errors.AsType[*yamlv4.LoadErrors](err)
	assert.True(t, ok)
}

func TestDecode_ErrorWithoutContextHasNoNote(t *testing.T) {
	t.Parallel()

	_, err := yaml.Decode([]byte("a: *x\n"))

	assert.EqualError(t, err, "line 1, column 4: unknown anchor 'x' referenced")
	assert.Equal(t, "", errlines.Note(err))
}

func TestDecode_TrailingGarbage(t *testing.T) {
	t.Parallel()

	_, err := yaml.Decode(fixtureTrailingGarbage)

	assert.EqualError(t, err, `line 3, column 1: trailing garbage after YAML document`)
	assert.Zero(t, errors.Unwrap(err))
}

func TestDecode_InvalidTrailingDocumentIsALoadError(t *testing.T) {
	t.Parallel()

	_, err := yaml.Decode([]byte("a: 1\n---\nb: [1\n"))

	assert.EqualError(t, err, "line 4, column 1: did not find expected ',' or ']'")

	_, ok := errors.AsType[*yamlv4.LoadError](err)
	assert.True(t, ok)
}

func TestDecode_TrailingWhitespaceSucceeds(t *testing.T) {
	t.Parallel()

	payload := []byte("name: testapp\n  \n")
	result, err := yaml.Decode(payload)

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("name").At(at(1, 7)).String("testapp")

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_TrailingTabLineSucceeds(t *testing.T) {
	t.Parallel()

	payload := []byte("name: testapp\n\t\n")
	result, err := yaml.Decode(payload)

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("name").At(at(1, 7)).String("testapp")

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_EmptyValid(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode([]byte(""))

	assert.NoError(t, err)
	assert.Equal(t, decoder.NewObject(), result)
}

func TestDecode_NilInput(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode(nil)

	assert.NoError(t, err)
	assert.Equal(t, decoder.NewObject(), result)
}

func TestDecode_NumbersKeepTheirSourceText(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode(fixtureNumbers)

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("million").At(at(1, 10)).String("1000000")
	want.At(at(2, 1)).Set("max_uint64").At(at(2, 13)).String("18446744073709551615")
	want.At(at(3, 1)).Set("quoted").At(at(3, 9)).String("999999999999999999999999999999")
	want.At(at(4, 1)).Set("leading_zero").At(at(4, 15)).String("08")
	want.At(at(5, 1)).Set("underscored").At(at(5, 14)).String("1_000")

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_PlainScalarsAreText(t *testing.T) {
	t.Parallel()

	input := "octal: 0755\nfloat: 1.10\nunderscore: 1_000\ndate: 2024-01-02\nexp: 1e21\nhex: 0x1F\ninf: .inf\n" +
		"huge: 999999999999999999999999999999\nhexhuge: 0xFFFFFFFFFFFFFFFFFF\nbool: True\n"

	result, err := yaml.Decode([]byte(input))

	assert.NoError(t, err)

	texts := make(map[string]string)

	for _, entry := range result.Entries() {
		assert.Equal(t, decoder.KindString, entry.Value.Kind(), entry.Key)

		texts[entry.Key] = entry.Value.Text()
	}

	assert.Equal(t, map[string]string{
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
	}, texts)
}

func TestDecode_NullsStayNull(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode([]byte("tilde: ~\nword: null\nbare:\nempty: ''\nlist: [a, null]\n"))

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("tilde").At(at(1, 8)).Null()
	want.At(at(2, 1)).Set("word").At(at(2, 7)).Null()
	want.At(at(3, 1)).Set("bare").At(at(3, 6)).Null()
	want.At(at(4, 1)).Set("empty").At(at(4, 8)).String("")
	want.At(at(5, 1)).Set("list").At(at(5, 7)).List(decoder.String("a").At(at(5, 8)), decoder.Null().At(at(5, 11)))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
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

	inner := decoder.NewObject()
	inner.At(at(2, 16)).Set("k").At(at(2, 19)).String("1")

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("tags").At(at(1, 7)).List(decoder.String("a,b").At(at(1, 8)), decoder.String("c").At(at(1, 15)))
	want.At(at(2, 1)).Set("nested").At(at(2, 9)).List(
		decoder.List(decoder.String("x").At(at(2, 11))).At(at(2, 10)),
		decoder.ObjectValue(inner).At(at(2, 15)),
	)
	want.At(at(3, 1)).Set("empty").At(at(3, 8)).List()

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_AnchorsAliasesAndMerges(t *testing.T) {
	t.Parallel()

	input := "defaults: &d\n  host: h\n  port: 1\nweb:\n  <<: *d\n  port: 2\nother: *d\n"

	result, err := yaml.Decode([]byte(input))

	defaults := decoder.NewObject()
	defaults.At(at(2, 3)).Set("host").At(at(2, 9)).String("h")
	defaults.At(at(3, 3)).Set("port").At(at(3, 9)).String("1")

	web := decoder.NewObject()
	web.At(at(6, 3)).Set("port").At(at(6, 9)).String("2")
	web.At(at(5, 3)).Set("host").At(at(5, 3)).String("h")

	other := decoder.NewObject()
	other.At(at(7, 8)).Set("host").At(at(7, 8)).String("h")
	other.At(at(7, 8)).Set("port").At(at(7, 8)).String("1")

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("defaults").At(at(1, 11)).Object(defaults)
	want.At(at(4, 1)).Set("web").At(at(5, 3)).Object(web)
	want.At(at(7, 1)).Set("other").At(at(7, 8)).Object(other)

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_MergeKeysAndAliasContentsTakeTheUsageSitePosition(t *testing.T) {
	t.Parallel()

	input := "a: &x\n  k: v\n  deep:\n    n: 1\nb:\n  <<: [*x, {z: 1}]\n  y: [1, *x]\n"

	result, err := yaml.Decode([]byte(input))

	assert.NoError(t, err)

	b := result.Entries()[1].Value.Object()
	entries := b.Entries()

	keys := make([]string, 0, len(entries))
	for _, entry := range entries {
		keys = append(keys, entry.Key)
	}

	// The written key comes first, then the merged keys in sorted order.
	assert.Equal(t, []string{"y", "deep", "k", "z"}, keys)

	for _, entry := range entries[1:] {
		assert.Equal(t, at(6, 3), entry.KeyPos, entry.Key)
		assert.Equal(t, at(6, 3), entry.Value.Pos(), entry.Key)
	}

	deep := entries[1].Value.Object().Entries()[0]
	assert.Equal(t, "n", deep.Key)
	assert.Equal(t, at(6, 3), deep.KeyPos)
	assert.Equal(t, at(6, 3), deep.Value.Pos())

	items := entries[0].Value.Items()
	assert.Equal(t, at(7, 7), items[0].Pos())
	assert.Equal(t, at(7, 10), items[1].Pos())

	for _, entry := range items[1].Object().Entries() {
		assert.Equal(t, at(7, 10), entry.KeyPos, entry.Key)
		assert.Equal(t, at(7, 10), entry.Value.Pos(), entry.Key)
	}
}

func TestDecode_WrittenKeyOverridesMergedKeyAtItsOwnPosition(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode([]byte("d: &d\n  port: 1\n  host: h\nw:\n  port: 2\n  <<: *d\n"))

	section := decoder.NewObject()
	section.At(at(5, 3)).Set("port").At(at(5, 9)).String("2")
	section.At(at(6, 3)).Set("host").At(at(6, 3)).String("h")

	entries := result.Entries()
	assertx.Len(t, entries, 2)
	assert.Equal(t, section, entries[1].Value.Object())
	assert.NoError(t, err)
}

func TestDecode_NullKeysAreSkipped(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode([]byte("a:\n  ~: 1\n  b: 2\n"))

	a := decoder.NewObject()
	a.At(at(3, 3)).Set("b").At(at(3, 6)).String("2")

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("a").At(at(2, 3)).Object(a)

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_QuotedMergeKeyIsAnOrdinaryKey(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode([]byte("\"<<\": 1\nb: 2\n"))

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("<<").At(at(1, 7)).String("1")
	want.At(at(2, 1)).Set("b").At(at(2, 4)).String("2")

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_AliasToMergeKeyIsAnOrdinaryKey(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode([]byte("m: &k \"<<\"\n*k : {x: 1}\nz: 2\n"))

	inner := decoder.NewObject()
	inner.At(at(2, 7)).Set("x").At(at(2, 10)).String("1")

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("m").At(at(1, 4)).String("<<")
	want.At(at(2, 1)).Set("<<").At(at(2, 6)).Object(inner)
	want.At(at(3, 1)).Set("z").At(at(3, 4)).String("2")

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_AliasKeyNamesAreResolved(t *testing.T) {
	t.Parallel()

	result, err := yaml.Decode([]byte("k: &key name\n*key : v\n"))

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("k").At(at(1, 4)).String("name")
	want.At(at(2, 1)).Set("name").At(at(2, 8)).String("v")

	assert.NoError(t, err)
	assert.Equal(t, want, result)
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
		assert.Equal(t, fmt.Sprintf("line %d, column %d: %s", testCase.line, testCase.column, wantLoadErr.Message), err.Error(), testCase.name)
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
	assert.Equal(t, "line 2, column 16: "+wantLoadErr.Message, err.Error())
}

func TestDecode_DuplicateKeys(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		input string
		want  string
	}{
		{"flat", "a: 1\na: 2\n", `line 2, column 1: duplicate key "a", first declared at line 1, column 1`},
		{"nested", "s:\n  x: 1\n  y: 2\n  x: 3\n", `line 4, column 3: duplicate key "x", first declared at line 2, column 3`},
		{"in a list item", "l:\n  - k: 1\n    k: 2\n", `line 3, column 5: duplicate key "k", first declared at line 2, column 5`},
		{"quoted over plain", "a: 1\n\"a\": 2\n", `line 2, column 1: duplicate key "a", first declared at line 1, column 1`},
		{"through an alias key", "k: &key a\na: 1\n*key : 2\n", `line 3, column 1: duplicate key "a", first declared at line 2, column 1`},
		{"explicit key", "? a\n: 1\n? a\n: 2\n", `line 3, column 3: duplicate key "a", first declared at line 1, column 3`},
	}

	for _, testCase := range testCases {
		_, err := yaml.Decode([]byte(testCase.input))

		assert.EqualError(t, err, testCase.want, testCase.name)
		assert.Equal(t, "", errlines.Note(err), testCase.name)
		assert.Zero(t, errors.Unwrap(err), testCase.name)
	}
}

func TestDecode_NonScalarKeysAreNotDuplicates(t *testing.T) {
	t.Parallel()

	_, err := yaml.Decode([]byte("? [a]\n: 1\n? [b]\n: 2\n"))

	_, isLoadError := errors.AsType[*yamlv4.LoadError](err)
	assert.True(t, isLoadError)
	assert.EqualError(t, err, `line 3, column 3: mapping key "" already defined at line 1`)
}

func TestDecode_NonMappingTopLevelFails(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		input string
		want  string
	}{
		{"[1, 2, 3]\n", "line 1, column 1: top-level YAML document must be a mapping"},
		{"\"hello\"\n", "line 1, column 1: top-level YAML document must be a mapping"},
		{"123\n", "line 1, column 1: top-level YAML document must be a mapping"},
		{"hello\n", "line 1, column 1: top-level YAML document must be a mapping"},
		{"# comment\n\n  - x\n", "line 3, column 3: top-level YAML document must be a mapping"},
		{"--- !!str x\n", "line 1, column 5: top-level YAML document must be a mapping"},
	}

	for _, testCase := range testCases {
		_, err := yaml.Decode([]byte(testCase.input))

		assert.EqualError(t, err, testCase.want, "input %q", testCase.input)
		assert.Zero(t, errors.Unwrap(err), "input %q", testCase.input)
	}
}

func TestDecode_NullAndCommentOnlyDocumentsAreEmpty(t *testing.T) {
	t.Parallel()

	for _, input := range []string{"null\n", "~\n", "# only a comment\n", "---\n", "...\n"} {
		result, err := yaml.Decode([]byte(input))

		assert.NoError(t, err, "input %q", input)
		assert.Equal(t, decoder.NewObject(), result, "input %q", input)
	}
}

func TestDecode_WhitespaceOnlyDocumentsAreEmpty(t *testing.T) {
	t.Parallel()

	for _, input := range []string{" \n  \n", "\r\n", "\t\n"} {
		result, err := yaml.Decode([]byte(input))

		assert.NoError(t, err, "input %q", input)
		assert.Equal(t, decoder.NewObject(), result, "input %q", input)
	}
}
