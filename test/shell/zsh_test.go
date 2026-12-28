//go:build shelltest

package shell_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"
)

func TestZsh_Subcommands(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion ")

	assert.True(t, result.HasItem("deploy"), "expected deploy subcommand")
	assert.True(t, result.HasItem("logs"), "expected logs subcommand")
	assert.True(t, result.HasItem("completion"), "expected completion subcommand")

	desc, ok := result.ItemDescription("deploy")
	assert.True(t, ok)
	assert.Equal(t, "Deploy service to a cluster", desc)

	// Verify group tag is commands
	assert.NotZero(t, result.GroupItems("commands"), "expected commands group to contain candidates")
}

func TestZsh_SubcommandPrefix(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion d")

	assert.True(t, result.HasItem("deploy"))
	assert.False(t, result.HasItem("logs"))
}

func TestZsh_Flags(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --")

	assert.True(t, result.HasItem("--env"))
	assert.True(t, result.HasItem("--region"))
	assert.True(t, result.HasItem("--cluster"))
	assert.True(t, result.HasItem("--image"))
	assert.True(t, result.HasItem("--features"))
	assert.True(t, result.HasItem("--manifest"))
	assert.True(t, result.HasItem("--out-dir"))
	assert.True(t, result.HasItem("--dry-run"))
	assert.True(t, result.HasItem("--no-dry-run"))
	assert.True(t, result.HasItem("--profile"))
	assert.True(t, result.HasItem("--kubeconfig"))
	assert.True(t, result.HasItem("--help"))
	assert.False(t, result.HasItem("--version"))

	// Verify group tag is flags
	assert.NotZero(t, result.GroupItems("flags"), "expected flags group to contain candidates")

	// Ensure files were not called by fallback
	assert.Zero(t, result.FilesCalled, "expected no file completions for --")

	t.Run("logs flags", func(t *testing.T) {
		t.Parallel()

		logsResult := workspace.RunZshCompletion(t, "shell-completion", "shell-completion logs --")

		assert.True(t, logsResult.HasItem("--labels"))
	})
}

func TestZsh_NegatableFlags(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --no-")

	assert.True(t, result.HasItem("--no-dry-run"))

	desc, ok := result.ItemDescription("--no-dry-run")
	assert.True(t, ok)
	assert.Equal(t, "Disable Simulate deployment", desc)
}

func TestZsh_AttachedFlags(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --env=")

	assert.Equal(t, map[string][]string{"values": {"staging", "production", "qa"}}, zshGroups(result))
}

func TestZsh_SeparateFlagValue(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --env ")

	assert.True(t, result.HasItem("staging"))
	assert.True(t, result.HasItem("production"))
	assert.True(t, result.HasItem("qa"))
	assert.False(t, result.HasItem("--"), "must not contain trailing delimiter -- in candidates")
}

func TestZsh_ContextAwarePredictors(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("production clusters", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --env production --cluster ")

		assert.True(t, result.HasItem("prod-us-east-1"))
		assert.True(t, result.HasItem("prod-eu-west-1"))
		assert.True(t, result.HasItem("prod-ap-southeast-1"))
		assert.False(t, result.HasItem("qa-test-1"))
		assert.False(t, result.HasItem("staging-cluster-alpha"))
	})

	t.Run("qa clusters", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --env qa --cluster ")

		assert.True(t, result.HasItem("qa-test-1"))
		assert.True(t, result.HasItem("qa-test-2"))
		assert.False(t, result.HasItem("prod-us-east-1"))
	})
}

func TestZsh_FileExtensionFiltering(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	// Create files and directories in workspace
	workspace.WriteFile(t, "app.yaml", []byte("name: app"))
	workspace.WriteFile(t, "config.yml", []byte("port: 8080"))
	workspace.WriteFile(t, "readme.md", []byte("# Readme"))
	workspace.WriteFile(t, "data.json", []byte("{}"))
	workspace.Mkdir(t, "nested")
	workspace.Mkdir(t, "nested/child")
	workspace.WriteFile(t, "nested/manifest.yaml", []byte("kind: Pod"))
	workspace.WriteFile(t, "nested/ignore.txt", []byte("ignore"))

	t.Run("attached flag completion in root dir", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --manifest=")

		expected := map[string][]string{"directories": {"nested/"}, "files": {"app.yaml", "config.yml"}}
		assert.Equal(t, expected, zshGroups(result))
	})

	t.Run("separate flag completion in root dir", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --manifest ")

		assert.True(t, result.HasItem("app.yaml"), "expected app.yaml candidate")
		assert.True(t, result.HasItem("config.yml"), "expected config.yml candidate")
		assert.True(t, result.HasItem("nested/"), "expected nested/ directory candidate")
		assert.False(t, result.HasItem("readme.md"), "did not expect readme.md candidate")
		assert.False(t, result.HasItem("data.json"), "did not expect data.json candidate")
		assert.False(t, result.HasItem("*.yaml"), "did not expect literal glob *.yaml")
		assert.False(t, result.HasItem("*.yml"), "did not expect literal glob *.yml")
	})

	t.Run("nested directory traversal with separate flag", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --manifest nested/")

		assert.Equal(t, map[string][]string{"directories": {"child/"}, "files": {"manifest.yaml"}}, zshGroups(result))
	})

	t.Run("nested directory traversal with attached flag", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --manifest=nested/")

		assert.Equal(t, map[string][]string{"directories": {"child/"}, "files": {"manifest.yaml"}}, zshGroups(result))
	})
}

