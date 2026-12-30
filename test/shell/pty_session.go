//go:build shelltest

// PTY driver: launches interactive shells inside tmux-managed
// pseudo-terminals so completion can be exercised with real keystrokes and
// asserted against what the user actually sees on screen.

package shell

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	ptyPrompt          = "CONGA> " // Sentinel prompt drawn by the shell itself after reading its startup config.
	ptyPromptMarker    = "CONGA>"  // Trimmed sentinel as it appears in captured lines.
	ptyPaneWidth       = 100       // Pane columns; wide enough that test buffers never wrap.
	ptyPaneHeight      = 60        // Pane rows; tall enough that small candidate lists never page.
	ptyStableInterval  = 120 * time.Millisecond
	ptyStableRounds    = 3
	ptyCaptureDeadline = 3 * time.Second
	ptyReadyDeadline   = 15 * time.Second
	// Deadlines only bound broken sessions. Each shell reads its startup
	// config (the rc/init file written by writeRC) before the line editor
	// starts, so a healthy session reaches the sentinel prompt before
	// accepting a keystroke. Startup waits only for the prompt.
	ptyPromptDeadline = 45 * time.Second
)

//nolint:gochecknoglobals // Process-wide unique tmux server labels for concurrent PTY sessions.
var ptySessionCounter atomic.Int64

// PtyResult captures the rendered terminal state after real keystrokes.
type PtyResult struct {
	Screen        string
	ScreenEscaped string
	Lines         []string
	CursorX       int
	CursorY       int
}

// PromptLine returns the index of the last line carrying the sentinel prompt, or -1.
func (r *PtyResult) PromptLine() int {
	for i := range slices.Backward(r.Lines) {
		if strings.HasPrefix(r.Lines[i], ptyPromptMarker) {
			return i
		}
	}

	return -1
}

// BufferAfterPrompt returns the command-line text rendered after the sentinel
// prompt. Capture processing trims trailing whitespace, so a buffer that ends
// in a space (e.g. after a unique completion) is not observable here; assert
// CursorX instead.
func (r *PtyResult) BufferAfterPrompt() string {
	line := r.PromptLine()
	if line == -1 {
		return ""
	}

	return strings.TrimPrefix(strings.TrimPrefix(r.Lines[line], ptyPromptMarker), " ")
}

// PtySession drives one interactive shell running inside a tmux-managed PTY.
type PtySession struct {
	t           *testing.T
	tmuxLabel   string
	sessionName string
	env         []string
}

// Type sends literal text to the shell, as if typed by a user.
func (s *PtySession) Type(text string) {
	s.tmux("send-keys", "-t", s.sessionName, "-l", text)
}

// Tab sends a Tab keystroke to the shell.
func (s *PtySession) Tab() {
	s.tmux("send-keys", "-t", s.sessionName, "Tab")
}

// PressEnter sends an Enter keystroke to the shell.
func (s *PtySession) PressEnter() {
	s.tmux("send-keys", "-t", s.sessionName, "Enter")
}

// CtrlC sends an interrupt keystroke, aborting an open completion menu.
func (s *PtySession) CtrlC() {
	s.tmux("send-keys", "-t", s.sessionName, "C-c")
}

// KillSession terminates the tmux session, closing its PTY and delivering
// SIGHUP to the interactive shell and its foreground job.
func (s *PtySession) KillSession() {
	s.tmux("kill-session", "-t", s.sessionName)
}

// Capture waits for the terminal to settle, then returns the visible screen,
// its escape-sequence form, and the cursor position.
func (s *PtySession) Capture() *PtyResult {
	s.awaitStable(ptyCaptureDeadline)

	return s.captureNow()
}

// CaptureWhen captures the screen repeatedly until ready returns true or 15 s
// pass, returning the last captured state. It avoids Capture returning during
// a brief idle pause before a slow line editor finishes completing.
func (s *PtySession) CaptureWhen(ready func(*PtyResult) bool) *PtyResult {
	deadlineTime := time.Now().Add(ptyReadyDeadline)

	for {
		result := s.captureNow()
		if ready(result) || time.Now().After(deadlineTime) {
			return result
		}

		time.Sleep(ptyStableInterval)
	}
}

// LookupShell locates the executable for shellName using its CONGA_*_BIN
// override or PATH lookups. A missing shell skips the test, or fails it when
// CONGA_REQUIRE_SHELLS=all.
func LookupShell(t *testing.T, shellName string) string {
	t.Helper()

	shellSpec, ok := ptyShellSpecs[shellName]
	if !ok {
		t.Fatalf("unknown shell %q; supported: %v", shellName, ptySupportedShells())
	}

	if override := os.Getenv(shellSpec.envOverride); override != "" {
		return override
	}

	for _, candidate := range shellSpec.lookups {
		if path, err := exec.LookPath(candidate); err == nil {
			return path
		}
	}

	if requireShells() {
		t.Fatalf("%s binary not found on PATH and CONGA_REQUIRE_SHELLS=all", shellSpec.lookups[0])
	}

	t.Skipf("%s binary not found on PATH; skipping %s test", shellSpec.lookups[0], shellName)

	return ""
}

