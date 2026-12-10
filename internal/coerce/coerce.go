// Package coerce converts raw CLI values to Go types using built-in and
// registered parsers.
package coerce

import (
	"cmp"
	"encoding"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/conga-sh/conga/internal/intx"
	"github.com/conga-sh/conga/internal/spec"
)

// IntervalFormat is the phrase of a range violation, completed by the
// interval's two limits. It follows the value, as in "value 300 " + the phrase.
const IntervalFormat = "is out of range [%s..%s]"

const (
	urlErrorMalformed     urlErrorKind = iota // url.Parse rejected the value
	urlErrorMissingScheme                     // parsed, but Scheme == ""
)

const (
	numErrorInvalid    numErrorKind = iota // syntax failure
	numErrorOutOfRange                     // strconv.ErrRange
)

const (
	mapPairErrorInvalid  mapPairErrorKind = iota // no '=' separator
	mapPairErrorEmptyKey                         // key is empty after trimming
)

// TypeParser parses a raw string token into a value of type U.
type TypeParser[U any] = func(raw string) (U, error)

// Registry maps reflect.Type to registered parsers, erased to TypeParser[any].
type Registry map[reflect.Type]TypeParser[any]

// DecodeContext carries the ambient input for coercing one raw value into
// its target type. It is defined in internal/spec so schema build can
// recognise context-aware unmarshalers (see spec.ParsesItself).
type DecodeContext = spec.DecodeContext

// MapEntry is a key-value pair parsed from raw CLI tokens.
type MapEntry struct {
	Key   string
	Value string
}

// IntegerOverflow describes an integer that a built-in integer coercion
// rejected because it does not fit the target type.
type IntegerOverflow struct {
	// Raw is the value as typed.
	Raw string
	// Decimal is the value in decimal, or Raw when it does not fit 64 bits at the
	// target's signedness.
	Decimal string
	// Low and High are the target type's limits in decimal.
	Low, High string
}

// Value converts a raw string value into the target type T.
func Value[T any](raw string) (T, error) {
	var zero T

	value, err := Scalar(raw, reflect.TypeFor[T]())
	if err != nil {
		return zero, err
	}

	typed, ok := value.(T)
	if !ok {
		return zero, &conversionError{value: value, targetType: reflect.TypeFor[T]()}
	}

	return typed, nil
}

// ScalarWith converts a raw string value into the target type represented by targetType,
// first checking if a custom parser is registered for targetType in reg. decodeContext
// carries the owning field's declared custom tags and the engine-configured standard
// streams for context-aware text unmarshaling.
func ScalarWith(raw string, targetType reflect.Type, reg Registry, decodeContext DecodeContext) (any, error) {
	if len(reg) > 0 {
		if value, handled, err := coerceCustomRegistry(raw, targetType, reg); handled || err != nil {
			return value, err
		}
	}

	return scalar(raw, targetType, decodeContext)
}

// Supports reports whether ScalarWith can decode a value of targetType with
// the registry reg: a registered parser for the type, its pointer, or (for a
// pointer type) its element; a text unmarshaler on the type's pointer (or, for
// a pointer type, on the type itself); or a kind with built-in parsing. It
// follows ScalarWith's dispatch so schema build can reject a type before any
// value reaches it.
func Supports(targetType reflect.Type, reg Registry) bool {
	if targetType == nil {
		return false
	}

	if _, ok := reg[targetType]; ok {
		return true
	}

	if _, ok := reg[reflect.PointerTo(targetType)]; ok {
		return true
	}

	if targetType.Kind() == reflect.Pointer {
		if _, ok := reg[targetType.Elem()]; ok {
			return true
		}

		if spec.ParsesItself(targetType.Elem()) {
			return true
		}
	}

	if spec.ParsesItself(targetType) {
		return true
	}

	switch targetType.Kind() {
	case reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	case reflect.Pointer:
		return targetType == reflect.TypeFor[*url.URL]()
	case reflect.Struct:
		return targetType == reflect.TypeFor[url.URL]()
	default:
		return false
	}
}

