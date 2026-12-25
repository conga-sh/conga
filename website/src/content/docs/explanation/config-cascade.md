---
title: About the config cascade
description: How config files are discovered, merged, and classified, covering the built-in XDG location, cascading, and error semantics.
---

CONGA validates config files into the config source of the [value precedence order](/explanation/value-precedence/). Scalar values bind as text, a list binds to a slice flag item by item as written, and map flags keep their per-key pairs with the contributing file recorded as their origin. Formats are opt-in packages, and only registered formats are linked into the application binary. The practical steps (registering decoders, declaring search paths, and cascading) live in [How to manage config files](/how-to/manage-config-files/).

## Cascading merges

By default the search paths are first-hit. `conga.ConfigPaths(...)` lists files in precedence order and the first existing one wins. Declaring `conga.ConfigCascading()` changes the model to a merge, in which every existing file contributes, from lowest to highest precedence. Partial cascades are supported, so any subset of the list may exist.

Merge semantics differ by value shape. Scalar and slice flags take the nearest file's value. A later file replaces what an earlier file set. Map flags (`map[K]V` fields and `conga.Features[T]` gates) merge key by key across the files. Files apply in lowest-to-highest precedence, a later file overrides only the keys it names, and keys set only by an earlier file survive. Map keys are compared after conversion, so `get` and `GET` are one `network.HTTPMethod` key, and one file or one `ConfigDocument` call may not set a key under two spellings. The `--why` report attributes each merged map key to the file that last wrote it.

Because a cascade can load more than one file, a declared root config-file flag must accept multiple values (`multi:"true"`) so it can report every merged file. The schema rejects the combination otherwise.

`conga.ConfigExplicit(...)` specifies a single configuration file target, the application's default file. A missing file is an error, and a file the user names with `--config-file` or `<PREFIX>_CONFIG` replaces it. It cannot be combined with `conga.ConfigPaths(...)` or `conga.ConfigCascading()`. Attempting to combine them fails schema build and is reported as a violation by `conga-lint`.

## Programmatic documents

A `conga.Bootstrapper` supplies a configuration document from code with `Bootstrap.SetConfig`. The hook runs after the bootstrap pass binds fields tagged `bootstrap:"true"` on the selected command chain and before file resolution, so it can select a config file from a flag and still contribute a document. The document is the highest-precedence contributor *within* the config source. It overlays the file-resolved values key by key, winning the keys it names while file keys it does not name survive. CONGA validates the document through the same pipeline as a decoded file. Loaded values keep the config source's rank, map flags merge key by key, and `--why` attributes each value to the free-form origin label the application recorded with `ConfigDocument.From`, as it attributes a file's values to the file path.

A programmatic document records origins through `ConfigDocument.From(origin)`, which returns a `ConfigBuilder` with typed write methods and `Section` for subcommand, namespace, and map entries. When a document layers several files or profiles, map writes merge key by key, so a later layer overrides only the keys it names. `Map` writes each of its entries as one such key. `Scope` attributes an entry to a region of its origin, such as a named pipeline or profile, and renders it as `origin › scope`. The `--why` report renders the scoped origin in value attribution, while `CandidateConfigFiles` lists the origin paths first (highest to lowest precedence) and `LoadedConfigFiles` lists them last (lowest to highest precedence), reporting each origin path once.

