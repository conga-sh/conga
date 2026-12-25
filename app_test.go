package conga_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
	"github.com/conga-sh/conga/timezone"
)

type SimpleAppCLI struct {
	noopRunner

	CacheEnabled conga.OptionalFlag[bool]  `default:"true" name:"cache" negatable:"true"`
	Port         conga.OptionalFlag[int]   `default:"8080" short:"p"`
	TagList      conga.OptionalFlag[[]int] `name:"tag"     short:"t"`
}

type InvalidSchemaTagCLI struct {
	noopRunner

	Port conga.OptionalFlag[int] `required:"true"`
}

type EnvSemanticsCLI struct {
	noopRunner

	CustomPort conga.OptionalFlag[int]    `default:"8080"      env:"CONGA_TEST_CUSTOM_PORT" name:"port"`
	Token      conga.OptionalFlag[string] `default:"secret"    env:"-"                      name:"token"`
	Host       conga.OptionalFlag[string] `default:"127.0.0.1" name:"host"`
}

type ZeroAppCLI struct {
	CacheEnabled conga.OptionalFlag[bool]  `default:"true" name:"cache" negatable:"true"`
	Port         conga.OptionalFlag[int]   `default:"8080" short:"p"`
	TagList      conga.OptionalFlag[[]int] `name:"tag"     short:"t"`
}

func (c *ZeroAppCLI) Run(ctx context.Context, session *conga.Session) error {
	fmt.Fprintln(session.Stdout(), "CacheEnabled:", c.CacheEnabled.Get(), "Port:", c.Port.Get(), "TagList:", c.TagList.Get())

	return nil
}

type deployRegion string

type regionDeployCLI struct {
	Region conga.RequiredFlag[deployRegion] `name:"region"`
}

func (c *regionDeployCLI) Run(_ context.Context, session *conga.Session) error {
	fmt.Fprintln(session.Stdout(), "Region:", c.Region.Get())

	return nil
}

type ContextReceiverCLI struct {
	ReceivedValue string
}

func (c *ContextReceiverCLI) Run(ctx context.Context, session *conga.Session) error {
	if value, ok := ctx.Value(ctxKey{}).(string); ok {
		c.ReceivedValue = value
	}

	return nil
}

func TestApp_NegatedBoolFlag(t *testing.T) {
	t.Parallel()

	cli := new(SimpleAppCLI)
	app := conga.New(cli).
		Args([]string{"--no-cache"})

	err := app.Run()

	assert.NoError(t, err)
	assert.False(t, cli.CacheEnabled.Get())
	assert.Equal(t, conga.SourceCLI, cli.CacheEnabled.Source())
}

func TestApp_EnvPrefixDerivation(t *testing.T) {
	t.Setenv("CONGA_TEST_PORT", "4000")

	cli := new(SimpleAppCLI)
	app := conga.New(cli).
		EnvPrefix("CONGA_TEST").
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 4000, cli.Port.Get())
	assert.Equal(t, conga.SourceEnv, cli.Port.Source())
}

func TestApp_EnvPrefixExcluded(t *testing.T) {
	t.Setenv("CONGA_TEST_TOKEN", "env-injected-token")

	cli := new(EnvSemanticsCLI)
	app := conga.New(cli).
		EnvPrefix("CONGA_TEST").
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "secret", cli.Token.Get())
	assert.Equal(t, conga.SourceDefault, cli.Token.Source())
}

func TestApp_EnvExplicitOverridesPrefix(t *testing.T) {
	t.Setenv("CONGA_TEST_PORT", "6127")
	t.Setenv("CONGA_TEST_HOST", "192.0.2.77")

	cli := new(EnvSemanticsCLI)
	app := conga.New(cli).
		EnvPrefix("CONGA_TEST").
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 8080, cli.CustomPort.Get())
	assert.Equal(t, conga.SourceDefault, cli.CustomPort.Source())
	assert.Equal(t, "192.0.2.77", cli.Host.Get())
	assert.Equal(t, conga.SourceEnv, cli.Host.Source())
}

