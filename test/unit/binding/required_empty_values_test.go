package binding_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/hcl"
	jsondec "github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/decoder/yaml"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/network"
	"github.com/conga-sh/conga/predict"
	"github.com/conga-sh/conga/uri"
)

// checkEmptyError asserts an error row's exact message, origins, note, hint,
// type, and exit code.
func checkEmptyError(t *testing.T, err error, msg string, origins []string, wantUsage bool, wantExit int, appExitCode func(error) int) {
	t.Helper()

	assert.Error(t, err)
	assert.Equal(t, msg, err.Error())

	diagnostic := conga.DiagnosticOf(err)
	assert.Equal(t, origins, diagnostic.Origins())
	assert.Equal(t, "", diagnostic.Note())
	assert.Equal(t, "", diagnostic.Hint())

	if wantUsage {
		assertx.ErrorAs[*conga.UsageError](t, err)
	} else {
		assertx.NotErrorAs[*conga.UsageError](t, err)
	}

	assert.Equal(t, wantExit, appExitCode(err))
}

// checkRequiredEmptyField checks an empty value against one required
// single-value field named x of type T, from every matrix source. The
// ConfigDocument source runs requiredEmptyDocumentCLI, whose hook writes x as "".
func checkRequiredEmptyField[T any](t *testing.T, typeName string) {
	t.Helper()

	const msg = "empty value for flag --x"

	for _, source := range []struct {
		name    string
		argv    []string
		ext     string
		content string
		decode  conga.ConfigDecoder
		isCLI   bool
		isDoc   bool
	}{
		{name: "CLI --x=", argv: []string{"--x="}, isCLI: true},
		{name: `CLI --x ""`, argv: []string{"--x", ""}, isCLI: true},
		{name: "JSON", ext: ".json", content: `{"x": ""}`, decode: jsondec.Decode},
		{name: "YAML", ext: ".yaml", content: `x: ""`, decode: yaml.Decode},
		{name: "TOML", ext: ".toml", content: `x = ""`, decode: toml.Decode},
		{name: "HCL", ext: ".hcl", content: `x = ""`, decode: hcl.Decode},
		{name: "ConfigDocument", isDoc: true},
	} {
		t.Run(typeName+"/"+source.name, func(t *testing.T) {
			t.Parallel()

			if source.isCLI {
				cli := new(requiredEmptyCLI[T])
				app := conga.New(cli).Args(source.argv)

				err := app.RunContext(t.Context())

				checkEmptyError(t, err, msg, nil, true, 2, app.ExitCode)

				return
			}

			if source.isDoc {
				cli := new(requiredEmptyDocumentCLI[T])
				app := conga.New(cli).Args([]string{})

				err := app.RunContext(t.Context())

				checkEmptyError(t, err, msg, []string{`config key "x" set by doc`}, false, 1, app.ExitCode)

				return
			}

			cfgPath := writeConfigFixture(t, "cfg"+source.ext, []byte(source.content))
			cli := new(requiredEmptyCLI[T])
			app := conga.New(cli).
				RegisterDecoder(source.ext, source.decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{})

			err := app.RunContext(t.Context())

			var origin string

			switch source.ext {
			case ".json":
				origin = fmt.Sprintf("config key %q in config file %s, line 1, column 7", "x", `"`+cfgPath+`"`)
			case ".yaml":
				origin = fmt.Sprintf("config key %q in config file %s, line 1, column 4", "x", `"`+cfgPath+`"`)
			case ".toml":
				origin = fmt.Sprintf("config key %q in config file %s", "x", `"`+cfgPath+`"`)
			case ".hcl":
				origin = fmt.Sprintf("config key %q in config file %s, line 1, column 5", "x", `"`+cfgPath+`"`)
			}

			checkEmptyError(t, err, msg, []string{origin}, false, 1, app.ExitCode)
		})
	}
}

// Env is a named string type.
type Env string

// acceptEmptyText is a developer type whose parser accepts "".
type acceptEmptyText struct{ value string }

func (a *acceptEmptyText) UnmarshalText(text []byte) error {
	a.value = string(text)

	return nil
}

