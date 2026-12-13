package analyzer

import (
	"errors"
	"fmt"
	"go/token"
	"go/types"
	"maps"
	"reflect"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/conga-sh/conga/internal/spec"
)

// errUnresolvable marks analyzer setup failures: the compiled conga package
// no longer exposes the runtime objects the analyzer asserts against.
var errUnresolvable = errors.New("unresolvable conga runtime type")

// congaWrapperRoles maps the exported conga container wrapper type names to
// the field role the analyzer assigns them, mirroring the runtime's
// zero-reflection container classifier (internal/container) while
// depending only on the conga package itself. The conga package is always a
// direct import of an anchored package, so it stays fully resolvable under
// export-data dependency loading; transitive dependencies do not.
//
//nolint:gochecknoglobals // the classification contract is inherently a package-level table
var congaWrapperRoles = map[string]string{
	"Command":           "subcommand",
	"HelpCommand":       "help command",
	"VersionCommand":    "version command",
	"CompletionCommand": "completion command",
	"ConfigFile":        "config file flag",
	"Features":          "features",
	"DashArgs":          "dash args",
	"RawArgs":           "raw args",
	"OptionalFlag":      "flag",
	"RequiredFlag":      "flag",
	"Counter":           "flag",
	"OptionalArg":       "positional argument",
	"RequiredArg":       "positional argument",
}

// congaTypes holds the runtime type objects the analyzer asserts against: the
// conga lifecycle interfaces and the conga package object resolving unexported
// wrapper internals, so classification never drifts from the engine's
// zero-reflection contract.
type congaTypes struct {
	packageObject *types.Package
	runner        *types.Interface
	bootstrapper  *types.Interface
	validator     *types.Interface
	preRunner     *types.Interface
	postRunner    *types.Interface
	finalizer     *types.Interface
}

// groupPair identifies an exclusive/and group combination on a single command.
// Runtime group validation is command-scoped, so the analyzer tracks pairs per
// command rather than across the hierarchy. The kind distinguishes oneof from
// xor, whose group names live in independent namespaces.
type groupPair struct {
	kind      string
	exclusive string
	and       string
}

// groupCensus is the shared single-member group census; violations are
// attributed to the declaring field object.
type groupCensus = spec.GroupCensus[types.Object]

// commandNode is one command struct in the static hierarchy rooted at a
// conga.New anchor.
type commandNode struct {
	named      *types.Named
	structType *types.Struct
	inPackage  bool
	reportPos  token.Pos
	// envPrefix is the effective environment variable prefix inherited by the
	// command (the declaring Command[T] field's envprefix tag, else the
	// parent's, else the app-level prefix), normalized
	// with the trailing underscore the runtime schema builder applies.
	envPrefix string
	// envPrefixKnown reports whether envPrefix was resolved from literal
	// evidence (a local tag or an unambiguous app-level prefix). An unknown
	// prefix suppresses derived-name reasoning, so the analyzer may only miss
	// diagnostics, never invent them.
	envPrefixKnown bool
	// isRoot marks the command struct anchored by conga.New. conga.Features is
	// legal only on the root command struct.
	isRoot bool
	// hasBootstrapper reports whether this command or an ancestor implements
	// conga.Bootstrapper; bootstrap-tagged fields require it.
	hasBootstrapper bool
	// featuresField is the root's first valid conga.Features container; the
	// runtime allows exactly one, and featureFlagName carries the resolved
	// synthesized flag name of that container for the duplicate-container
	// diagnostic, whose note points at featuresField.
	featuresField   types.Object
	featureFlagName string
	// rawArgsField and dashArgsField are the first declared trailing-argument
	// collector of each kind; the runtime allows exactly one of each and
	// rejects a second one, naming the first declaration in the
	// duplicate-container diagnostic, whose note points at it.
	rawArgsField  types.Object
	dashArgsField types.Object
	// configFileField is the first ConfigFile container and implicitField the
	// first implicit command; the runtime rejects a second one of each,
	// naming the first.
	configFileField types.Object
	implicitField   types.Object
	// versionJSONFields records the VersionCommand fields declared on this
	// command. Their synthesized --json flag is checked against the completed
	// ancestor shadow map after the field loop, so declaration order does not
	// decide whether the collision is found.
	versionJSONFields []types.Object
	// rejected records that a field-level schema error was reported for this
	// command. The runtime aborts the command build on the first error, so its
	// group census never runs; single-member group diagnostics would be
	// unreachable and are suppressed. Same-command flag collisions count as
	// field-level errors (the flag tracker rejects them inside the field loop),
	// while ancestor shadowing is validated after the whole tree is built and
	// therefore does not suppress the census. A descendant's field error does
	// not suppress an ancestor's census either: the runtime would stop before
	// reaching it, but the ancestor's declaration error is still genuine and
	// the analyzer contract permits reporting every genuine diagnostic while
	// forbidding invented ones.
	rejected bool
}

