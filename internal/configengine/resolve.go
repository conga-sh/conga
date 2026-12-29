package configengine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/conga-sh/conga/internal/coerce"
	"github.com/conga-sh/conga/internal/configdata"
	"github.com/conga-sh/conga/internal/container"
	"github.com/conga-sh/conga/internal/filex"
	"github.com/conga-sh/conga/internal/pathx"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/internal/spec"
)

const maxConfigFileSize = 16 * 1024 * 1024

// Resolver resolves and loads configuration files for one application
// invocation. It maps author settings, decoder registrations, and CLI or
// environment targets onto concrete files, validates their contents against
// the command schema, and reports where the effective values came from.
type Resolver struct {
	// AppName is the resolved application name used for conventional XDG probing.
	AppName string
	// EnvPrefix is the global environment variable prefix (including any trailing underscore).
	EnvPrefix string
	// Settings carries the app-level resolution mode declared via the root conga
	// ConfigOptions options.
	Settings spec.ConfigSettings
	// Registry supplies the registered configuration decoders.
	Registry *Registry
}

// EffectiveSearchPaths returns the search paths driving configuration file
// resolution: the author-declared tier when present, otherwise the built-in
// conventional tier (${XDG_CONFIG_HOME:-~/.config}/<app-name>), or nil when
// the tier is unavailable: the application name cannot be resolved, or no
// configuration decoder is registered (config-incapable apps never touch the
// filesystem).
func (r Resolver) EffectiveSearchPaths() []string {
	if len(r.Settings.Tier) > 0 {
		return r.Settings.Tier
	}

	if tier := r.defaultTier(); tier != "" {
		return []string{tier}
	}

	return nil
}

// CandidatePaths returns the expanded candidate configuration paths evaluated
// for an invocation, in reported precedence order: the config-file flag paths
// when named, otherwise the configuration environment variable targets,
// otherwise the explicit option path, otherwise the search tier.
func (r Resolver) CandidatePaths(flagPaths []string, cmd *spec.Command) []string {
	if len(flagPaths) > 0 {
		return slicex.Map(flagPaths, pathx.Expand)
	}

	if envPaths := EnvCandidates(r.EnvPrefix, cmd, r.decoderRegistered()); len(envPaths) > 0 {
		return envPaths
	}

	if r.Settings.Explicit != "" {
		return []string{pathx.Expand(r.Settings.Explicit)}
	}

	return r.defaultSearchCandidatePaths()
}

// SkippedTargets returns the named configuration targets that were set but
// lost to a higher-precedence named source, as the expanded paths resolution
// would have loaded: the environment variable and explicit option paths when
// the config-file flag names paths, and the explicit option path when the
// environment variable does. Skipped paths are never opened. Search-path tiers
// are not named targets and are never reported. Returns nil when no named
// source lost.
func (r Resolver) SkippedTargets(flagTargets []string, cmd *spec.Command) []string {
	envTargets, _, _ := r.EnvTargets(cmd) //nolint:errcheck // a malformed variable is reported by Resolve

	named := [][]string{flagTargets, envTargets}
	if r.Settings.Explicit != "" {
		named = append(named, []string{r.Settings.Explicit})
	}

	for i, targets := range named {
		if len(targets) == 0 {
			continue
		}

		skipped := slices.Concat(named[i+1:]...)
		if len(skipped) == 0 {
			return nil
		}

		return slicex.Unique(slicex.Map(skipped, pathx.Expand))
	}

	return nil
}

// Resolve resolves, loads, and validates the effective configuration files.
// Named targets resolve in precedence order: the config-file flag paths, then
// the configuration environment variable, then the explicit option. The first
// that names a path is used, and each path it names must exist and be
// readable: a named path that is missing is a fatal error. Tier paths are probed opportunistically: the first
// existing file wins, or (in cascading mode) every existing file is
// collected in precedence order (lowest to highest) for merging. Returns the
// loaded paths, the validated configuration data, and the value source; an
// empty file set yields a source of SourceNone. With no flag targets, the
// error [EnvTargets] returns for a malformed environment variable is returned
// as is. For a configuration-file failure it returns whatever paths and data
// resolution produced before the failure with their resolved source, and the
// failure record is available via [FailureOf].
func (r Resolver) Resolve(flagTargets []string, cmd *spec.Command) ([]configdata.File, *configdata.Data, container.Source, error) {
	envTargets, envKey, err := r.EnvTargets(cmd)
	if len(flagTargets) == 0 && err != nil {
		return nil, nil, container.SourceNone, err
	}

	extensions := r.Registry.Extensions()

	files, unread, source, branch, err := findConfigFiles(configTargets{
		flag:      flagTargets,
		env:       envTargets,
		explicit:  r.Settings.Explicit,
		tier:      r.EffectiveSearchPaths(),
		appName:   r.AppName,
		decoders:  extensions,
		cascading: r.Settings.Cascading,
	})
	if err != nil {
		attachFailure(err, branch, envKey, unread)

		return nil, nil, source, err
	}

	values := configdata.New()

	for index, file := range files {
		if err := r.loadAndValidateFile(file.Path, cmd, values); err != nil {
			// Partial values and the files decoded before the failure are
			// returned so provenance reporting can still describe them. The
			// files after the failing one travel as unread on the failure.
			if failure, ok := errors.AsType[*configError](err); ok && failure.searchPath == "" {
				failure.searchPath = file.SearchPath
			}

			attachFailure(err, branch, envKey, files[index+1:])

			return files[:index], values, source, err
		}
	}

	if len(files) == 0 {
		return nil, nil, container.SourceNone, nil
	}

	return files, values, source, nil
}

