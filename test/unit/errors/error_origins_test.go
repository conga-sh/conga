package errors_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/jsonwire"
)

// originCLI declares scalar, map and feature values that every origin
// source can supply.
type originCLI struct {
	noopRunner

	Config conga.ConfigFile `multi:"true" name:"config-file"`

	Port    conga.OptionalFlag[int]               `env:"TOOL_PORT"              name:"port"`
	Limits  conga.OptionalFlag[map[string]int]    `env:"TOOL_LIMITS"            name:"limits"`
	Input   conga.OptionalFlag[conga.File]        `env:"TOOL_INPUT"             existing:"true" name:"input"`
	Retries conga.OptionalFlag[int]               `default:"abc"                name:"retries"`
	Token   conga.OptionalFlag[conga.FileContent] `default:"/nonexistent/token" name:"token"`

	Count conga.OptionalArg[int] `default:"abc" name:"[count]"`
}

// originFeatureSet declares the features the origin tests set.
type originFeatureSet struct {
	Level int `enum:"1,2"`
}

// originFeatureCLI gates a flag behind a feature.
type originFeatureCLI struct {
	noopRunner

	Features conga.Features[originFeatureSet] `config:"experiments" env:"TOOL_FEATURES" flag:"feature-gates"`
}

// originBootstrapCLI binds a bootstrap flag from the .env file its bootstrap
// phase loads.
type originBootstrapCLI struct {
	noopRunner

	Retry conga.OptionalFlag[int] `bootstrap:"true" env:"TOOL_RETRY" name:"retry"`
}

func (c *originBootstrapCLI) Bootstrap(_ context.Context, b *conga.Bootstrap) error {
	return b.Dotenv(".env")
}

// originNoConfigFlagCLI has no ConfigFile field, so the app's prefix alone
// names its configuration file variable.
type originNoConfigFlagCLI struct {
	noopRunner

	Port conga.OptionalFlag[int] `name:"port"`
}

func originApp(path string) *conga.App[originCLI] {
	app := conga.New[originCLI]().Name("app").RegisterDecoder(".json", json.Decode)

	if path != "" {
		app = app.ConfigOptions(conga.ConfigExplicit(path))
	}

	return app
}

// tokenFile writes a token file and returns its path.
func tokenFile(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "token")

	assert.NoError(t, os.WriteFile(path, []byte("secret"), 0o600))

	return path
}

func TestErrorOrigins_ConfigFileMatrix(t *testing.T) {
	t.Parallel()

	t.Run("--config-file", func(t *testing.T) {
		t.Parallel()
		path := writeConfigFile(t, `{"port": "abc"}`)

		app := originApp("").
			Args([]string{
				"--config-file", path,
				"--retries", "1",
				"--token", "x",
				"5",
			})

		err := app.RunContext(t.Context())

		assert.Equal(t, `invalid integer value "abc" for flag --port`, err.Error())
		assert.Equal(t, []string{`config key "port" in config file "` + path + `", line 1, column 10`}, errlines.Origins(err))
	})

	t.Run("ConfigExplicit", func(t *testing.T) {
		t.Parallel()
		path := writeConfigFile(t, `{"port": "abc"}`)

		app := originApp(path).
			Args([]string{
				"--retries", "1",
				"--token", "x",
				"5",
			})

		err := app.RunContext(t.Context())

		assert.Equal(t, []string{`config key "port" in config file "` + path + `", line 1, column 10`}, errlines.Origins(err))
	})

	t.Run("search paths", func(t *testing.T) {
		t.Parallel()
		path := writeConfigFile(t, `{"port": "abc"}`)

		app := conga.New[originCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(path)).
			Args([]string{
				"--retries", "1",
				"--token", "x",
				"5",
			})

		err := app.RunContext(t.Context())

		assert.Equal(t, []string{`config key "port" in config file "` + path + `", line 1, column 10`}, errlines.Origins(err))
	})

	t.Run("cascading names the file that holds the bad value", func(t *testing.T) {
		t.Parallel()
		goodPath := writeConfigFile(t, `{"port": 1}`)
		badPath := writeConfigFile(t, `{"port": "abc"}`)

		app := conga.New[originCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(badPath, goodPath), conga.ConfigCascading()).
			Args([]string{
				"--retries", "1",
				"--token", "x",
				"5",
			})

		err := app.RunContext(t.Context())

		assert.Equal(t, []string{`config key "port" in config file "` + badPath + `", line 1, column 10`}, errlines.Origins(err))
	})
}

