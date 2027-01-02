package render_test

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	stdjson "encoding/json/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/jsonwire"
)

// whyFailure is what a failing command line gives with and without --why. The
// report's lines have their runs of spaces collapsed, and the configuration
// file's path replaced by <config>.
type whyFailure struct {
	message string
	origins []string
	note    string
	hint    string
	exit    int
	report  []string
}

// assertWhyFailure runs args without and with --why. Both runs give the same
// error, and only --why prints, writing want.report.
func assertWhyFailure[T any](t *testing.T, newApp func() *conga.App[T], args []string, configPath string, want whyFailure) {
	t.Helper()

	var plainUsageBlock string

	for _, withWhy := range []bool{false, true} {
		var buffer bytes.Buffer

		line := args
		if withWhy {
			line = append([]string{"--why"}, args...)
		}

		app := newApp().Name("app").Stdout(&buffer).EnableWhy().Args(line)

		err := app.Run()

		assert.EqualError(t, err, want.message)
		assert.Equal(t, want.origins, errlines.Origins(err))
		assert.Equal(t, want.note, errlines.Note(err))
		assert.Equal(t, want.hint, errlines.Hint(err))
		assert.Equal(t, want.exit, app.ExitCode(err))

		if want.exit == 2 {
			assertx.ErrorAs[*conga.UsageError](t, err)
		} else {
			assertx.NotErrorAs[*conga.UsageError](t, err)
		}

		if withWhy {
			assert.Equal(t, plainUsageBlock, app.UsageBlock(err))
		} else {
			plainUsageBlock = app.UsageBlock(err)
		}

		if !withWhy || want.report == nil {
			assert.Equal(t, "", buffer.String())

			continue
		}

		assert.Equal(t, want.report, normalizeWhyLines(buffer.String(), configPath))
	}
}

// newWhyApp is the newApp of a scenario whose application needs no setup.
func newWhyApp[T any]() *conga.App[T] {
	return conga.New[T]()
}

// whyTable is the report of the application "app" with these flag rows.
func whyTable(rows ...string) []string {
	return append([]string{
		`Value provenance for "app":`,
		"",
		"FLAG VALUE SOURCE ENV CONFIG PATH",
	}, rows...)
}

// whyConfigSection is the end of a report that looked up one named file.
func whyConfigSection(status string) []string {
	return []string{"", "Config decoders: .json", "", "Config paths:", "<config> " + status}
}

// withHiddenNote adds the line that follows a report with a hidden value.
func withHiddenNote(report []string) []string {
	return append(report, "", "values shown as ██████ are hidden by the application")
}

func writeWhyConfig(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "app.json")
	assert.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	return path
}

// whyFlagsJSON returns the flag rows of the --why=json document that args give.
func whyFlagsJSON[T any](t *testing.T, app *conga.App[T], args ...string) string {
	t.Helper()

	var buffer bytes.Buffer

	err := app.Name("app").
		Stdout(&buffer).
		EnableWhy(conga.WhyOptionJSON()).
		Args(append([]string{"--why=json"}, args...)).
		Run()
	assert.Error(t, err)

	var document struct {
		Flags jsontext.Value `json:"flags"`
	}

	assert.NoError(t, stdjson.Unmarshal(buffer.Bytes(), &document))

	return string(document.Flags)
}

type whyMatrixCLI struct {
	noopRunner

	Config conga.ConfigFile                   `help:"Config file"`
	Port   conga.OptionalFlag[int]            `env:"CONGA_TEST_WHY_PORT"   name:"port"  range:"1..100" safe:"true"`
	Tags   conga.OptionalFlag[[]int]          `env:"CONGA_TEST_WHY_TAGS"   items:"1..2" name:"tags"    safe:"true"`
	Labels conga.OptionalFlag[map[string]int] `env:"CONGA_TEST_WHY_LABELS" items:"1..2" name:"labels"  safe:"true"`
}

// whyMatrixCase is one failing value. rows replaces the row of the flag called
// flag; <source> stands for the SOURCE text with the detail the value's origin
// gives.
type whyMatrixCase struct {
	name    string
	flag    string
	text    string
	config  string
	column  string // of the failing value in config
	message string
	merged  bool // the value is counted after its sources merge, so the error names none
	rows    []string
}

// whyMatrixCases crosses the failure kind (conversion, constraint) with the
// shape (scalar, list, map). text is the value as an environment variable.
var whyMatrixCases = []whyMatrixCase{ //nolint:gochecknoglobals // one case list for the parallel and sequential parents
	{
		name:    "scalar conversion",
		flag:    "port",
		text:    "abc",
		config:  `{"port":"abc"}`,
		column:  "9",
		message: `invalid integer value "abc" for flag --port`,
		rows:    []string{"--port invalid <source> CONGA_TEST_WHY_PORT port"},
	},
	{
		name:    "scalar constraint",
		flag:    "port",
		text:    "500",
		config:  `{"port":500}`,
		column:  "9",
		message: `value 500 is out of range [1..100] for flag --port`,
		rows:    []string{"--port invalid <source> CONGA_TEST_WHY_PORT port"},
	},
	{
		name:    "list conversion",
		flag:    "tags",
		text:    "1,x",
		config:  `{"tags":["1","x"]}`,
		column:  "9",
		message: `invalid integer value "x" for flag --tags`,
		rows:    []string{"--tags invalid <source> CONGA_TEST_WHY_TAGS tags"},
	},
	{
		name:    "list constraint",
		flag:    "tags",
		text:    "1,2,3",
		config:  `{"tags":[1,2,3]}`,
		column:  "9",
		message: `item count 3 is out of range [1..2] for flag --tags`,
		rows: []string{
			"--tags invalid <source> CONGA_TEST_WHY_TAGS tags",
			"├─ 1",
			"├─ 2",
			"└─ 3",
		},
	},
	{
		name:    "map conversion",
		flag:    "labels",
		text:    "a=x",
		config:  `{"labels":{"a":"x"}}`,
		column:  "16",
		message: `value for key "a": invalid integer value "x" for flag --labels`,
		rows:    []string{"--labels invalid <source> CONGA_TEST_WHY_LABELS labels"},
	},
	{
		name:    "map constraint",
		flag:    "labels",
		text:    "a=1,b=2,c=3",
		config:  `{"labels":{"a":1,"b":2,"c":3}}`,
		message: `item count 3 is out of range [1..2] for flag --labels`,
		merged:  true,
		rows: []string{
			"--labels invalid <source> CONGA_TEST_WHY_LABELS labels",
			"├─ a=1 <source>",
			"├─ b=2 <source>",
			"└─ c=3 <source>",
		},
	},
}

