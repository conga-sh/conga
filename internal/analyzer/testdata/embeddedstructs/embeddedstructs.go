// Package embeddedstructs declares the struct shapes and embedded-field
// conflicts that conga-lint must reject as the runtime schema builder does.
package embeddedstructs

import (
	"context"

	"github.com/conga-sh/conga"

	"congalint.test/fixtures/embeddedlib"
)

type leaf struct{}

func (l *leaf) Run(ctx context.Context, session *conga.Session) error { return nil }

type CloudFlags struct {
	Region conga.OptionalFlag[string]
}

type Redeclared struct {
	leaf
	CloudFlags

	Region conga.OptionalFlag[string] // want `^struct Redeclared field Region: duplicate flag --region$`
}

var _ = conga.New[Redeclared]()

type AncestorLeaf struct {
	leaf
	CloudFlags // want `^struct AncestorLeaf field CloudFlags\.Region: duplicate flag --region$`
}

type AncestorRoot struct {
	CloudFlags

	Deploy conga.Command[AncestorLeaf]
}

var _ = conga.New[AncestorRoot]()

type Twice struct {
	Region conga.OptionalFlag[string]
	Other  conga.OptionalFlag[string] `name:"region"` // want `^struct TwiceApp field Twice\.Other: duplicate flag --region$`
}

type TwiceApp struct {
	leaf
	Twice
}

var _ = conga.New[TwiceApp]()

type Base struct {
	Region conga.OptionalFlag[string]
}

type Left struct{ Base }

type Right struct{ Base }

type Diamond struct {
	leaf
	Left
	Right // want `^struct Diamond field Right\.Base\.Region: duplicate flag --region$`
}

var _ = conga.New[Diamond]()

type DeployCmd struct {
	leaf

	Zone conga.OptionalFlag[string] // want `^struct DeployCmd field Zone: duplicate flag --zone$`
}

type Reused struct {
	DeployCmd

	Deploy conga.Command[DeployCmd]
}

var _ = conga.New[Reused]()

type ImplicitCommands struct {
	First conga.Command[leaf] `implicit:"true"`
}

type TwoImplicit struct {
	ImplicitCommands

	Second conga.Command[leaf] `implicit:"true"` // want `^struct TwoImplicit field Second: only one implicit command is allowed per command$`
}

var _ = conga.New[TwoImplicit]()

type Positionals struct {
	Source conga.RequiredArg[string]
}

type BranchConflict struct {
	Positionals

	Deploy conga.Command[leaf] // want `^struct BranchConflict field Deploy: positional argument Positionals\.Source cannot be combined with subcommand Deploy$`
}

var _ = conga.New[BranchConflict]()

type Raw struct {
	Rest conga.RawArgs // want `^struct TrailingConflict field Raw\.Rest: raw args cannot be combined with command field Commands\.Help$`
}

type Commands struct {
	Help conga.HelpCommand
}

type TrailingConflict struct {
	leaf
	Raw
	Commands
}

var _ = conga.New[TrailingConflict]()

type Named struct {
	leaf

	Cloud CloudFlags // want `^struct Named field Cloud: containers inside a named struct field are not supported$`
	cloud CloudFlags // want `^struct Named field cloud: containers inside a named struct field are not supported$`
}

var _ = conga.New[Named]()

type NoContainer struct {
	leaf

	Deploy DeployCmd // want `^struct NoContainer field Deploy: containers inside a named struct field are not supported$`
}

var _ = conga.New[NoContainer]()

type Extra struct {
	conga.HelpCommand

	Region conga.OptionalFlag[string]
}

type Shared struct{ Extra }

type NamedExtra struct {
	leaf

	Extra Extra // want `^struct NamedExtra field Extra: containers inside a named struct field are not supported$`
}

var _ = conga.New[NamedExtra]()

type NamedShared struct {
	leaf

	Opts Shared // want `^struct NamedShared field Opts: containers inside a named struct field are not supported$`
}

var _ = conga.New[NamedShared]()

type NamedInside struct {
	Cloud CloudFlags // want `^struct NamedInsideApp field NamedInside\.Cloud: containers inside a named struct field are not supported$`
}

type NamedInsideApp struct {
	leaf
	NamedInside
}

var _ = conga.New[NamedInsideApp]()

