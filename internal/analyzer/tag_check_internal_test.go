package analyzer

import (
	"go/types"
	"strconv"
	"testing"

	"github.com/alecthomas/assert/v2"
	"golang.org/x/tools/go/analysis"

	"github.com/conga-sh/conga/internal/assertx"
)

func TestBasicBits(t *testing.T) {
	t.Parallel()

	t.Run("uses pass.TypesSizes for target architecture", func(t *testing.T) {
		t.Parallel()

		sizes := types.SizesFor("gc", "386")
		assertx.NotNil(t, sizes)

		checkWalker := &walker{pass: &analysis.Pass{TypesSizes: sizes}}

		assert.Equal(t, 32, checkWalker.basicBits(types.Typ[types.Int]))
	})

	t.Run("falls back to host width when TypesSizes is nil", func(t *testing.T) {
		t.Parallel()

		checkWalker := &walker{pass: &analysis.Pass{}}

		assert.Equal(t, strconv.IntSize, checkWalker.basicBits(types.Typ[types.Int]))
		assert.Equal(t, 8, checkWalker.basicBits(types.Typ[types.Int8]))
	})
}

func TestFeatureField(t *testing.T) {
	t.Parallel()

	t.Run("computes bit size when sizes is provided", func(t *testing.T) {
		t.Parallel()

		sizes := types.SizesFor("gc", "amd64")
		assertx.NotNil(t, sizes)

		field, ok := featureField(types.Typ[types.Int8], sizes)

		assert.True(t, ok)
		assert.True(t, field.IsInt)
		assert.False(t, field.IsUnsigned)
		assert.Equal(t, 8, field.BitSize)
	})

	t.Run("leaves bit size zero when sizes is nil", func(t *testing.T) {
		t.Parallel()

		field, ok := featureField(types.Typ[types.Int8], nil)

		assert.True(t, ok)
		assert.True(t, field.IsInt)
		assert.Zero(t, field.BitSize)
	})
}
