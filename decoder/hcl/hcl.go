// Package hcl provides the HCL configuration decoder for CONGA applications.
//
// Register [Decode] with conga.App.RegisterDecoder to enable HCL configuration support:
//
//	app.RegisterDecoder(".hcl", hcl.Decode)
//
// # Key Mapping
//
// A top-level HCL attribute matches a flag's config tag as written or, when
// it has no tag, the flag name spelled in the app's key casing
// (conga.ConfigKeyCase, kebab-case by default). Other spellings and letter
// cases are unknown keys:
//
//	# config.hcl
//	http-port = 8080
//	database-url = "postgres://localhost/db"
//	max-retries = 5
//
// Blocks decode as nested objects keyed by block type. A labeled block
// (server "web" { ... }), a repeated block type, and a block that shares its
// name with an attribute are rejected.
//
// # Object keys
//
// The decoder rejects an object key written as a number, such as
// { 1.10 = "x" }, and an object built with a for expression. HCL converts
// such a key to text in its own number format, which can change it (1.10
// becomes "1.1"). A quoted key such as "1.10" keeps its spelling, and an
// object written out key by key replaces a for expression.
//
// # Numbers
//
// Numbers decode to an Int value, or to a Uint value above the int64 range, or
// to a Float value when they have a fraction. HCL keeps a number's value but
// not its spelling, so a whole number outside both 64-bit integer ranges is rejected whether it
// was written in full or with an exponent (1e30), as is a number that
// overflows float64. A number written with an exponent beyond ±1000 is rejected
// wherever it appears in an expression. A boolean for a field whose type has its own parser
// (UnmarshalText or a registered type) reaches that parser as
// written. A number for such a field is an error with the note "but this
// setting takes a string", because name = 1.10 and name = 1.1 both arrive as
// the float 1.1. Quote such values, name = "1.10".
// A plain string field rejects every typed value.
//
// # Errors
//
// Parse and semantic failures (undefined variables) and these rejections are
// returned as errors, and an empty document decodes to an empty object. A
// repeated key in an object written as { a = 1, a = 2 } is rejected like a
// repeated block. An error names its position as "line N, column N" and no
// file name. The decoder sees only the bytes, and the configuration engine
// names the file in the message it wraps the error in. A parse or semantic
// failure's message is the first HCL diagnostic's summary, its Note method
// returns that diagnostic's detail, and the HCL library's Diagnostics value
// stays reachable through errors.As.
package hcl

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"

	"github.com/conga-sh/conga/decoder"
)

const (
	structureBodyType          structureKind = iota // the body is not an hclsyntax body
	structureLabeledBlock                           // a block carries labels
	structureDuplicateBlock                         // a block type is declared twice
	structureAttributeConflict                      // a block shares an attribute's name
	structureObjectKey                              // an object key evaluates to a number
	structureObjectFor                              // an object is built with a for expression
	structureDuplicateKey                           // an object literal repeats a key
)

// maxExponent bounds the exponent of a number written in the file, in either
// direction. Writing a number out in decimal takes time that grows faster than
// its exponent.
const maxExponent = 1000

// Decode decodes HCL bytes into the object the configuration engine matches
// against flag bindings. Every key and value carries
// its source position.
func Decode(data []byte) (*decoder.Object, error) {
	file, diags := hclsyntax.ParseConfig(data, "", hcl.Pos{Line: 1, Column: 1})
	if diags.HasErrors() {
		return nil, &diagnosticsError{diagnostics: diags}
	}

	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		return nil, &structureError{kind: structureBodyType, bodyType: fmt.Sprintf("%T", file.Body)}
	}

	return decodeHCLBody(body, data)
}

// diagnosticsError reports HCL's own parse or evaluation diagnostics. Its
// message is the first error's position and summary, and its note is that
// error's detail.
type diagnosticsError struct {
	diagnostics hcl.Diagnostics
}

