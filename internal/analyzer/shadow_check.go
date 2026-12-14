package analyzer

import (
	"go/token"
	"go/types"
	"reflect"

	"github.com/conga-sh/conga/internal/spec"
)

// shadowOwner is a flag declaration in the shadow maps. FlagOwner holds the
// struct and field the message names. node is the declaring command, which
// tells a same-command duplicate apart from an ancestor by node, never by
// command name. field is the declaring field, whose position the "already
// declared by" note points at. negatedFlag is empty for a literal
// declaration and holds the positive spelling for a "no-<spelling>"
// reservation a negatable flag declares.
type shadowOwner struct {
	spec.FlagOwner

	node        *commandNode
	field       types.Object
	negatedFlag string
}

// checkAndCollectFlag mirrors the runtime ancestor shadowing contract: the
// flag's name, aliases, and short rune are checked against every ancestor
// declaration, then folded into the branch maps for descendants.
func (w *walker) checkAndCollectFlag(node *commandNode, fieldObject types.Object, tag reflect.StructTag, flagName string, isBool bool, branchNames map[string]shadowOwner, branchShorts map[rune]shadowOwner) {
	shortRune := spec.ParseFlagShort(tag)
	position := w.fieldReportPos(node, fieldObject)
	declared := flagOwner(node, fieldObject)

	if owner, ok := branchNames[flagName]; ok {
		w.reportFlagShadow(node, fieldObject, position, declared, owner, spec.FlagNameDeclaration(flagName))
	}

	for _, alias := range splitAliases(tag) {
		if owner, ok := branchNames[alias]; ok {
			w.reportFlagShadow(node, fieldObject, position, declared, owner, spec.FlagAliasDeclaration(alias))
		}
	}

	if shortRune != 0 {
		if owner, ok := branchShorts[shortRune]; ok {
			w.reportFlagShadow(node, fieldObject, position, declared, owner, spec.ShortFlagDeclaration(shortRune))
		}
	}

	branchNames[flagName] = declared
	for _, alias := range splitAliases(tag) {
		branchNames[alias] = declared
	}

	if shortRune != 0 {
		branchShorts[shortRune] = declared
	}

	if isBool {
		negatable, _, err := spec.ParseStrictBoolTag(tag, "negatable")
		if err == nil && negatable {
			for _, spelling := range append([]string{flagName}, splitAliases(tag)...) {
				negatedName := "no-" + spelling

				if owner, ok := branchNames[negatedName]; ok {
					w.reportFlagShadow(node, fieldObject, position, declared, owner, spec.FlagNameDeclaration(negatedName))

					continue
				}

				reservation := declared
				reservation.negatedFlag = spelling
				branchNames[negatedName] = reservation
			}
		}
	}
}

// checkAndCollectSynthesizedFlag folds the name of a synthesized, CLI-exposed
// flag (the Features container's flag tag) into the branch shadow map. The
// engine installs no aliases or short rune for the synthesized flag, so only
// the name participates in ancestor-shadow and sibling-collision reporting.
func (w *walker) checkAndCollectSynthesizedFlag(node *commandNode, fieldObject types.Object, flagName string, branchNames map[string]shadowOwner) {
	position := w.fieldReportPos(node, fieldObject)
	declared := flagOwner(node, fieldObject)

	if owner, ok := branchNames[flagName]; ok {
		w.reportFlagShadow(node, fieldObject, position, declared, owner, spec.FlagNameDeclaration(flagName))
	}

	branchNames[flagName] = declared
}

// checkVersionJSONShadows reports the synthesized --json flag of each
// VersionCommand field on node colliding with an ancestor flag. The runtime
// validates ancestor shadowing after the whole command tree is built, so this
// check runs after node's field loop: the declaration order of the version
// field and the colliding ancestor flag does not decide the diagnostic.
func (w *walker) checkVersionJSONShadows(node *commandNode, branchNames map[string]shadowOwner) {
	for _, versionField := range node.versionJSONFields {
		owner, ok := branchNames[spec.VersionJSONFlagName]
		if !ok {
			continue
		}

		position := w.fieldReportPos(node, versionField)

		ownerName := flagOwner(node, versionField).FlagOwner
		shadowErr := spec.VersionJSONShadowError(ownerName, owner.FlagOwner)
		w.reportErrorAt(position, owner.field.Pos(), shadowErr)
	}
}

// reportFlagShadow reports a flag-shadow collision and marks the command
// rejected when the conflicting declaration belongs to the command itself: the
// runtime's per-command flag tracker rejects a same-command duplicate inside
// the field loop, before the group census runs, so census diagnostics would be
// unreachable. An ancestor collision is validated only after the whole command
// tree is built, so descendant census diagnostics stay reportable.
func (w *walker) reportFlagShadow(node *commandNode, fieldObject types.Object, position token.Pos, declared, owner shadowOwner, declaration spec.FlagDeclaration) {
	if owner.node == node {
		if owner.negatedFlag != "" {
			w.reportFieldErrorAt(node, fieldObject, owner.field.Pos(), spec.NegatedFlagReservationError(declaration, owner.Field, owner.negatedFlag))

			return
		}

		w.reportFieldErrorAt(node, fieldObject, owner.field.Pos(), spec.DuplicateFlagError(declaration, owner.Field))

		return
	}

	if owner.negatedFlag != "" {
		w.reportErrorAt(position, owner.field.Pos(), spec.AncestorNegatedFlagReservationError(declared.FlagOwner, declaration, owner.FlagOwner, owner.negatedFlag))

		return
	}

	w.reportErrorAt(position, owner.field.Pos(), spec.AncestorShadowError(declared.FlagOwner, declaration, owner.FlagOwner))
}

// flagOwner names the declaration of a flag field on node for shadowing
// diagnostics, in the shape the runtime records on spec.Flag.
func flagOwner(node *commandNode, fieldObject types.Object) shadowOwner {
	return shadowOwner{
		Struct: node.named.Obj().Name(),
		Field:  fieldObject.Name(),
		node:   node,
		field:  fieldObject,
	}
}

func splitAliases(tag reflect.StructTag) []string {
	if tag.Get("aliases") == "" {
		return nil
	}

	return spec.SplitTagList(tag, "aliases")
}
