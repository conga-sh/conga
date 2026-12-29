// Package system provides domain types and autocompletion predictors for system
// users, groups, running processes, PIDs, POSIX signals, locales, and
// environment variables, plus optional standard library bindings for
// *user.User, *user.Group, and syscall.Signal fields.
//
// Every exported domain type implements encoding.TextUnmarshaler and Predict:
// fields declared with these types coerce automatically and complete from
// package tables or live system state. An invalid command-line value is
// reported as a *conga.UsageError that names the flag and the reason. Group.Lookup
// and User.Lookup report a blank receiver as an error naming the failed lookup.
//
// Mount [RegisterUser], [RegisterGroup], or [RegisterSignal] to register the
// corresponding standard library types and enable completion on fields typed
// with them:
//
//	type CLI struct {
//		User   conga.OptionalFlag[system.User]    `help:"Run as user"`
//		Signal conga.OptionalFlag[syscall.Signal] `help:"Termination signal"`
//	}
//
//	app := conga.New[CLI]().Use(system.RegisterSignal)
//
// Signals accept POSIX names (SIGHUP, SIGINT, TERM) or integer literals
// (15, 0xf) between 1 and the platform's highest signal (64 on Linux);
// numeric inputs share CONGA's integer syntax and reject leading-zero
// decimals. The [RegisterUser], [RegisterGroup], and
// [RegisterSignal] bindings trim input and reject empty values; failed user and
// group lookups name the value while keeping the os/user error as the cause.
//
// See https://docs.conga.sh/reference/domain-types/ for the domain type
// reference.
package system

import (
	"encoding"
	"errors"
	"fmt"
	"os"
	"os/user"
	"strconv"
	"strings"
	"syscall"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/intx"
	"github.com/conga-sh/conga/internal/signals"
	"github.com/conga-sh/conga/predict"
)

var (
	_ fmt.Stringer             = EnvVar("")
	_ encoding.TextMarshaler   = EnvVar("")
	_ encoding.TextUnmarshaler = (*EnvVar)(nil)
	_ conga.HelpProvider       = EnvVar("")
	_ conga.Predictable        = EnvVar("")

	_ fmt.Stringer             = Group("")
	_ encoding.TextMarshaler   = Group("")
	_ encoding.TextUnmarshaler = (*Group)(nil)
	_ conga.HelpProvider       = Group("")
	_ conga.Predictable        = Group("")

	_ fmt.Stringer             = Locale("")
	_ encoding.TextMarshaler   = Locale("")
	_ encoding.TextUnmarshaler = (*Locale)(nil)
	_ conga.HelpProvider       = Locale("")
	_ conga.Predictable        = Locale("")

	_ fmt.Stringer             = PID(0)
	_ encoding.TextMarshaler   = PID(0)
	_ encoding.TextUnmarshaler = (*PID)(nil)
	_ conga.HelpProvider       = PID(0)
	_ conga.Predictable        = PID(0)

	_ fmt.Stringer             = Process("")
	_ encoding.TextMarshaler   = Process("")
	_ encoding.TextUnmarshaler = (*Process)(nil)
	_ conga.HelpProvider       = Process("")
	_ conga.Predictable        = Process("")

	_ fmt.Stringer             = Signal("")
	_ encoding.TextMarshaler   = Signal("")
	_ encoding.TextUnmarshaler = (*Signal)(nil)
	_ conga.HelpProvider       = Signal("")
	_ conga.Predictable        = Signal("")

	_ fmt.Stringer             = User("")
	_ encoding.TextMarshaler   = User("")
	_ encoding.TextUnmarshaler = (*User)(nil)
	_ conga.HelpProvider       = User("")
	_ conga.Predictable        = User("")
)

var (
	errEmptyGroup error = rejectedError{message: "group lookup: empty group name"}
	errEmptyUser  error = rejectedError{message: "user lookup: empty username"}
)

// EnvVar represents an environment variable name with automatic environment completion.
type EnvVar string