func (e *diagnosticsError) Error() string {
	first, others := e.first()
	if first == nil {
		return e.diagnostics.Error()
	}

	message := first.Summary
	if first.Subject != nil {
		message = position(*first.Subject) + ": " + message
	}

	if others > 0 {
		message += fmt.Sprintf(", and %d other diagnostic(s)", others)
	}

	return message
}

// Note returns the first error's detail, or "".
func (e *diagnosticsError) Note() string {
	if first, _ := e.first(); first != nil {
		return first.Detail
	}

	return ""
}

func (e *diagnosticsError) Unwrap() error {
	return e.diagnostics
}

// first returns the first error-severity diagnostic and the number of other
// error-severity diagnostics. Without an error it returns the first diagnostic
// of any severity, and nil for an empty list.
func (e *diagnosticsError) first() (*hcl.Diagnostic, int) {
	var first *hcl.Diagnostic

	others := 0

	for _, diagnostic := range e.diagnostics {
		if diagnostic.Severity != hcl.DiagError {
			continue
		}

		if first == nil {
			first = diagnostic
		} else {
			others++
		}
	}

	if first == nil && len(e.diagnostics) > 0 {
		return e.diagnostics[0], 0
	}

	return first, others
}

// numberRangeError reports an HCL number that no int64, uint64, or float64
// holds, or one written with an exponent beyond maxExponent, matching the JSON
// decoder's wording.
type numberRangeError struct {
	literal string
}

func (e *numberRangeError) Error() string {
	return "number " + e.literal + " out of range"
}

// structureKind identifies how an HCL document's structure is rejected.
type structureKind uint8

// structureError reports an HCL body type, block, object key, or object for
// expression the decoder rejects. The decoder found the problem itself, so it
// has no cause.
type structureError struct {
	kind      structureKind
	position  hcl.Range // where the block, object key, or for expression starts
	blockType string
	labels    []string  // the block's labels (structureLabeledBlock)
	other     hcl.Range // the first declaration or the conflicting attribute
	bodyType  string    // the unexpected body's type (structureBodyType)
	key       string    // the key as written, empty when it spans lines (structureObjectKey), or the repeated key (structureDuplicateKey)
}

func (e *structureError) Error() string {
	switch e.kind {
	case structureBodyType:
		return "unexpected HCL body type " + e.bodyType
	case structureLabeledBlock:
		return fmt.Sprintf("%s: block %q has labels %q", position(e.position), e.blockType, e.labels)
	case structureDuplicateBlock:
		return fmt.Sprintf("%s: duplicate block %q, first declared at %s", position(e.position), e.blockType, position(e.other))
	case structureAttributeConflict:
		return fmt.Sprintf("%s: block %q conflicts with the attribute of the same name at %s", position(e.position), e.blockType, position(e.other))
	case structureObjectKey:
		keyText := ""
		if e.key != "" {
			keyText = " " + e.key
		}

		return position(e.position) + ": object key" + keyText + " must be a name or a quoted string"
	case structureObjectFor:
		return position(e.position) + ": an object built with a for expression is not supported"
	case structureDuplicateKey:
		return fmt.Sprintf("%s: duplicate key %q, first declared at %s", position(e.position), e.key, position(e.other))
	default:
		return "invalid HCL structure"
	}
}

// Note says why a labeled block, an object key, or an object for expression
// is rejected, and is empty for the other structure errors.
func (e *structureError) Note() string {
	switch e.kind {
	case structureLabeledBlock:
		return "labeled blocks are not supported"
	case structureObjectKey, structureObjectFor:
		return `HCL turns a key that is not a string into text in its own format, which can change it (1.10 becomes "1.1")`
	default:
		return ""
	}
}

// bodyItem is one attribute or block of a body, ordered by where it starts.
type bodyItem struct {
	attribute *hclsyntax.Attribute
	block     *hclsyntax.Block
	start     int
}

