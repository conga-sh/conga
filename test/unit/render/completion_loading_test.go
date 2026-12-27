package render_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/predict"
)

type bootstrapFieldFormsCLI struct {
	noopRunner

	Dir    conga.OptionalFlag[string] `bootstrap:"true" default:"def" env:"CONGA_TEST_BOOT_DIR" short:"d"`
	Target conga.OptionalFlag[string] `predictor:"seen"`

	seenDir string
}

func (c *bootstrapFieldFormsCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.seenDir = c.Dir.Get()

	return nil
}

func newBootstrapFieldApp(cli *bootstrapFieldFormsCLI) *conga.App[bootstrapFieldFormsCLI] {
	return conga.New(cli).
		EnableCompletion().
		Name("app").
		Predictor("seen", predict.Callback(func(_ predict.Context) predict.Predictor {
			return predict.Values("dir=" + cli.seenDir)
		}))
}

func completeBootstrapField(t *testing.T, words ...string) (string, string) {
	t.Helper()

	var (
		buffer bytes.Buffer
		cli    bootstrapFieldFormsCLI
	)

	args := append([]string{"__complete", "export"}, words...)
	app := newBootstrapFieldApp(&cli).
		Stdout(&buffer).
		Args(args)

	assert.NoError(t, app.RunContext(t.Context()))

	return buffer.String(), cli.seenDir
}

