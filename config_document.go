package conga

import (
	"encoding"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/conga-sh/conga/decoder"
	"github.com/conga-sh/conga/internal/builderx"
	"github.com/conga-sh/conga/internal/configdata"
	"github.com/conga-sh/conga/internal/configengine"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/internal/spec"
)

const (
	documentEntryScalar documentEntryKind = iota
	documentEntryList
	documentEntryMarshalError
)

// ConfigDocument is a programmatically built configuration document: values in
// the same key space a configuration decoder produces, each remembering the
// origin it was written from. The zero value is ready to use.
//
// Writes go through a [ConfigBuilder] obtained from [ConfigDocument.From]:
//
//	document := &conga.ConfigDocument{}
//	document.From("embedded defaults").Int("port", 8080)
//	document.From("taskrc").Section("headers").String("X-Region", "eu")
//	document.From("pipeline.yaml").Scope("pipeline deploy").String("log-level", "debug")
//	document.From("taskrc").Section("deploy").Int("replicas", 3)
//
// Every value is formatted to a string or a list of strings when it is
// written, the same shapes a decoded file produces. A list binds to a slice
// flag item by item, each item as written, without a sep split or a trim. A
// string for a slice flag is split on sep like a command-line value. A list
// for a single-valued flag is an error.
//
// Maps merge leaf by leaf: a later write to a map entry replaces only that
// entry, and entries written earlier survive. Every map write is a leaf write.
//
// The origin is a free-form label CONGA never parses; it surfaces in the --why
// report and attributes each merged map key to the source that last wrote it.
// [ConfigBuilder.Scope] adds an optional scope within the origin; value
// attribution renders it as origin › scope while the Config paths table lists
// the origin path once.
type ConfigDocument struct {
	entries []documentEntry
	index   map[string]int
}

// From returns a [ConfigBuilder] that records entries in the document
// attributed to origin. An empty origin records no provenance label.
//
// Panics:
//   - If the receiver is nil. Use the zero value instead.
func (d *ConfigDocument) From(origin string) ConfigBuilder {
	if d == nil {
		panic("conga: nil ConfigDocument; use the zero value (var document conga.ConfigDocument)")
	}

	return ConfigBuilder{doc: d, origin: origin}
}

// ConfigBuilder writes typed entries into a [ConfigDocument] with a fixed
// origin, an optional scope, and an optional section path. It is a value type:
// [ConfigBuilder.Scope] and [ConfigBuilder.Section] return updated copies
// without changing earlier builders, and every write method returns the
// receiver for chaining. The zero value panics on its first write; obtain one
// from [ConfigDocument.From].
//
// A section addresses a subcommand, a dotted config namespace, a map flag, or
// the features flag: Section("deploy").Int("replicas", 3) writes the replicas
// key of the deploy subcommand, and Section("labels").String("app", "web")
// writes one entry of the labels map. For a flag whose config tag contains a
// dot, such as config:"meta.labels", use Section("meta").Map("labels", m), not
// Map("meta.labels", m). Map entry keys containing dots are never split. A map
// flag also accepts String with a flat k=v token string and List with KEY=VALUE
// tokens, as the command line does.
type ConfigBuilder struct {
	doc     *ConfigDocument
	origin  string
	scope   string
	section []string
}

// Scope returns a builder that attributes its entries to a region within the
// origin, such as a section of a configuration file. It replaces any earlier
// scope, and an empty scope clears it. An empty origin ignores the scope.
func (b ConfigBuilder) Scope(scope string) ConfigBuilder {
	b.scope = scope

	return b
}

// Section returns a builder whose writes land inside the named section, below
// any section already selected.
//
// Panics:
//   - If name is empty.
func (b ConfigBuilder) Section(name string) ConfigBuilder {
	if name == "" {
		panic("conga: ConfigBuilder.Section: section name cannot be empty")
	}

	clipped := slices.Clip(b.section)
	b.section = slices.Clip(append(clipped, name))

	return b
}

// String records value verbatim under key, including the empty string.
//
// Panics:
//   - If the builder is the zero value.
func (b ConfigBuilder) String(key, value string) ConfigBuilder {
	return b.write(key, documentEntryScalar, value, nil, 0)
}

// Bool records value under key as true or false.
//
// Panics:
//   - If the builder is the zero value.
func (b ConfigBuilder) Bool(key string, value bool) ConfigBuilder {
	return b.write(key, documentEntryScalar, strconv.FormatBool(value), nil, 0)
}

