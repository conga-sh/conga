//go:build darwin || freebsd || openbsd || netbsd || dragonfly

package signals_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/signals"
)

func TestMax_BSD(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 31, signals.Max())
}
