//go:build linux

package signals_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/signals"
)

func TestMax_Linux(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 64, signals.Max())
}