// origins is the error's origin lines when the case's value came from origin.
func (testCase whyMatrixCase) origins(origin string) []string {
	if testCase.merged {
		return nil
	}

	return []string{origin}
}

// report is the whole report of whyMatrixCLI when the case's value came from
// source, and configRow is the --config-file row.
func (testCase whyMatrixCase) report(configRow, source string) []string {
	rows := []string{configRow}

	for _, name := range []string{"port", "tags", "labels"} {
		if name == testCase.flag {
			for _, row := range testCase.rows {
				rows = append(rows, strings.ReplaceAll(row, "<source>", source))
			}

			continue
		}

		rows = append(rows, "--"+name+" unset CONGA_TEST_WHY_"+strings.ToUpper(name)+" "+name)
	}

	return whyTable(rows...)
}

func newWhyMatrixApp() *conga.App[whyMatrixCLI] {
	return conga.New[whyMatrixCLI]()
}

func newWhyMatrixConfigApp() *conga.App[whyMatrixCLI] {
	return newWhyMatrixApp().RegisterDecoder(".json", json.Decode)
}

// TestWhy_FailureMatrix and its sequential half cross the failure kind and shape
// of whyMatrixCases with the source: command line, config file, environment and
// .env file. Other dimensions have their own tests: ConfigDocument values
// (TestWhy_DocumentFailure), defaults (TestWhy_DefaultFailure), Counter
// (TestWhy_CounterFailure), the required-empty rule (TestWhy_RequiredEmpty) and
// arguments (TestWhy_ArgumentFailure), and a flag's place in the command tree
// (TestWhy_SubcommandFailure). No flag reads standard input as a source. One
// decoder stands for all, because a file is decoded before its values bind.
func TestWhy_FailureMatrix(t *testing.T) {
	t.Parallel()

	for _, testCase := range whyMatrixCases {
		t.Run(testCase.name+" from the command line", func(t *testing.T) {
			t.Parallel()

			args := []string{"--" + testCase.flag, testCase.text}

			assertWhyFailure(t, newWhyMatrixApp, args, "", whyFailure{
				message: testCase.message,
				exit:    2,
				report:  testCase.report("--config-file unset - -", "cli"),
			})
		})

		t.Run(testCase.name+" from a config file", func(t *testing.T) {
			t.Parallel()

			path := writeWhyConfig(t, testCase.config)
			report := testCase.report("--config-file <config> cli - -", "config (app.json)")

			assertWhyFailure(t, newWhyMatrixConfigApp, []string{"--config-file", path}, path, whyFailure{
				message: testCase.message,
				origins: testCase.origins(`config key "` + testCase.flag + `" in config file "` + path + `", line 1, column ` + testCase.column),
				exit:    1,
				report:  append(report, whyConfigSection("loaded")...),
			})
		})
	}
}

func TestWhy_FailureMatrix_Sequential(t *testing.T) {
	for _, testCase := range whyMatrixCases {
		variable := "CONGA_TEST_WHY_" + strings.ToUpper(testCase.flag)

		t.Run(testCase.name+" from the environment", func(t *testing.T) {
			t.Setenv(variable, testCase.text)

			assertWhyFailure(t, newWhyMatrixApp, nil, "", whyFailure{
				message: testCase.message,
				origins: testCase.origins("environment variable " + variable),
				exit:    1,
				report:  testCase.report("--config-file unset - -", "env"),
			})
		})

		t.Run(testCase.name+" from a .env file", func(t *testing.T) {
			path := filepath.Join(t.TempDir(), ".env")
			assert.NoError(t, os.WriteFile(path, []byte(variable+"="+testCase.text+"\n"), 0o600))

			newApp := func() *conga.App[whyMatrixCLI] {
				// The .env file sets the variable only while it is unset.
				assert.NoError(t, os.Unsetenv(variable))

				return newWhyMatrixApp().Dotenv(path).SetenvFunc(t.Setenv)
			}

			assertWhyFailure(t, newApp, nil, path, whyFailure{
				message: testCase.message,
				origins: testCase.origins("environment variable " + variable + ` in .env file "` + path + `"`),
				exit:    1,
				report:  testCase.report("--config-file unset - -", "env (.env)"),
			})
		})
	}
}

// whyPipelineCLI supplies a document with a bad value for a flag of each shape.
type whyPipelineCLI struct {
	noopRunner

	Port   conga.OptionalFlag[int]            `name:"port"`
	Limit  conga.OptionalFlag[int]            `name:"limit"  range:"1..100"`
	Name   conga.RequiredFlag[string]         `name:"name"`
	Tags   conga.OptionalFlag[[]string]       `items:"1..2"  name:"tags"    safe:"true"`
	Labels conga.OptionalFlag[map[string]int] `name:"labels"`
}

func (c *whyPipelineCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("pipeline.yaml").
		String("port", "abc").
		Int("limit", 500).
		String("name", "").
		List("tags", []string{"a", "b", "c"}).
		Map("labels", map[string]string{"a": "bad"})
	handle.SetConfig(document)

	return nil
}

// whyScopedDocumentCLI reads one section of a pipeline file.
type whyScopedDocumentCLI struct {
	noopRunner

	Port conga.OptionalFlag[int] `name:"port"`
}

func (c *whyScopedDocumentCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("conf/pipeline.yaml").Scope("deploy/prod").String("port", "abc")
	handle.SetConfig(document)

	return nil
}

// whyTypoDocumentCLI supplies a document with a key that no command declares.
type whyTypoDocumentCLI struct {
	noopRunner

	Version conga.VersionCommand
}

func (c *whyTypoDocumentCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("pipeline.yaml").String("nope", "value")
	handle.SetConfig(document)

	return nil
}

// whyBrokenBootstrapCLI can't reach its server.
type whyBrokenBootstrapCLI struct{ noopRunner }

func (c *whyBrokenBootstrapCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return errors.New("server is unreachable")
}

// whyBootstrapFlagCLI reads --retries before its hook runs.
type whyBootstrapFlagCLI struct {
	noopRunner

	Retries conga.OptionalFlag[int] `bootstrap:"true" name:"retries"`
}

func (c *whyBootstrapFlagCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return nil
}

