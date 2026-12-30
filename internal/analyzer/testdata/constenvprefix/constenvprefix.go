// Package constenvprefix verifies that a const string passed to EnvPrefix is
// resolved so the decoder-based config env collision check still reports.
package constenvprefix

import (
	"context"

	"github.com/conga-sh/conga"
)

const appPrefix = "EDGE"

type App struct {
	Config conga.OptionalFlag[string] `env:"EDGE_CONFIG"` // want `^struct App field Config: environment variable "EDGE_CONFIG" is bound by both the config file variable and flag --config$`
}

func (a *App) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[App]().EnvPrefix(appPrefix).RegisterDecoder(".yaml", nil)
