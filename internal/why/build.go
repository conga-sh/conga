package why

import (
	"encoding"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/conga-sh/conga/internal/configdata"
	"github.com/conga-sh/conga/internal/container"
	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/internal/stringx"
)

// FlagInput carries the engine-extracted provenance for one flag row. The
// caller supplies value and source state as plain data; this package never
// observes engine container handles.
type FlagInput struct {
	// Command is the command that declares the flag.
	Command *spec.Command
	// CommandChain is the active command path from the root to the leaf.
	CommandChain []*spec.Command
	// CommandIndex is the position of Command within CommandChain.
	CommandIndex int
	// Flag is the flag's schema metadata.
	Flag *spec.Flag
	// Source is the tier that supplied the value.
	Source container.Source
	// Value is the coerced native value, or nil when Source is SourceNone.
	Value any
	// MapSources records the per-key source tier of a merged map value.
	MapSources map[string]container.Source
	// MapOrigins records the per-key configuration origin of a merged map
	// value.
	MapOrigins map[string]configdata.Value
	// ConfigOrigin is the pure configuration origin for a scalar or slice
	// config value.
	ConfigOrigin string
	// ConfigScope is the optional region within ConfigOrigin.
	ConfigScope string
	// EnvOrigin is the .env file that supplied an environment-sourced scalar
	// or slice value, or "" for host environment variables.
	EnvOrigin string
	// RowType classifies the flag's schema type for the JSON report. It is nil
	// when JSON output is not enabled, keeping the reflection machinery
	// unreferenced.
	RowType func(*spec.Flag) string
	// Invalid marks the flag row as failed to bind: conversion or a
	// constraint/required-empty rule.
	Invalid bool
	// ConfigUnread reports that a configuration file failed to load, so a row
	// whose source would be default or unset becomes unknown.
	ConfigUnread bool
}

// FeatureInput carries the engine-extracted provenance for the feature-toggle
// table.
type FeatureInput struct {
	// Fields lists the declared feature toggles in declaration order.
	Fields []*spec.FeatureField
	// Sources records the per-key source tier of the merged feature map.
	Sources map[string]container.Source
	// Origins records the per-key configuration origin of the merged feature
	// map.
	Origins map[string]configdata.Value
	// Values holds the canonical resolved value of each feature toggle.
	Values map[string]string
	// ConfigKey is the feature flag's configuration section, or "-" when no
	// configuration section can set the toggles.
	ConfigKey string
	// ConfigUnread reports that a configuration file failed to load, so a row
	// whose source would be default or unset becomes unknown.
	ConfigUnread bool
}

// ConfigPathsInput carries the configuration-path provenance inputs for
// [BuildConfigPaths].
type ConfigPathsInput struct {
	// DocumentOrigins lists programmatic document origin labels, rendered as
	// loaded before Candidates.
	DocumentOrigins []string
	// Candidates lists the expanded candidate file or search-path locations
	// in precedence order.
	Candidates []string
	// Skipped lists named targets that lost to a higher-precedence named
	// source and were never opened.
	Skipped []string
	// Loaded maps each expanded search path that loaded a file to that
	// concrete file path.
	Loaded map[string]string
	// Unread maps each expanded search path whose file was not read because
	// another location failed to that concrete file path.
	Unread map[string]string
	// Conflicts lists additional expanded search paths that held conflicting
	// configuration files in cascading mode.
	Conflicts []string
	// Probed holds the probed locations of each candidate that is a search path.
	// It is empty after a failure on a named file, because the search did not run.
	Probed map[string][]string
	// FirstHit reports whether resolution stopped at the first tier that
	// yielded a file or failure.
	FirstHit bool
	// Failure describes the primary configuration file failure, if any.
	Failure *Failure
}

// BuildFlagRow assembles one report row for a flag from prepared provenance
// inputs, applying the display formatting and redaction policy.
func BuildFlagRow(input FlagInput) Row {
	source := input.Source
	includeJSON := input.RowType != nil

	row := Row{
		Label:      "--" + input.Flag.Name,
		Hidden:     input.Flag.Hidden,
		Env:        envColumn(input.Flag.EnvVars),
		ConfigPath: configPath(input.Flag, input.CommandChain, input.CommandIndex),
		Source:     sourceWord(source),
		Invalid:    input.Invalid,
	}

	if includeJSON {
		row.Name = input.Flag.Name
		row.Type = input.RowType(input.Flag)
	}

	row.Detail, row.Scope = flagRowDetail(input, source)

	isMapRow := input.Flag.IsMap && input.Flag != input.Command.FeatureFlag

	// The unread file could have replaced a default, including one that fails.
	if sourceIsUnknown(input.ConfigUnread, row.ConfigPath, source) {
		row.Source, row.Detail, row.Scope = sourceUnknown, "", ""
		row.Invalid = false

		if !isMapRow {
			return row
		}
	}

	if isMapRow {
		return buildMapRow(input, row, includeJSON)
	}

	if row.Invalid {
		return buildInvalidRow(input, row, includeJSON)
	}

	if source == container.SourceNone {
		return row
	}

	value := input.Value
	if includeJSON {
		row.RawValue = value
	}

	if input.Flag.IsConfigFile {
		return buildConfigFileRow(input.Flag, value, row)
	}

	if !input.Flag.Safe && source != container.SourceDefault {
		row.Redacted = true
		row.Value = Redacted

		return row
	}

	if input.Flag.IsSlice {
		row = buildSliceRow(input.Flag, value, row)
	} else {
		row.Value = displayValue(input.Flag, value)
	}

	if includeJSON && row.Type == "string" {
		row.RawValue = row.Value
	}

	return row
}