func TestWhy_DocumentFailure(t *testing.T) {
	t.Parallel()

	t.Run("bad values", func(t *testing.T) {
		t.Parallel()

		assertWhyFailure(t, newWhyApp[whyPipelineCLI], nil, "", whyFailure{
			message: `invalid integer value "abc" for flag --port`,
			origins: []string{`config key "port" set by pipeline.yaml`},
			exit:    1,
			report: whyTable(
				"--port invalid config (pipeline.yaml) - port",
				"--limit invalid config (pipeline.yaml) - limit",
				"--name invalid config (pipeline.yaml) - name",
				"--tags invalid config (pipeline.yaml) - tags",
				"├─ a",
				"├─ b",
				"└─ c",
				"--labels invalid config (pipeline.yaml) - labels",
				"",
				"Config paths:",
				"pipeline.yaml loaded",
			),
		})
	})

	t.Run("bad value in a scope", func(t *testing.T) {
		t.Parallel()

		assertWhyFailure(t, newWhyApp[whyScopedDocumentCLI], nil, "", whyFailure{
			message: `invalid integer value "abc" for flag --port`,
			origins: []string{`config key "port" set by conf/pipeline.yaml › deploy/prod`},
			exit:    1,
			report: whyTable(
				"--port invalid config (pipeline.yaml › deploy/prod) - port",
				"",
				"Config paths:",
				"conf/pipeline.yaml loaded",
			),
		})
	})

	t.Run("unknown key prints no report", func(t *testing.T) {
		t.Parallel()

		assertWhyFailure(t, newWhyApp[whyTypoDocumentCLI], nil, "", whyFailure{
			message: `unknown key "nope" in command "app"`,
			origins: []string{"set by pipeline.yaml"},
			exit:    1,
		})
	})

	t.Run("bad bootstrap flag prints no report", func(t *testing.T) {
		t.Parallel()

		assertWhyFailure(t, newWhyApp[whyBootstrapFlagCLI], []string{"--retries=x"}, "", whyFailure{
			message: `invalid integer value "x" for flag --retries`,
			exit:    2,
		})
	})

	t.Run("failing Bootstrap prints no report", func(t *testing.T) {
		t.Parallel()

		assertWhyFailure(t, newWhyApp[whyBrokenBootstrapCLI], nil, "", whyFailure{
			message: "server is unreachable",
			exit:    1,
		})
	})
}

// TestWhy_RequiredEmpty covers each source an empty value can win from. An empty
// environment variable counts as missing, and a required flag has no default.
func TestWhy_RequiredEmpty(t *testing.T) {
	t.Parallel()

	type cli struct {
		noopRunner

		Config conga.ConfigFile             `help:"Config file"`
		Name   conga.RequiredFlag[string]   `name:"name"`
		Hosts  conga.RequiredFlag[[]string] `name:"hosts"       safe:"true"`
	}

	newConfigApp := func() *conga.App[cli] {
		return conga.New[cli]().RegisterDecoder(".json", json.Decode)
	}

	t.Run("scalar from the command line", func(t *testing.T) {
		t.Parallel()

		assertWhyFailure(t, newWhyApp[cli], []string{"--name=", "--hosts=a"}, "", whyFailure{
			message: "empty value for flag --name",
			exit:    2,
			report: whyTable(
				"--config-file unset - -",
				"--name invalid cli - name",
				"--hosts a cli - hosts",
			),
		})
	})

	t.Run("scalar from a config file", func(t *testing.T) {
		t.Parallel()

		path := writeWhyConfig(t, `{"name":""}`)
		args := []string{
			"--config-file", path,
			"--hosts=a",
		}

		assertWhyFailure(t, newConfigApp, args, path, whyFailure{
			message: "empty value for flag --name",
			origins: []string{`config key "name" in config file "` + path + `", line 1, column 9`},
			exit:    1,
			report: append(whyTable(
				"--config-file <config> cli - -",
				"--name invalid config (app.json) - name",
				"--hosts a cli - hosts",
			), whyConfigSection("loaded")...),
		})
	})

	t.Run("list from the command line", func(t *testing.T) {
		t.Parallel()

		assertWhyFailure(t, newWhyApp[cli], []string{"--name=n", "--hosts="}, "", whyFailure{
			message: "empty value for flag --hosts",
			exit:    2,
			report: withHiddenNote(whyTable(
				"--config-file unset - -",
				"--name ██████ cli - name",
				"--hosts invalid cli - hosts",
			)),
		})
	})

	t.Run("list with no items from a config file", func(t *testing.T) {
		t.Parallel()

		path := writeWhyConfig(t, `{"hosts":[]}`)

		report := append(whyTable(
			"--config-file <config> cli - -",
			"--name ██████ cli - name",
			"--hosts invalid config (app.json) - hosts",
		), whyConfigSection("loaded")...)

		args := []string{
			"--config-file", path,
			"--name=n",
		}

		assertWhyFailure(t, newConfigApp, args, path, whyFailure{
			message: "empty value for flag --hosts",
			origins: []string{`config key "hosts" in config file "` + path + `", line 1, column 10`},
			exit:    1,
			report:  withHiddenNote(report),
		})
	})
}

// whyCounterCLI counts occurrences, so the command line can break only the range.
type whyCounterCLI struct {
	noopRunner

	Config  conga.ConfigFile `help:"Config file"`
	Verbose conga.Counter    `env:"CONGA_TEST_WHY_VERBOSE" name:"verbose" range:"0..2" short:"v"`
}

func TestWhy_CounterFailure(t *testing.T) {
	t.Parallel()

	t.Run("constraint from the command line", func(t *testing.T) {
		t.Parallel()

		assertWhyFailure(t, newWhyApp[whyCounterCLI], []string{"-vvv"}, "", whyFailure{
			message: "value 3 is out of range [0..2] for flag --verbose",
			exit:    2,
			report: whyTable(
				"--config-file unset - -",
				"--verbose invalid cli CONGA_TEST_WHY_VERBOSE verbose",
			),
		})
	})

	t.Run("conversion from a config file", func(t *testing.T) {
		t.Parallel()

		path := writeWhyConfig(t, `{"verbose":"many"}`)
		newApp := func() *conga.App[whyCounterCLI] {
			return conga.New[whyCounterCLI]().RegisterDecoder(".json", json.Decode)
		}

		assertWhyFailure(t, newApp, []string{"--config-file", path}, path, whyFailure{
			message: `invalid unsigned integer value "many" for flag --verbose`,
			origins: []string{`config key "verbose" in config file "` + path + `", line 1, column 12`},
			exit:    1,
			report: append(whyTable(
				"--config-file <config> cli - -",
				"--verbose invalid config (app.json) CONGA_TEST_WHY_VERBOSE verbose",
			), whyConfigSection("loaded")...),
		})
	})
}

func TestWhy_DefaultFailure(t *testing.T) {
	t.Parallel()

	t.Run("conversion", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Port conga.OptionalFlag[int] `default:"abc" name:"port"`
		}

		assertWhyFailure(t, newWhyApp[cli], nil, "", whyFailure{
			message: `invalid integer value "abc" for flag --port`,
			origins: []string{"default value"},
			exit:    1,
			report:  whyTable("--port invalid default - port"),
		})
	})

	t.Run("constraint", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Port conga.OptionalFlag[int] `default:"500" name:"port" range:"1..100"`
		}

		assertWhyFailure(t, newWhyApp[cli], nil, "", whyFailure{
			message: "value 500 is out of range [1..100] for flag --port",
			origins: []string{"default value"},
			exit:    1,
			report:  whyTable("--port invalid default - port"),
		})
	})
}

