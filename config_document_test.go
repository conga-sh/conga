package conga_test

import (
	"bytes"
	"context"
	"encoding"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

// documentBootstrapper is embedded by test CLIs to implement conga.Bootstrapper.
// The zero value supplies no document (the tier stays inactive); tests set doc,
// err, or onBootstrap before constructing the app.
type documentBootstrapper struct {
	doc         *conga.ConfigDocument
	err         error
	onBootstrap func(handle *conga.Bootstrap) error
}

func (c *documentBootstrapper) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	if c.onBootstrap != nil {
		return c.onBootstrap(handle)
	}

	if c.err != nil {
		return c.err
	}

	if c.doc != nil {
		handle.SetConfig(c.doc)
	}

	return nil
}

type documentBasicCLI struct {
	noopRunner
	documentBootstrapper

	Host conga.OptionalFlag[string] `default:"localhost"`
	Port conga.OptionalFlag[int]    `default:"8000"`
}

type documentSliceCLI struct {
	noopRunner
	documentBootstrapper

	Tags conga.OptionalFlag[[]string] `default:"default"`
}

type documentCounterCLI struct {
	noopRunner
	documentBootstrapper

	Verbosity conga.Counter `short:"v"`
}

type documentMapCLI struct {
	noopRunner
	documentBootstrapper

	Headers conga.OptionalFlag[map[string]string]
}

type documentSessionCLI struct {
	documentBootstrapper

	Host conga.OptionalFlag[string]
	Port conga.OptionalFlag[int]

	Loaded    []string
	Candidate []string
}

func (c *documentSessionCLI) Run(_ context.Context, session *conga.Session) error {
	c.Loaded = session.LoadedConfigFiles()
	c.Candidate = session.CandidateConfigFiles()

	return nil
}

type documentExcludedCLI struct {
	noopRunner
	documentBootstrapper

	Secret conga.OptionalFlag[string] `config:"-"`
}

type documentNamespaceCLI struct {
	noopRunner
	documentBootstrapper

	Port conga.OptionalFlag[int] `config:"network.port" default:"80"`
}

type documentEnumCLI struct {
	noopRunner
	documentBootstrapper

	Mode conga.OptionalFlag[string] `default:"dev" enum:"dev,prod"`
}

type documentDeploySubcommand struct {
	Replicas conga.OptionalFlag[int] `default:"1"`
}

func (s *documentDeploySubcommand) Run(_ context.Context, _ *conga.Session) error { return nil }

type documentSubcommandCLI struct {
	noopRunner
	documentBootstrapper

	Deploy conga.Command[documentDeploySubcommand]
}

type documentExperiments struct {
	ForceAll bool `name:"force-all"`
}

type documentFeaturesCLI struct {
	noopRunner
	documentBootstrapper

	Features conga.Features[documentExperiments] `config:"experiments" env:"-"`

	ForceAll conga.OptionalFlag[bool] `feature:"force-all"`
}

func documentWith(entries ...func(document *conga.ConfigDocument)) *conga.ConfigDocument {
	document := &conga.ConfigDocument{}
	for _, entry := range entries {
		entry(document)
	}

	return document
}

// bootstrapApp builds the app around a caller-owned root so tests can install
// their document, error, or hook on the CLI before the run. The extra cli
// reference keeps conga-lint's single-use-root check from treating the shared
// helper parameter as a throwaway root.
func bootstrapApp[T any](cli *T) *conga.App[T] {
	_ = cli

	return conga.New(cli)
}

func TestBootstrapper_DocumentOverridesDefault(t *testing.T) {
	t.Parallel()

	cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("embedded").String("host", "document.example.com")
	})}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "document.example.com", cli.Host.Get())
	assert.Equal(t, conga.SourceConfig, cli.Host.Source())
	assert.Equal(t, 8000, cli.Port.Get())
	assert.Equal(t, conga.SourceDefault, cli.Port.Source())
}

func TestBootstrapper_EnvOverridesDocument(t *testing.T) {
	t.Setenv("CONGA_TEST_LOADER_HOST", "env.example.com")

	cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("embedded").String("host", "document.example.com")
	})}

	app := bootstrapApp(cli).
		EnvPrefix("CONGA_TEST_LOADER").
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "env.example.com", cli.Host.Get())
	assert.Equal(t, conga.SourceEnv, cli.Host.Source())
}

func TestBootstrapper_CLIOverridesDocument(t *testing.T) {
	t.Parallel()

	cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("embedded").String("host", "document.example.com")
	})}

	app := bootstrapApp(cli).
		Args([]string{"--host", "cli.example.com"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "cli.example.com", cli.Host.Get())
	assert.Equal(t, conga.SourceCLI, cli.Host.Source())
}

func TestBootstrapper_SliceFlagFromDocument(t *testing.T) {
	t.Parallel()

	cli := &documentSliceCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("embedded").List("tags", []string{"alpha", "beta"})
	})}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{"alpha", "beta"}, cli.Tags.Get())
	assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
}

func TestBootstrapper_SliceFlagCLIOverridesDocument(t *testing.T) {
	t.Parallel()

	cli := &documentSliceCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("embedded").List("tags", []string{"alpha", "beta"})
	})}

	app := bootstrapApp(cli).
		Args([]string{"--tags", "cli-one", "--tags", "cli-two"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{"cli-one", "cli-two"}, cli.Tags.Get())
	assert.Equal(t, conga.SourceCLI, cli.Tags.Source())
}

func TestBootstrapper_CounterFromDocument(t *testing.T) {
	t.Parallel()

	cli := &documentCounterCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("embedded").String("verbosity", "2")
	})}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 2, cli.Verbosity.Get())
	assert.Equal(t, conga.SourceConfig, cli.Verbosity.Source())
}

func TestBootstrapper_MapFlagMergesAcrossTiers(t *testing.T) {
	t.Parallel()

	cli := &documentMapCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Map("headers", map[string]string{"region": "eu", "shared": "document"})
	})}

	app := bootstrapApp(cli).
		Args([]string{"--headers", "shared=cli", "--headers", "team=core"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"region": "eu", "shared": "cli", "team": "core"}, cli.Headers.Get())
	assert.Equal(t, conga.SourceCLI, cli.Headers.Source())
}

func TestBootstrapper_MapFlagSectionStringifiesTypedEntries(t *testing.T) {
	t.Parallel()

	cli := &documentMapCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Section("headers").String("Region", "eu").Int("team", 3)
	})}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"Region": "eu", "team": "3"}, cli.Headers.Get())
	assert.Equal(t, conga.SourceConfig, cli.Headers.Source())
}

