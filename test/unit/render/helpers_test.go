package render_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
)

var (
	// Golden stderr screen for the version command's invoked-binary precedence error.
	//go:embed testdata/errors/version_name_precedence.golden
	goldenErrorsVersionNamePrecedence string

	// Feature-gates config fixture shared by the --why feature scenarios.
	//go:embed testdata/fixtures/feature_gentle_force.yml
	fixtureFeatureGentleForce []byte

	// Golden help screens where a built-in command sits beside config resolution.
	//go:embed testdata/help/hoist_decoder_help.golden
	goldenHelpHoistDecoderHelp string

	//go:embed testdata/help/hoist_deprecated_help.golden
	goldenHelpHoistDeprecatedHelp string

	//go:embed testdata/help/hoist_explicit_config_help.golden
	goldenHelpHoistExplicitConfigHelp string

	//go:embed testdata/help/hoist_help_command.golden
	goldenHelpHoistHelpCommand string

	//go:embed testdata/help/hoist_multi_config_help.golden
	goldenHelpHoistMultiConfigHelp string

	//go:embed testdata/help/hoist_single_config_help.golden
	goldenHelpHoistSingleConfigHelp string

	//go:embed testdata/help/hoist_subcommand_help.golden
	goldenHelpHoistSubcommandHelp string

	// Golden help screen of a root with a predictable flag type, which must
	// render without calling Predict.
	//go:embed testdata/help/predict_not_called.golden
	goldenHelpPredictNotCalled string

	// Golden sections of the bare completion help screens, compared with whySection.
	//go:embed testdata/help/section_flags_help.golden
	goldenHelpSectionFlagsHelp string

	//go:embed testdata/help/section_flags_why_help.golden
	goldenHelpSectionFlagsWhyHelp string

	//go:embed testdata/help/section_supported_shells.golden
	goldenHelpSectionSupportedShells string

	//go:embed testdata/help/section_usage_app_completion.golden
	goldenHelpSectionUsageAppCompletion string

	//go:embed testdata/help/section_usage_app_completion_flag.golden
	goldenHelpSectionUsageAppCompletionFlag string

	//go:embed testdata/help/section_usage_myapp_completion_flag.golden
	goldenHelpSectionUsageMyappCompletionFlag string

	// Golden root help screens showing the version flag with Version set and unset.
	//go:embed testdata/help/version_flag_help_wins.golden
	goldenHelpVersionFlagHelpWins string

	//go:embed testdata/help/version_flag_set.golden
	goldenHelpVersionFlagSet string

	//go:embed testdata/help/version_flag_without_version.golden
	goldenHelpVersionFlagWithoutVersion string

	// Golden help screens for the --why priority and format scenarios.
	//go:embed testdata/help/why_help_formats_json.golden
	goldenHelpWhyHelpFormatsJSON string

	//go:embed testdata/help/why_help_formats_text.golden
	goldenHelpWhyHelpFormatsText string

	//go:embed testdata/help/why_priority_completion_help.golden
	goldenHelpWhyPriorityCompletionHelp string

	//go:embed testdata/help/why_priority_help.golden
	goldenHelpWhyPriorityHelp string

	//go:embed testdata/help/why_priority_help_command.golden
	goldenHelpWhyPriorityHelpCommand string

	//go:embed testdata/help/why_priority_help_command_features.golden
	goldenHelpWhyPriorityHelpCommandFeatures string

	//go:embed testdata/help/why_priority_help_subcommand.golden
	goldenHelpWhyPriorityHelpSubcommand string

	//go:embed testdata/help/why_root_help.golden
	goldenHelpWhyRootHelp string

	//go:embed testdata/help/why_subcommand_help.golden
	goldenHelpWhySubcommandHelp string

	//go:embed testdata/help/why_subcommand_help_named.golden
	goldenHelpWhySubcommandHelpNamed string

	// Golden --why provenance reports covering the representative report shapes.
	//go:embed testdata/why/all_visible.golden
	goldenWhyAllVisible string

	//go:embed testdata/why/bool_counter.golden
	goldenWhyBoolCounter string

	//go:embed testdata/why/bool_safe_false.golden
	goldenWhyBoolSafeFalse string

	//go:embed testdata/why/bootstrap_config_key_invalid.golden
	goldenWhyBootstrapConfigKeyInvalid string

	//go:embed testdata/why/bootstrap_config_key_invalid_json.golden
	goldenWhyBootstrapConfigKeyInvalidJSON string

	//go:embed testdata/why/bootstrap_config_path_dash.golden
	goldenWhyBootstrapConfigPathDash string

	//go:embed testdata/why/bootstrap_config_path_omitted_json.golden
	goldenWhyBootstrapConfigPathOmittedJSON string

	//go:embed testdata/why/command_words_unchanged.golden
	goldenWhyCommandWordsUnchanged string

	//go:embed testdata/why/config_examples_existing.golden
	goldenWhyConfigExamplesExisting string

	//go:embed testdata/why/config_examples_suggested.golden
	goldenWhyConfigExamplesSuggested string

	//go:embed testdata/why/config_failure_cascading_partial.golden
	goldenWhyConfigFailureCascadingPartial string

	//go:embed testdata/why/config_failure_features.golden
	goldenWhyConfigFailureFeatures string

	//go:embed testdata/why/config_failure_first_hit_tier.golden
	goldenWhyConfigFailureFirstHitTier string

	//go:embed testdata/why/config_failure_missing_cli.golden
	goldenWhyConfigFailureMissingCLI string

	//go:embed testdata/why/config_failure_named_partial.golden
	goldenWhyConfigFailureNamedPartial string

	//go:embed testdata/why/config_failure_unknown_feature_deploy.golden
	goldenWhyConfigFailureUnknownFeatureDeploy string

	//go:embed testdata/why/config_failure_unknown_feature_environment.golden
	goldenWhyConfigFailureUnknownFeatureEnvironment string

	//go:embed testdata/why/config_failure_unknown_feature_force.golden
	goldenWhyConfigFailureUnknownFeatureForce string

	//go:embed testdata/why/config_failure_unknown_feature_json.golden
	goldenWhyConfigFailureUnknownFeatureJSON string

	//go:embed testdata/why/config_failure_unknown_feature_named_files.golden
	goldenWhyConfigFailureUnknownFeatureNamedFiles string

	//go:embed testdata/why/config_failure_unknown_feature_root_key.golden
	goldenWhyConfigFailureUnknownFeatureRootKey string

	//go:embed testdata/why/config_file_row_unset.golden
	goldenWhyConfigFileRowUnset string

	//go:embed testdata/why/config_file_rows_multi.golden
	goldenWhyConfigFileRowsMulti string

	//go:embed testdata/why/config_file_rows_single.golden
	goldenWhyConfigFileRowsSingle string

	//go:embed testdata/why/config_paths_cli_dollar_malformed.golden
	goldenWhyConfigPathsCLIDollarMalformed string

	//go:embed testdata/why/config_paths_conflict_cascading_good_after.golden
	goldenWhyConfigPathsConflictCascadingGoodAfter string

	//go:embed testdata/why/config_paths_conflict_cascading_good_before.golden
	goldenWhyConfigPathsConflictCascadingGoodBefore string

	//go:embed testdata/why/config_paths_conflict_then_parent.golden
	goldenWhyConfigPathsConflictThenParent string

	//go:embed testdata/why/config_paths_dir_then_file_cascading.golden
	goldenWhyConfigPathsDirThenFileCascading string

	//go:embed testdata/why/config_paths_dollar_empty_dir.golden
	goldenWhyConfigPathsDollarEmptyDir string

	//go:embed testdata/why/config_paths_env_skips.golden
	goldenWhyConfigPathsEnvSkips string

	//go:embed testdata/why/config_paths_explicit_loaded.golden
	goldenWhyConfigPathsExplicitLoaded string

	//go:embed testdata/why/config_paths_file_and_dir_same_file_cascading.golden
	goldenWhyConfigPathsFileAndDirSameFileCascading string

	//go:embed testdata/why/config_paths_file_and_dir_same_file_first_hit.golden
	goldenWhyConfigPathsFileAndDirSameFileFirstHit string

	//go:embed testdata/why/config_paths_file_then_dir_first_hit.golden
	goldenWhyConfigPathsFileThenDirFirstHit string

	//go:embed testdata/why/config_paths_file_then_dir_malformed_first_hit.golden
	goldenWhyConfigPathsFileThenDirMalformedFirstHit string

	//go:embed testdata/why/config_paths_first_hit.golden
	goldenWhyConfigPathsFirstHit string

	//go:embed testdata/why/config_paths_flag_skips.golden
	goldenWhyConfigPathsFlagSkips string

	//go:embed testdata/why/config_paths_loaded.golden
	goldenWhyConfigPathsLoaded string

	//go:embed testdata/why/config_paths_malformed_same_file_cascading_dir_first.golden
	goldenWhyConfigPathsMalformedSameFileCascadingDirFirst string

	//go:embed testdata/why/config_paths_malformed_same_file_cascading_file_first.golden
	goldenWhyConfigPathsMalformedSameFileCascadingFileFirst string

	//go:embed testdata/why/config_paths_missing.golden
	goldenWhyConfigPathsMissing string

	//go:embed testdata/why/config_paths_named_target.golden
	goldenWhyConfigPathsNamedTarget string

	//go:embed testdata/why/config_paths_omitted.golden
	goldenWhyConfigPathsOmitted string

	//go:embed testdata/why/config_paths_gated_env.golden
	goldenWhyConfigPathsGatedEnv string

	//go:embed testdata/why/config_paths_gated_flag.golden
	goldenWhyConfigPathsGatedFlag string

	//go:embed testdata/why/config_paths_named_search_paths_malformed.golden
	goldenWhyConfigPathsNamedSearchPathsMalformed string

	//go:embed testdata/why/config_paths_named_search_paths_missing.golden
	goldenWhyConfigPathsNamedSearchPathsMissing string

	//go:embed testdata/why/config_paths_unreadable_dir_after_hit.golden
	goldenWhyConfigPathsUnreadableDirAfterHit string

	//go:embed testdata/why/config_paths_unreadable_dir_cascading_after.golden
	goldenWhyConfigPathsUnreadableDirCascadingAfter string

	//go:embed testdata/why/config_paths_unreadable_dir_cascading_before.golden
	goldenWhyConfigPathsUnreadableDirCascadingBefore string

	//go:embed testdata/why/config_paths_unreadable_dir_first_hit.golden
	goldenWhyConfigPathsUnreadableDirFirstHit string

	//go:embed testdata/why/config_paths_unreadable_dir_json.golden
	goldenWhyConfigPathsUnreadableDirJSON string

	//go:embed testdata/why/config_paths_two_conflicts_cascading.golden
	goldenWhyConfigPathsTwoConflictsCascading string

	//go:embed testdata/why/config_paths_xdg_loaded.golden
	goldenWhyConfigPathsXDGLoaded string

	//go:embed testdata/why/config_paths_xdg_missing.golden
	goldenWhyConfigPathsXDGMissing string

	//go:embed testdata/why/decoders_listed.golden
	goldenWhyDecodersListed string

	//go:embed testdata/why/decoders_omitted.golden
	goldenWhyDecodersOmitted string

	//go:embed testdata/why/defaults.golden
	goldenWhyDefaults string

	//go:embed testdata/why/empty_list_json.golden
	goldenWhyEmptyListJSON string

	//go:embed testdata/why/examples_json.golden
	goldenWhyExamplesJSON string

	//go:embed testdata/why/feature_env_tags.golden
	goldenWhyFeatureEnvTags string

	//go:embed testdata/why/feature_env_tags_json.golden
	goldenWhyFeatureEnvTagsJSON string

	//go:embed testdata/why/feature_flag_origin.golden
	goldenWhyFeatureFlagOrigin string

	//go:embed testdata/why/field_env_no_detail.golden
	goldenWhyFieldEnvNoDetail string

	//go:embed testdata/why/field_env_override.golden
	goldenWhyFieldEnvOverride string

	//go:embed testdata/why/field_env_source_json.golden
	goldenWhyFieldEnvSourceJSON string

	//go:embed testdata/why/hidden_flag.golden
	goldenWhyHiddenFlag string

	//go:embed testdata/why/hoist_resolves_config_once.golden
	goldenWhyHoistResolvesConfigOnce string

	//go:embed testdata/why/map_and_features_json.golden
	goldenWhyMapAndFeaturesJSON string

	//go:embed testdata/why/map_cascade_merge.golden
	goldenWhyMapCascadeMerge string

	//go:embed testdata/why/map_entry_width.golden
	goldenWhyMapEntryWidth string

	//go:embed testdata/why/map_merge.golden
	goldenWhyMapMerge string

	//go:embed testdata/why/meta_completion.golden
	goldenWhyMetaCompletion string

	//go:embed testdata/why/meta_version.golden
	goldenWhyMetaVersion string

	//go:embed testdata/why/negated_bool.golden
	goldenWhyNegatedBool string

	//go:embed testdata/why/no_cli_features.golden
	goldenWhyNoCLIFeatures string

	//go:embed testdata/why/no_positional_args.golden
	goldenWhyNoPositionalArgs string

	//go:embed testdata/why/nonfinite_floats.golden
	goldenWhyNonfiniteFloats string

	//go:embed testdata/why/nonfinite_floats_json.golden
	goldenWhyNonfiniteFloatsJSON string

	//go:embed testdata/why/pointer_text_marshaler_json.golden
	goldenWhyPointerTextMarshalerJSON string

	//go:embed testdata/why/pointer_values.golden
	goldenWhyPointerValues string

	//go:embed testdata/why/pointer_values_json.golden
	goldenWhyPointerValuesJSON string

	//go:embed testdata/why/predict_not_called.golden
	goldenWhyPredictNotCalled string

	//go:embed testdata/why/probed_files_directory.golden
	goldenWhyProbedFilesDirectory string

	//go:embed testdata/why/probed_files_loaded.golden
	goldenWhyProbedFilesLoaded string

	//go:embed testdata/why/redacted_global_flag_only.golden
	goldenWhyRedactedGlobalFlagOnly string

	//go:embed testdata/why/redacted_global_flag_only_json.golden
	goldenWhyRedactedGlobalFlagOnlyJSON string

	//go:embed testdata/why/redacted_slice.golden
	goldenWhyRedactedSlice string

	//go:embed testdata/why/redacted_slice_json.golden
	goldenWhyRedactedSliceJSON string

	//go:embed testdata/why/redaction_badges.golden
	goldenWhyRedactionBadges string

	//go:embed testdata/why/repeated_format_json.golden
	goldenWhyRepeatedFormatJSON string

	//go:embed testdata/why/repeated_format_text.golden
	goldenWhyRepeatedFormatText string

	//go:embed testdata/why/scalar_and_domain_types_json.golden
	goldenWhyScalarAndDomainTypesJSON string

	//go:embed testdata/why/scalar_cascade_merge.golden
	goldenWhyScalarCascadeMerge string

	//go:embed testdata/why/session_disabled_text.golden
	goldenWhySessionDisabledText string

	//go:embed testdata/why/session_lifecycle_json.golden
	goldenWhySessionLifecycleJSON string

	//go:embed testdata/why/session_lifecycle_text.golden
	goldenWhySessionLifecycleText string

	//go:embed testdata/why/slice_values.golden
	goldenWhySliceValues string

	//go:embed testdata/why/subcommand_report.golden
	goldenWhySubcommandReport string

	//go:embed testdata/why/synthesized_completion_report.golden
	goldenWhySynthesizedCompletionReport string

	//go:embed testdata/why/unexpected_arg_config_failure.golden
	goldenWhyUnexpectedArgConfigFailure string

	//go:embed testdata/why/unset_rows.golden
	goldenWhyUnsetRows string
)

