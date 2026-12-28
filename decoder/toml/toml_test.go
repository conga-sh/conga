package toml_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	gotoml "github.com/pelletier/go-toml/v2"

	"github.com/conga-sh/conga/decoder"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

var (
	//go:embed testdata/duplicate_keys.toml
	fixtureDuplicateKeys []byte

	//go:embed testdata/invalid_syntax.toml
	fixtureInvalidSyntax []byte

	//go:embed testdata/trailing_garbage.toml
	fixtureTrailingGarbage []byte

	//go:embed testdata/valid_flat.toml
	fixtureValidFlat []byte

	//go:embed testdata/valid_nested.toml
	fixtureValidNested []byte
)

func TestDecode_ValidFlat(t *testing.T) {
	t.Parallel()

	result, err := toml.Decode(fixtureValidFlat)

	want := decoder.NewObject()
	want.Set("debug").Bool(true)
	want.Set("name").String("testapp")
	want.Set("port").Int(int64(8080))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_ValidNested(t *testing.T) {
	t.Parallel()

	result, err := toml.Decode(fixtureValidNested)

	config := decoder.NewObject()
	config.Set("retries").Int(int64(3))
	config.Set("timeout").Int(int64(30))

	node := decoder.NewObject()
	node.Set("config").Object(config)
	node.Set("zone").String("us-east-1a")

	cluster := decoder.NewObject()
	cluster.Set("node").Object(node)
	cluster.Set("region").String("us-east-1")

	want := decoder.NewObject()
	want.Set("cluster").Object(cluster)
	want.Set("tags").List(decoder.String("prod"), decoder.String("v2"))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_InvalidSyntax(t *testing.T) {
	t.Parallel()

	_, err := toml.Decode(fixtureInvalidSyntax)

	assert.EqualError(t, err, "line 3, column 8: unexpected character U+000A at start of value")
	assert.Equal(t, "", errlines.Note(err))

	decodeErr := assertx.ErrorAs[*gotoml.DecodeError](t, err)

	row, column := decodeErr.Position()
	assert.Equal(t, 3, row)
	assert.Equal(t, 8, column)
}

func TestDecode_DuplicateKeys(t *testing.T) {
	t.Parallel()

	_, err := toml.Decode(fixtureDuplicateKeys)

	assert.EqualError(t, err, "line 2, column 1: key port is already defined")

	decodeErr := assertx.ErrorAs[*gotoml.DecodeError](t, err)
	assert.Equal(t, gotoml.Key{"port"}, decodeErr.Key())
}

func TestDecode_TrailingGarbage(t *testing.T) {
	t.Parallel()

	_, err := toml.Decode(fixtureTrailingGarbage)

	assert.EqualError(t, err, "line 2, column 10: expected '=' after key")

	decodeErr := assertx.ErrorAs[*gotoml.DecodeError](t, err)

	row, column := decodeErr.Position()
	assert.Equal(t, 2, row)
	assert.Equal(t, 10, column)
}

func TestDecode_TrailingWhitespaceSucceeds(t *testing.T) {
	t.Parallel()

	payload := []byte("name = \"testapp\"\n  \t  \n")
	result, err := toml.Decode(payload)

	want := decoder.NewObject()
	want.Set("name").String("testapp")

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_EmptyValid(t *testing.T) {
	t.Parallel()

	result, err := toml.Decode([]byte(""))

	assert.NoError(t, err)
	assert.Equal(t, decoder.NewObject(), result)
}

func TestDecode_NilInput(t *testing.T) {
	t.Parallel()

	result, err := toml.Decode(nil)

	assert.NoError(t, err)
	assert.Equal(t, decoder.NewObject(), result)
}

func TestDecode_ListsKeepCommasAndNesting(t *testing.T) {
	t.Parallel()

	result, err := toml.Decode([]byte("tags = [\"a,b\", \"c\"]\nnested = [[\"x\"], [1, 2]]\nempty = []\n"))

	want := decoder.NewObject()
	want.Set("empty").List()
	want.Set("nested").List(
		decoder.List(decoder.String("x")),
		decoder.List(decoder.Int(int64(1)), decoder.Int(int64(2))),
	)
	want.Set("tags").List(decoder.String("a,b"), decoder.String("c"))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_NumbersKeepTheirType(t *testing.T) {
	t.Parallel()

	result, err := toml.Decode([]byte("name = 1.10\nport = 8080\n"))

	want := decoder.NewObject()
	want.Set("name").Float(1.1)
	want.Set("port").Int(int64(8080))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_TopLevelArrayOfTablesIsAnObject(t *testing.T) {
	t.Parallel()

	result, err := toml.Decode([]byte("[[servers]]\nname = \"a\"\n"))

	server := decoder.NewObject()
	server.Set("name").String("a")

	want := decoder.NewObject()
	want.Set("servers").List(decoder.ObjectValue(server))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_WhitespaceAndCommentOnlyFilesAreEmpty(t *testing.T) {
	t.Parallel()

	for _, input := range []string{" \n\t\n", "# only a comment\n", "  # indented comment\n\n"} {
		result, err := toml.Decode([]byte(input))

		assert.NoError(t, err, "input %q", input)
		assert.Equal(t, decoder.NewObject(), result, "input %q", input)
	}
}

func TestDecode_ListOfMapsKeepsEachMap(t *testing.T) {
	t.Parallel()

	result, err := toml.Decode([]byte("servers = [{name = \"a\", port = 1}, {name = \"b\"}]\n"))

	first := decoder.NewObject()
	first.Set("name").String("a")
	first.Set("port").Int(int64(1))

	second := decoder.NewObject()
	second.Set("name").String("b")

	want := decoder.NewObject()
	want.Set("servers").List(decoder.ObjectValue(first), decoder.ObjectValue(second))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_EntriesCarryNoPositionAndAreSorted(t *testing.T) {
	t.Parallel()

	result, err := toml.Decode([]byte("zeta = 1\nalpha = 2\n[sub]\nb = 1\na = 2\n"))

	assert.NoError(t, err)

	keys := make([]string, 0, result.Len())

	for _, entry := range result.Entries() {
		keys = append(keys, entry.Key)

		assert.Equal(t, decoder.Pos{}, entry.KeyPos, entry.Key)
		assert.Equal(t, decoder.Pos{}, entry.Value.Pos(), entry.Key)
	}

	assert.Equal(t, []string{"alpha", "sub", "zeta"}, keys)
}

func TestDecode_ValueTextIsExactAndParseable(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		input string
		kind  decoder.Kind
		text  string
	}{
		{"float with trailing zero", "v = 1.10", decoder.KindFloat, "1.1"},
		{"large exponent", "v = 1e21", decoder.KindFloat, "1e+21"},
		{"small decimal", "v = 0.000001", decoder.KindFloat, "1e-06"},
		{"whole float", "v = 8080.0", decoder.KindFloat, "8080"},
		{"exponent integer value", "v = 1e3", decoder.KindFloat, "1000"},
		{"integer", "v = 8080", decoder.KindInt, "8080"},
		{"offset date-time with fraction", "v = 2024-01-02T03:04:05.500+02:00", decoder.KindTime, "2024-01-02T03:04:05.5+02:00"},
		{"utc date-time written with a space", "v = 2024-01-02 03:04:05Z", decoder.KindTime, "2024-01-02T03:04:05Z"},
		{"local date-time", "v = 2024-01-02T03:04:05", decoder.KindTime, "2024-01-02T03:04:05"},
		{"local date", "v = 2024-01-02", decoder.KindTime, "2024-01-02"},
		{"local time", "v = 03:04:05", decoder.KindTime, "03:04:05"},
		{"bool", "v = true", decoder.KindBool, "true"},
		{"string", "v = \"1.10\"", decoder.KindString, "1.10"},
	}

	for _, testCase := range testCases {
		result, err := toml.Decode([]byte(testCase.input))

		assert.NoError(t, err, testCase.name)

		entries := result.Entries()
		assertx.Len(t, entries, 1, testCase.name)
		assert.Equal(t, testCase.kind, entries[0].Value.Kind(), testCase.name)
		assert.Equal(t, testCase.text, entries[0].Value.Text(), testCase.name)
	}
}

func TestDecode_ColumnCountsRunes(t *testing.T) {
	t.Parallel()

	t.Run("first line with trailing newline", func(t *testing.T) {
		t.Parallel()

		_, err := toml.Decode([]byte("a = \"üüü\" x\n"))

		assert.EqualError(t, err, "line 1, column 11: expected newline but got U+0078 'x'")
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		decodeErr := assertx.ErrorAs[*gotoml.DecodeError](t, err)
		row, column := decodeErr.Position()
		assert.Equal(t, 1, row)
		assert.Equal(t, 14, column)
	})

	t.Run("last line without trailing newline", func(t *testing.T) {
		t.Parallel()

		_, err := toml.Decode([]byte("a = 1\nb = \"üüü\" x"))

		assert.EqualError(t, err, "line 2, column 11: expected newline but got U+0078 'x'")
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		decodeErr := assertx.ErrorAs[*gotoml.DecodeError](t, err)
		row, column := decodeErr.Position()
		assert.Equal(t, 2, row)
		assert.Equal(t, 14, column)
	})

	t.Run("newline after multibyte runes", func(t *testing.T) {
		t.Parallel()

		_, err := toml.Decode([]byte("a = \"üüü\n"))

		assert.EqualError(t, err, "line 1, column 9: basic strings cannot have new lines")
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		decodeErr := assertx.ErrorAs[*gotoml.DecodeError](t, err)
		row, column := decodeErr.Position()
		assert.Equal(t, 1, row)
		assert.Equal(t, 12, column)
	})

	t.Run("unclosed string ending in a two-byte rune", func(t *testing.T) {
		t.Parallel()

		_, err := toml.Decode([]byte("name = \"café"))

		assert.EqualError(t, err, "line 1, column 12: unterminated basic string")
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		decodeErr := assertx.ErrorAs[*gotoml.DecodeError](t, err)
		row, column := decodeErr.Position()
		assert.Equal(t, 1, row)
		assert.Equal(t, 13, column)
	})

	t.Run("unclosed string ending in a three-byte rune", func(t *testing.T) {
		t.Parallel()

		_, err := toml.Decode([]byte("a = 1\nname = '東京"))

		assert.EqualError(t, err, "line 2, column 10: unterminated literal string")
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		decodeErr := assertx.ErrorAs[*gotoml.DecodeError](t, err)
		row, column := decodeErr.Position()
		assert.Equal(t, 2, row)
		assert.Equal(t, 14, column)
	})

	t.Run("unclosed array ending in a comment", func(t *testing.T) {
		t.Parallel()

		_, err := toml.Decode([]byte("a = [1, # é"))

		assert.EqualError(t, err, "line 1, column 11: array is incomplete")
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		decodeErr := assertx.ErrorAs[*gotoml.DecodeError](t, err)
		row, column := decodeErr.Position()
		assert.Equal(t, 1, row)
		assert.Equal(t, 12, column)
	})

	t.Run("invalid byte after a value", func(t *testing.T) {
		t.Parallel()

		_, err := toml.Decode([]byte("a = 1 \x80"))

		assert.EqualError(t, err, "line 1, column 7: expected newline but got U+0080")
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		decodeErr := assertx.ErrorAs[*gotoml.DecodeError](t, err)
		row, column := decodeErr.Position()
		assert.Equal(t, 1, row)
		assert.Equal(t, 7, column)
	})
}
