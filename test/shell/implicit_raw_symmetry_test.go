//go:build shelltest

package shell_test

import (
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"
)

// The implicit raw-fallback tests pin that a flag declared only by an implicit
// leaf selects that leaf's RawArgs predictor exactly like the explicit
// "rawtool run" form: a dash word offers the forwarded candidates next to the
// flags, and an unknown flag switches completion into raw mode. Every shell's
// SimulatedBuffer is produced by the harness (checked against real shells by
// TestPtyAgreesWithHarness). The fish, powershell, elvish, and nushell
// subtests pin parity with the explicit form.

func TestBash_ImplicitRawFallback(t *testing.T) {
	t.Parallel()

	workspace := setupRawtool(t)

	t.Run("flag_selected_leaf_offers_forwarded_dash_candidates", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunBashCompletion(t, "rawtool", "rawtool -n -")

		assert.Equal(t, []string{"--help", "--script-watch"}, result.Items)
		assert.Equal(t, "rawtool -n --", result.SimulatedBuffer)
	})

	t.Run("unknown_flag_enters_raw_mode", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunBashCompletion(t, "rawtool", "rawtool -n --unknown-flag -")

		assert.Equal(t, []string{"--script-watch"}, result.Items)
		assert.Equal(t, "rawtool -n --unknown-flag --script-watch ", result.SimulatedBuffer)
	})
}

func TestZsh_ImplicitRawFallback(t *testing.T) {
	t.Parallel()

	workspace := setupRawtool(t)

	t.Run("flag_selected_leaf_offers_forwarded_dash_candidates", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "rawtool", "rawtool -n -")

		assert.True(t, result.HasItem("--script-watch"))
		assert.True(t, result.HasItem("--help"))
		assert.Equal(t, "rawtool -n --", result.SimulatedBuffer)
	})

	t.Run("unknown_flag_enters_raw_mode", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "rawtool", "rawtool -n --unknown-flag -")

		assert.True(t, result.HasItem("--script-watch"))
		assert.False(t, result.HasItem("--help"))
		assert.Equal(t, "rawtool -n --unknown-flag --script-watch ", result.SimulatedBuffer)
	})
}

func TestFish_ImplicitRawFallback(t *testing.T) {
	t.Parallel()

	workspace := setupRawtool(t)

	t.Run("flag_selected_leaf_offers_forwarded_dash_candidates", func(t *testing.T) {
		t.Parallel()

		explicit := workspace.RunFishCompletion(t, "rawtool", "rawtool run -n -")
		result := workspace.RunFishCompletion(t, "rawtool", "rawtool -n -")

		assert.True(t, result.HasItem("--script-watch"))
		assert.True(t, result.HasItem("--help"))
		assert.Equal(t, implicitFormBuffer(explicit.SimulatedBuffer), result.SimulatedBuffer)
	})

	t.Run("unknown_flag_enters_raw_mode", func(t *testing.T) {
		t.Parallel()

		explicit := workspace.RunFishCompletion(t, "rawtool", "rawtool run -n --unknown-flag -")
		result := workspace.RunFishCompletion(t, "rawtool", "rawtool -n --unknown-flag -")

		assert.True(t, result.HasItem("--script-watch"))
		assert.False(t, result.HasItem("--help"))
		assert.Equal(t, implicitFormBuffer(explicit.SimulatedBuffer), result.SimulatedBuffer)
	})
}

func TestPowerShell_ImplicitRawFallback(t *testing.T) {
	t.Parallel()

	workspace := setupRawtool(t)

	t.Run("flag_selected_leaf_offers_forwarded_dash_candidates", func(t *testing.T) {
		t.Parallel()

		explicit := workspace.RunPowerShellCompletion(t, "rawtool", "rawtool run -n -")
		result := workspace.RunPowerShellCompletion(t, "rawtool", "rawtool -n -")

		assert.True(t, result.HasItem("--script-watch"))
		assert.True(t, result.HasItem("--help"))
		assert.Equal(t, implicitFormBuffer(explicit.SimulatedBuffer), result.SimulatedBuffer)
	})

	t.Run("unknown_flag_enters_raw_mode", func(t *testing.T) {
		t.Parallel()

		explicit := workspace.RunPowerShellCompletion(t, "rawtool", "rawtool run -n --unknown-flag -")
		result := workspace.RunPowerShellCompletion(t, "rawtool", "rawtool -n --unknown-flag -")

		assert.True(t, result.HasItem("--script-watch"))
		assert.False(t, result.HasItem("--help"))
		assert.Equal(t, implicitFormBuffer(explicit.SimulatedBuffer), result.SimulatedBuffer)
	})
}

func TestElvish_ImplicitRawFallback(t *testing.T) {
	t.Parallel()

	workspace := setupRawtool(t)

	t.Run("flag_selected_leaf_offers_forwarded_dash_candidates", func(t *testing.T) {
		t.Parallel()

		explicit := workspace.RunElvishCompletion(t, "rawtool", "rawtool run -n -")
		result := workspace.RunElvishCompletion(t, "rawtool", "rawtool -n -")

		assert.True(t, result.HasItem("--script-watch"))
		assert.True(t, result.HasItem("--help"))
		assert.Equal(t, implicitFormBuffer(explicit.SimulatedBuffer), result.SimulatedBuffer)
	})

	t.Run("unknown_flag_enters_raw_mode", func(t *testing.T) {
		t.Parallel()

		explicit := workspace.RunElvishCompletion(t, "rawtool", "rawtool run -n --unknown-flag -")
		result := workspace.RunElvishCompletion(t, "rawtool", "rawtool -n --unknown-flag -")

		assert.True(t, result.HasItem("--script-watch"))
		assert.False(t, result.HasItem("--help"))
		assert.Equal(t, implicitFormBuffer(explicit.SimulatedBuffer), result.SimulatedBuffer)
	})
}

func TestNushell_ImplicitRawFallback(t *testing.T) {
	t.Parallel()

	workspace := setupRawtool(t)

	t.Run("flag_selected_leaf_offers_forwarded_dash_candidates", func(t *testing.T) {
		t.Parallel()

		explicit := workspace.RunNushellCompletion(t, "rawtool", "rawtool run -n -")
		result := workspace.RunNushellCompletion(t, "rawtool", "rawtool -n -")

		assert.True(t, result.HasItem("--script-watch"))
		assert.True(t, result.HasItem("--help"))
		assert.Equal(t, implicitFormBuffer(explicit.SimulatedBuffer), result.SimulatedBuffer)
	})

	t.Run("unknown_flag_enters_raw_mode", func(t *testing.T) {
		t.Parallel()

		explicit := workspace.RunNushellCompletion(t, "rawtool", "rawtool run -n --unknown-flag -")
		result := workspace.RunNushellCompletion(t, "rawtool", "rawtool -n --unknown-flag -")

		assert.True(t, result.HasItem("--script-watch"))
		assert.False(t, result.HasItem("--help"))
		assert.Equal(t, implicitFormBuffer(explicit.SimulatedBuffer), result.SimulatedBuffer)
	})
}

// implicitFormBuffer rewrites a buffer completed for the explicit
// "rawtool run" form into the buffer the implicit form must produce.
func implicitFormBuffer(explicitBuffer string) string {
	return strings.Replace(explicitBuffer, "rawtool run ", "rawtool ", 1)
}
