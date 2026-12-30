package validation_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"net/url"
	"os/user"
	"runtime"
	"strconv"
	"strings"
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

// Level parses its own words and has no String method.
type Level int

func (l *Level) UnmarshalText(text []byte) error {
	switch string(text) {
	case "low":
		*l = 0
	case "mid":
		*l = 1
	case "high":
		*l = 2
	default:
		return errors.New("unknown level, use low or high")
	}

	return nil
}

// SpelledLevel parses the same words and prints another spelling.
type SpelledLevel int

func (l *SpelledLevel) UnmarshalText(text []byte) error {
	var level Level
	if err := level.UnmarshalText(text); err != nil {
		return err
	}

	*l = SpelledLevel(level)

	return nil
}

func (l SpelledLevel) String() string { return "level-" + strconv.Itoa(int(l)) }

// ShoutedLevel rejects its own printed form.
type ShoutedLevel int

func (l *ShoutedLevel) UnmarshalText(text []byte) error {
	switch string(text) {
	case "low":
		*l = 0
	case "high":
		*l = 1
	default:
		return errors.New("unknown level, use low or high")
	}

	return nil
}

func (l ShoutedLevel) String() string {
	if l == 0 {
		return "Low"
	}

	return "High"
}

// Environment stores production under its short name.
type Environment string

func (e *Environment) UnmarshalText(text []byte) error {
	*e = Environment(text)
	if *e == "production" {
		*e = "prod"
	}

	return nil
}

// Region lower-cases its input and has no String method.
type Region struct{ code string }

func (r *Region) UnmarshalText(text []byte) error {
	r.code = strings.ToLower(string(text))

	return nil
}

// Decimal prints a number without trailing zeros.
type Decimal struct{ number float64 }

func (d *Decimal) UnmarshalText(text []byte) error {
	number, err := strconv.ParseFloat(string(text), 64)
	d.number = number

	return err
}

func (d Decimal) MarshalText() ([]byte, error) {
	return []byte(strconv.FormatFloat(d.number, 'f', -1, 64)), nil
}

// Channel holds a pointer and prints only through a pointer receiver.
type Channel struct{ name *string }

func (c *Channel) UnmarshalText(text []byte) error {
	name := strings.ToLower(string(text))
	c.name = &name

	return nil
}

func (c *Channel) MarshalText() ([]byte, error) { return []byte(*c.name), nil }

// LogMode parses lower case only and prints upper case.
type LogMode string

func (m *LogMode) UnmarshalText(text []byte) error {
	if raw := string(text); raw != strings.ToLower(raw) {
		return errors.New("use lower case")
	}

	*m = LogMode(text)

	return nil
}

func (m LogMode) String() string { return strings.ToUpper(string(m)) }

// Payload reads standard input for "-".
type Payload string

func (p *Payload) UnmarshalText(text []byte) error {
	return p.UnmarshalTextWithContext(text, conga.DecodeContext{})
}

func (p *Payload) UnmarshalTextWithContext(text []byte, decodeContext conga.DecodeContext) error {
	if string(text) != "-" {
		*p = Payload(text)

		return nil
	}

	content, err := io.ReadAll(decodeContext.Stdin)
	*p = Payload(content)

	return err
}

// Offset is a number that only its context-aware method parses; "-" reads the
// number from standard input, and empty input is zero.
type Offset int

func (*Offset) UnmarshalText([]byte) error { return errors.New("offset needs a context") }

func (o *Offset) UnmarshalTextWithContext(text []byte, decodeContext conga.DecodeContext) error {
	raw := string(text)
	if raw == "-" {
		content, err := io.ReadAll(decodeContext.Stdin)
		if err != nil {
			return err
		}

		if len(content) == 0 {
			*o = 0

			return nil
		}

		raw = string(content)
	}

	number, err := strconv.Atoi(raw)
	*o = Offset(number)

	return err
}

// EnumRatio is a named float without a parser of its own.
type EnumRatio float64

// Answer is a bool that parses its own words.
type Answer bool

func (a *Answer) UnmarshalText(text []byte) error {
	switch string(text) {
	case "yes":
		*a = true
	case "no":
		*a = false
	default:
		return errors.New("answer yes or no")
	}

	return nil
}

// Color, Zone and Account are decoded by registered parsers.
type (
	Color   string
	Zone    struct{ name string }
	Account string
)

func assertEnumRejected(t *testing.T, err error, message, note string) {
	t.Helper()

	assert.Error(t, err)
	assert.Equal(t, message, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, note, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	usageError := assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, usageError.ExitCode())
}

func assertEnumStartupRejected[T any](t *testing.T, app *conga.App[T], err error, message, note string) {
	t.Helper()

	assertSchemaRejected(t, err, message, note, "")
	assert.Zero(t, errlines.Origins(err))

	_, isUsage := errors.AsType[*conga.UsageError](err)
	assert.False(t, isUsage)
	assert.Equal(t, 1, app.ExitCode(err))
}

type enumTimeoutCLI struct {
	noopRunner

	Timeout conga.OptionalFlag[time.Duration] `default:"1m" enum:"30s,1m,5m" env:"CONGA_TEST_ENUM_TIMEOUT" name:"timeout"`
}

// The TestEnum tests in this file cover an enum value read as the field's own
// input. TestConstraintMatrix and TestConstraintMatrix_ConfigDocument cover
// enum on string fields across sources, field shapes and command positions.
//   - Field shape: scalar, pointer and slice flags, scalar and slice arguments,
//     and a bootstrap-tagged flag. Required flags and arguments and
//     bootstrap-tagged arguments run the same check as these.
//   - Counter, maps, Features, ConfigFile, DashArgs and RawArgs cannot occur,
//     because schema build rejects the enum tag on them. Built-in integers and
//     feature levels compare as numbers and have their own tests.
//   - Source: command line, environment, config file and default. Whether a
//     value is accepted depends only on the bound value, so attached, short and
//     repeated flags, a ConfigDocument and a value read from standard input are
//     not repeated here, and config files are tested with one decoder. The
//     TestEnum_Quotes tests cover the quoted text. An argument has no
//     environment or config source.
//   - Command position: root. The check does not depend on the command.
func TestEnum_Duration(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"1m", "60s"} {
		t.Run("command line "+raw, func(t *testing.T) {
			t.Parallel()

			cli := new(enumTimeoutCLI)
			app := conga.New(cli).Args([]string{"--timeout", raw})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, time.Minute, cli.Timeout.Get())
			assert.Equal(t, conga.SourceCLI, cli.Timeout.Source())
		})
	}

	t.Run("from a config file", func(t *testing.T) {
		t.Parallel()

		cli := new(enumTimeoutCLI)
		app := conga.New(cli).
			Args([]string{}).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"timeout": "1m"}`)))

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, time.Minute, cli.Timeout.Get())
		assert.Equal(t, conga.SourceConfig, cli.Timeout.Source())
	})

	t.Run("from the default", func(t *testing.T) {
		t.Parallel()

		cli := new(enumTimeoutCLI)
		app := conga.New(cli).Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, time.Minute, cli.Timeout.Get())
		assert.Equal(t, conga.SourceDefault, cli.Timeout.Source())
	})

	t.Run("exact spelling", func(t *testing.T) {
		t.Parallel()

		cli := new(enumTimeoutCLI)
		app := conga.New(cli).Args([]string{"--timeout", "30s"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 30*time.Second, cli.Timeout.Get())
	})

	t.Run("unlisted value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumTimeoutCLI]().Args([]string{"--timeout", "2m"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "2m" for flag --timeout`, "accepted values: 30s, 1m, 5m")
	})
}

func TestEnum_Duration_Sequential(t *testing.T) {
	t.Run("from the environment", func(t *testing.T) {
		t.Setenv("CONGA_TEST_ENUM_TIMEOUT", "1m")

		cli := new(enumTimeoutCLI)
		app := conga.New(cli).Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, time.Minute, cli.Timeout.Get())
		assert.Equal(t, conga.SourceEnv, cli.Timeout.Source())
	})

	t.Run("unlisted value from the environment", func(t *testing.T) {
		t.Setenv("CONGA_TEST_ENUM_TIMEOUT", "2m")

		app := conga.New[enumTimeoutCLI]().Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `invalid value "2m" for flag --timeout`, err.Error())
		assert.Equal(t, []string{"environment variable CONGA_TEST_ENUM_TIMEOUT"}, errlines.Origins(err))
		assert.Equal(t, "accepted values: 30s, 1m, 5m", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		_, isUsage := errors.AsType[*conga.UsageError](err)
		assert.False(t, isUsage)
		assert.Equal(t, 1, app.ExitCode(err))
	})
}

