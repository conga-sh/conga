// Package configdata holds the resolved configuration tier consumed by the
// value binder: scalar values and per-key map values keyed by bindable config
// keys. Package configengine populates Data while validating loaded files or
// documents, and package conga folds it into the tier cascade.
package configdata

import (
	"maps"
	"strconv"
)

// ScopeSeparator separates an origin from its optional scope in rendered
// provenance.
const ScopeSeparator = " › "

// Value is a resolved configuration value and the origin that supplied it.
type Value struct {
	// Raw is the stringified value of a scalar. It is empty for a list.
	Raw string
	// List reports that the value is a list, whose items are in Items. An empty
	// list (List true, no Items) is a value, unlike a missing one.
	List bool
	// Items holds the items of a list, each as written and never joined.
	Items []string
	// Origin is the configuration file path that supplied the value;
	// programmatic documents may supply other source labels.
	Origin string
	// Scope names the region within Origin that supplied the value, such as a
	// section of a configuration file. It is empty when Origin is a whole
	// source or none was supplied.
	Scope string
	// Document reports that Origin labels a programmatic document, not a
	// configuration file path.
	Document bool
	// Line and Column are the 1-based position of the value in its file. They
	// are zero when the decoder recorded none, and for a document.
	Line, Column int
	// KeyLine and KeyColumn are the 1-based position of the key in its file,
	// zero when the decoder recorded none.
	KeyLine, KeyColumn int
}

// Provenance returns the origin, scope, document flag and positions that
// attribute the value, without its content.
func (v Value) Provenance() Value {
	return Value{
		Origin:    v.Origin,
		Scope:     v.Scope,
		Document:  v.Document,
		Line:      v.Line,
		Column:    v.Column,
		KeyLine:   v.KeyLine,
		KeyColumn: v.KeyColumn,
	}
}

// SourceDetail renders the origin with its optional scope for value
// attribution.
func (v Value) SourceDetail() string {
	return JoinOriginScope(v.Origin, v.Scope)
}

// OriginText renders the value's origin for an error "from:" line with no
// key. It returns config file "<path>" for a file, followed by the key's
// position when one was recorded (the value's when the key has none), set by
// <label> (with its scope) for a programmatic document, and "" when no origin
// was recorded.
func (v Value) OriginText() string {
	detail := v.SourceDetail()
	if detail == "" {
		return ""
	}

	if v.Document {
		return "set by " + detail
	}

	line, column := v.KeyLine, v.KeyColumn
	if line == 0 {
		line, column = v.Line, v.Column
	}

	return "config file " + strconv.Quote(detail) + positionText(line, column)
}

// KeyOriginText renders the value's origin for an error "from:" line that
// names the config key keyPath. It returns config key "k" in config file "f"
// for a file, followed by the value's position when one was recorded, config
// key "k" set by <label> (with its scope) for a programmatic document, and
// config key "k" when no origin was recorded.
func (v Value) KeyOriginText(keyPath string) string {
	detail := v.SourceDetail()

	switch {
	case detail == "":
		return "config key " + strconv.Quote(keyPath)
	case v.Document:
		return "config key " + strconv.Quote(keyPath) + " set by " + detail
	default:
		return "config key " + strconv.Quote(keyPath) + " in config file " + strconv.Quote(detail) + positionText(v.Line, v.Column)
	}
}

// Data holds the validated configuration tier of one invocation: scalar values
// and per-key map layers, keyed by bindable config key. Later scalar stores
// overwrite earlier ones; each map store appends a layer in load order.
type Data struct {
	scalars map[string]Value
	maps    map[string][]map[string]Value
}

// New builds an empty configuration data set.
func New() *Data {
	return &Data{
		scalars: make(map[string]Value),
		maps:    make(map[string][]map[string]Value),
	}
}

// SetScalar records a scalar value and its origin under key, overwriting any
// value stored by an earlier file.
func (data *Data) SetScalar(key, raw, origin string) {
	data.SetScalarScoped(key, raw, origin, "")
}

// SetScalarScoped records a scalar value, its origin, and an optional scope
// within that origin under key, overwriting any value stored by an earlier
// file. An empty origin records no scope.
func (data *Data) SetScalarScoped(key, raw, origin, scope string) {
	if origin == "" {
		scope = ""
	}

	data.scalars[key] = Value{
		Raw:    raw,
		Origin: origin,
		Scope:  scope,
	}
}

// SetScalarValue records value under key, overwriting any value stored by an
// earlier file. An empty origin records no scope.
func (data *Data) SetScalarValue(key string, value Value) {
	if value.Origin == "" {
		value.Scope = ""
	}

	data.scalars[key] = value
}

// AddMap appends a new shared per-key map layer for the given alias keys of a
// map flag, binding the updated slice across all alias keys. Calling AddMap
// always appends a layer, and calling it with an empty map section still
// records the keys as present for HasKey checks.
func (data *Data) AddMap(keys []string) map[string]Value {
	entries := make(map[string]Value)

	var layers []map[string]Value

	for _, key := range keys {
		if existing, ok := data.maps[key]; ok {
			layers = existing

			break
		}
	}

	layers = append(layers, entries)

	for _, key := range keys {
		data.maps[key] = layers
	}

	return entries
}

// ScalarValue returns the scalar value and its origin stored under key.
// Consumers that need the provenance (such as the value binder and the
// programmatic configuration document) prefer it over a raw-string accessor.
func (data *Data) ScalarValue(key string) (Value, bool) {
	val, exists := data.scalars[key]

	return val, exists
}

// Map returns the merged per-key map stored under key in load order, or nil
// when no entries were recorded for key.
func (data *Data) Map(key string) map[string]Value {
	layers := data.maps[key]
	if len(layers) == 0 {
		return nil
	}

	var merged map[string]Value

	for _, layer := range layers {
		if len(layer) == 0 {
			continue
		}

		if merged == nil {
			merged = make(map[string]Value, len(layer))
		}

		maps.Copy(merged, layer)
	}

	return merged
}

// MapLayers returns the per-key map layers stored under key in load order, or
// nil when no map was recorded for key.
func (data *Data) MapLayers(key string) []map[string]Value {
	return data.maps[key]
}

// HasKey reports whether key was set in the configuration tier (as a scalar or
// as a map section, even an empty one).
func (data *Data) HasKey(key string) bool {
	if _, exists := data.scalars[key]; exists {
		return true
	}

	_, exists := data.maps[key]

	return exists
}

// JoinOriginScope joins an origin with its optional scope for display. An
// empty origin records no provenance detail and ignores the scope.
func JoinOriginScope(origin, scope string) string {
	if origin == "" || scope == "" {
		return origin
	}

	return origin + ScopeSeparator + scope
}

// positionText renders a position as ", line N, column N", as ", line N" when
// it has no column, and as "" when it has no line. It reimplements
// decoder.Pos.String because calling that would link it into minimal
// binaries.
func positionText(line, column int) string {
	switch {
	case line <= 0:
		return ""
	case column <= 0:
		return ", line " + strconv.Itoa(line)
	default:
		return ", line " + strconv.Itoa(line) + ", column " + strconv.Itoa(column)
	}
}
