package spec

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

// TestHintGate_ProductionHintsFollowTheMechanicalRules parses every production
// file in the package and checks hint text at these sites: the first argument
// of withHint and withHintf, the right-hand side of assignments and struct
// literal keys named hint or remedy, var and const declarations named hint or
// remedy, and call arguments whose callee (a function or method declared in the
// package) names the parameter hint or remedy. It rejects inverse hints (G2),
// two-sentence hints, a format beginning with %s, and composed hints built with
// an operator or +=, and call arguments built with fmt.Sprintf (G6).
func TestHintGate_ProductionHintsFollowTheMechanicalRules(t *testing.T) {
	t.Parallel()

	fileSet := token.NewFileSet()

	entries, err := os.ReadDir(".")
	assert.NoError(t, err)

	var files []*ast.File

	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		file, parseErr := parser.ParseFile(fileSet, name, nil, 0)
		assert.NoError(t, parseErr)

		files = append(files, file)
	}

	violations, checked := scanHintViolations(t, fileSet, files)

	assertx.Greater(t, checked, 20, "gate scanned %d hint literals", checked)
	assert.Equal(t, []string(nil), violations)
}

func TestHintTextViolations_RejectsForbiddenShapes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		text   string
		format bool
		want   []string
	}{
		{name: "clean", text: `use RequiredFlag for a single mandatory flag`},
		{name: "suggestion", text: `did you mean %q?`, format: true},
		{name: "remove prefix", text: `remove the tag`, want: []string{"inverse hint"}},
		{name: "add another prefix", text: `add another member`, want: []string{"inverse hint"}},
		{name: "assign a different prefix", text: `assign a different rune`, want: []string{"inverse hint"}},
		{name: "two statements", text: `do this. Then that`, want: []string{"two sentences"}},
		{name: "question then sentence", text: `did you mean "a"? Use b`, want: []string{"two sentences"}},
		{name: "leading verb placeholder", text: `%s Use app.AllowTags(%q)`, format: true, want: []string{"format begins with %s"}},
		{name: "leading placeholder", text: `%s to permit it`, format: true, want: []string{"format begins with %s"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := hintTextViolations(test.text, test.format)

			assert.Equal(t, test.want, got)
		})
	}
}

func scanHintViolations(t *testing.T, fileSet *token.FileSet, files []*ast.File) ([]string, int) {
	t.Helper()

	var (
		violations []string
		checked    int
	)

	report := func(node ast.Node, text string, reason string) {
		position := fileSet.Position(node.Pos())
		violations = append(violations, position.String()+": "+reason+": "+text)
	}

	checkLiteral := func(literal *ast.BasicLit, format bool) {
		text, unquoteErr := strconv.Unquote(literal.Value)
		assert.NoError(t, unquoteErr)

		checked++

		for _, reason := range hintTextViolations(text, format) {
			report(literal, text, reason)
		}
	}

	hintParameters := hintParameterIndexes(files)

	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.CallExpr:
				name := calleeName(typed.Fun)

				if (name == "withHint" || name == "withHintf") && len(typed.Args) > 0 {
					checkHintCall(typed.Args[0], name == "withHintf", checkLiteral, report)

					return true
				}

				for _, index := range hintParameters[name] {
					if index < len(typed.Args) {
						checkHintCall(typed.Args[index], false, checkLiteral, report)
					}
				}
			case *ast.ValueSpec:
				for index, ident := range typed.Names {
					if isHintTarget(ident) && index < len(typed.Values) {
						checkHintValue(typed.Values[index], checkLiteral, report)
					}
				}
			case *ast.AssignStmt:
				for index, target := range typed.Lhs {
					if !isHintTarget(target) || index >= len(typed.Rhs) {
						continue
					}

					if typed.Tok == token.ADD_ASSIGN {
						report(typed, "", "hint composed with +=")

						continue
					}

					checkHintValue(typed.Rhs[index], checkLiteral, report)
				}
			case *ast.KeyValueExpr:
				if isHintTarget(typed.Key) {
					checkHintValue(typed.Value, checkLiteral, report)
				}
			}

			return true
		})
	}

	return violations, checked
}

func calleeName(fun ast.Expr) string {
	switch typed := fun.(type) {
	case *ast.Ident:
		return typed.Name
	case *ast.SelectorExpr:
		return typed.Sel.Name
	}

	return ""
}

// hintParameterIndexes maps each function or method name declared in files to
// the positions of its parameters named hint or remedy.
func hintParameterIndexes(files []*ast.File) map[string][]int {
	indexes := map[string][]int{}

	for _, file := range files {
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok {
				continue
			}

			position := 0

			for _, field := range function.Type.Params.List {
				count := max(len(field.Names), 1)

				for offset := range count {
					if offset < len(field.Names) && isHintTarget(field.Names[offset]) {
						indexes[function.Name.Name] = append(indexes[function.Name.Name], position)
					}

					position++
				}
			}
		}
	}

	return indexes
}

func checkHintCall(argument ast.Expr, format bool, checkLiteral func(*ast.BasicLit, bool), report func(ast.Node, string, string)) {
	if literal, ok := argument.(*ast.BasicLit); ok {
		if literal.Kind == token.STRING {
			checkLiteral(literal, format)
		}

		return
	}

	if call, ok := argument.(*ast.CallExpr); ok && calleeName(call.Fun) == "Sprintf" {
		report(call, "", "hint composed with fmt.Sprintf")

		return
	}

	checkHintValue(argument, checkLiteral, report)
}

func TestHintGate_DetectsForbiddenSourceShapes(t *testing.T) {
	t.Parallel()

	source := `package sample

import "fmt"

var hint = "remove the tag"

func configure(name string, remedy string, extra ...string) {}

func build(e *E) {
	configure("a", "remove it")
	configure("a", "x"+"y")
	e.withHint(fmt.Sprintf("use %s", "a"))
	e.withHint("fine hint")
	configure("a", "use the tag")
}
`

	fileSet := token.NewFileSet()

	file, err := parser.ParseFile(fileSet, "sample.go", source, 0)
	assert.NoError(t, err)

	violations, checked := scanHintViolations(t, fileSet, []*ast.File{file})

	assert.Equal(t, []string{
		"sample.go:5:12: inverse hint: remove the tag",
		"sample.go:10:17: inverse hint: remove it",
		"sample.go:11:17: hint composed with an operator: ",
		"sample.go:12:13: hint composed with fmt.Sprintf: ",
	}, violations)
	assert.Equal(t, 4, checked)
}

func isHintTarget(expr ast.Expr) bool {
	switch typed := expr.(type) {
	case *ast.Ident:
		return typed.Name == "hint" || typed.Name == "remedy"
	case *ast.SelectorExpr:
		return typed.Sel.Name == "hint"
	}

	return false
}

func checkHintValue(value ast.Expr, checkLiteral func(*ast.BasicLit, bool), report func(ast.Node, string, string)) {
	switch typed := value.(type) {
	case *ast.BasicLit:
		if typed.Kind == token.STRING {
			checkLiteral(typed, false)
		}
	case *ast.BinaryExpr:
		report(typed, "", "hint composed with an operator")
	}
}

func hintTextViolations(text string, format bool) []string {
	var violations []string

	for _, prefix := range []string{"remove ", "add another", "assign a different"} {
		if strings.HasPrefix(text, prefix) {
			violations = append(violations, "inverse hint")
		}
	}

	if strings.Contains(text, ". ") || strings.Contains(text, "? ") {
		violations = append(violations, "two sentences")
	}

	if format && strings.HasPrefix(text, "%s") {
		violations = append(violations, "format begins with %s")
	}

	return violations
}
