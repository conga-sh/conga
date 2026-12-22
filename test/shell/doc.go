// Package shell drives real shell sessions to test CONGA completion and
// asserts on what the user actually sees. The shells expose different
// observable state non-interactively, so each harness result type captures
// the strongest signal its shell provides.
//
// # Capture matrix
//
// For each shell: where the post-Tab buffer (BufferTab1, BufferTab2) comes
// from, the purity channel, and how insertion semantics are checked.
//
//   - bash: the harness script derives the buffer from the real COMPREPLY,
//     replacing the text after the last unquoted COMP_WORDBREAKS character
//     (from that character when it is '@') as Readline does. Purity channel:
//     StdoutLeak. Insertion: buffer and cursor derivation.
//   - zsh: the harness script derives the buffer from the candidates compadd
//     received, zsh's own PREFIX, and compstate[insert]. Purity channel:
//     Messages. Insertion: CompstateInsert, buffer and cursor derivation.
//   - elvish: simulated, derived from candidates by the harness parser.
//     Purity channel: StdoutLeak. Insertion: buffer derivation models prefix
//     insertion.
//   - fish: simulated, derived from candidates by the harness parser. Purity
//     channel: Stderr (must be empty). Insertion: buffer derivation models
//     prefix insertion.
//   - powershell: simulated, derived from ReplacementIndex and candidates by
//     the harness parser. Purity channel: Stderr and StdoutLeak (must be
//     empty). Insertion: ReplacementIndex and CompletionPrefix; insertion
//     must start at the word being completed so earlier command-line content
//     is never replaced.
//   - nushell: simulated, derived from candidates by the harness parser.
//     Purity channel: Stderr (must be empty). Insertion: buffer derivation
//     models prefix insertion.
//
// # Known limits
//
// No non-PTY harness reads a line editor's buffer. The bash and zsh harness
// scripts run the real completion function inside the real shell and derive
// the post-Tab buffer from what it produced (COMPREPLY, or the compadd
// candidates with zsh's PREFIX and compstate[insert]), so they follow the
// shell's own word splitting and insert mode. The elvish, fish, powershell,
// and nushell buffers are derived by the Go harness from returned candidates,
// without any shell state. A driver bug that only a real line editor shows is
// invisible to all of them. The PTY tests (task test:shell:pty) drive real
// shells in tmux and read the rendered buffer, so they are the authoritative
// user-visible checks. The bash and zsh harness buffers come next.
//
// PowerShell's parser rejects a bare trailing comma inside a command line
// (array operator in argument mode), so the delimited-slice deduplication
// contract is exercised with the backtick-escaped form (canary`,) that real
// users must type and that the generated snippet unwraps before invoking
// __complete.
package shell
