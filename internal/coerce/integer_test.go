package coerce_test

import (
	"errors"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/coerce"
	"github.com/conga-sh/conga/internal/intx"
)

// integerWidth describes one integer target type with the first literal
// above its range, in decimal and in hexadecimal.
type integerWidth struct {
	targetType     reflect.Type
	signed         bool
	overflow       string
	overflowHex    string
	negativeBelow  string // first literal below the range (signed types only)
	invalidMessage string // noun in "invalid <noun> value"
	interval       string // "[low..high]" in the out-of-range message
	shownHex       string // overflowHex as the out-of-range message shows it
}

// integerWidths lists every integer target type with its first out-of-range
// literals.
func integerWidths() []integerWidth {
	return []integerWidth{
		platformIntWidth(),
		{targetType: reflect.TypeFor[int8](), signed: true, overflow: "128", overflowHex: "0x80", negativeBelow: "-129", invalidMessage: "integer", interval: "[-128..127]", shownHex: "128"},
		{targetType: reflect.TypeFor[int16](), signed: true, overflow: "32768", overflowHex: "0x8000", negativeBelow: "-32769", invalidMessage: "integer", interval: "[-32768..32767]", shownHex: "32768"},
		{targetType: reflect.TypeFor[int32](), signed: true, overflow: "2147483648", overflowHex: "0x80000000", negativeBelow: "-2147483649", invalidMessage: "integer", interval: "[-2147483648..2147483647]", shownHex: "2147483648"},
		{targetType: reflect.TypeFor[int64](), signed: true, overflow: "9223372036854775808", overflowHex: "0x8000000000000000", negativeBelow: "-9223372036854775809", invalidMessage: "integer", interval: "[-9223372036854775808..9223372036854775807]", shownHex: "0x8000000000000000"},
		platformUintWidth(),
		{targetType: reflect.TypeFor[uint8](), overflow: "256", overflowHex: "0x100", invalidMessage: "unsigned integer", interval: "[0..255]", shownHex: "256"},
		{targetType: reflect.TypeFor[uint16](), overflow: "65536", overflowHex: "0x10000", invalidMessage: "unsigned integer", interval: "[0..65535]", shownHex: "65536"},
		{targetType: reflect.TypeFor[uint32](), overflow: "4294967296", overflowHex: "0x100000000", invalidMessage: "unsigned integer", interval: "[0..4294967295]", shownHex: "4294967296"},
		{targetType: reflect.TypeFor[uint64](), overflow: "18446744073709551616", overflowHex: "0x10000000000000000", invalidMessage: "unsigned integer", interval: "[0..18446744073709551615]", shownHex: "0x10000000000000000"},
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

func TestScalar_IntegerSyntaxRejected(t *testing.T) {
	t.Parallel()

	rejected := []struct {
		raw          string
		note         string
		hint         string
		signedOnly   bool
		unsignedOnly bool
	}{
		{raw: "0755", note: "a leading zero is ambiguous", hint: "write 0o755 for octal, 755 for decimal or 0x755 for hex"},
		{raw: "00", note: "a leading zero is ambiguous", hint: "write 0o0 for octal, 0 for decimal or 0x0 for hex"},
		{raw: "-07", note: "a leading zero is ambiguous", hint: "write -0o7 for octal, -7 for decimal or -0x7 for hex", signedOnly: true},
		{raw: "-07", unsignedOnly: true},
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
				intxErr, _ := errors.AsType[*intx.Error](err)

				assert.Equal(t, testCase.note, intxNote(intxErr))
				assert.Equal(t, testCase.hint, intxHint(intxErr))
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

// intxHint returns the hint of err, or "" when it is nil.
func intxHint(err *intx.Error) string {
	if err == nil {
		return ""
	}

	return err.Hint()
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
		assert.False(t, ok)
	})

	t.Run("syntax failure is not an overflow", func(t *testing.T) {
		t.Parallel()

		_, err := coerce.Scalar("abc", reflect.TypeFor[int8]())

		_, ok := coerce.AsIntegerOverflow(err)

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
