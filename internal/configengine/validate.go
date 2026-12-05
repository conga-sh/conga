package configengine

import (
	"cmp"
	"encoding"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/conga-sh/conga/internal/casing"
	"github.com/conga-sh/conga/internal/cond"
	"github.com/conga-sh/conga/internal/configdata"
	"github.com/conga-sh/conga/internal/levenshtein"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/internal/stringx"
)

// ValidateDocument validates one programmatic configuration document entry
// against the Command AST and populates dest with the resolved values, exactly
// as a decoded file entry is validated. rawMap holds one top-level document
// key in the decoder output shape (a scalar, a slice, or a nested map for
// sections and map flags); origin labels the value's provenance in stored
// values and validation errors, and may be any free-form application-supplied
// source label. scope optionally names a region within origin.
func ValidateDocument(rawMap map[string]any, cmd *spec.Command, dest *configdata.Data, origin, scope string) error {
	validator := newDocumentValidator(cmd, dest, origin, scope)
	validator.document = true

	return validator.command("", rawMap, cmd)
}

// documentValidator validates one decoded document (a config file or one
// programmatic document entry) against the Command AST.
//
// Every flag has exactly one config key, matched byte for byte: its config
// tag as written, or its name in the app's key case when it has none.
// Subcommand sections and feature keys follow the key case too. Flag and subcommand aliases
// never match, and neither does another spelling or letter case. A dotted tag
// (`db.host`) is matched only as nested sections (`host` inside `db`), so a
// literal "db.host" key is unknown. Each flag is therefore reachable through
// one path, and a decoded map cannot set it twice. Keys are visited sorted so
// the first reported error is stable when a document holds several bad keys.
type documentValidator struct {
	dest    *configdata.Data
	origin  string
	scope   string
	keyCase spec.KeyCase

	// chain runs from the root command to the command being validated. It
	// names the key a value error reports (spec.ConfigKeyPath).
	chain []*spec.Command

	// document reports that origin is the label of a programmatic document.
	// Otherwise it is a file path.
	document bool
}

// newDocumentValidator builds a validator for one document; root carries the
// app-level key case.
func newDocumentValidator(root *spec.Command, dest *configdata.Data, origin, scope string) *documentValidator {
	if origin == "" {
		scope = ""
	}

	return &documentValidator{
		dest:    dest,
		origin:  origin,
		scope:   scope,
		keyCase: root.ConfigSettings.KeyCase,
		chain:   []*spec.Command{root},
	}
}

// keyErrorf builds a strict-validation error whose origin line names the
// config file, or the document label with its scope.
func (v *documentValidator) keyErrorf(format string, args ...any) *configError {
	return newKeyConfigError(v.value("").OriginText(), fmt.Sprintf(format, args...))
}

// sectionShapeError rejects a value that is not a map where a section is
// expected. kind is "subcommand" or "namespace".
func (v *documentValidator) sectionShapeError(keyPath, kind, name string, value any) *configError {
	return v.shapeErrorf(keyPath, "%s %q takes a section, but got %s", kind, name, sectionShape(value))
}

// nullItemError rejects a null item. subject names the flag or section and
// position is the item's 1-based position.
func (v *documentValidator) nullItemError(keyPath, subject string, position int) *configError {
	return v.shapeErrorf(keyPath, "%s item %d is null", subject, position)
}

// shapeErrorf builds a strict-validation error about the value at keyPath,
// whose origin line names that config key and the file or document label.
func (v *documentValidator) shapeErrorf(keyPath, format string, args ...any) *configError {
	return newKeyConfigError(v.value("").KeyOriginText(keyPath), fmt.Sprintf(format, args...))
}

// value builds the stored value for raw with the document's origin.
func (v *documentValidator) value(raw string) configdata.Value {
	return configdata.Value{Raw: raw, Origin: v.origin, Scope: v.scope, Document: v.document}
}

// listValue builds the stored value for the items of a list with the
// document's origin.
func (v *documentValidator) listValue(items []string) configdata.Value {
	stored := v.value("")
	stored.List = true
	stored.Items = items

	return stored
}