type enumStartupTimeoutCLI struct {
	noopRunner

	Timeout conga.OptionalFlag[time.Duration] `bootstrap:"true" enum:"30s,1m,5m" name:"timeout"`

	startupTimeout time.Duration
}

func (c *enumStartupTimeoutCLI) Bootstrap(context.Context, *conga.Bootstrap) error {
	c.startupTimeout = c.Timeout.Get()

	return nil
}

func TestEnum_BootstrapField(t *testing.T) {
	t.Parallel()

	t.Run("listed value in another spelling", func(t *testing.T) {
		t.Parallel()

		cli := new(enumStartupTimeoutCLI)
		app := conga.New(cli).Args([]string{"--timeout", "60s"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, time.Minute, cli.startupTimeout)
		assert.Equal(t, time.Minute, cli.Timeout.Get())
	})

	t.Run("unlisted value", func(t *testing.T) {
		t.Parallel()

		cli := new(enumStartupTimeoutCLI)
		app := conga.New(cli).Args([]string{"--timeout", "2m"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "2m" for flag --timeout`, "accepted values: 30s, 1m, 5m")
		assert.Zero(t, cli.startupTimeout)
	})
}

type enumRetryCLI struct {
	noopRunner

	Retry conga.OptionalFlag[[]time.Duration] `enum:"30s,1m,5m" name:"retry"`
	Waits conga.OptionalArg[[]time.Duration]  `enum:"30s,1m,5m" name:"waits"`
}

type enumBackoffCLI struct {
	noopRunner

	Backoff conga.OptionalArg[[]time.Duration] `default:"1m,5m" enum:"30s,1m,5m" name:"backoff"`
}

func TestEnum_DurationItems(t *testing.T) {
	t.Parallel()

	t.Run("all flag items listed", func(t *testing.T) {
		t.Parallel()

		cli := new(enumRetryCLI)
		app := conga.New(cli).Args([]string{"--retry", "60s,300s"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []time.Duration{time.Minute, 5 * time.Minute}, cli.Retry.Get())
	})

	t.Run("all argument items listed", func(t *testing.T) {
		t.Parallel()

		cli := new(enumRetryCLI)
		app := conga.New(cli).Args([]string{"60s", "300s"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []time.Duration{time.Minute, 5 * time.Minute}, cli.Waits.Get())
	})

	t.Run("argument items from the default", func(t *testing.T) {
		t.Parallel()

		cli := new(enumBackoffCLI)
		app := conga.New(cli).Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []time.Duration{time.Minute, 5 * time.Minute}, cli.Backoff.Get())
		assert.Equal(t, conga.SourceDefault, cli.Backoff.Source())
	})

	t.Run("second flag item unlisted", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumRetryCLI]().Args([]string{"--retry", "60s,2m"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "2m" for flag --retry`, "accepted values: 30s, 1m, 5m")
	})

	t.Run("second argument item unlisted", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumRetryCLI]().Args([]string{"60s", "2m"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "2m" for argument waits`, "accepted values: 30s, 1m, 5m")
	})
}

type enumWaitCLI struct {
	noopRunner

	Wait conga.OptionalArg[time.Duration] `default:"1m" enum:"30s,1m,5m" name:"wait"`
}

func TestEnum_Arguments(t *testing.T) {
	t.Parallel()

	t.Run("command line", func(t *testing.T) {
		t.Parallel()

		cli := new(enumWaitCLI)
		app := conga.New(cli).Args([]string{"60s"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, time.Minute, cli.Wait.Get())
	})

	t.Run("default", func(t *testing.T) {
		t.Parallel()

		cli := new(enumWaitCLI)
		app := conga.New(cli).Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, time.Minute, cli.Wait.Get())
		assert.Equal(t, conga.SourceDefault, cli.Wait.Source())
	})

	t.Run("unlisted value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumWaitCLI]().Args([]string{"2m"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "2m" for argument wait`, "accepted values: 30s, 1m, 5m")
	})
}

type enumScaleCLI struct {
	noopRunner

	Whole   conga.OptionalFlag[float64]   `enum:"1.0"     name:"whole"`
	Half    conga.OptionalFlag[float64]   `enum:"2.50"    name:"half"`
	Big     conga.OptionalFlag[float64]   `enum:"1e3"     name:"big"`
	Small   conga.OptionalFlag[float32]   `enum:"0.10"    name:"small"`
	Weights conga.OptionalFlag[[]float64] `enum:"1.0,0.5" name:"weights"`
	Ratio   conga.OptionalFlag[EnumRatio] `enum:"1.0,0.5" name:"ratio"`
}

func TestEnum_Float(t *testing.T) {
	t.Parallel()

	t.Run("other spellings", func(t *testing.T) {
		t.Parallel()

		cli := new(enumScaleCLI)
		app := conga.New(cli).
			Args([]string{
				"--whole", "1",
				"--half", "2.5",
				"--big", "1000",
				"--small", "0.1",
			})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 1.0, cli.Whole.Get())
		assert.Equal(t, 2.5, cli.Half.Get())
		assert.Equal(t, 1000.0, cli.Big.Get())
		assert.Equal(t, float32(0.1), cli.Small.Get())
	})

	t.Run("slice", func(t *testing.T) {
		t.Parallel()

		cli := new(enumScaleCLI)
		app := conga.New(cli).Args([]string{"--weights", "1,.5"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []float64{1, 0.5}, cli.Weights.Get())
	})

	t.Run("named float", func(t *testing.T) {
		t.Parallel()

		cli := new(enumScaleCLI)
		app := conga.New(cli).Args([]string{"--ratio", "1"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, EnumRatio(1), cli.Ratio.Get())
	})

	t.Run("unlisted value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumScaleCLI]().Args([]string{"--whole", "2"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "2" for flag --whole`, "accepted values: 1.0")
	})
}

type enumLogCLI struct {
	noopRunner

	Level conga.OptionalFlag[slog.Level] `enum:"info,warn" name:"level"`
}

func TestEnum_SlogLevel(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"info", "INFO"} {
		t.Run(raw, func(t *testing.T) {
			t.Parallel()

			cli := new(enumLogCLI)
			app := conga.New(cli).Args([]string{"--level", raw})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, slog.LevelInfo, cli.Level.Get())
		})
	}

	t.Run("unlisted level", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumLogCLI]().Args([]string{"--level", "error"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "error" for flag --level`, "accepted values: info, warn")
	})
}

type enumVerbosityCLI struct {
	noopRunner

	Level   conga.OptionalFlag[Level]        `enum:"low,high" name:"level"`
	Spelled conga.OptionalFlag[SpelledLevel] `enum:"low,high" name:"spelled"`
	Levels  conga.OptionalFlag[[]Level]      `enum:"low,high" name:"levels"`
}

func TestEnum_CustomLevel(t *testing.T) {
	t.Parallel()

	t.Run("without String", func(t *testing.T) {
		t.Parallel()

		cli := new(enumVerbosityCLI)
		app := conga.New(cli).Args([]string{"--level", "high"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Level(2), cli.Level.Get())
	})

	t.Run("String spells differently", func(t *testing.T) {
		t.Parallel()

		cli := new(enumVerbosityCLI)
		app := conga.New(cli).Args([]string{"--spelled", "high"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, SpelledLevel(2), cli.Spelled.Get())
	})

	t.Run("slice", func(t *testing.T) {
		t.Parallel()

		cli := new(enumVerbosityCLI)
		app := conga.New(cli).Args([]string{"--levels", "low,high"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []Level{0, 2}, cli.Levels.Get())
	})

	t.Run("unlisted without String", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumVerbosityCLI]().Args([]string{"--level", "mid"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "mid" for flag --level`, "accepted values: low, high")
	})

	t.Run("unlisted with String", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumVerbosityCLI]().Args([]string{"--spelled", "mid"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "mid" for flag --spelled`, "accepted values: low, high")
	})
}

type enumDeployCLI struct {
	noopRunner

	Environment conga.OptionalFlag[Environment] `enum:"production" name:"environment"`
	Region      conga.OptionalFlag[Region]      `enum:"EU,us"      name:"region"`
	Fallback    conga.OptionalFlag[*Region]     `enum:"EU,us"      name:"fallback"`
}

func TestEnum_CustomShapes(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"production", "prod"} {
		t.Run("alias accepts "+raw, func(t *testing.T) {
			t.Parallel()

			cli := new(enumDeployCLI)
			app := conga.New(cli).Args([]string{"--environment", raw})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, Environment("prod"), cli.Environment.Get())
		})
	}

	t.Run("alias rejects", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumDeployCLI]().Args([]string{"--environment", "staging"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "staging" for flag --environment`, "accepted values: production")
	})

	t.Run("struct accepts", func(t *testing.T) {
		t.Parallel()

		cli := new(enumDeployCLI)
		app := conga.New(cli).Args([]string{"--region", "eu"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Region{code: "eu"}, cli.Region.Get())
	})

	t.Run("struct rejects", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumDeployCLI]().Args([]string{"--region", "ap"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "ap" for flag --region`, "accepted values: EU, us")
	})

	t.Run("pointer accepts", func(t *testing.T) {
		t.Parallel()

		cli := new(enumDeployCLI)
		app := conga.New(cli).Args([]string{"--fallback", "eu"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, &Region{code: "eu"}, cli.Fallback.Get())
	})

	t.Run("pointer rejects", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumDeployCLI]().Args([]string{"--fallback", "ap"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "ap" for flag --fallback`, "accepted values: EU, us")
	})
}

