package conga_test

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
)

type missingEverythingCLI struct {
	noopRunner

	Host     conga.RequiredFlag[string] `name:"host"`
	User     conga.RequiredFlag[string] `name:"user"`
	Database conga.RequiredFlag[string] `name:"database"`
	Verbose  conga.Counter              `name:"verbose"  oneof:"level"`
	JSON     conga.OptionalFlag[bool]   `name:"json"     oneof:"format"`
	YAML     conga.OptionalFlag[bool]   `name:"yaml"     oneof:"format"`
	TOML     conga.OptionalFlag[bool]   `name:"toml"     oneof:"format"`
	Mode     conga.OptionalFlag[string] `name:"mode"     oneof:"kind"`
	Plain    conga.OptionalFlag[string] `name:"plain"    oneof:"kind"`
	Source   conga.RequiredArg[string]  `name:"<source>"`
	Target   conga.RequiredArg[string]  `name:"<target>"`
}

func TestMissingInputs_ReportsEveryCategoryInOneRun(t *testing.T) {
	t.Parallel()

	var (
		buffer   bytes.Buffer
		exitCode int
	)

	app := conga.New[missingEverythingCLI]().
		Name("app").
		Stderr(&buffer).
		ExitFunc(func(code int) { exitCode = code }).
		Args([]string{})

	err := app.RunContext(t.Context())

	usage := assertUsageError(t, err)
	assert.Equal(t, 2, usage.ExitCode())
	assert.Equal(t, strings.Join([]string{
		"flags --host, --user, --database and --verbose are required",
		"one of --json, --yaml or --toml is required",
		"one of --mode or --plain is required",
		"arguments <source> and <target> are required",
	}, "\n"), err.Error())

	app.Exit(err)

	expectedOutput := strings.Join([]string{
		"app: error: flags --host, --user, --database and --verbose are required",
		"app: error: one of --json, --yaml or --toml is required",
		"app: error: one of --mode or --plain is required",
		"app: error: arguments <source> and <target> are required",
		"",
		"Usage:",
		"  app --host=STRING --user=STRING --database=STRING --verbose (--json | --yaml | --toml) (--mode=STRING | --plain=STRING) <source> <target>",
		"",
		"Run 'app --help' for more information.",
		"",
	}, "\n")

	assert.Equal(t, 2, exitCode)
	assert.Equal(t, expectedOutput, buffer.String())
}

func TestMissingInputs_SingularAndPluralForms(t *testing.T) {
	t.Parallel()

	type oneFlagCLI struct {
		noopRunner

		Host conga.RequiredFlag[string] `name:"host"`
	}

	type twoFlagsCLI struct {
		noopRunner

		Host conga.RequiredFlag[string] `name:"host"`
		User conga.RequiredFlag[string] `name:"user"`
	}

	type oneArgCLI struct {
		noopRunner

		Source conga.RequiredArg[string] `name:"<source>"`
	}

	type threeArgsCLI struct {
		noopRunner

		Source conga.RequiredArg[string] `name:"<source>"`
		Middle conga.RequiredArg[string] `name:"<middle>"`
		Target conga.RequiredArg[string] `name:"<target>"`
	}

	testCases := []struct {
		name     string
		run      func() error
		expected string
	}{
		{name: "one flag", run: func() error { return conga.New[oneFlagCLI]().Args(nil).RunContext(t.Context()) }, expected: "flag --host is required"},
		{name: "two flags", run: func() error { return conga.New[twoFlagsCLI]().Args(nil).RunContext(t.Context()) }, expected: "flags --host and --user are required"},
		{name: "one argument", run: func() error { return conga.New[oneArgCLI]().Args(nil).RunContext(t.Context()) }, expected: "argument <source> is required"},
		{name: "three arguments", run: func() error { return conga.New[threeArgsCLI]().Args(nil).RunContext(t.Context()) }, expected: "arguments <source>, <middle> and <target> are required"},
		{name: "arguments after a given one", run: func() error { return conga.New[threeArgsCLI]().Args([]string{"a"}).RunContext(t.Context()) }, expected: "arguments <middle> and <target> are required"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := testCase.run()

			usage := assertUsageError(t, err)
			assert.Equal(t, 2, usage.ExitCode())
			assert.Equal(t, testCase.expected, err.Error())
		})
	}
}

type missingDefaultedArgsCLI struct {
	noopRunner

	Name   conga.RequiredArg[string]            `default:"world"    name:"<name>"`
	Labels conga.RequiredArg[map[string]string] `default:"env=prod" name:"<labels...>"`
}

type missingDefaultedSliceCLI struct {
	noopRunner

	Name  conga.RequiredArg[string]   `default:"world" name:"<name>"`
	Items conga.RequiredArg[[]string] `default:"a,b"   name:"<items...>"`
}

