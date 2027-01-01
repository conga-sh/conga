package spec

import (
	"maps"

	"github.com/conga-sh/conga/internal/tokenizer"
)

const (
	// FailureUnknownFlag is a flag no command on the chain declares.
	FailureUnknownFlag ParseFailureKind = iota
	// FailureUnknownShorthand is a shorthand rune no command on the chain declares.
	FailureUnknownShorthand
	// FailureMissingValue is a value-taking flag with no value.
	FailureMissingValue
	// FailureTakesNoValue is a value attached to a flag that takes none.
	FailureTakesNoValue
	// FailureWhyFormat is an unknown --why format.
	FailureWhyFormat
)

// ParseFailureKind says why a flag token did not bind.
type ParseFailureKind int

// ParseFailure describes a flag token that did not bind. The caller words the
// error.
type ParseFailure struct {
	Kind  ParseFailureKind
	Token tokenizer.Token
	// Flag is the declared flag, nil for an unknown one, and Spelling is the
	// flag as typed, with its dashes.
	Flag     *Flag
	Spelling string
	// Rune is the unknown shorthand.
	Rune rune
	// Next is the token after a flag that is missing its value, or nil.
	Next *tokenizer.Token
	// FlagsBefore holds the values bound before the failure.
	FlagsBefore map[*Flag][]string
}

// Line holds what a routed token stream binds.
type Line struct {
	Flags       map[*Flag][]string
	Spellings   map[*Flag]string
	Positionals []string
	// Dash holds the words after --, non-nil when DashArgs captures them.
	Dash []string
	// Raw holds the words RawArgs captures, non-nil once it captures one.
	Raw []string
	// LeadingOperands counts the positionals typed before the last command word.
	LeadingOperands int
	// Failure is the first token that did not bind. Parsing skips it and goes on.
	Failure *ParseFailure
	// Pending is the flag left without its value at the end of the routed tokens,
	// which leave out command words, or nil.
	Pending *Flag
	// Unresolved holds the flag tokens that name no declared flag.
	Unresolved []tokenizer.Token
	// ValueTokens holds the indexes of the tokens that a flag took as its value.
	ValueTokens []int
	// Terminated reports that the parser reached the -- terminator.
	Terminated bool
}

// ParseTokens routes tokens from root, applies the end-of-line rule for implicit
// commands, and binds the rest. The run and the Bootstrap step of completion read
// a typed line through it, so they select the same command and bind the same
// values. Complete uses the same router and parser, and also resolves flags on
// implicit commands the line has not entered yet.
func ParseTokens(root *Command, tokens []tokenizer.Token) (Route, Line) {
	route := routeTokens(root, tokens)
	route.enterTerminalImplicit(route.operandsAfterTerminator())

	scope := flagScope{
		chain:          route.Chain,
		selectionIndex: route.SelectionIndex,
	}

	return route, parseLine(scope, route.Tokens, route.CommandIndex)
}

// flagScope resolves flags on chain, then on the implicit commands below it that
// levelChains holds (none for ParseTokens, which has entered the ones the line
// selects). selectionIndex is the token index of the earliest token that selects a
// subcommand beyond the root; its zero value precedes no token (completion).
type flagScope struct {
	chain          []*Command
	levelChains    [][]*Command
	selectionIndex int
}

// long resolves a long flag, and reports whether name is its no- form.
func (scope flagScope) long(name string) (*Flag, bool) {
	if flag := scope.exactLong(name); flag != nil {
		return flag, false
	}

	flag := ResolveNegatedFlag(name, scope.exactLong)

	return flag, flag != nil
}

func (scope flagScope) exactLong(name string) *Flag {
	if flag := FindFlagInChain(scope.chain, name); flag != nil {
		return flag
	}

	flag, _ := resolveLongFlagInLevels(scope.levelChains, name, findCLIFlagInChain)

	return flag
}

func (scope flagScope) short(r rune) (*Flag, int) {
	return resolveShortFlagInChain(scope.chain, scope.levelChains, r)
}

