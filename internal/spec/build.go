package spec

import (
	"cmp"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/conga-sh/conga/internal/casing"
	"github.com/conga-sh/conga/internal/cond"
	"github.com/conga-sh/conga/internal/container"
	"github.com/conga-sh/conga/internal/levenshtein"
	"github.com/conga-sh/conga/internal/slicex"
)

// anonymousRootName stands in for the struct name of an anonymous root command
// struct in schema errors; an anonymous subcommand struct is named by the path
// of the field that declares it (Parent.Field).
const anonymousRootName = "(root)"

const (
	builtinHelp builtinCommandKind = iota
	builtinVersion
	builtinCompletion
)

// rootCommandMethodGuards rejects lifecycle methods on root command structs
// that conflict with the flat-API configuration conventions.
//
//nolint:gochecknoglobals // static guard table for root command method validation
var rootCommandMethodGuards = []struct {
	rejects func(target any) bool
	method  string
	hint    string
}{
	{
		rejects: implements[summaryMethod],
		method:  "Summary()",
		hint:    "configure application description via app.Description()",
	},
	{
		rejects: implements[descriptionMethod],
		method:  "Description()",
		hint:    "configure application description via app.Description()",
	},
	{
		rejects: implements[helpFooterMethod],
		method:  "HelpFooter()",
		hint:    "configure global help footer via app.HelpFooter()",
	},
	{
		rejects: implements[deprecatedMethod],
		method:  "Deprecated()",
		hint:    "use app.Deprecated()",
	},
	{
		rejects: implements[examplesMethod],
		method:  "Examples()",
		hint:    "configure root examples via app.Examples()",
	},
}

// Build inspects a struct pointer and recursively constructs the Command AST tree.
func Build(target any, defaultName string, opts Options) (*Command, error) {
	cmd, err := buildInternal(target, defaultName, anonymousRootName, true, opts)
	if err != nil {
		return nil, err
	}

	if err := validateAncestorFlagUniqueness(cmd); err != nil {
		return nil, err
	}

	if err := validateBuiltinShortPair(cmd); err != nil {
		return nil, err
	}

	// The config-variable check runs before the feature checks, so a feature
	// bound to the config variable gets the config message and its remedy.
	if err := validateConfigEnvCollisions(cmd, len(opts.ConfigDecoders) > 0); err != nil {
		return nil, err
	}

	if opts.ValidateFeatureReferences != nil {
		if err := opts.ValidateFeatureReferences(cmd); err != nil {
			return nil, err
		}
	}

	cmd.ConfigSettings = opts.ConfigSettings

	if err := validateConfigSettings(cmd, opts); err != nil {
		return nil, err
	}

	if opts.ConfigCapable || cmd.ConfigFileFlag != nil || len(opts.ConfigFilePatterns) > 0 {
		if err := validateConfigKeyOverlaps(cmd, []*Command{cmd}, nil); err != nil {
			return nil, err
		}
	}

	return cmd, nil
}

// NewCompletionCommand creates a completion subcommand definition for target.
// shells enumerates the supported shell names and is supplied by the caller:
// schema building must not reach the completion subsystem directly.
func NewCompletionCommand(name, summary string, target any, aliases []string, hidden bool, shells []string) *Command {
	return &Command{
		Name:            name,
		Aliases:         aliases,
		Summary:         summary,
		Hidden:          hidden,
		Target:          target,
		IsCompletionCmd: true,
		Args: []*Arg{
			{
				Name:     "<shell>",
				Help:     "Target shell name",
				Required: false,
				Enum:     shells,
				// The enum validates the argument and supplies the "shell"
				// predictor's vocabulary; the completion footer already renders
				// the supported shells, so the automatic [enum: ...] hint is
				// suppressed to avoid listing them twice.
				HelpVars: helpVars{Enum: true},
				Predictor: &PredictorSpec{
					Kind: PredictorKindCustom,
					Name: "shell",
				},
			},
		},
	}
}

// groupPair identifies an exclusive/and group combination on one command.
// Group validation is command-scoped, so pairs are tracked per schema builder.
// The kind distinguishes oneof from xor, whose group names live in independent
// namespaces.
type groupPair struct {
	kind      string
	exclusive string
	and       string
}

// trailingCollector holds the tag values shared by DashArgs and RawArgs.
type trailingCollector struct {
	help      string
	bootstrap bool
	predictor *PredictorSpec
}

type schemaBuilder struct {
	cmd                  *Command
	structType           reflect.Type
	structValue          reflect.Value
	flagTracker          *flagCollisionTracker
	groupCensus          *GroupCensus[string]
	seenSubcommands      map[string]string
	exclusiveAndPairs    map[groupPair]string
	sliceArgField        string
	sliceArgName         string
	mapArgField          string
	mapArgName           string
	rawArgsField         string
	dashArgsField        string
	implicitFieldName    string
	firstArgField        string
	firstSubcommandField string
	firstCommandField    string
	hasOptionalArg       bool
	isRoot               bool
	opts                 Options
}

func newSchemaBuilder(target any, defaultName, anonymousName string, structValue reflect.Value, isRoot bool, opts Options) (*schemaBuilder, error) {
	structType := structValue.Type()
	structName := cmp.Or(structType.Name(), anonymousName)

	opts.HasBootstrapper = opts.HasBootstrapper || (opts.IsBootstrapper != nil && opts.IsBootstrapper(target))

	envPrefix := opts.EnvPrefix
	if envPrefix != "" && !strings.HasSuffix(envPrefix, "_") {
		envPrefix += "_"
	}

	opts.EnvPrefix = envPrefix

	cmd := &Command{
		Name:              defaultName,
		StructName:        structName,
		Target:            target,
		EnvPrefix:         envPrefix,
		DisableHelp:       opts.DisableHelp,
		DisableVersion:    opts.DisableVersion,
		DisableWhy:        opts.DisableWhy,
		WhyJSONEnabled:    opts.WhyJSONEnabled,
		DisableCompletion: opts.DisableCompletion,
		IsRunnable:        opts.IsRunner != nil && opts.IsRunner(target),
	}

	if isRoot {
		cmd.HelpShort = opts.HelpShort
		cmd.VersionShort = opts.VersionShort
	}

	if opts.ValidateCommandHooks != nil {
		if err := opts.ValidateCommandHooks(target, structName); err != nil {
			return nil, err
		}
	}

	if err := applyCommandMethodGuardrails(target, cmd, structName, isRoot); err != nil {
		return nil, err
	}

	flagTracker := newFlagCollisionTracker()
	if !opts.DisableHelp {
		flagTracker.reserveBuiltin("help", builtinFlagReservation{hint: "use app.DisableHelpFlag() to override"})
	}

	if isRoot && !opts.DisableVersion {
		flagTracker.reserveBuiltin("version", builtinFlagReservation{hint: "use app.DisableVersionFlag() to override"})
	}

	if !opts.DisableWhy {
		flagTracker.reserveBuiltin("why", builtinFlagReservation{enabledBy: "app.EnableWhy()"})
	}

	return &schemaBuilder{
		cmd:               cmd,
		structType:        structType,
		structValue:       structValue,
		flagTracker:       flagTracker,
		groupCensus:       NewGroupCensus[string](),
		seenSubcommands:   make(map[string]string),
		exclusiveAndPairs: make(map[groupPair]string),
		isRoot:            isRoot,
		opts:              opts,
	}, nil
}

