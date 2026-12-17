//go:build shelltest

package shell_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/test/shell"
)

// TestValidPath table-tests ValidPath. Clean paths pass, and paths containing
// a space, dollar sign, single quote or equals fail.
func TestValidPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "clean path", path: "/tmp/conga_shelltest", want: true},
		{name: "empty path", path: "", want: false},
		{name: "path with space", path: "/tmp/conga shelltest", want: false},
		{name: "path with dollar", path: "/tmp/conga$root", want: false},
		{name: "path with single quote", path: "/tmp/conga'root", want: false},
		{name: "path with equals", path: "/tmp/conga=root", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if test.want {
				assert.True(t, shell.ValidPath(test.path))
			} else {
				assert.False(t, shell.ValidPath(test.path))
			}
		})
	}
}
