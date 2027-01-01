// Package spec builds and validates command schemas from application structs.
package spec

import (
	"reflect"
	"slices"
	"strings"

	"github.com/conga-sh/conga/internal/container"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
)

const (
	// PredictorKindCustom indicates a user-registered dynamic predictor.
	PredictorKindCustom PredictorKind = iota

	// PredictorKindFile indicates built-in file completion (with optional extension filters).
	PredictorKindFile

	// PredictorKindDir indicates built-in directory completion.
	PredictorKindDir

	// PredictorKindExec indicates built-in PATH executable completion.
	PredictorKindExec

	// PredictorKindSymlink indicates built-in symlink completion.
	PredictorKindSymlink

	// PredictorKindNone indicates completion should be suppressed (no file fallback).
	PredictorKindNone

	// PredictorKindPredictable indicates a predictor supplied through
	// PredictorSpec.Build rather than named by a tag: a registered type
	// predictor, the feature map predictor, or one inferred from the field's
	// type (Predictable, TagAwarePredictable, and the filterable interfaces).
	PredictorKindPredictable
)

// Command represents the metadata and AST definition of a command node.
type Command struct {
	Name string
	// StructName names the Go struct that declares the command, for
	// schema errors that name the declaration (see NoRunnerError).
	StructName  string
	Aliases     []string
	Summary     string
	Description string
	Examples    string
	HelpFooter  string
	Deprecated  string
	Section     string
	Hidden      bool
	EnvPrefix   string
	Version     string
	// CompletionEnvPrefix is the normalized (trailing-underscore) prefix of the
	// application-prefixed completion sideband variables, for example TASK_.
	// It is populated on the root command during schema build and read by
	// completion script generation and the __complete runtime path.
	CompletionEnvPrefix string
	IsHelpCmd           bool
	IsVersionCmd        bool
	IsCompletionCmd     bool
	// IsCompletionFlag is true when a completion command was synthesized from the
	// --completion flag on a flat CLI, tailoring help screens to flag syntax.
	IsCompletionFlag bool
	// Shell holds the canonical name of a supported completion target shell for
	// IsCompletionCmd commands, populated during binding so
	// `completion <shell> --help` renders that shell's enable instructions and
	// usage lines name it. Empty for an unknown shell and on all other commands.
	Shell string
	// HelpShort and VersionShort carry the optional short runes assigned to the
	// injected built-in --help and --version flags through app.HelpShortFlag and
	// app.VersionShortFlag. They are populated on the root command during schema
	// build and read by short flag lookup (FindShortFlagInChain) and the help
	// renderer (flag rows). Zero keeps the built-in long-only.
	HelpShort    rune
	VersionShort rune
	Flags        []*Flag
	Args         []*Arg
	Subcommands  []*Command
	// Implicit marks a subcommand that may be selected without naming it.
	Implicit bool
	// IsRunnable records whether the command target implements conga.Runner.
	// The builder populates it from Options.IsRunner for user and declared
	// built-in commands; routing and completion use it as the single authority
	// for the terminal implicit-command rule. Specs built without
	// Options.IsRunner report false, so callers building specs manually must set
	// it when implicit routing matters.
	IsRunnable     bool
	DashArgs       *DashArgs
	RawArgs        *RawArgs
	ConfigFileFlag *Flag
	// ConfigSettings holds the app-level configuration resolution settings
	// (app.ConfigOptions options) injected onto the root command during build.
	// Empty on subcommands.
	ConfigSettings ConfigSettings
	Target         any
	// Handle is the engine's opaque handle to the subcommand's container value.
	// It is never inspected by this package: package conga stores the field
	// address here and re-asserts its private engine interfaces at bind time.
	// Nil when the field was not classified.
	Handle            any
	DisableCompletion bool
	DisableHelp       bool
	DisableVersion    bool
	DisableWhy        bool
	// WhyJSONEnabled reports whether the app enabled the machine-readable
	// JSON output format for the built-in --why flag via
	// app.EnableWhy(conga.WhyOptionJSON()). When false, the token parser rejects any
	// attached value on --why, help renders it as a plain toggle, and
	// completion offers no value candidates; when true, --why accepts text and
	// json and help and completion advertise both.
	WhyJSONEnabled bool
	// Feature holds the feature-gate expression declared through the feature
	// tag on a subcommand container field. Empty means the subcommand is not
	// feature-gated.
	Feature string
	// FeatureFields lists the root feature declarations reflected from the
	// conga.Features[T] container. Empty on subcommands.
	FeatureFields []*FeatureField
	// FeatureFlag is the synthesized map flag that carries feature values from
	// the command line, environment, and configuration files. Nil when no
	// Features container is declared; the flag is always installed for a
	// declared container (NoCLI only removes CLI routing).
	FeatureFlag *Flag
	// featureFieldName and featureStructName locate the root Features
	// container for field-context error wrapping. They stay unexported because
	// they are schema-build bookkeeping, not observable command metadata.
	featureFieldName  string
	featureStructName string
}

