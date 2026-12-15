// Package json provides the JSON configuration decoder for CONGA applications.
//
// Register [Decode] with conga.App.RegisterDecoder to enable JSON configuration support:
//
//	app.RegisterDecoder(".json", json.Decode)
//
// # Key Mapping
//
// A top-level JSON key matches a flag's config tag as written or, when it has
// no tag, the flag name spelled in the app's key casing (conga.ConfigKeyCase,
// kebab-case by default). Other spellings and letter cases are unknown
// keys:
//
//	{
//	  "port": 8080,
//	  "database-url": "postgres://localhost/db",
//	  "max-retries": 5
//	}
//
// # Strictness
//
// Decoding reads tokens with [encoding/json/jsontext], which rejects inputs
// that RFC 8259 leaves ambiguous. Duplicate object member names and invalid
// UTF-8 in strings are errors rather than silently accepted. Syntax errors, trailing content after the
// first JSON document, and top-level values that are not objects are errors. A
// JSON null document, an empty input, and an input of only RFC 8259 whitespace
// (space, tab, line feed, carriage return) decode to an empty object. Other
// whitespace, such as a form feed or a no-break space, is a syntax error.
//
// # Errors
//
// An error names its position as "line N, column N" and no file name, with the
// column counted in characters. A duplicate key names the line and column of
// its first declaration. The jsontext package's SyntacticError stays reachable
// through errors.As.
//
// # Positions
//
// Every key, value and list item carries its line and column, which CONGA adds
// to the "from:" line of an error about it.
//
// # Numbers and booleans
//
// A number is a number value that keeps its literal text, so 1.10 is "1.10",
// 8080.0 is "8080.0", and 1e500 is "1e500". CONGA coerces that text with the
// same parser as a command-line value, so an integer flag rejects 8080.0 and
// 1e3 as it rejects --port 8080.0. A number outside every Go numeric range decodes without
// error, and a numeric flag rejects it when it coerces the text. A boolean is a
// bool value.
//
// A number or a boolean for a text field whose type has its own parser
// (UnmarshalText, a registered type, or url.URL) reaches that parser as
// written, as on the command line ({"signal": 15}, {"x": 1.10}). A plain string
// field rejects a number or a boolean instead of using its text, so quote the
// value, {"name": "1.10"}. CONGA rejects a null wherever a value is expected,
// instead of binding an empty value.
package json

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"
	"slices"
	"sort"
	"strconv"
	"unicode/utf8"

	"github.com/conga-sh/conga/decoder"
)

// Decode decodes JSON bytes into the object the configuration engine matches
// against flag bindings. Every key, value and list
// item carries its source position.
func Decode(data []byte) (*decoder.Object, error) {
	if len(bytes.Trim(data, " \t\r\n")) == 0 {
		return decoder.NewObject(), nil
	}

	reader := &reader{
		decoder: jsontext.NewDecoder(bytes.NewReader(data)),
		data:    data,
		lines:   newLineIndex(data),
	}

	return reader.document()
}

// syntaxError reports a JSON syntax error with its position. Its cause is the
// jsontext package's SyntacticError, reachable through errors.As.
type syntaxError struct {
	pos     decoder.Pos
	message string
	cause   error
}

func (e *syntaxError) Error() string {
	return e.pos.String() + ": " + e.message
}

func (e *syntaxError) Unwrap() error {
	return e.cause
}

// duplicateKeyError reports an object member name that repeats. Its cause is
// the jsontext package's SyntacticError, which wraps jsontext.ErrDuplicateName.
type duplicateKeyError struct {
	key      string
	pos      decoder.Pos
	firstPos decoder.Pos
	cause    error
}

func (e *duplicateKeyError) Error() string {
	return e.pos.String() + ": duplicate key " + strconv.Quote(e.key) + ", first declared at " + e.firstPos.String()
}

func (e *duplicateKeyError) Unwrap() error {
	return e.cause
}

// topLevelError reports a top-level JSON value that is not an object. The
// decoder found the problem itself, so it has no cause.
type topLevelError struct {
	pos decoder.Pos
}

func (e *topLevelError) Error() string {
	return e.pos.String() + ": top-level JSON value must be an object"
}

// trailingTokenError reports content after the JSON document. The decoder
// found the problem itself, so it has no cause.
type trailingTokenError struct {
	pos decoder.Pos
}

func (e *trailingTokenError) Error() string {
	return e.pos.String() + ": trailing content after JSON document"
}

// reader walks a JSON document token by token, building the object tree and
// recording where each key, value and item starts.
type reader struct {
	decoder *jsontext.Decoder
	data    []byte
	lines   lineIndex
}

// document reads the whole input, which is an object or null and nothing
// after it.
func (r *reader) document() (*decoder.Object, error) {
	rootPos := r.nextPos()

	token, err := r.decoder.ReadToken()
	if err != nil {
		return nil, r.wrap(err, nil, rootPos)
	}

	result := decoder.NewObject()

	switch token.Kind() {
	case '{':
		result, err = r.object()
		if err != nil {
			return nil, err
		}
	case 'n':
	default:
		return nil, &topLevelError{pos: rootPos}
	}

	trailingPos := r.nextPos()

	if _, err := r.decoder.ReadToken(); err == nil {
		return nil, &trailingTokenError{pos: trailingPos}
	} else if !errors.Is(err, io.EOF) {
		return nil, r.wrap(err, nil, trailingPos)
	}

	return result, nil
}

