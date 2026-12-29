package binding_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

type coercionSliceCLI struct {
	noopRunner

	V conga.OptionalFlag[[]int] `env:"CONGA_TEST_COERCE_SLICE_V" name:"v"`
}

type coercionSliceDefaultCLI struct {
	noopRunner

	V conga.OptionalFlag[[]int] `default:"1,x" name:"v"`
}

type coercionBootstrapCLI struct {
	noopRunner

	V conga.OptionalFlag[int] `bootstrap:"true" config:"-" env:"CONGA_TEST_COERCE_BOOT_V" name:"v"`
}

func (c *coercionBootstrapCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return nil
}

type coercionBootstrapDefaultCLI struct {
	noopRunner

	V conga.OptionalFlag[int] `bootstrap:"true" config:"-" default:"x" name:"v"`
}

func (c *coercionBootstrapDefaultCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return nil
}

type coercionSliceDocCLI struct {
	noopRunner

	V conga.OptionalFlag[[]int] `name:"v"`
}

func (c *coercionSliceDocCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("bootstrap").List("v", []string{"1", "x"})
	handle.SetConfig(document)

	return nil
}

type coercionMapDefaultCLI struct {
	noopRunner

	V conga.OptionalFlag[map[string]int] `default:"a=x" name:"v"`
}

type coercionSliceArgCLI struct {
	noopRunner

	V conga.RequiredArg[[]int] `name:"<v>"`
}

type coercionSliceArgDefaultCLI struct {
	noopRunner

	V conga.OptionalArg[[]int] `default:"1,x" name:"[v]"`
}

type coercionMapArgCLI struct {
	noopRunner

	V conga.RequiredArg[map[string]int] `name:"<v>"`
}

type coercionMapArgDefaultCLI struct {
	noopRunner

	V conga.OptionalArg[map[string]int] `default:"a=x" name:"[v]"`
}

type coercionTwoPosArgsCLI struct {
	noopRunner

	First  conga.RequiredArg[int] `name:"<first>"`
	Second conga.RequiredArg[int] `name:"<second>"`
}

type coercionImplicitLeafCLI struct {
	noopRunner

	V conga.OptionalFlag[int] `name:"v"`
}

type coercionImplicitRootCLI struct {
	RunDefault conga.Command[coercionImplicitLeafCLI] `implicit:"true" name:"run"`
}

type coercionCase struct {
	name        string
	args        []string
	environ     map[string]string
	config      string
	message     string
	origin      string // exact origin, or prefix when config != ""
	position    string // suffix on config origin
	note        string
	hint        string
	usage       bool
	commandPath string
	exitCode    int
}

func runCoercionCase[T any](t *testing.T, testCase coercionCase) {
	t.Helper()

	var configPath string

	app := conga.New[T]().Args(testCase.args)
	if testCase.config != "" {
		configPath = writeConfigFile(t, testCase.config)
		app.RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath))
	}

	result := runClassification(t, app)

	assertCoercionCase(t, testCase, configPath, result)
}

func runCoercionCases[T any](t *testing.T, rows []coercionCase) {
	t.Helper()

	for _, testCase := range rows {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			runCoercionCase[T](t, testCase)
		})
	}
}

func runCoercionCasesSequential[T any](t *testing.T, rows []coercionCase) {
	t.Helper()

	for _, testCase := range rows {
		t.Run(testCase.name, func(t *testing.T) {
			for key, value := range testCase.environ {
				t.Setenv(key, value)
			}

			runCoercionCase[T](t, testCase)
		})
	}
}

func assertCoercionCase(t *testing.T, testCase coercionCase, configPath string, result classificationRunResult) {
	t.Helper()

	assert.Error(t, result.err)
	assert.Equal(t, testCase.message, result.err.Error())
	assert.Equal(t, testCase.note, errlines.Note(result.err))
	assert.Equal(t, testCase.hint, errlines.Hint(result.err))
	assert.Equal(t, testCase.exitCode, result.exitCode)
	assert.False(t, result.usageShown)

	if testCase.usage {
		usageErr := assertx.ErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, testCase.commandPath, usageErr.CommandPath())
	} else {
		assertx.NotErrorAs[*conga.UsageError](t, result.err)
	}

	if testCase.origin == "" {
		assert.Zero(t, errlines.Origins(result.err))

		return
	}

	expectedOrigin := testCase.origin
	if configPath != "" {
		expectedOrigin = fmt.Sprintf(`%s in config file %s%s`, testCase.origin, `"`+configPath+`"`, testCase.position)
	}

	assert.Equal(t, []string{expectedOrigin}, errlines.Origins(result.err))
}

