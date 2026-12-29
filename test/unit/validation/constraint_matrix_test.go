package validation_test

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
)

const matrixEnumNote = "accepted values: low, high"

type matrixFlagsCLI struct {
	noopRunner

	Size   conga.OptionalFlag[int]               `env:"MATRIX_SIZE"   name:"size"        range:"2..5"  short:"s"`
	Label  conga.OptionalFlag[string]            `env:"MATRIX_LABEL"  len:"2..4"         name:"label"  short:"l"`
	Level  conga.OptionalFlag[string]            `enum:"low,high"     env:"MATRIX_LEVEL" name:"level"  short:"e"`
	Nums   conga.OptionalFlag[[]int]             `env:"MATRIX_NUMS"   name:"nums"        range:"2..5"  short:"n"`
	Words  conga.OptionalFlag[[]string]          `env:"MATRIX_WORDS"  len:"2..4"         name:"words"  short:"w"`
	Modes  conga.OptionalFlag[[]string]          `enum:"low,high"     env:"MATRIX_MODES" name:"modes"  short:"o"`
	Zones  conga.OptionalFlag[[]string]          `env:"MATRIX_ZONES"  items:"2..3"       name:"zones"  short:"z"`
	Labels conga.OptionalFlag[map[string]string] `env:"MATRIX_LABELS" items:"2..3"       name:"labels" short:"m"`
}

type matrixDefaultFlagsCLI struct {
	noopRunner

	Label conga.OptionalFlag[string]   `default:"a"       len:"2..4"      name:"label"`
	Level conga.OptionalFlag[string]   `default:"mid"     enum:"low,high" name:"level"`
	Nums  conga.OptionalFlag[[]int]    `default:"2,6"     name:"nums"     range:"2..5"`
	Words conga.OptionalFlag[[]string] `default:"ab,a"    len:"2..4"      name:"words"`
	Modes conga.OptionalFlag[[]string] `default:"low,mid" enum:"low,high" name:"modes"`
	Zones conga.OptionalFlag[[]string] `default:"a"       items:"2..3"    name:"zones"`
}

type matrixReqRangeArgCLI struct {
	noopRunner

	Value conga.RequiredArg[int] `name:"<val>" range:"2..5"`
}

type matrixReqRangeArgDefaultCLI struct {
	noopRunner

	Value conga.RequiredArg[int] `default:"6" name:"<val>" range:"2..5"`
}

type matrixReqLenArgCLI struct {
	noopRunner

	Value conga.RequiredArg[string] `len:"2..4" name:"<val>"`
}

type matrixReqLenArgDefaultCLI struct {
	noopRunner

	Value conga.RequiredArg[string] `default:"a" len:"2..4" name:"<val>"`
}

type matrixReqEnumArgCLI struct {
	noopRunner

	Value conga.RequiredArg[string] `enum:"low,high" name:"<val>"`
}

type matrixReqEnumArgDefaultCLI struct {
	noopRunner

	Value conga.RequiredArg[string] `default:"mid" enum:"low,high" name:"<val>"`
}

type matrixOptRangeArgCLI struct {
	noopRunner

	Value conga.OptionalArg[int] `name:"[val]" range:"2..5"`
}

type matrixOptRangeArgDefaultCLI struct {
	noopRunner

	Value conga.OptionalArg[int] `default:"6" name:"[val]" range:"2..5"`
}

type matrixOptLenArgCLI struct {
	noopRunner

	Value conga.OptionalArg[string] `len:"2..4" name:"[val]"`
}

type matrixOptLenArgDefaultCLI struct {
	noopRunner

	Value conga.OptionalArg[string] `default:"a" len:"2..4" name:"[val]"`
}

type matrixOptEnumArgCLI struct {
	noopRunner

	Value conga.OptionalArg[string] `enum:"low,high" name:"[val]"`
}

type matrixOptEnumArgDefaultCLI struct {
	noopRunner

	Value conga.OptionalArg[string] `default:"mid" enum:"low,high" name:"[val]"`
}

type matrixSliceRangeArgCLI struct {
	noopRunner

	Values conga.OptionalArg[[]int] `name:"[vals...]" range:"2..5"`
}

type matrixSliceRangeArgDefaultCLI struct {
	noopRunner

	Values conga.OptionalArg[[]int] `default:"2,6" name:"[vals...]" range:"2..5"`
}

type matrixSliceLenArgCLI struct {
	noopRunner

	Values conga.OptionalArg[[]string] `len:"2..4" name:"[vals...]"`
}

type matrixSliceLenArgDefaultCLI struct {
	noopRunner

	Values conga.OptionalArg[[]string] `default:"ab,a" len:"2..4" name:"[vals...]"`
}

type matrixSliceEnumArgCLI struct {
	noopRunner

	Values conga.OptionalArg[[]string] `enum:"low,high" name:"[vals...]"`
}

type matrixSliceEnumArgDefaultCLI struct {
	noopRunner

	Values conga.OptionalArg[[]string] `default:"low,mid" enum:"low,high" name:"[vals...]"`
}

type matrixSliceItemsArgCLI struct {
	noopRunner

	Values conga.OptionalArg[[]string] `items:"2..3" name:"[vals...]"`
}

type matrixSliceItemsArgDefaultCLI struct {
	noopRunner

	Values conga.OptionalArg[[]string] `default:"a" items:"2..3" name:"[vals...]"`
}

type matrixMapItemsArgCLI struct {
	noopRunner

	Labels conga.OptionalArg[map[string]string] `items:"2..3" name:"[labels...]"`
}

type matrixMapItemsArgDefaultCLI struct {
	noopRunner

	Labels conga.OptionalArg[map[string]string] `default:"a=1" items:"2..3" name:"[labels...]"`
}

type matrixSubScalarCLI struct {
	noopRunner

	Size  conga.OptionalFlag[int]    `env:"MATRIX_SUB_SIZE"  name:"size"            range:"2..5" short:"s"`
	Label conga.OptionalFlag[string] `env:"MATRIX_SUB_LABEL" len:"2..4"             name:"label" short:"l"`
	Level conga.OptionalFlag[string] `enum:"low,high"        env:"MATRIX_SUB_LEVEL" name:"level" short:"e"`
}

type matrixSubRootCLI struct {
	Sub conga.Command[matrixSubScalarCLI] `name:"sub"`
}

