package decoder_test

import (
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/decoder"
)

func at(line, column int) decoder.Pos {
	return decoder.Pos{Line: line, Column: column}
}

func panicMessage(t *testing.T, call func()) string {
	t.Helper()

	var message string

	func() {
		defer func() {
			message = fmt.Sprint(recover())
		}()

		call()

		t.Fatal("expected a panic")
	}()

	return message
}

func TestKind_String(t *testing.T) {
	t.Parallel()

	testCases := map[decoder.Kind]string{
		decoder.KindNull:       "null",
		decoder.KindString:     "string",
		decoder.KindBool:       "bool",
		decoder.KindNumber:     "number",
		decoder.KindInt:        "int",
		decoder.KindUint:       "uint",
		decoder.KindFloat:      "float",
		decoder.KindTime:       "time",
		decoder.KindList:       "list",
		decoder.KindObject:     "object",
		decoder.Kind(200):      "unknown",
		decoder.KindObject + 1: "unknown",
	}

	for kind, want := range testCases {
		assert.Equal(t, want, kind.String())
	}
}

func TestPos(t *testing.T) {
	t.Parallel()

	assert.True(t, at(1, 1).Valid())
	assert.True(t, at(3, 0).Valid())
	assert.False(t, decoder.Pos{}.Valid())
	assert.False(t, at(0, 5).Valid())

	assert.Equal(t, "line 4, column 7", at(4, 7).String())
	assert.Equal(t, "line 4", at(4, 0).String())
	assert.Equal(t, "", decoder.Pos{}.String())
	assert.Equal(t, "", at(0, 5).String())
}

func TestValueConstructors(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		value decoder.Value
		kind  decoder.Kind
		text  string
	}{
		{"null", decoder.Null(), decoder.KindNull, ""},
		{"string", decoder.String("a b"), decoder.KindString, "a b"},
		{"empty string", decoder.String(""), decoder.KindString, ""},
		{"true", decoder.Bool(true), decoder.KindBool, "true"},
		{"false", decoder.Bool(false), decoder.KindBool, "false"},
		{"number keeps its spelling", decoder.Number("1.10"), decoder.KindNumber, "1.10"},
		{"number beyond every range", decoder.Number("1e500"), decoder.KindNumber, "1e500"},
		{"int", decoder.Int(-42), decoder.KindInt, "-42"},
		{"int8", decoder.Int(int8(-128)), decoder.KindInt, "-128"},
		{"int16", decoder.Int(int16(300)), decoder.KindInt, "300"},
		{"int32", decoder.Int(int32(-7)), decoder.KindInt, "-7"},
		{"int64", decoder.Int(int64(-9223372036854775808)), decoder.KindInt, "-9223372036854775808"},
		{"uint", decoder.Uint(uint(42)), decoder.KindUint, "42"},
		{"uint8", decoder.Uint(uint8(255)), decoder.KindUint, "255"},
		{"uint16", decoder.Uint(uint16(65535)), decoder.KindUint, "65535"},
		{"uint32", decoder.Uint(uint32(7)), decoder.KindUint, "7"},
		{"uint64", decoder.Uint(uint64(18446744073709551615)), decoder.KindUint, "18446744073709551615"},
		{"float64", decoder.Float(0.1), decoder.KindFloat, "0.1"},
		{"float64 whole", decoder.Float(8080.0), decoder.KindFloat, "8080"},
		{"float64 exponent", decoder.Float(1e21), decoder.KindFloat, "1e+21"},
		{"float64 small", decoder.Float(0.000001), decoder.KindFloat, "1e-06"},
		{"float32 uses its own precision", decoder.Float(float32(0.1)), decoder.KindFloat, "0.1"},
		{"float64 of a float32 value keeps the digits", decoder.Float(float64(float32(0.1))), decoder.KindFloat, "0.10000000149011612"},
		{"time", decoder.Time("2024-01-02T03:04:05Z"), decoder.KindTime, "2024-01-02T03:04:05Z"},
	}

	for _, testCase := range testCases {
		assert.Equal(t, testCase.kind, testCase.value.Kind(), testCase.name)
		assert.Equal(t, testCase.text, testCase.value.Text(), testCase.name)
		assert.Equal(t, decoder.Pos{}, testCase.value.Pos(), testCase.name)
		assert.Zero(t, testCase.value.Items(), testCase.name)
		assert.Zero(t, testCase.value.Object(), testCase.name)
	}
}