// IsPlainStringMap reports whether mapType's keys and values are both the
// string type with no registered parser. Such a map, or a named map type with
// that underlying type, binds without per-entry decoding.
func IsPlainStringMap(mapType reflect.Type, reg Registry) bool {
	return isPlainString(mapType.Key(), reg) && isPlainString(mapType.Elem(), reg)
}

// Scalar converts a raw string value into the target type represented by targetType.
func Scalar(raw string, targetType reflect.Type) (any, error) {
	return scalar(raw, targetType, DecodeContext{})
}

// SliceElements converts items that are already separate, each one element of
// sliceType, into a slice of sliceType using the supplied custom registry. It
// keeps each item whole, spaces included. decodeContext carries the owning field's declared custom tags and the engine-configured standard streams for context-aware text unmarshaling of each element.
func SliceElements(items []string, sliceType reflect.Type, reg Registry, decodeContext DecodeContext) (any, error) {
	elemType := sliceType.Elem()
	sliceValue := reflect.MakeSlice(sliceType, 0, len(items))

	for _, item := range items {
		elem, err := ScalarWith(item, elemType, reg, decodeContext)
		if err != nil {
			return nil, err
		}

		sliceValue = reflect.Append(sliceValue, reflect.ValueOf(elem))
	}

	return sliceValue.Interface(), nil
}

// SliceItems splits raw slice tokens into the element items SliceElements
// coerces: each token is split by sep, and items are whitespace-trimmed unless
// splitting is disabled for a string element. An empty token or an empty item
// fails. Callers that inspect items before coercion (the binder's stdin check)
// use it so both agree on the items.
func SliceItems(raws []string, sep string, elemType reflect.Type) ([]string, error) {
	trim := !sepDisabled(sep) || elemType.Kind() != reflect.String

	var items []string

	for _, raw := range raws {
		split, err := SplitItems(raw, sep, trim)
		if err != nil {
			return nil, err
		}

		items = append(items, split...)
	}

	return items, nil
}

// SplitItems splits one raw value on sep. A whole value that is empty after
// trimming (when trim) fails with an empty-value error. The value is split as
// given unless sep disables splitting, each item is trimmed when trim, and an
// item that is then empty fails with an empty-item error naming raw.
func SplitItems(raw, sep string, trim bool) ([]string, error) {
	whole := raw
	if trim {
		whole = strings.TrimSpace(raw)
	}

	if whole == "" {
		return nil, &emptyInputError{}
	}

	if sepDisabled(sep) || !strings.Contains(raw, sep) {
		if trim {
			return []string{whole}, nil
		}

		return []string{raw}, nil
	}

	items := strings.Split(raw, sep)
	for i, item := range items {
		if trim {
			item = strings.TrimSpace(item)
		}

		if item == "" {
			return nil, &emptyInputError{raw: raw, item: true}
		}

		items[i] = item
	}

	return items, nil
}

// SplitMapItems splits raw string tokens into trimmed KEY=VALUE items using
// sep. An empty token or an empty item fails.
func SplitMapItems(raws []string, sep string) ([]string, error) {
	var items []string

	for _, raw := range raws {
		split, err := SplitItems(raw, sep, true)
		if err != nil {
			return nil, err
		}

		items = append(items, split...)
	}

	return items, nil
}

// EmptyKeyError reports item, a KEY=VALUE pair, as having an empty key.
func EmptyKeyError(item string) error {
	return &mapPairError{item: item, kind: mapPairErrorEmptyKey}
}