type matrixImplicitRootCLI struct {
	Run conga.Command[matrixSubScalarCLI] `implicit:"true" name:"run"`
}

type matrixSubDefaultScalarCLI struct {
	noopRunner

	Size  conga.OptionalFlag[int]    `default:"6"   name:"size"     range:"2..5"`
	Label conga.OptionalFlag[string] `default:"a"   len:"2..4"      name:"label"`
	Level conga.OptionalFlag[string] `default:"mid" enum:"low,high" name:"level"`
}

type matrixSubDefaultRootCLI struct {
	Sub conga.Command[matrixSubDefaultScalarCLI] `name:"sub"`
}

type matrixImplicitDefaultRootCLI struct {
	Run conga.Command[matrixSubDefaultScalarCLI] `implicit:"true" name:"run"`
}

type matrixBootstrapScalarCLI struct {
	noopRunner

	Size  conga.OptionalFlag[int]    `bootstrap:"true" env:"MATRIX_BOOT_SIZE"  name:"size"             range:"2..5" short:"s"`
	Label conga.OptionalFlag[string] `bootstrap:"true" env:"MATRIX_BOOT_LABEL" len:"2..4"              name:"label" short:"l"`
	Level conga.OptionalFlag[string] `bootstrap:"true" enum:"low,high"         env:"MATRIX_BOOT_LEVEL" name:"level" short:"e"`

	bootstrapped bool
}

func (c *matrixBootstrapScalarCLI) Bootstrap(context.Context, *conga.Bootstrap) error {
	c.bootstrapped = true

	return nil
}

type matrixBootstrapDefaultRangeCLI struct {
	noopRunner

	Size conga.OptionalFlag[int] `bootstrap:"true" default:"6" name:"size" range:"2..5"`

	bootstrapped bool
}

func (c *matrixBootstrapDefaultRangeCLI) Bootstrap(context.Context, *conga.Bootstrap) error {
	c.bootstrapped = true

	return nil
}

type matrixBootstrapDefaultLenCLI struct {
	noopRunner

	Label conga.OptionalFlag[string] `bootstrap:"true" default:"a" len:"2..4" name:"label"`

	bootstrapped bool
}

func (c *matrixBootstrapDefaultLenCLI) Bootstrap(context.Context, *conga.Bootstrap) error {
	c.bootstrapped = true

	return nil
}

type matrixBootstrapDefaultEnumCLI struct {
	noopRunner

	Level conga.OptionalFlag[string] `bootstrap:"true" default:"mid" enum:"low,high" name:"level"`

	bootstrapped bool
}

func (c *matrixBootstrapDefaultEnumCLI) Bootstrap(context.Context, *conga.Bootstrap) error {
	c.bootstrapped = true

	return nil
}

type matrixOrigin struct {
	key string
	col int
}

type matrixCase struct {
	name               string
	args               []string
	environ            map[string]string
	config             string
	origin             matrixOrigin
	expectBootstrapped bool
	accept             bool
	message            string
	from               string
	note               string
	hint               string
	usage              bool
	commandPath        string
	exitCode           int
}

type bootstrapObserver interface {
	isBootstrapped() bool
}

func (c *matrixBootstrapScalarCLI) isBootstrapped() bool       { return c.bootstrapped }
func (c *matrixBootstrapDefaultRangeCLI) isBootstrapped() bool { return c.bootstrapped }
func (c *matrixBootstrapDefaultLenCLI) isBootstrapped() bool   { return c.bootstrapped }
func (c *matrixBootstrapDefaultEnumCLI) isBootstrapped() bool  { return c.bootstrapped }

func runConstraintCases[T any](t *testing.T, rows []matrixCase) {
	t.Helper()

	for _, testCase := range rows {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertConstraintRow[T](t, testCase)
		})
	}
}

func runConstraintCasesSequential[T any](t *testing.T, rows []matrixCase) {
	t.Helper()

	for _, testCase := range rows {
		t.Run(testCase.name, func(t *testing.T) {
			assertConstraintRow[T](t, testCase)
		})
	}
}

func runConstraintBootstrapCases[T any, PT interface {
	*T
	bootstrapObserver
}](t *testing.T, rows []matrixCase) {
	t.Helper()

	for _, testCase := range rows {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertConstraintBootstrapRow[T, PT](t, testCase)
		})
	}
}

func runConstraintBootstrapCasesSequential[T any, PT interface {
	*T
	bootstrapObserver
}](t *testing.T, rows []matrixCase) {
	t.Helper()

	for _, testCase := range rows {
		t.Run(testCase.name, func(t *testing.T) {
			assertConstraintBootstrapRow[T, PT](t, testCase)
		})
	}
}

func assertConstraintRow[T any](t *testing.T, testCase matrixCase) {
	t.Helper()

	for key, value := range testCase.environ {
		t.Setenv(key, value)
	}

	app := conga.New[T]().Args(testCase.args)

	var dynamicOrigin string

	if testCase.config != "" {
		configPath := writeConfigFile(t, testCase.config)
		app = app.
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath))

		if testCase.origin.col > 0 {
			dynamicOrigin = fmt.Sprintf(`config key %q in config file %s, line 1, column %d`, testCase.origin.key, `"`+configPath+`"`, testCase.origin.col)
		}
	}

	result := runClassification(t, app)
	assertConstraintOutcome(t, result, dynamicOrigin, testCase)
}

func assertConstraintBootstrapRow[T any, PT interface {
	*T
	bootstrapObserver
}](t *testing.T, testCase matrixCase) {
	t.Helper()

	for key, value := range testCase.environ {
		t.Setenv(key, value)
	}

	var cli T

	ptr := PT(&cli)
	app := conga.New(ptr).Args(testCase.args)

	result := runClassification(t, app)
	assert.Equal(t, testCase.expectBootstrapped, ptr.isBootstrapped())
	assertConstraintOutcome(t, result, "", testCase)
}

