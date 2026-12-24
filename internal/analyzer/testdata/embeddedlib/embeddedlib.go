// Package embeddedlib declares structs that the embeddedstructs fixtures embed
// from outside the analyzed package.
package embeddedlib

import "github.com/conga-sh/conga"

// Flags declares a flag that binds wherever the struct is embedded.
type Flags struct {
	Output conga.OptionalFlag[string]
}

// Hidden declares a container that CONGA cannot bind.
type Hidden struct {
	secret conga.OptionalFlag[string]
}

// Read keeps the unexported field used.
func (h *Hidden) Read() string {
	return h.secret.Get()
}
