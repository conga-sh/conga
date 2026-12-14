// Package dotenv loads environment variables from .env files.
package dotenv

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/conga-sh/conga/internal/builderx"
	"github.com/conga-sh/conga/internal/filex"
	"github.com/conga-sh/conga/internal/pathx"
)

const maxDotenvFileSize = 16 * 1024 * 1024

// maxExpansionDepth bounds nested ${...} expansions so a crafted file
// cannot overflow the goroutine stack.
const maxExpansionDepth = 100

const (
	syntaxMissingEquals        syntaxKind = iota // no '=' in the statement
	syntaxEmptyKey                               // the key is blank
	syntaxKeyStart                               // the key starts with a character that cannot start one
	syntaxKeyCharacter                           // the key holds a character it cannot hold
	syntaxTrailingText                           // text follows a closing quote
	syntaxUnclosedSingleQuote                    // a single-quoted value never closes
	syntaxUnclosedDoubleQuote                    // a double-quoted value never closes
	syntaxUnsupportedExpansion                   // a ${...} form the grammar does not support
	syntaxUnclosedExpansion                      // a ${...} expansion never closes
	syntaxExpansionTooDeep                       // a ${...} expansion nests too deeply
)

// DotenvError represents an error reading or parsing a .env file.
type DotenvError struct {
	Path  string
	Line  int
	Msg   string
	Cause error

	// namesOrigin reports that the error prints a "from:" line naming Path.
	// Only the failure to set an environment variable does: the read and
	// parse failures name the file in their message.
	namesOrigin bool
}

func (e *DotenvError) Error() string {
	if e.Msg != "" && e.Line > 0 && e.Path != "" {
		return fmt.Sprintf(".env file %q, line %d: %s", e.Path, e.Line, e.Msg)
	}

	if e.Msg != "" {
		return e.Msg
	}

	if e.Path != "" && e.Cause != nil {
		return fmt.Sprintf("dotenv file %q: %v", e.Path, e.Cause)
	}

	return "dotenv error"
}

// Origins returns the ".env file" origin of an error that sets an environment
// variable from the file. The read and parse errors name the file in their
// message and return nil.
func (e *DotenvError) Origins() []string {
	if !e.namesOrigin {
		return nil
	}

	return []string{fmt.Sprintf(".env file %q", e.Path)}
}

func (e *DotenvError) Unwrap() error {
	return e.Cause
}

// Load loads environment variables from .env files into the current process environment.
//
// 12-Factor Preservation:
// Existing OS environment variables are never overwritten.
//
// Hierarchy:
// When paths is empty, Load automatically loads ".env" followed by ".env.local" from the
// current working directory if they exist (silently ignoring missing files).
// When explicit paths are provided, each file must exist or a DotenvError is returned.
//
// Precedence:
// Files are applied in order: a key defined in more than one file takes the value from the
// last file that defines it, while keys already present in the process environment outrank
// every file.
//
// Variable references resolve from the process environment first, then from keys defined
// earlier in the same file; a file that overrides a key already supplied by an earlier file
// in the same call expands to its own value.
func Load(paths ...string) error {
	return loadWithOrigins(os.Setenv, make(map[string]string), len(paths) > 0, paths...)
}

// LoadWith loads environment variables from .env files using setenv to set each
// variable. Passing the method value of testing.T.Setenv in tests ensures the
// variables loaded from .env files are restored automatically when the test
// finishes. When setenv is nil, LoadWith behaves like [Load] and sets the
// variables through os.Setenv.
//
// Resolution follows the same hierarchy, precedence, variable expansion, and
// 12-factor preservation rules as [Load]; the process environment remains the
// host view, so a setenv that does not mutate it (a collecting callback) also
// does not participate in later files' expansion.
func LoadWith(setenv func(key, value string), paths ...string) error {
	if setenv == nil {
		return Load(paths...)
	}

	return LoadWithOrigins(setenv, make(map[string]string), len(paths) > 0, paths...)
}