func TestBootstrapper_NilDocumentLeavesTierInactive(t *testing.T) {
	t.Parallel()

	cli := new(documentBasicCLI)

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "localhost", cli.Host.Get())
	assert.Equal(t, conga.SourceDefault, cli.Host.Source())
}

func TestBootstrapper_EmptyDocumentLeavesDefaults(t *testing.T) {
	t.Parallel()

	cli := &documentBasicCLI{doc: &conga.ConfigDocument{}}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "localhost", cli.Host.Get())
	assert.Equal(t, conga.SourceDefault, cli.Host.Source())
}

func TestBootstrapper_PlainErrorExitsOneWithoutPrefix(t *testing.T) {
	t.Parallel()

	var stderrBuffer bytes.Buffer

	exitCode := -1

	cli := &documentBasicCLI{err: errors.New("taskrc unreadable")}

	app := bootstrapApp(cli).
		ExitFunc(func(code int) { exitCode = code }).
		Stderr(&stderrBuffer).
		Args([]string{})

	err := app.Run()
	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "taskrc unreadable", err.Error())

	app.Exit(err)

	assert.Equal(t, 1, exitCode)
}

func TestBootstrapper_UnknownKeyFailsWithSuggestion(t *testing.T) {
	t.Parallel()

	cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").String("hots", "typo.example.com")
	})}

	app := bootstrapApp(cli).
		Name("app").
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown key "hots" in command "app"`, err.Error())
	assert.Equal(t, `did you mean "host"?`, errlines.Hint(err))
	assert.Equal(t, []string{`set by taskrc`}, errlines.Origins(err))
}

func TestBootstrapper_ExcludedFlagRejected(t *testing.T) {
	t.Parallel()

	cli := &documentExcludedCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").String("secret", "leaked")
	})}

	app := bootstrapApp(cli).
		Name("app").
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Contains(t, err.Error(), `key "secret" is excluded from config files in command "app"`)
}

func TestBootstrapper_SubcommandSection(t *testing.T) {
	t.Parallel()

	cli := &documentSubcommandCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Section("deploy").Int("replicas", 3)
	})}

	app := bootstrapApp(cli).
		Args([]string{"deploy"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 3, cli.Deploy.Get().Replicas.Get())
	assert.Equal(t, conga.SourceConfig, cli.Deploy.Get().Replicas.Source())
}

func TestBootstrapper_NamespaceSection(t *testing.T) {
	t.Parallel()

	cli := &documentNamespaceCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Section("network").Int("port", 9090)
	})}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 9090, cli.Port.Get())
	assert.Equal(t, conga.SourceConfig, cli.Port.Source())
}

func TestBootstrapper_EnumViolationMatchesFileMessageShape(t *testing.T) {
	t.Parallel()

	cli := &documentEnumCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").String("mode", "staging")
	})}

	app := bootstrapApp(cli).
		Name("app").
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid value "staging" for flag --mode`, err.Error())
	assert.Equal(t, `accepted values: dev, prod`, errlines.Note(err))
	assert.Contains(t, conga.DiagnosticOf(err).Render(), `from: config key "mode"`)
}

func TestBootstrapper_RangeViolationMatchesFileMessageShape(t *testing.T) {
	t.Parallel()

	type RangeCLI struct {
		noopRunner
		documentBootstrapper

		Workers conga.OptionalFlag[int] `default:"2" range:"1..8"`
	}

	cli := &RangeCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Int("workers", 64)
	})}

	app := bootstrapApp(cli).
		Name("app").
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Contains(t, err.Error(), "for flag --workers")
}

func TestBootstrapper_CoercionViolationAttributesToConfig(t *testing.T) {
	t.Parallel()

	cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").String("port", "not-a-number")
	})}

	app := bootstrapApp(cli).
		Name("app").
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Contains(t, err.Error(), `for flag --port`)
	assert.Contains(t, conga.DiagnosticOf(err).Render(), `from: config key "port"`)
}

func TestBootstrapper_WhyReportsOrigins(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := &documentMapCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Map("headers", map[string]string{"region": "eu"})
	})}

	app := bootstrapApp(cli).
		EnableWhy().
		Stdout(&stdoutBuffer).
		Args([]string{"--why"})

	err := app.Run()

	output := stdoutBuffer.String()

	assert.NoError(t, err)
	assert.Contains(t, output, "--headers")
	assert.Contains(t, output, "config (taskrc)")
	assert.Contains(t, output, "loaded")
	assert.NotContains(t, output, "loaded: taskrc")
}

// TestBootstrapper_SourceDetailReportsOrigin pins that a document-supplied
// scalar records the application-supplied origin label as its source detail,
// matching the map-flag behavior.
func TestBootstrapper_SourceDetailReportsOrigin(t *testing.T) {
	t.Parallel()

	cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("profile dev").Int("port", 7100)
	})}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, conga.SourceConfig, cli.Port.Source())
	assert.Equal(t, "profile dev", cli.Port.SourceDetail())
}

// TestBootstrapper_SourceDetailFallsBackToConfigKey pins the documented
// fallback: when the document supplies no origin for a key, the source detail
// reports the matched configuration key.
func TestBootstrapper_SourceDetailFallsBackToConfigKey(t *testing.T) {
	t.Parallel()

	cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("").Int("port", 7100)
	})}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, conga.SourceConfig, cli.Port.Source())
	assert.Equal(t, "port", cli.Port.SourceDetail())
}

func TestBootstrapper_ScopedOriginSeparatesDetailFromConfigPath(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("pipeline.local.yaml").Scope("pipeline deploy").Int("port", 9200)
	})}

	app := bootstrapApp(cli).
		Name("app").
		EnableWhy().
		Stdout(&stdoutBuffer).
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "pipeline.local.yaml › pipeline deploy", cli.Port.SourceDetail())

	rows, configPaths, found := strings.Cut(stdoutBuffer.String(), "Config paths:")

	assert.True(t, found)
	assert.Contains(t, rows, "config (pipeline.local.yaml › pipeline deploy)")
	assert.Contains(t, configPaths, "pipeline.local.yaml")
	assert.Contains(t, configPaths, "loaded")
	assert.NotContains(t, configPaths, "pipeline deploy")
}

func TestBootstrapper_ScopedSectionSeparatesDetailFromConfigPath(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := &documentMapCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Scope("profile dev").Section("headers").String("region", "eu")
	})}

	app := bootstrapApp(cli).
		Name("app").
		EnableWhy().
		Stdout(&stdoutBuffer).
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)

	rows, configPaths, found := strings.Cut(stdoutBuffer.String(), "Config paths:")

	assert.True(t, found)
	assert.Contains(t, rows, "region=██████")
	assert.Contains(t, rows, "config (taskrc › profile dev)")
	assert.Contains(t, configPaths, "taskrc")
	assert.NotContains(t, configPaths, "profile dev")
}

