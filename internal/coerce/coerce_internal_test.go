package coerce

import (
	"reflect"
	"strconv"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

func TestUnsupportedTypeError(t *testing.T) {
	t.Parallel()

	err := &unsupportedTypeError{targetType: reflect.TypeFor[chan int]()}

	assert.Equal(t, "unsupported type chan int", err.Error())
	assertx.NoErrorCause(t, err)
}

func TestBooleanError(t *testing.T) {
	t.Parallel()

	err := &booleanError{raw: "maybe"}

	assert.Equal(t, `invalid boolean value "maybe"`, err.Error())
	assert.Equal(t, "expected true or false (or 1 or 0)", err.Note())
	assertx.NoErrorCause(t, err)
}

func TestDurationError(t *testing.T) {
	t.Parallel()

	err := &durationError{raw: "5parsecs"}

	assert.Equal(t, `invalid duration "5parsecs"`, err.Error())
	assert.Equal(t, "accepted units: ns, us (or µs), ms, s, m, h", err.Note())
	assertx.NoErrorCause(t, err)
}

func TestTimeError_RFC3339Hint(t *testing.T) {
	t.Parallel()

	err := &timeError{raw: "1979-05-27"}

	assert.Equal(t, `invalid time "1979-05-27"`, err.Error())
	assert.Equal(t, "expected RFC 3339, e.g. 2006-01-02T15:04:05Z", err.Note())
	assertx.NoErrorCause(t, err)
}

func TestTimeError_Detail(t *testing.T) {
	t.Parallel()

	err := &timeError{raw: "1979-02-30T07:32:00Z", detail: "day out of range"}

	assert.Equal(t, `invalid time "1979-02-30T07:32:00Z"`, err.Error())
	assert.Equal(t, "day out of range", err.Note())
	assertx.NoErrorCause(t, err)
}

func TestURLError(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		kind     urlErrorKind
		expected string
		note     string
	}{
		{name: "malformed", kind: urlErrorMalformed, expected: `invalid URL "ht tp://x"`},
		{name: "missing scheme", kind: urlErrorMissingScheme, expected: `invalid URL "example.com/x"`, note: "missing scheme, e.g. https://"},
		{name: "unknown kind", kind: urlErrorKind(255), expected: `invalid URL "example.com/x"`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := &urlError{raw: "example.com/x", kind: testCase.kind}
			if testCase.kind == urlErrorMalformed {
				err = &urlError{raw: "ht tp://x", kind: testCase.kind}
			}

			assert.Equal(t, testCase.expected, err.Error())
			assert.Equal(t, testCase.note, err.Note())
			assertx.NoErrorCause(t, err)
		})
	}
}

func TestNumError(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		err      *numError
		expected string
	}{
		{
			name:     "invalid integer",
			err:      &numError{raw: "abc", noun: "integer", kind: numErrorInvalid},
			expected: `invalid integer value "abc"`,
		},
		{
			name:     "invalid unsigned integer",
			err:      &numError{raw: "-1", noun: "unsigned integer", kind: numErrorInvalid},
			expected: `invalid unsigned integer value "-1"`,
		},
		{
			name:     "invalid float",
			err:      &numError{raw: "1.2.3", noun: "float", kind: numErrorInvalid},
			expected: `invalid float value "1.2.3"`,
		},
		{
			name:     "out of range",
			err:      &numError{raw: "300", targetType: reflect.TypeFor[int8](), kind: numErrorOutOfRange},
			expected: `value 300 is out of range [-128..127]`,
		},
		{
			name:     "out of range float",
			err:      &numError{raw: "1e39", targetType: reflect.TypeFor[float32](), kind: numErrorOutOfRange},
			expected: `value "1e39" is out of range for float32`,
		},
		{
			name:     "out of range named type",
			err:      &numError{raw: "70000", targetType: reflect.TypeFor[namedPort](), kind: numErrorOutOfRange},
			expected: `value 70000 is out of range [0..65535]`,
		},
		{
			name:     "unknown kind",
			err:      &numError{raw: "abc", kind: numErrorKind(255)},
			expected: `invalid numeric value "abc"`,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.expected, testCase.err.Error())
			assertx.NoErrorCause(t, testCase.err)
		})
	}
}

func TestMapPairError(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		kind     mapPairErrorKind
		expected string
		note     string
	}{
		{name: "invalid pair", kind: mapPairErrorInvalid, expected: `invalid key-value pair "BROKEN"`, note: "expected KEY=VALUE"},
		{name: "empty key", kind: mapPairErrorEmptyKey, expected: `empty key in key-value pair "=value"`},
		{name: "unknown kind", kind: mapPairErrorKind(255), expected: `invalid key-value pair "=value"`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			item := "=value"
			if testCase.kind == mapPairErrorInvalid {
				item = "BROKEN"
			}

			err := &mapPairError{item: item, kind: testCase.kind}

			assert.Equal(t, testCase.expected, err.Error())
			assert.Equal(t, testCase.note, err.Note())
			assertx.NoErrorCause(t, err)
		})
	}
}

