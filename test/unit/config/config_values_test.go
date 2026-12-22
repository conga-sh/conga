package config_test

import (
	"bytes"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder"
	"github.com/conga-sh/conga/decoder/hcl"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/decoder/yaml"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/network"
)

var (
	// Offset, local, date, and time values in TOML and YAML, bound to
	// time.Time and string flags.
	//go:embed testdata/fixtures/decoded_datetimes.yaml
	fixtureDecodedDatetimesYAML []byte

	//go:embed testdata/fixtures/decoded_integers.json
	fixtureDecodedIntegers []byte

	// Golden --why reports whose config paths stay filename-only across formats.
	//go:embed testdata/why/positions_report_json.golden
	goldenWhyPositionsReportJSON string

	//go:embed testdata/why/positions_report_toml_json.golden
	goldenWhyPositionsReportTOMLJSON string

	//go:embed testdata/why/positions_shop_hcl_text.golden
	goldenWhyPositionsShopHCLText string

	//go:embed testdata/why/positions_shop_json_text.golden
	goldenWhyPositionsShopJSONText string

	//go:embed testdata/why/positions_shop_toml_text.golden
	goldenWhyPositionsShopTOMLText string

	//go:embed testdata/why/positions_shop_yaml_text.golden
	goldenWhyPositionsShopYAMLText string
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

func TestConfigValues_JSONNumberForTextFails(t *testing.T) {
	t.Parallel()

	// JSON numbers arrive typed (KindNumber) and are rejected on a text field,
	// exact literals included.
	testCases := []struct {
		name    string
		content string
	}{
		{"beyond uint64", `{"count": 18446744073709551616}`},
		{"beyond float64", `{"count": 1e500}`},
		{"trailing zero", `{"count": 1.10}`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, "config.json", []byte(testCase.content))
			app := conga.New[decodedCountCLI]().
				RegisterDecoder(".json", json.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{})

			err := app.Run()

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `invalid string value for flag --count`, err.Error())
			assert.Equal(t, "got a number", errlines.Note(err))
			assert.Equal(t, "quote the value", errlines.Hint(err))
			assert.Equal(t, []string{fmt.Sprintf(`config key "count" in config file %q, line 1, column 11`, cfgPath)}, errlines.Origins(err))
			assert.Equal(t, 1, app.ExitCode(err))
		})
	}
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

func TestConfigValues_JSONBoolForTextFails(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "config.json", []byte(`{"count": true}`))
	app := conga.New[decodedCountCLI]().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid string value for flag --count`, err.Error())
	assert.Equal(t, "got a boolean", errlines.Note(err))
	assert.Equal(t, "quote the value", errlines.Hint(err))
	assert.Equal(t, []string{fmt.Sprintf(`config key "count" in config file %q, line 1, column 11`, cfgPath)}, errlines.Origins(err))
	assert.Equal(t, 1, app.ExitCode(err))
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
		line      string
		wantFlagI int
	}{
		{"json fraction for int", "config.json", `{"i": 8080.0}`, `invalid integer value "8080.0" for flag --i`, "i", "", ", line 1, column 7", 0},
		{"json exponent for int", "config.json", `{"i": 1e3}`, `invalid integer value "1e3" for flag --i`, "i", "", ", line 1, column 7", 0},
		{"json beyond float64 for int", "config.json", `{"i": 1e500}`, `invalid integer value "1e500" for flag --i`, "i", "", ", line 1, column 7", 0},
		{"json beyond int64 for int", "config.json", `{"i": 99999999999999999999}`, `value 99999999999999999999 is out of range [-9223372036854775808..9223372036854775807] for flag --i`, "i", "", ", line 1, column 7", 0},
		{"json beyond float64 for float", "config.json", `{"f": 1e500}`, `value "1e500" is out of range for float64 for flag --f`, "f", "", ", line 1, column 7", 0},
		{"yaml leading zero for int", "config.yaml", "i: 02\n", `invalid integer value "02" for flag --i`, "i", "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", ", line 1, column 4", 0},
		{"yaml octal for int", "config.yaml", "i: 0755\n", `invalid integer value "0755" for flag --i`, "i", "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", ", line 1, column 4", 0},
		{"yaml underscore for int", "config.yaml", "i: 1_000\n", `invalid integer value "1_000" for flag --i`, "i", "", ", line 1, column 4", 0},
		{"yaml inf for float", "config.yaml", "f: .inf\n", `invalid float value ".inf" for flag --f`, "f", "", ", line 1, column 4", 0},
		{"yaml hex for int", "config.yaml", "i: 0x1F\n", "", "i", "", ", line 1, column 4", 31},
		{"yaml explicit octal for int", "config.yaml", "i: 0o17\n", "", "i", "", ", line 1, column 4", 15},
		{"yaml plus sign for int", "config.yaml", "i: +12\n", "", "i", "", ", line 1, column 4", 12},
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

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, []string{fmt.Sprintf(`config key %q in config file %q%s`, testCase.key, cfgPath, testCase.line)}, errlines.Origins(err))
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

	assertx.NotErrorAs[*conga.UsageError](t, err)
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

	assertx.NotErrorAs[*conga.UsageError](t, err)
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

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, fmt.Sprintf(`cannot parse config file %q: line 1, column 12: object key 1.10 must be a name or a quoted string`, cfgPath), err.Error())
	assert.Equal(t, `HCL turns a key that is not a string into text in its own format, which can change it (1.10 becomes "1.1")`, conga.DiagnosticOf(err).Note())
	assert.Equal(t, "", conga.DiagnosticOf(err).Hint())
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestConfigValues_TOMLDatetimeRejectedForTime(t *testing.T) {
	t.Parallel()

	// Every TOML datetime is rejected for a time.Time field with the note
	// that names the cause, and the hint gives the RFC 3339 quoting that fixes
	// it.
	testCases := []struct {
		name    string
		content string
	}{
		{"offset datetime", "when = 1979-05-27T07:32:00Z\n"},
		{"local datetime", "when = 1979-05-27T07:32:00\n"},
		{"local date", "when = 1979-05-27\n"},
		{"local time", "when = 07:32:00\n"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, "config.toml", []byte(testCase.content))
			app := conga.New[decodedWhenCLI]().
				RegisterDecoder(".toml", toml.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{})

			err := app.Run()

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `invalid time value for flag --when`, err.Error())
			assert.Equal(t, "got a date or time, but this setting takes a string", errlines.Note(err))
			assert.Equal(t, `quote an RFC 3339 time, e.g. "2006-01-02T15:04:05Z"`, errlines.Hint(err))
			assert.Equal(t, []string{fmt.Sprintf(`config key "when" in config file %q`, cfgPath)}, errlines.Origins(err))
			assert.Equal(t, 1, app.ExitCode(err))
		})
	}
}

func TestConfigValues_TOMLNumberRejectedForTime(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "config.toml", []byte("when = 5\n"))
	app := conga.New[decodedWhenCLI]().
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid time value for flag --when`, err.Error())
	assert.Equal(t, "got an integer, but this setting takes a string", errlines.Note(err))
	assert.Equal(t, `quote an RFC 3339 time, e.g. "2006-01-02T15:04:05Z"`, errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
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

type positionCLI struct {
	noopRunner

	Port conga.OptionalFlag[int]
	Name conga.OptionalFlag[string]
}

func runPositionApp(t *testing.T, name, content string) (string, *conga.App[positionCLI], error) {
	t.Helper()

	cfgPath := writeConfigFixture(t, name, []byte(content))
	app := conga.New[positionCLI]().
		Name("shop").
		RegisterDecoder(".json", json.Decode).
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".hcl", hcl.Decode).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	return cfgPath, app, err
}

