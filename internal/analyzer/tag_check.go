package analyzer

import (
	"cmp"
	"go/token"
	"go/types"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/casing"
	"github.com/conga-sh/conga/internal/spec"
)

// congaBuiltinTaggedTypes maps the conga package's built-in tagged domain
// types to their live TagSpecProvider implementations. conga's own types use
// the compiled-in methods because those include Validate; other types are
// read from source by tagSpecsAnalyzer.
//
//nolint:gochecknoglobals // static dispatch table from analyzed type names to the real conga built-in implementations
var congaBuiltinTaggedTypes = map[string]spec.TagSpecProvider{
	"File":        new(conga.File),
	"FileContent": new(conga.FileContent),
	"Dir":         new(conga.Dir),
	"ByteSize":    new(conga.ByteSize),
}

// stagedFeatureField holds a validated feature field so the all-or-nothing
// stage guard can report the first stage-less field after the whole struct is
// inspected.
type stagedFeatureField struct {
	obj   *commandField
	name  string
	stage string
}

// validateNodeFieldTags runs the shared tag-validation facade for a field of
// the command node and reports whether role-specific checks should proceed.
// tagSpecs are the field's domain-type tag registrations; their keys join the
// strict tag-key candidates.
func (w *walker) validateNodeFieldTags(node *commandNode, field *commandField, tag reflect.StructTag, role string, tagSpecs []spec.TagSpec) bool {
	roleKnown, err := fieldTagsError(tag, role, tagSpecs, w.options.validationOptionsFor(node))
	if !roleKnown {
		return false
	}

	w.reportFieldError(node, field, err)

	return err == nil
}

