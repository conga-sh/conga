package validation_test

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

type integerSyntaxCLI struct {
	noopRunner

	Mode   conga.OptionalFlag[uint32] `help:"File mode"`
	Offset conga.OptionalFlag[int]    `help:"Offset"`
	Count  conga.OptionalArg[int8]    `help:"Count"`
}

type integerSyntaxEnvCLI struct {
	noopRunner

	Mode conga.OptionalFlag[uint32] `env:"CONGA_TEST_INTEGER_SYNTAX_MODE" help:"File mode"`
}

type integerSyntaxConfigCLI struct {
	noopRunner

	Mode conga.OptionalFlag[uint32] `help:"File mode"`
}

type octet uint8

type integerSyntaxEnumCLI struct {
	noopRunner

	Pick  conga.OptionalFlag[int]     `enum:"0x10,20" help:"Pick"`
	Sizes conga.OptionalFlag[[]octet] `enum:"0b1,0o2" help:"Sizes"`
	Slot  conga.OptionalArg[uint16]   `enum:"0X1F,0"  help:"Slot"`
}

type integerSyntaxRangeCLI struct {
	noopRunner

	Width conga.OptionalFlag[int]    `help:"Width" range:"0x10..0x20"`
	Size  conga.OptionalFlag[uint64] `help:"Size"  range:"0b1..0o10"`
}

// integerSyntaxLevel is an integer type with a registered parser that reads
// level names, so its enum values are level names too.
type integerSyntaxLevel int

func (l integerSyntaxLevel) String() string {
	if l == 1 {
		return "high"
	}

	return "low"
}

type integerSyntaxRegisteredCLI struct {
	noopRunner

	Level conga.OptionalFlag[integerSyntaxLevel] `enum:"low,high" help:"Level"`
}

type integerSyntaxCounterEnvCLI struct {
	noopRunner

	Verbose conga.Counter `env:"CONGA_TEST_INTEGER_SYNTAX_VERBOSE" help:"Verbosity" short:"v"`
}

type integerSyntaxLevels struct {
	Depth int `enum:"0x2,3" help:"Depth level"`
}

type integerSyntaxFeatureCLI struct {
	noopRunner

	Features conga.Features[integerSyntaxLevels] `flag:"feature"`
}

func TestIntegerSyntax_FlagValues(t *testing.T) {
	t.Parallel()

	accepted := []struct {
		args     []string
		expected uint32
	}{
		{args: []string{"--mode", "0x1ed"}, expected: 493},
		{args: []string{"--mode", "0X1ED"}, expected: 493},
		{args: []string{"--mode", "0o755"}, expected: 493},
		{args: []string{"--mode", "0O755"}, expected: 493},
		{args: []string{"--mode", "0b111101101"}, expected: 493},
		{args: []string{"--mode", "755"}, expected: 755},
		{args: []string{"--mode", "0"}, expected: 0},
	}

	for _, testCase := range accepted {
		t.Run(testCase.args[1], func(t *testing.T) {
			t.Parallel()

			cli := new(integerSyntaxCLI)
			app := conga.New(cli).Args(testCase.args)

			err := app.RunContext(t.Context())

			assert.NoError(t, err)
			assert.Equal(t, testCase.expected, cli.Mode.Get())
		})
	}
}

func TestIntegerSyntax_NegativePrefixedFlagValue(t *testing.T) {
	t.Parallel()

	cli := new(integerSyntaxCLI)
	app := conga.New(cli).Args([]string{"--offset", "-0x10"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, -16, cli.Offset.Get())
}

func TestIntegerSyntax_FlagLeadingZero(t *testing.T) {
	t.Parallel()

	result := runClassification(t, conga.New[integerSyntaxCLI]().Args([]string{"--mode", "0755"}))

	assert.Error(t, result.err)
	assert.Equal(t, `invalid unsigned integer value "0755" for flag --mode`, result.err.Error())
	assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(result.err))
	assert.Equal(t, ``, errlines.Hint(result.err))
	assertx.ErrorAs[*conga.UsageError](t, result.err)
	assert.Equal(t, 2, result.exitCode)
}

