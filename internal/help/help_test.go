package help_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga/internal/help"
	"github.com/conga-sh/conga/internal/spec"
)

var (
	// Golden rendered help screens and sections for internal/help tests.
	//go:embed testdata/builtin_rows.golden
	goldenBuiltinRows string

	//go:embed testdata/format_all_flags_sectioned.golden
	goldenFormatAllFlagsSectioned string

	//go:embed testdata/format_arg_enum_hint.golden
	goldenFormatArgEnumHint string

	//go:embed testdata/format_arg_enum_hint_suppressed.golden
	goldenFormatArgEnumHintSuppressed string

	//go:embed testdata/format_arg_token_author_brackets.golden
	goldenFormatArgTokenAuthorBrackets string

	//go:embed testdata/format_arg_token_bracketed_slice.golden
	goldenFormatArgTokenBracketedSlice string

	//go:embed testdata/format_arg_token_optional_map.golden
	goldenFormatArgTokenOptionalMap string

	//go:embed testdata/format_arg_token_optional_scalar.golden
	goldenFormatArgTokenOptionalScalar string

	//go:embed testdata/format_arg_token_optional_slice.golden
	goldenFormatArgTokenOptionalSlice string

	//go:embed testdata/format_arg_token_required_scalar.golden
	goldenFormatArgTokenRequiredScalar string

	//go:embed testdata/format_arg_token_required_slice.golden
	goldenFormatArgTokenRequiredSlice string

	//go:embed testdata/format_basic.golden
	goldenFormatBasic string

	//go:embed testdata/format_bool_default_false.golden
	goldenFormatBoolDefaultFalse string

	//go:embed testdata/format_bool_default_true.golden
	goldenFormatBoolDefaultTrue string

	//go:embed testdata/format_bool_default_zero.golden
	goldenFormatBoolDefaultZero string

	//go:embed testdata/format_builtin_omits_completion.golden
	goldenFormatBuiltinOmitsCompletion string

	//go:embed testdata/format_builtin_omits_help.golden
	goldenFormatBuiltinOmitsHelp string

	//go:embed testdata/format_builtin_omits_version.golden
	goldenFormatBuiltinOmitsVersion string

	//go:embed testdata/format_builtin_omits_why.golden
	goldenFormatBuiltinOmitsWhy string

	//go:embed testdata/format_builtin_shadow_alias.golden
	goldenFormatBuiltinShadowAlias string

	//go:embed testdata/format_builtin_subcommands_omit_completion.golden
	goldenFormatBuiltinSubcommandsOmitCompletion string

	//go:embed testdata/format_default_reference.golden
	goldenFormatDefaultReference string

	//go:embed testdata/format_deprecation_nested.golden
	goldenFormatDeprecationNested string

	//go:embed testdata/format_deprecation_root.golden
	goldenFormatDeprecationRoot string

	//go:embed testdata/format_deprecation_subcommand.golden
	goldenFormatDeprecationSubcommand string

	//go:embed testdata/format_empty_help_cell.golden
	goldenFormatEmptyHelpCell string

	//go:embed testdata/format_examples.golden
	goldenFormatExamples string

	//go:embed testdata/format_examples_omitted.golden
	goldenFormatExamplesOmitted string

	//go:embed testdata/format_features_section.golden
	goldenFormatFeaturesSection string

	//go:embed testdata/format_features_section_absent_without_features.golden
	goldenFormatFeaturesSectionAbsentWithoutFeatures string

	//go:embed testdata/format_features_section_env_hints.golden
	goldenFormatFeaturesSectionEnvHints string

	//go:embed testdata/format_features_section_subcommand.golden
	goldenFormatFeaturesSectionSubcommand string

	//go:embed testdata/format_flag_deprecation_marker.golden
	goldenFormatFlagDeprecationMarker string

	//go:embed testdata/format_flag_value_default_formatting.golden
	goldenFormatFlagValueDefaultFormatting string

	//go:embed testdata/format_footer_omitted.golden
	goldenFormatFooterOmitted string

	//go:embed testdata/format_global_flags_root.golden
	goldenFormatGlobalFlagsRoot string

	//go:embed testdata/format_global_flags_subcommand.golden
	goldenFormatGlobalFlagsSubcommand string

	//go:embed testdata/format_global_flags_user_subcommand.golden
	goldenFormatGlobalFlagsUserSubcommand string

	//go:embed testdata/format_group_and_deprecated_member.golden
	goldenFormatGroupAndDeprecatedMember string

	//go:embed testdata/format_group_and_names_other.golden
	goldenFormatGroupAndNamesOther string

	//go:embed testdata/format_group_hint_all_hidden.golden
	goldenFormatGroupHintAllHidden string

	//go:embed testdata/format_group_hint_follows_enum.golden
	goldenFormatGroupHintFollowsEnum string

	//go:embed testdata/format_group_hint_global_flags.golden
	goldenFormatGroupHintGlobalFlags string

	//go:embed testdata/format_group_hint_hidden_member.golden
	goldenFormatGroupHintHiddenMember string

	//go:embed testdata/format_group_hint_shadowed_builtin.golden
	goldenFormatGroupHintShadowedBuiltin string

	//go:embed testdata/format_group_oneof_no_hint.golden
	goldenFormatGroupOneofNoHint string

	//go:embed testdata/format_group_shows_both_hints.golden
	goldenFormatGroupShowsBothHints string

	//go:embed testdata/format_group_xor_deprecated_member.golden
	goldenFormatGroupXorDeprecatedMember string

	//go:embed testdata/format_group_xor_names_every_other.golden
	goldenFormatGroupXorNamesEveryOther string

	//go:embed testdata/format_group_xor_names_other.golden
	goldenFormatGroupXorNamesOther string

	//go:embed testdata/format_help_and_version_last.golden
	goldenFormatHelpAndVersionLast string

	//go:embed testdata/format_help_footer_root.golden
	goldenFormatHelpFooterRoot string

	//go:embed testdata/format_help_footer_subcommand.golden
	goldenFormatHelpFooterSubcommand string

	//go:embed testdata/format_help_vars_default.golden
	goldenFormatHelpVarsDefault string

	//go:embed testdata/format_help_vars_enum.golden
	goldenFormatHelpVarsEnum string

	//go:embed testdata/format_help_vars_env.golden
	goldenFormatHelpVarsEnv string

	//go:embed testdata/format_help_vars_items.golden
	goldenFormatHelpVarsItems string

	//go:embed testdata/format_help_vars_per_hint.golden
	goldenFormatHelpVarsPerHint string

	//go:embed testdata/format_help_vars_range.golden
	goldenFormatHelpVarsRange string

	//go:embed testdata/format_help_vars_unreferenced.golden
	goldenFormatHelpVarsUnreferenced string

	//go:embed testdata/format_implicit_default_marker.golden
	goldenFormatImplicitDefaultMarker string

	//go:embed testdata/format_metavar_fallback.golden
	goldenFormatMetavarFallback string

	//go:embed testdata/format_metavar_from_type.golden
	goldenFormatMetavarFromType string

	//go:embed testdata/format_no_deprecation_banner.golden
	goldenFormatNoDeprecationBanner string

	//go:embed testdata/format_no_global_flags_completion.golden
	goldenFormatNoGlobalFlagsCompletion string

	//go:embed testdata/format_no_global_flags_help.golden
	goldenFormatNoGlobalFlagsHelp string

	//go:embed testdata/format_no_global_flags_version.golden
	goldenFormatNoGlobalFlagsVersion string

	//go:embed testdata/format_oneof_deprecated_member_in_flags.golden
	goldenFormatOneofDeprecatedMemberInFlags string

	//go:embed testdata/format_positional_constraint_hints.golden
	goldenFormatPositionalConstraintHints string

	//go:embed testdata/format_required_flag_placeholder.golden
	goldenFormatRequiredFlagPlaceholder string

	//go:embed testdata/format_required_flags_in_usage_line.golden
	goldenFormatRequiredFlagsInUsageLine string

	//go:embed testdata/format_sectioned_config_file_flag.golden
	goldenFormatSectionedConfigFileFlag string

	//go:embed testdata/format_sectioned_global_flags.golden
	goldenFormatSectionedGlobalFlags string

	//go:embed testdata/format_subcommand_deprecation_marker.golden
	goldenFormatSubcommandDeprecationMarker string

	//go:embed testdata/format_table_alignment_narrow.golden
	goldenFormatTableAlignmentNarrow string

	//go:embed testdata/format_table_alignment_wide.golden
	goldenFormatTableAlignmentWide string

	//go:embed testdata/format_trailing_branch_dash_args.golden
	goldenFormatTrailingBranchDashArgs string

	//go:embed testdata/format_trailing_collector_no_arguments.golden
	goldenFormatTrailingCollectorNoArguments string

	//go:embed testdata/format_trailing_dash_args_after_positionals.golden
	goldenFormatTrailingDashArgsAfterPositionals string

	//go:embed testdata/format_trailing_raw_args.golden
	goldenFormatTrailingRawArgs string

	//go:embed testdata/format_type_provided_help.golden
	goldenFormatTypeProvidedHelp string

	//go:embed testdata/format_user_help_version_last.golden
	goldenFormatUserHelpVersionLast string

	//go:embed testdata/format_version_without_version_string.golden
	goldenFormatVersionWithoutVersionString string

	//go:embed testdata/format_whitespace_description.golden
	goldenFormatWhitespaceDescription string

	//go:embed testdata/format_why_json_formats.golden
	goldenFormatWhyJSONFormats string

	//go:embed testdata/format_why_leaf_inherits_formats.golden
	goldenFormatWhyLeafInheritsFormats string

	//go:embed testdata/format_width_stacks_boundary.golden
	goldenFormatWidthStacksBoundary string

	//go:embed testdata/format_width_stacks_labels.golden
	goldenFormatWidthStacksLabels string

	//go:embed testdata/format_width_wraps_cells.golden
	goldenFormatWidthWrapsCells string

	//go:embed testdata/format_width_wraps_description.golden
	goldenFormatWidthWrapsDescription string

	//go:embed testdata/format_with_completion_hooks_generic.golden
	goldenFormatWithCompletionHooksGeneric string

	//go:embed testdata/format_with_completion_hooks_per_shell.golden
	goldenFormatWithCompletionHooksPerShell string

	//go:embed testdata/format_with_completion_hooks_regular.golden
	goldenFormatWithCompletionHooksRegular string

	//go:embed testdata/format_wrap_hint_group_intact.golden
	goldenFormatWrapHintGroupIntact string

	//go:embed testdata/format_wrap_multiline_inline.golden
	goldenFormatWrapMultilineInline string

	//go:embed testdata/format_wrap_multiline_leading_blank.golden
	goldenFormatWrapMultilineLeadingBlank string

	//go:embed testdata/format_wrap_multiline_stacked.golden
	goldenFormatWrapMultilineStacked string

	//go:embed testdata/format_wrap_multiline_wrapped.golden
	goldenFormatWrapMultilineWrapped string

	//go:embed testdata/sectioned_flags.golden
	goldenSectionedFlags string

	//go:embed testdata/sectioned_subcommands.golden
	goldenSectionedSubcommands string

	//go:embed testdata/unsectioned_flags.golden
	goldenUnsectionedFlags string
)

