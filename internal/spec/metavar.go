package spec

import (
	"reflect"
	"strings"
	"time"

	"github.com/conga-sh/conga/internal/casing"
)

// FlagMetavar returns the placeholder naming flagSpec's value, without its
// default. The order is an explicit placeholder tag, then KEY=VALUE for a map,
// then PATH for the config-file flag, then the metavar of the resolved type.
// Help layers the formatted default on top of it, and the binder uses it
// unchanged when a value is missing.
func FlagMetavar(flagSpec *Flag) string {
	switch {
	case flagSpec.Placeholder != "":
		return flagSpec.Placeholder
	case flagSpec.IsMap:
		return "KEY=VALUE"
	case flagSpec.IsConfigFile:
		return "PATH"
	default:
		return typeMetavar(flagSpec.TargetType)
	}
}

// FlagTypeNoun returns the noun naming one value of flagSpec in messages: the
// element type's noun for a slice or map flag, "unsigned integer" for a
// counter, and the target type's noun otherwise. See FriendlyTypeName.
func FlagTypeNoun(flagSpec *Flag) string {
	if flagSpec.IsCounter {
		return "unsigned integer"
	}

	return FriendlyTypeName(FlagValueType(flagSpec), flagSpec.RegisteredParser)
}

// FlagValueType returns the type of one value of flagSpec: a slice's or map's
// element type, the target type otherwise, and nil for a flag without a
// target type.
func FlagValueType(flagSpec *Flag) reflect.Type {
	if flagSpec.TargetType == nil {
		return nil
	}

	if flagSpec.IsSlice || flagSpec.IsMap {
		return flagSpec.TargetType.Elem()
	}

	return flagSpec.TargetType
}

// DerefType returns targetType with every pointer level removed, or nil when
// targetType is nil.
func DerefType(targetType reflect.Type) reflect.Type {
	for targetType != nil && targetType.Kind() == reflect.Pointer {
		targetType = targetType.Elem()
	}

	return targetType
}

// FriendlyTypeName returns the noun for a value of targetType in messages. A
// type whose kind is basic uses the kind word (string, integer, unsigned
// integer, float, boolean) unless it has a parser of its own: a registered one
// (registered) or an UnmarshalText method. Predeclared and unnamed types always
// use the kind word, and time.Duration is a duration. Any other named type uses
// its name as words, keeping acronyms upper case (network.Port is port,
// url.URL is URL), and an unnamed one its Go spelling. A generic type is named
// without its type arguments.
func FriendlyTypeName(targetType reflect.Type, registered bool) string {
	if targetType == nil {
		return "type"
	}

	targetType = DerefType(targetType)

	if targetType == reflect.TypeFor[time.Duration]() {
		return "duration"
	}

	if word := kindNoun(targetType.Kind()); word != "" && (targetType.PkgPath() == "" || (!registered && !ParsesItself(targetType))) {
		return word
	}

	if targetType.PkgPath() != "" {
		return casing.HumanWords(baseTypeName(targetType))
	}

	return targetType.String()
}

// kindNoun returns the noun of a basic kind, or "" for any other kind.
func kindNoun(kind reflect.Kind) string {
	switch kind {
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return "integer"
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "unsigned integer"
	case reflect.Float32, reflect.Float64:
		return "float"
	case reflect.String:
		return "string"
	default:
		return ""
	}
}

// typeMetavar returns the metavar for a flag's resolved value type, unwrapping
// pointers and slices so the metavar describes the repeated value.
func typeMetavar(targetType reflect.Type) string {
	if targetType == nil {
		return "VALUE"
	}

	for targetType.Kind() == reflect.Pointer || (targetType.Kind() == reflect.Slice && IsCollection(targetType)) {
		targetType = targetType.Elem()
	}

	if name := baseTypeName(targetType); name != "" {
		return casing.UppercaseWords(name)
	}

	return kindMetavar(targetType.Kind())
}

// kindMetavar returns the Go-kind metavar for anonymous primitive types, so
// unnamed values never fall back to echoing the flag name.
func kindMetavar(kind reflect.Kind) string {
	switch kind {
	case reflect.String:
		return "STRING"
	case reflect.Bool:
		return "BOOL"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return "INT"
	case reflect.Float32, reflect.Float64:
		return "FLOAT"
	default:
		return "VALUE"
	}
}

// baseTypeName returns targetType's name without the type arguments of a
// generic type (ID for ID[net/url.URL]), or "" for an unnamed type.
func baseTypeName(targetType reflect.Type) string {
	name, _, _ := strings.Cut(targetType.Name(), "[")

	return name
}
