package validation_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/jsonwire"
)

type FileExistingCLI struct {
	noopRunner

	Input conga.OptionalFlag[conga.File] `existing:"true" name:"input"`
}

type FileStdinCLI struct {
	noopRunner

	Input conga.OptionalFlag[conga.File] `existing:"true" name:"input" stdin:"true"`
}

type FileStdoutCLI struct {
	noopRunner

	Output conga.OptionalFlag[conga.File] `name:"output" stdout:"true"`
}

type FileStdinStdoutCLI struct {
	noopRunner

	Stream conga.OptionalFlag[conga.File] `name:"stream" stdin:"true" stdout:"true"`
}

type FileExistingStdoutCLI struct {
	noopRunner

	File conga.OptionalFlag[conga.File] `existing:"true" name:"file" stdout:"true"`
}

type FileBadTagValueCLI struct {
	noopRunner

	Input conga.OptionalFlag[conga.File] `existing:"yes" name:"input"`
}

type FileUnknownTagCLI struct {
	noopRunner

	Name conga.OptionalFlag[string] `existing:"true" name:"name"`
}

type FileSliceCLI struct {
	noopRunner

	Inputs conga.OptionalFlag[[]conga.File] `existing:"true" name:"input" sep:","`
}

type FileArgCLI struct {
	noopRunner

	Input conga.RequiredArg[conga.File] `existing:"true"`
}

type FileGlobCLI struct {
	noopRunner

	Input conga.OptionalFlag[conga.File] `glob:"Makefile,Dockerfile" name:"input"`
}

type FileGlobExecutableCLI struct {
	noopRunner

	Tool conga.OptionalFlag[conga.File] `executable:"true" glob:"*.sh" name:"tool"`
}

type FileGlobSymlinkCLI struct {
	noopRunner

	Link conga.OptionalFlag[conga.File] `glob:"*.conf" name:"link" symlink:"true"`
}

type FileGlobEmptyCLI struct {
	noopRunner

	Input conga.OptionalFlag[conga.File] `glob:"" name:"input"`
}

type FileGlobMalformedCLI struct {
	noopRunner

	Input conga.OptionalFlag[conga.File] `glob:"[" name:"input"`
}

type FileGlobPathSeparatorCLI struct {
	noopRunner

	Input conga.OptionalFlag[conga.File] `glob:"src/*.go" name:"input"`
}

type DirExistingCLI struct {
	noopRunner

	WorkDir conga.OptionalFlag[conga.Dir] `existing:"true" name:"workdir"`
}

type FileConfigCLI struct {
	noopRunner

	Input conga.OptionalFlag[conga.File] `existing:"true" name:"input"`
}

