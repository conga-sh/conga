---
title: Errors and exit codes
description: The Diagnostic, UsageError and ExitCoder types, the from, note and hint lines Exit prints, the exit codes 0, 1, 2, and an ExitCoder's own code, and how Exit renders usage.
---

CONGA reports a command-line mistake as a `*conga.UsageError` and rejects invalid schemas before execution begins. `app.Run` and `app.RunContext` return whatever failed as is, with an untyped `nil` on success. An error returned by a command's own `Run` or lifecycle hook keeps its text, type, and identity, and `Finally` receives the same value. When `Finally` hooks also fail, the run's error remains the primary error and the `Finally` errors are suppressed alongside it (or, when stages succeeded and more than one `Finally` hook fails, the first becomes the primary). `Unwrap`, `errors.Is`, `errors.As`, and `ExitCode` see only the primary error, while `Error()`, `app.Exit`, and `conga.DiagnosticOf` surface every error. Tell failure kinds apart by type with `errors.AsType`. Causes CONGA wraps, such as an error returned by a `TextUnmarshaler`, a standard library error, or an error from the application, stay reachable through `errors.Is` and `errors.As`. See [How to report and handle errors](/how-to/report-and-handle-errors/) for recipes on `DiagnosticOf`, `Originer`/`Noter`/`Hinter`, `Session.Error()`, and custom error handling.

## `Diagnostic` and `DiagnosticOf`

`conga.DiagnosticOf(err)` reads any error (a CONGA error, a hook's error, a developer wrapper around `Run`'s result, or a join) from the outside in into a `conga.Diagnostic`. It holds the pieces `app.Exit` prints, and programs that only call `app.Exit(app.Run())` never link `conga.Diagnostic` or its marshalers into the binary. Its fields are unexported:

```go
func DiagnosticOf(err error) Diagnostic

func (d Diagnostic) Message() string
func (d Diagnostic) Origins() []string
func (d Diagnostic) Note() string
func (d Diagnostic) Hint() string
func (d Diagnostic) Members() []Diagnostic
func (d Diagnostic) Render() string
func (d Diagnostic) MarshalJSON() ([]byte, error)
func (d Diagnostic) MarshalText() ([]byte, error)
func (d Diagnostic) Format(state fmt.State, verb rune)
```

`Message()` returns line 1 of what `app.Exit` prints. `Origins()`, `Note()`, and `Hint()` return the lines `app.Exit` prints below line 1 by the chain rule, reading from the outermost error in `errors.As` order that returns a non-empty value.

A `conga.Diagnostic` does not implement `error` (it has no `Error()` or `Unwrap()` method), and `==` between two values does not compile. `app.ExitCode` decides the exit code from the outermost `conga.ExitCoder` in the chain, and `app.UsageBlock` returns the usage block.

An error that stands for several errors (an `errors.Join` of them, or a primary error with suppressed `Finally` errors) has one member per error. `Message()` joins their first lines with newlines, `Origins()`, `Note()` and `Hint()` describe the first non-empty member, and `Members()` returns each non-empty member as its own `conga.Diagnostic`, matching `app.Exit`.

`Render()` returns line 1 followed by the indented `from:`, `note:`, and `hint:` lines for every non-empty member as plain text, with no `<app>: error:` prefix, color, or trailing newline. `Format` implements `fmt.Formatter`: `%v` and `%s` print `Message()`, `%+v` prints `Render()`, and other verbs format `Message()` with that verb.

`MarshalJSON()` returns `{"error": <line 1>, "from": [...], "note": "...", "hint": "..."}` with keys other than `"error"` omitted when empty, adding `"more": [...]` when there are multiple members. `MarshalText()` returns `<line 1> (from: <origin>; <origin>; note: ...; hint: ...)` omitting empty parts and parentheses when only line 1 is present, joining multiple members with ` | `.

`DiagnosticOf(nil)` returns the zero `conga.Diagnostic`, whose `Message()` is `""`, `Render()` is `""`, `Members()` is `nil`, `MarshalText()` is `""`, and `MarshalJSON()` returns `null`.

## Error line format

`app.Exit` prints `<app>: error: ` and line 1, then indented lines in a fixed order: one `from:` line per origin first, then one `note:` line and one `hint:` line.

- `from:` names where a value came from: `environment variable TOOL_PORT`, `config key "port" in config file "/home/alice/.config/tool/config.yaml"` (with `, line N, column N` after the file for YAML, JSON, and HCL), `config key "port" set by profile dev` for a `ConfigDocument` value, or `default value` for a `default` tag. An environment variable set by a `.env` file appends ` in .env file ".env.local"`. CONGA's own value errors name the flag on line 1 so `from:` omits it, while an error built by `session.Error()` or a group conflict prefixes the line with the flag (`--port: `). A command-line value omits `from:`.
- `note:` gives additional detail on line 1, such as accepted values or units.
- `hint:` names the action that fixes the issue, as an imperative or a "did you mean" suggestion.