// rejectingSelfValidator is a type whose parser accepts "" but whose
// [conga.SelfValidator] rejects "".
type rejectingSelfValidator string

func (s *rejectingSelfValidator) UnmarshalText(text []byte) error {
	*s = rejectingSelfValidator(text)

	return nil
}

func (s rejectingSelfValidator) Validate(_ context.Context) error {
	if s == "" {
		return errors.New("rejectingSelfValidator: empty value")
	}

	return nil
}

type requiredEmptyCLI[T any] struct {
	noopRunner

	X conga.RequiredFlag[T] `name:"x"`
}

type requiredEmptyDocumentCLI[T any] struct {
	noopRunner

	X conga.RequiredFlag[T] `name:"x"`
}

func (c *requiredEmptyDocumentCLI[T]) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("doc").String("x", "")
	handle.SetConfig(document)

	return nil
}

type requiredEmptyAddressDocumentCLI struct {
	noopRunner

	Addr conga.RequiredFlag[netip.Addr] `name:"addr"`
}

func (c *requiredEmptyAddressDocumentCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("doc").Text("addr", netip.Addr{})
	handle.SetConfig(document)

	return nil
}

func TestRequiredEmptyValue_Matrix(t *testing.T) {
	t.Parallel()

	checkRequiredEmptyField[string](t, "RequiredFlag[string]")
	checkRequiredEmptyField[Env](t, "RequiredFlag[Env]")
	checkRequiredEmptyField[netip.Addr](t, "RequiredFlag[netip.Addr]")
	checkRequiredEmptyField[net.IP](t, "RequiredFlag[net.IP]")
	checkRequiredEmptyField[acceptEmptyText](t, "RequiredFlag[developer]")
	checkRequiredEmptyField[rejectingSelfValidator](t, "RequiredFlag[SelfValidator]")

	t.Run("ConfigDocument Text netip.Addr zero", func(t *testing.T) {
		t.Parallel()

		app := conga.New[requiredEmptyAddressDocumentCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		checkEmptyError(t, err,
			"empty value for flag --addr",
			[]string{`config key "addr" set by doc`},
			false, 1, app.ExitCode)
	})
}

func TestRequiredEmptyValue_ParserMessageKept(t *testing.T) {
	t.Parallel()

	t.Run("network.Host", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			X conga.RequiredFlag[network.Host] `name:"x"`
		}

		app := conga.New[cli]().Args([]string{"--x="})
		err := app.RunContext(t.Context())

		checkEmptyError(t, err, `invalid host "" for flag --x`, nil, true, 2, app.ExitCode)
	})

	t.Run("url.URL", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			X conga.RequiredFlag[url.URL] `name:"x"`
		}

		app := conga.New[cli]().Use(uri.RegisterURL).Args([]string{"--x="})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `invalid URL "" for flag --x`, err.Error())
		diagnostic := conga.DiagnosticOf(err)
		assert.Equal(t, []string(nil), diagnostic.Origins())
		assert.Equal(t, "", diagnostic.Note())
		assert.Equal(t, "", diagnostic.Hint())
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
	})

	t.Run("FileContent", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			X conga.RequiredFlag[conga.FileContent] `name:"x"`
		}

		app := conga.New[cli]().Args([]string{"--x="})
		err := app.RunContext(t.Context())

		checkEmptyError(t, err, `empty path for flag --x`, nil, true, 2, app.ExitCode)
	})
}