func TestValue_ListAndObject(t *testing.T) {
	t.Parallel()

	list := decoder.List(decoder.String("a"), decoder.Int(1))

	assert.Equal(t, decoder.KindList, list.Kind())
	assert.Equal(t, "", list.Text())
	assert.Equal(t, []decoder.Value{decoder.String("a"), decoder.Int(1)}, list.Items())

	empty := decoder.List()
	assert.Equal(t, decoder.KindList, empty.Kind())
	assert.Equal(t, 0, len(empty.Items()))

	nested := decoder.NewObject()
	nested.Set("k").String("v")

	object := decoder.ObjectValue(nested)
	assert.Equal(t, decoder.KindObject, object.Kind())
	assert.Equal(t, "", object.Text())
	assert.True(t, object.Object() == nested)

	fromNil := decoder.ObjectValue(nil)
	assert.Equal(t, decoder.KindObject, fromNil.Kind())
	assert.Equal(t, 0, fromNil.Object().Len())
}

func TestList_CopiesItsItems(t *testing.T) {
	t.Parallel()

	items := []decoder.Value{decoder.String("a")}
	list := decoder.List(items...)

	items[0] = decoder.String("changed")

	assert.Equal(t, "a", list.Items()[0].Text())
}

func TestValue_ItemsReturnsACopy(t *testing.T) {
	t.Parallel()

	object := decoder.NewObject()
	object.Set("list").List(decoder.String("a"), decoder.String("b"))

	items := object.Entries()[0].Value.Items()
	items[0] = decoder.String("changed")

	assert.Equal(t, "a", object.Entries()[0].Value.Items()[0].Text())
}

func TestValue_AtReturnsACopy(t *testing.T) {
	t.Parallel()

	original := decoder.String("x")
	moved := original.At(at(2, 3))

	assert.Equal(t, decoder.Pos{}, original.Pos())
	assert.Equal(t, at(2, 3), moved.Pos())
	assert.Equal(t, "x", moved.Text())
	assert.Equal(t, decoder.KindString, moved.Kind())
}

func TestObject_FluentBuilder(t *testing.T) {
	t.Parallel()

	inner := decoder.NewObject()
	inner.Set("x").Int(1)

	object := decoder.NewObject()
	object.Set("null").Null().
		Set("string").String("s").
		Set("bool").Bool(true).
		Set("number").Number("1.10").
		Set("int").Int(-1).
		Set("uint").Uint(uint8(2)).
		Set("float").Float(float32(0.1)).
		Set("time").Time("2024-01-02").
		Set("list").List(decoder.String("a")).
		Set("object").Object(inner).
		Set("value").Value(decoder.Bool(false))

	entries := object.Entries()

	want := []struct {
		key  string
		kind decoder.Kind
		text string
	}{
		{"null", decoder.KindNull, ""},
		{"string", decoder.KindString, "s"},
		{"bool", decoder.KindBool, "true"},
		{"number", decoder.KindNumber, "1.10"},
		{"int", decoder.KindInt, "-1"},
		{"uint", decoder.KindUint, "2"},
		{"float", decoder.KindFloat, "0.1"},
		{"time", decoder.KindTime, "2024-01-02"},
		{"list", decoder.KindList, ""},
		{"object", decoder.KindObject, ""},
		{"value", decoder.KindBool, "false"},
	}

	assert.Equal(t, len(want), object.Len())
	assert.Equal(t, len(want), len(entries))

	for i, expected := range want {
		assert.Equal(t, expected.key, entries[i].Key)
		assert.Equal(t, expected.kind, entries[i].Value.Kind(), expected.key)
		assert.Equal(t, expected.text, entries[i].Value.Text(), expected.key)
	}

	_, hasDuplicate := object.Duplicate()
	assert.False(t, hasDuplicate)
}

func TestObject_ObjectNilBecomesAnEmptyObject(t *testing.T) {
	t.Parallel()

	object := decoder.NewObject()
	object.Set("a").Object(nil)

	entry := object.Entries()[0]
	assert.Equal(t, decoder.KindObject, entry.Value.Kind())
	assert.Equal(t, 0, entry.Value.Object().Len())

	section := object.Section("a")
	assert.True(t, section == entry.Value.Object())
}