func decodeHCLBody(body *hclsyntax.Body, data []byte) (*decoder.Object, error) {
	result := decoder.NewObject()
	firstBlocks := make(map[string]hcl.Range)

	for _, item := range bodyItems(body) {
		if item.attribute != nil {
			if err := decodeAttribute(result, item.attribute, data); err != nil {
				return nil, err
			}

			continue
		}

		block := item.block

		if len(block.Labels) > 0 {
			return nil, &structureError{
				kind:      structureLabeledBlock,
				position:  block.DefRange(),
				blockType: block.Type,
				labels:    block.Labels,
			}
		}

		if first, isDuplicate := firstBlocks[block.Type]; isDuplicate {
			return nil, &structureError{
				kind:      structureDuplicateBlock,
				position:  block.DefRange(),
				blockType: block.Type,
				other:     first,
			}
		}

		if attr, isAttribute := body.Attributes[block.Type]; isAttribute {
			return nil, &structureError{
				kind:      structureAttributeConflict,
				position:  block.DefRange(),
				blockType: block.Type,
				other:     attr.SrcRange,
			}
		}

		firstBlocks[block.Type] = block.DefRange()

		nested, err := decodeHCLBody(block.Body, data)
		if err != nil {
			return nil, err
		}

		blockPos := toPos(block.DefRange().Start)
		result.At(blockPos).Set(block.Type).At(blockPos).Object(nested)
	}

	return result, nil
}

// bodyItems returns the attributes and blocks of a body in the order the file
// declares them.
func bodyItems(body *hclsyntax.Body) []*bodyItem {
	items := make([]*bodyItem, 0, len(body.Attributes)+len(body.Blocks))

	for _, attr := range body.Attributes {
		items = append(items, &bodyItem{attribute: attr, start: attr.SrcRange.Start.Byte})
	}

	for _, block := range body.Blocks {
		items = append(items, &bodyItem{block: block, start: block.DefRange().Start.Byte})
	}

	slices.SortFunc(items, func(left, right *bodyItem) int {
		return cmp.Compare(left.start, right.start)
	})

	return items
}

// decodeAttribute evaluates one attribute and records it in result.
func decodeAttribute(result *decoder.Object, attr *hclsyntax.Attribute, data []byte) error {
	// This runs first, because every check below evaluates expressions.
	if err := checkExponents(attr, data); err != nil {
		return err
	}

	if err := checkObjectKeys(attr.Expr, data); err != nil {
		return err
	}

	// Evaluate the whole expression first so HCL's own diagnostics, with their
	// count, are reported as before.
	if _, diags := attr.Expr.Value(nil); diags.HasErrors() {
		return &diagnosticsError{diagnostics: diags}
	}

	converted, err := convertExpression(attr.Expr)
	if err != nil {
		if _, isRange := errors.AsType[*numberRangeError](err); isRange {
			return attributeError(attr, err)
		}

		return err
	}

	result.At(toPos(attr.NameRange.Start)).Set(attr.Name).Value(converted)

	return nil
}

// checkExponents returns a numberRangeError for the first number in the
// attribute whose written exponent is beyond maxExponent. HCL writes such a
// number out in decimal while evaluating templates, conditionals, comparisons,
// and indexes, so the check reads the source tokens before evaluation. Strings
// and comments hold no number tokens.
func checkExponents(attr *hclsyntax.Attribute, data []byte) error {
	source := attr.SrcRange.SliceBytes(data)
	tokens, _ := hclsyntax.LexConfig(source, "", attr.SrcRange.Start) //nolint:errcheck // the attribute has already parsed

	for _, token := range tokens {
		if token.Type != hclsyntax.TokenNumberLit {
			continue
		}

		literal := string(token.Bytes)

		_, exponentText, hasExponent := strings.Cut(strings.ToLower(literal), "e")
		if !hasExponent {
			continue
		}

		// HCL already rejects an exponent that is not an int while parsing.
		exponent, err := strconv.Atoi(exponentText)
		if err != nil || exponent > maxExponent || exponent < -maxExponent {
			return attributeError(attr, &numberRangeError{literal: literal})
		}
	}

	return nil
}

