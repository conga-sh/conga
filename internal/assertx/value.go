package assertx

import (
	"fmt"
	"reflect"
	"testing"
)

// Len asserts that value has the given length.
func Len(tb testing.TB, value any, length int, msgAndArgs ...any) {
	tb.Helper()

	actualLen, errorMessage := valueLen(value)
	if errorMessage != "" {
		failf(tb, msgAndArgs, "Expected length to match:\n%s", errorMessage)

		return
	}

	if actualLen == length {
		return
	}

	failf(tb, msgAndArgs, "Expected length to match:\nExpected length: %d\nActual length:   %d\nValue:           %s", length, actualLen, formatValue(value))
}

// TypeAs asserts that value has dynamic type T and returns it.
func TypeAs[T any](tb testing.TB, value any, msgAndArgs ...any) T {
	tb.Helper()

	typed, ok := value.(T)
	if ok {
		return typed
	}

	failf(
		tb,
		msgAndArgs,
		"Expected value to have type:\nExpected type: %s\nActual type:   %s",
		reflect.TypeFor[T]().String(),
		actualTypeName(value),
	)

	var zero T

	return zero
}

func valueLen(value any) (int, string) {
	if value == nil {
		return 0, "Expected array, chan, map, slice, or string, got nil"
	}

	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Array, reflect.Chan, reflect.Map, reflect.Slice, reflect.String:
		return reflected.Len(), ""
	default:
		return 0, fmt.Sprintf("Expected array, chan, map, slice, or string, got %s", reflected.Kind())
	}
}
