package assertx_test

import (
	"fmt"
	"reflect"
	"testing"
	"unsafe"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

const identityKindMessage = "Expected pointer, chan, or unsafe.Pointer operand for "

func address(value any) uintptr {
	return reflect.ValueOf(value).Pointer()
}

func TestSame(t *testing.T) {
	t.Parallel()

	first := &leaf{text: "a"}
	second := &leaf{text: "a"}
	firstChan := make(chan int)
	secondChan := make(chan int)
	x, y := 1, 2
	pointerX := unsafe.Pointer(&x)
	pointerY := unsafe.Pointer(&y)
	hookErr := &customError{msg: "boom"}

	cases := []struct {
		name             string
		expected, actual any
		want             []string
	}{
		{name: "one pointer passes", expected: first, actual: first},
		{name: "pointer and error interface holding it pass", expected: hookErr, actual: error(hookErr)},
		{name: "one chan passes", expected: firstChan, actual: firstChan},
		{name: "one unsafe pointer passes", expected: pointerX, actual: pointerX},
		{name: "typed nil pointers fail as nil operands", expected: (*leaf)(nil), actual: (*leaf)(nil), want: []string{"Expected values to be the same instance:\nnil operand (expected is a nil *assertx_test.leaf)"}},
		{name: "nil chan actual fails as a nil operand", expected: firstChan, actual: chan int(nil), want: []string{"Expected values to be the same instance:\nnil operand (actual is a nil chan int)"}},
		{name: "nil unsafe pointer fails as a nil operand", expected: pointerX, actual: unsafe.Pointer(nil), want: []string{"Expected values to be the same instance:\nnil operand (actual is a nil unsafe.Pointer)"}},
		{name: "distinct equal pointers fail", expected: first, actual: second, want: []string{fmt.Sprintf(
			"Expected values to be the same instance:\nExpected: *assertx_test.leaf (0x%x)\nActual:   *assertx_test.leaf (0x%x)",
			address(first), address(second),
		)}},
		{name: "distinct chans fail", expected: firstChan, actual: secondChan, want: []string{fmt.Sprintf(
			"Expected values to be the same instance:\nExpected: chan int (0x%x)\nActual:   chan int (0x%x)",
			address(firstChan), address(secondChan),
		)}},
		{name: "distinct unsafe pointers fail", expected: pointerX, actual: pointerY, want: []string{fmt.Sprintf(
			"Expected values to be the same instance:\nExpected: unsafe.Pointer (0x%x)\nActual:   unsafe.Pointer (0x%x)",
			address(pointerX), address(pointerY),
		)}},
		{name: "pointers of different types to one address fail", expected: unsafe.Pointer(first), actual: first, want: []string{fmt.Sprintf(
			"Expected values to be the same instance:\nExpected: unsafe.Pointer (0x%x)\nActual:   *assertx_test.leaf (0x%x)",
			address(first), address(first),
		)}},
		{name: "nil expected fails", expected: nil, actual: first, want: []string{"Expected values to be the same instance:\nnil operand (expected is nil)"}},
		{name: "nil interface actual fails", expected: first, actual: error(nil), want: []string{"Expected values to be the same instance:\nnil operand (actual is nil)"}},
		{name: "int operands fail", expected: 1, actual: 1, want: []string{"Expected values to be the same instance:\n" + identityKindMessage + "expected, got int"}},
		{name: "int actual fails", expected: first, actual: 1, want: []string{"Expected values to be the same instance:\n" + identityKindMessage + "actual, got int"}},
		{name: "slice-backed errors fail without panicking", expected: error(sliceError{"a"}), actual: error(sliceError{"a"}), want: []string{"Expected values to be the same instance:\n" + identityKindMessage + "expected, got slice"}},
		{name: "map-backed errors fail without panicking", expected: error(mapError{"x": 1}), actual: error(mapError{"x": 1}), want: []string{"Expected values to be the same instance:\n" + identityKindMessage + "expected, got map"}},
		{name: "funcs fail without panicking", expected: func() {}, actual: func() {}, want: []string{"Expected values to be the same instance:\n" + identityKindMessage + "expected, got func"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.Same(mock, testCase.expected, testCase.actual)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

func TestNotSame(t *testing.T) {
	t.Parallel()

	first := &leaf{text: "a"}
	second := &leaf{text: "a"}
	firstChan := make(chan int)
	secondChan := make(chan int)
	hookErr := &customError{msg: "boom"}

	cases := []struct {
		name             string
		expected, actual any
		want             []string
	}{
		{name: "distinct equal pointers pass", expected: first, actual: second},
		{name: "distinct chans pass", expected: firstChan, actual: secondChan},
		{name: "pointer and a different error pass", expected: hookErr, actual: error(&customError{msg: "boom"})},
		{name: "one pointer fails", expected: first, actual: first, want: []string{fmt.Sprintf(
			"Expected values not to be the same instance:\nValue: *assertx_test.leaf (0x%x)", address(first),
		)}},
		{name: "one chan fails", expected: firstChan, actual: firstChan, want: []string{fmt.Sprintf(
			"Expected values not to be the same instance:\nValue: chan int (0x%x)", address(firstChan),
		)}},
		{name: "nil expected fails", expected: nil, actual: first, want: []string{"Expected values not to be the same instance:\nnil operand (expected is nil)"}},
		{name: "nil actual fails", expected: first, actual: nil, want: []string{"Expected values not to be the same instance:\nnil operand (actual is nil)"}},
		{name: "typed nil pointers fail as nil operands", expected: (*leaf)(nil), actual: (*leaf)(nil), want: []string{"Expected values not to be the same instance:\nnil operand (expected is a nil *assertx_test.leaf)"}},
		{name: "nil unsafe pointers fail as nil operands", expected: unsafe.Pointer(nil), actual: unsafe.Pointer(nil), want: []string{"Expected values not to be the same instance:\nnil operand (expected is a nil unsafe.Pointer)"}},
		{name: "int operands fail", expected: 1, actual: 2, want: []string{"Expected values not to be the same instance:\n" + identityKindMessage + "expected, got int"}},
		{name: "slice-backed errors fail without panicking", expected: error(sliceError{"a"}), actual: error(sliceError{"a"}), want: []string{"Expected values not to be the same instance:\n" + identityKindMessage + "expected, got slice"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.NotSame(mock, testCase.expected, testCase.actual)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}
