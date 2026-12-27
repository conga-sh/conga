package conga

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/conga-sh/conga/internal/coerce"
	"github.com/conga-sh/conga/internal/completion"
	"github.com/conga-sh/conga/internal/cond"
	"github.com/conga-sh/conga/internal/configdata"
	"github.com/conga-sh/conga/internal/intx"
	"github.com/conga-sh/conga/internal/levenshtein"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/internal/stringx"
	"github.com/conga-sh/conga/internal/tokenizer"
)

// bindingState holds the binder's working state for one run: runtime options,
// external configuration maps, and the engine-configured standard streams
// projected from the session into per-value decode contexts.
type bindingState struct {
	ConfigData *configdata.Data
	// ConfigOrigins lists the loaded configuration origins in precedence
	// order (lowest to highest). It orders the contributing files reported as
	// a merged map flag's source detail.
	ConfigOrigins []string
	// DotenvOrigins maps each environment key loaded from a .env file to its
	// source path. It attributes env-tier values to their .env file in the
	// --why report; keys absent from the map are host environment variables.
	DotenvOrigins map[string]string
	TypeParsers   coerce.Registry
	Stdin         io.Reader
	Stdout        io.Writer
	Session       *Session
	// WantMapProvenance requests per-key map provenance during tier folding.
	// It is enabled when Why is active or when feature error attribution needs
	// the contributing tier of each feature key.
	WantMapProvenance bool
	// TolerateFeatureErrors degrades feature resolution failures to the
	// canonical defaults plus valid provided keys. Builtin requests set it so
	// rendering never fails on resolution errors.
	TolerateFeatureErrors bool
	// GatesIncomplete records that the feature gates may be incomplete, because
	// configuration resolution returned an error or was skipped.
	GatesIncomplete bool
	// StdinClaim records the first value of this binding pass that reads
	// standard input, so a second one is rejected before it reads. Nil skips
	// the check (completion pruning).
	StdinClaim *stdinClaim
	// Origins records, per flag, where its value came from: the source tier,
	// the variable name or config key, the config file or document label, and
	// the .env file. Post-bind constraint validation, group validation and
	// SelfValidator checks read it to attribute value errors to their origin;
	// the container's SourceDetail stays reserved for the --why report.
	Origins map[*spec.Flag]valueOrigin
	// EnumSpellings records, per flag with an enum, the input text of its
	// winning value (one entry per slice element), so post-bind enum errors
	// quote what the user typed.
	EnumSpellings map[*spec.Flag][]string
	// EmptyRequired records the required flags whose winning value was empty
	// (raw "" for a single-value flag, or zero items for a slice flag); a nil
	// map records none. Post-bind constraint validation rejects them after
	// the field's own constraints.
	EmptyRequired map[*spec.Flag]bool
}

// recordEnumSpellings remembers the input text of a flag's winning value
// when the flag has an enum.
func (b *bindingState) recordEnumSpellings(flagSpec *spec.Flag, spellings []string) {
	if len(flagSpec.Enum) == 0 {
		return
	}

	if b.EnumSpellings == nil {
		b.EnumSpellings = make(map[*spec.Flag][]string)
	}

	b.EnumSpellings[flagSpec] = spellings
}

// recordEmptyRequired remembers a required flag whose winning value was empty,
// so post-bind validation rejects it after the field's own constraints.
func (b *bindingState) recordEmptyRequired(flagSpec *spec.Flag) {
	if b.EmptyRequired == nil {
		b.EmptyRequired = make(map[*spec.Flag]bool)
	}

	b.EmptyRequired[flagSpec] = true
}

// recordOrigin remembers where an environment- or config-sourced flag value
// came from, for attribution in post-bind validation errors. Command-line and
// default values need no entry because originOf derives them from the
// container's source without allocating.
func (b *bindingState) recordOrigin(flagSpec *spec.Flag, origin valueOrigin) {
	if origin.source != SourceEnv && origin.source != SourceConfig {
		return
	}

	if b.Origins == nil {
		b.Origins = make(map[*spec.Flag]valueOrigin)
	}

	b.Origins[flagSpec] = origin
}

// convert converts the values one tier gave a field. It returns the typed value
// and the text of each item in it: one per slice element, the last value of a
// scalar, and none for a map. Slice values are split by the field's separator
// unless they arrive separate. Stdin is claimed before anything reads it.
func (b *bindingState) convert(check valueCheck, values []string, separate bool) (any, []string, error) {
	input := check.field.Common()

	if input.IsMap {
		fold := newMapFold(check.field, b, &mapMergeResult{})
		if err := fold.values(values, check.origin); err != nil {
			return nil, nil, err
		}

		return fold.merged.Interface(), nil, nil
	}

	if input.IsSlice {
		return b.convertSlice(check, values, separate)
	}

	owner := stdinOwnerOf(check.field, check.origin)
	if err := b.StdinClaim.claim(owner, values, check.origin.source); err != nil {
		return nil, nil, err
	}

	decodeContext := b.decodeContext(input.FieldTags)

	// A repeated scalar flag is last-wins, but every occurrence is coerced in
	// order, so an invalid earlier value (a typo) is reported instead of
	// vanishing. Constraints (range, enum, Validate) apply to the winning value.
	var typedValue any

	for _, rawValue := range values {
		coerced, err := coerce.ScalarWith(rawValue, input.TargetType, b.TypeParsers, decodeContext)
		if err != nil {
			return nil, nil, check.conversion(rawValue, err)
		}

		typedValue = coerced
	}

	return typedValue, values[max(len(values)-1, 0):], nil
}

// convertSlice converts a slice field's values; see convert.
func (b *bindingState) convertSlice(check valueCheck, values []string, separate bool) (any, []string, error) {
	input := check.field.Common()
	items, joined := values, strings.Join(values, input.Sep)

	if !separate {
		var err error

		items, err = coerce.SliceItems(values, input.Sep, input.TargetType.Elem())
		if err != nil {
			return nil, nil, check.conversion(joined, err)
		}
	}

	owner := stdinOwnerOf(check.field, check.origin)
	if err := b.StdinClaim.claim(owner, items, check.origin.source); err != nil {
		return nil, nil, err
	}

	typedSlice, err := coerce.SliceElements(items, input.TargetType, b.TypeParsers, b.decodeContext(input.FieldTags))
	if err != nil {
		return nil, nil, check.conversion(joined, err)
	}

	return typedSlice, items, nil
}

// constraints collects a field's per-value constraints. spellings is the input
// text of the checked value, one entry per slice element.
func (b *bindingState) constraints(input *spec.Input, spellings []string) constraintSet {
	return constraintSet{
		enum:        input.Enum,
		parseEnum:   enumParser(input.TargetType, input.IsSlice, b.TypeParsers, input.FieldTags),
		integerEnum: input.IntegerEnum,
		spellings:   spellings,
		length:      input.Len,
		valueRange:  input.Range,
		items:       input.Items,
	}
}

// decodeContext composes the per-value context for one field's coercion: the
// field's declared tags plus the run's engine-configured standard streams.
func (b *bindingState) decodeContext(tags spec.FieldTags) coerce.DecodeContext {
	return coerce.DecodeContext{
		Tags:   tags,
		Stdin:  b.Stdin,
		Stdout: b.Stdout,
	}
}

// flagTokens carries the per-flag values, typed spellings, and count of
// positional operands parsed before the last entered command word.
type flagTokens struct {
	values          map[*spec.Flag][]string
	spellings       map[*spec.Flag]string
	leadingOperands int
}

type tokenParser struct {
	cmdChain      []*spec.Command
	leaf          *spec.Command
	flagMap       map[string]*spec.Flag
	shortMap      map[rune]*spec.Flag
	scanner       *tokenizer.Scanner
	flagValues    map[*spec.Flag][]string
	flagSpellings map[*spec.Flag]string
	posTokens     []string
	dashTokens    []string
	rawTokens     []string
}

func newTokenParser(cmdChain []*spec.Command, tokens []tokenizer.Token, index *flagIndex) *tokenParser {
	leaf := cmdChain[len(cmdChain)-1]

	if _, hasHelp := index.long["help"]; !hasHelp && !leaf.DisableHelp {
		index.long["help"] = spec.BuiltinHelpFlag
	}

	if index.long["help"] == spec.BuiltinHelpFlag {
		registerBuiltinShort(index, cmdChain[0].HelpShort, spec.BuiltinHelpFlag)
	}

	isRoot := len(cmdChain) == 1

	// The built-in --version flag only exists on the root command. Version
	// information describes the whole application, so accepting --version on
	// subcommands would diverge from every major framework (cobra, clap,
	// click, etc.) and force each help screen to repeat it. An implicitly
	// selected command is still a subcommand: once an operand or child-only
	// flag routes into it, --version is rejected like any unknown flag.
	if _, hasVersion := index.long["version"]; !hasVersion && leaf.VersionFlagVisible(isRoot) {
		index.long["version"] = spec.BuiltinVersionFlag
	}

	if index.long["version"] == spec.BuiltinVersionFlag {
		registerBuiltinShort(index, cmdChain[0].VersionShort, spec.BuiltinVersionFlag)
	}

	// The built-in --why flag is available on every command, like --help: the
	// value-provenance report it renders describes the whole invocation.
	if _, hasWhy := index.long["why"]; !hasWhy && leaf.WhyFlagVisible() {
		index.long["why"] = spec.BuiltinWhyFlag
	}

	// The built-in --completion flag only exists on the root command when no
	// completion subcommand is present on the command hierarchy and the command
	// has no user subcommands (i.e. flat CLI).
	if _, hasCompletion := index.long["completion"]; !hasCompletion && leaf.CompletionFlagVisible(isRoot) {
		index.long["completion"] = spec.BuiltinCompletionFlag
	}

	return &tokenParser{
		cmdChain:      cmdChain,
		leaf:          leaf,
		flagMap:       index.long,
		shortMap:      index.short,
		scanner:       tokenizer.NewScanner(tokens),
		flagValues:    make(map[*spec.Flag][]string),
		flagSpellings: make(map[*spec.Flag]string),
		posTokens:     make([]string, 0),
		dashTokens:    nil,
		rawTokens:     make([]string, 0),
	}
}

// recordFlagSpelling remembers the spelling the user typed for a command-line
// flag (an alias, a negation, or a short rune), so group errors name the token
// rather than the declared flag name. The last occurrence wins.
func (parser *tokenParser) recordFlagSpelling(flagSpec *spec.Flag, spelling string) {
	parser.flagSpellings[flagSpec] = spelling
}

func (parser *tokenParser) canFallbackToRaw() bool {
	return parser.leaf.RawArgs != nil && len(parser.posTokens) >= len(parser.leaf.Args)
}

func (parser *tokenParser) consumeRemainingToRaw(firstToken string) {
	parser.rawTokens = append(parser.rawTokens, firstToken)
	for parser.scanner.HasNext() {
		t, _ := parser.scanner.Next()
		parser.rawTokens = append(parser.rawTokens, t.Raw)
	}
}

func (parser *tokenParser) isShortRegistered(tok tokenizer.Token) bool {
	if len(tok.ShortRunes) == 0 {
		return false
	}

	_, exists := parser.shortMap[tok.ShortRunes[0]]

	return exists
}

func (parser *tokenParser) findFlagSuggestion(name string) (string, string) {
	const negatedPrefix = "no-"

	target := name

	isNegated := len(name) >= len(negatedPrefix) && strings.EqualFold(name[:len(negatedPrefix)], negatedPrefix)
	if isNegated {
		target = name[len(negatedPrefix):]
	}

	var candidates []string

	for flagName, flagSpec := range parser.flagMap {
		if flagSpec.Name != flagName || flagSpec.Hidden {
			continue
		}

		if !isNegated {
			candidates = append(candidates, flagName)

			continue
		}

		if spec.CanNegate(flagSpec) {
			candidates = append(candidates, flagName)
		}

		if suffix, ok := strings.CutPrefix(flagName, negatedPrefix); ok {
			candidates = append(candidates, suffix)
		}
	}

	slices.Sort(candidates)

	suggestion := levenshtein.SuggestFor(target, candidates)
	if suggestion == "" {
		return "", ""
	}

	if isNegated {
		suggestion = negatedPrefix + suggestion
	}

	// Resolve the winning candidate through lookupLongFlag so a hidden flag or
	// alias shadowing a negation never leaks a hint, and read its feature gate
	// directly from the resolved flag.
	flagSpec, resolvedNegated := parser.lookupLongFlag(suggestion)
	if flagSpec == nil || flagSpec.Hidden || (!resolvedNegated && flagSpec.Name != suggestion) {
		return "", ""
	}

	return "--" + suggestion, flagSpec.Feature
}

func (parser *tokenParser) lookupLongFlag(name string) (*spec.Flag, bool) {
	if flagSpec, ok := parser.flagMap[name]; ok {
		return flagSpec, false
	}

	if flagSpec := spec.ResolveNegatedFlag(name, func(candidate string) *spec.Flag { return parser.flagMap[candidate] }); flagSpec != nil {
		return flagSpec, true
	}

	return nil, false
}

func (parser *tokenParser) parseLongFlag(tok tokenizer.Token) error {
	name := tok.Name

	flagSpec, isNegated := parser.lookupLongFlag(name)
	if flagSpec == nil {
		if parser.canFallbackToRaw() {
			parser.consumeRemainingToRaw(tok.Raw)

			return nil
		}

		suggestion, feature := parser.findFlagSuggestion(name)

		return unknownFlagError(parser.cmdChain, "--"+truncateForDisplay(name), suggestion, feature)
	}

	parser.recordFlagSpelling(flagSpec, "--"+name)

	if flagSpec.IsCounter {
		// A counter counts occurrences and takes no value on the command line.
		if tok.HasAttachedValue {
			return flagDoesNotTakeValueError(parser.cmdChain, "--"+name)
		}

		parser.flagValues[flagSpec] = append(parser.flagValues[flagSpec], "1")

		return nil
	}

	if flagSpec == spec.BuiltinWhyFlag {
		return parser.parseWhyFlag(tok)
	}

	if flagSpec.IsBool {
		if isNegated && tok.HasAttachedValue {
			return flagDoesNotTakeValueError(parser.cmdChain, "--"+name)
		}

		if isNegated {
			parser.flagValues[flagSpec] = append(parser.flagValues[flagSpec], "false")

			return nil
		}

		if tok.HasAttachedValue {
			parser.flagValues[flagSpec] = append(parser.flagValues[flagSpec], tok.Value)

			return nil
		}

		parser.flagValues[flagSpec] = append(parser.flagValues[flagSpec], "true")

		return nil
	}

	if tok.HasAttachedValue {
		parser.flagValues[flagSpec] = append(parser.flagValues[flagSpec], tok.Value)

		return nil
	}

	if flagSpec == spec.BuiltinCompletionFlag {
		return parser.handleCompletionFlag(flagSpec)
	}

	return parser.consumeNextValue(flagSpec, "--"+name)
}

