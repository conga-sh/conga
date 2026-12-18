package lifecycle_test

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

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
	Payload conga.OptionalFlag[conga.FileContent]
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

	assert.NotEqual(t, "", updatedBuffer.String())
	assert.Equal(t, "", initialBuffer.String())
}

type stdioConsumersCLI struct {
	First  conga.OptionalFlag[conga.FileContent] `env:"CONGA_TEST_STDIO_FIRST" name:"first"`
	Second conga.OptionalFlag[conga.FileContent] `name:"second"`
	Source conga.OptionalFlag[conga.File]        `name:"source"                stdin:"true"`
	Output conga.OptionalFlag[conga.File]        `name:"output"                stdout:"true"`
	Inputs conga.OptionalFlag[[]conga.File]      `name:"input"                 stdin:"true"`
	Input  conga.OptionalArg[conga.FileContent]
}

func (c *stdioConsumersCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type stdioPointerConsumersCLI struct {
	Data   conga.OptionalFlag[*conga.FileContent]   `env:"CONGA_TEST_STDIO_POINTER_DATA" name:"data"`
	Plain  conga.OptionalFlag[*conga.FileContent]   `name:"plain"`
	In     conga.OptionalFlag[*conga.File]          `name:"in"                           stdin:"true"`
	Source conga.OptionalFlag[*conga.File]          `name:"source"`
	Many   conga.OptionalFlag[[]*conga.FileContent] `name:"many"`
	Input  conga.OptionalArg[*conga.FileContent]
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

	app := conga.New[stdioConsumersCLI]().
		Stdin(strings.NewReader("payload")).
		Args([]string{"-"})

	err := app.RunContext(t.Context())

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `stdin can only be read once`, err.Error())
	assert.Equal(t, `--first and argument <input> both use "-"`, errlines.Note(err))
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

	app := conga.New[stdioPointerConsumersCLI]().
		Stdin(strings.NewReader("payload")).
		Args([]string{"-"})

	err := app.RunContext(t.Context())

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `stdin can only be read once`, err.Error())
	assert.Equal(t, `--data and argument <input> both use "-"`, errlines.Note(err))
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, "", app.UsageBlock(err))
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