// FindFeature returns the declared feature matching name, or nil.
func (c *Command) FindFeature(name string) *FeatureField {
	for _, feature := range c.FeatureFields {
		if feature.Name == name {
			return feature
		}
	}

	return nil
}

// FeatureNames returns the normalized names of every declared feature.
func (c *Command) FeatureNames() []string {
	names := make([]string, 0, len(c.FeatureFields))
	for _, feature := range c.FeatureFields {
		names = append(names, feature.Name)
	}

	return names
}

// IsBuiltin reports whether the command is a built-in help, version, or
// completion command. It is false for a nil command.
func (c *Command) IsBuiltin() bool {
	return c != nil && (c.IsCompletionCmd || c.IsHelpCmd || c.IsVersionCmd)
}

// HasUserSubcommands returns true if this command has user-declared subcommands (excluding built-in help, version, and completion).
func (c *Command) HasUserSubcommands() bool {
	return slices.ContainsFunc(c.Subcommands, func(subcommand *Command) bool { return !subcommand.IsBuiltin() })
}

// HasCompletionCommand reports whether this command contains a completion subcommand.
func (c *Command) HasCompletionCommand() bool {
	for _, subcommand := range c.Subcommands {
		if subcommand.IsCompletionCmd || subcommand.Name == "completion" {
			return true
		}
	}

	return false
}

// VersionFlagVisible reports whether the built-in --version flag is advertised
// for this command: version information describes the whole application, so
// the root screen and root-scoped completion offer the flag only on the root
// command unless explicitly disabled. It is the single authority used by the
// help renderer and the completion engine so advertised --version visibility
// stays consistent. Advertised visibility is distinct from parser acceptance:
// the token parser also accepts --version before any subcommand is selected
// when the root version flag is enabled, unless the line ends on a built-in
// command or a declared CLI version flag on the chain shadows it.
func (c *Command) VersionFlagVisible(isRoot bool) bool {
	return isRoot && !c.DisableVersion
}

// CompletionFlagVisible reports whether the built-in --completion flag is
// offered for this command: only on the root command of a flat CLI without a
// completion subcommand. It is the single authority used by flag lookup, the
// help renderer, and the completion engine so --completion handling stays
// consistent.
func (c *Command) CompletionFlagVisible(isRoot bool) bool {
	return isRoot && !c.DisableCompletion && !c.HasUserSubcommands() && !c.HasCompletionCommand()
}

// WhyFlagVisible reports whether the built-in --why flag is offered for this
// command: like --help, the flag is available on every command, and the
// provenance report it renders describes the whole invocation. It is the
// single authority used by flag lookup, the help renderer, and the completion
// engine so --why handling stays consistent.
func (c *Command) WhyFlagVisible() bool {
	return !c.DisableWhy
}

// WhyFormats returns the output formats advertised for the built-in --why
// flag: nil when JSON output is disabled (so --why behaves as a plain toggle),
// or text and json when the app enabled app.EnableWhy(conga.WhyOptionJSON()).
// Help and completion read this list so the advertised formats stay a single
// source of truth.
func (c *Command) WhyFormats() []string {
	if c.WhyJSONEnabled {
		return []string{WhyFormatText, WhyFormatJSON}
	}

	return nil
}