// processFields processes the fields of the command struct, or of a struct
// embedded in it, in declaration order. pathPrefix is the selector path of
// the embedded struct with its trailing dot, and "" for the command struct
// itself. Each field is renamed to its selector path, which every error that
// names a field then carries. leafFieldName recovers the Go field name.
func (b *schemaBuilder) processFields(structValue reflect.Value, pathPrefix string) error {
	structType := structValue.Type()

	for i := range structType.NumField() {
		structField := structType.Field(i)
		structField.Name = pathPrefix + structField.Name

		if b.isWalkedEmbed(structField) {
			fieldTagKeys := FieldTagKeys(fieldTagSpecsForField(structField.Type))

			tagErr := ValidateNonContainerFieldTags(structField.Tag, fieldTagKeys, ValidationOptions{AllowedTags: b.opts.AllowedTags})
			if tagErr != nil {
				return b.fieldContextError(structField.Name, tagErr)
			}

			if err := b.processFields(structValue.Field(i), structField.Name+"."); err != nil {
				return err
			}

			continue
		}

		if err := b.checkUnboundContainers(structField); err != nil {
			return err
		}

		if err := b.processField(structField, structValue.Field(i)); err != nil {
			return err
		}
	}

	return nil
}

// isWalkedEmbed reports whether the fields of structField are processed as
// fields of the command. They are for every struct embedded by value, unless
// it is a CONGA container itself, or is exported and binds as a container.
func (b *schemaBuilder) isWalkedEmbed(structField reflect.StructField) bool {
	embedded := structField.Type
	if !structField.Anonymous || embedded.Kind() != reflect.Struct || b.isCongaContainer(embedded) {
		return false
	}

	return !structField.IsExported() || !b.bindsAsContainer(embedded)
}

// checkUnboundContainers rejects a field, not walked as an embedded struct,
// that declares containers CONGA cannot bind.
func (b *schemaBuilder) checkUnboundContainers(structField reflect.StructField) error {
	fieldType := structField.Type

	var err error

	switch {
	case fieldType.Kind() == reflect.Pointer:
		pointee := fieldType.Elem()

		switch {
		case structField.IsExported() && b.bindsAsContainer(pointee):
			err = PointerContainerError()
		case structField.Anonymous && pointee.Kind() == reflect.Struct && b.holdsContainer(pointee):
			err = EmbeddedPointerContainersError()
		}
	case b.bindsAsContainer(fieldType):
		if !structField.IsExported() {
			err = UnexportedContainerError()
		}
	case b.holdsContainer(fieldType):
		err = NamedStructContainersError()
	}

	return b.fieldContextError(structField.Name, err)
}

// bindsAsContainer reports whether a field of type fieldType is a container.
// It is one when fieldType is a CONGA container, or carries a promoted
// marker and holds exactly one container. A marker promoted through an
// embedded pointer does not count, because calling it on a fresh value
// dereferences nil. Every other promoted marker comes from a container
// reached through embedded fields only, so when the count is one, that
// container is the only one fieldType holds.
func (b *schemaBuilder) bindsAsContainer(fieldType reflect.Type) bool {
	if b.isCongaContainer(fieldType) {
		return true
	}

	if !b.carriesMarker(fieldType) {
		return false
	}

	return b.countContainers(fieldType) == 1 && !b.markerThroughPointer(fieldType)
}

// holdsContainer reports whether fieldType holds a container by value, at
// any depth of embedded and named structs, unexported fields included.
func (b *schemaBuilder) holdsContainer(fieldType reflect.Type) bool {
	return b.countContainers(fieldType) > 0
}

// countContainers counts the containers fieldType holds by value. It follows
// no pointer and does not enter a CONGA container.
func (b *schemaBuilder) countContainers(fieldType reflect.Type) int {
	if b.isCongaContainer(fieldType) {
		return 1
	}

	if fieldType.Kind() != reflect.Struct {
		return 0
	}

	count := 0

	for field := range fieldType.Fields() {
		count += b.countContainers(field.Type)
	}

	return count
}

// isCongaContainer reports whether fieldType has the container marker
// itself, not through an embedded field.
func (b *schemaBuilder) isCongaContainer(fieldType reflect.Type) bool {
	if !b.carriesMarker(fieldType) {
		return false
	}

	if fieldType.Kind() != reflect.Struct {
		return true
	}

	for field := range fieldType.Fields() {
		if field.Anonymous && b.carriesMarker(pointee(field.Type)) {
			return false
		}
	}

	return true
}

// carriesMarker reports whether fieldType has the container marker, its own
// or a promoted one.
func (b *schemaBuilder) carriesMarker(fieldType reflect.Type) bool {
	if b.opts.IsContainerType != nil {
		return b.opts.IsContainerType(fieldType)
	}

	return b.opts.ClassifyContainer != nil && b.opts.ClassifyContainer(reflect.New(fieldType).Interface()).Kind != container.KindNone
}

// markerThroughPointer reports whether the container marker containerType
// carries is promoted through an embedded pointer. It searches the embedded
// fields level by level, because Go promotes the shallowest one.
func (b *schemaBuilder) markerThroughPointer(containerType reflect.Type) bool {
	type embed struct {
		structType reflect.Type
		viaPointer bool
	}

	level := []embed{{structType: containerType}}
	seen := map[reflect.Type]bool{containerType: true}

	for len(level) > 0 {
		var next []embed

		for _, current := range level {
			for field := range current.structType.Fields() {
				if !field.Anonymous {
					continue
				}

				fieldType := pointee(field.Type)
				viaPointer := current.viaPointer || field.Type.Kind() == reflect.Pointer

				if b.isCongaContainer(fieldType) {
					return viaPointer
				}

				if fieldType.Kind() == reflect.Struct && !seen[fieldType] {
					seen[fieldType] = true

					next = append(next, embed{structType: fieldType, viaPointer: viaPointer})
				}
			}
		}

		level = next
	}

	return false
}

func (b *schemaBuilder) validateFieldTags(structField reflect.StructField, role string, candidates []string) error {
	return ValidateFieldTags(structField.Tag, role, candidates, ValidationOptions{
		AllowedTags:    b.opts.AllowedTags,
		EnvPrefix:      b.opts.EnvPrefix,
		EnvPrefixKnown: true,
	})
}

func (b *schemaBuilder) checkDuplicateSubcommand(name, fieldName string, isAlias bool) error {
	if prevField, ok := b.seenSubcommands[name]; ok {
		desc := cond.If(isAlias, "subcommand alias", "subcommand")

		return schemaErrorf("duplicate %s %q", desc, name).withNotef("already declared by field %s", prevField)
	}

	b.seenSubcommands[name] = fieldName

	return nil
}

func (b *schemaBuilder) processSubcommand(structField reflect.StructField, commandHandle any, target any) error {
	subName := cmp.Or(structField.Tag.Get("name"), casing.Kebab(leafFieldName(structField)))

	if err := b.checkDuplicateSubcommand(subName, structField.Name, false); err != nil {
		return b.fieldContextError(structField.Name, err)
	}

	var aliases []string

	if aliasesTag := structField.Tag.Get("aliases"); aliasesTag != "" {
		aliases = slicex.SplitAndTrim(aliasesTag, ",")
		for _, alias := range aliases {
			if err := b.checkDuplicateSubcommand(alias, structField.Name, true); err != nil {
				return b.fieldContextError(structField.Name, err)
			}
		}
	}

	summary, err := ParseSummaryTag(structField.Tag, "")
	if err != nil {
		return b.fieldContextError(structField.Name, err)
	}

	implicit, err := b.processImplicitTag(structField)
	if err != nil {
		return err
	}

	subOpts := b.opts

	if subEnvPrefix := structField.Tag.Get("envprefix"); subEnvPrefix != "" {
		if !strings.HasSuffix(subEnvPrefix, "_") {
			subEnvPrefix += "_"
		}

		subOpts.EnvPrefix = subEnvPrefix
	} else if b.cmd.EnvPrefix != "" {
		subOpts.EnvPrefix = b.cmd.EnvPrefix
	}

	subcommand, err := buildInternal(target, subName, b.cmd.StructName+"."+structField.Name, false, subOpts)
	if err != nil {
		return err
	}

	subcommand.Handle = commandHandle
	subcommand.Summary = summary
	subcommand.Deprecated = structField.Tag.Get("deprecated")
	subcommand.Section = structField.Tag.Get("section")
	subcommand.Hidden = strictBoolTag(structField.Tag, "hidden")
	subcommand.Aliases = aliases
	subcommand.Implicit = implicit

	feature, err := parseTagFeature(structField.Tag, false, &b.opts)
	if err != nil {
		return b.fieldContextError(structField.Name, err)
	}

	subcommand.Feature = feature

	if subcommand.EnvPrefix == "" {
		subcommand.EnvPrefix = subOpts.EnvPrefix
	}

	if b.firstSubcommandField == "" {
		b.firstSubcommandField = structField.Name
	}

	if b.firstCommandField == "" {
		b.firstCommandField = structField.Name
	}

	b.cmd.Subcommands = append(b.cmd.Subcommands, subcommand)

	return nil
}

