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
// empty object. A top-level value that is not a mapping, such as a list or a
// scalar, is an error. A null document decodes to an empty object.
//
// # Errors
//
// An error names its position as "line N, column N" and no file name. When
// YAML reports several errors, the message is the first one followed by the
// count of the others, and the context YAML gives (such as "while parsing a
// flow sequence") is the error's note. A repeated mapping key is an error that
// names the line and column of its first declaration. The YAML library's
// LoadError stays reachable through errors.As.
//
// # Positions
//
// Every key, value and list item carries its line and column, which CONGA adds
// to the "from:" line of an error about it. A key that a "<<" merge supplies
// and every value under it carry the position of the "<<" key. Every value
// under an alias carries the position of the alias.
//
// # Scalars as written
//
// A plain scalar reaches CONGA as the text written in the file, so "port:
// 0755" is "0755", "name: 1.10" is "1.10", "when: 2024-01-02" is
// "2024-01-02", and "limit: 1_000" is "1_000". CONGA coerces that text with
// the same parser as a command-line value, so a literal the command line
// rejects for the flag's type (0755 or 1_000 for an integer, .inf for a
// float, a date that is not RFC 3339 for a time.Time) is rejected here too.
// Null spellings (~, null, and an empty value) decode to a null value. A quoted
// scalar keeps its YAML type.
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
	"maps"
	"slices"
	"strconv"

	"go.yaml.in/yaml/v4"

	"github.com/conga-sh/conga/decoder"
)

// maxAliasDepth bounds the walk along a chain of aliases that names a key.
const maxAliasDepth = 64

// Decode decodes YAML bytes into the object the configuration engine matches
// against flag bindings. Every key, value and list
// item carries its source position.
func Decode(data []byte) (*decoder.Object, error) {
	var document yaml.Node

	loader, err := yaml.NewLoader(bytes.NewReader(data))
	if err != nil {
		return nil, wrapLoadError(err)
	}

	if err := loader.Load(&document); err != nil {
		if errors.Is(err, io.EOF) {
			return decoder.NewObject(), nil
		}

		return nil, wrapLoadError(err)
	}

	var extra yaml.Node

	err = loader.Load(&extra)
	if err == nil {
		return nil, &trailingDocumentError{pos: trailingPos(&extra)}
	}

	if !errors.Is(err, io.EOF) {
		return nil, wrapLoadError(err)
	}

	if err := checkTopLevel(&document); err != nil {
		return nil, err
	}

	if err := asText(&document); err != nil {
		return nil, err
	}

	if err := checkDuplicates(&document); err != nil {
		return nil, err
	}

	var decoded map[string]any
	if err := document.Decode(&decoded); err != nil {
		return nil, wrapLoadError(err)
	}

	if len(document.Content) == 0 || decoded == nil {
		return decoder.NewObject(), nil
	}

	return convertMapping(document.Content[0], decoded, decoder.Pos{}), nil
}

// loadError reports a failure of the YAML library with its position. Its cause
// is the library's LoadError, reachable through errors.As.
type loadError struct {
	pos     decoder.Pos
	message string
	others  int
	note    string
	cause   error
}

func (e *loadError) Error() string {
	message := e.message
	if e.pos.Valid() {
		message = e.pos.String() + ": " + message
	}

	if e.others > 0 {
		message += ", and " + strconv.Itoa(e.others) + " other error(s)"
	}

	return message
}

// Note returns the context YAML gives for the error, or "".
func (e *loadError) Note() string {
	return e.note
}

func (e *loadError) Unwrap() error {
	return e.cause
}

// trailingDocumentError reports content after the YAML document. The decoder
// found the problem itself, so it has no cause.
type trailingDocumentError struct {
	pos decoder.Pos
}

func (e *trailingDocumentError) Error() string {
	return withPos(e.pos, "trailing garbage after YAML document")
}

// topLevelError reports a top-level YAML value that is not a mapping. The
// decoder found the problem itself, so it has no cause.
type topLevelError struct {
	pos decoder.Pos
}

func (e *topLevelError) Error() string {
	return withPos(e.pos, "top-level YAML document must be a mapping")
}

