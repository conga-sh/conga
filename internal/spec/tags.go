package spec

import (
	"encoding"
	"errors"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/conga-sh/conga/internal/casing"
	"github.com/conga-sh/conga/internal/cond"
	"github.com/conga-sh/conga/internal/container"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/intx"
	"github.com/conga-sh/conga/internal/slicex"
)

const (
	// RangeSigned compares bounds and values as int64: Bytes() int64
	// projections and signed integer underlying kinds.
	RangeSigned RangeDomain = iota

	// RangeUnsigned compares bounds and values as uint64: unsigned integer
	// underlying kinds.
	RangeUnsigned

	// RangeFloat compares bounds and values as float64: float underlying
	// kinds.
	RangeFloat
)

// RangeDomain selects the native comparison domain of a text-grammar range
// type. Bytes() int64 projections and signed integer kinds compare as int64,
// unsigned integer kinds as uint64, and float kinds as float64.
type RangeDomain uint8

// RangeBound is a range bound, or a value compared with one, in its native
// domain. Only the field that domain names is set.
type RangeBound struct {
	domain   RangeDomain
	signed   int64
	unsigned uint64
	float    float64
}

// AtLeast reports whether b is at least other, which must be in the same
// domain. It is false when either is NaN.
func (b RangeBound) AtLeast(other RangeBound) bool {
	switch b.domain {
	case RangeUnsigned:
		return b.unsigned >= other.unsigned
	case RangeFloat:
		return b.float >= other.float
	default:
		return b.signed >= other.signed
	}
}

// ParseRangeSpec parses a range tag value (min..max, min.., ..max, or exact).
func ParseRangeSpec(tag string) (*Range, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil, schemaError("range tag cannot be empty")
	}

	if strings.Contains(tag, "..") {
		parts := strings.Split(tag, "..")
		if len(parts) != 2 || strings.Contains(tag, "...") {
			return nil, schemaErrorf("invalid range syntax %q", tag).withNote("expected min..max, min.., or ..max")
		}

		minStr := strings.TrimSpace(parts[0])
		maxStr := strings.TrimSpace(parts[1])

		if minStr == "" && maxStr == "" {
			return nil, schemaErrorf("invalid range syntax %q", tag).withNote("at least one bound required")
		}

		spec := &Range{
			MinStr: minStr,
			MaxStr: maxStr,
			HasMin: minStr != "",
			HasMax: maxStr != "",
		}

		return spec, nil
	}

	return &Range{
		MinStr: tag,
		MaxStr: tag,
		HasMin: true,
		HasMax: true,
		Exact:  true,
	}, nil
}

// ValidateTextBounds checks each declared bound side with validate, which
// rejects a bound the field's tags don't accept (a decimal byte size under
// units:"binary"). The schema error keeps validate's error as its cause and
// takes its note and hint, falling back to its text as the note when it has
// none. An overflow has no fallback, because line 1 already says it. Schema
// build and the static analyzer share it, so both report the same
// diagnostic.
func ValidateTextBounds(rangeSpec *Range, boundKind string, validate func(string) error) error {
	if rangeSpec.HasMin {
		if err := validate(rangeSpec.MinStr); err != nil {
			return boundError(boundKind, "min", rangeSpec.MinStr, err)
		}
	}

	if rangeSpec.HasMax {
		if err := validate(rangeSpec.MaxStr); err != nil {
			return boundError(boundKind, "max", rangeSpec.MaxStr, err)
		}
	}

	return nil
}

// FloatBoundParser returns the range-bound parser for a float of bitSize bits
// (32 or 64). A float32 bound parses at float32 precision and widens to
// float64 the same way a float32 value does, so a value equal to its bound
// compares equal; a bound outside the float32 range fails to parse. Schema
// build, the binder, and conga-lint share it.
func FloatBoundParser(bitSize int) func(string) (RangeBound, error) {
	return func(raw string) (RangeBound, error) {
		value, err := strconv.ParseFloat(raw, bitSize)

		return RangeBound{domain: RangeFloat, float: value}, err
	}
}

// IntegerBoundParser returns the range-bound parser for a signed integer of
// bitSize bits. A bound parses at the field's width, as a float bound does, so
// a bound wider than the field's type fails with an out-of-range error. Schema
// build and conga-lint share it.
func IntegerBoundParser(bitSize int) func(string) (RangeBound, error) {
	return func(raw string) (RangeBound, error) {
		value, err := intx.ParseInt(raw, bitSize)

		return SignedBound(value), err
	}
}

// UnsignedBoundParser returns the range-bound parser for an unsigned integer of
// bitSize bits; see [IntegerBoundParser].
func UnsignedBoundParser(bitSize int) func(string) (RangeBound, error) {
	return func(raw string) (RangeBound, error) {
		value, err := intx.ParseUint(raw, bitSize)

		return RangeBound{domain: RangeUnsigned, unsigned: value}, err
	}
}

// SignedBound returns value as a bound in the signed domain.
func SignedBound(value int64) RangeBound {
	return RangeBound{domain: RangeSigned, signed: value}
}

