//go:build shelltest

package shell_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/completion/bash"
	"github.com/conga-sh/conga/internal/completion/elvish"
	"github.com/conga-sh/conga/internal/completion/fish"
	"github.com/conga-sh/conga/internal/completion/nushell"
	"github.com/conga-sh/conga/internal/completion/powershell"
	"github.com/conga-sh/conga/internal/completion/zsh"
	"github.com/conga-sh/conga/test/shell"
)

// snippetParseNames is the shared hostile command-name corpus for the
// per-shell snippet parse checks: every generated registration script must
// parse in its host shell, which the raw-name identifiers and unquoted
// targets previously violated (function names with spaces, bare `;`
// payloads).
var snippetParseNames = []string{"myapp", "my app", "app.exe", "./app", "app-1", "app;payload", `app"quote`, "café"} //nolint:gochecknoglobals // Shared hostile-name corpus for per-shell parse checks.

func writePayloadTrap(t *testing.T) (string, string) {
	t.Helper()

	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	assert.NoError(t, os.MkdirAll(binDir, 0o700))

	markerPath := filepath.Join(dir, "payload-ran")
	script := fmt.Sprintf("#!/bin/sh\ntouch %q\n", markerPath)
	assert.NoError(t, os.WriteFile(filepath.Join(binDir, "payload"), []byte(script), 0o700))

	return binDir, markerPath
}

func payloadEnv(binDir string) []string {
	return append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func assertPayloadDidNotRun(t *testing.T, markerPath string) {
	t.Helper()

	_, err := os.Stat(markerPath)
	assert.True(t, os.IsNotExist(err), "injected payload command must not run when loading the snippet")
}

func writeSnippetFile(t *testing.T, dir, fileName, content string) string {
	t.Helper()

	path := filepath.Join(dir, fileName)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("failed to write snippet file: %v", err)
	}

	return path
}

func TestBash_SnippetParses(t *testing.T) {
	t.Parallel()

	bashPath := shell.LookupShell(t, "bash")

	for _, name := range snippetParseNames {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			snippetPath := writeSnippetFile(t, t.TempDir(), "snippet.bash", bash.Snippet(name, nil, ""))

			out, err := exec.CommandContext(t.Context(), bashPath, "--noprofile", "--norc", "-n", snippetPath).CombinedOutput()

			assert.NoError(t, err, "bash -n must parse the generated snippet:\n%s", out)
		})
	}

	t.Run("aliases form", func(t *testing.T) {
		t.Parallel()

		snippetPath := writeSnippetFile(t, t.TempDir(), "snippet.bash", bash.Snippet("my app", []string{"ma"}, ""))

		out, err := exec.CommandContext(t.Context(), bashPath, "--noprofile", "--norc", "-n", snippetPath).CombinedOutput()

		assert.NoError(t, err, "bash -n must parse the generated snippet:\n%s", out)
	})

	t.Run("semicolon name does not execute payload", func(t *testing.T) {
		t.Parallel()

		binDir, markerPath := writePayloadTrap(t)
		snippetPath := writeSnippetFile(t, t.TempDir(), "snippet.bash", bash.Snippet("app;payload", nil, ""))

		cmd := exec.CommandContext(t.Context(), bashPath, "--noprofile", "--norc", "-c", fmt.Sprintf("source %q && complete -p -- 'app;payload'", snippetPath))
		cmd.Env = payloadEnv(binDir)
		out, err := cmd.CombinedOutput()

		assert.NoError(t, err, "bash must load and register app;payload:\n%s", out)
		assertPayloadDidNotRun(t, markerPath)
		assert.Equal(t, "complete -o noquote -F _app_payload_completion 'app;payload'", strings.TrimSpace(string(out)))
	})
}

func TestZsh_SnippetParses(t *testing.T) {
	t.Parallel()

	zshPath := shell.LookupShell(t, "zsh")

	for _, name := range snippetParseNames {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			snippetPath := writeSnippetFile(t, t.TempDir(), "snippet.zsh", zsh.Snippet(name, nil, "TEST_"))

			out, err := exec.CommandContext(t.Context(), zshPath, "-f", "-d", "-n", snippetPath).CombinedOutput()

			assert.NoError(t, err, "zsh -n must parse the generated snippet:\n%s", out)
		})
	}

	t.Run("aliases form", func(t *testing.T) {
		t.Parallel()

		snippetPath := writeSnippetFile(t, t.TempDir(), "snippet.zsh", zsh.Snippet("my app", []string{"ma"}, "TEST_"))

		out, err := exec.CommandContext(t.Context(), zshPath, "-f", "-d", "-n", snippetPath).CombinedOutput()

		assert.NoError(t, err, "zsh -n must parse the generated snippet:\n%s", out)
	})

	t.Run("semicolon name does not execute payload", func(t *testing.T) {
		t.Parallel()

		binDir, markerPath := writePayloadTrap(t)
		snippetPath := writeSnippetFile(t, t.TempDir(), "snippet.zsh", zsh.Snippet("app;payload", nil, "TEST_"))

		script := fmt.Sprintf("autoload -Uz compinit; compinit -u -D; source %q; print -r -- \"${_comps[app;payload]}\"", snippetPath)
		cmd := exec.CommandContext(t.Context(), zshPath, "-f", "-d", "-c", script)
		cmd.Env = payloadEnv(binDir)
		out, err := cmd.CombinedOutput()

		assert.NoError(t, err, "zsh must load and register app;payload:\n%s", out)
		assertPayloadDidNotRun(t, markerPath)
		assert.Equal(t, "_app_payload_completion", strings.TrimSpace(string(out)))
	})
}

