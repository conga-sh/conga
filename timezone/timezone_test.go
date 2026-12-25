package timezone_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
	"github.com/conga-sh/conga/timezone"
)

//go:embed testdata/fixtures/zone1970.tab
var fixtureZone1970 []byte

//nolint:paralleltest // timezone package tests mutate the process-global ZONEINFO environment variable.
func TestTimezones_Execution(t *testing.T) {
	result := timezone.Timezones().Invoke(predict.Context{})

	assert.NotZero(t, result.Items, "expected timezone candidates")

	values := itemValues(result.Items)
	assert.SliceContains(t, values, "UTC")
	assert.True(t, slices.Contains(values, "America/New_York") || slices.Contains(values, "Europe/London"))

	for _, item := range result.Items {
		assert.Equal(t, "timezones", item.Tag)
		assert.Equal(t, item.Value, item.Display)
	}
}

func TestTimezones_ParseZoneTab(t *testing.T) {
	tmpDir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "zone1970.tab"), fixtureZone1970, 0600))
	t.Setenv("ZONEINFO", tmpDir)

	result := timezone.Timezones().Invoke(predict.Context{})

	values := itemValues(result.Items)
	assert.SliceContains(t, values, "America/New_York")
	assert.SliceContains(t, values, "America/Chicago")
	assert.SliceContains(t, values, "America/Los_Angeles")
	assert.SliceContains(t, values, "Europe/London")
	assert.SliceContains(t, values, "Europe/Paris")
	assert.SliceContains(t, values, "Asia/Tokyo")
	assert.SliceContains(t, values, "Australia/Sydney")
	assert.SliceContains(t, values, "Antarctica/Vostok")
	assert.SliceContains(t, values, "UTC")

	for _, item := range result.Items {
		if item.Value == "America/New_York" {
			assert.Equal(t, "Eastern Time", item.Description)
			assert.Equal(t, "timezones", item.Tag)
		}
	}
}

func TestTimezones_DirectoryTraversal(t *testing.T) {
	tmpDir := t.TempDir()
	zoneSubDir := filepath.Join(tmpDir, "CustomRegion")
	assert.NoError(t, os.MkdirAll(zoneSubDir, 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(zoneSubDir, "CustomCity"), []byte("dummy tzdata"), 0o644))

	etcDir := filepath.Join(tmpDir, "Etc")
	assert.NoError(t, os.MkdirAll(etcDir, 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(etcDir, "UTC"), []byte("dummy tzdata"), 0o644))

	// Symlinked posix directory should be skipped
	assert.NoError(t, os.Symlink(zoneSubDir, filepath.Join(tmpDir, "posix")))

	t.Setenv("ZONEINFO", tmpDir)

	result := timezone.Timezones().Invoke(predict.Context{})

	values := itemValues(result.Items)
	assert.SliceContains(t, values, "CustomRegion/CustomCity")
	assert.SliceContains(t, values, "Etc/UTC", "expected Etc/UTC to be included")
	assert.NotSliceContains(t, values, "posix", "expected symlinked posix directory to be excluded")
	assert.SliceContains(t, values, "UTC")
}

func TestTimezones_ExcludesNonZoneFiles(t *testing.T) {
	tmpDir := t.TempDir()
	americaDir := filepath.Join(tmpDir, "America")
	assert.NoError(t, os.MkdirAll(americaDir, 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(americaDir, "New_York"), []byte("dummy"), 0o644))

	nonZoneFiles := []string{
		"localtime",
		"posixrules",
		"tzdata.zi",
		"leapseconds",
		"+VERSION",
		"factory",
		"iso3166.tab",
		"leap-seconds.list",
		"custom.tab",
		"custom.list",
		"custom.zi",
	}
	for _, f := range nonZoneFiles {
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, f), []byte("dummy"), 0o644))
	}

	t.Setenv("ZONEINFO", tmpDir)

	result := timezone.Timezones().Invoke(predict.Context{})

	values := itemValues(result.Items)
	assert.SliceContains(t, values, "America/New_York")

	for _, f := range nonZoneFiles {
		assert.NotSliceContains(t, values, f, "expected non-zone file %q to be excluded", f)
	}
}

func TestTimezones_ZoneinfoDirectoryNames(t *testing.T) {
	t.Run("posix", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "posix")
		populateZoneDir(t, dir)
		t.Setenv("ZONEINFO", dir)

		result := timezone.Timezones().Invoke(predict.Context{})

		assert.Equal(t, []string{"UTC", "Mars/Base"}, itemValues(result.Items))
	})

	t.Run("right", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "right")
		populateZoneDir(t, dir)
		t.Setenv("ZONEINFO", dir)

		result := timezone.Timezones().Invoke(predict.Context{})

		assert.Equal(t, []string{"UTC", "Mars/Base"}, itemValues(result.Items))
	})

	t.Run("hidden", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), ".zi")
		populateZoneDir(t, dir)
		t.Setenv("ZONEINFO", dir)

		result := timezone.Timezones().Invoke(predict.Context{})

		assert.Equal(t, []string{"UTC", "Mars/Base"}, itemValues(result.Items))
	})

	t.Run("symlink", func(t *testing.T) {
		parent := t.TempDir()
		target := filepath.Join(parent, "zones")
		populateZoneDir(t, target)

		link := filepath.Join(parent, "link")
		assert.NoError(t, os.Symlink(target, link))
		t.Setenv("ZONEINFO", link)

		result := timezone.Timezones().Invoke(predict.Context{})

		assert.Equal(t, []string{"UTC", "Mars/Base"}, itemValues(result.Items))
	})
}

