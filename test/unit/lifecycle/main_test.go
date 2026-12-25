package lifecycle_test

import (
	"os"
	"testing"
)

// TestMain clears COLUMNS so golden screens render at the engine default width
// regardless of the invoking shell.
func TestMain(m *testing.M) {
	os.Unsetenv("COLUMNS")

	os.Exit(m.Run())
}
