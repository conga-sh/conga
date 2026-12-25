package spec

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/conga-sh/conga/internal/completion/wire"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/internal/style"
	"github.com/conga-sh/conga/internal/tokenizer"
	"github.com/conga-sh/conga/predict"
)

// CompleteOptions configures the execution of the completion engine.
//
// Predictors read the process environment through predict.Context, and Dir is
// the directory that filesystem predictors resolve relative paths against
// (empty means the process working directory).
type CompleteOptions struct {
	RegisteredPredictors map[string]predict.Predictor
	Dir                  string
}

// CompletionAnalysis carries the invocation facts parsed from the typed
// portion of a completion command line. It is produced before feature pruning
// so the engine can resolve configuration and bind bootstrap fields from the
// same tokens the candidate pass will later see.
type CompletionAnalysis struct {
	CommandChain   []*Command
	FlagValues     map[*Flag][]string
	PositionalArgs []string
	DashArgs       []string
	RawArgs        []string
}

// AnalyzeCompletion parses every complete word in args (all words except the
// fragment being completed) with the same tolerant walker used for candidate
// generation. It performs no candidate resolution and does not mutate the
// command tree. Command routing runs first so raw fallback is evaluated
// against the routed leaf, matching the runtime parser.
func AnalyzeCompletion(rootCmd *Command, args []string) CompletionAnalysis {
	if rootCmd == nil {
		return CompletionAnalysis{}
	}

	normArgs := args
	if len(normArgs) == 0 {
		normArgs = []string{""}
	}

	typedTokens := normArgs[:len(normArgs)-1]
	toks := tokenizer.Tokenize(typedTokens)

	routingWalker := newASTCompletionWalker(rootCmd, CompleteOptions{})
	routingWalker.walkTokens(toks)
	// The -- terminator already ran terminal implicit selection through
	// enterTerminatorImplicit. Running it again would re-resolve builtin
	// visibility against the grown chain and descend a level too far.
	if !routingWalker.inTerminator {
		routingWalker.applyTerminalImplicit()
	}

	walker := newASTCompletionWalker(rootCmd, CompleteOptions{})
	walker.analysisLeaf = routingWalker.currentCmd
	walker.walkTokens(toks)

	if !walker.inTerminator {
		walker.applyTerminalImplicit()
	}

	return walker.analysis()
}

// Complete evaluates command-line arguments up to the cursor against the AST Command tree
// and returns the resolved Result containing completion items and shell directives.
func Complete(rootCmd *Command, args []string, opts CompleteOptions) predict.Result {
	if rootCmd == nil {
		return predict.None().Invoke(predict.Context{})
	}

	normArgs := args
	if len(normArgs) == 0 {
		normArgs = []string{""}
	}

	typedTokens, toComplete := normArgs[:len(normArgs)-1], normArgs[len(normArgs)-1]
	toks := tokenizer.Tokenize(typedTokens)

	walker := newASTCompletionWalker(rootCmd, opts)
	walker.predictsTerminatorOperands = true
	walker.walkTokens(toks)

	return walker.resolveTarget(toComplete)
}

// completionGroupKey identifies a mutually-exclusive group on the command that
// declares its members. Runtime validation scopes xor/and/oneof groups per
// command, so a same-named group on an ancestor must not suppress a
// descendant's candidates.
type completionGroupKey struct {
	owner *Command
	name  string
}

type astCompletionWalker struct {
	rootCmd          *Command
	opts             CompleteOptions
	currentCmd       *Command
	cmdChain         []*Command
	flagsSet         map[*Flag][]string
	xorGroupsSet     map[completionGroupKey]*Flag
	oneOfGroupsSet   map[completionGroupKey]*Flag
	nonRepeatableSet map[*Flag]bool
	posArgs          []string
	inTerminator     bool
	rawActive        bool
	// deferredTokens records an unknown flag (or the unresolved remainder of a
	// shorthand cluster) consumed where the current command cannot fall back to
	// RawArgs, plus the positional operands consumed while a flag stays
	// deferred. The runtime parser decides the fallback on the routed command,
	// so the walker replays the tokens against the entered command
	// (resolveDeferredRawFallback): a flag the entered command declares binds
	// normally, and only a flag it does not declare falls back to RawArgs or
	// stays deferred for deeper commands.
	deferredTokens   []tokenizer.Token
	pendingFlagValue *Flag
	// terminatorOperandsFollow records whether operands follow the -- terminator,
	// so the terminal implicit selection mirrors the binder's ownership rule.
	terminatorOperandsFollow bool
	// predictsTerminatorOperands makes the candidate walker treat the word
	// being completed as an operand after the -- terminator, so the implicit
	// child's positional candidates are offered. Analysis walkers leave it
	// false and mirror the runtime using only the tokens present.
	predictsTerminatorOperands bool
	// tokens is the typed token stream walked so far. The shared implicit
	// depth scan reads it directly, exactly like the binder's routing scan, so
	// a flag that precedes the command declaring it still selects the child.
	tokens []tokenizer.Token
	// levelChains memoizes implicitLevelChains for levelChainsOwner. Use
	// levelChainsBelow rather than reading it directly.
	levelChains      [][]*Command
	levelChainsOwner *Command

	analysisLeaf         *Command
	analysisPositionals  []string
	analysisDashArgs     []string
	analysisRawArgs      []string
	analysisInTerminator bool
	analysisRawFallback  bool
}

func newASTCompletionWalker(rootCmd *Command, opts CompleteOptions) *astCompletionWalker {
	return &astCompletionWalker{
		rootCmd:          rootCmd,
		opts:             opts,
		currentCmd:       rootCmd,
		cmdChain:         []*Command{rootCmd},
		flagsSet:         make(map[*Flag][]string),
		xorGroupsSet:     make(map[completionGroupKey]*Flag),
		oneOfGroupsSet:   make(map[completionGroupKey]*Flag),
		nonRepeatableSet: make(map[*Flag]bool),
		posArgs:          make([]string, 0),
	}
}

func (w *astCompletionWalker) walkTokens(toks []tokenizer.Token) {
	w.tokens = toks

	for i := range toks {
		operandsFollow := w.predictsTerminatorOperands || i+1 < len(toks)
		w.consumeToken(toks[i], operandsFollow)
	}
}

// enterCommand moves the walker into cmd, resetting positional state exactly
// like an explicitly named subcommand.
func (w *astCompletionWalker) enterCommand(cmd *Command) {
	w.currentCmd = cmd
	w.cmdChain = append(w.cmdChain, cmd)
	w.posArgs = make([]string, 0)
}

// levelChainsBelow returns the command chain active after entering each
// unentered implicit level below currentCmd, nearest first. The result is
// memoized per currentCmd: a command has exactly one chain from the root, so
// the cache stays valid however the walker moves, including the rollback in
// applySelectedImplicitForCandidates.
func (w *astCompletionWalker) levelChainsBelow() [][]*Command {
	if w.levelChainsOwner != w.currentCmd {
		w.levelChains = implicitLevelChains(w.cmdChain, implicitDescendants(w.currentCmd))
		w.levelChainsOwner = w.currentCmd
	}

	return w.levelChains
}

// lookupChain returns the commands whose flags are reachable at the current
// position. While an implicit command has not been entered, its flags are still
// valid before the operand that selects it, so the whole unentered implicit
// chain is appended.
func (w *astCompletionWalker) lookupChain() []*Command {
	if w.currentCmd.ImplicitCommand() == nil {
		return w.cmdChain
	}

	return append(slices.Clone(w.cmdChain), implicitDescendants(w.currentCmd)...)
}

// resolveLongFlag resolves a long flag against the active chain first so
// root-only built-ins keep their visibility, then against CLI flags declared by
// unentered implicit commands, nearest first. It never resolves the no- form:
// consumeLongFlag relies on a nil result to fall back to resolveNegatableFlag
// and record the flag as negated.
func (w *astCompletionWalker) resolveLongFlag(name string) *Flag {
	if flag := FindFlagInChain(w.cmdChain, name); flag != nil {
		return flag
	}

	flag, _ := resolveLongFlagInLevels(w.levelChainsBelow(), name, findCLIFlagInChain)

	return flag
}

// resolveNegatableFlag resolves the positive flag behind a no--prefixed token
// while preserving builtin visibility.
func (w *astCompletionWalker) resolveNegatableFlag(name string) *Flag {
	return ResolveNegatedFlag(name, w.resolveLongFlag)
}

