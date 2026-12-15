// Package decoder provides the typed value tree that configuration decoders
// return to CONGA, and the Func signature a decoder has.
//
// A decoder turns the bytes of a configuration file into an [Object]. The
// object holds entries in the order the decoder sets them, which is the file's
// declaration order when the decoder can see it. Each entry has a key, a
// [Value] and optional source positions. CONGA matches the entries against the
// command's flags, reports the first bad key or value in that order, and names
// the position in the error when the decoder recorded one.
//
// Build an object with the fluent builders:
//
//	object := decoder.NewObject()
//	object.At(decoder.Pos{Line: 1, Column: 1}).Set("port").At(decoder.Pos{Line: 1, Column: 8}).Int(8080)
//	object.Section("database").Set("host").String("localhost")
//
// Every value carries a [Kind] and the text CONGA coerces into the flag's
// type. Numbers keep the text a decoder gives them, so a decoder that reads
// the exact source literal preserves 1.10 and 8080.0. The package holds no
// untyped values and has no way to build an object from a Go map, so a
// decoder cannot lose a number's spelling or an entry's position by
// accident.
//
// A repeated key is recorded on the object and reported by [Object.Duplicate].
// CONGA turns it into a configuration error that names the positions the
// decoder recorded for the repeat and for the first declaration. CONGA reports it
// before the other entries of the object that holds the key. A decoder
// should reject duplicates itself while it parses, with a message in the form
// "line N, column N: duplicate key", so the error names the file's own
// syntax.
package decoder

import (
	"slices"
	"strconv"
)

// The kinds of a value. A scalar's text is what CONGA coerces into a flag. The
// kind tells which syntax the source used, such as a number, a bool or a
// date, as opposed to a string. CONGA rejects a null where a value is
// expected. For a plain string field it rejects every bool, number and time
// kind. For another text field that has its own parser, a [KindBool] or
// [KindNumber] value reaches the parser as written, and CONGA rejects
// [KindInt], [KindUint], [KindFloat] and [KindTime], whose spelling a decoder
// may have normalized.
const (
	// KindNull is an explicit null. CONGA rejects it where a value is
	// expected; it binds nothing.
	KindNull Kind = iota
	// KindString is a string.
	KindString
	// KindBool is a boolean.
	KindBool
	// KindNumber is a number kept as its exact source literal.
	KindNumber
	// KindInt is a signed integer.
	KindInt
	// KindUint is an unsigned integer.
	KindUint
	// KindFloat is a floating-point number.
	KindFloat
	// KindTime is a date, a time or a date-time.
	KindTime
	// KindList is a list of values.
	KindList
	// KindObject is an object, which names a section or a map.
	KindObject
)

// Func decodes the bytes of a configuration file into an object. A nil object
// stands for an empty one.
type Func func(data []byte) (*Object, error)

// Pos is a 1-based source position. The zero value means no position.
type Pos struct {
	Line   int
	Column int
}

// Valid reports whether the position names a line.
func (p Pos) Valid() bool {
	return p.Line > 0
}

// String renders the position as "line N, column N", as "line N" when it has
// no column, and as "" when it is not valid.
func (p Pos) String() string {
	switch {
	case !p.Valid():
		return ""
	case p.Column > 0:
		return "line " + strconv.Itoa(p.Line) + ", column " + strconv.Itoa(p.Column)
	default:
		return "line " + strconv.Itoa(p.Line)
	}
}

// Kind classifies a value.
type Kind uint8

// String returns the lower-case name of the kind.
func (k Kind) String() string {
	switch k {
	case KindNull:
		return "null"
	case KindString:
		return "string"
	case KindBool:
		return "bool"
	case KindNumber:
		return "number"
	case KindInt:
		return "int"
	case KindUint:
		return "uint"
	case KindFloat:
		return "float"
	case KindTime:
		return "time"
	case KindList:
		return "list"
	case KindObject:
		return "object"
	default:
		return "unknown"
	}
}

// Entry is one key of an object with its value and the key's position. It is
// a read-only record, and changing an Entry leaves the object unchanged.
type Entry struct {
	Key    string
	KeyPos Pos
	Value  Value
}

// DuplicateKey records the first repeated key of an object.
type DuplicateKey struct {
	// Key is the repeated key.
	Key string
	// Pos is where the key repeats.
	Pos Pos
	// FirstPos is where the key was first declared.
	FirstPos Pos
}

// Value is one decoded value. Build one with the constructors in this package.
type Value struct {
	kind   Kind
	text   string
	items  []Value
	object *Object
	pos    Pos
}

