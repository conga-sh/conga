//go:build windows

//nolint:testpackage // white-box: exercises unexported parentProcess
package completion

import (
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"
)

func TestParentProcess_FindsShellAncestor(t *testing.T) {
	t.Parallel()

	switch os.Getenv("CONGA_TEST_PARENT_ROLE") {
	case "shell":
		childExe := os.Getenv("CONGA_TEST_PARENT_CHILD_EXE")
		command := exec.CommandContext(t.Context(), childExe, "-test.run=^TestParentProcess_FindsShellAncestor$")
		command.Env = append(os.Environ(), "CONGA_TEST_PARENT_ROLE=child")

		output, err := command.CombinedOutput()

		assert.NoError(t, err, "%s", string(output))

		return
	case "child":
		ppid, execFile, err := parentProcess(os.Getpid())

		assert.NoError(t, err)
		assert.Zero(t, ppid)
		assert.Equal(t, "fish.exe", execFile)

		return
	}

	originalExe, err := os.Executable()
	assert.NoError(t, err)

	shellExe := filepath.Join(t.TempDir(), "fish.exe")
	copyExecutable(t, originalExe, shellExe)

	command := exec.CommandContext(t.Context(), shellExe, "-test.run=^TestParentProcess_FindsShellAncestor$")
	command.Env = append(
		os.Environ(),
		"CONGA_TEST_PARENT_ROLE=shell",
		"CONGA_TEST_PARENT_CHILD_EXE="+originalExe,
	)

	output, err := command.CombinedOutput()

	assert.NoError(t, err, "%s", string(output))
}

func TestParentProcess_InvalidOrMissingPID(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		pid  int
	}{
		{name: "zero pid", pid: 0},
		{name: "negative pid", pid: -1},
		{name: "odd positive pid not present in snapshot", pid: math.MaxInt32},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			ppid, execFile, err := parentProcess(testCase.pid)

			assert.IsError(t, err, os.ErrNotExist)
			assert.Zero(t, ppid)
			assert.Zero(t, execFile)
		})
	}
}

func copyExecutable(t *testing.T, sourcePath, destinationPath string) {
	t.Helper()

	source, err := os.Open(sourcePath)
	assert.NoError(t, err)

	defer func() { _ = source.Close() }()

	destination, err := os.OpenFile(destinationPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	assert.NoError(t, err)

	_, err = io.Copy(destination, source)
	assert.NoError(t, err)
	assert.NoError(t, destination.Close())
}
