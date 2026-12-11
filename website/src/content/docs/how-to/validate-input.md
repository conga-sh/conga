---
title: How to validate input
description: Require flags, limit values to a set, bound numbers, durations, lengths and counts, reject conflicting flags, demand exactly one of a group, require flags together, and check values against each other with Validator.
---

This guide builds an `export` command that sends records to a file or a URL, and adds one kind of check at each step. Each check runs before `Run`. A command-line value that fails one is a usage error. The program prints the problem and exits with status 2. A value from the environment, a config file, or a `default` tag exits with status 1 and prints no usage block. A failed group check (`xor`, `oneof`, `and`) is a usage error when one of its flags came from the command line, and exits with status 1 when they all came from the environment or a config file.

## Require a flag

Declare the field as a `conga.RequiredFlag[...]` container, in place of `conga.OptionalFlag[...]`:

```go title="main.go" hidden={1-8}
package main

import (
	"context"
	"fmt"

	"github.com/conga-sh/conga"
)

type Export struct {
	Token  conga.RequiredFlag[string] `help:"API token"`
	Format conga.OptionalFlag[string] `default:"json" help:"Output format"`
}

func (e *Export) Run(ctx context.Context, session *conga.Session) error {
	fmt.Fprintf(session.Stdout(), "exporting as %s\n", e.Format.Get())

	return nil
}

func main() {
	app := conga.New[Export]().Name("export").EnvPrefix("EXPORT")

	if err := app.Run(); err != nil {
		app.Exit(err)
	}
}
```

```sh error={2}
$ export
export: error: flag --token is required

Usage:
  export --token=STRING [flags]

Run 'export --help' for more information.
```

The usage line shows `--token=STRING` outside `[flags]`. `EnvPrefix("EXPORT")` gives each flag an environment variable, `EXPORT_TOKEN` for this one. A value there, or in a config file when the app reads one, also satisfies a required flag, so the user can leave `--token` off the command line. An empty value fails the requirement, so `--token=` reports `empty value for flag --token`. A required flag can't have a `default` tag.

If `""` is a valid value, use `conga.OptionalFlag[string]` instead of `conga.RequiredFlag[string]` and check `IsSet` in `Validate`, returning an error when the flag was left out:

```go
func (e *Export) Validate(ctx context.Context, session *conga.Session) error {
	if !e.Token.IsSet() {
		return session.UsageError("flag --token is required")
	}

	return nil
}
```

The returned error prints what a missing required flag prints, exit 2, with a usage block. With `conga.OptionalFlag[string]`, `--token=` passes and counts as set for groups.

## Allow only a set of values

