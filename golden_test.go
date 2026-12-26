package conga_test

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
)

var (
	// Golden deprecation warnings, and the help and --why screens of a deprecated command.
	//go:embed testdata/deprecation/builtin_help.golden
	goldenDeprecationBuiltinHelp string

	//go:embed testdata/deprecation/builtin_why.golden
	goldenDeprecationBuiltinWhy string

	//go:embed testdata/deprecation/config_key_path.golden
	goldenDeprecationConfigKeyPath string

	//go:embed testdata/deprecation/order.golden
	goldenDeprecationOrder string

	// Golden help screens covering alias routing, alias shadowing and example formatting.
	//go:embed testdata/help/alias_help_shadow.golden
	goldenHelpAliasHelpShadow string

	//go:embed testdata/help/alias_routing.golden
	goldenHelpAliasRouting string

	//go:embed testdata/help/app_examples.golden
	goldenHelpAppExamples string

	// Golden help screens for bootstrap invocation scenarios.
	//go:embed testdata/help/bootstrap_invocations_features.golden
	goldenHelpBootstrapInvocationsFeatures string

	//go:embed testdata/help/bootstrap_invocations_plain.golden
	goldenHelpBootstrapInvocationsPlain string

	// Golden per-shell completion help screens.
	//go:embed testdata/help/completion_command_bash.golden
	goldenHelpCompletionCommandBash string

	//go:embed testdata/help/completion_command_elvish.golden
	goldenHelpCompletionCommandElvish string

	//go:embed testdata/help/completion_command_fish.golden
	goldenHelpCompletionCommandFish string

	//go:embed testdata/help/completion_command_nushell.golden
	goldenHelpCompletionCommandNushell string

	//go:embed testdata/help/completion_command_powershell.golden
	goldenHelpCompletionCommandPowershell string

	//go:embed testdata/help/completion_command_zsh.golden
	goldenHelpCompletionCommandZsh string

	// Golden root --help screen for RequiredFlagsCLI.
	//go:embed testdata/help/completion_required_flags.golden
	goldenHelpCompletionRequiredFlags string

	//go:embed testdata/help/completion_zsh.golden
	goldenHelpCompletionZsh string

	// Golden help screens covering config defaults, deprecations, descriptions, env prefixes and examples.
	//go:embed testdata/help/config_default_multi.golden
	goldenHelpConfigDefaultMulti string

	//go:embed testdata/help/config_default_multiple_decoders.golden
	goldenHelpConfigDefaultMultipleDecoders string

	//go:embed testdata/help/config_default_no_decoder.golden
	goldenHelpConfigDefaultNoDecoder string

	//go:embed testdata/help/config_default_single.golden
	goldenHelpConfigDefaultSingle string

	//go:embed testdata/help/config_file_flag.golden
	goldenHelpConfigFileFlag string

	//go:embed testdata/help/deprecated_root.golden
	goldenHelpDeprecatedRoot string

	//go:embed testdata/help/deprecated_sub.golden
	goldenHelpDeprecatedSub string

	//go:embed testdata/help/desc_fallback_empty.golden
	goldenHelpDescFallbackEmpty string

	//go:embed testdata/help/desc_fallback_omit.golden
	goldenHelpDescFallbackOmit string

	//go:embed testdata/help/desc_rich_parent.golden
	goldenHelpDescRichParent string

	//go:embed testdata/help/desc_rich_subcommand.golden
	goldenHelpDescRichSubcommand string

	//go:embed testdata/help/drain_screen.golden
	goldenHelpDrainScreen string

	//go:embed testdata/help/env_prefix_root.golden
	goldenHelpEnvPrefixRoot string

	//go:embed testdata/help/env_prefix_sub.golden
	goldenHelpEnvPrefixSub string

	//go:embed testdata/help/example_formatting.golden
	goldenHelpExampleFormatting string

	// Golden help screens rendered by featureTestCLI and featureFieldEnvOverrideCLI.
	//go:embed testdata/help/features_active.golden
	goldenHelpFeaturesActive string

	//go:embed testdata/help/features_env_hints.golden
	goldenHelpFeaturesEnvHints string

	//go:embed testdata/help/features_inactive.golden
	goldenHelpFeaturesInactive string

	// Golden help screens covering footers, routing, disabled built-ins, precedence and required shadows.
	//go:embed testdata/help/footer_root.golden
	goldenHelpFooterRoot string

	//go:embed testdata/help/footer_sub.golden
	goldenHelpFooterSub string

	//go:embed testdata/help/hidden_subcommand.golden
	goldenHelpHiddenSubcommand string

	//go:embed testdata/help/negatable_flags.golden
	goldenHelpNegatableFlags string

	//go:embed testdata/help/nested_route_parent.golden
	goldenHelpNestedRouteParent string

	//go:embed testdata/help/no_help_root.golden
	goldenHelpNoHelpRoot string

	//go:embed testdata/help/no_help_subcommand.golden
	goldenHelpNoHelpSubcommand string

	//go:embed testdata/help/no_version_root.golden
	goldenHelpNoVersionRoot string

	//go:embed testdata/help/positional_bounds.golden
	goldenHelpPositionalBounds string

	//go:embed testdata/help/precedence_cluster.golden
	goldenHelpPrecedenceCluster string

	//go:embed testdata/help/precedence_deploy.golden
	goldenHelpPrecedenceDeploy string

	//go:embed testdata/help/precedence_root.golden
	goldenHelpPrecedenceRoot string

	//go:embed testdata/help/preceding_flags.golden
	goldenHelpPrecedingFlags string

	//go:embed testdata/help/raw_args_usage.golden
	goldenHelpRawArgsUsage string

	//go:embed testdata/help/required_help_shadow.golden
	goldenHelpRequiredHelpShadow string

	// Golden root help screen rendered by goldenCLI.
	//go:embed testdata/help/root.golden
	goldenHelpRoot string

	// Golden help screens, usage screens and section excerpts covering sections, shorts, built-in shadows, wrapping and widths.
	//go:embed testdata/help/section_arguments_shell.golden
	goldenHelpSectionArgumentsShell string

	//go:embed testdata/help/section_flags_help.golden
	goldenHelpSectionFlagsHelp string

	//go:embed testdata/help/section_flags_help_short.golden
	goldenHelpSectionFlagsHelpShort string

	//go:embed testdata/help/section_flags_why_help.golden
	goldenHelpSectionFlagsWhyHelp string

	//go:embed testdata/help/section_supported_shells.golden
	goldenHelpSectionSupportedShells string

	//go:embed testdata/help/section_tags_flags.golden
	goldenHelpSectionTagsFlags string

	//go:embed testdata/help/section_tags_subcommands.golden
	goldenHelpSectionTagsSubcommands string

	//go:embed testdata/help/section_usage_completion_flag.golden
	goldenHelpSectionUsageCompletionFlag string

	//go:embed testdata/help/section_usage_myapp_completion.golden
	goldenHelpSectionUsageMyappCompletion string

	//go:embed testdata/help/section_usage_myapp_completion_flag.golden
	goldenHelpSectionUsageMyappCompletionFlag string

	//go:embed testdata/help/session.golden
	goldenHelpSession string

	//go:embed testdata/help/short_engine_help_shadow.golden
	goldenHelpShortEngineHelpShadow string

	//go:embed testdata/help/short_engine_version_shadow.golden
	goldenHelpShortEngineVersionShadow string

	//go:embed testdata/help/short_help_alias_shadow.golden
	goldenHelpShortHelpAliasShadow string

	//go:embed testdata/help/short_help_root.golden
	goldenHelpShortHelpRoot string

	//go:embed testdata/help/short_help_shadow.golden
	goldenHelpShortHelpShadow string

	//go:embed testdata/help/short_help_subcommand.golden
	goldenHelpShortHelpSubcommand string

	//go:embed testdata/help/short_precedence_deploy.golden
	goldenHelpShortPrecedenceDeploy string

	//go:embed testdata/help/short_precedence_root.golden
	goldenHelpShortPrecedenceRoot string

	//go:embed testdata/help/short_root.golden
	goldenHelpShortRoot string

	//go:embed testdata/help/short_version_shadow.golden
	goldenHelpShortVersionShadow string

	//go:embed testdata/help/special_flags.golden
	goldenHelpSpecialFlags string

	//go:embed testdata/help/subcommand.golden
	goldenHelpSubcommand string

	//go:embed testdata/help/usage.golden
	goldenHelpUsage string

	//go:embed testdata/help/version_command.golden
	goldenHelpVersionCommand string

	//go:embed testdata/help/version_command_no_help.golden
	goldenHelpVersionCommandNoHelp string

	//go:embed testdata/help/width_columns.golden
	goldenHelpWidthColumns string

	//go:embed testdata/help/wrap.golden
	goldenHelpWrap string

	// Golden stderr screens for built-in visibility and usage-on-error scenarios, and each usage-on-error mode and parse failure.
	//go:embed testdata/errors/example_full.golden
	goldenErrorsExampleFull string

	//go:embed testdata/errors/example_omitted.golden
	goldenErrorsExampleOmitted string

	//go:embed testdata/errors/invalid_value.golden
	goldenErrorsInvalidValue string

	//go:embed testdata/errors/missing_oneof_flag.golden
	goldenErrorsMissingOneOfFlag string

	//go:embed testdata/errors/missing_required_flag.golden
	goldenErrorsMissingRequiredFlag string

	//go:embed testdata/errors/subcommand_required.golden
	goldenErrorsSubcommandRequired string

	//go:embed testdata/errors/unknown_shell.golden
	goldenErrorsUnknownShell string

	//go:embed testdata/errors/usage_default.golden
	goldenErrorsUsageDefault string

	//go:embed testdata/errors/usage_full.golden
	goldenErrorsUsageFull string

	//go:embed testdata/errors/usage_hint.golden
	goldenErrorsUsageHint string

	//go:embed testdata/errors/usage_silence.golden
	goldenErrorsUsageSilence string

	//go:embed testdata/errors/visibility_usage_full_no_version.golden
	goldenErrorsVisibilityUsageFullNoVersion string

	// Golden completion scripts generated through the app-driven completion command.
	//go:embed testdata/completion/command_bash.golden
	goldenCompletionCommandBash string

	//go:embed testdata/completion/command_powershell.golden
	goldenCompletionCommandPowershell string

	//go:embed testdata/completion/command_zsh.golden
	goldenCompletionCommandZsh string

	// Golden --why reports for the command-chain, executable-boundary,
	// bootstrap-invocation and config-document scenarios.
	//go:embed testdata/why/bootstrap_invocations.golden
	goldenWhyBootstrapInvocations string

	//go:embed testdata/why/command_chain.golden
	goldenWhyCommandChain string

	//go:embed testdata/why/config_document_origins.golden
	goldenWhyConfigDocumentOrigins string

	//go:embed testdata/why/config_document_scoped_origin.golden
	goldenWhyConfigDocumentScopedOrigin string

	//go:embed testdata/why/config_document_scoped_section.golden
	goldenWhyConfigDocumentScopedSection string

	//go:embed testdata/why/config_document_scoped_slash.golden
	goldenWhyConfigDocumentScopedSlash string

	//go:embed testdata/why/document_why_cascading.golden
	goldenWhyDocumentCascading string

	//go:embed testdata/why/document_why_cli_malformed.golden
	goldenWhyDocumentCLIMalformed string

	//go:embed testdata/why/document_why_cli_missing.golden
	goldenWhyDocumentCLIMissing string

	//go:embed testdata/why/document_why_file_in_second_tier.golden
	goldenWhyDocumentFileInSecondTier string

	//go:embed testdata/why/document_why_file_single.golden
	goldenWhyDocumentFileSingle string

	//go:embed testdata/why/document_why_label_equals_tier.golden
	goldenWhyDocumentLabelEqualsTier string

	//go:embed testdata/why/document_why_label_extends_tier.golden
	goldenWhyDocumentLabelExtendsTier string

	//go:embed testdata/why/document_why_label_inside_tier.golden
	goldenWhyDocumentLabelInsideTier string

	//go:embed testdata/why/document_why_no_file.golden
	goldenWhyDocumentNoFile string

	//go:embed testdata/why/document_why_no_file_json.golden
	goldenWhyDocumentNoFileJSON string

	//go:embed testdata/why/executable_boundary.golden
	goldenWhyExecutableBoundary string
)

