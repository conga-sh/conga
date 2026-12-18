package assertx_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

func TestErrorAs(t *testing.T) {
	t.Parallel()

	inner := &customError{msg: "inner"}

	cases := []struct {
		name       string
		err        error
		wantResult *customError
		want       []string
	}{
		{name: "the error itself matches", err: inner, wantResult: inner},
		{name: "a wrapped cause matches", err: &wrappedError{msg: "outer", cause: inner}, wantResult: inner},
		{name: "a %w cause matches", err: fmt.Errorf("context: %w", inner), wantResult: inner},
		{name: "a member of errors.Join matches", err: errors.Join(errPlain, inner), wantResult: inner},
		{name: "a typed nil pointer matches", err: (*customError)(nil), wantResult: nil},
		{name: "nil fails and returns nil", err: nil, want: []string{"Expected error to match type:\nError:       <nil>\nActual type: <nil>\nTarget type: *assertx_test.customError"}},
		{name: "another type fails and returns nil", err: errPlain, want: []string{"Expected error to match type:\nError:       plain\nActual type: *errors.errorString\nTarget type: *assertx_test.customError"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			result := assertx.ErrorAs[*customError](mock, testCase.err)

			assert.Equal(t, testCase.want, mock.messages)
			assert.True(t, result == testCase.wantResult)
		})
	}
}

func TestErrorAs_OtherTargetKinds(t *testing.T) {
	t.Parallel()

	t.Run("interface target matches an implementing error", func(t *testing.T) {
		t.Parallel()

		mock := &mockTB{}
		deadline := &deadlineError{msg: "timed out"}

		result := assertx.ErrorAs[timeoutError](mock, deadline)

		assert.Zero(t, mock.messages)
		assert.IsError(t, result, deadline)
	})

	t.Run("interface target fails on a plain error", func(t *testing.T) {
		t.Parallel()

		mock := &mockTB{}

		result := assertx.ErrorAs[timeoutError](mock, errPlain)

		assert.Equal(t, []string{"Expected error to match type:\nError:       plain\nActual type: *errors.errorString\nTarget type: assertx_test.timeoutError"}, mock.messages)
		assert.Zero(t, result)
	})

	t.Run("value target matches", func(t *testing.T) {
		t.Parallel()

		mock := &mockTB{}

		result := assertx.ErrorAs[sliceError](mock, sliceError{"a"})

		assert.Zero(t, mock.messages)
		assert.Equal(t, sliceError{"a"}, result)
	})

	t.Run("value target fails and returns the zero value", func(t *testing.T) {
		t.Parallel()

		mock := &mockTB{}

		result := assertx.ErrorAs[sliceError](mock, errPlain)

		assert.Equal(t, []string{"Expected error to match type:\nError:       plain\nActual type: *errors.errorString\nTarget type: assertx_test.sliceError"}, mock.messages)
		assert.True(t, result == nil)
	})
}

func TestNotErrorAs(t *testing.T) {
	t.Parallel()

	inner := &customError{msg: "inner"}

	cases := []struct {
		name string
		err  error
		want []string
	}{
		{name: "nil fails", err: nil, want: []string{"Expected error not to match type:\nError:       <nil>\nTarget type: *assertx_test.customError"}},
		{name: "another type passes", err: errPlain},
		{name: "the error itself fails", err: inner, want: []string{"Expected error not to match type:\nError:       inner\nMatched:     inner\nTarget type: *assertx_test.customError"}},
		{name: "a wrapped cause fails", err: &wrappedError{msg: "outer", cause: inner}, want: []string{"Expected error not to match type:\nError:       outer\nMatched:     inner\nTarget type: *assertx_test.customError"}},
		{name: "a member of errors.Join fails", err: errors.Join(errPlain, inner), want: []string{"Expected error not to match type:\nError:       plain\ninner\nMatched:     inner\nTarget type: *assertx_test.customError"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.NotErrorAs[*customError](mock, testCase.err)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

func TestErrorCause(t *testing.T) {
	t.Parallel()

	cause := errors.New("root")
	sameText := errors.New("root")
	middle := fmt.Errorf("middle: %w", cause)
	uncomparable := sliceError{"a"}

	cases := []struct {
		name  string
		err   error
		cause error
		want  []string
	}{
		{name: "a wrapped cause passes", err: &wrappedError{msg: "outer", cause: cause}, cause: cause},
		{name: "a %w cause passes", err: fmt.Errorf("context: %w", cause), cause: cause},
		{name: "a two-level chain passes on the immediate cause", err: fmt.Errorf("outer: %w", middle), cause: middle},
		{name: "nil error fails", err: nil, cause: cause, want: []string{"Expected error to have cause:\nError: <nil>"}},
		{name: "nil expected cause fails", err: &wrappedError{msg: "outer", cause: cause}, cause: nil, want: []string{"Expected cause is <nil>; use NoErrorCause\nError: outer"}},
		{name: "an error without a cause fails", err: errPlain, cause: cause, want: []string{"Expected error to have cause:\nError: plain\nCause: <nil>\nExpected: root"}},
		{name: "a different instance with the same text fails", err: &wrappedError{msg: "outer", cause: cause}, cause: sameText, want: []string{"Expected error to have cause:\nError: outer\nCause: *errors.errorString (root)\nExpected: *errors.errorString (root)"}},
		{name: "a deeper cause fails", err: fmt.Errorf("outer: %w", middle), cause: cause, want: []string{"Expected error to have cause:\nError: outer: middle: root\nCause: *fmt.wrapError (middle: root)\nExpected: *errors.errorString (root)"}},
		{name: "a non-comparable cause fails without panicking", err: &wrappedError{msg: "outer", cause: uncomparable}, cause: uncomparable, want: []string{"Expected error to have cause:\nError: outer\nCause: assertx_test.sliceError ([a])\nExpected: assertx_test.sliceError ([a])"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.ErrorCause(mock, testCase.err, testCase.cause)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

func TestNoErrorCause(t *testing.T) {
	t.Parallel()

	cause := errors.New("root")

	cases := []struct {
		name string
		err  error
		want []string
	}{
		{name: "an error without a cause passes", err: errPlain},
		{name: "errors.Join passes", err: errors.Join(errPlain, cause)},
		{name: "nil fails", err: nil, want: []string{"Expected error not to have a cause:\nError: <nil>"}},
		{name: "a wrapped cause fails", err: &wrappedError{msg: "outer", cause: cause}, want: []string{"Expected error not to have a cause:\nError: outer\nCause: root"}},
		{name: "a %w cause fails", err: fmt.Errorf("context: %w", cause), want: []string{"Expected error not to have a cause:\nError: context: root\nCause: root"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.NoErrorCause(mock, testCase.err)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}