// attributeError names the attribute, and where it starts, in front of err.
func attributeError(attr *hclsyntax.Attribute, err error) error {
	return fmt.Errorf("%s: attribute %q: %w", position(attr.SrcRange), attr.Name, err)
}

// convertExpression converts an expression to a value with positions. A
// literal object or tuple is walked in declaration order so each entry and
// item keeps its own position. Any other expression is evaluated, and its
// elements take the expression's position.
func convertExpression(expr hclsyntax.Expression) (decoder.Value, error) {
	pos := toPos(expr.Range().Start)

	switch typed := expr.(type) {
	case *hclsyntax.ObjectConsExpr:
		object, err := convertObjectLiteral(typed)
		if err != nil {
			return decoder.Value{}, err
		}

		return decoder.ObjectValue(object).At(pos), nil
	case *hclsyntax.TupleConsExpr:
		items := make([]decoder.Value, 0, len(typed.Exprs))

		for _, element := range typed.Exprs {
			item, err := convertExpression(element)
			if err != nil {
				return decoder.Value{}, err
			}

			items = append(items, item)
		}

		return decoder.List(items...).At(pos), nil
	}

	value, diags := expr.Value(nil)
	if diags.HasErrors() {
		return decoder.Value{}, &diagnosticsError{diagnostics: diags}
	}

	return convertCtyValue(value, pos)
}

// convertObjectLiteral converts a literal object in declaration order,
// rejecting a repeated key.
func convertObjectLiteral(literal *hclsyntax.ObjectConsExpr) (*decoder.Object, error) {
	object := decoder.NewObject()
	firstKeys := make(map[string]hcl.Range, len(literal.Items))

	for _, item := range literal.Items {
		keyValue, diags := item.KeyExpr.Value(nil)
		if diags.HasErrors() {
			return nil, &diagnosticsError{diagnostics: diags}
		}

		// The attribute's whole expression has already evaluated.
		keyText, _ := convert.Convert(keyValue, cty.String) //nolint:errcheck // an earlier whole-expression evaluation rejects null, unknown and non-convertible keys
		key := keyText.AsString()
		keyRange := item.KeyExpr.Range()

		if first, isDuplicate := firstKeys[key]; isDuplicate {
			return nil, &structureError{
				kind:     structureDuplicateKey,
				position: keyRange,
				key:      key,
				other:    first,
			}
		}

		firstKeys[key] = keyRange

		value, err := convertExpression(item.ValueExpr)
		if err != nil {
			return nil, err
		}

		object.At(toPos(keyRange.Start)).Set(key).Value(value)
	}

	return object, nil
}

// checkObjectKeys returns a structureError for the first offending node of the
// expression tree in source order, either an object key that evaluates to a
// number or an object for expression. HCL converts a key to text before the
// decoder sees it, so the check runs on the syntax tree before evaluation.
func checkObjectKeys(expr hclsyntax.Expression, data []byte) error {
	var first *structureError

	// VisitAll visits every node and cannot stop early. The callback can only
	// return hcl.Diagnostics, so the first structureError is captured in the
	// closure and the walk's diagnostics are discarded.
	_ = hclsyntax.VisitAll(expr, func(node hclsyntax.Node) hcl.Diagnostics { //nolint:errcheck // the callback always returns nil; the first failure is kept in first
		// Skip the nodes after the first failure.
		if first != nil {
			return nil //nolint:nilerr // first is the captured result, not a failure of this callback
		}

		switch typed := node.(type) {
		case *hclsyntax.ObjectConsKeyExpr:
			first = numberKeyError(typed, data)
		case *hclsyntax.ForExpr:
			if typed.KeyExpr != nil {
				first = &structureError{kind: structureObjectFor, position: typed.SrcRange}
			}
		}

		return nil
	})

	// Return an untyped nil so the caller's error compares equal to nil.
	if first == nil {
		return nil
	}

	return first
}

