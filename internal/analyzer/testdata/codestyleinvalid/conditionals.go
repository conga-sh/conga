package codestyleinvalid

import (
	"fmt"

	"congalint.test/fixtures/internal/cond"
)

const (
	defaultLabel = "items"
	singleLabel  = "item"
)

var (
	pkgStringFallback = "default"
	pkgIntFallback    = 42
	pkgPtrFallback    = new(int)
)

func getString() string { return "" }
func getInt() int       { return 0 }
func getPtr() *int      { return nil }

func fallbackCases(localStr string, localInt int, localPtr *int) {
	s1 := getString() // want `^use cmp\.Or for the fallback value of s1$`
	if s1 == "" {
		s1 = "fallback"
	}

	s2 := getString() // want `^use cmp\.Or for the fallback value of s2$`
	if s2 == "" {
		s2 = localStr
	}

	s3 := getString() // want `^use cmp\.Or for the fallback value of s3$`
	if s3 == "" {
		s3 = pkgStringFallback
	}

	n1 := getInt() // want `^use cmp\.Or for the fallback value of n1$`
	if n1 == 0 {
		n1 = 7
	}

	n2 := getInt() // want `^use cmp\.Or for the fallback value of n2$`
	if n2 == 0 {
		n2 = localInt
	}

	n3 := getInt() // want `^use cmp\.Or for the fallback value of n3$`
	if n3 == 0 {
		n3 = pkgIntFallback
	}

	p1 := getPtr() // want `^use cmp\.Or for the fallback value of p1$`
	if p1 == nil {
		p1 = localPtr
	}

	p2 := getPtr() // want `^use cmp\.Or for the fallback value of p2$`
	if p2 == nil {
		p2 = pkgPtrFallback
	}

	_, _, _, _, _, _, _, _ = s1, s2, s3, n1, n2, n3, p1, p2
}

func constantChoiceCases(flag bool, ch chan int) {
	lit := "no" // want `^use cond\.If to choose the value of lit$`
	if flag {
		lit = "yes"
	}

	named := defaultLabel // want `^use cond\.If to choose the value of named$`
	if flag {
		named = singleLabel
	}

	_ = lit
	_ = named

	switch {
	case flag:
		inCase := "a" // want `^use cond\.If to choose the value of inCase$`
		if flag {
			inCase = "b"
		}

		_ = inCase
	}

	select {
	case <-ch:
		inSelect := 1 // want `^use cond\.If to choose the value of inSelect$`
		if flag {
			inSelect = 2
		}

		_ = inSelect
	default:
	}
}

func unsafeCondArgumentCases(ok bool, args []string, arr [2]string, str string) {
	_ = cond.If(ok, fmt.Sprintf("%s", str), "fallback") // want `^cond\.If evaluates both values: use an if statement for the fmt\.Sprintf call$`
	_ = cond.If(ok, "fallback", fmt.Sprintf("%s", str)) // want `^cond\.If evaluates both values: use an if statement for the fmt\.Sprintf call$`

	_ = cond.If(ok, args[0], "fallback") // want `^cond\.If evaluates both values: use an if statement for the index expression$`
	_ = cond.If(ok, "fallback", args[0]) // want `^cond\.If evaluates both values: use an if statement for the index expression$`

	_ = cond.If(ok, arr[0], "fallback") // want `^cond\.If evaluates both values: use an if statement for the index expression$`
	_ = cond.If(ok, "fallback", arr[0]) // want `^cond\.If evaluates both values: use an if statement for the index expression$`

	_ = cond.If(ok, str[0], byte('x')) // want `^cond\.If evaluates both values: use an if statement for the index expression$`
	_ = cond.If(ok, byte('x'), str[0]) // want `^cond\.If evaluates both values: use an if statement for the index expression$`

	_ = cond.If(ok, str[1:], "fallback") // want `^cond\.If evaluates both values: use an if statement for the slice expression$`
	_ = cond.If(ok, "fallback", str[1:]) // want `^cond\.If evaluates both values: use an if statement for the slice expression$`

	_ = cond.If(ok, "--"+args[0], "fallback") // want `^cond\.If evaluates both values: use an if statement for the index expression$`

	_ = cond.If(ok, fmt.Sprintf("%s", args[0]), "fallback") // want `^cond\.If evaluates both values: use an if statement for the fmt\.Sprintf call$`
}

func finalStatementFallback() {
	s := getString() // want `^use cmp\.Or for the fallback value of s$`
	if s == "" {
		s = "fallback"
	}
}
