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
	"github.com/conga-sh/conga/internal/assertx"
)

var (
	//go:embed testdata/fixtures/feature_gentle_force.yml
	fixtureFeatureGentleForce []byte

	// Golden --why provenance reports covering the representative report shapes.
	//go:embed testdata/why/config_failure_cascading_partial.golden
	goldenWhyConfigFailureCascadingPartial string

	//go:embed testdata/why/config_failure_first_hit_tier.golden
	goldenWhyConfigFailureFirstHitTier string

	//go:embed testdata/why/config_failure_missing_cli.golden
	goldenWhyConfigFailureMissingCLI string

	//go:embed testdata/why/config_failure_named_partial.golden
	goldenWhyConfigFailureNamedPartial string

	//go:embed testdata/why/config_paths_loaded.golden
	goldenWhyConfigPathsLoaded string

	//go:embed testdata/why/config_paths_missing.golden
	goldenWhyConfigPathsMissing string

	//go:embed testdata/why/defaults.golden
	goldenWhyDefaults string

	//go:embed testdata/why/map_cascade_merge.golden
	goldenWhyMapCascadeMerge string

	//go:embed testdata/why/map_entry_width.golden
	goldenWhyMapEntryWidth string

	//go:embed testdata/why/map_merge.golden
	goldenWhyMapMerge string

	//go:embed testdata/why/redaction_badges.golden
	goldenWhyRedactionBadges string

	//go:embed testdata/why/scalar_cascade_merge.golden
	goldenWhyScalarCascadeMerge string

	//go:embed testdata/why/subcommand_report.golden
	goldenWhySubcommandReport string
)

type noopRunner struct{}

func (*noopRunner) Run(_ context.Context, _ *conga.Session) error { return nil }

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	assert.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))

	return cfgPath
}

func assertUsageError(t *testing.T, err error) *conga.UsageError {
	t.Helper()

	assert.Error(t, err)

	usage := assertx.ErrorAs[*conga.UsageError](t, err, "expected a *conga.UsageError, got %T: %v", err, err)

	return usage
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