// sectionKeyPath returns the key path of a section or key under the command
// being validated, as the document spells it: the owning commands' section
// names in the key case, then segments.
func (v *documentValidator) sectionKeyPath(segments ...string) string {
	path := make([]string, 0, len(v.chain)+len(segments))

	for _, cmd := range v.chain[1:] {
		path = append(path, v.keyCase.Apply(cmd.Name))
	}

	return strings.Join(append(path, segments...), ".")
}

// command validates one command's section; prefix is the command's section
// path.
func (v *documentValidator) command(prefix string, rawMap map[string]any, cmd *spec.Command) error {
	for _, key := range slices.Sorted(maps.Keys(rawMap)) {
		if err := v.commandEntry(prefix, key, rawMap[key], cmd); err != nil {
			return err
		}
	}

	return nil
}

func (v *documentValidator) commandEntry(prefix, key string, value any, cmd *spec.Command) error {
	if nestedMap, isMap := asSection(value); isMap {
		return v.nestedSection(prefix, key, nestedMap, cmd)
	}

	if flag := findFlag(cmd, prefix, []string{key}, v.keyCase); flag != nil {
		if flag.ConfigKey == "-" {
			return v.excludedKeyError(key, cmd.Name)
		}

		return v.store(prefix, cmd, flag, value)
	}

	if value != nil {
		if subcommand := findSubcommand(cmd, key, v.keyCase); subcommand != nil {
			return v.sectionShapeError(v.sectionKeyPath(key), "subcommand", subcommand.Name, value)
		}

		if section := []string{key}; hasFlagUnder(cmd, prefix, section) {
			return v.namespaceShapeError(prefix, section, value)
		}
	}

	return v.keyErrorf("unknown key %q in command %q", key, cmd.Name).
		withHint(suggestionHint(cmd, prefix, nil, key, v.keyCase))
}

func (v *documentValidator) nestedSection(prefix, key string, nestedMap map[string]any, cmd *spec.Command) error {
	if subcommand := findSubcommand(cmd, key, v.keyCase); subcommand != nil {
		v.chain = append(v.chain, subcommand)
		err := v.command(joinConfigPath(prefix, subcommand.Name), nestedMap, subcommand)
		v.chain = v.chain[:len(v.chain)-1]

		return err
	}

	flag := findFlag(cmd, prefix, []string{key}, v.keyCase)
	section := []string{key}

	if flag != nil && (flag.IsMap || !hasFlagUnder(cmd, prefix, section)) {
		if flag.ConfigKey == "-" {
			return v.excludedKeyError(key, cmd.Name)
		}

		return v.store(prefix, cmd, flag, nestedMap)
	}

	if hasFlagUnder(cmd, prefix, section) {
		return v.namespace(prefix, section, nestedMap, cmd)
	}

	return v.keyErrorf("unknown section %q in command %q", key, cmd.Name).
		withHint(suggestionHint(cmd, prefix, nil, key, v.keyCase))
}

// namespace validates a section that groups dotted config tags (`db` for
// `config:"db.host"`). A key inside it matches only a flag whose tag is the
// section path plus that key, so `[db] port` cannot reach a root `--port`.
func (v *documentValidator) namespace(cmdPrefix string, section []string, rawMap map[string]any, cmd *spec.Command) error {
	displayNamespace := joinConfigPath(cmdPrefix, strings.Join(section, "."))

	for _, key := range slices.Sorted(maps.Keys(rawMap)) {
		value := rawMap[key]
		path := append(slices.Clone(section), key)

		flag := findFlag(cmd, cmdPrefix, path, v.keyCase)

		// A nested map goes to the map flag at a dotted config tag, which
		// consumes the section itself (the check order of nestedSection: map
		// flag before namespace recursion). Every other nested map gets
		// nestedSection's checks.
		if nestedMap, isMap := asSection(value); isMap {
			if flag != nil && flag.IsMap {
				if err := v.store(cmdPrefix, cmd, flag, nestedMap); err != nil {
					return err
				}

				continue
			}

			if err := v.namespaceSection(cmdPrefix, section, key, nestedMap, flag, cmd); err != nil {
				return err
			}

			continue
		}

		if flag != nil {
			if err := v.store(cmdPrefix, cmd, flag, value); err != nil {
				return err
			}

			continue
		}

		if value != nil && hasFlagUnder(cmd, cmdPrefix, path) {
			return v.namespaceShapeError(cmdPrefix, path, value)
		}

		return v.keyErrorf("unknown key %q in namespace %q", key, displayNamespace).
			withHint(suggestionHint(cmd, cmdPrefix, section, key, v.keyCase))
	}

	return nil
}

