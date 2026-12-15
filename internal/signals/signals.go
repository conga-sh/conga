// Package signals provides the platform signal table shared by the signal
// completion predictors and the syscall.Signal type parser.
package signals

import (
	"slices"
	"strings"
	"syscall"

	"github.com/conga-sh/conga/internal/intx"
)

// Entry describes a single known POSIX / system signal.
type Entry struct {
	Name        string
	ShortName   string
	Signal      syscall.Signal
	Description string
	Style       string
}

// Known returns the signal table for the current platform.
func Known() []Entry {
	return slices.Clone(platformSignals)
}

// Max returns the highest valid signal number on the current platform.
func Max() int {
	return maxSignal
}

// Lookup parses a signal by name (e.g. "SIGTERM", "TERM", "hup") or numeric
// string ("15"), reporting whether the input references a known signal.
// Numeric inputs are accepted only in the range 1..Max().
func Lookup(raw string) (syscall.Signal, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}

	if num, err := intx.ParseInt(raw, 0); err == nil && num >= 1 && num <= maxSignal {
		return syscall.Signal(num), true
	}

	upper := strings.ToUpper(raw)

	for _, sig := range platformSignals {
		if strings.EqualFold(sig.Name, upper) || strings.EqualFold(sig.ShortName, upper) {
			return sig.Signal, true
		}
	}

	return 0, false
}
