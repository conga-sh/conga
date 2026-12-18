package config_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/decoder/yaml"
	"github.com/conga-sh/conga/encoded"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

type configBytesCLI struct {
	noopRunner

	Key   conga.OptionalFlag[conga.Bytes]            `name:"key"`
	List  conga.OptionalFlag[[]conga.Bytes]          `name:"list"`
	Table conga.OptionalFlag[map[string]conga.Bytes] `name:"table"`
}

type configHexCLI struct {
	noopRunner

	Key   conga.OptionalFlag[encoded.Hex]            `name:"key"`
	List  conga.OptionalFlag[[]encoded.Hex]          `name:"list"`
	Table conga.OptionalFlag[map[string]encoded.Hex] `name:"table"`
}

type configBase64CLI struct {
	noopRunner

	Key   conga.OptionalFlag[encoded.Base64]            `name:"key"`
	List  conga.OptionalFlag[[]encoded.Base64]          `name:"list"`
	Table conga.OptionalFlag[map[string]encoded.Base64] `name:"table"`
}

func runConfigWithDecoders[T any](t *testing.T, cli *T, fileName, content string) error {
	t.Helper()

	cfgPath := writeConfigFixture(t, fileName, []byte(content))

	return conga.New(cli).
		Name("app").
		RegisterDecoder(".json", json.Decode).
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args(nil).
		RunContext(t.Context())
}

func TestConfig_BytesBindingMatrix(t *testing.T) {
	t.Parallel()

	t.Run("accepted strings and trusted scalars", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name     string
			fileName string
			content  string
			expected conga.Bytes
		}{
			{name: "TOML string", fileName: "config.toml", content: `key = "hello"`, expected: conga.Bytes("hello")},
			{name: "TOML bool", fileName: "config.toml", content: `key = true`, expected: conga.Bytes("true")},
			{name: "JSON string", fileName: "config.json", content: `{"key": "hello"}`, expected: conga.Bytes("hello")},
			{name: "JSON int", fileName: "config.json", content: `{"key": 5}`, expected: conga.Bytes("5")},
			{name: "JSON float", fileName: "config.json", content: `{"key": 1.5}`, expected: conga.Bytes("1.5")},
			{name: "JSON bool", fileName: "config.json", content: `{"key": true}`, expected: conga.Bytes("true")},
			{name: "YAML string", fileName: "config.yaml", content: "key: hello\n", expected: conga.Bytes("hello")},
			{name: "YAML int", fileName: "config.yaml", content: "key: 5\n", expected: conga.Bytes("5")},
			{name: "YAML bool", fileName: "config.yaml", content: "key: true\n", expected: conga.Bytes("true")},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				cli := new(configBytesCLI)
				err := runConfigWithDecoders(t, cli, testCase.fileName, testCase.content)

				assert.NoError(t, err)
				assert.Equal(t, testCase.expected, cli.Key.Get())
				assert.Equal(t, conga.SourceConfig, cli.Key.Source())
			})
		}
	})

	t.Run("rejected scalars lists and nulls", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name     string
			fileName string
			content  string
			message  string
			note     string
			hint     string
		}{
			{
				name:     "TOML integer",
				fileName: "config.toml",
				content:  `key = 5`,
				message:  "invalid bytes value for flag --key",
				note:     "got an integer, but this setting takes a string",
				hint:     "quote the value",
			},
			{
				name:     "TOML float",
				fileName: "config.toml",
				content:  `key = 1.5`,
				message:  "invalid bytes value for flag --key",
				note:     "got a float, but this setting takes a string",
				hint:     "quote the value",
			},
			{
				name:     "TOML date",
				fileName: "config.toml",
				content:  `key = 2026-01-02`,
				message:  "invalid bytes value for flag --key",
				note:     "got a date or time, but this setting takes a string",
				hint:     "quote the value",
			},
			{
				name:     "TOML list",
				fileName: "config.toml",
				content:  `key = [1, 2]`,
				message:  "invalid bytes value for flag --key",
				note:     "got a list",
				hint:     "",
			},
			{
				name:     "TOML list item integer",
				fileName: "config.toml",
				content:  `list = [5]`,
				message:  "invalid bytes value for flag --list",
				note:     "item 1 is an integer, but this setting takes strings",
				hint:     "quote the value",
			},
			{
				name:     "TOML map entry integer",
				fileName: "config.toml",
				content:  "table = {a = 5}\n",
				message:  "invalid bytes value for flag --table",
				note:     `entry "a" is an integer, but this setting takes a string`,
				hint:     "quote the value",
			},
			{
				name:     "JSON list",
				fileName: "config.json",
				content:  `{"key": [1, 2]}`,
				message:  "invalid bytes value for flag --key",
				note:     "got a list",
				hint:     "",
			},
			{
				name:     "JSON null",
				fileName: "config.json",
				content:  `{"key": null}`,
				message:  "invalid bytes value for flag --key",
				note:     "got null",
				hint:     "",
			},
			{
				name:     "YAML list",
				fileName: "config.yaml",
				content:  "key: [1, 2]\n",
				message:  "invalid bytes value for flag --key",
				note:     "got a list",
				hint:     "",
			},
			{
				name:     "YAML null",
				fileName: "config.yaml",
				content:  "key: null\n",
				message:  "invalid bytes value for flag --key",
				note:     "got null",
				hint:     "",
			},
			{
				name:     "YAML tilde null",
				fileName: "config.yaml",
				content:  "key: ~\n",
				message:  "invalid bytes value for flag --key",
				note:     "got null",
				hint:     "",
			},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				cli := new(configBytesCLI)
				err := runConfigWithDecoders(t, cli, testCase.fileName, testCase.content)

				assertx.NotErrorAs[*conga.UsageError](t, err)
				assert.Equal(t, testCase.message, err.Error())
				assert.Equal(t, testCase.note, errlines.Note(err))
				assert.Equal(t, testCase.hint, errlines.Hint(err))
			})
		}
	})
}