// processImplicitTag parses the implicit tag and enforces the one-implicit-
// command-per-command invariant, reporting whether this field is implicit.
func (b *schemaBuilder) processImplicitTag(structField reflect.StructField) (bool, error) {
	implicit, _, err := ParseStrictBoolTag(structField.Tag, "implicit")
	if err != nil {
		return false, b.fieldContextError(structField.Name, err)
	}

	if !implicit {
		return false, nil
	}

	if err := ValidateImplicitFeature(structField.Tag); err != nil {
		return false, b.fieldContextError(structField.Name, err)
	}

	if b.implicitFieldName != "" {
		return false, b.fieldContextError(structField.Name, ImplicitCommandAlreadyDeclaredError(b.implicitFieldName))
	}

	b.implicitFieldName = structField.Name

	return true, nil
}

func (b *schemaBuilder) newBuiltinSubcommand(structField reflect.StructField, kind builtinCommandKind, target any) (*Command, error) {
	var defaultName, defaultSummary string

	switch kind {
	case builtinHelp:
		defaultName, defaultSummary = "help", DefaultHelpCommandHelp
	case builtinVersion:
		defaultName, defaultSummary = "version", DefaultVersionCommandHelp
	case builtinCompletion:
		defaultName, defaultSummary = "completion", DefaultCompletionCommandHelp
	default:
		panic("unreachable")
	}

	name := cmp.Or(structField.Tag.Get("name"), defaultName)
	if err := b.checkDuplicateSubcommand(name, structField.Name, false); err != nil {
		return nil, err
	}

	summary, err := ParseSummaryTag(structField.Tag, defaultSummary)
	if err != nil {
		return nil, err
	}

	aliases := SplitTagList(structField.Tag, "aliases")
	hidden := strictBoolTag(structField.Tag, "hidden")

	for _, alias := range aliases {
		if err := b.checkDuplicateSubcommand(alias, structField.Name, true); err != nil {
			return nil, err
		}
	}

	var builtin *Command

	switch kind {
	case builtinHelp:
		builtin = &Command{
			Name:      name,
			Summary:   summary,
			Aliases:   aliases,
			Hidden:    hidden,
			Target:    target,
			IsHelpCmd: true,
			Args: []*Arg{
				{
					Name:    "[<command>...]",
					Help:    "Subcommand to show help for",
					IsSlice: true,
				},
			},
		}
	case builtinVersion:
		builtin = &Command{
			Name:         name,
			Summary:      summary,
			Aliases:      aliases,
			Hidden:       hidden,
			Target:       target,
			IsVersionCmd: true,
			Flags: []*Flag{
				{
					Name:        VersionJSONFlagName,
					StructName:  b.cmd.StructName,
					FieldName:   structField.Name,
					Help:        "Render machine-readable JSON output",
					IsBool:      true,
					EngineOwned: true,
				},
			},
		}
	case builtinCompletion:
		builtin = NewCompletionCommand(name, summary, target, aliases, hidden, b.opts.CompletionShells)
	default:
		panic("unreachable")
	}

	builtin.Section = structField.Tag.Get("section")
	builtin.InheritBuiltinVisibilityFrom(b.cmd)
	builtin.IsRunnable = b.opts.IsRunner != nil && b.opts.IsRunner(target)

	return builtin, nil
}

func (b *schemaBuilder) processConfigFile(structField reflect.StructField, configHandle any, fieldTags FieldTags) error {
	if !b.isRoot {
		return schemaError("ConfigFile can only be declared on the root command")
	}

	if b.cmd.ConfigFileFlag != nil {
		return ContainerAlreadyDeclaredError("ConfigFile", b.cmd.ConfigFileFlag.FieldName)
	}

	if err := ValidateConfigFileConfigTag(structField.Tag); err != nil {
		return err
	}

	flagSpec, err := b.buildConfigFileFlagSpec(structField, configHandle, fieldTags)
	if err != nil {
		return err
	}

	if err := b.flagTracker.CheckAndAdd(flagSpec, structField.Name); err != nil {
		return err
	}

	flagSpec.StructName, flagSpec.FieldName = b.cmd.StructName, structField.Name
	b.cmd.Flags = append(b.cmd.Flags, flagSpec)
	b.cmd.ConfigFileFlag = flagSpec

	return nil
}

func (b *schemaBuilder) buildConfigFileFlagSpec(structField reflect.StructField, configHandle any, fieldTags FieldTags) (*Flag, error) {
	isMulti := fieldTags.Bool("multi")

	flagName := cmp.Or(structField.Tag.Get("name"), "config-file")

	shortRune := extractFlagShort(structField.Tag)
	envVars, _ := ResolveFlagEnvVars(structField.Tag, "config", b.cmd.EnvPrefix)

	helpText, referenced, err := interpolateHelp(extractConfigFileHelp(structField.Tag, isMulti), helpVarValuesFor(nil, nil, nil, nil, "", envVars))
	if err != nil {
		return nil, err
	}

	if len(b.opts.ConfigFilePatterns) == 0 {
		helpText += " (no configuration decoder registered)"
	} else if len(b.opts.ConfigDecoders) > 0 {
		helpText += " [decoders: " + strings.Join(b.opts.ConfigDecoders, ", ") + "]"
	}

	placeholder := extractConfigFilePlaceholder(structField.Tag)

	targetType := reflect.TypeFor[string]()
	if isMulti {
		targetType = reflect.TypeFor[[]string]()
	}

	sep, sepFound := structField.Tag.Lookup("sep")
	if !sepFound {
		sep = ","
	}

	var aliases []string
	if aliasTag := structField.Tag.Get("aliases"); aliasTag != "" {
		aliases = slicex.SplitAndTrim(aliasTag, ",")
	}

	feature, err := parseTagFeature(structField.Tag, false, &b.opts)
	if err != nil {
		return nil, err
	}

	return &Flag{
		Name:         flagName,
		Short:        shortRune,
		Aliases:      aliases,
		ConfigKey:    "-",
		EnvVars:      envVars,
		Help:         helpText,
		HelpVars:     referenced,
		Placeholder:  placeholder,
		Section:      structField.Tag.Get("section"),
		Hidden:       strictBoolTag(structField.Tag, "hidden"),
		Deprecated:   structField.Tag.Get("deprecated"),
		Feature:      feature,
		FieldTags:    fieldTags,
		TargetType:   targetType,
		Handle:       configHandle,
		IsConfigFile: true,
		IsSlice:      isMulti,
		Sep:          sep,
		Predictor: &PredictorSpec{
			Kind:     PredictorKindFile,
			Name:     "file",
			Patterns: slices.Clone(b.opts.ConfigFilePatterns),
		},
	}, nil
}