func TestBootstrapper_SessionAccessorsExcludeScope(t *testing.T) {
	t.Parallel()

	cli := &documentSessionCLI{doc: documentWith(
		func(document *conga.ConfigDocument) {
			document.From("taskrc").Scope("profile dev").String("host", "document.example.com")
		},
		func(document *conga.ConfigDocument) {
			document.From("taskrc").Scope("profile prod").Int("port", 9200)
		},
	)}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{"taskrc"}, cli.Loaded)
	assert.Equal(t, []string{"taskrc"}, cli.Candidate)
}

func TestBootstrapper_WhyAttributesAppError(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := &documentBasicCLI{err: errors.New("taskrc unreadable")}

	app := bootstrapApp(cli).
		Name("app").
		EnableWhy().
		Stdout(&stdoutBuffer).
		Args([]string{"--why"})

	err := app.Run()

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "taskrc unreadable")
}

func TestBootstrapper_WhyValidationFailureReportsUniqueCandidate(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").String("hots", "typo.example.com")
	})}

	app := bootstrapApp(cli).
		Name("app").
		EnableWhy().
		Stdout(&stdoutBuffer).
		Args([]string{"--why"})

	err := app.Run()

	assert.Error(t, err)
	assert.Contains(t, err.Error(), `unknown key "hots"`)
}

func TestBootstrapper_SessionAccessorsReportOrigins(t *testing.T) {
	t.Parallel()

	cli := &documentSessionCLI{doc: documentWith(
		func(document *conga.ConfigDocument) {
			document.From("taskrc").String("host", "document.example.com")
		},
		func(document *conga.ConfigDocument) {
			document.From("embedded").Int("port", 9200)
		},
	)}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{"taskrc", "embedded"}, cli.Loaded)
	assert.Equal(t, []string{"taskrc", "embedded"}, cli.Candidate)
}

func TestBootstrapper_FeatureGateFromDocument(t *testing.T) {
	t.Parallel()

	cli := &documentFeaturesCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Map("experiments", map[string]string{"force-all": "true"})
	})}

	app := bootstrapApp(cli).
		EnableFeatures().
		Args([]string{"--force-all"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Features.Get().ForceAll)
	assert.Equal(t, conga.SourceConfig, cli.Features.Source())
	assert.True(t, cli.ForceAll.Get())
	assert.Equal(t, conga.SourceCLI, cli.ForceAll.Source())
}

