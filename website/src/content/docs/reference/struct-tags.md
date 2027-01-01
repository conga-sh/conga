---
title: Struct tags
description: Every struct tag CONGA understands, per construct.
---

CONGA derives the CLI schema from struct fields and their tags. Schema build validates the tags. Unknown tags, typos, or tags on incompatible field types fail schema build (see [How to lint schemas](/how-to/lint-schemas/)). Recognized foreign tags (such as `json` or `yaml`) pass validation silently.

## Flags (`OptionalFlag[T]`, `RequiredFlag[T]`, `Counter`)

| Tag | Optional | Required | Counter | Meaning |
|-----|:--------:|:--------:|:-------:|---------|
| `aliases` | ✅ | ✅ | – | Comma-separated long-name aliases. Each entry is trimmed and cannot start with `-`, contain whitespace, a control character or `=`. |
| `and` | ✅ | ✅ | ✅ | Required co-occurrence group name whose members must all be set together. Help names the other members (`[and: --password]`). |
| `bootstrap` | ✅ | ✅ | ✅ | Bind the field before the bootstrap phase runs and expose it typed to `Bootstrap` (`bootstrap` or `bootstrap:"true"`; `bootstrap:"false"` turns it off, and any other value fails schema build). Requires a `conga.Bootstrapper`; rejected with `feature`; restricted to scalar, slice-of-scalar, and map-of-scalar types, and rejected on `conga.FileContent` (or a slice or map of it), which reads its file while parsing. |
| `config` | ✅ | ✅ | ✅ | Config file key feeding the flag, matched exactly as written (default: a key derived from the flag name, spelled in the app's key casing, so `--api-endpoint` reads `api-endpoint`, or `api_endpoint` under `conga.ConfigKeyCase(conga.SnakeCase)`). The tag replaces the name, and aliases never match. A dotted key such as `db.host` is read from nested sections, `host` inside `db`. A key belongs to one flag. In an app that reads config files, schema build fails with a `*spec.SchemaError` when two flags claim equal keys, when a `config` tag's key lies inside another flag's key or a subcommand's section, or when a flag's key equals a subcommand's section. An untagged dotted name is a flat key, so it fails only on equality or when another flag's `config` tag nests inside it. In an app with `EnableCompletion()` and subcommands, `completion` counts as a subcommand's section. `config:"-"` excludes the field from config files. A `config` tag other than `config:"-"` cannot be combined with `bootstrap`. Schema build fails with a `*spec.SchemaError`, `tag "bootstrap" cannot be combined with tag "config"`, with the note `bootstrap fields are read before config files load`. |
| `default` | ✅ | – | – | Default value when no other source provides one. Coerced with the same parser as CLI input. Rejected on required flags and `oneof` members. |
| `deprecated` | ✅ | – | ✅ | Deprecation notice; suppresses flag from completion. |
| `enum` | ✅ | ✅ | – | Comma-separated allowed values, [compared with the parsed input](#enum-values), rendered in help as `[enum: …]`. Not allowed on path fields (`conga.File`, `conga.Dir`, `conga.FileContent`, types implementing `predict.FileFilterable`, `DirFilterable`, or `PathFilterable`, and `file`, `dir`, `exec`, or `symlink` predictor tags). |
| `enumhint` | ✅ | ✅ | – | Set to `-` to suppress the automatic `[enum: …]` help hint while keeping values validated and completed. |
| `env` | ✅ | ✅ | ✅ | Comma-separated environment variable names; the first one set to a non-empty value wins. `env:"-"` disables environment binding. Explicit names ignore all prefixes. |
| `feature` | ✅ | – | ✅ | Feature-gate expression: the flag exists only while the expression is satisfied (see [Feature toggles](#feature-toggles-congafeaturest)). Required flags reject this tag. |
| `help` | ✅ | ✅ | ✅ | Help text displayed on the help screen. Supports [help variables](#help-variables). |
| `hidden` | ✅ | ✅ | ✅ | Suppress from help and completion (`hidden` or `hidden:"true"`; `hidden:"false"` keeps it shown, and any other value fails schema build). |
| `items` | ✅ | ✅ | – | Element count bound for slices or maps (see [Bounds syntax](#bounds-syntax)). |
| `len` | ✅ | ✅ | – | Length bound in runes for strings, applied to each element of a slice. |
| `name` | ✅ | ✅ | ✅ | Flag name override (default: kebab-case of field name, e.g. `MaxRetries` → `--max-retries`; see [Derived flag names](#derived-flag-names)). Measured as written, the name cannot start with `-`, contain whitespace, a control character or `=`. Upper case is used as written, so `name:"Verbose"` gives `--Verbose`. |
| `negatable` | ✅ (bool) | – | – | Boolean flags only: enables `--[no-]flag` syntax (`negatable` or `negatable:"true"`; `negatable:"false"` turns it off, and any other value fails schema build). A negatable flag reserves `no-<name>` and the `no-` form of each alias, on its command and against descendant commands, so a literal `no-...` flag or alias next to it fails schema build. Set `negatable:"false"` to keep an explicit `no-...` spelling. |
| `oneof` | ✅ | – | ✅ | Exactly-one group name: exactly one member must be supplied by CLI, environment, or configuration. `default` is rejected on members. |
| `placeholder` | ✅ | ✅ | – | Argument placeholder displayed in syntax and help. |
| `predictor` | ✅ | ✅ | – | Completion predictor identifier (see [Predictors](#predictors)). |
| `range` | ✅ | ✅ | – | Numeric or duration bounds (see [Bounds syntax](#bounds-syntax)). |
| `safe` | ✅ | ✅ | ✅ | Controls value display in `--why` provenance (`true` or `false`). Boolean and counter flags default to `true`; other flags default to `false`. Values from `default` are always shown (see [the `--why` report](/reference/builtins/#the---why-report)). |
| `section` | ✅ | ✅ | ✅ | Help-screen section title. Flags sharing a section render under their own titled section. |
| `sep` | ✅ (slices) | ✅ (slices) | – | Slice separator (default `","`). `none`, `off`, `-` and `""` disable multi-value splitting and keep string elements verbatim, including whitespace. An empty value (`--tags=`) and an empty item produced by the separator (`--tags=a,`, `--tags=a,,b`) fail with `empty value` and `empty item`, for slices of every element type and for map flags. A whitespace separator also rejects doubled and trailing separators, so with `sep:" "`, `--space="a  b"` and `--space="a b "` fail `empty item`. |
| `short` | ✅ | ✅ | ✅ | Single-rune short flag (e.g. `short:"n"`). The value is exactly one rune other than `-`, `=`, whitespace or a control character, measured as written. A present-but-empty `short:""` fails. An absent `short` tag stays allowed. |
| `xor` | ✅ | – | ✅ | Mutually exclusive group name: at most one member may be supplied. Optional flags only. Help names the other members that aren't deprecated (`[xor: --zstd]`). |

A config list binds each item as written, with no `sep` split and no trim, so `tags: ["a", ""]` keeps the empty item. A config string is split on `sep` and trimmed like a command-line value, so `tags: "a,"` and `tags: " "` fail. An empty string fails `empty value` on a slice flag (`tags: ""`) and on a map flag (`labels: ""`).

The `default` tag is rejected on `Counter` flags, `RequiredFlag`s, and `oneof` members, and the `enum` tag is rejected on `Counter` flags. `xor` and `oneof` tags are also rejected on `RequiredFlag`s. Counters count command-line occurrences starting at 0 and take no value there, so `--verbose=2` is a usage error (exit 2). Seed a base level with an `env` or config-file binding, which must hold an unsigned integer (`-1` or `+2` fails with exit 1), or use `OptionalFlag[int]` for a numeric default and `OptionalFlag[T]` for a fixed set of values. A required flag must receive a non-empty value from the CLI, environment, or configuration. A single-value `RequiredFlag[T]` rejects `""` and a slice `RequiredFlag[[]T]` rejects an empty list (`[]` in a config file or `List(key, nil)` in a `ConfigDocument`), both failing as `empty value for flag --<name>`. A `default` on a `oneof` member is rejected because it sets the flag's value and marks it as set in `--why` without satisfying the `Changed()`-based exactly-one group.

Group names are scoped to the command that declares them. A same-named group on an ancestor or descendant command is an independent group, and validation, completion suppression, and the usage synopsis treat them separately. A flag may belong to one group of each kind. Every declared `xor` or `and` group needs at least two members. A one-member group is a no-op, so it fails schema construction. A `oneof` group needs at least two members unless its sole member is a `Counter`, where it means "require at least one occurrence" (use `RequiredFlag` for a single mandatory flag instead). Two members of the same `oneof` group may not also share an `and` group, and two members of the same `xor` group may not also share an `and` group, because supplying either member would force the other and the exclusive rule could never hold. Schema build rejects the pair at startup. A group whose members are all `hidden` renders no synopsis token, like a hidden required flag, but is still enforced, and the missing-group error names the hidden members. When at least one member is visible, the missing-group error names the members the synopsis shows and leaves the hidden ones out. The synopsis and the missing-group error leave out deprecated `oneof` members unless every member they would name is deprecated, and the flag list still shows them, marked deprecated. The `xor` and `and` help hints never name hidden members. A visible `and` member whose partner is hidden shows no hint for it, so users meet the partner only in the error. Hide a required partner only when the environment or a config file supplies it.

Group membership follows `Changed()`, so `--flag=false` and `--no-flag` both count as supplying the flag. A member counts whether it came from the command line, the environment, or a config file. A `default` never counts. A group error names each command-line member as the user typed it (`--no-color`, `-u`, an alias) and each other member by its long name, and adds one `from:` line per member that did not come from the command line (`from: --yaml: environment variable APP_YAML`). It is a usage error (exit 2) when a supplied member came from the command line, and an ordinary error (exit 1) otherwise. Shell completion suppresses sibling members only after a member is present on the command line. A group satisfied by an environment variable or config file still offers siblings, and selecting one then fails at runtime.

A container binds when it is an exported field of a command struct, or of a struct embedded in one by value, at any depth. The embedded type can be exported, unexported, or generic. An embed adds no prefix, so an embedded field takes the flag name, environment variable, and config key it would have as a direct field. Help and positional order follow declaration order, with the embedded fields in the place of the embed.

A struct type that holds exactly one container, reached through embedded fields only, counts as that container. A field of such a type binds under the field's name, so with `type Zone struct{ conga.OptionalFlag[string] }`, an embedded `Zone` is `--zone` and a field `Area Zone` is `--area`. An embedded unexported type is the exception. CONGA reads its fields, so an embedded `zone` of the same shape gives `--optional-flag`.

Schema build rejects a container that CONGA can't bind: an unexported container field, an exported pointer to a container (named or embedded), a named struct field that holds containers by value without counting as one, and an embedded pointer to a struct that holds containers. [Schema errors](/reference/errors/#schema-errors) lists the messages. CONGA ignores an unexported pointer to a container, a named pointer to a struct that doesn't count as a container, and a slice, array, or map of containers, so a command can keep them as state.

Schema build binds no other field. It rejects CONGA tags and malformed tag syntax on an exported plain field or a blank `_` field of the command struct, and on an embedded field of a command struct whose fields CONGA reads. Remove a rejected CONGA tag or list its key in `app.AllowTags(...)`, and correct malformed syntax. A plain field inside a struct embedded in a command struct gets no tag check, so tags that another library reads there are left alone. Unexported embedded behavior mixins remain supported.

A map flag merges key by key across sources. A config value written as a nested map binds per key without `sep` splitting, so a `labels` section containing `hosts: a,b` keeps `a,b` as one value, while the string value `labels: hosts=a,b` is split on `sep` (`none`, `off`, `-` and `""` stop the split). An empty map or list (`labels: {}`, `labels: []`) fails `empty value for flag --labels`. An empty string, an empty item (`labels: "a=1,"`) and a token without a key or without `=` fail when the config file loads, naming the key and, for JSON, YAML and HCL files, the line and column. A list item that is empty fails `invalid key-value pair for flag --labels` with `note: item 2 is empty`, and an empty or whitespace-only key in a nested map fails `invalid string key for flag --labels` with `note: key is empty`. On the command line, `--labels =1` fails `empty key in key-value pair "=1" for flag --labels`. See [About value precedence](/explanation/value-precedence/).

### `enum` values

An input is accepted when it is the same value as one the `enum` tag lists. CONGA reads each listed value the way the field reads its input, and two values are the same when their canonical forms are equal. On a slice field, each element is compared. Write each value as a user types it.

| Field's type | Canonical form | Example |
|---|---|---|
| Integer with no parser of its own | The number. Listed values follow the [integer syntax](#integer-syntax), and CONGA does not call `Canonical`. | `enum:"0x10"` accepts `16` |
| Type with a `Canonical() string` method ([`conga.Canonicalizer`](/reference/domain-types/#domain-type-interfaces)) | What the method returns. `conga.ByteSize` returns the exact byte count. | `enum:"1MB"` on a `conga.ByteSize` accepts `1000000` |
| Any other type | Its text form | `enum:"1m,5m"` on a `time.Duration` accepts `60s` |

For a type in the last row, an input whose text form equals an `enum` value as written is also accepted.

A value's text form comes from its `MarshalText` method, or from its `String` method when it has no `MarshalText`. A value with neither is compared as `fmt` prints it, so a custom type whose `fmt` output doesn't tell its values apart needs a `Canonical`, `MarshalText`, or `String` method. `system.Signal`, `network.Host`, `network.MIMEType`, and `system.Locale` keep the spelling they are given, so `enum` compares that spelling and `enum:"example.com"` rejects `Example.COM`.

A rejected command-line value is quoted as typed. With `enum:"GET,POST"` on a `network.HTTPMethod`, `--method patch` is reported as `invalid value "patch"`.

#### When CONGA parses the listed values

For some field types, CONGA parses the listed values at startup, so that a value the type cannot parse stops the program before any command runs. For the others, it parses them only while it checks an input, because their parsers can depend on the machine. The parser that `system.RegisterGroup` adds, for example, looks a name up among the host's groups. The table shows which field types are checked at startup:

| Field's type, or a slice's element type | Parsed at startup |
|---|---|
| `bool`, integer, or float with no `UnmarshalText` or `UnmarshalTextWithContext` method | Yes |
| `time.Duration` | Yes |
| Type with an `UnmarshalText` method and either a numeric kind or a `Bytes() int64` method, such as `conga.ByteSize` or `network.Port` | Yes |
| Any other type, such as `netip.Addr`, `system.Signal`, or your own struct or `string` type with `UnmarshalText` | No |
| Any type with a parser registered through `app.RegisterType`, or through a kit function such as `system.RegisterSignal`, whichever row above it matches | No |

A pointer to a type in the third row, such as `*conga.ByteSize`, is checked the same way. A `string` field with no parser accepts any text, so none of its listed values can fail.

On a field checked at startup, a listed value that the type cannot parse stops the program, even when it matches the type's printed form. With `enum:"1m,5x"` on a `time.Duration` field:

```sh error={2}
$ app
app: error: struct CLI field Timeout: enum value "5x" is not a valid time.Duration
  note: accepted units: ns, us (or µs), ms, s, m, h
```

On any other field, the program starts, and CONGA skips a listed value that the type cannot parse. Help and the rejection note still list it, and so does completion on a field with no predictor. With this field:

```go
Gateway conga.OptionalFlag[netip.Addr] `enum:"10.0.0.1,10.0.0.300"`
```

```sh error={2}
$ app --gateway 10.0.0.2
app: error: invalid value "10.0.0.2" for flag --gateway
  note: accepted values: 10.0.0.1, 10.0.0.300
```

For a type without a `Canonical` method, an input whose text form equals the skipped value is still accepted. For a type with one, no input matches the skipped value.

### Derived flag names

A flag's name is its field name in kebab case, or the value of its `name` tag. The derived environment variable (the `App.EnvPrefix` prefix plus the flag name in upper snake case) and the derived config key (the flag name in the app's key casing) follow the flag name, so a `name` tag renames all three. An upper-case letter starts a new word when the letter before it or the letter after it is lower case. An acronym followed by a lower-case letter, such as the `v` in `IPv6` or the plural `s` in `IDs`, therefore splits before its last letter. With `EnvPrefix("PROBE")` and the default key casing:

| Field | Flag | Environment variable | Config key |
|-------|------|----------------------|------------|
| `IPv6Addr` | `--i-pv6-addr` | `PROBE_I_PV6_ADDR` | `i-pv6-addr` |
| `OAuth2Token` | `--o-auth2-token` | `PROBE_O_AUTH2_TOKEN` | `o-auth2-token` |
| `UserIDs` | `--user-i-ds` | `PROBE_USER_I_DS` | `user-i-ds` |
| `SourceURLs` | `--source-ur-ls` | `PROBE_SOURCE_UR_LS` | `source-ur-ls` |
| `IPv6Addr` with `name:"ipv6-addr"` | `--ipv6-addr` | `PROBE_IPV6_ADDR` | `ipv6-addr` |

Subcommand names and positional placeholders split the same way (`SyncURLs` becomes `sync-ur-ls`, and a `SourceURLs` argument shows as `<source-ur-ls>`). A subcommand's `name` tag sets its name (`name:"sync-urls"`). A positional's `name` tag replaces the whole placeholder as written, so it includes the angle brackets (`name:"<source-urls>"`).

## Positional arguments (`OptionalArg[T]`, `RequiredArg[T]`)

Positional arguments bind to command-line input. They belong to leaf commands. A command that declares positional arguments cannot also declare `Command[T]` subcommands, and schema build rejects the mix. Declare positionals on the leaf that executes, and pass shared context through inherited flags instead. Required arguments must come before optional ones. An optional argument declared before a required one fails schema build (`optional positional argument cannot precede required positional argument <name>`). A scalar `RequiredArg[T]` rejects an empty argument `""` with `empty value for argument <name>`.

| Tag | Optional | Required | Meaning |
|-----|:--------:|:--------:|---------|
| `bootstrap` | ✅ | ✅ | Bind the argument before the bootstrap phase runs and expose it typed to `Bootstrap`. Same restrictions as bootstrap flags. |
| `default` | ✅ | – | Default value for optional arguments. |
| `enum` | ✅ | ✅ | Comma-separated allowed values, [compared with the parsed input](#enum-values), rendered in help as `[enum: …]`. Not allowed on path fields, as on flags. |
| `enumhint` | ✅ | ✅ | Set to `-` to suppress the automatic `[enum: …]` help hint while keeping values validated and completed. |
| `help` | ✅ | ✅ | Help text. Supports [help variables](#help-variables). |
| `items` | ✅ | ✅ | Element count bound for slices or maps. |
| `len` | ✅ | ✅ | Length bound in runes for strings, applied to each element of a slice. |
| `name` | ✅ | ✅ | Argument placeholder in usage syntax (default: `<kebab-field-name>`). |
| `predictor` | ✅ | ✅ | Completion predictor identifier (see [Predictors](#predictors)). |
| `range` | ✅ | ✅ | Numeric or duration bounds. |
| `sep` | ✅ (slices) | ✅ (slices) | Slice separator (default `","`). `none`, `off`, `-` and `""` disable multi-value splitting and keep string elements verbatim, including whitespace. An empty argument and an empty item produced by the separator fail with `empty value` and `empty item`, as for flags. A whitespace separator also rejects doubled and trailing separators, as for flags. |

## Bootstrap fields

`bootstrap` is an opt-in bridge for [`conga.Bootstrapper`](/how-to/load-domain-documents/). The field is bound in the bootstrap pass before `Bootstrap` runs, using `CLI > environment > default` precedence, and is bound again during the normal pass with the same sources. A bootstrap flag has no config key (`config:"-"` semantics) and takes its value from the command line, the environment (including app-level `.env`), and its `default` tag only, so `--why` shows `-` in its `CONFIG PATH` column and omits `configPath` in JSON. A `config` tag other than `config:"-"` on the field fails schema build, and a key naming the field in a config file or a `Bootstrap.SetConfig` document fails with exit 1 (`key "<key>" can't be set in a config file`, with the note `it is read before config files load`):

```go
type CLI struct {
	Dir      conga.OptionalFlag[string] `bootstrap:"true" short:"d"`
	Taskfile conga.OptionalFlag[string] `bootstrap:"true" name:"taskfile"`
}
```

`Bootstrap` reads the typed containers directly (for example `c.Dir.Get()`), and aliases, `env` tags, `EnvPrefix`, and defaults need no method-side parsing. Other fields hold their zero or caller-seeded value during the `Bootstrap` call.

Constraints:

- The root command, or an ancestor command, must implement `conga.Bootstrapper`, or schema build rejects the tag.
- `bootstrap` cannot be combined with `feature`, because bootstrap flags bind before feature gates resolve.
- `bootstrap` cannot be combined with a `config` tag other than `config:"-"`, because bootstrap fields are read before config files load. A config file or `SetConfig` key naming a bootstrap flag is an error (exit 1).
- Allowed types are bool, string, signed/unsigned integers, floats, `time.Duration`, and slices or maps of those. Structs, pointers, and interfaces are rejected so the extra coercion stays cheap. To read a file in `Bootstrap`, declare its path as a `string` field.
- Value constraints (`range`, `len`, `items`, `enum`) and the required empty-value check run in the bootstrap pass before `Bootstrap` executes. Bootstrap errors are fatal for normal runs and `--why`. Completion tolerates them. `--help` and the `help` and `completion` commands run the hook only when features are enabled. A lone `--version` and the `version` command skip it. A tolerated failure restores the field to its pre-bootstrap state, and `Bootstrap` sees it unset.

`DashArgs` and `RawArgs` also accept `bootstrap`. Bootstrap fields are bound twice on a normal run, so keep them idempotent and avoid domain types with side effects.

## Help variables

CONGA appends declared constraints after each field's help text. `range:"1..65535"` renders `[1..65535]`, `enum:"dev,prod"` renders `[enum: dev, prod]`, and `default:"8080"` displays in the flag's value slot. A `help` tag on a flag, positional argument, or config-file flag can inline those values using `{{...}}` variables, suppressing the matching automatic hint so the constraint appears once.

| Variable | Substituted text | Supported fields |
|----------|------------------|------------------|
| `{{range}}` | The `range` tag's bounds without brackets (e.g. `1..65535`, `>= 5`). | Flags and positional arguments with a `range` tag. |
| `{{len}}` | The `len` tag's bounds without brackets. | Flags and positional arguments with a `len` tag. |
| `{{items}}` | The `items` tag's bounds without brackets. | Flags and positional arguments with an `items` tag. |
| `{{enum}}` | The `enum` values joined with `, `. | Flags and positional arguments with an `enum` tag; the `Features` container substitutes the declared feature names. |
| `{{default}}` | The `default` tag's value. | Flags and positional arguments with a `default` tag. |
| `{{env}}` | The bound environment variable names joined with `, `. | Flags, config-file flags, and `Features` containers that declare a combined-map `env` tag. Per-feature variables (`envprefix` or field `env` tags) are rendered in the Features section instead. |

```go
type CLI struct {
	Port conga.OptionalFlag[int]      `range:"1..65535" help:"Port number ({{range}})"`
	Env  conga.OptionalFlag[string]   `enum:"dev,staging,prod" help:"Environment ({{enum}})"`
	Tags conga.OptionalFlag[[]string] `items:"1..5" help:"Tags ({{items}} allowed)"`
}
```

The help column renders `Port number (1..65535)`, `Environment (dev, staging, prod)`, and `Tags (1..5 allowed)`.

Suppression applies per hint, so referencing `{{range}}` leaves `[len: …]`, `[items: …]`, `[enum: …]`, `[default: …]`, and `[env: …]` in place. On flags, referencing `{{default}}` also removes the default from the value slot (`--port=8080` becomes `--port=INT`), displaying the default exclusively where the help text places it. On positional arguments, `{{default}}` inlines the declared default into the prose. Config-file flags support only `{{env}}`.

Referencing an undeclared variable fails schema build. That covers `{{range}}` without a `range` tag, any variable other than `{{env}}` on a config-file flag, any variable other than `{{enum}}` and `{{env}}` on a `Features` container, `{{env}}` on a `Features` container without a combined-map `env` tag, or `{{env}}` on a positional argument. Unknown names fail the same way and list the six supported names. Empty constraint tags (`range:""`, `len:""`, `items:""`, and `enum:""`) are rejected at schema build unconditionally. Bare `{` and shell-style `${...}` sequences copy verbatim. Double the opening braces (`{{{{`) to render a literal `{{`.

### Suppressing the enum hint

Long value lists can overwhelm a help line. Set `enumhint:"-"` on a flag, positional argument, or `Features` container to suppress the automatic `[enum: ...]` hint while keeping the values validated and completed. The tag's only accepted value is `-`, and it is rejected on fields that declare no enum values, and it conflicts with a `help` tag that already references `{{enum}}` (inlining the values and hiding them are contradictory requests).

## Subcommands (`Command[T]`)

A command that declares `Command[T]` fields is a branch. It routes to its subcommands and may not also declare positional arguments. Built-in help, version, and completion command fields do not count as branching.

| Tag | Meaning |
|-----|---------|
| `aliases` | Comma-separated command aliases. Each entry is trimmed and cannot start with `-` or contain whitespace or a control character. `=` stays allowed. |
| `deprecated` | Deprecation notice displayed in help. |
| `envprefix` | Environment prefix for this command's flags. Replaces any inherited prefix. Appends a trailing underscore if omitted. |
| `feature` | Feature-gate expression: the subcommand and its subtree exist only while the expression is satisfied (see [Feature toggles](#feature-toggles-congafeaturest)). An implicit subcommand rejects this tag. |
| `hidden` | Suppress from help and completion (`hidden` or `hidden:"true"`; `hidden:"false"` keeps it shown, and any other value fails schema build). A hidden or deprecated implicit subcommand's operands still complete in shell completion once the command is selected, by its own flag or by typing its name. |
| `implicit` | Route tokens that no explicit subcommand claims into this subcommand. At most one per command. See [Implicit subcommands](#implicit-subcommands). |
| `name` | Subcommand token override (default: kebab-case field name). Measured as written, the name cannot start with `-` or contain whitespace or a control character. `=` stays allowed. |
| `section` | Help-screen section title. Subcommands sharing a section render under their own titled section and are tagged as `<section> commands` in completion. |
| `summary` | One-line synopsis displayed in parent command listings and shell completion. |

Subcommands without an `envprefix` tag inherit their parent's prefix. Set the root command's prefix with `app.EnvPrefix(...)`.

A subcommand's flags read config keys from a section named after the subcommand, nested one level per command. `--concurrency` on `deploy worker` reads `deploy` → `worker` → `concurrency`, which is a `[deploy.worker]` table in TOML. A dotted key such as `deploy.worker.concurrency: 4` in YAML is an unknown key (exit 1). A subcommand's flag never reads a top-level key, even when its `config` tag matches a root flag's key. [Nest subcommand settings](/how-to/manage-config-files/#nest-subcommand-settings) shows the layout.

### Command tree rules

| Situation | Result |
|---|---|
| A flag name, alias, or short rune declared on an ancestor is declared again on a descendant | Schema build fails: `struct Child field Verbose: duplicate flag --verbose`, with a `note: already declared by struct App field Verbose on an ancestor command` line. Sibling commands may share names. |
| A descendant's short rune matches the rune given to `app.HelpShortFlag` or `app.VersionShortFlag` | Schema build fails: `struct Child field Host: built-in --help short flag -h collides with --host`. |
| A branch that doesn't implement `Runner` is invoked with no subcommand | `command "<name>" requires a subcommand` and the command's help screen, exit 2. |
| A branch that implements `Runner` is invoked with no subcommand | The branch's own `Run` executes. |
| A leaf that doesn't implement `Runner` is invoked | `struct <Name>: runner not implemented`, with a `hint: implement conga.Runner: Run(context.Context, *conga.Session) error` line, schema error, exit 1. Its siblings still run. `conga-lint` reports every such leaf. |
| A subcommand off the selected path | Its containers receive no values and its lifecycle hooks don't run. `Command[T].IsSelected()` reports whether a subcommand is on the path. |
| A subcommand whose `feature` expression is false | See [Feature runtime behavior](#feature-runtime-behavior). |

### Implicit subcommands

`implicit:"true"` marks the subcommand that receives tokens no explicit subcommand claims. The examples below use this schema, where `-n` is declared only by `run`:

```go
type CLI struct {
	Exec    conga.Command[RunCmd]     `implicit:"true" name:"run"`
	Install conga.Command[InstallCmd]
}

type RunCmd struct {
	DryRun conga.OptionalFlag[bool] `short:"n"`
	File   conga.RequiredArg[conga.File]
	Args   conga.RawArgs
}
```

#### Schema rules

- The value is a strict boolean, `"true"` or `"false"`. An empty value means `true`.
- A command declares at most one implicit subcommand. A second fails schema build and names the field that declared the first. `conga-lint` reports the same error.
- An implicit subcommand can't carry a `feature` tag. It is entered without being named, so a gate on it would make the parent's operands and flags depend on a feature. Schema build rejects the combination, and `conga-lint` reports the same error. Gate the parent instead, or make the subcommand explicit. A flag declared on an implicit subcommand may still carry `feature`.
- An implicit subcommand may declare its own implicit subcommand.

#### Help rendering

- The parent usage line shows the command token as optional, as in `tool [<command>]`.
- The parent's command listing marks the implicit subcommand `(default)`. Declaration order is unchanged.

#### Selection

A subcommand named explicitly, by name or alias, always takes precedence. Otherwise the implicit subcommand is selected when any of these holds:

- An operand matches no subcommand name or alias. A near-miss of a sibling name is an operand, so no "did you mean ...?" suggestion is offered.
- Operands follow `--`, unless the parent implements `Runner` and declares `DashArgs`, in which case the parent binds them itself.
- A flag declared only by the implicit subtree is supplied. Selection descends through nested implicit subcommands only as deep as those flags require.
- The invocation selects no subcommand and the parent does not implement `Runner`.

A parent that implements `Runner` runs itself when the invocation supplies no operand and no flag declared only by the implicit subtree.

| Invocation | Runs |
|------------|------|
| `tool ./script.ts` | `run`, same as `tool run ./script.ts` |
| `tool -n ./script.ts` | `run` with `-n` set |
| `tool -- -e.ts` | `run` with the file `-e.ts` |
| `tool install` | `install` |
| `tool -n install` | Fails: `unknown flag "-n"` |
| `tool -n` | Fails: `argument <file> is required` |

#### Token order

Routing reads tokens left to right, but a subcommand's value-taking flag may appear before the subcommand name. The run and completion read it once the name selects the command, so `tool --env=prod deploy` binds `env` on `deploy`, exactly as `tool deploy --env=prod` does. The word after a flag that no command on the current path declares routes first. In `tool --env prod` with an implicit subcommand, `prod` is an unmatched operand that selects the implicit subcommand. The subcommand does not declare `--env`, so the run fails with `unknown flag "--env"`. Naming the subcommand first keeps the value off routing. `tool deploy --env prod` binds `prod` to `--env`. Root flags and flags of commands already named may appear on either side of a subcommand name.

#### Built-in requests

`--help`, `--version`, `--why`, and `--completion` never select a subcommand by themselves. A built-in request keeps the parent active unless an operand or child-only flag has already selected the implicit subcommand.

| Invocation | Renders |
|------------|---------|
| `tool --help` | The parent's help |
| `tool --help -- ignored.ts` | The parent's help |
| `tool -n --help` | `run`'s help, same as `tool run --help` |

#### `--version` after selection

The built-in `--version` flag is accepted before the token that selects a subcommand beyond the root, whether a name, alias, operand, or child-only flag selects it. The earliest selecting token's index is the boundary. A `--version` token before it prints the version summary and exits 0, and the selected command's lifecycle hooks and `Run` do not execute unless a user-declared `version` flag on the selected chain shadows the built-in `--version` (see below). A `--version` token at or after the boundary is not the built-in. Without a user-declared `version` flag on the chain, until the subcommand's declared positionals are full it is an unknown flag. After that, a subcommand that declares `RawArgs` receives it as a trailing argument, and a word typed before the subcommand's name never starts `RawArgs`. A built-in `help`, `version`, or `completion` command leaf does not accept it either. `tool --version help`, `tool --version help sub`, `tool --version completion zsh`, and `tool --version version --json` stay `unknown flag "--version"`, exit 2. The short rune assigned with `app.VersionShortFlag` follows the same boundary.

| Invocation | Result |
|------------|--------|
| `tool --version` | Prints the version summary |
| `tool --version run` | Prints the version summary; `run` does not execute |
| `tool --version -n` | Prints the version summary; `run` does not execute |
| `tool --version script.ts` | Prints the version summary; `run` does not execute |
| `tool run --version` | Fails: `unknown flag "--version"` |
| `tool -n --version` | Fails: `unknown flag "--version"`, same as `tool run --version` |
| `tool ./script.ts --version` | `run` receives `--version` in `RawArgs`, same as `tool run ./script.ts --version` |

An implicit subcommand may declare its own `version` flag or claim the `app.VersionShortFlag` rune. The root built-in still decides routing. A bare `tool --version` prints the summary, and an operand after it selects the subcommand, which then binds exactly like the named form. With a value-taking `version` flag on `run`, `tool --version script.ts` behaves like `tool run --version script.ts`, and `script.ts` becomes the flag's value. A user-declared short rune on the selected chain shadows the built-in short rune the same way; a `version` flag with no short rune leaves that rune unknown.

Help and shell completion advertise `--version` only while the invocation resolves to the root command. A bound child-only flag removes it from flag-name candidates.

The design rationale is in [About subcommands and hierarchy](/explanation/subcommands/#implicit-subcommands).

## Config file flags (`ConfigFile`)

| Tag | Meaning |
|-----|---------|
| `aliases` | Comma-separated long-name aliases. Each entry is trimmed and cannot start with `-`, contain whitespace, a control character or `=`. |
| `config` | Only `config:"-"` is accepted, because a config file can't name the config file to load. |
| `deprecated` | Deprecation notice; suppresses flag from completion. |
| `env` | Comma-separated environment variable names. `env:"-"` disables environment binding. |
| `feature` | Feature-gate expression: the config-file flag exists only while the expression is satisfied (see [Feature toggles](#feature-toggles-congafeaturest)). |
| `help` | Help text (default: `Path to config file`, or `Path to config file(s)` when `multi:"true"`). |
| `hidden` | Suppress from help and completion (`hidden` or `hidden:"true"`; `hidden:"false"` keeps it shown, and any other value fails schema build). |
| `multi` | Enable multi-value arity for repeated flags and slice values (`multi` or `multi:"true"`; `multi:"false"` keeps one value, and any other value fails schema build). |
| `name` | Flag name (default: `--config-file`). Measured as written, the name cannot start with `-`, contain whitespace, a control character or `=`. |
| `placeholder` | Value placeholder in help (default: `PATH`). |
| `section` | Help-screen section title. Flags sharing a section render under their own titled section. |
| `sep` | Multi-value flags only: value separator for repeated flags and environment variables (default `","`). `sep:""` and `none`, `off`, `-` disable splitting. An empty or blank flag value and a blank environment variable fail `empty value` (an empty environment variable is unset), and an empty item (`a,`) fails `empty item`. Each path is trimmed. |
| `short` | Single-rune short flag. The value is exactly one rune other than `-`, `=`, whitespace or a control character, measured as written. A present-but-empty `short:""` fails. An absent `short` tag stays allowed. |

The `default` tag is rejected on `ConfigFile` flags. Declare default search paths using [`conga.ConfigPaths(...)` or `conga.ConfigExplicit(...)`](/explanation/config-cascade/).

## Feature toggles (`conga.Features[T]`)

`conga.Features[T]` declares feature toggles on the root command struct. Each exported field of `T` is one feature. A struct embedded in `T` by value adds its exported fields, with no prefix, at any depth. The field name converts to kebab-case (or is overridden with the `name` tag), a `bool` field is an on/off toggle, and an integer field is a leveled toggle where `0` means off and the `enum` tag lists the other levels, each positive.

```go
type Experiments struct {
	GentleForce bool `default:"true" help:"Force all dependent tasks"`
	Syntax      int  `enum:"1,2"     help:"Syntax version (0 = off)"`
}

type CLI struct {
	Features conga.Features[Experiments] `flag:"feature-gates" env:"APP_FEATURES" config:"experiments"`

	Force  conga.OptionalFlag[bool] `feature:"gentle-force"  help:"Force all dependent tasks"`
	V2Only conga.OptionalFlag[bool] `feature:"syntax"        help:"Syntax v2 configuration"`
	Legacy conga.OptionalFlag[bool] `feature:"!gentle-force" help:"Legacy force behavior"`

	Admin conga.Command[AdminCmd] `feature:"gentle-force" summary:"Admin operations"`
}

func (c *CLI) Run(ctx context.Context, session *conga.Session) error {
	if c.Features.Get().GentleForce {
		// ...
	}

	return nil
}
```

Declare the container once, on the root command struct, and call `app.EnableFeatures()` on the application builder to activate feature resolution. Without the builder call, schema build rejects the container and every `feature` tag. The `feature` tag is accepted on `OptionalFlag`, `Counter`, `Command[T]`, and `ConfigFile` fields. `RequiredFlag` rejects it because a required input cannot be absent. See [How to gate features](/how-to/gate-behind-features/).

### Feature container tags

| Tag | Meaning |
|-----|---------|
| `flag` | Name of the synthesized CLI map flag carrying `name=value` pairs, for example `--feature-gates gentle-force=true`. The trimmed value, when it names a flag, cannot start with `-`, contain whitespace, a control character or `=`. Omitting the tag, `flag:""`, and `flag:"-"` give the container no command-line flag. |
| `env` | Comma-separated environment variable names carrying the same `name=value` pairs. This is the combined-map variable shape, and it cannot be combined with `envprefix` or with `env` tags on feature fields. |
| `envprefix` | Per-feature env prefix: each feature field binds `<PREFIX>_<UPPER_SNAKE(feature name)>` unless the field overrides it with its own `env` tag. This is the per-feature variable shape, and it cannot be combined with `env`. |
| `config` | Config section name holding the `name=value` pairs. |
| `sep` | Pair separator inside one map value (default `","`). An empty value (`--feature-gates=`) and an empty pair (`http3=true,`) fail with `empty value` and `empty item`. A pair without a key (`--feature-gates =true`) fails `empty key in key-value pair "=true" for flag --feature-gates`. |
| `help` | Help text for the synthesized flag. Defaults to `Enable or disable features (name=value)`; the root help screen's [Features section](/how-to/gate-behind-features/#declare-the-features) lists every feature, and `{{enum}}` (declared feature names) and `{{env}}` (the container's combined-map environment variable names) can be inlined, suppressing the matching bracket hint. `{{env}}` requires an `env` tag. A container whose only environment variables come from `envprefix` or field `env` tags rejects it at schema build. Other help variables are rejected. |
| `enumhint` | Set to `-` to suppress the synthesized flag's `[enum: ...]` help hint. Redundant, and rejected, when the `help` tag already references `{{enum}}`. |

A container that declares neither `env` nor `envprefix` binds no environment variable at all, which is equivalent to `env:"-"`. The application-level `EnvPrefix(...)` never reaches features. It applies to normal flags only.

### Feature field tags

| Tag | Meaning |
|-----|---------|
| `name` | Feature name override (default: kebab-case of the field name). |
| `help` | Feature description shown in the root help screen's Features section and in completion candidate descriptions. |
| `stage` | Feature maturity: `alpha`, `beta`, `ga`, or `deprecated`. Optional, but all-or-nothing. When any feature field declares a stage, every field must. Features staged `ga` or `deprecated` are omitted from the Features section. |
| `default` | Base value when no source sets the key. Integer defaults must be a declared level. `0` is valid and means off. |
| `enum` | Integer features only: comma-separated positive levels, required on every integer feature. `0` is reserved for off, and the tag rejects it and any negative level. |
| `env` | Comma-separated environment variable names binding this feature individually (first set wins; an empty value is unset). `env:"-"` excludes the field from the environment source. Valid only when the container does not declare `env` (the combined-map variable); under a container `envprefix`, the tag overrides the derived variable name. |

Environment variables are validated for collisions at schema build. Two feature fields resolving to the same variable (explicitly or through prefix derivation), or a feature variable a flag also binds, fail schema build.

### Feature expressions

A `feature` tag holds a comma-separated conjunction of terms. Each term is a feature name, optionally prefixed with `!` to negate it. The expression is satisfied when every term holds:

| Expression | Satisfied when |
|------------|----------------|
| `http3` | `http3` is on. |
| `!strict-tls` | `strict-tls` is off. |
| `http3,!strict-tls` | `http3` is on and `strict-tls` is off. |

A `bool` feature is on when its value is `true`. An integer feature is on at any positive level, and expressions cannot test for a specific level.

An error for a member whose expression does not hold describes the expression in words, for example `flag --allow-insecure requires feature "strict-tls" to be off` or `requires feature "http3" on and "strict-tls" off`.

### Feature value resolution

Feature names are kebab-cased. On the command line and in the environment, a key may use any spelling of a declared name (kebab-case, snake_case, or camelCase). Keys are canonicalized before the merge, so two spellings of one name from different sources resolve by source precedence. A config section takes the feature name spelled in the app's key casing (`gentle_force` under `SnakeCase`), and another spelling is an unknown key (exit 1).

Every source contributes `name=value` pairs, merged key by key. The command line beats the environment, which beats the config file, which beats the field's `default` tag. A source changes only the keys it names, so unlisted features keep their lower-source values. The container's `Source()` reports the highest source that contributed a key. See [About value precedence](/explanation/value-precedence/).

### Feature runtime behavior

Inactive gated flags and subcommands are left out of `--help`, `--why`, and shell completion.

CONGA checks the gate of a subcommand just before it would run a [`Bootstrap`](/how-to/load-domain-documents/) hook at or below that subcommand. The check uses the defaults, config files, the documents and `.env` files of the hooks above, the environment, and the command line. When the gate is off, that hook and every hook below it are skipped, while the hooks above it run. A command's own hook therefore can't turn its gate on. A hook that turns its own gate off runs, and the command is then rejected.

The check also runs when some input is wrong, and the run still fails on the error as usual. An invalid feature value is ignored, and so is an unknown feature name on the command line or in the environment. When any config file does not load, for example because of a syntax error, an unknown key, or an unknown feature name, CONGA uses no values from config files, including the files that did load. A document supplied by a hook above still counts. When a `ConfigDocument` does not load, CONGA uses no config values at all, so only the defaults, the environment, and the command line decide the gate. Flags tagged `bootstrap:"true"` bind before any hook, so a bad value for one on a gated-off command is reported as a value error.

Input that cannot be applied fails by source:

| Input | Command line | Environment | Config file |
|---|---|---|---|
| Gated flag or subcommand whose expression does not hold | Usage error (exit 2) | Ignored | Error (exit 1), or ignored when the command line or environment set a feature that makes the expression false |
| Unknown feature name | Usage error (exit 2), with suggestion | Error (exit 1), naming the variable, with suggestion | Error (exit 1), naming the file and section, with a suggestion in the app's key casing |
| Invalid feature value (not `true`/`false`, or a level not in `enum`) | Usage error (exit 2) | Error (exit 1), naming the variable | Error (exit 1), naming the config key |

When a config file or `ConfigDocument` does not load, or `Bootstrap` fails, `--help`, `--why`, `--completion`, and the `help`, `version`, and `completion` commands skip the check for a gated flag or subcommand. For a gated-off command, or a command below it, `--help` then also shows the gated flags and subcommands declared inside the gated-off command. When a config file does not load, the `--why` report also shows those flags. A config value that fails to parse leaves the check in place. A lone `--version`, and the `version` command without `--help` or `--why`, never check gated flags.

Only environment variables that bind *gated flags* are ignored when inactive, so ambient variables never break a run they do not control. Feature variables (from `env` or `envprefix`) are always validated. See [Errors and exit codes](/reference/errors/).

## Trailing arguments (`DashArgs`, `RawArgs`)

`DashArgs` and `RawArgs` accept:

| Tag | Meaning |
|-----|---------|
| `name` | Placeholder name in usage syntax. |
| `help` | Description of the collected words, listed under Arguments by the `name` placeholder. No help variable applies. |
| `predictor` | Completion candidates for the collected words, using the same vocabulary as flags and positional arguments (`file`, `file:*.yml`, `dir`, `exec`, `symlink`, `none`, or a registered custom name). |

An untagged collector offers no completion candidates, because the collected words are opaque forwarded arguments. `DashArgs` candidates cover the words after `--`, and `RawArgs` candidates cover the words captured once raw mode begins (the first overflowing positional or unknown flag after every declared required positional is filled). A word typed before the command's name never starts `RawArgs`. Forwarded words never reuse a declared positional argument's predictor, and they do not suppress previously forwarded values.

`RawArgs` starts collecting once every declared positional argument is filled, at the first word that is a further positional word or a flag the command doesn't declare. From that word on it collects every word as typed, flags included. Words before it are parsed normally, so a declared flag right after the required arguments still binds. A subcommand's flags can come before its name, but a word typed before the last command name on the line never starts collection. When the line names no command, an implicit command can collect from the first word that qualifies.

`RawArgs` is a leaf-only collector. It cannot be combined with subcommands, and every positional argument declared before it must be required and scalar. Use `DashArgs` when the command also declares subcommands. No word after `--` selects a subcommand, whether or not the command declares `DashArgs`. On a branch without one, `tool -- deploy` fails with `unexpected argument "deploy"` (exit 2). Completion follows the same boundary and offers no subcommand names after `--`. A non-runnable branch cannot execute, so its `DashArgs` only binds on an invocation that then fails the runner contract. When the branch has an implicit child, terminal routing forwards `--` operands to that child instead. Schema build and `conga-lint` reject the ambiguous combinations.

## Domain-type tags

Domain types can register custom tags they accept by implementing `conga.TagSpecProvider`. To create custom tagged types, see [How to add custom flag types](/how-to/add-custom-flag-types/).

The built-in filesystem domain types register these tags:

### `conga.File`

| Tag | Meaning |
|-----|---------|
| `executable` | Path must be an executable regular file. At parse time a bare name resolves via `$PATH`, and a path with a separator, including `./name`, resolves against the working directory. Either way the value is an absolute path. Completes from `$PATH`, or at the typed path when the word has a separator (or on Windows a drive such as `C:`). Mutually exclusive with `existing`, `stdin`, `stdout`, `symlink`, and `glob`. |
| `existing` | Path must exist and be a regular file. Mutually exclusive with `stdout`, `executable`, and `symlink`. |
| `glob` | Comma-separated glob patterns filtering completion candidates (e.g. `glob:"*.yaml,Makefile"`). Patterns match entry names; malformed patterns and patterns containing path separators fail at schema build. Mutually exclusive with `executable` and `symlink`. |
| `stdin` | `"-"` reads standard input. Mutually exclusive with `stdout`, `executable`, and `symlink`. |
| `stdout` | `"-"` writes standard output. Mutually exclusive with `stdin`, `existing`, `executable`, and `symlink`. |
| `symlink` | Path must be a symbolic link. Completes as symlinks. Mutually exclusive with `existing`, `stdin`, `stdout`, `executable`, and `glob`. |

The `executable` and `symlink` capabilities are complete value kinds. They exclude each other and every other capability tag, so a field declares exactly one.

### `conga.Dir`

| Tag | Meaning |
|-----|---------|
| `existing` | Path must exist and be a directory. |

### `conga.FileContent`

| Tag | Meaning |
|-----|---------|
| `stdin` | `"-"` reads standard input. Without the tag, `"-"` is rejected. |

### `conga.ByteSize`

| Tag | Meaning |
|-----|---------|
| `units` | Accepted unit families: `binary` (IEC `KiB`…`EiB`), `decimal` (SI `kB`…`EB`), or `both` (default). A parsed unit outside the allowed family is a coercion error. Exact byte counts (`B` suffix or bare) are family-neutral and accepted by both. |
| `display` | Render family: `binary`, `decimal`, or `input` (default, echo the entered unit family). |

```go
type CLI struct {
	Input  conga.OptionalFlag[conga.File] `existing:"true" stdin:"true"`
	Output conga.OptionalFlag[conga.File] `stdout:"true"`
	Work   conga.OptionalFlag[conga.Dir]  `existing:"true"`
}
```

Tag values are strict booleans (`"true"` or `"false"`). Runtime validation behavior and the full interface catalog are in [Domain types](/reference/domain-types/).

## Allowed foreign tags

These tags are recognized as external and pass validation silently:

`json`, `yaml`, `yml`, `toml`, `hcl`, `xml`, `mapstructure`, `envconfig`, `validate`, `binding`, `gorm`, `db`, `doc`, `example`, `description`

Register additional allowed tags at runtime with `app.AllowTags(...)`:

```go
app.AllowTags("protobuf", "storm")
```

Any other unknown tag triggers a schema error with a closest-match suggestion. Registered keys are matched exactly, so a misspelling of a registered key is still rejected.

## Bounds syntax

The `range`, `len`, and `items` tags accept these formats:

| Form | Meaning |
|------|---------|
| `"1..100"` | Inclusive minimum and maximum. |
| `"..100"` | Maximum only. |
| `"1.."` | Minimum only. |
| `"5"` | Exact value. |

Applicability rules:

| Tag | Applicable types | Validation |
|-----|------------------|------------|
| `range` | Numeric types (`int*`, `uint*` except `uintptr`, `float*`), `time.Duration`, and domain types implementing `encoding.TextUnmarshaler` with an ordered projection (`Bytes() int64` or numeric underlying kind). | Bounds of a numeric type parse at the field's width, so a bound the type cannot hold fails schema build (`range max bound "300" is out of range for int8`, and `range min bound "-1" is not a valid uint16`). The message names the underlying basic type (`uint16` for `type Port uint16`). Bounds of a text type parse using the type's own unmarshaler (e.g. `ByteSize` accepts `range:"1MiB..1GiB"`), under the field's declared tags, so a decimal bound on a `units:"binary"` field fails at schema build. A text bound that its parser reports as out of range (an error that unwraps to `strconv.ErrRange`) fails as out of range. The limit shows as a note when the parser supplies one, as `ByteSize` and `time.Duration` do (`byte size max bound "99999999PB" is out of range` with `note: max 9223372036854775807B (under 8EiB)`, `duration max bound "9999999999h" is out of range` with `note: max 2562047h47m16.854775807s`, or `note: min -2562047h47m16.854775808s` for a negative bound). Pointer element types and unprojected types are rejected. `NaN` is outside every range. A `NaN` bound fails schema build with `range min bound "NaN" is not a number` (or the max-side equivalent) when the bound parses to `NaN`. `conga.ByteSize` and `time.Duration` reject `NaN` with their own invalid-bound message. |
| `len` | Strings and slices (each element). | Counts runes. On a slice, each element must satisfy the bound. A bound beyond `int` fails with `len max bound "99999999999999999999" is out of range for int`. |
| `items` | Slices and maps. | Asserts element count. A bound beyond `int` fails the same way. |

## Integer syntax

Integer values share one syntax wherever CONGA reads them: flag and argument values from the command line, environment variables, and config-file strings, `default` tags, `enum` values, `range`, `len`, and `items` bounds, feature levels, counter values from the environment or a config file, `network.Port`, `network.HTTPStatus`, `system.PID`, signal numbers (`system.Signal` and `syscall.Signal` via `system.RegisterSignal`), and `conga.ByteSize` bare counts.

| Form | Examples | Value |
|------|----------|-------|
| Decimal | `493`, `-16`, `+5` | 493, -16, 5 |
| Hexadecimal | `0x1ed`, `0X1ED` | 493 |
| Octal | `0o755`, `0O755` | 493 |
| Binary | `0b111101101`, `0B111101101` | 493 |

A sign goes before the prefix (`-0x10` is -16), and only signed types accept one. `0` and `-0` are zero. A decimal value that starts with a zero, such as `0755`, is rejected because some tools read it as octal and others as decimal. The `note:` line names the accepted base prefixes:

```text no-copy
invalid unsigned integer value "0755" for flag --mode
  note: a leading zero is only valid as part of a base prefix (0b, 0o, 0x)
```

Underscore digit separators (`1_000`) are rejected.

### Values outside the field's type

A value that does not fit the field's integer type fails as out of range and states the interval the type allows, in the grammar of a `range` violation. The value prints in decimal, or as typed when it does not fit 64 bits. A named type such as `type Port uint16` reports the interval of its underlying kind:

```text no-copy
value 300 is out of range [-128..127] for flag --level
value 70000 is out of range [0..65535] for flag --port
```

When the field carries an `enum` or `range` tag, the error is that tag's violation instead, with `enum` checked before `range`. An `enum` violation lists the accepted values and quotes the input as typed (`invalid value "0x12C" for flag --pick`). A `range` violation names the interval that both the tag and the type allow. A two-sided tag reports its own interval (`[0..10]`), and a one-sided tag takes the type's limit on its open side (`int8` with `range:"0.."` reports `[0..127]`, and with `range:"..10"` it reports `[-128..10]`). A value that fits the type but breaks a one-sided tag keeps `must be >= 0`. A `RegisterType` parser or a `TextUnmarshaler` on a numeric kind keeps its own error. A float outside its type reports the basic type (`value "1e39" is out of range for float32 for flag --ratio`).

A `Counter` read from an environment variable or a config file follows the same rule with the interval `[0..9223372036854775807]` (`2147483647` on a 32-bit platform). The error unwraps to `strconv.ErrRange`. With a `range` tag on the counter, the error is that tag's violation, which has no cause.

Tags use the same syntax and fail schema build when a value is invalid. A `range`, `len`, or `items` bound or an `enum` value with a leading zero fails, and so does an `enum` value that is not an integer or does not fit the field's type. `enum` values compare as numbers, so `enum:"0x10,20"` accepts `16`, `0x10`, and `0o20`. Help and completion show the values as the tag spells them (`[enum: 0x10, 20]`). A feature's levels appear in decimal in help, completion, and error messages, whatever spelling its `enum` tag uses, so `enum:"0x2,3"` shows `[levels: 0, 2, 3]`.

The syntax covers fields whose value type has an integer kind and no parser of its own. A type with an `UnmarshalText` method or a parser registered through `app.RegisterType` reads its own syntax, and so do its `enum` values. `network.Port`, `network.HTTPStatus`, `system.PID`, signal numbers (`system.Signal` and `syscall.Signal` via `system.RegisterSignal`), and `conga.ByteSize` bare counts also parse their integer values with this syntax. `time.Duration` and `conga.ByteSize` values with a unit use their own grammars.

## Predictors

The `predictor:"..."` tag sets completion behavior:

| Value | Meaning |
|-------|---------|
| `file` | File completion. |
| `file:*.ext` | File completion filtered by comma-separated patterns (e.g. `file:*.go,*.mod`). |
| `dir` | Directory completion. |
| `exec` / `executable` | Executable completion from `$PATH`, or at the typed path when the word has a separator (or on Windows a drive such as `C:`). |
| `symlink` / `symlinks` | Symlink completion. |
| `none` / `off` | Disable completion for the field. |
| `<name>` | Custom predictor registered via `app.Predictor(name, action)`. |

On a map field, the path predictors (`file`, `dir`, `exec`, `symlink`) complete the value after `key=`. A custom predictor completes the whole `key=value` entry.

## Examples

```go
type Deploy struct {
	Replicas conga.RequiredFlag[int]           `range:"1..100" help:"Number of replicas"`
	Image    conga.RequiredFlag[string]        `placeholder:"IMAGE" help:"Container image"`
	Tag      conga.OptionalFlag[string]        `enum:"latest,stable,canary" default:"latest"`
	Files    conga.OptionalFlag[[]string]      `sep:";" items:"1..5" predictor:"file"`
	Verbose  conga.Counter                     `short:"v" help:"Increase verbosity"`
	Timeout  conga.OptionalFlag[time.Duration] `range:"100ms..5s" default:"1s"`
	Color    conga.OptionalFlag[bool]          `negatable:"true" default:"true"`
	Region   conga.OptionalFlag[string]        `env:"AWS_REGION" config:"aws_region"`
	DryRun   conga.OptionalFlag[bool]          `xor:"mode"`
	Force    conga.OptionalFlag[bool]          `xor:"mode"`
	JSON     conga.OptionalFlag[bool]          `oneof:"format"`
	YAML     conga.OptionalFlag[bool]          `oneof:"format"`
}

type Root struct {
	Deploy conga.Command[Deploy] `summary:"Deploy the application"`
	Config conga.ConfigFile      `short:"c"`
}
```
