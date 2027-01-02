package conga

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/conga-sh/conga/internal/configdata"
	"github.com/conga-sh/conga/internal/configengine"
	"github.com/conga-sh/conga/internal/envx"
	"github.com/conga-sh/conga/internal/pathx"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/internal/why"
)

// whyJSONFormatterFunc renders the --why report as a machine-readable JSON object.
// It is installed on App only when WhyOptionJSON() is passed to EnableWhy.
type whyJSONFormatterFunc func(report *why.Report) string

// whyRowTypeFunc classifies a flag's schema type for the JSON report. It is
// installed on App only when WhyOptionJSON() is passed to EnableWhy so text-only
// reports keep the reflection machinery unreferenced.
type whyRowTypeFunc func(flagSpec *spec.Flag) string

type whyHooks struct {
	checkOperands func(invocation parsedInvocation, request builtinRequest) error
	handle        func(session *Session, invocation parsedInvocation, request builtinRequest) (bool, error)
	bindSession   func(session *Session)
	jsonFormatter whyJSONFormatterFunc
	rowType       whyRowTypeFunc
	// failureOf extracts the configuration file failure record from a
	// resolution error. It is a hook so the configengine failure machinery
	// stays unreferenced in applications that never enable --why.
	failureOf func(error) (configengine.Failure, bool)
}

// mapFlagProvenance is the per-key provenance of a merged map flag recorded
// during binding. It lives in a run-scoped table on Session rather than on the
// flag containers: OptionalFlag[T] and RequiredFlag[T] are instantiated once
// per flag value type, so per-container provenance fields would enlarge every
// instantiation in the binary.
type mapFlagProvenance struct {
	sources map[string]ValueSource
	origins map[string]configdata.Value
	// configKey and envName carry the pieces a failing entry's origin needs:
	// the map flag's config key and its winning environment variable.
	configKey string
	envName   string
}

func (s *Session) lookupMapProvenance(flag *spec.Flag) (map[string]ValueSource, map[string]configdata.Value) {
	if s == nil {
		return nil, nil
	}

	provenance := s.mapProvenance[flag]

	return provenance.sources, provenance.origins
}

func (a *appCore) installWhyRenderer(settings whySettings) {
	a.whyHooks = &whyHooks{
		checkOperands: a.checkBuiltinOperands,
		handle:        a.handleWhyRequest,
		bindSession:   a.bindWhySession,
		jsonFormatter: settings.jsonFormatter,
		rowType:       settings.rowType,
		failureOf:     configengine.FailureOf,
	}
}

// whyContinuesPastConfigFailure reports whether a --why report renders over
// the memoized configuration resolution: whyReport is set and the resolution
// failed on a configuration file. Binding then continues without
// configuration data, and the report renders. handleWhyRequest decides whether
// the failure is returned.
func (a *appCore) whyContinuesPastConfigFailure(whyReport bool) bool {
	return whyReport && a.whyConfigUnread()
}

func (a *appCore) renderWhy(session *Session, format string) {
	fmt.Fprintln(session.Stdout(), a.renderWhyString(session, format))
}

func (a *appCore) renderWhyString(session *Session, format string) string {
	report := a.buildWhyReport(session)
	report.Color = envx.ColorEnabled(session.Stdout())

	if format == spec.WhyFormatJSON {
		if a.whyHooks != nil && a.whyHooks.jsonFormatter != nil {
			return a.whyHooks.jsonFormatter(&report)
		}

		return ""
	}

	return report.Format()
}