// InheritBuiltinVisibilityFrom copies the app-wide built-in flag visibility
// toggles (DisableHelp, DisableVersion, DisableWhy, WhyJSONEnabled,
// DisableCompletion) from src onto a synthesized builtin subcommand. The
// toggles are decided once on the root from the app builder state and are
// propagated to user-declared subcommands by the schema builder; synthesized
// commands (help, version, completion, and the ephemeral per-shell completion
// help screens) are not built through that path, so they inherit explicitly
// here. Leaf-level visibility checks (flag lookup, help renderer, completion
// engine) then agree with the root schema options.
func (c *Command) InheritBuiltinVisibilityFrom(src *Command) {
	c.DisableHelp = src.DisableHelp
	c.DisableVersion = src.DisableVersion
	c.DisableWhy = src.DisableWhy
	c.WhyJSONEnabled = src.WhyJSONEnabled
	c.DisableCompletion = src.DisableCompletion
}

// FindSubcommand returns the subcommand matching name or alias, or nil.
func (c *Command) FindSubcommand(name string) *Command {
	for _, subcommand := range c.Subcommands {
		if subcommand.Name == name || slices.Contains(subcommand.Aliases, name) {
			return subcommand
		}
	}

	return nil
}

// ImplicitCommand returns the subcommand selected when no explicit subcommand
// claims the invocation, or nil. Schema build accepts at most one implicit
// command per command, so the first match is authoritative.
func (c *Command) ImplicitCommand() *Command {
	for _, subcommand := range c.Subcommands {
		if subcommand.Implicit {
			return subcommand
		}
	}

	return nil
}

// FindFlag returns the flag matching name or alias, or nil. NoCLI engine flags
// are included; CLI-facing callers use findCLIFlagInChain instead.
func (c *Command) FindFlag(name string) *Flag {
	for _, flagSpec := range c.Flags {
		if flagSpec.Name == name || slices.Contains(flagSpec.Aliases, name) {
			return flagSpec
		}
	}

	return nil
}

// FindShortFlag returns the flag matching short rune r, or nil. NoCLI engine
// flags are included; CLI-facing callers use findCLIShortFlag instead.
func (c *Command) FindShortFlag(r rune) *Flag {
	for _, flagSpec := range c.Flags {
		if flagSpec.Short == r {
			return flagSpec
		}
	}

	return nil
}

// Range represents parsed range bounds for numeric, length, or collection constraints.
type Range struct {
	MinStr string
	MaxStr string
	HasMin bool
	HasMax bool
	Exact  bool
	// Min and Max are the declared bounds as schema build parsed them, so the
	// binder compares values without parsing the tag again.
	Min RangeBound
	Max RangeBound
}

// HintText renders the range's inline description without brackets ("1..10",
// ">= 5", "<= 9", or the exact value). It returns "" when no bound is declared.
func (r *Range) HintText() string {
	if r == nil || (!r.Exact && !r.HasMin && !r.HasMax) {
		return ""
	}

	switch {
	case r.Exact:
		return r.MinStr
	case r.HasMin && r.HasMax:
		return r.MinStr + ".." + r.MaxStr
	case r.HasMin:
		return ">= " + r.MinStr
	default:
		return "<= " + r.MaxStr
	}
}

// PredictorKind identifies the type of completion predictor.
type PredictorKind int

// PredictorSpec represents the parsed predictor configuration on a flag,
// positional argument, or trailing-argument collector.
//
// Build supplies the predictor of a PredictorKindPredictable spec. The
// completion engine calls it only when it resolves candidates for that
// field, so runs, help, and --why never call a type's Predict.
//
// MapValue marks a map field's predictor that completes the value: one
// inferred from the map's value type, or a path predictor tag (file, dir,
// exec, symlink). Completion runs it on the text after the entry's first '='
// and offers nothing before.
type PredictorSpec struct {
	Kind     PredictorKind
	Name     string
	Patterns []string
	Build    func() predict.Predictor
	MapValue bool
}

// Field is a flag or a positional argument: a field that takes an input value.
type Field interface {
	// Common returns the part of the declaration both kinds share.
	Common() *Input
	// Label is the short name used beside other fields: "--port", "argument N".
	Label() string
	// Subject names the field after "for": "flag --port", "argument N", or "".
	Subject() string
	// TypeNoun names the type of one value.
	TypeNoun() string
}