func TestTimezones_ZoneinfoFileFallsBack(t *testing.T) {
	file := filepath.Join(t.TempDir(), "zoneinfo.zip")
	assert.NoError(t, os.WriteFile(file, []byte("not a dir"), 0o644))
	t.Setenv("ZONEINFO", file)

	result := timezone.Timezones().Invoke(predict.Context{})

	values := itemValues(result.Items)
	assert.SliceContains(t, values, "UTC")
	assert.SliceContains(t, values, "America/New_York")
	assert.NotSliceContains(t, values, ".")
}

func TestTimezones_EmptyZone1970TabFallsThroughToZoneTab(t *testing.T) {
	dir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "zone1970.tab"), nil, 0o600))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "zone.tab"), fixtureZone1970, 0o600))
	t.Setenv("ZONEINFO", dir)

	result := timezone.Timezones().Invoke(predict.Context{})

	assert.Equal(t, []string{
		"UTC",
		"America/New_York",
		"America/Chicago",
		"America/Los_Angeles",
		"Europe/London",
		"Europe/Paris",
		"Asia/Tokyo",
		"Australia/Sydney",
		"Antarctica/Vostok",
	}, itemValues(result.Items))
}

func TestTimezones_SymlinkToFileIncluded(t *testing.T) {
	dir := t.TempDir()
	region := filepath.Join(dir, "CustomRegion")
	alias := filepath.Join(dir, "CustomAlias")

	assert.NoError(t, os.MkdirAll(region, 0o755))
	assert.NoError(t, os.MkdirAll(alias, 0o755))

	target := filepath.Join(region, "CustomCity")
	assert.NoError(t, os.WriteFile(target, []byte("dummy tzdata"), 0o644))
	assert.NoError(t, os.Symlink(target, filepath.Join(alias, "AliasCity")))
	t.Setenv("ZONEINFO", dir)

	result := timezone.Timezones().Invoke(predict.Context{})

	assert.Equal(t, []string{"UTC", "CustomAlias/AliasCity", "CustomRegion/CustomCity"}, itemValues(result.Items))
}

func TestTimezones_SymlinkToDirExcluded(t *testing.T) {
	dir := t.TempDir()
	region := filepath.Join(dir, "CustomRegion")
	assert.NoError(t, os.MkdirAll(region, 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(region, "CustomCity"), []byte("dummy tzdata"), 0o644))
	assert.NoError(t, os.Symlink(region, filepath.Join(dir, "CustomAlias")))
	t.Setenv("ZONEINFO", dir)

	result := timezone.Timezones().Invoke(predict.Context{})

	assert.Equal(t, []string{"UTC", "CustomRegion/CustomCity"}, itemValues(result.Items))
	assert.NotSliceContains(t, itemValues(result.Items), "CustomAlias")
}

func TestTimezones_UnreadableZoneSubdirFallsBack(t *testing.T) {
	dir := t.TempDir()
	goodDir := filepath.Join(dir, "A_Region")
	assert.NoError(t, os.MkdirAll(goodDir, 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(goodDir, "GoodCity"), []byte("dummy tzdata"), 0o644))

	blockedDir := filepath.Join(dir, "B_Blocked")
	assert.NoError(t, os.MkdirAll(blockedDir, 0o755))
	assert.NoError(t, os.Chmod(blockedDir, 0o000))

	t.Cleanup(func() { _ = os.Chmod(blockedDir, 0o700) })

	if _, err := os.ReadDir(blockedDir); err == nil {
		t.Skip("file permissions are bypassed in this environment")
	}

	t.Setenv("ZONEINFO", dir)

	result := timezone.Timezones().Invoke(predict.Context{})

	values := itemValues(result.Items)
	assert.NotSliceContains(t, values, "A_Region/GoodCity")
	assert.SliceContains(t, values, "America/New_York")
	assert.SliceContains(t, values, "UTC")
}

func populateZoneDir(t *testing.T, dir string) {
	t.Helper()

	files := []string{
		filepath.Join(dir, "Mars", "Base"),
		filepath.Join(dir, "posix", "Mars", "Base"),
		filepath.Join(dir, "right", "Mars", "Base"),
		filepath.Join(dir, ".hidden", "Mars", "Base"),
	}
	for _, f := range files {
		assert.NoError(t, os.MkdirAll(filepath.Dir(f), 0o755))
		assert.NoError(t, os.WriteFile(f, []byte("dummy tzdata"), 0o644))
	}
}

func itemValues(items []predict.Item) []string {
	return slicex.Map(items, func(item predict.Item) string { return item.Value })
}