type whyImportCLI struct {
	noopRunner

	Port  conga.OptionalFlag[int]              `name:"port"    safe:"true"`
	Limit conga.RequiredArg[int]               `name:"<limit>" range:"1..100"`
	Input conga.OptionalArg[conga.FileContent] `name:"<input>" stdin:"true"`
}

func TestWhy_ArgumentFailure(t *testing.T) {
	t.Parallel()

	healthy := whyTable("--port unset - port")

	for _, testCase := range []struct {
		name string
		args []string
		want whyFailure
	}{
		{
			name: "conversion",
			args: []string{"abc"},
			want: whyFailure{message: `invalid integer value "abc" for argument <limit>`, exit: 2, report: healthy},
		},
		{
			name: "constraint",
			args: []string{"500"},
			want: whyFailure{message: "value 500 is out of range [1..100] for argument <limit>", exit: 2, report: healthy},
		},
		{
			name: "missing",
			want: whyFailure{message: "argument <limit> is required", exit: 2, report: healthy},
		},
		{
			name: "file that does not exist",
			args: []string{"5", "missing.txt"},
			want: whyFailure{message: `file "missing.txt" does not exist for argument <input>`, exit: 2, report: healthy},
		},
		{
			name: "extra word prints no report",
			args: []string{"5", "-", "extra"},
			want: whyFailure{message: `unexpected argument "extra"`, exit: 2},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			newApp := func() *conga.App[whyImportCLI] {
				return conga.New[whyImportCLI]().Stdin(strings.NewReader("hello"))
			}

			assertWhyFailure(t, newApp, testCase.args, "", testCase.want)
		})
	}
}

type whyRolloutCLI struct {
	noopRunner

	Workers conga.OptionalFlag[int] `name:"workers" range:"1..8"`
}

type whyDeployCLI struct {
	Port    conga.OptionalFlag[int]      `name:"port"    range:"1..100"`
	Rollout conga.Command[whyRolloutCLI] `name:"rollout"`
}

// A failed flag marks its own table, whichever command declares it, and a
// parent's flags bind first.
func TestWhy_SubcommandFailure(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name    string
		args    []string
		message string
		workers string
		port    string
	}{
		{
			name:    "flag of the parent",
			args:    []string{"--port=500", "rollout"},
			message: "value 500 is out of range [1..100] for flag --port",
			workers: "--workers unset - rollout.workers",
			port:    "--port invalid cli - port",
		},
		{
			name:    "flag of the subcommand",
			args:    []string{"rollout", "--workers=9"},
			message: "value 9 is out of range [1..8] for flag --workers",
			workers: "--workers invalid cli - rollout.workers",
			port:    "--port unset - port",
		},
		{
			name:    "both",
			args:    []string{"rollout", "--workers=9", "--port=500"},
			message: "value 500 is out of range [1..100] for flag --port",
			workers: "--workers invalid cli - rollout.workers",
			port:    "--port invalid cli - port",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertWhyFailure(t, newWhyApp[whyDeployCLI], testCase.args, "", whyFailure{
				message: testCase.message,
				exit:    2,
				report: []string{
					`Value provenance for "app rollout":`,
					"",
					"FLAG VALUE SOURCE ENV CONFIG PATH",
					testCase.workers,
					"",
					"Global Flags:",
					"",
					"FLAG VALUE SOURCE ENV CONFIG PATH",
					testCase.port,
				},
			})
		})
	}
}

// An argument is read only as far as the run reads it: a line that already
// failed must not wait for standard input.
func TestWhy_StandardInputArgument(t *testing.T) {
	t.Parallel()

	t.Run("valid line reads it", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		stdin := strings.NewReader("hello")
		app := conga.New[whyImportCLI]().
			Name("app").
			Stdin(stdin).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{"5", "-", "--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Zero(t, stdin.Len())
		assert.Equal(t, whyTable("--port unset - port"), normalizeWhyLines(buffer.String(), ""))
	})

	t.Run("failed line leaves it unread", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		stdin := strings.NewReader("hello")
		app := conga.New[whyImportCLI]().
			Name("app").
			Stdin(stdin).
			Stdout(&buffer).
			EnableWhy().
			Args([]string{
				"--port", "abc",
				"5",
				"-",
				"--why",
			})

		err := app.Run()

		assert.EqualError(t, err, `invalid integer value "abc" for flag --port`)
		assert.Equal(t, len("hello"), stdin.Len())
		assert.Equal(t, whyTable("--port invalid cli - port"), normalizeWhyLines(buffer.String(), ""))
	})
}

// TestWhy_FirstFailureWins has one scenario for each neighbouring pair in the
// order a run binds: conversion, constraints, groups, missing inputs, arguments.
func TestWhy_FirstFailureWins(t *testing.T) {
	t.Parallel()

	type cli struct {
		noopRunner

		Workers conga.OptionalFlag[int]    `name:"workers" range:"1..8"`
		Port    conga.OptionalFlag[int]    `name:"port"`
		Gzip    conga.OptionalFlag[bool]   `name:"gzip"    safe:"true"  xor:"compression"`
		Zstd    conga.OptionalFlag[bool]   `name:"zstd"    safe:"true"  xor:"compression"`
		Name    conga.RequiredFlag[string] `name:"name"    safe:"true"`
		Limit   conga.OptionalArg[int]     `name:"<limit>"`
	}

	for _, testCase := range []struct {
		name    string
		args    []string
		message string
		rows    []string
	}{
		{
			name:    "conversion before constraint",
			args:    []string{"--workers=99", "--port=abc"},
			message: `invalid integer value "abc" for flag --port`,
			rows: []string{
				"--workers invalid cli - workers",
				"--port invalid cli - port",
				"--gzip unset - gzip",
				"--zstd unset - zstd",
				"--name unset - name",
			},
		},
		{
			name:    "constraint before group",
			args:    []string{"--workers=99", "--gzip", "--zstd"},
			message: "value 99 is out of range [1..8] for flag --workers",
			rows: []string{
				"--workers invalid cli - workers",
				"--port unset - port",
				"--gzip true cli - gzip",
				"--zstd true cli - zstd",
				"--name unset - name",
			},
		},
		{
			name:    "group before missing input",
			args:    []string{"--gzip", "--zstd"},
			message: "flags --gzip and --zstd are mutually exclusive",
			rows: []string{
				"--workers unset - workers",
				"--port unset - port",
				"--gzip true cli - gzip",
				"--zstd true cli - zstd",
				"--name unset - name",
			},
		},
		{
			name:    "missing input before argument conversion",
			args:    []string{"abc"},
			message: "flag --name is required",
			rows: []string{
				"--workers unset - workers",
				"--port unset - port",
				"--gzip unset - gzip",
				"--zstd unset - zstd",
				"--name unset - name",
			},
		},
		{
			name:    "argument conversion before extra word",
			args:    []string{"--name=n", "abc", "extra"},
			message: `invalid integer value "abc" for argument <limit>`,
			rows: []string{
				"--workers unset - workers",
				"--port unset - port",
				"--gzip unset - gzip",
				"--zstd unset - zstd",
				"--name n cli - name",
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertWhyFailure(t, newWhyApp[cli], testCase.args, "", whyFailure{
				message: testCase.message,
				exit:    2,
				report:  whyTable(testCase.rows...),
			})
		})
	}
}

