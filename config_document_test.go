package conga_test

import (
	"bytes"
	"context"
	"encoding"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

type documentPrecedenceCLI struct {
	noopRunner

	Host   conga.OptionalFlag[string] `default:"localhost" env:"CONGA_TEST_DOCUMENT_HOST"`
	Port   conga.OptionalFlag[int]    `default:"8000"`
	Region conga.OptionalFlag[string] `default:"eu"`
}

func (c *documentPrecedenceCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("embedded").String("host", "document.example.com").Int("port", 9000)
	handle.SetConfig(document)

	return nil
}

func TestConfigDocument_Precedence(t *testing.T) {
	t.Parallel()

	t.Run("document overrides the default", func(t *testing.T) {
		t.Parallel()

		cli := &documentPrecedenceCLI{}
		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "document.example.com", cli.Host.Get())
		assert.Equal(t, conga.SourceConfig, cli.Host.Source())
		assert.Equal(t, 9000, cli.Port.Get())
		assert.Equal(t, conga.SourceConfig, cli.Port.Source())
		assert.Equal(t, "eu", cli.Region.Get())
		assert.Equal(t, conga.SourceDefault, cli.Region.Source())
	})

	t.Run("command line overrides the document", func(t *testing.T) {
		t.Parallel()

		cli := &documentPrecedenceCLI{}
		app := conga.New(cli).
			Args([]string{"--host", "cli.example.com"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "cli.example.com", cli.Host.Get())
		assert.Equal(t, conga.SourceCLI, cli.Host.Source())
		assert.Equal(t, 9000, cli.Port.Get())
		assert.Equal(t, conga.SourceConfig, cli.Port.Source())
	})
}

func TestConfigDocument_Precedence_Sequential(t *testing.T) {
	t.Run("environment overrides the document", func(t *testing.T) {
		t.Setenv("CONGA_TEST_DOCUMENT_HOST", "env.example.com")

		cli := &documentPrecedenceCLI{}
		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "env.example.com", cli.Host.Get())
		assert.Equal(t, conga.SourceEnv, cli.Host.Source())
		assert.Equal(t, 9000, cli.Port.Get())
		assert.Equal(t, conga.SourceConfig, cli.Port.Source())
	})
}

// assertDocumentError checks a rejection that comes from a document: the exact
// message, the note, the origins and no hint, exit code 1, and no usage error.
func assertDocumentError[T any](t *testing.T, app *conga.App[T], err error, message, note string, origins []string) {
	t.Helper()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, message, err.Error())
	assert.Equal(t, note, errlines.Note(err))
	assert.Equal(t, origins, errlines.Origins(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

type documentScalarsCLI struct {
	noopRunner

	document *conga.ConfigDocument

	Name      conga.OptionalFlag[string]
	Host      conga.OptionalFlag[string]
	Verbose   conga.OptionalFlag[bool]
	Count     conga.OptionalFlag[int64]
	Small     conga.OptionalFlag[int8]
	Limit     conga.OptionalFlag[uint64]
	Byte      conga.OptionalFlag[uint8]
	Ratio     conga.OptionalFlag[float64]
	Single    conga.OptionalFlag[float32]
	Timeout   conga.OptionalFlag[time.Duration]
	Port      conga.OptionalFlag[int] `default:"8000"`
	Verbosity conga.Counter           `short:"v"`
}

func (c *documentScalarsCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func TestConfigDocument_ScalarValues(t *testing.T) {
	t.Parallel()

	t.Run("typed value methods bind", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("embedded").
			String("name", "web").
			Bool("verbose", true).
			Int("count", int64(-9000000000)).
			Int("small", int8(-8)).
			Uint("limit", uint64(18446744073709551615)).
			Uint("byte", uint8(255)).
			Float("ratio", 0.25).
			Float("single", float32(0.1)).
			Duration("timeout", 90*time.Minute)

		cli := &documentScalarsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "web", cli.Name.Get())
		assert.True(t, cli.Verbose.Get())
		assert.Equal(t, int64(-9000000000), cli.Count.Get())
		assert.Equal(t, int8(-8), cli.Small.Get())
		assert.Equal(t, uint64(18446744073709551615), cli.Limit.Get())
		assert.Equal(t, uint8(255), cli.Byte.Get())
		assert.Equal(t, 0.25, cli.Ratio.Get())
		assert.Equal(t, float32(0.1), cli.Single.Get())
		assert.Equal(t, 90*time.Minute, cli.Timeout.Get())
		assert.Equal(t, conga.SourceConfig, cli.Timeout.Source())
	})

	t.Run("counter binds from a string", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("embedded").String("verbosity", "2")

		cli := &documentScalarsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 2, cli.Verbosity.Get())
		assert.Equal(t, conga.SourceConfig, cli.Verbosity.Source())
	})

	t.Run("repeated string last value wins", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("first").String("host", "first.example.com")
		document.From("second").String("host", "second.example.com")

		cli := &documentScalarsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "second.example.com", cli.Host.Get())
	})

	t.Run("empty string follows the field parser", func(t *testing.T) {
		t.Parallel()

		// An empty string in a ConfigDocument reaches the field's parser, which
		// decides.
		document := &conga.ConfigDocument{}
		document.From("taskrc").String("port", "")

		cli := &documentScalarsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`invalid integer value "" for flag --port`,
			"",
			[]string{`config key "port" set by taskrc`},
		)
	})
}

type documentStoredTextCLI struct {
	noopRunner

	document *conga.ConfigDocument

	Int     conga.OptionalFlag[string]
	Int16   conga.OptionalFlag[string]
	Int32   conga.OptionalFlag[string]
	Uint    conga.OptionalFlag[string]
	Uint16  conga.OptionalFlag[string]
	Uint32  conga.OptionalFlag[string]
	Float32 conga.OptionalFlag[string]
	Float64 conga.OptionalFlag[string]
	Decimal conga.OptionalFlag[string]
	Timeout conga.OptionalFlag[string]
	False   conga.OptionalFlag[string]
	Empty   conga.OptionalFlag[string] `default:"unset"`
	Host    conga.OptionalFlag[string]
	Addr    conga.OptionalFlag[netip.Addr]
}

func (c *documentStoredTextCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func documentByteSize(t *testing.T, text string) conga.ByteSize {
	t.Helper()

	var size conga.ByteSize

	assert.NoError(t, size.UnmarshalText([]byte(text)))

	return size
}

func TestConfigDocument_StoredText(t *testing.T) {
	t.Parallel()

	t.Run("typed value methods format the stored text", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("embedded").
			Int("int", 42).
			Int("int16", int16(-16)).
			Int("int32", int32(32)).
			Uint("uint", uint(8080)).
			Uint("uint16", uint16(65535)).
			Uint("uint32", uint32(7)).
			Float("float32", float32(0.1)).
			Float("float64", 1.5).
			Float("decimal", 1.0).
			Duration("timeout", 5*time.Second).
			Bool("false", false).
			String("empty", "")

		cli := &documentStoredTextCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "42", cli.Int.Get())
		assert.Equal(t, "-16", cli.Int16.Get())
		assert.Equal(t, "32", cli.Int32.Get())
		assert.Equal(t, "8080", cli.Uint.Get())
		assert.Equal(t, "65535", cli.Uint16.Get())
		assert.Equal(t, "7", cli.Uint32.Get())
		assert.Equal(t, "0.1", cli.Float32.Get())
		assert.Equal(t, "1.5", cli.Float64.Get())
		assert.Equal(t, "1", cli.Decimal.Get())
		assert.Equal(t, "5s", cli.Timeout.Get())
		assert.Equal(t, "false", cli.False.Get())
		assert.Equal(t, "", cli.Empty.Get())
		assert.Equal(t, conga.SourceConfig, cli.Empty.Source())
	})

	marshaled := []struct {
		name  string
		value encoding.TextMarshaler
		want  string
	}{
		{"net.IP", net.IPv4(10, 0, 0, 1), "10.0.0.1"},
		{"nil net.IP marshals to empty", net.IP(nil), ""},
		{"time.Time", time.Date(2026, 2, 1, 3, 4, 5, 0, time.UTC), "2026-02-01T03:04:05Z"},
		{"netip.Addr", netip.MustParseAddr("192.0.2.7"), "192.0.2.7"},
		{"conga.ByteSize", documentByteSize(t, "2KiB"), "2KiB"},
	}

	for _, testCase := range marshaled {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			document := &conga.ConfigDocument{}
			document.From("embedded").Text("host", testCase.value)

			cli := &documentStoredTextCLI{}
			cli.document = document

			app := conga.New(cli).
				Args([]string{})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, testCase.want, cli.Host.Get())
			assert.Equal(t, conga.SourceConfig, cli.Host.Source())
		})
	}

	t.Run("text of a zero value binds it", func(t *testing.T) {
		t.Parallel()

		// The zero netip.Addr renders "", and its parser accepts "",
		// so the zero value binds from the document tier.
		document := &conga.ConfigDocument{}
		document.From("taskrc").Text("addr", netip.Addr{})

		cli := &documentStoredTextCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Addr.IsSet())
		assert.Equal(t, netip.Addr{}, cli.Addr.Get())
		assert.Equal(t, conga.SourceConfig, cli.Addr.Source())
	})
}

// documentFailingText is a TextMarshaler whose MarshalText fails.
type documentFailingText struct{ err error }

func (t documentFailingText) MarshalText() ([]byte, error) { return nil, t.err }

