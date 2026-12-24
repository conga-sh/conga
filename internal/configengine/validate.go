package configengine

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/conga-sh/conga/decoder"
	"github.com/conga-sh/conga/internal/casing"
	"github.com/conga-sh/conga/internal/coerce"
	"github.com/conga-sh/conga/internal/cond"
	"github.com/conga-sh/conga/internal/configdata"
	"github.com/conga-sh/conga/internal/levenshtein"
	"github.com/conga-sh/conga/internal/spec"
)

// ValidateDocument validates one programmatic configuration document call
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
// programmatic document call) against the Command AST.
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
	shape := cond.If(entry.Value.Kind() == decoder.KindList, "a list", "a single value")

	return v.shapeErrorf(keyPath, valuePos(entry), "%s %q takes a section, but got %s", kind, name, shape)
}

// invalidValueError rejects one value of a flag or feature: the command line's
// "invalid <noun> value" frame, with the shape or kind found in the file on
// the note. subject names the flag ("flag --port") or the feature
// ("feature \"tracing\"").
func (v *documentValidator) invalidValueError(keyPath string, pos decoder.Pos, noun, subject string) *configError {
	return v.shapeErrorf(keyPath, pos, "invalid %s value for %s", noun, subject)
}

// keyValuePairError rejects a value that cannot be a KEY=VALUE pair for a map
// flag or the features section.
func (v *documentValidator) keyValuePairError(keyPath string, pos decoder.Pos, subject string) *configError {
	return v.shapeErrorf(keyPath, pos, "invalid key-value pair for %s", subject)
}