// MapEntries converts a slice of raw string tokens into an ordered slice of
// MapEntry pairs, preserving input token sequence.
func MapEntries(raws []string, sep string) ([]MapEntry, error) {
	items, err := SplitMapItems(raws, sep)
	if err != nil {
		return nil, err
	}

	entries := make([]MapEntry, 0, len(items))

	for _, item := range items {
		key, value, ok := strings.Cut(item, "=")
		if !ok {
			return nil, &mapPairError{item: item, kind: mapPairErrorInvalid}
		}

		key = strings.TrimSpace(key)
		if key == "" {
			return nil, &mapPairError{item: item, kind: mapPairErrorEmptyKey}
		}

		entries = append(entries, MapEntry{
			Key:   key,
			Value: strings.TrimSpace(value),
		})
	}

	return entries, nil
}

// Map converts a slice of raw string tokens into a map[string]string.
func Map(raws []string, sep string) (map[string]string, error) {
	entries, err := MapEntries(raws, sep)
	if err != nil {
		return nil, err
	}

	result := make(map[string]string, len(entries))
	for _, entry := range entries {
		result[entry.Key] = entry.Value
	}

	return result, nil
}

// AsIntegerOverflow reports whether err is the built-in integer coercion's
// out-of-range failure and describes the offending value. A registered parser
// or a text unmarshaler keeps its own error, so it never matches.
func AsIntegerOverflow(err error) (IntegerOverflow, bool) {
	numberError, ok := errors.AsType[*numError](err)
	if !ok || numberError.kind != numErrorOutOfRange || !isIntegerKind(numberError.targetType.Kind()) {
		return IntegerOverflow{}, false
	}

	return numberError.overflow(), true
}

// CounterOverflow is the out-of-range failure of a Counter's environment or
// config count beyond an int: the counts an int holds are 0 through
// math.MaxInt, so strconv.IntSize-1 unsigned bits. cause is the parse error of
// raw, so the failure matches strconv.ErrRange.
func CounterOverflow(raw string, cause error) error {
	return &numError{raw: raw, targetType: reflect.TypeFor[uint](), bits: strconv.IntSize - 1, kind: numErrorOutOfRange, cause: cause}
}

// contextAwareTextUnmarshaler mirrors conga.ContextAwareTextUnmarshaler:
// domain types that need the owning field's tags and/or the engine's
// ambient environment during value decoding. The coercion pipeline prefers
// it over plain encoding.TextUnmarshaler.
type contextAwareTextUnmarshaler interface {
	UnmarshalTextWithContext(text []byte, decodeContext DecodeContext) error
}

// unsupportedTypeError is the root cause for target types coercion cannot
// handle (json.UnsupportedTypeError precedent).
type unsupportedTypeError struct {
	targetType reflect.Type
}

func (e *unsupportedTypeError) Error() string {
	return fmt.Sprintf("unsupported type %s", e.targetType)
}

// booleanError is the root cause for unparseable boolean values. Its note
// advertises only true, false, 1 and 0, although coerceBool accepts every
// strconv.ParseBool spelling (t, T, TRUE, True, ...). That is deliberate (1.13
// decision 2, #171): the full set is pinned by the spelling tests in
// coerce_test.go, and replacing ParseBool with a narrower parser or listing
// every spelling in the note is not intended.
type booleanError struct {
	raw string
}

func (e *booleanError) Error() string {
	return fmt.Sprintf("invalid boolean value %q", e.raw)
}

// Note names the spellings the message advertises.
func (e *booleanError) Note() string {
	return spec.BooleanSpellingsNote
}

// durationError is the root cause for unparseable duration values.
type durationError struct {
	raw string
}

func (e *durationError) Error() string {
	return fmt.Sprintf("invalid duration %q", e.raw)
}

// Note lists the units time.ParseDuration accepts.
func (e *durationError) Note() string {
	return "accepted units: ns, us (or µs), ms, s, m, h"
}

// timeError is the root cause for unparseable time.Time values. A detail
// from time.ParseError (such as "day out of range") replaces the RFC 3339
// note when the text has the right shape but an invalid field.
type timeError struct {
	raw    string
	detail string
}

func (e *timeError) Error() string {
	return fmt.Sprintf("invalid time %q", e.raw)
}

// Note returns the time.ParseError detail, or the expected format.
func (e *timeError) Note() string {
	if e.detail != "" {
		return e.detail
	}

	return "expected RFC 3339, e.g. 2006-01-02T15:04:05Z"
}