// Matrix D: bootstrap flag forms visible to Bootstrap before candidate
// generation, each paired with an ordinary run asserting the same bound value.
func TestCompletion_BootstrapFieldForms(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		words   []string
		runArgs []string
		wantDir string
	}{
		{name: "long equals", words: []string{"--dir=alpha", "--target", ""}, runArgs: []string{"--dir=alpha"}, wantDir: "alpha"},
		{name: "short attached", words: []string{"-dbeta", "--target", ""}, runArgs: []string{"-dbeta"}, wantDir: "beta"},
		{name: "short equals", words: []string{"-d=gamma", "--target", ""}, runArgs: []string{"-d=gamma"}, wantDir: "gamma"},
		{name: "repeated long flag", words: []string{"--dir", "first", "--dir", "second", "--target", ""}, runArgs: []string{"--dir", "first", "--dir", "second"}, wantDir: "second"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, seen := completeBootstrapField(t, testCase.words...)

			expected := `{"candidates":[{"value":"dir=` + testCase.wantDir + `","display":"dir=` + testCase.wantDir + `","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
			assert.Equal(t, expected, got)
			assert.Equal(t, testCase.wantDir, seen)

			var runCLI bootstrapFieldFormsCLI

			app := newBootstrapFieldApp(&runCLI).
				Args(testCase.runArgs)

			err := app.RunContext(t.Context())

			assert.NoError(t, err)
			assert.Equal(t, testCase.wantDir, runCLI.Dir.Get())
			assert.Equal(t, testCase.wantDir, runCLI.seenDir)
		})
	}
}

func TestCompletion_BootstrapFieldForms_Sequential(t *testing.T) {
	t.Setenv("CONGA_TEST_BOOT_DIR", "from-env")

	got, seen := completeBootstrapField(t, "--target", "")

	assert.Equal(t, `{"candidates":[{"value":"dir=from-env","display":"dir=from-env","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	assert.Equal(t, "from-env", seen)

	var runCLI bootstrapFieldFormsCLI

	app := newBootstrapFieldApp(&runCLI).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "from-env", runCLI.Dir.Get())
	assert.Equal(t, "from-env", runCLI.seenDir)
}

type flagValuesContextCLI struct {
	noopRunner

	Label   conga.OptionalFlag[map[string]string] `short:"l"`
	Verbose conga.Counter                         `short:"v"`
	Brief   conga.OptionalFlag[bool]              `negatable:"true"  short:"b"`
	Probe   conga.OptionalFlag[string]            `predictor:"probe"`
}

// Matrix D: predict.Context.FlagValues reflects short attached map values,
// clustered attached bool values, and repeated clustered counters identically
// to an ordinary run.
func TestCompletion_PredictorSeesFlagValues(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		words    []string
		runArgs  []string
		flagName string
		expected string
		checkRun func(t *testing.T, cli *flagValuesContextCLI)
	}{
		{
			name:     "short attached map value",
			words:    []string{"-lapp=web", "--probe", ""},
			runArgs:  []string{"-lapp=web"},
			flagName: "label",
			expected: `{"candidates":[{"value":"app=web","display":"app=web","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			checkRun: func(t *testing.T, cli *flagValuesContextCLI) {
				t.Helper()

				assert.Equal(t, map[string]string{"app": "web"}, cli.Label.Get())
			},
		},
		{
			name:     "clustered attached bool value",
			words:    []string{"-vb=false", "--probe", ""},
			runArgs:  []string{"-vb=false"},
			flagName: "brief",
			expected: `{"candidates":[{"value":"false","display":"false","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			checkRun: func(t *testing.T, cli *flagValuesContextCLI) {
				t.Helper()

				assert.Equal(t, 1, cli.Verbose.Get())
				assert.False(t, cli.Brief.Get())
			},
		},
		{
			name:     "repeated clustered counter and bool",
			words:    []string{"-vvb", "--probe", ""},
			runArgs:  []string{"-vvb"},
			flagName: "verbose",
			expected: `{"candidates":[{"value":"count=2,brief=true","display":"count=2,brief=true","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			checkRun: func(t *testing.T, cli *flagValuesContextCLI) {
				t.Helper()

				assert.Equal(t, 2, cli.Verbose.Get())
				assert.True(t, cli.Brief.Get())
			},
		},
		{
			name:     "negated long bool flag",
			words:    []string{"--no-brief", "--probe", ""},
			runArgs:  []string{"--no-brief"},
			flagName: "brief",
			expected: `{"candidates":[{"value":"false","display":"false","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			checkRun: func(t *testing.T, cli *flagValuesContextCLI) {
				t.Helper()

				assert.False(t, cli.Brief.Get())
			},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				buffer bytes.Buffer
				cli    flagValuesContextCLI
			)

			args := append([]string{"__complete", "export"}, testCase.words...)
			app := conga.New(&cli).
				EnableCompletion().
				Name("app").
				Predictor("probe", predict.Callback(func(compCtx predict.Context) predict.Predictor {
					if testCase.flagName == "verbose" {
						count := len(compCtx.FlagValues("verbose"))
						brief := strings.Join(compCtx.FlagValues("brief"), ",")

						return predict.Values("count=" + strconv.Itoa(count) + ",brief=" + brief)
					}

					return predict.Values(compCtx.FlagValues(testCase.flagName)...)
				})).
				Stdout(&buffer).
				Args(args)

			assert.NoError(t, app.RunContext(t.Context()))
			assert.Equal(t, testCase.expected, buffer.String())

			var runCLI flagValuesContextCLI

			runApp := conga.New(&runCLI).
				EnableCompletion().
				Name("app").
				Predictor("probe", predict.Values()).
				Args(testCase.runArgs)

			err := runApp.RunContext(t.Context())

			assert.NoError(t, err)
			testCase.checkRun(t, &runCLI)
		})
	}
}

type completionBrokenConfigFeatures struct {
	Beta bool `default:"false" help:"Beta gate"`
}

type brokenConfigGatesCLI struct {
	noopRunner

	Config   conga.ConfigFile                               `help:"Config file"`
	Features conga.Features[completionBrokenConfigFeatures] `config:"features"  flag:"feature-gates"`
	Port     conga.OptionalFlag[int]                        `config:"port"      default:"8080"`
	BetaOnly conga.OptionalFlag[bool]                       `feature:"beta"`
}

// Matrix D: feature gate pruning when the config file is valid, has a syntax
// error, or holds a bad value for an unrelated flag.
func TestCompletion_FeatureGatesFromBrokenConfig(t *testing.T) {
	t.Parallel()

	completeWithConfig := func(t *testing.T, content string) string {
		t.Helper()

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(content), 0o600))

		var (
			buffer bytes.Buffer
			cli    brokenConfigGatesCLI
		)

		app := conga.New(&cli).
			EnableCompletion().
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			Name("app").
			Stdout(&buffer).
			Args([]string{
				"__complete", "export",
				"--config-file", path,
				"--beta",
			})

		assert.NoError(t, app.RunContext(t.Context()))

		return buffer.String()
	}

	const (
		betaShown  = `{"candidates":[{"value":"--beta-only","display":"--beta-only","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		betaHidden = `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
	)

	t.Run("valid config enables gated flag", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, betaShown, completeWithConfig(t, `{"features":{"beta":true}}`))
	})

	t.Run("syntax error falls back to default gate", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, betaHidden, completeWithConfig(t, `{not json`))
	})

	t.Run("bad value for unrelated flag keeps gate", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, betaShown, completeWithConfig(t, `{"features":{"beta":true},"port":"not-a-number"}`))
	})
}

