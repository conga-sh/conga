---
title: How to report and handle errors
description: Print every line of an error, supply from, note, and hint lines from your own errors, classify checks with Session.Error, log with log/slog, and handle exit codes yourself.
---

`app.Run` and `app.RunContext` return errors as values rather than calling `os.Exit`, and `Error()` of every CONGA error returns line 1 alone. Calling `app.Exit(err)` prints line 1 along with any `from:`, `note:`, and `hint:` lines and exits with `0`, `1`, `2`, or an `ExitCoder`'s code. When you format, test, or log errors yourself, `conga.DiagnosticOf(err)` and `Session.Error()` expose those same pieces.

This guide uses a `serve` command whose `Port`, `Bind`, and `Timeout` flags can come from the command line or `SERVE_*` environment variables, and whose `Public` flag binds from the command line:

```go title="main.go" hidden={1-10}
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/conga-sh/conga"
)

type Serve struct {
	Port    conga.OptionalFlag[int]           `default:"8080" env:"SERVE_PORT" help:"Listen port"`
	Bind    conga.OptionalFlag[string]        `default:"127.0.0.1" env:"SERVE_BIND" help:"Bind address"`
	Public  conga.OptionalFlag[bool]          `help:"Allow binding a non-loopback address"`
	Timeout conga.OptionalFlag[time.Duration] `default:"30s" env:"SERVE_TIMEOUT" help:"Shutdown timeout"`
}

func (s *Serve) Run(ctx context.Context, session *conga.Session) error {
	fmt.Fprintf(session.Stdout(), "listening on %s:%d\n", s.Bind.Get(), s.Port.Get())

	return nil
}

func main() {
	app := conga.New[Serve]().Name("serve")

	if err := app.Run(); err != nil {
		app.Exit(err)
	}
}
```

## See every line of an error

`err.Error()` returns line 1 alone, so `log.Fatal(err)`, `t.Fatal(err)`, and `fmt.Fprintln(os.Stderr, err)` omit the `from:`, `note:`, and `hint:` lines below it. To print or capture every line, pass `err` to `app.Exit(err)` (with `Stderr` and `ExitFunc` set in tests), or pass `err` to `conga.DiagnosticOf(err).Render()`:

```go title="main_test.go"
err := app.RunContext(t.Context())
if err != nil {
	t.Fatal(conga.DiagnosticOf(err).Render())
}
```

When `SERVE_TIMEOUT=30` fails to parse, `err.Error()` prints only the first line while `conga.DiagnosticOf(err).Render()` prints the origin and unit note too:

```text no-copy error={1,4}
err.Error(): invalid duration "30" for flag --timeout

Render:
invalid duration "30" for flag --timeout
  from: environment variable SERVE_TIMEOUT
  note: accepted units: ns, us (or µs), ms, s, m, h
```

## Supply lines from your own errors

Implement `conga.Originer`, `conga.Noter`, or `conga.Hinter` on an error type to attach `from:`, `note:`, or `hint:` lines. The interfaces are structural (`Origins() []string`, `Note() string`, `Hint() string`), so your error package needs no import of `conga`. Return `""` or `nil` when a piece is empty.

```go title="main.go"
type privilegedPortError struct {
	port int
}

func (e *privilegedPortError) Error() string {
	return fmt.Sprintf("port %d is privileged", e.port)
}

func (e *privilegedPortError) Note() string {
	return "ports below 1024 require root"
}

func (e *privilegedPortError) Hint() string {
	return "choose a port >= 1024"
}
```

`app.Exit` and `conga.DiagnosticOf` read each piece by the chain rule, taking the outermost error in `errors.As` order that returns a non-empty value. Wrapping a CONGA error with an outer `Hint()` replaces CONGA's hint while keeping CONGA's `from:` and `note:` lines:

```go title="main.go"
type startupHintError struct {
	cause error
}

func (e *startupHintError) Error() string { return "startup failed: " + e.cause.Error() }
func (e *startupHintError) Hint() string  { return "check your environment variables" }
func (e *startupHintError) Unwrap() error { return e.cause }
```

```text no-copy error={1}
startup failed: invalid duration "30" for flag --timeout
  from: environment variable SERVE_TIMEOUT
  note: accepted units: ns, us (or µs), ms, s, m, h
  hint: check your environment variables
```

