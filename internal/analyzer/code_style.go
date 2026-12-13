package analyzer

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// checkCodeStyle enforces repository layout conventions on production struct
// literals and on Run/RunContext calls in Test... functions. The check is opt-in
// via -code-style and skips generated files and _examples/ packages.
func checkCodeStyle(pass *analysis.Pass) {
	if !isFlagEnabled(pass, "code-style") {
		return
	}

	if strings.HasPrefix(pass.Pkg.Path(), congaPackagePath+"/_examples/") {
		return
	}

	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		parents := nodeParents(file)

		if isTestFile(pass.Fset, file) {
			checkTestActStyle(pass, file, parents)

			continue
		}

		checkProductionLiterals(pass, file, parents)
	}
}

// checkProductionLiterals flags struct literals inside function bodies (other
// than table rows) that have three or more keyed fields and either sit in an
// unextracted placement (an if-header call argument or a return after a braced
// value) or pack multiple keyed fields onto one line.
func checkProductionLiterals(pass *analysis.Pass, file *ast.File, parents map[ast.Node]ast.Node) {
	for _, declaration := range file.Decls {
		funcDecl, ok := declaration.(*ast.FuncDecl)
		if !ok || funcDecl.Body == nil {
			continue
		}

		ast.Inspect(funcDecl.Body, func(node ast.Node) bool {
			literal, ok := node.(*ast.CompositeLit)
			if !ok {
				return true
			}

			literalType := pass.TypesInfo.TypeOf(literal)
			if literalType == nil {
				return true
			}

			if _, isStruct := literalType.Underlying().(*types.Struct); !isStruct {
				return true
			}

			keyedCount := countKeyedFields(literal)
			if keyedCount < 3 {
				return true
			}

			if isInsideTableRow(pass, parents, literal) {
				return true
			}

			outer := unwrapOptionalAddressOf(parents, literal)

			switch {
			case isCallArgInIfHeader(parents, outer):
				pass.Reportf(literal.Pos(), "bind the struct literal to a variable before the if")
			case isReturnAfterBracedValue(parents, outer):
				pass.Reportf(literal.Pos(), "bind the struct literal to a variable before the return")
			case hasPackedKeyedFields(pass.Fset, literal):
				pass.Reportf(literal.Pos(), "struct literal with %d keyed fields: put one field per line", keyedCount)
			}

			return true
		})
	}
}

// countKeyedFields returns the number of KeyValueExpr elements in literal.
func countKeyedFields(literal *ast.CompositeLit) int {
	count := 0

	for _, element := range literal.Elts {
		if _, ok := element.(*ast.KeyValueExpr); ok {
			count++
		}
	}

	return count
}

// isInsideTableRow reports whether literal is an element (or nested inside an
// element) of a slice, array, or map composite literal.
func isInsideTableRow(pass *analysis.Pass, parents map[ast.Node]ast.Node, literal *ast.CompositeLit) bool {
	var current ast.Node = literal

	for {
		parent, ok := parents[current]
		if !ok {
			return false
		}

		switch parentNode := parent.(type) {
		case *ast.UnaryExpr:
			if parentNode.Op != token.AND {
				return false
			}

			current = parentNode
		case *ast.KeyValueExpr:
			if parentNode.Value != current {
				return false
			}

			current = parentNode
		case *ast.CompositeLit:
			parentType := pass.TypesInfo.TypeOf(parentNode)
			if parentType != nil {
				switch parentType.Underlying().(type) {
				case *types.Slice, *types.Array, *types.Map:
					return true
				}
			}

			current = parentNode
		default:
			return false
		}
	}
}

// unwrapOptionalAddressOf returns &literal when literal is immediately
// addressed with unary &, or literal otherwise.
func unwrapOptionalAddressOf(parents map[ast.Node]ast.Node, literal *ast.CompositeLit) ast.Expr {
	if unary, ok := parents[literal].(*ast.UnaryExpr); ok && unary.Op == token.AND {
		return unary
	}

	return literal
}

