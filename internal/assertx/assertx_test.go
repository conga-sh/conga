package assertx_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

// mockTB records every fatal message without stopping the test, so a test can read what an assertion did:
// nil messages when it passed, one message when it failed.
type mockTB struct {
	testing.TB

	messages []string
}

func (m *mockTB) Helper() {}

func (m *mockTB) Fatal(args ...any) {
	m.messages = append(m.messages, fmt.Sprint(args...))
}

func (m *mockTB) Fatalf(format string, args ...any) {
	m.messages = append(m.messages, fmt.Sprintf(format, args...))
}

type leaf struct {
	text string
}

type customError struct {
	msg string
}

func (e *customError) Error() string { return e.msg }

type wrappedError struct {
	msg   string
	cause error
}

func (e *wrappedError) Error() string { return e.msg }

func (e *wrappedError) Unwrap() error { return e.cause }

type sliceError []string

func (e sliceError) Error() string { return fmt.Sprint([]string(e)) }

type mapError map[string]int

func (e mapError) Error() string { return fmt.Sprint(map[string]int(e)) }

type timeoutError interface {
	error
	Timeout() bool
}

type deadlineError struct {
	msg string
}

func (e *deadlineError) Error() string { return e.msg }

func (e *deadlineError) Timeout() bool { return true }

var errPlain = errors.New("plain")

func TestPanicsWithValue(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		action     func()
		msgAndArgs []any
		want       []string
	}{
		{name: "matching panic value passes", action: func() { panic("expected panic") }},
		{name: "no panic fails", action: func() {}, want: []string{"Expected function to panic"}},
		{name: "no panic keeps the caller message", action: func() {}, msgAndArgs: []any{"nil context"}, want: []string{"Expected function to panic\nnil context"}},
		{name: "different panic value fails", action: func() { panic("different panic") }, want: []string{"Expected values to be equal:\n-expected panic\n+different panic\n"}},
		{name: "different panic value: the caller message replaces the heading", action: func() { panic("different panic") }, msgAndArgs: []any{"nil context"}, want: []string{"nil context\n-expected panic\n+different panic\n"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.PanicsWithValue(mock, "expected panic", testCase.action, testCase.msgAndArgs...)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

func TestUnreachable(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		msgAndArgs []any
		want       []string
	}{
		{name: "no message", want: []string{"Unreachable code reached"}},
		{name: "caller message follows on its own line", msgAndArgs: []any{"unknown shell %s", "tcsh"}, want: []string{"Unreachable code reached\nunknown shell tcsh"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.Unreachable(mock, testCase.msgAndArgs...)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}