An `enum` [tag](/reference/struct-tags/#flags-optionalflagt-requiredflagt-counter) lists the values the flag accepts, separated by commas:

```go title="main.go" {3}
type Export struct {
	Token  conga.RequiredFlag[string] `help:"API token"`
	Format conga.OptionalFlag[string] `default:"json" enum:"json,csv,yaml" help:"Output format"`
}
```

```sh error={2}
$ export --token abc --format xml
export: error: invalid value "xml" for flag --format
  note: accepted values: json, csv, yaml
```

Help lists the values after the flag's help text:

```text no-copy
      --format="json"  Output format [enum: json, csv, yaml]
```

Shell completion offers the same values.

## Bound numbers, lengths, and counts

Three tags put bounds on a value, written as `min..max`. `Timeout` is a `time.Duration`, so the file now imports `time`:

- `range` bounds a number, a duration, or a size.
- `len` bounds the length of a string.
- `items` bounds the number of values in a list or a map.

```go title="main.go" ins={4-7}
type Export struct {
	Token   conga.RequiredFlag[string]        `help:"API token"`
	Format  conga.OptionalFlag[string]        `default:"json" enum:"json,csv,yaml" help:"Output format"`
	Limit   conga.OptionalFlag[int]           `default:"100" help:"Records to export" range:"1..1000"`
	Timeout conga.OptionalFlag[time.Duration] `default:"30s" help:"Time limit" range:"1s..5m"`
	Label   conga.OptionalFlag[string]        `help:"Label for the export" len:"3..20"`
	Fields  conga.OptionalFlag[[]string]      `help:"Fields to include" items:"1..5"`
}
```

Each bound has its own message:

```sh error={2}
$ export --token abc --limit 0
export: error: value 0 is out of range [1..1000] for flag --limit
```

```sh error={2}
$ export --token abc --timeout 10m
export: error: value 10m0s is out of range [1s..5m] for flag --timeout
```

```sh error={2}
$ export --token abc --label ab
export: error: value "ab" length 2 is out of range [3..20] for flag --label
```

```sh error={2}
$ export --token abc --fields a,b,c,d,e,f
export: error: item count 6 is out of range [1..5] for flag --fields
```

Help shows each bound:

```text no-copy
      --limit=100          Records to export [1..1000]
      --timeout=30s        Time limit [1s..5m]
      --label=STRING       Label for the export [len: 3..20]
      --fields=STRING,...  Fields to include [items: 1..5]
```

An optional flag with a bound can still be left out. Make it a required flag when it must be given. Either side of a [bound](/reference/struct-tags/#bounds-syntax) can be left open, as in `range:"1.."`, and a single number, as in `items:"5"`, means exactly that many.

:::caution[Defaults are checked too]
CONGA checks a `default` against the field's bound at every run. A `default:"5000"` on `Limit` passes startup, then fails every run that leaves `--limit` out, as a failure the user can't fix from the command line:

```sh error={2}
$ export
export: error: value 5000 is out of range [1..1000] for flag --limit
  from: default value
```

The run exits with status 1. A user who sets the flag on the command line overrides the default and gets a usage error with status 2 if the command-line value is also out of range.
:::

## Reject flags that conflict

Give flags the same `xor` group name, and the user can give at most one of them:

```go title="main.go" ins={3-4}
type Export struct {
	// ...
	Gzip    conga.OptionalFlag[bool]          `help:"Compress with gzip" xor:"compression"`
	Zstd    conga.OptionalFlag[bool]          `help:"Compress with zstd" xor:"compression"`
}
```

```sh error={2}
$ export --token abc --gzip --zstd
export: error: flags --gzip and --zstd are mutually exclusive

Usage:
  export --token=STRING [flags]

Run 'export --help' for more information.
```

A flag counts as given when the user writes it at all, whatever its value, so `--gzip=false --zstd` fails the same way. Help names the other flag of the group on each line:

```sh
$ export --help | grep -e --gzip -e --zstd
      --gzip               Compress with gzip [env: EXPORT_GZIP] [xor: --zstd]
      --zstd               Compress with zstd [env: EXPORT_ZSTD] [xor: --gzip]
```

A flag set in the environment counts as given too, and the error's `from:` line names its variable:

```sh error={2}
$ EXPORT_GZIP=true export --token abc --zstd
export: error: flags --gzip and --zstd are mutually exclusive
  from: --gzip: environment variable EXPORT_GZIP

Usage:
  export --token=STRING [flags]

Run 'export --help' for more information.
```

When both flags come from the environment, the user typed nothing that caused the conflict. The program prints the error without usage and exits with status 1:

```sh error={2}
$ EXPORT_GZIP=true EXPORT_ZSTD=true export --token abc
export: error: flags --gzip and --zstd are mutually exclusive
  from: --gzip: environment variable EXPORT_GZIP
  from: --zstd: environment variable EXPORT_ZSTD
```

## Demand exactly one of a group

Give flags the same `oneof` group name, and the user must give exactly one of them. Here the export goes to a file or a URL:

```go title="main.go" ins={3-4}
type Export struct {
	// ...
	ToFile  conga.OptionalFlag[string]        `help:"Write to a file" oneof:"destination" placeholder:"PATH"`
	ToURL   conga.OptionalFlag[string]        `help:"Upload to a URL" oneof:"destination" placeholder:"URL"`
}
```

Leaving both out fails:

```sh error={2}
$ export --token abc
export: error: one of --to-file or --to-url is required

Usage:
  export --token=STRING (--to-file=PATH | --to-url=URL) [flags]

Run 'export --help' for more information.
```

Leaving out a required flag as well reports both, one `error:` line each, and prints the usage block once:

```sh error={2-3}
$ export
export: error: flag --token is required
export: error: one of --to-file or --to-url is required

Usage:
  export --token=STRING (--to-file=PATH | --to-url=URL) [flags]

Run 'export --help' for more information.
```

Giving both fails too:

```sh error={2}
$ export --token abc --to-file out.json --to-url https://example.com/upload
export: error: flags --to-file and --to-url are mutually exclusive

Usage:
  export --token=STRING (--to-file=PATH | --to-url=URL) [flags]

Run 'export --help' for more information.
```

The usage line shows the group as `(--to-file=PATH | --to-url=URL)`. A member of a `oneof` group can't have a `default` tag.

## Require flags together

Give flags the same `and` group name, and the user must give all of them or none, from any mix of the command line, the environment, and a config file:

```go title="main.go" ins={3-4}
type Export struct {
	// ...
	Username conga.OptionalFlag[string]        `and:"auth" help:"Proxy user name"`
	Password conga.OptionalFlag[string]        `and:"auth" help:"Proxy password"`
}
```

```sh error={2}
$ export --token abc --to-file out.json --username ada
export: error: flag --username must be given together with --password

Usage:
  export --token=STRING (--to-file=PATH | --to-url=URL) [flags]

Run 'export --help' for more information.
```

```sh
$ export --token abc --to-file out.json --username ada --password s3cret
exporting as json
```

Help names the other flag of the group on each line:

```sh
$ export --help | grep -e --username -e --password
      --username=STRING    Proxy user name [env: EXPORT_USERNAME] [and: --password]
      --password=STRING    Proxy password [env: EXPORT_PASSWORD] [and: --username]
```

A password left in `EXPORT_PASSWORD` counts as given, so a run without `--username` fails. The program prints the error without usage and exits with status 1:

```sh error={2}
$ EXPORT_PASSWORD=s3cret export --token abc --to-file out.json
export: error: flag --password must be given together with --username
  from: --password: environment variable EXPORT_PASSWORD
```

## Check values against each other

When a rule involves more than one value, or more than a tag can say, implement `conga.Validator` on the command:

```go
type Validator interface {
	Validate(ctx context.Context, session *Session) error
}
```

Here the export covers a date range, and the last day can't come before the first. Pass the checked flags to `session.Error().For(...)` so CONGA classifies the failure by where each value came from:

```go title="main.go" ins={3-4,7-32}
type Export struct {
	// ...
	Since    conga.OptionalFlag[string]        `default:"2026-01-01" help:"First day to export (YYYY-MM-DD)"`
	Until    conga.OptionalFlag[string]        `default:"2026-01-31" help:"Last day to export (YYYY-MM-DD)"`
}

func (e *Export) Validate(ctx context.Context, session *conga.Session) error {
	since, err := time.Parse(time.DateOnly, e.Since.Get())
	if err != nil {
		return session.Error().
			For(&e.Since).
			Note("accepted format: YYYY-MM-DD").
			Newf("invalid date %q for --since", e.Since.Get())
	}

	until, err := time.Parse(time.DateOnly, e.Until.Get())
	if err != nil {
		return session.Error().
			For(&e.Until).
			Note("accepted format: YYYY-MM-DD").
			Newf("invalid date %q for --until", e.Until.Get())
	}

	if until.Before(since) {
		return session.Error().
			For(&e.Since, &e.Until).
			Hint("pick an --until on or after --since").
			New("--until must not be before --since")
	}

	return nil
}
```

When `--since` comes from the command line and `--until` falls back to its default, `New` returns a `*conga.UsageError`, adds a `from:` line for `--until`, prints usage, and exits with status 2:

```sh error={2}
$ export --token abc --to-file out.json --since 2026-02-01
export: error: --until must not be before --since
  from: --until: default value
  hint: pick an --until on or after --since

Usage:
  export --token=STRING (--to-file=PATH | --to-url=URL) [flags]

Run 'export --help' for more information.
```

When `EXPORT_SINCE` sets `--since` in the environment instead, neither flag came from the command line. The program lists both origins, omits the usage block, and exits with status 1:

```sh error={2}
$ EXPORT_SINCE=2026-02-01 export --token abc --to-file out.json
export: error: --until must not be before --since
  from: --since: environment variable EXPORT_SINCE
  from: --until: default value
  hint: pick an --until on or after --since
```

A check over a single command-line flag, like the date format check on `--since`, exits with status 2 and prints the error line and its note without the usage block:

```sh error={2}
$ export --token abc --to-file out.json --since 2026/02/01
export: error: invalid date "2026/02/01" for --since
  note: accepted format: YYYY-MM-DD
```

`Validate` runs after every tag check has passed, and before `Run` and any lifecycle hook, so it can trust that the flags hold valid values and the program has opened nothing yet. Write the message the user should see. CONGA prints it after `export: error:`.

`Run` returns the error from `Validate` as is ([Errors and exit codes](/reference/errors/)). A plain error, such as one made with `errors.New`, exits with status 1 and prints no usage block. Call `session.Error().For(...)` when a check reads input containers, or `session.UsageError` for a check that always reports a command-line mistake.

## Know what users see

`EnvPrefix("EXPORT")` gives each flag a variable such as `EXPORT_LIMIT`.

| What the user does | Result |
|---|---|
| Leaves out a required flag | `flag --token is required`, then usage, exit 2 |
| Passes `--token=` | `empty value for flag --token`, exit 2 |
| Leaves `token: ""` in a config file when the app reads one | `empty value for flag --token`, with a `from:` line, exit 1 |
| Leaves out several required flags | One error names them all, in the form `flags --a and --b are required`, then usage, exit 2 |
| Sets the required flag in the environment only | Works |
| Gives a value outside the `enum` list | `invalid value "xml" for flag --format`, with a `note: accepted values: json, csv, yaml` line, exit 2 |
| Gives a value outside a bound | `value 0 is out of range [1..1000] for flag --limit`, exit 2 |
| Sets a value outside a bound in the environment | `value 5000 is out of range [1..1000] for flag --limit`, with a `from: environment variable EXPORT_LIMIT` line, exit 1 |
| Gives two flags from one `xor` group | `flags --gzip and --zstd are mutually exclusive`, then usage, exit 2 |
| Gives `--gzip=false` with `--zstd` | The same error, because `--gzip` counts as given |
| Sets one `xor` flag in the environment and gives the other on the command line | `flags --gzip and --zstd are mutually exclusive`, with a `from: --gzip: environment variable EXPORT_GZIP` line, then usage, exit 2 |
| Sets both `xor` flags in the environment | `flags --gzip and --zstd are mutually exclusive` with a `from: …` line per variable, exit 1 |
| Gives no flag from a `oneof` group | `one of --to-file or --to-url is required`, then usage, exit 2 |
| Sets one `oneof` flag in the environment and gives the other on the command line | `flags --to-file and --to-url are mutually exclusive`, with a `from: --to-url: environment variable EXPORT_TO_URL` line, then usage, exit 2 |
| Sets both `oneof` flags in the environment | `flags --to-file and --to-url are mutually exclusive` with a `from: …` line per variable, exit 1 |
| Gives only part of an `and` group | `flag --username must be given together with --password`, then usage, exit 2 |
| Gives `--username` and sets the password in the environment | Works |
| Sets only the password in the environment | `flag --password must be given together with --username`, with a `from: --password: environment variable EXPORT_PASSWORD` line, exit 1 |
| Gives an invalid date for `--since` on the command line | `invalid date "…" for --since`, with a `note: accepted format: YYYY-MM-DD` line, exit 2 |
| Sets an invalid date for `--since` in the environment | `invalid date "…" for --since`, with `from: --since: environment variable EXPORT_SINCE` and `note:` lines, exit 1 |
| Gives `--since 2026-02-01` on the command line with default `--until` | `--until must not be before --since`, with `from: --until: default value` and `hint:` lines, then usage, exit 2 |
| Sets `EXPORT_SINCE=2026-02-01` in the environment with default `--until` | `--until must not be before --since`, with `from:` lines for both flags and the `hint:` line, exit 1 |
| Gives values that `Validate` rejects with `session.UsageError` | The returned message, then usage, exit 2 |
| Gives values that `Validate` rejects with a plain error | The returned message, exit 1 |
| Leaves out a flag whose `default` is outside its bound | `value 5000 is out of range [1..1000] for flag --limit`, with a `from: default value` line, exit 1, on every such run |

## Where to go next

- [Flags](/reference/struct-tags/#flags-optionalflagt-requiredflagt-counter): every validation tag, and the group rules.
- [Bounds syntax](/reference/struct-tags/#bounds-syntax): open bounds, and bounds for sizes and durations.
- [How to declare flags](/how-to/declare-flags/): the flag types these checks apply to.
- [About error reporting](/explanation/error-reporting/): why a failed check exits with status 2.