// resolveShortFlag resolves a shorthand against the active chain first so
// root-only built-ins keep their visibility, then against CLI flags declared by
// unentered implicit commands, nearest first. It shares resolveShortFlagInChain
// with the implicit-depth scan, so completion and routing cannot disagree on
// which flag a rune names.
func (w *astCompletionWalker) resolveShortFlag(r rune) *Flag {
	flag, _ := resolveShortFlagInChain(w.cmdChain, w.levelChainsBelow(), r)

	return flag
}

// applyTerminalImplicit mirrors the runtime terminal implicit selection: end of
// tokens, or the -- terminator once enterTerminatorImplicit records its operand
// rule. A runnable command runs itself unless a flag bound so far is declared
// only by its implicit descendants, or unless it does not own operands that
// follow the -- terminator, in which case the walker enters as many levels as
// those rules require. A built-in rendering request counts only on the command
// where the built-in is visible.
func (w *astCompletionWalker) applyTerminalImplicit() {
	w.enterTerminalImplicitLevels(TerminalImplicitLevels(
		w.cmdChain,
		w.tokens,
		w.terminatorOperandsFollow,
	))
}

// enterTerminalImplicitLevels enters the requested number of implicit levels.
func (w *astCompletionWalker) enterTerminalImplicitLevels(levels int) {
	for range levels {
		implicit := w.currentCmd.ImplicitCommand()
		if implicit == nil {
			return
		}

		w.enterCommand(implicit)
	}
}

// applySelectedImplicitForCandidates enters exactly the implicit levels selected
// by the flags bound so far, so positional and subcommand candidates match the
// runtime route. Explicit children of a non-runnable intermediate branch stay
// visible: the next word may name one of them. A selected hidden or deprecated
// command is entered like a visible one once its own flag selects it, so only
// its operands are offered; isSubcommandEligible keeps its name out of the
// subcommand list, and isSuppressedImplicitCommand keeps the flags of an
// unentered hidden or deprecated command undiscoverable.
func (w *astCompletionWalker) applySelectedImplicitForCandidates() bool {
	requiredDepth := w.implicitFlagDepth()
	if requiredDepth == 0 {
		return false
	}

	previousChain := w.cmdChain
	w.enterTerminalImplicitLevels(requiredDepth)

	return len(w.cmdChain) > len(previousChain)
}

// rawFallbackCommand returns the command whose RawArgs would take the word being
// completed: the current command, or the implicit leaf selected by the flags
// bound so far. It returns nil when neither falls back to RawArgs.
func (w *astCompletionWalker) rawFallbackCommand() *Command {
	if w.canFallbackToRaw() {
		return w.currentCmd
	}

	return w.selectedImplicitRawCommand()
}

// selectedImplicitRawCommand returns the implicit leaf selected by the flags
// bound so far when it falls back to RawArgs, or nil. It probes through
// applySelectedImplicitForCandidates on a clone, so flag-name candidates stay
// on the literal surface and the walker's state is untouched whichever way
// the probe decides.
func (w *astCompletionWalker) selectedImplicitRawCommand() *Command {
	probe := w.cloneForProbe()

	if !probe.applySelectedImplicitForCandidates() {
		return nil
	}

	// Replay any deferred tokens against the selected leaf before deciding:
	// a flag the leaf declares binds instead of falling back to RawArgs, and
	// replaying its value can fill the positionals RawArgs waits behind.
	probe.resolveDeferredRawFallback()

	if !probe.rawActive && !probe.canFallbackToRaw() {
		return nil
	}

	return probe.currentCmd
}

// cloneForProbe copies the walker with its mutable maps and slices cloned,
// so a probe's replay (which binds flags, consumes deferred tokens, and may
// enter raw mode) cannot leak into the walker it probed.
func (w *astCompletionWalker) cloneForProbe() *astCompletionWalker {
	probe := *w

	probe.flagsSet = make(map[*Flag][]string, len(w.flagsSet))
	for flag, values := range w.flagsSet {
		probe.flagsSet[flag] = slices.Clone(values)
	}

	probe.xorGroupsSet = maps.Clone(w.xorGroupsSet)
	probe.oneOfGroupsSet = maps.Clone(w.oneOfGroupsSet)
	probe.nonRepeatableSet = maps.Clone(w.nonRepeatableSet)
	probe.deferredTokens = slices.Clone(w.deferredTokens)
	probe.posArgs = slices.Clone(w.posArgs)
	probe.cmdChain = slices.Clone(w.cmdChain)

	return &probe
}

// implicitFlagDepth returns the number of implicit descendant levels required
// to resolve the typed flag tokens. It delegates to ImplicitFlagDepth, which
// shares flagDepthInLevels with the binder's TerminalImplicitLevels, so a flag
// typed before the command that declares it contributes the depth the runtime
// will charge it.
func (w *astCompletionWalker) implicitFlagDepth() int {
	return ImplicitFlagDepth(w.cmdChain, w.tokens)
}

// enterTerminatorImplicit moves the walker into the implicit chain the runtime
// selects for tokens after the -- terminator. It applies the same rules as the
// end-of-tokens selection, including a child-only flag selecting a deeper
// implicit command, so candidate suggestions match the routed runtime chain.
func (w *astCompletionWalker) enterTerminatorImplicit(operandsFollow bool) {
	w.terminatorOperandsFollow = operandsFollow
	w.applyTerminalImplicit()
}

// canFallbackToRaw reports whether the runtime parser would route the next
// unbound token into RawArgs: the routed command declares RawArgs and every
// declared positional argument is already filled.
func (w *astCompletionWalker) canFallbackToRaw() bool {
	return w.currentCmd.RawArgs != nil && len(w.posArgs) >= len(w.currentCmd.Args)
}

// consumePendingFlagValueToken applies a pending flag value to tok, reporting
// whether the token was consumed as that value.
func (w *astCompletionWalker) consumePendingFlagValueToken(tok tokenizer.Token) bool {
	if w.pendingFlagValue == nil {
		return false
	}

	if tok.CanBindAsFlagValue() {
		w.consumePendingFlagValue(tok.Raw)

		return true
	}

	// binder.go consumeNextValue refuses this token as a flag value and
	// reports "flag ... requires a value"; the walker stays tolerant: the
	// flag is left unfilled and the token is processed on its own shape.
	// The built-in --completion flag takes an empty value instead
	// (handleCompletionFlag) and keeps parsing.
	if w.pendingFlagValue == BuiltinCompletionFlag {
		w.consumePendingFlagValue("")
	} else {
		w.pendingFlagValue = nil
	}

	return false
}

// enterPositionalImplicit descends the implicit chain until raw matches a
// subcommand or the chain ends, reporting the matched subcommand.
func (w *astCompletionWalker) enterPositionalImplicit(raw string) *Command {
	for {
		implicit := w.currentCmd.ImplicitCommand()
		if implicit == nil {
			return nil
		}

		w.enterCommand(implicit)

		if matched := w.currentCmd.FindSubcommand(raw); matched != nil {
			w.enterCommand(matched)

			return matched
		}
	}
}

// negativeNumberOperand reports whether tok is a negative-number token the
// runtime parser binds as a positional because its first shorthand is not
// registered.
func (w *astCompletionWalker) negativeNumberOperand(tok tokenizer.Token) bool {
	return tok.IsNegativeNumber() &&
		(len(tok.ShortRunes) == 0 || w.resolveShortFlag(tok.ShortRunes[0]) == nil)
}

// unregisteredShorthand reports whether tok's first shorthand resolves to no
// flag on the active chain or its implicit descendants.
func (w *astCompletionWalker) unregisteredShorthand(tok tokenizer.Token) bool {
	return len(tok.ShortRunes) > 0 && w.resolveShortFlag(tok.ShortRunes[0]) == nil
}

// entersImplicitOnToken reports whether tok is an operand-shaped token that
// should trigger implicit-chain entry during the tolerant walk: a positional
// word, or a negative-number value the runtime parser binds as a positional.
func (w *astCompletionWalker) entersImplicitOnToken(tok tokenizer.Token) bool {
	if w.inTerminator || w.rawActive || w.currentCmd.ImplicitCommand() == nil {
		return false
	}

	if tok.Type == tokenizer.TokenTypePositional {
		return true
	}

	return tok.Type == tokenizer.TokenTypeShortFlag && w.negativeNumberOperand(tok)
}