type ExistingFile string

type ExistingDir string

type HTTPMethod string

type Port uint16

// ByteSize implements Help() with a pointer receiver to exercise the
// pointer-receiver detection path.
type ByteSize int64

func (b *ByteSize) Help() string { return "Byte size (e.g., 10MB, 500KiB, 2GB)" }

// SelfDescribing implements Help() with a value receiver.
type SelfDescribing string

func (s SelfDescribing) Help() string { return "A self-describing value" }

// PlainType does not implement Help().
type PlainType string

// TestFormat_MetavarFromType verifies that value slots derive their metavar
// from the flag's type (never its name): smart-cased named types, Go-kind
// metavars for anonymous primitives, and element-type metavars for slices.
func TestFormat_MetavarFromType(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "types",
		Flags: []*spec.Flag{
			{Name: "net-port", TargetType: reflect.TypeFor[Port]()},
			{Name: "input", TargetType: reflect.TypeFor[ExistingFile]()},
			{Name: "output", TargetType: reflect.TypeFor[ExistingDir]()},
			{Name: "method", TargetType: reflect.TypeFor[HTTPMethod]()},
			{Name: "retries", TargetType: reflect.TypeFor[int]()},
			{Name: "name", TargetType: reflect.TypeFor[string]()},
			{Name: "enable", TargetType: reflect.TypeFor[bool](), IsBool: true},
			{Name: "ports", IsSlice: true, TargetType: reflect.TypeFor[[]Port]()},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatMetavarFromType, formatted)
}

func TestFormat_MetavarFallbackForUnknownType(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "unknown",
		Flags: []*spec.Flag{
			{Name: "widget"},
			{Name: "blob", TargetType: reflect.TypeFor[struct{ Any string }]()},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatMetavarFallback, formatted)
}

// TestFormat_WhyFlagFormats verifies that the built-in --why row advertises a
// value slot and format list only when the app enabled the JSON output format,
// and that the advertised formats are read from the chain root so synthesized
// leaf commands (e.g. the completion help screen) inherit them.
func TestFormat_WhyFlagFormats(t *testing.T) {
	t.Parallel()

	t.Run("plain toggle without WhyJSON", func(t *testing.T) {
		t.Parallel()

		formatted := help.Format([]*spec.Command{{Name: "app"}})

		assert.Equal(t, goldenBuiltinRows, formatted)
	})

	t.Run("value slot and format list with WhyJSON", func(t *testing.T) {
		t.Parallel()

		formatted := help.Format([]*spec.Command{{Name: "app", WhyJSONEnabled: true}})

		assert.Equal(t, goldenFormatWhyJSONFormats, formatted)
	})

	t.Run("leaf without WhyJSON inherits the root formats", func(t *testing.T) {
		t.Parallel()

		root := &spec.Command{Name: "app", WhyJSONEnabled: true}
		leaf := &spec.Command{Name: "completion"}

		formatted := help.Format([]*spec.Command{root, leaf})

		assert.Equal(t, goldenFormatWhyLeafInheritsFormats, formatted)
	})
}

// TestFormat_BuiltinVisibilityToggles verifies each built-in flag row is
// gated by its command toggle at the renderer level, so an unpropagated
// app-wide option cannot leak a row into the Flags section.
func TestFormat_BuiltinVisibilityToggles(t *testing.T) {
	t.Parallel()

	t.Run("renders every builtin row by default", func(t *testing.T) {
		t.Parallel()

		formatted := help.Format([]*spec.Command{{Name: "app"}})

		assert.Equal(t, goldenBuiltinRows, formatted)
	})

	t.Run("omits help row when help is disabled", func(t *testing.T) {
		t.Parallel()

		formatted := help.Format([]*spec.Command{{Name: "app", DisableHelp: true}})

		assert.Equal(t, goldenFormatBuiltinOmitsHelp, formatted)
	})

	t.Run("omits version row when version is disabled", func(t *testing.T) {
		t.Parallel()

		formatted := help.Format([]*spec.Command{{Name: "app", DisableVersion: true}})

		assert.Equal(t, goldenFormatBuiltinOmitsVersion, formatted)
	})

	t.Run("omits why row when why is disabled", func(t *testing.T) {
		t.Parallel()

		formatted := help.Format([]*spec.Command{{Name: "app", DisableWhy: true}})

		assert.Equal(t, goldenFormatBuiltinOmitsWhy, formatted)
	})

	t.Run("omits completion row when completion is disabled", func(t *testing.T) {
		t.Parallel()

		formatted := help.Format([]*spec.Command{{Name: "app", DisableCompletion: true}})

		assert.Equal(t, goldenFormatBuiltinOmitsCompletion, formatted)
	})

	t.Run("omits completion row on a command with user subcommands", func(t *testing.T) {
		t.Parallel()

		root := &spec.Command{
			Name:        "app",
			Subcommands: []*spec.Command{{Name: "deploy"}},
		}

		formatted := help.Format([]*spec.Command{root})

		assert.Equal(t, goldenFormatBuiltinSubcommandsOmitCompletion, formatted)
	})
}

