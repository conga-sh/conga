package analyzer

import (
	"cmp"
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
	packageObject   *types.Package
	runner          *types.Interface
	bootstrapper    *types.Interface
	validator       *types.Interface
	preRunner       *types.Interface
	postRunner      *types.Interface
	finalizer       *types.Interface
	tagSpecProvider *types.Interface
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
// attributed to the declaring commandField.
type groupCensus = spec.GroupCensus[*commandField]

// commandField is one field of a command struct, or of a struct it embeds by
// value. The entry identifies the field, because a struct embedded twice
// yields one object under two selector paths.
type commandField struct {
	object *types.Var
	tag    reflect.StructTag
	// path is the selector path from the command struct.
	path string
	// embed is the outermost embedding field, nil for a direct field.
	embed *types.Var
	// walked marks an embedded struct whose own fields follow it in the list.
	walked bool
}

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
	featuresField   *commandField
	featureFlagName string
	// rawArgsField and dashArgsField are the first declared trailing-argument
	// collector of each kind; the runtime allows exactly one of each and
	// rejects a second one, naming the first declaration in the
	// duplicate-container diagnostic, whose note points at it.
	rawArgsField  *commandField
	dashArgsField *commandField
	// configFileField is the first ConfigFile container and implicitField the
	// first implicit command; the runtime rejects a second one of each,
	// naming the first.
	configFileField *commandField
	implicitField   *commandField
	// versionJSONFields records the VersionCommand fields declared on this
	// command. Their synthesized --json flag is checked against the completed
	// ancestor shadow map after the field loop, so declaration order does not
	// decide whether the collision is found.
	versionJSONFields []*commandField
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
	configFileMulti    *bool
	configFileFlagName string
	configFileField    *commandField
	configFileNode     *commandNode
	// featureEnvBindings records the environment variables the root Features
	// container binds (the combined map variable and per-feature fields)
	// with owner descriptions, for the env collision check. The state is
	// reset per walked root.
	featureEnvBindings []envBinding
	// flagEnvBindings records every flag's environment variable bindings in
	// declaration order across the walked tree. Feature-vs-flag collisions
	// iterate it in flag order, mirroring the runtime walk.
	flagEnvBindings []envBinding
	// featureEnvNode and featureEnvField locate the Features container field
	// for collision diagnostics.
	featureEnvNode  *commandNode
	featureEnvField *commandField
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
	w.configFileField = nil
	w.configFileNode = nil
	w.featureEnvBindings = nil
	w.featureEnvNode = nil
	w.featureEnvField = nil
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
	census := spec.NewGroupCensus[*commandField]()

	subcommandCount := 0

	var childNodes []*commandNode

	fields := w.commandFields(node.structType)

	for _, field := range fields {
		// A Command[T] field makes the command a branch whether or not the
		// analyzer can follow T: an anonymous or generic command struct isn't
		// walked, but its parent must not be treated as a leaf.
		if !field.walked && w.isSubcommandField(field) {
			subcommandCount++
		}

		if childNode := w.checkField(node, field, branchNames, branchShorts, branchGroups, census); childNode != nil {
			childNodes = append(childNodes, childNode)
		}
	}

	w.checkVersionJSONShadows(node, branchNames)
	w.checkSingleMemberGroups(node, census)
	w.checkLifecycleReceivers(node)
	w.checkRunner(node, subcommandCount)
	w.checkBranchGrammar(node, fields)
	w.checkTrailingGrammar(node, fields)

	for _, childNode := range childNodes {
		w.walkCommand(childNode, branchNames, branchShorts)
	}
}

// commandFields lists the fields of a command or feature struct in declaration
// order, each embedded struct the runtime walks followed by its fields.
func (w *walker) commandFields(structType *types.Struct) []*commandField {
	var fields []*commandField

	var visit func(current *types.Struct, prefix string, embed *types.Var)

	visit = func(current *types.Struct, prefix string, embed *types.Var) {
		for index := range current.NumFields() {
			object := current.Field(index)
			field := &commandField{
				object: object,
				tag:    reflect.StructTag(current.Tag(index)),
				path:   prefix + object.Name(),
				embed:  embed,
			}
			fields = append(fields, field)

			embedded, ok := w.walkedEmbed(object)
			if !ok {
				continue
			}

			field.walked = true

			visit(embedded, field.path+".", cmp.Or(embed, object))
		}
	}

	visit(structType, "", nil)

	return fields
}

