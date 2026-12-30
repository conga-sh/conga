// Package completionconstarg pins that a builder statement referencing a
// constant identifier still counts only one reference to the app variable.
package completionconstarg

import (
	"context"

	"github.com/conga-sh/conga"
)

const title = "app"

type CLI struct {
	Completion conga.CompletionCommand `summary:"Generate shell completion scripts"` // want `^struct CLI field Completion: completion command declared without completion enabled$`
}

func (c *CLI) Run(ctx context.Context, session *conga.Session) error { return nil }

func run() {
	app := conga.New[CLI]()
	app.Name(title)
	app.Run()
}