func (b *schemaBuilder) processFlag(structField reflect.StructField, flagHandle any, classification container.Classification, fieldTags FieldTags) error {
	innerType := extractGenericType(structField.Type)
	if hasTag(structField.Tag, "negatable") && innerType.Kind() != reflect.Bool {
		return schemaErrorf(`tag "negatable" is only valid on boolean flags, got %s`, innerType.String())
	}

	if err := b.validateValueTarget(structField, innerType); err != nil {
		return err
	}

	if classification.Kind != container.KindCounter {
		if err := b.validateValueType(innerType); err != nil {
			return err
		}
	}

	if err := b.checkRequiredFlagTags(structField, classification); err != nil {
		return err
	}

	flagSpec, err := parseFlagSpec(structField, flagHandle, classification, fieldTags, &b.opts)
	if err != nil {
		return err
	}

	if flagSpec.OneOfGroup != "" && hasTag(structField.Tag, "default") {
		return DefaultOnOneOfFlagError()
	}

	if err := b.checkFlagGroupOverlap(flagSpec); err != nil {
		return err
	}

	if err := b.checkBuiltinShortConflict(flagSpec); err != nil {
		return err
	}

	flagSpec.FieldTags = fieldTags

	if err := b.flagTracker.CheckAndAdd(flagSpec, structField.Name); err != nil {
		return err
	}

	if !flagSpec.EngineOwned && !flagSpec.NoCLI {
		b.groupCensus.Add("oneof", flagSpec.OneOfGroup, flagSpec.Name, flagSpec.IsCounter, structField.Name)
		b.groupCensus.Add("xor", flagSpec.XorGroup, flagSpec.Name, flagSpec.IsCounter, structField.Name)
		b.groupCensus.Add("and", flagSpec.AndGroup, flagSpec.Name, flagSpec.IsCounter, structField.Name)
	}

	flagSpec.StructName, flagSpec.FieldName = b.cmd.StructName, structField.Name
	b.cmd.Flags = append(b.cmd.Flags, flagSpec)

	return nil
}

// checkRequiredFlagTags rejects value and group tags that cannot apply to a
// required flag: the requirement is individually mandatory, so a fallback or a
// group membership would be meaningless or contradictory.
func (b *schemaBuilder) checkRequiredFlagTags(structField reflect.StructField, classification container.Classification) error {
	if !classification.Required {
		return nil
	}

	if hasTag(structField.Tag, "deprecated") {
		return DeprecatedOnRequiredFlagError()
	}

	if hasTag(structField.Tag, "default") {
		return DefaultOnRequiredFlagError()
	}

	if hasTag(structField.Tag, "xor") {
		return GroupTagOnRequiredFlagError("xor")
	}

	if hasTag(structField.Tag, "oneof") {
		return GroupTagOnRequiredFlagError("oneof")
	}

	return nil
}

// checkFlagGroupOverlap rejects two members of the same oneof or xor group that
// also share an and group: supplying either member forces the other, which the
// exclusive rule then rejects, so neither flag can ever be supplied.
// Legitimate combinations (an and group shared with non-members, or an xor pair
// whose members belong to different and groups) stay valid.
func (b *schemaBuilder) checkFlagGroupOverlap(flagSpec *Flag) error {
	if flagSpec.AndGroup == "" {
		return nil
	}

	if flagSpec.OneOfGroup != "" {
		if err := b.checkExclusiveAndOverlap("oneof", flagSpec.OneOfGroup, flagSpec.AndGroup, flagSpec.Name); err != nil {
			return err
		}
	}

	if flagSpec.XorGroup != "" {
		if err := b.checkExclusiveAndOverlap("xor", flagSpec.XorGroup, flagSpec.AndGroup, flagSpec.Name); err != nil {
			return err
		}
	}

	return nil
}

func (b *schemaBuilder) checkExclusiveAndOverlap(kind, exclusiveGroup, andGroup, flagName string) error {
	pair := groupPair{
		kind:      kind,
		exclusive: exclusiveGroup,
		and:       andGroup,
	}
	if firstFlag, ok := b.exclusiveAndPairs[pair]; ok {
		switch kind {
		case "oneof":
			return OneOfAndOverlapError(exclusiveGroup, andGroup, firstFlag, flagName)
		case "xor":
			return XorAndOverlapError(exclusiveGroup, andGroup, firstFlag, flagName)
		}
	}

	b.exclusiveAndPairs[pair] = flagName

	return nil
}

// checkBuiltinShortConflict rejects a user-declared short that claims the rune
// assigned to a built-in the command offers. The built-in --help flag is
// injected on every command that offers help; --version is root-only. A
// disabled built-in leaves its rune free for application flags.
func (b *schemaBuilder) checkBuiltinShortConflict(flagSpec *Flag) error {
	if flagSpec.Short == 0 {
		return nil
	}

	if b.opts.HelpShort != 0 && !b.opts.DisableHelp && flagSpec.Short == b.opts.HelpShort {
		return BuiltinShortConflictError("help", flagSpec.Short, flagSpec.Name)
	}

	if b.isRoot && b.opts.VersionShort != 0 && !b.opts.DisableVersion && flagSpec.Short == b.opts.VersionShort {
		return BuiltinShortConflictError("version", flagSpec.Short, flagSpec.Name)
	}

	return nil
}

func (b *schemaBuilder) processArg(structField reflect.StructField, argHandle any, classification container.Classification, fieldTags FieldTags) error {
	innerType := extractGenericType(structField.Type)

	if err := b.validateValueTarget(structField, innerType); err != nil {
		return err
	}

	if err := b.validateValueType(innerType); err != nil {
		return err
	}

	argSpec, err := parseArgSpec(structField, argHandle, classification, fieldTags, &b.opts)
	if err != nil {
		return err
	}

	argSpec.FieldTags = fieldTags

	if b.sliceArgField != "" {
		return schemaErrorf("slice argument %s must be the last positional argument", b.sliceArgName)
	}

	if b.mapArgField != "" {
		return schemaErrorf("map argument %s must be the last positional argument", b.mapArgName)
	}

	if b.hasOptionalArg && argSpec.Required {
		return schemaErrorf("optional positional argument cannot precede required positional argument %s", argSpec.Name)
	}

	if !argSpec.Required {
		b.hasOptionalArg = true
	}

	if argSpec.IsSlice {
		b.sliceArgField = structField.Name
		b.sliceArgName = argSpec.Name
	}

	if argSpec.IsMap {
		b.mapArgField = structField.Name
		b.mapArgName = argSpec.Name
	}

	if b.firstArgField == "" {
		b.firstArgField = structField.Name
	}

	b.cmd.Args = append(b.cmd.Args, argSpec)

	return nil
}

func (b *schemaBuilder) processBuiltinCommand(structField reflect.StructField, classification container.Classification) error {
	var (
		kind builtinCommandKind
		role string
	)

	switch classification.Kind {
	case container.KindHelpCommand:
		kind, role = builtinHelp, "help command"
	case container.KindVersionCommand:
		kind, role = builtinVersion, "version command"
	case container.KindCompletionCommand:
		kind, role = builtinCompletion, "completion command"
	default:
		return nil
	}

	if err := b.validateFieldTags(structField, role, builtinCommandTagCandidates); err != nil {
		return err
	}

	// A declared completion command requires completion to be enabled: the
	// schema must not silently drop the field, because the resulting app would
	// reject `completion <shell>` with unrelated parse/validation errors that
	// never name the missing opt-in.
	if kind == builtinCompletion && b.opts.DisableCompletion {
		return CompletionRequiresEnableError()
	}

	subcommand, err := b.newBuiltinSubcommand(structField, kind, classification.Target)
	if err != nil {
		return err
	}

	if b.firstCommandField == "" {
		b.firstCommandField = structField.Name
	}

	b.cmd.Subcommands = append(b.cmd.Subcommands, subcommand)

	return nil
}

// processConfigFileField validates the tags of the merged config-file flag
// container and delegates to processConfigFile, reporting whether the field
// was handled. The config-file tag vocabulary (multi) is engine-owned: flag
// arity is an engine concern, so it parses identically across the config-file
// container adapters. Errors stay unwrapped here: the processField
// dispatch adds the struct/field context.
func (b *schemaBuilder) processConfigFileField(structField reflect.StructField, configHandle any) error {
	tagSpecs := ConfigFileFieldTagSpecs()
	candidates := slices.Concat(configFileTagCandidates, FieldTagKeys(tagSpecs))

	if err := b.validateFieldTags(structField, "config file flag", candidates); err != nil {
		return err
	}

	fieldTags, err := ParseFieldTags(structField.Tag, tagSpecs)
	if err != nil {
		return err
	}

	return b.processConfigFile(structField, configHandle, fieldTags)
}