func TestFileExistingValidation(t *testing.T) {
	t.Parallel()

	t.Run("existing file passes", func(t *testing.T) {
		t.Parallel()

		testFile := writeFileForTest(t, "input.txt")
		cli := new(FileExistingCLI)
		app := conga.New(cli).Args([]string{"--input", testFile})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		inputFile := cli.Input.Get()
		assert.Equal(t, testFile, inputFile.String())
	})

	t.Run("missing file fails as usage validation error", func(t *testing.T) {
		t.Parallel()

		missing := filepath.Join(t.TempDir(), "missing.txt")
		app := conga.New[FileExistingCLI]().Args([]string{"--input", missing})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.IsError(t, err, fs.ErrNotExist)
		assert.Equal(t, `file "`+missing+`" does not exist for flag --input`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("help wins over validation failure", func(t *testing.T) {
		t.Parallel()

		missing := filepath.Join(t.TempDir(), "missing.txt")
		app := conga.New[FileExistingCLI]().Args([]string{"--input", missing, "--help"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
	})

	t.Run("stdin dash accepted with stdin tag", func(t *testing.T) {
		t.Parallel()

		cli := new(FileStdinCLI)
		app := conga.New(cli).Args([]string{"--input", "-"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		inputFile := cli.Input.Get()
		assert.Equal(t, "-", inputFile.String())
		assert.True(t, cli.Input.Get().IsStdio())
	})

	t.Run("stdout dash accepted with stdout tag", func(t *testing.T) {
		t.Parallel()

		cli := new(FileStdoutCLI)
		app := conga.New(cli).Args([]string{"--output", "-"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "-", cli.Output.Get().String())
	})

	t.Run("dash rejected without capability tags", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FileExistingCLI]().Args([]string{"--input", "-"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `"-" is not allowed for flag --input`, err.Error())
	})

	t.Run("config value overridden by valid CLI value passes", func(t *testing.T) {
		t.Parallel()

		missing := filepath.Join(t.TempDir(), "config-missing.txt")
		testFile := writeFileForTest(t, "override.txt")
		cli := new(FileExistingCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"input": `+string(jsonwire.AppendString(nil, missing))+`}`))).
			Args([]string{"--input", testFile})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		inputFile := cli.Input.Get()
		assert.Equal(t, testFile, inputFile.String())
	})

	t.Run("invalid config value fails validation", func(t *testing.T) {
		t.Parallel()

		missing := filepath.Join(t.TempDir(), "config-missing.txt")
		configPath := writeConfigFile(t, `{"input": `+string(jsonwire.AppendString(nil, missing))+`}`)
		app := conga.New[FileExistingCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.IsError(t, err, fs.ErrNotExist)
		assert.Equal(t, `file "`+missing+`" does not exist for flag --input`, err.Error())
		assert.Equal(t, []string{`config key "input" in config file "` + configPath + `", line 1, column 11`}, errlines.Origins(err))
	})

	t.Run("slice elements validated with index context", func(t *testing.T) {
		t.Parallel()

		missing := filepath.Join(t.TempDir(), "slice-missing.txt")
		testFile := writeFileForTest(t, "slice-present.txt")
		app := conga.New[FileSliceCLI]().
			Args([]string{"--input", testFile + "," + missing})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.IsError(t, err, fs.ErrNotExist)
		assert.Equal(t, `file "`+missing+`" does not exist for flag --input`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})
}

func TestFileArgExistingValidation(t *testing.T) {
	t.Parallel()

	t.Run("existing file passes", func(t *testing.T) {
		t.Parallel()

		testFile := writeFileForTest(t, "arg.txt")
		cli := new(FileArgCLI)
		app := conga.New(cli).Args([]string{testFile})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, testFile, cli.Input.Get().String())
	})

	t.Run("missing file fails", func(t *testing.T) {
		t.Parallel()

		missing := filepath.Join(t.TempDir(), "missing.txt")
		app := conga.New[FileArgCLI]().Args([]string{missing})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.IsError(t, err, fs.ErrNotExist)
		assert.Equal(t, `file "`+missing+`" does not exist for argument <input>`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})
}

func TestDirExistingValidation(t *testing.T) {
	t.Parallel()

	t.Run("existing directory passes", func(t *testing.T) {
		t.Parallel()

		app := conga.New[DirExistingCLI]().Args([]string{"--workdir", t.TempDir()})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
	})

	t.Run("regular file fails", func(t *testing.T) {
		t.Parallel()

		regularFile := writeFileForTest(t, "not-a-dir.txt")
		app := conga.New[DirExistingCLI]().Args([]string{"--workdir", regularFile})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `"`+regularFile+`" is a file, but a directory was expected for flag --workdir`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})
}

func TestFileTagSchemaErrors(t *testing.T) {
	t.Parallel()

	t.Run("stdin and stdout are mutually exclusive", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FileStdinStdoutCLI]()

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct FileStdinStdoutCLI field Stream: tag "stdin" cannot be combined with tag "stdout"`, err.Error())
	})

	t.Run("existing and stdout are contradictory", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FileExistingStdoutCLI]()

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct FileExistingStdoutCLI field File: tag "existing" cannot be combined with tag "stdout"`, err.Error())
	})

	t.Run("invalid boolean tag value rejected", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FileBadTagValueCLI]()

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct FileBadTagValueCLI field Input: tag "existing" expects "true" or "false", got "yes"`, err.Error())
	})

	t.Run("domain tags rejected on unregistered types", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FileUnknownTagCLI]()

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `struct FileUnknownTagCLI field Name: unknown struct tag "existing"`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `use app.AllowTags("existing") to permit external tags`, errlines.Hint(err))
	})
}

func TestFileGlobTag(t *testing.T) {
	t.Parallel()

	t.Run("non-matching value is accepted (completion-only tag)", func(t *testing.T) {
		t.Parallel()

		testFile := writeFileForTest(t, "input.txt")
		cli := new(FileGlobCLI)
		app := conga.New(cli).Args([]string{"--input", testFile})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, testFile, cli.Input.Get().String())
	})

	t.Run("help mentions the declared glob patterns", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[FileGlobCLI]().Stdout(&buffer).Args([]string{"--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t,
			"Usage:\n"+
				"  app [flags]\n\n"+
				"Flags:\n"+
				"      --input=FILE  Path to a file matching 'Makefile,Dockerfile'\n"+
				"      --help        Show help\n"+
				"      --version     Show version\n",
			buffer.String(),
		)
	})
}

