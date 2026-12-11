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
	"unicode"

	"github.com/conga-sh/conga/internal/builderx"
	"github.com/conga-sh/conga/internal/filex"
	"github.com/conga-sh/conga/internal/pathx"
)

const maxDotenvFileSize = 16 * 1024 * 1024

const (
	syntaxMissingEquals       syntaxKind = iota // no '=' in the statement
	syntaxEmptyKey                              // the key is blank
	syntaxKeyStart                              // the key starts with a character that cannot start one
	syntaxKeyCharacter                          // the key holds a character it cannot hold
	syntaxTrailingText                          // text follows a closing quote
	syntaxUnclosedSingleQuote                   // a single-quoted value never closes
	syntaxUnclosedDoubleQuote                   // a double-quoted value never closes
)

// DotenvError represents an error reading or parsing a .env file.
type DotenvError struct {
	Path  string
	Msg   string
	Cause error

	// namesOrigin reports that the error prints a "from:" line naming Path.
	// Only the failure to set an environment variable does: the read and
	// parse failures name the file in their message.
	namesOrigin bool
}

func (e *DotenvError) Error() string {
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
	kind syntaxKind
	char rune   // the offending key character (syntaxKeyStart, syntaxKeyCharacter)
	rest string // the text after the closing quote (syntaxTrailingText)
}

func (e *syntaxError) Error() string {
	switch e.kind {
	case syntaxMissingEquals:
		return "missing '=' in statement"
	case syntaxEmptyKey:
		return "empty key name"
	case syntaxKeyStart:
		return fmt.Sprintf("invalid character %q at start of key", e.char)
	case syntaxKeyCharacter:
		return fmt.Sprintf("invalid character %q in key", e.char)
	case syntaxTrailingText:
		return "unexpected characters after closing quote: " + e.rest
	case syntaxUnclosedSingleQuote:
		return "unclosed single quote"
	case syntaxUnclosedDoubleQuote:
		return "unclosed double quote"
	default:
		return "malformed statement"
	}
}

func parse(data []byte, loadedKeys map[string]string) (map[string]string, error) {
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

		expand := func(value string) string {
			return expandValue(value, result, loadedKeys)
		}

		key, value, expanded, parseErr := parseLine(trimmed, reader, &lineNum, expand)
		if parseErr != nil {
			return nil, fmt.Errorf("line %d: %w", lineNum, parseErr)
		}

		if key != "" {
			if expanded {
				result[key] = value
			} else {
				// Expand variables: ${VAR} or $VAR
				result[key] = expand(value)
			}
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
		return &DotenvError{
			Path: path,
			Msg:  fmt.Sprintf("cannot parse .env file %q: %v", path, err),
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

// parseLine parses one KEY=VALUE statement. It reports whether the value is
// final: single-quoted values never expand, and double-quoted values expand
// while they are parsed, so only unquoted values are left for the caller.
func parseLine(line string, reader *bufio.Reader, lineNum *int, expand func(string) string) (string, string, bool, error) {
	// Strip optional "export " prefix
	if after, ok := strings.CutPrefix(line, "export "); ok {
		line = strings.TrimSpace(after)
	}

	keyPart, rawValPart, ok := strings.Cut(line, "=")
	if !ok {
		return "", "", false, &syntaxError{kind: syntaxMissingEquals}
	}

	key := strings.TrimSpace(keyPart)
	if key == "" {
		return "", "", false, &syntaxError{kind: syntaxEmptyKey}
	}

	// Validate key contains valid identifier characters
	for index, r := range key {
		if index == 0 && !unicode.IsLetter(r) && r != '_' {
			return "", "", false, &syntaxError{kind: syntaxKeyStart, char: r}
		}

		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '.' {
			return "", "", false, &syntaxError{kind: syntaxKeyCharacter, char: r}
		}
	}

	rawValue := strings.TrimSpace(rawValPart)

	// Parse value depending on quoting
	value, final, err := parseValue(rawValue, reader, lineNum, expand)
	if err != nil {
		return "", "", false, err
	}

	return key, value, final, nil
}

func parseValue(rawValue string, reader *bufio.Reader, lineNum *int, expand func(string) string) (string, bool, error) {
	if rawValue == "" {
		return "", false, nil
	}

	firstChar := rawValue[0]

	if firstChar == '\'' {
		value, err := parseSingleQuoted(rawValue, reader, lineNum)

		return value, true, err
	}

	if firstChar == '"' {
		value, err := parseDoubleQuoted(rawValue, reader, lineNum, expand)

		return value, true, err
	}

	// Unquoted value: strip trailing inline comments
	return parseUnquoted(rawValue), false, nil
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

// parseDoubleQuoted parses a double-quoted value and expands its variable
// references. Text is collected in pending and expanded when the value closes
// or an escaped "$" is reached; the escaped "$" itself is written literally,
// so it never starts a reference.
func parseDoubleQuoted(rawValue string, reader *bufio.Reader, lineNum *int, expand func(string) string) (string, error) {
	var builder, pending strings.Builder

	cur := rawValue[1:] // skip leading double quote

	for {
		cleanCur := strings.TrimRight(cur, "\r\n")

		closed, err := processDoubleQuotedLine(cleanCur, &builder, &pending, expand)
		if err != nil {
			return "", err
		}

		if closed {
			builder.WriteString(expand(pending.String()))

			return builder.String(), nil
		}

		pending.WriteByte('\n')

		nextLine, err := reader.ReadString('\n')
		if !readContinuation(nextLine, err) {
			return "", &syntaxError{kind: syntaxUnclosedDoubleQuote}
		}

		(*lineNum)++
		cur = nextLine
	}
}

func processDoubleQuotedLine(cleanCur string, builder *strings.Builder, pending *strings.Builder, expand func(string) string) (bool, error) {
	escaped := false

	for index := range len(cleanCur) {
		char := cleanCur[index]

		if escaped {
			if char == '$' {
				builder.WriteString(expand(pending.String()))
				pending.Reset()
				builder.WriteByte('$')
			} else {
				writeEscapedChar(char, pending)
			}

			escaped = false

			continue
		}

		if char == '\\' {
			escaped = true

			continue
		}

		if char == '"' {
			rest := strings.TrimSpace(cleanCur[index+1:])
			if rest != "" && !strings.HasPrefix(rest, "#") {
				return false, &syntaxError{kind: syntaxTrailingText, rest: rest}
			}

			return true, nil
		}

		pending.WriteByte(char)
	}

	return false, nil
}

// readContinuation reports whether a read of a quoted value's next line
// returned a line to process: a full line, or the file's last line when it has
// no trailing newline. Any other read ends the value unclosed.
func readContinuation(line string, err error) bool {
	return err == nil || (errors.Is(err, io.EOF) && line != "")
}

func writeEscapedChar(char byte, builder *strings.Builder) {
	switch char {
	case 'n':
		builder.WriteByte('\n')
	case 'r':
		builder.WriteByte('\r')
	case 't':
		builder.WriteByte('\t')
	case '"':
		builder.WriteByte('"')
	case '\\':
		builder.WriteByte('\\')
	default:
		builder.WriteByte('\\')
		builder.WriteByte(char)
	}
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

func expandValue(value string, localMap map[string]string, loadedKeys map[string]string) string {
	return os.Expand(value, func(key string) string {
		localValue, locallyDefined := localMap[key]
		if _, overriddenEarlier := loadedKeys[key]; overriddenEarlier && locallyDefined {
			return localValue
		}

		if hostValue, hostDefined := os.LookupEnv(key); hostDefined {
			return hostValue
		}

		return localValue
	})
}
