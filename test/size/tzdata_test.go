//go:build sizetest

package size_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"
)

// The timezone kit embeds the zone database only where Go finds no zone files,
// so other systems and programs that import just the root package don't carry it.
func TestTimezoneKit_EmbedsZoneDataOnWindowsOnly(t *testing.T) {
	t.Parallel()

	const (
		kitPath  = "../../timezone"
		rootPath = "../.."
	)

	cases := []struct {
		name        string
		goos        string
		packagePath string
		embedded    bool
	}{
		{name: "kit on windows", goos: "windows", packagePath: kitPath, embedded: true},
		{name: "kit on linux", goos: "linux", packagePath: kitPath},
		{name: "kit on darwin", goos: "darwin", packagePath: kitPath},
		{name: "root package on windows", goos: "windows", packagePath: rootPath},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			command := exec.CommandContext(t.Context(), "go", "list", "-deps", testCase.packagePath)
			command.Env = append(os.Environ(), "GOOS="+testCase.goos)

			output, err := command.Output()

			assert.NoError(t, err)

			dependencies := strings.Fields(string(output))
			assert.SliceContains(t, dependencies, "time")

			if testCase.embedded {
				assert.SliceContains(t, dependencies, "time/tzdata")
			} else {
				assert.NotSliceContains(t, dependencies, "time/tzdata")
			}
		})
	}
}