func TestBootstrapper_FeatureGateOffPrunesFlag(t *testing.T) {
	t.Parallel()

	cli := &documentFeaturesCLI{doc: &conga.ConfigDocument{}}

	app := bootstrapApp(cli).
		EnableFeatures().
		Args([]string{"--force-all"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestBootstrapper_FeatureEnvChannelExcluded(t *testing.T) {
	t.Setenv("CONGA_TEST_LOADER_FEATURES", "force-all=true")

	cli := &documentFeaturesCLI{doc: &conga.ConfigDocument{}}

	app := bootstrapApp(cli).
		EnableFeatures().
		EnvPrefix("CONGA_TEST_LOADER").
		Args([]string{"--force-all"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestBootstrapper_FeatureInvalidValueIsNotAUsageError(t *testing.T) {
	t.Parallel()

	cli := &documentFeaturesCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Map("experiments", map[string]string{"force-all": "maybe"})
	})}

	app := bootstrapApp(cli).
		EnableFeatures().
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid boolean value "maybe" for feature "force-all"`, err.Error())
	assert.Equal(t, `expected true or false (or 1 or 0)`, errlines.Note(err))
	assert.Equal(t, []string{`config key "experiments.force-all" set by taskrc`}, errlines.Origins(err))
}

func TestBootstrapper_CompletionReflectsDocumentGate(t *testing.T) {
	t.Parallel()

	cli := &documentFeaturesCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Map("experiments", map[string]string{"force-all": "true"})
	})}

	app := bootstrapApp(cli).
		EnableFeatures().
		EnableCompletion()

	invoked, _ := app.CompleteForShell("fish", []string{"--"})

	values := make(map[string]bool, len(invoked.Items))

	for _, item := range invoked.Items {
		values[item.Value] = true
	}

	assert.True(t, values["--force-all"])
}

func TestBootstrapper_CompletionPrunesDisabledGate(t *testing.T) {
	t.Parallel()

	cli := &documentFeaturesCLI{doc: &conga.ConfigDocument{}}

	app := bootstrapApp(cli).
		EnableFeatures().
		EnableCompletion()

	invoked, _ := app.CompleteForShell("fish", []string{"--"})

	values := make(map[string]bool, len(invoked.Items))

	for _, item := range invoked.Items {
		values[item.Value] = true
	}

	assert.False(t, values["--force-all"])
}

func TestBootstrapper_CompletionInvokesBootstrapOnce(t *testing.T) {
	t.Parallel()

	var invocations atomic.Int32

	cli := &documentFeaturesCLI{}
	cli.onBootstrap = func(*conga.Bootstrap) error {
		invocations.Add(1)

		return nil
	}

	app := bootstrapApp(cli).
		EnableFeatures().
		EnableCompletion()

	app.CompleteForShell("fish", []string{"--"})

	assert.Equal(t, int32(1), invocations.Load())
}

func TestBootstrapper_RunsOncePerRun(t *testing.T) {
	t.Parallel()

	var invocations atomic.Int32

	cli := &documentFeaturesCLI{}
	cli.onBootstrap = func(*conga.Bootstrap) error {
		invocations.Add(1)

		return nil
	}

	app := bootstrapApp(cli).
		EnableFeatures().
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, int32(1), invocations.Load())
}

func TestBootstrapper_RunsOnceAcrossWhy(t *testing.T) {
	t.Parallel()

	var invocations atomic.Int32

	var stdoutBuffer bytes.Buffer

	cli := &documentFeaturesCLI{}
	cli.onBootstrap = func(*conga.Bootstrap) error {
		invocations.Add(1)

		return nil
	}

	app := bootstrapApp(cli).
		EnableFeatures().
		EnableWhy().
		Stdout(&stdoutBuffer).
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, int32(1), invocations.Load())
}

func TestBootstrapper_RunsForHelpWhenFeaturesEnabled(t *testing.T) {
	t.Parallel()

	var invocations atomic.Int32

	var stdoutBuffer bytes.Buffer

	cli := &documentFeaturesCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Map("experiments", map[string]string{"force-all": "true"})
	})}
	cli.onBootstrap = func(handle *conga.Bootstrap) error {
		invocations.Add(1)
		handle.SetConfig(cli.doc)

		return nil
	}

	app := bootstrapApp(cli).
		EnableFeatures().
		Stdout(&stdoutBuffer).
		Args([]string{"--help"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, int32(1), invocations.Load())
	assert.Contains(t, stdoutBuffer.String(), "--force-all")
}

func TestBootstrapper_HelpWithoutFeaturesSkipsBootstrap(t *testing.T) {
	t.Parallel()

	var invocations atomic.Int32

	var stdoutBuffer bytes.Buffer

	cli := &documentBasicCLI{}
	cli.onBootstrap = func(*conga.Bootstrap) error {
		invocations.Add(1)

		return nil
	}

	app := bootstrapApp(cli).
		Stdout(&stdoutBuffer).
		Args([]string{"--help"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, int32(0), invocations.Load())
}

func TestBootstrapper_VersionSkipsBootstrap(t *testing.T) {
	t.Parallel()

	var invocations atomic.Int32

	cli := &documentFeaturesCLI{}
	cli.onBootstrap = func(*conga.Bootstrap) error {
		invocations.Add(1)

		return nil
	}

	app := bootstrapApp(cli).
		EnableFeatures().
		Args([]string{"--version"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, int32(0), invocations.Load())
}

func TestConfigDocument_RepeatedStringLastValueWins(t *testing.T) {
	t.Parallel()

	cli := &documentBasicCLI{doc: documentWith(
		func(document *conga.ConfigDocument) {
			document.From("first").String("host", "first.example.com")
		},
		func(document *conga.ConfigDocument) {
			document.From("second").String("host", "second.example.com")
		},
	)}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "second.example.com", cli.Host.Get())
}

func TestConfigDocument_SectionRecordsMapEntry(t *testing.T) {
	t.Parallel()

	cli := &documentMapCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Section("headers").String("region", "eu")
	})}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"region": "eu"}, cli.Headers.Get())
	assert.Equal(t, conga.SourceConfig, cli.Headers.Source())
}

func TestConfigDocument_SectionAcceptsTypedValue(t *testing.T) {
	t.Parallel()

	cli := &documentFeaturesCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Section("experiments").Bool("force-all", true)
	})}

	app := bootstrapApp(cli).
		EnableFeatures().
		Args([]string{"--force-all"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Features.Get().ForceAll)
	assert.True(t, cli.ForceAll.Get())
}

func TestConfigDocument_SectionOverlaysEarlierMap(t *testing.T) {
	t.Parallel()

	cli := &documentMapCLI{doc: documentWith(
		func(document *conga.ConfigDocument) {
			document.From("base").Map("headers", map[string]string{"region": "eu", "shared": "base"})
		},
		func(document *conga.ConfigDocument) {
			document.From("workspace").Section("headers").String("shared", "overlay")
		},
	)}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"region": "eu", "shared": "overlay"}, cli.Headers.Get())
}

func TestConfigDocument_MapWriteMergesWithEarlierEntries(t *testing.T) {
	t.Parallel()

	cli := &documentMapCLI{doc: documentWith(
		func(document *conga.ConfigDocument) {
			document.From("overlay").Section("headers").String("region", "eu")
		},
		func(document *conga.ConfigDocument) {
			document.From("replacement").Map("headers", map[string]string{"team": "core"})
		},
	)}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"region": "eu", "team": "core"}, cli.Headers.Get())
}

func TestConfigDocument_RepeatedSectionEntryLastValueWins(t *testing.T) {
	t.Parallel()

	cli := &documentMapCLI{doc: documentWith(
		func(document *conga.ConfigDocument) {
			document.From("first").Section("headers").String("region", "eu")
		},
		func(document *conga.ConfigDocument) {
			document.From("second").Section("headers").String("region", "us")
		},
	)}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"region": "us"}, cli.Headers.Get())
}

func TestConfigDocument_UnknownSectionIsNotAUsageError(t *testing.T) {
	t.Parallel()

	cli := &documentMapCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Section("header").String("region", "eu")
	})}

	app := bootstrapApp(cli).
		Name("app").
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown section "header" in command "app"`, err.Error())
	assert.Equal(t, `did you mean "headers"?`, errlines.Hint(err))
	assert.Equal(t, []string{`set by taskrc`}, errlines.Origins(err))
}

func TestBootstrapper_ContextCommandPath(t *testing.T) {
	t.Parallel()

	var commandPath string

	cli := &documentSubcommandCLI{}
	cli.onBootstrap = func(handle *conga.Bootstrap) error {
		commandPath = handle.Path()

		return nil
	}

	app := bootstrapApp(cli).
		Name("app").
		Args([]string{"deploy"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "app deploy", commandPath)
}

func TestBootstrapper_ContextLookupEnv(t *testing.T) {
	t.Setenv("CONGA_TEST_LOADER_CONTEXT_KEY", "context-value")

	var (
		value   string
		found   bool
		missing bool
	)

	cli := &documentBasicCLI{}
	cli.onBootstrap = func(handle *conga.Bootstrap) error {
		value, found = handle.LookupEnv("CONGA_TEST_LOADER_CONTEXT_KEY")
		_, missing = handle.LookupEnv("CONGA_TEST_LOADER_CONTEXT_MISSING")

		return nil
	}

	app := bootstrapApp(cli).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "context-value", value)
	assert.True(t, found)
	assert.False(t, missing)
}

func TestConfigDocument_SectionOnScalarFlagReportsGotAMap(t *testing.T) {
	t.Parallel()

	cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Section("port").Int("http", 8080)
	})}

	app := bootstrapApp(cli).
		Name("app").
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid integer value for flag --port`, err.Error())
	assert.Equal(t, "got a map", errlines.Note(err))
	assert.Equal(t, []string{`config key "port" set by taskrc`}, errlines.Origins(err))
}

func TestBootstrapper_ScopedOriginWithSlashAndCollidingBasenames(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("/srv/prod/pipelines/pipeline.yaml").Scope("jobs/deploy").String("host", "prod.example.com")
		document.From("/srv/dev/pipelines/pipeline.yaml").Scope("jobs/release").Int("port", 9200)
	})}

	app := bootstrapApp(cli).
		Name("app").
		EnableWhy().
		Stdout(&stdoutBuffer).
		Args([]string{"--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "/srv/prod/pipelines/pipeline.yaml › jobs/deploy", cli.Host.SourceDetail())
	assert.Equal(t, "/srv/dev/pipelines/pipeline.yaml › jobs/release", cli.Port.SourceDetail())

	output := stdoutBuffer.String()

	assert.Contains(t, output, "config (/srv/prod/.../pipeline.yaml › jobs/deploy)")
	assert.Contains(t, output, "config (/srv/dev/.../pipeline.yaml › jobs/release)")
	assert.NotContains(t, output, "config (deploy)")
	assert.NotContains(t, output, "config (release)")
	assert.Contains(t, output, "/srv/prod/pipelines/pipeline.yaml")
	assert.Contains(t, output, "/srv/dev/pipelines/pipeline.yaml")
}

func TestConfigDocument_ListsBindItemsAsWritten(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		write func(builder conga.ConfigBuilder) conga.ConfigBuilder
		want  []string
	}{
		{"strings keep commas", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.List("tags", []string{"a,b", "c"}) }, []string{"a,b", "c"}},
		{"keeps spaces", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.List("tags", []string{" a ", "b"}) }, []string{" a ", "b"}},
		{"empty strings", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.List("tags", []string{"a", ""}) }, []string{"a", ""}},
		{"nil list is an empty list", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.List("tags", nil) }, []string{}},
		{"empty list", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.List("tags", []string{}) }, []string{}},
		{"string splits like the command line", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.String("tags", " a , b ") }, []string{"a", "b"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cli := &documentSliceCLI{doc: documentWith(func(document *conga.ConfigDocument) {
				testCase.write(document.From("embedded"))
			})}

			app := bootstrapApp(cli).Args([]string{})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, testCase.want, cli.Tags.Get())
			assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
		})
	}
}

func TestConfigDocument_ListIsCopiedWhenWritten(t *testing.T) {
	t.Parallel()

	items := []string{"a", "b"}

	cli := &documentSliceCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("embedded").List("tags", items)
		items[0] = "changed"
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, cli.Tags.Get())
}

func TestConfigDocument_MapForScalarFlagIsRejected(t *testing.T) {
	t.Parallel()

	cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Map("host", map[string]string{"a": "b"})
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid string value for flag --host`, err.Error())
	assert.Equal(t, "got a map", errlines.Note(err))
	assert.Equal(t, []string{`config key "host" set by taskrc`}, errlines.Origins(err))
}

