package assertx_test

import (
	"os"
	"sync"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

const nillableKindMessage = "Expected a nillable kind (chan, func, interface, map, pointer, or slice), got "

func TestNil(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		check func(mock *mockTB)
		want  []string
	}{
		{name: "nil chan passes", check: func(mock *mockTB) { assertx.Nil(mock, chan int(nil)) }},
		{name: "nil func passes", check: func(mock *mockTB) { assertx.Nil(mock, (func())(nil)) }},
		{name: "nil interface passes", check: func(mock *mockTB) { assertx.Nil(mock, error(nil)) }},
		{name: "nil map passes", check: func(mock *mockTB) { assertx.Nil(mock, map[string]int(nil)) }},
		{name: "nil pointer passes", check: func(mock *mockTB) { assertx.Nil(mock, (*leaf)(nil)) }},
		{name: "nil slice passes", check: func(mock *mockTB) { assertx.Nil(mock, []int(nil)) }},
		{name: "any holding untyped nil passes", check: func(mock *mockTB) { assertx.Nil[any](mock, nil) }},
		{name: "non-nil chan fails", check: func(mock *mockTB) { assertx.Nil(mock, make(chan int)) }, want: []string{"Expected value to be nil:\nActual: make(chan int, 0)"}},
		{name: "non-nil func fails", check: func(mock *mockTB) { assertx.Nil(mock, func() {}) }, want: []string{"Expected value to be nil:\nActual: func()"}},
		{name: "non-nil interface fails", check: func(mock *mockTB) { assertx.Nil(mock, error(&customError{msg: "boom"})) }, want: []string{"Expected value to be nil:\nActual: &assertx_test.customError{\n  msg: \"boom\",\n}"}},
		{name: "empty map fails", check: func(mock *mockTB) { assertx.Nil(mock, map[string]int{}) }, want: []string{"Expected value to be nil:\nActual: map[string]int{}"}},
		{name: "non-nil pointer fails", check: func(mock *mockTB) { assertx.Nil(mock, &leaf{text: "a"}) }, want: []string{"Expected value to be nil:\nActual: &assertx_test.leaf{\n  text: \"a\",\n}"}},
		{name: "empty slice fails", check: func(mock *mockTB) { assertx.Nil(mock, []int{}) }, want: []string{"Expected value to be nil:\nActual: []int{}"}},
		{name: "interface holding typed nil pointer fails", check: func(mock *mockTB) { assertx.Nil(mock, error((*customError)(nil))) }, want: []string{"Expected value to be nil:\nActual: (*assertx_test.customError)(nil)"}},
		{name: "any holding typed nil map fails", check: func(mock *mockTB) { assertx.Nil[any](mock, map[string]int(nil)) }, want: []string{"Expected value to be nil:\nActual: (map[string]int)(nil)"}},
		{name: "int fails", check: func(mock *mockTB) { assertx.Nil(mock, 0) }, want: []string{"Expected value to be nil:\n" + nillableKindMessage + "int"}},
		{name: "struct fails", check: func(mock *mockTB) { assertx.Nil(mock, leaf{}) }, want: []string{"Expected value to be nil:\n" + nillableKindMessage + "struct"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			testCase.check(mock)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

func TestNotNil(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		check func(mock *mockTB)
		want  []string
	}{
		{name: "non-nil chan passes", check: func(mock *mockTB) { assertx.NotNil(mock, make(chan int)) }},
		{name: "non-nil func passes", check: func(mock *mockTB) { assertx.NotNil(mock, func() {}) }},
		{name: "non-nil interface passes", check: func(mock *mockTB) { assertx.NotNil(mock, errPlain) }},
		{name: "empty map passes", check: func(mock *mockTB) { assertx.NotNil(mock, map[string]int{}) }},
		{name: "non-nil pointer passes", check: func(mock *mockTB) { assertx.NotNil(mock, &leaf{}) }},
		{name: "empty slice passes", check: func(mock *mockTB) { assertx.NotNil(mock, []int{}) }},
		{name: "interface holding typed nil pointer passes", check: func(mock *mockTB) { assertx.NotNil(mock, error((*customError)(nil))) }},
		{name: "nil chan fails", check: func(mock *mockTB) { assertx.NotNil(mock, chan int(nil)) }, want: []string{"Expected value not to be nil:\nActual: (chan int)(nil)"}},
		{name: "nil func fails", check: func(mock *mockTB) { assertx.NotNil(mock, (func())(nil)) }, want: []string{"Expected value not to be nil:\nActual: (func())(nil)"}},
		{name: "nil interface fails", check: func(mock *mockTB) { assertx.NotNil(mock, error(nil)) }, want: []string{"Expected value not to be nil:\nActual: (error)(nil)"}},
		{name: "nil map fails", check: func(mock *mockTB) { assertx.NotNil(mock, map[string]int(nil)) }, want: []string{"Expected value not to be nil:\nActual: (map[string]int)(nil)"}},
		{name: "nil pointer fails", check: func(mock *mockTB) { assertx.NotNil(mock, (*leaf)(nil)) }, want: []string{"Expected value not to be nil:\nActual: (*assertx_test.leaf)(nil)"}},
		{name: "nil slice fails", check: func(mock *mockTB) { assertx.NotNil(mock, []int(nil)) }, want: []string{"Expected value not to be nil:\nActual: ([]int)(nil)"}},
		{name: "any holding untyped nil fails", check: func(mock *mockTB) { assertx.NotNil[any](mock, nil) }, want: []string{"Expected value not to be nil:\nActual: (interface {})(nil)"}},
		{name: "int fails", check: func(mock *mockTB) { assertx.NotNil(mock, 42) }, want: []string{"Expected value not to be nil:\n" + nillableKindMessage + "int"}},
		{name: "string fails", check: func(mock *mockTB) { assertx.NotNil(mock, "") }, want: []string{"Expected value not to be nil:\n" + nillableKindMessage + "string"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			testCase.check(mock)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

// TestNotNil_NoRaceOnLiveFile runs under -race: NotNil must not read the fields of a value whose *os.File a
// goroutine keeps writing to.
func TestNotNil_NoRaceOnLiveFile(t *testing.T) {
	t.Parallel()

	reader, writer, err := os.Pipe()
	assert.NoError(t, err)

	stop := make(chan struct{})

	var group sync.WaitGroup

	group.Go(func() {
		buffer := make([]byte, 64)
		for {
			if _, readErr := reader.Read(buffer); readErr != nil {
				return
			}
		}
	})
	group.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				if _, writeErr := writer.WriteString("x"); writeErr != nil {
					return
				}
			}
		}
	})

	holder := &struct{ file *os.File }{file: writer}
	mock := &mockTB{}

	for range 200 {
		assertx.NotNil(mock, holder)
	}

	close(stop)
	assert.NoError(t, writer.Close())
	assert.NoError(t, reader.Close())
	group.Wait()

	assert.Zero(t, mock.messages)
}
