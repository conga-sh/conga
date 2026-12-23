package validation_test

import (
	"fmt"
	"testing"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/network"
)

type httpClientCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile                       `name:"config-file"`
	Method     conga.OptionalFlag[network.HTTPMethod] `enum:"GET,POST"    name:"method"`
}

type httpListCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile                         `name:"config-file"`
	Allowed    conga.OptionalFlag[[]network.HTTPMethod] `enum:"GET,POST"    env:"CONGA_TEST_ENUM_TYPED_ALLOWED" name:"allowed"`
}

type httpDefaultFlagCLI struct {
	noopRunner

	Method conga.OptionalFlag[network.HTTPMethod] `default:"patch" enum:"GET,POST" name:"method"`
}

type httpDefaultArgumentCLI struct {
	noopRunner

	Verb conga.OptionalArg[network.HTTPMethod] `default:"patch" enum:"GET,POST" name:"[verb]"`
}

type httpDefaultSliceArgumentCLI struct {
	noopRunner

	Verbs conga.OptionalArg[[]network.HTTPMethod] `default:"get,patch" enum:"GET,POST" name:"[verbs]"`
}

type typedSizeCLI struct {
	noopRunner

	Size conga.OptionalFlag[conga.ByteSize] `enum:"1MB,2MB" name:"size"`
}

type typedRatioCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile            `name:"config-file"`
	Ratio      conga.OptionalFlag[float64] `enum:"0.5,1"       name:"ratio"`
}

type typedSwitchCLI struct {
	noopRunner

	On conga.OptionalFlag[bool] `enum:"true" name:"on" negatable:"true"`
}

// The TestEnum_Quotes tests cover the text an enum rejection quotes for a type
// that rewrites its input.
//   - Field shape: scalar and slice flags and arguments are here. Pointer and
//     bootstrap-tagged flags are in TestEnum_PointerShapes,
//     TestEnum_PointerParser and TestEnum_BootstrapField. Required fields and
//     bootstrap-tagged arguments run the same check. Maps, Features,
//     ConfigFile, DashArgs and RawArgs refuse the enum tag. Counter is left
//     out, because it is quoted as its total and the enum tag is not documented
//     for it.
//   - Source: command line, environment, config file and default. Attached and
//     short flags, ConfigDocument and the other decoders bind through the same
//     recording step as these. A type that reads standard input while parsing
//     has `-` quoted, recorded the same way.
//   - Command position: root. The check does not depend on the command.
func TestEnum_QuotesTypedValue(t *testing.T) {
	t.Parallel()

	t.Run("repeated flag, last value rejected", func(t *testing.T) {
		t.Parallel()

		app := conga.New[httpClientCLI]().Args([]string{"--method", "get", "--method", "patch"})

		result := runClassification(t, app)

		assertEnumUsageRejection(t, result, `invalid value "patch" for flag --method`, "accepted values: GET, POST")
	})

	t.Run("surrounding spaces kept", func(t *testing.T) {
		t.Parallel()

		app := conga.New[httpClientCLI]().Args([]string{"--method", " patch "})

		result := runClassification(t, app)

		assertEnumUsageRejection(t, result, `invalid value " patch " for flag --method`, "accepted values: GET, POST")
	})

	t.Run("config file", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"method": "patch"}`)
		app := conga.New[httpClientCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		result := runClassification(t, app)

		origin := fmt.Sprintf(`config key "method" in config file %q, line 1, column 12`, configPath)
		assertEnumSourceRejection(t, result, `invalid value "patch" for flag --method`, origin,
			"accepted values: GET, POST")
	})
}

func TestEnum_QuotesTypedValue_Sequential(t *testing.T) {
	t.Setenv("CONGA_TEST_ENUM_TYPED_ALLOWED", "get,patch")

	app := conga.New[httpListCLI]().Args([]string{})

	result := runClassification(t, app)

	assertEnumSourceRejection(t, result, `invalid value "patch" for flag --allowed`,
		"environment variable CONGA_TEST_ENUM_TYPED_ALLOWED", "accepted values: GET, POST")
}

func TestEnum_QuotesTypedDefault(t *testing.T) {
	t.Parallel()

	t.Run("flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[httpDefaultFlagCLI]().Args([]string{})

		result := runClassification(t, app)

		assertEnumSourceRejection(t, result, `invalid value "patch" for flag --method`, "default value",
			"accepted values: GET, POST")
	})

	t.Run("argument", func(t *testing.T) {
		t.Parallel()

		app := conga.New[httpDefaultArgumentCLI]().Args([]string{})

		result := runClassification(t, app)

		assertEnumSourceRejection(t, result, `invalid value "patch" for argument [verb]`, "default value",
			"accepted values: GET, POST")
	})

	t.Run("slice argument", func(t *testing.T) {
		t.Parallel()

		app := conga.New[httpDefaultSliceArgumentCLI]().Args([]string{})

		result := runClassification(t, app)

		assertEnumSourceRejection(t, result, `invalid value "patch" for argument [verbs]`, "default value",
			"accepted values: GET, POST")
	})
}

func TestEnum_QuotesTypedItem(t *testing.T) {
	t.Parallel()

	t.Run("command line", func(t *testing.T) {
		t.Parallel()

		app := conga.New[httpListCLI]().Args([]string{"--allowed", "get, patch"})

		result := runClassification(t, app)

		assertEnumUsageRejection(t, result, `invalid value "patch" for flag --allowed`, "accepted values: GET, POST")
	})

	t.Run("config list", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"allowed": ["get", " patch "]}`)
		app := conga.New[httpListCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		result := runClassification(t, app)

		origin := fmt.Sprintf(`config key "allowed" in config file %q, line 1, column 13`, configPath)
		assertEnumSourceRejection(t, result, `invalid value " patch " for flag --allowed`, origin,
			"accepted values: GET, POST")
	})
}

