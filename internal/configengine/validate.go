package configengine

import (
	"fmt"
	"slices"
	"strings"

	"github.com/conga-sh/conga/decoder"
	"github.com/conga-sh/conga/internal/casing"
	"github.com/conga-sh/conga/internal/coerce"
	"github.com/conga-sh/conga/internal/cond"
	"github.com/conga-sh/conga/internal/configdata"
	"github.com/conga-sh/conga/internal/levenshtein"
	"github.com/conga-sh/conga/internal/spec"
)

// ValidateDocument validates one programmatic configuration document entry
// against the Command AST and populates dest with the resolved values, exactly
// as a decoded file entry is validated. object holds one top-level document
// key (a scalar, a list, or a nested object for sections and map flags);
// origin labels the value's provenance in stored values and validation errors,
// and may be any free-form application-supplied source label. scope optionally
// names a region within origin.
func ValidateDocument(object *decoder.Object, cmd *spec.Command, dest *configdata.Data, origin, scope string) error {
	validator := newDocumentValidator(cmd, dest, origin, scope)
	validator.document = true

	return validator.command("", object, cmd)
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
// one path, and a decoded object cannot set it twice. Entries are visited in
// the order the document declares them, so the first reported error is the
// first bad key or value in the file.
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
// config file, or the document label with its scope, and the key's position.
func (v *documentValidator) keyErrorf(keyPos decoder.Pos, format string, args ...any) *configError {
	var noValuePos decoder.Pos

	origin := v.value("", keyPos, noValuePos).OriginText()

	return newKeyConfigError(origin, fmt.Sprintf(format, args...))
}

// sectionShapeError rejects a value that is not an object where a section is
// expected. kind is "subcommand" or "namespace".
func (v *documentValidator) sectionShapeError(keyPath, kind, name string, entry decoder.Entry) *configError {
	shape := "a single value"
	if entry.Value.Kind() == decoder.KindList {
		shape = "a list"
	}

	return v.shapeErrorf(keyPath, valuePos(entry), "%s %q takes a section, but got %s", kind, name, shape)
}

// nullItemError rejects a null item. subject names the flag or section,
// position is the item's 1-based position, and pos is where the item starts.
func (v *documentValidator) nullItemError(keyPath, subject string, position int, pos decoder.Pos) *configError {
	return v.shapeErrorf(keyPath, pos, "%s item %d is null", subject, position)
}

// shapeErrorf builds a strict-validation error about the value at keyPath,
// whose origin line names that config key, the file or document label, and
// the value's position.
func (v *documentValidator) shapeErrorf(keyPath string, pos decoder.Pos, format string, args ...any) *configError {
	var noKeyPos decoder.Pos

	origin := v.value("", noKeyPos, pos).KeyOriginText(keyPath)

	return newKeyConfigError(origin, fmt.Sprintf(format, args...))
}

// value builds the stored value for raw with the document's origin and the
// positions of the key and the value.
func (v *documentValidator) value(raw string, keyPos, valuePos decoder.Pos) configdata.Value {
	return configdata.Value{
		Raw:       raw,
		Origin:    v.origin,
		Scope:     v.scope,
		Document:  v.document,
		Line:      valuePos.Line,
		Column:    valuePos.Column,
		KeyLine:   keyPos.Line,
		KeyColumn: keyPos.Column,
	}
}

// entryValue builds the stored value for raw from the entry it came from.
func (v *documentValidator) entryValue(raw string, entry decoder.Entry) configdata.Value {
	return v.value(raw, entry.KeyPos, valuePos(entry))
}

// listValue builds the stored value for the items of a list entry with the
// document's origin.
func (v *documentValidator) listValue(items []string, entry decoder.Entry) configdata.Value {
	stored := v.entryValue("", entry)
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

// duplicateError returns the error for a key an object repeats, or nil. keyPath
// is the dotted path of the object's section, and "" for the document root.
func (v *documentValidator) duplicateError(keyPath string, object *decoder.Object) error {
	repeat, hasRepeat := object.Duplicate()
	if !hasRepeat {
		return nil
	}

	key := repeat.Key
	if keyPath != "" {
		key = keyPath + "." + key
	}

	failure := v.keyErrorf(repeat.Pos, "duplicate key %q", key)
	if repeat.FirstPos.Valid() {
		return failure.withNote("first declared at " + repeat.FirstPos.String())
	}

	return failure
}

// command validates one command's section; prefix is the command's section
// path.
func (v *documentValidator) command(prefix string, object *decoder.Object, cmd *spec.Command) error {
	if err := v.duplicateError(v.sectionKeyPath(), object); err != nil {
		return err
	}

	for _, entry := range object.Entries() {
		if err := v.commandEntry(prefix, entry, cmd); err != nil {
			return err
		}
	}

	return nil
}

func (v *documentValidator) commandEntry(prefix string, entry decoder.Entry, cmd *spec.Command) error {
	key := entry.Key

	if entry.Value.Kind() == decoder.KindObject {
		return v.nestedSection(prefix, entry, cmd)
	}

	if flag := findFlag(cmd, prefix, []string{key}, v.keyCase); flag != nil {
		if flag.ConfigKey == "-" {
			return v.excludedKeyError(entry, cmd.Name)
		}

		return v.store(prefix, cmd, flag, entry)
	}

	if entry.Value.Kind() != decoder.KindNull {
		if subcommand := findSubcommand(cmd, key, v.keyCase); subcommand != nil {
			return v.sectionShapeError(v.sectionKeyPath(key), "subcommand", subcommand.Name, entry)
		}

		if section := []string{key}; hasFlagUnder(cmd, prefix, section) {
			return v.namespaceShapeError(prefix, section, entry)
		}
	}

	return v.keyErrorf(entry.KeyPos, "unknown key %q in command %q", key, cmd.Name).
		withHint(suggestionHint(cmd, prefix, nil, key, v.keyCase))
}

func (v *documentValidator) nestedSection(prefix string, entry decoder.Entry, cmd *spec.Command) error {
	key := entry.Key

	if subcommand := findSubcommand(cmd, key, v.keyCase); subcommand != nil {
		v.chain = append(v.chain, subcommand)
		err := v.command(joinConfigPath(prefix, subcommand.Name), entry.Value.Object(), subcommand)
		v.chain = v.chain[:len(v.chain)-1]

		return err
	}

	flag := findFlag(cmd, prefix, []string{key}, v.keyCase)
	section := []string{key}

	if flag != nil && (flag.IsMap || !hasFlagUnder(cmd, prefix, section)) {
		if flag.ConfigKey == "-" {
			return v.excludedKeyError(entry, cmd.Name)
		}

		return v.store(prefix, cmd, flag, entry)
	}

	if hasFlagUnder(cmd, prefix, section) {
		return v.namespace(prefix, section, entry.Value.Object(), cmd)
	}

	return v.keyErrorf(entry.KeyPos, "unknown section %q in command %q", key, cmd.Name).
		withHint(suggestionHint(cmd, prefix, nil, key, v.keyCase))
}

// namespace validates a section that groups dotted config tags (`db` for
// `config:"db.host"`). A key inside it matches only a flag whose tag is the
// section path plus that key, so `[db] port` cannot reach a root `--port`.
func (v *documentValidator) namespace(cmdPrefix string, section []string, object *decoder.Object, cmd *spec.Command) error {
	displayNamespace := joinConfigPath(cmdPrefix, strings.Join(section, "."))

	if err := v.duplicateError(v.sectionKeyPath(section...), object); err != nil {
		return err
	}

	for _, entry := range object.Entries() {
		path := append(slices.Clone(section), entry.Key)

		flag := findFlag(cmd, cmdPrefix, path, v.keyCase)

		// A nested object goes to the map flag at a dotted config tag, which
		// consumes the section itself (the check order of nestedSection: map
		// flag before namespace recursion). Every other nested object gets
		// nestedSection's checks.
		if entry.Value.Kind() == decoder.KindObject {
			if flag != nil && flag.IsMap {
				if err := v.store(cmdPrefix, cmd, flag, entry); err != nil {
					return err
				}

				continue
			}

			if err := v.namespaceSection(cmdPrefix, section, entry, flag, cmd); err != nil {
				return err
			}

			continue
		}

		if flag != nil {
			if err := v.store(cmdPrefix, cmd, flag, entry); err != nil {
				return err
			}

			continue
		}

		if entry.Value.Kind() != decoder.KindNull && hasFlagUnder(cmd, cmdPrefix, path) {
			return v.namespaceShapeError(cmdPrefix, path, entry)
		}

		return v.keyErrorf(entry.KeyPos, "unknown key %q in namespace %q", entry.Key, displayNamespace).
			withHint(suggestionHint(cmd, cmdPrefix, section, entry.Key, v.keyCase))
	}

	return nil
}

// namespaceShapeError rejects a list or a scalar addressed at the namespace
// section path, which holds flags and takes an object. The message names the
// canonical path. The origin names the key path as the document spells it.
func (v *documentValidator) namespaceShapeError(cmdPrefix string, path []string, entry decoder.Entry) error {
	name := joinConfigPath(cmdPrefix, strings.Join(path, "."))

	return v.sectionShapeError(v.sectionKeyPath(strings.Join(path, ".")), "namespace", name, entry)
}

// store records one config value for a flag under every bindable config key.
// A scalar is stored as its text. A list is stored as its items, each as
// written. Both replace whatever an earlier file stored. Map flags contribute
// structured per-key entries so cascading files merge key by key at load time.
// A list or object for a single value, an object for a list, and a list or
// null item fail. cmd is the command declaring flag.
func (v *documentValidator) store(prefix string, cmd *spec.Command, flag *spec.Flag, entry decoder.Entry) error {
	storageKeys := flagConfigKeys(prefix, flag)

	if flag.IsMap {
		entries := v.dest.EnsureMap(storageKeys)

		return v.storeMapEntries(cmd, flag, entry, entries)
	}

	stored, err := v.flagValue(flag, entry)
	if err != nil {
		return err
	}

	for _, storageKey := range storageKeys {
		v.dest.SetScalarValue(storageKey, stored)
	}

	return nil
}

// flagValue builds the stored value of a scalar, slice or counter flag from
// the document's entry, checking its shape against the flag.
func (v *documentValidator) flagValue(flag *spec.Flag, entry decoder.Entry) (configdata.Value, error) {
	keyPath := spec.ConfigKeyPath(flag, v.chain)
	value := entry.Value
	pos := valuePos(entry)
	kind := value.Kind()

	switch {
	case flag.IsSlice && kind == decoder.KindObject:
		return configdata.Value{}, v.shapeErrorf(keyPath, pos, "flag --%s takes a list, but got a map", flag.Name)
	case flag.IsSlice && kind == decoder.KindList:
		items := value.Items()
		stored := make([]string, len(items))

		for i, item := range items {
			itemPos := effectivePos(item.Pos(), pos)

			if item.Kind() == decoder.KindNull {
				return configdata.Value{}, v.nullItemError(keyPath, "flag --"+flag.Name, i+1, itemPos)
			}

			if shape := shapeOf(item); shape != "" {
				return configdata.Value{}, v.shapeErrorf(keyPath, itemPos, "flag --%s takes one %s per item, but item %d is a %s", flag.Name, spec.FlagTypeNoun(flag), i+1, shape)
			}

			stored[i] = item.Text()
		}

		return v.listValue(stored, entry), nil
	case kind == decoder.KindList || kind == decoder.KindObject:
		return configdata.Value{}, v.shapeErrorf(keyPath, pos, "flag --%s takes one %s, but got a %s", flag.Name, spec.FlagTypeNoun(flag), shapeOf(value))
	default:
		return v.entryValue(value.Text(), entry), nil
	}
}

// storeMapEntries records a map flag's entries from a nested object, a list of
// key=value tokens, or one separated string. A null is skipped.
func (v *documentValidator) storeMapEntries(cmd *spec.Command, flag *spec.Flag, entry decoder.Entry, entries map[string]configdata.Value) error {
	value := entry.Value
	keyPath := spec.ConfigKeyPath(flag, v.chain)

	switch value.Kind() {
	case decoder.KindNull:
		return nil
	case decoder.KindObject:
		nested := value.Object()

		if err := v.duplicateError(keyPath, nested); err != nil {
			return err
		}

		for _, nestedEntry := range nested.Entries() {
			if err := v.storeMapEntry(cmd, flag, nestedEntry, entries); err != nil {
				return err
			}
		}

		return nil
	case decoder.KindList:
		for i, item := range value.Items() {
			if err := v.checkMapToken(cmd, flag, i+1, item, valuePos(entry)); err != nil {
				return err
			}

			itemPos := effectivePos(item.Pos(), valuePos(entry))

			if strings.TrimSpace(item.Text()) == "" {
				return v.shapeErrorf(keyPath, itemPos, "%s item %d is empty", mapSubject(cmd, flag), i+1)
			}

			if err := v.storeMapTokens(cmd, flag, item.Text(), "none", entry, itemPos, entries); err != nil {
				return err
			}
		}

		return nil
	default:
		return v.storeMapTokens(cmd, flag, value.Text(), flag.Sep, entry, valuePos(entry), entries)
	}
}

// storeMapTokens parses text, split by sep, into key=value pairs and records
// each one. Each pair is stored as a string at pos, so a malformed token, an
// empty value or an empty item fails here with the position of the text.
func (v *documentValidator) storeMapTokens(cmd *spec.Command, flag *spec.Flag, text, sep string, entry decoder.Entry, pos decoder.Pos, entries map[string]configdata.Value) error {
	pairs, err := coerce.MapEntries([]string{text}, sep)
	if err != nil {
		return v.flagValueError(spec.ConfigKeyPath(flag, v.chain), cmd, flag, pos, err)
	}

	for _, pair := range pairs {
		pairEntry := decoder.Entry{Key: pair.Key, KeyPos: entry.KeyPos, Value: decoder.String(pair.Value).At(pos)}

		if err := v.storeMapEntry(cmd, flag, pairEntry, entries); err != nil {
			return err
		}
	}

	return nil
}

// checkMapToken rejects a null, list or object item in a map flag's list of
// KEY=VALUE tokens. position is the item's 1-based position and listPos is
// where the list starts.
func (v *documentValidator) checkMapToken(cmd *spec.Command, flag *spec.Flag, position int, item decoder.Value, listPos decoder.Pos) error {
	shape := shapeOf(item)
	if item.Kind() != decoder.KindNull && shape == "" {
		return nil
	}

	subject := mapSubject(cmd, flag)
	keyPath := spec.ConfigKeyPath(flag, v.chain)
	itemPos := effectivePos(item.Pos(), listPos)

	if item.Kind() == decoder.KindNull {
		return v.nullItemError(keyPath, subject, position, itemPos)
	}

	return v.shapeErrorf(keyPath, itemPos, "%s takes KEY=VALUE items, but item %d is a %s", subject, position, shape)
}

// flagValueError reports err, a failure to split or parse a map flag's value,
// at pos, naming the flag or the features section. err stays the cause, so
// its note comes through.
func (v *documentValidator) flagValueError(keyPath string, cmd *spec.Command, flag *spec.Flag, pos decoder.Pos, err error) *configError {
	failure := v.shapeErrorf(keyPath, pos, "%s for %s", err, mapSubject(cmd, flag))
	failure.cause = err

	return failure
}

// storeMapEntry records one map entry. In the features section a key must be
// a declared feature name spelled in the app's key case; another spelling of
// a declared feature is an unknown key naming the expected one, and the
// entry is stored under the canonical feature name the binder reads. Names
// that match no feature pass through for the binder to reject. A list or
// object value fails, for a feature and for any other map flag.
func (v *documentValidator) storeMapEntry(cmd *spec.Command, flag *spec.Flag, entry decoder.Entry, entries map[string]configdata.Value) error {
	if strings.TrimSpace(entry.Key) == "" {
		err := coerce.EmptyKeyError("=" + entry.Value.Text())

		return v.flagValueError(spec.ConfigKeyPath(flag, v.chain), cmd, flag, entry.KeyPos, err)
	}

	shape := shapeOf(entry.Value)
	key := entry.Key

	if flag == cmd.FeatureFlag {
		canonical, err := v.featureEntryKey(cmd, flag, entry, shape)
		if err != nil {
			return err
		}

		key = canonical
	} else if shape != "" {
		return v.shapeErrorf(spec.ConfigKeyPath(flag, v.chain), valuePos(entry), "flag --%s takes one %s per entry, but entry %q is a %s", flag.Name, spec.FlagTypeNoun(flag), key, shape)
	}

	entries[key] = v.entryValue(entry.Value.Text(), entry)

	return nil
}

// featureEntryKey validates one features-section entry key and shape and
// returns the key to store: the declared feature's canonical name, or the key
// as written when it matches no feature.
func (v *documentValidator) featureEntryKey(cmd *spec.Command, flag *spec.Flag, entry decoder.Entry, shape string) (string, error) {
	key := entry.Key

	feature := cmd.FindFeature(casing.Kebab(key))
	if feature == nil {
		return key, nil
	}

	section := featuresSection(cmd, flag)

	if expected := v.keyCase.Apply(feature.Name); key != expected {
		return "", v.keyErrorf(entry.KeyPos, "unknown key %q in section %q", key, section).
			withHint(levenshtein.QuotedHint(expected))
	}

	if shape != "" {
		return "", v.shapeErrorf(section+"."+key, valuePos(entry), "feature %q takes one %s, but got a %s", feature.Name, featureNoun(feature), shape)
	}

	return feature.Name, nil
}

// namespaceSection validates a nested object at entry inside the namespace
// section, mirroring nestedSection for an object that no map flag consumes.
func (v *documentValidator) namespaceSection(cmdPrefix string, section []string, entry decoder.Entry, flag *spec.Flag, cmd *spec.Command) error {
	displayNamespace := joinConfigPath(cmdPrefix, strings.Join(section, "."))
	path := append(slices.Clone(section), entry.Key)

	if hasFlagUnder(cmd, cmdPrefix, path) {
		return v.namespace(cmdPrefix, path, entry.Value.Object(), cmd)
	}

	if flag != nil {
		return v.store(cmdPrefix, cmd, flag, entry)
	}

	return v.keyErrorf(entry.KeyPos, "unknown section %q in namespace %q", entry.Key, displayNamespace).
		withHint(suggestionHint(cmd, cmdPrefix, section, entry.Key, v.keyCase))
}

// excludedKeyError rejects a configuration entry addressed at a
// flag excluded from config files, the strict-validation counterpart of the
// binder's refusal to read such keys.
func (v *documentValidator) excludedKeyError(entry decoder.Entry, commandName string) error {
	return v.keyErrorf(entry.KeyPos, "key %q is excluded from config files in command %q", entry.Key, commandName)
}

// mapSubject names what a map flag's config error is about: the flag, or the
// features section for the synthesized feature map.
func mapSubject(cmd *spec.Command, flag *spec.Flag) string {
	if flag == cmd.FeatureFlag {
		return fmt.Sprintf("section %q", featuresSection(cmd, flag))
	}

	return "flag --" + flag.Name
}

// effectivePos returns the position of a value, or fallback when the decoder
// recorded none for it.
func effectivePos(valuePos, fallback decoder.Pos) decoder.Pos {
	return cond.If(valuePos.Valid(), valuePos, fallback)
}

// valuePos returns where an entry's value starts, falling back to its key.
func valuePos(entry decoder.Entry) decoder.Pos {
	return effectivePos(entry.Value.Pos(), entry.KeyPos)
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

// validateCommandConfig validates parsed configuration data against the
// Command AST and populates dest with the resolved values. Unknown keys or
// sections trigger strict configError failures. A nil object is empty.
func validateCommandConfig(object *decoder.Object, cmd *spec.Command, dest *configdata.Data, origin string) error {
	return newDocumentValidator(cmd, dest, origin, "").command("", object, cmd)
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

// shapeOf names the shape of a value that is not a scalar: "list", "map", or ""
// for a scalar or null.
func shapeOf(value decoder.Value) string {
	switch value.Kind() {
	case decoder.KindList:
		return "list"
	case decoder.KindObject:
		return "map"
	default:
		return ""
	}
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
