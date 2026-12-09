package conga_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/hcl"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/decoder/yaml"
	"github.com/conga-sh/conga/internal/errlines"
)

var (
	// Offset, local, date, and time values in TOML and YAML, bound to
	// time.Time and string flags.
	//go:embed testdata/fixtures/decoded_datetimes.toml
	fixtureDecodedDatetimesTOML []byte

	//go:embed testdata/fixtures/decoded_datetimes.yaml
	fixtureDecodedDatetimesYAML []byte

	//go:embed testdata/fixtures/decoded_integers.json
	fixtureDecodedIntegers []byte
)

type decodedIntegersCLI struct {
	noopRunner

	MillionInt    conga.OptionalFlag[int]    `name:"million-int"`
	MillionInt64  conga.OptionalFlag[int64]  `name:"million-int64"`
	MillionUint64 conga.OptionalFlag[uint64] `name:"million-uint64"`
	ExactInt      conga.OptionalFlag[int]    `name:"exact-int"`
	ExactInt64    conga.OptionalFlag[int64]  `name:"exact-int64"`
	ExactUint64   conga.OptionalFlag[uint64] `name:"exact-uint64"`
	MaxUint64     conga.OptionalFlag[uint64] `name:"max-uint64"`
}

type decodedDatetimesCLI struct {
	noopRunner

	When      conga.OptionalFlag[time.Time] `name:"when"`
	WhenText  conga.OptionalFlag[string]    `name:"when-text"`
	LocalText conga.OptionalFlag[string]    `name:"local-text"`
	DateText  conga.OptionalFlag[string]    `name:"date-text"`
	TimeText  conga.OptionalFlag[string]    `name:"time-text"`
}

type decodedWhenCLI struct {
	noopRunner

	When conga.OptionalFlag[time.Time] `name:"when"`
}

type decodedCountCLI struct {
	noopRunner

	Count conga.OptionalFlag[string] `name:"count"`
}

func TestConfigValues_JSONIntegersBindExactly(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "config.json", fixtureDecodedIntegers)
	cli := new(decodedIntegersCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 1000000, cli.MillionInt.Get())
	assert.Equal(t, int64(1000000), cli.MillionInt64.Get())
	assert.Equal(t, uint64(1000000), cli.MillionUint64.Get())
	assert.Equal(t, 9007199254740993, cli.ExactInt.Get())
	assert.Equal(t, int64(9007199254740993), cli.ExactInt64.Get())
	assert.Equal(t, uint64(9007199254740993), cli.ExactUint64.Get())
	assert.Equal(t, uint64(18446744073709551615), cli.MaxUint64.Get())
}

func TestConfigValues_JSONIntegerBeyond64BitsBindsAsText(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "config.json", []byte(`{"count": 18446744073709551616}`))
	cli := new(decodedCountCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, conga.SourceConfig, cli.Count.Source())
	assert.Equal(t, "18446744073709551616", cli.Count.Get())
}

func TestConfigValues_YAMLIntegerBeyond64BitsBindsAsText(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "config.yaml", []byte("count: 999999999999999999999999999999\n"))
	cli := new(decodedCountCLI)
	app := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, conga.SourceConfig, cli.Count.Source())
	assert.Equal(t, "999999999999999999999999999999", cli.Count.Get())
}

func TestConfigValues_JSONNumberBeyondFloat64BindsAsText(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "config.json", []byte(`{"count": 1e500}`))
	cli := new(decodedCountCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "1e500", cli.Count.Get())
}

func TestConfigValues_JSONTrailingZeroNumberKeepsItsSpelling(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "config.json", []byte(`{"count": 1.10}`))
	cli := new(decodedCountCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "1.10", cli.Count.Get())
}

type decodedNumericCLI struct {
	noopRunner

	Int     conga.OptionalFlag[int]     `name:"i"`
	Float64 conga.OptionalFlag[float64] `name:"f"`
}

func TestConfigValues_NumericLiteralsAreParsedAsText(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		file      string
		content   string
		message   string
		key       string
		note      string
		wantFlagI int
	}{
		{"json fraction for int", "config.json", `{"i": 8080.0}`, `invalid integer value "8080.0" for flag --i`, "i", "", 0},
		{"json exponent for int", "config.json", `{"i": 1e3}`, `invalid integer value "1e3" for flag --i`, "i", "", 0},
		{"json beyond float64 for int", "config.json", `{"i": 1e500}`, `invalid integer value "1e500" for flag --i`, "i", "", 0},
		{"json beyond int64 for int", "config.json", `{"i": 99999999999999999999}`, `value 99999999999999999999 is out of range [-9223372036854775808..9223372036854775807] for flag --i`, "i", "", 0},
		{"json beyond float64 for float", "config.json", `{"f": 1e500}`, `value "1e500" is out of range for float64 for flag --f`, "f", "", 0},
		{"yaml leading zero for int", "config.yaml", "i: 02\n", `invalid integer value "02" for flag --i`, "i", "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", 0},
		{"yaml octal for int", "config.yaml", "i: 0755\n", `invalid integer value "0755" for flag --i`, "i", "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", 0},
		{"yaml underscore for int", "config.yaml", "i: 1_000\n", `invalid integer value "1_000" for flag --i`, "i", "", 0},
		{"yaml inf for float", "config.yaml", "f: .inf\n", `invalid float value ".inf" for flag --f`, "f", "", 0},
		{"yaml hex for int", "config.yaml", "i: 0x1F\n", "", "i", "", 31},
		{"yaml explicit octal for int", "config.yaml", "i: 0o17\n", "", "i", "", 15},
		{"yaml plus sign for int", "config.yaml", "i: +12\n", "", "i", "", 12},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, testCase.file, []byte(testCase.content))
			cli := new(decodedNumericCLI)
			app := conga.New(cli).
				RegisterDecoder(".json", json.Decode).
				RegisterDecoder(".yaml", yaml.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{})

			err := app.Run()

			if testCase.message == "" {
				assert.NoError(t, err)
				assert.Equal(t, testCase.wantFlagI, cli.Int.Get())

				return
			}

			assertNotUsageError(t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, []string{fmt.Sprintf(`config key %q in config file %q`, testCase.key, cfgPath)}, errlines.Origins(err))
			assert.Equal(t, testCase.note, errlines.Note(err))
		})
	}
}

