package main

import (
	"context"
	"fmt"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/_examples/internal/inspector"
)

// CLI demonstrates whole-command deprecation: app.Deprecated prints a warning
// when the root or a subcommand runs, and a banner above every help screen.
type CLI struct {
	Deploy conga.Command[DeployCmd] `summary:"Deploy the application"`
}

func (c *CLI) Run(ctx context.Context, session *conga.Session) error {
	inspector.Print(session, c)
	fmt.Fprintln(session.Stdout(), "root command executed")

	return nil
}

// DeployCmd handles the deploy subcommand.
type DeployCmd struct {
	Force conga.OptionalFlag[bool] `help:"Force the deployment" short:"f"`
}

func (d *DeployCmd) Run(ctx context.Context, session *conga.Session) error {
	inspector.Print(session, session.Root[CLI](), d)
	fmt.Fprintln(session.Stdout(), "deployment started")

	return nil
}

func main() {
	app := conga.New[CLI]().
		Name("app-deprecation").
		Deprecated("use the new unified tool").
		EnableCompletion()

	if err := app.Run(); err != nil {
		app.Exit(err)
	}
}