// Input is what a flag and a positional argument have in common: the value's
// type, default, constraints, help and completion.
type Input struct {
	Name    string
	Default string
	Help    string
	// HelpVars records the help-text variables the help tag referenced; the
	// renderer suppresses the matching automatic hint for each one.
	HelpVars helpVars
	// EnumHintHidden reports whether the enumhint struct tag opted the field out
	// of the automatic [enum: ...] help hint. Declared values stay validated
	// and completed; only the help-screen listing is suppressed.
	EnumHintHidden bool
	Enum           []string
	// IntegerEnum holds the decimal form of each Enum value when the value, or a
	// slice's element, decodes as a built-in integer, so the binder compares
	// numbers: enum:"0x10" accepts 16. Nil otherwise.
	IntegerEnum []string
	Range       *Range
	Len         *Range
	Items       *Range
	// FieldTags holds the custom tag values declared on the field that were
	// registered by its domain type (see spec.TagSpecProvider). Nil when the
	// type registers no tags or the field declares none.
	FieldTags FieldTags
	Sep       string
	IsSlice   bool
	IsMap     bool
	// Bootstrap reports whether the field is bound in the bootstrap pass,
	// before configuration resolution, and exposed to the Bootstrapper typed.
	Bootstrap bool
	// Required reports whether the field was declared through a required
	// container (conga.RequiredFlag[T], conga.RequiredArg[T]).
	Required   bool
	Predictor  *PredictorSpec
	TargetType reflect.Type
	// RegisteredParser reports that the app registered a parser for the field's
	// value type: a slice's element type, a map's value type, the target type
	// otherwise. Messages use it to name the type (see FriendlyTypeName).
	RegisteredParser bool
	// Handle is the engine's opaque handle to the field's container value. It is
	// never inspected by this package: package conga stores the field address
	// here and re-asserts its private engine interfaces at bind time. Nil when
	// the field was not classified.
	Handle any
}

// Common returns the shared part itself, for code that reads a [Field].
func (i *Input) Common() *Input { return i }

// ValueType returns the type of one value: a slice's or map's element type, the
// target type otherwise, and nil without a target type.
func (i *Input) ValueType() reflect.Type {
	if i.TargetType != nil && (i.IsSlice || i.IsMap) {
		return i.TargetType.Elem()
	}

	return i.TargetType
}

// Flag represents the metadata and binder for a command-line flag.
type Flag struct {
	Input

	// StructName and FieldName name the Go struct and field that declare the
	// flag, so diagnostics can point at the declaration. For the built-in
	// version command's --json they name the VersionCommand field.
	StructName string
	FieldName  string
	Short      rune
	Aliases    []string
	EnvVars    []string
	ConfigKey  string
	// XorGroup names an optional mutually-exclusive group: at most one member
	// may be supplied. Declared through xor:"group"; rejected on required flags.
	XorGroup string
	// AndGroup names a co-occurrence group: members must be supplied together.
	AndGroup string
	// OneOfGroup names an exactly-one group: exactly one member must be
	// supplied. Declared through oneof:"group"; rejected on required flags.
	OneOfGroup  string
	Placeholder string
	Section     string
	Hidden      bool
	// Safe reports whether the resolved value may be displayed in the --why
	// provenance report. Declared via the safe struct tag; an absent tag
	// defaults to true for boolean and counter flags (their value domain can
	// never carry credential material) and false for every other flag type.
	Safe         bool
	Deprecated   string
	IsBool       bool
	IsCounter    bool
	IsNegatable  bool
	IsConfigFile bool
	// EngineOwned marks flags synthesized by the engine rather than declared
	// by user struct fields. The engine binds them by identity and they never
	// resolve into user containers. Engine-owned flags take part in ancestor
	// flag shadowing like declared flags; a NoCLI flag is the exception
	// because it never appears on the command line.
	EngineOwned bool
	// NoCLI marks an engine-synthesized flag that binds environment and
	// configuration values but is excluded from command-line routing and help.
	NoCLI bool
	// ReadsWhileParsing reports that coercing a value of the flag's value type
	// reads its input while parsing (conga.FileContent reads its file), so a
	// scalar flag of the type may not repeat on the command line, because each
	// value would be read. Schema build records the answer of Options.ReadsWhileParsing, dereferenced at
	// every level it visits. False without the hook.
	ReadsWhileParsing bool
	// KeyCanonicalizer optionally canonicalizes keys during map tier merging.
	KeyCanonicalizer func(string) string
	// Feature holds the feature-gate expression declared through the feature
	// tag on the flag's owning field. Empty means the flag is not
	// feature-gated.
	Feature string
}