// tagError reports an explicit YAML tag. The decoder found the problem
// itself, so it has no cause.
type tagError struct {
	tag string
	pos decoder.Pos
}

func (e *tagError) Error() string {
	return fmt.Sprintf("%s: YAML tag %q is not supported", e.pos, e.tag)
}

// Note says why a tag has no meaning.
func (*tagError) Note() string {
	return "values are read as written, without resolving tags"
}

// duplicateKeyError reports a mapping key written twice. The decoder found the
// problem itself, so it has no cause.
type duplicateKeyError struct {
	key      string
	pos      decoder.Pos
	firstPos decoder.Pos
}

func (e *duplicateKeyError) Error() string {
	return fmt.Sprintf("%s: duplicate key %q, first declared at %s", e.pos, e.key, e.firstPos)
}

// withPos prefixes message with the position when there is one.
func withPos(pos decoder.Pos, message string) string {
	if !pos.Valid() {
		return message
	}

	return pos.String() + ": " + message
}

// nodePos returns where a node starts.
func nodePos(node *yaml.Node) decoder.Pos {
	return decoder.Pos{Line: node.Line, Column: node.Column}
}

// trailingPos returns where the content after the document starts.
func trailingPos(extra *yaml.Node) decoder.Pos {
	if len(extra.Content) > 0 {
		return nodePos(extra.Content[0])
	}

	return nodePos(extra)
}

// wrapLoadError gives a failure of the YAML library a position, a note and the
// count of its other errors. Any other error is returned as it is.
func wrapLoadError(err error) error {
	var others int

	if multiple, ok := errors.AsType[*yaml.LoadErrors](err); ok {
		others = len(multiple.Errors) - 1
	}

	failure, ok := errors.AsType[*yaml.LoadError](err)
	if !ok {
		return err
	}

	wrapped := &loadError{
		pos:     decoder.Pos{Line: failure.Mark.Line, Column: failure.Mark.Column},
		message: failure.Message,
		others:  max(others, 0),
		cause:   err,
	}

	if failure.ContextMsg != "" {
		wrapped.note = failure.ContextMsg

		if failure.ContextMark.Line > 0 {
			contextPos := decoder.Pos{Line: failure.ContextMark.Line, Column: failure.ContextMark.Column}
			wrapped.note += " (at " + contextPos.String() + ")"
		}
	}

	return wrapped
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
		return &topLevelError{pos: nodePos(root)}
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
		return &tagError{tag: node.Tag, pos: nodePos(node)}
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

// isMergeKey reports whether a key node is the "<<" merge key. A quoted "<<"
// and an alias are ordinary keys.
func isMergeKey(key *yaml.Node) bool {
	return key.Kind != yaml.AliasNode && key.ShortTag() == "!!merge"
}

// resolveAlias follows a chain of aliases to the node they name.
func resolveAlias(node *yaml.Node) *yaml.Node {
	for range maxAliasDepth {
		if node.Kind != yaml.AliasNode || node.Alias == nil {
			break
		}

		node = node.Alias
	}

	return node
}

// keyName returns the text of a mapping key and whether it is a text key. A
// null key and a key that is a list or a mapping have no name.
func keyName(key *yaml.Node) (string, bool) {
	resolved := resolveAlias(key)
	if resolved.Kind != yaml.ScalarNode || resolved.ShortTag() == "!!null" {
		return "", false
	}

	return resolved.Value, true
}

// checkDuplicates returns a duplicateKeyError for the first key a mapping
// writes twice. It checks the keys as written, before go-yaml resolves merges,
// so a key written over a merged key is not a repeat. The walk follows Content
// and never Alias.
func checkDuplicates(node *yaml.Node) error {
	if node.Kind == yaml.MappingNode {
		first := make(map[string]*yaml.Node, len(node.Content)/2)

		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i]
			if isMergeKey(key) {
				continue
			}

			name, isText := keyName(key)
			if !isText {
				continue
			}

			if earlier, repeated := first[name]; repeated {
				return &duplicateKeyError{
					key:      name,
					pos:      nodePos(key),
					firstPos: nodePos(earlier),
				}
			}

			first[name] = key
		}
	}

	for _, child := range node.Content {
		if err := checkDuplicates(child); err != nil {
			return err
		}
	}

	return nil
}

