package assertx

import (
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"
)

type recordingTB struct {
	testing.TB

	messages []string
}

func (r *recordingTB) Helper() {}

func (r *recordingTB) Fatal(args ...any) {
	r.messages = append(r.messages, fmt.Sprint(args...))
}

func TestFailf(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		msgAndArgs []any
		want       []string
	}{
		{name: "no caller message prints the assertion message alone", want: []string{"Expected x:\nValue: 7"}},
		{name: "format string with arguments follows on its own line", msgAndArgs: []any{"golden for shell %s, run %d", "bash", 2}, want: []string{"Expected x:\nValue: 7\ngolden for shell bash, run 2"}},
		{name: "plain text follows on its own line", msgAndArgs: []any{"sections must render in order"}, want: []string{"Expected x:\nValue: 7\nsections must render in order"}},
		{name: "an empty message adds an empty line", msgAndArgs: []any{""}, want: []string{"Expected x:\nValue: 7\n"}},
		{name: "non-string values are joined with fmt.Sprint", msgAndArgs: []any{42, true}, want: []string{"Expected x:\nValue: 7\n42 true"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			recorder := &recordingTB{}

			failf(recorder, testCase.msgAndArgs, "Expected x:\nValue: %d", 7)

			assert.Equal(t, testCase.want, recorder.messages)
		})
	}
}