func TestErrorOrigins_ConfigFileMatrix_Sequential(t *testing.T) {
	t.Run("the variable of a prefix written without its underscore", func(t *testing.T) {
		path := writeConfigFile(t, `{"port": "abc"}`)

		t.Setenv("TOOL_CONFIG", path)

		app := conga.New[originNoConfigFlagCLI]().
			Name("app").
			RegisterDecoder(".json", json.Decode).
			EnvPrefix("TOOL").
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `invalid integer value "abc" for flag --port`, err.Error())
		assert.Equal(t, []string{`config key "port" in config file "` + path + `", line 1, column 10`}, errlines.Origins(err))
	})

	t.Run("the config file environment variable", func(t *testing.T) {
		path := writeConfigFile(t, `{"port": "abc"}`)

		t.Setenv("TOOL_CONFIG", path)

		app := originApp("").
			EnvPrefix("TOOL_").
			Args([]string{
				"--retries", "1",
				"--token", "x",
				"5",
			})

		err := app.RunContext(t.Context())

		assert.Equal(t, []string{`config key "port" in config file "` + path + `", line 1, column 10`}, errlines.Origins(err))
	})

	t.Run("the XDG tier", func(t *testing.T) {
		directory := t.TempDir()

		t.Setenv("XDG_CONFIG_HOME", directory)

		assert.NoError(t, os.MkdirAll(filepath.Join(directory, "tool"), 0o700))

		path := filepath.Join(directory, "tool", "config.json")

		assert.NoError(t, os.WriteFile(path, []byte(`{"port": "abc"}`), 0o600))

		app := conga.New[originCLI]().
			Name("tool").
			RegisterDecoder(".json", json.Decode).
			Args([]string{
				"--retries", "1",
				"--token", "x",
				"5",
			})

		err := app.RunContext(t.Context())

		assert.Equal(t, []string{`config key "port" in config file "` + path + `", line 1, column 10`}, errlines.Origins(err))
	})

	t.Run("a relative path is shown as typed", func(t *testing.T) {
		t.Chdir(t.TempDir())

		assert.NoError(t, os.WriteFile("tool.json", []byte(`{"port": "abc"}`), 0o600))

		app := originApp("tool.json").
			Args([]string{
				"--retries", "1",
				"--token", "x",
				"5",
			})

		err := app.RunContext(t.Context())

		assert.Equal(t, []string{`config key "port" in config file "tool.json", line 1, column 10`}, errlines.Origins(err))
	})
}

func TestErrorOrigins_MapEntryFromConfigFile(t *testing.T) {
	t.Parallel()

	path := writeConfigFile(t, `{"limits": {"a": "x"}}`)

	app := originApp(path).
		Args([]string{
			"--retries", "1",
			"--token", "x",
			"5",
		})

	err := app.RunContext(t.Context())

	assert.Equal(t, `value for key "a": invalid integer value "x" for flag --limits`, err.Error())
	assert.Equal(t, []string{`config key "limits" in config file "` + path + `", line 1, column 18`}, errlines.Origins(err))
}

func TestErrorOrigins_Defaults(t *testing.T) {
	t.Parallel()

	t.Run("a static default that does not parse", func(t *testing.T) {
		t.Parallel()

		app := originApp("").
			Args([]string{
				"--token", "x",
				"5",
			})

		err := app.RunContext(t.Context())

		assert.Equal(t, `invalid integer value "abc" for flag --retries`, err.Error())
		assert.Equal(t, []string{"default value"}, errlines.Origins(err))
	})

	t.Run("an environment-dependent default", func(t *testing.T) {
		t.Parallel()

		app := originApp("").
			Args([]string{
				"--retries", "1",
				"5",
			})

		err := app.RunContext(t.Context())

		assert.Equal(t, `file "/nonexistent/token" does not exist for flag --token`, err.Error())
		assert.Equal(t, []string{"default value"}, errlines.Origins(err))
	})

	t.Run("a positional argument default", func(t *testing.T) {
		t.Parallel()

		app := originApp("").
			Args([]string{
				"--retries", "1",
				"--token", tokenFile(t),
			})

		err := app.RunContext(t.Context())

		assert.Equal(t, "invalid integer value \"abc\" for argument [count]", err.Error())
		assert.Equal(t, []string{"default value"}, errlines.Origins(err))
	})
}

type originDocumentCLI struct {
	noopRunner

	Host     conga.OptionalFlag[string] `default:"localhost"`
	Port     conga.OptionalFlag[int]    `default:"8000"`
	document *conga.ConfigDocument
}

func (c *originDocumentCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func TestErrorOrigins_Documents(t *testing.T) {
	t.Parallel()

	t.Run("a document label", func(t *testing.T) {
		t.Parallel()

		var document conga.ConfigDocument
		document.From("profile dev").String("port", "abc")

		cli := new(originDocumentCLI)
		cli.document = &document
		app := conga.New(cli).Name("app").Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, `invalid integer value "abc" for flag --port`, err.Error())
		assert.Equal(t, []string{`config key "port" set by profile dev`}, errlines.Origins(err))
	})

	t.Run("a scoped document value", func(t *testing.T) {
		t.Parallel()

		var document conga.ConfigDocument
		document.From("profiles.yaml").Scope("dev").String("port", "abc")

		cli := new(originDocumentCLI)
		cli.document = &document
		app := conga.New(cli).Name("app").Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, `invalid integer value "abc" for flag --port`, err.Error())
		assert.Equal(t, []string{`config key "port" set by profiles.yaml › dev`}, errlines.Origins(err))
	})

	t.Run("a document value with an empty origin", func(t *testing.T) {
		t.Parallel()

		var document conga.ConfigDocument
		document.From("").String("port", "abc")

		cli := new(originDocumentCLI)
		cli.document = &document
		app := conga.New(cli).Name("app").Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, `invalid integer value "abc" for flag --port`, err.Error())
		assert.Equal(t, []string{`config key "port"`}, errlines.Origins(err))
	})

	t.Run("a document with an unknown key names the label alone", func(t *testing.T) {
		t.Parallel()

		var document conga.ConfigDocument
		document.From("profile dev").String("prot", "1")

		cli := new(originDocumentCLI)
		cli.document = &document
		app := conga.New(cli).Name("app").Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, `unknown key "prot" in command "app"`, err.Error())
		assert.Equal(t, []string{"set by profile dev"}, errlines.Origins(err))
		assert.Equal(t, `did you mean "port"?`, errlines.Hint(err))
	})

	t.Run("a scoped document with an unknown key names the label and scope", func(t *testing.T) {
		t.Parallel()

		var document conga.ConfigDocument
		document.From("profiles.yaml").Scope("dev").String("prot", "1")

		cli := new(originDocumentCLI)
		cli.document = &document
		app := conga.New(cli).Name("app").Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, `unknown key "prot" in command "app"`, err.Error())
		assert.Equal(t, []string{"set by profiles.yaml › dev"}, errlines.Origins(err))
	})

	t.Run("a document with an empty origin and an unknown key has no origin line", func(t *testing.T) {
		t.Parallel()

		var document conga.ConfigDocument
		document.From("").String("prot", "1")

		cli := new(originDocumentCLI)
		cli.document = &document
		app := conga.New(cli).Name("app").Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, `unknown key "prot" in command "app"`, err.Error())
		assert.Zero(t, errlines.Origins(err))
	})
}

