package dotenv_test

import (
	"os"
	"testing"
)

// skipIfFileModesBypassed skips a test whose chmod-based permission setup does
// not take effect: a root or container run can read path despite its mode
// bits.
func skipIfFileModesBypassed(t *testing.T, path string) {
	t.Helper()

	file, err := os.Open(path)
	if err == nil {
		_ = file.Close()

		t.Skip("running with privileges that bypass file modes")
	}
}
