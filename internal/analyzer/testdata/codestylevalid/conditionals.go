package codestylevalid

import (
	"fmt"

	"congalint.test/fixtures/codestylevalid/other"
	"congalint.test/fixtures/internal/cond"
)

type holder struct {
	fallback string
}

type myString string

func getString() string   { return "" }
func getInt() int         { return 0 }
func getSlice() []int     { return nil }
func getAny() any         { return nil }
func otherString() string { return "x" }
func genericID[T any](v T) T {
	return v
}

func conditionalShapeExclusions(ok bool, h holder) {
	// Plain = assignment (not :=) before the if.
	var plain string
	plain = getString()
	if plain == "" {
		plain = "fallback"
	}

	// Two overwrites in a row.
	chained := "a"
	if ok {
		chained = "b"
	}
	if ok {
		chained = "c"
	}

	// Statement between the two.
	spaced := "a"
	_ = spaced
	if ok {
		spaced = "b"
	}

	// Else branch.
	withElse := "a"
	if ok {
		withElse = "b"
	} else {
		withElse = "c"
	}

	// If with init statement.
	withInit := "a"
	if check := ok; check {
		withInit = "b"
	}

	// Two-statement body.
	twoStmts := "a"
	if ok {
		twoStmts = "b"
		_ = twoStmts
	}

	// Body assigns a different variable.
	first := "a"
	second := "b"
	if ok {
		first = "c"
	}

	// Body uses +=.
	plusEq := "a"
	if ok {
		plusEq += "b"
	}

	// Two-variable :=.
	multiA, multiB := "a", "b"
	if ok {
		multiA = "c"
	}

	_, _, _, _, _, _, _, _, _, _ = plain, chained, spaced, withElse, withInit, twoStmts, first, second, plusEq, multiA
	_ = multiB
	_ = h
}

func conditionalConditionExclusions(otherVar bool) {
	// Non-zero constant comparison.
	n := getInt()
	if n == -1 {
		n = 5
	}

	// Operator !=.
	neq := getString()
	if neq != "" {
		neq = "fallback"
	}

	// Test of another variable.
	otherCheck := getString()
	if otherVar {
		otherCheck = "fallback"
	}

	// Mention of the variable where both values are constants.
	mentionsSelf := "a"
	if mentionsSelf == "x" {
		mentionsSelf = "b"
	}

	_, _, _, _ = n, neq, otherCheck, mentionsSelf
}

func conditionalValueAndTypeExclusions(ok bool, h holder, concrete myString, localSlice []int) {
	// Call as fallback replacement.
	callRep := getString()
	if callRep == "" {
		callRep = otherString()
	}

	// Field as fallback replacement.
	fieldRep := getString()
	if fieldRep == "" {
		fieldRep = h.fallback
	}

	// Interface variable with a local variable of a concrete type as replacement.
	ifaceVar := getAny()
	if ifaceVar == nil {
		ifaceVar = concrete
	}

	// Slice compared with nil, replaced by a local variable of the same slice type.
	sliceVar := getSlice()
	if sliceVar == nil {
		sliceVar = localSlice
	}

	// Boolean variable.
	flag := false
	if ok {
		flag = true
	}

	// Non-constant initializer.
	nonConstInit := getString()
	if ok {
		nonConstInit = "x"
	}

	// Non-constant overwrite.
	nonConstOverwrite := "x"
	if ok {
		nonConstOverwrite = otherString()
	}

	_, _, _, _, _, _, _ = callRep, fieldRep, ifaceVar, sliceVar, flag, nonConstInit, nonConstOverwrite
}

func condArgumentExclusions(ok bool, m map[string]string, flags []bool, str string) {
	// Map index is allowed.
	_ = cond.If(ok, m["k"], "fallback")

	// Function literal that formats is not entered.
	_ = cond.If(ok, func() string { return fmt.Sprintf("%s", str) }, func() string { return str })

	// Index in the first argument is allowed.
	_ = cond.If(flags[0], "a", "b")

	// Generic instantiation is allowed.
	_ = cond.If(ok, genericID[string](str), "fallback")

	// Non-internal/cond If is ignored.
	_ = other.If(ok, fmt.Sprintf("%s", str), "fallback")

	// Non-If 3-argument function in internal/cond is ignored.
	_ = cond.Other(ok, fmt.Sprintf("%s", str), "fallback")

	// Non-identifier LHS in zero comparison is not a cmp.Or fallback.
	fallback := getString()
	if getString() == "" {
		fallback = "b"
	}

	// Different identifier LHS in zero comparison is not a cmp.Or fallback.
	otherVar := getString()
	target := getString()
	if otherVar == "" {
		target = "b"
	}

	// Non-constant RHS in zero comparison is not a cmp.Or fallback.
	compared := getString()
	if compared == otherVar {
		compared = "b"
	}

	_ = fallback
	_ = target
	_ = compared

	// Universe interface method (nil Pkg) and function-typed struct fields do not panic.
	callers := struct {
		three func(int, int, int) int
		strFn func() string
	}{}

	_ = callers.three(1, 2, 3)

	var err error
	if err != nil {
		_ = cond.If(ok, err.Error(), "fallback")
	}

	_ = cond.If(ok, callers.strFn(), "fallback")
}
