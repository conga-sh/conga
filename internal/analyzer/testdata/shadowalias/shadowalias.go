// Package shadowalias covers ancestor flag shadowing through flag aliases.
package shadowalias

import (
	"context"

	"github.com/conga-sh/conga"
)

type Child struct {
	Level conga.OptionalFlag[string] `aliases:"v"` // want `^struct Child field Level: duplicate flag alias --v$`
}

func (c *Child) Run(ctx context.Context, session *conga.Session) error { return nil }

type Root struct {
	Verbose conga.OptionalFlag[bool] `aliases:"v"`
	Child   conga.Command[Child]
}

var _ = conga.New[Root]()
