package lifecycle_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/cond"
	"github.com/conga-sh/conga/internal/errlines"
)

//go:embed testdata/lifecycle/stdin_file_content_help.golden
var goldenLifecycleStdinFileContentHelp string

type stdioWriterCLI struct {
	Output conga.OptionalFlag[conga.File] `stdout:"true"`
}

func (c *stdioWriterCLI) Run(_ context.Context, _ *conga.Session) error {
	writer, err := c.Output.Get().Writer()
	if err != nil {
		return err
	}

	_, err = io.WriteString(writer, "stdout payload")

	return err
}

type stdioReaderCLI struct {
	Input conga.OptionalFlag[conga.File] `stdin:"true"`

	payload string
}

func (c *stdioReaderCLI) Run(_ context.Context, _ *conga.Session) error {
	reader, err := c.Input.Get().Reader()
	if err != nil {
		return err
	}

	data, err := io.ReadAll(reader)
	c.payload = string(data)

	return err
}

type stdioPointerReaderCLI struct {
	Input conga.OptionalFlag[*conga.File] `stdin:"true"`

	payload string
}

func (c *stdioPointerReaderCLI) Run(_ context.Context, _ *conga.Session) error {
	reader, err := c.Input.Get().Reader()
	if err != nil {
		return err
	}

	data, err := io.ReadAll(reader)
	c.payload = string(data)

	return err
}

type stdioSliceCLI struct {
	Inputs conga.OptionalFlag[[]conga.File] `name:"input" stdin:"true"`

	payload string
}

func (c *stdioSliceCLI) Run(_ context.Context, _ *conga.Session) error {
	reader, err := c.Inputs.Get()[0].Reader()
	if err != nil {
		return err
	}

	data, err := io.ReadAll(reader)
	c.payload = string(data)

	return err
}

type stdioContentCLI struct {
	Payload conga.OptionalFlag[conga.FileContent] `stdin:"true"`
}

