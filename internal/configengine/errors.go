package configengine

import (
	"errors"
	"fmt"

	"github.com/conga-sh/conga/internal/configdata"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/pathx"
)

const (
	// FailureMissing marks a named configuration file that does not exist.
	FailureMissing FailureKind = "missing"
	// FailureInvalid marks a file that was read but cannot be used: malformed
	// content, an unknown or duplicate key, a shape error, an unsupported
	// format.
	FailureInvalid FailureKind = "invalid"
	// FailureUnreadable marks a file that could not be read, including a
	// size-limit failure.
	FailureUnreadable FailureKind = "unreadable"
	// FailureConflict marks multiple conflicting configuration files found for
	// one search-path tier.
	FailureConflict FailureKind = "conflict"
	// FailureUnreadableDirectory marks a search directory that could not be
	// read, so no file in it is known.
	FailureUnreadableDirectory FailureKind = "unreadable directory"
)

const (
	// FailureBranchCLI marks paths named by the config-file flag.
	FailureBranchCLI FailureBranch = "cli"
	// FailureBranchEnv marks paths named by a configuration environment
	// variable.
	FailureBranchEnv FailureBranch = "env"
	// FailureBranchExplicit marks the path declared by ConfigExplicit.
	FailureBranchExplicit FailureBranch = "explicit"
	// FailureBranchTier marks a file found through the search tier.
	FailureBranchTier FailureBranch = "tier"
)

// FailureKind classifies a configuration file failure for provenance
// reporting under --why.
type FailureKind string

// FailureBranch names the configuration resolution branch that produced the
// failing file.
type FailureBranch string

// Failure is the exported record of a configuration file failure: the failing
// file or search directory as recorded by the engine, the expanded search path
// or target it belongs to, its kind, the resolution branch that named it, the
// environment variable that named it (environment branch only), the files
// resolution did not read (verified or found before or after the failure,
// including files in other search paths when a search location fails in
// cascading mode), and the search paths of any later conflicting locations in
// cascading mode. In cascading mode it records the first failure of the search.
type Failure struct {
	Path       string
	SearchPath string
	Kind       FailureKind
	Branch     FailureBranch
	EnvKey     string
	Unread     []configdata.File
	Conflicts  []string
}

// FailureOf extracts the Failure record from err when err is a configuration
// file failure carrying a file or search directory path. Programmatic-document
// validation errors carry no path and report false, as do all non-configengine
// errors.
func FailureOf(err error) (Failure, bool) {
	failure, ok := errors.AsType[*configError](err)
	if !ok || failure.path == "" {
		return Failure{}, false
	}

	return Failure{
		Path:       failure.path,
		SearchPath: failure.searchPath,
		Kind:       failure.kind,
		Branch:     failure.branch,
		EnvKey:     failure.envKey,
		Unread:     failure.unread,
		Conflicts:  failure.conflicts,
	}, true
}

// configError represents a failure reading or parsing configuration files or
// search directories, or a strict-validation failure inside a file. Its Error
// is the first line alone. Only strict-validation errors carry an origin (the
// file or document the offending entry came from) and may carry a hint; the
// errors from finding and loading files name their file or directory in the
// message instead.
type configError struct {
	path       string
	searchPath string
	msg        string
	cause      error
	kind       FailureKind
	// branch and envKey record how the failing file was named, unread the
	// files resolution did not read (verified or found before or after the
	// failure, including files in other search paths when a search location
	// fails in cascading mode), and conflicts the search paths of later
	// conflicting locations in cascading mode. They travel to FailureOf callers
	// for --why failure reporting. A cascading search keeps its first failure
	// and searches on.
	branch    FailureBranch
	envKey    string
	unread    []configdata.File
	conflicts []string

	// origin is the text of the "from:" line, or "" for none.
	origin string

	// hint is the action that fixes the error, or "".
	hint string

	// note is the detail about the error, or "".
	note string
}

func newKeyConfigError(origin, msg string) *configError {
	return &configError{
		msg:    msg,
		origin: origin,
		kind:   FailureInvalid,
	}
}

func (e *configError) Error() string {
	if e.msg != "" {
		return e.msg
	}

	if e.path != "" && e.cause != nil {
		return fmt.Sprintf("config file %s: %v", pathx.Quote(e.path), e.cause)
	}

	if e.path != "" {
		return fmt.Sprintf("config file %s error", pathx.Quote(e.path))
	}

	if e.cause != nil {
		return e.cause.Error()
	}

	return "config error"
}

// Origins returns the "from:" text of a strict-validation error. It is the
// config file or the document label the offending entry came from. When the
// error has no origin of its own it returns its cause's, by the chain rule. It
// is nil when the cause has none either, as for an error from finding or
// loading files.
func (e *configError) Origins() []string {
	if e.origin == "" {
		return errlines.Origins(e.cause)
	}

	return []string{e.origin}
}

// Hint returns the action that fixes the error, such as a did-you-mean
// suggestion. When the error has none it returns its cause's, by the chain
// rule, or "".
func (e *configError) Hint() string {
	if e.hint != "" {
		return e.hint
	}

	return errlines.Hint(e.cause)
}

// Note returns the detail about the error, such as where a repeated key was
// first declared. When the error has none it returns its cause's, by the chain
// rule, or "".
func (e *configError) Note() string {
	if e.note != "" {
		return e.note
	}

	return errlines.Note(e.cause)
}

func (e *configError) Unwrap() error {
	return e.cause
}

// withHint sets the action that fixes the error.
func (e *configError) withHint(hint string) *configError {
	e.hint = hint

	return e
}

// withNote sets the detail about the error.
func (e *configError) withNote(note string) *configError {
	e.note = note

	return e
}