func TestEnum_QuotesTypedBuiltin(t *testing.T) {
	t.Parallel()

	t.Run("byte size", func(t *testing.T) {
		t.Parallel()

		app := conga.New[typedSizeCLI]().Args([]string{"--size", "1048576"})

		result := runClassification(t, app)

		assertEnumUsageRejection(t, result, `invalid value "1048576" for flag --size`, "accepted values: 1MB, 2MB")
	})

	t.Run("float", func(t *testing.T) {
		t.Parallel()

		app := conga.New[typedRatioCLI]().Args([]string{"--ratio", "1.50"})

		result := runClassification(t, app)

		assertEnumUsageRejection(t, result, `invalid value "1.50" for flag --ratio`, "accepted values: 0.5, 1")
	})

	t.Run("float from a config file", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"ratio":1.50}`)
		app := conga.New[typedRatioCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})

		result := runClassification(t, app)

		origin := fmt.Sprintf(`config key "ratio" in config file %q, line 1, column 10`, configPath)
		assertEnumSourceRejection(t, result, `invalid value "1.50" for flag --ratio`, origin,
			"accepted values: 0.5, 1")
	})

	t.Run("bool", func(t *testing.T) {
		t.Parallel()

		app := conga.New[typedSwitchCLI]().Args([]string{"--on=0"})

		result := runClassification(t, app)

		assertEnumUsageRejection(t, result, `invalid value "0" for flag --on`, "accepted values: true")
	})

	t.Run("negated bool", func(t *testing.T) {
		t.Parallel()

		app := conga.New[typedSwitchCLI]().Args([]string{"--no-on"})

		result := runClassification(t, app)

		assertEnumUsageRejection(t, result, `invalid value "false" for flag --on`, "accepted values: true")
	})
}

func TestEnum_ReusedRoot(t *testing.T) {
	t.Parallel()

	cli := new(httpClientCLI)
	first := conga.New(cli).Args([]string{"--method", "patch"})

	firstResult := runClassification(t, first)

	assertEnumUsageRejection(t, firstResult, `invalid value "patch" for flag --method`, "accepted values: GET, POST")

	second := conga.New(cli).Args([]string{})

	secondResult := runClassification(t, second)

	assertEnumUsageRejection(t, secondResult, `invalid value "PATCH" for flag --method`, "accepted values: GET, POST")
}