//nolint:paralleltest // dotenv.LoadWithOrigins(t.Setenv, ...) mutates the process environment.
func TestApp_SetenvFunc_DotenvValueRestoredAfterSubtest(t *testing.T) {
	t.Run("scoped environment", func(t *testing.T) {
		envPath := filepath.Join(t.TempDir(), ".env")
		err := os.WriteFile(envPath, []byte("CONGA_TEST_CUSTOM_PORT=7311\n"), 0o600)
		assert.NoError(t, err)

		cli := new(EnvSemanticsCLI)
		app := conga.New(cli).
			Dotenv(envPath).
			SetenvFunc(t.Setenv).
			Args([]string{})

		err = app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 7311, cli.CustomPort.Get())
		assert.Equal(t, "7311", os.Getenv("CONGA_TEST_CUSTOM_PORT"))
	})

	assert.Equal(t, "", os.Getenv("CONGA_TEST_CUSTOM_PORT"))
}

func TestApp_SetenvFunc_BuilderOrderIndependent(t *testing.T) {
	_, present := os.LookupEnv("CONGA_TEST_CUSTOM_PORT")
	assert.False(t, present, "CONGA_TEST_CUSTOM_PORT must be unset before the test")

	// Register cleanup only after proving the baseline is clean, so a dirty
	// ambient environment is not clobbered.
	t.Cleanup(func() { assert.NoError(t, os.Unsetenv("CONGA_TEST_CUSTOM_PORT")) })

	t.Run("dotenv before setenv func", func(t *testing.T) {
		envPath := filepath.Join(t.TempDir(), ".env")
		err := os.WriteFile(envPath, []byte("CONGA_TEST_CUSTOM_PORT=7312\n"), 0o600)
		assert.NoError(t, err)

		setenvValues := map[string]string{}
		setenv := func(key, value string) {
			setenvValues[key] = value
			t.Setenv(key, value)
		}

		cli := new(EnvSemanticsCLI)
		app := conga.New(cli).
			Dotenv(envPath).
			SetenvFunc(setenv).
			Args([]string{})

		err = app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"CONGA_TEST_CUSTOM_PORT": "7312"}, setenvValues)
		assert.Equal(t, 7312, cli.CustomPort.Get())
	})

	// t.Setenv cleanup runs when the subtest finishes, so the restoration
	// assertion must run after t.Run returns.
	_, present = os.LookupEnv("CONGA_TEST_CUSTOM_PORT")
	assert.False(t, present, "CONGA_TEST_CUSTOM_PORT must be restored after the subtest")

	t.Run("setenv func before dotenv", func(t *testing.T) {
		envPath := filepath.Join(t.TempDir(), ".env")
		err := os.WriteFile(envPath, []byte("CONGA_TEST_CUSTOM_PORT=7313\n"), 0o600)
		assert.NoError(t, err)

		setenvValues := map[string]string{}
		setenv := func(key, value string) {
			setenvValues[key] = value
			t.Setenv(key, value)
		}

		cli := new(EnvSemanticsCLI)
		app := conga.New(cli).
			SetenvFunc(setenv).
			Dotenv(envPath).
			Args([]string{})

		err = app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"CONGA_TEST_CUSTOM_PORT": "7313"}, setenvValues)
		assert.Equal(t, 7313, cli.CustomPort.Get())
	})

	_, present = os.LookupEnv("CONGA_TEST_CUSTOM_PORT")
	assert.False(t, present, "CONGA_TEST_CUSTOM_PORT must be restored after the subtest")
}

//nolint:paralleltest // dotenv.LoadWithOrigins(nil, ...) mutates the process environment.
func TestApp_SetenvFunc_NilKeepsDefaultLoader(t *testing.T) {
	envPath := filepath.Join(t.TempDir(), ".env")
	err := os.WriteFile(envPath, []byte("CONGA_TEST_CUSTOM_PORT=7314\n"), 0o600)
	assert.NoError(t, err)

	t.Cleanup(func() { assert.NoError(t, os.Unsetenv("CONGA_TEST_CUSTOM_PORT")) })

	cli := new(EnvSemanticsCLI)
	app := conga.New(cli).
		Dotenv(envPath).
		SetenvFunc(nil).
		Args([]string{})

	err = app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, 7314, cli.CustomPort.Get())
	assert.Equal(t, "7314", os.Getenv("CONGA_TEST_CUSTOM_PORT"))
}

