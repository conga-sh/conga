package coerce_test

import (
	"errors"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/coerce"
	"github.com/conga-sh/conga/internal/intx"
)

// integerWidth describes one integer target type with the first literal
// above its range, in decimal and in hexadecimal.
type integerWidth struct {
	targetType     reflect.Type
	signed         bool
	minRaw         string
	minExpected    any
	maxRaw         string
	maxExpected    any
	overflow       string
	overflowHex    string
	negativeBelow  string // first literal below the range (signed types only)
	invalidMessage string // noun in "invalid <noun> value"
	interval       string // "[low..high]" in the out-of-range message
	shownHex       string // overflowHex as the out-of-range message shows it
}

// integerWidths lists every integer target type with its min/max accepted
// boundaries and first out-of-range literals.
func integerWidths() []integerWidth {
	return []integerWidth{
		platformIntWidth(),
		{targetType: reflect.TypeFor[int8](), signed: true, minRaw: "-128", minExpected: int8(math.MinInt8), maxRaw: "127", maxExpected: int8(math.MaxInt8), overflow: "128", overflowHex: "0x80", negativeBelow: "-129", invalidMessage: "integer", interval: "[-128..127]", shownHex: "128"},
		{targetType: reflect.TypeFor[int16](), signed: true, minRaw: "-32768", minExpected: int16(math.MinInt16), maxRaw: "32767", maxExpected: int16(math.MaxInt16), overflow: "32768", overflowHex: "0x8000", negativeBelow: "-32769", invalidMessage: "integer", interval: "[-32768..32767]", shownHex: "32768"},
		{targetType: reflect.TypeFor[int32](), signed: true, minRaw: "-2147483648", minExpected: int32(math.MinInt32), maxRaw: "2147483647", maxExpected: int32(math.MaxInt32), overflow: "2147483648", overflowHex: "0x80000000", negativeBelow: "-2147483649", invalidMessage: "integer", interval: "[-2147483648..2147483647]", shownHex: "2147483648"},
		{targetType: reflect.TypeFor[int64](), signed: true, minRaw: "-9223372036854775808", minExpected: int64(math.MinInt64), maxRaw: "9223372036854775807", maxExpected: int64(math.MaxInt64), overflow: "9223372036854775808", overflowHex: "0x8000000000000000", negativeBelow: "-9223372036854775809", invalidMessage: "integer", interval: "[-9223372036854775808..9223372036854775807]", shownHex: "0x8000000000000000"},
		platformUintWidth(),
		{targetType: reflect.TypeFor[uint8](), minRaw: "0", minExpected: uint8(0), maxRaw: "255", maxExpected: uint8(math.MaxUint8), overflow: "256", overflowHex: "0x100", invalidMessage: "unsigned integer", interval: "[0..255]", shownHex: "256"},
		{targetType: reflect.TypeFor[uint16](), minRaw: "0", minExpected: uint16(0), maxRaw: "65535", maxExpected: uint16(math.MaxUint16), overflow: "65536", overflowHex: "0x10000", invalidMessage: "unsigned integer", interval: "[0..65535]", shownHex: "65536"},
		{targetType: reflect.TypeFor[uint32](), minRaw: "0", minExpected: uint32(0), maxRaw: "4294967295", maxExpected: uint32(math.MaxUint32), overflow: "4294967296", overflowHex: "0x100000000", invalidMessage: "unsigned integer", interval: "[0..4294967295]", shownHex: "4294967296"},
		{targetType: reflect.TypeFor[uint64](), minRaw: "0", minExpected: uint64(0), maxRaw: "18446744073709551615", maxExpected: uint64(math.MaxUint64), overflow: "18446744073709551616", overflowHex: "0x10000000000000000", invalidMessage: "unsigned integer", interval: "[0..18446744073709551615]", shownHex: "0x10000000000000000"},
	}
}

// platformIntWidth is the int row of integerWidths, derived from the platform's
// int size: an overflow literal is the first value above math.MaxInt, and the
// hexadecimal one is shown as typed only when it does not fit int64.
func platformIntWidth() integerWidth {
	overflow := uint64(math.MaxInt) + 1
	shownHex := "0x" + strconv.FormatUint(overflow, 16)

	if strconv.IntSize == 32 {
		shownHex = strconv.FormatUint(overflow, 10)
	}

	return integerWidth{
		targetType:     reflect.TypeFor[int](),
		signed:         true,
		minRaw:         strconv.Itoa(math.MinInt),
		minExpected:    int(math.MinInt),
		maxRaw:         strconv.Itoa(math.MaxInt),
		maxExpected:    int(math.MaxInt),
		overflow:       strconv.FormatUint(overflow, 10),
		overflowHex:    "0x" + strconv.FormatUint(overflow, 16),
		negativeBelow:  "-" + strconv.FormatUint(overflow+1, 10),
		invalidMessage: "integer",
		interval:       "[" + strconv.Itoa(math.MinInt) + ".." + strconv.Itoa(math.MaxInt) + "]",
		shownHex:       shownHex,
	}
}

