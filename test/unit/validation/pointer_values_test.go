package validation_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

type pointerCode string

type pointerLevel int

type pointerText string

func (p *pointerText) UnmarshalText(text []byte) error {
	*p = pointerText(strings.ToLower(string(text)))

	return nil
}

func parsePointerCode(raw string) (pointerCode, error) { return pointerCode(raw), nil }

func parsePointerLevel(raw string) (pointerLevel, error) {
	number, err := strconv.Atoi(raw)

	return pointerLevel(number), err
}

type pointerDeployCLI struct {
	noopRunner

	Env conga.OptionalFlag[*pointerCode] `default:"dev" enum:"dev,prod" name:"env"`
}

type pointerUnlistedDefaultCLI struct {
	noopRunner

	Env conga.OptionalFlag[*pointerCode] `default:"qa" enum:"dev,prod" name:"env"`
}

// The pointer enum and len tests cover these dimensions.
//   - Field shape: enum on a scalar flag, a slice flag and a required
//     positional. len on a scalar flag and a positional slice. The other flag
//     and positional shapes run the same per-value check.
//   - A map with pointer values cannot occur, because neither tag is supported
//     on a map. A pointer to a map is one value, and TestStringify covers its
//     text.
//   - A bootstrap field cannot be a pointer. Counter and Features hold no user
//     pointer.
//   - Source: command line, environment, config file and default. The check
//     reads the coerced value, so each source is tested with one spelling, and
//     config files with one decoder.
//   - Command position: root. The check does not depend on the command.
func TestEnum_PointerField(t *testing.T) {
	t.Parallel()

	t.Run("accepts a listed command-line value", func(t *testing.T) {
		t.Parallel()

		cli := new(pointerDeployCLI)
		app := conga.New(cli).Args([]string{"--env", "prod"})
		app.RegisterType(parsePointerCode)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, pointerCode("prod"), *cli.Env.Get())
	})

	t.Run("rejects an unlisted command-line value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerDeployCLI]().Args([]string{"--env", "qa"})
		app.RegisterType(parsePointerCode)

		result := runClassification(t, app)

		assertEnumUsageRejection(t, result, `invalid value "qa" for flag --env`, "accepted values: dev, prod")
	})

	t.Run("binds a listed config value", func(t *testing.T) {
		t.Parallel()

		cli := new(pointerDeployCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"env": "prod"}`))).
			Args([]string{})
		app.RegisterType(parsePointerCode)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, pointerCode("prod"), *cli.Env.Get())
	})

	t.Run("binds a listed default", func(t *testing.T) {
		t.Parallel()

		cli := new(pointerDeployCLI)
		app := conga.New(cli).Args([]string{})
		app.RegisterType(parsePointerCode)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, pointerCode("dev"), *cli.Env.Get())
	})

	t.Run("rejects an unlisted config value", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"env": "qa"}`)
		app := conga.New[pointerDeployCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args([]string{})
		app.RegisterType(parsePointerCode)

		result := runClassification(t, app)

		origin := fmt.Sprintf(`config key "env" in config file %q, line 1, column 9`, configPath)
		assertEnumSourceRejection(t, result, `invalid value "qa" for flag --env`, origin, "accepted values: dev, prod")
	})

	t.Run("rejects an unlisted default", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerUnlistedDefaultCLI]().Args([]string{})
		app.RegisterType(parsePointerCode)

		result := runClassification(t, app)

		assertEnumSourceRejection(t, result, `invalid value "qa" for flag --env`, "default value", "accepted values: dev, prod")
	})
}

func TestEnum_PointerField_Sequential(t *testing.T) {
	t.Run("binds a listed environment value", func(t *testing.T) {
		t.Setenv("CONGA_TEST_POINTER_ENV", "prod")

		cli := new(pointerDeployCLI)
		app := conga.New(cli).EnvPrefix("CONGA_TEST_POINTER_").Args([]string{})
		app.RegisterType(parsePointerCode)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, pointerCode("prod"), *cli.Env.Get())
	})

	t.Run("rejects an unlisted environment value", func(t *testing.T) {
		t.Setenv("CONGA_TEST_POINTER_ENV", "qa")

		app := conga.New[pointerDeployCLI]().EnvPrefix("CONGA_TEST_POINTER_").Args([]string{})
		app.RegisterType(parsePointerCode)

		result := runClassification(t, app)

		origin := "environment variable CONGA_TEST_POINTER_ENV"
		assertEnumSourceRejection(t, result, `invalid value "qa" for flag --env`, origin, "accepted values: dev, prod")
	})
}

type pointerShapesCLI struct {
	noopRunner

	Envs  conga.OptionalFlag[[]*pointerCode] `enum:"a,b" name:"envs"`
	Mode  conga.OptionalFlag[*pointerText]   `enum:"a,b" name:"mode"`
	Level conga.OptionalFlag[*pointerLevel]  `enum:"1,2" name:"level"`
}

