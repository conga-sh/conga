package inspector_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/_examples/internal/inspector"
	"github.com/conga-sh/conga/internal/assertx"
)

type SampleCLI struct {
	Name    conga.OptionalFlag[string] `default:"world"     help:"User name"   short:"n"`
	Verbose conga.OptionalFlag[bool]   `help:"Verbose mode" short:"v"`
	Port    conga.OptionalFlag[int]    `default:"8080"      help:"Server port" short:"p"`
}

func (s *SampleCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type ChainCLI struct {
	Region conga.OptionalFlag[string]    `default:"eu-west"          help:"Deploy region"`
	Token  conga.OptionalFlag[string]    `help:"Auth token"`
	Create conga.Command[ChainCreateCmd] `summary:"Create a service"`
}

func (c *ChainCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type ChainCreateCmd struct {
	Name  conga.RequiredArg[string]  `help:"Service name"`
	Image conga.OptionalFlag[string] `default:"nginx:latest" help:"Container image" short:"i"`
}

func (c *ChainCreateCmd) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

func TestInspectorFormatting(t *testing.T) {
	t.Parallel()

	cli := new(SampleCLI)
	app := conga.New(cli).
		Args([]string{"-n", "Antigravity", "-v"})

	err := app.RunContext(t.Context())
	assert.NoError(t, err)

	var buffer bytes.Buffer
	inspector.Fprint(nil, &buffer, cli)

	output := buffer.String()
	assert.Contains(t, output, "⚙  app")
	assert.Contains(t, output, "FIELD")
	assert.Contains(t, output, "TYPE")
	assert.Contains(t, output, "VALUE")
	assert.Contains(t, output, "SOURCE")
	assert.Contains(t, output, "-n, --name")
	assert.Contains(t, output, "Antigravity")
	assert.Contains(t, output, "● cli --name")
	assert.Contains(t, output, "8080")
	assert.Contains(t, output, "· default")
}

func TestInspectorChainView(t *testing.T) {
	t.Parallel()

	cli := new(ChainCLI)
	app := conga.New(cli).
		Args([]string{"create", "web-api", "-i", "redis:7"})

	err := app.RunContext(t.Context())
	assert.NoError(t, err)

	var buffer bytes.Buffer
	inspector.Fprint(nil, &buffer, cli, cli.Create.Get())

	output := buffer.String()
	assert.Contains(t, output, "⚙  app")
	assert.Contains(t, output, "app · root")
	assert.Contains(t, output, "create · active")
	assert.Contains(t, output, "--region")
	assert.Contains(t, output, "eu-west")
	assert.Contains(t, output, "--token")
	assert.Contains(t, output, "○ unset")
	assert.Contains(t, output, "▸ selected")
	assert.Contains(t, output, "<name>")
	assert.Contains(t, output, "web-api")
	assert.Contains(t, output, "● cli --image")
	assert.Contains(t, output, "redis:7")
	assert.Contains(t, output, "· default")
}

func TestInspectorColorForced(t *testing.T) {
	t.Setenv("CONGA_COLOR", "1")

	cli := new(SampleCLI)
	app := conga.New(cli).
		Args([]string{"-n", "Antigravity", "-v"})

	err := app.RunContext(t.Context())
	assert.NoError(t, err)

	var buffer bytes.Buffer
	inspector.Fprint(nil, &buffer, cli)

	output := buffer.String()
	assert.Contains(t, output, "\033[")
	assert.Contains(t, output, "\033[1;36m  ⚙")
	assert.Contains(t, output, "\033[1;36m● cli")
	assert.Contains(t, output, "\033[2m· default")
}

func TestInspectorColorDisabled(t *testing.T) {
	t.Setenv("NO_COLOR", "1")

	cli := new(SampleCLI)
	app := conga.New(cli).
		Args([]string{"-n", "Antigravity", "-v"})

	err := app.RunContext(t.Context())
	assert.NoError(t, err)

	var buffer bytes.Buffer
	inspector.Fprint(nil, &buffer, cli)

	output := buffer.String()
	assert.NotContains(t, output, "\033[")
	assert.Contains(t, output, "⚙  app")
	assert.Contains(t, output, "● cli --name")
}

func TestInspectorColorFalseDisables(t *testing.T) {
	t.Setenv("CONGA_COLOR", "false")
	t.Setenv("NO_COLOR", "")
	t.Setenv("CLICOLOR", "")

	cli := new(SampleCLI)
	app := conga.New(cli).
		Args([]string{"-n", "Antigravity", "-v"})

	err := app.RunContext(t.Context())
	assert.NoError(t, err)

	var buffer bytes.Buffer
	inspector.Fprint(nil, &buffer, cli)

	output := buffer.String()
	assert.NotContains(t, output, "\033[")
	assert.Contains(t, output, "⚙  app")
	assert.Contains(t, output, "● cli --name")
}

func TestInspectorColorUnparseableDefersToWriter(t *testing.T) {
	t.Setenv("CONGA_COLOR", "always")
	t.Setenv("NO_COLOR", "")
	t.Setenv("CLICOLOR", "")

	cli := new(SampleCLI)
	app := conga.New(cli).
		Args([]string{"-n", "Antigravity", "-v"})

	err := app.RunContext(t.Context())
	assert.NoError(t, err)

	var buffer bytes.Buffer
	inspector.Fprint(nil, &buffer, cli)

	output := buffer.String()
	assert.NotContains(t, output, "\033[")
	assert.Contains(t, output, "⚙  app")
	assert.Contains(t, output, "● cli --name")
}

type defaultFlagNamesCLI struct {
	Settings  conga.ConfigFile           `short:"c"`
	Profile   conga.OptionalFlag[string] `help:"Profile"          name:"as"`
	OutputDir conga.OptionalFlag[string] `help:"Output directory"`
	Toggles   conga.Features[toggles]    `flag:" feature-gates "`
}

type explicitConfigNameCLI struct {
	Settings conga.ConfigFile `name:"config" short:"c"`
}

type hiddenFeatureFlagCLI struct {
	Toggles conga.Features[toggles] `flag:"-"`
}

type blankFeatureFlagCLI struct {
	Toggles conga.Features[toggles] `flag:"   "`
}

type toggles struct {
	Preview bool
}

func (d *defaultFlagNamesCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func (e *explicitConfigNameCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func (h *hiddenFeatureFlagCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func (b *blankFeatureFlagCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func TestInspect_FlagNames(t *testing.T) {
	t.Parallel()

	t.Run("default config, name override, kebab fallback, and trimmed flag tag", func(t *testing.T) {
		t.Parallel()

		rows := inspector.Inspect(new(defaultFlagNamesCLI))

		assertx.Len(t, rows, 4)
		assert.Equal(t, "-c, --config-file", rows[0].DisplayName)
		assert.Equal(t, "--as", rows[1].DisplayName)
		assert.Equal(t, "--output-dir", rows[2].DisplayName)
		assert.Equal(t, "--feature-gates", rows[3].DisplayName)
	})

	t.Run("explicit name tag overrides ConfigFile default", func(t *testing.T) {
		t.Parallel()

		rows := inspector.Inspect(new(explicitConfigNameCLI))

		assertx.Len(t, rows, 1)
		assert.Equal(t, "-c, --config", rows[0].DisplayName)
	})

	t.Run("flag dash falls back to field name", func(t *testing.T) {
		t.Parallel()

		rows := inspector.Inspect(new(hiddenFeatureFlagCLI))

		assertx.Len(t, rows, 1)
		assert.Equal(t, "--toggles", rows[0].DisplayName)
	})

	t.Run("whitespace-only flag tag falls back to field name", func(t *testing.T) {
		t.Parallel()

		rows := inspector.Inspect(new(blankFeatureFlagCLI))

		assertx.Len(t, rows, 1)
		assert.Equal(t, "--toggles", rows[0].DisplayName)
	})
}
