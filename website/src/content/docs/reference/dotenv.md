---
title: Dotenv files
description: app.Dotenv loading rules, .env grammar, and size limits.
---

`app.Dotenv(paths...)` enables zero-dependency `.env` loading. Loaded variables populate the process environment before flag resolution, feeding the environment source of the [value precedence order](/explanation/value-precedence/). The task-oriented setup is in [How to load .env files](/how-to/load-env-files/).

## Loading rules

```go
func (a *App[T]) Dotenv(paths ...string) *App[T]
```

| Call | Files | Missing file | Key conflicts |
|------|-------|--------------|---------------|
| `Dotenv()` | `.env`, then `.env.local`, in the working directory | Silently ignored | The last definition wins. The process environment outranks both files |
| `Dotenv(path1, path2, ...)` | Each named path, in order | Error, exit 1 | The last definition wins. The process environment outranks files |

`app.Dotenv()` loads non-destructively, so process environment variables take precedence over file values, preserving shell, container, and CI configurations. Files apply in order, so `.env.local` overrides keys defined in `.env`, and each named path overrides preceding paths.

Loaded variables are written into the process environment through `os.Setenv`. `app.SetenvFunc` replaces that writer. Tests pass `testing.T.Setenv` (`.SetenvFunc(t.Setenv)`) so loaded values revert automatically when the test finishes.

## Bootstrap-phase loading

A [`conga.Bootstrapper`](/how-to/load-env-files/) loads `.env` files whose paths derive from bootstrap-tagged flags with `Bootstrap.Dotenv(paths...)`. It runs after bootstrap-field binding and before configuration resolution, so a path such as `filepath.Join(c.Dir.Get(), ".env")` is available. `Bootstrap.Dotenv` tolerates missing files, while `Bootstrap.DotenvExplicit` fails with an error when a named file is absent, matching `Dotenv(path1, path2, ...)`. An argument-less `Bootstrap.Dotenv()` probes `.env` and then `.env.local` in the working directory, matching `app.Dotenv()`. `Bootstrap.DotenvExplicit()` without arguments returns an error.

Both phases share one origin map. Variables already present in the host process environment are never overwritten, and a file loaded by `Bootstrap.Dotenv` overrides a key an earlier `app.Dotenv` file set. `--why` attributes an env-sourced value to its `.env` file (for example `env (sub/.env)`), while host variables render as bare `env`.

Completion invocations (`__complete`) run `Bootstrap` before resolving candidates, so values from the environment, [feature gates](/how-to/gate-behind-features/) included, shape suggestions as they do in a real run. A loading failure doesn't stop completion. The real run reports it as a normal error.

## Grammar

| Feature | Behavior |
|---------|-----------|
| Comments | Lines whose first non-space character is `#` are ignored. A `#` after whitespace starts a comment, so `A= #c` gives an empty value while `A=#c` keeps `#c`. Unquoted values drop a trailing `# comment` after whitespace. Quote a value to keep a leading or embedded `#`. |
| Keys | `[A-Za-z_][A-Za-z0-9_.]*`. Dotted keys load but can't be referenced by an expansion. A key starting with a digit, holding another character such as `-`, or holding a non-ASCII character is rejected with the file and line. |
| `export` prefix | `export` followed by a space or tab is stripped, so `export PORT=8080` parses identically to `PORT=8080` and `export<TAB>PORT=8080` works too. `export=1` and `export_key=1` keep their key names. |
| BOM | A UTF-8 byte-order mark at the start of the file is stripped. |
| Unquoted values | Surrounding whitespace and inline comments are stripped, and variable references are expanded. `\$` is a literal `$` that never starts a reference, and `\}` is a literal `}` only inside a `${...}` word. Any other backslash is kept as written. |
| Single quotes | Literal. Escapes stay as written. A single-quoted value can't contain `'`. Use double quotes and `\"` instead. |
| Double quotes | The escapes `\n`, `\r`, `\t`, `\"`, `\\`, and `\$` are evaluated, and (inside a `${...}` word) `\}` is a literal `}`. Any other escape stays as written. `\$` is a literal `$` that never starts a variable reference. Only whitespace or a comment may follow the closing quote. |
| Multi-line values | A single- or double-quoted value may span lines and keeps the line breaks and any spaces or tabs before them. The closing quote may be on the file's last line. Inside double quotes, `\n` also writes a line break. |
| Variable expansion | `$VAR` and `${VAR}` resolve from the process environment first, then from keys defined earlier in the file. A file overriding a key from an earlier file in the same call uses its own value. |
| Expansion forms | `${VAR:-word}`, `${VAR-word}`, `${VAR:+word}`, and `${VAR+word}` work too. The colon forms test set-and-non-empty, the others test set. The word is itself expanded and may nest, may be empty, and ends at the matching `}` (`\}` is a literal `}`). Any other `${...}` form, such as `${VAR:?message}` or `${VAR:0:2}`, and an unclosed `${...}` are errors, even in a word whose branch isn't taken. Nesting more than 100 `${...}` expansions is an error. |
| Expansion names | Names are `[A-Za-z_][A-Za-z0-9_]*`, so `$A.B` is `A` followed by `.B`. A `$` that starts no reference stays literal (`a$$1`, `$1`, `5$`, `$(date)`). A reference to an unset name is empty, so forward references stay empty. |

```ini title=".env"
BASE_DIR=/var/data
LOG_DIR=${BASE_DIR}/logs
PATH=${PATH}:/opt/bin
```

## Size limit

`.env` files are capped at 16 MiB. A larger file is rejected with an error (exit 1), which bounds the memory a hostile file can claim.