// namespaceShapeError rejects a list or a scalar addressed at the namespace
// section path, which holds flags and takes a map. The message names the
// canonical path. The origin names the key path as the document spells it.
func (v *documentValidator) namespaceShapeError(cmdPrefix string, path []string, value any) error {
	name := joinConfigPath(cmdPrefix, strings.Join(path, "."))

	return v.sectionShapeError(v.sectionKeyPath(strings.Join(path, ".")), "namespace", name, value)
}

// store records one config value for a flag under every bindable config key.
// A scalar is stringified. A list is stored as its items, each as written. Both
// replace whatever an earlier file stored. Map flags contribute structured
// per-key entries so cascading files merge key by key at load time. A list or
// map for a single value, a map for a list, and a list or null item fail. cmd
// is the command declaring flag.
func (v *documentValidator) store(prefix string, cmd *spec.Command, flag *spec.Flag, value any) error {
	storageKeys := flagConfigKeys(prefix, flag)

	if flag.IsMap {
		entries := v.dest.EnsureMap(storageKeys)

		return v.storeMapEntries(cmd, flag, value, entries)
	}

	stored, err := v.flagValue(flag, value)
	if err != nil {
		return err
	}

	for _, storageKey := range storageKeys {
		v.dest.SetScalarValue(storageKey, stored)
	}

	return nil
}

// flagValue builds the stored value of a scalar, slice or counter flag from
// the document's value, checking its shape against the flag.
func (v *documentValidator) flagValue(flag *spec.Flag, value any) (configdata.Value, error) {
	keyPath := spec.ConfigKeyPath(flag, v.chain)
	items, isList := asList(value)
	_, isMap := asSection(value)

	switch {
	case flag.IsSlice && isMap:
		return configdata.Value{}, v.shapeErrorf(keyPath, "flag --%s takes a list, but got a map", flag.Name)
	case flag.IsSlice && isList:
		stored := make([]string, len(items))

		for i, item := range items {
			if item == nil {
				return configdata.Value{}, v.nullItemError(keyPath, "flag --"+flag.Name, i+1)
			}

			if shape := shapeOf(item); shape != "" {
				return configdata.Value{}, v.shapeErrorf(keyPath, "flag --%s takes one %s per item, but item %d is a %s", flag.Name, spec.FlagTypeNoun(flag), i+1, shape)
			}

			stored[i] = stringx.Stringify(item)
		}

		return v.listValue(stored), nil
	case isList || isMap:
		return configdata.Value{}, v.shapeErrorf(keyPath, "flag --%s takes one %s, but got a %s", flag.Name, spec.FlagTypeNoun(flag), shapeOf(value))
	default:
		return v.value(stringx.Stringify(value)), nil
	}
}

// storeMapEntries records a map flag's entries from a nested map, a list of
// key=value tokens, or one separated string.
func (v *documentValidator) storeMapEntries(cmd *spec.Command, flag *spec.Flag, value any, entries map[string]configdata.Value) error {
	if nestedMap, isMap := asSection(value); isMap {
		for _, key := range slices.Sorted(maps.Keys(nestedMap)) {
			if err := v.storeMapEntry(cmd, flag, key, nestedMap[key], entries); err != nil {
				return err
			}
		}

		return nil
	}

	var tokens []string

	if items, isList := asList(value); isList {
		for i, item := range items {
			if err := v.checkMapToken(cmd, flag, i+1, item); err != nil {
				return err
			}

			tokens = append(tokens, stringx.Stringify(item))
		}
	} else {
		tokens = strings.Split(stringx.Stringify(value), cmp.Or(flag.Sep, ","))
	}

	for _, token := range tokens {
		if err := v.storeFlatMapToken(cmd, flag, token, entries); err != nil {
			return err
		}
	}

	return nil
}