type documentTextErrorCLI struct {
	noopRunner

	document *conga.ConfigDocument

	Host conga.OptionalFlag[string]
}

func (c *documentTextErrorCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func TestConfigDocument_TextMarshalError(t *testing.T) {
	t.Parallel()

	errBoom := errors.New("boom")
	badTime := time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	badMessage := "Time.MarshalText: year outside of range [0,9999]"

	t.Run("labeled", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Text("host", badTime)

		cli := &documentTextErrorCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err, badMessage, "", []string{`config key "host" set by taskrc`})
	})

	t.Run("scoped", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("f.yaml").Scope("dev").Text("host", badTime)

		cli := &documentTextErrorCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err, badMessage, "", []string{`config key "host" set by f.yaml › dev`})
	})

	t.Run("empty origin", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("").Text("host", badTime)

		cli := &documentTextErrorCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err, badMessage, "", []string{`config key "host"`})
	})

	t.Run("empty key", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Text("", badTime)

		cli := &documentTextErrorCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err, badMessage, "", []string{`config key "" set by taskrc`})
	})

	t.Run("nested section", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Section("deploy").Text("when", badTime)

		cli := &documentTextErrorCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err, badMessage, "", []string{`config key "deploy.when" set by taskrc`})
	})

	t.Run("custom marshaler", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Text("host", documentFailingText{err: errBoom})

		cli := &documentTextErrorCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err, "boom", "", []string{`config key "host" set by taskrc`})
		assert.IsError(t, err, errBoom)
	})
}

type documentListsCLI struct {
	noopRunner

	document *conga.ConfigDocument

	Tags    conga.OptionalFlag[[]string] `default:"default"`
	Regions conga.OptionalFlag[[]string]
}

func (c *documentListsCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func TestConfigDocument_Lists(t *testing.T) {
	t.Parallel()

	t.Run("document supplies the list", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("embedded").List("tags", []string{"alpha", "beta"})

		cli := &documentListsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []string{"alpha", "beta"}, cli.Tags.Get())
		assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
	})

	t.Run("command line overrides the document", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("embedded").
			List("tags", []string{"alpha", "beta"}).
			List("regions", []string{"eu", "us"})

		cli := &documentListsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{
				"--tags", "cli-one",
				"--tags", "cli-two",
			})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []string{"cli-one", "cli-two"}, cli.Tags.Get())
		assert.Equal(t, conga.SourceCLI, cli.Tags.Source())
		assert.Equal(t, []string{"eu", "us"}, cli.Regions.Get())
		assert.Equal(t, conga.SourceConfig, cli.Regions.Source())
	})

	itemCases := []struct {
		name  string
		items []string
		want  []string
	}{
		{"strings keep commas", []string{"a,b", "c"}, []string{"a,b", "c"}},
		{"keeps spaces", []string{" a ", "b"}, []string{" a ", "b"}},
		{"empty strings", []string{"a", ""}, []string{"a", ""}},
		{"nil list is an empty list", nil, []string{}},
		{"empty list", []string{}, []string{}},
	}

	for _, testCase := range itemCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			document := &conga.ConfigDocument{}
			document.From("embedded").List("tags", testCase.items)

			cli := &documentListsCLI{}
			cli.document = document

			app := conga.New(cli).
				Args([]string{})

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, testCase.want, cli.Tags.Get())
			assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
		})
	}

	t.Run("string splits like the command line", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("embedded").String("tags", " a , b ")

		cli := &documentListsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []string{"a", "b"}, cli.Tags.Get())
		assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
	})

	t.Run("list is copied when written", func(t *testing.T) {
		t.Parallel()

		items := []string{"a", "b"}
		document := &conga.ConfigDocument{}
		document.From("embedded").List("tags", items)
		items[0] = "changed"

		cli := &documentListsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []string{"a", "b"}, cli.Tags.Get())
	})

	t.Run("nil list clears an optional list", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("one").List("tags", []string{"a"})
		document.From("two").List("tags", nil)

		cli := &documentListsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []string{}, cli.Tags.Get())
		assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
	})

	t.Run("map for a list flag is rejected", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Map("tags", map[string]string{"a": "b"})

		cli := &documentListsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`invalid string value for flag --tags`,
			"got a map",
			[]string{`config key "tags" set by taskrc`},
		)
	})
}

type documentMapEntriesCLI struct {
	noopRunner

	document *conga.ConfigDocument

	Headers conga.OptionalFlag[map[string]string]
}

func (c *documentMapEntriesCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func TestConfigDocument_MapEntries(t *testing.T) {
	t.Parallel()

	t.Run("command line merges with the document", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Map("headers", map[string]string{"region": "eu", "shared": "document"})

		cli := &documentMapEntriesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{
				"--headers", "shared=cli",
				"--headers", "team=core",
			})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"region": "eu", "shared": "cli", "team": "core"}, cli.Headers.Get())
		assert.Equal(t, conga.SourceCLI, cli.Headers.Source())
	})

	t.Run("section stringifies typed entries", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Section("headers").String("Region", "eu").Int("team", 3)

		cli := &documentMapEntriesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"Region": "eu", "team": "3"}, cli.Headers.Get())
		assert.Equal(t, conga.SourceConfig, cli.Headers.Source())
	})

	t.Run("section records a map entry", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Section("headers").String("region", "eu")

		cli := &documentMapEntriesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"region": "eu"}, cli.Headers.Get())
		assert.Equal(t, conga.SourceConfig, cli.Headers.Source())
	})

	t.Run("section overlays an earlier map", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("base").Map("headers", map[string]string{"region": "eu", "shared": "base"})
		document.From("workspace").Section("headers").String("shared", "overlay")

		cli := &documentMapEntriesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"region": "eu", "shared": "overlay"}, cli.Headers.Get())
	})

	t.Run("map write merges with earlier entries", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("overlay").Section("headers").String("region", "eu")
		document.From("replacement").Map("headers", map[string]string{"team": "core"})

		cli := &documentMapEntriesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"region": "eu", "team": "core"}, cli.Headers.Get())
	})

	t.Run("repeated section entry last value wins", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("first").Section("headers").String("region", "eu")
		document.From("second").Section("headers").String("region", "us")

		cli := &documentMapEntriesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"region": "us"}, cli.Headers.Get())
	})

	t.Run("dotted entry keys are not split", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("f.yaml").Section("headers").String("app.kubernetes.io/name", "web")

		cli := &documentMapEntriesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"app.kubernetes.io/name": "web"}, cli.Headers.Get())
	})

	t.Run("mixed writes keep chronological order", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("one").Section("headers").String("a", "1")
		document.From("two").String("headers", "a=2,b=2")
		document.From("three").Section("headers").String("a", "3")

		cli := &documentMapEntriesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "3", "b": "2"}, cli.Headers.Get())
	})

	t.Run("list of flat tokens", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").List("headers", []string{"a=1", "b=2"})

		cli := &documentMapEntriesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.Headers.Get())
	})

	t.Run("string of flat tokens", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").String("headers", "a=1,b=2")

		cli := &documentMapEntriesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.Headers.Get())
	})

	// An empty map write (a nil map, an empty map, or a bare Section) writes
	// nothing, so it binds nothing and is not an error.
	t.Run("bare section writes nothing", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("one").Section("headers")

		cli := &documentMapEntriesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, conga.SourceNone, cli.Headers.Source())
	})

	t.Run("nil map writes nothing", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("one").Map("headers", nil)

		cli := &documentMapEntriesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, conga.SourceNone, cli.Headers.Source())
	})

	t.Run("empty map writes nothing", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("one").Map("headers", map[string]string{})

		cli := &documentMapEntriesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, conga.SourceNone, cli.Headers.Source())
	})
}

type documentRejectedMapsCLI struct {
	noopRunner

	document *conga.ConfigDocument

	Headers conga.OptionalFlag[map[string]string]
}