func TestZsh_DirectoryFiltering(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	workspace.Mkdir(t, "build")
	workspace.Mkdir(t, "build/sub")
	workspace.Mkdir(t, "dist")
	workspace.WriteFile(t, "app.go", []byte("package main"))

	t.Run("attached flag directory filtering", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --out-dir=")

		assert.Equal(t, map[string][]string{"directories": {"build/", "dist/"}}, zshGroups(result))
	})

	t.Run("separate flag directory filtering", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --out-dir ")

		assert.True(t, result.HasItem("build/"), "expected build/ candidate")
		assert.True(t, result.HasItem("dist/"), "expected dist/ candidate")
		assert.False(t, result.HasItem("app.go"), "did not expect app.go candidate")
	})

	t.Run("nested directory traversal", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --out-dir build/")

		assert.Equal(t, map[string][]string{"directories": {"sub/"}}, zshGroups(result))
	})
}

func TestZsh_MultiParts(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("top-level tag keys", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion logs --labels ")

		assert.Equal(t, map[string][]string{"values": {"owner=", "team=", "tier="}}, zshGroups(result))
	})

	t.Run("nested tag values", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion logs --labels team=")

		assert.Equal(t, map[string][]string{"values": {"core", "frontend", "infra", "security"}}, zshGroups(result))
	})
}

func TestZsh_PositionalEnumSuppressesFlags(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion logs ")

	// Positional arguments are offered at a bare space.
	assert.True(t, result.HasItem("auth"))
	assert.True(t, result.HasItem("billing"))
	assert.True(t, result.HasItem("api"))
	assert.True(t, result.HasItem("frontend"))
	assert.NotZero(t, result.GroupItems("arguments"), "expected arguments group")

	// Flags are withheld at the bare space.
	assert.False(t, result.HasItem("--env"))
	assert.False(t, result.HasItem("--follow"))
	assert.Zero(t, result.GroupItems("flags"), "flags are reserved for the dash prefix")

	// The dash prefix offers the flags.
	dashResult := workspace.RunZshCompletion(t, "shell-completion", "shell-completion logs -")

	assert.True(t, dashResult.HasItem("--env"))
	assert.True(t, dashResult.HasItem("--follow"))
	assert.True(t, dashResult.HasItem("--help"))
}

func TestZsh_BareSpaceFlagsRestore(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("zstyle restores flags at a bare space", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion logs ", `zstyle ':completion:*' bare-space-flags yes`)

		assert.True(t, result.HasItem("auth"))
		assert.True(t, result.HasItem("--env"))
		assert.True(t, result.HasItem("--follow"))
	})

	t.Run("sideband restores flags at a bare space", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion logs ", "DEPLOY_COMPLETION_BARE_SPACE_FLAGS=1")

		assert.True(t, result.HasItem("auth"))
		assert.True(t, result.HasItem("--env"))
		assert.True(t, result.HasItem("--follow"))
	})
}

func TestZsh_NamedDirectoryInvocation(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "~tb/shell-completion logs ", "hash -d tb="+workspace.BinDir)

	assert.True(t, result.HasItem("auth"))
	assert.True(t, result.HasItem("billing"))
	assert.False(t, result.HasItem("--env"))
}

func TestZsh_UnconstrainedPositionalSuppressesFlags(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy ")

	// The active help hint still describes the unconstrained positional.
	assert.SliceContains(
		t,
		result.Messages,
		"<service>: Service name to deploy",
		"expected active help message for service argument",
	)

	// Flags are withheld at the bare space.
	assert.False(t, result.HasItem("--env"))
	assert.False(t, result.HasItem("--region"))
	assert.False(t, result.HasItem("--cluster"))
	assert.Zero(t, result.GroupItems("flags"), "flags are reserved for the dash prefix")

	// The dash prefix offers the flags.
	dashResult := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy -")

	assert.True(t, dashResult.HasItem("--env"))
	assert.True(t, dashResult.HasItem("--region"))
	assert.True(t, dashResult.HasItem("--dry-run"))
}

