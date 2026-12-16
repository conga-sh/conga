package assertx_test

import (
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

const lengthKindMessage = "Expected length to match:\nExpected array, chan, map, slice, or string, got "

func TestLen(t *testing.T) {
	t.Parallel()

	bufferedChan := make(chan int, 2)
	bufferedChan <- 1

	cases := []struct {
		name   string
		value  any
		length int
		want   []string
	}{
		{name: "slice passes", value: []int{1, 2}, length: 2},
		{name: "map passes", value: map[string]int{"a": 1}, length: 1},
		{name: "array passes", value: [2]int{1, 2}, length: 2},
		{name: "chan counts queued elements", value: bufferedChan, length: 1},
		{name: "nil slice has length 0", value: []int(nil), length: 0},
		{name: "nil map has length 0", value: map[string]int(nil), length: 0},
		{name: "empty string has length 0", value: "", length: 0},
		{name: "string length counts bytes", value: "世", length: 3},
		{name: "string length is not runes", value: "世", length: 1, want: []string{"Expected length to match:\nExpected length: 1\nActual length:   3\nValue:           \"世\""}},
		{name: "slice mismatch fails", value: []int{1}, length: 3, want: []string{"Expected length to match:\nExpected length: 3\nActual length:   1\nValue:           []int{\n  1,\n}"}},
		{name: "map mismatch fails", value: map[string]int{"a": 1}, length: 2, want: []string{"Expected length to match:\nExpected length: 2\nActual length:   1\nValue:           map[string]int{\n  \"a\": 1,\n}"}},
		{name: "untyped nil fails", value: nil, length: 0, want: []string{lengthKindMessage + "nil"}},
		{name: "int fails", value: 42, length: 1, want: []string{lengthKindMessage + "int"}},
		{name: "pointer to array fails", value: &[2]int{}, length: 2, want: []string{lengthKindMessage + "ptr"}},
		{name: "struct fails", value: leaf{}, length: 0, want: []string{lengthKindMessage + "struct"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.Len(mock, testCase.value, testCase.length)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

func TestTypeAs(t *testing.T) {
	t.Parallel()

	t.Run("int64 target", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name       string
			value      any
			wantResult int64
			want       []string
		}{
			{name: "matching type returns the value", value: int64(7), wantResult: 7},
			{name: "string fails and returns zero", value: "seven", want: []string{"Expected value to have type:\nExpected type: int64\nActual type:   string"}},
			{name: "untyped nil fails and returns zero", value: nil, want: []string{"Expected value to have type:\nExpected type: int64\nActual type:   <nil>"}},
		}

		for _, testCase := range cases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				mock := &mockTB{}

				result := assertx.TypeAs[int64](mock, testCase.value)

				assert.Equal(t, testCase.wantResult, result)
				assert.Equal(t, testCase.want, mock.messages)
			})
		}
	})

	t.Run("interface target passes for an implementing value", func(t *testing.T) {
		t.Parallel()

		mock := &mockTB{}

		result := assertx.TypeAs[error](mock, any(errPlain))

		assert.Zero(t, mock.messages)
		assert.IsError(t, result, errPlain)
	})

	t.Run("interface target fails on nil and shows the interface name", func(t *testing.T) {
		t.Parallel()

		mock := &mockTB{}

		result := assertx.TypeAs[timeoutError](mock, nil)

		assert.Equal(t, []string{"Expected value to have type:\nExpected type: assertx_test.timeoutError\nActual type:   <nil>"}, mock.messages)
		assert.Zero(t, result)
	})

	t.Run("named type does not match its underlying type", func(t *testing.T) {
		t.Parallel()

		mock := &mockTB{}

		result := assertx.TypeAs[time.Duration](mock, any(int64(5)))

		assert.Equal(t, []string{"Expected value to have type:\nExpected type: time.Duration\nActual type:   int64"}, mock.messages)
		assert.Equal(t, time.Duration(0), result)
	})

	t.Run("pointer target does not match a value", func(t *testing.T) {
		t.Parallel()

		mock := &mockTB{}

		result := assertx.TypeAs[*leaf](mock, any(leaf{}))

		assert.Equal(t, []string{"Expected value to have type:\nExpected type: *assertx_test.leaf\nActual type:   assertx_test.leaf"}, mock.messages)
		assert.Zero(t, result)
	})
}