// TestFormat_TypeProvidedHelpFallback verifies that flags without an explicit
// help tag inherit the default help text contributed by their value type: an
// explicit tag always wins, pointer and value Help() receivers are both
// detected, slices unwrap to their element type, and the built-in time.Duration
// special case renders a format hint.
func TestFormat_TypeProvidedHelpFallback(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "typed",
		Flags: []*spec.Flag{
			{Name: "size", TargetType: reflect.TypeFor[ByteSize]()},
			{Name: "label", TargetType: reflect.TypeFor[SelfDescribing]()},
			{Name: "sizes", IsSlice: true, TargetType: reflect.TypeFor[[]ByteSize]()},
			{Name: "timeout", TargetType: reflect.TypeFor[time.Duration]()},
			{Name: "plain", TargetType: reflect.TypeFor[PlainType]()},
			{Name: "explicit", Help: "Custom text", TargetType: reflect.TypeFor[ByteSize]()},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatTypeProvidedHelp, formatted)
}

func TestHelpFormatting_Basic(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:    "testapp",
		Summary: "A test CLI application",
		Flags: []*spec.Flag{
			{
				Name:    "verbose",
				Short:   'v',
				Help:    "Verbose logging",
				IsBool:  true,
				Default: "false",
			},
			{
				Name:        "port",
				Short:       'p',
				Help:        "Server port",
				Default:     "8080",
				Placeholder: "PORT",
				EnvVars:     []string{"TESTAPP_PORT"},
			},
		},
		Args: []*spec.Arg{
			{
				Name:     "<target>",
				Help:     "Target host",
				Required: true,
			},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatBasic, formatted)
}

func TestFormat_RequiredFlagsInUsageLine(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:    "deploy",
		Summary: "Deploy subcommand",
		Flags: []*spec.Flag{
			{
				Name:       "target",
				Help:       "Deploy target",
				TargetType: reflect.TypeFor[string](),
				Required:   true,
				Handle:     testContainerHandle{},
			},
			{
				Name:       "profile",
				Help:       "Build profile",
				TargetType: reflect.TypeFor[string](),
				Required:   true,
				Handle:     testContainerHandle{},
			},
			{
				Name:    "replicas",
				Help:    "Replica count",
				Default: "1",
			},
		},
		Args: []*spec.Arg{
			{
				Name:     "<name>",
				Help:     "Deployment name",
				Required: true,
			},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatRequiredFlagsInUsageLine, formatted)
}

func TestFormat_RequiredFlagPlaceholderInUsageLine(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:    "server",
		Summary: "Server subcommand",
		Flags: []*spec.Flag{
			{
				Name:        "server-port",
				Help:        "Server port",
				Placeholder: "PORT",
				TargetType:  reflect.TypeFor[int](),
				Required:    true,
				Handle:      testContainerHandle{},
			},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatRequiredFlagPlaceholder, formatted)
}

// TestFormat_TableAlignmentCountsCells verifies that column widths are
// measured in terminal cells, so multi-byte narrow labels do not push the help
// column and wide labels keep it aligned.
func TestFormat_TableAlignmentCountsCells(t *testing.T) {
	t.Parallel()

	t.Run("narrow multi-byte label", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name: "app",
			Args: []*spec.Arg{
				{Name: "<café>", Help: "Coffee", Required: true},
				{Name: "<ab>", Help: "Short", Required: true},
			},
		}

		formatted := help.Format([]*spec.Command{cmd})

		assert.Equal(t, goldenFormatTableAlignmentNarrow, formatted)
	})

	t.Run("wide label", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name: "app",
			Args: []*spec.Arg{
				{Name: "<界面>", Help: "Wide label", Required: true},
				{Name: "<ab>", Help: "Short", Required: true},
			},
		}

		formatted := help.Format([]*spec.Command{cmd})

		assert.Equal(t, goldenFormatTableAlignmentWide, formatted)
	})
}

// TestFormat_EmptyHelpCellHasNoTrailingWhitespace verifies that a table row
// with an empty help cell ends at its label: no padding is emitted when there
// is nothing to align.
func TestFormat_EmptyHelpCellHasNoTrailingWhitespace(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "app",
		Subcommands: []*spec.Command{
			{Name: "empty"},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatEmptyHelpCell, formatted)
}

// TestFormat_WrapPreservesMultilineCells pins that table cells keep explicit
// line breaks, blank lines, and continuation indentation in both inline and
// stacked layouts.
func TestFormat_WrapPreservesMultilineCells(t *testing.T) {
	t.Parallel()

	t.Run("inline cell indents continuation lines", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name:              "app",
			DisableHelp:       true,
			DisableVersion:    true,
			DisableWhy:        true,
			DisableCompletion: true,
			Flags: []*spec.Flag{
				{Name: "alpha", Help: "First line.\nSecond line.", IsBool: true},
			},
		}

		formatted := help.FormatWith([]*spec.Command{cmd}, help.Options{Width: 40})

		assert.Equal(t, goldenFormatWrapMultilineInline, formatted)
	})

	t.Run("stacked cell indents continuation lines", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name:              "app",
			DisableHelp:       true,
			DisableVersion:    true,
			DisableWhy:        true,
			DisableCompletion: true,
			Flags: []*spec.Flag{
				{Name: "very-long-flag-name", Help: "First line.\nSecond line.", IsBool: true},
			},
		}

		formatted := help.FormatWith([]*spec.Command{cmd}, help.Options{Width: 40})

		assert.Equal(t, goldenFormatWrapMultilineStacked, formatted)
	})

	t.Run("wrapped cell preserves blank lines", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name:              "app",
			DisableHelp:       true,
			DisableVersion:    true,
			DisableWhy:        true,
			DisableCompletion: true,
			Flags: []*spec.Flag{
				{Name: "alpha", Help: "First line.\n\nSecond paragraph that is long enough to wrap.", IsBool: true},
			},
		}

		formatted := help.FormatWith([]*spec.Command{cmd}, help.Options{Width: 46})

		assert.Equal(t, goldenFormatWrapMultilineWrapped, formatted)
	})

	t.Run("leading blank line leaves no trailing padding", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name:              "app",
			DisableHelp:       true,
			DisableVersion:    true,
			DisableWhy:        true,
			DisableCompletion: true,
			Flags: []*spec.Flag{
				{Name: "alpha", Help: "\nFirst line.", IsBool: true},
			},
		}

		formatted := help.FormatWith([]*spec.Command{cmd}, help.Options{Width: 40})

		assert.Equal(t, goldenFormatWrapMultilineLeadingBlank, formatted)
	})
}

// TestFormat_WidthWrapsCells pins the wrap contract: cells fold at space
// boundaries and continuations align under the help column.
func TestFormat_WidthWrapsCells(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:              "app",
		DisableHelp:       true,
		DisableVersion:    true,
		DisableWhy:        true,
		DisableCompletion: true,
		Flags: []*spec.Flag{
			{
				Name:        "config",
				Help:        "Path to the configuration file used by the application",
				Placeholder: "FILE",
				TargetType:  reflect.TypeFor[string](),
			},
		},
	}

	formatted := help.FormatWith([]*spec.Command{cmd}, help.Options{Width: 60})

	assert.Equal(t, goldenFormatWidthWrapsCells, formatted)
}

// TestFormat_WrapKeepsHintGroupIntact pins that a bracketed hint group is never
// split: the space inside "[env: NAME]" must not become a wrap point, so the
// closing bracket is never orphaned onto its own line.
func TestFormat_WrapKeepsHintGroupIntact(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:              "app",
		DisableHelp:       true,
		DisableVersion:    true,
		DisableWhy:        true,
		DisableCompletion: true,
		Flags: []*spec.Flag{
			{
				Name:       "secret-key",
				Help:       "API secret (config key remapped, explicit env name)",
				EnvVars:    []string{"KITCHEN_SECRET"},
				TargetType: reflect.TypeFor[string](),
			},
		},
	}

	formatted := help.FormatWith([]*spec.Command{cmd}, help.Options{Width: 63})

	assert.Equal(t, goldenFormatWrapHintGroupIntact, formatted)
}

// TestFormat_WidthStacksLongLabels pins the narrow-width contract: a label too
// wide for the help column (capped at half the width) renders on its own line,
// while shorter labels keep the inline layout.
func TestFormat_WidthStacksLongLabels(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "very-long-flag-name", Help: "Explains the long flag", IsBool: true},
			{Name: "short", Help: "Explains the short flag", IsBool: true},
		},
	}

	formatted := help.FormatWith([]*spec.Command{cmd}, help.Options{Width: 40})

	assert.Equal(t, goldenFormatWidthStacksLabels, formatted)
}