// LoadWithOrigins loads environment variables from .env files using setenv to
// set each variable, recording the source file of every variable it sets in
// origins (environment key to file path). A non-nil origins map may be shared
// across calls: a key already recorded there was set by an earlier .env file in
// the same run, so a later file is allowed to override it, while any other key
// present in the process environment is preserved. When setenv is nil,
// variables are set through os.Setenv.
//
// When paths is empty, LoadWithOrigins probes ".env" and ".env.local" in the
// current working directory, silently ignoring missing files. When paths are
// given, each is loaded with the caller-supplied mustExist policy: a missing
// file is ignored when mustExist is false and fails with a [DotenvError]
// otherwise. Malformed or oversized files always fail. Resolution follows the
// same precedence, variable expansion, and 12-factor preservation rules as
// [Load].
func LoadWithOrigins(setenv func(key, value string), origins map[string]string, mustExist bool, paths ...string) error {
	if setenv == nil {
		return loadWithOrigins(os.Setenv, origins, mustExist, paths...)
	}

	return loadWithOrigins(func(key, value string) error {
		setenv(key, value)

		return nil
	}, origins, mustExist, paths...)
}

// Parse parses raw .env file contents into a key-value map.
// Supports comments, export prefixes, unquoted, single-quoted, and double-quoted values with escape sequences.
// Variable references resolve from the process environment first, then from keys defined earlier in the file.
func Parse(data []byte) (map[string]string, error) {
	return parse(data, nil)
}

// syntaxKind identifies how a .env statement is malformed.
type syntaxKind uint8

// syntaxError reports a malformed .env statement. The parser found the problem
// itself, so it has no cause.
type syntaxError struct {
	kind  syntaxKind
	char  rune   // the offending key character (syntaxKeyStart, syntaxKeyCharacter)
	key   string // the key being validated (syntaxKeyStart, syntaxKeyCharacter)
	rest  string // the text after the closing quote (syntaxTrailingText)
	token string // the unsupported expansion text (syntaxUnsupportedExpansion)
	line  int    // the 1-based source line of the problem
}

func (e *syntaxError) Error() string {
	if e.line > 0 {
		return fmt.Sprintf("line %d: %s", e.line, e.problem())
	}

	return e.problem()
}

func (e *syntaxError) problem() string {
	switch e.kind {
	case syntaxMissingEquals:
		return "missing '=' in statement"
	case syntaxEmptyKey:
		return "empty key name"
	case syntaxKeyStart:
		return fmt.Sprintf("invalid character %q at start of key %q", e.char, e.key)
	case syntaxKeyCharacter:
		return fmt.Sprintf("invalid character %q in key %q", e.char, e.key)
	case syntaxTrailingText:
		return "unexpected characters after closing quote: " + e.rest
	case syntaxUnclosedSingleQuote:
		return "unclosed single quote"
	case syntaxUnclosedDoubleQuote:
		return "unclosed double quote"
	case syntaxUnsupportedExpansion:
		return "unsupported expansion " + e.token
	case syntaxUnclosedExpansion:
		return "unclosed expansion"
	case syntaxExpansionTooDeep:
		return "expansion nested too deeply"
	default:
		return "malformed statement"
	}
}

type expander struct {
	input        string
	lookup       func(string) (string, bool)
	doubleQuoted bool
	pos          int
	line         int
	depth        int
}

// expandSegment expands text until the end of input or, inside a ${...}
// word, until the matching unescaped '}' (which it consumes). openingLine
// is the line of the expansion that opened the word, used for an unclosed
// expansion error at the end of input.
func (e *expander) expandSegment(inWord bool, openingLine int) (string, error) {
	var builder strings.Builder

	for e.pos < len(e.input) {
		char := e.input[e.pos]

		if inWord && char == '}' {
			e.pos++

			return builder.String(), nil
		}

		if char == '\n' {
			builder.WriteByte(char)

			e.pos++
			e.line++

			continue
		}

		if char == '\\' {
			e.expandEscape(&builder, inWord)

			continue
		}

		if char == '$' {
			expanded, err := e.expandReference()
			if err != nil {
				return "", err
			}

			builder.WriteString(expanded)

			continue
		}

		builder.WriteByte(char)

		e.pos++
	}

	if inWord {
		return "", &syntaxError{kind: syntaxUnclosedExpansion, line: openingLine}
	}

	return builder.String(), nil
}