// walker drives the static hierarchy traversal and emits diagnostics.
type walker struct {
	pass         *analysis.Pass
	conga        *congaTypes
	options      *appOptions
	reported     map[string]bool
	visitPath    map[types.Object]bool
	singleAnchor bool
	// completionState is the per-anchor completion verdict: the completion
	// command guard reports only when the anchored app definitely never calls
	// EnableCompletion.
	completionState optInState
	// featureState is the per-anchor feature verdict: the Features and
	// feature-tag guards report only when the anchored app definitely never
	// calls EnableFeatures.
	featureState optInState
	// configFileMulti tracks the root command's config-file flag arity
	// (multi tag) for the cascading guard: nil when no field is declared.
	// The state is reset per walked root.
	configFileMulti       *bool
	configFileFlagName    string
	configFileFieldObject types.Object
	configFileNode        *commandNode
	// featureEnvBindings records the environment variables the root Features
	// container binds — the combined map variable and per-feature fields —
	// with owner descriptions, for the env collision check. The state is
	// reset per walked root.
	featureEnvBindings []envBinding
	// flagEnvBindings records every flag's environment variable bindings in
	// declaration order across the walked tree. Feature-vs-flag collisions
	// iterate it in flag order, mirroring the runtime walk.
	flagEnvBindings []envBinding
	// featureEnvNode and featureEnvFieldObject locate the Features container
	// field for collision diagnostics.
	featureEnvNode        *commandNode
	featureEnvFieldObject types.Object
	// decoderState is the per-anchor RegisterDecoder verdict: without a root
	// ConfigFile, <PREFIX>_CONFIG is reserved only when the anchored app
	// definitely registers a config decoder.
	decoderState optInState
	// rootConfigFile records the root ConfigFile flag's resolved environment
	// variables for the config env collision check; nil when the root
	// declares none. The state is reset per walked root.
	rootConfigFile *configFileEnv
}

func newWalker(pass *analysis.Pass, congaTypes *congaTypes, options *appOptions, completionState, featureState, decoderState optInState, singleAnchor bool) *walker {
	return &walker{
		pass:            pass,
		conga:           congaTypes,
		options:         options,
		reported:        make(map[string]bool),
		visitPath:       make(map[types.Object]bool),
		singleAnchor:    singleAnchor,
		completionState: completionState,
		featureState:    featureState,
		decoderState:    decoderState,
	}
}

func (w *walker) walkRoot(root *anchor) {
	structType, ok := root.rootType.Underlying().(*types.Struct)
	if !ok {
		return
	}

	w.configFileMulti = nil
	w.configFileFlagName = ""
	w.configFileFieldObject = nil
	w.configFileNode = nil
	w.featureEnvBindings = nil
	w.featureEnvNode = nil
	w.featureEnvFieldObject = nil
	w.flagEnvBindings = nil
	w.rootConfigFile = nil

	node := &commandNode{
		named:           root.rootType,
		structType:      structType,
		inPackage:       w.isCurrentPackage(root.rootType.Obj()),
		reportPos:       root.position,
		envPrefix:       normalizedEnvPrefix(w.options.envPrefix),
		envPrefixKnown:  !w.options.envPrefixAmbiguous,
		isRoot:          true,
		hasBootstrapper: w.implements(types.NewPointer(root.rootType), w.conga.bootstrapper),
	}

	w.walkCommand(node, map[string]shadowOwner{}, map[rune]shadowOwner{})
	w.checkCascadingArity()

	// The config-variable check runs first and, like the runtime's
	// first-error abort, suppresses the feature env check when it reports.
	if !w.checkConfigEnvCollisions() {
		w.checkFeatureEnvCollisions()
	}
}

