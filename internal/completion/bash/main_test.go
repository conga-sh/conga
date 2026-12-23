package bash_test

import (
	"os"
	"testing"

	"github.com/conga-sh/conga/internal/completion/wire"
)

// TestMain clears the bash-native completion variables. A developer's shell
// exports COMP_WORDBREAKS through the generated snippet, which would otherwise
// change what the tests relying on the default observe.
func TestMain(m *testing.M) {
	os.Unsetenv(wire.EnvCompLine)
	os.Unsetenv(wire.EnvCompPoint)
	os.Unsetenv(wire.EnvCompType)
	os.Unsetenv(wire.EnvCompWordbreaks)

	os.Exit(m.Run())
}
