//go:build shelltest

package shell_test

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/test/shell"
)

// PTY completion tests drive real interactive shells inside tmux-managed
// pseudo-terminals: keys are sent as a user would type them and assertions
// run against the rendered screen and cursor position. Expectations encode
// each shell's genuine line-editor behavior, which differs from the simulated
// buffer semantics of the non-PTY harness (fish and elvish insert the first
// listed candidate on their second Tab; bash needs a third Tab to list).

const (
	ptyClusterCommandLine = "shell-completion deploy --env production --cluster "
	ptyClusterCandidateUS = "prod-us-east-1"
	ptyClusterCandidateEU = "prod-eu-west-1"
	ptyClusterCandidateAP = "prod-ap-southeast-1"
	ptyClusterPrefix      = ptyClusterCommandLine + "prod-"
	ptyClusterFirst       = ptyClusterCommandLine + ptyClusterCandidateAP
)

func startShellCompletionPty(t *testing.T, shellName string) *shell.PtySession {
	t.Helper()

	return setupShellCompletion(t).StartPtySession(t, "shell-completion", shellName)
}

// ptyHasToken reports whether the screen contains token as a
// whitespace-separated field, so candidate aliases can be distinguished from
// longer words containing the same characters.
func ptyHasToken(screen, token string) bool {
	return slices.Contains(strings.Fields(screen), token)
}

// ptyLineState returns the visible command buffer and cursor column after the
// prompt. While nushell's menu is open it draws "| " in front of the typed
// line, so that marker is stripped and 2 subtracted from the column.
func ptyLineState(result *shell.PtyResult) (string, int) {
	buffer := result.BufferAfterPrompt()

	cursorX := result.CursorX
	if stripped, ok := strings.CutPrefix(buffer, "| "); ok {
		return stripped, cursorX - 2
	}

	return buffer, cursorX
}

func ptyHasAll(screen string, items []string) bool {
	for _, item := range items {
		if !strings.Contains(screen, item) {
			return false
		}
	}

	return true
}

func runHarnessSimulatedBuffer(t *testing.T, workspace *shell.Workspace, shellName, line string) string {
	t.Helper()

	switch shellName {
	case "bash":
		return workspace.RunBashCompletion(t, "shell-completion", line).SimulatedBuffer
	case "zsh":
		return workspace.RunZshCompletion(t, "shell-completion", line).SimulatedBuffer
	case "fish":
		return workspace.RunFishCompletion(t, "shell-completion", line).SimulatedBuffer
	case "powershell":
		return workspace.RunPowerShellCompletion(t, "shell-completion", line).SimulatedBuffer
	case "nushell":
		return workspace.RunNushellCompletion(t, "shell-completion", line).SimulatedBuffer
	case "elvish":
		return workspace.RunElvishCompletion(t, "shell-completion", line).SimulatedBuffer
	default:
		t.Fatalf("unknown shell %q", shellName)

		return ""
	}
}

