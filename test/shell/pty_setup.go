//go:build shelltest

package shell

import (
	"os"
	"path/filepath"
	"testing"
)

var ptyScriptExtensions = map[string]string{ //nolint:gochecknoglobals // Static shell-to-extension mapping shared across PTY tests.
	"bash":       ".sh",
	"zsh":        ".zsh",
	"fish":       ".fish",
	"powershell": ".ps1",
	"nushell":    ".nu",
	"elvish":     ".elv",
}

var ptyShellSpecs = map[string]ptyShellSpec{ //nolint:gochecknoglobals // Static writeRC registry for PTY-supported shells.
	"bash": {
		lookups:     []string{"bash"},
		envOverride: "CONGA_BASH_BIN",
		writeRC:     ptyWriteBashRC,
	},
	"zsh": {
		lookups:     []string{"zsh"},
		envOverride: "CONGA_ZSH_BIN",
		writeRC:     ptyWriteZshRC,
	},
	"fish": {
		lookups:     []string{"fish"},
		envOverride: "CONGA_FISH_BIN",
		writeRC:     ptyWriteFishRC,
	},
	"powershell": {
		lookups:     []string{"pwsh", "powershell"},
		envOverride: "CONGA_PWSH_BIN",
		extraEnv:    []string{"POWERSHELL_UPDATECHECK=Off"},
		writeRC:     ptyWritePowerShellRC,
	},
	"nushell": {
		lookups:     []string{"nu", "nushell"},
		envOverride: "CONGA_NU_BIN",
		writeRC:     ptyWriteNushellRC,
	},
	"elvish": {
		lookups:     []string{"elvish"},
		envOverride: "CONGA_ELVISH_BIN",
		writeRC:     ptyWriteElvishRC,
	},
}

// ptyShellSpec describes how to launch one interactive shell inside a PTY
// and how to register the CONGA completion driver plus a deterministic prompt in it.
type ptyShellSpec struct {
	lookups     []string
	envOverride string
	// extraEnv is appended to the pane environment for this shell only.
	extraEnv []string
	// writeRC registers the completion script and the sentinel prompt in a
	// shell startup config file and returns the shell's launch arguments.
	writeRC func(t *testing.T, workspace *Workspace, shellPath, scriptPath, extraRC string) []string
}

func appendExtraRC(content, extraRC string) string {
	if extraRC == "" {
		return content
	}

	return content + extraRC + "\n"
}

// ptyWriteBashRC registers the completion script and the sentinel prompt in
// $HOME/.pty-bashrc, which bash loads through --rcfile. Do not add --norc:
// bash ignores --rcfile when both are set. Without --norc bash also reads
// /etc/bash.bashrc, whose prompt the rcfile's PS1 overrides.
func ptyWriteBashRC(t *testing.T, workspace *Workspace, shellPath, scriptPath, extraRC string) []string {
	t.Helper()

	rcPath := filepath.Join(workspace.HomeDir, ".pty-bashrc")
	content := "source " + scriptPath + "\n" +
		"PS1='" + ptyPrompt + "'\n"

	writePtyRCFile(t, rcPath, appendExtraRC(content, extraRC))

	return []string{"--noprofile", "--rcfile", rcPath}
}

// ptyWriteZshRC registers the completion script and the sentinel prompt in
// $HOME/.zshrc, which zsh reads because ptyEnvironment sets no ZDOTDIR.
func ptyWriteZshRC(t *testing.T, workspace *Workspace, shellPath, scriptPath, extraRC string) []string {
	t.Helper()

	dumpPath := getZshDumpFile(t, shellPath)

	rcPath := filepath.Join(workspace.HomeDir, ".zshrc")
	content := "autoload -Uz compinit\n" +
		"compinit -C -d " + dumpPath + "\n" +
		"source " + scriptPath + "\n" +
		"PROMPT='" + ptyPrompt + "'\n"

	writePtyRCFile(t, rcPath, appendExtraRC(content, extraRC))

	return []string{"-d"}
}

// ptyWriteFishRC registers the completion script and the sentinel prompt in
// $HOME/rc.fish, which fish loads through --init-command.
func ptyWriteFishRC(t *testing.T, workspace *Workspace, shellPath, scriptPath, extraRC string) []string {
	t.Helper()

	rcPath := filepath.Join(workspace.HomeDir, "rc.fish")
	content := "set -g fish_autosuggestion_enabled 0\n" +
		"source " + scriptPath + "\n" +
		"function fish_prompt; printf '" + ptyPrompt + "'; end\n"

	writePtyRCFile(t, rcPath, appendExtraRC(content, extraRC))

	// The init command is one launch argument that includes its single quotes,
	// so the joined tmux command line passes "source <rc>" to fish as one
	// argument.
	return []string{"--no-config", "--init-command", "'source " + rcPath + "'"}
}

// ptyWritePowerShellRC registers the completion script and the sentinel
// prompt in $HOME/rc.ps1, which pwsh runs through -File.
func ptyWritePowerShellRC(t *testing.T, workspace *Workspace, shellPath, scriptPath, extraRC string) []string {
	t.Helper()

	rcPath := filepath.Join(workspace.HomeDir, "rc.ps1")
	content := ". " + scriptPath + "\n" +
		"function prompt { '" + ptyPrompt + "' }\n"

	writePtyRCFile(t, rcPath, appendExtraRC(content, extraRC))

	return []string{"-NoProfile", "-NoExit", "-File", rcPath}
}

// ptyWriteNushellRC registers the completion script and the sentinel prompt
// in $HOME/config.nu, which nu loads through --config.
func ptyWriteNushellRC(t *testing.T, workspace *Workspace, shellPath, scriptPath, extraRC string) []string {
	t.Helper()

	rcPath := filepath.Join(workspace.HomeDir, "config.nu")
	content := "source " + scriptPath + "\n" +
		"$env.PROMPT_COMMAND = {|| '" + ptyPrompt + "'}\n" +
		"$env.PROMPT_INDICATOR = ''\n" +
		"$env.PROMPT_COMMAND_RIGHT = {|| ''}\n"

	writePtyRCFile(t, rcPath, appendExtraRC(content, extraRC))

	return []string{"--config", rcPath}
}

// ptyWriteElvishRC registers the completer and prompt via rc.elv: elvish has
// no runtime source builtin, so the generated script content is baked into the
// rc file before the shell starts.
func ptyWriteElvishRC(t *testing.T, workspace *Workspace, shellPath, scriptPath, extraRC string) []string {
	t.Helper()

	content, err := os.ReadFile(filepath.Clean(scriptPath))
	if err != nil {
		t.Fatalf("failed to read elvish completion script: %v", err)
	}

	rcDir := filepath.Join(workspace.HomeDir, ".config", "elvish")
	if err := os.MkdirAll(rcDir, 0o700); err != nil {
		t.Fatalf("failed to create elvish config dir: %v", err)
	}

	rc := string(content) +
		"\nset edit:prompt = { put '" + ptyPrompt + "' }\n" +
		"set edit:rprompt = { }\n"

	writePtyRCFile(t, filepath.Join(rcDir, "rc.elv"), appendExtraRC(rc, extraRC))

	return nil
}

// writePtyRCFile writes one shell startup config file.
func writePtyRCFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("failed to write rc file %s: %v", path, err)
	}
}