type enumPriceCLI struct {
	noopRunner

	Price conga.OptionalFlag[Decimal]   `enum:"1.0,2.5" name:"price"`
	Tiers conga.OptionalFlag[[]Decimal] `enum:"1.0,2.5" name:"tiers"`
}

func TestEnum_NormalizingTextForm(t *testing.T) {
	t.Parallel()

	t.Run("value", func(t *testing.T) {
		t.Parallel()

		cli := new(enumPriceCLI)
		app := conga.New(cli).Args([]string{"--price", "1.00"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Decimal{number: 1}, cli.Price.Get())
	})

	t.Run("slice items", func(t *testing.T) {
		t.Parallel()

		cli := new(enumPriceCLI)
		app := conga.New(cli).Args([]string{"--tiers", "1.00,2.50"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []Decimal{{number: 1}, {number: 2.5}}, cli.Tiers.Get())
	})

	t.Run("unlisted number", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumPriceCLI]().Args([]string{"--price", "3.00"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "3.00" for flag --price`, "accepted values: 1.0, 2.5")
	})
}

type enumReleaseCLI struct {
	noopRunner

	Channel conga.OptionalFlag[Channel] `enum:"Stable,beta" name:"channel"`
}

func TestEnum_PointerReceiverMarshalText(t *testing.T) {
	t.Parallel()

	t.Run("listed value", func(t *testing.T) {
		t.Parallel()

		cli := new(enumReleaseCLI)
		app := conga.New(cli).Args([]string{"--channel", "stable"})

		err := app.Run()

		assert.NoError(t, err)

		channel := cli.Channel.Get()
		assert.Equal(t, "stable", *channel.name)
	})

	t.Run("unlisted value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumReleaseCLI]().Args([]string{"--channel", "nightly"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "nightly" for flag --channel`, "accepted values: Stable, beta")
	})
}

type enumScheduleCLI struct {
	noopRunner

	Start conga.OptionalFlag[time.Time] `enum:"2026-01-01T00:00:00+00:00" name:"start"`
}

func TestEnum_TimeOffsets(t *testing.T) {
	t.Parallel()

	t.Run("Z matches a zero offset", func(t *testing.T) {
		t.Parallel()

		cli := new(enumScheduleCLI)
		app := conga.New(cli).Args([]string{"--start", "2026-01-01T00:00:00Z"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Start.Get().Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)))
	})

	t.Run("same instant at another offset", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumScheduleCLI]().Args([]string{"--start", "2026-01-01T02:00:00+02:00"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "2026-01-01T02:00:00+02:00" for flag --start`,
			"accepted values: 2026-01-01T00:00:00+00:00")
	})
}

type enumParsedCLI struct {
	noopRunner

	Verbose conga.OptionalFlag[bool]               `enum:"1"                 name:"verbose"`
	Address conga.OptionalFlag[netip.Addr]         `enum:"0:0::1"            name:"address"`
	Target  conga.OptionalFlag[*url.URL]           `enum:"HTTP://a.b/"       name:"target"`
	Port    conga.OptionalFlag[network.Port]       `enum:"80,0x1bb"          name:"port"`
	Method  conga.OptionalFlag[network.HTTPMethod] `enum:"get"               name:"method"`
	Size    conga.OptionalFlag[conga.ByteSize]     `enum:"1MB,1GiB,1.5GB"    name:"size"`
	Limit   conga.OptionalFlag[*conga.ByteSize]    `enum:"1MB,2MB"           name:"limit"`
	Owner   conga.OptionalFlag[*user.User]         `enum:"no-such-user,root" name:"owner"`
}

func TestEnum_ParsedTypes(t *testing.T) {
	t.Parallel()

	withKits := func(app *conga.App[enumParsedCLI]) *conga.App[enumParsedCLI] {
		app.Use(system.RegisterUser).Use(uri.RegisterURL)

		return app
	}

	accept := func(t *testing.T, args ...string) *enumParsedCLI {
		t.Helper()

		cli := new(enumParsedCLI)
		app := withKits(conga.New(cli)).Args(args)

		err := app.Run()

		assert.NoError(t, err)

		return cli
	}

	reject := func(t *testing.T, flagName, raw, accepted string) {
		t.Helper()

		app := withKits(conga.New[enumParsedCLI]()).Args([]string{"--" + flagName, raw})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "`+raw+`" for flag --`+flagName, "accepted values: "+accepted)
	}

	t.Run("bool accepts true", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--verbose=true")
		assert.True(t, cli.Verbose.Get())
	})

	t.Run("bool rejects false", func(t *testing.T) {
		t.Parallel()

		app := withKits(conga.New[enumParsedCLI]()).Args([]string{"--verbose=false"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "false" for flag --verbose`, "accepted values: 1")
	})

	t.Run("netip address accepts ::1", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--address", "::1")
		assert.Equal(t, netip.IPv6Loopback(), cli.Address.Get())
	})

	t.Run("netip address rejects ::2", func(t *testing.T) {
		t.Parallel()

		reject(t, "address", "::2", "0:0::1")
	})

	t.Run("URL accepts http://a.b/", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--target", "http://a.b/")
		assert.Equal(t, "http://a.b/", cli.Target.Get().String())
	})

	t.Run("URL rejects http://c.d/", func(t *testing.T) {
		t.Parallel()

		reject(t, "target", "http://c.d/", "HTTP://a.b/")
	})

	t.Run("port accepts 443", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--port", "443")
		assert.Equal(t, network.Port(443), cli.Port.Get())
	})

	t.Run("port accepts 0x1bb", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--port", "0x1bb")
		assert.Equal(t, network.Port(443), cli.Port.Get())
	})

	t.Run("port rejects 81", func(t *testing.T) {
		t.Parallel()

		reject(t, "port", "81", "80, 0x1bb")
	})

	t.Run("HTTP method accepts get", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--method", "get")
		assert.Equal(t, network.HTTPMethod("GET"), cli.Method.Get())
	})

	t.Run("HTTP method accepts GET", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--method", "GET")
		assert.Equal(t, network.HTTPMethod("GET"), cli.Method.Get())
	})

	t.Run("HTTP method rejects post", func(t *testing.T) {
		t.Parallel()

		reject(t, "method", "post", "get")
	})

	t.Run("byte size accepts 1000000", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--size", "1000000")
		assert.Equal(t, int64(1_000_000), cli.Size.Get().Bytes())
	})

	t.Run("byte size accepts 1.5GB", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--size", "1.5GB")
		assert.Equal(t, int64(1_500_000_000), cli.Size.Get().Bytes())
	})

	t.Run("byte size rejects 2MB", func(t *testing.T) {
		t.Parallel()

		reject(t, "size", "2MB", "1MB, 1GiB, 1.5GB")
	})

	t.Run("byte size exact spelling", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--size", "1MB")
		assert.Equal(t, "1MB", cli.Size.Get().String())
	})

	t.Run("byte size pointer accepts 1000000", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--limit", "1000000")
		assert.Equal(t, int64(1_000_000), cli.Limit.Get().Bytes())
	})

	t.Run("byte size pointer rejects 3MB", func(t *testing.T) {
		t.Parallel()

		reject(t, "limit", "3MB", "1MB, 2MB")
	})

	t.Run("user", func(t *testing.T) {
		t.Parallel()

		if runtime.GOOS == "windows" {
			t.Skip(`enum:"no-such-user,root" is a compile-time struct tag; Windows user lookups are covered in system/`)
		}

		cli := accept(t, "--owner", "root")
		assert.Equal(t, "root", cli.Owner.Get().Username)
	})
}

type enumSpellingCLI struct {
	noopRunner

	Signal conga.OptionalFlag[system.Signal] `enum:"INT"         name:"signal"`
	Host   conga.OptionalFlag[network.Host]  `enum:"example.com" name:"host"`
}

func TestEnum_KeptSpellings(t *testing.T) {
	t.Parallel()

	t.Run("signal", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumSpellingCLI]().Args([]string{"--signal", "SIGINT"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "SIGINT" for flag --signal`, "accepted values: INT")
	})

	t.Run("host", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumSpellingCLI]().Args([]string{"--host", "Example.COM"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "Example.COM" for flag --host`, "accepted values: example.com")
	})

	t.Run("signal as listed", func(t *testing.T) {
		t.Parallel()

		cli := new(enumSpellingCLI)
		app := conga.New(cli).Args([]string{"--signal", "INT"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, system.Signal("INT"), cli.Signal.Get())
	})

	t.Run("host as listed", func(t *testing.T) {
		t.Parallel()

		cli := new(enumSpellingCLI)
		app := conga.New(cli).Args([]string{"--host", "example.com"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, network.Host("example.com"), cli.Host.Get())
	})
}

// SizeCap is a limit that a registered parser may leave unset.
type SizeCap interface{ Bytes() int64 }

type enumThemeCLI struct {
	noopRunner

	Color conga.OptionalFlag[Color]           `enum:"Red,blue" name:"color"`
	Zone  conga.OptionalFlag[Zone]            `enum:"EU,us"    name:"zone"`
	Limit conga.OptionalFlag[*conga.ByteSize] `enum:"1MB,none" name:"limit"`
	Cap   conga.OptionalFlag[SizeCap]         `enum:"none,1MB" name:"cap"`
	Shade conga.OptionalArg[Color]            `enum:"Red,blue" name:"shade"`
}

func withThemeParsers(app *conga.App[enumThemeCLI]) *conga.App[enumThemeCLI] {
	return app.
		RegisterType(func(raw string) (Color, error) { return Color(strings.ToLower(raw)), nil }).
		RegisterType(func(raw string) (Zone, error) { return Zone{name: strings.ToLower(raw)}, nil }).
		RegisterType(func(raw string) (*conga.ByteSize, error) {
			if raw == "none" {
				return nil, nil
			}

			size := new(conga.ByteSize)

			err := size.UnmarshalText([]byte(raw))

			return size, err
		}).
		RegisterType(func(raw string) (SizeCap, error) {
			if raw == "none" {
				return nil, nil
			}

			size := new(conga.ByteSize)

			err := size.UnmarshalText([]byte(raw))

			return size, err
		})
}

func TestEnum_RegisteredParser(t *testing.T) {
	t.Parallel()

	t.Run("string type", func(t *testing.T) {
		t.Parallel()

		cli := new(enumThemeCLI)
		app := withThemeParsers(conga.New(cli)).Args([]string{"--color", "red"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Color("red"), cli.Color.Get())
	})

	t.Run("struct type", func(t *testing.T) {
		t.Parallel()

		cli := new(enumThemeCLI)
		app := withThemeParsers(conga.New(cli)).Args([]string{"--zone", "eu"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Zone{name: "eu"}, cli.Zone.Get())
	})

	t.Run("unlisted value", func(t *testing.T) {
		t.Parallel()

		app := withThemeParsers(conga.New[enumThemeCLI]()).Args([]string{"--color", "green"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "green" for flag --color`, "accepted values: Red, blue")
	})

	t.Run("nil byte size", func(t *testing.T) {
		t.Parallel()

		cli := new(enumThemeCLI)
		app := withThemeParsers(conga.New(cli)).Args([]string{"--limit", "none"})

		err := app.Run()

		assert.NoError(t, err)
		assertx.Nil(t, cli.Limit.Get())
		assert.Equal(t, conga.SourceCLI, cli.Limit.Source())
	})

	t.Run("zero bytes does not match a nil byte size", func(t *testing.T) {
		t.Parallel()

		app := withThemeParsers(conga.New[enumThemeCLI]()).Args([]string{"--limit", "0B"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "0B" for flag --limit`, "accepted values: 1MB, none")
	})

	t.Run("interface type listed after a nil value", func(t *testing.T) {
		t.Parallel()

		cli := new(enumThemeCLI)
		app := withThemeParsers(conga.New(cli)).Args([]string{"--cap", "1000000"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, int64(1_000_000), cli.Cap.Get().Bytes())
	})

	t.Run("interface type unlisted beside a nil value", func(t *testing.T) {
		t.Parallel()

		app := withThemeParsers(conga.New[enumThemeCLI]()).Args([]string{"--cap", "2MB"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "2MB" for flag --cap`, "accepted values: none, 1MB")
	})

	t.Run("argument", func(t *testing.T) {
		t.Parallel()

		cli := new(enumThemeCLI)
		app := withThemeParsers(conga.New(cli)).Args([]string{"red"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Color("red"), cli.Shade.Get())
	})
}

// ServiceName qualifies a name with the field's namespace tag.
type ServiceName string

func (n *ServiceName) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "namespace", Kind: conga.TagKindString}}
}