// TestPtyAgreesWithHarness drives each command line through both the non-PTY
// harness and a real interactive PTY shell across all six shells, asserting
// that the harness SimulatedBuffer matches the real line-editor buffer and
// cursor column (proving trailing spaces) as well as expected listings.
func TestPtyAgreesWithHarness(t *testing.T) {
	t.Parallel()

	allShells := []string{"bash", "zsh", "fish", "powershell", "nushell", "elvish"}
	allClusters := []string{ptyClusterCandidateUS, ptyClusterCandidateEU, ptyClusterCandidateAP}

	cases := []struct {
		name      string
		line      string
		expected  string
		differs   map[string]string
		skip      map[string]string
		tabs      map[string]int
		listed    map[string][]string
		notListed map[string][]string
	}{
		{
			name:     "single match",
			line:     "shell-completion de",
			expected: "shell-completion deploy ",
		},
		{
			name:     "attached flag prefix",
			line:     "shell-completion deploy --env=pr",
			expected: "shell-completion deploy --env=production ",
			skip:     map[string]string{"elvish": "opens a menu with the quoted word; the harness doesn't model quoting"},
		},
		{
			name:     "common prefix cluster",
			line:     ptyClusterCommandLine,
			expected: ptyClusterPrefix,
			differs:  map[string]string{"zsh": ptyClusterCommandLine},
			listed: map[string][]string{
				"zsh":     allClusters,
				"fish":    allClusters,
				"nushell": allClusters,
			},
			notListed: map[string][]string{
				"bash":       {ptyClusterCandidateUS},
				"powershell": {ptyClusterCandidateUS},
				"elvish":     {ptyClusterCandidateUS},
			},
		},
		{
			name:     "leading segment without space",
			line:     "shell-completion deploy --base-image ap",
			expected: "shell-completion deploy --base-image api-gateway:",
		},
		{
			name:     "map value after key",
			line:     "shell-completion deploy --zones api=e",
			expected: "shell-completion deploy --zones api=eu-west-1 ",
			skip:     map[string]string{"elvish": "opens a menu with the quoted word; the harness doesn't model quoting"},
		},
		{
			name:     "logs lists without inserting",
			line:     "shell-completion logs ",
			expected: "shell-completion logs ",
			skip:     map[string]string{"elvish": "inserts the first candidate; the harness doesn't simulate it"},
			tabs:     map[string]int{"bash": 2},
			listed: map[string][]string{
				"bash":       {"api"},
				"zsh":        {"api"},
				"fish":       {"api"},
				"powershell": {"api"},
				"nushell":    {"api"},
			},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			for _, shellName := range allShells {
				t.Run(shellName, func(t *testing.T) {
					t.Parallel()

					if reason, ok := testCase.skip[shellName]; ok {
						t.Skip(reason)
					}

					expected := testCase.expected
					if override, ok := testCase.differs[shellName]; ok {
						expected = override
					}

					expectedTrimmed := strings.TrimRight(expected, " ")
					expectedCursor := len("CONGA> " + expected)
					listed := testCase.listed[shellName]
					notListed := testCase.notListed[shellName]

					tabCount := 1
					if count, ok := testCase.tabs[shellName]; ok {
						tabCount = count
					}

					workspace := setupShellCompletion(t)
					simulated := runHarnessSimulatedBuffer(t, workspace, shellName, testCase.line)
					assert.Equal(t, expected, simulated, "harness SimulatedBuffer mismatch")

					session := workspace.StartPtySession(t, "shell-completion", shellName)
					session.Type(testCase.line)

					for range tabCount - 1 {
						session.Tab()
						session.Capture()
					}

					session.Tab()

					result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
						buffer, cursorX := ptyLineState(candidate)

						return buffer == expectedTrimmed &&
							cursorX == expectedCursor &&
							ptyHasAll(candidate.Screen, listed)
					})

					buffer, cursorX := ptyLineState(result)
					assert.Equal(t, expectedTrimmed, buffer)
					assert.Equal(t, expectedCursor, cursorX)

					for _, item := range listed {
						assert.Contains(t, result.Screen, item)
					}

					for _, item := range notListed {
						assert.NotContains(t, result.Screen, item)
					}
				})
			}
		})
	}
}

// TestPtyPathQualifiedInvocation pins dispatch for a path-qualified command
// word in the shells that match on the command word: a full path invokes the
// completer registered under the binary's basename. Elvish keys its
// arg-completer map on the literal word and is documented as unsupported for
// path-qualified invocation (see the shell completion how-to).
func TestPtyPathQualifiedInvocation(t *testing.T) {
	t.Parallel()

	for _, shellName := range []string{"bash", "zsh", "fish", "powershell", "nushell"} {
		t.Run(shellName, func(t *testing.T) {
			t.Parallel()

			workspace := setupShellCompletion(t)
			session := workspace.StartPtySession(t, "shell-completion", shellName)

			// A relative path keeps the typed line short, so it never wraps
			// the pane whatever the temp root (zsh redraws a long line on a
			// second row that tmux can't join back).
			session.Type("cd " + workspace.BinDir)
			session.PressEnter()
			session.Capture()

			session.Type("./shell-completion de")
			session.Tab()

			expectedBuffer := "./shell-completion deploy"
			expectedCursor := len("CONGA> ./shell-completion deploy ")
			result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
				buffer, cursorX := ptyLineState(candidate)

				return buffer == expectedBuffer && cursorX == expectedCursor
			})

			buffer, cursorX := ptyLineState(result)
			assert.Equal(t, expectedBuffer, buffer)
			assert.Equal(t, expectedCursor, cursorX)
		})
	}
}

func TestPtyBash_TabListsCandidates(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "bash")

	session.Type(ptyClusterCommandLine)
	session.Tab()
	session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == ptyClusterPrefix
	})
	session.Tab()
	session.Capture()
	session.Tab()

	clusters := []string{ptyClusterCandidateUS, ptyClusterCandidateEU, ptyClusterCandidateAP}
	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == ptyClusterPrefix && ptyHasAll(candidate.Screen, clusters)
	})

	assert.Equal(t, ptyClusterPrefix, result.BufferAfterPrompt())
	assert.Contains(t, result.Screen, ptyClusterCandidateUS)
	assert.Contains(t, result.Screen, ptyClusterCandidateEU)
	assert.Contains(t, result.Screen, ptyClusterCandidateAP)
}