func (b *schemaBuilder) processField(structField reflect.StructField, fieldValue reflect.Value) error {
	if !structField.IsExported() {
		return b.processUnexportedField(structField)
	}

	fieldAddr := fieldValue.Addr().Interface()

	classification := container.Classification{}
	if b.opts.ClassifyContainer != nil && b.bindsAsContainer(structField.Type) {
		classification = b.opts.ClassifyContainer(fieldAddr)
	}

	switch classification.Kind {
	case container.KindCommand:
		return b.processCommandField(structField, fieldAddr, classification)
	case container.KindHelpCommand, container.KindVersionCommand, container.KindCompletionCommand:
		return b.fieldContextError(structField.Name, b.processBuiltinCommand(structField, classification))
	case container.KindConfigFile:
		return b.fieldContextError(structField.Name, b.processConfigFileField(structField, fieldAddr))
	case container.KindFeatures:
		err := FeaturesRequiresEnableError()
		if b.opts.ProcessFeatures != nil {
			err = b.opts.ProcessFeatures(b, structField, fieldAddr, classification)
		}

		return b.fieldContextError(structField.Name, err)
	case container.KindDashArgs:
		return b.processDashArgsField(structField, fieldAddr)
	case container.KindRawArgs:
		return b.processRawArgsField(structField, fieldAddr)
	case container.KindFlag, container.KindCounter:
		return b.processFlagField(structField, fieldAddr, classification)
	case container.KindArg:
		return b.processArgField(structField, fieldAddr, classification)
	default:
		// A plain field inside an embedded struct, named by its selector path,
		// gets no tag check.
		if strings.Contains(structField.Name, ".") {
			return nil
		}

		fieldTagKeys := FieldTagKeys(fieldTagSpecsForField(structField.Type))

		return b.fieldContextError(structField.Name, ValidateNonContainerFieldTags(structField.Tag, fieldTagKeys, ValidationOptions{AllowedTags: b.opts.AllowedTags}))
	}
}

// processUnexportedField validates the struct tags of the command struct's
// blank (_) fields, which accept no CONGA tags. Every other unexported field
// is ignored, as is a blank field inside an embedded struct, whose name is a
// selector path.
func (b *schemaBuilder) processUnexportedField(structField reflect.StructField) error {
	if structField.Name != "_" {
		return nil
	}

	if err := b.validateFieldTags(structField, "blank field", nil); err != nil {
		return b.fieldContextError(structField.Name, err)
	}

	return nil
}

// processCommandField validates and builds a subcommand container field.
func (b *schemaBuilder) processCommandField(structField reflect.StructField, commandHandle any, classification container.Classification) error {
	if err := b.validateFieldTags(structField, "subcommand", userCommandTagCandidates); err != nil {
		return b.fieldContextError(structField.Name, err)
	}

	return b.processSubcommand(structField, commandHandle, classification.Target)
}

// validateTrailingCollectorField validates a DashArgs/RawArgs field and parses
// the help, bootstrap, and predictor tags shared by both collector kinds. It
// also enforces the one-collector-per-kind invariant: firstFieldName carries
// the already declared collector's struct field, and a second declaration of
// the same kind is rejected.
func (b *schemaBuilder) validateTrailingCollectorField(structField reflect.StructField, role, containerName, firstFieldName string) (trailingCollector, error) {
	if err := b.validateFieldTags(structField, role, dashRawTagCandidates); err != nil {
		return trailingCollector{}, b.fieldContextError(structField.Name, err)
	}

	if firstFieldName != "" {
		return trailingCollector{}, b.fieldContextError(structField.Name, ContainerAlreadyDeclaredError(containerName, firstFieldName))
	}

	// validateFieldTags has already rejected every {{...}} reference, since a
	// collector provides no variable values, so this resolves escapes; the
	// error check matches the flag path, which also interpolates after
	// validating.
	helpText, _, err := interpolateHelp(structField.Tag.Get("help"), helpVarValues{})
	if err != nil {
		return trailingCollector{}, b.fieldContextError(structField.Name, err)
	}

	bootstrap, err := parseBootstrapTag(structField.Tag, "", &b.opts)
	if err != nil {
		return trailingCollector{}, b.fieldContextError(structField.Name, err)
	}

	predictorSpec, err := parseTrailingArgsPredictor(structField.Tag, &b.opts)
	if err != nil {
		return trailingCollector{}, b.fieldContextError(structField.Name, err)
	}

	return trailingCollector{
		help:      helpText,
		bootstrap: bootstrap,
		predictor: predictorSpec,
	}, nil
}

// processDashArgsField validates and stores the '--' trailing-arguments
// collector field.
func (b *schemaBuilder) processDashArgsField(structField reflect.StructField, handle any) error {
	collector, err := b.validateTrailingCollectorField(structField, "dash args", "DashArgs", b.dashArgsField)
	if err != nil {
		return err
	}

	b.dashArgsField = structField.Name

	b.cmd.DashArgs = &DashArgs{
		Name:      cmp.Or(structField.Tag.Get("name"), "[-- <args...>]"),
		Help:      collector.help,
		Predictor: collector.predictor,
		Bootstrap: collector.bootstrap,
		Handle:    handle,
	}

	return nil
}

// processRawArgsField validates and stores the raw trailing-tokens collector
// field.
func (b *schemaBuilder) processRawArgsField(structField reflect.StructField, handle any) error {
	collector, err := b.validateTrailingCollectorField(structField, "raw args", "RawArgs", b.rawArgsField)
	if err != nil {
		return err
	}

	b.rawArgsField = structField.Name

	b.cmd.RawArgs = &RawArgs{
		Name:      cmp.Or(structField.Tag.Get("name"), "[args...]"),
		Help:      collector.help,
		Predictor: collector.predictor,
		Bootstrap: collector.bootstrap,
		Handle:    handle,
	}

	return nil
}

// validateTrailingGrammar enforces the deterministic RawArgs boundary after
// every field has been processed, so declaration order is irrelevant. It names
// the first declared command field in the conflict diagnostic.
func (b *schemaBuilder) validateTrailingGrammar() error {
	if b.cmd.RawArgs == nil {
		return nil
	}

	args := make([]TrailingArgGrammar, 0, len(b.cmd.Args))
	for _, arg := range b.cmd.Args {
		args = append(args, TrailingArgGrammar{
			Name:     arg.Name,
			Required: arg.Required,
			IsSlice:  arg.IsSlice,
			IsMap:    arg.IsMap,
		})
	}

	err := ValidateTrailingGrammar(TrailingGrammar{
		HasRawArgs:   true,
		CommandField: b.firstCommandField,
		Args:         args,
	})

	return b.fieldContextError(b.rawArgsField, err)
}

// validateBranchGrammar enforces the branch/leaf invariant after every field
// has been processed: a command with positional arguments may not declare user
// subcommands, so ancestor positionals can never shift a routed leaf's
// positional indexes or its RawArgs boundary. Built-in help, version, and
// completion commands do not count as branching.
func (b *schemaBuilder) validateBranchGrammar() error {
	err := ValidateBranchGrammar(BranchGrammar{
		PositionalField: b.firstArgField,
		SubcommandField: b.firstSubcommandField,
	})

	return b.fieldContextError(b.firstSubcommandField, err)
}

// fieldContextError attaches the owning struct and field to a schema-build
// error, returning nil unchanged.
func (b *schemaBuilder) fieldContextError(fieldName string, err error) error {
	return WithOwner(err, b.cmd.StructName, fieldName)
}