func TestConfigDocument_ListForScalarFlagWithoutOriginNamesOnlyTheKey(t *testing.T) {
	t.Parallel()

	cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("").List("port", []string{"1", "2"})
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid integer value for flag --port`, err.Error())
	assert.Equal(t, "got a list", errlines.Note(err))
	assert.Equal(t, []string{`config key "port"`}, errlines.Origins(err))
}

func TestConfigDocument_MapForSliceFlagIsRejected(t *testing.T) {
	t.Parallel()

	cli := &documentSliceCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Map("tags", map[string]string{"a": "b"})
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid string value for flag --tags`, err.Error())
	assert.Equal(t, "got a map", errlines.Note(err))
	assert.Equal(t, []string{`config key "tags" set by taskrc`}, errlines.Origins(err))
}

func TestConfigDocument_ListForFeatureEntryIsRejected(t *testing.T) {
	t.Parallel()

	cli := &documentFeaturesCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Section("experiments").List("force-all", []string{"true"})
	})}

	app := bootstrapApp(cli).EnableFeatures().Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid boolean value for feature "force-all"`, err.Error())
	assert.Equal(t, "got a list", errlines.Note(err))
	assert.Equal(t, []string{`config key "experiments.force-all" set by taskrc`}, errlines.Origins(err))
}

func TestConfigDocument_ShapeErrorNamesTheScopedOrigin(t *testing.T) {
	t.Parallel()

	cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("pipeline.yaml").Scope("deploy step").List("host", []string{"a"})
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid string value for flag --host`, err.Error())
	assert.Equal(t, "got a list", errlines.Note(err))
	assert.Equal(t, []string{`config key "host" set by pipeline.yaml › deploy step`}, errlines.Origins(err))
}

func documentByteSize(t *testing.T, text string) conga.ByteSize {
	t.Helper()

	var size conga.ByteSize

	assert.NoError(t, size.UnmarshalText([]byte(text)))

	return size
}

func TestConfigDocument_TextBindsMarshaledValue(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		value encoding.TextMarshaler
		want  string
	}{
		{"net.IP", net.IPv4(10, 0, 0, 1), "10.0.0.1"},
		{"nil net.IP marshals to empty", net.IP(nil), ""},
		{"time.Time", time.Date(2026, 2, 1, 3, 4, 5, 0, time.UTC), "2026-02-01T03:04:05Z"},
		{"netip.Addr", netip.MustParseAddr("192.0.2.7"), "192.0.2.7"},
		{"conga.ByteSize", documentByteSize(t, "2KiB"), "2KiB"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
				document.From("embedded").Text("host", testCase.value)
			})}

			app := bootstrapApp(cli).Args([]string{})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, testCase.want, cli.Host.Get())
			assert.Equal(t, conga.SourceConfig, cli.Host.Source())
		})
	}
}

// documentSizeCLI has one flag per typed ConfigBuilder value method.
type documentSizeCLI struct {
	noopRunner
	documentBootstrapper

	Name    conga.OptionalFlag[string]
	Verbose conga.OptionalFlag[bool]
	Count   conga.OptionalFlag[int64]
	Small   conga.OptionalFlag[int8]
	Limit   conga.OptionalFlag[uint64]
	Byte    conga.OptionalFlag[uint8]
	Ratio   conga.OptionalFlag[float64]
	Single  conga.OptionalFlag[float32]
	Timeout conga.OptionalFlag[time.Duration]
}

func TestConfigDocument_TypedValueMethodsBind(t *testing.T) {
	t.Parallel()

	cli := &documentSizeCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		var (
			count   int64   = -9000000000
			limit   uint64  = 18446744073709551615
			ratio           = 0.25
			single  float32 = 0.1
			byteVal uint8   = 255
		)

		document.From("embedded").
			String("name", "web").
			Bool("verbose", true).
			Int("count", count).
			Int("small", int8(-8)).
			Uint("limit", limit).
			Uint("byte", byteVal).
			Float("ratio", ratio).
			Float("single", single).
			Duration("timeout", 90*time.Minute)
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "web", cli.Name.Get())
	assert.True(t, cli.Verbose.Get())
	assert.Equal(t, int64(-9000000000), cli.Count.Get())
	assert.Equal(t, int8(-8), cli.Small.Get())
	assert.Equal(t, uint64(18446744073709551615), cli.Limit.Get())
	assert.Equal(t, uint8(255), cli.Byte.Get())
	assert.Equal(t, 0.25, cli.Ratio.Get())
	assert.Equal(t, float32(0.1), cli.Single.Get())
	assert.Equal(t, 90*time.Minute, cli.Timeout.Get())
	assert.Equal(t, conga.SourceConfig, cli.Timeout.Source())
}