func TestConfigPositions_FirstBadKeyInFileOrder(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		content string
		message string
		line    string
	}{
		{"shop.json", "{\"zeta\": 1,\n \"alpha\": 2}", `unknown key "zeta" in command "shop"`, ", line 1, column 2"},
		{"shop.yaml", "zeta: 1\nalpha: 2\n", `unknown key "zeta" in command "shop"`, ", line 1, column 1"},
		{"shop.hcl", "zeta = 1\nalpha = 2\n", `unknown key "zeta" in command "shop"`, ", line 1, column 1"},
		{"shop.toml", "zeta = 1\nalpha = 2\n", `unknown key "alpha" in command "shop"`, ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath, app, err := runPositionApp(t, testCase.name, testCase.content)

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, []string{fmt.Sprintf("config file %q%s", cfgPath, testCase.line)}, errlines.Origins(err))
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, "", app.UsageBlock(err))
		})
	}
}

func TestConfigPositions_ValueErrorNamesTheValueInEveryFormat(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		content string
		line    string
	}{
		{"shop.json", `{"port": [1]}`, ", line 1, column 10"},
		{"shop.yaml", "port: [1]\n", ", line 1, column 7"},
		{"shop.hcl", "port = [1]\n", ", line 1, column 8"},
		{"shop.toml", "port = [1]\n", ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath, app, err := runPositionApp(t, testCase.name, testCase.content)

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `invalid integer value for flag --port`, err.Error())
			assert.Equal(t, "got a list", errlines.Note(err))
			assert.Equal(t, []string{fmt.Sprintf(`config key "port" in config file %q%s`, cfgPath, testCase.line)}, errlines.Origins(err))
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, "", app.UsageBlock(err))
		})
	}
}

func TestConfigPositions_CoercionErrorNamesTheValue(t *testing.T) {
	t.Parallel()

	cfgPath, app, err := runPositionApp(t, "shop.yaml", "name: shop\nport: abc\n")

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid integer value "abc" for flag --port`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config key "port" in config file %q, line 2, column 7`, cfgPath)}, errlines.Origins(err))
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, "", app.UsageBlock(err))
}

func TestConfigPositions_TOMLNumbersBindAsExactText(t *testing.T) {
	t.Parallel()

	testCases := map[string]int{
		"port = 8080.0\n": 8080,
		"port = 1e3\n":    1000,
		"port = 8080\n":   8080,
	}

	for content, want := range testCases {
		cfgPath := writeConfigFixture(t, "shop.toml", []byte(content))
		cli := new(positionCLI)
		app := conga.New(cli).
			Name("shop").
			RegisterDecoder(".toml", toml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err, content)
		assert.Equal(t, want, cli.Port.Get(), content)
	}
}