func TestFormat_WidthStacksLabelAtPaddingBoundary(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:              "app",
		DisableHelp:       true,
		DisableVersion:    true,
		DisableWhy:        true,
		DisableCompletion: true,
		Flags: []*spec.Flag{
			{Name: "abcdef123456", Help: "Boundary flag", IsBool: true},
		},
	}

	formatted := help.FormatWith([]*spec.Command{cmd}, help.Options{Width: 40})

	assert.Equal(t, goldenFormatWidthStacksBoundary, formatted)
}

func TestHint_EmptyChainAndDisabledHelp(t *testing.T) {
	t.Parallel()

	t.Run("empty chain returns empty string", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "", help.Hint(nil))
	})

	t.Run("disabled help returns empty string", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{Name: "app", DisableHelp: true}

		assert.Equal(t, "", help.Hint([]*spec.Command{cmd}))
	})

	t.Run("enabled help returns hint", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{Name: "app"}

		assert.Equal(t, "Run 'app --help' for more information.", help.Hint([]*spec.Command{cmd}))
	})
}

func TestFormatWith_CompletionHooks(t *testing.T) {
	t.Parallel()

	t.Run("generic completion screen calls footer only and keeps arguments", func(t *testing.T) {
		t.Parallel()

		var instructionsCalled, footerCalled bool

		opts := help.Options{
			CompletionInstructions: func(string, bool, string) string {
				instructionsCalled = true

				return "INSTRUCTIONS\n"
			},
			CompletionFooter: func([]*spec.Command, bool, int) string {
				footerCalled = true

				return "\nFOOTER\n"
			},
		}
		root := &spec.Command{Name: "app"}
		leaf := &spec.Command{
			Name:            "completion",
			IsCompletionCmd: true,
			Args:            []*spec.Arg{{Name: "<shell>", Help: "Target shell"}},
		}

		formatted := help.FormatWith([]*spec.Command{root, leaf}, opts)

		assert.False(t, instructionsCalled)
		assert.True(t, footerCalled)
		assert.Equal(t, goldenFormatWithCompletionHooksGeneric, formatted)
	})

	t.Run("per-shell completion screen calls instructions only and omits arguments", func(t *testing.T) {
		t.Parallel()

		var instructionsCalled, footerCalled bool

		opts := help.Options{
			CompletionInstructions: func(string, bool, string) string {
				instructionsCalled = true

				return "INSTRUCTIONS\n"
			},
			CompletionFooter: func([]*spec.Command, bool, int) string {
				footerCalled = true

				return "\nFOOTER\n"
			},
		}
		root := &spec.Command{Name: "app"}
		leaf := &spec.Command{
			Name:            "completion",
			IsCompletionCmd: true,
			Shell:           "zsh",
			Args:            []*spec.Arg{{Name: "<shell>", Help: "Target shell"}},
		}

		formatted := help.FormatWith([]*spec.Command{root, leaf}, opts)

		assert.True(t, instructionsCalled)
		assert.False(t, footerCalled)
		assert.Equal(t, goldenFormatWithCompletionHooksPerShell, formatted)
	})

	t.Run("regular command calls neither hook", func(t *testing.T) {
		t.Parallel()

		var instructionsCalled, footerCalled bool

		opts := help.Options{
			CompletionInstructions: func(string, bool, string) string {
				instructionsCalled = true

				return "INSTRUCTIONS\n"
			},
			CompletionFooter: func([]*spec.Command, bool, int) string {
				footerCalled = true

				return "\nFOOTER\n"
			},
		}
		cmd := &spec.Command{
			Name: "app",
			Args: []*spec.Arg{{Name: "<file>", Help: "Input file", Required: true}},
		}

		formatted := help.FormatWith([]*spec.Command{cmd}, opts)

		assert.False(t, instructionsCalled)
		assert.False(t, footerCalled)
		assert.Equal(t, goldenFormatWithCompletionHooksRegular, formatted)
	})
}

func TestSynopsis_RequiredSliceAndMapFlags(t *testing.T) {
	t.Parallel()

	t.Run("required slice flag appends repetition suffix", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name: "app",
			Flags: []*spec.Flag{
				{
					Name:       "tags",
					IsSlice:    true,
					Required:   true,
					TargetType: reflect.TypeFor[[]string](),
					Handle:     testContainerHandle{},
				},
			},
		}

		assert.Equal(t, "Usage:\n  app --tags=STRING,...", help.Synopsis([]*spec.Command{cmd}))
	})

	t.Run("required map flag appends repetition suffix", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name: "app",
			Flags: []*spec.Flag{
				{
					Name:       "labels",
					IsMap:      true,
					Required:   true,
					TargetType: reflect.TypeFor[map[string]string](),
					Handle:     testContainerHandle{},
				},
			},
		}

		assert.Equal(t, "Usage:\n  app --labels=KEY=VALUE,...", help.Synopsis([]*spec.Command{cmd}))
	})
}

func TestSynopsis_SingleBracketArgNotTreatedAsBracketed(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "app",
		Args: []*spec.Arg{
			{Name: "target]", Required: true},
		},
	}

	assert.Equal(t, "Usage:\n  app target]", help.Synopsis([]*spec.Command{cmd}))
}

func TestFormat_PositionalConstraintHints(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:              "app",
		DisableHelp:       true,
		DisableVersion:    true,
		DisableWhy:        true,
		DisableCompletion: true,
		Args: []*spec.Arg{
			{
				Name:     "<count>",
				Help:     "Count",
				Required: true,
				Range:    &spec.Range{HasMin: true, HasMax: true, MinStr: "1", MaxStr: "5"},
			},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatPositionalConstraintHints, formatted)
}

func TestFormat_FlagValueDefaultFormatting(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:              "app",
		DisableHelp:       true,
		DisableVersion:    true,
		DisableWhy:        true,
		DisableCompletion: true,
		Flags: []*spec.Flag{
			{Name: "env", Help: "Environment", Default: "dev", TargetType: reflect.TypeFor[string](), Handle: testContainerHandle{}},
			{Name: "port", Help: "Port", Default: "8080", TargetType: reflect.TypeFor[int](), Handle: testContainerHandle{}},
			{Name: "mode", Help: "Mode", Default: "raw", Handle: testContainerHandle{}},
			{Name: "stage", Help: "Stage", Default: "prod", Placeholder: "STAGE", TargetType: reflect.TypeFor[string](), Handle: testContainerHandle{}},
			{Name: "labels", Help: "Labels", Default: "a=1", IsMap: true, TargetType: reflect.TypeFor[map[string]string](), Handle: testContainerHandle{}},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatFlagValueDefaultFormatting, formatted)
}

// TestFormat_WidthWrapsDescription pins that overlong description lines wrap
// to the width while the author's explicit line breaks survive.
func TestFormat_WidthWrapsDescription(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:              "app",
		Description:       "First paragraph stays short.\nA second paragraph that is long enough to fold at the wrap width.",
		DisableHelp:       true,
		DisableVersion:    true,
		DisableWhy:        true,
		DisableCompletion: true,
	}

	formatted := help.FormatWith([]*spec.Command{cmd}, help.Options{Width: 40})

	assert.Equal(t, goldenFormatWidthWrapsDescription, formatted)
}

// TestSynopsis_UserDeclaredBuiltinShadows verifies that user flags reusing the
// freed --help/--version names and aliases stay first-class: only the shared
// engine built-in rows are excluded from the synopsis and Global Flags.
func TestSynopsis_UserDeclaredBuiltinShadows(t *testing.T) {
	t.Parallel()

	t.Run("required help shadow renders in the synopsis", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name: "app",
			Flags: []*spec.Flag{
				{
					Name:        "help",
					Help:        "Custom help topic",
					Placeholder: "TOPIC",
					TargetType:  reflect.TypeFor[string](),
					Required:    true,
					Handle:      testContainerHandle{},
				},
			},
		}

		synopsis := help.Synopsis([]*spec.Command{cmd})

		assert.Equal(t, "Usage:\n  app --help=TOPIC", synopsis)
	})

	t.Run("ancestor alias shadow stays in the leaf synopsis and Global Flags", func(t *testing.T) {
		t.Parallel()

		root := &spec.Command{
			Name: "app",
			Flags: []*spec.Flag{
				{Name: "assist", Aliases: []string{"help"}, Help: "Show assistance", IsBool: true, Required: true},
			},
			Subcommands: []*spec.Command{{Name: "build"}},
		}

		formatted := help.Format([]*spec.Command{root, root.Subcommands[0]})

		assert.Equal(t, goldenFormatBuiltinShadowAlias, formatted)
	})

	t.Run("shared engine builtin row stays out of the synopsis", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name:  "app",
			Flags: []*spec.Flag{spec.BuiltinHelpFlag},
		}

		synopsis := help.Synopsis([]*spec.Command{cmd})

		assert.Equal(t, "Usage:\n  app", synopsis)
	})
}