// ProbedFiles lists the concrete configuration file locations resolution
// probes for one already-expanded search-path tier: an existing directory
// probes the generic "config" stem and the application name stem (when
// resolvable) inside the directory, a missing path is probed as a stem sibling
// of the tier, and both are extended by every registered decoder extension. An
// existing file is resolved as a whole path and yields no probed locations. All
// locations are reported as full paths.
func (r Resolver) ProbedFiles(candidate string, extensions []string) []string {
	fileInfo, err := os.Stat(candidate)
	if err != nil {
		return stemProbes(candidate, extensions)
	}

	if !fileInfo.IsDir() {
		return nil
	}

	return directoryProbes(candidate, r.AppName, extensions)
}

// ConfigExamples suggests example configuration file locations the user can
// create for the application to see, derived from the first search-path tier
// (the highest-precedence tier): the in-directory candidates, plus the stem
// sibling when the tier path is not an existing directory, deduplicated. Returns nil when no search tier participates in the
// candidate list.
func (r Resolver) ConfigExamples(candidates []string, tiers []string, extensions []string) []string {
	tier := ""

	for _, candidate := range candidates {
		if slices.Contains(tiers, candidate) {
			tier = candidate

			break
		}
	}

	if tier == "" {
		return nil
	}

	probes := directoryProbes(tier, r.AppName, extensions)

	// Resolution probes the stem sibling only for a tier path that is not an
	// existing directory (resolveTierConfigFile), so only then is it a
	// location the user can create. Suggesting it for an existing directory
	// would also produce names such as "..yaml" for the "." tier.
	if fileInfo, err := os.Stat(tier); err != nil || !fileInfo.IsDir() {
		probes = append(probes, stemProbes(tier, extensions)...)
	}

	return slicex.Unique(probes)
}

// EnvTargets returns the environment targets for the resolver's prefix and
// decoder state, as the free function EnvTargets does.
func (r Resolver) EnvTargets(cmd *spec.Command) ([]string, string, error) {
	return EnvTargets(r.EnvPrefix, cmd, r.decoderRegistered())
}

// EnvKeys returns the environment variables that can carry configuration file
// targets (spec.ConfigEnvVars): the ConfigFile's own variables when one is
// declared, otherwise <PREFIX>_CONFIG for an app with a registered decoder
// (decoderRegistered), otherwise none.
func EnvKeys(envPrefix string, cmd *spec.Command, decoderRegistered bool) []string {
	return spec.ConfigEnvVars(envPrefix, cmd, decoderRegistered)
}

// EnvCandidates returns the expanded candidate configuration paths named by the
// first set configuration environment variable, split by the same rule
// resolution applies, or nil when none is set.
func EnvCandidates(envPrefix string, cmd *spec.Command, decoderRegistered bool) []string {
	targets, _, _ := EnvTargets(envPrefix, cmd, decoderRegistered) //nolint:errcheck // a malformed variable is reported by Resolve
	if len(targets) == 0 {
		return nil
	}

	return slicex.Map(targets, pathx.Expand)
}

// EnvTargets reads the first set configuration environment variable into
// named targets and returns them with the variable's name. A single-value
// config-file flag, or no config-file flag, treats the variable as one trimmed
// path. A multi-value flag splits it by the configured separator. The error is
// the raw coerce.SplitItems failure (an empty or blank value, or an empty
// item), returned with the variable's name and no targets. It returns nil
// targets and no error when no environment variable is set.
func EnvTargets(envPrefix string, cmd *spec.Command, decoderRegistered bool) ([]string, string, error) {
	separator := "none"

	if cmd != nil && cmd.ConfigFileFlag != nil && cmd.ConfigFileFlag.IsSlice {
		separator = cmd.ConfigFileFlag.Sep
	}

	for _, envKey := range EnvKeys(envPrefix, cmd, decoderRegistered) {
		value := os.Getenv(envKey)
		if value == "" {
			continue
		}

		targets, err := coerce.SplitItems(value, separator, true)
		if err != nil {
			return nil, envKey, err
		}

		return targets, envKey, nil
	}

	return nil, "", nil
}

