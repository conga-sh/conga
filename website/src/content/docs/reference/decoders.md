---
title: package decoder
description: Opt-in wire-format decoders for JSON, YAML, TOML and HCL.
---

A decoder is a `decoder.Func`, the type `conga.ConfigDecoder` aliases:

```go
type Func func(data []byte) (*decoder.Object, error)
```

Each subpackage exposes one such function:

```go
func Decode(data []byte) (*decoder.Object, error)
```

| Package | Import |
|---------|--------|
| JSON | `github.com/conga-sh/conga/decoder/json` |
| YAML | `github.com/conga-sh/conga/decoder/yaml` |
| TOML | `github.com/conga-sh/conga/decoder/toml` |
| HCL | `github.com/conga-sh/conga/decoder/hcl` |

For malformed input every decoder returns an error whose message starts with the position, `line N, column N: <message>` (a column starts at 1 and counts runes, except in HCL, which counts grapheme clusters). When `go.yaml.in/yaml/v4` reports several errors, the message ends with `, and N other error(s)`. When HCL reports several error-severity diagnostics, the message ends with `, and N other diagnostic(s)`. When the parsing library reports the error, its own error is behind `Unwrap()` and any detail it gives is the `Note()`. An error the decoder raises itself (a top-level value that is not an object, a YAML tag, an HCL block or object key) has no cause, and carries a note only where it explains why the input is rejected. CONGA reports it as `cannot parse config file "<path>": line N, column N: <message>` and exits 1. The decoder sees only the file's bytes, so the position carries no file name and the `cannot parse config file` line names the file.

## Positions in errors

HCL, JSON and YAML record where each key and value sits in the file. An error about a key (an unknown key, an excluded key, a repeated key) adds `, line N, column N` of the key to the `from:` line, and an error about a value (a shape error, a failed conversion) adds the position of the value:

```text no-copy
tool: error: unknown key "prt" in command "tool"
  from: config file "tool.yaml", line 1, column 1
  hint: did you mean "port"?
```

A YAML value that comes from an alias, and a key that comes from a merge (`<<`), carries the position of the alias or of the `<<` key, the place that put it in the file. The values under a merged key carry the `<<` position too. TOML records no positions, so its `from:` lines name the file only. `--why` and `session.LoadedConfigFiles()` name the file without a position, and so does a value set through a `ConfigDocument`.

## Package decoder

`package decoder` (`github.com/conga-sh/conga/decoder`) holds the contract a decoder meets. It imports only `slices` and `strconv` from the standard library, and its values carry a `Kind`, text and `Pos`, so a decoder cannot lose a number's spelling or an entry's position by going through a Go map.

| Symbol | Role |
|---|---|
| `Func` | The decoder signature, `func(data []byte) (*Object, error)` |
| `Object` | Entries in declaration order. `NewObject`, `At`, `Set`, `Section`, `Entries`, `Len`, and `Duplicate` build and inspect it |
| `KeyBuilder` | Returned by `Object.At(keyPos)`; `Set` and `Section` carry the key position to the next entry |
| `EntryBuilder` | Returned by `Object.Set` or `KeyBuilder.Set`; `At` sets the value position, `Value` stores a `Value`, and typed terminal methods (`Null`, `String`, `Bool`, `Number`, `Int`, `Uint`, `Float`, `Time`, `List`, `Object`) return the `*Object` |
| `Value` | One decoded value with `Kind()`, `Text()`, `Items()`, `Object()`, `Pos()`, and `At(pos)` |
| `Null`, `String`, `Bool`, `Number`, `Int`, `Uint`, `Float`, `Time`, `List`, `ObjectValue` | Explicit `Value` constructors (`Int`, `Uint`, and `Float` constrain to built-in numeric types, so `Int` rejects `time.Duration` at compile time) |
| `Kind` | `KindNull`, `KindString`, `KindBool`, `KindNumber`, `KindInt`, `KindUint`, `KindFloat`, `KindTime`, `KindList`, `KindObject`, with `String()` |
| `Pos` | 1-based `Line` and `Column` (`Valid()`, `String()`). The zero `Pos` means unknown |
| `Entry`, `DuplicateKey` | Read-only entry record (`Key`, `KeyPos`, `Value`, with value position on `Value.Pos()`), and the first repeated key (`Key`, `Pos`, `FirstPos`) |

The zero value of `Object` is an empty object ready to use. `Entries`, `Len`, and `Duplicate` are nil-safe (`nil`, `0`, and `false`). Calling `At`, `Set`, or `Section` on a nil `*Object`, `Set` or `Section` on a zero `KeyBuilder`, or `Value` or any typed terminal method on a zero `EntryBuilder` panics. Calling `Object.Section(name)` when `name` already holds a non-object value records a repeat and returns a detached `*Object`.