`app.Exit` and `conga.DiagnosticOf` skip implementers that return an empty value, so omitting a method or returning `""` or `nil` lets an inner error's value through. If callers inspect `conga.Originer`, `conga.Noter`, or `conga.Hinter` directly with `errors.As` or `errors.AsType`, forward to the wrapped error when your wrapper adds nothing so direct lookups match `app.Exit`.

## Classify errors by input source with Session.Error

A plain error from `Validate` exits with status `1` and no `from:` line because CONGA cannot tell which flag failed. Call `session.Error()` to build an error whose exit status and `from:` lines match the sources of the containers passed to `For(...)`.

Add `Validate` to `Serve` to check `--port` against `privilegedPortError` and require `--public` when `--bind` is `0.0.0.0`:

```go title="main.go"
func (s *Serve) Validate(_ context.Context, session *conga.Session) error {
	if s.Port.Get() < 1024 {
		return session.Error().
			For(&s.Port).
			Wrap(&privilegedPortError{port: s.Port.Get()})
	}

	if s.Bind.Get() == "0.0.0.0" && !s.Public.Get() {
		return session.Error().
			For(&s.Bind, &s.Public).
			Hint("pass --public to listen on all interfaces").
			New(`--bind="0.0.0.0" requires --public`)
	}

	return nil
}
```

Pass pointers to pure value containers (`*OptionalFlag`, `*RequiredFlag`, `*OptionalArg`, `*RequiredArg`, `*Counter`, `*DashArgs`, `*RawArgs`) to `For(...)`. Passing a value copy or an unbound container panics on an initialized session.

When `--port` fails from the command line, `For(&s.Port)` returns a `*conga.UsageError` (exit `2`) with no `from:` line and inherits `privilegedPortError`'s `note:` and `hint:`. When `SERVE_PORT=80` fails from the environment, `For(&s.Port)` returns an ordinary error (exit `1`) with `--port: environment variable SERVE_PORT` on the `from:` line:

```sh error={2,6}
$ serve --port 80
serve: error: port 80 is privileged
  note: ports below 1024 require root
  hint: choose a port >= 1024
$ SERVE_PORT=80 serve
serve: error: port 80 is privileged
  from: --port: environment variable SERVE_PORT
  note: ports below 1024 require root
  hint: choose a port >= 1024
```

When `For` names two or more inputs and at least one came from the command line (`SERVE_BIND=0.0.0.0` paired with `--public=false`), `app.Exit` exits `2`, lists the non-CLI input on a `from:` line, and prints the usage block:

```sh error={2}
$ SERVE_BIND=0.0.0.0 serve --public=false
serve: error: --bind="0.0.0.0" requires --public
  from: --bind: environment variable SERVE_BIND
  hint: pass --public to listen on all interfaces

Usage:
  serve [flags]

Run 'serve --help' for more information.
```

## Show a usage block from your own error

Only `*conga.UsageError` prints a usage block, and exit `2` and the usage block go together. Three calls produce one while preserving any `Note()` and `Hint()` on the wrapped error:

- `session.Error().For(&s.Bind, &s.Public).Wrap(err)` when at least one of the two or more named inputs came from the command line.
- `session.Error().Usage(true).Wrap(err)` to force a usage block regardless of source, even when all `For(...)` inputs are unset.
- `session.UsageErrorf("%w", err)` when a check always reports a command-line mistake.

Use `session.Error().Usage(false)` when you want `from:`, `note:`, and `hint:` lines with exit code `1` and no usage block even if an input came from the command line.

## Render plain text or print with `%+v`

`conga.Diagnostic` implements `fmt.Formatter`. `%v` and `%s` print `Message()`, `%+v` prints the same plain multi-line string as `Render()` (with no `<app>: error:` prefix, no color, and no trailing newline), and any other verb formats `Message()` with that verb:

```go title="main.go"
fmt.Fprintf(os.Stderr, "%+v\n", conga.DiagnosticOf(err))
```

```text no-copy error={1}
invalid duration "30" for flag --timeout
  from: environment variable SERVE_TIMEOUT
  note: accepted units: ns, us (or µs), ms, s, m, h
```

For joined errors (`errors.Join(errA, errB)`) or a primary error paired with suppressed `Finally` errors, `Render()` and `%+v` print every non-empty member on its own lines:

```text no-copy error={1,2}
cleanup A failed
cleanup B failed
```

## Log structured errors with `log/slog`

`conga.Diagnostic` implements `json.Marshaler` and `encoding.TextMarshaler`, so passing `conga.DiagnosticOf(err)` directly to `log/slog` writes a structured JSON object under `slog.NewJSONHandler` and a single-line summary under `slog.NewTextHandler`:

