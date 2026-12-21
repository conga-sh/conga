package validation_test

import (
	"math"
	"strconv"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/intx"
)

type rangeExtremeInt64CLI struct {
	noopRunner

	V conga.OptionalFlag[int64] `name:"v" range:"-9223372036854775808..9223372036854775807"`
}

type rangeExtremeUint64CLI struct {
	noopRunner

	V conga.OptionalFlag[uint64] `name:"v" range:"0..18446744073709551615"`
}

type rangeWhitespaceCLI struct {
	noopRunner

	V conga.OptionalFlag[int] `name:"v" range:" 1 .. 10 "`
}

type rangeNegativeBoundsCLI struct {
	noopRunner

	V conga.OptionalFlag[int] `name:"v" range:"-10..-1"`
}

type rangeOverflowInt64CLI struct {
	noopRunner

	V conga.OptionalFlag[int64] `name:"v" range:"..9223372036854775808"`
}

type rangeNegativeUintCLI struct {
	noopRunner

	V conga.OptionalFlag[uint] `name:"v" range:"-1..5"`
}

type rangeFloatForIntCLI struct {
	noopRunner

	V conga.OptionalFlag[int] `name:"v" range:"1.5..5"`
}

type rangeInvertedBoundsCLI struct {
	noopRunner

	V conga.OptionalFlag[int] `name:"v" range:"10..1"`
}