func TestRequiredEmptyValue_NotEmpty(t *testing.T) {
	t.Parallel()

	t.Run("space string on CLI", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredFlag[string] `name:"name"`
		}

		cmd := new(cli)
		app := conga.New(cmd).Args([]string{"--name", " "})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, " ", cmd.Name.Get())
		assert.Equal(t, conga.SourceCLI, cmd.Name.Source())
		assert.True(t, cmd.Name.IsSet())
	})

	t.Run("space string in config", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredFlag[string] `name:"name"`
		}

		cfgPath := writeConfigFixture(t, "cfg.yaml", []byte("name: \" \""))
		cmd := new(cli)
		app := conga.New(cmd).
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, " ", cmd.Name.Get())
		assert.Equal(t, conga.SourceConfig, cmd.Name.Source())
		assert.True(t, cmd.Name.IsSet())
	})

	t.Run("FileContent empty file", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			X conga.RequiredFlag[conga.FileContent] `name:"x"`
		}

		emptyFile := writeConfigFixture(t, "empty.txt", nil)
		cmd := new(cli)
		app := conga.New(cmd).Args([]string{"--x", emptyFile})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, conga.FileContent(""), cmd.X.Get())
		assert.Equal(t, conga.SourceCLI, cmd.X.Source())
		assert.True(t, cmd.X.IsSet())
	})

	t.Run("FileContent dash on empty stdin", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			X conga.RequiredFlag[conga.FileContent] `name:"x" stdin:"true"`
		}

		cmd := new(cli)
		app := conga.New(cmd).Args([]string{"--x", "-"}).Stdin(strings.NewReader(""))
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, conga.FileContent(""), cmd.X.Get())
		assert.Equal(t, conga.SourceCLI, cmd.X.Source())
		assert.True(t, cmd.X.IsSet())
	})

	t.Run("repeated empty then value binds value", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredFlag[string] `name:"name"`
		}

		cmd := new(cli)
		app := conga.New(cmd).Args([]string{"--name", "", "--name", "x"})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "x", cmd.Name.Get())
		assert.Equal(t, conga.SourceCLI, cmd.Name.Source())
	})

	t.Run("repeated value then empty fails", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredFlag[string] `name:"name"`
		}

		app := conga.New[cli]().Args([]string{"--name", "x", "--name", ""})
		err := app.RunContext(t.Context())

		checkEmptyError(t, err, `empty value for flag --name`, nil, true, 2, app.ExitCode)
	})

	t.Run("parser error on later occurrence", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Addr conga.RequiredFlag[netip.Addr] `name:"addr"`
		}

		app := conga.New[cli]().Args([]string{"--addr=", "--addr", "nope"})
		err := app.RunContext(t.Context())

		checkEmptyError(t, err,
			`ParseAddr("nope"): unable to parse IP for flag --addr`,
			nil, true, 2, app.ExitCode)
	})
}

func TestRequiredEmptyValue_Constraints(t *testing.T) {
	t.Parallel()

	t.Run("enum", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredFlag[string] `enum:"a,b" name:"name"`
		}

		app := conga.New[cli]().Args([]string{"--name="})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `invalid value "" for flag --name`, err.Error())
		diagnostic := conga.DiagnosticOf(err)
		assert.Equal(t, []string(nil), diagnostic.Origins())
		assert.Equal(t, `accepted values: a, b`, diagnostic.Note())
		assert.Equal(t, "", diagnostic.Hint())
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
	})

	t.Run("len", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredFlag[string] `len:"3.." name:"name"`
		}

		app := conga.New[cli]().Args([]string{"--name="})
		err := app.RunContext(t.Context())

		checkEmptyError(t, err, `value "" length 0 must be >= 3 for flag --name`, nil, true, 2, app.ExitCode)
	})

	t.Run("items", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Tags conga.RequiredFlag[[]string] `items:"1.." name:"tags"`
		}

		cfgPath := writeConfigFixture(t, "cfg.yaml", []byte("tags: []\n"))
		app := conga.New[cli]().
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})
		err := app.RunContext(t.Context())

		wantOrigin := fmt.Sprintf("config key %q in config file %s, line 1, column 7", "tags", `"`+cfgPath+`"`)
		checkEmptyError(t, err, `item count 0 must be >= 1 for flag --tags`, []string{wantOrigin}, false, 1, app.ExitCode)
	})
}

type requiredEmptyBootstrapFlagCLI struct {
	noopRunner

	hookCalled bool

	Name conga.RequiredFlag[string] `bootstrap:"true" name:"name"`
}

func (c *requiredEmptyBootstrapFlagCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.hookCalled = true

	return nil
}