// isCallArgInIfHeader reports whether expr is passed as (or inside) a call
// argument in the Init or Cond of an enclosing if statement, stopping at block,
// closure, or function boundaries.
func isCallArgInIfHeader(parents map[ast.Node]ast.Node, expr ast.Expr) bool {
	var current ast.Node = expr

	inCallArg := false

	for {
		parent, ok := parents[current]
		if !ok {
			return false
		}

		switch parentNode := parent.(type) {
		case *ast.BlockStmt, *ast.FuncLit, *ast.FuncDecl:
			return false
		case *ast.CallExpr:
			if argExpr, ok := current.(ast.Expr); ok && slices.Contains(parentNode.Args, argExpr) {
				inCallArg = true
			}
		case *ast.IfStmt:
			return inCallArg && (current == parentNode.Init || current == parentNode.Cond)
		}

		current = parent
	}
}

// isReturnAfterBracedValue reports whether expr is a return statement result
// preceded by at least one composite literal result (with optional &).
func isReturnAfterBracedValue(parents map[ast.Node]ast.Node, expr ast.Expr) bool {
	returnStmt, ok := parents[expr].(*ast.ReturnStmt)
	if !ok {
		return false
	}

	index := slices.Index(returnStmt.Results, expr)
	if index <= 0 {
		return false
	}

	for _, earlier := range returnStmt.Results[:index] {
		if unary, ok := earlier.(*ast.UnaryExpr); ok && unary.Op == token.AND {
			earlier = unary.X
		}

		if _, ok := earlier.(*ast.CompositeLit); ok {
			return true
		}
	}

	return false
}

// hasPackedKeyedFields reports whether any two keyed elements in literal
// share a source line.
func hasPackedKeyedFields(fileSet *token.FileSet, literal *ast.CompositeLit) bool {
	previousEndLine := -1

	for _, element := range literal.Elts {
		keyValue, ok := element.(*ast.KeyValueExpr)
		if !ok {
			continue
		}

		startLine := fileSet.Position(keyValue.Pos()).Line
		if startLine == previousEndLine {
			return true
		}

		previousEndLine = fileSet.Position(keyValue.End()).Line
	}

	return false
}

// checkTestActStyle flags Run and RunContext calls on *conga.App[T] inside
// Test... functions whose receiver is not a plain identifier, skipping calls
// inside composite-literal function values (such as table-row run closures).
func checkTestActStyle(pass *analysis.Pass, file *ast.File, parents map[ast.Node]ast.Node) {
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}

		selector, ok := methodSelector(call.Fun)
		if !ok {
			return true
		}

		method, ok := pass.TypesInfo.Uses[selector.Sel].(*types.Func)
		if !ok || !isCongaAppMethod(method) {
			return true
		}

		name := method.Name()
		if name != "Run" && name != "RunContext" {
			return true
		}

		if _, isIdent := selector.X.(*ast.Ident); isIdent {
			return true
		}

		if !isInsideTestFuncAndNotTableRow(parents, call) {
			return true
		}

		pass.Reportf(selector.Sel.Pos(), "build the app in its own statement and call %s on the variable", name)

		return true
	})
}

// isInsideTestFuncAndNotTableRow reports whether node sits inside a top-level
// Test... function (no receiver) without crossing a function literal that is
// an element or keyed value of a composite literal.
func isInsideTestFuncAndNotTableRow(parents map[ast.Node]ast.Node, node ast.Node) bool {
	current := node

	for {
		parent, ok := parents[current]
		if !ok {
			return false
		}

		switch parentNode := parent.(type) {
		case *ast.FuncLit:
			if isCompositeLitMember(parents, parentNode) {
				return false
			}
		case *ast.FuncDecl:
			return parentNode.Recv == nil && strings.HasPrefix(parentNode.Name.Name, "Test")
		}

		current = parent
	}
}

// isCompositeLitMember reports whether node is a direct element or keyed
// value of a composite literal.
func isCompositeLitMember(parents map[ast.Node]ast.Node, node ast.Node) bool {
	parent, ok := parents[node]
	if !ok {
		return false
	}

	switch parentNode := parent.(type) {
	case *ast.CompositeLit:
		return true
	case *ast.KeyValueExpr:
		if parentNode.Value != node {
			return false
		}

		_, isComposite := parents[parentNode].(*ast.CompositeLit)

		return isComposite
	default:
		return false
	}
}
