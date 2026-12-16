package system

import (
	"bytes"
	"os/user"
	"slices"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/conga-sh/conga/internal/assertx"

	_ "embed"

	"github.com/conga-sh/conga/predict"
)

var (
	// System account file payloads in passwd(5) and group(5) format.
	//go:embed testdata/fixtures/group
	fixtureGroup []byte

	//go:embed testdata/fixtures/group_malformed
	fixtureGroupMalformed []byte

	//go:embed testdata/fixtures/passwd
	fixturePasswd []byte

	//go:embed testdata/fixtures/passwd_malformed
	fixturePasswdMalformed []byte
)

func TestDefaultLocales(t *testing.T) {
	t.Parallel()

	locales := fallbackLocales()

	assertx.Greater(t, len(locales), 0)
	assert.SliceContains(t, locales, "en_US.UTF-8")
	assert.SliceContains(t, locales, "C")
	assert.SliceContains(t, locales, "POSIX")
}

func TestScanLocales_AllOfferedParse(t *testing.T) {
	t.Parallel()

	items := scanLocales()

	assertx.Greater(t, len(items), 0)

	for _, item := range items {
		assert.NoError(t, parseLocale(item.Value), "offered locale %q", item.Value)
	}
}

func TestFallbackLocales_DefensiveClone(t *testing.T) {
	t.Parallel()

	first := fallbackLocales()
	first[0] = "mutated"

	assert.NotEqual(t, first[0], fallbackLocales()[0])
}

func TestParsePasswdReader(t *testing.T) {
	t.Parallel()

	items := parsePasswdReader(bytes.NewReader(fixturePasswd))

	assertx.Len(t, items, 7)

	aliceIndex := slices.IndexFunc(items, func(item predict.Item) bool { return item.Value == "alice" })
	assertx.GreaterOrEqual(t, aliceIndex, 0)
	assert.Equal(t, "Alice Smith", items[aliceIndex].Description)
	assert.Equal(t, "users", items[aliceIndex].Tag)

	charlieIndex := slices.IndexFunc(items, func(item predict.Item) bool { return item.Value == "charlie" })
	assertx.GreaterOrEqual(t, charlieIndex, 0)
	assert.Equal(t, "/home/charlie", items[charlieIndex].Description)
}

func TestParsePasswdReader_MalformedAndDuplicateLinesSkipped(t *testing.T) {
	t.Parallel()

	items := parsePasswdReader(bytes.NewReader(fixturePasswdMalformed))

	assertx.Len(t, items, 1)
	assert.Equal(t, "root", items[0].Value)
}

func TestParseGroupReader(t *testing.T) {
	t.Parallel()

	items := parseGroupReader(bytes.NewReader(fixtureGroup))

	assertx.Len(t, items, 8)

	sudoIndex := slices.IndexFunc(items, func(item predict.Item) bool { return item.Value == "sudo" })
	assertx.GreaterOrEqual(t, sudoIndex, 0)
	assert.Equal(t, "GID: 27 (alice,bob)", items[sudoIndex].Description)

	dockerIndex := slices.IndexFunc(items, func(item predict.Item) bool { return item.Value == "docker" })
	assertx.GreaterOrEqual(t, dockerIndex, 0)
	assert.Equal(t, "GID: 999 (alice)", items[dockerIndex].Description)
}

func TestParseGroupReader_MalformedLinesSkipped(t *testing.T) {
	t.Parallel()

	items := parseGroupReader(bytes.NewReader(fixtureGroupMalformed))

	assertx.Len(t, items, 2)
	assert.Equal(t, "root", items[0].Value)
	assert.Equal(t, "GID: 0", items[0].Description)
	assert.Equal(t, "wheel", items[1].Value)
}

func TestUserAndGroup_Lookup(t *testing.T) {
	t.Parallel()

	t.Run("empty user rejected", func(t *testing.T) {
		t.Parallel()

		empty := User("")

		_, err := empty.Lookup()

		assert.Error(t, err)
		assert.IsError(t, err, errEmptyUser)
	})

	t.Run("unknown user wrapped with context", func(t *testing.T) {
		t.Parallel()

		missing := User("no-such-user-conga-test")

		_, err := missing.Lookup()

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "user lookup")
	})

	t.Run("current user resolved", func(t *testing.T) {
		t.Parallel()

		current, err := user.Current()
		assert.NoError(t, err)

		found, err := User(current.Username).Lookup()

		assert.NoError(t, err)
		assert.Equal(t, current.Uid, found.Uid)
	})

	t.Run("empty group rejected", func(t *testing.T) {
		t.Parallel()

		empty := Group("")

		_, err := empty.Lookup()

		assert.Error(t, err)
		assert.IsError(t, err, errEmptyGroup)
	})

	t.Run("unknown group wrapped with context", func(t *testing.T) {
		t.Parallel()

		missing := Group("no-such-group-conga-test")

		_, err := missing.Lookup()

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "group lookup")
	})
}