func TestRequiredEmptyValue_Argument(t *testing.T) {
	t.Parallel()

	t.Run("RequiredArg[string]", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredArg[string] `name:"<name>"`
		}

		app := conga.New[cli]().Args([]string{""})
		err := app.RunContext(t.Context())

		checkEmptyError(t, err, `empty value for argument <name>`, nil, true, 2, app.ExitCode)
	})

	t.Run("RequiredArg[netip.Addr]", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Addr conga.RequiredArg[netip.Addr] `name:"<addr>"`
		}

		app := conga.New[cli]().Args([]string{""})
		err := app.RunContext(t.Context())

		checkEmptyError(t, err, `empty value for argument <addr>`, nil, true, 2, app.ExitCode)
	})

	t.Run("RequiredArg[string] with default given empty", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredArg[string] `default:"fallback" name:"<name>"`
		}

		app := conga.New[cli]().Args([]string{""})
		err := app.RunContext(t.Context())

		checkEmptyError(t, err, `empty value for argument <name>`, nil, true, 2, app.ExitCode)
	})

	t.Run("RequiredArg[string] with default binds default when omitted", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredArg[string] `default:"fallback" name:"<name>"`
		}

		cmd := new(cli)
		app := conga.New(cmd).Args([]string{})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "fallback", cmd.Name.Get())
		assert.Equal(t, conga.SourceDefault, cmd.Name.Source())
	})

	t.Run("enum reports first", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredArg[string] `enum:"a,b" name:"<name>"`
		}

		app := conga.New[cli]().Args([]string{""})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `invalid value "" for argument <name>`, err.Error())
		diagnostic := conga.DiagnosticOf(err)
		assert.Equal(t, `accepted values: a, b`, diagnostic.Note())
		assert.Equal(t, "", diagnostic.Hint())
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
	})

	t.Run("len reports first", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredArg[string] `len:"3.." name:"<name>"`
		}

		app := conga.New[cli]().Args([]string{""})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `value "" length 0 must be >= 3 for argument <name>`, err.Error())
		diagnostic := conga.DiagnosticOf(err)
		assert.Equal(t, "", diagnostic.Note())
		assert.Equal(t, "", diagnostic.Hint())
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
	})

	t.Run("network.Host keeps parser message", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Host conga.RequiredArg[network.Host] `name:"<host>"`
		}

		app := conga.New[cli]().Args([]string{""})
		err := app.RunContext(t.Context())

		checkEmptyError(t, err, `invalid host "" for argument <host>`, nil, true, 2, app.ExitCode)
	})

	t.Run("RequiredArg[SelfValidator] empty value checked before Validate", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredArg[rejectingSelfValidator] `name:"<name>"`
		}

		app := conga.New[cli]().Args([]string{""})
		err := app.RunContext(t.Context())

		checkEmptyError(t, err, `empty value for argument <name>`, nil, true, 2, app.ExitCode)
	})

	t.Run("bootstrap flag fails in bootstrap pass", func(t *testing.T) {
		t.Parallel()

		cli := new(requiredEmptyBootstrapFlagCLI)
		app := conga.New(cli).Args([]string{"--name", ""})

		err := app.RunContext(t.Context())

		// The bootstrap pass rejects "" before the hook runs.
		assert.False(t, cli.hookCalled, "bootstrap hook ran unexpectedly")
		checkEmptyError(t, err, `empty value for flag --name`, nil, true, 2, app.ExitCode)
	})

	t.Run("bootstrap flag with why fails", func(t *testing.T) {
		t.Parallel()

		cli := new(requiredEmptyBootstrapFlagCLI)
		app := conga.New(cli).EnableWhy().Args([]string{"--name", "", "--why"})

		err := app.RunContext(t.Context())

		// The bootstrap pass rejects "" before the hook runs and before any
		// report renders.
		assert.False(t, cli.hookCalled, "bootstrap hook ran unexpectedly")
		checkEmptyError(t, err, `empty value for flag --name`, nil, true, 2, app.ExitCode)
	})
}

