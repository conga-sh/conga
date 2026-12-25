// Package invalidnames pins the declared-name rules shared with schema
// build: flag and alias spellings, the one-rune short rule, and subcommand
// spellings a user cannot type as declared.
package invalidnames

import (
	"context"

	"github.com/conga-sh/conga"
)

type namesFeatures struct {
	GentleForce bool
}

// InvalidNamesApp declares unusable flag spellings.
type InvalidNamesApp struct {
	BadName    conga.OptionalFlag[string] `name:"foo bar"` // want `^struct InvalidNamesApp field BadName: invalid flag name "foo bar"$`
	BadAlias   conga.OptionalFlag[string] `aliases:"-x"`   // want `^struct InvalidNamesApp field BadAlias: invalid flag alias "-x"$`
	BadShort   conga.OptionalFlag[bool]   `short:"ab"`     // want `^struct InvalidNamesApp field BadShort: invalid short flag "ab"$`
	EmptyShort conga.OptionalFlag[bool]   `short:""`       // want `^struct InvalidNamesApp field EmptyShort: invalid short flag ""$`
	Child      conga.Command[NamesLeaf]   `name:"de ploy"` // want `^struct InvalidNamesApp field Child: invalid subcommand name "de ploy"$`
}

// Run executes the app.
func (a *InvalidNamesApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[InvalidNamesApp]()

// NamesLeaf is the leaf the invalid subcommand name points at.
type NamesLeaf struct{}

// Run executes the leaf.
func (l *NamesLeaf) Run(ctx context.Context, session *conga.Session) error { return nil }

// InvalidConfigApp declares an unusable config-file flag spelling.
type InvalidConfigApp struct {
	Config conga.ConfigFile `name:"bad name"` // want `^struct InvalidConfigApp field Config: invalid flag name "bad name"$`
}

// Run executes the app.
func (a *InvalidConfigApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[InvalidConfigApp]()

// InvalidFeaturesApp declares an unusable synthesized flag spelling.
type InvalidFeaturesApp struct {
	Features conga.Features[namesFeatures] `flag:"bad name"` // want `^struct InvalidFeaturesApp field Features: invalid flag name "bad name"$`
}

// Run executes the app.
func (a *InvalidFeaturesApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[InvalidFeaturesApp]().EnableFeatures()