// checkMapToken rejects a null, list or map item in a map flag's list of
// KEY=VALUE tokens. position is the item's 1-based position.
func (v *documentValidator) checkMapToken(cmd *spec.Command, flag *spec.Flag, position int, item any) error {
	shape := shapeOf(item)
	if item != nil && shape == "" {
		return nil
	}

	subject := "flag --" + flag.Name
	if flag == cmd.FeatureFlag {
		subject = fmt.Sprintf("section %q", featuresSection(cmd, flag))
	}

	keyPath := spec.ConfigKeyPath(flag, v.chain)

	if item == nil {
		return v.nullItemError(keyPath, subject, position)
	}

	return v.shapeErrorf(keyPath, "%s takes KEY=VALUE items, but item %d is a %s", subject, position, shape)
}

// storeFlatMapToken parses one flat key=value token into entries, recording
// tokens without a separator or key as malformed pairs so binding surfaces
// them with config attribution. Each token is one pair: a value containing
// the flag's sep is never re-split.
func (v *documentValidator) storeFlatMapToken(cmd *spec.Command, flag *spec.Flag, token string, entries map[string]configdata.Value) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}

	key, value, ok := strings.Cut(token, "=")

	key = strings.TrimSpace(key)
	if !ok || key == "" {
		entries[""] = v.value(token)

		return nil
	}

	return v.storeMapEntry(cmd, flag, key, strings.TrimSpace(value), entries)
}

// storeMapEntry records one map entry. In the features section a key must be
// a declared feature name spelled in the app's key case; another spelling of
// a declared feature is an unknown key naming the expected one, and the
// entry is stored under the canonical feature name the binder reads. Names
// that match no feature pass through for the binder to reject. A list or map
// value fails, for a feature and for any other map flag.
func (v *documentValidator) storeMapEntry(cmd *spec.Command, flag *spec.Flag, key string, value any, entries map[string]configdata.Value) error {
	shape := shapeOf(value)

	if flag == cmd.FeatureFlag {
		canonical, err := v.featureEntryKey(cmd, flag, key, shape)
		if err != nil {
			return err
		}

		key = canonical
	} else if shape != "" {
		return v.shapeErrorf(spec.ConfigKeyPath(flag, v.chain), "flag --%s takes one %s per entry, but entry %q is a %s", flag.Name, spec.FlagTypeNoun(flag), key, shape)
	}

	entries[key] = v.value(stringx.Stringify(value))

	return nil
}

// featureEntryKey validates one features-section entry key and shape and
// returns the key to store: the declared feature's canonical name, or the key
// as written when it matches no feature.
func (v *documentValidator) featureEntryKey(cmd *spec.Command, flag *spec.Flag, key, shape string) (string, error) {
	feature := cmd.FindFeature(casing.Kebab(key))
	if feature == nil {
		return key, nil
	}

	section := featuresSection(cmd, flag)

	if expected := v.keyCase.Apply(feature.Name); key != expected {
		return "", v.keyErrorf("unknown key %q in section %q", key, section).
			withHint(levenshtein.QuotedHint(expected))
	}

	if shape != "" {
		return "", v.shapeErrorf(section+"."+key, "feature %q takes one %s, but got a %s", feature.Name, featureNoun(feature), shape)
	}

	return feature.Name, nil
}

// namespaceSection validates a nested map at key inside the namespace section,
// mirroring nestedSection for a map that no map flag consumes.
func (v *documentValidator) namespaceSection(cmdPrefix string, section []string, key string, nestedMap map[string]any, flag *spec.Flag, cmd *spec.Command) error {
	displayNamespace := joinConfigPath(cmdPrefix, strings.Join(section, "."))
	path := append(slices.Clone(section), key)

	if hasFlagUnder(cmd, cmdPrefix, path) {
		return v.namespace(cmdPrefix, path, nestedMap, cmd)
	}

	if flag != nil {
		return v.store(cmdPrefix, cmd, flag, nestedMap)
	}

	return v.keyErrorf("unknown section %q in namespace %q", key, displayNamespace).
		withHint(suggestionHint(cmd, cmdPrefix, section, key, v.keyCase))
}

