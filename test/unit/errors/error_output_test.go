package errors_test

import (
	"bytes"
	"context"
	"encoding"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	hashicorphcl "github.com/hashicorp/hcl/v2"

	"github.com/conga-sh/conga"
	hcldecoder "github.com/conga-sh/conga/decoder/hcl"
	jsondecoder "github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

var (
	// Golden Exit output for every error-line layout and UsageOnError mode.
	//go:embed testdata/errors/output_group_usage_full.golden
	goldenErrorsOutputGroupUsageFull string

	//go:embed testdata/errors/output_group_usage_hint.golden
	goldenErrorsOutputGroupUsageHint string

	//go:embed testdata/errors/output_group_usage_silence.golden
	goldenErrorsOutputGroupUsageSilence string

	//go:embed testdata/errors/output_group_usage_summary.golden
	goldenErrorsOutputGroupUsageSummary string

	//go:embed testdata/errors/output_hint_only.golden
	goldenErrorsOutputHintOnly string

	//go:embed testdata/errors/output_note_only.golden
	goldenErrorsOutputNoteOnly string

	//go:embed testdata/errors/output_origin_note.golden
	goldenErrorsOutputOriginNote string

	//go:embed testdata/errors/output_origin_note_hint.golden
	goldenErrorsOutputOriginNoteHint string

	//go:embed testdata/errors/output_several_origins.golden
	goldenErrorsOutputSeveralOrigins string

	// Golden help and --why screens for missing-input scenarios.
	//go:embed testdata/errors/dash_led_builtin_shorts_help.golden
	goldenErrorsDashLedBuiltinShortsHelp string

	//go:embed testdata/errors/missing_inputs_help.golden
	goldenErrorsMissingInputsHelp string

	//go:embed testdata/errors/why_skips_missing_inputs.golden
	goldenErrorsWhySkipsMissingInputs string
)

// outputCLI declares flags whose failures cover each layout shape.
type outputCLI struct {
	noopRunner

	Timeout conga.OptionalFlag[time.Duration]  `env:"TOOL_TIMEOUT" name:"timeout"`
	Mode    conga.OptionalFlag[uint32]         `env:"TOOL_MODE"    name:"mode"`
	Level   conga.OptionalFlag[string]         `enum:"low,high"    name:"level"`
	Limit   conga.OptionalFlag[conga.ByteSize] `env:"TOOL_LIMIT"   name:"limit"`
}

// outputGroupCLI declares an xor group whose members can come from several
// sources.
type outputGroupCLI struct {
	noopRunner

	ToFile conga.OptionalFlag[string] `env:"TOOL_TO_FILE" name:"to-file" xor:"target"`
	ToURL  conga.OptionalFlag[string] `env:"TOOL_TO_URL"  name:"to-url"  xor:"target"`
}

// devError is a developer error that supplies its own pieces and wraps a
// cause.
type devError struct {
	message string
	origins []string
	note    string
	hint    string
	cause   error
}

func (e *devError) Error() string     { return e.message }
func (e *devError) Origins() []string { return e.origins }
func (e *devError) Note() string      { return e.note }
func (e *devError) Hint() string      { return e.hint }
func (e *devError) Unwrap() error     { return e.cause }

// devHintOnlyError is a developer error with a hint and no other piece.
type devHintOnlyError struct{ hint string }

func (e *devHintOnlyError) Error() string { return "dev failure" }
func (e *devHintOnlyError) Hint() string  { return e.hint }

// privilegedPortError is a developer error supplying a note and a hint without
// Origins, so Session.Error().For(...).Wrap supplies the from: line.
type privilegedPortError struct{ port int }

func (e *privilegedPortError) Error() string { return fmt.Sprintf("port %d is privileged", e.port) }
func (e *privilegedPortError) Note() string  { return "ports below 1024 need root" }
func (e *privilegedPortError) Hint() string  { return "use a port of 1024 or higher" }

// privilegedPortBuilderCLI fails in Validate using session.Error() directly.
type privilegedPortBuilderCLI struct {
	noopRunner

	Port conga.OptionalFlag[int] `env:"TOOL_PORT" name:"port"`
}

func (c *privilegedPortBuilderCLI) Validate(_ context.Context, session *conga.Session) error {
	port := c.Port.Get()

	return session.Error().For(&c.Port).
		Note("ports below 1024 need root").
		Hint("use a port of 1024 or higher").
		Newf("port %d is privileged", port)
}

// privilegedPortTypeCLI fails in Validate by wrapping privilegedPortError.
type privilegedPortTypeCLI struct {
	noopRunner

	Port conga.OptionalFlag[int] `env:"TOOL_PORT" name:"port"`
}

func (c *privilegedPortTypeCLI) Validate(_ context.Context, session *conga.Session) error {
	return session.Error().For(&c.Port).Wrap(&privilegedPortError{port: c.Port.Get()})
}

func TestErrorOutput_Layout(t *testing.T) {
	t.Parallel()

	t.Run("a note only", func(t *testing.T) {
		t.Parallel()
		result := runClassification(t, conga.New[outputCLI]().Args([]string{"--level", "mid"}))

		assert.Equal(t, goldenErrorsOutputNoteOnly, result.output)
		assert.Equal(t, 2, result.exitCode)
	})

	t.Run("a hint only", func(t *testing.T) {
		t.Parallel()
		result := runClassification(t, conga.New[configFlagCLI]().Args([]string{"--config", "x.json"}))

		assert.Equal(t, goldenErrorsOutputHintOnly, result.output)
		assert.Equal(t, 1, result.exitCode)
	})
}

func TestErrorOutput_Layout_Sequential(t *testing.T) {
	t.Run("an origin and a note", func(t *testing.T) {
		t.Setenv("TOOL_TIMEOUT", "30")

		result := runClassification(t, conga.New[outputCLI]().Args([]string{}))

		assert.Equal(t, goldenErrorsOutputOriginNote, result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("an origin, a note and a hint from ErrorBuilder", func(t *testing.T) {
		t.Setenv("TOOL_PORT", "80")

		result := runClassification(t, conga.New[privilegedPortBuilderCLI]().Args([]string{}))

		assert.Equal(t, goldenErrorsOutputOriginNoteHint, result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("an origin, a note and a hint from a custom error type", func(t *testing.T) {
		t.Setenv("TOOL_PORT", "80")

		result := runClassification(t, conga.New[privilegedPortTypeCLI]().Args([]string{}))

		assert.Equal(t, goldenErrorsOutputOriginNoteHint, result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("several origins from an xor group", func(t *testing.T) {
		t.Setenv("TOOL_TO_FILE", "out.txt")

		path := writeConfigFile(t, `{"to-url": "https://example.com"}`)

		result := runClassification(t, conga.New[outputGroupCLI]().
			RegisterDecoder(".json", jsondecoder.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{}))

		// The golden names the file <path>, since the test file lives in a
		// temporary directory.
		assert.Equal(t, goldenErrorsOutputSeveralOrigins, strings.ReplaceAll(result.output, path, "<path>"))
		assert.Equal(t, 1, result.exitCode)
	})
}

func TestErrorOutput_UsageBlockFollowsTheLines(t *testing.T) {
	cases := []struct {
		name     string
		mode     conga.UsageOnErrorMode
		expected string
	}{
		{name: "summary", mode: conga.UsageSummary, expected: goldenErrorsOutputGroupUsageSummary},
		{name: "full", mode: conga.UsageFull, expected: goldenErrorsOutputGroupUsageFull},
		{name: "hint", mode: conga.UsageHint, expected: goldenErrorsOutputGroupUsageHint},
		{name: "silence", mode: conga.UsageSilence, expected: goldenErrorsOutputGroupUsageSilence},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv("TOOL_TO_FILE", "out.txt")

			result := runClassification(t, conga.New[outputGroupCLI]().
				UsageOnError(testCase.mode).
				Args([]string{"--to-url", "https://example.com"}))

			assert.Equal(t, 2, result.exitCode)
			assert.Equal(t, testCase.expected, result.output)
		})
	}
}

func TestUsageError_GroupConflictWithCommandLineAndEnvironmentMembers(t *testing.T) {
	t.Setenv("TOOL_TO_FILE", "out.txt")

	app := conga.New[outputGroupCLI]().Args([]string{"--to-url", "https://example.com"})

	err := app.RunContext(t.Context())

	usage := assertx.ErrorAs[*conga.UsageError](t, err)

	assert.Equal(t, "flags --to-file and --to-url are mutually exclusive", err.Error())
	assert.Equal(t, []string{"--to-file: environment variable TOOL_TO_FILE"}, usage.Origins())
	assert.Equal(t, 2, usage.ExitCode())
}

func TestErrorOutput_LineOneOnly(t *testing.T) {
	t.Parallel()

	t.Run("a constraint violation", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outputCLI]().Args([]string{"--level", "mid"})

		err := app.RunContext(t.Context())

		assert.Equal(t, `invalid value "mid" for flag --level`, err.Error())
		assert.Equal(t, "accepted values: low, high", errlines.Note(err))
		assert.Zero(t, errlines.Origins(err))
	})
}

func TestErrorOutput_LineOneOnly_Sequential(t *testing.T) {
	t.Run("a value that did not convert", func(t *testing.T) {
		t.Setenv("TOOL_TIMEOUT", "30")

		app := conga.New[outputCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, `invalid duration "30" for flag --timeout`, err.Error())
		assert.Equal(t, []string{"environment variable TOOL_TIMEOUT"}, errlines.Origins(err))
		assert.Equal(t, "accepted units: ns, us (or µs), ms, s, m, h", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})
}

// limitValue is a text unmarshaler that wraps a ByteSize failure with a
// prefix, as an author would.
type limitValue struct{ size conga.ByteSize }

func (l *limitValue) UnmarshalText(text []byte) error {
	if err := l.size.UnmarshalText(text); err != nil {
		return fmt.Errorf("limit: %w", err)
	}

	return nil
}

var _ encoding.TextUnmarshaler = (*limitValue)(nil)

type wrappedLimitCLI struct {
	noopRunner

	Max conga.OptionalFlag[limitValue] `env:"TOOL_MAX" name:"max"`
}

type chainRuleDevHintCLI struct{}

func (*chainRuleDevHintCLI) Run(_ context.Context, _ *conga.Session) error {
	var size conga.ByteSize

	inner := size.UnmarshalText([]byte("5KB"))

	return &devError{message: "config failed: " + inner.Error(), hint: "ask the platform team", cause: inner}
}

type chainRuleNoteAndHintCLI struct{}

func (*chainRuleNoteAndHintCLI) Run(_ context.Context, _ *conga.Session) error {
	var size conga.ByteSize

	inner := size.UnmarshalText([]byte("5XB"))

	return &devError{message: "deploy: " + inner.Error(), hint: "fix the manifest", cause: inner}
}

type chainRuleHintOnlyCLI struct{}

func (*chainRuleHintOnlyCLI) Run(_ context.Context, _ *conga.Session) error {
	return &devHintOnlyError{hint: "retry later"}
}

type chainRuleEmptyMethodsCLI struct{}

func (*chainRuleEmptyMethodsCLI) Run(_ context.Context, _ *conga.Session) error {
	return &devError{message: "dev failure"}
}

type chainRuleEmptyFirstLineCLI struct{}

func (*chainRuleEmptyFirstLineCLI) Run(_ context.Context, _ *conga.Session) error {
	return &devError{message: "", cause: &devHintOnlyError{hint: "retry later"}}
}

func TestErrorOutput_ChainRule(t *testing.T) {
	t.Parallel()

	t.Run("an author wrapper around a ByteSize error keeps the note from the command line", func(t *testing.T) {
		t.Parallel()

		app := conga.New[wrappedLimitCLI]().Args([]string{"--max", "5XB"})

		result := runClassification(t, app)

		assert.Equal(t, "app: error: limit: unknown byte size unit \"XB\" in \"5XB\" for flag --max\n"+
			"  note: accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB\n", result.output)
		assert.Equal(t, 2, result.exitCode)
	})

	t.Run("a developer hint replaces CONGA's hint", func(t *testing.T) {
		t.Parallel()

		app := conga.New[chainRuleDevHintCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "config failed: ambiguous byte size unit \"KB\" in \"5KB\"", result.err.Error())
		assert.Equal(t, "app: error: config failed: ambiguous byte size unit \"KB\" in \"5KB\"\n"+
			"  hint: ask the platform team\n", result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("the note and the hint can come from different errors", func(t *testing.T) {
		t.Parallel()

		app := conga.New[chainRuleNoteAndHintCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "deploy: unknown byte size unit \"XB\" in \"5XB\"", result.err.Error())
		assert.Equal(t, "app: error: deploy: unknown byte size unit \"XB\" in \"5XB\"\n"+
			"  note: accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB\n"+
			"  hint: fix the manifest\n", result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("a type with only a hint prints one hint line", func(t *testing.T) {
		t.Parallel()

		app := conga.New[chainRuleHintOnlyCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "dev failure", result.err.Error())
		assert.Equal(t, "app: error: dev failure\n  hint: retry later\n", result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("empty methods print no lines", func(t *testing.T) {
		t.Parallel()

		app := conga.New[chainRuleEmptyMethodsCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "dev failure", result.err.Error())
		assert.Equal(t, "app: error: dev failure\n", result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("an empty first line prints no lines even with a hinter cause", func(t *testing.T) {
		t.Parallel()

		app := conga.New[chainRuleEmptyFirstLineCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "", result.err.Error())
		assert.Equal(t, "", result.output)
		assert.Equal(t, 1, result.exitCode)
	})
}

func TestErrorOutput_ChainRule_Sequential(t *testing.T) {
	t.Run("an author wrapper around a ByteSize error keeps the note from the environment", func(t *testing.T) {
		t.Setenv("TOOL_MAX", "5XB")

		result := runClassification(t, conga.New[wrappedLimitCLI]().Args([]string{}))

		assert.Equal(t, "app: error: limit: unknown byte size unit \"XB\" in \"5XB\" for flag --max\n"+
			"  from: environment variable TOOL_MAX\n"+
			"  note: accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB\n", result.output)
		assert.Equal(t, 1, result.exitCode)
	})
}

type usageWrappedByteSizeCLI struct {
	noopRunner

	Limit conga.OptionalFlag[string] `name:"limit"`
}

func (c *usageWrappedByteSizeCLI) Validate(_ context.Context, session *conga.Session) error {
	var size conga.ByteSize

	return session.UsageErrorf("--limit: %w", size.UnmarshalText([]byte("5XB")))
}

type usageDeveloperHintCLI struct {
	noopRunner

	Limit conga.OptionalFlag[string] `name:"limit"`
}

func (c *usageDeveloperHintCLI) Validate(_ context.Context, session *conga.Session) error {
	return session.UsageErrorf("%w", &devHintOnlyError{hint: "pass --limit"})
}

type usageDeveloperPiecesCLI struct {
	noopRunner

	Limit conga.OptionalFlag[string] `name:"limit"`
}

func (c *usageDeveloperPiecesCLI) Validate(_ context.Context, session *conga.Session) error {
	return session.UsageErrorf("--limit: %w", &devError{
		message: "rejected",
		origins: []string{"the manifest"},
		note:    "detail",
		hint:    "act",
	})
}

func TestUsageError_Pieces(t *testing.T) {
	t.Parallel()

	t.Run("UsageErrorf keeps the note from the wrapped chain and prints the usage block", func(t *testing.T) {
		t.Parallel()

		app := conga.New[usageWrappedByteSizeCLI]().Args([]string{})

		result := runClassification(t, app)

		usage := assertx.ErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, `--limit: unknown byte size unit "XB" in "5XB"`, result.err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(result.err))
		assert.Equal(t, "accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB", usage.Note())
		assert.Equal(t, usage.Note(), errlines.Note(result.err))
		assert.Equal(t, "", errlines.Hint(result.err))
		assert.Equal(t, 2, result.exitCode)
		assert.Equal(t, "app: error: --limit: unknown byte size unit \"XB\" in \"5XB\"\n  note: accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB\n\nUsage:\n  app [flags]\n\nRun 'app --help' for more information.\n", result.output)
	})

	t.Run("UsageErrorf with a developer hinter shows its hint and the usage block", func(t *testing.T) {
		t.Parallel()

		app := conga.New[usageDeveloperHintCLI]().Args([]string{})

		result := runClassification(t, app)

		usage := assertx.ErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, "dev failure", result.err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(result.err))
		assert.Equal(t, "", errlines.Note(result.err))
		assert.Equal(t, "pass --limit", usage.Hint())
		assert.Equal(t, 2, result.exitCode)
		assert.Equal(t, "app: error: dev failure\n  hint: pass --limit\n\nUsage:\n  app [flags]\n\nRun 'app --help' for more information.\n", result.output)
	})

	t.Run("an unknown command suggestion is the hint", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outputSubcommandCLI]().Args([]string{"deplo"})

		err := app.RunContext(t.Context())

		usage := assertx.ErrorAs[*conga.UsageError](t, err)

		assert.Equal(t, `unknown command "deplo"`, err.Error())
		assert.Equal(t, `did you mean "deploy"?`, usage.Hint())
		assert.Equal(t, usage.Hint(), errlines.Hint(err))
	})

	t.Run("an unknown flag suggestion is the hint", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outputCLI]().Args([]string{"--timeot", "1s"})

		err := app.RunContext(t.Context())

		usage := assertx.ErrorAs[*conga.UsageError](t, err)

		assert.Equal(t, `unknown flag "--timeot"`, err.Error())
		assert.Equal(t, `did you mean "--timeout"?`, usage.Hint())
	})

	t.Run("a conversion error's pieces equal Error's", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outputCLI]().Args([]string{"--limit", "5XB"})

		err := app.RunContext(t.Context())

		usage := assertx.ErrorAs[*conga.UsageError](t, err)

		assert.Equal(t, "accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB", usage.Note())
		assertSamePieces(t, err, usage)
	})

	t.Run("a SelfValidator error's pieces equal Error's", func(t *testing.T) {
		t.Parallel()

		type notedCLI struct {
			noopRunner

			Size conga.OptionalFlag[notedNumber] `name:"size"`
		}

		app := conga.New[notedCLI]().Args([]string{"--size", "3"})

		err := app.RunContext(t.Context())

		usage := assertx.ErrorAs[*conga.UsageError](t, err)

		assert.Equal(t, []string{"the manifest"}, usage.Origins())
		assert.Equal(t, "detail", usage.Note())
		assert.Equal(t, "act", usage.Hint())
		assertSamePieces(t, err, usage)
	})

	t.Run("a UsageErrorf error's pieces equal Error's", func(t *testing.T) {
		t.Parallel()

		app := conga.New[usageDeveloperPiecesCLI]().Args([]string{})

		result := runClassification(t, app)

		usage := assertx.ErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, "--limit: rejected", result.err.Error())
		assert.Equal(t, []string{"the manifest"}, usage.Origins())
		assert.Equal(t, "detail", usage.Note())
		assert.Equal(t, "act", usage.Hint())
		assertSamePieces(t, result.err, usage)
	})
}

// notedNumber is a value whose validation fails with an error that supplies
// every piece.
type notedNumber int

func (n *notedNumber) UnmarshalText(text []byte) error {
	value, err := strconv.Atoi(string(text))
	if err != nil {
		return err
	}

	*n = notedNumber(value)

	return nil
}

func (n notedNumber) Validate(_ context.Context) error {
	return &devError{message: "size rejected", origins: []string{"the manifest"}, note: "detail", hint: "act"}
}

// assertSamePieces fails unless usage reports the same origins, note and hint
// as DiagnosticOf(err).
func assertSamePieces(t *testing.T, err error, usage *conga.UsageError) {
	t.Helper()

	resolved := conga.DiagnosticOf(err)

	assert.Equal(t, resolved.Origins(), usage.Origins())
	assert.Equal(t, resolved.Note(), usage.Note())
	assert.Equal(t, resolved.Hint(), usage.Hint())
}

type outputSubcommandDeploy struct{ noopRunner }

type outputSubcommandCLI struct {
	noopRunner

	Deploy conga.Command[outputSubcommandDeploy] `summary:"Deploy"`
}

type wrapPrefixCLI struct{}

func (*wrapPrefixCLI) Run(_ context.Context, _ *conga.Session) error {
	var size conga.ByteSize

	return fmt.Errorf("load profile: %w", size.UnmarshalText([]byte("5XB")))
}

type wrapSuffixCLI struct{}

func (*wrapSuffixCLI) Run(_ context.Context, _ *conga.Session) error {
	var size conga.ByteSize

	return fmt.Errorf("%w (attempt 3)", size.UnmarshalText([]byte("5XB")))
}

type wrapTransformCLI struct{}

func (*wrapTransformCLI) Run(_ context.Context, _ *conga.Session) error {
	var size conga.ByteSize

	inner := size.UnmarshalText([]byte("5XB"))

	return &devError{message: strings.ToUpper(inner.Error()), cause: inner}
}

func TestErrorOutput_Wrapping(t *testing.T) {
	t.Parallel()

	t.Run("a prefix wrap lands on line one", func(t *testing.T) {
		t.Parallel()

		app := conga.New[wrapPrefixCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, `load profile: unknown byte size unit "XB" in "5XB"`, result.err.Error())
		assert.Equal(
			t,
			"app: error: load profile: unknown byte size unit \"XB\" in \"5XB\"\n"+
				"  note: accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB\n",
			result.output,
		)
	})

	t.Run("a suffix wrap lands on line one", func(t *testing.T) {
		t.Parallel()

		app := conga.New[wrapSuffixCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, `unknown byte size unit "XB" in "5XB" (attempt 3)`, result.err.Error())
		assert.Equal(
			t,
			"app: error: unknown byte size unit \"XB\" in \"5XB\" (attempt 3)\n"+
				"  note: accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB\n",
			result.output,
		)
	})

	t.Run("a wrapper that transforms the text keeps the lines", func(t *testing.T) {
		t.Parallel()

		app := conga.New[wrapTransformCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, `UNKNOWN BYTE SIZE UNIT "XB" IN "5XB"`, result.err.Error())
		assert.Equal(
			t,
			"app: error: UNKNOWN BYTE SIZE UNIT \"XB\" IN \"5XB\"\n"+
				"  note: accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB\n",
			result.output,
		)
	})
}

type devWrapperAroundRunCLI struct{}

func (*devWrapperAroundRunCLI) Run(_ context.Context, _ *conga.Session) error {
	return &devError{message: "main: run failed", hint: "see the log", cause: errors.New("boom")}
}

func TestErrorOutput_DeveloperWrapperAroundRun(t *testing.T) {
	t.Parallel()

	app := conga.New[devWrapperAroundRunCLI]().Args([]string{})

	result := runClassification(t, app)

	assert.Equal(t, "main: run failed", result.err.Error())
	assert.Equal(t, "app: error: main: run failed\n  hint: see the log\n", result.output)
	assert.Equal(t, 1, result.exitCode)
}

type byteSizeRunCLI struct{}

func (*byteSizeRunCLI) Run(_ context.Context, _ *conga.Session) error {
	var size conga.ByteSize

	return size.UnmarshalText([]byte("5XB"))
}

func TestErrorOutput_Exit_RendersLikeARunError(t *testing.T) {
	t.Parallel()

	app := conga.New[byteSizeRunCLI]().Args([]string{})

	result := runClassification(t, app)

	assert.Equal(t, `unknown byte size unit "XB" in "5XB"`, result.err.Error())
	assert.Equal(t, 1, result.exitCode)
	assert.Equal(
		t,
		"app: error: unknown byte size unit \"XB\" in \"5XB\"\n"+
			"  note: accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB\n",
		result.output,
	)
	assert.Equal(t, "app: error: "+conga.DiagnosticOf(result.err).Render()+"\n", result.output)
}

type nilMemberError struct{ members []error }

func (e *nilMemberError) Error() string {
	texts := make([]string, 0, len(e.members))

	for _, member := range e.members {
		if member != nil {
			texts = append(texts, member.Error())
		}
	}

	return strings.Join(texts, "\n")
}

func (e *nilMemberError) Unwrap() []error { return e.members }

type quotaCLI struct {
	Quota conga.OptionalFlag[string] `name:"quota"`
}

func (c *quotaCLI) Run(_ context.Context, _ *conga.Session) error {
	var size conga.ByteSize

	return errors.Join(errors.New("cleanup failed"), size.UnmarshalText([]byte(c.Quota.Get())))
}

type joinedNestedCLI struct{}

func (*joinedNestedCLI) Run(_ context.Context, _ *conga.Session) error {
	return errors.Join(errors.Join(errors.New("first"), errors.New("second")), errors.New("third"))
}

type joinedMultilineMemberCLI struct{}

func (*joinedMultilineMemberCLI) Run(_ context.Context, _ *conga.Session) error {
	return errors.Join(errors.New("first line\nsecond line"), errors.New("other"))
}

type joinedTwoWrapsCLI struct{}

func (*joinedTwoWrapsCLI) Run(_ context.Context, _ *conga.Session) error {
	var size conga.ByteSize

	conga1 := size.UnmarshalText([]byte("5XB"))
	conga2 := size.UnmarshalText([]byte("5KB"))

	return fmt.Errorf("both: %w and %w", conga1, conga2)
}

type joinedWrappedCLI struct{}

func (*joinedWrappedCLI) Run(_ context.Context, _ *conga.Session) error {
	return fmt.Errorf("outer: %w", errors.Join(errors.New("first"), errors.New("second")))
}

type joinedNilMemberCLI struct{}

func (*joinedNilMemberCLI) Run(_ context.Context, _ *conga.Session) error {
	return &nilMemberError{members: []error{errors.New("first"), nil, errors.New("second")}}
}

type joinedRuntimeAndUsageCLI struct{}

func (*joinedRuntimeAndUsageCLI) Run(_ context.Context, session *conga.Session) error {
	return errors.Join(errors.New("runtime"), session.UsageErrorf("bad flag: %w", errors.New("invalid")))
}

type joinedCoderBeforeUsageCLI struct{}

func (*joinedCoderBeforeUsageCLI) Run(_ context.Context, session *conga.Session) error {
	return errors.Join(&exitCodeError{code: 75, message: "exit 75"}, session.UsageError("bad flag"))
}

type joinedUsageBeforeCoderCLI struct{}

func (*joinedUsageBeforeCoderCLI) Run(_ context.Context, session *conga.Session) error {
	return errors.Join(session.UsageError("bad flag"), &exitCodeError{code: 75, message: "exit 75"})
}

type joinedTwoCongaCLI struct{}

func (*joinedTwoCongaCLI) Run(_ context.Context, _ *conga.Session) error {
	var size conga.ByteSize

	conga1 := size.UnmarshalText([]byte("5XB"))
	conga2 := size.UnmarshalText([]byte("5KB"))

	return errors.Join(conga1, conga2)
}

func TestErrorOutput_JoinedErrors(t *testing.T) {
	t.Parallel()

	t.Run("an author error joined with a CONGA error", func(t *testing.T) {
		t.Parallel()

		app := conga.New[quotaCLI]().Args([]string{"--quota", "5KB"})

		result := runClassification(t, app)

		assert.Equal(t, "cleanup failed\nambiguous byte size unit \"KB\" in \"5KB\"", result.err.Error())
		assert.Equal(t, "app: error: cleanup failed\n"+
			"app: error: ambiguous byte size unit \"KB\" in \"5KB\"\n"+
			"  hint: use kB (1000) or KiB (1024)\n", result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("a nested join is flattened", func(t *testing.T) {
		t.Parallel()

		app := conga.New[joinedNestedCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "first\nsecond\nthird", result.err.Error())
		assert.Equal(t, "app: error: first\napp: error: second\napp: error: third\n", result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("an author member whose text spans lines is not split", func(t *testing.T) {
		t.Parallel()

		app := conga.New[joinedMultilineMemberCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "first line\nsecond line\nother", result.err.Error())
		assert.Equal(t, "app: error: first line\nsecond line\napp: error: other\n", result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("fmt.Errorf with two %w prints as one error", func(t *testing.T) {
		t.Parallel()

		app := conga.New[joinedTwoWrapsCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "both: unknown byte size unit \"XB\" in \"5XB\" and ambiguous byte size unit \"KB\" in \"5KB\"", result.err.Error())
		assert.Equal(
			t,
			"app: error: both: unknown byte size unit \"XB\" in \"5XB\" and ambiguous byte size unit \"KB\" in \"5KB\"\n"+
				"  note: accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB\n"+
				"  hint: use kB (1000) or KiB (1024)\n",
			result.output,
		)
		assert.Equal(t, 1, strings.Count(result.output, "app: error:"))
	})

	t.Run("a wrapped join prints as one error", func(t *testing.T) {
		t.Parallel()

		app := conga.New[joinedWrappedCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "outer: first\nsecond", result.err.Error())
		assert.Equal(t, "app: error: outer: first\nsecond\n", result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("a third-party join with a nil member skips it", func(t *testing.T) {
		t.Parallel()

		app := conga.New[joinedNilMemberCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "first\nsecond", result.err.Error())
		assert.Equal(t, "app: error: first\napp: error: second\n", result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("a runtime error joined with a usage error exits 2 with the usage block", func(t *testing.T) {
		t.Parallel()

		app := conga.New[joinedRuntimeAndUsageCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "runtime\nbad flag: invalid", result.err.Error())
		assert.Equal(t, 2, result.exitCode)
		assert.Equal(t, "app: error: runtime\napp: error: bad flag: invalid\n\nUsage:\n  app\n\nRun 'app --help' for more information.\n", result.output)
	})

	t.Run("an exit code error joined before a usage error exits with its code and no block", func(t *testing.T) {
		t.Parallel()

		app := conga.New[joinedCoderBeforeUsageCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "exit 75\nbad flag", result.err.Error())
		assert.Equal(t, 75, result.exitCode)
		assert.Equal(t, "app: error: exit 75\napp: error: bad flag\n", result.output)
		assert.NotContains(t, result.output, "Usage:")
	})

	t.Run("a usage error joined before an exit code error exits 2 with the usage block", func(t *testing.T) {
		t.Parallel()

		app := conga.New[joinedUsageBeforeCoderCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "bad flag\nexit 75", result.err.Error())
		assert.Equal(t, 2, result.exitCode)
		assert.Equal(t, "app: error: bad flag\napp: error: exit 75\n\nUsage:\n  app\n\nRun 'app --help' for more information.\n", result.output)
	})
}

func TestErrorOutput_JoinedErrors_Sequential(t *testing.T) {
	t.Run("a join of two CONGA errors prints each with its lines", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "1")

		app := conga.New[joinedTwoCongaCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "unknown byte size unit \"XB\" in \"5XB\"\nambiguous byte size unit \"KB\" in \"5KB\"", result.err.Error())
		assert.Equal(t, "app: \x1b[1;31merror:\x1b[0m unknown byte size unit \"XB\" in \"5XB\"\n"+
			"  \x1b[2mnote:\x1b[0m accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB\n"+
			"app: \x1b[1;31merror:\x1b[0m ambiguous byte size unit \"KB\" in \"5KB\"\n"+
			"  \x1b[1;36mhint:\x1b[0m use kB (1000) or KiB (1024)\n", result.output)
		assert.Equal(t, 1, result.exitCode)
	})
}

type colorErrorCLI struct{}

func (*colorErrorCLI) Run(_ context.Context, _ *conga.Session) error {
	var size conga.ByteSize

	inner := size.UnmarshalText([]byte("5XB"))

	return &devError{message: "failed", origins: []string{"the manifest"}, note: "detail", hint: "act", cause: inner}
}

func TestErrorOutput_Color(t *testing.T) {
	const coloredPlain = "app: \x1b[1;31merror:\x1b[0m failed\n" +
		"  \x1b[2mfrom:\x1b[0m the manifest\n" +
		"  \x1b[2mnote:\x1b[0m detail\n" +
		"  \x1b[1;36mhint:\x1b[0m act\n"

	const plain = "app: error: failed\n  from: the manifest\n  note: detail\n  hint: act\n"

	cases := []struct {
		name     string
		env      map[string]string
		expected string
	}{
		{name: "CONGA_COLOR forces color on a buffer", env: map[string]string{"CONGA_COLOR": "1"}, expected: coloredPlain},
		{name: "CONGA_COLOR outranks NO_COLOR", env: map[string]string{"CONGA_COLOR": "1", "NO_COLOR": "1"}, expected: coloredPlain},
		{name: "CONGA_COLOR outranks CLICOLOR 0", env: map[string]string{"CONGA_COLOR": "1", "CLICOLOR": "0"}, expected: coloredPlain},
		{name: "a buffer is not a terminal", env: map[string]string{}, expected: plain},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			for name, value := range testCase.env {
				t.Setenv(name, value)
			}

			app := conga.New[colorErrorCLI]().Args([]string{})

			result := runClassification(t, app)

			assert.Equal(t, "failed", result.err.Error())
			assert.Equal(t, testCase.expected, result.output)
			assert.Equal(t, 1, result.exitCode)
		})
	}
}

type rawHookErrorCLI struct {
	hookErr *devError
}

func (c *rawHookErrorCLI) Run(_ context.Context, _ *conga.Session) error {
	c.hookErr = &devError{message: "hook failed", hint: "fix it"}

	return c.hookErr
}

type rawExitCoderCLI struct{}

func (*rawExitCoderCLI) Run(_ context.Context, _ *conga.Session) error {
	return &exitCodeError{code: 75, message: "exit 75"}
}

type rawHintedCLI struct{}

func (*rawHintedCLI) Run(_ context.Context, _ *conga.Session) error {
	return &devHintOnlyError{hint: "retry later"}
}

type nestedRunCLI struct {
	innerErr error
}

func (c *nestedRunCLI) Run(ctx context.Context, _ *conga.Session) error {
	c.innerErr = conga.New[outputCLI]().Args([]string{"--level", "mid"}).RunContext(ctx)

	return c.innerErr
}

func TestError_RunReturnsRawError(t *testing.T) {
	t.Parallel()

	t.Run("a hook's error is returned as is so == and type switches match", func(t *testing.T) {
		t.Parallel()

		cli := new(rawHookErrorCLI)
		app := conga.New(cli).Args([]string{})

		err := app.RunContext(t.Context())

		assertx.Same(t, cli.hookErr, err)

		typed := assertx.TypeAs[*devError](t, err)
		assert.Equal(t, cli.hookErr, typed)
		assert.Equal(t, "hook failed", err.Error())
	})

	t.Run("a prepare error is returned directly as *UsageError", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outputCLI]().Args([]string{"--nope"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `unknown flag "--nope"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `did you mean "--mode"?`, errlines.Hint(err))
		assertx.TypeAs[*conga.UsageError](t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
	})

	t.Run("a dotenv load failure is returned directly", func(t *testing.T) {
		t.Parallel()

		missing := filepath.Join(t.TempDir(), "missing.env")

		app := conga.New[outputCLI]().Dotenv(missing).Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, fmt.Sprintf(".env file %q does not exist", missing), err.Error())
	})

	t.Run("a dotenv parse failure exits 1 without a usage block", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "broken.env")

		assert.NoError(t, os.WriteFile(path, []byte("BROKEN LINE\n"), 0o600))

		app := conga.New[outputCLI]().Dotenv(path).Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, fmt.Sprintf(".env file %q, line 1: missing '=' in statement", path), err.Error())
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", app.UsageBlock(err))
	})

	t.Run("a completion invocation failure is returned directly", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outputCLI]().
			EnableCompletion().
			Stdout(failingWriter{}).
			Args([]string{"__complete", "bash", ""})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "internal completion failure: disk full", err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
	})

	t.Run("success is an untyped nil", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outputCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertx.Nil(t, err)
	})

	t.Run("the exit code works directly", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outputCLI]().Args([]string{"--level", "mid"})

		err := app.RunContext(t.Context())

		assert.Equal(t, `invalid value "mid" for flag --level`, err.Error())
		assert.Equal(t, 2, app.ExitCode(err))

		coder := assertx.ErrorAs[conga.ExitCoder](t, err)
		assert.Equal(t, 2, coder.ExitCode())
	})

	t.Run("a developer error with an exit code decides the code", func(t *testing.T) {
		t.Parallel()

		app := conga.New[rawExitCoderCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "exit 75", result.err.Error())
		assert.Equal(t, 75, app.ExitCode(result.err))
		assert.Equal(t, 75, result.exitCode)
	})

	t.Run("DiagnosticOf agrees with Exit", func(t *testing.T) {
		t.Parallel()

		app := conga.New[rawHintedCLI]().Args([]string{})

		result := runClassification(t, app)

		resolved := conga.DiagnosticOf(result.err)

		assert.Equal(t, "dev failure", result.err.Error())
		assert.Equal(t, "retry later", resolved.Hint())
		assert.Equal(t, "app: error: dev failure\n  hint: retry later\n", result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("a nested run returns the inner error unchanged", func(t *testing.T) {
		t.Parallel()

		cli := new(nestedRunCLI)
		app := conga.New(cli).Args([]string{})

		err := app.RunContext(t.Context())

		assertx.Same(t, cli.innerErr, err)
		assert.Equal(t, `invalid value "mid" for flag --level`, err.Error())
	})
}

// finallyCLI records the error its Finally hook receives.
type finallyCLI struct {
	hookErr  error
	received error
}

func (c *finallyCLI) Run(_ context.Context, _ *conga.Session) error {
	c.hookErr = errors.New("run failed")

	return c.hookErr
}

func (c *finallyCLI) Finally(_ context.Context, _ *conga.Session, err error) error {
	c.received = err

	return nil
}

func TestError_RunAndFinallySeeTheSameError(t *testing.T) {
	t.Parallel()

	cli := new(finallyCLI)
	app := conga.New(cli).Args([]string{})

	err := app.RunContext(t.Context())

	assertx.Same(t, cli.hookErr, err)
	assertx.Same(t, err, cli.received)
	assert.Equal(t, "run failed", cli.received.Error())
}

type diagnosticWrappedEnvCLI struct{}

func (*diagnosticWrappedEnvCLI) Run(ctx context.Context, _ *conga.Session) error {
	err := conga.New[outputCLI]().Args([]string{}).RunContext(ctx)

	return &devError{message: "startup: " + err.Error(), hint: "check TOOL_TIMEOUT", cause: err}
}

//nolint:paralleltest // subtests mutate the process environment with t.Setenv
func TestDiagnosticOf_FormattingAndRender(t *testing.T) {
	t.Setenv("TOOL_TIMEOUT", "30")

	app := conga.New[outputCLI]().Args([]string{})

	err := app.RunContext(t.Context())
	resolved := conga.DiagnosticOf(err)

	line := `invalid duration "30" for flag --timeout`
	rendered := line + "\n" +
		"  from: environment variable TOOL_TIMEOUT\n" +
		"  note: accepted units: ns, us (or µs), ms, s, m, h"

	t.Run("%v and %s print line one", func(t *testing.T) {
		assert.Equal(t, line, fmt.Sprintf("%v", resolved))
		assert.Equal(t, line, fmt.Sprintf("%s", resolved))
	})

	t.Run("Render and %+v print line one and the lines, plain", func(t *testing.T) {
		assert.Equal(t, rendered, resolved.Render())
		assert.Equal(t, rendered, fmt.Sprintf("%+v", resolved))
	})

	t.Run("%q quotes line one", func(t *testing.T) {
		assert.Equal(t, fmt.Sprintf("%q", line), fmt.Sprintf("%q", resolved))
	})

	t.Run("width, precision, padding, and # format line one", func(t *testing.T) {
		assert.Equal(t, line[:10], fmt.Sprintf("%.10s", resolved))
		assert.Equal(t, fmt.Sprintf("%50s", line), fmt.Sprintf("%50s", resolved))
		assert.Equal(t, fmt.Sprintf("%-50v", line), fmt.Sprintf("%-50v", resolved))
		assert.Equal(t, fmt.Sprintf("%#v", line), fmt.Sprintf("%#v", resolved))
	})

	t.Run("wrapped CONGA error keeps outer text and outer hint", func(t *testing.T) {
		wrappedApp := conga.New[diagnosticWrappedEnvCLI]().Args([]string{})

		result := runClassification(t, wrappedApp)
		outerResolved := conga.DiagnosticOf(result.err)

		assert.Equal(t, "startup: "+line, outerResolved.Message())
		assert.Equal(t, []string{"environment variable TOOL_TIMEOUT"}, outerResolved.Origins())
		assert.Equal(t, "accepted units: ns, us (or µs), ms, s, m, h", outerResolved.Note())
		assert.Equal(t, "check TOOL_TIMEOUT", outerResolved.Hint())
		assert.Equal(t, "startup: "+line+"\n"+
			"  from: environment variable TOOL_TIMEOUT\n"+
			"  note: accepted units: ns, us (or µs), ms, s, m, h\n"+
			"  hint: check TOOL_TIMEOUT", outerResolved.Render())
		assert.Equal(t, "app: error: startup: "+line+"\n"+
			"  from: environment variable TOOL_TIMEOUT\n"+
			"  note: accepted units: ns, us (or µs), ms, s, m, h\n"+
			"  hint: check TOOL_TIMEOUT\n", result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("zero Diagnostic from DiagnosticOf(nil) is safe", func(t *testing.T) {
		zero := conga.DiagnosticOf(nil)

		assert.Equal(t, "", zero.Message())
		assert.Zero(t, zero.Origins())
		assert.Equal(t, "", zero.Note())
		assert.Equal(t, "", zero.Hint())
		assert.Zero(t, zero.Members())
		assert.Equal(t, "", zero.Render())
		assert.Equal(t, "", fmt.Sprintf("%+v", zero))
		assert.Equal(t, "", fmt.Sprintf("%v", zero))

		jsonBytes, jsonErr := json.Marshal(zero)
		assert.NoError(t, jsonErr)
		assert.Equal(t, "null", string(jsonBytes))

		textBytes, textErr := zero.MarshalText()
		assert.NoError(t, textErr)
		assert.Equal(t, "", string(textBytes))
	})
}

func TestDiagnosticOf_Marshalers(t *testing.T) {
	t.Parallel()

	var size conga.ByteSize

	conga1 := size.UnmarshalText([]byte("5XB"))

	marshal := func(t *testing.T, err error) (string, string) {
		t.Helper()

		resolved := conga.DiagnosticOf(err)

		jsonBytes, jsonErr := json.Marshal(resolved)
		assert.NoError(t, jsonErr)

		textBytes, textErr := resolved.MarshalText()
		assert.NoError(t, textErr)

		return string(jsonBytes), string(textBytes)
	}

	t.Run("a single error", func(t *testing.T) {
		t.Parallel()

		jsonText, plainText := marshal(t, conga1)

		assert.Equal(t, `{"error":"unknown byte size unit \"XB\" in \"5XB\"","note":"accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB"}`, jsonText)
		assert.Equal(t, `unknown byte size unit "XB" in "5XB" (note: accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB)`, plainText)
	})

	t.Run("origins, a note and a hint", func(t *testing.T) {
		t.Parallel()

		jsonText, plainText := marshal(t, &devError{message: "failed", origins: []string{"a", "b"}, note: "n", hint: "h"})

		assert.Equal(t, `{"error":"failed","from":["a","b"],"note":"n","hint":"h"}`, jsonText)
		assert.Equal(t, "failed (from: a; b; note: n; hint: h)", plainText)
	})

	t.Run("a join keeps the first member as the object and the rest under more", func(t *testing.T) {
		t.Parallel()

		jsonText, plainText := marshal(t, errors.Join(&devError{message: "first", hint: "h1"}, &devError{message: "second", note: "n2"}))

		assert.Equal(t, `{"error":"first","hint":"h1","more":[{"error":"second","note":"n2"}]}`, jsonText)
		assert.Equal(t, "first (hint: h1) | second (note: n2)", plainText)
	})

	t.Run("a message with nothing after it has no brackets", func(t *testing.T) {
		t.Parallel()

		jsonText, plainText := marshal(t, errors.New("plain"))

		assert.Equal(t, `{"error":"plain"}`, jsonText)
		assert.Equal(t, "plain", plainText)
	})

	t.Run("an empty message keeps the error key", func(t *testing.T) {
		t.Parallel()

		jsonText, plainText := marshal(t, &devError{message: "", hint: "ignored"})

		assert.Equal(t, `{"error":""}`, jsonText)
		assert.Equal(t, "", plainText)
	})
}

type slogSingleErrorCLI struct{}

func (*slogSingleErrorCLI) Run(_ context.Context, _ *conga.Session) error {
	return &devError{message: "failed", origins: []string{"the manifest"}, hint: "act"}
}

type slogJoinedErrorCLI struct{}

func (*slogJoinedErrorCLI) Run(_ context.Context, _ *conga.Session) error {
	return errors.Join(
		&devError{message: "first", hint: "act"},
		&devError{message: "second", note: "detail"},
	)
}

func TestDiagnosticOf_Slog(t *testing.T) {
	t.Parallel()

	app := conga.New[slogSingleErrorCLI]().Args([]string{})

	err := app.RunContext(t.Context())

	t.Run("the JSON handler records an object", func(t *testing.T) {
		t.Parallel()

		line := slogLine(err, slogJSON)

		assert.Equal(t, `{"level":"ERROR","msg":"run failed","err":{"error":"failed","from":["the manifest"],"hint":"act"}}`+"\n", line)
	})

	t.Run("the text handler records a line", func(t *testing.T) {
		t.Parallel()

		line := slogLine(err, slogText)

		assert.Equal(t, `level=ERROR msg="run failed" err="failed (from: the manifest; hint: act)"`+"\n", line)
	})

	t.Run("a developer-wrapped error keeps its pieces in both handlers", func(t *testing.T) {
		t.Parallel()

		wrapped := fmt.Errorf("main: %w", err)

		assert.Equal(t, `{"level":"ERROR","msg":"run failed","err":{"error":"main: failed","from":["the manifest"],"hint":"act"}}`+"\n", slogLine(wrapped, slogJSON))
		assert.Equal(t, `level=ERROR msg="run failed" err="main: failed (from: the manifest; hint: act)"`+"\n", slogLine(wrapped, slogText))
	})

	t.Run("a join records its members in both handlers", func(t *testing.T) {
		t.Parallel()

		joinApp := conga.New[slogJoinedErrorCLI]().Args([]string{})

		joined := joinApp.RunContext(t.Context())

		assert.Equal(t, `{"level":"ERROR","msg":"run failed","err":{"error":"first","hint":"act","more":[{"error":"second","note":"detail"}]}}`+"\n", slogLine(joined, slogJSON))
		assert.Equal(t, `level=ERROR msg="run failed" err="first (hint: act) | second (note: detail)"`+"\n", slogLine(joined, slogText))
	})
}

// slogFormat selects the slog handler slogLine logs through.
type slogFormat int

const (
	slogJSON slogFormat = iota
	slogText
)

// slogLine logs the Diagnostic of err through the chosen handler without a
// timestamp and returns the line it wrote.
func slogLine(err error, format slogFormat) string {
	var buffer bytes.Buffer

	options := &slog.HandlerOptions{ReplaceAttr: dropTime}

	var handler slog.Handler = slog.NewTextHandler(&buffer, options)
	if format == slogJSON {
		handler = slog.NewJSONHandler(&buffer, options)
	}

	slog.New(handler).Error("run failed", "err", conga.DiagnosticOf(err))

	return buffer.String()
}

// dropTime removes the timestamp so the handler output is stable.
func dropTime(_ []string, attr slog.Attr) slog.Attr {
	if attr.Key == slog.TimeKey {
		return slog.Attr{}
	}

	return attr
}

type diagnosticPiecesCLI struct{}

func (*diagnosticPiecesCLI) Run(_ context.Context, _ *conga.Session) error {
	return &devError{message: "failed", origins: []string{"a"}, note: "n", hint: "h"}
}

func TestDiagnosticOf_ReportsPiecesAndMembers(t *testing.T) {
	t.Parallel()

	app := conga.New[diagnosticPiecesCLI]().Args([]string{})

	err := app.RunContext(t.Context())

	resolved := conga.DiagnosticOf(err)

	assert.Equal(t, "failed", err.Error())
	assert.Equal(t, []string{"a"}, resolved.Origins())
	assert.Equal(t, "n", resolved.Note())
	assert.Equal(t, "h", resolved.Hint())
	assertx.Len(t, resolved.Members(), 1)
	assert.Equal(t, "failed", resolved.Members()[0].Message())
	assert.Equal(t, 1, app.ExitCode(err))
}

// configFlagCLI declares a config file flag on an app with no decoder.
type configFlagCLI struct {
	noopRunner

	Config conga.ConfigFile `name:"config"`
}

// innerJoinCLI fails Validate with a join of two developer errors.
type innerJoinCLI struct{}

func (*innerJoinCLI) Validate(_ context.Context, _ *conga.Session) error {
	return errors.Join(
		&devError{message: "first inner", origins: []string{"origin a"}, note: "note a"},
		&devError{message: "second inner", hint: "hint b"},
	)
}

func (*innerJoinCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

// outerNestedRunCLI runs innerJoinCLI from Run and adds an outer Finally
// failure.
type outerNestedRunCLI struct{}

func (*outerNestedRunCLI) Run(ctx context.Context, _ *conga.Session) error {
	return conga.New[innerJoinCLI]().
		Args([]string{}).
		RunContext(ctx)
}

func (*outerNestedRunCLI) Finally(_ context.Context, _ *conga.Session, _ error) error {
	return &devError{message: "outer finally failed", hint: "outer hint"}
}

// joinedNestedRunCLI joins an inner run's join with an outer error.
type joinedNestedRunCLI struct{}

func (*joinedNestedRunCLI) Run(ctx context.Context, _ *conga.Session) error {
	innerErr := conga.New[innerJoinCLI]().
		Args([]string{}).
		RunContext(ctx)

	return errors.Join(innerErr, &devError{message: "close failed", hint: "hint c"})
}

func TestError_NestedJoinFlattens(t *testing.T) {
	t.Parallel()

	t.Run("errors.Join with a nested run's join", func(t *testing.T) {
		t.Parallel()

		app := conga.New[joinedNestedRunCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Equal(t, "first inner\nsecond inner\nclose failed", result.err.Error())
		assert.Equal(t, "app: error: first inner\n"+
			"  from: origin a\n"+
			"  note: note a\n"+
			"app: error: second inner\n"+
			"  hint: hint b\n"+
			"app: error: close failed\n"+
			"  hint: hint c\n", result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("an outer Finally failure suppressed alongside an inner run's join", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[outerNestedRunCLI]().
			Name("app").
			Args([]string{}).
			Stderr(&buffer).
			ExitFunc(func(int) {})

		err := app.RunContext(t.Context())
		app.Exit(err)

		resolved := conga.DiagnosticOf(err)

		jsonBytes, jsonErr := json.Marshal(resolved)
		assert.NoError(t, jsonErr)

		textBytes, textErr := resolved.MarshalText()
		assert.NoError(t, textErr)

		assert.Equal(t, "app: error: first inner\n"+
			"  from: origin a\n"+
			"  note: note a\n"+
			"app: error: second inner\n"+
			"  hint: hint b\n"+
			"app: error: outer finally failed\n"+
			"  hint: outer hint\n", buffer.String())
		assert.Equal(t, "first inner\n  from: origin a\n  note: note a\nsecond inner\n  hint: hint b\nouter finally failed\n  hint: outer hint", resolved.Render())
		assert.Equal(t, resolved.Render(), fmt.Sprintf("%+v", resolved))
		assert.Equal(t, `{"error":"first inner","from":["origin a"],"note":"note a","more":[{"error":"second inner","hint":"hint b"},{"error":"outer finally failed","hint":"outer hint"}]}`, string(jsonBytes))
		assert.Equal(t, "first inner (from: origin a; note: note a) | second inner (hint: hint b) | outer finally failed (hint: outer hint)", string(textBytes))

		members := resolved.Members()
		assertx.Len(t, members, 3)
		assert.Equal(t, "first inner", members[0].Message())
		assert.Equal(t, []string{"origin a"}, members[0].Origins())
		assert.Equal(t, "note a", members[0].Note())
		assert.Equal(t, "second inner", members[1].Message())
		assert.Equal(t, "hint b", members[1].Hint())
		assert.Equal(t, "outer finally failed", members[2].Message())
		assert.Equal(t, "outer hint", members[2].Hint())
	})
}

type emptyMessageWithPiecesCLI struct{}

func (*emptyMessageWithPiecesCLI) Run(_ context.Context, _ *conga.Session) error {
	return &devError{message: "", origins: []string{"o"}, note: "n", hint: "h"}
}

type emptyMessageUsageErrorfCLI struct {
	Limit conga.OptionalFlag[string] `name:"limit"`
}

func (*emptyMessageUsageErrorfCLI) Validate(_ context.Context, session *conga.Session) error {
	return session.UsageErrorf("not logged in: %w", &devError{message: "", hint: "run login"})
}

func (*emptyMessageUsageErrorfCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

type emptyMessageWrappedUsageErrorfCLI struct {
	Limit conga.OptionalFlag[string] `name:"limit"`
}

func (*emptyMessageWrappedUsageErrorfCLI) Validate(_ context.Context, session *conga.Session) error {
	return fmt.Errorf("startup: %w", session.UsageErrorf("not logged in: %w", &devError{message: "", hint: "run login"}))
}

func (*emptyMessageWrappedUsageErrorfCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

type emptyMessageHintedCLI struct{}

func (*emptyMessageHintedCLI) Run(_ context.Context, _ *conga.Session) error {
	return &devError{message: "", hint: "ignored"}
}

type emptyMessageSessionUsageCLI struct {
	Limit conga.OptionalFlag[string] `name:"limit"`
}

func (*emptyMessageSessionUsageCLI) Validate(_ context.Context, session *conga.Session) error {
	return session.UsageError("")
}

func (*emptyMessageSessionUsageCLI) Run(_ context.Context, _ *conga.Session) error { return nil }

type emptyMessageLeadingJoinCLI struct{}

func (*emptyMessageLeadingJoinCLI) Run(_ context.Context, _ *conga.Session) error {
	return errors.Join(
		&devError{message: "", origins: []string{"ignored"}, note: "ignored", hint: "ignored"},
		&devError{message: "real", origins: []string{"real origin"}, note: "real note", hint: "real hint"},
	)
}

func TestError_EmptyMessageConsistency(t *testing.T) {
	t.Parallel()

	t.Run("a single empty-message error reports no pieces through DiagnosticOf", func(t *testing.T) {
		t.Parallel()

		app := conga.New[emptyMessageWithPiecesCLI]().Args([]string{})

		result := runClassification(t, app)

		resolved := conga.DiagnosticOf(result.err)

		assert.Error(t, result.err)
		assert.Equal(t, "", result.err.Error())
		assert.Equal(t, "", result.output)
		assert.Zero(t, resolved.Origins())
		assert.Equal(t, "", resolved.Note())
		assert.Equal(t, "", resolved.Hint())
		assert.Zero(t, resolved.Members())
		assert.Equal(t, "", resolved.Render())
		assert.Equal(t, "", fmt.Sprintf("%+v", resolved))
	})

	t.Run("UsageErrorf wrapping an empty-message error keeps its pieces", func(t *testing.T) {
		t.Parallel()

		t.Run("UsageErrorf", func(t *testing.T) {
			t.Parallel()

			app := conga.New[emptyMessageUsageErrorfCLI]().Args([]string{})

			result := runClassification(t, app)

			usage := assertx.ErrorAs[*conga.UsageError](t, result.err)
			hinter := assertx.ErrorAs[conga.Hinter](t, result.err)

			assert.Equal(t, "not logged in: ", result.err.Error())
			assert.Equal(t, "run login", usage.Hint())
			assert.Equal(t, "run login", hinter.Hint())
			assert.Equal(t, "run login", conga.DiagnosticOf(result.err).Hint())
			assert.Equal(t, "app: error: not logged in: \n  hint: run login\n\nUsage:\n  app [flags]\n\nRun 'app --help' for more information.\n", result.output)
			assert.Equal(t, 2, result.exitCode)
		})

		t.Run("UsageErrorf in fmt.Errorf", func(t *testing.T) {
			t.Parallel()

			app := conga.New[emptyMessageWrappedUsageErrorfCLI]().Args([]string{})

			result := runClassification(t, app)

			usage := assertx.ErrorAs[*conga.UsageError](t, result.err)
			hinter := assertx.ErrorAs[conga.Hinter](t, result.err)

			assert.Equal(t, "startup: not logged in: ", result.err.Error())
			assert.Equal(t, "run login", usage.Hint())
			assert.Equal(t, "run login", hinter.Hint())
			assert.Equal(t, "run login", conga.DiagnosticOf(result.err).Hint())
			assert.Equal(t, 2, result.exitCode)
		})
	})

	t.Run("a single empty-message error prints nothing and exits 1", func(t *testing.T) {
		t.Parallel()

		app := conga.New[emptyMessageHintedCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "", result.err.Error())
		assert.Equal(t, "", result.output)
		assert.Equal(t, 1, result.exitCode)
	})

	t.Run("session.UsageError with an empty message prints the usage block only", func(t *testing.T) {
		t.Parallel()

		app := conga.New[emptyMessageSessionUsageCLI]().Args([]string{})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assert.Equal(t, "", result.err.Error())
		assert.Equal(t, "", conga.DiagnosticOf(result.err).Message())
		assert.Zero(t, conga.DiagnosticOf(result.err).Members())
		assert.Equal(t, "Usage:\n  app [flags]\n\nRun 'app --help' for more information.\n", result.output)
		assert.Equal(t, 2, result.exitCode)
	})

	t.Run("a join with a leading empty-message member uses the first non-empty member", func(t *testing.T) {
		t.Parallel()

		app := conga.New[emptyMessageLeadingJoinCLI]().Args([]string{})

		result := runClassification(t, app)

		resolved := conga.DiagnosticOf(result.err)

		jsonBytes, jsonErr := json.Marshal(resolved)
		assert.NoError(t, jsonErr)

		textBytes, textErr := resolved.MarshalText()
		assert.NoError(t, textErr)

		assert.Equal(t, "\nreal", result.err.Error())
		assert.Equal(t, "app: error: real\n  from: real origin\n  note: real note\n  hint: real hint\n", result.output)
		assert.Equal(t, []string{"real origin"}, resolved.Origins())
		assert.Equal(t, "real note", resolved.Note())
		assert.Equal(t, "real hint", resolved.Hint())
		assertx.Len(t, resolved.Members(), 1)
		assert.Equal(t, "real", resolved.Members()[0].Message())
		assert.Equal(t, "real\n  from: real origin\n  note: real note\n  hint: real hint", resolved.Render())
		assert.Equal(t, resolved.Render(), fmt.Sprintf("%+v", resolved))
		assert.Equal(t, `{"error":"real","from":["real origin"],"note":"real note","hint":"real hint"}`, string(jsonBytes))
		assert.Equal(t, "real (from: real origin; note: real note; hint: real hint)", string(textBytes))
	})
}

// emptyHintWrapperError is a third-party-style wrapper whose Hint is empty.
type emptyHintWrapperError struct{ cause error }

func (e *emptyHintWrapperError) Error() string { return "wrapped: " + e.cause.Error() }
func (e *emptyHintWrapperError) Hint() string  { return "" }
func (e *emptyHintWrapperError) Unwrap() error { return e.cause }

func assertDiagnosticShape[T any](t *testing.T, app *conga.App[T], message string, origins []string, note string, hint string, memberCount int) {
	t.Helper()

	var buffer bytes.Buffer

	app.Name("app").
		UsageOnError(conga.UsageSilence).
		Stderr(&buffer).
		ExitFunc(func(int) {})

	err := app.RunContext(t.Context())
	app.Exit(err)

	diagnostic := conga.DiagnosticOf(err)

	assert.Equal(t, message, diagnostic.Message())
	assert.Equal(t, origins, diagnostic.Origins())
	assert.Equal(t, note, diagnostic.Note())
	assert.Equal(t, hint, diagnostic.Hint())
	assertx.Len(t, diagnostic.Members(), memberCount)
	assert.Equal(t, diagnostic.Render(), fmt.Sprintf("%+v", diagnostic))

	// Render is App.Exit's output without each member's prefix, the
	// trailing newline and any usage block.
	if err != nil {
		unprefixed := strings.ReplaceAll(buffer.String(), "app: error: ", "")

		assert.Equal(t, diagnostic.Render(), strings.TrimSuffix(unprefixed, "\n"))
	}
}

const diagnosticShapeLine = `invalid duration "30" for flag --timeout`

type shapeDevHintOverrideCLI struct{}

func (*shapeDevHintOverrideCLI) Run(ctx context.Context, _ *conga.Session) error {
	typoErr := conga.New[outputCLI]().Args([]string{"--timout", "30s"}).RunContext(ctx)

	return &devError{message: "startup failed", hint: "check the flag name", cause: typoErr}
}

type shapeDevHintOnlyCLI struct{}

func (*shapeDevHintOnlyCLI) Run(_ context.Context, _ *conga.Session) error {
	return &devHintOnlyError{hint: "act"}
}

type shapeEmptyHintWrapperCLI struct{}

func (*shapeEmptyHintWrapperCLI) Run(_ context.Context, _ *conga.Session) error {
	return &emptyHintWrapperError{cause: &devHintOnlyError{hint: "act"}}
}

type shapeJoinCLI struct{}

func (*shapeJoinCLI) Run(_ context.Context, _ *conga.Session) error {
	first := &devError{message: "first", origins: []string{"a"}, note: "n1", hint: "h1"}
	second := &devError{message: "second", hint: "h2"}

	return errors.Join(first, second)
}

type shapeJoinLeadingEmptyCLI struct{}

func (*shapeJoinLeadingEmptyCLI) Run(_ context.Context, _ *conga.Session) error {
	first := &devError{message: "first", origins: []string{"a"}, note: "n1", hint: "h1"}

	return errors.Join(&devError{message: "", hint: "ignored"}, first)
}

type shapeTwoWrapsCLI struct{}

func (*shapeTwoWrapsCLI) Run(_ context.Context, _ *conga.Session) error {
	first := &devError{message: "first", origins: []string{"a"}, note: "n1", hint: "h1"}
	second := &devError{message: "second", hint: "h2"}

	return fmt.Errorf("%w and %w", first, second)
}

type shapeSingleEmptyCLI struct{}

func (*shapeSingleEmptyCLI) Run(_ context.Context, _ *conga.Session) error {
	return &devError{message: "", hint: "ignored"}
}

type shapeWrappedEnvCLI struct{}

func (*shapeWrappedEnvCLI) Run(ctx context.Context, _ *conga.Session) error {
	congaErr := conga.New[outputCLI]().Args([]string{}).RunContext(ctx)

	return fmt.Errorf("startup: %w", congaErr)
}

type shapeDevWrapperEnvCLI struct{}

func (*shapeDevWrapperEnvCLI) Run(ctx context.Context, _ *conga.Session) error {
	congaErr := conga.New[outputCLI]().Args([]string{}).RunContext(ctx)

	return &devError{message: "startup failed", hint: "check TOOL_TIMEOUT", cause: congaErr}
}

func TestDiagnosticOf_Shapes(t *testing.T) {
	t.Parallel()

	t.Run("a CONGA error with its own hint", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outputCLI]().Args([]string{"--timout", "30s"})

		assertDiagnosticShape(t, app, `unknown flag "--timout"`, nil, "", `did you mean "--timeout"?`, 1)
	})

	t.Run("a developer wrapper with its own hint wins over a CONGA hint", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeDevHintOverrideCLI]().Args([]string{})

		assertDiagnosticShape(t, app, "startup failed", nil, "", "check the flag name", 1)
	})

	t.Run("a developer type implementing only Hinter", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeDevHintOnlyCLI]().Args([]string{})

		assertDiagnosticShape(t, app, "dev failure", nil, "", "act", 1)
	})

	t.Run("a wrapper whose Hint is empty", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeEmptyHintWrapperCLI]().Args([]string{})

		assertDiagnosticShape(t, app, "wrapped: dev failure", nil, "", "act", 1)
	})

	t.Run("a join", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeJoinCLI]().Args([]string{})

		assertDiagnosticShape(t, app, "first\nsecond", []string{"a"}, "n1", "h1", 2)
	})

	t.Run("a join with a leading empty-message member", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeJoinLeadingEmptyCLI]().Args([]string{})

		assertDiagnosticShape(t, app, "\nfirst", []string{"a"}, "n1", "h1", 1)
	})

	t.Run("fmt.Errorf with two %w is one member", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeTwoWrapsCLI]().Args([]string{})

		assertDiagnosticShape(t, app, "first and second", []string{"a"}, "n1", "h1", 1)
	})

	t.Run("a single empty-message error", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeSingleEmptyCLI]().Args([]string{})

		assertDiagnosticShape(t, app, "", nil, "", "", 0)
	})

	t.Run("nil", func(t *testing.T) {
		t.Parallel()

		app := conga.New[noopRunner]().Args([]string{})

		assertDiagnosticShape(t, app, "", nil, "", "", 0)
	})
}

//nolint:paralleltest // the parent sets TOOL_TIMEOUT and the subtests consume the env-derived error
func TestDiagnosticOf_Shapes_Sequential(t *testing.T) {
	t.Setenv("TOOL_TIMEOUT", "30")

	line := diagnosticShapeLine
	timeoutOrigin := []string{"environment variable TOOL_TIMEOUT"}
	timeoutNote := "accepted units: ns, us (or µs), ms, s, m, h"

	t.Run("a CONGA error", func(t *testing.T) {
		app := conga.New[outputCLI]().Args([]string{})

		assertDiagnosticShape(t, app, line, timeoutOrigin, timeoutNote, "", 1)
	})

	t.Run("a CONGA error under fmt.Errorf", func(t *testing.T) {
		app := conga.New[shapeWrappedEnvCLI]().Args([]string{})

		assertDiagnosticShape(t, app, "startup: "+line, timeoutOrigin, timeoutNote, "", 1)
	})

	t.Run("a developer wrapper with its own hint wins", func(t *testing.T) {
		app := conga.New[shapeDevWrapperEnvCLI]().Args([]string{})

		assertDiagnosticShape(t, app, "startup failed", timeoutOrigin, timeoutNote, "check TOOL_TIMEOUT", 1)
	})
}

func TestDiagnosticOf_FormatVerbs(t *testing.T) {
	t.Parallel()

	diagnostic := conga.DiagnosticOf(&devError{message: "failed", hint: "act"})

	assert.Equal(t, "failed", fmt.Sprintf("%v", diagnostic))
	assert.Equal(t, "failed\n  hint: act", fmt.Sprintf("%+v", diagnostic))
	assert.Equal(t, `"failed"`, fmt.Sprintf("%q", diagnostic))
	assert.Equal(t, "  failed", fmt.Sprintf("%8s", diagnostic))
	assert.Equal(t, "fai", fmt.Sprintf("%.3s", diagnostic))
	assert.Equal(t, `"failed"`, fmt.Sprintf("%#v", diagnostic))
}

// hintedNumber is a value whose validation fails with a hint and no other
// piece.
type hintedNumber int

func (n *hintedNumber) UnmarshalText(text []byte) error {
	value, err := strconv.Atoi(string(text))
	if err != nil {
		return err
	}

	*n = hintedNumber(value)

	return nil
}

func (n hintedNumber) Validate(_ context.Context) error {
	return &devHintOnlyError{hint: "pick another"}
}

type causeHintedCLI struct {
	noopRunner

	Size conga.OptionalFlag[hintedNumber] `config:"size" default:"3" env:"TOOL_SIZE" name:"size"`
}

type causeLimitCLI struct {
	noopRunner

	Limit conga.OptionalFlag[conga.ByteSize] `config:"limit" default:"5XB" env:"TOOL_LIMIT" name:"limit"`
}

const causeUnitNote = "accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB"

func assertCauseDiagnostic(t *testing.T, err error, output string, exitCode int, wantLines string, wantNote string, wantHint string) {
	t.Helper()

	assert.Equal(t, wantLines, output)
	assert.Equal(t, 1, exitCode)
	assertx.NotErrorAs[*conga.UsageError](t, err)

	diagnostic := conga.DiagnosticOf(err)

	assert.Equal(t, wantNote, diagnostic.Note())
	assert.Equal(t, wantHint, diagnostic.Hint())

	noter := assertx.ErrorAs[conga.Noter](t, err)
	assert.Equal(t, wantNote, noter.Note())

	hinter := assertx.ErrorAs[conga.Hinter](t, err)
	assert.Equal(t, wantHint, hinter.Hint())

	originer := assertx.ErrorAs[conga.Originer](t, err)
	assert.Equal(t, diagnostic.Origins(), originer.Origins())
}

func assertCauseSurfaces[T any](t *testing.T, app *conga.App[T], wantLines string, wantNote string, wantHint string) {
	t.Helper()

	result := runClassification(t, app)

	assertCauseDiagnostic(t, result.err, result.output, result.exitCode, wantLines, wantNote, wantHint)
}

func TestErrorOutput_CausePiecesShowThrough(t *testing.T) {
	t.Parallel()

	t.Run("a SelfValidator hint from a config file", func(t *testing.T) {
		t.Parallel()
		path := writeConfigFile(t, `{"size": 4}`)

		app := conga.New[causeHintedCLI]().
			RegisterDecoder(".json", jsondecoder.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{})

		assertCauseSurfaces(t, app, "app: error: dev failure for flag --size\n  from: config key \"size\" in config file \""+path+"\", line 1, column 10\n  hint: pick another\n", "", "pick another")
	})

	t.Run("a SelfValidator hint from a default", func(t *testing.T) {
		t.Parallel()

		app := conga.New[causeHintedCLI]().Args([]string{})

		assertCauseSurfaces(t, app, "app: error: dev failure for flag --size\n  from: default value\n  hint: pick another\n", "", "pick another")
	})

	t.Run("a ByteSize note from a config file", func(t *testing.T) {
		t.Parallel()
		path := writeConfigFile(t, `{"limit": "5XB"}`)

		app := conga.New[causeLimitCLI]().
			RegisterDecoder(".json", jsondecoder.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{})

		assertCauseSurfaces(t, app, "app: error: unknown byte size unit \"XB\" in \"5XB\" for flag --limit\n  from: config key \"limit\" in config file \""+path+"\", line 1, column 11\n  note: "+causeUnitNote+"\n", causeUnitNote, "")
	})

	t.Run("a ByteSize note from a default", func(t *testing.T) {
		t.Parallel()

		app := conga.New[causeLimitCLI]().Args([]string{})

		assertCauseSurfaces(t, app, "app: error: unknown byte size unit \"XB\" in \"5XB\" for flag --limit\n  from: default value\n  note: "+causeUnitNote+"\n", causeUnitNote, "")
	})

	t.Run("an HCL labeled block note and hint", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "app.hcl")
		assert.NoError(t, os.WriteFile(path, []byte("server \"web\" {}\n"), 0o600))

		app := conga.New[causeHintedCLI]().
			RegisterDecoder(".hcl", hcldecoder.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{})

		assertCauseSurfaces(t, app, "app: error: cannot parse config file \""+path+"\": line 1, column 1: block \"server\" has labels [\"web\"]\n  note: labeled blocks are not supported\n", "labeled blocks are not supported", "")
	})

	t.Run("an HCL syntax error's detail as the note", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "app.hcl")
		assert.NoError(t, os.WriteFile(path, []byte("timeout = \n"), 0o600))

		app := conga.New[causeHintedCLI]().
			RegisterDecoder(".hcl", hcldecoder.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{})

		result := runClassification(t, app)

		assert.Error(t, result.err)

		diagnostics := assertx.ErrorAs[hashicorphcl.Diagnostics](t, result.err)
		assert.True(t, diagnostics.HasErrors())

		first := diagnostics[0]
		assertx.NotNil(t, first.Subject)
		assert.Equal(t, 1, first.Subject.Start.Line)
		assert.Equal(t, 11, first.Subject.Start.Column)
		assert.NotZero(t, first.Summary)
		assert.NotZero(t, first.Detail)

		wantLines := fmt.Sprintf("app: error: cannot parse config file %q: line 1, column 11: %s\n  note: %s\n", path, first.Summary, first.Detail)
		assertCauseDiagnostic(t, result.err, result.output, result.exitCode, wantLines, first.Detail, "")
	})
}

func TestErrorOutput_CausePiecesShowThrough_Sequential(t *testing.T) {
	t.Run("a SelfValidator hint from the environment", func(t *testing.T) {
		t.Setenv("TOOL_SIZE", "4")

		app := conga.New[causeHintedCLI]().Args([]string{})

		assertCauseSurfaces(t, app, "app: error: dev failure for flag --size\n  from: environment variable TOOL_SIZE\n  hint: pick another\n", "", "pick another")
	})

	t.Run("a ByteSize note from the environment", func(t *testing.T) {
		t.Setenv("TOOL_LIMIT", "5XB")

		app := conga.New[causeLimitCLI]().Args([]string{})

		assertCauseSurfaces(t, app, "app: error: unknown byte size unit \"XB\" in \"5XB\" for flag --limit\n  from: environment variable TOOL_LIMIT\n  note: "+causeUnitNote+"\n", causeUnitNote, "")
	})
}
