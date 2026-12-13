# Testing Guidelines & Style Guide

This document outlines the conventions and architectural style for writing tests in CONGA.

The rules below are hardening-phase requirements (see [AGENTS.md §1](../AGENTS.md)). During the prototype phase, tests must still assert real behavior and pass; their conformance to this guide is cleaned up when the change is hardened, typically before the pull request.

---

## 1. Single Responsibility per Test / Subtest

Every test function (`TestXxx`) or subtest (`t.Run`) must test **exactly one scenario or execution path**.

- **No Multi-Step Tests**: Never combine multiple sequential commands or executions (e.g. `// 1. ...`, `// 2. ...`) into a single test function or `t.Run` block.
- **Isolated Subtests**: When testing variations or edge cases of a feature, create dedicated `t.Run("descriptive name", func(t *testing.T) { ... })` blocks.
- **Zero Variable Shadowing/Reuse**: Each subtest must construct its own fresh inputs, schemas, and structs to guarantee zero state leakage across cases.

### Example (Good)
```go
func TestSliceEnumValidation_Issue03(t *testing.T) {
	t.Parallel()

	t.Run("valid slice enum elements", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SliceEnumCLI]().Name("app").Args([]string{"--format", "json,yaml"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
	})

	t.Run("invalid slice enum element", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SliceEnumCLI]().Name("app").Args([]string{"--format", "json,xml"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `invalid value "xml" for flag --format`, err.Error())
		assert.Equal(t, `accepted values: json, yaml`, errlines.Note(err))
	})
}
```

---

## 2. Arrange-Act-Assert (AAA) Whitespace Formatting

All tests must follow a strict three-phase visual structure separated by blank lines. Keep setup, the invocation under test, and verification visually distinct without adding phase-label comments:

1. **Arrange (Setup)**:
   - Define test data, declare target structs, build schemas, and prepare input argument slices.
2. **Act (Execution)**:
   - Exactly one invocation under test (e.g. `err := app.Run()`, `err = app.RunContext(ctx)`). When the exit mapping itself is under test, `app.Exit(err)` is the invocation; the `Run` that produces its error input is setup, followed immediately by its precondition assertion.
   - Must be preceded by a blank line and followed by a blank line.
3. **Assert (Verification)**:
   - All `assert.*` statements verifying the outcome of the Act step.

```go
	cli := new(SimpleAppCLI)
	app := conga.New(cli).
		Name("testapp").
		Args([]string{"--no-cache"})

	err := app.Run()

	assert.NoError(t, err)
	assert.False(t, cli.CacheEnabled.Get())
	assert.Equal(t, conga.SourceCLI, cli.CacheEnabled.Source())
```

### One-Shot Variables Do Not Form an Act Phase
A named intermediate does not create a distinct Act step when it only renames the call an assertion consumes. Inline it so the assertion shows the subject and the expected outcome together:

```go
	assert.True(t, wire.AliasesEnabled())
	assert.Equal(t, "D\t\nC\tdeploy", NewSession().Format("", wire.Directives{}, candidates))
```

The blank lines around the assert block still separate Arrange from Verify. Keep an intermediate when the name carries meaning the expression does not (a clamped expectation, a rendering index reused by later assertions, a downcast value inspected by several assertions), when the initializer is a multi-line literal or closure, when the value is mutated or captured (defer/closure), or when inlining pushes the line past readability. The Act-step `err := app.Run()` binding stays: it names the single invocation under test.

### Chained Acts, Table Rows, and Complicated Lines

