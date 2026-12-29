package hcl_test

import (
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	hashicorphcl "github.com/hashicorp/hcl/v2"

	"github.com/conga-sh/conga/decoder"
	"github.com/conga-sh/conga/decoder/hcl"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

var (
	//go:embed testdata/attribute_then_block.hcl
	fixtureAttributeThenBlock []byte

	//go:embed testdata/block_then_attribute.hcl
	fixtureBlockThenAttribute []byte

	//go:embed testdata/duplicate_blocks.hcl
	fixtureDuplicateBlocks []byte

	//go:embed testdata/invalid_syntax.hcl
	fixtureInvalidSyntax []byte

	//go:embed testdata/labeled_block.hcl
	fixtureLabeledBlock []byte

	//go:embed testdata/large_number.hcl
	fixtureLargeNumber []byte

	//go:embed testdata/null_and_float.hcl
	fixtureNullAndFloat []byte

	//go:embed testdata/undefined_variable.hcl
	fixtureUndefinedVariable []byte

	//go:embed testdata/valid_flat.hcl
	fixtureValidFlat []byte

	//go:embed testdata/valid_nested.hcl
	fixtureValidNested []byte
)

func TestDecode_ValidFlat(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode(fixtureValidFlat)

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("name").At(at(1, 8)).String("testapp")
	want.At(at(2, 1)).Set("port").At(at(2, 8)).Int(int64(8080))
	want.At(at(3, 1)).Set("debug").At(at(3, 9)).Bool(true)

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_ValidNested(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode(fixtureValidNested)

	config := decoder.NewObject()
	config.At(at(10, 7)).Set("timeout").At(at(10, 17)).Int(int64(30))
	config.At(at(11, 7)).Set("retries").At(at(11, 17)).Int(int64(3))

	node := decoder.NewObject()
	node.At(at(7, 5)).Set("zone").At(at(7, 12)).String("us-east-1a")
	node.At(at(9, 5)).Set("config").At(at(9, 5)).Object(config)

	cluster := decoder.NewObject()
	cluster.At(at(4, 3)).Set("region").At(at(4, 12)).String("us-east-1")
	cluster.At(at(6, 3)).Set("node").At(at(6, 3)).Object(node)

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("tags").At(at(1, 8)).List(decoder.String("prod").At(at(1, 9)), decoder.String("v2").At(at(1, 17)))
	want.At(at(3, 1)).Set("cluster").At(at(3, 1)).Object(cluster)

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_InvalidSyntax(t *testing.T) {
	t.Parallel()

	_, err := hcl.Decode(fixtureInvalidSyntax)

	assertDiagnosticError(t, err, 3, 9)
	assert.Equal(t, "", errlines.Hint(err))
}

func TestDecode_DuplicateBlocks(t *testing.T) {
	t.Parallel()

	_, err := hcl.Decode(fixtureDuplicateBlocks)

	assert.Equal(t, `line 5, column 1: duplicate block "server", first declared at line 1, column 1`, err.Error())
}

func TestDecode_UndefinedVariable(t *testing.T) {
	t.Parallel()

	_, err := hcl.Decode(fixtureUndefinedVariable)

	assertDiagnosticError(t, err, 1, 8)
}

func TestDecode_NullAndFloatValues(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode(fixtureNullAndFloat)

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("name").At(at(1, 8)).String("testapp")
	want.At(at(2, 1)).Set("ratio").At(at(2, 9)).Float(0.25)
	want.At(at(3, 1)).Set("missing").At(at(3, 11)).Null()

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_LargeNumbers(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode(fixtureLargeNumber)

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("large_uint").At(at(1, 14)).Uint(uint64(18446744073709551615))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_IntegerBeyond64BitsRejected(t *testing.T) {
	t.Parallel()

	_, err := hcl.Decode([]byte("huge_num = 999999999999999999999999999999\n"))

	assert.Equal(t, `line 1, column 1: attribute "huge_num": number 999999999999999999999999999999 out of range`, err.Error())
}

func TestDecode_NestedIntegerBeyond64BitsRejected(t *testing.T) {
	t.Parallel()

	_, err := hcl.Decode([]byte("list = [1, 99999999999999999999]\n"))

	assert.Equal(t, `line 1, column 1: attribute "list": number 99999999999999999999 out of range`, err.Error())
}

func TestDecode_FloatOverflowRejected(t *testing.T) {
	t.Parallel()

	_, err := hcl.Decode([]byte("ratio = 1.5e400\n"))

	assert.Equal(t, `line 1, column 1: attribute "ratio": number 1.5e+400 out of range`, err.Error())
}

func TestDecode_LargeExponentRejected(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		input string
		want  string
	}{
		{"large", "m = 1e8888888\n", `line 1, column 1: attribute "m": number 1e8888888 out of range`},
		{"beyond big.Float", "m = 1e888888888\n", `line 1, column 1: attribute "m": number 1e888888888 out of range`},
		{"negative", "m = -1e100000\n", `line 1, column 1: attribute "m": number 1e100000 out of range`},
		{"fraction", "m = 1.5e100000\n", `line 1, column 1: attribute "m": number 1.5e100000 out of range`},
		{"upper-case signed exponent", "m = 1E+100000\n", `line 1, column 1: attribute "m": number 1E+100000 out of range`},
		{"list item", "m = [1, 1e100000]\n", `line 1, column 1: attribute "m": number 1e100000 out of range`},
		{"object value", "m = { a = 1e100000 }\n", `line 1, column 1: attribute "m": number 1e100000 out of range`},
		{"nested block", "b {\n  m = 1e100000\n}\n", `line 2, column 3: attribute "m": number 1e100000 out of range`},
		{"expression", "m = 88*8888E88881\n", `line 1, column 1: attribute "m": number 8888E88881 out of range`},
		{"template", "m = \"a${1e100000}\"\n", `line 1, column 1: attribute "m": number 1e100000 out of range`},
		{"heredoc", "m = <<EOT\n${1e100000}\nEOT\n", `line 1, column 1: attribute "m": number 1e100000 out of range`},
		{"template object key", "m = { (\"a${1e100000}\") = 1 }\n", `line 1, column 1: attribute "m": number 1e100000 out of range`},
		{"number object key", "m = { 1e100000 = 1 }\n", `line 1, column 1: attribute "m": number 1e100000 out of range`},
		{"mixed conditional", "m = true ? 1e100000 : \"x\"\n", `line 1, column 1: attribute "m": number 1e100000 out of range`},
		{"object index", "m = {a=1}[1e100000]\n", `line 1, column 1: attribute "m": number 1e100000 out of range`},
		{"fraction comparison", "m = 1.5e-5000 == 2.5\n", `line 1, column 1: attribute "m": number 1.5e-5000 out of range`},
		{"close to zero", "m = 1e-100000\n", `line 1, column 1: attribute "m": number 1e-100000 out of range`},
	}

	for _, testCase := range testCases {
		_, err := hcl.Decode([]byte(testCase.input))

		assert.EqualError(t, err, testCase.want, testCase.name)
	}
}

func TestDecode_ExponentLimit(t *testing.T) {
	t.Parallel()

	t.Run("largest positive exponent is converted", func(t *testing.T) {
		t.Parallel()

		_, err := hcl.Decode([]byte("m = 1e1000\n"))

		assert.EqualError(t, err, `line 1, column 1: attribute "m": number 1e+1000 out of range`)
	})

	t.Run("positive exponent beyond the limit", func(t *testing.T) {
		t.Parallel()

		_, err := hcl.Decode([]byte("m = 1e1001\n"))

		assert.EqualError(t, err, `line 1, column 1: attribute "m": number 1e1001 out of range`)
	})

	t.Run("smallest negative exponent is converted", func(t *testing.T) {
		t.Parallel()

		result, err := hcl.Decode([]byte("m = 1e-1000\n"))

		want := decoder.NewObject()
		want.At(at(1, 1)).Set("m").At(at(1, 5)).Float(float64(0))

		assert.NoError(t, err)
		assert.Equal(t, want, result)
	})

	t.Run("negative exponent beyond the limit", func(t *testing.T) {
		t.Parallel()

		_, err := hcl.Decode([]byte("m = 1e-1001\n"))

		assert.EqualError(t, err, `line 1, column 1: attribute "m": number 1e-1001 out of range`)
	})
}

func TestDecode_LargeExponentInText(t *testing.T) {
	t.Parallel()

	t.Run("in a string", func(t *testing.T) {
		t.Parallel()

		result, err := hcl.Decode([]byte("m = \"1e100000\"\n"))

		want := decoder.NewObject()
		want.At(at(1, 1)).Set("m").At(at(1, 5)).String("1e100000")

		assert.NoError(t, err)
		assert.Equal(t, want, result)
	})

	t.Run("in a comment", func(t *testing.T) {
		t.Parallel()

		result, err := hcl.Decode([]byte("m = [\n  1, # 1e100000\n  /* 1e100000 */ 2,\n]\n"))

		want := decoder.NewObject()
		want.At(at(1, 1)).Set("m").At(at(1, 5)).List(decoder.Int(int64(1)).At(at(2, 3)), decoder.Int(int64(2)).At(at(3, 18)))

		assert.NoError(t, err)
		assert.Equal(t, want, result)
	})
}

func TestDecode_LabeledBlockRejected(t *testing.T) {
	t.Parallel()

	_, err := hcl.Decode(fixtureLabeledBlock)

	assert.Equal(t, `line 1, column 1: block "server" has labels ["web"]`, err.Error())
	assert.Equal(t, "labeled blocks are not supported", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestDecode_AttributeThenBlockRejected(t *testing.T) {
	t.Parallel()

	_, err := hcl.Decode(fixtureAttributeThenBlock)

	assert.Equal(t, `line 3, column 1: block "server" conflicts with the attribute of the same name at line 1, column 1`, err.Error())
}

func TestDecode_BlockThenAttributeRejected(t *testing.T) {
	t.Parallel()

	_, err := hcl.Decode(fixtureBlockThenAttribute)

	assert.Equal(t, `line 1, column 1: block "server" conflicts with the attribute of the same name at line 5, column 1`, err.Error())
}

func TestDecode_EmptyValid(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode([]byte(""))

	assert.NoError(t, err)
	assert.Equal(t, decoder.NewObject(), result)
}

func TestDecode_NilInput(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode(nil)

	assert.NoError(t, err)
	assert.Equal(t, decoder.NewObject(), result)
}

func assertDiagnosticError(t *testing.T, err error, wantLine, wantColumn int) {
	t.Helper()

	assert.Error(t, err)

	diagnostics := assertx.ErrorAs[hashicorphcl.Diagnostics](t, err)
	assert.True(t, diagnostics.HasErrors())

	first := diagnostics[0]
	assertx.NotNil(t, first.Subject)
	assert.Equal(t, wantLine, first.Subject.Start.Line)
	assert.Equal(t, wantColumn, first.Subject.Start.Column)
	assert.NotZero(t, first.Summary)
	assert.NotZero(t, first.Detail)
	assert.Equal(t, fmt.Sprintf("line %d, column %d: %s", wantLine, wantColumn, first.Summary), err.Error())
	assert.Equal(t, first.Detail, errlines.Note(err))
}

func TestDecode_ListsKeepCommasAndNesting(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode([]byte("tags = [\"a,b\", \"c\"]\nnested = [[\"x\"], [1, 2]]\n"))

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("tags").At(at(1, 8)).List(decoder.String("a,b").At(at(1, 9)), decoder.String("c").At(at(1, 16)))
	want.At(at(2, 1)).Set("nested").At(at(2, 10)).List(
		decoder.List(decoder.String("x").At(at(2, 12))).At(at(2, 11)),
		decoder.List(decoder.Int(int64(1)).At(at(2, 19)), decoder.Int(int64(2)).At(at(2, 22))).At(at(2, 18)),
	)

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_EmptyListIsAnEmptyList(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode([]byte("tags = []\n"))

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("tags").At(at(1, 8)).List()

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_NullListItemStaysNull(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode([]byte("tags = [\"a\", null]\n"))

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("tags").At(at(1, 8)).List(decoder.String("a").At(at(1, 9)), decoder.Null().At(at(1, 14)))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_FloatForStringKeepsOnlyItsValue(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode([]byte("name = 1.10\n"))

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("name").At(at(1, 8)).Float(1.1)

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_WhitespaceAndCommentOnlyFilesAreEmpty(t *testing.T) {
	t.Parallel()

	for _, input := range []string{" \n\t\n", "# only a comment\n", "// line comment\n", "/* block\ncomment */\n"} {
		result, err := hcl.Decode([]byte(input))

		assert.NoError(t, err, "input %q", input)
		assert.Equal(t, decoder.NewObject(), result, "input %q", input)
	}
}

func TestDecode_ListOfMapsKeepsEachMap(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode([]byte("servers = [{name = \"a\", port = 1}, {name = \"b\"}]\n"))

	first := decoder.NewObject()
	first.At(at(1, 13)).Set("name").At(at(1, 20)).String("a")
	first.At(at(1, 25)).Set("port").At(at(1, 32)).Int(int64(1))

	second := decoder.NewObject()
	second.At(at(1, 37)).Set("name").At(at(1, 44)).String("b")

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("servers").At(at(1, 11)).List(decoder.ObjectValue(first).At(at(1, 12)), decoder.ObjectValue(second).At(at(1, 36)))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_ObjectKeysAndForExpressionsFail(t *testing.T) {
	t.Parallel()

	const note = `HCL turns a key that is not a string into text in its own format, which can change it (1.10 becomes "1.1")`

	testCases := []struct {
		name  string
		input string
		want  string
	}{
		{"float", "labels = { 1.10 = \"x\" }\n", "line 1, column 12: object key 1.10 must be a name or a quoted string"},
		{"integer", "labels = { 80 = \"http\" }\n", "line 1, column 12: object key 80 must be a name or a quoted string"},
		{"negative", "m = { -1 = \"x\" }\n", "line 1, column 7: object key -1 must be a name or a quoted string"},
		{"sum", "m = { 1 + 1 = \"x\" }\n", "line 1, column 7: object key 1 + 1 must be a name or a quoted string"},
		{"bracketed", "m = { (1.10) = \"x\" }\n", "line 1, column 7: object key (1.10) must be a name or a quoted string"},
		{"multi-line", "m = {\n  (\n    1 +\n    1\n  ) = \"x\"\n}\n", "line 2, column 3: object key must be a name or a quoted string"},
		{"nested object", "m = { a = { 1.5 = \"x\" } }\n", "line 1, column 13: object key 1.5 must be a name or a quoted string"},
		{"in list", "m = [{ 2 = \"x\" }]\n", "line 1, column 8: object key 2 must be a name or a quoted string"},
		{"in brackets", "m = ({ 1.10 = \"x\" })\n", "line 1, column 8: object key 1.10 must be a name or a quoted string"},
		{"in conditional", "m = true ? { 1.10 = \"x\" } : {}\n", "line 1, column 14: object key 1.10 must be a name or a quoted string"},
		{"in block", "b {\n  m = { 3 = \"x\" }\n}\n", "line 2, column 9: object key 3 must be a name or a quoted string"},
		{"for literal list", "m = { for k in [1.10] : k => \"x\" }\n", "line 1, column 5: an object built with a for expression is not supported"},
		{"for string list", "m = { for k in [\"a\"] : k => 1 }\n", "line 1, column 5: an object built with a for expression is not supported"},
		{"for variable", "m = { for k in var.x : k => 1 }\n", "line 1, column 5: an object built with a for expression is not supported"},
	}

	for _, testCase := range testCases {
		_, err := hcl.Decode([]byte(testCase.input))

		assert.EqualError(t, err, testCase.want, testCase.name)
		assert.Equal(t, note, errlines.Note(err), testCase.name)
		assert.Equal(t, "", errlines.Hint(err), testCase.name)
		assertx.NoErrorCause(t, err, testCase.name)
	}
}

func TestDecode_ObjectKeysHCLRejectsKeepItsDiagnostic(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name   string
		input  string
		column int
	}{
		{"dotted", "m = { log.level = \"x\" }\n", 7},
		{"variable", "m = { (a) = \"x\" }\n", 8},
		{"typed null", "m = { (true ? null : 1) = \"x\" }\n", 27},
	}

	for _, testCase := range testCases {
		_, err := hcl.Decode([]byte(testCase.input))

		assertDiagnosticError(t, err, 1, testCase.column)
		assert.Equal(t, "", errlines.Hint(err), testCase.name)
	}
}

func TestDecode_ObjectKeysAcceptedAsWritten(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode([]byte(
		"m = { foo = 1, my-key = 2, \"1.10\" = \"x\", \"a b\" = 3, true = 4, false = 5, null = 6 }\n" +
			"b = { (true) = 7 }\nw = { \"${1}\" = \"x\" }\nt = { \"v${1}\" = \"y\" }\nl = [for x in [\"a\"] : x]\n"))

	mapping := decoder.NewObject()
	mapping.At(at(1, 7)).Set("foo").At(at(1, 13)).Int(int64(1))
	mapping.At(at(1, 16)).Set("my-key").At(at(1, 25)).Int(int64(2))
	mapping.At(at(1, 28)).Set("1.10").At(at(1, 37)).String("x")
	mapping.At(at(1, 42)).Set("a b").At(at(1, 50)).Int(int64(3))
	mapping.At(at(1, 53)).Set("true").At(at(1, 60)).Int(int64(4))
	mapping.At(at(1, 63)).Set("false").At(at(1, 71)).Int(int64(5))
	mapping.At(at(1, 74)).Set("null").At(at(1, 81)).Int(int64(6))

	bracketed := decoder.NewObject()
	bracketed.At(at(2, 7)).Set("true").At(at(2, 16)).Int(int64(7))

	wrapped := decoder.NewObject()
	wrapped.At(at(3, 7)).Set("1").At(at(3, 16)).String("x")

	templated := decoder.NewObject()
	templated.At(at(4, 7)).Set("v1").At(at(4, 17)).String("y")

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("m").At(at(1, 5)).Object(mapping)
	want.At(at(2, 1)).Set("b").At(at(2, 5)).Object(bracketed)
	want.At(at(3, 1)).Set("w").At(at(3, 5)).Object(wrapped)
	want.At(at(4, 1)).Set("t").At(at(4, 5)).Object(templated)
	want.At(at(5, 1)).Set("l").At(at(5, 5)).List(decoder.String("a").At(at(5, 5)))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_ObjectKeyErrorsFollowSourceOrder(t *testing.T) {
	t.Parallel()

	for range 20 {
		_, err := hcl.Decode([]byte("b = { 2 = \"x\" }\na = { 1 = \"x\" }\n"))

		assert.Error(t, err)
		assert.Equal(t, "line 1, column 7: object key 2 must be a name or a quoted string", err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, `HCL turns a key that is not a string into text in its own format, which can change it (1.10 becomes "1.1")`, errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	}
}

func at(line, column int) decoder.Pos {
	return decoder.Pos{Line: line, Column: column}
}

func TestDecode_DeclarationOrderAcrossAttributesAndBlocks(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode([]byte("zeta = 1\nalpha {\n  y = 1\n  x = 2\n}\nmid = 3\n"))

	alpha := decoder.NewObject()
	alpha.At(at(3, 3)).Set("y").At(at(3, 7)).Int(int64(1))
	alpha.At(at(4, 3)).Set("x").At(at(4, 7)).Int(int64(2))

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("zeta").At(at(1, 8)).Int(int64(1))
	want.At(at(2, 1)).Set("alpha").At(at(2, 1)).Object(alpha)
	want.At(at(6, 1)).Set("mid").At(at(6, 7)).Int(int64(3))

	assert.NoError(t, err)
	assert.Equal(t, want, result)

	keys := make([]string, 0, result.Len())
	for _, entry := range result.Entries() {
		keys = append(keys, entry.Key)
	}

	assert.Equal(t, []string{"zeta", "alpha", "mid"}, keys)
}

func TestDecode_EvaluatedExpressionElementsTakeTheExpressionPosition(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode([]byte("m = true ? { b = 1, a = 2 } : {}\n"))

	conditional := decoder.NewObject()
	conditional.At(at(1, 5)).Set("a").At(at(1, 5)).Int(int64(2))
	conditional.At(at(1, 5)).Set("b").At(at(1, 5)).Int(int64(1))

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("m").At(at(1, 5)).Object(conditional)

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_UTF8ColumnsCountCharacters(t *testing.T) {
	t.Parallel()

	result, err := hcl.Decode([]byte("name = \"é\" \nport = 1\n"))

	want := decoder.NewObject()
	want.At(at(1, 1)).Set("name").At(at(1, 8)).String("é")
	want.At(at(2, 1)).Set("port").At(at(2, 8)).Int(int64(1))

	assert.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestDecode_DuplicateObjectLiteralKeysRejected(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		input string
		want  string
	}{
		{"bare", "m = { a = 1, a = 2 }\n", `line 1, column 14: duplicate key "a", first declared at line 1, column 7`},
		{"quoted over bare", "m = {\n  a = 1\n  \"a\" = 2\n}\n", `line 3, column 3: duplicate key "a", first declared at line 2, column 3`},
		{"computed", "m = { (true) = 1, true = 2 }\n", `line 1, column 19: duplicate key "true", first declared at line 1, column 7`},
		{"template", "m = { \"${1}\" = 1, \"1\" = 2 }\n", `line 1, column 19: duplicate key "1", first declared at line 1, column 7`},
		{"nested", "m = { a = { b = 1, b = 2 } }\n", `line 1, column 20: duplicate key "b", first declared at line 1, column 13`},
		{"in list", "m = [{ a = 1, a = 2 }]\n", `line 1, column 15: duplicate key "a", first declared at line 1, column 8`},
	}

	for _, testCase := range testCases {
		_, err := hcl.Decode([]byte(testCase.input))

		assert.EqualError(t, err, testCase.want, testCase.name)
		assert.Equal(t, "", errlines.Note(err), testCase.name)
		assertx.NoErrorCause(t, err, testCase.name)
	}
}

func TestDecode_BlockErrorsFollowDeclarationOrder(t *testing.T) {
	t.Parallel()

	_, err := hcl.Decode([]byte("a {\n}\nb \"x\" {\n}\nc = 1\nc2 { }\nc2 { }\n"))

	assert.Error(t, err)
	assert.Equal(t, `line 3, column 1: block "b" has labels ["x"]`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "labeled blocks are not supported", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}