type pointerArgumentCLI struct {
	noopRunner

	V conga.RequiredArg[*pointerCode] `enum:"a,b" name:"<v>"`
}

func TestEnum_PointerShapes(t *testing.T) {
	t.Parallel()

	t.Run("slice accepts listed items", func(t *testing.T) {
		t.Parallel()

		cli := new(pointerShapesCLI)
		app := conga.New(cli).Args([]string{"--envs", "a,b"})
		app.RegisterType(parsePointerCode)
		app.RegisterType(parsePointerLevel)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		first, second := pointerCode("a"), pointerCode("b")
		assert.Equal(t, []*pointerCode{&first, &second}, cli.Envs.Get())
	})

	t.Run("slice rejects the unlisted item", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerShapesCLI]().Args([]string{"--envs", "a,c"})
		app.RegisterType(parsePointerCode)
		app.RegisterType(parsePointerLevel)

		result := runClassification(t, app)

		assertEnumUsageRejection(t, result, `invalid value "c" for flag --envs`, "accepted values: a, b")
	})

	t.Run("positional accepts a listed value", func(t *testing.T) {
		t.Parallel()

		cli := new(pointerArgumentCLI)
		app := conga.New(cli).Args([]string{"a"})
		app.RegisterType(parsePointerCode)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, pointerCode("a"), *cli.V.Get())
	})

	t.Run("positional rejects an unlisted value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerArgumentCLI]().Args([]string{"c"})
		app.RegisterType(parsePointerCode)

		result := runClassification(t, app)

		assertEnumUsageRejection(t, result, `invalid value "c" for argument <v>`, "accepted values: a, b")
	})

	t.Run("text unmarshaler compares the normalized value", func(t *testing.T) {
		t.Parallel()

		cli := new(pointerShapesCLI)
		app := conga.New(cli).Args([]string{"--mode", "A"})
		app.RegisterType(parsePointerCode)
		app.RegisterType(parsePointerLevel)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, pointerText("a"), *cli.Mode.Get())
	})

	t.Run("text unmarshaler rejects an unlisted value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerShapesCLI]().Args([]string{"--mode", "C"})
		app.RegisterType(parsePointerCode)
		app.RegisterType(parsePointerLevel)

		result := runClassification(t, app)

		assertEnumUsageRejection(t, result, `invalid value "c" for flag --mode`, "accepted values: a, b")
	})

	t.Run("integer accepts a listed number", func(t *testing.T) {
		t.Parallel()

		cli := new(pointerShapesCLI)
		app := conga.New(cli).Args([]string{"--level", "1"})
		app.RegisterType(parsePointerCode)
		app.RegisterType(parsePointerLevel)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, pointerLevel(1), *cli.Level.Get())
	})

	t.Run("integer rejects an unlisted number", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerShapesCLI]().Args([]string{"--level", "3"})
		app.RegisterType(parsePointerCode)
		app.RegisterType(parsePointerLevel)

		result := runClassification(t, app)

		assertEnumUsageRejection(t, result, `invalid value "3" for flag --level`, "accepted values: 1, 2")
	})
}

func TestEnum_PointerParser(t *testing.T) {
	t.Parallel()

	parsePointer := func(raw string) (*pointerCode, error) {
		code := pointerCode(raw)

		return &code, nil
	}

	t.Run("accepts a listed value", func(t *testing.T) {
		t.Parallel()

		cli := new(pointerDeployCLI)
		app := conga.New(cli).Args([]string{"--env", "prod"})
		app.RegisterType(parsePointer)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, pointerCode("prod"), *cli.Env.Get())
	})

	t.Run("rejects an unlisted value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerDeployCLI]().Args([]string{"--env", "qa"})
		app.RegisterType(parsePointer)

		result := runClassification(t, app)

		assertEnumUsageRejection(t, result, `invalid value "qa" for flag --env`, "accepted values: dev, prod")
	})

	t.Run("rejects a nil slice item as empty", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerShapesCLI]().Args([]string{"--envs", "a,nil"})
		app.RegisterType(func(raw string) (*pointerCode, error) {
			var pointer *pointerCode

			if raw != "nil" {
				code := pointerCode(raw)
				pointer = &code
			}

			return pointer, nil
		})
		app.RegisterType(parsePointerLevel)

		result := runClassification(t, app)

		assertEnumUsageRejection(t, result, `invalid value "" for flag --envs`, "accepted values: a, b")
	})
}

type pointerLenFlagCLI struct {
	noopRunner

	V    conga.OptionalFlag[*pointerCode] `len:"1..3" name:"v"`
	Data conga.OptionalFlag[*[]byte]      `len:"1..6" name:"data"`
}

type pointerLenArgumentCLI struct {
	noopRunner

	Codes conga.RequiredArg[[]*pointerCode] `len:"1..3" name:"<codes>"`
}

