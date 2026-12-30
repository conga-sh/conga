package dotenv_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/dotenv"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/filex"
)

var (
	// Environment file payloads: parser rules and loader inputs under test.
	//go:embed testdata/basic.env
	fixtureBasic []byte

	//go:embed testdata/comments.env
	fixtureComments []byte

	//go:embed testdata/crlf.env
	fixtureCRLF []byte

	//go:embed testdata/escapes.env
	fixtureEscapes []byte

	//go:embed testdata/expansion.env
	fixtureExpansion []byte

	//go:embed testdata/garbage_after_quote.env
	fixtureGarbageAfterQuote []byte

	//go:embed testdata/hierarchy_base.env
	fixtureHierarchyBase []byte

	//go:embed testdata/hierarchy_local.env
	fixtureHierarchyLocal []byte

	//go:embed testdata/host_outranks_local.env
	fixtureHostOutranksLocal []byte

	//go:embed testdata/host_precedence.env
	fixtureHostPrecedence []byte

	//go:embed testdata/load_non_destructive.env
	fixtureLoadNonDestructive []byte

	//go:embed testdata/multi_file_chain_first.env
	fixtureMultiFileChainFirst []byte

	//go:embed testdata/multi_file_chain_second.env
	fixtureMultiFileChainSecond []byte

	//go:embed testdata/multi_file_chain_third.env
	fixtureMultiFileChainThird []byte

	//go:embed testdata/multi_file_expand_base.env
	fixtureMultiFileExpandBase []byte

	//go:embed testdata/multi_file_expand_derived.env
	fixtureMultiFileExpandDerived []byte

	//go:embed testdata/multi_file_first.env
	fixtureMultiFileFirst []byte

	//go:embed testdata/multi_file_second.env
	fixtureMultiFileSecond []byte

	// Multi-line quoted values, closed on the last line with and without a
	// trailing newline.
	//go:embed testdata/multiline.env
	fixtureMultiline []byte
	//go:embed testdata/multiline_no_trailing_newline_double.env
	fixtureMultilineNoTrailingNewlineDouble []byte
	//go:embed testdata/multiline_no_trailing_newline_single.env
	fixtureMultilineNoTrailingNewlineSingle []byte

	// Multi-line quoted values with spaces or tabs before a line break, with
	// LF and CRLF line endings.
	//go:embed testdata/multiline_trailing_space.env
	fixtureMultilineTrailingSpace []byte
	//go:embed testdata/multiline_trailing_space_crlf.env
	fixtureMultilineTrailingSpaceCRLF []byte

	//go:embed testdata/operator_local_override.env
	fixtureOperatorLocalOverride []byte

	// Quoted values that never close, with and without a trailing newline.
	//go:embed testdata/unclosed_double.env
	fixtureUnclosedDouble []byte
	//go:embed testdata/unclosed_double_no_trailing_newline.env
	fixtureUnclosedDoubleNoTrailingNewline []byte
	//go:embed testdata/unclosed_single.env
	fixtureUnclosedSingle []byte
	//go:embed testdata/unclosed_single_no_trailing_newline.env
	fixtureUnclosedSingleNoTrailingNewline []byte

	//go:embed testdata/unicode.env
	fixtureUnicode []byte
)

func TestDotenv_ParseBasic(t *testing.T) {
	t.Parallel()

	result, err := dotenv.Parse(fixtureBasic)

	assert.NoError(t, err)
	assert.Equal(t, "bar", result["FOO"])
	assert.Equal(t, "qux", result["BAZ"])
	assert.Equal(t, "literal $VAR", result["SINGLE"])
	assert.Equal(t, "", result["EMPTY"])
	assert.Equal(t, "exported_val", result["EXPORT_KEY"])
	assert.Equal(t, "true", result["EXPORTED"])
}

func TestDotenv_ParseEscapeSequences(t *testing.T) {
	t.Parallel()

	t.Run("fixture escapes", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse(fixtureEscapes)

		assert.NoError(t, err)
		assert.Equal(t, "line1\nline2", result["NEWLINE"])
		assert.Equal(t, "col1\tcol2", result["TAB"])
		assert.Equal(t, "hello \"world\"", result["QUOTE"])
		assert.Equal(t, "path\\to\\dir", result["SLASH"])
		assert.Equal(t, "cost $CONGA_TEST_ESCAPE_NAME", result["DOLLAR"])
		assert.Equal(t, "${CONGA_TEST_ESCAPE_NAME}", result["DOLLAR_BRACE"])
		assert.Equal(t, "price 5$", result["DOLLAR_END"])
		assert.Equal(t, "$CONGA_TEST_ESCAPE_NAME is world", result["DOLLAR_MIXED"])
		assert.Equal(t, "cost \\world", result["BACKSLASH_DOLLAR"])
	})

	t.Run("unknown escape before non-ASCII", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse([]byte("FOO=\"\\é\""))

		assert.NoError(t, err)
		assert.Equal(t, "\\é", result["FOO"])
	})
}

func TestDotenv_VariableExpansion(t *testing.T) {
	t.Parallel()

	result, err := dotenv.Parse(fixtureExpansion)

	assert.NoError(t, err)
	assert.Equal(t, "localhost", result["CONGA_TEST_EXPANSION_HOST"])
	assert.Equal(t, "8080", result["CONGA_TEST_EXPANSION_PORT"])
	assert.Equal(t, "http://localhost:8080/api", result["CONGA_TEST_EXPANSION_BASE_URL"])
	assert.Equal(t, "Hello localhost", result["CONGA_TEST_EXPANSION_GREETING"])
}

func TestDotenv_VariableExpansion_HostValueOutranksFile(t *testing.T) {
	t.Setenv("CONGA_TEST_EXPANSION_HOST", "from_host")

	result, err := dotenv.Parse(fixtureHostPrecedence)

	assert.NoError(t, err)
	assert.Equal(t, "from_file", result["CONGA_TEST_EXPANSION_HOST"])
	assert.Equal(t, "http://from_host:8080", result["CONGA_TEST_EXPANSION_URL"])
}

func TestDotenv_InlineComments(t *testing.T) {
	t.Parallel()

	result, err := dotenv.Parse(fixtureComments)

	assert.NoError(t, err)
	assert.Equal(t, "value", result["UNQUOTED"])
	assert.Equal(t, "value # not a comment", result["DOUBLE"])
	assert.Equal(t, "value # also not a comment", result["SINGLE"])
}

func TestDotenv_MultiLineDoubleQuoted(t *testing.T) {
	t.Parallel()

	result, err := dotenv.Parse(fixtureMultiline)

	assert.NoError(t, err)
	assert.Equal(t, "-----BEGIN CERTIFICATE-----\nMIIB...\n-----END CERTIFICATE-----", result["CERT"])
}

