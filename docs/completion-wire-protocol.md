# Completion Wire Protocol

- **Scope:** The contract between generated shell registration scripts (snippets) and the hidden completion entry point of a CONGA binary.
- **Consumers:** `internal/completion` drivers (bash, zsh, fish, powershell, elvish, nushell, export), the generated snippets, `conga.go` dispatch, and the conformance corpus.

---

## 1. Overview

Completion is a two-party protocol:

1. A **snippet** — the registration script emitted by `app completion <shell>` — intercepts the host shell's completion event, collects the words of the current command line, and invokes the CONGA binary.
2. The **entry point** — the hidden `__complete` command — runs the CONGA completion engine (`spec.Complete`) and prints the result in the framing of the requesting shell.

The engine (`internal/spec/completion.go`, `internal/tokenizer`, `predict/*`) is shell-agnostic and outside the scope of this document. This specification defines the wire contract between host shell snippets and the CONGA binary: invocation syntax, word semantics, environment variable sidebands, directives, styling, per-shell payload framing, and behavioral requirements.

## 2. Entry convention

```
<cmd> __complete <shell> <words...>
```

- `<shell>` — one of the six protocol shells: `bash`, `zsh`, `fish`, `powershell`, `elvish`, `nushell`. The identifier `export` is also accepted by the entry point as a direct request for the machine-readable framing (§7.1); it is a **framing-only target**: the dispatcher renders it via the unknown-shell fallback, and `completion.ParseShell` — which validates protocol shells only — rejects it.
- `<words...>` — zero or more words of the command line being completed, **excluding** the program name. The **last word is the word being completed** and may be empty (empty string argument). When `<words...>` is entirely empty, the word being completed is the empty string.
- The entry point is hidden: it never appears in help, completion candidates, or docs.

**Shell fallback.** If `<shell>` is empty, the entry point uses `CONGA_SHELL`, then the detected shell. If that gives no supported shell, or `<shell>` is not a supported identifier, the payload is rendered in the `export` framing (§7.1). Rationale: `export` is the canonical machine-readable presentation, and an unknown shell request must not produce an unparseable mixed stream. The fallback is silent (no stderr warning) to keep the completion hot path free of stdout/stderr pollution; tooling that requires strict validation uses `completion.ParseShell`, which accepts the six protocol shells only — `export` is a framing target, never a `ParseShell` result.

**Exit codes.** `0` on success, including zero candidates. `2` on internal error (engine panic recovery, unwritable stdout), with a diagnostic on stderr and no payload on stdout. The snippet treats any non-zero exit as "no completions".

## 3. Word semantics per shell

Every word reaches the engine with its quotes removed, the last one included, by the snippet or by the driver's `Patch`. The table names the exceptions.

