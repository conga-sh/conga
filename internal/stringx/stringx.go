// Package stringx provides string formatting and stringification primitives for CLI values.
package stringx

import (
	"encoding"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Stringify converts any value into its canonical string representation,
// applying zero-allocation and reflection-free fast paths for string, boolean,
// numeric, and standard CLI types.
//
// encoding.TextMarshaler takes precedence over fmt.Stringer, as in
// flag.TextVar and log/slog: MarshalText is the inverse of the UnmarshalText
// that coercion parses with, so the result parses back into the same value
// (time.Time renders as RFC 3339, not its String form). When MarshalText
// fails, a fmt.Stringer implementation is used instead. Both are checked for
// typed nil pointers before being called.
//
// A pointer with neither method renders as the value it points to, or "" when
// nil.
func Stringify(value any) string {
	switch typedValue := value.(type) {
	case string:
		return typedValue
	case encoding.TextMarshaler:
		return stringifyTextMarshaler(typedValue)
	case fmt.Stringer:
		return stringifyStringer(typedValue)
	case bool:
		return strconv.FormatBool(typedValue)
	case int:
		return strconv.Itoa(typedValue)
	case int64:
		return strconv.FormatInt(typedValue, 10)
	case uint:
		return strconv.FormatUint(uint64(typedValue), 10)
	case uint64:
		return strconv.FormatUint(typedValue, 10)
	case float64:
		return strconv.FormatFloat(typedValue, 'g', -1, 64)
	case []string:
		if len(typedValue) == 0 {
			return ""
		}

		return "[" + strings.Join(typedValue, ", ") + "]"
	default:
		return stringifyReflect(typedValue)
	}
}

// stringifyReflect renders values without a fast path. Pointer-receiver
// fmt.Stringer and encoding.TextMarshaler implementations are reached
// through an addressable copy. Maps and slices render in canonical CLI format
// (sorted key=value pairs and comma-joined brackets). A pointer, whose own
// methods Stringify has already tried, renders as the value it points to, or
// "" when nil. Everything else falls back to fmt.Sprint.
func stringifyReflect(value any) string {
	if value == nil {
		return "<nil>"
	}

	reflected := reflect.ValueOf(value)
	if !reflected.IsValid() {
		return ""
	}

	if text, ok := stringifyAddressable(reflected); ok {
		return text
	}

	switch reflected.Kind() {
	case reflect.Map:
		return stringifyMap(reflected)
	case reflect.Slice:
		return stringifySlice(reflected)
	case reflect.Pointer:
		if reflected.IsNil() {
			return ""
		}

		return Stringify(reflected.Elem().Interface())
	default:
		return fmt.Sprint(value)
	}
}

func stringifyTextMarshaler(marshaler encoding.TextMarshaler) string {
	if marshaler == nil {
		return ""
	}

	reflected := reflect.ValueOf(marshaler)
	if reflected.Kind() == reflect.Pointer && reflected.IsNil() {
		return ""
	}

	if text, err := marshaler.MarshalText(); err == nil {
		return string(text)
	}

	if stringer, ok := marshaler.(fmt.Stringer); ok {
		return stringer.String()
	}

	return ""
}

func stringifyStringer(stringer fmt.Stringer) string {
	if stringer == nil {
		return ""
	}

	reflected := reflect.ValueOf(stringer)
	if reflected.Kind() == reflect.Pointer && reflected.IsNil() {
		return ""
	}

	return stringer.String()
}

func stringifyAddressable(reflected reflect.Value) (string, bool) {
	if kind := reflected.Kind(); kind == reflect.Pointer || kind == reflect.Interface {
		return "", false
	}

	textMarshalerType := reflect.TypeFor[encoding.TextMarshaler]()
	if !reflected.Type().Implements(textMarshalerType) &&
		reflect.PointerTo(reflected.Type()).Implements(textMarshalerType) {
		addressable := reflect.New(reflected.Type())
		addressable.Elem().Set(reflected)

		candidate := addressable.Interface()
		if marshaler, ok := candidate.(encoding.TextMarshaler); ok {
			if text, err := marshaler.MarshalText(); err == nil {
				return string(text), true
			}
		}
	}

	stringerType := reflect.TypeFor[fmt.Stringer]()
	if !reflected.Type().Implements(stringerType) &&
		reflect.PointerTo(reflected.Type()).Implements(stringerType) {
		addressable := reflect.New(reflected.Type())
		addressable.Elem().Set(reflected)

		candidate := addressable.Interface()
		if stringer, ok := candidate.(fmt.Stringer); ok {
			return stringer.String(), true
		}
	}

	return "", false
}

func stringifyMap(reflected reflect.Value) string {
	if reflected.Len() == 0 {
		return ""
	}

	keys := reflected.MapKeys()
	pairs := make([]string, 0, len(keys))

	for _, key := range keys {
		keyString := Stringify(key.Interface())
		valueString := Stringify(reflected.MapIndex(key).Interface())
		pairs = append(pairs, keyString+"="+valueString)
	}

	slices.Sort(pairs)

	return strings.Join(pairs, ", ")
}

func stringifySlice(reflected reflect.Value) string {
	if reflected.Type().Elem() == reflect.TypeFor[uint8]() {
		return string(reflected.Bytes())
	}

	if reflected.Len() == 0 {
		return ""
	}

	items := make([]string, reflected.Len())
	for index := range reflected.Len() {
		if reflected.Type().Elem().Kind() == reflect.String {
			items[index] = reflected.Index(index).String()
		} else {
			items[index] = Stringify(reflected.Index(index).Interface())
		}
	}

	return "[" + strings.Join(items, ", ") + "]"
}