func TestDotenv_MultilineClosesOnLastLineWithoutNewline(t *testing.T) {
	t.Parallel()

	t.Run("double quote", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse(fixtureMultilineNoTrailingNewlineDouble)

		assert.NoError(t, err)
		assert.Equal(t, "-----BEGIN CERTIFICATE-----\nMIIB...\n-----END CERTIFICATE-----", result["CERT"])
	})

	t.Run("single quote", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse(fixtureMultilineNoTrailingNewlineSingle)

		assert.NoError(t, err)
		assert.Equal(t, "-----BEGIN CERTIFICATE-----\nMIIB...\n-----END CERTIFICATE-----", result["CERT"])
	})
}

func TestDotenv_MultilineKeepsSpaceBeforeLineBreak(t *testing.T) {
	t.Parallel()

	t.Run("LF", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse(fixtureMultilineTrailingSpace)

		assert.NoError(t, err)
		assert.Equal(t, "one  \ntwo", result["DOUBLE_SPACES"])
		assert.Equal(t, "one\t\ntwo", result["DOUBLE_TAB"])
		assert.Equal(t, "one  \ntwo", result["SINGLE_SPACES"])
		assert.Equal(t, "one\t\ntwo", result["SINGLE_TAB"])
		assert.Equal(t, "one  \ntwo", result["EXPORT_DOUBLE_SPACES"])
		assert.Equal(t, "one\t\ntwo", result["EXPORT_DOUBLE_TAB"])
		assert.Equal(t, "one  \ntwo", result["EXPORT_SINGLE_SPACES"])
		assert.Equal(t, "one\t\ntwo", result["EXPORT_SINGLE_TAB"])
		assert.Equal(t, "one\ntwo  \nthree", result["DOUBLE_MIDDLE_LINE"])
		assert.Equal(t, "one\ntwo  \nthree", result["SINGLE_MIDDLE_LINE"])
	})

	t.Run("CRLF", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse(fixtureMultilineTrailingSpaceCRLF)

		assert.NoError(t, err)
		assert.Equal(t, "one  \ntwo", result["DOUBLE"])
		assert.Equal(t, "one  \ntwo", result["SINGLE"])
	})
}

func TestDotenv_SyntaxErrors(t *testing.T) {
	t.Parallel()

	t.Run("missing equals", func(t *testing.T) {
		t.Parallel()

		raw := "INVALID_LINE_WITHOUT_EQUALS"

		_, err := dotenv.Parse([]byte(raw))

		assert.Error(t, err)
		assert.Equal(t, "line 1: missing '=' in statement", err.Error())
	})

	t.Run("invalid start character in key", func(t *testing.T) {
		t.Parallel()

		raw := "123INVALID=value"

		_, err := dotenv.Parse([]byte(raw))

		assert.Error(t, err)
		assert.Equal(t, "line 1: invalid character '1' at start of key \"123INVALID\"", err.Error())
	})

	t.Run("unclosed double quote", func(t *testing.T) {
		t.Parallel()

		raw := `UNCLOSED="some value without closing quote`

		_, err := dotenv.Parse([]byte(raw))

		assert.Error(t, err)
		assert.Equal(t, "line 1: unclosed double quote", err.Error())
	})

	t.Run("unclosed single quote", func(t *testing.T) {
		t.Parallel()

		raw := `UNCLOSED='some value without closing quote`

		_, err := dotenv.Parse([]byte(raw))

		assert.Error(t, err)
		assert.Equal(t, "line 1: unclosed single quote", err.Error())
	})
}

func TestDotenvError_Contract(t *testing.T) {
	t.Parallel()

	t.Run("Msg takes precedence", func(t *testing.T) {
		t.Parallel()

		err := &dotenv.DotenvError{Path: "a.env", Msg: "custom message", Cause: errors.New("cause")}

		assert.Equal(t, "custom message", err.Error())
	})

	t.Run("Line renders the parse error with the file and line", func(t *testing.T) {
		t.Parallel()

		err := &dotenv.DotenvError{Path: "a.env", Line: 17, Msg: `invalid character '-' in key "DASH-KEY"`}

		assert.Equal(t, `.env file "a.env", line 17: invalid character '-' in key "DASH-KEY"`, err.Error())
		assert.Equal(t, 17, err.Line)
		assertx.NoErrorCause(t, err)
	})

	t.Run("Path and Cause fallback format", func(t *testing.T) {
		t.Parallel()

		cause := errors.New("bad line")
		err := &dotenv.DotenvError{Path: "a.env", Cause: cause}

		assert.Equal(t, `dotenv file "a.env": bad line`, err.Error())
		assert.IsError(t, err, cause)
		assertx.ErrorCause(t, err, cause)
	})

	t.Run("backslash path and cause fallback format", func(t *testing.T) {
		t.Parallel()

		cause := errors.New("bad line")
		err := &dotenv.DotenvError{Path: `C:\Users\me\a.env`, Cause: cause}

		assert.Equal(t, `dotenv file "C:\Users\me\a.env": bad line`, err.Error())
		assert.IsError(t, err, cause)
		assertx.ErrorCause(t, err, cause)
	})

	t.Run("bare error fallback has no cause", func(t *testing.T) {
		t.Parallel()

		err := &dotenv.DotenvError{}

		assert.Equal(t, "dotenv error", err.Error())
		assertx.NoErrorCause(t, err)
	})
}

func TestDotenv_LoadNonDestructive(t *testing.T) {
	t.Setenv("CONGA_TEST_EXISTING_OS_KEY", "os_original_value")

	envPath := filepath.Join(t.TempDir(), ".env")
	err := os.WriteFile(envPath, fixtureLoadNonDestructive, 0o600)
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, nil, true, envPath)

	assert.NoError(t, err)
	assert.Equal(t, "os_original_value", os.Getenv("CONGA_TEST_EXISTING_OS_KEY"))
	assert.Equal(t, "from_dotenv_new", os.Getenv("CONGA_TEST_NEW_KEY"))
}

func TestDotenv_TildeHomeExpansion(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)

	envPath := filepath.Join(tmpDir, ".env")
	err := os.WriteFile(envPath, []byte("CONGA_TEST_TILDE_EXPANSION=success\n"), 0o600)
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, nil, true, "~/.env")

	assert.NoError(t, err)
	assert.Equal(t, "success", os.Getenv("CONGA_TEST_TILDE_EXPANSION"))
}

func TestDotenv_LoadExplicitMissingFile(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "nonexistent.env")

	err := dotenv.LoadWithOrigins(nil, nil, true, missing)

	assert.Error(t, err)
	assert.Equal(t, `.env file "`+missing+`" does not exist`, err.Error())
	assert.IsError(t, err, os.ErrNotExist)
}