// Predict returns environment variable autocompletion candidates.
func (e EnvVar) Predict() predict.Predictor {
	return EnvVars()
}

// Help returns the default value syntax description for environment variable
// flags. The engine renders this text in the flag's help column when the field
// declares no help tag; a field with a help tag shows that text instead. Shells
// also show it as the description of the flag's completion candidates.
func (e EnvVar) Help() string {
	return "Environment variable name (e.g. PATH)"
}

// String returns the environment variable name.
func (e EnvVar) String() string {
	return string(e)
}

// Value returns the value of the environment variable via os.Getenv.
func (e EnvVar) Value() string {
	return os.Getenv(string(e))
}

// Lookup queries the environment variable via os.LookupEnv.
func (e EnvVar) Lookup() (string, bool) {
	return os.LookupEnv(string(e))
}

// MarshalText encodes the environment variable name as UTF-8 text.
func (e EnvVar) MarshalText() ([]byte, error) {
	return []byte(e), nil
}

// UnmarshalText sets the environment variable name.
func (e *EnvVar) UnmarshalText(text []byte) error {
	raw := strings.TrimSpace(string(text))
	if raw == "" {
		return emptyValueError("environment variable name")
	}

	*e = EnvVar(raw)

	return nil
}

// Group represents a system user group with automatic group completion.
type Group string

// Predict returns system group autocompletion candidates.
func (g Group) Predict() predict.Predictor {
	return Groups()
}

// Help returns the default value syntax description for system group flags. The
// engine renders this text in the flag's help column when the field declares no
// help tag; a field with a help tag shows that text instead. Shells also show
// it as the description of the flag's completion candidates.
func (g Group) Help() string {
	return "System group name"
}

// String returns the group name.
func (g Group) String() string {
	return string(g)
}

// Lookup queries system group details using os/user.LookupGroup.
func (g Group) Lookup() (*user.Group, error) {
	if g == "" {
		return nil, errEmptyGroup
	}

	grp, err := lookupGroup(string(g))
	if err != nil {
		return nil, fmt.Errorf("group lookup: %w", err)
	}

	return grp, nil
}

// MarshalText encodes the group name as UTF-8 text.
func (g Group) MarshalText() ([]byte, error) {
	return []byte(g), nil
}

// UnmarshalText sets the group name.
func (g *Group) UnmarshalText(text []byte) error {
	raw := strings.TrimSpace(string(text))
	if raw == "" {
		return emptyValueError("group")
	}

	*g = Group(raw)

	return nil
}

// Locale represents an internationalization locale identifier with automatic locale completion.
type Locale string

// Predict returns locale autocompletion candidates.
func (l Locale) Predict() predict.Predictor {
	return Locales()
}

// Help returns the default value syntax description for locale flags. The
// engine renders this text in the flag's help column when the field declares no
// help tag; a field with a help tag shows that text instead. Shells also show
// it as the description of the flag's completion candidates.
func (l Locale) Help() string {
	return "Locale identifier (e.g. en_US.UTF-8)"
}

// String returns the locale identifier.
func (l Locale) String() string {
	return string(l)
}

// MarshalText encodes the locale identifier as UTF-8 text.
func (l Locale) MarshalText() ([]byte, error) {
	return []byte(l), nil
}

// UnmarshalText sets the locale identifier after validating POSIX locale
// syntax: C, POSIX (case-sensitive special tokens, each optionally carrying
// [.codeset][@modifier] and no territory slot), or
// language[_territory][.codeset][@modifier], where language is 2-3 ASCII
// letters, territory is 2 ASCII letters or 3 digits, and codeset and
// modifier are each one or more ASCII letters, digits, "-" or "_".
func (l *Locale) UnmarshalText(text []byte) error {
	raw := strings.TrimSpace(string(text))
	if raw == "" {
		return emptyValueError("locale")
	}

	if err := parseLocale(raw); err != nil {
		return err
	}

	*l = Locale(raw)

	return nil
}

