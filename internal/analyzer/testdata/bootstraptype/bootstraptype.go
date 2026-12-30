// Package bootstraptype covers the bootstrap type restriction: struct-valued
// fields, and conga.FileContent (which reads its file while parsing), are
// rejected because bootstrap coercion must stay cheap and free of I/O.
package bootstraptype

import (
	"context"

	"github.com/conga-sh/conga"
)

type BootstrapType struct {
	Input conga.OptionalFlag[conga.File]            `bootstrap:"true"` // want `^struct BootstrapType field Input: bootstrap fields must be scalars, slices of scalars, or maps of scalars$`
	Files conga.OptionalFlag[map[string]conga.File] `bootstrap:"true"` // want `^struct BootstrapType field Files: bootstrap fields must be scalars, slices of scalars, or maps of scalars$`
}

func (c *BootstrapType) Bootstrap(ctx context.Context, b *conga.Bootstrap) error { return nil }

func (c *BootstrapType) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[BootstrapType]()

type BootstrapFileContent struct {
	Seed        conga.OptionalFlag[conga.FileContent]            `bootstrap:"true"` // want `^struct BootstrapFileContent field Seed: tag "bootstrap" is not supported on conga\.FileContent$`
	Seeds       conga.OptionalFlag[[]conga.FileContent]          `bootstrap:"true"` // want `^struct BootstrapFileContent field Seeds: tag "bootstrap" is not supported on conga\.FileContent$`
	Contents    conga.OptionalFlag[map[string]conga.FileContent] `bootstrap:"true"` // want `^struct BootstrapFileContent field Contents: tag "bootstrap" is not supported on conga\.FileContent$`
	ContentKeys conga.OptionalFlag[map[conga.FileContent]string] `bootstrap:"true"` // want `^struct BootstrapFileContent field ContentKeys: tag "bootstrap" is not supported on conga\.FileContent$`
}

func (c *BootstrapFileContent) Bootstrap(ctx context.Context, b *conga.Bootstrap) error { return nil }

func (c *BootstrapFileContent) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[BootstrapFileContent]()
