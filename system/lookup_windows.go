//go:build windows && !go1.28

package system

import (
	"errors"
	"fmt"
	"os/user"

	"golang.org/x/sys/windows"
)

// On Windows, Go 1.27's os/user returns the bare ERROR_NONE_MAPPED for a name
// that no account has, instead of user.UnknownUserError or
// user.UnknownGroupError (golang/go#73595). lookupUser and lookupGroup return
// the error that Go 1.28 returns. When go.mod reaches 1.28, delete both
// lookup_*.go files and call os/user directly again.

// lookupUser is user.Lookup, reporting a name no account has as a
// user.UnknownUserError.
func lookupUser(name string) (*user.User, error) {
	account, err := user.Lookup(name)
	if err != nil {
		// user.Lookup also looks up the account's domain, which can fail with
		// the same code for an account that exists, so ask about the name alone.
		if _, _, _, sidErr := windows.LookupSID("", name); errors.Is(sidErr, windows.ERROR_NONE_MAPPED) {
			return nil, fmt.Errorf("%w: %w", user.UnknownUserError(name), sidErr)
		}

		return nil, err
	}

	return account, nil
}

// lookupGroup is user.LookupGroup, reporting a name no account has as a
// user.UnknownGroupError.
func lookupGroup(name string) (*user.Group, error) {
	group, err := user.LookupGroup(name)
	if err != nil {
		if errors.Is(err, windows.ERROR_NONE_MAPPED) {
			return nil, fmt.Errorf("%w: %w", user.UnknownGroupError(name), err)
		}

		return nil, err
	}

	return group, nil
}