- **Bind `app` before calling `Run`/`RunContext` (enforced by `conga-lint -code-style`).** Inside `Test…` functions and their subtests, build the app into a plain variable (`app := …`), leave a blank line, then call `err := app.Run()` or `err := app.RunContext(ctx)`. Never chain `Run`/`RunContext` directly onto a builder expression or pass it inline to an assertion. Function literals inside a composite literal (such as a table row's `run: func() error { … }`) are exempt because calling that function is the test's Act. Test helpers and fixture command methods are also exempt.
- **Test literals and table rows.** Struct literals and table rows in tests are not checked by the linter. Short rows stay on one line, and expanding a long row is the author's choice, using keyed fields when it is expanded.
- **Split complicated lines.** If you have to match brackets or count commas to see where a piece of a line ends, split it. Put a builder chain one call per line, bind a long call's subject to a variable first, and put a CLI argument slice with two or more flags (or flags mixed with positional arguments) one flag and its value per line with each positional argument on its own line. Short chains with simple arguments stay on one line (`base.Exclude("x").Include("y")`).

Builder chain and CLI argument slice:

```go
// Before
err := originApp("").Args([]string{"--config-file", path, "--retries", "1", "--token", "x", "5"}).RunContext(t.Context())

// After
app := originApp("").
	Args([]string{
		"--config-file", path,
		"--retries", "1",
		"--token", "x",
		"5",
	})

err := app.RunContext(t.Context())
```

Long call expression in an assertion:

```go
// Before
assert.True(t, workspace.RunPowerShellCompletion(t, "domain-types", "& domain-types --comp").HasItem("--completion"), "expected --completion candidate")

// After
result := workspace.RunPowerShellCompletion(t, "domain-types", "& domain-types --comp")
assert.True(t, result.HasItem("--completion"), "expected --completion candidate")
```

---

## 3. Assertion Grouping & Sub-Target Inspection

### Continuous Grouping
Assertions evaluating the direct outcome of an action must be grouped on consecutive lines without empty lines separating them:

```go
	cli := new(UserCLI)
	app := conga.New(cli).Name("app").Args(args)

	err := app.RunContext(context.Background())

	assert.NoError(t, err)
	assert.Equal(t, "postgres", cli.User.Get())
	assert.True(t, cli.Command.IsSet())
	assert.Equal(t, 5, cli.Command.Len())
```

### Logical Sub-Inspection Blocks
When extracting a helper variable to inspect a downcasted error, unwrapped value, or nested subcommand:
- Insert a blank line before the helper variable declaration.
- Keep the variable declaration and all subsequent assertions on that variable grouped on consecutive lines.

```go
	var buffer bytes.Buffer

	app := conga.New[UserCLI]().Name("app").Args([]string{"--help"}).Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Contains(t, buffer.String(), "Usage:\n  testapp")
}
```

---

## 4. Assertion Library

Use `github.com/alecthomas/assert/v2` for all test assertions.

- Use `assert.NoError(t, err)` for successful operations.
- Use `assert.Error(t, err)` for error checks, and `assert.IsError(t, err, cause)` to assert a real cause (a stdlib or author error) is reachable.
- CONGA has no category sentinels. Every CONGA error's `Error()` is line 1 alone, so assert the exact message with `assert.Equal(t, expected, err.Error())` and the pieces that are not in the message (`Origins()`, `Note()`, and `Hint()`) through `conga.DiagnosticOf(err)` (or `errlines.Origins`, `errlines.Note`, and `errlines.Hint` inside the module, which apply the same chain rule). Assert the type with `errors.AsType`: `*conga.UsageError` for command-line failures (check `CommandPath` and `ExitCode`, and `app.UsageBlock(err)` for the usage block), `conga.ExitCoder` for exit codes. Assert that an environment-, config-, or default-sourced failure is not a usage error. `App.Run` returns hook errors as is, so `assert.IsError` (and direct identity checks when testing pass-through) both work. For full multi-line diagnostics on unexpected test failures, call `conga.DiagnosticOf(err).Render()`.
- Schema errors: assert the exact message, the note and the hint (`errlines.Note(err)`, `errlines.Hint(err)`, each with its own `assert.Equal`), plus `spec.IsSchemaError(err)` to assert that the failure is a schema error.
- External (stdlib and third-party) error causes: check them by exported type (`errors.AsType`), sentinel (`assert.IsError`), and structured fields whenever possible. When no exported type or sentinel exists, or when verifying CONGA's own error formatting or wrapping around an external error, fall back to a library-computed expectation rather than hardcoding unstable external wording.
- Use `assert.Equal(t, expected, actual)` for value equivalence.
- Use `assert.Zero(t, actual)` for zero values, empty slices, and empty maps instead of `assert.Equal(t, 0, len(actual))`.
- Use `assert.True(t, condition)` and `assert.False(t, condition)` for booleans.
- Do not use manual `if err != nil { t.Fatalf(...) }` checks.

> [!WARNING]
> `assert.Zero`/`assert.NotZero` (and `assert.Equal` on non-`string`/`[]byte` operands) compare via deep `repr` serialization, which reads unexported fields without synchronization. Never apply them to values that transitively hold the live process streams (`os.Stdout`/`os.Stderr`/`os.Stdin`) — a `*conga.Session` with default streams is the canonical case: the walk copies `poll.FD` lock state while a concurrent writer mutates it, which `-race` reports. Use a shallow check instead (e.g. `assert.True(t, session != nil)`).

### Negative Assertions (Absence Checks)
Rendering tests must assert what is absent as well as what is present. A `Contains` check on expected content still passes when the renderer leaks unexpected rows, so pair every output assertion with a guard against content that must not appear:

```go
	var buffer bytes.Buffer

	app := conga.New[FlatCLI]().EnableCompletion().Name("myapp").Stdout(&buffer).Args([]string{"--completion", "--help"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Contains(t, buffer.String(), "Usage:\n  myapp --completion")
	assert.NotContains(t, buffer.String(), "--why")
```

Typical absence targets: disabled built-in flags (`--help`, `--version`, `--why`, `--completion`), hidden flags, feature-gated flags and subcommands, and redacted secret values. This matters most for app-wide visibility toggles, where one unpropagated option leaks a flag into a single surface (see issue #60) while presence-only assertions stay green.

---

## 5. Parallel Execution

All test functions and `t.Run` blocks should invoke `t.Parallel()` unless the test modifies process-wide state (such as `t.Setenv(...)` or process working directories).

When one parent mixes plain subtests with subtests that modify process-wide state, split it into `TestX` (parallel) and `TestX_Sequential` (sequential). Table-driven parents share one case list, partitioned by the sequential predicate (a case is sequential exactly when it mutates process-wide state, including through a helper). Hand-written parents split by moving the subtests. When a case's data comes from process-wide state, such as fixtures computed after a parent-level `t.Setenv`, build those cases in the sequential parent instead. The parallel parent calls `t.Parallel()` itself and in each plain subtest, and the sequential parent calls it nowhere. Write each parent's own loop. A shared `runCases(t, parallel bool)` helper fails both linters. A `//nolint:paralleltest` exception is for a test that is sequential as a whole because of process-wide state, either the test's own subject or the wholly sequential parent of a split whose mutation the linter cannot see. A parent that also contains plain subtests splits instead.

---

## 6. Running Tests via Task

During prototype-phase iteration, use `task proto -- ./path/to/pkg/...` or a focused `go test ./path/... -run TestX` (see [AGENTS.md §1](../AGENTS.md)). Hardening uses the tasks below.

| Task | Runs |
|------|------|
| `task test` | Unit suite with `-race`; pass `go test` flags or packages after `--` (`task test -- -v -run TestX ./internal/dotenv`) |
| `task test:examples` | Tests for `_examples` (`./...` skips `_`-prefixed directories) |
| `task test:shell` | Shell completion suite for all six shells (`-tags shelltest`); filter with `task test:shell -- -run TestBash_Subcommands` |
| `task test:shell:pty` | The `^TestPty` subset, driving real shells in tmux pseudo-terminals and asserting screen, cursor, and buffer. Fails fast without tmux; inside `test:shell`/`test:all` the subset skips when tmux is absent |
| `task test:size` | Builds `_examples/01-minimal-hello` (with `10`, `13`, and `19` as positive controls) unstripped and asserts via `go tool nm` that disabled subsystems are eliminated; also runs the init-free package guard (`-tags sizetest`) |
| `task test:all` | Unit, shell, and size suites together (`-tags shelltest,sizetest`, no `-race`) |
| `task generate` | Regenerate generated test goldens (completion corpus, completion scripts, conformance goldens) |
| `task coverage` | Per-function coverage; `task coverage -- ./internal/coerce` for one package |

`task ci` runs check-only lint, `test`, `test:examples`, and `test:size`; `task harden` runs auto-fix lint and reordering first, then `ci`.

---

## 7. Shell Completion Tests: User-Visible Capture Matrix

The interactive shell completion tests (`test/shell`, `shelltest` build tag) drive real shell sessions and assert on what the user actually sees. The shells expose different observable state non-interactively, so each harness result type captures the strongest signal its shell provides:

| Shell | Post-Tab buffer (`BufferTab1`/`BufferTab2`) | Purity channel | Insertion semantics |
|-------|---------------------------------------------|----------------|---------------------|
| bash | Derived by the harness script from the real `COMPREPLY`, replacing the text after the last unquoted `COMP_WORDBREAKS` character as Readline does | `StdoutLeak` | Buffer + cursor derivation |
| zsh | Derived by the harness script from the candidates `compadd` received, zsh's own `PREFIX`, and `compstate[insert]` | `Messages` | `CompstateInsert`, buffer + cursor derivation |
| elvish | Simulated (derived from candidates by the harness parser) | `StdoutLeak` | Buffer derivation models prefix insertion |
| fish | Simulated (derived from candidates by the harness parser) | `Stderr` (must be empty) | Buffer derivation models prefix insertion |
| powershell | Simulated (derived from `ReplacementIndex`/candidates by the harness parser) | `Stderr` + `StdoutLeak` (must be empty) | `ReplacementIndex`/`CompletionPrefix`: insertion must start at the word being completed so earlier command-line content is never replaced |
| nushell | Simulated (derived from candidates by the harness parser) | `Stderr` (must be empty) | Buffer derivation models prefix insertion |

Rules:

- **Symmetry across all six shells.** When a completion bug is fixed or a completion feature changes for one shell, add the matching comparison and user-visible tests for every shell. Suites keep feature parity on candidates, filtering, attached/separate flag values, deduplication exceptions, deprecation filtering, nested subcommands, quoting, and descriptions.
- **Assert the user-visible buffer.** Don't rely only on raw candidate lists (`COMPREPLY`, wire items). Assert `result.BufferTab1`/`result.BufferTab2` so line editors (Readline, ZLE) are proven not to insert unwanted characters or rewrite the prompt.
- **Assert the negative invariant** for any bug involving prefix auto-insertion, prefix collapsing, or buffer corruption (e.g. `assert.Equal(t, "cloudctl deploy ", result.BufferTab1)`).
- **Assert the purity channel** the shell exposes (table above). In shells without a message widget (bash), completion must write nothing unmanaged to stdout or stderr: `assert.Equal(t, "", result.StdoutLeak)`.
- **Script goldens.** Completion script generation is asserted against generated goldens in `testdata/completion/`: `bash`, `zsh`, `fish`, `elvish`, `powershell`, and `nushell` `.golden` files, plus `command_{bash,zsh,powershell}.golden` for scripts generated through a mounted `CompletionCommand`. Regenerate them with `task generate` rather than editing them by hand.

Known limits of the suite:

- No non-PTY harness reads a line editor's buffer. The bash and zsh harness scripts run the real completion function inside the real shell and derive the post-Tab buffer from what it produced (`COMPREPLY`, or the `compadd` candidates with zsh's `PREFIX` and `compstate[insert]`), so they follow the shell's own word splitting and insert mode. The elvish, fish, powershell, and nushell buffers are derived by the Go harness from returned candidates, without any shell state. A driver bug that only a real line editor shows is invisible to all of them. The PTY tests (`task test:shell:pty`) drive real shells in tmux and read the rendered buffer, so they are the authoritative user-visible checks. The bash and zsh harness buffers come next.
- PowerShell's parser rejects a bare trailing comma inside a command line (array operator in argument mode), so the delimited-slice deduplication contract is exercised with the backtick-escaped form (`` canary`, ``) that real users must type and that the generated snippet unwraps before invoking `__complete`.

---

## 8. Embedded Test Fixtures & Goldens

Multi-line test payloads (config files in `.json`/`.toml`/`.yaml`/`.hcl`, `.env` payloads, Go source snippets, expected output) never appear as inline multi-line string literals in test files. They live as standalone files in a `testdata/` directory (package-local `testdata/`, or root `testdata/fixtures/`) with `snake_case` file stems, and are embedded one-to-one with `//go:embed` directives, so a missing or renamed fixture fails the build instead of failing at read time. Embedded fixture variables sit directly after the imports in a single `var (...)` block. Identifiers are category-prefixed so IDE completion lists related fixtures together and readers can tell inputs from expected output:

| Category | Pattern | Example |
|----------|---------|---------|
| Input fixture | `fixture<PathSubject>` | `//go:embed testdata/fixtures/native_map.toml` → `fixtureNativeMap` |
| Expected output | `golden<PathSubject>` | `//go:embed testdata/why/defaults.golden` → `goldenWhyDefaults` |
| Directory corpus | `<domain>Fixtures` (`embed.FS`) | `corpusFixtures`, `conformanceGoldenFixtures`, `elvishSnapshotFixtures` |

Rules:

- `<PathSubject>` is the CamelCase form of the fixture path under `testdata/`, without the file extension and without a leading `fixtures/` directory (`testdata/completion/bash.golden` → `goldenCompletionBash`, `testdata/why/defaults.golden` → `goldenWhyDefaults`, `testdata/fixtures/native_map.toml` → `fixtureNativeMap`). Keep Go initialisms uppercase (`testdata/crlf.env` → `fixtureCRLF`, `testdata/fixtures/ssh_config` → `fixtureSSHConfig`, `testdata/invalid_utf8.json` → `fixtureInvalidUTF8`). Append the uppercase format tag only when the same path stem is embedded in more than one format within the file: `fixtureNativeMapTOML` sits next to `fixtureNativeMapYAML` in `config_test.go`, while `decoder/json/json_test.go` needs no tag at all (`fixtureValidFlat`). Don't use the legacy `test*`, `*Fixture`, or `*Golden` spellings.
- Two paths that flatten to the same identifier fail to compile; rename one of the files.
- Order the block alphabetically by embedded fixture path, so multi-format families stay contiguous and diffs stay mechanical.
- Separate families with a blank line and give each family of two or more members one period-terminated doc comment:

```go
var (
	// The same server payload in four encodings; the decoder matrix asserts
	// each decoder yields identical bindings.
	//go:embed testdata/fixtures/decoder.hcl
	fixtureDecoderHCL []byte

	//go:embed testdata/fixtures/decoder.json
	fixtureDecoderJSON []byte

	//go:embed testdata/fixtures/excluded_field.toml
	fixtureExcludedField []byte
)
```

- A file embedding exactly one fixture declares it as a bare `var`, without parentheses.
- Embed as `string` when comparing against a `string` (such as golden output) and as `[]byte` when the consumer takes bytes (`os.WriteFile`, parsers, tokenizers, decoders), so no conversion is needed.
- Every golden is compared against its embed; no test reads a golden file from disk outside `-update`.
- **Designed vs. generated goldens:**
  - *Designed goldens* (help screens, error output, `--why` reports) are compared with plain `assert.Equal` and have no `-update` mode; edit the golden file by hand from the failure diff when output changes intentionally. Assert ANSI colour output with inline `\x1b[...]` string literals rather than golden files.
  - *Generated goldens* (the completion corpus in `internal/completion/testdata/corpus/`, conformance goldens in `internal/completion/testdata/golden/`, and completion scripts in `testdata/completion/`) keep `-update` support and are regenerated via `task generate` (which runs the update tests in dependency order: corpus and scripts first, then conformance goldens). Run `task generate` on a clean branch and commit regenerated output separately from code changes so diffs remain inspectable.
- Directory corpora iterated with `fs.ReadDir` or `fs.WalkDir` use an `embed.FS` named `<domain>Fixtures` and are exempt from the per-fixture naming and ordering rules.
- Go source fixtures in `testdata/` keep the `.go` extension. The toolchain ignores `testdata/`, so fixtures with different package clauses coexist. The `.golden` files in `internal/analyzer/testdata/builderorderfix/` belong to `analysistest.RunWithSuggestedFixes` and keep their toolchain naming.
- In packages using `rogpeppe/go-internal/testscript`, `testdata/` subdirectories holding `.txt` scripts (e.g. `testdata/config/`) are reserved for script discovery; keep embedded fixtures in `testdata/fixtures/` or another dedicated folder.
- Fixtures mirroring real system file layouts (`passwd`, `group`, `known_hosts`, `ssh_config`, `zone1970.tab`) keep their canonical filenames. Shell harness scripts (`test/shell/`) and production embedded assets (`internal/completion/bash/snippet.go`) are not fixtures and stay outside this convention.