// walkCommand mirrors the runtime schema walk: struct tag validation per
// field, ancestor flag shadowing against the accumulated maps, and the leaf
// command Runner contract.
func (w *walker) walkCommand(node *commandNode, ancestorNames map[string]shadowOwner, ancestorShorts map[rune]shadowOwner) {
	typeObject := node.named.Obj()
	if w.visitPath[typeObject] {
		return
	}

	w.visitPath[typeObject] = true
	defer delete(w.visitPath, typeObject)

	w.checkBuiltinShortPair(node)

	branchNames := maps.Clone(ancestorNames)
	branchShorts := maps.Clone(ancestorShorts)
	branchGroups := make(map[groupPair]string)
	census := spec.NewGroupCensus[types.Object]()

	subcommandCount := 0

	var childNodes []*commandNode

	for index := range node.structType.NumFields() {
		fieldObject := node.structType.Field(index)
		tag := reflect.StructTag(node.structType.Tag(index))

		// A Command[T] field makes the command a branch whether or not the
		// analyzer can follow T: an anonymous or generic command struct isn't
		// walked, but its parent must not be treated as a leaf.
		if w.isSubcommandField(fieldObject) {
			subcommandCount++
		}

		if childNode := w.checkField(node, fieldObject, tag, branchNames, branchShorts, branchGroups, census); childNode != nil {
			childNodes = append(childNodes, childNode)
		}
	}

	w.checkVersionJSONShadows(node, branchNames)
	w.checkSingleMemberGroups(node, census)
	w.checkLifecycleReceivers(node)
	w.checkRunner(node, subcommandCount)
	w.checkBranchGrammar(node)
	w.checkTrailingGrammar(node)

	for _, childNode := range childNodes {
		w.walkCommand(childNode, branchNames, branchShorts)
	}
}

// isSubcommandField reports whether fieldObject is an exported user
// Command[T] field.
func (w *walker) isSubcommandField(fieldObject types.Object) bool {
	return fieldObject.Exported() && congaWrapperRoles[w.congaWrapperName(fieldObject.Type())] == "subcommand"
}

// checkField validates the tags of a single field and returns the child
// command node for user subcommand fields. Flag fields are folded into the
// shadow maps.
func (w *walker) checkField(node *commandNode, fieldObject types.Object, tag reflect.StructTag, branchNames map[string]shadowOwner, branchShorts map[rune]shadowOwner, branchGroups map[groupPair]string, census *groupCensus) *commandNode {
	if !fieldObject.Exported() {
		if fieldObject.Name() == "_" {
			w.validateNodeFieldTags(node, fieldObject, tag, "blank field", nil)
		}

		return nil
	}

	role, known := congaWrapperRoles[w.congaWrapperName(fieldObject.Type())]
	if !known {
		allowedKeys := spec.FieldTagKeys(w.congaFieldTagSpecs(fieldObject.Type()))
		tagErr := spec.ValidateNonContainerFieldTags(tag, allowedKeys, w.options.validationOptionsFor(node))
		w.reportFieldError(node, fieldObject, tagErr)

		return nil
	}

	switch role {
	case "subcommand":
		return w.checkSubcommandField(node, fieldObject, tag)
	case "help command":
		w.checkBuiltinCommandField(node, fieldObject, tag, role)

		return nil
	case "version command":
		if w.checkBuiltinCommandField(node, fieldObject, tag, role) {
			node.versionJSONFields = append(node.versionJSONFields, fieldObject)
		}

		return nil
	case "completion command":
		w.checkCompletionCommandField(node, fieldObject, tag)

		return nil
	case "config file flag":
		w.checkConfigFileField(node, fieldObject, tag, branchNames, branchShorts)

		return nil
	case "features":
		w.checkFeaturesField(node, fieldObject, tag, branchNames)

		return nil
	case "dash args", "raw args":
		w.checkTrailingArgsField(node, fieldObject, tag, role)

		return nil
	case "flag":
		w.checkFlagField(node, fieldObject, tag, branchNames, branchShorts, branchGroups, census)

		return nil
	case "positional argument":
		w.checkArgField(node, fieldObject, tag)

		return nil
	default:
		return nil
	}
}

// checkSingleMemberGroups reports declared groups with a single member,
// mirroring the runtime census. A one-member oneof on a Counter stays legal:
// it is the tag-declarative way to require at least one occurrence. A command
// with any field-level schema error never reaches the runtime census, so its
// group diagnostics are suppressed. Descendant errors do not suppress an
// ancestor's census: the analyzer reports every genuine declaration error,
// while the runtime stops at the first error anywhere in the tree.
func (w *walker) checkSingleMemberGroups(node *commandNode, census *groupCensus) {
	if node.rejected {
		return
	}

	for _, group := range census.SingleMemberGroups() {
		w.reportFieldError(node, group.Attribution, spec.SingleMemberGroupError(group.Kind, group.Group, group.FlagName, group.Suggestion))
	}
}