func TestFileGlobSchemaErrors(t *testing.T) {
	t.Parallel()

	t.Run("glob and executable are mutually exclusive", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FileGlobExecutableCLI]()

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct FileGlobExecutableCLI field Tool: tag "executable" cannot be combined with tag "glob"`, err.Error())
	})

	t.Run("glob and symlink are mutually exclusive", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FileGlobSymlinkCLI]()

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct FileGlobSymlinkCLI field Link: tag "symlink" cannot be combined with tag "glob"`, err.Error())
	})

	t.Run("empty glob value rejected", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FileGlobEmptyCLI]()

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct FileGlobEmptyCLI field Input: tag "glob" cannot be empty`, err.Error())
	})

	t.Run("malformed glob pattern rejected", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FileGlobMalformedCLI]()

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct FileGlobMalformedCLI field Input: glob pattern "[" is malformed: syntax error in pattern`, err.Error())
	})

	t.Run("path separator in glob pattern rejected", func(t *testing.T) {
		t.Parallel()

		app := conga.New[FileGlobPathSeparatorCLI]()

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct FileGlobPathSeparatorCLI field Input: glob pattern "src/*.go" must not contain path separators`, err.Error())
		assert.Equal(t, `patterns match file names during completion traversal`, errlines.Note(err))
	})
}

func TestFileExistingConfigValidation(t *testing.T) {
	t.Parallel()

	t.Run("config-sourced existing file passes", func(t *testing.T) {
		t.Parallel()

		testFile := writeFileForTest(t, "config.txt")
		app := conga.New[FileConfigCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"input": `+string(jsonwire.AppendString(nil, testFile))+`}`))).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
	})

	t.Run("config-sourced missing file fails validation", func(t *testing.T) {
		t.Parallel()

		missing := filepath.Join(t.TempDir(), "config-missing.txt")
		configPath := writeConfigFile(t, `{"input": `+string(jsonwire.AppendString(nil, missing))+`}`)
		app := conga.New[FileConfigCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.IsError(t, err, fs.ErrNotExist)
		assert.Equal(t, `file "`+missing+`" does not exist for flag --input`, err.Error())
		assert.Equal(t, []string{`config key "input" in config file "` + configPath + `", line 1, column 11`}, errlines.Origins(err))
	})
}

func TestFileTagAwareHelp(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Plain   conga.OptionalFlag[conga.File] `name:"plain"`
		Strict  conga.OptionalFlag[conga.File] `existing:"true" name:"strict"`
		Stdin   conga.OptionalFlag[conga.File] `existing:"true" name:"from"    stdin:"true"`
		Stdout  conga.OptionalFlag[conga.File] `name:"to"       stdout:"true"`
		DirPath conga.OptionalFlag[conga.Dir]  `existing:"true" name:"dirpath"`
	}

	var buffer bytes.Buffer

	app := conga.New[CLI]().Stdout(&buffer).Args([]string{"--help"})

	err := app.Run()

	assert.NoError(t, err)

	output := buffer.String()
	assert.Equal(t,
		"Usage:\n"+
			"  app [flags]\n\n"+
			"Flags:\n"+
			"      --plain=FILE   Path to a file\n"+
			"      --strict=FILE  Path to an existing file\n"+
			"      --from=FILE    Path to an existing file or '-' for stdin\n"+
			"      --to=FILE      Path to a file or '-' for stdout\n"+
			"      --dirpath=DIR  Path to an existing directory\n"+
			"      --help         Show help\n"+
			"      --version      Show version\n",
		output,
	)
}

// TaggedToken demonstrates a user-defined domain type that registers its own
// field tags, consumes them at decode time via UnmarshalTextWithContext, and
// validates the captured state.
type TaggedToken string

func (t *TaggedToken) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{
		{Name: "prefix", Kind: conga.TagKindBool, Excludes: []string{"raw"}},
		{Name: "raw", Kind: conga.TagKindBool},
	}
}

func (t *TaggedToken) UnmarshalTextWithContext(text []byte, decodeContext conga.DecodeContext) error {
	value := string(text)
	if decodeContext.Tags.Bool("prefix") {
		value = "token:" + value
	}

	*t = TaggedToken(value)

	return nil
}