// BuildFeatureRows assembles the feature-toggle table from prepared provenance
// inputs.
func BuildFeatureRows(input FeatureInput) []FeatureRow {
	rows := make([]FeatureRow, 0, len(input.Fields))

	for _, feature := range input.Fields {
		fieldName := feature.Name
		keySource := input.Sources[fieldName]

		if keySource == container.SourceNone && feature.Default != "" {
			keySource = container.SourceDefault
		}

		row := FeatureRow{
			Name:   feature.Name,
			Value:  input.Values[fieldName],
			Source: sourceWord(keySource),
			Detail: input.Origins[fieldName].Origin,
			Scope:  input.Origins[fieldName].Scope,
			Env:    envColumn(feature.EnvVars),
		}

		if sourceIsUnknown(input.ConfigUnread, input.ConfigKey, keySource) {
			row.Value = ""
			row.Source = sourceUnknown
			row.Detail, row.Scope = "", ""
		}

		rows = append(rows, row)
	}

	return rows
}

// BuildConfigPaths assembles the candidate configuration path table from input.
// Programmatic document origins come first, each marked loaded. Candidates are
// then matched strictly by search path against Loaded, Failure.SearchPath,
// Conflicts, and Unread (never guessed from filenames or directories). A
// candidate whose unread file equals Failure.Loaded is also marked as the
// failed row, so one malformed file reached through two search paths renders
// invalid in both. Rows in Conflicts render invalid. In first-hit mode, a
// search tier after a loaded or failed tier renders as skipped rather than
// probed, with the plain "skipped" status after an unreadable directory,
// because that directory is not known to hold a configuration file. Skipped
// named targets that are not already candidates follow at the end. No failure
// row is appended when no candidate matches, and nil is returned only when the
// table has no rows.
func BuildConfigPaths(input ConfigPathsInput) []ConfigPath {
	capacity := len(input.DocumentOrigins) + len(input.Candidates) + len(input.Skipped)
	if capacity == 0 {
		return nil
	}

	paths := make([]ConfigPath, 0, capacity)

	for _, origin := range input.DocumentOrigins {
		paths = append(paths, ConfigPath{Path: origin, Status: statusLoaded})
	}

	tierLoaded := false

	for _, candidate := range input.Candidates {
		configPath, loaded := classifyConfigPath(candidate, input, tierLoaded)
		tierLoaded = tierLoaded || loaded

		paths = append(paths, configPath)
	}

	for _, target := range input.Skipped {
		if slices.Contains(input.Candidates, target) {
			continue
		}

		paths = append(paths, ConfigPath{Path: target, Status: statusSkippedNamed})
	}

	return paths
}

// HasRedactedRows reports whether any row in either table carries a redacted
// value.
func HasRedactedRows(rows, globalRows []Row) bool {
	for _, row := range rows {
		if row.Redacted {
			return true
		}
	}

	for _, row := range globalRows {
		if row.Redacted {
			return true
		}
	}

	return false
}

// FlagType classifies a flag's schema type for the JSON report.
func FlagType(flagSpec *spec.Flag) string {
	if flagSpec.TargetType != nil && stringType(flagSpec.TargetType) {
		return "string"
	}

	if flagSpec.IsMap {
		return "map"
	}

	if flagSpec.IsBool {
		return "bool"
	}

	if flagSpec.IsCounter {
		return "int"
	}

	if flagSpec.TargetType == nil {
		if flagSpec.IsSlice {
			return "string[]"
		}

		return "string"
	}

	if flagSpec.IsSlice {
		if stringType(flagSpec.TargetType.Elem()) {
			return "string[]"
		}

		return scalarKindType(flagSpec.TargetType.Elem().Kind()) + "[]"
	}

	if flagSpec.IsMap {
		return "map"
	}

	return scalarKindType(flagSpec.TargetType.Kind())
}