func TestIntegerSyntax_NegativeFlagLeadingZero(t *testing.T) {
	t.Parallel()

	app := conga.New[integerSyntaxCLI]().Args([]string{"--offset", "-0755"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `invalid integer value "-0755" for flag --offset`, err.Error())
	assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(err))
	assert.Equal(t, ``, errlines.Hint(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestIntegerSyntax_LeadingZeroWithNonOctalDigits(t *testing.T) {
	t.Parallel()

	app := conga.New[integerSyntaxCLI]().Args([]string{"--offset", "0089"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `invalid integer value "0089" for flag --offset`, err.Error())
	assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(err))
	assert.Equal(t, ``, errlines.Hint(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestIntegerSyntax_UnderscoreRejected(t *testing.T) {
	t.Parallel()

	app := conga.New[integerSyntaxCLI]().Args([]string{"--offset", "1_000"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `invalid integer value "1_000" for flag --offset`, err.Error())
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestIntegerSyntax_NegativeUnderscoreRejected(t *testing.T) {
	t.Parallel()

	app := conga.New[integerSyntaxCLI]().Args([]string{"--offset", "-1_000"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `invalid integer value "-1_000" for flag --offset`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))

	usage := assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, usage.ExitCode())
}

func TestIntegerSyntax_PrefixWithoutDigits(t *testing.T) {
	t.Parallel()

	app := conga.New[integerSyntaxCLI]().Args([]string{"--offset", "0x"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `invalid integer value "0x" for flag --offset`, err.Error())
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestIntegerSyntax_PositionalPrefixed(t *testing.T) {
	t.Parallel()

	cli := new(integerSyntaxCLI)
	app := conga.New(cli).Args([]string{"0b11"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, int8(3), cli.Count.Get())
}

func TestIntegerSyntax_PositionalLeadingZero(t *testing.T) {
	t.Parallel()

	app := conga.New[integerSyntaxCLI]().Args([]string{"07"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `invalid integer value "07" for argument <count>`, err.Error())
	assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(err))
	assert.Equal(t, ``, errlines.Hint(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestIntegerSyntax_PositionalPrefixedOutOfRange(t *testing.T) {
	t.Parallel()

	app := conga.New[integerSyntaxCLI]().Args([]string{"0x80"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `value 128 is out of range [-128..127] for argument <count>`, err.Error())
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestIntegerSyntax_EnvLeadingZero(t *testing.T) {
	t.Setenv("CONGA_TEST_INTEGER_SYNTAX_MODE", "0755")

	app := conga.New[integerSyntaxEnvCLI]().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `invalid unsigned integer value "0755" for flag --mode`, err.Error())
	assert.Equal(t, []string{`environment variable CONGA_TEST_INTEGER_SYNTAX_MODE`}, errlines.Origins(err))
	assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(err))
	assert.Equal(t, ``, errlines.Hint(err))
	assert.Equal(t,
		"invalid unsigned integer value \"0755\" for flag --mode\n"+
			"  from: environment variable CONGA_TEST_INTEGER_SYNTAX_MODE\n"+
			"  note: a leading zero is only valid as part of a base prefix (0b, 0o, 0x)",
		conga.DiagnosticOf(err).Render(),
	)
	assertx.NotErrorAs[*conga.UsageError](t, err)
}

func TestIntegerSyntax_EnvPrefixed(t *testing.T) {
	t.Setenv("CONGA_TEST_INTEGER_SYNTAX_MODE", "0o755")

	cli := new(integerSyntaxEnvCLI)
	app := conga.New(cli).Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, uint32(493), cli.Mode.Get())
	assert.Equal(t, conga.SourceEnv, cli.Mode.Source())
}

func TestIntegerSyntax_ConfigStringLeadingZero(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"mode": "0755"}`)
	app := conga.New[integerSyntaxConfigCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err := app.RunContext(t.Context())

	wantOrigin := fmt.Sprintf(`config key "mode" in config file %q, line 1, column 10`, configPath)

	assert.Error(t, err)
	assert.Equal(t, `invalid unsigned integer value "0755" for flag --mode`, err.Error())
	assert.Equal(t, []string{wantOrigin}, errlines.Origins(err))
	assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(err))
	assert.Equal(t, ``, errlines.Hint(err))
	assert.Equal(t,
		"invalid unsigned integer value \"0755\" for flag --mode\n"+
			"  from: "+wantOrigin+"\n"+
			"  note: a leading zero is only valid as part of a base prefix (0b, 0o, 0x)",
		conga.DiagnosticOf(err).Render(),
	)
	assertx.NotErrorAs[*conga.UsageError](t, err)
}

func TestIntegerSyntax_ConfigStringPrefixed(t *testing.T) {
	t.Parallel()

	cli := new(integerSyntaxConfigCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"mode": "0x1ed"}`))).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, uint32(493), cli.Mode.Get())
	assert.Equal(t, conga.SourceConfig, cli.Mode.Source())
}

func TestIntegerSyntax_DefaultTag(t *testing.T) {
	t.Parallel()

	t.Run("prefixed default", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Mode conga.OptionalFlag[uint32] `default:"0o644" help:"File mode"`
		}

		cli := new(CLI)
		app := conga.New(cli).Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, uint32(420), cli.Mode.Get())
		assert.Equal(t, conga.SourceDefault, cli.Mode.Source())
	})

	t.Run("leading zero default", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Mode conga.OptionalFlag[uint32] `default:"0644" help:"File mode"`
		}

		result := runClassification(t, conga.New[CLI]().Args([]string{}))

		assert.Error(t, result.err)
		assert.Equal(t, `invalid unsigned integer value "0644" for flag --mode`, result.err.Error())
		assert.Equal(t, []string{`default value`}, errlines.Origins(result.err))
		assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(result.err))
		assert.Equal(t, ``, errlines.Hint(result.err))
		assert.Equal(t,
			"invalid unsigned integer value \"0644\" for flag --mode\n"+
				"  from: default value\n"+
				"  note: a leading zero is only valid as part of a base prefix (0b, 0o, 0x)",
			conga.DiagnosticOf(result.err).Render(),
		)
		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, 1, result.exitCode)
	})
}

func TestIntegerSyntax_EnumComparesNumbers(t *testing.T) {
	t.Parallel()

	accepted := []struct {
		name     string
		args     []string
		expected int
	}{
		{name: "decimal of hex enum value", args: []string{"--pick", "16"}, expected: 16},
		{name: "hex as written", args: []string{"--pick", "0x10"}, expected: 16},
		{name: "octal of hex enum value", args: []string{"--pick", "0o20"}, expected: 16},
		{name: "hex of decimal enum value", args: []string{"--pick", "0x14"}, expected: 20},
	}

	for _, testCase := range accepted {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cli := new(integerSyntaxEnumCLI)
			app := conga.New(cli).Args(testCase.args)

			err := app.RunContext(t.Context())

			assert.NoError(t, err)
			assert.Equal(t, testCase.expected, cli.Pick.Get())
		})
	}
}

