// Package powershell renders completion results as the JSON payload consumed
// by the generated registration snippet and generates the
// Register-ArgumentCompleter snippets for the wire protocol
// (docs/completion-wire-protocol.md).
package powershell

import (
	"cmp"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/conga-sh/conga/internal/completion/export"
	"github.com/conga-sh/conga/internal/completion/wire"
	"github.com/conga-sh/conga/internal/style"
)

// sgrEscape opens a backtick-escaped SGR sequence and sgrReset is the full
// ECMA-48 reset (SGR 0). The literal "`e[" form is resolved to a real escape
// character by the generated snippet's PowerShell replace.
const (
	sgrEscape = "`e["
	sgrReset  = "`e[0m"
)

// metacharacters lists the whitespace and PowerShell metacharacters that
// force single-quoting of a candidate value, including the Unicode single
// quotes (U+2018–U+201B) and double quotes (U+201C–U+201E) PowerShell
// accepts. leadingMetacharacters force quoting only at the start of a value:
// '@' starts a splat or here-string, and the en dash, em dash, and horizontal
// bar (U+2013–U+2015), which PowerShell's tokenizer accepts as a parameter
// dash, are quoted defensively so the value stays literal.
const (
	metacharacters        = " `{}()[]*$?\\\"|<>&,;#" + wire.PowerShellSingleQuotes + "\u201c\u201d\u201e"
	leadingMetacharacters = "@\u2013\u2014\u2015"
	controlCutset         = "\n\t\r"
)

// Format renders candidates and directives in the powershell framing: the
// export JSON schema plus a per-candidate "sgr" field, with the
// presentation fields pre-composed for the snippet's CompletionResult
// mapping. "value" carries the insertion text (quoted when it contains
// whitespace or metacharacters, with a trailing space unless the nospace
// rules apply, or unless all sanitized values share their first case-folded
// UTF-16 code unit, at least one value needs quotes, and not all values are
// quoted with a trailing space, in which case quoted values and plain values
// continued with a space by another candidate omit their trailing space);
// "display" carries the ListItemText content ("display (description)"
// normally, the bare display in tooltip mode, with a leading space on the
// first item when values do not share a first unit and all list texts do
// so PSReadLine shows the list instead of inserting shared list text); "description" carries the ToolTip content (the clamped description
// in tooltip mode, a single space otherwise). Styled segments are wrapped in
// backtick-escaped SGR sequences when color is enabled. Candidates with an
// empty value never reach the framing (wire.FromResult drops them).
// toComplete is accepted for seam symmetry and ignored: the framing is
// position-independent.
func Format(toComplete string, directives wire.Directives, candidates []wire.Candidate) string {
	colorOn := !wire.ColorDisabled()
	tooltip := wire.Tooltip()

	sanitizedValues := make([]string, len(candidates))
	for i, candidate := range candidates {
		sanitizedValues[i] = sanitizeField(candidate.Value)
	}

	valuesShareFirst, dropQuotedSpace := valueAlignment(directives, sanitizedValues)

	var spacePrefixes map[string]struct{}
	if dropQuotedSpace {
		spacePrefixes = collectSpacePrefixes(sanitizedValues)
	}

	prepared := make([]wire.Candidate, 0, len(candidates))
	for i, candidate := range candidates {
		dropSpace := false

		if dropQuotedSpace {
			if quoteNeeded(sanitizedValues[i]) {
				dropSpace = true
			} else if len(spacePrefixes) > 0 {
				_, dropSpace = spacePrefixes[strings.ToLower(sanitizedValues[i])]
			}
		}

		prepared = append(prepared, composeCandidate(candidate, directives, colorOn, tooltip, dropSpace))
	}

	// When values do not all share a first UTF-16 unit, PSReadLine's
	// GetUnambiguousPrefix falls back to the shared prefix of ListItemText
	// and inserts it into the command line (including SGR escapes and UTF-16
	// high surrogates). A leading space on the first item breaks that shared
	// prefix so PSReadLine shows the list instead. PSReadLine trims each
	// ListItemText before drawing, so the space never appears on screen.
	if len(prepared) > 1 && !valuesShareFirst && shareFirstUTF16Unit(prepared, func(candidate wire.Candidate) string { return candidate.Display }) {
		prepared[0].Display = " " + prepared[0].Display
	}

	return export.Marshal(directives, prepared, sgrResolver(colorOn))
}

// composeCandidate renders one candidate's wire fields into their final
// presentation content: the quoted insertion value, the ListItemText, and
// the ToolTip. dropTrailingSpace omits the trailing space on the insertion
// value in addition to the nospace rules.
func composeCandidate(candidate wire.Candidate, directives wire.Directives, colorOn bool, tooltip bool, dropTrailingSpace bool) wire.Candidate {
	value := sanitizeField(candidate.Value)
	noSpace := directives.NoSpaceFor(value)

	if quoteNeeded(value) {
		value = wire.QuotePowerShell(value)
	}

	if !noSpace && !dropTrailingSpace {
		value += " "
	}

	display := sanitizeField(candidate.Display)
	description := sanitizeField(candidate.TrimmedDescription())

	listItem, toolTip := composePresentation(display, description, valueStyleSGR(candidate.Style), colorOn, tooltip)

	return wire.Candidate{
		Value:       value,
		Display:     ensureNotEmpty(listItem),
		Description: ensureNotEmpty(toolTip),
		Style:       candidate.Style,
		Tag:         candidate.Tag,
	}
}