func TestConfig_EncodedHexBindingMatrix(t *testing.T) {
	t.Parallel()

	t.Run("accepted strings and trusted scalars", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name     string
			fileName string
			content  string
			expected encoded.Hex
		}{
			{name: "TOML string", fileName: "config.toml", content: `key = "0xdeadbeef"`, expected: encoded.Hex{0xde, 0xad, 0xbe, 0xef}},
			{name: "YAML string", fileName: "config.yaml", content: "key: deadbeef\n", expected: encoded.Hex{0xde, 0xad, 0xbe, 0xef}},
			{name: "JSON string", fileName: "config.json", content: `{"key": "deadbeef"}`, expected: encoded.Hex{0xde, 0xad, 0xbe, 0xef}},
			{name: "JSON even int", fileName: "config.json", content: `{"key": 12}`, expected: encoded.Hex{0x12}},
			{name: "YAML even int", fileName: "config.yaml", content: "key: 12\n", expected: encoded.Hex{0x12}},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				cli := new(configHexCLI)
				err := runConfigWithDecoders(t, cli, testCase.fileName, testCase.content)

				assert.NoError(t, err)
				assert.Equal(t, testCase.expected, cli.Key.Get())
				assert.Equal(t, conga.SourceConfig, cli.Key.Source())
			})
		}
	})

	t.Run("rejected scalars lists and nulls", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name     string
			fileName string
			content  string
			message  string
			note     string
			hint     string
		}{
			{
				name:     "JSON odd int",
				fileName: "config.json",
				content:  `{"key": 5}`,
				message:  `invalid hex value "5" for flag --key`,
				note:     "encoding/hex: odd length hex string",
				hint:     "",
			},
			{
				name:     "YAML odd int",
				fileName: "config.yaml",
				content:  "key: 5\n",
				message:  `invalid hex value "5" for flag --key`,
				note:     "encoding/hex: odd length hex string",
				hint:     "",
			},
			{
				name:     "JSON bool",
				fileName: "config.json",
				content:  `{"key": true}`,
				message:  `invalid hex value "true" for flag --key`,
				note:     "encoding/hex: invalid byte: U+0074 't'",
				hint:     "",
			},
			{
				name:     "TOML bool",
				fileName: "config.toml",
				content:  `key = true`,
				message:  `invalid hex value "true" for flag --key`,
				note:     "encoding/hex: invalid byte: U+0074 't'",
				hint:     "",
			},
			{
				name:     "YAML bool",
				fileName: "config.yaml",
				content:  "key: true\n",
				message:  `invalid hex value "true" for flag --key`,
				note:     "encoding/hex: invalid byte: U+0074 't'",
				hint:     "",
			},
			{
				name:     "TOML integer",
				fileName: "config.toml",
				content:  `key = 5`,
				message:  `invalid hex value for flag --key`,
				note:     "got an integer, but this setting takes a string",
				hint:     "quote the value",
			},
			{
				name:     "TOML float",
				fileName: "config.toml",
				content:  `key = 1.5`,
				message:  `invalid hex value for flag --key`,
				note:     "got a float, but this setting takes a string",
				hint:     "quote the value",
			},
			{
				name:     "TOML date",
				fileName: "config.toml",
				content:  `key = 2026-01-02`,
				message:  `invalid hex value for flag --key`,
				note:     "got a date or time, but this setting takes a string",
				hint:     "quote the value",
			},
			{
				name:     "TOML list item integer",
				fileName: "config.toml",
				content:  `list = [5]`,
				message:  `invalid hex value for flag --list`,
				note:     "item 1 is an integer, but this setting takes strings",
				hint:     "quote the value",
			},
			{
				name:     "TOML map entry integer",
				fileName: "config.toml",
				content:  "table = {a = 5}\n",
				message:  `invalid hex value for flag --table`,
				note:     `entry "a" is an integer, but this setting takes a string`,
				hint:     "quote the value",
			},
			{
				name:     "TOML list",
				fileName: "config.toml",
				content:  `key = [1, 2]`,
				message:  `invalid hex value for flag --key`,
				note:     "got a list",
				hint:     "",
			},
			{
				name:     "JSON null",
				fileName: "config.json",
				content:  `{"key": null}`,
				message:  `invalid hex value for flag --key`,
				note:     "got null",
				hint:     "",
			},
			{
				name:     "YAML null",
				fileName: "config.yaml",
				content:  "key: null\n",
				message:  `invalid hex value for flag --key`,
				note:     "got null",
				hint:     "",
			},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				cli := new(configHexCLI)
				err := runConfigWithDecoders(t, cli, testCase.fileName, testCase.content)

				assertx.NotErrorAs[*conga.UsageError](t, err)
				assert.Equal(t, testCase.message, err.Error())
				assert.Equal(t, testCase.note, errlines.Note(err))
				assert.Equal(t, testCase.hint, errlines.Hint(err))
			})
		}
	})
}