// FormatJSONReport enriches the report with JSON-only metadata and renders it
// as a machine-readable JSON document.
func FormatJSONReport(report *Report) string {
	enrichJSONReport(report)

	return report.FormatJSON()
}

// flagRowDetail resolves a flag row's detail and scope: the configuration
// origin for a config-sourced value, or the .env file for an env-sourced value
// a dotenv file supplied.
func flagRowDetail(input FlagInput, source container.Source) (string, string) {
	if source == container.SourceConfig && !input.Flag.IsConfigFile {
		return input.ConfigOrigin, input.ConfigScope
	}

	if source == container.SourceEnv && input.EnvOrigin != "" {
		return input.EnvOrigin, ""
	}

	return "", ""
}

// sourceIsUnknown reports whether an unread configuration file could have
// replaced a value from source. configKey is empty or "-" for a value that no
// file can set.
func sourceIsUnknown(configUnread bool, configKey string, source container.Source) bool {
	if !configUnread || configKey == "" || configKey == "-" {
		return false
	}

	return source == container.SourceNone || source == container.SourceDefault
}

// buildInvalidRow completes row for a failed flag. A safe list keeps its items,
// so the user can see what was counted.
func buildInvalidRow(input FlagInput, row Row, includeJSON bool) Row {
	if input.Flag.IsSlice && input.Flag.Safe && input.Value != nil {
		row = buildSliceRow(input.Flag, input.Value, row)

		if includeJSON {
			row.RawValue = input.Value
		}
	}

	row.Value = valueInvalid

	return row
}

// buildMapRow completes row for a map flag. The renderers show the source of a
// row with entries only when it is invalid, because each entry names its own.
func buildMapRow(input FlagInput, row Row, includeJSON bool) Row {
	flagSpec := input.Flag

	if row.Invalid {
		row.Value = valueInvalid
	}

	if input.Value == nil {
		return row
	}

	valueMap := reflect.ValueOf(input.Value)
	if valueMap.Kind() != reflect.Map {
		return row
	}

	keys := make([]string, 0, valueMap.Len())
	entryValues := make(map[string]any, valueMap.Len())

	iter := valueMap.MapRange()
	for iter.Next() {
		key := stringx.Stringify(iter.Key().Interface())
		keys = append(keys, key)
		entryValues[key] = iter.Value().Interface()
	}

	slices.Sort(keys)

	hasNonDefault := slices.ContainsFunc(keys, func(key string) bool {
		return input.MapSources[key] != container.SourceDefault
	})

	row.Redacted = !flagSpec.Safe && hasNonDefault

	entries := make([]MapEntry, len(keys))
	for i, key := range keys {
		rawEntryValue := entryValues[key]
		keySource := input.MapSources[key]

		entry := MapEntry{
			Key:    key,
			Source: sourceWord(keySource),
			Detail: input.MapOrigins[key].Origin,
			Scope:  input.MapOrigins[key].Scope,
		}

		switch {
		case input.ConfigUnread && row.ConfigPath != "-" && keySource == container.SourceDefault:
			entry.Source, entry.Detail, entry.Scope = sourceUnknown, "", ""
		case !flagSpec.Safe && keySource != container.SourceDefault:
			entry.Redacted = true
			entry.Value = Redacted
		default:
			entry.Value = stringx.Stringify(rawEntryValue)

			if includeJSON {
				entry.RawValue = rawEntryValue
			}
		}

		entries[i] = entry
	}

	row.Entries = entries

	return row
}

func buildSliceRow(flagSpec *spec.Flag, value any, row Row) Row {
	reflected := reflect.ValueOf(value)
	if !reflected.IsValid() || reflected.Kind() != reflect.Slice || reflected.Len() <= 1 {
		row.Value = displayValue(flagSpec, value)

		return row
	}

	items := make([]string, reflected.Len())
	for index := range reflected.Len() {
		items[index] = stringx.Stringify(reflected.Index(index).Interface())
	}

	row.Value = fmt.Sprintf("(%d values)", len(items))
	row.SubRows = make([]SubRow, len(items))

	for index, item := range items {
		row.SubRows[index] = SubRow{Value: item}
	}

	return row
}

func buildConfigFileRow(flagSpec *spec.Flag, value any, row Row) Row {
	var paths []string

	switch typed := value.(type) {
	case []string:
		paths = typed
	case string:
		if typed != "" {
			paths = []string{typed}
		}
	}

	if len(paths) == 0 {
		return row
	}

	if flagSpec.IsSlice && len(paths) > 1 {
		row.Value = fmt.Sprintf("(%d files)", len(paths))
		row.SubRows = make([]SubRow, len(paths))

		for i, path := range paths {
			row.SubRows[i] = SubRow{
				Value: path,
			}
		}

		return row
	}

	row.Value = paths[0]

	return row
}