func TestDotenv_LoadWithOrigins_SharedMapOverridesEarlierFile(t *testing.T) {
	t.Setenv("CONGA_TEST_ORIGINS_HOST", "host_value")

	tmpDir := t.TempDir()
	first := filepath.Join(tmpDir, "first.env")
	second := filepath.Join(tmpDir, "second.env")

	err := os.WriteFile(first, []byte("CONGA_TEST_ORIGINS_KEY=from_first\nCONGA_TEST_ORIGINS_HOST=from_first\n"), 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(second, []byte("CONGA_TEST_ORIGINS_KEY=from_second\n"), 0o600)
	assert.NoError(t, err)

	origins := make(map[string]string)

	err = dotenv.LoadWithOrigins(t.Setenv, origins, true, first)
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, origins, true, second)
	assert.NoError(t, err)

	assert.Equal(t, "from_second", os.Getenv("CONGA_TEST_ORIGINS_KEY"))
	assert.Equal(t, "host_value", os.Getenv("CONGA_TEST_ORIGINS_HOST"))
	assert.Equal(t, second, origins["CONGA_TEST_ORIGINS_KEY"])
	assert.Equal(t, "", origins["CONGA_TEST_ORIGINS_HOST"])
}

//nolint:paralleltest // dotenv.LoadWithOrigins(t.Setenv, ...) mutates the process-global environment
func TestDotenv_LoadWithOrigins_MissingToleratedMalformedFails(t *testing.T) {
	tmpDir := t.TempDir()
	err := dotenv.LoadWithOrigins(t.Setenv, make(map[string]string), false, filepath.Join(tmpDir, "missing.env"))
	assert.NoError(t, err)

	malformed := filepath.Join(tmpDir, "malformed.env")
	err = os.WriteFile(malformed, []byte("NOT_A_VALID_LINE\n"), 0o600)
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, make(map[string]string), false, malformed)
	assert.Error(t, err)
	assert.Equal(t, `.env file "`+malformed+`", line 1: missing '=' in statement`, err.Error())
}

//nolint:paralleltest // dotenv.LoadWithOrigins(t.Setenv, ...) mutates the process-global environment
func TestDotenv_LoadWithOrigins_OversizedFailsWhenMustExistFalse(t *testing.T) {
	largeFile := filepath.Join(t.TempDir(), "large.env")

	file, err := os.Create(largeFile)
	assert.NoError(t, err)
	err = file.Truncate(16*1024*1024 + 1)
	assert.NoError(t, err)
	err = file.Close()
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, make(map[string]string), false, largeFile)

	assert.Error(t, err)
	assert.IsError(t, err, filex.ErrFileSizeLimitExceeded)
}

func TestDotenv_LoadMultipleFiles_LastFileWins(t *testing.T) {
	t.Setenv("CONGA_TEST_MULTI_EXISTING", "original")

	tmpDir := t.TempDir()
	env1 := filepath.Join(tmpDir, "file1.env")
	env2 := filepath.Join(tmpDir, "file2.env")

	err := os.WriteFile(env1, fixtureMultiFileFirst, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(env2, fixtureMultiFileSecond, 0o600)
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, nil, true, env1, env2)

	assert.NoError(t, err)
	assert.Equal(t, "original", os.Getenv("CONGA_TEST_MULTI_EXISTING"))
	assert.Equal(t, "from_file2", os.Getenv("CONGA_TEST_MULTI_KEY1"))
	assert.Equal(t, "val2", os.Getenv("CONGA_TEST_MULTI_KEY2"))
}

//nolint:paralleltest // dotenv.LoadWithOrigins(t.Setenv, ...) mutates the process-global environment
func TestDotenv_LoadMultipleFiles_EmptyValueOverrides(t *testing.T) {
	tmpDir := t.TempDir()
	env1 := filepath.Join(tmpDir, "file1.env")
	env2 := filepath.Join(tmpDir, "file2.env")

	err := os.WriteFile(env1, []byte("CONGA_TEST_MULTI_EMPTY=from_file1\n"), 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(env2, []byte("CONGA_TEST_MULTI_EMPTY=\n"), 0o600)
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, nil, true, env1, env2)

	assert.NoError(t, err)

	value, exists := os.LookupEnv("CONGA_TEST_MULTI_EMPTY")

	assert.True(t, exists)
	assert.Equal(t, "", value)
}

//nolint:paralleltest // dotenv.LoadWithOrigins(t.Setenv, ...) mutates the process-global environment
func TestDotenv_LoadMultipleFiles_LastFileWinsAcrossThreeFiles(t *testing.T) {
	tmpDir := t.TempDir()
	env1 := filepath.Join(tmpDir, "file1.env")
	env2 := filepath.Join(tmpDir, "file2.env")
	env3 := filepath.Join(tmpDir, "file3.env")

	err := os.WriteFile(env1, fixtureMultiFileChainFirst, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(env2, fixtureMultiFileChainSecond, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(env3, fixtureMultiFileChainThird, 0o600)
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, nil, true, env1, env2, env3)

	assert.NoError(t, err)
	assert.Equal(t, "from_file2", os.Getenv("CONGA_TEST_MULTI3_KEY1"))
	assert.Equal(t, "from_file3", os.Getenv("CONGA_TEST_MULTI3_KEY2"))
	assert.Equal(t, "from_file3", os.Getenv("CONGA_TEST_MULTI3_KEY3"))
}

//nolint:paralleltest // dotenv.LoadWithOrigins(t.Setenv, ...) mutates the process-global environment
func TestDotenv_LoadMultipleFiles_ExpandsFromEarlierFile(t *testing.T) {
	tmpDir := t.TempDir()
	base := filepath.Join(tmpDir, "base.env")
	derived := filepath.Join(tmpDir, "derived.env")

	err := os.WriteFile(base, fixtureMultiFileExpandBase, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(derived, fixtureMultiFileExpandDerived, 0o600)
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, nil, true, base, derived)

	assert.NoError(t, err)
	assert.Equal(t, "from_base", os.Getenv("CONGA_TEST_EXPAND_FROM_BASE"))
	assert.Equal(t, "from_base/path", os.Getenv("CONGA_TEST_EXPAND_FROM_BASE_URL"))
}

//nolint:paralleltest // dotenv.LoadWithOrigins(t.Setenv, ...) mutates the process-global environment
func TestDotenv_LoadMultipleFiles_OverrideExpandsFromItself(t *testing.T) {
	tmpDir := t.TempDir()
	base := filepath.Join(tmpDir, "base.env")
	derived := filepath.Join(tmpDir, "derived.env")

	err := os.WriteFile(base, fixtureMultiFileExpandBase, 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(derived, fixtureMultiFileExpandDerived, 0o600)
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, nil, true, base, derived)

	assert.NoError(t, err)
	assert.Equal(t, "second", os.Getenv("CONGA_TEST_EXPAND_HOST"))
	assert.Equal(t, "http://second:8080", os.Getenv("CONGA_TEST_EXPAND_HOST_URL"))
}

//nolint:paralleltest // dotenv.LoadWithOrigins(t.Setenv, ...) mutates the process-global environment
func TestDotenv_LoadWithOrigins_SeparateCallsKeepFirstValue(t *testing.T) {
	tmpDir := t.TempDir()
	env1 := filepath.Join(tmpDir, "file1.env")
	env2 := filepath.Join(tmpDir, "file2.env")

	err := os.WriteFile(env1, []byte("CONGA_TEST_REPEAT_KEY=first\n"), 0o600)
	assert.NoError(t, err)
	err = os.WriteFile(env2, []byte("CONGA_TEST_REPEAT_KEY=second\n"), 0o600)
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, nil, true, env1)

	assert.NoError(t, err)
	assert.Equal(t, "first", os.Getenv("CONGA_TEST_REPEAT_KEY"))

	err = dotenv.LoadWithOrigins(t.Setenv, nil, true, env2)

	assert.NoError(t, err)
	assert.Equal(t, "first", os.Getenv("CONGA_TEST_REPEAT_KEY"))
}