func TestConfig_EncodedBase64BindingMatrix(t *testing.T) {
	t.Parallel()

	t.Run("accepted strings and trusted scalars", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name     string
			fileName string
			content  string
			expected encoded.Base64
		}{
			{name: "TOML string", fileName: "config.toml", content: `key = "aGVsbG8="`, expected: encoded.Base64("hello")},
			{name: "YAML string", fileName: "config.yaml", content: "key: aGVsbG8=\n", expected: encoded.Base64("hello")},
			{name: "JSON string", fileName: "config.json", content: `{"key": "aGVsbG8="}`, expected: encoded.Base64("hello")},
			{name: "JSON two-digit int", fileName: "config.json", content: `{"key": 12}`, expected: encoded.Base64{0xd7}},
			{name: "YAML two-digit int", fileName: "config.yaml", content: "key: 12\n", expected: encoded.Base64{0xd7}},
			{name: "JSON bool", fileName: "config.json", content: `{"key": true}`, expected: encoded.Base64{0xb6, 0xbb, 0x9e}},
			{name: "TOML bool", fileName: "config.toml", content: `key = true`, expected: encoded.Base64{0xb6, 0xbb, 0x9e}},
			{name: "YAML bool", fileName: "config.yaml", content: "key: true\n", expected: encoded.Base64{0xb6, 0xbb, 0x9e}},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				cli := new(configBase64CLI)
				err := runConfigWithDecoders(t, cli, testCase.fileName, testCase.content)

				assert.NoError(t, err)
				assert.Equal(t, testCase.expected, cli.Key.Get())
				assert.Equal(t, conga.SourceConfig, cli.Key.Source())
			})
		}
	})

	t.Run("rejected scalars lists and nulls", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name     string
			fileName string
			content  string
			message  string
			note     string
			hint     string
		}{
			{
				name:     "JSON single-digit int",
				fileName: "config.json",
				content:  `{"key": 5}`,
				message:  `invalid base64 value "5" for flag --key`,
				note:     "illegal base64 data at input byte 0",
				hint:     "",
			},
			{
				name:     "YAML single-digit int",
				fileName: "config.yaml",
				content:  "key: 5\n",
				message:  `invalid base64 value "5" for flag --key`,
				note:     "illegal base64 data at input byte 0",
				hint:     "",
			},
			{
				name:     "TOML integer",
				fileName: "config.toml",
				content:  `key = 5`,
				message:  `invalid base64 value for flag --key`,
				note:     "got an integer, but this setting takes a string",
				hint:     "quote the value",
			},
			{
				name:     "TOML float",
				fileName: "config.toml",
				content:  `key = 1.5`,
				message:  `invalid base64 value for flag --key`,
				note:     "got a float, but this setting takes a string",
				hint:     "quote the value",
			},
			{
				name:     "TOML date",
				fileName: "config.toml",
				content:  `key = 2026-01-02`,
				message:  `invalid base64 value for flag --key`,
				note:     "got a date or time, but this setting takes a string",
				hint:     "quote the value",
			},
			{
				name:     "TOML list item integer",
				fileName: "config.toml",
				content:  `list = [5]`,
				message:  `invalid base64 value for flag --list`,
				note:     "item 1 is an integer, but this setting takes strings",
				hint:     "quote the value",
			},
			{
				name:     "TOML map entry integer",
				fileName: "config.toml",
				content:  "table = {a = 5}\n",
				message:  `invalid base64 value for flag --table`,
				note:     `entry "a" is an integer, but this setting takes a string`,
				hint:     "quote the value",
			},
			{
				name:     "TOML list",
				fileName: "config.toml",
				content:  `key = [1, 2]`,
				message:  `invalid base64 value for flag --key`,
				note:     "got a list",
				hint:     "",
			},
			{
				name:     "JSON null",
				fileName: "config.json",
				content:  `{"key": null}`,
				message:  `invalid base64 value for flag --key`,
				note:     "got null",
				hint:     "",
			},
			{
				name:     "YAML null",
				fileName: "config.yaml",
				content:  "key: null\n",
				message:  `invalid base64 value for flag --key`,
				note:     "got null",
				hint:     "",
			},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				cli := new(configBase64CLI)
				err := runConfigWithDecoders(t, cli, testCase.fileName, testCase.content)

				assertx.NotErrorAs[*conga.UsageError](t, err)
				assert.Equal(t, testCase.message, err.Error())
				assert.Equal(t, testCase.note, errlines.Note(err))
				assert.Equal(t, testCase.hint, errlines.Hint(err))
			})
		}
	})
}