A nested `Object` is a section, which names a subcommand, a namespace such as `db`, or a map flag. `Object.Section(name)` returns the section under `name`, creating it on first use. A scalar becomes the text CONGA parses with the flag's type. `KindNumber` keeps the literal text it was given, `Int`, `Uint` and `Float` format their argument (`Float` uses the shortest representation at the value's own precision, so `float32(0.1)` becomes `"0.1"`), and `KindBool` is `true` or `false`.

CONGA rejects `KindNull` wherever it expects a value. For a plain string field it rejects `KindBool`, `KindNumber`, `KindInt`, `KindUint`, `KindFloat`, and `KindTime`. For another field that takes one text value and has its own parser (`UnmarshalText` or `App.RegisterType`), `KindNumber` and `KindBool` reach that parser as the text they carry, and CONGA rejects `KindInt`, `KindUint`, `KindFloat`, and `KindTime`. JSON preserves a number's literal text and tags it `KindNumber`, so its numbers reach the parser as written. TOML and HCL hand CONGA only the value's type, so their numbers, and TOML's datetimes, are the interpreted kinds.

### Building an `Object`

A third-party decoder gets the same rule from the constructor it picks. `decoder.Number(raw)` carries the exact source literal and `decoder.Bool` carries `true` or `false`, so both reach a non-numeric type's own parser. `decoder.Int`, `decoder.Uint`, `decoder.Float`, and `decoder.Time` format a decoded value, so CONGA rejects them for a non-numeric field. A decoder that keeps a number's spelling should return `Number`, as the JSON decoder does.

A decoder constructs an `Object` using the fluent builders, attaches optional positions with `At`, and returns it:

```go
object := decoder.NewObject()
object.At(decoder.Pos{Line: 1, Column: 1}).Set("port").At(decoder.Pos{Line: 1, Column: 8}).Int(8080)
object.Section("database").Set("host").String("localhost")
```

