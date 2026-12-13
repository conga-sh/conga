package codestyleflagoff

import (
	"context"
	"testing"

	"github.com/conga-sh/conga"
)

type CLI struct{}

func (c *CLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

func TestChainedWhenFlagOff(t *testing.T) {
	t.Parallel()

	_ = conga.New[CLI]().Name("off").Args(nil).Run()
}