// TakesValue reports whether the flag consumes a value from the command line.
// Boolean and counter flags are toggles and do not take a value.
func (f *Flag) TakesValue() bool {
	return f != nil && !f.IsBool && !f.IsCounter
}

// Label returns the flag's long spelling with its dashes.
func (f *Flag) Label() string { return "--" + f.Name }

// Subject names the flag in a message, or is "" for a flag with no
// command-line spelling.
func (f *Flag) Subject() string {
	if f.NoCLI {
		return ""
	}

	return "flag " + f.Label()
}

// TypeNoun returns the noun naming one value of the flag in messages:
// "unsigned integer" for a counter, and the value type's noun otherwise.
func (f *Flag) TypeNoun() string {
	if f.IsCounter {
		return "unsigned integer"
	}

	return f.valueNoun()
}

// Arg represents the metadata and binder for a positional argument.
type Arg struct {
	Input
}

// Label returns how messages name the argument beside a flag's "--name".
func (a *Arg) Label() string { return "argument " + a.Name }

// Subject names the argument in a message.
func (a *Arg) Subject() string { return a.Label() }

// TypeNoun returns the noun naming the argument's type in messages.
func (a *Arg) TypeNoun() string { return a.valueNoun() }

// DashArgs represents the binder for arguments explicitly passed after '--'.
type DashArgs struct {
	Name string
	// Help describes the captured arguments in the help screen's Arguments
	// section. Empty means the collector appears only in the usage line.
	Help string
	// Predictor declares the completion candidates for the captured tokens.
	// The none predictor means no candidates (the collector is opaque); schema
	// build stores it when the tag is absent, and a nil field behaves the same
	// for hand-built specs. Only the explicit predictor struct tag applies;
	// type inference never runs for a trailing collector.
	Predictor *PredictorSpec
	Bootstrap bool
	// Handle is the engine's opaque handle to the '--' trailing-arguments
	// container value. It is never inspected by this package and nil when not
	// classified.
	Handle any
}

// RawArgs represents the binder for unparsed trailing raw arguments.
type RawArgs struct {
	Name string
	// Help describes the captured arguments in the help screen's Arguments
	// section. Empty means the collector appears only in the usage line.
	Help string
	// Predictor declares the completion candidates for the captured tokens
	// once raw mode begins. The none predictor means no candidates (the
	// collector is opaque); schema build stores it when the tag is absent, and
	// a nil field behaves the same for hand-built specs. Only the explicit
	// predictor struct tag applies; type inference never runs for a trailing
	// collector.
	Predictor *PredictorSpec
	Bootstrap bool
	// Handle is the engine's opaque handle to the raw trailing-tokens
	// container value. It is never inspected by this package and nil when not
	// classified.
	Handle any
}

// ConfigSettings carries the app-level configuration-file resolution settings
// declared through the app.ConfigOptions(...) builder. They ride through schema build
// as this typed struct on the root command so resolution, validation, and
// static analysis share one source of truth. The "~"-prefixed struct tag
// namespace (~explicit, ~searchpaths, ~cascading) is a pure reservation:
// source-declared "~"-prefixed struct tags are rejected so the vocabulary
// stays engine-owned, and no diagnostic names these keys.
type ConfigSettings struct {
	// Explicit names one concrete configuration file with fatal-if-missing
	// semantics. It outranks the configuration environment variable and the
	// search tier.
	Explicit string

	// Tier lists the author-declared search paths probed in precedence order.
	// Declaring a tier replaces the built-in conventional XDG tier.
	Tier []string

	// Cascading merges every existing tier file in precedence order (lowest to
	// highest) instead of stopping at the first existing file.
	Cascading bool

	// KeyCase spells the config keys derived from flag, subcommand, and
	// feature names. Explicit config tags are used as written.
	KeyCase KeyCase
}