type requiredEmptyListDocumentCLI[T any] struct {
	noopRunner

	Tags conga.RequiredFlag[T] `name:"tags"`
}

func (c *requiredEmptyListDocumentCLI[T]) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("doc").List("tags", nil)
	handle.SetConfig(document)

	return nil
}

func TestRequiredEmptyValue_List(t *testing.T) {
	t.Parallel()

	listSources := []struct {
		name    string
		ext     string
		content string
		decode  conga.ConfigDecoder
	}{
		{name: "JSON", ext: ".json", content: `{"tags": []}`, decode: jsondec.Decode},
		{name: "YAML", ext: ".yaml", content: "tags: []\n", decode: yaml.Decode},
		{name: "TOML", ext: ".toml", content: "tags = []\n", decode: toml.Decode},
		{name: "HCL", ext: ".hcl", content: "tags = []\n", decode: hcl.Decode},
	}

	for _, source := range listSources {
		t.Run("RequiredFlag[[]string]/"+source.name, func(t *testing.T) {
			t.Parallel()

			type cli struct {
				noopRunner

				Tags conga.RequiredFlag[[]string] `name:"tags"`
			}

			cfgPath := writeConfigFixture(t, "cfg"+source.ext, []byte(source.content))
			app := conga.New[cli]().
				RegisterDecoder(source.ext, source.decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{})
			err := app.RunContext(t.Context())

			wantOrigin := listEmptyOrigin(cfgPath, source.ext)
			checkEmptyError(t, err, `empty value for flag --tags`, []string{wantOrigin}, false, 1, app.ExitCode)
		})

		t.Run("RequiredFlag[[]int]/"+source.name, func(t *testing.T) {
			t.Parallel()

			type cli struct {
				noopRunner

				Tags conga.RequiredFlag[[]int] `name:"tags"`
			}

			cfgPath := writeConfigFixture(t, "cfg"+source.ext, []byte(source.content))
			app := conga.New[cli]().
				RegisterDecoder(source.ext, source.decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{})
			err := app.RunContext(t.Context())

			wantOrigin := listEmptyOrigin(cfgPath, source.ext)
			checkEmptyError(t, err, `empty value for flag --tags`, []string{wantOrigin}, false, 1, app.ExitCode)
		})
	}

	t.Run("ConfigDocument List nil", func(t *testing.T) {
		t.Parallel()

		cli := new(requiredEmptyListDocumentCLI[[]string])
		app := conga.New(cli).Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `empty value for flag --tags`, err.Error())
		diagnostic := conga.DiagnosticOf(err)
		assert.Equal(t, []string{`config key "tags" set by doc`}, diagnostic.Origins())
		assert.Equal(t, "", diagnostic.Note())
		assert.Equal(t, "", diagnostic.Hint())
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("ConfigDocument List nil on RequiredFlag[[]int]", func(t *testing.T) {
		t.Parallel()

		cli := new(requiredEmptyListDocumentCLI[[]int])
		app := conga.New(cli).Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `empty value for flag --tags`, err.Error())
		diagnostic := conga.DiagnosticOf(err)
		assert.Equal(t, []string{`config key "tags" set by doc`}, diagnostic.Origins())
		assert.Equal(t, "", diagnostic.Note())
		assert.Equal(t, "", diagnostic.Hint())
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("explicit empty string item satisfies", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Tags conga.RequiredFlag[[]string] `name:"tags"`
		}

		cfgPath := writeConfigFixture(t, "cfg.yaml", []byte("tags: [\"\"]\n"))
		cmd := new(cli)
		app := conga.New(cmd).
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{""}, cmd.Tags.Get())
		assert.Equal(t, conga.SourceConfig, cmd.Tags.Source())
	})

	t.Run("non-empty map empty entry value satisfies", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Labels conga.RequiredFlag[map[string]string] `name:"labels"`
		}

		cfgPath := writeConfigFixture(t, "cfg.yaml", []byte("labels: {a: \"\"}\n"))
		cmd := new(cli)
		app := conga.New(cmd).
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": ""}, cmd.Labels.Get())
		assert.Equal(t, conga.SourceConfig, cmd.Labels.Source())
	})
}