func (n *ServiceName) UnmarshalTextWithContext(text []byte, decodeContext conga.DecodeContext) error {
	*n = ServiceName(decodeContext.Tags.String("namespace") + "/" + string(text))

	return nil
}

type enumServiceCLI struct {
	noopRunner

	Service conga.OptionalFlag[ServiceName] `enum:"api,web" name:"service" namespace:"billing"`
	Peer    conga.OptionalArg[ServiceName]  `enum:"api,web" name:"peer"    namespace:"billing"`
}

func TestEnum_FieldTags(t *testing.T) {
	t.Parallel()

	t.Run("flag", func(t *testing.T) {
		t.Parallel()

		cli := new(enumServiceCLI)
		app := conga.New(cli).Args([]string{"--service", "api"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, ServiceName("billing/api"), cli.Service.Get())
	})

	t.Run("argument", func(t *testing.T) {
		t.Parallel()

		cli := new(enumServiceCLI)
		app := conga.New(cli).Args([]string{"web"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, ServiceName("billing/web"), cli.Peer.Get())
	})

	t.Run("unlisted value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumServiceCLI]().Args([]string{"--service", "db"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "db" for flag --service`, "accepted values: api, web")
	})
}

type enumAccountCLI struct {
	noopRunner

	Account conga.OptionalFlag[Account] `enum:"deploy,Root" name:"account"`
}

func TestEnum_UnparseableValueIsSkipped(t *testing.T) {
	t.Parallel()

	withAccounts := func(app *conga.App[enumAccountCLI]) *conga.App[enumAccountCLI] {
		return app.RegisterType(func(raw string) (Account, error) {
			if raw == "deploy" {
				return "", errors.New("unknown account deploy")
			}

			return Account(strings.ToLower(raw)), nil
		})
	}

	t.Run("value listed after the failing one", func(t *testing.T) {
		t.Parallel()

		cli := new(enumAccountCLI)
		app := withAccounts(conga.New(cli)).Args([]string{"--account", "root"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Account("root"), cli.Account.Get())
	})

	t.Run("unlisted value", func(t *testing.T) {
		t.Parallel()

		app := withAccounts(conga.New[enumAccountCLI]()).Args([]string{"--account", "guest"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "guest" for flag --account`, "accepted values: deploy, Root")
	})
}

type enumPayloadCLI struct {
	noopRunner

	Payload conga.OptionalFlag[Payload] `enum:"-,x" name:"payload"`
}

type enumOffsetCLI struct {
	noopRunner

	Offset conga.OptionalFlag[Offset] `enum:"-,5" name:"offset"`
}

func TestEnum_LeavesStdinUnread(t *testing.T) {
	t.Parallel()

	t.Run("at run time", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader("content")
		app := conga.New[enumPayloadCLI]().Args([]string{"--payload", "y"}).Stdin(stdin)

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "y" for flag --payload`, "accepted values: -, x")

		unread, err := io.ReadAll(stdin)
		assert.NoError(t, err)
		assert.Equal(t, "content", string(unread))
	})

	t.Run("at startup", func(t *testing.T) {
		t.Parallel()

		stdin := strings.NewReader("content")
		cli := new(enumOffsetCLI)
		app := conga.New(cli).Args([]string{"--offset", "5"}).Stdin(stdin)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Offset(5), cli.Offset.Get())

		unread, err := io.ReadAll(stdin)
		assert.NoError(t, err)
		assert.Equal(t, "content", string(unread))
	})
}

type enumModeCLI struct {
	noopRunner

	Mode conga.OptionalFlag[LogMode] `enum:"INFO,WARN" name:"mode"`
}

func TestEnum_TextFormStillMatches(t *testing.T) {
	t.Parallel()

	t.Run("listed text form", func(t *testing.T) {
		t.Parallel()

		cli := new(enumModeCLI)
		app := conga.New(cli).Args([]string{"--mode", "info"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, LogMode("info"), cli.Mode.Get())
	})

	t.Run("unlisted value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumModeCLI]().Args([]string{"--mode", "debug"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "debug" for flag --mode`, "accepted values: INFO, WARN")
	})
}

func TestEnum_UnparseableValueFailsStartup(t *testing.T) {
	t.Parallel()

	t.Run("duration unit", func(t *testing.T) {
		t.Parallel()

		type durationUnitCLI struct {
			noopRunner

			Timeout conga.OptionalFlag[time.Duration] `enum:"1m,5x"`
		}

		app := conga.New[durationUnitCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct durationUnitCLI field Timeout: enum value "5x" is not a valid time.Duration`,
			"accepted units: ns, us (or µs), ms, s, m, h")
	})

	t.Run("float syntax", func(t *testing.T) {
		t.Parallel()

		type floatSyntaxCLI struct {
			noopRunner

			Ratio conga.OptionalFlag[EnumRatio] `enum:"fast"`
		}

		app := conga.New[floatSyntaxCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct floatSyntaxCLI field Ratio: enum value "fast" is not a valid float64`,
			"")
	})

	t.Run("float32 range", func(t *testing.T) {
		t.Parallel()

		type floatRangeCLI struct {
			noopRunner

			Ratio conga.OptionalFlag[float32] `enum:"1e50"`
		}

		app := conga.New[floatRangeCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct floatRangeCLI field Ratio: enum value "1e50" is out of range for float32`,
			"")
		assert.IsError(t, err, strconv.ErrRange)
	})

	t.Run("bool", func(t *testing.T) {
		t.Parallel()

		type boolSyntaxCLI struct {
			noopRunner

			Force conga.OptionalFlag[bool] `enum:"yes"`
		}

		app := conga.New[boolSyntaxCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct boolSyntaxCLI field Force: enum value "yes" is not a valid bool`,
			"expected true or false (or 1 or 0)")
	})

	t.Run("duration range", func(t *testing.T) {
		t.Parallel()

		type durationRangeCLI struct {
			noopRunner

			Timeout conga.OptionalFlag[time.Duration] `enum:"9999999h"`
		}

		app := conga.New[durationRangeCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct durationRangeCLI field Timeout: enum value "9999999h" is out of range for time.Duration`,
			"max 2562047h47m16.854775807s")
		assert.IsError(t, err, strconv.ErrRange)
	})

	t.Run("byte size unit", func(t *testing.T) {
		t.Parallel()

		type byteSizeUnitCLI struct {
			noopRunner

			Size conga.OptionalFlag[conga.ByteSize] `enum:"1mb"`
		}

		app := conga.New[byteSizeUnitCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct byteSizeUnitCLI field Size: enum value "1mb" is not a valid conga.ByteSize`,
			"accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB")
	})

	t.Run("port range", func(t *testing.T) {
		t.Parallel()

		type portRangeCLI struct {
			noopRunner

			Port conga.OptionalFlag[network.Port] `enum:"99999"`
		}

		app := conga.New[portRangeCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct portRangeCLI field Port: enum value "99999" is not a valid network.Port`,
			"must be between 1 and 65535")
	})

	t.Run("slog level typo", func(t *testing.T) {
		t.Parallel()

		type slogTypoCLI struct {
			noopRunner

			Level conga.OptionalFlag[slog.Level] `enum:"wrn"`
		}

		app := conga.New[slogTypoCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct slogTypoCLI field Level: enum value "wrn" is not a valid slog.Level`,
			`slog: level string "wrn": unknown name`)
	})

	t.Run("custom level typo", func(t *testing.T) {
		t.Parallel()

		type levelTypoCLI struct {
			noopRunner

			Level conga.OptionalFlag[Level] `enum:"low,hihg"`
		}

		app := conga.New[levelTypoCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct levelTypoCLI field Level: enum value "hihg" is not a valid validation_test.Level`,
			"unknown level, use low or high")
	})

	t.Run("decimal size on binary field", func(t *testing.T) {
		t.Parallel()

		type binarySizeCLI struct {
			noopRunner

			Size conga.OptionalFlag[conga.ByteSize] `enum:"1MB" units:"binary"`
		}

		app := conga.New[binarySizeCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct binarySizeCLI field Size: enum value "1MB" is not a valid conga.ByteSize`,
			"the field accepts binary units only")
	})

	t.Run("parser rejects the printed form", func(t *testing.T) {
		t.Parallel()

		type printedFormCLI struct {
			noopRunner

			Level conga.OptionalFlag[ShoutedLevel] `enum:"Low,High"`
		}

		app := conga.New[printedFormCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct printedFormCLI field Level: enum value "Low" is not a valid validation_test.ShoutedLevel`,
			"unknown level, use low or high")
	})

	t.Run("argument tags", func(t *testing.T) {
		t.Parallel()

		type binaryArgumentCLI struct {
			noopRunner

			Size conga.OptionalArg[conga.ByteSize] `enum:"1MB" units:"binary"`
		}

		app := conga.New[binaryArgumentCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct binaryArgumentCLI field Size: enum value "1MB" is not a valid conga.ByteSize`,
			"the field accepts binary units only")
	})

	t.Run("pointer field", func(t *testing.T) {
		t.Parallel()

		type pointerSizeCLI struct {
			noopRunner

			Size conga.OptionalFlag[*conga.ByteSize] `enum:"1mb,2MB"`
		}

		app := conga.New[pointerSizeCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct pointerSizeCLI field Size: enum value "1mb" is not a valid conga.ByteSize`,
			"accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB")
	})

	t.Run("duration slice item", func(t *testing.T) {
		t.Parallel()

		type durationSliceCLI struct {
			noopRunner

			Retry conga.OptionalFlag[[]time.Duration] `enum:"1m,5x"`
		}

		app := conga.New[durationSliceCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct durationSliceCLI field Retry: enum value "5x" is not a valid time.Duration`,
			"accepted units: ns, us (or µs), ms, s, m, h")
	})

	t.Run("pointer slice argument item", func(t *testing.T) {
		t.Parallel()

		type sizeListCLI struct {
			noopRunner

			Sizes conga.OptionalArg[[]*conga.ByteSize] `enum:"1MB,2mb"`
		}

		app := conga.New[sizeListCLI]().Args([]string{})

		err := app.Run()

		assertEnumStartupRejected(t, app, err,
			`struct sizeListCLI field Sizes: enum value "2mb" is not a valid conga.ByteSize`,
			"accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB")
	})
}

// TestEnum_UncheckedParsers covers parsers whose enum values are not checked at startup.
func TestEnum_UncheckedParsers(t *testing.T) {
	t.Parallel()

	t.Run("bool with its own parser", func(t *testing.T) {
		t.Parallel()

		type confirmCLI struct {
			noopRunner

			Confirm conga.OptionalFlag[Answer] `enum:"yes,later" name:"confirm"`
		}

		cli := new(confirmCLI)
		app := conga.New(cli).Args([]string{"--confirm=yes"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Answer(true), cli.Confirm.Get())
	})

	t.Run("registered parser", func(t *testing.T) {
		t.Parallel()

		type registeredDurationCLI struct {
			noopRunner

			Timeout conga.OptionalFlag[time.Duration] `enum:"fast,gone" name:"timeout"`
		}

		cli := new(registeredDurationCLI)
		app := conga.New(cli).
			RegisterType(func(raw string) (time.Duration, error) {
				if raw != "fast" {
					return 0, errors.New("only fast is known")
				}

				return time.Second, nil
			}).
			Args([]string{"--timeout", "fast"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, time.Second, cli.Timeout.Get())
	})
}

// DiskSize declares every method on the pointer receiver and prints the typed
// text.
type DiskSize struct {
	typed string
	size  conga.ByteSize
}

func (d *DiskSize) UnmarshalText(text []byte) error {
	d.typed = string(text)

	return d.size.UnmarshalText(text)
}

func (d *DiskSize) Canonical() string { return strconv.FormatInt(d.size.Bytes(), 10) }

func (d *DiskSize) String() string { return d.typed }

type enumDiskCLI struct {
	noopRunner

	Quota   conga.OptionalFlag[DiskSize]   `enum:"1MB,5MB" name:"quota"`
	Volumes conga.OptionalFlag[[]DiskSize] `enum:"1MB,5MB" name:"volume"`
	Reserve conga.OptionalFlag[*DiskSize]  `enum:"1MB,5MB" name:"reserve"`
}

func TestEnum_CanonicalOnPointerReceiver(t *testing.T) {
	t.Parallel()

	reject := func(t *testing.T, flagName string) {
		t.Helper()

		app := conga.New[enumDiskCLI]().Args([]string{"--" + flagName, "2MB"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "2MB" for flag --`+flagName, "accepted values: 1MB, 5MB")
	}

	t.Run("value flag accepts 1000000", func(t *testing.T) {
		t.Parallel()

		cli := new(enumDiskCLI)
		app := conga.New(cli).Args([]string{"--quota", "1000000"})

		err := app.Run()

		assert.NoError(t, err)

		quota := cli.Quota.Get()
		assert.Equal(t, int64(1_000_000), quota.size.Bytes())
		assert.Equal(t, "1000000", quota.String())
	})

	t.Run("value flag rejects 2MB", func(t *testing.T) {
		t.Parallel()

		reject(t, "quota")
	})

	t.Run("slice flag accepts 1000000", func(t *testing.T) {
		t.Parallel()

		cli := new(enumDiskCLI)
		app := conga.New(cli).Args([]string{"--volume", "1000000"})

		err := app.Run()

		assert.NoError(t, err)

		volumes := cli.Volumes.Get()
		assertx.Len(t, volumes, 1)
		assert.Equal(t, int64(1_000_000), volumes[0].size.Bytes())
	})

	t.Run("slice flag rejects 2MB", func(t *testing.T) {
		t.Parallel()

		reject(t, "volume")
	})

	t.Run("pointer flag accepts 1000000", func(t *testing.T) {
		t.Parallel()

		cli := new(enumDiskCLI)
		app := conga.New(cli).Args([]string{"--reserve", "1000000"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, int64(1_000_000), cli.Reserve.Get().size.Bytes())
	})

	t.Run("pointer flag rejects 2MB", func(t *testing.T) {
		t.Parallel()

		reject(t, "reserve")
	})
}

// CacheSize prints the typed text and compares by its byte count.
type CacheSize struct {
	typed string
	bytes int64
}

func (c *CacheSize) UnmarshalText(text []byte) error {
	raw := string(text)

	var factor int64

	number, found := strings.CutSuffix(raw, "k")
	if found {
		factor = 1 << 10
	} else if number, found = strings.CutSuffix(raw, "m"); found {
		factor = 1 << 20
	} else {
		return errors.New("size needs a k or m unit")
	}

	count, err := strconv.ParseInt(number, 10, 64)
	c.typed = raw
	c.bytes = count * factor

	return err
}

func (c CacheSize) String() string { return c.typed }

func (c CacheSize) Canonical() string { return strconv.FormatInt(c.bytes, 10) }

var _ conga.Canonicalizer = CacheSize{}

type enumCacheCLI struct {
	noopRunner

	Cache   conga.OptionalFlag[CacheSize]   `enum:"1m,2m" name:"cache"`
	Caches  conga.OptionalFlag[[]CacheSize] `enum:"1m,2m" name:"caches"`
	Scratch conga.OptionalFlag[*CacheSize]  `enum:"1m,2m" name:"scratch"`
	Buffer  conga.OptionalArg[CacheSize]    `enum:"1m,2m" name:"buffer"`
}

type enumCacheItemsCLI struct {
	noopRunner

	Buffers conga.OptionalArg[[]CacheSize] `enum:"1m,2m" name:"cache"`
}

// TestEnum_Canonical and TestEnum_Canonical_Sources cover the comparison of
// canonical forms over field shapes and sources. See also the shape matrix
// comment above TestEnum_Duration. The later tests vary the type to change what
// is compared. The source has no effect on that, so they read the command line.
// Those that vary only how a type gets its method use one scalar flag. An
// argument has no environment or config source.
func TestEnum_Canonical(t *testing.T) {
	t.Parallel()

	accept := func(t *testing.T, args ...string) *enumCacheCLI {
		t.Helper()

		cli := new(enumCacheCLI)
		app := conga.New(cli).Args(args)

		err := app.Run()

		assert.NoError(t, err)

		return cli
	}

	reject := func(t *testing.T, input string, args ...string) {
		t.Helper()

		app := conga.New[enumCacheCLI]().Args(args)

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "3m" for `+input, "accepted values: 1m, 2m")
	}

	t.Run("flag accepts 1024k", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--cache", "1024k")

		assert.Equal(t, "1024k", cli.Cache.Get().String())
	})

	t.Run("slice flag accepts 1024k", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--caches", "2m,1024k")

		caches := cli.Caches.Get()
		assertx.Len(t, caches, 2)
		assert.Equal(t, "1024k", caches[1].String())
	})

	t.Run("pointer flag accepts 1024k", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--scratch", "1024k")

		assert.Equal(t, "1024k", cli.Scratch.Get().String())
	})

	t.Run("argument accepts 1024k", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "1024k")

		assert.Equal(t, "1024k", cli.Buffer.Get().String())
	})

	t.Run("flag rejects 3m", func(t *testing.T) {
		t.Parallel()

		reject(t, "flag --cache", "--cache", "3m")
	})

	t.Run("slice flag rejects its second item", func(t *testing.T) {
		t.Parallel()

		reject(t, "flag --caches", "--caches", "1024k,3m")
	})

	t.Run("pointer flag rejects 3m", func(t *testing.T) {
		t.Parallel()

		reject(t, "flag --scratch", "--scratch", "3m")
	})

	t.Run("argument rejects 3m", func(t *testing.T) {
		t.Parallel()

		reject(t, "argument buffer", "3m")
	})

	t.Run("slice argument accepts 1024k", func(t *testing.T) {
		t.Parallel()

		cli := new(enumCacheItemsCLI)
		app := conga.New(cli).Args([]string{"2m", "1024k"})

		err := app.Run()

		assert.NoError(t, err)

		buffers := cli.Buffers.Get()
		assertx.Len(t, buffers, 2)
		assert.Equal(t, "1024k", buffers[1].String())
	})

	t.Run("slice argument rejects its second item", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumCacheItemsCLI]().Args([]string{"1024k", "3m"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "3m" for argument cache`, "accepted values: 1m, 2m")
	})
}

type enumCacheSourcesCLI struct {
	noopRunner

	Cache   conga.OptionalFlag[CacheSize]   `enum:"1m,2m" env:"CONGA_TEST_ENUM_CACHE"   name:"cache"`
	Caches  conga.OptionalFlag[[]CacheSize] `enum:"1m,2m" env:"CONGA_TEST_ENUM_CACHES"  name:"caches"`
	Scratch conga.OptionalFlag[*CacheSize]  `enum:"1m,2m" env:"CONGA_TEST_ENUM_SCRATCH" name:"scratch"`
}

type enumCacheDefaultCLI struct {
	noopRunner

	Cache   conga.OptionalFlag[CacheSize]   `default:"1024k"    enum:"1m,2m" name:"cache"`
	Caches  conga.OptionalFlag[[]CacheSize] `default:"2m,1024k" enum:"1m,2m" name:"caches"`
	Scratch conga.OptionalFlag[*CacheSize]  `default:"1024k"    enum:"1m,2m" name:"scratch"`
	Buffer  conga.OptionalArg[CacheSize]    `default:"1024k"    enum:"1m,2m" name:"buffer"`
}

type enumCacheBadDefaultCLI struct {
	noopRunner

	Cache conga.OptionalFlag[CacheSize] `default:"3m" enum:"1m,2m" name:"cache"`
}

func assertEnumSourceRejected[T any](t *testing.T, app *conga.App[T], err error, flagName, origin string) {
	t.Helper()

	assert.Error(t, err)
	assert.Equal(t, `invalid value "3m" for flag --`+flagName, err.Error())
	assert.Equal(t, []string{origin}, errlines.Origins(err))
	assert.Equal(t, "accepted values: 1m, 2m", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))

	_, isUsage := errors.AsType[*conga.UsageError](err)
	assert.False(t, isUsage)
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestEnum_Canonical_Sources(t *testing.T) {
	t.Parallel()

	withConfig := func(app *conga.App[enumCacheSourcesCLI], path string) *conga.App[enumCacheSourcesCLI] {
		return app.
			Args([]string{}).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path))
	}

	t.Run("config accepts 1024k", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, `{"cache": "1024k", "caches": ["2m", "1024k"], "scratch": "1024k"}`)
		cli := new(enumCacheSourcesCLI)
		app := withConfig(conga.New(cli), path)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "1024k", cli.Cache.Get().String())
		assert.Equal(t, conga.SourceConfig, cli.Cache.Source())

		caches := cli.Caches.Get()
		assertx.Len(t, caches, 2)
		assert.Equal(t, "1024k", caches[1].String())
		assert.Equal(t, "1024k", cli.Scratch.Get().String())
	})

	for _, rejected := range []struct{ flagName, content, position string }{
		{"cache", `{"cache": "3m"}`, "line 1, column 11"},
		{"caches", `{"caches": ["1024k", "3m"]}`, "line 1, column 12"},
		{"scratch", `{"scratch": "3m"}`, "line 1, column 13"},
	} {
		t.Run("config rejects 3m for "+rejected.flagName, func(t *testing.T) {
			t.Parallel()

			path := writeConfigFile(t, rejected.content)
			app := withConfig(conga.New[enumCacheSourcesCLI](), path)

			err := app.Run()

			origin := fmt.Sprintf("config key %q in config file %s, %s", rejected.flagName, `"`+path+`"`, rejected.position)
			assertEnumSourceRejected(t, app, err, rejected.flagName, origin)
		})
	}

	t.Run("default accepts 1024k", func(t *testing.T) {
		t.Parallel()

		cli := new(enumCacheDefaultCLI)
		app := conga.New(cli).Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "1024k", cli.Cache.Get().String())
		assert.Equal(t, conga.SourceDefault, cli.Cache.Source())

		caches := cli.Caches.Get()
		assertx.Len(t, caches, 2)
		assert.Equal(t, "1024k", caches[1].String())
		assert.Equal(t, "1024k", cli.Scratch.Get().String())
		assert.Equal(t, "1024k", cli.Buffer.Get().String())
	})

	t.Run("default rejects 3m", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumCacheBadDefaultCLI]().Args([]string{})

		err := app.Run()

		assertEnumSourceRejected(t, app, err, "cache", "default value")
	})
}

func TestEnum_Canonical_Sources_Sequential(t *testing.T) {
	t.Run("environment accepts 1024k", func(t *testing.T) {
		t.Setenv("CONGA_TEST_ENUM_CACHE", "1024k")
		t.Setenv("CONGA_TEST_ENUM_CACHES", "2m,1024k")
		t.Setenv("CONGA_TEST_ENUM_SCRATCH", "1024k")

		cli := new(enumCacheSourcesCLI)
		app := conga.New(cli).Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "1024k", cli.Cache.Get().String())
		assert.Equal(t, conga.SourceEnv, cli.Cache.Source())

		caches := cli.Caches.Get()
		assertx.Len(t, caches, 2)
		assert.Equal(t, "1024k", caches[1].String())
		assert.Equal(t, "1024k", cli.Scratch.Get().String())
	})

	for _, rejected := range []struct{ flagName, envName, value string }{
		{"cache", "CONGA_TEST_ENUM_CACHE", "3m"},
		{"caches", "CONGA_TEST_ENUM_CACHES", "1024k,3m"},
		{"scratch", "CONGA_TEST_ENUM_SCRATCH", "3m"},
	} {
		t.Run("environment rejects 3m for "+rejected.flagName, func(t *testing.T) {
			t.Setenv(rejected.envName, rejected.value)

			app := conga.New[enumCacheSourcesCLI]().Args([]string{})

			err := app.Run()

			assertEnumSourceRejected(t, app, err, rejected.flagName, "environment variable "+rejected.envName)
		})
	}
}

// RoundedSize prints megabytes with one decimal place and compares by its byte
// count.
type RoundedSize struct{ size conga.ByteSize }

func (s *RoundedSize) UnmarshalText(text []byte) error { return s.size.UnmarshalText(text) }

func (s RoundedSize) String() string {
	return strconv.FormatFloat(float64(s.size.Bytes())/1e6, 'f', 1, 64) + "MB"
}

func (s RoundedSize) Canonical() string { return s.size.Canonical() }

type enumRoundedCLI struct {
	noopRunner

	Size conga.OptionalFlag[RoundedSize] `enum:"1.0MB" name:"size"`
}

func TestEnum_CanonicalOverText(t *testing.T) {
	t.Parallel()

	t.Run("accepts 1MB", func(t *testing.T) {
		t.Parallel()

		cli := new(enumRoundedCLI)
		app := conga.New(cli).Args([]string{"--size", "1MB"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, int64(1_000_000), cli.Size.Get().size.Bytes())
	})

	t.Run("rejects 1.04MB", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumRoundedCLI]().Args([]string{"--size", "1.04MB"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "1.04MB" for flag --size`, "accepted values: 1.0MB")
	})
}

