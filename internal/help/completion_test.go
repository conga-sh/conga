//nolint:testpackage // white-box: injects a deterministic shell detector into the unexported footer renderer
package help

import (
	"os"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga/internal/completion"
	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/internal/termwidth"
)

var (
	// Golden completion fragments, per-shell screens, and deprecation-banner screen for TestHelpArgv0Resolution.
	//go:embed testdata/argv0_completion_flag_footer.golden
	goldenArgv0CompletionFlagFooter string

	//go:embed testdata/argv0_completion_flag_format.golden
	goldenArgv0CompletionFlagFormat string

	//go:embed testdata/argv0_completion_flag_instructions.golden
	goldenArgv0CompletionFlagInstructions string

	//go:embed testdata/argv0_completion_footer.golden
	goldenArgv0CompletionFooter string

	//go:embed testdata/argv0_completion_format.golden
	goldenArgv0CompletionFormat string

	//go:embed testdata/argv0_completion_instructions.golden
	goldenArgv0CompletionInstructions string

	//go:embed testdata/argv0_deprecation_banner.golden
	goldenArgv0DeprecationBanner string

	// Golden per-shell completion instructions and the pinned per-shell screen.
	//go:embed testdata/completion_instructions_zsh.golden
	goldenCompletionInstructionsZsh string

	//go:embed testdata/completion_screen_per_shell.golden
	goldenCompletionScreenPerShell string

	// Golden bare completion footers for the detected shell and the help-disabled cases.
	//go:embed testdata/footer_current_shell.golden
	goldenFooterCurrentShell string

	//go:embed testdata/footer_help_disabled_detected.golden
	goldenFooterHelpDisabledDetected string

	//go:embed testdata/footer_help_disabled_undetected.golden
	goldenFooterHelpDisabledUndetected string

	//go:embed testdata/footer_supported_shells.golden
	goldenFooterSupportedShells string
)

// renderFooterWithDefaultWidth renders the generic completion footer at the
// engine default width so assertions stay independent of the invoking
// terminal.
func renderFooterWithDefaultWidth(cmdChain []*spec.Command, useFlag bool, detect func() (completion.CurrentShell, bool)) string {
	return RenderCompletionFooter(cmdChain, useFlag, detect, termwidth.Default)
}

func TestRenderCompletionFooter_Generic(t *testing.T) {
	t.Parallel()

	t.Run("empty command chain renders nothing", func(t *testing.T) {
		t.Parallel()

		formatted := renderFooterWithDefaultWidth(nil, false, func() (completion.CurrentShell, bool) {
			return completion.CurrentShell{}, false
		})

		assert.Equal(t, "", formatted)
	})

	t.Run("lists supported shells", func(t *testing.T) {
		t.Parallel()

		root := &spec.Command{Name: "myapp"}
		leaf := &spec.Command{Name: "completion", IsCompletionCmd: true}

		formatted := renderFooterWithDefaultWidth([]*spec.Command{root, leaf}, false, func() (completion.CurrentShell, bool) {
			return completion.CurrentShell{}, false
		})

		assert.Equal(t, goldenFooterSupportedShells, formatted)
	})

	t.Run("static fallback pointer when shell undetected", func(t *testing.T) {
		t.Parallel()

		root := &spec.Command{Name: "myapp"}
		leaf := &spec.Command{Name: "completion", IsCompletionCmd: true}

		formatted := renderFooterWithDefaultWidth([]*spec.Command{root, leaf}, false, func() (completion.CurrentShell, bool) {
			return completion.CurrentShell{}, false
		})

		assert.Equal(t, goldenFooterSupportedShells, formatted)
	})

	t.Run("current shell now section when detected", func(t *testing.T) {
		t.Parallel()

		root := &spec.Command{Name: "myapp"}
		leaf := &spec.Command{Name: "completion", IsCompletionCmd: true}

		formatted := renderFooterWithDefaultWidth([]*spec.Command{root, leaf}, false, func() (completion.CurrentShell, bool) {
			return completion.CurrentShell{Shell: completion.ShellZsh, ExecPath: "/bin/zsh"}, true
		})

		assert.Equal(t, goldenFooterCurrentShell, formatted)
	})

	t.Run("suppresses help pointer when help flag disabled and shell undetected", func(t *testing.T) {
		t.Parallel()

		root := &spec.Command{Name: "myapp"}
		disabled := &spec.Command{Name: "completion", IsCompletionCmd: true, DisableHelp: true}

		formatted := renderFooterWithDefaultWidth([]*spec.Command{root, disabled}, false, func() (completion.CurrentShell, bool) {
			return completion.CurrentShell{}, false
		})

		assert.Equal(t, goldenFooterHelpDisabledUndetected, formatted)
	})

	t.Run("suppresses help pointer when help flag disabled and shell detected", func(t *testing.T) {
		t.Parallel()

		root := &spec.Command{Name: "myapp"}
		disabled := &spec.Command{Name: "completion", IsCompletionCmd: true, DisableHelp: true}

		formatted := renderFooterWithDefaultWidth([]*spec.Command{root, disabled}, false, func() (completion.CurrentShell, bool) {
			return completion.CurrentShell{Shell: completion.ShellZsh, ExecPath: "/bin/zsh"}, true
		})

		assert.Equal(t, goldenFooterHelpDisabledDetected, formatted)
	})
}