// Kind returns the value's kind.
func (v Value) Kind() Kind {
	return v.kind
}

// Text returns the text of a scalar, and "" for null, a list and an object.
func (v Value) Text() string {
	return v.text
}

// Items returns a copy of a list's items, and nil for any other kind. The copy
// is independent of the value.
func (v Value) Items() []Value {
	return slices.Clone(v.items)
}

// Object returns an object's content, and nil for any other kind.
func (v Value) Object() *Object {
	return v.object
}

// Pos returns where the value starts, or the zero Pos.
func (v Value) Pos() Pos {
	return v.pos
}

// At returns a copy of the value that starts at pos.
func (v Value) At(pos Pos) Value {
	v.pos = pos

	return v
}

// Object holds entries in the order they are declared. The zero value is an
// empty object ready to use.
type Object struct {
	entries   []Entry
	index     map[string]int
	duplicate *DuplicateKey
}

// NewObject returns an empty object.
func NewObject() *Object {
	return &Object{}
}

// At returns a builder whose next Set or Section records keyPos as the key's
// position.
//
// Panics:
//   - If the object is nil.
func (o *Object) At(keyPos Pos) KeyBuilder {
	o.require("At")

	return KeyBuilder{object: o, keyPos: keyPos}
}

// Set returns a builder for the value of key. Setting a key twice records the
// repeat (see [Object.Duplicate]) and keeps the first value.
//
// Panics:
//   - If the object is nil.
func (o *Object) Set(key string) EntryBuilder {
	o.require("Set")

	return EntryBuilder{object: o, key: key}
}

// Section returns the object under name, creating an empty one when the key
// is new. A name that already holds a value other than an object records a
// repeat and returns a detached object.
//
// Panics:
//   - If the object is nil.
func (o *Object) Section(name string) *Object {
	o.require("Section")

	return o.section(name, Pos{})
}

// Entries returns the entries in declaration order as a new slice. Each
// Entry is a copy, so the object stays unchanged when one is modified.
func (o *Object) Entries() []Entry {
	if o == nil {
		return nil
	}

	return slices.Clone(o.entries)
}

// Len returns the number of entries.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}

	return len(o.entries)
}

// Duplicate returns the first repeated key, and false when no key repeated.
func (o *Object) Duplicate() (DuplicateKey, bool) {
	if o == nil || o.duplicate == nil {
		return DuplicateKey{}, false
	}

	return *o.duplicate, true
}

// KeyBuilder carries a key position to the next Set or Section.
type KeyBuilder struct {
	object *Object
	keyPos Pos
}

// Set returns a builder for the value of key, at the position given to
// [Object.At].
//
// Panics:
//   - If the builder is the zero value.
func (b KeyBuilder) Set(key string) EntryBuilder {
	b.require("Set")

	return EntryBuilder{
		object: b.object,
		key:    key,
		keyPos: b.keyPos,
	}
}

// Section is [Object.Section] with the key at the position given to
// [Object.At].
//
// Panics:
//   - If the builder is the zero value.
func (b KeyBuilder) Section(name string) *Object {
	b.require("Section")

	return b.object.section(name, b.keyPos)
}

// EntryBuilder sets the value of one key. Every terminal method returns the
// object, so a key position never carries over to the next key.
type EntryBuilder struct {
	object *Object
	key    string
	keyPos Pos
	valPos Pos
}

// At sets the position the value starts at.
func (b EntryBuilder) At(valPos Pos) EntryBuilder {
	b.valPos = valPos

	return b
}

// Value sets the entry to value. A position given with At replaces the
// value's own.
//
// Panics:
//   - If the builder is the zero value.
func (b EntryBuilder) Value(value Value) *Object {
	b.require()

	if b.valPos.Valid() {
		value.pos = b.valPos
	}

	b.object.add(b.key, b.keyPos, value)

	return b.object
}

// Null sets the entry to null.
func (b EntryBuilder) Null() *Object {
	return b.Value(Null())
}

// String sets the entry to a string.
func (b EntryBuilder) String(text string) *Object {
	return b.Value(String(text))
}

// Bool sets the entry to a boolean.
func (b EntryBuilder) Bool(value bool) *Object {
	return b.Value(Bool(value))
}

// Number sets the entry to a number kept as its exact source literal.
func (b EntryBuilder) Number(raw string) *Object {
	return b.Value(Number(raw))
}