func TestZsh_ShortFlags(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("single dash short and long flags", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy -")

		assert.True(t, result.HasItem("-e"), "expected -e short flag")
		assert.True(t, result.HasItem("-c"), "expected -c short flag")
		assert.True(t, result.HasItem("--env"), "expected --env long flag")
		assert.True(t, result.HasItem("--cluster"), "expected --cluster long flag")
	})

	t.Run("attached short flag", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy -e=")

		assert.Equal(t, map[string][]string{"values": {"staging", "production", "qa"}}, zshGroups(result))
	})

	t.Run("separate short flag", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy -e ")

		assert.True(t, result.HasItem("staging"))
		assert.True(t, result.HasItem("production"))
		assert.True(t, result.HasItem("qa"))
	})

	t.Run("boolean short flag followed by flag value", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion logs -f -e ")

		assert.True(t, result.HasItem("staging"))
		assert.True(t, result.HasItem("production"))
		assert.True(t, result.HasItem("qa"))
	})
}

func TestZsh_SubcommandAlias(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion d ")

	// Verify alias "d" completes arguments for DeployCmd and suppresses flags at a bare space.
	assert.SliceContains(t, result.Messages, "<service>: Service name to deploy", "expected active help message on alias")
	assert.False(t, result.HasItem("--env"))
	assert.False(t, result.HasItem("--cluster"))

	dashResult := workspace.RunZshCompletion(t, "shell-completion", "shell-completion d -")

	assert.True(t, dashResult.HasItem("--env"))
	assert.True(t, dashResult.HasItem("--cluster"))
}

func TestZsh_NestedSubcommands(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("completion shell candidates", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion completion ")

		assert.True(t, result.HasItem("zsh"))
		assert.True(t, result.HasItem("bash"))
		assert.True(t, result.HasItem("fish"))
		assert.True(t, result.HasItem("powershell"))
		assert.True(t, result.HasItem("elvish"))
		assert.True(t, result.HasItem("nushell"))
	})

	t.Run("completion prefix matching", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion completion z")

		assert.True(t, result.HasItem("zsh"))
		assert.False(t, result.HasItem("bash"))
	})

	t.Run("help subcommand active help", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion help ")

		assert.SliceContains(
			t,
			result.Messages,
			"<[<command>...]>: Subcommand to show help for",
			"expected help command active help message",
		)
		assert.False(t, result.HasItem("--help"))
		assert.False(t, result.HasItem("--version"))
	})
}

func TestZsh_QuotedArguments(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("single quoted prefix candidate", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion logs 'au")

		assert.True(t, result.HasItem("auth"))
		assert.False(t, result.HasItem("billing"))
	})

	t.Run("double quoted prefix candidate", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", `shell-completion logs "bi`)

		assert.True(t, result.HasItem("billing"))
		assert.False(t, result.HasItem("auth"))
	})

	t.Run("flags after single-quoted positional arg", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy 'my-service' --")

		assert.True(t, result.HasItem("--env"))
		assert.True(t, result.HasItem("--cluster"))
		assert.True(t, result.HasItem("--manifest"))
	})

	t.Run("flags after double-quoted positional arg", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", `shell-completion deploy "my-service" --`)

		assert.True(t, result.HasItem("--env"))
		assert.True(t, result.HasItem("--cluster"))
		assert.True(t, result.HasItem("--manifest"))
	})
}

func TestZsh_MenuSelectAndGroupHeadings(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	setupScript := `
zmodload -i zsh/complist
zstyle ':completion:*' menu select
zstyle ':completion:*' group-name ''
zstyle ':completion:*:descriptions' format '=== %d ==='
`

	result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion logs ", setupScript)

	assert.True(t, result.HasItem("auth"))
	assert.True(t, result.HasItem("billing"))
	assert.NotZero(t, result.GroupItems("arguments"), "expected arguments group")
	assert.Zero(t, result.GroupItems("flags"), "flags are reserved for the dash prefix")
}

func TestZsh_ListColorsAndANSIStyling(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion ")

	assert.True(t, result.HasItem("deploy"))
	assert.True(t, result.HasItem("logs"))

	// Verify list-colors zstyle was configured
	assert.Contains(t, result.ListColors, "=(#b)", "expected list-colors pattern in zstyle output")
	assert.Contains(t, result.ListColors, "deploy", "expected deploy in list-colors")
}

func TestZsh_AliasAndDescriptionSidebands(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("aliases shown by default", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion ")

		assert.True(t, result.HasItem("deploy"))
		assert.True(t, result.HasItem("d"))
	})

	t.Run("aliases suppressed", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion ", "DEPLOY_COMPLETION_ALIASES=0")

		assert.True(t, result.HasItem("deploy"))
		assert.False(t, result.HasItem("d"))
	})

	t.Run("descriptions suppressed", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion ", "DEPLOY_COMPLETION_DESCRIPTIONS=0")

		description, ok := result.ItemDescription("deploy")
		assert.True(t, ok)
		assert.Equal(t, "", description)
	})

	t.Run("show-aliases zstyle suppresses aliases", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion ", `zstyle ':completion:*' show-aliases false`)

		assert.True(t, result.HasItem("deploy"))
		assert.False(t, result.HasItem("d"))
	})

	t.Run("verbose zstyle suppresses descriptions", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion ", `zstyle ':completion:*' verbose false`)

		description, ok := result.ItemDescription("deploy")
		assert.True(t, ok)
		assert.Equal(t, "", description)
	})
}

func TestZsh_ListSeparatorSideband(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("default separator patterns", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion ")

		assert.Contains(t, result.ListColors, "([ ]## -- *)", "expected the default separator patterns")
	})

	t.Run("list-separator zstyle drives list-colors patterns", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion ", `zstyle ':completion:*' list-separator '<->'`)

		assert.Contains(t, result.ListColors, `([ ]## \<-\> *)`, "expected the user separator in list-colors patterns")
		assert.NotContains(t, result.ListColors, "([ ]## -- *)", "expected the default separator to be replaced")
	})
}

