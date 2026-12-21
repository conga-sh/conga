package help_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/help"
	"github.com/conga-sh/conga/internal/spec"
)

func TestFormat_DashArgsHelpRendersAfterPositionals(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:     "wrap",
		Args:     []*spec.Arg{{Name: "<tool>", Required: true, Help: "Tool to run"}},
		DashArgs: &spec.DashArgs{Name: "[-- <args...>]", Help: "Arguments passed to the tool"},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatTrailingDashArgsAfterPositionals, formatted)
}

func TestFormat_RawArgsHelpUsesNameTag(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:    "exec",
		RawArgs: &spec.RawArgs{Name: "[command...]", Help: "Command and its arguments"},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatTrailingRawArgs, formatted)
}

func TestFormat_CollectorWithoutHelpHasNoArgumentsSection(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:     "wrap",
		DashArgs: &spec.DashArgs{Name: "[-- <args...>]"},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatTrailingCollectorNoArguments, formatted)
}

func TestFormat_BranchDashArgsHelpRendersArgumentsSection(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:        "tool",
		IsRunnable:  true,
		Subcommands: []*spec.Command{{Name: "build", Summary: "Build the project"}},
		DashArgs:    &spec.DashArgs{Name: "[-- <args...>]", Help: "Arguments for the default action"},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatTrailingBranchDashArgs, formatted)
}
