package analyzer

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// CodeStyle enforces repository code-style conventions on production code
// and Test... functions, skipping generated files and _examples/ packages.
//
//nolint:gochecknoglobals // the analysis framework requires a package-level Analyzer value
var CodeStyle = &analysis.Analyzer{
	Name: "congalintstyle",
	Doc:  "enforces repository code-style conventions on production code and Test... functions",
	Run:  runCodeStyle,
}

func runCodeStyle(pass *analysis.Pass) (any, error) {
	checkCodeStyle(pass)

	return nil, nil //nolint:nilnil // the analysis driver contract expects a nil result on success
}

// checkCodeStyle enforces repository conventions on production struct
// literals, conditional default-and-overwrite assignments, unsafe cond.If
// arguments, and Run/RunContext calls in Test... functions. It skips
// generated files and _examples/ packages.
func checkCodeStyle(pass *analysis.Pass) {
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
		checkConditionalAssignments(pass, file)
		checkCondArguments(pass, file)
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

// checkConditionalAssignments flags a one-variable := followed directly in the
// same statement list by an if (with no init or else) holding one = overwrite
// to that variable, when the pair fits either cmp.Or (zero-value fallback) or
// cond.If (both values constant).
func checkConditionalAssignments(pass *analysis.Pass, file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		var statements []ast.Stmt

		switch listNode := node.(type) {
		case *ast.BlockStmt:
			statements = listNode.List
		case *ast.CaseClause:
			statements = listNode.Body
		case *ast.CommClause:
			statements = listNode.Body
		default:
			return true
		}

		checkStatementListConditionals(pass, statements)

		return true
	})
}

func checkStatementListConditionals(pass *analysis.Pass, statements []ast.Stmt) {
	for index := 0; index+1 < len(statements); index++ {
		ident, variable, initialValue, ok := singleVarDefine(pass, statements[index])
		if !ok {
			continue
		}

		ifStmt, overwriteValue, ok := singleVarOverwriteIf(pass, statements[index+1], variable)
		if !ok {
			continue
		}

		if index+2 < len(statements) {
			if _, _, chained := singleVarOverwriteIf(pass, statements[index+2], variable); chained {
				continue
			}
		}

		if isZeroFallback(pass, ifStmt.Cond, variable, overwriteValue) {
			pass.Reportf(ident.Pos(), "use cmp.Or for the fallback value of %s", ident.Name)

			continue
		}

		if pass.Pkg.Path() == congaPackagePath+"/decoder" {
			continue
		}

		if isConstantChoice(pass, ifStmt.Cond, variable, initialValue, overwriteValue) {
			pass.Reportf(ident.Pos(), "use cond.If to choose the value of %s", ident.Name)
		}
	}
}

func singleVarDefine(pass *analysis.Pass, stmt ast.Stmt) (*ast.Ident, *types.Var, ast.Expr, bool) {
	assign, ok := stmt.(*ast.AssignStmt)
	if !ok || assign.Tok != token.DEFINE || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return nil, nil, nil, false
	}

	ident, ok := assign.Lhs[0].(*ast.Ident)
	if !ok || ident.Name == "_" {
		return nil, nil, nil, false
	}

	variable, ok := pass.TypesInfo.Defs[ident].(*types.Var)
	if !ok {
		return nil, nil, nil, false
	}

	return ident, variable, assign.Rhs[0], true
}

func singleVarOverwriteIf(pass *analysis.Pass, stmt ast.Stmt, variable *types.Var) (*ast.IfStmt, ast.Expr, bool) {
	ifStmt, ok := stmt.(*ast.IfStmt)
	if !ok || ifStmt.Init != nil || ifStmt.Else != nil || ifStmt.Body == nil || len(ifStmt.Body.List) != 1 {
		return nil, nil, false
	}

	assign, ok := ifStmt.Body.List[0].(*ast.AssignStmt)
	if !ok || assign.Tok != token.ASSIGN || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return nil, nil, false
	}

	lhsIdent, ok := assign.Lhs[0].(*ast.Ident)
	if !ok || pass.TypesInfo.Uses[lhsIdent] != variable {
		return nil, nil, false
	}

	return ifStmt, assign.Rhs[0], true
}