func (c *stdioContentCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type stdioEnvCLI struct {
	Input conga.OptionalFlag[conga.File] `env:"CONGA_TEST_STDIO_TEST_INPUT" stdin:"true"`

	payload string
}

func (c *stdioEnvCLI) Run(_ context.Context, _ *conga.Session) error {
	reader, err := c.Input.Get().Reader()
	if err != nil {
		return err
	}

	data, err := io.ReadAll(reader)
	c.payload = string(data)

	return err
}

type stdioDefaultCLI struct {
	Input conga.OptionalFlag[conga.File] `default:"-" stdin:"true"`

	payload string
}

func (c *stdioDefaultCLI) Run(_ context.Context, _ *conga.Session) error {
	reader, err := c.Input.Get().Reader()
	if err != nil {
		return err
	}

	data, err := io.ReadAll(reader)
	c.payload = string(data)

	return err
}

type stdioConfigCLI struct {
	Input conga.OptionalFlag[conga.File] `config:"stdio.input" stdin:"true"`

	payload string
}

func (c *stdioConfigCLI) Run(_ context.Context, _ *conga.Session) error {
	reader, err := c.Input.Get().Reader()
	if err != nil {
		return err
	}

	data, err := io.ReadAll(reader)
	c.payload = string(data)

	return err
}

type stdioSessionCaptureCLI struct {
	session *conga.Session
}

func (c *stdioSessionCaptureCLI) Run(_ context.Context, session *conga.Session) error {
	c.session = session

	return nil
}

func TestStdio_FileDashWriterHonorsAppStdout(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[stdioWriterCLI]().
		Stdout(&buffer).
		Args([]string{"--output", "-"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "stdout payload", buffer.String())
}

func TestStdio_FileDashReaderHonorsAppStdin(t *testing.T) {
	t.Parallel()

	cli := new(stdioReaderCLI)
	app := conga.New(cli).
		Stdin(strings.NewReader("stdin payload")).
		Args([]string{"--input", "-"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "stdin payload", cli.payload)
}

func TestStdio_FileSliceElementsHonorStreams(t *testing.T) {
	t.Parallel()

	cli := new(stdioSliceCLI)
	app := conga.New(cli).
		Stdin(strings.NewReader("slice payload")).
		Args([]string{"--input", "-"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "slice payload", cli.payload)
}

func TestStdio_FileContentDashHonorsAppStdin(t *testing.T) {
	t.Parallel()

	cli := new(stdioContentCLI)
	app := conga.New(cli).
		Stdin(strings.NewReader("content payload")).
		Args([]string{"--payload", "-"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "content payload", cli.Payload.Get().String())
}

func TestStdio_PointerFileContentDashHonorsAppStdin(t *testing.T) {
	t.Parallel()

	cli := new(stdioPointerConsumersCLI)
	app := conga.New(cli).
		Stdin(strings.NewReader("content payload")).
		Args([]string{"--data", "-"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)

	data := cli.Data.Get()
	assertx.NotNil(t, data)
	assert.Equal(t, "content payload", data.String())
}

func TestStdio_PointerFileDashReaderHonorsAppStdin(t *testing.T) {
	t.Parallel()

	cli := new(stdioPointerReaderCLI)
	app := conga.New(cli).
		Stdin(strings.NewReader("stdin payload")).
		Args([]string{"--input", "-"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "stdin payload", cli.payload)
}

func TestStdio_EnvTierHonorsStreams(t *testing.T) {
	t.Setenv("CONGA_TEST_STDIO_TEST_INPUT", "-")

	cli := new(stdioEnvCLI)
	app := conga.New(cli).
		Stdin(strings.NewReader("env payload")).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "env payload", cli.payload)
}

func TestStdio_DefaultTierHonorsStreams(t *testing.T) {
	t.Parallel()

	cli := new(stdioDefaultCLI)
	app := conga.New(cli).
		Stdin(strings.NewReader("default payload")).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "default payload", cli.payload)
}

func TestStdio_ConfigTierHonorsStreams(t *testing.T) {
	t.Parallel()

	cli := new(stdioConfigCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"stdio": {"input": "-"}}`))).
		Stdin(strings.NewReader("config payload")).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "config payload", cli.payload)
}

func TestStdio_SessionStreamsFrozenAfterAppMutation(t *testing.T) {
	t.Parallel()

	original := strings.NewReader("first")
	replacement := strings.NewReader("second")

	cli := new(stdioSessionCaptureCLI)
	app := conga.New(cli).
		Stdin(original).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	// Shallow nil check, not assert.NotZero: NotZero falls back to a deep repr
	// comparison that reads the session's default os.Stdout/os.Stderr internals
	// unsynchronized, racing with concurrent writers to the process streams.
	assertx.NotNil(t, cli.session)

	app.Stdin(replacement)

	assertx.Same(t, io.Reader(original), cli.session.Stdin())
}

func TestStdio_ExitUsesCurrentStderr(t *testing.T) {
	t.Parallel()

	var (
		initialBuffer bytes.Buffer
		updatedBuffer bytes.Buffer
	)

	app := conga.New[SimpleAppCLI]().
		Stderr(&initialBuffer).
		ExitFunc(func(int) {}).
		Args([]string{"--nope"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)

	app.Stderr(&updatedBuffer)

	app.Exit(err)

	assert.Equal(t, goldenLifecycleStdioExitUnknownFlag, updatedBuffer.String())
	assert.Equal(t, "", initialBuffer.String())
}

type stdioConsumersCLI struct {
	First  conga.OptionalFlag[conga.FileContent] `env:"CONGA_TEST_STDIO_FIRST" name:"first"  stdin:"true"`
	Second conga.OptionalFlag[conga.FileContent] `name:"second"                stdin:"true"`
	Source conga.OptionalFlag[conga.File]        `name:"source"                stdin:"true"`
	Output conga.OptionalFlag[conga.File]        `name:"output"                stdout:"true"`
	Inputs conga.OptionalFlag[[]conga.File]      `name:"input"                 stdin:"true"`
	Input  conga.OptionalArg[conga.FileContent]  `stdin:"true"`
}

func (c *stdioConsumersCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type stdioPointerConsumersCLI struct {
	Data   conga.OptionalFlag[*conga.FileContent]   `env:"CONGA_TEST_STDIO_POINTER_DATA" name:"data"  stdin:"true"`
	Plain  conga.OptionalFlag[*conga.FileContent]   `name:"plain"                        stdin:"true"`
	In     conga.OptionalFlag[*conga.File]          `name:"in"                           stdin:"true"`
	Source conga.OptionalFlag[*conga.File]          `name:"source"`
	Many   conga.OptionalFlag[[]*conga.FileContent] `name:"many"                         stdin:"true"`
	Input  conga.OptionalArg[*conga.FileContent]    `stdin:"true"`
}

func (c *stdioPointerConsumersCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func TestStdio_SecondStdinConsumerRejected(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		args    []string
		message string
		note    string
	}{
		{name: "two FileContent flags", args: []string{"--first", "-", "--second", "-"}, message: `stdin can only be read once`, note: `--first and --second both use "-"`},
		{name: "File slice with two dashes", args: []string{"--input=-,-"}, message: `stdin can only be read once`, note: `--input uses "-" twice`},
		{name: "stdin File and FileContent", args: []string{"--source", "-", "--first", "-"}, message: `stdin can only be read once`, note: `--first and --source both use "-"`},
		{name: "flag and positional", args: []string{"--first", "-", "-"}, message: `stdin can only be read once`, note: `--first and argument <input> both use "-"`},
		{name: "overridden stdin File and FileContent", args: []string{"--source", "-", "--source", "a.txt", "--first", "-"}, message: `stdin can only be read once`, note: `--first and --source both use "-"`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[stdioConsumersCLI]().
				Stdin(strings.NewReader("payload")).
				Args(testCase.args)

			err := app.RunContext(t.Context())

			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))
		})
	}
}

func TestStdio_PointerSecondStdinConsumerRejected(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		args        []string
		message     string
		note        string
		stdinUnread bool
	}{
		{name: "two pointer FileContent flags", args: []string{"--data", "-", "--plain", "-"}, message: `stdin can only be read once`, note: `--data and --plain both use "-"`},
		{name: "pointer stdin File and pointer FileContent", args: []string{"--in", "-", "--data", "-"}, message: `stdin can only be read once`, note: `--data and --in both use "-"`},
		{name: "pointer FileContent slice with two dashes", args: []string{"--many", "-", "--many", "-"}, message: `stdin can only be read once`, note: `--many uses "-" twice`, stdinUnread: true},
		{name: "pointer flag and positional", args: []string{"--data", "-", "-"}, message: `stdin can only be read once`, note: `--data and argument <input> both use "-"`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			stdin := strings.NewReader("payload")
			app := conga.New[stdioPointerConsumersCLI]().
				Stdin(stdin).
				Args(testCase.args)

			err := app.RunContext(t.Context())

			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))

			if testCase.stdinUnread {
				assert.Equal(t, len("payload"), stdin.Len())
			}
		})
	}
}

func TestStdio_EnvStdinConsumerConflictsWithPositional(t *testing.T) {
	t.Setenv("CONGA_TEST_STDIO_FIRST", "-")

	stdin := strings.NewReader("payload")
	app := conga.New[stdioConsumersCLI]().
		Stdin(stdin).
		Args([]string{"-"})

	err := app.RunContext(t.Context())

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `stdin can only be read once`, err.Error())
	assert.Equal(t, `CONGA_TEST_STDIO_FIRST and argument <input> both use "-"`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, "", app.UsageBlock(err))
	assert.Equal(t, 0, stdin.Len())
}

func TestStdio_ConfigStdinConsumerConflictsWithPositional(t *testing.T) {
	t.Parallel()

	app := conga.New[stdioConsumersCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"first": "-"}`))).
		Stdin(strings.NewReader("payload")).
		Args([]string{"-"})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `stdin can only be read once`, err.Error())
	assert.Equal(t, `--first and argument <input> both use "-"`, errlines.Note(err))
}

func TestStdio_PointerEnvStdinConsumerConflictsWithPositional(t *testing.T) {
	t.Setenv("CONGA_TEST_STDIO_POINTER_DATA", "-")

	stdin := strings.NewReader("payload")
	app := conga.New[stdioPointerConsumersCLI]().
		Stdin(stdin).
		Args([]string{"-"})

	err := app.RunContext(t.Context())

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `stdin can only be read once`, err.Error())
	assert.Equal(t, `CONGA_TEST_STDIO_POINTER_DATA and argument <input> both use "-"`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, "", app.UsageBlock(err))
	assert.Equal(t, 0, stdin.Len())
}

