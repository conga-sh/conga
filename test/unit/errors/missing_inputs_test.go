package errors_test

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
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

	usage := assertx.ErrorAs[*conga.UsageError](t, err)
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

func assertMissingUsage(t *testing.T, err error, expected string) {
	t.Helper()

	usage := assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, usage.ExitCode())
	assert.Equal(t, expected, err.Error())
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

	t.Run("one flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[oneFlagCLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertMissingUsage(t, err, "flag --host is required")
	})

	t.Run("two flags", func(t *testing.T) {
		t.Parallel()

		app := conga.New[twoFlagsCLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertMissingUsage(t, err, "flags --host and --user are required")
	})

	t.Run("one argument", func(t *testing.T) {
		t.Parallel()

		app := conga.New[oneArgCLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertMissingUsage(t, err, "argument <source> is required")
	})

	t.Run("three arguments", func(t *testing.T) {
		t.Parallel()

		app := conga.New[threeArgsCLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertMissingUsage(t, err, "arguments <source>, <middle> and <target> are required")
	})

	t.Run("arguments after a given one", func(t *testing.T) {
		t.Parallel()

		app := conga.New[threeArgsCLI]().Args([]string{"a"})

		err := app.RunContext(t.Context())

		assertMissingUsage(t, err, "arguments <middle> and <target> are required")
	})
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
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "world", cli.Name.Get())
		assert.Equal(t, map[string]string{"env": "prod"}, cli.Labels.Get())
	})

	t.Run("scalar and slice", func(t *testing.T) {
		t.Parallel()

		cli := new(missingDefaultedSliceCLI)
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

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

			app := conga.New[missingPriorityCLI]().Args(testCase.args)

			err := app.RunContext(t.Context())

			assertx.ErrorAs[*conga.UsageError](t, err)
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
	app := conga.New[missingStdinCLI]().
		Stdin(reader).
		Args([]string{"-"})

	err := app.RunContext(t.Context())

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "flag --host is required", err.Error())
	assert.Equal(t, 0, reader.reads)
}