func TestLen_PointerField(t *testing.T) {
	t.Parallel()

	parseBytes := func(raw string) (*[]byte, error) {
		data := []byte(raw)

		return &data, nil
	}

	t.Run("flag accepts a value at the upper bound", func(t *testing.T) {
		t.Parallel()

		cli := new(pointerLenFlagCLI)
		app := conga.New(cli).Args([]string{"--v", "abc"})
		app.RegisterType(parsePointerCode)
		app.RegisterType(parseBytes)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, pointerCode("abc"), *cli.V.Get())
	})

	t.Run("flag rejects an empty value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerLenFlagCLI]().Args([]string{"--v="})
		app.RegisterType(parsePointerCode)
		app.RegisterType(parseBytes)

		result := runClassification(t, app)

		assertLenUsageRejection(t, result, `value "" length 0 is out of range [1..3] for flag --v`)
	})

	t.Run("flag rejects a value out of range", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerLenFlagCLI]().Args([]string{"--v", "abcd"})
		app.RegisterType(parsePointerCode)
		app.RegisterType(parseBytes)

		result := runClassification(t, app)

		assertLenUsageRejection(t, result, `value "abcd" length 4 is out of range [1..3] for flag --v`)
	})

	t.Run("slice argument accepts items in range", func(t *testing.T) {
		t.Parallel()

		cli := new(pointerLenArgumentCLI)
		app := conga.New(cli).Args([]string{"a", "abc"})
		app.RegisterType(parsePointerCode)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		first, second := pointerCode("a"), pointerCode("abc")
		assert.Equal(t, []*pointerCode{&first, &second}, cli.Codes.Get())
	})

	t.Run("slice argument rejects an item out of range", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerLenArgumentCLI]().Args([]string{"a", "abcd"})
		app.RegisterType(parsePointerCode)

		result := runClassification(t, app)

		assertLenUsageRejection(t, result, `value "abcd" length 4 is out of range [1..3] for argument <codes>`)
	})

	t.Run("byte slice accepts its bytes at the upper bound", func(t *testing.T) {
		t.Parallel()

		cli := new(pointerLenFlagCLI)
		app := conga.New(cli).Args([]string{"--data", "abcdef"})
		app.RegisterType(parsePointerCode)
		app.RegisterType(parseBytes)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []byte("abcdef"), *cli.Data.Get())
	})

	t.Run("byte slice rejects one byte too many", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerLenFlagCLI]().Args([]string{"--data", "abcdefg"})
		app.RegisterType(parsePointerCode)
		app.RegisterType(parseBytes)

		result := runClassification(t, app)

		assertLenUsageRejection(t, result, `value "abcdefg" length 7 is out of range [1..6] for flag --data`)
	})
}

type pointerStringCLI struct {
	noopRunner

	V conga.OptionalFlag[*pointerCode] `name:"v"`
}

func TestString_PointerField(t *testing.T) {
	t.Parallel()

	t.Run("set flag renders its value", func(t *testing.T) {
		t.Parallel()

		cli := new(pointerStringCLI)
		app := conga.New(cli).Args([]string{"--v", "abc"})
		app.RegisterType(parsePointerCode)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "abc", cli.V.String())
	})

	t.Run("unset flag renders empty", func(t *testing.T) {
		t.Parallel()

		cli := new(pointerStringCLI)
		app := conga.New(cli).Args([]string{})
		app.RegisterType(parsePointerCode)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assertx.Nil(t, cli.V.Get())
		assert.Equal(t, "", cli.V.String())
	})
}

func assertEnumUsageRejection(t *testing.T, result classificationRunResult, expectedMessage, expectedNote string) {
	t.Helper()

	assert.Error(t, result.err)
	usageErr := assertx.ErrorAs[*conga.UsageError](t, result.err)
	assert.Equal(t, "app", usageErr.CommandPath())
	assert.Equal(t, expectedMessage, result.err.Error())
	assert.Zero(t, errlines.Origins(result.err))
	assert.Equal(t, expectedNote, errlines.Note(result.err))
	assert.Equal(t, "", errlines.Hint(result.err))
	assert.Equal(t, 2, result.exitCode)
	assert.False(t, result.usageShown)
}

func assertEnumSourceRejection(t *testing.T, result classificationRunResult, expectedMessage, expectedOrigin, expectedNote string) {
	t.Helper()

	assert.Error(t, result.err)
	assertx.NotErrorAs[*conga.UsageError](t, result.err)
	assert.Equal(t, expectedMessage, result.err.Error())
	assert.Equal(t, []string{expectedOrigin}, errlines.Origins(result.err))
	assert.Equal(t, expectedNote, errlines.Note(result.err))
	assert.Equal(t, "", errlines.Hint(result.err))
	assert.Equal(t, 1, result.exitCode)
	assert.False(t, result.usageShown)
}