func TestEnableInstructionsSection_PerShell(t *testing.T) {
	// The zsh setup steps depend on HOMEBREW_PREFIX.
	t.Setenv("HOMEBREW_PREFIX", "")

	root := &spec.Command{Name: "myapp"}
	leaf := &spec.Command{Name: "completion", IsCompletionCmd: true, Shell: "zsh"}

	formatted := RenderCompletionInstructions(leaf.Shell, leaf.IsCompletionFlag, invokedName([]*spec.Command{root, leaf}))

	assert.Equal(t, goldenCompletionInstructionsZsh, formatted)
}

func TestFormat_CompletionDescriptionOverride(t *testing.T) {
	t.Parallel()

	root := &spec.Command{Name: "myapp"}
	leaf := &spec.Command{Name: "completion", Summary: "Generate shell completion scripts", IsCompletionCmd: true, Shell: "zsh"}

	formatted := Format([]*spec.Command{root, leaf})

	assert.Equal(t, goldenCompletionScreenPerShell, formatted)
}

func TestFormat_CompletionPerShellPinsUsageAndOmitsArgs(t *testing.T) {
	t.Parallel()

	root := &spec.Command{Name: "myapp"}
	leaf := &spec.Command{
		Name:            "completion",
		Summary:         "Generate shell completion scripts",
		IsCompletionCmd: true,
		Shell:           "zsh",
		Args:            []*spec.Arg{{Name: "<shell>", Help: "Target shell name"}},
	}

	formatted := Format([]*spec.Command{root, leaf})

	assert.Equal(t, goldenCompletionScreenPerShell, formatted)
}

//nolint:paralleltest // Mutates global os.Args for invocation name testing.
func TestHelpArgv0Resolution(t *testing.T) {
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	os.Args = []string{"/usr/local/bin/custom-bin"}

	t.Setenv("HOMEBREW_PREFIX", "")

	root := &spec.Command{Name: "default-app"}

	t.Run("generic completion footer uses argv0 binary name", func(t *testing.T) {
		leaf := &spec.Command{Name: "completion", IsCompletionCmd: true}

		formatted := renderFooterWithDefaultWidth([]*spec.Command{root, leaf}, false, func() (completion.CurrentShell, bool) {
			return completion.CurrentShell{}, false
		})

		assert.Equal(t, goldenArgv0CompletionFooter, formatted)
	})

	t.Run("flag-style generic completion footer uses argv0 binary name", func(t *testing.T) {
		leaf := &spec.Command{Name: "completion", IsCompletionCmd: true, IsCompletionFlag: true}

		formatted := renderFooterWithDefaultWidth([]*spec.Command{root, leaf}, true, func() (completion.CurrentShell, bool) {
			return completion.CurrentShell{}, false
		})

		assert.Equal(t, goldenArgv0CompletionFlagFooter, formatted)
	})

	t.Run("per-shell instructions use argv0 binary name", func(t *testing.T) {
		leaf := &spec.Command{Name: "completion", IsCompletionCmd: true, Shell: "zsh"}

		formatted := RenderCompletionInstructions(leaf.Shell, leaf.IsCompletionFlag, invokedName([]*spec.Command{root, leaf}))

		assert.Equal(t, goldenArgv0CompletionInstructions, formatted)
	})

	t.Run("flag-style per-shell instructions use argv0 binary name", func(t *testing.T) {
		leaf := &spec.Command{Name: "completion", IsCompletionCmd: true, IsCompletionFlag: true, Shell: "zsh"}

		formatted := RenderCompletionInstructions(leaf.Shell, leaf.IsCompletionFlag, invokedName([]*spec.Command{root, leaf}))

		assert.Equal(t, goldenArgv0CompletionFlagInstructions, formatted)
	})

	t.Run("format per-shell usage pins argv0 binary name", func(t *testing.T) {
		leaf := &spec.Command{
			Name:            "completion",
			Summary:         "Generate shell completion scripts",
			IsCompletionCmd: true,
			Shell:           "zsh",
			Args:            []*spec.Arg{{Name: "<shell>", Help: "Target shell name"}},
		}

		formatted := Format([]*spec.Command{root, leaf})

		assert.Equal(t, goldenArgv0CompletionFormat, formatted)
	})

	t.Run("format flag-style per-shell usage pins argv0 binary name", func(t *testing.T) {
		leaf := &spec.Command{
			Name:             "completion",
			Summary:          "Generate shell completion scripts",
			IsCompletionCmd:  true,
			IsCompletionFlag: true,
			Shell:            "zsh",
			Args:             []*spec.Arg{{Name: "<shell>", Help: "Target shell name"}},
		}

		formatted := Format([]*spec.Command{root, leaf})

		assert.Equal(t, goldenArgv0CompletionFlagFormat, formatted)
	})

	t.Run("root command usage synopsis uses the configured command name", func(t *testing.T) {
		synopsis := Synopsis([]*spec.Command{root})

		assert.Equal(t, "Usage:\n  default-app", synopsis)
	})

	t.Run("deprecation banner uses the configured command name", func(t *testing.T) {
		depRoot := &spec.Command{Name: "default-app", Deprecated: "use new-cli instead"}

		formatted := Format([]*spec.Command{depRoot})

		assert.Equal(t, goldenArgv0DeprecationBanner, formatted)
	})

	t.Run("completion screen hint keeps the argv0 binary name", func(t *testing.T) {
		leaf := &spec.Command{Name: "completion", IsCompletionCmd: true}

		hint := Hint([]*spec.Command{root, leaf})

		assert.Equal(t, "Run 'custom-bin completion --help' for more information.", hint)
	})

	t.Run("non-completion screen hint uses the configured command name", func(t *testing.T) {
		leaf := &spec.Command{Name: "deploy"}

		hint := Hint([]*spec.Command{root, leaf})

		assert.Equal(t, "Run 'default-app deploy --help' for more information.", hint)
	})
}
