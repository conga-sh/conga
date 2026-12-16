package signals_test

import (
	"strconv"
	"syscall"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/signals"
)

func TestKnown_TableNonEmpty(t *testing.T) {
	t.Parallel()

	known := signals.Known()

	assertx.Greater(t, len(known), 0, "expected a non-empty platform signal table")

	for _, entry := range known {
		assert.NotZero(t, entry.Name, "expected every signal entry to have a name")
		assertx.Greater(t, entry.Signal, 0, "expected every signal entry to have a positive number")
	}
}

func TestLookup_KnownSignals(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		raw      string
		expected syscall.Signal
	}{
		{name: "full name uppercase", raw: "SIGTERM", expected: syscall.SIGTERM},
		{name: "full name lowercase", raw: "sighup", expected: syscall.SIGHUP},
		{name: "short name uppercase", raw: "HUP", expected: syscall.SIGHUP},
		{name: "short name lowercase", raw: "term", expected: syscall.SIGTERM},
		{name: "numeric POSIX signal", raw: "15", expected: syscall.SIGTERM},
		{name: "hexadecimal POSIX signal", raw: "0x9", expected: syscall.Signal(9)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			sig, ok := signals.Lookup(test.raw)

			assert.True(t, ok)
			assert.Equal(t, test.expected, sig)
		})
	}
}

func TestLookup_UnknownSignals(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "whitespace only", raw: "   "},
		{name: "zero", raw: "0"},
		{name: "out of range number", raw: "999"},
		{name: "leading zero decimal", raw: "015"},
		{name: "negative number", raw: "-1"},
		{name: "unknown word", raw: "NOTASIGNAL"},
		{name: "unknown SIG prefix", raw: "SIG_NOPE"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			sig, ok := signals.Lookup(test.raw)

			assert.False(t, ok)
			assert.Equal(t, syscall.Signal(0), sig)
		})
	}
}

func TestMax_AtLeastHighestKnown(t *testing.T) {
	t.Parallel()

	highest := 0

	for _, entry := range signals.Known() {
		if int(entry.Signal) > highest {
			highest = int(entry.Signal)
		}
	}

	assertx.GreaterOrEqual(t, signals.Max(), highest, "Max()=%d but highest known signal is %d", signals.Max(), highest)
}

func TestLookup_NumericBounds(t *testing.T) {
	t.Parallel()

	sig, ok := signals.Lookup(strconv.Itoa(signals.Max()))

	assert.True(t, ok)
	assert.Equal(t, syscall.Signal(signals.Max()), sig)

	sig, ok = signals.Lookup(strconv.Itoa(signals.Max() + 1))

	assert.False(t, ok)
	assert.Equal(t, syscall.Signal(0), sig)
}
