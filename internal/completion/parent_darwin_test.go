//go:build darwin

//nolint:testpackage // white-box: exercises unexported parentProcess
package completion

import (
	"os"
	"testing"

	"github.com/alecthomas/assert/v2"
)

func TestParentProcess_OwnProcess(t *testing.T) {
	t.Parallel()

	ppid, command, err := parentProcess(os.Getpid())

	assert.NoError(t, err)
	assert.Equal(t, os.Getppid(), ppid)
	assert.Equal(t, os.Args[0], command)
}