func (parser *tokenParser) parseWhyFlag(tok tokenizer.Token) error {
	if !tok.HasAttachedValue {
		parser.flagValues[spec.BuiltinWhyFlag] = append(parser.flagValues[spec.BuiltinWhyFlag], spec.WhyFormatText)

		return nil
	}

	if !parser.cmdChain[0].WhyJSONEnabled {
		return flagDoesNotTakeValueError(parser.cmdChain, "--"+tok.Name)
	}

	if tok.Value == spec.WhyFormatText || tok.Value == spec.WhyFormatJSON {
		parser.flagValues[spec.BuiltinWhyFlag] = append(parser.flagValues[spec.BuiltinWhyFlag], tok.Value)

		return nil
	}

	shown := truncateForDisplay(tok.Value)
	invalid := &inputError{
		msg:  fmt.Sprintf("invalid value %q for flag --why", shown),
		note: "accepted values: text, json",
	}

	return usageErrorFrom(parser.cmdChain, invalid).withShape(usageShapeLineOnly)
}

func (parser *tokenParser) handleCompletionFlag(flagSpec *spec.Flag) error {
	if !parser.scanner.HasNext() {
		parser.flagValues[flagSpec] = append(parser.flagValues[flagSpec], "")

		return nil
	}

	nextTok, ok := parser.scanner.Peek()
	if !ok {
		parser.flagValues[flagSpec] = append(parser.flagValues[flagSpec], "")

		return nil
	}

	if !nextTok.CanBindAsFlagValue() {
		parser.flagValues[flagSpec] = append(parser.flagValues[flagSpec], "")

		return nil
	}

	consumedTok, _ := parser.scanner.Next()
	parser.flagValues[flagSpec] = append(parser.flagValues[flagSpec], consumedTok.Raw)

	return nil
}

func (parser *tokenParser) consumeNextValue(flagSpec *spec.Flag, flagName string) error {
	// The next token is consumed only when it binds as the value, so a
	// flag-shaped token such as --help stays in the stream for the parser.
	nextTok, ok := parser.scanner.Peek()
	if !ok || !nextTok.CanBindAsFlagValue() {
		return missingFlagValueError(parser.cmdChain, flagSpec, flagName, nextTok, ok)
	}

	parser.scanner.Next()
	parser.flagValues[flagSpec] = append(parser.flagValues[flagSpec], nextTok.Raw)

	return nil
}

// parseShortFlagCluster binds a shorthand cluster classified by
// spec.WalkShorthand. Runes before an unknown rune are bound before the unknown
// flag is reported; the walk never yields a value-start step together with an
// unresolved rune.
func (parser *tokenParser) parseShortFlagCluster(tok tokenizer.Token) error {
	runes := tok.ShortRunes

	walk := spec.WalkShorthand(runes, tok.HasAttachedValue, func(r rune) (*spec.Flag, int) {
		return parser.shortMap[r], 0
	})

	for i, step := range walk.Steps {
		done, err := parser.bindClusterRune(tok, i, step.Flag)
		if err != nil || done {
			return err
		}
	}

	if walk.UnresolvedAt >= 0 {
		return parser.unknownShorthandError(tok, runes[walk.UnresolvedAt])
	}

	return nil
}

// bindClusterRune binds flagSpec, named by the cluster's rune at index. It
// reports done when the flag took the rest of the cluster, the attached value,
// or the next token as its value, which ends the walk.
func (parser *tokenParser) bindClusterRune(tok tokenizer.Token, index int, flagSpec *spec.Flag) (bool, error) {
	runes := tok.ShortRunes
	last := index == len(runes)-1

	parser.recordFlagSpelling(flagSpec, "-"+string(runes[index]))

	if flagSpec.IsCounter {
		// A counter takes no value (see the long-flag path), so a cluster
		// cannot end in one with an attached value.
		if tok.HasAttachedValue && last {
			return true, flagDoesNotTakeValueError(parser.cmdChain, "-"+string(runes[index]))
		}

		parser.flagValues[flagSpec] = append(parser.flagValues[flagSpec], "1")

		return false, nil
	}

	if flagSpec.IsBool {
		value := "true"
		if tok.HasAttachedValue && last {
			value = tok.Value
		}

		parser.flagValues[flagSpec] = append(parser.flagValues[flagSpec], value)

		return false, nil
	}

	if !last {
		value := string(runes[index+1:])
		if tok.HasAttachedValue {
			value = value + "=" + tok.Value
		}

		parser.flagValues[flagSpec] = append(parser.flagValues[flagSpec], value)

		return true, nil
	}

	if tok.HasAttachedValue {
		parser.flagValues[flagSpec] = append(parser.flagValues[flagSpec], tok.Value)

		return true, nil
	}

	return true, parser.consumeNextValue(flagSpec, "-"+string(runes[index]))
}

// unknownShorthandError reports the cluster rune r that names no flag.
func (parser *tokenParser) unknownShorthandError(tok tokenizer.Token, r rune) error {
	runes := tok.ShortRunes
	if len(runes) > 1 {
		cluster := "-" + truncateForDisplay(string(runes))

		return usageErrorf(parser.cmdChain, "unknown shorthand flag %q in %q", r, cluster)
	}

	// A single letter has no meaningful near miss, except that -h is the
	// conventional help spelling: point it at the built-in --help.
	var suggestion string
	if r == 'h' && parser.flagMap["help"] == spec.BuiltinHelpFlag {
		suggestion = "--help"
	}

	return unknownFlagError(parser.cmdChain, "-"+string(r), suggestion, "")
}

func (parser *tokenParser) parseShortFlag(tok tokenizer.Token) error {
	if tok.IsNegativeNumber() && !parser.isShortRegistered(tok) {
		if parser.canFallbackToRaw() {
			parser.consumeRemainingToRaw(tok.Raw)

			return nil
		}

		parser.posTokens = append(parser.posTokens, tok.Raw)

		return nil
	}

	runes := tok.ShortRunes
	if len(runes) > 0 {
		if _, ok := parser.shortMap[runes[0]]; !ok && parser.canFallbackToRaw() {
			parser.consumeRemainingToRaw(tok.Raw)

			return nil
		}
	}

	return parser.parseShortFlagCluster(tok)
}

func (parser *tokenParser) parsePositional(tok tokenizer.Token) {
	if parser.canFallbackToRaw() {
		parser.consumeRemainingToRaw(tok.Raw)

		return
	}

	parser.posTokens = append(parser.posTokens, tok.Raw)
}

func (parser *tokenParser) parseTerminator() {
	if parser.leaf.DashArgs != nil {
		parser.dashTokens = make([]string, 0)
		for parser.scanner.HasNext() {
			t, _ := parser.scanner.Next()
			parser.dashTokens = append(parser.dashTokens, t.Raw)
		}

		return
	}

	for parser.scanner.HasNext() {
		tok, _ := parser.scanner.Next()
		if parser.canFallbackToRaw() {
			parser.consumeRemainingToRaw(tok.Raw)

			return
		}

		parser.posTokens = append(parser.posTokens, tok.Raw)
	}
}

// flagIndex provides O(1) flag lookups for the token parser over the final
// routed chain.
type flagIndex struct {
	long  map[string]*spec.Flag
	short map[rune]*spec.Flag
}

// newParseFlagIndex builds the flag index used by the token parser. It contains
// only commands on the final routed chain, so an implicit command's flags never
// bind when an explicit sibling was selected. Subcommand routing resolves flags
// through the spec routing helpers instead (spec.RoutingFlagConsumesNext).
func newParseFlagIndex(cmdChain []*spec.Command) *flagIndex {
	index := &flagIndex{
		long:  make(map[string]*spec.Flag),
		short: make(map[rune]*spec.Flag),
	}

	for _, cmd := range cmdChain {
		index.addCommand(cmd)
	}

	return index
}

func (index *flagIndex) addCommand(cmd *spec.Command) {
	for _, flagSpec := range cmd.Flags {
		if flagSpec.NoCLI {
			continue
		}

		index.long[flagSpec.Name] = flagSpec
		for _, alias := range flagSpec.Aliases {
			index.long[alias] = flagSpec
		}

		if flagSpec.Short != 0 {
			index.short[flagSpec.Short] = flagSpec
		}
	}
}

type constraintSet struct {
	enum []string
	// parseEnum reads one enum value as an input of the field, or of its element
	// type for a slice.
	parseEnum func(raw string) (any, error)
	// integerEnum holds the decimal form of each enum value for a value the
	// binder decodes as a built-in integer, so 0x10 in the tag matches 16.
	integerEnum []string
	// spellings holds the input text of each checked value, one per slice
	// element, so an enum rejection quotes what the user typed. A value this run
	// did not bind has no entry.
	spellings  []string
	length     *spec.Range
	valueRange *spec.Range
	items      *spec.Range
}

// accepts reports whether value is in the enum. A built-in integer compares as
// a number, by matching its decimal form against the decimal form of each enum
// value. Any other value is accepted when its canonical form (see
// canonicalForm) equals that of an enum value read as the field's input. For a
// type without Canonical, it is also accepted when its text form is one of the
// enum values as written. An enum value that does not parse here is skipped,
// because a parser may depend on the machine.
func (constraints constraintSet) accepts(value any) bool {
	if len(constraints.integerEnum) > 0 {
		decimal := integerDecimal(reflect.ValueOf(value))

		return slices.Contains(constraints.integerEnum, decimal)
	}

	canonical, declared := canonicalForm(value)
	if !declared && slices.Contains(constraints.enum, canonical) {
		return true
	}

	for _, raw := range constraints.enum {
		parsed, err := constraints.parseEnum(raw)
		if err != nil {
			continue
		}

		parsedCanonical, _ := canonicalForm(parsed)
		if parsedCanonical == canonical {
			return true
		}
	}

	return false
}

// builtinRequest captures which builtin flags were requested on the command line.
type builtinRequest struct {
	hasHelp         bool
	hasVersion      bool
	hasWhy          bool
	whyValue        string
	hasCompletion   bool
	completionValue string
}

// toleratesFeatureErrors reports whether the request is a builtin rendering
// request whose output must survive feature resolution errors.
func (r builtinRequest) toleratesFeatureErrors() bool {
	return r.hasHelp || r.hasVersion || r.hasCompletion
}

// toleratesConfigErrors reports whether the request is a builtin rendering
// request whose output must survive configuration resolution errors. Unlike
// toleratesFeatureErrors it includes --why, whose report renders (and then
// returns the error) when a configuration file fails to load. It gates only
// the resolution-error early return in prepareFeatures.
func (r builtinRequest) toleratesConfigErrors() bool {
	return r.hasHelp || r.hasVersion || r.hasCompletion || r.hasWhy
}

// versionOnly reports a request that renders solely from app metadata and never
// consults features, flags, or configuration: a lone --version, or the version
// command, which prepareFeatures counts as one. Any other builtin flag (help,
// why, completion) consumes the feature/config tiers, so it is not version-only.
func (r builtinRequest) versionOnly() bool {
	return r.hasVersion && !r.hasHelp && !r.hasWhy && !r.hasCompletion
}

// stdinClaim records which value first reads standard input during
// a binding pass. Standard input can be read only once, so a second consumer
// would silently receive empty input.
type stdinClaim struct {
	owner  string
	source ValueSource
}

// claim records the values of owner that read standard input: a "-" for a
// File or FileContent declaring stdin:"true", including each item of a slice
// and each entry value of a map. The values of a slice owner are its items,
// already split, and those of a map owner are entry values. A scalar owner
// claims stdin at most once, however often it repeats "-". A repeated scalar
// keeps only its last value, so it never reads stdin twice itself, yet an
// overridden "-" still claims stdin against other owners.
// A second claim, from another flag or argument or from another item or entry,
// is a usage error when both values came from the command line; a conflicting
// environment, configuration, or default value is an input error. It is checked
// before coercion, so nothing reads stdin twice.
func (c *stdinClaim) claim(owner stdinOwner, rawValues []string, source ValueSource) error {
	if c == nil || owner.targetType == nil {
		return nil
	}

	elemType := owner.targetType
	items := rawValues

	if spec.IsCollection(owner.targetType) {
		elemType = owner.targetType.Elem()
	} else if slices.Contains(rawValues, "-") {
		items = []string{"-"}
	}

	if !readsStdin(elemType, owner.tags) {
		return nil
	}

	for _, item := range items {
		if item != "-" {
			continue
		}

		if c.owner == "" {
			c.owner = owner.name
			c.source = source

			continue
		}

		duplicateSource := stdinErrorSource(c.source, source)

		return newStdinReadTwiceError(c.owner, owner.name, duplicateSource)
	}

	return nil
}

// stdinOwner is a flag, argument, or environment variable whose values may claim
// stdin: the name a conflict reports, and the type and tags that decide which of
// its values read stdin.
type stdinOwner struct {
	name       string
	targetType reflect.Type
	tags       spec.FieldTags
}

// stdinDashReader is implemented by the domain types whose "-" value reads
// standard input on a field declaring stdin:"true" (File and FileContent). The
// binder asks each field's type through this interface instead of naming the
// types, so their methods link only into programs that declare them.
type stdinDashReader interface {
	dashReadsStdin()
}

// parseTimeReader marks domain types whose coercion does irreversible I/O
// (FileContent reads its file, or stdin, while parsing). Such a value can be
// coerced only once: a scalar flag may not repeat, and bootstrap fields, which
// are coerced in two passes, may not use the type.
type parseTimeReader interface {
	readsWhileParsing()
}

// pathValue marks the path domain types (File, Dir, FileContent). Schema build
// rejects an enum tag on them through spec.Options.IsPathType; matching the
// marker instead of the types keeps them out of programs that do not declare
// one.
type pathValue interface {
	pathValue()
}

// mapMergeResult is the outcome of folding a map flag's tiers: whether any
// tiers contributed, the merged value, the per-key source tiers recorded when
// requested, and the highest contributing tier.
type mapMergeResult struct {
	hasValues  bool
	merged     any
	provenance map[string]ValueSource
	origins    map[string]configdata.Value
	// recorded reports whether per-key provenance was recorded for this merge.
	recorded bool
	// configKey is the config tier's key for the map flag, set when the config
	// tier folds, so a failing entry can name its own config origin.
	configKey string
	// envName records the winning environment variable of the map flag's env
	// tier, so failing map entries and feature-map errors can attribute keys
	// to it.
	envName string
	// envEntryNames maps each key contributed by the per-feature environment
	// tier to the winning variable name, so feature-map errors can name the
	// offending variable. It records only when the caller requests per-key
	// provenance, matching the feature error-attribution path.
	envEntryNames map[string]string
	highestTier   ValueSource
	highestName   string
	highestConfig configdata.Value
	// highestOrigins lists the distinct configuration origins contributing to
	// the merged map, in load order, when the config tier is the highest
	// contributor. Empty for other highest tiers.
	highestOrigins []string
}