// RangeValue returns a decoded value in the domain its type's bounds use:
// Bytes() for a text type that has it, and its number otherwise. ok is false
// for a value with no order, including a nil pointer.
func RangeValue(value reflect.Value) (RangeBound, bool) {
	value = reflect.Indirect(value)
	if !value.IsValid() {
		return RangeBound{}, false
	}

	pointerType := reflect.PointerTo(value.Type())
	if pointerType.Implements(reflect.TypeFor[encoding.TextUnmarshaler]()) && pointerType.Implements(reflect.TypeFor[byteSizer]()) {
		pointer := reflect.New(value.Type())
		pointer.Elem().Set(value)

		candidate := pointer.Interface()

		return SignedBound(candidate.(byteSizer).Bytes()), true //nolint:errcheck,forcetypeassert // Implements checked it
	}

	switch {
	case value.CanInt():
		return SignedBound(value.Int()), true
	case value.CanUint():
		return RangeBound{domain: RangeUnsigned, unsigned: value.Uint()}, true
	case value.CanFloat():
		return RangeBound{domain: RangeFloat, float: value.Float()}, true
	default:
		return RangeBound{}, false
	}
}

// ValidateScalarRange parses the min/max bounds of rangeSpec with parse and
// checks their order. typeName is the basic type of the field ("int8",
// "uint16", "float32"): a bound that fails to parse reports it, with the parse
// error as its cause. It is for numeric kinds. Text types check their bounds
// through [ValidateTextRange] or [ValidateDurationRange].
func ValidateScalarRange(rangeSpec *Range, typeName string, parse func(string) (RangeBound, error)) error {
	return validateRange(rangeSpec, typeName, "", parse, scalarBoundError)
}

// ValidateTextRange parses the min/max bounds of a text type's range with parse
// and checks their order. boundKind names the type in messages ("byte size",
// "value"). A bound that fails to parse gets the parse error as its cause and
// the parser's note, or its text when it has none. A parser error that
// unwraps to strconv.ErrRange reports the bound as out of range, with only
// the parser's note, because line 1 already says it.
func ValidateTextRange(rangeSpec *Range, boundKind string, parse func(string) (RangeBound, error)) error {
	return validateRange(rangeSpec, boundKind, "", parse, boundError)
}

// ValidateDurationRange parses the min/max bounds of a time.Duration range and
// checks their order. A bound that overflows a time.Duration is out of range
// and carries the limit as its note. Any other failure (a unit error such as
// "1x") has no note.
func ValidateDurationRange(rangeSpec *Range) error {
	parse := func(raw string) (RangeBound, error) {
		value, err := time.ParseDuration(raw)

		return SignedBound(int64(value)), err
	}

	return validateRange(rangeSpec, "duration", "", parse, durationBoundError)
}

// ValidateCountRangeSpec validates len/items range bounds as non-negative integers.
func ValidateCountRangeSpec(spec *Range, tagName string) error {
	if spec == nil {
		return nil
	}

	return validateRange(spec, tagName, tagName+" ", parseCountBound, countBoundError)
}

// ParseStrictBoolTag parses a strict boolean struct tag: absence is reported
// via the present flag (value false), "" (bare presence) and "true" map to
// true, "false" maps to false, and any other value is a schema error.
// Security-adjacent tags must not fail silently, so a typo (e.g. safe:"ture")
// surfaces at schema build instead of silently inverting the tag's intent.
func ParseStrictBoolTag(tag reflect.StructTag, key string) (bool, bool, error) {
	raw, ok := tag.Lookup(key)
	if !ok {
		return false, false, nil
	}

	switch raw {
	case "", "true":
		return true, true, nil
	case "false":
		return false, true, nil
	default:
		return false, true, schemaErrorf(`tag %q expects "true" or "false", got %q`, key, raw)
	}
}

