//nolint:testpackage // white-box: exercises the unexported shell classifier and path helpers
package completion

import (
	"runtime"
	"testing"

	"github.com/alecthomas/assert/v2"
)

func TestShellDescriptions(t *testing.T) {
	t.Parallel()

	infos := ShellDescriptions()

	names := make([]string, len(infos))
	for i, info := range infos {
		names[i] = info.Name
		assert.NotZero(t, info.Description, "shell %q must carry a description", info.Name)
	}

	assert.Equal(t, SupportedShells(), names)
}

func TestDetectFromChain(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		chain []string
		want  Shell
	}{
		{name: "direct bash", chain: []string{"bash"}, want: ShellBash},
		{name: "direct elvish", chain: []string{"elvish"}, want: ShellElvish},
		{name: "via xargs", chain: []string{"xargs", "zsh"}, want: ShellZsh},
		{name: "via wrapper then shell", chain: []string{"go", "zsh"}, want: ShellZsh},
		{name: "login shell marker", chain: []string{"-zsh"}, want: ShellZsh},
		{name: "brew bash path", chain: []string{"/opt/homebrew/bin/bash"}, want: ShellBash},
		{name: "root slash bash path", chain: []string{"/bash"}, want: ShellBash},
		{name: "pwsh alias", chain: []string{"pwsh"}, want: ShellPowerShell},
		{name: "unsupported chain", chain: []string{"go", "tmux"}, want: ""},
		{name: "empty chain", chain: nil, want: ""},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, detectFromChain(test.chain))
		})
	}
}

func TestInferBashNeedsUpgrade(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("macOS and Unix bash paths are not used on Windows")
	}

	cases := []struct {
		name       string
		execPath   string
		loginShell string
		wantOld    bool
		wantKnown  bool
	}{
		{name: "bundled macos bash", execPath: "/bin/bash", wantOld: true, wantKnown: true},
		{name: "usr bin bash", execPath: "/usr/bin/bash", wantOld: true, wantKnown: true},
		{name: "login shell marker with bundled login bash", execPath: "-bash", loginShell: "/bin/bash", wantOld: true, wantKnown: true},
		{name: "login shell marker with usr bin login bash", execPath: "-bash", loginShell: "/usr/bin/bash", wantOld: true, wantKnown: true},
		{name: "login shell marker with brew arm login bash", execPath: "-bash", loginShell: "/opt/homebrew/bin/bash", wantOld: false, wantKnown: true},
		{name: "login shell marker with usr local login bash", execPath: "-bash", loginShell: "/usr/local/bin/bash", wantOld: false, wantKnown: false},
		{name: "login shell marker with unset login shell", execPath: "-bash", loginShell: "", wantOld: false, wantKnown: false},
		{name: "login shell marker with zsh login shell", execPath: "-bash", loginShell: "/bin/zsh", wantOld: false, wantKnown: false},
		{name: "brew arm bash", execPath: "/opt/homebrew/bin/bash", wantOld: false, wantKnown: true},
		{name: "brew cellar bash", execPath: "/opt/homebrew/Cellar/bash/5.2.0/bin/bash", wantOld: false, wantKnown: true},
		{name: "intel brew cellar bash", execPath: "/usr/local/Cellar/bash/5.2.0/bin/bash", wantOld: false, wantKnown: true},
		{name: "bare name unknown", execPath: "bash", wantOld: false, wantKnown: false},
		{name: "empty unknown", execPath: "", wantOld: false, wantKnown: false},
		{name: "non bash known", execPath: "/bin/fish", wantOld: false, wantKnown: true},
		{name: "path ignores login shell", execPath: "/opt/homebrew/bin/bash", loginShell: "/bin/bash", wantOld: false, wantKnown: true},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			getenv := func(key string) string {
				if key == "SHELL" {
					return test.loginShell
				}

				return ""
			}

			old, known := inferBashNeedsUpgrade(test.execPath, getenv)

			assert.Equal(t, test.wantOld, old)
			assert.Equal(t, test.wantKnown, known)
		})
	}
}

func TestShouldWarnBash(t *testing.T) {
	t.Parallel()

	current := CurrentShell{Shell: ShellBash, ExecPath: "/bin/bash"}

	if runtime.GOOS == "darwin" {
		assert.True(t, ShouldWarnBash(current))
	} else {
		assert.False(t, ShouldWarnBash(current))
	}
}

