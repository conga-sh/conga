package validation_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/intx"
	"github.com/conga-sh/conga/network"
)

// Type definition for int with TextUnmarshaler.
type CustomPort int

func (p *CustomPort) UnmarshalText(text []byte) error {
	value, err := strconv.Atoi(string(text))
	if err != nil {
		return fmt.Errorf("invalid port %q: %w", text, err)
	}

	if value < 1 || value > 65535 {
		return fmt.Errorf("port %d out of range [1..65535]", value)
	}

	*p = CustomPort(value)

	return nil
}

// Type definition for string with TextUnmarshaler.
type CustomUsername string

func (u *CustomUsername) UnmarshalText(text []byte) error {
	rawString := string(text)
	if len(rawString) < 3 || len(rawString) > 16 {
		return fmt.Errorf("username %q length must be between 3 and 16", rawString)
	}

	if strings.Contains(rawString, " ") {
		return fmt.Errorf("username %q cannot contain spaces", rawString)
	}

	*u = CustomUsername(rawString)

	return nil
}

// Type definition for int with SelfValidator interface.
type SelfValidatingScore int

func (s SelfValidatingScore) Validate(_ context.Context) error {
	if s < 0 || s > 100 {
		return fmt.Errorf("score %d must be between 0 and 100", s)
	}

	return nil
}

// Type definition for string with SelfValidator interface.
type SelfValidatingSlug string

func (s SelfValidatingSlug) Validate(_ context.Context) error {
	slug := string(s)
	if strings.ToLower(slug) != slug {
		return fmt.Errorf("slug %q must be all lowercase", slug)
	}

	return nil
}

// Celsius is a signed text dialect: range bounds parse through its own
// UnmarshalText grammar and compare as int64.
type Celsius int64

func (c *Celsius) UnmarshalText(text []byte) error {
	parsed, err := strconv.ParseInt(strings.TrimSuffix(string(text), "C"), 10, 64)
	if err != nil {
		return fmt.Errorf("invalid temperature %q: %w", text, err)
	}

	*c = Celsius(parsed)

	return nil
}

// Count is an unsigned text dialect: range bounds compare as uint64 without
// clamping to int64.
type Count uint64

func (c *Count) UnmarshalText(text []byte) error {
	parsed, err := strconv.ParseUint(strings.TrimSuffix(string(text), "x"), 10, 64)
	if err != nil {
		return fmt.Errorf("invalid count %q: %w", text, err)
	}

	*c = Count(parsed)

	return nil
}

// Ratio is a float text dialect: range bounds compare as float64.
type Ratio float64

func (r *Ratio) UnmarshalText(text []byte) error {
	parsed, err := strconv.ParseFloat(strings.TrimSuffix(string(text), "%"), 64)
	if err != nil {
		return fmt.Errorf("invalid ratio %q: %w", text, err)
	}

	*r = Ratio(parsed)

	return nil
}

// Type aliases.
type AliasInt = int
type AliasString = string

type RangeNumericCLI struct {
	Count      conga.OptionalFlag[int]     `range:"1..10"`
	MinOnly    conga.OptionalFlag[int]     `range:"5.."`
	MaxOnly    conga.OptionalFlag[int]     `range:"..50"`
	Offset     conga.OptionalFlag[int]     `range:"-20..-5"`
	FloatValue conga.OptionalFlag[float64] `name:"float-val" range:"0.0..1.0"`
}

func (r *RangeNumericCLI) Run(ctx context.Context, session *conga.Session) error { return nil }

type RangeUnitCLI struct {
	Timeout conga.OptionalFlag[time.Duration]  `range:"100ms..5m"`
	Memory  conga.OptionalFlag[conga.ByteSize] `range:"1MB..10GB"`
}

func (r *RangeUnitCLI) Run(ctx context.Context, session *conga.Session) error { return nil }

type ByteSizeUnitsRangeMismatchCLI struct {
	Memory conga.OptionalFlag[conga.ByteSize] `range:"1MB..10MB" units:"binary"`
}

func (b *ByteSizeUnitsRangeMismatchCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type ByteSizeDecimalBoundOverflowCLI struct {
	Memory conga.OptionalFlag[conga.ByteSize] `range:"1B..10000PB" units:"decimal"`
}

func (b *ByteSizeDecimalBoundOverflowCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type RangeTextDialectCLI struct {
	Temperature conga.OptionalFlag[Celsius] `range:"10C..30C"`
}

func (r *RangeTextDialectCLI) Run(ctx context.Context, session *conga.Session) error { return nil }

type BadRangeTextDialectCLI struct {
	Temperature conga.OptionalFlag[Celsius] `range:"bananaC..30C"`
}

func (b *BadRangeTextDialectCLI) Run(ctx context.Context, session *conga.Session) error { return nil }

type RangeUnsignedDialectCLI struct {
	Threshold conga.OptionalFlag[Count] `range:"9223372036854775808x..9223372036854775809x"`
}

func (r *RangeUnsignedDialectCLI) Run(ctx context.Context, session *conga.Session) error { return nil }

type RangeFloatDialectCLI struct {
	Ratio conga.OptionalFlag[Ratio] `range:"10%..90%"`
}

func (r *RangeFloatDialectCLI) Run(ctx context.Context, session *conga.Session) error { return nil }

type RangeSliceDialectCLI struct {
	Temperatures conga.OptionalFlag[[]Celsius] `range:"10C..30C"`
}

func (r *RangeSliceDialectCLI) Run(ctx context.Context, session *conga.Session) error { return nil }

type RangeUintCLI struct {
	Port   conga.OptionalFlag[uint]     `range:"1..65535"`
	Worker conga.OptionalFlag[uint8]    `range:"..8"`
	Level  conga.OptionalFlag[uint64]   `range:"10.."`
	Octets conga.OptionalFlag[[]uint16] `range:"0..255"`
}

func (r *RangeUintCLI) Run(ctx context.Context, session *conga.Session) error { return nil }

type LengthCLI struct {
	Username conga.OptionalFlag[string] `len:"3..16" name:"user"`
	Pin      conga.OptionalFlag[string] `len:"4"`
	MinPass  conga.OptionalFlag[string] `len:"8.."   name:"pass"`
	MaxBio   conga.OptionalFlag[string] `len:"..50"  name:"bio"`
}

func (l *LengthCLI) Run(ctx context.Context, session *conga.Session) error { return nil }

type SliceConstraintsCLI struct {
	Ports conga.OptionalFlag[[]int]    `items:"1..3" range:"1..10"`
	Tags  conga.OptionalFlag[[]string] `items:"2..4" len:"2..6"`
}

func (s *SliceConstraintsCLI) Run(ctx context.Context, session *conga.Session) error { return nil }

type CustomTypesCLI struct {
	Port     conga.OptionalFlag[CustomPort]
	User     conga.OptionalFlag[CustomUsername]
	Score    conga.OptionalFlag[SelfValidatingScore]
	Slug     conga.OptionalFlag[SelfValidatingSlug]
	AliasNum conga.OptionalFlag[AliasInt]    `range:"1..100"`
	AliasStr conga.OptionalFlag[AliasString] `len:"3..10"`
	Negative conga.OptionalFlag[AliasInt]    `name:"neg-alias" range:"-50..-1"`
}

func (c *CustomTypesCLI) Run(ctx context.Context, session *conga.Session) error { return nil }

type PositionalRangeCLI struct {
	Retries conga.RequiredArg[int]    `name:"retries" range:"1..5"`
	Name    conga.RequiredArg[string] `len:"3..10"    name:"name"`
}

func (p *PositionalRangeCLI) Run(ctx context.Context, session *conga.Session) error { return nil }

type PositionalSliceCLI struct {
	Items conga.RequiredArg[[]int] `items:"2..4" name:"items" range:"1..10"`
}

func (p *PositionalSliceCLI) Run(ctx context.Context, session *conga.Session) error { return nil }

func TestNumericRangeValidation(t *testing.T) {
	t.Parallel()

	t.Run("valid closed range", func(t *testing.T) {
		t.Parallel()

		cli := new(RangeNumericCLI)
		app := conga.New(cli).Args([]string{"--count", "5"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 5, cli.Count.Get())
	})

	t.Run("out of range below min", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeNumericCLI]().Args([]string{"--count", "0"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 0 is out of range [1..10] for flag --count", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("out of range above max", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeNumericCLI]().Args([]string{"--count", "11"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 11 is out of range [1..10] for flag --count", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("min only range valid at lower bound", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeNumericCLI]().Args([]string{"--min-only", "5"})

		err := app.Run()

		assert.NoError(t, err)
	})

	t.Run("min only range valid above lower bound", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeNumericCLI]().Args([]string{"--min-only", "100"})

		err := app.Run()

		assert.NoError(t, err)
	})

	t.Run("min only range invalid below min", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeNumericCLI]().Args([]string{"--min-only", "4"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 4 must be >= 5 for flag --min-only", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("max only range valid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeNumericCLI]().Args([]string{"--max-only", "50"})

		err := app.Run()

		assert.NoError(t, err)
	})

	t.Run("max only range invalid above max", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeNumericCLI]().Args([]string{"--max-only", "51"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 51 must be <= 50 for flag --max-only", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("negative numbers in range valid", func(t *testing.T) {
		t.Parallel()

		cli := new(RangeNumericCLI)
		app := conga.New(cli).Args([]string{"--offset", "-10"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, -10, cli.Offset.Get())
	})

	t.Run("negative numbers in range invalid below min", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeNumericCLI]().Args([]string{"--offset", "-30"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value -30 is out of range [-20..-5] for flag --offset", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("negative numbers in range invalid above max", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeNumericCLI]().Args([]string{"--offset", "0"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 0 is out of range [-20..-5] for flag --offset", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("float range valid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeNumericCLI]().Args([]string{"--float-val", "0.75"})

		err := app.Run()

		assert.NoError(t, err)
	})

	t.Run("float range invalid above max", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeNumericCLI]().Args([]string{"--float-val", "1.5"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 1.5 is out of range [0.0..1.0] for flag --float-val", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("float range invalid below min", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeNumericCLI]().Args([]string{"--float-val", "-0.1"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value -0.1 is out of range [0.0..1.0] for flag --float-val", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})
}

func TestUnitsRangeValidation(t *testing.T) {
	t.Parallel()

	t.Run("duration range valid", func(t *testing.T) {
		t.Parallel()

		cli := new(RangeUnitCLI)
		app := conga.New(cli).Args([]string{"--timeout", "2m"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 2*time.Minute, cli.Timeout.Get())
	})

	t.Run("duration range below min", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeUnitCLI]().Args([]string{"--timeout", "50ms"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 50ms is out of range [100ms..5m] for flag --timeout", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("duration range above max", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeUnitCLI]().Args([]string{"--timeout", "10m"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 10m0s is out of range [100ms..5m] for flag --timeout", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("bytesize range valid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeUnitCLI]().Args([]string{"--memory", "500MB"})
		err := app.Run()
		assert.NoError(t, err)
	})

	t.Run("bytesize range below min", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeUnitCLI]().Args([]string{"--memory", "500kB"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 500kB is out of range [1MB..10GB] for flag --memory", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("bytesize range above max", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeUnitCLI]().Args([]string{"--memory", "20GB"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 20GB is out of range [1MB..10GB] for flag --memory", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("bytesize bound violating units tag rejected at schema build", func(t *testing.T) {
		t.Parallel()

		app := conga.New[ByteSizeUnitsRangeMismatchCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct ByteSizeUnitsRangeMismatchCLI field Memory: invalid byte size min bound "1MB"`, err.Error())
		assert.Equal(t, `the field accepts binary units only`, errlines.Note(err))
	})

	t.Run("bytesize bound past int64 on a decimal field names the decimal ceiling", func(t *testing.T) {
		t.Parallel()

		app := conga.New[ByteSizeDecimalBoundOverflowCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct ByteSizeDecimalBoundOverflowCLI field Memory: byte size max bound "10000PB" is out of range`, err.Error())
		assert.IsError(t, err, strconv.ErrRange)
		assert.Equal(t, `max 9223372036854775807B (~9.22EB)`, errlines.Note(err))
	})
}

func TestTextDialectRangeValidation(t *testing.T) {
	t.Parallel()

	t.Run("value within dialect bounds", func(t *testing.T) {
		t.Parallel()

		cli := new(RangeTextDialectCLI)
		app := conga.New(cli).Args([]string{"--temperature", "20C"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Celsius(20), cli.Temperature.Get())
	})

	t.Run("value below dialect min", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeTextDialectCLI]().Args([]string{"--temperature", "5C"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 5 is out of range [10C..30C] for flag --temperature", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("value above dialect max", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeTextDialectCLI]().Args([]string{"--temperature", "50C"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 50 is out of range [10C..30C] for flag --temperature", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("unparseable dialect bound rejected at schema build", func(t *testing.T) {
		t.Parallel()

		app := conga.New[BadRangeTextDialectCLI]().Args([]string{"--temperature", "20C"})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.IsError(t, err, strconv.ErrSyntax)
		assert.Equal(t, `struct BadRangeTextDialectCLI field Temperature: invalid value min bound "bananaC"`, err.Error())
		assert.Equal(t, `invalid temperature "bananaC": strconv.ParseInt: parsing "banana": invalid syntax`, errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("unsigned dialect value above int64 max accepted", func(t *testing.T) {
		t.Parallel()

		cli := new(RangeUnsignedDialectCLI)
		app := conga.New(cli).Args([]string{"--threshold", "9223372036854775808x"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, Count(9223372036854775808), cli.Threshold.Get())
	})

	t.Run("unsigned dialect value below min rejected", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeUnsignedDialectCLI]().Args([]string{"--threshold", "5x"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 5 is out of range [9223372036854775808x..9223372036854775809x] for flag --threshold", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("float dialect value within bounds", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeFloatDialectCLI]().Args([]string{"--ratio", "50%"})

		err := app.Run()

		assert.NoError(t, err)
	})

	t.Run("float dialect value above max rejected", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeFloatDialectCLI]().Args([]string{"--ratio", "95%"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 95 is out of range [10%..90%] for flag --ratio", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("slice dialect validates each element", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeSliceDialectCLI]().Args([]string{"--temperatures", "20C,25C"})

		err := app.Run()

		assert.NoError(t, err)
	})

	t.Run("slice dialect rejects out-of-range element", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeSliceDialectCLI]().Args([]string{"--temperatures", "20C,50C"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 50 is out of range [10C..30C] for flag --temperatures", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("enum on duration and text dialect skips builtin integer parsing", func(t *testing.T) {
		t.Parallel()

		type EnumNonBuiltinIntCLI struct {
			noopRunner

			Timeout conga.OptionalFlag[time.Duration]  `enum:"1s,5s"   name:"timeout"`
			Size    conga.OptionalFlag[conga.ByteSize] `enum:"1MB,2MB" name:"size"`
		}

		cli := new(EnumNonBuiltinIntCLI)
		app := conga.New(cli).Args([]string{"--timeout", "1s", "--size", "1MB"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, time.Second, cli.Timeout.Get())
		assert.Equal(t, "1MB", cli.Size.Get().String())
	})
}

func TestUintRangeValidation(t *testing.T) {
	t.Parallel()

	t.Run("valid closed range", func(t *testing.T) {
		t.Parallel()

		cli := new(RangeUintCLI)
		app := conga.New(cli).Args([]string{"--port", "8080"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, uint(8080), cli.Port.Get())
	})

	t.Run("out of range below min", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeUintCLI]().Args([]string{"--port", "0"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 0 is out of range [1..65535] for flag --port", err.Error())
	})

	t.Run("out of range above max", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeUintCLI]().Args([]string{"--port", "70000"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 70000 is out of range [1..65535] for flag --port", err.Error())
	})

	t.Run("closed range boundary min accepted", func(t *testing.T) {
		t.Parallel()

		cli := new(RangeUintCLI)
		app := conga.New(cli).Args([]string{"--port", "1"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, uint(1), cli.Port.Get())
	})

	t.Run("closed range boundary max accepted", func(t *testing.T) {
		t.Parallel()

		cli := new(RangeUintCLI)
		app := conga.New(cli).Args([]string{"--port", "65535"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, uint(65535), cli.Port.Get())
	})

	t.Run("max only range violated", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeUintCLI]().Args([]string{"--worker", "9"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 9 must be <= 8 for flag --worker", err.Error())
	})

	t.Run("max only range boundary accepted", func(t *testing.T) {
		t.Parallel()

		cli := new(RangeUintCLI)
		app := conga.New(cli).Args([]string{"--worker", "8"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, uint8(8), cli.Worker.Get())
	})

	t.Run("min only range violated", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeUintCLI]().Args([]string{"--level", "9"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 9 must be >= 10 for flag --level", err.Error())
	})

	t.Run("min only range boundary accepted", func(t *testing.T) {
		t.Parallel()

		cli := new(RangeUintCLI)
		app := conga.New(cli).Args([]string{"--level", "10"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, uint64(10), cli.Level.Get())
	})

	t.Run("slice element out of range", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeUintCLI]().Args([]string{"--octets", "80,300"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 300 is out of range [0..255] for flag --octets", err.Error())
	})

	t.Run("slice element boundaries accepted", func(t *testing.T) {
		t.Parallel()

		cli := new(RangeUintCLI)
		app := conga.New(cli).Args([]string{"--octets", "0,255"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, uint16(0), cli.Octets.Get()[0])
		assert.Equal(t, uint16(255), cli.Octets.Get()[1])
	})

	t.Run("negative input fails coercion before range check", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RangeUintCLI]().Args([]string{"--port", "-1"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assertx.ErrorAs[*intx.Error](t, err)
		assert.Equal(t, `invalid unsigned integer value "-1" for flag --port`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})
}

func TestStringLengthValidation(t *testing.T) {
	t.Parallel()

	t.Run("closed string length range valid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[LengthCLI]().Args([]string{"--user", "alice"})
		err := app.Run()
		assert.NoError(t, err)
	})

	t.Run("closed string length below min", func(t *testing.T) {
		t.Parallel()

		app := conga.New[LengthCLI]().Args([]string{"--user", "ab"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `value "ab" length 2 is out of range [3..16] for flag --user`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("closed string length above max", func(t *testing.T) {
		t.Parallel()

		app := conga.New[LengthCLI]().Args([]string{"--user", "thisusernameiswaytoolongtobeallowed"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `value "thisusernameiswaytoolongtobeallowed" length 35 is out of range [3..16] for flag --user`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("exact string length valid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[LengthCLI]().Args([]string{"--pin", "1234"})
		err := app.Run()
		assert.NoError(t, err)
	})

	t.Run("exact string length invalid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[LengthCLI]().Args([]string{"--pin", "123"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `value "123" length 3 must be exactly 4 for flag --pin`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("min only string length valid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[LengthCLI]().Args([]string{"--pass", "supersecretpassword"})
		err := app.Run()
		assert.NoError(t, err)
	})

	t.Run("min only string length invalid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[LengthCLI]().Args([]string{"--pass", "short"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `value "short" length 5 must be >= 8 for flag --pass`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("max only string length valid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[LengthCLI]().Args([]string{"--bio", "Hello world"})
		err := app.Run()
		assert.NoError(t, err)
	})

	t.Run("max only string length invalid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[LengthCLI]().Args([]string{"--bio", strings.Repeat("x", 55)})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, fmt.Sprintf("value %q length 55 must be <= 50 for flag --bio", strings.Repeat("x", 50)+"…"), err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})
}

func TestSliceConstraints(t *testing.T) {
	t.Parallel()

	t.Run("slice items count and element range valid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SliceConstraintsCLI]().Args([]string{"--ports", "1,2,3"})
		err := app.Run()
		assert.NoError(t, err)
	})

	t.Run("slice item count violation above max", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SliceConstraintsCLI]().Args([]string{"--ports", "1,2,3,4"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "item count 4 is out of range [1..3] for flag --ports", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("slice element range violation above max", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SliceConstraintsCLI]().Args([]string{"--ports", "1,15"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 15 is out of range [1..10] for flag --ports", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("slice string length validation valid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SliceConstraintsCLI]().Args([]string{"--tags", "web,api,db"})
		err := app.Run()
		assert.NoError(t, err)
	})

	t.Run("slice string item too short", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SliceConstraintsCLI]().Args([]string{"--tags", "a,api"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `value "a" length 1 is out of range [2..6] for flag --tags`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("slice too few items", func(t *testing.T) {
		t.Parallel()

		app := conga.New[SliceConstraintsCLI]().Args([]string{"--tags", "web"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "item count 1 is out of range [2..4] for flag --tags", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})
}

func TestCustomTypesAndAliases(t *testing.T) {
	t.Parallel()

	t.Run("CustomPort with TextUnmarshaler valid", func(t *testing.T) {
		t.Parallel()

		cli := new(CustomTypesCLI)
		app := conga.New(cli).Args([]string{"--port", "8080"})
		err := app.Run()
		assert.NoError(t, err)
		assert.Equal(t, 8080, int(cli.Port.Get()))
	})

	t.Run("CustomPort invalid out of range", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CustomTypesCLI]().Args([]string{"--port", "70000"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "port 70000 out of range [1..65535] for flag --port", err.Error())
	})

	t.Run("CustomUsername with TextUnmarshaler valid", func(t *testing.T) {
		t.Parallel()

		cli := new(CustomTypesCLI)
		app := conga.New(cli).Args([]string{"--user", "john_doe"})
		err := app.Run()
		assert.NoError(t, err)
		assert.Equal(t, "john_doe", string(cli.User.Get()))
	})

	t.Run("CustomUsername invalid short", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CustomTypesCLI]().Args([]string{"--user", "ab"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `username "ab" length must be between 3 and 16 for flag --user`, err.Error())
	})

	t.Run("CustomUsername invalid with space", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CustomTypesCLI]().Args([]string{"--user", "john doe"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `username "john doe" cannot contain spaces for flag --user`, err.Error())
	})

	t.Run("SelfValidatingScore with SelfValidator interface valid", func(t *testing.T) {
		t.Parallel()

		cli := new(CustomTypesCLI)
		app := conga.New(cli).Args([]string{"--score", "85"})
		err := app.Run()
		assert.NoError(t, err)
		assert.Equal(t, 85, int(cli.Score.Get()))
	})

	t.Run("SelfValidatingScore invalid above 100", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CustomTypesCLI]().Args([]string{"--score", "150"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "score 150 must be between 0 and 100 for flag --score", err.Error())
	})

	t.Run("SelfValidatingScore invalid below 0", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CustomTypesCLI]().Args([]string{"--score", "-5"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "score -5 must be between 0 and 100 for flag --score", err.Error())
	})

	t.Run("SelfValidatingSlug with SelfValidator interface valid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CustomTypesCLI]().Args([]string{"--slug", "my-cluster-01"})
		err := app.Run()
		assert.NoError(t, err)
	})

	t.Run("SelfValidatingSlug invalid uppercase", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CustomTypesCLI]().Args([]string{"--slug", "My-Cluster-01"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `slug "My-Cluster-01" must be all lowercase for flag --slug`, err.Error())
	})

	t.Run("Type Alias with range tag valid", func(t *testing.T) {
		t.Parallel()

		cli := new(CustomTypesCLI)
		app := conga.New(cli).Args([]string{"--alias-num", "42"})
		err := app.Run()
		assert.NoError(t, err)
		assert.Equal(t, 42, cli.AliasNum.Get())
	})

	t.Run("Type Alias with range tag invalid above 100", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CustomTypesCLI]().Args([]string{"--alias-num", "150"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 150 is out of range [1..100] for flag --alias-num", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("Type Alias with len tag valid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CustomTypesCLI]().Args([]string{"--alias-str", "foobar"})
		err := app.Run()
		assert.NoError(t, err)
	})

	t.Run("Type Alias with len tag invalid too short", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CustomTypesCLI]().Args([]string{"--alias-str", "hi"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `value "hi" length 2 is out of range [3..10] for flag --alias-str`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("Type Alias with negative number parsing valid", func(t *testing.T) {
		t.Parallel()

		cli := new(CustomTypesCLI)
		app := conga.New(cli).Args([]string{"--neg-alias", "-25"})
		err := app.Run()
		assert.NoError(t, err)
		assert.Equal(t, -25, cli.Negative.Get())
	})

	t.Run("Type Alias with negative number above max", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CustomTypesCLI]().Args([]string{"--neg-alias", "10"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 10 is out of range [-50..-1] for flag --neg-alias", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("Type Alias with negative number below min", func(t *testing.T) {
		t.Parallel()

		app := conga.New[CustomTypesCLI]().Args([]string{"--neg-alias", "-60"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value -60 is out of range [-50..-1] for flag --neg-alias", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})
}

func TestPositionalValidation(t *testing.T) {
	t.Parallel()

	t.Run("scalar positional valid", func(t *testing.T) {
		t.Parallel()

		cli := new(PositionalRangeCLI)
		app := conga.New(cli).Args([]string{"3", "deploy"})
		err := app.Run()
		assert.NoError(t, err)
		assert.Equal(t, 3, cli.Retries.Get())
		assert.Equal(t, "deploy", cli.Name.Get())
	})

	t.Run("scalar positional retries out of range", func(t *testing.T) {
		t.Parallel()

		app := conga.New[PositionalRangeCLI]().Args([]string{"10", "deploy"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 10 is out of range [1..5] for argument retries", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("scalar positional name length violation", func(t *testing.T) {
		t.Parallel()

		app := conga.New[PositionalRangeCLI]().Args([]string{"3", "ab"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `value "ab" length 2 is out of range [3..10] for argument name`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("slice positional valid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[PositionalSliceCLI]().Args([]string{"1", "5", "10"})
		err := app.Run()
		assert.NoError(t, err)
	})

	t.Run("slice positional too few items", func(t *testing.T) {
		t.Parallel()

		app := conga.New[PositionalSliceCLI]().Args([]string{"5"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "item count 1 is out of range [2..4] for argument items", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})

	t.Run("slice positional item out of range", func(t *testing.T) {
		t.Parallel()

		app := conga.New[PositionalSliceCLI]().Args([]string{"5", "20"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 20 is out of range [1..10] for argument items", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Zero(t, errlines.Origins(err))
	})
}

func TestHelpConstraintHints(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[RangeNumericCLI]().
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)

	helpText := buffer.String()
	assert.Equal(t,
		"Usage:\n"+
			"  app [flags]\n\n"+
			"Flags:\n"+
			"      --count=INT          [1..10]\n"+
			"      --min-only=INT       [>= 5]\n"+
			"      --max-only=INT       [<= 50]\n"+
			"      --offset=INT         [-20..-5]\n"+
			"      --float-val=FLOAT64  [0.0..1.0]\n"+
			"      --help               Show help\n"+
			"      --version            Show version\n",
		helpText,
	)
}

type float32RangeCLI struct {
	noopRunner

	// 0.7 rounds down and 0.1 rounds up in float32, so each bound would
	// reject its own value if compared at float64 precision.
	Low  conga.OptionalFlag[float32] `name:"low"  range:"0.7..1"`
	High conga.OptionalFlag[float32] `name:"high" range:"0..0.1"`
}

type float32OverflowRangeCLI struct {
	noopRunner

	Ratio conga.OptionalFlag[float32] `name:"ratio" range:"0..1e39"`
}

func TestValidation_Float32RangeAcceptsItsBounds(t *testing.T) {
	t.Parallel()

	t.Run("value equal to the min bound", func(t *testing.T) {
		t.Parallel()

		cli := new(float32RangeCLI)
		app := conga.New(cli).Args([]string{"--low", "0.7"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, float32(0.7), cli.Low.Get())
	})

	t.Run("value equal to the max bound", func(t *testing.T) {
		t.Parallel()

		cli := new(float32RangeCLI)
		app := conga.New(cli).Args([]string{"--high", "0.1"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, float32(0.1), cli.High.Get())
	})

	t.Run("next float32 past the max bound is rejected", func(t *testing.T) {
		t.Parallel()

		app := conga.New[float32RangeCLI]().Args([]string{"--high", "0.10000001"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "value 0.10000001 is out of range [0..0.1] for flag --high", err.Error())
	})
}

func TestValidation_Float32RangeBoundOutsideFloat32Rejected(t *testing.T) {
	t.Parallel()

	app := conga.New[float32OverflowRangeCLI]().Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `struct float32OverflowRangeCLI field Ratio: range max bound "1e39" is out of range for float32`, err.Error())
}

var errPixelBoundSyntax = errors.New("must end in px")

type pixelValue int

func (p *pixelValue) UnmarshalText(text []byte) error {
	raw, ok := strings.CutSuffix(string(text), "px")
	if !ok {
		return errPixelBoundSyntax
	}

	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return err
	}

	*p = pixelValue(parsed)

	return nil
}

func TestValidation_PlainTextUnmarshalerRangeBoundsPreserveCauseAndNote(t *testing.T) {
	t.Parallel()

	t.Run("network.Port preserves its note and cause", func(t *testing.T) {
		t.Parallel()

		type badPortRangeCLI struct {
			noopRunner

			Port conga.OptionalFlag[network.Port] `name:"port" range:"0..80"`
		}

		app := conga.New[badPortRangeCLI]().Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct badPortRangeCLI field Port: invalid value min bound "0"`, err.Error())
		assert.Equal(t, "must be between 1 and 65535", errlines.Note(err))
		assert.Error(t, errors.Unwrap(err))
	})

	t.Run("author TextUnmarshaler keeps its error as note and cause", func(t *testing.T) {
		t.Parallel()

		type badPixelRangeCLI struct {
			noopRunner

			Width conga.OptionalFlag[pixelValue] `name:"width" range:"nope..10px"`
		}

		app := conga.New[badPixelRangeCLI]().Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `struct badPixelRangeCLI field Width: invalid value min bound "nope"`, err.Error())
		assert.Equal(t, "must end in px", errlines.Note(err))
		assert.IsError(t, err, errPixelBoundSyntax)
	})
}

// outOfTypeTagsCLI declares the tags an out-of-type integer defers to. Every
// field is int8 (or a slice of it), so 300 and -200 lie outside the type.
type outOfTypeTagsCLI struct {
	noopRunner

	Closed conga.OptionalFlag[int8]   `config:"closed" env:"CONGA_TEST_TAGS_CLOSED" help:"Closed"               range:"0..10"`
	Low    conga.OptionalFlag[int8]   `config:"low"    env:"CONGA_TEST_TAGS_LOW"    help:"Low"                  range:"0.."`
	High   conga.OptionalFlag[int8]   `config:"high"   env:"CONGA_TEST_TAGS_HIGH"   help:"High"                 range:"..10"`
	Pick   conga.OptionalFlag[int8]   `config:"pick"   enum:"1,2,3"                 env:"CONGA_TEST_TAGS_PICK"  help:"Pick"`
	Both   conga.OptionalFlag[int8]   `config:"both"   enum:"1,2,3"                 env:"CONGA_TEST_TAGS_BOTH"  help:"Both"   range:"0..10"`
	Many   conga.OptionalFlag[[]int8] `config:"many"   env:"CONGA_TEST_TAGS_MANY"   help:"Many"                 range:"0..10"`
	Picks  conga.OptionalFlag[[]int8] `config:"picks"  enum:"1,2,3"                 env:"CONGA_TEST_TAGS_PICKS" help:"Picks"`
}

type outOfTypeRangeArgCLI struct {
	noopRunner

	Level conga.OptionalArg[int8] `help:"Level" name:"<level>" range:"0..10"`
}

type outOfTypeEnumArgCLI struct {
	noopRunner

	Level conga.OptionalArg[int8] `enum:"1,2,3" help:"Level" name:"<level>"`
}

type outOfTypeRangeDefaultCLI struct {
	noopRunner

	Level conga.OptionalFlag[int8] `default:"300" help:"Level" range:"0..10"`
}

func TestValidation_OutOfTypeIntegerDefersToTheFieldsTag(t *testing.T) {
	enumNote := "accepted values: 1, 2, 3"

	tests := []struct {
		name    string
		field   string
		value   string
		message string
		note    string
	}{
		{name: "range above", field: "closed", value: "300", message: "value 300 is out of range [0..10] for flag --closed"},
		{name: "range below", field: "closed", value: "-200", message: "value -200 is out of range [0..10] for flag --closed"},
		{name: "range in another base shows decimal", field: "closed", value: "0x12C", message: "value 300 is out of range [0..10] for flag --closed"},
		{name: "range beyond 64 bits shows the text", field: "closed", value: "99999999999999999999", message: "value 99999999999999999999 is out of range [0..10] for flag --closed"},
		{name: "min-only above", field: "low", value: "300", message: "value 300 is out of range [0..127] for flag --low"},
		{name: "min-only below", field: "low", value: "-200", message: "value -200 is out of range [0..127] for flag --low"},
		{name: "in-type value below a min keeps its wording", field: "low", value: "-5", message: "value -5 must be >= 0 for flag --low"},
		{name: "max-only above", field: "high", value: "300", message: "value 300 is out of range [-128..10] for flag --high"},
		{name: "max-only below", field: "high", value: "-200", message: "value -200 is out of range [-128..10] for flag --high"},
		{name: "in-type value above a max keeps its wording", field: "high", value: "50", message: "value 50 must be <= 10 for flag --high"},
		{name: "enum", field: "pick", value: "300", message: `invalid value "300" for flag --pick`, note: enumNote},
		{name: "enum quotes the input as typed", field: "pick", value: "0x12C", message: `invalid value "0x12C" for flag --pick`, note: enumNote},
		{name: "enum beyond 64 bits", field: "pick", value: "99999999999999999999", message: `invalid value "99999999999999999999" for flag --pick`, note: enumNote},
		{name: "enum before range", field: "both", value: "300", message: `invalid value "300" for flag --both`, note: enumNote},
		{name: "range slice element", field: "many", value: "1,300", message: "value 300 is out of range [0..10] for flag --many"},
		{name: "enum slice element", field: "picks", value: "1,300", message: `invalid value "300" for flag --picks`, note: enumNote},
	}

	for _, test := range tests {
		t.Run("cli/"+test.name, func(t *testing.T) {
			app := conga.New[outOfTypeTagsCLI]().Args([]string{"--" + test.field, test.value})

			err := app.RunContext(t.Context())

			assert.Error(t, err)
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, test.message, err.Error())
			assert.Equal(t, test.note, errlines.Note(err))
			assertx.NoErrorCause(t, err)
		})

		t.Run("env/"+test.name, func(t *testing.T) {
			envName := "CONGA_TEST_TAGS_" + strings.ToUpper(test.field)
			t.Setenv(envName, test.value)

			app := conga.New[outOfTypeTagsCLI]().Args([]string{})

			err := app.RunContext(t.Context())

			wantOrigin := "environment variable " + envName

			wantRender := test.message + "\n  from: " + wantOrigin
			if test.note != "" {
				wantRender += "\n  note: " + test.note
			}

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, test.message, err.Error())
			assert.Equal(t, []string{wantOrigin}, errlines.Origins(err))
			assert.Equal(t, test.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assertx.NoErrorCause(t, err)
			assert.Equal(t, wantRender, conga.DiagnosticOf(err).Render())
		})

		t.Run("config/"+test.name, func(t *testing.T) {
			content := `{"` + test.field + `": ` + strconv.Quote(test.value) + `}`
			configPath := writeConfigFile(t, content)

			app := conga.New[outOfTypeTagsCLI]().
				RegisterDecoder(".json", json.Decode).
				ConfigOptions(conga.ConfigExplicit(configPath)).
				Args([]string{})

			err := app.RunContext(t.Context())

			column := len(`{"`+test.field+`": `) + 1
			wantOrigin := fmt.Sprintf(`config key %q in config file %q, line 1, column %d`, test.field, configPath, column)

			wantRender := test.message + "\n  from: " + wantOrigin
			if test.note != "" {
				wantRender += "\n  note: " + test.note
			}

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, test.message, err.Error())
			assert.Equal(t, []string{wantOrigin}, errlines.Origins(err))
			assert.Equal(t, test.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assertx.NoErrorCause(t, err)
			assert.Equal(t, wantRender, conga.DiagnosticOf(err).Render())
		})
	}
}

type outOfTypeRangeSliceArgCLI struct {
	noopRunner

	Levels conga.OptionalArg[[]int8] `help:"Levels" name:"<levels>" range:"0..10"`
}

type outOfTypeEnumSliceArgCLI struct {
	noopRunner

	Levels conga.OptionalArg[[]int8] `enum:"1,2,3" help:"Levels" name:"<levels>"`
}

type outOfTypeRangeSliceArgDefaultCLI struct {
	noopRunner

	Levels conga.OptionalArg[[]int8] `default:"1,300" help:"Levels" name:"<levels>" range:"0..10"`
}

type outOfTypeEnumSliceArgDefaultCLI struct {
	noopRunner

	Levels conga.OptionalArg[[]int8] `default:"300" enum:"1,2,3" help:"Levels" name:"<levels>"`
}

type outOfTypeRangeArgDefaultCLI struct {
	noopRunner

	Level conga.OptionalArg[int8] `default:"300" help:"Level" name:"<level>" range:"0..10"`
}

type outOfTypeEnumArgDefaultCLI struct {
	noopRunner

	Level conga.OptionalArg[int8] `default:"300" enum:"1,2,3" help:"Level" name:"<level>"`
}

type outOfTypeEnumDefaultCLI struct {
	noopRunner

	Level conga.OptionalFlag[int8] `default:"300" enum:"1,2,3" help:"Level"`
}

type outOfTypeRangeSliceDefaultCLI struct {
	noopRunner

	Levels conga.OptionalFlag[[]int8] `default:"1,300" help:"Levels" range:"0..10"`
}

type outOfTypeEnumSliceDefaultCLI struct {
	noopRunner

	Levels conga.OptionalFlag[[]int8] `default:"300" enum:"1,2,3" help:"Levels"`
}

func TestValidation_OutOfTypePositionalDefersToTheArgumentsTag(t *testing.T) {
	t.Parallel()

	enumNote := "accepted values: 1, 2, 3"

	rangeArgApp := conga.New[outOfTypeRangeArgCLI]().Args([]string{"300"})

	err := rangeArgApp.RunContext(t.Context())

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "value 300 is out of range [0..10] for argument <level>", err.Error())
	assertx.NoErrorCause(t, err)

	enumArgApp := conga.New[outOfTypeEnumArgCLI]().Args([]string{"0x12C"})

	err = enumArgApp.RunContext(t.Context())

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid value "0x12C" for argument <level>`, err.Error())
	assert.Equal(t, enumNote, errlines.Note(err))
	assertx.NoErrorCause(t, err)

	rangeSliceArgApp := conga.New[outOfTypeRangeSliceArgCLI]().Args([]string{"1", "300"})

	err = rangeSliceArgApp.RunContext(t.Context())

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "value 300 is out of range [0..10] for argument <levels>", err.Error())
	assertx.NoErrorCause(t, err)

	enumSliceArgApp := conga.New[outOfTypeEnumSliceArgCLI]().Args([]string{"1", "300"})

	err = enumSliceArgApp.RunContext(t.Context())

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid value "300" for argument <levels>`, err.Error())
	assert.Equal(t, enumNote, errlines.Note(err))
	assertx.NoErrorCause(t, err)
}

func assertOutOfTypeDefault(t *testing.T, err error, message, note string) {
	t.Helper()

	wantRender := message + "\n  from: default value"
	if note != "" {
		wantRender += "\n  note: " + note
	}

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, message, err.Error())
	assert.Equal(t, []string{"default value"}, errlines.Origins(err))
	assert.Equal(t, note, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.NoErrorCause(t, err)
	assert.Equal(t, wantRender, conga.DiagnosticOf(err).Render())
}

func TestValidation_OutOfTypeDefaultDefersToTheFieldsTag(t *testing.T) {
	t.Parallel()

	enumNote := "accepted values: 1, 2, 3"

	t.Run("flag range", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outOfTypeRangeDefaultCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertOutOfTypeDefault(t, err, "value 300 is out of range [0..10] for flag --level", "")
	})

	t.Run("flag enum", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outOfTypeEnumDefaultCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertOutOfTypeDefault(t, err, `invalid value "300" for flag --level`, enumNote)
	})

	t.Run("flag slice range", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outOfTypeRangeSliceDefaultCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertOutOfTypeDefault(t, err, "value 300 is out of range [0..10] for flag --levels", "")
	})

	t.Run("flag slice enum", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outOfTypeEnumSliceDefaultCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertOutOfTypeDefault(t, err, `invalid value "300" for flag --levels`, enumNote)
	})

	t.Run("argument range", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outOfTypeRangeArgDefaultCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertOutOfTypeDefault(t, err, "value 300 is out of range [0..10] for argument <level>", "")
	})

	t.Run("argument enum", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outOfTypeEnumArgDefaultCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertOutOfTypeDefault(t, err, `invalid value "300" for argument <level>`, enumNote)
	})

	t.Run("argument slice range", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outOfTypeRangeSliceArgDefaultCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertOutOfTypeDefault(t, err, "value 300 is out of range [0..10] for argument <levels>", "")
	})

	t.Run("argument slice enum", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outOfTypeEnumSliceArgDefaultCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertOutOfTypeDefault(t, err, `invalid value "300" for argument <levels>`, enumNote)
	})
}

type outOfTypeRegisteredCLI struct {
	noopRunner

	Level conga.OptionalFlag[int8] `help:"Level" range:"0..10"`
}

type outOfTypeUnmarshalerLevel int8

func (l *outOfTypeUnmarshalerLevel) UnmarshalText(text []byte) error {
	parsed, err := strconv.ParseInt(string(text), 10, 8)
	if err != nil {
		return fmt.Errorf("level %q is not a level", text)
	}

	*l = outOfTypeUnmarshalerLevel(parsed)

	return nil
}

type outOfTypeUnmarshalerCLI struct {
	noopRunner

	Level conga.OptionalFlag[outOfTypeUnmarshalerLevel] `help:"Level" range:"0..10"`
}

func TestValidation_OutOfTypeKeepsACustomParsersOwnError(t *testing.T) {
	t.Parallel()

	t.Run("registered parser", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outOfTypeRegisteredCLI]()
		app.RegisterType(func(raw string) (int8, error) { return 0, fmt.Errorf("level %q is too much", raw) })
		app.Args([]string{"--level", "300"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `level "300" is too much for flag --level`, err.Error())
	})

	t.Run("text unmarshaler on a numeric kind", func(t *testing.T) {
		t.Parallel()

		app := conga.New[outOfTypeUnmarshalerCLI]().Args([]string{"--level", "300"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `level "300" is not a level for flag --level`, err.Error())
	})
}

type counterOverflowCLI struct {
	noopRunner

	Verbose conga.Counter `config:"verbose" env:"CONGA_TEST_COUNTER_VERBOSE" help:"Verbosity" short:"v"`
}

type counterOverflowClosedCLI struct {
	noopRunner

	Verbose conga.Counter `config:"verbose" env:"CONGA_TEST_COUNTER_VERBOSE" help:"Verbosity" range:"..5" short:"v"`
}

type counterOverflowOpenCLI struct {
	noopRunner

	Verbose conga.Counter `config:"verbose" env:"CONGA_TEST_COUNTER_VERBOSE" help:"Verbosity" range:"3.." short:"v"`
}

type counterOverflowBothCLI struct {
	noopRunner

	Verbose conga.Counter `config:"verbose" env:"CONGA_TEST_COUNTER_VERBOSE" help:"Verbosity" range:"1..5" short:"v"`
}

// runCounterOverflow runs C with raw as the counter's value from source ("env"
// or "config") and returns the origins its error must name and what the run
// returned.
func runCounterOverflow[C any](t *testing.T, source, raw string) ([]string, error) {
	t.Helper()

	app := conga.New[C]().RegisterDecoder(".json", json.Decode).Args([]string{})

	var origins []string

	if source == "env" {
		t.Setenv("CONGA_TEST_COUNTER_VERBOSE", raw)

		origins = []string{"environment variable CONGA_TEST_COUNTER_VERBOSE"}
	} else {
		configPath := writeConfigFile(t, `{"verbose": "`+raw+`"}`)
		origins = []string{fmt.Sprintf(`config key "verbose" in config file %q, line 1, column 13`, configPath)}

		app.ConfigOptions(conga.ConfigExplicit(configPath))
	}

	err := app.RunContext(t.Context())

	return origins, err
}

type counterOverflowRow struct {
	name    string
	raw     string
	message string
	isRange bool
	noCause bool
}

func runCounterOverflowRows[C any](t *testing.T, source string, rows []counterOverflowRow) {
	t.Helper()

	for _, row := range rows {
		t.Run(source+"/"+row.name, func(t *testing.T) {
			t.Parallel()

			assertCounterOverflowRow[C](t, source, row)
		})
	}
}

func runCounterOverflowRowsSequential[C any](t *testing.T, source string, rows []counterOverflowRow) {
	t.Helper()

	for _, row := range rows {
		t.Run(source+"/"+row.name, func(t *testing.T) {
			assertCounterOverflowRow[C](t, source, row)
		})
	}
}

func assertCounterOverflowRow[C any](t *testing.T, source string, row counterOverflowRow) {
	t.Helper()

	origins, err := runCounterOverflow[C](t, source, row.raw)

	assert.Error(t, err)
	assert.Equal(t, row.message, err.Error())

	if row.isRange {
		assert.IsError(t, err, strconv.ErrRange)
	}

	if row.noCause {
		assertx.NoErrorCause(t, err)
	}

	assertValueErrorSource(t, err, origins)
}

func TestValidation_CounterBeyondIntStatesTheCountInterval(t *testing.T) {
	t.Parallel()

	maxInt := strconv.Itoa(math.MaxInt)
	aboveMaxInt := strconv.FormatUint(uint64(math.MaxInt)+1, 10)

	runCounterOverflowRows[counterOverflowCLI](t, "config", []counterOverflowRow{
		{name: "no range tag", raw: "99999999999999999999", message: "value 99999999999999999999 is out of range [0.." + maxInt + "] for flag --verbose", isRange: true},
		{name: "fits 64 bits but not an int", raw: aboveMaxInt, message: "value " + aboveMaxInt + " is out of range [0.." + maxInt + "] for flag --verbose"},
		{name: "negative keeps its wording", raw: "-1", message: `invalid unsigned integer value "-1" for flag --verbose`},
	})
	runCounterOverflowRows[counterOverflowClosedCLI](t, "config", []counterOverflowRow{
		{name: "max-only tag", raw: "99999999999999999999", message: "value 99999999999999999999 is out of range [0..5] for flag --verbose", noCause: true},
	})
	runCounterOverflowRows[counterOverflowOpenCLI](t, "config", []counterOverflowRow{
		{name: "min-only tag", raw: "99999999999999999999", message: "value 99999999999999999999 is out of range [3.." + maxInt + "] for flag --verbose", noCause: true},
	})
	runCounterOverflowRows[counterOverflowBothCLI](t, "config", []counterOverflowRow{
		{name: "two-sided tag", raw: "99999999999999999999", message: "value 99999999999999999999 is out of range [1..5] for flag --verbose", noCause: true},
	})
}

//nolint:paralleltest // t.Setenv cannot be used with t.Parallel
func TestValidation_CounterBeyondIntStatesTheCountInterval_Sequential(t *testing.T) {
	maxInt := strconv.Itoa(math.MaxInt)
	aboveMaxInt := strconv.FormatUint(uint64(math.MaxInt)+1, 10)

	runCounterOverflowRowsSequential[counterOverflowCLI](t, "env", []counterOverflowRow{
		{name: "no range tag", raw: "99999999999999999999", message: "value 99999999999999999999 is out of range [0.." + maxInt + "] for flag --verbose", isRange: true},
		{name: "fits 64 bits but not an int", raw: aboveMaxInt, message: "value " + aboveMaxInt + " is out of range [0.." + maxInt + "] for flag --verbose"},
		{name: "negative keeps its wording", raw: "-1", message: `invalid unsigned integer value "-1" for flag --verbose`},
	})
	runCounterOverflowRowsSequential[counterOverflowClosedCLI](t, "env", []counterOverflowRow{
		{name: "max-only tag", raw: "99999999999999999999", message: "value 99999999999999999999 is out of range [0..5] for flag --verbose", noCause: true},
	})
	runCounterOverflowRowsSequential[counterOverflowOpenCLI](t, "env", []counterOverflowRow{
		{name: "min-only tag", raw: "99999999999999999999", message: "value 99999999999999999999 is out of range [3.." + maxInt + "] for flag --verbose", noCause: true},
	})
	runCounterOverflowRowsSequential[counterOverflowBothCLI](t, "env", []counterOverflowRow{
		{name: "two-sided tag", raw: "99999999999999999999", message: "value 99999999999999999999 is out of range [1..5] for flag --verbose", noCause: true},
	})
}

type durationValueCLI struct {
	noopRunner

	Wait conga.OptionalFlag[time.Duration] `help:"Wait"`
}

func TestValidation_DurationOverflowNamesTheLimit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		value   string
		message string
		note    string
	}{
		{name: "positive", value: "9999999999h", message: `value "9999999999h" is out of range for flag --wait`, note: "max 2562047h47m16.854775807s"},
		{name: "negative", value: "-9999999999h", message: `value "-9999999999h" is out of range for flag --wait`, note: "min -2562047h47m16.854775808s"},
		{name: "several components", value: "9999999999h30m", message: `value "9999999999h30m" is out of range for flag --wait`, note: "max 2562047h47m16.854775807s"},
		{name: "unit error keeps the accepted units", value: "1x", message: `invalid duration "1x" for flag --wait`, note: "accepted units: ns, us (or µs), ms, s, m, h"},
		{name: "unknown unit wins over an overflowing number", value: "99999999999999999999x", message: `invalid duration "99999999999999999999x" for flag --wait`, note: "accepted units: ns, us (or µs), ms, s, m, h"},
		{name: "missing unit", value: "30", message: `invalid duration "30" for flag --wait`, note: "accepted units: ns, us (or µs), ms, s, m, h"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[durationValueCLI]().Args([]string{"--wait=" + test.value})

			err := app.RunContext(t.Context())

			assert.Error(t, err)
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, test.message, err.Error())
			assert.Equal(t, test.note, errlines.Note(err))
		})
	}
}

func TestValidation_DurationOverflowUnwrapsToRangeError(t *testing.T) {
	t.Parallel()

	overflowApp := conga.New[durationValueCLI]().Args([]string{"--wait", "9999999999h"})

	err := overflowApp.RunContext(t.Context())

	assert.IsError(t, err, strconv.ErrRange)

	unitApp := conga.New[durationValueCLI]().Args([]string{"--wait", "1x"})

	err = unitApp.RunContext(t.Context())

	assert.NotIsError(t, err, strconv.ErrRange)
}

type byteSizeOverflowBoundCLI struct {
	noopRunner

	Size conga.OptionalFlag[conga.ByteSize] `help:"Size" range:"0..99999999PB"`
}

type byteSizeSyntaxBoundCLI struct {
	noopRunner

	Size conga.OptionalFlag[conga.ByteSize] `help:"Size" range:"5XB..1GiB"`
}

type durationOverflowBoundCLI struct {
	noopRunner

	Wait conga.OptionalFlag[time.Duration] `help:"Wait" range:"0..9999999999h"`
}

type durationUnderflowBoundCLI struct {
	noopRunner

	Wait conga.OptionalFlag[time.Duration] `help:"Wait" range:"-9999999999h..0"`
}

type durationUnitBoundCLI struct {
	noopRunner

	Wait conga.OptionalFlag[time.Duration] `help:"Wait" range:"1x..1h"`
}

type narrowIntBoundCLI struct {
	noopRunner

	Level conga.OptionalFlag[int8] `help:"Level" range:"0..300"`
}

type namedPortBoundCLI struct {
	noopRunner

	Port conga.OptionalFlag[outOfTypePort] `help:"Port" range:"0..70000"`
}

type namedPortEnumCLI struct {
	noopRunner

	Port conga.OptionalFlag[outOfTypePort] `enum:"1,70000" help:"Port"`
}

type unsignedNegativeBoundCLI struct {
	noopRunner

	Port conga.OptionalFlag[uint16] `help:"Port" range:"-1..5"`
}

type lenOverflowBoundCLI struct {
	noopRunner

	Names conga.OptionalFlag[[]string] `help:"Names" len:"0..99999999999999999999"`
}

func assertRangeBoundError(t *testing.T, err error, message, note string, isRange bool) {
	t.Helper()

	assert.Error(t, err)
	assert.Equal(t, message, err.Error())
	assert.Equal(t, note, errlines.Note(err))
	assert.Equal(t, isRange, errors.Is(err, strconv.ErrRange))
}

func TestValidation_RangeBoundErrorsNameTheLimitThroughSchemaBuild(t *testing.T) {
	t.Parallel()

	t.Run("byte size overflow", func(t *testing.T) {
		t.Parallel()

		app := conga.New[byteSizeOverflowBoundCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertRangeBoundError(t, err, `struct byteSizeOverflowBoundCLI field Size: byte size max bound "99999999PB" is out of range`, "max 9223372036854775807B (under 8EiB)", true)
	})

	t.Run("byte size syntax", func(t *testing.T) {
		t.Parallel()

		app := conga.New[byteSizeSyntaxBoundCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertRangeBoundError(t, err, `struct byteSizeSyntaxBoundCLI field Size: invalid byte size min bound "5XB"`, "accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB", false)
	})

	t.Run("duration overflow", func(t *testing.T) {
		t.Parallel()

		app := conga.New[durationOverflowBoundCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertRangeBoundError(t, err, `struct durationOverflowBoundCLI field Wait: duration max bound "9999999999h" is out of range`, "max 2562047h47m16.854775807s", true)
	})

	t.Run("duration underflow", func(t *testing.T) {
		t.Parallel()

		app := conga.New[durationUnderflowBoundCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertRangeBoundError(t, err, `struct durationUnderflowBoundCLI field Wait: duration min bound "-9999999999h" is out of range`, "min -2562047h47m16.854775808s", true)
	})

	t.Run("duration unit", func(t *testing.T) {
		t.Parallel()

		app := conga.New[durationUnitBoundCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertRangeBoundError(t, err, `struct durationUnitBoundCLI field Wait: invalid duration min bound "1x"`, "", false)
	})

	t.Run("integer wider than the field", func(t *testing.T) {
		t.Parallel()

		app := conga.New[narrowIntBoundCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertRangeBoundError(t, err, `struct narrowIntBoundCLI field Level: range max bound "300" is out of range for int8`, "", true)
	})

	t.Run("named type reports its basic type", func(t *testing.T) {
		t.Parallel()

		app := conga.New[namedPortBoundCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertRangeBoundError(t, err, `struct namedPortBoundCLI field Port: range max bound "70000" is out of range for uint16`, "", true)
	})

	t.Run("named type enum reports its basic type", func(t *testing.T) {
		t.Parallel()

		app := conga.New[namedPortEnumCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertRangeBoundError(t, err, `struct namedPortEnumCLI field Port: enum value "70000" is out of range for uint16`, "", true)
	})

	t.Run("negative unsigned bound", func(t *testing.T) {
		t.Parallel()

		app := conga.New[unsignedNegativeBoundCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertRangeBoundError(t, err, `struct unsignedNegativeBoundCLI field Port: range min bound "-1" is not a valid uint16`, "", false)
	})

	t.Run("len beyond int", func(t *testing.T) {
		t.Parallel()

		app := conga.New[lenOverflowBoundCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertRangeBoundError(t, err, `struct lenOverflowBoundCLI field Names: len max bound "99999999999999999999" is out of range for int`, "", true)
	})
}

func TestItemCountBounds_SlicesAndMaps(t *testing.T) {
	t.Parallel()

	t.Run("slices", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Exact1 conga.OptionalFlag[[]string] `items:"1"   name:"exact1"`
			Exact2 conga.OptionalFlag[[]string] `items:"2"   name:"exact2"`
			Min1   conga.OptionalFlag[[]string] `items:"1.." name:"min1"`
			Min2   conga.OptionalFlag[[]string] `items:"2.." name:"min2"`
			Max1   conga.OptionalFlag[[]string] `items:"..1" name:"max1"`
			Max2   conga.OptionalFlag[[]string] `items:"..2" name:"max2"`
		}

		cases := []struct {
			name    string
			flag    string
			value   string
			wantErr string // "" when the count satisfies the bound
		}{
			{name: "exact1 satisfied", flag: "exact1", value: "a"},
			{name: "exact1 violated", flag: "exact1", value: "a,b", wantErr: `item count 2 must be exactly 1 for flag --exact1`},
			{name: "exact2 satisfied", flag: "exact2", value: "a,b"},
			{name: "exact2 violated low", flag: "exact2", value: "a", wantErr: `item count 1 must be exactly 2 for flag --exact2`},
			{name: "exact2 violated high", flag: "exact2", value: "a,b,c", wantErr: `item count 3 must be exactly 2 for flag --exact2`},
			{name: "min1 satisfied", flag: "min1", value: "a"},
			{name: "min1 satisfied more", flag: "min1", value: "a,b"},
			{name: "min2 satisfied", flag: "min2", value: "a,b"},
			{name: "min2 violated", flag: "min2", value: "a", wantErr: `item count 1 must be >= 2 for flag --min2`},
			{name: "max1 satisfied", flag: "max1", value: "a"},
			{name: "max1 violated", flag: "max1", value: "a,b", wantErr: `item count 2 must be <= 1 for flag --max1`},
			{name: "max2 satisfied", flag: "max2", value: "a,b"},
			{name: "max2 violated", flag: "max2", value: "a,b,c", wantErr: `item count 3 must be <= 2 for flag --max2`},
		}

		for _, testCase := range cases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				app := conga.New[CLI]().Args([]string{"--" + testCase.flag, testCase.value})
				err := app.RunContext(t.Context())

				if testCase.wantErr == "" {
					assert.NoError(t, err)

					return
				}

				assert.Error(t, err)
				assert.Equal(t, testCase.wantErr, err.Error())
				assertx.ErrorAs[*conga.UsageError](t, err)
				assert.Equal(t, 2, app.ExitCode(err))
			})
		}
	})

	t.Run("maps", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Exact1 conga.OptionalFlag[map[string]string] `items:"1"   name:"exact1"`
			Exact2 conga.OptionalFlag[map[string]string] `items:"2"   name:"exact2"`
			Min1   conga.OptionalFlag[map[string]string] `items:"1.." name:"min1"`
			Min2   conga.OptionalFlag[map[string]string] `items:"2.." name:"min2"`
			Max1   conga.OptionalFlag[map[string]string] `items:"..1" name:"max1"`
			Max2   conga.OptionalFlag[map[string]string] `items:"..2" name:"max2"`
		}

		cases := []struct {
			name    string
			flag    string
			value   string
			wantErr string
		}{
			{name: "exact1 satisfied", flag: "exact1", value: "a=1"},
			{name: "exact1 violated", flag: "exact1", value: "a=1,b=2", wantErr: `item count 2 must be exactly 1 for flag --exact1`},
			{name: "exact2 satisfied", flag: "exact2", value: "a=1,b=2"},
			{name: "exact2 violated low", flag: "exact2", value: "a=1", wantErr: `item count 1 must be exactly 2 for flag --exact2`},
			{name: "exact2 violated high", flag: "exact2", value: "a=1,b=2,c=3", wantErr: `item count 3 must be exactly 2 for flag --exact2`},
			{name: "min1 satisfied", flag: "min1", value: "a=1"},
			{name: "min1 satisfied more", flag: "min1", value: "a=1,b=2"},
			{name: "min2 satisfied", flag: "min2", value: "a=1,b=2"},
			{name: "min2 violated", flag: "min2", value: "a=1", wantErr: `item count 1 must be >= 2 for flag --min2`},
			{name: "max1 satisfied", flag: "max1", value: "a=1"},
			{name: "max1 violated", flag: "max1", value: "a=1,b=2", wantErr: `item count 2 must be <= 1 for flag --max1`},
			{name: "max2 satisfied", flag: "max2", value: "a=1,b=2"},
			{name: "max2 violated", flag: "max2", value: "a=1,b=2,c=3", wantErr: `item count 3 must be <= 2 for flag --max2`},
		}

		for _, testCase := range cases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				app := conga.New[CLI]().Args([]string{"--" + testCase.flag, testCase.value})
				err := app.RunContext(t.Context())

				if testCase.wantErr == "" {
					assert.NoError(t, err)

					return
				}

				assert.Error(t, err)
				assert.Equal(t, testCase.wantErr, err.Error())
				assertx.ErrorAs[*conga.UsageError](t, err)
				assert.Equal(t, 2, app.ExitCode(err))
			})
		}
	})
}
