// Package pathx expands environment variables and tilde prefixes in paths,
// and quotes them for messages.
package pathx

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Expand resolves environment variables ($VAR, ${VAR}, ${VAR:-default})
// and tilde (~, ~/) into a clean, platform-specific path.
func Expand(path string) string {
	if path == "" {
		return ""
	}

	return filepath.Clean(ExpandUncleaned(path))
}

// ExpandUncleaned resolves environment variables and tilde like Expand but
// skips filepath.Clean, so the text keeps the form it was typed in: "./tool"
// stays "./tool" and "tool/" keeps its separator.
func ExpandUncleaned(path string) string {
	expanded := os.Expand(path, func(key string) string {
		if varName, fallback, found := strings.Cut(key, ":-"); found {
			if value := os.Getenv(varName); value != "" {
				return value
			}

			return fallback
		}

		return os.Getenv(key)
	})

	return ExpandTilde(expanded, os.Getenv)
}

// HomeDir returns the user's home directory: the getenv("HOME") value when
// non-empty, otherwise os.UserHomeDir, otherwise "" when the home directory
// cannot be resolved.
func HomeDir(getenv func(string) string) string {
	if getenv != nil {
		if home := getenv("HOME"); home != "" {
			return home
		}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	return home
}

// ExpandTilde resolves a leading tilde (~, ~/) into the user's home directory
// resolved via HomeDir. Paths without a tilde prefix are returned unchanged,
// as are tilde paths when the home directory cannot be resolved.
func ExpandTilde(path string, getenv func(string) string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") && !strings.HasPrefix(path, `~\`) {
		return path
	}

	home := HomeDir(getenv)
	if home == "" {
		return path
	}

	if path == "~" {
		return home
	}

	return filepath.Join(home, path[2:])
}

// Quote returns path in double quotes for a message. It escapes what
// strconv.Quote escapes, except that a backslash stays single, so a Windows
// path reads as the user typed it. The result is for reading, not for
// strconv.Unquote.
func Quote(path string) string {
	return strings.ReplaceAll(strconv.Quote(path), `\\`, `\`)
}