func TestIntegerSyntax_EnumRejectsOtherNumber(t *testing.T) {
	t.Parallel()

	app := conga.New[integerSyntaxEnumCLI]().Args([]string{"--pick", "0x11"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `invalid value "0x11" for flag --pick`, err.Error())
	assert.Equal(t, `accepted values: 0x10, 20`, errlines.Note(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestIntegerSyntax_EnumRejectsLastRepeatedValue(t *testing.T) {
	t.Parallel()

	app := conga.New[integerSyntaxEnumCLI]().
		Args([]string{
			"--pick", "0x10",
			"--pick", "0o21",
		})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `invalid value "0o21" for flag --pick`, err.Error())
	assert.Equal(t, `accepted values: 0x10, 20`, errlines.Note(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
}

func TestIntegerSyntax_EnumEnvSpelling(t *testing.T) {
	t.Setenv("CONGA_TEST_INTEGER_SYNTAX_PICK", "0x11")

	type CLI struct {
		noopRunner

		Pick conga.OptionalFlag[int] `enum:"0x10,20" env:"CONGA_TEST_INTEGER_SYNTAX_PICK" help:"Pick"`
	}

	app := conga.New[CLI]().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `invalid value "0x11" for flag --pick`, err.Error())
	assert.Equal(t, []string{`environment variable CONGA_TEST_INTEGER_SYNTAX_PICK`}, errlines.Origins(err))
	assert.Equal(t, `accepted values: 0x10, 20`, errlines.Note(err))
	assert.Equal(t, ``, errlines.Hint(err))
	assert.Equal(t,
		"invalid value \"0x11\" for flag --pick\n"+
			"  from: environment variable CONGA_TEST_INTEGER_SYNTAX_PICK\n"+
			"  note: accepted values: 0x10, 20",
		conga.DiagnosticOf(err).Render(),
	)
	assertx.NotErrorAs[*conga.UsageError](t, err)
}

func TestIntegerSyntax_EnumDefaultSpelling(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Slot conga.OptionalArg[uint16] `default:"0x7" enum:"0X1F,0" help:"Slot"`
	}

	app := conga.New[CLI]().Args([]string{})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `invalid value "0x7" for argument <slot>`, err.Error())
	assert.Equal(t, []string{`default value`}, errlines.Origins(err))
	assert.Equal(t, `accepted values: 0X1F, 0`, errlines.Note(err))
	assert.Equal(t, ``, errlines.Hint(err))
	assert.Equal(t,
		"invalid value \"0x7\" for argument <slot>\n"+
			"  from: default value\n"+
			"  note: accepted values: 0X1F, 0",
		conga.DiagnosticOf(err).Render(),
	)
	assertx.NotErrorAs[*conga.UsageError](t, err)
}

func TestIntegerSyntax_EnumSliceElements(t *testing.T) {
	t.Parallel()

	t.Run("accepted elements", func(t *testing.T) {
		t.Parallel()

		cli := new(integerSyntaxEnumCLI)
		app := conga.New(cli).Args([]string{"--sizes", "1,0x2"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []octet{1, 2}, cli.Sizes.Get())
	})

	t.Run("rejected element", func(t *testing.T) {
		t.Parallel()

		app := conga.New[integerSyntaxEnumCLI]().Args([]string{"--sizes", "1, 0x3"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `invalid value "0x3" for flag --sizes`, err.Error())
		assert.Equal(t, `accepted values: 0b1, 0o2`, errlines.Note(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
	})
}

func TestIntegerSyntax_EnumPositional(t *testing.T) {
	t.Parallel()

	t.Run("accepted", func(t *testing.T) {
		t.Parallel()

		cli := new(integerSyntaxEnumCLI)
		app := conga.New(cli).Args([]string{"31"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, uint16(31), cli.Slot.Get())
	})

	t.Run("rejected", func(t *testing.T) {
		t.Parallel()

		app := conga.New[integerSyntaxEnumCLI]().Args([]string{"0b101"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `invalid value "0b101" for argument <slot>`, err.Error())
		assert.Equal(t, `accepted values: 0X1F, 0`, errlines.Note(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
	})
}

func TestIntegerSyntax_EnumHelpKeepsSpelling(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[integerSyntaxEnumCLI]().Name("app").Stdout(&buffer).Args([]string{"--help"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t,
		"Usage:\n"+
			"  app [flags] [<slot>]\n\n"+
			"Arguments:\n"+
			"  [<slot>]  Slot [enum: 0X1F, 0]\n\n"+
			"Flags:\n"+
			"      --pick=INT         Pick [enum: 0x10, 20]\n"+
			"      --sizes=OCTET,...  Sizes [enum: 0b1, 0o2]\n"+
			"      --help             Show help\n"+
			"      --version          Show version\n",
		buffer.String(),
	)
	assert.NotContains(t, buffer.String(), "enum: 16")
}

func TestIntegerSyntax_EnumSchemaErrors(t *testing.T) {
	t.Parallel()

	t.Run("leading zero", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Pick conga.OptionalFlag[int] `enum:"0755,8" help:"Pick"`
		}

		app := conga.New[CLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct CLI field Pick: enum value "0755" is not a valid int`, err.Error())
		assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(err))
		assert.Equal(t, ``, errlines.Hint(err))
	})

	t.Run("not an integer", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Pick conga.OptionalArg[int] `enum:"one" help:"Pick"`
		}

		app := conga.New[CLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct CLI field Pick: enum value "one" is not a valid int`, err.Error())
	})

	t.Run("out of range for the element type", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Pick conga.OptionalFlag[[]octet] `enum:"0x100" help:"Pick"`
		}

		app := conga.New[CLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct CLI field Pick: enum value "0x100" is out of range for uint8`, err.Error())
	})
}

func TestIntegerSyntax_EnumOnRegisteredIntegerType(t *testing.T) {
	t.Parallel()

	cli := new(integerSyntaxRegisteredCLI)
	app := conga.New(cli).Args([]string{"--level", "high"})
	app.RegisterType(func(raw string) (integerSyntaxLevel, error) {
		if raw == "high" {
			return 1, nil
		}

		return 0, nil
	})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, integerSyntaxLevel(1), cli.Level.Get())
}

func TestIntegerSyntax_RangeBounds(t *testing.T) {
	t.Parallel()

	t.Run("value at the prefixed bound", func(t *testing.T) {
		t.Parallel()

		cli := new(integerSyntaxRangeCLI)
		app := conga.New(cli).Args([]string{"--width", "0x10", "--size", "8"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 16, cli.Width.Get())
		assert.Equal(t, uint64(8), cli.Size.Get())
	})

	t.Run("value below the prefixed bound", func(t *testing.T) {
		t.Parallel()

		app := conga.New[integerSyntaxRangeCLI]().Args([]string{"--width", "15"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `value 15 is out of range [0x10..0x20] for flag --width`, err.Error())
		assertx.ErrorAs[*conga.UsageError](t, err)
	})

	t.Run("value above the prefixed bound", func(t *testing.T) {
		t.Parallel()

		app := conga.New[integerSyntaxRangeCLI]().Args([]string{"--size", "9"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `value 9 is out of range [0b1..0o10] for flag --size`, err.Error())
		assertx.ErrorAs[*conga.UsageError](t, err)
	})

	t.Run("leading zero bound", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Width conga.OptionalFlag[int] `help:"Width" range:"010..20"`
		}

		app := conga.New[CLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct CLI field Width: range min bound "010" is not a valid int`, err.Error())
		assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(err))
		assert.Equal(t, ``, errlines.Hint(err))
	})

	t.Run("leading zero unsigned max bound", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Size conga.OptionalFlag[uint] `help:"Size" range:"1..020"`
		}

		app := conga.New[CLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct CLI field Size: range max bound "020" is not a valid uint`, err.Error())
		assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(err))
		assert.Equal(t, ``, errlines.Hint(err))
	})
}

func TestIntegerSyntax_FeatureLevels(t *testing.T) {
	t.Parallel()

	t.Run("prefixed level", func(t *testing.T) {
		t.Parallel()

		cli := new(integerSyntaxFeatureCLI)
		app := conga.New(cli).EnableFeatures().Args([]string{"--feature", "depth=0b11"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 3, cli.Features.Get().Depth)
	})

	t.Run("prefixed enum level", func(t *testing.T) {
		t.Parallel()

		cli := new(integerSyntaxFeatureCLI)
		app := conga.New(cli).EnableFeatures().Args([]string{"--feature", "depth=2"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 2, cli.Features.Get().Depth)
	})

	t.Run("leading zero level", func(t *testing.T) {
		t.Parallel()

		app := conga.New[integerSyntaxFeatureCLI]().EnableFeatures().Args([]string{"--feature", "depth=02"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `invalid integer value "02" for feature "depth"`, err.Error())
		assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(err))
		assert.Equal(t, ``, errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
	})

	t.Run("leading zero enum level", func(t *testing.T) {
		t.Parallel()

		type levels struct {
			Depth uint8 `enum:"02" help:"Depth level"`
		}

		type CLI struct {
			noopRunner

			Features conga.Features[levels] `flag:"feature"`
		}

		app := conga.New[CLI]().EnableFeatures().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct levels field Depth: invalid feature enum value "02"`, err.Error())
		assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(err))
		assert.Equal(t, ``, errlines.Hint(err))
	})
}

func TestIntegerSyntax_CounterEnv(t *testing.T) {
	t.Run("prefixed count", func(t *testing.T) {
		t.Setenv("CONGA_TEST_INTEGER_SYNTAX_VERBOSE", "0x3")

		cli := new(integerSyntaxCounterEnvCLI)
		app := conga.New(cli).Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 3, cli.Verbose.Get())
	})

	t.Run("leading zero count", func(t *testing.T) {
		t.Setenv("CONGA_TEST_INTEGER_SYNTAX_VERBOSE", "02")

		app := conga.New[integerSyntaxCounterEnvCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `invalid unsigned integer value "02" for flag --verbose`, err.Error())
		assert.Equal(t, []string{`environment variable CONGA_TEST_INTEGER_SYNTAX_VERBOSE`}, errlines.Origins(err))
		assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(err))
		assert.Equal(t, ``, errlines.Hint(err))
		assert.Equal(t,
			"invalid unsigned integer value \"02\" for flag --verbose\n"+
				"  from: environment variable CONGA_TEST_INTEGER_SYNTAX_VERBOSE\n"+
				"  note: a leading zero is only valid as part of a base prefix (0b, 0o, 0x)",
			conga.DiagnosticOf(err).Render(),
		)
		assertx.NotErrorAs[*conga.UsageError](t, err)
	})
}

func TestIntegerSyntax_CountBounds(t *testing.T) {
	t.Parallel()

	t.Run("prefixed len bounds", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Region conga.OptionalFlag[string] `help:"Region" len:"0x2..0x4"`
		}

		cli := new(CLI)
		app := conga.New(cli).Args([]string{"--region", "eu"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "eu", cli.Region.Get())
	})

	t.Run("value outside prefixed len bounds", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Region conga.OptionalFlag[string] `help:"Region" len:"0x2..0x4"`
		}

		app := conga.New[CLI]().Args([]string{"--region", "europe"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `value "europe" length 6 is out of range [0x2..0x4] for flag --region`, err.Error())
		assertx.ErrorAs[*conga.UsageError](t, err)
	})

	t.Run("prefixed items bound", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Hosts conga.OptionalFlag[[]string] `help:"Hosts" items:"0b10"`
		}

		app := conga.New[CLI]().Args([]string{"--hosts", "a,b,c"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `item count 3 must be exactly 0b10 for flag --hosts`, err.Error())
		assertx.ErrorAs[*conga.UsageError](t, err)
	})

	t.Run("leading zero len bound", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Region conga.OptionalFlag[string] `help:"Region" len:"010"`
		}

		app := conga.New[CLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct CLI field Region: invalid len min bound "010"`, err.Error())
		assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(err))
		assert.Equal(t, ``, errlines.Hint(err))
	})

	t.Run("leading zero items max bound", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Hosts conga.OptionalFlag[[]string] `help:"Hosts" items:"1..05"`
		}

		app := conga.New[CLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct CLI field Hosts: invalid items max bound "05"`, err.Error())
		assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(err))
		assert.Equal(t, ``, errlines.Hint(err))
	})
}

