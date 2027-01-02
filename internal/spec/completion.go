package spec

import (
	"cmp"
	"fmt"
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

// Complete returns the candidates for the last word of args, the word at the
// cursor, against the command tree.
func Complete(rootCmd *Command, args []string, opts CompleteOptions) predict.Result {
	if rootCmd == nil {
		return predict.None().Invoke(predict.Context{})
	}

	if len(args) == 0 {
		args = []string{""}
	}

	typed, toComplete := args[:len(args)-1], args[len(args)-1]

	route := routeTokens(rootCmd, tokenizer.Tokenize(typed))
	if route.terminatorIndex() >= 0 {
		// The word at the cursor is an operand after the -- terminator.
		route.enterTerminalImplicit(true)
	}

	return newCompleter(route, opts).resolveTarget(toComplete)
}

// completer offers candidates for the word after a routed line. Its line resolves
// flags on the implicit commands below the leaf too, because the run binds them
// before the operand that enters the command.
type completer struct {
	opts  CompleteOptions
	route Route
	scope flagScope
	line  Line
}

func newCompleter(route Route, opts CompleteOptions) *completer {
	scope := flagScope{
		chain:          route.Chain,
		levelChains:    routingLevelChains(route.Chain),
		selectionIndex: route.SelectionIndex,
	}

	return &completer{
		opts:  opts,
		route: route,
		scope: scope,
		line:  parseLine(scope, route.Tokens, route.CommandIndex),
	}
}

// selected returns the completer for the command the typed flags select: this
// one, or the implicit command that declares one of them.
func (c *completer) selected() *completer {
	levels := ImplicitFlagDepth(c.route.Chain, c.route.Tokens)
	if levels == 0 {
		return c
	}

	route := c.route
	route.enterImplicit(levels)

	return newCompleter(route, c.opts)
}

func (c *completer) rootCmd() *Command { return c.route.Chain[0] }

func (c *completer) leaf() *Command { return c.route.Leaf() }

func (c *completer) fallsBackToRaw() bool { return c.line.fallsBackToRaw(c.leaf()) }

// reachable returns the commands whose flags may be typed here, the unentered
// implicit commands included.
func (c *completer) reachable() []*Command {
	return slices.Concat(c.route.Chain, implicitDescendants(c.leaf()))
}

// awaitsUnroutedFlagValue reports whether the word being completed is the value
// of a flag that only commands not named yet declare. The run then takes a
// command name typed here as the command and reports the flag missing its value
// (`p --env deploy` fails, while `p --env deploy prod` binds env=prod), so nothing
// is offered. When a descendant declares the flag as a bool or counter, the word
// may still name the subcommand.
func (c *completer) awaitsUnroutedFlagValue() bool {
	if len(c.line.Unresolved) == 0 {
		return false
	}

	tok := c.line.Unresolved[len(c.line.Unresolved)-1]
	if tok.HasAttachedValue || tok.Index != c.route.Tokens[len(c.route.Tokens)-1].Index {
		return false
	}

	if tok.Type == tokenizer.TokenTypeLongFlag {
		return descendantFlagsTakeValueOnly(c.leaf(), func(flag *Flag) bool {
			return flag.Name == tok.Name || slices.Contains(flag.Aliases, tok.Name)
		})
	}

	return c.clusterAwaitsValue(tok.ShortRunes)
}

// clusterAwaitsValue reports whether a cluster's last rune takes the next word as
// its value once a descendant is named. An earlier rune that takes a value on any
// descendant may already have taken the rest of the cluster.
func (c *completer) clusterAwaitsValue(runes []rune) bool {
	last := len(runes) - 1

	for index, r := range runes {
		if flag := FindShortFlagInChain(c.route.Chain, r); flag != nil {
			if flag.TakesValue() {
				return index == last
			}

			continue
		}

		if index < last && descendantFlagsTakeValueOnly(c.leaf(), func(flag *Flag) bool {
			return flag.Short == r && flag.TakesValue()
		}) {
			return false
		}
	}

	return descendantFlagsTakeValueOnly(c.leaf(), func(flag *Flag) bool { return flag.Short == runes[last] })
}

func (c *completer) buildCompletionContext(toComplete string) predict.Context {
	flagValueMap := make(map[string]string)
	flagMultiValuesMap := make(map[string][]string)

	for flag, values := range c.line.Flags {
		names := append([]string{flag.Name}, flag.Aliases...)
		if flag.Short != 0 {
			names = append(names, string(flag.Short))
		}

		for _, name := range names {
			flagValueMap[name] = values[len(values)-1]
			flagMultiValuesMap[name] = values
		}
	}

	return predict.Context{
		ToComplete:      toComplete,
		Args:            c.line.Positionals,
		Flags:           flagValueMap,
		FlagMultiValues: flagMultiValuesMap,
		Dir:             c.opts.Dir,
	}
}

func (c *completer) resolveTarget(toComplete string) predict.Result {
	compCtx := c.buildCompletionContext(toComplete)

	switch {
	case c.line.Pending != nil:
		return c.completePendingFlag(toComplete, compCtx)
	case c.line.Raw != nil:
		return c.rawArgsAction().Invoke(compCtx)
	case c.line.Terminated:
		return c.completeOperand().Invoke(compCtx)
	}

	// A flag typed so far may select an implicit command, whose RawArgs then take
	// an undeclared flag and the words after it.
	selected := c.selected()
	if selected.line.Raw != nil {
		return selected.rawArgsAction().Invoke(compCtx)
	}

	if strings.Contains(toComplete, "=") {
		if invoked, handled := c.completeAttachedFlag(toComplete, compCtx); handled {
			return invoked
		}
	}

	if strings.HasPrefix(toComplete, "-") {
		flagAction := c.completeFlagNamesAction(toComplete)
		if selected.fallsBackToRaw() {
			flagAction = predict.Batch(flagAction, selected.rawArgsAction())
		}

		return flagAction.Invoke(compCtx)
	}

	if c.awaitsUnroutedFlagValue() {
		return predict.None().Invoke(compCtx)
	}

	// Flag names stay on the typed command, but operands and subcommands follow
	// the command the flags select.
	return selected.completeWord(toComplete)
}

// completeWord offers the subcommands and operands a bare word may name, and the
// flags where they are shown without a dash.
func (c *completer) completeWord(toComplete string) predict.Result {
	compCtx := c.buildCompletionContext(toComplete)
	action := c.completeSubcommandsAndArgsAction(toComplete)

	if !c.suppressBareSpaceFlags() {
		action = predict.Batch(action, c.completeFlagNamesAction(toComplete))
	}

	return action.Invoke(compCtx)
}

func (c *completer) rawArgsAction() predict.Predictor {
	return c.trailingArgsAction(c.leaf().RawArgs.Predictor)
}

// completeOperand offers the candidates for an operand after the -- terminator.
func (c *completer) completeOperand() predict.Predictor {
	leaf := c.leaf()

	if leaf.DashArgs != nil {
		return c.trailingArgsAction(leaf.DashArgs.Predictor)
	}

	if c.fallsBackToRaw() {
		return c.rawArgsAction()
	}

	arg := getArgSpec(leaf, len(c.line.Positionals))
	if arg == nil {
		return predict.None()
	}

	baseAction := resolveArgAction(arg, c.opts.RegisteredPredictors)

	return wrapSliceAction(baseAction, arg.IsSlice || arg.IsMap, arg.Sep, c.line.Positionals).Tag("arguments")
}

// isFlagEligible reports whether owner's flag may still be offered: it is not
// hidden, deprecated, already given (unless it repeats), or excluded by a given
// member of its xor or oneof group.
func (c *completer) isFlagEligible(owner *Command, flag *Flag) bool {
	repeats := flag.IsSlice || flag.IsCounter || flag.IsMap
	if flag.Hidden || flag.Deprecated != "" || (!repeats && c.given(flag)) {
		return false
	}

	return !slices.ContainsFunc(owner.Flags, func(other *Flag) bool {
		sharesGroup := (flag.XorGroup != "" && other.XorGroup == flag.XorGroup) ||
			(flag.OneOfGroup != "" && other.OneOfGroup == flag.OneOfGroup)

		return other != flag && sharesGroup && c.given(other)
	})
}

func (c *completer) given(flag *Flag) bool { return len(c.line.Flags[flag]) > 0 }

// suppressBareSpaceFlags reports whether flag candidates are withheld at a bare
// space. The engine offers subcommands and positional arguments there and
// reserves flags for the "-" prefix, uniformly across every shell; the
// application-prefixed <APP>_COMPLETION_BARE_SPACE_FLAGS sideband restores the
// flags when a user opts in. A command with no subcommands, positional
// arguments, or raw args has nothing else to offer, so its flags stay visible.
func (c *completer) suppressBareSpaceFlags() bool {
	if wire.BareSpaceFlagsEnabled(c.rootCmd().CompletionEnvPrefix) {
		return false
	}

	return c.leaf().HasUserSubcommands() || len(c.leaf().Args) > 0 || c.leaf().RawArgs != nil
}

func (c *completer) completePendingFlag(toComplete string, compCtx predict.Context) predict.Result {
	baseAction := resolveFlagAction(c.line.Pending, c.opts.RegisteredPredictors, c.rootCmd().WhyFormats())
	previousValues := compCtx.FlagValues(c.line.Pending.Name)
	action := wrapSliceAction(baseAction, c.line.Pending.IsSlice || c.line.Pending.IsMap, c.line.Pending.Sep, previousValues).Tag("values")
	compCtx.ToComplete = toComplete

	return action.Invoke(compCtx)
}

func (c *completer) completeAttachedFlag(toComplete string, compCtx predict.Context) (predict.Result, bool) {
	flagPrefix, valuePart, _ := strings.Cut(toComplete, "=")

	var flag *Flag

	negated := false

	if flagName, cut := strings.CutPrefix(flagPrefix, "--"); cut {
		flag, negated = c.scope.long(flagName)
	} else if shortName, shortCut := strings.CutPrefix(flagPrefix, "-"); shortCut {
		// A cluster completes like its final rune: WalkShorthand stops at the
		// first value-taking or unresolved rune, so a valid cluster ending in
		// a value-taking or bool flag walks every rune, while a counter-ending
		// cluster is settled by the counter check below, and a cluster whose
		// earlier value-taking rune already consumed the rest offers nothing.
		// An unresolved rune after the first offers nothing, while an
		// unresolved first rune leaves the word unhandled, so that a RawArgs
		// command can complete it. A word with no letter before the = is left
		// unhandled the same way.
		runes := []rune(shortName)
		if len(runes) == 0 {
			return predict.Result{}, false
		}

		walk := WalkShorthand(runes, true, c.scope.short)
		if walk.UnresolvedAt == 0 {
			return predict.Result{}, false
		}

		if walk.UnresolvedAt != -1 || len(walk.Steps) != len(runes) {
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
	if flag.IsCounter || negated || (flag == BuiltinWhyFlag && !c.rootCmd().WhyJSONEnabled) {
		return predict.Result{}, true
	}

	baseAction := resolveFlagAction(flag, c.opts.RegisteredPredictors, c.rootCmd().WhyFormats())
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
func (c *completer) trailingArgsAction(predictorSpec *PredictorSpec) predict.Predictor {
	if predictorSpec == nil {
		return predict.None().Tag("arguments")
	}

	action, ok := resolvePredictorSpec(predictorSpec, c.opts.RegisteredPredictors)
	if !ok {
		return predict.None().Tag("arguments")
	}

	return action.Tag("arguments")
}

func (c *completer) completeFlagNamesAction(toComplete string) predict.Predictor {
	var (
		longItems  []predict.Item
		shortItems []predict.Item
	)

	seenLong := make(map[string]bool)
	seenShort := make(map[string]bool)

	for _, cmd := range slices.Backward(c.reachable()) {
		if c.leaf().IsCompletionCmd && cmd != c.leaf() {
			continue
		}

		if c.isSuppressedImplicitCommand(cmd) {
			continue
		}

		for _, flagSpec := range cmd.Flags {
			if !c.isFlagEligible(cmd, flagSpec) {
				continue
			}

			c.collectFlagCandidates(&longItems, &shortItems, seenLong, seenShort, flagSpec, toComplete)
		}
	}

	c.appendBuiltinFlags(&longItems, &shortItems, seenLong, seenShort, toComplete)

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
// lists. Its flags stay resolvable through flagScope because the runtime
// still binds them before the operand that selects the command.
func (c *completer) isSuppressedImplicitCommand(cmd *Command) bool {
	if slices.Contains(c.route.Chain, cmd) {
		return false
	}

	return cmd.Hidden || cmd.Deprecated != ""
}

func (c *completer) collectFlagCandidates(longItems, shortItems *[]predict.Item, seenLong, seenShort map[string]bool, flagSpec *Flag, toComplete string) {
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
			Description: flagSpec.helpText(),
			Style:       flagStyle,
			Tag:         "longhand flags",
		})
	}

	if flagSpec.IsNegatable {
		noName := "--no-" + flagSpec.Name
		if !seenLong[noName] {
			seenLong[noName] = true

			help := flagSpec.helpText()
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
				Description: flagSpec.helpText(),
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
				Description: flagSpec.helpText(),
				Style:       flagStyle,
				Tag:         "shorthand flags",
			})
		}
	}
}

