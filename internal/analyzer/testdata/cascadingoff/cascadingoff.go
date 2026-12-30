// Package cascadingoff verifies that a root ConfigFile without multi:"true"
// is allowed when ConfigCascading() is not enabled.
package cascadingoff

import (
	"context"

	"github.com/conga-sh/conga"
)

type App struct {
	ConfigFile conga.ConfigFile `help:"Config file"`
}

func (a *App) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[App]()
