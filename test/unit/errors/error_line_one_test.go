package errors_test

import (
	"fmt"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/network"
	"github.com/conga-sh/conga/system"
	"github.com/conga-sh/conga/uri"
)

// lineOneCLI declares one flag per built-in parser whose failure carries
// pieces below its first line.
type lineOneCLI struct {
	noopRunner

	Enabled conga.OptionalFlag[bool]               `env:"L1_ENABLED" name:"enabled"`
	When    conga.OptionalFlag[time.Time]          `env:"L1_WHEN"    name:"when"`
	Site    conga.OptionalFlag[*url.URL]           `env:"L1_SITE"    name:"site"`
	Labels  conga.OptionalFlag[map[string]string]  `env:"L1_LABELS"  name:"labels"`
	Port    conga.OptionalFlag[network.Port]       `env:"L1_PORT"    name:"port"`
	Status  conga.OptionalFlag[network.HTTPStatus] `env:"L1_STATUS"  name:"status"`
	Process conga.OptionalFlag[system.PID]         `env:"L1_PID"     name:"pid"`
}

// lineOneFeatures declares the feature the feature-value case sets.
type lineOneFeatures struct {
	Level int `enum:"1,2"`
}

// lineOneFeatureCLI gates a flag behind a feature.
type lineOneFeatureCLI struct {
	noopRunner

	Features conga.Features[lineOneFeatures] `env:"L1_FEATURES" flag:"feature-gates"`
}

// lineOneSchemaCLI declares a tag the schema build rejects with a note and a
// hint.
type lineOneSchemaCLI struct {
	noopRunner

	Port conga.OptionalFlag[int] `bogus:"x" name:"port"`
}

// lineOneConfigCLI declares one flag a strict config document can misspell.
type lineOneConfigCLI struct {
	noopRunner

	Port conga.OptionalFlag[int] `name:"port"`
}

type lineOneCase struct {
	name     string
	args     []string
	environ  map[string]string
	expected string
}

func TestErrorLineOne_EveryTypeWithPieces(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"prot": 1}`)
	missingEnv := filepath.Join(t.TempDir(), "missing.env")

	runLineOneCases[outputCLI](t, []lineOneCase{
		{
			name:     "a usage error",
			args:     []string{"--level", "mid"},
			expected: `invalid value "mid" for flag --level`,
		},
	})

	t.Run("a feature value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[lineOneFeatureCLI]().
			EnableFeatures().
			Args([]string{"--feature-gates", "level=01"})

		err := app.RunContext(t.Context())

		assertLineOne(t, err, `invalid integer value "01" for feature "level"`, true)
	})

	t.Run("a schema", func(t *testing.T) {
		t.Parallel()

		app := conga.New[lineOneSchemaCLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertLineOne(t, err, `struct lineOneSchemaCLI field Port: unknown struct tag "bogus"`, true)
	})

	t.Run("a strict config document", func(t *testing.T) {
		t.Parallel()

		app := conga.New[lineOneConfigCLI]().
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args(nil)

		err := app.RunContext(t.Context())

		assertLineOne(t, err, `unknown key "prot" in command "app"`, true)
	})

	t.Run("a .env file", func(t *testing.T) {
		t.Parallel()

		app := conga.New[lineOneConfigCLI]().
			Dotenv(missingEnv).
			Args(nil)

		err := app.RunContext(t.Context())

		assertLineOne(t, err, fmt.Sprintf(".env file %q does not exist", missingEnv), false)
	})

	t.Run("a missing config decoder", func(t *testing.T) {
		t.Parallel()

		app := conga.New[configFlagCLI]().Args([]string{"--config", "x.json"})

		err := app.RunContext(t.Context())

		assertLineOne(t, err, `flag --config requires a registered config decoder`, true)
	})

	t.Run("an unknown shell", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outputSubcommandCLI]().
			EnableCompletion().
			Args([]string{"completion", "bogus"})

		err := app.RunContext(t.Context())

		assertLineOne(t, err, `unknown shell "bogus"`, true)
	})
}

//nolint:paralleltest // uses t.Setenv
func TestErrorLineOne_EveryTypeWithPieces_Sequential(t *testing.T) {
	runLineOneCasesSequential[outputCLI](t, []lineOneCase{
		{
			name:     "a byte size",
			environ:  map[string]string{"TOOL_LIMIT": "5XB"},
			expected: `unknown byte size unit "XB" in "5XB" for flag --limit`,
		},
		{
			name:     "a duration",
			environ:  map[string]string{"TOOL_TIMEOUT": "30"},
			expected: `invalid duration "30" for flag --timeout`,
		},
		{
			name:     "an integer with a leading zero",
			environ:  map[string]string{"TOOL_MODE": "0755"},
			expected: `invalid unsigned integer value "0755" for flag --mode`,
		},
	})

	runLineOneCasesSequential[lineOneCLI](t, []lineOneCase{
		{
			name:     "a boolean",
			environ:  map[string]string{"L1_ENABLED": "maybe"},
			expected: `invalid boolean value "maybe" for flag --enabled`,
		},
		{
			name:     "a time",
			environ:  map[string]string{"L1_WHEN": "noon"},
			expected: `invalid time "noon" for flag --when`,
		},
		{
			name:     "a URL",
			environ:  map[string]string{"L1_SITE": "example.com"},
			expected: `invalid URL "example.com" for flag --site`,
		},
		{
			name:     "a map pair",
			environ:  map[string]string{"L1_LABELS": "novalue"},
			expected: `invalid key-value pair "novalue" for flag --labels`,
		},
		{
			name:     "a network port",
			environ:  map[string]string{"L1_PORT": "0"},
			expected: `invalid port "0" for flag --port`,
		},
		{
			name:     "an HTTP status",
			environ:  map[string]string{"L1_STATUS": "700"},
			expected: `invalid HTTP status "700" for flag --status`,
		},
		{
			name:     "a process ID",
			environ:  map[string]string{"L1_PID": "0"},
			expected: `invalid PID "0" for flag --pid`,
		},
	})
}

func runLineOneCases[T any](t *testing.T, cases []lineOneCase) {
	t.Helper()

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[T]().Args(testCase.args)

			err := app.RunContext(t.Context())

			assertLineOne(t, err, testCase.expected, true)
		})
	}
}

func runLineOneCasesSequential[T any](t *testing.T, cases []lineOneCase) {
	t.Helper()

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			for name, value := range testCase.environ {
				t.Setenv(name, value)
			}

			app := conga.New[T]().Use(uri.RegisterURL).Args(testCase.args)

			err := app.RunContext(t.Context())

			assertLineOne(t, err, testCase.expected, true)
		})
	}
}

func assertLineOne(t *testing.T, err error, expected string, expectPieces bool) {
	t.Helper()

	assert.Error(t, err)
	assert.Equal(t, expected, err.Error())
	assert.NotContains(t, err.Error(), "\n")

	resolved := conga.DiagnosticOf(err)

	assert.Equal(t, expected, resolved.Message())

	// The pieces exist, so their absence from line 1 means something. A
	// .env read failure names its file on line 1 and has none.
	hasPieces := resolved.Note() != "" || resolved.Hint() != "" || len(resolved.Origins()) > 0

	assert.Equal(t, expectPieces, hasPieces)
}
