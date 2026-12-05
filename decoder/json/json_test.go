package json_test

import (
	"encoding/json/jsontext"
	"errors"
	"io"
	"reflect"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	jsonv2 "encoding/json/v2"

	"github.com/conga-sh/conga/decoder/json"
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

func TestDecode_ValidFlat(t *testing.T) {
	t.Parallel()

	result, err := json.Decode(fixtureValidFlat)

	assert.NoError(t, err)
	assert.Equal(t, any("testapp"), result["name"])
	assert.Equal(t, any("8080"), result["port"])
	assert.Equal(t, any(true), result["debug"])
}

func TestDecode_ValidNested(t *testing.T) {
	t.Parallel()

	result, err := json.Decode(fixtureValidNested)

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

	_, err := json.Decode(fixtureInvalidSyntax)

	assert.Error(t, err)
	assert.IsError(t, err, io.ErrUnexpectedEOF)

	syntacticErr, ok := errors.AsType[*jsontext.SyntacticError](err)
	assert.True(t, ok)
	assert.Equal(t, int64(len(fixtureInvalidSyntax)), syntacticErr.ByteOffset)
}

func TestDecode_InvalidArray(t *testing.T) {
	t.Parallel()

	_, err := json.Decode(fixtureInvalidArray)

	assert.Error(t, err)
	assert.Equal(t, "top-level JSON value must be an object", err.Error())

	semanticErr, ok := errors.AsType[*jsonv2.SemanticError](err)
	assert.True(t, ok)
	assert.Equal(t, jsontext.Kind('['), semanticErr.JSONKind)
	assert.Equal(t, reflect.TypeFor[map[string]any](), semanticErr.GoType)
}

func TestDecode_TrailingGarbage(t *testing.T) {
	t.Parallel()

	_, err := json.Decode(fixtureTrailingGarbage)

	assert.Error(t, err)

	syntacticErr, ok := errors.AsType[*jsontext.SyntacticError](err)
	assert.True(t, ok)
	assert.Equal(t, int64(20), syntacticErr.ByteOffset)
}

func TestDecode_TrailingWhitespaceSucceeds(t *testing.T) {
	t.Parallel()

	payload := []byte("{\"name\": \"testapp\"}\n  \t  \n")
	result, err := json.Decode(payload)

	assert.NoError(t, err)
	assert.Equal(t, any("testapp"), result["name"])
}

func TestDecode_EmptyIsEmptyConfig(t *testing.T) {
	t.Parallel()

	result, err := json.Decode([]byte(""))

	assert.NoError(t, err)
	assert.Equal(t, map[string]any{}, result)
}

func TestDecode_NilInput(t *testing.T) {
	t.Parallel()

	result, err := json.Decode(nil)

	assert.NoError(t, err)
	assert.Equal(t, map[string]any{}, result)
}

func TestDecode_WhitespaceOnlyIsEmptyConfig(t *testing.T) {
	t.Parallel()

	result, err := json.Decode([]byte(" \t\r\n  \n"))

	assert.NoError(t, err)
	assert.Equal(t, map[string]any{}, result)
}

func TestDecode_NonJSONWhitespaceIsSyntaxError(t *testing.T) {
	t.Parallel()

	for _, input := range []string{"\f", "\v", "\u00a0", " \f "} {
		_, err := json.Decode([]byte(input))

		_, ok := errors.AsType[*jsontext.SyntacticError](err)
		assert.True(t, ok, "input %q", input)
	}
}

func TestDecode_NullDocument(t *testing.T) {
	t.Parallel()

	result, err := json.Decode(fixtureNull)

	assert.NoError(t, err)
	assert.True(t, result != nil)
	assert.Zero(t, result)
}

func TestDecode_DuplicateKeys(t *testing.T) {
	t.Parallel()

	_, err := json.Decode(fixtureDuplicateKeys)

	assert.Error(t, err)
	assert.IsError(t, err, jsontext.ErrDuplicateName)

	syntacticErr, ok := errors.AsType[*jsontext.SyntacticError](err)
	assert.True(t, ok)
	assert.Equal(t, jsontext.Pointer("/port"), syntacticErr.JSONPointer)
}

func TestDecode_InvalidUTF8(t *testing.T) {
	t.Parallel()

	_, err := json.Decode(fixtureInvalidUTF8)

	assert.Error(t, err)

	syntacticErr, ok := errors.AsType[*jsontext.SyntacticError](err)
	assert.True(t, ok)
	assert.Equal(t, jsontext.Pointer("/name"), syntacticErr.JSONPointer)
	assert.Equal(t, int64(10), syntacticErr.ByteOffset)
}

func TestDecode_NumbersKeepTheirLiteralText(t *testing.T) {
	t.Parallel()

	result, err := json.Decode(fixtureNumbers)

	assert.NoError(t, err)
	assert.Equal(t, any("1000000"), result["million"])
	assert.Equal(t, any("9007199254740993"), result["exact"])
	assert.Equal(t, any("18446744073709551615"), result["max_uint64"])
	assert.Equal(t, any("-9223372036854775808"), result["min_int64"])
	assert.Equal(t, any("1.5"), result["ratio"])
	assert.Equal(t, any(map[string]any{"list": []any{"1", "2.0", "-3"}}), result["nested"])
}

func TestDecode_NumbersOutsideEveryRangeAreText(t *testing.T) {
	t.Parallel()

	result, err := json.Decode([]byte(`{"a": 1e500, "b": 99999999999999999999, "c": 1.10, "d": 8080.0, "e": 1e3, "f": [18446744073709551616], "g": {"h": -9223372036854775809}}`))

	assert.NoError(t, err)
	assert.Equal(t, map[string]any{
		"a": "1e500",
		"b": "99999999999999999999",
		"c": "1.10",
		"d": "8080.0",
		"e": "1e3",
		"f": []any{"18446744073709551616"},
		"g": map[string]any{"h": "-9223372036854775809"},
	}, result)
}

func TestDecode_ListsAndMapsKeepCommasAndNulls(t *testing.T) {
	t.Parallel()

	result, err := json.Decode([]byte(`{"tags": ["a,b", "c"], "nested": [["x"], {"k": 1}], "gone": null, "items": [null, true], "empty": []}`))

	assert.NoError(t, err)
	assert.Equal(t, map[string]any{
		"tags":   []any{"a,b", "c"},
		"nested": []any{[]any{"x"}, map[string]any{"k": "1"}},
		"gone":   nil,
		"items":  []any{nil, true},
		"empty":  []any{},
	}, result)
}

func TestDecode_ListOfMapsKeepsEachMap(t *testing.T) {
	t.Parallel()

	result, err := json.Decode([]byte(`{"servers": [{"name": "a", "port": 1}, {"name": "b"}]}`))

	assert.NoError(t, err)
	assert.Equal(t, map[string]any{"servers": []any{
		map[string]any{"name": "a", "port": "1"},
		map[string]any{"name": "b"},
	}}, result)
}