type integerSyntaxCountCLI struct {
	noopRunner

	Exact   conga.OptionalFlag[string]   `help:"Exact"   len:"0x3"`
	AtLeast conga.OptionalFlag[string]   `help:"AtLeast" len:"0o10.."`
	AtMost  conga.OptionalFlag[string]   `help:"AtMost"  len:"..0b11"`
	Between conga.OptionalFlag[string]   `help:"Between" len:"0x2..0x4"`
	Hosts   conga.OptionalFlag[[]string] `help:"Hosts"   items:"0x2"`
	Zones   conga.OptionalFlag[[]string] `help:"Zones"   items:"0b11.."`
	Peers   conga.OptionalFlag[[]string] `help:"Peers"   items:"..0o1"`
	Nodes   conga.OptionalFlag[[]string] `help:"Nodes"   items:"0x2..0x3"`
}

func TestIntegerSyntax_CountMessagesKeepBoundSpelling(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		args    []string
		message string
	}{
		{name: "len exact", args: []string{"--exact", "europe"}, message: `value "europe" length 6 must be exactly 0x3 for flag --exact`},
		{name: "len min", args: []string{"--at-least", "europe"}, message: `value "europe" length 6 must be >= 0o10 for flag --at-least`},
		{name: "len max", args: []string{"--at-most", "europe"}, message: `value "europe" length 6 must be <= 0b11 for flag --at-most`},
		{name: "len min and max", args: []string{"--between", "europe"}, message: `value "europe" length 6 is out of range [0x2..0x4] for flag --between`},
		{name: "items exact", args: []string{"--hosts", "a"}, message: `item count 1 must be exactly 0x2 for flag --hosts`},
		{name: "items min", args: []string{"--zones", "a"}, message: `item count 1 must be >= 0b11 for flag --zones`},
		{name: "items max", args: []string{"--peers", "a,b"}, message: `item count 2 must be <= 0o1 for flag --peers`},
		{name: "items min and max", args: []string{"--nodes", "a,b,c,d"}, message: `item count 4 is out of range [0x2..0x3] for flag --nodes`},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[integerSyntaxCountCLI]().Args(testCase.args)

			err := app.RunContext(t.Context())

			assert.Error(t, err)
			assert.Equal(t, testCase.message, err.Error())
			assertx.ErrorAs[*conga.UsageError](t, err)
		})
	}
}