func TestApp_SliceFlags(t *testing.T) {
	t.Parallel()

	cli := new(SimpleAppCLI)
	app := conga.New(cli).
		Args([]string{"-t", "101", "--tag", "202", "-t", "303"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []int{101, 202, 303}, cli.TagList.Get())
}

func TestApp_RunContext(t *testing.T) {
	t.Parallel()

	ctx := context.WithValue(t.Context(), ctxKey{}, "injected-value")

	cli := new(ContextReceiverCLI)
	app := conga.New(cli).
		Args([]string{})

	err := app.RunContext(ctx)

	assert.NoError(t, err)
	assert.Equal(t, "injected-value", cli.ReceivedValue)
}

func TestApp_RunContext_PropagatesSchemaError(t *testing.T) {
	t.Parallel()

	app := conga.New[InvalidSchemaTagCLI]().
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `struct InvalidSchemaTagCLI field Port: tag "required" is not supported`, err.Error())
	assert.Equal(t, `use conga.RequiredFlag[T] or conga.RequiredArg[T] instead`, errlines.Hint(err))
}

func TestApp_RunContext_NilContext(t *testing.T) {
	t.Parallel()

	app := conga.New[SimpleAppCLI]().
		Args([]string{"-p", "7777"})

	var nilCtx context.Context

	assertx.PanicsWithValue(t, "conga: nil Context", func() {
		_ = app.RunContext(nilCtx)
	})
}

func TestApp_RunContext_CompletionNilContextPanics(t *testing.T) {
	t.Parallel()

	app := conga.New[SimpleAppCLI]().
		EnableCompletion().
		Args([]string{"__complete", "bash", "--"}).
		Stdout(io.Discard)

	var nilCtx context.Context

	assertx.PanicsWithValue(t, "conga: nil Context", func() {
		_ = app.RunContext(nilCtx)
	})
}