// PID represents a positive process identifier with active process
// autocompletion. Its Predict hook pairs with ProcessIDs().
type PID int

// Predict returns active process ID autocompletion candidates.
func (p PID) Predict() predict.Predictor {
	return ProcessIDs()
}

// Help returns the default value syntax description for PID flags. The engine
// renders this text in the flag's help column when the field declares no help
// tag; a field with a help tag shows that text instead. Shells also show it as
// the description of the flag's completion candidates.
func (p PID) Help() string {
	return "Process ID (a positive integer)"
}

// Int returns the PID as an integer.
func (p PID) Int() int {
	return int(p)
}

// String returns the PID formatted as a string.
func (p PID) String() string {
	return strconv.Itoa(int(p))
}

// MarshalText encodes the PID as UTF-8 text.
func (p PID) MarshalText() ([]byte, error) {
	return []byte(strconv.Itoa(int(p))), nil
}

// UnmarshalText validates and parses a positive PID.
func (p *PID) UnmarshalText(text []byte) error {
	raw := strings.TrimSpace(string(text))
	if raw == "" {
		return emptyValueError("PID")
	}

	value, err := intx.ParseInt(raw, 0)
	if err != nil {
		note := ""
		if intErr, ok := errors.AsType[*intx.Error](err); ok {
			note = intErr.Note()
		}

		return rejectedError{message: fmt.Sprintf("invalid PID %q", raw), note: note}
	}

	if value <= 0 {
		return rejectedError{message: fmt.Sprintf("invalid PID %q", raw), note: "must be a positive integer"}
	}

	*p = PID(value)

	return nil
}

// Process represents a system process executable name with active process
// completion. The stored value is the executable name; its Predict hook pairs
// with ProcessNames().
type Process string

// Predict returns active process autocompletion candidates.
func (p Process) Predict() predict.Predictor {
	return ProcessNames()
}

// Help returns the default value syntax description for process name flags. The
// engine renders this text in the flag's help column when the field declares no
// help tag; a field with a help tag shows that text instead. Shells also show
// it as the description of the flag's completion candidates.
func (p Process) Help() string {
	return "Process executable name (e.g. postgres)"
}

// String returns the process executable name.
func (p Process) String() string {
	return string(p)
}

// MarshalText encodes the process executable name as UTF-8 text.
func (p Process) MarshalText() ([]byte, error) {
	return []byte(p), nil
}

// UnmarshalText sets the process executable name.
func (p *Process) UnmarshalText(text []byte) error {
	raw := strings.TrimSpace(string(text))
	if raw == "" {
		return emptyValueError("process")
	}

	*p = Process(raw)

	return nil
}

// Signal represents a POSIX or system signal by name or numeric code.
type Signal string

// Predict returns kill signal autocompletion candidates.
func (s Signal) Predict() predict.Predictor {
	return Signals()
}

// Help returns the default value syntax description for signal flags. The
// engine renders this text in the flag's help column when the field declares no
// help tag; a field with a help tag shows that text instead. Shells also show
// it as the description of the flag's completion candidates.
func (s Signal) Help() string {
	return "Signal name or number (e.g. SIGTERM, 9)"
}

// String returns the signal representation.
func (s Signal) String() string {
	return string(s)
}

// Signal converts the signal string into a syscall.Signal. It is a total
// conversion of a value already validated by UnmarshalText: an empty value,
// unrecognized text, and out-of-range numbers all yield 0. Callers that must
// reject unknown input validate it with UnmarshalText or the parser installed
// by RegisterSignal before converting; predictor callbacks have no error
// channel and ignore unknown text by construction.
func (s Signal) Signal() syscall.Signal {
	sig, _ := signals.Lookup(string(s))

	return sig
}

// MarshalText encodes the signal representation as UTF-8 text.
func (s Signal) MarshalText() ([]byte, error) {
	return []byte(s), nil
}

