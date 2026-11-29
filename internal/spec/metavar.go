package spec

import (
	"reflect"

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

// typeMetavar returns the metavar for a flag's resolved value type, unwrapping
// pointers and slices so the metavar describes the repeated value.
func typeMetavar(targetType reflect.Type) string {
	if targetType == nil {
		return "VALUE"
	}

	for targetType.Kind() == reflect.Pointer || (targetType.Kind() == reflect.Slice && IsCollection(targetType)) {
		targetType = targetType.Elem()
	}

	if name := targetType.Name(); name != "" {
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