func (w *astCompletionWalker) consumeToken(tok tokenizer.Token, operandsFollow bool) {
	if w.consumePendingFlagValueToken(tok) {
		return
	}

	matchedSubcommand := w.matchSubcommand(tok)

	if matchedSubcommand != nil {
		w.enterCommand(matchedSubcommand)
		w.resolveDeferredRawFallback()
	} else if w.entersImplicitOnToken(tok) {
		matchedSubcommand = w.enterPositionalImplicit(tok.Raw)
		w.resolveDeferredRawFallback()
	} else if tok.Type == tokenizer.TokenTypeTerminator && !w.inTerminator {
		w.enterTerminatorImplicit(operandsFollow)
		w.resolveDeferredRawFallback()
	}

	w.trackAnalysisToken(tok, matchedSubcommand)

	if w.rawActive {
		return
	}

	if w.inTerminator {
		w.consumeTerminatorToken(tok)

		return
	}

	switch tok.Type {
	case tokenizer.TokenTypeTerminator:
		w.inTerminator = true
	case tokenizer.TokenTypeLongFlag:
		w.consumeLongFlag(tok)
	case tokenizer.TokenTypeShortFlag:
		w.consumeShortFlag(tok)
	case tokenizer.TokenTypePositional:
		w.consumePositional(tok, matchedSubcommand)
	case tokenizer.TokenTypeUnknown:
		// No-op for unclassified token
	}

	w.recordDeferredOperand(tok, matchedSubcommand)
}

// recordDeferredOperand records a positional operand consumed while a flag
// stays deferred, because entering a command discards the posArgs it filled
// and the replay at the entered command must still see it. A word that named
// a subcommand is skipped because routing consumed it; an operand that only
// entered an implicit command is still recorded. Unknown flags record
// themselves through fallBackToRawOnUnknownFlag, and a flag the current chain
// declares (and its value) already bound and needs no replay; recording it
// again would bind it twice.
func (w *astCompletionWalker) recordDeferredOperand(tok tokenizer.Token, matchedSubcommand *Command) {
	if matchedSubcommand != nil || len(w.deferredTokens) == 0 || w.rawActive {
		return
	}

	if tok.Type == tokenizer.TokenTypePositional || w.negativeNumberOperand(tok) {
		w.deferredTokens = append(w.deferredTokens, tok)
	}
}

// consumeTerminatorToken attributes a token after the -- terminator. Words
// captured by DashArgs are opaque and never fill declared positionals; without
// DashArgs they bind positionals until the runtime parser overflows into
// RawArgs.
func (w *astCompletionWalker) consumeTerminatorToken(tok tokenizer.Token) {
	if w.currentCmd.DashArgs != nil {
		return
	}

	if w.canFallbackToRaw() {
		w.rawActive = true

		return
	}

	w.posArgs = append(w.posArgs, tok.Raw)
}

// matchSubcommand resolves a positional token against the current command's
// subcommands. Tokens after the -- terminator never route to a subcommand.
func (w *astCompletionWalker) matchSubcommand(tok tokenizer.Token) *Command {
	if tok.Type != tokenizer.TokenTypePositional || w.inTerminator {
		return nil
	}

	return w.currentCmd.FindSubcommand(tok.Raw)
}

// trackAnalysisToken mirrors the runtime token parser's positional, dash, and
// raw attribution for the bootstrap document's completion-time view. The candidate walker
// stays tolerant of tokens the runtime parser rejects, so analysis state is
// tracked alongside it rather than derived from posArgs. Raw fallback uses the
// routed leaf because routing removes subcommand tokens before parsing.
func (w *astCompletionWalker) trackAnalysisToken(tok tokenizer.Token, matchedSubcommand *Command) {
	if matchedSubcommand != nil {
		return
	}

	if w.analysisRawFallback {
		w.analysisRawArgs = append(w.analysisRawArgs, tok.Raw)

		return
	}

	if w.analysisInTerminator {
		w.trackAnalysisTerminatorToken(tok)

		return
	}

	switch tok.Type {
	case tokenizer.TokenTypeTerminator:
		w.analysisInTerminator = true

		if w.currentCmd.DashArgs != nil {
			w.analysisDashArgs = make([]string, 0)
		}
	case tokenizer.TokenTypeLongFlag:
		w.trackAnalysisLongFlag(tok)
	case tokenizer.TokenTypeShortFlag:
		w.trackAnalysisShortFlag(tok)
	case tokenizer.TokenTypePositional:
		w.trackAnalysisPositional(tok.Raw)
	case tokenizer.TokenTypeUnknown:
		// No-op for unclassified token
	}
}

// trackAnalysisTerminatorToken attributes a token after the -- terminator:
// DashArgs captures everything, while RawArgs captures only the overflow.
func (w *astCompletionWalker) trackAnalysisTerminatorToken(tok tokenizer.Token) {
	if w.currentCmd.DashArgs != nil {
		w.analysisDashArgs = append(w.analysisDashArgs, tok.Raw)

		return
	}

	w.trackAnalysisPositional(tok.Raw)
}

// trackAnalysisPositional binds a positional token until the declared
// arguments are full, then falls back to RawArgs like the runtime parser.
func (w *astCompletionWalker) trackAnalysisPositional(raw string) {
	if w.canAnalysisRawFallback() {
		w.startAnalysisRawFallback(raw)

		return
	}

	w.analysisPositionals = append(w.analysisPositionals, raw)
}

// trackAnalysisLongFlag starts the raw fallback for an unknown long flag once
// the declared positional arguments are full. Known flags bind normally.
func (w *astCompletionWalker) trackAnalysisLongFlag(tok tokenizer.Token) {
	if w.resolveLongFlag(tok.Name) != nil || w.resolveNegatableFlag(tok.Name) != nil {
		return
	}

	if w.canAnalysisRawFallback() {
		w.startAnalysisRawFallback(tok.Raw)
	}
}

// trackAnalysisShortFlag mirrors the runtime short-flag rules: a negative
// number binds as a positional value until the declared arguments are full,
// and an unknown shorthand starts the raw fallback at the same point.
func (w *astCompletionWalker) trackAnalysisShortFlag(tok tokenizer.Token) {
	if w.negativeNumberOperand(tok) {
		if w.canAnalysisRawFallback() {
			w.startAnalysisRawFallback(tok.Raw)

			return
		}

		w.analysisPositionals = append(w.analysisPositionals, tok.Raw)

		return
	}

	if w.unregisteredShorthand(tok) && w.canAnalysisRawFallback() {
		w.startAnalysisRawFallback(tok.Raw)
	}
}

// canAnalysisRawFallback reports whether the runtime parser would route the
// next unbound token into RawArgs.
func (w *astCompletionWalker) canAnalysisRawFallback() bool {
	leaf := w.currentCmd
	if w.analysisLeaf != nil {
		leaf = w.analysisLeaf
	}

	return leaf.RawArgs != nil && len(w.analysisPositionals) >= len(leaf.Args)
}

// startAnalysisRawFallback enters raw mode, capturing this token and every
// following token into RawArgs.
func (w *astCompletionWalker) startAnalysisRawFallback(raw string) {
	w.analysisRawFallback = true
	w.analysisRawArgs = append(w.analysisRawArgs, raw)
}

// registerGroups records the flag's xor and oneof groups as used, scoped to the
// command that declares the flag.
func (w *astCompletionWalker) registerGroups(flag *Flag) {
	owner := w.flagOwner(flag)

	if flag.XorGroup != "" {
		w.xorGroupsSet[completionGroupKey{owner: owner, name: flag.XorGroup}] = flag
	}

	if flag.OneOfGroup != "" {
		w.oneOfGroupsSet[completionGroupKey{owner: owner, name: flag.OneOfGroup}] = flag
	}
}

// markNonRepeatable flags the flag as already consumed for repeat-suppression
// unless its kind legitimately repeats (slices, counters, maps).
func (w *astCompletionWalker) markNonRepeatable(flag *Flag) {
	if !flag.IsSlice && !flag.IsCounter && !flag.IsMap {
		w.nonRepeatableSet[flag] = true
	}
}

func (w *astCompletionWalker) consumePendingFlagValue(value string) {
	flag := w.pendingFlagValue
	w.flagsSet[flag] = append(w.flagsSet[flag], value)
	w.registerGroups(flag)
	w.markNonRepeatable(flag)

	w.pendingFlagValue = nil
}