func (s *PtySession) captureNow() *PtyResult {
	screen := s.tmux("capture-pane", "-p", "-t", s.sessionName)
	escaped := s.tmux("capture-pane", "-p", "-e", "-t", s.sessionName)
	cursor := s.tmux("display-message", "-p", "-t", s.sessionName, "#{cursor_x} #{cursor_y}")

	return s.newPtyResult(screen, escaped, cursor)
}

func (s *PtySession) tmux(arguments ...string) string {
	// Every client call must address this session's server via -L; without
	// it tmux silently falls back to the default socket of the shared
	// TMUX_TMPDIR and teardown would target a server that never existed.
	fullArguments := append([]string{"-L", s.tmuxLabel}, arguments...)
	command := exec.CommandContext(s.t.Context(), "tmux", fullArguments...) //nolint:gosec // Test harness launches tmux with controlled arguments.
	command.Env = s.env

	output, err := command.Output()
	if err != nil {
		s.t.Fatalf("tmux %s failed: %v\nOutput: %s", strings.Join(fullArguments, " "), err, string(output))
	}

	return string(output)
}

func (s *PtySession) capturePlain() string {
	return s.tmux("capture-pane", "-p", "-t", s.sessionName)
}

// awaitStable polls the pane until its visible content stays identical for
// ptyStableRounds consecutive observations, proving asynchronous rendering
// (redraws, candidate lists, menus) has finished.
func (s *PtySession) awaitStable(deadline time.Duration) {
	var previous string

	consecutive := 0
	deadlineTime := time.Now().Add(deadline)

	for {
		current := s.capturePlain()
		if current == previous {
			consecutive++
			if consecutive >= ptyStableRounds {
				return
			}
		} else {
			consecutive = 0
		}

		previous = current

		if time.Now().After(deadlineTime) {
			s.t.Fatalf("terminal output did not stabilize within %s; last screen:\n%s", deadline, current)
		}

		time.Sleep(ptyStableInterval)
	}
}

func (s *PtySession) waitForPrompt(deadline time.Duration) {
	deadlineTime := time.Now().Add(deadline)

	for {
		screen := s.capturePlain()
		if s.screenAtPrompt(screen) {
			return
		}

		if time.Now().After(deadlineTime) {
			s.t.Fatalf("prompt %q did not appear within %s; last screen:\n%s", ptyPrompt, deadline, screen)
		}

		time.Sleep(ptyStableInterval)
	}
}

func (s *PtySession) screenAtPrompt(screen string) bool {
	lines := ptySignificantLines(screen)

	return len(lines) > 0 && lines[len(lines)-1] == ptyPromptMarker
}

func (s *PtySession) newPtyResult(screen, escaped, cursor string) *PtyResult {
	result := &PtyResult{
		Screen:        screen,
		ScreenEscaped: escaped,
		Lines:         ptySignificantLines(screen),
	}

	parts := strings.Fields(cursor)
	if len(parts) != 2 {
		s.t.Fatalf("malformed cursor position %q from tmux display-message", cursor)
	}

	cursorX, errX := strconv.Atoi(parts[0])
	cursorY, errY := strconv.Atoi(parts[1])

	if errX != nil || errY != nil {
		s.t.Fatalf("malformed cursor position %q from tmux display-message", cursor)
	}

	result.CursorX = cursorX
	result.CursorY = cursorY

	return result
}

func (s *PtySession) killServer() {
	// The cleanup context is already cancelled by the time this runs, so the
	// teardown must use a background context to reach the tmux server.
	command := exec.CommandContext(context.Background(), "tmux", "-L", s.tmuxLabel, "kill-server") //nolint:gosec // Test harness tears down its own tmux server.
	command.Env = s.env

	_ = command.Run() //nolint:errcheck // Best-effort teardown; the socket dies with the workspace.
}

func (ws *Workspace) StartPtySession(t *testing.T, binaryName, shellName string) *PtySession {
	t.Helper()

	return ws.StartPtySessionWithRC(t, binaryName, shellName, "")
}