// Each failed row names where its own value came from, and the error is the
// first flag's.
func TestWhy_EveryFailedFlagIsMarked(t *testing.T) {
	t.Run("two conversions from different sources", func(t *testing.T) {
		type cli struct {
			noopRunner

			First  conga.OptionalFlag[int] `env:"CONGA_TEST_WHY_FIRST" name:"first"`
			Second conga.OptionalFlag[int] `name:"second"`
		}

		t.Setenv("CONGA_TEST_WHY_FIRST", "x")

		assertWhyFailure(t, newWhyApp[cli], []string{"--second=y"}, "", whyFailure{
			message: `invalid integer value "x" for flag --first`,
			origins: []string{"environment variable CONGA_TEST_WHY_FIRST"},
			exit:    1,
			report: whyTable(
				"--first invalid env CONGA_TEST_WHY_FIRST first",
				"--second invalid cli - second",
			),
		})
	})

	t.Run("two flags that both read standard input", func(t *testing.T) {
		type cli struct {
			noopRunner

			Body   conga.OptionalFlag[conga.FileContent] `env:"CONGA_TEST_WHY_BODY" name:"body"  stdin:"true"`
			Footer conga.OptionalFlag[conga.FileContent] `name:"footer"             stdin:"true"`
		}

		t.Setenv("CONGA_TEST_WHY_BODY", "-")

		newApp := func() *conga.App[cli] {
			return conga.New[cli]().Stdin(strings.NewReader("hello"))
		}

		assertWhyFailure(t, newApp, []string{"--footer=-"}, "", whyFailure{
			message: "stdin can only be read once",
			note:    `CONGA_TEST_WHY_BODY and --footer both use "-"`,
			exit:    1,
			report: withHiddenNote(whyTable(
				"--body ██████ env CONGA_TEST_WHY_BODY body",
				"--footer invalid cli - footer",
			)),
		})
	})
}

type whyGates struct {
	Alpha bool `help:"Alpha"`
}

// whyUnreadCLI has a flag for each way a configuration file can matter to a row.
type whyUnreadCLI struct {
	noopRunner

	Config   conga.ConfigFile                      `help:"Config file"`
	Features conga.Features[whyGates]              `config:"experiments" env:"CONGA_TEST_WHY_GATES" flag:"feature-gates"`
	Port     conga.OptionalFlag[int]               `default:"8080"       name:"port"`
	Region   conga.OptionalFlag[string]            `name:"region"`
	Hosts    conga.OptionalFlag[[]string]          `default:"a,b"        name:"hosts"`
	Labels   conga.OptionalFlag[map[string]string] `default:"d=0"        name:"labels"              safe:"true"`
	Broken   conga.OptionalFlag[int]               `default:"500"        name:"broken"              range:"1..100"`
	Local    conga.OptionalFlag[string]            `config:"-"           default:"keep"             name:"local"`
	Force    conga.OptionalFlag[bool]              `feature:"alpha"      name:"force"`
}

func TestWhy_UnreadConfig(t *testing.T) {
	t.Parallel()

	const unknownKey = `{"prot":1}`

	newApp := func() *conga.App[whyUnreadCLI] {
		return conga.New[whyUnreadCLI]().EnableFeatures().RegisterDecoder(".json", json.Decode)
	}
	origins := func(path string) []string {
		return []string{`config file "` + path + `", line 1, column 2`}
	}
	surface := `Set with --feature-gates key=value, CONGA_TEST_WHY_GATES, or the "experiments" config section.`

	t.Run("rows the file could have set are unknown", func(t *testing.T) {
		t.Parallel()

		path := writeWhyConfig(t, unknownKey)
		args := []string{
			"--config-file", path,
			"--labels=a=1",
		}

		assertWhyFailure(t, newApp, args, path, whyFailure{
			message: `unknown key "prot" in command "app"`,
			origins: origins(path),
			hint:    `did you mean "port"?`,
			exit:    1,
			report: append(whyTable(
				"--config-file <config> cli - -",
				"--port unknown - port",
				"--region unknown - region",
				"--hosts unknown - hosts",
				"--labels (2 keys) - labels",
				"├─ a=1 cli",
				"└─ d unknown",
				"--broken unknown - broken",
				"--local keep default - -",
				"",
				"Features:",
				"",
				"FEATURE VALUE SOURCE",
				"alpha unknown",
				"",
				surface,
			), whyConfigSection("invalid (named by --config-file)")...),
		})
	})

	t.Run("config error wins over a later bad value", func(t *testing.T) {
		t.Parallel()

		path := writeWhyConfig(t, unknownKey)
		args := []string{
			"--config-file", path,
			"--port=abc",
			"--feature-gates=alpha=true",
		}

		assertWhyFailure(t, newApp, args, path, whyFailure{
			message: `unknown key "prot" in command "app"`,
			origins: origins(path),
			hint:    `did you mean "port"?`,
			exit:    1,
			report: append(whyTable(
				"--config-file <config> cli - -",
				"--port invalid cli - port",
				"--region unknown - region",
				"--hosts unknown - hosts",
				"--labels (1 key) - labels",
				"└─ d unknown",
				"--broken unknown - broken",
				"--local keep default - -",
				"--force unknown - force",
				"",
				"Features:",
				"",
				"FEATURE VALUE SOURCE",
				"alpha true cli",
				"",
				surface,
			), whyConfigSection("invalid (named by --config-file)")...),
		})
	})

	t.Run("config error wins over a bad feature value with no report", func(t *testing.T) {
		t.Parallel()

		path := writeWhyConfig(t, unknownKey)
		args := []string{
			"--config-file", path,
			"--feature-gates=alpha=maybe",
		}

		assertWhyFailure(t, newApp, args, path, whyFailure{
			message: `unknown key "prot" in command "app"`,
			origins: origins(path),
			hint:    `did you mean "port"?`,
			exit:    1,
		})
	})

	t.Run("JSON marks unknown values null", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Config conga.ConfigFile                      `help:"Config file"`
			Port   conga.OptionalFlag[int]               `default:"8080"     name:"port"`
			Labels conga.OptionalFlag[map[string]string] `default:"d=0"      name:"labels" safe:"true"`
		}

		path := writeWhyConfig(t, unknownKey)
		app := conga.New[cli]().RegisterDecoder(".json", json.Decode)

		flags := whyFlagsJSON(t, app, "--config-file", path, "--labels=a=1")

		assert.Equal(t, `[{"name":"config-file","type":"string","value":[`+string(jsonwire.AppendString(nil, path))+`],"source":"cli"},`+
			`{"name":"port","type":"int","value":null,"source":"unknown","configPath":"port"},`+
			`{"name":"labels","type":"map","configPath":"labels","entries":[`+
			`{"key":"a","value":"1","source":"cli"},{"key":"d","value":null,"source":"unknown"}]}]`, flags)
	})
}