func (w *astCompletionWalker) markFlagConsumed(flag *Flag, hasAttached bool, attachedValue string, negated bool) {
	w.registerGroups(flag)

	if flag.IsBool {
		value := "true"

		switch {
		case negated:
			value = "false"
		case hasAttached:
			value = attachedValue
		}

		w.flagsSet[flag] = append(w.flagsSet[flag], value)
		w.markNonRepeatable(flag)

		return
	}

	if flag.IsCounter {
		// A counter takes no value: the runtime parser rejects an attached
		// one, so every occurrence counts as "1", as the binder records it.
		w.flagsSet[flag] = append(w.flagsSet[flag], "1")

		return
	}

	if hasAttached {
		w.flagsSet[flag] = append(w.flagsSet[flag], attachedValue)
		w.markNonRepeatable(flag)
	} else {
		w.pendingFlagValue = flag
	}
}

// consumeUnregisteredShorthand handles a short-flag token before cluster
// parsing when it is an unregistered shorthand (including a negative number
// that is not a registered shorthand) and reports whether the token was
// consumed. The runtime parser binds an unregistered shorthand to RawArgs when
// the declared positionals are full and reports an unknown flag otherwise; a
// negative number binds as a positional when raw fallback is not available.
func (w *astCompletionWalker) consumeUnregisteredShorthand(tok tokenizer.Token) bool {
	if w.negativeNumberOperand(tok) {
		if w.canFallbackToRaw() {
			w.rawActive = true
		} else {
			w.posArgs = append(w.posArgs, tok.Raw)
		}

		return true
	}

	if w.unregisteredShorthand(tok) {
		w.fallBackToRawOnUnknownFlag(tok)

		return true
	}

	return false
}

func (w *astCompletionWalker) consumeLongFlag(tok tokenizer.Token) {
	flag := w.resolveLongFlag(tok.Name)

	negated := false

	if flag == nil {
		flag = w.resolveNegatableFlag(tok.Name)
		negated = flag != nil
	}

	if flag == nil {
		w.fallBackToRawOnUnknownFlag(tok)

		return
	}

	w.markFlagConsumed(flag, tok.HasAttachedValue, tok.Value, negated)
}

// fallBackToRawOnUnknownFlag mirrors the runtime parser's RawArgs fallback for
// an unknown flag. Where the current command cannot take the fallback, the
// decision is deferred: the runtime parser makes it on the routed command,
// which a later subcommand name or the flags' implicit selection may still
// change. The flag token is recorded so the replay at the entered command can
// bind it when that command declares it.
func (w *astCompletionWalker) fallBackToRawOnUnknownFlag(tok tokenizer.Token) {
	if w.canFallbackToRaw() {
		w.rawActive = true

		return
	}

	w.deferredTokens = append(w.deferredTokens, tok)
}

// resolveDeferredRawFallback settles the deferred tokens after the walker
// entered a command by replaying every token through the walker's own handlers
// against the entered command, stopping once rawActive is set. A word consumed
// as a pending flag value is not recorded again. A flag the entered command
// declares binds normally, and a flag it does not declare falls back to RawArgs
// or stays deferred for deeper subcommands while replay continues for the
// remaining tokens.
func (w *astCompletionWalker) resolveDeferredRawFallback() {
	if len(w.deferredTokens) == 0 {
		return
	}

	deferred := w.deferredTokens
	w.deferredTokens = nil

	for _, tok := range deferred {
		if w.rawActive {
			return
		}

		if w.consumePendingFlagValueToken(tok) {
			continue
		}

		switch tok.Type {
		case tokenizer.TokenTypeLongFlag:
			w.consumeLongFlag(tok)
		case tokenizer.TokenTypeShortFlag:
			w.consumeShortFlag(tok)
		case tokenizer.TokenTypePositional:
			w.consumePositional(tok, nil)
		default:
			// Terminator and unclassified tokens carry no deferred binding.
		}

		w.recordDeferredOperand(tok, nil)
	}
}

// deferredFlagValueOnlyOnDescendants reports whether the word being completed
// is the value of the last deferred flag token: a long flag, short flag, or
// short cluster without an attached value whose last rune takes a value on the
// active chain or on every descendant that declares it (with at least one
// descendant declaring it). A bool or counter declaration keeps subcommand
// candidates, because the word after such a flag may still name the subcommand
// at run time.
func (w *astCompletionWalker) deferredFlagValueOnlyOnDescendants() bool {
	if len(w.deferredTokens) == 0 {
		return false
	}

	tok := w.deferredTokens[len(w.deferredTokens)-1]
	if tok.HasAttachedValue {
		return false
	}

	switch tok.Type {
	case tokenizer.TokenTypeLongFlag:
		if w.resolveLongFlag(tok.Name) != nil || w.resolveNegatableFlag(tok.Name) != nil {
			return false
		}

		return descendantFlagsTakeValueOnly(w.currentCmd, func(flag *Flag) bool {
			return flag.Name == tok.Name || slices.Contains(flag.Aliases, tok.Name)
		})
	case tokenizer.TokenTypeShortFlag:
		if len(tok.ShortRunes) == 0 {
			return false
		}

		// A cluster with an earlier value-taking rune already took the rest of
		// the cluster as its value, so the next word may still name a
		// subcommand. Check this before resolving lastRune in case lastRune
		// names a value-taking flag on the active chain (such as -eg or -fge).
		if len(tok.ShortRunes) > 1 && w.clusterValueStartsEarly(tok) {
			return false
		}

		lastRune := tok.ShortRunes[len(tok.ShortRunes)-1]
		if flag := FindShortFlagInChain(w.cmdChain, lastRune); flag != nil {
			return flag.TakesValue()
		}

		return descendantFlagsTakeValueOnly(w.currentCmd, func(flag *Flag) bool {
			return flag.Short == lastRune
		})
	default:
		return false
	}
}

// clusterValueStartsEarly reports whether an earlier rune of the cluster takes
// a value on the active chain or on a descendant, so the cluster's last rune is
// part of that value rather than a flag awaiting the next word.
func (w *astCompletionWalker) clusterValueStartsEarly(tok tokenizer.Token) bool {
	earlier := tok.ShortRunes[:len(tok.ShortRunes)-1]

	for _, r := range earlier {
		if flag := FindShortFlagInChain(w.cmdChain, r); flag != nil && flag.TakesValue() {
			return true
		}
	}

	return descendantFlagsTakeValueOnly(w.currentCmd, func(flag *Flag) bool {
		for _, r := range earlier {
			if flag.Short == r && flag.TakesValue() {
				return true
			}
		}

		return false
	})
}

// consumeShortFlag binds the resolved prefix of a shorthand cluster and defers
// any unresolved remainder so entering a subcommand that declares it can bind
// it. Raw is kept unchanged on the deferred copy so a digit after a resolved
// rune (such as -q5) is not re-read as a negative-number operand.
func (w *astCompletionWalker) consumeShortFlag(tok tokenizer.Token) {
	runes := tok.ShortRunes

	if w.consumeUnregisteredShorthand(tok) {
		return
	}

	// Steps is the resolved prefix: runes before an unresolved one stay bound,
	// exactly as the token parser binds them before reporting the unknown rune.
	walk := WalkShorthand(runes, tok.HasAttachedValue, func(r rune) (*Flag, int) {
		return w.resolveShortFlag(r), 0
	})

	for index, step := range walk.Steps {
		flag := step.Flag

		w.registerGroups(flag)

		if flag.IsCounter {
			// A counter takes no value (see markFlagConsumed).
			w.flagsSet[flag] = append(w.flagsSet[flag], "1")

			continue
		}

		if flag.IsBool {
			value := "true"
			if tok.HasAttachedValue && index == len(runes)-1 {
				value = tok.Value
			}

			w.flagsSet[flag] = append(w.flagsSet[flag], value)
			w.markNonRepeatable(flag)

			continue
		}

		if index < len(runes)-1 {
			value := string(runes[index+1:])
			if tok.HasAttachedValue {
				value += "=" + tok.Value
			}

			w.flagsSet[flag] = append(w.flagsSet[flag], value)
			w.markNonRepeatable(flag)

			return
		}

		if tok.HasAttachedValue {
			w.flagsSet[flag] = append(w.flagsSet[flag], tok.Value)
			w.markNonRepeatable(flag)

			return
		}

		w.pendingFlagValue = flag

		return
	}

	if walk.UnresolvedAt >= 0 {
		remainder := tok
		remainder.ShortRunes = runes[walk.UnresolvedAt:]
		w.deferredTokens = append(w.deferredTokens, remainder)
	}
}