// Options configure schema reflection, validation, and predictors.
type Options struct {
	AllowedTags          []string
	RegisteredPredictors map[string]predict.Predictor
	TypePredictors       map[reflect.Type]predict.Predictor
	ConfigFilePatterns   []string
	// ConfigDecoders lists the raw registered configuration decoder
	// extensions (e.g. ".json", ".hcl") driving the positive decoder
	// annotation on the config-file flag's help text.
	ConfigDecoders []string
	// ClassifyContainer maps a command-struct field address to its engine
	// classification (container kind, required flag, command target). Nil
	// leaves every field unclassified, so no field is treated as a container.
	ClassifyContainer func(any) container.Classification
	// IsContainerType reports whether a type carries the container marker, its
	// own or one promoted through an embedded value or pointer, without calling
	// it. It does not say whether the type binds as a container. Nil falls back
	// to ClassifyContainer on a fresh value, which dereferences nil for a marker
	// promoted through an embedded pointer.
	IsContainerType func(reflect.Type) bool
	// IsBootstrapper reports whether a command struct implements the
	// conga.Bootstrapper lifecycle interface. The builder calls it for every
	// command during schema build and records the result in HasBootstrapper so
	// a bootstrap-tagged field is only accepted under a command (or ancestor)
	// that consumes it.
	IsBootstrapper func(any) bool
	// ReadsWhileParsing reports whether coercing a value of a type does
	// irreversible I/O (conga.FileContent reads its file). Bootstrap fields
	// are coerced twice, so schema build rejects such types, and slices or
	// maps of them, on bootstrap fields. Nil disables the check.
	ReadsWhileParsing func(reflect.Type) bool
	// IsPathType reports whether a value type is one of the root path domain
	// types (conga.File, conga.Dir, conga.FileContent). Schema build rejects
	// an enum tag on such fields, and on slices or pointers of them. The
	// filterable completion interfaces are checked without this hook. Nil
	// leaves only the filterable check.
	IsPathType func(reflect.Type) bool
	// HasBootstrapper reports whether this command or one of its ancestors
	// implements conga.Bootstrapper. It is derived from IsBootstrapper during
	// the build walk and inherited by descendant commands.
	HasBootstrapper bool
	// IsRunner reports whether a command struct implements conga.Runner. The
	// builder records the result in Command.IsRunnable so completion analysis
	// can mirror the runtime terminal implicit-command rule. Hand-built specs
	// that omit it report every command as non-runnable.
	IsRunner func(any) bool
	// ValidateCommandHooks rejects command structs that implement a lifecycle
	// hook (Runner, Validator, PreRunner, PostRunner, Finalizer, Bootstrapper)
	// on the value type rather than the pointer type, whether via a value
	// receiver, an embedded pointer, or an embedded interface. Nil skips the check.
	ValidateCommandHooks func(target any, structName string) error
	// ConfigSettings carries the app-level configuration resolution settings
	// (app.ConfigOptions options) onto the root command.
	ConfigSettings ConfigSettings
	// ValidateConfigKeys checks the config keys of the built command tree (see
	// [ValidateConfigKeyOverlaps]). Nil skips the check.
	ValidateConfigKeys func(*Command) error
	DisableHelp        bool
	DisableVersion     bool
	// HelpShort and VersionShort assign optional short runes to the injected
	// built-in --help and --version flags (app.HelpShortFlag / app.VersionShortFlag).
	// Zero keeps them long-only. A rune colliding with a user-declared short is
	// rejected during schema build.
	HelpShort    rune
	VersionShort rune
	DisableWhy   bool
	// WhyJSONEnabled advertises the machine-readable JSON output format for
	// the built-in --why flag. It only affects help and completion
	// presentation; value validation stays with the app's why resolver.
	WhyJSONEnabled bool
	// DisableCompletion excludes every completion entry point from the schema:
	// no `completion` subcommand is mounted and no `--completion` flag is
	// offered. A command struct that declares a completion command field while
	// completion is disabled is rejected with a schema error naming the fix,
	// rather than silently dropped.
	DisableCompletion bool
	// CompletionShells enumerates the shells the completion subsystem supports;
	// it is supplied by the caller only when completion is enabled.
	CompletionShells []string
	// InferPredictor returns the predictor spec inferred from a field's Go type
	// (Predictable, TagAwarePredictable, FileFilterable, DirFilterable,
	// PathFilterable) when the field declares no explicit predictor tag. It is
	// supplied by the caller only when completion is enabled; nil disables
	// type-based inference, and inferred predictors are consumed exclusively by
	// completion.
	InferPredictor func(targetType reflect.Type, tags FieldTags) *PredictorSpec
	// FeaturePredictor builds the predictor spec for the feature map flag's
	// keys from the flag's resolved name, the declared feature value domains,
	// and the per-feature help descriptions. It is supplied by the caller only
	// when completion is enabled; nil omits key completion so the predictor
	// package stays unreferenced.
	FeaturePredictor func(name string, values map[string][]string, descriptions map[string]string) *PredictorSpec
	// ValidateTextRangeBound checks a range bound against the owning field's
	// declared custom tags before the default text grammar parses it. It is
	// supplied by the caller (the root package) so tag-aware domain types can
	// enforce constraints the plain UnmarshalText call cannot see; a nil hook
	// leaves the default parser alone, and a nil return from the hook for
	// unhandled types also falls through to the default parser.
	ValidateTextRangeBound func(targetType reflect.Type, tags FieldTags, raw string) error
	// ValidateTagValue reads one tag value, such as an enum value, as an input
	// of a field of targetType with the declared custom tags, and returns the
	// parser's error. It is supplied by the caller (the root package), which
	// owns the parsers, so schema build and the binder read a value alike. A nil
	// hook skips the check.
	ValidateTagValue func(targetType reflect.Type, tags FieldTags, raw string) error
	// ValidateValueType rejects a declared flag or positional argument whose
	// value type the binder cannot decode, naming the registration that fixes
	// it. It is supplied by the caller (the root package), which owns the
	// parser registry; a nil hook skips the check. The returned error should
	// be a *SchemaError; schema build adds the struct and field context.
	ValidateValueType func(targetType reflect.Type) error
	// HasTypeParser reports whether the app registered a parser for a value
	// type. A type with a registered parser reads its enum values in that
	// parser's grammar, which may look at the machine, so schema build leaves
	// them unchecked. A nil hook reports no registered parsers.
	HasTypeParser func(targetType reflect.Type) bool
	// ProcessFeatures processes a conga.Features container field during schema build.
	ProcessFeatures func(builder any, structField reflect.StructField, fieldAddr any, classification container.Classification) error
	// ValidateFeatureReferences validates feature expressions across commands and flags.
	ValidateFeatureReferences func(root *Command) error
	// ParseFeatureTag parses, validates, and normalizes a feature struct tag.
	ParseFeatureTag func(raw string, required bool) (string, error)
	EnvPrefix       string
}

