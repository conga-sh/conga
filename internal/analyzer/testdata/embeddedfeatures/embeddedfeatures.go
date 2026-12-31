// Package embeddedfeatures exercises conga-lint diagnostics for features
// declared in embedded structs.
package embeddedfeatures

import (
	"context"

	"github.com/conga-sh/conga"

	"congalint.test/fixtures/embeddedfeatureslib"
)

type leaf struct{}

func (l *leaf) Run(ctx context.Context, session *conga.Session) error { return nil }

type extra struct {
	Fast bool
}

type dupOuter struct {
	extra
	Fast bool // want `^struct dupOuter field Fast: duplicate feature "fast"$`
}

type dupOuterApp struct {
	leaf

	Features conga.Features[dupOuter] `flag:"feature"`
}

var _ = conga.New[dupOuterApp]().EnableFeatures()

type sharedBase struct {
	Fast bool
}

type firstEmbed struct{ sharedBase }

type secondEmbed struct{ sharedBase }

type diamond struct {
	firstEmbed
	secondEmbed // want `^struct diamond field secondEmbed\.sharedBase\.Fast: duplicate feature "fast"$`
}

type diamondApp struct {
	leaf

	Features conga.Features[diamond] `flag:"feature"`
}

var _ = conga.New[diamondApp]().EnableFeatures()

type stagedEmbed struct {
	Slow bool // want `^struct stagedSet field stagedEmbed\.Slow: feature field slow does not declare the stage tag$`
}

type stagedSet struct {
	Alpha bool `stage:"alpha"`
	stagedEmbed
}

type stagedApp struct {
	leaf

	Features conga.Features[stagedSet] `flag:"feature"`
}

var _ = conga.New[stagedApp]().EnableFeatures()

type taggedEmbedSet struct {
	extra `help:"x"` // want `^struct taggedEmbedSet field extra: tag "help" is invalid on embedded struct$`
}

type taggedEmbedApp struct {
	leaf

	Features conga.Features[taggedEmbedSet] `flag:"feature"`
}

var _ = conga.New[taggedEmbedApp]().EnableFeatures()

type unknownTagEmbedSet struct {
	extra `foo:"x"` // want `^struct unknownTagEmbedSet field extra: unknown struct tag "foo"$`
}

type unknownTagEmbedApp struct {
	leaf

	Features conga.Features[unknownTagEmbedSet] `flag:"feature"`
}

var _ = conga.New[unknownTagEmbedApp]().EnableFeatures()

type malformedTagEmbedSet struct {
	extra `bad` // want `^struct malformedTagEmbedSet field extra: malformed struct tag "bad"$`
}

type malformedTagEmbedApp struct {
	leaf

	Features conga.Features[malformedTagEmbedSet] `flag:"feature"`
}

var _ = conga.New[malformedTagEmbedApp]().EnableFeatures()

type badTypeEmbed struct {
	Name string // want `^struct badTypeSet field badTypeEmbed\.Name: feature fields must be a bool or an integer, got string$`
}

type badTypeSet struct {
	badTypeEmbed
}

type badTypeApp struct {
	leaf

	Features conga.Features[badTypeSet] `flag:"feature"`
}

var _ = conga.New[badTypeApp]().EnableFeatures()

type noEnumEmbed struct {
	Level int // want `^struct noEnumSet field noEnumEmbed\.Level: feature "level" is an integer feature and requires an enum tag listing its positive levels$`
}

type noEnumSet struct {
	noEnumEmbed
}

type noEnumApp struct {
	leaf

	Features conga.Features[noEnumSet] `flag:"feature"`
}

var _ = conga.New[noEnumApp]().EnableFeatures()

type envInsideEmbed struct {
	Fast bool `env:"CONFLICT_FAST"`
}

type envInsideSet struct {
	envInsideEmbed
}

type envInsideApp struct {
	leaf

	Features conga.Features[envInsideSet] `env:"ALL_FEATURES" flag:"feature"` // want `^struct envInsideApp field Features: feature field envInsideEmbed\.Fast tag "env" conflicts with the Features container's "env" tag$`
}

var _ = conga.New[envInsideApp]().EnableFeatures()

type ptrExtra struct {
	Fast bool
}

type PtrExtra struct {
	Fast bool
}

type ptrSet struct {
	*ptrExtra // want `^struct ptrSet field ptrExtra: struct embedded in a feature struct must be embedded by value$`
	*PtrExtra // want `^struct ptrSet field PtrExtra: struct embedded in a feature struct must be embedded by value$`
}

type ptrApp struct {
	leaf

	Features conga.Features[ptrSet] `flag:"feature"`
}

var _ = conga.New[ptrApp]().EnableFeatures()

type OneCont struct {
	conga.OptionalFlag[bool]
}

type oneCont struct {
	conga.OptionalFlag[bool] // want `^struct containerSet field oneCont\.OptionalFlag: feature fields must be a bool or an integer, got conga\.OptionalFlag\[bool\]$`
}

type containerSet struct {
	OneCont                   // want `^struct containerSet field OneCont: feature fields must be a bool or an integer, got embeddedfeatures\.OneCont$`
	oneCont
	*conga.OptionalFlag[bool] // want `^struct containerSet field OptionalFlag: struct embedded in a feature struct must be embedded by value$`
}

type containerApp struct {
	leaf

	Features conga.Features[containerSet] `flag:"feature"`
}

var _ = conga.New[containerApp]().EnableFeatures()

type foreignEmbedSet struct {
	embeddedfeatureslib.BadTypeEmbed // want `^struct foreignEmbedSet field BadTypeEmbed\.Name: feature fields must be a bool or an integer, got string$`
}

type foreignEmbedApp struct {
	leaf

	Features conga.Features[foreignEmbedSet] `flag:"feature"`
}

var _ = conga.New[foreignEmbedApp]().EnableFeatures()

type foreignWholeApp struct {
	leaf

	Features conga.Features[embeddedfeatureslib.ForeignFeatureSet] `flag:"feature"`
}

var _ = conga.New[foreignWholeApp]().EnableFeatures() // want `^struct ForeignFeatureSet field Second: duplicate feature "first"$`

type collisionEmbed struct {
	Fast bool
}

type collisionSet struct {
	collisionEmbed
}

type collisionApp struct {
	leaf

	Features conga.Features[collisionSet] `envprefix:"F_" flag:"feature"` // want `^struct collisionApp field Features: environment variable "F_FAST" is bound by both feature "fast" and flag --fast$`
	Fast     conga.OptionalFlag[bool]     `env:"F_FAST"`
}

var _ = conga.New[collisionApp]().EnableFeatures()
