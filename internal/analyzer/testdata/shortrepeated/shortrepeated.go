// Package shortrepeated verifies that repeating the same HelpShortFlag rune
// stays unambiguous and still reports a conflict with a flag short.
package shortrepeated

import (
	"context"

	"github.com/conga-sh/conga"
)

type App struct {
	Query conga.OptionalFlag[string] `short:"?"` // want `^struct App field Query: built-in --help short flag -\? collides with --query$`
}

func (a *App) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[App]().HelpShortFlag('?').HelpShortFlag('?')