// urlErrorKind identifies the URL expectation violated by a raw value.
type urlErrorKind uint8

type urlError struct {
	raw  string
	kind urlErrorKind
}

func (e *urlError) Error() string {
	return fmt.Sprintf("invalid URL %q", e.raw)
}

// Note says what is missing from a URL without a scheme, and is empty for a
// malformed one.
func (e *urlError) Note() string {
	if e.kind == urlErrorMissingScheme {
		return "missing scheme, e.g. https://"
	}

	return ""
}

// numErrorKind identifies the numeric parse failure mode.
type numErrorKind uint8

type numError struct {
	raw        string
	noun       string       // "integer" | "unsigned integer" | "float" (invalid kind only)
	targetType reflect.Type // out-of-range kind only
	bits       int          // width of the allowed values when it differs from targetType's (a Counter), else 0
	kind       numErrorKind
	cause      error // *intx.Error for integers, which carries the leading-zero note
}

func (e *numError) Error() string {
	switch e.kind {
	case numErrorInvalid:
		return fmt.Sprintf("invalid %s value %q", e.noun, e.raw)
	case numErrorOutOfRange:
		if isIntegerKind(e.targetType.Kind()) {
			overflow := e.overflow()

			return fmt.Sprintf("value %s "+IntervalFormat, overflow.Decimal, overflow.Low, overflow.High)
		}

		return fmt.Sprintf("value %q is out of range for %s", e.raw, e.targetType.Kind())
	default:
		return fmt.Sprintf("invalid numeric value %q", e.raw)
	}
}

func (e *numError) Unwrap() error { return e.cause }

// overflow describes an out-of-range integer.
func (e *numError) overflow() IntegerOverflow {
	bits := cmp.Or(e.bits, e.targetType.Bits())
	low, high := integerLimits(e.targetType.Kind(), bits)

	return IntegerOverflow{Raw: e.raw, Decimal: decimalOf(e.raw, e.targetType), Low: low, High: high}
}

// emptyInputError is an empty whole value, or with item an empty item
// produced by a separator in raw.
type emptyInputError struct {
	raw  string
	item bool
}

func (e *emptyInputError) Error() string {
	if e.item {
		return fmt.Sprintf("empty item in %q", e.raw)
	}

	return "empty value"
}

// mapPairErrorKind identifies the KEY=VALUE syntax failure mode.
type mapPairErrorKind uint8

type mapPairError struct {
	item string
	kind mapPairErrorKind
}

func (e *mapPairError) Error() string {
	switch e.kind {
	case mapPairErrorInvalid:
		return fmt.Sprintf("invalid key-value pair %q", e.item)
	case mapPairErrorEmptyKey:
		return fmt.Sprintf("empty key in key-value pair %q", e.item)
	default:
		return fmt.Sprintf("invalid key-value pair %q", e.item)
	}
}

// Note says what a key-value pair looks like, for a pair with no separator.
func (e *mapPairError) Note() string {
	if e.kind == mapPairErrorInvalid {
		return "expected KEY=VALUE"
	}

	return ""
}

// conversionError is the root cause for the defensive type-assertion failure
// in Value (a custom parser returned a value of the wrong type).
type conversionError struct {
	value      any
	targetType reflect.Type
}

func (e *conversionError) Error() string {
	return fmt.Sprintf("cannot convert %T to %s", e.value, e.targetType)
}

// assignabilityError is the root cause for registered-parser results that are
// not assignable to the target type.
type assignabilityError struct {
	valueType  reflect.Type
	targetType reflect.Type
}

func (e *assignabilityError) Error() string {
	return fmt.Sprintf("registered parser returned %s which is not assignable to %s", e.valueType, e.targetType)
}

