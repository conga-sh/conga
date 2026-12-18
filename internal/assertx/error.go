package assertx

import (
	"errors"
	"reflect"
	"testing"
)

// ErrorAs asserts that any error in err's tree has type T and returns the matched error.
func ErrorAs[T error](tb testing.TB, err error, msgAndArgs ...any) T {
	tb.Helper()

	target, ok := errors.AsType[T](err)
	if ok {
		return target
	}

	failf(tb, msgAndArgs, "Expected error to match type:\nError:       %v\nActual type: %T\nTarget type: %s", err, err, reflect.TypeFor[T]().String())

	var zero T

	return zero
}

// NotErrorAs asserts that err is non-nil and no error in err's tree has type T.
func NotErrorAs[T error](tb testing.TB, err error, msgAndArgs ...any) {
	tb.Helper()

	if err == nil {
		failf(tb, msgAndArgs, "Expected error not to match type:\nError:       <nil>\nTarget type: %s", reflect.TypeFor[T]().String())

		return
	}

	target, ok := errors.AsType[T](err)
	if !ok {
		return
	}

	failf(tb, msgAndArgs, "Expected error not to match type:\nError:       %v\nMatched:     %v\nTarget type: %s", err, target, reflect.TypeFor[T]().String())
}

// ErrorCause asserts that err is non-nil and that its direct cause, errors.Unwrap(err), is cause.
// The direct cause is compared with ==; unlike errors.Is, a deeper cause does not match.
func ErrorCause(tb testing.TB, err, cause error, msgAndArgs ...any) {
	tb.Helper()

	if err == nil {
		failf(tb, msgAndArgs, "Expected error to have cause:\nError: <nil>")

		return
	}

	if cause == nil {
		failf(tb, msgAndArgs, "Expected cause is <nil>; use NoErrorCause\nError: %v", err)

		return
	}

	actual := errors.Unwrap(err)
	if actual == nil {
		failf(tb, msgAndArgs, "Expected error to have cause:\nError: %v\nCause: <nil>\nExpected: %v", err, cause)

		return
	}

	if reflect.TypeOf(actual).Comparable() && actual == cause { //nolint:err113,errorlint // compares the direct cause only; errors.Is would also match a deeper cause
		return
	}

	failf(tb, msgAndArgs, "Expected error to have cause:\nError: %v\nCause: %T (%v)\nExpected: %T (%v)", err, actual, actual, cause, cause)
}

// NoErrorCause asserts that err is non-nil and has no unwrapped cause.
func NoErrorCause(tb testing.TB, err error, msgAndArgs ...any) {
	tb.Helper()

	if err == nil {
		failf(tb, msgAndArgs, "Expected error not to have a cause:\nError: <nil>")

		return
	}

	cause := errors.Unwrap(err)
	if cause == nil {
		return
	}

	failf(tb, msgAndArgs, "Expected error not to have a cause:\nError: %v\nCause: %v", err, cause)
}
