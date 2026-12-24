// Package embeddedstructsclean declares the struct shapes with embedded and
// container-holding fields that conga-lint must accept, as the runtime does.
package embeddedstructsclean

import (
	"context"

	"github.com/conga-sh/conga"

	"congalint.test/fixtures/embeddedlib"
)

type leaf struct{}

func (l *leaf) Run(ctx context.Context, session *conga.Session) error { return nil }

type CloudFlags struct {
	Region conga.RequiredFlag[string] `short:"r"`
}

type TwoLevels struct{ CloudFlags }

type TwoLevelsApp struct {
	leaf
	TwoLevels
}

var _ = conga.New[TwoLevelsApp]()

type unexportedFlags struct {
	Region conga.OptionalFlag[string]
}

type GenericFlags[T any] struct {
	Value conga.OptionalFlag[T]
}

type Unexported struct {
	leaf
	unexportedFlags
	GenericFlags[int]
}

var _ = conga.New[Unexported]()

type SiblingLeaf struct {
	leaf
	CloudFlags
}

type Siblings struct {
	Deploy conga.Command[SiblingLeaf]
	Status conga.Command[SiblingLeaf]
}

var _ = conga.New[Siblings]()

type Commands struct {
	Deploy conga.Command[leaf]
}

type EmbeddedCommand struct {
	Commands
}

var _ = conga.New[EmbeddedCommand]()

type Others struct {
	Source     conga.RequiredArg[string]
	Extra      conga.DashArgs
	Config     conga.ConfigFile
	Features   conga.Features[featureSet] `flag:"feature-gates"`
	Completion conga.CompletionCommand
	Version    conga.VersionCommand
}

type featureSet struct {
	Fast bool
}

type OtherContainers struct {
	leaf
	Others
}

var _ = conga.New[OtherContainers]().EnableFeatures().EnableCompletion()

type Raw struct {
	Rest conga.RawArgs
}

type RawApp struct {
	leaf
	Raw
}

var _ = conga.New[RawApp]()

type Extra struct {
	conga.HelpCommand

	Region conga.OptionalFlag[string]
}

type ExtraApp struct {
	leaf
	Extra
}

var _ = conga.New[ExtraApp]()

type builtins struct{ conga.HelpCommand }

type BuiltinsApp struct {
	builtins
}

func (b *BuiltinsApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[BuiltinsApp]()

type Zone struct {
	conga.OptionalFlag[string]
}

type ZoneApp struct {
	leaf
	Zone
}

var _ = conga.New[ZoneApp]()

type Common struct{ Zone }

type CommonApp struct {
	leaf
	Common

	Wrapped Zone
}

var _ = conga.New[CommonApp]()

type Cluster struct {
	conga.OptionalFlag[string]
}

// Placement embeds two wrappers, so Go promotes no container marker.
type Placement struct {
	Zone
	Cluster
}

type PlacementApp struct {
	leaf
	Placement
}

var _ = conga.New[PlacementApp]()

type auditor interface{ Audit(event string) }

type AuditedZone struct {
	auditor
	Zone
}

type AuditedZoneApp struct {
	leaf

	Primary AuditedZone
}

var _ = conga.New[AuditedZoneApp]()

type Shared struct{ Extra }

type SharedApp struct {
	leaf
	Shared
}

var _ = conga.New[SharedApp]()

type PlainBesideFlag struct {
	Port int `default:"8080" env:"PORT"`
	_    int `env:"BLANK"`

	Region conga.OptionalFlag[string]
}

type PlainBesideFlagApp struct {
	leaf
	PlainBesideFlag
}

var _ = conga.New[PlainBesideFlagApp]()

// StatePointers keeps pointers as state between hooks.
type StatePointers struct {
	leaf

	region *conga.OptionalFlag[string]
	root   *StatePointers
	Cloud  *CloudFlags
}

var _ = conga.New[StatePointers]()

type ServerConfig struct {
	Port int `default:"8080" env:"PORT"`
}

type server struct {
	Region *conga.RequiredFlag[string]
}

type Parent struct {
	conga.HelpCommand

	Verbose conga.OptionalFlag[bool]
}

type Deps struct{ *Parent }

type cmdRef struct{ *conga.Command[leaf] }

type flagRef struct{ *conga.OptionalFlag[string] }

type Node struct {
	*Node

	Next *Node
}

type StateStructs struct {
	leaf
	ServerConfig
	Node

	server server
	deps   Deps
	ref    cmdRef
	other  flagRef
	Deps   Deps
}

var _ = conga.New[StateStructs]()

type CommandRef struct {
	leaf

	Ref  cmdRef
	Path conga.RequiredArg[string]
}

var _ = conga.New[CommandRef]()

type Foreign struct {
	leaf
	embeddedlib.Flags
}

var _ = conga.New[Foreign]()