// checkTrailingArgsField validates a DashArgs/RawArgs field and mirrors the
// duplicate-container, bootstrap-tag, and predictor-tag guards in the runtime
// schema builder's field order.
func (w *walker) checkTrailingArgsField(node *commandNode, fieldObject types.Object, tag reflect.StructTag, role string) {
	if w.validateNodeFieldTags(node, fieldObject, tag, role, nil) {
		w.checkDuplicateTrailingCollector(node, fieldObject, role)
		w.checkBootstrapField(node, fieldObject, tag, nil)
		w.reportFieldError(node, fieldObject, spec.ValidatePredictorTag(tag, false, w.options.registeredNames, !w.options.registeredNamesAmbiguous))
	}
}

// checkDuplicateTrailingCollector mirrors the runtime's one-collector-per-kind
// guard: a second RawArgs or DashArgs field on one command struct is a schema
// error naming the first declaration.
func (w *walker) checkDuplicateTrailingCollector(node *commandNode, fieldObject types.Object, role string) {
	if role == "dash args" {
		if node.dashArgsField == nil {
			node.dashArgsField = fieldObject

			return
		}

		w.reportFieldErrorAt(node, fieldObject, node.dashArgsField.Pos(), spec.ContainerAlreadyDeclaredError("DashArgs", node.dashArgsField.Name()))

		return
	}

	if node.rawArgsField == nil {
		node.rawArgsField = fieldObject

		return
	}

	w.reportFieldErrorAt(node, fieldObject, node.rawArgsField.Pos(), spec.ContainerAlreadyDeclaredError("RawArgs", node.rawArgsField.Name()))
}

// checkBranchGrammar mirrors the runtime branch/leaf invariant: a command may
// declare positional arguments or user subcommands, never both. Built-in help,
// version, and completion commands are not branching.
func (w *walker) checkBranchGrammar(node *commandNode) {
	if node.rejected {
		return
	}

	grammar := spec.BranchGrammar{}

	var subcommandField types.Object

	for fieldObject := range node.structType.Fields() {
		if !fieldObject.Exported() {
			continue
		}

		role, known := congaWrapperRoles[w.congaWrapperName(fieldObject.Type())]
		if !known {
			continue
		}

		switch role {
		case "subcommand":
			if grammar.SubcommandField == "" {
				grammar.SubcommandField = fieldObject.Name()
				subcommandField = fieldObject
			}
		case "positional argument":
			if grammar.PositionalField == "" {
				grammar.PositionalField = fieldObject.Name()
			}
		}
	}

	if subcommandField == nil {
		return
	}

	w.reportFieldError(node, subcommandField, spec.ValidateBranchGrammar(grammar))
}

// checkTrailingGrammar mirrors the runtime RawArgs boundary invariant: a raw
// collector cannot coexist with command branches, and its positional prefix
// must contain only required scalar arguments.
func (w *walker) checkTrailingGrammar(node *commandNode) {
	if node.rejected {
		return
	}

	grammar := spec.TrailingGrammar{}

	var rawField types.Object

	for index := range node.structType.NumFields() {
		fieldObject := node.structType.Field(index)
		if !fieldObject.Exported() {
			continue
		}

		wrapperName := w.congaWrapperName(fieldObject.Type())

		role, known := congaWrapperRoles[wrapperName]
		if !known {
			continue
		}

		tag := reflect.StructTag(node.structType.Tag(index))

		switch role {
		case "raw args":
			grammar.HasRawArgs = true
			rawField = fieldObject
		case "subcommand", "help command", "version command", "completion command":
			if grammar.CommandField == "" {
				grammar.CommandField = fieldObject.Name()
			}
		case "positional argument":
			innerType := types.Unalias(w.containerInnerType(fieldObject.Type()))
			collection := staticIsCollection(innerType)

			_, isSlice := innerType.Underlying().(*types.Slice)
			_, isMap := innerType.Underlying().(*types.Map)
			isSlice = isSlice && collection
			isMap = isMap && collection

			grammar.Args = append(grammar.Args, spec.TrailingArgGrammar{
				Name:     spec.DefaultArgName(fieldObject.Name(), tag),
				Required: wrapperName == "RequiredArg",
				IsSlice:  isSlice,
				IsMap:    isMap,
			})
		}
	}

	if rawField == nil {
		return
	}

	w.reportFieldError(node, rawField, spec.ValidateTrailingGrammar(grammar))
}

