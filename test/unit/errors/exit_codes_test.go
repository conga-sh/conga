package errors_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/predict"
)

var (
	// What App.Exit prints for a session.UsageError returned by a lifecycle hook.
	//go:embed testdata/errors/hook_usage_error.golden
	goldenErrorsHookUsageError string

	// What App.Exit prints for a session.UsageError in each UsageOnErrorMode,
	// with a message and with an empty one.
	//go:embed testdata/errors/session_usage_default.golden
	goldenErrorsSessionUsageDefault string

	//go:embed testdata/errors/session_usage_empty_default.golden
	goldenErrorsSessionUsageEmptyDefault string

	//go:embed testdata/errors/session_usage_empty_full.golden
	goldenErrorsSessionUsageEmptyFull string

	//go:embed testdata/errors/session_usage_empty_hint.golden
	goldenErrorsSessionUsageEmptyHint string

	//go:embed testdata/errors/session_usage_full.golden
	goldenErrorsSessionUsageFull string

	//go:embed testdata/errors/session_usage_hint.golden
	goldenErrorsSessionUsageHint string

	// What App.Exit prints for a missing subcommand and an unknown flag in each
	// UsageOnErrorMode.
	//go:embed testdata/errors/shape_subcommand_required_help.golden
	goldenErrorsShapeSubcommandRequiredHelp string

	//go:embed testdata/errors/shape_subcommand_required_hint.golden
	goldenErrorsShapeSubcommandRequiredHint string

	//go:embed testdata/errors/shape_unknown_flag_full.golden
	goldenErrorsShapeUnknownFlagFull string

	//go:embed testdata/errors/shape_unknown_flag_hint.golden
	goldenErrorsShapeUnknownFlagHint string

	//go:embed testdata/errors/shape_unknown_flag_summary.golden
	goldenErrorsShapeUnknownFlagSummary string
)

// exitCodeError is an application error that chooses its own exit code.
type exitCodeError struct {
	code    int
	message string
	cause   error
}

func (e *exitCodeError) Error() string { return e.message }

func (e *exitCodeError) ExitCode() int { return e.code }

func (e *exitCodeError) Unwrap() error { return e.cause }

// exitResult is what App.Exit wrote to stderr and the code it asked for.
type exitResult struct {
	stderr string
	code   int
}

type exitCLI struct {
	Code    conga.RequiredFlag[int]    `name:"code"`
	Message conga.OptionalFlag[string] `default:"failed" name:"message"`
}

func (c *exitCLI) Run(_ context.Context, _ *conga.Session) error {
	return &exitCodeError{code: c.Code.Get(), message: c.Message.Get()}
}

type exitNilCLI struct{}

func (c *exitNilCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

type exitPlainCLI struct{}

func (c *exitPlainCLI) Run(_ context.Context, _ *conga.Session) error {
	return errors.New("boom")
}

type exitEmptyPlainCLI struct{}

func (c *exitEmptyPlainCLI) Run(_ context.Context, _ *conga.Session) error {
	return errors.New("")
}

type exitWrappedCoderCLI struct{}

func (c *exitWrappedCoderCLI) Run(_ context.Context, _ *conga.Session) error {
	return fmt.Errorf("deploy: %w", &exitCodeError{code: 9, message: "inner"})
}

type exitEmptyMessageCoderCLI struct{}

func (c *exitEmptyMessageCoderCLI) Run(_ context.Context, _ *conga.Session) error {
	return &exitCodeError{code: 5}
}

type exitOutermostCoderCLI struct{}

func (c *exitOutermostCoderCLI) Run(_ context.Context, _ *conga.Session) error {
	return &exitCodeError{code: 7, message: "outer", cause: &exitCodeError{code: 9, message: "inner"}}
}

type exitHandBuiltExecCLI struct{}

func (c *exitHandBuiltExecCLI) Run(_ context.Context, _ *conga.Session) error {
	return &exec.ExitError{}
}

func TestApp_Exit_ExitCoder(t *testing.T) {
	t.Parallel()

	codeCases := []struct {
		name    string
		code    string
		message string
		stderr  string
		want    int
	}{
		{name: "custom code", code: "42", message: "custom failure", stderr: "app: error: custom failure\n", want: 42},
		{name: "lowest valid code", code: "1", message: "low", stderr: "app: error: low\n", want: 1},
		{name: "highest valid code", code: "255", message: "high", stderr: "app: error: high\n", want: 255},
		{name: "code 0 becomes 1", code: "0", message: "zero", stderr: "app: error: zero\n", want: 1},
		{name: "code -1 becomes 1", code: "-1", message: "negative", stderr: "app: error: negative\n", want: 1},
		{name: "code 256 becomes 1", code: "256", message: "too large", stderr: "app: error: too large\n", want: 1},
	}

	for _, testCase := range codeCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[exitCLI]().Args([]string{
				"--code", testCase.code,
				"--message", testCase.message,
			})

			result := runClassification(t, app)

			assert.Error(t, result.err)
			assert.Equal(t, testCase.message, result.err.Error())
			assert.Equal(t, testCase.stderr, result.output)
			assert.Equal(t, testCase.want, result.exitCode)
			assert.Equal(t, result.exitCode, app.ExitCode(result.err), "App.ExitCode disagrees with App.Exit")
		})
	}

	t.Run("nil error", func(t *testing.T) {
		t.Parallel()

		app := conga.New[exitNilCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.NoError(t, result.err)
		assert.Equal(t, "", result.output)
		assert.Equal(t, 0, result.exitCode)
		assert.Equal(t, result.exitCode, app.ExitCode(result.err), "App.ExitCode disagrees with App.Exit")
	})

	t.Run("plain error", func(t *testing.T) {
		t.Parallel()

		app := conga.New[exitPlainCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "boom", result.err.Error())
		assert.Equal(t, "app: error: boom\n", result.output)
		assert.Equal(t, 1, result.exitCode)
		assert.Equal(t, result.exitCode, app.ExitCode(result.err), "App.ExitCode disagrees with App.Exit")
	})

	t.Run("empty plain error prints nothing", func(t *testing.T) {
		t.Parallel()

		app := conga.New[exitEmptyPlainCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "", result.err.Error())
		assert.Equal(t, "", result.output)
		assert.Equal(t, 1, result.exitCode)
		assert.Equal(t, result.exitCode, app.ExitCode(result.err), "App.ExitCode disagrees with App.Exit")
	})

	t.Run("wrapped coder", func(t *testing.T) {
		t.Parallel()

		app := conga.New[exitWrappedCoderCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "deploy: inner", result.err.Error())
		assert.Equal(t, "app: error: deploy: inner\n", result.output)
		assert.Equal(t, 9, result.exitCode)
		assert.Equal(t, result.exitCode, app.ExitCode(result.err), "App.ExitCode disagrees with App.Exit")
	})

	t.Run("empty message coder prints nothing", func(t *testing.T) {
		t.Parallel()

		app := conga.New[exitEmptyMessageCoderCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "", result.err.Error())
		assert.Equal(t, "", result.output)
		assert.Equal(t, 5, result.exitCode)
		assert.Equal(t, result.exitCode, app.ExitCode(result.err), "App.ExitCode disagrees with App.Exit")
	})

	t.Run("outermost coder wins", func(t *testing.T) {
		t.Parallel()

		app := conga.New[exitOutermostCoderCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "outer", result.err.Error())
		assert.Equal(t, "app: error: outer\n", result.output)
		assert.Equal(t, 7, result.exitCode)
		assert.Equal(t, result.exitCode, app.ExitCode(result.err), "App.ExitCode disagrees with App.Exit")
	})

	t.Run("hand-built exec error without process state", func(t *testing.T) {
		t.Parallel()

		app := conga.New[exitHandBuiltExecCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "<nil>", result.err.Error())
		assert.Equal(t, "app: error: <nil>\n", result.output)
		assert.Equal(t, 1, result.exitCode)
		assert.Equal(t, result.exitCode, app.ExitCode(result.err), "App.ExitCode disagrees with App.Exit")
	})
}

