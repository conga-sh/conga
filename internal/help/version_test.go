package help_test

import (
	"encoding/json/v2"
	"fmt"
	"runtime"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/help"
)

func TestVersionSummary(t *testing.T) {
	t.Parallel()

	t.Run("explicit version", func(t *testing.T) {
		t.Parallel()

		summary := help.VersionSummary("testapp", "1.0.0")

		assert.Equal(t, "testapp has version 1.0.0 built with "+runtime.Version(), summary)
	})

	t.Run("empty version defaults to dev", func(t *testing.T) {
		t.Parallel()

		summary := help.VersionSummary("testapp", "")

		assert.Equal(t, "testapp has version dev built with "+runtime.Version(), summary)
	})
}

func TestVersionDetailed(t *testing.T) {
	t.Parallel()

	t.Run("explicit version", func(t *testing.T) {
		t.Parallel()

		detailed := help.VersionDetailed("testapp", "1.0.0")

		assert.Equal(t, fmt.Sprintf("testapp:\n Version:    1.0.0\n Go version: %s\n OS/Arch:    %s/%s", runtime.Version(), runtime.GOOS, runtime.GOARCH), detailed)
	})

	t.Run("empty version defaults to dev", func(t *testing.T) {
		t.Parallel()

		detailed := help.VersionDetailed("testapp", "")

		assert.Equal(t, fmt.Sprintf("testapp:\n Version:    dev\n Go version: %s\n OS/Arch:    %s/%s", runtime.Version(), runtime.GOOS, runtime.GOARCH), detailed)
	})
}

func TestVersionJSON(t *testing.T) {
	t.Parallel()

	var decoded map[string]any

	assert.NoError(t, json.Unmarshal([]byte(help.VersionJSON("1.0.0")), &decoded))
	assert.Equal(t, "1.0.0", decoded["version"])
	assert.Equal(t, false, decoded["modified"])
	assert.Equal[any](t, runtime.GOOS, decoded["os"])
	assert.Equal[any](t, runtime.GOARCH, decoded["arch"])
}

func TestGetBuildInfo(t *testing.T) {
	t.Parallel()

	info := help.GetBuildInfo("")
	assert.Equal(t, "dev", info.Version)
	assert.NotZero(t, info.GoVersion)
	assert.NotZero(t, info.OS)
	assert.NotZero(t, info.Arch)
}