func (w *astCompletionWalker) consumePositional(tok tokenizer.Token, matchedSubcommand *Command) {
	if matchedSubcommand != nil {
		return
	}

	if w.canFallbackToRaw() {
		w.rawActive = true

		return
	}

	w.posArgs = append(w.posArgs, tok.Raw)
}

func (w *astCompletionWalker) buildCompletionContext(toComplete string) predict.Context {
	flagValueMap := make(map[string]string)
	flagMultiValuesMap := make(map[string][]string)

	for flag, values := range w.flagsSet {
		if len(values) == 0 {
			continue
		}

		lastValue := values[len(values)-1]
		clonedValues := slices.Clone(values)

		flagValueMap[flag.Name] = lastValue
		flagMultiValuesMap[flag.Name] = clonedValues

		for _, alias := range flag.Aliases {
			flagValueMap[alias] = lastValue
			flagMultiValuesMap[alias] = clonedValues
		}

		if flag.Short != 0 {
			shortStr := string(flag.Short)
			flagValueMap[shortStr] = lastValue
			flagMultiValuesMap[shortStr] = clonedValues
		}
	}

	return predict.Context{
		ToComplete:      toComplete,
		Args:            slices.Clone(w.posArgs),
		Flags:           flagValueMap,
		FlagMultiValues: flagMultiValuesMap,
		Dir:             w.opts.Dir,
	}
}

// analysis returns the parsed invocation facts for the engine's early bootstrap
// pass. Positional, dash, and raw attribution mirrors the runtime token parser:
// declared arguments consume positionals first, and RawArgs captures the
// overflow. NoCLI engine flags are excluded because they can never be supplied
// on the command line.
func (w *astCompletionWalker) analysis() CompletionAnalysis {
	values := make(map[*Flag][]string, len(w.flagsSet))
	for flag, flagValues := range w.flagsSet {
		if flag.NoCLI || len(flagValues) == 0 {
			continue
		}

		values[flag] = slices.Clone(flagValues)
	}

	return CompletionAnalysis{
		CommandChain:   slices.Clone(w.cmdChain),
		FlagValues:     values,
		PositionalArgs: slices.Clone(w.analysisPositionals),
		DashArgs:       slices.Clone(w.analysisDashArgs),
		RawArgs:        slices.Clone(w.analysisRawArgs),
	}
}

func (w *astCompletionWalker) resolveTarget(toComplete string) predict.Result {
	compCtx := w.buildCompletionContext(toComplete)

	if w.pendingFlagValue != nil {
		return w.completePendingFlag(toComplete, compCtx)
	}

	if w.rawActive {
		return w.trailingArgsAction(w.currentCmd.RawArgs.Predictor).Invoke(compCtx)
	}

	// A deferred unknown flag falls back to RawArgs when the flags bound so far
	// select a raw-capable implicit leaf, exactly like the explicitly named
	// leaf, where the walker would already be in raw mode.
	if len(w.deferredTokens) > 0 {
		if rawCommand := w.selectedImplicitRawCommand(); rawCommand != nil {
			return w.trailingArgsAction(rawCommand.RawArgs.Predictor).Invoke(compCtx)
		}
	}

	if w.inTerminator {
		return w.completeTerminatorPositional(compCtx)
	}

	if strings.Contains(toComplete, "=") {
		if invoked, handled := w.completeAttachedFlag(toComplete, compCtx); handled {
			return invoked
		}
	}

	if strings.HasPrefix(toComplete, "-") {
		flagAction := w.completeFlagNamesAction(compCtx.ToComplete)
		if rawCommand := w.rawFallbackCommand(); rawCommand != nil {
			return predict.Batch(flagAction, w.trailingArgsAction(rawCommand.RawArgs.Predictor)).Invoke(compCtx)
		}

		return flagAction.Invoke(compCtx)
	}

	// A deferred flag that only descendants declare: the run routes a word in
	// the value position as the subcommand and then reports the flag missing
	// its value (`p --env deploy` fails with "flag --env=STRING requires a
	// value", while `p --env deploy prod` binds env=prod), so a command name
	// offered at this position cannot complete to a valid line. Only a bool
	// or counter declaration on a descendant accepts such a word, because the
	// flag then takes no value and the word still names the subcommand. When
	// every descendant declaring that flag takes a value, nothing is offered.
	if w.deferredFlagValueOnlyOnDescendants() {
		return predict.None().Invoke(compCtx)
	}

	// A child-only flag selects the implicit chain at runtime. Flag-name
	// completion above deliberately stays on the literal root surface, but
	// positional and subcommand candidates must follow the selected command.
	if w.applySelectedImplicitForCandidates() {
		compCtx = w.buildCompletionContext(toComplete)
	}

	cmdOrArgAction := w.completeSubcommandsAndArgsAction(toComplete)
	if w.suppressBareSpaceFlags() {
		return cmdOrArgAction.Invoke(compCtx)
	}

	return predict.Batch(cmdOrArgAction, w.completeFlagNamesAction(toComplete)).Invoke(compCtx)
}

// suppressBareSpaceFlags reports whether flag candidates are withheld at a bare
// space. The engine offers subcommands and positional arguments there and
// reserves flags for the "-" prefix, uniformly across every shell; the
// application-prefixed <APP>_COMPLETION_BARE_SPACE_FLAGS sideband restores the
// flags when a user opts in. A command with no subcommands, positional
// arguments, or raw args has nothing else to offer, so its flags stay visible.
func (w *astCompletionWalker) suppressBareSpaceFlags() bool {
	if wire.BareSpaceFlagsEnabled(w.rootCmd.CompletionEnvPrefix) {
		return false
	}

	return w.currentCmd.HasUserSubcommands() || len(w.currentCmd.Args) > 0 || w.currentCmd.RawArgs != nil
}

func (w *astCompletionWalker) completePendingFlag(toComplete string, compCtx predict.Context) predict.Result {
	baseAction := resolveFlagAction(w.pendingFlagValue, w.opts.RegisteredPredictors, w.rootCmd.WhyFormats())
	previousValues := compCtx.FlagValues(w.pendingFlagValue.Name)
	action := wrapSliceAction(baseAction, w.pendingFlagValue.IsSlice || w.pendingFlagValue.IsMap, w.pendingFlagValue.Sep, previousValues).Tag("values")
	compCtx.ToComplete = toComplete

	return action.Invoke(compCtx)
}

func (w *astCompletionWalker) completeAttachedFlag(toComplete string, compCtx predict.Context) (predict.Result, bool) {
	flagPrefix, valuePart, _ := strings.Cut(toComplete, "=")

	var flag *Flag

	negated := false

	if flagName, cut := strings.CutPrefix(flagPrefix, "--"); cut {
		flag = w.resolveLongFlag(flagName)
		if flag == nil {
			flag = w.resolveNegatableFlag(flagName)
			negated = flag != nil
		}
	} else if shortName, shortCut := strings.CutPrefix(flagPrefix, "-"); shortCut {
		// A cluster completes like its final rune: WalkShorthand stops at the
		// first value-taking or unresolved rune, so a valid cluster ending in
		// a value-taking or bool flag walks every rune, while a counter-ending
		// cluster is settled by the counter check below, an unresolved rune
		// offers nothing, and a cluster whose earlier value-taking rune
		// already consumed the rest offers nothing.
		runes := []rune(shortName)
		walk := WalkShorthand(runes, true, func(r rune) (*Flag, int) {
			return w.resolveShortFlag(r), 0
		})

		if len(walk.Steps) == 0 || walk.UnresolvedAt != -1 || len(walk.Steps) != len(runes) {
			return predict.Result{}, true
		}

		flag = walk.Steps[len(walk.Steps)-1].Flag
	}

	if flag == nil {
		return predict.Result{}, false
	}

	// A counter, a negated bool, and --why without JSON output take no value,
	// so "--verbose=", "--no-redirects=", and "--why=" (when JSON is disabled)
	// have nothing to complete and no value usage line to show.
	if flag.IsCounter || negated || (flag == BuiltinWhyFlag && !w.rootCmd.WhyJSONEnabled) {
		return predict.Result{}, true
	}

	baseAction := resolveFlagAction(flag, w.opts.RegisteredPredictors, w.rootCmd.WhyFormats())
	previousValues := compCtx.FlagValues(flag.Name)
	action := wrapSliceAction(baseAction, flag.IsSlice || flag.IsMap, flag.Sep, previousValues).Tag("values")

	subCtx := compCtx
	subCtx.ToComplete = valuePart
	invoked := action.Invoke(subCtx)

	for i := range invoked.Items {
		invoked.Items[i].Display = cmp.Or(invoked.Items[i].Display, invoked.Items[i].Value)
		invoked.Items[i].Value = flagPrefix + "=" + invoked.Items[i].Value
	}

	return invoked, true
}