// composePresentation resolves the ListItemText and ToolTip content for one
// candidate: the description joins the ListItemText as a "(description)"
// suffix unless tooltip mode moves it into the ToolTip; color-enabled
// renderings wrap the segments in backtick-escaped SGR sequences with a
// trailing reset.
func composePresentation(display string, description string, valueSGR string, colorOn bool, tooltip bool) (string, string) {
	descriptionSGR := style.SGR(style.Theme.Description)

	switch {
	case !colorOn && tooltip:
		return display, description
	case !colorOn:
		if description != "" {
			return display + " (" + description + ")", " "
		}

		return display, " "
	case tooltip:
		return styledText(valueSGR, display), styledText(descriptionSGR, description)
	default:
		var builder strings.Builder

		builder.WriteString(escape(valueSGR, display))

		if description != "" {
			builder.WriteString(escape(descriptionSGR, " ("+description+")"))
		}

		if valueSGR != "" || (description != "" && descriptionSGR != "") {
			builder.WriteString(sgrReset)
		}

		return builder.String(), " "
	}
}

// valueStyleSGR resolves the SGR parameter numbers for a candidate's value
// styling: the candidate's own style tokens, falling back to the theme's
// default value style.
func valueStyleSGR(candidateStyle string) string {
	return style.SGR(cmp.Or(candidateStyle, style.Theme.Value))
}

// sgrResolver renders the per-candidate "sgr" field: the ECMA-48 SGR
// parameter numbers of the raw style tokens, present when the candidate
// carries a style and color is enabled.
func sgrResolver(colorOn bool) export.StyleResolver {
	return func(candidate wire.Candidate) string {
		if !colorOn || candidate.Style == "" {
			return ""
		}

		return style.SGR(candidate.Style)
	}
}

// escape opens a styled segment: the backtick-escaped SGR sequence followed
// by the text, or the bare text when the style translates to no parameters.
func escape(sgr string, text string) string {
	if sgr == "" {
		return text
	}

	return sgrEscape + sgr + "m" + text
}

// styledText wraps text in a closed styled segment: the backtick-escaped SGR
// sequence, the text, and a full reset.
func styledText(sgr string, text string) string {
	if sgr == "" {
		return text
	}

	return sgrEscape + sgr + "m" + text + sgrReset
}

// quoteNeeded reports whether the value contains whitespace or PowerShell
// metacharacters, or starts with a character that is special only there,
// requiring single-quoting.
func quoteNeeded(value string) bool {
	if strings.ContainsAny(value, metacharacters) {
		return true
	}

	first, _ := utf8.DecodeRuneInString(value)

	return strings.ContainsRune(leadingMetacharacters, first)
}

// ensureNotEmpty substitutes a single space: CompletionResult rejects empty
// strings, and an empty ToolTip makes PowerShell discard the completion
// entirely.
func ensureNotEmpty(s string) string {
	if s == "" {
		return " "
	}

	return s
}

func sanitizeField(s string) string {
	return wire.FlattenControl(s, controlCutset)
}

func valueAlignment(directives wire.Directives, sanitizedValues []string) (bool, bool) {
	if !shareFirstUTF16Unit(sanitizedValues, func(value string) string { return value }) {
		return false, false
	}

	anyQuoted := false
	allQuotedWithSpace := true

	for _, value := range sanitizedValues {
		quoted := quoteNeeded(value)
		anyQuoted = anyQuoted || quoted
		allQuotedWithSpace = allQuotedWithSpace && quoted && !directives.NoSpaceFor(value)
	}

	return true, anyQuoted && !allQuotedWithSpace
}

func collectSpacePrefixes(sanitizedValues []string) map[string]struct{} {
	var prefixes map[string]struct{}

	for _, value := range sanitizedValues {
		before, _, ok := strings.Cut(value, " ")
		if !ok {
			continue
		}

		if prefixes == nil {
			prefixes = make(map[string]struct{})
		}

		prefixes[strings.ToLower(before)] = struct{}{}
	}

	return prefixes
}

func firstUTF16Unit(text string) (uint16, bool) {
	if text == "" {
		return 0, false
	}

	first, _ := utf8.DecodeRuneInString(text)
	encoded := utf16.Encode([]rune{unicode.ToLower(first)})

	return encoded[0], true
}

func shareFirstUTF16Unit[T any](items []T, text func(T) string) bool {
	if len(items) < 2 {
		return false
	}

	first, ok := firstUTF16Unit(text(items[0]))
	if !ok {
		return false
	}

	for _, item := range items[1:] {
		unit, valid := firstUTF16Unit(text(item))
		if !valid || unit != first {
			return false
		}
	}

	return true
}