// scalar converts a raw string value into the target type represented by
// targetType, delivering the field's declared tags and the engine's
// configured streams to context-aware text unmarshalers.
func scalar(raw string, targetType reflect.Type, decodeContext DecodeContext) (any, error) {
	// 1. TextUnmarshaler (context-aware preferred)
	if value, ok, err := coerceTextUnmarshaler(raw, targetType, decodeContext); ok || err != nil {
		return value, explainTimeError(err, raw, targetType)
	}

	// 2. Standard primitives & specialized types
	switch targetType.Kind() {
	case reflect.String:
		return convertValue(raw, targetType), nil

	case reflect.Bool:
		return coerceBool(raw, targetType)

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if targetType == reflect.TypeFor[time.Duration]() {
			return coerceDuration(raw)
		}

		return coerceSignedInt(raw, targetType)

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return coerceUnsignedInt(raw, targetType)

	case reflect.Float32, reflect.Float64:
		return coerceFloat(raw, targetType)

	case reflect.Pointer:
		if targetType == reflect.TypeFor[*url.URL]() {
			return coerceURL(raw)
		}

		return nil, &unsupportedTypeError{targetType: targetType}

	case reflect.Struct:
		if targetType == reflect.TypeFor[url.URL]() {
			parsedURL, err := coerceURL(raw)
			if err != nil {
				return nil, err
			}

			return *parsedURL, nil
		}

		return nil, &unsupportedTypeError{targetType: targetType}

	default:
		return nil, &unsupportedTypeError{targetType: targetType}
	}
}

func unmarshalTextBytes(unmarshaler encoding.TextUnmarshaler, raw string) error {
	if err := unmarshaler.UnmarshalText([]byte(raw)); err != nil {
		return err
	}

	return nil
}

func coerceTextUnmarshaler(raw string, targetType reflect.Type, decodeContext DecodeContext) (any, bool, error) {
	if targetType.Kind() == reflect.Pointer {
		elemValue := reflect.New(targetType.Elem())

		handled, err := unmarshalTextInto(elemValue, raw, decodeContext)
		if handled || err != nil {
			return elemValue.Interface(), true, err
		}
	}

	ptrValue := reflect.New(targetType)

	handled, err := unmarshalTextInto(ptrValue, raw, decodeContext)
	if handled || err != nil {
		return ptrValue.Elem().Interface(), true, err
	}

	return nil, false, nil
}

// isPlainString reports whether targetType is the string type with no
// registered parser for it or its pointer. A named string type is never plain:
// a map[string]string cannot convert to a map keyed or valued by it, so its
// entries decode one by one through ScalarWith.
func isPlainString(targetType reflect.Type, reg Registry) bool {
	if targetType != reflect.TypeFor[string]() {
		return false
	}

	if _, ok := reg[targetType]; ok {
		return false
	}

	_, ok := reg[reflect.PointerTo(targetType)]

	return !ok
}

// unmarshalTextInto unmarshals raw into the pointer value, preferring the
// context-aware interface over plain encoding.TextUnmarshaler. It reports
// whether the value type handled the text.
func unmarshalTextInto(target reflect.Value, raw string, decodeContext DecodeContext) (bool, error) {
	if unmarshaler, ok := reflect.TypeAssert[contextAwareTextUnmarshaler](target); ok {
		return true, unmarshaler.UnmarshalTextWithContext([]byte(raw), decodeContext)
	}

	if unmarshaler, ok := reflect.TypeAssert[encoding.TextUnmarshaler](target); ok {
		return true, unmarshalTextBytes(unmarshaler, raw)
	}

	return false, nil
}

func coerceURL(raw string) (*url.URL, error) {
	parsedURL, err := url.Parse(raw)
	if err != nil {
		return nil, &urlError{raw: raw, kind: urlErrorMalformed}
	}

	if parsedURL.Scheme == "" {
		return nil, &urlError{raw: raw, kind: urlErrorMissingScheme}
	}

	return parsedURL, nil
}

