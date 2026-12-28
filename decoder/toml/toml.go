// Package toml provides the TOML configuration decoder for CONGA applications.
//
// Register [Decode] with conga.App.RegisterDecoder to enable TOML configuration support:
//
//	app.RegisterDecoder(".toml", toml.Decode)
//
// # Key Mapping
//
// A top-level TOML key matches a flag's config tag as written or, when it has
// no tag, the flag name spelled in the app's key casing (conga.ConfigKeyCase,
// kebab-case by default). Other spellings and letter cases are unknown
// keys:
//
//	# config.toml
//	http-port = 8080
//	database-url = "postgres://localhost/db"
//	max-retries = 5
//
// Parse failures are returned as errors, and an empty document decodes to an
// empty object.
//
// # Errors
//
// A parse error names its position as "line N, column N" and no file name. A column counts runes.
// The TOML library's DecodeError stays reachable through errors.As.
//
// # Typed values
//
// TOML values keep their types. A boolean for a field whose type has its own
// parser (UnmarshalText or a registered type) reaches that parser as
// written (method = true). A number or a date-time for such a field is an
// error with the note "but this setting takes a string". TOML hands CONGA only
// the value's type, so name = 1.10 and name = 1.1 both arrive as the float 1.1.
// Quote such values, name = "1.10". A time.Time field takes a quoted RFC 3339
// time. A plain string field rejects every typed value. A number or boolean
// field keeps taking a typed value (port = 8080).
//
// # Positions
//
// The TOML library reports no positions for keys and values, so entries have
// none, are in sorted key order, and an error about a value names the file
// only.
package toml

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/conga-sh/conga/decoder"
)

// Decode decodes TOML bytes into the object the configuration engine matches
// against flag bindings. Entries are in sorted key order and carry no source
// position.
func Decode(data []byte) (*decoder.Object, error) {
	var raw map[string]any

	if err := toml.Unmarshal(data, &raw); err != nil {
		return nil, wrapDecodeError(data, err)
	}

	return convertTable(raw)
}

// decodeError reports a TOML parse failure with its position. Its cause is the
// library's DecodeError, reachable through errors.As.
type decodeError struct {
	line    int
	column  int
	message string
	cause   error
}

func (e *decodeError) Error() string {
	return decoder.Pos{Line: e.line, Column: e.column}.String() + ": " + e.message
}

func (e *decodeError) Unwrap() error {
	return e.cause
}

// timeValue is a TOML date or time that renders as text.
type timeValue interface {
	MarshalText() ([]byte, error)
}

// wrapDecodeError gives a TOML DecodeError a position. The library counts a
// column in bytes, and the error reports it in runes. Any other error is
// returned as it is.
func wrapDecodeError(data []byte, err error) error {
	failure, ok := errors.AsType[*toml.DecodeError](err)
	if !ok {
		return err
	}

	line, column := failure.Position()
	if line <= 0 {
		return err
	}

	column = runeColumn(data, line, column)

	return &decodeError{
		line:    line,
		column:  column,
		message: strings.TrimPrefix(failure.Error(), "toml: "),
		cause:   failure,
	}
}

// runeColumn converts the byte column on a line to a rune column. A byte inside
// a character gives that character's column. A line or column outside the data
// is returned as it is.
func runeColumn(data []byte, line, column int) int {
	lines := bytes.Split(data, []byte("\n"))
	if line < 1 || line > len(lines) || column < 1 {
		return column
	}

	text := lines[line-1]
	if column-1 > len(text) {
		return column
	}

	runes := 0

	// The newline is the position after the last character.
	for start := range string(text) + "\n" {
		if start < column {
			runes++
		}
	}

	return runes
}

// convertTable converts a decoded table in sorted key order.
func convertTable(table map[string]any) (*decoder.Object, error) {
	object := decoder.NewObject()

	for _, key := range slices.Sorted(maps.Keys(table)) {
		value, err := convertValue(table[key])
		if err != nil {
			return nil, err
		}

		object.Set(key).Value(value)
	}

	return object, nil
}

// convertValue converts one decoded TOML value.
func convertValue(raw any) (decoder.Value, error) {
	switch typed := raw.(type) {
	case string:
		return decoder.String(typed), nil
	case bool:
		return decoder.Bool(typed), nil
	case int64:
		return decoder.Int(typed), nil
	case float64:
		return decoder.Float(typed), nil
	case time.Time:
		return convertTime(typed)
	case toml.LocalDateTime:
		return convertTime(typed)
	case toml.LocalDate:
		return convertTime(typed)
	case toml.LocalTime:
		return convertTime(typed)
	case []any:
		items := make([]decoder.Value, 0, len(typed))

		for _, element := range typed {
			item, err := convertValue(element)
			if err != nil {
				return decoder.Value{}, err
			}

			items = append(items, item)
		}

		return decoder.List(items...), nil
	case map[string]any:
		table, err := convertTable(typed)
		if err != nil {
			return decoder.Value{}, err
		}

		return decoder.ObjectValue(table), nil
	default:
		panic(fmt.Sprintf("toml: unexpected decoded value of type %T", raw))
	}
}

// convertTime writes a date or time in the text its field's parser reads.
func convertTime(value timeValue) (decoder.Value, error) {
	text, err := value.MarshalText()
	if err != nil {
		return decoder.Value{}, err
	}

	return decoder.Time(string(text)), nil
}
