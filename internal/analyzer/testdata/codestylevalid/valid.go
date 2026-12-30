package codestylevalid

import (
	"context"
	"reflect"

	"github.com/conga-sh/conga"
)

type CLI struct{}

func (c *CLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type stdinOwner struct {
	name       string
	targetType reflect.Type
	tags       string
}

type mapEntryDecoder struct {
	mapType       reflect.Type
	parsers       int
	decodeContext string
}

type flagBinding struct {
	cmd       string
	cmdChain  string
	flagSpec  string
	cliValues string
	state     string
}

type mapEntryError struct {
	key   string
	kind  int
	cause error
}

func (e *mapEntryError) Error() string {
	return e.key
}

type byteSizeError struct {
	raw     string
	decimal bool
	kind    int
}

func (e *byteSizeError) Error() string {
	return e.raw
}

type tableRow struct {
	name   string
	nested stdinOwner
	extra  int
}

// Package-level var is quiet (Rule 2).
var pkgVar = stdinOwner{name: "pkg", targetType: nil, tags: "default:\"x\""}

func foldMapTiers(binding flagBinding) error {
	return nil
}

func expandedC1toC5(targetType reflect.Type, parsers int, decodeContext string, keyText string, err error) (reflect.Value, reflect.Value, error) {
	// Expanded C1.
	owner := stdinOwner{
		name:       "host",
		targetType: targetType,
		tags:       "env:\"HOST\"",
	}

	// Expanded C2.
	decoder := mapEntryDecoder{
		mapType:       targetType,
		parsers:       parsers,
		decodeContext: decodeContext,
	}

	// Expanded C5.
	binding := flagBinding{
		cmd:       "cmd",
		cmdChain:  "chain",
		flagSpec:  "flag",
		cliValues: "vals",
		state:     "state",
	}
	if callErr := foldMapTiers(binding); callErr != nil {
		return reflect.Value{}, reflect.Value{}, callErr
	}

	_ = owner
	_ = decoder

	// Expanded C3.
	entryErr := &mapEntryError{
		key:   keyText,
		kind:  1,
		cause: err,
	}

	return reflect.Value{}, reflect.Value{}, entryErr
}

func quietOtherShapes(rawText string) (int, int, error) {
	// Two-field literal.
	two := stdinOwner{name: "two", tags: "x"}

	// Positional struct literal.
	pos := stdinOwner{"pos", nil, "x"}

	// Three-entry map and three-element slice.
	m := map[string]int{"a": 1, "b": 2, "c": 3}
	s := []int{1, 2, 3}

	// Table rows inside a function, including nested literal.
	rows := []tableRow{
		{name: "row1", nested: stdinOwner{name: "n1", targetType: nil, tags: "t1"}, extra: 1},
		{name: "row2", nested: stdinOwner{name: "n2", targetType: nil, tags: "t2"}, extra: 2},
	}

	// Chained Run in a non-test file is quiet for Rule 3.
	_ = conga.New[CLI]().Name("prod").Args(nil).Run()

	_ = two
	_ = pos
	_ = m
	_ = s
	_ = rows

	// Expanded literal returned after brace-free values (domain_types.go:1104 shape).
	return 0, 0, &byteSizeError{
		raw:     rawText,
		decimal: false,
		kind:    1,
	}
}

func (o stdinOwner) hasName() bool {
	return o.name != ""
}

func additionalQuietLiteralShapes() {
	// Explicit pointer table row (kept with & by using []any).
	rows := []any{
		&stdinOwner{name: "ptr", targetType: nil, tags: "t1"},
	}

	// Struct literal as method receiver inside an if header (not a call arg).
	if (stdinOwner{
		name:       "recv",
		targetType: nil,
		tags:       "t1",
	}).hasName() {
		_ = rows
	}

	// Struct literal directly assigned in an if init (not a call arg).
	if bound := (stdinOwner{
		name:       "init",
		targetType: nil,
		tags:       "t1",
	}); bound.name != "" {
		_ = bound
	}
}