// trailingArgsAction resolves the completion strategy for a trailing
// collector. An untagged collector yields no candidates: the words are opaque,
// so the engine does not guess a domain. Unlike a slice positional, repeated
// words are legitimate forwarded arguments, so no value exclusion applies.
func (w *astCompletionWalker) trailingArgsAction(predictorSpec *PredictorSpec) predict.Predictor {
	if predictorSpec == nil {
		return predict.None().Tag("arguments")
	}

	action, ok := resolvePredictorSpec(predictorSpec, w.opts.RegisteredPredictors)
	if !ok {
		return predict.None().Tag("arguments")
	}

	return action.Tag("arguments")
}

func (w *astCompletionWalker) completeTerminatorPositional(compCtx predict.Context) predict.Result {
	if w.currentCmd.DashArgs != nil {
		return w.trailingArgsAction(w.currentCmd.DashArgs.Predictor).Invoke(compCtx)
	}

	if w.canFallbackToRaw() {
		return w.trailingArgsAction(w.currentCmd.RawArgs.Predictor).Invoke(compCtx)
	}

	posIndex := len(w.posArgs)

	arg := getArgSpec(w.currentCmd, posIndex)
	if arg == nil {
		return predict.None().Invoke(compCtx)
	}

	baseAction := resolveArgAction(arg, w.opts.RegisteredPredictors)
	action := wrapSliceAction(baseAction, arg.IsSlice || arg.IsMap, arg.Sep, compCtx.Args).Tag("arguments")

	return action.Invoke(compCtx)
}

func (w *astCompletionWalker) completeFlagNamesAction(toComplete string) predict.Predictor {
	var (
		longItems  []predict.Item
		shortItems []predict.Item
	)

	seenLong := make(map[string]bool)
	seenShort := make(map[string]bool)

	for _, cmd := range slices.Backward(w.lookupChain()) {
		if w.currentCmd.IsCompletionCmd && cmd != w.currentCmd {
			continue
		}

		if w.isSuppressedImplicitCommand(cmd) {
			continue
		}

		for _, flagSpec := range cmd.Flags {
			if !w.isFlagEligible(flagSpec) {
				continue
			}

			w.collectFlagCandidates(&longItems, &shortItems, seenLong, seenShort, flagSpec, toComplete)
		}
	}

	w.appendBuiltinFlags(&longItems, &shortItems, seenLong, seenShort, toComplete)

	var actions []predict.Predictor

	if len(longItems) > 0 {
		actions = append(actions, predict.Items(longItems...).Tag("longhand flags"))
	}

	if len(shortItems) > 0 {
		actions = append(actions, predict.Items(shortItems...).Tag("shorthand flags"))
	}

	if len(actions) == 0 {
		return predict.None()
	}

	return predict.Batch(actions...)
}

// isSuppressedImplicitCommand reports whether cmd is an unentered implicit
// descendant whose hidden or deprecated marker suppresses it from candidate
// lists. Its flags stay resolvable through lookupChain because the runtime
// still binds them before the operand that selects the command.
func (w *astCompletionWalker) isSuppressedImplicitCommand(cmd *Command) bool {
	if slices.Contains(w.cmdChain, cmd) {
		return false
	}

	return cmd.Hidden || cmd.Deprecated != ""
}

func (w *astCompletionWalker) isFlagEligible(flagSpec *Flag) bool {
	if flagSpec.Hidden {
		return false
	}

	if flagSpec.Deprecated != "" {
		return false
	}

	owner := w.flagOwner(flagSpec)

	if flagSpec.XorGroup != "" {
		given := w.xorGroupsSet[completionGroupKey{owner: owner, name: flagSpec.XorGroup}]
		if given != nil && given != flagSpec {
			return false
		}
	}

	if flagSpec.OneOfGroup != "" {
		given := w.oneOfGroupsSet[completionGroupKey{owner: owner, name: flagSpec.OneOfGroup}]
		if given != nil && given != flagSpec {
			return false
		}
	}

	return !w.nonRepeatableSet[flagSpec]
}

func (w *astCompletionWalker) collectFlagCandidates(longItems, shortItems *[]predict.Item, seenLong, seenShort map[string]bool, flagSpec *Flag, toComplete string) {
	flagStyle := style.Theme.FlagArg
	if flagSpec.IsBool {
		flagStyle = style.Theme.FlagNoArg
	} else if flagSpec.IsSlice || flagSpec.IsMap {
		flagStyle = style.Theme.FlagMultiArg
	}

	longName := "--" + flagSpec.Name
	if !seenLong[longName] {
		seenLong[longName] = true
		*longItems = append(*longItems, predict.Item{
			Value:       longName,
			Display:     longName,
			Description: flagHelpText(flagSpec),
			Style:       flagStyle,
			Tag:         "longhand flags",
		})
	}

	if flagSpec.IsNegatable {
		noName := "--no-" + flagSpec.Name
		if !seenLong[noName] {
			seenLong[noName] = true

			help := flagHelpText(flagSpec)
			if help != "" {
				help = "Disable " + help
			}

			*longItems = append(*longItems, predict.Item{
				Value:       noName,
				Display:     noName,
				Description: help,
				Style:       style.Theme.FlagNoArg,
				Tag:         "longhand flags",
			})
		}
	}

	for _, alias := range flagSpec.Aliases {
		aliasName := "--" + alias
		if !seenLong[aliasName] {
			seenLong[aliasName] = true
			*longItems = append(*longItems, predict.Item{
				Value:       aliasName,
				Display:     aliasName,
				Description: flagHelpText(flagSpec),
				Style:       flagStyle,
				Tag:         "longhand flags",
				Alias:       true,
			})
		}
	}

	if flagSpec.Short != 0 && !strings.HasPrefix(toComplete, "--") {
		shortName := "-" + string(flagSpec.Short)
		if !seenShort[shortName] {
			seenShort[shortName] = true
			*shortItems = append(*shortItems, predict.Item{
				Value:       shortName,
				Display:     shortName,
				Description: flagHelpText(flagSpec),
				Style:       flagStyle,
				Tag:         "shorthand flags",
			})
		}
	}
}

func (w *astCompletionWalker) appendBuiltinFlags(longItems, shortItems *[]predict.Item, seenLong, seenShort map[string]bool, toComplete string) {
	if !w.currentCmd.DisableHelp && !seenLong["--help"] {
		seenLong["--help"] = true

		*longItems = append(*longItems, predict.Item{
			Value:       "--help",
			Display:     "--help",
			Description: BuiltinHelpFlag.Help,
			Style:       style.Theme.FlagNoArg,
			Tag:         "longhand flags",
		})
		w.appendBuiltinShort(shortItems, seenShort, w.rootCmd.HelpShort, BuiltinHelpFlag.Help, toComplete)
	}

	// Root-only built-ins are advertised only while the invocation still routes
	// to the literal root command. A bound child-only flag already selects the
	// implicit child at runtime, so --version is not offered at the root
	// surface: the parser rejects it once the child is routed.
	if w.currentCmd.VersionFlagVisible(len(w.cmdChain) == 1) &&
		w.implicitFlagDepth() == 0 && !seenLong["--version"] {
		seenLong["--version"] = true

		*longItems = append(*longItems, predict.Item{
			Value:       "--version",
			Display:     "--version",
			Description: BuiltinVersionFlag.Help,
			Style:       style.Theme.FlagNoArg,
			Tag:         "longhand flags",
		})
		w.appendBuiltinShort(shortItems, seenShort, w.rootCmd.VersionShort, BuiltinVersionFlag.Help, toComplete)
	}

	if w.currentCmd.WhyFlagVisible() && !seenLong["--why"] {
		seenLong["--why"] = true

		*longItems = append(*longItems, w.builtinWhyItems()...)
	}

	if w.currentCmd.CompletionFlagVisible(len(w.cmdChain) == 1) && !seenLong["--completion"] {
		seenLong["--completion"] = true

		*longItems = append(*longItems, predict.Item{
			Value:       "--completion",
			Display:     "--completion",
			Description: BuiltinCompletionFlag.Help,
			Style:       style.Theme.FlagArg,
			Tag:         "longhand flags",
		})
	}
}

