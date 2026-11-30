package spec

import (
	"strconv"
	"strings"
	"time"
)

const (
	// durationMaxText and durationMinText are the limits of time.Duration as
	// time.Duration.String renders them. They are constants so the package keeps
	// no package-level state.
	durationMaxText = "2562047h47m16.854775807s"
	durationMinText = "-2562047h47m16.854775808s"
)

// DurationOverflowError is a duration that time.ParseDuration rejects only
// because its value does not fit a time.Duration. It unwraps to
// strconv.ErrRange, as an out-of-range integer does, and its note is the limit
// on the side that overflowed. Its text is the runtime value error without the
// subject: value "9999999999h" is out of range.
type DurationOverflowError struct {
	// Raw is the duration as given.
	Raw string
}

// Error renders the overflowing value, quoted.
func (e *DurationOverflowError) Error() string {
	return "value " + strconv.Quote(e.Raw) + " is out of range"
}

// Unwrap returns strconv.ErrRange.
func (e *DurationOverflowError) Unwrap() error { return strconv.ErrRange }

// Note returns the limit on the side that overflowed: "max
// 2562047h47m16.854775807s", or "min -2562047h47m16.854775808s" when the
// duration starts with "-".
func (e *DurationOverflowError) Note() string {
	if strings.HasPrefix(e.Raw, "-") {
		return "min " + durationMinText
	}

	return "max " + durationMaxText
}

// DurationOverflow returns the overflow error for raw, or nil when raw is not
// a duration that overflows. time.ParseDuration reports overflow as the same
// error as bad syntax, so the check scans raw against the whole ParseDuration
// grammar: an optional sign, then one or more components of a number with an
// optional fraction and a known unit. An unknown or missing unit is a unit
// error, and so is any other input ParseDuration rejects, even when its number
// also overflows.
func DurationOverflow(raw string) *DurationOverflowError {
	if _, err := time.ParseDuration(raw); err == nil || !matchesDurationGrammar(raw) {
		return nil
	}

	return &DurationOverflowError{Raw: raw}
}

// matchesDurationGrammar reports whether raw is a sign followed by one or more
// number-and-unit components, as time.ParseDuration reads them, ignoring the
// size of the values.
func matchesDurationGrammar(raw string) bool {
	remaining := raw
	if strings.HasPrefix(remaining, "-") || strings.HasPrefix(remaining, "+") {
		remaining = remaining[1:]
	}

	if remaining == "" {
		return false
	}

	for remaining != "" {
		var ok bool

		remaining, ok = skipDurationComponent(remaining)
		if !ok {
			return false
		}
	}

	return true
}

// skipDurationComponent consumes one number-and-unit component from the start
// of text and returns the rest. ok is false when the number has no digits or
// the unit is missing or unknown.
func skipDurationComponent(text string) (string, bool) {
	digits := 0

	for digits < len(text) && isASCIIDigit(text[digits]) {
		digits++
	}

	position := digits

	if position < len(text) && text[position] == '.' {
		position++

		fraction := position
		for position < len(text) && isASCIIDigit(text[position]) {
			position++
		}

		digits += position - fraction
	}

	if digits == 0 {
		return "", false
	}

	unitStart := position
	for position < len(text) && text[position] != '.' && !isASCIIDigit(text[position]) {
		position++
	}

	switch text[unitStart:position] {
	case "ns", "us", "µs", "μs", "ms", "s", "m", "h":
		return text[position:], true
	default:
		return "", false
	}
}

func isASCIIDigit(character byte) bool {
	return '0' <= character && character <= '9'
}