func absentConfigPath(candidate string, probedFiles []string) ConfigPath {
	configPath := ConfigPath{Path: candidate, ProbedFiles: probedFiles}

	if _, err := os.Stat(candidate); err != nil {
		configPath.Status = statusDirectoryMissing
	} else {
		configPath.Status = statusNoConfigFile
	}

	return configPath
}

func sourceWord(source container.Source) string {
	switch source {
	case container.SourceCLI:
		return "cli"
	case container.SourceEnv:
		return "env"
	case container.SourceConfig:
		return "config"
	case container.SourceDefault:
		return "default"
	default:
		return "unset"
	}
}

func envColumn(envVars []string) string {
	if len(envVars) > 0 {
		return strings.Join(envVars, ", ")
	}

	return "-"
}

func configPath(flagSpec *spec.Flag, cmdChain []*spec.Command, cmdIndex int) string {
	if flagSpec.ConfigKey == "-" {
		return "-"
	}

	return spec.ConfigKeyPath(flagSpec, cmdChain[:cmdIndex+1])
}

func displayValue(flagSpec *spec.Flag, value any) string {
	if value == nil {
		return ""
	}

	reflected := reflect.ValueOf(value)
	if !spec.IsCollection(reflected.Type()) {
		return stringx.Stringify(value)
	}

	switch reflected.Kind() {
	case reflect.Slice:
		items := make([]string, 0, reflected.Len())

		for i := range reflected.Len() {
			items = append(items, stringx.Stringify(reflected.Index(i).Interface()))
		}

		return strings.Join(items, joinSep(flagSpec))

	case reflect.Map:
		pairs := make([]string, 0, reflected.Len())

		iter := reflected.MapRange()
		for iter.Next() {
			pairs = append(pairs, stringx.Stringify(iter.Key().Interface())+"="+stringx.Stringify(iter.Value().Interface()))
		}

		slices.Sort(pairs)

		return strings.Join(pairs, ", ")

	default:
		return stringx.Stringify(value)
	}
}

func joinSep(flagSpec *spec.Flag) string {
	if flagSpec.Sep == "" || flagSpec.Sep == "none" {
		return " "
	}

	return flagSpec.Sep
}

func scalarKindType(kind reflect.Kind) string {
	switch kind {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return "int"
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "uint"
	case reflect.Float32, reflect.Float64:
		return "float"
	case reflect.Bool:
		return "bool"
	default:
		return "string"
	}
}

func stringType(targetType reflect.Type) bool {
	return targetType.Implements(reflect.TypeFor[fmt.Stringer]()) ||
		targetType.Implements(reflect.TypeFor[encoding.TextMarshaler]())
}

func enrichJSONReport(report *Report) {
	report.Timestamp = time.Now().UTC().Format(time.RFC3339)

	if workingDirectory, err := os.Getwd(); err == nil {
		report.WorkingDirectory = workingDirectory
	}
}

// classifyConfigPath classifies one candidate configuration path against input
// and reports whether it counts as a loaded or failed search tier for first-hit
// skipping.
func classifyConfigPath(candidate string, input ConfigPathsInput, tierLoaded bool) (ConfigPath, bool) {
	probedFiles, isTier := input.Probed[candidate]

	if loadedFile, ok := input.Loaded[candidate]; ok {
		configPath := ConfigPath{Path: candidate, Status: statusLoaded}
		if loadedFile != candidate {
			configPath.Loaded = loadedFile
		}

		return configPath, isTier
	}

	unreadFile, isUnread := input.Unread[candidate]

	if matchesFailure(candidate, unreadFile, isUnread, input.Failure) {
		return ConfigPath{
			Path:    candidate,
			Status:  failureStatus(input.Failure.Kind),
			Loaded:  input.Failure.Loaded,
			NamedBy: input.Failure.NamedBy,
		}, isTier
	}

	if slices.Contains(input.Conflicts, candidate) {
		return ConfigPath{Path: candidate, Status: statusInvalid}, isTier
	}

	if input.FirstHit && isTier && tierLoaded {
		if input.Failure != nil && input.Failure.Kind == FailureUnreadableDirectory {
			return ConfigPath{Path: candidate, Status: statusSkippedNamed}, false
		}

		return ConfigPath{Path: candidate, Status: statusSkipped}, false
	}

	if input.Failure != nil && isUnread {
		return ConfigPath{
			Path:   candidate,
			Status: statusSkippedNamed,
			Loaded: unreadFile,
		}, false
	}

	return absentConfigPath(candidate, probedFiles), false
}

func matchesFailure(candidate, unreadFile string, isUnread bool, failure *Failure) bool {
	if failure == nil {
		return false
	}

	return candidate == failure.SearchPath || (isUnread && failure.Loaded != "" && unreadFile == failure.Loaded)
}
