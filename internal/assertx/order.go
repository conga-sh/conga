package assertx

import (
	"cmp"
	"fmt"
	"reflect"
	"testing"
)

// Greater asserts that actual > bound.
func Greater[T cmp.Ordered](tb testing.TB, actual, bound T, msgAndArgs ...any) {
	tb.Helper()

	if actual > bound {
		return
	}

	failf(tb, msgAndArgs, "Expected actual to be greater than bound:\nActual: %s\nBound:  %s", formatOrdered(actual), formatOrdered(bound))
}

// GreaterOrEqual asserts that actual >= bound.
func GreaterOrEqual[T cmp.Ordered](tb testing.TB, actual, bound T, msgAndArgs ...any) {
	tb.Helper()

	if actual >= bound {
		return
	}

	failf(tb, msgAndArgs, "Expected actual to be greater than or equal to bound:\nActual: %s\nBound:  %s", formatOrdered(actual), formatOrdered(bound))
}

// Less asserts that actual < bound.
func Less[T cmp.Ordered](tb testing.TB, actual, bound T, msgAndArgs ...any) {
	tb.Helper()

	if actual < bound {
		return
	}

	failf(tb, msgAndArgs, "Expected actual to be less than bound:\nActual: %s\nBound:  %s", formatOrdered(actual), formatOrdered(bound))
}

// LessOrEqual asserts that actual <= bound.
func LessOrEqual[T cmp.Ordered](tb testing.TB, actual, bound T, msgAndArgs ...any) {
	tb.Helper()

	if actual <= bound {
		return
	}

	failf(tb, msgAndArgs, "Expected actual to be less than or equal to bound:\nActual: %s\nBound:  %s", formatOrdered(actual), formatOrdered(bound))
}

func formatOrdered[T cmp.Ordered](value T) string {
	reflected := reflect.ValueOf(value)
	if reflected.Kind() == reflect.String {
		return fmt.Sprintf("%q", reflected.String())
	}

	return fmt.Sprint(value)
}
