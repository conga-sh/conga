package assertx_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

func isEven(n int) bool { return n%2 == 0 }

type sliceFuncCase struct {
	name  string
	slice []int
	match func(int) bool
	want  []string
}

func TestSliceContainsFunc(t *testing.T) {
	t.Parallel()

	cases := []sliceFuncCase{
		{name: "a matching element passes", slice: []int{1, 2, 3}, match: isEven},
		{name: "no matching element fails", slice: []int{1}, match: isEven, want: []string{"Expected slice to contain matching element:\nSlice: []int{\n  1,\n}"}},
		{name: "nil slice fails", slice: nil, match: isEven, want: []string{"Expected slice to contain matching element:\nSlice: nil"}},
		{name: "nil match fails", slice: []int{1}, match: nil, want: []string{"Expected slice to contain matching element:\nMatch predicate is nil"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.SliceContainsFunc(mock, testCase.slice, testCase.match)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

func TestNotSliceContainsFunc(t *testing.T) {
	t.Parallel()

	cases := []sliceFuncCase{
		{name: "no matching element passes", slice: []int{1, 3, 5}, match: isEven},
		{name: "nil slice passes", slice: nil, match: isEven},
		{name: "a matching element fails", slice: []int{2}, match: isEven, want: []string{"Expected slice not to contain matching element:\nSlice: []int{\n  2,\n}"}},
		{name: "nil match fails", slice: []int{1}, match: nil, want: []string{"Expected slice not to contain matching element:\nMatch predicate is nil"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.NotSliceContainsFunc(mock, testCase.slice, testCase.match)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

type mapKeyCase struct {
	name    string
	mapping map[string]int
	key     string
	want    []string
}

func TestMapContainsKey(t *testing.T) {
	t.Parallel()

	cases := []mapKeyCase{
		{name: "present key passes", mapping: map[string]int{"a": 1}, key: "a"},
		{name: "key with zero value passes", mapping: map[string]int{"zero": 0}, key: "zero"},
		{name: "missing key fails", mapping: map[string]int{"a": 1}, key: "b", want: []string{"Expected map to contain key:\nKey: \"b\"\nMap: map[string]int{\n  \"a\": 1,\n}"}},
		{name: "nil map fails", mapping: nil, key: "a", want: []string{"Expected map to contain key:\nKey: \"a\"\nMap: nil"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.MapContainsKey(mock, testCase.mapping, testCase.key)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

func TestNotMapContainsKey(t *testing.T) {
	t.Parallel()

	cases := []mapKeyCase{
		{name: "missing key passes", mapping: map[string]int{"a": 1}, key: "b"},
		{name: "nil map passes", mapping: nil, key: "a"},
		{name: "present key fails", mapping: map[string]int{"a": 1}, key: "a", want: []string{"Expected map not to contain key:\nKey: \"a\"\nMap: map[string]int{\n  \"a\": 1,\n}"}},
		{name: "key with zero value fails", mapping: map[string]int{"a": 0}, key: "a", want: []string{"Expected map not to contain key:\nKey: \"a\"\nMap: map[string]int{\n  \"a\": 0,\n}"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.NotMapContainsKey(mock, testCase.mapping, testCase.key)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

func TestMapContainsKey_NamedMapType(t *testing.T) {
	t.Parallel()

	type dict map[string]int

	mock := &mockTB{}

	assertx.MapContainsKey(mock, dict{"a": 1}, "a")

	assert.Zero(t, mock.messages)
}
