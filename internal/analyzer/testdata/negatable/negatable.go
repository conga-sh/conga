// Package negatable pins the analyzer's mirror of the runtime negatable flag
// guard: a non-boolean flag carrying a negatable tag reports schema build's
// message, while boolean flags stay accepted. The package has one conga.New
// anchor calling HelpShortFlag('h'), so the built-in short guard is active and
// the guardRejected case shows that a negatable error suppresses it.
package negatable

import (
	"context"
	"time"

	"github.com/conga-sh/conga"
)

// NamedInt is a non-boolean named type the negatable guard rejects.
type NamedInt int

// NamedBool is a named boolean type the negatable guard accepts.
type NamedBool bool

// NegatableNonBoolApp declares each flag wrapper and value kind with the
// negatable tag.
type NegatableNonBoolApp struct {
	Port          conga.OptionalFlag[int]               `name:"port" negatable:"true"`                 // want `^struct NegatableNonBoolApp field Port: tag "negatable" is only valid on boolean flags, got int$`
	Wait          conga.OptionalFlag[time.Duration]     `name:"wait" negatable:"true"`                 // want `^struct NegatableNonBoolApp field Wait: tag "negatable" is only valid on boolean flags, got time.Duration$`
	Tags          conga.OptionalFlag[[]string]          `name:"tags" negatable:"true"`                 // want `^struct NegatableNonBoolApp field Tags: tag "negatable" is only valid on boolean flags, got \[\]string$`
	Labels        conga.OptionalFlag[map[string]string] `name:"labels" negatable:"true" enum:"a,b"`    // want `^struct NegatableNonBoolApp field Labels: tag "negatable" is only valid on boolean flags, got map\[string\]string$` `^struct NegatableNonBoolApp field Labels: tag "enum" is not supported on map types$`
	Count         conga.OptionalFlag[NamedInt]          `name:"count" negatable:"true"`                // want `^struct NegatableNonBoolApp field Count: tag "negatable" is only valid on boolean flags, got negatable.NamedInt$`
	Verbose       conga.Counter                         `name:"verbose" negatable:"true"`              // want `^struct NegatableNonBoolApp field Verbose: tag "negatable" is only valid on boolean flags, got int$`
	RequiredPort  conga.RequiredFlag[int]               `name:"required-port" negatable:"true"`        // want `^struct NegatableNonBoolApp field RequiredPort: tag "negatable" is only valid on boolean flags, got int$`
	FalsePort     conga.OptionalFlag[int]               `name:"false-port" negatable:"false"`          // want `^struct NegatableNonBoolApp field FalsePort: tag "negatable" is only valid on boolean flags, got int$`
	EmptyPort     conga.OptionalFlag[int]               `name:"empty-port" negatable:""`               // want `^struct NegatableNonBoolApp field EmptyPort: tag "negatable" is only valid on boolean flags, got int$`
	TypoPort      conga.OptionalFlag[int]               `name:"typo-port" negatable:"ture"`            // want `^struct NegatableNonBoolApp field TypoPort: tag "negatable" expects "true" or "false", got "ture"$`
	ShortPort     conga.OptionalFlag[int]               `name:"short-port" short:"h" negatable:"true"` // want `^struct NegatableNonBoolApp field ShortPort: tag "negatable" is only valid on boolean flags, got int$`
	Debug         conga.OptionalFlag[bool]              `name:"debug" negatable:"true"`
	NamedDebug    conga.OptionalFlag[NamedBool]         `name:"named-debug" negatable:"true"`
	BoolFalse     conga.OptionalFlag[bool]              `name:"bool-false" negatable:"false"`
	BoolEmpty     conga.OptionalFlag[bool]              `name:"bool-empty" negatable:""`
	BoolTypo      conga.OptionalFlag[bool]              `name:"bool-typo" negatable:"ture"` // want `^struct NegatableNonBoolApp field BoolTypo: tag "negatable" expects "true" or "false", got "ture"$`
	RequiredDebug conga.RequiredFlag[bool]              `name:"required-debug" negatable:"true"`
}

// Run executes the app.
func (a *NegatableNonBoolApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[NegatableNonBoolApp]().HelpShortFlag('h')