Because `SetConfig` only adds to the config source, a `Bootstrapper` works alongside `conga.ConfigPaths`, `conga.ConfigExplicit`, `conga.ConfigCascading`, `app.RegisterDecoder`, and a root `ConfigFile` field. An application that only loads `.env` files implements `Bootstrap` without calling `SetConfig`. An error returned from `Bootstrap` is returned as is ([Errors and exit codes](/reference/errors/)). A plain error exits 1. An `ExitCoder` exits with its own code. See [How to load domain documents](/how-to/load-domain-documents/) and the runnable [30-bootstrapper example](https://github.com/conga-sh/conga/tree/main/_examples/30-bootstrapper).

## What fails when

CONGA checks a file's structure when it loads it, and a value when it binds it. Structure covers the shapes a value can have and the keys of a structured map: a `null` (`port: null`, a bare `port:`), an empty map or list for a map flag or a features section (`labels: {}`, `labels: []`), an empty or blank key (`labels: {"": x}`), a key repeated with the same spelling inside an object, and, in the typed formats, a number, boolean or date written for a plain string field, or a TOML or HCL number or a TOML datetime written for a field whose type has its own parser. Each fails with an error when the file loads, for every file, even when a higher file, an environment variable, or the command line overrides that key. A value with parseable text (`timeout: soon`), a JSON number or a boolean for a field whose type has its own parser (it reaches that parser as written), and a typed `""` (`port: ""`) fail only when that value is the one that binds, so a lower file's `port: ""` under a higher file's `port: 8080` binds 8080 without an error. Two spellings of one map key in a single file or `ConfigDocument` call also fail when values are bound, and only when no nearer file, later document call, or higher source sets that key.

`null` and an empty map are errors for keys that hold values, because they would contribute nothing while looking deliberate. An empty or `null` subcommand or namespace section (`deploy:` with its keys commented out, an empty `[deploy]` table, `deploy {}`) contributes nothing and is accepted, because it is a leftover from commenting out its keys, and holds no value to lose. A misspelled section name is still an unknown key.

A config generated by the program needs the same care. `json.Marshal` writes a nil map as `null` and an empty map as `{}`, and a nil slice as `null`, and each of them is an error here. Leave them out with `omitempty`, which every format supports.

## Discovery and failure semantics

[Config file resolution](/reference/conga/#config-file-resolution) lists the search order and the result of each failure.

A path the user names is one they expect to be read, so a missing file is an error. A search path is only a place to look, so a missing file there is skipped. `kubectl --kubeconfig`, `curl --config`, and `ssh -F` fail on a missing named file in the same way, while a search list such as `KUBECONFIG` skips missing entries. Paths the user names outrank paths the program sets. The `--config-file` flag comes first, then the environment variable, then `ConfigExplicit`, then the search paths.

## The built-in search location

When the app is config-capable (at least one registered decoder and a resolvable name) and declares no search paths, CONGA probes:

```text no-copy
${XDG_CONFIG_HOME:-~/.config}/<app-name>/config.<ext>
${XDG_CONFIG_HOME:-~/.config}/<app-name>/<app-name>.<ext>
```

for each registered extension, and falls back to `<app-name>.<ext>` beside the directory when it doesn't exist ([Config file resolution](/reference/conga/#config-file-resolution) gives the probing rule for every search path). This is the lowest-precedence search path and is replaced entirely by `conga.ConfigPaths(...)`. A `ConfigFile` container loads a file only when an invocation names it explicitly (the `ConfigFile` flag, the config environment variable, or `conga.ConfigExplicit(...)`) or a search path discovers it. [About value precedence](/explanation/value-precedence/#why-configfile-sits-outside-the-precedence-order) explains why the container sits outside the precedence order. The [`--why` report](/how-to/inspect-value-provenance/) and `session.CandidateConfigFiles()` list the candidates an invocation evaluates.

## Decoder capability

HCL, JSON and YAML return their entries in declaration order, and validation visits them in that order, so a file with two bad keys reports the one declared first, and a repeated key in an object is reported before that object's other entries (a YAML mapping reports the keys it inherits from a `<<` merge after the keys it writes, and TOML returns its entries sorted by key). HCL, JSON and YAML also record the line and column of each key and value, which CONGA appends to the `from:` line of an error about that key or value. [package decoder](/reference/decoders/#positions-in-errors) lists the rules.

Resolution reads only formats the application registered. Search paths probe only registered extensions, and no wire-format library is linked unless a decoder package is. A decoderless application still records candidate paths. The config-file flag's help text ends with `(no configuration decoder registered)`, and `session.CandidateConfigFiles()` reports the environment targets. A named target whose format has no decoder is fatal. The missing-decoder rule and registration mechanics are cataloged in [package decoder](/reference/decoders/). A decoderless app leaves the config source inactive, as described in [About value precedence](/explanation/value-precedence/#decoderless-applications).