```go title="main.go"
slog.Error("run failed", "err", conga.DiagnosticOf(err))
```

When `--timeout 30` fails on the command line (with the `time` attribute omitted):

```text no-copy
{"level":"ERROR","msg":"run failed","err":{"error":"invalid duration \"30\" for flag --timeout","note":"accepted units: ns, us (or µs), ms, s, m, h"}}
level=ERROR msg="run failed" err="invalid duration \"30\" for flag --timeout (note: accepted units: ns, us (or µs), ms, s, m, h)"
```

When `SERVE_TIMEOUT=30` fails from the environment, the JSON object adds `"from"` and the text form adds `from:` in parentheses:

```text no-copy
{"level":"ERROR","msg":"run failed","err":{"error":"invalid duration \"30\" for flag --timeout","from":["environment variable SERVE_TIMEOUT"],"note":"accepted units: ns, us (or µs), ms, s, m, h"}}
level=ERROR msg="run failed" err="invalid duration \"30\" for flag --timeout (from: environment variable SERVE_TIMEOUT; note: accepted units: ns, us (or µs), ms, s, m, h)"
```

## Handle errors and exit codes yourself

When you report errors without calling `app.Exit`, use `conga.DiagnosticOf(err).Members()` to print each member, `app.UsageBlock(err)` to retrieve the usage block `app.Exit` prints, and `app.ExitCode(err)` to retrieve the exit status:

```go title="main.go"
if err := app.RunContext(ctx); err != nil {
	printed := false

	for _, item := range conga.DiagnosticOf(err).Members() {
		fmt.Fprintf(os.Stderr, "Error: %s\n", item.Message())
		for _, origin := range item.Origins() {
			fmt.Fprintf(os.Stderr, "  from: %s\n", origin)
		}
		if note := item.Note(); note != "" {
			fmt.Fprintf(os.Stderr, "  note: %s\n", note)
		}
		if hint := item.Hint(); hint != "" {
			fmt.Fprintf(os.Stderr, "  hint: %s\n", hint)
		}

		printed = true
	}

	if block := app.UsageBlock(err); block != "" {
		if printed {
			fmt.Fprintln(os.Stderr)
		}

		fmt.Fprintln(os.Stderr, block)
	}

	os.Exit(app.ExitCode(err))
}
```

Running `serve --bind 0.0.0.0` prints the custom prefix, the `hint:`, a blank line, and the usage block, then exits `2`:

```sh error={2}
$ serve --bind 0.0.0.0
Error: --bind="0.0.0.0" requires --public
  hint: pass --public to listen on all interfaces

Usage:
  serve [flags]

Run 'serve --help' for more information.
```

To choose a custom exit status from a command or hook, implement `conga.ExitCoder` (`ExitCode() int`) on your error type. Codes `1` through `255` pass through `app.ExitCode(err)` and `app.Exit(err)`, and any other value exits `1`.

## Know what users see

| Situation | Exit | Usage block | `from:` lines |
|---|---|---|---|
| `session.Error().For(&a)` where `a` came from CLI | 2 | None | None |
| `session.Error().For(&a)` where `a` came from env, config, or default | 1 | None | `--a: <origin>` |
| `session.Error().For(&a, &b)` with at least one CLI input | 2 | Mode's block | One per non-CLI, non-unset input |
| `session.Error().For(&a, &b)` with only env, config, default, or unset inputs | 1 | None | One per non-unset input |
| `session.Error().Usage(true)` | 2 | Mode's block | One per non-CLI, non-unset input |
| `session.Error().Usage(false)` | 1 | None | One per non-CLI, non-unset input |
| `session.UsageError` or `session.UsageErrorf` | 2 | Mode's block | From wrapped cause if any |
| Plain error or `ExitCoder` from `Validate`, `Bootstrap`, or `Run` | 1 or `ExitCoder` | None | From wrapped cause if any |

## Where to go next

- [Errors and exit codes](/reference/errors/): full specifications for `Diagnostic`, `UsageError`, `ExitCoder`, `ErrorBuilder`, line-1 grammar, schema errors, and panics.
- [About error reporting](/explanation/error-reporting/): why CONGA separates error values from process termination.
- [How to test a command](/how-to/test-a-command/#check-errors-and-exit-codes): capturing `Stderr` and `ExitFunc` in `go test`.