// updateGolden rewrites generated golden files (completion corpus and
// completion scripts) from current output when the suite runs with -update.
// Designed goldens (help, errors, --why) have no update mode and are edited by
// hand. Review regenerated snapshots manually; the embedded copy is refreshed
// on the next compilation.
//
//nolint:gochecknoglobals // standard -update golden-refresh flag seam
var updateGolden = flag.Bool("update", false, "rewrite generated golden files from current output")

// goldenCLI is the canonical reference application: one struct exercises every
// rendering axis (description, footer, examples, sectioned and unsectioned
// flags, negatable bool, counter, map, enum, range, env, hidden, deprecated,
// and a nested subcommand) so the help, usage, and error screens share one
// fixture.
type goldenCLI struct {
	noopRunner

	Name    conga.OptionalFlag[string]            `default:"demo"                     help:"Application name"          short:"n"`
	Verbose conga.Counter                         `help:"Verbosity level"             short:"v"`
	Color   conga.OptionalFlag[bool]              `help:"Colorize output"             negatable:"true"`
	Tags    conga.OptionalFlag[map[string]string] `help:"Arbitrary tags"              short:"t"`
	Port    conga.OptionalFlag[int]               `default:"8080"                     help:"Listen port"               range:"1..65535"`
	Format  conga.OptionalFlag[string]            `enum:"json,yaml"                   help:"Output format"`
	Token   conga.OptionalFlag[string]            `env:"CONGA_TEST_GOLDEN_TOKEN"      help:"API token"`
	Output  conga.OptionalFlag[string]            `help:"Output path"                 section:"Output"`
	Legacy  conga.OptionalFlag[bool]              `deprecated:"use --name"            help:"Legacy toggle"`
	Hidden  conga.OptionalFlag[string]            `help:"Internal knob"               hidden:"true"`
	Deploy  conga.Command[goldenDeployCmd]        `section:"Lifecycle"                summary:"Deploy the application"`
	Status  conga.Command[goldenStatusCmd]        `summary:"Show status"`
	Help    conga.HelpCommand                     `summary:"Show help for a command"`
	Version conga.VersionCommand                  `summary:"Show version information"`
}