func assertConstraintOutcome(t *testing.T, result classificationRunResult, dynamicOrigin string, testCase matrixCase) {
	t.Helper()

	if testCase.accept {
		assert.NoError(t, result.err)
		assert.Equal(t, 0, result.exitCode)
		assert.Equal(t, "", result.output)

		return
	}

	wantFrom := testCase.from
	if dynamicOrigin != "" {
		wantFrom = dynamicOrigin
	}

	want := rejection{
		message:     testCase.message,
		from:        wantFrom,
		note:        testCase.note,
		hint:        testCase.hint,
		usage:       testCase.usage,
		commandPath: testCase.commandPath,
		exitCode:    testCase.exitCode,
	}

	assertRejection(t, result, want)
}

type matrixDocumentFlagsCLI struct {
	noopRunner

	document *conga.ConfigDocument

	Size   conga.OptionalFlag[int]               `name:"size"     range:"2..5"`
	Label  conga.OptionalFlag[string]            `len:"2..4"      name:"label"`
	Level  conga.OptionalFlag[string]            `enum:"low,high" name:"level"`
	Nums   conga.OptionalFlag[[]int]             `name:"nums"     range:"2..5"`
	Words  conga.OptionalFlag[[]string]          `len:"2..4"      name:"words"`
	Modes  conga.OptionalFlag[[]string]          `enum:"low,high" name:"modes"`
	Zones  conga.OptionalFlag[[]string]          `items:"2..3"    name:"zones"`
	Labels conga.OptionalFlag[map[string]string] `items:"2..3"    name:"labels"`
}

func (c *matrixDocumentFlagsCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

type matrixDocumentSubRootCLI struct {
	document *conga.ConfigDocument

	Sub conga.Command[matrixSubScalarCLI] `name:"sub"`
}

func (c *matrixDocumentSubRootCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

type matrixDocumentImplicitRootCLI struct {
	document *conga.ConfigDocument

	Run conga.Command[matrixSubScalarCLI] `implicit:"true" name:"run"`
}

func (c *matrixDocumentImplicitRootCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

// TestConstraintMatrix_ConfigDocument has one t.Run per constraint and shape
// cell whose value comes from a ConfigDocument that the subtest builds and the
// command's Bootstrap hook passes to SetConfig.
func TestConstraintMatrix_ConfigDocument(t *testing.T) {
	t.Parallel()

	t.Run("scalar flag/range", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").Int("size", 6)

		cli := new(matrixDocumentFlagsCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     `config key "size" set by profile dev`,
			exitCode: 1,
		})
	})

	t.Run("scalar flag/len", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").String("label", "a")

		cli := new(matrixDocumentFlagsCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     `config key "label" set by profile dev`,
			exitCode: 1,
		})
	})

	t.Run("scalar flag/enum", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").String("level", "mid")

		cli := new(matrixDocumentFlagsCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:  `invalid value "mid" for flag --level`,
			from:     `config key "level" set by profile dev`,
			note:     matrixEnumNote,
			exitCode: 1,
		})
	})

	t.Run("slice flag element/range", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").List("nums", []string{"2", "6"})

		cli := new(matrixDocumentFlagsCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:  "value 6 is out of range [2..5] for flag --nums",
			from:     `config key "nums" set by profile dev`,
			exitCode: 1,
		})
	})

	t.Run("slice flag element/len", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").List("words", []string{"ab", "a"})

		cli := new(matrixDocumentFlagsCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:  `value "a" length 1 is out of range [2..4] for flag --words`,
			from:     `config key "words" set by profile dev`,
			exitCode: 1,
		})
	})

	t.Run("slice flag element/enum", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").List("modes", []string{"low", "mid"})

		cli := new(matrixDocumentFlagsCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:  `invalid value "mid" for flag --modes`,
			from:     `config key "modes" set by profile dev`,
			note:     matrixEnumNote,
			exitCode: 1,
		})
	})

	t.Run("slice flag items/items", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").List("zones", []string{"a"})

		cli := new(matrixDocumentFlagsCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:  "item count 1 is out of range [2..3] for flag --zones",
			from:     `config key "zones" set by profile dev`,
			exitCode: 1,
		})
	})

	t.Run("map flag items/items", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").Map("labels", map[string]string{"a": "1"})

		cli := new(matrixDocumentFlagsCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		result := runClassification(t, app)

		// A map merges keys across tiers, so the error names no origin.
		assertRejection(t, result, rejection{
			message:  "item count 1 is out of range [2..3] for flag --labels",
			exitCode: 1,
		})
	})

	t.Run("subcommand scalar/range", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").Section("sub").Int("size", 6)

		cli := new(matrixDocumentSubRootCLI)
		cli.document = document
		app := conga.New(cli).Args([]string{"sub"})

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     `config key "sub.size" set by profile dev`,
			exitCode: 1,
		})
	})

	t.Run("subcommand scalar/len", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").Section("sub").String("label", "a")

		cli := new(matrixDocumentSubRootCLI)
		cli.document = document
		app := conga.New(cli).Args([]string{"sub"})

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     `config key "sub.label" set by profile dev`,
			exitCode: 1,
		})
	})

	t.Run("subcommand scalar/enum", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").Section("sub").String("level", "mid")

		cli := new(matrixDocumentSubRootCLI)
		cli.document = document
		app := conga.New(cli).Args([]string{"sub"})

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:  `invalid value "mid" for flag --level`,
			from:     `config key "sub.level" set by profile dev`,
			note:     matrixEnumNote,
			exitCode: 1,
		})
	})

	t.Run("implicit subcommand scalar/range", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").Section("run").Int("size", 6)

		cli := new(matrixDocumentImplicitRootCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     `config key "run.size" set by profile dev`,
			exitCode: 1,
		})
	})

	t.Run("implicit subcommand scalar/len", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").Section("run").String("label", "a")

		cli := new(matrixDocumentImplicitRootCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     `config key "run.label" set by profile dev`,
			exitCode: 1,
		})
	})

	t.Run("implicit subcommand scalar/enum", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").Section("run").String("level", "mid")

		cli := new(matrixDocumentImplicitRootCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:  `invalid value "mid" for flag --level`,
			from:     `config key "run.level" set by profile dev`,
			note:     matrixEnumNote,
			exitCode: 1,
		})
	})
}