func (b *schemaBuilder) processFlagField(structField reflect.StructField, flagHandle any, classification container.Classification) error {
	tagSpecs := fieldTagSpecsForField(extractGenericType(structField.Type))

	return b.processContainerField(structField, "flag", flagTagCandidates, tagSpecs, func(fieldTags FieldTags) error {
		return b.processFlag(structField, flagHandle, classification, fieldTags)
	})
}

func (b *schemaBuilder) processArgField(structField reflect.StructField, argHandle any, classification container.Classification) error {
	tagSpecs := fieldTagSpecsForField(extractGenericType(structField.Type))

	return b.processContainerField(structField, "positional argument", argTagCandidates, tagSpecs, func(fieldTags FieldTags) error {
		return b.processArg(structField, argHandle, classification, fieldTags)
	})
}

// processContainerField is the shared skeleton of flag and positional-argument
// field processing: tag validation (with the field's domain-type tag keys
// merged into the strict candidates), custom field-tag parsing, and delegation
// to the container-specific processor, attributed to the owning struct and field.
func (b *schemaBuilder) processContainerField(structField reflect.StructField, role string, tagCandidates []string, tagSpecs []TagSpec, process func(FieldTags) error) error {
	candidates := tagCandidates
	if len(tagSpecs) > 0 {
		candidates = slices.Concat(tagCandidates, FieldTagKeys(tagSpecs))
	}

	if err := b.validateFieldTags(structField, role, candidates); err != nil {
		return b.fieldContextError(structField.Name, err)
	}

	fieldTags, err := ParseFieldTags(structField.Tag, tagSpecs)
	if err != nil {
		return b.fieldContextError(structField.Name, err)
	}

	if err := process(fieldTags); err != nil {
		return b.fieldContextError(structField.Name, err)
	}

	return nil
}

// validateValueType runs the caller's value-type check on a declared flag or
// positional argument type; a nil hook accepts every type.
func (b *schemaBuilder) validateValueType(innerType reflect.Type) error {
	if b.opts.ValidateValueType == nil {
		return nil
	}

	return b.opts.ValidateValueType(innerType)
}

// validateValueTarget runs the shared value-type tag checks
// (ValidateValueTarget) on a flag or positional argument. Only the enum rule
// reads PathSubject, so fields without an enum tag skip computing it.
func (b *schemaBuilder) validateValueTarget(structField reflect.StructField, innerType reflect.Type) error {
	var target ValueTarget

	if hasTag(structField.Tag, "enum") {
		target.PathSubject = b.pathSubject(innerType)
	}

	if isMapCollection(innerType) {
		target.IsMap = true
		target.MapKeyIsString = innerType.Key().Kind() == reflect.String
		target.MapKeyType = innerType.Key().String()
	}

	return ValidateValueTarget(structField.Tag, target)
}

// pathSubject returns the display name of the path type a flag or positional
// argument holds, or "". A slice collection resolves to its element and one
// pointer layer is unwrapped, so []*conga.File names conga.File. Path types
// are the ones Options.IsPathType reports and the FileFilterable,
// DirFilterable and PathFilterable implementations (value or pointer
// receiver). Maps resolve to "": they cannot declare enum at all.
func (b *schemaBuilder) pathSubject(innerType reflect.Type) string {
	if innerType == nil || isMapCollection(innerType) {
		return ""
	}

	elemType := innerType
	if IsCollection(elemType) {
		elemType = elemType.Elem()
	}

	if elemType.Kind() == reflect.Pointer {
		elemType = elemType.Elem()
	}

	if b.opts.IsPathType != nil && b.opts.IsPathType(elemType) {
		return elemType.String()
	}

	if isFilterableType(elemType) {
		return elemType.String()
	}

	return ""
}

type descriptionMethod interface{ Description() string }

type examplesMethod interface{ Examples() string }

type summaryMethod interface{ Summary() string }

type helpFooterMethod interface{ HelpFooter() string }

type deprecatedMethod interface{ Deprecated() string }

type builtinCommandKind int

type flagCollisionTracker struct {
	seenNames    map[string]string
	seenShorts   map[rune]string
	builtins     map[string]builtinFlagReservation
	negatedNames map[string]negatedFlagReservation
}

func newFlagCollisionTracker() *flagCollisionTracker {
	return &flagCollisionTracker{
		seenNames:    make(map[string]string),
		seenShorts:   make(map[rune]string),
		builtins:     make(map[string]builtinFlagReservation),
		negatedNames: make(map[string]negatedFlagReservation),
	}
}

func (t *flagCollisionTracker) CheckAndAdd(flagSpec *Flag, fieldName string) error {
	if err := t.checkName(FlagNameDeclaration(flagSpec.Name), flagSpec.Name); err != nil {
		return err
	}

	t.seenNames[flagSpec.Name] = fieldName

	for _, alias := range flagSpec.Aliases {
		if err := t.checkName(FlagAliasDeclaration(alias), alias); err != nil {
			return err
		}

		t.seenNames[alias] = fieldName
	}

	if flagSpec.Short != 0 {
		if prevField, ok := t.seenShorts[flagSpec.Short]; ok {
			return DuplicateFlagError(ShortFlagDeclaration(flagSpec.Short), prevField)
		}

		t.seenShorts[flagSpec.Short] = fieldName
	}

	if CanNegate(flagSpec) {
		for _, spelling := range append([]string{flagSpec.Name}, flagSpec.Aliases...) {
			negatedName := "no-" + spelling

			// Another negatable flag reserving the same spelling would
			// have declared the positive spelling, which checkName rejects
			// above, so only a literal flag can hold it already.
			if prevField, ok := t.seenNames[negatedName]; ok {
				return DuplicateFlagError(FlagNameDeclaration(negatedName), prevField)
			}

			t.negatedNames[negatedName] = negatedFlagReservation{
				owner:        FlagOwner{Field: fieldName},
				positiveName: spelling,
			}
		}
	}

	return nil
}

// reserveBuiltin claims a built-in flag's long name, so a user flag or alias
// spelling it is rejected naming the built-in.
func (t *flagCollisionTracker) reserveBuiltin(name string, reservation builtinFlagReservation) {
	t.builtins[name] = reservation
}

// checkName reports a collision of name, spelled as declaration, with a
// built-in flag or with a field already declared on the command.
func (t *flagCollisionTracker) checkName(declaration FlagDeclaration, name string) error {
	if reservation, ok := t.builtins[name]; ok {
		note := "already declared by the built-in --" + name + " flag"
		if reservation.enabledBy != "" {
			note += ", enabled by " + reservation.enabledBy
		}

		return schemaErrorf("duplicate %s", declaration).withNote(note).withHint(reservation.hint)
	}

	if prevField, ok := t.seenNames[name]; ok {
		return DuplicateFlagError(declaration, prevField)
	}

	if reservation, ok := t.negatedNames[name]; ok {
		return NegatedFlagReservationError(declaration, reservation.owner.Field, reservation.positiveName)
	}

	return nil
}

// negatedFlagReservation records a "no-<spelling>" reservation a negatable
// flag holds: owner declared it, as the negation of positiveName. On the
// flag's own command only owner.Field is set.
type negatedFlagReservation struct {
	owner        FlagOwner
	positiveName string
}

// builtinFlagReservation describes how a built-in flag that reserves a name
// is reported when a user flag spells that name: enabledBy names the builder
// call that turns an opt-in built-in on, and hint is the action that frees the
// name.
type builtinFlagReservation struct {
	enabledBy string
	hint      string
}

// descendantScope holds the flag spellings declared on a command's
// ancestors: long names and aliases, short runes, and the "no-<spelling>"
// reservations of negatable flags.
type descendantScope struct {
	names   map[string]FlagOwner
	shorts  map[rune]FlagOwner
	negated map[string]negatedFlagReservation
}

func newDescendantScope() descendantScope {
	return descendantScope{
		names:   make(map[string]FlagOwner),
		shorts:  make(map[rune]FlagOwner),
		negated: make(map[string]negatedFlagReservation),
	}
}