type goldenDeployCmd struct {
	Target   conga.RequiredArg[string]  `help:"Deployment target"     name:"<target>"`
	Replicas conga.OptionalFlag[int]    `default:"1"                  help:"Replica count" range:"1..100"`
	DryRun   conga.OptionalFlag[bool]   `help:"Preview changes only"`
	Reason   conga.RequiredFlag[string] `help:"Reason for deployment"`
}

func (c *goldenDeployCmd) Run(_ context.Context, _ *conga.Session) error { return nil }

type goldenStatusCmd struct {
	Detailed conga.OptionalFlag[bool] `help:"Show detailed status"`
}

func (c *goldenStatusCmd) Run(_ context.Context, _ *conga.Session) error { return nil }

func newGoldenApp() *conga.App[goldenCLI] {
	return configureGoldenApp(conga.New[goldenCLI]())
}

// configureGoldenApp applies the goldenCLI documentation identity to an app,
// so both the zero-value and constructor forms render identical screens.
func configureGoldenApp(app *conga.App[goldenCLI]) *conga.App[goldenCLI] {
	return app.
		Name("golden").
		Description("Golden reference application.").
		HelpFooter("Documentation: https://example.com/golden").
		Examples("# Deploy the api target\ngolden deploy api --reason rollout").
		Version("1.2.3")
}

// assertGolden compares got against the embedded generated golden expected,
// or rewrites the file at relativePath when the suite runs with -update. The
// path is resolved against this file's directory so tests that change the
// working directory still refresh the committed fixture. Designed goldens use
// assert.Equal directly.
func assertGolden(t *testing.T, relativePath, expected, got string) {
	t.Helper()

	if *updateGolden {
		_, file, _, _ := runtime.Caller(0)
		assert.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(file), relativePath), []byte(got), 0o644))

		return
	}

	assert.Equal(t, expected, got)
}