//nolint:paralleltest // dotenv.LoadWithOrigins(nil, ...) falls back to process mutation
func TestDotenv_LoadWithOrigins_NilSetenvWritesProcessEnvironment(t *testing.T) {
	envPath := filepath.Join(t.TempDir(), ".env")
	err := os.WriteFile(envPath, []byte("CONGA_TEST_DOTENV_NIL_SETENV=loaded\n"), 0o600)
	assert.NoError(t, err)

	t.Cleanup(func() { assert.NoError(t, os.Unsetenv("CONGA_TEST_DOTENV_NIL_SETENV")) })

	err = dotenv.LoadWithOrigins(nil, nil, true, envPath)

	assert.NoError(t, err)
	assert.Equal(t, "loaded", os.Getenv("CONGA_TEST_DOTENV_NIL_SETENV"))
}

func TestDotenv_LoadWithOrigins_CustomSetenvReceivesValues(t *testing.T) {
	t.Parallel()

	envPath := filepath.Join(t.TempDir(), ".env")
	err := os.WriteFile(envPath, []byte("CONGA_TEST_DOTENV_CUSTOM_SETENV=from_file\n"), 0o600)
	assert.NoError(t, err)

	var collected map[string]string

	err = dotenv.LoadWithOrigins(func(key, value string) {
		if collected == nil {
			collected = make(map[string]string)
		}

		collected[key] = value
	}, nil, true, envPath)

	assert.NoError(t, err)
	assert.Equal(t, "from_file", collected["CONGA_TEST_DOTENV_CUSTOM_SETENV"])
	assert.Equal(t, "", os.Getenv("CONGA_TEST_DOTENV_CUSTOM_SETENV"))
}

func TestDotenv_ParseCRLF(t *testing.T) {
	t.Parallel()

	result, err := dotenv.Parse(fixtureCRLF)

	assert.NoError(t, err)
	assert.Equal(t, "bar", result["FOO"])
	assert.Equal(t, "qux", result["BAZ"])
	assert.Equal(t, "first\nsecond", result["MULTILINE"])
}

func TestDotenv_ParseErrors(t *testing.T) {
	t.Parallel()

	t.Run("unclosed double quote", func(t *testing.T) {
		t.Parallel()

		_, err := dotenv.Parse(fixtureUnclosedDouble)

		assert.Equal(t, "line 2: unclosed double quote", err.Error())
	})

	t.Run("unclosed single quote", func(t *testing.T) {
		t.Parallel()

		_, err := dotenv.Parse(fixtureUnclosedSingle)

		assert.Equal(t, "line 2: unclosed single quote", err.Error())
	})

	t.Run("unclosed double quote without trailing newline", func(t *testing.T) {
		t.Parallel()

		_, err := dotenv.Parse(fixtureUnclosedDoubleNoTrailingNewline)

		assert.Equal(t, "line 2: unclosed double quote", err.Error())
	})

	t.Run("unclosed single quote without trailing newline", func(t *testing.T) {
		t.Parallel()

		_, err := dotenv.Parse(fixtureUnclosedSingleNoTrailingNewline)

		assert.Equal(t, "line 2: unclosed single quote", err.Error())
	})

	t.Run("garbage after closing quote", func(t *testing.T) {
		t.Parallel()

		_, err := dotenv.Parse(fixtureGarbageAfterQuote)

		assert.Error(t, err)
		assert.Equal(t, "line 1: unexpected characters after closing quote: extra_garbage_here", err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})
}

func TestDotenv_FileSizeLimitExceeded(t *testing.T) {
	t.Parallel()

	largeFile := filepath.Join(t.TempDir(), "large.env")

	f, err := os.Create(largeFile)
	assert.NoError(t, err)
	err = f.Truncate(16*1024*1024 + 1)
	assert.NoError(t, err)
	err = f.Close()
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(nil, nil, true, largeFile)

	assert.Error(t, err)
	assert.IsError(t, err, filex.ErrFileSizeLimitExceeded)
	assert.Equal(t, `cannot read .env file "`+largeFile+`": file size limit exceeded: file size 16777217 bytes exceeds maximum limit of 16777216 bytes`, err.Error())
	assert.Zero(t, errlines.Origins(err))
}

func TestDotenv_ParseUnicode(t *testing.T) {
	t.Parallel()

	result, err := dotenv.Parse(fixtureUnicode)

	assert.NoError(t, err)
	assert.Equal(t, "héllo wörld 🚀", result["DOUBLE"])
	assert.Equal(t, "héllo wörld 🚀", result["SINGLE"])
	assert.Equal(t, "héllo_wörld_🚀", result["UNQUOTED"])
	assert.Equal(t, "日本語と中文", result["CJK"])
	assert.Equal(t, "héllo\n\"wörld\"", result["ESC"])
}

func TestDotenv_LoadDefaultHierarchy_LocalOverridesBase(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	err := os.WriteFile(filepath.Join(tmpDir, ".env"), fixtureHierarchyBase, 0o600)
	assert.NoError(t, err)

	err = os.WriteFile(filepath.Join(tmpDir, ".env.local"), fixtureHierarchyLocal, 0o600)
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, nil, false)

	assert.NoError(t, err)
	assert.Equal(t, "from_local", os.Getenv("CONGA_TEST_DOTENV_HIER_KEY"))
	assert.Equal(t, "local", os.Getenv("CONGA_TEST_DOTENV_HIER_LOCAL_ONLY"))
}