// configTargets carries every configuration file source findConfigFiles
// chooses between, in precedence order: the config-file flag paths, the
// configuration environment variable paths, the explicit option path, and the
// search tier.
type configTargets struct {
	flag      []string
	env       []string
	explicit  string
	tier      []string
	appName   string
	decoders  []string
	cascading bool
}

// decoderRegistered reports whether at least one config decoder is
// registered, which decides whether an app without a ConfigFile reads
// <PREFIX>_CONFIG (spec.ConfigEnvVars).
func (r Resolver) decoderRegistered() bool {
	return r.Registry != nil && len(r.Registry.Extensions()) > 0
}

// defaultTier returns the built-in conventional configuration search tier,
// `${XDG_CONFIG_HOME:-~/.config}/<app-name>`, or "" when the tier is
// unavailable.
func (r Resolver) defaultTier() string {
	if r.AppName == "" || r.Registry == nil || len(r.Registry.Extensions()) == 0 {
		return ""
	}

	return pathx.Expand("${XDG_CONFIG_HOME:-~/.config}/" + r.AppName)
}

func (r Resolver) defaultSearchCandidatePaths() []string {
	seen := make(map[string]bool)

	var paths []string

	addPath := func(path string) {
		if path == "" {
			return
		}

		expanded := pathx.Expand(path)
		if !seen[expanded] {
			seen[expanded] = true
			paths = append(paths, expanded)
		}
	}

	for _, path := range r.EffectiveSearchPaths() {
		addPath(path)
	}

	return paths
}

func (r Resolver) loadAndValidateFile(path string, cmd *spec.Command, dest *configdata.Data) error {
	data, err := filex.ReadLimited(path, maxConfigFileSize)
	if err != nil {
		if errors.Is(err, filex.ErrFileSizeLimitExceeded) {
			return &configError{
				path:  path,
				msg:   fmt.Sprintf("cannot read config file %s: %v", pathx.Quote(path), err),
				cause: err,
				kind:  FailureUnreadable,
			}
		}

		described := filex.DescribePathError("config file", path, err)

		return &configError{
			path:  path,
			msg:   described.Error(),
			cause: described,
			kind:  failureKindForPathError(err),
		}
	}

	extension := strings.ToLower(filepath.Ext(path))

	decode := r.Registry.Decoder(extension)
	if decode == nil {
		return &configError{
			path: path,
			msg:  fmt.Sprintf("unsupported config file format %q for %s", extension, pathx.Quote(path)),
			kind: FailureInvalid,
		}
	}

	object, err := decode(data)
	if err != nil {
		return &configError{
			path:  path,
			msg:   fmt.Sprintf("cannot parse config file %s: %v", pathx.Quote(path), err),
			cause: err,
			kind:  FailureInvalid,
		}
	}

	if err := validateCommandConfig(object, cmd, dest, path); err != nil {
		// Validation failures carry no path of their own. Attach the file so
		// the failure can be marked in the --why report.
		if failure, ok := errors.AsType[*configError](err); ok {
			failure.path = path
			failure.kind = FailureInvalid
		}

		return err
	}

	return nil
}

// attachFailure records the resolution branch, naming environment variable,
// and unread files on a configError so FailureOf can report them.
func attachFailure(err error, branch FailureBranch, envKey string, unread []configdata.File) {
	failure, ok := errors.AsType[*configError](err)
	if !ok {
		return
	}

	failure.branch = branch

	if branch == FailureBranchEnv {
		failure.envKey = envKey
	}

	failure.unread = unread
}

// failureKindForPathError classifies a filesystem failure on a configuration
// file: a missing file is missing, everything else is unreadable.
func failureKindForPathError(err error) FailureKind {
	if errors.Is(err, os.ErrNotExist) {
		return FailureMissing
	}

	return FailureUnreadable
}