func TestSynopsis_And_Hint(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "mycmd",
		Flags: []*spec.Flag{
			{Name: "flag1"},
		},
		Subcommands: []*spec.Command{
			{Name: "sub"},
		},
	}

	synopsis := help.Synopsis([]*spec.Command{cmd})
	assert.Equal(t, "Usage:\n  mycmd <command> [flags]", synopsis)
	assert.Equal(t, "Run 'mycmd --help' for more information.", help.Hint([]*spec.Command{cmd}))
}

func TestSynopsis_RunnableBranchBracketsCommandToken(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:        "mycmd",
		Flags:       []*spec.Flag{{Name: "flag1"}},
		IsRunnable:  true,
		Subcommands: []*spec.Command{{Name: "sub"}},
	}

	assert.Equal(t, "Usage:\n  mycmd [<command>] [flags]", help.Synopsis([]*spec.Command{cmd}))
}

func TestSynopsis_RunnableBranchWithOnlyHiddenSubcommandsOmitsCommandToken(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:        "mycmd",
		Flags:       []*spec.Flag{{Name: "flag1"}},
		IsRunnable:  true,
		Subcommands: []*spec.Command{{Name: "sub", Hidden: true}},
	}

	assert.Equal(t, "Usage:\n  mycmd [flags]", help.Synopsis([]*spec.Command{cmd}))
}

func TestSynopsis_NonRunnableBranchWithOnlyHiddenSubcommandsRequiresCommandToken(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:        "mycmd",
		Flags:       []*spec.Flag{{Name: "flag1"}},
		Subcommands: []*spec.Command{{Name: "sub", Hidden: true}},
	}

	assert.Equal(t, "Usage:\n  mycmd <command> [flags]", help.Synopsis([]*spec.Command{cmd}))
}

func TestSynopsis_RequiredGlobalFlagsInSubcommandUsageLine(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{
				Name:       "api-key",
				Help:       "API key",
				TargetType: reflect.TypeFor[string](),
				Required:   true,
				Handle:     testContainerHandle{},
			},
		},
		Subcommands: []*spec.Command{
			{
				Name: "build",
				Flags: []*spec.Flag{
					{
						Name:       "profile",
						Help:       "Build profile",
						TargetType: reflect.TypeFor[string](),
						Required:   true,
						Handle:     testContainerHandle{},
					},
				},
				Args: []*spec.Arg{
					{Name: "<artifact>", Help: "Artifact name", Required: true},
				},
			},
		},
	}

	synopsis := help.Synopsis([]*spec.Command{root, root.Subcommands[0]})

	assert.Equal(t, "Usage:\n  app build --api-key=STRING --profile=STRING <artifact>", synopsis)
}

func TestSynopsis_OptionalGlobalFlagsAppendFlagsPlaceholder(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "behave-conga",
		Flags: []*spec.Flag{
			{Name: "verbose", Short: 'v', Help: "Verbosity count", IsBool: true},
			{Name: "port", Short: 'p', Help: "Server port", Default: "8080"},
		},
		Subcommands: []*spec.Command{
			{
				Name: "build",
				Flags: []*spec.Flag{
					{
						Name:       "profile",
						Help:       "Build profile",
						TargetType: reflect.TypeFor[string](),
						Required:   true,
						Handle:     testContainerHandle{},
					},
				},
				Args: []*spec.Arg{
					{Name: "<artifact>", Help: "Artifact name", Required: true},
				},
			},
		},
	}

	synopsis := help.Synopsis([]*spec.Command{root, root.Subcommands[0]})

	assert.Equal(t, "Usage:\n  behave-conga build --profile=STRING [flags] <artifact>", synopsis)
}

func TestSynopsis_MixedGlobalFlagsRenderRequiredAndPlaceholder(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "api-key", Help: "API key", TargetType: reflect.TypeFor[string](), Required: true, Handle: testContainerHandle{}},
			{Name: "verbose", Help: "Verbose logging", IsBool: true},
		},
		Subcommands: []*spec.Command{
			{Name: "build"},
		},
	}

	synopsis := help.Synopsis([]*spec.Command{root, root.Subcommands[0]})

	assert.Equal(t, "Usage:\n  app build --api-key=STRING [flags]", synopsis)
}

func TestSynopsis_RequiredFlagsOnly_OmitsFlagsPlaceholder(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "deploy",
		Flags: []*spec.Flag{
			{Name: "target", Help: "Deploy target", TargetType: reflect.TypeFor[string](), Required: true, Handle: testContainerHandle{}},
		},
	}

	synopsis := help.Synopsis([]*spec.Command{cmd})

	assert.Equal(t, "Usage:\n  deploy --target=STRING", synopsis)
}

// TestSynopsis_ArgTokensFromSchema verifies that the usage synopsis and the
// Arguments section derive an argument's repetition and optionality from the
// schema while preserving author-supplied brackets: bracketed names keep a
// single bracket pair, and the repetition marker lands inside the placeholder.
func TestSynopsis_ArgTokensFromSchema(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		arg       *spec.Arg
		wantToken string
		want      string
	}{
		{
			name:      "required scalar keeps the placeholder",
			arg:       &spec.Arg{Name: "<target>", Help: "Target", Required: true},
			wantToken: "<target>",
			want:      goldenFormatArgTokenRequiredScalar,
		},
		{
			name:      "optional scalar is bracketed",
			arg:       &spec.Arg{Name: "<target>", Help: "Target"},
			wantToken: "[<target>]",
			want:      goldenFormatArgTokenOptionalScalar,
		},
		{
			name:      "author brackets are preserved",
			arg:       &spec.Arg{Name: "[target]", Help: "Target"},
			wantToken: "[target]",
			want:      goldenFormatArgTokenAuthorBrackets,
		},
		{
			name:      "required slice gains the marker inside the placeholder",
			arg:       &spec.Arg{Name: "<file>", Help: "File", Required: true, IsSlice: true},
			wantToken: "<file...>",
			want:      goldenFormatArgTokenRequiredSlice,
		},
		{
			name:      "optional slice gains the marker and brackets",
			arg:       &spec.Arg{Name: "<file>", Help: "File", IsSlice: true},
			wantToken: "[<file...>]",
			want:      goldenFormatArgTokenOptionalSlice,
		},
		{
			name:      "author-bracketed slice keeps one bracket pair",
			arg:       &spec.Arg{Name: "[file]", Help: "File", IsSlice: true},
			wantToken: "[file...]",
			want:      goldenFormatArgTokenBracketedSlice,
		},
		{
			name:      "author-bracketed placeholder slice",
			arg:       &spec.Arg{Name: "[<file>]", Help: "File", IsSlice: true},
			wantToken: "[<file...>]",
			want:      goldenFormatArgTokenOptionalSlice,
		},
		{
			name:      "author ellipsis is preserved",
			arg:       &spec.Arg{Name: "[file...]", Help: "File", IsSlice: true},
			wantToken: "[file...]",
			want:      goldenFormatArgTokenBracketedSlice,
		},
		{
			name:      "optional map argument",
			arg:       &spec.Arg{Name: "<key=value>", Help: "Entry", IsMap: true},
			wantToken: "[<key=value...>]",
			want:      goldenFormatArgTokenOptionalMap,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cmd := &spec.Command{Name: "app", Args: []*spec.Arg{testCase.arg}}

			synopsis := help.Synopsis([]*spec.Command{cmd})
			formatted := help.Format([]*spec.Command{cmd})

			assert.Equal(t, "Usage:\n  app "+testCase.wantToken, synopsis)
			assert.Equal(t, testCase.want, formatted)
		})
	}
}

func TestSynopsis_HiddenGlobalFlagsDoNotAffectUsageLine(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "secret", Help: "Hidden flag", Hidden: true, TargetType: reflect.TypeFor[string](), Required: true, Handle: testContainerHandle{}},
			{Name: "verbose", Help: "Verbose logging", Hidden: true, IsBool: true},
		},
		Subcommands: []*spec.Command{
			{Name: "build"},
		},
	}

	synopsis := help.Synopsis([]*spec.Command{root, root.Subcommands[0]})

	assert.Equal(t, "Usage:\n  app build", synopsis)
}

