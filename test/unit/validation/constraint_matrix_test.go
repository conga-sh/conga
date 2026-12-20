package validation_test

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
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

type matrixCase struct {
	name     string
	environ  map[string]string
	run      func(t *testing.T) (classificationRunResult, string)
	accept   bool
	message  string
	from     string
	note     string
	hint     string
	usage    bool
	exitCode int
}

func matrixFlagsRunner(args ...string) func(t *testing.T) (classificationRunResult, string) {
	return func(t *testing.T) (classificationRunResult, string) {
		t.Helper()

		app := conga.New[matrixFlagsCLI]().Args(args)

		return runClassification(t, app), ""
	}
}

func matrixFlagsJSONRunner(content, key string, col int) func(t *testing.T) (classificationRunResult, string) {
	return func(t *testing.T) (classificationRunResult, string) {
		t.Helper()

		configPath := writeConfigFile(t, content)
		app := conga.New[matrixFlagsCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args(nil)

		var origin string
		if col > 0 {
			origin = fmt.Sprintf(`config key %q in config file %q, line 1, column %d`, key, configPath, col)
		}

		return runClassification(t, app), origin
	}
}

type bootstrapObserver interface {
	isBootstrapped() bool
}

func (c *matrixBootstrapScalarCLI) isBootstrapped() bool       { return c.bootstrapped }
func (c *matrixBootstrapDefaultRangeCLI) isBootstrapped() bool { return c.bootstrapped }
func (c *matrixBootstrapDefaultLenCLI) isBootstrapped() bool   { return c.bootstrapped }
func (c *matrixBootstrapDefaultEnumCLI) isBootstrapped() bool  { return c.bootstrapped }

func matrixBootstrapRunner[T any, PT interface {
	*T
	bootstrapObserver
}](expectBootstrapped bool, args ...string) func(t *testing.T) (classificationRunResult, string) {
	return func(t *testing.T) (classificationRunResult, string) {
		t.Helper()

		var cli T

		ptr := PT(&cli)
		app := conga.New(ptr).Args(args)

		result := runClassification(t, app)
		assert.Equal(t, expectBootstrapped, ptr.isBootstrapped())

		return result, ""
	}
}

func matrixRunner[T any](args ...string) func(t *testing.T) (classificationRunResult, string) {
	return func(t *testing.T) (classificationRunResult, string) {
		t.Helper()

		app := conga.New[T]().Args(args)

		return runClassification(t, app), ""
	}
}

func matrixSubJSONRunner[T any](content, key string, col int, args ...string) func(t *testing.T) (classificationRunResult, string) {
	return func(t *testing.T) (classificationRunResult, string) {
		t.Helper()

		configPath := writeConfigFile(t, content)
		app := conga.New[T]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args(args)

		origin := fmt.Sprintf(`config key %q in config file %q, line 1, column %d`, key, configPath, col)

		return runClassification(t, app), origin
	}
}

// matrixCases covers constraint (range, len, items, enum) x shape (scalar flag,
// slice flag element, slice flag items, map flag items, required arg, optional
// arg, slice arg element, slice arg items, map arg items) x source (CLI
// separate, CLI attached, CLI short, env, JSON config, default), plus
// subcommand, implicit subcommand, and bootstrap-tagged scalar flags.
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
func matrixCases() []matrixCase {
	return []matrixCase{
		// Accepting boundary rows: both endpoints of every constraint.
		{
			name:   "accept/range min bound",
			run:    matrixFlagsRunner("--size", "2"),
			accept: true,
		},
		{
			name:   "accept/range max bound",
			run:    matrixFlagsRunner("--size", "5"),
			accept: true,
		},
		{
			name:   "accept/len min bound",
			run:    matrixFlagsRunner("--label", "ab"),
			accept: true,
		},
		{
			name:   "accept/len max bound",
			run:    matrixFlagsRunner("--label", "abcd"),
			accept: true,
		},
		{
			name:   "accept/items slice min bound",
			run:    matrixFlagsRunner("--zones", "a,b"),
			accept: true,
		},
		{
			name:   "accept/items slice max bound",
			run:    matrixFlagsRunner("--zones", "a,b,c"),
			accept: true,
		},
		{
			name:   "accept/items map min bound",
			run:    matrixFlagsRunner("--labels", "a=1,b=2"),
			accept: true,
		},
		{
			name:   "accept/items map max bound",
			run:    matrixFlagsRunner("--labels", "a=1,b=2,c=3"),
			accept: true,
		},
		{
			name:   "accept/enum first value",
			run:    matrixFlagsRunner("--level", "low"),
			accept: true,
		},
		{
			name:   "accept/enum second value",
			run:    matrixFlagsRunner("--level", "high"),
			accept: true,
		},

		// Scalar flag: range (CLI separate, env, JSON config, default in error_sources_test.go).
		{
			name:     "scalar flag/range/cli attached",
			run:      matrixFlagsRunner("--size=6"),
			message:  "value 6 is out of range [2..5] for flag --size",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "scalar flag/range/cli short",
			run:      matrixFlagsRunner("-s", "6"),
			message:  "value 6 is out of range [2..5] for flag --size",
			usage:    true,
			exitCode: 2,
		},

		// Scalar flag: len (CLI separate, env in error_sources_test.go).
		{
			name:     "scalar flag/len/cli attached",
			run:      matrixFlagsRunner("--label=a"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "scalar flag/len/cli short",
			run:      matrixFlagsRunner("-l", "a"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "scalar flag/len/json config",
			run:      matrixFlagsJSONRunner(`{"label": "a"}`, "label", 11),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			exitCode: 1,
		},
		{
			name:     "scalar flag/len/default",
			run:      matrixRunner[matrixDefaultFlagsCLI]("--level", "low", "--nums", "2,3", "--words", "ab,cd", "--modes", "low,high", "--zones", "a,b"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     "default value",
			exitCode: 1,
		},

		// Scalar flag: enum (CLI separate, env, JSON config in error_sources_test.go).
		{
			name:     "scalar flag/enum/cli attached",
			run:      matrixFlagsRunner("--level=mid"),
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "scalar flag/enum/cli short",
			run:      matrixFlagsRunner("-e", "mid"),
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "scalar flag/enum/default",
			run:      matrixRunner[matrixDefaultFlagsCLI]("--label", "ab", "--nums", "2,3", "--words", "ab,cd", "--modes", "low,high", "--zones", "a,b"),
			message:  `invalid value "mid" for flag --level`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},

		// Slice flag element: range.
		{
			name:     "slice flag element/range/cli separate",
			run:      matrixFlagsRunner("--nums", "2,6"),
			message:  "value 6 is out of range [2..5] for flag --nums",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice flag element/range/cli attached",
			run:      matrixFlagsRunner("--nums=2,6"),
			message:  "value 6 is out of range [2..5] for flag --nums",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice flag element/range/cli short",
			run:      matrixFlagsRunner("-n", "2,6"),
			message:  "value 6 is out of range [2..5] for flag --nums",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice flag element/range/env",
			environ:  map[string]string{"MATRIX_NUMS": "2,6"},
			run:      matrixFlagsRunner(),
			message:  "value 6 is out of range [2..5] for flag --nums",
			from:     "environment variable MATRIX_NUMS",
			exitCode: 1,
		},
		{
			name:     "slice flag element/range/json config",
			run:      matrixFlagsJSONRunner(`{"nums": [2, 6]}`, "nums", 10),
			message:  "value 6 is out of range [2..5] for flag --nums",
			exitCode: 1,
		},
		{
			name:     "slice flag element/range/default",
			run:      matrixRunner[matrixDefaultFlagsCLI]("--label", "ab", "--level", "low", "--words", "ab,cd", "--modes", "low,high", "--zones", "a,b"),
			message:  "value 6 is out of range [2..5] for flag --nums",
			from:     "default value",
			exitCode: 1,
		},

		// Slice flag element: len.
		{
			name:     "slice flag element/len/cli separate",
			run:      matrixFlagsRunner("--words", "ab,a"),
			message:  `value "a" length 1 is out of range [2..4] for flag --words`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice flag element/len/cli attached",
			run:      matrixFlagsRunner("--words=ab,a"),
			message:  `value "a" length 1 is out of range [2..4] for flag --words`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice flag element/len/cli short",
			run:      matrixFlagsRunner("-w", "ab,a"),
			message:  `value "a" length 1 is out of range [2..4] for flag --words`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice flag element/len/env",
			environ:  map[string]string{"MATRIX_WORDS": "ab,a"},
			run:      matrixFlagsRunner(),
			message:  `value "a" length 1 is out of range [2..4] for flag --words`,
			from:     "environment variable MATRIX_WORDS",
			exitCode: 1,
		},
		{
			name:     "slice flag element/len/json config",
			run:      matrixFlagsJSONRunner(`{"words": ["ab", "a"]}`, "words", 11),
			message:  `value "a" length 1 is out of range [2..4] for flag --words`,
			exitCode: 1,
		},
		{
			name:     "slice flag element/len/default",
			run:      matrixRunner[matrixDefaultFlagsCLI]("--label", "ab", "--level", "low", "--nums", "2,3", "--modes", "low,high", "--zones", "a,b"),
			message:  `value "a" length 1 is out of range [2..4] for flag --words`,
			from:     "default value",
			exitCode: 1,
		},

		// Slice flag element: enum.
		{
			name:     "slice flag element/enum/cli separate",
			run:      matrixFlagsRunner("--modes", "low,mid"),
			message:  `invalid value "mid" for flag --modes`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice flag element/enum/cli attached",
			run:      matrixFlagsRunner("--modes=low,mid"),
			message:  `invalid value "mid" for flag --modes`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice flag element/enum/cli short",
			run:      matrixFlagsRunner("-o", "low,mid"),
			message:  `invalid value "mid" for flag --modes`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice flag element/enum/env",
			environ:  map[string]string{"MATRIX_MODES": "low,mid"},
			run:      matrixFlagsRunner(),
			message:  `invalid value "mid" for flag --modes`,
			from:     "environment variable MATRIX_MODES",
			note:     matrixEnumNote,
			exitCode: 1,
		},
		{
			name:     "slice flag element/enum/json config",
			run:      matrixFlagsJSONRunner(`{"modes": ["low", "mid"]}`, "modes", 11),
			message:  `invalid value "mid" for flag --modes`,
			note:     matrixEnumNote,
			exitCode: 1,
		},
		{
			name:     "slice flag element/enum/default",
			run:      matrixRunner[matrixDefaultFlagsCLI]("--label", "ab", "--level", "low", "--nums", "2,3", "--words", "ab,cd", "--zones", "a,b"),
			message:  `invalid value "mid" for flag --modes`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},

		// Slice flag items (CLI separate, JSON config in error_sources_test.go).
		{
			name:     "slice flag items/items/cli attached",
			run:      matrixFlagsRunner("--zones=a"),
			message:  "item count 1 is out of range [2..3] for flag --zones",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice flag items/items/cli short",
			run:      matrixFlagsRunner("-z", "a"),
			message:  "item count 1 is out of range [2..3] for flag --zones",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice flag items/items/env",
			environ:  map[string]string{"MATRIX_ZONES": "a"},
			run:      matrixFlagsRunner(),
			message:  "item count 1 is out of range [2..3] for flag --zones",
			from:     "environment variable MATRIX_ZONES",
			exitCode: 1,
		},
		{
			name:     "slice flag items/items/default",
			run:      matrixRunner[matrixDefaultFlagsCLI]("--label", "ab", "--level", "low", "--nums", "2,3", "--words", "ab,cd", "--modes", "low,high"),
			message:  "item count 1 is out of range [2..3] for flag --zones",
			from:     "default value",
			exitCode: 1,
		},

		// Map flag items (default in error_sources_test.go; env and JSON config
		// intentionally report empty Origins() because a map merges keys across
		// tiers).
		{
			name:     "map flag items/items/cli separate",
			run:      matrixFlagsRunner("--labels", "a=1"),
			message:  "item count 1 is out of range [2..3] for flag --labels",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "map flag items/items/cli attached",
			run:      matrixFlagsRunner("--labels=a=1"),
			message:  "item count 1 is out of range [2..3] for flag --labels",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "map flag items/items/cli short",
			run:      matrixFlagsRunner("-m", "a=1"),
			message:  "item count 1 is out of range [2..3] for flag --labels",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "map flag items/items/env",
			environ:  map[string]string{"MATRIX_LABELS": "a=1"},
			run:      matrixFlagsRunner(),
			message:  "item count 1 is out of range [2..3] for flag --labels",
			exitCode: 1,
		},
		{
			name:     "map flag items/items/json config",
			run:      matrixFlagsJSONRunner(`{"labels": {"a": "1"}}`, "labels", 0),
			message:  "item count 1 is out of range [2..3] for flag --labels",
			exitCode: 1,
		},

		// Required arg: range (CLI separate in error_sources_test.go), len, enum.
		{
			name:   "accept/required arg range bounds",
			run:    matrixRunner[matrixReqRangeArgCLI]("2"),
			accept: true,
		},
		{
			name:   "accept/required arg range max bound",
			run:    matrixRunner[matrixReqRangeArgCLI]("5"),
			accept: true,
		},
		{
			name:     "required arg/range/default",
			run:      matrixRunner[matrixReqRangeArgDefaultCLI](),
			message:  "value 6 is out of range [2..5] for argument <val>",
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "required arg/len/cli separate",
			run:      matrixRunner[matrixReqLenArgCLI]("a"),
			message:  `value "a" length 1 is out of range [2..4] for argument <val>`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "required arg/len/default",
			run:      matrixRunner[matrixReqLenArgDefaultCLI](),
			message:  `value "a" length 1 is out of range [2..4] for argument <val>`,
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "required arg/enum/cli separate",
			run:      matrixRunner[matrixReqEnumArgCLI]("mid"),
			message:  `invalid value "mid" for argument <val>`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "required arg/enum/default",
			run:      matrixRunner[matrixReqEnumArgDefaultCLI](),
			message:  `invalid value "mid" for argument <val>`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},

		// Optional arg: range, len, enum.
		{
			name:     "optional arg/range/cli separate",
			run:      matrixRunner[matrixOptRangeArgCLI]("6"),
			message:  "value 6 is out of range [2..5] for argument [val]",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "optional arg/range/default",
			run:      matrixRunner[matrixOptRangeArgDefaultCLI](),
			message:  "value 6 is out of range [2..5] for argument [val]",
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "optional arg/len/cli separate",
			run:      matrixRunner[matrixOptLenArgCLI]("a"),
			message:  `value "a" length 1 is out of range [2..4] for argument [val]`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "optional arg/len/default",
			run:      matrixRunner[matrixOptLenArgDefaultCLI](),
			message:  `value "a" length 1 is out of range [2..4] for argument [val]`,
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "optional arg/enum/cli separate",
			run:      matrixRunner[matrixOptEnumArgCLI]("mid"),
			message:  `invalid value "mid" for argument [val]`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "optional arg/enum/default",
			run:      matrixRunner[matrixOptEnumArgDefaultCLI](),
			message:  `invalid value "mid" for argument [val]`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},

		// Slice arg element: range, len, enum.
		{
			name:     "slice arg element/range/cli separate",
			run:      matrixRunner[matrixSliceRangeArgCLI]("2", "6"),
			message:  "value 6 is out of range [2..5] for argument [vals...]",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice arg element/range/default",
			run:      matrixRunner[matrixSliceRangeArgDefaultCLI](),
			message:  "value 6 is out of range [2..5] for argument [vals...]",
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "slice arg element/len/cli separate",
			run:      matrixRunner[matrixSliceLenArgCLI]("ab", "a"),
			message:  `value "a" length 1 is out of range [2..4] for argument [vals...]`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice arg element/len/default",
			run:      matrixRunner[matrixSliceLenArgDefaultCLI](),
			message:  `value "a" length 1 is out of range [2..4] for argument [vals...]`,
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "slice arg element/enum/cli separate",
			run:      matrixRunner[matrixSliceEnumArgCLI]("low", "mid"),
			message:  `invalid value "mid" for argument [vals...]`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice arg element/enum/default",
			run:      matrixRunner[matrixSliceEnumArgDefaultCLI](),
			message:  `invalid value "mid" for argument [vals...]`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},

		// Slice arg items.
		{
			name:   "accept/slice arg items bounds",
			run:    matrixRunner[matrixSliceItemsArgCLI]("a", "b"),
			accept: true,
		},
		{
			name:   "accept/slice arg items max bound",
			run:    matrixRunner[matrixSliceItemsArgCLI]("a", "b", "c"),
			accept: true,
		},
		{
			name:     "slice arg items/items/cli separate",
			run:      matrixRunner[matrixSliceItemsArgCLI]("a"),
			message:  "item count 1 is out of range [2..3] for argument [vals...]",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "slice arg items/items/default",
			run:      matrixRunner[matrixSliceItemsArgDefaultCLI](),
			message:  "item count 1 is out of range [2..3] for argument [vals...]",
			from:     "default value",
			exitCode: 1,
		},

		// Map arg items.
		{
			name:   "accept/map arg items min bound",
			run:    matrixRunner[matrixMapItemsArgCLI]("a=1", "b=2"),
			accept: true,
		},
		{
			name:   "accept/map arg items max bound",
			run:    matrixRunner[matrixMapItemsArgCLI]("a=1", "b=2", "c=3"),
			accept: true,
		},
		{
			name:     "map arg items/items/cli separate",
			run:      matrixRunner[matrixMapItemsArgCLI]("a=1"),
			message:  "item count 1 is out of range [2..3] for argument [labels...]",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "map arg items/items/default",
			run:      matrixRunner[matrixMapItemsArgDefaultCLI](),
			message:  "item count 1 is out of range [2..3] for argument [labels...]",
			from:     "default value",
			exitCode: 1,
		},

		// Subcommand scalar flag: range, len, enum across all 7 sources.
		{
			name:   "accept/subcommand scalar range bounds",
			run:    matrixRunner[matrixSubRootCLI]("sub", "--size", "2"),
			accept: true,
		},
		{
			name:     "subcommand scalar/range/cli separate",
			run:      matrixRunner[matrixSubRootCLI]("sub", "--size", "6"),
			message:  "value 6 is out of range [2..5] for flag --size",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "subcommand scalar/range/cli attached",
			run:      matrixRunner[matrixSubRootCLI]("sub", "--size=6"),
			message:  "value 6 is out of range [2..5] for flag --size",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "subcommand scalar/range/cli short",
			run:      matrixRunner[matrixSubRootCLI]("sub", "-s", "6"),
			message:  "value 6 is out of range [2..5] for flag --size",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "subcommand scalar/range/env",
			environ:  map[string]string{"MATRIX_SUB_SIZE": "6"},
			run:      matrixRunner[matrixSubRootCLI]("sub"),
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     "environment variable MATRIX_SUB_SIZE",
			exitCode: 1,
		},
		{
			name:     "subcommand scalar/range/json config",
			run:      matrixSubJSONRunner[matrixSubRootCLI](`{"sub": {"size": 6}}`, "sub.size", 18, "sub"),
			message:  "value 6 is out of range [2..5] for flag --size",
			exitCode: 1,
		},
		{
			name:     "subcommand scalar/range/default",
			run:      matrixRunner[matrixSubDefaultRootCLI]("sub", "--label", "ab", "--level", "low"),
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "subcommand scalar/len/cli separate",
			run:      matrixRunner[matrixSubRootCLI]("sub", "--label", "a"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "subcommand scalar/len/cli attached",
			run:      matrixRunner[matrixSubRootCLI]("sub", "--label=a"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "subcommand scalar/len/cli short",
			run:      matrixRunner[matrixSubRootCLI]("sub", "-l", "a"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "subcommand scalar/len/env",
			environ:  map[string]string{"MATRIX_SUB_LABEL": "a"},
			run:      matrixRunner[matrixSubRootCLI]("sub"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     "environment variable MATRIX_SUB_LABEL",
			exitCode: 1,
		},
		{
			name:     "subcommand scalar/len/json config",
			run:      matrixSubJSONRunner[matrixSubRootCLI](`{"sub": {"label": "a"}}`, "sub.label", 19, "sub"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			exitCode: 1,
		},
		{
			name:     "subcommand scalar/len/default",
			run:      matrixRunner[matrixSubDefaultRootCLI]("sub", "--size", "2", "--level", "low"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "subcommand scalar/enum/cli separate",
			run:      matrixRunner[matrixSubRootCLI]("sub", "--level", "mid"),
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "subcommand scalar/enum/cli attached",
			run:      matrixRunner[matrixSubRootCLI]("sub", "--level=mid"),
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "subcommand scalar/enum/cli short",
			run:      matrixRunner[matrixSubRootCLI]("sub", "-e", "mid"),
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "subcommand scalar/enum/env",
			environ:  map[string]string{"MATRIX_SUB_LEVEL": "mid"},
			run:      matrixRunner[matrixSubRootCLI]("sub"),
			message:  `invalid value "mid" for flag --level`,
			from:     "environment variable MATRIX_SUB_LEVEL",
			note:     matrixEnumNote,
			exitCode: 1,
		},
		{
			name:     "subcommand scalar/enum/json config",
			run:      matrixSubJSONRunner[matrixSubRootCLI](`{"sub": {"level": "mid"}}`, "sub.level", 19, "sub"),
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			exitCode: 1,
		},
		{
			name:     "subcommand scalar/enum/default",
			run:      matrixRunner[matrixSubDefaultRootCLI]("sub", "--size", "2", "--label", "ab"),
			message:  `invalid value "mid" for flag --level`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},

		// Implicit subcommand scalar flag: range, len, enum across all 7 sources.
		{
			name:   "accept/implicit subcommand scalar range bound",
			run:    matrixRunner[matrixImplicitRootCLI]("--size", "5"),
			accept: true,
		},
		{
			name:     "implicit subcommand scalar/range/cli separate",
			run:      matrixRunner[matrixImplicitRootCLI]("--size", "6"),
			message:  "value 6 is out of range [2..5] for flag --size",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "implicit subcommand scalar/range/cli attached",
			run:      matrixRunner[matrixImplicitRootCLI]("--size=6"),
			message:  "value 6 is out of range [2..5] for flag --size",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "implicit subcommand scalar/range/cli short",
			run:      matrixRunner[matrixImplicitRootCLI]("-s", "6"),
			message:  "value 6 is out of range [2..5] for flag --size",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "implicit subcommand scalar/range/env",
			environ:  map[string]string{"MATRIX_SUB_SIZE": "6"},
			run:      matrixRunner[matrixImplicitRootCLI](),
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     "environment variable MATRIX_SUB_SIZE",
			exitCode: 1,
		},
		{
			name:     "implicit subcommand scalar/range/json config",
			run:      matrixSubJSONRunner[matrixImplicitRootCLI](`{"run": {"size": 6}}`, "run.size", 18),
			message:  "value 6 is out of range [2..5] for flag --size",
			exitCode: 1,
		},
		{
			name:     "implicit subcommand scalar/range/default",
			run:      matrixRunner[matrixImplicitDefaultRootCLI]("--label", "ab", "--level", "low"),
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "implicit subcommand scalar/len/cli separate",
			run:      matrixRunner[matrixImplicitRootCLI]("--label", "a"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "implicit subcommand scalar/len/cli attached",
			run:      matrixRunner[matrixImplicitRootCLI]("--label=a"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "implicit subcommand scalar/len/cli short",
			run:      matrixRunner[matrixImplicitRootCLI]("-l", "a"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "implicit subcommand scalar/len/env",
			environ:  map[string]string{"MATRIX_SUB_LABEL": "a"},
			run:      matrixRunner[matrixImplicitRootCLI](),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     "environment variable MATRIX_SUB_LABEL",
			exitCode: 1,
		},
		{
			name:     "implicit subcommand scalar/len/json config",
			run:      matrixSubJSONRunner[matrixImplicitRootCLI](`{"run": {"label": "a"}}`, "run.label", 19),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			exitCode: 1,
		},
		{
			name:     "implicit subcommand scalar/len/default",
			run:      matrixRunner[matrixImplicitDefaultRootCLI]("--size", "2", "--level", "low"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "implicit subcommand scalar/enum/cli separate",
			run:      matrixRunner[matrixImplicitRootCLI]("--level", "mid"),
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "implicit subcommand scalar/enum/cli attached",
			run:      matrixRunner[matrixImplicitRootCLI]("--level=mid"),
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "implicit subcommand scalar/enum/cli short",
			run:      matrixRunner[matrixImplicitRootCLI]("-e", "mid"),
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "implicit subcommand scalar/enum/env",
			environ:  map[string]string{"MATRIX_SUB_LEVEL": "mid"},
			run:      matrixRunner[matrixImplicitRootCLI](),
			message:  `invalid value "mid" for flag --level`,
			from:     "environment variable MATRIX_SUB_LEVEL",
			note:     matrixEnumNote,
			exitCode: 1,
		},
		{
			name:     "implicit subcommand scalar/enum/json config",
			run:      matrixSubJSONRunner[matrixImplicitRootCLI](`{"run": {"level": "mid"}}`, "run.level", 19),
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			exitCode: 1,
		},
		{
			name:     "implicit subcommand scalar/enum/default",
			run:      matrixRunner[matrixImplicitDefaultRootCLI]("--size", "2", "--label", "ab"),
			message:  `invalid value "mid" for flag --level`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},

		// Bootstrap-tagged scalar flag: range, len, enum across the 5 possible
		// sources (CLI separate, CLI attached, CLI short, env, default).
		{
			name:   "accept/bootstrap scalar bounds",
			run:    matrixBootstrapRunner[matrixBootstrapScalarCLI](true, "--size", "2", "--label", "abcd", "--level", "high"),
			accept: true,
		},
		{
			name:     "bootstrap scalar/range/cli separate",
			run:      matrixBootstrapRunner[matrixBootstrapScalarCLI](false, "--size", "6"),
			message:  "value 6 is out of range [2..5] for flag --size",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "bootstrap scalar/range/cli attached",
			run:      matrixBootstrapRunner[matrixBootstrapScalarCLI](false, "--size=6"),
			message:  "value 6 is out of range [2..5] for flag --size",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "bootstrap scalar/range/cli short",
			run:      matrixBootstrapRunner[matrixBootstrapScalarCLI](false, "-s", "6"),
			message:  "value 6 is out of range [2..5] for flag --size",
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "bootstrap scalar/range/env",
			environ:  map[string]string{"MATRIX_BOOT_SIZE": "6"},
			run:      matrixBootstrapRunner[matrixBootstrapScalarCLI](false),
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     "environment variable MATRIX_BOOT_SIZE",
			exitCode: 1,
		},
		{
			name:     "bootstrap scalar/range/default",
			run:      matrixBootstrapRunner[matrixBootstrapDefaultRangeCLI](false),
			message:  "value 6 is out of range [2..5] for flag --size",
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "bootstrap scalar/len/cli separate",
			run:      matrixBootstrapRunner[matrixBootstrapScalarCLI](false, "--label", "a"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "bootstrap scalar/len/cli attached",
			run:      matrixBootstrapRunner[matrixBootstrapScalarCLI](false, "--label=a"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "bootstrap scalar/len/cli short",
			run:      matrixBootstrapRunner[matrixBootstrapScalarCLI](false, "-l", "a"),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "bootstrap scalar/len/env",
			environ:  map[string]string{"MATRIX_BOOT_LABEL": "a"},
			run:      matrixBootstrapRunner[matrixBootstrapScalarCLI](false),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     "environment variable MATRIX_BOOT_LABEL",
			exitCode: 1,
		},
		{
			name:     "bootstrap scalar/len/default",
			run:      matrixBootstrapRunner[matrixBootstrapDefaultLenCLI](false),
			message:  `value "a" length 1 is out of range [2..4] for flag --label`,
			from:     "default value",
			exitCode: 1,
		},
		{
			name:     "bootstrap scalar/enum/cli separate",
			run:      matrixBootstrapRunner[matrixBootstrapScalarCLI](false, "--level", "mid"),
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "bootstrap scalar/enum/cli attached",
			run:      matrixBootstrapRunner[matrixBootstrapScalarCLI](false, "--level=mid"),
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "bootstrap scalar/enum/cli short",
			run:      matrixBootstrapRunner[matrixBootstrapScalarCLI](false, "-e", "mid"),
			message:  `invalid value "mid" for flag --level`,
			note:     matrixEnumNote,
			usage:    true,
			exitCode: 2,
		},
		{
			name:     "bootstrap scalar/enum/env",
			environ:  map[string]string{"MATRIX_BOOT_LEVEL": "mid"},
			run:      matrixBootstrapRunner[matrixBootstrapScalarCLI](false),
			message:  `invalid value "mid" for flag --level`,
			from:     "environment variable MATRIX_BOOT_LEVEL",
			note:     matrixEnumNote,
			exitCode: 1,
		},
		{
			name:     "bootstrap scalar/enum/default",
			run:      matrixBootstrapRunner[matrixBootstrapDefaultEnumCLI](false),
			message:  `invalid value "mid" for flag --level`,
			from:     "default value",
			note:     matrixEnumNote,
			exitCode: 1,
		},
	}
}

func assertMatrixCase(t *testing.T, testCase matrixCase) {
	t.Helper()

	result, dynamicOrigin := testCase.run(t)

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

	want := matrixRejection{
		message:  testCase.message,
		from:     wantFrom,
		note:     testCase.note,
		hint:     testCase.hint,
		usage:    testCase.usage,
		exitCode: testCase.exitCode,
	}

	assertMatrixRejection(t, result, want)
}

// matrixRejection is what a rejected row must show: line 1, the origin, note
// and hint lines, whether the error is a usage error, and the exit code.
type matrixRejection struct {
	message  string
	from     string
	note     string
	hint     string
	usage    bool
	exitCode int
}

func assertMatrixRejection(t *testing.T, result classificationRunResult, want matrixRejection) {
	t.Helper()

	assert.Error(t, result.err)
	assert.Equal(t, want.message, result.err.Error())

	if want.usage {
		assertx.ErrorAs[*conga.UsageError](t, result.err)
	} else {
		assertx.NotErrorAs[*conga.UsageError](t, result.err)
	}

	if want.from != "" {
		assert.Equal(t, []string{want.from}, errlines.Origins(result.err))
	} else {
		assert.Zero(t, errlines.Origins(result.err))
	}

	assert.Equal(t, want.note, errlines.Note(result.err))
	assert.Equal(t, want.hint, errlines.Hint(result.err))
	assert.Equal(t, want.exitCode, result.exitCode)
	assert.False(t, result.usageShown)

	expectedOutput := "app: error: " + want.message + "\n"
	if want.from != "" {
		expectedOutput += "  from: " + want.from + "\n"
	}

	if want.note != "" {
		expectedOutput += "  note: " + want.note + "\n"
	}

	if want.hint != "" {
		expectedOutput += "  hint: " + want.hint + "\n"
	}

	assert.Equal(t, expectedOutput, result.output)
	assert.NotContains(t, result.output, "\nUsage:\n")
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

		assertMatrixRejection(t, result, matrixRejection{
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

		assertMatrixRejection(t, result, matrixRejection{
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

		assertMatrixRejection(t, result, matrixRejection{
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

		assertMatrixRejection(t, result, matrixRejection{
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

		assertMatrixRejection(t, result, matrixRejection{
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

		assertMatrixRejection(t, result, matrixRejection{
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

		assertMatrixRejection(t, result, matrixRejection{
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
		assertMatrixRejection(t, result, matrixRejection{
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

		assertMatrixRejection(t, result, matrixRejection{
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

		assertMatrixRejection(t, result, matrixRejection{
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

		assertMatrixRejection(t, result, matrixRejection{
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

		assertMatrixRejection(t, result, matrixRejection{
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

		assertMatrixRejection(t, result, matrixRejection{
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

		assertMatrixRejection(t, result, matrixRejection{
			message:  `invalid value "mid" for flag --level`,
			from:     `config key "run.level" set by profile dev`,
			note:     matrixEnumNote,
			exitCode: 1,
		})
	})
}

func TestConstraintMatrix(t *testing.T) {
	t.Parallel()

	for _, testCase := range matrixCases() {
		if len(testCase.environ) > 0 {
			continue
		}

		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertMatrixCase(t, testCase)
		})
	}
}

func TestConstraintMatrix_Sequential(t *testing.T) {
	for _, testCase := range matrixCases() {
		if len(testCase.environ) == 0 {
			continue
		}

		t.Run(testCase.name, func(t *testing.T) {
			for key, value := range testCase.environ {
				t.Setenv(key, value)
			}

			assertMatrixCase(t, testCase)
		})
	}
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