func TestConfigPositions_YAMLAliasAndMergePointAtTheirUsageSite(t *testing.T) {
	t.Parallel()

	t.Run("a value under an alias names the alias", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeConfigFixture(t, "shop.yaml", []byte("tags: &n [1, 2]\ndeploy: {replicas: *n}\n"))
		app := conga.New[valueShapeCLI]().
			Name("shop").
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{"status"})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid integer value for flag --replicas`, err.Error())
		assert.Equal(t, "got a list", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, []string{fmt.Sprintf(`config key "deploy.replicas" in config file %q, line 2, column 20`, cfgPath)}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", app.UsageBlock(err))
	})

	t.Run("a map entry under an alias names the alias", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeConfigFixture(t, "shop.yaml", []byte("labels: &l\n  a: x\nlimits: *l\n"))
		app := conga.New[valueShapeCLI]().
			Name("shop").
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{"status"})

		err := app.Run()

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `value for key "a": invalid integer value "x" for flag --limits`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf(`config key "limits" in config file %q, line 3, column 9`, cfgPath)}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", app.UsageBlock(err))
	})

	t.Run("a merged map entry names the merge key", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeConfigFixture(t, "shop.yaml", []byte("labels: &l\n  a: x\nlimits:\n  <<: *l\n  b: 2\n"))
		app := conga.New[valueShapeCLI]().
			Name("shop").
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{"status"})

		err := app.Run()

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `value for key "a": invalid integer value "x" for flag --limits`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf(`config key "limits" in config file %q, line 4, column 3`, cfgPath)}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, "", app.UsageBlock(err))
	})
}

type positionMapGroupCLI struct {
	noopRunner

	Labels conga.OptionalFlag[map[string]int] `name:"labels" xor:"target"`
	Target conga.OptionalFlag[string]         `name:"target" xor:"target"`
}

func TestConfigPositions_MapErrorsKeepOnlyASharedPosition(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		content string
		line    string
	}{
		{"one entry", "labels:\n  a: 1\n", ", line 2, column 6"},
		{"entries on different lines", "labels:\n  a: 1\n  b: 2\n", ""},
		{"entries from one merge", "labels:\n  <<: {a: 1, b: 2}\n", ", line 2, column 3"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, "shop.yaml", []byte(testCase.content))
			app := conga.New[positionMapGroupCLI]().
				RegisterDecoder(".yaml", yaml.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{"--target", "prod"})

			err := app.Run()

			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, "flags --labels and --target are mutually exclusive", err.Error())
			assert.Equal(t, "Usage:\n  app [flags]\n\nRun 'app --help' for more information.", app.UsageBlock(err))
			assert.Equal(t, []string{fmt.Sprintf(`--labels: config key "labels" in config file %q%s`, cfgPath, testCase.line)}, errlines.Origins(err))
			assert.Equal(t, 2, app.ExitCode(err))
		})
	}
}

type positionFeatureSet struct {
	Alpha bool
}

type positionGatedCLI struct {
	noopRunner

	Features conga.Features[positionFeatureSet]    `config:"features" env:"-"`
	Labels   conga.OptionalFlag[map[string]string] `feature:"alpha"   name:"labels"`
}

func TestConfigPositions_GatedFlagNamesTheKeyOnlyWhenItIsUnambiguous(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		content string
		line    string
	}{
		{"one entry", "labels:\n  a: x\n", ", line 2, column 3"},
		{"entries on different lines", "labels:\n  a: x\n  b: y\n", ""},
		{"a scalar token list", "labels: [a=x]\n", ", line 1, column 1"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, "shop.yaml", []byte(testCase.content))
			app := conga.New[positionGatedCLI]().
				EnableFeatures().
				RegisterDecoder(".yaml", yaml.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{})

			err := app.Run()

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `flag --labels requires feature "alpha"`, err.Error())
			assert.Equal(t, []string{fmt.Sprintf("config file %q%s", cfgPath, testCase.line)}, errlines.Origins(err))
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, "", app.UsageBlock(err))
		})
	}
}

type positionGatedCascadeCLI struct {
	noopRunner

	Config   conga.ConfigFile                      `multi:"true"`
	Features conga.Features[positionFeatureSet]    `config:"features" env:"-"`
	Labels   conga.OptionalFlag[map[string]string] `feature:"alpha"   name:"labels"`
}

func TestConfigPositions_GatedMapFromSeveralFilesNamesNoOrigin(t *testing.T) {
	t.Parallel()

	firstPath := writeConfigFixture(t, "g1.yaml", []byte("labels:\n  team: web\n"))
	secondPath := writeConfigFixture(t, "g2.yaml", []byte("labels:\n  env: prod\n"))
	app := conga.New[positionGatedCascadeCLI]().
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigPaths(firstPath, secondPath), conga.ConfigCascading()).
		Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `flag --labels requires feature "alpha"`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, "", app.UsageBlock(err))
}

func TestConfigPositions_UnknownFeatureKeyNamesTheKey(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("features:\n  alpa: true\n"))
	app := conga.New[positionGatedCLI]().
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown feature "alpa" in section "features"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q, line 2, column 3", cfgPath)}, errlines.Origins(err))
	assert.Equal(t, `did you mean "alpha"?`, errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, "", app.UsageBlock(err))
}

// customDecode returns a decoder that ignores the file and returns the object
// build makes.
func customDecode(build func() *decoder.Object) conga.ConfigDecoder {
	return func(_ []byte) (*decoder.Object, error) { return build(), nil }
}

func assertRepeatedKeyError(t *testing.T, cfgPath string, app *conga.App[valueShapeCLI], err error, message, line, note string) {
	t.Helper()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, message, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q%s", cfgPath, line)}, errlines.Origins(err))
	assert.Equal(t, note, errlines.Note(err))
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, "", app.UsageBlock(err))
}

func TestConfigPositions_CustomDecoderRepeatedKey(t *testing.T) {
	t.Parallel()

	t.Run("at the root with positions", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeConfigFixture(t, "shop.conf", []byte("ignored"))
		app := conga.New[valueShapeCLI]().
			Name("shop").
			RegisterDecoder(".conf", customDecode(func() *decoder.Object {
				object := decoder.NewObject()
				object.At(decoder.Pos{Line: 1, Column: 1}).Set("port").String("1")
				object.At(decoder.Pos{Line: 2, Column: 1}).Set("port").String("2")

				return object
			})).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{"status"})

		err := app.Run()

		assertRepeatedKeyError(t, cfgPath, app, err,
			`duplicate key "port"`,
			", line 2, column 1",
			"first declared at line 1, column 1",
		)
	})

	t.Run("nested with positions", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeConfigFixture(t, "shop.conf", []byte("ignored"))
		app := conga.New[valueShapeCLI]().
			Name("shop").
			RegisterDecoder(".conf", customDecode(func() *decoder.Object {
				object := decoder.NewObject()
				section := object.At(decoder.Pos{Line: 1, Column: 1}).Section("limits")
				section.At(decoder.Pos{Line: 2, Column: 3}).Set("a").String("1")
				section.At(decoder.Pos{Line: 3, Column: 3}).Set("a").String("2")

				return object
			})).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{"status"})

		err := app.Run()

		assertRepeatedKeyError(t, cfgPath, app, err,
			`duplicate key "limits.a"`,
			", line 3, column 3",
			"first declared at line 2, column 3",
		)
	})

	t.Run("without positions", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeConfigFixture(t, "shop.conf", []byte("ignored"))
		app := conga.New[valueShapeCLI]().
			Name("shop").
			RegisterDecoder(".conf", customDecode(func() *decoder.Object {
				object := decoder.NewObject()
				object.Set("port").String("1")
				object.Set("port").String("2")

				return object
			})).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{"status"})

		err := app.Run()

		assertRepeatedKeyError(t, cfgPath, app, err,
			`duplicate key "port"`,
			"",
			"",
		)
	})
}

func TestConfigPositions_CustomDecoderWithoutPositionsNamesTheFile(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.conf", []byte("ignored"))
	app := conga.New[positionCLI]().
		Name("shop").
		RegisterDecoder(".conf", customDecode(func() *decoder.Object {
			object := decoder.NewObject()
			object.Set("port").List(decoder.String("1"))

			return object
		})).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid integer value for flag --port`, err.Error())
	assert.Equal(t, "got a list", errlines.Note(err))
	assert.Equal(t, []string{fmt.Sprintf(`config key "port" in config file %q`, cfgPath)}, errlines.Origins(err))
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, "", app.UsageBlock(err))
}