// platformUintWidth is the uint row of integerWidths. The overflow literal is
// math.MaxUint plus one, written as 2^IntSize in hexadecimal and decimal.
func platformUintWidth() integerWidth {
	overflowHex := "0x1" + strings.Repeat("0", strconv.IntSize/4)
	overflow := "4294967296"
	shownHex := overflow

	if strconv.IntSize == 64 {
		overflow = "18446744073709551616"
		shownHex = overflowHex
	}

	return integerWidth{
		targetType:     reflect.TypeFor[uint](),
		minRaw:         "0",
		minExpected:    uint(0),
		maxRaw:         strconv.FormatUint(math.MaxUint, 10),
		maxExpected:    uint(math.MaxUint),
		overflow:       overflow,
		overflowHex:    overflowHex,
		invalidMessage: "unsigned integer",
		interval:       "[0.." + strconv.FormatUint(math.MaxUint, 10) + "]",
		shownHex:       shownHex,
	}
}

func TestScalar_IntegerSyntaxAccepted(t *testing.T) {
	t.Parallel()

	accepted := []struct {
		raw        string
		expected   int64
		signedOnly bool
	}{
		{raw: "0", expected: 0},
		{raw: "42", expected: 42},
		{raw: "0x2a", expected: 42},
		{raw: "0X2A", expected: 42},
		{raw: "0o52", expected: 42},
		{raw: "0O52", expected: 42},
		{raw: "0b101010", expected: 42},
		{raw: "0B101010", expected: 42},
		{raw: "-0", expected: 0, signedOnly: true},
		{raw: "+5", expected: 5, signedOnly: true},
		{raw: "-42", expected: -42, signedOnly: true},
		{raw: "-0x2a", expected: -42, signedOnly: true},
		{raw: "-0o52", expected: -42, signedOnly: true},
		{raw: "-0b101010", expected: -42, signedOnly: true},
	}

	for _, width := range integerWidths() {
		for _, testCase := range accepted {
			if testCase.signedOnly && !width.signed {
				continue
			}

			t.Run(width.targetType.String()+"/"+testCase.raw, func(t *testing.T) {
				t.Parallel()

				expected := reflect.ValueOf(testCase.expected).Convert(width.targetType).Interface()

				value, err := coerce.Scalar(testCase.raw, width.targetType)

				assert.NoError(t, err)
				assert.Equal(t, expected, value)
			})
		}
	}
}

func TestScalar_IntegerBoundariesAccepted(t *testing.T) {
	t.Parallel()

	for _, width := range integerWidths() {
		for _, testCase := range []struct {
			name     string
			raw      string
			expected any
		}{
			{name: "min", raw: width.minRaw, expected: width.minExpected},
			{name: "max", raw: width.maxRaw, expected: width.maxExpected},
		} {
			t.Run(width.targetType.String()+"/"+testCase.name, func(t *testing.T) {
				t.Parallel()

				value, err := coerce.Scalar(testCase.raw, width.targetType)

				assert.NoError(t, err)
				assert.Equal(t, testCase.expected, value)
			})
		}
	}
}

func TestScalar_IntegerSyntaxRejected(t *testing.T) {
	t.Parallel()

	rejected := []struct {
		raw          string
		note         string
		signedOnly   bool
		unsignedOnly bool
	}{
		{raw: "0755", note: "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)"},
		{raw: "00", note: "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)"},
		{raw: "-07", note: "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", signedOnly: true},
		{raw: "-07", unsignedOnly: true},
		{raw: "-1", unsignedOnly: true},
		{raw: "-0", unsignedOnly: true},
		{raw: "+5", unsignedOnly: true},
		{raw: "0x"},
		{raw: "0X"},
		{raw: "0o"},
		{raw: "0O"},
		{raw: "0b"},
		{raw: "0B"},
		{raw: "1_000"},
		{raw: "0x1_0"},
		{raw: "0b1_0"},
		{raw: "abc"},
	}

	for _, width := range integerWidths() {
		for _, testCase := range rejected {
			if (testCase.signedOnly && !width.signed) || (testCase.unsignedOnly && width.signed) {
				continue
			}

			t.Run(width.targetType.String()+"/"+testCase.raw, func(t *testing.T) {
				t.Parallel()

				_, err := coerce.Scalar(testCase.raw, width.targetType)

				assert.Error(t, err)
				assert.Equal(t, "invalid "+width.invalidMessage+" value "+strconv.Quote(testCase.raw), err.Error())

				intxErr := assertx.ErrorAs[*intx.Error](t, err)
				assert.Equal(t, testCase.note, intxNote(intxErr))
			})
		}
	}
}

