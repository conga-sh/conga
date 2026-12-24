package errors_test

import (
	"net/url"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

// resourceID identifies a resource of kind T. It parses its own text, so
// messages name it by its type instead of the kind word "string".
type resourceID[T any] string

func (r *resourceID[T]) UnmarshalText(text []byte) error {
	*r = resourceID[T](text)

	return nil
}

// resourceCLI takes resource IDs from the command line or a config file.
type resourceCLI struct {
	noopRunner

	Config conga.ConfigFile `name:"config-file"`

	Owner  conga.OptionalFlag[resourceID[url.URL]]            `name:"owner"`
	Labels conga.OptionalFlag[map[resourceID[url.URL]]string] `name:"labels"`
}

// A message names a generic type either by its help placeholder (a missing
// value) or by its noun (a value or a map key). The field shapes behind the
// placeholder are rows of spec.TestFlagMetavar.
func TestErrors_GenericTypeNamedWithoutItsArguments(t *testing.T) {
	t.Parallel()

	t.Run("flag without a value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[resourceCLI]().
			Name("app").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--owner"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "flag --owner=RESOURCE-ID requires a value", err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		usageErr := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "app", usageErr.CommandPath())
		assert.Equal(t, 2, usageErr.ExitCode())
		assert.Equal(t, 2, app.ExitCode(err))
	})

	t.Run("list for a scalar in a config file", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, `{"owner":["a"]}`)
		app := conga.New[resourceCLI]().
			Name("app").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "invalid resource ID value for flag --owner", err.Error())
		assert.Equal(t, []string{`config key "owner" in config file "` + path + `", line 1, column 10`}, errlines.Origins(err))
		assert.Equal(t, "got a list", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("empty map key in a config file", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, `{"labels":{"":"x"}}`)
		app := conga.New[resourceCLI]().
			Name("app").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "invalid resource ID key for flag --labels", err.Error())
		assert.Equal(t, []string{`config key "labels" in config file "` + path + `", line 1, column 12`}, errlines.Origins(err))
		assert.Equal(t, "key is empty", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})
}