func TestRequiredEmptyValue_Cascade(t *testing.T) {
	t.Parallel()

	t.Run("higher empty over lower value fails naming higher", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		higherPath := filepath.Join(tmpDir, "higher.yaml")
		lowerPath := filepath.Join(tmpDir, "lower.yaml")

		writeFile(t, higherPath, "name: \"\"\n")
		writeFile(t, lowerPath, "name: x\n")

		app := conga.New[cascadeNameCLI]().
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigPaths(higherPath, lowerPath), conga.ConfigCascading()).
			Args([]string{})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `empty value for flag --name`, err.Error())
		diagnostic := conga.DiagnosticOf(err)
		origins := diagnostic.Origins()
		assertx.Len(t, origins, 1)
		assert.Contains(t, origins[0], higherPath, "origin %q names higher", origins[0])
		assert.NotContains(t, origins[0], lowerPath, "origin %q names lower", origins[0])
		assert.Equal(t, "", diagnostic.Note())
		assert.Equal(t, "", diagnostic.Hint())
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("lower empty under higher value binds value", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		higherPath := tmpDir + "/higher.yaml"
		lowerPath := tmpDir + "/lower.yaml"

		writeFile(t, higherPath, "name: x\n")
		writeFile(t, lowerPath, "name: \"\"\n")

		cli := new(cascadeNameCLI)
		app := conga.New(cli).
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigPaths(higherPath, lowerPath), conga.ConfigCascading()).
			Args([]string{})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "x", cli.Name.Get())
		assert.Equal(t, conga.SourceConfig, cli.Name.Source())
	})

	t.Run("config empty under CLI value binds value", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeConfigFixture(t, "cfg.yaml", []byte("name: \"\"\n"))
		cli := new(cascadeNameCLI)
		app := conga.New(cli).
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{"--name", "x"})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "x", cli.Name.Get())
		assert.Equal(t, conga.SourceCLI, cli.Name.Source())
	})

	t.Run("higher empty list over lower list fails", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		higherPath := filepath.Join(tmpDir, "higher.yaml")
		lowerPath := filepath.Join(tmpDir, "lower.yaml")

		writeFile(t, higherPath, "tags: []\n")
		writeFile(t, lowerPath, "tags: [a]\n")

		app := conga.New[cascadeTagsCLI]().
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigPaths(higherPath, lowerPath), conga.ConfigCascading()).
			Args([]string{})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `empty value for flag --tags`, err.Error())
		diagnostic := conga.DiagnosticOf(err)
		origins := diagnostic.Origins()
		assertx.Len(t, origins, 1)
		assert.Contains(t, origins[0], higherPath, "origin %q names higher", origins[0])
		assert.Equal(t, "", diagnostic.Note())
		assert.Equal(t, "", diagnostic.Hint())
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("lower empty list under higher list binds value", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		higherPath := tmpDir + "/higher.yaml"
		lowerPath := tmpDir + "/lower.yaml"

		writeFile(t, higherPath, "tags: [a]\n")
		writeFile(t, lowerPath, "tags: []\n")

		cli := new(cascadeTagsCLI)
		app := conga.New(cli).
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigPaths(higherPath, lowerPath), conga.ConfigCascading()).
			Args([]string{})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"a"}, cli.Tags.Get())
		assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
	})

	t.Run("config empty list under CLI value binds value", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeConfigFixture(t, "cfg.yaml", []byte("tags: []\n"))
		cli := new(cascadeTagsCLI)
		app := conga.New(cli).
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{"--tags", "a"})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"a"}, cli.Tags.Get())
		assert.Equal(t, conga.SourceCLI, cli.Tags.Source())
	})
}

type cascadeNameCLI struct {
	noopRunner

	Config conga.ConfigFile           `multi:"true"`
	Name   conga.RequiredFlag[string] `name:"name"`
}