func TestRangeBounds_Extremes(t *testing.T) {
	t.Parallel()

	t.Run("int64 accepts both extreme bounds", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			raw      string
			expected int64
		}{
			{raw: "-9223372036854775808", expected: math.MinInt64},
			{raw: "9223372036854775807", expected: math.MaxInt64},
		}

		for _, testCase := range testCases {
			t.Run(testCase.raw, func(t *testing.T) {
				t.Parallel()

				cli := new(rangeExtremeInt64CLI)
				app := conga.New(cli).Args([]string{"--v", testCase.raw})

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, testCase.expected, cli.V.Get())
			})
		}
	})

	t.Run("uint64 accepts zero and max uint64", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			raw      string
			expected uint64
		}{
			{raw: "0", expected: 0},
			{raw: "18446744073709551615", expected: math.MaxUint64},
		}

		for _, testCase := range testCases {
			t.Run(testCase.raw, func(t *testing.T) {
				t.Parallel()

				cli := new(rangeExtremeUint64CLI)
				app := conga.New(cli).Args([]string{"--v", testCase.raw})

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, testCase.expected, cli.V.Get())
			})
		}
	})

	t.Run("whitespace range accepts bounds and interior", func(t *testing.T) {
		t.Parallel()

		for _, testCase := range []struct {
			raw      string
			expected int
		}{
			{raw: "1", expected: 1},
			{raw: "5", expected: 5},
			{raw: "10", expected: 10},
		} {
			t.Run(testCase.raw, func(t *testing.T) {
				t.Parallel()

				cli := new(rangeWhitespaceCLI)
				app := conga.New(cli).Args([]string{"--v", testCase.raw})

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, testCase.expected, cli.V.Get())
			})
		}
	})

	t.Run("whitespace range rejects outside bounds", func(t *testing.T) {
		t.Parallel()

		for _, testCase := range []struct {
			raw     string
			message string
		}{
			{raw: "0", message: "value 0 is out of range [1..10] for flag --v"},
			{raw: "11", message: "value 11 is out of range [1..10] for flag --v"},
		} {
			t.Run(testCase.raw, func(t *testing.T) {
				t.Parallel()

				app := conga.New[rangeWhitespaceCLI]().Args([]string{"--v", testCase.raw})

				result := runClassification(t, app)

				assertRangeUsageRejection(t, result, testCase.message)
			})
		}
	})

	t.Run("negative bounds accept both endpoints", func(t *testing.T) {
		t.Parallel()

		for _, testCase := range []struct {
			raw      string
			expected int
		}{
			{raw: "-10", expected: -10},
			{raw: "-1", expected: -1},
		} {
			t.Run(testCase.raw, func(t *testing.T) {
				t.Parallel()

				cli := new(rangeNegativeBoundsCLI)
				app := conga.New(cli).Args([]string{"--v", testCase.raw})

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, testCase.expected, cli.V.Get())
			})
		}
	})

	t.Run("negative bounds reject outside endpoints", func(t *testing.T) {
		t.Parallel()

		for _, testCase := range []struct {
			raw     string
			message string
		}{
			{raw: "-11", message: "value -11 is out of range [-10..-1] for flag --v"},
			{raw: "0", message: "value 0 is out of range [-10..-1] for flag --v"},
		} {
			t.Run(testCase.raw, func(t *testing.T) {
				t.Parallel()

				app := conga.New[rangeNegativeBoundsCLI]().Args([]string{"--v", testCase.raw})

				result := runClassification(t, app)

				assertRangeUsageRejection(t, result, testCase.message)
			})
		}
	})

	t.Run("schema errors for invalid or overflowing bounds", func(t *testing.T) {
		t.Parallel()

		t.Run("int64 overflow max bound", func(t *testing.T) {
			t.Parallel()

			result := runClassification(t, conga.New[rangeOverflowInt64CLI]().Args(nil))

			assert.Error(t, result.err)
			assertx.NotErrorAs[*conga.UsageError](t, result.err)
			assert.Equal(t, `struct rangeOverflowInt64CLI field V: range max bound "9223372036854775808" is out of range for int64`, result.err.Error())
			assert.Zero(t, errlines.Origins(result.err))
			assert.Equal(t, "", errlines.Note(result.err))
			assert.Equal(t, "", errlines.Hint(result.err))
			assert.Equal(t, 1, result.exitCode)
			assert.False(t, result.usageShown)
			assert.IsError(t, result.err, strconv.ErrRange)
			assertx.ErrorAs[*intx.Error](t, result.err)
		})

		t.Run("negative min bound on uint", func(t *testing.T) {
			t.Parallel()

			result := runClassification(t, conga.New[rangeNegativeUintCLI]().Args(nil))

			assert.Error(t, result.err)
			assertx.NotErrorAs[*conga.UsageError](t, result.err)
			assert.Equal(t, `struct rangeNegativeUintCLI field V: range min bound "-1" is not a valid uint`, result.err.Error())
			assert.Zero(t, errlines.Origins(result.err))
			assert.Equal(t, "", errlines.Note(result.err))
			assert.Equal(t, "", errlines.Hint(result.err))
			assert.Equal(t, 1, result.exitCode)
			assert.False(t, result.usageShown)
			assert.IsError(t, result.err, strconv.ErrSyntax)
			assertx.ErrorAs[*intx.Error](t, result.err)
		})

		t.Run("float min bound on int", func(t *testing.T) {
			t.Parallel()

			result := runClassification(t, conga.New[rangeFloatForIntCLI]().Args(nil))

			assert.Error(t, result.err)
			assertx.NotErrorAs[*conga.UsageError](t, result.err)
			assert.Equal(t, `struct rangeFloatForIntCLI field V: range min bound "1.5" is not a valid int`, result.err.Error())
			assert.Zero(t, errlines.Origins(result.err))
			assert.Equal(t, "", errlines.Note(result.err))
			assert.Equal(t, "", errlines.Hint(result.err))
			assert.Equal(t, 1, result.exitCode)
			assert.False(t, result.usageShown)
			assert.IsError(t, result.err, strconv.ErrSyntax)
			assertx.ErrorAs[*intx.Error](t, result.err)
		})

		t.Run("min bound greater than max bound", func(t *testing.T) {
			t.Parallel()

			result := runClassification(t, conga.New[rangeInvertedBoundsCLI]().Args(nil))

			assert.Error(t, result.err)
			assertx.NotErrorAs[*conga.UsageError](t, result.err)
			assert.Equal(t, `struct rangeInvertedBoundsCLI field V: min bound "10" cannot be greater than max bound "1"`, result.err.Error())
			assert.Zero(t, errlines.Origins(result.err))
			assert.Equal(t, "", errlines.Note(result.err))
			assert.Equal(t, "", errlines.Hint(result.err))
			assert.Equal(t, 1, result.exitCode)
			assert.False(t, result.usageShown)
			assertx.NoErrorCause(t, result.err)
		})
	})
}

func assertRangeUsageRejection(t *testing.T, result classificationRunResult, expectedMessage string) {
	t.Helper()

	assert.Error(t, result.err)
	assertx.ErrorAs[*conga.UsageError](t, result.err)
	assert.Equal(t, expectedMessage, result.err.Error())
	assert.Zero(t, errlines.Origins(result.err))
	assert.Equal(t, "", errlines.Note(result.err))
	assert.Equal(t, "", errlines.Hint(result.err))
	assert.Equal(t, 2, result.exitCode)
	assert.False(t, result.usageShown)
}