// sourceDetail renders the container-level source detail for a completed map
// merge: the contributing configuration origins when the config tier is the
// highest contributor, falling back to the highest tier's name (config key,
// environment variable, flag token, or default literal).
func (result mapMergeResult) sourceDetail() string {
	if len(result.highestOrigins) > 0 {
		return strings.Join(result.highestOrigins, ", ")
	}

	return result.highestName
}

// mapTierInput is one contributing tier of a map flag's merge: raw string
// tokens (values), the config tier's per-file or per-call layers, or the
// per-feature environment tier's pre-resolved per-key entries. entryNames
// carries the contributing variable name of each env-tier entry for feature
// error attribution; it is nil for config and raw-token tiers.
type mapTierInput struct {
	has        bool
	values     []string
	entries    map[string]configdata.Value
	layers     []map[string]configdata.Value
	entryNames map[string]string
	source     ValueSource
	name       string
	// dotenvOrigins maps an environment variable name to the .env file that
	// supplied it. It attributes env-tier map keys to their .env file in
	// --why reports and failing map-entry errors; it is set only on
	// environment tiers.
	dotenvOrigins map[string]string
}

// envOrigin returns the .env file that supplied the tier's environment
// variable, or "" for host environment variables and non-environment tiers.
func (tier mapTierInput) envOrigin() string {
	if tier.source != SourceEnv {
		return ""
	}

	return tier.dotenvOrigins[tier.name]
}

// mapProvenance records each merged key's tier and origin when the run asks
// for per-key provenance (--why, feature error attribution) or the flag's
// element type implements SelfValidator. Its zero value records nothing.
type mapProvenance struct {
	sources map[string]ValueSource
	origins map[string]configdata.Value
}

// newMapProvenance returns a recording mapProvenance when state wants map
// provenance or the flag's element type validates itself (so a failing entry
// can be attributed to its own source), and the zero value otherwise.
func newMapProvenance(state *bindingState, mapType reflect.Type) mapProvenance {
	if !state.WantMapProvenance && !elemImplementsSelfValidator(mapType.Elem()) {
		return mapProvenance{}
	}

	return mapProvenance{
		sources: make(map[string]ValueSource),
		origins: make(map[string]configdata.Value),
	}
}

// recording reports whether record stores anything, so callers can skip
// building a key they would only record.
func (provenance mapProvenance) recording() bool {
	return provenance.sources != nil
}

// record stores key's tier and origin when recording.
func (provenance mapProvenance) record(key string, source ValueSource, origin configdata.Value) {
	if !provenance.recording() {
		return
	}

	provenance.sources[key] = source
	provenance.origins[key] = origin
}

// mapFold merges a map field's tiers key by key, from the highest tier to the
// lowest and from the nearest config file or document call to the farthest. An
// entry whose key is already merged is skipped, so its value isn't converted.
type mapFold struct {
	field   spec.Field
	decoder mapEntryDecoder
	// canonicalKey spells the synthesized feature map's keys one way, nil for
	// every other map.
	canonicalKey func(string) string
	// keepSpaces keeps the spaces around a config entry's key and value, which
	// a map of plain strings stores as written.
	keepSpaces bool
	merged     reflect.Value
	kept       map[string]configdata.Value
	provenance mapProvenance
	result     *mapMergeResult
}

// newMapFold returns an empty merge for field. An engine-owned map ignores the
// app's parsers.
func newMapFold(field spec.Field, state *bindingState, result *mapMergeResult) *mapFold {
	input := field.Common()
	merged := reflect.MakeMap(input.TargetType)
	fold := &mapFold{
		field:      field,
		merged:     merged,
		kept:       make(map[string]configdata.Value),
		provenance: newMapProvenance(state, input.TargetType),
		result:     result,
		decoder: mapEntryDecoder{
			mapType:       input.TargetType,
			parsers:       state.TypeParsers,
			decodeContext: state.decodeContext(input.FieldTags),
			claim:         state.StdinClaim,
			higher:        merged,
		},
	}

	if flagSpec, ok := field.(*spec.Flag); ok && flagSpec.EngineOwned {
		fold.canonicalKey = flagSpec.KeyCanonicalizer
		fold.decoder.parsers = nil
	}

	fold.keepSpaces = coerce.IsPlainStringMap(input.TargetType, fold.decoder.parsers)

	return fold
}

// tier folds one tier: the config tier's layers, the per-feature environment
// tier's resolved entries, or any other tier's raw values.
func (fold *mapFold) tier(tier mapTierInput) error {
	if tier.source == SourceConfig {
		fold.result.configKey = tier.name

		for _, layer := range slices.Backward(tier.layers) {
			if err := fold.config(layer, tier.name); err != nil {
				return err
			}
		}

		return nil
	}

	if tier.entries != nil {
		return fold.envEntries(tier)
	}

	origin := valueOrigin{
		source: tier.source,
		name:   tier.name,
		dotenv: tier.envOrigin(),
	}

	return fold.values(tier.values, origin)
}

// values folds a tier's raw key=value tokens.
func (fold *mapFold) values(rawValues []string, origin valueOrigin) error {
	separator := fold.field.Common().Sep

	pairs, err := coerce.MapEntries(rawValues, separator)
	if err != nil {
		return &conversionError{
			field:  fold.field,
			value:  strings.Join(rawValues, separator),
			origin: origin,
			cause:  err,
		}
	}

	entries := make([]mapFoldEntry, 0, len(pairs))
	for _, pair := range pairs {
		entries = append(entries, mapFoldEntry{
			key:      pair.Key,
			value:    pair.Value,
			origin:   origin,
			recorded: configdata.Value{Origin: origin.dotenv},
		})
	}

	return fold.add(entries, origin.source, origin.name)
}

// config folds one layer of the config tier: the entries of one file or one
// ConfigDocument call, in sorted key order.
func (fold *mapFold) config(layer map[string]configdata.Value, configKey string) error {
	entries := make([]mapFoldEntry, 0, len(layer))

	for _, keyText := range slices.Sorted(maps.Keys(layer)) {
		recorded := layer[keyText]
		entry := mapFoldEntry{
			key:      keyText,
			value:    recorded.Raw,
			written:  keyText,
			origin:   configValueOrigin(configKey, recorded),
			recorded: recorded.Provenance(),
		}

		if !fold.keepSpaces {
			entry.key, entry.value = strings.TrimSpace(entry.key), strings.TrimSpace(entry.value)
		}

		entries = append(entries, entry)
	}

	return fold.add(entries, SourceConfig, configKey)
}

// envEntries folds the per-feature environment tier, whose entries each come
// from a variable of their own. The tier's name lists those variables in
// declaration order.
func (fold *mapFold) envEntries(tier mapTierInput) error {
	entries := make([]mapFoldEntry, 0, len(tier.entries))

	for key, value := range tier.entries {
		variable := tier.entryNames[key]
		entries = append(entries, mapFoldEntry{
			key:      key,
			value:    value.Raw,
			origin:   valueOrigin{source: SourceEnv, name: variable},
			recorded: configdata.Value{Origin: tier.dotenvOrigins[variable]},
		})
	}

	fold.result.envEntryNames = tier.entryNames

	return fold.add(entries, SourceEnv, tier.name)
}

// add decodes one tier's entries and merges those whose key no higher tier set.
// The first tier added is the highest, so it alone names the merge. Two spellings
// of one key in a config layer are an error. Elsewhere the later entry wins.
func (fold *mapFold) add(entries []mapFoldEntry, source ValueSource, name string) error {
	tierEntries := reflect.MakeMap(fold.merged.Type())
	spellings := make(map[string]string)

	for _, entry := range entries {
		if fold.canonicalKey != nil {
			entry.key = fold.canonicalKey(entry.key)
		}

		fold.decoder.owner = stdinOwnerOf(fold.field, entry.origin)
		fold.decoder.source = source

		key, value, err := fold.decoder.decode(entry.key, entry.value)
		if err != nil {
			return mapDecodeError(&conversionError{
				field:  fold.field,
				value:  entry.key + "=" + entry.value,
				origin: entry.origin,
				cause:  err,
			})
		}

		if !value.IsValid() {
			continue
		}

		if source == SourceConfig {
			if first, exists := spellings[key.String()]; exists {
				return &inputError{
					field:  fold.field,
					origin: entry.origin,
					msg:    fmt.Sprintf("duplicate key %q", entry.written),
					note:   fmt.Sprintf("%q is the same key", first),
				}
			}

			spellings[key.String()] = entry.written
			fold.kept[entry.written] = entry.recorded
		}

		tierEntries.SetMapIndex(key, value)

		if fold.provenance.recording() {
			fold.provenance.record(stringx.Stringify(key.Interface()), source, entry.recorded)
		}
	}

	for iter := tierEntries.MapRange(); iter.Next(); {
		fold.merged.SetMapIndex(iter.Key(), iter.Value())
	}

	if !fold.result.hasValues {
		fold.result.hasValues = true
		fold.result.highestTier = source
		fold.result.highestName = name
	}

	return nil
}

// mapFoldEntry is one entry of a tier: its text, the origin a failure names and
// the origin its key records.
type mapFoldEntry struct {
	key, value string
	// written is a config entry's key as the file or document spells it.
	written  string
	origin   valueOrigin
	recorded configdata.Value
}

// mapEntryDecoder decodes one key=value entry of a map into the map's key and
// value types, with the app's parsers (none for the feature map) and the owning
// field's decode context.
type mapEntryDecoder struct {
	mapType       reflect.Type
	parsers       coerce.Registry
	decodeContext coerce.DecodeContext
	// higher is the map merged from higher tiers and nearer config files or
	// document calls.
	higher reflect.Value
	// Each entry value that reads stdin is claimed through claim, under owner
	// and source.
	claim  *stdinClaim
	owner  stdinOwner
	source ValueSource
}

// decode converts keyText and valueText, wrapping a failure in mapEntryError
// so the message names the key. An invalid value with a nil error means higher
// already holds the key, so the entry is replaced and its value isn't converted.
// A second stdin claim is returned as is, before the value is converted.
func (decoder *mapEntryDecoder) decode(keyText, valueText string) (reflect.Value, reflect.Value, error) {
	key, err := decoder.scalar(keyText, decoder.mapType.Key())
	if err != nil {
		entryErr := &mapEntryError{
			key:   keyText,
			kind:  mapEntryErrorKey,
			cause: err,
		}

		return reflect.Value{}, reflect.Value{}, entryErr
	}

	if decoder.higher.MapIndex(key).IsValid() {
		return key, reflect.Value{}, nil
	}

	if err := decoder.claim.claim(decoder.owner, []string{valueText}, decoder.source); err != nil {
		return reflect.Value{}, reflect.Value{}, err
	}

	value, err := decoder.scalar(valueText, decoder.mapType.Elem())
	if err != nil {
		entryErr := &mapEntryError{
			key:   keyText,
			kind:  mapEntryErrorValue,
			cause: err,
		}

		return reflect.Value{}, reflect.Value{}, entryErr
	}

	return key, value, nil
}

// scalar decodes text into targetType; a nil result (a parser returning a nil
// pointer) becomes targetType's zero value so SetMapIndex stores the key.
func (decoder *mapEntryDecoder) scalar(text string, targetType reflect.Type) (reflect.Value, error) {
	decoded, err := coerce.ScalarWith(text, targetType, decoder.parsers, decoder.decodeContext)
	if err != nil {
		return reflect.Value{}, err
	}

	value := reflect.ValueOf(decoded)
	if !value.IsValid() {
		return reflect.Zero(targetType), nil
	}

	return value, nil
}

// orderedFlagGroups holds flags grouped by group name while preserving the
// first-declaration order of the group names. Group validation is
// command-scoped, and declaration order keeps multi-group failures
// deterministic.
type orderedFlagGroups struct {
	members map[string][]*spec.Flag
	order   []string
}

// positionalRoute is the outcome of routing one operand-shaped token.
type positionalRoute struct {
	command *spec.Command
	chain   []*spec.Command
	// reprocess reports the token must be reprocessed at the new current
	// level after entering an implicit child. Every other path is finished
	// with the token: it named a command, or the parser owns it.
	reprocess bool
	// helpRequested reports routing must stop so the help command can render.
	helpRequested bool
}

// flagGroupNaming names supplied group members in group errors.
type flagGroupNaming struct {
	// spellings holds the token typed for each command-line flag.
	spellings map[*spec.Flag]string
	// origins holds where each flag's value came from (see
	// [bindingState.Origins]).
	origins map[*spec.Flag]valueOrigin
}

// name returns a supplied member's name: a command-line member by the token the
// user typed, any other by its declared name.
func (naming flagGroupNaming) name(flagSpec *spec.Flag) string {
	target := flagStateOf(flagSpec.Handle)

	if target.Source() == SourceCLI {
		if spelling := naming.spellings[flagSpec]; spelling != "" {
			return spelling
		}
	}

	return "--" + flagSpec.Name
}

// origin returns the "from:" text of a supplied member: its name and where its
// value came from, or "" for a command-line member.
func (naming flagGroupNaming) origin(flagSpec *spec.Flag) string {
	target := flagStateOf(flagSpec.Handle)

	described := originOf(naming.origins, flagSpec, target.Source()).describe()
	if described == "" {
		return ""
	}

	return "--" + flagSpec.Name + ": " + described
}

// flagInput is the winning tier's contribution to a scalar, slice, or counter
// flag: its raw values, their origin, and the detail recorded on the container
// (the origin file for configuration values, otherwise the origin's name).
// separate marks values that are already the items of a slice, as a config list
// is, so they are kept whole, without a sep split or a trim.
type flagInput struct {
	values   []string
	origin   valueOrigin
	detail   string
	separate bool
}

// flagBinding is one flag being bound: the command that declares it, the chain
// its diagnostics name, the command line's flag values, and the run's binding
// state.
type flagBinding struct {
	cmd       *spec.Command
	cmdChain  []*spec.Command
	flagSpec  *spec.Flag
	cliValues map[*spec.Flag][]string
	state     *bindingState
}

// mapTiers looks up a map flag's tiers in ascending precedence: default,
// config, per-feature environment (featureEnv, nil for ordinary map flags),
// combined environment, then CLI. It also returns the combined environment
// variable's name.
func (binding flagBinding) mapTiers(featureEnv *mapTierInput) ([]mapTierInput, string) {
	flagSpec := binding.flagSpec
	configLayers, configKey, hasConfig := lookupConfigMap(flagSpec, binding.cmd, binding.cmdChain, binding.state)
	envValue, envName, hasEnv := lookupEnv(flagSpec)
	cliValues := binding.cliValues[flagSpec]

	tiers := make([]mapTierInput, 0, 5)
	tiers = append(tiers,
		mapTierInput{
			has:    flagSpec.Default != "",
			values: []string{flagSpec.Default},
			source: SourceDefault,
			name:   flagSpec.Default,
		},
		mapTierInput{
			has:    hasConfig,
			layers: configLayers,
			source: SourceConfig,
			name:   configKey,
		},
	)

	if featureEnv != nil {
		tiers = append(tiers, *featureEnv)
	}

	tiers = append(tiers,
		mapTierInput{
			has:    hasEnv,
			values: []string{envValue},
			source: SourceEnv,
			name:   envName,
		},
		mapTierInput{
			has:    len(cliValues) > 0,
			values: cliValues,
			source: SourceCLI,
			name:   "--" + flagSpec.Name,
		},
	)

	return tiers, envName
}