// Env has no parser and treats production as another name for prod.
type Env string

func (e Env) Canonical() string {
	if e == "production" {
		return "prod"
	}

	return string(e)
}

type enumEnvCLI struct {
	noopRunner

	Target  conga.OptionalFlag[Env]   `enum:"prod,dev" name:"target"`
	Targets conga.OptionalFlag[[]Env] `enum:"prod,dev" name:"targets"`
	Stage   conga.OptionalArg[Env]    `enum:"prod,dev" name:"stage"`
}

// A pointer field cannot occur here, because schema build rejects a pointer to
// a string type that has no parser.
func TestEnum_CanonicalWithoutParser(t *testing.T) {
	t.Parallel()

	t.Run("flag accepts production", func(t *testing.T) {
		t.Parallel()

		cli := new(enumEnvCLI)
		app := conga.New(cli).Args([]string{"--target", "production"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Env("production"), cli.Target.Get())
	})

	t.Run("slice flag accepts production", func(t *testing.T) {
		t.Parallel()

		cli := new(enumEnvCLI)
		app := conga.New(cli).Args([]string{"--targets", "dev,production"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []Env{"dev", "production"}, cli.Targets.Get())
	})

	t.Run("argument accepts production", func(t *testing.T) {
		t.Parallel()

		cli := new(enumEnvCLI)
		app := conga.New(cli).Args([]string{"production"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Env("production"), cli.Stage.Get())
	})

	t.Run("argument rejects staging", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumEnvCLI]().Args([]string{"staging"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "staging" for argument stage`, "accepted values: prod, dev")
	})

	t.Run("flag rejects staging", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumEnvCLI]().Args([]string{"--target", "staging"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "staging" for flag --target`, "accepted values: prod, dev")
	})
}

// Tier is a plain integer whose Canonical groups values by ten.
type Tier int

func (t Tier) Canonical() string { return strconv.Itoa(int(t) / 10) }

type enumTierCLI struct {
	noopRunner

	Tier conga.OptionalFlag[Tier] `enum:"10,20" name:"tier"`
}

func TestEnum_IntegerIgnoresCanonical(t *testing.T) {
	t.Parallel()

	t.Run("accepts 10", func(t *testing.T) {
		t.Parallel()

		cli := new(enumTierCLI)
		app := conga.New(cli).Args([]string{"--tier", "10"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Tier(10), cli.Tier.Get())
	})

	t.Run("rejects 11", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumTierCLI]().Args([]string{"--tier", "11"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "11" for flag --tier`, "accepted values: 10, 20")
	})
}

func TestEnum_IntegerWithParserUsesCanonical(t *testing.T) {
	t.Parallel()

	withTiers := func(app *conga.App[enumTierCLI]) *conga.App[enumTierCLI] {
		return app.RegisterType(func(raw string) (Tier, error) {
			number, err := strconv.Atoi(raw)

			return Tier(number), err
		})
	}

	t.Run("accepts 11", func(t *testing.T) {
		t.Parallel()

		cli := new(enumTierCLI)
		app := withTiers(conga.New(cli)).Args([]string{"--tier", "11"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Tier(11), cli.Tier.Get())
	})

	t.Run("rejects 30", func(t *testing.T) {
		t.Parallel()

		app := withTiers(conga.New[enumTierCLI]()).Args([]string{"--tier", "30"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "30" for flag --tier`, "accepted values: 10, 20")
	})
}

// Volume is a name and a size. Bytes returns the size.
type Volume struct {
	name string
	size conga.ByteSize
}

func (v *Volume) UnmarshalText(text []byte) error {
	name, size, _ := strings.Cut(string(text), ":")
	v.name = name

	return v.size.UnmarshalText([]byte(size))
}

func (v Volume) Bytes() int64 { return v.size.Bytes() }

func (v Volume) String() string { return v.name + ":" + v.size.String() }

type enumVolumeCLI struct {
	noopRunner

	Volume  conga.OptionalFlag[Volume]   `enum:"data:1MB,logs:2MB" name:"volume"`
	Volumes conga.OptionalFlag[[]Volume] `enum:"data:1MB,logs:2MB" name:"volumes"`
	Mount   conga.OptionalFlag[*Volume]  `enum:"data:1MB,logs:2MB" name:"mount"`
	Backup  conga.OptionalArg[Volume]    `enum:"data:1MB,logs:2MB" name:"backup"`
}

func TestEnum_SizeIsNotIdentity(t *testing.T) {
	t.Parallel()

	accept := func(t *testing.T, args ...string) *enumVolumeCLI {
		t.Helper()

		cli := new(enumVolumeCLI)
		app := conga.New(cli).Args(args)

		err := app.Run()

		assert.NoError(t, err)

		return cli
	}

	t.Run("flag accepts data:1MB", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--volume", "data:1MB")

		assert.Equal(t, "data:1MB", cli.Volume.Get().String())
	})

	t.Run("slice flag accepts data:1MB", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--volumes", "data:1MB")

		volumes := cli.Volumes.Get()
		assertx.Len(t, volumes, 1)
		assert.Equal(t, "data:1MB", volumes[0].String())
	})

	t.Run("pointer flag accepts data:1MB", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--mount", "data:1MB")

		assert.Equal(t, "data:1MB", cli.Mount.Get().String())
	})

	t.Run("argument accepts data:1MB", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "data:1MB")

		assert.Equal(t, "data:1MB", cli.Backup.Get().String())
	})

	t.Run("flag accepts data:1000kB, which prints as listed", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--volume", "data:1000kB")

		assert.Equal(t, "data:1MB", cli.Volume.Get().String())
	})

	t.Run("flag rejects data:1000000, which prints in bytes", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumVolumeCLI]().Args([]string{"--volume", "data:1000000"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "data:1000000" for flag --volume`,
			"accepted values: data:1MB, logs:2MB")
	})

	for _, raw := range []string{"cache:1MB", "data:2MB"} {
		reject := func(t *testing.T, input string, args ...string) {
			t.Helper()

			app := conga.New[enumVolumeCLI]().Args(args)

			err := app.Run()

			assertEnumRejected(t, err, `invalid value "`+raw+`" for `+input, "accepted values: data:1MB, logs:2MB")
		}

		t.Run("flag rejects "+raw, func(t *testing.T) {
			t.Parallel()

			reject(t, "flag --volume", "--volume", raw)
		})

		t.Run("slice flag rejects "+raw, func(t *testing.T) {
			t.Parallel()

			reject(t, "flag --volumes", "--volumes", "data:1MB,"+raw)
		})

		t.Run("pointer flag rejects "+raw, func(t *testing.T) {
			t.Parallel()

			reject(t, "flag --mount", "--mount", raw)
		})

		t.Run("argument rejects "+raw, func(t *testing.T) {
			t.Parallel()

			reject(t, "argument backup", raw)
		})
	}
}

// NamedSize embeds conga.ByteSize, adds a name, and declares its own parsing,
// printing and Canonical methods, so that the name takes part.
type NamedSize struct {
	conga.ByteSize

	name string
}

func (s *NamedSize) UnmarshalTextWithContext(text []byte, decodeContext conga.DecodeContext) error {
	name, size, _ := strings.Cut(string(text), ":")
	s.name = name

	return s.ByteSize.UnmarshalTextWithContext([]byte(size), decodeContext)
}

func (s NamedSize) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

func (s NamedSize) String() string { return s.name + ":" + s.ByteSize.String() }

func (s NamedSize) Canonical() string { return s.name + ":" + s.ByteSize.Canonical() }

type enumNamedSizeCLI struct {
	noopRunner

	Volume conga.OptionalFlag[NamedSize] `enum:"data:1MB,logs:2MB" name:"volume"`
}

func TestEnum_CanonicalOverEmbedded(t *testing.T) {
	t.Parallel()

	t.Run("accepts data:1000000", func(t *testing.T) {
		t.Parallel()

		cli := new(enumNamedSizeCLI)
		app := conga.New(cli).Args([]string{"--volume", "data:1000000"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "data:1000000B", cli.Volume.Get().String())
	})

	t.Run("rejects cache:1MB", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumNamedSizeCLI]().Args([]string{"--volume", "cache:1MB"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "cache:1MB" for flag --volume`,
			"accepted values: data:1MB, logs:2MB")
	})
}

