// Package negatedflags pins the "no-<name>" reservation a negatable flag
// holds: a literal spelling of its negation collides in either declaration
// order, on one command and across ancestors.
package negatedflags

import (
	"context"

	"github.com/conga-sh/conga"
)

type negatedFeatures struct {
	GentleForce bool
}

// NegatableFirstApp declares the negatable flag before its literal negation.
type NegatableFirstApp struct {
	Color   conga.OptionalFlag[bool] `name:"color"    negatable:"true"`
	NoColor conga.OptionalFlag[bool] `name:"no-color"` // want `^struct NegatableFirstApp field NoColor: duplicate flag --no-color$`
}

// Run executes the app.
func (a *NegatableFirstApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[NegatableFirstApp]()

// LiteralFirstApp declares the literal negation before the negatable flag.
type LiteralFirstApp struct {
	NoColor conga.OptionalFlag[bool] `name:"no-color"`
	Color   conga.OptionalFlag[bool] `name:"color"    negatable:"true"` // want `^struct LiteralFirstApp field Color: duplicate flag --no-color$`
}

// Run executes the app.
func (a *LiteralFirstApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[LiteralFirstApp]()

// AncestorNegatableApp declares a negatable flag its child negates literally.
type AncestorNegatableApp struct {
	Color conga.OptionalFlag[bool]        `name:"color" negatable:"true"`
	Child conga.Command[AncestorNegChild] `summary:"Child"`
}

// AncestorNegChild spells the ancestor reservation literally.
type AncestorNegChild struct {
	NoColor conga.OptionalFlag[bool] `name:"no-color"` // want `^struct AncestorNegChild field NoColor: duplicate flag --no-color$`
}

// Run executes the child.
func (c *AncestorNegChild) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[AncestorNegatableApp]()

// AncestorLiteralApp declares a literal negation an ancestor holds.
type AncestorLiteralApp struct {
	NoColor conga.OptionalFlag[bool]        `name:"no-color"`
	Child   conga.Command[AncestorLitChild] `summary:"Child"`
}

// AncestorLitChild declares the negatable flag.
type AncestorLitChild struct {
	Color conga.OptionalFlag[bool] `name:"color" negatable:"true"` // want `^struct AncestorLitChild field Color: duplicate flag --no-color$`
}

// Run executes the child.
func (c *AncestorLitChild) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[AncestorLiteralApp]()

// FeaturesCollisionApp names its synthesized flag with a reserved negation.
type FeaturesCollisionApp struct {
	Color    conga.OptionalFlag[bool]        `name:"color" negatable:"true"`
	Features conga.Features[negatedFeatures] `flag:"no-color"` // want `^struct FeaturesCollisionApp field Features: duplicate flag --no-color$`
}

// Run executes the app.
func (a *FeaturesCollisionApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[FeaturesCollisionApp]().EnableFeatures()

// NegatableFalseApp spells the negation literally beside negatable:"false",
// which reserves nothing.
type NegatableFalseApp struct {
	Color   conga.OptionalFlag[bool] `name:"color"    negatable:"false"`
	NoColor conga.OptionalFlag[bool] `name:"no-color"`
}

// Run executes the app.
func (a *NegatableFalseApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[NegatableFalseApp]()

// NoCLIReservationApp pairs a negatable flag with a NoCLI Features container
// whose derived name spells the reserved negation: the NoCLI container
// reserves nothing, so no diagnostic is expected. The package declares
// several anchors, so the opt-in verdict is undecided (optInUnknown, not
// optInDisabled) and the container is validated rather than rejected.
type NoCLIReservationApp struct {
	Color   conga.OptionalFlag[bool]        `name:"color" negatable:"true"`
	NoColor conga.Features[negatedFeatures] `flag:""`
}

// Run executes the app.
func (a *NoCLIReservationApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[NoCLIReservationApp]()