func TestErrorOrigins_WholeFileErrors(t *testing.T) {
	t.Parallel()

	t.Run("an unknown key names the config file", func(t *testing.T) {
		t.Parallel()
		path := writeConfigFile(t, `{"prot": 1}`)

		app := originApp(path).Args([]string{"5"})

		err := app.RunContext(t.Context())

		assert.Equal(t, `unknown key "prot" in command "app"`, err.Error())
		assert.Equal(t, []string{`config file "` + path + `", line 1, column 2`}, errlines.Origins(err))
		assert.Equal(t, `did you mean "port"?`, errlines.Hint(err))
	})

	t.Run("cannot parse names the file in line one and adds no origin line", func(t *testing.T) {
		t.Parallel()
		path := writeConfigFile(t, `{not json`)

		_, decodeErr := json.Decode([]byte(`{not json`))
		assert.Error(t, decodeErr)

		app := originApp(path).Args([]string{"5"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, fmt.Sprintf("cannot parse config file %s: %s", `"`+path+`"`, decodeErr.Error()), err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("cannot read names the file in line one and adds no origin line", func(t *testing.T) {
		t.Parallel()
		missingPath := filepath.Join(t.TempDir(), "missing.json")

		app := originApp(missingPath).Args([]string{"5"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `config file "`+missingPath+`" does not exist`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("an unsupported format names the file in line one and adds no origin line", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "tool.ini")

		assert.NoError(t, os.WriteFile(path, []byte("x"), 0o600))

		app := originApp(path).Args([]string{"5"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `unsupported config file format ".ini" for "`+path+`"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})
}

func TestErrorOrigins_WholeFileErrors_Sequential(t *testing.T) {
	t.Run("conflicting config files name the directory in line one and add no origin line", func(t *testing.T) {
		directory := t.TempDir()

		t.Setenv("XDG_CONFIG_HOME", directory)

		assert.NoError(t, os.MkdirAll(filepath.Join(directory, "tool"), 0o700))
		assert.NoError(t, os.WriteFile(filepath.Join(directory, "tool", "config.json"), []byte(`{}`), 0o600))
		assert.NoError(t, os.WriteFile(filepath.Join(directory, "tool", "tool.json"), []byte(`{}`), 0o600))

		app := conga.New[originCLI]().
			Name("tool").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"5"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `multiple conflicting config files found in directory "`+filepath.Join(directory, "tool")+`": config.json, tool.json`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})
}

func TestErrorOrigins_Features(t *testing.T) {
	t.Parallel()

	t.Run("an invalid feature value from the config file names the file", func(t *testing.T) {
		t.Parallel()
		path := writeConfigFile(t, `{"experiments": {"level": "9"}}`)

		app := conga.New[originFeatureCLI]().
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, `invalid value "9" for feature "level"`, err.Error())
		assert.Equal(t, []string{`config key "experiments.level" in config file "` + path + `", line 1, column 27`}, errlines.Origins(err))
		assert.Equal(t, "accepted values: 0, 1, 2", errlines.Note(err))
	})

	t.Run("a feature value 01 reads the integer note", func(t *testing.T) {
		t.Parallel()

		app := conga.New[originFeatureCLI]().EnableFeatures().Args([]string{"--feature-gates", "level=01"})

		err := app.RunContext(t.Context())

		assert.Equal(t, `invalid integer value "01" for feature "level"`, err.Error())
		assert.Equal(t, "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("an unknown feature suggestion is quoted", func(t *testing.T) {
		t.Parallel()

		app := conga.New[originFeatureCLI]().EnableFeatures().Args([]string{"--feature-gates", "levle=1"}) //nolint:misspell // intentionally misspelled feature name

		err := app.RunContext(t.Context())

		assert.Equal(t, `unknown feature "levle"`, err.Error()) //nolint:misspell // intentionally misspelled feature name
		assert.Equal(t, `did you mean "level"?`, errlines.Hint(err))
	})
}

//nolint:paralleltest // subtests mutate the process environment with t.Setenv
func TestErrorOrigins_Features_Sequential(t *testing.T) {
	t.Run("an invalid feature value from a .env file names the file", func(t *testing.T) {
		envPath := filepath.Join(t.TempDir(), ".env.local")

		assert.NoError(t, os.WriteFile(envPath, []byte("TOOL_FEATURES=level=9\n"), 0o600))

		app := conga.New[originFeatureCLI]().
			EnableFeatures().
			Dotenv(envPath).
			SetenvFunc(t.Setenv).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, `invalid value "9" for feature "level"`, err.Error())
		assert.Equal(t, []string{`environment variable TOOL_FEATURES in .env file "` + envPath + `"`}, errlines.Origins(err))
	})

	t.Run("an unknown feature from a .env file names the file", func(t *testing.T) {
		envPath := filepath.Join(t.TempDir(), ".env.local")

		assert.NoError(t, os.WriteFile(envPath, []byte("TOOL_FEATURES=levle=1\n"), 0o600)) //nolint:misspell // intentionally misspelled feature name

		app := conga.New[originFeatureCLI]().
			EnableFeatures().
			Dotenv(envPath).
			SetenvFunc(t.Setenv).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, `unknown feature "levle"`, err.Error()) //nolint:misspell // intentionally misspelled feature name
		assert.Equal(t, []string{`environment variable TOOL_FEATURES in .env file "` + envPath + `"`}, errlines.Origins(err))
	})
}

//nolint:paralleltest // subtests mutate the process environment with t.Setenv
func TestErrorOrigins_Dotenv(t *testing.T) {
	t.Run("a bad value from App.Dotenv names the file", func(t *testing.T) {
		envPath := filepath.Join(t.TempDir(), ".env.local")

		assert.NoError(t, os.WriteFile(envPath, []byte("TOOL_PORT=abc\n"), 0o600))

		app := originApp("").
			Dotenv(envPath).
			SetenvFunc(t.Setenv).
			Args([]string{
				"--retries", "1",
				"--token", "x",
				"5",
			})

		err := app.RunContext(t.Context())

		assert.Equal(t, []string{`environment variable TOOL_PORT in .env file "` + envPath + `"`}, errlines.Origins(err))
	})

	t.Run("a later .env file that overrides an earlier one is the named file", func(t *testing.T) {
		directory := t.TempDir()
		first := filepath.Join(directory, ".env")
		second := filepath.Join(directory, ".env.local")

		assert.NoError(t, os.WriteFile(first, []byte("TOOL_PORT=1\n"), 0o600))
		assert.NoError(t, os.WriteFile(second, []byte("TOOL_PORT=abc\n"), 0o600))

		app := originApp("").
			Dotenv(first, second).
			SetenvFunc(t.Setenv).
			Args([]string{
				"--retries", "1",
				"--token", "x",
				"5",
			})

		err := app.RunContext(t.Context())

		assert.Equal(t, []string{`environment variable TOOL_PORT in .env file "` + second + `"`}, errlines.Origins(err))
	})

	t.Run("a variable the shell already exported names no file", func(t *testing.T) {
		envPath := filepath.Join(t.TempDir(), ".env")

		assert.NoError(t, os.WriteFile(envPath, []byte("TOOL_PORT=1\n"), 0o600))

		t.Setenv("TOOL_PORT", "abc")

		app := originApp("").
			Dotenv(envPath).
			SetenvFunc(t.Setenv).
			Args([]string{
				"--retries", "1",
				"--token", "x",
				"5",
			})

		err := app.RunContext(t.Context())

		assert.Equal(t, []string{"environment variable TOOL_PORT"}, errlines.Origins(err))
	})

	t.Run("a map flag from a .env file names the file", func(t *testing.T) {
		envPath := filepath.Join(t.TempDir(), ".env")

		assert.NoError(t, os.WriteFile(envPath, []byte("TOOL_LIMITS=a=x\n"), 0o600))

		app := originApp("").
			Dotenv(envPath).
			SetenvFunc(t.Setenv).
			Args([]string{
				"--retries", "1",
				"--token", "x",
				"5",
			})

		err := app.RunContext(t.Context())

		assert.Equal(t, []string{`environment variable TOOL_LIMITS in .env file "` + envPath + `"`}, errlines.Origins(err))
	})

	t.Run("a bootstrap flag from a .env file names the file", func(t *testing.T) {
		t.Chdir(t.TempDir())

		assert.NoError(t, os.WriteFile(".env", []byte("TOOL_RETRY=abc\n"), 0o600))

		app := conga.New[originBootstrapCLI]().
			Name("app").
			SetenvFunc(t.Setenv).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, `invalid integer value "abc" for flag --retry`, err.Error())
		assert.Equal(t, []string{`environment variable TOOL_RETRY in .env file ".env"`}, errlines.Origins(err))
	})

	t.Run("an xor conflict from a .env file names the file", func(t *testing.T) {
		envPath := filepath.Join(t.TempDir(), ".env")

		assert.NoError(t, os.WriteFile(envPath, []byte("TOOL_TO_FILE=out.txt\n"), 0o600))

		app := conga.New[outputGroupCLI]().
			Dotenv(envPath).
			SetenvFunc(t.Setenv).
			Args([]string{"--to-url", "https://example.com"})

		err := app.RunContext(t.Context())

		assert.Equal(t, []string{`--to-file: environment variable TOOL_TO_FILE in .env file "` + envPath + `"`}, errlines.Origins(err))
	})

	t.Run("cannot read names the file in line one and adds no origin line", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing.env")

		app := originApp("").Dotenv(missing).SetenvFunc(t.Setenv).Args([]string{"5"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `.env file "`+missing+`" does not exist`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("cannot parse names the file in line one and adds no origin line", func(t *testing.T) {
		broken := filepath.Join(t.TempDir(), "broken.env")

		assert.NoError(t, os.WriteFile(broken, []byte("='unterminated\n"), 0o600))

		app := originApp("").Dotenv(broken).SetenvFunc(t.Setenv).Args([]string{"5"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `.env file "`+broken+`", line 1: empty key name`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})
}

func TestErrorOrigins_PostBindConstraints(t *testing.T) {
	t.Parallel()

	type rangeCLI struct {
		noopRunner

		Size conga.OptionalFlag[int] `env:"TOOL_SIZE" name:"size" range:"1..10"`
	}

	t.Run("a range violation from a config file names the file", func(t *testing.T) {
		t.Parallel()
		path := writeConfigFile(t, `{"size": 11}`)

		app := conga.New[rangeCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, "value 11 is out of range [1..10] for flag --size", err.Error())
		assert.Equal(t, []string{`config key "size" in config file "` + path + `", line 1, column 10`}, errlines.Origins(err))
	})
}

//nolint:paralleltest // subtests mutate the process environment with t.Setenv
func TestErrorOrigins_PostBindConstraints_Sequential(t *testing.T) {
	type rangeCLI struct {
		noopRunner

		Size conga.OptionalFlag[int] `env:"TOOL_SIZE" name:"size" range:"1..10"`
	}

	t.Run("a range violation from a .env file names the file", func(t *testing.T) {
		envPath := filepath.Join(t.TempDir(), ".env")

		assert.NoError(t, os.WriteFile(envPath, []byte("TOOL_SIZE=11\n"), 0o600))

		app := conga.New[rangeCLI]().
			Dotenv(envPath).
			SetenvFunc(t.Setenv).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, []string{`environment variable TOOL_SIZE in .env file "` + envPath + `"`}, errlines.Origins(err))
	})
}

func TestErrorOrigins_SelfValidator(t *testing.T) {
	t.Parallel()

	type existingCLI struct {
		noopRunner

		Input conga.OptionalFlag[conga.File] `env:"TOOL_INPUT" existing:"true" name:"input"`
	}

	t.Run("a config value names the file", func(t *testing.T) {
		t.Parallel()
		missing := filepath.Join(t.TempDir(), "missing.txt")
		path := writeConfigFile(t, `{"input": `+string(jsonwire.AppendString(nil, missing))+`}`)

		app := conga.New[existingCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, []string{`config key "input" in config file "` + path + `", line 1, column 11`}, errlines.Origins(err))
	})
}

//nolint:paralleltest // subtests mutate the process environment with t.Setenv
func TestErrorOrigins_SelfValidator_Sequential(t *testing.T) {
	type existingCLI struct {
		noopRunner

		Input conga.OptionalFlag[conga.File] `env:"TOOL_INPUT" existing:"true" name:"input"`
	}

	t.Run("a .env value names the .env file", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing.txt")
		envPath := filepath.Join(t.TempDir(), ".env")

		assert.NoError(t, os.WriteFile(envPath, []byte("TOOL_INPUT="+missing+"\n"), 0o600))

		app := conga.New[existingCLI]().
			Dotenv(envPath).
			SetenvFunc(t.Setenv).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, []string{`environment variable TOOL_INPUT in .env file "` + envPath + `"`}, errlines.Origins(err))
	})
}

func TestErrorOrigins_PositionalArgumentCommandLineNamesNoOrigin(t *testing.T) {
	t.Parallel()

	app := originApp("").
		Args([]string{
			"--retries", "1",
			"--token", tokenFile(t),
			"abc",
		})

	err := app.RunContext(t.Context())

	assert.Equal(t, `invalid integer value "abc" for argument [count]`, err.Error())
	assert.Zero(t, errlines.Origins(err))
}

func TestErrorOutput_CompletionBadShellKeepsTheNote(t *testing.T) {
	t.Parallel()

	app := conga.New[outputSubcommandCLI]().EnableCompletion().Args([]string{"completion", "bogus"})

	err := app.RunContext(t.Context())

	usage := assertx.ErrorAs[*conga.UsageError](t, err)

	assert.Equal(t, `unknown shell "bogus"`, err.Error())
	assert.Equal(t, "supported shells: bash, elvish, fish, nushell, powershell, zsh", usage.Note())
}

// wholeMapSelfValidator is a map type with a whole-map SelfValidator.
type wholeMapSelfValidator map[string]string

type lowerOriginKey string

func (k *lowerOriginKey) UnmarshalText(text []byte) error {
	*k = lowerOriginKey(strings.ToLower(string(text)))

	return nil
}

func (m wholeMapSelfValidator) Validate(_ context.Context) error {
	return errors.New("map policy rejected")
}

type mapDocumentGroupCLI struct {
	noopRunner

	Labels conga.OptionalFlag[map[string]int] `name:"labels" xor:"target"`
	Target conga.OptionalFlag[string]         `name:"target" xor:"target"`
}

func (c *mapDocumentGroupCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	var document conga.ConfigDocument
	document.From("profiles.yaml").Scope("dev").Map("labels", map[string]string{"env": "1"})
	handle.SetConfig(&document)

	return nil
}

type mapDocumentFilesCLI struct {
	noopRunner

	Files conga.OptionalFlag[map[string]conga.File] `existing:"true" name:"files"`
}

func (c *mapDocumentFilesCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	var document conga.ConfigDocument
	document.From("profile dev").Map("files", map[string]string{"main": "/nonexistent/missing.txt"})
	handle.SetConfig(&document)

	return nil
}

func TestErrorOrigins_MapFlagConfigAndDocument(t *testing.T) {
	t.Parallel()

	type mapGroupCLI struct {
		noopRunner

		Labels conga.OptionalFlag[map[string]int] `name:"labels" xor:"target"`
		Target conga.OptionalFlag[string]         `name:"target" xor:"target"`
	}

	t.Run("xor group conflict with a map flag from a config file names the file", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, `{"labels": {"env": 1}}`)

		app := conga.New[mapGroupCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{"--target", "prod"})

		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, []string{`--labels: config key "labels" in config file "` + path + `", line 1, column 20`}, errlines.Origins(err))
	})

	t.Run("xor group conflict with a map flag from a scoped ConfigDocument names the document", func(t *testing.T) {
		t.Parallel()

		app := conga.New[mapDocumentGroupCLI]().Args([]string{"--target", "prod"})

		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "flags --labels and --target are mutually exclusive", err.Error())
		assert.Equal(t, []string{`--labels: config key "labels" set by profiles.yaml › dev`}, errlines.Origins(err))
	})

	t.Run("xor group conflict with a map flag merged across cascading config files drops the file name", func(t *testing.T) {
		t.Parallel()

		first := writeConfigFile(t, `{"labels": {"a": 1}}`)
		second := writeConfigFile(t, `{"labels": {"b": 2}}`)

		type cascadingMapGroupCLI struct {
			noopRunner

			Config conga.ConfigFile                   `multi:"true"  name:"config-file"`
			Labels conga.OptionalFlag[map[string]int] `name:"labels" xor:"target"`
			Target conga.OptionalFlag[string]         `name:"target" xor:"target"`
		}

		app := conga.New[cascadingMapGroupCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(first, second), conga.ConfigCascading()).
			Args([]string{"--target", "prod"})

		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, []string{`--labels: config key "labels"`}, errlines.Origins(err))
	})

	t.Run("xor group conflict with a map flag replaced across spellings names the nearer file", func(t *testing.T) {
		t.Parallel()

		far := writeConfigFile(t, `{"limits": {"cpu": 2}}`)
		near := writeConfigFile(t, `{"limits": {"CPU": 1}}`)

		type cascadingSpellingGroupCLI struct {
			noopRunner

			Config conga.ConfigFile                           `multi:"true"  name:"config-file"`
			Limits conga.OptionalFlag[map[lowerOriginKey]int] `name:"limits" xor:"target"`
			Target conga.OptionalFlag[string]                 `name:"target" xor:"target"`
		}

		app := conga.New[cascadingSpellingGroupCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(near, far), conga.ConfigCascading()).
			Args([]string{"--target", "prod"})

		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "flags --limits and --target are mutually exclusive", err.Error())
		assert.Equal(t, []string{`--limits: config key "limits" in config file "` + near + `", line 1, column 20`}, errlines.Origins(err))
	})

	t.Run("whole-map SelfValidator from a single config file names the file", func(t *testing.T) {
		t.Parallel()

		type wholeMapCLI struct {
			noopRunner

			Limits conga.OptionalFlag[wholeMapSelfValidator] `name:"limits"`
		}

		path := writeConfigFile(t, `{"limits": {"cpu": "2"}}`)

		app := conga.New[wholeMapCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, `map policy rejected for flag --limits`, err.Error())
		assert.Equal(t, []string{`config key "limits" in config file "` + path + `", line 1, column 20`}, errlines.Origins(err))
	})

	t.Run("map[string]conga.File from a ConfigDocument names the document", func(t *testing.T) {
		t.Parallel()

		app := conga.New[mapDocumentFilesCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Equal(t, `file "/nonexistent/missing.txt" does not exist for flag --files entry "main"`, err.Error())
		assert.Equal(t, []string{`config key "files" set by profile dev`}, errlines.Origins(err))
	})

	t.Run("whole-map SelfValidator keeps the highest tier over a config entry", func(t *testing.T) {
		t.Parallel()

		type wholeMapCLI struct {
			noopRunner

			Limits conga.OptionalFlag[wholeMapSelfValidator] `name:"limits"`
		}

		path := writeConfigFile(t, `{"limits": {"cpu": "2"}}`)

		app := conga.New[wholeMapCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{"--limits", "mem=3"})

		err := app.RunContext(t.Context())

		assert.Equal(t, `map policy rejected for flag --limits`, err.Error())
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Zero(t, errlines.Origins(err))
	})
}

type mapEntryFilesCLI struct {
	noopRunner

	Files conga.OptionalFlag[map[string]conga.File] `env:"ME_FILES" existing:"true" name:"files"`
}

type mapEntryDirsCLI struct {
	noopRunner

	Dirs conga.OptionalFlag[map[string]conga.Dir] `env:"ME_DIRS" existing:"true" name:"dirs"`
}

type mapEntryScoresCLI struct {
	noopRunner

	Scores conga.OptionalFlag[map[string]SelfValidatingScore] `env:"ME_SCORES" name:"scores"`
}

type mapEntryDocFilesCLI struct {
	noopRunner

	Files conga.OptionalFlag[map[string]conga.File] `env:"ME_FILES" existing:"true" name:"files"`
}

func (c *mapEntryDocFilesCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	var document conga.ConfigDocument
	document.From("profile dev").Map("files", map[string]string{"b": "/nope"})
	handle.SetConfig(&document)

	return nil
}

type mapEntryDocDirsCLI struct {
	noopRunner

	Dirs conga.OptionalFlag[map[string]conga.Dir] `env:"ME_DIRS" existing:"true" name:"dirs"`
}

func (c *mapEntryDocDirsCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	var document conga.ConfigDocument
	document.From("profile dev").Map("dirs", map[string]string{"b": "/nope"})
	handle.SetConfig(&document)

	return nil
}

type mapEntryDocScoresCLI struct {
	noopRunner

	Scores conga.OptionalFlag[map[string]SelfValidatingScore] `env:"ME_SCORES" name:"scores"`
}

func (c *mapEntryDocScoresCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	var document conga.ConfigDocument
	document.From("profile dev").Map("scores", map[string]string{"b": "999"})
	handle.SetConfig(&document)

	return nil
}

// mapEntryMeta describes one map element type for the attribution matrix: a
// passing entry "a" and a failing entry "b" from each source.
type mapEntryMeta struct {
	flagName    string
	envName     string
	configKey   string
	column      int
	valid       string
	bad         string
	wantMessage string
	wantCause   string
}

func assertMapEntryError[T any](t *testing.T, app *conga.App[T], wantMessage, wantCause string, wantOrigins []string, wantUsage bool, wantExit int) {
	t.Helper()

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, wantMessage, err.Error())

	assert.EqualError(t, errors.Unwrap(err), wantCause)

	if wantOrigins == nil {
		assert.Zero(t, errlines.Origins(err))
	} else {
		assert.Equal(t, wantOrigins, errlines.Origins(err))
	}

	_, isUsage := errors.AsType[*conga.UsageError](err)
	assert.Equal(t, wantUsage, isUsage)
	assert.Equal(t, wantExit, app.ExitCode(err))
	assert.Equal(t, "", app.UsageBlock(err))
}

func runMapEntryParallel[T any, DocT any](t *testing.T, meta mapEntryMeta) {
	t.Helper()

	configJSON := `{"` + meta.configKey + `": {"b": "` + meta.bad + `"}}`
	validArg := "a=" + meta.valid
	badArg := "b=" + meta.bad

	t.Run("command line", func(t *testing.T) {
		t.Parallel()

		app := conga.New[T]().Args([]string{"--" + meta.flagName, validArg + "," + badArg})

		assertMapEntryError(t, app, meta.wantMessage, meta.wantCause, nil, true, 2)
	})

	t.Run("config file under a command-line entry", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, configJSON)

		app := conga.New[T]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{"--" + meta.flagName, validArg})

		assertMapEntryError(
			t,
			app,
			meta.wantMessage,
			meta.wantCause,
			[]string{`config key "` + meta.configKey + `" in config file "` + path + `", line 1, column ` + strconv.Itoa(meta.column)},
			false,
			1,
		)
	})

	t.Run("config document under a command-line entry", func(t *testing.T) {
		t.Parallel()

		app := conga.New[DocT]().Args([]string{"--" + meta.flagName, validArg})

		assertMapEntryError(
			t,
			app,
			meta.wantMessage,
			meta.wantCause,
			[]string{`config key "` + meta.configKey + `" set by profile dev`},
			false,
			1,
		)
	})
}

func runMapEntrySequential[T any](t *testing.T, meta mapEntryMeta) {
	t.Helper()

	configJSON := `{"` + meta.configKey + `": {"b": "` + meta.bad + `"}}`
	validArg := "a=" + meta.valid
	badArg := "b=" + meta.bad

	t.Run("environment variable under a command-line entry", func(t *testing.T) {
		t.Setenv(meta.envName, badArg)

		app := conga.New[T]().Args([]string{"--" + meta.flagName, validArg})

		assertMapEntryError(
			t,
			app,
			meta.wantMessage,
			meta.wantCause,
			[]string{`environment variable ` + meta.envName},
			false,
			1,
		)
	})

	t.Run(".env file under a command-line entry", func(t *testing.T) {
		envPath := filepath.Join(t.TempDir(), ".env")
		assert.NoError(t, os.WriteFile(envPath, []byte(meta.envName+"="+badArg+"\n"), 0o600))

		app := conga.New[T]().
			Dotenv(envPath).
			SetenvFunc(t.Setenv).
			Args([]string{"--" + meta.flagName, validArg})

		assertMapEntryError(
			t,
			app,
			meta.wantMessage,
			meta.wantCause,
			[]string{`environment variable ` + meta.envName + ` in .env file "` + envPath + `"`},
			false,
			1,
		)
	})

	t.Run("search tier config under a command-line entry", func(t *testing.T) {
		directory := t.TempDir()

		t.Setenv("XDG_CONFIG_HOME", directory)

		assert.NoError(t, os.MkdirAll(filepath.Join(directory, "meentry"), 0o700))

		path := filepath.Join(directory, "meentry", "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(configJSON), 0o600))

		app := conga.New[T]().
			Name("meentry").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--" + meta.flagName, validArg})

		assertMapEntryError(
			t,
			app,
			meta.wantMessage,
			meta.wantCause,
			[]string{`config key "` + meta.configKey + `" in config file "` + path + `", line 1, column ` + strconv.Itoa(meta.column)},
			false,
			1,
		)
	})
}

func mapEntryValidFixtures(t *testing.T) (string, string) {
	t.Helper()

	var validFile, validDir string

	validFile = filepath.Join(t.TempDir(), "a.txt")
	assert.NoError(t, os.WriteFile(validFile, []byte("ok"), 0o600))

	validDir = t.TempDir()

	return validFile, validDir
}

func mapEntryFileMeta(validFile string) mapEntryMeta {
	return mapEntryMeta{
		flagName:    "files",
		envName:     "ME_FILES",
		configKey:   "files",
		column:      17,
		valid:       validFile,
		bad:         "/nope",
		wantMessage: `file "/nope" does not exist for flag --files entry "b"`,
		wantCause:   `file "/nope" does not exist`,
	}
}

func mapEntryDirMeta(validDir string) mapEntryMeta {
	return mapEntryMeta{
		flagName:    "dirs",
		envName:     "ME_DIRS",
		configKey:   "dirs",
		column:      16,
		valid:       validDir,
		bad:         "/nope",
		wantMessage: `directory "/nope" does not exist for flag --dirs entry "b"`,
		wantCause:   `directory "/nope" does not exist`,
	}
}

func mapEntryScoresMeta() mapEntryMeta {
	return mapEntryMeta{
		flagName:    "scores",
		envName:     "ME_SCORES",
		configKey:   "scores",
		column:      18,
		valid:       "1",
		bad:         "999",
		wantMessage: `score 999 must be between 0 and 100 for flag --scores entry "b"`,
		wantCause:   `score 999 must be between 0 and 100`,
	}
}

// TestErrorOrigins_MapEntryAttribution runs every map element type that
// validates its entries through every source, with the passing entry from a
// higher tier than the failing one.
func TestErrorOrigins_MapEntryAttribution(t *testing.T) {
	t.Parallel()

	validFile, validDir := mapEntryValidFixtures(t)

	t.Run("file entries", func(t *testing.T) {
		t.Parallel()

		runMapEntryParallel[mapEntryFilesCLI, mapEntryDocFilesCLI](t, mapEntryFileMeta(validFile))
	})

	t.Run("dir entries", func(t *testing.T) {
		t.Parallel()

		runMapEntryParallel[mapEntryDirsCLI, mapEntryDocDirsCLI](t, mapEntryDirMeta(validDir))
	})

	t.Run("user SelfValidator entries", func(t *testing.T) {
		t.Parallel()

		runMapEntryParallel[mapEntryScoresCLI, mapEntryDocScoresCLI](t, mapEntryScoresMeta())
	})
}

//nolint:paralleltest // env cases use t.Setenv and cannot run in parallel
func TestErrorOrigins_MapEntryAttribution_Sequential(t *testing.T) {
	validFile, validDir := mapEntryValidFixtures(t)

	t.Run("file entries", func(t *testing.T) {
		runMapEntrySequential[mapEntryFilesCLI](t, mapEntryFileMeta(validFile))
	})

	t.Run("dir entries", func(t *testing.T) {
		runMapEntrySequential[mapEntryDirsCLI](t, mapEntryDirMeta(validDir))
	})

	t.Run("user SelfValidator entries", func(t *testing.T) {
		runMapEntrySequential[mapEntryScoresCLI](t, mapEntryScoresMeta())
	})
}

type namedStringKey string

type stringerKey string

func (k stringerKey) String() string { return "display-" + string(k) }

type mapEntryNamedKeyCLI struct {
	noopRunner

	Plain conga.OptionalFlag[map[namedStringKey]SelfValidatingScore] `name:"plain"`
	Shown conga.OptionalFlag[map[stringerKey]SelfValidatingScore]    `name:"shown"`
}

// TestErrorOrigins_MapEntryNamedStringKeys keeps the entry text the raw key
// while the from: line still resolves through the recorded provenance.
func TestErrorOrigins_MapEntryNamedStringKeys(t *testing.T) {
	t.Parallel()

	configJSON := func(key string) string { return `{"` + key + `": {"b": "999"}}` }

	t.Run("plain named string key", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, configJSON("plain"))

		app := conga.New[mapEntryNamedKeyCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{"--plain", "a=1"})

		err := app.RunContext(t.Context())

		assert.Equal(t, `score 999 must be between 0 and 100 for flag --plain entry "b"`, err.Error())
		assert.Equal(t, []string{`config key "plain" in config file "` + path + `", line 1, column 17`}, errlines.Origins(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
	})

	t.Run("named string key with a String method", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, configJSON("shown"))

		app := conga.New[mapEntryNamedKeyCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{"--shown", "a=1"})

		err := app.RunContext(t.Context())

		assert.Equal(t, `score 999 must be between 0 and 100 for flag --shown entry "b"`, err.Error())
		assert.Equal(t, []string{`config key "shown" in config file "` + path + `", line 1, column 17`}, errlines.Origins(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
	})
}

// TestErrorOrigins_MapEntryCascadingConfig names the second cascading file
// for the entry it set.
func TestErrorOrigins_MapEntryCascadingConfig(t *testing.T) {
	t.Parallel()

	type cascadingMapEntryCLI struct {
		noopRunner

		Config conga.ConfigFile                                   `multi:"true"  name:"config-file"`
		Scores conga.OptionalFlag[map[string]SelfValidatingScore] `name:"scores"`
	}

	first := writeConfigFile(t, `{"scores": {"a": "1"}}`)
	second := writeConfigFile(t, `{"scores": {"b": "999"}}`)

	app := conga.New[cascadingMapEntryCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(first, second), conga.ConfigCascading()).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.Equal(t, `score 999 must be between 0 and 100 for flag --scores entry "b"`, err.Error())
	assert.Equal(t, []string{`config key "scores" in config file "` + second + `", line 1, column 18`}, errlines.Origins(err))
	assertx.NotErrorAs[*conga.UsageError](t, err)
}

type mapEntryDefaultCLI struct {
	noopRunner

	Scores conga.OptionalFlag[map[string]SelfValidatingScore] `default:"b=999" env:"ME_DEF_SCORES" name:"scores"`
}

// TestErrorOrigins_MapEntryFromDefault attributes a default entry failing
// under a command-line entry to the default.
func TestErrorOrigins_MapEntryFromDefault(t *testing.T) {
	t.Parallel()

	app := conga.New[mapEntryDefaultCLI]().Args([]string{"--scores", "a=1"})

	err := app.RunContext(t.Context())

	assert.Equal(t, `score 999 must be between 0 and 100 for flag --scores entry "b"`, err.Error())
	assert.Equal(t, []string{"default value"}, errlines.Origins(err))
	assertx.NotErrorAs[*conga.UsageError](t, err)
}