func TestConfigDocument_TypedValueMethodsFormatTheStoredText(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		write func(builder conga.ConfigBuilder) conga.ConfigBuilder
		want  string
	}{
		{"int", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.Int("name", 42) }, "42"},
		{"int16", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.Int("name", int16(-16)) }, "-16"},
		{"int32", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.Int("name", int32(32)) }, "32"},
		{"uint", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.Uint("name", uint(8080)) }, "8080"},
		{"uint16", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.Uint("name", uint16(65535)) }, "65535"},
		{"uint32", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.Uint("name", uint32(7)) }, "7"},
		{"float32 keeps its own precision", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.Float("name", float32(0.1)) }, "0.1"},
		{"float64", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.Float("name", 1.5) }, "1.5"},
		{"decimal literal", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.Float("name", 1.0) }, "1"},
		{"duration", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.Duration("name", 5*time.Second) }, "5s"},
		{"false", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.Bool("name", false) }, "false"},
		{"empty string", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.String("name", "") }, ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cli := &documentSizeCLI{doc: documentWith(func(document *conga.ConfigDocument) {
				testCase.write(document.From("embedded"))
			})}

			app := bootstrapApp(cli).Args([]string{})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, testCase.want, cli.Name.Get())
		})
	}
}

func TestConfigDocument_ScopeReplacesAndClears(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name   string
		origin string
		scope  func(builder conga.ConfigBuilder) conga.ConfigBuilder
		want   string
	}{
		{"replaced", "f.yaml", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.Scope("a").Scope("b") }, "f.yaml › b"},
		{"cleared", "f.yaml", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.Scope("a").Scope("") }, "f.yaml"},
		{"ignored without an origin", "", func(b conga.ConfigBuilder) conga.ConfigBuilder { return b.Scope("dev") }, "host"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cli := &documentBasicCLI{doc: documentWith(func(document *conga.ConfigDocument) {
				testCase.scope(document.From(testCase.origin)).String("host", "h")
			})}

			app := bootstrapApp(cli).Args([]string{})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, testCase.want, cli.Host.SourceDetail())
		})
	}
}

func TestConfigDocument_BuildersAreValues(t *testing.T) {
	t.Parallel()

	cli := &documentSubcommandCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		base := document.From("f.yaml")
		scoped := base.Scope("deploy step")
		section := scoped.Section("deploy")

		section.Int("replicas", 3)
		base.String("other", "")
	})}

	app := bootstrapApp(cli).Name("app").Args([]string{"deploy"})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown key "other" in command "app"`, err.Error())
	assert.Equal(t, []string{`set by f.yaml`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

type documentPoolCLI struct {
	noopRunner
	documentBootstrapper

	MaxConns conga.OptionalFlag[int]    `config:"db.pool.max" default:"1"`
	Host     conga.OptionalFlag[string] `config:"db.host"`
}

func TestConfigDocument_NestedSectionsBindMultiLevelNamespaces(t *testing.T) {
	t.Parallel()

	cli := &documentPoolCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		db := document.From("f.yaml").Section("db")
		db.Section("pool").Int("max", 5)
		db.String("host", "db1")
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 5, cli.MaxConns.Get())
	assert.Equal(t, "db1", cli.Host.Get())
}

type documentMetaCLI struct {
	noopRunner
	documentBootstrapper

	Labels conga.OptionalFlag[map[string]string] `config:"meta.labels"`
}

func TestConfigDocument_MapUnderDottedTagUsesSection(t *testing.T) {
	t.Parallel()

	cli := &documentMetaCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("f.yaml").Section("meta").Map("labels", map[string]string{"b": "2", "a": "1"})
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.Labels.Get())
}

func TestConfigDocument_DottedMapEntryKeysAreNotSplit(t *testing.T) {
	t.Parallel()

	cli := &documentMapCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("f.yaml").Section("headers").String("app.kubernetes.io/name", "web")
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"app.kubernetes.io/name": "web"}, cli.Headers.Get())
}

func TestConfigDocument_DepthThreeMapAndSiblingWrites(t *testing.T) {
	t.Parallel()

	type depthCLI struct {
		noopRunner
		documentBootstrapper

		Labels conga.OptionalFlag[map[string]string] `config:"deploy.meta.labels"`
	}

	cli := &depthCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		meta := document.From("f.yaml").Section("deploy").Section("meta")
		meta.Map("labels", map[string]string{"a": "1", "b": "2"})
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.Labels.Get())

	siblings := &depthCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		labels := document.From("f.yaml").Section("deploy").Section("meta").Section("labels")
		labels.String("a", "1")
		labels.String("b", "2")
	})}

	siblingsApp := bootstrapApp(siblings).Args([]string{})

	err = siblingsApp.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"a": "1", "b": "2"}, siblings.Labels.Get())
}

func TestConfigDocument_PathsWithDotsDoNotCollide(t *testing.T) {
	t.Parallel()

	cli := &documentMapCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("one").Section("headers").Section("a.b").String("c", "x")
		document.From("two").Section("headers").Section("a").String("b.c", "y")
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid string value for flag --headers`, err.Error())
	assert.Equal(t, `entry "a.b" is a map`, errlines.Note(err))
	assert.Equal(t, []string{`config key "headers" set by one`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestConfigDocument_KeysInOneSectionKeepIndependentOrigins(t *testing.T) {
	t.Parallel()

	cli := &documentSubcommandCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("one.yaml").Scope("s1").Section("deploy").Int("replicas", 3)
	})}

	app := bootstrapApp(cli).Args([]string{"deploy"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "one.yaml › s1", cli.Deploy.Get().Replicas.SourceDetail())

	type twoCLI struct {
		noopRunner
		documentBootstrapper

		Host conga.OptionalFlag[string] `config:"app.host"`
		Port conga.OptionalFlag[int]    `config:"app.port"`
	}

	two := &twoCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("one.yaml").Scope("s1").Section("app").String("host", "h")
		document.From("two.yaml").Scope("s2").Section("app").Int("port", 9)
	})}

	twoApp := bootstrapApp(two).Args([]string{})

	err = twoApp.Run()

	assert.NoError(t, err)
	assert.Equal(t, "one.yaml › s1", two.Host.SourceDetail())
	assert.Equal(t, "two.yaml › s2", two.Port.SourceDetail())
}