// Int records value under key in decimal. Durations are rejected at compile
// time. Use [ConfigBuilder.Duration] for them.
//
// Panics:
//   - If the builder is the zero value.
func (b ConfigBuilder) Int[T int | int8 | int16 | int32 | int64](key string, value T) ConfigBuilder {
	return b.write(key, documentEntryScalar, strconv.FormatInt(int64(value), 10), nil, 0)
}

// Uint records value under key in decimal. An untyped integer literal needs a
// typed conversion such as uint(8080), or [ConfigBuilder.Int].
//
// Panics:
//   - If the builder is the zero value.
func (b ConfigBuilder) Uint[T uint | uint8 | uint16 | uint32 | uint64](key string, value T) ConfigBuilder {
	return b.write(key, documentEntryScalar, strconv.FormatUint(uint64(value), 10), nil, 0)
}

// Float records value under key in the shortest form that round-trips at its
// own precision, so float32(0.1) is written as 0.1. An untyped integer literal
// needs a decimal point (1.0) or a typed conversion.
//
// Panics:
//   - If the builder is the zero value.
func (b ConfigBuilder) Float[T float32 | float64](key string, value T) ConfigBuilder {
	bitSize := 64
	if _, isFloat32 := any(value).(float32); isFloat32 {
		bitSize = 32
	}

	return b.write(key, documentEntryScalar, strconv.FormatFloat(float64(value), 'g', -1, bitSize), nil, 0)
}

// Duration records value under key in the form time.ParseDuration reads back.
//
// Panics:
//   - If the builder is the zero value.
func (b ConfigBuilder) Duration(key string, value time.Duration) ConfigBuilder {
	return b.write(key, documentEntryScalar, value.String(), nil, 0)
}

// Text records the text value marshals to under key. The text must be one the
// target flag's parser reads back. A type whose MarshalText returns something
// else does not round-trip, for example the loaded contents of a file in place
// of its path. A MarshalText error is reported when the document is validated,
// naming the key and the origin.
//
// Panics:
//   - If the builder is the zero value.
//   - If value is a nil interface or a nil pointer.
func (b ConfigBuilder) Text(key string, value encoding.TextMarshaler) ConfigBuilder {
	b.requireDoc()

	if value == nil || isNilTextMarshaler(value) {
		panic("conga: ConfigBuilder.Text: nil TextMarshaler")
	}

	text, err := value.MarshalText()
	if err != nil {
		return b.write(key, documentEntryMarshalError, "", err, 0)
	}

	return b.write(key, documentEntryScalar, string(text), nil, 0)
}

// List records items under key as a list, each item kept as written. A nil or
// empty slice is an empty list; a slice flag takes it, and a map flag rejects
// it when the document is validated. The items are copied.
//
// Panics:
//   - If the builder is the zero value.
func (b ConfigBuilder) List(key string, items []string) ConfigBuilder {
	b.requireDoc()

	stored := slices.Clone(items)
	if stored == nil {
		stored = []string{}
	}

	entry := documentEntry{
		path:   b.path(key),
		kind:   documentEntryList,
		items:  stored,
		origin: b.origin,
		scope:  b.scope,
	}
	b.doc.record(entry)

	return b
}

// Map records every entry of entries under key, in sorted key order, into the
// section named key. The entries of one call form one write, so two keys that
// convert to the same map key fail when the flag is bound. A nil or empty map
// writes nothing.
//
// Panics:
//   - If the builder is the zero value.
//   - If key is empty.
func (b ConfigBuilder) Map(key string, entries map[string]string) ConfigBuilder {
	b.requireDoc()

	section := b.Section(key)
	call := len(b.doc.entries) + 1

	for _, entryKey := range slices.Sorted(maps.Keys(entries)) {
		section.write(entryKey, documentEntryScalar, entries[entryKey], nil, call)
	}

	return b
}

// documentEntryKind tells how a document entry stores its payload.
type documentEntryKind uint8

// documentEntry is one leaf written to a document: its path, payload, call
// number, and the origin and scope it was written with. A slot with a nil path
// is a superseded write. Consecutive live entries sharing a nonzero call
// number came from one [ConfigBuilder.Map] call and form one layer.
type documentEntry struct {
	path       []string
	kind       documentEntryKind
	raw        string
	items      []string
	marshalErr error
	call       int
	origin     string
	scope      string
}

