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
// Decoding follows [encoding/json/v2] semantics and rejects inputs that RFC 8259
// leaves ambiguous: duplicate object member names and invalid UTF-8 in strings are
// errors rather than silently accepted. Reported errors carry the byte offset and
// JSON pointer of the offending value. Syntax errors, trailing content after the
// first JSON document, and top-level values that are not objects (reported as
// "top-level JSON value must be an object") are errors. A JSON null document, an
// empty input, and an input of only RFC 8259 whitespace (space, tab, line feed,
// carriage return) decode to an empty map. Other whitespace, such as a form feed
// or a no-break space, is a syntax error.
//
// # Numbers
//
// A number reaches CONGA as its literal text, so 1.10 is "1.10", 8080.0 is
// "8080.0", and 1e500 is "1e500". CONGA coerces that text with the same
// parser as a command-line value: a string flag binds the literal as written,
// and an integer flag rejects 8080.0 and 1e3 like --port 8080.0. A number
// outside every Go numeric range decodes without error, and a numeric flag
// rejects it when it coerces the text.
package json

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
)

// Decode decodes JSON bytes into the generic map[string]any structure the configuration engine matches against flag bindings.
func Decode(data []byte) (map[string]any, error) {
	if len(bytes.Trim(data, " \t\r\n")) == 0 {
		return make(map[string]any), nil
	}

	var result map[string]any

	if err := json.Unmarshal(data, &result, json.WithUnmarshalers(json.UnmarshalFromFunc(decodeNumber))); err != nil {
		if semantic, ok := errors.AsType[*json.SemanticError](err); ok && semantic.JSONPointer == "" {
			return nil, &topLevelError{cause: semantic}
		}

		return nil, err
	}

	if result == nil {
		result = make(map[string]any)
	}

	return result, nil
}

// topLevelError reports a top-level JSON value that is not an object. Its cause
// is the json package's SemanticError, reachable through errors.As.
type topLevelError struct {
	cause *json.SemanticError
}

func (*topLevelError) Error() string {
	return "top-level JSON value must be an object"
}

func (e *topLevelError) Unwrap() error {
	return e.cause
}

// decodeNumber decodes a JSON number held in an any as its literal text. Other
// value kinds return errors.ErrUnsupported so the default decoding applies.
func decodeNumber(decoder *jsontext.Decoder, target *any) error {
	if decoder.PeekKind() != '0' {
		return errors.ErrUnsupported
	}

	raw, err := decoder.ReadValue()
	if err != nil {
		return err
	}

	*target = string(raw)

	return nil
}
