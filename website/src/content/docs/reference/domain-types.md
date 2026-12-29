---
title: Domain types
description: Built-in and topical domain types that coerce, validate, and complete themselves.
---

Types in the root `conga` package and the topical `network` and `system` packages implement `Predictable` interfaces, which carry their own completion behavior alongside coercion and validation. Using them makes flags and arguments complete automatically in all six shells. To author custom flag types, see [How to add custom flag types](/how-to/add-custom-flag-types/).

## Filesystem types

| Type | Coercion / validation | Completes as |
|------|----------------------|--------------|
| `conga.File` | Expands `~` and environment variables; rejects an empty path; capability tags constrain the path | File paths (or per capability tags) |
| `conga.Dir` | Expands `~` and environment variables; rejects an empty path; `existing` requires a directory | Directories |

`File` accepts the capability tags `existing`, `stdin`, `stdout`, `executable`, `symlink`, and `glob`. The [struct tag reference](/reference/struct-tags/#domain-type-tags) defines each tag, its mutual exclusions, and the schema-build rules.

```go
type Convert struct {
	Input  conga.OptionalFlag[conga.File] `existing:"true" stdin:"true"`
	Output conga.OptionalFlag[conga.File] `stdout:"true"`
	Tool   conga.OptionalFlag[conga.File] `executable:"true"`
	Recipe conga.OptionalFlag[conga.File] `glob:"*.yaml,Makefile"`
}
```

All filesystem capability checks run during the validation phase on the final resolved value, after the configuration cascade. A failed check is a `*conga.UsageError` for a command-line value and an ordinary error (exit 1) for a value from the environment, a config file, or a `default` tag. `File` with `executable:"true"` also resolves a bare name on `$PATH` while converting the text, and turns any other path, including `./tool`, into an absolute path against the working directory. The `$PATH` lookup is conversion-time, so a miss is a `*conga.UsageError` for a command-line value and an ordinary error for a value from another source. `File`, `Dir`, and `FileContent` reject a path that is empty or expands to blank text (`--out-dir=`, `--out-dir '$UNSET'`) while converting it, before any capability tag applies, with `empty path for flag --out-dir`. That is a `*conga.UsageError` for a command-line value and an ordinary error for a value from another source. The `-` stdio form is unaffected. [Errors and exit codes](/reference/errors/#which-failures-are-usage-errors) states the rule.

## Content and I/O types

| Type | Behavior |
|------|-----------|
| `conga.FileContent` | Reads the file into memory during parsing; accepts `-` for stdin with `stdin:"true"`; rejects an empty path; 16 MiB limit; a scalar flag can be given only once on the command line, and the type is rejected on `bootstrap` fields |
| `conga.Bytes` | Copies text as written into `[]byte`, accepts empty text on optional flags, and omits default help text |
| `conga.ByteSize` | Parses `"10MiB"`, `"1.5GB"`, `"500KiB"`, and exact bytes; `Bytes()` returns `int64`; strict case-sensitive units. See [Byte size parsing](#byte-size-parsing) and [Byte size rendering](#byte-size-rendering) |

A field, slice element, or map value whose type is a plain `[]byte` (or a named `[]byte` without `encoding.TextUnmarshaler`) fails schema build because Go cannot distinguish text from a list of `uint8` numbers. Use `conga.Bytes` for raw text, `encoded.Hex` or `encoded.Base64` for encoded bytes, `conga.FileContent` for file contents, or a named element type (`type Octet uint8`) for a list of numbers.

```go
type Upload struct {
	Payload conga.FileContent
	Token   conga.Bytes
	Budget  conga.ByteSize `default:"10MiB"`
}

func (u *Upload) Run(ctx context.Context, session *conga.Session) error {
	limit := u.Budget.Bytes() // 10485760
	...
}
```

### Encoded byte types (`encoded`)

The `encoded` package provides `encoded.Hex` and `encoded.Base64` (`type Hex []byte` and `type Base64 []byte`). Keeping them in a separate package links `encoding/hex` and `encoding/base64` only into programs that import `encoded`.

- `encoded.Hex` decodes lower-case and upper-case hexadecimal digits with an optional single `0x` or `0X` prefix. Bare `"0x"` and `"0X"` fail, empty input decodes to empty bytes, and `String` and `MarshalText` write lower-case hex without `0x`.
- `encoded.Base64` strips `\r` and `\n` characters first, then picks the URL-safe alphabet when `-` or `_` appears (otherwise standard) and padded decoding when the stripped text ends in `=` (otherwise raw). It accepts non-canonical trailing bits leniently, rejects mixed standard and URL-safe alphabet characters, and writes standard padded Base64 in `String` and `MarshalText`.

Both types leave the receiver unchanged when decoding fails. When the standard library decoder fails, the returned error's `Note()` carries its detail and `Unwrap()` returns its error (bare `"0x"` and `"0X"` fail with no note or wrapped cause).

### Byte size parsing

`ByteSize` input trims surrounding whitespace, is strict and case-sensitive, and rejects empty or whitespace-only values with `empty byte size` (`empty byte size for flag --<name>` on a flag). It accepts exact byte counts, SI metric units ending in `B`, and IEC binary units:

| Form | Examples | Meaning |
|------|----------|---------|
| Exact bytes | `1024`, `0x400`, `500B` | Byte counts |
| Decimal | `kB`, `MB`, `GB`, `TB`, `PB`, `EB` | Powers of 1000 |
| Binary | `KiB`, `MiB`, `GiB`, `TiB`, `PiB`, `EiB` | Powers of 1024 |

Bare byte counts parse with CONGA's shared unsigned [integer syntax](/reference/struct-tags/#integer-syntax). They accept `0x`, `0o`, and `0b` prefixes (`0x400` is 1024 bytes) and reject leading-zero decimal literals such as `0755` with `invalid byte size "0755"` and `note: a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`. Values with a unit are decimal quantities. They reject a leading zero in the whole-number part (`010MB` fails with `note: a leading zero is not allowed`, while `0B` and `0.5GiB` stay valid) and reject base prefixes (`0x10MB` fails with `note: a base prefix (0b, 0o, 0x) is only valid for a byte count without a unit`).

The numeric prefix for a value with a unit is digits with an optional fraction whose contribution resolves exactly to bytes (`1.5GB`, `0.5GiB`), and a sub-byte remainder such as `0.1GiB` is rejected. Naked unit suffixes without `B` (`10G`, `512Mi`) and lowercase casings (`mb`, `kib`) are rejected to prevent ambiguity. `kB` is always 1000 bytes and `KiB` is always 1024. `KB` is rejected as ambiguous because it denotes 1000 bytes in SI usage and 1024 bytes in legacy usage. An unknown unit error lists the units the field accepts. Text input must be non-negative, and the largest size is 9223372036854775807 bytes (one byte under `8EiB`). A larger size, such as `10000PB`, fails with `byte size "10000PB" is out of range` and a `note: max 9223372036854775807B (under 8EiB)` line. A field with `units:"decimal"` shows `note: max 9223372036854775807B (~9.22EB)` instead. A `range` bound beyond the limit fails schema build the same way, as `byte size max bound "99999999PB" is out of range` with the note. The error unwraps to `strconv.ErrRange`.

### Byte size rendering

A value renders in its display family. A `display` tag of `binary` or `decimal` forces that family, and `input`, the default, uses the family of the unit the value was decoded from. Rendering picks the largest unit of that family that divides the byte count exactly, or exact bytes when no unit divides it:

| Input | `display` tag | Output |
|-------|---------------|--------|
| `1.5GB` | `input` (default) | `1500MB` |
| `0.5GiB` | `input` | `512MiB` |
| `1024` | `input` | `1024B` |
| `1.000000001GB` | `input` | `1000000001B` |
| `1.5GB` | `binary` | `1500000000B` |
| `1024kB` | `binary` | `1000KiB` |
| `1000KiB` | `decimal` | `1024kB` |
| `1073741824` | `binary` | `1GiB` |
| zero value | any | `0B` |

### Byte size tags

Two struct tags tune acceptance and display:

| Tag | Values | Effect |
|-----|--------|--------|
| `units` | `binary`, `decimal`, `both` (default) | Restricts the accepted unit families; a parsed unit outside the allowed family is a coercion error. Exact byte counts (`B` suffix or bare) are family-neutral and accepted by both. |
| `display` | `binary`, `decimal`, `input` (default) | Forces the render family; `input` echoes the entered unit family. |

An unrecognized tag value fails at schema build, and range bounds parse under the same tags (see [Bounds syntax](/reference/struct-tags/#bounds-syntax)).

```go
type Cache struct {
	Memory conga.ByteSize `units:"binary"`
}
```

### Byte size comparison

Compare `ByteSize` values with `Equal`, order with `Compare`, and retrieve raw magnitudes with `Bytes()`. The type is non-comparable via Go's `==` operator to preserve unit-family independence. An [`enum` check](/reference/struct-tags/#enum-values) compares `ByteSize` values through `Canonical()`, which returns the exact byte count, such as `1000000B`.

### File streaming

`File` streams through `Reader()` and `Writer()`, which return `io.ReadCloser` and `io.WriteCloser`. When the value is `-`, `Reader()` wraps the app's standard input and `Writer()` its standard output (the streams set with `App.Stdin` and `App.Stdout`, which default to `os.Stdin` and `os.Stdout`). A `File` that no app bound uses `os.Stdin` and `os.Stdout`. The wrappers absorb `Close()`, so callers can always `defer Close()`. `./-`, or a variable that expands to `-`, names a file called `-`. `Stat()` exposes the file metadata, and `IsStdio()` reports the `-` case so commands can skip filesystem-only side effects (backups, atomic renames) and route diagnostics away from a stdout payload stream. Standard input can be read once per run. At most one value may be `-` for a `File` or `FileContent` field with `stdin`, counting every flag, positional argument, slice item, map entry, and source. A map entry that a higher source replaces doesn't count. A second such value fails with `stdin can only be read once` instead of reading empty input. The note names the flag or argument that holds each value, or the environment variable when the value came from the environment (`--input and --header both use "-"`, or `--v uses "-" twice` when both values share one name). Two command-line values are a usage error (exit 2). A conflict involving an environment, configuration, or default value exits 1. Any number of `stdout` values may be `-`. Reading beyond these helpers is the caller's responsibility (`io.ReadAll(f.Reader())`), and `FileContent` is the bounded whole-file shortcut.

```go
func (c *Convert) Run(ctx context.Context, session *conga.Session) error {
	writer, err := c.Output.Get().Writer()
	if err != nil {
		return err
	}
	defer writer.Close()

	reader, err := c.Input.Get().Reader()
	if err != nil {
		return err
	}
	defer reader.Close()

	_, err = io.Copy(writer, reader)

	return err
}
```

## Topical domain packages

The domain packages (`network`, `system`, `timezone`, `uri`) bundle value types, autocompletion predictors, and standard library bindings. Declaring a field with a domain type such as `network.Host` or `system.User` enables automatic coercion and autocompletion. When a field uses standard library types (`*net.Interface`, `*time.Location`), register the corresponding binding with `app.Use(...)`.

| Package | Domain types | Standard library binding |
|---------|--------------|--------------------------|
| `network` | `Host`, `Port`, `HTTPMethod`, `HTTPStatus`, `MIMEType`, `NetInterface` | `network.RegisterInterface` (alias `network.RegisterNetInterface`) for `*net.Interface` |
| `system` | `User`, `Group`, `Signal`, `PID`, `Process`, `EnvVar`, `Locale` | `system.RegisterUser` (`*user.User`), `system.RegisterGroup` (`*user.Group`), `system.RegisterSignal` (`syscall.Signal`) |
| `timezone` | – | `timezone.RegisterLocation` (`*time.Location`) |
| `uri` | – | `uri.RegisterURL` (`*url.URL`, `url.URL`) |

The `network`, `system`, and `timezone` packages also export their predictors as standalone constructors, `network.Hosts()`, `network.NetInterfaces()`, `network.Ports()`, `network.HTTPMethods()`, `network.HTTPStatusCodes()`, `network.MIMETypes()`, `system.Signals()`, `system.Users()`, `system.Groups()`, `system.ProcessIDs()` (alias `system.PIDs()`), `system.ProcessNames()` (alias `system.Processes()`), `system.Locales()`, `system.EnvVars()`, and `timezone.Timezones()`.

On Windows the `timezone` package embeds Go's copy of the time zone database. In a Linux container with no zone files, zones other than `UTC` and `Local` load only if the program [embeds the database itself](/how-to/use-domain-packages/#bind-standard-library-types).

Domain types in `network` and `system` implement `encoding.TextMarshaler` with value receivers, supporting canonical text formatting and serialization.

```go
type Deploy struct {
	Host   conga.OptionalFlag[network.Host]       `help:"Target host"`
	Port   conga.OptionalFlag[network.Port]       `help:"Target port"`
	User   conga.OptionalFlag[system.User]        `help:"Run as user"`
	Method conga.OptionalFlag[network.HTTPMethod] `help:"HTTP method"`
}

type Legacy struct {
	Iface conga.OptionalFlag[*net.Interface] `help:"Network interface"`
	Zone  conga.OptionalFlag[*time.Location] `help:"Server timezone"`
}

app := conga.New[Legacy]().
	Use(network.RegisterInterface, timezone.RegisterLocation)
```

A domain-type coercion failure is a `*conga.UsageError` when the value came from the command line and an ordinary error (exit 1) when it came from the environment, a config file, or a `default` tag. The message reports the flag name, the failure reason, and the value's source.

Every domain type in `network` and `system`, as well as every standard library binding (`network.RegisterInterface` / `network.RegisterNetInterface` for `*net.Interface`, `system.RegisterUser` for `*user.User`, `system.RegisterGroup` for `*user.Group`, `system.RegisterSignal` for `syscall.Signal`, `timezone.RegisterLocation` for `*time.Location`, and `uri.RegisterURL` for `*url.URL` / `url.URL`), trims surrounding whitespace and rejects empty or whitespace-only input with `invalid <noun> ""` (`invalid port ""`, `invalid HTTP status ""`, `invalid HTTP method ""`, `invalid MIME type ""`, `invalid host ""`, `invalid network interface ""`, `invalid PID ""`, `invalid signal ""`, `invalid user ""`, `invalid group ""`, `invalid locale ""`, `invalid process ""`, `invalid environment variable name ""`, `invalid time zone ""`, `invalid URL ""`). Empty slice elements fail before the element is parsed, as `empty item in "80,,81" for flag --ports` for `--ports=80,,81` (the same for `PORTS="80,"`, quoting that value) and `empty value for flag --ports` for `--ports=`. Empty positional arguments fail as `empty value for argument <ports>`. An empty map value (`--hosts a=`) also fails. Use an optional plain `string` field (`conga.OptionalFlag[string]` or `conga.OptionalArg[string]`) when `""` must remain valid.

`network.Port`, `network.HTTPStatus`, `system.PID`, and signal numbers (`system.Signal` and `syscall.Signal` via `system.RegisterSignal`) parse integers with the shared [integer syntax](/reference/struct-tags/#integer-syntax), accepting `0x`, `0o`, and `0b` prefixes and rejecting leading-zero decimals such as `08080` with the leading-zero note. For `network.RegisterInterface` / `RegisterNetInterface`, `system.RegisterUser`, `system.RegisterGroup`, and `timezone.RegisterLocation`, failed lookups name the trimmed value (such as `unknown user "bob"`, `unknown group "x"`, `unknown network interface "eth9"`, `unknown time zone "Mars/Base"`) while keeping the standard library error as the cause (`Unwrap`). A user or group lookup that fails for a reason other than an unknown name reports `cannot look up user "..."` (or `cannot look up group "..."`) with the system's reason as the note.

`system.Signal` and `syscall.Signal` numbers must be in the platform signal range (1-64 on Linux). A number that parses but falls outside the range fails as `invalid signal "..."` with a `note: must be between 1 and 64` line. `system.Locale` accepts `C` or `POSIX` (case-sensitive, each optionally followed by `[.codeset][@modifier]` and never by a territory) or `language[_territory][.codeset][@modifier]`, where `language` is 2-3 ASCII letters, `territory` is 2 ASCII letters or 3 digits, and `codeset` and `modifier` are one or more ASCII letters, digits, `-`, or `_`. Anything else fails as `invalid locale "..."`.

`uri.RegisterURL` accepts a URL with any scheme, such as `https:`, `file:` or `mailto:`. A value that `url.Parse` rejects fails as `invalid URL "..."`. A value with no scheme, such as `example.com`, fails the same way, with a `note: missing scheme, e.g. https://` line.

Methods that query host state (`network.Host.LookupIP`, `network.NetInterface.Interface`, `system.User.Lookup`, `system.Group.Lookup`) return a descriptive error naming the failed lookup for blank input, or the wrapped OS/network error otherwise.

## Default help text

An explicit `help:"..."` tag replaces the type-derived description. Without one, these types describe themselves in the help screen:

| Field type | Declared tags | Default help |
|------------|---------------|--------------|
| `conga.File` | – | `Path to a file` |
| `conga.File` | `existing:"true"` | `Path to an existing file` |
| `conga.File` | `stdin:"true"` | `Path to a file or '-' for stdin` |
| `conga.File` | `stdout:"true"` | `Path to a file or '-' for stdout` |
| `conga.File` | `executable:"true"` | `Path to an executable` |
| `conga.File` | `symlink:"true"` | `Path to a symbolic link` |
| `conga.File` | `glob:"<patterns>"` | `Path to a file matching '<patterns>'` |
| `conga.Dir` | – | `Path to a directory` |
| `conga.Dir` | `existing:"true"` | `Path to an existing directory` |
| `conga.FileContent` | – | `Path to a file` |
| `conga.FileContent` | `stdin:"true"` | `Path to a file or '-' for stdin` |
| `encoded.Hex` | – | `Hex-encoded bytes (e.g. deadbeef, optional 0x prefix)` |
| `encoded.Base64` | – | `Base64-encoded bytes (standard or URL-safe)` |
| `conga.ByteSize` | – | `Byte size (e.g., 10MiB, 1.5GB, 500KiB)` |
| `conga.ByteSize` | `units:"binary"` | `Byte size in binary units (e.g., 10KiB, 512MiB)` |
| `conga.ByteSize` | `units:"decimal"` | `Byte size in decimal units (e.g., 10kB, 512MB)` |
| `network.Host` | – | `Host (hostname, domain, or IP address)` |
| `network.HTTPMethod` | – | `HTTP method (GET, POST, PUT, DELETE, ...)` |
| `network.HTTPStatus` | – | `HTTP status code (100-599, e.g. 200, 404)` |
| `network.MIMEType` | – | `MIME type (e.g. application/json)` |
| `network.NetInterface` | – | `Network interface (e.g. eth0, lo)` |
| `network.Port` | – | `Port (1-65535, or a service name like "http")` |
| `system.EnvVar` | – | `Environment variable name (e.g. PATH)` |
| `system.Group` | – | `System group name` |
| `system.Locale` | – | `Locale identifier (e.g. en_US.UTF-8)` |
| `system.PID` | – | `Process ID (a positive integer)` |
| `system.Process` | – | `Process executable name (e.g. postgres)` |
| `system.Signal` | – | `Signal name or number (e.g. SIGTERM, 9)` |
| `system.User` | – | `System username` |

`time.Duration` renders `Duration (e.g., 300ms, 2m45s, 1h)`. The container types delegate to their value type, so `OptionalFlag[conga.File]` and `RequiredArg[conga.Dir]` use the descriptions above. After the description, the engine appends `[default: ...]`, `[env: ...]`, constraint hints such as `[1..65535]` or `[items: 2..3]`, and `[enum: ...]` where the field declares them. Referencing the matching `{{...}}` variable in the field's `help` tag suppresses that automatic hint (see [Help variables](/reference/struct-tags/#help-variables)).

## Domain type interfaces

| Interface | Method | Purpose |
|-----------|--------|---------|
| `Predictable` | `Predict() predict.Predictor` | Parameterless self-completion candidates; consulted when completing a field of the type |
| `TagAwarePredictable` | `Predict(tags FieldTags) predict.Predictor` | Tag-tailored candidates; preferred when both forms are implemented |
| `HelpProvider` | `Help() string` | Parameterless default help description |
| `TagAwareHelpProvider` | `Help(tags FieldTags) string` | Tag-tailored default help; preferred when both forms are implemented |
| `TagSpecProvider` | `TagSpecs() []TagSpec` | Registers the custom field tags the type accepts |
| `ContextAwareTextUnmarshaler` | `UnmarshalTextWithContext(text []byte, decodeContext DecodeContext) error` | Decode-time access to the declared tags and configured streams |
| `SelfValidator` | `Validate(ctx context.Context) error` | Post-cascade validation of the resolved value |
| `Canonicalizer` | `Canonical() string` | Canonical text that [`enum` checks](/reference/struct-tags/#enum-values) compare |

Implement exactly one form of each tag-aware pair. Filesystem-derived types can additionally participate in shell-side filtering through `FileFilterable`, `DirFilterable`, and `PathFilterable`.

CONGA calls `Predict`, `Help`, `TagSpecs` and the filter methods on a zero value of the type. For a type that implements these interfaces, a field of type `*T` gets the same candidates, help and tags as a field of type `T`.

### Decoding order

CONGA decodes a scalar flag, argument, environment, or config value into type `U`, and each element of a slice and each key and value of a map, with the first of these that applies:

1. A `conga.TypeParser[U]` registered with `app.RegisterType`.
2. `UnmarshalTextWithContext` on `*U` (`ContextAwareTextUnmarshaler`).
3. `UnmarshalText` on `*U` (`encoding.TextUnmarshaler`).
4. Built-in parsing for `string`, `bool`, signed and unsigned integers, `time.Duration`, and floats. A `bool` accepts every spelling `strconv.ParseBool` does (`1`, `t`, `T`, `TRUE`, `true`, `True`, `0`, `f`, `F`, `FALSE`, `false`, `False`), and its error message names only `true`, `false`, `1` and `0`. A `time.Duration` accepts the units `ns`, `us` (or `µs`), `ms`, `s`, `m` and `h`, and several components such as `1h30m`. A value outside the `time.Duration` range, such as `9999999999h`, fails with `value "9999999999h" is out of range` and a `note: max 2562047h47m16.854775807s` line (`note: min -2562047h47m16.854775808s` when it starts with `-`). The error unwraps to `strconv.ErrRange`. An unknown or missing unit keeps `invalid duration` with the accepted-units note, even when the number also overflows.

Schema build rejects a flag or positional argument whose type, slice element type, or map key or value type none of these decode: `unsupported type <U>`, exit 1, naming the registration that fixes it. An error from steps 1 to 3 inherits the value's source. The flag name ends line 1 of its message, a `from:` line names the origin, and the error type follows the source. The error's own `Note()` and `Hint()`, if it has them, print as `note:` and `hint:` lines.

A slice or map type whose pointer implements one of the unmarshaler interfaces, such as `net.IP`, is one value, decoded whole by step 2 or 3. `app.RegisterType` panics for any slice or map type, because the binder decodes collections element by element and entry by entry.

### Custom tags

`TagSpecs()` returns one `conga.TagSpec` per tag the type accepts on its fields:

| Field | Type | Meaning |
|---|---|---|
| `Name` | `string` | The struct tag key |
| `Kind` | `conga.TagKind` | `conga.TagKindBool` (value must be `true` or `false`) or `conga.TagKindString` |
| `Validate` | `func(value string) error` | Optional check of a `TagKindString` value at schema build |
| `Excludes` | `[]string` | Tag keys that can't be declared on the same field as this one |

Schema build rejects a tag that no `TagSpec` of the field's type names, a `TagKindBool` tag with another value, a `Validate` error, and a tag declared together with one its `Excludes` lists. `app.AllowTags` exempts listed foreign keys.

`UnmarshalTextWithContext` receives a `conga.DecodeContext`:

| Field | Type | Meaning |
|---|---|---|
| `Tags` | `conga.FieldTags` | The owning field's declared custom tags; nil when it declares none |
| `Stdin` | `io.Reader` | The App's configured stdin (`App.Stdin`); nil means `os.Stdin` |
| `Stdout` | `io.Writer` | The App's configured stdout (`App.Stdout`); nil means `os.Stdout` |

When CONGA calls `UnmarshalTextWithContext` to read an `enum` value, `Stdin` is an empty reader and `Stdout` is nil.

`FieldTags.Has(key)` reports whether the field declares the tag, `Bool(key)` whether it is `"true"`, and `String(key)` its value, `""` when absent. The zero `DecodeContext` behaves like plain `UnmarshalText`.

```go
type ContextAwareTextUnmarshaler interface {
	UnmarshalTextWithContext(text []byte, decodeContext DecodeContext) error
}

type SelfValidator interface {
	Validate(ctx context.Context) error
}

type Canonicalizer interface {
	Canonical() string
}

type TagSpecProvider interface {
	TagSpecs() []TagSpec
}
```