// WrappedSize embeds conga.ByteSize and adds nothing, so the promoted methods
// serve it.
type WrappedSize struct{ conga.ByteSize }

type enumWrappedSizeCLI struct {
	noopRunner

	Size conga.OptionalFlag[WrappedSize] `enum:"1MB" name:"size"`
}

func TestEnum_CanonicalPromoted(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"1000000", "1000kB"} {
		t.Run("accepts "+raw, func(t *testing.T) {
			t.Parallel()

			cli := new(enumWrappedSizeCLI)
			app := conga.New(cli).Args([]string{"--size", raw})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, int64(1_000_000), cli.Size.Get().Bytes())
		})
	}

	t.Run("rejects 2MB", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumWrappedSizeCLI]().Args([]string{"--size", "2MB"})

		err := app.Run()

		assertEnumRejected(t, err, `invalid value "2MB" for flag --size`, "accepted values: 1MB")
	})
}

type enumCounterCLI struct {
	noopRunner

	Verbose conga.Counter `enum:"debug,info" help:"Verbosity level" short:"v"`
}

func TestEnum_CounterRejected(t *testing.T) {
	t.Parallel()

	app := conga.New[enumCounterCLI]().Name("app").Args([]string{"-v"})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))

	diagnostic := conga.DiagnosticOf(err)
	assert.Equal(t, `struct enumCounterCLI field Verbose: tag "enum" is not supported on counter flags`, diagnostic.Message())
	assert.Zero(t, diagnostic.Origins())
	assert.Equal(t, `counters count command-line occurrences starting at 0`, diagnostic.Note())
	assert.Equal(t, `use OptionalFlag[T] for a fixed set of values`, diagnostic.Hint())
}
