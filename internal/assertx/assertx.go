// Package assertx provides testing assertion extensions augmenting github.com/alecthomas/assert/v2.
package assertx

import (
	"testing"

	"github.com/alecthomas/assert/v2"
)

// PanicsWithValue asserts that action panics and that the recovered value equals expected.
func PanicsWithValue(tb testing.TB, expected any, action func(), msgAndArgs ...any) {
	tb.Helper()

	defer func() {
		tb.Helper()

		recovered := recover()
		if recovered == nil {
			failf(tb, msgAndArgs, "Expected function to panic")

			return
		}

		assert.Equal(tb, expected, recovered, msgAndArgs...)
	}()

	action()
}

// Unreachable fails the test immediately, marking a code location that must not be reached.
func Unreachable(tb testing.TB, msgAndArgs ...any) {
	tb.Helper()

	failf(tb, msgAndArgs, "Unreachable code reached")
}