// StartPtySessionWithRC starts an interactive PTY shell session like
// StartPtySession, appending extraRC to the shell's startup file.
func (ws *Workspace) StartPtySessionWithRC(t *testing.T, binaryName, shellName, extraRC string) *PtySession {
	t.Helper()

	if _, err := exec.LookPath("tmux"); err != nil {
		if requireShells() {
			t.Fatal("tmux binary not found on PATH and CONGA_REQUIRE_SHELLS=all")
		}

		t.Skip("tmux binary not found on PATH; skipping PTY completion test")
	}

	shellPath := LookupShell(t, shellName)
	shellSpec := ptyShellSpecs[shellName]
	scriptPath := ws.writePtyCompletionScript(t, binaryName, shellName)

	launchArgs := shellSpec.writeRC(t, ws, shellPath, scriptPath, extraRC)

	socketDir := newTmuxSocketDir(t)

	session := &PtySession{
		t:           t,
		tmuxLabel:   fmt.Sprintf("conga_pty_%d", ptySessionCounter.Add(1)),
		sessionName: "conga",
		env:         append(ws.ptyEnvironment(socketDir), shellSpec.extraEnv...),
	}

	// pwsh leaves its CoreFxPipe sockets and .dotnet directory in TMPDIR when
	// killServer ends it, so they go into the run's temp root instead of /tmp.
	if shellName == "powershell" && runTempRoot != "" {
		session.env = append(session.env, "TMPDIR="+runTempRoot)
	}

	t.Cleanup(session.killServer)

	commandLine := strings.Join(append([]string{shellPath}, launchArgs...), " ")

	session.tmux("new-session", "-d", "-x", strconv.Itoa(ptyPaneWidth), "-y", strconv.Itoa(ptyPaneHeight), "-s", session.sessionName, commandLine)
	session.waitForPrompt(ptyPromptDeadline)

	return session
}

// ptyEnvironment builds the tmux client/server environment: the tmux server
// inherits it and passes it to the spawned interactive shell, so HOME, PATH,
// and locale isolation mirror the non-PTY harness.
func (ws *Workspace) ptyEnvironment(socketDir string) []string {
	return []string{
		"HOME=" + ws.HomeDir,
		"PATH=" + ws.BinDir + ":" + os.Getenv("PATH"),
		"LC_ALL=C",
		"TERM=xterm-256color",
		"TMUX_TMPDIR=" + socketDir,
	}
}

func (ws *Workspace) writePtyCompletionScript(t *testing.T, binaryName, shellName string) string {
	t.Helper()

	content := ws.generateCompletionScript(t, binaryName, shellName)
	extension, ok := ptyScriptExtensions[shellName]

	if !ok {
		t.Fatalf("no completion script extension for PTY shell %q", shellName)
	}

	scriptFile, err := os.CreateTemp(ws.HomeDir, binaryName+"_pty_completion_*"+extension)
	if err != nil {
		t.Fatalf("failed to create PTY completion script temp file: %v", err)
	}

	scriptPath := scriptFile.Name()

	if _, err := scriptFile.WriteString(content); err != nil {
		_ = scriptFile.Close() //nolint:errcheck // Error already reported.

		t.Fatalf("failed to write PTY completion script: %v", err)
	}

	if err := scriptFile.Close(); err != nil {
		t.Fatalf("failed to close PTY completion script file: %v", err)
	}

	t.Cleanup(func() {
		_ = os.Remove(scriptPath) //nolint:errcheck // Best-effort cleanup.
	})

	return scriptPath
}

func requireShells() bool {
	return os.Getenv("CONGA_REQUIRE_SHELLS") == "all"
}

// ptySignificantLines splits a captured pane into trimmed lines with trailing
// blank rows removed, keeping interior spacing (list columns) intact.
func ptySignificantLines(screen string) []string {
	lines := strings.Split(strings.TrimRight(screen, "\n"), "\n")

	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}

	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}

	return lines
}

func ptySupportedShells() []string {
	return slices.Collect(maps.Keys(ptyShellSpecs))
}

// newTmuxSocketDir creates the TMUX_TMPDIR for one PTY session directly under
// the system temp directory. tmux places its socket at
// $TMUX_TMPDIR/tmux-<uid>/<label>, and a Unix socket path is limited to about
// 108 bytes, so a directory under the workspace root (whose name contains the
// test name) makes tmux fail with "File name too long" for long test names.
func newTmuxSocketDir(t *testing.T) string {
	t.Helper()

	socketDir, err := os.MkdirTemp("", "cpty") //nolint:usetesting // t.TempDir embeds the test name, which is what makes the socket path too long.
	if err != nil {
		t.Fatalf("failed to create tmux socket directory: %v", err)
	}

	t.Cleanup(func() {
		_ = os.RemoveAll(socketDir) //nolint:errcheck // Best-effort cleanup.
	})

	return socketDir
}