func TestStdio_PointerConfigStdinConsumerConflictsWithPositional(t *testing.T) {
	t.Parallel()

	app := conga.New[stdioPointerConsumersCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"data": "-"}`))).
		Stdin(strings.NewReader("payload")).
		Args([]string{"-"})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `stdin can only be read once`, err.Error())
	assert.Equal(t, `--data and argument <input> both use "-"`, errlines.Note(err))
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, "", app.UsageBlock(err))
}

func TestStdio_SingleStdinConsumerWithStdoutFile(t *testing.T) {
	t.Parallel()

	cli := new(stdioConsumersCLI)
	app := conga.New(cli).
		Stdin(strings.NewReader("payload")).
		Args([]string{"--first", "-", "--output", "-"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "payload", cli.First.Get().String())
	assert.True(t, cli.Output.Get().IsStdio())
}

func TestStdio_RepeatedFileContentFlagRejectedBeforeReading(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		args []string
	}{
		{name: "stdin twice", args: []string{"--first", "-", "--first", "-"}},
		{name: "stdin then a file", args: []string{"--first", "-", "--first", "notes.txt"}},
		{name: "two files", args: []string{"--first", "a.txt", "--first", "b.txt"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			stdin := strings.NewReader("payload")
			cli := new(stdioConsumersCLI)
			app := conga.New(cli).
				Stdin(stdin).
				Args(testCase.args)

			err := app.RunContext(t.Context())

			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, "flag --first can only be given once", err.Error())
			assert.Equal(t, conga.SourceNone, cli.First.Source())
			assert.Equal(t, len("payload"), stdin.Len())
		})
	}
}

func TestStdio_PointerRepeatedFileContentFlagRejectedBeforeReading(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		args []string
	}{
		{name: "stdin twice", args: []string{"--data", "-", "--data", "-"}},
		{name: "stdin then a file", args: []string{"--data", "-", "--data", "notes.txt"}},
		{name: "two files", args: []string{"--data", "a.txt", "--data", "b.txt"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			stdin := strings.NewReader("payload")
			cli := new(stdioPointerConsumersCLI)
			app := conga.New(cli).
				Stdin(stdin).
				Args(testCase.args)

			err := app.RunContext(t.Context())

			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, "flag --data can only be given once", err.Error())
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, conga.SourceNone, cli.Data.Source())
			assert.Equal(t, len("payload"), stdin.Len())
		})
	}
}

func TestStdio_RepeatedStdinFileFlagClaimsStdinOnce(t *testing.T) {
	t.Parallel()

	cli := new(stdioConsumersCLI)
	app := conga.New(cli).
		Stdin(strings.NewReader("payload")).
		Args([]string{"--source", "-", "--source", "-"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.True(t, cli.Source.Get().IsStdio())
}

func TestStdio_RepeatedFileFlagLastWins(t *testing.T) {
	t.Parallel()

	cli := new(stdioConsumersCLI)
	app := conga.New(cli).
		Args([]string{"--source", "a.txt", "--source", "b.txt"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "b.txt", cli.Source.Get().String())
}

func TestStdio_PointerRepeatedFileFlagLastWins(t *testing.T) {
	t.Parallel()

	cli := new(stdioPointerConsumersCLI)
	app := conga.New(cli).
		Args([]string{"--source", "a.txt", "--source", "b.txt"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)

	source := cli.Source.Get()
	assertx.NotNil(t, source)
	assert.Equal(t, "b.txt", source.String())
}

type stdinUntaggedCLI struct {
	noopRunner

	Token   conga.OptionalFlag[conga.FileContent]            `env:"CONGA_TEST_UNTAGGED_TOKEN" name:"token"`
	Pointer conga.OptionalFlag[*conga.FileContent]           `name:"pointer"`
	Slice   conga.OptionalFlag[[]conga.FileContent]          `name:"s"`
	Map     conga.OptionalFlag[map[string]conga.FileContent] `name:"m"`
	Off     conga.OptionalFlag[conga.FileContent]            `name:"off"                      stdin:"false"`
	Keyed   conga.OptionalFlag[map[conga.FileContent]string] `name:"keyed"`
	OffList conga.OptionalFlag[[]conga.FileContent]          `name:"off-list"                 stdin:"false"`
	Input   conga.OptionalArg[conga.FileContent]
}

type stdinUntaggedDefaultCLI struct {
	noopRunner

	T conga.OptionalFlag[conga.FileContent] `default:"-" name:"t"`
}

type stdinMixedTagCLI struct {
	noopRunner

	F conga.OptionalFlag[conga.FileContent] `name:"f" stdin:"true"`
	T conga.OptionalFlag[conga.FileContent] `name:"t"`
}

// TestStdio_FileContentRequiresStdinTag covers these cells:
//   - field: scalar, pointer, slice, map value, map key, positional, stdin:"false"
//   - source: command line, environment, config, default
//
// The type checks its field's tags while parsing, so one decoder stands for all
// of them, and no command position changes the check. ConfigDocument writes into
// the same config data as a file, so the config case stands for it. FileContent
// can't be a Counter, Features or bootstrap field.
// TestStdio_FileContentRequiresStdinTag_Sequential covers the environment cell.
func TestStdio_FileContentRequiresStdinTag(t *testing.T) {
	t.Parallel()

	refusals := []struct {
		name    string
		args    []string
		message string
	}{
		{name: "scalar", args: []string{"--token", "-"}, message: `"-" is not allowed for flag --token`},
		{name: "pointer", args: []string{"--pointer", "-"}, message: `"-" is not allowed for flag --pointer`},
		{name: "slice", args: []string{"--s", "-"}, message: `"-" is not allowed for flag --s`},
		{name: "two slice items", args: []string{"--s=-,-"}, message: `"-" is not allowed for flag --s`},
		{name: "map", args: []string{"--m", "in=-"}, message: `value for key "in": "-" is not allowed for flag --m`},
		{name: "map key", args: []string{"--keyed=-=in"}, message: `key "-": "-" is not allowed for flag --keyed`},
		{name: "positional", args: []string{"-"}, message: `"-" is not allowed for argument <input>`},
		{name: "stdin false", args: []string{"--off", "-"}, message: `"-" is not allowed for flag --off`},
		{name: "stdin false slice", args: []string{"--off-list=-,-"}, message: `"-" is not allowed for flag --off-list`},
	}

	for _, testCase := range refusals {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			stdin := strings.NewReader("hello")
			app := conga.New[stdinUntaggedCLI]().
				Name("tool").
				Stdin(stdin).
				Args(testCase.args)

			err := app.RunContext(t.Context())

			usageErr := assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, "tool", usageErr.CommandPath())
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Zero(t, errlines.Origins(err))
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, len("hello"), stdin.Len())
		})
	}

	t.Run("config", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, `{"token": "-"}`)
		stdin := strings.NewReader("hello")
		app := conga.New[stdinUntaggedCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Stdin(stdin).
			Args([]string{})

		err := app.Run()

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `"-" is not allowed for flag --token`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		origin := `config key "token" in config file "` + path + `", line 1, column 11`
		assert.Equal(t, []string{origin}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", app.UsageBlock(err))
		assert.Equal(t, len("hello"), stdin.Len())
	})

	t.Run("default", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader("hello")
		app := conga.New[stdinUntaggedDefaultCLI]().
			Stdin(stdin).
			Args([]string{})

		err := app.RunContext(t.Context())

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `"-" is not allowed for flag --t`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, []string{"default value"}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", app.UsageBlock(err))
		assert.Equal(t, len("hello"), stdin.Len())
	})

	t.Run("untagged dash after a tagged one", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader("hello")
		cli := new(stdinMixedTagCLI)
		app := conga.New(cli).
			Name("tool").
			Stdin(stdin).
			Args([]string{
				"--f=-",
				"--t=-",
			})

		err := app.RunContext(t.Context())

		usageErr := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "tool", usageErr.CommandPath())
		assert.Equal(t, `"-" is not allowed for flag --t`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, 2, app.ExitCode(err))
		assert.Equal(t, conga.FileContent("hello"), cli.F.Get())
		assert.Equal(t, conga.SourceNone, cli.T.Source())
		assert.Equal(t, 0, stdin.Len())
	})
}

func TestStdio_FileContentRequiresStdinTag_Sequential(t *testing.T) {
	t.Run("environment", func(t *testing.T) {
		t.Setenv("CONGA_TEST_UNTAGGED_TOKEN", "-")

		stdin := strings.NewReader("hello")
		app := conga.New[stdinUntaggedCLI]().
			Stdin(stdin).
			Args([]string{})

		err := app.RunContext(t.Context())

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `"-" is not allowed for flag --token`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, []string{"environment variable CONGA_TEST_UNTAGGED_TOKEN"}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", app.UsageBlock(err))
		assert.Equal(t, len("hello"), stdin.Len())
	})

	t.Run("dot slash dash is a file", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.WriteFile("-", []byte("FILE"), 0o600))

		stdin := strings.NewReader("hello")
		cli := new(stdinUntaggedCLI)
		app := conga.New(cli).
			Stdin(stdin).
			Args([]string{"--token", "./-"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, conga.FileContent("FILE"), cli.Token.Get())
		assert.Equal(t, len("hello"), stdin.Len())
	})
}

// inputRef keeps the text it was given for the command to open later. It
// declares a stdin tag of its own.
type inputRef string

func (*inputRef) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "stdin", Kind: conga.TagKindBool}}
}

func (r *inputRef) UnmarshalText(text []byte) error {
	*r = inputRef(text)

	return nil
}

// compareCLI compares two inputs and reads standard input once for both.
type compareCLI struct {
	Left  conga.OptionalFlag[inputRef] `name:"left"  stdin:"true"`
	Right conga.OptionalFlag[inputRef] `name:"right" stdin:"true"`

	same bool
}

func (c *compareCLI) Run(_ context.Context, session *conga.Session) error {
	data, err := io.ReadAll(session.Stdin())
	if err != nil {
		return err
	}

	read := func(ref inputRef) string {
		return cond.If(ref == "-", string(data), string(ref))
	}
	c.same = read(c.Left.Get()) == read(c.Right.Get())

	return nil
}

func TestStdio_UserTypeStdinTagClaimsNothing(t *testing.T) {
	t.Parallel()

	stdin := strings.NewReader("hello")
	cli := new(compareCLI)
	app := conga.New(cli).
		Stdin(stdin).
		Args([]string{
			"--left=-",
			"--right=-",
		})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, inputRef("-"), cli.Left.Get())
	assert.Equal(t, inputRef("-"), cli.Right.Get())
	assert.True(t, cli.same)
	assert.Equal(t, 0, stdin.Len())
}

type stdinDotSlashCLI struct {
	noopRunner

	A conga.OptionalFlag[conga.File]            `name:"a"        stdin:"true"`
	B conga.OptionalFlag[conga.File]            `name:"b"        stdin:"true"`
	M conga.OptionalFlag[map[string]conga.File] `name:"m"        stdin:"true"`
	E conga.OptionalFlag[conga.File]            `existing:"true" name:"e"`
	O conga.OptionalFlag[conga.File]            `name:"o"        stdout:"true"`
}

func readStdioFile(t *testing.T, file conga.File) string {
	t.Helper()

	reader, err := file.Reader()
	assert.NoError(t, err)

	defer func() { assert.NoError(t, reader.Close()) }()

	data, err := io.ReadAll(reader)
	assert.NoError(t, err)

	return string(data)
}

// chdirDashFile moves the test into a fresh directory holding a file named "-".
func chdirDashFile(t *testing.T) {
	t.Helper()

	t.Chdir(t.TempDir())
	assert.NoError(t, os.WriteFile("-", []byte("FILE"), 0o600))
}

// runDotSlash runs the program on args with "STDIN" on standard input.
func runDotSlash(t *testing.T, args ...string) (*stdinDotSlashCLI, *strings.Reader) {
	t.Helper()

	chdirDashFile(t)

	stdin := strings.NewReader("STDIN")
	cli := new(stdinDotSlashCLI)
	app := conga.New(cli).
		Stdin(stdin).
		Args(args)

	err := app.RunContext(t.Context())

	assert.NoError(t, err)

	return cli, stdin
}

func assertNamedDashFile(t *testing.T, file conga.File) {
	t.Helper()

	assert.False(t, file.IsStdio())
	assert.Equal(t, filepath.FromSlash("./-"), file.String())
	assert.Equal(t, "FILE", readStdioFile(t, file))
}

// TestStdio_FileDotSlashDashIsAFile covers scalar and map flags from the command
// line. Other shapes and sources need no case: the rewrite sits in
// File.UnmarshalTextWithContext, which all of them call.
//
//nolint:paralleltest // every scenario changes the working directory through t.Chdir
func TestStdio_FileDotSlashDashIsAFile(t *testing.T) {
	t.Run("alone", func(t *testing.T) {
		cli, stdin := runDotSlash(t, "--a=./-")

		assertNamedDashFile(t, cli.A.Get())
		assert.Equal(t, len("STDIN"), stdin.Len())
	})

	t.Run("beside a dash", func(t *testing.T) {
		cli, _ := runDotSlash(t, "--a=./-", "--b=-")

		assertNamedDashFile(t, cli.A.Get())
		assert.True(t, cli.B.Get().IsStdio())
		assert.Equal(t, "STDIN", readStdioFile(t, cli.B.Get()))
	})

	t.Run("variable expanding to a dash", func(t *testing.T) {
		t.Setenv("CONGA_TEST_DASH", "-")

		cli, _ := runDotSlash(t, "--a=$CONGA_TEST_DASH", "--b=-")

		assertNamedDashFile(t, cli.A.Get())
		assert.True(t, cli.B.Get().IsStdio())
		assert.Equal(t, "STDIN", readStdioFile(t, cli.B.Get()))
	})

	t.Run("map entries", func(t *testing.T) {
		cli, _ := runDotSlash(t, "--m=a=./-,b=-")

		assertx.Len(t, cli.M.Get(), 2)
		assertNamedDashFile(t, cli.M.Get()["a"])
		assert.True(t, cli.M.Get()["b"].IsStdio())
		assert.Equal(t, "STDIN", readStdioFile(t, cli.M.Get()["b"]))
	})

	t.Run("existing", func(t *testing.T) {
		cli, stdin := runDotSlash(t, "--e=./-")

		assertNamedDashFile(t, cli.E.Get())
		assert.Equal(t, len("STDIN"), stdin.Len())
	})

	t.Run("stdout", func(t *testing.T) {
		chdirDashFile(t)

		var buffer bytes.Buffer

		cli := new(stdinDotSlashCLI)
		app := conga.New(cli).
			Stdout(&buffer).
			Args([]string{"--o=./-"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.False(t, cli.O.Get().IsStdio())
		assert.Equal(t, filepath.FromSlash("./-"), cli.O.Get().String())

		writer, err := cli.O.Get().Writer()
		assert.NoError(t, err)

		_, err = io.WriteString(writer, "written")
		assert.NoError(t, err)
		assert.NoError(t, writer.Close())

		data, err := os.ReadFile("-")
		assert.NoError(t, err)
		assert.Equal(t, "written", string(data))
		assert.Equal(t, "", buffer.String())
	})
}

type stdinMapCLI struct {
	noopRunner

	C    conga.OptionalFlag[map[string]conga.FileContent]  `name:"c"     stdin:"true"`
	P    conga.OptionalFlag[map[string]*conga.FileContent] `name:"p"     stdin:"true"`
	Fm   conga.OptionalFlag[map[string]conga.File]         `name:"fm"    stdin:"true"`
	F    conga.OptionalFlag[conga.FileContent]             `name:"f"     stdin:"true"`
	Rest conga.OptionalArg[map[string]conga.FileContent]   `stdin:"true"`
}

type stdinScalarFirstCLI struct {
	noopRunner

	F conga.OptionalFlag[conga.FileContent]            `name:"f" stdin:"true"`
	C conga.OptionalFlag[map[string]conga.FileContent] `name:"c" stdin:"true"`
}

func assertStdinReadTwice[T any](t *testing.T, args []string, note string, unread bool) {
	t.Helper()

	stdin := strings.NewReader("hello")
	app := conga.New[T]().
		Name("tool").
		Stdin(stdin).
		Args(args)

	err := app.RunContext(t.Context())

	usageErr := assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "tool", usageErr.CommandPath())
	assert.Equal(t, `stdin can only be read once`, err.Error())
	assert.Equal(t, note, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, 2, app.ExitCode(err))

	expectedUnread := 0
	if unread {
		expectedUnread = len("hello")
	}

	assert.Equal(t, expectedUnread, stdin.Len())
}

// TestStdio_MapEntriesClaimStdin covers these cells:
//   - two entries in one flag token: FileContent, *FileContent, File
//   - FileContent only: repeated flag alone; flag beside a scalar flag (either
//     declared first) or a file entry; positional alone, beside a scalar flag or
//     beside a file entry
//
// The other cells need no case: every entry of every element type goes through
// mapEntryDecoder.decode, which claims by the owner's element type and tags.
// TestStdio_MapEntriesFromOtherSources (ConfigDocument, default, positional
// default), TestStdio_MapEntriesFromOtherSources_Sequential (environment) and
// TestConfigValueShapes_StdinTwiceFails (JSON, YAML, TOML, HCL) cover the other
// sources.
func TestStdio_MapEntriesClaimStdin(t *testing.T) {
	t.Parallel()

	rejections := []struct {
		name   string
		args   []string
		note   string
		unread bool
	}{
		{name: "two FileContent entries", args: []string{"--c", "a=-,b=-"}, note: `--c uses "-" twice`},
		{name: "two pointer FileContent entries", args: []string{"--p", "a=-,b=-"}, note: `--p uses "-" twice`},
		{name: "two File entries", args: []string{"--fm", "a=-,b=-"}, note: `--fm uses "-" twice`, unread: true},
		{name: "the same key twice", args: []string{"--c", "a=-", "--c", "a=-"}, note: `--c uses "-" twice`},
		{name: "entry then scalar flag", args: []string{"--c", "a=-", "--f", "-"}, note: `--c and --f both use "-"`},
		{name: "two positional entries", args: []string{"a=-", "b=-"}, note: `argument <rest> uses "-" twice`},
		{name: "flag and positional entry", args: []string{"--f", "-", "a=-"}, note: `--f and argument <rest> both use "-"`},
	}

	for _, testCase := range rejections {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertStdinReadTwice[stdinMapCLI](t, testCase.args, testCase.note, testCase.unread)
		})
	}

	t.Run("scalar flag declared before the entry", func(t *testing.T) {
		t.Parallel()

		args := []string{
			"--c", "a=-",
			"--f", "-",
		}

		assertStdinReadTwice[stdinScalarFirstCLI](t, args, `--f and --c both use "-"`, false)
	})

	t.Run("one stdin entry beside a file entry on a flag", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, "from file")
		stdin := strings.NewReader("hello")
		cli := new(stdinMapCLI)
		app := conga.New(cli).
			Stdin(stdin).
			Args([]string{"--c", "a=-,b=" + path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 0, stdin.Len())
		assert.Equal(t, map[string]conga.FileContent{"a": "hello", "b": "from file"}, cli.C.Get())
	})

	t.Run("one stdin entry beside a file entry on a positional", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, "from file")
		stdin := strings.NewReader("hello")
		cli := new(stdinMapCLI)
		app := conga.New(cli).
			Stdin(stdin).
			Args([]string{"a=-", "b=" + path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 0, stdin.Len())
		assert.Equal(t, map[string]conga.FileContent{"a": "hello", "b": "from file"}, cli.Rest.Get())
	})
}

type stdoutMapCLI struct {
	noopRunner

	O conga.OptionalFlag[map[string]conga.File] `name:"o" stdout:"true"`
}

func TestStdio_MapStdoutEntries(t *testing.T) {
	t.Parallel()

	cli := new(stdoutMapCLI)
	app := conga.New(cli).Args([]string{"--o", "a=-,b=-"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assertx.Len(t, cli.O.Get(), 2)
	assert.True(t, cli.O.Get()["a"].IsStdio())
	assert.True(t, cli.O.Get()["b"].IsStdio())
}

type stdinMapEnvCLI struct {
	noopRunner

	V conga.OptionalFlag[map[string]conga.FileContent] `env:"CONGA_TEST_MAP_STDIN_V" name:"v" stdin:"true"`
}

type stdinMapDocumentCLI struct {
	noopRunner

	V conga.OptionalFlag[map[string]conga.FileContent] `name:"v" stdin:"true"`
}

func (c *stdinMapDocumentCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("embedded").Map("v", map[string]string{"a": "-", "b": "-"})
	handle.SetConfig(document)

	return nil
}

type stdinMapDefaultCLI struct {
	noopRunner

	V conga.OptionalFlag[map[string]conga.FileContent] `default:"a=-,b=-" name:"v" stdin:"true"`
}

type stdinMapArgDefaultCLI struct {
	noopRunner

	F    conga.OptionalFlag[conga.FileContent]           `name:"f"      stdin:"true"`
	Rest conga.OptionalArg[map[string]conga.FileContent] `default:"a=-" stdin:"true"`
}

func assertStdinReadTwiceInput[T any](t *testing.T, args []string, note string, origins []string) {
	t.Helper()

	stdin := strings.NewReader("hello")
	app := conga.New[T]().
		Stdin(stdin).
		Args(args)

	err := app.RunContext(t.Context())

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `stdin can only be read once`, err.Error())
	assert.Equal(t, note, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, origins, errlines.Origins(err))
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, "", app.UsageBlock(err))
	assert.Equal(t, 0, stdin.Len())
}

func TestStdio_MapEntriesFromOtherSources(t *testing.T) {
	t.Parallel()

	t.Run("two config document entries", func(t *testing.T) {
		t.Parallel()

		assertStdinReadTwiceInput[stdinMapDocumentCLI](t, []string{}, `--v uses "-" twice`, nil)
	})

	t.Run("two default entries", func(t *testing.T) {
		t.Parallel()

		assertStdinReadTwiceInput[stdinMapDefaultCLI](t, []string{}, `--v uses "-" twice`, []string{"default value"})
	})

	t.Run("positional default against a flag", func(t *testing.T) {
		t.Parallel()

		assertStdinReadTwiceInput[stdinMapArgDefaultCLI](t, []string{"--f", "-"}, `--f and argument <rest> both use "-"`, []string{"default value"})
	})
}

func TestStdio_MapEntriesFromOtherSources_Sequential(t *testing.T) {
	t.Run("two environment entries", func(t *testing.T) {
		t.Setenv("CONGA_TEST_MAP_STDIN_V", "a=-,b=-")

		assertStdinReadTwiceInput[stdinMapEnvCLI](t, []string{}, `CONGA_TEST_MAP_STDIN_V uses "-" twice`, nil)
	})

	t.Run("environment and command line entries", func(t *testing.T) {
		t.Setenv("CONGA_TEST_MAP_STDIN_V", "a=-")

		assertStdinReadTwiceInput[stdinMapEnvCLI](t, []string{"--v", "b=-"}, `--v and CONGA_TEST_MAP_STDIN_V both use "-"`, nil)
	})
}

type stdinEnvSliceCLI struct {
	noopRunner

	Files conga.OptionalFlag[[]conga.File] `env:"CONGA_TEST_STDIN_FILES" stdin:"true"`
}

func TestStdio_EnvSliceStdinTwiceRejected(t *testing.T) {
	t.Setenv("CONGA_TEST_STDIN_FILES", "-,-")

	stdin := strings.NewReader("hello")
	app := conga.New[stdinEnvSliceCLI]().
		Stdin(stdin).
		Args([]string{})

	err := app.RunContext(t.Context())

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `stdin can only be read once`, err.Error())
	assert.Equal(t, `CONGA_TEST_STDIN_FILES uses "-" twice`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, "", app.UsageBlock(err))
	assert.Equal(t, len("hello"), stdin.Len())
}

type stdinHelpCLI struct {
	noopRunner

	Plain  conga.OptionalFlag[conga.FileContent] `name:"plain"`
	Tagged conga.OptionalFlag[conga.FileContent] `name:"tagged" stdin:"true"`
}

func TestStdio_FileContentHelpFollowsStdinTag(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[stdinHelpCLI]().
		Name("tool").
		Stdout(&buffer).
		Args([]string{"--help"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, goldenLifecycleStdinFileContentHelp, buffer.String())
}