// ParseGlobPatterns splits a comma-separated glob tag value into trimmed
// patterns and validates each one: empty elements, path separators, and
// malformed filepath.Match syntax are rejected at schema build. Patterns
// match file names (not paths) during completion traversal, so a
// wildcard-free pattern such as "Makefile" matches that literal name.
// Errors return a *SchemaError.
func ParseGlobPatterns(value string) ([]string, error) {
	elements := strings.Split(value, ",")
	for _, element := range elements {
		if strings.TrimSpace(element) == "" {
			return nil, schemaError("empty glob pattern element").withNote(`expected comma-separated patterns like "Makefile,Dockerfile" or "*.yaml"`)
		}
	}

	patterns := slicex.Map(elements, strings.TrimSpace)

	for _, pattern := range patterns {
		if strings.ContainsAny(pattern, `/\`) {
			return nil, schemaErrorf("glob pattern %q must not contain path separators", pattern).
				withNote("patterns match file names during completion traversal")
		}

		if _, err := filepath.Match(pattern, ""); err != nil {
			return nil, schemaErrorf("glob pattern %q is malformed: %s", pattern, err).withCause(err)
		}
	}

	return patterns, nil
}

// SplitTagList splits a comma-separated struct tag value into trimmed entries.
func SplitTagList(tag reflect.StructTag, key string) []string {
	value := tag.Get(key)
	if value == "" {
		return nil
	}

	return slicex.SplitAndTrim(value, ",")
}

// ParseSummaryTag validates and returns the summary tag, falling back to
// defaultSummary when the tag is absent.
func ParseSummaryTag(tag reflect.StructTag, defaultSummary string) (string, error) {
	summaryTag, hasSummary := tag.Lookup("summary")
	if !hasSummary {
		return defaultSummary, nil
	}

	trimmed := strings.TrimSpace(summaryTag)
	if trimmed == "" {
		return "", schemaError(`tag "summary" cannot be empty`)
	}

	if strings.ContainsAny(summaryTag, "\r\n") {
		return "", schemaError(`tag "summary" must be a single line without newlines`)
	}

	return trimmed, nil
}

// TextRangeDomain reports whether elemType carries range bounds through its own
// encoding.TextUnmarshaler grammar, and which native domain compares it. Bound
// parsing reads every bound into a fresh instance via UnmarshalText, so the
// type's own grammar is the single source of truth; boundKind names the kind in
// parse-error messages ("byte size" for Bytes() int64 projections, "value" for
// numeric-underlying dialects). Pointer element types and types without an
// ordered projection are rejected.
func TextRangeDomain(elemType reflect.Type) (RangeDomain, string, bool) {
	if elemType == nil || elemType.Kind() == reflect.Pointer {
		return 0, "", false
	}

	pointerType := reflect.PointerTo(elemType)
	if !pointerType.Implements(reflect.TypeFor[encoding.TextUnmarshaler]()) {
		return 0, "", false
	}

	if pointerType.Implements(reflect.TypeFor[byteSizer]()) {
		return RangeSigned, "byte size", true
	}

	switch elemType.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return RangeSigned, "value", true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return RangeUnsigned, "value", true
	case reflect.Float32, reflect.Float64:
		return RangeFloat, "value", true
	default:
		return 0, "", false
	}
}

// ResolveFlagEnvVars resolves a flag field's environment variable names the
// way the schema builder does: an explicit env tag names the variables,
// env:"-" excludes them, and an untagged field derives one variable from
// envPrefix (<PREFIX>_<UPPER_SNAKE(flag name)>, with the trailing underscore
// normalized). A ConfigFile field passes "config" as its flag name, so its
// derived variable is <PREFIX>_CONFIG. The second result reports the
// exclusion. The static analyzer shares it as the single source of truth for
// derived variable names.
func ResolveFlagEnvVars(tag reflect.StructTag, flagName string, envPrefix string) ([]string, bool) {
	if envTag, ok := tag.Lookup("env"); ok {
		if strings.TrimSpace(envTag) == "-" {
			return nil, true
		}

		vars := SplitTagList(tag, "env")
		if len(vars) > 0 {
			return vars, false
		}
	}

	if envPrefix != "" {
		if !strings.HasSuffix(envPrefix, "_") {
			envPrefix += "_"
		}

		return []string{envPrefix + casing.UpperSnake(flagName)}, false
	}

	return nil, false
}

// FeatureFieldDeclaresEnv reports whether a feature field's env tag names at
// least one environment variable. A missing tag, env:"-", and an empty tag
// are absence, so they never conflict with a combined-map container.
func FeatureFieldDeclaresEnv(tag reflect.StructTag) bool {
	envTag, ok := tag.Lookup("env")
	if !ok || strings.TrimSpace(envTag) == "-" {
		return false
	}

	return len(SplitTagList(tag, "env")) > 0
}

// ParseFlagShort returns the rune declared by a flag's short tag, or 0 when the
// tag is absent or empty (a present-but-empty `short` value fails validation
// before this rule runs). It is the shared decoding rule for the runtime schema builder
// and the static analyzer, so both see the same rune when deciding whether a
// user-declared short collides with a built-in one.
func ParseFlagShort(tag reflect.StructTag) rune {
	return extractFlagShort(tag)
}

// DefaultArgName returns the positional-argument display name used in usage
// syntax and diagnostics: the name tag when present, else the angle-bracketed
// kebab-case struct field name. The runtime schema builder and the static
// analyzer share it as the single source of truth.
func DefaultArgName(fieldName string, tag reflect.StructTag) string {
	return cond.SetOrDefaultFunc(tag.Get("name"), func() string {
		return "<" + casing.Kebab(fieldName) + ">"
	})
}

// byteSizer is the ordered projection of a text type that counts bytes.
type byteSizer interface{ Bytes() int64 }

type flagKindInfo struct {
	targetType  reflect.Type
	isBool      bool
	isSlice     bool
	isMap       bool
	isCounter   bool
	isNegatable bool
	sep         string
}

// Contains reports whether value is within the bounds schema build parsed.
func (r *Range) Contains(value RangeBound) bool {
	return (!r.HasMin || value.AtLeast(r.Min)) && (!r.HasMax || r.Max.AtLeast(value))
}

// parseCountBound parses a len or items bound: a non-negative integer in the
// integer syntax that fits an int.
func parseCountBound(raw string) (RangeBound, error) {
	value, err := intx.ParseUint(raw, strconv.IntSize-1)

	return SignedBound(int64(value)), err //nolint:gosec // parsed with bitSize strconv.IntSize-1, so the value fits int
}

// validateRange parses the min/max bounds of rangeSpec with parse, stores them
// in Min and Max, checks their order, and builds parse failures with
// buildError.
func validateRange(rangeSpec *Range, boundKind, orderPrefix string, parse func(string) (RangeBound, error), buildError func(boundKind, side, raw string, err error) *SchemaError) error {
	if rangeSpec.HasMin {
		value, err := parse(rangeSpec.MinStr)
		if err != nil {
			return buildError(boundKind, "min", rangeSpec.MinStr, err)
		}

		if !value.AtLeast(value) {
			return nanBoundError("min", rangeSpec.MinStr)
		}

		rangeSpec.Min = value
	}

	if rangeSpec.HasMax {
		value, err := parse(rangeSpec.MaxStr)
		if err != nil {
			return buildError(boundKind, "max", rangeSpec.MaxStr, err)
		}

		if !value.AtLeast(value) {
			return nanBoundError("max", rangeSpec.MaxStr)
		}

		rangeSpec.Max = value
	}

	if rangeSpec.HasMin && rangeSpec.HasMax && !rangeSpec.Max.AtLeast(rangeSpec.Min) {
		return schemaErrorf("%smin bound %q cannot be greater than max bound %q", orderPrefix, rangeSpec.MinStr, rangeSpec.MaxStr)
	}

	return nil
}

// scalarBoundError reports a numeric range bound its parser rejected, naming
// the field's basic type, with the parse error as its cause. The note is the
// cause's, such as the integer syntax's leading-zero note.
func scalarBoundError(typeName, side, raw string, err error) *SchemaError {
	if errors.Is(err, strconv.ErrRange) {
		return schemaErrorf("range %s bound %q is out of range for %s", side, raw, typeName).withCause(err)
	}

	return schemaErrorf("range %s bound %q is not a valid %s", side, raw, typeName).withCause(err)
}

// boundError reports a range bound a text type's parser rejected, with the
// parser as its cause. A parser error that unwraps to strconv.ErrRange makes the
// bound "out of range" instead of invalid. The note is the parser's. A parser
// without one gets its error text as the note, except on overflow, where line 1
// already says it.
func boundError(boundKind, side, raw string, err error) *SchemaError {
	overflow := errors.Is(err, strconv.ErrRange)

	var boundErr *SchemaError
	if overflow {
		boundErr = schemaErrorf("%s %s bound %q is out of range", boundKind, side, raw).withCause(err)
	} else {
		boundErr = schemaErrorf("invalid %s %s bound %q", boundKind, side, raw).withCause(err)
	}

	if errlines.Note(err) == "" && !overflow {
		return boundErr.withNote(err.Error())
	}

	return boundErr
}

// durationBoundError reports a duration range bound time.ParseDuration
// rejected. A bound that overflows is out of range, with the overflow error as
// its cause, which supplies the limit as the note. Any other failure has no
// note.
func durationBoundError(boundKind, side, raw string, err error) *SchemaError {
	if overflow := DurationOverflow(raw); overflow != nil {
		return schemaErrorf("%s %s bound %q is out of range", boundKind, side, raw).withCause(overflow)
	}

	return schemaErrorf("invalid %s %s bound %q", boundKind, side, raw).withCause(err)
}

// countBoundError reports an invalid len or items bound. A bound beyond int is
// out of range for int. A leading zero gets the integer syntax's note. Any
// other failure says what a bound must be.
func countBoundError(tagName, side, raw string, err error) *SchemaError {
	if errors.Is(err, strconv.ErrRange) {
		return schemaErrorf("%s %s bound %q is out of range for int", tagName, side, raw).withCause(err)
	}

	boundErr := schemaErrorf("invalid %s %s bound %q", tagName, side, raw).withCause(err)
	if errlines.Note(err) == "" {
		return boundErr.withNote("must be a non-negative integer")
	}

	return boundErr
}

// nanBoundError reports a range bound a parser accepted as NaN, which no
// range includes.
func nanBoundError(side, raw string) *SchemaError {
	return schemaErrorf("range %s bound %q is not a number", side, raw)
}

func parseStructTagKeys(tag reflect.StructTag) ([]string, error) {
	var keys []string

	tagStr := string(tag)

	for tagStr != "" {
		tagStr = strings.TrimLeft(tagStr, " ")
		if tagStr == "" {
			break
		}

		key, remaining, err := scanTagKey(tagStr, tag)
		if err != nil {
			return nil, err
		}

		_, remaining, err = scanTagValue(remaining, tag)
		if err != nil {
			return nil, err
		}

		keys = append(keys, key)
		tagStr = remaining
	}

	return keys, nil
}

func scanTagKey(tagStr string, fullTag reflect.StructTag) (string, string, error) {
	i := 0
	for i < len(tagStr) && tagStr[i] > ' ' && tagStr[i] != ':' && tagStr[i] != '"' && tagStr[i] != 0x7f {
		i++
	}

	if i == 0 || i >= len(tagStr) || tagStr[i] != ':' {
		return "", "", schemaErrorf("malformed struct tag %q", fullTag)
	}

	key := tagStr[:i]
	remaining := tagStr[i+1:]

	return key, remaining, nil
}

func scanTagValue(tagStr string, fullTag reflect.StructTag) (string, string, error) {
	if tagStr == "" || tagStr[0] != '"' {
		return "", "", schemaErrorf("malformed struct tag %q", fullTag)
	}

	tagStr = tagStr[1:]
	i := 0

	for i < len(tagStr) && tagStr[i] != '"' {
		if tagStr[i] == '\\' {
			i++
		}

		i++
	}

	if i >= len(tagStr) {
		return "", "", schemaErrorf("malformed struct tag %q", fullTag)
	}

	value := tagStr[:i]
	remaining := tagStr[i+1:]

	return value, remaining, nil
}

func extractFlagKindInfo(structField reflect.StructField, classification container.Classification) flagKindInfo {
	isCounter := classification.Kind == container.KindCounter

	innerType := extractGenericType(structField.Type)
	if isCounter {
		innerType = reflect.TypeFor[int]()
	}

	isMap := isMapCollection(innerType)
	isSlice := isSliceCollection(innerType)
	isBool := innerType.Kind() == reflect.Bool
	isNegatable := isBool && strictBoolTag(structField.Tag, "negatable")

	sep, sepFound := structField.Tag.Lookup("sep")
	if !sepFound {
		sep = ","
	}

	return flagKindInfo{
		targetType:  innerType,
		isBool:      isBool,
		isSlice:     isSlice,
		isMap:       isMap,
		isCounter:   isCounter,
		isNegatable: isNegatable,
		sep:         sep,
	}
}

func parseFlagSpec(structField reflect.StructField, flagHandle any, classification container.Classification, fieldTags FieldTags, opts *Options) (*Flag, error) {
	kindInfo := extractFlagKindInfo(structField, classification)

	if kindInfo.isCounter {
		if err := ValidateCounterTags(structField.Tag); err != nil {
			return nil, err
		}
	}

	name := extractFlagName(structField)
	envVars, _ := ResolveFlagEnvVars(structField.Tag, name, opts.EnvPrefix)

	safe, safePresent, err := ParseStrictBoolTag(structField.Tag, "safe")
	if err != nil {
		return nil, err
	}

	if !safePresent {
		safe = kindInfo.isBool || kindInfo.isCounter
	}

	input, err := parseInput(structField.Tag, kindInfo, fieldTags, envVars, opts)
	if err != nil {
		return nil, err
	}

	feature, err := parseTagFeature(structField.Tag, classification.Required, opts)
	if err != nil {
		return nil, err
	}

	input.Bootstrap, err = parseBootstrapField(structField.Tag, input.TargetType, feature, opts)
	if err != nil {
		return nil, err
	}

	input.Name = name
	input.Required = classification.Required
	input.Handle = flagHandle

	configKey := structField.Tag.Get("config")
	if input.Bootstrap {
		// Bootstrap fields are read before config files load, so they carry
		// no config key. The conflict check guarantees no other config tag
		// reaches here.
		configKey = "-"
	}

	return &Flag{
		Input:       input,
		Short:       extractFlagShort(structField.Tag),
		Aliases:     SplitTagList(structField.Tag, "aliases"),
		EnvVars:     envVars,
		ConfigKey:   configKey,
		XorGroup:    structField.Tag.Get("xor"),
		AndGroup:    structField.Tag.Get("and"),
		OneOfGroup:  structField.Tag.Get("oneof"),
		Placeholder: structField.Tag.Get("placeholder"),
		Section:     structField.Tag.Get("section"),
		Hidden:      strictBoolTag(structField.Tag, "hidden"),
		Safe:        safe,
		Deprecated:  structField.Tag.Get("deprecated"),
		Feature:     feature,
		IsBool:      kindInfo.isBool,
		IsCounter:   kindInfo.isCounter,
		IsNegatable: kindInfo.isNegatable,

		// The hook dereferences, so the answer covers a pointer to the reader
		// type at every level the walk visits (value, slice element, map key,
		// and map element). The binder consumes this precomputed field, so
		// nothing in the binder re-tests the pointer type.
		ReadsWhileParsing: opts.ReadsWhileParsing != nil && bootstrapReadsWhileParsing(kindInfo.targetType, func(targetType reflect.Type) bool {
			return opts.ReadsWhileParsing(DerefType(targetType))
		}),
	}, nil
}

// parseInput reads the tags a flag and a positional argument share. envVars
// fills the {{env}} help variable and is empty for an argument.
func parseInput(tag reflect.StructTag, info flagKindInfo, fieldTags FieldTags, envVars []string, opts *Options) (Input, error) {
	enumValues := SplitTagList(tag, "enum")

	rangeSpec, lenSpec, itemsSpec, err := parseValidationSpecs(tag, info.targetType, fieldTags, opts)
	if err != nil {
		return Input{}, err
	}

	integerEnum, err := parseEnumValues(enumValues, info.targetType, fieldTags, opts)
	if err != nil {
		return Input{}, err
	}

	helpValues := helpVarValuesFor(rangeSpec, lenSpec, itemsSpec, enumValues, tag.Get("default"), envVars)

	helpText, referenced, err := interpolateHelp(tag.Get("help"), helpValues)
	if err != nil {
		return Input{}, err
	}

	predictor, err := parsePredictorSpec(tag, info.targetType, info.isBool, fieldTags, opts)
	if err != nil {
		return Input{}, err
	}

	return Input{
		Default:     tag.Get("default"),
		Help:        helpText,
		HelpVars:    referenced,
		Enum:        enumValues,
		IntegerEnum: integerEnum,
		Range:       rangeSpec,
		Len:         lenSpec,
		Items:       itemsSpec,
		// The enumhint tag's "-" value was validated by ValidateFieldTags before
		// parsing; presence alone opts the field out of the enum hint.
		EnumHintHidden:   hasTag(tag, "enumhint"),
		Sep:              info.sep,
		IsSlice:          info.isSlice,
		IsMap:            info.isMap,
		Predictor:        predictor,
		TargetType:       info.targetType,
		RegisteredParser: hasRegisteredParser(info, opts),
	}, nil
}

// parseBootstrapField validates and reports the bootstrap tag for a flag or
// positional argument. Bootstrap fields must have a pure scalar shape and may
// only be declared under a command that implements Bootstrapper; feature-gated
// bootstrap inputs are rejected because the bootstrap pass runs before feature
// gates resolve.
func parseBootstrapField(tag reflect.StructTag, targetType reflect.Type, feature string, opts *Options) (bool, error) {
	bootstrap, err := parseBootstrapTag(tag, feature, opts)
	if err != nil || !bootstrap {
		return bootstrap, err
	}

	if opts.ReadsWhileParsing != nil && bootstrapReadsWhileParsing(targetType, opts.ReadsWhileParsing) {
		return false, BootstrapReadsWhileParsingError()
	}

	if !isBootstrapType(targetType) {
		return false, BootstrapFieldTypeError()
	}

	return true, nil
}

// bootstrapReadsWhileParsing reports whether targetType, or the element or
// key type of a slice or map, reads its input while parsing.
func bootstrapReadsWhileParsing(targetType reflect.Type, readsWhileParsing func(reflect.Type) bool) bool {
	if targetType == nil {
		return false
	}

	if readsWhileParsing(targetType) {
		return true
	}

	if !IsCollection(targetType) {
		return false
	}

	switch targetType.Kind() {
	case reflect.Slice:
		return readsWhileParsing(targetType.Elem())
	case reflect.Map:
		return readsWhileParsing(targetType.Key()) || readsWhileParsing(targetType.Elem())
	default:
		return false
	}
}

// parseBootstrapTag validates the bootstrap tag's Bootstrapper requirement and
// feature exclusion without checking the field's value shape.
func parseBootstrapTag(tag reflect.StructTag, feature string, opts *Options) (bool, error) {
	bootstrap, _, err := ParseStrictBoolTag(tag, "bootstrap")
	if err != nil || !bootstrap {
		return false, err
	}

	if opts == nil || !opts.HasBootstrapper {
		return false, BootstrapRequiresBootstrapperError()
	}

	if feature != "" {
		return false, BootstrapFeatureConflictError()
	}

	return true, nil
}

// isBootstrapType reports whether targetType is a scalar kind or a slice/map
// whose keys and elements are recursively scalar. Structs such as File and
// FileContent are rejected so the bootstrap phase cannot perform I/O that the
// normal binding pass would repeat.
func isBootstrapType(targetType reflect.Type) bool {
	return isBootstrapTypeVisiting(targetType, make(map[reflect.Type]bool))
}

// isBootstrapTypeVisiting walks container types while tracking the types on
// the current recursion path, rejecting self-referential slice and map shapes
// instead of recursing until the stack overflows.
func isBootstrapTypeVisiting(targetType reflect.Type, visiting map[reflect.Type]bool) bool {
	if targetType == nil {
		return false
	}

	switch targetType.Kind() {
	case reflect.Bool, reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	case reflect.Slice, reflect.Map:
	default:
		return false
	}

	if visiting[targetType] {
		return false
	}

	visiting[targetType] = true
	defer delete(visiting, targetType)

	if targetType.Kind() == reflect.Slice {
		return isBootstrapTypeVisiting(targetType.Elem(), visiting)
	}

	return isBootstrapTypeVisiting(targetType.Key(), visiting) &&
		isBootstrapTypeVisiting(targetType.Elem(), visiting)
}

func parseTagFeature(tag reflect.StructTag, required bool, opts *Options) (string, error) {
	raw := tag.Get("feature")
	if raw == "" {
		return "", nil
	}

	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}

	if opts.ParseFeatureTag == nil {
		return "", FeatureTagRequiresEnableError()
	}

	return opts.ParseFeatureTag(raw, required)
}

func extractFlagName(structField reflect.StructField) string {
	name := structField.Tag.Get("name")
	if name != "" {
		return name
	}

	return casing.Kebab(leafFieldName(structField))
}

func extractFlagShort(structTag reflect.StructTag) rune {
	if shortTag := structTag.Get("short"); shortTag != "" {
		shortRune, _ := utf8.DecodeRuneInString(shortTag)

		return shortRune
	}

	return 0
}

func parseValidationSpecs(structTag reflect.StructTag, targetType reflect.Type, fieldTags FieldTags, opts *Options) (*Range, *Range, *Range, error) {
	var (
		rangeSpec *Range
		lenSpec   *Range
		itemsSpec *Range
	)

	if rangeTag := structTag.Get("range"); rangeTag != "" {
		spec, err := ParseRangeSpec(rangeTag)
		if err != nil {
			return nil, nil, nil, err
		}

		if err := validateRangeSpec(spec, targetType, fieldTags, opts); err != nil {
			return nil, nil, nil, err
		}

		rangeSpec = spec
	}

	if lenTag := structTag.Get("len"); lenTag != "" {
		spec, err := ParseRangeSpec(lenTag)
		if err != nil {
			return nil, nil, nil, err
		}

		if err := ValidateCountRangeSpec(spec, "len"); err != nil {
			return nil, nil, nil, err
		}

		lenSpec = spec
	}

	if itemsTag := structTag.Get("items"); itemsTag != "" {
		spec, err := ParseRangeSpec(itemsTag)
		if err != nil {
			return nil, nil, nil, err
		}

		if err := ValidateCountRangeSpec(spec, "items"); err != nil {
			return nil, nil, nil, err
		}

		itemsSpec = spec
	}

	return rangeSpec, lenSpec, itemsSpec, nil
}

// validateRangeSpec is the runtime counterpart of the analyzer's
// validateRangeBounds: numeric element kinds get their bounds parsed, the
// duration type gets duration bounds, text-grammar types get their own
// UnmarshalText grammar, and any other type is rejected. fieldTags and opts
// feed the optional tag-aware bound validator (see Options.ValidateTextRangeBound)
// so domain types can enforce their own tag constraints on range bounds.
func validateRangeSpec(rangeSpec *Range, targetType reflect.Type, fieldTags FieldTags, opts *Options) error {
	if rangeSpec == nil || targetType == nil {
		return nil
	}

	elemType := targetType
	if isSliceCollection(elemType) {
		elemType = elemType.Elem()
	}

	if elemType == reflect.TypeFor[time.Duration]() {
		return ValidateDurationRange(rangeSpec)
	}

	if _, boundKind, ok := TextRangeDomain(elemType); ok {
		if validator := boundValidatorOf(opts); validator != nil {
			if err := validateTaggedTextBounds(rangeSpec, boundKind, elemType, fieldTags, validator); err != nil {
				return err
			}
		}

		return ValidateTextRange(rangeSpec, boundKind, textBoundParser(elemType))
	}

	switch elemType.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return ValidateScalarRange(rangeSpec, elemType.Kind().String(), IntegerBoundParser(elemType.Bits()))

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return ValidateScalarRange(rangeSpec, elemType.Kind().String(), UnsignedBoundParser(elemType.Bits()))

	case reflect.Float32, reflect.Float64:
		return ValidateScalarRange(rangeSpec, elemType.Kind().String(), FloatBoundParser(elemType.Bits()))

	default:
		return RangeUnsupportedTypeError(elemType.String())
	}
}

// validateTaggedTextBounds runs the caller-supplied tag-aware bound validator
// over the declared bound sides through [ValidateTextBounds].
func validateTaggedTextBounds(rangeSpec *Range, boundKind string, elemType reflect.Type, fieldTags FieldTags, validate func(reflect.Type, FieldTags, string) error) error {
	return ValidateTextBounds(rangeSpec, boundKind, func(raw string) error {
		return validate(elemType, fieldTags, raw)
	})
}

func boundValidatorOf(opts *Options) func(reflect.Type, FieldTags, string) error {
	if opts != nil {
		return opts.ValidateTextRangeBound
	}

	return nil
}

// textBoundParser returns the parser that reads a bound through elemType's
// UnmarshalText.
func textBoundParser(elemType reflect.Type) func(string) (RangeBound, error) {
	return func(raw string) (RangeBound, error) {
		instance := reflect.New(elemType)
		candidate := instance.Interface()

		unmarshaler, ok := candidate.(encoding.TextUnmarshaler)
		if !ok {
			return RangeBound{}, schemaErrorf("range type %s does not implement encoding.TextUnmarshaler", elemType)
		}

		if err := unmarshaler.UnmarshalText([]byte(raw)); err != nil {
			return RangeBound{}, err
		}

		bound, _ := RangeValue(instance)

		return bound, nil
	}
}

func parseArgSpec(structField reflect.StructField, argHandle any, classification container.Classification, fieldTags FieldTags, opts *Options) (*Arg, error) {
	innerType := extractGenericType(structField.Type)

	sep, sepFound := structField.Tag.Lookup("sep")
	if !sepFound {
		sep = ","
	}

	info := flagKindInfo{
		targetType: innerType,
		sep:        sep,
		isSlice:    isSliceCollection(innerType),
		isMap:      isMapCollection(innerType),
	}

	input, err := parseInput(structField.Tag, info, fieldTags, nil, opts)
	if err != nil {
		return nil, err
	}

	input.Bootstrap, err = parseBootstrapField(structField.Tag, input.TargetType, "", opts)
	if err != nil {
		return nil, err
	}

	input.Name = DefaultArgName(leafFieldName(structField), structField.Tag)
	input.Required = classification.Required
	input.Handle = argHandle

	return &Arg{Input: input}, nil
}

// parseEnumValues checks the enum values of a field of targetType, or of a
// slice's element type. It returns the decimal form of each value when that
// type decodes as a built-in integer, so a value no input could match fails
// schema build. Otherwise it returns nil, and reads each value through
// opts.ValidateTagValue when checksEnumValues accepts the type, with any pointer
// removed.
func parseEnumValues(enumValues []string, targetType reflect.Type, fieldTags FieldTags, opts *Options) ([]string, error) {
	if len(enumValues) == 0 {
		return nil, nil
	}

	elemType := targetType
	if isSliceCollection(elemType) {
		elemType = elemType.Elem()
	}

	if !decodesAsBuiltinInteger(elemType, opts) {
		return nil, validateEnumValues(enumValues, DerefType(elemType), fieldTags, opts)
	}

	decimals := make([]string, 0, len(enumValues))

	for _, value := range enumValues {
		decimal, err := integerEnumDecimal(value, elemType)
		if err != nil {
			return nil, err
		}

		decimals = append(decimals, decimal)
	}

	return decimals, nil
}

// validateEnumValues reads each enum value through opts.ValidateTagValue when
// checksEnumValues accepts valueType. A nil hook skips the check.
func validateEnumValues(enumValues []string, valueType reflect.Type, fieldTags FieldTags, opts *Options) error {
	if opts == nil || opts.ValidateTagValue == nil || !checksEnumValues(valueType, opts) {
		return nil
	}

	for _, value := range enumValues {
		if err := opts.ValidateTagValue(valueType, fieldTags, value); err != nil {
			return enumValueError(value, valueType, err)
		}
	}

	return nil
}

// checksEnumValues reports whether schema build reads the enum values of
// valueType: a type with no registered parser that is time.Duration, a
// TextRangeDomain type, or a bool or float that does not parse itself. Every
// other parser may look at the machine, so its values are left to the check at
// run time. Built-in integers have their own path (see parseEnumValues).
func checksEnumValues(valueType reflect.Type, opts *Options) bool {
	if opts != nil && opts.HasTypeParser != nil && opts.HasTypeParser(valueType) {
		return false
	}

	if valueType == reflect.TypeFor[time.Duration]() {
		return true
	}

	if _, _, ok := TextRangeDomain(valueType); ok {
		return true
	}

	switch valueType.Kind() {
	case reflect.Bool, reflect.Float32, reflect.Float64:
		return !ParsesItself(valueType)
	default:
		return false
	}
}

// enumValueError reports the enum value that valueType's parser rejected with
// err. A type parsed by the built-in parsers is named by its kind, and
// time.Duration and a type with its own parser by their type name. The note is
// err's own. When a type with its own parser supplies no note and the value is
// not out of range, err's text becomes the note, as for a range bound.
func enumValueError(value string, valueType reflect.Type, err error) *SchemaError {
	typeName := valueType.Kind().String()
	if valueType == reflect.TypeFor[time.Duration]() || ParsesItself(valueType) {
		typeName = valueType.String()
	}

	if errors.Is(err, strconv.ErrRange) {
		return schemaErrorf("enum value %q is out of range for %s", value, typeName).withCause(err)
	}

	enumErr := schemaErrorf("enum value %q is not a valid %s", value, typeName).withCause(err)
	if ParsesItself(valueType) && errlines.Note(err) == "" {
		return enumErr.withNote(err.Error())
	}

	return enumErr
}

// integerEnumDecimal parses one enum value at elemType's signedness and bit
// size and returns its decimal form.
func integerEnumDecimal(value string, elemType reflect.Type) (string, error) {
	var (
		decimal string
		err     error
	)

	switch elemType.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		var parsed int64

		parsed, err = intx.ParseInt(value, elemType.Bits())
		decimal = strconv.FormatInt(parsed, 10)
	default:
		var parsed uint64

		parsed, err = intx.ParseUint(value, elemType.Bits())
		decimal = strconv.FormatUint(parsed, 10)
	}

	if err == nil {
		return decimal, nil
	}

	return "", enumValueError(value, elemType, err)
}

// hasRegisteredParser reports whether the app registered a parser for the
// value type of a flag: a slice's element type, a map's value type, and the
// target type otherwise. A pointer is looked through, so a field of *R, []*R or
// map[K]*R reads as registered when R (or *R) is.
func hasRegisteredParser(info flagKindInfo, opts *Options) bool {
	if opts == nil || opts.HasTypeParser == nil || info.targetType == nil {
		return false
	}

	valueType := info.targetType
	if info.isSlice || info.isMap {
		valueType = valueType.Elem()
	}

	return opts.HasTypeParser(DerefType(valueType))
}

// decodesAsBuiltinInteger reports whether the binder decodes elemType through
// the built-in integer parser: an integer kind other than time.Duration with
// no UnmarshalText method and no registered parser.
func decodesAsBuiltinInteger(elemType reflect.Type, opts *Options) bool {
	switch elemType.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
	default:
		return false
	}

	if elemType == reflect.TypeFor[time.Duration]() || ParsesItself(elemType) {
		return false
	}

	return opts == nil || opts.HasTypeParser == nil || !opts.HasTypeParser(elemType)
}

// extractGenericType extracts the type parameter T from Flag[T] / Arg[T].
func extractGenericType(containerType reflect.Type) reflect.Type {
	if containerType.Kind() == reflect.Pointer {
		containerType = containerType.Elem()
	}

	if containerType.Kind() == reflect.Struct {
		if valueField, ok := containerType.FieldByName("value"); ok {
			return valueField.Type
		}
	}

	return containerType
}

func hasTag(tag reflect.StructTag, key string) bool {
	_, ok := tag.Lookup(key)

	return ok
}

// isStrictBoolTagKey reports whether key is one of the CONGA tags whose value
// is a strict boolean (see ParseStrictBoolTag).
func isStrictBoolTagKey(key string) bool {
	switch key {
	case "hidden", "negatable", "bootstrap", "implicit", "safe":
		return true
	default:
		return false
	}
}

// validateStrictBoolTags rejects a value other than "", "true", or "false" on
// the strict boolean tags that are CONGA tags for role. A strict boolean tag
// on a role that doesn't take it is left to the candidate check, which names
// the misplacement; a key the developer allowed with app.AllowTags on such a
// role is not a CONGA tag there and isn't checked.
func validateStrictBoolTags(tag reflect.StructTag, role string) error {
	candidates, _ := TagCandidatesForRole(role)

	for _, key := range candidates {
		if !isStrictBoolTagKey(key) {
			continue
		}

		if _, _, err := ParseStrictBoolTag(tag, key); err != nil {
			return err
		}
	}

	return nil
}

// strictBoolTag reads a strict boolean tag that ValidateFieldTags has already
// validated for the field's role: bare presence and "true" are true, absent
// and "false" are false. Callers that can't rely on that order use
// ParseStrictBoolTag, which reports any other value.
func strictBoolTag(tag reflect.StructTag, key string) bool {
	value, ok := tag.Lookup(key)

	return ok && (value == "" || value == "true")
}