func TestDotenv_LoadDefaultHierarchy_HostEnvironmentWins(t *testing.T) {
	t.Setenv("CONGA_TEST_DOTENV_HIER_FIRST", "from_host")

	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	err := os.WriteFile(filepath.Join(tmpDir, ".env"), []byte("CONGA_TEST_DOTENV_HIER_FIRST=from_env\n"), 0o600)
	assert.NoError(t, err)

	err = os.WriteFile(filepath.Join(tmpDir, ".env.local"), []byte("CONGA_TEST_DOTENV_HIER_FIRST=from_local\n"), 0o600)
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, nil, false)

	assert.NoError(t, err)
	assert.Equal(t, "from_host", os.Getenv("CONGA_TEST_DOTENV_HIER_FIRST"))
}

func TestDotenv_LoadDefaultHierarchy_LocalOnlyFileLoaded(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	err := os.WriteFile(filepath.Join(tmpDir, ".env.local"), []byte("CONGA_TEST_DOTENV_HIER_LOCAL=only_local\n"), 0o600)
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, nil, false)

	assert.NoError(t, err)
	assert.Equal(t, "only_local", os.Getenv("CONGA_TEST_DOTENV_HIER_LOCAL"))
}

func TestDotenv_LoadDefaultHierarchy_NoFilesIsSilentNoOp(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	err := dotenv.LoadWithOrigins(t.Setenv, nil, false)

	assert.NoError(t, err)
	assert.Equal(t, "", os.Getenv("CONGA_TEST_DOTENV_HIER_UNSET"))
}

func TestDotenv_LoadDefaultHierarchy_MalformedFilePropagates(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	err := os.WriteFile(filepath.Join(tmpDir, ".env"), fixtureUnclosedDouble, 0o600)
	assert.NoError(t, err)

	err = dotenv.LoadWithOrigins(t.Setenv, nil, false)

	assert.Error(t, err)
	assert.Equal(t, `.env file ".env", line 2: unclosed double quote`, err.Error())
}

func TestDotenvError_ReadAndParseNameTheFileInTheirMessage(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	missing := filepath.Join(directory, "missing.env")
	broken := filepath.Join(directory, "broken.env")

	assert.NoError(t, os.WriteFile(broken, []byte("='unterminated\n"), 0o600))

	readErr := dotenv.LoadWithOrigins(func(string, string) {}, map[string]string{}, true, missing)
	parseErr := dotenv.LoadWithOrigins(func(string, string) {}, map[string]string{}, true, broken)

	assert.Equal(t, `.env file "`+missing+`" does not exist`, readErr.Error())
	assert.Zero(t, errlines.Origins(readErr))
	assert.Equal(t, "", errlines.Note(readErr))
	assert.Equal(t, "", errlines.Hint(readErr))
	assert.Equal(t, `.env file "`+broken+`", line 1: empty key name`, parseErr.Error())
	assert.Zero(t, errlines.Origins(parseErr))
}

// TestDotenv_ReadErrors pins the described read failures of an explicit .env
// file: the read verb for permission failures at open (there is no stat step,
// so no access verb), and the read verb with an is-a-directory note for a
// directory.
func TestDotenv_ReadErrors(t *testing.T) {
	t.Parallel()

	load := func(path string) error {
		return dotenv.LoadWithOrigins(func(string, string) {}, map[string]string{}, true, path)
	}

	t.Run("unreadable parent directory", func(t *testing.T) {
		t.Parallel()

		if runtime.GOOS == "windows" {
			t.Skip("file mode permissions are Unix-specific")
		}

		parent := t.TempDir()
		path := filepath.Join(parent, "app.env")
		assert.NoError(t, os.WriteFile(path, []byte("A=1\n"), 0o600))
		assert.NoError(t, os.Chmod(parent, 0o000))

		t.Cleanup(func() { _ = os.Chmod(parent, 0o700) })

		skipIfFileModesBypassed(t, path)

		err := load(path)

		assert.Error(t, err)
		assert.Equal(t, `cannot read .env file "`+path+`"`, err.Error())
		assert.Equal(t, "permission denied", errlines.Note(err))
	})

	t.Run("unreadable file", func(t *testing.T) {
		t.Parallel()

		if runtime.GOOS == "windows" {
			t.Skip("file mode permissions are Unix-specific")
		}

		path := filepath.Join(t.TempDir(), "app.env")
		assert.NoError(t, os.WriteFile(path, []byte("A=1\n"), 0o600))
		assert.NoError(t, os.Chmod(path, 0o000))

		t.Cleanup(func() { _ = os.Chmod(path, 0o600) })

		skipIfFileModesBypassed(t, path)

		err := load(path)

		assert.Error(t, err)
		assert.Equal(t, `cannot read .env file "`+path+`"`, err.Error())
		assert.Equal(t, "permission denied", errlines.Note(err))
	})

	t.Run("directory", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()

		err := load(dir)

		assert.Error(t, err)
		assert.Equal(t, `cannot read .env file "`+dir+`"`, err.Error())
		assert.Equal(t, "is a directory", errlines.Note(err))
	})
}

func TestDotenv_ExpansionForms_LocalMap(t *testing.T) {
	t.Parallel()

	// These rows rely on CONGA_TEST_FORM_V being absent from the host
	// environment: a host value would outrank the in-file definitions below.
	_, present := os.LookupEnv("CONGA_TEST_FORM_V")

	assert.Zero(t, present)

	tests := []struct {
		name        string
		prefix      string
		expressions map[string]string
	}{
		{
			name:   "unset",
			prefix: "",
			expressions: map[string]string{
				"$CONGA_TEST_FORM_V":                               "",
				"${CONGA_TEST_FORM_V}":                             "",
				"${CONGA_TEST_FORM_V:-word}":                       "word",
				"${CONGA_TEST_FORM_V-word}":                        "word",
				"${CONGA_TEST_FORM_V:+word}":                       "",
				"${CONGA_TEST_FORM_V+word}":                        "",
				"${CONGA_TEST_FORM_V:-}":                           "",
				"${CONGA_TEST_FORM_V-}":                            "",
				"${CONGA_TEST_FORM_V:+}":                           "",
				"${CONGA_TEST_FORM_V+}":                            "",
				"${CONGA_TEST_FORM_V:-${CONGA_TEST_FORM_V:-deep}}": "deep",
			},
		},
		{
			name:   "set-empty",
			prefix: "CONGA_TEST_FORM_V=\n",
			expressions: map[string]string{
				"$CONGA_TEST_FORM_V":         "",
				"${CONGA_TEST_FORM_V}":       "",
				"${CONGA_TEST_FORM_V:-word}": "word",
				"${CONGA_TEST_FORM_V-word}":  "",
				"${CONGA_TEST_FORM_V:+word}": "",
				"${CONGA_TEST_FORM_V+word}":  "word",
				"${CONGA_TEST_FORM_V:-}":     "",
				"${CONGA_TEST_FORM_V-}":      "",
				"${CONGA_TEST_FORM_V:+}":     "",
				"${CONGA_TEST_FORM_V+}":      "",
			},
		},
		{
			name:   "set",
			prefix: "CONGA_TEST_FORM_V=val\n",
			expressions: map[string]string{
				"$CONGA_TEST_FORM_V":         "val",
				"${CONGA_TEST_FORM_V}":       "val",
				"${CONGA_TEST_FORM_V:-word}": "val",
				"${CONGA_TEST_FORM_V-word}":  "val",
				"${CONGA_TEST_FORM_V:+word}": "word",
				"${CONGA_TEST_FORM_V+word}":  "word",
				"${CONGA_TEST_FORM_V:-}":     "val",
				"${CONGA_TEST_FORM_V-}":      "val",
				"${CONGA_TEST_FORM_V:+}":     "",
				"${CONGA_TEST_FORM_V+}":      "",
			},
		},
	}

	for _, test := range tests {
		for expr, want := range test.expressions {
			t.Run(test.name+" "+expr, func(t *testing.T) {
				t.Parallel()

				result, err := dotenv.Parse([]byte(test.prefix + "OUT=" + expr + "\n"))

				assert.NoError(t, err)
				assert.Equal(t, want, result["OUT"])
			})
		}
	}
}

