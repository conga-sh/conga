package filex

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

func TestDescribePathError(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()

	_, directoryReadErr := ReadLimited(directory, 1024)
	assert.Error(t, directoryReadErr)

	getwdErr := &os.SyscallError{Syscall: "getwd", Err: fs.ErrNotExist}
	dotErr := &exec.Error{Name: "tool", Err: exec.ErrDot}

	notADirLine := `cannot read config file "config.yaml"`
	notADirNote := syscall.ENOTDIR.Error()

	if runtime.GOOS == "windows" {
		// On Windows, syscall.ENOTDIR maps to ERROR_PATH_NOT_FOUND (fs.ErrNotExist).
		notADirLine = `config file "config.yaml" does not exist`
		notADirNote = ""
	}

	testCases := []struct {
		name  string
		noun  string
		typed string
		err   error
		line  string
		note  string
	}{
		{
			name:  "missing path",
			noun:  "file",
			typed: "/nope",
			err:   &fs.PathError{Op: "stat", Path: "/nope", Err: fs.ErrNotExist},
			line:  `file "/nope" does not exist`,
		},
		{
			name:  "permission denied on open",
			noun:  "file",
			typed: "secret",
			err:   &fs.PathError{Op: "open", Path: "secret", Err: fs.ErrPermission},
			line:  `cannot read file "secret"`,
			note:  "permission denied",
		},
		{
			name:  "permission denied with backslash path",
			noun:  "file",
			typed: `C:\Users\me\secret`,
			err:   &fs.PathError{Op: "open", Path: `C:\Users\me\secret`, Err: fs.ErrPermission},
			line:  `cannot read file "C:\Users\me\secret"`,
			note:  "permission denied",
		},
		{
			name:  "permission denied on stat",
			noun:  "file",
			typed: "secret",
			err:   &fs.PathError{Op: "stat", Path: "secret", Err: fs.ErrPermission},
			line:  `cannot access file "secret"`,
			note:  "permission denied",
		},
		{
			name:  "not a directory",
			noun:  "config file",
			typed: "config.yaml",
			err:   &fs.PathError{Op: "open", Path: "config.yaml", Err: syscall.ENOTDIR},
			line:  notADirLine,
			note:  notADirNote,
		},
		{
			name:  "too many symbolic links",
			noun:  "directory",
			typed: "loop",
			err:   &fs.PathError{Op: "stat", Path: "loop", Err: syscall.ELOOP},
			line:  `cannot access directory "loop"`,
			note:  syscall.ELOOP.Error(),
		},
		{
			name:  "file name too long",
			noun:  ".env file",
			typed: "long.env",
			err:   &fs.PathError{Op: "open", Path: "long.env", Err: syscall.ENAMETOOLONG},
			line:  `cannot read .env file "long.env"`,
			note:  syscall.ENAMETOOLONG.Error(),
		},
		{
			name:  "directory read",
			noun:  "file",
			typed: directory,
			err:   directoryReadErr,
			line:  `cannot read file "` + directory + `"`,
			note:  syscall.EISDIR.Error(),
		},
		{
			name:  "executable lookup miss",
			noun:  "executable",
			typed: "nosuchtool",
			err:   &exec.Error{Name: "nosuchtool", Err: exec.ErrNotFound},
			line:  `executable "nosuchtool" not found in $PATH`,
		},
		{
			name:  "syscall error missing path takes the default row",
			noun:  "executable",
			typed: "tool",
			err:   getwdErr,
			line:  `cannot access executable "tool"`,
			note:  getwdErr.Error(),
		},
		{
			name:  "exec error permission denied",
			noun:  "executable",
			typed: "tool",
			err:   &exec.Error{Name: "tool", Err: fs.ErrPermission},
			line:  `cannot access executable "tool"`,
			note:  "permission denied",
		},
		{
			name:  "exec error dot",
			noun:  "executable",
			typed: "tool",
			err:   dotErr,
			line:  `cannot access executable "tool"`,
			note:  dotErr.Error(),
		},
		{
			name:  "exec error missing path",
			noun:  "executable",
			typed: "tool",
			err:   &exec.Error{Name: "tool", Err: fs.ErrNotExist},
			line:  `executable "tool" does not exist`,
		},
		{
			name:  "plain error",
			noun:  "file",
			typed: "x",
			err:   errors.New("boom"),
			line:  `cannot access file "x"`,
			note:  "boom",
		},
		{
			name:  "plain error with backslash path",
			noun:  "file",
			typed: `C:\Users\me\x`,
			err:   errors.New("boom"),
			line:  `cannot access file "C:\Users\me\x"`,
			note:  "boom",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			described := DescribePathError(testCase.noun, testCase.typed, testCase.err)

			assert.Equal(t, testCase.line, described.Error())

			describedPath := assertx.ErrorAs[*pathError](t, described)
			assert.Equal(t, testCase.note, describedPath.Note())
			assertx.ErrorCause(t, describedPath, testCase.err)
		})
	}
}

func TestDescribePathError_UnwrapsOriginal(t *testing.T) {
	t.Parallel()

	original := &fs.PathError{Op: "open", Path: "missing", Err: fs.ErrNotExist}

	err := DescribePathError("file", "missing", original)

	assert.IsError(t, err, fs.ErrNotExist)

	pathErr := assertx.ErrorAs[*fs.PathError](t, err)
	assert.Equal(t, original, pathErr)

	assertx.ErrorAs[*pathError](t, err)

	notFound := &exec.Error{Name: "nosuchtool", Err: exec.ErrNotFound}
	execErr := assertx.ErrorAs[*exec.Error](t, DescribePathError("executable", "nosuchtool", notFound))
	assert.Equal(t, "nosuchtool", execErr.Name)
	assertx.Same(t, exec.ErrNotFound, execErr.Err)
}