func TestZsh_UserZstylesSurvive(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("group-name", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion deploy ", `zstyle ':completion:*' group-name '%d'`)

		assert.True(t, result.GroupNameSet, "expected group-name to be set")
		assert.Equal(t, "%d", result.GroupName)
	})

	t.Run("list-colors", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion deploy ", `zstyle ':completion:*' list-colors 'ln=target:di=01;34'`)

		assert.Equal(t, "ln=target:di=01;34", result.ListColors)
	})

	t.Run("empty list-colors keeps engine colors", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion logs ", `zstyle ':completion:*' list-colors ''`)

		assert.Contains(t, result.ListColors, "=(#b)", "expected engine list-colors when the user value is empty")
	})

	t.Run("engine default group-name without user config", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy ")

		assert.True(t, result.GroupNameSet, "expected the engine default group-name to be set")
		assert.Equal(t, "", result.GroupName)
	})
}

func TestZsh_FrameworkCompatibility_OhMyZsh(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	omzSetup := `
zstyle ':completion:*' completer _expand _complete _ignored _approximate
zstyle ':completion:*' matcher-list 'm:{a-zA-Z}={A-Za-z}' 'r:|[._-]=* r:|=*' 'l:|=* r:|=*'
zstyle ':completion:*' list-colors ''
zstyle ':completion:*' menu select=2
zstyle ':completion:*:*:*:*:descriptions' format '%F{blue}-- %d --%f'
zstyle ':completion:*:*:*:*:corrections' format '%F{yellow}!- %d (errors: %e) -!%f'
zstyle ':completion:*:*:*:*:messages' format '%F{purple} -- %d --%f'
zstyle ':completion:*:*:*:*:warnings' format '%F{red}-- no matches found --%f'
zstyle ':completion:*' group-name ''
zstyle ':completion:*' verbose yes
`

	t.Run("subcommands", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion ", omzSetup)
		assert.True(t, result.HasItem("deploy"))
		assert.True(t, result.HasItem("logs"))
		assert.True(t, result.HasItem("completion"))
	})

	t.Run("flags", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion deploy --", omzSetup)
		assert.True(t, result.HasItem("--env"))
		assert.True(t, result.HasItem("--cluster"))
		assert.True(t, result.HasItem("--dry-run"))
	})

	t.Run("dynamic context predictors", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion deploy --env production --cluster ", omzSetup)
		assert.True(t, result.HasItem("prod-us-east-1"))
		assert.True(t, result.HasItem("prod-eu-west-1"))
		assert.False(t, result.HasItem("staging-cluster-alpha"))
	})
}

func TestZsh_FrameworkCompatibility_Prezto(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	preztoSetup := `
zstyle ':completion:*:*:*:*:*' menu select
zstyle ':completion:*' matcher-list 'm:{a-zA-Z}={A-Za-z}' 'r:|[._-]=* r:|=*' 'l:|=* r:|=*'
zstyle ':completion:*' completer _complete _match _approximate
zstyle ':completion:*:match:*' original only
zstyle ':completion:*:approximate:*' max-errors 1 numeric
zstyle ':completion:*:*:*:*:descriptions' format '%B%d%b'
`

	result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion deploy --env ", preztoSetup)
	assert.True(t, result.HasItem("staging"))
	assert.True(t, result.HasItem("production"))
	assert.True(t, result.HasItem("qa"))
}

func TestZsh_FrameworkCompatibility_FzfTab(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	fzfTabSetup := `
# Emulate fzf-tab hook by wrapping _describe
functions[_fzf_orig_describe]=$functions[_describe]
_describe() {
    _fzf_orig_describe "$@"
}
`

	result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion logs ", fzfTabSetup)
	assert.True(t, result.HasItem("auth"))
	assert.True(t, result.HasItem("billing"))
}

func TestZsh_FrameworkCompatibility_ZshAutocomplete(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	zshAutoSetup := `
zstyle ':autocomplete:*' min-input 0
zstyle ':autocomplete:*' insert-unambiguous yes
zstyle ':completion:*' menu yes select
`

	result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion deploy --", zshAutoSetup)
	assert.True(t, result.HasItem("--env"))
	assert.True(t, result.HasItem("--cluster"))
}