// preselectionVersionFlag resolves the built-in --version flag for tok when it
// precedes the selection boundary and normal long and short lookup has already
// found nothing. The rule requires an enabled root version flag, no declared
// CLI version flag on the chain, a leaf that is not a built-in command, and,
// for a short token, the root's configured VersionShort rune. shortRune is ignored
// for a long token.
func (scope flagScope) preselectionVersionFlag(tok tokenizer.Token, shortRune rune) *Flag {
	if len(scope.chain) == 0 || tok.Index >= scope.selectionIndex {
		return nil
	}

	root := scope.chain[0]
	if !root.VersionFlagVisible(true) || findCLIFlagInChain(scope.chain, "version") != nil {
		return nil
	}

	if scope.chain[len(scope.chain)-1].IsBuiltin() {
		return nil
	}

	switch tok.Type {
	case tokenizer.TokenTypeLongFlag:
		if tok.Name == "version" {
			return BuiltinVersionFlag
		}
	case tokenizer.TokenTypeShortFlag:
		if root.VersionShort != 0 && shortRune == root.VersionShort {
			return BuiltinVersionFlag
		}
	case tokenizer.TokenTypePositional, tokenizer.TokenTypeTerminator, tokenizer.TokenTypeUnknown:
		// Only flag tokens can request the built-in version flag.
	}

	return nil
}

type lineParser struct {
	flagScope

	leaf         *Command
	commandIndex int
	scanner      *tokenizer.Scanner
	line         Line
}

func (parser *lineParser) fail(failure ParseFailure) {
	if parser.line.Failure == nil {
		// A shallow clone is a safe snapshot: the parser only appends.
		failure.FlagsBefore = maps.Clone(parser.line.Flags)
		parser.line.Failure = &failure
	}
}

func (parser *lineParser) bind(flag *Flag, value string) {
	parser.line.Flags[flag] = append(parser.line.Flags[flag], value)
}

// startRaw hands tok and every later token to RawArgs when the declared
// arguments are full, and reports whether it did. A token typed before the
// command name never starts RawArgs, because it was not typed for the wrapped
// program.
func (parser *lineParser) startRaw(tok tokenizer.Token) bool {
	if tok.Index < parser.commandIndex || !parser.line.fallsBackToRaw(parser.leaf) {
		return false
	}

	parser.line.Raw = append(parser.line.Raw, tok.Raw)
	parser.line.Raw = append(parser.line.Raw, parser.remainingWords()...)

	return true
}

func (parser *lineParser) remainingWords() []string {
	words := make([]string, 0)

	for parser.scanner.HasNext() {
		tok, _ := parser.scanner.Next()
		words = append(words, tok.Raw)
	}

	return words
}

func (parser *lineParser) bindOperand(tok tokenizer.Token) {
	if !parser.startRaw(tok) {
		parser.line.Positionals = append(parser.line.Positionals, tok.Raw)
	}
}

func (parser *lineParser) parseTerminator() {
	parser.line.Terminated = true

	if parser.leaf.DashArgs != nil {
		parser.line.Dash = parser.remainingWords()
	}
}

func (parser *lineParser) parseLong(tok tokenizer.Token) {
	flag, negated := parser.long(tok.Name)
	if flag == nil {
		flag = parser.preselectionVersionFlag(tok, 0)
	}

	spelling := "--" + tok.Name

	if flag == nil {
		if !parser.startRaw(tok) {
			parser.line.Unresolved = append(parser.line.Unresolved, tok)
			parser.fail(ParseFailure{
				Kind:     FailureUnknownFlag,
				Token:    tok,
				Spelling: spelling,
			})
		}

		return
	}

	parser.line.Spellings[flag] = spelling

	if flag == BuiltinWhyFlag {
		parser.parseWhy(tok)

		return
	}

	if tok.HasAttachedValue && (flag.IsCounter || negated) {
		parser.fail(ParseFailure{
			Kind:     FailureTakesNoValue,
			Token:    tok,
			Flag:     flag,
			Spelling: spelling,
		})

		return
	}

	switch {
	case flag.IsCounter:
		parser.bind(flag, "1")
	case negated:
		parser.bind(flag, "false")
	case tok.HasAttachedValue:
		parser.bind(flag, tok.Value)
	case flag.IsBool:
		parser.bind(flag, "true")
	default:
		parser.bindNext(tok, flag, spelling)
	}
}

func (parser *lineParser) parseWhy(tok tokenizer.Token) {
	switch {
	case !tok.HasAttachedValue:
		parser.bind(BuiltinWhyFlag, WhyFormatText)
	case !parser.chain[0].WhyJSONEnabled:
		parser.fail(ParseFailure{
			Kind:     FailureTakesNoValue,
			Token:    tok,
			Flag:     BuiltinWhyFlag,
			Spelling: "--" + tok.Name,
		})
	case tok.Value == WhyFormatText || tok.Value == WhyFormatJSON:
		parser.bind(BuiltinWhyFlag, tok.Value)
	default:
		parser.fail(ParseFailure{
			Kind:  FailureWhyFormat,
			Token: tok,
			Flag:  BuiltinWhyFlag,
		})
	}
}