func TestConfigPositions_CustomDecoderNilObjectIsEmpty(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.conf", []byte("ignored"))
	app := conga.New[positionCLI]().
		Name("shop").
		RegisterDecoder(".conf", func(_ []byte) (*decoder.Object, error) { return nil, nil }). //nolint:nilnil // a nil object is the documented empty document
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
}

func TestConfigPositions_CustomDecoderNumberKindsBindAsText(t *testing.T) {
	t.Parallel()

	// A number kind for a numeric field binds as its text; a number kind for
	// a text field fails.
	cfgPath := writeConfigFixture(t, "shop.conf", []byte("ignored"))
	cli := new(positionCLI)
	app := conga.New(cli).
		Name("shop").
		RegisterDecoder(".conf", customDecode(func() *decoder.Object {
			object := decoder.NewObject()
			object.Set("port").Uint(uint16(8080))

			return object
		})).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 8080, cli.Port.Get())
}

func TestConfigPositions_CustomDecoderNumberForTextFieldFails(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.conf", []byte("ignored"))
	app := conga.New[positionCLI]().
		Name("shop").
		RegisterDecoder(".conf", customDecode(func() *decoder.Object {
			object := decoder.NewObject()
			object.Set("name").Float(float32(0.1))

			return object
		})).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid string value for flag --name`, err.Error())
	assert.Equal(t, "got a float", errlines.Note(err))
	assert.Equal(t, "quote the value", errlines.Hint(err))
	assert.Equal(t, []string{fmt.Sprintf(`config key "name" in config file %q`, cfgPath)}, errlines.Origins(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestConfigPositions_WhyStaysFilenameOnly(t *testing.T) {
	t.Parallel()

	registerAll := func(app *conga.App[positionCLI]) *conga.App[positionCLI] {
		return app.
			RegisterDecoder(".json", json.Decode).
			RegisterDecoder(".yaml", yaml.Decode).
			RegisterDecoder(".hcl", hcl.Decode)
	}
	registerTOML := func(app *conga.App[positionCLI]) *conga.App[positionCLI] {
		return app.RegisterDecoder(".toml", toml.Decode)
	}

	testCases := []struct {
		name       string
		content    string
		textGolden string
		jsonGolden string
		register   func(*conga.App[positionCLI]) *conga.App[positionCLI]
	}{
		{"shop.yaml", "port: 8080\n", goldenWhyPositionsShopYAMLText, goldenWhyPositionsReportJSON, registerAll},
		{"shop.json", "{\n  \"port\": 8080\n}", goldenWhyPositionsShopJSONText, goldenWhyPositionsReportJSON, registerAll},
		{"shop.hcl", "port = 8080\n", goldenWhyPositionsShopHCLText, goldenWhyPositionsReportJSON, registerAll},
		{"shop.toml", "port = 8080\n", goldenWhyPositionsShopTOMLText, goldenWhyPositionsReportTOMLJSON, registerTOML},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			t.Run("text", func(t *testing.T) {
				t.Parallel()

				cfgPath := writeConfigFixture(t, testCase.name, []byte(testCase.content))

				var buffer bytes.Buffer

				app := testCase.register(conga.New[positionCLI]().
					Name("shop").
					EnableWhy().
					Stdout(&buffer)).
					ConfigOptions(conga.ConfigExplicit(cfgPath)).
					Args([]string{"--why"})

				err := app.Run()

				assert.NoError(t, err)
				assert.Equal(t, testCase.textGolden, strings.ReplaceAll(buffer.String(), cfgPath, "<PATH>"))
			})

			t.Run("json", func(t *testing.T) {
				t.Parallel()

				cfgPath := writeConfigFixture(t, testCase.name, []byte(testCase.content))

				var buffer bytes.Buffer

				app := testCase.register(conga.New[positionCLI]().
					Name("shop").
					EnableWhy(conga.WhyOptionJSON()).
					Stdout(&buffer)).
					ConfigOptions(conga.ConfigExplicit(cfgPath)).
					Args([]string{"--why=json"})

				err := app.Run()

				assert.NoError(t, err)
				assertx.EqualJSON(t, testCase.jsonGolden, buffer.String(), map[string]func(string) error{
					"<PATH>": func(value string) error {
						if value == cfgPath {
							return nil
						}

						return fmt.Errorf("path %q is not %q", value, cfgPath)
					},
					"<TIMESTAMP>": func(value string) error {
						_, err := time.Parse(time.RFC3339, value)

						return err
					},
					"<WORKDIR>": func(value string) error {
						workingDir, err := os.Getwd()
						if err != nil {
							return err
						}

						if value == workingDir {
							return nil
						}

						return fmt.Errorf("working directory %q is not %q", value, workingDir)
					},
				})
			})
		})
	}
}

// typedEmptyCLI holds one OptionalFlag per typed field that receives an
// empty config string.
type typedEmptyCLI struct {
	noopRunner

	Number    conga.OptionalFlag[int]            `name:"number"`
	Unsigned  conga.OptionalFlag[uint]           `name:"unsigned"`
	Ratio     conga.OptionalFlag[float64]        `name:"ratio"`
	Enabled   conga.OptionalFlag[bool]           `name:"enabled"`
	Timeout   conga.OptionalFlag[time.Duration]  `name:"timeout"`
	Size      conga.OptionalFlag[conga.ByteSize] `name:"size"`
	Port      conga.OptionalFlag[network.Port]   `name:"port"`
	Path      conga.OptionalFlag[conga.File]     `name:"path"`
	Directory conga.OptionalFlag[conga.Dir]      `name:"directory"`
	When      conga.OptionalFlag[time.Time]      `name:"when"`
	Plain     conga.OptionalFlag[string]         `name:"plain"`
}

func TestConfigValues_EmptyStringReachesTheTypedParser(t *testing.T) {
	t.Parallel()

	// A config "" on a typed field goes to the field's parser, which fails
	// with its own message and the config key on the from: line.
	testCases := []struct {
		name    string
		key     string
		message string
		note    string
	}{
		{"integer", "number", `invalid integer value "" for flag --number`, ""},
		{"unsigned", "unsigned", `invalid unsigned integer value "" for flag --unsigned`, ""},
		{"float", "ratio", `invalid float value "" for flag --ratio`, ""},
		{"boolean", "enabled", `invalid boolean value "" for flag --enabled`, "expected true or false (or 1 or 0)"},
		{"duration", "timeout", `invalid duration "" for flag --timeout`, "accepted units: ns, us (or µs), ms, s, m, h"},
		{"byte size", "size", `empty byte size for flag --size`, ""},
		{"port", "port", `invalid port "" for flag --port`, ""},
		{"file", "path", `empty path for flag --path`, ""},
		{"dir", "directory", `empty path for flag --directory`, ""},
		{"time", "when", `invalid time "" for flag --when`, "expected RFC 3339, e.g. 2006-01-02T15:04:05Z"},
	}

	formats := []struct {
		file         string
		template     string
		columnOffset int
	}{
		{"shop.json", `{"%s": ""}`, 6},
		{"shop.yaml", "%s: \"\"\n", 3},
		{"shop.toml", "%s = \"\"\n", 0},
		{"shop.hcl", "%s = \"\"\n", 4},
	}

	for _, format := range formats {
		for _, testCase := range testCases {
			t.Run(format.file+" "+testCase.name, func(t *testing.T) {
				t.Parallel()

				cfgPath := writeConfigFixture(t, format.file, fmt.Appendf(nil, format.template, testCase.key))
				app := conga.New[typedEmptyCLI]().
					Name("shop").
					RegisterDecoder(".json", json.Decode).
					RegisterDecoder(".yaml", yaml.Decode).
					RegisterDecoder(".toml", toml.Decode).
					RegisterDecoder(".hcl", hcl.Decode).
					ConfigOptions(conga.ConfigExplicit(cfgPath)).
					Args([]string{})

				err := app.Run()

				position := ""
				if format.columnOffset > 0 {
					position = fmt.Sprintf(", line 1, column %d", len(testCase.key)+format.columnOffset)
				}

				assert.Error(t, err)
				assertx.NotErrorAs[*conga.UsageError](t, err)
				assert.Equal(t, testCase.message, err.Error())
				assert.Equal(t, []string{fmt.Sprintf(`config key %q in config file %q%s`, testCase.key, cfgPath, position)}, errlines.Origins(err))
				assert.Equal(t, testCase.note, errlines.Note(err))
				assert.Equal(t, "", errlines.Hint(err))
				assert.Equal(t, 1, app.ExitCode(err))
			})
		}

		t.Run(format.file+" plain string keeps the empty value", func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, format.file, fmt.Appendf(nil, format.template, "plain"))
			cli := new(typedEmptyCLI)
			app := conga.New(cli).
				Name("shop").
				RegisterDecoder(".json", json.Decode).
				RegisterDecoder(".yaml", yaml.Decode).
				RegisterDecoder(".toml", toml.Decode).
				RegisterDecoder(".hcl", hcl.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, "", cli.Plain.Get())
			assert.Equal(t, conga.SourceConfig, cli.Plain.Source())
		})
	}
}

// addrEmptyCLI holds the types whose parsers accept the empty string.
type addrEmptyCLI struct {
	noopRunner

	Address conga.OptionalFlag[netip.Addr] `name:"addr"`
	IP      conga.OptionalFlag[net.IP]     `name:"ip"`
}

func TestConfigValues_EmptyStringBindsZeroValueWhenTheParserAcceptsIt(t *testing.T) {
	t.Parallel()

	// netip.Addr and net.IP bind their zero value for "".
	testCases := []struct {
		file    string
		content string
	}{
		{"shop.json", `{"addr": "", "ip": ""}`},
		{"shop.yaml", "addr: \"\"\nip: \"\"\n"},
		{"shop.toml", "addr = \"\"\nip = \"\"\n"},
		{"shop.hcl", "addr = \"\"\nip = \"\"\n"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.file, func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, testCase.file, []byte(testCase.content))
			cli := new(addrEmptyCLI)
			app := conga.New(cli).
				Name("shop").
				RegisterDecoder(".json", json.Decode).
				RegisterDecoder(".yaml", yaml.Decode).
				RegisterDecoder(".toml", toml.Decode).
				RegisterDecoder(".hcl", hcl.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, netip.Addr{}, cli.Address.Get())
			assert.Equal(t, conga.SourceConfig, cli.Address.Source())
			assert.True(t, cli.IP.Get().IsUnspecified() || len(cli.IP.Get()) == 0)
			assert.Equal(t, conga.SourceConfig, cli.IP.Source())
		})
	}
}

// cascadeEmptyCLI holds cascading config files and typed and collection flags.
type cascadeEmptyCLI struct {
	noopRunner

	Config conga.ConfigFile `multi:"true"`

	Port   conga.OptionalFlag[int]               `name:"port"`
	Tags   conga.OptionalFlag[[]string]          `name:"tags"`
	Labels conga.OptionalFlag[map[string]string] `name:"labels"`
	Name   conga.OptionalFlag[string]            `name:"name"`
}

func TestConfigValues_CascadeEmptyStringAndNull(t *testing.T) {
	t.Parallel()

	t.Run("lower port under higher empty string fails", func(t *testing.T) {
		t.Parallel()

		lower := writeConfigFixture(t, "lower.json", []byte(`{"port": 1}`))
		higher := writeConfigFixture(t, "higher.json", []byte(`{"port": ""}`))
		app := conga.New[cascadeEmptyCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
			Args(nil)

		err := app.Run()

		// The higher "" does not hide the lower value silently; the empty string
		// binds and fails in the parser.
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid integer value "" for flag --port`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf(`config key "port" in config file %q, line 1, column 10`, higher)}, errlines.Origins(err))
	})

	t.Run("lower list under higher empty string fails", func(t *testing.T) {
		t.Parallel()

		lower := writeConfigFixture(t, "lower.json", []byte(`{"tags": ["a"]}`))
		higher := writeConfigFixture(t, "higher.json", []byte(`{"tags": ""}`))
		app := conga.New[cascadeEmptyCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
			Args(nil)

		err := app.Run()

		// The empty string reaches the collection check.
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `empty value for flag --tags`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf(`config key "tags" in config file %q, line 1, column 10`, higher)}, errlines.Origins(err))
	})

	t.Run("lower null and empty map fail at load even when overridden", func(t *testing.T) {
		t.Parallel()

		lower := writeConfigFixture(t, "lower.json", []byte(`{"port": null, "labels": {}}`))
		higher := writeConfigFixture(t, "higher.json", []byte(`{"port": 8080, "labels": {"a": "1"}}`))
		app := conga.New[cascadeEmptyCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
			Args(nil)

		err := app.Run()

		// Structural errors fail when the file loads, for every file, even when a
		// higher file overrides the key.
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid integer value for flag --port`, err.Error())
		assert.Equal(t, "got null", errlines.Note(err))
		assert.Equal(t, []string{fmt.Sprintf(`config key "port" in config file %q, line 1, column 10`, lower)}, errlines.Origins(err))
	})

	t.Run("lower typed empty string under higher port binds the higher value", func(t *testing.T) {
		t.Parallel()

		lower := writeConfigFixture(t, "lower.json", []byte(`{"port": ""}`))
		higher := writeConfigFixture(t, "higher.json", []byte(`{"port": 8080}`))
		cli := new(cascadeEmptyCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
			Args(nil)

		err := app.Run()

		// A typed "" fails only when it is the value that binds.
		assert.NoError(t, err)
		assert.Equal(t, 8080, cli.Port.Get())
	})

	t.Run("config empty string under --port binds the command line", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeConfigFixture(t, "shop.json", []byte(`{"port": ""}`))
		cli := new(cascadeEmptyCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{"--port", "1"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 1, cli.Port.Get())
	})

	t.Run("lower null port fails at load even under a command line", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeConfigFixture(t, "lower.yaml", []byte("port: null\n"))
		app := conga.New[cascadeEmptyCLI]().
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{"--port", "1"})

		err := app.Run()

		// The command line cannot rescue a load-time failure.
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid integer value for flag --port`, err.Error())
		assert.Equal(t, "got null", errlines.Note(err))
		assert.Equal(t, []string{fmt.Sprintf(`config key "port" in config file %q, line 1, column 7`, cfgPath)}, errlines.Origins(err))
	})

	t.Run("lower empty map labels fail at load even when overridden", func(t *testing.T) {
		t.Parallel()

		lower := writeConfigFixture(t, "lower.yaml", []byte("labels: {}\n"))
		higher := writeConfigFixture(t, "higher.json", []byte(`{"labels": {"a": "1"}}`))
		app := conga.New[cascadeEmptyCLI]().
			RegisterDecoder(".yaml", yaml.Decode).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
			Args([]string{"--labels", "b=2"})

		err := app.Run()

		// An empty map fails when the file loads, even with a higher file and the
		// command line to override it.
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `empty value for flag --labels`, err.Error())
		assert.Equal(t, "a map merges with lower sources, so an empty map changes nothing", errlines.Note(err))
		assert.Equal(t, []string{fmt.Sprintf(`config key "labels" in config file %q, line 1, column 9`, lower)}, errlines.Origins(err))
	})

	emptyFormats := []struct {
		ext        string
		lowerPort  string
		emptyPort  string
		lowerList  string
		emptyList  string
		higherPort string
		origin     string
	}{
		{"yaml", "port: 1\n", "port: \"\"\n", "tags: [a]\n", "tags: \"\"\n", "port: 8080\n", ", line 1, column 7"},
		{"toml", "port = 1\n", "port = \"\"\n", "tags = [\"a\"]\n", "tags = \"\"\n", "port = 8080\n", ""},
		{"hcl", "port = 1\n", "port = \"\"\n", "tags = [\"a\"]\n", "tags = \"\"\n", "port = 8080\n", ", line 1, column 8"},
	}

	for _, format := range emptyFormats {
		t.Run(format.ext+" lower port under higher empty string fails", func(t *testing.T) {
			t.Parallel()

			lower := writeConfigFixture(t, "lower."+format.ext, []byte(format.lowerPort))
			higher := writeConfigFixture(t, "higher."+format.ext, []byte(format.emptyPort))
			app := conga.New[cascadeEmptyCLI]().
				RegisterDecoder(".yaml", yaml.Decode).
				RegisterDecoder(".toml", toml.Decode).
				RegisterDecoder(".hcl", hcl.Decode).
				ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
				Args(nil)

			err := app.Run()

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `invalid integer value "" for flag --port`, err.Error())
			assert.Equal(t, []string{fmt.Sprintf(`config key "port" in config file %q%s`, higher, format.origin)}, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Equal(t, 1, app.ExitCode(err))
		})

		t.Run(format.ext+" lower list under higher empty string fails", func(t *testing.T) {
			t.Parallel()

			lower := writeConfigFixture(t, "lower."+format.ext, []byte(format.lowerList))
			higher := writeConfigFixture(t, "higher."+format.ext, []byte(format.emptyList))
			app := conga.New[cascadeEmptyCLI]().
				RegisterDecoder(".yaml", yaml.Decode).
				RegisterDecoder(".toml", toml.Decode).
				RegisterDecoder(".hcl", hcl.Decode).
				ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
				Args(nil)

			err := app.Run()

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `empty value for flag --tags`, err.Error())
			assert.Equal(t, []string{fmt.Sprintf(`config key "tags" in config file %q%s`, higher, format.origin)}, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Equal(t, 1, app.ExitCode(err))
		})

		t.Run(format.ext+" lower typed empty string under higher port binds the higher value", func(t *testing.T) {
			t.Parallel()

			lower := writeConfigFixture(t, "lower."+format.ext, []byte(format.emptyPort))
			higher := writeConfigFixture(t, "higher."+format.ext, []byte(format.higherPort))
			cli := new(cascadeEmptyCLI)
			app := conga.New(cli).
				RegisterDecoder(".yaml", yaml.Decode).
				RegisterDecoder(".toml", toml.Decode).
				RegisterDecoder(".hcl", hcl.Decode).
				ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
				Args(nil)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, 8080, cli.Port.Get())
			assert.Equal(t, conga.SourceConfig, cli.Port.Source())
		})

		t.Run(format.ext+" config empty string under --port binds the command line", func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, "shop."+format.ext, []byte(format.emptyPort))
			cli := new(cascadeEmptyCLI)
			app := conga.New(cli).
				RegisterDecoder(".yaml", yaml.Decode).
				RegisterDecoder(".toml", toml.Decode).
				RegisterDecoder(".hcl", hcl.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{"--port", "1"})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, 1, cli.Port.Get())
			assert.Equal(t, conga.SourceCLI, cli.Port.Source())
		})
	}

	t.Run("hcl lower null port fails at load even when overridden", func(t *testing.T) {
		t.Parallel()

		lower := writeConfigFixture(t, "lower.hcl", []byte("port = null\n"))
		higher := writeConfigFixture(t, "higher.hcl", []byte("port = 8080\n"))
		app := conga.New[cascadeEmptyCLI]().
			RegisterDecoder(".hcl", hcl.Decode).
			ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
			Args(nil)

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid integer value for flag --port`, err.Error())
		assert.Equal(t, "got null", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, []string{fmt.Sprintf(`config key "port" in config file %q, line 1, column 8`, lower)}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("hcl lower null port fails at load even under a command line", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeConfigFixture(t, "lower.hcl", []byte("port = null\n"))
		app := conga.New[cascadeEmptyCLI]().
			RegisterDecoder(".hcl", hcl.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{"--port", "1"})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid integer value for flag --port`, err.Error())
		assert.Equal(t, "got null", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, []string{fmt.Sprintf(`config key "port" in config file %q, line 1, column 8`, cfgPath)}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("hcl lower empty map labels fail at load even when overridden", func(t *testing.T) {
		t.Parallel()

		lower := writeConfigFixture(t, "lower.hcl", []byte("labels = {}\n"))
		higher := writeConfigFixture(t, "higher.hcl", []byte("labels = { a = \"1\" }\n"))
		app := conga.New[cascadeEmptyCLI]().
			RegisterDecoder(".hcl", hcl.Decode).
			ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
			Args([]string{"--labels", "b=2"})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `empty value for flag --labels`, err.Error())
		assert.Equal(t, "a map merges with lower sources, so an empty map changes nothing", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, []string{fmt.Sprintf(`config key "labels" in config file %q, line 1, column 10`, lower)}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("toml lower empty inline map labels fail at load even when overridden", func(t *testing.T) {
		t.Parallel()

		lower := writeConfigFixture(t, "lower.toml", []byte("labels = {}\n"))
		higher := writeConfigFixture(t, "higher.toml", []byte("labels = { a = \"1\" }\n"))
		app := conga.New[cascadeEmptyCLI]().
			RegisterDecoder(".toml", toml.Decode).
			ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
			Args([]string{"--labels", "b=2"})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `empty value for flag --labels`, err.Error())
		assert.Equal(t, "a map merges with lower sources, so an empty map changes nothing", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, []string{fmt.Sprintf(`config key "labels" in config file %q`, lower)}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("toml lower empty table labels fail at load even when overridden", func(t *testing.T) {
		t.Parallel()

		lower := writeConfigFixture(t, "lower.toml", []byte("[labels]\n"))
		higher := writeConfigFixture(t, "higher.toml", []byte("[labels]\na = \"1\"\n"))
		app := conga.New[cascadeEmptyCLI]().
			RegisterDecoder(".toml", toml.Decode).
			ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
			Args([]string{"--labels", "b=2"})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `empty value for flag --labels`, err.Error())
		assert.Equal(t, "a map merges with lower sources, so an empty map changes nothing", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, []string{fmt.Sprintf(`config key "labels" in config file %q`, lower)}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("yaml lower null port fails at load even when overridden", func(t *testing.T) {
		t.Parallel()

		lower := writeConfigFixture(t, "lower.yaml", []byte("port: null\n"))
		higher := writeConfigFixture(t, "higher.yaml", []byte("port: 8080\n"))
		app := conga.New[cascadeEmptyCLI]().
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
			Args(nil)

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid integer value for flag --port`, err.Error())
		assert.Equal(t, "got null", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, []string{fmt.Sprintf(`config key "port" in config file %q, line 1, column 7`, lower)}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})
}