func TestZsh_ShellAliases(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("single letter alias", func(t *testing.T) {
		t.Parallel()

		aliasSetup := `
alias c=shell-completion
compdef _shell_completion_completion c
`

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "c deploy --env ", aliasSetup)
		assert.True(t, result.HasItem("staging"))
		assert.True(t, result.HasItem("production"))
		assert.True(t, result.HasItem("qa"))
	})

	t.Run("subcommand alias with complete_aliases", func(t *testing.T) {
		t.Parallel()

		aliasSetup := `
setopt complete_aliases
alias c=shell-completion
compdef _shell_completion_completion c
`

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "c logs ", aliasSetup)
		assert.True(t, result.HasItem("auth"))
		assert.True(t, result.HasItem("billing"))
	})

	t.Run("aliased invocation with flags", func(t *testing.T) {
		t.Parallel()

		aliasSetup := `
alias c=shell-completion
compdef _shell_completion_completion c
`

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "c deploy --env production --cluster ", aliasSetup)
		assert.True(t, result.HasItem("prod-us-east-1"))
		assert.True(t, result.HasItem("prod-eu-west-1"))
		assert.False(t, result.HasItem("staging-cluster-alpha"))
	})
}

func TestZsh_ShellOptions(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("glob options", func(t *testing.T) {
		t.Parallel()

		optSetup := `
setopt glob_complete
setopt extended_glob
setopt nullglob
setopt no_case_glob
`

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion deploy --env ", optSetup)
		assert.True(t, result.HasItem("staging"))
		assert.True(t, result.HasItem("production"))
	})

	t.Run("word and menu options", func(t *testing.T) {
		t.Parallel()

		optSetup := `
setopt complete_in_word
setopt always_to_end
setopt auto_menu
setopt bash_autolist
`

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion logs --labels team=", optSetup)
		assert.Equal(t, map[string][]string{"values": {"core", "frontend", "infra", "security"}}, zshGroups(result))
	})

	t.Run("compatibility options", func(t *testing.T) {
		t.Parallel()

		optSetup := `
setopt ksh_glob
setopt sh_word_split
`

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion logs ", optSetup)
		assert.True(t, result.HasItem("auth"))
	})
}

func TestZsh_CustomCompleterChains(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("approximate chain", func(t *testing.T) {
		t.Parallel()

		chainSetup := `
zstyle ':completion:*' completer _complete _ignored _approximate
`

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion deploy --env ", chainSetup)
		assert.True(t, result.HasItem("staging"))
		assert.True(t, result.HasItem("production"))
	})

	t.Run("expand chain", func(t *testing.T) {
		t.Parallel()

		chainSetup := `
zstyle ':completion:*' completer _oldlist _expand _complete
`

		result := workspace.RunZshCompletionWithSetup(t, "shell-completion", "shell-completion completion ", chainSetup)
		assert.True(t, result.HasItem("zsh"))
		assert.True(t, result.HasItem("bash"))
		assert.True(t, result.HasItem("fish"))
	})
}

func TestZsh_PureFlagsCommandWithRequiredFlag(t *testing.T) {
	t.Parallel()

	workspace := setupFlagConstraints(t)

	result := workspace.RunZshCompletion(t, "flag-constraints", "flag-constraints --")

	assert.True(t, result.HasItem("--api-key"), "expected required flag --api-key")
	assert.True(t, result.HasItem("--json"))
	assert.True(t, result.HasItem("--yaml"))
	assert.True(t, result.HasItem("--table"))
	assert.True(t, result.HasItem("--username"))
	assert.True(t, result.HasItem("--password"))
	assert.True(t, result.HasItem("--port"))
	assert.True(t, result.HasItem("--env"))
	assert.True(t, result.HasItem("--zones"))
	assert.True(t, result.HasItem("--help"))
	assert.Equal(t, "flag-constraints --", result.BufferTab1)
}

func TestZsh_DomainTypes_Completion(t *testing.T) {
	t.Parallel()

	workspace := setupDomainTypes(t)

	// Bare space: completion subcommand must NOT appear, flags must appear
	bareRes := workspace.RunZshCompletion(t, "domain-types", "domain-types ")
	assert.False(t, bareRes.HasItem("completion"))
	assert.True(t, bareRes.HasItem("--input-file"))
	assert.True(t, bareRes.HasItem("--completion"))
	assert.True(t, bareRes.HasItem("-i"))

	// Typing '--comp': must complete --completion flag
	compRes := workspace.RunZshCompletion(t, "domain-types", "domain-types --comp")
	assert.True(t, compRes.HasItem("--completion"), "expected --completion candidate")
	assert.Equal(t, "domain-types --completion ", compRes.BufferTab1)

	// Typing '--completion z': must complete the zsh shell value
	valueRes := workspace.RunZshCompletion(t, "domain-types", "domain-types --completion z")
	assert.True(t, valueRes.HasItem("zsh"), "expected zsh shell candidate")
	assert.Equal(t, "domain-types --completion zsh ", valueRes.BufferTab1)

	// Typing '--completion ': must list every supported shell
	listRes := workspace.RunZshCompletion(t, "domain-types", "domain-types --completion ")
	assert.True(t, listRes.HasItem("bash"), "expected bash shell candidate")
	assert.True(t, listRes.HasItem("zsh"), "expected zsh shell candidate")
	assert.True(t, listRes.HasItem("fish"), "expected fish shell candidate")
	assert.True(t, listRes.HasItem("powershell"), "expected powershell shell candidate")
}