func TestPtyBash_TabCompletesColonCandidate(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "bash")

	expectedBuffer := "shell-completion deploy --image api-gateway:v3.2.1-rc1"
	expectedCursor := len("CONGA> " + expectedBuffer + " ")

	session.Type("shell-completion deploy --image api-gateway:v3.2.1-")
	session.Tab()

	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == expectedBuffer && candidate.CursorX == expectedCursor
	})

	assert.Equal(t, expectedBuffer, result.BufferAfterPrompt())
	assert.Equal(t, expectedCursor, result.CursorX)
}

func TestPtyBash_TabCompletesEnumValueAtLastSegment(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "bash")

	expectedBuffer := "shell-completion deploy --base-image auth-service:v1.2.0"
	expectedCursor := len("CONGA> " + expectedBuffer + " ")

	session.Type("shell-completion deploy --base-image auth-service:")
	session.Tab()

	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == expectedBuffer && candidate.CursorX == expectedCursor
	})

	assert.Equal(t, expectedBuffer, result.BufferAfterPrompt())
	assert.Equal(t, expectedCursor, result.CursorX)
}

func TestPtyZsh_SecondTabKeepsListAndBuffer(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "zsh")

	clusters := []string{ptyClusterCandidateUS, ptyClusterCandidateEU, ptyClusterCandidateAP}

	session.Type(ptyClusterCommandLine)
	session.Tab()
	session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return ptyHasAll(candidate.Screen, clusters)
	})
	session.Tab()
	session.Type("x")

	expectedBuffer := ptyClusterCommandLine + "x"
	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == expectedBuffer
	})

	assert.Equal(t, expectedBuffer, result.BufferAfterPrompt())
	assert.Contains(t, result.Screen, ptyClusterCandidateUS)
	assert.Contains(t, result.Screen, ptyClusterCandidateEU)
	assert.Contains(t, result.Screen, ptyClusterCandidateAP)
}

func TestPtyZsh_TabCompletesColonCandidate(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "zsh")

	expectedBuffer := "shell-completion deploy --image api-gateway:v3.2.1-rc1"
	expectedCursor := len("CONGA> " + expectedBuffer + " ")

	session.Type("shell-completion deploy --image api-gateway:v3.2.1-")
	session.Tab()

	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == expectedBuffer && candidate.CursorX == expectedCursor
	})

	assert.Equal(t, expectedBuffer, result.BufferAfterPrompt())
	assert.Equal(t, expectedCursor, result.CursorX)
}

func TestPtyZsh_CompletionStyles(t *testing.T) {
	t.Parallel()

	t.Run("menu yes select", func(t *testing.T) {
		t.Parallel()

		workspace := setupShellCompletion(t)
		session := workspace.StartPtySessionWithRC(t, "shell-completion", "zsh", "zstyle ':completion:*' menu yes select")

		expectedBuffer := "shell-completion deploy --base-image"
		expectedCursor := len("CONGA> " + expectedBuffer + " ")

		session.Type("shell-completion deploy --")
		session.Tab()

		result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
			return candidate.BufferAfterPrompt() == expectedBuffer && candidate.CursorX == expectedCursor
		})

		assert.Equal(t, expectedBuffer, result.BufferAfterPrompt())
		assert.Equal(t, expectedCursor, result.CursorX)
	})

	t.Run("group headings", func(t *testing.T) {
		t.Parallel()

		workspace := setupShellCompletion(t)
		session := workspace.StartPtySessionWithRC(t, "shell-completion", "zsh", "zstyle ':completion:*:descriptions' format '=== %d ==='")

		session.Type("shell-completion logs ")
		session.Tab()

		result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
			return strings.Contains(candidate.Screen, "=== arguments ===")
		})

		assert.Contains(t, result.Screen, "=== arguments ===")
	})
}

func TestPtyZsh_CompleteAliases(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)
	aliasRC := strings.Join([]string{
		"setopt complete_aliases",
		"alias c=shell-completion",
		"compdef _shell_completion_completion c",
	}, "\n")
	session := workspace.StartPtySessionWithRC(t, "shell-completion", "zsh", aliasRC)

	session.Type("c logs ")
	session.Tab()

	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return ptyHasToken(candidate.Screen, "auth") && ptyHasToken(candidate.Screen, "billing")
	})

	assert.True(t, ptyHasToken(result.Screen, "auth"))
	assert.True(t, ptyHasToken(result.Screen, "billing"))
}