func (e *expander) expandEscape(builder *strings.Builder, inWord bool) { //nolint:funlen // one escape dispatch table for both quoting modes reads top-to-bottom
	if e.pos+1 >= len(e.input) {
		builder.WriteByte('\\')

		e.pos++

		return
	}

	next := e.input[e.pos+1]

	if e.doubleQuoted {
		switch next {
		case 'n':
			builder.WriteByte('\n')

			e.pos += 2

			return
		case 'r':
			builder.WriteByte('\r')

			e.pos += 2

			return
		case 't':
			builder.WriteByte('\t')

			e.pos += 2

			return
		case '"':
			builder.WriteByte('"')

			e.pos += 2

			return
		case '\\':
			builder.WriteByte('\\')

			e.pos += 2

			return
		case '$':
			builder.WriteByte('$')

			e.pos += 2

			return
		case '}':
			if inWord {
				builder.WriteByte('}')

				e.pos += 2

				return
			}
		}

		// An unknown escape stays literal.
		builder.WriteByte('\\')
		builder.WriteByte(next)

		if next == '\n' {
			e.line++
		}

		e.pos += 2

		return
	}

	if next == '$' {
		builder.WriteByte('$')

		e.pos += 2

		return
	}

	if next == '}' && inWord {
		builder.WriteByte('}')

		e.pos += 2

		return
	}

	// Any other backslash stays literal. The next byte is processed on its
	// own so a following reference or newline keeps its meaning.
	builder.WriteByte('\\')

	e.pos++
}

// expandReference expands the reference starting at the current '$'. A '$'
// that starts no reference stays literal and only the '$' is consumed.
func (e *expander) expandReference() (string, error) {
	startLine := e.line

	if e.pos+1 >= len(e.input) {
		e.pos++

		return "$", nil
	}

	next := e.input[e.pos+1]

	if next == '{' {
		return e.expandBraced(startLine)
	}

	if !isNameStart(next) {
		e.pos++

		return "$", nil
	}

	e.pos++

	nameStart := e.pos
	for e.pos < len(e.input) && isNameContinue(e.input[e.pos]) {
		e.pos++
	}

	value, _ := e.lookup(e.input[nameStart:e.pos])

	return value, nil
}

func (e *expander) expandBraced(startLine int) (string, error) { //nolint:cyclop,gocyclo // single-pass ${...} parser; branches share expander state
	e.depth++
	if e.depth > maxExpansionDepth {
		return "", &syntaxError{kind: syntaxExpansionTooDeep, line: startLine}
	}

	defer func() { e.depth-- }()

	start := e.pos
	e.pos += 2 // consume "${"

	nameStart := e.pos
	if e.pos < len(e.input) && isNameStart(e.input[e.pos]) {
		e.pos++
		for e.pos < len(e.input) && isNameContinue(e.input[e.pos]) {
			e.pos++
		}
	}

	name := e.input[nameStart:e.pos]

	if e.pos >= len(e.input) {
		return "", &syntaxError{kind: syntaxUnclosedExpansion, line: startLine}
	}

	if name != "" && e.input[e.pos] == '}' {
		e.pos++

		value, _ := e.lookup(name)

		return value, nil
	}

	operator, colon, supported := bracedOperator(e.input, e.pos, name)
	if !supported {
		return "", e.unsupportedExpansion(start, startLine)
	}

	e.pos += len(operator)

	// The word is parsed eagerly even when the branch is not taken, so a
	// nested unsupported or unclosed expansion always fails the file.
	word, err := e.expandSegment(true, startLine)
	if err != nil {
		return "", err
	}

	value, set := e.lookup(name)

	matches := set
	if colon {
		matches = set && value != ""
	}

	switch operator {
	case ":-", "-":
		if matches {
			return value, nil
		}

		return word, nil
	default: // ":+", "+"
		if matches {
			return word, nil
		}

		return "", nil
	}
}

