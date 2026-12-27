package validation_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

// Shape matrix (NaN cells). Field shapes: scalar float64/float32/Ratio flag,
// []float64 slice, RequiredArg positional and OptionalArg positional. Sources:
// CLI (attached flag value), env, TOML, JSON, ConfigDocument and default.
// Command positions: root (all flag tests) and the root optional argument.
// Omitted NaN cells are equivalent, not missing: every source and command
// position funnels through checkValueRange -> spec.Range.Contains, which rejects
// NaN with the same comparison for every range kind, so JSON/YAML/HCL,
// ConfigDocument, env and default share the TOML coercion path here, and a
// subcommand or implicit position binds the same flag through checkValueRange
// as a root flag. The finite-value cross-product (bounds on both sides,
// first against repeated occurrence) is covered by TestConstraintMatrix.

type rangeNanValueCLI struct {
	noopRunner

	Ratio conga.OptionalFlag[float64]   `name:"ratio" range:"0..1"`
	Min   conga.OptionalFlag[float64]   `name:"min"   range:"0.."`
	Max   conga.OptionalFlag[float64]   `name:"max"   range:"..1"`
	Exact conga.OptionalFlag[float64]   `name:"exact" range:"1"`
	F32   conga.OptionalFlag[float32]   `name:"f32"   range:"0..1"`
	List  conga.OptionalFlag[[]float64] `name:"list"  range:"0..1"`
	Pct   conga.OptionalFlag[Ratio]     `name:"pct"   range:"0%..90%"`
}

type rangeNanArgCLI struct {
	noopRunner

	R conga.RequiredArg[float64] `range:"0..1"`
}

type rangeNanOptionalArgCLI struct {
	noopRunner

	R conga.OptionalArg[float64] `range:"0..1"`
}