func TestZsh_DeprecatedFiltering(t *testing.T) {
	t.Parallel()

	workspace := setupMemberDeprecation(t)

	t.Run("deprecated flag excluded from flags", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "member-deprecation", "member-deprecation --")

		assert.True(t, result.HasItem("--modern"))
		assert.False(t, result.HasItem("--old"))

		prefixRes := workspace.RunZshCompletion(t, "member-deprecation", "member-deprecation --o")

		assert.False(t, prefixRes.HasItem("--old"))
		assert.Equal(t, "member-deprecation --o", prefixRes.BufferTab1)
	})

	t.Run("deprecated subcommand excluded from commands", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "member-deprecation", "member-deprecation ")

		assert.True(t, result.HasItem("deploy"))
		assert.False(t, result.HasItem("legacy"))

		prefixRes := workspace.RunZshCompletion(t, "member-deprecation", "member-deprecation l")

		assert.False(t, prefixRes.HasItem("legacy"))
		assert.Equal(t, "member-deprecation l", prefixRes.BufferTab1)
	})
}

func TestZsh_AppDeprecatedCompletion(t *testing.T) {
	t.Parallel()

	workspace := setupAppDeprecation(t)

	result := workspace.RunZshCompletion(t, "app-deprecation", "app-deprecation ")

	assert.True(t, result.HasItem("deploy"))
}

func TestZsh_XORFlagSuppression(t *testing.T) {
	t.Parallel()

	workspace := setupFlagConstraints(t)

	t.Run("json suppresses yaml and table", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "flag-constraints", "flag-constraints --json --")

		assert.False(t, result.HasItem("--yaml"))
		assert.False(t, result.HasItem("--table"))
		assert.True(t, result.HasItem("--api-key"))
		assert.True(t, result.HasItem("--port"))
	})

	t.Run("yaml suppresses json and table", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "flag-constraints", "flag-constraints --yaml --")

		assert.False(t, result.HasItem("--json"))
		assert.False(t, result.HasItem("--table"))
		assert.True(t, result.HasItem("--api-key"))
		assert.True(t, result.HasItem("--port"))
	})
}

func TestZsh_NonRepeatableFlagSuppression(t *testing.T) {
	t.Parallel()

	workspace := setupFlagConstraints(t)

	t.Run("scalar flag is suppressed after consumption", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "flag-constraints", "flag-constraints --port 8080 --")

		assert.False(t, result.HasItem("--port"))
		assert.True(t, result.HasItem("--api-key"))
		assert.True(t, result.HasItem("--zones"))
	})

	t.Run("slice flag remains available after consumption", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "flag-constraints", "flag-constraints --zones us-east-1a --")

		assert.True(t, result.HasItem("--zones"))
		assert.True(t, result.HasItem("--port"))
	})
}

func TestZsh_RootFlagInheritanceAndPreSubcommandPlacement(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("inherited root flag completion after subcommand", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --pro")

		assert.True(t, result.HasItem("--profile"))
	})

	t.Run("pre-subcommand root flag affects subcommand predictor", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion --profile production exec ")

		assert.True(t, result.HasItem("api-prod-8a"))
		assert.True(t, result.HasItem("billing-prod-3b"))
		assert.True(t, result.HasItem("auth-prod-7c"))
		assert.False(t, result.HasItem("api-stage-alpha"))
	})
}

func TestZsh_ContextualPositionalPredictor(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("default profile and namespace pods", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion exec ")

		assert.True(t, result.HasItem("api-stage-alpha"))
		assert.True(t, result.HasItem("auth-stage-beta"))
		assert.False(t, result.HasItem("api-prod-8a"))
	})

	t.Run("database namespace pods without common prefix", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion exec --namespace database ")

		assert.True(t, result.HasItem("pg-stage-0"))
		assert.True(t, result.HasItem("redis-stage-0"))
		assert.False(t, result.HasItem("api-stage-alpha"))
	})
}

