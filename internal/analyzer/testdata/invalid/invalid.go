// Package invalid contains CONGA command definitions that violate conga-lint
// contracts; each expected diagnostic is asserted inline below.
package invalid

import (
	"context"
	"net"

	"github.com/conga-sh/conga"
)

// MissingRunner is a leaf command without a Run method.
type MissingRunner struct { // want `^struct MissingRunner: runner not implemented$`
	Verbose conga.OptionalFlag[bool] `name:"verbose" help:"Verbose output"`
}

var _ = conga.New[MissingRunner]()

// WrongSignature declares Run with a mismatched signature.
type WrongSignature struct { // want `^struct WrongSignature: runner not implemented$`
	Count conga.OptionalFlag[int] `name:"count" help:"Count"`
}

// Run has the wrong parameter list; conga.Runner requires a *conga.Session.
func (w *WrongSignature) Run(ctx context.Context) error {
	return nil
}

var _ = conga.New[WrongSignature]()

// RequiredTagApp uses the unsupported required tag.
type RequiredTagApp struct { // want `^struct RequiredTagApp: runner not implemented$`
	APIKey conga.RequiredFlag[string] `name:"api-key" required:"true" help:"API key"` // want `^struct RequiredTagApp field APIKey: tag "required" is not supported$`
}

var _ = conga.New[RequiredTagApp]()

// CounterDefaultApp declares the unsupported default tag on a counter flag.
type CounterDefaultApp struct { // want `^struct CounterDefaultApp: runner not implemented$`
	Verbose conga.Counter `name:"verbose" default:"2" help:"Verbose output"` // want `^struct CounterDefaultApp field Verbose: tag "default" is not supported on counter flags$`
}

var _ = conga.New[CounterDefaultApp]()

// OneOfRequiredApp declares an exactly-one group on a required flag.
type OneOfRequiredApp struct { // want `^struct OneOfRequiredApp: runner not implemented$`
	Format conga.RequiredFlag[string] `name:"format" oneof:"format" help:"Format"` // want `^struct OneOfRequiredApp field Format: tag "oneof" cannot be used on required flags$`
}

var _ = conga.New[OneOfRequiredApp]()

// XorRequiredApp declares a mutually-exclusive group on a required flag.
type XorRequiredApp struct { // want `^struct XorRequiredApp: runner not implemented$`
	Format conga.RequiredFlag[string] `name:"format" xor:"format" help:"Format"` // want `^struct XorRequiredApp field Format: tag "xor" cannot be used on required flags$`
}

var _ = conga.New[XorRequiredApp]()

// DefaultRequiredApp declares a default on a required flag.
type DefaultRequiredApp struct { // want `^struct DefaultRequiredApp: runner not implemented$`
	APIKey conga.RequiredFlag[string] `name:"api-key" default:"secret" help:"API key"` // want `^struct DefaultRequiredApp field APIKey: tag "default" cannot be used on required flags$`
}

var _ = conga.New[DefaultRequiredApp]()

// DeprecatedRequiredApp declares a deprecated tag on a required flag.
type DeprecatedRequiredApp struct { // want `^struct DeprecatedRequiredApp: runner not implemented$`
	Token conga.RequiredFlag[string] `name:"token" deprecated:"use --new-token" help:"Token"` // want `^struct DeprecatedRequiredApp field Token: tag "deprecated" cannot be used on required flags$`
}

var _ = conga.New[DeprecatedRequiredApp]()

// DefaultOneOfApp declares a default on a single-member oneof group. The
// default is rejected, and the group's census diagnostic must stay suppressed:
// the runtime aborts before the group census runs.
type DefaultOneOfApp struct { // want `^struct DefaultOneOfApp: runner not implemented$`
	JSON conga.OptionalFlag[bool] `name:"json" oneof:"format" default:"true" help:"JSON"` // want `^struct DefaultOneOfApp field JSON: tag "default" cannot be used on oneof flags$`
}

var _ = conga.New[DefaultOneOfApp]()

// EmptyOneOfApp declares a oneof group with an empty name.
type EmptyOneOfApp struct { // want `^struct EmptyOneOfApp: runner not implemented$`
	JSON conga.OptionalFlag[bool] `name:"json" oneof:"" help:"JSON"` // want `^struct EmptyOneOfApp field JSON: tag "oneof" cannot be empty$`
}

var _ = conga.New[EmptyOneOfApp]()

// WhitespaceOneOfApp declares a oneof group with surrounding whitespace.
type WhitespaceOneOfApp struct { // want `^struct WhitespaceOneOfApp: runner not implemented$`
	JSON conga.OptionalFlag[bool] `name:"json" oneof:" format" help:"JSON"` // want `^struct WhitespaceOneOfApp field JSON: tag "oneof" cannot have leading or trailing whitespace$`
}

var _ = conga.New[WhitespaceOneOfApp]()

// OneOfAndOverlapApp declares two members of the same oneof group that also
// share an and group, so neither member can ever be supplied.
type OneOfAndOverlapApp struct { // want `^struct OneOfAndOverlapApp: runner not implemented$`
	JSON conga.OptionalFlag[bool] `name:"json" oneof:"format" and:"auth" help:"JSON"`
	YAML conga.OptionalFlag[bool] `name:"yaml" oneof:"format" and:"auth" help:"YAML"` // want `^struct OneOfAndOverlapApp field YAML: flags --json and --yaml belong to oneof group "format" and share "and" group "auth"$`
}

var _ = conga.New[OneOfAndOverlapApp]()

// SingleOneOfApp declares a one-member oneof on an optional flag, which
// duplicates RequiredFlag.
type SingleOneOfApp struct {
	Format conga.OptionalFlag[string] `name:"format" oneof:"format" help:"Format"` // want `^struct SingleOneOfApp field Format: oneof group "format" has only one member \(--format\)$`
}