func TestPtyZsh_UserZstylesSurvive(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "zsh")

	session.Type(`zstyle ':completion:*' group-name '%d'`)
	session.PressEnter()
	session.Type(`zstyle ':completion:*' list-colors 'ln=target'`)
	session.PressEnter()

	session.Type("shell-completion deploy --")
	session.Tab()
	session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return ptyHasToken(candidate.Screen, "--env")
	})
	session.CtrlC()
	session.PressEnter()

	session.Type(`zstyle -L ':completion:*' group-name`)
	session.PressEnter()
	session.Type(`zstyle -L ':completion:*' list-colors`)
	session.PressEnter()
	result := session.Capture()

	assert.Contains(t, result.Screen, "group-name %d")
	assert.Contains(t, result.Screen, "list-colors 'ln=target'")
	assert.NotContains(t, result.Screen, "group-name ''")
	assert.NotContains(t, result.Screen, "=(#b)")
}

func TestPtyZsh_DescriptionsShownByDefault(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "zsh")

	session.Type("shell-completion ")
	session.Tab()

	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return strings.Contains(candidate.Screen, "Deploy service to a cluster")
	})

	assert.Contains(t, result.Screen, "Deploy service to a cluster")
}

func TestPtyZsh_VerboseZstyleHidesDescriptions(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "zsh")

	session.Type(`zstyle ':completion:*' verbose false`)
	session.PressEnter()

	session.Type("shell-completion ")
	session.Tab()
	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return ptyHasToken(candidate.Screen, "deploy")
	})

	assert.NotContains(t, result.Screen, "Deploy service to a cluster")
	assert.True(t, ptyHasToken(result.Screen, "deploy"))
}

func TestPtyZsh_AliasShownByDefault(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "zsh")

	session.Type("shell-completion ")
	session.Tab()

	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return ptyHasToken(candidate.Screen, "d")
	})

	assert.True(t, ptyHasToken(result.Screen, "d"))
}

func TestPtyZsh_ShowAliasesZstyleHidesAlias(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "zsh")

	session.Type(`zstyle ':completion:*' show-aliases false`)
	session.PressEnter()

	session.Type("shell-completion ")
	session.Tab()
	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return ptyHasToken(candidate.Screen, "deploy")
	})

	assert.True(t, ptyHasToken(result.Screen, "deploy"))
	assert.False(t, ptyHasToken(result.Screen, "d"))
}

func TestPtyZsh_DefaultSeparatorColorsBothColumns(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "zsh")

	session.Type(`zstyle ':completion:*' show-aliases false`)
	session.PressEnter()

	session.Type("shell-completion --")
	session.Tab()
	session.Capture()
	session.Tab()
	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return strings.Contains(candidate.Screen, "-- Path to a file")
	})

	assert.Contains(t, result.Screen, "-- Path to a file")
	assert.True(t, ptyStyledBefore(result.ScreenEscaped, "--kubeconfig"), "two-tone entry must color the display column")
	assert.True(t, ptyDimWithPadding(result.ScreenEscaped, "-- Path to a file"), "the description column must carry the description color")
}

func TestPtyZsh_ListSeparatorColorsBothColumns(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "zsh")

	session.Type(`zstyle ':completion:*' show-aliases false`)
	session.PressEnter()
	session.Type(`zstyle ':completion:*' list-separator '<->'`)
	session.PressEnter()

	session.Type("shell-completion --")
	session.Tab()
	session.Capture()
	session.Tab()
	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return strings.Contains(candidate.Screen, "<-> Path to a file")
	})

	assert.Contains(t, result.Screen, "<-> Path to a file")
	assert.True(t, ptyStyledBefore(result.ScreenEscaped, "--kubeconfig"), "two-tone entry must color the display column")
	assert.True(t, ptyDimWithPadding(result.ScreenEscaped, "<-> Path to a file"), "the description column must carry the description color")
}

func TestPtyZsh_StyleLimitCatchAllColorsDescriptions(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "zsh")

	session.Type(`zstyle ':completion:*' show-aliases false`)
	session.PressEnter()
	session.Type("export CONGA_ZSH_STYLE_LIMIT=0")
	session.PressEnter()

	session.Type("shell-completion ")
	session.Tab()
	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return strings.Contains(candidate.Screen, "-- Stream and export service logs")
	})

	assert.Contains(t, result.Screen, "-- Stream and export service logs")
	assert.True(t, ptyDimWithPadding(result.ScreenEscaped, "-- Stream and export service logs"), "the catch-all must color the description column")
	assert.False(t, ptyStyledBefore(result.ScreenEscaped, "logs"), "no per-candidate entries are emitted when the style limit is zero")
}

// ptyStyledBefore reports whether text is immediately preceded by an SGR
// sequence in the escape form of the screen.
func ptyStyledBefore(screenEscaped, text string) bool {
	return regexp.MustCompile(`\x1b\[[0-9;]*m` + regexp.QuoteMeta(text)).MatchString(screenEscaped)
}