func TestSynopsis_BuiltinLeavesExcludeGlobalFlags(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "api-key", Help: "API key", TargetType: reflect.TypeFor[string](), Required: true, Handle: testContainerHandle{}},
			{Name: "verbose", Help: "Verbose logging", IsBool: true},
		},
		Subcommands: []*spec.Command{
			{Name: "help", IsHelpCmd: true, Args: []*spec.Arg{{Name: "[<command>...]", IsSlice: true}}},
			{Name: "version", IsVersionCmd: true},
		},
	}

	helpSynopsis := help.Synopsis([]*spec.Command{root, subcommandByName(root, "help")})
	assert.Equal(t, "Usage:\n  app help [<command>...]", helpSynopsis)

	versionSynopsis := help.Synopsis([]*spec.Command{root, subcommandByName(root, "version")})
	assert.Equal(t, "Usage:\n  app version", versionSynopsis)
}

func TestFormat_GlobalFlags(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "verbose", Short: 'v', Help: "Verbose logging", IsBool: true},
			spec.BuiltinHelpFlag,
		},
		Subcommands: []*spec.Command{
			{
				Name:    "server",
				Summary: "Server subcommand",
				Flags: []*spec.Flag{
					{Name: "host", Help: "Server host", Default: "localhost"},
				},
			},
		},
	}

	t.Run("root screen omits global flags", func(t *testing.T) {
		t.Parallel()

		rootFormatted := help.Format([]*spec.Command{root})

		assert.Equal(t, goldenFormatGlobalFlagsRoot, rootFormatted)
	})

	t.Run("subcommand screen lists inherited global flags", func(t *testing.T) {
		t.Parallel()

		formatted := help.Format([]*spec.Command{root, root.Subcommands[0]})

		assert.Equal(t, goldenFormatGlobalFlagsSubcommand, formatted)
	})
}

func TestFormat_NoGlobalFlagsForBuiltinCommands(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "verbose", Short: 'v', Help: "Verbose logging", IsBool: true},
		},
		Subcommands: []*spec.Command{
			{
				Name:            "completion",
				Summary:         "Generate shell completion scripts",
				IsCompletionCmd: true,
			},
			{
				Name:      "help",
				Summary:   "Show help for a command",
				IsHelpCmd: true,
			},
			{
				Name:         "version",
				Summary:      "Show version information",
				IsVersionCmd: true,
			},
			{
				Name:    "server",
				Summary: "Server subcommand",
			},
		},
	}

	t.Run("completion screen omits global flags", func(t *testing.T) {
		t.Parallel()

		formatted := help.Format([]*spec.Command{root, subcommandByName(root, "completion")})

		assert.Equal(t, goldenFormatNoGlobalFlagsCompletion, formatted)
	})

	t.Run("help screen omits global flags", func(t *testing.T) {
		t.Parallel()

		formatted := help.Format([]*spec.Command{root, subcommandByName(root, "help")})

		assert.Equal(t, goldenFormatNoGlobalFlagsHelp, formatted)
	})

	t.Run("version screen omits global flags", func(t *testing.T) {
		t.Parallel()

		formatted := help.Format([]*spec.Command{root, subcommandByName(root, "version")})

		assert.Equal(t, goldenFormatNoGlobalFlagsVersion, formatted)
	})

	t.Run("user subcommand lists global flags", func(t *testing.T) {
		t.Parallel()

		userFormatted := help.Format([]*spec.Command{root, subcommandByName(root, "server")})

		assert.Equal(t, goldenFormatGlobalFlagsUserSubcommand, userFormatted)
	})
}

func TestFormat_HelpAndVersionLast(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:    "testapp",
		Version: "1.0.0",
		Flags: []*spec.Flag{
			{Name: "signal", Short: 'S', Help: "POSIX signal", IsBool: true},
			{Name: "verbose", Short: 'v', Help: "Verbose logging", IsBool: true},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatHelpAndVersionLast, formatted)
}

func TestFormat_ShowsVersionWithoutVersionString(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "testapp",
		Flags: []*spec.Flag{
			{Name: "verbose", Short: 'v', Help: "Verbose logging", IsBool: true},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatVersionWithoutVersionString, formatted)
}

func TestFormat_UserDeclaredHelpVersionKeptAtEnd(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "testapp",
		Flags: []*spec.Flag{
			{Name: "why", Help: "Custom why", IsBool: true},
			{Name: "completion", Help: "Custom completion", IsBool: true},
			{Name: "verbose", Short: 'v', Help: "Verbose logging", IsBool: true},
			{Name: "help", Short: 'h', Help: "Custom help", IsBool: true},
			{Name: "version", Help: "Custom version", IsBool: true},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatUserHelpVersionLast, formatted)
}

func TestFormat_RootDeprecationBanner(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:       "testapp",
		Summary:    "A test CLI application",
		Deprecated: "use the new unified CLI",
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatDeprecationRoot, formatted)
}

// TestFormat_SubcommandDeprecationBanner pins that a deprecated command's own
// screen carries the runtime warning wording, with the command path resolved
// from the chain, above the screen content.
func TestFormat_SubcommandDeprecationBanner(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		Subcommands: []*spec.Command{
			{Name: "legacy", Summary: "Legacy command", Deprecated: "use deploy instead"},
		},
	}

	formatted := help.Format([]*spec.Command{root, root.Subcommands[0]})

	assert.Equal(t, goldenFormatDeprecationSubcommand, formatted)
}

// TestFormat_NestedSubcommandDeprecationBanner pins the command path of a
// banner for a deprecation deeper in the chain.
func TestFormat_NestedSubcommandDeprecationBanner(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		Subcommands: []*spec.Command{
			{
				Name: "admin",
				Subcommands: []*spec.Command{
					{Name: "legacy", Summary: "Legacy admin command", Deprecated: "use admin migrate"},
				},
			},
		},
	}

	formatted := help.Format([]*spec.Command{root, root.Subcommands[0], root.Subcommands[0].Subcommands[0]})

	assert.Equal(t, goldenFormatDeprecationNested, formatted)
}

func TestFormat_NoDeprecationBannerWhenNotDeprecated(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:    "testapp",
		Summary: "A test CLI application",
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatNoDeprecationBanner, formatted)
}

func TestFormat_Examples(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:     "deploy",
		Summary:  "Deploy a container",
		Examples: "\n  # Deploy a single container\n  deploy --image nginx:alpine\n\n  # Deploy with replicas\n  deploy --image nginx --replicas 3\n",
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatExamples, formatted)
}

func TestFormat_WhitespaceOnlyDescriptionFallback(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:        "status",
		Summary:     "Show status",
		Description: "   \n\t  \n",
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatWhitespaceDescription, formatted)
}

func TestFormat_ExamplesOmittedWhenEmpty(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:    "deploy",
		Summary: "Deploy a container",
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatExamplesOmitted, formatted)
}

func TestFormat_HelpFooter(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name:       "app",
		Summary:    "Application root",
		HelpFooter: "Documentation: https://example.com/docs\nReport issues: https://example.com/issues",
		Subcommands: []*spec.Command{
			{Name: "deploy", Summary: "Deploy a container"},
		},
	}

	t.Run("root screen renders footer", func(t *testing.T) {
		t.Parallel()

		rootFormatted := help.Format([]*spec.Command{root})

		assert.Equal(t, goldenFormatHelpFooterRoot, rootFormatted)
	})

	t.Run("subcommand screen renders footer", func(t *testing.T) {
		t.Parallel()

		subFormatted := help.Format([]*spec.Command{root, root.Subcommands[0]})

		assert.Equal(t, goldenFormatHelpFooterSubcommand, subFormatted)
	})
}

func TestFormat_HelpFooterOmittedWhenEmpty(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:    "app",
		Summary: "Application root",
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatFooterOmitted, formatted)
}

func TestFormat_SubcommandDeprecationMarker(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		Subcommands: []*spec.Command{
			{Name: "legacy", Summary: "Legacy command", Deprecated: "use deploy instead"},
			{Name: "deploy", Summary: "Deploy a container"},
		},
	}

	formatted := help.Format([]*spec.Command{root})

	assert.Equal(t, goldenFormatSubcommandDeprecationMarker, formatted)
}