// coerceBool parses a boolean. It accepts every strconv.ParseBool spelling
// (true, false, 1, 0, t, T, TRUE, True, ...), and the error's note advertises
// only true, false, 1 and 0. That is deliberate (1.13 decision 2, #171); see
// booleanError and the spelling tests in coerce_test.go.
func coerceBool(raw string, targetType reflect.Type) (any, error) {
	if raw == "true" || raw == "1" {
		return convertValue(true, targetType), nil
	}

	if raw == "false" || raw == "0" {
		return convertValue(false, targetType), nil
	}

	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, &booleanError{raw: raw}
	}

	return convertValue(parsed, targetType), nil
}

// explainTimeError replaces the layout-based time.ParseError from
// time.Time's UnmarshalText with a timeError. It applies only to time.Time and
// *time.Time targets, because other types may parse a different layout.
func explainTimeError(err error, raw string, targetType reflect.Type) error {
	timeType := reflect.TypeFor[time.Time]()
	if err == nil || (targetType != timeType && targetType != reflect.PointerTo(timeType)) {
		return err
	}

	var parseError *time.ParseError
	if !errors.As(err, &parseError) {
		return err
	}

	return &timeError{raw: raw, detail: strings.TrimPrefix(parseError.Message, ": ")}
}

func coerceDuration(raw string) (time.Duration, error) {
	duration, err := time.ParseDuration(raw)
	if err != nil {
		if overflow := spec.DurationOverflow(raw); overflow != nil {
			return 0, overflow
		}

		return 0, &durationError{raw: raw}
	}

	return duration, nil
}

func coerceSignedInt(raw string, targetType reflect.Type) (any, error) {
	bitSize, ok := integerBitSize(targetType.Kind())
	if !ok {
		return nil, &unsupportedTypeError{targetType: targetType}
	}

	num, err := intx.ParseInt(raw, bitSize)
	if err != nil {
		return nil, wrapParseNumError(err, raw, targetType, "integer")
	}

	return convertValue(num, targetType), nil
}

func coerceUnsignedInt(raw string, targetType reflect.Type) (any, error) {
	bitSize, ok := integerBitSize(targetType.Kind())
	if !ok {
		return nil, &unsupportedTypeError{targetType: targetType}
	}

	num, err := intx.ParseUint(raw, bitSize)
	if err != nil {
		return nil, wrapParseNumError(err, raw, targetType, "unsigned integer")
	}

	return convertValue(num, targetType), nil
}

func coerceFloat(raw string, targetType reflect.Type) (any, error) {
	bitSize, ok := floatBitSize(targetType.Kind())
	if !ok {
		return nil, &unsupportedTypeError{targetType: targetType}
	}

	num, err := strconv.ParseFloat(raw, bitSize)
	if err != nil {
		return nil, wrapParseNumError(err, raw, targetType, "float")
	}

	return convertValue(num, targetType), nil
}

func convertValue(value any, targetType reflect.Type) any {
	if reflect.TypeOf(value) == targetType {
		return value
	}

	return reflect.ValueOf(value).Convert(targetType).Interface()
}

// sepDisabled reports whether sep disables multi-value splitting.
func sepDisabled(sep string) bool {
	return sep == "" || sep == "none" || sep == "off" || sep == "-"
}

func integerBitSize(kind reflect.Kind) (int, bool) {
	switch kind {
	case reflect.Int, reflect.Uint:
		return 0, true
	case reflect.Int8, reflect.Uint8:
		return 8, true
	case reflect.Int16, reflect.Uint16:
		return 16, true
	case reflect.Int32, reflect.Uint32:
		return 32, true
	case reflect.Int64, reflect.Uint64:
		return 64, true
	default:
		return 0, false
	}
}

func isIntegerKind(kind reflect.Kind) bool {
	_, ok := integerBitSize(kind)

	return ok
}

// integerLimits returns the decimal limits of an integer kind of the given
// width. A platform-sized int or uint has strconv.IntSize bits.
func integerLimits(kind reflect.Kind, bits int) (string, string) {
	switch kind {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		high := int64(1)<<(bits-1) - 1

		return strconv.FormatInt(-high-1, 10), strconv.FormatInt(high, 10)
	default:
		high := uint64(1)<<(bits-1)<<1 - 1

		return "0", strconv.FormatUint(high, 10)
	}
}

