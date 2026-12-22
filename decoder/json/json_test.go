package json_test

import (
	"encoding/json/jsontext"
	"io"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga/decoder"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

var (
	//go:embed testdata/duplicate_keys.json
	fixtureDuplicateKeys []byte

	//go:embed testdata/invalid_array.json
	fixtureInvalidArray []byte

	//go:embed testdata/invalid_syntax.json
	fixtureInvalidSyntax []byte

	//go:embed testdata/invalid_utf8.json
	fixtureInvalidUTF8 []byte

	//go:embed testdata/null.json
	fixtureNull []byte

	//go:embed testdata/numbers.json
	fixtureNumbers []byte

	//go:embed testdata/trailing_garbage.json
	fixtureTrailingGarbage []byte

	//go:embed testdata/valid_flat.json
	fixtureValidFlat []byte

	//go:embed testdata/valid_nested.json
	fixtureValidNested []byte
)

func at(line, column int) decoder.Pos {
	return decoder.Pos{Line: line, Column: column}
}

func TestDecode_ValidFlat(t *testing.T) {
	t.Parallel()

	result, err := json.Decode(fixtureValidFlat)

	want := decoder.NewObject()
	want.At(at(2, 3)).Set("name").At(at(2, 11)).String("testapp")
	want.At(at(3, 3)).Set("port").At(at(3, 11)).Number("8080")
	want.At(at(4, 3)).Set("debug").At(at(4, 12)).Bool(true)

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_ValidNested(t *testing.T) {
	t.Parallel()

	result, err := json.Decode(fixtureValidNested)

	config := decoder.NewObject()
	config.At(at(7, 9)).Set("timeout").At(at(7, 20)).Number("30")
	config.At(at(8, 9)).Set("retries").At(at(8, 20)).Number("3")

	node := decoder.NewObject()
	node.At(at(5, 7)).Set("zone").At(at(5, 15)).String("us-east-1a")
	node.At(at(6, 7)).Set("config").At(at(6, 17)).Object(config)

	cluster := decoder.NewObject()
	cluster.At(at(3, 5)).Set("region").At(at(3, 15)).String("us-east-1")
	cluster.At(at(4, 5)).Set("node").At(at(4, 13)).Object(node)

	want := decoder.NewObject()
	want.At(at(2, 3)).Set("cluster").At(at(2, 14)).Object(cluster)
	want.At(at(12, 3)).Set("tags").At(at(12, 11)).List(decoder.String("prod").At(at(12, 12)), decoder.String("v2").At(at(12, 20)))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_InvalidSyntax(t *testing.T) {
	t.Parallel()

	_, err := json.Decode(fixtureInvalidSyntax)

	assert.EqualError(t, err, "line 5, column 1: unexpected EOF")
	assert.Equal(t, "", errlines.Note(err))
	assert.IsError(t, err, io.ErrUnexpectedEOF)

	syntacticErr := assertx.ErrorAs[*jsontext.SyntacticError](t, err)
	assert.Equal(t, int64(len(fixtureInvalidSyntax)), syntacticErr.ByteOffset)
}

func TestDecode_InvalidArray(t *testing.T) {
	t.Parallel()

	_, err := json.Decode(fixtureInvalidArray)

	assert.EqualError(t, err, "line 1, column 1: top-level JSON value must be an object")
	assertx.NoErrorCause(t, err)
}

func TestDecode_TopLevelScalarsAreRejected(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		input string
		want  string
	}{
		{"42", "line 1, column 1: top-level JSON value must be an object"},
		{"\"text\"", "line 1, column 1: top-level JSON value must be an object"},
		{"true", "line 1, column 1: top-level JSON value must be an object"},
		{"\n\n  [1]", "line 3, column 3: top-level JSON value must be an object"},
	}

	for _, testCase := range testCases {
		_, err := json.Decode([]byte(testCase.input))

		assert.EqualError(t, err, testCase.want, "input %q", testCase.input)
		assertx.NoErrorCause(t, err, "input %q", testCase.input)
	}
}

func TestDecode_TrailingGarbage(t *testing.T) {
	t.Parallel()

	_, err := json.Decode(fixtureTrailingGarbage)

	assert.EqualError(t, err, "line 1, column 23: invalid character 'a' in literal true (expecting 'u')")

	syntacticErr := assertx.ErrorAs[*jsontext.SyntacticError](t, err)
	assert.Equal(t, int64(22), syntacticErr.ByteOffset)
}

func TestDecode_TrailingValuesAreRejected(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		input string
		want  string
	}{
		{`{"a": 1} {"b": 2}`, "line 1, column 10: trailing content after JSON document"},
		{`{"a": 1} 42`, "line 1, column 10: trailing content after JSON document"},
		{"null {}", "line 1, column 6: trailing content after JSON document"},
		{"{}\n\n  []", "line 3, column 3: trailing content after JSON document"},
	}

	for _, testCase := range testCases {
		_, err := json.Decode([]byte(testCase.input))

		assert.EqualError(t, err, testCase.want, "input %q", testCase.input)
		assertx.NoErrorCause(t, err, "input %q", testCase.input)
	}
}

func TestDecode_TruncatedLiteralKeepsItsSyntaxError(t *testing.T) {
	t.Parallel()

	_, err := json.Decode([]byte("tru"))

	assert.EqualError(t, err, "line 1, column 4: unexpected EOF")
	assert.IsError(t, err, io.ErrUnexpectedEOF)

	assertx.ErrorAs[*jsontext.SyntacticError](t, err)
}

func TestDecode_TrailingWhitespaceSucceeds(t *testing.T) {
	t.Parallel()

	payload := []byte("{\"name\": \"testapp\"}\n  \t  \n")
	result, err := json.Decode(payload)

	want := decoder.NewObject()
	want.At(at(1, 2)).Set("name").At(at(1, 10)).String("testapp")

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_EmptyIsEmptyConfig(t *testing.T) {
	t.Parallel()

	result, err := json.Decode([]byte(""))

	assert.NoError(t, err)
	assert.Equal(t, decoder.NewObject(), result)
}

func TestDecode_NilInput(t *testing.T) {
	t.Parallel()

	result, err := json.Decode(nil)

	assert.NoError(t, err)
	assert.Equal(t, decoder.NewObject(), result)
}

func TestDecode_WhitespaceOnlyIsEmptyConfig(t *testing.T) {
	t.Parallel()

	result, err := json.Decode([]byte(" \t\r\n  \n"))

	assert.NoError(t, err)
	assert.Equal(t, decoder.NewObject(), result)
}

func TestDecode_NonJSONWhitespaceIsSyntaxError(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		input    string
		position string
	}{
		{"\f", "line 1, column 1"},
		{"\v", "line 1, column 1"},
		{"\u00a0", "line 1, column 1"},
		{" \f ", "line 1, column 2"},
	}

	for _, testCase := range testCases {
		_, err := json.Decode([]byte(testCase.input))

		assert.Error(t, err, "input %q", testCase.input)
		syntacticErr := assertx.ErrorAs[*jsontext.SyntacticError](t, err, "input %q", testCase.input)
		assert.Equal(t, testCase.position+": "+syntacticErr.Err.Error(), err.Error(), "input %q", testCase.input)
		assert.Equal(t, []string(nil), errlines.Origins(err), "input %q", testCase.input)
		assert.Equal(t, "", errlines.Note(err), "input %q", testCase.input)
		assert.Equal(t, "", errlines.Hint(err), "input %q", testCase.input)
	}
}

func TestDecode_NullDocument(t *testing.T) {
	t.Parallel()

	result, err := json.Decode(fixtureNull)

	assert.NoError(t, err)
	assert.Equal(t, decoder.NewObject(), result)
}

func TestDecode_DuplicateKeys(t *testing.T) {
	t.Parallel()

	_, err := json.Decode(fixtureDuplicateKeys)

	assert.EqualError(t, err, `line 3, column 3: duplicate key "port", first declared at line 2, column 3`)
	assert.Equal(t, "", errlines.Note(err))
	assert.IsError(t, err, jsontext.ErrDuplicateName)

	syntacticErr := assertx.ErrorAs[*jsontext.SyntacticError](t, err)
	assert.Equal(t, jsontext.Pointer("/port"), syntacticErr.JSONPointer)
}

func TestDecode_DuplicateKeysInNestedObjects(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		input string
		want  string
	}{
		{"nested", `{"a": {"x": 1, "y": 2, "x": 3}}`, `line 1, column 24: duplicate key "x", first declared at line 1, column 8`},
		{"in an array element", `{"a": [{"x": 1, "x": 2}]}`, `line 1, column 17: duplicate key "x", first declared at line 1, column 9`},
		{"escaped pointer characters", `{"a/b~c": 1, "a/b~c": 2}`, `line 1, column 14: duplicate key "a/b~c", first declared at line 1, column 2`},
		{"escaped spelling", `{"a": 1, "a": 2}`, `line 1, column 10: duplicate key "a", first declared at line 1, column 2`},
		{"after multi-byte characters", "{\"é\": 1,\n \"é\": 2}", `line 2, column 2: duplicate key "é", first declared at line 1, column 2`},
	}

	for _, testCase := range testCases {
		_, err := json.Decode([]byte(testCase.input))

		assert.EqualError(t, err, testCase.want, testCase.name)
		assert.IsError(t, err, jsontext.ErrDuplicateName, testCase.name)
	}
}

