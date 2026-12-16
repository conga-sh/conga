package assertx_test

import (
	"math"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

const (
	greaterHeading        = "Expected actual to be greater than bound:\n"
	greaterOrEqualHeading = "Expected actual to be greater than or equal to bound:\n"
	lessHeading           = "Expected actual to be less than bound:\n"
	lessOrEqualHeading    = "Expected actual to be less than or equal to bound:\n"
)

func TestOrdering_Int(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		check         func(mock *mockTB, actual, bound int)
		actual, bound int
		want          []string
	}{
		{name: "Greater above passes", check: greater[int], actual: 3, bound: 2},
		{name: "Greater equal fails", check: greater[int], actual: 3, bound: 3, want: []string{greaterHeading + "Actual: 3\nBound:  3"}},
		{name: "Greater below fails", check: greater[int], actual: 2, bound: 3, want: []string{greaterHeading + "Actual: 2\nBound:  3"}},
		{name: "GreaterOrEqual above passes", check: greaterOrEqual[int], actual: 4, bound: 3},
		{name: "GreaterOrEqual equal passes", check: greaterOrEqual[int], actual: 3, bound: 3},
		{name: "GreaterOrEqual below fails", check: greaterOrEqual[int], actual: 2, bound: 3, want: []string{greaterOrEqualHeading + "Actual: 2\nBound:  3"}},
		{name: "Less below passes", check: less[int], actual: 2, bound: 3},
		{name: "Less equal fails", check: less[int], actual: 3, bound: 3, want: []string{lessHeading + "Actual: 3\nBound:  3"}},
		{name: "Less above fails", check: less[int], actual: 4, bound: 3, want: []string{lessHeading + "Actual: 4\nBound:  3"}},
		{name: "LessOrEqual below passes", check: lessOrEqual[int], actual: 2, bound: 3},
		{name: "LessOrEqual equal passes", check: lessOrEqual[int], actual: 3, bound: 3},
		{name: "LessOrEqual above fails", check: lessOrEqual[int], actual: 4, bound: 3, want: []string{lessOrEqualHeading + "Actual: 4\nBound:  3"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			testCase.check(mock, testCase.actual, testCase.bound)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

func TestOrdering_Float(t *testing.T) {
	t.Parallel()

	nan := math.NaN()

	cases := []struct {
		name          string
		check         func(mock *mockTB, actual, bound float64)
		actual, bound float64
		want          []string
	}{
		{name: "Greater above passes", check: greater[float64], actual: 4.5, bound: 4.25},
		{name: "LessOrEqual above fails", check: lessOrEqual[float64], actual: 4.5, bound: 4.25, want: []string{lessOrEqualHeading + "Actual: 4.5\nBound:  4.25"}},
		{name: "Greater NaN actual fails", check: greater[float64], actual: nan, bound: 1, want: []string{greaterHeading + "Actual: NaN\nBound:  1"}},
		{name: "GreaterOrEqual NaN actual fails", check: greaterOrEqual[float64], actual: nan, bound: 1, want: []string{greaterOrEqualHeading + "Actual: NaN\nBound:  1"}},
		{name: "Less NaN actual fails", check: less[float64], actual: nan, bound: 1, want: []string{lessHeading + "Actual: NaN\nBound:  1"}},
		{name: "LessOrEqual NaN bound fails", check: lessOrEqual[float64], actual: 1, bound: nan, want: []string{lessOrEqualHeading + "Actual: 1\nBound:  NaN"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			testCase.check(mock, testCase.actual, testCase.bound)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

func TestOrdering_String(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		check         func(mock *mockTB, actual, bound string)
		actual, bound string
		want          []string
	}{
		{name: "Less passes bytewise", check: less[string], actual: "a", bound: "b"},
		{name: "Greater compares bytes, not case-folded", check: greater[string], actual: "b", bound: "B"},
		{name: "Less fails with quoted values", check: less[string], actual: "b", bound: "a", want: []string{lessHeading + "Actual: \"b\"\nBound:  \"a\""}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			testCase.check(mock, testCase.actual, testCase.bound)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

func TestOrdering_DefinedStringType(t *testing.T) {
	t.Parallel()

	type label string

	mock := &mockTB{}

	assertx.Greater(mock, label("a"), label("b"))

	assert.Equal(t, []string{greaterHeading + "Actual: \"a\"\nBound:  \"b\""}, mock.messages)
}

func TestOrdering_Duration(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		check         func(mock *mockTB, actual, bound time.Duration)
		actual, bound time.Duration
		want          []string
	}{
		{name: "GreaterOrEqual equal passes", check: greaterOrEqual[time.Duration], actual: 25 * time.Millisecond, bound: 25 * time.Millisecond},
		{name: "GreaterOrEqual below fails", check: greaterOrEqual[time.Duration], actual: 20 * time.Millisecond, bound: 25 * time.Millisecond, want: []string{greaterOrEqualHeading + "Actual: 20ms\nBound:  25ms"}},
		{name: "Less above fails", check: less[time.Duration], actual: time.Second, bound: time.Millisecond, want: []string{lessHeading + "Actual: 1s\nBound:  1ms"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			testCase.check(mock, testCase.actual, testCase.bound)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

// greater and its siblings adapt the variadic assertions to a fixed signature for the tables above.
func greater[T int | float64 | string | time.Duration](mock *mockTB, actual, bound T) {
	assertx.Greater(mock, actual, bound)
}

func greaterOrEqual[T int | float64 | string | time.Duration](mock *mockTB, actual, bound T) {
	assertx.GreaterOrEqual(mock, actual, bound)
}

func less[T int | float64 | string | time.Duration](mock *mockTB, actual, bound T) {
	assertx.Less(mock, actual, bound)
}

func lessOrEqual[T int | float64 | string | time.Duration](mock *mockTB, actual, bound T) {
	assertx.LessOrEqual(mock, actual, bound)
}