func TestScalar_IntegerOutOfRange(t *testing.T) {
	t.Parallel()

	for _, width := range integerWidths() {
		literals := map[string]string{
			width.overflow:    width.overflow,
			width.overflowHex: width.shownHex,
		}
		if width.signed {
			literals[width.negativeBelow] = width.negativeBelow
		}

		for raw, shown := range literals {
			t.Run(width.targetType.String()+"/"+raw, func(t *testing.T) {
				t.Parallel()

				_, err := coerce.Scalar(raw, width.targetType)

				assert.Error(t, err)
				assert.Equal(t, "value "+shown+" is out of range "+width.interval, err.Error())
				assert.IsError(t, err, strconv.ErrRange)
			})
		}
	}
}

// intxNote returns the note of err, or "" when it is nil.
func intxNote(err *intx.Error) string {
	if err == nil {
		return ""
	}

	return err.Note()
}

func TestAsIntegerOverflow(t *testing.T) {
	t.Parallel()

	t.Run("signed", func(t *testing.T) {
		t.Parallel()

		_, err := coerce.Scalar("0x12C", reflect.TypeFor[int8]())

		overflow, ok := coerce.AsIntegerOverflow(err)

		assert.True(t, ok)
		assert.Equal(t, coerce.IntegerOverflow{Raw: "0x12C", Decimal: "300", Low: "-128", High: "127"}, overflow)
	})

	t.Run("unsigned beyond 64 bits keeps the text as written", func(t *testing.T) {
		t.Parallel()

		_, err := coerce.Scalar("99999999999999999999", reflect.TypeFor[uint16]())

		overflow, ok := coerce.AsIntegerOverflow(err)

		assert.True(t, ok)
		assert.Equal(t, coerce.IntegerOverflow{Raw: "99999999999999999999", Decimal: "99999999999999999999", Low: "0", High: "65535"}, overflow)
	})

	t.Run("named type", func(t *testing.T) {
		t.Parallel()

		_, err := coerce.Scalar("70000", reflect.TypeFor[namedPort]())

		overflow, ok := coerce.AsIntegerOverflow(err)

		assert.True(t, ok)
		assert.Equal(t, coerce.IntegerOverflow{Raw: "70000", Decimal: "70000", Low: "0", High: "65535"}, overflow)
	})

	t.Run("float is not an integer overflow", func(t *testing.T) {
		t.Parallel()

		_, err := coerce.Scalar("1e39", reflect.TypeFor[float32]())

		_, ok := coerce.AsIntegerOverflow(err)

		assert.Error(t, err)
		assert.Equal(t, `value "1e39" is out of range for float32`, err.Error())
		assert.IsError(t, err, strconv.ErrRange)
		assert.False(t, ok)
	})

	t.Run("syntax failure is not an overflow", func(t *testing.T) {
		t.Parallel()

		_, err := coerce.Scalar("abc", reflect.TypeFor[int8]())

		_, ok := coerce.AsIntegerOverflow(err)

		assert.Error(t, err)
		assert.Equal(t, `invalid integer value "abc"`, err.Error())
		assert.False(t, ok)
	})

	t.Run("registered parser keeps its own error", func(t *testing.T) {
		t.Parallel()

		registry := coerce.Registry{
			reflect.TypeFor[int8](): func(string) (any, error) { return nil, errors.New("custom failure") },
		}

		_, err := coerce.ScalarWith("300", reflect.TypeFor[int8](), registry, coerce.DecodeContext{})

		_, ok := coerce.AsIntegerOverflow(err)

		assert.Equal(t, "custom failure", err.Error())
		assert.False(t, ok)
	})
}

// namedPort is a named numeric type whose name fixes no limits.
type namedPort uint16