// congaWrapperName returns the name of the conga container wrapper type
// referenced by a field type, or "" when the field is not a conga container.
// A pointer-to-container field is not a container: the runtime classifies the
// field address (a pointer to the pointer), whose method set is empty. Wrapper
// structs declare their marker methods on pointer receivers, so a value-typed
// field is classified through the runtime's addressable interface assertion.
// Type aliases resolve to the wrapper they name, and a type that embeds a
// wrapper is classified through Go's promoted marker method.
func (w *walker) congaWrapperName(fieldType types.Type) string {
	containerType := types.Unalias(fieldType)
	if _, isPointer := containerType.(*types.Pointer); isPointer {
		return ""
	}

	if name := congaNamedWrapperName(containerType); name != "" {
		return name
	}

	methodObject, _, _ := types.LookupFieldOrMethod(containerType, true, w.conga.packageObject, "containerKind")

	method, ok := methodObject.(*types.Func)
	if !ok {
		return ""
	}

	signature, ok := method.Type().(*types.Signature)
	if !ok || signature.Recv() == nil {
		return ""
	}

	receiver := types.Unalias(signature.Recv().Type())
	if pointer, ok := receiver.(*types.Pointer); ok {
		receiver = types.Unalias(pointer.Elem())
	}

	return congaNamedWrapperName(receiver)
}

// buildChildNode resolves the command struct referenced by a Command[T]
// field into a child command node.
func (w *walker) buildChildNode(node *commandNode, fieldObject types.Object, tag reflect.StructTag) *commandNode {
	named, ok := w.containerInnerType(fieldObject.Type()).(*types.Named)
	if !ok || named.TypeArgs().Len() > 0 {
		return nil
	}

	structType, ok := named.Underlying().(*types.Struct)
	if !ok {
		return nil
	}

	localEnvPrefix := tag.Get("envprefix")

	childNode := &commandNode{
		named:           named,
		structType:      structType,
		inPackage:       w.isCurrentPackage(named.Obj()),
		reportPos:       w.fieldReportPos(node, fieldObject),
		hasBootstrapper: node.hasBootstrapper || w.implements(types.NewPointer(named), w.conga.bootstrapper),
	}

	if localEnvPrefix != "" {
		childNode.envPrefix = normalizedEnvPrefix(localEnvPrefix)
		childNode.envPrefixKnown = true
	} else {
		childNode.envPrefix = node.envPrefix
		childNode.envPrefixKnown = node.envPrefixKnown
	}

	return childNode
}

func (w *walker) implements(target types.Type, interfaceType *types.Interface) bool {
	return interfaceType != nil && types.Implements(target, interfaceType)
}

func (w *walker) isCurrentPackage(object types.Object) bool {
	return object.Pkg() != nil && object.Pkg() == w.pass.Pkg
}

// report emits a diagnostic once per position and message.
func (w *walker) report(position token.Pos, message string) {
	w.reportDiagnostic(analysis.Diagnostic{Pos: position, Message: message})
}

// reportError emits err as a diagnostic. A schema error's message becomes the
// diagnostic message, and its note and hint follow as related entries at the
// same position, which drivers print as their own "note:" and "hint:" lines.
func (w *walker) reportError(position token.Pos, err error) {
	w.reportErrorAt(position, token.NoPos, err)
}

// reportErrorAt emits err as reportError does, with the note at notePos: an
// "already declared by" note points at the earlier declaration. The hint stays
// at position. token.NoPos, or a notePos the pass's file set cannot resolve,
// puts the note at position.
func (w *walker) reportErrorAt(position, notePos token.Pos, err error) {
	if !notePos.IsValid() || w.pass.Fset.File(notePos) == nil {
		notePos = position
	}

	schemaErr, ok := errors.AsType[*spec.SchemaError](err)
	if !ok {
		w.report(position, err.Error())

		return
	}

	diagnostic := analysis.Diagnostic{Pos: position, Message: schemaErr.Message()}

	if note := schemaErr.Note(); note != "" {
		diagnostic.Related = append(diagnostic.Related, analysis.RelatedInformation{Pos: notePos, Message: "note: " + note})
	}

	if hint := schemaErr.Hint(); hint != "" {
		diagnostic.Related = append(diagnostic.Related, analysis.RelatedInformation{Pos: position, Message: "hint: " + hint})
	}

	w.reportDiagnostic(diagnostic)
}

// reportDiagnostic emits diagnostic once per position and message.
func (w *walker) reportDiagnostic(diagnostic analysis.Diagnostic) {
	key := fmt.Sprintf("%d|%s", diagnostic.Pos, diagnostic.Message)
	if w.reported[key] {
		return
	}

	w.reported[key] = true

	w.pass.Report(diagnostic)
}

