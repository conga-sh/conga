package timezone_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/timezone"
)

func TestLocation(t *testing.T) {
	t.Parallel()
	assertZoneInfoUnset(t)

	cli := new(timezoneTestCLI)
	app := conga.New(cli).
		Args([]string{"-z", "America/New_York"}).
		Use(timezone.RegisterLocation)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "America/New_York", cli.Zone.Get().String())
}

func TestLocation_InvalidZone(t *testing.T) {
	t.Parallel()
	assertZoneInfoUnset(t)

	app := conga.New[timezoneTestCLI]().
		Args([]string{"-z", "Mars/Crater"}).
		Use(timezone.RegisterLocation)

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `unknown time zone "Mars/Crater" for flag --zone`, err.Error())

	_, wantCause := time.LoadLocation("Mars/Crater")
	cause := errors.Unwrap(errors.Unwrap(err))
	assert.EqualError(t, cause, wantCause.Error())
}

func TestLocation_TrimmingAndEmptyInput(t *testing.T) {
	t.Parallel()
	assertZoneInfoUnset(t)

	t.Run("trimmed valid zone", func(t *testing.T) {
		t.Parallel()
		assertZoneInfoUnset(t)

		cli := new(timezoneTestCLI)
		app := conga.New(cli).
			Args([]string{"-z", " UTC"}).
			Use(timezone.RegisterLocation)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "UTC", cli.Zone.Get().String())
	})

	t.Run("padded invalid zone quotes trimmed", func(t *testing.T) {
		t.Parallel()
		assertZoneInfoUnset(t)

		app := conga.New[timezoneTestCLI]().
			Args([]string{"-z", " Mars/Base "}).
			Use(timezone.RegisterLocation)

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, `unknown time zone "Mars/Base" for flag --zone`, err.Error())

		_, wantCause := time.LoadLocation("Mars/Base")
		cause := errors.Unwrap(errors.Unwrap(err))
		assert.EqualError(t, cause, wantCause.Error())
	})

	for _, blank := range []string{"", "   "} {
		t.Run("empty or whitespace", func(t *testing.T) {
			t.Parallel()
			assertZoneInfoUnset(t)

			app := conga.New[timezoneTestCLI]().
				Args([]string{"-z", blank}).
				Use(timezone.RegisterLocation)

			err := app.Run()

			assert.Error(t, err)
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, `invalid time zone "" for flag --zone`, err.Error())
		})
	}
}

func TestLocation_Completion(t *testing.T) {
	t.Parallel()
	assertZoneInfoUnset(t)

	var buffer bytes.Buffer

	app := conga.New[timezoneTestCLI]().
		EnableCompletion().
		Stdout(&buffer).
		Use(timezone.RegisterLocation).
		Args([]string{"__complete", "export", "--zone", ""})

	err := app.Run()

	assert.NoError(t, err)

	var result exportResult

	assert.NoError(t, json.Unmarshal(buffer.Bytes(), &result))
	assert.Equal(t, exportDirectives{
		KeepOrder: false,
		Messages:  []string{},
		NoPrefix:  false,
		NoSpace:   false,
	}, result.Directives)
	assert.Equal(t, "", result.Usage)

	index := slices.IndexFunc(result.Candidates, func(candidate exportCandidate) bool {
		return candidate.Value == "America/New_York"
	})
	assertx.GreaterOrEqual(t, index, 0)
	assert.Equal(t, exportCandidate{
		Value:       "America/New_York",
		Display:     "America/New_York",
		Description: expectedZoneDescription("America/New_York"),
		Tag:         "timezones",
	}, result.Candidates[index])
}

type exportCandidate struct {
	Value       string `json:"value"`
	Display     string `json:"display"`
	Description string `json:"description"`
	Style       string `json:"style"`
	Tag         string `json:"tag"`
	Alias       bool   `json:"alias"`
}

type exportDirectives struct {
	KeepOrder bool     `json:"keeporder"`
	Messages  []string `json:"messages"`
	NoPrefix  bool     `json:"noprefix"`
	NoSpace   bool     `json:"nospace"`
}

type exportResult struct {
	Candidates []exportCandidate `json:"candidates"`
	Directives exportDirectives  `json:"directives"`
	Usage      string            `json:"usage"`
}

func expectedZoneDescription(zoneName string) string {
	for _, baseDir := range []string{
		"/usr/share/zoneinfo",
		"/usr/share/lib/zoneinfo",
		"/usr/lib/zoneinfo",
		"/etc/zoneinfo",
		"/var/db/timezone/zoneinfo",
	} {
		for _, tabName := range []string{"zone1970.tab", "zone.tab"} {
			data, err := os.ReadFile(filepath.Join(baseDir, tabName))
			if err != nil {
				continue
			}

			for line := range strings.SplitSeq(string(data), "\n") {
				fields := strings.Fields(line)
				if len(fields) >= 4 && fields[2] == zoneName {
					return strings.Join(fields[3:], " ")
				}
			}

			return ""
		}
	}

	return ""
}

type timezoneTestCLI struct {
	Zone conga.OptionalFlag[*time.Location] `short:"z"`
}

func (c *timezoneTestCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func assertZoneInfoUnset(t *testing.T) {
	t.Helper()

	assert.Equal(t, "", os.Getenv("ZONEINFO"))
}
