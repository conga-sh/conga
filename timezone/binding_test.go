package timezone_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/timezone"
)

//nolint:paralleltest // timezone package tests mutate the process-global ZONEINFO environment variable.
func TestLocation(t *testing.T) {
	cli := new(timezoneTestCLI)
	app := conga.New(cli).
		Args([]string{"-z", "America/New_York"}).
		Use(timezone.RegisterLocation)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "America/New_York", cli.Zone.Get().String())
}

//nolint:paralleltest // timezone package tests mutate the process-global ZONEINFO environment variable.
func TestLocation_InvalidZone(t *testing.T) {
	app := conga.New[timezoneTestCLI]().
		Args([]string{"-z", "Mars/Crater"}).
		Use(timezone.RegisterLocation)

	err := app.Run()

	assert.Error(t, err)
	_, isUsage := errors.AsType[*conga.UsageError](err)
	assert.True(t, isUsage)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `unknown time zone "Mars/Crater" for flag --zone`, err.Error())

	_, wantCause := time.LoadLocation("Mars/Crater")
	cause := errors.Unwrap(errors.Unwrap(err))
	assert.True(t, cause != nil)
	assert.Equal(t, wantCause.Error(), cause.Error())
}

//nolint:paralleltest // timezone package tests mutate the process-global ZONEINFO environment variable.
func TestLocation_TrimmingAndEmptyInput(t *testing.T) {
	t.Run("trimmed valid zone", func(t *testing.T) {
		cli := new(timezoneTestCLI)
		app := conga.New(cli).
			Args([]string{"-z", " UTC"}).
			Use(timezone.RegisterLocation)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "UTC", cli.Zone.Get().String())
	})

	t.Run("padded invalid zone quotes trimmed", func(t *testing.T) {
		app := conga.New[timezoneTestCLI]().
			Args([]string{"-z", " Mars/Base "}).
			Use(timezone.RegisterLocation)

		err := app.Run()

		assert.Error(t, err)
		_, isUsage := errors.AsType[*conga.UsageError](err)
		assert.True(t, isUsage)
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, `unknown time zone "Mars/Base" for flag --zone`, err.Error())

		_, wantCause := time.LoadLocation("Mars/Base")
		cause := errors.Unwrap(errors.Unwrap(err))
		assert.True(t, cause != nil)
		assert.Equal(t, wantCause.Error(), cause.Error())
	})

	for _, blank := range []string{"", "   "} {
		t.Run("empty or whitespace", func(t *testing.T) {
			app := conga.New[timezoneTestCLI]().
				Args([]string{"-z", blank}).
				Use(timezone.RegisterLocation)

			err := app.Run()

			assert.Error(t, err)
			_, isUsage := errors.AsType[*conga.UsageError](err)
			assert.True(t, isUsage)
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, `invalid time zone "" for flag --zone`, err.Error())
		})
	}
}

//nolint:paralleltest // timezone package tests mutate the process-global ZONEINFO environment variable.
func TestLocation_Completion(t *testing.T) {
	var buffer bytes.Buffer

	app := conga.New[timezoneTestCLI]().
		EnableCompletion().
		Stdout(&buffer).
		Use(timezone.RegisterLocation).
		Args([]string{"__complete", "export", "--zone", ""})

	err := app.Run()

	assert.NoError(t, err)
	assert.Contains(t, buffer.String(), `"value":"America/New_York"`)
}

type timezoneTestCLI struct {
	Zone conga.OptionalFlag[*time.Location] `short:"z"`
}

func (c *timezoneTestCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}