// appendBuiltinShort adds the shorthand candidate for a built-in flag whose
// rune was assigned through app.HelpShortFlag/app.VersionShortFlag, mirroring the
// description and style of the synthesized longhand item. Unassigned runes and
// longhand prefixes contribute nothing.
func (w *astCompletionWalker) appendBuiltinShort(shortItems *[]predict.Item, seenShort map[string]bool, short rune, description string, toComplete string) {
	if short == 0 || strings.HasPrefix(toComplete, "--") {
		return
	}

	shortName := "-" + string(short)
	if seenShort[shortName] {
		return
	}

	seenShort[shortName] = true

	*shortItems = append(*shortItems, predict.Item{
		Value:       shortName,
		Display:     shortName,
		Description: description,
		Style:       style.Theme.FlagNoArg,
		Tag:         "shorthand flags",
	})
}

// builtinWhyItems returns the flag-name-level completion items for the
// built-in --why flag. When the app enabled JSON output, the value-bearing
// --why=<format> forms replace the plain toggle item so shells insert the
// value slot (--why=) and offer the accepted formats; otherwise --why
// completes as a plain toggle.
func (w *astCompletionWalker) builtinWhyItems() []predict.Item {
	formats := w.rootCmd.WhyFormats()
	if len(formats) == 0 {
		return []predict.Item{{
			Value:       "--why",
			Display:     "--why",
			Description: BuiltinWhyFlag.Help,
			Style:       style.Theme.FlagNoArg,
			Tag:         "longhand flags",
		}}
	}

	items := make([]predict.Item, 0, len(formats))
	for _, format := range formats {
		items = append(items, predict.Item{
			Value:       "--why=" + format,
			Display:     "--why=" + format,
			Description: BuiltinWhyFlag.Help,
			Style:       style.Theme.FlagArg,
			Tag:         "longhand flags",
		})
	}

	return items
}

func (w *astCompletionWalker) completeSubcommandsAndArgsAction(toComplete string) predict.Predictor {
	if w.canFallbackToRaw() {
		return w.trailingArgsAction(w.currentCmd.RawArgs.Predictor)
	}

	subCmdItems := w.collectSubcommandCandidates(toComplete)

	var actions []predict.Predictor

	if len(subCmdItems) > 0 {
		actions = append(actions, predict.Items(subCmdItems...))
	}

	if action, ok := w.implicitOperandAction(); ok {
		actions = append(actions, action)
	}

	posIndex := len(w.posArgs)
	arg := getArgSpec(w.currentCmd, posIndex)

	if arg != nil {
		actions = append(actions, w.resolvePositionalArgAction(arg))
	}

	if len(actions) == 0 {
		return predict.None()
	}

	return predict.Batch(actions...)
}

// implicitOperandAction resolves the first operand the implicit command would
// receive at this position. A branch implicit command is not flattened into the
// parent candidate list; its own subcommands become visible after selection.
// Hidden and deprecated implicit commands are not advertised.
func (w *astCompletionWalker) implicitOperandAction() (predict.Predictor, bool) {
	implicit := w.currentCmd.ImplicitCommand()
	if implicit == nil || implicit.HasUserSubcommands() ||
		implicit.Hidden || implicit.Deprecated != "" {
		return predict.Predictor{}, false
	}

	if arg := getArgSpec(implicit, 0); arg != nil {
		return w.resolvePositionalArgAction(arg), true
	}

	if implicit.RawArgs != nil {
		return w.trailingArgsAction(implicit.RawArgs.Predictor), true
	}

	return predict.Predictor{}, false
}

func (w *astCompletionWalker) resolvePositionalArgAction(arg *Arg) predict.Predictor {
	baseAction := resolveArgAction(arg, w.opts.RegisteredPredictors)

	return wrapSliceAction(baseAction, arg.IsSlice || arg.IsMap, arg.Sep, nil).Tag("arguments")
}

func (w *astCompletionWalker) isSubcommandEligible(subcommand *Command, toComplete string) bool {
	if subcommand.Hidden || subcommand.IsHelpCmd || subcommand.IsVersionCmd {
		return false
	}

	if subcommand.Deprecated != "" {
		return false
	}

	if subcommand.IsCompletionCmd && !w.currentCmd.HasUserSubcommands() && toComplete == "" {
		return false
	}

	return true
}

func (w *astCompletionWalker) collectSubcommandCandidates(toComplete string) []predict.Item {
	if len(w.currentCmd.Subcommands) == 0 {
		return nil
	}

	sectionIndexMap := make(map[string]int)

	for _, subcommand := range w.currentCmd.Subcommands {
		if subcommand.Section != "" && !subcommand.Hidden && !subcommand.IsHelpCmd && !subcommand.IsVersionCmd && subcommand.Deprecated == "" {
			if _, ok := sectionIndexMap[subcommand.Section]; !ok {
				sectionIndexMap[subcommand.Section] = len(sectionIndexMap)
			}
		}
	}

	var subCmdItems []predict.Item

	for _, subcommand := range w.currentCmd.Subcommands {
		if !w.isSubcommandEligible(subcommand, toComplete) {
			continue
		}

		tag, cmdStyle := subcommandTagAndStyle(subcommand, sectionIndexMap)

		subCmdItems = append(subCmdItems, predict.Item{
			Value:       subcommand.Name,
			Display:     subcommand.Name,
			Description: subcommand.Summary,
			Style:       cmdStyle,
			Tag:         tag,
		})

		for _, alias := range subcommand.Aliases {
			subCmdItems = append(subCmdItems, predict.Item{
				Value:       alias,
				Display:     alias,
				Description: subcommand.Summary,
				Style:       cmdStyle,
				Tag:         tag,
				Alias:       true,
			})
		}
	}

	return subCmdItems
}

// flagOwner returns the command that declares flag within the active chain.
// Flags can only be consumed from the chain and chains only grow, so the
// declaring command is always present. Group suppression is scoped to it.
func (w *astCompletionWalker) flagOwner(flag *Flag) *Command {
	for _, cmd := range slices.Backward(w.lookupChain()) {
		if slices.Contains(cmd.Flags, flag) {
			return cmd
		}
	}

	return nil
}

// descendantFlagsTakeValueOnly reports whether at least one descendant of cmd
// declares a flag matching matches, and every such flag takes a value.
func descendantFlagsTakeValueOnly(cmd *Command, matches func(*Flag) bool) bool {
	found := false
	allTakeValue := true

	var visit func(*Command)

	visit = func(current *Command) {
		for _, subcommand := range current.Subcommands {
			for _, flag := range subcommand.Flags {
				if matches(flag) {
					found = true

					if !flag.TakesValue() {
						allTakeValue = false
					}
				}
			}

			visit(subcommand)
		}
	}

	visit(cmd)

	return found && allTakeValue
}

func subcommandTagAndStyle(subcommand *Command, sectionIndexMap map[string]int) (string, string) {
	if subcommand.Section != "" {
		return strings.ToLower(subcommand.Section) + " commands", style.Theme.Highlight(sectionIndexMap[subcommand.Section])
	}

	if len(sectionIndexMap) > 0 {
		return "other commands", style.Default
	}

	return "commands", style.Default
}

func getArgSpec(cmd *Command, posIndex int) *Arg {
	if posIndex < len(cmd.Args) {
		return cmd.Args[posIndex]
	}

	if len(cmd.Args) > 0 && (cmd.Args[len(cmd.Args)-1].IsSlice || cmd.Args[len(cmd.Args)-1].IsMap) {
		return cmd.Args[len(cmd.Args)-1]
	}

	return nil
}

func resolveArgAction(arg *Arg, registered map[string]predict.Predictor) predict.Predictor {
	var base *predict.Predictor

	if arg.Predictor != nil {
		if predictor, ok := resolvePredictorSpec(arg.Predictor, registered); ok {
			if arg.Predictor.MapValue {
				return wrapMapValuePredictor(predictor, argUsage(arg))
			}

			base = &predictor
		}
	}

	if base == nil && arg.IsMap && hasBoolMapValue(arg.TargetType) {
		return wrapMapValuePredictor(boolValues(), argUsage(arg))
	}

	if predictor, ok := narrowToEnum(base, arg.Enum); ok {
		return predictor.Tag("arguments")
	}

	return predict.None().Usage(argUsage(arg))
}