// Int sets the entry to a signed integer.
func (b EntryBuilder) Int[T int | int8 | int16 | int32 | int64](value T) *Object {
	return b.Value(Int(value))
}

// Uint sets the entry to an unsigned integer.
func (b EntryBuilder) Uint[T uint | uint8 | uint16 | uint32 | uint64](value T) *Object {
	return b.Value(Uint(value))
}

// Float sets the entry to a floating-point number.
func (b EntryBuilder) Float[T float32 | float64](value T) *Object {
	return b.Value(Float(value))
}

// Time sets the entry to a date, a time or a date-time written as raw.
func (b EntryBuilder) Time(raw string) *Object {
	return b.Value(Time(raw))
}

// List sets the entry to a list.
func (b EntryBuilder) List(items ...Value) *Object {
	return b.Value(List(items...))
}

// Object sets the entry to nested. A nil object becomes an empty one.
func (b EntryBuilder) Object(nested *Object) *Object {
	return b.Value(ObjectValue(nested))
}

// Null returns a null value.
func Null() Value {
	return Value{kind: KindNull}
}

// String returns a string value.
func String(text string) Value {
	return Value{kind: KindString, text: text}
}

// Bool returns a boolean value.
func Bool(value bool) Value {
	return Value{kind: KindBool, text: strconv.FormatBool(value)}
}

// Number returns a number kept as its exact source literal.
func Number(raw string) Value {
	return Value{kind: KindNumber, text: raw}
}

// Int returns a signed integer value. The type set lists the
// plain integer types only, so a call with a time.Duration fails to compile.
func Int[T int | int8 | int16 | int32 | int64](value T) Value {
	return Value{kind: KindInt, text: strconv.FormatInt(int64(value), 10)}
}

// Uint returns an unsigned integer value.
func Uint[T uint | uint8 | uint16 | uint32 | uint64](value T) Value {
	return Value{kind: KindUint, text: strconv.FormatUint(uint64(value), 10)}
}

// Float returns a floating-point value written in the shortest text that
// reads back exactly. A float32 formats with its own precision, so
// float32(0.1) is "0.1".
func Float[T float32 | float64](value T) Value {
	bitSize := 64

	// 1<<24+1 is the first integer a float32 cannot hold.
	if T(1<<24)+1 == T(1<<24) {
		bitSize = 32
	}

	return Value{kind: KindFloat, text: strconv.FormatFloat(float64(value), 'g', -1, bitSize)}
}

// Time returns a date, time or date-time value written as raw, in the text
// the target field's parser reads.
func Time(raw string) Value {
	return Value{kind: KindTime, text: raw}
}

// List returns a list value. The items are copied.
func List(items ...Value) Value {
	return Value{kind: KindList, items: slices.Clone(items)}
}

// ObjectValue returns an object value. A nil object becomes an empty one.
func ObjectValue(object *Object) Value {
	if object == nil {
		object = NewObject()
	}

	return Value{kind: KindObject, object: object}
}

func (o *Object) require(method string) {
	if o == nil {
		panic("decoder: Object." + method + " on a nil Object")
	}
}

// add appends an entry, or records a repeat and keeps the first.
func (o *Object) add(key string, keyPos Pos, value Value) {
	if first, exists := o.index[key]; exists {
		o.repeat(key, keyPos, o.entries[first].KeyPos)

		return
	}

	if o.index == nil {
		o.index = make(map[string]int)
	}

	o.index[key] = len(o.entries)
	o.entries = append(o.entries, Entry{
		Key:    key,
		KeyPos: keyPos,
		Value:  value,
	})
}

func (o *Object) repeat(key string, pos, firstPos Pos) {
	if o.duplicate == nil {
		o.duplicate = &DuplicateKey{
			Key:      key,
			Pos:      pos,
			FirstPos: firstPos,
		}
	}
}

func (o *Object) section(name string, keyPos Pos) *Object {
	if position, exists := o.index[name]; exists {
		existing := o.entries[position]
		if existing.Value.kind == KindObject {
			return existing.Value.object
		}

		o.repeat(name, keyPos, existing.KeyPos)

		return NewObject()
	}

	nested := NewObject()
	o.add(name, keyPos, ObjectValue(nested))

	return nested
}

func (b KeyBuilder) require(method string) {
	if b.object == nil {
		panic("decoder: zero KeyBuilder." + method + "; obtain one from Object.At")
	}
}

func (b EntryBuilder) require() {
	if b.object == nil {
		panic("decoder: zero EntryBuilder; obtain one from Object.Set")
	}
}