// convertMapping builds an object from a mapping node and the map go-yaml
// decoded from it. The keys the mapping writes come first, in file order. The
// keys left over came from a merge, and follow in sorted order at the position
// of the "<<" key.
func convertMapping(node *yaml.Node, decoded map[string]any, fallback decoder.Pos) *decoder.Object {
	object := decoder.NewObject()
	written := make(map[string]bool, len(decoded))
	mergePos := fallback

	for i := 0; i+1 < len(node.Content); i += 2 {
		key, valueNode := node.Content[i], node.Content[i+1]

		if isMergeKey(key) {
			mergePos = nodePos(key)

			continue
		}

		name, isText := keyName(key)
		if !isText {
			continue
		}

		value, present := decoded[name]
		if !present {
			continue
		}

		converted := convertNode(valueNode, value)
		written[name] = true

		object.At(nodePos(key)).Set(name).Value(converted)
	}

	for _, name := range slices.Sorted(maps.Keys(decoded)) {
		if written[name] {
			continue
		}

		converted := convertDecoded(decoded[name], mergePos)
		object.At(mergePos).Set(name).Value(converted)
	}

	return object
}

// convertNode converts a decoded value alongside the node it came from.
func convertNode(node *yaml.Node, decoded any) decoder.Value {
	pos := nodePos(node)

	switch node.Kind {
	case yaml.AliasNode:
		return convertDecoded(decoded, pos)
	case yaml.MappingNode:
		mapping := stringKeys(decoded)
		object := convertMapping(node, mapping, pos)

		return decoder.ObjectValue(object).At(pos)
	case yaml.SequenceNode:
		sequence, isSequence := decoded.([]any)
		if !isSequence || len(sequence) != len(node.Content) {
			brokenInvariant(decoded)
		}

		items := make([]decoder.Value, 0, len(sequence))

		for i, itemNode := range node.Content {
			item := convertNode(itemNode, sequence[i])
			items = append(items, item)
		}

		return decoder.List(items...).At(pos)
	default:
		return convertDecoded(decoded, pos)
	}
}

// convertDecoded converts the decoded content of an alias or of a merge, whose
// every key, value and item starts at pos.
func convertDecoded(decoded any, pos decoder.Pos) decoder.Value {
	switch typed := decoded.(type) {
	case nil:
		return decoder.Null().At(pos)
	case string:
		return decoder.String(typed).At(pos)
	case []any:
		items := make([]decoder.Value, 0, len(typed))

		for _, element := range typed {
			item := convertDecoded(element, pos)
			items = append(items, item)
		}

		return decoder.List(items...).At(pos)
	case map[string]any, map[any]any:
		mapping := stringKeys(typed)
		object := decoder.NewObject()

		for _, name := range slices.Sorted(maps.Keys(mapping)) {
			converted := convertDecoded(mapping[name], pos)
			object.At(pos).Set(name).Value(converted)
		}

		return decoder.ObjectValue(object).At(pos)
	default:
		brokenInvariant(decoded)

		return decoder.Value{}
	}
}

// stringKeys returns a decoded mapping as a map with text keys. go-yaml decodes
// a nested mapping with a null key as map[any]any, and the null key has no
// name, so it is skipped.
func stringKeys(decoded any) map[string]any {
	switch typed := decoded.(type) {
	case map[string]any:
		return typed
	case map[any]any:
		result := make(map[string]any, len(typed))

		for key, value := range typed {
			if key == nil {
				continue
			}

			name, isText := key.(string)
			if !isText {
				brokenInvariant(key)
			}

			result[name] = value
		}

		return result
	default:
		brokenInvariant(decoded)

		return nil
	}
}

// brokenInvariant panics on a decoded value of a type that asText and go-yaml
// rule out.
func brokenInvariant(decoded any) {
	panic(fmt.Sprintf("yaml: unexpected decoded value of type %T", decoded))
}