func (a *appCore) buildWhyReport(session *Session) why.Report {
	cmdChain := session.cmdChain
	root := cmdChain[0]
	leaf := cmdChain[len(cmdChain)-1]

	var (
		rows       []why.Row
		globalRows []why.Row
	)

	var rowType whyRowTypeFunc
	if a.whyHooks != nil {
		rowType = a.whyHooks.rowType
	}

	for cmdIndex, cmd := range cmdChain {
		for _, flagSpec := range cmd.Flags {
			if flagSpec.Handle == nil {
				// Built-in command flags (for example version --json) carry no
				// container and therefore no provenance.
				continue
			}

			if flagSpec == cmd.FeatureFlag {
				continue
			}

			row := why.BuildFlagRow(a.whyFlagInput(session, cmd, cmdChain, cmdIndex, flagSpec, rowType))
			if cmd == leaf {
				rows = append(rows, row)
			} else {
				globalRows = append(globalRows, row)
			}
		}
	}

	configUnread := a.whyConfigUnread()

	features := whyFeatureRows(root, configUnread)

	configDecoders, configExamples, configPathsInput := a.whyConfigPathInputs(session, root)

	return why.Report{
		CommandPath:    session.Path(),
		Version:        session.appVersion,
		Rows:           rows,
		GlobalRows:     globalRows,
		Features:       features,
		FeatureFlag:    root.FeatureFlag,
		ConfigPaths:    why.BuildConfigPaths(configPathsInput),
		ConfigDecoders: configDecoders,
		ConfigExamples: configExamples,
		RedactedRows:   why.HasRedactedRows(rows, globalRows),
	}
}

// whyConfigPathInputs gathers the configuration-paths inputs of the report: the
// registered decoder extensions, the example locations (suppressed when a
// configuration file or document loaded, or when a configuration file failed to
// load), and the [why.ConfigPathsInput] carrying per-tier probes, loaded and
// unread file maps, conflicts, and the failure record. The per-tier probes stay
// empty after a failure on a named file, because the search did not run, so
// even a candidate that is also a search path is not reported as one.
func (a *appCore) whyConfigPathInputs(session *Session, root *spec.Command) ([]string, []string, why.ConfigPathsInput) {
	var configDecoders []string

	if a.configRegistry != nil {
		configDecoders = a.configRegistry.Extensions()
	}

	resolver := a.configurationView(root)
	expandedTiers := slicex.Map(resolver.EffectiveSearchPaths(), pathx.Expand)
	configProbed := make(map[string][]string)

	resolution := a.configResolution
	probeTiers := resolution == nil || resolution.failure == nil || resolution.failure.Branch == configengine.FailureBranchTier

	for _, candidate := range session.candidateFiles {
		if probeTiers && slices.Contains(expandedTiers, candidate) {
			configProbed[candidate] = resolver.ProbedFiles(candidate, configDecoders)
		}
	}

	failure, unread, conflicts := a.whyFailure(root)

	var configExamples []string

	if len(session.loadedFiles) == 0 && len(session.documentOrigins) == 0 && failure == nil {
		configExamples = resolver.ConfigExamples(session.candidateFiles, expandedTiers, configDecoders)
	}

	input := a.whyConfigPathsInput(session, configProbed, unread, conflicts, failure)

	return configDecoders, configExamples, input
}

func (a *appCore) whyConfigPathsInput(
	session *Session,
	configProbed map[string][]string,
	unread map[string]string,
	conflicts []string,
	failure *why.Failure,
) why.ConfigPathsInput {
	var loaded map[string]string

	if a.configResolution != nil && len(a.configResolution.loadedFiles) > 0 {
		loaded = make(map[string]string, len(a.configResolution.loadedFiles))
		for _, file := range a.configResolution.loadedFiles {
			loaded[file.SearchPath] = file.Path
		}
	}

	return why.ConfigPathsInput{
		DocumentOrigins: session.documentOrigins,
		Candidates:      session.candidateFiles,
		Skipped:         session.skippedFiles,
		Loaded:          loaded,
		Unread:          unread,
		Conflicts:       conflicts,
		Probed:          configProbed,
		FirstHit:        !a.configSettings.Cascading,
		Failure:         failure,
	}
}