// PreferNonDeprecated returns the flags that aren't deprecated, or flags
// unchanged when all of them are. The usage line and the missing-group error
// use it to name a oneof group's members, so neither advertises a deprecated
// flag while a replacement exists.
func PreferNonDeprecated(flags []*Flag) []*Flag {
	current := slicex.Filter(flags, func(flag *Flag) bool { return flag.Deprecated == "" })

	if len(current) == 0 {
		return flags
	}

	return current
}

// FindFlagInChain searches backwards through chain for a CLI-routable flag
// matching name or alias. When none matches, it falls back to the synthetic
// built-in flag for --help, --version, --completion, or --why when the leaf
// command advertises it: --help and --why on every command unless disabled, and
// --version and --completion only on the root command. NoCLI engine flags are
// excluded.
func FindFlagInChain(chain []*Command, name string) *Flag {
	if flag := findCLIFlagInChain(chain, name); flag != nil {
		return flag
	}

	if len(chain) == 0 {
		return nil
	}

	leaf := chain[len(chain)-1]

	if name == "help" && !leaf.DisableHelp {
		return BuiltinHelpFlag
	}

	if name == "version" && leaf.VersionFlagVisible(len(chain) == 1) {
		return BuiltinVersionFlag
	}

	if name == "completion" && leaf.CompletionFlagVisible(len(chain) == 1) {
		return BuiltinCompletionFlag
	}

	if name == "why" && leaf.WhyFlagVisible() {
		return BuiltinWhyFlag
	}

	return nil
}

