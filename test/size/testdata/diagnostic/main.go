package main

import (
	"context"
	"fmt"

	"github.com/conga-sh/conga"
)

type CLI struct{}

func (c *CLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func main() {
	app := conga.New[CLI]().Name("diagnostic-control")

	if err := app.Run(); err != nil {
		diagnostic := conga.DiagnosticOf(err)
		fmt.Printf("%+v\n", diagnostic)

		if jsonBytes, marshalErr := diagnostic.MarshalJSON(); marshalErr == nil {
			fmt.Println(string(jsonBytes))
		}

		if textBytes, marshalErr := diagnostic.MarshalText(); marshalErr == nil {
			fmt.Println(string(textBytes))
		}

		app.Exit(err)
	}
}