func TestEnableInstructions_AllShells(t *testing.T) {
	t.Parallel()

	for _, info := range ShellDescriptions() {
		t.Run(info.Name, func(t *testing.T) {
			t.Parallel()

			out := EnableInstructions(Shell(info.Name), "myapp", EnableOptions{})

			assert.Contains(t, out, "To load completions in your current ")
			assert.Contains(t, out, "To load completions in every new session,")

			for _, line := range SessionCommands(Shell(info.Name), "myapp", false) {
				assert.Contains(t, out, line, "expected the session command %q in:\n%s", line, out)
			}
		})
	}
}

func TestEnableInstructions_NushellAutoloadFormat(t *testing.T) {
	t.Parallel()

	out := EnableInstructions(ShellNushell, "myapp", EnableOptions{})

	assert.Contains(t, out, `myapp completion nushell | save -f ($nu.default-config-dir | path join "autoload/myapp.nu")`)
	assert.Contains(t, out, `source ($nu.default-config-dir | path join "autoload/myapp.nu")`)
	assert.NotContains(t, out, ">>")
	assert.NotContains(t, out, "echo '")
}

func TestEnableInstructions_BashUpgradeNote(t *testing.T) {
	t.Parallel()

	without := EnableInstructions(ShellBash, "myapp", EnableOptions{})
	with := EnableInstructions(ShellBash, "myapp", EnableOptions{BashNeedsUpgrade: true})

	assert.Equal(t,
		"Bash completion requires bash 4.4+. macOS's bundled /bin/bash is still 3.2.57,\n"+
			"so install a newer bash via Homebrew (or use zsh, the default since Catalina).\n\n"+
			without,
		with)
}

func TestEnableInstructions_ZshHomebrewTarget(t *testing.T) {
	t.Parallel()

	t.Run("homebrew site-functions target", func(t *testing.T) {
		t.Parallel()

		out := EnableInstructions(ShellZsh, "myapp", EnableOptions{Homebrew: true})

		assert.Contains(t, out, "\tmyapp completion zsh > \"$HOMEBREW_PREFIX/share/zsh/site-functions/_myapp\"\n")
		assert.Contains(t, out, "\tfpath=(\"$HOMEBREW_PREFIX/share/zsh/site-functions\" $fpath)\n")
		assert.Contains(t, out, "\techo 'source <(myapp completion zsh)' >> ~/.zshrc\n")
		assert.NotContains(t, out, "~/.zfunc")
	})

	t.Run("plain fpath target", func(t *testing.T) {
		t.Parallel()

		out := EnableInstructions(ShellZsh, "myapp", EnableOptions{})

		assert.Contains(t, out, "mkdir -p ~/.zfunc")
		assert.Contains(t, out, "myapp completion zsh > ~/.zfunc/_myapp")
		assert.Contains(t, out, "\tfpath=(~/.zfunc $fpath)\n")
		assert.NotContains(t, out, "HOMEBREW_PREFIX")
	})
}

// The fpath line must precede compinit, so it is never offered as an
// end-of-file append.
func TestEnableInstructions_ZshFpathBeforeCompinit(t *testing.T) {
	t.Parallel()

	out := EnableInstructions(ShellZsh, "myapp", EnableOptions{})

	assert.Contains(t, out, "Make sure ~/.zshrc adds ~/.zfunc to fpath before compinit runs")
	assert.NotContains(t, out, "echo 'fpath=")
}

func TestEnableInstructions_BashCompletionUserDir(t *testing.T) {
	t.Parallel()

	out := EnableInstructions(ShellBash, "myapp", EnableOptions{})

	assert.Contains(t, out, "For faster startup with the bash-completion package installed")
	assert.Contains(t, out, "\tmkdir -p \"${XDG_DATA_HOME:-$HOME/.local/share}/bash-completion/completions\"\n")
	assert.Contains(t, out, "\tmyapp completion bash > \"${XDG_DATA_HOME:-$HOME/.local/share}/bash-completion/completions/myapp\"\n")
}

func TestEnableInstructions_PowerShellProfileCommands(t *testing.T) {
	t.Parallel()

	out := EnableInstructions(ShellPowerShell, "myapp", EnableOptions{})

	assert.Contains(t, out, "\tif (!(Test-Path $PROFILE)) { New-Item -ItemType File -Path $PROFILE -Force | Out-Null }\n")
	assert.Contains(t, out, "\tAdd-Content -Path $PROFILE -Value 'myapp completion powershell | Out-String | Invoke-Expression'\n")
	assert.Contains(t, out, "\tSet-ExecutionPolicy -Scope CurrentUser RemoteSigned\n")
}