func TestIntegerSyntax_SignedCountBound(t *testing.T) {
	t.Parallel()

	t.Run("negative leading zero", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Region conga.OptionalFlag[string] `help:"Region" len:"-05"`
		}

		app := conga.New[CLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct CLI field Region: invalid len min bound "-05"`, err.Error())
		assert.Equal(t, `must be a non-negative integer`, errlines.Note(err))
	})

	t.Run("negative", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Hosts conga.OptionalFlag[[]string] `help:"Hosts" items:"..-1"`
		}

		app := conga.New[CLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct CLI field Hosts: invalid items max bound "-1"`, err.Error())
		assert.Equal(t, `must be a non-negative integer`, errlines.Note(err))
	})
}

func TestIntegerSyntax_NegativePrefixedOutOfRange(t *testing.T) {
	t.Parallel()

	t.Run("flag value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[integerSyntaxCLI]().Args([]string{"--offset", "-0x8000000000000001"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, fmt.Sprintf(`value -0x8000000000000001 is out of range [%d..%d] for flag --offset`, math.MinInt, math.MaxInt), err.Error())
		assertx.ErrorAs[*conga.UsageError](t, err)
	})

	t.Run("positional", func(t *testing.T) {
		t.Parallel()

		app := conga.New[integerSyntaxCLI]().Args([]string{"-0x81"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `value -129 is out of range [-128..127] for argument <count>`, err.Error())
		assertx.ErrorAs[*conga.UsageError](t, err)
	})

	t.Run("positional beyond int64", func(t *testing.T) {
		t.Parallel()

		app := conga.New[integerSyntaxCLI]().Args([]string{"-0x8000000000000001"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `value -0x8000000000000001 is out of range [-128..127] for argument <count>`, err.Error())
		assertx.ErrorAs[*conga.UsageError](t, err)
	})
}

// outOfTypePort is a named numeric type: its name says nothing about its limits.
type outOfTypePort uint16

type outOfTypeFlagCLI[T any] struct {
	noopRunner

	Level conga.OptionalFlag[T] `config:"level" env:"CONGA_TEST_OUT_OF_TYPE_LEVEL" help:"Level"`
}

type outOfTypeSliceCLI[T any] struct {
	noopRunner

	Levels conga.OptionalFlag[[]T] `config:"levels" env:"CONGA_TEST_OUT_OF_TYPE_LEVELS" help:"Levels"`
}

type outOfTypeMapCLI[T any] struct {
	noopRunner

	Levels conga.OptionalFlag[map[string]T] `config:"levels" env:"CONGA_TEST_OUT_OF_TYPE_LEVELS" help:"Levels"`
}

type outOfTypeArgCLI[T any] struct {
	noopRunner

	Level conga.OptionalArg[T] `help:"Level" name:"<level>"`
}

type outOfTypeDefaultFlagCLI[T any] struct {
	noopRunner

	Level conga.OptionalFlag[T] `default:"99999999999999999999" help:"Level"`
}

type outOfTypeDefaultArgCLI[T any] struct {
	noopRunner

	Level conga.OptionalArg[T] `default:"99999999999999999999" help:"Level" name:"<level>"`
}

// outOfTypeRun runs C with raw as its value from source ("cli", "env" or
// "config") and returns the origins its error must name (nil for "cli") and
// what the run returned.
func outOfTypeRun[C any](t *testing.T, source, cliArgs string, envName, configKey, raw string) ([]string, error) {
	t.Helper()

	app := conga.New[C]().Name("app").RegisterDecoder(".json", json.Decode)

	var origins []string

	switch source {
	case "cli":
		app.Args(strings.Fields(strings.ReplaceAll(cliArgs, "{raw}", raw)))
	case "env":
		t.Setenv(envName, raw)
		origins = []string{"environment variable " + envName}

		app.Args([]string{})
	case "config":
		prefix := `{"` + configKey + `": `
		configPath := writeConfigFile(t, prefix+strconv.Quote(raw)+`}`)
		origins = []string{fmt.Sprintf(`config key %q in config file %q, line 1, column %d`, configKey, configPath, len(prefix)+1)}

		app.ConfigOptions(conga.ConfigExplicit(configPath))
		app.Args([]string{})
	}

	err := app.RunContext(t.Context())

	return origins, err
}

func outOfTypeFlag[T any](t *testing.T, source, raw string) ([]string, error) {
	t.Helper()

	return outOfTypeRun[outOfTypeFlagCLI[T]](t, source, "--level {raw}", "CONGA_TEST_OUT_OF_TYPE_LEVEL", "level", raw)
}

func outOfTypeSlice[T any](t *testing.T, source, raw string) ([]string, error) {
	t.Helper()

	return outOfTypeRun[outOfTypeSliceCLI[T]](t, source, "--levels {raw}", "CONGA_TEST_OUT_OF_TYPE_LEVELS", "levels", raw)
}

func outOfTypeMap[T any](t *testing.T, source, raw string) ([]string, error) {
	t.Helper()

	app := conga.New[outOfTypeMapCLI[T]]().Name("app").RegisterDecoder(".json", json.Decode)

	var origins []string

	switch source {
	case "cli":
		app.Args([]string{"--levels", "key=" + raw})
	case "env":
		t.Setenv("CONGA_TEST_OUT_OF_TYPE_LEVELS", "key="+raw)

		origins = []string{"environment variable CONGA_TEST_OUT_OF_TYPE_LEVELS"}

		app.Args([]string{})
	case "config":
		prefix := `{"levels": {"key": `
		configPath := writeConfigFile(t, prefix+strconv.Quote(raw)+`}}`)
		origins = []string{fmt.Sprintf(`config key "levels" in config file %q, line 1, column %d`, configPath, len(prefix)+1)}

		app.ConfigOptions(conga.ConfigExplicit(configPath))
		app.Args([]string{})
	}

	err := app.RunContext(t.Context())

	return origins, err
}

func outOfTypeArg[T any](t *testing.T, source, raw string) ([]string, error) {
	t.Helper()

	return outOfTypeRun[outOfTypeArgCLI[T]](t, source, "-- {raw}", "", "", raw)
}

func assertOutOfTypeFlagRow[T any](t *testing.T, source, raw, interval string) {
	t.Helper()

	origins, err := outOfTypeFlag[T](t, source, raw)

	assert.Error(t, err)
	assert.Equal(t, `value `+raw+` is out of range `+interval+` for flag --level`, err.Error())
	assert.IsError(t, err, strconv.ErrRange)
	assertValueErrorSource(t, err, origins)
}

func assertOutOfTypeSliceRow[S any](t *testing.T, source, high, interval string) {
	t.Helper()

	origins, err := outOfTypeSlice[S](t, source, "1,"+high)

	assert.Error(t, err)
	assert.Equal(t, `value `+high+` is out of range `+interval+` for flag --levels`, err.Error())
	assertValueErrorSource(t, err, origins)
}

func assertOutOfTypeMapRow[T any](t *testing.T, source, high, interval string) {
	t.Helper()

	origins, err := outOfTypeMap[T](t, source, high)

	assert.Error(t, err)
	assert.Equal(t, `value for key "key": value `+high+` is out of range `+interval+` for flag --levels`, err.Error())
	assertValueErrorSource(t, err, origins)
}

func runOutOfTypeInterval[T, S any](t *testing.T, name, interval, high, low string) {
	t.Helper()

	for _, source := range []string{"cli", "config"} {
		literals := []string{high}
		if low != "" {
			literals = append(literals, low)
		}

		for _, raw := range literals {
			t.Run(name+"/"+source+"/flag/"+raw, func(t *testing.T) {
				t.Parallel()

				assertOutOfTypeFlagRow[T](t, source, raw, interval)
			})
		}

		t.Run(name+"/"+source+"/slice element", func(t *testing.T) {
			t.Parallel()

			assertOutOfTypeSliceRow[S](t, source, high, interval)
		})

		t.Run(name+"/"+source+"/map value", func(t *testing.T) {
			t.Parallel()

			assertOutOfTypeMapRow[T](t, source, high, interval)
		})
	}

	t.Run(name+"/positional", func(t *testing.T) {
		t.Parallel()

		origins, err := outOfTypeArg[T](t, "cli", high)

		assert.Error(t, err)
		assert.Equal(t, `value `+high+` is out of range `+interval+` for argument <level>`, err.Error())
		assertValueErrorSource(t, err, origins)
	})

	t.Run(name+"/default flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outOfTypeDefaultFlagCLI[T]]().Name("app").Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `value 99999999999999999999 is out of range `+interval+` for flag --level`, err.Error())
		assertValueErrorSource(t, err, []string{"default value"})
	})

	t.Run(name+"/default argument", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outOfTypeDefaultArgCLI[T]]().Name("app").Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `value 99999999999999999999 is out of range `+interval+` for argument <level>`, err.Error())
		assertValueErrorSource(t, err, []string{"default value"})
	})
}

