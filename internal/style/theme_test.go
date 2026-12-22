package style_test

import (
	"strconv"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/style"
)

func TestThemePaletteDefaults(t *testing.T) {
	t.Parallel()

	assert.Equal(t, style.Default, style.Theme.Value)
	assert.Equal(t, style.Dim, style.Theme.Description)
	assert.Equal(t, "bold red", style.Theme.Error)
	assert.Equal(t, style.Dim, style.Theme.Usage)

	assert.Equal(t, style.Blue, style.Theme.Highlights[0])
	assert.Equal(t, style.Yellow, style.Theme.Highlights[1])
	assert.Equal(t, style.Magenta, style.Theme.Highlights[2])
	assert.Equal(t, style.Cyan, style.Theme.Highlights[3])
	assert.Equal(t, style.Green, style.Theme.Highlights[4])
	assert.Equal(t, "dim blue", style.Theme.Highlights[5])
	assert.Equal(t, "dim yellow", style.Theme.Highlights[6])
	assert.Equal(t, "dim magenta", style.Theme.Highlights[7])
	assert.Equal(t, "dim cyan", style.Theme.Highlights[8])
	assert.Equal(t, "dim green", style.Theme.Highlights[9])
	assert.Equal(t, style.Bold, style.Theme.Highlights[10])
	assert.Equal(t, "dim bold", style.Theme.Highlights[11])

	assert.Equal(t, style.Blue, style.Theme.FlagArg)
	assert.Equal(t, style.Magenta, style.Theme.FlagMultiArg)
	assert.Equal(t, style.Default, style.Theme.FlagNoArg)
	assert.Equal(t, style.Yellow, style.Theme.FlagOptArg)
}

func TestThemeHighlightLevels(t *testing.T) {
	t.Parallel()

	palette := style.Palette{
		Highlights: [12]string{
			"h0", "h1", "h2", "h3", "h4", "h5",
			"h6", "h7", "h8", "h9", "h10", "h11",
		},
	}

	for level := range 12 {
		t.Run(strconv.Itoa(level), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, "h"+strconv.Itoa(level), palette.Highlight(level))
		})
	}
}

func TestThemeHighlightOutOfRange(t *testing.T) {
	t.Parallel()

	tests := []int{-1, 12, 99}

	for _, level := range tests {
		t.Run(strconv.Itoa(level), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, style.Default, style.Theme.Highlight(level))
		})
	}
}