type cascadeTagsCLI struct {
	noopRunner

	Config conga.ConfigFile             `multi:"true"`
	Tags   conga.RequiredFlag[[]string] `name:"tags"`
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRequiredEmptyValue_Why(t *testing.T) {
	t.Parallel()

	t.Run("empty scalar flag stops why", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredFlag[string] `name:"name"`
		}

		app := conga.New[cli]().EnableWhy().Args([]string{"--name=", "--why"})
		err := app.RunContext(t.Context())

		checkEmptyError(t, err, `empty value for flag --name`, nil, true, 2, app.ExitCode)
	})

	t.Run("empty list flag stops why", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Tags conga.RequiredFlag[[]string] `name:"tags"`
		}

		cfgPath := writeConfigFixture(t, "cfg.yaml", []byte("tags: []\n"))
		app := conga.New[cli]().
			EnableWhy().
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{"--why"})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `empty value for flag --tags`, err.Error())
		diagnostic := conga.DiagnosticOf(err)
		assertx.Len(t, diagnostic.Origins(), 1)
		assert.Contains(t, diagnostic.Origins()[0], `config key "tags"`, "origin %q", diagnostic.Origins()[0])
		assert.Equal(t, "", diagnostic.Note())
		assert.Equal(t, "", diagnostic.Hint())
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("non-bootstrap argument renders report", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredArg[string] `name:"<name>"`
		}

		var output strings.Builder

		app := conga.New[cli]().EnableWhy().Stdout(&output).Args([]string{"", "--why"})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assertx.Greater(t, output.Len(), 0, "why report rendered")
	})

	t.Run("bootstrap argument fails in bootstrap pass", func(t *testing.T) {
		t.Parallel()

		app := conga.New[bootstrapArgCLI]().Args([]string{""})
		err := app.RunContext(t.Context())

		checkEmptyError(t, err, `empty value for argument <target>`, nil, true, 2, app.ExitCode)
	})

	t.Run("bootstrap argument with why fails", func(t *testing.T) {
		t.Parallel()

		app := conga.New[bootstrapArgCLI]().EnableWhy().Args([]string{"", "--why"})
		err := app.RunContext(t.Context())

		checkEmptyError(t, err, `empty value for argument <target>`, nil, true, 2, app.ExitCode)
	})
}

type bootstrapArgCLI struct {
	noopRunner

	Target conga.RequiredArg[string] `bootstrap:"true" name:"<target>"`
}

func (c *bootstrapArgCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return nil
}

func TestRequiredEmptyValue_Env(t *testing.T) {
	// An empty env variable is skipped, so the required flag has no value.
	type cli struct {
		noopRunner

		Name conga.RequiredFlag[string] `env:"NAME" name:"name"`
	}

	t.Setenv("NAME", "")

	app := conga.New[cli]().Args([]string{})
	err := app.RunContext(t.Context())

	checkEmptyError(t, err, `flag --name is required`, nil, true, 2, app.ExitCode)
}

func TestRequiredEmptyValue_Order(t *testing.T) {
	t.Parallel()

	t.Run("empty value before missing input", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name   conga.RequiredFlag[string] `name:"name"`
			Region conga.RequiredFlag[string] `name:"region"`
		}

		app := conga.New[cli]().Args([]string{"--name="})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `empty value for flag --name`, err.Error())
		assert.NotContains(t, err.Error(), `region`)
	})

	t.Run("empty value before group conflict", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Name conga.RequiredFlag[string] `name:"name"`
			A    conga.OptionalFlag[string] `name:"a"    xor:"choice"`
			B    conga.OptionalFlag[string] `name:"b"    xor:"choice"`
		}

		app := conga.New[cli]().Args([]string{"--name=", "--a", "x", "--b", "y"})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `empty value for flag --name`, err.Error())
	})

	t.Run("empty list before missing input", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Tags   conga.RequiredFlag[[]string] `name:"tags"`
			Region conga.RequiredFlag[string]   `name:"region"`
		}

		cfgPath := writeConfigFixture(t, "cfg.yaml", []byte("tags: []\n"))
		app := conga.New[cli]().
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `empty value for flag --tags`, err.Error())
	})
}