func TestDotenv_ExpansionForms_HostEnv(t *testing.T) {
	states := []struct {
		name    string
		environ map[string]string
		want    map[string]string
	}{
		{
			name: "unset",
			want: map[string]string{
				"${CONGA_TEST_HOST_V:-word}": "word",
				"${CONGA_TEST_HOST_V-word}":  "word",
				"${CONGA_TEST_HOST_V:+word}": "",
				"${CONGA_TEST_HOST_V+word}":  "",
				"${CONGA_TEST_HOST_V:-}":     "",
				"${CONGA_TEST_HOST_V-}":      "",
				"${CONGA_TEST_HOST_V:+}":     "",
				"${CONGA_TEST_HOST_V+}":      "",
				"$CONGA_TEST_HOST_V":         "",
				"${CONGA_TEST_HOST_V}":       "",
			},
		},
		{
			name:    "set-empty",
			environ: map[string]string{"CONGA_TEST_HOST_V": ""},
			want: map[string]string{
				"${CONGA_TEST_HOST_V:-word}": "word",
				"${CONGA_TEST_HOST_V-word}":  "",
				"${CONGA_TEST_HOST_V:+word}": "",
				"${CONGA_TEST_HOST_V+word}":  "word",
				"${CONGA_TEST_HOST_V:-}":     "",
				"${CONGA_TEST_HOST_V-}":      "",
				"${CONGA_TEST_HOST_V:+}":     "",
				"${CONGA_TEST_HOST_V+}":      "",
				"$CONGA_TEST_HOST_V":         "",
				"${CONGA_TEST_HOST_V}":       "",
			},
		},
		{
			name:    "set",
			environ: map[string]string{"CONGA_TEST_HOST_V": "hostval"},
			want: map[string]string{
				"${CONGA_TEST_HOST_V:-word}": "hostval",
				"${CONGA_TEST_HOST_V-word}":  "hostval",
				"${CONGA_TEST_HOST_V:+word}": "word",
				"${CONGA_TEST_HOST_V+word}":  "word",
				"${CONGA_TEST_HOST_V:-}":     "hostval",
				"${CONGA_TEST_HOST_V-}":      "hostval",
				"${CONGA_TEST_HOST_V:+}":     "",
				"${CONGA_TEST_HOST_V+}":      "",
				"$CONGA_TEST_HOST_V":         "hostval",
				"${CONGA_TEST_HOST_V}":       "hostval",
			},
		},
	}

	for _, state := range states {
		for expr, want := range state.want {
			t.Run(state.name+" "+expr, func(t *testing.T) {
				for key, value := range state.environ {
					t.Setenv(key, value)
				}

				if _, ok := state.environ["CONGA_TEST_HOST_V"]; !ok {
					_, present := os.LookupEnv("CONGA_TEST_HOST_V")

					assert.Zero(t, present)
				}

				result, err := dotenv.Parse([]byte("OUT=" + expr + "\n"))

				assert.NoError(t, err)
				assert.Equal(t, want, result["OUT"])
			})
		}
	}

	t.Run("host set-empty outranks a local value", func(t *testing.T) {
		t.Setenv("CONGA_TEST_HOST_V", "")

		result, err := dotenv.Parse(fixtureHostOutranksLocal)

		assert.NoError(t, err)
		assert.Equal(t, "word", result["OUT_COLON"])
		assert.Equal(t, "", result["OUT_PLAIN"])
	})

	t.Run("host value outranks a local value", func(t *testing.T) {
		t.Setenv("CONGA_TEST_HOST_V", "hostval")

		result, err := dotenv.Parse([]byte("CONGA_TEST_HOST_V=localval\nOUT=${CONGA_TEST_HOST_V:-word}\n"))

		assert.NoError(t, err)
		assert.Equal(t, "hostval", result["OUT"])
	})
}

//nolint:paralleltest // dotenv.LoadWithOrigins(t.Setenv, ...) mutates the process-global environment
func TestDotenv_LoadWithOrigins_OperatorUsesLocalOverride(t *testing.T) {
	tmpDir := t.TempDir()
	first := filepath.Join(tmpDir, "first.env")
	second := filepath.Join(tmpDir, "second.env")

	assert.NoError(t, os.WriteFile(first, []byte("CONGA_TEST_LOADED_V=from_first\n"), 0o600))
	assert.NoError(t, os.WriteFile(second, fixtureOperatorLocalOverride, 0o600))

	origins := make(map[string]string)

	err := dotenv.LoadWithOrigins(t.Setenv, origins, true, first, second)

	assert.NoError(t, err)
	assert.Equal(t, "", os.Getenv("CONGA_TEST_LOADED_V"))
	assert.Equal(t, "fallback", os.Getenv("CONGA_TEST_OUT_COLON"))
	assert.Equal(t, "", os.Getenv("CONGA_TEST_OUT_PLAIN"))
	assert.Equal(t, "", os.Getenv("CONGA_TEST_OUT_ALT"))
	assert.Equal(t, "alt", os.Getenv("CONGA_TEST_OUT_PLUS"))
}