// whyEarlyFailureCLI loads the settings of a profile. The one for staging has a
// key that no flag declares.
type whyEarlyFailureCLI struct {
	noopRunner

	Config   conga.ConfigFile           `help:"Config file"`
	Profile  conga.OptionalFlag[string] `bootstrap:"true"     name:"profile"`
	Retries  conga.OptionalFlag[int]    `bootstrap:"true"     name:"retries"`
	Features conga.Features[whyGates]   `flag:"feature-gates"`
}

func (c *whyEarlyFailureCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	switch profile := c.Profile.Get(); profile {
	case "":
		return nil
	case "staging":
		document := &conga.ConfigDocument{}
		document.From("staging.yaml").String("nope", "value")
		handle.SetConfig(document)

		return nil
	default:
		return fmt.Errorf("profile %q does not exist", profile)
	}
}

// A run stops at a bootstrap or configuration failure before it reads features,
// so a bad feature value on the same line goes unreported.
func TestWhy_EarlyFailureWinsOverFeatureFailure(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name string
		args []string
		want whyFailure
	}{
		{
			name: "bad bootstrap flag",
			args: []string{"--retries=x"},
			want: whyFailure{message: `invalid integer value "x" for flag --retries`, exit: 2},
		},
		{
			name: "failing Bootstrap",
			args: []string{"--profile=prod"},
			want: whyFailure{message: `profile "prod" does not exist`, exit: 1},
		},
		{
			name: "document with an unknown key",
			args: []string{"--profile=staging"},
			want: whyFailure{
				message: `unknown key "nope" in command "app"`,
				origins: []string{"set by staging.yaml"},
				exit:    1,
			},
		},
		{
			name: "empty config file flag",
			args: []string{"--config-file="},
			want: whyFailure{message: "empty value for flag --config-file", exit: 2},
		},
		{
			name: "config file with no decoder",
			args: []string{"--config-file=app.json"},
			want: whyFailure{
				message: "flag --config-file requires a registered config decoder",
				hint:    "call App.RegisterDecoder with a format decoder (e.g. decoder/json)",
				exit:    1,
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			newApp := func() *conga.App[whyEarlyFailureCLI] {
				return conga.New[whyEarlyFailureCLI]().EnableFeatures()
			}

			assertWhyFailure(t, newApp, append(testCase.args, "--feature-gates=alpha=maybe"), "", testCase.want)
		})
	}
}

// A feature set with no configuration section can't be set by the unread file,
// so its rows keep their source.
func TestWhy_UnreadConfigFeatureWithoutSection(t *testing.T) {
	t.Parallel()

	t.Run("untagged", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Config   conga.ConfigFile         `help:"Config file"`
			Features conga.Features[whyGates] `flag:"feature-gates"`
		}

		path := writeWhyConfig(t, `{"zzz":1}`)
		newApp := func() *conga.App[cli] {
			return conga.New[cli]().EnableFeatures().RegisterDecoder(".json", json.Decode)
		}

		assertWhyFailure(t, newApp, []string{"--config-file", path}, path, whyFailure{
			message: `unknown key "zzz" in command "app"`,
			origins: []string{`config file "` + path + `", line 1, column 2`},
			exit:    1,
			report: append(whyTable(
				"--config-file <config> cli - -",
				"",
				"Features:",
				"",
				"FEATURE VALUE SOURCE",
				"alpha false unset",
				"",
				"Set with --feature-gates key=value.",
			), whyConfigSection("invalid (named by --config-file)")...),
		})
	})

	t.Run("excluded from configuration", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Config   conga.ConfigFile         `help:"Config file"`
			Features conga.Features[whyGates] `config:"-"         flag:"feature-gates"`
		}

		path := writeWhyConfig(t, `{"zzz":1}`)
		newApp := func() *conga.App[cli] {
			return conga.New[cli]().EnableFeatures().RegisterDecoder(".json", json.Decode)
		}

		assertWhyFailure(t, newApp, []string{"--config-file", path}, path, whyFailure{
			message: `unknown key "zzz" in command "app"`,
			origins: []string{`config file "` + path + `", line 1, column 2`},
			exit:    1,
			report: append(whyTable(
				"--config-file <config> cli - -",
				"",
				"Features:",
				"",
				"FEATURE VALUE SOURCE",
				"alpha false unset",
				"",
				"Set with --feature-gates key=value.",
			), whyConfigSection("invalid (named by --config-file)")...),
		})
	})
}

type whyGatedCLI struct {
	noopRunner

	Config   conga.ConfigFile          `help:"Config file"`
	Features conga.Features[whyGates]  `config:"experiments" flag:"feature-gates"`
	Port     conga.OptionalFlag[int]   `name:"port"`
	Force    conga.OptionalFlag[bool]  `feature:"alpha"      name:"force"`
	Work     conga.Command[noopRunner] `feature:"alpha"      summary:"Work"`
}

