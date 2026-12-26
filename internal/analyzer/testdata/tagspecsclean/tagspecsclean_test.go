package tagspecsclean

import (
	"bytes"
	"context"
	"testing"

	"github.com/conga-sh/conga"
)

func TestTagSpecsCleanAppsRun(t *testing.T) {
	t.Parallel()

	t.Run("flag app", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		app := conga.New[FlagApp]().
			Args([]string{"--required", "ok", "--ptr-recv", "checkout"}).
			Stdout(&stdout).
			Stderr(&stderr)

		if err := app.RunContext(context.Background()); err != nil {
			t.Fatalf("FlagApp failed: %v\n%s", err, stderr.String())
		}
	})

	t.Run("arg app", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		app := conga.New[ArgApp]().
			Args([]string{"checkout"}).
			Stdout(&stdout).
			Stderr(&stderr)

		if err := app.RunContext(context.Background()); err != nil {
			t.Fatalf("ArgApp failed: %v\n%s", err, stderr.String())
		}
	})

	t.Run("short arg app", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		app := conga.New[ShortArgApp]().
			Args([]string{"checkout"}).
			Stdout(&stdout).
			Stderr(&stderr)

		if err := app.RunContext(context.Background()); err != nil {
			t.Fatalf("ShortArgApp failed: %v\n%s", err, stderr.String())
		}
	})
}
