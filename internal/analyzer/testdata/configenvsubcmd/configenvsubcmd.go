// Package configenvsubcmd verifies that an invalid ConfigFile on a
// subcommand does not mask the root decoder config env collision check.
package configenvsubcmd

import (
	"context"

	"github.com/conga-sh/conga"
)

type Child struct {
	ConfigFile conga.ConfigFile `bogus:"x"` // want `^struct Child field ConfigFile: unknown struct tag "bogus"$`
}

func (c *Child) Run(ctx context.Context, session *conga.Session) error { return nil }

type Root struct {
	Config conga.OptionalFlag[string] `env:"APP_CONFIG"` // want `^struct Root field Config: environment variable "APP_CONFIG" is bound by both the config file variable and flag --config$`
	Child  conga.Command[Child]
}

var _ = conga.New[Root]().EnvPrefix("APP").RegisterDecoder(".yaml", nil)