Errors supply these pieces through the structural interfaces `conga.Originer`, `conga.Noter`, and `conga.Hinter`:

```go
type Originer interface { error; Origins() []string }
type Noter    interface { error; Note() string }
type Hinter   interface { error; Hint() string }
```

`app.Exit` and `conga.DiagnosticOf` evaluate each piece independently from the outside in, skipping any implementer that returns an empty result. The outermost error in the chain returning a non-empty value supplies it, so an outer `Hint()` replaces an inner `Hint()` while preserving an inner `Note()` and `Origins()`. At most one `note:` line and one `hint:` line print. If your own code inspects `conga.Originer`, `conga.Noter`, or `conga.Hinter` directly with `errors.As` or `errors.AsType`, note that Go's traversal stops at the first implementer even if it returns an empty value. A wrapper type that implements one of these methods should forward to its wrapped error when it adds none so direct `errors.As` lookups agree with `app.Exit` and `conga.DiagnosticOf`.

### Line 1 grammar

Command-line errors state line 1 in one of three shapes.

| Shape | Form | Examples |
|---|---|---|
| A wrong value | `<problem> for <subject>` | `invalid integer value "abc" for flag --port`, `invalid value "xml" for flag --why`, `value 300 is out of range [-128..127] for flag --level`, `score 999 must be between 0 and 100 for flag --scores entry "b"` |
| An input's state or a relation | `<subject> <predicate>` | `flag --port is required`, `flag --replicas=INT requires a value`, `flag --verbose does not take a value`, `command "deploy" requires a subcommand` |
| An unrecognized token | `unknown\|unexpected <kind> "<token>"` | `unknown flag "--prot"`, `unknown command "zzzzz"`, `unexpected argument "extra"` |

A map entry that fails `SelfValidator` or domain validation appends `entry "<key>"` to the subject (`... for flag --files entry "b"`). A flag and an argument keep their kind word (`flag`, `argument`). Delimited names (`--port`, `-p`, `<source>`) are bare, while word-like names, values, and typed tokens are double-quoted and truncated after 50 characters with a trailing `…`. An unknown shorthand flag rune is single-quoted (`unknown shorthand flag 'x' in "-xyz"`). A "did you mean" suggestion is double-quoted, and a flag suggestion keeps its dashes (`did you mean "--port"?`).

