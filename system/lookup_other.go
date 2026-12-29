//go:build !windows || go1.28

package system

import "os/user"

// lookupUser is user.Lookup. See lookup_windows.go for the build that differs.
func lookupUser(name string) (*user.User, error) {
	return user.Lookup(name)
}

// lookupGroup is user.LookupGroup. See lookup_windows.go for the build that
// differs.
func lookupGroup(name string) (*user.Group, error) {
	return user.LookupGroup(name)
}
