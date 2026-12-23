package errors_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

//go:embed testdata/errors/stdin_read_twice.golden
var goldenErrorsStdinReadTwice string

// sourceEven is a domain type whose validator rejects odd values.
type sourceEven int

func (e *sourceEven) UnmarshalText(text []byte) error {
	parsed, err := strconv.Atoi(string(text))
	if err != nil {
		return err
	}

	*e = sourceEven(parsed)

	return nil
}

func (e sourceEven) Validate(_ context.Context) error {
	if e%2 != 0 {
		return fmt.Errorf("value %d is odd", int(e))
	}

	return nil
}

// sourceFlagsCLI declares one flag per value-failure shape, each readable from
// the command line, the environment and the configuration file.
type sourceFlagsCLI struct {
	noopRunner

	Port    conga.OptionalFlag[int]                   `env:"SRC_PORT"   name:"port"`
	Level   conga.OptionalFlag[string]                `enum:"low,high"  env:"SRC_LEVEL" name:"level"`
	Size    conga.OptionalFlag[int]                   `env:"SRC_SIZE"   name:"size"     range:"1..10"`
	Label   conga.OptionalFlag[string]                `env:"SRC_LABEL"  len:"3..5"      name:"label"`
	Zones   conga.OptionalFlag[[]string]              `env:"SRC_ZONES"  items:"2..3"    name:"zones"`
	Limits  conga.OptionalFlag[map[string]int]        `env:"SRC_LIMITS" name:"limits"`
	Evens   conga.OptionalFlag[map[string]sourceEven] `env:"SRC_EVENS"  name:"evens"`
	Single  conga.OptionalFlag[sourceEven]            `env:"SRC_SINGLE" name:"single"`
	Verbose conga.Counter                             `env:"SRC_V"      name:"v"`
}

type sourceDefaultsCLI struct {
	noopRunner

	Port  conga.OptionalFlag[int]               `default:"abc" name:"port"`
	Size  conga.OptionalFlag[int]               `default:"11"  name:"size"  range:"1..10"`
	Items conga.OptionalFlag[map[string]string] `default:"a=1" items:"2..3" name:"items"`
	Even  conga.OptionalFlag[sourceEven]        `default:"3"   name:"even"`
}

type sourceArgCLI struct {
	noopRunner

	Count conga.RequiredArg[int] `name:"<count>"`
}

type sourceRangeArgCLI struct {
	noopRunner

	Count conga.RequiredArg[int] `name:"<count>" range:"1..5"`
}

type sourceDefaultArgCLI struct {
	noopRunner

	Count conga.OptionalArg[int] `default:"abc" name:"[count]"`
}

type sourceStdinCLI struct {
	noopRunner

	First  conga.OptionalFlag[conga.FileContent] `env:"SRC_FIRST"  name:"first"  stdin:"true"`
	Second conga.OptionalFlag[conga.FileContent] `env:"SRC_SECOND" name:"second" stdin:"true"`
}

type errorSourceCase struct {
	name       string
	args       []string
	environ    map[string]string
	config     string
	message    string
	from       string // the origin line, or "" for none
	position   string // the position a config origin ends with, or "" for none
	note       string // the note line, or "" for none
	causeType  string
	usage      bool
	exitCode   int
	usageShown bool
	output     string // the exact output, when the row pins it
}