An integer outside its field's type states the type's interval, or the interval or accepted values of the field's `range` or `enum` tag (see [Values outside the field's type](/reference/struct-tags/#values-outside-the-fields-type)). A duration outside the `time.Duration` range adds a `note:` with the limit (`max 2562047h47m16.854775807s`). A value that overflows its type unwraps to `strconv.ErrRange`, while a `range` or `enum` violation built from a tag has no cause.

A flag that takes no value (a counter, a negated flag such as `--no-color`, and `--why` without `conga.WhyOptionJSON()`) fails with `flag <name> does not take a value` when given one, naming the flag as typed (`--verbose`, and `-v` for `-v=2`, `-vv=2`, and `-av=2`). A flag that takes a value and gets none fails with `flag --name=PLACEHOLDER requires a value`, or `flag -n PLACEHOLDER requires a value` for a short flag. The placeholder comes from the field's `placeholder` tag, then `KEY=VALUE` for a map, `PATH` for the config file flag, then the value type name (`INT`, `STRING`, `DURATION`, `FILE`), omitting defaults and `,...`. When the missing value is followed by an unrecognized single-dash token other than a negative number (at least two characters starting with `-`, whose first rune matches no short flag anywhere in the command tree), the error adds `note: "<token>" starts with "-", so it was parsed as a flag` and `hint: write --<flag>=<value> to pass it as a value` (using the long flag name and Go-quoting the right-hand side if it contains whitespace, control characters, `"`, or `'`). Operands after `--` and extra operands on a leaf command fail with `unexpected argument`.

### Missing inputs

Missing input errors come after coercion, value-constraint, and group-conflict errors, so a value that is wrong or in conflict fails first, wherever it came from. An empty value for a required flag, or an empty list for a required list flag, is a value error and fails before any missing input. CONGA checks an empty value for a required argument when binding that argument, after missing flags and groups and before later required arguments are reported missing. When nothing else fails, one run reports every missing required flag, every `oneof` group with no member, and every missing required argument as separate `*conga.UsageError` values (one for all flags, one per group, and one for all arguments), joined with `errors.Join` when two or more occur. `app.Exit` prints one `error:` line per member and the usage block once, with exit code 2.

| Missing | Message |
|---|---|
| One required flag | `flag --host is required` |
| Several required flags | `flags --host, --user and --database are required` |
| A `oneof` group of two members | `one of --json or --yaml is required` |
| A `oneof` group of three or more members | `one of --json, --yaml or --toml is required` |
| One required argument | `argument <source> is required` |
| Several required arguments | `arguments <source> and <target> are required` |

A `oneof` group with one visible member (a single-member group, or one narrowed by `hidden`, `deprecated`, or a feature gate) counts as that flag being required and joins the flag list in command-chain declaration order. A required argument with a `default` tag is satisfied by it. Positional arguments are converted only after flags and groups succeed, so none reads a file or standard input while a flag or group is missing. `--why` prints its report before any of these errors.

A flag group conflict adds one `from:` line per member that did not come from the command line, flag first:

```text no-copy
tool: error: flags --to-file and --to-url are mutually exclusive
  from: --to-file: environment variable TOOL_TO_FILE
  from: --to-url: config key "to-url" in config file "tool.yaml", line 3, column 9
```

Errors built with `session.Error().For(...)` use the same `from:` line format for flags (`--<flag>: <origin>`) and prefix positional arguments with `argument <NAME>: default value`, emitting one line per non-CLI, non-unset input in the order `For` named them.

An error about a whole config file, such as an unknown key, names the file and, for YAML, JSON, or HCL, the line and column of the key (`from: config file "tool.yaml", line 4, column 1`), or the label of a `ConfigDocument` (`from: set by profiles.yaml › dev`). File discovery and loading errors (`config file "x" does not exist`, `cannot read config file "x"`, `cannot access config file "x"`, `cannot parse config file "x"`, `read dir "x": …`, `unsupported config file format ".ext" for "x"`, and `multiple conflicting config files found <location>: <files>`) and `.env` errors (`.env file "x" does not exist`, `cannot read .env file "x"`, `cannot access .env file "x"`, and `.env file "x", line N: ...`) name the file or directory on line 1 and add no `from:` line.

An error whose `Error()` returns `""` prints no lines.

### Joined errors

An error with `Unwrap() []error` whose text equals its members' texts joined by newlines (the shape `errors.Join` returns) prints member by member. Each member gets its own `<app>: error:` prefix, lines, and colors. Nested joins flatten, and nil members are skipped. An `fmt.Errorf` with two `%w`, a join wrapped by `fmt.Errorf`, and a member whose own text spans lines print as one error.

The usage block prints once, after every line, and only when the `*conga.UsageError` sets the exit code. In a join, the first member with an `ExitCode()` sets the code, so `errors.Join(usageErr, exit75Err)` exits 2 with the usage block and `errors.Join(exit75Err, usageErr)` exits 75 without one.

### Colors

`Exit` colors labels when stderr is a terminal: `error:` is bold red, `from:` and `note:` are dim, and `hint:` is bold cyan, while line 1 keeps the default foreground.

| Variable | Effect |
|---|---|
| `CONGA_COLOR` | A boolean. True colors a non-terminal stderr too, and false turns colors off. It outranks `NO_COLOR` and `CLICOLOR` |
| `NO_COLOR` | Any non-empty value turns colors off |
| `CLICOLOR` | `0` turns colors off |
| `TERM` | `dumb` turns colors off when none of `CONGA_COLOR`, `NO_COLOR` and `CLICOLOR` sets a preference |

`--why` uses the same rules for stdout. On Windows, CONGA turns on console escape-code handling when the stream is a console.

## Exit codes

`app.Exit(err)` terminates with 0, 1, 2, or an `ExitCoder`'s code:

| Code | Meaning |
|------|---------|
| **0** | Success (including a run that caught a signal under `app.Run()` and returned `nil`) |
| **1** | Any other error, such as a command runtime failure (`Runner.Run` or lifecycle hooks), a schema-build failure, a configuration or `.env` failure, an environment-, configuration-, or default-sourced value failure, a `Bootstrap` failure, or a plain `Validate` error |
| **2** | Usage error (`*conga.UsageError`): invalid command-line input such as unknown flags, parse failures, coercion failures, constraint violations, and missing required input, or an error from `session.UsageError` or `session.Error()` with a command-line input or `.Usage(true)`. Internal completion failures also exit 2, with a diagnostic on stderr |
| **129** | Non-nil error after `app.Run()` caught `SIGHUP` (128 + 1), unless an author `ExitCoder` overrides it |
| **130** | Non-nil error after `app.Run()` caught `SIGINT` (128 + 2), unless an author `ExitCoder` overrides it |
| **143** | Non-nil error after `app.Run()` caught `SIGTERM` (128 + 15), unless an author `ExitCoder` overrides it |
| **Other** | The code of the outermost `conga.ExitCoder` in the error chain |

When `app.Run()`'s own signal handler caught a signal, a non-nil error exits with `128 + signal` and prints no usage block (`app.UsageBlock` returns `""`) unless the outermost `conga.ExitCoder` is an author's own type. Both `*exec.ExitError` and `*conga.UsageError` yield to the signal code. On that path, a primary error wrapping `context.Canceled` or an `*exec.ExitError` killed by a signal or exiting `128 + signal` is silent, and in a joined primary those members are omitted while other primary members and suppressed `Finally` errors still print.

`app.ExitCode(err)` returns the status `app.Exit` exits with, and `app.UsageBlock(err)` returns the usage block `app.Exit` prints after the lines, without printing anything, so a program that reports errors itself matches `app.Exit`.

Built-in requests (`--help`, `help`, `--version`, `version`, and opt-in `--why` and `--completion <shell>`) write to stdout during `app.Run()` and return `nil` on clean completion. When a config file fails to load or a flag or argument fails to bind, `--why` writes its report and returns [the error the run gives](/reference/builtins/#reports-for-a-run-that-fails).

## ExitCoder

An error chooses its own exit code by implementing `conga.ExitCoder`:

```go
type ExitCoder interface {
	error
	ExitCode() int
}
```

The interface is structural, so an application error needs no CONGA import to satisfy it. `Exit` looks up the outermost `ExitCoder` in the chain with one `errors.AsType` call. A wrapper with its own `ExitCode` method therefore wins over an error it wraps.

| Code reported | Exit status |
|---|---|
| 1 to 255 | That code |
| 0, a negative code, or a code above 255 | 1 |

`*exec.ExitError` is an `ExitCoder`, so returning the error from a child process passes the child's exit code through. A child killed by a signal exits with 128 plus the signal number, as a shell reports it (`signal: killed` exits 137, `signal: segmentation fault` exits 139), and `Exit` still prints the message. On Windows an `*exec.ExitError`'s code passes through unchanged, so a crash code such as `0xC0000005` stays as it is. A hand-built `*exec.ExitError` with no process state has no code and exits 1.

An error whose `Error()` is empty prints no lines. It still exits with its code, which is 1 for a plain error.

## UsageError

`*conga.UsageError` is returned for command-line parse, coercion, and validation failures, by `session.UsageError` and `session.UsageErrorf`, and by `session.Error()` with a command-line input or `.Usage(true)`. Its fields are unexported:

```go
func (e *UsageError) Error() string
func (e *UsageError) Unwrap() error
func (e *UsageError) ExitCode() int
func (e *UsageError) CommandPath() string
func (e *UsageError) Origins() []string
func (e *UsageError) Note() string
func (e *UsageError) Hint() string
```

- `CommandPath()` returns the invocation path of the command where the failure occurred (for example, `"cloudctl deploy"`), or an empty string when the error has no command.
- `ExitCode()` always returns 2.
- `Origins()`, `Note()` and `Hint()` return the lines `app.Exit` prints below line 1, by the chain rule. The failed value's own come first, then those of the error behind the message. For an unknown flag or command, `Hint()` is the suggestion (`did you mean "--port"?`), and for a missing flag value followed by an unrecognized single-dash token, `Note()` and `Hint()` return the parsed-as-flag note and the `--<flag>=<value>` hint. A flag group conflict returns the origin of each member that did not come from the command line.
- `Error()` returns line 1 alone.
- `Unwrap()` returns the error behind the message. For a value that did not convert, it is the error the conversion step returned. That is the error of a `TextUnmarshaler` or registered parser, or CONGA's own parse error, whose type is not part of the API. For a value a `SelfValidator` rejected, it is the validator's error. For `session.UsageErrorf` or `ErrorBuilder.Newf` it is the `%w` operand, and for `ErrorBuilder.Wrap` or `ErrorBuilder.Wrapf` it is the wrapped error. It returns nil when CONGA found the problem itself, as for an unknown flag, an `enum`, `range` or `len` violation, or a flag group conflict.

The usage block that goes with the error comes from the app, as `app.UsageBlock(err)` returns it. [Which failures are usage errors](#which-failures-are-usage-errors) lists what is not a `*conga.UsageError`.

### Which failures are usage errors

The source of a value decides the exit path. A command-line token that fails to convert or violates a constraint is a `*conga.UsageError` with exit 2. A value from an environment variable, a configuration file, or a `default` tag is not from the command line, so it fails with an ordinary error, exit 1, no usage block. So do `Bootstrap` failures, schema failures, runtime failures, and a plain error returned by `Validate`. A flag group conflict (`xor`, `oneof`, `and`) is a usage error when at least one of the supplied flags came from the command line, and an ordinary error when they all came from the environment or a config file. A `default` tag never counts as supplied. The error keeps its origin on a `from:` line:

```text no-copy
# from the command line
app: error: invalid integer value "abc" for flag --port

# from the environment
app: error: invalid integer value "abc" for flag --port
  from: environment variable APP_PORT

# from a config file
app: error: invalid integer value "abc" for flag --port
  from: config key "port" in config file "/home/alice/.config/app/config.yaml", line 2, column 7

# from a default tag
app: error: invalid integer value "abc" for flag --port
  from: default value
```

The command-line value is a usage error with exit 2, while the other three exit 1. `errors.As` and `errors.Is` reach the original cause in all four cases, so an application `TextUnmarshaler` error, a standard library `*fs.PathError`, and a sentinel such as `fs.ErrNotExist` remain inspectable.

When a map flag merges entries from multiple sources, each entry takes its source and origin from the highest source that sets it (CLI, environment variable, `.env` file, config file with line and column, `ConfigDocument`, or default value). An entry failing `SelfValidator` or domain validation appends `entry "<key>"` to line 1, exits 2 as a `*conga.UsageError` (with no usage block) when that entry came from the command line, and exits 1 with a `from:` line naming that entry's own origin when it came from a lower source, even when another entry on the same map flag came from the command line.

Domain types that fail while converting the text (a `File` with `executable:"true"`, for example) follow the same rule. A bare name is resolved on `$PATH` during conversion, and an absolute path converts cleanly and fails `File.Validate`:

```sh error={2}
$ app --exe nosuchtool
app: error: executable "nosuchtool" not found in $PATH for flag --exe
```

```sh error={2}
$ app --exe /usr/local/bin/nosuchtool
app: error: executable "/usr/local/bin/nosuchtool" does not exist for flag --exe
```

Both exit 2 because the value came from the command line. `--why` makes the difference between the two stages visible. A `$PATH` miss fails during conversion, so `--exe` shows `invalid` and the error follows the report. `File.Validate` doesn't run under `--why`, so the absolute path shows as a normal value and the exit code is 0.

## Validate and Bootstrap errors

`Validator.Validate` returns its error as is, like `PreRun`, `Run`, and `PostRun`:

| `Validate` returns | `Exit` |
|---|---|
| A plain error | Message, exit 1, no usage block |
| An `ExitCoder`, wrapped or not | Message, the coder's code |
| `ctx.Err()` after cancellation or a deadline, bare or wrapped | Message, exit 1 |
| `session.UsageError(message)` or `session.UsageErrorf(format, args...)` | Message and the usage block for the command, exit 2 |
| `session.Error()` with `For(...)`, `Usage(...)`, `Note(...)`, `Hint(...)` | Classified by source or `.Usage(bool)`, with `from:`, `note:`, and `hint:` lines |

Return `session.UsageError` or `session.UsageErrorf` when a check always reports a command-line mistake. `session.UsageErrorf` keeps a `%w` operand as the error's cause. On a nil session the error has no command, so `Exit` prints no usage block. A message that is empty prints no error line and only the usage block.

`Bootstrapper.Bootstrap` errors also come back with their text unchanged and no prefix. A plain error exits 1, an `ExitCoder` exits with its code, and a nested app's `*conga.UsageError` exits 2.

### Input classification with `Session.Error`

`session.Error()` returns a `conga.ErrorBuilder` value that classifies the error from the sources of the `conga.Input` containers passed to `For`, and attaches `from:`, `note:`, and `hint:` lines (see [How to report and handle errors](/how-to/report-and-handle-errors/#classify-errors-by-input-source-with-sessionerror)):

```go
type Input interface{ /* sealed */ }

func (s *Session) Error() ErrorBuilder

func (b ErrorBuilder) For(inputs ...Input) ErrorBuilder
func (b ErrorBuilder) Usage(usage bool) ErrorBuilder
func (b ErrorBuilder) Note(note string) ErrorBuilder
func (b ErrorBuilder) Hint(hint string) ErrorBuilder

func (b ErrorBuilder) New(message string) error
func (b ErrorBuilder) Newf(format string, args ...any) error
func (b ErrorBuilder) Wrap(err error) error
func (b ErrorBuilder) Wrapf(err error, format string, args ...any) error
```

`ErrorBuilder` is a value type, so `For`, `Usage`, `Note`, and `Hint` return updated copies without mutating earlier builders.

`Input` is satisfied by pointers to pure value containers (`*OptionalFlag`, `*RequiredFlag`, `*OptionalArg`, `*RequiredArg`, `*Counter`, `*DashArgs`, and `*RawArgs`). Passing a value copy, a plain variable, `*Command`, `*ConfigFile`, or `*Features` fails to compile. `*DashArgs` and `*RawArgs` count as command-line inputs when `IsSet()` or non-empty, and as unset otherwise.

Each terminal keeps line 1 verbatim without appending a flag or argument suffix:

- `New(message)` builds an error with line 1 equal to `message` and no cause.
- `Newf(format, args...)` formats via `fmt.Errorf`, keeping `%w` operands reachable through `errors.Is`, `errors.As`, and `errors.Unwrap`.
- `Wrap(err)` returns `nil` when `err` is `nil`. Otherwise it keeps `err.Error()` as line 1, sets `err` as the unwrapped cause, and inherits `err`'s `Origins()` (when `For` produces no `from:` line), `Note()`, and `Hint()` unless overridden on the builder.
- `Wrapf(err, format, args...)` returns `nil` when `err` is `nil`. Otherwise it formats the prefix via `fmt.Sprintf`, joins prefix and `err.Error()` with `": "` (omitting the separator when either side is empty), and sets `err` as the unwrapped cause.

When `.Usage` is omitted, `ErrorBuilder` classifies the error from the inputs named in `For`:

| Configuration | Named inputs' sources | Returned type | Exit | Usage block | `from:` lines |
|---|---|---|---|---|---|
| Auto | 1 named input from `SourceCLI` | `*conga.UsageError` | 2 | None | None |
| Auto | 2 or more named inputs (at least 1 `SourceCLI`) | `*conga.UsageError` | 2 | Mode's usage block | One per non-CLI, non-unset input |
| Auto | All env, config, default, or unset, or no `For` | Unexported error | 1 | None | One per non-unset input |
| `.Usage(true)` | Any (with or without `For`) | `*conga.UsageError` | 2 | Mode's usage block | One per non-CLI, non-unset input |
| `.Usage(false)` | Any (with or without `For`) | Unexported error | 1 | None | One per non-CLI, non-unset input |

On a nil or uninitialized `*Session`, `Session.Error()` classifies from each container's own `Source()` and omits `from:` lines and the usage block. On an initialized session, passing an `Input` not bound to an active command in the command chain panics.

## Feature-gating and map-folding failures

Feature gating and map folding report errors by the input source that introduced the invalid data:

| Failure | Error | Exit |
|---------|-------|:----:|
| Inactive gated flag or subcommand supplied on the command line, unknown feature key, or invalid feature value | `*conga.UsageError` | 2 |
| Unknown feature key in a config file | Ordinary error | 1 |
| Invalid feature value in a config file | Ordinary error | 1 |
| Config key naming a flag whose gating feature is inactive | Ordinary error | 1 |
| Config key naming a flag whose gating feature the command line or environment turned off | Ignored | – |
| Environment variable naming an inactive gated flag | Ignored (the inactive flag never reaches environment binding) | – |
| Unknown feature key in the feature map environment variable | Ordinary error | 1 |
| Invalid feature value in the feature map environment variable | Ordinary error | 1 |
| Map flag entry without `=`, with an invalid key, or with a structure error, in a config file (even when a higher source sets the flag) | Ordinary error | 1 |
| Map flag entry in a config file whose value does not parse, unless a nearer cascading file, a `ConfigDocument`, or a higher source sets the key | Ordinary error | 1 |
| Map flag entry in one config file or one `ConfigDocument` call that sets a key under two spellings, unless a nearer cascading file, a later document call, or a higher source sets the key | Ordinary error | 1 |
| Malformed map flag syntax in an environment variable | Ordinary error | 1 |
| Map entry failing its `SelfValidator` check | `*conga.UsageError` for a command-line entry, ordinary error otherwise | 2 or 1, by the entry's own source |
| Attached value on `--why` without `conga.WhyOptionJSON()`, or invalid format passed to `--why` with it enabled | `*conga.UsageError` | 2 |
| Error returned from `Bootstrapper.Bootstrap` | Returned as is | 1, or the `ExitCoder`'s code |

## Schema errors

Programmer errors during schema construction abort at startup before execution begins (exit code 1). Each one prints its message on line 1, and many add a `note:` line with the detail and a `hint:` line with the fix:
- Declaring `conga.Features[T]` or `feature:"..."` tags without calling `app.EnableFeatures()`.
- Declaring both `env` and `envprefix` on a `conga.Features` container, or a feature-field `env` tag under a combined-map container.
- Binding one environment variable through two feature fields (explicitly or through prefix derivation), or through a feature and a flag.
- Binding a flag or feature to the environment variable the app reads a config file path from (`<PREFIX>_CONFIG`, or the `ConfigFile` field's `env` tag). An example is `struct CLI field Config: environment variable "PC_CONFIG" is bound by both the config file variable and flag --config`, with a `hint: give the flag another env tag or exclude it with env:"-"` line.
- Combining `conga.ConfigExplicit(...)` with `conga.ConfigPaths(...)` or `conga.ConfigCascading()`.
- Declaring the `bootstrap` tag when neither the declaring command nor an ancestor implements `conga.Bootstrapper`.
- Combining the `bootstrap` and `feature` tags on the same field.
- Declaring the `bootstrap` tag on unsupported field types (structs, pointers, interfaces).
- Inconsistent `stage` tags violating the all-or-nothing requirement on feature structs.
- Declaring `enum` on a path field (`conga.File`, `conga.Dir`, `conga.FileContent`, a filterable type, or a `file`, `dir`, `exec`, or `symlink` predictor tag): `struct Deploy field Manifest: tag "enum" is not supported on conga.File`, with a `hint: use tag "glob" to filter completion candidates, or a string field with tag "enum" to accept a fixed set of names` line.
- An `enum` value that the field's type cannot parse, for the types listed under [`enum` values](/reference/struct-tags/#enum-values): `struct CLI field Timeout: enum value "5x" is not a valid time.Duration`, with the parser's `note:` line.
- Setting `enumhint:"-"` on a field without declared enums, or where the `help` tag already references `{{enum}}`.
- Ancestor flag shadowing across command-subcommand hierarchies, including the built-in version command's `--json` and a CLI-exposed `Features[T]` flag.
- Overlapping config keys in an app that reads config files: equal flag keys, a `config` tag's key inside another flag's key, a key equal to a subcommand's section (including `completion` when `EnableCompletion()` and user subcommands are present), or a `config` tag's key inside one. An example is `command "app": flag --host (config key "db.host") collides with flag --db (config key "db")`, with `note: ambiguous in config files` and `hint: use another config tag, or config:"-" to keep it out of config files`.
- Built-in short flag collisions: assigning a short rune via `app.HelpShortFlag` or `app.VersionShortFlag` that collides with an application flag, or assigning the same rune to both built-in flags.
- Declaring `default` or `enum` on a `Counter`: `struct CLI field Verbose: tag "enum" is not supported on counter flags`, with `note: counters count command-line occurrences starting at 0` and `hint: use OptionalFlag[T] for a fixed set of values`.
- Declaring `default`, `xor`, or `oneof` on a `RequiredFlag[T]`.
- Declaring `negatable` on a non-boolean flag: `struct CLI field Port: tag "negatable" is only valid on boolean flags, got int`. The tag's presence triggers it, including `negatable:"false"`. A value other than empty, `true`, or `false` reports the boolean-tag error below instead.
- Invalid group definitions: declaring `default` on a `oneof` member, two members of the same `oneof` or `xor` group sharing an `and` group, a `xor` or `and` group with fewer than two members, a `oneof` group with fewer than two members unless its sole member is a `Counter`, or an empty or whitespace group name.
- Invalid section definitions: declaring a `section` value with leading or trailing whitespace.
- CONGA tags on an exported plain field or a blank `_` field of a command struct, such as `name` or `help`, or on an embedded field of a command struct whose fields CONGA reads, such as `section` on an embedded `CloudFlags`: `struct CLI field CloudFlags: tag "section" is not valid on a plain field`. Tags on plain fields inside a struct embedded in a command struct are ignored.
- In a `conga.Features[T]` struct, a struct embedded through a pointer fails `struct C field ptrExtra: struct embedded in a feature struct must be embedded by value`, and a CONGA tag on an embedded field fails `struct A field extra: tag "help" is invalid on embedded struct`, with a `note:` naming the roles that accept that tag. Foreign tags such as `json:",inline"` pass, and unknown keys fail with the `app.AllowTags(...)` hint.
- A container that CONGA can't bind. An error about a field of an embedded struct names its Go selector path, such as `CloudFlags.Region`.
  - An unexported container field, including `_`: `struct CLI field region: container field must be exported`.
  - An exported pointer to a container, named or embedded: `struct CLI field Region: container field must not be a pointer`.
  - A named struct field that holds containers by value, unless its type [counts as a container](/reference/struct-tags/#flags-optionalflagt-requiredflagt-counter): `struct CLI field Cloud: containers inside a named struct field are not supported`, with a `hint: embed the struct, or use conga.Command[T] for a subcommand` line.
  - A struct that holds containers, embedded through a pointer: `struct CLI field CloudFlags: struct with containers must be embedded by value`.
- Unrecognized struct tags without calling `app.AllowTags(...)` (including `conga:"..."` directives).
- A boolean tag (`hidden`, `negatable`, `bootstrap`, `implicit`, `safe`, `multi`, or a domain type's boolean tag such as `existing`) with a value other than empty, `true`, or `false`: `struct CLI field Debug: tag "hidden" expects "true" or "false", got "yes"`.
- Declaring `ConfigFile` or `Features` on any command struct other than the root.
- A flag or positional argument whose type, slice element type, or map key or value type has no parser: `struct CLI field Zone: unsupported type *time.Location`, with a `hint: register a parser with app.Use(timezone.RegisterLocation)` line. The hint names `app.RegisterType`, or the domain-package binding for `time.Location`, `user.User`, `user.Group`, `net.Interface`, `url.URL`, and the pointer to each. For a nested slice or map, the hint says to give it a named type that implements `encoding.TextUnmarshaler`.
- A flag, positional argument, slice element, or map value whose type is a plain `[]byte` (`[]uint8`, or a named `[]byte` without `encoding.TextUnmarshaler`): `struct CLI field Data: unsupported type []byte`, with `note: a []byte value could be text, a list of numbers, or encoded bytes` and a `hint:` naming `conga.Bytes`, `encoded.Hex`, `encoded.Base64`, `conga.FileContent`, `encoding.TextUnmarshaler` on the named type, or a named `uint8` element type (`type Octet uint8`) for top-level fields.
- A leaf command that does not implement `conga.Runner`: `struct LeafCmd: runner not implemented`, with a `hint: implement conga.Runner: Run(context.Context, *conga.Session) error` line.
- A command struct implementing `Runner`, `Validator`, `PreRunner`, `PostRunner`, `Finalizer`, or `Bootstrapper` on its value type (via a value receiver, an embedded pointer mixin such as `*Base`, or an embedded interface such as `conga.Runner`): `struct Export: lifecycle hook Validate is callable on a value of Export`, with `note: a value receiver, an embedded pointer, or an embedded interface provides it` and `hint: run conga-lint for the exact cause`. [`conga-lint`](/reference/conga-lint/#checks) names the specific value receiver, embedded pointer, or embedded interface. Value-embedded mixins with pointer-receiver hooks stay allowed, and `SelfValidator` on domain types is unaffected.

## Panics

Developer misuse of the API panics with a fixed message instead of returning an error. `Run` returns schema errors as ordinary errors instead of panicking.

| Misuse | Panic message |
|---|---|
| `conga.New` given more than one root | `conga: New accepts at most one root instance` |
| `conga.New` given a nil root | `conga: New requires a non-nil root instance` |
| `app.Predictor` with an empty name | `conga: predictor name cannot be empty` |
| `app.Predictor` with a built-in predictor's name | `conga: cannot register predictor "<name>": reserved built-in predictor name` |
| `app.Predictor` with a name already registered | `conga: predictor "<name>" is already registered` |
| `RegisterType` with a nil parser, or on a nil app | `conga: RegisterType requires a non-nil parser`, `conga: RegisterType requires a non-nil app` |
| `RegisterType` for a map or slice type | `conga: RegisterType does not accept map type <M>; maps bind entry by entry, so register the key or value type instead`, `conga: RegisterType does not accept slice type <S>; slices bind element by element, so register the element type instead` |
| `RegisterType` for a slice or map type that implements `encoding.TextUnmarshaler` | `conga: RegisterType does not accept <T>; it implements encoding.TextUnmarshaler, so it binds as one value without registration` |
| `conga.ConfigPaths()` with no paths, or an empty path | `conga: app.ConfigOptions(conga.ConfigPaths(...)): at least one path is required`, `…: path entries must be non-empty` |
| `conga.ConfigExplicit("")` | `conga: app.ConfigOptions(conga.ConfigExplicit(...)): the explicit path cannot be empty` |
| A nil `context.Context` passed to `RunContext`, or to `Run` on `HelpCommand`, `VersionCommand`, or `CompletionCommand` | `conga: nil Context` |
| A second `Run` or `RunContext` on the same `App` | `conga: App already executed` |
| `session.Root[T]()` with a `T` other than the root command type | `conga: Session.Root[<T>] called, but root command type is <root>` |
| `session.Error().For(...)` passed an unbound or unselected `Input` on an initialized session | `conga: Session.Error().For: input is not bound to the active command` |
| `From` called on a nil `*ConfigDocument` | `conga: nil ConfigDocument; use the zero value (var document conga.ConfigDocument)` |
| A write method on the zero `conga.ConfigBuilder` | `conga: zero ConfigBuilder; obtain one from ConfigDocument.From` |
| `ConfigBuilder.Section("")` or `ConfigBuilder.Map("", ...)` | `conga: ConfigBuilder.Section: section name cannot be empty` |
| `ConfigBuilder.Text` with a nil `encoding.TextMarshaler` or a nil pointer | `conga: ConfigBuilder.Text: nil TextMarshaler` |

A panic whose message starts with `conga: invariant violation:` indicates an internal CONGA bug.

## Usage rendering on errors

`UsageOnError(mode)` controls what `Exit` prints below a usage error:

| Mode | Output |
|------|--------|
| `conga.UsageSummary` (default) | Clean error, 1–2 line syntax, `--help` hint |
| `conga.UsageFull` | Clean error plus the complete help screen |
| `conga.UsageHint` | Clean error plus a single `Run '<cmd> --help'` hint |
| `conga.UsageSilence` | The error and its `from:`, `note:` and `hint:` lines, no usage block |

Three shapes follow from the kind of failure:

- Command-line value errors name the flag or argument and the offending value, so they render no usage block in any mode. These are coercion failures (`unknown byte size unit "XB" in "5XB" for flag --max-memory`, `ambiguous byte size unit "KB" in "5KB" for flag --max-memory`), value-constraint violations (`"/etc/passwd" is a file, but a directory was expected for flag --dir`, `value 150 is out of range [0..100] for flag --score`), and single-input command-line errors from `session.Error().For(&flag)` when `.Usage(true)` is omitted.
- Errors that benefit from usage context keep the mode's rendering. These are unknown commands and flags, missing required flags and arguments, mutually exclusive or grouped flags, stdin read twice, an unknown feature on the command line, the errors from `session.UsageError`, and `session.Error()` with `.Usage(true)` or two or more named inputs where at least one came from the command line.
- A missing subcommand prints the full help of its command for `UsageSummary` and `UsageFull`, the hint for `UsageHint`, and no usage block for `UsageSilence`.

The usage block comes from the error's own command, so a `*conga.UsageError` without one (a nil session, or a zero value) prints no block. Environment-, configuration-, and default-sourced value failures are not usage errors, so they render `app: error: ...` with their `from:`, `note:` and `hint:` lines, exit 1, and no usage block. A group failure whose members all came from the environment or a config file renders the same way.
