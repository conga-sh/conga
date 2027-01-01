# CONGA Examples

Runnable examples for the CONGA CLI framework. Each numbered directory is a
self-contained, runnable program with its own `README.md` and an end-to-end
testscript suite in `testdata/` that also serves as executable documentation.
The tour ends with `99-kitchen-sink`, the exhaustive reference.

Run any example directly:

```sh
go run ./_examples/08-subcommands-basic create web-api -i redis:7 -r 3
```

Run every example's test suite (the `task` shortcut for
`go test ./_examples/[0-9]* ./_examples/internal/...`):

```sh
task test:examples
```

## The tour

| # | Example | What it teaches |
|---|---------|-----------------|
| 01 | [01-minimal-hello](01-minimal-hello/) | Minimal single-command app: `OptionalFlag[T]`, defaults, short flags, `--help` |
| 02 | [02-flag-primitives](02-flag-primitives/) | Primitive types, `time.Duration`, `conga.Counter` clustering (`-vvv`), aliases, flag sections, hidden flags, coercion errors |
| 03 | [03-negatable-and-maps](03-negatable-and-maps/) | Negatable booleans (`--[no-]color`, last-flag-wins), native `map[K]V` key-value flags with `items` bounds, slice separators (`sep:"none"`, `sep:";"`) |
| 04 | [04-positional-args](04-positional-args/) | `RequiredArg[T]`, `OptionalArg[T]`, trailing positional slices, `GetOr` fallbacks |
| 05 | [05-domain-types](05-domain-types/) | `File` with `existing`/`stdin`/`stdout`/`symlink`/`glob` tags, `Dir`, `ByteSize`, `FileContent`, custom `TextUnmarshaler` + `SelfValidator` domain types (including custom map types); domain types earn file/dir/symlink completion for free |
| 06 | [06-flag-constraints](06-flag-constraints/) | `xor`, `and`, `conga.RequiredFlag`, `range` (int, duration, byte size), `len`, `items`, `enum`; full-help rendering on usage errors; exit code 2 |
| 07 | [07-dynamic-validation](07-dynamic-validation/) | The `conga.Validator` interface for cross-field semantic validation before any hook runs |
| 08 | [08-subcommands-basic](08-subcommands-basic/) | `Command[T]` routing, command aliases, command sections, hidden commands, did-you-mean suggestions |
| 09 | [09-deep-hierarchy-context](09-deep-hierarchy-context/) | Deep nesting with `session.Root`, root-down `Command[T].Get()` traversal, `session.Path()`, `session.Name()`; per-command `envprefix` tags (inheritance and override) |
| 10 | [10-builtins-help-version](10-builtins-help-version/) | Opt-in `conga.HelpCommand` / `conga.VersionCommand` subcommands vs `--help` / `--version` flags; `Examples`/`HelpFooter` builders and the `Description()`/`Examples()` subcommand methods |
| 11 | [11-trailing-args-forwarding](11-trailing-args-forwarding/) | `conga.DashArgs` (`--` forwarding, go-test style) vs `conga.RawArgs` (bare forwarding, docker style) |
| 12 | [12-lifecycle-hooks](12-lifecycle-hooks/) | `PreRun` → `Run` → `PostRun` → `Finally` ordering, error short-circuiting, guaranteed teardown, exit code 1 on runtime errors |
| 13 | [13-twelve-factor-precedence](13-twelve-factor-precedence/) | The 4-tier precedence ladder (CLI > env > config > default), `EnvPrefix`, `env:"-"`, `placeholder`, `config:"-"`, and the `--why` provenance report |
| 14 | [14-multiformat-and-dotenv](14-multiformat-and-dotenv/) | `.env` + `.env.local` loading (expansion, quotes), JSON/TOML/YAML/HCL decoders, strict validation with typo hints, and the `--why` provenance report |
| 15 | [15-cascading-searchpaths](15-cascading-searchpaths/) | `app.ConfigOptions(conga.ConfigCascading())` system→user→local merging, partial cascades, explicit `-c` override, and the `--why` provenance report |
| 16 | [16-help-variables](16-help-variables/) | `{{...}}` help variables: inline a declared constraint into the help text instead of the automatic bracket hint, including `{{default}}` value-slot suppression and escaping a literal `{{` |
| 17 | [17-config-profiles](17-config-profiles/) | `conga.ConfigFile` with `multi:"true"` multi-file configuration merging (base + profiles, repeatable and comma-list forms) and the `--why` provenance report |
| 18 | [18-config-searchpaths](18-config-searchpaths/) | `app.ConfigOptions(conga.ConfigPaths(...))` single-file mode where first existing file wins, and the `--why` provenance report |
| 19 | [19-shell-completion](19-shell-completion/) | Shell completion in both wiring styles: self-completing domain types (`conga.Predictable`, `FileFilterable`, `conga.File`, `conga.Dir`) on `deploy`, the predictor registry (`app.Predictor`, `predictor:"..."` tags) on `exec`, and the full predict SDK playground (every constructor and combinator) on `logs` |
| 20 | [20-modular-predictors](20-modular-predictors/) | Nested command grouping with the modular domain types: `system.*` (`User`, `Group`, `Process`, `PID`, `Signal`, `EnvVar`, `Locale`) and `network.*` (`NetInterface`, `Host`, `Port`, `HTTPStatus`, `MIMEType`, `HTTPMethod`) |
| 21 | [21-pluggable-types](21-pluggable-types/) | Pluggable type parsers: standard library types (`*time.Location`, `syscall.Signal`) via `app.Use` bindings (`timezone.RegisterLocation`, `system.RegisterSignal`), and `app.RegisterType` + `WithPredictor` for foreign types |
| 22 | [22-app-deprecation](22-app-deprecation/) | Whole-command deprecation: `app.Deprecated()` prints a warning when the root or a subcommand runs, and a banner above every help screen |
| 23 | [23-member-deprecation](23-member-deprecation/) | Member deprecation: `deprecated:"..."` struct tags for flags and subcommands, exclusion from completion |
| 24 | [24-flat-completion-flag](24-flat-completion-flag/) | Flat CLI opting into `EnableCompletion()`: uses the `--completion <shell>` flag; `--help` omits the `Commands:` section |
| 25 | [25-flat-completion-subcommand](25-flat-completion-subcommand/) | Flat CLI opting into `conga.CompletionCommand`: generates the `completion` subcommand and omits the `--completion` flag |
| 26 | [26-library-embedding](26-library-embedding/) | Embedding CONGA as a library: `App.Args`, injected `Stdin`/`Stdout`/`Stderr` streams, `RunContext`, typed errors + `*conga.UsageError`, custom `Exit` handler, `UsageOnError(UsageSilence)`, `DisableHelpFlag`/`DisableVersionFlag` |
| 27 | [27-strict-tag-validation](27-strict-tag-validation/) | `app.AllowTags(...)` for schemas carrying third-party struct tags (`validate:"..."`, `db:"..."`) alongside CONGA's own |
| 28 | [28-explicit-config-file](28-explicit-config-file/) | `app.ConfigOptions(conga.ConfigExplicit(...))`: one programmatic fatal-if-missing config file that only an explicit `--config-file` overrides, and the `--why` provenance report |
| 29 | [29-feature-toggles](29-feature-toggles/) | Feature toggles: the `feature:"..."` tag gating flags and whole commands, declared once as a `conga.Features[T]` field on the root and activated through `default`/`config`/`env`/`flag` tags (`--feature-gates name=value`); inactive members are pruned from `--help`, `--why`, and completion, rejected at parse time (exit 2), and read typed through `Features.Get()` |
| 30 | [30-bootstrapper](30-bootstrapper/) | a `conga.Bootstrapper` for flag-selected files: `bootstrapper` tags `-f`/`--pipeline` with `bootstrap:"true"`, so they bind in the early bootstrap pass before config resolution; `Bootstrap` reads the pipeline files, keeps `pipelines` as domain data (merging `steps`/`needs` lists the config tiers never merge), and contributes `parallelism`/`log_level`/`env` to the config tier via `b.SetConfig` with per-key `--why` origins (exit 1 on bootstrap failures) |
| 31 | [31-oneof-groups](31-oneof-groups/) | Exactly-one `oneof:"group"` groups: absent and duplicate selections both exit 2, the usage synopsis renders `(--input-file=PATH \| --input-url=URL)`, and the selected source runs normally |
| 32 | [32-implicit-command](32-implicit-command/) | Bun-style implicit execution: `implicit:"true"` routes `implicit-command ./script.ts` to the `run` subcommand, selects it from child-only flags like `implicit-command -n`, keeps `implicit-command run ./script.ts` equivalent, marks the row `(default)` in help without reordering commands, accepts `--version` before a command is selected (after a command is selected, `--version` is never a built-in: an unknown flag before the raw-args fallback, a forwarded raw argument after the operand), and leaves explicit siblings like `install` authoritative |
| 99 | [99-kitchen-sink](99-kitchen-sink/) | The exhaustive reference: every primitive width plus the filesystem and value domain types (`File`, `Dir`, `ByteSize`, `time.Duration`, `url.URL`, maps), all four decoder formats over descriptive nested subcommands, config-key remap, map encodings, deep nested sections, `Changed()`/`Source()` provenance, `AllowTags` for third-party struct tags, and the `--why` provenance report. The `configs/` directory doubles as browsable documentation — run it with `--config-file configs/config.toml` |

## Shared helpers

- `internal/inspector` — renders the resolved configuration of the entire
  active command chain, from root down to the leaf: a rounded-box title with
  the command path, one section per command (siblings marked `▸ selected`),
  and per-field rows with value and origin badges (`● cli`, `● env VAR`,
  `● config FILE`, `· default`, `○ unset`). Colour is enabled on terminals and
  honours `NO_COLOR`, `CLICOLOR=0`, and `CONGA_COLOR`, which forces colour on
  (`1`/`true`) or off (`0`/`false`) and outranks the other two. Used by every
  example except `01-minimal-hello` and `26-library-embedding` so you can
  *see* the precedence engine at work.
- `internal/testutil` — shared testscript commands (`exit-status` for the
  exit-code contract, `copy-fixture` for materialising package-relative
  fixture files) used by the example test suites.

## Exit-code contract

CONGA distinguishes failure classes, and the examples assert it:

| Code | Meaning |
|------|---------|
| 0 | Success, or `--help` / `--version` |
| 1 | Runtime failure returned from `Run`, and config-file read/parse failures |
| 2 | Input/usage error: unknown flags, coercion failures, constraint violations |
