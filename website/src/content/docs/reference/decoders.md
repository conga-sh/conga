---
title: package decoder
description: Opt-in wire-format decoders — json, yaml, toml, hcl.
---

Each subpackage exposes a single function matching `conga.ConfigDecoder`:

```go
func Decode(data []byte) (map[string]any, error)
```

| Package | Import |
|---------|--------|
| JSON | `github.com/conga-sh/conga/decoder/json` |
| YAML | `github.com/conga-sh/conga/decoder/yaml` |
| TOML | `github.com/conga-sh/conga/decoder/toml` |
| HCL | `github.com/conga-sh/conga/decoder/hcl` |

For malformed input a decoder returns the error of its parsing library, or an error it builds that names the rejected construct. CONGA reports it as `cannot parse config file "<path>": <decoder error>` and exits 1.

## Registration

```go
import (
	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/yaml"
)

app.RegisterDecoder("yaml", yaml.Decode)
```

`RegisterDecoder` normalizes extension strings by trimming whitespace, converting to lowercase, and stripping leading `*` and `.` characters, so `"json"`, `".json"`, and `"*.JSON"` are identical. `.yaml` and `.yml` are distinct extensions, so register both to accept both filename conventions.

## Value types

JSON and YAML pass each scalar to CONGA as the text written in the file. TOML and HCL keep typed values, which CONGA turns into text. CONGA then parses that text with the flag's type, as it parses a command-line value. A value therefore binds to a flag when the same text would bind on the command line.

| Value in the file | JSON | YAML | TOML | HCL |
|---|---|---|---|---|
| Number | the literal text (`1.10`, `8080.0`, `1e3`) | the plain scalar's text (`0755`, `1.10`, `1_000`, `.inf`) | `int64` or `float64` | `int64`, `uint64` above the `int64` range, or `float64` |
| Datetime with an offset | string | the plain scalar's text | `time.Time` | string |
| Local datetime, local date, local time | string | the plain scalar's text | the text as written | string |
| `null` | `nil` | `nil` (`~`, `null`, a bare key) | – | `nil` |

A number for a string flag binds as written in JSON and YAML, so `name: 1.10` and `{"name": 1.10}` give `1.10`. TOML and HCL turn `name = 1.10` into the float `1.1`, so quote a value there that must keep its spelling.

Because the text is parsed as a command-line value, a literal the command line rejects fails here too. JSON `8080.0` and `1e3`, YAML `0755`, `02`, and `1_000` for an integer flag fail with `invalid integer value "8080.0" for flag --port` and a `from:` line naming the config key. YAML `.inf` fails for a float flag, and an unquoted YAML date such as `2024-01-02` fails for a `time.Time` flag, as it does in TOML. JSON `1e500`, a literal outside every Go numeric range, decodes without error. A string flag binds `1e500`, and a numeric flag rejects it with the command line's message (`invalid integer value "1e500" for flag --port`, `value "1e500" is out of range for float64 for flag --ratio`).

A scalar with an explicit YAML tag (`!!int 07`) and a quoted scalar keep their YAML type.

A TOML local datetime or local date carries no offset. A string flag receives it as written, and a `time.Time` flag rejects it, as it rejects `--when 1979-05-27T07:32:00` on the command line:

```text no-copy
invalid time "1979-05-27T07:32:00" for flag --when
  from: config key "when" in config file "settings.toml"
  note: expected RFC 3339, e.g. 2006-01-02T15:04:05Z
```

TOML rejects every integer outside the `int64` range, and HCL rejects a number that overflows `float64` or a whole number outside both 64-bit integer ranges (it stores a number's value without its spelling, so `1e30` is rejected like a 30-digit integer). These fail to load the file with a decoder error (exit 1).

## Lists and maps

A list binds to a slice flag item by item. Each item reaches the flag as written, so `tags: ["a,b", c]` binds `a,b` and `c` whatever the flag's `sep`, and `tags: [" a ", b]` keeps the spaces around `a`. A string for a slice flag is split on `sep` and trimmed like a command-line value (`tags: "a, b"` binds `a` and `b`). An empty list (`tags: []`) is a value: it replaces the lists from lower config files and the flag's default. A `null` or a nested list as an item is an error.

A list or a map for a single-valued flag fails (exit 1), and so does a map for a slice flag, a list for a feature, and a list or a single value for a subcommand section:

```text no-copy
flag --name takes one string, but got a list
  from: config key "name" in config file "shop.yaml"
```

A map flag takes a map of entries, or a list of `KEY=VALUE` strings. An entry whose value is a list or a map fails.

## Top-level values and empty files

JSON requires an object at the top level (`top-level JSON value must be an object`), and YAML a mapping (`top-level YAML document must be a mapping`). An empty file, and a file of only spaces and line breaks, decodes to an empty config in every format. A file of only comments is empty too, except in JSON, which has no comments. JSON accepts only the whitespace of RFC 8259, so a form feed is a syntax error, and YAML rejects a tab in a file with no content.

## HCL blocks

An unlabeled block decodes as a nested section keyed by its block type, so `server { port = 8080 }` matches the config key `server.port`. Three block forms fail to load the file with a decoder error:

| HCL input | Error |
|---|---|
| A labeled block, `server "web" { port = 1 }` | `block "server" has labels ["web"]`, with a `note: labeled blocks are not supported` line |
| A second `server { }` block | `duplicate block "server", first declared at line 1, column 1` |
| An attribute `server = 1` and a block `server { }` | `block "server" conflicts with the attribute of the same name at line 1, column 1` |

Each message starts with the position of the offending block, such as `line 5, column 1`. The HCL decoder sees only the file's bytes, so its positions carry no file name, and the `cannot parse config file` line names the file.

A syntax or evaluation error from the HCL parser gives the parser's summary in line 1 and its detail as the `note:` line:

```text no-copy
tool: error: cannot parse config file "tool.hcl": line 1, column 11: Invalid expression
  note: Expected the start of an expression, but found an invalid expression token.
```

## Missing decoders

A named configuration target (an explicit `--config-file`, an environment variable, or `conga.ConfigExplicit(...)`) requires a registered decoder for its file extension. Resolving a target without a matching decoder returns a fatal error (exit 1) identifying the missing decoder or unsupported format. The config-file flag's help text appends `[decoders: .json, .yaml]` listing the registered extensions in sorted order, or `(no configuration decoder registered)` when no decoder is registered, and environment targets still appear in `session.CandidateConfigFiles()`.

## Isolation guarantee

Decoder packages import their wire-format library (e.g. `gopkg.in/yaml.v3`, `github.com/pelletier/go-toml/v2`), keeping those dependencies out of core CONGA packages. Only the decoders an application registers are linked into its binary.