// UnmarshalText validates that the text represents a recognized signal.
func (s *Signal) UnmarshalText(text []byte) error {
	raw := strings.TrimSpace(string(text))
	if _, err := parseSignal(raw); err != nil {
		return err
	}

	*s = Signal(raw)

	return nil
}

// User represents a system username with automatic user autocompletion.
type User string

// Predict returns system username autocompletion candidates.
func (u User) Predict() predict.Predictor {
	return Users()
}

// Help returns the default value syntax description for username flags. The
// engine renders this text in the flag's help column when the field declares no
// help tag; a field with a help tag shows that text instead. Shells also show
// it as the description of the flag's completion candidates.
func (u User) Help() string {
	return "System username"
}

// String returns the username.
func (u User) String() string {
	return string(u)
}

// Lookup queries system user details using os/user.Lookup.
func (u User) Lookup() (*user.User, error) {
	if u == "" {
		return nil, errEmptyUser
	}

	usr, err := lookupUser(string(u))
	if err != nil {
		return nil, fmt.Errorf("user lookup: %w", err)
	}

	return usr, nil
}

// MarshalText encodes the username as UTF-8 text.
func (u User) MarshalText() ([]byte, error) {
	return []byte(u), nil
}

// UnmarshalText sets the username.
func (u *User) UnmarshalText(text []byte) error {
	raw := strings.TrimSpace(string(text))
	if raw == "" {
		return emptyValueError("user")
	}

	*u = User(raw)

	return nil
}

// RegisterGroup mounts *user.Group support onto the app builder: the parser
// trims input, rejects empty values, and resolves group names with
// os/user.LookupGroup (unknown-group failures name the group and keep the
// os/user error as the cause; a lookup that fails for another reason reports
// cannot look up group "..." with that reason as the note), while completion
// offers the host's groups. Apply with app.Use.
func RegisterGroup[T any](app *conga.App[T]) {
	app.RegisterType(parseGroup, conga.WithPredictor(Groups()))
}

// RegisterSignal mounts syscall.Signal support onto the app builder: the parser
// trims input, rejects empty values, accepts POSIX signal names (SIGHUP, TERM)
// and integer literals (15, 0xf) between 1 and the platform's highest signal,
// and completion offers the platform's signal table. Integer inputs reject
// leading-zero decimals. Apply with app.Use.
func RegisterSignal[T any](app *conga.App[T]) {
	app.RegisterType(parseSignal, conga.WithPredictor(Signals()))
}

// RegisterUser mounts *user.User support onto the app builder: the parser
// trims input, rejects empty values, and resolves usernames with os/user.Lookup
// (unknown-user failures name the user and keep the os/user error as the
// cause; a lookup that fails for another reason reports cannot look up user
// "..." with that reason as the note), while completion offers the host's
// users. Apply with app.Use.
func RegisterUser[T any](app *conga.App[T]) {
	app.RegisterType(parseUser, conga.WithPredictor(Users()))
}

// EnvVars configures completion of environment variable names currently defined
// in the execution environment or in the prediction context.
func EnvVars() predict.Predictor {
	return predict.Callback(actionEnvVars)
}

// Groups configures completion of system user groups.
func Groups() predict.Predictor {
	return predict.Callback(actionGroups)
}

// Locales configures completion of system and standard internationalization
// locale identifiers that [Locale.UnmarshalText] accepts.
func Locales() predict.Predictor {
	return predict.Callback(actionLocales)
}

// PIDs is an alias for [ProcessIDs], configuring completion of active process IDs.
func PIDs() predict.Predictor {
	return ProcessIDs()
}

// ProcessIDs configures completion of active process IDs with their executable names as descriptions.
// Full process scanning is supported on Linux via /proc; on other platforms, it returns the current process.
// It pairs with the PID type.
func ProcessIDs() predict.Predictor {
	return predict.Callback(actionProcessIDs)
}

// Processes is an alias for [ProcessNames], configuring completion of active running process executable names.
func Processes() predict.Predictor {
	return ProcessNames()
}

