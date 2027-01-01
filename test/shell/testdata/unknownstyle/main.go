// Command unknownstyle is a shell-completion fixture: a predictor whose first
// candidate carries a style token outside the vocabulary.
package main

import (
	"context"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/predict"
)

// CLI declares one flag completed by the "targets" predictor.
type CLI struct {
	Env        conga.OptionalFlag[string] `help:"Target environment" predictor:"targets"`
	Completion conga.CompletionCommand
}

func (c *CLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func main() {
	app := conga.New[CLI]().
		Name("unknownstyle").
		EnableCompletion().
		Predictor("targets", predict.Items(
			predict.NewItem("prod", "").WithStyle("bg-colorbad"),
			predict.NewItem("staging", ""),
		))

	if err := app.Run(); err != nil {
		app.Exit(err)
	}
}
