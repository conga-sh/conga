package main

import (
	"context"
	"fmt"
	"reflect"

	"github.com/conga-sh/conga"
)

type CLI struct {
	Method conga.OptionalFlag[string] `help:"Method name to invoke"`
}

func (c *CLI) Run(_ context.Context, session *conga.Session) error {
	method := reflect.ValueOf(c).MethodByName(c.Method.Get())
	fmt.Fprintln(session.Stdout(), method.IsValid())

	return nil
}

func main() {
	app := conga.New[CLI]().Name("dynamicmethod-control")

	if err := app.Run(); err != nil {
		app.Exit(err)
	}
}