// findConfigFiles resolves the configuration files to load and reports their
// value source. The first named source that is set wins: the config-file flag
// paths (SourceCLI), then the environment variable paths (SourceEnv), then the
// explicit option path (SourceConfig). Each named path must exist and be
// readable: a missing one is a fatal error. Without a named source, the search
// tier is probed opportunistically (SourceConfig): the first existing file
// wins, or (in cascading mode) every existing file is collected in
// precedence order (lowest to highest) for merging. Returns an empty set and
// SourceNone when nothing resolves.
func findConfigFiles(targets configTargets) ([]configdata.File, []configdata.File, container.Source, FailureBranch, error) {
	switch {
	case len(targets.flag) > 0:
		files, unread, source, err := resolveNamedConfigFiles(targets.flag, container.SourceCLI)

		return files, unread, source, FailureBranchCLI, err
	case len(targets.env) > 0:
		files, unread, source, err := resolveNamedConfigFiles(targets.env, container.SourceEnv)

		return files, unread, source, FailureBranchEnv, err
	case targets.explicit != "":
		files, unread, source, err := resolveNamedConfigFiles([]string{targets.explicit}, container.SourceConfig)

		return files, unread, source, FailureBranchExplicit, err
	}

	var (
		files  []configdata.File
		unread []configdata.File
		err    error
	)

	if targets.cascading {
		files, unread, err = collectTierConfigFiles(targets.tier, targets.appName, targets.decoders)
	} else {
		var file configdata.File

		file, err = findFirstTierConfigFile(targets.tier, targets.appName, targets.decoders)
		if file.Path != "" {
			files = []configdata.File{file}
		}
	}

	if err != nil {
		return nil, unread, container.SourceConfig, FailureBranchTier, err
	}

	if len(files) == 0 {
		return nil, nil, container.SourceNone, FailureBranchTier, nil
	}

	return files, nil, container.SourceConfig, FailureBranchTier, nil
}

// resolveNamedConfigFiles verifies every named configuration path and returns
// the clean paths with the given source, or the first read failure. On a
// failure the paths verified before it and the targets never reached (expanded,
// never statted) travel back as unread so provenance reporting can list every
// sibling as skipped instead of guessing from the filesystem.
func resolveNamedConfigFiles(targets []string, source container.Source) ([]configdata.File, []configdata.File, container.Source, error) {
	resolved := make([]configdata.File, 0, len(targets))

	for index, target := range targets {
		clean, err := resolveExplicitConfigFile(target)
		if err != nil {
			unread := slices.Concat(resolved, slicex.Map(targets[index+1:], func(next string) configdata.File {
				return namedFile(pathx.Expand(next))
			}))

			return nil, unread, source, err
		}

		resolved = append(resolved, namedFile(clean))
	}

	return resolved, nil, source, nil
}

func namedFile(path string) configdata.File {
	return configdata.File{
		Path:       path,
		SearchPath: path,
	}
}

// resolveExplicitConfigFile expands and verifies a single explicit config file
// path, returning its clean path or a configError if it cannot be read.
func resolveExplicitConfigFile(target string) (string, error) {
	clean := pathx.Expand(target)
	if _, err := os.Stat(clean); err != nil {
		described := filex.DescribePathError("config file", target, err)

		return "", &configError{
			path:       clean,
			searchPath: clean,
			msg:        described.Error(),
			cause:      described,
			kind:       failureKindForPathError(err),
		}
	}

	return clean, nil
}

// findFirstTierConfigFile probes the search tier in precedence order and
// returns the first existing configuration file paired with its expanded
// search path, or a zero File when none resolves.
func findFirstTierConfigFile(tier []string, appName string, decoders []string) (configdata.File, error) {
	for _, path := range tier {
		file, err := resolveTierConfigFile(path, appName, decoders)
		if err != nil {
			return configdata.File{}, err
		}

		if file.Path != "" {
			return file, nil
		}
	}

	return configdata.File{}, nil
}

// collectTierConfigFiles probes every search path tier and returns all existing
// config files ordered from lowest precedence to highest precedence
// (system -> user -> local). When a location fails, probing continues so the
// other locations' files travel back as unread and any later conflicting search
// paths are recorded on the first error. An error that is not a configError
// stops the search.
func collectTierConfigFiles(searchPaths []string, appName string, decoders []string) ([]configdata.File, []configdata.File, error) {
	var (
		tierFiles []configdata.File
		firstErr  *configError
	)

	for _, path := range searchPaths {
		file, err := resolveTierConfigFile(path, appName, decoders)
		if err != nil {
			failure, ok := errors.AsType[*configError](err)
			if !ok {
				return nil, nil, err
			}

			firstErr = recordTierError(failure, firstErr)

			continue
		}

		if file.Path != "" {
			tierFiles = append(tierFiles, file)
		}
	}

	if firstErr != nil {
		return nil, tierFiles, firstErr
	}

	slices.Reverse(tierFiles)

	return tierFiles, nil, nil
}