func TestEnableInstructions_ElvishCreatesConfigDir(t *testing.T) {
	t.Parallel()

	out := EnableInstructions(ShellElvish, "myapp", EnableOptions{})

	assert.Contains(t, out, "\tmkdir -p ~/.config/elvish\n\techo 'eval (myapp completion elvish | slurp)' >> ~/.config/elvish/rc.elv\n")
}

func TestEnableInstructions_NushellVersionNote(t *testing.T) {
	t.Parallel()

	out := EnableInstructions(ShellNushell, "myapp", EnableOptions{})

	assert.Contains(t, out, "Nushell 0.102 or later loads it at startup:")
}

func TestEnableInstructions_RestartNote(t *testing.T) {
	t.Parallel()

	for _, info := range ShellDescriptions() {
		t.Run(info.Name, func(t *testing.T) {
			t.Parallel()

			out := EnableInstructions(Shell(info.Name), "myapp", EnableOptions{})

			assert.HasSuffix(
				t,
				out,
				"\n\nNote: restart your shell for the changes to take effect.\n",
				"expected the restart note to close:\n%s",
				out,
			)
		})
	}
}

func TestEnableInstructions_ZshPersistLines(t *testing.T) {
	t.Parallel()

	out := EnableInstructions(ShellZsh, "myapp", EnableOptions{})

	// The conditional compinit note may mention autoload once, but the quick
	// persistence step must recommend plain sourcing instead.
	assert.Contains(t, out, "autoload -U compinit; compinit")
	assert.Contains(t, out, "echo 'source <(myapp completion zsh)' >> ~/.zshrc")
}

func TestNowSection(t *testing.T) {
	t.Parallel()

	out := NowSection(CurrentShell{Shell: ShellZsh, ExecPath: "/bin/zsh"}, "myapp", false, true)

	assert.Contains(t, out, "Enable completions for your current zsh shell now:")
	assert.Contains(t, out, "\tsource <(myapp completion zsh)")
	assert.Contains(t, out, "For persistent setups, run 'myapp completion zsh --help'.")
}

func TestNowSection_HelpDisabled(t *testing.T) {
	t.Parallel()

	out := NowSection(CurrentShell{Shell: ShellZsh, ExecPath: "/bin/zsh"}, "myapp", false, false)

	assert.Contains(t, out, "Enable completions for your current zsh shell now:")
	assert.Contains(t, out, "\tsource <(myapp completion zsh)")
	assert.NotContains(t, out, "For persistent setups")
	assert.NotContains(t, out, "--help")
}

func TestSessionCommands(t *testing.T) {
	t.Parallel()

	for _, info := range ShellDescriptions() {
		t.Run(info.Name, func(t *testing.T) {
			t.Parallel()

			lines := SessionCommands(Shell(info.Name), "myapp", false)

			assert.NotZero(t, lines, "shell %q must expose a session command", info.Name)

			// The first line carries the invocation; follow-up lines (e.g.
			// nushell's temp-file source) are continuation commands.
			assert.Contains(t, lines[0], "myapp completion "+info.Name, "expected invocation in %q", lines[0])
		})
	}
}

// Tests that set HOMEBREW_PREFIX change process-wide state, so they do not run
// in parallel.
func TestDetectHomebrew_PrefixSet(t *testing.T) {
	t.Setenv("HOMEBREW_PREFIX", "/home/linuxbrew/.linuxbrew")

	detected := DetectHomebrew()

	assert.True(t, detected)
}

func TestDetectHomebrew_PrefixUnset(t *testing.T) {
	t.Setenv("HOMEBREW_PREFIX", "")

	detected := DetectHomebrew()

	assert.False(t, detected)
}

func TestDetectHomebrewPath(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("macOS Homebrew paths are not used on Windows")
	}

	assert.True(t, isHomebrewPath("/opt/homebrew/bin/myapp"))
	assert.True(t, isHomebrewPath("/opt/homebrew/Cellar/myapp/1.0/bin/myapp"))
	assert.True(t, isHomebrewPath("/usr/local/Cellar/myapp/1.0/bin/myapp"))
	assert.False(t, isHomebrewPath("/usr/local/bin/myapp"))
	assert.False(t, isHomebrewPath("/usr/bin/myapp"))
}

func detectFromChain(execPaths []string) Shell {
	for _, execPath := range execPaths {
		if shell := shellFromExecPath(execPath); shell != "" {
			return shell
		}
	}

	return ""
}
