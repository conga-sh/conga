package errors_test

import (
	"bytes"
	"fmt"
	"runtime"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

type strayWordCLI struct {
	Deploy conga.Command[strayWordDeploy]
}

type strayWordDeploy struct {
	noopRunner

	Env   conga.OptionalFlag[string]
	Force conga.OptionalFlag[bool]
	File  conga.OptionalArg[string]
}

func newStrayWordApp(buffer *bytes.Buffer, args ...string) *conga.App[strayWordCLI] {
	return conga.New[strayWordCLI]().
		Name("app").
		Version("1.2.3").
		EnableWhy().
		Stdout(buffer).
		Args(args)
}

func assertUsageError(t *testing.T, err error, message, hint string) {
	t.Helper()

	usage := assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, usage.ExitCode())
	assert.Equal(t, message, err.Error())
	assert.Equal(t, hint, errlines.Hint(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Zero(t, errlines.Origins(err))
}

func TestStrayWordBeforeCommand(t *testing.T) {
	t.Parallel()

	t.Run("before a command with its flag", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newStrayWordApp(&buffer, "oops", "deploy", "--force")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unknown command "oops"`, "")
		assert.Equal(t, "", buffer.String())
	})

	t.Run("after a flag value", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newStrayWordApp(&buffer, "--env", "prod", "oops", "deploy")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unknown command "oops"`, "")
		assert.Equal(t, "", buffer.String())
	})

	t.Run("with why", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newStrayWordApp(&buffer, "oops", "--why")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unknown command "oops"`, "")
		assert.Equal(t, "", buffer.String())
	})

	t.Run("before a command with why", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newStrayWordApp(&buffer, "oops", "deploy", "--why")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unknown command "oops"`, "")
		assert.Equal(t, "", buffer.String())
	})

	t.Run("undeclared flag is reported first", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newStrayWordApp(&buffer, "oops", "--bad")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unknown flag "--bad"`, "")
		assert.Equal(t, "", buffer.String())
	})

	t.Run("reported before a missing flag value", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newStrayWordApp(&buffer, "oops", "deploy", "--env")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unknown command "oops"`, "")
		assert.Equal(t, "", buffer.String())
	})

	t.Run("help still renders", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newStrayWordApp(&buffer, "oops", "deploy", "--help")

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "Usage:\n  app deploy [flags] [<file>]\n\nArguments:\n  [<file>]\n\nFlags:\n      --env=STRING\n      --force\n      --why         Show resolved values and where they came from\n      --help        Show help\n", buffer.String())
	})

	t.Run("version still prints", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newStrayWordApp(&buffer, "oops", "--version")

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, fmt.Sprintf("app has version 1.2.3 built with %s\n", runtime.Version()), buffer.String())
	})

	t.Run("false help is no request", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newStrayWordApp(&buffer, "oops", "deploy", "--help=false")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unknown command "oops"`, "")
		assert.Equal(t, "", buffer.String())
	})
}

type flagValueBeforeCommandCLI struct {
	Store  conga.Command[flagValueBeforeCommandStore]
	Deploy conga.Command[strayWordDeploy]
}

type flagValueBeforeCommandStore struct {
	Mid conga.OptionalFlag[string] `short:"m"`
	Get conga.Command[flagValueBeforeCommandGet]
}

type flagValueBeforeCommandGet struct {
	noopRunner
}

func TestFlagValueBeforeCommand(t *testing.T) {
	t.Parallel()

	t.Run("value typed before the command that declares the flag", func(t *testing.T) {
		t.Parallel()

		var cli flagValueBeforeCommandCLI

		app := conga.New(&cli).Name("app").Args([]string{"-m", "store", "m1", "get"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "m1", cli.Store.Get().Mid.Get())
	})

	t.Run("value before the command name is not a stray word", func(t *testing.T) {
		t.Parallel()

		var cli flagValueBeforeCommandCLI

		app := conga.New(&cli).Name("app").Args([]string{"--env", "prod", "deploy", "f1"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "prod", cli.Deploy.Get().Env.Get())
		assert.Equal(t, "f1", cli.Deploy.Get().File.Get())
	})
}

type flagBeforeRawCLI struct {
	DryRun conga.OptionalFlag[bool]

	Deploy conga.Command[flagBeforeRawDeploy]
	Exec   conga.Command[flagBeforeRawExec]
}

type flagBeforeRawDeploy struct {
	noopRunner

	Env conga.OptionalFlag[string]
}

type flagBeforeRawExec struct {
	noopRunner

	Force conga.OptionalFlag[bool]
	Words conga.RawArgs
}

func newFlagBeforeRawApp(buffer *bytes.Buffer, args ...string) *conga.App[flagBeforeRawCLI] {
	return conga.New[flagBeforeRawCLI]().
		Name("app").
		Version("1.2.3").
		Stdout(buffer).
		Args(args)
}

func TestUndeclaredFlagBeforeRawCommand(t *testing.T) {
	t.Parallel()

	t.Run("mistyped flag", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newFlagBeforeRawApp(&buffer, "--dry-rnu", "exec", "rm")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unknown flag "--dry-rnu"`, `did you mean "--dry-run"?`)
		assert.Equal(t, "", buffer.String())
	})

	t.Run("sibling flag with a separate value", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newFlagBeforeRawApp(&buffer, "--env", "prod", "exec", "ls")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unknown flag "--env"`, "")
		assert.Equal(t, "", buffer.String())
	})

	t.Run("sibling flag with an attached value", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newFlagBeforeRawApp(&buffer, "--env=prod", "exec", "ls")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unknown flag "--env"`, "")
		assert.Equal(t, "", buffer.String())
	})

	t.Run("root-only version", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newFlagBeforeRawApp(&buffer, "--version", "exec")

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 0, app.ExitCode(err))
		assert.Equal(t, fmt.Sprintf("app has version 1.2.3 built with %s\n", runtime.Version()), buffer.String())
	})

	t.Run("stray word before version before command", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newFlagBeforeRawApp(&buffer, "oops", "--version", "exec")

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 0, app.ExitCode(err))
		assert.Equal(t, fmt.Sprintf("app has version 1.2.3 built with %s\n", runtime.Version()), buffer.String())
	})

	t.Run("stray word", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newFlagBeforeRawApp(&buffer, "oops", "exec", "rm")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unknown command "oops"`, "")
		assert.Equal(t, "", buffer.String())
	})

	t.Run("help renders", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newFlagBeforeRawApp(&buffer, "--bad", "exec", "--help")

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "Usage:\n  app exec [flags] [args...]\n\nFlags:\n      --force\n      --help   Show help\n\nGlobal Flags:\n      --dry-run\n", buffer.String())
	})

	t.Run("declared flag before the command binds", func(t *testing.T) {
		t.Parallel()

		var cli flagBeforeRawCLI

		app := conga.New(&cli).Name("app").Args([]string{"--force", "exec", "ls"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Exec.Get().Force.Get())
		assert.Equal(t, []string{"ls"}, cli.Exec.Get().Words.Get())
	})

	t.Run("undeclared flag after the command is raw", func(t *testing.T) {
		t.Parallel()

		var cli flagBeforeRawCLI

		app := conga.New(&cli).Name("app").Args([]string{"exec", "--bad", "ls"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"--bad", "ls"}, cli.Exec.Get().Words.Get())
	})
}

type flagBeforeImplicitRawCLI struct {
	Store conga.Command[flagBeforeImplicitRawStore]
}

type flagBeforeImplicitRawStore struct {
	Exec conga.Command[flagBeforeImplicitRawExec] `implicit:"true"`
}

type flagBeforeImplicitRawExec struct {
	noopRunner

	Words conga.RawArgs
}

func TestUndeclaredFlagBeforeImplicitRawCommand(t *testing.T) {
	t.Parallel()

	t.Run("before the command name", func(t *testing.T) {
		t.Parallel()

		var cli flagBeforeImplicitRawCLI

		app := conga.New(&cli).Name("app").Args([]string{"--bad", "store", "ls"})

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unknown flag "--bad"`, "")
	})

	t.Run("after the command name is raw", func(t *testing.T) {
		t.Parallel()

		var cli flagBeforeImplicitRawCLI

		app := conga.New(&cli).Name("app").Args([]string{"store", "--bad", "ls"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"--bad", "ls"}, cli.Store.Get().Exec.Get().Words.Get())
	})
}