func TestApp_RunContext_DoubleExecutionPanics(t *testing.T) {
	t.Parallel()

	app := conga.New[SimpleAppCLI]().
		Args([]string{"-p", "7777"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)

	assertx.PanicsWithValue(t, "conga: App already executed", func() {
		_ = app.RunContext(t.Context())
	})
}

func TestApp_Run_DoubleExecutionPanics(t *testing.T) {
	t.Parallel()

	app := conga.New[SimpleAppCLI]().
		Args([]string{"-p", "7777"})

	err := app.Run()

	assert.NoError(t, err)

	assertx.PanicsWithValue(t, "conga: App already executed", func() {
		_ = app.Run()
	})
}

type secondRunCLI struct {
	Deploy conga.Command[secondRunDeployCmd] `summary:"Deploy"`
}

type secondRunDeployCmd struct{}

func (c *secondRunDeployCmd) Run(_ context.Context, _ *conga.Session) error { return nil }

func newSecondRunApp(args ...string) *conga.App[secondRunCLI] {
	return conga.New[secondRunCLI]().
		Name("tool").
		Version("1.2.3").
		EnableWhy().
		Stdout(io.Discard).
		Args(args)
}

func assertSecondRunPanics[T any](t *testing.T, app *conga.App[T]) {
	t.Helper()

	assertx.PanicsWithValue(t, "conga: App already executed", func() {
		_ = app.Run()
	})
}

func TestApp_SecondRunPanics(t *testing.T) {
	t.Parallel()

	builtins := []struct {
		name string
		args []string
	}{
		{name: "help", args: []string{"--help"}},
		{name: "version", args: []string{"--version"}},
		{name: "why", args: []string{"deploy", "--why"}},
	}

	for _, testCase := range builtins {
		t.Run("after "+testCase.name, func(t *testing.T) {
			t.Parallel()

			app := newSecondRunApp(testCase.args...)

			err := app.Run()

			assert.NoError(t, err)
			assertSecondRunPanics(t, app)
		})
	}

	failures := []struct {
		name    string
		args    []string
		message string
	}{
		{name: "unknown flag", args: []string{"--nope"}, message: `unknown flag "--nope"`},
		{name: "missing subcommand", message: `command "tool" requires a subcommand`},
	}

	for _, testCase := range failures {
		t.Run("after "+testCase.name, func(t *testing.T) {
			t.Parallel()

			app := newSecondRunApp(testCase.args...)

			err := app.Run()

			assert.Error(t, err)
			assert.Equal(t, testCase.message, err.Error())
			assertSecondRunPanics(t, app)
		})
	}

	t.Run("after schema error", func(t *testing.T) {
		t.Parallel()

		app := conga.New[deprecatedReqFlagCLI]().Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct deprecatedReqFlagCLI field Token: tag "deprecated" cannot be used on required flags`, err.Error())
		assertSecondRunPanics(t, app)
	})

	t.Run("after missing env file", func(t *testing.T) {
		t.Parallel()

		envPath := filepath.Join(t.TempDir(), "missing.env")
		app := newSecondRunApp("deploy").Dotenv(envPath)

		err := app.Run()

		assert.Error(t, err)
		assert.IsError(t, err, fs.ErrNotExist)
		assert.Equal(t, fmt.Sprintf(".env file %q does not exist", envPath), err.Error())
		assertSecondRunPanics(t, app)
	})
}

func TestApp_ZeroValue(t *testing.T) {
	t.Parallel()

	t.Run("one line", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		app := new(conga.App[ZeroAppCLI]).
			Args([]string{"-p", "7777"}).
			Stdout(&stdoutBuffer)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, stdoutBuffer.String(), "CacheEnabled: true Port: 7777 TagList: []\n")
	})

	t.Run("runs like new", func(t *testing.T) {
		t.Parallel()

		var (
			app          conga.App[ZeroAppCLI]
			stdoutBuffer bytes.Buffer
		)

		app.Args([]string{"-p", "7777"}).
			Stdout(&stdoutBuffer)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, stdoutBuffer.String(), "CacheEnabled: true Port: 7777 TagList: []\n")
	})

	t.Run("keeps a type registered before the run", func(t *testing.T) {
		t.Parallel()

		var (
			app          conga.App[regionDeployCLI]
			stdoutBuffer bytes.Buffer
		)

		app.RegisterType(func(raw string) (deployRegion, error) {
			return deployRegion(strings.ToLower(raw)), nil
		})
		app.Args([]string{"--region", "EU-West"}).
			Stdout(&stdoutBuffer)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "Region: eu-west\n", stdoutBuffer.String())
	})

	t.Run("with cli", func(t *testing.T) {
		t.Parallel()

		var (
			cli          ZeroAppCLI
			stdoutBuffer bytes.Buffer
		)

		app := conga.New(&cli).
			Args([]string{"-p", "7777"}).
			Stdout(&stdoutBuffer)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, cli.Port.Get(), 7777)
		assert.Equal(t, stdoutBuffer.String(), "CacheEnabled: true Port: 7777 TagList: []\n")
	})
}

func TestApp_ZeroValue_EnablesBuiltins(t *testing.T) {
	t.Parallel()

	var (
		app          conga.App[goldenCLI]
		stdoutBuffer bytes.Buffer
	)

	configureGoldenApp(&app).Args([]string{"--help"}).Stdout(&stdoutBuffer)

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpRoot, stdoutBuffer.String())
}

func TestApp_ZeroValue_PredictorBeforeRun(t *testing.T) {
	t.Parallel()

	type ZeroValuePredictorCLI struct {
		noopRunner

		Color conga.OptionalFlag[string] `predictor:"colors"`
	}

	var app conga.App[ZeroValuePredictorCLI]

	app.Predictor("colors", predict.Values("red", "blue"))

	result, _ := app.CompleteForShell("bash", []string{"--color", ""})

	values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })

	assert.SliceContains(t, values, "red")
}

func TestApp_ZeroValue_UnknownTagRejected(t *testing.T) {
	t.Parallel()

	type ZeroValueUnknownTagCLI struct {
		noopRunner

		Port conga.OptionalFlag[int] `custom:"x" default:"8080"`
	}

	var app conga.App[ZeroValueUnknownTagCLI]

	app.Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `struct ZeroValueUnknownTagCLI field Port: unknown struct tag "custom"`, err.Error())
	assert.Equal(t, `use app.AllowTags("custom") to permit external tags`, errlines.Hint(err))
}

func TestApp_CompletionInvocationDoesNotConsumeExecution(t *testing.T) {
	t.Parallel()

	cli := new(SimpleAppCLI)
	app := conga.New(cli).
		EnableCompletion().
		Stdout(io.Discard).
		Args([]string{"__complete", "bash", ""})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)

	app.Args([]string{"-p", "7777"})

	err = app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, 7777, cli.Port.Get())
}

func TestApp_RunDefaultContext(t *testing.T) {
	t.Parallel()

	cli := new(SimpleAppCLI)
	app := conga.New(cli).
		Args([]string{"-p", "9999"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 9999, cli.Port.Get())
}

func TestApp_Complete(t *testing.T) {
	t.Parallel()

	invoked, formatted := conga.New[SimpleAppCLI]().CompleteForShell("fish", []string{"--ca"})

	assertx.Len(t, invoked.Items, 1)
	assert.Equal(t, "--cache", invoked.Items[0].Value)
	assert.Equal(t, "--cache", formatted) // fish framing omits the trailing tab
}

func TestApp_HiddenCompleteCommand(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[SimpleAppCLI]().
		EnableCompletion().
		Stdout(&buffer).
		Args([]string{"__complete", "fish", "--ca"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "--cache", buffer.String()) // fish framing omits the trailing tab
}

func TestApp_HiddenCompleteCommand_EnvCompLine(t *testing.T) {
	t.Setenv("COMP_LINE", "testapp --ca")
	t.Setenv("COMP_POINT", "12")

	var buffer bytes.Buffer

	app := conga.New[SimpleAppCLI]().
		EnableCompletion().
		Name("testapp").
		Stdout(&buffer).
		Args([]string{"__complete", "bash"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "D\t\nC\t--cache", buffer.String()) // bash framing
}

// TestApp_HiddenCompleteCommand_EnvCompLineRedirectTarget verifies the
// redirect-target contract of the __complete dispatch
// (docs/completion-wire-protocol.md §8): with the cursor at a redirection
// target the bash framing carries the default directive line only, so the
// snippet falls back to filename completion, and no C candidate lines leak
// from the raw-argument fallback.
func TestApp_HiddenCompleteCommand_EnvCompLineRedirectTarget(t *testing.T) {
	t.Setenv("COMP_LINE", "testapp echo test > ")
	t.Setenv("COMP_POINT", strconv.Itoa(len("testapp echo test > ")))

	var buffer bytes.Buffer

	type echoSubcommand struct{ noopRunner }

	type redirectTargetCLI struct {
		Echo conga.Command[echoSubcommand] `summary:"Echo command"`
	}

	app := conga.New[redirectTargetCLI]().
		EnableCompletion().
		Name("testapp").
		Stdout(&buffer).
		Args([]string{"__complete", "bash"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "D\tdefault", buffer.String())
}

func TestApp_Predictor_EmptyNamePanic(t *testing.T) {
	t.Parallel()

	assertx.PanicsWithValue(t, "conga: predictor name cannot be empty", func() {
		conga.New[SimpleAppCLI]().Predictor("", predict.None())
	})
}

func TestApp_Predictor_ReservedNamePanic(t *testing.T) {
	t.Parallel()

	reservedNames := []string{
		"file", "files",
		"dir", "dirs", "directory", "directories",
		"exec", "executable", "executables",
		"symlink", "symlinks",
		"none", "off",
	}

	for _, name := range reservedNames {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assertx.PanicsWithValue(t, "conga: cannot register predictor \""+name+"\": reserved built-in predictor name", func() {
				conga.New[SimpleAppCLI]().Predictor(name, predict.None())
			})
		})
	}
}

func TestApp_Predictor_DuplicateRegistrationPanic(t *testing.T) {
	t.Parallel()

	assertx.PanicsWithValue(t, "conga: predictor \"branches\" is already registered", func() {
		conga.New[SimpleAppCLI]().
			Predictor("branches", predict.Values("main")).
			Predictor("branches", predict.Values("dev"))
	})
}

func TestApp_CompletionOffByDefault_RejectsCompletionCommand(t *testing.T) {
	t.Parallel()

	t.Run("single command app fails schema build", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Completion conga.CompletionCommand
			Port       conga.OptionalFlag[int] `default:"8080"`
		}

		app := conga.New[CLI]().
			Args([]string{"completion", "bash"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, "struct CLI field Completion: completion command declared without completion enabled", err.Error())
		assert.Equal(t, "call app.EnableCompletion()", errlines.Hint(err))
	})

	t.Run("multi command app fails schema build", func(t *testing.T) {
		t.Parallel()

		type StatusSubcommand struct {
			noopRunner

			Active conga.OptionalFlag[bool]
		}

		type CLI struct {
			Status     conga.Command[StatusSubcommand] `summary:"Status command"`
			Completion conga.CompletionCommand
		}

		app := conga.New[CLI]().
			Args([]string{"completion", "bash"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, "struct CLI field Completion: completion command declared without completion enabled", err.Error())
		assert.Equal(t, "call app.EnableCompletion()", errlines.Hint(err))
	})
}

func TestApp_Use_MountsRealKitBinding(t *testing.T) {
	t.Parallel()

	type useBindingCLI struct {
		noopRunner

		Zone conga.OptionalFlag[*time.Location] `default:"UTC" short:"z"`
	}

	cli := new(useBindingCLI)
	app := conga.New(cli).
		Args([]string{"-z", "Europe/Paris"}).
		Use(timezone.RegisterLocation[useBindingCLI])

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "Europe/Paris", cli.Zone.Get().String())
	assert.Equal(t, conga.SourceCLI, cli.Zone.Source())
}

func TestApp_Use_AppliesBindingsInOrderAndSkipsNil(t *testing.T) {
	t.Parallel()

	type useOrderCLI struct {
		noopRunner

		Extra conga.OptionalFlag[string] `help:"Extra value"`
	}

	var appliedOrder []string

	first := func(app *conga.App[useOrderCLI]) {
		appliedOrder = append(appliedOrder, "first")
	}

	second := func(app *conga.App[useOrderCLI]) {
		appliedOrder = append(appliedOrder, "second")
	}

	cli := new(useOrderCLI)
	app := conga.New(cli).
		Args([]string{"--extra", "set"}).
		Use(first, nil, second)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{"first", "second"}, appliedOrder)
	assert.Equal(t, "set", cli.Extra.Get())
	assert.Equal(t, conga.SourceCLI, cli.Extra.Source())
}

func TestApp_TagValidationBuilders(t *testing.T) {
	t.Parallel()

	t.Run("unknown tag rejected by default with exact message", func(t *testing.T) {
		t.Parallel()

		type UnknownTagCLI struct {
			noopRunner

			Port conga.OptionalFlag[int] `custom:"x" default:"8080"`
		}

		app := conga.New[UnknownTagCLI]().Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct UnknownTagCLI field Port: unknown struct tag "custom"`, err.Error())
		assert.Equal(t, `use app.AllowTags("custom") to permit external tags`, errlines.Hint(err))
	})

	t.Run("AllowTags permits the registered custom tag", func(t *testing.T) {
		t.Parallel()

		type AllowedTagCLI struct {
			noopRunner

			Port conga.OptionalFlag[int] `custom:"x" default:"8080"`
		}

		cli := new(AllowedTagCLI)
		app := conga.New(cli).
			Args([]string{}).
			AllowTags("custom")

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 8080, cli.Port.Get())
	})
}

type ctxKey struct{}
