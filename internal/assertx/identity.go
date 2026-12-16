package assertx

import (
	"fmt"
	"reflect"
	"testing"
)

// Same asserts that expected and actual refer to the same pointer, channel, or unsafe pointer.
func Same(tb testing.TB, expected, actual any, msgAndArgs ...any) {
	tb.Helper()

	if errorMessage := validateIdentityOperands(expected, actual); errorMessage != "" {
		failf(tb, msgAndArgs, "Expected values to be the same instance:\n%s", errorMessage)

		return
	}

	if expected == actual {
		return
	}

	failf(
		tb,
		msgAndArgs,
		"Expected values to be the same instance:\nExpected: %T (0x%x)\nActual:   %T (0x%x)",
		expected,
		reflect.ValueOf(expected).Pointer(),
		actual,
		reflect.ValueOf(actual).Pointer(),
	)
}

// NotSame asserts that expected and actual do not refer to the same pointer, channel, or unsafe pointer.
func NotSame(tb testing.TB, expected, actual any, msgAndArgs ...any) {
	tb.Helper()

	if errorMessage := validateIdentityOperands(expected, actual); errorMessage != "" {
		failf(tb, msgAndArgs, "Expected values not to be the same instance:\n%s", errorMessage)

		return
	}

	if expected != actual {
		return
	}

	failf(tb, msgAndArgs, "Expected values not to be the same instance:\nValue: %T (0x%x)", expected, reflect.ValueOf(expected).Pointer())
}

func validateIdentityOperands(expected, actual any) string {
	if errorMessage := validateIdentityOperand("expected", expected); errorMessage != "" {
		return errorMessage
	}

	return validateIdentityOperand("actual", actual)
}

func validateIdentityOperand(label string, value any) string {
	if value == nil {
		return fmt.Sprintf("nil operand (%s is nil)", label)
	}

	reflected := reflect.ValueOf(value)

	kind := reflected.Kind()
	if kind != reflect.Pointer && kind != reflect.Chan && kind != reflect.UnsafePointer {
		return fmt.Sprintf("Expected pointer, chan, or unsafe.Pointer operand for %s, got %s", label, kind)
	}

	if reflected.IsNil() {
		return fmt.Sprintf("nil operand (%s is a nil %s)", label, reflected.Type())
	}

	return ""
}