type bootstrapReadErrorGatesCLI struct {
	noopRunner

	Config   conga.ConfigFile                               `help:"Config file"`
	Features conga.Features[completionBrokenConfigFeatures] `config:"features"  flag:"feature-gates"`
	BetaOnly conga.OptionalFlag[bool]                       `feature:"beta"`
}

func (c *bootstrapReadErrorGatesCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	_, err := os.ReadFile("missing-bootstrap-file.txt")

	return err
}

// Matrix D: a Bootstrap error returned before SetConfig keeps the config
// file's feature gates. Failing after SetConfig or supplying an unknown key
// in SetConfig is left out because of F5 (TODO.md 5.79).
func TestCompletion_BootstrapReadErrorKeepsFileGates(t *testing.T) {
	t.Parallel()

	const (
		betaShown  = `{"candidates":[{"value":"--beta-only","display":"--beta-only","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
		betaHidden = `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`
	)

	complete := func(t *testing.T, args ...string) string {
		t.Helper()

		var (
			buffer bytes.Buffer
			cli    bootstrapReadErrorGatesCLI
		)

		app := conga.New(&cli).
			EnableCompletion().
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			Name("app").
			Stdout(&buffer).
			Args(append([]string{"__complete", "export"}, args...))

		assert.NoError(t, app.RunContext(t.Context()))

		return buffer.String()
	}

	t.Run("no config file keeps gated flag hidden", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, betaHidden, complete(t, "--beta"))
	})

	t.Run("valid config file keeps gated flag despite bootstrap read error", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"features":{"beta":true}}`), 0o600))

		assert.Equal(t, betaShown, complete(t, "--config-file", path, "--beta"))

		var runCLI bootstrapReadErrorGatesCLI

		runApp := conga.New(&runCLI).
			EnableCompletion().
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			Name("app").
			Args([]string{"--config-file", path})

		err := runApp.RunContext(t.Context())

		assert.Error(t, err)
		assert.IsError(t, err, os.ErrNotExist)
		pathErr := assertx.ErrorAs[*os.PathError](t, err)
		assert.Equal(t, "missing-bootstrap-file.txt", pathErr.Path)
	})
}

type unknownShellCLI struct {
	noopRunner

	Env conga.OptionalFlag[string] `enum:"dev,prod"`
}

func completeForShellArg(t *testing.T, shell string, words ...string) string {
	t.Helper()

	var (
		buffer bytes.Buffer
		cli    unknownShellCLI
	)

	args := append([]string{"__complete", shell}, words...)
	app := conga.New(&cli).
		EnableCompletion().
		Name("app").
		Stdout(&buffer).
		Args(args)

	assert.NoError(t, app.RunContext(t.Context()))

	return buffer.String()
}

