package conga

import (
	"encoding"
	"fmt"
	"reflect"

	"github.com/conga-sh/conga/internal/coerce"
	"github.com/conga-sh/conga/internal/cond"
	"github.com/conga-sh/conga/internal/spec"
)

// valueTypeValidator returns the schema-build check that rejects a declared
// flag or positional argument whose value type no parser decodes: a scalar
// type, a slice's element type, or a map's key or value type. parsers is the
// app's registry, collected once per schema build.
func valueTypeValidator(parsers coerce.Registry) func(reflect.Type) error {
	return func(targetType reflect.Type) error {
		if spec.IsPlainByteSlice(targetType) {
			return plainByteSliceError("type", targetType)
		}

		if !spec.IsCollection(targetType) {
			return unsupportedValueTypeError("type", targetType, parsers)
		}

		if targetType.Kind() == reflect.Slice {
			elem := targetType.Elem()
			if spec.IsPlainByteSlice(elem) {
				return plainByteSliceError("element type", elem)
			}

			return unsupportedValueTypeError("element type", elem, parsers)
		}

		if err := unsupportedValueTypeError("map key type", targetType.Key(), parsers); err != nil {
			return err
		}

		elem := targetType.Elem()
		if spec.IsPlainByteSlice(elem) {
			return plainByteSliceError("map value type", elem)
		}

		return unsupportedValueTypeError("map value type", elem, parsers)
	}
}

// plainByteSliceError builds the schema error for an ambiguous plain byte
// slice, keeping unnamed slices rendered as []byte and named types qualified.
func plainByteSliceError(role string, targetType reflect.Type) error {
	named := targetType.Name() != ""

	typeName := "[]byte"
	if named {
		typeName = targetType.String()
	}

	return spec.PlainByteSliceError(role, typeName, named)
}

// unsupportedValueTypeError reports targetType, described by role, when no
// parser decodes it, with the registration that fixes it; nil otherwise.
func unsupportedValueTypeError(role string, targetType reflect.Type, parsers coerce.Registry) error {
	if coerce.Supports(targetType, parsers) {
		return nil
	}

	return spec.UnsupportedValueTypeError(role, targetType.String(), parserHint(targetType))
}

// parserHint names the registration that gives targetType a parser: the
// domain-package binding for the standard library types the kits register,
// otherwise App.RegisterType. A nested slice or map has no registration; it
// binds as one value once a named type implements encoding.TextUnmarshaler.
// The kit types are matched by package path and name, with or without one
// pointer, because root conga can't import os/user, net or net/url.
func parserHint(targetType reflect.Type) string {
	if spec.IsCollection(targetType) {
		collection := cond.If(targetType.Kind() == reflect.Map, "map", "slice")

		return "give the " + collection + " a named type that implements encoding.TextUnmarshaler"
	}

	element := targetType
	if element.Kind() == reflect.Pointer {
		element = element.Elem()
	}

	switch element.PkgPath() + "." + element.Name() {
	case "time.Location":
		return "register a parser with app.Use(timezone.RegisterLocation)"
	case "os/user.User":
		return "register a parser with app.Use(system.RegisterUser)"
	case "os/user.Group":
		return "register a parser with app.Use(system.RegisterGroup)"
	case "net.Interface":
		return "register a parser with app.Use(network.RegisterInterface)"
	case "net/url.URL":
		return "register a parser with app.Use(uri.RegisterURL)"
	}

	return "register a parser with app.RegisterType"
}

// rejectCollectionRegistration panics for a RegisterType call on a slice or
// map type: the binder decodes collections element by element and entry by
// entry, so a parser for the collection type would never run.
func rejectCollectionRegistration(targetType reflect.Type) {
	kind := targetType.Kind()
	if kind != reflect.Slice && kind != reflect.Map {
		return
	}

	if spec.ParsesItself(targetType) {
		implemented := cond.If(!reflect.PointerTo(targetType).Implements(reflect.TypeFor[encoding.TextUnmarshaler]()), "conga.ContextAwareTextUnmarshaler", "encoding.TextUnmarshaler")

		panic(fmt.Sprintf("conga: RegisterType does not accept %s; it implements %s, so it binds as one value without registration", targetType, implemented))
	}

	if kind == reflect.Map {
		panic(fmt.Sprintf("conga: RegisterType does not accept map type %s; maps bind entry by entry, so register the key or value type instead", targetType))
	}

	panic(fmt.Sprintf("conga: RegisterType does not accept slice type %s; slices bind element by element, so register the element type instead", targetType))
}

// typeParserLookup returns the schema-build check that reports whether
// parsers holds a parser for a value type or its pointer, the lookups the
// binder's registry dispatch makes before the built-in parsers.
func typeParserLookup(parsers coerce.Registry) func(reflect.Type) bool {
	return func(targetType reflect.Type) bool {
		if _, ok := parsers[targetType]; ok {
			return true
		}

		_, ok := parsers[reflect.PointerTo(targetType)]

		return ok
	}
}
