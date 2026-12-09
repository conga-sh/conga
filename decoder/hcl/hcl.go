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
// Blocks decode as nested maps keyed by block type. A labeled block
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
// Numbers decode to int64, or to uint64 above the int64 range, or to float64
// when they have a fraction. HCL keeps a number's value but not its spelling,
// so a whole number outside both 64-bit integer ranges is rejected whether it
// was written in full or with an exponent (1e30), as is a number that
// overflows float64. A number for a string flag reaches it as its value, so
// name = 1.10 binds "1.1". Quote a value that must keep its spelling.
//
// # Errors
//
// Parse and semantic failures (undefined variables) and these rejections are
// returned as errors, and an empty document decodes to an empty map. An error
// names its position as "line N, column N" and no file name. The decoder sees
// only the bytes, and the configuration engine names the file in the message
// it wraps the error in. A parse or semantic failure's message is the first
// HCL diagnostic's summary, its Note method returns that diagnostic's detail,
// and the HCL library's Diagnostics value stays reachable through errors.As.
package hcl

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"math"
	"math/big"
	"slices"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

const (
	structureBodyType          structureKind = iota // the body is not an hclsyntax body
	structureLabeledBlock                           // a block carries labels
	structureDuplicateBlock                         // a block type is declared twice
	structureAttributeConflict                      // a block shares an attribute's name
	structureObjectKey                              // an object key evaluates to a number
	structureObjectFor                              // an object is built with a for expression
)

// Decode decodes HCL bytes into the generic map[string]any structure the configuration engine matches against flag bindings.
func Decode(data []byte) (map[string]any, error) {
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
// holds, matching the JSON decoder's wording.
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
	key       string    // the key as written, empty when it spans lines (structureObjectKey)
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

func decodeHCLBody(body *hclsyntax.Body, data []byte) (map[string]any, error) {
	result := make(map[string]any)

	attributes := slices.Collect(maps.Values(body.Attributes))
	slices.SortFunc(attributes, func(left, right *hclsyntax.Attribute) int {
		return cmp.Compare(left.SrcRange.Start.Byte, right.SrcRange.Start.Byte)
	})

	for _, attr := range attributes {
		name := attr.Name

		if err := checkObjectKeys(attr.Expr, data); err != nil {
			return nil, err
		}

		value, diags := attr.Expr.Value(nil)
		if diags.HasErrors() {
			return nil, &diagnosticsError{diagnostics: diags}
		}

		converted, err := convertCtyValue(value)
		if err != nil {
			return nil, fmt.Errorf("%s: attribute %q: %w", position(attr.SrcRange), name, err)
		}

		result[name] = converted
	}

	firstBlocks := make(map[string]hcl.Range)

	for _, block := range body.Blocks {
		if len(block.Labels) > 0 {
			return nil, &structureError{kind: structureLabeledBlock, position: block.DefRange(), blockType: block.Type, labels: block.Labels}
		}

		if first, isDuplicate := firstBlocks[block.Type]; isDuplicate {
			return nil, &structureError{kind: structureDuplicateBlock, position: block.DefRange(), blockType: block.Type, other: first}
		}

		if attr, isAttribute := body.Attributes[block.Type]; isAttribute {
			return nil, &structureError{kind: structureAttributeConflict, position: block.DefRange(), blockType: block.Type, other: attr.SrcRange}
		}

		firstBlocks[block.Type] = block.DefRange()

		nested, err := decodeHCLBody(block.Body, data)
		if err != nil {
			return nil, err
		}

		result[block.Type] = nested
	}

	return result, nil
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

	// Return an untyped nil, not a typed-nil *structureError.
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

func convertCtyValue(value cty.Value) (any, error) {
	if value.IsNull() || !value.IsKnown() {
		return nil, nil //nolint:nilnil // a null HCL value decodes to a nil map entry, which is not an error
	}

	switch value.Type() {
	case cty.String:
		return value.AsString(), nil
	case cty.Bool:
		return value.True(), nil
	case cty.Number:
		return convertCtyNumber(value.AsBigFloat())
	default:
		if !value.CanIterateElements() {
			return value.GoString(), nil
		}

		if value.Type().IsObjectType() || value.Type().IsMapType() {
			result := make(map[string]any)

			for it := value.ElementIterator(); it.Next(); {
				key, elem := it.Element()

				converted, err := convertCtyValue(elem)
				if err != nil {
					return nil, err
				}

				result[key.AsString()] = converted
			}

			return result, nil
		}

		var list []any

		for it := value.ElementIterator(); it.Next(); {
			_, elem := it.Element()

			converted, err := convertCtyValue(elem)
			if err != nil {
				return nil, err
			}

			list = append(list, converted)
		}

		return list, nil
	}
}

// convertCtyNumber narrows an HCL number to int64, uint64, or float64,
// rejecting values no 64-bit type holds.
func convertCtyNumber(bigFloat *big.Float) (any, error) {
	if bigFloat.IsInt() {
		if signed, accuracy := bigFloat.Int64(); accuracy == big.Exact {
			return signed, nil
		}

		if unsigned, accuracy := bigFloat.Uint64(); accuracy == big.Exact {
			return unsigned, nil
		}

		return nil, &numberRangeError{literal: formatOversized(bigFloat)}
	}

	number, _ := bigFloat.Float64()
	if math.IsInf(number, 0) {
		return nil, &numberRangeError{literal: formatOversized(bigFloat)}
	}

	return number, nil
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
