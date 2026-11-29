// Package shadowlib declares the command structs for the shadowanchor
// fixture: the ancestor flag and its shadowing redeclaration live outside the
// anchoring package.
package shadowlib

import (
	"context"

	"github.com/conga-sh/conga"
)

// Root declares a flag its child redeclares.
type Root struct {
	Verbose conga.OptionalFlag[bool] `help:"Verbose output"`
	Child   conga.Command[Child]     `summary:"Child"`
}

// Child redeclares the root's flag.
type Child struct {
	Verbose conga.OptionalFlag[bool] `help:"Shadowed"`
}

// Run executes the child.
func (c *Child) Run(ctx context.Context, session *conga.Session) error { return nil }