func TestConfigDocument_MixedWritesKeepChronologicalOrder(t *testing.T) {
	t.Parallel()

	cli := &documentMapCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("one").Section("headers").String("a", "1")
		document.From("two").String("headers", "a=2,b=2")
		document.From("three").Section("headers").String("a", "3")
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"a": "3", "b": "2"}, cli.Headers.Get())
}

func TestConfigDocument_EmptyMapWritesNothing(t *testing.T) {
	t.Parallel()

	cli := &documentMapCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("one").Map("headers", nil)
		document.From("one").Map("headers", map[string]string{})
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, conga.SourceNone, cli.Headers.Source())
}

func TestConfigDocument_ListClearsAnOptionalList(t *testing.T) {
	t.Parallel()

	cli := &documentSliceCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("one").List("tags", []string{"a"})
		document.From("two").List("tags", nil)
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{}, cli.Tags.Get())
	assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
}

// documentFailingText is a TextMarshaler whose MarshalText fails.
type documentFailingText struct{ err error }

func (t documentFailingText) MarshalText() ([]byte, error) { return nil, t.err }

type documentWhenCLI struct {
	noopRunner
	documentBootstrapper

	Host conga.OptionalFlag[string]
}

func TestConfigDocument_TextMarshalErrorIsReportedOnValidate(t *testing.T) {
	t.Parallel()

	errBoom := errors.New("boom")
	badTime := time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	badMessage := "Time.MarshalText: year outside of range [0,9999]"

	testCases := []struct {
		name    string
		write   func(document *conga.ConfigDocument)
		message string
		origins []string
	}{
		{
			name:    "labeled",
			write:   func(d *conga.ConfigDocument) { d.From("taskrc").Text("host", badTime) },
			message: badMessage,
			origins: []string{`config key "host" set by taskrc`},
		},
		{
			name:    "scoped",
			write:   func(d *conga.ConfigDocument) { d.From("f.yaml").Scope("dev").Text("host", badTime) },
			message: badMessage,
			origins: []string{`config key "host" set by f.yaml › dev`},
		},
		{
			name:    "empty origin",
			write:   func(d *conga.ConfigDocument) { d.From("").Text("host", badTime) },
			message: badMessage,
			origins: []string{`config key "host"`},
		},
		{
			name:    "empty key",
			write:   func(d *conga.ConfigDocument) { d.From("taskrc").Text("", badTime) },
			message: badMessage,
			origins: []string{`config key "" set by taskrc`},
		},
		{
			name:    "nested section",
			write:   func(d *conga.ConfigDocument) { d.From("taskrc").Section("deploy").Text("when", badTime) },
			message: badMessage,
			origins: []string{`config key "deploy.when" set by taskrc`},
		},
		{
			name:    "custom marshaler",
			write:   func(d *conga.ConfigDocument) { d.From("taskrc").Text("host", documentFailingText{err: errBoom}) },
			message: "boom",
			origins: []string{`config key "host" set by taskrc`},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cli := &documentWhenCLI{doc: documentWith(testCase.write)}

			app := bootstrapApp(cli).Args([]string{})

			err := app.Run()

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, testCase.origins, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Equal(t, 1, app.ExitCode(err))
		})
	}

	t.Run("the cause is reachable", func(t *testing.T) {
		t.Parallel()

		cli := &documentWhenCLI{doc: documentWith(func(d *conga.ConfigDocument) {
			d.From("taskrc").Text("host", documentFailingText{err: errBoom})
		})}

		app := bootstrapApp(cli).Args([]string{})

		err := app.Run()

		assert.IsError(t, err, errBoom)
	})
}

func TestConfigDocument_BuilderPanics(t *testing.T) {
	t.Parallel()

	const zeroMessage = "conga: zero ConfigBuilder; obtain one from ConfigDocument.From"

	var nilTime *time.Time

	testCases := []struct {
		name    string
		message string
		action  func()
	}{
		{"nil document", "conga: nil ConfigDocument; use the zero value (var document conga.ConfigDocument)", func() { (*conga.ConfigDocument)(nil).From("x") }},
		{"zero String", zeroMessage, func() { conga.ConfigBuilder{}.String("k", "v") }},
		{"zero Bool", zeroMessage, func() { conga.ConfigBuilder{}.Bool("k", true) }},
		{"zero Int", zeroMessage, func() { conga.ConfigBuilder{}.Int("k", 1) }},
		{"zero Uint", zeroMessage, func() { conga.ConfigBuilder{}.Uint("k", uint(1)) }},
		{"zero Float", zeroMessage, func() { conga.ConfigBuilder{}.Float("k", 1.0) }},
		{"zero Duration", zeroMessage, func() { conga.ConfigBuilder{}.Duration("k", time.Second) }},
		{"zero List", zeroMessage, func() { conga.ConfigBuilder{}.List("k", nil) }},
		{"zero Map", zeroMessage, func() { conga.ConfigBuilder{}.Map("k", map[string]string{"a": "b"}) }},
		{"zero Map with nil map", zeroMessage, func() { conga.ConfigBuilder{}.Map("k", nil) }},
		{"zero Text", zeroMessage, func() { conga.ConfigBuilder{}.Text("k", net.IP(nil)) }},
		{"zero Text does not marshal", zeroMessage, func() { conga.ConfigBuilder{}.Text("k", documentPanickingText{}) }},
		{"zero chained through Scope and Section", zeroMessage, func() { conga.ConfigBuilder{}.Scope("s").Section("a").String("k", "v") }},
		{"empty Section", "conga: ConfigBuilder.Section: section name cannot be empty", func() { (&conga.ConfigDocument{}).From("x").Section("") }},
		{"empty Map key", "conga: ConfigBuilder.Section: section name cannot be empty", func() { (&conga.ConfigDocument{}).From("x").Map("", nil) }},
		{"empty Map key with entries", "conga: ConfigBuilder.Section: section name cannot be empty", func() { (&conga.ConfigDocument{}).From("x").Map("", map[string]string{"a": "b"}) }},
		{"nil Text", "conga: ConfigBuilder.Text: nil TextMarshaler", func() { (&conga.ConfigDocument{}).From("x").Text("k", nil) }},
		{"typed nil Text", "conga: ConfigBuilder.Text: nil TextMarshaler", func() { (&conga.ConfigDocument{}).From("x").Text("k", nilTime) }},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertx.PanicsWithValue(t, testCase.message, testCase.action)
		})
	}
}

// documentPanickingText fails the test run if it is marshaled.
type documentPanickingText struct{}

func (documentPanickingText) MarshalText() ([]byte, error) { panic("MarshalText called") }

