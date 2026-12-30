package levenshtein_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/levenshtein"
)

// FuzzDistance checks that Distance is a metric over the runes of its texts:
// symmetric, zero only for texts with equal runes (every invalid byte reads as
// U+FFFD), and bound by the triangle inequality. It also checks that a common
// non-ASCII suffix leaves the distance unchanged, which compares the byte path
// used for ASCII texts with the rune path.
func FuzzDistance(f *testing.F) {
	// The last seeds sit on both sides of the 32-byte stack buffer.
	f.Add("kitten", "sitting", "mitten")
	f.Add("", "a", "é")
	f.Add("\xff", "\xfe", "�")
	f.Add("abcdefghijklmnopqrstuvwxyzabcde", "abcdefghijklmnopqrstuvwxyzabcd", "a")
	f.Add("abcdefghijklmnopqrstuvwxyzabcdef", "abcdefghijklmnopqrstuvwxyzabcde", "a")
	f.Add("abcdefghijklmnopqrstuvwxyzabcdefg", "abcdefghijklmnopqrstuvwxyzabcdef", "a")
	f.Add("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaab", "b")

	f.Fuzz(func(t *testing.T, source, target, middle string) {
		// The distance is quadratic in the lengths.
		if len(source) > 200 || len(target) > 200 || len(middle) > 200 {
			t.Skip()
		}

		distance := levenshtein.Distance(source, target)

		assert.Equal(t, distance, levenshtein.Distance(target, source))
		assert.Equal(t, 0, levenshtein.Distance(source, source))
		sameRunes := string([]rune(source)) == string([]rune(target))
		assert.Equal(t, sameRunes, distance == 0)

		throughMiddle := levenshtein.Distance(source, middle) + levenshtein.Distance(middle, target)
		assert.True(t, distance <= throughMiddle, "%q %q: %d, through %q %d", source, target, distance, middle, throughMiddle)

		assert.Equal(t, distance, levenshtein.Distance(source+"é", target+"é"), "%q %q with a common suffix", source, target)
	})
}