func TestFish_SnippetParses(t *testing.T) {
	t.Parallel()

	fishPath := shell.LookupShell(t, "fish")

	for _, name := range snippetParseNames {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			snippetPath := writeSnippetFile(t, t.TempDir(), "snippet.fish", fish.Snippet(name, nil, ""))

			out, err := exec.CommandContext(t.Context(), fishPath, "--no-execute", snippetPath).CombinedOutput()

			assert.NoError(t, err, "fish --no-execute must parse the generated snippet:\n%s", out)
		})
	}

	t.Run("semicolon name does not execute payload", func(t *testing.T) {
		t.Parallel()

		binDir, markerPath := writePayloadTrap(t)
		snippetPath := writeSnippetFile(t, t.TempDir(), "snippet.fish", fish.Snippet("app;payload", nil, ""))

		script := fmt.Sprintf("source %q; and complete -c 'app;payload'", snippetPath)
		cmd := exec.CommandContext(t.Context(), fishPath, "--no-config", "-c", script)
		cmd.Env = payloadEnv(binDir)
		out, err := cmd.CombinedOutput()

		assert.NoError(t, err, "fish must load and register app;payload:\n%s", out)
		assertPayloadDidNotRun(t, markerPath)
		assert.Contains(t, string(out), "app;payload")
	})
}

func TestNushell_SnippetParses(t *testing.T) {
	t.Parallel()

	nuPath := shell.LookupShell(t, "nushell")

	for _, name := range snippetParseNames {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			out, err := exec.CommandContext(t.Context(), nuPath, "-c", nushell.Snippet(name, nil, "")).CombinedOutput()

			assert.NoError(t, err, "nu -c must parse the generated snippet:\n%s", out)
		})
	}
}

func TestPowerShell_SnippetParses(t *testing.T) {
	t.Parallel()

	pwshPath := shell.LookupShell(t, "powershell")

	parseScript := func(snippetPath string) string {
		return fmt.Sprintf(`$tokens = $null; $errors = $null; [System.Management.Automation.Language.Parser]::ParseFile('%s', [ref]$tokens, [ref]$errors) | Out-Null; if ($errors.Count -gt 0) { $errors | ForEach-Object { Write-Error $_.Message }; exit 1 }`, snippetPath)
	}

	for _, name := range snippetParseNames {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			snippetPath := writeSnippetFile(t, t.TempDir(), "snippet.ps1", powershell.Snippet(name, nil, ""))

			out, err := exec.CommandContext(t.Context(), pwshPath, "-NoProfile", "-NonInteractive", "-Command", parseScript(snippetPath)).CombinedOutput()

			assert.NoError(t, err, "PowerShell parser must accept the generated snippet:\n%s", out)
		})
	}

	t.Run("aliases form", func(t *testing.T) {
		t.Parallel()

		snippetPath := writeSnippetFile(t, t.TempDir(), "snippet.ps1", powershell.Snippet("my app", []string{"ma"}, ""))

		out, err := exec.CommandContext(t.Context(), pwshPath, "-NoProfile", "-NonInteractive", "-Command", parseScript(snippetPath)).CombinedOutput()

		assert.NoError(t, err, "PowerShell parser must accept the generated aliases snippet:\n%s", out)
	})

	t.Run("semicolon name does not execute payload", func(t *testing.T) {
		t.Parallel()

		binDir, markerPath := writePayloadTrap(t)
		snippetPath := writeSnippetFile(t, t.TempDir(), "snippet.ps1", powershell.Snippet("app;payload", nil, ""))

		cmd := exec.CommandContext(t.Context(), pwshPath, "-NoProfile", "-NonInteractive", "-Command", fmt.Sprintf(". '%s'", snippetPath))
		cmd.Env = payloadEnv(binDir)
		out, err := cmd.CombinedOutput()

		assert.NoError(t, err, "PowerShell must load the generated app;payload snippet:\n%s", out)
		assertPayloadDidNotRun(t, markerPath)
	})
}

func TestElvish_SnippetParses(t *testing.T) {
	t.Parallel()

	elvishPath := shell.LookupShell(t, "elvish")

	// The real edit: module is unavailable in non-interactive sessions, so the
	// probe mirrors the completion harness: mock the edit: namespace, eval the
	// snippet, and assert the arg-completer registrations landed under the
	// expected keys.
	registrationScript := func(snippetPath string) string {
		return fmt.Sprintf(`
var edit: = (ns [
    &completion:=(ns [
        &arg-completer=[&]
        &complex-candidate~={|val &display="" &code-suffix=""| }
    ])
])
eval (slurp < %q)
put [(keys $edit:completion:arg-completer)] | to-json
`, snippetPath)
	}

	for _, name := range snippetParseNames {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			snippetPath := writeSnippetFile(t, t.TempDir(), "snippet.elv", elvish.Snippet(name, nil, ""))

			out, err := exec.CommandContext(t.Context(), elvishPath, "-c", registrationScript(snippetPath)).CombinedOutput()

			assert.NoError(t, err, "elvish must accept the generated snippet:\n%s", out)

			var keys []string
			assert.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(string(out))), &keys))
			assert.Equal(t, []string{name}, keys, "snippet must register arg-completer under the exact name")
		})
	}

	t.Run("aliases form", func(t *testing.T) {
		t.Parallel()

		snippetPath := writeSnippetFile(t, t.TempDir(), "snippet.elv", elvish.Snippet("my app", []string{"ma"}, ""))

		out, err := exec.CommandContext(t.Context(), elvishPath, "-c", registrationScript(snippetPath)).CombinedOutput()

		assert.NoError(t, err, "elvish must accept the generated aliases snippet:\n%s", out)

		var keys []string
		assert.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(string(out))), &keys))
		assertx.Len(t, keys, 2, "aliases snippet must register one arg-completer per name")
	})
}
