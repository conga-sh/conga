// Package completionotherapp pins the escape classification when a builder
// call on a different app variable mentions the anchored app in an argument.
package completionotherapp

import (
	"context"

	"github.com/conga-sh/conga"
)

type CLI struct {
	Completion conga.CompletionCommand `summary:"Generate shell completion scripts"`
}

func (c *CLI) Run(ctx context.Context, session *conga.Session) error { return nil }

func label(app *conga.App[CLI]) string { return "labelled" }

func run(other *conga.App[CLI]) {
	app := conga.New[CLI]()
	other.Name(label(app))
	app.Run()
}