// decimalOf returns raw in decimal when it fits 64 bits at the signedness of
// targetType, and raw as typed otherwise.
func decimalOf(raw string, targetType reflect.Type) string {
	switch targetType.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if parsed, err := intx.ParseInt(raw, 64); err == nil {
			return strconv.FormatInt(parsed, 10)
		}
	default:
		if parsed, err := intx.ParseUint(raw, 64); err == nil {
			return strconv.FormatUint(parsed, 10)
		}
	}

	return raw
}

func floatBitSize(kind reflect.Kind) (int, bool) {
	switch kind {
	case reflect.Float32:
		return 32, true
	case reflect.Float64:
		return 64, true
	default:
		return 0, false
	}
}

func wrapParseNumError(err error, raw string, targetType reflect.Type, noun string) error {
	var cause error

	if integerError, ok := errors.AsType[*intx.Error](err); ok {
		cause = integerError
	} else if numberError, ok := errors.AsType[*strconv.NumError](err); ok {
		cause = numberError
	}

	if errors.Is(err, strconv.ErrRange) {
		return &numError{raw: raw, targetType: targetType, kind: numErrorOutOfRange, cause: cause}
	}

	return &numError{raw: raw, noun: noun, kind: numErrorInvalid, cause: cause}
}

func ensureAssignable(value any, targetType reflect.Type) (any, error) {
	if value == nil {
		return reflect.Zero(targetType).Interface(), nil
	}

	valType := reflect.TypeOf(value)
	if !valType.AssignableTo(targetType) {
		return nil, &assignabilityError{valueType: valType, targetType: targetType}
	}

	return value, nil
}

func coercePointerTarget(raw string, targetType reflect.Type, reg Registry) (any, bool, error) {
	if targetType.Kind() != reflect.Pointer {
		return nil, false, nil
	}

	elemType := targetType.Elem()

	parser, ok := reg[elemType]
	if !ok {
		return nil, false, nil
	}

	value, err := parser(raw)
	if err != nil {
		return nil, true, err
	}

	checkedValue, err := ensureAssignable(value, elemType)
	if err != nil {
		return nil, true, err
	}

	ptrValue := reflect.New(elemType)
	ptrValue.Elem().Set(reflect.ValueOf(checkedValue))

	return ptrValue.Interface(), true, nil
}

func coerceValueTargetFromPointer(raw string, targetType reflect.Type, reg Registry) (any, bool, error) {
	parser, ok := reg[reflect.PointerTo(targetType)]
	if !ok {
		return nil, false, nil
	}

	value, err := parser(raw)
	if err != nil {
		return nil, true, err
	}

	reflectedValue := reflect.ValueOf(value)
	if reflectedValue.Kind() == reflect.Pointer {
		if reflectedValue.IsNil() {
			return reflect.Zero(targetType).Interface(), true, nil
		}

		valElem, err := ensureAssignable(reflectedValue.Elem().Interface(), targetType)
		if err != nil {
			return nil, true, err
		}

		return valElem, true, nil
	}

	checkedValue, err := ensureAssignable(value, targetType)
	if err != nil {
		return nil, true, err
	}

	return checkedValue, true, nil
}

func coerceCustomRegistry(raw string, targetType reflect.Type, reg Registry) (any, bool, error) {
	if parser, ok := reg[targetType]; ok {
		value, err := parser(raw)
		if err != nil {
			return nil, true, err
		}

		checkedValue, err := ensureAssignable(value, targetType)
		if err != nil {
			return nil, true, err
		}

		return checkedValue, true, nil
	}

	if value, handled, err := coercePointerTarget(raw, targetType, reg); handled || err != nil {
		return value, handled, err
	}

	return coerceValueTargetFromPointer(raw, targetType, reg)
}