// congaFieldTagSpecs resolves the built-in field-tag specs for plain fields
// only; custom types on plain fields are left to the runtime.
func (w *walker) congaFieldTagSpecs(targetType types.Type) []spec.TagSpec {
	if targetType == nil {
		return nil
	}

	targetType = staticTagSpecElement(targetType)

	named, ok := targetType.(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != congaPackagePath {
		return nil
	}

	provider, ok := congaBuiltinTaggedTypes[named.Obj().Name()]
	if !ok {
		return nil
	}

	return provider.TagSpecs()
}

// checkSubcommandField validates a user subcommand field and returns the
// child command node to recurse into.
func (w *walker) checkSubcommandField(node *commandNode, field *commandField, tag reflect.StructTag) *commandNode {
	if !w.validateNodeFieldTags(node, field, tag, "subcommand", nil) {
		return nil
	}

	w.reportFieldError(node, field, summaryTagError(tag))
	w.checkFeatureExpression(node, field, tag)
	w.checkImplicitCommand(node, field, tag)

	return w.buildChildNode(node, field, tag)
}

// checkImplicitCommand mirrors the runtime one-implicit-command-per-command
// invariant. The strict-bool tag value is validated by the shared field tag
// validator before this check runs.
func (w *walker) checkImplicitCommand(node *commandNode, field *commandField, tag reflect.StructTag) {
	implicit, _, err := spec.ParseStrictBoolTag(tag, "implicit")
	if err != nil || !implicit {
		return
	}

	w.reportFieldError(node, field, spec.ValidateImplicitFeature(tag))

	if node.implicitField != nil {
		w.reportFieldErrorAt(node, field, node.implicitField, spec.ImplicitCommandAlreadyDeclaredError(node.implicitField.path))

		return
	}

	node.implicitField = field
}

// checkFeatureExpression mirrors the runtime feature-tag handling: a declared
// feature expression under an app that never calls EnableFeatures is rejected,
// and an enabled app validates the expression syntax. The runtime schema
// builder validates subcommand, flag, and config-file flag feature tags through
// the same shared validators, so the analyzer reports the identical diagnostic.
func (w *walker) checkFeatureExpression(node *commandNode, field *commandField, tag reflect.StructTag) {
	featureExpr := strings.TrimSpace(tag.Get("feature"))
	if featureExpr == "" {
		return
	}

	if w.featureState == optInDisabled {
		w.reportFieldError(node, field, spec.FeatureTagRequiresEnableError())

		return
	}

	w.reportFieldError(node, field, spec.ValidateFeatureExpression(featureExpr))
}

// checkBuiltinCommandField validates the shared tags of a built-in command
// field and reports whether the field is well-formed enough for the runtime to
// install the built-in command.
func (w *walker) checkBuiltinCommandField(node *commandNode, field *commandField, tag reflect.StructTag, role string) bool {
	if !w.validateNodeFieldTags(node, field, tag, role, nil) {
		return false
	}

	err := summaryTagError(tag)
	w.reportFieldError(node, field, err)

	return err == nil
}

// checkCompletionCommandField validates a built-in completion command field
// and mirrors the runtime opt-in guard: a declared CompletionCommand under an
// app that never calls EnableCompletion is rejected at schema build. Tag
// validation runs first (an invalid field short-circuits the guard, exactly
// like the runtime), and undecided per-anchor evidence leaves the diagnostic
// suppressed.
func (w *walker) checkCompletionCommandField(node *commandNode, field *commandField, tag reflect.StructTag) {
	if !w.validateNodeFieldTags(node, field, tag, "completion command", nil) {
		return
	}

	w.reportFieldError(node, field, summaryTagError(tag))

	if w.completionState == optInDisabled {
		w.reportFieldError(node, field, spec.CompletionRequiresEnableError())
	}
}

// checkConfigFileField validates a config file flag field and folds it into
// the ancestor shadow maps (runtime config file flags join cmd.Flags). The
// config-file tag vocabulary (multi) is engine-owned and shared through the
// spec facade, mirroring the runtime schema builder.
func (w *walker) checkConfigFileField(node *commandNode, field *commandField, tag reflect.StructTag, branchNames map[string]shadowOwner, branchShorts map[rune]shadowOwner) {
	tagSpecs := spec.ConfigFileFieldTagSpecs()

	// A declared root ConfigFile decides the reserved config variables alone,
	// so record it as undecided before validation: a rejected field then
	// suppresses the config env check instead of falling back to the decoder
	// rule. recordFlagEnvOwners fills in the resolved variables.
	if node.isRoot && w.rootConfigFile == nil {
		w.rootConfigFile = &configFileEnv{}
	}

	if !w.validateNodeFieldTags(node, field, tag, "config file flag", tagSpecs) {
		return
	}

	if node.configFileField != nil {
		w.reportFieldErrorAt(node, field, node.configFileField, spec.ContainerAlreadyDeclaredError("ConfigFile", node.configFileField.path))

		return
	}

	node.configFileField = field

	w.reportFieldError(node, field, spec.ValidateConfigFileConfigTag(tag))

	w.checkFeatureExpression(node, field, tag)

	fieldTags, err := spec.ParseFieldTags(tag, tagSpecs)
	w.reportFieldError(node, field, err)

	flagName := cmp.Or(tag.Get("name"), "config-file")
	w.trackRootConfigFileArity(node, field, fieldTags, flagName)

	w.checkAndCollectFlag(node, field, tag, flagName, false, branchNames, branchShorts)
	w.recordFlagEnvOwners(node, field, tag, flagName, true)
}

// checkFeaturesField validates a root feature-declaration field
// (conga.Features[T]): the container tag vocabulary and, for every exported
// field of T and of structs embedded in T by value, the per-feature tag
// vocabulary, the scalar kind, and the enum/default contract through the
// shared spec validators. Feature-name
// reference validation is left to schema build, which has the fully reflected
// declaration set. A CLI-exposed container registers its synthesized flag name
// in the branch shadow maps, and a second container on the root reports the
// duplicate-container error.
func (w *walker) checkFeaturesField(node *commandNode, field *commandField, tag reflect.StructTag, branchNames map[string]shadowOwner) {
	if !w.validateNodeFieldTags(node, field, tag, "features", nil) {
		return
	}

	if w.featureState == optInDisabled {
		w.reportFieldError(node, field, spec.FeaturesRequiresEnableError())

		return
	}

	if !node.isRoot {
		w.reportFieldError(node, field, spec.FeaturesMustBeOnRootError())

		return
	}

	if node.featuresField != nil {
		w.reportFieldErrorAt(node, field, node.featuresField, spec.FeaturesAlreadyDeclaredError(node.featureFlagName))

		return
	}

	innerType := w.containerInnerType(field.object.Type())

	structType, ok := innerType.Underlying().(*types.Struct)
	if !ok {
		w.reportFieldError(node, field, spec.FeaturesMustBeStructParameterError())

		return
	}

	// The runtime installs the synthesized flag only after every inner field
	// validates, so a failed container neither reserves the flag name against
	// descendants nor counts as the first declaration.
	valid, envDeclarer := w.checkFeatureFields(node, field, innerType, structType)
	if !valid {
		return
	}

	envConflict := w.checkFeatureEnvSurfaceConflicts(node, field, tag, envDeclarer)

	flagName := strings.TrimSpace(tag.Get("flag"))
	noCLI := flagName == "" || flagName == "-"

	if noCLI {
		flagName = casing.Kebab(field.object.Name())
	}

	node.featuresField = field
	node.featureFlagName = flagName

	if !noCLI {
		w.checkAndCollectSynthesizedFlag(node, field, flagName, branchNames)
	}

	if !envConflict {
		w.recordFeatureEnvBindings(node, field, tag, structType, flagName, noCLI)
	}
}

// checkFeatureFields validates every exported field of a feature struct, and
// of structs embedded in it by value, and reports whether the container is
// valid. It also returns the first valid field whose env tag declares a
// variable, so surface validation and the env binding pass need no additional
// scan for the declarer.
func (w *walker) checkFeatureFields(node *commandNode, field *commandField, innerType types.Type, structType *types.Struct) (bool, string) {
	// An anonymous feature struct is named by the path of its declaring
	// field, mirroring the runtime schema builder.
	innerStructName := node.named.Obj().Name() + "." + field.path
	if named, ok := types.Unalias(innerType).(*types.Named); ok {
		innerStructName = named.Obj().Name()
	}

	var (
		envDeclarer string
		valid       = true
	)

	// seen maps each feature name to the field that declared it first.
	seen := make(map[string]*commandField)

	var stagedFields []stagedFeatureField

	for _, inner := range w.commandFields(structType) {
		staged, ok := w.checkSingleFeatureField(node, innerStructName, inner, seen)
		if !ok {
			valid = false

			continue
		}

		if staged == nil {
			continue
		}

		if envDeclarer == "" && spec.FeatureFieldDeclaresEnv(inner.tag) {
			envDeclarer = inner.path
		}

		stagedFields = append(stagedFields, *staged)
	}

	if slices.ContainsFunc(stagedFields, func(entry stagedFeatureField) bool { return entry.stage != "" }) {
		for _, entry := range stagedFields {
			if entry.stage == "" {
				w.reportFieldError(node, entry.obj, spec.WithOwner(spec.FeatureStageAllOrNothingError(entry.name), innerStructName, entry.obj.path))

				valid = false

				break
			}
		}
	}

	return valid, envDeclarer
}

// checkSingleFeatureField validates one field inside a feature struct. It
// returns (nil, true) for fields that should be skipped without error (such as
// valid embedded structs and unexported fields).
func (w *walker) checkSingleFeatureField(node *commandNode, innerStructName string, inner *commandField, seen map[string]*commandField) (*stagedFeatureField, bool) {
	// Feature field errors name the feature struct and its field, mirroring
	// the runtime schema builder.
	// A feature struct's fields (direct or embedded) are not fields of the
	// command. Each keeps its own selector path and position.
	reportFeatureFieldError := func(featureField *commandField, err error) {
		w.reportFieldError(node, featureField, spec.WithOwner(err, innerStructName, featureField.path))
	}

	innerField := inner.object
	innerTag := inner.tag

	if inner.walked {
		_, tagErr := fieldTagsError(innerTag, "embedded struct", nil, w.options.validationOptionsFor(node))
		reportFeatureFieldError(inner, tagErr)

		return nil, tagErr == nil
	}

	if isEmbeddedStructPointer(innerField) {
		reportFeatureFieldError(inner, spec.EmbeddedPointerFeatureStructError())

		return nil, false
	}

	if !innerField.Exported() {
		return nil, true
	}

	_, tagErr := fieldTagsError(innerTag, "feature", nil, w.options.validationOptionsFor(node))
	reportFeatureFieldError(inner, tagErr)

	if tagErr != nil {
		return nil, false
	}

	feature, ok := featureField(innerField.Type(), w.pass.TypesSizes)
	if !ok {
		reportFeatureFieldError(inner, spec.FeatureFieldTypeError(types.TypeString(types.Unalias(innerField.Type()), shortPackageQualifier)))

		return nil, false
	}

	name, err := spec.FeatureFieldName(innerField.Name(), innerTag)
	reportFeatureFieldError(inner, err)

	if err != nil {
		return nil, false
	}

	if firstField, ok := seen[name]; ok {
		duplicateErr := spec.DuplicateFeatureError(name, firstField.path)
		ownedErr := spec.WithOwner(duplicateErr, innerStructName, inner.path)
		w.reportFieldErrorAt(node, inner, firstField, ownedErr)

		return nil, false
	}

	seen[name] = inner
	feature.Name = name

	if err := spec.ValidateFeatureFieldTags(feature, innerTag); err != nil {
		reportFeatureFieldError(inner, err)

		return nil, false
	}

	return &stagedFeatureField{
		obj:   inner,
		name:  name,
		stage: feature.Stage,
	}, true
}

// trackRootConfigFileArity records the root command's config-file flag arity
// (multi tag) and resolved flag name for the cascading guard. Nested commands
// can never declare config-file flags, so the first record wins.
func (w *walker) trackRootConfigFileArity(node *commandNode, field *commandField, fieldTags spec.FieldTags, flagName string) {
	if w.configFileMulti != nil {
		return
	}

	isMulti := fieldTags.Bool("multi")
	w.configFileMulti = &isMulti
	w.configFileFlagName = flagName

	if !isMulti {
		w.configFileField = field
		w.configFileNode = node
	}
}

// checkCascadingArity mirrors the runtime cascading guard: when the app
// enables ConfigCascading() and the root struct declares a config-file flag without
// multi:"true", the flag cannot report every merged file. Ambiguous builder
// evidence skips the check entirely, and packages anchoring more than one
// conga.New root skip it as well: builder-option evidence is aggregated
// package-wide, so it cannot be attributed to a specific root without
// risking a diagnostic on an innocent sibling; the analyzer may only miss
// diagnostics, never invent them. The runtime schema guard stays per-root
// and remains the source of truth for multi-root packages.
func (w *walker) checkCascadingArity() {
	if !w.singleAnchor {
		return
	}

	if !w.options.configCascading || w.options.configCascadingAmbiguous {
		return
	}

	if w.configFileMulti == nil || *w.configFileMulti {
		return
	}

	w.reportFieldError(w.configFileNode, w.configFileField, spec.CascadingRequiresMultiError(w.configFileFlagName))
}

// checkFlagField validates a flag field: the shared facade, the
// flag-specific value tags, the domain-type field tags, and the ancestor
// shadow contract.
func (w *walker) checkFlagField(node *commandNode, field *commandField, tag reflect.StructTag, branchNames map[string]shadowOwner, branchShorts map[rune]shadowOwner, branchGroups map[groupPair]string, census *groupCensus) {
	targetType := w.flagTargetType(field)
	isBool := isBasicKind(targetType, types.Bool)

	tagSpecs, ok := w.checkValueFieldTags(node, field, tag, "flag", targetType)
	if !ok {
		return
	}

	flagName := cmp.Or(tag.Get("name"), casing.Kebab(field.object.Name()))

	guardRejected := false

	if _, hasNegatable := tag.Lookup("negatable"); hasNegatable && !isBool {
		guardRejected = true

		w.reportFieldError(node, field, spec.NegatableFlagTypeError(types.TypeString(targetType, shortPackageQualifier)))
	}

	// The runtime parses the domain-type tags, then checks the tags against the
	// value type before any other flag guard, and stops at the first error.
	// A value-type rejection skips the remaining value checks but still
	// registers the flag, so other fields' shadowing and env checks hold.
	if w.valueTargetRejected(node, field, tag, targetType, tagSpecs) {
		w.checkAndCollectFlag(node, field, tag, flagName, isBool, branchNames, branchShorts)
		w.recordFlagEnvOwners(node, field, tag, flagName, false)

		return
	}

	wrapperName := w.congaWrapperName(field.object.Type())

	if wrapperName == "Counter" {
		if err := spec.ValidateCounterTags(tag); err != nil {
			guardRejected = true

			w.reportFieldError(node, field, err)
		}
	}

	if w.checkFlagValueGuards(node, field, tag, wrapperName) {
		guardRejected = true
	}

	// A flag that shares both an exclusive group and an and group with another
	// member can never be supplied: selecting it forces the other member, which
	// then violates the exclusive rule.
	if w.checkExclusiveAndOverlap(node, field, tag, flagName, wrapperName == "RequiredFlag", branchGroups) {
		guardRejected = true
	}

	// Flags the runtime rejects before the built-in short guard are never
	// checked for a collision, so skip them here as well.
	if !guardRejected {
		w.checkBuiltinShortConflict(node, field, tag, flagName)
	}

	// Census registration mirrors the declared membership rather than the
	// runtime append point; helper keeps the flag check within the complexity
	// budget.
	w.recordFlagGroups(census, field, tag, flagName, wrapperName)

	// Feature-tag syntax is validated before the required-flag guard, mirroring
	// the runtime parse order: an invalid expression reports its syntax error
	// instead of the required-flag rejection. When features are disabled, the
	// runtime rejects the tag before parsing it, so the enable guard wins.
	featureExpr := strings.TrimSpace(tag.Get("feature"))
	if featureExpr != "" {
		if w.featureState == optInDisabled {
			w.reportFieldError(node, field, spec.FeatureTagRequiresEnableError())
		} else {
			syntaxErr := spec.ValidateFeatureExpression(featureExpr)
			w.reportFieldError(node, field, syntaxErr)

			if syntaxErr == nil && wrapperName == "RequiredFlag" {
				w.reportFieldError(node, field, spec.FeatureOnRequiredFlagError())
			}
		}
	}

	predictorErr := spec.ValidatePredictorTag(tag, isBool, w.options.registeredNames, !w.options.registeredNamesAmbiguous)
	w.reportFieldError(node, field, predictorErr)
	w.checkBootstrapField(node, field, tag, targetType)
	w.checkValidationSpecs(node, field, tag, targetType, tagSpecs)

	w.checkAndCollectFlag(node, field, tag, flagName, isBool, branchNames, branchShorts)
	w.recordFlagEnvOwners(node, field, tag, flagName, false)
}

// recordFlagGroups records a flag's declared group memberships for the
// single-member census. A pair-level overlap still leaves both flags as
// declared members, so counting them avoids spurious single-member
// diagnostics. Any field-level guard failure on this command sets node.rejected
// and suppresses the census, mirroring the runtime's first-error abort.
func (w *walker) recordFlagGroups(census *groupCensus, field *commandField, tag reflect.StructTag, flagName, wrapperName string) {
	isCounter := wrapperName == "Counter"

	census.Add("oneof", tag.Get("oneof"), flagName, isCounter, field)
	census.Add("xor", tag.Get("xor"), flagName, isCounter, field)
	census.Add("and", tag.Get("and"), flagName, isCounter, field)
}

// checkFlagValueGuards reports the value-tag guards the runtime applies while
// building a flag and reports whether one rejected it. Required flags reject
// fallback, deprecation, and group tags; optional oneof members reject a
// default.
func (w *walker) checkFlagValueGuards(node *commandNode, field *commandField, tag reflect.StructTag, wrapperName string) bool {
	_, hasDefault := tag.Lookup("default")
	_, hasDeprecated := tag.Lookup("deprecated")
	_, hasXor := tag.Lookup("xor")
	_, hasOneOf := tag.Lookup("oneof")

	if wrapperName == "RequiredFlag" {
		switch {
		case hasDeprecated:
			w.reportFieldError(node, field, spec.DeprecatedOnRequiredFlagError())

			return true
		case hasDefault:
			w.reportFieldError(node, field, spec.DefaultOnRequiredFlagError())

			return true
		case hasXor:
			w.reportFieldError(node, field, spec.GroupTagOnRequiredFlagError("xor"))

			return true
		case hasOneOf:
			w.reportFieldError(node, field, spec.GroupTagOnRequiredFlagError("oneof"))

			return true
		}

		return false
	}

	if hasOneOf && hasDefault {
		w.reportFieldError(node, field, spec.DefaultOnOneOfFlagError())

		return true
	}

	return false
}

// checkExclusiveAndOverlap rejects a flag that shares both a oneof or xor group
// and an and group with another member: supplying either member forces the
// other, which then violates the exclusive rule. It reports whether an overlap
// was found, so the caller can skip the built-in short conflict check for a
// flag the runtime rejects before reaching it. The runtime returns the oneof
// overlap first; the analyzer reports every overlap so a second broken pair is
// not hidden behind the first. Both diagnostics are genuine, so this stays
// within the analyzer contract.
func (w *walker) checkExclusiveAndOverlap(node *commandNode, field *commandField, tag reflect.StructTag, flagName string, required bool, branchGroups map[groupPair]string) bool {
	if required {
		return false
	}

	andGroup := tag.Get("and")
	if andGroup == "" {
		return false
	}

	_, hasDefault := tag.Lookup("default")
	reported := false

	for _, exclusive := range []struct {
		kind string
		tag  string
	}{
		{kind: "oneof", tag: "oneof"},
		{kind: "xor", tag: "xor"},
	} {
		group := tag.Get(exclusive.tag)
		if group == "" {
			continue
		}

		// A default on a oneof member is rejected by the value guard above; the
		// runtime never reaches the overlap check for that flag. An xor member
		// may carry a default, so its pair is still checked.
		if exclusive.kind == "oneof" && hasDefault {
			continue
		}

		pair := groupPair{
			kind:      exclusive.kind,
			exclusive: group,
			and:       andGroup,
		}
		if firstFlag, ok := branchGroups[pair]; ok {
			switch exclusive.kind {
			case "oneof":
				w.reportFieldError(node, field, spec.OneOfAndOverlapError(group, andGroup, firstFlag, flagName))
			case "xor":
				w.reportFieldError(node, field, spec.XorAndOverlapError(group, andGroup, firstFlag, flagName))
			}

			reported = true

			continue
		}

		branchGroups[pair] = flagName
	}

	return reported
}

// checkBuiltinShortConflict rejects a user-declared short that claims the rune
// assigned to a built-in the command offers, mirroring the runtime schema
// guard: the built-in --help flag is injected on every command that offers
// help, --version is root-only, and a disabled built-in leaves its rune free.
// Ambiguous rune evidence suppresses the check instead of inventing it, and
// packages anchoring more than one conga.New root skip it entirely: the rune
// evidence is aggregated package-wide, so it cannot be attributed to a
// specific root without risking a diagnostic on an innocent sibling; the
// analyzer may only miss diagnostics, never invent them. The runtime schema
// guard stays per-root and remains the source of truth for multi-root packages.
func (w *walker) checkBuiltinShortConflict(node *commandNode, field *commandField, tag reflect.StructTag, flagName string) {
	if !w.singleAnchor {
		return
	}

	short := spec.ParseFlagShort(tag)
	if short == 0 {
		return
	}

	if !w.options.helpShortAmbiguous && w.options.helpShort != 0 && !w.options.disableHelp && short == w.options.helpShort {
		w.reportFieldError(node, field, spec.BuiltinShortConflictError("help", short, flagName))

		return
	}

	if !w.options.versionShortAmbiguous && w.options.versionShort != 0 && !w.options.disableVersion && node.isRoot && short == w.options.versionShort {
		w.reportFieldError(node, field, spec.BuiltinShortConflictError("version", short, flagName))
	}
}

// checkBuiltinShortPair mirrors the runtime root-level guard: assigning the
// same rune to both built-ins while both are offered leaves the second
// registration dropped while the help screen still advertises it. Like
// checkBuiltinShortConflict, package-wide rune evidence suppresses the check in
// packages anchoring more than one conga.New root rather than risking a
// diagnostic on an innocent sibling.
func (w *walker) checkBuiltinShortPair(node *commandNode) {
	if !w.singleAnchor || !node.isRoot {
		return
	}

	if w.options.helpShortAmbiguous || w.options.versionShortAmbiguous ||
		w.options.helpShort == 0 || w.options.helpShort != w.options.versionShort ||
		w.options.disableHelp || w.options.disableVersion {
		return
	}

	position := node.reportPos
	if node.inPackage {
		position = node.named.Obj().Pos()
	}

	w.reportError(position, spec.BuiltinShortPairError(w.options.helpShort))
}

// checkArgField validates a positional argument field.
func (w *walker) checkArgField(node *commandNode, field *commandField, tag reflect.StructTag) {
	targetType := w.containerInnerType(field.object.Type())

	tagSpecs, ok := w.checkValueFieldTags(node, field, tag, "positional argument", targetType)
	if !ok {
		return
	}

	if w.valueTargetRejected(node, field, tag, targetType, tagSpecs) {
		return
	}

	w.reportFieldError(node, field, spec.ValidatePredictorTag(tag, false, w.options.registeredNames, !w.options.registeredNamesAmbiguous))
	w.checkBootstrapField(node, field, tag, targetType)
	w.checkValidationSpecs(node, field, tag, targetType, tagSpecs)
}

// valueTargetRejected mirrors the start of the runtime flag and
// positional-argument processing: the domain-type tags are parsed, then, when
// they parse, the tags are checked against the value type
// (spec.ValidateValueTarget: map constraints, enum on path fields). It reports
// either error and returns true only for a value-type rejection, after which
// the caller skips the field's remaining value checks. A domain-tag error keeps
// the other checks running, as before the value-type check existed.
func (w *walker) valueTargetRejected(node *commandNode, field *commandField, tag reflect.StructTag, targetType types.Type, tagSpecs []spec.TagSpec) bool {
	if _, err := spec.ParseFieldTags(tag, tagSpecs); err != nil {
		w.reportFieldError(node, field, err)

		return false
	}

	if err := spec.ValidateValueTarget(tag, staticValueTarget(targetType)); err != nil {
		w.reportFieldError(node, field, err)

		return true
	}

	if err := staticPlainByteSliceError(targetType); err != nil {
		w.reportFieldError(node, field, err)

		return true
	}

	return false
}

// checkValidationSpecs mirrors the runtime parseValidationSpecs: range bounds
// against the element type, and non-negative len/items counts. The field's
// domain-type tags are parsed and threaded into bound validation so tag-aware
// types (conga.ByteSize) reject bounds that contradict their tags.
func (w *walker) checkValidationSpecs(node *commandNode, field *commandField, tag reflect.StructTag, targetType types.Type, tagSpecs []spec.TagSpec) {
	if rangeTag := tag.Get("range"); rangeTag != "" {
		rangeSpec, err := spec.ParseRangeSpec(rangeTag)
		w.reportFieldError(node, field, err)

		if err == nil {
			// The caller reports ParseFieldTags errors separately; bound
			// validation only needs the parsed tags, so a tag error skips it
			// rather than duplicating the diagnostic.
			fieldTags, err := spec.ParseFieldTags(tag, tagSpecs)
			if err == nil {
				w.reportFieldError(node, field, w.validateRangeBounds(rangeSpec, targetType, fieldTags))
			}
		}
	}

	for _, countTag := range []string{"len", "items"} {
		if countValue := tag.Get(countTag); countValue != "" {
			countSpec, err := spec.ParseRangeSpec(countValue)
			w.reportFieldError(node, field, err)

			if err == nil {
				w.reportFieldError(node, field, spec.ValidateCountRangeSpec(countSpec, countTag))
			}
		}
	}
}

// checkBootstrapField mirrors the runtime bootstrap-tag guards: a declared
// bootstrap tag requires the command or an ancestor command to implement
// conga.Bootstrapper, cannot carry a feature expression, and must target a
// scalar, slice-of-scalar, or map-of-scalar type.
func (w *walker) checkBootstrapField(node *commandNode, field *commandField, tag reflect.StructTag, targetType types.Type) {
	if !spec.BootstrapTagged(tag) {
		return
	}

	if !node.hasBootstrapper {
		w.reportFieldError(node, field, spec.BootstrapRequiresBootstrapperError())

		return
	}

	if strings.TrimSpace(tag.Get("feature")) != "" {
		w.reportFieldError(node, field, spec.BootstrapFeatureConflictError())

		return
	}

	if targetType != nil && staticBootstrapReadsWhileParsing(targetType) {
		w.reportFieldError(node, field, spec.BootstrapReadsWhileParsingError())

		return
	}

	if targetType != nil && !isStaticBootstrapType(targetType) {
		w.reportFieldError(node, field, spec.BootstrapFieldTypeError())
	}
}

// validateRangeBounds is the static port of the runtime validateRangeSpec:
// numeric element kinds get their bounds parsed, the duration type gets
// duration bounds, conga.ByteSize is parsed with the runtime grammar compiled
// into the analyzer, and other text-grammar types with an ordered projection
// are accepted without bound evaluation because their grammar is not statically
// executable. Element types without any range strategy are rejected, mirroring
// schema build.
func (w *walker) validateRangeBounds(rangeSpec *spec.Range, targetType types.Type, fieldTags spec.FieldTags) error {
	if rangeSpec == nil || targetType == nil {
		return nil
	}

	elementType := staticRangeElement(targetType)

	if named, ok := elementType.(*types.Named); ok {
		switch {
		case isCongaByteSize(named.Obj()):
			parse := parseByteSizeBound(fieldTags)

			if err := spec.ValidateTextBounds(rangeSpec, "byte size", func(raw string) error {
				_, err := parse(raw)

				return err
			}); err != nil {
				return err
			}

			return spec.ValidateTextRange(rangeSpec, "byte size", parse)
		case isTimeDuration(named):
			return spec.ValidateDurationRange(rangeSpec)
		case isTextRangeType(named):
			return nil
		}
	}

	basic, ok := elementType.Underlying().(*types.Basic)
	if !ok {
		return spec.RangeUnsupportedTypeError(types.TypeString(elementType, shortPackageQualifier))
	}

	typeName := types.Typ[basic.Kind()].Name()
	bits := w.basicBits(basic)

	switch basic.Kind() {
	case types.Int, types.Int8, types.Int16, types.Int32, types.Int64:
		return spec.ValidateScalarRange(rangeSpec, typeName, spec.IntegerBoundParser(bits))
	case types.Uint, types.Uint8, types.Uint16, types.Uint32, types.Uint64:
		return spec.ValidateScalarRange(rangeSpec, typeName, spec.UnsignedBoundParser(bits))
	case types.Float32, types.Float64:
		return spec.ValidateScalarRange(rangeSpec, typeName, spec.FloatBoundParser(bits))
	default:
		return spec.RangeUnsupportedTypeError(types.TypeString(elementType, shortPackageQualifier))
	}
}

// basicBits returns the width in bits of a numeric basic type, taking the
// platform-sized int and uint from the package's type sizes. Without type sizes
// it falls back to the host's width for int and uint.
func (w *walker) basicBits(basic *types.Basic) int {
	if w.pass.TypesSizes != nil {
		return int(w.pass.TypesSizes.Sizeof(types.Typ[basic.Kind()])) * 8
	}

	switch basic.Kind() {
	case types.Int8, types.Uint8:
		return 8
	case types.Int16, types.Uint16:
		return 16
	case types.Int32, types.Uint32, types.Float32:
		return 32
	case types.Int, types.Uint:
		return strconv.IntSize
	default:
		return 64
	}
}

func (w *walker) flagTargetType(field *commandField) types.Type {
	if w.congaWrapperName(field.object.Type()) == "Counter" {
		return types.Typ[types.Int]
	}

	return w.containerInnerType(field.object.Type())
}

// containerInnerType extracts the value type of a container field, mirroring
// the runtime extractGenericType: the wrapper's own type argument for a CONGA
// generic, otherwise the promoted value field of an embedded wrapper. Returned
// types are unaliased so callers can assert on the named underlying type.
func (w *walker) containerInnerType(fieldType types.Type) types.Type {
	containerType := types.Unalias(fieldType)
	if pointer, ok := containerType.(*types.Pointer); ok {
		containerType = types.Unalias(pointer.Elem())
	}

	named, ok := containerType.(*types.Named)
	if !ok {
		return containerType
	}

	// Only a CONGA wrapper's own type argument is the inner value. A
	// user-defined generic struct that embeds a wrapper carries unrelated type
	// arguments; its promoted value field is authoritative.
	if congaNamedWrapperName(named) != "" {
		if arguments := named.TypeArgs(); arguments != nil && arguments.Len() > 0 {
			return types.Unalias(arguments.At(0))
		}
	}

	if valueObject, _, _ := types.LookupFieldOrMethod(named, true, w.conga.packageObject, "value"); valueObject != nil {
		if valueField, ok := valueObject.(*types.Var); ok {
			return types.Unalias(valueField.Type())
		}
	}

	return containerType
}

// resolveFieldTagSpecs resolves the TagSpecs of a flag or argument value type
// by its TagSpecs method. conga's own types use the compiled-in methods
// because those include Validate; other types are read from the facts
// exported by tagSpecsAnalyzer. known is false only when a provider's specs
// cannot be determined.
func (w *walker) resolveFieldTagSpecs(targetType types.Type) ([]spec.TagSpec, bool) {
	if targetType == nil {
		return nil, true
	}

	pointer := types.NewPointer(staticTagSpecElement(targetType))
	if !w.implements(pointer, w.conga.tagSpecProvider) {
		return nil, true
	}

	selection := types.NewMethodSet(pointer).Lookup(nil, "TagSpecs")
	if selection == nil {
		return nil, false
	}

	method, ok := selection.Obj().(*types.Func)
	if !ok {
		return nil, false
	}

	if receiver := methodReceiverNamed(method); receiver != nil && receiver.Obj().Pkg() != nil && receiver.Obj().Pkg().Path() == congaPackagePath {
		provider, found := congaBuiltinTaggedTypes[receiver.Obj().Name()]
		if !found {
			return nil, false
		}

		return provider.TagSpecs(), true
	}

	specsByMethod, ok := w.pass.ResultOf[tagSpecsAnalyzer].(tagSpecsByMethod)
	if !ok {
		return nil, false
	}

	specs, known := specsByMethod[method.Origin()]

	return specs, known
}

// checkValueFieldTags resolves the TagSpecs of a flag or argument value type
// and validates tag against role. An unknown provider only adds
// SkipUnknownTagKeyCheck on a copy of the options, never clearing the skip
// set by a non-literal AllowTags list.
func (w *walker) checkValueFieldTags(node *commandNode, field *commandField, tag reflect.StructTag, role string, targetType types.Type) ([]spec.TagSpec, bool) {
	tagSpecs, known := w.resolveFieldTagSpecs(targetType)
	options := w.options.validationOptionsFor(node)
	options.SkipUnknownTagKeyCheck = options.SkipUnknownTagKeyCheck || !known

	roleKnown, err := fieldTagsError(tag, role, tagSpecs, options)
	if !roleKnown {
		return tagSpecs, false
	}

	w.reportFieldError(node, field, err)

	return tagSpecs, err == nil
}

// fieldTagsError validates tag against the candidates for role and returns
// the error unreported, so a caller can attribute it to an owner other than
// the command node; roleKnown is false for a role with no candidate table.
func fieldTagsError(tag reflect.StructTag, role string, tagSpecs []spec.TagSpec, options spec.ValidationOptions) (bool, error) {
	candidates, roleKnown := spec.TagCandidatesForRole(role)
	if !roleKnown {
		return false, nil
	}

	if len(tagSpecs) > 0 {
		candidates = slices.Concat(candidates, spec.FieldTagKeys(tagSpecs))
	}

	return true, spec.ValidateFieldTags(tag, role, candidates, options)
}

// staticPlainByteSliceError mirrors the plain-byte-slice refusal of
// value_types.go valueTypeValidator over go/types.
func staticPlainByteSliceError(targetType types.Type) error {
	if targetType == nil {
		return nil
	}

	targetType = types.Unalias(targetType)

	if staticIsPlainByteSlice(targetType) {
		return plainByteSliceError("type", targetType)
	}

	if !staticIsCollection(targetType) {
		return nil
	}

	switch underlying := targetType.Underlying().(type) {
	case *types.Slice:
		elem := types.Unalias(underlying.Elem())
		if staticIsPlainByteSlice(elem) {
			return plainByteSliceError("element type", elem)
		}
	case *types.Map:
		elem := types.Unalias(underlying.Elem())
		if staticIsPlainByteSlice(elem) {
			return plainByteSliceError("map value type", elem)
		}
	}

	return nil
}

// staticIsPlainByteSlice mirrors spec.IsPlainByteSlice over go/types.
func staticIsPlainByteSlice(targetType types.Type) bool {
	if targetType == nil {
		return false
	}

	targetType = types.Unalias(targetType)

	slice, ok := targetType.Underlying().(*types.Slice)
	if !ok {
		return false
	}

	elem := types.Unalias(slice.Elem())

	basic, ok := elem.(*types.Basic)
	if !ok || basic.Kind() != types.Uint8 {
		return false
	}

	return !staticParsesItself(targetType)
}

func plainByteSliceError(role string, targetType types.Type) error {
	_, named := targetType.(*types.Named)

	typeName := "[]byte"
	if named {
		typeName = types.TypeString(targetType, shortPackageQualifier)
	}

	return spec.PlainByteSliceError(role, typeName, named)
}

// staticValueTarget mirrors the runtime schemaBuilder.validateValueTarget
// facts over go/types: a map collection with its key facts, otherwise the
// path subject.
func staticValueTarget(targetType types.Type) spec.ValueTarget {
	if targetType == nil {
		return spec.ValueTarget{}
	}

	targetType = types.Unalias(targetType)

	if mapType, ok := targetType.Underlying().(*types.Map); ok && staticIsCollection(targetType) {
		keyType := types.Unalias(mapType.Key())
		basic, isBasic := keyType.Underlying().(*types.Basic)

		return spec.ValueTarget{
			IsMap:          true,
			MapKeyIsString: isBasic && basic.Info()&types.IsString != 0,
			MapKeyType:     types.TypeString(keyType, shortPackageQualifier),
		}
	}

	return spec.ValueTarget{PathSubject: staticPathSubject(targetType)}
}

// staticPathSubject mirrors the runtime schemaBuilder.pathSubject over
// go/types: a slice collection resolves to its element, one pointer layer is
// unwrapped, and the path types are conga.File, conga.Dir and
// conga.FileContent, matched by package path and name, plus types whose
// method set matches FileFilterable, DirFilterable or PathFilterable. The
// interfaces are matched by method signature because predict is not
// necessarily resolvable from the analyzed package.
func staticPathSubject(targetType types.Type) string {
	elemType := targetType
	if slice, ok := elemType.Underlying().(*types.Slice); ok && staticIsCollection(elemType) {
		elemType = types.Unalias(slice.Elem())
	}

	if pointer, ok := elemType.(*types.Pointer); ok {
		elemType = types.Unalias(pointer.Elem())
	}

	if named, ok := elemType.(*types.Named); ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == congaPackagePath {
		switch named.Obj().Name() {
		case "File", "Dir", "FileContent":
			return types.TypeString(elemType, shortPackageQualifier)
		}
	}

	if staticIsFilterable(elemType) {
		return types.TypeString(elemType, shortPackageQualifier)
	}

	return ""
}

// staticIsFilterable reports whether the pointer method set of elemType, which
// includes its value methods, has MatchFile, MatchDir or MatchPath with the
// signature func(string, fs.DirEntry) bool, mirroring the runtime value or
// pointer assertion on the predict filterable interfaces.
func staticIsFilterable(elemType types.Type) bool {
	if _, isInterface := elemType.Underlying().(*types.Interface); isInterface {
		return false
	}

	methodSet := types.NewMethodSet(types.NewPointer(elemType))

	for _, name := range []string{"MatchFile", "MatchDir", "MatchPath"} {
		selection := methodSet.Lookup(nil, name)
		if selection == nil {
			continue
		}

		if signature, ok := selection.Type().(*types.Signature); ok && isFilterSignature(signature) {
			return true
		}
	}

	return false
}

// isFilterSignature reports whether signature is func(string, fs.DirEntry)
// bool; os.DirEntry is an alias of fs.DirEntry.
func isFilterSignature(signature *types.Signature) bool {
	if signature.Variadic() || signature.Params().Len() != 2 || signature.Results().Len() != 1 {
		return false
	}

	paramType := types.Unalias(signature.Params().At(0).Type())
	if !types.Identical(paramType, types.Typ[types.String]) {
		return false
	}

	resultType := types.Unalias(signature.Results().At(0).Type())
	if !types.Identical(resultType, types.Typ[types.Bool]) {
		return false
	}

	entry, ok := types.Unalias(signature.Params().At(1).Type()).(*types.Named)

	return ok && entry.Obj().Name() == "DirEntry" && entry.Obj().Pkg() != nil && entry.Obj().Pkg().Path() == "io/fs"
}

// staticBootstrapReadsWhileParsing mirrors the runtime ReadsWhileParsing hook
// over go/types: conga.FileContent, or a slice or map of it.
func staticBootstrapReadsWhileParsing(targetType types.Type) bool {
	isFileContent := func(candidate types.Type) bool {
		named, ok := types.Unalias(candidate).(*types.Named)

		return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == congaPackagePath && named.Obj().Name() == "FileContent"
	}

	if isFileContent(targetType) {
		return true
	}

	if !staticIsCollection(targetType) {
		return false
	}

	switch underlying := types.Unalias(targetType).Underlying().(type) {
	case *types.Slice:
		return isFileContent(underlying.Elem())
	case *types.Map:
		return isFileContent(underlying.Key()) || isFileContent(underlying.Elem())
	default:
		return false
	}
}

// isStaticBootstrapType mirrors spec.isBootstrapType over go/types.
func isStaticBootstrapType(targetType types.Type) bool {
	return isStaticBootstrapTypeVisiting(targetType, make(map[types.Type]bool))
}

// isStaticBootstrapTypeVisiting mirrors isBootstrapTypeVisiting over go/types,
// rejecting self-referential slice and map shapes instead of recursing until
// the analyzer overflows its stack.
func isStaticBootstrapTypeVisiting(targetType types.Type, visiting map[types.Type]bool) bool {
	if targetType == nil {
		return false
	}

	switch underlying := targetType.Underlying().(type) {
	case *types.Basic:
		if underlying.Kind() == types.Uintptr {
			return false
		}

		info := underlying.Info()

		return info&(types.IsBoolean|types.IsString|types.IsInteger|types.IsFloat) != 0
	case *types.Slice:
		if visiting[targetType] {
			return false
		}

		visiting[targetType] = true
		defer delete(visiting, targetType)

		return isStaticBootstrapTypeVisiting(underlying.Elem(), visiting)
	case *types.Map:
		if visiting[targetType] {
			return false
		}

		visiting[targetType] = true
		defer delete(visiting, targetType)

		return isStaticBootstrapTypeVisiting(underlying.Key(), visiting) &&
			isStaticBootstrapTypeVisiting(underlying.Elem(), visiting)
	default:
		return false
	}
}

// isEmbeddedStructPointer reports whether object is an embedded field whose
// type is a pointer to a struct.
func isEmbeddedStructPointer(object *types.Var) bool {
	if !object.Embedded() {
		return false
	}

	pointer, ok := types.Unalias(object.Type()).(*types.Pointer)
	if !ok {
		return false
	}

	_, isStruct := types.Unalias(pointer.Elem()).Underlying().(*types.Struct)

	return isStruct
}

// featureField mirrors the runtime feature-field kind switch: a feature field
// must have a bool or an integer underlying kind (Uintptr is excluded to match
// the runtime switch, which accepts only Uint..Uint64), and the reconstructed
// metadata feeds the shared enum/default validators so lint-time and runtime
// diagnostics stay identical. Bit sizes come from the package type sizes; when
// they are unavailable the zero bit size falls back to the platform width,
// which can only miss narrow-width overflow diagnostics.
func featureField(targetType types.Type, sizes types.Sizes) (*spec.FeatureField, bool) {
	basic, ok := targetType.Underlying().(*types.Basic)
	if !ok {
		return nil, false
	}

	var (
		isInt      bool
		isUnsigned bool
	)

	switch basic.Kind() {
	case types.Bool:
	case types.Int, types.Int8, types.Int16, types.Int32, types.Int64:
		isInt = true
	case types.Uint, types.Uint8, types.Uint16, types.Uint32, types.Uint64:
		isInt = true
		isUnsigned = true
	default:
		return nil, false
	}

	field := &spec.FeatureField{IsInt: isInt, IsUnsigned: isUnsigned}

	if isInt && sizes != nil {
		field.BitSize = int(sizes.Sizeof(targetType)) * 8
	}

	return field, true
}

func isBasicKind(targetType types.Type, kind types.BasicKind) bool {
	basic, ok := targetType.Underlying().(*types.Basic)

	return ok && basic.Kind() == kind
}

// isCongaByteSize reports whether the type name is the conga.ByteSize domain
// type: package-path qualified so foreign types sharing the name are not
// misclassified.
func isCongaByteSize(object *types.TypeName) bool {
	return object != nil && object.Pkg() != nil &&
		object.Pkg().Path() == congaPackagePath && object.Name() == "ByteSize"
}

// isTextRangeType reports whether the runtime would accept range bounds on the
// named type: its pointer must implement encoding.TextUnmarshaler and the type
// must expose the ordered projection the runtime requires (Bytes() int64 or a
// numeric underlying kind). The grammar itself is opaque to static analysis, so
// bound parsing is deferred to schema build.
func isTextRangeType(named *types.Named) bool {
	return types.Implements(types.NewPointer(named), textUnmarshalerType()) && hasOrderedProjection(named)
}

// hasOrderedProjection mirrors spec.TextRangeDomain's projection rules: a
// Bytes() int64 method on the pointer, or a signed, unsigned, or float
// underlying kind.
func hasOrderedProjection(named *types.Named) bool {
	if method, _, _ := types.LookupFieldOrMethod(types.NewPointer(named), true, nil, "Bytes"); method != nil {
		if function, ok := method.(*types.Func); ok {
			if signature, ok := function.Type().(*types.Signature); ok &&
				signature.Params().Len() == 0 &&
				signature.Results().Len() == 1 &&
				types.Identical(signature.Results().At(0).Type(), types.Typ[types.Int64]) {
				return true
			}
		}
	}

	basic, ok := named.Underlying().(*types.Basic)
	if !ok {
		return false
	}

	switch basic.Kind() {
	case types.Int, types.Int8, types.Int16, types.Int32, types.Int64,
		types.Uint, types.Uint8, types.Uint16, types.Uint32, types.Uint64,
		types.Float32, types.Float64:
		return true
	default:
		return false
	}
}

// staticIsCollection mirrors spec.IsCollection over go/types: a slice or map
// whose pointer implements neither encoding.TextUnmarshaler nor
// conga.ContextAwareTextUnmarshaler. A self-parsing type such as net.IP is one
// value, so the analyzer must not apply slice or map rules to it.
func staticIsCollection(targetType types.Type) bool {
	targetType = types.Unalias(targetType)

	switch targetType.Underlying().(type) {
	case *types.Slice, *types.Map:
	default:
		return false
	}

	return !staticParsesItself(targetType)
}

// staticRangeElement returns the type a range bound applies to: the element
// of a slice collection, otherwise the type itself.
func staticRangeElement(targetType types.Type) types.Type {
	targetType = types.Unalias(targetType)
	if slice, ok := targetType.Underlying().(*types.Slice); ok && staticIsCollection(targetType) {
		return types.Unalias(slice.Elem())
	}

	return targetType
}

// staticParsesItself mirrors spec.ParsesItself over go/types. The
// context-aware method is matched by signature,
// UnmarshalTextWithContext([]byte, DecodeContext) error, with DecodeContext
// named in the spec package that conga.DecodeContext aliases.
func staticParsesItself(targetType types.Type) bool {
	pointerType := types.NewPointer(targetType)
	if types.Implements(pointerType, textUnmarshalerType()) {
		return true
	}

	selection := types.NewMethodSet(pointerType).Lookup(nil, "UnmarshalTextWithContext")
	if selection == nil {
		return false
	}

	signature, ok := selection.Type().(*types.Signature)
	if !ok || signature.Params().Len() != 2 || signature.Results().Len() != 1 {
		return false
	}

	text, ok := signature.Params().At(0).Type().(*types.Slice)
	if !ok || !types.Identical(text.Elem(), types.Typ[types.Byte]) {
		return false
	}

	errorType := types.Universe.Lookup("error").Type()
	if !types.Identical(signature.Results().At(0).Type(), errorType) {
		return false
	}

	decodeContext, ok := types.Unalias(signature.Params().At(1).Type()).(*types.Named)

	return ok && decodeContext.Obj().Name() == "DecodeContext" && decodeContext.Obj().Pkg() != nil &&
		decodeContext.Obj().Pkg().Path() == congaPackagePath+"/internal/spec"
}

// textUnmarshalerType builds the encoding.TextUnmarshaler interface statically:
// UnmarshalText(text []byte) error.
func textUnmarshalerType() *types.Interface {
	errorType := types.Universe.Lookup("error").Type()

	byteSlice := types.NewSlice(types.Typ[types.Byte])
	textParams := types.NewTuple(types.NewParam(token.NoPos, nil, "text", byteSlice))
	errorResults := types.NewTuple(types.NewParam(token.NoPos, nil, "", errorType))
	signature := types.NewSignatureType(nil, nil, nil, textParams, errorResults, false)

	return types.NewInterfaceType(
		[]*types.Func{types.NewFunc(token.NoPos, nil, "UnmarshalText", signature)},
		nil,
	).Complete()
}

// parseByteSizeBound returns a parser for conga.ByteSize range bounds using the
// runtime grammar compiled into the analyzer (conga is already linked for the
// built-in tag specs) together with the owning field's declared tags, so bound
// acceptance matches runtime binding and schema build. spec.ValidateTextRange
// derives the diagnostic from the raw bound, keeping messages verbatim.
func parseByteSizeBound(fieldTags spec.FieldTags) func(string) (spec.RangeBound, error) {
	return func(raw string) (spec.RangeBound, error) {
		var byteSize conga.ByteSize
		if err := byteSize.UnmarshalTextWithContext([]byte(raw), conga.DecodeContext{Tags: fieldTags}); err != nil {
			return spec.RangeBound{}, err
		}

		return spec.SignedBound(byteSize.Bytes()), nil
	}
}

func isTimeDuration(named *types.Named) bool {
	object := named.Obj()

	return object != nil && object.Pkg() != nil && object.Pkg().Path() == "time" && object.Name() == "Duration"
}

func shortPackageQualifier(packageObject *types.Package) string {
	if packageObject == nil {
		return ""
	}

	return packageObject.Name()
}

func summaryTagError(tag reflect.StructTag) error {
	_, err := spec.ParseSummaryTag(tag, "")

	return err
}

// staticTagSpecElement unwraps aliases, a slice or map collection to its
// element type, and one pointer layer.
func staticTagSpecElement(targetType types.Type) types.Type {
	targetType = types.Unalias(targetType)

	if staticIsCollection(targetType) {
		switch underlying := targetType.Underlying().(type) {
		case *types.Slice:
			targetType = types.Unalias(underlying.Elem())
		case *types.Map:
			targetType = types.Unalias(underlying.Elem())
		}
	}

	if pointer, ok := targetType.(*types.Pointer); ok {
		targetType = types.Unalias(pointer.Elem())
	}

	return targetType
}

func methodReceiverNamed(method *types.Func) *types.Named {
	signature, ok := method.Type().(*types.Signature)
	if !ok || signature.Recv() == nil {
		return nil
	}

	receiver := types.Unalias(signature.Recv().Type())
	if pointer, isPointer := receiver.(*types.Pointer); isPointer {
		receiver = types.Unalias(pointer.Elem())
	}

	named, ok := receiver.(*types.Named)
	if !ok {
		return nil
	}

	return named
}
