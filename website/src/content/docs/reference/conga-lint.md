---
title: conga-lint
description: Static schema analyzer checks, discovery contract, and flags.
---

`conga-lint` mirrors CONGA's runtime schema contracts against Go AST and type information, catching schema errors, tag typos, and invalid hierarchies before binaries are built or run. [How to lint schemas](/how-to/lint-schemas/) covers installing and running it in CI.

## Checks

Each check reports the same mistake that the program reports at startup:

| Check | Runtime contract mirrored |
|-------|---------------------------|
| Leaf command Runner enforcement | A command struct without `Command[T]` fields must implement `Run(context.Context, *conga.Session) error`; without it, the command fails when invoked. |
| Container placement | The runtime rejection of a container that can't bind: an unexported container field, an exported pointer to a container, a named struct field that holds containers (unless its type holds exactly one, reached through embedded fields only), and a struct with containers embedded through a pointer. |
| Pointer-receiver lifecycle hooks | Command structs implementing `Bootstrapper`, `Validator`, `PreRunner`, `Runner`, `PostRunner`, or `Finalizer` on their value type fail schema build. `conga-lint` pinpoints the exact cause: a value receiver (`must use a pointer receiver`, with `note: declared on embedded T` when promoted from a value-embedded type), an embedded pointer mixin (`cannot be promoted from embedded pointer *Base`), or an embedded interface (`cannot be promoted from embedded interface Runner`). Value-embedded mixins with pointer-receiver hooks stay allowed. |
| Branch/leaf separation | The runtime schema rule that a command declaring positional arguments cannot also declare `Command[T]` subcommands; declared built-in help, version, and completion command fields do not count as branching. |
| RawArgs boundary | The runtime schema rule that `RawArgs` cannot coexist with any command field (user subcommands or declared built-in help, version, and completion commands) and that every positional argument before it is a required scalar. |
| Duplicate containers | The runtime rejection of a second `DashArgs`, `RawArgs`, `ConfigFile`, or `Features` field on one command struct, naming the first declaration. |
| Struct tag validation | Tag syntax, `required:"true"` rejection, `negatable` on a non-boolean flag, `help` on `Command[T]`, predictor vocabulary, `range`/`len`/`items` bounds, `enum` on path fields, `enum`/`range`/`len` on maps and non-string map keys, unregistered `predictor:"..."` names, `enumhint:"-"` usage, whitespace-padded `section` values, and unknown or undeclared `{{...}}` help variables. |
| Plain `[]byte` rejection | Flags a flag, positional argument, slice element, or map value whose type is an unnamed `[]byte` / `[]uint8` or a named `[]byte` without `encoding.TextUnmarshaler` (`unsupported type []byte`, `unsupported element type []byte`, or `unsupported map value type []byte`), with the `note:` explaining the ambiguity and a `hint:` naming `conga.Bytes`, `encoded.Hex`, `encoded.Base64`, `conga.FileContent`, `encoding.TextUnmarshaler`, or a named `uint8` element type. |
| Trailing-collector predictor | The predictor tag contract on `DashArgs`/`RawArgs`: the explicit tag only (no type inference), the same vocabulary as flags and positional arguments, and an absent tag means the `none` predictor. |
| Flag tag guards | Empty or whitespace-padded `xor`/`and`/`oneof` group names; `default` or `enum` on `Counter`; `xor`/`oneof`/`deprecated`/`default` on `RequiredFlag`; `default` on `oneof` members; two `oneof` or `xor` members sharing an `and` group; a one-member `xor` or `and` group; and a one-member `oneof` group unless its sole member is a `Counter`. |
| Plain-field tag rejection | CONGA tags on an exported non-container field of a command struct, or on an embedded field of a command struct whose fields CONGA reads, are rejected. Plain fields inside a struct embedded in a command struct get no tag check. `app.AllowTags(...)` accepts the listed keys. Ambiguous AllowTags evidence suppresses the diagnostic. |
| Feature schema checks | The `conga.Features[T]` contract: root-only single declaration, feature-tag syntax on flags, subcommands, and config-file flags, `feature` rejected on `RequiredFlag`, exported fields of `T` and of structs embedded in `T` by value (rejecting embedded struct pointers and CONGA tags on the embedded field), feature-field type and tag vocabulary (including per-feature `env` tags), `stage` tag validity (`alpha`, `beta`, `ga`, `deprecated`) and the all-or-nothing stage rule, duplicate normalized feature names, integer feature positive `enum` levels, the exclusive `env`/`envprefix` container variable shapes, and environment variable collision validation. |
| Opt-in subsystem guards | Flags `conga.Features[T]` or `feature:"..."` tags when `app.EnableFeatures()` is missing, and completion features when `app.EnableCompletion()` is missing. |
| `Session.Root[T]` type safety | Flags calls to `session.Root[T]()` where the type argument `T` does not match the root application struct type passed to `conga.New`. |
| `ConfigExplicit` exclusivity | Flags builder calls combining `conga.ConfigExplicit(...)` with `conga.ConfigPaths(...)` or `conga.ConfigCascading()`. |
| `bootstrap` tag validation | Flags fields carrying `bootstrap` when neither the declaring command nor an ancestor implements `conga.Bootstrapper`, flags combining `bootstrap` with `feature`, and fields carrying `bootstrap` on unsupported types (structs, pointers, interfaces). |
| Synthesized feature flag shadowing | The `flag:"..."` name installed for a CLI-exposed `Features[T]` container joins the ancestor shadow map, so a descendant flag cannot redeclare it. |
| Version command flag shadowing | The built-in version command's `--json` selector joins the ancestor shadow map, so an ancestor `--json` flag is rejected with `duplicate flag --json` and `note: already declared by ...; the built-in version command owns --json`. |
| Implicit command uniqueness | The runtime schema rule that a command declares at most one `implicit:"true"` subcommand; the diagnostic names the field that declared the first. |
| Implicit command gates | The runtime schema rule that an `implicit:"true"` subcommand can't carry a `feature` tag. Gating its parent, or a flag it declares, stays legal. |
| Ancestor flag shadowing | The runtime duplicate-flag rule: a flag name, alias, or short rune declared on an ancestor cannot be redeclared on any descendant command. The diagnostic names the struct and field on both sides, built by the same function as the runtime error. |
| Flag, short, and subcommand name validation | The runtime rejection of a flag name or alias starting with `-` or containing whitespace, a control character or `=` (`invalid flag name "foo bar"`, with `note: a flag name cannot start with "-", contain whitespace, a control character or "="`). A `short` that is not exactly one character other than `-`, `=`, whitespace or a control character, including a present-but-empty `short:""`, is rejected too (`invalid short flag "ab"`, with `note: a short flag is one character other than "-", "=", whitespace or a control character`). So is a subcommand name or alias starting with `-` or containing whitespace or a control character. `=` stays allowed in subcommand names and aliases. Name and short values are measured as written. Alias entries and the `Features` container's `flag` value are trimmed before the check. Upper case in a flag name stays allowed. The check also covers the config-file flag's tags and the `Features` container's `flag` value. |
| Negated flag reservation | A negatable boolean flag reserves `no-<name>` and the `no-` form of each alias, on the same command and across ancestors in either declaration order, including hidden and feature-gated literal `no-` flags. A collision reports `duplicate flag --no-color`, with a `note: already declared by field Color as the negation of --color` line. `negatable:"false"` reserves nothing. |
| Built-in short collisions | The runtime rejection of a user-declared `short` that claims the rune assigned with `app.HelpShortFlag(...)` (every command offering help) or `app.VersionShortFlag(...)` (root only), and of assigning the same rune to both built-ins. A disabled built-in leaves its rune free; non-constant runes suppress the check. |
| Cascading guard | The schema rejection of `conga.ConfigCascading()` when the root command lacks a `multi:"true"` `ConfigFile` flag. |
| Config variable collisions | The schema rejection of a flag, feature, or `Features` map variable bound to the environment variable the app reads a config file path from: the root `ConfigFile` field's variable, or `<PREFIX>_CONFIG` when the app has no `ConfigFile` and registers a decoder. A non-literal `app.EnvPrefix(...)`, or a `RegisterDecoder` call the analyzer can't attribute to one `conga.New` root, suppresses the check. |
| Throwaway root detection | Lint-only: flags `conga.New(root)` when the root pointer is never referenced outside the application builder, steering code to the engine-allocating `conga.New[T]()` form. |

