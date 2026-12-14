//go:build shelltest

package shell_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"
)

// TestLeafFlagBeforeLeafNameSymmetry pins that a leaf flag typed before the
// leaf's name counts as given in every shell, exactly as the run binds it:
// `shell-completion --env=production deploy -` offers deploy's remaining
// flags and not --env again.
func TestLeafFlagBeforeLeafNameSymmetry(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	for _, shellName := range []string{"bash", "zsh", "fish", "powershell", "elvish", "nushell"} {
		t.Run(shellName, func(t *testing.T) {
			t.Parallel()

			has := runShellCompletion(t, workspace, shellName, "shell-completion --env=production deploy -")

			assert.True(t, has("--region"), "deploy's flags are offered")
			assert.True(t, has("--cluster"), "deploy's flags are offered")
			assert.False(t, has("--env"), "--env was given before the leaf name")
			assert.False(t, has("-e"), "-e was given before the leaf name")
		})
	}

	t.Run("bash/buffer", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunBashCompletion(t, "shell-completion", "shell-completion --env=production deploy -")

		assert.Equal(t, "shell-completion --env=production deploy -", result.BufferTab1)
		assert.Equal(t, "", result.StdoutLeak)
	})

	t.Run("zsh/buffer", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion --env=production deploy -")

		assert.Equal(t, "shell-completion --env=production deploy -", result.BufferTab1)
	})
}
