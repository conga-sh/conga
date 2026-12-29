package errors_test

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/network"
	"github.com/conga-sh/conga/system"
	"github.com/conga-sh/conga/uri"
)

// lineOneCLI declares one flag per built-in parser whose failure carries
// pieces below its first line.
type lineOneCLI struct {
	noopRunner

	Enabled conga.OptionalFlag[bool]               `env:"L1_ENABLED" name:"enabled"`
	When    conga.OptionalFlag[time.Time]          `env:"L1_WHEN"    name:"when"`
	Site    conga.OptionalFlag[*url.URL]           `env:"L1_SITE"    name:"site"`
	Labels  conga.OptionalFlag[map[string]string]  `env:"L1_LABELS"  name:"labels"`
	Port    conga.OptionalFlag[network.Port]       `env:"L1_PORT"    name:"port"`
	Status  conga.OptionalFlag[network.HTTPStatus] `env:"L1_STATUS"  name:"status"`
	Process conga.OptionalFlag[system.PID]         `env:"L1_PID"     name:"pid"`
}

// lineOneFeatures declares the feature the feature-value case sets.
type lineOneFeatures struct {
	Level int `enum:"1,2"`
}

// lineOneFeatureCLI gates a flag behind a feature.
type lineOneFeatureCLI struct {
	noopRunner

	Features conga.Features[lineOneFeatures] `env:"L1_FEATURES" flag:"feature-gates"`
}

// lineOneSchemaCLI declares a tag the schema build rejects with a note and a
// hint.
type lineOneSchemaCLI struct {
	noopRunner

	Port conga.OptionalFlag[int] `bogus:"x" name:"port"`
}

// lineOneConfigCLI declares one flag a strict config document can misspell.
type lineOneConfigCLI struct {
	noopRunner

	Port conga.OptionalFlag[int] `name:"port"`
}

type lineOneCase struct {
	name     string
	args     []string
	environ  map[string]string
	expected string
}

