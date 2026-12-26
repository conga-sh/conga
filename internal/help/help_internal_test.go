package help

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/internal/termwidth"
)

func TestFormatRangeHint(t *testing.T) {
	t.Parallel()

	t.Run("nil range returns empty string", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "", formatRangeHint(nil, ""))
	})

	t.Run("exact range without prefix", func(t *testing.T) {
		t.Parallel()

		r := &spec.Range{Exact: true, MinStr: "5"}
		assert.Equal(t, "[5]", formatRangeHint(r, ""))
	})

	t.Run("exact range with prefix", func(t *testing.T) {
		t.Parallel()

		r := &spec.Range{Exact: true, MinStr: "5"}
		assert.Equal(t, "[len: 5]", formatRangeHint(r, "len: "))
	})

	t.Run("bounded range with min and max", func(t *testing.T) {
		t.Parallel()

		r := &spec.Range{HasMin: true, HasMax: true, MinStr: "1", MaxStr: "10"}
		assert.Equal(t, "[1..10]", formatRangeHint(r, ""))
	})

	t.Run("unbounded max with min only", func(t *testing.T) {
		t.Parallel()

		r := &spec.Range{HasMin: true, MinStr: "1"}
		assert.Equal(t, "[>= 1]", formatRangeHint(r, ""))
	})

	t.Run("unbounded min with max only", func(t *testing.T) {
		t.Parallel()

		r := &spec.Range{HasMax: true, MaxStr: "10"}
		assert.Equal(t, "[<= 10]", formatRangeHint(r, ""))
	})
}

func TestFormatConstraintHints(t *testing.T) {
	t.Parallel()

	t.Run("all ranges populated", func(t *testing.T) {
		t.Parallel()

		valueRange := &spec.Range{HasMin: true, HasMax: true, MinStr: "1", MaxStr: "10"}
		lengthRange := &spec.Range{Exact: true, MinStr: "5"}
		itemsRange := &spec.Range{HasMin: true, MinStr: "2"}

		hint := formatConstraintHints(valueRange, lengthRange, itemsRange, hintSuppression{})
		assert.Equal(t, "[1..10] [len: 5] [items: >= 2]", hint)
	})

	t.Run("nil ranges return empty", func(t *testing.T) {
		t.Parallel()

		hint := formatConstraintHints(nil, nil, nil, hintSuppression{})
		assert.Equal(t, "", hint)
	})

	t.Run("referenced ranges are suppressed individually", func(t *testing.T) {
		t.Parallel()

		valueRange := &spec.Range{HasMin: true, HasMax: true, MinStr: "1", MaxStr: "10"}
		lengthRange := &spec.Range{Exact: true, MinStr: "5"}

		hint := formatConstraintHints(valueRange, lengthRange, nil, hintSuppression{rangeRef: true})
		assert.Equal(t, "[len: 5]", hint)
	})

	t.Run("referenced len range is suppressed", func(t *testing.T) {
		t.Parallel()

		lengthRange := &spec.Range{HasMin: true, MinStr: "2"}

		hint := formatConstraintHints(nil, lengthRange, nil, hintSuppression{lenRef: true})
		assert.Equal(t, "", hint)
	})
}

// TestWithBuiltinShort pins the rule that the configured built-in rune only
// adorns engine-built-in rows: the binder registers it on the injected --help
// and --version flags alone, so a user-declared shadow advertising the same
// rune would promise a short the parser rejects.
func TestWithBuiltinShort(t *testing.T) {
	t.Parallel()

	t.Run("shared built-in help row receives the rune", func(t *testing.T) {
		t.Parallel()

		applied := withBuiltinShort(spec.BuiltinHelpFlag, 'h')

		assert.Equal(t, 'h', applied.Short)
		assert.Equal(t, rune(0), spec.BuiltinHelpFlag.Short)
	})

	t.Run("shared built-in version row receives the rune", func(t *testing.T) {
		t.Parallel()

		applied := withBuiltinShort(spec.BuiltinVersionFlag, 'V')

		assert.Equal(t, 'V', applied.Short)
		assert.Equal(t, rune(0), spec.BuiltinVersionFlag.Short)
	})

	t.Run("user-declared shadow keeps no short", func(t *testing.T) {
		t.Parallel()

		shadow := &spec.Flag{Name: "help", IsBool: true}

		applied := withBuiltinShort(shadow, 'h')

		assertx.Same(t, shadow, applied)
		assert.Equal(t, rune(0), applied.Short)
	})

	t.Run("engine-owned non-builtin shadow keeps no short", func(t *testing.T) {
		t.Parallel()

		shadow := &spec.Flag{Name: "help", IsMap: true, EngineOwned: true}

		applied := withBuiltinShort(shadow, 'h')

		assertx.Same(t, shadow, applied)
		assert.Equal(t, rune(0), applied.Short)
	})

	t.Run("flag with its own short keeps it", func(t *testing.T) {
		t.Parallel()

		applied := withBuiltinShort(&spec.Flag{Name: "help", IsBool: true, Short: 'x'}, 'h')

		assert.Equal(t, 'x', applied.Short)
	})

	t.Run("zero configured rune is a no-op", func(t *testing.T) {
		t.Parallel()

		applied := withBuiltinShort(spec.BuiltinHelpFlag, 0)

		assertx.Same(t, spec.BuiltinHelpFlag, applied)
		assert.Equal(t, rune(0), applied.Short)
	})
}