func TestZsh_TerminatorDashArgs(t *testing.T) {
	t.Parallel()

	workspace := setupTrailingArgsForwarding(t)

	assert.NoError(t, os.WriteFile(filepath.Join(workspace.WorkDir, "forwarded.txt"), []byte("fixture\n"), 0o600))

	t.Run("flags suppressed after double dash", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "trailing-args-forwarding", "trailing-args-forwarding test mypkg -- --")

		assert.False(t, result.HasItem("--verbose"))
		assert.False(t, result.HasItem("--help"))
	})

	t.Run("dash args predictor completes files", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "trailing-args-forwarding", "trailing-args-forwarding test mypkg -- forw")

		assert.Equal(t, "trailing-args-forwarding test mypkg -- forwarded.txt ", result.BufferTab1)
		assert.Zero(t, result.Messages)
		assert.True(t, result.HasItem("forwarded.txt"))
	})

	t.Run("raw args predictor completes files after overflow", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "trailing-args-forwarding", "trailing-args-forwarding exec mycontainer forw")

		assert.Equal(t, "trailing-args-forwarding exec mycontainer forwarded.txt ", result.BufferTab1)
		assert.Zero(t, result.Messages)
		assert.True(t, result.HasItem("forwarded.txt"))
	})

	t.Run("flags suppressed once raw mode is active", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "trailing-args-forwarding", "trailing-args-forwarding exec mycontainer extra -")

		assert.Equal(t, "trailing-args-forwarding exec mycontainer extra -", result.BufferTab1)
		assert.Zero(t, result.Messages)
		assert.False(t, result.HasItem("--verbose"))
		assert.False(t, result.HasItem("-v"))
	})
}

func TestZsh_HiddenFlags(t *testing.T) {
	t.Parallel()

	workspace := setupFlagPrimitives(t)

	result := workspace.RunZshCompletion(t, "flag-primitives", "flag-primitives --")

	assert.True(t, result.HasItem("--verbosity"))
	assert.True(t, result.HasItem("--debug"))
	assert.True(t, result.HasItem("--port"))
	assert.False(t, result.HasItem("--secret-key"), "hidden flag must not appear in completion candidates")
}

func TestZsh_DomainFilesystemTypes(t *testing.T) {
	t.Parallel()

	workspace := setupDomainTypes(t)

	err := os.WriteFile(filepath.Join(workspace.WorkDir, "sample.txt"), []byte("data"), 0o600)
	assert.NoError(t, err)

	err = os.Mkdir(filepath.Join(workspace.WorkDir, "output_dir"), 0o700)
	assert.NoError(t, err)

	t.Run("input file completion", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "domain-types", "domain-types --input-file ")

		assert.True(t, result.HasItem("sample.txt"))
	})

	t.Run("output dir completion", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "domain-types", "domain-types --output-dir ")

		assert.Equal(t, map[string][]string{"directories": {"output_dir/"}}, zshGroups(result))
	})
}

func TestZsh_Sidebands(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("merge flags disabled separates longhand and shorthand", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy -", "CONGA_MERGE_FLAGS=false")

		assert.NotZero(t, result.GroupItems("longhand flags"), "expected longhand flags group")
		assert.NotZero(t, result.GroupItems("shorthand flags"), "expected shorthand flags group")
		assert.Zero(t, result.GroupItems("flags"), "merged flags group must be empty when CONGA_MERGE_FLAGS=false")
	})

	t.Run("merge flags default merges all flags into flags group", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy -")

		assert.NotZero(t, result.GroupItems("flags"), "expected merged flags group")
		assert.Zero(t, result.GroupItems("longhand flags"), "longhand flags group must be empty under default merge")
	})

	t.Run("color disabled strips list colors", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion ", "NO_COLOR=1")

		assert.Equal(t, "", result.ListColors, "list colors must be empty when color is disabled via NO_COLOR")
	})
}

func TestZsh_ColonMultiParts(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("image repository prefixes", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --image ")

		expected := map[string][]string{"values": {"api-gateway:", "auth-service:", "billing-service:"}}
		assert.Equal(t, expected, zshGroups(result))
	})

	t.Run("image tags after repository prefix", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --image api-gateway:")

		expected := map[string][]string{"values": {"v3.1.0", "v3.2.0", "v3.2.1-rc1", "latest"}}
		assert.Equal(t, expected, zshGroups(result))
	})

	t.Run("unique tag prefix offers colon candidate", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --image api-gateway:v3.2.1-")

		assert.Equal(t, map[string][]string{"values": {"v3.2.1-rc1"}}, zshGroups(result))
		assert.Equal(t, "shell-completion deploy --image api-gateway:v3.2.1-rc1 ", result.BufferTab1)
	})
}

func TestZsh_DomainType_Region(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --region ")

	assert.True(t, result.HasItem("us-east-1"))
	assert.True(t, result.HasItem("eu-west-1"))
	assert.True(t, result.HasItem("ap-southeast-1"))
}