// TestCoercionMatrix covers the coercion shapes and sources not already
// exercised by TestErrorSources in test/unit/errors/error_sources_test.go
// (scalar flag CLI/env/JSON/default, map flag CLI/env/JSON, scalar arg
// CLI/default, counter env/JSON) or test/unit/lifecycle/stdio_test.go (stdin).
// Map stdin is omitted per Decision 4 (#298: map values never claim stdin).
// Non-JSON decoders are not repeated because coercion runs after decoding.
func TestCoercionMatrix(t *testing.T) {
	t.Parallel()

	runCoercionCases[coercionSliceCLI](t, []coercionCase{
		{
			name:        "slice flag CLI",
			args:        []string{"--v", "1,x"},
			message:     `invalid integer value "x" for flag --v`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:     "slice flag JSON config",
			args:     []string{},
			config:   `{"v": ["1", "x"]}`,
			message:  `invalid integer value "x" for flag --v`,
			origin:   `config key "v"`,
			position: `, line 1, column 7`,
			usage:    false,
			exitCode: 1,
		},
	})
	runCoercionCases[coercionSliceDocCLI](t, []coercionCase{
		{
			name:     "slice flag ConfigDocument",
			args:     []string{},
			message:  `invalid integer value "x" for flag --v`,
			origin:   `config key "v" set by bootstrap`,
			usage:    false,
			exitCode: 1,
		},
	})
	runCoercionCases[coercionSliceDefaultCLI](t, []coercionCase{
		{
			name:     "slice flag default",
			args:     []string{},
			message:  `invalid integer value "x" for flag --v`,
			origin:   "default value",
			usage:    false,
			exitCode: 1,
		},
	})
	runCoercionCases[coercionMapDefaultCLI](t, []coercionCase{
		{
			name:     "map flag default",
			args:     []string{},
			message:  `value for key "a": invalid integer value "x" for flag --v`,
			origin:   "default value",
			usage:    false,
			exitCode: 1,
		},
	})
	runCoercionCases[coercionBootstrapCLI](t, []coercionCase{
		{
			name:        "bootstrap flag CLI",
			args:        []string{"--v", "x"},
			message:     `invalid integer value "x" for flag --v`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})
	runCoercionCases[coercionBootstrapDefaultCLI](t, []coercionCase{
		{
			name:     "bootstrap flag default",
			args:     []string{},
			message:  `invalid integer value "x" for flag --v`,
			origin:   "default value",
			usage:    false,
			exitCode: 1,
		},
	})
	runCoercionCases[coercionSliceArgCLI](t, []coercionCase{
		{
			name:        "slice positional",
			args:        []string{"1,x"},
			message:     `invalid integer value "x" for argument <v>`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})
	runCoercionCases[coercionSliceArgDefaultCLI](t, []coercionCase{
		{
			name:     "slice positional default",
			args:     []string{},
			message:  `invalid integer value "x" for argument [v]`,
			origin:   "default value",
			usage:    false,
			exitCode: 1,
		},
	})
	runCoercionCases[coercionMapArgCLI](t, []coercionCase{
		{
			name:        "map positional",
			args:        []string{"a=x"},
			message:     `value for key "a": invalid integer value "x" for argument <v>`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})
	runCoercionCases[coercionMapArgDefaultCLI](t, []coercionCase{
		{
			name:     "map positional default",
			args:     []string{},
			message:  `value for key "a": invalid integer value "x" for argument [v]`,
			origin:   "default value",
			usage:    false,
			exitCode: 1,
		},
	})
	runCoercionCases[coercionTwoPosArgsCLI](t, []coercionCase{
		{
			name:        "invalid first positional checked before missing second positional",
			args:        []string{"x"},
			message:     `invalid integer value "x" for argument <first>`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})
	runCoercionCases[coercionImplicitRootCLI](t, []coercionCase{
		{
			name:        "flag on implicit subcommand",
			args:        []string{"--v", "x"},
			message:     `invalid integer value "x" for flag --v`,
			usage:       true,
			commandPath: "app run",
			exitCode:    2,
		},
	})
}

//nolint:paralleltest // uses t.Setenv
func TestCoercionMatrix_Sequential(t *testing.T) {
	runCoercionCasesSequential[coercionSliceCLI](t, []coercionCase{
		{
			name:     "slice flag env",
			args:     []string{},
			environ:  map[string]string{"CONGA_TEST_COERCE_SLICE_V": "1,x"},
			message:  `invalid integer value "x" for flag --v`,
			origin:   "environment variable CONGA_TEST_COERCE_SLICE_V",
			usage:    false,
			exitCode: 1,
		},
	})
	runCoercionCasesSequential[coercionBootstrapCLI](t, []coercionCase{
		{
			name:     "bootstrap flag env",
			args:     []string{},
			environ:  map[string]string{"CONGA_TEST_COERCE_BOOT_V": "x"},
			message:  `invalid integer value "x" for flag --v`,
			origin:   "environment variable CONGA_TEST_COERCE_BOOT_V",
			usage:    false,
			exitCode: 1,
		},
	})
}