// walkedEmbed returns the struct type of a field whose fields the runtime
// processes as fields of the command or feature struct that embeds it. That is
// every struct embedded by value, unless it is a CONGA container itself, or is
// exported and binds as a container.
func (w *walker) walkedEmbed(object *types.Var) (*types.Struct, bool) {
	if !object.Embedded() {
		return nil, false
	}

	structType, ok := object.Type().Underlying().(*types.Struct)
	if !ok || congaNamedWrapperName(types.Unalias(object.Type())) != "" {
		return nil, false
	}

	if object.Exported() && w.congaWrapperName(object.Type()) != "" {
		return nil, false
	}

	return structType, true
}

// holdsContainer reports whether targetType holds a container by value, at any
// depth of embedded and named structs, unexported fields included.
func (w *walker) holdsContainer(targetType types.Type) bool {
	return countContainers(targetType) > 0
}

// unboundContainersError mirrors the runtime rejection of a field, not walked
// as an embedded struct, that declares containers CONGA cannot bind.
func (w *walker) unboundContainersError(field *commandField) error {
	fieldType := types.Unalias(field.object.Type())

	if pointer, ok := fieldType.(*types.Pointer); ok {
		pointee := types.Unalias(pointer.Elem())

		if field.object.Exported() && w.congaWrapperName(pointee) != "" {
			return spec.PointerContainerError()
		}

		if _, isStruct := pointee.Underlying().(*types.Struct); isStruct && field.object.Embedded() && w.holdsContainer(pointee) {
			return spec.EmbeddedPointerContainersError()
		}

		return nil
	}

	if w.congaWrapperName(fieldType) != "" {
		if !field.object.Exported() {
			return spec.UnexportedContainerError()
		}

		return nil
	}

	if w.holdsContainer(fieldType) {
		return spec.NamedStructContainersError()
	}

	return nil
}

// isSubcommandField reports whether field is an exported user Command[T] field.
func (w *walker) isSubcommandField(field *commandField) bool {
	return field.object.Exported() && congaWrapperRoles[w.congaWrapperName(field.object.Type())] == "subcommand"
}

// checkField validates the tags of a single field and returns the child
// command node for user subcommand fields. Flag fields are folded into the
// shadow maps.
func (w *walker) checkField(node *commandNode, field *commandField, branchNames map[string]shadowOwner, branchShorts map[rune]shadowOwner, branchGroups map[groupPair]string, census *groupCensus) *commandNode {
	tag := field.tag

	if !w.bindable(node, field) {
		return nil
	}

	role, known := congaWrapperRoles[w.congaWrapperName(field.object.Type())]
	if field.walked || !known {
		w.checkPlainField(node, field)

		return nil
	}

	switch role {
	case "subcommand":
		return w.checkSubcommandField(node, field, tag)
	case "help command":
		w.checkBuiltinCommandField(node, field, tag, role)

		return nil
	case "version command":
		if w.checkBuiltinCommandField(node, field, tag, role) {
			node.versionJSONFields = append(node.versionJSONFields, field)
		}

		return nil
	case "completion command":
		w.checkCompletionCommandField(node, field, tag)

		return nil
	case "config file flag":
		w.checkConfigFileField(node, field, tag, branchNames, branchShorts)

		return nil
	case "features":
		w.checkFeaturesField(node, field, tag, branchNames)

		return nil
	case "dash args", "raw args":
		w.checkTrailingArgsField(node, field, tag, role)

		return nil
	case "flag":
		w.checkFlagField(node, field, tag, branchNames, branchShorts, branchGroups, census)

		return nil
	case "positional argument":
		w.checkArgField(node, field, tag)

		return nil
	default:
		return nil
	}
}

// bindable reports whether a field goes on to the role checks. A walked
// embedded struct always does. For any other field it reports unbound
// containers and checks the tags of the command struct's own blank fields.
func (w *walker) bindable(node *commandNode, field *commandField) bool {
	if field.walked {
		return true
	}

	if err := w.unboundContainersError(field); err != nil {
		w.reportFieldError(node, field, err)

		return false
	}

	if !field.object.Exported() {
		// Only the command struct's own blank fields are checked.
		if field.object.Name() == "_" && field.embed == nil {
			w.validateNodeFieldTags(node, field, field.tag, "blank field", nil)
		}

		return false
	}

	return true
}