func TestConversionError(t *testing.T) {
	t.Parallel()

	err := &conversionError{value: int64(42), targetType: reflect.TypeFor[string]()}

	assert.Equal(t, "cannot convert int64 to string", err.Error())
	assertx.NoErrorCause(t, err)
}

func TestAssignabilityError(t *testing.T) {
	t.Parallel()

	err := &assignabilityError{valueType: reflect.TypeFor[int64](), targetType: reflect.TypeFor[int]()}

	assert.Equal(t, "registered parser returned int64 which is not assignable to int", err.Error())
	assertx.NoErrorCause(t, err)
}

func TestNumError_Unwrap(t *testing.T) {
	t.Parallel()

	t.Run("a strconv failure is the cause", func(t *testing.T) {
		t.Parallel()

		_, parseErr := strconv.ParseFloat("1.2.3", 64)
		err := wrapParseNumError(parseErr, "1.2.3", reflect.TypeFor[float64](), "float")

		assert.Error(t, err)
		assert.Equal(t, `invalid float value "1.2.3"`, err.Error())
		assert.Equal(t, "", errlines.Note(err))

		numberError := assertx.ErrorAs[*strconv.NumError](t, err)
		assert.Equal(t, "ParseFloat", numberError.Func)
	})
}

func TestNumErrorKindFromStrconv(t *testing.T) {
	t.Parallel()

	_, parseErr := strconv.Atoi("abc")

	err := wrapParseNumError(parseErr, "abc", reflect.TypeFor[int](), "integer")

	assert.Equal(t, `invalid integer value "abc"`, err.Error())
	assertx.ErrorCause(t, err, parseErr)
}

// namedPort is a named numeric type whose name fixes no limits.
type namedPort uint16

func TestCoerceDuration_Overflow(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		raw  string
		note string
	}{
		{name: "positive hours", raw: "9999999999h", note: "max 2562047h47m16.854775807s"},
		{name: "negative hours", raw: "-9999999999h", note: "min -2562047h47m16.854775808s"},
		{name: "several components", raw: "9999999999h30m", note: "max 2562047h47m16.854775807s"},
		{name: "fraction", raw: "9999999999.5h", note: "max 2562047h47m16.854775807s"},
		{name: "trailing dot", raw: "99999999999999999999.s", note: "max 2562047h47m16.854775807s"},
		{name: "micro sign", raw: "99999999999999999999\u00b5s", note: "max 2562047h47m16.854775807s"},
		{name: "greek mu", raw: "99999999999999999999\u03bcs", note: "max 2562047h47m16.854775807s"},
		{name: "explicit plus", raw: "+9999999999h", note: "max 2562047h47m16.854775807s"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := coerceDuration(testCase.raw)

			assert.Error(t, err)
			assert.Equal(t, "value "+strconv.Quote(testCase.raw)+" is out of range", err.Error())
			assert.IsError(t, err, strconv.ErrRange)

			assert.Equal(t, testCase.note, errlines.Note(err))
		})
	}
}

func TestCoerceDuration_UnitErrorKeepsAcceptedUnits(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"1x", "30", "invalid", "", "99999999999999999999x", "99999999999999999999", "-", "1h30", ".s"} {
		t.Run(raw, func(t *testing.T) {
			t.Parallel()

			_, err := coerceDuration(raw)

			assert.Error(t, err)
			assert.Equal(t, "invalid duration "+strconv.Quote(raw), err.Error())

			assert.Equal(t, "accepted units: ns, us (or µs), ms, s, m, h", errlines.Note(err))
			assert.NotIsError(t, err, strconv.ErrRange)
		})
	}
}

func TestCoerceDuration_AcceptsTheWholeGrammar(t *testing.T) {
	t.Parallel()

	for raw, expected := range map[string]string{
		"1h30m":                     "1h30m0s",
		".5s":                       "500ms",
		"1.s":                       "1s",
		"1\u00b5s":                  "1µs",
		"1\u03bcs":                  "1µs",
		"-2562047h47m16.854775808s": "-2562047h47m16.854775808s",
	} {
		t.Run(raw, func(t *testing.T) {
			t.Parallel()

			value, err := coerceDuration(raw)

			assert.NoError(t, err)
			assert.Equal(t, expected, value.String())
		})
	}
}