func (e *expander) unsupportedExpansion(start int, startLine int) error {
	token, found := e.scanBracedToken(start)
	if !found {
		return &syntaxError{kind: syntaxUnclosedExpansion, line: startLine}
	}

	if newline := strings.IndexByte(token, '\n'); newline >= 0 {
		token = token[:newline] + "..."
	}

	return &syntaxError{
		kind:  syntaxUnsupportedExpansion,
		token: token,
		line:  startLine,
	}
}

// scanBracedToken returns the text from the '$' at start to its matching
// '}', counting nested ${...} expansions and skipping escaped braces.
func (e *expander) scanBracedToken(start int) (string, bool) {
	depth := 1
	index := start + 2

	for index < len(e.input) {
		char := e.input[index]

		if char == '\\' && index+1 < len(e.input) && (e.doubleQuoted || e.input[index+1] == '}' || e.input[index+1] == '$') {
			index += 2

			continue
		}

		if char == '$' && index+1 < len(e.input) && e.input[index+1] == '{' {
			depth++
			index += 2

			continue
		}

		if char == '}' {
			depth--
			index++

			if depth == 0 {
				return e.input[start:index], true
			}

			continue
		}

		index++
	}

	return "", false
}

func parse(data []byte, loadedKeys map[string]string) (map[string]string, error) { //nolint:cyclop,gocognit,gocyclo // linear line parser; nesting mirrors the .env grammar
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))

	reader := bufio.NewReader(bytes.NewReader(data))
	result := make(map[string]string)

	lineNum := 0

	for {
		line, err := reader.ReadString('\n')
		if err != nil && line == "" {
			if errors.Is(err, io.EOF) {
				break
			}

			return nil, err
		}

		lineNum++
		trimmed := strings.TrimSpace(line)

		// Skip empty lines and full comment lines
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			if errors.Is(err, io.EOF) {
				break
			}

			continue
		}

		lookup := func(key string) (string, bool) {
			localValue, locallyDefined := result[key]

			if _, overriddenEarlier := loadedKeys[key]; overriddenEarlier && locallyDefined {
				return localValue, true
			}

			if hostValue, hostDefined := os.LookupEnv(key); hostDefined {
				return hostValue, true
			}

			if locallyDefined {
				return localValue, true
			}

			return "", false
		}

		key, value, parseErr := parseLine(trimmed, reader, &lineNum, lookup)
		if parseErr != nil {
			se := &syntaxError{}
			if errors.As(parseErr, &se) && se.line == 0 {
				se.line = lineNum
			}

			return nil, parseErr
		}

		if key != "" {
			result[key] = value
		}

		if errors.Is(err, io.EOF) {
			break
		}
	}

	return result, nil
}

func loadWithOrigins(set func(key, value string) error, origins map[string]string, mustExist bool, paths ...string) error {
	if origins == nil {
		origins = make(map[string]string)
	}

	if len(paths) == 0 {
		return loadDefaultHierarchy(set, origins)
	}

	for _, path := range paths {
		if err := loadSingleFile(set, path, mustExist, origins); err != nil {
			return err
		}
	}

	return nil
}

func loadDefaultHierarchy(set func(key, value string) error, origins map[string]string) error {
	candidateFiles := []string{".env", ".env.local"}

	for _, filename := range candidateFiles {
		if err := loadSingleFile(set, filename, false, origins); err != nil {
			return err
		}
	}

	return nil
}