func TestApp_ExitCode_PrintsNothing(t *testing.T) {
	t.Parallel()

	var stderrBuffer bytes.Buffer

	exited := false

	app := conga.New[exitCLI]().
		Name("app").
		Stderr(&stderrBuffer).
		ExitFunc(func(int) { exited = true }).
		Args([]string{
			"--code", "42",
			"--message", "custom failure",
		})

	err := app.RunContext(t.Context())
	assert.Error(t, err)

	code := app.ExitCode(err)

	assert.Equal(t, 42, code)
	assert.Equal(t, "", stderrBuffer.String())
	assert.False(t, exited)
}

type nilSessionUsageErrorCLI struct{}

func (c *nilSessionUsageErrorCLI) Run(_ context.Context, _ *conga.Session) error {
	var session *conga.Session

	return session.UsageError("bad input")
}

type zeroUsageErrorCLI struct{}

func (c *zeroUsageErrorCLI) Run(_ context.Context, _ *conga.Session) error {
	return &conga.UsageError{}
}

func TestApp_Exit_UsageErrorWithoutCommand(t *testing.T) {
	t.Parallel()

	t.Run("nil session prints the message and no usage block", func(t *testing.T) {
		t.Parallel()

		app := conga.New[nilSessionUsageErrorCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "bad input", result.err.Error())
		assert.Equal(t, "app: error: bad input\n", result.output)
		assert.Equal(t, 2, result.exitCode)
		assert.Equal(t, "", app.UsageBlock(result.err))
		assert.Equal(t, 2, app.ExitCode(result.err))
	})

	t.Run("zero value prints nothing and exits 2", func(t *testing.T) {
		t.Parallel()

		app := conga.New[zeroUsageErrorCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "", result.err.Error())
		assert.Equal(t, "", result.output)
		assert.Equal(t, 2, result.exitCode)
		assert.Equal(t, "", app.UsageBlock(result.err))
		assert.Equal(t, 2, app.ExitCode(result.err))
	})
}

type toolCLI struct {
	Script conga.RequiredFlag[string] `name:"script"`
}

func (c *toolCLI) Run(ctx context.Context, _ *conga.Session) error {
	return exec.CommandContext(ctx, "sh", "-c", c.Script.Get()).Run()
}

type wrappedToolCLI struct {
	Script conga.RequiredFlag[string] `name:"script"`
}

func (c *wrappedToolCLI) Run(ctx context.Context, _ *conga.Session) error {
	err := exec.CommandContext(ctx, "sh", "-c", c.Script.Get()).Run()

	return fmt.Errorf("run tool: %w", err)
}

type codedToolCLI struct {
	Script  conga.RequiredFlag[string] `name:"script"`
	Message conga.RequiredFlag[string] `name:"message"`
}

func (c *codedToolCLI) Run(ctx context.Context, _ *conga.Session) error {
	err := exec.CommandContext(ctx, "sh", "-c", c.Script.Get()).Run()

	return &exitCodeError{code: 9, message: c.Message.Get(), cause: err}
}

// strictToolCLI treats a child's clean exit as a failure.
type strictToolCLI struct {
	Script conga.RequiredFlag[string] `name:"script"`
}

func (c *strictToolCLI) Run(ctx context.Context, _ *conga.Session) error {
	cmd := exec.CommandContext(ctx, "sh", "-c", c.Script.Get())
	if err := cmd.Run(); err != nil {
		return err
	}

	return &exec.ExitError{ProcessState: cmd.ProcessState}
}