func (w *walker) reportFieldError(node *commandNode, fieldObject types.Object, err error) {
	w.reportFieldErrorAt(node, fieldObject, token.NoPos, err)
}

// reportFieldErrorAt reports err for a field of node as reportFieldError does,
// with the note at notePos (see reportErrorAt).
func (w *walker) reportFieldErrorAt(node *commandNode, fieldObject types.Object, notePos token.Pos, err error) {
	if err == nil {
		return
	}

	node.rejected = true

	position := w.fieldReportPos(node, fieldObject)

	w.reportErrorAt(position, notePos, spec.WithOwner(err, node.named.Obj().Name(), fieldObject.Name()))
}

// fieldReportPos resolves the diagnostic position for a field of the command
// struct: the field declaration when it lives in the analyzed package, the
// referencing subcommand field (or the conga.New anchor) otherwise.
func (w *walker) fieldReportPos(node *commandNode, fieldObject types.Object) token.Pos {
	if node.inPackage && w.isCurrentPackage(fieldObject) {
		return fieldObject.Pos()
	}

	return node.reportPos
}

// envBinding is one environment variable bound by a feature or a flag, with
// the owner description the feature collision diagnostic names. Flag
// bindings also locate the declaring field and mark config-file flags, and
// every binding carries configCollision, which builds the config env
// collision error naming it.
type envBinding struct {
	envVar          string
	owner           string
	node            *commandNode
	fieldObject     types.Object
	configFile      bool
	configCollision func(envVar string, configSide string) error
}

// configFileEnv is the root ConfigFile flag's environment surface: its flag
// name and resolved variables. known is false when the variables derive from
// an undetermined env prefix.
type configFileEnv struct {
	flagName string
	envVars  []string
	known    bool
}

// congaNamedWrapperName returns the classified wrapper name of a named conga
// type, or "" for any other type.
func congaNamedWrapperName(containerType types.Type) string {
	named, ok := containerType.(*types.Named)
	if !ok {
		return ""
	}

	object := named.Obj()
	if object.Pkg() == nil || object.Pkg().Path() != congaPackagePath {
		return ""
	}

	if _, classified := congaWrapperRoles[object.Name()]; !classified {
		return ""
	}

	return object.Name()
}

// normalizedEnvPrefix mirrors the runtime schema builder's trailing-underscore
// normalization of environment prefixes.
func normalizedEnvPrefix(prefix string) string {
	if prefix == "" || strings.HasSuffix(prefix, "_") {
		return prefix
	}

	return prefix + "_"
}

// resolveCongaTypes resolves the runtime conga package objects the analyzer
// asserts against. The conga package is always a direct import of an anchored
// package, so its exported scope is complete under both source and export-data
// dependency loading; transitive dependencies cannot be relied on. Failure
// here signals a version skew between the analyzer and the compiled conga
// package and must surface as an analyzer error rather than a silent pass.
func resolveCongaTypes(congaPackage *types.Package) (*congaTypes, error) {
	resolved := &congaTypes{packageObject: congaPackage}

	interfaces := []struct {
		name   string
		target **types.Interface
	}{
		{name: "Runner", target: &resolved.runner},
		{name: "Bootstrapper", target: &resolved.bootstrapper},
		{name: "Validator", target: &resolved.validator},
		{name: "PreRunner", target: &resolved.preRunner},
		{name: "PostRunner", target: &resolved.postRunner},
		{name: "Finalizer", target: &resolved.finalizer},
	}

	for _, entry := range interfaces {
		iface := lookupInterface(congaPackage, entry.name)
		if iface == nil {
			return nil, fmt.Errorf("%w: conga.%s missing from package %q", errUnresolvable, entry.name, congaPackage.Path())
		}

		*entry.target = iface
	}

	for wrapperName := range congaWrapperRoles {
		if congaPackage.Scope().Lookup(wrapperName) == nil {
			return nil, fmt.Errorf("%w: conga.%s missing from package %q", errUnresolvable, wrapperName, congaPackage.Path())
		}
	}

	return resolved, nil
}

func lookupInterface(packageObject *types.Package, name string) *types.Interface {
	object := packageObject.Scope().Lookup(name)
	if object == nil {
		return nil
	}

	interfaceType, ok := object.Type().Underlying().(*types.Interface)
	if !ok {
		return nil
	}

	return interfaceType
}