Returning a nil `*Object` with a nil error stands for an empty document. Positions are optional. A decoder that records none gets `from:` lines naming the file alone. See [Add a format of your own](/how-to/manage-config-files/#add-a-format-of-your-own) for a complete custom decoder walkthrough.

### Declaration order and repeated keys

CONGA validates entries in the order the `Object` holds them. A file with two bad keys reports the one declared first, in HCL, JSON and YAML. A YAML mapping reports the keys it inherits from a `<<` merge after the keys it writes, in sorted order. TOML returns its entries sorted by key, because the TOML library does not expose the file order, so it reports the first bad key in sorted order.

Setting a key twice keeps the first value and records the repeat. CONGA reports it when it starts validating the object that holds the key, before that object's entries, so the repeat wins over an earlier bad key in the same object:

```text no-copy
tool: error: duplicate key "port"
  from: config file "tool.conf", line 2, column 1
  note: first declared at line 1, column 1
```

The `note:` line appears only when the first position is known. JSON and YAML reject a repeated key while decoding, with the `duplicate key "port", first declared at line 3, column 3` wording. HCL uses that wording for a repeated block and for a repeated key in an object literal. A repeated attribute gets the HCL parser's own `Attribute redefined`.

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

JSON passes each number as the literal text written in the file (`KindNumber`) and each `true` or `false` as a `KindBool`. YAML passes every scalar as the text written in the file. TOML and HCL keep typed values, which CONGA turns into text. CONGA then parses that text with the flag's type, as it parses a command-line value, so a value binds to a flag when the same text would bind on the command line. The exception is a typed value for a field that takes one text value, which can fail when the file loads (below).

| Value in the file | JSON | YAML | TOML | HCL |
|---|---|---|---|---|
| Number | `KindNumber` with the literal text (`1.10`, `8080.0`, `1e3`) | the plain scalar's text (`0755`, `1.10`, `1_000`, `.inf`) | `Int` or `Float` | `Int`, `Uint` above the `int64` range, or `Float` |
| Datetime with an offset | `KindString` | the plain scalar's text | `KindTime` | `KindString` |
| Local datetime, local date, local time | `KindString` | the plain scalar's text | `KindTime`, with a `T` separator for a local datetime | `KindString` |
| `null` | `KindNull` | `KindNull` (`~`, `null`, a bare key) | – | `KindNull` |

YAML passes every scalar as text, so a number for a string flag binds as written (`name: 1.10` gives `1.10`). In JSON, TOML and HCL, a number, boolean or date for a plain string field (`string`, or a named string type with no parser of its own) fails. JSON `{"name": 1.10}` reports `invalid string value for flag --name` with `note: got a number` and `hint: quote the value`, even though its literal text survives. TOML and HCL `name = 1.10` fail the same way with `note: got a float`, because they hand CONGA only the value's type (`name = 1.10` and `name = 1.1` both arrive as the float `1.1`).

Quote such values in every typed format. A `KindNull` for a subcommand or namespace key is the empty section, which CONGA accepts and binds nothing.

A non-numeric field whose type has its own parser (a type that implements `encoding.TextUnmarshaler` or a type registered with `App.RegisterType`) leaves that decision to the type. A value whose spelling CONGA keeps reaches the parser as written, and the parser, the field's tags and its `Validate` method decide whether it is valid. Those values are a JSON number (`KindNumber`) and a boolean in JSON, TOML and HCL (`KindBool`). JSON `{"signal": 15}` binds `system.Signal` `15`, `{"big": 5}` binds a `*big.Int` field, and `method = true` for a `network.HTTPMethod` field fails with the type's own message at bind time:

```text no-copy
unrecognized HTTP method "true" for flag --method
  from: config key "method" in config file "settings.toml"
```

A TOML or HCL number and a TOML datetime are values the decoder interpreted, so CONGA rejects them for such a field when it loads the file. TOML turns `0x0f` into `15` and `1.0` into `1`, and HCL turns `0644` into `644`, so the text would differ from what the user wrote. The error says what the setting takes and hints at the quote:

```text no-copy
invalid signal value for flag --signal
  from: config key "signal" in config file "settings.toml"
  note: got an integer, but this setting takes a string
  hint: quote the value
```

A numeric field (`int`, `float64`, `network.Port`, `conga.ByteSize`) keeps receiving the decoded value, so `port = 0x1F90` in TOML binds 8080.

Because the text is parsed as a command-line value, a literal the command line rejects fails here too. JSON `8080.0` and `1e3`, and YAML `0755`, `02`, and `1_000` for an integer flag fail with `invalid integer value "..." for flag --port` and a `from:` line naming the config key. YAML `.inf` fails for a float flag, and an unquoted YAML date such as `2024-01-02` fails for a `time.Time` flag.

In TOML a date for a `time.Time` field is a decoder-interpreted value, so it fails before it reaches that parser: `invalid time value for flag --when` with the note and hint below. JSON `1e500`, a literal outside every Go numeric range, decodes without error. A numeric flag rejects it with the command line's message (`invalid integer value "1e500" for flag --port`, `value "1e500" is out of range for float64 for flag --ratio`), and a plain string flag rejects it (`invalid string value for flag --count`, `note: got a number`, `hint: quote the value`).

Quoted scalars stay strings in YAML (`"1.10"`, `"true"`), and plain scalars (other than null and `<<` merge keys) pass as their written text too. Every explicit YAML tag fails to load the file with a decoder error (exit 1). This covers core tags such as `!!int 07` and `!!null`, local tags such as `!secret`, and the bare `!` tag (`! 5`, `!`):

```text no-copy
tool: error: cannot parse config file "tool.yaml": line 1, column 11: YAML tag "!secret" is not supported
  note: values are read as written, without resolving tags
```

Every TOML datetime is a `KindTime`, and CONGA rejects it for every field that takes one text value, a string flag included. Write the value as a quoted RFC 3339 time:

```text no-copy
invalid time value for flag --when
  from: config key "when" in config file "settings.toml"
  note: got a date or time, but this setting takes a string
  hint: quote an RFC 3339 time, e.g. "2006-01-02T15:04:05Z"
```

TOML rejects every integer outside the `int64` range, and HCL rejects a number that overflows `float64` or a whole number outside both 64-bit integer ranges (it stores a number's value without its spelling, so `1e30` is rejected like a 30-digit integer). HCL also rejects a number written with an exponent beyond ±1000 wherever it appears in an expression. These fail to load the file with a decoder error (exit 1).

## Lists and maps

A list binds to a slice flag item by item. Each item reaches the flag as written, so `tags: ["a,b", c]` binds `a,b` and `c` whatever the flag's `sep`, and `tags: [" a ", b]` keeps the spaces around `a`. A string for a slice flag is split on `sep` and trimmed like a command-line value (`tags: "a, b"` binds `a` and `b`), so `tags: "a,"` fails `empty item in "a,"` like `--tags=a,`, and `tags: ""` fails `empty value for flag --tags`. For an optional list, an empty list (`tags: []`) is a value that replaces the lists from lower config files and the flag's default. A required list flag rejects it as `empty value for flag --tags`. A `null`, nested list, or object (`{...}`) item inside a list is an error (`item <N> is null`, `item <N> is a list`, `item <N> is a map`).

A list or a map for a single-valued flag fails (exit 1), and so does a map for a slice flag, a list or a map for a feature, and a list or a single value for a subcommand or namespace section:

```text no-copy
invalid string value for flag --name
  from: config key "name" in config file "shop.yaml", line 3, column 7
  note: got a list
```

A map flag takes a map of entries, a list of `KEY=VALUE` strings, or one string split on the flag's `sep`. A `null` map entry fails (`entry "<key>" is null`), and an entry whose value is a list or a map fails (`entry "<key>" is a list`, `entry "<key>" is a map`). An empty map or an empty list for a map flag (`labels: {}`, `labels: []`) fails `empty value for flag --labels`, because a map merges with lower sources and an empty map changes nothing. A `null` value for a whole map flag fails `empty value for flag --labels` with `note: got null`. A string that is empty (`labels: ""`) fails `empty value for flag --labels`, and a string with an empty item (`labels: "a=1,"`) fails `empty item in "a=1," for flag --labels`. A list item that is empty (`labels: ["a=1", ""]`) fails `invalid key-value pair for flag --labels` with `note: item 2 is empty`, and an empty or whitespace-only key in a nested map fails `invalid string key for flag --labels` with `note: key is empty`. The `from:` line ends with the line and column of the string, of the list item, or of the key:

```text no-copy
invalid string key for flag --labels
  from: config key "labels" in config file "shop.yaml", line 3, column 3
  note: key is empty
```

A list item binds as written, so `tags: ["a", ""]` binds the empty item.

## Top-level values and empty files

JSON requires an object at the top level (`top-level JSON value must be an object`), and YAML a mapping (`top-level YAML document must be a mapping`). A top-level `null` in JSON or YAML (`null`, `~`, `---`, or a standalone `...` in YAML) decodes to an empty object. An empty file, and a file of only spaces, tabs and line breaks, decodes to an empty config in every format. A file of only comments is empty too, except in JSON, which has no comments. JSON accepts only the whitespace of RFC 8259, so a form feed is a syntax error.

## HCL blocks

An unlabeled block decodes as a nested section keyed by its block type, so `server { port = 8080 }` matches the config key `server.port`. Three block forms fail to load the file with a decoder error:

| HCL input | Error |
|---|---|
| A labeled block, `server "web" { port = 1 }` | `block "server" has labels ["web"]`, with a `note: labeled blocks are not supported` line |
| A second `server { }` block | `duplicate block "server", first declared at line 1, column 1` |
| An attribute `server = 1` and a block `server { }` | `block "server" conflicts with the attribute of the same name at line 1, column 1` |

Each message starts with the position of the offending block, such as `line 5, column 1`.

A syntax or evaluation error from the HCL parser gives the parser's summary in line 1 and its detail as the `note:` line:

```text no-copy
tool: error: cannot parse config file "tool.hcl": line 1, column 11: Invalid expression
  note: Expected the start of an expression, but found an invalid expression token.
```

## HCL object keys

The HCL decoder rejects an object key written as a number and an object built with a `for` expression. HCL converts such a key to text in its own number format, which can change it (`1.10` becomes `"1.1"`). Each message starts with the position of the key or the `for` expression and carries the same `note:` line. A key that spans several lines is reported without its text (`object key must be a name or a quoted string`):

| HCL input | Error | Accepted form |
|---|---|---|
| `labels = { 1.10 = "x" }` | `object key 1.10 must be a name or a quoted string` | `labels = { "1.10" = "x" }` |
| `m = { for k in ["a"] : k => 1 }` | `an object built with a for expression is not supported` | `m = { a = 1 }` |

```text no-copy
tool: error: cannot parse config file "tool.hcl": line 1, column 12: object key 1.10 must be a name or a quoted string
  note: HCL turns a key that is not a string into text in its own format, which can change it (1.10 becomes "1.1")
```

A literal object with a repeated key, `labels = { a = "1", a = "2" }`, fails the same way as a repeated key in the other formats (`line 1, column 21: duplicate key "a", first declared at line 1, column 12`).

## Missing decoders

A named configuration target (an explicit `--config-file`, an environment variable, or `conga.ConfigExplicit(...)`) requires a registered decoder for its file extension. Resolving a target without a matching decoder returns a fatal error (exit 1) identifying the missing decoder or unsupported format. The config-file flag's help text appends `[decoders: .json, .yaml]` listing the registered extensions in sorted order, or `(no configuration decoder registered)` when no decoder is registered, and environment targets still appear in `session.CandidateConfigFiles()`.

## Isolation guarantee

Decoder packages import their wire-format library (e.g. `go.yaml.in/yaml/v4`, `github.com/pelletier/go-toml/v2`), keeping those dependencies out of core CONGA packages. Only the decoders an application registers are linked into its binary.