// numberKeyError returns a structureError when the key evaluates to a number
// and is not a quoted single interpolation, and nil otherwise. A single
// interpolation key is accepted, because HCL computes it as it computes a
// template value ("${1.10}" gives the key "1.1"). Any other key is left to
// HCL.
func numberKeyError(keyExpr *hclsyntax.ObjectConsKeyExpr, data []byte) *structureError {
	if _, isTemplate := keyExpr.Wrapped.(*hclsyntax.TemplateWrapExpr); isTemplate {
		return nil
	}

	value, diags := keyExpr.Wrapped.Value(nil)
	if diags.HasErrors() || value.IsNull() || !value.IsKnown() || value.Type() != cty.Number {
		return nil
	}

	failure := &structureError{kind: structureObjectKey, position: keyExpr.Range()}

	raw := keyExpr.Range().SliceBytes(data)
	if !bytes.ContainsAny(raw, "\r\n") {
		failure.key = string(raw)
	}

	return failure
}

// convertCtyValue converts an evaluated value. Every value and element it
// produces starts at pos.
func convertCtyValue(value cty.Value, pos decoder.Pos) (decoder.Value, error) {
	if value.IsNull() || !value.IsKnown() {
		return decoder.Null().At(pos), nil
	}

	switch value.Type() {
	case cty.String:
		return decoder.String(value.AsString()).At(pos), nil
	case cty.Bool:
		return decoder.Bool(value.True()).At(pos), nil
	case cty.Number:
		converted, err := convertCtyNumber(value.AsBigFloat())
		if err != nil {
			return decoder.Value{}, err
		}

		return converted.At(pos), nil
	default:
		if !value.CanIterateElements() {
			return decoder.String(value.GoString()).At(pos), nil
		}

		if value.Type().IsObjectType() || value.Type().IsMapType() {
			object := decoder.NewObject()

			for it := value.ElementIterator(); it.Next(); {
				key, elem := it.Element()

				converted, err := convertCtyValue(elem, pos)
				if err != nil {
					return decoder.Value{}, err
				}

				object.At(pos).Set(key.AsString()).Value(converted)
			}

			return decoder.ObjectValue(object).At(pos), nil
		}

		var items []decoder.Value

		for it := value.ElementIterator(); it.Next(); {
			_, elem := it.Element()

			converted, err := convertCtyValue(elem, pos)
			if err != nil {
				return decoder.Value{}, err
			}

			items = append(items, converted)
		}

		return decoder.List(items...).At(pos), nil
	}
}

// convertCtyNumber narrows an HCL number to int64, uint64, or float64,
// rejecting values no 64-bit type holds.
func convertCtyNumber(bigFloat *big.Float) (decoder.Value, error) {
	if bigFloat.IsInt() {
		if signed, accuracy := bigFloat.Int64(); accuracy == big.Exact {
			return decoder.Int(signed), nil
		}

		if unsigned, accuracy := bigFloat.Uint64(); accuracy == big.Exact {
			return decoder.Uint(unsigned), nil
		}

		return decoder.Value{}, &numberRangeError{literal: formatOversized(bigFloat)}
	}

	number, _ := bigFloat.Float64()
	if math.IsInf(number, 0) {
		return decoder.Value{}, &numberRangeError{literal: formatOversized(bigFloat)}
	}

	return decoder.Float(number), nil
}

// formatOversized renders an out-of-range number for an error message: in
// full when it is short enough to compare with the source, in exponent form
// otherwise.
func formatOversized(bigFloat *big.Float) string {
	const maxPlainDigits = 40

	if plain := bigFloat.Text('f', -1); len(plain) <= maxPlainDigits {
		return plain
	}

	return bigFloat.Text('g', 10)
}

// position renders where a range starts, without a file name. The decoder
// parses bytes, so the caller names the file.
func position(r hcl.Range) string {
	return fmt.Sprintf("line %d, column %d", r.Start.Line, r.Start.Column)
}

// toPos converts an HCL position to a decoder position.
func toPos(pos hcl.Pos) decoder.Pos {
	return decoder.Pos{Line: pos.Line, Column: pos.Column}
}
