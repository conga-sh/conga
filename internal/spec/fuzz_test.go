package spec_test

import (
	"strconv"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/spec"
)

// FuzzParseRangeSpec writes numeric bounds as lo..hi, lo.., ..hi and lo, and
// checks that the parsed range gives the same bounds back.
func FuzzParseRangeSpec(f *testing.F) {
	const (
		hexadecimal  = 1 << 0 // write bounds that are not negative in hex
		spaced       = 1 << 1 // put spaces around the ".."
		noLowerBound = 1 << 2 // write ..hi
		noUpperBound = 1 << 3 // write lo.., ignored with noLowerBound
	)

	f.Add(int64(1), int64(5), uint8(0))
	f.Add(int64(-5), int64(-1), uint8(hexadecimal|spaced|noLowerBound))
	f.Add(int64(-1<<63), int64(1<<63-1), uint8(noUpperBound|hexadecimal))
	f.Add(int64(16), int64(255), uint8(hexadecimal|spaced))

	f.Fuzz(func(t *testing.T, lower, upper int64, style uint8) {
		write := func(value int64) string {
			if style&hexadecimal != 0 && value >= 0 {
				return "0x" + strconv.FormatInt(value, 16)
			}

			return strconv.FormatInt(value, 10)
		}

		lowerText, upperText := write(lower), write(upper)
		hasMin := style&noLowerBound == 0
		hasMax := style&noUpperBound == 0 || !hasMin

		tag := ".."
		if style&spaced != 0 {
			tag = " .. "
		}

		if hasMin {
			tag = lowerText + tag
		}

		if hasMax {
			tag += upperText
		}

		bounds, err := spec.ParseRangeSpec(tag)

		assert.NoError(t, err, "%q", tag)
		assert.Equal(t, hasMin, bounds.HasMin, "%q", tag)
		assert.Equal(t, hasMax, bounds.HasMax, "%q", tag)
		assert.False(t, bounds.Exact, "%q", tag)

		parse := spec.IntegerBoundParser(64)

		if hasMin {
			parsed, err := parse(bounds.MinStr)
			assert.NoError(t, err, "%q", tag)
			assert.Equal(t, spec.SignedBound(lower), parsed, "%q", tag)
		}

		if hasMax {
			parsed, err := parse(bounds.MaxStr)
			assert.NoError(t, err, "%q", tag)
			assert.Equal(t, spec.SignedBound(upper), parsed, "%q", tag)
		}

		exact, err := spec.ParseRangeSpec(lowerText)

		assert.NoError(t, err, "%q", lowerText)
		assert.True(t, exact.Exact, "%q", lowerText)
		assert.Equal(t, lowerText, exact.MinStr)
		assert.Equal(t, lowerText, exact.MaxStr)
	})
}
