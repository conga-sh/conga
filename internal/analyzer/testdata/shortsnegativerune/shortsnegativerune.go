// Package shortsnegativerune verifies that negative rune arguments leave the
// built-in short evidence ambiguous and emit no pair collision.
package shortsnegativerune

import (
	"context"

	"github.com/conga-sh/conga"
)

type App struct{}

func (a *App) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[App]().HelpShortFlag(-1).VersionShortFlag(-1)