func (t *TaggedToken) Validate(ctx context.Context) error {
	if strings.HasPrefix(string(*t), "token:") {
		return nil
	}

	return errors.New("token is missing the declared prefix")
}

func (t *TaggedToken) Help(tags conga.FieldTags) string {
	if tags.Bool("prefix") {
		return "API token (prefixed automatically)"
	}

	return "API token"
}

type TaggedTokenCLI struct {
	noopRunner

	Token conga.OptionalFlag[TaggedToken] `name:"token" prefix:"true"`
}

type TaggedTokenRawCLI struct {
	noopRunner

	Token conga.OptionalFlag[TaggedToken] `name:"token"`
}

type TaggedTokenExcludedCLI struct {
	noopRunner

	Token conga.OptionalFlag[TaggedToken] `name:"token" prefix:"true" raw:"true"`
}

type TaggedTokenBadValueCLI struct {
	noopRunner

	Token conga.OptionalFlag[TaggedToken] `name:"token" prefix:"yes"`
}

// PlainHookToken demonstrates a user-defined domain type whose string tag
// hook rejects values with a plain error, without referencing CONGA's
// internal schema sentinels.
type PlainHookToken string

func (p *PlainHookToken) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{
		{Name: "tier", Kind: conga.TagKindString, Validate: func(value string) error {
			if value == "gold" || value == "silver" {
				return nil
			}

			return errors.New("tier must be gold or silver")
		}},
	}
}

func (p *PlainHookToken) UnmarshalTextWithContext(text []byte, _ conga.DecodeContext) error {
	*p = PlainHookToken(text)

	return nil
}

type PlainHookTokenCLI struct {
	noopRunner

	Token conga.OptionalFlag[PlainHookToken] `name:"token" tier:"bronze"`
}

type SecretInput struct {
	Value string
}

func (s *SecretInput) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{
		{Name: "stdin", Kind: conga.TagKindBool},
		{Name: "prefix", Kind: conga.TagKindString},
	}
}

func (s *SecretInput) UnmarshalTextWithContext(text []byte, decodeContext conga.DecodeContext) error {
	var raw string

	if string(text) == "-" {
		if !decodeContext.Tags.Bool("stdin") {
			return errors.New("reading from stdin is not enabled for this field")
		}

		data, err := io.ReadAll(decodeContext.Stdin)
		if err != nil {
			return fmt.Errorf("reading secret from stdin: %w", err)
		}

		raw = strings.TrimSpace(string(data))
	} else {
		raw = string(text)
	}

	if prefix := decodeContext.Tags.String("prefix"); prefix != "" {
		if !strings.HasPrefix(raw, prefix) {
			return fmt.Errorf("secret must start with prefix %q", prefix)
		}
	}

	s.Value = raw

	return nil
}

type SecretInputCLI struct {
	noopRunner

	Token conga.RequiredFlag[SecretInput] `name:"token" prefix:"sk-" stdin:"true"`
}

type SecretInputNoStdinCLI struct {
	noopRunner

	Token conga.RequiredFlag[SecretInput] `name:"token" prefix:"sk-"`
}