// TestFormatFlags_BuiltinShortRows asserts the rendered rows: the completion
// command's shared --help row carries the configured rune, while a
// user-declared help shadow renders long-only so the screen matches the parser.
func TestFormatFlags_BuiltinShortRows(t *testing.T) {
	t.Parallel()

	t.Run("shared built-in help row renders the configured short", func(t *testing.T) {
		t.Parallel()

		rendered := formatFlags([]*spec.Flag{spec.BuiltinHelpFlag}, false, false, false, false, nil, 'h', 0, termwidth.Default)

		assert.Contains(t, rendered, "-h, --help")
	})

	t.Run("user-declared help shadow renders long-only", func(t *testing.T) {
		t.Parallel()

		rendered := formatFlags([]*spec.Flag{{Name: "help", IsBool: true, Help: "Custom help"}}, false, false, false, false, nil, 'h', 0, termwidth.Default)

		assert.Contains(t, rendered, "--help")
		assert.Contains(t, rendered, "Custom help")
		assert.NotContains(t, rendered, "-h, --help")
	})
}

func TestCellWidth(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		text     string
		expected int
	}{
		{name: "ascii", text: "abc", expected: 3},
		{name: "wide CJK", text: "界面", expected: 4},
		{name: "fullwidth", text: "Ａ", expected: 2},
		{name: "combining mark", text: "e\u0301", expected: 1},
		{name: "combining mark upper bound", text: "e\u036f", expected: 1},
		{name: "format control", text: "\u200b", expected: 0},
		{name: "wide rune lower bound", text: "\u1100", expected: 2},
		{name: "wide rune upper bound", text: "\uff60", expected: 2},
		{name: "emoji", text: "😀", expected: 2},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.expected, cellWidth(testCase.text))
		})
	}
}

func TestWrapLine(t *testing.T) {
	t.Parallel()

	t.Run("reversed brackets fall back to words", func(t *testing.T) {
		t.Parallel()

		lines := wrapLine("] one two three [", 10)

		assert.Equal(t, []string{"] one two", "three ["}, lines)
	})

	t.Run("wide runes count as two cells", func(t *testing.T) {
		t.Parallel()

		line := "界 面 文 字 漢 語 日 本 中 華"
		lines := wrapLine(line, 20)

		assertx.Len(t, lines, 2)
		assert.Equal(t, line, strings.Join(lines, " "))

		for _, wrapped := range lines {
			assertx.LessOrEqual(t, cellWidth(wrapped), 20)
		}
	})

	t.Run("line at exact width preserves internal spaces", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, []string{"ab  cd"}, wrapLine("ab  cd", 6))
	})
}

func TestWrapCell(t *testing.T) {
	t.Parallel()

	t.Run("preserves explicit line breaks and blank lines", func(t *testing.T) {
		t.Parallel()

		lines := wrapCell("First line.\n\nSecond paragraph that is long enough to wrap.", 20)

		assert.Equal(t, []string{"First line.", "", "Second paragraph", "that is long enough", "to wrap."}, lines)
	})

	t.Run("preserves a leading blank line", func(t *testing.T) {
		t.Parallel()

		lines := wrapCell("\nFirst line.", 20)

		assert.Equal(t, []string{"", "First line."}, lines)
	})
}

// TestFormatExamples_StripsCommonWhitespacePrefix pins the exact-prefix rule:
// a block mixing tabs and spaces only loses the prefix every line shares, so
// relative indentation survives instead of being truncated by a byte count.
func TestFormatExamples_StripsCommonWhitespacePrefix(t *testing.T) {
	t.Parallel()

	t.Run("shared mixed prefix", func(t *testing.T) {
		t.Parallel()

		formatted := formatExamples("\t  tab-indented\n\t    nested")

		assert.Equal(t, "\nExamples:\n  tab-indented\n    nested\n", formatted)
	})

	t.Run("disjoint indentation characters are kept", func(t *testing.T) {
		t.Parallel()

		formatted := formatExamples("\tfoo\n  bar")

		assert.Equal(t, "\nExamples:\n  \tfoo\n    bar\n", formatted)
	})
}

func TestTypeHelpFor_DurationUnwrapping(t *testing.T) {
	t.Parallel()

	t.Run("pointer to duration unwraps", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "Duration (e.g., 300ms, 2m45s, 1h)", typeHelpFor(reflect.TypeFor[*time.Duration](), spec.FieldTags{}))
	})

	t.Run("slice of duration unwraps", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "Duration (e.g., 300ms, 2m45s, 1h)", typeHelpFor(reflect.TypeFor[[]time.Duration](), spec.FieldTags{}))
	})

	t.Run("map with duration values does not unwrap", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "", typeHelpFor(reflect.TypeFor[map[string]time.Duration](), spec.FieldTags{}))
	})
}
