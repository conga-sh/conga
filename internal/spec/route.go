package spec

import (
	"slices"

	"github.com/conga-sh/conga/internal/tokenizer"
)

// Route is the outcome of matching command words in a token stream. The run and
// completion both route through routeTokens, so they select the same command.
type Route struct {
	// Chain holds the selected commands, root first.
	Chain []*Command
	// Tokens holds the tokens that named no command, in order. Tokens after a
	// help command are left out.
	Tokens []tokenizer.Token
	// CommandIndex is the token index of the last command word, 0 when none.
	CommandIndex int
	// SelectionIndex is the token index of the earliest token that selects a
	// subcommand beyond the root, or len(tokens) when no token does. A zero
	// value (with zero-based token indexes) precedes no token, so a parser
	// scope that leaves it unset accepts no pre-selection built-in flag.
	SelectionIndex int
	// Help reports that a help command ended routing. HelpPath holds the
	// positional words after it. Flags there are ignored.
	Help     bool
	HelpPath []string
	// Unmatched holds the operands typed where a subcommand was expected. One may
	// still be the value of a flag that a later command declares, so only the
	// parsed line tells whether it is unknown (see UnknownCommand).
	Unmatched []UnmatchedOperand
}

// UnknownCommand returns the first unmatched operand that no flag took as its
// value, or nil. An undeclared flag is reported before it, because its value may
// be that operand.
func (route *Route) UnknownCommand(line *Line) *UnmatchedOperand {
	if len(line.Unresolved) > 0 {
		return nil
	}

	for index := range route.Unmatched {
		if !slices.Contains(line.ValueTokens, route.Unmatched[index].Token.Index) {
			return &route.Unmatched[index]
		}
	}

	return nil
}

// Leaf returns the selected command.
func (route *Route) Leaf() *Command {
	return route.Chain[len(route.Chain)-1]
}

// UnmatchedOperand is an operand that names no subcommand of the branch command
// that ends Chain.
type UnmatchedOperand struct {
	Chain []*Command
	Token tokenizer.Token
}

// LongFlagsInChain returns the flags --name can spell on chain, built-ins
// included.
func LongFlagsInChain(chain []*Command) []*Flag {
	var flags []*Flag

	for _, cmd := range chain {
		for _, flag := range cmd.Flags {
			if !flag.NoCLI {
				flags = append(flags, flag)
			}
		}
	}

	for _, name := range []string{"help", "version", "why", "completion"} {
		if flag := FindFlagInChain(chain, name); IsBuiltinFlag(flag) {
			flags = append(flags, flag)
		}
	}

	return flags
}

// enterTerminalImplicit enters the implicit commands selected when the line ends
// without naming one (see TerminalImplicitLevels). operandsFollow reports
// whether operands follow the -- terminator.
func (route *Route) enterTerminalImplicit(operandsFollow bool) {
	if !route.Help {
		route.enterImplicit(TerminalImplicitLevels(route.Chain, route.Tokens, operandsFollow))
	}
}

// operandsAfterTerminator reports whether any token follows the -- terminator.
func (route *Route) operandsAfterTerminator() bool {
	terminator := route.terminatorIndex()

	return terminator >= 0 && terminator+1 < len(route.Tokens)
}

func (route *Route) terminatorIndex() int {
	return slices.IndexFunc(route.Tokens, func(tok tokenizer.Token) bool {
		return tok.Type == tokenizer.TokenTypeTerminator
	})
}

func (route *Route) enter(cmd *Command) {
	route.Chain = append(slices.Clip(route.Chain), cmd)
}

func (route *Route) enterImplicit(levels int) {
	for _, implicit := range implicitDescendants(route.Leaf())[:levels] {
		route.enter(implicit)
	}
}

// isOperand reports whether tok may name a command or enter an implicit one: a
// positional word, or, on a command with an implicit subcommand, a negative
// number whose first rune is no shorthand.
func (route *Route) isOperand(tok tokenizer.Token) bool {
	if tok.Type == tokenizer.TokenTypePositional {
		return true
	}

	return tok.Type == tokenizer.TokenTypeShortFlag && tok.IsNegativeNumber() &&
		route.Leaf().ImplicitCommand() != nil && !RoutingLeadingShortRegistered(route.Chain, tok)
}

// enterNamed enters the subcommand tok names, looking through implicit commands,
// and reports whether it named one. An operand that names none leaves the route
// in the innermost implicit command, which receives it.
func (route *Route) enterNamed(tok tokenizer.Token) bool {
	for {
		if named := route.Leaf().FindSubcommand(tok.Raw); named != nil {
			route.enter(named)
			route.CommandIndex = tok.Index
			route.Help = named.IsHelpCmd

			return true
		}

		implicit := route.Leaf().ImplicitCommand()
		if implicit == nil {
			return false
		}

		route.enter(implicit)
	}
}

// routeTokens selects the command chain named by tokens. It enters an implicit
// command only for an operand. The rule for the end of the line is in
// enterTerminalImplicit.
func routeTokens(root *Command, tokens []tokenizer.Token) Route {
	route := Route{
		Chain:          []*Command{root},
		SelectionIndex: len(tokens),
	}
	selected := false

	noteSelection := func(tok tokenizer.Token) {
		if selected {
			return
		}

		route.SelectionIndex = tok.Index
		selected = true
	}

	for position := 0; position < len(tokens); position++ {
		tok := tokens[position]

		// No token after the -- terminator may name a subcommand.
		if tok.Type == tokenizer.TokenTypeTerminator {
			route.Tokens = append(route.Tokens, tokens[position:]...)

			break
		}

		operand := route.isOperand(tok)

		consumesNext, depth := flagTokenDepth(route.Chain, routingLevelChains(route.Chain), tok)

		// A flag token that resolves only on an implicit descendant selects
		// that descendant at its position.
		if !operand && !selected && depth > 0 {
			noteSelection(tok)
		}

		if consumesNext && position+1 < len(tokens) && tokens[position+1].CanBindAsFlagValue() {
			route.Tokens = append(route.Tokens, tok, tokens[position+1])
			position++

			continue
		}

		if !operand {
			route.Tokens = append(route.Tokens, tok)

			continue
		}

		chainLength := len(route.Chain)
		matched := route.enterNamed(tok)

		if len(route.Chain) > chainLength {
			noteSelection(tok)
		}

		if matched {
			if route.Help {
				route.HelpPath = positionalWords(tokens[position+1:])

				break
			}

			continue
		}

		if route.Leaf().HasUserSubcommands() {
			route.Unmatched = append(route.Unmatched, UnmatchedOperand{Chain: route.Chain, Token: tok})
		}

		route.Tokens = append(route.Tokens, tok)
	}

	return route
}

func positionalWords(tokens []tokenizer.Token) []string {
	var words []string

	for _, tok := range tokens {
		if tok.Type == tokenizer.TokenTypePositional {
			words = append(words, tok.Raw)
		}
	}

	return words
}