// recordTierError records a tier lookup failure in cascading mode and returns
// the first failure of the search. A later conflict appends its search path to
// that first failure.
func recordTierError(failure, firstErr *configError) *configError {
	if firstErr == nil {
		return failure
	}

	if failure.kind == FailureConflict {
		firstErr.conflicts = append(firstErr.conflicts, failure.searchPath)
	}

	return firstErr
}

func resolveTierConfigFile(tierPath string, appName string, decoders []string) (configdata.File, error) {
	clean := pathx.Expand(tierPath)

	fileInfo, err := os.Stat(clean)
	if err == nil {
		if !fileInfo.IsDir() {
			return namedFile(clean), nil
		}

		return probeDirectoryConfigFile(clean, appName, decoders)
	}

	return probeStemConfigFile(clean, decoders)
}

func probeDirectoryConfigFile(dirPath string, appName string, decoders []string) (configdata.File, error) {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		readErr := &configError{
			path:       dirPath,
			searchPath: dirPath,
			msg:        fmt.Sprintf("read dir %s: %v", pathx.Quote(dirPath), err),
			cause:      err,
			kind:       FailureUnreadableDirectory,
		}

		return configdata.File{}, readErr
	}

	var matched []string

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()

		extension := strings.ToLower(filepath.Ext(name))
		if extension == "" || (len(decoders) > 0 && !slices.Contains(decoders, extension)) {
			continue
		}

		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if isConfigCandidate(stem, appName) {
			matched = append(matched, filepath.Join(dirPath, name))
		}
	}

	return resolveMatchedConfigCandidates(matched, dirPath, "in directory "+pathx.Quote(dirPath))
}

func probeStemConfigFile(stemPath string, decoders []string) (configdata.File, error) {
	var matched []string

	for _, extension := range decoders {
		candidate := stemPath + extension
		if fileInfo, err := os.Stat(candidate); err == nil && !fileInfo.IsDir() {
			matched = append(matched, filepath.Clean(candidate))
		}
	}

	return resolveMatchedConfigCandidates(matched, stemPath, "for stem "+pathx.Quote(stemPath))
}

// resolveMatchedConfigCandidates reduces a set of matched config file
// candidates to a single file paired with searchPath, or returns a conflict
// configError when multiple candidates exist.
func resolveMatchedConfigCandidates(matched []string, searchPath, location string) (configdata.File, error) {
	if len(matched) == 0 {
		return configdata.File{}, nil
	}

	if len(matched) == 1 {
		return configdata.File{
			Path:       matched[0],
			SearchPath: searchPath,
		}, nil
	}

	slices.Sort(matched)

	baseNames := slicex.Map(matched, filepath.Base)

	conflictErr := &configError{
		path:       searchPath,
		searchPath: searchPath,
		msg:        fmt.Sprintf("multiple conflicting config files found %s: %s", location, strings.Join(baseNames, ", ")),
		kind:       FailureConflict,
	}

	return configdata.File{}, conflictErr
}

// isConfigCandidate reports whether a file stem inside a directory search tier
// can hold the application's configuration: the generic "config" stem or the
// application name itself, matched case-insensitively. Both stems still
// require a decoder-registered file extension (applied by the caller), which
// is why extensionless rc-style dotfiles (".bashrc" convention) are not
// matched: without an extension no decoder could ever parse them.
func isConfigCandidate(stem string, appName string) bool {
	if strings.EqualFold(stem, "config") {
		return true
	}

	if appName != "" {
		return strings.EqualFold(stem, strings.TrimSpace(appName))
	}

	return false
}

// directoryProbes lists the candidate configuration file locations probed
// inside a directory search tier: the generic "config" stem and the
// application name stem (when resolvable), each extended by every registered
// decoder extension.
func directoryProbes(dirPath string, appName string, extensions []string) []string {
	stems := []string{"config"}
	if trimmedName := strings.TrimSpace(appName); trimmedName != "" {
		stems = append(stems, trimmedName)
	}

	probes := make([]string, 0, len(stems)*len(extensions))

	for _, stem := range stems {
		for _, extension := range extensions {
			probes = append(probes, filepath.Join(dirPath, stem+extension))
		}
	}

	return probes
}

// stemProbes lists the candidate configuration file locations probed for a
// missing stem path: the stem extended by every registered decoder extension.
func stemProbes(stemPath string, extensions []string) []string {
	probes := make([]string, 0, len(extensions))

	for _, extension := range extensions {
		probes = append(probes, stemPath+extension)
	}

	return probes
}
