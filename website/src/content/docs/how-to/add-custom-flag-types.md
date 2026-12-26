---
title: How to add custom flag types
description: Decode flag, environment, and config values into any type that implements encoding.TextUnmarshaler, declare tags that let each field customize a type, register a TypeParser with RegisterType, and use custom types as map values.
---

This guide builds a `relay` command with five flags, each of a type outside CONGA's built-in parsing: a port range, a route name checked against a pattern, a CIDR network, a map of named port ranges, and a cache size.

## Implement `encoding.TextUnmarshaler`

Implement `encoding.TextUnmarshaler`, one of the [interfaces CONGA decodes](/reference/domain-types/#domain-type-interfaces), with a pointer receiver:

```go
type TextUnmarshaler interface {
	UnmarshalText(text []byte) error
}
```

CONGA decodes every type that implements it, including standard library types such as `time.Time` and `netip.Prefix`. Here `*PortRange` implements it:

```go title="main.go" hidden={1-8}
package main

import (
	"context"
	"fmt"

	"github.com/conga-sh/conga"
)

type PortRange struct {
	Start int
	End   int
}

func (p *PortRange) UnmarshalText(text []byte) error {
	var start, end int
	if n, err := fmt.Sscanf(string(text), "%d-%d", &start, &end); err != nil || n != 2 {
		return fmt.Errorf("invalid port range %q, expected START-END", text)
	}

	p.Start, p.End = start, end

	return nil
}

type Relay struct {
	Ports conga.RequiredFlag[PortRange] `help:"Port range to listen on (START-END)"`
}

func (r *Relay) Run(ctx context.Context, session *conga.Session) error {
	ports := r.Ports.Get()
	fmt.Fprintf(session.Stdout(), "listening on ports %d-%d\n", ports.Start, ports.End)

	return nil
}

func main() {
	app := conga.New[Relay]().
		Name("relay").
		EnvPrefix("RELAY")

	if err := app.Run(); err != nil {
		app.Exit(err)
	}
}
```

```sh
$ relay --ports 8000-8100
listening on ports 8000-8100
```

The default help placeholder comes from the type name:

```sh {6}
$ relay --help
Usage:
  relay --ports=PORT-RANGE

Flags:
      --ports=PORT-RANGE  Port range to listen on (START-END) [env: RELAY_PORTS]
      --help              Show help
      --version           Show version
```

A generic type shows its name without the type arguments, so a flag of type `ID[User]` shows `--owner=ID`, and the [`placeholder` tag](/reference/struct-tags/) sets another text.

A command-line error from `UnmarshalText` is a `*conga.UsageError` (exit 2):

```sh error={2}
$ relay --ports 80
relay: error: invalid port range "80", expected START-END for flag --ports
```

:::caution
A TOML or HCL file gives a type with a numeric kind (`uint32`, say) the decoded number, so its parser sees the decimal text. In TOML, `mode = 0o644` reaches `UnmarshalText` as `"420"` and `0x0f` as `"15"`. In HCL, `mode = 0644` reaches it as `"644"`, because HCL has no octal literal and cannot parse `0x0f` or `0o644`. A parser that reads octal binds `"420"` as 0420 and fails `0o755` naming `"493"`.

Give a type whose written spelling matters, such as an octal file mode, a string kind. TOML and HCL users must then quote the value, and the parser receives it as written:

```go
type Mode string

func (m *Mode) UnmarshalText(text []byte) error {
	if _, err := strconv.ParseUint(string(text), 8, 32); err != nil {
		return fmt.Errorf("invalid file mode %q, expected octal digits", text)
	}

	*m = Mode(text)

	return nil
}
```

With this type, `mode = "0644"` binds `0644` in TOML and HCL, and an unquoted `mode = 0644` in HCL or `mode = 0o644` in TOML fails with `note: got an integer, but this setting takes a string` and `hint: quote the value`.

A numeric kind that takes hex or `0o` input can parse with base 0 (`strconv.ParseUint(s, 0, 32)`). Base 0 reads HCL `0644`, which arrives as `"644"`, as decimal 644, so it binds 0o1204.
:::

## Declare custom field tags with `TagSpecProvider`

Tags let one type serve fields with different rules, each declared next to its field. A route name and a tenant ID can both be of type `Slug`, each with its own `pattern`. The built-in `conga.File` declares `existing` and `glob` the same way.

Implement `conga.TagSpecProvider` to declare the tags:

```go
type TagSpecProvider interface {
	TagSpecs() []TagSpec
}
```

Each `conga.TagSpec` names a tag and its kind, and can carry a `Validate` function that CONGA runs on the tag's value at startup.

Implement `conga.ContextAwareTextUnmarshaler` to read the tag values:

```go
type ContextAwareTextUnmarshaler interface {
	UnmarshalTextWithContext(text []byte, decodeContext DecodeContext) error
}
```

CONGA passes `UnmarshalTextWithContext` a `conga.DecodeContext` with the field's tag values in `Tags`, and the session's `Stdin` and `Stdout` for a type that reads or writes them. CONGA also calls it to read a field's `enum` values, at startup for a type with `UnmarshalText` and a numeric kind or a `Bytes() int64` method, and during a run when the type has a `Canonical` method or the input's text form matches no listed value. Those calls get the field's `Tags`, an empty `Stdin`, and a nil `Stdout`. See [when CONGA parses the listed values](/reference/struct-tags/#when-conga-parses-the-listed-values).

:::caution
CONGA calls the unmarshaler for every occurrence of a repeated flag, and twice for a `bootstrap` field, once in each binding pass. An unmarshaler that reads a file or `Stdin` reads it each time. CONGA can't tell that a custom type does this, so keep the unmarshaler free of side effects and do the reading in `Run`, as `conga.File` does with `Reader`.
:::

Here `*Slug` implements both. `TagSpecs` declares a `pattern` tag whose `Validate` compiles it at startup, and `UnmarshalTextWithContext` matches each value against it:

```go title="main.go" ins={27}
type Slug string

func (s *Slug) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{
		Name: "pattern",
		Kind: conga.TagKindString,
		Validate: func(value string) error {
			_, err := regexp.Compile(value)

			return err
		},
	}}
}

func (s *Slug) UnmarshalTextWithContext(text []byte, decodeContext conga.DecodeContext) error {
	if pattern := decodeContext.Tags.String("pattern"); pattern != "" && !regexp.MustCompile(pattern).Match(text) {
		return fmt.Errorf("%q does not match %s", text, pattern)
	}

	*s = Slug(text)

	return nil
}

type Relay struct {
	Ports conga.RequiredFlag[PortRange] `help:"Port range to listen on (START-END)"`
	Route conga.RequiredFlag[Slug]      `help:"Route name" pattern:"^[a-z][a-z0-9-]*$"`
}
```

`Validate` has already compiled the pattern by the time `UnmarshalTextWithContext` runs, so `regexp.MustCompile` can't panic there. `Run` now also prints the route:

```sh
$ relay --ports 8000-8100 --route checkout-api
listening on ports 8000-8100
route checkout-api
```

```sh error={2}
$ relay --ports 8000-8100 --route Checkout_API
relay: error: "Checkout_API" does not match ^[a-z][a-z0-9-]*$ for flag --route
```

A pattern that doesn't compile stops the program at startup, before it reads any flag (exit 1). Here the field was given `pattern:"^[a-z"`:

```text no-copy error={1} wrap
relay: error: struct Relay field Route: tag "pattern": error parsing regexp: missing closing ]: `[a-z`
```

A misspelled tag stops it the same way:

```text no-copy error={1} wrap
relay: error: struct Relay field Route: unknown struct tag "patern"
  hint: did you mean "pattern"?
```

`conga-lint` reports the misspelled tag before you build. Because `Validate` runs only at startup, `conga-lint` leaves the bad pattern for the program to report.

## Register a parser with `RegisterType`

When a type from another package, such as `net.IPNet`, implements none of these interfaces, register a `conga.TypeParser` for it with `RegisterType`. A `TypeParser[U]` is a `func(raw string) (U, error)`, so `parseCIDR` below is a `TypeParser[net.IPNet]`. `conga.WithPredictor` attaches completion candidates to every field of that type:

```go title="main.go" ins={3,6-13,19-20}
type Relay struct {
	// ...
	Allow conga.OptionalFlag[net.IPNet] `help:"Network allowed to connect"`
}

func parseCIDR(raw string) (net.IPNet, error) {
	_, network, err := net.ParseCIDR(raw)
	if err != nil {
		return net.IPNet{}, fmt.Errorf("invalid CIDR %q", raw)
	}

	return *network, nil
}

func main() {
	app := conga.New[Relay]().
		Name("relay").
		EnvPrefix("RELAY").
		EnableCompletion().
		RegisterType(parseCIDR, conga.WithPredictor(predict.Values("10.0.0.0/8", "192.168.0.0/16")))
	// ...
}
```

`Run` prints `allowing <network>` when the flag is set:

```sh
$ relay --ports 8000-8100 --route checkout-api --allow 10.1.0.0/16
listening on ports 8000-8100
route checkout-api
allowing 10.1.0.0/16
```

```sh error={2}
$ relay --ports 8000-8100 --route checkout-api --allow 10.1.0.0
relay: error: invalid CIDR "10.1.0.0" for flag --allow
```

With the completion script loaded:

```text no-copy
$ relay --allow <Tab>
Network allowed to connect
10.0.0.0/8      192.168.0.0/16
```

## Use a custom type in a map flag

A map flag decodes each value the way it decodes a single flag value: through a registered `TypeParser`, the type's unmarshaler, or built-in parsing. The key's underlying type must be `string`. Here the value type is `PortRange`:

```go title="main.go" ins={3,9-12}
type Relay struct {
	// ...
	Expose conga.OptionalFlag[map[string]PortRange] `help:"Named port ranges to expose (NAME=START-END)"`
}

func (r *Relay) Run(ctx context.Context, session *conga.Session) error {
	// ...

	expose := r.Expose.Get()
	for _, name := range slices.Sorted(maps.Keys(expose)) {
		fmt.Fprintf(session.Stdout(), "exposing %s on %d-%d\n", name, expose[name].Start, expose[name].End)
	}

	return nil
}
```

Users repeat the flag:

```sh
$ relay --ports 8000-8100 --route checkout-api --expose web=80-90 --expose admin=9000-9010
listening on ports 8000-8100
route checkout-api
exposing admin on 9000-9010
exposing web on 80-90
```

Or separate entries with commas:

```sh
$ relay --ports 8000-8100 --route checkout-api --expose web=80-90,admin=9000-9010
listening on ports 8000-8100
route checkout-api
exposing admin on 9000-9010
exposing web on 80-90
```

A bad value names its key:

```sh error={2}
$ relay --ports 8000-8100 --route checkout-api --expose web=80
relay: error: value for key "web": invalid port range "80", expected START-END for flag --expose
```

With `parseCIDR` registered, a `map[string]net.IPNet` flag decodes its values through it too.

A slice or map type that implements `UnmarshalText`, such as `net.IP`, is one value: its unmarshaler decodes the whole flag value.

## Accept equal values that print differently

An [`enum` tag](/reference/struct-tags/#enum-values) accepts an input that is the same value as one it lists. Two values are the same when their canonical forms are equal. The canonical form is what a type's `Canonical() string` method (`conga.Canonicalizer`) returns. A type without that method is compared by its text form.

Here `CacheSize` prints the size as the user typed it, so the equal sizes `1024k` and `1m` have different text forms. `Canonical` returns the byte count, which is the same for both:

```go title="main.go" ins={33}
type CacheSize struct {
	text  string
	bytes uint64
}

var _ conga.Canonicalizer = CacheSize{}

func (c *CacheSize) UnmarshalText(text []byte) error {
	units := map[byte]uint64{'k': 1 << 10, 'm': 1 << 20}

	if last := len(text) - 1; last >= 0 {
		count, err := strconv.ParseUint(string(text[:last]), 10, 32)
		if unit, ok := units[text[last]]; ok && err == nil {
			c.text, c.bytes = string(text), count*unit

			return nil
		}
	}

	return fmt.Errorf("invalid cache size %q, expected a number ending in k or m", text)
}

func (c CacheSize) String() string {
	return c.text
}

func (c CacheSize) Canonical() string {
	return strconv.FormatUint(c.bytes, 10)
}

type Relay struct {
	// ...
	Cache conga.OptionalFlag[CacheSize] `help:"Response cache size" enum:"1m,2m"`
}
```

The `var _` line makes a misspelled `Canonical` method a compile error. `Run` prints `caching <size>` when the flag is set, and the `enum` accepts `1024k` as the listed `1m`:

```sh
$ relay --ports 8000-8100 --route checkout-api --cache 1024k
listening on ports 8000-8100
route checkout-api
caching 1024k
```

A size equal to none of the listed values fails:

```sh error={2}
$ relay --ports 8000-8100 --route checkout-api --cache 3m
relay: error: invalid value "3m" for flag --cache
  note: accepted values: 1m, 2m
```

:::caution
CONGA parses `CacheSize`'s `enum` values only while it checks an input, because `CacheSize` is a struct with no `Bytes() int64` method. A misspelled value therefore does not stop the program. With `enum:"1m,2g"`, the program runs, no input matches `2g`, and the rejection note still lists it. See [when CONGA parses the listed values](/reference/struct-tags/#when-conga-parses-the-listed-values).
:::

:::caution
A type that embeds another type gets the embedded type's methods, including `UnmarshalTextWithContext`, `MarshalText`, `String` and `Canonical`. If your outer type adds fields, declare these methods on it, so that it parses, prints and compares the added fields.
:::

## Know what users see

| Mistake | When it shows | Result |
|---|---|---|
| A value the parser or the type's unmarshaler rejects, from the command line | When the value is bound | Usage error naming the flag, exit 2 |
| The same rejection from the environment or a config file | When the value is bound | Exit 1, naming the flag and source |
| A misspelled custom tag, a tag value its `Validate` rejects, or a custom tag on a field of another type | Startup, on every run | `struct Relay field Route: tag "pattern": …` for a tag value its `Validate` rejects, or `unknown struct tag "patern"` with a `hint:` line, exit 1 |
| A field of a type with no parser, unmarshaler, or built-in support | Startup, on every run | `struct Relay field Allow: unsupported type net.IPNet`, with a `hint: register a parser with app.RegisterType` line, exit 1 |
| A `TypeParser` for a slice or map type | `RegisterType`, on every run | Panic: `conga: RegisterType does not accept map type map[string]main.PortRange; maps bind entry by entry, so register the key or value type instead` |

YAML scalars, JSON numbers, and booleans in every typed format reach a non-numeric custom type's parser, tags, and `Validate` method as written, so the type decides whether the value is valid. TOML and HCL numbers and TOML datetimes are rejected before the parser runs (`note: got an integer, but this setting takes a string`, `hint: quote the value`), because those decoders normalize their spelling. See [Value types](/reference/decoders/#value-types).

## Where to go next

- [Domain type interfaces](/reference/domain-types/#domain-type-interfaces): every interface, the decoding order, and the `TagSpec` and `DecodeContext` fields.
- [How to compute and shape completion candidates](/how-to/compute-completion-candidates/): choose where a type's candidates come from, and read field tags in its completion.
- [How to declare flags](/how-to/declare-flags/): the scalar, list, and map flags CONGA parses without a custom type.
- [How to read files and standard input](/how-to/read-files-and-stdin/): use the built-in `File`, `Dir`, `FileContent`, and `ByteSize` types.
- [Domain types](/reference/domain-types/): the built-in `File`, `Dir`, `FileContent`, and `ByteSize` types.
