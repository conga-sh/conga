//go:build windows

package system_test

import (
	"os/user"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/system"
)

// The account names come from the host, so they hold in any Windows language.
func TestRegisterBindings_WrongAccountType(t *testing.T) {
	t.Parallel()

	t.Run("group given as a user", func(t *testing.T) {
		t.Parallel()

		administrators, err := user.LookupGroupId("S-1-5-32-544")
		assert.NoError(t, err)

		_, lookupErr := user.Lookup(administrators.Name)
		assert.Error(t, lookupErr)

		app := conga.New[sysTestCLI]().
			Args([]string{"-u", administrators.Name}).
			Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

		runErr := app.Run()

		assert.Error(t, runErr)
		assertx.ErrorAs[*conga.UsageError](t, runErr)
		assert.Equal(t, 2, app.ExitCode(runErr))
		assert.Equal(t, `cannot look up user "`+administrators.Name+`" for flag --usr`, runErr.Error())
		assert.Zero(t, errlines.Origins(runErr))
		assert.Equal(t, lookupErr.Error(), errlines.Note(runErr))
		assert.Equal(t, "", errlines.Hint(runErr))
	})

	t.Run("user given as a group", func(t *testing.T) {
		t.Parallel()

		current, err := user.Current()
		assert.NoError(t, err)

		_, name, found := strings.Cut(current.Username, `\`)
		assert.True(t, found, "username %q has no domain", current.Username)

		_, lookupErr := user.LookupGroup(name)
		assert.Error(t, lookupErr)

		app := conga.New[sysTestCLI]().
			Args([]string{"-g", name}).
			Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

		runErr := app.Run()

		assert.Error(t, runErr)
		assertx.ErrorAs[*conga.UsageError](t, runErr)
		assert.Equal(t, 2, app.ExitCode(runErr))
		assert.Equal(t, `cannot look up group "`+name+`" for flag --grp`, runErr.Error())
		assert.Zero(t, errlines.Origins(runErr))
		assert.Equal(t, lookupErr.Error(), errlines.Note(runErr))
		assert.Equal(t, "", errlines.Hint(runErr))
	})
}