// TestErrorSources walks every value failure through RunContext and App.Exit
// for each source that can produce it. Only the command line produces a
// *conga.UsageError. Every other source exits 1, and no value failure prints a
// usage block unless it names no flag, argument or feature.
func TestErrorSources(t *testing.T) {
	t.Parallel()

	runErrorSources[sourceFlagsCLI](t, []errorSourceCase{
		// Conversion.
		{
			name:       "flag conversion from the command line",
			args:       []string{"--port", "abc"},
			message:    `invalid integer value "abc" for flag --port`,
			causeType:  "*coerce.numError",
			usage:      true,
			exitCode:   2,
			usageShown: false,
		},
		{
			name:       "flag conversion from the config file",
			config:     `{"port": "abc"}`,
			message:    `invalid integer value "abc" for flag --port`,
			from:       `config key "port"`,
			position:   `, line 1, column 10`,
			causeType:  "*coerce.numError",
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		{
			name:       "counter count from the config file",
			config:     `{"v": "-1"}`,
			message:    `invalid unsigned integer value "-1" for flag --v`,
			from:       `config key "v"`,
			position:   `, line 1, column 7`,
			causeType:  "*intx.Error",
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		{
			name:       "map entry conversion from the command line",
			args:       []string{"--limits", "a=x"},
			message:    `value for key "a": invalid integer value "x" for flag --limits`,
			causeType:  "*conga.mapEntryError",
			usage:      true,
			exitCode:   2,
			usageShown: false,
		},
		{
			name:       "map entry conversion from the config file",
			config:     `{"limits": {"a": "x"}}`,
			message:    `value for key "a": invalid integer value "x" for flag --limits`,
			from:       `config key "limits"`,
			position:   `, line 1, column 18`,
			causeType:  "*conga.mapEntryError",
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		// Constraints.
		{
			name:       "enum from the command line",
			args:       []string{"--level", "mid"},
			message:    `invalid value "mid" for flag --level`,
			note:       `accepted values: low, high`,
			usage:      true,
			exitCode:   2,
			usageShown: false,
		},
		{
			name:       "enum from the config file",
			config:     `{"level": "mid"}`,
			message:    `invalid value "mid" for flag --level`,
			from:       `config key "level"`,
			position:   `, line 1, column 11`,
			note:       `accepted values: low, high`,
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		{
			name:       "range from the command line",
			args:       []string{"--size", "11"},
			message:    `value 11 is out of range [1..10] for flag --size`,
			usage:      true,
			exitCode:   2,
			usageShown: false,
		},
		{
			name:       "range from the config file",
			config:     `{"size": 11}`,
			message:    `value 11 is out of range [1..10] for flag --size`,
			from:       `config key "size"`,
			position:   `, line 1, column 10`,
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		{
			name:       "length from the command line",
			args:       []string{"--label", "ab"},
			message:    `value "ab" length 2 is out of range [3..5] for flag --label`,
			usage:      true,
			exitCode:   2,
			usageShown: false,
		},
		{
			name:       "item count from the command line",
			args:       []string{"--zones", "a"},
			message:    `item count 1 is out of range [2..3] for flag --zones`,
			usage:      true,
			exitCode:   2,
			usageShown: false,
		},
		{
			name:       "item count from the config file",
			config:     `{"zones": ["a"]}`,
			message:    `item count 1 is out of range [2..3] for flag --zones`,
			from:       `config key "zones"`,
			position:   `, line 1, column 11`,
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		// Validation of the converted value.
		{
			name:       "validator from the command line",
			args:       []string{"--single", "3"},
			message:    `value 3 is odd for flag --single`,
			causeType:  "*errors.errorString",
			usage:      true,
			exitCode:   2,
			usageShown: false,
		},
		{
			name:       "map entry validator from the command line",
			args:       []string{"--evens", "a=3"},
			message:    `value 3 is odd for flag --evens entry "a"`,
			causeType:  "*errors.errorString",
			usage:      true,
			exitCode:   2,
			usageShown: false,
		},
		{
			name:       "map entry validator from the config file",
			config:     `{"evens": {"a": "3"}}`,
			message:    `value 3 is odd for flag --evens entry "a"`,
			from:       `config key "evens"`,
			position:   `, line 1, column 17`,
			causeType:  "*errors.errorString",
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		{
			name:       "map entry validator from the config file under a command-line entry",
			config:     `{"evens": {"a": "3"}}`,
			args:       []string{"--evens", "b=2"},
			message:    `value 3 is odd for flag --evens entry "a"`,
			from:       `config key "evens"`,
			position:   `, line 1, column 17`,
			causeType:  "*errors.errorString",
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		// Built-in flags, which only the command line can give.
		{
			name:       "help flag with a bad boolean",
			args:       []string{"--help=maybe"},
			message:    `invalid boolean value "maybe" for flag --help`,
			note:       `expected true or false (or 1 or 0)`,
			causeType:  "*coerce.booleanError",
			usage:      true,
			exitCode:   2,
			usageShown: false,
		},
		{
			name:       "version flag with a bad boolean",
			args:       []string{"--version=maybe"},
			message:    `invalid boolean value "maybe" for flag --version`,
			note:       `expected true or false (or 1 or 0)`,
			causeType:  "*coerce.booleanError",
			usage:      true,
			exitCode:   2,
			usageShown: false,
		},
	})

	runErrorSources[sourceDefaultsCLI](t, []errorSourceCase{
		{
			name:       "flag conversion from a default",
			args:       []string{"--size", "5", "--items", "a=1,b=2", "--even", "2"},
			message:    `invalid integer value "abc" for flag --port`,
			from:       `default value`,
			causeType:  "*coerce.numError",
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		{
			name:       "range from a default",
			args:       []string{"--port", "1", "--items", "a=1,b=2", "--even", "2"},
			message:    `value 11 is out of range [1..10] for flag --size`,
			from:       `default value`,
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		{
			name:       "map item count from a default",
			args:       []string{"--port", "1", "--size", "5", "--even", "2"},
			message:    `item count 1 is out of range [2..3] for flag --items`,
			from:       `default value`,
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		{
			name:       "validator from a default",
			args:       []string{"--port", "1", "--size", "5", "--items", "a=1,b=2"},
			message:    `value 3 is odd for flag --even`,
			from:       `default value`,
			causeType:  "*errors.errorString",
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
	})

	runErrorSources[sourceArgCLI](t, []errorSourceCase{
		{
			name:       "argument conversion from the command line",
			args:       []string{"x"},
			message:    `invalid integer value "x" for argument <count>`,
			causeType:  "*coerce.numError",
			usage:      true,
			exitCode:   2,
			usageShown: false,
		},
	})

	runErrorSources[sourceDefaultArgCLI](t, []errorSourceCase{
		{
			name:       "argument conversion from a default",
			message:    `invalid integer value "abc" for argument [count]`,
			from:       `default value`,
			causeType:  "*coerce.numError",
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
	})

	runErrorSources[sourceRangeArgCLI](t, []errorSourceCase{
		{
			name:       "argument range from the command line",
			args:       []string{"9"},
			message:    `value 9 is out of range [1..5] for argument <count>`,
			usage:      true,
			exitCode:   2,
			usageShown: false,
		},
	})

	runErrorSources[sourceStdinCLI](t, []errorSourceCase{
		// Conflicts that name no flag, argument or feature keep the usage block.
		{
			name:       "stdin read twice from the command line",
			args:       []string{"--first", "-", "--second", "-"},
			message:    `stdin can only be read once`,
			note:       `--first and --second both use "-"`,
			usage:      true,
			exitCode:   2,
			usageShown: true,
			output:     goldenErrorsStdinReadTwice,
		},
	})
}

//nolint:paralleltest // uses t.Setenv
func TestErrorSources_Sequential(t *testing.T) {
	runErrorSourcesSequential[sourceFlagsCLI](t, []errorSourceCase{
		// Conversion.
		{
			name:       "flag conversion from the environment",
			environ:    map[string]string{"SRC_PORT": "abc"},
			message:    `invalid integer value "abc" for flag --port`,
			from:       `environment variable SRC_PORT`,
			causeType:  "*coerce.numError",
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		{
			name:       "counter count from the environment",
			environ:    map[string]string{"SRC_V": "-1"},
			message:    `invalid unsigned integer value "-1" for flag --v`,
			from:       `environment variable SRC_V`,
			causeType:  "*intx.Error",
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		{
			name:       "map entry conversion from the environment",
			environ:    map[string]string{"SRC_LIMITS": "a=x"},
			message:    `value for key "a": invalid integer value "x" for flag --limits`,
			from:       `environment variable SRC_LIMITS`,
			causeType:  "*conga.mapEntryError",
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		// Constraints.
		{
			name:       "enum from the environment",
			environ:    map[string]string{"SRC_LEVEL": "mid"},
			message:    `invalid value "mid" for flag --level`,
			from:       `environment variable SRC_LEVEL`,
			note:       `accepted values: low, high`,
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		{
			name:       "range from the environment",
			environ:    map[string]string{"SRC_SIZE": "11"},
			message:    `value 11 is out of range [1..10] for flag --size`,
			from:       `environment variable SRC_SIZE`,
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		{
			name:       "length from the environment",
			environ:    map[string]string{"SRC_LABEL": "ab"},
			message:    `value "ab" length 2 is out of range [3..5] for flag --label`,
			from:       `environment variable SRC_LABEL`,
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		// Validation of the converted value.
		{
			name:       "validator from the environment",
			environ:    map[string]string{"SRC_SINGLE": "3"},
			message:    `value 3 is odd for flag --single`,
			from:       `environment variable SRC_SINGLE`,
			causeType:  "*errors.errorString",
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		{
			name:       "map entry validator from the environment under a command-line entry",
			environ:    map[string]string{"SRC_EVENS": "a=3"},
			args:       []string{"--evens", "b=2"},
			message:    `value 3 is odd for flag --evens entry "a"`,
			from:       `environment variable SRC_EVENS`,
			causeType:  "*errors.errorString",
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
		{
			name:       "map entry validator from the command line over config and environment entries",
			config:     `{"evens": {"b": "2"}}`,
			environ:    map[string]string{"SRC_EVENS": "c=4"},
			args:       []string{"--evens", "a=3"},
			message:    `value 3 is odd for flag --evens entry "a"`,
			causeType:  "*errors.errorString",
			usage:      true,
			exitCode:   2,
			usageShown: false,
		},
	})

	runErrorSourcesSequential[sourceStdinCLI](t, []errorSourceCase{
		// Conflicts that name no flag, argument or feature keep the usage block.
		{
			name:       "stdin read twice from the environment",
			environ:    map[string]string{"SRC_FIRST": "-", "SRC_SECOND": "-"},
			message:    `stdin can only be read once`,
			note:       `SRC_FIRST and SRC_SECOND both use "-"`,
			usage:      false,
			exitCode:   1,
			usageShown: false,
		},
	})
}

func runErrorSources[T any](t *testing.T, testCases []errorSourceCase) {
	t.Helper()

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertErrorSourceCase[T](t, testCase)
		})
	}
}

func runErrorSourcesSequential[T any](t *testing.T, testCases []errorSourceCase) {
	t.Helper()

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			for key, value := range testCase.environ {
				t.Setenv(key, value)
			}

			assertErrorSourceCase[T](t, testCase)
		})
	}
}

func assertErrorSourceCase[T any](t *testing.T, testCase errorSourceCase) {
	t.Helper()

	app := conga.New[T]().Args(testCase.args)
	if testCase.config != "" {
		app = app.
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, testCase.config)))
	}

	result := runClassification(t, app)

	assert.Error(t, result.err)
	assert.Equal(t, testCase.message, result.err.Error())

	_, isUsage := errors.AsType[*conga.UsageError](result.err)
	assert.Equal(t, testCase.usage, isUsage)
	assert.Equal(t, testCase.causeType, causeTypeOf(result.err))
	assert.Equal(t, testCase.exitCode, result.exitCode)
	assert.Equal(t, testCase.note, errlines.Note(result.err))

	expectedPrefix := "app: error: " + testCase.message + "\n"

	if testCase.from != "" {
		from := testCase.from
		if testCase.config != "" && strings.HasPrefix(from, "config key ") {
			// A config value names its file, which the table can't spell.
			origins := errlines.Origins(result.err)

			assertx.Len(t, origins, 1)
			assert.HasPrefix(t, origins[0], from+` in config file "`)
			assert.HasSuffix(t, origins[0], `config.json"`+testCase.position)

			from = origins[0]
		}

		assert.Equal(t, []string{from}, errlines.Origins(result.err))

		expectedPrefix += "  from: " + from + "\n"
	} else {
		assert.Zero(t, errlines.Origins(result.err))
	}

	if testCase.note != "" {
		expectedPrefix += "  note: " + testCase.note + "\n"
	}

	assert.HasPrefix(t, result.output, expectedPrefix)
	assert.Equal(t, testCase.usageShown, strings.Contains(result.output, "\nUsage:\n"))

	if testCase.output != "" {
		assert.Equal(t, testCase.output, result.output)
	} else if !testCase.usageShown {
		assert.Equal(t, expectedPrefix, result.output)
	}
}

// causeTypeOf names the type of the error behind err, or "" when it has none.
func causeTypeOf(err error) string {
	cause := errors.Unwrap(err)
	if cause == nil {
		return ""
	}

	return fmt.Sprintf("%T", cause)
}
