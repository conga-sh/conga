// Package shell drives real shell sessions to test CONGA completion and
// asserts on what the user actually sees. The shells expose different
// observable state non-interactively, so each harness result type captures
// the strongest signal its shell provides.
//
// # Capture matrix
//
// For each shell: where SimulatedBuffer comes from, the purity channel, and
// how insertion semantics are checked.
//
// The shared harness fails the test whenever any of the six shells writes to
// stderr. It also fails on stdout leakage in bash (any STDOUT_LEAK: line from
// the harness script), zsh (any line without a known prefix), elvish (the
// captured stdoutLeak array), and PowerShell (text before the JSON payload).
// Tests therefore do not assert stderr or stdout leakage individually. In
// fish, a stray stdout line looks like an ordinary candidate, so fish relies
// on tests that compare the exact candidate list. In nushell, stray stdout
// breaks JSON parsing.
//
//   - bash: the harness script derives SimulatedBuffer from the real COMPREPLY,
//     replacing the text after the last unquoted COMP_WORDBREAKS character
//     (from that character when it is '@') as Readline does, and appends a
//     trailing space after a single finished value unless compopt -o nospace
//     was called or the value ends in '/'. Insertion: SimulatedBuffer and
//     recorded compopt calls.
//   - zsh: the harness script derives SimulatedBuffer from the candidates
//     compadd received, zsh's own PREFIX, and compstate[insert]. Insertion:
//     CompstateInsert and SimulatedBuffer.
//   - elvish: simulated from candidates by the Go harness, appending the
//     candidate's code-suffix after a single match. Insertion: SimulatedBuffer
//     models prefix insertion.
//   - fish: simulated from candidates by the Go harness, appending a trailing
//     space after a single match unless it ends in one of / = @ : . , -
//     (resolve_auto_space in fish 4.2.1's src/complete.rs). Insertion:
//     SimulatedBuffer models prefix insertion.
//   - powershell: simulated from ReplacementIndex and candidates by the Go
//     harness. Insertion: ReplacementIndex and CompletionPrefix; insertion
//     must start at the word being completed so earlier command-line content
//     is never replaced.
//   - nushell: simulated from candidates by the Go harness (values already
//     carry the driver-baked trailing space). Insertion: SimulatedBuffer models
//     prefix insertion.
//
// # Known limits
//
// No non-PTY harness reads a line editor's buffer. SimulatedBuffer is
// checked against real interactive shells by TestPtyAgreesWithHarness. The
// PTY tests (task test:shell:pty) drive real shells in tmux and read the
// rendered screen and cursor position, so they are the authoritative
// user-visible checks.
//
// Remaining differences the harnesses do not model:
//
//   - bash and fish: word splitting for escaped and quoted spaces (covered for
//     bash by TestPtyWordHandling).
//   - elvish: first Tab with several candidates and no shared prefix (inserts
//     the first candidate), and elvish's menu showing quoted words for values
//     that need quoting.
//   - powershell: first Tab when only some candidates need quotes (covered by
//     TestPtyPowerShell_TabNeverInsertsListText).
//
// PowerShell's parser rejects a bare trailing comma inside a command line
// (array operator in argument mode), so the delimited-slice deduplication
// contract is exercised with the backtick-escaped form (canary`,) that real
// users must type and that the generated snippet unwraps before invoking
// __complete.
package shell