func TestMissingInputs_DefaultedRequiredArgsAreSatisfied(t *testing.T) {
	t.Parallel()

	t.Run("scalar and map", func(t *testing.T) {
		t.Parallel()

		cli := new(missingDefaultedArgsCLI)

		err := conga.New(cli).Args(nil).RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "world", cli.Name.Get())
		assert.Equal(t, map[string]string{"env": "prod"}, cli.Labels.Get())
	})

	t.Run("scalar and slice", func(t *testing.T) {
		t.Parallel()

		cli := new(missingDefaultedSliceCLI)

		err := conga.New(cli).Args(nil).RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "world", cli.Name.Get())
		assert.Equal(t, []string{"a", "b"}, cli.Items.Get())
	})
}

type missingPriorityCLI struct {
	noopRunner

	Host  conga.RequiredFlag[string] `name:"host"`
	Port  conga.OptionalFlag[int]    `name:"port"  range:"1..100"`
	Left  conga.OptionalFlag[bool]   `name:"left"  xor:"side"`
	Right conga.OptionalFlag[bool]   `name:"right" xor:"side"`
}

func TestMissingInputs_ValueAndGroupErrorsComeFirst(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		args     []string
		expected string
	}{
		{name: "range violation", args: []string{"--port", "500"}, expected: "value 500 is out of range [1..100] for flag --port"},
		{name: "group conflict", args: []string{"--left", "--right"}, expected: "flags --left and --right are mutually exclusive"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := conga.New[missingPriorityCLI]().Args(testCase.args).RunContext(t.Context())

			assertUsageError(t, err)
			assert.Equal(t, testCase.expected, err.Error())
		})
	}
}

type missingStdinCLI struct {
	noopRunner

	Host  conga.RequiredFlag[string]           `name:"host"`
	Input conga.RequiredArg[conga.FileContent] `name:"<input>"`
}

type countingReader struct {
	reads int
}

func (r *countingReader) Read([]byte) (int, error) {
	r.reads++

	return 0, io.EOF
}

func TestMissingInputs_NoStdinIsReadWhileFlagsAreMissing(t *testing.T) {
	t.Parallel()

	reader := new(countingReader)

	err := conga.New[missingStdinCLI]().
		Stdin(reader).
		Args([]string{"-"}).
		RunContext(t.Context())

	assertUsageError(t, err)
	assert.Equal(t, "flag --host is required", err.Error())
	assert.Equal(t, 0, reader.reads)
}

func TestMissingInputs_WhySkipsMissingInputs(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	err := conga.New[missingEverythingCLI]().
		EnableWhy().
		Stdout(&buffer).
		Args([]string{"--why"}).
		RunContext(t.Context())

	assert.NoError(t, err)
	assert.Contains(t, buffer.String(), "--host")
}

type missingValueCLI struct {
	noopRunner

	Replicas conga.OptionalFlag[int]               `name:"replicas"`
	Count    conga.OptionalFlag[int]               `name:"count"       placeholder:"COUNT"`
	Port     conga.RequiredFlag[int]               `name:"port"`
	Limit    conga.OptionalFlag[int]               `default:"7"        name:"limit"`
	Name     conga.OptionalFlag[string]            `aliases:"ns"       name:"name"         short:"n"`
	Tags     conga.OptionalFlag[[]string]          `name:"tags"        short:"t"`
	Labels   conga.OptionalFlag[map[string]string] `name:"labels"      short:"l"`
	Input    conga.OptionalFlag[conga.File]        `name:"input"`
	Config   conga.ConfigFile                      `name:"config-file"`
}

func TestMissingInputs_FlagValueNamesTheTypedFlagAndPlaceholder(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		args     []string
		expected string
	}{
		{name: "type metavar", args: []string{"--replicas"}, expected: "flag --replicas=INT requires a value"},
		{name: "custom placeholder", args: []string{"--count"}, expected: "flag --count=COUNT requires a value"},
		{name: "required flag", args: []string{"--port"}, expected: "flag --port=INT requires a value"},
		{name: "default is not shown", args: []string{"--limit"}, expected: "flag --limit=INT requires a value"},
		{name: "alias", args: []string{"--ns"}, expected: "flag --ns=STRING requires a value"},
		{name: "short", args: []string{"-n"}, expected: "flag -n STRING requires a value"},
		{name: "slice", args: []string{"--tags"}, expected: "flag --tags=STRING requires a value"},
		{name: "short slice", args: []string{"-t"}, expected: "flag -t STRING requires a value"},
		{name: "map", args: []string{"--labels"}, expected: "flag --labels=KEY=VALUE requires a value"},
		{name: "short map", args: []string{"-l"}, expected: "flag -l KEY=VALUE requires a value"},
		{name: "file", args: []string{"--input"}, expected: "flag --input=FILE requires a value"},
		{name: "config file", args: []string{"--config-file"}, expected: "flag --config-file=PATH requires a value"},
		{name: "before terminator", args: []string{"--replicas", "--"}, expected: "flag --replicas=INT requires a value"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := conga.New[missingValueCLI]().
				RegisterDecoder(".json", json.Decode).
				Args(testCase.args).
				RunContext(t.Context())

			usage := assertUsageError(t, err)
			assert.Equal(t, testCase.expected, err.Error())
			assert.Equal(t, "", usage.Hint())
		})
	}
}

