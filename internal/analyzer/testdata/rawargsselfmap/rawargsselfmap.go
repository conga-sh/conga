// Package rawargsselfmap verifies that a self-parsing map in RequiredArg
// counts as a scalar before RawArgs.
package rawargsselfmap

import (
	"context"

	"github.com/conga-sh/conga"
)

// SelfParsingMap implements encoding.TextUnmarshaler, so it is a scalar value.
type SelfParsingMap map[string]string

func (m *SelfParsingMap) UnmarshalText(text []byte) error { return nil }

type App struct {
	Labels conga.RequiredArg[SelfParsingMap]
	Rest   conga.RawArgs
}

func (a *App) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[App]()
