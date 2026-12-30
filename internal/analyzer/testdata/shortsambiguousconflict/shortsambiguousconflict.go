// Package shortsambiguousconflict verifies that ambiguous HelpShortFlag and
// VersionShortFlag evidence (constant followed by variable) suppresses short
// conflicts on matching root flags.
package shortsambiguousconflict

import (
	"context"

	"github.com/conga-sh/conga"
)

var dynamicRune = 'x'

type App struct {
	Host conga.OptionalFlag[string] `short:"h"`
	Port conga.OptionalFlag[int]    `short:"v"`
}

func (a *App) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[App]().
	HelpShortFlag('h').
	HelpShortFlag(dynamicRune).
	VersionShortFlag('v').
	VersionShortFlag(dynamicRune)
