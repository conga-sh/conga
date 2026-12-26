package uri_test

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/uri"
)

type urlCLI struct {
	Pointer conga.OptionalFlag[*url.URL]           `name:"pointer"`
	Value   conga.OptionalFlag[url.URL]            `name:"value"`
	List    conga.OptionalFlag[[]*url.URL]         `name:"list"`
	Table   conga.OptionalFlag[map[string]url.URL] `name:"table"`
}

func (*urlCLI) Run(context.Context, *conga.Session) error { return nil }

// The parser receives only the text of a value, so its result can't depend on
// the source, the positional shape or the command position. The flags here
// cover the shapes a registration resolves: pointer, value, slice and map.
func TestRegisterURL(t *testing.T) {
	t.Parallel()

	accept := func(t *testing.T, args ...string) *urlCLI {
		t.Helper()

		cli := new(urlCLI)
		app := conga.New(cli).Use(uri.RegisterURL).Args(args)

		err := app.Run()

		assert.NoError(t, err)

		return cli
	}

	t.Run("pointer", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--pointer", "https://example.com:8443/api?key=val#section")

		parsed := cli.Pointer.Get()
		assertx.NotNil(t, parsed)
		assert.Equal(t, "https", parsed.Scheme)
		assert.Equal(t, "example.com:8443", parsed.Host)
		assert.Equal(t, "/api", parsed.Path)
		assert.Equal(t, "key=val", parsed.RawQuery)
		assert.Equal(t, "section", parsed.Fragment)
	})

	t.Run("value", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--value", "http://localhost:3000")

		parsed := cli.Value.Get()
		assert.Equal(t, "http", parsed.Scheme)
		assert.Equal(t, "localhost:3000", parsed.Host)
	})

	t.Run("file URL", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--pointer", "file:///etc/hosts")

		assert.Equal(t, "file", cli.Pointer.Get().Scheme)
		assert.Equal(t, "", cli.Pointer.Get().Host)
		assert.Equal(t, "/etc/hosts", cli.Pointer.Get().Path)
	})

	t.Run("surrounding whitespace is trimmed", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--pointer", " https://example.com ")

		assert.Equal(t, "https://example.com", cli.Pointer.Get().String())
	})

	t.Run("slice", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--list", "https://a.example", "--list", "mailto:ops@example.com")

		list := cli.List.Get()
		assert.Equal(t, 2, len(list))
		assert.Equal(t, "https://a.example", list[0].String())
		assert.Equal(t, "mailto:ops@example.com", list[1].String())
	})

	t.Run("map", func(t *testing.T) {
		t.Parallel()

		cli := accept(t, "--table", "api=https://a.example/v1")

		entry := cli.Table.Get()["api"]
		assert.Equal(t, "https://a.example/v1", entry.String())
	})

	rejections := []struct {
		name    string
		raw     string
		message string
		note    string
	}{
		{"empty", "", `invalid URL ""`, ""},
		{"whitespace only", "   ", `invalid URL ""`, ""},
		{"malformed", "://bad", `invalid URL "://bad"`, ""},
		{"invalid port", "http://[fe80::1%en0]:invalid-port", `invalid URL "http://[fe80::1%en0]:invalid-port"`, ""},
		{"padded missing scheme", " example.com ", `invalid URL "example.com"`, "missing scheme, e.g. https://"},
		{"padded malformed", " ://bad ", `invalid URL "://bad"`, ""},
		{"stdin dash", "-", `invalid URL "-"`, "missing scheme, e.g. https://"},
		{"missing scheme", "example.com/path", `invalid URL "example.com/path"`, "missing scheme, e.g. https://"},
	}

	for _, testCase := range rejections {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[urlCLI]().Use(uri.RegisterURL).Args([]string{"--pointer=" + testCase.raw})

			err := app.Run()

			assert.Error(t, err)
			assert.Equal(t, testCase.message+" for flag --pointer", err.Error())

			diagnostic := conga.DiagnosticOf(err)
			assert.Equal(t, testCase.note, diagnostic.Note())
			assert.Equal(t, "", diagnostic.Hint())
			assert.Equal(t, []string(nil), diagnostic.Origins())
			usageError := assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 2, app.ExitCode(err))

			parserError := errors.Unwrap(usageError)
			assert.EqualError(t, parserError, testCase.message)
			assertx.NoErrorCause(t, parserError)
		})
	}

	t.Run("value field missing scheme", func(t *testing.T) {
		t.Parallel()

		app := conga.New[urlCLI]().Use(uri.RegisterURL).Args([]string{"--value", "localhost/path"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `invalid URL "localhost/path" for flag --value`, err.Error())

		diagnostic := conga.DiagnosticOf(err)
		assert.Equal(t, "missing scheme, e.g. https://", diagnostic.Note())
		assert.Equal(t, "", diagnostic.Hint())
		assert.Equal(t, []string(nil), diagnostic.Origins())
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
	})
}