func TestConfigValues_HCLIntegerBeyond64BitsRejected(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "config.hcl", []byte("count = 999999999999999999999999999999\n"))
	cli := new(decodedCountCLI)
	app := conga.New(cli).
		RegisterDecoder(".hcl", hcl.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assertNotUsageError(t, err)
	assert.Equal(t, fmt.Sprintf(`cannot parse config file %q: line 1, column 1: attribute "count": number 999999999999999999999999999999 out of range`, cfgPath), err.Error())
	assert.Equal(t, conga.SourceNone, cli.Count.Source())
	assert.Equal(t, "", cli.Count.Get())
}

func TestConfigValues_YAMLTagRejected(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "config.yaml", []byte("password: !secret db\n"))
	app := conga.New[decodedCountCLI]().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assertNotUsageError(t, err)
	assert.Equal(t, fmt.Sprintf(`cannot parse config file %q: line 1, column 11: YAML tag "!secret" is not supported`, cfgPath), err.Error())
	assert.Equal(t, "values are read as written, without resolving tags", conga.DiagnosticOf(err).Note())
	assert.Equal(t, "", conga.DiagnosticOf(err).Hint())
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestConfigValues_HCLNumberObjectKeyRejected(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "config.hcl", []byte("labels = { 1.10 = \"x\" }\n"))
	app := conga.New[decodedCountCLI]().
		RegisterDecoder(".hcl", hcl.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assertNotUsageError(t, err)
	assert.Equal(t, fmt.Sprintf(`cannot parse config file %q: line 1, column 12: object key 1.10 must be a name or a quoted string`, cfgPath), err.Error())
	assert.Equal(t, `HCL turns a key that is not a string into text in its own format, which can change it (1.10 becomes "1.1")`, conga.DiagnosticOf(err).Note())
	assert.Equal(t, "", conga.DiagnosticOf(err).Hint())
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestConfigValues_TOMLDatetimesBind(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "config.toml", fixtureDecodedDatetimesTOML)
	cli := new(decodedDatetimesCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, time.Date(1979, 5, 27, 7, 32, 0, 0, time.UTC), cli.When.Get().UTC())
	assert.Equal(t, "1979-05-27T07:32:00-07:00", cli.WhenText.Get())
	assert.Equal(t, "1979-05-27T07:32:00", cli.LocalText.Get())
	assert.Equal(t, "1979-05-27", cli.DateText.Get())
	assert.Equal(t, "07:32:00", cli.TimeText.Get())
}

func TestConfigValues_TOMLLocalDatetimeRejectedForTime(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "config.toml", []byte("when = 1979-05-27T07:32:00\n"))
	cli := new(decodedWhenCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assertNotUsageError(t, err)
	assert.Equal(t, `invalid time "1979-05-27T07:32:00" for flag --when`, err.Error())
	assert.Equal(t, `expected RFC 3339, e.g. 2006-01-02T15:04:05Z`, errlines.Note(err))
	assert.Contains(t, conga.DiagnosticOf(err).Render(), `from: config key "when"`)
	assert.Equal(t, conga.SourceNone, cli.When.Source())
	assert.True(t, cli.When.Get().IsZero())
}

func TestConfigValues_TOMLLocalDateRejectedForTime(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "config.toml", []byte("when = 1979-05-27\n"))
	cli := new(decodedWhenCLI)
	app := conga.New(cli).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assertNotUsageError(t, err)
	assert.Equal(t, `invalid time "1979-05-27" for flag --when`, err.Error())
	assert.Equal(t, `expected RFC 3339, e.g. 2006-01-02T15:04:05Z`, errlines.Note(err))
	assert.Contains(t, conga.DiagnosticOf(err).Render(), `from: config key "when"`)
	assert.Equal(t, conga.SourceNone, cli.When.Source())
	assert.True(t, cli.When.Get().IsZero())
}

func TestConfigValues_YAMLTimestampsBind(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "config.yaml", fixtureDecodedDatetimesYAML)
	cli := new(decodedDatetimesCLI)
	app := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, time.Date(1979, 5, 27, 7, 32, 0, 0, time.UTC), cli.When.Get().UTC())
	assert.Equal(t, "1979-05-27T07:32:00-07:00", cli.WhenText.Get())
}

func writeConfigFixture(t *testing.T, name string, content []byte) string {
	t.Helper()

	cfgPath := filepath.Join(t.TempDir(), name)
	assert.NoError(t, os.WriteFile(cfgPath, content, 0o600))

	return cfgPath
}
