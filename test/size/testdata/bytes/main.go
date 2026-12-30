package main

import (
	"context"
	"fmt"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/encoded"
)

type CLI struct {
	Raw    conga.OptionalFlag[conga.Bytes]    `help:"Raw bytes"`
	Digest conga.OptionalFlag[encoded.Hex]    `help:"Hex-encoded bytes"`
	Token  conga.OptionalFlag[encoded.Base64] `help:"Base64-encoded bytes"`
}

func (c *CLI) Run(_ context.Context, session *conga.Session) error {
	fmt.Fprintln(session.Stdout(), c.Raw.Get(), c.Digest.Get(), c.Token.Get())

	return nil
}

func main() {
	app := conga.New[CLI]().Name("bytes-control")

	if err := app.Run(); err != nil {
		app.Exit(err)
	}
}
