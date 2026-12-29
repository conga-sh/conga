// Package filex provides shared file and stream utilities for size-limited reads
// and DoS protection limits across CONGA packages.
package filex

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"syscall"

	"github.com/conga-sh/conga/internal/pathx"
)

// ErrFileSizeLimitExceeded indicates a file or stream exceeded the maximum allowed size limit.
var ErrFileSizeLimitExceeded = errors.New("file size limit exceeded")

// ReadLimited reads the file at path up to maxBytes, returning ErrFileSizeLimitExceeded if exceeded.
// Reading a directory fails with syscall.EISDIR on every system.
func ReadLimited(path string, maxBytes int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	defer func() {
		_ = file.Close() //nolint:errcheck // Best-effort file close on return.
	}()

	if fileInfo, err := file.Stat(); err == nil {
		// Windows opens a directory without error and fails the read with a generic system error.
		if fileInfo.IsDir() {
			return nil, &fs.PathError{
				Op:   "read",
				Path: path,
				Err:  syscall.EISDIR,
			}
		}

		if fileInfo.Mode().IsRegular() && fileInfo.Size() > maxBytes {
			return nil, fmt.Errorf("%w: file size %d bytes exceeds maximum limit of %d bytes", ErrFileSizeLimitExceeded, fileInfo.Size(), maxBytes)
		}
	}

	data, err := ReadLimitedReader(file, maxBytes)
	if err != nil {
		if errors.Is(err, ErrFileSizeLimitExceeded) {
			return nil, fmt.Errorf("%w: file size exceeds maximum limit of %d bytes", ErrFileSizeLimitExceeded, maxBytes)
		}

		return nil, err
	}

	return data, nil
}

// ReadLimitedReader reads from r up to maxBytes, returning ErrFileSizeLimitExceeded if exceeded.
func ReadLimitedReader(r io.Reader, maxBytes int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}

	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%w: exceeds maximum limit of %d bytes", ErrFileSizeLimitExceeded, maxBytes)
	}

	return data, nil
}

// DescribePathError describes a failed filesystem operation on typed in
// user-facing prose, for the noun (file, directory, symbolic link, executable,
// config file, .env file) named by the caller.
//
// A missing path reads <noun> "<typed>" does not exist, a permission failure
// reads cannot <verb> <noun> "<typed>" with a permission denied note, and an
// executable lookup miss reads executable "<typed>" not found in $PATH. Every
// other failure reads cannot <verb> <noun> "<typed>" with the underlying
// reason as its note. The verb comes from a *fs.PathError's own Op: open and
// read read, anything else accesses.
//
// The does-not-exist, permission-denied and not-found-in-$PATH rows apply
// only when the cause is a *fs.PathError or *exec.Error; any other cause
// takes the default row. err must be non-nil.
//
// The returned error unwraps to err, so errors.Is and errors.As keep reaching
// the original cause.
func DescribePathError(noun, typed string, err error) error {
	pathErr, isPathError := errors.AsType[*fs.PathError](err)
	_, isExecError := errors.AsType[*exec.Error](err)

	verb := "access"

	if isPathError {
		switch pathErr.Op {
		case "open", "read":
			verb = "read"
		}
	}

	described := &pathError{cause: err}

	switch {
	case (isPathError || isExecError) && errors.Is(err, fs.ErrNotExist):
		described.line = fmt.Sprintf("%s %s does not exist", noun, pathx.Quote(typed))
	case (isPathError || isExecError) && errors.Is(err, fs.ErrPermission):
		described.line = fmt.Sprintf("cannot %s %s %s", verb, noun, pathx.Quote(typed))
		described.note = "permission denied"
	case isExecError && errors.Is(err, exec.ErrNotFound):
		described.line = fmt.Sprintf("executable %s not found in $PATH", pathx.Quote(typed))
	default:
		described.line = fmt.Sprintf("cannot %s %s %s", verb, noun, pathx.Quote(typed))

		if isPathError {
			described.note = pathErr.Err.Error()
		} else {
			described.note = err.Error()
		}
	}

	return described
}

// pathError is the described filesystem failure: line is the user-facing line
// 1, note the detail that does not fit in it, and cause the original error.
type pathError struct {
	line  string
	note  string
	cause error
}

func (e *pathError) Error() string { return e.line }

// Note returns the detail on the failure: permission denied, the errno text,
// or the original error's text.
func (e *pathError) Note() string { return e.note }

func (e *pathError) Unwrap() error { return e.cause }