// valueCheck applies the per-value constraints of one flag or argument from
// origin. A check on a value merged from several tiers (a map's item count)
// gives its origin no name, so the message names no variable or key.
type valueCheck struct {
	field  spec.Field
	origin valueOrigin
}

// enumValue checks value against the enum and quotes a rejected value as the
// user typed it, listing the accepted values as the tag spells them. index
// selects the value's recorded spelling. An empty enum accepts everything.
func (check valueCheck) enumValue(constraints constraintSet, value any, index int) error {
	if len(constraints.enum) == 0 || constraints.accepts(value) {
		return nil
	}

	// A value this run did not bind, such as one left in a reused root struct,
	// has no recorded text.
	text := stringx.Stringify(value)
	if index < len(constraints.spellings) {
		text = constraints.spellings[index]
	}

	return check.notOneOf(text, constraints.enum)
}

// notOneOf reports text, quoted as given, as outside the accepted values.
func (check valueCheck) notOneOf(text string, accepted []string) error {
	shown := truncateForDisplay(text)
	listed := strings.Join(accepted, ", ")

	return check.invalid("invalid value %q", shown).withNote("accepted values: " + listed)
}

// value checks a field's whole value: a map's entry count, a slice's items, or
// a single value.
func (check valueCheck) value(constraints constraintSet, value any) error {
	switch input := check.field.Common(); {
	case input.IsMap:
		return check.mapItems(constraints.items, value)
	case input.IsSlice:
		return check.slice(constraints, value)
	default:
		return check.element(constraints, value, 0)
	}
}

// element checks the value at index (0 for a scalar) against the enum,
// length, and range constraints; index selects its recorded spelling.
func (check valueCheck) element(constraints constraintSet, value any, index int) error {
	if err := check.enumValue(constraints, value, index); err != nil {
		return err
	}

	if constraints.length != nil {
		length := utf8.RuneCountInString(stringx.Stringify(value))
		if reason, ok := checkCount("length", length, constraints.length); !ok {
			text := truncateForDisplay(stringx.Stringify(value))

			return check.invalid("value %q %s", text, reason)
		}
	}

	if constraints.valueRange != nil {
		if reason, ok := checkValueRange(value, constraints.valueRange); !ok {
			return check.invalid("value %v %s", value, reason)
		}
	}

	return nil
}

// slice checks the item count, then every element as a scalar.
func (check valueCheck) slice(constraints constraintSet, typedSlice any) error {
	sliceValue := reflect.ValueOf(typedSlice)

	if constraints.items != nil {
		if reason, ok := checkCount("item count", sliceValue.Len(), constraints.items); !ok {
			return check.invalid("%s", reason)
		}
	}

	for i := range sliceValue.Len() {
		if err := check.element(constraints, sliceValue.Index(i).Interface(), i); err != nil {
			return err
		}
	}

	return nil
}

// mapItems checks a map's entry count against items.
func (check valueCheck) mapItems(items *spec.Range, value any) error {
	if value == nil || items == nil {
		return nil
	}

	mapValue := reflect.ValueOf(value)
	if !mapValue.IsValid() {
		return nil
	}

	if reason, ok := checkCount("item count", mapValue.Len(), items); !ok {
		return check.invalid("%s", reason)
	}

	return nil
}

// conversion reports a value that failed to convert. A built-in integer that
// does not fit its type is reported as the field's enum or range violation when
// it has one (see overflow), and any other failure is a conversionError with
// err as its cause.
func (check valueCheck) conversion(value string, err error) error {
	if overflow, ok := coerce.AsIntegerOverflow(err); ok {
		input := check.field.Common()
		if len(input.IntegerEnum) > 0 || input.Range != nil {
			return check.overflow(overflow)
		}
	}

	return &conversionError{
		field:  check.field,
		value:  value,
		origin: check.origin,
		cause:  err,
	}
}

// overflow reports an integer outside its type as the field's tag violation,
// enum before range as for a value that fits. An enum names the accepted values
// and quotes the input as typed. A range names the interval the tag and the
// type both allow: the tag's bound on a side it declares, the type's limit on
// the side it leaves open.
func (check valueCheck) overflow(overflow coerce.IntegerOverflow) error {
	input := check.field.Common()
	if len(input.IntegerEnum) > 0 {
		return check.notOneOf(overflow.Raw, input.Enum)
	}

	valueRange, low, high := input.Range, overflow.Low, overflow.High

	if valueRange.HasMin {
		low = valueRange.MinStr
	}

	if valueRange.HasMax {
		high = valueRange.MaxStr
	}

	return check.invalid("value %s "+coerce.IntervalFormat, overflow.Decimal, low, high)
}

// invalid builds the error every check reports.
func (check valueCheck) invalid(format string, args ...any) *inputError {
	return &inputError{
		field:  check.field,
		origin: check.origin,
		msg:    fmt.Sprintf(format, args...),
	}
}

// argResolver binds positional arguments. It holds the command chain their
// errors name and the run's binding state.
type argResolver struct {
	cmdChain []*spec.Command
	state    *bindingState
}

// resolve binds cmd's positional arguments from posTokens and reports a
// token left over after the last argument.
func (resolver argResolver) resolve(cmd *spec.Command, posTokens []string) error {
	missingChecked := false

	unused, err := assignArgs(cmd.Args, posTokens, func(arg *spec.Arg, tokens []string) error {
		// Once the tokens run out, every required argument left without a
		// default is reported together, before any default is bound.
		if len(tokens) == 0 && !missingChecked {
			missingChecked = true

			if missing := missingRequiredArgs(cmd.Args, len(posTokens)); len(missing) > 0 {
				return missingArgsError(resolver.cmdChain, missing)
			}
		}

		return resolver.bind(arg, tokens)
	})
	if err != nil {
		return err
	}

	if len(unused) > 0 {
		return handleUnexpectedPositional(resolver.cmdChain, unused[0])
	}

	return nil
}

// bind binds arg from its tokens, or from its default when it has none.
func (resolver argResolver) bind(arg *spec.Arg, tokens []string) error {
	values, origin, detail := tokens, fromCommandLine, ""

	if len(tokens) == 0 {
		if arg.Default == "" {
			return nil
		}

		values, origin, detail = []string{arg.Default}, fromDefault, arg.Default
	}

	check := valueCheck{field: arg, origin: origin}

	typedValue, items, err := resolver.state.convert(check, values, false)
	if err != nil {
		return err
	}

	constraints := resolver.state.constraints(arg.Common(), items)
	if err := check.value(constraints, typedValue); err != nil {
		return err
	}

	if arg.Required && !arg.IsSlice && !arg.IsMap && items[0] == "" {
		return check.invalid("empty value")
	}

	argStateOf(arg.Handle).setValue(typedValue, origin.source, detail)

	return nil
}

// customValueFailure is the first SelfValidator failure in a value. err is nil
// when the value passed, and entry is the key of the map entry that failed
// when it was one. It is a struct because an (entry, err) pair would return
// nil for both on a passing value, which nilnil rejects.
type customValueFailure struct {
	err error
	// entry is the display form of the failing map entry's key, and
	// lookupKey its recorded-provenance form (stringx.Stringify of the key).
	entry     *string
	lookupKey string
}

// finallyError holds a non-nil primary execution error together with one or
// more non-nil suppressed [Finalizer.Finally] errors (constructed only by
// combineFinallyErrors). Unwrap returns primary alone so errors.Is, errors.As,
// and exit-code lookup inspect the primary error, while Error, [App.Exit], and
// [DiagnosticOf] surface every error.
type finallyError struct {
	primary    error
	suppressed []error
}

func (e *finallyError) Error() string {
	parts := make([]string, 0, 1+len(e.suppressed))
	parts = append(parts, e.primary.Error())

	for _, err := range e.suppressed {
		parts = append(parts, err.Error())
	}

	return strings.Join(parts, "\n")
}

func (e *finallyError) Unwrap() error {
	return e.primary
}

// panicError is the error passed to [Finalizer.Finally] when a lifecycle stage
// or an earlier Finally hook panics. It holds the recovered panic value and
// does not unwrap.
type panicError struct {
	value any
}

func (e *panicError) Error() string {
	return fmt.Sprintf("panic: %v", e.value)
}

// recordMapProvenance stores a merged map flag's per-key provenance, with the
// config key and winning environment variable a failing entry's origin needs,
// on the session. It is always linked with the binder. Publishing stays gated
// on recording, and a nil session (bootstrap and completion binding states)
// records nothing.
func (s *Session) recordMapProvenance(flag *spec.Flag, sources map[string]ValueSource, origins map[string]configdata.Value, configKey, envName string) {
	if s == nil {
		return
	}

	if s.mapProvenance == nil {
		s.mapProvenance = make(map[*spec.Flag]mapFlagProvenance)
	}

	s.mapProvenance[flag] = mapFlagProvenance{
		sources:   sources,
		origins:   origins,
		configKey: configKey,
		envName:   envName,
	}
}

// assignArgs calls bind for each argument with the tokens it takes: one for a
// scalar while tokens remain, and all that remain for a slice or map, which
// comes last. It returns the tokens no argument took.
func assignArgs(args []*spec.Arg, tokens []string, bind func(arg *spec.Arg, tokens []string) error) ([]string, error) {
	for _, arg := range args {
		count := len(tokens)
		if !arg.IsSlice && !arg.IsMap {
			count = min(count, 1)
		}

		if err := bind(arg, tokens[:count]); err != nil {
			return nil, err
		}

		tokens = tokens[count:]
	}

	return tokens, nil
}

// stdinOwnerOf returns the owner of a field's values from origin. It is named by
// the variable when the value came from the environment, and by the field
// otherwise.
func stdinOwnerOf(field spec.Field, origin valueOrigin) stdinOwner {
	name := field.Label()
	if origin.source == SourceEnv {
		name = origin.name
	}

	input := field.Common()

	return stdinOwner{
		name:       name,
		targetType: input.TargetType,
		tags:       input.FieldTags,
	}
}

// elemImplementsSelfValidator reports whether elem or its pointer implements
// SelfValidator, mirroring callSelfValidator's value and pointer forms.
func elemImplementsSelfValidator(elem reflect.Type) bool {
	if elem == nil {
		return false
	}

	validatorType := reflect.TypeFor[SelfValidator]()
	if elem.Implements(validatorType) {
		return true
	}

	if elem.Kind() == reflect.Pointer {
		return false
	}

	return reflect.PointerTo(elem).Implements(validatorType)
}

// originOf returns the origin recorded for flagSpec when it matches source, and
// a bare origin of that source otherwise.
func originOf(origins map[*spec.Flag]valueOrigin, flagSpec *spec.Flag, source ValueSource) valueOrigin {
	if recorded, ok := origins[flagSpec]; ok && recorded.source == source {
		return recorded
	}

	return valueOrigin{source: source}
}

// mapDecodeError returns the error for a map entry or token that did not decode.
// It returns conversion, except when the cause is a second stdin claim, which is
// already an input error and is returned unwrapped.
func mapDecodeError(conversion *conversionError) error {
	//nolint:errorlint // decode returns a claim error unwrapped, so only the top error can be one
	if claimErr, ok := conversion.cause.(*inputError); ok {
		return claimErr
	}

	return conversion
}

// stdinErrorSource picks the source of a duplicate stdin claim. When either
// value came from the environment, a config file or a default, the failure is
// not a usage error. Two command-line values make it a usage error.
func stdinErrorSource(first, second ValueSource) ValueSource {
	if first != SourceCLI {
		return first
	}

	if second != SourceCLI {
		return second
	}

	return SourceCLI
}

// readsStdin reports whether a "-" value of elemType reads standard input.
func readsStdin(elemType reflect.Type, tags spec.FieldTags) bool {
	if !tags.Bool("stdin") {
		return false
	}

	elemType = spec.DerefType(elemType)

	return elemType != nil && reflect.PointerTo(elemType).Implements(reflect.TypeFor[stdinDashReader]())
}

// readsWhileParsing reports whether coercing a value of targetType does
// irreversible I/O. It checks the method set without naming the types, so it
// links no domain type into programs that do not declare one.
func readsWhileParsing(targetType reflect.Type) bool {
	return targetType != nil && reflect.PointerTo(targetType).Implements(reflect.TypeFor[parseTimeReader]())
}

// isPathType reports whether targetType is a path domain type. Like
// readsWhileParsing it checks the method set without naming the types.
func isPathType(targetType reflect.Type) bool {
	return targetType != nil && reflect.PointerTo(targetType).Implements(reflect.TypeFor[pathValue]())
}

func newRepeatedFlagError(cmdChain []*spec.Command, flagName string) error {
	return usageErrorf(cmdChain, "flag --%s can only be given once", flagName)
}

func newStdinReadTwiceError(first, second string, source ValueSource) error {
	detail := fmt.Sprintf("%s and %s both use \"-\"", first, second)
	if first == second {
		detail = first + " uses \"-\" twice"
	}

	return &inputError{
		origin: valueOrigin{source: source},
		msg:    "stdin can only be read once",
		note:   detail,
	}
}

// flagDoesNotTakeValueError reports a value attached to a flag that takes none
// on the command line (such as a counter --verbose=2, -v=2, -vv=2, or --why=foo
// when JSON output is disabled). flagName is the flag as typed, with its dashes.
func flagDoesNotTakeValueError(cmdChain []*spec.Command, flagName string) error {
	return usageErrorf(cmdChain, "flag %s does not take a value", flagName)
}