// ptyDimWithPadding reports whether text is preceded by the dim SGR sequence
// and at least one padding space (the description column starts after the
// aligned display column).
func ptyDimWithPadding(screenEscaped, text string) bool {
	return regexp.MustCompile(`\x1b\[2m(?:\x1b\[[0-9;]*m)* +` + regexp.QuoteMeta(text)).MatchString(screenEscaped)
}

func TestPtyFish_SecondTabInsertsFirstCandidate(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "fish")
	clusters := []string{ptyClusterCandidateUS, ptyClusterCandidateEU, ptyClusterCandidateAP}

	session.Type(ptyClusterCommandLine)
	session.Tab()
	session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == ptyClusterPrefix && ptyHasAll(candidate.Screen, clusters)
	})
	session.Tab()

	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == ptyClusterFirst && ptyHasAll(candidate.Screen, clusters)
	})

	assert.Equal(t, ptyClusterFirst, result.BufferAfterPrompt())
	assert.Contains(t, result.Screen, ptyClusterCandidateUS)
	assert.Contains(t, result.Screen, ptyClusterCandidateEU)
	assert.Contains(t, result.Screen, ptyClusterCandidateAP)
}

func TestPtyFish_TabCompletesColonCandidate(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "fish")

	expectedBuffer := "shell-completion deploy --image api-gateway:v3.2.1-rc1"
	expectedCursor := len("CONGA> " + expectedBuffer + " ")

	session.Type("shell-completion deploy --image api-gateway:v3.2.1-")
	session.Tab()

	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == expectedBuffer && candidate.CursorX == expectedCursor
	})

	assert.Equal(t, expectedBuffer, result.BufferAfterPrompt())
	assert.Equal(t, expectedCursor, result.CursorX)
}

func TestPtyPowerShell_TabCompletesColonCandidate(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "powershell")

	expectedBuffer := "shell-completion deploy --image api-gateway:v3.2.1-rc1"
	expectedCursor := len("CONGA> " + expectedBuffer + " ")

	session.Type("shell-completion deploy --image api-gateway:v3.2.1-")
	session.Tab()

	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == expectedBuffer && candidate.CursorX == expectedCursor
	})

	assert.Equal(t, expectedBuffer, result.BufferAfterPrompt())
	assert.Equal(t, expectedCursor, result.CursorX)
}

func TestPtyPowerShell_SecondTabListsCandidates(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "powershell")
	clusters := []string{ptyClusterCandidateUS, ptyClusterCandidateEU, ptyClusterCandidateAP}

	session.Type(ptyClusterCommandLine)
	session.Tab()
	session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == ptyClusterPrefix
	})
	session.Tab()

	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == ptyClusterPrefix && ptyHasAll(candidate.Screen, clusters)
	})

	assert.Equal(t, ptyClusterPrefix, result.BufferAfterPrompt())
	assert.Contains(t, result.Screen, ptyClusterCandidateUS)
	assert.Contains(t, result.Screen, ptyClusterCandidateEU)
	assert.Contains(t, result.Screen, ptyClusterCandidateAP)
}