// argUsage returns a positional argument's usage line: "<name>", or
// "<name>: help" when the argument has help.
func argUsage(arg *Arg) string {
	cleanName := strings.Trim(arg.Name, "<>")

	if arg.IsMap && arg.Help == "" {
		return fmt.Sprintf("<%s>: %s", cleanName, mapEntryHint(arg.TargetType, arg.FieldTags))
	}

	if argDescription := argHelpText(arg); argDescription != "" {
		return fmt.Sprintf("<%s>: %s", cleanName, argDescription)
	}

	return fmt.Sprintf("<%s>", cleanName)
}

func resolveFlagAction(flag *Flag, registered map[string]predict.Predictor, whyFormats []string) predict.Predictor {
	predictor := resolveBaseFlagAction(flag, registered, whyFormats).Tag("values")
	if description := flagValueUsage(flag); description != "" {
		predictor = predictor.Usage(description)
	}

	return predictor
}

// flagValueUsage returns the usage line shown while a flag's value is
// completed: the flag's help text. A map flag without help that completes its
// value, or has no predictor, shows its key=value shape (mapEntryHint); one
// with a whole-entry predictor keeps flagHelpText, so an empty result leaves
// the predictor's own usage in place.
func flagValueUsage(flag *Flag) string {
	if flag.IsMap && flag.Help == "" && (flag.Predictor == nil || flag.Predictor.MapValue) {
		return mapEntryHint(flag.TargetType, flag.FieldTags)
	}

	return flagHelpText(flag)
}

// mapEntryHint describes a map entry's shape: "<key>=<value>", with the value
// type's help in place of "value" when the type has some
// ("<key>=<Path to a file>").
func mapEntryHint(mapType reflect.Type, tags FieldTags) string {
	return "<key>=<" + cmp.Or(DefaultTypeHelp(mapType, tags), "value") + ">"
}

// flagHelpText returns the flag's help description for completion candidate
// usage lines, falling back to the tag-aware default contributed by the
// value's domain type.
func flagHelpText(flag *Flag) string {
	if flag.Help != "" {
		return flag.Help
	}

	return DefaultTypeHelp(flag.TargetType, flag.FieldTags)
}

// argHelpText mirrors flagHelpText for positional arguments.
func argHelpText(arg *Arg) string {
	if arg.Help != "" {
		return arg.Help
	}

	return DefaultTypeHelp(arg.TargetType, arg.FieldTags)
}

func resolveBaseFlagAction(flag *Flag, registered map[string]predict.Predictor, whyFormats []string) predict.Predictor {
	if flag == BuiltinWhyFlag {
		return predict.Values(whyFormats...)
	}

	var base *predict.Predictor

	if flag.Predictor != nil {
		if predictor, ok := resolvePredictorSpec(flag.Predictor, registered); ok {
			if flag.Predictor.MapValue {
				return wrapMapValuePredictor(predictor, "")
			}

			base = &predictor
		}
	}

	if base == nil && flag.IsMap && hasBoolMapValue(flag.TargetType) {
		return wrapMapValuePredictor(boolValues(), "")
	}

	if base == nil && flag.IsBool {
		values := boolValues()
		base = &values
	}

	// The synthesized feature map flag carries Enum only as help metadata,
	// and user maps cannot declare one, so maps are never narrowed.
	enum := flag.Enum
	if flag.IsMap {
		enum = nil
	}

	if predictor, ok := narrowToEnum(base, enum); ok {
		return predictor
	}

	return predict.None()
}

// narrowToEnum returns the field's predictor narrowed to its enum values, the
// bare enum values when the field has no predictor, or base unchanged when the
// field has no enum. The boolean is false when there is neither a predictor
// nor an enum.
func narrowToEnum(base *predict.Predictor, enum []string) (predict.Predictor, bool) {
	switch {
	case base != nil && len(enum) > 0:
		return base.Include(enum...), true
	case base != nil:
		return *base, true
	case len(enum) > 0:
		return predict.Values(enum...), true
	default:
		return predict.Predictor{}, false
	}
}

func resolvePredictorSpec(spec *PredictorSpec, registered map[string]predict.Predictor) (predict.Predictor, bool) {
	switch spec.Kind {
	case PredictorKindPredictable:
		return spec.Build(), true
	case PredictorKindFile:
		return predict.Files(spec.Patterns...), true
	case PredictorKindCustom:
		if registered != nil {
			if predictor, ok := registered[spec.Name]; ok {
				return predictor, true
			}
		}

		return predict.None(), false
	default:
		return resolveBuiltinPredictor(spec.Kind)
	}
}

func resolveBuiltinPredictor(kind PredictorKind) (predict.Predictor, bool) {
	switch kind {
	case PredictorKindDir:
		return predict.Dirs(), true
	case PredictorKindExec:
		return predict.Executables(), true
	case PredictorKindSymlink:
		return predict.Symlinks(), true
	case PredictorKindNone:
		return predict.None(), true
	default:
		return predict.None(), false
	}
}

// boolValues offers the two values a bool field completes to.
func boolValues() predict.Predictor {
	return predict.Values("true", "false")
}

// hasBoolMapValue reports whether targetType is a map whose values are bools.
func hasBoolMapValue(targetType reflect.Type) bool {
	return targetType != nil && targetType.Kind() == reflect.Map && targetType.Elem().Kind() == reflect.Bool
}

// wrapMapValuePredictor completes one map entry with a value predictor.
// Before the '=', or with an empty key, it offers nothing and shows usage.
// After "key=", it runs value on the text after the key's '=', the first one,
// as the binder cuts. MultiParts puts the text before the cursor's segment in
// front of each candidate and doesn't filter them again, so the value
// predictor's own filtering, directives, usage and timeout apply unchanged.
// Its own timeout governs, so the wrapper adds none.
func wrapMapValuePredictor(value predict.Predictor, usage string) predict.Predictor {
	return predict.MultiParts("=", func(partsCtx predict.Context) predict.Predictor {
		switch {
		case len(partsCtx.Parts) == 0 || partsCtx.Parts[0] == "":
			return predict.None()
		case len(partsCtx.Parts) == 1:
			return value
		default:
			return completeValueContainingEquals(value, partsCtx)
		}
	}).Usage(usage).Timeout(-1)
}

// completeValueContainingEquals completes a map value that itself contains
// '='. MultiParts splits at the last '=', so the value predictor runs on the
// whole text after the key's '=' and each candidate keeps only its text after
// that last '='; MultiParts puts the rest back in front. Only candidates that
// start with the typed text up to that '=' (case-sensitive) survive, and only
// the NoSpace and KeepOrder directives carry over: predict has no public way
// to set the others. Values containing '=' are rare (a path such as "a=b/").
func completeValueContainingEquals(value predict.Predictor, partsCtx predict.Context) predict.Predictor {
	valuePrefix := strings.Join(partsCtx.Parts[1:], "=") + "="

	valueCtx := partsCtx
	valueCtx.Parts = partsCtx.Parts[:1]
	valueCtx.ToComplete = valuePrefix + partsCtx.ToComplete

	result := value.Invoke(valueCtx)

	matching := slicex.Filter(result.Items, func(item predict.Item) bool {
		return strings.HasPrefix(item.Value, valuePrefix)
	})
	items := slicex.Map(matching, func(item predict.Item) predict.Item {
		item.Display = cmp.Or(item.Display, item.Value)
		item.Value = strings.TrimPrefix(item.Value, valuePrefix)

		return item
	})

	entry := predict.Items(items...)
	if result.Directive.Has(predict.DirectiveNoSpace) {
		entry = entry.NoSpace()
	}

	if result.Directive.Has(predict.DirectiveKeepOrder) {
		entry = entry.KeepOrder()
	}

	return entry.Usage(result.Usage)
}

func wrapSliceAction(base predict.Predictor, isSlice bool, sep string, prevValues []string) predict.Predictor {
	if !isSlice {
		return base
	}

	if sep == "" || sep == "none" {
		if len(prevValues) == 0 {
			return base
		}

		return base.Exclude(prevValues...)
	}

	delim := sep

	// The element predictor's own timeout governs, so the wrapper adds none.
	return predict.MultiParts(delim, func(sliceCtx predict.Context) predict.Predictor {
		toExclude := make([]string, 0, len(sliceCtx.Parts)+len(prevValues))
		toExclude = append(toExclude, sliceCtx.Parts...)

		for _, prev := range prevValues {
			for subcommand := range strings.SplitSeq(prev, delim) {
				if subcommand != "" {
					toExclude = append(toExclude, subcommand)
				}
			}
		}

		return base.Exclude(toExclude...)
	}).Timeout(-1)
}