// whyFailure builds the report failure row, unread file map, and later
// conflict search paths from the memoized configuration resolution, when the
// resolution failed on a configuration file. The failure kind and namedBy derive
// from the kind and branch the engine recorded; a conflict has no single
// concrete file and an unreadable directory has none, so their Loaded stays
// empty.
func (a *appCore) whyFailure(root *spec.Command) (*why.Failure, map[string]string, []string) {
	if a.configResolution == nil || a.configResolution.failure == nil {
		return nil, nil, nil
	}

	failure := a.configResolution.failure

	namedBy := ""

	switch failure.Branch {
	case configengine.FailureBranchCLI:
		// ConfigFile is root-only, and only its flag names the CLI branch.
		// Feature pruning detaches a gated-off flag, which then names nothing.
		if root.ConfigFileFlag != nil {
			namedBy = "--" + root.ConfigFileFlag.Name
		}
	case configengine.FailureBranchEnv:
		namedBy = failure.EnvKey
	case configengine.FailureBranchExplicit:
		namedBy = "the application"
	case configengine.FailureBranchTier:
	}

	loaded := failure.Path

	if failure.Kind == configengine.FailureConflict || failure.Kind == configengine.FailureUnreadableDirectory {
		loaded = ""
	}

	var unread map[string]string

	if len(failure.Unread) > 0 {
		unread = make(map[string]string, len(failure.Unread))
		for _, file := range failure.Unread {
			unread[file.SearchPath] = file.Path
		}
	}

	return &why.Failure{
		SearchPath: failure.SearchPath,
		Loaded:     loaded,
		Kind:       whyFailureKind(failure.Kind),
		NamedBy:    namedBy,
	}, unread, failure.Conflicts
}

// whyConfigUnread reports whether a configuration file failed to load, so the
// values it holds are unknown.
func (a *appCore) whyConfigUnread() bool {
	return a.configResolution != nil && a.configResolution.failure != nil
}

func (a *appCore) whyFlagInput(session *Session, cmd *spec.Command, cmdChain []*spec.Command, cmdIndex int, flagSpec *spec.Flag, rowType whyRowTypeFunc) why.FlagInput {
	target := flagStateOf(flagSpec.Handle)
	source := target.Source()

	input := why.FlagInput{
		Command:      cmd,
		CommandChain: cmdChain,
		CommandIndex: cmdIndex,
		Flag:         flagSpec,
		Source:       source,
		RowType:      rowType,
		ConfigUnread: a.whyConfigUnread(),
	}

	failedOrigin, failed := session.whyFailures.flagOrigin(flagSpec)
	input.Invalid = failed

	if source == SourceNone {
		if failed {
			applyWhyFailureOrigin(&input, failedOrigin)
		}

		return input
	}

	input.Value = target.getValue()

	if source == SourceConfig && !flagSpec.IsConfigFile {
		if flagSpec.IsMap {
			input.ConfigOrigin = whyMapConfigOrigin(featureStateOf(flagSpec.Handle), session, flagSpec)
		} else {
			input.ConfigOrigin, input.ConfigScope = whyConfigOrigin(flagSpec, cmd, cmdChain, a.configData)
		}
	}

	if source == SourceEnv {
		input.EnvOrigin = a.dotenvOrigins[target.SourceDetail()]
	}

	if flagSpec.IsMap && flagSpec != cmd.FeatureFlag {
		input.MapSources, input.MapOrigins = session.lookupMapProvenance(flagSpec)
	}

	return input
}

func (a *appCore) bindWhySession(session *Session) {
	session.whyRenderer = a.renderWhyString
}

// checkBuiltinOperands rejects, before the --why report, the operands that a
// built-in command or --completion rejects in a run of its own.
func (a *appCore) checkBuiltinOperands(invocation parsedInvocation, request builtinRequest) error {
	shell := request.completionValue

	switch leaf := invocation.leaf; {
	case leaf.IsCompletionCmd:
		if err := validateBuiltinCommandOperands(invocation); err != nil {
			return err
		}

		if command, ok := getCmdTarget(leaf).(*CompletionCommand); ok {
			shell = command.shell
		}
	case leaf.IsBuiltin():
		if err := rejectUnusedArguments(invocation); err != nil {
			return err
		}
	}

	// Only an app with completion enabled can name a shell.
	if shell == "" {
		return nil
	}

	return a.checkCompletionShell(invocation.cmdChain, shell)
}

// handleWhyRequest renders the --why report and returns the first failure that
// configuration loading or binding gave, if any. Arguments bind only when
// nothing has failed yet, as in the run, so a failed line never waits for
// standard input. An argument no command declares returns its error with no
// report. A built-in command's own run binds nothing, so its report returns no
// binding error.
func (a *appCore) handleWhyRequest(session *Session, invocation parsedInvocation, request builtinRequest) (bool, error) {
	failures := session.whyFailures

	if !invocation.leaf.IsBuiltin() && failures.first == nil {
		unused, err := a.argResolver(session, invocation).bindAll(invocation.leaf, invocation.posTokens)
		if err == nil && len(unused) > 0 {
			return false, handleUnexpectedPositional(invocation.cmdChain, unused[0])
		}

		failures.first = err
	}

	a.renderWhy(session, request.whyValue)

	if invocation.leaf.IsBuiltin() {
		return true, nil
	}

	return true, failures.first
}

