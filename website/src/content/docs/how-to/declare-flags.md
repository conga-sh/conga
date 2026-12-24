---
title: How to declare flags
description: Declare typed flags with defaults, short names and aliases, negatable booleans, repeat counters, list flags, and key=value map flags.
---

This guide builds a `fetch` command that downloads a URL, and gives it one flag of each kind. If you're new to CONGA, [the quickstart](/tutorials/quickstart/) builds a first command step by step.

## Give a flag a type and a default

CONGA builds a command's flags from the fields of its struct. The type of each flag field is a container, `conga.OptionalFlag[...]` for an optional flag or `conga.RequiredFlag[...]` for a required one. The type in the brackets is the type of the flag's value, so a `conga.OptionalFlag[int]` field is an optional flag that takes an integer.

The field name sets the flag name in kebab case, so `Retries` becomes `--retries`, and the `default` [tag](/reference/struct-tags/#flags-optionalflagt-requiredflagt-counter) sets the value used when the user doesn't give the flag. Here `fetch` has three flags, plus the URL as a [positional argument](/how-to/accept-positional-arguments/):

```go title="main.go" hidden={1-9}
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/conga-sh/conga"
)

type Fetch struct {
	URL     conga.RequiredArg[string]         `help:"Address to download"`
	Output  conga.OptionalFlag[string]        `default:"-" help:"File to write"`
	Retries conga.OptionalFlag[int]           `default:"3" help:"Attempts before giving up"`
	Timeout conga.OptionalFlag[time.Duration] `default:"30s" help:"Time limit per attempt"`
}

func (f *Fetch) Run(ctx context.Context, session *conga.Session) error {
	fmt.Fprintf(session.Stdout(), "fetching %s to %s: %d tries, %s each\n", f.URL.Get(), f.Output.Get(), f.Retries.Get(), f.Timeout.Get())

	return nil
}

func main() {
	app := conga.New[Fetch]().Name("fetch")

	if err := app.Run(); err != nil {
		app.Exit(err)
	}
}
```

The command's `Run` method reads each flag's value with the container's `Get` method. Help shows each flag with its default:

```sh
$ fetch --help
Usage:
  fetch [flags] <url>

Arguments:
  <url>  Address to download

Flags:
      --output="-"   File to write
      --retries=3    Attempts before giving up
      --timeout=30s  Time limit per attempt
      --help         Show help
      --version      Show version
```

```sh
$ fetch https://example.com
fetching https://example.com to -: 3 tries, 30s each
```

```sh
$ fetch https://example.com --output page.html --retries 5 --timeout 2m
fetching https://example.com to page.html: 5 tries, 2m0s each
```

A value that CONGA can't convert to the flag's type is a usage error, exit 2:

```sh error={2}
$ fetch https://example.com --timeout 30
fetch: error: invalid duration "30" for flag --timeout
  note: accepted units: ns, us (or µs), ms, s, m, h
```

When the user repeats a flag, the last value wins. CONGA still converts every value, so a typo in an earlier one is an error, exit 2:

```sh
$ fetch https://example.com --retries 2 --retries 5
fetching https://example.com to -: 5 tries, 30s each
```

```sh error={2}
$ fetch https://example.com --retries two --retries 5
fetch: error: invalid integer value "two" for flag --retries
```

A `name` tag replaces the derived name. In the derived name, an upper-case letter starts a new word when the letter before it or the letter after it is lower case, so an acronym followed by a lower-case letter, such as a plural `s`, splits before its last letter ([Derived flag names](/reference/struct-tags/#derived-flag-names) shows the environment variable and config key that follow the flag name). Here `Fetch` also has a field `SourceURLs conga.OptionalFlag[[]string]` with `help:"Mirror addresses"`:

```sh {12}
$ fetch --help
Usage:
  fetch [flags] <url>

Arguments:
  <url>  Address to download

Flags:
      --output="-"               File to write
      --retries=3                Attempts before giving up
      --timeout=30s              Time limit per attempt
      --source-ur-ls=STRING,...  Mirror addresses
      --help                     Show help
      --version                  Show version
```

With `name:"source-urls"` added to the field's tags, help lists the flag under its new name:

```text no-copy
      --source-urls=STRING,...  Mirror addresses
```

For types CONGA doesn't parse, see [How to add custom flag types](/how-to/add-custom-flag-types/).

## Add a short name and aliases

A `short` tag adds a one-letter form, and an `aliases` tag adds more long names, separated by commas:

```go title="main.go" {3-4}
type Fetch struct {
	URL     conga.RequiredArg[string]         `help:"Address to download"`
	Output  conga.OptionalFlag[string]        `default:"-" help:"File to write" short:"o"`
	Retries conga.OptionalFlag[int]           `aliases:"tries" default:"3" help:"Attempts before giving up"`
	Timeout conga.OptionalFlag[time.Duration] `default:"30s" help:"Time limit per attempt"`
}
```

```sh
$ fetch https://example.com -o page.html --tries 5
fetching https://example.com to page.html: 5 tries, 30s each
```

Help shows the short form beside the long one, and lists only the main name of an aliased flag:

```text no-copy
Flags:
  -o, --output="-"   File to write
      --retries=3    Attempts before giving up
```

Every short name and alias must be unique in the command and its ancestors. A clash fails schema build at startup, exit 1. Here `Timeout` also has `short:"o"`:

```text no-copy error={1} wrap
fetch: error: struct Fetch field Timeout: duplicate short flag -o
  note: already declared by field Output
```

## Let users turn off a default-on flag

A `negatable` tag on a `bool` flag adds a `--no-` form. Give it `default:"true"` for a behavior that is on unless the user turns it off:

```go title="main.go" ins={6,11}
type Fetch struct {
	URL       conga.RequiredArg[string]         `help:"Address to download"`
	Output    conga.OptionalFlag[string]        `default:"-" help:"File to write" short:"o"`
	Retries   conga.OptionalFlag[int]           `aliases:"tries" default:"3" help:"Attempts before giving up"`
	Timeout   conga.OptionalFlag[time.Duration] `default:"30s" help:"Time limit per attempt"`
	Redirects conga.OptionalFlag[bool]          `default:"true" help:"Follow redirects" negatable:"true"`
}

func (f *Fetch) Run(ctx context.Context, session *conga.Session) error {
	// ...
	fmt.Fprintf(session.Stdout(), "follow redirects: %t\n", f.Redirects.Get())
	// ...
}
```

```text no-copy
      --[no-]redirects  Follow redirects [default: true]
```

```sh
$ fetch https://example.com --no-redirects
fetching https://example.com to -: 3 tries, 30s each
follow redirects: false
```

When both forms appear, the last one wins, so a user can override a wrapper script that passes `--no-redirects`:

```sh
$ fetch https://example.com --no-redirects --redirects
fetching https://example.com to -: 3 tries, 30s each
follow redirects: true
```

`--redirects=false` also works. Without the `negatable` tag, `--no-redirects` is an unknown flag. `negatable` on a non-`bool` flag fails schema build at startup, and so does a value other than `true` or `false`, such as `negatable:"yes"`.

A negatable flag reserves its `no-` form. `no-<name>` and the `no-` form of each alias cannot also be declared as a flag name or alias on the same command or a descendant, so `--no-redirects` belongs to `Redirects` alone. A negatable flag on a descendant also cannot reuse a literal `no-…` spelling declared on an ancestor. To keep an explicit flag or alias spelled `no-redirects`, set `negatable:"false"`. The flag then has no `--no-` form and reserves nothing.

## Count how often a flag is repeated

`conga.Counter` is a flag container whose value is the number of times the user gives the flag. Short forms cluster, so `-vvv` counts three:

```go title="main.go" ins={7,12}
type Fetch struct {
	URL       conga.RequiredArg[string]         `help:"Address to download"`
	Output    conga.OptionalFlag[string]        `default:"-" help:"File to write" short:"o"`
	Retries   conga.OptionalFlag[int]           `aliases:"tries" default:"3" help:"Attempts before giving up"`
	Timeout   conga.OptionalFlag[time.Duration] `default:"30s" help:"Time limit per attempt"`
	Redirects conga.OptionalFlag[bool]          `default:"true" help:"Follow redirects" negatable:"true"`
	Verbose   conga.Counter                     `help:"Print more detail; repeat for more" short:"v"`
}

func (f *Fetch) Run(ctx context.Context, session *conga.Session) error {
	// ...
	fmt.Fprintf(session.Stdout(), "verbosity: %d\n", f.Verbose.Get())
	// ...
}
```

```sh hidden={3}
$ fetch https://example.com -vvv
fetching https://example.com to -: 3 tries, 30s each
follow redirects: true
verbosity: 3
```

A cluster can end in a short flag that takes a value, as in `-vvvo page.html`. A counter counts occurrences and takes no value of its own, so `--verbose=2`, `-v=2`, and `-vv=2` are usage errors:

```sh error={2} wrap
$ fetch https://example.com --verbose=2
fetch: error: flag --verbose does not take a value

Usage:
  fetch [flags] <url>

Run 'fetch --help' for more information.
```

An environment variable or config file can still set the count, as a whole number of 0 or more. Here the builder also calls `EnvPrefix("FETCH")`:

```sh hidden={2-3}
$ FETCH_VERBOSE=2 fetch https://example.com
fetching https://example.com to -: 3 tries, 30s each
follow redirects: true
verbosity: 2
```

A count from the environment or a config file must be an unsigned whole number. A negative or signed value exits 1, because the value did not come from the command line. A counter starts at 0 and rejects `default` and `enum` tags at startup. Use `OptionalFlag[int]` when you need a different starting value, a level the user sets directly on the command line, or a negative value, and `OptionalFlag` for a fixed set of values.

## Accept a list of values

A flag with a slice type, such as `[]int`, collects every value the user gives. The user can repeat the flag, or separate values with commas:

```go title="main.go" ins={8-9,14-15}
type Fetch struct {
	URL       conga.RequiredArg[string]         `help:"Address to download"`
	Output    conga.OptionalFlag[string]        `default:"-" help:"File to write" short:"o"`
	Retries   conga.OptionalFlag[int]           `aliases:"tries" default:"3" help:"Attempts before giving up"`
	Timeout   conga.OptionalFlag[time.Duration] `default:"30s" help:"Time limit per attempt"`
	Redirects conga.OptionalFlag[bool]          `default:"true" help:"Follow redirects" negatable:"true"`
	Verbose   conga.Counter                     `help:"Print more detail; repeat for more" short:"v"`
	RetryOn   conga.OptionalFlag[[]int]         `help:"Status codes to retry"`
	Header    conga.OptionalFlag[[]string]      `help:"Request header" sep:"none" short:"H"`
}

func (f *Fetch) Run(ctx context.Context, session *conga.Session) error {
	// ...
	fmt.Fprintf(session.Stdout(), "retry on: %v\n", f.RetryOn.Get())
	fmt.Fprintf(session.Stdout(), "headers: %q\n", f.Header.Get())
	// ...
}
```

A header value can contain commas, so `--header` has `sep:"none"`, which takes each value whole. `sep` can also name another separator, such as `sep:";"`:

```sh hidden={3-4}
$ fetch https://example.com --retry-on 502,503 --retry-on 504 -H 'Accept: text/html, application/json' -H 'X-Trace: 1'
fetching https://example.com to -: 3 tries, 30s each
follow redirects: true
verbosity: 0
retry on: [502 503 504]
headers: ["Accept: text/html, application/json" "X-Trace: 1"]
```

CONGA converts each value to the slice's element type, so `--retry-on 50x` fails with `invalid integer value "50x" for flag --retry-on`, exit 2. An empty value or an empty item fails before conversion: `--retry-on=` gives `empty value for flag --retry-on` and `--retry-on 500,` gives `empty item in "500," for flag --retry-on`, exit 2. A `[]string` flag without `sep:"none"` fails the same way (`--header ""` with `sep:"none"` also fails `empty value for flag --header`, while `--header=a,` keeps `"a,"` because splitting is off).

A list from the command line replaces a list from the environment or a config file. Here the builder also calls `EnvPrefix("FETCH")`:

```sh hidden={3-4,6}
$ FETCH_RETRY_ON=502,503 fetch https://example.com --retry-on 504
fetching https://example.com to -: 3 tries, 30s each
follow redirects: true
verbosity: 0
retry on: [504]
headers: []
```

## Accept key=value pairs

A flag with the type `map[string]string` collects `key=value` pairs, repeated or separated by commas:

```go title="main.go" ins={10,15}
type Fetch struct {
	URL       conga.RequiredArg[string]             `help:"Address to download"`
	Output    conga.OptionalFlag[string]            `default:"-" help:"File to write" short:"o"`
	Retries   conga.OptionalFlag[int]               `aliases:"tries" default:"3" help:"Attempts before giving up"`
	Timeout   conga.OptionalFlag[time.Duration]     `default:"30s" help:"Time limit per attempt"`
	Redirects conga.OptionalFlag[bool]              `default:"true" help:"Follow redirects" negatable:"true"`
	Verbose   conga.Counter                         `help:"Print more detail; repeat for more" short:"v"`
	RetryOn   conga.OptionalFlag[[]int]             `help:"Status codes to retry"`
	Header    conga.OptionalFlag[[]string]          `help:"Request header" sep:"none" short:"H"`
	Form      conga.OptionalFlag[map[string]string] `help:"Form field" short:"F"`
}

func (f *Fetch) Run(ctx context.Context, session *conga.Session) error {
	// ...
	fmt.Fprintf(session.Stdout(), "form: %v\n", f.Form.Get())
	// ...
}
```

```sh hidden={3-6}
$ fetch https://example.com -F name=ada -F lang=go
fetching https://example.com to -: 3 tries, 30s each
follow redirects: true
verbosity: 0
retry on: []
headers: []
form: map[lang:go name:ada]
```

The value runs to the end of the word, so `-F q=a=b` sets `q` to `a=b`. A repeated key keeps its last value.

Unlike a list, a map from the command line merges with one from the environment or a config file key by key, and the command line wins for keys in both. With `EnvPrefix("FETCH")` again:

```sh hidden={3-6}
$ FETCH_FORM=name=ada,lang=go fetch https://example.com -F lang=rust
fetching https://example.com to -: 3 tries, 30s each
follow redirects: true
verbosity: 0
retry on: []
headers: []
form: map[lang:rust name:ada]
```

Map values decode like single flag values, so a `map[string]int` or a `map[string]time.Duration` flag works the same way. For a map of your own type, see [Use a custom type in a map flag](/how-to/add-custom-flag-types/#use-a-custom-type-in-a-map-flag).

## Share flags between commands

A struct embedded by value adds its flags to the command that embeds it, so several commands can share one set. The fields behave as if declared on the command itself. They keep the flag names, environment variables, and config keys they would have there, and help lists them where the embedded struct sits. This example is a separate `cloud` app whose two [subcommands](/how-to/declare-subcommands/) both embed `CloudFlags`:

```go title="main.go" hidden={1-8}
package main

import (
	"context"
	"fmt"

	"github.com/conga-sh/conga"
)

type CloudFlags struct {
	Region  conga.RequiredFlag[string] `help:"Region to act in" short:"r"`
	Profile conga.OptionalFlag[string] `default:"default" help:"Credentials profile"`
}

type DeployCmd struct {
	CloudFlags
	DryRun conga.OptionalFlag[bool] `help:"Print the plan only"`
}

func (d *DeployCmd) Run(ctx context.Context, session *conga.Session) error {
	fmt.Fprintf(session.Stdout(), "deploying to %s as %s (dry run: %t)\n", d.Region.Get(), d.Profile.Get(), d.DryRun.Get())

	return nil
}

type DestroyCmd struct {
	CloudFlags
}

func (d *DestroyCmd) Run(ctx context.Context, session *conga.Session) error {
	fmt.Fprintf(session.Stdout(), "destroying %s as %s\n", d.Region.Get(), d.Profile.Get())

	return nil
}

type Cloud struct {
	Deploy  conga.Command[DeployCmd]  `summary:"Deploy the stack"`
	Destroy conga.Command[DestroyCmd] `summary:"Destroy the stack"`
}

func main() {
	app := conga.New[Cloud]().Name("cloud").EnvPrefix("CLOUD")

	if err := app.Run(); err != nil {
		app.Exit(err)
	}
}
```

Each command reads `d.Region.Get()` directly, and each lists the shared flags in its help:

```sh
$ cloud deploy --help
Deploy the stack

Usage:
  cloud deploy --region=STRING [flags]

Flags:
  -r, --region=STRING      Region to act in [env: CLOUD_REGION]
      --profile="default"  Credentials profile [env: CLOUD_PROFILE]
      --dry-run            Print the plan only [env: CLOUD_DRY_RUN]
      --help               Show help
```

```sh
$ cloud destroy -r eu --profile ci
destroying eu as ci
```

```sh error={2}
$ cloud deploy
cloud: error: flag --region is required

Usage:
  cloud deploy --region=STRING [flags]

Run 'cloud deploy --help' for more information.
```

:::note
Embed a struct with flags in a command or in its subcommands, and only in one of the two. With `CloudFlags` also embedded in `Cloud`, the app fails at startup:

```sh error={2}
$ cloud deploy
cloud: error: struct DeployCmd field CloudFlags.Region: duplicate flag --region
  note: already declared by struct Cloud field CloudFlags.Region on an ancestor command
```

To offer the flags on every command, embed the struct in the root alone and read it in a subcommand through `session.Root[Cloud]()`.
:::

:::caution
Go promotes a [lifecycle hook](/how-to/use-lifecycle-hooks/) from an embedded struct only when the command doesn't declare it and no other embedded struct declares it at the same or a shallower depth. Otherwise, the command's own hook must call each embedded one:

```go
func (d *DeployCmd) Validate(ctx context.Context, session *conga.Session) error {
	if err := d.CloudFlags.Validate(ctx, session); err != nil {
		return err
	}

	// DeployCmd's own checks

	return nil
}
```

Without that call, `CloudFlags.Validate` never runs. Two embedded structs that each define `Validate`, on a command with none of its own, run neither, and nothing reports it.

Give a built-in command in a shared struct a field name, as in `Version conga.VersionCommand`. Go promotes the `Run` method of an embedded `conga.VersionCommand` to a command that has no `Run` of its own, so with the shared struct embedded in `Cloud`, a bare `cloud` prints the version. With the field name, a bare `cloud` reports `command "cloud" requires a subcommand`.
:::

## Know what users see

| What happens | When | Result |
|---|---|---|
| The user gives a value of the wrong type | Run | `invalid duration "30" for flag --timeout`, with a `note: accepted units: ns, us (or µs), ms, s, m, h` line, exit 2 |
| The user gives an integer the field's type cannot hold (see [Values outside the field's type](/reference/struct-tags/#values-outside-the-fields-type)) | Run | `value 300 is out of range [-128..127] for flag --level` for an `int8`, or the `range` or `enum` violation when the flag has one of those tags, exit 2 |
| The user gives a duration beyond the `time.Duration` range | Run | `value "9999999999h" is out of range for flag --timeout`, with a `note: max 2562047h47m16.854775807s` line, exit 2 |
| The user repeats a flag and an earlier value has the wrong type | Run | `invalid integer value "two" for flag --retries`, exit 2 |
| The user gives an integer with a leading zero (see [Integer syntax](/reference/struct-tags/#integer-syntax)) | Run | `invalid integer value "05" for flag --retries`, with a `note: a leading zero is only valid as part of a base prefix (0b, 0o, 0x)` line, exit 2 |
| An environment variable holds a value of the wrong type | Run | `invalid boolean value "no" for flag --redirects`, with `from: environment variable FETCH_REDIRECTS` and `note: expected true or false (or 1 or 0)` lines, exit 1 |
| The user misspells a flag | Run | `unknown flag "--redirect"`, with a `hint: did you mean "--redirects"?` line, then usage, exit 2 |
| The user gives `--no-` to a flag without `negatable` | Run | `unknown flag "--no-verbose"`, then usage, exit 2 |
| The user gives a counter a value | Run | `flag --verbose does not take a value`, then usage, exit 2 |
| The user gives a value starting with `-` after a space (`-o -x`) | Run | `flag -o STRING requires a value`, with `note: "-x" starts with "-", so it was parsed as a flag` and `hint: write --output=-x to pass it as a value` lines, then usage, exit 2 |
| An environment variable gives a counter a negative or signed value | Run | `invalid unsigned integer value "-1" for flag --verbose`, with a `from: environment variable FETCH_VERBOSE` line, exit 1 |
| An environment variable gives a counter a count beyond an `int` | Run | `value 99999999999999999999 is out of range [0..9223372036854775807] for flag --verbose`, with a `from: environment variable FETCH_VERBOSE` line, exit 1 |
| The user gives an empty value or an empty item for a list or map flag (`--retry-on=`, `--retry-on 500,`, `--form name=ada,`) | Run | `empty value for flag --retry-on` or `empty item in "500," for flag --retry-on`, exit 2 |
| The user gives a map entry without `=` | Run | `invalid key-value pair "name" for flag --form`, with a `note: expected KEY=VALUE` line, exit 2 |
| A map flag's value type has no parser | Startup | `struct Fetch field Form: unsupported map value type net.IPNet`, with a `hint: register a parser with app.RegisterType` line, exit 1 |
| Two flags share a short name or alias | Startup | `struct Fetch field Timeout: duplicate short flag -o`, with a `note: already declared by field Output` line, exit 1 |
| `negatable` is on a flag that isn't `bool` | Startup | `struct Fetch field Timeout: tag "negatable" is only valid on boolean flags, got time.Duration`, exit 1 |
| A flag `name` starts with `-` or contains whitespace, a control character or `=` | Startup | `struct Fetch field Timeout: invalid flag name "foo bar"`, with a `note: a flag name cannot start with "-", contain whitespace, a control character or "="` line, exit 1 |
| A flag alias starts with `-` or contains whitespace, a control character or `=` | Startup | `struct Fetch field Retries: invalid flag alias "-x"`, with a `note: a flag alias cannot start with "-", contain whitespace, a control character or "="` line, exit 1 |
| A `short` value is not exactly one character other than `-`, `=`, whitespace or a control character (including a present-but-empty `short:""`) | Startup | `struct Fetch field Output: invalid short flag "ab"`, with a `note: a short flag is one character other than "-", "=", whitespace or a control character` line, exit 1. A present-but-empty `short:""` gives `invalid short flag ""` with the same note |
| A literal `no-` flag or alias collides with a negatable flag's reservation | Startup | `struct Fetch field NoRedirects: duplicate flag --no-redirects`, with a `note: already declared by field Redirects as the negation of --redirects` line, exit 1. Set `negatable:"false"` to keep the explicit `no-` spelling |
| A `Counter` has a `default` tag | Startup | `struct Fetch field Verbose: tag "default" is not supported on counter flags`, with `note: …` and `hint: …` lines, exit 1 |
| A `Counter` has an `enum` tag | Startup | `struct Fetch field Verbose: tag "enum" is not supported on counter flags`, with `note: counters count command-line occurrences starting at 0` and `hint: use OptionalFlag[T] for a fixed set of values` lines, exit 1 |

## Where to go next

- [Flags](/reference/struct-tags/#flags-optionalflagt-requiredflagt-counter): every flag tag and rule.
- [How to validate input](/how-to/validate-input/): require flags, bound values, and reject conflicting flags.
- [How to bind environment variables](/how-to/bind-environment-variables/): set flags from the environment.
- [How to customize help screens](/how-to/customize-help-screens/): group flags into sections and hide flags from help.
