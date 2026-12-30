// Package sessionroot tests the Session.Root[T]() static verification rule.
package sessionroot

import (
	"context"

	"github.com/conga-sh/conga"

	"congalint.test/fixtures/bar"
	"congalint.test/fixtures/sessionrootlib"
)

type WrongCLI struct{}

func (w *WrongCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type ChildCLI struct{}

func (c *ChildCLI) Run(ctx context.Context, session *conga.Session) error {
	_ = session.Root[WrongCLI]() // want `^Session\.Root\[T\] type WrongCLI does not match application root command RootCLI$`
	_ = session.Root[*RootCLI]() // want `^Session\.Root\[T\] type \*RootCLI does not match application root command RootCLI$`
	_ = session.Root[bar.Blob]() // want `^Session\.Root\[T\] type bar\.Blob does not match application root command RootCLI$`
	_ = (*conga.Session).Root[WrongCLI](session) // want `^Session\.Root\[T\] type WrongCLI does not match application root command RootCLI$`
	_ = sessionrootlib.Box[int](1)
	_ = sessionrootlib.Root[int]()
	_ = (&sessionrootlib.Session{}).Root[int]()
	_ = session.Root[RootCLI]()

	return nil
}

type RootCLI struct {
	Child conga.Command[ChildCLI] `name:"child"`
}

func (r *RootCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[RootCLI]()