type leadingOperandCLI struct {
	Deploy conga.Command[strayWordDeploy]
	Exec   conga.Command[flagBeforeRawExec]
	Wrap   conga.Command[leadingOperandWrap]
}

type leadingOperandWrap struct {
	noopRunner

	Tool  conga.RequiredArg[string]
	Words conga.RawArgs
}

type leadingOperandImplicitCLI struct {
	Run  conga.Command[leadingOperandRun] `implicit:"true"`
	Exec conga.Command[leadingOperandExec]
}

type leadingOperandRun struct {
	noopRunner

	Mode conga.OptionalFlag[string] `short:"m"`
	File conga.OptionalArg[string]
}

type leadingOperandExec struct {
	noopRunner

	Many conga.OptionalFlag[bool] `short:"m"`
	File conga.OptionalArg[string]
}

func newLeadingOperandApp(buffer *bytes.Buffer, args ...string) *conga.App[leadingOperandCLI] {
	return conga.New[leadingOperandCLI]().
		Name("app").
		EnableWhy().
		Stdout(buffer).
		Args(args)
}

func TestLeadingOperandBeforeCommand(t *testing.T) {
	t.Parallel()

	t.Run("before a command with an argument", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newLeadingOperandApp(&buffer, "-5", "deploy")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unexpected argument "-5"`, "")
		assert.Equal(t, "", buffer.String())
	})

	t.Run("before a raw command", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newLeadingOperandApp(&buffer, "-5", "exec", "ls")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unexpected argument "-5"`, "")
		assert.Equal(t, "", buffer.String())
	})

	t.Run("before a command with a required argument and raw words", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newLeadingOperandApp(&buffer, "-5", "wrap", "ls")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unexpected argument "-5"`, "")
		assert.Equal(t, "", buffer.String())
	})

	t.Run("flag value of the implicit sibling", func(t *testing.T) {
		t.Parallel()

		var cli leadingOperandImplicitCLI

		app := conga.New(&cli).Name("app").Args([]string{"-m", "x", "exec"})

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unexpected argument "x"`, "")
	})

	t.Run("help renders", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newLeadingOperandApp(&buffer, "-5", "deploy", "--help")

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "Usage:\n  app deploy [flags] [<file>]\n\nArguments:\n  [<file>]\n\nFlags:\n      --env=STRING\n      --force\n      --why         Show resolved values and where they came from\n      --help        Show help\n", buffer.String())
	})

	t.Run("with why", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newLeadingOperandApp(&buffer, "-5", "deploy", "--why")

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unexpected argument "-5"`, "")
		assert.Equal(t, "", buffer.String())
	})
}

type shortFlagWithoutLetterCLI struct {
	noopRunner

	Wrap conga.Command[leadingOperandWrap]
}

func newShortFlagWithoutLetterApp(buffer *bytes.Buffer, args ...string) *conga.App[shortFlagWithoutLetterCLI] {
	return conga.New[shortFlagWithoutLetterCLI]().
		Name("app").
		EnableWhy().
		Stdout(buffer).
		Args(args)
}

func TestShortFlagWithoutLetter(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string
	}{
		{name: "with a value", args: []string{"-=v"}},
		{name: "with an empty value", args: []string{"-="}},
		{name: "with an equals sign as the value", args: []string{"-=="}},
		{name: "before a command name", args: []string{"-=v", "wrap", "ls"}},
		{name: "before an unknown command", args: []string{"-=v", "bogus"}},
		{name: "with why", args: []string{"-=v", "--why"}},
		{name: "with a required argument missing on a raw command", args: []string{"wrap", "-=v"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := newShortFlagWithoutLetterApp(&buffer, testCase.args...)

			err := app.RunContext(t.Context())

			assertUsageError(t, err, `unknown flag "-="`, "")
			assert.Equal(t, "", buffer.String())
		})
	}

	t.Run("help renders", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newShortFlagWithoutLetterApp(&buffer, "-=v", "--help")

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "Usage:\n  app [<command>]\n\nCommands:\n  wrap\n\nFlags:\n      --why      Show resolved values and where they came from\n      --help     Show help\n      --version  Show version\n", buffer.String())
	})
}