type EmbeddedPointer struct {
	leaf
	*CloudFlags // want `^struct EmbeddedPointer field CloudFlags: struct with containers must be embedded by value$`
}

var _ = conga.New[EmbeddedPointer]()

type Parent struct {
	conga.HelpCommand

	Verbose conga.OptionalFlag[bool]
}

type EmbeddedParent struct {
	leaf
	*Parent // want `^struct EmbeddedParent field Parent: struct with containers must be embedded by value$`
}

var _ = conga.New[EmbeddedParent]()

type Unexported struct {
	leaf

	region conga.RequiredFlag[string] // want `^struct Unexported field region: container field must be exported$`
	_      conga.RequiredFlag[string] // want `^struct Unexported field _: container field must be exported$`
}

var _ = conga.New[Unexported]()

type hiddenFlags struct {
	region conga.OptionalFlag[string] // want `^struct UnexportedInside field hiddenFlags\.region: container field must be exported$`
	_      conga.OptionalFlag[string] // want `^struct UnexportedInside field hiddenFlags\._: container field must be exported$`
}

type UnexportedInside struct {
	leaf
	hiddenFlags
}

var _ = conga.New[UnexportedInside]()

type Zone struct {
	conga.OptionalFlag[string]
}

type Pointers struct {
	leaf

	Region                      *conga.RequiredFlag[string] // want `^struct Pointers field Region: container field must not be a pointer$`
	*conga.OptionalFlag[string]                             // want `^struct Pointers field OptionalFlag: container field must not be a pointer$`
	Zone                        *Zone                       // want `^struct Pointers field Zone: container field must not be a pointer$`
}

var _ = conga.New[Pointers]()

type cloudFlags struct {
	Zone conga.OptionalFlag[string]
}

type TaggedEmbeds struct {
	leaf
	cloudFlags `hidden:"true"`   // want `^struct TaggedEmbeds field cloudFlags: tag "hidden" is not valid on a plain field$`
	CloudFlags `section:"Cloud"` // want `^struct TaggedEmbeds field CloudFlags: tag "section" is not valid on a plain field$`
}

var _ = conga.New[TaggedEmbeds]()

type ForeignHidden struct {
	leaf
	embeddedlib.Hidden // want `^struct ForeignHidden field Hidden\.secret: container field must be exported$`
}

var _ = conga.New[ForeignHidden]()

type ForeignTwice struct {
	leaf
	embeddedlib.Flags

	Output conga.OptionalFlag[string] // want `^struct ForeignTwice field Output: duplicate flag --output$`
}

var _ = conga.New[ForeignTwice]()

type Verbosity struct{ conga.Counter }

type LoggingFlags struct{ Verbosity }

type LoggingOverride struct {
	*conga.Counter // want `^struct EmbeddedOverride field LoggingOverride\.Counter: container field must not be a pointer$`
	LoggingFlags
}

type NamedOverride struct {
	leaf

	Logging LoggingOverride // want `^struct NamedOverride field Logging: containers inside a named struct field are not supported$`
}

var _ = conga.New[NamedOverride]()

type EmbeddedOverride struct {
	leaf
	LoggingOverride
}

var _ = conga.New[EmbeddedOverride]()

type RegionWithParent struct {
	*Parent

	Region conga.OptionalFlag[string]
}

type NamedRegionWithParent struct {
	leaf

	Deploy RegionWithParent // want `^struct NamedRegionWithParent field Deploy: containers inside a named struct field are not supported$`
}

var _ = conga.New[NamedRegionWithParent]()

type PointerRegion struct {
	Region *conga.OptionalFlag[string] // want `^struct PointerInEmbed field PointerRegion\.Region: container field must not be a pointer$`
}

type PointerInEmbed struct {
	leaf
	PointerRegion
}

var _ = conga.New[PointerInEmbed]()

type PointerCloud struct {
	*CloudFlags // want `^struct PointerTwoLevels field CloudProfile\.PointerCloud\.CloudFlags: struct with containers must be embedded by value$`
}

type CloudProfile struct{ PointerCloud }

type PointerTwoLevels struct {
	leaf
	CloudProfile
}

var _ = conga.New[PointerTwoLevels]()

// LocalSettings is declared over a struct of another package, so its fields are
// declared there.
type LocalSettings embeddedlib.Hidden

func (l *LocalSettings) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[LocalSettings]() // want `^struct LocalSettings field secret: container field must be exported$`
