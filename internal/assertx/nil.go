package assertx

import (
	"fmt"
	"reflect"
	"testing"
)

// Nil asserts that value is nil.
func Nil[T any](tb testing.TB, value T, msgAndArgs ...any) {
	tb.Helper()

	reflected := reflect.ValueOf(&value).Elem()
	if !isNillableKind(reflected.Kind()) {
		failf(tb, msgAndArgs, "Expected value to be nil:\nExpected a nillable kind (chan, func, interface, map, pointer, or slice), got %s", reflected.Kind())

		return
	}

	if reflected.IsNil() {
		return
	}

	failf(tb, msgAndArgs, "Expected value to be nil:\nActual: %s", formatNonNilValue(reflected, value))
}

// NotNil asserts that value is not nil.
func NotNil[T any](tb testing.TB, value T, msgAndArgs ...any) {
	tb.Helper()

	reflected := reflect.ValueOf(&value).Elem()
	if !isNillableKind(reflected.Kind()) {
		failf(tb, msgAndArgs, "Expected value not to be nil:\nExpected a nillable kind (chan, func, interface, map, pointer, or slice), got %s", reflected.Kind())

		return
	}

	if !reflected.IsNil() {
		return
	}

	failf(tb, msgAndArgs, "Expected value not to be nil:\nActual: (%s)(nil)", reflected.Type())
}

func isNillableKind(kind reflect.Kind) bool {
	switch kind {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return true
	default:
		return false
	}
}

func formatNonNilValue(reflected reflect.Value, value any) string {
	if reflected.Kind() == reflect.Interface && !reflected.IsNil() {
		elem := reflected.Elem()
		if isNillableKind(elem.Kind()) && elem.IsNil() {
			return fmt.Sprintf("(%s)(nil)", elem.Type())
		}
	}

	return formatValue(value)
}
