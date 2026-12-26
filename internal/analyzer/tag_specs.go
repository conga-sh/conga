package analyzer

import (
	"go/ast"
	"go/constant"
	"go/types"
	"reflect"

	"golang.org/x/tools/go/analysis"

	"github.com/conga-sh/conga/internal/spec"
)

const specPackagePath = "github.com/conga-sh/conga/internal/spec"

// tagSpecsAnalyzer records the custom tags declared by TagSpecs methods as
// object facts so schema checks do not have to run on dependencies.
//
//nolint:gochecknoglobals // the analysis framework requires a package-level Analyzer value
var tagSpecsAnalyzer = &analysis.Analyzer{
	Name:       "congatagspecs",
	Doc:        "records the custom tags declared by TagSpecs methods",
	Run:        runTagSpecs,
	FactTypes:  []analysis.Fact{(*tagSpecsFact)(nil)},
	ResultType: reflect.TypeFor[tagSpecsByMethod](),
}

// tagSpecsFact carries the statically read TagSpecs of a method across
// packages. Validate is always nil: encoding/gob skips function fields and
// user-defined Validate functions cannot run during static analysis.
type tagSpecsFact struct {
	Specs []spec.TagSpec
}

func (*tagSpecsFact) AFact() {}

// tagSpecsByMethod maps each readable TagSpecs method object to its declared
// specs. Presence distinguishes an empty spec list from an unreadable method.
type tagSpecsByMethod map[types.Object][]spec.TagSpec

func runTagSpecs(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		for _, declaration := range file.Decls {
			funcDecl, ok := declaration.(*ast.FuncDecl)
			if !ok {
				continue
			}

			method, ok := isTagSpecsMethod(pass, funcDecl)
			if !ok {
				continue
			}

			if funcDecl.Body == nil || len(funcDecl.Body.List) != 1 {
				continue
			}

			returnStmt, ok := funcDecl.Body.List[0].(*ast.ReturnStmt)
			if !ok || len(returnStmt.Results) != 1 {
				continue
			}

			if specs, readable := literalTagSpecs(pass, returnStmt.Results[0]); readable {
				pass.ExportObjectFact(method, &tagSpecsFact{Specs: specs})
			}
		}
	}

	result := tagSpecsByMethod{}

	for _, objectFact := range pass.AllObjectFacts() {
		fact, ok := objectFact.Fact.(*tagSpecsFact)
		if !ok {
			continue
		}

		result[objectFact.Object] = fact.Specs
	}

	return result, nil
}

// isTagSpecsMethod reports whether funcDecl is a parameterless TagSpecs method
// returning a slice (after unaliasing) of internal/spec.TagSpec.
func isTagSpecsMethod(pass *analysis.Pass, funcDecl *ast.FuncDecl) (*types.Func, bool) {
	if funcDecl.Recv == nil || funcDecl.Name.Name != "TagSpecs" {
		return nil, false
	}

	method, ok := pass.TypesInfo.Defs[funcDecl.Name].(*types.Func)
	if !ok || method == nil {
		return nil, false
	}

	signature, ok := method.Type().(*types.Signature)
	if !ok || signature.Recv() == nil || signature.Params().Len() != 0 || signature.Results().Len() != 1 {
		return nil, false
	}

	slice, ok := types.Unalias(signature.Results().At(0).Type()).(*types.Slice)
	if !ok {
		return nil, false
	}

	element, ok := types.Unalias(slice.Elem()).(*types.Named)
	if !ok || element.Obj() == nil || element.Obj().Pkg() == nil {
		return nil, false
	}

	if element.Obj().Pkg().Path() != specPackagePath || element.Obj().Name() != "TagSpec" {
		return nil, false
	}

	return method, true
}

func constantOf(pass *analysis.Pass, expression ast.Expr) constant.Value {
	if typeAndValue, ok := pass.TypesInfo.Types[expression]; ok {
		return typeAndValue.Value
	}

	return nil
}

// literalTagSpecs parses a composite literal of keyed TagSpec literals whose
// Name, Kind, and Excludes entries are constants or literals of constants.
// Validate is ignored whatever its expression; anything else reports false.
func literalTagSpecs(pass *analysis.Pass, expression ast.Expr) ([]spec.TagSpec, bool) {
	list, ok := ast.Unparen(expression).(*ast.CompositeLit)
	if !ok {
		return nil, false
	}

	specs := make([]spec.TagSpec, 0, len(list.Elts))

	for _, element := range list.Elts {
		tagSpec, readable := literalTagSpec(pass, element)
		if !readable {
			return nil, false
		}

		specs = append(specs, tagSpec)
	}

	return specs, true
}

func literalTagSpec(pass *analysis.Pass, element ast.Expr) (spec.TagSpec, bool) {
	literal, isComposite := element.(*ast.CompositeLit)
	if !isComposite {
		return spec.TagSpec{}, false
	}

	var tagSpec spec.TagSpec

	for _, fieldExpr := range literal.Elts {
		keyValue, isKeyValue := fieldExpr.(*ast.KeyValueExpr)
		if !isKeyValue {
			return spec.TagSpec{}, false
		}

		key, isIdent := keyValue.Key.(*ast.Ident)
		if !isIdent {
			return spec.TagSpec{}, false
		}

		switch key.Name {
		case "Name":
			name, isString := constantString(pass, keyValue.Value)
			if !isString {
				return spec.TagSpec{}, false
			}

			tagSpec.Name = name
		case "Kind":
			value := constantOf(pass, keyValue.Value)
			if value == nil || value.Kind() != constant.Int {
				return spec.TagSpec{}, false
			}

			kind, exact := constant.Int64Val(value)
			if !exact {
				return spec.TagSpec{}, false
			}

			tagSpec.Kind = spec.TagKind(kind)
		case "Excludes":
			excludes, isStringSlice := literalStringSlice(pass, keyValue.Value)
			if !isStringSlice {
				return spec.TagSpec{}, false
			}

			tagSpec.Excludes = excludes
		case "Validate":
			// User-defined Validate functions cannot run in the analyzer.
		default:
			return spec.TagSpec{}, false
		}
	}

	return tagSpec, true
}

func constantString(pass *analysis.Pass, expression ast.Expr) (string, bool) {
	value := constantOf(pass, expression)
	if value == nil || value.Kind() != constant.String {
		return "", false
	}

	return constant.StringVal(value), true
}

func literalStringSlice(pass *analysis.Pass, expression ast.Expr) ([]string, bool) {
	list, ok := ast.Unparen(expression).(*ast.CompositeLit)
	if !ok {
		return nil, false
	}

	var values []string

	for _, element := range list.Elts {
		value, isString := constantString(pass, element)
		if !isString {
			return nil, false
		}

		values = append(values, value)
	}

	return values, true
}