func TestPtyPowerShell_TabNeverInsertsListText(t *testing.T) {
	t.Parallel()

	type tabStep struct {
		typed          string
		expectedBuffer string
		expectedCursor int
		listed         []string
	}

	testCases := map[string]struct {
		dir          string
		files        []string
		disableColor bool
		steps        []tabStep
	}{
		"same color files leave line unchanged and list both": {
			dir:   "noshare",
			files: []string{"a.yaml", "b.yaml"},
			steps: []tabStep{
				{
					typed:          "wordtool --kubeconfig ",
					expectedBuffer: "wordtool --kubeconfig",
					expectedCursor: len("CONGA> wordtool --kubeconfig "),
					listed:         []string{"a.yaml", "b.yaml"},
				},
			},
		},
		"mixed quoting completes shared prefix": {
			dir:   "mixed",
			files: []string{"data.csv", "data set.csv"},
			steps: []tabStep{
				{
					typed:          "wordtool --kubeconfig da",
					expectedBuffer: "wordtool --kubeconfig data",
					expectedCursor: len("CONGA> wordtool --kubeconfig data"),
				},
			},
		},
		"mixed quoting with equals keeps flag": {
			dir:   "mixed-eq",
			files: []string{"data.csv", "data set.csv"},
			steps: []tabStep{
				{
					typed:          "wordtool --kubeconfig=da",
					expectedBuffer: "wordtool --kubeconfig=data",
					expectedCursor: len("CONGA> wordtool --kubeconfig=data"),
				},
			},
		},
		"continued plain value omits trailing space": {
			dir:   "readme",
			files: []string{"README", "README (copy)"},
			steps: []tabStep{
				{
					typed:          "wordtool --kubeconfig RE",
					expectedBuffer: "wordtool --kubeconfig README",
					expectedCursor: len("CONGA> wordtool --kubeconfig README"),
				},
			},
		},
		"all quoted dir and file continue into directory": {
			dir:   "dirfile",
			files: []string{"My Dir/inner.yaml", "My File.yaml"},
			steps: []tabStep{
				{
					typed:          "wordtool --kubeconfig My",
					expectedBuffer: "wordtool --kubeconfig 'My",
					expectedCursor: len("CONGA> wordtool --kubeconfig 'My "),
				},
				{
					typed:          "D",
					expectedBuffer: "wordtool --kubeconfig 'My Dir/'",
					expectedCursor: len("CONGA> wordtool --kubeconfig 'My Dir/'"),
				},
			},
		},
		"mixed quoting with equals and color disabled": {
			dir:          "mixed-eq-nocolor",
			files:        []string{"data.csv", "data set.csv"},
			disableColor: true,
			steps: []tabStep{
				{
					typed:          "wordtool --kubeconfig=da",
					expectedBuffer: "wordtool --kubeconfig=data",
					expectedCursor: len("CONGA> wordtool --kubeconfig=data"),
				},
			},
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			workspace := setupWordtool(t)
			for _, relPath := range testCase.files {
				workspace.WriteFile(t, filepath.Join(testCase.dir, relPath), []byte("data"))
			}

			session := workspace.StartPtySession(t, "wordtool", "powershell")

			subDir := filepath.Join(workspace.WorkDir, testCase.dir)
			escapedDir := strings.ReplaceAll(subDir, "'", "''")
			setup := "cd '" + escapedDir + "'"

			if testCase.disableColor {
				setup += "; $env:CONGA_COLOR = '0'"
			}

			session.Type(setup + "; clear")
			session.PressEnter()
			session.Capture()

			for _, step := range testCase.steps {
				session.Type(step.typed)
				session.Tab()

				result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
					if candidate.BufferAfterPrompt() != step.expectedBuffer || candidate.CursorX != step.expectedCursor {
						return false
					}

					for _, item := range step.listed {
						if !strings.Contains(candidate.Screen, item) {
							return false
						}
					}

					return true
				})

				assert.Equal(t, step.expectedBuffer, result.BufferAfterPrompt())
				assert.Equal(t, step.expectedCursor, result.CursorX)

				for _, item := range step.listed {
					assert.Contains(t, result.Screen, item)
				}
			}
		})
	}
}

func TestPtyNushell_SecondTabKeepsMenuAndBuffer(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "nushell")
	clusters := []string{ptyClusterCandidateUS, ptyClusterCandidateEU, ptyClusterCandidateAP}

	session.Type(ptyClusterCommandLine)
	session.Tab()
	firstResult := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		buffer, _ := ptyLineState(candidate)

		return buffer == ptyClusterPrefix && ptyHasAll(candidate.Screen, clusters)
	})
	assert.Contains(t, firstResult.Screen, ptyClusterCandidateUS)
	assert.Contains(t, firstResult.Screen, ptyClusterCandidateEU)
	assert.Contains(t, firstResult.Screen, ptyClusterCandidateAP)

	session.Tab()
	session.Type("u")

	expectedBuffer := ptyClusterPrefix + "u"
	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		buffer, _ := ptyLineState(candidate)

		return buffer == expectedBuffer && strings.Contains(candidate.Screen, ptyClusterCandidateUS)
	})

	buffer, _ := ptyLineState(result)
	assert.Equal(t, expectedBuffer, buffer)
	assert.NotContains(t, buffer, ptyClusterCandidateAP)
	assert.Contains(t, result.Screen, ptyClusterCandidateUS)
}

func TestPtyElvish_SecondTabOpensMenuAndInsertsFirstCandidate(t *testing.T) {
	t.Parallel()

	session := startShellCompletionPty(t, "elvish")
	clusters := []string{ptyClusterCandidateUS, ptyClusterCandidateEU, ptyClusterCandidateAP}

	session.Type(ptyClusterCommandLine)
	session.Tab()
	session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == ptyClusterPrefix
	})
	session.Tab()

	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == ptyClusterFirst && ptyHasAll(candidate.Screen, clusters)
	})

	assert.Equal(t, ptyClusterFirst, result.BufferAfterPrompt())
	assert.Contains(t, result.Screen, ptyClusterCandidateUS)
	assert.Contains(t, result.Screen, ptyClusterCandidateEU)
	assert.Contains(t, result.Screen, ptyClusterCandidateAP)
}

// ptyTokenOrder returns the given tokens in the order they appear on screen
// as whitespace-separated fields.
func ptyTokenOrder(screen string, tokens ...string) []string {
	return slices.DeleteFunc(strings.Fields(screen), func(field string) bool {
		return !slices.Contains(tokens, field)
	})
}