// excludedKeyError rejects a configuration entry addressed at a
// flag excluded from config files, the strict-validation counterpart of the
// binder's refusal to read such keys.
func (v *documentValidator) excludedKeyError(key, commandName string) error {
	return v.keyErrorf("key %q is excluded from config files in command %q", key, commandName)
}

// featuresSection returns the config key path of the features section.
func featuresSection(cmd *spec.Command, flag *spec.Flag) string {
	return spec.ConfigKeyPath(flag, []*spec.Command{cmd})
}

// featureNoun names the type of one feature's value in a shape error.
func featureNoun(feature *spec.FeatureField) string {
	switch {
	case feature.IsInt && feature.IsUnsigned:
		return "unsigned integer"
	case feature.IsInt:
		return "integer"
	default:
		return "boolean"
	}
}

// validateCommandConfig validates raw parsed configuration data against the
// Command AST and populates dest with the resolved values. Unknown keys or
// sections trigger strict configError failures.
func validateCommandConfig(rawMap map[string]any, cmd *spec.Command, dest *configdata.Data, origin string) error {
	return newDocumentValidator(cmd, dest, origin, "").command("", rawMap, cmd)
}

// relativeConfigPath returns a flag's config tag, relative to the command's
// section path cmdPrefix, split into its section segments; nil when the flag
// has no tag or is excluded. A tag that already starts with the command path
// names it absolutely, matching the binder's storage keys in flagConfigKeys.
func relativeConfigPath(cmdPrefix string, flag *spec.Flag) []string {
	if flag.ConfigKey == "" || flag.ConfigKey == "-" {
		return nil
	}

	configKey := flag.ConfigKey
	if cmdPrefix != "" {
		configKey = strings.TrimPrefix(configKey, cmdPrefix+".")
	}

	return strings.Split(configKey, ".")
}

// hasFlagUnder reports whether a flag's config tag lies strictly below the
// section path.
func hasFlagUnder(cmd *spec.Command, cmdPrefix string, section []string) bool {
	return slices.ContainsFunc(cmd.Flags, func(flag *spec.Flag) bool {
		path := relativeConfigPath(cmdPrefix, flag)

		return len(path) > len(section) && slices.Equal(path[:len(section)], section)
	})
}

// findFlag resolves a key path within the command (one key at the command
// level, or a section path plus key inside a namespace) to the flag it sets.
// A flag with a config tag matches only that tag; a flag without one matches
// only its name in the key case, at the command level. Excluded flags
// (`config:"-"`) match their name so the caller can report the exclusion.
func findFlag(cmd *spec.Command, cmdPrefix string, path []string, keyCase spec.KeyCase) *spec.Flag {
	for _, flag := range cmd.Flags {
		if flag.IsConfigFile {
			continue
		}

		if configPath := relativeConfigPath(cmdPrefix, flag); configPath != nil {
			if slices.Equal(configPath, path) {
				return flag
			}

			continue
		}

		if len(path) == 1 && path[0] == keyCase.Apply(flag.Name) {
			return flag
		}
	}

	return nil
}

func findSubcommand(cmd *spec.Command, key string, keyCase spec.KeyCase) *spec.Command {
	for _, subcommand := range cmd.Subcommands {
		if keyCase.Apply(subcommand.Name) == key {
			return subcommand
		}
	}

	return nil
}

func joinConfigPath(prefix, key string) string {
	return cond.If(prefix != "", prefix+"."+key, key)
}

// flagConfigKeys returns the bindable config keys a flag's stored value is
// written to: the explicit config tag (namespaced under the command path for
// subcommand flags so it cannot collide with an ancestor flag sharing the
// same config key), the flag's canonical dotted path, and the bare flag name
// for root-owned flags. Keys are deduplicated so a value or contribution is
// stored once per distinct key.
func flagConfigKeys(prefix string, flag *spec.Flag) []string {
	var keys []string

	addKey := func(key string) {
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}

	if flag.ConfigKey != "" && flag.ConfigKey != "-" {
		configKey := flag.ConfigKey
		if prefix != "" && !strings.HasPrefix(flag.ConfigKey, prefix+".") {
			configKey = prefix + "." + flag.ConfigKey
		}

		addKey(configKey)
	}

	canonicalKey := cond.If(prefix != "", prefix+"."+flag.Name, flag.Name)
	addKey(canonicalKey)

	return keys
}