func TestApp_Exit_ChildProcess(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("shell children are Unix-specific")
	}

	t.Run("child exit code passes through", func(t *testing.T) {
		t.Parallel()

		app := conga.New[toolCLI]().Args([]string{"--script", "exit 7"})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "exit status 7", result.err.Error())
		assert.Equal(t, "app: error: exit status 7\n", result.output)
		assert.Equal(t, 7, result.exitCode)
		assert.Equal(t, 7, app.ExitCode(result.err))
	})

	t.Run("wrapped child exit code passes through", func(t *testing.T) {
		t.Parallel()

		app := conga.New[wrappedToolCLI]().Args([]string{"--script", "exit 7"})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "run tool: exit status 7", result.err.Error())
		assert.Equal(t, "app: error: run tool: exit status 7\n", result.output)
		assert.Equal(t, 7, result.exitCode)
		assert.Equal(t, 7, app.ExitCode(result.err))
	})

	t.Run("child that succeeded still exits 1", func(t *testing.T) {
		t.Parallel()

		app := conga.New[strictToolCLI]().Args([]string{"--script", "exit 0"})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "exit status 0", result.err.Error())
		assert.Equal(t, "app: error: exit status 0\n", result.output)
		assert.Equal(t, 1, result.exitCode)
		assert.Equal(t, 1, app.ExitCode(result.err))
	})

	t.Run("author wrapper keeps its own code", func(t *testing.T) {
		t.Parallel()

		app := conga.New[codedToolCLI]().Args([]string{
			"--script", "exit 7",
			"--message", "tool failed",
		})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "tool failed", result.err.Error())
		assert.Equal(t, "app: error: tool failed\n", result.output)
		assert.Equal(t, 9, result.exitCode)
		assert.Equal(t, 9, app.ExitCode(result.err))
	})

	t.Run("child killed by SIGSEGV exits 139", func(t *testing.T) {
		t.Parallel()

		app := conga.New[toolCLI]().Args([]string{"--script", "kill -SEGV $$"})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Contains(t, result.err.Error(), "signal: segmentation fault")
		// The platform may append "(core dumped)" to the signal description.
		assert.Equal(t, "app: error: "+result.err.Error()+"\n", result.output)
		assert.Equal(t, 139, result.exitCode)
		assert.Equal(t, 139, app.ExitCode(result.err))
	})

	t.Run("child killed by SIGKILL exits 137", func(t *testing.T) {
		t.Parallel()

		app := conga.New[toolCLI]().Args([]string{"--script", "kill -KILL $$"})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "signal: killed", result.err.Error())
		assert.Equal(t, "app: error: signal: killed\n", result.output)
		assert.Equal(t, 137, result.exitCode)
		assert.Equal(t, 137, app.ExitCode(result.err))
	})

	t.Run("author wrapper over a killed child keeps its own code", func(t *testing.T) {
		t.Parallel()

		app := conga.New[codedToolCLI]().Args([]string{
			"--script", "kill -KILL $$",
			"--message", "tool crashed",
		})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "tool crashed", result.err.Error())
		assert.Equal(t, "app: error: tool crashed\n", result.output)
		assert.Equal(t, 9, result.exitCode)
		assert.Equal(t, 9, app.ExitCode(result.err))
	})
}

// sessionUsageCLI is a root with one leaf whose Validate hook fails the way the
// --fail flag asks.
type sessionUsageCLI struct {
	Deploy conga.Command[sessionUsageDeploy] `summary:"Deploy a release"`
}

type sessionUsageDeploy struct {
	Fail conga.OptionalFlag[string] `help:"How Validate fails" name:"fail"`
}

var errSessionUsageBoom = errors.New("backend refused")

func (c *sessionUsageDeploy) Validate(_ context.Context, session *conga.Session) error {
	switch c.Fail.Get() {
	case "usage":
		return session.UsageError("--target is required with --env=staging")
	case "empty":
		return session.UsageError("")
	case "usagef":
		return session.UsageErrorf("cannot deploy: %w", errSessionUsageBoom)
	case "plain":
		return errSessionUsageBoom
	case "wrapped-plain":
		return fmt.Errorf("deploy check: %w", errSessionUsageBoom)
	case "coder":
		return &exitCodeError{code: 7, message: "deploy refused"}
	case "coder-over-usage":
		return &exitCodeError{code: 9, message: "deploy wrapped", cause: session.UsageError("--target is required with --env=staging")}
	case "wrapped-coder":
		return fmt.Errorf("deploy check: %w", &exitCodeError{code: 7, message: "deploy refused"})
	default:
		return nil
	}
}

func (c *sessionUsageDeploy) Run(_ context.Context, _ *conga.Session) error { return nil }

// runSessionUsage runs the deploy leaf with the given --fail mode and usage mode,
// then maps the error through App.Exit.
func runSessionUsage(t *testing.T, fail string, mode conga.UsageOnErrorMode) (exitResult, error) {
	t.Helper()

	var (
		stderrBuffer bytes.Buffer
		exitCode     = -1
	)

	app := conga.New[sessionUsageCLI]().
		Name("app").
		UsageOnError(mode).
		Stderr(&stderrBuffer).
		ExitFunc(func(code int) { exitCode = code }).
		Args([]string{"deploy", "--fail", fail})

	err := app.RunContext(t.Context())
	assert.Error(t, err)

	app.Exit(err)

	return exitResult{stderr: stderrBuffer.String(), code: exitCode}, err
}

func TestSession_UsageError(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name   string
		fail   string
		mode   conga.UsageOnErrorMode
		stderr string
	}{
		{name: "summary", fail: "usage", mode: conga.UsageSummary, stderr: goldenErrorsSessionUsageDefault},
		{name: "full", fail: "usage", mode: conga.UsageFull, stderr: goldenErrorsSessionUsageFull},
		{name: "hint", fail: "usage", mode: conga.UsageHint, stderr: goldenErrorsSessionUsageHint},
		{name: "silence", fail: "usage", mode: conga.UsageSilence, stderr: "app: error: --target is required with --env=staging\n"},
		{name: "empty message summary", fail: "empty", mode: conga.UsageSummary, stderr: goldenErrorsSessionUsageEmptyDefault},
		{name: "empty message full", fail: "empty", mode: conga.UsageFull, stderr: goldenErrorsSessionUsageEmptyFull},
		{name: "empty message hint", fail: "empty", mode: conga.UsageHint, stderr: goldenErrorsSessionUsageEmptyHint},
		{name: "empty message silence", fail: "empty", mode: conga.UsageSilence, stderr: ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			result, err := runSessionUsage(t, testCase.fail, testCase.mode)

			usage := assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, "app deploy", usage.CommandPath())
			assert.Equal(t, 2, result.code)
			assert.Equal(t, testCase.stderr, result.stderr)
		})
	}
}