func TestMissingInputs_WhyReportsMissingInputs(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[missingEverythingCLI]().
		EnableWhy().
		Stdout(&buffer).
		Args([]string{"--why"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, strings.Join([]string{
		"flags --host, --user, --database and --verbose are required",
		"one of --json, --yaml or --toml is required",
		"one of --mode or --plain is required",
		"arguments <source> and <target> are required",
	}, "\n"), err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, goldenErrorsWhyMissingInputs, buffer.String())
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

			app := conga.New[missingValueCLI]().
				RegisterDecoder(".json", json.Decode).
				Args(testCase.args)

			err := app.RunContext(t.Context())

			usage := assertx.ErrorAs[*conga.UsageError](t, err)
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

			app := conga.New[typedSubjectCLI]().Args(testCase.args)

			err := app.RunContext(t.Context())

			usage := assertx.ErrorAs[*conga.UsageError](t, err)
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

	app := conga.New[missingHelpCLI]().
		Stdout(&buffer).
		Args([]string{"--help"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, goldenErrorsMissingInputsHelp, buffer.String())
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

			app := conga.New[branchCLI]().Args(testCase.args)

			err := app.RunContext(t.Context())

			usage := assertx.ErrorAs[*conga.UsageError](t, err)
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

	assertx.NotErrorAs[*conga.UsageError](t, err)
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

	app := conga.New[oneFlagCLI]().Args(nil)

	err := app.RunContext(t.Context())

	assert.Equal(t, "*conga.UsageError", fmt.Sprintf("%T", err))
	assert.Equal(t, "flag --host is required", err.Error())
}

type dashLedDeployCLI struct {
	noopRunner

	DryRun conga.OptionalFlag[bool] `name:"dry-run" short:"d"`
}

type dashLedListCLI struct {
	noopRunner

	Long conga.OptionalFlag[bool] `name:"long" short:"L"`
}

type dashLedRootCLI struct {
	noopRunner

	Namespace conga.OptionalFlag[string]      `aliases:"ns"  name:"namespace" placeholder:"NAMESPACE" short:"n"`
	All       conga.OptionalFlag[bool]        `name:"all"    short:"A"`
	List      conga.Command[dashLedListCLI]   `name:"list"`
	Deploy    conga.Command[dashLedDeployCLI] `name:"deploy"`
}

func TestMissingInputs_DashLedFlagValues(t *testing.T) {
	t.Parallel()

	flagForms := []struct {
		name  string
		typed string
		line1 string
	}{
		{name: "short", typed: "-n", line1: "flag -n NAMESPACE requires a value"},
		{name: "long", typed: "--namespace", line1: "flag --namespace=NAMESPACE requires a value"},
	}

	tokenCases := []struct {
		name         string
		prefixArgs   []string
		nextArgs     []string
		usageCommand string
		expectedNote string
		expectedHint string
	}{
		{
			name:         "unknown short",
			nextArgs:     []string{"-x"},
			expectedNote: `"-x" starts with "-", so it was parsed as a flag`,
			expectedHint: "write --namespace=-x to pass it as a value",
		},
		{
			name:         "unknown short with equals",
			nextArgs:     []string{"-x=1"},
			expectedNote: `"-x=1" starts with "-", so it was parsed as a flag`,
			expectedHint: "write --namespace=-x=1 to pass it as a value",
		},
		{
			name:         "dash equals without short runes",
			nextArgs:     []string{"-=foo"},
			expectedNote: `"-=foo" starts with "-", so it was parsed as a flag`,
			expectedHint: "write --namespace=-=foo to pass it as a value",
		},
		{
			name:         "unknown cluster",
			nextArgs:     []string{"-foo"},
			expectedNote: `"-foo" starts with "-", so it was parsed as a flag`,
			expectedHint: "write --namespace=-foo to pass it as a value",
		},
		{
			name:         "dash with spaces",
			nextArgs:     []string{"- fix bug"},
			expectedNote: `"- fix bug" starts with "-", so it was parsed as a flag`,
			expectedHint: `write --namespace="- fix bug" to pass it as a value`,
		},
		{
			name:         "dash with double quote",
			nextArgs:     []string{`-a"b`},
			expectedNote: `"-a\"b" starts with "-", so it was parsed as a flag`,
			expectedHint: `write --namespace="-a\"b" to pass it as a value`,
		},
		{
			name:         "dash with single quote",
			nextArgs:     []string{"-a'b"},
			expectedNote: `"-a'b" starts with "-", so it was parsed as a flag`,
			expectedHint: `write --namespace="-a'b" to pass it as a value`,
		},
		{
			name:         "dash with newline control char",
			nextArgs:     []string{"-a\nb"},
			expectedNote: `"-a\nb" starts with "-", so it was parsed as a flag`,
			expectedHint: `write --namespace="-a\nb" to pass it as a value`,
		},
		{
			name:         "dash with nul byte",
			nextArgs:     []string{"-\x00"},
			expectedNote: `"-\x00" starts with "-", so it was parsed as a flag`,
			expectedHint: `write --namespace="-\x00" to pass it as a value`,
		},
		{
			name:         "over 50 rune dash-led token",
			nextArgs:     []string{"-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"},
			expectedNote: `"-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx…" starts with "-", so it was parsed as a flag`,
			expectedHint: "write --namespace=-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx… to pass it as a value",
		},
		{
			name:     "known short on same command",
			nextArgs: []string{"-A"},
		},
		{
			name:     "known short with equals",
			nextArgs: []string{"-A=1"},
		},
		{
			name:     "cluster starting with known short",
			nextArgs: []string{"-Afoo"},
		},
		{
			name:         "known short on subcommand itself",
			prefixArgs:   []string{"list"},
			nextArgs:     []string{"-L"},
			usageCommand: "tool list",
		},
		{
			name:     "subcommand short from root",
			nextArgs: []string{"-d"},
		},
		{
			name:     "subcommand short cluster from root",
			nextArgs: []string{"-dfoo"},
		},
		{
			name:         "subcommand short from sibling",
			prefixArgs:   []string{"list"},
			nextArgs:     []string{"-d"},
			usageCommand: "tool list",
		},
		{
			name:         "subcommand short cluster from sibling",
			prefixArgs:   []string{"list"},
			nextArgs:     []string{"-dfoo"},
			usageCommand: "tool list",
		},
		{
			name:         "subcommand short before routed subcommand",
			nextArgs:     []string{"-d", "deploy"},
			usageCommand: "tool deploy",
		},
		{
			name:         "subcommand short cluster before routed subcommand",
			nextArgs:     []string{"-dfoo", "deploy"},
			usageCommand: "tool deploy",
		},
		{
			name:     "unknown long flag",
			nextArgs: []string{"--other"},
		},
		{
			name:     "known long flag",
			nextArgs: []string{"--all"},
		},
		{
			name:     "subcommand long flag",
			nextArgs: []string{"--dry-run"},
		},
		{
			name:     "terminator",
			nextArgs: []string{"--"},
		},
		{
			name:     "end of input",
			nextArgs: nil,
		},
	}

	for _, form := range flagForms {
		for _, tokenCase := range tokenCases {
			t.Run(form.name+"/"+tokenCase.name, func(t *testing.T) {
				t.Parallel()

				args := make([]string, 0, len(tokenCase.prefixArgs)+1+len(tokenCase.nextArgs))
				args = append(args, tokenCase.prefixArgs...)
				args = append(args, form.typed)
				args = append(args, tokenCase.nextArgs...)

				var (
					buffer   bytes.Buffer
					exitCode int
				)

				app := conga.New[dashLedRootCLI]().
					Name("tool").
					Stderr(&buffer).
					ExitFunc(func(code int) { exitCode = code }).
					Args(args)

				err := app.RunContext(t.Context())

				usage := assertx.ErrorAs[*conga.UsageError](t, err)
				assertx.NoErrorCause(t, usage)
				assert.Equal(t, form.line1, err.Error())

				diagnostic := conga.DiagnosticOf(err)
				assert.Equal(t, form.line1, diagnostic.Message())
				assert.Equal(t, tokenCase.expectedNote, diagnostic.Note())
				assert.Equal(t, tokenCase.expectedHint, diagnostic.Hint())
				assert.NotContains(t, diagnostic.Note(), "\n")
				assert.NotContains(t, diagnostic.Hint(), "\n")

				usageCommand := tokenCase.usageCommand
				if usageCommand == "" {
					usageCommand = "tool [<command>]"
				}

				helpCommand := "tool"
				if usageCommand != "tool [<command>]" {
					helpCommand = usageCommand
				}

				expectedUsageBlock := "Usage:\n  " + usageCommand + " [flags]\n\nRun '" + helpCommand + " --help' for more information."

				assert.Equal(t, expectedUsageBlock, app.UsageBlock(err))

				app.Exit(err)
				assert.Equal(t, 2, exitCode)

				expectedOutput := "tool: error: " + form.line1 + "\n"
				if tokenCase.expectedNote != "" {
					expectedOutput += "  note: " + tokenCase.expectedNote + "\n  hint: " + tokenCase.expectedHint + "\n"
				}

				expectedOutput += "\n" + expectedUsageBlock + "\n"
				assert.Equal(t, expectedOutput, buffer.String())
			})
		}
	}

	t.Run("alias uses declared long name in hint", func(t *testing.T) {
		t.Parallel()

		app := conga.New[dashLedRootCLI]().Name("tool").Args([]string{"--ns", "-x"})

		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)

		diagnostic := conga.DiagnosticOf(err)
		assert.Equal(t, "flag --ns=NAMESPACE requires a value", diagnostic.Message())
		assert.Equal(t, `"-x" starts with "-", so it was parsed as a flag`, diagnostic.Note())
		assert.Equal(t, "write --namespace=-x to pass it as a value", diagnostic.Hint())
	})
}

func assertDashLedUsageDiagnostic(t *testing.T, err error, expectedLine string, expectedNote string, expectedHint string) {
	t.Helper()

	assertx.ErrorAs[*conga.UsageError](t, err)

	diagnostic := conga.DiagnosticOf(err)
	assert.Equal(t, expectedLine, diagnostic.Message())
	assert.Equal(t, expectedNote, diagnostic.Note())
	assert.Equal(t, expectedHint, diagnostic.Hint())
}

func TestMissingInputs_DashLedFlagValuesWithBuiltinShorts(t *testing.T) {
	t.Parallel()

	t.Run("version short on subcommand suppresses hint", func(t *testing.T) {
		t.Parallel()

		app := conga.New[dashLedRootCLI]().
			Name("tool").
			VersionShortFlag('V').
			Args([]string{"list", "-n", "-V"})

		err := app.RunContext(t.Context())

		assertDashLedUsageDiagnostic(t, err, "flag -n NAMESPACE requires a value", "", "")
	})

	t.Run("help short with =false suppresses hint", func(t *testing.T) {
		t.Parallel()

		app := conga.New[dashLedRootCLI]().
			Name("tool").
			HelpShortFlag('h').
			Args([]string{"-n", "-h=false"})

		err := app.RunContext(t.Context())

		assertDashLedUsageDiagnostic(t, err, "flag -n NAMESPACE requires a value", "", "")
	})

	t.Run("disabled help short emits note and hint", func(t *testing.T) {
		t.Parallel()

		app := conga.New[dashLedRootCLI]().
			Name("tool").
			HelpShortFlag('h').
			DisableHelpFlag().
			Args([]string{"-n", "-h"})

		err := app.RunContext(t.Context())

		assertDashLedUsageDiagnostic(
			t,
			err,
			"flag -n NAMESPACE requires a value",
			`"-h" starts with "-", so it was parsed as a flag`,
			"write --namespace=-h to pass it as a value",
		)
	})

	t.Run("disabled version short emits note and hint", func(t *testing.T) {
		t.Parallel()

		app := conga.New[dashLedRootCLI]().
			Name("tool").
			VersionShortFlag('V').
			DisableVersionFlag().
			Args([]string{"--namespace", "-V"})

		err := app.RunContext(t.Context())

		assertDashLedUsageDiagnostic(
			t,
			err,
			"flag --namespace=NAMESPACE requires a value",
			`"-V" starts with "-", so it was parsed as a flag`,
			"write --namespace=-V to pass it as a value",
		)
	})

	for _, args := range [][]string{{"-n", "-h"}, {"-n", "--help"}} {
		t.Run("help request still renders "+strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[dashLedRootCLI]().
				Name("tool").
				HelpShortFlag('h').
				Stdout(&buffer).
				Args(args)

			err := app.RunContext(t.Context())

			assert.NoError(t, err)
			assert.Equal(t, goldenErrorsDashLedBuiltinShortsHelp, buffer.String())
		})
	}
}

func TestMissingInputs_NegativeNumberAndLoneDashStillBind(t *testing.T) {
	t.Parallel()

	for _, flag := range []string{"-n", "--namespace"} {
		for _, value := range []string{"-5", "-"} {
			t.Run(flag+" "+value, func(t *testing.T) {
				t.Parallel()

				cli := new(dashLedRootCLI)
				app := conga.New(cli).Name("tool").Args([]string{flag, value})

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, value, cli.Namespace.Get())
			})
		}
	}
}
