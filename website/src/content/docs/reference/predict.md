---
title: package predict
description: The decoupled completion SDK — predictors, combinators, items, context, directives.
---

Complete package API documentation is on [pkg.go.dev/github.com/conga-sh/conga/predict](https://pkg.go.dev/github.com/conga-sh/conga/predict), and task guidance is in [How to compute and shape completion candidates](/how-to/compute-completion-candidates/).

## Core types

```go
type Predictor struct { /* opaque — immutable value, use combinators */ }

type Result struct {
	Items     []Item
	Directive Directive
	Usage     string
}

type Item struct {
	Value       string
	Display     string
	Description string
	// …style, tag, and alias fields; use NewItem for the common case
}

func NewItem(value, description string) Item
func (i Item) WithDisplay(display string) Item
func (i Item) WithDescription(description string) Item
func (i Item) WithStyle(style string) Item
func (i Item) WithTag(tag string) Item
func (i Item) WithAlias() Item
```

`WithAlias` marks a candidate as an alternative spelling of another candidate, such as a taskfile task alias. Alias candidates are shown by default and suppressed when the user disables them through the `show-aliases` zstyle or the application-prefixed `<APP>_COMPLETION_ALIASES` variable. Subcommand and flag aliases declared with the `aliases` tag carry the marker automatically. See [User toggles](/reference/builtins/#user-toggles).

## Constructors

| Constructor | Purpose |
|-------------|---------|
| `Values(values ...string)` | Static candidates |
| `Map(items map[string]string)` | Sorted map candidates |
| `KeyValue(valuesByKey map[string][]string)` | `KEY=VALUE` segmented completion |
| `KeyValueDescribed(valuesByKey map[string][]string, descriptionByKey map[string]string)` | `KEY=VALUE` segmented completion with per-key descriptions |
| `Items(items ...Item)` | Explicit item list |
| `Callback(fn func(Context) Predictor)` | Lazy evaluation |
| `MultiParts(delimiter string, fn func(Context) Predictor)` | Multi-segment values. When every candidate ends with the delimiter (`web:`), the shell adds no space after it |
| `Batch(predictors ...Predictor)` | Aggregate predictors |
| `None()` | Return an empty candidate set |

## Filesystem constructors

`Files(extensions...)`, `FilesFiltered(filter)`, `FilesGlob(patterns...)`, `Dirs()`, `DirsFiltered(filter)`, `DirsGlob(patterns...)`, `PathsFiltered(filter)`, `Symlinks()`, `Executables()`, `FileLines(filePath)`, and `FileContents(filePath, parser)`. Filters are `func(path string, entry os.DirEntry) bool`. `FilesGlob` matches file base names against `filepath.Match` patterns while keeping directories visible for traversal (a wildcard-free pattern such as `"Makefile"` matches that literal name), and `DirsGlob` matches directory base names against the same patterns. `DirsFiltered` is the predicate equivalent for directories.

Hidden entries are offered only when the typed name starts with `.`. A typed `..` offers `../`, also after a directory prefix (`src/..` offers `src/../`). A typed `.` offers the hidden entries and nothing else, so in a directory without hidden entries it offers no candidates and the shell doesn't fall back to its own file completion.

## Combinators on `Predictor`

| Combinator | Purpose |
|------------|---------|
| `Prefix(s)` / `Suffix(s)` | Decorate every candidate. Repeated calls add on the outside, so `Values("host").Prefix("user@").Prefix("ssh://")` offers `ssh://user@host`. On a `MultiParts` predictor they also decorate the partial candidates, so call `Suffix` on the predictor the last segment returns to decorate finished values only. Under a `Prefix`, callbacks inside the predictor see the word without the prefix in [`Context.ToComplete`](#context), and `MultiParts` segment functions see the current segment of that word |
| `Include(values ...string)` | Keep only candidates whose value, the text the shell inserts after `Prefix`/`Suffix`, matches one of `values`. On a `MultiParts` predictor it also keeps a partial candidate that ends with the delimiter and starts a value in every `Include` list (`api-gateway:` for `api-gateway:latest`). A `MultiParts` reached through a callback, a batch, or a `Timeout` alternative matches whole values only. Applies to whatever the predictor produces, callbacks and batches included. Each call narrows further, so `Include()` with no values keeps nothing. Candidates keep the predictor's order |
| `Exclude(values ...string)` | Remove candidates whose value, the text the shell inserts after `Prefix`/`Suffix`, matches one of `values`. Applies to whatever the predictor produces, callbacks and batches included. On a `MultiParts` predictor the value is the whole text built so far, so to remove one segment, call `Exclude` on the predictor the segment function returns |
| `FilterText(toComplete)` | Pre-filter by query |
| `Style(s)` / `Tag(t)` | Default display style / group |
| `Usage(msg)` / `Usagef(format, a...)` | Static [usage hint](#usage-hints). A hint the predictor computes while completing wins over it, and so does the hint of a flag that has one |
| `NoSpace()` | Suppress the trailing space after insertion |
| `KeepOrder()` | Ask the shell to keep the candidate order. bash 4.4 or later and zsh honor it. zsh keeps the order within each tag group and lists candidates that have a description before those that don't. PowerShell and nushell keep the order anyway. fish and elvish always sort |
| `Timeout(d, alternative...)` | Deadline with optional fallback (panics with >1 alternative). The fallback keeps its own modifiers, and this predictor's modifiers apply on top |
| `Raw()` | Underlying static candidate strings, narrowed by `Include` and `Exclude` |
| `Invoke(ctx)` | Evaluate to a `Result` |

## Usage hints

A usage hint is a line of text that zsh shows while the user completes a value, above the candidates or on its own when there are none. The other shells show the candidates only:

| Shell | Usage hint |
|-------|------------|
| zsh | Shown |
| bash | Not shown |
| fish | Not shown |
| PowerShell | Not shown |
| elvish | Not shown |
| nushell | Not shown |

A flag value shows the first hint that exists, in this order:

1. A hint the predictor computes while completing. It is set with `Usage` on the predictor a `Callback` returns, on a `Batch` member, or on the predictor a `MultiParts` segment function returns.
2. The flag's hint. It is the flag's `help` text, or the value type's default help when the flag has none (`Path to a file` for `conga.File`). A map flag without help that has no predictor, or one that completes values, uses the entry shape `<key>=<value>` instead.
3. The static hint set with `Usage` or `Usagef` on the predictor the field uses.

A positional argument with no predictor and no `enum` shows its placeholder, followed by its help text when it has some (`<service>: Service name to deploy`, or `<service>`). A map positional that completes values shows the same line. A positional with any other predictor, or with an `enum`, shows only the hint its predictor sets.

## Context

```go
type Context struct {
	// ToComplete is the word fragment under the cursor, with the shell's
	// quoting normally already removed. Under a Prefix, the callbacks inside
	// the predictor see only the text after the prefix. They see "" while
	// the word is still part of the prefix, and the whole word when it can't
	// match the prefix. A MultiParts segment function sees the current
	// segment of that text.
	ToComplete      string
	Args            []string
	Parts           []string
	ParentParts     []string
	Flags           map[string]string
	FlagMultiValues map[string][]string
	Dir             string
	Env             map[string]string
}

func (c Context) Arg(index int) string
func (c Context) FlagValue(name string, fallback string) string
func (c Context) FlagValues(name string) []string
func (c Context) Getenv(key string) string
func (c Context) HasFlag(name string) bool
func (c Context) LastArg() string
func (c Context) WithFlagValues(flagValues map[string][]string) Context
```

`predict.Context` is a plain struct distinct from `context.Context`, and the driver manages deadlines through `Timeout` and `predict.DefaultTimeout`.

```go
app.Predictor("stack", predict.Callback(func(c predict.Context) predict.Predictor {
	region := c.FlagValue("region", "us-east-1")
	stacks, err := lookupStacks(region) // your data source
	if err != nil {
		return predict.None()
	}

	return predict.Values(stacks...)
}))
```

## Directives

`Directive` constants instruct shells on post-completion behavior (e.g. `DirectiveNoFileCompletion` to disable filename fallback). Set per predictor or per `Result`.

## Interfaces for custom types

| Interface | Method |
|-----------|--------|
| `Predictable` | `Predict() Predictor` |
| `TagAwarePredictable` | `Predict(tags FieldTags) Predictor` |
| `FileFilterable` / `DirFilterable` / `PathFilterable` | Filesystem filtering hooks |

`Predict` runs when the shell asks for the candidates of a field of the type, and it sees no parsed values. Return a `Callback` for candidates that depend on them. Implement either `Predictable` or `TagAwarePredictable`, not both.

### Which predictor a field uses

CONGA takes a field's predictor from the first source that applies:

1. An explicit `predictor:"<name>"` tag: a name registered with `app.Predictor`, or a built-in (`file`, `dir`, `exec`, `symlink`, `none`, `off`).
2. A predictor registered for the field's type with `app.RegisterType(..., conga.WithPredictor(p))`.
3. `FileFilterable`, then `DirFilterable`, then `PathFilterable` on the field's type.
4. `TagAwarePredictable` on the field's type (for example `conga.File`).
5. `Predictable` on the field's type (for example `conga.Dir`).
6. `true` and `false` for a bool flag, after `=`.

With none of these, the field offers no candidates. `predictor:"none"` also offers none.

An `enum` tag narrows the chosen predictor to the listed values with `Include`, so the candidates keep their descriptions and the predictor's order. A candidate stays when the text the shell inserts equals an `enum` value. A type that completes a value in segments with `MultiParts` offers the partial candidates that lead to an `enum` value, then the `enum` value. With `enum:"api-gateway:latest"`, the first segment offers `api-gateway:` and the second offers `api-gateway:latest`. When the predictor never produces an `enum` value's last segment, its partial candidate leads to no candidates. An `enum` value the predictor doesn't produce isn't offered, although validation accepts it. Validation [parses each `enum` value](/reference/struct-tags/#enum-values) and compares it with the input, so `enum:"get"` on a `network.HTTPMethod` field accepts `get` and `GET`. Completion for that field offers nothing, because the predictor's candidate is `GET` and the `enum` value is `get`. A field with an `enum` and no predictor source offers the `enum` values. Map fields and path fields (`conga.File`, `conga.Dir`, `conga.FileContent`, filterable types, and `file`, `dir`, `exec`, or `symlink` predictor tags) can't declare an `enum`.

For a slice field, the element type decides, and an `enum` narrows each element's candidates.

A `file`, `dir`, `exec` or `symlink` tag on a map field completes the value after the entry's first `=`, and a custom predictor tag completes the whole entry. For a map field without a `predictor` tag, steps 3 to 5 apply to the map type first. When the map type has no predictor, steps 2 to 5 apply to the value type, and a `bool` value offers `true` and `false`. A value-type predictor completes the text after the entry's first `=`, as the run splits it (in `k=a=b/`, the value is `a=b/`), and puts `key=` in front of each candidate. Before the `=`, it offers no candidates, and the usage hint is the field's help. A field without help gets the hint `<key>=<value>`, with the value type's help in place of `<value>` when the type has some (`<key>=<Path to a file>` for `map[string]conga.File`). A positional map without help puts its name before the hint (`<files>: <key>=<Path to a file>`).

## Constants

`DefaultTimeout = 250 * time.Millisecond` is the callback deadline that dynamic predictors apply. `Timeout(0)` reapplies it, and a negative duration disables enforcement.

## Domain types

The `network`, `system`, and `timezone` packages provide domain types and predictors. See [Domain types](/reference/domain-types/) for the type inventory, the standard library bindings, and the system-query sentinels.