func TestErrorLineOne_EveryTypeWithPieces(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"prot": 1}`)
	missingEnv := filepath.Join(t.TempDir(), "missing.env")

	runLineOneCases[outputCLI](t, []lineOneCase{
		{
			name:     "a usage error",
			args:     []string{"--level", "mid"},
			expected: `invalid value "mid" for flag --level`,
		},
	})

	t.Run("a feature value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[lineOneFeatureCLI]().
			EnableFeatures().
			Args([]string{"--feature-gates", "level=01"})

		err := app.RunContext(t.Context())

		assertLineOne(t, err, `invalid integer value "01" for feature "level"`, true)
	})

	t.Run("a schema", func(t *testing.T) {
		t.Parallel()

		app := conga.New[lineOneSchemaCLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertLineOne(t, err, `struct lineOneSchemaCLI field Port: unknown struct tag "bogus"`, true)
	})

	t.Run("a strict config document", func(t *testing.T) {
		t.Parallel()

		app := conga.New[lineOneConfigCLI]().
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args(nil)

		err := app.RunContext(t.Context())

		assertLineOne(t, err, `unknown key "prot" in command "app"`, true)
	})

	t.Run("a .env file", func(t *testing.T) {
		t.Parallel()

		app := conga.New[lineOneConfigCLI]().
			Dotenv(missingEnv).
			Args(nil)

		err := app.RunContext(t.Context())

		assertLineOne(t, err, `.env file "`+missingEnv+`" does not exist`, false)
	})

	t.Run("a missing config decoder", func(t *testing.T) {
		t.Parallel()

		app := conga.New[configFlagCLI]().Args([]string{"--config", "x.json"})

		err := app.RunContext(t.Context())

		assertLineOne(t, err, `flag --config requires a registered config decoder`, true)
	})

	t.Run("an unknown shell", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outputSubcommandCLI]().
			EnableCompletion().
			Args([]string{"completion", "bogus"})

		err := app.RunContext(t.Context())

		assertLineOne(t, err, `unknown shell "bogus"`, true)
	})
}

//nolint:paralleltest // uses t.Setenv
func TestErrorLineOne_EveryTypeWithPieces_Sequential(t *testing.T) {
	runLineOneCasesSequential[outputCLI](t, []lineOneCase{
		{
			name:     "a byte size",
			environ:  map[string]string{"TOOL_LIMIT": "5XB"},
			expected: `unknown byte size unit "XB" in "5XB" for flag --limit`,
		},
		{
			name:     "a duration",
			environ:  map[string]string{"TOOL_TIMEOUT": "30"},
			expected: `invalid duration "30" for flag --timeout`,
		},
		{
			name:     "an integer with a leading zero",
			environ:  map[string]string{"TOOL_MODE": "0755"},
			expected: `invalid unsigned integer value "0755" for flag --mode`,
		},
	})

	runLineOneCasesSequential[lineOneCLI](t, []lineOneCase{
		{
			name:     "a boolean",
			environ:  map[string]string{"L1_ENABLED": "maybe"},
			expected: `invalid boolean value "maybe" for flag --enabled`,
		},
		{
			name:     "a time",
			environ:  map[string]string{"L1_WHEN": "noon"},
			expected: `invalid time "noon" for flag --when`,
		},
		{
			name:     "a URL",
			environ:  map[string]string{"L1_SITE": "example.com"},
			expected: `invalid URL "example.com" for flag --site`,
		},
		{
			name:     "a map pair",
			environ:  map[string]string{"L1_LABELS": "novalue"},
			expected: `invalid key-value pair "novalue" for flag --labels`,
		},
		{
			name:     "a network port",
			environ:  map[string]string{"L1_PORT": "0"},
			expected: `invalid port "0" for flag --port`,
		},
		{
			name:     "an HTTP status",
			environ:  map[string]string{"L1_STATUS": "700"},
			expected: `invalid HTTP status "700" for flag --status`,
		},
		{
			name:     "a process ID",
			environ:  map[string]string{"L1_PID": "0"},
			expected: `invalid PID "0" for flag --pid`,
		},
	})
}

func runLineOneCases[T any](t *testing.T, cases []lineOneCase) {
	t.Helper()

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[T]().Args(testCase.args)

			err := app.RunContext(t.Context())

			assertLineOne(t, err, testCase.expected, true)
		})
	}
}

func runLineOneCasesSequential[T any](t *testing.T, cases []lineOneCase) {
	t.Helper()

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			for name, value := range testCase.environ {
				t.Setenv(name, value)
			}

			app := conga.New[T]().Use(uri.RegisterURL).Args(testCase.args)

			err := app.RunContext(t.Context())

			assertLineOne(t, err, testCase.expected, true)
		})
	}
}

func assertLineOne(t *testing.T, err error, expected string, expectPieces bool) {
	t.Helper()

	assert.Error(t, err)
	assert.Equal(t, expected, err.Error())
	assert.NotContains(t, err.Error(), "\n")

	resolved := conga.DiagnosticOf(err)

	assert.Equal(t, expected, resolved.Message())

	// The pieces exist, so their absence from line 1 means something. A
	// .env read failure names its file on line 1 and has none.
	hasPieces := resolved.Note() != "" || resolved.Hint() != "" || len(resolved.Origins()) > 0

	assert.Equal(t, expectPieces, hasPieces)
}

type pathMessagesCLI struct {
	noopRunner

	Config conga.ConfigFile               `name:"config-file"`
	Port   conga.OptionalFlag[int]        `env:"APP_PORT"     name:"port"`
	File   conga.OptionalFlag[conga.File] `existing:"true"    name:"file"`
	Dir    conga.OptionalFlag[conga.Dir]  `existing:"true"    name:"dir"`
	Exec   conga.OptionalFlag[conga.File] `executable:"true"  name:"exec"`
	Link   conga.OptionalFlag[conga.File] `name:"link"        symlink:"true"`
}

func backslashPath(t *testing.T, name string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)

	assert.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))

	return path
}

func writeBackslashFile(t *testing.T, name, content string) string {
	t.Helper()

	path := backslashPath(t, name)

	assert.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	return path
}

func TestPathMessages_SingleBackslashes(t *testing.T) {
	t.Parallel()

	newApp := func(args ...string) *conga.App[pathMessagesCLI] {
		return conga.New[pathMessagesCLI]().
			Name("app").
			RegisterDecoder(".json", json.Decode).
			RegisterDecoder(".yaml", json.Decode).
			Args(args)
	}

	t.Run("missing config file", func(t *testing.T) {
		t.Parallel()

		path := backslashPath(t, `conf\missing.json`)

		app := newApp("--config-file", path)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `config file "`+path+`" does not exist`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("unparsable config file", func(t *testing.T) {
		t.Parallel()

		path := writeBackslashFile(t, `conf\bad.json`, "{bad")
		_, decodeErr := json.Decode([]byte("{bad"))
		assert.Error(t, decodeErr)

		app := newApp("--config-file", path)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `cannot parse config file "`+path+`": `+decodeErr.Error(), err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, errlines.Note(decodeErr), errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("unsupported config extension", func(t *testing.T) {
		t.Parallel()

		path := writeBackslashFile(t, `conf\app.ini`, "x=1")

		app := newApp("--config-file", path)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `unsupported config file format ".ini" for "`+path+`"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("oversized config file", func(t *testing.T) {
		t.Parallel()

		path := backslashPath(t, `conf\huge.json`)
		file, createErr := os.Create(path)
		assert.NoError(t, createErr)
		assert.NoError(t, file.Truncate(16*1024*1024+1))
		assert.NoError(t, file.Close())

		app := newApp("--config-file", path)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `cannot read config file "`+path+`": file size limit exceeded: file size 16777217 bytes exceeds maximum limit of 16777216 bytes`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("two config candidates in search directory", func(t *testing.T) {
		t.Parallel()

		dir := backslashPath(t, `conf\tier`)
		assert.NoError(t, os.MkdirAll(dir, 0o700))
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "app.json"), []byte("{}"), 0o600))
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), []byte("{}"), 0o600))

		app := newApp().ConfigOptions(conga.ConfigPaths(dir))

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `multiple conflicting config files found in directory "`+dir+`": app.json, config.json`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("two config candidates for stem", func(t *testing.T) {
		t.Parallel()

		stem := backslashPath(t, `conf\app`)
		first := stem + ".json"
		second := stem + ".yaml"

		assert.NoError(t, os.WriteFile(first, []byte("{}"), 0o600))
		assert.NoError(t, os.WriteFile(second, []byte("{}"), 0o600))

		app := newApp().ConfigOptions(conga.ConfigPaths(stem))

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `multiple conflicting config files found for stem "`+stem+`": `+filepath.Base(first)+", "+filepath.Base(second), err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("bad config value origin", func(t *testing.T) {
		t.Parallel()

		path := writeBackslashFile(t, `conf\port.json`, `{"port": "x"}`)

		app := newApp("--config-file", path)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `invalid integer value "x" for flag --port`, err.Error())
		assert.Equal(t, []string{`config key "port" in config file "` + path + `", line 1, column 10`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("unknown config key origin", func(t *testing.T) {
		t.Parallel()

		path := writeBackslashFile(t, `conf\unknown.json`, `{"prot": 1}`)

		app := newApp("--config-file", path)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `unknown key "prot" in command "app"`, err.Error())
		assert.Equal(t, []string{`config file "` + path + `", line 1, column 2`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `did you mean "port"?`, errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("missing .env file", func(t *testing.T) {
		t.Parallel()

		path := backslashPath(t, `conf\missing.env`)

		app := newApp().Dotenv(path)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `.env file "`+path+`" does not exist`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run(".env file syntax error", func(t *testing.T) {
		t.Parallel()

		path := writeBackslashFile(t, `conf\bad.env`, "BROKEN\n")

		app := newApp().Dotenv(path)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `.env file "`+path+`", line 1: missing '=' in statement`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("oversized .env file", func(t *testing.T) {
		t.Parallel()

		path := backslashPath(t, `conf\huge.env`)
		file, createErr := os.Create(path)
		assert.NoError(t, createErr)
		assert.NoError(t, file.Truncate(16*1024*1024+1))
		assert.NoError(t, file.Close())

		app := newApp().Dotenv(path)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `cannot read .env file "`+path+`": file size limit exceeded: file size 16777217 bytes exceeds maximum limit of 16777216 bytes`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("missing file flag", func(t *testing.T) {
		t.Parallel()

		path := backslashPath(t, `conf\missing.txt`)

		app := newApp("--file", path)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `file "`+path+`" does not exist for flag --file`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
	})

	t.Run("directory given as file flag", func(t *testing.T) {
		t.Parallel()

		dir := backslashPath(t, `conf\dir`)
		assert.NoError(t, os.MkdirAll(dir, 0o700))

		app := newApp("--file", dir)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `"`+dir+`" is a directory, but a file was expected for flag --file`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
	})

	t.Run("file given as directory flag", func(t *testing.T) {
		t.Parallel()

		path := writeBackslashFile(t, `conf\plain.txt`, "hi")

		app := newApp("--dir", path)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `"`+path+`" is a file, but a directory was expected for flag --dir`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
	})

	t.Run("directory given as executable flag", func(t *testing.T) {
		t.Parallel()

		dir := backslashPath(t, `conf\bin`)
		assert.NoError(t, os.MkdirAll(dir, 0o700))

		app := newApp("--exec", dir)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `"`+dir+`" is a directory, but an executable file was expected for flag --exec`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
	})

	t.Run("not executable flag", func(t *testing.T) {
		t.Parallel()

		if runtime.GOOS == "windows" {
			t.Skip("execute bit is not checked on Windows")
		}

		path := writeBackslashFile(t, `conf\tool`, "#!/bin/sh\n")

		app := newApp("--exec", path)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `"`+path+`" is not executable for flag --exec`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
	})

	t.Run("not a symbolic link flag", func(t *testing.T) {
		t.Parallel()

		path := writeBackslashFile(t, `conf\target`, "hi")

		app := newApp("--link", path)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `"`+path+`" is not a symbolic link for flag --link`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
	})
}

//nolint:paralleltest // uses SetenvFunc(t.Setenv)
func TestPathMessages_SingleBackslashes_Sequential(t *testing.T) {
	t.Run("bad value from .env file", func(t *testing.T) {
		path := writeBackslashFile(t, `conf\values.env`, "APP_PORT=nope\n")

		app := conga.New[pathMessagesCLI]().
			Name("app").
			RegisterDecoder(".json", json.Decode).
			Dotenv(path).
			SetenvFunc(t.Setenv).
			Args(nil)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `invalid integer value "nope" for flag --port`, err.Error())
		assert.Equal(t, []string{`environment variable APP_PORT in .env file "` + path + `"`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("bad config-file variable from .env file", func(t *testing.T) {
		path := writeBackslashFile(t, `conf\cfg.env`, "APP_CONFIG=\" \"\n")

		app := conga.New[lineOneConfigCLI]().
			Name("app").
			EnvPrefix("APP").
			RegisterDecoder(".json", json.Decode).
			Dotenv(path).
			SetenvFunc(t.Setenv).
			Args(nil)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "empty value for environment variable APP_CONFIG", err.Error())
		assert.Equal(t, []string{`.env file "` + path + `"`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})
}
