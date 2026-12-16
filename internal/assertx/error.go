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

	failf(tb, msgAndArgs, "Expected error to match type:\nError:       %v\nTarget type: %s", err, reflect.TypeFor[T]().String())

	var zero T

	return zero
}

// NotErrorAs asserts that no error in err's tree has type T.
func NotErrorAs[T error](tb testing.TB, err error, msgAndArgs ...any) {
	tb.Helper()

	target, ok := errors.AsType[T](err)
	if !ok {
		return
	}

	failf(tb, msgAndArgs, "Expected error not to match type:\nError:       %v\nMatched:     %v\nTarget type: %s", err, target, reflect.TypeFor[T]().String())
}

// ErrorCause asserts that err is non-nil and has a non-nil unwrapped cause, returning the cause.
func ErrorCause(tb testing.TB, err error, msgAndArgs ...any) error {
	tb.Helper()

	if err == nil {
		failf(tb, msgAndArgs, "Expected error to have a cause:\nError: <nil>")

		return nil
	}

	cause := errors.Unwrap(err)
	if cause != nil {
		return cause
	}

	failf(tb, msgAndArgs, "Expected error to have a cause:\nError: %v", err)

	return nil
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