func loadSingleFile(set func(key, value string) error, path string, mustExist bool, origins map[string]string) error {
	data, err := filex.ReadLimited(pathx.Expand(path), maxDotenvFileSize)
	if err != nil {
		if !mustExist && errors.Is(err, os.ErrNotExist) {
			return nil
		}

		if errors.Is(err, filex.ErrFileSizeLimitExceeded) {
			return &DotenvError{
				Path:  path,
				Msg:   fmt.Sprintf("cannot read .env file %q: %v", path, err),
				Cause: err,
			}
		}

		described := filex.DescribePathError(".env file", path, err)

		return &DotenvError{
			Path:  path,
			Msg:   described.Error(),
			Cause: described,
		}
	}

	envMap, err := parse(data, origins)
	if err != nil {
		se := &syntaxError{}
		if errors.As(err, &se) {
			return &DotenvError{
				Path:  path,
				Line:  se.line,
				Msg:   se.problem(),
				Cause: nil,
			}
		}

		return &DotenvError{
			Path: path,
			Msg:  fmt.Sprintf(".env file %q: %v", path, err),
		}
	}

	for key, value := range envMap {
		if _, exists := os.LookupEnv(key); exists {
			if _, loadedByFile := origins[key]; !loadedByFile {
				continue
			}
		}

		if err := set(key, value); err != nil {
			return &DotenvError{
				Path:  path,
				Msg:   fmt.Sprintf("cannot set environment variable %q: %v", key, err),
				Cause: err,

				namesOrigin: true,
			}
		}

		origins[key] = path
	}

	return nil
}

// parseLine parses one KEY=VALUE statement, expanding variable references
// in unquoted and double-quoted values. Single-quoted values stay literal.
func parseLine(line string, reader *bufio.Reader, lineNum *int, lookup func(string) (string, bool)) (string, string, error) { //nolint:cyclop,gocyclo // one branch per grammar production in a single-line parser
	startLine := *lineNum

	// Strip the optional "export" prefix only when whitespace follows it.
	if strings.HasPrefix(line, "export") && len(line) > len("export") && (line[len("export")] == ' ' || line[len("export")] == '\t') {
		line = strings.TrimSpace(line[len("export"):])
	}

	keyPart, rawValPart, ok := strings.Cut(line, "=")
	if !ok {
		return "", "", &syntaxError{kind: syntaxMissingEquals}
	}

	key := strings.TrimSpace(keyPart)
	if key == "" {
		return "", "", &syntaxError{kind: syntaxEmptyKey}
	}

	// Validate key contains valid identifier characters.
	for index, r := range key {
		if index == 0 && !isKeyStart(r) {
			return "", "", &syntaxError{
				kind: syntaxKeyStart,
				char: r,
				key:  key,
			}
		}

		if !isKeyStart(r) && (r < '0' || r > '9') && r != '.' {
			return "", "", &syntaxError{
				kind: syntaxKeyCharacter,
				char: r,
				key:  key,
			}
		}
	}

	// The first non-whitespace byte of the value decides its kind. A '#'
	// after whitespace starts a comment, so the value is empty.
	valueStart := 0
	for valueStart < len(rawValPart) && (rawValPart[valueStart] == ' ' || rawValPart[valueStart] == '\t') {
		valueStart++
	}

	if valueStart < len(rawValPart) && rawValPart[valueStart] == '#' && valueStart > 0 {
		return key, "", nil
	}

	rawValue := ""
	if valueStart < len(rawValPart) {
		rawValue = rawValPart[valueStart:]
	}

	value, err := parseValue(rawValue, reader, lineNum, lookup, startLine)
	if err != nil {
		return "", "", err
	}

	return key, value, nil
}

func isKeyStart(r rune) bool {
	return r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')
}

func isNameStart(char byte) bool {
	return char == '_' || (char >= 'A' && char <= 'Z') || (char >= 'a' && char <= 'z')
}

func isNameContinue(char byte) bool {
	return isNameStart(char) || (char >= '0' && char <= '9')
}

func parseValue(rawValue string, reader *bufio.Reader, lineNum *int, lookup func(string) (string, bool), startLine int) (string, error) {
	if rawValue == "" {
		return "", nil
	}

	firstChar := rawValue[0]

	if firstChar == '\'' {
		return parseSingleQuoted(rawValue, reader, lineNum)
	}

	if firstChar == '"' {
		raw, err := parseDoubleQuoted(rawValue, reader, lineNum)
		if err != nil {
			return "", err
		}

		return expandValue(raw, lookup, true, startLine)
	}

	// Unquoted value: strip trailing inline comments, then expand.
	return expandValue(parseUnquoted(rawValue), lookup, false, startLine)
}