// checkPlainField checks the tags of a walked embedded struct field or of a
// field that is not a CONGA container.
func (w *walker) checkPlainField(node *commandNode, field *commandField) {
	// A plain field inside an embedded struct gets no tag check, while the
	// embedded struct's own tags are checked.
	if field.walked || field.embed == nil {
		allowedKeys := spec.FieldTagKeys(w.congaFieldTagSpecs(field.object.Type()))
		tagErr := spec.ValidateNonContainerFieldTags(field.tag, allowedKeys, w.options.validationOptionsFor(node))
		w.reportFieldError(node, field, tagErr)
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
func (w *walker) checkTrailingArgsField(node *commandNode, field *commandField, tag reflect.StructTag, role string) {
	if w.validateNodeFieldTags(node, field, tag, role, nil) {
		w.checkDuplicateTrailingCollector(node, field, role)
		w.checkBootstrapField(node, field, tag, nil)
		w.reportFieldError(node, field, spec.ValidatePredictorTag(tag, false, w.options.registeredNames, !w.options.registeredNamesAmbiguous))
	}
}

// checkDuplicateTrailingCollector mirrors the runtime's one-collector-per-kind
// guard: a second RawArgs or DashArgs field on one command struct is a schema
// error naming the first declaration.
func (w *walker) checkDuplicateTrailingCollector(node *commandNode, field *commandField, role string) {
	if role == "dash args" {
		if node.dashArgsField == nil {
			node.dashArgsField = field

			return
		}

		w.reportFieldErrorAt(node, field, node.dashArgsField, spec.ContainerAlreadyDeclaredError("DashArgs", node.dashArgsField.path))

		return
	}

	if node.rawArgsField == nil {
		node.rawArgsField = field

		return
	}

	w.reportFieldErrorAt(node, field, node.rawArgsField, spec.ContainerAlreadyDeclaredError("RawArgs", node.rawArgsField.path))
}

// checkBranchGrammar mirrors the runtime branch/leaf invariant: a command may
// declare positional arguments or user subcommands, never both. Built-in help,
// version, and completion commands are not branching.
func (w *walker) checkBranchGrammar(node *commandNode, fields []*commandField) {
	if node.rejected {
		return
	}

	grammar := spec.BranchGrammar{}

	var subcommandField *commandField

	for _, field := range fields {
		if field.walked || !field.object.Exported() {
			continue
		}

		role, known := congaWrapperRoles[w.congaWrapperName(field.object.Type())]
		if !known {
			continue
		}

		switch role {
		case "subcommand":
			if grammar.SubcommandField == "" {
				grammar.SubcommandField = field.path
				subcommandField = field
			}
		case "positional argument":
			if grammar.PositionalField == "" {
				grammar.PositionalField = field.path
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
func (w *walker) checkTrailingGrammar(node *commandNode, fields []*commandField) {
	if node.rejected {
		return
	}

	grammar := spec.TrailingGrammar{}

	var rawField *commandField

	for _, field := range fields {
		if field.walked || !field.object.Exported() {
			continue
		}

		wrapperName := w.congaWrapperName(field.object.Type())

		role, known := congaWrapperRoles[wrapperName]
		if !known {
			continue
		}

		switch role {
		case "raw args":
			grammar.HasRawArgs = true
			rawField = field
		case "subcommand", "help command", "version command", "completion command":
			if grammar.CommandField == "" {
				grammar.CommandField = field.path
			}
		case "positional argument":
			innerType := types.Unalias(w.containerInnerType(field.object.Type()))
			collection := staticIsCollection(innerType)

			_, isSlice := innerType.Underlying().(*types.Slice)
			_, isMap := innerType.Underlying().(*types.Map)
			isSlice = isSlice && collection
			isMap = isMap && collection

			grammar.Args = append(grammar.Args, spec.TrailingArgGrammar{
				Name:     spec.DefaultArgName(field.object.Name(), field.tag),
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
// Type aliases resolve to the wrapper they name. A type that embeds a wrapper is
// classified through Go's promoted marker method when it holds exactly one
// container and the promotion crosses no embedded pointer. Such a promotion
// comes from a container reached through embedded fields only, so when the count
// is one, that container is the only one the type holds.
func (w *walker) congaWrapperName(fieldType types.Type) string {
	containerType := types.Unalias(fieldType)
	if _, isPointer := containerType.(*types.Pointer); isPointer {
		return ""
	}

	if name := congaNamedWrapperName(containerType); name != "" {
		return name
	}

	methodObject, path, _ := types.LookupFieldOrMethod(containerType, true, w.conga.packageObject, "containerKind")

	method, ok := methodObject.(*types.Func)
	if !ok {
		return ""
	}

	signature, ok := method.Type().(*types.Signature)
	if !ok || signature.Recv() == nil {
		return ""
	}

	if countContainers(containerType) != 1 || crossesPointer(containerType, path) {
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
func (w *walker) buildChildNode(node *commandNode, field *commandField, tag reflect.StructTag) *commandNode {
	named, ok := w.containerInnerType(field.object.Type()).(*types.Named)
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
		reportPos:       w.fieldReportPos(node, field),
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

func (w *walker) reportFieldError(node *commandNode, field *commandField, err error) {
	w.reportFieldErrorAt(node, field, nil, err)
}

// reportFieldErrorAt reports err for a field of node as reportFieldError does.
// A non-nil earlier is the declaration on node that field conflicts with, where
// the note points (see conflictPositions).
func (w *walker) reportFieldErrorAt(node *commandNode, field, earlier *commandField, err error) {
	if err == nil {
		return
	}

	node.rejected = true

	position, notePos := w.fieldReportPos(node, field), token.NoPos
	if earlier != nil {
		position, notePos = w.conflictPositions(node, field, node, earlier)
	}

	w.reportErrorAt(position, notePos, spec.WithOwner(err, node.named.Obj().Name(), field.path))
}

// conflictPositions returns two positions for a conflict between two fields.
// The diagnostic goes at the later field and its note at the earlier one.
// When both resolve to one position, as for a struct embedded twice, an
// embedded side uses its embedding field instead, unless that leaves them
// equal too.
func (w *walker) conflictPositions(node *commandNode, field *commandField, earlierNode *commandNode, earlier *commandField) (token.Pos, token.Pos) {
	position, notePos := w.fieldReportPos(node, field), w.declarationPos(earlier)
	if position != notePos {
		return position, notePos
	}

	embedPosition, embedNotePos := position, notePos
	if field.embed != nil {
		embedPosition = w.fieldReportPos(node, &commandField{object: field.embed})
	}

	if earlier.embed != nil {
		embedNotePos = w.fieldReportPos(earlierNode, &commandField{object: earlier.embed})
	}

	if embedPosition != embedNotePos {
		return embedPosition, embedNotePos
	}

	return position, notePos
}

// declarationPos returns the position of the field's declaration, or of its
// outermost embedding field when only that one is declared in the analyzed
// package.
func (w *walker) declarationPos(field *commandField) token.Pos {
	if field.embed != nil && !w.isCurrentPackage(field.object) && w.isCurrentPackage(field.embed) {
		return field.embed.Pos()
	}

	return field.object.Pos()
}

// fieldReportPos resolves the diagnostic position for a field of the command
// struct. It is the field's declarationPos when that lies in the analyzed
// package, and the referencing subcommand field (or the conga.New anchor)
// otherwise.
func (w *walker) fieldReportPos(node *commandNode, field *commandField) token.Pos {
	position := w.declarationPos(field)
	declaredHere := w.isCurrentPackage(field.object) || field.embed != nil && w.isCurrentPackage(field.embed)

	if node.inPackage && declaredHere {
		return position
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
	field           *commandField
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

// countContainers counts the containers targetType holds by value, as the
// runtime schema builder does. It follows no pointer and does not enter a CONGA
// container.
func countContainers(targetType types.Type) int {
	targetType = types.Unalias(targetType)
	if congaNamedWrapperName(targetType) != "" {
		return 1
	}

	structType, ok := targetType.Underlying().(*types.Struct)
	if !ok {
		return 0
	}

	count := 0

	for field := range structType.Fields() {
		count += countContainers(field.Type())
	}

	return count
}

// crossesPointer reports whether the embedded field path of a promoted method,
// as types.LookupFieldOrMethod returns it, goes through an embedded pointer.
func crossesPointer(targetType types.Type, path []int) bool {
	current := targetType

	for _, index := range path[:len(path)-1] {
		structType, ok := current.Underlying().(*types.Struct)
		if !ok {
			return false
		}

		current = types.Unalias(structType.Field(index).Type())
		if _, isPointer := current.(*types.Pointer); isPointer {
			return true
		}
	}

	return false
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
		{name: "TagSpecProvider", target: &resolved.tagSpecProvider},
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