func isZeroFallback(pass *analysis.Pass, cond ast.Expr, variable *types.Var, replacement ast.Expr) bool {
	binary, ok := cond.(*ast.BinaryExpr)
	if !ok || binary.Op != token.EQL {
		return false
	}

	lhsIdent, ok := binary.X.(*ast.Ident)
	if !ok || pass.TypesInfo.Uses[lhsIdent] != variable {
		return false
	}

	if !isZeroComparisonExpr(pass, binary.Y) {
		return false
	}

	if !types.Comparable(variable.Type()) {
		return false
	}

	if isConstantExpr(pass, replacement) {
		return true
	}

	repIdent, ok := replacement.(*ast.Ident)
	if !ok {
		return false
	}

	repVar, ok := pass.TypesInfo.Uses[repIdent].(*types.Var)
	if !ok {
		return false
	}

	return types.Identical(repVar.Type(), variable.Type())
}

func isZeroComparisonExpr(pass *analysis.Pass, expr ast.Expr) bool {
	if ident, ok := expr.(*ast.Ident); ok {
		if _, isNil := pass.TypesInfo.Uses[ident].(*types.Nil); isNil {
			return true
		}
	}

	typeAndValue, ok := pass.TypesInfo.Types[expr]
	if !ok || typeAndValue.Value == nil {
		return false
	}

	switch typeAndValue.Value.Kind() {
	case constant.String:
		return constant.StringVal(typeAndValue.Value) == ""
	case constant.Int, constant.Float, constant.Complex:
		return constant.Compare(typeAndValue.Value, token.EQL, constant.MakeInt64(0))
	default:
		return false
	}
}

func isConstantChoice(pass *analysis.Pass, cond ast.Expr, variable *types.Var, initialValue ast.Expr, overwriteValue ast.Expr) bool {
	if !isConstantExpr(pass, initialValue) || !isConstantExpr(pass, overwriteValue) {
		return false
	}

	if basic, ok := variable.Type().Underlying().(*types.Basic); ok && basic.Info()&types.IsBoolean != 0 {
		return false
	}

	return !exprReferencesVar(pass, cond, variable)
}

func isConstantExpr(pass *analysis.Pass, expr ast.Expr) bool {
	typeAndValue, ok := pass.TypesInfo.Types[expr]

	return ok && typeAndValue.Value != nil
}

func exprReferencesVar(pass *analysis.Pass, expr ast.Expr, variable *types.Var) bool {
	found := false

	ast.Inspect(expr, func(node ast.Node) bool {
		if found {
			return false
		}

		ident, ok := node.(*ast.Ident)
		if ok && pass.TypesInfo.Uses[ident] == variable {
			found = true

			return false
		}

		return true
	})

	return found
}

// checkCondArguments flags fmt calls, slice expressions, and slice, array, or
// string index expressions inside the second and third arguments of
// internal/cond.If calls.
func checkCondArguments(pass *analysis.Pass, file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) < 3 {
			return true
		}

		selector, ok := methodSelector(call.Fun)
		if !ok {
			return true
		}

		callee, ok := pass.TypesInfo.Uses[selector.Sel].(*types.Func)
		if !ok || callee.Name() != "If" || callee.Pkg() == nil || !strings.HasSuffix(callee.Pkg().Path(), "/internal/cond") {
			return true
		}

		for _, argument := range call.Args[1:3] {
			inspectCondArgument(pass, argument)
		}

		return true
	})
}

func inspectCondArgument(pass *analysis.Pass, argument ast.Expr) {
	ast.Inspect(argument, func(node ast.Node) bool {
		switch expr := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			selector, ok := methodSelector(expr.Fun)
			if !ok {
				return true
			}

			callee, ok := pass.TypesInfo.Uses[selector.Sel].(*types.Func)
			if !ok || callee.Pkg() == nil || callee.Pkg().Path() != "fmt" {
				return true
			}

			pass.Reportf(expr.Pos(), "cond.If evaluates both values: use an if statement for the fmt.%s call", callee.Name())

			return false
		case *ast.SliceExpr:
			pass.Reportf(expr.Pos(), "cond.If evaluates both values: use an if statement for the slice expression")

			return false
		case *ast.IndexExpr:
			if !isUnsafeIndexTarget(pass.TypesInfo.TypeOf(expr.X)) {
				return true
			}

			pass.Reportf(expr.Pos(), "cond.If evaluates both values: use an if statement for the index expression")

			return false
		default:
			return true
		}
	})
}

func isUnsafeIndexTarget(targetType types.Type) bool {
	if targetType == nil {
		return false
	}

	switch underlying := targetType.Underlying().(type) {
	case *types.Slice, *types.Array:
		return true
	case *types.Pointer:
		_, isArray := underlying.Elem().Underlying().(*types.Array)

		return isArray
	case *types.Basic:
		return underlying.Info()&types.IsString != 0
	default:
		return false
	}
}