// ProcessNames configures completion of active running process executable names.
// Full process scanning is supported on Linux via /proc; on other platforms, it returns the current process.
// It pairs with the Process type, whose stored value is an executable name.
func ProcessNames() predict.Predictor {
	return predict.Callback(actionProcessNames)
}

// Signals configures completion of standard POSIX / system signals.
func Signals() predict.Predictor {
	return predict.Callback(actionSignals)
}

// Users configures completion of system user accounts.
func Users() predict.Predictor {
	return predict.Callback(actionUsers)
}

// rejectedError reports a value a system type rejects, with the message the
// user sees. The type found the problem itself, so it has no cause.
type rejectedError struct {
	message string
	note    string
}

func (e rejectedError) Error() string {
	return e.message
}

// Note returns the detail on the rejection, such as the accepted range, or "".
func (e rejectedError) Note() string {
	return e.note
}

// lookupError reports a failed standard-library lookup while keeping the
// underlying lookup error as its cause.
type lookupError struct {
	message string
	note    string
	cause   error
}

func (e *lookupError) Error() string {
	return e.message
}

// Note returns the system's reason when the message doesn't give it, or "".
func (e *lookupError) Note() string {
	return e.note
}

func (e *lookupError) Unwrap() error {
	return e.cause
}

// accountLookupError reports a failed user or group lookup; noun is "user" or
// "group". unknown says that no such account exists, which the message states by
// itself; any other failure carries the system's reason as the note.
func accountLookupError(noun, raw string, unknown bool, err error) error {
	if unknown {
		return &lookupError{
			message: fmt.Sprintf("unknown %s %q", noun, raw),
			cause:   err,
		}
	}

	return &lookupError{
		message: fmt.Sprintf("cannot look up %s %q", noun, raw),
		note:    err.Error(),
		cause:   err,
	}
}

func emptyValueError(noun string) error {
	return rejectedError{message: `invalid ` + noun + ` ""`}
}

// parseLocale validates POSIX locale syntax: C or POSIX (case-sensitive,
// optionally carrying [.codeset][@modifier] and no territory), or
// language[_territory][.codeset][@modifier] with language 2-3 ASCII letters,
// territory 2 ASCII letters or 3 digits, and codeset/modifier segments of
// one or more ASCII letters, digits, "-" or "_".
func parseLocale(raw string) error {
	if raw == "" {
		return invalidLocaleError(raw)
	}

	if handled, ok := parseSpecialLocale(raw); handled {
		if ok {
			return nil
		}

		return invalidLocaleError(raw)
	}

	languageEnd := scanLocaleLanguage(raw)
	if languageEnd < 2 || languageEnd > 3 {
		return invalidLocaleError(raw)
	}

	territoryEnd, ok := scanLocaleTerritory(raw, languageEnd)
	if !ok {
		return invalidLocaleError(raw)
	}

	if !scanLocaleSuffix(raw[territoryEnd:]) {
		return invalidLocaleError(raw)
	}

	return nil
}

func invalidLocaleError(raw string) error {
	return rejectedError{message: fmt.Sprintf("invalid locale %q", raw)}
}

// parseSpecialLocale reports whether raw is a C or POSIX special token
// (optionally carrying [.codeset][@modifier] and no territory), and whether
// that token is valid.
func parseSpecialLocale(raw string) (bool, bool) {
	if raw == "C" || raw == "POSIX" {
		return true, true
	}

	if strings.HasPrefix(raw, "C.") || strings.HasPrefix(raw, "C@") {
		return true, scanLocaleSuffix(raw[1:])
	}

	if strings.HasPrefix(raw, "POSIX.") || strings.HasPrefix(raw, "POSIX@") {
		return true, scanLocaleSuffix(raw[len("POSIX"):])
	}

	return false, false
}

func scanLocaleLanguage(raw string) int {
	index := 0

	for index < len(raw) && isASCIILetter(raw[index]) {
		index++
	}

	return index
}