// missingFlagValueError reports a value-taking flag with no value. flagName is
// the flag as typed, with its dashes, and the message shows the flag's
// placeholder in the form the usage line uses: --name=PLACEHOLDER for a long
// flag, -n PLACEHOLDER for a short one. When nextTok looks like a dash-led
// value (starts with a single "-" whose first rune is not any short flag in
// the schema tree), it attaches a note and a --<long>=... hint.
func missingFlagValueError(cmdChain []*spec.Command, flagSpec *spec.Flag, flagName string, nextTok tokenizer.Token, hasNext bool) error {
	separator := cond.If(strings.HasPrefix(flagName, "--"), "=", " ")

	msg := fmt.Sprintf("flag %s%s%s requires a value", flagName, separator, spec.FlagMetavar(flagSpec))

	if !hasNext || nextTok.Type != tokenizer.TokenTypeShortFlag {
		return usageError(cmdChain, msg)
	}

	firstRune, _ := utf8.DecodeRuneInString(nextTok.Raw[1:])
	if schemaHasShortFlag(cmdChain, firstRune) {
		return usageError(cmdChain, msg)
	}

	shown := truncateForDisplay(nextTok.Raw)
	note := fmt.Sprintf("%q starts with \"-\", so it was parsed as a flag", shown)

	rhs := shown
	if needsHintQuoting(shown) {
		rhs = strconv.Quote(shown)
	}

	hint := fmt.Sprintf("write --%s=%s to pass it as a value", flagSpec.Name, rhs)

	return usageErrorFrom(cmdChain, &inputError{
		msg:  msg,
		note: note,
		hint: hint,
	})
}

func needsHintQuoting(value string) bool {
	return strings.ContainsFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || r == '"' || r == '\''
	})
}

func schemaHasShortFlag(cmdChain []*spec.Command, r rune) bool {
	if r == 0 || len(cmdChain) == 0 || cmdChain[0] == nil {
		return false
	}

	root := cmdChain[0]
	if (!root.DisableHelp && root.HelpShort == r) || (!root.DisableVersion && root.VersionShort == r) {
		return true
	}

	return commandTreeHasShortFlag(root, r)
}

func commandTreeHasShortFlag(cmd *spec.Command, r rune) bool {
	if cmd == nil {
		return false
	}

	for _, flagSpec := range cmd.Flags {
		if !flagSpec.NoCLI && flagSpec.Short == r {
			return true
		}
	}

	for _, subcommand := range cmd.Subcommands {
		if commandTreeHasShortFlag(subcommand, r) {
			return true
		}
	}

	return false
}

// registerBuiltinShort maps a configured built-in short rune onto its shared
// built-in flag so -h/-V parse without a per-app flag copy. A rune already
// claimed by a user flag is left untouched: schema build rejects that collision
// first, so this only guards a user-declared shadow from being shadowed back.
func registerBuiltinShort(index *flagIndex, short rune, flagSpec *spec.Flag) {
	if short == 0 {
		return
	}

	if _, taken := index.short[short]; taken {
		return
	}

	index.short[short] = flagSpec
}

func bindSpecialArgs(leaf *spec.Command, dashArgs, rawTokens []string) {
	if leaf.DashArgs != nil && dashArgs != nil {
		argsStateOf(leaf.DashArgs.Handle).setArgs(dashArgs)
	}

	if leaf.RawArgs != nil && len(rawTokens) > 0 {
		argsStateOf(leaf.RawArgs.Handle).setArgs(rawTokens)
	}
}

func validateRunnableContract(leaf *spec.Command, cmdChain []*spec.Command) error {
	leafTarget := getCmdTarget(leaf)

	if !isRunner(leafTarget) {
		if leaf.HasUserSubcommands() {
			return usageErrorf(cmdChain, "command %q requires a subcommand", leaf.Name).withShape(usageShapeFullHelp)
		}

		return newNoRunnerError(leaf)
	}

	return nil
}

func newNoRunnerError(leaf *spec.Command) error {
	return spec.NoRunnerError(leaf.StructName)
}

func runValidators(ctx context.Context, session *Session, cmdChain []*spec.Command) error {
	if len(cmdChain) == 0 {
		return nil
	}

	if leaf := cmdChain[len(cmdChain)-1]; leaf.IsBuiltin() {
		if validator, ok := getCmdTarget(leaf).(Validator); ok {
			return validator.Validate(ctx, session)
		}

		return nil
	}

	for _, cmd := range cmdChain {
		if validator, ok := getCmdTarget(cmd).(Validator); ok {
			if err := validator.Validate(ctx, session); err != nil {
				return err
			}
		}
	}

	return nil
}

// defersUnknownCommand reports whether an unmatched operand on a branch command
// leaves the error to the token parser: a flag token that does not resolve on
// chain reports an unknown flag first, and a built-in rendering request (such as
// --help) renders instead of failing.
func defersUnknownCommand(chain []*spec.Command, tokens []tokenizer.Token) bool {
	if spec.BuiltinRequested(chain, tokens) {
		return true
	}

	for _, tok := range tokens {
		if tok.Type == tokenizer.TokenTypeLongFlag || tok.Type == tokenizer.TokenTypeShortFlag {
			if !spec.FlagTokenResolves(chain, tok) {
				return true
			}
		}
	}

	return false
}

func populateHelpCommandPath(helpCmd *spec.Command, tokens []tokenizer.Token, startIndex int) {
	target := getCmdTarget(helpCmd)
	if helpCommand, ok := target.(*HelpCommand); ok {
		var helpPath []string

		for j := startIndex; j < len(tokens); j++ {
			if tokens[j].Type == tokenizer.TokenTypePositional {
				helpPath = append(helpPath, tokens[j].Raw)
			}
		}

		helpCommand.path = helpPath
	}
}

// bindCompletionCommandShell records the first operand after a completion
// command on its target, and sets compCmd.Shell only when it names a supported
// shell so help screens and usage lines never echo an unknown one.
func bindCompletionCommandShell(compCmd *spec.Command, operands []string) {
	if len(operands) == 0 {
		return
	}

	raw := operands[0]
	if compCommand, ok := getCmdTarget(compCmd).(*CompletionCommand); ok {
		compCommand.shell = raw
	}

	normalized := strings.ToLower(strings.TrimSpace(raw))
	if len(compCmd.Args) > 0 && slices.Contains(compCmd.Args[0].Enum, normalized) {
		compCmd.Shell = normalized

		return
	}

	compCmd.Shell = ""
}

// bindVersionCommandJSON feeds the parsed --json flag into the opt-in
// VersionCommand target. Version commands are built-in commands, so they skip the
// regular binding pipeline and their flags are applied here instead. The
// engine-synthesized flag is matched by identity so a same-named user flag on
// an ancestor command can never feed this value.
func bindVersionCommandJSON(versionCmd *spec.Command, flagValues map[*spec.Flag][]string) error {
	versionCommand, ok := getCmdTarget(versionCmd).(*VersionCommand)
	if !ok {
		return nil
	}

	for _, flagSpec := range versionCmd.Flags {
		if flagSpec.Name != spec.VersionJSONFlagName {
			continue
		}

		values, ok := flagValues[flagSpec]
		if !ok || len(values) == 0 {
			return nil
		}

		rawValue := values[len(values)-1]

		enabled, err := coerce.Value[bool](rawValue)
		if err != nil {
			return &conversionError{
				field:  flagSpec,
				value:  rawValue,
				origin: fromCommandLine,
				cause:  err,
			}
		}

		versionCommand.json = enabled

		return nil
	}

	return nil
}

// handlePositionalRouting routes an operand-shaped token: a positional word, or
// a negative-number value the token parser binds as a positional. The returned
// route reports the resulting command and chain, whether the token must be
// reprocessed after entering an implicit child, and whether a help request
// ended routing.
func handlePositionalRouting(
	current *spec.Command,
	chain []*spec.Command,
	tokens []tokenizer.Token,
	position int,
) (positionalRoute, error) {
	tok := tokens[position]
	matched := current.FindSubcommand(tok.Raw)

	if matched != nil {
		if matched.IsHelpCmd {
			populateHelpCommandPath(matched, tokens, position+1)

			return positionalRoute{
				command:       matched,
				chain:         append(chain, matched),
				helpRequested: true,
			}, nil
		}

		return positionalRoute{command: matched, chain: append(chain, matched)}, nil
	}

	if current.IsHelpCmd {
		populateHelpCommandPath(current, tokens, position)

		return positionalRoute{
			command:       current,
			chain:         chain,
			helpRequested: true,
		}, nil
	}

	if implicit := current.ImplicitCommand(); implicit != nil {
		return positionalRoute{
			command:   implicit,
			chain:     append(chain, implicit),
			reprocess: true,
		}, nil
	}

	if current.HasUserSubcommands() && len(current.Args) == 0 && current.RawArgs == nil {
		if defersUnknownCommand(chain, tokens) {
			return positionalRoute{command: current, chain: chain}, nil
		}

		return positionalRoute{}, newUnknownCommandError(current, chain, tok.Raw)
	}

	return positionalRoute{command: current, chain: chain}, nil
}

// markChainSelected records the routed chain on the command containers. The
// root is not a subcommand, so it is skipped. Built-in commands carry no
// Command[T] handle and are skipped too. Selection is recorded only after
// routing succeeds: a routing error returns before this helper runs, so no
// partial chain is marked.
func markChainSelected(chain []*spec.Command) {
	for _, cmd := range chain[1:] {
		if cmd.Handle != nil {
			commandStateOf(cmd.Handle).markSelected()
		}
	}
}

// routeSubcommands walks the token stream and selects the command chain. It
// also returns the token index of the last command word it entered (0 when
// none).
func routeSubcommands(cmd *spec.Command, tokens []tokenizer.Token) ([]*spec.Command, []tokenizer.Token, int, error) {
	current := cmd
	chain := []*spec.Command{current}

	var (
		remaining         []tokenizer.Token
		commandTokenIndex int
	)

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]

		// The -- terminator ends option parsing for the rest of the invocation.
		// No token after it may route into a subcommand, matching the
		// completion walker's matchSubcommand guard. A command with DashArgs
		// owns everything after the delimiter; otherwise the tokens are
		// operands, which a branch command rejects because it declares no
		// positionals.
		if tok.Type == tokenizer.TokenTypeTerminator {
			remaining = append(remaining, tokens[i:]...)

			break
		}

		if skipped, next := skipFlagValue(tokens, i, chain); skipped {
			remaining = append(remaining, tok)

			if next != i {
				i = next
				remaining = append(remaining, tokens[i])
			}

			continue
		}

		if tok.Type != tokenizer.TokenTypePositional && !routesAsImplicitOperand(current, tok, chain) {
			remaining = append(remaining, tok)

			continue
		}

		route, err := handlePositionalRouting(current, chain, tokens, i)
		if err != nil {
			return nil, nil, 0, err
		}

		changed := route.command != current
		if changed {
			current = route.command
			chain = route.chain
		}

		if route.helpRequested {
			markChainSelected(route.chain)

			return route.chain, remaining, tok.Index, nil
		}

		if route.reprocess {
			i--

			continue
		}

		if changed {
			commandTokenIndex = tok.Index

			continue
		}

		remaining = append(remaining, tok)
	}

	chain = applyTerminalImplicitRoute(chain, remaining)
	markChainSelected(chain)

	return chain, remaining, commandTokenIndex, nil
}

// applyTerminalImplicitRoute selects implicit commands when the invocation
// ends without an explicitly named subcommand. The terminal rule is shared with
// completion through spec.TerminalImplicitLevels: a runnable command runs
// itself unless operands after the -- terminator are owned by an implicit child
// or the flags select a deeper implicit command. A built-in rendering request
// keeps the command active only where that built-in is visible. The caller
// records selection for the appended commands.
func applyTerminalImplicitRoute(chain []*spec.Command, remaining []tokenizer.Token) []*spec.Command {
	levels := spec.TerminalImplicitLevels(chain, remaining, hasOperandsAfterTerminator(remaining))

	current := chain[len(chain)-1]

	for range levels {
		implicit := current.ImplicitCommand()
		if implicit == nil {
			break
		}

		chain = append(chain, implicit)
		current = implicit
	}

	return chain
}

// hasOperandsAfterTerminator reports whether any token follows the -- terminator.
func hasOperandsAfterTerminator(tokens []tokenizer.Token) bool {
	for position, tok := range tokens {
		if tok.Type == tokenizer.TokenTypeTerminator {
			return position+1 < len(tokens)
		}
	}

	return false
}

// routesAsImplicitOperand reports whether tok is a negative-number value that
// the token parser binds as a positional, so it may enter an implicit command.
// A registered leading shorthand makes the token a flag cluster and keeps the
// existing flag path.
func routesAsImplicitOperand(current *spec.Command, tok tokenizer.Token, chain []*spec.Command) bool {
	return tok.Type == tokenizer.TokenTypeShortFlag && tok.IsNegativeNumber() &&
		current.ImplicitCommand() != nil && !spec.RoutingLeadingShortRegistered(chain, tok)
}

// skipFlagValue reports whether the flag token at position takes the following
// token as its value during routing, and the position of the last token the
// flag consumes. Arity follows spec.RoutingFlagConsumesNext, the precedence
// shared with terminal implicit selection.
func skipFlagValue(tokens []tokenizer.Token, position int, chain []*spec.Command) (bool, int) {
	tok := tokens[position]
	if (tok.Type != tokenizer.TokenTypeLongFlag && tok.Type != tokenizer.TokenTypeShortFlag) ||
		!spec.RoutingFlagConsumesNext(chain, tok) {
		return false, position
	}

	if position+1 < len(tokens) && tokens[position+1].CanBindAsFlagValue() {
		return true, position + 1
	}

	return true, position
}

// parseTokens binds the routed tokens to flags, positionals, dash arguments,
// and raw arguments. A token-level parse error does not stop parsing: the bad
// token is skipped (a flag missing its value stays unset) and parsing goes on,
// so a built-in --help or --version request anywhere before the -- terminator
// and the raw-args boundary renders instead of failing. Without such a
// request the first error is returned, together with the flag values parsed
// before it, the positional operands, and the count parsed from tokens before
// commandTokenIndex.
func parseTokens(cmdChain []*spec.Command, tokens []tokenizer.Token, index *flagIndex, commandTokenIndex int) (flagTokens, []string, []string, []string, error) {
	parser := newTokenParser(cmdChain, tokens, index)

	var (
		firstErr         error
		valuesAtFirstErr map[*spec.Flag][]string
		leadingOperands  int
	)

	for parser.scanner.HasNext() {
		tok, _ := parser.scanner.Next()
		beforePos := len(parser.posTokens)

		var err error

		switch tok.Type {
		case tokenizer.TokenTypeLongFlag:
			err = parser.parseLongFlag(tok)
		case tokenizer.TokenTypeShortFlag:
			err = parser.parseShortFlag(tok)
		case tokenizer.TokenTypePositional:
			parser.parsePositional(tok)
		case tokenizer.TokenTypeTerminator:
			parser.parseTerminator()
		case tokenizer.TokenTypeUnknown:
			// No-op for unknown token type
		}

		if tok.Index < commandTokenIndex {
			leadingOperands += len(parser.posTokens) - beforePos
		}

		if err != nil && firstErr == nil {
			// The flags parsed before the error let an unknown-flag hint be
			// checked against the feature gates they set, so later tokens
			// (a --feature-gates after the bad token) must not change them.
			// A shallow clone is a safe snapshot: the parser only appends to
			// a flag's value slice, so later appends never change the
			// elements this copy sees.
			firstErr = err
			valuesAtFirstErr = maps.Clone(parser.flagValues)
		}
	}

	builtinErr := resolveBuiltinBoolFlags(parser.flagValues)

	if firstErr != nil && !requestsHelpOrVersion(parser.flagValues) {
		return flagTokens{values: valuesAtFirstErr, leadingOperands: leadingOperands}, parser.posTokens, nil, nil, firstErr
	}

	if builtinErr != nil {
		return flagTokens{values: parser.flagValues}, nil, nil, nil, builtinErr
	}

	parsed := flagTokens{
		values:          parser.flagValues,
		spellings:       parser.flagSpellings,
		leadingOperands: leadingOperands,
	}

	return parsed, parser.posTokens, parser.dashTokens, parser.rawTokens, nil
}

