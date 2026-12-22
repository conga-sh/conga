package assertx_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

// TestMsgAndArgsForwarding calls every failure path with and without a caller message: the message must
// reach the failure output as one extra line after the assertion's own message.
func TestMsgAndArgsForwarding(t *testing.T) {
	t.Parallel()

	first := &leaf{text: "a"}
	second := &leaf{text: "a"}

	cases := []struct {
		name string
		fail func(mock *mockTB, msgAndArgs ...any)
	}{
		{name: "Nil", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.Nil(mock, first, msgAndArgs...) }},
		{name: "Nil non-nillable kind", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.Nil(mock, 1, msgAndArgs...) }},
		{name: "NotNil", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.NotNil(mock, (*leaf)(nil), msgAndArgs...) }},
		{name: "NotNil non-nillable kind", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.NotNil(mock, 1, msgAndArgs...) }},
		{name: "Same", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.Same(mock, first, second, msgAndArgs...) }},
		{name: "Same invalid operand", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.Same(mock, nil, first, msgAndArgs...) }},
		{name: "NotSame", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.NotSame(mock, first, first, msgAndArgs...) }},
		{name: "NotSame invalid operand", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.NotSame(mock, first, nil, msgAndArgs...) }},
		{name: "Len", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.Len(mock, []int{1}, 2, msgAndArgs...) }},
		{name: "Len unsupported kind", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.Len(mock, 1, 2, msgAndArgs...) }},
		{name: "TypeAs", fail: func(mock *mockTB, msgAndArgs ...any) { _ = assertx.TypeAs[int](mock, "x", msgAndArgs...) }},
		{name: "ErrorAs", fail: func(mock *mockTB, msgAndArgs ...any) {
			_ = assertx.ErrorAs[*customError](mock, errPlain, msgAndArgs...)
		}},
		{name: "NotErrorAs", fail: func(mock *mockTB, msgAndArgs ...any) {
			assertx.NotErrorAs[*customError](mock, &customError{}, msgAndArgs...)
		}},
		{name: "NotErrorAs nil", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.NotErrorAs[*customError](mock, nil, msgAndArgs...) }},
		{name: "ErrorCause", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.ErrorCause(mock, errPlain, errPlain, msgAndArgs...) }},
		{name: "ErrorCause nil", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.ErrorCause(mock, nil, errPlain, msgAndArgs...) }},
		{name: "NoErrorCause", fail: func(mock *mockTB, msgAndArgs ...any) {
			assertx.NoErrorCause(mock, &wrappedError{msg: "outer", cause: errPlain}, msgAndArgs...)
		}},
		{name: "NoErrorCause nil", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.NoErrorCause(mock, nil, msgAndArgs...) }},
		{name: "NotContainsAny", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.NotContainsAny(mock, "abc", "b", msgAndArgs...) }},
		{name: "NotHasPrefix", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.NotHasPrefix(mock, "abc", "a", msgAndArgs...) }},
		{name: "NotHasSuffix", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.NotHasSuffix(mock, "abc", "c", msgAndArgs...) }},
		{name: "ValidUTF8", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.ValidUTF8(mock, "\xff", msgAndArgs...) }},
		{name: "MatchesRegexp", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.MatchesRegexp(mock, "abc", `^b`, msgAndArgs...) }},
		{name: "MatchesRegexp invalid pattern", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.MatchesRegexp(mock, "abc", `(`, msgAndArgs...) }},
		{name: "ValidJSON", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.ValidJSON(mock, []byte(`{`), msgAndArgs...) }},
		{name: "EqualJSON expected invalid", fail: func(mock *mockTB, msgAndArgs ...any) {
			assertx.EqualJSON(mock, `{`, `{}`, nil, msgAndArgs...)
		}},
		{name: "EqualJSON actual invalid", fail: func(mock *mockTB, msgAndArgs ...any) {
			assertx.EqualJSON(mock, `{}`, `{`, nil, msgAndArgs...)
		}},
		{name: "EqualJSON placeholder missing", fail: func(mock *mockTB, msgAndArgs ...any) {
			assertx.EqualJSON(mock, `{}`, `{}`, jsonTestChecks(), msgAndArgs...)
		}},
		{name: "EqualJSON check fails", fail: func(mock *mockTB, msgAndArgs ...any) {
			assertx.EqualJSON(
				mock,
				`{"timestamp":"<TIMESTAMP>","dir":"<WORKDIR>"}`,
				`{"timestamp":"x","dir":"/tmp/é"}`,
				jsonTestChecks(),
				msgAndArgs...,
			)
		}},
		{name: "EqualJSON content differs", fail: func(mock *mockTB, msgAndArgs ...any) {
			assertx.EqualJSON(mock, `{"a":1}`, `{"a":2}`, nil, msgAndArgs...)
		}},
		{name: "EqualJSON whitespace differs", fail: func(mock *mockTB, msgAndArgs ...any) {
			assertx.EqualJSON(mock, `{"a":1}`, "{\"a\":1}\n", nil, msgAndArgs...)
		}},
		{name: "SliceContainsFunc", fail: func(mock *mockTB, msgAndArgs ...any) {
			assertx.SliceContainsFunc(mock, []int{1}, isEven, msgAndArgs...)
		}},
		{name: "SliceContainsFunc nil match", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.SliceContainsFunc(mock, []int{1}, nil, msgAndArgs...) }},
		{name: "NotSliceContainsFunc", fail: func(mock *mockTB, msgAndArgs ...any) {
			assertx.NotSliceContainsFunc(mock, []int{2}, isEven, msgAndArgs...)
		}},
		{name: "NotSliceContainsFunc nil match", fail: func(mock *mockTB, msgAndArgs ...any) {
			assertx.NotSliceContainsFunc(mock, []int{1}, nil, msgAndArgs...)
		}},
		{name: "MapContainsKey", fail: func(mock *mockTB, msgAndArgs ...any) {
			assertx.MapContainsKey(mock, map[string]int{}, "a", msgAndArgs...)
		}},
		{name: "NotMapContainsKey", fail: func(mock *mockTB, msgAndArgs ...any) {
			assertx.NotMapContainsKey(mock, map[string]int{"a": 1}, "a", msgAndArgs...)
		}},
		{name: "Greater", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.Greater(mock, 1, 2, msgAndArgs...) }},
		{name: "GreaterOrEqual", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.GreaterOrEqual(mock, 1, 2, msgAndArgs...) }},
		{name: "Less", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.Less(mock, 2, 1, msgAndArgs...) }},
		{name: "LessOrEqual", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.LessOrEqual(mock, 2, 1, msgAndArgs...) }},
		{name: "PanicsWithValue no panic", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.PanicsWithValue(mock, "x", func() {}, msgAndArgs...) }},
		{name: "Unreachable", fail: func(mock *mockTB, msgAndArgs ...any) { assertx.Unreachable(mock, msgAndArgs...) }},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			withoutMessage := &mockTB{}
			testCase.fail(withoutMessage)

			withMessage := &mockTB{}
			testCase.fail(withMessage, "note %d", 1)

			assertx.Len(t, withoutMessage.messages, 1)
			assert.Equal(t, []string{withoutMessage.messages[0] + "\nnote 1"}, withMessage.messages)
		})
	}
}
