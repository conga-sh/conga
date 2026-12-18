package binding_test

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/encoded"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

type bytesDocCLI struct {
	noopRunner
	documentBootstrapper

	Key conga.OptionalFlag[conga.Bytes] `name:"key" safe:"true"`
}

type hexDocCLI struct {
	noopRunner
	documentBootstrapper

	Key conga.OptionalFlag[encoded.Hex] `name:"key"`
}

type base64DocCLI struct {
	noopRunner
	documentBootstrapper

	Key conga.OptionalFlag[encoded.Base64] `name:"key"`
}

func TestBinding_BytesNonFileSources(t *testing.T) {
	t.Parallel()

	t.Run("CLI optional value", func(t *testing.T) {
		t.Parallel()

		cli := new(bytesDocCLI)
		app := conga.New(cli).Args([]string{"--key", "raw-secret"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, conga.Bytes("raw-secret"), cli.Key.Get())
		assert.Equal(t, conga.SourceCLI, cli.Key.Source())
	})

	t.Run("CLI empty optional value", func(t *testing.T) {
		t.Parallel()

		cli := new(bytesDocCLI)
		app := conga.New(cli).Args([]string{"--key", ""})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Key.IsSet())
		assert.Zero(t, cli.Key.Get())
		assert.Equal(t, conga.SourceCLI, cli.Key.Source())
	})

	t.Run("CLI empty on RequiredFlag fails", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Key conga.RequiredFlag[conga.Bytes] `name:"key"`
		}

		app := conga.New[CLI]().Args([]string{"--key", ""})

		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "empty value for flag --key", err.Error())
	})

	t.Run("default tag", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Key conga.OptionalFlag[conga.Bytes] `default:"default-bytes" name:"key"`
		}

		cli := new(CLI)
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, conga.Bytes("default-bytes"), cli.Key.Get())
		assert.Equal(t, conga.SourceDefault, cli.Key.Source())
	})

	t.Run("ConfigDocument scalars", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name     string
			write    func(builder conga.ConfigBuilder)
			expected conga.Bytes
		}{
			{
				name:     "String",
				write:    func(builder conga.ConfigBuilder) { builder.String("key", "doc-text") },
				expected: conga.Bytes("doc-text"),
			},
			{
				name:     "Int",
				write:    func(builder conga.ConfigBuilder) { builder.Int("key", 42) },
				expected: conga.Bytes("42"),
			},
			{
				name:     "Bool",
				write:    func(builder conga.ConfigBuilder) { builder.Bool("key", true) },
				expected: conga.Bytes("true"),
			},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				doc := documentWith(func(document *conga.ConfigDocument) {
					testCase.write(document.From("test"))
				})

				cli := &bytesDocCLI{doc: doc}
				app := conga.New(cli).Args(nil)

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, testCase.expected, cli.Key.Get())
				assert.Equal(t, conga.SourceConfig, cli.Key.Source())
			})
		}
	})

	t.Run("ConfigDocument List fails", func(t *testing.T) {
		t.Parallel()

		doc := documentWith(func(document *conga.ConfigDocument) {
			document.From("test").List("key", []string{"a", "b"})
		})

		cli := &bytesDocCLI{doc: doc}
		app := bootstrapApp(cli).Args(nil)

		err := app.RunContext(t.Context())

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "invalid bytes value for flag --key", err.Error())
		assert.Equal(t, "got a list", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("help metavar", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[bytesDocCLI]().Name("app").Stdout(&buffer).Args([]string{"--help"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t,
			"Usage:\n"+
				"  app [flags]\n\n"+
				"Flags:\n"+
				"      --key=BYTES\n"+
				"      --help       Show help\n"+
				"      --version    Show version\n",
			buffer.String(),
		)
	})

	t.Run("why output", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[bytesDocCLI]().Name("app").Stdout(&buffer).EnableWhy().Args([]string{"--key", "visible-bytes", "--why"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t,
			"Value provenance for \"app\":\n\n"+
				"  FLAG    VALUE           SOURCE   ENV   CONFIG PATH\n"+
				"  --key   visible-bytes   cli      -     key\n",
			buffer.String(),
		)
	})

	t.Run("valid len constraint", func(t *testing.T) {
		t.Parallel()

		type lenCLI struct {
			noopRunner

			Key conga.OptionalFlag[conga.Bytes] `len:"1..5" name:"key"`
		}

		cli := new(lenCLI)
		app := conga.New(cli).Args([]string{"--key", "abc"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, conga.Bytes("abc"), cli.Key.Get())
	})

	t.Run("invalid len constraint", func(t *testing.T) {
		t.Parallel()

		type lenCLI struct {
			noopRunner

			Key conga.OptionalFlag[conga.Bytes] `len:"1..5" name:"key"`
		}

		app := conga.New[lenCLI]().Args([]string{"--key", "abcdef"})

		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `value "abcdef" length 6 is out of range [1..5] for flag --key`, err.Error())
	})

	t.Run("valid enum constraint", func(t *testing.T) {
		t.Parallel()

		type enumCLI struct {
			noopRunner

			Key conga.OptionalFlag[conga.Bytes] `enum:"alpha,beta" name:"key"`
		}

		cli := new(enumCLI)
		app := conga.New(cli).Args([]string{"--key", "alpha"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, conga.Bytes("alpha"), cli.Key.Get())
	})

	t.Run("invalid enum constraint", func(t *testing.T) {
		t.Parallel()

		type enumCLI struct {
			noopRunner

			Key conga.OptionalFlag[conga.Bytes] `enum:"alpha,beta" name:"key"`
		}

		app := conga.New[enumCLI]().Args([]string{"--key", "gamma"})

		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid value "gamma" for flag --key`, err.Error())
		assert.Equal(t, "accepted values: alpha, beta", errlines.Note(err))
	})
}

func TestBinding_BytesNonFileSources_Sequential(t *testing.T) {
	t.Run("environment variable", func(t *testing.T) {
		t.Setenv("CONGA_TEST_BYTES_KEY", "env-bytes")

		type CLI struct {
			noopRunner

			Key conga.OptionalFlag[conga.Bytes] `env:"CONGA_TEST_BYTES_KEY" name:"key"`
		}

		cli := new(CLI)
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, conga.Bytes("env-bytes"), cli.Key.Get())
		assert.Equal(t, conga.SourceEnv, cli.Key.Source())
	})
}

func TestBinding_EncodedHexNonFileSources(t *testing.T) {
	t.Parallel()

	t.Run("CLI valid", func(t *testing.T) {
		t.Parallel()

		cli := new(hexDocCLI)
		app := conga.New(cli).Args([]string{"--key", "0xdeadbeef"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, encoded.Hex{0xde, 0xad, 0xbe, 0xef}, cli.Key.Get())
		assert.Equal(t, conga.SourceCLI, cli.Key.Source())
	})

	t.Run("CLI invalid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[hexDocCLI]().Args([]string{"--key", "zz"})

		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid hex value "zz" for flag --key`, err.Error())
		assert.Equal(t, "encoding/hex: invalid byte: U+007A 'z'", errlines.Note(err))
		assert.IsError(t, err, hex.InvalidByteError('z'))
	})

	t.Run("default tag valid", func(t *testing.T) {
		t.Parallel()

		type validCLI struct {
			noopRunner

			Key conga.OptionalFlag[encoded.Hex] `default:"0Xbeef" name:"key"`
		}

		cli := new(validCLI)
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, encoded.Hex{0xbe, 0xef}, cli.Key.Get())
		assert.Equal(t, conga.SourceDefault, cli.Key.Source())
	})

	t.Run("default tag invalid", func(t *testing.T) {
		t.Parallel()

		type badCLI struct {
			noopRunner

			Key conga.OptionalFlag[encoded.Hex] `default:"zz" name:"key"`
		}

		app := conga.New[badCLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid hex value "zz" for flag --key`, err.Error())
		assert.Equal(t, "encoding/hex: invalid byte: U+007A 'z'", errlines.Note(err))
	})

	t.Run("ConfigDocument string", func(t *testing.T) {
		t.Parallel()

		doc := documentWith(func(document *conga.ConfigDocument) {
			document.From("test").String("key", "deadbeef")
		})
		cli := &hexDocCLI{doc: doc}
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, encoded.Hex{0xde, 0xad, 0xbe, 0xef}, cli.Key.Get())
	})

	t.Run("ConfigDocument int", func(t *testing.T) {
		t.Parallel()

		doc := documentWith(func(document *conga.ConfigDocument) {
			document.From("test").Int("key", 12)
		})
		cli := &hexDocCLI{doc: doc}
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, encoded.Hex{0x12}, cli.Key.Get())
	})

	t.Run("ConfigDocument bool", func(t *testing.T) {
		t.Parallel()

		doc := documentWith(func(document *conga.ConfigDocument) {
			document.From("test").Bool("key", true)
		})
		app := bootstrapApp(&hexDocCLI{doc: doc}).Args(nil)

		err := app.RunContext(t.Context())

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid hex value "true" for flag --key`, err.Error())
		assert.Equal(t, "encoding/hex: invalid byte: U+0074 't'", errlines.Note(err))
	})

	t.Run("ConfigDocument list", func(t *testing.T) {
		t.Parallel()

		doc := documentWith(func(document *conga.ConfigDocument) {
			document.From("test").List("key", []string{"ab"})
		})
		app := bootstrapApp(&hexDocCLI{doc: doc}).Args(nil)

		err := app.RunContext(t.Context())

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "invalid hex value for flag --key", err.Error())
		assert.Equal(t, "got a list", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("help metavar and default help text", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[hexDocCLI]().Name("app").Stdout(&buffer).Args([]string{"--help"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t,
			"Usage:\n"+
				"  app [flags]\n\n"+
				"Flags:\n"+
				"      --key=HEX  Hex-encoded bytes (e.g. deadbeef, optional 0x prefix)\n"+
				"      --help     Show help\n"+
				"      --version  Show version\n",
			buffer.String(),
		)
	})
}

func TestBinding_EncodedHexNonFileSources_Sequential(t *testing.T) {
	t.Run("environment variable valid", func(t *testing.T) {
		type CLI struct {
			noopRunner

			Key conga.OptionalFlag[encoded.Hex] `env:"CONGA_TEST_HEX_KEY" name:"key"`
		}

		t.Setenv("CONGA_TEST_HEX_KEY", "cafe")

		cli := new(CLI)
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, encoded.Hex{0xca, 0xfe}, cli.Key.Get())
		assert.Equal(t, conga.SourceEnv, cli.Key.Source())
	})

	t.Run("environment variable invalid", func(t *testing.T) {
		type CLI struct {
			noopRunner

			Key conga.OptionalFlag[encoded.Hex] `env:"CONGA_TEST_HEX_KEY" name:"key"`
		}

		t.Setenv("CONGA_TEST_HEX_KEY", "zz")

		app := conga.New[CLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid hex value "zz" for flag --key`, err.Error())
		assert.Equal(t, "encoding/hex: invalid byte: U+007A 'z'", errlines.Note(err))
	})
}

func TestBinding_EncodedBase64NonFileSources(t *testing.T) {
	t.Parallel()

	t.Run("CLI valid", func(t *testing.T) {
		t.Parallel()

		cli := new(base64DocCLI)
		app := conga.New(cli).Args([]string{"--key", "aGVsbG8="})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, encoded.Base64("hello"), cli.Key.Get())
		assert.Equal(t, conga.SourceCLI, cli.Key.Source())
	})

	t.Run("CLI invalid", func(t *testing.T) {
		t.Parallel()

		app := conga.New[base64DocCLI]().Args([]string{"--key", "a$"})

		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid base64 value "a$" for flag --key`, err.Error())
		assert.Equal(t, "illegal base64 data at input byte 1", errlines.Note(err))
		assert.IsError(t, err, base64.CorruptInputError(1))
	})

	t.Run("default tag valid", func(t *testing.T) {
		t.Parallel()

		type validCLI struct {
			noopRunner

			Key conga.OptionalFlag[encoded.Base64] `default:"aGVsbG8=" name:"key"`
		}

		cli := new(validCLI)
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, encoded.Base64("hello"), cli.Key.Get())
		assert.Equal(t, conga.SourceDefault, cli.Key.Source())
	})

	t.Run("default tag invalid", func(t *testing.T) {
		t.Parallel()

		type badCLI struct {
			noopRunner

			Key conga.OptionalFlag[encoded.Base64] `default:"a$" name:"key"`
		}

		app := conga.New[badCLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid base64 value "a$" for flag --key`, err.Error())
		assert.Equal(t, "illegal base64 data at input byte 1", errlines.Note(err))
	})

	t.Run("ConfigDocument string", func(t *testing.T) {
		t.Parallel()

		doc := documentWith(func(document *conga.ConfigDocument) {
			document.From("test").String("key", "aGVsbG8=")
		})
		cli := &base64DocCLI{doc: doc}
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, encoded.Base64("hello"), cli.Key.Get())
	})

	t.Run("ConfigDocument int", func(t *testing.T) {
		t.Parallel()

		doc := documentWith(func(document *conga.ConfigDocument) {
			document.From("test").Int("key", 12)
		})
		cli := &base64DocCLI{doc: doc}
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, encoded.Base64{0xd7}, cli.Key.Get())
	})

	t.Run("ConfigDocument bool", func(t *testing.T) {
		t.Parallel()

		doc := documentWith(func(document *conga.ConfigDocument) {
			document.From("test").Bool("key", true)
		})
		cli := &base64DocCLI{doc: doc}
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, encoded.Base64{0xb6, 0xbb, 0x9e}, cli.Key.Get())
	})

	t.Run("ConfigDocument list", func(t *testing.T) {
		t.Parallel()

		doc := documentWith(func(document *conga.ConfigDocument) {
			document.From("test").List("key", []string{"ab"})
		})
		app := bootstrapApp(&base64DocCLI{doc: doc}).Args(nil)

		err := app.RunContext(t.Context())

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "invalid base64 value for flag --key", err.Error())
		assert.Equal(t, "got a list", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("help metavar and default help text", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[base64DocCLI]().Name("app").Stdout(&buffer).Args([]string{"--help"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t,
			"Usage:\n"+
				"  app [flags]\n\n"+
				"Flags:\n"+
				"      --key=BASE64  Base64-encoded bytes (standard or URL-safe)\n"+
				"      --help        Show help\n"+
				"      --version     Show version\n",
			buffer.String(),
		)
	})
}

func TestBinding_EncodedBase64NonFileSources_Sequential(t *testing.T) {
	t.Run("environment variable valid", func(t *testing.T) {
		type CLI struct {
			noopRunner

			Key conga.OptionalFlag[encoded.Base64] `env:"CONGA_TEST_BASE64_KEY" name:"key"`
		}

		t.Setenv("CONGA_TEST_BASE64_KEY", "aGVsbG8=")

		cli := new(CLI)
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, encoded.Base64("hello"), cli.Key.Get())
		assert.Equal(t, conga.SourceEnv, cli.Key.Source())
	})

	t.Run("environment variable invalid", func(t *testing.T) {
		type CLI struct {
			noopRunner

			Key conga.OptionalFlag[encoded.Base64] `env:"CONGA_TEST_BASE64_KEY" name:"key"`
		}

		t.Setenv("CONGA_TEST_BASE64_KEY", "a$")

		app := conga.New[CLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid base64 value "a$" for flag --key`, err.Error())
		assert.Equal(t, "illegal base64 data at input byte 1", errlines.Note(err))
	})
}