func TestWhy_FeatureFailure(t *testing.T) {
	t.Parallel()

	newApp := func() *conga.App[whyGatedCLI] {
		return conga.New[whyGatedCLI]().EnableFeatures().RegisterDecoder(".json", json.Decode)
	}

	t.Run("config sets a gated-off flag", func(t *testing.T) {
		t.Parallel()

		path := writeWhyConfig(t, `{"force":true}`)

		// The bad --port is bound later, so its row is marked and its error is not
		// the one returned.
		args := []string{
			"--config-file", path,
			"--port=abc",
		}

		assertWhyFailure(t, newApp, args, path, whyFailure{
			message: `flag --force requires feature "alpha"`,
			origins: []string{`config file "` + path + `", line 1, column 2`},
			exit:    1,
			report: append(whyTable(
				"--config-file <config> cli - -",
				"--port invalid cli - port",
				"",
				"Features:",
				"",
				"FEATURE VALUE SOURCE",
				"alpha false unset",
				"",
				`Set with --feature-gates key=value or the "experiments" config section.`,
			), whyConfigSection("loaded")...),
		})
	})

	for _, testCase := range []struct {
		name string
		args []string
		want whyFailure
	}{
		{
			name: "invalid feature value prints no report",
			args: []string{"--feature-gates=alpha=maybe"},
			want: whyFailure{message: `invalid boolean value "maybe" for feature "alpha"`, note: "expected true or false (or 1 or 0)", exit: 2},
		},
		{
			name: "typed gated flag prints no report",
			args: []string{"--force"},
			want: whyFailure{
				message: `flag --force requires feature "alpha"`,
				exit:    2,
			},
		},
		{
			name: "invoked gated command prints no report",
			args: []string{"work"},
			want: whyFailure{
				message: `command "work" requires feature "alpha"`,
				exit:    2,
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertWhyFailure(t, newApp, testCase.args, "", testCase.want)
		})
	}
}

// A failed value that is not safe never appears in the report.
func TestWhy_FailedValueRedaction(t *testing.T) {
	t.Parallel()

	type cli struct {
		noopRunner

		Token  conga.OptionalFlag[string]            `enum:"a,b"   name:"token"`
		Keys   conga.OptionalFlag[[]string]          `items:"1..1" name:"keys"`
		Labels conga.OptionalFlag[map[string]string] `items:"1..1" name:"labels"`
	}

	for _, testCase := range []struct {
		name    string
		args    []string
		message string
		report  []string
		flags   string
	}{
		{
			name:    "scalar",
			args:    []string{"--token=hunter2"},
			message: `invalid value "hunter2" for flag --token`,
			report:  whyTable("--token invalid cli - token", "--keys unset - keys", "--labels unset - labels"),
			flags: `[{"name":"token","type":"string","value":null,"source":"cli","invalid":true,"configPath":"token"},` +
				`{"name":"keys","type":"string[]","value":null,"source":"unset","configPath":"keys"},` +
				`{"name":"labels","type":"map","value":null,"source":"unset","configPath":"labels"}]`,
		},
		{
			name:    "list",
			args:    []string{"--keys=hunter2,hunter3"},
			message: "item count 2 is out of range [1..1] for flag --keys",
			report:  whyTable("--token unset - token", "--keys invalid cli - keys", "--labels unset - labels"),
			flags: `[{"name":"token","type":"string","value":null,"source":"unset","configPath":"token"},` +
				`{"name":"keys","type":"string[]","value":null,"source":"cli","invalid":true,"configPath":"keys"},` +
				`{"name":"labels","type":"map","value":null,"source":"unset","configPath":"labels"}]`,
		},
		{
			name:    "map keeps its entries hidden",
			args:    []string{"--labels=x=hunter2,y=hunter3"},
			message: "item count 2 is out of range [1..1] for flag --labels",
			report: withHiddenNote(whyTable(
				"--token unset - token",
				"--keys unset - keys",
				"--labels invalid cli - labels",
				"├─ x=██████ cli",
				"└─ y=██████ cli",
			)),
			flags: `[{"name":"token","type":"string","value":null,"source":"unset","configPath":"token"},` +
				`{"name":"keys","type":"string[]","value":null,"source":"unset","configPath":"keys"},` +
				`{"name":"labels","type":"map","redacted":true,"source":"cli","invalid":true,"configPath":"labels","entries":[` +
				`{"key":"x","redacted":true,"value":null,"source":"cli"},{"key":"y","redacted":true,"value":null,"source":"cli"}]}]`,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[cli]().Name("app").Stdout(&buffer).EnableWhy().Args(append(testCase.args, "--why"))

			err := app.Run()

			assert.EqualError(t, err, testCase.message)
			assert.Equal(t, testCase.report, normalizeWhyLines(buffer.String(), ""))
		})

		t.Run(testCase.name+" as JSON", func(t *testing.T) {
			t.Parallel()

			flags := whyFlagsJSON(t, conga.New[cli](), testCase.args...)

			assert.Equal(t, testCase.flags, flags)
		})
	}
}

// A safe list or map that breaks items keeps its values, so the user can see
// what was counted.
func TestWhy_FailedSafeCollectionJSON(t *testing.T) {
	t.Parallel()

	type cli struct {
		noopRunner

		Tags   conga.OptionalFlag[[]int]          `items:"1..1" name:"tags"   safe:"true"`
		Labels conga.OptionalFlag[map[string]int] `items:"1..1" name:"labels" safe:"true"`
	}

	for _, testCase := range []struct {
		name string
		args []string
		want string
	}{
		{
			name: "constraints",
			args: []string{"--tags=1,2", "--labels=a=1,b=2"},
			want: `[{"name":"tags","type":"int[]","value":[1,2],"source":"cli","invalid":true,"configPath":"tags"},` +
				`{"name":"labels","type":"map","source":"cli","invalid":true,"configPath":"labels","entries":[` +
				`{"key":"a","value":1,"source":"cli"},{"key":"b","value":2,"source":"cli"}]}]`,
		},
		{
			name: "conversions bind nothing",
			args: []string{"--tags=x", "--labels=a=x"},
			want: `[{"name":"tags","type":"int[]","value":null,"source":"cli","invalid":true,"configPath":"tags"},` +
				`{"name":"labels","type":"map","value":null,"source":"cli","invalid":true,"configPath":"labels"}]`,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.want, whyFlagsJSON(t, conga.New[cli](), testCase.args...))
		})
	}
}

type whyPortValue struct{ port int }

func (v *whyPortValue) UnmarshalText(_ []byte) error {
	v.port = 1

	return nil
}

func (v *whyPortValue) Validate(_ context.Context) error {
	return errors.New("port is closed")
}

type whyValidatorsCLI struct {
	noopRunner

	Port conga.OptionalFlag[whyPortValue] `name:"port"`
}

func (c *whyValidatorsCLI) Validate(_ context.Context, _ *conga.Session) error {
	return errors.New("command is not valid")
}

func TestWhy_ValidatorsDoNotRun(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name   string
		args   []string
		error  string
		report []string
	}{
		{name: "command", error: "command is not valid", report: whyTable("--port unset - port")},
		{
			name:   "value",
			args:   []string{"--port=1"},
			error:  "port is closed for flag --port",
			report: withHiddenNote(whyTable("--port ██████ cli - port")),
		},
	} {
		t.Run(testCase.name+" without --why", func(t *testing.T) {
			t.Parallel()

			app := conga.New[whyValidatorsCLI]().Name("app").Stdout(io.Discard).EnableWhy().Args(testCase.args)

			err := app.Run()

			assert.EqualError(t, err, testCase.error)
		})

		t.Run(testCase.name+" with --why", func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			args := append([]string{"--why"}, testCase.args...)
			app := conga.New[whyValidatorsCLI]().Name("app").Stdout(&buffer).EnableWhy().Args(args)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, testCase.report, normalizeWhyLines(buffer.String(), ""))
		})
	}
}

