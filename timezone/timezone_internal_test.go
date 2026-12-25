package timezone

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga/internal/assertx"
)

//go:embed testdata/fixtures/zone1970_malformed.tab
var fixtureZone1970Malformed []byte

func TestFallbackTimezones(t *testing.T) {
	t.Parallel()

	items := fallbackTimezones()

	assert.NotZero(t, items)
	assert.Equal(t, "timezones", items[0].Tag)

	foundNY := false

	for _, item := range items {
		if item.Value == "America/New_York" {
			foundNY = true

			break
		}
	}

	assert.True(t, foundNY)
}

func TestParseZoneTabReader_MalformedAndValid(t *testing.T) {
	t.Parallel()

	items := parseZoneTabReader(bytes.NewReader(fixtureZone1970Malformed))

	assertx.Len(t, items, 2)
	assert.Equal(t, "America/New_York", items[0].Value)
	assert.Equal(t, "Eastern Time", items[0].Description)
	assert.Equal(t, "Europe/London", items[1].Value)
	assert.Equal(t, "", items[1].Description)
}

func TestParseZoneTabReader_ErrorReturnsNil(t *testing.T) {
	t.Parallel()

	partialInput := "US +4042-07400 America/New_York Eastern Time\n"
	errorReader := iotest.ErrReader(errors.New("simulated stream error"))

	assert.Zero(t, parseZoneTabReader(io.MultiReader(strings.NewReader(partialInput), errorReader)))
}

func TestParseZoneTabReader_SingleWordComment(t *testing.T) {
	t.Parallel()

	items := parseZoneTabReader(strings.NewReader("US\t+4042-07400\tAmerica/New_York\tEastern\n"))

	assertx.Len(t, items, 1)
	assert.Equal(t, "America/New_York", items[0].Value)
	assert.Equal(t, "Eastern", items[0].Description)
}
