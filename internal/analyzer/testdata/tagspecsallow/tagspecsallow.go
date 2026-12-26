// Package tagspecsallow verifies that a non-literal AllowTags list keeps
// switching off the unknown-tag check even for types whose TagSpecs were read.
package tagspecsallow

import (
	"context"

	"github.com/conga-sh/conga"

	"congalint.test/fixtures/tagspecslib"
)

var extra = []string{"bson"}

type App struct {
	Route conga.OptionalFlag[tagspecslib.Slug] `help:"a" bson:"x" pattern:"x"`
}

func (a *App) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[App]().AllowTags(extra...)