func TestRequiredEmptyValue_Completion(t *testing.T) {
	t.Parallel()

	// Completion returns before taking the execution slot, so the empty check
	// is never reached.
	type cli struct {
		noopRunner

		Name conga.RequiredFlag[string] `name:"name" predictor:"names"`
	}

	var builder strings.Builder

	app := conga.New[cli]().
		EnableCompletion().
		Predictor("names", predict.Values("alpha", "beta")).
		Stdout(&builder).
		Args([]string{"__complete", "fish", "--name", ""})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "alpha\nbeta", builder.String())
}

func TestOptionalEmptyValue_Groups(t *testing.T) {
	t.Parallel()

	t.Run("empty string satisfies oneof", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Token conga.OptionalFlag[string] `name:"token" oneof:"choice"`
			Key   conga.OptionalFlag[string] `name:"key"   oneof:"choice"`
		}

		cmd := new(cli)
		app := conga.New(cmd).Args([]string{"--token", ""})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "", cmd.Token.Get())
		assert.Equal(t, conga.SourceCLI, cmd.Token.Source())
		assert.True(t, cmd.Token.IsSet())
		assert.False(t, cmd.Key.IsSet())
	})

	t.Run("empty string conflicts in xor", func(t *testing.T) {
		t.Parallel()

		type cli struct {
			noopRunner

			Token conga.OptionalFlag[string] `name:"token" xor:"choice"`
			Key   conga.OptionalFlag[string] `name:"key"   xor:"choice"`
		}

		app := conga.New[cli]().Args([]string{"--token", "", "--key", "k"})
		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `flags --token and --key are mutually exclusive`, err.Error())
		diagnostic := conga.DiagnosticOf(err)
		assert.Equal(t, "", diagnostic.Note())
		assert.Equal(t, "", diagnostic.Hint())
	})

	t.Run("empty list clears lower file and default", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		higherPath := filepath.Join(tmpDir, "higher.yaml")
		lowerPath := filepath.Join(tmpDir, "lower.yaml")

		writeFile(t, higherPath, "tags: []\n")
		writeFile(t, lowerPath, "tags: [b]\n")

		type cli struct {
			noopRunner

			Config conga.ConfigFile             `multi:"true"`
			Tags   conga.OptionalFlag[[]string] `default:"a"  name:"tags"`
		}

		cmd := new(cli)
		app := conga.New(cmd).
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigPaths(higherPath, lowerPath), conga.ConfigCascading()).
			Args([]string{})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{}, cmd.Tags.Get())
		assert.Equal(t, conga.SourceConfig, cmd.Tags.Source())
		assert.True(t, cmd.Tags.IsSet())
	})

	t.Run("empty list satisfies oneof", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		higherPath := filepath.Join(tmpDir, "higher.yaml")
		lowerPath := filepath.Join(tmpDir, "lower.yaml")

		writeFile(t, higherPath, "tags: []\n")
		writeFile(t, lowerPath, "tags: [b]\n")

		type cli struct {
			noopRunner

			Config conga.ConfigFile             `multi:"true"`
			Tags   conga.OptionalFlag[[]string] `name:"tags"  oneof:"choice"`
			Key    conga.OptionalFlag[string]   `name:"key"   oneof:"choice"`
		}

		cmd := new(cli)
		app := conga.New(cmd).
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigPaths(higherPath, lowerPath), conga.ConfigCascading()).
			Args([]string{})
		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{}, cmd.Tags.Get())
		assert.Equal(t, conga.SourceConfig, cmd.Tags.Source())
		assert.True(t, cmd.Tags.IsSet())
	})
}

// listEmptyOrigin returns the "from:" origin of an empty `tags` list in a
// config file with ext, as that decoder records it.
func listEmptyOrigin(cfgPath, ext string) string {
	prefix := `config key "tags" in config file "` + cfgPath + `"`

	switch ext {
	case ".json":
		return prefix + ", line 1, column 10"
	case ".yaml":
		return prefix + ", line 1, column 7"
	case ".toml":
		return prefix
	case ".hcl":
		return prefix + ", line 1, column 8"
	}

	return prefix
}