func runOutOfTypeIntervalSequential[T, S any](t *testing.T, name, interval, high, low string) {
	t.Helper()

	literals := []string{high}
	if low != "" {
		literals = append(literals, low)
	}

	for _, raw := range literals {
		t.Run(name+"/env/flag/"+raw, func(t *testing.T) {
			assertOutOfTypeFlagRow[T](t, "env", raw, interval)
		})
	}

	t.Run(name+"/env/slice element", func(t *testing.T) {
		assertOutOfTypeSliceRow[S](t, "env", high, interval)
	})

	t.Run(name+"/env/map value", func(t *testing.T) {
		assertOutOfTypeMapRow[T](t, "env", high, interval)
	})
}

// assertValueErrorSource checks the exact origins of err, that it has no note or
// hint, and its usage classification: only a command-line value, which has no
// origin, is a usage error.
func assertValueErrorSource(t *testing.T, err error, origins []string) {
	t.Helper()

	assert.Equal(t, origins, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))

	if len(origins) == 0 {
		assertx.ErrorAs[*conga.UsageError](t, err)
	} else {
		assertx.NotErrorAs[*conga.UsageError](t, err)
	}
}

func TestIntegerSyntax_OutOfTypeStatesTheTypeInterval(t *testing.T) {
	t.Parallel()

	maxInt := strconv.Itoa(math.MaxInt)
	minInt := strconv.Itoa(math.MinInt)
	aboveInt := strconv.FormatUint(uint64(math.MaxInt)+1, 10)
	belowInt := "-" + strconv.FormatUint(uint64(math.MaxInt)+2, 10)

	runOutOfTypeInterval[int, int](t, "int", "["+minInt+".."+maxInt+"]", aboveInt, belowInt)
	runOutOfTypeInterval[int8, int8](t, "int8", "[-128..127]", "128", "-129")
	runOutOfTypeInterval[int16, int16](t, "int16", "[-32768..32767]", "32768", "-32769")
	runOutOfTypeInterval[int32, int32](t, "int32", "[-2147483648..2147483647]", "2147483648", "-2147483649")
	runOutOfTypeInterval[int64, int64](t, "int64", "[-9223372036854775808..9223372036854775807]", "9223372036854775808", "-9223372036854775809")
	runOutOfTypeInterval[uint, uint](t, "uint", "[0.."+strconv.FormatUint(math.MaxUint, 10)+"]", "99999999999999999999", "")
	runOutOfTypeInterval[uint8, octet](t, "uint8", "[0..255]", "256", "")
	runOutOfTypeInterval[uint16, uint16](t, "uint16", "[0..65535]", "65536", "")
	runOutOfTypeInterval[uint32, uint32](t, "uint32", "[0..4294967295]", "4294967296", "")
	runOutOfTypeInterval[uint64, uint64](t, "uint64", "[0..18446744073709551615]", "18446744073709551616", "")
	runOutOfTypeInterval[outOfTypePort, outOfTypePort](t, "named uint16", "[0..65535]", "70000", "")
}

//nolint:paralleltest // t.Setenv cannot be used with t.Parallel
func TestIntegerSyntax_OutOfTypeStatesTheTypeInterval_Sequential(t *testing.T) {
	maxInt := strconv.Itoa(math.MaxInt)
	minInt := strconv.Itoa(math.MinInt)
	aboveInt := strconv.FormatUint(uint64(math.MaxInt)+1, 10)
	belowInt := "-" + strconv.FormatUint(uint64(math.MaxInt)+2, 10)

	runOutOfTypeIntervalSequential[int, int](t, "int", "["+minInt+".."+maxInt+"]", aboveInt, belowInt)
	runOutOfTypeIntervalSequential[int8, int8](t, "int8", "[-128..127]", "128", "-129")
	runOutOfTypeIntervalSequential[int16, int16](t, "int16", "[-32768..32767]", "32768", "-32769")
	runOutOfTypeIntervalSequential[int32, int32](t, "int32", "[-2147483648..2147483647]", "2147483648", "-2147483649")
	runOutOfTypeIntervalSequential[int64, int64](t, "int64", "[-9223372036854775808..9223372036854775807]", "9223372036854775808", "-9223372036854775809")
	runOutOfTypeIntervalSequential[uint, uint](t, "uint", "[0.."+strconv.FormatUint(math.MaxUint, 10)+"]", "99999999999999999999", "")
	runOutOfTypeIntervalSequential[uint8, octet](t, "uint8", "[0..255]", "256", "")
	runOutOfTypeIntervalSequential[uint16, uint16](t, "uint16", "[0..65535]", "65536", "")
	runOutOfTypeIntervalSequential[uint32, uint32](t, "uint32", "[0..4294967295]", "4294967296", "")
	runOutOfTypeIntervalSequential[uint64, uint64](t, "uint64", "[0..18446744073709551615]", "18446744073709551616", "")
	runOutOfTypeIntervalSequential[outOfTypePort, outOfTypePort](t, "named uint16", "[0..65535]", "70000", "")
}