// Matrix D: unknown shell identifiers render the export framing. The empty
// shell argument without CONGA_SHELL is left out because its result depends
// on the shell running the test (F6).
func TestCompletion_UnknownShellUsesExport(t *testing.T) {
	t.Parallel()

	got := completeForShellArg(t, "tcsh", "--env", "")

	assert.Equal(t, `{"candidates":[{"value":"dev","display":"dev","tag":"values"},{"value":"prod","display":"prod","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
}

func TestCompletion_UnknownShellUsesExport_Sequential(t *testing.T) {
	t.Run("CONGA_SHELL=fish selects fish framing", func(t *testing.T) {
		t.Setenv("CONGA_SHELL", "fish")

		got := completeForShellArg(t, "", "--env", "")

		assert.Equal(t, "dev\nprod", got)
	})

	t.Run("CONGA_SHELL=tcsh falls back to export framing", func(t *testing.T) {
		t.Setenv("CONGA_SHELL", "tcsh")

		got := completeForShellArg(t, "", "--env", "")

		assert.Equal(t, `{"candidates":[{"value":"dev","display":"dev","tag":"values"},{"value":"prod","display":"prod","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	})
}

type dotenvGateFeatures struct {
	Beta bool `default:"false" env:"CONGA_TEST_DOTENV_BETA"`
}

type dotenvCompletionGatesCLI struct {
	noopRunner

	Features conga.Features[dotenvGateFeatures] `flag:"feature-gates"`
	BetaOnly conga.OptionalFlag[bool]           `feature:"beta"`
}

func TestCompletion_DotenvStopsAtMissingFile_Sequential(t *testing.T) {
	dir := t.TempDir()
	missingPath := filepath.Join(dir, "missing.env")
	existingPath := filepath.Join(dir, "existing.env")
	assert.NoError(t, os.WriteFile(existingPath, []byte("CONGA_TEST_DOTENV_BETA=true\n"), 0o600))

	t.Run("missing first file stops before loading second", func(t *testing.T) {
		var (
			buffer bytes.Buffer
			cli    dotenvCompletionGatesCLI
		)

		app := conga.New(&cli).
			EnableCompletion().
			EnableFeatures().
			Dotenv(missingPath, existingPath).
			SetenvFunc(func(key, value string) {
				t.Setenv(key, value)
			}).
			Name("app").
			Stdout(&buffer).
			Args([]string{"__complete", "export", "--beta"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, buffer.String())
	})

	t.Run("existing file alone enables gated flag", func(t *testing.T) {
		var (
			buffer bytes.Buffer
			cli    dotenvCompletionGatesCLI
		)

		app := conga.New(&cli).
			EnableCompletion().
			EnableFeatures().
			Dotenv(existingPath).
			SetenvFunc(func(key, value string) {
				t.Setenv(key, value)
			}).
			Name("app").
			Stdout(&buffer).
			Args([]string{"__complete", "export", "--beta"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, `{"candidates":[{"value":"--beta-only","display":"--beta-only","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, buffer.String())
	})
}

func TestCompletion_EmptyPatchedArgsFallsBackToWords(t *testing.T) {
	t.Setenv("COMP_LINE", "app |")
	t.Setenv("COMP_POINT", "5")

	got := completeForShellArg(t, "bash", "--env", "")

	assert.Equal(t, "D\t\nC\tdev\nC\tprod", got)
}

func TestCompletion_NoShellArgDoesNotPanic_Sequential(t *testing.T) {
	t.Setenv("CONGA_SHELL", "tcsh")

	var (
		buffer bytes.Buffer
		cli    unknownShellCLI
	)

	app := conga.New(&cli).
		EnableCompletion().
		Name("app").
		Stdout(&buffer).
		Args([]string{"__complete"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, `{"candidates":[{"value":"--env","display":"--env","style":"blue","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"--version","display":"--version","description":"Show version","tag":"longhand flags"},{"value":"--completion","display":"--completion","description":"Generate shell completion script","style":"blue","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, buffer.String())
}