// scanLocaleTerritory consumes an optional _territory segment starting at
// index, returning the index just past it. The segment is 2 ASCII letters
// or 3 digits; a missing segment is valid and leaves index unchanged.
func scanLocaleTerritory(raw string, index int) (int, bool) {
	if index >= len(raw) || raw[index] != '_' {
		return index, true
	}

	index++

	start := index

	for index < len(raw) && raw[index] != '.' && raw[index] != '@' {
		index++
	}

	segment := raw[start:index]

	if len(segment) == 2 && isASCIILetter(segment[0]) && isASCIILetter(segment[1]) {
		return index, true
	}

	if len(segment) == 3 && isASCIIDigit(segment[0]) && isASCIIDigit(segment[1]) && isASCIIDigit(segment[2]) {
		return index, true
	}

	return index, false
}

// scanLocaleSuffix validates an optional [.codeset][@modifier] chain that
// must consume the whole suffix.
func scanLocaleSuffix(suffix string) bool {
	index := 0

	if index < len(suffix) && suffix[index] == '.' {
		var ok bool

		index, ok = scanLocaleSegment(suffix, index+1)
		if !ok {
			return false
		}
	}

	if index < len(suffix) && suffix[index] == '@' {
		var ok bool

		index, ok = scanLocaleSegment(suffix, index+1)
		if !ok {
			return false
		}
	}

	return index == len(suffix)
}

// scanLocaleSegment consumes one or more codeset/modifier characters from
// position index, stopping at a delimiter or end of input.
func scanLocaleSegment(suffix string, index int) (int, bool) {
	start := index

	for index < len(suffix) && isLocaleSegmentChar(suffix[index]) {
		index++
	}

	return index, index > start
}

func isASCIILetter(character byte) bool {
	return (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z')
}

func isASCIIDigit(character byte) bool {
	return character >= '0' && character <= '9'
}

func isLocaleSegmentChar(character byte) bool {
	return isASCIILetter(character) || isASCIIDigit(character) || character == '-' || character == '_'
}

func looksNumeric(raw string) bool {
	if raw != "" && (raw[0] == '+' || raw[0] == '-') {
		raw = raw[1:]
	}

	return raw != "" && raw[0] >= '0' && raw[0] <= '9'
}

func parseGroup(raw string) (*user.Group, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, emptyValueError("group")
	}

	group, err := lookupGroup(raw)
	if err != nil {
		_, unknown := errors.AsType[user.UnknownGroupError](err)

		return nil, accountLookupError("group", raw, unknown, err)
	}

	return group, nil
}

// parseSignal parses a signal by name (e.g. "SIGTERM", "TERM", "hup") or numeric string ("15", "0xf").
func parseSignal(raw string) (syscall.Signal, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, emptyValueError("signal")
	}

	if looksNumeric(raw) {
		value, err := intx.ParseInt(raw, 0)
		if err != nil {
			note := ""
			if intErr, ok := errors.AsType[*intx.Error](err); ok {
				note = intErr.Note()
			}

			return 0, rejectedError{message: fmt.Sprintf("invalid signal %q", raw), note: note}
		}

		if value < 1 || value > int64(signals.Max()) {
			return 0, rejectedError{
				message: fmt.Sprintf("invalid signal %q", raw),
				note:    fmt.Sprintf("must be between 1 and %d", signals.Max()),
			}
		}
	}

	sig, ok := signals.Lookup(raw)
	if !ok {
		return 0, rejectedError{message: fmt.Sprintf("unknown or invalid signal %q", raw)}
	}

	return sig, nil
}

func parseUser(raw string) (*user.User, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, emptyValueError("user")
	}

	account, err := lookupUser(raw)
	if err != nil {
		_, unknown := errors.AsType[user.UnknownUserError](err)

		return nil, accountLookupError("user", raw, unknown, err)
	}

	return account, nil
}
