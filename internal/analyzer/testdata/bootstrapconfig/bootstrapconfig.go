// Package bootstrapconfig covers a bootstrap field that also declares a
// config tag: bootstrap fields are read before config files load, so the
// combination is rejected.
package bootstrapconfig

import (
	"context"

	"github.com/conga-sh/conga"
)

type BootstrapConfig struct {
	Dir conga.OptionalFlag[string] `bootstrap:"true" config:"dir"` // want `^struct BootstrapConfig field Dir: tag "bootstrap" cannot be combined with tag "config"$`
}

func (c *BootstrapConfig) Bootstrap(ctx context.Context, b *conga.Bootstrap) error { return nil }

func (c *BootstrapConfig) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[BootstrapConfig]()