func TestFormat_FlagDeprecationMarker(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "old", Help: "Old flag", Deprecated: "use --new"},
			{Name: "new", Help: "New flag"},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatFlagDeprecationMarker, formatted)
}

// testContainerHandle is a non-nil opaque engine handle for help fixtures:
// help rendering distinguishes container-backed flags from synthetic built-ins
// by handle presence.
type testContainerHandle struct{}

func lineContaining(haystack, needle string) string {
	for line := range strings.Lines(haystack) {
		trimmed := strings.TrimSuffix(line, "\n")
		if strings.Contains(trimmed, needle) {
			return trimmed
		}
	}

	return ""
}

// subcommandByName returns the direct subcommand of cmd with the given name.
func subcommandByName(cmd *spec.Command, name string) *spec.Command {
	for _, subcommand := range cmd.Subcommands {
		if subcommand.Name == name {
			return subcommand
		}
	}

	return nil
}

func TestFormat_SectionedFlags_Sections(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "testapp",
		Flags: []*spec.Flag{
			{Name: "verbose", Short: 'v', Help: "Verbose logging", IsBool: true},
			{Name: "repo", Section: "Source", Help: "Repository path", TargetType: reflect.TypeFor[string]()},
			{Name: "quiet", Short: 'q', Section: "Output", Help: "Suppress output", IsBool: true},
			{Name: "color", Short: 'c', Section: "Output", Help: "Colorize output", IsBool: true},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenSectionedFlags, formatted)
}

func TestFormat_SectionedSubcommands_Sections(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "tool",
		Subcommands: []*spec.Command{
			{Name: "serve", Summary: "Start server"},
			{Name: "commit", Section: "VCS", Summary: "Commit changes"},
			{Name: "status", Section: "VCS", Summary: "Show status"},
			{Name: "build", Section: "Pipeline", Summary: "Build project"},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenSectionedSubcommands, formatted)
}

// TestFormat_UnsectionedFlagsRegression verifies that schemas without any
// section tags render byte-identical to the single-table layout used before
// sectioned layouts were introduced.
func TestFormat_UnsectionedFlagsRegression(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "testapp",
		Flags: []*spec.Flag{
			{Name: "verbose", Short: 'v', Help: "Verbose logging", IsBool: true},
			{Name: "repo", Help: "Repository path", TargetType: reflect.TypeFor[string]()},
			{Name: "quiet", Short: 'q', Help: "Suppress output", IsBool: true},
			{Name: "color", Short: 'c', Help: "Colorize output", IsBool: true},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenUnsectionedFlags, formatted)
}

// TestFormat_AllFlagsSectioned_BuiltinsKeepOwnSection verifies that the built-in
// --completion and --help flags close the screen under a trailing "Flags"
// heading when every user flag carries a section.
func TestFormat_AllFlagsSectioned_BuiltinsKeepOwnSection(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "testapp",
		Flags: []*spec.Flag{
			{Name: "repo", Section: "Source", Help: "Repository path", TargetType: reflect.TypeFor[string]()},
			{Name: "quiet", Short: 'q', Section: "Output", Help: "Suppress output", IsBool: true},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatAllFlagsSectioned, formatted)
}

// TestFormat_SectionedHiddenFlag_OmitsEmptySection verifies that a section whose
// only members are hidden renders no section at all.
func TestFormat_SectionedHiddenFlag_OmitsEmptySection(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "testapp",
		Flags: []*spec.Flag{
			{Name: "secret", Section: "Hidden section", Help: "Internal", Hidden: true},
			{Name: "verbose", Short: 'v', Help: "Verbose logging", IsBool: true},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatVersionWithoutVersionString, formatted)
}

// TestFormat_SectionedConfigFileFlag verifies that a ConfigFile flag's section tag
// drives its own titled section like any other flag.
func TestFormat_SectionedConfigFileFlag(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "testapp",
		Flags: []*spec.Flag{
			{Name: "config", Section: "Configuration", Help: "Path to config file", IsConfigFile: true, Placeholder: "PATH"},
			{Name: "verbose", Short: 'v', Help: "Verbose logging", IsBool: true},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatSectionedConfigFileFlag, formatted)
}

// TestFormat_SectionedGlobalFlags verifies that inherited ancestor flags section
// into titled sections within the Global Flags area.
func TestFormat_SectionedGlobalFlags(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "verbose", Short: 'v', Help: "Verbose logging", IsBool: true},
			{Name: "profile", Section: "Connection", Help: "Server profile", TargetType: reflect.TypeFor[string]()},
		},
		Subcommands: []*spec.Command{
			{Name: "server", Summary: "Server subcommand"},
		},
	}

	formatted := help.Format([]*spec.Command{root, root.Subcommands[0]})

	assert.Equal(t, goldenFormatSectionedGlobalFlags, formatted)
}

// TestFormat_BoolDefaultHint verifies the transparency rule for bool defaults:
// a plain bool declaring a true default carries the [default: true] hint while
// the false zero value stays implicit.
func TestFormat_BoolDefaultHint(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		flag *spec.Flag
		want string
	}{
		{
			name: "true default is advertised",
			flag: &spec.Flag{Name: "color", Help: "Colorize output", IsBool: true, Default: "true"},
			want: goldenFormatBoolDefaultTrue,
		},
		{
			name: "false default stays implicit",
			flag: &spec.Flag{Name: "debug", Help: "Debug mode", IsBool: true, Default: "false"},
			want: goldenFormatBoolDefaultFalse,
		},
		{
			name: "non-canonical false default stays implicit",
			flag: &spec.Flag{Name: "verbose", Help: "Verbose mode", IsBool: true, Default: "0"},
			want: goldenFormatBoolDefaultZero,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cmd := &spec.Command{Name: "app", Flags: []*spec.Flag{testCase.flag}}

			formatted := help.Format([]*spec.Command{cmd})

			assert.Equal(t, testCase.want, formatted)
		})
	}
}

// TestFormat_DefaultReferenceDropsValueSlotDefault verifies that referencing
// {{default}} in the help text removes the default from the flag's value slot,
// so the default is stated once, in the help column.
func TestFormat_DefaultReferenceDropsValueSlotDefault(t *testing.T) {
	t.Parallel()

	profile := &spec.Flag{
		Name:       "profile",
		Help:       "Build profile (dev)",
		Default:    "dev",
		TargetType: reflect.TypeFor[string](),
		Handle:     testContainerHandle{},
	}
	profile.HelpVars.Default = true

	cmd := &spec.Command{Name: "deploy", Flags: []*spec.Flag{profile}}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, goldenFormatDefaultReference, formatted)
}