type typedSubjectCLI struct {
	noopRunner

	All     conga.OptionalFlag[bool] `name:"all"     short:"a"`
	Color   conga.OptionalFlag[bool] `name:"color"   negatable:"true"`
	Verbose conga.Counter            `aliases:"loud" name:"verbose"   short:"v"`
}

func TestMissingInputs_ValuelessFlagsNameTheTypedFlag(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		args     []string
		expected string
	}{
		{name: "counter alias", args: []string{"--loud=2"}, expected: "flag --loud does not take a value"},
		{name: "negated flag", args: []string{"--no-color=true"}, expected: "flag --no-color does not take a value"},
		{name: "short counter", args: []string{"-v=2"}, expected: "flag -v does not take a value"},
		{name: "cluster ending in a counter", args: []string{"-av=2"}, expected: "flag -v does not take a value"},
		{name: "repeated counter cluster", args: []string{"-vv=2"}, expected: "flag -v does not take a value"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := conga.New[typedSubjectCLI]().Args(testCase.args).RunContext(t.Context())

			usage := assertUsageError(t, err)
			assert.Equal(t, testCase.expected, err.Error())
			assert.Equal(t, "", usage.Hint())
		})
	}
}

type missingHelpCLI struct {
	noopRunner

	Port conga.OptionalFlag[int]      `default:"8080" name:"port"`
	Name conga.OptionalFlag[string]   `default:"web"  name:"name"`
	Tags conga.OptionalFlag[[]string] `name:"tags"`
}

func TestMissingInputs_HelpStillShowsFormattedDefaults(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	err := conga.New[missingHelpCLI]().
		Stdout(&buffer).
		Args([]string{"--help"}).
		RunContext(t.Context())

	assert.NoError(t, err)
	assert.Contains(t, buffer.String(), "--port=8080")
	assert.Contains(t, buffer.String(), `--name="web"`)
	assert.Contains(t, buffer.String(), "--tags=STRING,...")
}

func TestMissingInputs_OperandAfterTerminatorNeverSuggestsACommand(t *testing.T) {
	t.Parallel()

	type deployCLI struct{ noopRunner }

	type branchCLI struct {
		Deploy conga.Command[deployCLI] `name:"deploy" summary:"Deploy"`
	}

	testCases := []struct {
		name     string
		args     []string
		expected string
	}{
		{name: "near miss", args: []string{"--", "deplo"}, expected: `unexpected argument "deplo"`},
		{name: "exact name", args: []string{"--", "deploy"}, expected: `unexpected argument "deploy"`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := conga.New[branchCLI]().Args(testCase.args).RunContext(t.Context())

			usage := assertUsageError(t, err)
			assert.Equal(t, testCase.expected, err.Error())
			assert.Equal(t, "", usage.Hint())
		})
	}
}

type missingEnvPriorityCLI struct {
	noopRunner

	Host conga.RequiredFlag[string] `name:"host"`
	Port conga.OptionalFlag[int]    `env:"CONGA_TEST_MISSING_PORT" name:"port" range:"1..100"`
}

func TestMissingInputs_EnvironmentValueErrorComesBeforeMissingFlag(t *testing.T) {
	t.Setenv("CONGA_TEST_MISSING_PORT", "500")

	var (
		buffer   bytes.Buffer
		exitCode int
	)

	app := conga.New[missingEnvPriorityCLI]().
		Name("app").
		Stderr(&buffer).
		ExitFunc(func(code int) { exitCode = code }).
		Args([]string{})

	err := app.RunContext(t.Context())

	assertNotUsageError(t, err)
	assert.Equal(t, "value 500 is out of range [1..100] for flag --port", err.Error())

	app.Exit(err)

	assert.Equal(t, 1, exitCode)
	assert.Equal(t, "app: error: value 500 is out of range [1..100] for flag --port\n  from: environment variable CONGA_TEST_MISSING_PORT\n", buffer.String())
}

func TestMissingInputs_SingleMissingFlagIsABareUsageError(t *testing.T) {
	t.Parallel()

	type oneFlagCLI struct {
		noopRunner

		Host conga.RequiredFlag[string] `name:"host"`
	}

	err := conga.New[oneFlagCLI]().Args(nil).RunContext(t.Context())

	assert.Equal(t, "*conga.UsageError", fmt.Sprintf("%T", err))
	assert.Equal(t, "flag --host is required", err.Error())
}
