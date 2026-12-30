// Package shortsmaxrune verifies that utf8.MaxRune is accepted as a valid rune
// literal and still triggers the built-in short pair collision.
package shortsmaxrune

import (
	"context"
	"unicode/utf8"

	"github.com/conga-sh/conga"
)

type App struct{} // want `^built-in --help and --version both claim short flag -\x{10ffff}$`

func (a *App) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[App]().HelpShortFlag(utf8.MaxRune).VersionShortFlag(utf8.MaxRune)