// TestPtyKeepOrder pins the candidate order bash and zsh show on screen: a
// KeepOrder predictor (logs --severity) keeps its declared order, and a plain
// enum (logs --env, declared staging, production, qa) is sorted by the shell.
func TestPtyKeepOrder(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		shell    string
		line     string
		tabs     int
		tokens   []string
		expected []string
	}{
		"bash keeporder":  {"bash", "shell-completion logs --severity ", 2, []string{"debug", "info", "warn", "error"}, []string{"debug", "info", "warn", "error"}},
		"bash plain enum": {"bash", "shell-completion logs --env ", 2, []string{"staging", "production", "qa"}, []string{"production", "qa", "staging"}},
		"zsh keeporder":   {"zsh", "shell-completion logs --severity ", 1, []string{"debug", "info", "warn", "error"}, []string{"debug", "info", "warn", "error"}},
		"zsh plain enum":  {"zsh", "shell-completion logs --env ", 1, []string{"staging", "production", "qa"}, []string{"production", "qa", "staging"}},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			session := startShellCompletionPty(t, testCase.shell)

			session.Type(testCase.line)

			for range testCase.tabs - 1 {
				session.Tab()
				session.Capture()
			}

			session.Tab()

			result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
				return len(ptyTokenOrder(candidate.Screen, testCase.tokens...)) == len(testCase.tokens)
			})

			assert.Equal(t, testCase.expected, ptyTokenOrder(result.Screen, testCase.tokens...))
		})
	}
}

// TestPtyZshOrder pins the declared order on screen under the zsh
// styles that make _describe sort or regroup: verbose set to false, and the
// default list-grouped with candidates sharing a description.
func TestPtyZshOrder(t *testing.T) {
	t.Parallel()

	t.Run("verbose no", func(t *testing.T) {
		t.Parallel()

		session := startShellCompletionPty(t, "zsh")
		session.Type("zstyle ':completion:*' verbose no")
		session.PressEnter()
		session.Capture()
		session.Type("shell-completion logs --severity ")

		session.Tab()
		result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
			return len(ptyTokenOrder(candidate.Screen, "debug", "info", "warn", "error")) == 4
		})

		assert.Equal(t, []string{"debug", "info", "warn", "error"}, ptyTokenOrder(result.Screen, "debug", "info", "warn", "error"))
	})

	t.Run("shared descriptions", func(t *testing.T) {
		t.Parallel()

		session := setupOrdertool(t).StartPtySession(t, "ordertool", "zsh")
		session.Type("ordertool --level ")

		session.Tab()
		result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
			return len(ptyTokenOrder(candidate.Screen, "debug", "info", "warn", "error")) == 4
		})

		assert.Equal(t, []string{"debug", "info", "warn", "error"}, ptyTokenOrder(result.Screen, "debug", "info", "warn", "error"))
	})
}

