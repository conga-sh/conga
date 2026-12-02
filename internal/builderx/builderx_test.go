package builderx_test

import (
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/builderx"
)

func TestWriteStrings(t *testing.T) {
	t.Parallel()

	t.Run("no parts", func(t *testing.T) {
		t.Parallel()

		var builder strings.Builder

		builderx.WriteStrings(&builder)

		assert.Equal(t, "", builder.String())
	})

	t.Run("one part", func(t *testing.T) {
		t.Parallel()

		var builder strings.Builder

		builderx.WriteStrings(&builder, "only")

		assert.Equal(t, "only", builder.String())
	})

	t.Run("multiple parts with empty strings", func(t *testing.T) {
		t.Parallel()

		var builder strings.Builder
		builder.WriteString("prefix:")

		builderx.WriteStrings(&builder, "", "alpha", "", "-", "beta", "")

		assert.Equal(t, "prefix:alpha-beta", builder.String())
	})
}