// bindNext binds the next token when it can be a value, so a flag-shaped token
// such as --help stays in the stream. Without one, --completion takes an empty
// value and any other flag fails.
func (parser *lineParser) bindNext(tok tokenizer.Token, flag *Flag, spelling string) {
	next, ok := parser.scanner.Peek()
	if ok && next.CanBindAsFlagValue() {
		parser.scanner.Next()
		parser.bind(flag, next.Raw)
		parser.line.ValueTokens = append(parser.line.ValueTokens, next.Index)

		return
	}

	failure := ParseFailure{
		Kind:     FailureMissingValue,
		Token:    tok,
		Flag:     flag,
		Spelling: spelling,
	}
	if ok {
		failure.Next = &next
	} else {
		parser.line.Pending = flag
	}

	if flag == BuiltinCompletionFlag {
		parser.bind(flag, "")

		return
	}

	parser.fail(failure)
}

func (parser *lineParser) parseShort(tok tokenizer.Token) {
	resolve := func(r rune) (*Flag, int) {
		flag, depth := parser.short(r)
		if flag == nil {
			return parser.preselectionVersionFlag(tok, r), depth
		}

		return flag, depth
	}

	registered := false

	if len(tok.ShortRunes) > 0 {
		flag, _ := resolve(tok.ShortRunes[0])
		registered = flag != nil
	}

	if !registered && tok.IsNegativeNumber() {
		parser.bindOperand(tok)

		return
	}

	if !registered && len(tok.ShortRunes) > 0 && parser.startRaw(tok) {
		return
	}

	walk := WalkShorthand(tok.ShortRunes, tok.HasAttachedValue, resolve)

	for index, step := range walk.Steps {
		parser.bindRune(tok, index, step.Flag)
	}

	if walk.UnresolvedAt >= 0 {
		unknown := tok.ShortRunes[walk.UnresolvedAt]
		parser.line.Unresolved = append(parser.line.Unresolved, tok)
		parser.fail(ParseFailure{
			Kind:  FailureUnknownShorthand,
			Token: tok,
			Rune:  unknown,
		})
	}
}

// bindRune binds the flag named by the cluster's rune at index. A flag that
// takes a value is always the walk's last step.
func (parser *lineParser) bindRune(tok tokenizer.Token, index int, flag *Flag) {
	runes := tok.ShortRunes
	last := index == len(runes)-1
	attached := tok.HasAttachedValue && last
	spelling := "-" + string(runes[index])

	parser.line.Spellings[flag] = spelling

	switch {
	case flag.IsCounter && attached:
		parser.fail(ParseFailure{
			Kind:     FailureTakesNoValue,
			Token:    tok,
			Flag:     flag,
			Spelling: spelling,
		})
	case flag.IsCounter:
		parser.bind(flag, "1")
	case attached:
		parser.bind(flag, tok.Value)
	case flag.IsBool:
		parser.bind(flag, "true")
	case !last:
		value := string(runes[index+1:])
		if tok.HasAttachedValue {
			value += "=" + tok.Value
		}

		parser.bind(flag, value)
	default:
		parser.bindNext(tok, flag, spelling)
	}
}

// fallsBackToRaw reports whether the next operand or undeclared flag starts
// RawArgs on leaf.
func (line *Line) fallsBackToRaw(leaf *Command) bool {
	return leaf.RawArgs != nil && len(line.Positionals) >= len(leaf.Args)
}

func parseLine(scope flagScope, tokens []tokenizer.Token, commandIndex int) Line {
	parser := &lineParser{
		flagScope:    scope,
		leaf:         scope.chain[len(scope.chain)-1],
		commandIndex: commandIndex,
		scanner:      tokenizer.NewScanner(tokens),
		line: Line{
			Flags:       make(map[*Flag][]string),
			Spellings:   make(map[*Flag]string),
			Positionals: make([]string, 0),
		},
	}

	for parser.scanner.HasNext() {
		tok, _ := parser.scanner.Next()
		before := len(parser.line.Positionals)

		switch tok.Type {
		case tokenizer.TokenTypeLongFlag:
			parser.parseLong(tok)
		case tokenizer.TokenTypeShortFlag:
			parser.parseShort(tok)
		case tokenizer.TokenTypePositional:
			parser.bindOperand(tok)
		case tokenizer.TokenTypeTerminator:
			parser.parseTerminator()
		case tokenizer.TokenTypeUnknown:
		}

		if tok.Index < commandIndex {
			parser.line.LeadingOperands += len(parser.line.Positionals) - before
		}
	}

	return parser.line
}
