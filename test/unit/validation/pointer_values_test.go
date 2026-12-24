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

		assertRejection(t, result, rejection{
			message:     `invalid value "qa" for flag --env`,
			note:        "accepted values: dev, prod",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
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
		assertRejection(t, result, rejection{
			message:  `invalid value "qa" for flag --env`,
			from:     origin,
			note:     "accepted values: dev, prod",
			exitCode: 1,
		})
	})

	t.Run("rejects an unlisted default", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerUnlistedDefaultCLI]().Args([]string{})
		app.RegisterType(parsePointerCode)

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:  `invalid value "qa" for flag --env`,
			from:     "default value",
			note:     "accepted values: dev, prod",
			exitCode: 1,
		})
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
		assertRejection(t, result, rejection{
			message:  `invalid value "qa" for flag --env`,
			from:     origin,
			note:     "accepted values: dev, prod",
			exitCode: 1,
		})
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

		assertRejection(t, result, rejection{
			message:     `invalid value "c" for flag --envs`,
			note:        "accepted values: a, b",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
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

		assertRejection(t, result, rejection{
			message:     `invalid value "c" for argument <v>`,
			note:        "accepted values: a, b",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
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

		assertRejection(t, result, rejection{
			message:     `invalid value "C" for flag --mode`,
			note:        "accepted values: a, b",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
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

		assertRejection(t, result, rejection{
			message:     `invalid value "3" for flag --level`,
			note:        "accepted values: 1, 2",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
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

		assertRejection(t, result, rejection{
			message:     `invalid value "qa" for flag --env`,
			note:        "accepted values: dev, prod",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
	})

	t.Run("rejects a nil slice item", func(t *testing.T) {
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

		assertRejection(t, result, rejection{
			message:     `invalid value "nil" for flag --envs`,
			note:        "accepted values: a, b",
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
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

		assertRejection(t, result, rejection{
			message:     `value "" length 0 is out of range [1..3] for flag --v`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
	})

	t.Run("flag rejects a value out of range", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerLenFlagCLI]().Args([]string{"--v", "abcd"})
		app.RegisterType(parsePointerCode)
		app.RegisterType(parseBytes)

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:     `value "abcd" length 4 is out of range [1..3] for flag --v`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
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

		assertRejection(t, result, rejection{
			message:     `value "abcd" length 4 is out of range [1..3] for argument <codes>`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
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

		assertRejection(t, result, rejection{
			message:     `value "abcdefg" length 7 is out of range [1..6] for flag --data`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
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