func parseSingleQuoted(rawValue string, reader *bufio.Reader, lineNum *int) (string, error) {
	var builder strings.Builder

	cur := rawValue[1:]

	for {
		closeIdx := strings.IndexByte(cur, '\'')
		if closeIdx >= 0 {
			builder.WriteString(cur[:closeIdx])

			// Rest after closing quote must be comment or whitespace
			rest := strings.TrimSpace(cur[closeIdx+1:])
			if rest != "" && !strings.HasPrefix(rest, "#") {
				return "", &syntaxError{kind: syntaxTrailingText, rest: rest}
			}

			return builder.String(), nil
		}

		builderx.WriteStrings(&builder, strings.TrimRight(cur, "\r\n"), "\n")

		nextLine, err := reader.ReadString('\n')
		if !readContinuation(nextLine, err) {
			return "", &syntaxError{kind: syntaxUnclosedSingleQuote}
		}

		(*lineNum)++
		cur = nextLine
	}
}

// parseDoubleQuoted scans a double-quoted value for its matching unescaped
// closing quote and returns the raw inner text, still escaped. Continuation
// lines are joined with a real newline. Escape decoding and variable
// expansion happen afterwards in expandValue.
func parseDoubleQuoted(rawValue string, reader *bufio.Reader, lineNum *int) (string, error) {
	var builder strings.Builder

	cur := rawValue[1:] // skip leading double quote

	for {
		cleanCur := strings.TrimRight(cur, "\r\n")

		escaped := false
		closeIdx := -1

		for index := range len(cleanCur) {
			char := cleanCur[index]

			if escaped {
				escaped = false

				continue
			}

			if char == '\\' {
				escaped = true

				continue
			}

			if char == '"' {
				closeIdx = index

				break
			}
		}

		if closeIdx >= 0 {
			builder.WriteString(cleanCur[:closeIdx])

			rest := strings.TrimSpace(cleanCur[closeIdx+1:])
			if rest != "" && !strings.HasPrefix(rest, "#") {
				return "", &syntaxError{kind: syntaxTrailingText, rest: rest}
			}

			return builder.String(), nil
		}

		builder.WriteString(cleanCur)
		builder.WriteByte('\n')

		nextLine, err := reader.ReadString('\n')
		if !readContinuation(nextLine, err) {
			return "", &syntaxError{kind: syntaxUnclosedDoubleQuote}
		}

		(*lineNum)++
		cur = nextLine
	}
}

// readContinuation reports whether a read of a quoted value's next line
// returned a line to process: a full line, or the file's last line when it has
// no trailing newline. Any other read ends the value unclosed.
func readContinuation(line string, err error) bool {
	return err == nil || (errors.Is(err, io.EOF) && line != "")
}

func parseUnquoted(rawValue string) string {
	// Strip trailing inline comments (separated by space or tab before #)
	for index := range rawValue {
		if rawValue[index] == '#' && index > 0 && (rawValue[index-1] == ' ' || rawValue[index-1] == '\t') {
			rawValue = rawValue[:index]

			break
		}
	}

	return strings.TrimSpace(rawValue)
}

// expandValue expands variable references in value. lookup reports a
// variable's value and whether it is set at all, so set-empty differs from
// unset. In doubleQuoted mode the double-quote escapes are decoded in the
// same pass. In unquoted values only \$ (and \} inside a ${...} word)
// consumes the backslash.
func expandValue(value string, lookup func(string) (string, bool), doubleQuoted bool, startLine int) (string, error) {
	expander := &expander{
		input:        value,
		lookup:       lookup,
		doubleQuoted: doubleQuoted,
		line:         startLine,
	}

	return expander.expandSegment(false, startLine)
}

func bracedOperator(input string, pos int, name string) (string, bool, bool) {
	if name == "" {
		return "", false, false
	}

	rest := input[pos:]

	switch {
	case strings.HasPrefix(rest, ":-"):
		return ":-", true, true
	case strings.HasPrefix(rest, ":+"):
		return ":+", true, true
	case strings.HasPrefix(rest, "-"):
		return "-", false, true
	case strings.HasPrefix(rest, "+"):
		return "+", false, true
	default:
		return "", false, false
	}
}
