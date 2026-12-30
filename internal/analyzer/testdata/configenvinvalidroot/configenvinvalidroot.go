// Package configenvinvalidroot verifies that an invalid root ConfigFile
// suppresses the decoder-based config env collision check.
package configenvinvalidroot

import (
	"context"

	"github.com/conga-sh/conga"
)

type Root struct {
	ConfigFile conga.ConfigFile           `bogus:"x"` // want `^struct Root field ConfigFile: unknown struct tag "bogus"$`
	Config     conga.OptionalFlag[string] `env:"APP_CONFIG"`
}

func (r *Root) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[Root]().EnvPrefix("APP").RegisterDecoder(".yaml", nil)
