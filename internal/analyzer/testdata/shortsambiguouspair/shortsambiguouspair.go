// Package shortsambiguouspair verifies that an ambiguous HelpShortFlag
// paired with an unambiguous matching VersionShortFlag suppresses the pair
// collision diagnostic.
package shortsambiguouspair

import (
	"context"

	"github.com/conga-sh/conga"
)

var dynamicRune = 'y'

type App struct{}

func (a *App) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[App]().
	HelpShortFlag('x').
	HelpShortFlag(dynamicRune).
	VersionShortFlag('x')
