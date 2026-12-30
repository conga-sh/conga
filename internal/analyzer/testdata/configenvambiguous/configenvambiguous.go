// Package configenvambiguous verifies that an ambiguous EnvPrefix does not
// suppress a collision against a root ConfigFile with an explicit env tag.
package configenvambiguous

import (
	"context"

	"github.com/conga-sh/conga"
)

var dynamicPrefix = "APP"

type App struct {
	ConfigFile conga.ConfigFile        `env:"APP_CFG" help:"Config file"`
	Port       conga.OptionalFlag[int] `env:"APP_CFG" help:"Port"` // want `^struct App field Port: environment variable "APP_CFG" is bound by both flag --config-file and flag --port$`
}

func (a *App) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[App]().EnvPrefix(dynamicPrefix)