## Discovery contract

Hierarchies are discovered exclusively from `conga.New` constructor sites (both `conga.New[T]()` and `conga.New(root)`) and then walked through the root type's `Command[T]` fields. The analyzer follows structs embedded by value at any depth and checks their containers as fields of the command, and their feature fields as fields of the feature struct. A `Command[T]` field whose `T` is an anonymous struct or an instantiated generic type makes its command a branch, but the analyzer doesn't walk into `T`. Settings are reconstructed from literal builder arguments:

- `app.AllowTags("...", ...)`
- `app.Predictor("name", ...)`
- `app.HelpShortFlag('h')`, `app.VersionShortFlag('V')`
- `app.DisableHelpFlag()`, `app.DisableVersionFlag()`
- `app.EnvPrefix("...")`
- `app.RegisterDecoder(...)`, attributed to the single `conga.New` root of the package

Non-literal or computed arguments degrade conservatively, and the analyzer suppresses the affected diagnostic rather than inventing one. Builder-option evidence is aggregated package-wide, so checks that could turn it into a diagnostic, the cascading guard and the built-in short collisions, are skipped entirely in packages anchoring more than one `conga.New` root. A diagnostic is never attributed to an innocent sibling root. `./...` skips directories with leading underscores (such as `_examples/`), so pass directory paths or globs explicitly to lint them.

For a flag or argument type with a `TagSpecs` method, the analyzer reads the declared tags from the method's source, including types in other packages. It reads a method whose single `return` is a literal `[]conga.TagSpec{...}` with keyed fields and constant names, kinds, and exclusions. For any other `TagSpecs() []conga.TagSpec` method, it skips the unknown-tag check on that field. It leaves a custom type's `Validate` function to runtime, so the program reports a failing value at startup.

## Flags

| Flag | Effect |
|------|--------|
| `-test` | Also check test files. On by default. |
| `-json` | Write findings as JSON. |
| `-c` | Show the offending line with this many lines of context. |

## Output

A report run prints each finding as `file:line:column: message`, with the file path relative to the working directory, or absolute when the file lies outside it. A schema finding that carries a note or a hint follows with a `file:line:column: \tnote: …` line, then a `file:line:column: \thint: …` line. Both lines carry the finding's position, except an `already declared by …` note, which carries the position of the earlier declaration. `-json` lists them as the finding's related entries. It exits 0 when there are no findings, 3 when there are, and 1 when packages fail to load or analysis fails. `-json` and `-c` use the standard `golang.org/x/tools` driver output, which prints absolute paths. With `-json` the exit code is always 0. Under `go vet -vettool`, `go vet` prints the findings and exits 1 when there are any.

## Relationship to runtime errors

Static linting complements runtime verification. The runtime schema builder still enforces every contract at startup, returning descriptive schema errors from `App.Run` if an invalid schema executes.