type documentLabelsDeploySubcommand struct {
	Replicas conga.OptionalFlag[int]    `default:"1"`
	Region   conga.OptionalFlag[string] `default:"us"`
	Labels   conga.OptionalFlag[map[string]string]
}

func (s *documentLabelsDeploySubcommand) Run(_ context.Context, session *conga.Session) error {
	session.Root[documentLabelsSubcommandCLI]().loaded = session.LoadedConfigFiles()

	return nil
}

type documentLabelsSubcommandCLI struct {
	noopRunner
	documentBootstrapper

	Deploy conga.Command[documentLabelsDeploySubcommand]

	loaded []string
}

func TestConfigDocument_MapInsideSubcommandSection(t *testing.T) {
	t.Parallel()

	cli := &documentLabelsSubcommandCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Section("deploy").Section("labels").String("app", "web")
	})}

	app := bootstrapApp(cli).Args([]string{"deploy"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"app": "web"}, cli.Deploy.Get().Labels.Get())
	assert.Equal(t, conga.SourceConfig, cli.Deploy.Get().Labels.Source())
}

func TestConfigDocument_KeysInOneSubcommandSectionKeepIndependentOrigins(t *testing.T) {
	t.Parallel()

	cli := &documentLabelsSubcommandCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("one").Scope("s1").Section("deploy").Int("replicas", 3)
		document.From("two").Section("deploy").String("region", "eu")
	})}

	app := bootstrapApp(cli).Args([]string{"deploy"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 3, cli.Deploy.Get().Replicas.Get())
	assert.Equal(t, "eu", cli.Deploy.Get().Region.Get())
	assert.Equal(t, "one › s1", cli.Deploy.Get().Replicas.SourceDetail())
	assert.Equal(t, "two", cli.Deploy.Get().Region.SourceDetail())

	assert.Equal(t, []string{"one", "two"}, cli.loaded)
}

func TestConfigDocument_MapEntriesAreWrittenInSortedKeyOrder(t *testing.T) {
	t.Parallel()

	cli := &documentNamespaceCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Map("network", map[string]string{"zeta": "1", "mid": "2", "alpha": "3"})
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown key "alpha" in namespace "network"`, err.Error())
	assert.Equal(t, []string{`set by taskrc`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestConfigDocument_MapFlagAcceptsFlatTokens(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		write func(builder conga.ConfigBuilder)
	}{
		{"List", func(builder conga.ConfigBuilder) { builder.List("headers", []string{"a=1", "b=2"}) }},
		{"String", func(builder conga.ConfigBuilder) { builder.String("headers", "a=1,b=2") }},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cli := &documentMapCLI{doc: documentWith(func(document *conga.ConfigDocument) {
				testCase.write(document.From("taskrc"))
			})}

			app := bootstrapApp(cli).Args([]string{})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.Headers.Get())
		})
	}
}

func TestConfigDocument_ListInsideMapEntryIsRejected(t *testing.T) {
	t.Parallel()

	cli := &documentMapCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Section("headers").List("api", []string{"x"})
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid string value for flag --headers`, err.Error())
	assert.Equal(t, `entry "api" is a list`, errlines.Note(err))
	assert.Equal(t, []string{`config key "headers" set by taskrc`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

type documentTypedCLI struct {
	noopRunner
	documentBootstrapper

	Port conga.OptionalFlag[int]        `default:"8000"`
	Addr conga.OptionalFlag[netip.Addr] `name:"addr"`
}

// An empty string in a ConfigDocument reaches the field's parser, which
// decides; documents hold text only, so these are the last document rows.
func TestConfigDocument_EmptyStringFollowsTheFieldParser(t *testing.T) {
	t.Parallel()

	cli := &documentTypedCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").String("port", "")
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid integer value "" for flag --port`, err.Error())
	assert.Equal(t, []string{`config key "port" set by taskrc`}, errlines.Origins(err))
}

func TestConfigDocument_TextOfZeroValueBindsIt(t *testing.T) {
	t.Parallel()

	// The zero netip.Addr renders "", and its parser accepts "",
	// so the zero value binds from the document tier.
	cli := &documentTypedCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").Text("addr", netip.Addr{})
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Addr.IsSet())
	assert.Equal(t, netip.Addr{}, cli.Addr.Get())
	assert.Equal(t, conga.SourceConfig, cli.Addr.Source())
}

func TestConfigDocument_ListOfNilOnMapFlagIsRejected(t *testing.T) {
	t.Parallel()

	// List("labels", nil) writes an empty list, and the list
	// form for a map contributes nothing.
	cli := &documentMapCLI{doc: documentWith(func(document *conga.ConfigDocument) {
		document.From("taskrc").List("headers", nil)
	})}

	app := bootstrapApp(cli).Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "empty value for flag --headers", err.Error())
	assert.Equal(t, "a map merges with lower sources, so [] changes nothing", errlines.Note(err))
	assert.Equal(t, []string{`config key "headers" set by taskrc`}, errlines.Origins(err))
}

func TestConfigDocument_EmptyStructuredKeysAreRejected(t *testing.T) {
	t.Parallel()

	// The empty key is named in the key frame with its own note.
	testCases := []struct {
		name  string
		build func(document *conga.ConfigDocument)
	}{
		{"section entry", func(document *conga.ConfigDocument) { document.From("taskrc").Section("headers").String("", "x") }},
		{"map entry", func(document *conga.ConfigDocument) {
			document.From("taskrc").Map("headers", map[string]string{"": "x"})
		}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cli := &documentMapCLI{doc: documentWith(testCase.build)}
			app := bootstrapApp(cli).Args([]string{})

			err := app.Run()

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `invalid string key for flag --headers`, err.Error())
			assert.Equal(t, "key is empty", errlines.Note(err))
			assert.Equal(t, []string{`config key "headers" set by taskrc`}, errlines.Origins(err))
		})
	}
}

// An empty map write (a nil map, an empty map, or a bare Section) writes
// nothing, so it binds nothing and is not an error.
func TestConfigDocument_EmptyMapAndSectionWriteNothing(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		build func(document *conga.ConfigDocument)
	}{
		{
			name: "bare section",
			build: func(document *conga.ConfigDocument) {
				document.From("one").Section("headers")
			},
		},
		{
			name: "nil map",
			build: func(document *conga.ConfigDocument) {
				document.From("one").Map("headers", nil)
			},
		},
		{
			name: "empty map",
			build: func(document *conga.ConfigDocument) {
				document.From("one").Map("headers", map[string]string{})
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cli := &documentMapCLI{doc: documentWith(testCase.build)}
			app := bootstrapApp(cli).Args([]string{})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, conga.SourceNone, cli.Headers.Source())
		})
	}
}