// applyWhyFailureOrigin attributes a flag whose conversion failed (so its
// container was never set) to the origin recorded for the failure.
func applyWhyFailureOrigin(input *why.FlagInput, origin valueOrigin) {
	input.Source = origin.source

	if origin.source == SourceConfig {
		input.ConfigOrigin = cmp.Or(strings.TrimSuffix(origin.file, configdata.ScopeSeparator+origin.scope), origin.name)
		input.ConfigScope = origin.scope
	}

	if origin.source == SourceEnv {
		input.EnvOrigin = origin.dotenv
	}
}

// whyFeatureRows builds the feature-toggle rows for the root command, or nil
// when the root declares no feature fields or no resolved feature state.
func whyFeatureRows(root *spec.Command, configUnread bool) []why.FeatureRow {
	if root.FeatureFields == nil || root.FeatureFlag == nil {
		return nil
	}

	featureTarget := featureStateOfCommand(root)
	if featureTarget == nil {
		return nil
	}

	sources, origins := featureTarget.mapProvenance()

	return why.BuildFeatureRows(why.FeatureInput{
		Fields:       root.FeatureFields,
		Sources:      sources,
		Origins:      origins,
		Values:       featureTarget.resolvedValues(),
		ConfigKey:    root.FeatureFlag.ConfigKey,
		ConfigUnread: configUnread,
	})
}

// whyConfigOrigin recovers the pure origin and optional scope recorded for a
// config-sourced scalar or slice flag. Container details keep the display-ready
// joined form, so the structural pair comes from the resolved configuration
// data instead.
func whyConfigOrigin(flagSpec *spec.Flag, cmd *spec.Command, cmdChain []*spec.Command, data *configdata.Data) (string, string) {
	value, key, ok := lookupConfigValue(flagSpec, cmd, cmdChain, data)
	if !ok {
		return "", ""
	}

	return cmp.Or(value.Origin, key), value.Scope
}

// whyMapConfigOrigin returns the single configuration origin contributing to a
// merged map or feature row. Per-key sub-rows carry the individual origins when
// several files contribute, so the parent row stays unannotated instead of
// presenting a joined string the origin shortener would treat as one path.
func whyMapConfigOrigin(featureTarget featureState, session *Session, flagSpec *spec.Flag) string {
	if featureTarget != nil {
		sources, origins := featureTarget.mapProvenance()

		return singleConfigOrigin(sources, origins)
	}

	sources, origins := session.lookupMapProvenance(flagSpec)

	return singleConfigOrigin(sources, origins)
}

func singleConfigOrigin(sources map[string]ValueSource, origins map[string]configdata.Value) string {
	var origin string

	for key, source := range sources {
		if source != SourceConfig {
			continue
		}

		entryOrigin := origins[key].Origin
		if entryOrigin == "" {
			continue
		}

		if origin != "" && origin != entryOrigin {
			return ""
		}

		origin = entryOrigin
	}

	return origin
}

// whyFailureKind maps the kind the engine recorded to its report kind. A
// conflict reports as invalid.
func whyFailureKind(kind configengine.FailureKind) why.FailureKind {
	switch kind {
	case configengine.FailureMissing:
		return why.FailureMissing
	case configengine.FailureUnreadable:
		return why.FailureUnreadable
	case configengine.FailureUnreadableDirectory:
		return why.FailureUnreadableDirectory
	case configengine.FailureInvalid, configengine.FailureConflict:
		return why.FailureInvalid
	}

	return why.FailureInvalid
}

// rejectUnusedArguments reports the first positional token left over after
// matching invocation.leaf.Args, without converting any value.
func rejectUnusedArguments(invocation parsedInvocation) error {
	tokens := invocation.posTokens
	for _, arg := range invocation.leaf.Args {
		if arg.IsSlice || arg.IsMap || len(tokens) == 0 {
			return nil
		}

		tokens = tokens[1:]
	}

	if len(tokens) > 0 {
		return handleUnexpectedPositional(invocation.cmdChain, tokens[0])
	}

	return nil
}