func TestIntegerSyntax_OutOfTypeNumericConfigLiteral(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"level": 300}`)
	app := conga.New[outOfTypeFlagCLI[int8]]().
		Name("app").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args([]string{})

	err := app.RunContext(t.Context())

	wantOrigin := fmt.Sprintf(`config key "level" in config file %q, line 1, column 11`, configPath)

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "value 300 is out of range [-128..127] for flag --level", err.Error())
	assert.Equal(t, []string{wantOrigin}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t,
		"value 300 is out of range [-128..127] for flag --level\n"+
			"  from: "+wantOrigin,
		conga.DiagnosticOf(err).Render(),
	)
}

type outOfTypeFloatDefaultFlagCLI[T any] struct {
	noopRunner

	Level conga.OptionalFlag[T] `default:"1e999" help:"Level"`
}

type outOfTypeFloatDefaultArgCLI[T any] struct {
	noopRunner

	Level conga.OptionalArg[T] `default:"1e999" help:"Level" name:"<level>"`
}

func assertOutOfTypeFloatFlagRow[T any](t *testing.T, source, raw, message string) {
	t.Helper()

	origins, err := outOfTypeFlag[T](t, source, raw)

	assert.Error(t, err)
	assert.Equal(t, message+` for flag --level`, err.Error())
	assertValueErrorSource(t, err, origins)
}

func assertOutOfTypeFloatSliceRow[T any](t *testing.T, source, raw, message string) {
	t.Helper()

	origins, err := outOfTypeSlice[T](t, source, "1,"+raw)

	assert.Error(t, err)
	assert.Equal(t, message+` for flag --levels`, err.Error())
	assertValueErrorSource(t, err, origins)
}

func assertOutOfTypeFloatMapRow[T any](t *testing.T, source, raw, message string) {
	t.Helper()

	origins, err := outOfTypeMap[T](t, source, raw)

	assert.Error(t, err)
	assert.Equal(t, `value for key "key": `+message+` for flag --levels`, err.Error())
	assertValueErrorSource(t, err, origins)
}

func runOutOfTypeFloat[T any](t *testing.T, name, raw string) {
	t.Helper()

	message := `value "` + raw + `" is out of range for ` + name

	for _, source := range []string{"cli", "config"} {
		t.Run(name+"/"+source+"/flag", func(t *testing.T) {
			t.Parallel()

			assertOutOfTypeFloatFlagRow[T](t, source, raw, message)
		})

		t.Run(name+"/"+source+"/slice element", func(t *testing.T) {
			t.Parallel()

			assertOutOfTypeFloatSliceRow[T](t, source, raw, message)
		})

		t.Run(name+"/"+source+"/map value", func(t *testing.T) {
			t.Parallel()

			assertOutOfTypeFloatMapRow[T](t, source, raw, message)
		})
	}

	t.Run(name+"/positional", func(t *testing.T) {
		t.Parallel()

		origins, err := outOfTypeArg[T](t, "cli", raw)

		assert.Error(t, err)
		assert.Equal(t, message+` for argument <level>`, err.Error())
		assertValueErrorSource(t, err, origins)
	})

	t.Run(name+"/default flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outOfTypeFloatDefaultFlagCLI[T]]().Name("app").Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `value "1e999" is out of range for `+name+` for flag --level`, err.Error())
		assertValueErrorSource(t, err, []string{"default value"})
	})

	t.Run(name+"/default argument", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outOfTypeFloatDefaultArgCLI[T]]().Name("app").Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `value "1e999" is out of range for `+name+` for argument <level>`, err.Error())
		assertValueErrorSource(t, err, []string{"default value"})
	})
}

func runOutOfTypeFloatSequential[T any](t *testing.T, name, raw string) {
	t.Helper()

	message := `value "` + raw + `" is out of range for ` + name

	t.Run(name+"/env/flag", func(t *testing.T) {
		assertOutOfTypeFloatFlagRow[T](t, "env", raw, message)
	})

	t.Run(name+"/env/slice element", func(t *testing.T) {
		assertOutOfTypeFloatSliceRow[T](t, "env", raw, message)
	})

	t.Run(name+"/env/map value", func(t *testing.T) {
		assertOutOfTypeFloatMapRow[T](t, "env", raw, message)
	})
}

func TestIntegerSyntax_OutOfFloatTypeNamesTheType(t *testing.T) {
	t.Parallel()

	runOutOfTypeFloat[float32](t, "float32", "1e39")
	runOutOfTypeFloat[float64](t, "float64", "1e999")
}

//nolint:paralleltest // t.Setenv cannot be used with t.Parallel
func TestIntegerSyntax_OutOfFloatTypeNamesTheType_Sequential(t *testing.T) {
	runOutOfTypeFloatSequential[float32](t, "float32", "1e39")
	runOutOfTypeFloatSequential[float64](t, "float64", "1e999")
}

type integerSyntaxSliceArgEnumCLI struct {
	noopRunner

	Ports conga.OptionalArg[[]int] `enum:"0x10,20" name:"[ports...]"`
}

func TestIntegerSyntax_EnumSlicePositionalKeepsSpelling(t *testing.T) {
	t.Parallel()

	t.Run("accepted", func(t *testing.T) {
		t.Parallel()

		cli := new(integerSyntaxSliceArgEnumCLI)
		app := conga.New(cli).Args([]string{"0x10", "20"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []int{16, 20}, cli.Ports.Get())
	})

	t.Run("rejected keeps input spelling", func(t *testing.T) {
		t.Parallel()

		app := conga.New[integerSyntaxSliceArgEnumCLI]().Args([]string{"0x10", "0x11"})

		result := runClassification(t, app)

		assert.Error(t, result.err)
		assertx.ErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, `invalid value "0x11" for argument [ports...]`, result.err.Error())
		assert.Zero(t, errlines.Origins(result.err))
		assert.Equal(t, `accepted values: 0x10, 20`, errlines.Note(result.err))
		assert.Equal(t, "", errlines.Hint(result.err))
		assert.Equal(t, 2, result.exitCode)
		assert.False(t, result.usageShown)
	})
}

type integerSyntaxMalformedRangeCLI struct {
	noopRunner

	Level conga.OptionalFlag[int8] `help:"Level" range:"1..5"`
}

type integerSyntaxMalformedDefaultCLI struct {
	noopRunner

	Level conga.OptionalFlag[int8] `default:"270A" help:"Level"`
}

type integerSyntaxMalformedEnumCLI struct {
	noopRunner

	Pick conga.OptionalFlag[int8] `enum:"1,2" help:"Pick"`
}

// assertMalformedOverflow checks that err reports a malformed literal, not a
// range failure, with the given line 1 and origins.
func assertMalformedOverflow(t *testing.T, err error, message string, origins []string) {
	t.Helper()

	assert.Error(t, err)
	assert.Equal(t, message, err.Error())
	assert.IsError(t, err, strconv.ErrSyntax)
	assertValueErrorSource(t, err, origins)
}

// A literal whose leading digits overflow the type and that has a stray
// character after them is invalid, not out of range. The dimensions are the
// shape (signed and unsigned scalar, slice element, map value, positional,
// Counter, feature level, a field with a range or an enum) and the source
// (command line, JSON string, default value and, in the sequential test,
// environment). A Counter takes no value on the command line and no default,
// and a pointer to an integer is not a supported field type. The positional,
// default, feature, range and enum rows use one source each, because the
// conversion and the choice of its message don't depend on the source. The
// other decoders pass the same text to that conversion.
func TestIntegerSyntax_MalformedOverflowIsInvalid(t *testing.T) {
	t.Parallel()

	for _, source := range []string{"cli", "config"} {
		t.Run(source+"/int8 flag", func(t *testing.T) {
			t.Parallel()

			origins, err := outOfTypeFlag[int8](t, source, "270A")

			assertMalformedOverflow(t, err, `invalid integer value "270A" for flag --level`, origins)
		})

		t.Run(source+"/uint8 flag", func(t *testing.T) {
			t.Parallel()

			origins, err := outOfTypeFlag[uint8](t, source, "300x")

			assertMalformedOverflow(t, err, `invalid unsigned integer value "300x" for flag --level`, origins)
		})

		t.Run(source+"/slice element", func(t *testing.T) {
			t.Parallel()

			origins, err := outOfTypeSlice[int8](t, source, "1,300x")

			assertMalformedOverflow(t, err, `invalid integer value "300x" for flag --levels`, origins)
		})

		t.Run(source+"/map value", func(t *testing.T) {
			t.Parallel()

			origins, err := outOfTypeMap[int8](t, source, "300x")

			assertMalformedOverflow(t, err, `value for key "key": invalid integer value "300x" for flag --levels`, origins)
		})
	}

	t.Run("field with a range", func(t *testing.T) {
		t.Parallel()

		app := conga.New[integerSyntaxMalformedRangeCLI]().Args([]string{"--level", "999z"})

		err := app.RunContext(t.Context())

		assertMalformedOverflow(t, err, `invalid integer value "999z" for flag --level`, nil)
	})

	t.Run("field with an enum", func(t *testing.T) {
		t.Parallel()

		app := conga.New[integerSyntaxMalformedEnumCLI]().Args([]string{"--pick", "270A"})

		err := app.RunContext(t.Context())

		assertMalformedOverflow(t, err, `invalid integer value "270A" for flag --pick`, nil)
	})

	t.Run("config/counter", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"verbose": "99999999999999999999x"}`)
		app := conga.New[integerSyntaxCounterEnvCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assertMalformedOverflow(t, err,
			`invalid unsigned integer value "99999999999999999999x" for flag --verbose`,
			[]string{fmt.Sprintf(`config key "verbose" in config file %q, line 1, column 13`, configPath)},
		)
	})

	t.Run("positional", func(t *testing.T) {
		t.Parallel()

		origins, err := outOfTypeArg[int8](t, "cli", "270A")

		assertMalformedOverflow(t, err, `invalid integer value "270A" for argument <level>`, origins)
	})

	t.Run("default value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[integerSyntaxMalformedDefaultCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertMalformedOverflow(t, err, `invalid integer value "270A" for flag --level`, []string{"default value"})
	})

	t.Run("feature level", func(t *testing.T) {
		t.Parallel()

		app := conga.New[integerSyntaxFeatureCLI]().
			EnableFeatures().
			Args([]string{"--feature", "depth=99999999999999999999x"})

		err := app.RunContext(t.Context())

		assertMalformedOverflow(t, err, `invalid integer value "99999999999999999999x" for feature "depth"`, nil)
	})
}