func TestUserDefinedTaggedDomainType(t *testing.T) {
	t.Parallel()

	t.Run("tags are captured at parse time and validated", func(t *testing.T) {
		t.Parallel()

		cli := new(TaggedTokenCLI)
		app := conga.New(cli).Args([]string{"--token", "abc123"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "token:abc123", string(cli.Token.Get()))
	})

	t.Run("untagged parse leaves the value unconstrained and invalid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[TaggedTokenRawCLI]().Args([]string{"--token", "abc123"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `token is missing the declared prefix for flag --token`, err.Error())
	})

	t.Run("excluded tag combination rejected at schema build", func(t *testing.T) {
		t.Parallel()

		app := conga.New[TaggedTokenExcludedCLI]()

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct TaggedTokenExcludedCLI field Token: tag "prefix" cannot be combined with tag "raw"`, err.Error())
	})

	t.Run("invalid boolean tag value rejected at schema build", func(t *testing.T) {
		t.Parallel()

		app := conga.New[TaggedTokenBadValueCLI]()

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct TaggedTokenBadValueCLI field Token: tag "prefix" expects "true" or "false", got "yes"`, err.Error())
	})

	t.Run("string tag hook plain error is classified as a schema error", func(t *testing.T) {
		t.Parallel()

		app := conga.New[PlainHookTokenCLI]()

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct PlainHookTokenCLI field Token: tag "tier": tier must be gold or silver`, err.Error())
	})

	t.Run("help description is composed from the declared tags", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[TaggedTokenCLI]().Stdout(&buffer).Args([]string{"--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t,
			"Usage:\n"+
				"  app [flags]\n\n"+
				"Flags:\n"+
				"      --token=TAGGED-TOKEN  API token (prefixed automatically)\n"+
				"      --help                Show help\n"+
				"      --version             Show version\n",
			buffer.String(),
		)
	})
}

func TestDomainTypeArgDefaultHelp(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Limit conga.RequiredArg[conga.ByteSize] `name:"limit"`
	}

	var buffer bytes.Buffer

	app := conga.New[CLI]().Stdout(&buffer).Args([]string{"--help"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t,
		"Usage:\n"+
			"  app limit\n\n"+
			"Arguments:\n"+
			"  limit  Byte size (e.g., 10MiB, 1.5GB, 500KiB)\n\n"+
			"Flags:\n"+
			"      --help     Show help\n"+
			"      --version  Show version\n",
		buffer.String(),
	)
}

func TestFlagCandidateDescriptionFromDomainType(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[FileStdinCLI]().EnableCompletion().Stdout(&buffer).Args([]string{"__complete", "export", "--"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t,
		`{"candidates":[{"value":"--input","display":"--input","description":"Path to an existing file or '-' for stdin","style":"blue","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"--version","display":"--version","description":"Show version","tag":"longhand flags"},{"value":"--completion","display":"--completion","description":"Generate shell completion script","style":"blue","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		buffer.String(),
	)
}

func TestContextAwareTextUnmarshalerTagsAndStreams(t *testing.T) {
	t.Parallel()

	t.Run("valid direct token with matching prefix", func(t *testing.T) {
		t.Parallel()

		cli := new(SecretInputCLI)
		app := conga.New(cli).Args([]string{"--token", "sk-secret123"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "sk-secret123", cli.Token.Get().Value)
	})

	t.Run("token with invalid prefix is rejected", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SecretInputCLI]().Args([]string{"--token", "wrong-secret"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `secret must start with prefix "sk-" for flag --token`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("token read from stdin when stdin tag is enabled", func(t *testing.T) {
		t.Parallel()

		cli := new(SecretInputCLI)
		stdin := strings.NewReader("sk-streamed-secret\n")
		app := conga.New(cli).Stdin(stdin).Args([]string{"--token", "-"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "sk-streamed-secret", cli.Token.Get().Value)
	})

	t.Run("stdin rejected when stdin tag is omitted", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader("sk-streamed-secret\n")
		app := conga.New[SecretInputNoStdinCLI]().Stdin(stdin).Args([]string{"--token", "-"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "reading from stdin is not enabled for this field for flag --token", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})
}

// upstreamHost is a host that takes its URL scheme from the field's tag. Its
// TagSpecs has a value receiver.
type upstreamHost string

func (upstreamHost) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "scheme", Kind: conga.TagKindString}}
}

func (h *upstreamHost) UnmarshalTextWithContext(text []byte, decodeContext conga.DecodeContext) error {
	*h = upstreamHost(decodeContext.Tags.String("scheme") + "://" + string(text))

	return nil
}

type upstreamFlagCLI struct {
	noopRunner

	Upstream conga.OptionalFlag[*upstreamHost] `scheme:"https"`
}

type upstreamPlainFieldCLI struct {
	Fallback *upstreamHost
}

func (c *upstreamPlainFieldCLI) Run(_ context.Context, session *conga.Session) error {
	if c.Fallback == nil {
		_, err := io.WriteString(session.Stdout(), "no fallback upstream\n")

		return err
	}

	return nil
}

func TestTagSpecs_ValueReceiverOnPointerField(t *testing.T) {
	t.Parallel()

	t.Run("flag receives the declared tag", func(t *testing.T) {
		t.Parallel()

		cli := new(upstreamFlagCLI)
		app := conga.New(cli).Args([]string{"--upstream", "api.internal"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, upstreamHost("https://api.internal"), *cli.Upstream.Get())
	})

	t.Run("command with an untagged plain field runs", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[upstreamPlainFieldCLI]().Stdout(&buffer).Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "no fallback upstream\n", buffer.String())
	})
}

func writeFileForTest(t *testing.T, name string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	assert.NoError(t, os.WriteFile(path, []byte("payload"), 0600))

	return path
}
