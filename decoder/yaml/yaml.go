// Package yaml provides the YAML configuration decoder for CONGA applications.
//
// Register [Decode] with conga.App.RegisterDecoder to enable YAML configuration support:
//
//	app.RegisterDecoder(".yaml", yaml.Decode)
//	app.RegisterDecoder(".yml", yaml.Decode)
//
// # Key Mapping
//
// A top-level YAML key matches a flag's config tag as written or, when it has
// no tag, the flag name spelled in the app's key casing (conga.ConfigKeyCase,
// kebab-case by default). Other spellings and letter cases are unknown
// keys:
//
//	# config.yaml
//	http-port: 8080
//	database-url: "postgres://localhost/db"
//	max-retries: 5
//
// Parse failures are returned as errors, and an empty document decodes to an
// empty map. A top-level value that is not a mapping, such as a list or a
// scalar, is an error. A null document decodes to an empty map.
//
// # Scalars as written
//
// A plain scalar reaches CONGA as the text written in the file, so "port:
// 0755" is "0755", "name: 1.10" is "1.10", "when: 2024-01-02" is
// "2024-01-02", and "limit: 1_000" is "1_000". CONGA coerces that text with
// the same parser as a command-line value, so a literal the command line
// rejects for the flag's type (0755 or 1_000 for an integer, .inf for a
// float, a date that is not RFC 3339 for a time.Time) is rejected here too.
// Null spellings (~, null, and an empty value) stay nil. A quoted scalar keeps
// its YAML type.
//
// # Tags
//
// Every explicit tag is an error. This covers core tags such as !!int 07 and
// local tags such as !secret, because values are read as written and tags are
// not resolved. The error names the tag and its position as "line N, column
// N".
package yaml

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v4"
)

// Decode decodes YAML bytes into the generic map[string]any structure the configuration engine matches against flag bindings.
func Decode(data []byte) (map[string]any, error) {
	var document yaml.Node

	loader, err := yaml.NewLoader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	if err := loader.Load(&document); err != nil {
		if errors.Is(err, io.EOF) {
			return make(map[string]any), nil
		}

		return nil, err
	}

	var extra yaml.Node
	if err := loader.Load(&extra); !errors.Is(err, io.EOF) {
		return nil, &trailingDocumentError{}
	}

	if err := checkTopLevel(&document); err != nil {
		return nil, err
	}

	if err := asText(&document); err != nil {
		return nil, err
	}

	var result map[string]any
	if err := document.Decode(&result); err != nil {
		return nil, err
	}

	if result == nil {
		result = make(map[string]any)
	}

	return result, nil
}

// trailingDocumentError reports content after the YAML document. The decoder
// found the problem itself, so it has no cause.
type trailingDocumentError struct{}

func (*trailingDocumentError) Error() string {
	return "trailing garbage after YAML document"
}

// topLevelError reports a top-level YAML value that is not a mapping. The
// decoder found the problem itself, so it has no cause.
type topLevelError struct{}

func (*topLevelError) Error() string {
	return "top-level YAML document must be a mapping"
}

// tagError reports an explicit YAML tag. The decoder found the problem
// itself, so it has no cause.
type tagError struct {
	tag    string
	line   int
	column int
}

func (e *tagError) Error() string {
	return fmt.Sprintf("line %d, column %d: YAML tag %q is not supported", e.line, e.column, e.tag)
}

// Note says why a tag has no meaning.
func (*tagError) Note() string {
	return "values are read as written, without resolving tags"
}

// checkTopLevel rejects a document whose top-level value is neither a mapping
// nor null, so the caller sees one message instead of go-yaml v4's Go type
// error.
func checkTopLevel(document *yaml.Node) error {
	if len(document.Content) == 0 {
		return nil
	}

	root := document.Content[0]
	if root.Kind != yaml.MappingNode && root.ShortTag() != "!!null" {
		return &topLevelError{}
	}

	return nil
}

// asText returns a tagError for the first node with an explicit tag. go-yaml v4
// keeps the bare tag ! without setting TaggedStyle, so the check also tests for
// it by name. Every other plain scalar except null, merge keys and strings is
// tagged !!str, so go-yaml v4 decodes it to its source text. The walk follows
// Content and never Alias, so it visits each node once and ends on a cyclic
// document.
func asText(node *yaml.Node) error {
	if node.Style&yaml.TaggedStyle != 0 || node.Tag == "!" {
		return &tagError{tag: node.Tag, line: node.Line, column: node.Column}
	}

	if node.Kind == yaml.ScalarNode && node.Style == 0 {
		switch node.ShortTag() {
		case "!!null", "!!merge", "!!str":
		default:
			node.Tag = "!!str"
		}
	}

	for _, child := range node.Content {
		if err := asText(child); err != nil {
			return err
		}
	}

	return nil
}