// TestFormat_HelpVariablesSuppressHints verifies that a help tag referencing a
// constraint variable suppresses exactly that automatic hint. Each subtest
// covers one suppression rule with its own fixture carrying the help text the
// schema builder produces (variables already expanded) plus the help-variable
// references the renderer consults.
func TestFormat_HelpVariablesSuppressHints(t *testing.T) {
	t.Parallel()

	t.Run("range reference suppresses the range hint", func(t *testing.T) {
		t.Parallel()

		port := &spec.Flag{
			Name:       "port",
			Help:       "Port number (1..10)",
			Range:      &spec.Range{HasMin: true, HasMax: true, MinStr: "1", MaxStr: "10"},
			TargetType: reflect.TypeFor[int](),
		}
		port.HelpVars.Range = true

		cmd := &spec.Command{Name: "testapp", Flags: []*spec.Flag{port}}

		formatted := help.Format([]*spec.Command{cmd})

		assert.Equal(t, goldenFormatHelpVarsRange, formatted)
	})

	t.Run("enum reference suppresses the enum hint", func(t *testing.T) {
		t.Parallel()

		env := &spec.Flag{
			Name:       "env",
			Help:       "Deployment environment (dev, prod)",
			Enum:       []string{"dev", "prod"},
			Default:    "dev",
			TargetType: reflect.TypeFor[string](),
		}
		env.HelpVars.Enum = true

		cmd := &spec.Command{Name: "testapp", Flags: []*spec.Flag{env}}

		formatted := help.Format([]*spec.Command{cmd})

		assert.Equal(t, goldenFormatHelpVarsEnum, formatted)
	})

	t.Run("default reference suppresses the default hint", func(t *testing.T) {
		t.Parallel()

		timeout := &spec.Flag{
			Name:       "timeout",
			Help:       "Request timeout (default 2s)",
			Default:    "2s",
			TargetType: reflect.TypeFor[string](),
		}
		timeout.HelpVars.Default = true

		cmd := &spec.Command{Name: "testapp", Flags: []*spec.Flag{timeout}}

		formatted := help.Format([]*spec.Command{cmd})

		assert.Equal(t, goldenFormatHelpVarsDefault, formatted)
	})

	t.Run("env reference suppresses the env hint", func(t *testing.T) {
		t.Parallel()

		region := &spec.Flag{
			Name:       "region",
			Help:       "Region (AWS_REGION)",
			EnvVars:    []string{"AWS_REGION"},
			TargetType: reflect.TypeFor[string](),
		}
		region.HelpVars.Env = true

		cmd := &spec.Command{Name: "testapp", Flags: []*spec.Flag{region}}

		formatted := help.Format([]*spec.Command{cmd})

		assert.Equal(t, goldenFormatHelpVarsEnv, formatted)
	})

	t.Run("items reference suppresses the items hint", func(t *testing.T) {
		t.Parallel()

		tags := &spec.Flag{
			Name:       "tags",
			Help:       "Tags (2..3)",
			Items:      &spec.Range{HasMin: true, HasMax: true, MinStr: "2", MaxStr: "3"},
			IsSlice:    true,
			TargetType: reflect.TypeFor[[]string](),
		}
		tags.HelpVars.Items = true

		cmd := &spec.Command{Name: "testapp", Flags: []*spec.Flag{tags}}

		formatted := help.Format([]*spec.Command{cmd})

		assert.Equal(t, goldenFormatHelpVarsItems, formatted)
	})

	t.Run("unreferenced constraint keeps its hint", func(t *testing.T) {
		t.Parallel()

		username := &spec.Flag{
			Name:       "username",
			Help:       "Authentication username",
			Len:        &spec.Range{HasMin: true, HasMax: true, MinStr: "3", MaxStr: "20"},
			TargetType: reflect.TypeFor[string](),
		}

		cmd := &spec.Command{Name: "testapp", Flags: []*spec.Flag{username}}

		formatted := help.Format([]*spec.Command{cmd})

		assert.Equal(t, goldenFormatHelpVarsUnreferenced, formatted)
	})

	t.Run("suppression is per hint", func(t *testing.T) {
		t.Parallel()

		mixed := &spec.Flag{
			Name:       "mixed",
			Help:       "Mixed (1..10)",
			Range:      &spec.Range{HasMin: true, HasMax: true, MinStr: "1", MaxStr: "10"},
			Len:        &spec.Range{HasMin: true, MinStr: "3"},
			TargetType: reflect.TypeFor[string](),
		}
		mixed.HelpVars.Range = true

		cmd := &spec.Command{Name: "testapp", Flags: []*spec.Flag{mixed}}

		formatted := help.Format([]*spec.Command{cmd})

		assert.Equal(t, goldenFormatHelpVarsPerHint, formatted)
	})
}

// TestFormat_ArgEnumHint verifies that a positional argument renders its enum
// values as the [enum: ...] hint unless the help tag references {{enum}}.
func TestFormat_ArgEnumHint(t *testing.T) {
	t.Parallel()

	t.Run("enum hint rendered when unreferenced", func(t *testing.T) {
		t.Parallel()

		channel := &spec.Arg{
			Name:       "<channel>",
			Help:       "Target channel",
			Enum:       []string{"slack", "email"},
			TargetType: reflect.TypeFor[string](),
		}

		cmd := &spec.Command{
			Name: "notify",
			Args: []*spec.Arg{channel},
		}

		formatted := help.Format([]*spec.Command{cmd})

		assert.Equal(t, goldenFormatArgEnumHint, formatted)
	})

	t.Run("enum hint suppressed when referenced", func(t *testing.T) {
		t.Parallel()

		topic := &spec.Arg{
			Name:       "[topic]",
			Help:       "Topic (news, alerts)",
			Enum:       []string{"news", "alerts"},
			TargetType: reflect.TypeFor[string](),
		}
		topic.HelpVars.Enum = true

		cmd := &spec.Command{
			Name: "notify",
			Args: []*spec.Arg{topic},
		}

		formatted := help.Format([]*spec.Command{cmd})

		assert.Equal(t, goldenFormatArgEnumHintSuppressed, formatted)
	})
}

func TestFormat_FeaturesSection(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		FeatureFields: []*spec.FeatureField{
			{Name: "http3", Help: "Experimental HTTP/3 listener", Stage: spec.FeatureStageAlpha},
			{Name: "syntax", Help: "Syntax version", Stage: spec.FeatureStageBeta, IsInt: true, Enum: []string{"1", "2"}, Default: "2"},
			{Name: "stable", Help: "Stable core", Stage: spec.FeatureStageGA},
			{Name: "legacy", Help: "Legacy mode", Stage: spec.FeatureStageDeprecated},
		},
	}

	formatted := help.FormatWith([]*spec.Command{root}, help.Options{FeaturesSection: help.RenderFeatures})

	assert.Equal(t, goldenFormatFeaturesSection, formatted)
}

func TestFormat_FeaturesSection_EnvHints(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		FeatureFields: []*spec.FeatureField{
			{Name: "http3", Help: "Experimental HTTP/3 listener", EnvVars: []string{"APP_HTTP3"}},
			{Name: "syntax", Help: "Syntax version", IsInt: true, Enum: []string{"1", "2"}, Default: "2", EnvVars: []string{"APP_SYNTAX", "LEGACY_SYNTAX"}},
			{Name: "cli-only", Help: "CLI only"},
			{Name: "stable", Help: "Stable core", Stage: spec.FeatureStageGA, EnvVars: []string{"APP_STABLE"}},
		},
	}

	formatted := help.FormatWith([]*spec.Command{root}, help.Options{FeaturesSection: help.RenderFeatures})

	assert.Equal(t, goldenFormatFeaturesSectionEnvHints, formatted)
}

func TestFormat_FeaturesSection_OmittedWhenAllHidden(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		FeatureFields: []*spec.FeatureField{
			{Name: "stable", Help: "Stable core", Stage: spec.FeatureStageGA},
			{Name: "legacy", Help: "Legacy mode", Stage: spec.FeatureStageDeprecated},
		},
	}

	formatted := help.FormatWith([]*spec.Command{root}, help.Options{FeaturesSection: help.RenderFeatures})

	assert.Equal(t, goldenBuiltinRows, formatted)
}

func TestFormat_FeaturesSection_RootScreenOnly(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		FeatureFields: []*spec.FeatureField{
			{Name: "http3", Help: "Experimental HTTP/3 listener", Stage: spec.FeatureStageAlpha},
		},
		Subcommands: []*spec.Command{
			{Name: "serve"},
		},
	}

	options := help.Options{FeaturesSection: help.RenderFeatures}

	subFormatted := help.FormatWith([]*spec.Command{root, root.Subcommands[0]}, options)

	assert.Equal(t, goldenFormatFeaturesSectionSubcommand, subFormatted)
}

func TestFormat_FeaturesSection_AbsentWithoutFeatures(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "verbose", Help: "Verbose logging", IsBool: true},
		},
	}

	formatted := help.FormatWith([]*spec.Command{root}, help.Options{FeaturesSection: help.RenderFeatures})

	assert.Equal(t, goldenFormatFeaturesSectionAbsentWithoutFeatures, formatted)
}

func TestFormat_FeaturesSection_AbsentWithoutHook(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		FeatureFields: []*spec.FeatureField{
			{Name: "http3", Help: "Experimental HTTP/3 listener", Stage: spec.FeatureStageAlpha},
		},
	}

	formatted := help.Format([]*spec.Command{root})

	assert.Equal(t, goldenBuiltinRows, formatted)
}

func TestFormat_EnumHintHiddenSuppressesHint(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "format", Help: "Output format", Enum: []string{"json", "yaml"}, EnumHintHidden: true, TargetType: reflect.TypeFor[string]()},
		},
		Args: []*spec.Arg{
			{Name: "<verb>", Help: "Verb", Enum: []string{"get", "post"}, EnumHintHidden: true, TargetType: reflect.TypeFor[string]()},
		},
	}

	formatted := help.Format([]*spec.Command{cmd})

	assert.Equal(t, "      --format=STRING     Output format", lineContaining(formatted, "Output format"))
	assert.Equal(t, "  [<verb>]  Verb", lineContaining(formatted, "Verb"))
}