// emptyValueError rejects a null, an empty map or an empty list where a value
// or a map of entries is expected.
func (v *documentValidator) emptyValueError(keyPath string, pos decoder.Pos, subject string) *configError {
	return v.shapeErrorf(keyPath, pos, "empty value for %s", subject)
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
		if flag.Bootstrap {
			return v.bootstrapKeyError(entry, flag)
		}

		if flag.ConfigKey == "-" {
			return v.excludedKeyError(entry, cmd.Name)
		}

		return v.store(prefix, cmd, flag, entry)
	}

	// An empty or null subcommand or namespace section binds nothing and is
	// accepted; any other null falls through to the unknown key below.
	if entry.Value.Kind() == decoder.KindNull {
		if findSubcommand(cmd, key, v.keyCase) != nil || hasFlagUnder(cmd, prefix, []string{key}) {
			return nil
		}
	} else {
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
		if flag.Bootstrap {
			return v.bootstrapKeyError(entry, flag)
		}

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

		if hasFlagUnder(cmd, cmdPrefix, path) {
			// A null namespace key binds nothing; continue so the sibling keys
			// of the namespace are still validated.
			if entry.Value.Kind() == decoder.KindNull {
				continue
			}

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
	dotted := strings.Join(path, ".")
	name := joinConfigPath(cmdPrefix, dotted)
	keyPath := v.sectionKeyPath(dotted)

	return v.sectionShapeError(keyPath, "namespace", name, entry)
}

// store records one config value for a flag under every bindable config key.
// A scalar is stored as its text. A list is stored as its items, each as
// written. Both replace whatever an earlier file stored. Map flags contribute
// structured per-key entries so cascading files merge key by key at load time.
// A null, an empty map or list for a map flag, a list or object for a single
// value, an object for a list, a null item, and a typed scalar a text field
// rejects (see textValueNoun) fail. cmd is the command declaring flag.
func (v *documentValidator) store(prefix string, cmd *spec.Command, flag *spec.Flag, entry decoder.Entry) error {
	storageKeys := flagConfigKeys(prefix, flag)

	if flag.IsMap {
		entries := v.dest.AddMap(storageKeys)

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
// the document's entry, checking its shape, kind and value type against the
// flag. A null fails (an empty value for a slice, an invalid value for any
// other flag); a list or object where one value is expected fails; so does a
// typed scalar a text field rejects (see textValueNoun).
func (v *documentValidator) flagValue(flag *spec.Flag, entry decoder.Entry) (configdata.Value, error) {
	keyPath := spec.ConfigKeyPath(flag, v.chain)
	value := entry.Value
	pos := valuePos(entry)
	kind := value.Kind()
	subject := "flag --" + flag.Name
	noun := spec.FlagTypeNoun(flag)

	switch {
	case kind == decoder.KindNull:
		if flag.IsSlice {
			return configdata.Value{}, v.emptyValueError(keyPath, pos, subject).withNote("got null")
		}

		return configdata.Value{}, v.invalidValueError(keyPath, pos, noun, subject).withNote("got null")
	case flag.IsSlice && kind == decoder.KindList:
		items := value.Items()
		stored := make([]string, len(items))

		for i, item := range items {
			itemPos := effectivePos(item.Pos(), pos)

			if failure := v.listItemError(flag, keyPath, subject, noun, i+1, item, itemPos); failure != nil {
				return configdata.Value{}, failure
			}

			stored[i] = item.Text()
		}

		return v.listValue(stored, entry), nil
	case kind == decoder.KindList || kind == decoder.KindObject:
		return configdata.Value{}, v.invalidValueError(keyPath, pos, noun, subject).withNote("got a " + shapeOf(value))
	default:
		if kindNoun := textValueNoun(flag, value, "a string"); kindNoun != "" {
			failure := v.invalidValueError(keyPath, pos, noun, subject).withNote("got " + kindNoun)

			return configdata.Value{}, failure.withHint(textValueHint(flag))
		}

		return v.entryValue(value.Text(), entry), nil
	}
}

// listItemError rejects one item of a slice flag's list: a null, a list or
// object, or a typed scalar a text item type rejects (see textValueNoun). nil
// means the item is acceptable.
func (v *documentValidator) listItemError(flag *spec.Flag, keyPath, subject, noun string, position int, item decoder.Value, itemPos decoder.Pos) *configError {
	switch {
	case item.Kind() == decoder.KindNull:
		return v.invalidValueError(keyPath, itemPos, noun, subject).withNote(fmt.Sprintf("item %d is null", position))
	case shapeOf(item) != "":
		note := fmt.Sprintf("item %d is a %s", position, shapeOf(item))

		return v.invalidValueError(keyPath, itemPos, noun, subject).withNote(note)
	}

	if kindNoun := textValueNoun(flag, item, "strings"); kindNoun != "" {
		return v.invalidValueError(keyPath, itemPos, noun, subject).
			withNote(fmt.Sprintf("item %d is %s", position, kindNoun)).
			withHint(textValueHint(flag))
	}

	return nil
}

// storeMapEntries records a map flag's entries from a nested object, a list of
// key=value tokens, or one separated string. A null, an empty map or an empty
// list contributes nothing, so it fails.
func (v *documentValidator) storeMapEntries(cmd *spec.Command, flag *spec.Flag, entry decoder.Entry, entries map[string]configdata.Value) error {
	value := entry.Value
	keyPath := spec.ConfigKeyPath(flag, v.chain)
	subject := mapSubject(cmd, flag)

	switch value.Kind() {
	case decoder.KindNull:
		return v.emptyValueError(keyPath, valuePos(entry), subject).withNote("got null")
	case decoder.KindObject:
		nested := value.Object()

		if err := v.duplicateError(keyPath, nested); err != nil {
			return err
		}

		if nested.Len() == 0 {
			return v.emptyValueError(keyPath, valuePos(entry), subject).
				withNote("a map merges with lower sources, so an empty map changes nothing")
		}

		for _, nestedEntry := range nested.Entries() {
			if err := v.storeMapEntry(cmd, flag, nestedEntry, entries); err != nil {
				return err
			}
		}

		return nil
	case decoder.KindList:
		items := value.Items()

		if len(items) == 0 {
			return v.emptyValueError(keyPath, valuePos(entry), subject).
				withNote("a map merges with lower sources, so [] changes nothing")
		}

		for i, item := range items {
			itemPos := effectivePos(item.Pos(), valuePos(entry))

			if err := v.checkMapToken(cmd, flag, i+1, item, itemPos); err != nil {
				return err
			}

			if strings.TrimSpace(item.Text()) == "" {
				return v.keyValuePairError(keyPath, itemPos, subject).withNote(fmt.Sprintf("item %d is empty", i+1))
			}

			if err := v.storeMapTokens(cmd, flag, item.Text(), "none", entry, itemPos, entries); err != nil {
				return err
			}
		}

		return nil
	default:
		if value.Kind() != decoder.KindString {
			return v.keyValuePairError(keyPath, valuePos(entry), subject).withNote("got " + scalarKindNoun(value))
		}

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
		pairEntry := decoder.Entry{
			Key:    pair.Key,
			KeyPos: entry.KeyPos,
			Value:  decoder.String(pair.Value).At(pos),
		}

		if err := v.storeMapEntry(cmd, flag, pairEntry, entries); err != nil {
			return err
		}
	}

	return nil
}

// checkMapToken rejects a null, list or object item, and a number, boolean or
// date item, in a map flag's list of KEY=VALUE tokens. position is the item's
// 1-based position and itemPos is its effective position.
func (v *documentValidator) checkMapToken(cmd *spec.Command, flag *spec.Flag, position int, item decoder.Value, itemPos decoder.Pos) error {
	subject := mapSubject(cmd, flag)
	keyPath := spec.ConfigKeyPath(flag, v.chain)

	switch {
	case item.Kind() == decoder.KindNull:
		return v.keyValuePairError(keyPath, itemPos, subject).withNote(fmt.Sprintf("item %d is null", position))
	case shapeOf(item) != "":
		note := fmt.Sprintf("item %d is a %s", position, shapeOf(item))

		return v.keyValuePairError(keyPath, itemPos, subject).withNote(note)
	}

	if kindNoun := scalarKindNoun(item); kindNoun != "" {
		return v.keyValuePairError(keyPath, itemPos, subject).withNote(fmt.Sprintf("item %d is %s", position, kindNoun))
	}

	return nil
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
// entry is stored under the canonical feature name the binder reads. A name
// that matches no feature fails as an unknown feature. A null, list or object
// value fails, and so does a typed scalar the entry type rejects (see
// textValueNoun): a plain string entry type rejects every typed scalar, and an
// entry type with its own parser takes a [decoder.KindNumber] or
// [decoder.KindBool] as written and rejects an integer, float or time, for a
// feature and for any other map flag. An empty or blank key fails as an
// invalid key for the flag, with the note that the key is empty.
func (v *documentValidator) storeMapEntry(cmd *spec.Command, flag *spec.Flag, entry decoder.Entry, entries map[string]configdata.Value) error {
	keyPath := spec.ConfigKeyPath(flag, v.chain)

	if strings.TrimSpace(entry.Key) == "" {
		keyNoun := spec.FriendlyTypeName(flag.TargetType.Key(), false)

		// The origin names the config key and points at the key itself, as on
		// main; there is no separate helper for this one call site.
		return v.shapeErrorf(keyPath, entry.KeyPos, "invalid %s key for %s", keyNoun, mapSubject(cmd, flag)).
			withNote("key is empty")
	}

	key := entry.Key
	shape := shapeOf(entry.Value)

	if flag == cmd.FeatureFlag {
		canonical, err := v.featureEntryKey(cmd, flag, entry, shape)
		if err != nil {
			return err
		}

		key = canonical
	} else {
		subject := "flag --" + flag.Name
		noun := spec.FlagTypeNoun(flag)

		switch {
		case entry.Value.Kind() == decoder.KindNull:
			return v.invalidValueError(keyPath, valuePos(entry), noun, subject).withNote(fmt.Sprintf("entry %q is null", key))
		case shape != "":
			return v.invalidValueError(keyPath, valuePos(entry), noun, subject).withNote(fmt.Sprintf("entry %q is a %s", key, shape))
		}

		if kindNoun := textValueNoun(flag, entry.Value, "a string"); kindNoun != "" {
			return v.invalidValueError(keyPath, valuePos(entry), noun, subject).
				withNote(fmt.Sprintf("entry %q is %s", key, kindNoun)).
				withHint(textValueHint(flag))
		}
	}

	entries[key] = v.entryValue(entry.Value.Text(), entry)

	return nil
}

// featureEntryKey validates one features-section entry key and value and
// returns the declared feature's canonical name, the key to store. A key that
// matches no feature is an unknown feature, reported before any value check.
// Its hint names a close declared name, if there is one, in the app's key case.
func (v *documentValidator) featureEntryKey(cmd *spec.Command, flag *spec.Flag, entry decoder.Entry, shape string) (string, error) {
	key := entry.Key

	section := featuresSection(cmd, flag)
	kebabKey := casing.Kebab(key)

	feature := cmd.FindFeature(kebabKey)
	if feature == nil {
		suggestion := v.keyCase.Apply(levenshtein.SuggestFor(kebabKey, cmd.FeatureNames()))

		return "", v.keyErrorf(entry.KeyPos, "unknown feature %q in section %q", key, section).
			withHint(levenshtein.QuotedHint(suggestion))
	}

	subject := fmt.Sprintf("feature %q", feature.Name)

	if expected := v.keyCase.Apply(feature.Name); key != expected {
		return "", v.keyErrorf(entry.KeyPos, "unknown key %q in section %q", key, section).
			withHint(levenshtein.QuotedHint(expected))
	}

	switch {
	case shape != "":
		return "", v.invalidValueError(section+"."+key, valuePos(entry), featureNoun(feature), subject).withNote("got a " + shape)
	case entry.Value.Kind() == decoder.KindNull:
		return "", v.invalidValueError(section+"."+key, valuePos(entry), featureNoun(feature), subject).withNote("got null")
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

// bootstrapKeyError rejects a configuration entry addressed at a bootstrap
// flag, which is read before config files load. The hint names the flag and
// each environment variable that can set it instead.
func (v *documentValidator) bootstrapKeyError(entry decoder.Entry, flag *spec.Flag) error {
	surfaces := append([]string{"--" + flag.Name}, flag.EnvVars...)

	return v.keyErrorf(entry.KeyPos, "key %q can't be set in a config file", spec.ConfigKeyPath(flag, v.chain)).
		withNote("it is read before config files load").
		withHint("use " + strings.Join(surfaces, " or "))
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

// textValueHint names the action that fixes a typed scalar rejected for a text
// field: a time.Time field needs RFC 3339 text and every other text field takes
// the value quoted. It is only called after textValueNoun returned a noun, which
// requires a text field. Quoting a conga.FileContent value reads a file of that
// name, as it does on the command line.
func textValueHint(flag *spec.Flag) string {
	if spec.DerefType(spec.FlagValueType(flag)) == reflect.TypeFor[time.Time]() {
		return `quote an RFC 3339 time, e.g. "2006-01-02T15:04:05Z"`
	}

	return "quote the value"
}

// textValueNoun names the kind of a typed scalar a text field rejects, or ""
// when the value is acceptable. A text field is every non-numeric field. A plain
// string (no parser of its own) rejects every typed scalar. A type with its own
// parser (see hasOwnParser) passes KindNumber and KindBool through as written,
// so its parser, tags and Validate decide; it rejects the decoder-interpreted
// KindInt, KindUint, KindFloat and KindTime, whose spelling a decoder may have
// normalized, and its noun adds what the setting takes ("but this setting
// takes " + takes). Numeric fields take any kind's text.
func textValueNoun(flag *spec.Flag, value decoder.Value, takes string) string {
	if !isTextType(spec.FlagValueType(flag)) {
		return ""
	}

	noun := scalarKindNoun(value)
	if noun == "" || !hasOwnParser(flag) {
		return noun
	}

	if value.Kind() == decoder.KindNumber || value.Kind() == decoder.KindBool {
		return ""
	}

	return noun + ", but this setting takes " + takes
}

// hasOwnParser reports whether a text flag's value type parses its own text.
// That holds for a type that is not string kind (every such declarable text
// type has a registered parser, parses itself, or is url.URL), and for a
// string-kind type with a registered parser or its own UnmarshalText. A plain
// string or named string has none.
func hasOwnParser(flag *spec.Flag) bool {
	valueType := spec.DerefType(spec.FlagValueType(flag))

	return valueType != nil &&
		(valueType.Kind() != reflect.String || flag.RegisteredParser || spec.ParsesItself(valueType))
}

// scalarKindNoun names the kind a typed format gave a scalar value: "a
// boolean", "a number", "an integer", "a float" or "a date or time", or ""
// for a string, a null or anything else.
func scalarKindNoun(value decoder.Value) string {
	switch value.Kind() {
	case decoder.KindBool:
		return "a boolean"
	case decoder.KindNumber:
		return "a number"
	case decoder.KindInt, decoder.KindUint:
		return "an integer"
	case decoder.KindFloat:
		return "a float"
	case decoder.KindTime:
		return "a date or time"
	default:
		return ""
	}
}

// isTextType reports whether a value of targetType is text, which decides
// whether a typed scalar is rejected (textValueNoun): its kind, after
// unwrapping pointers, is string or struct, or it is a type that binds one
// value whatever its kind (a self-parsing slice or array). A type with an
// ordered numeric projection through its own range grammar (conga.ByteSize,
// numeric kinds) takes a number, and boolean, integer and float kinds do too,
// whether or not they parse themselves.
func isTextType(targetType reflect.Type) bool {
	if targetType == nil {
		return false
	}

	targetType = spec.DerefType(targetType)

	if _, _, ordered := spec.TextRangeDomain(targetType); ordered {
		return false
	}

	switch targetType.Kind() {
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return false
	default:
		return true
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

	return levenshtein.SuggestFor(key, candidates)
}

func suggestionHint(cmd *spec.Command, cmdPrefix string, section []string, key string, keyCase spec.KeyCase) string {
	return levenshtein.QuotedHint(findClosestSuggestion(cmd, cmdPrefix, section, key, keyCase))
}