func (c *completer) appendBuiltinFlags(longItems, shortItems *[]predict.Item, seenLong, seenShort map[string]bool, toComplete string) {
	if !c.leaf().DisableHelp && !seenLong["--help"] {
		seenLong["--help"] = true

		*longItems = append(*longItems, predict.Item{
			Value:       "--help",
			Display:     "--help",
			Description: BuiltinHelpFlag.Help,
			Style:       style.Theme.FlagNoArg,
			Tag:         "longhand flags",
		})
		c.appendBuiltinShort(shortItems, seenShort, c.rootCmd().HelpShort, BuiltinHelpFlag.Help, toComplete)
	}

	// Root-only built-ins are advertised only while the invocation still routes
	// to the literal root command. A bound child-only flag already selects the
	// implicit child at runtime, so --version is not offered at the root
	// surface: the parser accepts it only before the token that selects the
	// child.
	if c.leaf().VersionFlagVisible(len(c.route.Chain) == 1) &&
		ImplicitFlagDepth(c.route.Chain, c.route.Tokens) == 0 && !seenLong["--version"] {
		seenLong["--version"] = true

		*longItems = append(*longItems, predict.Item{
			Value:       "--version",
			Display:     "--version",
			Description: BuiltinVersionFlag.Help,
			Style:       style.Theme.FlagNoArg,
			Tag:         "longhand flags",
		})
		c.appendBuiltinShort(shortItems, seenShort, c.rootCmd().VersionShort, BuiltinVersionFlag.Help, toComplete)
	}

	if c.leaf().WhyFlagVisible() && !seenLong["--why"] {
		seenLong["--why"] = true

		*longItems = append(*longItems, c.builtinWhyItems()...)
	}

	if c.leaf().CompletionFlagVisible(len(c.route.Chain) == 1) && !seenLong["--completion"] {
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
func (c *completer) appendBuiltinShort(shortItems *[]predict.Item, seenShort map[string]bool, short rune, description string, toComplete string) {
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
func (c *completer) builtinWhyItems() []predict.Item {
	formats := c.rootCmd().WhyFormats()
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

func (c *completer) completeSubcommandsAndArgsAction(toComplete string) predict.Predictor {
	if c.fallsBackToRaw() {
		return c.rawArgsAction()
	}

	subCmdItems := c.collectSubcommandCandidates(toComplete)

	var actions []predict.Predictor

	if len(subCmdItems) > 0 {
		actions = append(actions, predict.Items(subCmdItems...))
	}

	if action, ok := c.implicitOperandAction(); ok {
		actions = append(actions, action)
	}

	arg := getArgSpec(c.leaf(), len(c.line.Positionals))

	if arg != nil {
		actions = append(actions, c.resolvePositionalArgAction(arg))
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
func (c *completer) implicitOperandAction() (predict.Predictor, bool) {
	implicit := c.leaf().ImplicitCommand()
	if implicit == nil || implicit.HasUserSubcommands() ||
		implicit.Hidden || implicit.Deprecated != "" {
		return predict.Predictor{}, false
	}

	if arg := getArgSpec(implicit, 0); arg != nil {
		return c.resolvePositionalArgAction(arg), true
	}

	if implicit.RawArgs != nil {
		return c.trailingArgsAction(implicit.RawArgs.Predictor), true
	}

	return predict.Predictor{}, false
}

func (c *completer) resolvePositionalArgAction(arg *Arg) predict.Predictor {
	baseAction := resolveArgAction(arg, c.opts.RegisteredPredictors)

	return wrapSliceAction(baseAction, arg.IsSlice || arg.IsMap, arg.Sep, nil).Tag("arguments")
}

func (c *completer) isSubcommandEligible(subcommand *Command, toComplete string) bool {
	if subcommand.Hidden || subcommand.IsHelpCmd || subcommand.IsVersionCmd {
		return false
	}

	if subcommand.Deprecated != "" {
		return false
	}

	if subcommand.IsCompletionCmd && !c.leaf().HasUserSubcommands() && toComplete == "" {
		return false
	}

	return true
}

func (c *completer) collectSubcommandCandidates(toComplete string) []predict.Item {
	if len(c.leaf().Subcommands) == 0 {
		return nil
	}

	sectionIndexMap := make(map[string]int)

	for _, subcommand := range c.leaf().Subcommands {
		if subcommand.Section != "" && !subcommand.Hidden && !subcommand.IsHelpCmd && !subcommand.IsVersionCmd && subcommand.Deprecated == "" {
			if _, ok := sectionIndexMap[subcommand.Section]; !ok {
				sectionIndexMap[subcommand.Section] = len(sectionIndexMap)
			}
		}
	}

	var subCmdItems []predict.Item

	for _, subcommand := range c.leaf().Subcommands {
		if !c.isSubcommandEligible(subcommand, toComplete) {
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

// helpText returns the declared help, or the help of the value's type.
func (i *Input) helpText() string {
	return cmp.Or(i.Help, DefaultTypeHelp(i.TargetType, i.FieldTags))
}

// predictor returns the candidates for one value: the declared or inferred
// predictor, or else fallback, narrowed to the enum. A map is never narrowed.
// usage describes a map's entry. The second result is false when there are no
// candidates.
func (i *Input) predictor(registered map[string]predict.Predictor, usage string, fallback *predict.Predictor) (predict.Predictor, bool) {
	base := fallback

	if i.Predictor != nil {
		if declared, ok := resolvePredictorSpec(i.Predictor, registered); ok {
			if i.Predictor.MapValue {
				return wrapMapValuePredictor(declared, usage), true
			}

			base = &declared
		}
	}

	if !i.IsMap {
		return narrowToEnum(base, i.Enum)
	}

	if base == nil && hasBoolMapValue(i.TargetType) {
		return wrapMapValuePredictor(boolValues(), usage), true
	}

	// The synthesized feature map flag carries Enum only as help metadata,
	// and user maps cannot declare one, so maps are never narrowed.
	return narrowToEnum(base, nil)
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
	usage := argUsage(arg)

	predictor, ok := arg.predictor(registered, usage, nil)

	if !ok {
		return predict.None().Usage(usage)
	}

	return predictor.Tag("arguments")
}

// argUsage returns a positional argument's usage line: "<name>", or
// "<name>: help" when the argument has help.
func argUsage(arg *Arg) string {
	cleanName := strings.Trim(arg.Name, "<>")

	if arg.IsMap && arg.Help == "" {
		return fmt.Sprintf("<%s>: %s", cleanName, mapEntryHint(arg.TargetType, arg.FieldTags))
	}

	if argDescription := arg.helpText(); argDescription != "" {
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
// with a whole-entry predictor keeps its help text, so an empty result leaves
// the predictor's own usage in place.
func flagValueUsage(flag *Flag) string {
	if flag.IsMap && flag.Help == "" && (flag.Predictor == nil || flag.Predictor.MapValue) {
		return mapEntryHint(flag.TargetType, flag.FieldTags)
	}

	return flag.helpText()
}

// mapEntryHint describes a map entry's shape: "<key>=<value>", with the value
// type's help in place of "value" when the type has some
// ("<key>=<Path to a file>").
func mapEntryHint(mapType reflect.Type, tags FieldTags) string {
	return "<key>=<" + cmp.Or(DefaultTypeHelp(mapType, tags), "value") + ">"
}

func resolveBaseFlagAction(flag *Flag, registered map[string]predict.Predictor, whyFormats []string) predict.Predictor {
	if flag == BuiltinWhyFlag {
		return predict.Values(whyFormats...)
	}

	var fallback *predict.Predictor

	if flag.IsBool {
		values := boolValues()
		fallback = &values
	}

	if predictor, ok := flag.predictor(registered, "", fallback); ok {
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