func TestZsh_EnumNarrowsDomainType(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("lists only the enum values", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --failover ")

		assert.True(t, result.HasItem("us-east-1"))
		assert.True(t, result.HasItem("eu-west-1"))
		assert.False(t, result.HasItem("ap-southeast-1"), "a value outside the enum must not be offered")
		assert.Equal(t, "shell-completion deploy --failover ", result.BufferTab1)
	})

	t.Run("completes a unique enum value", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --failover e")

		assert.True(t, result.HasItem("eu-west-1"))
		assert.Equal(t, "shell-completion deploy --failover eu-west-1 ", result.BufferTab1)
	})

	t.Run("offers nothing for a type value outside the enum", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --failover a")

		assert.False(t, result.HasItem("ap-southeast-1"), "a value outside the enum must not be offered")
		assert.Equal(t, "shell-completion deploy --failover a", result.BufferTab1)
	})
}

func TestZsh_MapValueCompletesFromValueType(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("offers nothing before the equals sign", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --zones ap")

		assert.Zero(t, result.RawItems)
		assert.Equal(t, "shell-completion deploy --zones ap", result.BufferTab1)
	})

	// zsh lists the candidates by their display, the value without "key=".
	t.Run("lists the value type's candidates after key=", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --zones api=")

		assert.True(t, result.HasItem("us-east-1"))
		assert.True(t, result.HasItem("eu-west-1"))
		assert.True(t, result.HasItem("ap-southeast-1"))
		assert.Equal(t, "shell-completion deploy --zones api=", result.BufferTab1)
	})

	t.Run("completes a unique value", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --zones api=e")

		assert.True(t, result.HasItem("eu-west-1"))
		assert.Equal(t, "shell-completion deploy --zones api=eu-west-1 ", result.BufferTab1)
	})
}

func TestZsh_EnumNarrowsSegmentedType(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("lists the repositories that lead to an enum value", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --base-image ")

		assert.True(t, result.HasItem("api-gateway:"))
		assert.True(t, result.HasItem("auth-service:"))
		assert.False(t, result.HasItem("billing-service:"), "a repository with no enum value must not be offered")
	})

	t.Run("completes a leading segment without a space", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --base-image ap")

		assert.True(t, result.HasItem("api-gateway:"))
		assert.Equal(t, "shell-completion deploy --base-image api-gateway:", result.BufferTab1)
	})

	t.Run("completes the enum value at the last segment", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion deploy --base-image auth-service:")

		assert.True(t, result.HasItem("v1.2.0"))
		assert.False(t, result.HasItem("v1.1.0"), "a tag outside the enum must not be offered")
		assert.Equal(t, "shell-completion deploy --base-image auth-service:v1.2.0 ", result.BufferTab1)
	})
}

func TestZsh_ContainerExclusion(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion exec --container ")

	assert.True(t, result.HasItem("app"))
	assert.True(t, result.HasItem("cache"))
	assert.False(t, result.HasItem("istio-proxy"), "excluded container must not be suggested")
}

func TestZsh_PredictorSDK_Combinators(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)

	t.Run("rich items sink completion", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion logs --sink ")

		assert.Equal(t, map[string][]string{"sinks": {"stdout (console)", "file", "syslog"}}, zshGroups(result))
	})

	t.Run("prefix and suffix combinators", func(t *testing.T) {
		t.Parallel()

		bucketResult := workspace.RunZshCompletion(t, "shell-completion", "shell-completion logs --bucket ")
		assert.Equal(t, map[string][]string{"values": {"logs-primary", "logs-replica"}}, zshGroups(bucketResult))

		collectorResult := workspace.RunZshCompletion(t, "shell-completion", "shell-completion logs --collector ")
		assert.Equal(t, map[string][]string{"values": {"collector-a", "collector-b"}}, zshGroups(collectorResult))
	})

	t.Run("flagvalues deduplication on mute slice", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "shell-completion", "shell-completion logs --mute api,")

		assert.Equal(t, map[string][]string{"values": {"auth", "billing", "frontend"}}, zshGroups(result))
	})
}

func TestZsh_ModularPredictors(t *testing.T) {
	t.Parallel()

	workspace := setupModularPredictors(t)

	t.Run("subcommands discovery", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "modular-predictors", "modular-predictors ")

		assert.True(t, result.HasItem("system"))
		assert.True(t, result.HasItem("network"))
		assert.True(t, result.HasItem("completion"))
	})

	t.Run("system kill signals", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "modular-predictors", "modular-predictors system kill --signal ")

		assert.True(t, result.HasItem("SIGTERM"))
		assert.True(t, result.HasItem("TERM"))
		assert.True(t, result.HasItem("15"))
		assert.True(t, result.HasItem("SIGKILL"))
		assert.True(t, result.HasItem("KILL"))
		assert.True(t, result.HasItem("9"))
	})

	t.Run("network subcommands", func(t *testing.T) {
		t.Parallel()

		result := workspace.RunZshCompletion(t, "modular-predictors", "modular-predictors network ")

		assert.True(t, result.HasItem("probe"))
		assert.True(t, result.HasItem("scan"))
		assert.True(t, result.HasItem("serve"))
	})
}
