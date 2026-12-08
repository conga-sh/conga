package conga

import (
	"context"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/configdata"
)

type documentValidateCLI struct {
	Host OptionalFlag[string]
	Port OptionalFlag[int]
}

func (c *documentValidateCLI) Run(_ context.Context, _ *Session) error { return nil }

func TestConfigDocument_ValidateCollectsOriginsBeforeAMarshalFailure(t *testing.T) {
	t.Parallel()

	cmd, err := New[documentValidateCLI]().buildSpec()
	assert.NoError(t, err)

	var document ConfigDocument

	document.From("first").String("host", "h")
	document.From("second").Text("port", time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC))

	origins, err := document.validate(cmd, configdata.New())

	assert.Equal(t, "Time.MarshalText: year outside of range [0,9999]", err.Error())
	assert.Equal(t, []string{"first", "second"}, origins)
}

func TestConfigDocument_ValidateDropsOriginsOfOverwrittenEntries(t *testing.T) {
	t.Parallel()

	cmd, err := New[documentValidateCLI]().buildSpec()
	assert.NoError(t, err)

	var document ConfigDocument

	document.From("first").String("host", "h1")
	document.From("second").String("host", "h2")
	document.From("third").Int("port", 1)

	origins, err := document.validate(cmd, configdata.New())

	assert.NoError(t, err)
	assert.Equal(t, []string{"second", "third"}, origins)
}

func TestConfigDocument_MapWritesEntriesInSortedKeyOrder(t *testing.T) {
	t.Parallel()

	var document ConfigDocument

	document.From("origin").Map("labels", map[string]string{
		"e": "5", "c": "3", "h": "8", "a": "1", "g": "7", "b": "2", "f": "6", "d": "4",
	})

	paths := make([][]string, 0, len(document.entries))

	for _, entry := range document.entries {
		paths = append(paths, entry.path)
	}

	assert.Equal(t, [][]string{
		{"labels", "a"}, {"labels", "b"}, {"labels", "c"}, {"labels", "d"},
		{"labels", "e"}, {"labels", "f"}, {"labels", "g"}, {"labels", "h"},
	}, paths)
}