// TestConstraintMatrix covers constraint (range, len, items, enum) x shape
// (scalar flag, slice flag element, slice flag items, map flag items, required
// arg, optional arg, slice arg element, slice arg items, map arg items) x
// source (CLI separate, CLI attached, CLI short, env, JSON config, default),
// plus subcommand, implicit subcommand, and bootstrap-tagged scalar flags.
//
// The ConfigDocument cells (8 root flag, 3 subcommand, 3 implicit subcommand)
// live in TestConstraintMatrix_ConfigDocument: each subtest builds its document,
// and the command's Bootstrap hook passes it to SetConfig.
//
// Skipped cells already covered by test/unit/errors/error_sources_test.go (13):
//   - scalar flag range: CLI separate, env, JSON config, default
//   - scalar flag len: CLI separate, env
//   - scalar flag enum: CLI separate, env, JSON config
//   - slice flag items: CLI separate, JSON config
//   - map flag items: default
//   - required arg range: CLI separate
//
// Impossible cells:
//   - items on scalar flag, required arg, optional arg (scalar values have no item count)
//   - range, len, enum on map flag items and map arg items (maps validate item count only)
//   - CLI attached, CLI short, env, JSON config, ConfigDocument on positionals (required/optional/slice/map args)
//   - JSON config, ConfigDocument on bootstrap-tagged flags (bootstrap runs before config resolution)
func TestConstraintMatrix(t *testing.T) {
	t.Parallel()

	runConstraintCases[matrixFlagsCLI](t, []matrixCase{
		{
			name:   "accept/range min bound",
			args:   []string{"--size", "2"},
			accept: true,
		},
		{
			name:   "accept/range max bound",
			args:   []string{"--size", "5"},
			accept: true,
		},
		{
			name:   "accept/len min bound",
			args:   []string{"--label", "ab"},
			accept: true,
		},
		{
			name:   "accept/len max bound",
			args:   []string{"--label", "abcd"},
			accept: true,
		},
		{
			name:   "accept/items slice min bound",
			args:   []string{"--zones", "a,b"},
			accept: true,
		},
		{
			name:   "accept/items slice max bound",
			args:   []string{"--zones", "a,b,c"},
			accept: true,
		},
		{
			name:   "accept/items map min bound",
			args:   []string{"--labels", "a=1,b=2"},
			accept: true,
		},
		{
			name:   "accept/items map max bound",
			args:   []string{"--labels", "a=1,b=2,c=3"},
			accept: true,
		},
		{
			name:   "accept/enum first value",
			args:   []string{"--level", "low"},
			accept: true,
		},
		{
			name:   "accept/enum second value",
			args:   []string{"--level", "high"},
			accept: true,
		},
		{
			name:        "scalar flag/range/cli attached",
			args:        []string{"--size=6"},
			message:     "value 6 is out of range [2..5] for flag --size",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "scalar flag/range/cli short",
			args:        []string{"-s", "6"},
			message:     "value 6 is out of range [2..5] for flag --size",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "scalar flag/len/cli attached",
			args:        []string{"--label=a"},
			message:     `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "scalar flag/len/cli short",
			args:        []string{"-l", "a"},
			message:     `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:     "scalar flag/len/json config",
			config:   `{"label": "a"}`,
			origin:   matrixOrigin{key: "label", col: 11},
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			exitCode: 1,
		},
		{
			name:        "scalar flag/enum/cli attached",
			args:        []string{"--level=mid"},
			message:     `invalid value "mid" for flag --level`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "scalar flag/enum/cli short",
			args:        []string{"-e", "mid"},
			message:     `invalid value "mid" for flag --level`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "slice flag element/range/cli separate",
			args:        []string{"--nums", "2,6"},
			message:     "value 6 is out of range [2..5] for flag --nums",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "slice flag element/range/cli attached",
			args:        []string{"--nums=2,6"},
			message:     "value 6 is out of range [2..5] for flag --nums",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "slice flag element/range/cli short",
			args:        []string{"-n", "2,6"},
			message:     "value 6 is out of range [2..5] for flag --nums",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:     "slice flag element/range/json config",
			config:   `{"nums": [2, 6]}`,
			origin:   matrixOrigin{key: "nums", col: 10},
			message:  "value 6 is out of range [2..5] for flag --nums",
			exitCode: 1,
		},
		{
			name:        "slice flag element/len/cli separate",
			args:        []string{"--words", "ab,a"},
			message:     `value "a" length 1 is out of range [2..4] for flag --words`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "slice flag element/len/cli attached",
			args:        []string{"--words=ab,a"},
			message:     `value "a" length 1 is out of range [2..4] for flag --words`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "slice flag element/len/cli short",
			args:        []string{"-w", "ab,a"},
			message:     `value "a" length 1 is out of range [2..4] for flag --words`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:     "slice flag element/len/json config",
			config:   `{"words": ["ab", "a"]}`,
			origin:   matrixOrigin{key: "words", col: 11},
			message:  `value "a" length 1 is out of range [2..4] for flag --words`,
			exitCode: 1,
		},
		{
			name:        "slice flag element/enum/cli separate",
			args:        []string{"--modes", "low,mid"},
			message:     `invalid value "mid" for flag --modes`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "slice flag element/enum/cli attached",
			args:        []string{"--modes=low,mid"},
			message:     `invalid value "mid" for flag --modes`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "slice flag element/enum/cli short",
			args:        []string{"-o", "low,mid"},
			message:     `invalid value "mid" for flag --modes`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:     "slice flag element/enum/json config",
			config:   `{"modes": ["low", "mid"]}`,
			origin:   matrixOrigin{key: "modes", col: 11},
			message:  `invalid value "mid" for flag --modes`,
			note:     matrixEnumNote,
			exitCode: 1,
		},
		{
			name:        "slice flag items/items/cli attached",
			args:        []string{"--zones=a"},
			message:     "item count 1 is out of range [2..3] for flag --zones",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "slice flag items/items/cli short",
			args:        []string{"-z", "a"},
			message:     "item count 1 is out of range [2..3] for flag --zones",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "map flag items/items/cli separate",
			args:        []string{"--labels", "a=1"},
			message:     "item count 1 is out of range [2..3] for flag --labels",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "map flag items/items/cli attached",
			args:        []string{"--labels=a=1"},
			message:     "item count 1 is out of range [2..3] for flag --labels",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "map flag items/items/cli short",
			args:        []string{"-m", "a=1"},
			message:     "item count 1 is out of range [2..3] for flag --labels",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:     "map flag items/items/json config",
			config:   `{"labels": {"a": "1"}}`,
			origin:   matrixOrigin{key: "labels", col: 0},
			message:  "item count 1 is out of range [2..3] for flag --labels",
			exitCode: 1,
		},
	})

	runConstraintCases[matrixDefaultFlagsCLI](t, []matrixCase{
		{
			name:     "scalar flag/len/default",
			args:     []string{"--level", "low", "--nums", "2,3", "--words", "ab,cd", "--modes", "low,high", "--zones", "a,b"},
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "scalar flag/enum/default",
			args:     []string{"--label", "ab", "--nums", "2,3", "--words", "ab,cd", "--modes", "low,high", "--zones", "a,b"},
			message:  `invalid value "mid" for flag --level`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},
		{
			name:     "slice flag element/range/default",
			args:     []string{"--label", "ab", "--level", "low", "--words", "ab,cd", "--modes", "low,high", "--zones", "a,b"},
			message:  "value 6 is out of range [2..5] for flag --nums",
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "slice flag element/len/default",
			args:     []string{"--label", "ab", "--level", "low", "--nums", "2,3", "--modes", "low,high", "--zones", "a,b"},
			message:  `value "a" length 1 is out of range [2..4] for flag --words`,
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "slice flag element/enum/default",
			args:     []string{"--label", "ab", "--level", "low", "--nums", "2,3", "--words", "ab,cd", "--zones", "a,b"},
			message:  `invalid value "mid" for flag --modes`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},
		{
			name:     "slice flag items/items/default",
			args:     []string{"--label", "ab", "--level", "low", "--nums", "2,3", "--words", "ab,cd", "--modes", "low,high"},
			message:  "item count 1 is out of range [2..3] for flag --zones",
			from:     "default value",
			exitCode: 1,
		},
	})

	runConstraintCases[matrixReqRangeArgCLI](t, []matrixCase{
		{
			name:   "accept/required arg range bounds",
			args:   []string{"2"},
			accept: true,
		},
		{
			name:   "accept/required arg range max bound",
			args:   []string{"5"},
			accept: true,
		},
	})

	runConstraintCases[matrixReqRangeArgDefaultCLI](t, []matrixCase{
		{
			name:     "required arg/range/default",
			message:  "value 6 is out of range [2..5] for argument <val>",
			from:     "default value",
			exitCode: 1,
		},
	})

	runConstraintCases[matrixReqLenArgCLI](t, []matrixCase{
		{
			name:        "required arg/len/cli separate",
			args:        []string{"a"},
			message:     `value "a" length 1 is out of range [2..4] for argument <val>`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})

	runConstraintCases[matrixReqLenArgDefaultCLI](t, []matrixCase{
		{
			name:     "required arg/len/default",
			message:  `value "a" length 1 is out of range [2..4] for argument <val>`,
			from:     "default value",
			exitCode: 1,
		},
	})

	runConstraintCases[matrixReqEnumArgCLI](t, []matrixCase{
		{
			name:        "required arg/enum/cli separate",
			args:        []string{"mid"},
			message:     `invalid value "mid" for argument <val>`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})

	runConstraintCases[matrixReqEnumArgDefaultCLI](t, []matrixCase{
		{
			name:     "required arg/enum/default",
			message:  `invalid value "mid" for argument <val>`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},
	})

	runConstraintCases[matrixOptRangeArgCLI](t, []matrixCase{
		{
			name:        "optional arg/range/cli separate",
			args:        []string{"6"},
			message:     "value 6 is out of range [2..5] for argument [val]",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})

	runConstraintCases[matrixOptRangeArgDefaultCLI](t, []matrixCase{
		{
			name:     "optional arg/range/default",
			message:  "value 6 is out of range [2..5] for argument [val]",
			from:     "default value",
			exitCode: 1,
		},
	})

	runConstraintCases[matrixOptLenArgCLI](t, []matrixCase{
		{
			name:        "optional arg/len/cli separate",
			args:        []string{"a"},
			message:     `value "a" length 1 is out of range [2..4] for argument [val]`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})

	runConstraintCases[matrixOptLenArgDefaultCLI](t, []matrixCase{
		{
			name:     "optional arg/len/default",
			message:  `value "a" length 1 is out of range [2..4] for argument [val]`,
			from:     "default value",
			exitCode: 1,
		},
	})

	runConstraintCases[matrixOptEnumArgCLI](t, []matrixCase{
		{
			name:        "optional arg/enum/cli separate",
			args:        []string{"mid"},
			message:     `invalid value "mid" for argument [val]`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})

	runConstraintCases[matrixOptEnumArgDefaultCLI](t, []matrixCase{
		{
			name:     "optional arg/enum/default",
			message:  `invalid value "mid" for argument [val]`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},
	})

	runConstraintCases[matrixSliceRangeArgCLI](t, []matrixCase{
		{
			name:        "slice arg element/range/cli separate",
			args:        []string{"2", "6"},
			message:     "value 6 is out of range [2..5] for argument [vals...]",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})

	runConstraintCases[matrixSliceRangeArgDefaultCLI](t, []matrixCase{
		{
			name:     "slice arg element/range/default",
			message:  "value 6 is out of range [2..5] for argument [vals...]",
			from:     "default value",
			exitCode: 1,
		},
	})

	runConstraintCases[matrixSliceLenArgCLI](t, []matrixCase{
		{
			name:        "slice arg element/len/cli separate",
			args:        []string{"ab", "a"},
			message:     `value "a" length 1 is out of range [2..4] for argument [vals...]`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})

	runConstraintCases[matrixSliceLenArgDefaultCLI](t, []matrixCase{
		{
			name:     "slice arg element/len/default",
			message:  `value "a" length 1 is out of range [2..4] for argument [vals...]`,
			from:     "default value",
			exitCode: 1,
		},
	})

	runConstraintCases[matrixSliceEnumArgCLI](t, []matrixCase{
		{
			name:        "slice arg element/enum/cli separate",
			args:        []string{"low", "mid"},
			message:     `invalid value "mid" for argument [vals...]`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})

	runConstraintCases[matrixSliceEnumArgDefaultCLI](t, []matrixCase{
		{
			name:     "slice arg element/enum/default",
			message:  `invalid value "mid" for argument [vals...]`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},
	})

	runConstraintCases[matrixSliceItemsArgCLI](t, []matrixCase{
		{
			name:   "accept/slice arg items bounds",
			args:   []string{"a", "b"},
			accept: true,
		},
		{
			name:   "accept/slice arg items max bound",
			args:   []string{"a", "b", "c"},
			accept: true,
		},
		{
			name:        "slice arg items/items/cli separate",
			args:        []string{"a"},
			message:     "item count 1 is out of range [2..3] for argument [vals...]",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})

	runConstraintCases[matrixSliceItemsArgDefaultCLI](t, []matrixCase{
		{
			name:     "slice arg items/items/default",
			message:  "item count 1 is out of range [2..3] for argument [vals...]",
			from:     "default value",
			exitCode: 1,
		},
	})

	runConstraintCases[matrixMapItemsArgCLI](t, []matrixCase{
		{
			name:   "accept/map arg items min bound",
			args:   []string{"a=1", "b=2"},
			accept: true,
		},
		{
			name:   "accept/map arg items max bound",
			args:   []string{"a=1", "b=2", "c=3"},
			accept: true,
		},
		{
			name:        "map arg items/items/cli separate",
			args:        []string{"a=1"},
			message:     "item count 1 is out of range [2..3] for argument [labels...]",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})

	runConstraintCases[matrixMapItemsArgDefaultCLI](t, []matrixCase{
		{
			name:     "map arg items/items/default",
			message:  "item count 1 is out of range [2..3] for argument [labels...]",
			from:     "default value",
			exitCode: 1,
		},
	})

	runConstraintCases[matrixSubRootCLI](t, []matrixCase{
		{
			name:   "accept/subcommand scalar range bounds",
			args:   []string{"sub", "--size", "2"},
			accept: true,
		},
		{
			name:        "subcommand scalar/range/cli separate",
			args:        []string{"sub", "--size", "6"},
			message:     "value 6 is out of range [2..5] for flag --size",
			usage:       true,
			commandPath: "app sub",
			exitCode:    2,
		},
		{
			name:        "subcommand scalar/range/cli attached",
			args:        []string{"sub", "--size=6"},
			message:     "value 6 is out of range [2..5] for flag --size",
			usage:       true,
			commandPath: "app sub",
			exitCode:    2,
		},
		{
			name:        "subcommand scalar/range/cli short",
			args:        []string{"sub", "-s", "6"},
			message:     "value 6 is out of range [2..5] for flag --size",
			usage:       true,
			commandPath: "app sub",
			exitCode:    2,
		},
		{
			name:     "subcommand scalar/range/json config",
			args:     []string{"sub"},
			config:   `{"sub": {"size": 6}}`,
			origin:   matrixOrigin{key: "sub.size", col: 18},
			message:  "value 6 is out of range [2..5] for flag --size",
			exitCode: 1,
		},
		{
			name:        "subcommand scalar/len/cli separate",
			args:        []string{"sub", "--label", "a"},
			message:     `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:       true,
			commandPath: "app sub",
			exitCode:    2,
		},
		{
			name:        "subcommand scalar/len/cli attached",
			args:        []string{"sub", "--label=a"},
			message:     `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:       true,
			commandPath: "app sub",
			exitCode:    2,
		},
		{
			name:        "subcommand scalar/len/cli short",
			args:        []string{"sub", "-l", "a"},
			message:     `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:       true,
			commandPath: "app sub",
			exitCode:    2,
		},
		{
			name:     "subcommand scalar/len/json config",
			args:     []string{"sub"},
			config:   `{"sub": {"label": "a"}}`,
			origin:   matrixOrigin{key: "sub.label", col: 19},
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			exitCode: 1,
		},
		{
			name:        "subcommand scalar/enum/cli separate",
			args:        []string{"sub", "--level", "mid"},
			message:     `invalid value "mid" for flag --level`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app sub",
			exitCode:    2,
		},
		{
			name:        "subcommand scalar/enum/cli attached",
			args:        []string{"sub", "--level=mid"},
			message:     `invalid value "mid" for flag --level`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app sub",
			exitCode:    2,
		},
		{
			name:        "subcommand scalar/enum/cli short",
			args:        []string{"sub", "-e", "mid"},
			message:     `invalid value "mid" for flag --level`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app sub",
			exitCode:    2,
		},
		{
			name:     "subcommand scalar/enum/json config",
			args:     []string{"sub"},
			config:   `{"sub": {"level": "mid"}}`,
			origin:   matrixOrigin{key: "sub.level", col: 19},
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			exitCode: 1,
		},
	})

	runConstraintCases[matrixSubDefaultRootCLI](t, []matrixCase{
		{
			name:     "subcommand scalar/range/default",
			args:     []string{"sub", "--label", "ab", "--level", "low"},
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "subcommand scalar/len/default",
			args:     []string{"sub", "--size", "2", "--level", "low"},
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "subcommand scalar/enum/default",
			args:     []string{"sub", "--size", "2", "--label", "ab"},
			message:  `invalid value "mid" for flag --level`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},
	})

	runConstraintCases[matrixImplicitRootCLI](t, []matrixCase{
		{
			name:   "accept/implicit subcommand scalar range bound",
			args:   []string{"--size", "5"},
			accept: true,
		},
		{
			name:        "implicit subcommand scalar/range/cli separate",
			args:        []string{"--size", "6"},
			message:     "value 6 is out of range [2..5] for flag --size",
			usage:       true,
			commandPath: "app run",
			exitCode:    2,
		},
		{
			name:        "implicit subcommand scalar/range/cli attached",
			args:        []string{"--size=6"},
			message:     "value 6 is out of range [2..5] for flag --size",
			usage:       true,
			commandPath: "app run",
			exitCode:    2,
		},
		{
			name:        "implicit subcommand scalar/range/cli short",
			args:        []string{"-s", "6"},
			message:     "value 6 is out of range [2..5] for flag --size",
			usage:       true,
			commandPath: "app run",
			exitCode:    2,
		},
		{
			name:     "implicit subcommand scalar/range/json config",
			config:   `{"run": {"size": 6}}`,
			origin:   matrixOrigin{key: "run.size", col: 18},
			message:  "value 6 is out of range [2..5] for flag --size",
			exitCode: 1,
		},
		{
			name:        "implicit subcommand scalar/len/cli separate",
			args:        []string{"--label", "a"},
			message:     `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:       true,
			commandPath: "app run",
			exitCode:    2,
		},
		{
			name:        "implicit subcommand scalar/len/cli attached",
			args:        []string{"--label=a"},
			message:     `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:       true,
			commandPath: "app run",
			exitCode:    2,
		},
		{
			name:        "implicit subcommand scalar/len/cli short",
			args:        []string{"-l", "a"},
			message:     `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:       true,
			commandPath: "app run",
			exitCode:    2,
		},
		{
			name:     "implicit subcommand scalar/len/json config",
			config:   `{"run": {"label": "a"}}`,
			origin:   matrixOrigin{key: "run.label", col: 19},
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			exitCode: 1,
		},
		{
			name:        "implicit subcommand scalar/enum/cli separate",
			args:        []string{"--level", "mid"},
			message:     `invalid value "mid" for flag --level`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app run",
			exitCode:    2,
		},
		{
			name:        "implicit subcommand scalar/enum/cli attached",
			args:        []string{"--level=mid"},
			message:     `invalid value "mid" for flag --level`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app run",
			exitCode:    2,
		},
		{
			name:        "implicit subcommand scalar/enum/cli short",
			args:        []string{"-e", "mid"},
			message:     `invalid value "mid" for flag --level`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app run",
			exitCode:    2,
		},
		{
			name:     "implicit subcommand scalar/enum/json config",
			config:   `{"run": {"level": "mid"}}`,
			origin:   matrixOrigin{key: "run.level", col: 19},
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			exitCode: 1,
		},
	})

	runConstraintCases[matrixImplicitDefaultRootCLI](t, []matrixCase{
		{
			name:     "implicit subcommand scalar/range/default",
			args:     []string{"--label", "ab", "--level", "low"},
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "implicit subcommand scalar/len/default",
			args:     []string{"--size", "2", "--level", "low"},
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "implicit subcommand scalar/enum/default",
			args:     []string{"--size", "2", "--label", "ab"},
			message:  `invalid value "mid" for flag --level`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},
	})

	runConstraintBootstrapCases[matrixBootstrapScalarCLI, *matrixBootstrapScalarCLI](t, []matrixCase{
		{
			name:               "accept/bootstrap scalar bounds",
			args:               []string{"--size", "2", "--label", "abcd", "--level", "high"},
			expectBootstrapped: true,
			accept:             true,
		},
		{
			name:        "bootstrap scalar/range/cli separate",
			args:        []string{"--size", "6"},
			message:     "value 6 is out of range [2..5] for flag --size",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "bootstrap scalar/range/cli attached",
			args:        []string{"--size=6"},
			message:     "value 6 is out of range [2..5] for flag --size",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "bootstrap scalar/range/cli short",
			args:        []string{"-s", "6"},
			message:     "value 6 is out of range [2..5] for flag --size",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "bootstrap scalar/len/cli separate",
			args:        []string{"--label", "a"},
			message:     `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "bootstrap scalar/len/cli attached",
			args:        []string{"--label=a"},
			message:     `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "bootstrap scalar/len/cli short",
			args:        []string{"-l", "a"},
			message:     `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "bootstrap scalar/enum/cli separate",
			args:        []string{"--level", "mid"},
			message:     `invalid value "mid" for flag --level`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "bootstrap scalar/enum/cli attached",
			args:        []string{"--level=mid"},
			message:     `invalid value "mid" for flag --level`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
		{
			name:        "bootstrap scalar/enum/cli short",
			args:        []string{"-e", "mid"},
			message:     `invalid value "mid" for flag --level`,
			note:        matrixEnumNote,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		},
	})

	runConstraintBootstrapCases[matrixBootstrapDefaultRangeCLI, *matrixBootstrapDefaultRangeCLI](t, []matrixCase{
		{
			name:     "bootstrap scalar/range/default",
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     "default value",
			exitCode: 1,
		},
	})

	runConstraintBootstrapCases[matrixBootstrapDefaultLenCLI, *matrixBootstrapDefaultLenCLI](t, []matrixCase{
		{
			name:     "bootstrap scalar/len/default",
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     "default value",
			exitCode: 1,
		},
	})

	runConstraintBootstrapCases[matrixBootstrapDefaultEnumCLI, *matrixBootstrapDefaultEnumCLI](t, []matrixCase{
		{
			name:     "bootstrap scalar/enum/default",
			message:  `invalid value "mid" for flag --level`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},
	})
}

//nolint:paralleltest // subtests mutate process-wide state (t.Setenv)
func TestConstraintMatrix_Sequential(t *testing.T) {
	runConstraintCasesSequential[matrixFlagsCLI](t, []matrixCase{
		{
			name:     "slice flag element/range/env",
			environ:  map[string]string{"MATRIX_NUMS": "2,6"},
			message:  "value 6 is out of range [2..5] for flag --nums",
			from:     "environment variable MATRIX_NUMS",
			exitCode: 1,
		},
		{
			name:     "slice flag element/len/env",
			environ:  map[string]string{"MATRIX_WORDS": "ab,a"},
			message:  `value "a" length 1 is out of range [2..4] for flag --words`,
			from:     "environment variable MATRIX_WORDS",
			exitCode: 1,
		},
		{
			name:     "slice flag element/enum/env",
			environ:  map[string]string{"MATRIX_MODES": "low,mid"},
			message:  `invalid value "mid" for flag --modes`,
			from:     "environment variable MATRIX_MODES",
			note:     matrixEnumNote,
			exitCode: 1,
		},
		{
			name:     "slice flag items/items/env",
			environ:  map[string]string{"MATRIX_ZONES": "a"},
			message:  "item count 1 is out of range [2..3] for flag --zones",
			from:     "environment variable MATRIX_ZONES",
			exitCode: 1,
		},
		{
			name:     "map flag items/items/env",
			environ:  map[string]string{"MATRIX_LABELS": "a=1"},
			message:  "item count 1 is out of range [2..3] for flag --labels",
			exitCode: 1,
		},
	})

	runConstraintCasesSequential[matrixSubRootCLI](t, []matrixCase{
		{
			name:     "subcommand scalar/range/env",
			args:     []string{"sub"},
			environ:  map[string]string{"MATRIX_SUB_SIZE": "6"},
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     "environment variable MATRIX_SUB_SIZE",
			exitCode: 1,
		},
		{
			name:     "subcommand scalar/len/env",
			args:     []string{"sub"},
			environ:  map[string]string{"MATRIX_SUB_LABEL": "a"},
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     "environment variable MATRIX_SUB_LABEL",
			exitCode: 1,
		},
		{
			name:     "subcommand scalar/enum/env",
			args:     []string{"sub"},
			environ:  map[string]string{"MATRIX_SUB_LEVEL": "mid"},
			message:  `invalid value "mid" for flag --level`,
			from:     "environment variable MATRIX_SUB_LEVEL",
			note:     matrixEnumNote,
			exitCode: 1,
		},
	})

	runConstraintCasesSequential[matrixImplicitRootCLI](t, []matrixCase{
		{
			name:     "implicit subcommand scalar/range/env",
			environ:  map[string]string{"MATRIX_SUB_SIZE": "6"},
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     "environment variable MATRIX_SUB_SIZE",
			exitCode: 1,
		},
		{
			name:     "implicit subcommand scalar/len/env",
			environ:  map[string]string{"MATRIX_SUB_LABEL": "a"},
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     "environment variable MATRIX_SUB_LABEL",
			exitCode: 1,
		},
		{
			name:     "implicit subcommand scalar/enum/env",
			environ:  map[string]string{"MATRIX_SUB_LEVEL": "mid"},
			message:  `invalid value "mid" for flag --level`,
			from:     "environment variable MATRIX_SUB_LEVEL",
			note:     matrixEnumNote,
			exitCode: 1,
		},
	})

	runConstraintBootstrapCasesSequential[matrixBootstrapScalarCLI, *matrixBootstrapScalarCLI](t, []matrixCase{
		{
			name:     "bootstrap scalar/range/env",
			environ:  map[string]string{"MATRIX_BOOT_SIZE": "6"},
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     "environment variable MATRIX_BOOT_SIZE",
			exitCode: 1,
		},
		{
			name:     "bootstrap scalar/len/env",
			environ:  map[string]string{"MATRIX_BOOT_LABEL": "a"},
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     "environment variable MATRIX_BOOT_LABEL",
			exitCode: 1,
		},
		{
			name:     "bootstrap scalar/enum/env",
			environ:  map[string]string{"MATRIX_BOOT_LEVEL": "mid"},
			message:  `invalid value "mid" for flag --level`,
			from:     "environment variable MATRIX_BOOT_LEVEL",
			note:     matrixEnumNote,
			exitCode: 1,
		},
	})
}

type bootstrapTolerantFeatureSet struct {
	Preview bool `help:"Preview mode"`
}

type bootstrapTolerantCLI struct {
	noopRunner

	Features conga.Features[bootstrapTolerantFeatureSet]
	Size     conga.OptionalFlag[int]    `bootstrap:"true" help:"Batch size" name:"size" range:"2..5"`
	Name     conga.RequiredFlag[string] `bootstrap:"true" help:"Profile"    name:"name"`

	hookCalled bool
	sawSizeSet bool
	sawSize    int
	sawNameSet bool
	sawName    string
}

func (c *bootstrapTolerantCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.hookCalled = true
	c.sawSizeSet = c.Size.IsSet()
	c.sawSize = c.Size.Get()
	c.sawNameSet = c.Name.IsSet()
	c.sawName = c.Name.Get()

	return nil
}

func TestBootstrapFlag_TolerantRecovery(t *testing.T) {
	t.Parallel()

	wantHelp := "Usage:\n" +
		"  app --name=STRING [flags]\n\n" +
		"Flags:\n" +
		"      --size=INT          Batch size [2..5]\n" +
		"      --name=STRING       Profile\n" +
		"      --completion=SHELL  Generate shell completion script\n" +
		"      --help              Show help\n" +
		"      --version           Show version\n\n" +
		"Features:\n" +
		"  preview  Preview mode\n"

	wantZsh := "D\x1fnoprefix\x1f\n" +
		"L\x1f=(#b)(--name)([ ]## -- *)=0=34=2:=(#b)(--name)=0=34:=(#b)(--help)([ ]## -- *)=0==2:=(#b)(--help)=0=:=(#b)(--version)([ ]## -- *)=0==2:=(#b)(--version)=0=:=(#b)(--completion)([ ]## -- *)=0=34=2:=(#b)(--completion)=0=34:=(#b)(*)([ ]## -- *)=0==2\n" +
		"C\x1fflags\x1f--name\x1fProfile\x1f--name \x1f34\n" +
		"C\x1fflags\x1f--help\x1fShow help\x1f--help \x1f\n" +
		"C\x1fflags\x1f--version\x1fShow version\x1f--version \x1f\n" +
		"C\x1fflags\x1f--completion\x1fGenerate shell completion script\x1f--completion \x1f34"

	testCases := []struct {
		name       string
		args       []string
		wantOutput string
	}{
		{
			name:       "out-of-range flag before help",
			args:       []string{"--size", "6", "--help"},
			wantOutput: wantHelp,
		},
		{
			name:       "help before out-of-range flag",
			args:       []string{"--help", "--size", "6"},
			wantOutput: wantHelp,
		},
		{
			name:       "empty required flag before help",
			args:       []string{"--name", "", "--help"},
			wantOutput: wantHelp,
		},
		{
			name:       "out-of-range flag during zsh completion",
			args:       []string{"__complete", "zsh", "--size", "6", ""},
			wantOutput: wantZsh,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			exitCode := -1
			cli := new(bootstrapTolerantCLI)
			app := conga.New(cli).
				Name("app").
				EnableFeatures().
				EnableCompletion().
				Stdout(&buffer).
				ExitFunc(func(code int) { exitCode = code }).
				Args(testCase.args)

			err := app.RunContext(t.Context())
			app.Exit(err)

			assert.NoError(t, err)
			assert.Equal(t, 0, exitCode)
			assert.True(t, cli.hookCalled)
			assert.False(t, cli.sawSizeSet)
			assert.Equal(t, 0, cli.sawSize)
			assert.False(t, cli.sawNameSet)
			assert.Equal(t, "", cli.sawName)
			assert.Equal(t, testCase.wantOutput, buffer.String())
		})
	}
}
