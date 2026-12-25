package render_test

import (
	"os"
	"testing"
)

// TestMain clears COLUMNS so golden screens render at the engine default width,
// and LS_COLORS so path candidates keep the built-in styles, regardless of the
// invoking shell.
func TestMain(m *testing.M) {
	os.Unsetenv("COLUMNS")
	os.Unsetenv("LS_COLORS")

	os.Exit(m.Run())
}