// resolveBuiltinBoolFlags applies the values of the built-in --help and
// --version flags. Each value is parsed like any bool flag value, and the last
// one decides: when it is false (--help=false, --version=0) the flag is
// removed from flagValues, so it is no request. An invalid value
// (--help=maybe) removes the flag too and returns the coercion error, which the
// caller reports after any token-level parse error, as for other flags. Both
// requestsHelpOrVersion and scanBuiltinRequest read the result, which keeps
// scanBuiltinRequest within the inlining budget.
func resolveBuiltinBoolFlags(flagValues map[*spec.Flag][]string) error {
	var firstErr error

	for _, flagSpec := range []*spec.Flag{spec.BuiltinHelpFlag, spec.BuiltinVersionFlag} {
		requested, err := builtinFlagRequested(flagSpec, flagValues[flagSpec])
		if err != nil && firstErr == nil {
			firstErr = err
		}

		if !requested {
			delete(flagValues, flagSpec)
		}
	}

	return firstErr
}

// builtinFlagRequested parses the command-line values of one built-in bool
// flag and reports whether the last one switches it on.
func builtinFlagRequested(flagSpec *spec.Flag, values []string) (bool, error) {
	requested := false

	for _, rawValue := range values {
		enabled, err := coerce.Value[bool](rawValue)
		if err != nil {
			return false, &conversionError{
				field:  flagSpec,
				value:  rawValue,
				origin: fromCommandLine,
				cause:  err,
			}
		}

		requested = enabled
	}

	return requested, nil
}

// requestsHelpOrVersion reports whether the parsed command-line flags include
// the built-in --help or --version flag. A user flag that takes the help or
// version name is a different flag, so it never matches.
func requestsHelpOrVersion(flagValues map[*spec.Flag][]string) bool {
	return len(flagValues[spec.BuiltinHelpFlag]) > 0 || len(flagValues[spec.BuiltinVersionFlag]) > 0
}

// applyFlagCoercion coerces the winning tier's raw values and records the
// result on the flag container. The input's origin attributes coercion
// failures to the failing key, variable, or token; its detail is the concrete
// origin stored on the container, which differs from the origin's name only
// for configuration values (origin file instead of config key).
func applyFlagCoercion(binding flagBinding, input flagInput) error {
	flagSpec, state, origin := binding.flagSpec, binding.state, input.origin

	state.recordOrigin(flagSpec, origin)

	check := valueCheck{field: flagSpec, origin: origin}

	if flagSpec.IsCounter {
		return applyCounterCoercion(flagSpec, input, check)
	}

	if flagSpec.IsConfigFile {
		return applyConfigFileCoercion(binding, input, check)
	}

	// A scalar flag whose type reads its input while parsing cannot be
	// last-wins: coercing every occurrence would read every file (or stdin)
	// and discard all but one.
	if origin.source == SourceCLI && !flagSpec.IsSlice && len(input.values) > 1 && flagSpec.ReadsWhileParsing {
		return newRepeatedFlagError(binding.cmdChain, flagSpec.Name)
	}

	typedValue, items, err := state.convert(check, input.values, input.separate)
	if err != nil {
		return err
	}

	state.recordEnumSpellings(flagSpec, items)

	if flagSpec.Required && (len(items) == 0 || !flagSpec.IsSlice && items[0] == "") {
		state.recordEmptyRequired(flagSpec)
	}

	flagStateOf(flagSpec.Handle).setValue(typedValue, origin.source, input.detail)

	return nil
}

// applyConfigFileCoercion binds a ConfigFile from the tier's values through the
// same split as flagConfigTargets, so each path is bound trimmed.
func applyConfigFileCoercion(binding flagBinding, input flagInput, check valueCheck) error {
	flagSpec, origin := binding.flagSpec, input.origin

	targets, err := configFileTargets(flagSpec, input.values)
	if err != nil {
		return check.conversion(strings.Join(input.values, flagSpec.Sep), err)
	}

	if flagSpec.IsSlice {
		flagStateOf(flagSpec.Handle).setValue(targets, origin.source, input.detail)

		return nil
	}

	flagStateOf(flagSpec.Handle).setValue(targets[0], origin.source, input.detail)

	return nil
}

// applyCounterCoercion sums a Counter's occurrences and records the total on
// the flag container.
func applyCounterCoercion(flagSpec *spec.Flag, input flagInput, check valueCheck) error {
	origin := input.origin

	totalCount := 0

	for _, raw := range input.values {
		// Command-line occurrences arrive as "1". An environment or
		// configuration count is an unsigned integer that fits an int: no
		// sign, so -1 and +2 are rejected like any other non-count value. A
		// count beyond an int is out of range, reported as the interval of
		// the Counter's range tag or of the counts an int holds.
		parsedCount, err := intx.ParseUint(raw, strconv.IntSize-1)
		if errors.Is(err, strconv.ErrRange) {
			return check.conversion(raw, coerce.CounterOverflow(raw, err))
		}

		if err != nil {
			return &inputError{
				field:  flagSpec,
				origin: origin,
				msg:    fmt.Sprintf("invalid unsigned integer value %q", raw),
				cause:  err,
			}
		}

		totalCount += int(parsedCount) //nolint:gosec // parsed with bitSize strconv.IntSize-1, so the value fits int
	}

	flagStateOf(flagSpec.Handle).setValue(totalCount, origin.source, input.detail)

	return nil
}

// mapFlagOrigin returns the origin recorded for a merged map flag: its highest
// contributing tier, with the .env file when that tier is the environment, or
// the shared config file/document when every config entry came from one source.
func mapFlagOrigin(result mapMergeResult, state *bindingState) valueOrigin {
	switch result.highestTier {
	case SourceEnv:
		return envValueOrigin(result.highestName, state.DotenvOrigins[result.highestName])
	case SourceConfig:
		return configValueOrigin(result.highestName, result.highestConfig)
	default:
		return valueOrigin{source: result.highestTier, name: result.highestName}
	}
}

// applyFlagValue binds one flag from its highest tier that holds a value, or
// merges every tier key by key for a map flag.
func applyFlagValue(binding flagBinding) error {
	flagSpec, state := binding.flagSpec, binding.state

	// Engine-owned flags of built-in commands (for example version --json) have
	// no container: they bind through their dedicated path. --why on a meta
	// command runs the regular flag binding pipeline, so those descriptors must
	// be skipped here.
	if flagSpec.Handle == nil {
		return nil
	}

	// Map flags merge every tier key-by-key rather than resolving a single
	// winning tier, so a config file and the command line can each contribute
	// different keys to the same map.
	if flagSpec.IsMap {
		var result mapMergeResult
		if err := foldMapTiers(binding, nil, &result); err != nil {
			return err
		}

		if result.hasValues {
			target := flagStateOf(flagSpec.Handle)
			target.setValue(result.merged, result.highestTier, result.sourceDetail())
			state.recordOrigin(flagSpec, mapFlagOrigin(result, state))

			if result.recorded {
				state.Session.recordMapProvenance(flagSpec, result.provenance, result.origins, result.configKey, result.envName)
			}
		}

		return nil
	}

	// Tier 1: CLI Flags
	if values, ok := binding.cliValues[flagSpec]; ok && len(values) > 0 {
		flagToken := "--" + flagSpec.Name
		input := flagInput{
			values: values,
			origin: valueOrigin{source: SourceCLI, name: flagToken},
			detail: flagToken,
		}

		return applyFlagCoercion(binding, input)
	}

	// Tier 2: Environment Variables
	if envValue, envName, ok := lookupEnv(flagSpec); ok {
		origin := envValueOrigin(envName, state.DotenvOrigins[envName])
		input := flagInput{
			values: []string{envValue},
			origin: origin,
			detail: envName,
		}

		return applyFlagCoercion(binding, input)
	}

	// Tier 3: Configuration Files
	if configValue, configKey, ok := lookupConfig(flagSpec, binding.cmd, binding.cmdChain, state); ok {
		origin := configValueOrigin(configKey, configValue)
		detail := cmp.Or(configValue.SourceDetail(), configKey)

		input := flagInput{
			values: []string{configValue.Raw},
			origin: origin,
			detail: detail,
		}
		if configValue.List {
			input.values, input.separate = configValue.Items, true
		}

		return applyFlagCoercion(binding, input)
	}

	// Tier 4: Default Values
	if flagSpec.Default != "" {
		input := flagInput{
			values: []string{flagSpec.Default},
			origin: valueOrigin{source: SourceDefault, name: flagSpec.Default},
			detail: flagSpec.Default,
		}

		return applyFlagCoercion(binding, input)
	}

	return nil
}

// missingFlagInputs returns the flag names that need a value and the
// exactly-one groups with no supplied member, in command-chain declaration
// order. A group down to one named member counts as that flag being required,
// so it joins the flag names. A leaf that is a built-in command has none.
func missingFlagInputs(cmdChain []*spec.Command) ([]string, [][]string) {
	if cmdChain[len(cmdChain)-1].IsBuiltin() {
		return nil, nil
	}

	var (
		flagNames []string
		groups    [][]string
	)

	for _, cmd := range cmdChain {
		oneOfs := collectFlagGroups(cmd.Flags, oneOfGroupName)
		sole := make(map[*spec.Flag]bool, len(oneOfs.order))

		for _, group := range oneOfs.order {
			members := oneOfs.members[group]
			if slices.ContainsFunc(members, func(member *spec.Flag) bool { return flagStateOf(member.Handle).Changed() }) {
				continue
			}

			named := oneOfNamedMembers(members)
			if len(named) > 1 {
				groups = append(groups, slicex.Map(named, flagDisplayName))

				continue
			}

			sole[named[0]] = true
		}

		for _, flagSpec := range cmd.Flags {
			if sole[flagSpec] || (flagSpec.Required && !flagStateOf(flagSpec.Handle).IsSet()) {
				flagNames = append(flagNames, flagDisplayName(flagSpec))
			}
		}
	}

	return flagNames, groups
}

// collectFlagGroups groups flags by the name returned by groupOf, skipping
// ungrouped flags and engine-owned flags that carry no container. Built-in
// flags cannot belong to a user-declared group, so nil handles are skipped.
func collectFlagGroups(flags []*spec.Flag, groupOf func(*spec.Flag) string) orderedFlagGroups {
	groups := orderedFlagGroups{
		members: make(map[string][]*spec.Flag, len(flags)),
		order:   make([]string, 0, len(flags)),
	}

	for _, flagSpec := range flags {
		if flagSpec.Handle == nil {
			continue
		}

		group := groupOf(flagSpec)
		if group == "" {
			continue
		}

		if _, ok := groups.members[group]; !ok {
			groups.order = append(groups.order, group)
		}

		groups.members[group] = append(groups.members[group], flagSpec)
	}

	return groups
}

// oneOfNamedMembers returns the members of an exactly-one group that its
// error names: the ones the usage line shows. When every member is hidden, the
// usage line shows none, so it names the hidden ones. Either way, deprecated
// members are left out unless all of them are.
func oneOfNamedMembers(members []*spec.Flag) []*spec.Flag {
	named := slicex.Filter(members, func(member *spec.Flag) bool { return !member.Hidden })
	if len(named) == 0 {
		named = members
	}

	return spec.PreferNonDeprecated(named)
}

// flagDisplayName is flagSpec's long spelling with its dashes.
func flagDisplayName(flagSpec *spec.Flag) string {
	return "--" + flagSpec.Name
}

// missingRequiredArgs returns the required positional arguments of args that
// receive no value when tokenCount positional tokens are given and have no
// default. A slice or map argument takes every remaining token, so it ends the
// list.
func missingRequiredArgs(args []*spec.Arg, tokenCount int) []*spec.Arg {
	var missing []*spec.Arg

	for index, arg := range args {
		if index >= tokenCount && arg.Required && arg.Default == "" {
			missing = append(missing, arg)
		}

		if arg.IsSlice || arg.IsMap {
			break
		}
	}

	return missing
}

// missingFlagsError reports required flags with no value.
func missingFlagsError(cmdChain []*spec.Command, names []string) error {
	if len(names) == 1 {
		return usageErrorf(cmdChain, "flag %s is required", names[0])
	}

	return usageErrorf(cmdChain, "flags %s are required", joinNaturalList(names, "and"))
}

// missingOneOfError reports an exactly-one group with no supplied member.
func missingOneOfError(cmdChain []*spec.Command, names []string) error {
	return usageErrorf(cmdChain, "one of %s is required", joinNaturalList(names, "or"))
}

// missingArgsError reports required positional arguments with no value.
func missingArgsError(cmdChain []*spec.Command, missing []*spec.Arg) error {
	names := slicex.Map(missing, func(arg *spec.Arg) string { return arg.Name })

	if len(names) == 1 {
		return usageErrorf(cmdChain, "argument %s is required", names[0])
	}

	return usageErrorf(cmdChain, "arguments %s are required", joinNaturalList(names, "and"))
}

// missingInputsError reports the flags and exactly-one groups the command line
// left without a value: one error for all the flags and one for each group,
// plus one for the missing positional arguments when any flag or group is
// missing. It returns nil when only positional arguments are missing, and
// argResolver.resolve reports them. It reads only the state flag binding left, so
// it runs before any positional value is coerced.
func missingInputsError(cmdChain []*spec.Command, posTokens []string) error {
	flagNames, groups := missingFlagInputs(cmdChain)
	if len(flagNames) == 0 && len(groups) == 0 {
		return nil
	}

	var errs []error

	if len(flagNames) > 0 {
		errs = append(errs, missingFlagsError(cmdChain, flagNames))
	}

	for _, names := range groups {
		errs = append(errs, missingOneOfError(cmdChain, names))
	}

	if missing := missingRequiredArgs(cmdChain[len(cmdChain)-1].Args, len(posTokens)); len(missing) > 0 {
		errs = append(errs, missingArgsError(cmdChain, missing))
	}

	if len(errs) == 1 {
		return errs[0]
	}

	return errors.Join(errs...)
}