// parsedInvocation carries the parsed command line facts shared by
// configuration resolution, bootstrap binding, and completion analysis.
type parsedInvocation struct {
	root            *spec.Command
	leaf            *spec.Command
	cmdChain        []*spec.Command
	flagValues      map[*spec.Flag][]string
	flagSpellings   map[*spec.Flag]string
	posTokens       []string
	leadingOperands int
	dashTokens      []string
	rawTokens       []string
}

// configRequest carries the parsed invocation into configuration resolution,
// together with the bootstrap error policy.
type configRequest struct {
	invocation        parsedInvocation
	tolerateBootstrap bool
}

// record stores entry, superseding an earlier write to the same leaf path. The
// superseded slot becomes a tombstone so surviving entries keep their write
// order.
func (d *ConfigDocument) record(entry documentEntry) {
	if d.index == nil {
		d.index = make(map[string]int)
	}

	key := entryPathKey(entry.path)
	if index, exists := d.index[key]; exists {
		d.entries[index] = documentEntry{}
	}

	d.index[key] = len(d.entries)
	d.entries = append(d.entries, entry)
}

// validate validates every entry against the command schema, populating dest
// with the resolved values, and returns the distinct non-empty origins in
// first-set order for provenance reporting. Origins are reported without their
// scopes, so the Config paths table lists each source once. On a validation
// failure the origins collected so far are returned alongside the error so the
// resolution can still name what it accepted.
func (d *ConfigDocument) validate(cmd *spec.Command, dest *configdata.Data) ([]string, error) {
	var origins []string

	live := slicex.Filter(d.entries, func(entry documentEntry) bool {
		return entry.path != nil
	})

	for index := 0; index < len(live); {
		entry := live[index]

		if entry.origin != "" {
			origins = append(origins, entry.origin)
		}

		if entry.kind == documentEntryMarshalError {
			return slicex.Unique(origins), marshalEntryError(entry)
		}

		object := decoder.NewObject()
		entryObject(object, entry)

		index++
		for entry.call != 0 && index < len(live) && live[index].call == entry.call {
			entryObject(object, live[index])
			index++
		}

		if err := configengine.ValidateDocument(object, cmd, dest, entry.origin, entry.scope); err != nil {
			return slicex.Unique(origins), err
		}
	}

	return slicex.Unique(origins), nil
}

func (b ConfigBuilder) requireDoc() {
	if b.doc == nil {
		panic("conga: zero ConfigBuilder; obtain one from ConfigDocument.From")
	}
}

func (b ConfigBuilder) path(key string) []string {
	return append(slices.Clip(b.section), key)
}

func (b ConfigBuilder) write(key string, kind documentEntryKind, raw string, marshalErr error, call int) ConfigBuilder {
	b.requireDoc()

	b.doc.record(documentEntry{
		path:       b.path(key),
		kind:       kind,
		raw:        raw,
		marshalErr: marshalErr,
		call:       call,
		origin:     b.origin,
		scope:      b.scope,
	})

	return b
}

func isNilTextMarshaler(value encoding.TextMarshaler) bool {
	reflected := reflect.ValueOf(value)

	return reflected.Kind() == reflect.Pointer && reflected.IsNil()
}

// entryPathKey encodes a path with a length prefix on each segment, so paths
// whose segments contain dots or other separators never collide.
func entryPathKey(path []string) string {
	var builder strings.Builder

	for _, segment := range path {
		builderx.WriteStrings(&builder, strconv.Itoa(len(segment)), ":", segment)
	}

	return builder.String()
}

// entryObject adds one entry to root: a section for every path segment but the
// last, then the value as a string, or a list of strings. Document values carry
// no position.
func entryObject(root *decoder.Object, entry documentEntry) {
	section := root

	for _, segment := range entry.path[:len(entry.path)-1] {
		section = section.Section(segment)
	}

	last := section.Set(entry.path[len(entry.path)-1])

	if entry.kind == documentEntryList {
		last.List(slicex.Map(entry.items, decoder.String)...)
	} else {
		last.String(entry.raw)
	}
}

func marshalEntryError(entry documentEntry) error {
	keyPath := strings.Join(entry.path, ".")
	originValue := configdata.Value{
		Origin:   entry.origin,
		Scope:    entry.scope,
		Document: true,
	}
	origin := originValue.KeyOriginText(keyPath)

	return &inputError{
		origins: []string{origin},
		msg:     entry.marshalErr.Error(),
		cause:   entry.marshalErr,
	}
}
