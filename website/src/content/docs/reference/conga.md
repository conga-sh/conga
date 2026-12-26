---
title: package conga
description: Core API for the App builder, containers, session accessors, extensibility, and errors.
---

Deep detail lives on [pkg.go.dev/github.com/conga-sh/conga](https://pkg.go.dev/github.com/conga-sh/conga). This page is the curated map.

## The App builder

```go
func New[T any](root ...*T) *App[T]
```

`App[T]` wraps your command struct. `New` defers instance allocation to execution. Pass your own instance (`conga.New(cli)`) to inspect bound container values after execution completes, as [How to read resolved values after Run](/how-to/read-values-after-run/) shows. All builder methods return `*App[T]` for chaining.

`New` is the recommended constructor. The zero value of `App[T]` is also usable, because the execution entry points install the same defaults `New` sets, so `var app conga.App[CLI]` behaves like `conga.New[CLI]()`.

### Configuration methods

| Method | Purpose |
|--------|---------|
| `Name(name)` | Application name shown in help, usage, and version output (falls back to `os.Args[0]`) |
| `Description(desc)` | Root description |
| `Examples(examples)` | Usage examples on `--help` |
| `HelpFooter(footer)` | Footer rendered on every help screen |
| `Deprecated(reason)` | Whole-app deprecation banner |
| `Version(version)` | `--version` display string (falls back to build metadata) |
| `EnvPrefix(prefix)` | Default environment variable prefix for flags (appends trailing `_` if omitted). Does not apply to `Features` containers. A subcommand's `envprefix` tag replaces it. |
| `Dotenv(paths...)` | Enable `.env` loading (default `.env` + `.env.local`, [rules](/reference/dotenv/)) |
| `ConfigOptions(options...)` | Config resolution: `conga.ConfigExplicit(path)`, `conga.ConfigPaths(paths...)`, `conga.ConfigCascading()`, `conga.ConfigKeyCase(keyCase)`. `ConfigExplicit` works alone without paths or cascading. A `conga.Bootstrapper` may additionally contribute a document with `Bootstrap.SetConfig` |
| `RegisterDecoder(ext, decoder)` | Per-app config format decoder |
| `AllowTags(tags...)` | Allow additional struct tag keys (matched exactly) |
| `Predictor(name, p)` | Register named completion predictor (panics on misuse) |
| `Use(bindings...)` | Apply builder bindings (`network.RegisterInterface`, `timezone.RegisterLocation`, …) |
| `RegisterType[U](parser, opts...)` | Register a parser (and optional predictor) for type `U`. Panics for a slice or map type |
| `Args(args)` | Custom argument slice (defaults to `os.Args[1:]`) |
| `UsageOnError(mode)` | Error-time usage rendering mode |
| `Stdin(r)` | Input reader for `session.Stdin()` and for `File` and `FileContent` fields with `stdin` (default `os.Stdin`) |
| `Stdout(w)` / `Stderr(w)` | Output writers (default `os.Stdout`/`os.Stderr`) |
| `SetenvFunc(fn)` | Writer for variables loaded by [Dotenv](/reference/dotenv/) (default `os.Setenv`) |
| `ExitFunc(handler)` | Custom exit handler for `Exit` |
| `EnableWhy(options...)` / `EnableCompletion(options...)` / `EnableFeatures()` | Opt in to the `--why` report, shell completion, and struct-declared feature toggles. Pass `conga.WhyOptionJSON()` to `EnableWhy` to enable `--why=json` |
| `DisableHelpFlag()` / `DisableVersionFlag()` | Remove the `--help`/`--version` flags |
| `HelpShortFlag('h')` / `VersionShortFlag('V')` | Assign short runes to the `--help`/`--version` flags (collisions fail schema build) |

### Execution methods

| Method | Purpose |
|--------|---------|
| `Run()` | Parse and execute with a signal-aware context (`SIGINT`, `SIGTERM`, `SIGHUP`). A second `SIGINT` or `SIGTERM` ends the process at once, repeat `SIGHUP`s are ignored, and commands handling `SIGHUP` themselves use `RunContext`. See [exit rules](/reference/errors/#exit-codes) |
| `RunContext(ctx)` | Execute with your context. Panics on a nil context |
| `Exit(err)` | Render error messages and exit with 0, 1, 2, or an `ExitCoder`'s code |
| `ExitCode(err)` | The exit code `Exit` uses for `err`, without printing or exiting |
| `UsageBlock(err)` | The usage block `Exit` prints after the lines of `err`, or `""` when it prints none |

### Extensibility functions

```go
func (a *App[T]) RegisterType[U any](parser TypeParser[U], opts ...RegistrationOption) *App[T]
func WithPredictor(p predict.Predictor) RegistrationOption
```

`TypeParser[U]` is a `func(raw string) (U, error)`, and an error it returns is the cause of a `*UsageError` for a command-line value and of an ordinary error for one from the environment, a config file, or a `default` tag. `errors.Is` and `errors.As` reach it in both cases. A registered parser decodes every field of type `U`, each `U` element of a slice, and each `U` key or value of a map. `RegistrationOption` customizes registrations, and `WithPredictor` attaches default completion to a registered type.

## Containers

| Container | Methods |
|-----------|----------------|
| `OptionalFlag[T]` / `RequiredFlag[T]` | `Get`, `IsSet`, `Changed`, `Source`, `SourceDetail`, `String` (`GetOr` on optional only) |
| `OptionalArg[T]` / `RequiredArg[T]` | same as flags |
| `Counter` | same as flags, value is `int` |
| `ConfigFile` | root-only config path flag (`multi:"true"` for multi-path: `Path`, `Paths`) |
| `Features[T]` | root-only feature declaration (`Get`, `IsSet`, `Changed`, `Source`, `SourceDetail`, `String`) |
| `DashArgs` / `RawArgs` | `Get []string`, `GetOr`, `Len`, `IsSet`, `String` |
| `Command[T]` | `Get() *T`, `IsSelected()` |

`HelpCommand` (with `Path() []string`), `VersionCommand` (with `JSON() bool`), and `CompletionCommand` (with `Shell() string`) are the opt-in built-in subcommand containers.

`RequiredFlag[T]` rejects `default`, `xor`, and `oneof` tags. When satisfied by input, environment, or configuration, both `Changed()` and `IsSet()` report true. An empty value fails the requirement. A required flag that takes one value rejects `""`, and a required list flag rejects an empty list, both failing as a value error with its origin.

`RequiredArg[T]` rejects an empty value when the argument takes one value, so `""` fails as a value error instead of binding.

## Lifecycle interfaces

| Interface | Method | Stage |
|-----------|--------|-------|
| `Bootstrapper` | `Bootstrap(ctx, b) error` | Bootstrap configuration and `.env` loading before config resolution |
| `Validator` | `Validate(ctx, session) error` | Cross-field command validation |
| `PreRunner` | `PreRun(ctx, session) error` | Resource initialization |
| `Runner` | `Run(ctx, session) error` | Command body (required) |
| `PostRunner` | `PostRun(ctx, session) error` | Post-success follow-up |
| `Finalizer` | `Finally(ctx, session, err) error` | Guaranteed teardown on stage errors, signals, and panics. Returns its own failure only, suppressed behind a failing stage or the first failing `Finally` hook |
| `DescriptionProvider` / `ExampleProvider` | `Description()` / `Examples()` | Custom command metadata |

Command lifecycle interfaces (`Bootstrapper`, `Validator`, `PreRunner`, `Runner`, `PostRunner`, `Finalizer`) must be implemented on pointer receivers (`*T`). Value-embedded mixins with pointer-receiver methods stay allowed, and schema build rejects value-receiver implementations, embedded pointer mixins, and embedded lifecycle interfaces. Value-shape interfaces (`SelfValidator`, `Canonicalizer`, `HelpProvider`, `TagAwareHelpProvider`, `ContextAwareTextUnmarshaler`) and the predictor hooks are cataloged in [Domain types](/reference/domain-types/#domain-type-interfaces).

## Session and hierarchy accessors

```go
func (s *Session) Root[T any]() *T
func (s *Session) Stdin() io.Reader
func (s *Session) Stdout() io.Writer
func (s *Session) Stderr() io.Writer
func (s *Session) Help() string
func (s *Session) Synopsis() string
func (s *Session) Version() string
func (s *Session) Why() string
func (s *Session) WhyJSON() string
func (s *Session) Path() string
func (s *Session) Name() string
func (s *Session) CandidateConfigFiles() []string
func (s *Session) LoadedConfigFiles() []string
func (s *Session) UsageError(message string) error
func (s *Session) UsageErrorf(format string, args ...any) error
func (s *Session) Error() ErrorBuilder
```

`Error` returns an `ErrorBuilder` that classifies errors by the sources of named `Input` containers (`For`, `Usage`, `Note`, `Hint`, terminated with `New`, `Newf`, `Wrap`, or `Wrapf`). `UsageError` and `UsageErrorf` return a `*UsageError` for the active command, so `App.Exit` exits with status 2 and prints the usage block. A `%w` operand of `UsageErrorf` or `ErrorBuilder.Newf` stays reachable as the cause. See [Errors and exit codes](/reference/errors/#validate-and-bootstrap-errors).

`Root` returns the application struct bound to `T`, either the instance passed to
`New` or the engine-allocated instance. The type argument `T` must match the
exact root command struct type, or `Root` panics. Enclosing command structs are reached
by walking the selected `Command[T]` fields (`root.Cluster.Get()`).

`Why` and `WhyJSON` render the same value-provenance report as the built-in `--why` flag. They return an empty string when Why is not enabled, and `WhyJSON` also requires `app.EnableWhy(conga.WhyOptionJSON())`. In that report, the synthesized `--feature-gates` flag has no flag row (JSON carries a `featureSurface` object instead, and each feature reports its `env` when it declares variables), a map row with entries carries no `source` or `detail` of its own, and a bootstrap flag shows `-` as its config path. See [The `--why` report](/reference/builtins/#the---why-report).

The App snapshots standard streams at the start of execution for the active session.

`CandidateConfigFiles`/`LoadedConfigFiles` report the configuration sources the run evaluated. These are file paths for file-based resolution, plus the distinct origin paths the application recorded when a [`conga.Bootstrapper`](/how-to/load-domain-documents/) supplies a document with `Bootstrap.SetConfig`. Because a document overrides config files, its origins appear first in `CandidateConfigFiles` (highest to lowest precedence) and last in `LoadedConfigFiles` (lowest to highest precedence). Document scopes recorded with `ConfigBuilder.Scope` are not part of the reported path. A root `ConfigFile` container reports files only.

`Help`, `Synopsis`, and `Version` are the formatting primitives behind the built-in `help` and `version` commands. `Help` returns the active command's help screen as a string, `Synopsis` returns the command's `Usage:` syntax lines as a string, and `Version` returns the formatted version summary line as a string, falling back to the module version (or `dev`) plus the embedded build metadata when no version string was configured.

## Domain types

`File`, `FileContent`, `Dir`, and `ByteSize` are documented in [Domain types](/reference/domain-types/).

## Value sources

`ValueSource` constants are `SourceNone`, `SourceDefault`, `SourceConfig`, `SourceEnv`, and `SourceCLI`. [About value precedence](/explanation/value-precedence/#provenance-tracking) gives their meanings.

## Usage rendering modes

`UsageOnErrorMode`: `UsageSummary` (default), `UsageFull`, `UsageHint`, `UsageSilence`.

## Errors

The `*UsageError` type, the `ExitCoder` interface, the `Originer`, `Noter` and `Hinter` interfaces, `Diagnostic` and `DiagnosticOf`, `Session.Error`, `ErrorBuilder`, `Input`, `Session.UsageError` and `Session.UsageErrorf`, and the schema-build errors, cataloged in [Errors and exit codes](/reference/errors/).

## Provenance options

```go
func WhyOptionJSON() WhyOption

type WhyOption interface{ /* sealed */ }
```

`WhyOption` is a sealed interface produced by option constructors such as `WhyOptionJSON()`. `WhyOptionJSON` enables machine-readable `--why=json` reports on `App.EnableWhy`. Without it, the JSON renderer is not linked into the binary.

## Completion options

```go
func CompletionEnvPrefix(prefix string) CompletionOption

type CompletionOption interface{ /* sealed */ }
```

`CompletionOption` is a sealed interface produced by option constructors such as `CompletionEnvPrefix`. Pass `CompletionEnvPrefix` to `App.EnableCompletion` to override the derived environment-variable prefix (`<APP>_`) that names the completion environment variables `<APP>_COMPLETION_DESCRIPTIONS`, `<APP>_COMPLETION_ALIASES`, and `<APP>_COMPLETION_BARE_SPACE_FLAGS`. The prefix is normalized to upper snake case, and an empty prefix keeps the application-name derivation. POSIX shells cannot assign a variable name that begins with a digit, so a prefix derived from such an application name gains a leading underscore (an application named `7z` reads `_7Z_COMPLETION_DESCRIPTIONS`), while an explicit prefix that normalizes to a leading digit is rejected at schema build.

## Configuration options

`app.ConfigOptions` takes `conga.ConfigOption` values from four constructors. `conga.ConfigPaths(paths...)` sets the search paths, `conga.ConfigExplicit(path)` names one file that must exist, and `conga.ConfigCascading()` merges every file found instead of taking the first. `ConfigExplicit` cannot be combined with `ConfigPaths` or `ConfigCascading`. `conga.ConfigKeyCase(keyCase)` sets the casing of keys derived from flag, subcommand, and feature names to `conga.KebabCase` (the default), `conga.SnakeCase`, or `conga.CamelCase`. Each key has exactly one spelling, explicit `config` tags are read as written, and an unknown `KeyCase` value panics. `conga.ConfigDecoder` is the decoder type `app.RegisterDecoder` takes, `func(data []byte) (*decoder.Object, error)` (`decoder.Func`, see [package decoder](/reference/decoders/#package-decoder)).

### Config file resolution

CONGA picks config files in this order, and the first that applies wins:

1. The root `ConfigFile` flag (`--config-file` unless renamed).
2. The config environment variable: the `ConfigFile` field's `env` tag, or `<PREFIX>_CONFIG` when it has none, and no variable with `env:"-"`. An app without a `ConfigFile` reads `<PREFIX>_CONFIG` only when it registers a decoder. A flag or feature bound to the variable the app reads fails schema build.
3. `conga.ConfigExplicit(path)`.
4. The search paths: those given to `conga.ConfigPaths(...)`, in order, or else the built-in location `${XDG_CONFIG_HOME:-~/.config}/<app-name>`.

The built-in location applies when the app has at least one registered decoder and a resolvable name, and only when no `ConfigPaths` are declared. `ConfigExplicit` also bypasses it.

Each search path is probed for every registered extension. An existing directory is searched for `config.<ext>` and `<app-name>.<ext>`, an existing file is used as it is, and a path that doesn't exist is tried as `<path>.<ext>`. Without `ConfigCascading`, the first path that yields a file wins. With it, every path that yields a file is loaded and merged, and the first-listed path wins each key. Cascading requires a declared root `ConfigFile` to carry `multi:"true"`.

| Situation | Result |
|-----------|--------|
| A file named by the `ConfigFile` flag, the config environment variable, or `ConfigExplicit` doesn't exist | Exit 1 |
| A named file's extension has no registered decoder | Exit 1 |
| A search path yields no file | Skipped, and probing continues |
| A search directory can't be read | Exit 1 |
| One search path yields several files with registered extensions | Exit 1: `multiple conflicting config files found` |
| No file is found anywhere | The run continues on the other sources |
| A file larger than 16 MiB | Exit 1, naming the size and the limit |
| Malformed content | Exit 1 |
| An unknown key | Exit 1, with a "did you mean" hint for near misses |

With no decoder registered, the `ConfigFile` flag's help text ends in `(no configuration decoder registered)`.

### Bootstrap and config documents

```go
type Bootstrapper interface {
	Bootstrap(ctx context.Context, b *Bootstrap) error
}

func (b *Bootstrap) Path() string

func (b *Bootstrap) Name() string

func (b *Bootstrap) Dotenv(paths ...string) error

func (b *Bootstrap) DotenvExplicit(paths ...string) error

func (b *Bootstrap) SetConfig(doc *ConfigDocument)

type ConfigDocument struct{ /* ... */ }

func (d *ConfigDocument) From(origin string) ConfigBuilder

type ConfigBuilder struct{ /* ... */ }

func (b ConfigBuilder) Scope(scope string) ConfigBuilder
func (b ConfigBuilder) Section(name string) ConfigBuilder
func (b ConfigBuilder) String(key, value string) ConfigBuilder
func (b ConfigBuilder) Bool(key string, value bool) ConfigBuilder
func (b ConfigBuilder) Int[T int | int8 | int16 | int32 | int64](key string, value T) ConfigBuilder
func (b ConfigBuilder) Uint[T uint | uint8 | uint16 | uint32 | uint64](key string, value T) ConfigBuilder
func (b ConfigBuilder) Float[T float32 | float64](key string, value T) ConfigBuilder
func (b ConfigBuilder) Duration(key string, value time.Duration) ConfigBuilder
func (b ConfigBuilder) Text(key string, value encoding.TextMarshaler) ConfigBuilder
func (b ConfigBuilder) List(key string, items []string) ConfigBuilder
func (b ConfigBuilder) Map(key string, entries map[string]string) ConfigBuilder
```

A command struct that implements `Bootstrapper` runs `Bootstrap` after the bootstrap pass, which binds the fields tagged `bootstrap:"true"` from the command line, environment, and defaults. The normal binding pass then binds every field, the tagged ones included. A bootstrap-tagged flag has no config key, so it still takes only the command line, environment, and defaults there, while untagged fields also read config. A `config` tag other than `config:"-"` on a bootstrap field fails schema build. An error returned from `Bootstrap` comes back as is ([Errors and exit codes](/reference/errors/)). It exits 1, or with the code of an `ExitCoder`.

| `Bootstrap` method | Effect |
|---|---|
| `Path()` | The selected invocation path, such as `cloudctl deploy worker` |
| `Name()` | The matched leaf command name |
| `Dotenv(paths...)` | Loads each existing `.env` file through `App.SetenvFunc`, skipping missing ones. With no paths, loads `.env` then `.env.local`. Replaces a key that an earlier `.env` file set, and never overwrites any other variable in the process environment. With the default setter, read the loaded values with `os.LookupEnv` |
| `DotenvExplicit(paths...)` | Like `Dotenv`, but a missing file is an error, and so is calling it with no paths |
| `SetConfig(doc)` | Supplies the run's config document. A later call replaces an earlier one, and nil leaves the document inactive. A key naming a bootstrap field is rejected (exit 1, `key "<key>" can't be set in a config file`), because bootstrap fields are read before config files load |

The document is the highest-precedence part of the config source and overlays file values key by key, giving `CLI > environment > document > config file > default` for fields with a config key. Each entry's origin appears in `--why`.

`ConfigDocument` holds entries in write order, and its zero value is ready to use (`var doc conga.ConfigDocument`). `ConfigDocument.From(origin)` returns a `ConfigBuilder`, a value type that writes entries attributed to `origin`. `Scope` and `Section` return updated copies and leave earlier builders unchanged. Every write method returns the builder for chaining. Every value is formatted to a string or a list of strings when written.

| `ConfigDocument` method | Effect |
|---|---|
| `From(origin)` | Returns a `ConfigBuilder` for `origin`. An empty origin records no provenance label. Panics on a nil receiver |

| `ConfigBuilder` method | Effect |
|---|---|
| `Scope(scope)` | Returns a builder whose writes carry the scope within the origin. `--why` attributes the value as `origin › scope`, and the Config paths table lists the origin once. An empty scope clears it, and an empty origin ignores it |
| `Section(name)` | Writes land inside the named subcommand, namespace, map flag, or features section. Sections nest. An empty name panics |
| `String(key, value)`, `Bool(key, value)` | Records the value as written |
| `Int(key, value)`, `Uint(key, value)`, `Float(key, value)` | Records the number as decimal text for the built-in sized numeric types. `Int` accepts only the built-in signed integer types (`time.Duration` fails to compile; use `Duration`). An untyped integer literal for `Uint` or `Float` needs a typed conversion (`uint(8080)`) or, for `Float`, a decimal point (`1.0`). |
| `Duration(key, value)` | Records the duration in the form `time.ParseDuration` reads |
| `Text(key, value)` | Records what an `encoding.TextMarshaler` marshals to. The text must be one the flag's parser reads back. A `MarshalText` error fails the run, naming the key and the origin. A nil value panics |
| `List(key, items)` | Records a list, each item as written. A nil or empty list records an empty list. An optional slice flag takes it, and a required slice flag or a map flag rejects it as `empty value for flag --<name>` |
| `Map(key, entries)` | Records each entry of `entries` in sorted key order in the section `key`. Two keys that convert to the same map key fail when the flag is bound. A nil or empty map writes nothing, and an empty `key` panics |

Maps merge leaf by leaf: a later write to an entry replaces only that entry (including an entry spelled differently when both keys convert to the same map key), and entries written earlier survive. For a flag with a dotted config tag such as `config:"meta.labels"`, write `Section("meta").Map("labels", labels)`. Map entry keys that contain dots are never split. Writing to the zero `ConfigBuilder` panics. See [How to load domain documents](/how-to/load-domain-documents/).