//nolint:paralleltest // t.Setenv cannot be used with t.Parallel
func TestIntegerSyntax_MalformedOverflowIsInvalid_Sequential(t *testing.T) {
	t.Run("env/int8 flag", func(t *testing.T) {
		origins, err := outOfTypeFlag[int8](t, "env", "270A")

		assertMalformedOverflow(t, err, `invalid integer value "270A" for flag --level`, origins)
	})

	t.Run("env/uint8 flag", func(t *testing.T) {
		origins, err := outOfTypeFlag[uint8](t, "env", "300x")

		assertMalformedOverflow(t, err, `invalid unsigned integer value "300x" for flag --level`, origins)
	})

	t.Run("env/slice element", func(t *testing.T) {
		origins, err := outOfTypeSlice[int8](t, "env", "1,300x")

		assertMalformedOverflow(t, err, `invalid integer value "300x" for flag --levels`, origins)
	})

	t.Run("env/map value", func(t *testing.T) {
		origins, err := outOfTypeMap[int8](t, "env", "300x")

		assertMalformedOverflow(t, err, `value for key "key": invalid integer value "300x" for flag --levels`, origins)
	})

	t.Run("env/counter", func(t *testing.T) {
		t.Setenv("CONGA_TEST_INTEGER_SYNTAX_VERBOSE", "99999999999999999999x")

		app := conga.New[integerSyntaxCounterEnvCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertMalformedOverflow(t, err,
			`invalid unsigned integer value "99999999999999999999x" for flag --verbose`,
			[]string{`environment variable CONGA_TEST_INTEGER_SYNTAX_VERBOSE`},
		)
	})
}
