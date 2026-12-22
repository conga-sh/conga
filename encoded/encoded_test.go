package encoded_test

import (
	"encoding"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/encoded"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

var (
	_ fmt.Stringer             = encoded.Hex(nil)
	_ encoding.TextMarshaler   = encoded.Hex(nil)
	_ encoding.TextUnmarshaler = (*encoded.Hex)(nil)
	_ conga.HelpProvider       = encoded.Hex(nil)

	_ fmt.Stringer             = encoded.Base64(nil)
	_ encoding.TextMarshaler   = encoded.Base64(nil)
	_ encoding.TextUnmarshaler = (*encoded.Base64)(nil)
	_ conga.HelpProvider       = encoded.Base64(nil)
)

func TestHex(t *testing.T) {
	t.Parallel()

	t.Run("accepted spellings and round trip", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name     string
			input    string
			expected encoded.Hex
			rendered string
		}{
			{
				name:     "lowercase",
				input:    "deadbeef",
				expected: encoded.Hex{0xde, 0xad, 0xbe, 0xef},
				rendered: "deadbeef",
			},
			{
				name:     "uppercase",
				input:    "DEADBEEF",
				expected: encoded.Hex{0xde, 0xad, 0xbe, 0xef},
				rendered: "deadbeef",
			},
			{
				name:     "mixed case",
				input:    "aB",
				expected: encoded.Hex{0xab},
				rendered: "ab",
			},
			{
				name:     "lowercase 0x prefix",
				input:    "0xdeadbeef",
				expected: encoded.Hex{0xde, 0xad, 0xbe, 0xef},
				rendered: "deadbeef",
			},
			{
				name:     "uppercase 0X prefix",
				input:    "0XDEADBEEF",
				expected: encoded.Hex{0xde, 0xad, 0xbe, 0xef},
				rendered: "deadbeef",
			},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				var value encoded.Hex
				assert.NoError(t, value.UnmarshalText([]byte(testCase.input)))
				assert.Equal(t, testCase.expected, value)
				assert.Equal(t, testCase.rendered, value.String())

				text, err := value.MarshalText()
				assert.NoError(t, err)
				assert.Equal(t, testCase.rendered, string(text))
			})
		}
	})

	t.Run("empty and nil behaviour", func(t *testing.T) {
		t.Parallel()

		var nilHex encoded.Hex

		text, err := nilHex.MarshalText()
		assert.NoError(t, err)
		assert.Equal(t, "", string(text))
		assert.Equal(t, "", nilHex.String())

		var target encoded.Hex
		assert.NoError(t, target.UnmarshalText([]byte("")))
		assert.Zero(t, target)
	})

	t.Run("copy on decode", func(t *testing.T) {
		t.Parallel()

		input := []byte("0a0b")

		var value encoded.Hex
		assert.NoError(t, value.UnmarshalText(input))

		input[0] = 'f'

		assert.Equal(t, encoded.Hex{0x0a, 0x0b}, value)
	})

	t.Run("receiver unchanged after failure", func(t *testing.T) {
		t.Parallel()

		value := encoded.Hex{0xca, 0xfe}

		err := value.UnmarshalText([]byte("zz"))

		assert.Error(t, err)
		assert.Equal(t, `invalid hex value "zz"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "encoding/hex: invalid byte: U+007A 'z'", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorCause(t, err, hex.InvalidByteError('z'))
		assert.Equal(t, encoded.Hex{0xca, 0xfe}, value)
	})

	t.Run("invalid inputs", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name    string
			input   string
			message string
			note    string
			cause   error
		}{
			{
				name:    "bare 0x",
				input:   "0x",
				message: `invalid hex value "0x"`,
				note:    "",
				cause:   nil,
			},
			{
				name:    "bare 0X",
				input:   "0X",
				message: `invalid hex value "0X"`,
				note:    "",
				cause:   nil,
			},
			{
				name:    "double prefix",
				input:   "0x0xdead",
				message: `invalid hex value "0x0xdead"`,
				note:    "encoding/hex: invalid byte: U+0078 'x'",
				cause:   hex.InvalidByteError('x'),
			},
			{
				name:    "odd length with prefix",
				input:   "0xabc",
				message: `invalid hex value "0xabc"`,
				note:    "encoding/hex: odd length hex string",
				cause:   hex.ErrLength,
			},
			{
				name:    "invalid hex byte",
				input:   "zz",
				message: `invalid hex value "zz"`,
				note:    "encoding/hex: invalid byte: U+007A 'z'",
				cause:   hex.InvalidByteError('z'),
			},
			{
				name:    "odd length",
				input:   "abc",
				message: `invalid hex value "abc"`,
				note:    "encoding/hex: odd length hex string",
				cause:   hex.ErrLength,
			},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				var value encoded.Hex

				err := value.UnmarshalText([]byte(testCase.input))

				assert.Error(t, err)
				assert.Equal(t, testCase.message, err.Error())
				assert.Equal(t, testCase.note, errlines.Note(err))

				if testCase.cause == nil {
					assertx.NoErrorCause(t, err)
				} else {
					assertx.ErrorCause(t, err, testCase.cause)
				}
			})
		}
	})

	t.Run("help", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "Hex-encoded bytes (e.g. deadbeef, optional 0x prefix)", encoded.Hex(nil).Help())
	})
}

func TestBase64(t *testing.T) {
	t.Parallel()

	t.Run("standard and URL-safe padded and raw alphabets", func(t *testing.T) {
		t.Parallel()

		expected := encoded.Base64{0xfb, 0xff, 0xbf, 0xff}

		const standardPadded = "+/+//w=="

		testCases := []struct {
			name  string
			input string
		}{
			{name: "standard padded", input: "+/+//w=="},
			{name: "standard raw", input: "+/+//w"},
			{name: "URL-safe padded", input: "-_-__w=="},
			{name: "URL-safe raw", input: "-_-__w"},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				var value encoded.Base64
				assert.NoError(t, value.UnmarshalText([]byte(testCase.input)))
				assert.Equal(t, expected, value)
				assert.Equal(t, standardPadded, value.String())

				text, err := value.MarshalText()
				assert.NoError(t, err)
				assert.Equal(t, standardPadded, string(text))
			})
		}
	})

	t.Run("line breaks and empty input", func(t *testing.T) {
		t.Parallel()

		var mid encoded.Base64
		assert.NoError(t, mid.UnmarshalText([]byte("aGVs\nbG8=")))
		assert.Equal(t, encoded.Base64("hello"), mid)

		var trailing encoded.Base64
		assert.NoError(t, trailing.UnmarshalText([]byte("aGVsbG8=\n")))
		assert.Equal(t, encoded.Base64("hello"), trailing)

		var crlf encoded.Base64
		assert.NoError(t, crlf.UnmarshalText([]byte("aGVs\r\nbG8=\r\n")))
		assert.Equal(t, encoded.Base64("hello"), crlf)

		var newlineOnly encoded.Base64
		assert.NoError(t, newlineOnly.UnmarshalText([]byte("\n")))
		assert.Zero(t, newlineOnly)

		var empty encoded.Base64
		assert.NoError(t, empty.UnmarshalText([]byte("")))
		assert.Zero(t, empty)
	})

	t.Run("zero and nil behaviour", func(t *testing.T) {
		t.Parallel()

		var nilBase64 encoded.Base64

		text, err := nilBase64.MarshalText()
		assert.NoError(t, err)
		assert.Equal(t, "", string(text))
		assert.Equal(t, "", nilBase64.String())
	})

	t.Run("lenient trailing bits", func(t *testing.T) {
		t.Parallel()

		var value encoded.Base64
		assert.NoError(t, value.UnmarshalText([]byte("AB==")))
		assert.Equal(t, encoded.Base64{0}, value)
	})

	t.Run("copy on decode", func(t *testing.T) {
		t.Parallel()

		input := []byte("aGVsbG8=")

		var value encoded.Base64
		assert.NoError(t, value.UnmarshalText(input))

		input[0] = 'X'

		assert.Equal(t, encoded.Base64("hello"), value)
	})

	t.Run("receiver unchanged after failure", func(t *testing.T) {
		t.Parallel()

		value := encoded.Base64("keep")

		err := value.UnmarshalText([]byte("a$"))

		assert.Error(t, err)
		assert.Equal(t, `invalid base64 value "a$"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "illegal base64 data at input byte 1", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorCause(t, err, base64.CorruptInputError(1))
		assert.Equal(t, encoded.Base64("keep"), value)
	})

	t.Run("invalid inputs", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name    string
			input   string
			message string
			note    string
			cause   error
		}{
			{
				name:    "invalid character",
				input:   "a$",
				message: `invalid base64 value "a$"`,
				note:    "illegal base64 data at input byte 1",
				cause:   base64.CorruptInputError(1),
			},
			{
				name:    "mixed alphabets",
				input:   "a-_+",
				message: `invalid base64 value "a-_+"`,
				note:    "illegal base64 data at input byte 3",
				cause:   base64.CorruptInputError(3),
			},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				var value encoded.Base64

				err := value.UnmarshalText([]byte(testCase.input))

				assert.Error(t, err)
				assert.Equal(t, testCase.message, err.Error())
				assert.Equal(t, testCase.note, errlines.Note(err))
				assertx.ErrorCause(t, err, testCase.cause)
			})
		}
	})

	t.Run("help", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "Base64-encoded bytes (standard or URL-safe)", encoded.Base64(nil).Help())
	})
}
