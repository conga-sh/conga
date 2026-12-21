package validation_test

import (
	"bytes"
	"net"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/encoded"
)

type Blob []byte

type CustomKey []byte

func (k *CustomKey) UnmarshalText(text []byte) error {
	*k = append([]byte(nil), text...)

	return nil
}

func TestSchema_PlainByteSliceRefused(t *testing.T) {
	t.Parallel()

	const (
		expectedNote = "a []byte value could be text, a list of numbers, or encoded bytes"
		docsSuffix   = " (see https://docs.conga.sh/reference/domain-types/)"

		topUnnamedHint    = "use conga.Bytes, encoded.Hex, encoded.Base64, conga.FileContent, or a named uint8 element type (type Octet uint8)" + docsSuffix
		topNamedHint      = "implement encoding.TextUnmarshaler on the named type, or use conga.Bytes, encoded.Hex, encoded.Base64, conga.FileContent, or a named uint8 element type (type Octet uint8)" + docsSuffix
		nestedUnnamedHint = "use conga.Bytes, encoded.Hex, encoded.Base64, conga.FileContent, or a named type implementing encoding.TextUnmarshaler" + docsSuffix
		nestedNamedHint   = "implement encoding.TextUnmarshaler on the named type, or use conga.Bytes, encoded.Hex, encoded.Base64, or conga.FileContent" + docsSuffix
	)

	t.Run("OptionalFlag[[]byte]", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Data conga.OptionalFlag[[]byte]
		}

		app := conga.New[CLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaRejected(t, err, "struct CLI field Data: unsupported type []byte", expectedNote, topUnnamedHint)
	})

	t.Run("OptionalFlag[[]uint8]", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Data conga.OptionalFlag[[]uint8]
		}

		app := conga.New[CLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaRejected(t, err, "struct CLI field Data: unsupported type []byte", expectedNote, topUnnamedHint)
	})

	t.Run("OptionalArg[[]byte]", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Data conga.OptionalArg[[]byte]
		}

		app := conga.New[CLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaRejected(t, err, "struct CLI field Data: unsupported type []byte", expectedNote, topUnnamedHint)
	})

	t.Run("RequiredFlag[Blob]", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Data conga.RequiredFlag[Blob]
		}

		app := conga.New[CLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaRejected(t, err, "struct CLI field Data: unsupported type validation_test.Blob", expectedNote, topNamedHint)
	})

	t.Run("OptionalFlag[[][]byte]", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Data conga.OptionalFlag[[][]byte]
		}

		app := conga.New[CLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaRejected(t, err, "struct CLI field Data: unsupported element type []byte", expectedNote, nestedUnnamedHint)
	})

	t.Run("OptionalFlag[map[string][]byte]", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Data conga.OptionalFlag[map[string][]byte]
		}

		app := conga.New[CLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaRejected(t, err, "struct CLI field Data: unsupported map value type []byte", expectedNote, nestedUnnamedHint)
	})

	t.Run("OptionalFlag[map[string]Blob]", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Data conga.OptionalFlag[map[string]Blob]
		}

		app := conga.New[CLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaRejected(t, err, "struct CLI field Data: unsupported map value type validation_test.Blob", expectedNote, nestedNamedHint)
	})

	t.Run("OptionalFlag[[]Blob]", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Data conga.OptionalFlag[[]Blob]
		}

		app := conga.New[CLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaRejected(t, err, "struct CLI field Data: unsupported element type validation_test.Blob", expectedNote, nestedNamedHint)
	})

	t.Run("refused with registered uint8 parser", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Data conga.OptionalFlag[[]byte]
		}

		app := conga.New[CLI]().
			RegisterType(func(string) (uint8, error) { return 0, nil }).
			Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaRejected(t, err, "struct CLI field Data: unsupported type []byte", expectedNote, topUnnamedHint)
	})

	t.Run("refused with registered *[]byte parser", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Data conga.OptionalFlag[[]byte]
		}

		app := conga.New[CLI]().
			RegisterType(func(string) (*[]byte, error) { return new([]byte), nil }).
			Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaRejected(t, err, "struct CLI field Data: unsupported type []byte", expectedNote, topUnnamedHint)
	})

	t.Run("nested map value refused even with registered *[]byte parser", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Data conga.OptionalFlag[map[string][]byte]
		}

		app := conga.New[CLI]().
			RegisterType(func(string) (*[]byte, error) { return new([]byte), nil }).
			Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaRejected(t, err, "struct CLI field Data: unsupported map value type []byte", expectedNote, nestedUnnamedHint)
	})

	t.Run("nested slice element refused even with registered *[]byte parser", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Data conga.OptionalFlag[[][]byte]
		}

		app := conga.New[CLI]().
			RegisterType(func(string) (*[]byte, error) { return new([]byte), nil }).
			Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaRejected(t, err, "struct CLI field Data: unsupported element type []byte", expectedNote, nestedUnnamedHint)
	})

	t.Run("plain byte error fires before len tag validation", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			noopRunner

			Data conga.OptionalFlag[[]byte] `len:"99999999999999999999"`
		}

		app := conga.New[CLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaRejected(t, err, "struct CLI field Data: unsupported type []byte", expectedNote, topUnnamedHint)
	})
}