func resolveFlags(cmdChain []*spec.Command, cliValues map[*spec.Flag][]string, state *bindingState) error {
	for _, cmd := range cmdChain {
		for _, flagSpec := range cmd.Flags {
			// The synthesized feature map flag is already bound and validated
			// by resolveFeatureGates; binding it again would double the tier lookups,
			// parsing, and setValue work.
			if flagSpec == cmd.FeatureFlag {
				continue
			}

			binding := flagBinding{
				cmd:       cmd,
				cmdChain:  cmdChain,
				flagSpec:  flagSpec,
				cliValues: cliValues,
				state:     state,
			}
			if err := applyFlagValue(binding); err != nil {
				return err
			}
		}
	}

	return nil
}

// scanBuiltinRequest inspects the raw CLI flag values for builtin flag requests.
func scanBuiltinRequest(cliValues map[*spec.Flag][]string) builtinRequest {
	var request builtinRequest

	for flagSpec, values := range cliValues {
		if len(values) == 0 {
			continue
		}

		switch flagSpec {
		case spec.BuiltinHelpFlag:
			request.hasHelp = true
		case spec.BuiltinVersionFlag:
			request.hasVersion = true
		case spec.BuiltinWhyFlag:
			request.hasWhy = true
			request.whyValue = values[len(values)-1]
		case spec.BuiltinCompletionFlag:
			request.hasCompletion = true
			request.completionValue = values[len(values)-1]
		}
	}

	return request
}

func buildCompletionHelpCommand(cmdChain []*spec.Command, completionValue string, shells []string) (*spec.Command, error) {
	shell := completionValue
	if shell != "" {
		parsedShell, err := completion.ParseShell(shell)
		if err != nil {
			return nil, usageErrorFrom(cmdChain, err)
		}

		shell = string(parsedShell)
	}

	compCmd := spec.NewCompletionCommand("completion", spec.DefaultCompletionCommandHelp, nil, nil, false, shells)
	compCmd.IsCompletionFlag = true
	compCmd.Shell = shell
	compCmd.InheritBuiltinVisibilityFrom(cmdChain[0])

	if !compCmd.DisableHelp {
		compCmd.Flags = []*spec.Flag{spec.BuiltinHelpFlag}
	}

	return compCmd, nil
}

func buildBareCompletionHelpCommand(cmdChain []*spec.Command, shells []string) *spec.Command {
	compCmd := spec.NewCompletionCommand("completion", spec.DefaultCompletionCommandHelp, nil, nil, false, shells)
	compCmd.IsCompletionFlag = true
	compCmd.InheritBuiltinVisibilityFrom(cmdChain[0])

	if !compCmd.DisableHelp {
		compCmd.Flags = []*spec.Flag{spec.BuiltinHelpFlag}
	}

	return compCmd
}

func lookupEnv(flagSpec *spec.Flag) (string, string, bool) {
	for _, envVar := range flagSpec.EnvVars {
		if value, ok := os.LookupEnv(envVar); ok && value != "" {
			return value, envVar, true
		}
	}

	return "", "", false
}

func lookupConfig(flagSpec *spec.Flag, cmd *spec.Command, cmdChain []*spec.Command, state *bindingState) (configdata.Value, string, bool) {
	if state == nil {
		return configdata.Value{}, "", false
	}

	return lookupConfigValue(flagSpec, cmd, cmdChain, state.ConfigData)
}

// lookupConfigValue resolves a scalar config value stored under the flag's
// config key path (spec.ConfigKeyPath), shared by binding and provenance
// reporting.
func lookupConfigValue(flagSpec *spec.Flag, cmd *spec.Command, cmdChain []*spec.Command, data *configdata.Data) (configdata.Value, string, bool) {
	if data == nil || flagSpec.ConfigKey == "-" {
		return configdata.Value{}, "", false
	}

	key := spec.ConfigKeyPath(flagSpec, flagOwnerChain(cmdChain, cmd))
	if value, exists := data.ScalarValue(key); exists {
		return value, key, true
	}

	return configdata.Value{}, "", false
}

// lookupConfigMap resolves a map flag's config-tier per-file or per-call layers
// stored under the flag's config key path (spec.ConfigKeyPath).
func lookupConfigMap(flagSpec *spec.Flag, cmd *spec.Command, cmdChain []*spec.Command, state *bindingState) ([]map[string]configdata.Value, string, bool) {
	if state == nil || state.ConfigData == nil || flagSpec.ConfigKey == "-" {
		return nil, "", false
	}

	key := spec.ConfigKeyPath(flagSpec, flagOwnerChain(cmdChain, cmd))
	if len(state.ConfigData.Map(key)) > 0 {
		return state.ConfigData.MapLayers(key), key, true
	}

	return nil, "", false
}

// flagOwnerChain truncates cmdChain at the command that declares the flag, as
// spec.ConfigKeyPath expects, so lookup reads only the key owned by that
// command.
func flagOwnerChain(cmdChain []*spec.Command, cmd *spec.Command) []*spec.Command {
	if cmd == nil {
		return cmdChain
	}

	if index := slices.Index(cmdChain, cmd); index >= 0 {
		return cmdChain[:index+1]
	}

	return cmdChain
}

func validateXorGroups(xorGroups orderedFlagGroups, naming flagGroupNaming) error {
	return validateMutuallyExclusiveGroups(xorGroups, naming)
}

func validateOneOfGroups(oneOfGroups orderedFlagGroups, naming flagGroupNaming) error {
	return validateMutuallyExclusiveGroups(oneOfGroups, naming)
}

// validateMutuallyExclusiveGroups reports a group with more than one supplied
// member. The error takes the highest source among the supplied members, so a
// conflict involving a command-line member is a usage error and one built only
// from environment or configuration members is an input error.
func validateMutuallyExclusiveGroups(groups orderedFlagGroups, naming flagGroupNaming) error {
	for _, group := range groups.order {
		flags := groups.members[group]

		var (
			setFlags []string
			origins  []string
			source   ValueSource
		)

		for _, flag := range flags {
			target := flagStateOf(flag.Handle)
			if !target.Changed() {
				continue
			}

			setFlags = append(setFlags, naming.name(flag))
			source = max(source, target.Source())

			if from := naming.origin(flag); from != "" {
				origins = append(origins, from)
			}
		}

		if len(setFlags) > 1 {
			conflicting := strings.Join(setFlags, " and ")

			return &inputError{
				origin:  valueOrigin{source: source},
				origins: origins,
				msg:     fmt.Sprintf("flags %s are mutually exclusive", conflicting),
			}
		}
	}

	return nil
}

// validateAndGroups reports a partially supplied co-occurrence group. Members
// count from every source; the error takes the highest source among the
// supplied members, like validateMutuallyExclusiveGroups.
func validateAndGroups(andGroups orderedFlagGroups, naming flagGroupNaming) error {
	for _, group := range andGroups.order {
		flags := andGroups.members[group]

		var (
			setFlags   []string
			unsetFlags []string
			origins    []string
			source     ValueSource
		)

		for _, flag := range flags {
			target := flagStateOf(flag.Handle)
			if !target.Changed() {
				unsetFlags = append(unsetFlags, "--"+flag.Name)

				continue
			}

			setFlags = append(setFlags, naming.name(flag))
			source = max(source, target.Source())

			if from := naming.origin(flag); from != "" {
				origins = append(origins, from)
			}
		}

		if len(setFlags) > 0 && len(unsetFlags) > 0 {
			noun := cond.If(len(setFlags) == 1, "flag", "flags")
			setList := joinNaturalList(setFlags, "and")
			unsetList := joinNaturalList(unsetFlags, "and")

			return &inputError{
				origin:  valueOrigin{source: source},
				origins: origins,
				msg:     fmt.Sprintf("%s %s must be given together with %s", noun, setList, unsetList),
			}
		}
	}

	return nil
}

// validateFlagValueConstraint checks one flag's per-value constraints after
// binding. state attributes the value to its source.
func validateFlagValueConstraint(flagSpec *spec.Flag, state *bindingState) error {
	target := flagStateOf(flagSpec.Handle)
	if !target.IsSet() {
		return nil
	}

	value := target.getValue()
	check := valueCheck{field: flagSpec, origin: originOf(state.Origins, flagSpec, target.Source())}

	if flagSpec.IsMap {
		// A map merges keys from several sources, so its item count names no
		// single variable or key. Its error type follows the highest
		// contributing tier recorded on the container.
		check.origin = valueOrigin{source: check.origin.source}
	}

	constraints := state.constraints(flagSpec.Common(), state.EnumSpellings[flagSpec])
	if err := check.value(constraints, value); err != nil {
		return err
	}

	if state.EmptyRequired[flagSpec] {
		return check.invalid("empty value")
	}

	return nil
}

// validateFlagValueConstraints checks per-flag value constraints after binding.
// state attributes each value to its source (see [bindingState.Origins]), and a
// nil map attributes none. state.EnumSpellings holds the input text of enum
// values (see [bindingState.EnumSpellings]). state.EmptyRequired marks required
// flags whose winning value was empty.
func validateFlagValueConstraints(cmdChain []*spec.Command, state *bindingState) error {
	for _, cmd := range cmdChain {
		for _, flagSpec := range cmd.Flags {
			if flagSpec.Handle == nil {
				// Built-in command flags carry no container to validate.
				continue
			}

			if err := validateFlagValueConstraint(flagSpec, state); err != nil {
				return err
			}
		}
	}

	return nil
}

// validateFlagGroupConstraints checks xor, oneof, and co-occurrence groups
// after binding. naming spells command-line members as typed and attributes
// the other members to their origins.
func validateFlagGroupConstraints(cmdChain []*spec.Command, naming flagGroupNaming) error {
	for _, cmd := range cmdChain {
		xorGroups := collectFlagGroups(cmd.Flags, xorGroupName)
		oneOfGroups := collectFlagGroups(cmd.Flags, oneOfGroupName)
		andGroups := collectFlagGroups(cmd.Flags, andGroupName)

		if err := validateXorGroups(xorGroups, naming); err != nil {
			return err
		}

		if err := validateOneOfGroups(oneOfGroups, naming); err != nil {
			return err
		}

		if err := validateAndGroups(andGroups, naming); err != nil {
			return err
		}
	}

	return nil
}

// xorGroupName returns a flag's xor group name for collectFlagGroups.
func xorGroupName(flagSpec *spec.Flag) string { return flagSpec.XorGroup }

// oneOfGroupName returns a flag's oneof group name for collectFlagGroups.
func oneOfGroupName(flagSpec *spec.Flag) string { return flagSpec.OneOfGroup }

// andGroupName returns a flag's and group name for collectFlagGroups.
func andGroupName(flagSpec *spec.Flag) string { return flagSpec.AndGroup }

func handleUnexpectedPositional(cmdChain []*spec.Command, unexpected string) error {
	return usageErrorf(cmdChain, "unexpected argument %q", truncateForDisplay(unexpected))
}

// newUnknownCommandError reports input, which names no subcommand of cmd, with
// a suggestion from cmd's subcommands. Routing and the built-in help command
// share it, so "tool deplo" and "tool help deplo" report the same error.
func newUnknownCommandError(cmd *spec.Command, cmdChain []*spec.Command, input string) error {
	suggestion, feature := suggestSubcommand(cmd, input)

	return unknownCommandError(cmdChain, input, suggestion, feature)
}

// unknownFlagError reports token, already spelled with its dashes and truncated
// for display, as an unknown flag, with suggestion as the "did you mean"
// candidate when it is not empty and feature as its gating expression.
func unknownFlagError(cmdChain []*spec.Command, token, suggestion, feature string) *UsageError {
	return usageErrorf(cmdChain, "unknown flag %q", token).
		withSuggestion(suggestion, feature)
}

// unknownCommandError reports input as an unknown command, with suggestion as
// the "did you mean" candidate when it is not empty and feature as its gating
// expression.
func unknownCommandError(cmdChain []*spec.Command, input, suggestion, feature string) *UsageError {
	return usageErrorf(cmdChain, "unknown command %q", truncateForDisplay(input)).
		withSuggestion(suggestion, feature)
}

func suggestSubcommand(cmd *spec.Command, input string) (string, string) {
	if cmd == nil || len(cmd.Subcommands) == 0 {
		return "", ""
	}

	subNames := make([]string, 0, len(cmd.Subcommands))

	for _, subcommand := range cmd.Subcommands {
		if !subcommand.Hidden {
			subNames = append(subNames, subcommand.Name)
		}
	}

	suggestion := levenshtein.SuggestFor(input, subNames)
	if suggestion == "" || suggestion == input {
		return "", ""
	}

	for _, subcommand := range cmd.Subcommands {
		if subcommand.Name == suggestion {
			return suggestion, subcommand.Feature
		}
	}

	return suggestion, ""
}

// enumParser returns the parser of one enum value for a field of targetType,
// reading a slice field's values as its element type.
func enumParser(targetType reflect.Type, isSlice bool, parsers coerce.Registry, tags spec.FieldTags) func(string) (any, error) {
	return func(raw string) (any, error) {
		valueType := targetType
		if isSlice {
			valueType = valueType.Elem()
		}

		return parseTagValue(raw, valueType, parsers, tags)
	}
}

// parseTagValue decodes one tag value as an input of targetType, with the
// field's tags and an empty standard input, so a tag value never consumes the
// program's stdin. Schema build and the binder share it.
func parseTagValue(raw string, targetType reflect.Type, parsers coerce.Registry, tags spec.FieldTags) (any, error) {
	decodeContext := coerce.DecodeContext{Tags: tags, Stdin: strings.NewReader("")}

	return coerce.ScalarWith(raw, targetType, parsers, decodeContext)
}

// canonicalForm returns value's Canonical() text and true, finding a method
// declared on the value or on a pointer to it. It returns the text form and
// false when there is no such method or value is nil.
func canonicalForm(value any) (string, bool) {
	if value == nil {
		return stringx.Stringify(value), false
	}

	pointer := reflect.ValueOf(value)
	if pointer.Kind() != reflect.Pointer {
		pointer = reflect.New(pointer.Type())
		pointer.Elem().Set(reflect.ValueOf(value))
	}

	candidate := pointer.Interface()

	canonicalizer, ok := candidate.(Canonicalizer)
	if !ok || pointer.IsNil() {
		return stringx.Stringify(value), false
	}

	return canonicalizer.Canonical(), true
}

// checkValueRange checks a value against the bounds schema build parsed. A
// value with no order fails, because schema build accepts a range tag only on
// ordered types.
func checkValueRange(value any, rangeSpec *spec.Range) (string, bool) {
	bound, ordered := spec.RangeValue(reflect.ValueOf(value))
	if !ordered {
		return "has no comparable value", false
	}

	if rangeSpec.Contains(bound) {
		return "", true
	}

	return outOfRange(rangeSpec), false
}