func (c *documentRejectedMapsCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func TestConfigDocument_RejectedMapEntries(t *testing.T) {
	t.Parallel()

	t.Run("paths with dots do not collide", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("one").Section("headers").Section("a.b").String("c", "x")
		document.From("two").Section("headers").Section("a").String("b.c", "y")

		cli := &documentRejectedMapsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`invalid string value for flag --headers`,
			`entry "a.b" is a map`,
			[]string{`config key "headers" set by one`},
		)
	})

	t.Run("list inside a map entry", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Section("headers").List("api", []string{"x"})

		cli := &documentRejectedMapsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`invalid string value for flag --headers`,
			`entry "api" is a list`,
			[]string{`config key "headers" set by taskrc`},
		)
	})

	t.Run("list of nil on a map flag", func(t *testing.T) {
		t.Parallel()

		// List("headers", nil) writes an empty list, and the list
		// form for a map contributes nothing.
		document := &conga.ConfigDocument{}
		document.From("taskrc").List("headers", nil)

		cli := &documentRejectedMapsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			"empty value for flag --headers",
			"a map merges with lower sources, so [] changes nothing",
			[]string{`config key "headers" set by taskrc`},
		)
	})

	t.Run("empty section entry key", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Section("headers").String("", "x")

		cli := &documentRejectedMapsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`invalid string key for flag --headers`,
			"key is empty",
			[]string{`config key "headers" set by taskrc`},
		)
	})

	t.Run("empty map entry key", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Map("headers", map[string]string{"": "x"})

		cli := &documentRejectedMapsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`invalid string key for flag --headers`,
			"key is empty",
			[]string{`config key "headers" set by taskrc`},
		)
	})

	t.Run("unknown section is not a usage error", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Section("header").String("region", "eu")

		cli := &documentRejectedMapsCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown section "header" in command "app"`, err.Error())
		assert.Equal(t, `did you mean "headers"?`, errlines.Hint(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, []string{`set by taskrc`}, errlines.Origins(err))
	})
}

type documentScalarShapesCLI struct {
	noopRunner

	document *conga.ConfigDocument

	Host   conga.OptionalFlag[string]
	Port   conga.OptionalFlag[int]
	Secret conga.OptionalFlag[string] `config:"-"`
}

func (c *documentScalarShapesCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func TestConfigDocument_RejectedScalarShapes(t *testing.T) {
	t.Parallel()

	t.Run("section on a scalar flag", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Section("port").Int("http", 8080)

		cli := &documentScalarShapesCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`invalid integer value for flag --port`,
			"got a map",
			[]string{`config key "port" set by taskrc`},
		)
	})

	t.Run("map for a scalar flag", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Map("host", map[string]string{"a": "b"})

		cli := &documentScalarShapesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`invalid string value for flag --host`,
			"got a map",
			[]string{`config key "host" set by taskrc`},
		)
	})

	t.Run("list for a scalar flag without an origin names only the key", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("").List("port", []string{"1", "2"})

		cli := &documentScalarShapesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`invalid integer value for flag --port`,
			"got a list",
			[]string{`config key "port"`},
		)
	})

	t.Run("shape error names the scoped origin", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("pipeline.yaml").Scope("deploy step").List("host", []string{"a"})

		cli := &documentScalarShapesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`invalid string value for flag --host`,
			"got a list",
			[]string{`config key "host" set by pipeline.yaml › deploy step`},
		)
	})

	t.Run("excluded flag is rejected", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").String("secret", "leaked")

		cli := &documentScalarShapesCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`key "secret" is excluded from config files in command "app"`,
			"",
			[]string{`set by taskrc`},
		)
	})
}

type documentNamespacesCLI struct {
	noopRunner

	document *conga.ConfigDocument

	AppHost          conga.OptionalFlag[string]            `config:"app.host"`
	AppPort          conga.OptionalFlag[int]               `config:"app.port"`
	DatabaseHost     conga.OptionalFlag[string]            `config:"db.host"`
	DatabasePoolMax  conga.OptionalFlag[int]               `config:"db.pool.max"        default:"1"`
	NetworkPort      conga.OptionalFlag[int]               `config:"network.port"       default:"80"`
	MetaLabels       conga.OptionalFlag[map[string]string] `config:"meta.labels"`
	DeployMetaLabels conga.OptionalFlag[map[string]string] `config:"deploy.meta.labels"`
}

func (c *documentNamespacesCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func TestConfigDocument_Namespaces(t *testing.T) {
	t.Parallel()

	t.Run("section binds a namespaced flag", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Section("network").Int("port", 9090)

		cli := &documentNamespacesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 9090, cli.NetworkPort.Get())
		assert.Equal(t, conga.SourceConfig, cli.NetworkPort.Source())
	})

	t.Run("nested sections bind multi-level namespaces", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		database := document.From("f.yaml").Section("db")
		database.Section("pool").Int("max", 5)
		database.String("host", "db1")

		cli := &documentNamespacesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 5, cli.DatabasePoolMax.Get())
		assert.Equal(t, "db1", cli.DatabaseHost.Get())
	})

	t.Run("map under a dotted tag uses the section", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("f.yaml").Section("meta").Map("labels", map[string]string{"b": "2", "a": "1"})

		cli := &documentNamespacesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.MetaLabels.Get())
	})

	t.Run("depth three map", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		meta := document.From("f.yaml").Section("deploy").Section("meta")
		meta.Map("labels", map[string]string{"a": "1", "b": "2"})

		cli := &documentNamespacesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.DeployMetaLabels.Get())
	})

	t.Run("depth three sibling writes", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		labels := document.From("f.yaml").Section("deploy").Section("meta").Section("labels")
		labels.String("a", "1")
		labels.String("b", "2")

		cli := &documentNamespacesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.DeployMetaLabels.Get())
	})

	t.Run("keys in one section keep independent origins", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("one.yaml").Scope("s1").Section("app").String("host", "h")
		document.From("two.yaml").Scope("s2").Section("app").Int("port", 9)

		cli := &documentNamespacesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "one.yaml › s1", cli.AppHost.SourceDetail())
		assert.Equal(t, "two.yaml › s2", cli.AppPort.SourceDetail())
	})

	t.Run("map entries are written in sorted key order", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Map("network", map[string]string{"zeta": "1", "mid": "2", "alpha": "3"})

		cli := &documentNamespacesCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err, `unknown key "alpha" in namespace "network"`, "", []string{`set by taskrc`})
	})
}

type documentSubcommandsDeploy struct {
	Replicas conga.OptionalFlag[int]    `default:"1"`
	Region   conga.OptionalFlag[string] `default:"us"`
	Labels   conga.OptionalFlag[map[string]string]
}

func (s *documentSubcommandsDeploy) Run(_ context.Context, session *conga.Session) error {
	session.Root[documentSubcommandsCLI]().loaded = session.LoadedConfigFiles()

	return nil
}

type documentSubcommandsCLI struct {
	noopRunner

	document *conga.ConfigDocument

	Deploy conga.Command[documentSubcommandsDeploy]

	loaded []string
}

func (c *documentSubcommandsCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func TestConfigDocument_Subcommands(t *testing.T) {
	t.Parallel()

	t.Run("section binds a subcommand flag", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Section("deploy").Int("replicas", 3)

		cli := &documentSubcommandsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{"deploy"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 3, cli.Deploy.Get().Replicas.Get())
		assert.Equal(t, conga.SourceConfig, cli.Deploy.Get().Replicas.Source())
	})

	t.Run("map inside a subcommand section", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Section("deploy").Section("labels").String("app", "web")

		cli := &documentSubcommandsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{"deploy"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"app": "web"}, cli.Deploy.Get().Labels.Get())
		assert.Equal(t, conga.SourceConfig, cli.Deploy.Get().Labels.Source())
	})

	t.Run("keys in one subcommand section keep independent origins", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("one").Scope("s1").Section("deploy").Int("replicas", 3)
		document.From("two").Section("deploy").String("region", "eu")

		cli := &documentSubcommandsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{"deploy"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 3, cli.Deploy.Get().Replicas.Get())
		assert.Equal(t, "eu", cli.Deploy.Get().Region.Get())
		assert.Equal(t, "one › s1", cli.Deploy.Get().Replicas.SourceDetail())
		assert.Equal(t, "two", cli.Deploy.Get().Region.SourceDetail())
		assert.Equal(t, []string{"one", "two"}, cli.loaded)
	})

	t.Run("builders are values", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		base := document.From("f.yaml")
		scoped := base.Scope("deploy step")
		section := scoped.Section("deploy")

		section.Int("replicas", 3)
		base.String("other", "")

		cli := &documentSubcommandsCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			Args([]string{"deploy"})

		err := app.Run()

		assertDocumentError(t, app, err, `unknown key "other" in command "app"`, "", []string{`set by f.yaml`})
	})
}

type documentOriginsCLI struct {
	document *conga.ConfigDocument

	Host    conga.OptionalFlag[string] `default:"localhost"`
	Port    conga.OptionalFlag[int]    `default:"8000"`
	Headers conga.OptionalFlag[map[string]string]

	loaded    []string
	candidate []string
}

func (c *documentOriginsCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func (c *documentOriginsCLI) Run(_ context.Context, session *conga.Session) error {
	c.loaded = session.LoadedConfigFiles()
	c.candidate = session.CandidateConfigFiles()

	return nil
}

func TestConfigDocument_Origins(t *testing.T) {
	t.Parallel()

	t.Run("source detail reports the origin", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("profile dev").Int("port", 7100)

		cli := &documentOriginsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, conga.SourceConfig, cli.Port.Source())
		assert.Equal(t, "profile dev", cli.Port.SourceDetail())
	})

	t.Run("source detail falls back to the config key", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("").Int("port", 7100)

		cli := &documentOriginsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, conga.SourceConfig, cli.Port.Source())
		assert.Equal(t, "port", cli.Port.SourceDetail())
	})

	t.Run("scope replaces the earlier scope", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("f.yaml").Scope("a").Scope("b").String("host", "h")

		cli := &documentOriginsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "f.yaml › b", cli.Host.SourceDetail())
	})

	t.Run("empty scope clears the scope", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("f.yaml").Scope("a").Scope("").String("host", "h")

		cli := &documentOriginsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "f.yaml", cli.Host.SourceDetail())
	})

	t.Run("scope is ignored without an origin", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("").Scope("dev").String("host", "h")

		cli := &documentOriginsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "host", cli.Host.SourceDetail())
	})

	t.Run("session accessors report origins", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").String("host", "document.example.com")
		document.From("embedded").Int("port", 9200)

		cli := &documentOriginsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []string{"taskrc", "embedded"}, cli.loaded)
		assert.Equal(t, []string{"taskrc", "embedded"}, cli.candidate)
	})

	t.Run("session accessors exclude the scope", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Scope("profile dev").String("host", "document.example.com")
		document.From("taskrc").Scope("profile prod").Int("port", 9200)

		cli := &documentOriginsCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []string{"taskrc"}, cli.loaded)
		assert.Equal(t, []string{"taskrc"}, cli.candidate)
	})

	t.Run("why reports origins", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		document := &conga.ConfigDocument{}
		document.From("taskrc").Map("headers", map[string]string{"region": "eu"})

		cli := &documentOriginsCLI{}
		cli.document = document

		app := conga.New(cli).
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyConfigDocumentOrigins, stdoutBuffer.String())
	})

	t.Run("scoped origin separates detail from the config path", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		document := &conga.ConfigDocument{}
		document.From("pipeline.local.yaml").Scope("pipeline deploy").Int("port", 9200)

		cli := &documentOriginsCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "pipeline.local.yaml › pipeline deploy", cli.Port.SourceDetail())
		assert.Equal(t, goldenWhyConfigDocumentScopedOrigin, stdoutBuffer.String())
	})

	t.Run("scoped section separates detail from the config path", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		document := &conga.ConfigDocument{}
		document.From("taskrc").Scope("profile dev").Section("headers").String("region", "eu")

		cli := &documentOriginsCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyConfigDocumentScopedSection, stdoutBuffer.String())
	})

	t.Run("scoped origin with a slash and colliding basenames", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		prodPath := filepath.FromSlash("/srv/prod/pipelines/pipeline.yaml")
		devPath := filepath.FromSlash("/srv/dev/pipelines/pipeline.yaml")

		document := &conga.ConfigDocument{}
		document.From(prodPath).Scope("jobs/deploy").String("host", "prod.example.com")
		document.From(devPath).Scope("jobs/release").Int("port", 9200)

		cli := &documentOriginsCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--why"})

		err := app.Run()

		expected := strings.NewReplacer(
			"/srv/prod/.../pipeline.yaml", filepath.FromSlash("/srv/prod/.../pipeline.yaml"),
			"/srv/dev/.../pipeline.yaml", filepath.FromSlash("/srv/dev/.../pipeline.yaml"),
			"/srv/prod/pipelines/pipeline.yaml", prodPath,
			"/srv/dev/pipelines/pipeline.yaml", devPath,
		).Replace(goldenWhyConfigDocumentScopedSlash)

		assert.NoError(t, err)
		assert.Equal(t, prodPath+" › jobs/deploy", cli.Host.SourceDetail())
		assert.Equal(t, devPath+" › jobs/release", cli.Port.SourceDetail())
		assert.Equal(t, expected, stdoutBuffer.String())
	})
}

type documentExperiments struct {
	ForceAll bool `name:"force-all"`
}

type documentFeatureGateCLI struct {
	noopRunner

	document *conga.ConfigDocument

	Features conga.Features[documentExperiments] `config:"experiments" env:"-"`

	ForceAll conga.OptionalFlag[bool] `feature:"force-all"`
}

func (c *documentFeatureGateCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func TestConfigDocument_Features(t *testing.T) {
	t.Parallel()

	t.Run("gate from a map", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Map("experiments", map[string]string{"force-all": "true"})

		cli := &documentFeatureGateCLI{}
		cli.document = document

		app := conga.New(cli).
			EnableFeatures().
			Args([]string{"--force-all"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Features.Get().ForceAll)
		assert.Equal(t, conga.SourceConfig, cli.Features.Source())
		assert.True(t, cli.ForceAll.Get())
		assert.Equal(t, conga.SourceCLI, cli.ForceAll.Source())
	})

	t.Run("section accepts a typed value", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Section("experiments").Bool("force-all", true)

		cli := &documentFeatureGateCLI{}
		cli.document = document

		app := conga.New(cli).
			EnableFeatures().
			Args([]string{"--force-all"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Features.Get().ForceAll)
		assert.True(t, cli.ForceAll.Get())
	})

	t.Run("invalid value is not a usage error", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Map("experiments", map[string]string{"force-all": "maybe"})

		cli := &documentFeatureGateCLI{}
		cli.document = document

		app := conga.New(cli).
			EnableFeatures().
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`invalid boolean value "maybe" for feature "force-all"`,
			`expected true or false (or 1 or 0)`,
			[]string{`config key "experiments.force-all" set by taskrc`},
		)
	})

	t.Run("list for a feature entry is rejected", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").Section("experiments").List("force-all", []string{"true"})

		cli := &documentFeatureGateCLI{}
		cli.document = document

		app := conga.New(cli).
			EnableFeatures().
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`invalid boolean value for feature "force-all"`,
			"got a list",
			[]string{`config key "experiments.force-all" set by taskrc`},
		)
	})
}

type documentInvocationsCLI struct {
	noopRunner

	Invocations atomic.Int32

	Features conga.Features[documentExperiments] `config:"experiments" env:"-"`

	ForceAll conga.OptionalFlag[bool] `feature:"force-all"`
}

func (c *documentInvocationsCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	c.Invocations.Add(1)

	document := &conga.ConfigDocument{}
	document.From("taskrc").Map("experiments", map[string]string{"force-all": "true"})
	handle.SetConfig(document)

	return nil
}

type documentPlainInvocationsCLI struct {
	noopRunner

	Invocations atomic.Int32
}

func (c *documentPlainInvocationsCLI) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.Invocations.Add(1)

	return nil
}

func TestBootstrapper_Invocations(t *testing.T) {
	t.Parallel()

	t.Run("runs once per run", func(t *testing.T) {
		t.Parallel()

		cli := &documentInvocationsCLI{}
		app := conga.New(cli).
			EnableFeatures().
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, int32(1), cli.Invocations.Load())
	})

	t.Run("runs once across why", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		cli := &documentInvocationsCLI{}
		app := conga.New(cli).
			EnableFeatures().
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--why"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, int32(1), cli.Invocations.Load())
		assert.Equal(t, goldenWhyBootstrapInvocations, stdoutBuffer.String())
	})

	t.Run("runs for help when features are enabled", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		cli := &documentInvocationsCLI{}
		app := conga.New(cli).
			EnableFeatures().
			Stdout(&stdoutBuffer).
			Args([]string{"--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, int32(1), cli.Invocations.Load())
		assert.Equal(t, goldenHelpBootstrapInvocationsFeatures, stdoutBuffer.String())
	})

	t.Run("help without features skips bootstrap", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		cli := &documentPlainInvocationsCLI{}
		app := conga.New(cli).
			Stdout(&stdoutBuffer).
			Args([]string{"--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, int32(0), cli.Invocations.Load())
		assert.Equal(t, goldenHelpBootstrapInvocationsPlain, stdoutBuffer.String())
	})

	t.Run("version skips bootstrap", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		cli := &documentInvocationsCLI{}
		app := conga.New(cli).
			EnableFeatures().
			Version("1.2.3").
			Stdout(&stdoutBuffer).
			Args([]string{"--version"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, int32(0), cli.Invocations.Load())
		assert.Equal(t, "app has version 1.2.3 built with "+runtime.Version()+"\n", stdoutBuffer.String())
	})

	t.Run("completion runs bootstrap once", func(t *testing.T) {
		t.Parallel()

		cli := &documentInvocationsCLI{}
		app := conga.New(cli).
			EnableFeatures().
			EnableCompletion()

		app.CompleteForShell("fish", []string{"--"})

		assert.Equal(t, int32(1), cli.Invocations.Load())
	})
}

type documentDeploySubcommand struct {
	Replicas conga.OptionalFlag[int] `default:"1"`
}

func (s *documentDeploySubcommand) Run(_ context.Context, _ *conga.Session) error { return nil }

type documentHandlePathCLI struct {
	noopRunner

	Deploy conga.Command[documentDeploySubcommand]

	path string
	name string
}

func (c *documentHandlePathCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	c.path = handle.Path()
	c.name = handle.Name()

	return nil
}

type documentHandleNilCLI struct {
	noopRunner

	Host conga.OptionalFlag[string] `default:"localhost"`
}

func (c *documentHandleNilCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(nil)

	return nil
}

func TestBootstrapper_Handle(t *testing.T) {
	t.Parallel()

	t.Run("command path and name", func(t *testing.T) {
		t.Parallel()

		cli := &documentHandlePathCLI{}

		app := conga.New(cli).
			Name("app").
			Args([]string{"deploy"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "app deploy", cli.path)
		assert.Equal(t, "deploy", cli.name)
	})

	t.Run("nil document leaves the tier inactive", func(t *testing.T) {
		t.Parallel()

		cli := &documentHandleNilCLI{}

		app := conga.New(cli).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "localhost", cli.Host.Get())
		assert.Equal(t, conga.SourceDefault, cli.Host.Source())
	})
}

func TestConfigDocument_BuilderPanics(t *testing.T) {
	t.Parallel()

	const zeroMessage = "conga: zero ConfigBuilder; obtain one from ConfigDocument.From"

	var nilTime *time.Time

	testCases := []struct {
		name    string
		message string
		action  func()
	}{
		{"nil document", "conga: nil ConfigDocument; use the zero value (var document conga.ConfigDocument)", func() { (*conga.ConfigDocument)(nil).From("x") }},
		{"zero String", zeroMessage, func() { conga.ConfigBuilder{}.String("k", "v") }},
		{"zero Bool", zeroMessage, func() { conga.ConfigBuilder{}.Bool("k", true) }},
		{"zero Int", zeroMessage, func() { conga.ConfigBuilder{}.Int("k", 1) }},
		{"zero Uint", zeroMessage, func() { conga.ConfigBuilder{}.Uint("k", uint(1)) }},
		{"zero Float", zeroMessage, func() { conga.ConfigBuilder{}.Float("k", 1.0) }},
		{"zero Duration", zeroMessage, func() { conga.ConfigBuilder{}.Duration("k", time.Second) }},
		{"zero List", zeroMessage, func() { conga.ConfigBuilder{}.List("k", nil) }},
		{"zero Map", zeroMessage, func() { conga.ConfigBuilder{}.Map("k", map[string]string{"a": "b"}) }},
		{"zero Map with nil map", zeroMessage, func() { conga.ConfigBuilder{}.Map("k", nil) }},
		{"zero Text", zeroMessage, func() { conga.ConfigBuilder{}.Text("k", net.IP(nil)) }},
		{"zero Text does not marshal", zeroMessage, func() { conga.ConfigBuilder{}.Text("k", documentPanickingText{}) }},
		{"zero chained through Scope and Section", zeroMessage, func() { conga.ConfigBuilder{}.Scope("s").Section("a").String("k", "v") }},
		{"empty Section", "conga: ConfigBuilder.Section: section name cannot be empty", func() { (&conga.ConfigDocument{}).From("x").Section("") }},
		{"empty Map key", "conga: ConfigBuilder.Section: section name cannot be empty", func() { (&conga.ConfigDocument{}).From("x").Map("", nil) }},
		{"empty Map key with entries", "conga: ConfigBuilder.Section: section name cannot be empty", func() { (&conga.ConfigDocument{}).From("x").Map("", map[string]string{"a": "b"}) }},
		{"nil Text", "conga: ConfigBuilder.Text: nil TextMarshaler", func() { (&conga.ConfigDocument{}).From("x").Text("k", nil) }},
		{"typed nil Text", "conga: ConfigBuilder.Text: nil TextMarshaler", func() { (&conga.ConfigDocument{}).From("x").Text("k", nilTime) }},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertx.PanicsWithValue(t, testCase.message, testCase.action)
		})
	}
}

// documentPanickingText fails the test run if it is marshaled.
type documentPanickingText struct{}

func (documentPanickingText) MarshalText() ([]byte, error) { panic("MarshalText called") }

type documentWithFileCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile                  `multi:"true"`
	Host       conga.OptionalFlag[string]        `default:"localhost" env:"CONGA_TEST_DOC_FILE_HOST"`
	Port       conga.OptionalFlag[int]           `default:"8000"`
	Region     conga.OptionalFlag[string]        `default:"eu"`
	Timeout    conga.OptionalFlag[time.Duration] `default:"5s"`
	Headers    conga.OptionalFlag[map[string]string]
}

func (c *documentWithFileCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("embedded").
		String("host", "document.example.com").
		Int("port", 9000).
		Map("headers", map[string]string{"shared": "document", "from-doc": "yes"})
	handle.SetConfig(document)

	return nil
}

func TestConfigDocument_WithConfigFile(t *testing.T) {
	t.Parallel()

	writeFile := func(t *testing.T, name, content string) string {
		t.Helper()

		path := filepath.Join(t.TempDir(), name)
		assert.NoError(t, os.WriteFile(path, []byte(content), 0o600))

		return path
	}

	t.Run("scalar overlay document wins and file key survives", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeFile(t, "server.json", `{"host": "file.example.com", "region": "us"}`)
		cli := &documentWithFileCLI{}
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "document.example.com", cli.Host.Get())
		assert.Equal(t, conga.SourceConfig, cli.Host.Source())
		assert.Equal(t, 9000, cli.Port.Get())
		assert.Equal(t, conga.SourceConfig, cli.Port.Source())
		assert.Equal(t, "us", cli.Region.Get())
		assert.Equal(t, conga.SourceConfig, cli.Region.Source())
		assert.Equal(t, 5*time.Second, cli.Timeout.Get())
		assert.Equal(t, conga.SourceDefault, cli.Timeout.Source())
	})

	t.Run("cascading files and document", func(t *testing.T) {
		t.Parallel()

		lowPath := writeFile(t, "low.json", `{"host": "low.example.com", "region": "low-region", "timeout": "30s"}`)
		highPath := writeFile(t, "high.json", `{"host": "high.example.com", "region": "high-region"}`)
		cli := &documentWithFileCLI{}
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(highPath, lowPath), conga.ConfigCascading()).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "document.example.com", cli.Host.Get())
		assert.Equal(t, conga.SourceConfig, cli.Host.Source())
		assert.Equal(t, 9000, cli.Port.Get())
		assert.Equal(t, conga.SourceConfig, cli.Port.Source())
		assert.Equal(t, "high-region", cli.Region.Get())
		assert.Equal(t, conga.SourceConfig, cli.Region.Source())
		assert.Equal(t, 30*time.Second, cli.Timeout.Get())
		assert.Equal(t, conga.SourceConfig, cli.Timeout.Source())
	})

	t.Run("map key merge", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeFile(t, "server.json", `{"headers": {"shared": "file", "from-file": "yes"}}`)
		cli := &documentWithFileCLI{}
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"shared": "document", "from-file": "yes", "from-doc": "yes"}, cli.Headers.Get())
		assert.Equal(t, conga.SourceConfig, cli.Headers.Source())
	})

	t.Run("command line overrides document and file", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeFile(t, "server.json", `{"host": "file.example.com", "region": "us"}`)
		cli := &documentWithFileCLI{}
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{"--host", "cli.example.com"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "cli.example.com", cli.Host.Get())
		assert.Equal(t, conga.SourceCLI, cli.Host.Source())
		assert.Equal(t, 9000, cli.Port.Get())
		assert.Equal(t, conga.SourceConfig, cli.Port.Source())
		assert.Equal(t, "us", cli.Region.Get())
		assert.Equal(t, conga.SourceConfig, cli.Region.Source())
	})
}

func TestConfigDocument_WithConfigFile_Sequential(t *testing.T) {
	t.Run("environment overrides document and file", func(t *testing.T) {
		t.Setenv("CONGA_TEST_DOC_FILE_HOST", "env.example.com")

		cfgPath := filepath.Join(t.TempDir(), "server.json")
		assert.NoError(t, os.WriteFile(cfgPath, []byte(`{"host": "file.example.com", "region": "us"}`), 0o600))

		cli := &documentWithFileCLI{}
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "env.example.com", cli.Host.Get())
		assert.Equal(t, conga.SourceEnv, cli.Host.Source())
		assert.Equal(t, 9000, cli.Port.Get())
		assert.Equal(t, conga.SourceConfig, cli.Port.Source())
		assert.Equal(t, "us", cli.Region.Get())
		assert.Equal(t, conga.SourceConfig, cli.Region.Source())
	})
}

func TestConfigDocument_FirstBadKeyInWriteOrder(t *testing.T) {
	t.Parallel()

	document := &conga.ConfigDocument{}
	document.From("taskrc").String("zeta", "1").String("alpha", "2")

	cli := &documentScalarShapesCLI{}
	cli.document = document

	app := conga.New(cli).
		Name("app").
		Args([]string{})

	err := app.Run()

	assertDocumentError(t, app, err,
		`unknown key "zeta" in command "app"`,
		"",
		[]string{`set by taskrc`},
	)
}

type documentStdinCLI struct {
	noopRunner

	Inputs conga.OptionalFlag[[]conga.File] `stdin:"true"`
}

func (c *documentStdinCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("taskrc").List("inputs", []string{"-", "-"})
	handle.SetConfig(document)

	return nil
}

func TestConfigDocument_StdinTwiceInListFails(t *testing.T) {
	t.Parallel()

	app := conga.New[documentStdinCLI]().
		Stdin(strings.NewReader("")).
		Args([]string{})

	err := app.Run()

	assertDocumentError(t, app, err,
		`stdin can only be read once`,
		`--inputs uses "-" twice`,
		nil,
	)
}

type documentCascadeEmptyCLI struct {
	noopRunner

	document *conga.ConfigDocument

	Port conga.OptionalFlag[int]
	Tags conga.OptionalFlag[[]string]
}

func (c *documentCascadeEmptyCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func TestConfigDocument_CascadeEmptyString(t *testing.T) {
	t.Parallel()

	writeFile := func(t *testing.T, content string) string {
		t.Helper()

		path := filepath.Join(t.TempDir(), "server.json")
		assert.NoError(t, os.WriteFile(path, []byte(content), 0o600))

		return path
	}

	t.Run("file port under document empty string fails", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeFile(t, `{"port": 1}`)
		document := &conga.ConfigDocument{}
		document.From("taskrc").String("port", "")

		cli := &documentCascadeEmptyCLI{}
		cli.document = document

		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`invalid integer value "" for flag --port`,
			"",
			[]string{`config key "port" set by taskrc`},
		)
	})

	t.Run("file list under document empty string fails", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeFile(t, `{"tags": ["a"]}`)
		document := &conga.ConfigDocument{}
		document.From("taskrc").String("tags", "")

		cli := &documentCascadeEmptyCLI{}
		cli.document = document

		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})

		err := app.Run()

		assertDocumentError(t, app, err,
			`empty value for flag --tags`,
			"",
			[]string{`config key "tags" set by taskrc`},
		)
	})

	t.Run("file typed empty string under document port binds the document value", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeFile(t, `{"port": ""}`)
		document := &conga.ConfigDocument{}
		document.From("taskrc").Int("port", 8080)

		cli := &documentCascadeEmptyCLI{}
		cli.document = document

		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 8080, cli.Port.Get())
		assert.Equal(t, conga.SourceConfig, cli.Port.Source())
	})

	t.Run("document empty string under --port binds the command line", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("taskrc").String("port", "")

		cli := &documentCascadeEmptyCLI{}
		cli.document = document

		app := conga.New(cli).
			Args([]string{"--port", "1"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, 1, cli.Port.Get())
		assert.Equal(t, conga.SourceCLI, cli.Port.Source())
	})
}

type documentTagMixupScalarCLI struct {
	noopRunner

	Host   conga.OptionalFlag[string] `config:"server"`
	Server conga.OptionalFlag[string] `config:"upstream"`
}

func (c *documentTagMixupScalarCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("embedded").String("upstream", "b")
	handle.SetConfig(document)

	return nil
}

type documentTagMixupMapCLI struct {
	noopRunner

	Labels conga.OptionalFlag[map[string]string] `config:"tags"`
	Tags   conga.OptionalFlag[map[string]string] `config:"marks"`
}

func (c *documentTagMixupMapCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("embedded").
		Map("tags", map[string]string{"y": "2"}).
		Map("marks", map[string]string{"x": "1"})
	handle.SetConfig(document)

	return nil
}

func TestConfigDocument_TagNamedAfterAnotherFlag(t *testing.T) {
	t.Parallel()

	t.Run("A1 scalar via ConfigBuilder.String", func(t *testing.T) {
		t.Parallel()

		var cli documentTagMixupScalarCLI

		app := conga.New(&cli).Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "", cli.Host.Get())
		assert.Equal(t, conga.SourceNone, cli.Host.Source())
		assert.Equal(t, "", cli.Host.SourceDetail())
		assert.Equal(t, "b", cli.Server.Get())
		assert.Equal(t, conga.SourceConfig, cli.Server.Source())
		assert.Equal(t, "embedded", cli.Server.SourceDetail())
	})

	t.Run("M map via ConfigBuilder.Map", func(t *testing.T) {
		t.Parallel()

		var cli documentTagMixupMapCLI

		app := conga.New(&cli).Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"y": "2"}, cli.Labels.Get())
		assert.Equal(t, conga.SourceConfig, cli.Labels.Source())
		assert.Equal(t, "embedded", cli.Labels.SourceDetail())
		assert.Equal(t, map[string]string{"x": "1"}, cli.Tags.Get())
		assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
		assert.Equal(t, "embedded", cli.Tags.SourceDetail())
	})
}

type documentOriginOrderCLI struct {
	document *conga.ConfigDocument

	Config     conga.ConfigFile                      `multi:"true" short:"c"`
	Labels     conga.OptionalFlag[map[string]string] `safe:"true"`
	loaded     []string
	candidates []string
}

func (c *documentOriginOrderCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	if c.document != nil {
		handle.SetConfig(c.document)
	}

	return nil
}

func (c *documentOriginOrderCLI) Run(_ context.Context, session *conga.Session) error {
	c.loaded = session.LoadedConfigFiles()
	c.candidates = session.CandidateConfigFiles()

	return nil
}

type documentOriginOrderSingleCLI struct {
	document *conga.ConfigDocument

	Config     conga.ConfigFile                      `short:"c"`
	Labels     conga.OptionalFlag[map[string]string] `safe:"true"`
	loaded     []string
	candidates []string
}

func (c *documentOriginOrderSingleCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	if c.document != nil {
		handle.SetConfig(c.document)
	}

	return nil
}

func (c *documentOriginOrderSingleCLI) Run(_ context.Context, session *conga.Session) error {
	c.loaded = session.LoadedConfigFiles()
	c.candidates = session.CandidateConfigFiles()

	return nil
}

type documentOriginOrderNoFlagCLI struct {
	document *conga.ConfigDocument

	Labels     conga.OptionalFlag[map[string]string] `safe:"true"`
	loaded     []string
	candidates []string
}

func (c *documentOriginOrderNoFlagCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	if c.document != nil {
		handle.SetConfig(c.document)
	}

	return nil
}

func (c *documentOriginOrderNoFlagCLI) Run(_ context.Context, session *conga.Session) error {
	c.loaded = session.LoadedConfigFiles()
	c.candidates = session.CandidateConfigFiles()

	return nil
}

type documentOriginOrderFeatures struct {
	Alpha bool
	Beta  bool
	Zeta  bool
}

type documentOriginOrderFeaturesCLI struct {
	document *conga.ConfigDocument

	Config     conga.ConfigFile                            `multi:"true"      short:"c"`
	Features   conga.Features[documentOriginOrderFeatures] `config:"features" env:"-"`
	loaded     []string
	candidates []string
}

func (c *documentOriginOrderFeaturesCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	if c.document != nil {
		handle.SetConfig(c.document)
	}

	return nil
}

func (c *documentOriginOrderFeaturesCLI) Run(_ context.Context, session *conga.Session) error {
	c.loaded = session.LoadedConfigFiles()
	c.candidates = session.CandidateConfigFiles()

	return nil
}

type wantConfigFile struct {
	isSet        bool
	changed      bool
	source       conga.ValueSource
	sourceDetail string
	path         string
	paths        []string
	text         string
}

func assertConfigFileState(t *testing.T, configFile *conga.ConfigFile, want wantConfigFile) {
	t.Helper()

	assert.Equal(t, want.isSet, configFile.IsSet())
	assert.Equal(t, want.changed, configFile.Changed())
	assert.Equal(t, want.source, configFile.Source())
	assert.Equal(t, want.sourceDetail, configFile.SourceDetail())
	assert.Equal(t, want.path, configFile.Path())
	assert.Equal(t, want.paths, configFile.Paths())
	assert.Equal(t, want.text, configFile.String())
}

func writeJSONFixture(t *testing.T, dir, name, content string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	assert.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	return path
}

func TestConfigDocument_OriginOrder(t *testing.T) {
	t.Parallel()

	t.Run("search path first hit", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		appPath := writeJSONFixture(t, dir, "app.json", `{"labels": {"from_file": "1", "shared": "file"}}`)

		document := &conga.ConfigDocument{}
		document.From("embedded").Map("labels", map[string]string{"from_doc": "1", "shared": "doc"})

		cli := &documentOriginOrderCLI{document: document}
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(dir)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{appPath, "embedded"}, cli.loaded)
		assert.Equal(t, []string{"embedded", dir}, cli.candidates)
		assertConfigFileState(t, &cli.Config, wantConfigFile{
			isSet:        true,
			changed:      true,
			source:       conga.SourceConfig,
			sourceDetail: appPath,
			path:         appPath,
			paths:        []string{appPath},
			text:         appPath,
		})
		assert.Equal(t, map[string]string{"from_file": "1", "from_doc": "1", "shared": "doc"}, cli.Labels.Get())
		assert.Equal(t, appPath+", embedded", cli.Labels.SourceDetail())
	})

	t.Run("two cascading files", func(t *testing.T) {
		t.Parallel()

		lowDir := t.TempDir()
		highDir := t.TempDir()
		lowPath := writeJSONFixture(t, lowDir, "app.json", `{"labels": {"low": "1", "shared": "low"}}`)
		highPath := writeJSONFixture(t, highDir, "app.json", `{"labels": {"high": "1", "shared": "high"}}`)

		document := &conga.ConfigDocument{}
		document.From("embedded").Map("labels", map[string]string{"doc": "1", "shared": "doc"})

		cli := &documentOriginOrderCLI{document: document}
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(highDir, lowDir), conga.ConfigCascading()).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{lowPath, highPath, "embedded"}, cli.loaded)
		assert.Equal(t, []string{"embedded", highDir, lowDir}, cli.candidates)
		assertConfigFileState(t, &cli.Config, wantConfigFile{
			isSet:        true,
			changed:      true,
			source:       conga.SourceConfig,
			sourceDetail: lowPath + ", " + highPath,
			path:         highPath,
			paths:        []string{lowPath, highPath},
			text:         lowPath + ", " + highPath,
		})
		assert.Equal(t, map[string]string{"low": "1", "high": "1", "doc": "1", "shared": "doc"}, cli.Labels.Get())
		assert.Equal(t, lowPath+", "+highPath+", embedded", cli.Labels.SourceDetail())
	})

	t.Run("two cascading files and document writing zeta then beta", func(t *testing.T) {
		t.Parallel()

		lowDir := t.TempDir()
		highDir := t.TempDir()
		lowPath := writeJSONFixture(t, lowDir, "app.json", `{"labels": {"low": "1"}}`)
		highPath := writeJSONFixture(t, highDir, "app.json", `{"labels": {"high": "1"}}`)

		document := &conga.ConfigDocument{}
		document.From("zeta").Section("labels").String("z", "1")
		document.From("beta").Section("labels").String("b", "2")

		cli := &documentOriginOrderCLI{document: document}
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(highDir, lowDir), conga.ConfigCascading()).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{lowPath, highPath, "zeta", "beta"}, cli.loaded)
		assert.Equal(t, []string{"zeta", "beta", highDir, lowDir}, cli.candidates)
		assertConfigFileState(t, &cli.Config, wantConfigFile{
			isSet:        true,
			changed:      true,
			source:       conga.SourceConfig,
			sourceDetail: lowPath + ", " + highPath,
			path:         highPath,
			paths:        []string{lowPath, highPath},
			text:         lowPath + ", " + highPath,
		})
		assert.Equal(t, map[string]string{"low": "1", "high": "1", "z": "1", "b": "2"}, cli.Labels.Get())
		assert.Equal(t, lowPath+", "+highPath+", zeta, beta", cli.Labels.SourceDetail())
	})

	t.Run("ConfigExplicit", func(t *testing.T) {
		t.Parallel()

		appPath := writeJSONFixture(t, t.TempDir(), "app.json", `{"labels": {"file": "1"}}`)

		document := &conga.ConfigDocument{}
		document.From("embedded").Map("labels", map[string]string{"doc": "1"})

		cli := &documentOriginOrderCLI{document: document}
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(appPath)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{appPath, "embedded"}, cli.loaded)
		assert.Equal(t, []string{"embedded", appPath}, cli.candidates)
		assertConfigFileState(t, &cli.Config, wantConfigFile{
			isSet:        true,
			changed:      true,
			source:       conga.SourceConfig,
			sourceDetail: appPath,
			path:         appPath,
			paths:        []string{appPath},
			text:         appPath,
		})
		assert.Equal(t, map[string]string{"file": "1", "doc": "1"}, cli.Labels.Get())
		assert.Equal(t, appPath+", embedded", cli.Labels.SourceDetail())
	})

	t.Run("one config-file flag keeps SourceCLI", func(t *testing.T) {
		t.Parallel()

		appPath := writeJSONFixture(t, t.TempDir(), "app.json", `{"labels": {"file": "1"}}`)

		document := &conga.ConfigDocument{}
		document.From("embedded").Map("labels", map[string]string{"doc": "1"})

		cli := &documentOriginOrderCLI{document: document}
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", appPath})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{appPath, "embedded"}, cli.loaded)
		assert.Equal(t, []string{"embedded", appPath}, cli.candidates)
		assertConfigFileState(t, &cli.Config, wantConfigFile{
			isSet:        true,
			changed:      true,
			source:       conga.SourceCLI,
			sourceDetail: "--config-file",
			path:         appPath,
			paths:        []string{appPath},
			text:         appPath,
		})
		assert.Equal(t, map[string]string{"file": "1", "doc": "1"}, cli.Labels.Get())
		assert.Equal(t, appPath+", embedded", cli.Labels.SourceDetail())
	})

	t.Run("two config-file flags keep SourceCLI", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		firstPath := writeJSONFixture(t, dir, "first.json", `{"labels": {"first": "1"}}`)
		secondPath := writeJSONFixture(t, dir, "second.json", `{"labels": {"second": "1"}}`)

		document := &conga.ConfigDocument{}
		document.From("embedded").Map("labels", map[string]string{"doc": "1"})

		cli := &documentOriginOrderCLI{document: document}
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", firstPath, "--config-file", secondPath})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{firstPath, secondPath, "embedded"}, cli.loaded)
		assert.Equal(t, []string{"embedded", firstPath, secondPath}, cli.candidates)
		assertConfigFileState(t, &cli.Config, wantConfigFile{
			isSet:        true,
			changed:      true,
			source:       conga.SourceCLI,
			sourceDetail: "--config-file",
			path:         secondPath,
			paths:        []string{firstPath, secondPath},
			text:         firstPath + ", " + secondPath,
		})
		assert.Equal(t, map[string]string{"first": "1", "second": "1", "doc": "1"}, cli.Labels.Get())
		assert.Equal(t, firstPath+", "+secondPath+", embedded", cli.Labels.SourceDetail())
	})

	t.Run("no file found leaves ConfigFile unset", func(t *testing.T) {
		t.Parallel()

		emptyDir := t.TempDir()

		document := &conga.ConfigDocument{}
		document.From("embedded").Map("labels", map[string]string{"doc": "1"})

		cli := &documentOriginOrderCLI{document: document}
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(emptyDir)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"embedded"}, cli.loaded)
		assert.Equal(t, []string{"embedded", emptyDir}, cli.candidates)
		assertConfigFileState(t, &cli.Config, wantConfigFile{})
		assert.Equal(t, map[string]string{"doc": "1"}, cli.Labels.Get())
		assert.Equal(t, "embedded", cli.Labels.SourceDetail())
	})

	t.Run("no file found preserves document origin order", func(t *testing.T) {
		t.Parallel()

		emptyDir := t.TempDir()

		document := &conga.ConfigDocument{}
		document.From("zeta").Section("labels").String("z", "1")
		document.From("beta").Section("labels").String("b", "2")

		cli := &documentOriginOrderCLI{document: document}
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(emptyDir)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"zeta", "beta"}, cli.loaded)
		assert.Equal(t, []string{"zeta", "beta", emptyDir}, cli.candidates)
		assertConfigFileState(t, &cli.Config, wantConfigFile{})
		assert.Equal(t, map[string]string{"z": "1", "b": "2"}, cli.Labels.Get())
		assert.Equal(t, "zeta, beta", cli.Labels.SourceDetail())
	})

	t.Run("no decoder registered leaves ConfigFile unset", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("embedded").Map("labels", map[string]string{"doc": "1"})

		cli := &documentOriginOrderCLI{document: document}
		app := conga.New(cli).
			Name("app").
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"embedded"}, cli.loaded)
		assert.Equal(t, []string{"embedded"}, cli.candidates)
		assertConfigFileState(t, &cli.Config, wantConfigFile{})
		assert.Equal(t, map[string]string{"doc": "1"}, cli.Labels.Get())
		assert.Equal(t, "embedded", cli.Labels.SourceDetail())
	})

	t.Run("empty label lists only the file", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		appPath := writeJSONFixture(t, dir, "app.json", `{"labels": {"file": "1"}}`)

		document := &conga.ConfigDocument{}
		document.From("").Map("labels", map[string]string{"doc": "1"})

		cli := &documentOriginOrderCLI{document: document}
		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(dir)).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{appPath}, cli.loaded)
		assert.Equal(t, []string{dir}, cli.candidates)
		assertConfigFileState(t, &cli.Config, wantConfigFile{
			isSet:        true,
			changed:      true,
			source:       conga.SourceConfig,
			sourceDetail: appPath,
			path:         appPath,
			paths:        []string{appPath},
			text:         appPath,
		})
		assert.Equal(t, map[string]string{"file": "1", "doc": "1"}, cli.Labels.Get())
		assert.Equal(t, appPath, cli.Labels.SourceDetail())
	})
}

func TestConfigDocument_OriginOrderFeatures(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	appPath := writeJSONFixture(t, dir, "app.json", `{"features": {"alpha": true}}`)

	document := &conga.ConfigDocument{}
	document.From("zeta").Section("features").Bool("zeta", true)
	document.From("beta").Section("features").Bool("beta", true)

	cli := &documentOriginOrderFeaturesCLI{document: document}
	app := conga.New(cli).
		Name("app").
		EnableFeatures().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(dir)).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, []string{appPath, "zeta", "beta"}, cli.loaded)
	assert.Equal(t, []string{"zeta", "beta", dir}, cli.candidates)
	assertConfigFileState(t, &cli.Config, wantConfigFile{
		isSet:        true,
		changed:      true,
		source:       conga.SourceConfig,
		sourceDetail: appPath,
		path:         appPath,
		paths:        []string{appPath},
		text:         appPath,
	})
	assert.Equal(t, documentOriginOrderFeatures{Alpha: true, Beta: true, Zeta: true}, *cli.Features.Get())
	assert.Equal(t, conga.SourceConfig, cli.Features.Source())
	assert.Equal(t, appPath+", zeta, beta", cli.Features.SourceDetail())
}

func TestConfigDocument_OriginOrder_Sequential(t *testing.T) {
	t.Run("PREFIX_CONFIG keeps SourceEnv", func(t *testing.T) {
		appPath := writeJSONFixture(t, t.TempDir(), "app.json", `{"labels": {"file": "1"}}`)
		t.Setenv("DOCORDER_CONFIG", appPath)

		document := &conga.ConfigDocument{}
		document.From("embedded").Map("labels", map[string]string{"doc": "1"})

		cli := &documentOriginOrderCLI{document: document}
		app := conga.New(cli).
			Name("app").
			EnvPrefix("DOCORDER").
			RegisterDecoder(".json", json.Decode).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{appPath, "embedded"}, cli.loaded)
		assert.Equal(t, []string{"embedded", appPath}, cli.candidates)
		assertConfigFileState(t, &cli.Config, wantConfigFile{
			isSet:        true,
			changed:      true,
			source:       conga.SourceEnv,
			sourceDetail: "DOCORDER_CONFIG",
			path:         appPath,
			paths:        []string{appPath},
			text:         appPath,
		})
		assert.Equal(t, map[string]string{"file": "1", "doc": "1"}, cli.Labels.Get())
		assert.Equal(t, appPath+", embedded", cli.Labels.SourceDetail())
	})

	t.Run("default XDG_CONFIG_HOME location", func(t *testing.T) {
		xdgHome := filepath.Join(t.TempDir(), "xdg")
		appDir := filepath.Join(xdgHome, "docorder")
		assert.NoError(t, os.MkdirAll(appDir, 0o700))

		appPath := writeJSONFixture(t, appDir, "docorder.json", `{"labels": {"file": "1"}}`)
		t.Setenv("XDG_CONFIG_HOME", xdgHome)

		document := &conga.ConfigDocument{}
		document.From("embedded").Map("labels", map[string]string{"doc": "1"})

		cli := &documentOriginOrderCLI{document: document}
		app := conga.New(cli).
			Name("docorder").
			RegisterDecoder(".json", json.Decode).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{appPath, "embedded"}, cli.loaded)
		assert.Equal(t, []string{"embedded", appDir}, cli.candidates)
		assertConfigFileState(t, &cli.Config, wantConfigFile{
			isSet:        true,
			changed:      true,
			source:       conga.SourceConfig,
			sourceDetail: appPath,
			path:         appPath,
			paths:        []string{appPath},
			text:         appPath,
		})
		assert.Equal(t, map[string]string{"file": "1", "doc": "1"}, cli.Labels.Get())
		assert.Equal(t, appPath+", embedded", cli.Labels.SourceDetail())
	})
}

func TestConfigDocument_OriginOrderSingleFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	appPath := writeJSONFixture(t, dir, "app.json", `{"labels": {"file": "1"}}`)

	document := &conga.ConfigDocument{}
	document.From("embedded").Map("labels", map[string]string{"doc": "1"})

	cli := &documentOriginOrderSingleCLI{document: document}
	app := conga.New(cli).
		Name("app").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(dir)).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, []string{appPath, "embedded"}, cli.loaded)
	assert.Equal(t, []string{"embedded", dir}, cli.candidates)
	assertConfigFileState(t, &cli.Config, wantConfigFile{
		isSet:        true,
		changed:      true,
		source:       conga.SourceConfig,
		sourceDetail: appPath,
		path:         appPath,
		paths:        []string{appPath},
		text:         appPath,
	})
	assert.Equal(t, map[string]string{"file": "1", "doc": "1"}, cli.Labels.Get())
	assert.Equal(t, appPath+", embedded", cli.Labels.SourceDetail())
}

func TestConfigDocument_OriginOrderNoConfigFlag(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	appPath := writeJSONFixture(t, dir, "app.json", `{"labels": {"file": "1"}}`)

	document := &conga.ConfigDocument{}
	document.From("embedded").Map("labels", map[string]string{"doc": "1"})

	cli := &documentOriginOrderNoFlagCLI{document: document}
	app := conga.New(cli).
		Name("app").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(dir)).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, []string{appPath, "embedded"}, cli.loaded)
	assert.Equal(t, []string{"embedded", dir}, cli.candidates)
	assert.Equal(t, map[string]string{"file": "1", "doc": "1"}, cli.Labels.Get())
	assert.Equal(t, appPath+", embedded", cli.Labels.SourceDetail())
}

func TestConfigDocument_WhyConfigPaths_Sequential(t *testing.T) {
	checks := map[string]func(value string) error{
		"<TIMESTAMP>": func(value string) error {
			_, err := time.Parse(time.RFC3339, value)

			return err
		},
		"<WORKDIR>": func(value string) error {
			assert.True(t, filepath.IsAbs(value))

			return nil
		},
	}

	t.Run("no file anywhere", func(t *testing.T) {
		t.Chdir(t.TempDir())

		document := &conga.ConfigDocument{}
		document.From("pipeline.yaml").Map("labels", map[string]string{"doc": "1"})

		var stdoutBuffer bytes.Buffer

		cli := &documentOriginOrderCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(".", "far")).
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--why"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyDocumentNoFile, stdoutBuffer.String())
	})

	t.Run("no file anywhere json", func(t *testing.T) {
		t.Chdir(t.TempDir())

		document := &conga.ConfigDocument{}
		document.From("pipeline.yaml").Map("labels", map[string]string{"doc": "1"})

		var stdoutBuffer bytes.Buffer

		cli := &documentOriginOrderCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(".", "far")).
			EnableWhy(conga.WhyOptionJSON()).
			Stdout(&stdoutBuffer).
			Args([]string{"--why=json"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assertx.EqualJSON(t, goldenWhyDocumentNoFileJSON, stdoutBuffer.String(), checks)
	})

	t.Run("file and document on single config-file struct", func(t *testing.T) {
		t.Chdir(t.TempDir())
		writeJSONFixture(t, ".", "app.json", `{"labels": {"file": "1"}}`)

		document := &conga.ConfigDocument{}
		document.From("pipeline.yaml").Map("labels", map[string]string{"doc": "1"})

		var stdoutBuffer bytes.Buffer

		cli := &documentOriginOrderSingleCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(".")).
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--why"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, goldenWhyDocumentFileSingle, stdoutBuffer.String())
	})

	t.Run("file only in second search path", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.MkdirAll("far", 0o700))
		writeJSONFixture(t, "far", "app.json", `{"labels": {"file": "1"}}`)

		document := &conga.ConfigDocument{}
		document.From("pipeline.yaml").Map("labels", map[string]string{"doc": "1"})

		var stdoutBuffer bytes.Buffer

		cli := &documentOriginOrderCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(".", "./far/")).
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--why"})

		err := app.RunContext(t.Context())

		expected := strings.ReplaceAll(goldenWhyDocumentFileInSecondTier, "far/app.json", filepath.FromSlash("far/app.json"))

		assert.NoError(t, err)
		assert.Equal(t, expected, stdoutBuffer.String())
	})

	t.Run("cascading files in both paths", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.MkdirAll("far", 0o700))
		writeJSONFixture(t, ".", "app.json", `{"labels": {"local": "1"}}`)
		writeJSONFixture(t, "far", "app.json", `{"labels": {"far": "1"}}`)

		document := &conga.ConfigDocument{}
		document.From("pipeline.yaml").Map("labels", map[string]string{"doc": "1"})

		var stdoutBuffer bytes.Buffer

		cli := &documentOriginOrderCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths(".", "./far/"), conga.ConfigCascading()).
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--why"})

		err := app.RunContext(t.Context())

		expected := strings.ReplaceAll(goldenWhyDocumentCascading, "far/app.json", filepath.FromSlash("far/app.json"))

		assert.NoError(t, err)
		assert.Equal(t, expected, stdoutBuffer.String())
	})

	t.Run("label inside a search path", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.MkdirAll("nofile", 0o700))

		document := &conga.ConfigDocument{}
		document.From("nofile/p.yaml").Map("labels", map[string]string{"doc": "1"})

		var stdoutBuffer bytes.Buffer

		cli := &documentOriginOrderCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("nofile")).
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--why"})

		err := app.RunContext(t.Context())

		expected := strings.NewReplacer(
			"nofile/config.json", filepath.FromSlash("nofile/config.json"),
			"nofile/app.json", filepath.FromSlash("nofile/app.json"),
		).Replace(goldenWhyDocumentLabelInsideTier)

		assert.NoError(t, err)
		assert.Equal(t, expected, stdoutBuffer.String())
	})

	t.Run("label extends a search path", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.MkdirAll("nofile", 0o700))

		document := &conga.ConfigDocument{}
		document.From("nofile.local").Map("labels", map[string]string{"doc": "1"})

		var stdoutBuffer bytes.Buffer

		cli := &documentOriginOrderCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("nofile")).
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--why"})

		err := app.RunContext(t.Context())

		expected := strings.NewReplacer(
			"nofile/config.json", filepath.FromSlash("nofile/config.json"),
			"nofile/app.json", filepath.FromSlash("nofile/app.json"),
		).Replace(goldenWhyDocumentLabelExtendsTier)

		assert.NoError(t, err)
		assert.Equal(t, expected, stdoutBuffer.String())
	})

	t.Run("label equals a search path", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assert.NoError(t, os.MkdirAll("nofile", 0o700))

		document := &conga.ConfigDocument{}
		document.From("nofile").Map("labels", map[string]string{"doc": "1"})

		var stdoutBuffer bytes.Buffer

		cli := &documentOriginOrderCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigPaths("nofile")).
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--why"})

		err := app.RunContext(t.Context())

		expected := strings.NewReplacer(
			"nofile/config.json", filepath.FromSlash("nofile/config.json"),
			"nofile/app.json", filepath.FromSlash("nofile/app.json"),
		).Replace(goldenWhyDocumentLabelEqualsTier)

		assert.NoError(t, err)
		assert.Equal(t, expected, stdoutBuffer.String())
	})

	t.Run("config-file names a missing file", func(t *testing.T) {
		t.Chdir(t.TempDir())

		document := &conga.ConfigDocument{}
		document.From("pipeline.yaml").Map("labels", map[string]string{"doc": "1"})

		var stdoutBuffer bytes.Buffer

		cli := &documentOriginOrderCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--config-file", "missing.json", "--why"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `config file "missing.json" does not exist`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, goldenWhyDocumentCLIMissing, stdoutBuffer.String())
	})

	t.Run("config-file names a malformed file", func(t *testing.T) {
		t.Chdir(t.TempDir())
		writeJSONFixture(t, ".", "bad.json", `{bad`)

		document := &conga.ConfigDocument{}
		document.From("pipeline.yaml").Map("labels", map[string]string{"doc": "1"})

		var stdoutBuffer bytes.Buffer

		cli := &documentOriginOrderCLI{}
		cli.document = document

		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			EnableWhy().
			Stdout(&stdoutBuffer).
			Args([]string{"--config-file", "bad.json", "--why"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `cannot parse config file "bad.json": line 1, column 2: invalid character 'b' at start of value`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, goldenWhyDocumentCLIMalformed, stdoutBuffer.String())
	})
}
