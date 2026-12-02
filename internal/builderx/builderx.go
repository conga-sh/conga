// Package builderx writes multiple strings to a strings.Builder in one call.
//
// Go inlines strings.Builder.WriteString and WriteByte, repeating their
// copyCheck and append bodies at every call site. Keeping WriteStrings
// non-inlined holds that body once so multi-part writes stay compact.
package builderx

import "strings"

// WriteStrings writes each part in parts to builder in order.
//
//go:noinline
func WriteStrings(builder *strings.Builder, parts ...string) {
	for _, part := range parts {
		builder.WriteString(part)
	}
}
