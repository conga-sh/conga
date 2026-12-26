package tagspecsallow

import (
	"bytes"
	"context"
	"testing"

	"github.com/conga-sh/conga"
)

func TestTagSpecsAllowAppRuns(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer

	app := conga.New[App]().
		AllowTags(extra...).
		Args([]string{"--route", "checkout"}).
		Stdout(&stdout).
		Stderr(&stderr)

	if err := app.RunContext(context.Background()); err != nil {
		t.Fatalf("App failed: %v\n%s", err, stderr.String())
	}
}