// object reads the members of an object whose opening brace was read.
func (r *reader) object() (*decoder.Object, error) {
	object := decoder.NewObject()

	for r.decoder.PeekKind() != '}' {
		keyPos := r.nextPos()

		keyToken, err := r.decoder.ReadToken()
		if err != nil {
			return nil, r.wrap(err, object, keyPos)
		}

		// A token is void once the decoder reads again, so keep its text now.
		key := keyToken.String()

		value, err := r.value()
		if err != nil {
			return nil, err
		}

		object.At(keyPos).Set(key).Value(value)
	}

	if _, err := r.decoder.ReadToken(); err != nil {
		return nil, r.wrap(err, nil, decoder.Pos{})
	}

	return object, nil
}

// list reads the items of an array whose opening bracket was read.
func (r *reader) list() (decoder.Value, error) {
	var items []decoder.Value

	for r.decoder.PeekKind() != ']' {
		item, err := r.value()
		if err != nil {
			return decoder.Value{}, err
		}

		items = append(items, item)
	}

	if _, err := r.decoder.ReadToken(); err != nil {
		return decoder.Value{}, r.wrap(err, nil, decoder.Pos{})
	}

	return decoder.List(items...), nil
}

// value reads one value and tags it with where it starts.
func (r *reader) value() (decoder.Value, error) {
	pos := r.nextPos()

	token, err := r.decoder.ReadToken()
	if err != nil {
		return decoder.Value{}, r.wrap(err, nil, pos)
	}

	switch token.Kind() {
	case '{':
		object, err := r.object()
		if err != nil {
			return decoder.Value{}, err
		}

		return decoder.ObjectValue(object).At(pos), nil
	case '[':
		list, err := r.list()
		if err != nil {
			return decoder.Value{}, err
		}

		return list.At(pos), nil
	case '"':
		return decoder.String(token.String()).At(pos), nil
	case '0':
		return decoder.Number(token.String()).At(pos), nil
	case 't', 'f':
		return decoder.Bool(token.Bool()).At(pos), nil
	default:
		return decoder.Null().At(pos), nil
	}
}

// wrap turns a jsontext error into an error that names its position. A
// repeated member name reports where the first one was read from object.
// fallback is the position of the token being read, used when the error
// carries no offset.
func (r *reader) wrap(err error, object *decoder.Object, fallback decoder.Pos) error {
	syntactic, ok := errors.AsType[*jsontext.SyntacticError](err)
	if !ok {
		return err
	}

	if errors.Is(syntactic, jsontext.ErrDuplicateName) && object != nil {
		key := syntactic.JSONPointer.LastToken()

		first := slices.IndexFunc(object.Entries(), func(entry decoder.Entry) bool { return entry.Key == key })
		if first >= 0 {
			return &duplicateKeyError{
				key:      key,
				pos:      fallback,
				firstPos: object.Entries()[first].KeyPos,
				cause:    syntactic,
			}
		}
	}

	pos := r.lines.pos(syntactic.ByteOffset)
	if syntactic.ByteOffset == 0 && fallback.Valid() {
		pos = fallback
	}

	return &syntaxError{
		pos:     pos,
		message: syntactic.Err.Error(),
		cause:   syntactic,
	}
}

// nextPos returns the position of the next token, found at the input offset
// past any whitespace and the one structural separator that precedes it.
func (r *reader) nextPos() decoder.Pos {
	offset := int(r.decoder.InputOffset())

	offset = skipWhitespace(r.data, offset)
	if offset < len(r.data) && (r.data[offset] == ',' || r.data[offset] == ':') {
		offset = skipWhitespace(r.data, offset+1)
	}

	return r.lines.pos(int64(offset))
}

// lineIndex converts byte offsets to line and column positions.
type lineIndex struct {
	data       []byte
	lineStarts []int // the offset where each line starts
}

func newLineIndex(data []byte) lineIndex {
	starts := []int{0}

	for offset, char := range data {
		if char == '\n' {
			starts = append(starts, offset+1)
		}
	}

	return lineIndex{data: data, lineStarts: starts}
}

// pos returns the 1-based line and the 1-based column, counted in UTF-8
// characters, of a byte offset.
func (l lineIndex) pos(offset int64) decoder.Pos {
	target := int(min(max(offset, 0), int64(len(l.data))))

	line := sort.Search(len(l.lineStarts), func(i int) bool { return l.lineStarts[i] > target })

	return decoder.Pos{Line: line, Column: utf8.RuneCount(l.data[l.lineStarts[line-1]:target]) + 1}
}

// skipWhitespace returns the offset of the first byte at or after offset that
// is not RFC 8259 whitespace.
func skipWhitespace(data []byte, offset int) int {
	for offset < len(data) {
		switch data[offset] {
		case ' ', '\t', '\r', '\n':
			offset++
		default:
			return offset
		}
	}

	return offset
}