func TestObject_PositionsAndNonLeakage(t *testing.T) {
	t.Parallel()

	object := decoder.NewObject()
	object.At(at(1, 1)).Set("a").At(at(1, 4)).Int(1)
	object.Set("b").Int(2)
	object.At(at(3, 1)).Set("c").Int(3)
	object.Set("d").At(at(4, 4)).Int(4)

	want := []decoder.Entry{
		{Key: "a", KeyPos: at(1, 1), Value: decoder.Int(1).At(at(1, 4))},
		{Key: "b", Value: decoder.Int(2)},
		{Key: "c", KeyPos: at(3, 1), Value: decoder.Int(3)},
		{Key: "d", Value: decoder.Int(4).At(at(4, 4))},
	}

	assert.Equal(t, want, object.Entries())
}

func TestEntryBuilder_ValuePositionOverridesTheValuesOwn(t *testing.T) {
	t.Parallel()

	object := decoder.NewObject()
	object.Set("a").At(at(2, 2)).Value(decoder.String("x").At(at(1, 1)))
	object.Set("b").Value(decoder.String("y").At(at(5, 5)))

	entries := object.Entries()
	assert.Equal(t, at(2, 2), entries[0].Value.Pos())
	assert.Equal(t, at(5, 5), entries[1].Value.Pos())
}

func TestObject_KeysKeepDeclarationOrder(t *testing.T) {
	t.Parallel()

	object := decoder.NewObject()
	object.Set("zeta").Int(1)
	object.Set("alpha").Int(2)
	object.Set("mid").Int(3)

	keys := make([]string, 0, object.Len())
	for _, entry := range object.Entries() {
		keys = append(keys, entry.Key)
	}

	assert.Equal(t, []string{"zeta", "alpha", "mid"}, keys)
}

func TestObject_SectionCreatesAndKeepsEmptySections(t *testing.T) {
	t.Parallel()

	object := decoder.NewObject()
	empty := object.Section("empty")
	filled := object.At(at(2, 1)).Section("filled")
	filled.Set("k").String("v")

	entries := object.Entries()
	assert.Equal(t, 2, len(entries))
	assert.Equal(t, decoder.KindObject, entries[0].Value.Kind())
	assert.True(t, entries[0].Value.Object() == empty)
	assert.Equal(t, 0, empty.Len())
	assert.Equal(t, at(2, 1), entries[1].KeyPos)
	assert.Equal(t, 1, entries[1].Value.Object().Len())
	assert.True(t, object.Section("filled") == filled)

	_, hasDuplicate := object.Duplicate()
	assert.False(t, hasDuplicate)
}

func TestObject_SectionOnAnExistingObjectEntryIsNotARepeat(t *testing.T) {
	t.Parallel()

	nested := decoder.NewObject()
	object := decoder.NewObject()
	object.Set("a").Object(nested)

	assert.True(t, object.Section("a") == nested)
	assert.True(t, object.Section("a") == nested)

	_, hasDuplicate := object.Duplicate()
	assert.False(t, hasDuplicate)
	assert.Equal(t, 1, object.Len())
}

func TestObject_RepeatedSetRecordsTheFirstRepeat(t *testing.T) {
	t.Parallel()

	object := decoder.NewObject()
	object.At(at(1, 1)).Set("a").String("first")
	object.At(at(2, 1)).Set("b").String("b")
	object.At(at(3, 1)).Set("a").String("second")
	object.At(at(4, 1)).Set("b").String("again")

	repeat, hasDuplicate := object.Duplicate()

	assert.True(t, hasDuplicate)
	assert.Equal(t, decoder.DuplicateKey{Key: "a", Pos: at(3, 1), FirstPos: at(1, 1)}, repeat)
	assert.Equal(t, 2, object.Len())
	assert.Equal(t, "first", object.Entries()[0].Value.Text())
}

func TestObject_SetAfterSectionIsARepeat(t *testing.T) {
	t.Parallel()

	object := decoder.NewObject()
	object.At(at(1, 1)).Section("a")
	object.At(at(2, 1)).Set("a").String("x")

	repeat, hasDuplicate := object.Duplicate()

	assert.True(t, hasDuplicate)
	assert.Equal(t, decoder.DuplicateKey{Key: "a", Pos: at(2, 1), FirstPos: at(1, 1)}, repeat)
	assert.Equal(t, decoder.KindObject, object.Entries()[0].Value.Kind())
}