// Run executes the leaf.
func (s *SingleOneOfApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[SingleOneOfApp]()

// SingleXorApp declares a one-member xor group, which is a no-op.
type SingleXorApp struct {
	Format conga.OptionalFlag[string] `name:"format" xor:"format" help:"Format"` // want `^struct SingleXorApp field Format: xor group "format" has only one member \(--format\)$`
}

// Run executes the leaf.
func (s *SingleXorApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[SingleXorApp]()

// SingleAndApp declares a one-member and group, which is a no-op.
type SingleAndApp struct {
	Format conga.OptionalFlag[string] `name:"format" and:"format" help:"Format"` // want `^struct SingleAndApp field Format: and group "format" has only one member \(--format\)$`
}

// Run executes the leaf.
func (s *SingleAndApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[SingleAndApp]()

// SplitOneOfSuggestionApp has a one-member typo group next to a populated
// group, so the diagnostic can suggest the populated spelling.
type SplitOneOfSuggestionApp struct {
	JSON conga.OptionalFlag[bool] `name:"json" oneof:"format" help:"JSON"`
	YAML conga.OptionalFlag[bool] `name:"yaml" oneof:"format" help:"YAML"`
	Text conga.OptionalFlag[bool] `name:"text" oneof:"fromat" help:"Text"` // want `^struct SplitOneOfSuggestionApp field Text: oneof group "fromat" has only one member \(--text\)$`
}

// Run executes the leaf.
func (s *SplitOneOfSuggestionApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[SplitOneOfSuggestionApp]()

// XorAndOverlapApp declares two members of the same xor group that also share
// an and group, so neither member can ever be supplied.
type XorAndOverlapApp struct {
	JSON conga.OptionalFlag[bool] `name:"json" xor:"format" and:"auth" help:"JSON"`
	YAML conga.OptionalFlag[bool] `name:"yaml" xor:"format" and:"auth" help:"YAML"` // want `^struct XorAndOverlapApp field YAML: flags --json and --yaml belong to xor group "format" and share "and" group "auth"$`
}

// Run executes the leaf.
func (x *XorAndOverlapApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[XorAndOverlapApp]()

// OneOfXorAndOverlapApp declares two flags sharing a oneof group, an xor group,
// and an and group. Both pairs are unsatisfiable, so both overlap diagnostics
// are reported (the runtime returns the oneof error first).
type OneOfXorAndOverlapApp struct {
	JSON conga.OptionalFlag[bool] `name:"json" oneof:"format" xor:"source" and:"auth" help:"JSON"`
	YAML conga.OptionalFlag[bool] `name:"yaml" oneof:"format" xor:"source" and:"auth" help:"YAML"` // want `^struct OneOfXorAndOverlapApp field YAML: flags --json and --yaml belong to oneof group "format" and share "and" group "auth"$` `^struct OneOfXorAndOverlapApp field YAML: flags --json and --yaml belong to xor group "source" and share "and" group "auth"$`
}

// Run executes the leaf.
func (o *OneOfXorAndOverlapApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[OneOfXorAndOverlapApp]()

// CounterDefaultXorApp puts a default on a counter that also declares a
// one-member xor group. The runtime rejects the default before the group
// census runs, so only the default diagnostic may be reported.
type CounterDefaultXorApp struct {
	Count conga.Counter `name:"count" default:"1" xor:"solo" help:"Count"` // want `^struct CounterDefaultXorApp field Count: tag "default" is not supported on counter flags$`
}

// Run executes the leaf.
func (c *CounterDefaultXorApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[CounterDefaultXorApp]()

// RejectedGroupMemberApp has a second member whose empty xor tag fails tag
// validation before the census registers it. The remaining member's group must
// not be reported as single-member.
type RejectedGroupMemberApp struct {
	First  conga.OptionalFlag[bool] `name:"first"  help:"First"  xor:"choice"`
	Second conga.OptionalFlag[bool] `name:"second" help:"Second" xor:""` // want `^struct RejectedGroupMemberApp field Second: tag "xor" cannot be empty$`
}

// Run executes the leaf.
func (r *RejectedGroupMemberApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[RejectedGroupMemberApp]()

// PlainTaggedApp puts a CONGA tag on a plain non-container field, which schema
// building never reads.
type PlainTaggedApp struct {
	Extra PlainExtra `name:"extra"` // want `^struct PlainTaggedApp field Extra: tag "name" is not valid on a plain field$`
}

// PlainExtra is a plain helper struct, not a schema container.
type PlainExtra struct {
	Value string
}

// Run executes the leaf.
func (p *PlainTaggedApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[PlainTaggedApp]()

// PlainRequiredApp tags a plain field with required, which schema building
// never reads.
type PlainRequiredApp struct {
	Host string `required:"true"` // want `^struct PlainRequiredApp field Host: tag "required" is not supported$`
}

// Run executes the leaf.
func (p *PlainRequiredApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[PlainRequiredApp]()

// PlainReservedApp uses the reserved ~ namespace on a plain field.
type PlainReservedApp struct {
	Extra PlainExtra `~explicit:"/etc/app.yaml"` // want `^struct PlainReservedApp field Extra: struct tag "~explicit" is reserved for CONGA's app-level configuration settings$`
}

// Run executes the leaf.
func (p *PlainReservedApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[PlainReservedApp]()

// PointerFlagApp declares a pointer-to-container field, which the runtime
// rejects before it reads the field's tags.
type PointerFlagApp struct {
	Flag *conga.OptionalFlag[string] `name:"flag" help:"Flag"` // want `^struct PointerFlagApp field Flag: container field must not be a pointer$`
}

// Run executes the leaf.
func (p *PointerFlagApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[PointerFlagApp]()

// PlainDomainTagApp puts a domain-type tag on a plain conga.File field, which
// schema building never reads as a flag.
type PlainDomainTagApp struct {
	Log conga.File `existing:"true"` // want `^struct PlainDomainTagApp field Log: tag "existing" is not valid on a plain field$`
}

// Run executes the leaf.
func (p *PlainDomainTagApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[PlainDomainTagApp]()

// HelpChild is a leaf subcommand.
type HelpChild struct {
	Leaf conga.OptionalFlag[bool] `name:"leaf" help:"Leaf flag"`
}

// Run executes the child.
func (h *HelpChild) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

// HelpParent declares the unsupported help tag on a subcommand field. It is
// a branch, so it needs no Run method even though the field is rejected.
type HelpParent struct {
	Child conga.Command[HelpChild] `help:"Child command"` // want `^struct HelpParent field Child: tag "help" is not supported on Command\[T\]$`
}

var _ = conga.New[HelpParent]()

// StrictApp misspells a tag key.
type StrictApp struct { // want `^struct StrictApp: runner not implemented$`
	Verbose conga.OptionalFlag[bool] `name:"verbose" verbos:"true" help:"Verbose output"` // want `^struct StrictApp field Verbose: unknown struct tag "verbos"$`
}

var _ = conga.New[StrictApp]()

// AllowedTagApp permits its foreign tag via app.AllowTags.
type AllowedTagApp struct { // want `^struct AllowedTagApp: runner not implemented$`
	Verbose conga.OptionalFlag[bool] `name:"verbose" externaltag:"x" help:"Verbose output"`
}

var _ = conga.New[AllowedTagApp]().AllowTags("externaltag")

// PackageAllowListApp uses the foreign tag another anchor registers via
// app.AllowTags; the analyzer's allow-list is package-wide, so it stays quiet
// for every anchor (it may only miss diagnostics, never invent them).
type PackageAllowListApp struct { // want `^struct PackageAllowListApp: runner not implemented$`
	Verbose conga.OptionalFlag[bool] `name:"verbose" externaltag:"x" help:"Verbose output"`
}

var _ = conga.New[PackageAllowListApp]()

// ShadowParent declares flags and shorts that its child shadows.
type ShadowParent struct {
	Verbose conga.OptionalFlag[bool]   `name:"verbose" short:"v" help:"Verbose output"`
	Child   conga.Command[ShadowChild] `name:"child"`
}

// ShadowChild shadows the parent flag name and short rune.
type ShadowChild struct {
	Again conga.OptionalFlag[bool] `name:"verbose" help:"Shadowed name"`         // want `^struct ShadowChild field Again: duplicate flag --verbose$`
	Twin  conga.OptionalFlag[bool] `name:"twin" short:"v" help:"Shadowed short"` // want `^struct ShadowChild field Twin: duplicate short flag -v$`
}

// Run executes the child.
func (s *ShadowChild) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[ShadowParent]()

// Deploy is a root whose command name (kebab of the struct) equals its
// subcommand's name, so a name comparison can't tell the two commands apart.
type Deploy struct {
	Verbose conga.OptionalFlag[bool] `name:"verbose" help:"Verbose output"`
	Deploy  conga.Command[DeployLeaf]
}

// DeployLeaf redeclares the root's flag: an ancestor collision, not a
// same-command duplicate.
type DeployLeaf struct {
	Verbose conga.OptionalFlag[bool] `name:"verbose" help:"Shadowed name"` // want `^struct DeployLeaf field Verbose: duplicate flag --verbose$`
}

// Run executes the leaf.
func (d *DeployLeaf) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[Deploy]()

// SiblingFlagCollisionSingleGroupApp duplicates a short rune on the same
// command. The runtime flag tracker rejects the duplicate before the group
// census runs, so the one-member xor group on First must not be reported.
type SiblingFlagCollisionSingleGroupApp struct {
	First  conga.OptionalFlag[string] `name:"first"  short:"a" xor:"solo" help:"First"`
	Second conga.OptionalFlag[string] `name:"second" short:"a" help:"Second"` // want `^struct SiblingFlagCollisionSingleGroupApp field Second: duplicate short flag -a$`
}

// Run executes the leaf.
func (s *SiblingFlagCollisionSingleGroupApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[SiblingFlagCollisionSingleGroupApp]()

// AncestorShadowKeepsCensusApp shadows an ancestor flag while the descendant
// also declares a one-member xor group. The runtime validates ancestor
// shadowing only after the descendant's census, so the census error stays
// reportable.
type AncestorShadowKeepsCensusApp struct {
	Mode  conga.OptionalFlag[string]                    `name:"mode" help:"Mode"`
	Child conga.Command[AncestorShadowKeepsCensusChild] `name:"child" summary:"Child"`
}

// AncestorShadowKeepsCensusChild shadows the parent flag and declares a
// single-member xor group.
type AncestorShadowKeepsCensusChild struct {
	Mode conga.OptionalFlag[string] `name:"mode" xor:"solo" help:"Mode"` // want `^struct AncestorShadowKeepsCensusChild field Mode: duplicate flag --mode$` `^struct AncestorShadowKeepsCensusChild field Mode: xor group "solo" has only one member \(--mode\)$`
}

// Run executes the child.
func (a *AncestorShadowKeepsCensusChild) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[AncestorShadowKeepsCensusApp]()

// PredictorTypoApp misspells a built-in predictor name.
type PredictorTypoApp struct { // want `^struct PredictorTypoApp: runner not implemented$`
	Script conga.OptionalFlag[string] `name:"script" predictor:"files" help:"Script"` // want `^struct PredictorTypoApp field Script: unknown predictor "files"$`
}

var _ = conga.New[PredictorTypoApp]()

// RangeApp applies a numeric range to a string flag.
type RangeApp struct { // want `^struct RangeApp: runner not implemented$`
	AppName conga.OptionalFlag[string] `name:"app-name" range:"1..10" help:"Application name"` // want `^struct RangeApp field AppName: range tag is not supported on type string$`
}

var _ = conga.New[RangeApp]()

// Float32RangeApp declares a bound outside the float32 range; conga-lint
// parses float32 bounds at float32 precision, as schema build does.
type Float32RangeApp struct {
	Ratio conga.OptionalFlag[float32] `name:"ratio" range:"0..1e39" help:"Ratio"` // want `^struct Float32RangeApp field Ratio: range max bound "1e39" is out of range for float32$`
}

// Run executes the float32 range fixture.
func (f *Float32RangeApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[Float32RangeApp]()

// LeadingZeroRangeApp declares integer bounds with a leading zero; conga-lint
// parses integer bounds with the runtime integer syntax, which rejects them.
type LeadingZeroRangeApp struct {
	Width conga.OptionalFlag[int]  `name:"width" range:"010..20" help:"Width"` // want `^struct LeadingZeroRangeApp field Width: range min bound "010" is not a valid int$`
	Size  conga.OptionalFlag[uint] `name:"size" range:"0x1..020" help:"Size"`  // want `^struct LeadingZeroRangeApp field Size: range max bound "020" is not a valid uint$`
}

// Run executes the leading-zero range fixture.
func (l *LeadingZeroRangeApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[LeadingZeroRangeApp]()

// ByteSizeRangeApp declares an unparseable byte-size bound; conga-lint parses
// conga.ByteSize bounds with the runtime grammar.
type ByteSizeRangeApp struct {
	Memory conga.OptionalFlag[conga.ByteSize] `name:"memory" range:"banana..1GiB" help:"Memory"` // want `^struct ByteSizeRangeApp field Memory: invalid byte size min bound "banana"$`
}

// Run executes the byte-size range fixture.
func (b *ByteSizeRangeApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[ByteSizeRangeApp]()

// ByteSizeUnitsRangeApp declares decimal range bounds on a field restricted to
// binary units; conga-lint parses bounds with the field's tags, mirroring
// runtime schema build.
type ByteSizeUnitsRangeApp struct {
	Memory conga.OptionalFlag[conga.ByteSize] `name:"memory" units:"binary" range:"1MB..10MB" help:"Memory"` // want `^struct ByteSizeUnitsRangeApp field Memory: invalid byte size min bound "1MB"$`
}

// Run executes the byte-size units-range fixture.
func (b *ByteSizeUnitsRangeApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[ByteSizeUnitsRangeApp]()

// ByteSizeUnitsTagApp declares an invalid units tag value for a ByteSize field;
// conga-lint validates the value through the real TagSpecs.
type ByteSizeUnitsTagApp struct {
	Memory conga.OptionalFlag[conga.ByteSize] `name:"memory" units:"hexadecimal" help:"Memory"` // want `^struct ByteSizeUnitsTagApp field Memory: tag "units": unknown units value "hexadecimal" \(want "binary", "decimal", or "both"\)$`
}

// Run executes the byte-size units tag fixture.
func (b *ByteSizeUnitsTagApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[ByteSizeUnitsTagApp]()

// MapRangeApp applies a range to a map, which runtime schema build rejects
// with the map constraint message and the analyzer mirrors.
type MapRangeApp struct {
	Weights conga.OptionalFlag[map[string]int] `name:"weights" range:"1..10" help:"Weights"` // want `^struct MapRangeApp field Weights: tag "range" is not supported on map types$`
}

// Run executes the map range fixture.
func (m *MapRangeApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[MapRangeApp]()

// Opaque implements encoding.TextUnmarshaler on a struct underlying kind
// without an ordered projection.
type Opaque struct{}

func (o *Opaque) UnmarshalText(text []byte) error { return nil }

// OpaqueRangeApp applies a range to a text unmarshaler without a projection.
type OpaqueRangeApp struct {
	Value conga.OptionalFlag[Opaque] `name:"value" range:"1..2" help:"Opaque"` // want `^struct OpaqueRangeApp field Value: range tag is not supported on type invalid\.Opaque$`
}

// Run executes the opaque range fixture.
func (o *OpaqueRangeApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[OpaqueRangeApp]()

// LenApp applies a negative length bound.
type LenApp struct { // want `^struct LenApp: runner not implemented$`
	Tags conga.OptionalFlag[[]string] `name:"tags" len:"-1" help:"Tags"` // want `^struct LenApp field Tags: invalid len min bound "-1"$`
}

var _ = conga.New[LenApp]()

// LeadingZeroCountApp declares len and items bounds with a leading zero;
// conga-lint parses count bounds with the runtime integer syntax.
type LeadingZeroCountApp struct {
	Name  conga.OptionalFlag[string]   `name:"name" len:"010" help:"Name"`       // want `^struct LeadingZeroCountApp field Name: invalid len min bound "010"$`
	Hosts conga.OptionalFlag[[]string] `name:"hosts" items:"1..05" help:"Hosts"` // want `^struct LeadingZeroCountApp field Hosts: invalid items max bound "05"$`
}

// Run executes the leading-zero count fixture.
func (l *LeadingZeroCountApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[LeadingZeroCountApp]()

// EmptySummaryParent declares an empty summary tag.
type EmptySummaryParent struct {
	Child conga.Command[EmptySummaryChild] `summary:""` // want `^struct EmptySummaryParent field Child: tag "summary" cannot be empty$`
}

// EmptySummaryChild is a leaf subcommand.
type EmptySummaryChild struct {
	Leaf conga.OptionalFlag[bool] `name:"leaf" help:"Leaf flag"`
}

// Run executes the child.
func (e *EmptySummaryChild) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[EmptySummaryParent]()

// MalformedTagApp declares a syntactically invalid struct tag.
type MalformedTagApp struct { // want `^struct MalformedTagApp: runner not implemented$`
	Verbose conga.OptionalFlag[bool] `name:oops` // want `^struct MalformedTagApp field Verbose: malformed struct tag "name:oops"$`
}

var _ = conga.New[MalformedTagApp]()

// BuiltinHelpTagApp uses help instead of summary on a built-in command field.
type BuiltinHelpTagApp struct { // want `^struct BuiltinHelpTagApp: runner not implemented$`
	Help conga.HelpCommand `help:"Show help"` // want `^struct BuiltinHelpTagApp field Help: tag "help" is not supported on built-in command fields$`
}

var _ = conga.New[BuiltinHelpTagApp]()

// TrailingHelpApp references help variables on trailing-argument collectors,
// which provide no values for them.
type TrailingHelpApp struct {
	Extra    conga.DashArgs `help:"Arguments after -- {{enum}}"` // want `^struct TrailingHelpApp field Extra: tag "help" references \{\{enum\}\}, but the field provides no value for that variable$`
	Leftover conga.RawArgs  `help:"Unparsed tokens {{env}}"`     // want `^struct TrailingHelpApp field Leftover: tag "help" references \{\{env\}\}, but the field provides no value for that variable$`
}

// Run executes the trailing help fixture.
func (t *TrailingHelpApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[TrailingHelpApp]()

// TrailingPredictorTypoApp misspells the predictor name on trailing-argument
// collectors.
type TrailingPredictorTypoApp struct {
	Extra    conga.DashArgs `predictor:"files"` // want `^struct TrailingPredictorTypoApp field Extra: unknown predictor "files"$`
	Leftover conga.RawArgs  `predictor:"files"` // want `^struct TrailingPredictorTypoApp field Leftover: unknown predictor "files"$`
}

// Run executes the trailing predictor fixture.
func (t *TrailingPredictorTypoApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[TrailingPredictorTypoApp]()

// RawArgsWithSubcommandApp combines a raw collector with a command branch.
type RawArgsWithSubcommandApp struct {
	Deploy conga.Command[RawArgsSubcommandLeaf] `name:"deploy"`
	Raw    conga.RawArgs                        // want `^struct RawArgsWithSubcommandApp field Raw: raw args cannot be combined with command field Deploy$`
}

var _ = conga.New[RawArgsWithSubcommandApp]()

// RawArgsSubcommandLeaf is the branch referenced by RawArgsWithSubcommandApp.
type RawArgsSubcommandLeaf struct{}

// Run executes the subcommand branch fixture.
func (r *RawArgsSubcommandLeaf) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

// RawArgsWithBuiltinHelpApp combines a raw collector with a declared built-in
// help command field; built-in commands still count as command fields.
type RawArgsWithBuiltinHelpApp struct {
	Help conga.HelpCommand
	Raw  conga.RawArgs // want `^struct RawArgsWithBuiltinHelpApp field Raw: raw args cannot be combined with command field Help$`
}

// Run executes the built-in help conflict fixture.
func (r *RawArgsWithBuiltinHelpApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[RawArgsWithBuiltinHelpApp]()

// MixedBranchApp declares positional arguments and a subcommand on the same
// command, which the branch/leaf invariant rejects.
type MixedBranchApp struct {
	RootArg conga.RequiredArg[string]       `name:"root-arg"`
	Child   conga.Command[MixedBranchChild] `name:"child"` // want `^struct MixedBranchApp field Child: positional argument RootArg cannot be combined with subcommand Child$`
}

var _ = conga.New[MixedBranchApp]()

// MixedBranchChild is the branch referenced by MixedBranchApp.
type MixedBranchChild struct{}

// Run executes the mixed-branch fixture.
func (m *MixedBranchChild) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

// RawArgsWithOptionalArgApp places an optional positional before a raw
// collector.
type RawArgsWithOptionalArgApp struct {
	Target conga.OptionalArg[string]
	Raw    conga.RawArgs // want `^struct RawArgsWithOptionalArgApp field Raw: raw args requires a deterministic positional prefix: positional argument <target> must be a required scalar$`
}

// Run executes the optional-prefix fixture.
func (r *RawArgsWithOptionalArgApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[RawArgsWithOptionalArgApp]()

// RawArgsWithSliceArgApp places a variadic positional before a raw collector.
type RawArgsWithSliceArgApp struct {
	Targets conga.RequiredArg[[]string]
	Raw     conga.RawArgs // want `^struct RawArgsWithSliceArgApp field Raw: raw args requires a deterministic positional prefix: positional argument <targets> must be a required scalar$`
}

// Run executes the slice-prefix fixture.
func (r *RawArgsWithSliceArgApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[RawArgsWithSliceArgApp]()

// RawArgsAfterTextSliceApp places a required positional of a slice-kind type
// that parses itself (net.IP) before a raw collector. net.IP is one value, so
// the prefix is deterministic and nothing is reported.
type RawArgsAfterTextSliceApp struct {
	Address conga.RequiredArg[net.IP]
	Raw     conga.RawArgs
}

// Run executes the self-parsing prefix fixture.
func (r *RawArgsAfterTextSliceApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[RawArgsAfterTextSliceApp]()

// RawArgsAfterTextSliceListApp places a list of a self-parsing slice-kind type
// before a raw collector; the list is still a collection.
type RawArgsAfterTextSliceListApp struct {
	Addresses conga.RequiredArg[[]net.IP]
	Raw       conga.RawArgs // want `^struct RawArgsAfterTextSliceListApp field Raw: raw args requires a deterministic positional prefix: positional argument <addresses> must be a required scalar$`
}

// Run executes the self-parsing list prefix fixture.
func (r *RawArgsAfterTextSliceListApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[RawArgsAfterTextSliceListApp]()

// DuplicateRawArgsApp declares two raw collectors on one command; the second
// one is rejected by the one-collector-per-kind guard.
type DuplicateRawArgsApp struct {
	First  conga.RawArgs
	Second conga.RawArgs // want `^struct DuplicateRawArgsApp field Second: duplicate RawArgs field$`
}

// Run executes the duplicate raw collector fixture.
func (d *DuplicateRawArgsApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[DuplicateRawArgsApp]()

// DuplicateDashArgsApp declares two '--' collectors on one command; the second
// one is rejected by the one-collector-per-kind guard.
type DuplicateDashArgsApp struct {
	First  conga.DashArgs
	Second conga.DashArgs // want `^struct DuplicateDashArgsApp field Second: duplicate DashArgs field$`
}

// Run executes the duplicate dash collector fixture.
func (d *DuplicateDashArgsApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[DuplicateDashArgsApp]()

// TrailingBootstrapPredictorApp declares an unusable bootstrap tag and a
// misspelled predictor on one collector; both diagnostics are genuine, and
// field validation checks bootstrap before predictor like schema build.
type TrailingBootstrapPredictorApp struct {
	Raw conga.RawArgs `bootstrap:"true" predictor:"files"` // want `^struct TrailingBootstrapPredictorApp field Raw: tag "bootstrap" requires the command or an ancestor command to implement conga\.Bootstrapper$` `^struct TrailingBootstrapPredictorApp field Raw: unknown predictor "files"$`
}

// Run executes the trailing bootstrap/predictor fixture.
func (t *TrailingBootstrapPredictorApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[TrailingBootstrapPredictorApp]()

// FlatLeaf is a leaf root command without a Run method.
type FlatLeaf struct { // want `^struct FlatLeaf: runner not implemented$`
	Verbose conga.OptionalFlag[bool] `name:"verbose" help:"Verbose output"`
}

var _ = conga.New[FlatLeaf]()

// FieldTagValueApp declares an invalid boolean value for a domain-type tag.
type FieldTagValueApp struct { // want `^struct FieldTagValueApp: runner not implemented$`
	Input conga.OptionalFlag[conga.File] `name:"input" existing:"yes" help:"Input file"` // want `^struct FieldTagValueApp field Input: tag "existing" expects "true" or "false", got "yes"$`
}

var _ = conga.New[FieldTagValueApp]()

// FieldTagConflictApp declares mutually exclusive domain-type tags.
type FieldTagConflictApp struct { // want `^struct FieldTagConflictApp: runner not implemented$`
	Stream conga.OptionalFlag[conga.File] `name:"stream" stdin:"true" stdout:"true" help:"Stream"` // want `^struct FieldTagConflictApp field Stream: tag "stdin" cannot be combined with tag "stdout"$`
}

var _ = conga.New[FieldTagConflictApp]()

// FieldTagGlobExecutableApp declares the glob tag together with the
// executable capability, a combination the File type rejects.
type FieldTagGlobExecutableApp struct { // want `^struct FieldTagGlobExecutableApp: runner not implemented$`
	Tool conga.OptionalFlag[conga.File] `name:"tool" executable:"true" glob:"*.sh" help:"Tool"` // want `^struct FieldTagGlobExecutableApp field Tool: tag "executable" cannot be combined with tag "glob"$`
}

var _ = conga.New[FieldTagGlobExecutableApp]()

// FieldTagGlobEmptyApp declares an empty glob tag value.
type FieldTagGlobEmptyApp struct { // want `^struct FieldTagGlobEmptyApp: runner not implemented$`
	Input conga.OptionalFlag[conga.File] `name:"input" glob:"" help:"Input file"` // want `^struct FieldTagGlobEmptyApp field Input: tag "glob" cannot be empty$`
}

var _ = conga.New[FieldTagGlobEmptyApp]()

// FieldTagGlobMalformedApp declares a malformed glob pattern.
type FieldTagGlobMalformedApp struct { // want `^struct FieldTagGlobMalformedApp: runner not implemented$`
	Input conga.OptionalFlag[conga.File] `name:"input" glob:"[" help:"Input file"` // want `^struct FieldTagGlobMalformedApp field Input: glob pattern "\[" is malformed: syntax error in pattern$`
}

var _ = conga.New[FieldTagGlobMalformedApp]()

// FieldTagGlobPathSeparatorApp declares a glob pattern containing a path
// separator; patterns match entry names during completion traversal.
type FieldTagGlobPathSeparatorApp struct { // want `^struct FieldTagGlobPathSeparatorApp: runner not implemented$`
	Input conga.OptionalFlag[conga.File] `name:"input" glob:"src/*.go" help:"Input file"` // want `^struct FieldTagGlobPathSeparatorApp field Input: glob pattern "src/\*\.go" must not contain path separators$`
}

var _ = conga.New[FieldTagGlobPathSeparatorApp]()

// FieldTagForeignApp uses a domain-type tag on a type that does not register it.
type FieldTagForeignApp struct { // want `^struct FieldTagForeignApp: runner not implemented$`
	Name conga.OptionalFlag[string] `name:"name" existing:"true" help:"Name"` // want `^struct FieldTagForeignApp field Name: unknown struct tag "existing"$`
}

var _ = conga.New[FieldTagForeignApp]()

// HelpVarTypoApp references an unknown help-text variable.
type HelpVarTypoApp struct { // want `^struct HelpVarTypoApp: runner not implemented$`
	Port conga.OptionalFlag[int] `name:"port" range:"1..10" help:"Port ({{rnage}})"` // want `^struct HelpVarTypoApp field Port: tag "help" references unknown variable \{\{rnage\}\}$`
}

var _ = conga.New[HelpVarTypoApp]()

// HelpVarUndeclaredApp references a help-text variable the field does not declare.
type HelpVarUndeclaredApp struct { // want `^struct HelpVarUndeclaredApp: runner not implemented$`
	Port conga.OptionalFlag[int] `name:"port" help:"Port ({{range}})"` // want `^struct HelpVarUndeclaredApp field Port: tag "help" references \{\{range\}\}, but the field provides no value for that variable$`
}

var _ = conga.New[HelpVarUndeclaredApp]()

// HelpVarEnvArgApp references {{env}} from a positional argument, which never
// binds environment variables.
type HelpVarEnvArgApp struct { // want `^struct HelpVarEnvArgApp: runner not implemented$`
	Target conga.RequiredArg[string] `name:"<target>" help:"Target ({{env}})"` // want `^struct HelpVarEnvArgApp field Target: tag "help" references \{\{env\}\}, but the field provides no value for that variable$`
}

var _ = conga.New[HelpVarEnvArgApp]()

// HelpVarEnvFlagApp references {{env}} from a flag that binds no environment
// variable: the package declares no app.EnvPrefix and no envprefix tag.
type HelpVarEnvFlagApp struct { // want `^struct HelpVarEnvFlagApp: runner not implemented$`
	Port conga.OptionalFlag[int] `name:"port" help:"Port from {{env}}"` // want `^struct HelpVarEnvFlagApp field Port: tag "help" references \{\{env\}\}, but the field provides no value for that variable$`
}

var _ = conga.New[HelpVarEnvFlagApp]()

// HelpVarEnvFeaturePrefixApp references {{env}} from a Features container whose
// only environment surface is a per-feature envprefix: the container-level
// variable substitutes only the combined-map env tag.
type HelpVarEnvFeaturePrefixApp struct { // want `^struct HelpVarEnvFeaturePrefixApp: runner not implemented$`
	Features conga.Features[helpVarFeaturePrefixSet] `envprefix:"APP_X_" help:"Gates via {{env}}"` // want `^struct HelpVarEnvFeaturePrefixApp field Features: tag "help" references \{\{env\}\}, but the Features container declares no combined-map env tag$`
}

type helpVarFeaturePrefixSet struct {
	GentleForce bool `help:"Force all"`
}

var _ = conga.New[HelpVarEnvFeaturePrefixApp]().EnableFeatures()

// EmptyConstraintApp declares a constraint tag with no value.
type EmptyConstraintApp struct { // want `^struct EmptyConstraintApp: runner not implemented$`
	Port conga.OptionalFlag[int] `name:"port" range:""` // want `^struct EmptyConstraintApp field Port: tag "range" cannot be empty$`
}

var _ = conga.New[EmptyConstraintApp]()

// InferredMissingRunner is a leaf command discovered through the inferred
// conga.New(root) call form rather than an explicit type argument.
type InferredMissingRunner struct { // want `^struct InferredMissingRunner: runner not implemented$`
	Verbose conga.OptionalFlag[bool] `name:"verbose" help:"Verbose output"`
}

var _ = conga.New(&InferredMissingRunner{}) // want `^conga\.New root instance is not referenced outside the app \(use conga\.New\[InferredMissingRunner\]\(\) to let the engine allocate the root\)$`

// InferredDedup is discovered through both anchor forms; a dedup failure would
// report the missing Runner twice.
type InferredDedup struct { // want `^struct InferredDedup: runner not implemented$`
	Verbose conga.OptionalFlag[bool] `name:"verbose" help:"Verbose output"`
}

var _ = conga.New[InferredDedup]()

var _ = conga.New(&InferredDedup{}) // want `^conga\.New root instance is not referenced outside the app \(use conga\.New\[InferredDedup\]\(\) to let the engine allocate the root\)$`

// ThrowawayRootApp is discovered through throwaway inferred anchors; the
// diagnostics flag both fresh allocations and single-use local roots, while a
// caller-owned instance read after construction stays silent.
type ThrowawayRootApp struct {
	Verbose conga.OptionalFlag[bool] `name:"verbose" help:"Verbose output"`
}

// Run executes the throwaway-root fixture.
func (t *ThrowawayRootApp) Run(ctx context.Context, session *conga.Session) error {
	kept := &ThrowawayRootApp{}
	app := conga.New(kept)
	throwaway := new(ThrowawayRootApp)
	_ = conga.New(throwaway) // want `^conga\.New root instance is not referenced outside the app \(use conga\.New\[ThrowawayRootApp\]\(\) to let the engine allocate the root\)$`
	_ = app
	_ = kept

	return nil
}

var _ = conga.New(&ThrowawayRootApp{}) // want `^conga\.New root instance is not referenced outside the app \(use conga\.New\[ThrowawayRootApp\]\(\) to let the engine allocate the root\)$`

var _ = conga.New(new(ThrowawayRootApp)) // want `^conga\.New root instance is not referenced outside the app \(use conga\.New\[ThrowawayRootApp\]\(\) to let the engine allocate the root\)$`

var _ = conga.New[ThrowawayRootApp]()

// ImplicitDuplicateApp declares two implicit commands on one command.
type ImplicitDuplicateApp struct {
	First  conga.Command[ImplicitLeaf] `implicit:"true"`
	Second conga.Command[ImplicitLeaf] `implicit:"true"` // want `^struct ImplicitDuplicateApp field Second: only one implicit command is allowed per command$`
}

// ImplicitLeaf is a runnable leaf used by the implicit-command fixtures.
type ImplicitLeaf struct{}

// Run executes the implicit fixture leaf.
func (i *ImplicitLeaf) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[ImplicitDuplicateApp]()

// ImplicitInvalidTagApp declares an invalid implicit tag value.
type ImplicitInvalidTagApp struct {
	Exec conga.Command[ImplicitLeaf] `implicit:"ture"` // want `^struct ImplicitInvalidTagApp field Exec: tag "implicit" expects "true" or "false", got "ture"$`
}

// Run executes the root command.
func (i *ImplicitInvalidTagApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[ImplicitInvalidTagApp]()

// ImplicitBuiltinApp declares implicit on a built-in command field.
type ImplicitBuiltinApp struct {
	Help conga.HelpCommand `implicit:"true"` // want `^struct ImplicitBuiltinApp field Help: tag "implicit" is invalid on help command$`
}

// Run executes the root command.
func (i *ImplicitBuiltinApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[ImplicitBuiltinApp]()

// BlankFieldEnvPrefixApp declares the removed blank-field envprefix form.
type BlankFieldEnvPrefixApp struct {
	_    struct{}                `envprefix:"APP_"` // want `^struct BlankFieldEnvPrefixApp field _: tag "envprefix" is not supported on blank \(_\) fields$`
	Port conga.OptionalFlag[int] `help:"Port"`
}

// Run executes the root command.
func (b *BlankFieldEnvPrefixApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[BlankFieldEnvPrefixApp]()

// AnonymousBranchApp's only subcommand is an anonymous struct, which the
// analyzer doesn't walk; the root is still a branch and needs no Run method.
type AnonymousBranchApp struct {
	Inline conga.Command[struct {
		Verbose conga.OptionalFlag[bool] `help:"Verbose output"`
	}]
}

var _ = conga.New[AnonymousBranchApp]()

// GenericLeaf is a generic command struct.
type GenericLeaf[T any] struct {
	Value conga.OptionalFlag[string] `help:"Value"`
}

// Run executes the generic leaf.
func (g *GenericLeaf[T]) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

// GenericBranchApp's only subcommand is an instantiated generic struct; the
// root is a branch and needs no Run method.
type GenericBranchApp struct {
	Box conga.Command[GenericLeaf[int]]
}

var _ = conga.New[GenericBranchApp]()

// DuplicateConfigFileApp declares two ConfigFile containers with different
// flag names; the second is rejected, naming the first field.
type DuplicateConfigFileApp struct {
	Primary   conga.ConfigFile `name:"config"`
	Secondary conga.ConfigFile `name:"settings"` // want `^struct DuplicateConfigFileApp field Secondary: duplicate ConfigFile field$`
}

// Run executes the duplicate ConfigFile fixture.
func (d *DuplicateConfigFileApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[DuplicateConfigFileApp]()

// StrictBoolTagApp misspells the values of the presence-or-boolean tags.
type StrictBoolTagApp struct {
	Debug conga.OptionalFlag[bool]   `help:"Debug" hidden:"yes"`        // want `^struct StrictBoolTagApp field Debug: tag "hidden" expects "true" or "false", got "yes"$`
	Color conga.OptionalFlag[bool]   `help:"Color" negatable:"ture"`    // want `^struct StrictBoolTagApp field Color: tag "negatable" expects "true" or "false", got "ture"$`
	Dir   conga.OptionalFlag[string] `bootstrap:"yes" help:"Directory"` // want `^struct StrictBoolTagApp field Dir: tag "bootstrap" expects "true" or "false", got "yes"$`
}

// Run executes the strict bool tag fixture.
func (s *StrictBoolTagApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[StrictBoolTagApp]()

// BootstrapFalseApp turns bootstrap off explicitly, so it needs no
// Bootstrapper.
type BootstrapFalseApp struct {
	Dir conga.OptionalFlag[string] `bootstrap:"false" help:"Directory"`
}

// Run executes the bootstrap-off fixture.
func (b *BootstrapFalseApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[BootstrapFalseApp]()

// BootstrapCollectorTypoApp misspells bootstrap on a dash collector.
type BootstrapCollectorTypoApp struct {
	Rest conga.DashArgs `bootstrap:"yes"` // want `^struct BootstrapCollectorTypoApp field Rest: tag "bootstrap" expects "true" or "false", got "yes"$`
}

// Run executes the dash args fixture.
func (b *BootstrapCollectorTypoApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

// Bootstrap satisfies the bootstrap requirement.
func (b *BootstrapCollectorTypoApp) Bootstrap(ctx context.Context, bootstrap *conga.Bootstrap) error {
	return nil
}

var _ = conga.New[BootstrapCollectorTypoApp]()

// BootstrapRawTypoApp misspells bootstrap on a raw collector.
type BootstrapRawTypoApp struct {
	Rest conga.RawArgs `bootstrap:"yes"` // want `^struct BootstrapRawTypoApp field Rest: tag "bootstrap" expects "true" or "false", got "yes"$`
}

// Run executes the raw args fixture.
func (b *BootstrapRawTypoApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

// Bootstrap satisfies the bootstrap requirement.
func (b *BootstrapRawTypoApp) Bootstrap(ctx context.Context, bootstrap *conga.Bootstrap) error {
	return nil
}

var _ = conga.New[BootstrapRawTypoApp]()

// HiddenOnArgApp puts a hidden typo on a positional argument, where hidden is
// not a tag: the placement is reported, not the value.
type HiddenOnArgApp struct {
	Target conga.OptionalArg[string] `hidden:"yes"` // want `^struct HiddenOnArgApp field Target: tag "hidden" is invalid on positional argument$`
}

// Run executes the misplaced hidden fixture.
func (h *HiddenOnArgApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[HiddenOnArgApp]()

// ValueReceiverLeaf implements conga.Runner with a value receiver; only the
// pointer-receiver diagnostic must fire (never "runner not implemented").
type ValueReceiverLeaf struct { // want `^struct ValueReceiverLeaf: lifecycle hook Run must use a pointer receiver$`
	LeafName conga.OptionalFlag[string] `name:"leaf-name" help:"Leaf name"`
}

// Run executes the leaf with a value receiver.
func (v ValueReceiverLeaf) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[ValueReceiverLeaf]()

// ValueReceiverValidatorApp implements Validator with a value receiver.
type ValueReceiverValidatorApp struct{} // want `^struct ValueReceiverValidatorApp: lifecycle hook Validate must use a pointer receiver$`

// Validate validates with a value receiver.
func (v ValueReceiverValidatorApp) Validate(ctx context.Context, session *conga.Session) error {
	return nil
}

// Run executes with a pointer receiver.
func (v *ValueReceiverValidatorApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[ValueReceiverValidatorApp]()

// ValueReceiverAllHooksApp implements Bootstrapper, PreRunner, PostRunner, and
// Finalizer with value receivers.
type ValueReceiverAllHooksApp struct{} // want `^struct ValueReceiverAllHooksApp: lifecycle hook Bootstrap must use a pointer receiver$` `^struct ValueReceiverAllHooksApp: lifecycle hook PreRun must use a pointer receiver$` `^struct ValueReceiverAllHooksApp: lifecycle hook PostRun must use a pointer receiver$` `^struct ValueReceiverAllHooksApp: lifecycle hook Finally must use a pointer receiver$`

// Bootstrap bootstraps with a value receiver.
func (v ValueReceiverAllHooksApp) Bootstrap(ctx context.Context, bootstrap *conga.Bootstrap) error {
	return nil
}

// PreRun initializes with a value receiver.
func (v ValueReceiverAllHooksApp) PreRun(ctx context.Context, session *conga.Session) error {
	return nil
}

// Run executes with a pointer receiver.
func (v *ValueReceiverAllHooksApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

// PostRun follows up with a value receiver.
func (v ValueReceiverAllHooksApp) PostRun(ctx context.Context, session *conga.Session) error {
	return nil
}

// Finally cleans up with a value receiver.
func (v ValueReceiverAllHooksApp) Finally(ctx context.Context, session *conga.Session, err error) error {
	return nil
}

var _ = conga.New[ValueReceiverAllHooksApp]()

// ValueMixin defines Validate with a value receiver.
type ValueMixin struct{}

// Validate validates with a value receiver.
func (v ValueMixin) Validate(ctx context.Context, session *conga.Session) error {
	return nil
}

// ValueMixinCommand embeds ValueMixin by value.
type ValueMixinCommand struct { // want `^struct ValueMixinCommand: lifecycle hook Validate must use a pointer receiver$`
	ValueMixin
}

// Run executes with a pointer receiver.
func (v *ValueMixinCommand) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[ValueMixinCommand]()

// EmbeddedPointerToValueMixinCommand embeds *ValueMixin; crossing an embedded
// pointer must report the embedded-pointer error directly rather than sending
// the author through a two-round hint.
type EmbeddedPointerToValueMixinCommand struct { // want `^struct EmbeddedPointerToValueMixinCommand: lifecycle hook Validate cannot be promoted from embedded pointer \*ValueMixin$`
	*ValueMixin
}

// Run executes with a pointer receiver.
func (v *EmbeddedPointerToValueMixinCommand) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[EmbeddedPointerToValueMixinCommand]()

// PointerHookMixin defines Run with a pointer receiver.
type PointerHookMixin struct{}

// Run executes via pointer receiver on the mixin.
func (m *PointerHookMixin) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

// EmbeddedPointerMixinLeaf embeds *PointerHookMixin; only the embedded-pointer
// diagnostic must fire (never "runner not implemented").
type EmbeddedPointerMixinLeaf struct { // want `^struct EmbeddedPointerMixinLeaf: lifecycle hook Run cannot be promoted from embedded pointer \*PointerHookMixin$`
	*PointerHookMixin
}

var _ = conga.New[EmbeddedPointerMixinLeaf]()

// EmbeddedInterfaceLeaf embeds conga.Runner; only the embedded-interface
// diagnostic must fire (never "runner not implemented").
type EmbeddedInterfaceLeaf struct { // want `^struct EmbeddedInterfaceLeaf: lifecycle hook Run cannot be promoted from embedded interface Runner$`
	conga.Runner
}

var _ = conga.New[EmbeddedInterfaceLeaf]()

// ShadowDirectValueOverPtrMixin declares a direct value-receiver Run shadowing
// an embedded *PointerHookMixin.
type ShadowDirectValueOverPtrMixin struct { // want `^struct ShadowDirectValueOverPtrMixin: lifecycle hook Run must use a pointer receiver$`
	*PointerHookMixin
}

// Run shadows the embedded pointer mixin with a value receiver.
func (s ShadowDirectValueOverPtrMixin) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[ShadowDirectValueOverPtrMixin]()

// ShadowMidPtrMixin embeds *PointerHookMixin for depth-2 shadowing checks.
type ShadowMidPtrMixin struct {
	*PointerHookMixin
}

// ValueRunMixin declares Run with a value receiver at depth 1.
type ValueRunMixin struct{}

// Run executes with a value receiver.
func (v ValueRunMixin) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

// ShadowDepth1ValOverDepth2Ptr embeds a depth-1 value mixin shadowing a
// depth-2 embedded pointer mixin.
type ShadowDepth1ValOverDepth2Ptr struct { // want `^struct ShadowDepth1ValOverDepth2Ptr: lifecycle hook Run must use a pointer receiver$`
	ShadowMidPtrMixin
	ValueRunMixin
}

var _ = conga.New[ShadowDepth1ValOverDepth2Ptr]()

// CounterEnumApp puts an enum tag on a counter flag.
type CounterEnumApp struct {
	Count conga.Counter `name:"count" enum:"1,3" help:"Count"` // want `^struct CounterEnumApp field Count: tag "enum" is not supported on counter flags$`
}

// Run executes the leaf.
func (c *CounterEnumApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[CounterEnumApp]()

// FieldTagFileContentExistingApp uses a File tag that FileContent does not register.
type FieldTagFileContentExistingApp struct { // want `^struct FieldTagFileContentExistingApp: runner not implemented$`
	Payload conga.OptionalFlag[conga.FileContent] `name:"payload" existing:"true" help:"Payload"` // want `^struct FieldTagFileContentExistingApp field Payload: unknown struct tag "existing"$`
}

var _ = conga.New[FieldTagFileContentExistingApp]()