type noopRunner struct{}

func (*noopRunner) Run(_ context.Context, _ *conga.Session) error { return nil }

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	assert.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))

	return cfgPath
}

func normalizeWhyGolden(output string, replacements ...string) string {
	for i := 0; i+1 < len(replacements); i += 2 {
		output = strings.ReplaceAll(output, replacements[i], replacements[i+1])
	}

	return output
}

type fieldEnvExperiments struct {
	GentleForce   bool `help:"Forces all dependent tasks"`
	Packages      bool `help:"Manage Taskfile packages"`
	EnvPrecedence bool `help:"Taskfile env entries override the inherited environment"`
	Syntax        int  `enum:"1,2"                                                     help:"Syntax version (0 = off)"`
}

type featureFieldEnvCLI struct {
	Features conga.Features[fieldEnvExperiments] `config:"experiments" envprefix:"CONGA_TEST_TASK_X" flag:"feature-gates"`

	ForceAll conga.OptionalFlag[bool] `feature:"gentle-force" help:"Forces all dependent tasks"`

	Ran              bool
	ActiveGentle     bool
	ActivePrecedence bool
	ResolvedSyntax   int
}

func (c *featureFieldEnvCLI) Run(_ context.Context, _ *conga.Session) error {
	c.Ran = true
	c.ActiveGentle = c.Features.Get().GentleForce
	c.ActivePrecedence = c.Features.Get().EnvPrecedence
	c.ResolvedSyntax = c.Features.Get().Syntax

	return nil
}

type SimpleAppCLI struct {
	noopRunner

	CacheEnabled conga.OptionalFlag[bool]  `default:"true" name:"cache" negatable:"true"`
	Port         conga.OptionalFlag[int]   `default:"8080" short:"p"`
	TagList      conga.OptionalFlag[[]int] `name:"tag"     short:"t"`
}

type TestHelpRootCLI struct {
	Verbose conga.OptionalFlag[bool]          `help:"Verbose logging"     short:"v"`
	Cluster conga.Command[TestHelpClusterCmd] `summary:"Cluster commands"`
	Help    conga.HelpCommand
}

type TestHelpClusterCmd struct {
	Node conga.Command[TestHelpNodeCmd] `summary:"Node commands"`
}

type TestHelpNodeCmd struct {
	Drain conga.Command[TestHelpDrainCmd] `summary:"Drain node"`
}

type TestHelpDrainCmd struct {
	NodeID conga.RequiredArg[string]  `help:"Node ID"`
	Reason conga.RequiredFlag[string] `help:"Reason for drain"`
}

func (d *TestHelpDrainCmd) Run(_ context.Context, _ *conga.Session) error { return nil }