func TestObject_SectionOnAValueIsARepeatAndReturnsADetachedObject(t *testing.T) {
	t.Parallel()

	object := decoder.NewObject()
	object.At(at(1, 1)).Set("a").String("x")

	detached := object.At(at(2, 1)).Section("a")
	detached.Set("k").String("v")

	repeat, hasDuplicate := object.Duplicate()

	assert.True(t, hasDuplicate)
	assert.Equal(t, decoder.DuplicateKey{Key: "a", Pos: at(2, 1), FirstPos: at(1, 1)}, repeat)
	assert.Equal(t, 1, object.Len())
	assert.Equal(t, "x", object.Entries()[0].Value.Text())
	assert.Equal(t, 1, detached.Len())
}

func TestObject_NestedObjectsRecordTheirOwnRepeats(t *testing.T) {
	t.Parallel()

	object := decoder.NewObject()
	nested := object.Section("section")
	nested.At(at(2, 1)).Set("k").Int(1)
	nested.At(at(3, 1)).Set("k").Int(2)

	_, rootHasDuplicate := object.Duplicate()
	repeat, nestedHasDuplicate := nested.Duplicate()

	assert.False(t, rootHasDuplicate)
	assert.True(t, nestedHasDuplicate)
	assert.Equal(t, decoder.DuplicateKey{Key: "k", Pos: at(3, 1), FirstPos: at(2, 1)}, repeat)
}

func TestObject_EmptyKeysAreAllowed(t *testing.T) {
	t.Parallel()

	object := decoder.NewObject()
	object.Set("").String("a")
	object.Section("")

	repeat, hasDuplicate := object.Duplicate()

	assert.Equal(t, 1, object.Len())
	assert.True(t, hasDuplicate)
	assert.Equal(t, "", repeat.Key)
}

func TestObject_ZeroValueIsReadyToUse(t *testing.T) {
	t.Parallel()

	var object decoder.Object

	object.Set("a").Int(1)
	object.Section("b").Set("c").Int(2)

	assert.Equal(t, 2, object.Len())
}

func TestObject_NilIsReadable(t *testing.T) {
	t.Parallel()

	var object *decoder.Object

	repeat, hasDuplicate := object.Duplicate()

	assert.Equal(t, 0, object.Len())
	assert.Zero(t, object.Entries())
	assert.False(t, hasDuplicate)
	assert.Equal(t, decoder.DuplicateKey{}, repeat)
}

func TestObject_EntriesReturnsACopy(t *testing.T) {
	t.Parallel()

	object := decoder.NewObject()
	object.Set("a").String("x")

	entries := object.Entries()
	entries[0] = decoder.Entry{Key: "changed"}
	entries = append(entries, decoder.Entry{Key: "extra"})

	assert.Equal(t, 2, len(entries))
	assert.Equal(t, 1, object.Len())
	assert.Equal(t, "a", object.Entries()[0].Key)
}

func TestBuilders_MisuseMessages(t *testing.T) {
	t.Parallel()

	var nilObject *decoder.Object

	assert.Equal(t, "decoder: Object.At on a nil Object", panicMessage(t, func() { nilObject.At(at(1, 1)) }))
	assert.Equal(t, "decoder: Object.Set on a nil Object", panicMessage(t, func() { nilObject.Set("a") }))
	assert.Equal(t, "decoder: Object.Section on a nil Object", panicMessage(t, func() { nilObject.Section("a") }))

	assert.Equal(t, "decoder: zero EntryBuilder; obtain one from Object.Set", panicMessage(t, func() { decoder.EntryBuilder{}.String("x") }))
	assert.Equal(t, "decoder: zero EntryBuilder; obtain one from Object.Set", panicMessage(t, func() { decoder.EntryBuilder{}.At(at(1, 1)).Int(1) }))
	assert.Equal(t, "decoder: zero EntryBuilder; obtain one from Object.Set", panicMessage(t, func() { decoder.EntryBuilder{}.Null() }))
	assert.Equal(t, "decoder: zero KeyBuilder.Set; obtain one from Object.At", panicMessage(t, func() { decoder.KeyBuilder{}.Set("a") }))
	assert.Equal(t, "decoder: zero KeyBuilder.Section; obtain one from Object.At", panicMessage(t, func() { decoder.KeyBuilder{}.Section("a") }))
}
