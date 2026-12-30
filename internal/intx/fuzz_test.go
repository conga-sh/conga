package intx_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/intx"
)

// FuzzParseInt checks that ParseInt and ParseUint accept, reject and read a
// literal as strconv does in base 0, except that they reject "_" separators and
// decimal literals with a leading zero. A range error means the literal is well
// formed.
func FuzzParseInt(f *testing.F) {
	bitSizes := []uint8{0, 8, 16, 32, 64}
	literals := []string{
		"0", "-0", "+5", "255", "0x1F", "0b2", "+0o7", "0x-1", "08", "0755", "-0755", "1_000", "0x_1",
		"9223372036854775808", "-0x8000000000000000",
		// These overflow before the character that makes them malformed.
		"270A", "300x",
	}

	for _, literal := range literals {
		for index := range bitSizes {
			f.Add(literal, uint8(index))
		}
	}

	f.Fuzz(func(t *testing.T, raw string, sizeIndex uint8) {
		bitSize := int(bitSizes[int(sizeIndex)%len(bitSizes)])

		unsigned := raw
		if raw != "" && (raw[0] == '+' || raw[0] == '-') {
			unsigned = raw[1:]
		}

		leadingZero := len(unsigned) > 1 && unsigned[0] == '0' && strings.Trim(unsigned, "0123456789") == ""
		separator := strings.Contains(raw, "_")

		signedValue, signedErr := intx.ParseInt(raw, bitSize)
		wantSigned, wantSignedErr := strconv.ParseInt(raw, 0, bitSize)

		switch {
		case leadingZero || separator:
			assert.Error(t, signedErr, "%q/%d", raw, bitSize)
		case wantSignedErr != nil:
			assert.Error(t, signedErr, "%q/%d", raw, bitSize)
		default:
			assert.NoError(t, signedErr, "%q/%d", raw, bitSize)
			assert.Equal(t, wantSigned, signedValue, "%q/%d", raw, bitSize)
		}

		wellFormed := signedErr == nil || errors.Is(signedErr, strconv.ErrRange)
		assert.Equal(t, wellFormed, intx.IsSignedLiteral(raw), "%q/%d: %v", raw, bitSize, signedErr)

		unsignedValue, unsignedErr := intx.ParseUint(raw, bitSize)
		wantUnsigned, wantUnsignedErr := strconv.ParseUint(raw, 0, bitSize)

		switch {
		case leadingZero || separator:
			assert.Error(t, unsignedErr, "%q/%d", raw, bitSize)
		case wantUnsignedErr != nil:
			assert.Error(t, unsignedErr, "%q/%d", raw, bitSize)
		default:
			assert.NoError(t, unsignedErr, "%q/%d", raw, bitSize)
			assert.Equal(t, wantUnsigned, unsignedValue, "%q/%d", raw, bitSize)
		}

		if errors.Is(unsignedErr, strconv.ErrRange) {
			assert.True(t, intx.IsSignedLiteral(raw), "range error for %q/%d", raw, bitSize)
		}
	})
}