type whyBuiltinCLI struct {
	noopRunner

	Config     conga.ConfigFile           `help:"Config file"`
	Name       conga.RequiredFlag[string] `name:"name"`
	Port       conga.OptionalFlag[int]    `name:"port"`
	Gzip       conga.OptionalFlag[bool]   `name:"gzip"        safe:"true" xor:"compression"`
	Zstd       conga.OptionalFlag[bool]   `name:"zstd"        safe:"true" xor:"compression"`
	Version    conga.VersionCommand
	Completion conga.CompletionCommand
}

func newWhyBuiltinApp() *conga.App[whyBuiltinCLI] {
	return conga.New[whyBuiltinCLI]().EnableCompletion()
}

// whyBuiltinTable is the report of a built-in command of the application "app",
// which has only the root command's flag rows.
func whyBuiltinTable(command string, rows ...string) []string {
	return append([]string{
		`Value provenance for "app ` + command + `":`,
		"",
		"Global Flags:",
		"",
		"FLAG VALUE SOURCE ENV CONFIG PATH",
	}, rows...)
}

// The version and completion commands bind nothing in a run of their own, so a
// failure that --why meets while binding marks its row and is not returned.
func TestWhy_BuiltinCommandReturnsNoBindingError(t *testing.T) {
	t.Parallel()

	for _, command := range [][]string{{"version"}, {"completion", "bash"}} {
		t.Run(command[0]+" with a missing flag", func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			args := append([]string{"--why"}, command...)
			app := newWhyBuiltinApp().Name("app").Stdout(&buffer).EnableWhy().Args(args)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, whyBuiltinTable(command[0],
				"--config-file unset - -",
				"--name unset - name",
				"--port unset - port",
				"--gzip unset - gzip",
				"--zstd unset - zstd",
			), normalizeWhyLines(buffer.String(), ""))
		})

		t.Run(command[0]+" with a bad value and a group conflict", func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			args := append([]string{"--why", "--port=abc", "--gzip", "--zstd"}, command...)
			app := newWhyBuiltinApp().Name("app").Stdout(&buffer).EnableWhy().Args(args)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, whyBuiltinTable(command[0],
				"--config-file unset - -",
				"--name unset - name",
				"--port invalid cli - port",
				"--gzip true cli - gzip",
				"--zstd true cli - zstd",
			), normalizeWhyLines(buffer.String(), ""))
		})

		t.Run(command[0]+" with a config file that fails to load", func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			path := writeWhyConfig(t, `{"prot":1}`)
			args := append([]string{"--why", "--config-file", path}, command...)
			app := newWhyBuiltinApp().
				Name("app").
				RegisterDecoder(".json", json.Decode).
				Stdout(&buffer).
				EnableWhy().
				Args(args)

			err := app.Run()

			report := append(whyBuiltinTable(command[0],
				"--config-file <config> cli - -",
				"--name unknown - name",
				"--port unknown - port",
				"--gzip unknown - gzip",
				"--zstd unknown - zstd",
			), whyConfigSection("invalid (named by --config-file)")...)

			assert.NoError(t, err)
			assert.Equal(t, report, normalizeWhyLines(buffer.String(), path))
		})
	}
}

func TestWhy_BuiltinCommandOwnFailure(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name    string
		args    []string
		message string
		note    string
	}{
		{
			name:    "bad --json value",
			args:    []string{"version", "--json=maybe"},
			message: `invalid boolean value "maybe" for flag --json`,
			note:    "expected true or false (or 1 or 0)",
		},
		{
			name:    "extra word after version",
			args:    []string{"version", "extra"},
			message: `unexpected argument "extra"`,
		},
		{
			name:    "extra word wins over a bad flag value",
			args:    []string{"--port=abc", "version", "extra"},
			message: `unexpected argument "extra"`,
		},
		{
			name:    "unknown shell",
			args:    []string{"completion", "tcsh"},
			message: `unknown shell "tcsh"`,
			note:    "supported shells: bash, elvish, fish, nushell, powershell, zsh",
		},
		{
			name:    "unknown shell wins over an extra word",
			args:    []string{"completion", "tcsh", "extra"},
			message: `unknown shell "tcsh"`,
			note:    "supported shells: bash, elvish, fish, nushell, powershell, zsh",
		},
		{
			name:    "unknown shell wins over a bad flag value",
			args:    []string{"--port=abc", "completion", "tcsh"},
			message: `unknown shell "tcsh"`,
			note:    "supported shells: bash, elvish, fish, nushell, powershell, zsh",
		},
		{
			name:    "extra word after a known shell",
			args:    []string{"completion", "bash", "extra"},
			message: `unexpected argument "extra"`,
		},
		{
			name:    "extra word after an empty shell",
			args:    []string{"completion", "", "extra"},
			message: `unexpected argument "extra"`,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertWhyFailure(t, newWhyBuiltinApp, testCase.args, "", whyFailure{
				message: testCase.message,
				note:    testCase.note,
				exit:    2,
			})
		})
	}

	t.Run("bad --json value wins over an invalid document", func(t *testing.T) {
		t.Parallel()

		assertWhyFailure(t, newWhyApp[whyTypoDocumentCLI], []string{"version", "--json=maybe"}, "", whyFailure{
			message: `invalid boolean value "maybe" for flag --json`,
			note:    "expected true or false (or 1 or 0)",
			exit:    2,
		})
	})
}

// A root command without subcommands takes the shell from --completion.
func TestWhy_CompletionFlagUnknownShell(t *testing.T) {
	t.Parallel()

	type cli struct {
		noopRunner

		Port conga.OptionalFlag[int] `name:"port"`
	}

	newApp := func() *conga.App[cli] { return conga.New[cli]().EnableCompletion() }

	for _, args := range [][]string{{"--completion", "tcsh"}, {"--completion=tcsh", "--port=abc"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()

			assertWhyFailure(t, newApp, args, "", whyFailure{
				message: `unknown shell "tcsh"`,
				note:    "supported shells: bash, elvish, fish, nushell, powershell, zsh",
				exit:    2,
			})
		})
	}

	t.Run("known shell prints the report", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := newApp().Name("app").Stdout(&buffer).EnableWhy().Args([]string{"--completion", "bash", "--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, whyTable("--port unset - port"), normalizeWhyLines(buffer.String(), ""))
	})
}