| Shell | Word source | Quote handling |
|---|---|---|
| bash | Parsed by the snippet from `COMP_LINE` at `COMP_POINT`, with `COMP_WORDBREAKS` prefix handling applied by the driver's `Patch` seam (§7.2) | Quote state re-lexed by the engine from `COMP_LINE`; words passed via argv are unquoted |
| zsh | `words` array from the completion context, passed via argv | Words `1..CURRENT-1` are passed `${(Q)}`-unquoted. The last word is built from `$PREFIX$SUFFIX`: inside a quote opened at the start of the word, zsh leaves the text after the quote there and reports the quote in `compstate[quote]`, which the snippet forwards as `CONGA_ZSH_QUOTE` (§7.3). The text is `${(Q)}`-unquoted unless the quote is `'` (single-quoted text is literal). A quote opened mid-word (`--env="pro`) has no quote state; zsh rewrites `PREFIX` to escaped form (`--env=pro`) |
| fish | `commandline -opc` (minus the command) plus the current token from `commandline -ct` | Earlier words arrive unquoted. `commandline -ct` returns the current token raw, so the snippet passes it through `string unescape` (`My\ D`, `'My D`, and `"My D` become `My D`) inside a quoted substitution, which keeps it one argument even when it unescapes to a newline. A token `string unescape` rejects (a trailing `\`, an incomplete `\x` or `\u`) is passed raw; an empty token stays one empty argument |
| powershell | `$wordToComplete` plus the invocation words collected by the snippet | String elements arrive with their quoting resolved by PowerShell's parser (outer quotes, doubled ASCII and Unicode quotes, backtick escapes); the element under the cursor is re-parsed from the text before the cursor. Other elements (parameters such as `-f`, expandable strings, array literals) lose one leading and one trailing ASCII quote character. An empty element, and the empty word appended for a bare-space Tab, are passed as `''` under `Standard` or `Windows` argument passing and as `'""'` otherwise, since Windows PowerShell 5.1, PowerShell 7.0–7.2 without the feature, and `Legacy` mode drop a bare `''` (§7.5) |
| elvish | `@args` of the `edit:completion:arg-completer` invocation, minus the command name | Elvish has already tokenized; words arrive unquoted |
| nushell | `$spans` of the external completer, minus the command name (`$spans.0`) | Nushell passes spans raw, so the driver's `Patch` seam removes their quotes. `'`, `"`, and `` ` `` open a quote anywhere in a word, and quotes may stay open at the end. Text inside single quotes or backticks is literal. Inside double quotes, `\"`, `\\`, and `\$` lose their backslash. Outside quotes, a backslash is literal |
| export | Caller-defined (test tooling) | Caller-defined |

The engine receives these words verbatim as `spec.Complete` arguments; the last word becomes `Context.ToComplete`.

## 4. Environment variables

### 4.1 Host shell variables (Bash)

Set and exported by the bash snippet itself, consumed by the driver:

| Variable | Meaning |
|---|---|
| `COMP_LINE` | The current command line |
| `COMP_POINT` | Cursor offset (bytes) into `COMP_LINE`. bash counts characters in a UTF-8 locale, so the snippet replaces it with the byte length of the text before the cursor (`${#compline}` counted under `LC_ALL=C` inside a command substitution) before exporting it |
| `COMP_TYPE` | Readline completion type (`63` = successive-tab listing) |
| `COMP_WORDBREAKS` | Characters that break words for prefix handling |

### 4.2 Sideband

| Variable | Meaning | Default |
|---|---|---|
| `CONGA_SHELL` | Forces the target shell, overriding detection | *(unset)* |
| `<APP>_COMPLETION_ALIASES` | Shows (`1`/`true`) or suppresses (`0`/`false`) alias candidates; unset or unparseable shows them. Aliases are subcommand/flag aliases declared on the schema and predictor-supplied domain aliases marked with `predict.Item.Alias` | shown |
| `<APP>_COMPLETION_BARE_SPACE_FLAGS` | Restores (`1`/`true`) the flag candidates otherwise suppressed at a bare space in every shell; unset or unparseable keeps them suppressed. A command with no subcommands, positional arguments, or raw args has nothing else to offer, so its flags stay visible regardless | suppressed |
| `<APP>_COMPLETION_DESCRIPTIONS` | Shows (`1`/`true`) or suppresses (`0`/`false`) candidate descriptions in every framing; unset or unparseable shows them | shown |
| `CONGA_MERGE_FLAGS` | Merges (`1`/`true`) the `longhand flags`/`shorthand flags` tags into `flags` (zsh grouping) or keeps them apart (`0`/`false`). Unset or unparseable applies the shell's default | `true` for zsh, unset elsewhere |
| `CONGA_DESCRIPTION_LENGTH` | Maximum description length (runes) for fish/powershell clamping | `80` |
| `CONGA_TOOLTIP` | Enables (`1`/`true`) or disables (`0`/`false`) tooltip-style description rendering (powershell). Unset or unparseable keeps it off | off |
| `CONGA_COLOR` | Forces color styling in rendered output on (`1`/`true`) or off (`0`/`false`). Unset or unparseable defers to the standard variables (§4.3) | *(unset)* |
| `CONGA_ZSH_BANGHIST` | Set to `0` by the zsh snippet when the user's `banghist` option is off; a `!` inside double quotes is then inserted without a backslash (§7.3). Any other value keeps the escape | *(unset)* |
| `CONGA_ZSH_LIST_SEPARATOR` | Separator zsh renders between a match and its description, mirrored from the user's `list-separator` style; glob-escaped into zsh list-colors patterns. Empty, colon-containing, control-character-containing, or over-32-byte values fall back to the default | `--` |
| `CONGA_ZSH_QUOTE` | Set by the zsh snippet from `compstate[quote]`: the quote (`'` or `"`) the user opened at the start of the word being completed, so the driver continues and closes it (§7.3). Any other value counts as unquoted | *(unset)* |
| `CONGA_ZSH_STYLE_LIMIT` | Maximum candidates to inline-style in zsh | `300` |

The boolean variables above (`<APP>_COMPLETION_ALIASES`,
`<APP>_COMPLETION_BARE_SPACE_FLAGS`, `<APP>_COMPLETION_DESCRIPTIONS`,
`CONGA_MERGE_FLAGS`, `CONGA_TOOLTIP`, `CONGA_COLOR`) are parsed with Go's
`strconv.ParseBool`, the parser behind boolean flags and features. It accepts
`1`, `t`, `T`, `TRUE`, `true`, `True` and `0`, `f`, `F`, `FALSE`, `false`,
`False`. An empty value or any other spelling, such as `yes`, `on`, or `off`,
counts as unparseable.

`<APP>_` is the application completion environment prefix: the application
name in UPPER_SNAKE_CASE (an app named task reads `TASK_COMPLETION_*`), rooted
at the invoked binary when no name is configured, with a leading underscore
when the name starts with a digit (`7z` reads `_7Z_COMPLETION_*`).
`App.EnableCompletion` accepts
a `conga.CompletionEnvPrefix` option that overrides the derivation. The
`CONGA_*` variables in the table are engine and debug
surface, not per-application toggles. Sideband variables resolve from the
process environment of the completion invocation, which describes the invoking
shell session.

### 4.3 Standard

`NO_COLOR` and `CLICOLOR=0` disable color styling (checked in that order after `CONGA_COLOR`).

### 4.4 Command-line transfer convention

Command-line words are transferred strictly via argv (§3) or standard host shell mechanisms (`COMP_LINE` in bash); CONGA does not define custom environment variables to transport full command-line strings.

## 5. Directives

Directives are shell-agnostic instructions about how to treat the candidate stream. The engine's `predict.Directive` bit flags map onto the wire vocabulary:

| Token | Engine bit | Semantics |
|---|---|---|
| `nospace` | `DirectiveNoSpace` | Do not append a space after inserting a candidate. Additionally implied per candidate when its value ends with `=` or `/` |
| `noprefix` | *(adapter-level)* | Candidate values are complete word replacements: the shell must replace the entire current word instead of appending after its typed prefix. Emitted for attached-value completion (`--flag=<TAB>` → values are `--flag=value`) |
| `keeporder` | `DirectiveKeepOrder` | Preserve engine candidate order; do not let the shell re-sort. bash runs `compopt -o nosort` (4.4 or later; older bash sorts), zsh adds the candidates in unsorted (`-V`) groups, so the order holds within each tag group, and lists candidates that have a description before those that don't. PowerShell and nushell show candidates in the order given. fish and elvish have no per-completion order control and always sort |

`DirectiveError` and the engine's `Usage` field surface as **messages** (§7): the usage string, or the literal `ERROR` when usage is empty. `DirectiveNoFileCompletion` is carried on the engine's `Result` and has no wire representation.

## 6. Style vocabulary

Candidates carry an optional `style` — a space-separated token string from a closed vocabulary (see `internal/style`):

- Attributes: `bold`, `dim`, `italic`, `underlined`, `blink`, `inverse`
- Foreground: `black red green yellow blue magenta cyan white`, `bright-*` variants
- Background: `bg-*`, `bg-bright-*` variants, `fg-default`/`bg-default`
- Extended: `color0`–`color255`, `#rrggbb`, `rgb(r,g,b)`

Tokens match case-insensitively, and tokens outside the vocabulary are ignored.

Path candidates styled from `LS_COLORS` (`style.ForPathExt`, `ForDirectory`, `ForExecutable`, `ForSymlink`, `ForOrphanSymlink`) carry tokens too. The predictors honour the `di`, `ln`, `or`, and `ex` indicators and the `*<suffix>` entries, in `ls` precedence. A symlink takes `or` when its target is missing (falling back to the link style) and `ln` otherwise. Under `ln=target` a live link is styled as its target, judged by the target's name, and an orphan without `or` renders plain (`fg-default`). Directories take `di`, and executable files take `ex`, which outranks their suffix entry. Other files take the last `*<suffix>` entry the name ends with, matched case-insensitively. Without an entry the built-in styles apply: bold blue directories, green executables, cyan links, and the built-in extension colors. Other indicators (`fi`, `no`, `pi`, `so`, `bd`, `cd`, `su`, `sg`, `tw`, `ow`, `st`, `mh`, `ca`) are ignored. The entry's SGR codes are translated into this vocabulary (`01;36` → `bold cyan`, `38;5;208` → `color208`, `38;2;r;g;b` → `#rrggbb`, `48;…` → the `bg-` form, `39`/`49` → `fg-default`/`bg-default`). A `0` (reset) clears the codes before it (`01;31;0;32` → `green`), and codes the vocabulary has no token for (`8`, `9`, ...) are dropped. An entry that leaves no token (`00`, `08`) styles the candidate `fg-default`, so it still overrides the built-in colors.

Drivers translate tokens to each shell's native styling (ECMA-48 SGR numbers for bash/zsh; backtick-escaped SGR for powershell; none for fish; elvish `styled` token strings per §7.6; nushell `{fg,bg,attr}` records per §7.7). The default palette lives in `style.Theme` (type `Palette`).

## 7. Per-shell framing

Tabs, newlines, and carriage returns are removed at the start and end of a candidate field, so a value read from CRLF lines (`prod\r`) inserts as `prod`. Inside the field each one becomes a space, and a CRLF pair a single space. The engine applies this to every value and display before any framing (`export` included); each driver applies it again to the fields it frames, descriptions included. A value with these characters inside is therefore inserted with spaces in their place: a file whose name contains a tab or newline completes to a name that does not exist. The trailing-space rule (§5) applies to the cleaned value, so `dir/\n` inserts `dir/` with no space. A candidate whose value is empty after cleaning (`""`, `"\r\n"`) is dropped before any framing, in every shell; zsh also drops a value left empty by its stray-`\x1f` cleaning (§7.3). It has no insertion text, and a blank candidate next to a real one would keep bash and zsh from inserting the only real match.

### 7.1 `export` — JSON (machine-readable oracle)

Single-line JSON object, no trailing newline:

```json
{
  "candidates": [
    {"value": "deploy", "display": "deploy", "description": "Deploy service", "style": "blue", "tag": "commands"}
  ],
  "directives": {"keeporder": false, "messages": ["<usage>"], "noprefix": false, "nospace": false},
  "usage": ""
}
```

- Candidate fields `value` and `display` are always present; `description`, `style`, `tag` are omitted when empty; `alias` is present only for alias candidates (`"alias":true`). Array order is engine order.
- `directives` is always complete: the three booleans and the `messages` array (possibly empty).
- `usage` is always present (empty string when none).
- Strings are escaped per RFC 8259 by the zero-dependency escaper (`encoding/json` is restricted by the linker-friendly dependency boundaries). Control characters use `\u00XX`; the exact minimal-escape set is defined by the escaper's tests.
- The powershell framing is identical **plus** an `sgr` field per candidate (ECMA-48 SGR parameter numbers, e.g. `"1;31"`, present when `style` is non-empty and color is enabled).

### 7.2 `bash` — line-oriented

```
D\t<directive tokens>
[M\t<message>]
C\t<candidate line>...
```

- **Directive Line (`D`)** — `D\t<tokens>`: directive tokens, space-separated, drawn from the closed vocabulary `nospace`, `noprefix`, `keeporder`, `default`. Always present as the first line; empty tokens string when there are no directives (`D\t`). `default` is bash-only and appears alone. When the cursor sits at a redirect target (the word after `>`, `>>`, `2>`, `<`, `&>`, or any other redirection operator, including a target attached to its operator as in `>out`), the driver's Patch pass detects it in the re-lexed `COMP_LINE`, the engine generates no candidates, and the framing is `D\tdefault` with no `C` lines. The snippet then runs `compopt -o default +o noquote`, so readline completes filenames and quotes the names it inserts.
- **Message Line (`M`, optional)** — `M\t<message>`: present exactly when a message exists. bash has no message widget; to uphold the hard invariant of zero terminal leakage (no unmanaged stdout/stderr pollution), the snippet does not print `M` lines during interactive completion (they are consumed internally by test harnesses or discarded during normal readline tab-completion).
- **Candidate Lines (`C`)** — `C\t<candidate>`: one line per candidate:
  - Normal mode: the value, rendered in the quote state of the word being completed. The driver first strips `wordbreakPrefix`, the quotes-resolved text that readline leaves in place. It ends after the last `COMP_WORDBREAKS` character outside quotes and escapes, or before that character when it is `@`, because readline replaces the `@` along with the text after it. When a quote still open at the end of the word comes later than that character, the prefix runs up to the quote instead (`--flag=` for `--flag="pro`, empty for `"My Dir/in` and `My\ Dir/in`).
    - Unquoted word: whitespace, shell metacharacters, and `!` (history expansion) are backslash-escaped (`My\ Dir/`, `a\!b`), as bash's own filename completion does. A leading `~` stays unescaped so tilde expansion survives.
    - Open `"`: `"`, `\`, `$`, and `` ` `` are backslash-escaped, and `!` is written as `"\!"` (closing and reopening the quote, since `!` stays live inside double quotes).
    - Open `'`: every character is literal; `'` is written as `'\''`.
    - A quote left open is closed after a complete value (one that takes a trailing space) and left open for directories, `=`-terminated values, and a collapsed shared prefix. Readline also appends the closing quote after a single match unless the character before the cursor already is that quote, so a directory completed inside a quote shows as `"My Dir/"`; completing again inside it keeps the path.
  - Successive-tab mode (`COMP_TYPE=63`): `<display>\t<value>\t<description>` (tab-delimited, unquoted fields; description may be empty). The snippet renders `display (description)` for Readline's listing and uses the second field for insertion.
- Tabs, newlines, and carriage returns in values, displays, and descriptions are cleaned per the §7 rule (line-oriented framing cannot carry them raw).
- The snippet must not write to stdout/stderr beyond `COMPREPLY` assignment (zero terminal leakage is a hard invariant).

### 7.3 `zsh` — record stream for `_describe`

Line-based records with ASCII Unit Separator `\x1f` (US, byte 31) as the field delimiter. `\x1f` cannot occur in shell words or help text; tabs, newlines, and carriage returns in fields are cleaned per the §7 rule, and a stray US is cleaned the same way defensively. The snippet reads lines with `${(f)}` and splits fields on `\x1f`.

```
D\x1f<tok[,tok...]>\x1f<usage>
[L\x1f<list-colors-spec>]
[M\x1f<message>]
[C\x1f<tag>\x1f<display>\x1f<description>\x1f<value>\x1f<sgr>]
[C\x1f<tag>\x1f<display>\x1f<description>\x1f<value>\x1f<sgr>]
...
```

- `D` (directives) — always the first line. `<tok[,tok...]>` is a comma-joined subset of the directive vocabulary (empty when none); `<usage>` is the raw usage string (may be empty; metadata only — the user-visible usage reaches the shell through the message stream). The `noprefix` token is implied when the word being completed is empty and candidates exist: bare-space completion must not auto-insert into the buffer, while completing a typed prefix inserts normally.
- `L` (list-colors) — at most one line, directly after `D`, present when color is enabled (`CONGA_COLOR`/`NO_COLOR`/`CLICOLOR=0`): a zsh `list-colors` specification of colon-joined entries — one two-tone entry `=(#b)(<display>)([ ]## <sep> *)=0=<valueSGR>=<descSGR>` and one display-only entry `=(#b)(<display>)=0=<valueSGR>` per candidate (empty `<valueSGR>` for unstyled candidates pins their rows against user-configured list-colors defaults), closed by the description-column catch-all `=(#b)(*)([ ]## <sep> *)=0==<descSGR>`. `<sep>` is the separator zsh renders between a match and its description — the user's `list-separator` style forwarded as `CONGA_ZSH_LIST_SEPARATOR` (default `--`) — glob-escaped and surrounded by single spaces. Display strings are glob-escaped (`\[]*?()|^~#<>:`); `<valueSGR>` is the candidate's SGR (falling back to the theme's value style), `<descSGR>` the theme's description style. Candidate entry pairs are capped by `CONGA_ZSH_STYLE_LIMIT` (a negative limit is unlimited). Forwarded to `zstyle ":completion:${curcontext}:*" list-colors "${L_spec}"`.
- `M` (message) — zero or more lines; the snippet forwards each to `_message -r "<message>"`. The driver folds the usage string into the message stream (deduplicated against the engine's messages, which already carry it on `DirectiveError`); messages are wrapped in the theme's usage style (dim) closed by the default-foreground reset when color is enabled, and plain otherwise.
- `C` (candidate) — one line per candidate, stably grouped by tag in order of first appearance (untagged candidates last), in engine order within a group:
  - `tag` (may be empty)
  - `display` (raw display string)
  - `description` (may be empty; never clamped — zsh manages its own list truncation)
  - `value` (the value to insert into the buffer): framing characters sanitized and, for an unquoted word, zsh metacharacters backslash-escaped (quoted words: see the snippet mapping below) — the set `"`, `'`, `\`, `$`, backtick, `|`, `&`, `;`, `<`, `>`, `(`, `)`, `[`, `]`, `{`, `}`, `*`, `?`, `!`, `^`, `#`, and space — while `=`, `/`, and a leading `~` stay verbatim so attached values, directory candidates, and tilde expansion survive; a trailing space is embedded unless the `nospace` directive is set or the value ends with `=` or `/`. The snippet escapes colons for `_describe`, which treats them as the value/description separator.
  - `sgr` (ECMA-48 parameter numbers of the candidate's style; empty when unstyled or color is disabled — informational, list coloring flows through the `L` zstyle)
- Snippet mapping: `noprefix` in the `D` tokens sets `compstate[insert]=''` (values are complete replacements); the `L` spec is forwarded verbatim **unless the user configured a non-empty `list-colors`**; `zstyle ":completion:${curcontext}:*" group-name ''` is set **only when the user has not configured a non-empty `group-name`**; `M` lines go to `_message -r`. Probe-before-set hygiene: the snippet first deletes only its own prior definitions (`zstyle -d` matches the pattern literally, never user styles) and then inspects the user's styles for the current context (`zstyle -a ":completion:${curcontext}:"`). An empty style value (for `list-colors`, Oh-My-Zsh's default) counts as "not configured", so engine defaults still apply. Suppression sidebands: the snippet reads the `verbose` and `show-aliases` zstyles (`zstyle -T`, true when unset; `show-aliases` is the go-task convention) and passes `<APP>_COMPLETION_DESCRIPTIONS=0` / `<APP>_COMPLETION_ALIASES=0` (through the wrapper-provided `app_env_prefix`) inline to the `__complete` invocation only, never exporting them into the user's shell. The `bare-space-flags` style restores the otherwise-suppressed bare-space flags and is read with `zstyle -t` against `yes true 1 on`, so only an explicit truthy value forwards `<APP>_COMPLETION_BARE_SPACE_FLAGS=1`. The `list-separator` style is read the same way (`zstyle -s`) and forwarded as `CONGA_ZSH_LIST_SEPARATOR` so the patterns match the rendered separator. `compstate[quote]` is forwarded as `CONGA_ZSH_QUOTE` when the word being completed opens with a quote, and `CONGA_ZSH_BANGHIST=0` when the `banghist` option is off. The driver renders each `value` for that state, inserted verbatim through `-Q`: an unquoted word backslash-escapes the set listed under `value`; inside `"` only `"`, `\`, `$`, and `` ` `` are escaped, plus `!` unless `CONGA_ZSH_BANGHIST=0` (under `nobanghist` a backslash before `!` would stay in the word); inside `'` every character is literal and `'` is written as `'\''`. The open quote is closed before the trailing space of a complete value and left open otherwise (directories, `=`). `_describe` removes one level of backslash escapes from match values and cuts them at an unescaped colon, so the snippet escapes `\` and `:` once more in the values it passes to `_describe` (not to the untagged `compadd` call). Candidates are grouped by non-empty `tag` into one `_describe -t <tag> "<tag>" displaysArr valuesArr -Q -S ''` call per tag (any candidate count); elements of `displaysArr` are formatted `<display>:<description>` when the description is non-empty, with embedded colons escaped as `\:`; untagged candidates fall through to `compadd -Q -S '' -a valuesArr`. With `keeporder` in the `D` tokens, the call becomes `_describe -V -t <tag> "<tag>" displaysArr valuesArr -V <tag> -Q -S ''` (the leading `-V` applies when descriptions are shown, the trailing one when the `verbose` style is false), wrapped in a temporary `zstyle ":completion:${curcontext}:<tag>" list-grouped false` that is deleted afterwards so candidates sharing a description are neither merged nor reordered; untagged candidates use `compadd -V conga-values -Q -S '' -a valuesArr`. Word handling is described in §3; no CLI-side quote re-lexing happens.
- Flag tag merging (§4.2) happens driver-side before framing: with merging active (default-on for zsh), `shorthand flags` and `longhand flags` candidates are re-tagged `flags`.

### 7.4 `fish` — native `complete` feed

```
<value>\t<description>
<value>\t<description>
...
```

- One line per candidate: value, tab, description. When description is empty, the trailing tab is omitted (`<value>\n`). No directives header, no messages (fish has no channel for either; `nospace` is ignored).
- Description clamping: only the first line of a multi-line description is kept, trimmed; truncated to `CONGA_DESCRIPTION_LENGTH` runes with `...` appended when the limit is exceeded (hard cut without ellipsis when the limit is ≤ 3).
- Tabs, newlines, and carriage returns in values and descriptions are cleaned per the §7 rule to protect fish's tab-separated record parser.

### 7.5 `powershell` — JSON

Identical schema to `export` (§7.1) plus the per-candidate `sgr` field. The fields carry the final presentation content for the snippet's `[System.Management.Automation.CompletionResult]::new(...)` mapping: `value` is the completion text, `display` the list-item text, and `description` the tooltip text.

- **Insertion values.** Tabs, newlines, and carriage returns are cleaned per the §7 rule, in the value, display, and description alike. A value is quoted in single quotes when it contains whitespace, a PowerShell metacharacter (`` ` {}()[]*$?\"|<>&,;# ' ``), or a Unicode quote (U+2018–U+201B, U+201C–U+201E), or when it starts with `@` (splatting) or a Unicode dash (U+2013–U+2015, which PowerShell's parser accepts as a parameter dash; the quoting is defensive and keeps the value literal). Inside the quotes every character PowerShell reads as a single quote (`'` and U+2018–U+201B) is doubled (`it’s` → `'it’’s'`); and a trailing space is appended unless the `nospace` directive is set or the value ends with a delimiter (`/`, `=`). The trailing space also depends on the candidate set when two or more candidates exist. If all sanitized values share the first UTF-16 code unit of their lowercased first rune, at least one needs quotes, and not all are quoted with a trailing space, quoted values omit their trailing space. Any plain value that another candidate continues with a space (ignoring case), such as `README` beside `README (copy)`, omits its trailing space too. Quoting itself stays the same. Without this rule, PSReadLine's `GetUnambiguousPrefix` treats a space-terminated quoted value as unquoted and fails to share a prefix across mixed sets, or inserts the separator space of a continued plain value. Empty-value candidates never reach the framing (§7).
- **List-item text.** Normal mode renders `display (description)` — the description clamped per `CONGA_DESCRIPTION_LENGTH` —; tooltip mode (`CONGA_TOOLTIP`) renders the bare display and moves the description into the tooltip. When two or more candidates exist, their sanitized values do not all share the first UTF-16 code unit of their lowercased first rune, and all list-item texts as sent (including SGR escape sequences) do share that unit, the driver prepends one space to the first candidate's list-item text. When insertion values share no prefix, PSReadLine's `GetUnambiguousPrefix` falls back to the shared prefix of `ListItemText` and inserts it into the command line, which would inject SGR escape sequences, shared display prefixes, or a UTF-16 high surrogate shared by emoji. The leading space breaks that prefix so PSReadLine shows the list instead. `HandleNewlinesForPossibleCompletions` trims each list item before drawing, so the space never renders.
- **Tooltip text.** Tooltip mode carries the clamped description; normal mode carries a single space placeholder.
- **Styling.** When color is enabled, styled segments are wrapped in backtick-escaped SGR sequences (`` `e[<params>m<text> ``): the display segment uses the candidate's style tokens (falling back to the theme's default value style), the description segment the theme's default description style; a rendering that emitted any escape sequence ends with the full reset (`` `e[0m ``). Color-disabled output (`CONGA_COLOR=0`, `NO_COLOR`, `CLICOLOR=0`) is plain text.
- **`sgr` field.** The ECMA-48 SGR parameter numbers of the candidate's raw style tokens (e.g. `"1;31"`), present when the style is non-empty and color is enabled.
- **Empty-string fallback.** List-item and tooltip text fall back to a single space: PowerShell's `CompletionResult` requires non-empty strings, and a completion with an empty `ToolTip` is silently discarded along with its candidates.
- **Snippet contract.** The completer collects the cursor-truncated `CommandElements`. A `StringConstantExpressionAst` element contributes its parser-resolved `Value`; an element the cursor cuts is re-parsed from the text before the cursor (`[Parser]::ParseInput("x <text>")`) and contributes that element's `Value` when it parses to one string constant. Every other element contributes its raw `Extent.Text` with one surrounding ASCII quote stripped from each end and `` `, `` unescaped. Empty results are restored as an empty argument. The completer drops the program name, appends an empty word when `$wordToComplete` is empty, and invokes `& <target> __complete powershell <words>` with stderr suppressed. The empty argument is `''` when `$PSNativeCommandArgumentPassing` is `Standard` or `Windows` and `'""'` otherwise (the variable is unset in Windows PowerShell 5.1 and in 7.0–7.2 without the feature, which behave like `Legacy` and drop a bare `''`). The single-command form registers the completer function for the command name; the multi-command form assigns one scriptblock — invoking the binary under the name the user typed with a `.exe` suffix stripped — shared by one `Register-ArgumentCompleter -Native` line per name and alias (the `.exe` variant active on Windows, commented elsewhere). The payload is piped through `ConvertFrom-Json`, the `candidates` array mapped to `CompletionResult` objects (literal `` `e[ `` sequences resolved to real escapes), and an empty or failed invocation returns `""` so PowerShell's default file completion is suppressed.

### 7.6 `elvish` — JSON for `edit:complex-candidate`

Single-line JSON object, no trailing newline:

```json
{"usage":"","messages":[],"descriptionStyle":"dim","candidates":[{"value":"serve","display":"serve","description":"start web server","codeSuffix":" ","style":"blue"}]}
```

- All four top-level fields are always present, and every candidate carries all five fields (`value`, `display`, `description`, `codeSuffix`, `style`) — no omission. Array order is engine order.
- `descriptionStyle` is the theme's default description style in elvish vocabulary (`dim` by default); the snippet styles the ` (description)` suffix with it.
- **Candidate style.** The style token string in elvish `styled` vocabulary. Elvish (0.21) accepts named colors, `bright-*` variants, `bg-*`/`bg-bright-*` variants, the attributes `bold dim italic underlined blink inverse`, `default`, `fg-default`/`bg-default`, the indexed palette `color0`–`color255`, and `#rrggbb` — but not `rgb(r,g,b)`. The driver converts both truecolor forms (`#rrggbb`, `rgb(r,g,b)`) to the nearest indexed `colorN`, lower-cases the other vocabulary tokens, and drops unknown ones. A style with no token left renders as `default`.
- **`codeSuffix`.** `" "` normally; `""` when the nospace directive applies to the value (§5, including the implied trailing-`=` rule).
- **Sanitization.** Newlines, carriage returns, and tabs in value, display, and description are cleaned per the §7 rule (the completion UI cannot render them). Descriptions are clamped per `CONGA_DESCRIPTION_LENGTH` (`TrimmedDescription`).
- **Usage rule.** `usage` is cleared to `""` when any candidates exist; it is only sent for the zero-candidate error case, where `messages` carries the usage string (or the literal `ERROR` when usage is empty).
- **Snippet contract.** Registers one shared lambda per command name and alias via `set edit:completion:arg-completer[<name>] = $completer~` (names quoted when they contain metacharacters). The lambda sets `CONGA_SHELL=elvish`, invokes `<target> __complete elvish <words...>` — the arg-completer's `@args` minus the command name, passed via argv only (no stdin piping) — and `from-json`s the payload. To enforce terminal display purity, usage and diagnostic messages are omitted during completion, and each candidate renders as `edit:complex-candidate <value> &display=(styled <display> <style>)<styled " (description)" descriptionStyle> &code-suffix=<codeSuffix>`. An empty candidate style renders as `default`.

### 7.7 `nushell` — JSON records for the external completer

Bare JSON array of records, no trailing newline (nushell's `from json` produces the list the external completer returns):

```json
[{"value":"commit ","display":"commit","description":"record changes","style":{"fg":"#008000"}}]
```

- **No directives channel.** Nushell's external-completer contract has no directive, message, or usage channel: nospace is expressed by the trailing space baked into `value`; `noprefix`/`keeporder` have no effect; messages and usage are silently dropped as the host completer lacks a presentation channel for them.
- **Insertion values.** The record's `value` is inserted into the command line verbatim, so it is pre-quoted by the driver for direct insertion: tabs, newlines, and carriage returns are cleaned per the §7 rule; values containing any of `` { } ( ) [ ] < > $ & " ' | ; # \ ` `` or a space are wrapped in double quotes with `\` and `"` backslash-escaped; a leading `~` stays outside the quotes (`~"my dir"`). A trailing space is appended after the closing quote unless the nospace directive applies (§5, including the implied trailing-`=` rule).
- **List item and description.** `display` is the list-item text, cleaned per the §7 rule. `description` is omitted when empty; it is cleaned per the §7 rule first (flattening multi-line descriptions — unlike fish's and elvish's first-line cut), and the flattened text is clamped per `CONGA_DESCRIPTION_LENGTH` with `...`.
- **`style` field.** Optional object per nushell's `ansi --escape` record format — `{"fg": ..., "bg": ..., "attr": ...}` — omitted entirely for unstyled candidates. `fg`/`bg` are nushell color names or hex `#rrggbb`; `attr` is a string of single-letter attributes: `b` bold, `d` dimmed, `i` italic, `u` underline, `r` reverse, `l` blink (concatenated, e.g. `ub`).
- **Color conversion.** CONGA tokens map to nushell's vocabulary: named colors pass through; `bright-*` foregrounds map to nushell's `light_*` names (`bright-red` → `light_red`, `bright-black` → `dark_gray`, `bright-white` → `white`); indexed colors `color0`–`color255` convert to hex via the xterm 256-color palette (16 base colors, the 6×6×6 cube at levels `0x00 0x5f 0x87 0xaf 0xd7 0xff`, the 24-step grayscale ramp `8+10n`); truecolor tokens (`#rrggbb`, `rgb(r,g,b)`) normalize to hex. Attribute tokens map to the single letters above.
- **Snippet contract.** Defines `let <name>_completer = {|spans| ... }` with the `let` identifier sanitized to `[A-Za-z0-9_]` (every other rune → `_`, empty → `_`). The script embeds no target command name and invokes the command word the user typed (`$spans.0`). The closure sets `CONGA_SHELL=nushell` and returns `null` without invoking the binary when the span before the word being completed is a file redirection operator (`o>`, `out>`, `e>`, `err>`, `o+e>`, `e+o>`, `out+err>`, `err+out>`, and each `>>` form), so nushell completes the redirect target as a file path. An operator attached to its target (`o>out`) is one ordinary argument span in nushell and completes as one. Otherwise the closure drops the command name (the first span — §3), invokes `^$spans.0 __complete nushell ...$words` and pipes through `from json`. Registration is global: nushell's `completions.external.completer` is one closure shared by all external commands, so the snippet merges defensively — `mut current = (($env | default {} config).config | default {} completions)`, `$current.completions = ($current.completions | default {} external)`, then `$current.completions.external = ($current.completions.external | default true enable | upsert completer { if $in == null { $<name>_completer } else { $in } })` (the `upsert` guard chains a user's existing completer and works around nushell issue #15654), and finally `$env.config = $current`. Enabling requires sourcing a real file (nushell cannot pipe-eval): the enable instructions save the snippet to a file and `source` it.

## 8. Behavioral invariants

Each driver must satisfy specific behavioral requirements across target environments (verified by the test corpus and real-shell integration suites):

1. **bash** — redirect targets complete filenames (`echo test >[TAB]` offers files through readline's default completion, and no subcommand or flag candidates leak); `COMP_WORDBREAKS`-aware prefix trimming (a `--flag=` prefix is not re-inserted); common-prefix collapsing on multi-candidate insert; successive-tab description listing; `compopt nospace`; zero stdout leakage.
2. **zsh** — no unwanted character insertion into the buffer; flag color zstyle; tag-grouped menus; flag tag merging default-on; ActiveHelp messages; honoring the user's own `menu` and `format` styles.
3. **fish** — tab-separated value/description with description clamping; no trailing-space anomalies.
4. **powershell** — `Register-ArgumentCompleter -Native` registration (including `.exe` handling on Windows); tooltip mode; color-disable mode; suppression of the default file completion.
5. **elvish** — terminal display purity (no unmanaged stdout/notify pollution or prompt displacement); styled complex-candidate rendering with description suffix; `codeSuffix`-based nospace; no patching (elvish tokenizes itself and does its own prefix filtering); a path-qualified command word (`./name`, `/path/name`) falls back to file completion because elvish keys `edit:completion:arg-completer` on the literal word.
6. **nushell** — insertion-ready pre-quoted values (metacharacter quoting, `~`-outside-quotes rule); trailing-space-in-value nospace; defensive global external-completer registration that preserves a user's existing completer; redirect targets after `o>`, `e>`, `o+e>` and their long and `>>` forms complete file paths; dequoting `Patch` seam for raw spans.
7. **Engine** — shell-uniform bare-space flag suppression (subcommands/args offered at a bare space, flags reserved for the `-` prefix, restored per user through the application-prefixed `<APP>_COMPLETION_BARE_SPACE_FLAGS` sideband); tag vocabulary (`commands`, `longhand flags`, `shorthand flags`, `values`, `arguments`); negatable `--no-*` candidates; map key dedup; deprecated/hidden filtering; single-command `completion` gating; alias and description suppression through the application-prefixed `<APP>_COMPLETION_ALIASES`/`<APP>_COMPLETION_DESCRIPTIONS` sidebands applied once before framing.

## 9. Conformance corpus

`internal/completion/testdata/corpus/` stores JSON fixtures captured through the live stack at the `predict.Result` level. Each fixture records the input words and command line (`words` and `compline`), the shell-independent engine result (items with value/display/description/style/tag, directive bits, usage), and serves as the oracle for driver conformance tests: feeding the recorded result into a driver's formatter must yield output equivalent to the recorded items modulo the framing of §7.

`internal/completion/testdata/golden/<mode>/<fixture>.golden` holds the formatted output of every corpus fixture in every framing mode (a shell, or a shell with sideband variables set, such as `bash_successive_tabs`). `TestConformance_GoldenReplay` sets `COMP_LINE` and `COMP_POINT` from the fixture, patches `words` through the session's `Patch`, and formats with the last patched word before comparing byte for byte. `task generate` regenerates them.

`internal/completion/testdata/snapshots/{elvish,nushell}/` additionally stores formatter-level fixtures for the elvish and nushell framings (§7.6, §7.7). Each fixture records the wire-shaped input and the expected output; the elvish/nushell conformance tests assert byte equivalence against them, modulo the documented framing rules — the §5 rule that a trailing `=` implies nospace (a space after `=`-suffixed values is not inserted), and the §7.6 truecolor normalization (`#rrggbb`/`rgb()` tokens are normalized to the nearest indexed `colorN`).
