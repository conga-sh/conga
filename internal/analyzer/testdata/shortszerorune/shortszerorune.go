// Package shortszerorune verifies that a zero HelpShortFlag rune stays
// unambiguous (unset) so a subsequent constant rune still detects collisions.
package shortszerorune

import (
	"context"

	"github.com/conga-sh/conga"
)

type App struct {
	Query conga.OptionalFlag[string] `short:"?"` // want `^struct App field Query: built-in --help short flag -\? collides with --query$`
}

func (a *App) Run(ctx context.Context, session *conga.Session) error { return nil }

func configure() {
	app := conga.New[App]()
	app.HelpShortFlag(0)
	app.HelpShortFlag('?')
}