// TestPtyWordHandling pins the bash, zsh, and nushell buffers for values
// containing a space: a shared prefix inserts an escaped space and typing on
// reaches the directory, an open quote is continued and closed without
// doubling, a quoted directory keeps its path when completing inside it, and a
// non-ASCII word before the cursor in a UTF-8 locale does not shift the cursor
// offset. It also pins that bash keeps the '@' of a typed value. A backslash
// typed inside a double quote reaches zsh's PREFIX already backslash-quoted,
// which the zsh harness does not model, and a '!' inside double quotes keeps
// its backslash only while banghist is on.
func TestPtyWordHandling(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		shell    string
		utf8     bool
		options  string
		typed    []string
		expected string
	}{
		"bash shared prefix then directory":     {"bash", false, "", []string{"wordtool --kubeconfig My", "D"}, `wordtool --kubeconfig My\ Dir/`},
		"bash open quote value":                 {"bash", false, "", []string{`wordtool --env "m`}, `wordtool --env "my env"`},
		"bash inside quoted directory":          {"bash", false, "", []string{`wordtool --kubeconfig "My Dir/i`}, `wordtool --kubeconfig "My Dir/inner.yaml"`},
		"bash non-ascii word before cursor":     {"bash", true, "", []string{"wordtool --kubeconfig héé --env p"}, "wordtool --kubeconfig héé --env prod"},
		"bash at sign in value":                 {"bash", false, "", []string{"wordtool --image pkg@1"}, "wordtool --image pkg@1.2.0"},
		"zsh shared prefix then directory":      {"zsh", false, "", []string{"wordtool --kubeconfig My", "D"}, `wordtool --kubeconfig My\ Dir/`},
		"zsh open quote value":                  {"zsh", false, "", []string{`wordtool --env "m`}, `wordtool --env "my env"`},
		"zsh inside quoted directory":           {"zsh", false, "", []string{`wordtool --kubeconfig "My Dir/i`}, `wordtool --kubeconfig "My Dir/inner.yaml"`},
		"zsh non-ascii word before cursor":      {"zsh", true, "", []string{"wordtool --kubeconfig héé --env p"}, "wordtool --kubeconfig héé --env prod"},
		"zsh open quote keeps a backslash":      {"zsh", false, "", []string{`wordtool --kubeconfig "back\s`}, `wordtool --kubeconfig "back\\slash.yaml"`},
		"zsh open quote escapes a history bang": {"zsh", false, "", []string{`wordtool --env "a`}, `wordtool --env "a\!b"`},
		"zsh open quote bang under nobanghist":  {"zsh", false, "setopt nobanghist", []string{`wordtool --env "a`}, `wordtool --env "a!b"`},
		"nushell inside quoted directory":       {"nushell", false, "", []string{`wordtool --kubeconfig "My Dir/i`}, `wordtool --kubeconfig "My Dir/inner.yaml"`},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			workspace := setupWordtool(t)
			session := workspace.StartPtySession(t, "wordtool", testCase.shell)

			setup := "cd '" + workspace.WorkDir + "'"
			if testCase.utf8 {
				setup += " && export LC_ALL=C.UTF-8"
			}

			if testCase.options != "" {
				setup += " && " + testCase.options
			}

			session.Type(setup + "; clear")
			session.PressEnter()
			session.Capture()

			for i, text := range testCase.typed {
				session.Type(text)
				session.Tab()

				if i < len(testCase.typed)-1 {
					session.CaptureWhen(func(candidate *shell.PtyResult) bool {
						return strings.Contains(candidate.BufferAfterPrompt(), `My\`)
					})
				}
			}

			result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
				buffer, _ := ptyLineState(candidate)

				return buffer == testCase.expected
			})

			buffer, _ := ptyLineState(result)
			assert.Equal(t, testCase.expected, buffer)
		})
	}
}

// TestPtyRedirectTarget pins the redirect target in every shell: Tab after a
// redirection operator completes the one file in the working directory and
// shows no subcommand candidates. Nushell redirects stdout with "o>"; a bare
// ">" is an ordinary argument there.
func TestPtyRedirectTarget(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		shell string
		line  string
	}{
		"bash":       {"bash", "shell-completion > "},
		"zsh":        {"zsh", "shell-completion > "},
		"fish":       {"fish", "shell-completion > "},
		"powershell": {"powershell", "shell-completion > "},
		"nushell":    {"nushell", "shell-completion o> "},
		"elvish":     {"elvish", "shell-completion > "},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			workspace := setupShellCompletion(t)
			workspace.WriteFile(t, "output.log", []byte("log"))
			session := workspace.StartPtySession(t, "shell-completion", testCase.shell)
			session.Type("cd '" + workspace.WorkDir + "'")
			session.PressEnter()
			session.Capture()
			session.Type("clear")
			session.PressEnter()
			session.Capture()
			session.Type(testCase.line)

			session.Tab()
			result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
				buffer, _ := ptyLineState(candidate)

				return strings.Contains(buffer, "output.log")
			})

			buffer, _ := ptyLineState(result)
			assert.Contains(t, buffer, "output.log")
			assert.False(t, ptyHasToken(result.Screen, "deploy"), "subcommand candidates must not appear at a redirect target")
			assert.False(t, ptyHasToken(result.Screen, "logs"), "subcommand candidates must not appear at a redirect target")
		})
	}
}

// TestPtyBash_RedirectTargetQuotesFilename pins the quoting of a filename
// completed at a redirect target: readline escapes the space, because the
// snippet turns noquote off for the default completion.
func TestPtyBash_RedirectTargetQuotesFilename(t *testing.T) {
	t.Parallel()

	workspace := setupShellCompletion(t)
	workspace.WriteFile(t, "my notes.txt", []byte("notes"))
	session := workspace.StartPtySession(t, "shell-completion", "bash")
	session.Type("cd '" + workspace.WorkDir + "' && clear")
	session.PressEnter()
	session.Capture()
	session.Type("shell-completion > my")

	expectedBuffer := `shell-completion > my\ notes.txt`
	expectedCursor := len(`CONGA> shell-completion > my\ notes.txt `)

	session.Tab()
	result := session.CaptureWhen(func(candidate *shell.PtyResult) bool {
		return candidate.BufferAfterPrompt() == expectedBuffer && candidate.CursorX == expectedCursor
	})

	assert.Equal(t, expectedBuffer, result.BufferAfterPrompt())
	assert.Equal(t, expectedCursor, result.CursorX)
}