// clone returns a copy the caller can extend for one branch.
func (s descendantScope) clone() descendantScope {
	return descendantScope{
		names:   maps.Clone(s.names),
		shorts:  maps.Clone(s.shorts),
		negated: maps.Clone(s.negated),
	}
}

// add records every command-line spelling cmd declares.
func (s descendantScope) add(cmd *Command) {
	for _, flagSpec := range cmd.Flags {
		if flagSpec.NoCLI {
			continue
		}

		owner := flagOwnerOf(flagSpec)

		s.names[flagSpec.Name] = owner
		for _, alias := range flagSpec.Aliases {
			s.names[alias] = owner
		}

		if flagSpec.Short != 0 {
			s.shorts[flagSpec.Short] = owner
		}

		if CanNegate(flagSpec) {
			for _, spelling := range append([]string{flagSpec.Name}, flagSpec.Aliases...) {
				s.negated["no-"+spelling] = negatedFlagReservation{
					owner:        owner,
					positiveName: spelling,
				}
			}
		}
	}
}

// checkFlag reports a spelling of flagSpec, declared on cmd, that an
// ancestor already declares or reserves.
func (s descendantScope) checkFlag(cmd *Command, flagSpec *Flag) error {
	descendant := flagOwnerOf(flagSpec)

	if ancestor, ok := s.names[flagSpec.Name]; ok && cmd.IsVersionCmd && flagSpec.EngineOwned && flagSpec.Name == VersionJSONFlagName {
		return VersionJSONShadowError(descendant, ancestor)
	}

	if err := s.checkLong(descendant, FlagNameDeclaration(flagSpec.Name), flagSpec.Name); err != nil {
		return err
	}

	for _, alias := range flagSpec.Aliases {
		if err := s.checkLong(descendant, FlagAliasDeclaration(alias), alias); err != nil {
			return err
		}
	}

	if flagSpec.Short != 0 {
		if ancestor, ok := s.shorts[flagSpec.Short]; ok {
			return AncestorShadowError(descendant, ShortFlagDeclaration(flagSpec.Short), ancestor)
		}
	}

	if !CanNegate(flagSpec) {
		return nil
	}

	// An ancestor reservation of the same "no-" spelling would mean the
	// ancestor declares the positive spelling, which the checks above
	// reject, so only a literal ancestor flag can hold it.
	for _, spelling := range append([]string{flagSpec.Name}, flagSpec.Aliases...) {
		negatedName := "no-" + spelling

		if ancestor, ok := s.names[negatedName]; ok {
			return AncestorShadowError(descendant, FlagNameDeclaration(negatedName), ancestor)
		}
	}

	return nil
}

// checkLong reports a long name or alias that an ancestor declares literally
// or reserves as the negation of a negatable flag.
func (s descendantScope) checkLong(descendant FlagOwner, declaration FlagDeclaration, name string) error {
	if ancestor, ok := s.names[name]; ok {
		return AncestorShadowError(descendant, declaration, ancestor)
	}

	if reservation, ok := s.negated[name]; ok {
		return AncestorNegatedFlagReservationError(descendant, declaration, reservation.owner, reservation.positiveName)
	}

	return nil
}

// configKeyClaim records one flag's config key claim in declaration order so
// nested and duplicate checks can compare a command's flags against its
// ancestors' claims without sharing state between siblings.
type configKeyClaim struct {
	subject string
	key     string
	tagged  bool
}

// configKeySection records a subcommand's config section key and display name.
type configKeySection struct {
	name string
	key  string
}

// validateConfigSettings enforces the app-level configuration settings against
// the built schema: cascading merge mode loads multiple configuration files,
// so a declared root config-file flag must accept multiple values
// (multi:"true") to report every merged file; apps without a root config-file
// field cascade without one.
func validateConfigSettings(root *Command, _ Options) error {
	if root.ConfigSettings.Explicit != "" {
		if len(root.ConfigSettings.Tier) > 0 || root.ConfigSettings.Cascading {
			return ConfigExplicitConflictError()
		}
	}

	if !root.ConfigSettings.Cascading || root.ConfigFileFlag == nil || root.ConfigFileFlag.IsSlice {
		return nil
	}

	return CascadingRequiresMultiError(root.ConfigFileFlag.Name)
}

// implements reports whether target satisfies the interface type T.
func implements[T any](target any) bool {
	_, ok := target.(T)

	return ok
}

// applyCommandMethodGuardrails rejects lifecycle methods that conflict with the
// struct-tag/flat-API conventions and populates subcommand help details from the
// Description()/Examples() methods where allowed. The root command must configure
// its metadata through app.Description()/app.HelpFooter()/app.Deprecated()/app.Examples(),
// while subcommands read Description()/Examples() from their struct and declare the
// 1-line synopsis and deprecation notice through struct tags.
func applyCommandMethodGuardrails(target any, cmd *Command, structName string, isRoot bool) error {
	if isRoot {
		return guardRootCommandMethods(target, structName)
	}

	return guardSubcommandMethods(target, cmd, structName)
}

func guardRootCommandMethods(target any, structName string) error {
	for _, guard := range rootCommandMethodGuards {
		if guard.rejects(target) {
			return schemaErrorf("root command struct %s must not implement %s", structName, guard.method).withHint(guard.hint)
		}
	}

	return nil
}

func guardSubcommandMethods(target any, cmd *Command, structName string) error {
	if _, ok := target.(summaryMethod); ok {
		return schemaErrorf("subcommand struct %s must not implement Summary()", structName).
			withHint(`declare the 1-line synopsis via the summary:"..." struct tag`)
	}

	if _, ok := target.(deprecatedMethod); ok {
		return schemaErrorf("subcommand struct %s must not implement Deprecated()", structName).
			withHint(`declare the deprecation notice via the deprecated:"..." struct tag`)
	}

	if _, ok := target.(helpFooterMethod); ok {
		return schemaErrorf("subcommand struct %s must not implement HelpFooter()", structName).
			withHint("configure the footer via app.HelpFooter()")
	}

	if m, ok := target.(descriptionMethod); ok {
		if desc := strings.TrimSpace(m.Description()); desc != "" {
			cmd.Description = desc
		}
	}

	if m, ok := target.(examplesMethod); ok {
		if examples := strings.TrimSpace(m.Examples()); examples != "" {
			cmd.Examples = examples
		}
	}

	return nil
}

// validateAncestorFlagUniqueness rejects flags whose name, alias, or short rune
// collides with a flag declared on an ancestor command. Because the binder
// resolves each flag to a single spec across the full command chain
// (leaf wins), a shadowed ancestor flag would silently keep its default, so
// the collision is a developer setup mistake rather than a runtime choice.
// Sibling branches are checked independently since they never share a chain.
// Engine-synthesized flags take part like declared flags, including the
// built-in version command's --json selector and a CLI-exposed Features
// container. A NoCLI flag is exempt because it never appears on the command
// line: a hidden Features container must not reserve its derived name.
func validateAncestorFlagUniqueness(root *Command) error {
	for _, subcommand := range root.Subcommands {
		scope := newDescendantScope()
		scope.add(root)

		if err := checkDescendantFlags(subcommand, scope); err != nil {
			return err
		}
	}

	return nil
}

// validateBuiltinShortPair rejects two equal built-in runes: the binder
// registers --help first, so the --version rune would be dropped while both
// flag rows still advertise it. User-declared collisions are reported with
// struct/field context by schemaBuilder.checkBuiltinShortConflict.
func validateBuiltinShortPair(root *Command) error {
	if root.HelpShort == 0 || root.HelpShort != root.VersionShort || root.DisableHelp || !root.VersionFlagVisible(true) {
		return nil
	}

	return BuiltinShortPairError(root.HelpShort)
}