func TestSession_UsageErrorf(t *testing.T) {
	t.Parallel()

	result, err := runSessionUsage(t, "usagef", conga.UsageSilence)

	usage := assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "cannot deploy: backend refused", err.Error())
	assert.Equal(t, "app deploy", usage.CommandPath())
	assert.IsError(t, err, errSessionUsageBoom)
	assertx.ErrorCause(t, usage, errSessionUsageBoom)
	assert.Equal(t, "app: error: cannot deploy: backend refused\n", result.stderr)
	assert.Equal(t, 2, result.code)
}

func TestSession_UsageErrorf_WithoutWrappedOperand(t *testing.T) {
	t.Parallel()

	var session *conga.Session

	err := session.UsageErrorf("bad value %d", 7)

	usage := assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "bad value 7", err.Error())
	assert.Equal(t, "", usage.CommandPath())
	assertx.NoErrorCause(t, err)
}

func TestValidate_Errors(t *testing.T) {
	t.Parallel()

	t.Run("plain error exits 1 without usage and is returned untouched", func(t *testing.T) {
		t.Parallel()

		result, err := runSessionUsage(t, "plain", conga.UsageFull)

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.IsError(t, err, errSessionUsageBoom)
		assert.Equal(t, "app: error: backend refused\n", result.stderr)
		assert.Equal(t, 1, result.code)
	})

	t.Run("wrapped plain error exits 1 without usage", func(t *testing.T) {
		t.Parallel()

		result, err := runSessionUsage(t, "wrapped-plain", conga.UsageFull)

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.IsError(t, err, errSessionUsageBoom)
		assert.Equal(t, "app: error: deploy check: backend refused\n", result.stderr)
		assert.Equal(t, 1, result.code)
	})

	t.Run("ExitCoder exits with its code", func(t *testing.T) {
		t.Parallel()

		result, err := runSessionUsage(t, "coder", conga.UsageFull)

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "app: error: deploy refused\n", result.stderr)
		assert.Equal(t, 7, result.code)
	})

	t.Run("an author code wrapped around a usage error wins and prints no usage block", func(t *testing.T) {
		t.Parallel()

		result, err := runSessionUsage(t, "coder-over-usage", conga.UsageFull)

		usage := assertx.ErrorAs[*conga.UsageError](t, errors.Unwrap(err))
		assert.Equal(t, "app deploy", usage.CommandPath())
		assert.Equal(t, "app: error: deploy wrapped\n", result.stderr)
		assert.Equal(t, 9, result.code)
	})

	t.Run("wrapped ExitCoder exits with its code", func(t *testing.T) {
		t.Parallel()

		result, err := runSessionUsage(t, "wrapped-coder", conga.UsageFull)

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "app: error: deploy check: deploy refused\n", result.stderr)
		assert.Equal(t, 7, result.code)
	})
}

// contextErrorValidateCLI fails Validate with the context's own error.
type contextErrorValidateCLI struct{}

func (c *contextErrorValidateCLI) Validate(ctx context.Context, _ *conga.Session) error {
	return ctx.Err()
}