func TestRange_NaNValueRejected(t *testing.T) {
	t.Parallel()

	t.Run("closed range with NaN", func(t *testing.T) {
		t.Parallel()

		app := conga.New[rangeNanValueCLI]().Args([]string{"--ratio", "NaN"})

		err := app.Run()

		assert.Error(t, err)
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
		assert.Equal(t, "value NaN is out of range [0..1] for flag --ratio", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("closed range with nan", func(t *testing.T) {
		t.Parallel()

		app := conga.New[rangeNanValueCLI]().Args([]string{"--ratio", "nan"})

		err := app.Run()

		assert.Error(t, err)
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
		assert.Equal(t, "value NaN is out of range [0..1] for flag --ratio", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("min only", func(t *testing.T) {
		t.Parallel()

		app := conga.New[rangeNanValueCLI]().Args([]string{"--min", "NaN"})

		err := app.Run()

		assert.Error(t, err)
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
		assert.Equal(t, "value NaN must be >= 0 for flag --min", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("max only", func(t *testing.T) {
		t.Parallel()

		app := conga.New[rangeNanValueCLI]().Args([]string{"--max", "NaN"})

		err := app.Run()

		assert.Error(t, err)
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
		assert.Equal(t, "value NaN must be <= 1 for flag --max", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("exact", func(t *testing.T) {
		t.Parallel()

		app := conga.New[rangeNanValueCLI]().Args([]string{"--exact", "NaN"})

		err := app.Run()

		assert.Error(t, err)
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
		assert.Equal(t, "value NaN is out of range [1..1] for flag --exact", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("float32", func(t *testing.T) {
		t.Parallel()

		app := conga.New[rangeNanValueCLI]().Args([]string{"--f32", "NaN"})

		err := app.Run()

		assert.Error(t, err)
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
		assert.Equal(t, "value NaN is out of range [0..1] for flag --f32", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("slice element", func(t *testing.T) {
		t.Parallel()

		app := conga.New[rangeNanValueCLI]().Args([]string{"--list", "0.5,NaN"})

		err := app.Run()

		assert.Error(t, err)
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
		assert.Equal(t, "value NaN is out of range [0..1] for flag --list", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("text range dialect", func(t *testing.T) {
		t.Parallel()

		app := conga.New[rangeNanValueCLI]().Args([]string{"--pct", "NaN"})

		err := app.Run()

		assert.Error(t, err)
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
		assert.Equal(t, "value NaN is out of range [0%..90%] for flag --pct", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("positional argument", func(t *testing.T) {
		t.Parallel()

		app := conga.New[rangeNanArgCLI]().Args([]string{"NaN"})

		err := app.Run()

		assert.Error(t, err)
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
		assert.Equal(t, "value NaN is out of range [0..1] for argument <r>", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("optional argument", func(t *testing.T) {
		t.Parallel()

		app := conga.New[rangeNanOptionalArgCLI]().Args([]string{"NaN"})

		err := app.Run()

		assert.Error(t, err)
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
		assert.Equal(t, "value NaN is out of range [0..1] for argument <r>", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})
}

type rangeNanEnvCLI struct {
	noopRunner

	Ratio conga.OptionalFlag[float64] `env:"CONGA_TEST_RANGE_NAN_RATIO" name:"ratio" range:"0..1"`
}

func TestRange_NaNRejectedFromEverySource_Sequential(t *testing.T) {
	t.Run("environment", func(t *testing.T) {
		t.Setenv("CONGA_TEST_RANGE_NAN_RATIO", "NaN")

		app := conga.New[rangeNanEnvCLI]().Args(nil)

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value NaN is out of range [0..1] for flag --ratio", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, []string{"environment variable CONGA_TEST_RANGE_NAN_RATIO"}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})
}

type rangeNanTomlCLI struct {
	noopRunner

	Ratio conga.OptionalFlag[float64] `name:"ratio" range:"0..1"`
}

type rangeNanJsonCLI struct {
	noopRunner

	Ratio conga.OptionalFlag[float64] `name:"ratio" range:"0..1"`
}

type rangeNanDefaultCLI struct {
	noopRunner

	Ratio conga.OptionalFlag[float64] `default:"NaN" name:"ratio" range:"0..1"`
}

func TestRange_NaNRejectedFromEverySource(t *testing.T) {
	t.Parallel()

	t.Run("toml", func(t *testing.T) {
		t.Parallel()
		cfgPath := filepath.Join(t.TempDir(), "config.toml")
		assert.NoError(t, os.WriteFile(cfgPath, []byte("ratio = nan\n"), 0o600))

		app := conga.New[rangeNanTomlCLI]().Args(nil).
			RegisterDecoder(".toml", toml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath))

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value NaN is out of range [0..1] for flag --ratio", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, []string{`config key "ratio" in config file "` + cfgPath + `"`}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("json config", func(t *testing.T) {
		t.Parallel()
		cfgPath := filepath.Join(t.TempDir(), "config.json")
		assert.NoError(t, os.WriteFile(cfgPath, []byte(`{"ratio":"NaN"}`), 0o600))

		app := conga.New[rangeNanJsonCLI]().Args(nil).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath))

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value NaN is out of range [0..1] for flag --ratio", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, []string{`config key "ratio" in config file "` + cfgPath + `", line 1, column 10`}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("default", func(t *testing.T) {
		t.Parallel()

		app := conga.New[rangeNanDefaultCLI]().Args(nil)

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value NaN is out of range [0..1] for flag --ratio", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, []string{"default value"}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})
}

type rangeNanNoRangeCLI struct {
	noopRunner

	Ratio conga.OptionalFlag[float64] `name:"ratio"`
}

func TestRange_NaNAcceptedWithoutRange(t *testing.T) {
	t.Parallel()

	cli := new(rangeNanNoRangeCLI)
	app := conga.New(cli).Args([]string{"--ratio", "NaN"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, math.IsNaN(cli.Ratio.Get()))
}

type rangeNanInfiniteCLI struct {
	noopRunner

	R conga.OptionalFlag[float64] `name:"r" range:"-Inf..+Inf"`
}

func TestRange_InfiniteBounds(t *testing.T) {
	t.Parallel()

	t.Run("accepts 7", func(t *testing.T) {
		t.Parallel()

		cli := new(rangeNanInfiniteCLI)
		app := conga.New(cli).Args([]string{"--r", "7"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 7.0, cli.R.Get())
	})

	t.Run("accepts Inf", func(t *testing.T) {
		t.Parallel()

		cli := new(rangeNanInfiniteCLI)
		app := conga.New(cli).Args([]string{"--r", "Inf"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, math.IsInf(cli.R.Get(), 1))
	})

	t.Run("accepts -Inf", func(t *testing.T) {
		t.Parallel()

		cli := new(rangeNanInfiniteCLI)
		app := conga.New(cli).Args([]string{"--r", "-Inf"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, math.IsInf(cli.R.Get(), -1))
	})

	t.Run("rejects NaN", func(t *testing.T) {
		t.Parallel()

		app := conga.New[rangeNanInfiniteCLI]().Args([]string{"--r", "NaN"})

		err := app.Run()

		assert.Error(t, err)
		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, usage.ExitCode())
		assert.Equal(t, "value NaN is out of range [-Inf..+Inf] for flag --r", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})
}