// asSection reports whether value is a map, which names a section or a map
// flag's entries, and returns it with its keys stringified. A map that renders
// itself (an encoding.TextMarshaler or fmt.Stringer, itself or through its
// pointer) is a scalar.
func asSection(value any) (map[string]any, bool) {
	if section, ok := value.(map[string]any); ok {
		return section, true
	}

	reflected := reflect.ValueOf(value)
	if !reflected.IsValid() || reflected.Kind() != reflect.Map || rendersItself(reflected.Type()) {
		return nil, false
	}

	section := make(map[string]any, reflected.Len())

	for iterator := reflected.MapRange(); iterator.Next(); {
		section[stringx.Stringify(iterator.Key().Interface())] = iterator.Value().Interface()
	}

	return section, true
}

// asList reports whether value is a list and returns its items. Any slice is
// one except a byte slice and a slice that renders itself (an
// encoding.TextMarshaler or fmt.Stringer, itself or through its pointer, such
// as net.IP), which are scalars.
func asList(value any) ([]any, bool) {
	switch typed := value.(type) {
	case []any:
		return typed, true
	case []string:
		return slicex.Map(typed, func(item string) any { return item }), true
	}

	reflected := reflect.ValueOf(value)
	if !reflected.IsValid() || reflected.Kind() != reflect.Slice ||
		reflected.Type().Elem().Kind() == reflect.Uint8 || rendersItself(reflected.Type()) {
		return nil, false
	}

	items := make([]any, reflected.Len())
	for i := range items {
		items[i] = reflected.Index(i).Interface()
	}

	return items, true
}

// rendersItself reports whether a value of valueType renders as text through
// encoding.TextMarshaler or fmt.Stringer, on the type or its pointer, which is
// how internal/stringx stringifies it.
func rendersItself(valueType reflect.Type) bool {
	pointerType := reflect.PointerTo(valueType)
	textMarshaler := reflect.TypeFor[encoding.TextMarshaler]()
	stringer := reflect.TypeFor[fmt.Stringer]()

	return valueType.Implements(textMarshaler) || pointerType.Implements(textMarshaler) ||
		valueType.Implements(stringer) || pointerType.Implements(stringer)
}

// shapeOf names the shape of a value that is not a scalar: "list", "map", or ""
// for a scalar or null.
func shapeOf(value any) string {
	if _, isList := asList(value); isList {
		return "list"
	}

	if _, isMap := asSection(value); isMap {
		return "map"
	}

	return ""
}

// sectionShape names what a section received instead of a map, for a message:
// "a list" or "a single value".
func sectionShape(value any) string {
	if _, isList := asList(value); isList {
		return "a list"
	}

	return "a single value"
}

// findClosestSuggestion offers the closest valid key for an unknown one.
// Inside a namespace (section non-empty) the candidates are the next segment
// of each config tag under it; at the command level they are each flag's
// first key segment (its name, or the first segment of its tag) and the
// subcommand names.
func findClosestSuggestion(cmd *spec.Command, cmdPrefix string, section []string, key string, keyCase spec.KeyCase) string {
	var candidates []string

	for _, flag := range cmd.Flags {
		if flag.ConfigKey == "-" || flag.IsConfigFile {
			continue
		}

		path := relativeConfigPath(cmdPrefix, flag)
		if path == nil {
			path = []string{keyCase.Apply(flag.Name)}
		}

		if len(path) > len(section) && slices.Equal(path[:len(section)], section) {
			candidates = append(candidates, path[len(section)])
		}
	}

	if len(section) == 0 {
		for _, subcommand := range cmd.Subcommands {
			candidates = append(candidates, keyCase.Apply(subcommand.Name))
		}
	}

	// A key that is itself valid (a null for a section) is never its own
	// suggestion.
	candidates = slices.DeleteFunc(candidates, func(candidate string) bool { return candidate == key })

	return levenshtein.SuggestFor(key, candidates)
}

func suggestionHint(cmd *spec.Command, cmdPrefix string, section []string, key string, keyCase spec.KeyCase) string {
	return levenshtein.QuotedHint(findClosestSuggestion(cmd, cmdPrefix, section, key, keyCase))
}