func (c *contextErrorValidateCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

// wrappedContextErrorValidateCLI fails Validate with the context's own error wrapped.
type wrappedContextErrorValidateCLI struct{}

func (c *wrappedContextErrorValidateCLI) Validate(ctx context.Context, _ *conga.Session) error {
	return fmt.Errorf("validate: %w", ctx.Err())
}

func (c *wrappedContextErrorValidateCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

func assertValidateContextError[T any](ctx context.Context, t *testing.T, cause error, message string) {
	t.Helper()

	var (
		stderrBuffer bytes.Buffer
		exitCode     = -1
	)

	app := conga.New[T]().
		Name("app").
		Stderr(&stderrBuffer).
		ExitFunc(func(code int) { exitCode = code }).
		Args([]string{})

	err := app.RunContext(ctx)

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.IsError(t, err, cause)

	app.Exit(err)

	assert.Equal(t, 1, exitCode)
	assert.Equal(t, message, stderrBuffer.String())
}

func TestValidate_ContextErrors(t *testing.T) {
	t.Parallel()

	cancelled := func(t *testing.T) context.Context {
		t.Helper()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		return ctx
	}

	expired := func(t *testing.T) context.Context {
		t.Helper()

		ctx, cancel := context.WithDeadline(t.Context(), time.Unix(0, 1))
		t.Cleanup(cancel)

		return ctx
	}

	t.Run("cancellation", func(t *testing.T) {
		t.Parallel()

		assertValidateContextError[contextErrorValidateCLI](cancelled(t), t, context.Canceled, "app: error: context canceled\n")
	})

	t.Run("wrapped cancellation", func(t *testing.T) {
		t.Parallel()

		assertValidateContextError[wrappedContextErrorValidateCLI](cancelled(t), t, context.Canceled, "app: error: validate: context canceled\n")
	})

	t.Run("deadline", func(t *testing.T) {
		t.Parallel()

		assertValidateContextError[contextErrorValidateCLI](expired(t), t, context.DeadlineExceeded, "app: error: context deadline exceeded\n")
	})

	t.Run("wrapped deadline", func(t *testing.T) {
		t.Parallel()

		assertValidateContextError[wrappedContextErrorValidateCLI](expired(t), t, context.DeadlineExceeded, "app: error: validate: context deadline exceeded\n")
	})
}

type bootstrapPlainErrorCLI struct {
	err error
}

func (c *bootstrapPlainErrorCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.err = errors.New("cannot reach registry")

	return c.err
}

func (c *bootstrapPlainErrorCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

type bootstrapExitCoderCLI struct {
	err error
}

func (c *bootstrapExitCoderCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.err = &exitCodeError{code: 4, message: "registry unavailable"}

	return c.err
}

func (c *bootstrapExitCoderCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

func TestBootstrap_Errors(t *testing.T) {
	t.Parallel()

	t.Run("plain error", func(t *testing.T) {
		t.Parallel()

		var (
			stderrBuffer bytes.Buffer
			exitCode     = -1
		)

		cli := new(bootstrapPlainErrorCLI)
		app := conga.New(cli).
			Name("app").
			Stderr(&stderrBuffer).
			ExitFunc(func(code int) { exitCode = code }).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.IsError(t, err, cli.err)
		assert.Equal(t, cli.err.Error(), err.Error())

		app.Exit(err)

		assert.Equal(t, 1, exitCode)
		assert.Equal(t, "app: error: cannot reach registry\n", stderrBuffer.String())
	})

	t.Run("ExitCoder", func(t *testing.T) {
		t.Parallel()

		var (
			stderrBuffer bytes.Buffer
			exitCode     = -1
		)

		cli := new(bootstrapExitCoderCLI)
		app := conga.New(cli).
			Name("app").
			Stderr(&stderrBuffer).
			ExitFunc(func(code int) { exitCode = code }).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.IsError(t, err, cli.err)
		assert.Equal(t, cli.err.Error(), err.Error())

		app.Exit(err)

		assert.Equal(t, 4, exitCode)
		assert.Equal(t, "app: error: registry unavailable\n", stderrBuffer.String())
	})
}

type bootstrapNestedUsageErrorCLI struct{}

func (c *bootstrapNestedUsageErrorCLI) Bootstrap(ctx context.Context, _ *conga.Bootstrap) error {
	nestedApp := conga.New[noopRunner]().Args([]string{"--bogus"})

	return nestedApp.RunContext(ctx)
}

func (c *bootstrapNestedUsageErrorCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

func TestBootstrap_NestedAppUsageErrorExitsTwo(t *testing.T) {
	t.Parallel()

	var (
		stderrBuffer bytes.Buffer
		exitCode     = -1
	)

	app := conga.New[bootstrapNestedUsageErrorCLI]().
		Name("app").
		UsageOnError(conga.UsageSilence).
		Stderr(&stderrBuffer).
		ExitFunc(func(code int) { exitCode = code }).
		Args([]string{})

	err := app.RunContext(t.Context())

	assertx.ErrorAs[*conga.UsageError](t, err)

	app.Exit(err)

	assert.Equal(t, 2, exitCode)
	assert.Equal(t, "app: error: unknown flag \"--bogus\"\n", stderrBuffer.String())
}

// shapeCLI has a required-subcommand root and a typed flag, so one app yields
// a value error and a subcommand-required error.
type shapeCLI struct {
	Port    conga.OptionalFlag[int]           `name:"port"`
	Cluster conga.Command[SubcommandChildCLI] `name:"cluster"`
}

func TestApp_Exit_UsageShapesByMode(t *testing.T) {
	t.Parallel()

	modes := []struct {
		name        string
		mode        conga.UsageOnErrorMode
		unknownFlag string
	}{
		{name: "summary", mode: conga.UsageSummary, unknownFlag: goldenErrorsShapeUnknownFlagSummary},
		{name: "full", mode: conga.UsageFull, unknownFlag: goldenErrorsShapeUnknownFlagFull},
		{name: "hint", mode: conga.UsageHint, unknownFlag: goldenErrorsShapeUnknownFlagHint},
		{name: "silence", mode: conga.UsageSilence, unknownFlag: "app: error: unknown flag \"--bogus\"\n"},
	}

	exitWith := func(t *testing.T, mode conga.UsageOnErrorMode, args ...string) exitResult {
		t.Helper()

		var (
			stderrBuffer bytes.Buffer
			exitCode     = -1
		)

		app := conga.New[shapeCLI]().
			Name("app").
			UsageOnError(mode).
			Stderr(&stderrBuffer).
			ExitFunc(func(code int) { exitCode = code }).
			Args(args)

		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)

		app.Exit(err)

		return exitResult{stderr: stderrBuffer.String(), code: exitCode}
	}

	for _, testCase := range modes {
		t.Run("value error prints the line alone in "+testCase.name, func(t *testing.T) {
			t.Parallel()

			result := exitWith(t, testCase.mode, "--port", "abc", "cluster")

			assert.Equal(t, "app: error: invalid integer value \"abc\" for flag --port\n", result.stderr)
			assert.Equal(t, 2, result.code)
		})

		t.Run("unknown flag follows the mode in "+testCase.name, func(t *testing.T) {
			t.Parallel()

			result := exitWith(t, testCase.mode, "--bogus")

			assert.Equal(t, testCase.unknownFlag, result.stderr)
			assert.Equal(t, 2, result.code)
		})
	}

	t.Run("subcommand required prints full help for summary and full", func(t *testing.T) {
		t.Parallel()

		for _, mode := range []conga.UsageOnErrorMode{conga.UsageSummary, conga.UsageFull} {
			result := exitWith(t, mode)

			assert.Equal(t, goldenErrorsShapeSubcommandRequiredHelp, result.stderr)
			assert.Equal(t, 2, result.code)
		}
	})

	t.Run("subcommand required prints the hint for hint mode", func(t *testing.T) {
		t.Parallel()

		result := exitWith(t, conga.UsageHint)

		assert.Equal(t, goldenErrorsShapeSubcommandRequiredHint, result.stderr)
		assert.Equal(t, 2, result.code)
	})

	t.Run("subcommand required prints the line alone for silence", func(t *testing.T) {
		t.Parallel()

		result := exitWith(t, conga.UsageSilence)

		assert.Equal(t, "app: error: command \"app\" requires a subcommand\n", result.stderr)
		assert.Equal(t, 2, result.code)
	})
}

// exitBlock returns the text App.Exit printed after err's lines: no leading
// blank line and no trailing newline, as App.UsageBlock returns it.
func exitBlock(t *testing.T, err error, stderr string) string {
	t.Helper()

	lines := errlines.Render(errlines.Members(err), "app: ", false)

	assert.HasPrefix(t, stderr, lines, "stderr %q does not start with the lines %q", stderr, lines)

	rest := strings.TrimPrefix(stderr, lines)
	if lines != "" {
		rest = strings.TrimPrefix(rest, "\n")
	}

	return strings.TrimSuffix(rest, "\n")
}

// blockCommandCLI is a required-subcommand root with app options enabled, so
// its full help shows the completion and feature sections.
type blockCommandCLI struct {
	Features conga.Features[blockFeatures]     `flag:"feature-gates"`
	Cluster  conga.Command[SubcommandChildCLI] `name:"cluster"`
}

type blockFeatures struct {
	Beta bool `help:"Beta behaviour"`
}

// trimGolden returns golden without its leading error lines and its trailing
// newline, which leaves the usage block App.Exit printed after them.
func trimGolden(golden string, errorLines string) string {
	return strings.TrimSuffix(strings.TrimPrefix(golden, errorLines), "\n")
}

// newBlockApp returns an app named "app" in the given usage mode that prints to
// stderr and does not exit the process.
func newBlockApp[T any](mode conga.UsageOnErrorMode, stderr *bytes.Buffer, args ...string) *conga.App[T] {
	return conga.New[T]().
		Name("app").
		UsageOnError(mode).
		Stderr(stderr).
		ExitFunc(func(int) {}).
		Args(append([]string{}, args...))
}

// blockRun is one run of an app through App.Exit.
type blockRun struct {
	err    error
	block  string
	stderr string
}

// runForBlock runs T in the given usage mode, passes the failure to App.Exit
// and records what App.UsageBlock returned for it.
func runForBlock[T any](t *testing.T, mode conga.UsageOnErrorMode, args ...string) blockRun {
	t.Helper()

	var stderrBuffer bytes.Buffer

	app := newBlockApp[T](mode, &stderrBuffer, args...)

	err := app.RunContext(t.Context())
	app.Exit(err)

	return blockRun{err: err, block: app.UsageBlock(err), stderr: stderrBuffer.String()}
}

type blockPlainErrorCLI struct{}

func (c *blockPlainErrorCLI) Run(_ context.Context, _ *conga.Session) error {
	return errors.New("plain")
}

type blockCoderJoinedWithUsageCLI struct{}

func (c *blockCoderJoinedWithUsageCLI) Run(ctx context.Context, _ *conga.Session) error {
	usageErr := conga.New[shapeCLI]().Args([]string{"--bogus"}).RunContext(ctx)

	return errors.Join(&exitCodeError{code: 7, message: "refused"}, usageErr)
}

type blockCompletionPanicCLI struct {
	noopRunner

	Kind conga.OptionalFlag[string] `predictor:"boom"`
}

type blockUsageJoinedWithCompletionCLI struct{}

func (c *blockUsageJoinedWithCompletionCLI) Run(ctx context.Context, _ *conga.Session) error {
	usageErr := conga.New[shapeCLI]().Args([]string{"--bogus"}).RunContext(ctx)
	completionErr := conga.New[blockCompletionPanicCLI]().
		EnableCompletion().
		Name("app").
		Predictor("boom", predict.Callback(func(_ predict.Context) predict.Predictor { panic("completion boom") })).
		Args([]string{"__complete", "bash", "--kind", ""}).
		RunContext(ctx)

	return errors.Join(usageErr, completionErr)
}

type bootstrapNestedShapeErrorCLI struct {
	nestedErr error
}

func (c *bootstrapNestedShapeErrorCLI) Bootstrap(ctx context.Context, _ *conga.Bootstrap) error {
	var nestedBuffer bytes.Buffer

	nestedApp := conga.New[shapeCLI]().
		Name("inner").
		UsageOnError(conga.UsageFull).
		Stderr(&nestedBuffer).
		Args([]string{"--bogus"})

	c.nestedErr = nestedApp.RunContext(ctx)

	return c.nestedErr
}

func (c *bootstrapNestedShapeErrorCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

func TestApp_UsageBlock_MatchesExit(t *testing.T) {
	t.Parallel()

	modes := []struct {
		name string
		mode conga.UsageOnErrorMode
	}{
		{name: "summary", mode: conga.UsageSummary},
		{name: "full", mode: conga.UsageFull},
		{name: "hint", mode: conga.UsageHint},
		{name: "silence", mode: conga.UsageSilence},
	}

	for _, mode := range modes {
		t.Run("unknown flag in "+mode.name, func(t *testing.T) {
			t.Parallel()

			run := runForBlock[shapeCLI](t, mode.mode, "--bogus")

			want := map[conga.UsageOnErrorMode]string{
				conga.UsageSummary: trimGolden(goldenErrorsShapeUnknownFlagSummary, "app: error: unknown flag \"--bogus\"\n\n"),
				conga.UsageFull:    trimGolden(goldenErrorsShapeUnknownFlagFull, "app: error: unknown flag \"--bogus\"\n\n"),
				conga.UsageHint:    "Run 'app --help' for more information.",
				conga.UsageSilence: "",
			}[mode.mode]

			assert.Equal(t, want, run.block)
			assert.Equal(t, want, exitBlock(t, run.err, run.stderr))
		})

		t.Run("unknown subcommand in "+mode.name, func(t *testing.T) {
			t.Parallel()

			run := runForBlock[shapeCLI](t, mode.mode, "bogus")

			want := map[conga.UsageOnErrorMode]string{
				conga.UsageSummary: "Usage:\n  app <command> [flags]\n\nRun 'app --help' for more information.",
				conga.UsageFull:    "Usage:\n  app <command> [flags]\n\nCommands:\n  cluster\n\nFlags:\n      --port=INT\n      --help      Show help\n      --version   Show version",
				conga.UsageHint:    "Run 'app --help' for more information.",
				conga.UsageSilence: "",
			}[mode.mode]

			assert.Equal(t, `unknown command "bogus"`, run.err.Error())
			assert.Equal(t, want, run.block)
			assert.Equal(t, want, exitBlock(t, run.err, run.stderr))
		})

		t.Run("value error in "+mode.name, func(t *testing.T) {
			t.Parallel()

			run := runForBlock[shapeCLI](t, mode.mode, "--port", "abc", "cluster")

			assertx.ErrorAs[*conga.UsageError](t, run.err)
			assert.Equal(t, "", run.block)
			assert.Equal(t, "app: error: invalid integer value \"abc\" for flag --port\n", run.stderr)
		})

		t.Run("subcommand required in "+mode.name, func(t *testing.T) {
			t.Parallel()

			run := runForBlock[shapeCLI](t, mode.mode)

			want := map[conga.UsageOnErrorMode]string{
				conga.UsageSummary: trimGolden(goldenErrorsShapeSubcommandRequiredHelp, "app: error: command \"app\" requires a subcommand\n\n"),
				conga.UsageFull:    trimGolden(goldenErrorsShapeSubcommandRequiredHelp, "app: error: command \"app\" requires a subcommand\n\n"),
				conga.UsageHint:    "Run 'app --help' for more information.",
				conga.UsageSilence: "",
			}[mode.mode]

			assert.Equal(t, want, run.block)
			assert.Equal(t, want, exitBlock(t, run.err, run.stderr))
		})

		t.Run("session.UsageError from a hook in "+mode.name, func(t *testing.T) {
			t.Parallel()

			run := runForBlock[sessionUsageCLI](t, mode.mode, "deploy", "--fail", "usage")

			want := map[conga.UsageOnErrorMode]string{
				conga.UsageSummary: "Usage:\n  app deploy [flags]\n\nRun 'app deploy --help' for more information.",
				conga.UsageFull:    trimGolden(goldenErrorsSessionUsageFull, "app: error: --target is required with --env=staging\n\n"),
				conga.UsageHint:    "Run 'app deploy --help' for more information.",
				conga.UsageSilence: "",
			}[mode.mode]

			assert.Equal(t, want, run.block)
			assert.Equal(t, want, exitBlock(t, run.err, run.stderr))
		})

		t.Run("required subcommand with app options in "+mode.name, func(t *testing.T) {
			t.Parallel()

			var stderrBuffer bytes.Buffer

			app := conga.New[blockCommandCLI]().
				Name("app").
				EnableCompletion().
				EnableFeatures().
				UsageOnError(mode.mode).
				Stderr(&stderrBuffer).
				ExitFunc(func(int) {}).
				Args([]string{})

			err := app.RunContext(t.Context())
			app.Exit(err)

			fullHelp := "Usage:\n  app <command> [flags]\n\n" +
				"Commands:\n  cluster\n  completion  Generate shell completion scripts\n\n" +
				"Flags:\n      --feature-gates=KEY=VALUE,...  Enable or disable features (name=value)\n" +
				"      --help                         Show help\n" +
				"      --version                      Show version\n\n" +
				"Features:\n  beta  Beta behaviour"

			want := map[conga.UsageOnErrorMode]string{
				conga.UsageSummary: fullHelp,
				conga.UsageFull:    fullHelp,
				conga.UsageHint:    "Run 'app --help' for more information.",
				conga.UsageSilence: "",
			}[mode.mode]

			assert.Equal(t, want, app.UsageBlock(err))
			assert.Equal(t, want, exitBlock(t, err, stderrBuffer.String()))
		})

		t.Run("zero UsageError has no block in "+mode.name, func(t *testing.T) {
			t.Parallel()

			run := runForBlock[zeroUsageErrorCLI](t, mode.mode)

			assert.Error(t, run.err)
			assert.Equal(t, "", run.err.Error())
			assert.Equal(t, "", run.block)
			assert.Equal(t, "", run.stderr)
		})

		t.Run("nil error has no block in "+mode.name, func(t *testing.T) {
			t.Parallel()

			run := runForBlock[noopRunner](t, mode.mode)

			assert.NoError(t, run.err)
			assert.Equal(t, "", run.block)
			assert.Equal(t, "", run.stderr)
		})

		t.Run("plain error has no block in "+mode.name, func(t *testing.T) {
			t.Parallel()

			run := runForBlock[blockPlainErrorCLI](t, mode.mode)

			assert.Error(t, run.err)
			assert.Equal(t, "plain", run.err.Error())
			assert.Equal(t, "", run.block)
			assert.Equal(t, "app: error: plain\n", run.stderr)
		})

		t.Run("a join whose outermost ExitCoder is not the usage error has no block in "+mode.name, func(t *testing.T) {
			t.Parallel()

			var stderrBuffer bytes.Buffer

			app := newBlockApp[blockCoderJoinedWithUsageCLI](mode.mode, &stderrBuffer)

			err := app.RunContext(t.Context())
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, "refused\nunknown flag \"--bogus\"", err.Error())
			assert.Equal(t, "", app.UsageBlock(err))
			assert.Equal(t, 7, app.ExitCode(err))

			app.Exit(err)

			assert.Equal(t, "app: error: refused\napp: error: unknown flag \"--bogus\"\n", stderrBuffer.String())
		})

		t.Run("a usage error joined with a completion failure has no block in "+mode.name, func(t *testing.T) {
			t.Parallel()

			var completionBuffer bytes.Buffer

			completionApp := conga.New[blockCompletionPanicCLI]().
				EnableCompletion().
				Name("app").
				UsageOnError(mode.mode).
				Stderr(&completionBuffer).
				ExitFunc(func(int) {}).
				Predictor("boom", predict.Callback(func(_ predict.Context) predict.Predictor { panic("completion boom") })).
				Args([]string{"__complete", "bash", "--kind", ""})

			completionErr := completionApp.Run()
			assert.Error(t, completionErr)
			assert.Equal(t, "internal completion failure: completion boom", completionErr.Error())
			assert.Equal(t, "", completionApp.UsageBlock(completionErr))

			completionApp.Exit(completionErr)

			assert.Equal(t, "internal completion failure: completion boom\n", completionBuffer.String())

			joinedRun := runForBlock[blockUsageJoinedWithCompletionCLI](t, mode.mode)

			assert.Error(t, joinedRun.err)
			assert.Equal(t, "unknown flag \"--bogus\"\ninternal completion failure: completion boom", joinedRun.err.Error())
			assert.Equal(t, "", joinedRun.block)
			assert.Equal(t, "internal completion failure: completion boom\n", joinedRun.stderr)
		})

		t.Run("a nested app's usage error follows the app that prints in "+mode.name, func(t *testing.T) {
			t.Parallel()

			var stderrBuffer bytes.Buffer

			cli := new(bootstrapNestedShapeErrorCLI)
			app := conga.New(cli).
				Name("app").
				UsageOnError(mode.mode).
				Stderr(&stderrBuffer).
				ExitFunc(func(int) {}).
				Args([]string{})

			err := app.RunContext(t.Context())
			assertx.ErrorAs[*conga.UsageError](t, cli.nestedErr)
			assertx.ErrorAs[*conga.UsageError](t, err)
			app.Exit(err)

			want := map[conga.UsageOnErrorMode]string{
				conga.UsageSummary: "Usage:\n  inner <command> [flags]\n\nRun 'inner --help' for more information.",
				conga.UsageFull:    "Usage:\n  inner <command> [flags]\n\nCommands:\n  cluster\n\nFlags:\n      --port=INT\n      --help      Show help\n      --version   Show version",
				conga.UsageHint:    "Run 'inner --help' for more information.",
				conga.UsageSilence: "",
			}[mode.mode]

			assert.Equal(t, want, app.UsageBlock(err))
			assert.Equal(t, want, exitBlock(t, err, stderrBuffer.String()))
		})
	}
}

func TestApp_UsageBlock_HelpFlagDisabled(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		mode       conga.UsageOnErrorMode
		wantBlock  string
		wantStderr string
	}{
		{
			name:       "summary prints the synopsis without a hint line",
			mode:       conga.UsageSummary,
			wantBlock:  "Usage:\n  app <command> [flags]",
			wantStderr: "app: error: unknown flag \"--bogus\"\n\nUsage:\n  app <command> [flags]\n",
		},
		{
			name:       "hint prints no block",
			mode:       conga.UsageHint,
			wantBlock:  "",
			wantStderr: "app: error: unknown flag \"--bogus\"\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var stderrBuffer bytes.Buffer

			app := newBlockApp[shapeCLI](test.mode, &stderrBuffer, "--bogus").
				DisableHelpFlag()

			err := app.RunContext(t.Context())
			app.Exit(err)

			assert.Equal(t, test.wantBlock, app.UsageBlock(err))
			assert.Equal(t, test.wantStderr, stderrBuffer.String())
		})
	}
}

// hookExitCLI fails in the hook --hook names with the kind of error --kind names.
type hookExitCLI struct {
	Hook conga.RequiredFlag[string] `enum:"PreRun,Run,PostRun,Finally" name:"hook"`
	Kind conga.RequiredFlag[string] `enum:"plain,coder,usage"          name:"kind"`
}

func (c *hookExitCLI) PreRun(_ context.Context, session *conga.Session) error {
	return c.fail(session, "PreRun")
}

func (c *hookExitCLI) Run(_ context.Context, session *conga.Session) error {
	return c.fail(session, "Run")
}

func (c *hookExitCLI) PostRun(_ context.Context, session *conga.Session) error {
	return c.fail(session, "PostRun")
}

func (c *hookExitCLI) Finally(_ context.Context, session *conga.Session, _ error) error {
	return c.fail(session, "Finally")
}

func (c *hookExitCLI) fail(session *conga.Session, hook string) error {
	if c.Hook.Get() != hook {
		return nil
	}

	switch c.Kind.Get() {
	case "coder":
		return &exitCodeError{code: 7, message: "upload refused"}
	case "usage":
		return session.UsageError("upload refused")
	default:
		return errors.New("upload refused")
	}
}

func TestHookErrors_ExitCode(t *testing.T) {
	t.Parallel()

	const line = "app: error: upload refused\n"

	kinds := []struct {
		name   string
		stderr string
		code   int
		usage  bool
		coder  bool
	}{
		{name: "plain", stderr: line, code: 1},
		{name: "coder", stderr: line, code: 7, coder: true},
		{name: "usage", stderr: goldenErrorsHookUsageError, code: 2, usage: true},
	}

	for _, hook := range []string{"PreRun", "Run", "PostRun", "Finally"} {
		for _, kind := range kinds {
			t.Run(hook+" "+kind.name, func(t *testing.T) {
				t.Parallel()

				var (
					stderrBuffer bytes.Buffer
					exitCode     = -1
				)

				app := conga.New[hookExitCLI]().
					Name("app").
					Stderr(&stderrBuffer).
					ExitFunc(func(code int) { exitCode = code }).
					Args([]string{
						"--hook", hook,
						"--kind", kind.name,
					})

				err := app.RunContext(t.Context())
				assert.Error(t, err)

				app.Exit(err)

				_, isUsage := errors.AsType[*conga.UsageError](err)
				_, isCoder := errors.AsType[*exitCodeError](err)

				assert.Equal(t, "upload refused", err.Error())
				assert.Equal(t, kind.usage, isUsage)
				assert.Equal(t, kind.coder, isCoder)
				assert.Equal(t, kind.stderr, stderrBuffer.String())
				assert.Equal(t, kind.code, exitCode)
			})
		}
	}
}