func TestDotenv_Expansion_NestedAndEager(t *testing.T) {
	t.Parallel()

	// The many-siblings row relies on CONGA_TEST_DEEP being absent from the host environment.
	_, present := os.LookupEnv("CONGA_TEST_DEEP")

	assert.Zero(t, present)

	tests := []struct {
		name    string
		content string
		want    string
		wantErr string
	}{
		{
			name:    "nested default both unset",
			content: "OUT=${CONGA_TEST_NEST_A:-${CONGA_TEST_NEST_B:-deep}}\n",
			want:    "deep",
		},
		{
			name:    "nested default inner set",
			content: "CONGA_TEST_NEST_B=inner\nOUT=${CONGA_TEST_NEST_A:-${CONGA_TEST_NEST_B:-deep}}\n",
			want:    "inner",
		},
		{
			name:    "nested alternate taken",
			content: "CONGA_TEST_NEST_A=val\nOUT=${CONGA_TEST_NEST_A:+${CONGA_TEST_NEST_B:-altval}}\n",
			want:    "altval",
		},
		{
			name:    "many sibling expansions do not accumulate depth",
			content: "OUT=" + strings.Repeat("${CONGA_TEST_DEEP:-x}", 150) + "\n",
			want:    strings.Repeat("x", 150),
		},
		{
			name:    "literal bare brace in word",
			content: `OUT=${CONGA_TEST_NEST_A:-{a\}}` + "\n",
			want:    "{a}",
		},
		{
			name:    "escaped close brace in unquoted word",
			content: `OUT=${CONGA_TEST_NEST_A:-a\}b}` + "\n",
			want:    "a}b",
		},
		{
			name:    "escaped close brace in double-quoted word",
			content: `OUT="${CONGA_TEST_NEST_A:-a\}b}"` + "\n",
			want:    "a}b",
		},
		{
			name:    "double-quoted escaped backslash before the word's closing brace",
			content: "OUT=\"${CONGA_TEST_NEST_A:-a\\\\}\"\n",
			want:    "a\\",
		},
		{
			name:    "escaped close brace outside a word stays literal",
			content: "REGEX=\\d\\{2\\}\n",
			want:    `\d\{2\}`,
		},
		{
			name:    "eager untaken default branch fails",
			content: "CONGA_TEST_NEST_A=val\nOUT=${CONGA_TEST_NEST_A:-${BAD:0:2}}\n",
			wantErr: "line 2: unsupported expansion ${BAD:0:2}",
		},
		{
			name:    "eager untaken alternate branch fails",
			content: "OUT=${CONGA_TEST_NEST_A:+${BAD:0:2}}\n",
			wantErr: "line 1: unsupported expansion ${BAD:0:2}",
		},
		{
			name:    "eager unclosed nested expansion in untaken branch fails",
			content: "CONGA_TEST_NEST_A=val\nOUT=${CONGA_TEST_NEST_A:-${CONGA_TEST_NEST_B}\n",
			wantErr: "line 2: unclosed expansion",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			result, err := dotenv.Parse([]byte(test.content))

			if test.wantErr != "" {
				assert.Error(t, err)
				assert.Equal(t, test.wantErr, err.Error())

				return
			}

			assert.NoError(t, err)

			key := "OUT"
			if test.name == "escaped close brace outside a word stays literal" {
				key = "REGEX"
			}

			assert.Equal(t, test.want, result[key])
		})
	}
}

func TestDotenv_Expansion_EscapesAndQuoting(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "single-quoted literal",
			content: "OUT='literal $CONGA_TEST_ESC_V ${CONGA_TEST_ESC_V} \\$'\n",
			want:    "literal $CONGA_TEST_ESC_V ${CONGA_TEST_ESC_V} \\$",
		},
		{
			name:    "double-quoted expansion",
			content: "CONGA_TEST_ESC_V=val\nOUT=\"pre $CONGA_TEST_ESC_V post\"\n",
			want:    "pre val post",
		},
		{
			name:    "double-quoted escaped dollar",
			content: "OUT=\"cost \\$CONGA_TEST_ESC_V\"\n",
			want:    "cost $CONGA_TEST_ESC_V",
		},
		{
			name:    "double-quoted escaped dollar inside word",
			content: "OUT=\"${CONGA_TEST_ESC_MISSING:-a\\$X}\"\n",
			want:    "a$X",
		},
		{
			name:    "unquoted escaped dollar",
			content: "CONGA_TEST_ESC_V=val\nOUT=cost\\$CONGA_TEST_ESC_V\n",
			want:    "cost$CONGA_TEST_ESC_V",
		},
		{
			name:    "unquoted backslash path",
			content: `OUT=\\server\share` + "\n",
			want:    `\\server\share`,
		},
		{
			name:    "unknown escape before non-ASCII stays literal",
			content: "OUT=\"\\é\"\n",
			want:    "\\é",
		},
		{
			name:    "double-quoted escaped backslash before a reference",
			content: "CONGA_TEST_ESC_V=val\nOUT=\"cost \\\\$CONGA_TEST_ESC_V\"\n",
			want:    "cost \\val",
		},
		{
			name:    "double-quoted escaped backslash before a reference in a word",
			content: "CONGA_TEST_ESC_X=val\nOUT=\"${CONGA_TEST_ESC_MISSING:-a\\\\$CONGA_TEST_ESC_X}\"\n",
			want:    "a\\val",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			result, err := dotenv.Parse([]byte(test.content))

			assert.NoError(t, err)
			assert.Equal(t, test.want, result["OUT"])
		})
	}
}

func TestDotenv_Expansion_RejectedForms(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{"question colon", "OUT=${V:?m}\n", "line 1: unsupported expansion ${V:?m}"},
		{"question", "OUT=${V?m}\n", "line 1: unsupported expansion ${V?m}"},
		{"length", "OUT=${#V}\n", "line 1: unsupported expansion ${#V}"},
		{"substring", "OUT=${V:0:2}\n", "line 1: unsupported expansion ${V:0:2}"},
		{"substitution", "OUT=${V/a/b}\n", "line 1: unsupported expansion ${V/a/b}"},
		{"empty name", "OUT=${}\n", "line 1: unsupported expansion ${}"},
		{"bare colon", "OUT=${V:}\n", "line 1: unsupported expansion ${V:}"},
		{"dotted name", "OUT=${A.B}\n", "line 1: unsupported expansion ${A.B}"},
		{"unclosed name", "OUT=${V\n", "line 1: unclosed expansion"},
		{"unclosed empty", "OUT=${\n", "line 1: unclosed expansion"},
		{"unclosed word", "OUT=${V:-foo\n", "line 1: unclosed expansion"},
		{
			"multi-line token truncated before newline",
			"OUT=\"${V:0:2\n}\"\n",
			"line 1: unsupported expansion ${V:0:2...",
		},
		{
			"multi-line token keeps the spaces before the newline",
			"OUT=\"${V:0:2  \n}\"\n",
			"line 1: unsupported expansion ${V:0:2  ...",
		},
		{
			"multi-line double-quoted error uses the real newline line",
			"OUT=\"first\n${V:0:2}\"\n",
			"line 2: unsupported expansion ${V:0:2}",
		},
		{
			"escaped newline does not advance the error line",
			"OUT=\"first\\n${V:0:2}\"\n",
			"line 1: unsupported expansion ${V:0:2}",
		},
		{
			"double-quoted closed unsupported form ending in a decoded backslash",
			"OUT=\"${V:0:2\\\\}\"\n",
			"line 1: unsupported expansion ${V:0:2\\\\}",
		},
		{
			"unquoted unsupported form ending in backslashes stays unclosed",
			"OUT=${V:0:2\\\\}\n",
			"line 1: unclosed expansion",
		},
		{
			"deeply nested expansion",
			"OUT=" + strings.Repeat("${CONGA_TEST_DEEP:-", 500) + strings.Repeat("}", 500) + "\n",
			"line 1: expansion nested too deeply",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := dotenv.Parse([]byte(test.content))

			assert.Error(t, err)
			assert.Equal(t, test.wantErr, err.Error())
		})
	}
}

