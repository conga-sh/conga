// Package tagspecsbrokenapp imports tagspecsbrokentest, whose test file does
// not compile.
package tagspecsbrokenapp

import (
	"context"

	"github.com/conga-sh/conga"

	"congalint.test/fixtures/tagspecsbrokentest"
)

type App struct {
	Route conga.OptionalFlag[tagspecsbrokentest.BrokenTestSlug] `help:"Route" patern:"^[a-z]+$"` // want `^struct App field Route: unknown struct tag "patern"$`
}

func (a *App) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[App]()