// FindShortFlagInChain searches backwards through chain for a CLI-routable flag
// matching short rune r. When none matches, it falls back to the synthetic
// built-in --help or --version flag when r is the rune assigned to it through
// app.HelpShortFlag/app.VersionShortFlag and the leaf command advertises it: --help
// on every command unless disabled, and --version only on the root command
// unless disabled. A declared CLI flag with the corresponding long name
// shadows the built-in. NoCLI engine flags are excluded.
func FindShortFlagInChain(chain []*Command, r rune) *Flag {
	if flag := findCLIShortFlagInChain(chain, r); flag != nil {
		return flag
	}

	if len(chain) == 0 || r == 0 {
		return nil
	}

	root := chain[0]
	leaf := chain[len(chain)-1]

	if r == root.HelpShort && !leaf.DisableHelp && findCLIFlagInChain(chain, "help") == nil {
		return BuiltinHelpFlag
	}

	if r == root.VersionShort && leaf.VersionFlagVisible(len(chain) == 1) && findCLIFlagInChain(chain, "version") == nil {
		return BuiltinVersionFlag
	}

	return nil
}

// CanNegate reports whether flagSpec may be re-bound by a `no-`-prefixed
// token: only boolean negatable flags qualify. Every `no-` retry path (the token
// parser, implicit-depth scanning, and the "did you mean" candidates) funnels
// through this guard so a `no-` token can never consume an unrelated flag.
func CanNegate(flagSpec *Flag) bool {
	return flagSpec != nil && flagSpec.IsBool && flagSpec.IsNegatable
}

// ResolveNegatedFlag resolves the positive flag behind a `no-`-prefixed long
// flag name through lookup, enforcing the CanNegate guard: a no- token may only
// re-bind a boolean negatable flag.
func ResolveNegatedFlag(name string, lookup func(string) *Flag) *Flag {
	positiveName, cut := strings.CutPrefix(name, "no-")
	if !cut {
		return nil
	}

	flagSpec := lookup(positiveName)
	if !CanNegate(flagSpec) {
		return nil
	}

	return flagSpec
}

// findCLIShortFlag returns the CLI-routable flag matching short rune r, or nil.
// NoCLI engine flags are never CLI-routable and are excluded.
func (c *Command) findCLIShortFlag(r rune) *Flag {
	if r == 0 {
		return nil
	}

	for _, flagSpec := range c.Flags {
		if flagSpec.NoCLI {
			continue
		}

		if flagSpec.Short == r {
			return flagSpec
		}
	}

	return nil
}

func (i *Input) valueNoun() string {
	return FriendlyTypeName(i.ValueType(), i.RegisteredParser)
}

// findCLIFlagInChain searches backwards through chain for a CLI-routable flag
// matching name or alias. NoCLI engine flags can never be supplied on the
// command line, so they never participate in CLI routing or completion.
func findCLIFlagInChain(chain []*Command, name string) *Flag {
	for _, cmd := range slices.Backward(chain) {
		for _, flagSpec := range cmd.Flags {
			if flagSpec.NoCLI {
				continue
			}

			if flagSpec.Name == name || slices.Contains(flagSpec.Aliases, name) {
				return flagSpec
			}
		}
	}

	return nil
}

// findCLIShortFlagInChain searches backwards through chain for a CLI-routable
// flag matching shorthand r.
func findCLIShortFlagInChain(chain []*Command, r rune) *Flag {
	for _, cmd := range slices.Backward(chain) {
		if flagSpec := cmd.findCLIShortFlag(r); flagSpec != nil {
			return flagSpec
		}
	}

	return nil
}