func TestDotenv_Expansion_NamesAndLookup(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "lowercase name",
			content: "conga_test_lower=val\nOUT=$conga_test_lower\n",
			want:    "val",
		},
		{
			name:    "digits in name",
			content: "CONGA_TEST_NAME_A1=val\nOUT=${CONGA_TEST_NAME_A1}\n",
			want:    "val",
		},
		{
			name:    "bare dotted reference expands the name then literal text",
			content: "CONGA_TEST_NAME_A=val\nOUT=$CONGA_TEST_NAME_A.B\n",
			want:    "val.B",
		},
		{
			name:    "literal dollars before a digit",
			content: "OUT=a$$1\n",
			want:    "a$$1",
		},
		{
			name:    "second dollar starts a reference that is unset",
			content: "OUT=a$$CONGA_TEST_NAME_B\n",
			want:    "a$",
		},
		{
			name:    "second dollar starts a reference that is set",
			content: "CONGA_TEST_NAME_B=val\nOUT=a$$CONGA_TEST_NAME_B\n",
			want:    "a$val",
		},
		{
			name:    "dollar before a digit stays literal",
			content: "OUT=$1\n",
			want:    "$1",
		},
		{
			name:    "trailing dollar stays literal",
			content: "OUT=5$\n",
			want:    "5$",
		},
		{
			name:    "command substitution syntax stays literal and never runs",
			content: "OUT=$(date)\n",
			want:    "$(date)",
		},
		{
			name:    "forward reference stays empty",
			content: "OUT=$CONGA_TEST_NAME_LATER\nCONGA_TEST_NAME_LATER=later\n",
			want:    "",
		},
		{
			name:    "backward reference resolves",
			content: "CONGA_TEST_NAME_LATER=later\nOUT=$CONGA_TEST_NAME_LATER\n",
			want:    "later",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			result, err := dotenv.Parse([]byte(test.content))

			assert.NoError(t, err)
			assert.Equal(t, test.want, result["OUT"])
		})
	}
}

func TestDotenv_LexerRules(t *testing.T) {
	t.Parallel()

	t.Run("BOM before a comment", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse([]byte("\xef\xbb\xbf# comment\nA=1\n"))

		assert.NoError(t, err)
		assert.Equal(t, "1", result["A"])
	})

	t.Run("BOM before a blank line", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse([]byte("\xef\xbb\xbf\nA=1\n"))

		assert.NoError(t, err)
		assert.Equal(t, "1", result["A"])
	})

	t.Run("BOM only file", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse([]byte("\xef\xbb\xbf"))

		assert.NoError(t, err)
		assert.Zero(t, result)
	})

	t.Run("BOM before a key", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse([]byte("\xef\xbb\xbfA=1\n"))

		assert.NoError(t, err)
		assert.Equal(t, "1", result["A"])
	})

	t.Run("export with a tab", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse([]byte("export\tA=1\n"))

		assert.NoError(t, err)
		assert.Equal(t, "1", result["A"])
	})

	t.Run("export with multiple spaces", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse([]byte("export   A=1\n"))

		assert.NoError(t, err)
		assert.Equal(t, "1", result["A"])
	})

	t.Run("export as a key", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse([]byte("export=1\n"))

		assert.NoError(t, err)
		assert.Equal(t, "1", result["export"])
	})

	t.Run("export_key is untouched", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse([]byte("export_key=1\n"))

		assert.NoError(t, err)
		assert.Equal(t, "1", result["export_key"])
		assert.Equal(t, "", result["key"])
	})

	commentTests := []struct {
		name    string
		content string
		want    string
	}{
		{"hash at value start is literal", "A=#x\n", "#x"},
		{"hash after whitespace is a comment", "A= #x\n", ""},
		{"inline comment after value", "A=v #x\n", "v"},
		{"hash adjacent to value is literal", "A=v#x\n", "v#x"},
		{"hash inside double quotes", "A=\"#x\"\n", "#x"},
		{"space before a quoted value keeps its hash", "A= \"hello # world\"\n", "hello # world"},
		{"hash inside single quotes", "A='value # not a comment'\n", "value # not a comment"},
	}

	for _, test := range commentTests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			result, err := dotenv.Parse([]byte(test.content))

			assert.NoError(t, err)
			assert.Equal(t, test.want, result["A"])
		})
	}

	unquotedSpaceTests := []struct {
		name    string
		content string
		want    string
	}{
		{"trailing spaces after an unquoted value", "A=v  \n", "v"},
		{"trailing whitespace after an exported unquoted value", "export A=v \t\r\n", "v"},
		{"whitespace only value is empty", "A=  \r\n", ""},
		{"trailing spaces after an inline comment", "A=v  # c  \r\n", "v"},
	}

	for _, test := range unquotedSpaceTests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			result, err := dotenv.Parse([]byte(test.content))

			assert.NoError(t, err)
			assert.Equal(t, map[string]string{"A": test.want}, result)
		})
	}

	t.Run("dotted key loads", func(t *testing.T) {
		t.Parallel()

		result, err := dotenv.Parse([]byte("DOT.KEY=1\n"))

		assert.NoError(t, err)
		assert.Equal(t, "1", result["DOT.KEY"])
	})

	keyErrorTests := []struct {
		name    string
		content string
		wantErr string
	}{
		{"digit start", "1DIGIT=v\n", "line 1: invalid character '1' at start of key \"1DIGIT\""},
		{"dash in key", "DASH-KEY=v\n", "line 1: invalid character '-' in key \"DASH-KEY\""},
		{"non-ASCII in key", "UNIé=v\n", "line 1: invalid character 'é' in key \"UNIé\""},
	}

	for _, test := range keyErrorTests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := dotenv.Parse([]byte(test.content))

			assert.Error(t, err)
			assert.Equal(t, test.wantErr, err.Error())
		})
	}
}