func checkDescendantFlags(cmd *Command, ancestors descendantScope) error {
	for _, flagSpec := range cmd.Flags {
		if flagSpec.NoCLI {
			continue
		}

		if err := ancestors.checkFlag(cmd, flagSpec); err != nil {
			return err
		}
	}

	branch := ancestors.clone()
	branch.add(cmd)

	for _, subcommand := range cmd.Subcommands {
		if err := checkDescendantFlags(subcommand, branch); err != nil {
			return err
		}
	}

	return nil
}

// flagOwnerOf names the declaration of flagSpec for shadowing
// diagnostics.
func flagOwnerOf(flagSpec *Flag) FlagOwner {
	return FlagOwner{Struct: flagSpec.StructName, Field: flagSpec.FieldName}
}

func validateConfigKeyOverlaps(command *Command, chain []*Command, ancestors []configKeyClaim) error {
	sections := commandConfigSections(command, chain)
	seen := make([]configKeyClaim, len(ancestors), len(ancestors)+len(command.Flags))
	copy(seen, ancestors)

	for _, flagSpec := range command.Flags {
		if flagSpec.ConfigKey == "-" {
			continue
		}

		claim := configKeyClaim{
			subject: configKeySubject(flagSpec, command.FeatureFlag),
			key:     ConfigKeyPath(flagSpec, chain),
			tagged:  flagSpec.ConfigKey != "",
		}

		for _, section := range sections {
			if claim.key == section.key || configKeyNested(claim, section.key) {
				return configKeyOverlapError("command %q: %s (config key %q) collides with subcommand %q", command.Name, claim.subject, claim.key, section.name)
			}
		}

		for _, prior := range seen {
			if claim.key == prior.key {
				return configKeyOverlapError("command %q: %s collides with %s: both read config key %q", command.Name, claim.subject, prior.subject, claim.key)
			}

			if configKeyNested(claim, prior.key) || configKeyNested(prior, claim.key) {
				return configKeyOverlapError("command %q: %s (config key %q) collides with %s (config key %q)", command.Name, claim.subject, claim.key, prior.subject, prior.key)
			}
		}

		seen = append(seen, claim)
	}

	for _, subcommand := range command.Subcommands {
		subChain := append(slices.Clip(chain), subcommand)
		if err := validateConfigKeyOverlaps(subcommand, subChain, seen); err != nil {
			return err
		}
	}

	return nil
}

func commandConfigSections(command *Command, chain []*Command) []configKeySection {
	keyCase := chain[0].ConfigSettings.KeyCase

	var prefix string

	if len(chain) > 1 {
		parts := make([]string, 0, len(chain)-1)
		for _, ancestor := range chain[1:] {
			parts = append(parts, keyCase.Apply(ancestor.Name))
		}

		prefix = strings.Join(parts, ".") + "."
	}

	sections := make([]configKeySection, 0, len(command.Subcommands)+1)
	for _, subcommand := range command.Subcommands {
		sections = append(sections, configKeySection{
			name: subcommand.Name,
			key:  prefix + keyCase.Apply(subcommand.Name),
		})
	}

	// mountCompletionSubcommand mounts "completion" after spec.Build returns.
	if len(chain) == 1 && !command.DisableCompletion && command.HasUserSubcommands() && !command.HasCompletionCommand() {
		sections = append(sections, configKeySection{
			name: "completion",
			key:  "completion",
		})
	}

	return sections
}

func configKeyNested(inner configKeyClaim, outerKey string) bool {
	return inner.tagged && strings.HasPrefix(inner.key, outerKey+".")
}

func configKeySubject(flagSpec *Flag, featureFlag *Flag) string {
	if flagSpec == featureFlag && flagSpec.NoCLI {
		return "the Features container"
	}

	return "flag --" + flagSpec.Name
}

func configKeyOverlapError(format string, args ...any) error {
	return schemaErrorf(format, args...).
		withNote("ambiguous in config files").
		withHint(`use another config tag, or config:"-" to keep it out of config files`)
}

func extractConfigFileHelp(tag reflect.StructTag, isMulti bool) string {
	if helpText := tag.Get("help"); helpText != "" {
		return helpText
	}

	if isMulti {
		return "Path to config file(s)"
	}

	return "Path to config file"
}

func extractConfigFilePlaceholder(tag reflect.StructTag) string {
	if placeholder := tag.Get("placeholder"); placeholder != "" {
		return placeholder
	}

	return "PATH"
}

// buildInternal builds the command for target. anonymousName names the command
// in schema errors when target's struct type is anonymous.
func buildInternal(target any, defaultName, anonymousName string, isRoot bool, opts Options) (*Command, error) {
	value := reflect.ValueOf(target)
	if value.Kind() != reflect.Pointer || value.Elem().Kind() != reflect.Struct {
		return nil, schemaErrorf("target must be a pointer to a struct, got %T", target)
	}

	structValue := value.Elem()

	builder, err := newSchemaBuilder(target, defaultName, anonymousName, structValue, isRoot, opts)
	if err != nil {
		return nil, err
	}

	if err := builder.processFields(structValue, ""); err != nil {
		return nil, err
	}

	if singleMemberGroups := builder.groupCensus.SingleMemberGroups(); len(singleMemberGroups) > 0 {
		group := singleMemberGroups[0]

		return nil, builder.fieldContextError(
			group.Attribution,
			SingleMemberGroupError(group.Kind, group.Group, group.FlagName, group.Suggestion),
		)
	}

	if err := builder.validateBranchGrammar(); err != nil {
		return nil, err
	}

	if err := builder.validateTrailingGrammar(); err != nil {
		return nil, err
	}

	return builder.cmd, nil
}

func validateDisallowedTags(tag reflect.StructTag, keys []string, role string) error {
	if slices.Contains(keys, "required") {
		return schemaError(`tag "required" is not supported`).withHint("use conga.RequiredFlag[T] or conga.RequiredArg[T] instead")
	}

	if role == "config file flag" {
		if _, ok := tag.Lookup("default"); ok {
			return schemaError(`tag "default" is not supported on config-file flags`).
				withHint(`declare search locations with app.ConfigOptions(conga.ConfigPaths(...)) or conga.ConfigExplicit(...), or show an example value with placeholder:"..."`)
		}
	}

	if _, ok := tag.Lookup("help"); ok {
		if role == "subcommand" {
			return schemaError(`tag "help" is not supported on Command[T]`).withHint(`use "summary" for the 1-line synopsis`)
		}

		if strings.HasSuffix(role, " command") {
			return schemaError(`tag "help" is not supported on built-in command fields`).withHint(`use "summary" for the 1-line synopsis`)
		}
	}

	return nil
}

func validateTagCandidates(keys []string, role string, candidates []string, allowedTags []string) error {
	for _, key := range keys {
		if slices.Contains(candidates, key) || isAllowedForeignTag(key) || slices.Contains(allowedTags, key) {
			continue
		}

		if key == "predictor" && role == "config file flag" {
			return schemaErrorf("tag %q is invalid on %s", key, role).withNote("config file flags always complete file paths")
		}

		if isAnyCongaTag(key) {
			return schemaErrorf("tag %q is invalid on %s", key, role).withNotef("tag %q is only valid on %s", key, validContextDescription(key))
		}

		suggestion := findClosestTagSuggestion(key, candidates, allowedTags)
		if suggestion != "" {
			return schemaErrorf("unknown struct tag %q", key).withHint(levenshtein.QuotedHint(suggestion))
		}

		return schemaErrorf("unknown struct tag %q", key).withHintf("use app.AllowTags(%q) to permit external tags", key)
	}

	return nil
}

// leafFieldName returns the Go name of a field that processFields renamed to
// its selector path. Go field names cannot contain a dot.
func leafFieldName(structField reflect.StructField) string {
	return structField.Name[strings.LastIndexByte(structField.Name, '.')+1:]
}

// pointee returns the element type of a pointer type, and any other type as is.
func pointee(t reflect.Type) reflect.Type {
	if t.Kind() == reflect.Pointer {
		return t.Elem()
	}

	return t
}