func TestSchema_PointerByteSliceWithParserWorks(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Data conga.OptionalFlag[*[]byte]
	}

	cli := new(CLI)
	app := conga.New(cli).
		RegisterType(func(raw string) (*[]byte, error) {
			value := []byte(raw)

			return &value, nil
		}).
		Args([]string{"--data", "hello"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, []byte("hello"), *cli.Data.Get())
}

func TestSchema_NamedOctetSliceAcceptedAndRendered(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Data conga.OptionalFlag[[]octet] `safe:"true"`
	}

	cli := new(CLI)
	app := conga.New(cli).Args([]string{"--data", "65,66"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, []octet{65, 66}, cli.Data.Get())
	assert.Equal(t, "[65, 66]", cli.Data.String())

	var whyBuffer bytes.Buffer

	whyApp := conga.New[CLI]().
		Name("app").
		Stdout(&whyBuffer).
		EnableWhy().
		Args([]string{"--data", "65,66", "--why"})

	whyErr := whyApp.RunContext(t.Context())

	assert.NoError(t, whyErr)

	output := whyBuffer.String()
	assert.Equal(t,
		"Value provenance for \"app\":\n\n"+
			"  FLAG     VALUE        SOURCE   ENV   CONFIG PATH\n"+
			"  --data   (2 values)   cli      -     data\n"+
			"           ├─ 65\n"+
			"           └─ 66\n",
		output,
	)
}

func TestSchema_ByteSliceAlternativesAccepted(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Octets     conga.OptionalFlag[[]octet]
		IP         conga.OptionalFlag[net.IP]
		File       conga.OptionalFlag[conga.FileContent]
		Bytes      conga.OptionalFlag[conga.Bytes]
		BytesSlice conga.OptionalFlag[[]conga.Bytes]
		Hex        conga.OptionalFlag[encoded.Hex]
		Base64     conga.OptionalFlag[encoded.Base64]
		HexSlice   conga.OptionalFlag[[]encoded.Hex]
		BytesMap   conga.OptionalFlag[map[string]conga.Bytes]
		Key        conga.OptionalFlag[CustomKey]
	}

	cli := new(CLI)
	app := conga.New(cli).Args([]string{
		"--octets", "1,2",
		"--ip", "127.0.0.1",
		"--bytes", "raw",
		"--bytes-slice", "a,b",
		"--hex", "deadbeef",
		"--base64", "aGVsbG8=",
		"--hex-slice", "0x01,0x02",
		"--bytes-map", "k=v",
		"--key", "custom",
	})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, []octet{1, 2}, cli.Octets.Get())
	assert.Equal(t, net.ParseIP("127.0.0.1"), cli.IP.Get())
	assert.Equal(t, conga.Bytes("raw"), cli.Bytes.Get())
	assert.Equal(t, []conga.Bytes{conga.Bytes("a"), conga.Bytes("b")}, cli.BytesSlice.Get())
	assert.Equal(t, encoded.Hex{0xde, 0xad, 0xbe, 0xef}, cli.Hex.Get())
	assert.Equal(t, encoded.Base64("hello"), cli.Base64.Get())
	assert.Equal(t, []encoded.Hex{{0x01}, {0x02}}, cli.HexSlice.Get())
	assert.Equal(t, map[string]conga.Bytes{"k": conga.Bytes("v")}, cli.BytesMap.Get())
	assert.Equal(t, CustomKey("custom"), cli.Key.Get())
}