// outOfRange says which values a range accepts.
func outOfRange(rangeSpec *spec.Range) string {
	switch {
	case rangeSpec.HasMin && rangeSpec.HasMax:
		return fmt.Sprintf(coerce.IntervalFormat, rangeSpec.MinStr, rangeSpec.MaxStr)
	case rangeSpec.HasMin:
		return "must be >= " + rangeSpec.MinStr
	default:
		return "must be <= " + rangeSpec.MaxStr
	}
}

// integerDecimal renders an integer value in base 10.
func integerDecimal(value reflect.Value) string {
	if value.CanInt() {
		return strconv.FormatInt(value.Int(), 10)
	}

	return strconv.FormatUint(value.Uint(), 10)
}

// checkCount checks a length or an item count against its len or items tag.
func checkCount(noun string, count int, rangeSpec *spec.Range) (string, bool) {
	if rangeSpec.Contains(spec.SignedBound(int64(count))) {
		return "", true
	}

	accepted := outOfRange(rangeSpec)
	if rangeSpec.Exact {
		accepted = "must be exactly " + rangeSpec.MinStr
	}

	return fmt.Sprintf("%s %d %s", noun, count, accepted), false
}

// callSelfValidator invokes SelfValidator on value, asserting both the direct
// interface and the pointer-receiver form on an addressable copy, mirroring
// how the coercion pipeline resolves TextUnmarshaler domain types.
func callSelfValidator(ctx context.Context, value any) error {
	if value == nil {
		return nil
	}

	if v, ok := value.(SelfValidator); ok {
		return v.Validate(ctx)
	}

	reflectedValue := reflect.ValueOf(value)
	if reflectedValue.CanAddr() {
		candidate := reflectedValue.Addr().Interface()
		if v, ok := candidate.(SelfValidator); ok {
			return v.Validate(ctx)
		}
	} else if reflectedValue.Kind() != reflect.Pointer && reflectedValue.IsValid() {
		valueType := reflectedValue.Type()
		if !reflect.PointerTo(valueType).Implements(reflect.TypeFor[SelfValidator]()) {
			return nil
		}

		ptr := reflect.New(valueType)
		ptr.Elem().Set(reflectedValue)

		candidate := ptr.Interface()
		if v, ok := candidate.(SelfValidator); ok {
			return v.Validate(ctx)
		}
	}

	return nil
}

// mapEntryOrigin returns a failing map entry's own recorded origin when the
// session recorded per-key provenance for the flag, so a config, environment
// or default entry is attributed to the source that set it. A whole-map
// failure, a command-line entry, and an unrecorded entry keep the map's
// whole-value origin, which for a command-line entry is bare (no from: line).
func mapEntryOrigin(session *Session, flagSpec *spec.Flag, failure customValueFailure, fallbackSource ValueSource) valueOrigin {
	var origins map[*spec.Flag]valueOrigin
	if session != nil {
		origins = session.flagOrigins
	}

	if failure.entry == nil || session == nil {
		return originOf(origins, flagSpec, fallbackSource)
	}

	provenance, ok := session.mapProvenance[flagSpec]
	if !ok {
		return originOf(origins, flagSpec, fallbackSource)
	}

	source, ok := provenance.sources[failure.lookupKey]
	if !ok {
		return originOf(origins, flagSpec, fallbackSource)
	}

	recordedOrigin := provenance.origins[failure.lookupKey]

	switch source {
	case SourceConfig:
		return configValueOrigin(provenance.configKey, recordedOrigin)
	case SourceEnv:
		return envValueOrigin(provenance.envName, recordedOrigin.Origin)
	case SourceDefault:
		return valueOrigin{source: SourceDefault, name: flagSpec.Default}
	default:
		return originOf(origins, flagSpec, fallbackSource)
	}
}

// validateCustomValues runs SelfValidator domain-type validation for every
// resolved flag and positional argument. It executes after the Session is
// constructed so validation observes the final value of the configuration
// cascade, with the context of the active invocation. Failures inherit the
// source that set the value. A map entry failure inherits the source that set
// that entry, and every other failure the value's source. Environment-,
// configuration-, and default-sourced values are input errors and carry the
// same origin as coercion errors.
func validateCustomValues(ctx context.Context, cmdChain []*spec.Command, session *Session) error {
	for _, cmd := range cmdChain {
		for _, flagSpec := range cmd.Flags {
			err := validateCustomValue(ctx, flagSpec, func(failure customValueFailure, source ValueSource) valueOrigin {
				return mapEntryOrigin(session, flagSpec, failure, source)
			})
			if err != nil {
				return err
			}
		}

		for _, arg := range cmd.Args {
			err := validateCustomValue(ctx, arg, func(_ customValueFailure, source ValueSource) valueOrigin {
				return valueOrigin{source: source}
			})
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// validateCustomValue validates one field's value. originOf returns the origin
// of a failure.
func validateCustomValue(ctx context.Context, field spec.Field, originOf func(customValueFailure, ValueSource) valueOrigin) error {
	target := flagStateOf(field.Common().Handle)
	if !target.IsSet() {
		return nil
	}

	failure := validateCustomValueTree(ctx, target.getValue())
	if failure.err == nil {
		return nil
	}

	return &inputError{
		field:  field,
		entry:  failure.entry,
		origin: originOf(failure, target.Source()),
		msg:    failure.err.Error(),
		cause:  failure.err,
	}
}

// validateCustomValueTree walks a resolved value like the constraint
// validators: maps validate as a whole and per entry in deterministic sorted
// key order, slices validate per element, and scalars validate directly. It
// returns the first failure.
func validateCustomValueTree(ctx context.Context, value any) customValueFailure {
	reflectedValue := reflect.ValueOf(value)
	if !reflectedValue.IsValid() {
		return customValueFailure{}
	}

	kind := reflectedValue.Kind()
	if !spec.IsCollection(reflectedValue.Type()) {
		kind = reflect.Invalid
	}

	switch kind {
	case reflect.Map:
		if err := callSelfValidator(ctx, value); err != nil {
			return customValueFailure{err: err}
		}

		if reflectedValue.Len() == 0 {
			return customValueFailure{}
		}

		strKeys := make([]string, 0, reflectedValue.Len())
		keyMap := make(map[string]reflect.Value, reflectedValue.Len())

		iter := reflectedValue.MapRange()
		for iter.Next() {
			key := iter.Key()
			keyStr := key.String()
			strKeys = append(strKeys, keyStr)
			keyMap[keyStr] = key
		}

		slices.Sort(strKeys)

		for _, keyStr := range strKeys {
			entry := reflectedValue.MapIndex(keyMap[keyStr]).Interface()
			if err := callSelfValidator(ctx, entry); err != nil {
				return customValueFailure{
					err:       err,
					entry:     &keyStr,
					lookupKey: stringx.Stringify(keyMap[keyStr].Interface()),
				}
			}
		}

	case reflect.Slice:
		for i := range reflectedValue.Len() {
			if err := callSelfValidator(ctx, reflectedValue.Index(i).Interface()); err != nil {
				return customValueFailure{err: err}
			}
		}

	default:
		if err := callSelfValidator(ctx, value); err != nil {
			return customValueFailure{err: err}
		}
	}

	return customValueFailure{}
}

func executeLifecycle(ctx context.Context, session *Session) error {
	cmdChain := session.cmdChain
	leaf := cmdChain[len(cmdChain)-1]
	leafTarget := getCmdTarget(leaf)

	runner, ok := leafTarget.(Runner)
	if !ok {
		return newNoRunnerError(leaf)
	}

	if leaf.IsBuiltin() {
		return runner.Run(ctx, session)
	}

	var (
		initialized []*spec.Command
		inFinally   bool
	)

	defer func() {
		if inFinally {
			return
		}

		if recovered := recover(); recovered != nil {
			finErrs := unwindFinally(ctx, session, initialized, nil, &panicError{value: recovered}, nil)
			writeFinallyErrors(session, nil, finErrs)

			panic(recovered)
		}
	}()

	runFinally := func(causeErr error) error {
		inFinally = true

		return combineFinallyErrors(causeErr, unwindFinally(ctx, session, initialized, causeErr, causeErr, nil))
	}

	// Run PreRun hooks top-down.
	for _, cmd := range cmdChain {
		if pre, ok := getCmdTarget(cmd).(PreRunner); ok {
			if err := pre.PreRun(ctx, session); err != nil {
				return runFinally(err)
			}
		}

		initialized = append(initialized, cmd)
	}

	if err := runner.Run(ctx, session); err != nil {
		return runFinally(err)
	}

	// Run PostRun hooks bottom-up only after Run succeeds.
	for _, cmd := range slices.Backward(initialized) {
		if post, ok := getCmdTarget(cmd).(PostRunner); ok {
			if err := post.PostRun(ctx, session); err != nil {
				return runFinally(err)
			}
		}
	}

	return runFinally(nil)
}

// unwindFinally runs [Finalizer.Finally] bottom-up for every initialized
// command by recursing over initialized from leaf to root. Each command runs
// once because executeLifecycle invokes unwindFinally at most once per run.
// Each hook receives argErr (causeErr on normal unwind, or a [*panicError]
// holding the latest panic value on a panic path) and executes inside its own
// deferred recover so a panicking hook's frames remain on the stack while
// ancestor hooks unwind, before writing any accumulated errors once and
// re-panicking directly from that defer.
func unwindFinally(
	ctx context.Context,
	session *Session,
	initialized []*spec.Command,
	causeErr error,
	argErr error,
	finErrs []error,
) []error {
	if len(initialized) == 0 {
		return finErrs
	}

	last := initialized[len(initialized)-1]
	rest := initialized[:len(initialized)-1]

	fin, ok := getCmdTarget(last).(Finalizer)
	if !ok {
		return unwindFinally(ctx, session, rest, causeErr, argErr, finErrs)
	}

	var hookErr error

	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				remainingErrs := unwindFinally(ctx, session, rest, causeErr, &panicError{value: recovered}, finErrs)
				writeFinallyErrors(session, causeErr, remainingErrs)

				panic(recovered)
			}
		}()

		hookErr = fin.Finally(ctx, session, argErr)
	}()

	if hookErr != nil {
		finErrs = append(finErrs, hookErr)
	}

	return unwindFinally(ctx, session, rest, causeErr, argErr, finErrs)
}

func writeFinallyErrors(session *Session, causeErr error, finErrs []error) {
	if err := combineFinallyErrors(causeErr, finErrs); err != nil {
		writeErrorMembers(session.Stderr(), session.appName, errorMembers(err))
	}
}

func combineFinallyErrors(causeErr error, finErrs []error) error {
	if len(finErrs) == 0 {
		return causeErr
	}

	if causeErr == nil {
		if len(finErrs) == 1 {
			return finErrs[0]
		}

		return &finallyError{primary: finErrs[0], suppressed: finErrs[1:]}
	}

	return &finallyError{primary: causeErr, suppressed: finErrs}
}

func getCmdTarget(cmd *spec.Command) any {
	if cmd.Handle != nil {
		return commandStateOf(cmd.Handle).innerValue()
	}

	return cmd.Target
}

// foldMapTiers merges a map flag's tiers (default, config, feature environment,
// combined environment, CLI) key by key, and a higher tier wins each key.
// featureEnv is the synthesized feature map's per-feature environment tier,
// folded between the configuration and combined environment tiers; it is nil
// for ordinary map flags. The config tier merges cascading files and document
// calls the same way, and the nearest source wins each key.
func foldMapTiers(binding flagBinding, featureEnv *mapTierInput, result *mapMergeResult) error {
	state := binding.state

	tiers, envName := binding.mapTiers(featureEnv)
	if !slices.ContainsFunc(tiers, func(tier mapTierInput) bool { return tier.has }) {
		return nil
	}

	result.envName = envName

	attachDotenvOrigins(tiers, state)

	fold := newMapFold(binding.flagSpec, state, result)

	for _, tier := range slices.Backward(tiers) {
		if !tier.has {
			continue
		}

		if err := fold.tier(tier); err != nil {
			return err
		}
	}

	if !result.hasValues {
		return nil
	}

	if result.highestTier == SourceConfig {
		result.highestOrigins = orderedConfigOrigins(state, fold.kept)
		result.highestConfig = singleConfigOriginValue(fold.kept)
	}

	result.merged = fold.merged.Interface()
	result.provenance = fold.provenance.sources
	result.origins = fold.provenance.origins
	result.recorded = fold.provenance.recording()

	return nil
}

// attachDotenvOrigins records the run's dotenv origins on each environment
// tier of a map merge, so env-tier keys are attributed to their .env file in
// per-key provenance.
func attachDotenvOrigins(tiers []mapTierInput, state *bindingState) {
	if state == nil || state.DotenvOrigins == nil {
		return
	}

	for index := range tiers {
		if tiers[index].source == SourceEnv {
			tiers[index].dotenvOrigins = state.DotenvOrigins
		}
	}
}

// orderedConfigOrigins lists the distinct origins contributing entries to a
// merged map, ordered by configuration load order (lowest to highest
// precedence). Origins absent from the recorded load order follow, sorted, so
// the detail stays deterministic when the tier has no origin order (e.g.
// completion-time resolution).
func orderedConfigOrigins(state *bindingState, entries map[string]configdata.Value) []string {
	present := make(map[string]bool, len(entries))

	for _, entry := range entries {
		if entry.Origin != "" {
			present[entry.Origin] = true
		}
	}

	if len(present) == 0 {
		return nil
	}

	var ordered []string

	if state != nil {
		for _, origin := range state.ConfigOrigins {
			if present[origin] {
				ordered = append(ordered, origin)
				delete(present, origin)
			}
		}
	}

	if len(present) > 0 {
		ordered = append(ordered, slices.Sorted(maps.Keys(present))...)
	}

	return ordered
}

// singleConfigOriginValue returns the shared configdata.Value when every entry
// in entries shares one non-empty SourceDetail() and Document flag, and the
// zero Value otherwise. A value position survives only when every entry has
// the same one, and a key position likewise, so an error about several
// entries never names one entry's position.
func singleConfigOriginValue(entries map[string]configdata.Value) configdata.Value {
	if len(entries) == 0 {
		return configdata.Value{}
	}

	var shared configdata.Value

	for _, entry := range entries {
		detail := entry.SourceDetail()
		if detail == "" {
			return configdata.Value{}
		}

		if shared.SourceDetail() == "" {
			shared = entry

			continue
		}

		if detail != shared.SourceDetail() || entry.Document != shared.Document {
			return configdata.Value{}
		}

		if entry.Line != shared.Line || entry.Column != shared.Column {
			shared.Line, shared.Column = 0, 0
		}

		if entry.KeyLine != shared.KeyLine || entry.KeyColumn != shared.KeyColumn {
			shared.KeyLine, shared.KeyColumn = 0, 0
		}
	}

	return shared
}

// joinNaturalList joins items as an English list with conjunction: "a",
// "a and b", "a, b and c".
func joinNaturalList(items []string, conjunction string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}

	return strings.Join(items[:len(items)-1], ", ") + " " + conjunction + " " + items[len(items)-1]
}