func TestDecode_InvalidUTF8(t *testing.T) {
	t.Parallel()

	_, err := json.Decode(fixtureInvalidUTF8)

	assert.EqualError(t, err, "line 1, column 11: invalid UTF-8")

	syntacticErr := assertx.ErrorAs[*jsontext.SyntacticError](t, err)
	assert.Equal(t, jsontext.Pointer("/name"), syntacticErr.JSONPointer)
	assert.Equal(t, int64(10), syntacticErr.ByteOffset)
}

func TestDecode_NumbersKeepTheirLiteralText(t *testing.T) {
	t.Parallel()

	result, err := json.Decode(fixtureNumbers)

	list := decoder.List(
		decoder.Number("1").At(at(7, 23)),
		decoder.Number("2.0").At(at(7, 26)),
		decoder.Number("-3").At(at(7, 31)),
	)

	nested := decoder.NewObject()
	nested.At(at(7, 14)).Set("list").At(at(7, 22)).Value(list)

	want := decoder.NewObject()
	want.At(at(2, 3)).Set("million").At(at(2, 14)).Number("1000000")
	want.At(at(3, 3)).Set("exact").At(at(3, 12)).Number("9007199254740993")
	want.At(at(4, 3)).Set("max_uint64").At(at(4, 17)).Number("18446744073709551615")
	want.At(at(5, 3)).Set("min_int64").At(at(5, 16)).Number("-9223372036854775808")
	want.At(at(6, 3)).Set("ratio").At(at(6, 12)).Number("1.5")
	want.At(at(7, 3)).Set("nested").At(at(7, 13)).Object(nested)

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_NumbersOutsideEveryRangeAreText(t *testing.T) {
	t.Parallel()

	result, err := json.Decode([]byte(`{"a": 1e500, "b": 99999999999999999999, "c": 1.10, "d": 8080.0, "e": 1e3, "f": [18446744073709551616], "g": {"h": -9223372036854775809}}`))

	assert.NoError(t, err)

	texts := make(map[string]string)

	for _, entry := range result.Entries() {
		texts[entry.Key] = entry.Value.Text()

		if entry.Value.Kind() != decoder.KindNumber && entry.Value.Kind() != decoder.KindList && entry.Value.Kind() != decoder.KindObject {
			t.Errorf("key %q has kind %v", entry.Key, entry.Value.Kind())
		}
	}

	assert.Equal(t, map[string]string{
		"a": "1e500",
		"b": "99999999999999999999",
		"c": "1.10",
		"d": "8080.0",
		"e": "1e3",
		"f": "",
		"g": "",
	}, texts)
}

func TestDecode_BoolsNullsAndEmptyContainers(t *testing.T) {
	t.Parallel()

	result, err := json.Decode([]byte(`{"gone": null, "items": [null, true], "empty": [], "section": {}}`))

	want := decoder.NewObject()
	want.At(at(1, 2)).Set("gone").At(at(1, 10)).Null()
	want.At(at(1, 16)).Set("items").At(at(1, 25)).List(decoder.Null().At(at(1, 26)), decoder.Bool(true).At(at(1, 32)))
	want.At(at(1, 39)).Set("empty").At(at(1, 48)).List()
	want.At(at(1, 52)).Set("section").At(at(1, 63)).Object(decoder.NewObject())

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_ListsAndMapsKeepCommas(t *testing.T) {
	t.Parallel()

	result, err := json.Decode([]byte(`{"tags": ["a,b", "c"], "nested": [["x"], {"k": 1}]}`))

	inner := decoder.NewObject()
	inner.At(at(1, 43)).Set("k").At(at(1, 48)).Number("1")

	want := decoder.NewObject()
	want.At(at(1, 2)).Set("tags").At(at(1, 10)).List(decoder.String("a,b").At(at(1, 11)), decoder.String("c").At(at(1, 18)))
	want.At(at(1, 24)).Set("nested").At(at(1, 34)).List(
		decoder.List(decoder.String("x").At(at(1, 36))).At(at(1, 35)),
		decoder.ObjectValue(inner).At(at(1, 42)),
	)

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_ListOfMapsKeepsEachMap(t *testing.T) {
	t.Parallel()

	result, err := json.Decode([]byte(`{"servers": [{"name": "a", "port": 1}, {"name": "b"}]}`))

	first := decoder.NewObject()
	first.At(at(1, 15)).Set("name").At(at(1, 23)).String("a")
	first.At(at(1, 28)).Set("port").At(at(1, 36)).Number("1")

	second := decoder.NewObject()
	second.At(at(1, 41)).Set("name").At(at(1, 49)).String("b")

	want := decoder.NewObject()
	want.At(at(1, 2)).Set("servers").At(at(1, 13)).List(decoder.ObjectValue(first).At(at(1, 14)), decoder.ObjectValue(second).At(at(1, 40)))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_ColumnsCountCharacters(t *testing.T) {
	t.Parallel()

	result, err := json.Decode([]byte("{\"é\": \"ü\",\n \"x\": \"日本\", \"y\": 1}"))

	want := decoder.NewObject()
	want.At(at(1, 2)).Set("é").At(at(1, 7)).String("ü")
	want.At(at(2, 2)).Set("x").At(at(2, 7)).String("日本")
	want.At(at(2, 13)).Set("y").At(at(2, 18)).Number("1")

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

// The empty-string key ensures object != nil in reader.wrap so the
// ErrDuplicateName && object != nil guard is exercised for a non-duplicate error.
func TestDecode_NonDuplicateSyntaxErrorInsideObject(t *testing.T) {
	t.Parallel()

	_, err := json.Decode([]byte(`{"": 1, }`))

	assert.EqualError(t, err, "line 1, column 7: invalid character ',' at start of value")
	assertx.ErrorAs[*jsontext.SyntacticError](t, err)
}
