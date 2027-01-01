package render_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"runtime"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/spec"
)

type TestVersionRootCLI struct {
	Verbose conga.OptionalFlag[bool]             `help:"Verbose logging"     short:"v"`
	Cluster conga.Command[TestVersionClusterCmd] `summary:"Cluster commands"`
	Version conga.VersionCommand
}

type TestVersionClusterCmd struct {
	Node conga.Command[TestVersionNodeCmd] `summary:"Node commands"`
}

type TestVersionNodeCmd struct {
	Action conga.OptionalFlag[string] `help:"Node action"`
}

func (n *TestVersionNodeCmd) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type TestVersionJSONCollisionCLI struct {
	JSON    conga.OptionalFlag[bool]            `help:"Output in JSON format"`
	Status  conga.Command[TestVersionStatusCmd] `summary:"Check status"`
	Version conga.VersionCommand
}

type TestVersionStatusCmd struct{}

func (s *TestVersionStatusCmd) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type TestRootJSONCLI struct {
	JSON conga.OptionalFlag[bool] `help:"Output in JSON format"`
}

func (c *TestRootJSONCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

type TestSessionVersionCLI struct{}

func (c *TestSessionVersionCLI) Run(ctx context.Context, session *conga.Session) error {
	fmt.Fprintln(session.Stdout(), session.Version())

	return nil
}

type UserVersionFlagCLI struct {
	Version conga.OptionalFlag[string] `help:"Custom version string"`
}

func (u *UserVersionFlagCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

func TestVersionFlag_Root(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestVersionRootCLI]().
		Name("testapp").
		Version("2.1.0").
		Args([]string{"--version"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("testapp has version 2.1.0 built with %s\n", runtime.Version()), buffer.String())
}

func TestVersionFlag_BuildInfoWithoutVersion(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestVersionRootCLI]().
		Name("testapp").
		Args([]string{"--version"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("testapp has version dev built with %s\n", runtime.Version()), buffer.String())
}

type TestVersionAliasCLI struct {
	Version conga.VersionCommand `aliases:"v"`
}

func TestVersionCommand_AliasRouting(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestVersionAliasCLI]().
		Name("testapp").
		Version("2.1.0").
		Args([]string{"v"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)

	expected := fmt.Sprintf("testapp:\n Version:    2.1.0\n Go version: %s\n OS/Arch:    %s/%s\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)

	assert.Equal(t, expected, buffer.String())
}

func TestVersionCommand_Root(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestVersionRootCLI]().
		Name("testapp").
		Version("2.1.0").
		Args([]string{"version"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)

	expected := fmt.Sprintf("testapp:\n Version:    2.1.0\n Go version: %s\n OS/Arch:    %s/%s\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)

	assert.Equal(t, expected, buffer.String())
}

// TestVersion_NamePrecedence pins the display name: a name configured with
// App.Name always wins over the invoked binary, while an unnamed app falls
// back to the invoked binary name.
//
//nolint:paralleltest // Mutates global os.Args for invocation name testing.
func TestVersion_NamePrecedence(t *testing.T) {
	oldArgs := os.Args

	t.Cleanup(func() { os.Args = oldArgs })

	os.Args = []string{"/usr/local/bin/invoked-binary"}

	t.Run("configured name wins over the invoked binary", func(t *testing.T) {
		var buffer bytes.Buffer

		app := conga.New[TestVersionRootCLI]().
			Name("tool").
			Version("1.0.0").
			Args([]string{"--version"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, fmt.Sprintf("tool has version 1.0.0 built with %s\n", runtime.Version()), buffer.String())
	})

	t.Run("unnamed app uses the invoked binary", func(t *testing.T) {
		var buffer bytes.Buffer

		app := conga.New[TestVersionRootCLI]().
			Version("1.0.0").
			Args([]string{"--version"}).
			Stdout(&buffer)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, fmt.Sprintf("invoked-binary has version 1.0.0 built with %s\n", runtime.Version()), buffer.String())
	})

	t.Run("error prefix uses the configured name", func(t *testing.T) {
		var buffer bytes.Buffer

		app := conga.New[TestVersionRootCLI]().
			Name("tool").
			Args([]string{}).
			Stderr(&buffer).
			ExitFunc(func(int) {})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `command "tool" requires a subcommand`, err.Error())
		assert.Zero(t, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))

		app.Exit(err)

		assert.Equal(t, goldenErrorsVersionNamePrecedence, buffer.String())
	})
}

func TestVersionCommand_JSON(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestVersionRootCLI]().
		Version("3.0.0").
		Args([]string{"version", "--json"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)

	expected := fmt.Sprintf(`{"version":"3.0.0","gitCommit":"","built":"","goVersion":%q,"os":%q,"arch":%q,"modified":false}`+"\n",
		runtime.Version(), runtime.GOOS, runtime.GOARCH)

	assert.Equal(t, expected, buffer.String())
}

func TestVersionCommand_JSONFalseRendersDetailed(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestVersionRootCLI]().
		Name("testapp").
		Version("3.0.0").
		Args([]string{"version", "--json=false"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)

	expected := fmt.Sprintf("testapp:\n Version:    3.0.0\n Go version: %s\n OS/Arch:    %s/%s\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)

	assert.Equal(t, expected, buffer.String())
}

func TestVersionCommand_JSONInvalidValue(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestVersionRootCLI]().
		Version("3.0.0").
		Args([]string{"version", "--json=banana"}).
		Stdout(&buffer)

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `invalid boolean value "banana" for flag --json`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, `expected true or false (or 1 or 0)`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, "", buffer.String())
}

func TestVersionCommand_JSONEmptyValueRejected(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestVersionRootCLI]().
		Version("3.0.0").
		Args([]string{"version", "--json="}).
		Stdout(&buffer)

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `invalid boolean value "" for flag --json`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, `expected true or false (or 1 or 0)`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, "", buffer.String())
}

func TestVersionCommand_AncestorJSONFlagCollides(t *testing.T) {
	t.Parallel()

	app := conga.New[TestVersionJSONCollisionCLI]().
		Name("tool").
		Version("3.0.0")

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `struct TestVersionJSONCollisionCLI field Version: duplicate flag --json`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, `already declared by struct TestVersionJSONCollisionCLI field JSON on an ancestor command; the built-in version command owns --json`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestRootJSONFlagWithoutVersionCommandBuilds(t *testing.T) {
	t.Parallel()

	var cli TestRootJSONCLI

	app := conga.New(&cli).
		Name("tool").
		Args([]string{"--json"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.JSON.Get())
}

func TestHelp_ShowsVersionFlagWhenVersionSet(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestVersionRootCLI]().
		Version("2.1.0").
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpVersionFlagSet, buffer.String())
}

func TestHelp_ShowsVersionFlagWithoutVersion(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestHelpRootCLI]().
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenHelpVersionFlagWithoutVersion, buffer.String())
}

func TestSessionVersion_BuildInfoWithoutVersion(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestSessionVersionCLI]().
		Name("testapp").
		Args([]string{}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("testapp has version dev built with %s\n", runtime.Version()), buffer.String())
}

func TestVersion_CollisionWithoutDisableVersionFlag(t *testing.T) {
	t.Parallel()

	app := conga.New[UserVersionFlagCLI]().
		Version("1.0.0").
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, "struct UserVersionFlagCLI field Version: duplicate flag --version", err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "already declared by the built-in --version flag", errlines.Note(err))
	assert.Equal(t, "use app.DisableVersionFlag() to override", errlines.Hint(err))
	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

func TestVersion_CustomFlagWithDisableVersionFlag(t *testing.T) {
	t.Parallel()

	cli := new(UserVersionFlagCLI)
	app := conga.New(cli).
		DisableVersionFlag().
		Args([]string{"--version", "custom-v1"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "custom-v1", cli.Version.Get())
}

// TestVersionFlag_PrecedenceOverParseErrors pins that a built-in --version
// renders the version line even when another token is an unknown flag.
func TestVersionFlag_PrecedenceOverParseErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "unknown flag after version", args: []string{"--version", "--bogus"}},
		{name: "unknown flag before version", args: []string{"--bogus", "--version"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[TestVersionRootCLI]().
				Name("testapp").
				Version("2.1.0").
				Args(test.args).
				Stdout(&buffer)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, fmt.Sprintf("testapp has version 2.1.0 built with %s\n", runtime.Version()), buffer.String())
		})
	}
}

// TestVersionFlag_ShortPrecedenceOverParseErrors pins that the configured -V
// rune outranks a parse error like --version does.
func TestVersionFlag_ShortPrecedenceOverParseErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "unknown flag", args: []string{"-V", "--bogus"}},
		{name: "missing flag value", args: []string{"-V", "--name"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[versionPrecedenceCLI]().
				Name("testapp").
				Version("2.1.0").
				VersionShortFlag('V').
				Args(test.args).
				Stdout(&buffer)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, fmt.Sprintf("testapp has version 2.1.0 built with %s\n", runtime.Version()), buffer.String())
		})
	}
}

// versionPrecedenceCLI is a runnable root with a value flag, so a version
// request can meet a missing value and a false version value runs the root.
type versionPrecedenceCLI struct {
	Name conga.OptionalFlag[string] `help:"Service name"`
	Ran  bool
}

func (c *versionPrecedenceCLI) Run(context.Context, *conga.Session) error {
	c.Ran = true

	return nil
}

// TestVersionFlag_UserVersionFlagGetsNoPrecedence pins that a user flag
// reusing the freed version name is an ordinary flag, so an unknown flag still
// fails.
func TestVersionFlag_UserVersionFlagGetsNoPrecedence(t *testing.T) {
	t.Parallel()

	app := conga.New[UserVersionFlagCLI]().
		DisableVersionFlag().
		Args([]string{"--bogus", "--version", "custom-v1"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--bogus"`, err.Error())
}

// TestVersionFlag_FalseValueIsNoRequest pins that the built-in version flag
// honors its bool value: a false value runs the command.
func TestVersionFlag_FalseValueIsNoRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "long flag zero", args: []string{"--version=0"}},
		{name: "short flag false", args: []string{"-V=false"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			cli := new(versionPrecedenceCLI)
			app := conga.New(cli).
				Name("testapp").
				Version("2.1.0").
				VersionShortFlag('V').
				Args(test.args).
				Stdout(&buffer)

			err := app.Run()

			assert.NoError(t, err)
			assert.True(t, cli.Ran)
			assert.Equal(t, "", buffer.String())
		})
	}
}

func TestVersionFlag_InvalidValueFails(t *testing.T) {
	t.Parallel()

	app := conga.New[versionPrecedenceCLI]().
		Name("testapp").
		Args([]string{"--version=maybe"})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `invalid boolean value "maybe" for flag --version`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, `expected true or false (or 1 or 0)`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
}

func TestVersionFlag_HelpWins(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "help before version", args: []string{"--help", "--version"}},
		{name: "version before help", args: []string{"--version", "--help"}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[versionPrecedenceCLI]().
				Name("testapp").
				Version("2.1.0").
				Args(testCase.args).
				Stdout(&buffer)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, goldenHelpVersionFlagHelpWins, buffer.String())
		})
	}
}

func TestVersionFlag_InvalidValueAfterInvalidHelp(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[versionPrecedenceCLI]().
		Name("testapp").
		Version("2.1.0").
		Args([]string{"--version=perhaps", "--help=maybe"}).
		Stdout(&buffer)

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `invalid boolean value "maybe" for flag --help`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, `expected true or false (or 1 or 0)`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, "", buffer.String())
}

// TestVersionCommand_HelpWinsOverInvalidJSON pins that --help on the version
// command renders its help screen before --json is coerced.
func TestVersionCommand_HelpWinsOverInvalidJSON(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[TestVersionRootCLI]().
		Name("testapp").
		Version("2.1.0").
		Args([]string{"version", "--json=bad", "--help"}).
		Stdout(&buffer)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "Show version information\n\nUsage:\n  testapp version [flags]\n\nFlags:\n      --json  Render machine-readable JSON output\n      --help  Show help\n", buffer.String())
}

type versionSelectionRunCmd struct {
	DryRun conga.OptionalFlag[bool]   `help:"Print what would run" short:"n"`
	Output conga.OptionalFlag[string] `help:"Output file"          short:"o"`
	File   conga.RequiredArg[string]

	ran  bool
	file string
}

func (c *versionSelectionRunCmd) Run(_ context.Context, _ *conga.Session) error {
	c.ran = true
	c.file = c.File.Get()

	return nil
}

type versionSelectionSubCmd struct {
	Name conga.OptionalFlag[string] `help:"Name to use"`

	ran bool
}

func (c *versionSelectionSubCmd) Run(_ context.Context, _ *conga.Session) error {
	c.ran = true

	return nil
}

type versionSelectionNodeCmd struct {
	Force conga.OptionalFlag[bool] `help:"Force the action"`

	ran bool
}

func (c *versionSelectionNodeCmd) Run(_ context.Context, _ *conga.Session) error {
	c.ran = true

	return nil
}

type versionSelectionClusterCmd struct {
	Node conga.Command[versionSelectionNodeCmd] `summary:"Node commands"`
}

type versionSelectionCLI struct {
	Verbose    conga.OptionalFlag[bool]                  `short:"v"`
	Sub        conga.Command[versionSelectionSubCmd]     `aliases:"s"                summary:"Sub commands"`
	Cluster    conga.Command[versionSelectionClusterCmd] `summary:"Cluster commands"`
	Exec       conga.Command[versionSelectionRunCmd]     `implicit:"true"            name:"run"`
	Help       conga.HelpCommand
	Version    conga.VersionCommand
	Completion conga.CompletionCommand
}

func newVersionSelectionApp(buffer *bytes.Buffer, versionShort rune, args ...string) (*conga.App[versionSelectionCLI], *versionSelectionCLI) {
	cli := new(versionSelectionCLI)

	app := conga.New(cli).
		EnableCompletion().
		Name("tool").
		Version("1.0.0").
		Stdout(buffer).
		Args(args)

	if versionShort != 0 {
		app = app.VersionShortFlag(versionShort)
	}

	return app, cli
}

func TestVersionFlag_BeforeSelectionMatrix(t *testing.T) {
	t.Parallel()

	versionLine := fmt.Sprintf("tool has version 1.0.0 built with %s\n", runtime.Version())

	tests := []struct {
		name         string
		args         []string
		versionShort rune
		wantVersion  bool
		wantErr      string
	}{
		{name: "explicit name before selection", args: []string{"--version", "sub"}, wantVersion: true},
		{name: "explicit name after selection", args: []string{"sub", "--version"}, wantErr: `unknown flag "--version"`},
		{name: "alias before selection", args: []string{"--version", "s"}, wantVersion: true},
		{name: "alias after selection", args: []string{"s", "--version"}, wantErr: `unknown flag "--version"`},
		{name: "nested subcommand before selection", args: []string{"--version", "cluster", "node"}, wantVersion: true},
		{name: "nested intermediate before selection", args: []string{"cluster", "--version", "node"}, wantErr: `unknown flag "--version"`},
		{name: "nested leaf after selection", args: []string{"cluster", "node", "--version"}, wantErr: `unknown flag "--version"`},
		{name: "implicit child-only flag before selection", args: []string{"--version", "-n"}, wantVersion: true},
		{name: "implicit child-only flag after selection", args: []string{"-n", "--version"}, wantErr: `unknown flag "--version"`},
		{name: "implicit child-only value flag before selection", args: []string{"--version", "-o", "report.txt"}, wantVersion: true},
		{name: "implicit child-only value flag after selection", args: []string{"-o", "report.txt", "--version"}, wantErr: `unknown flag "--version"`},
		{name: "implicit operand before selection", args: []string{"--version", "script.ts"}, wantVersion: true},
		{name: "implicit operand after selection", args: []string{"script.ts", "--version"}, wantErr: `unknown flag "--version"`},
		{name: "negative operand before selection", args: []string{"--version", "-5"}, wantVersion: true},
		{name: "negative operand after selection", args: []string{"-5", "--version"}, wantErr: `unknown flag "--version"`},
		{name: "child-only flag before sibling version", args: []string{"-n", "--version", "sub"}, wantErr: `unknown flag "-n"`},
		{name: "short rune before explicit name", args: []string{"-V", "sub"}, versionShort: 'V', wantVersion: true},
		{name: "short rune after explicit name", args: []string{"sub", "-V"}, versionShort: 'V', wantErr: `unknown flag "-V"`},
		{name: "short rune before alias", args: []string{"-V", "s"}, versionShort: 'V', wantVersion: true},
		{name: "short rune before nested subcommand", args: []string{"-V", "cluster", "node"}, versionShort: 'V', wantVersion: true},
		{name: "short rune before child-only flag", args: []string{"-V", "-n"}, versionShort: 'V', wantVersion: true},
		{name: "short rune before implicit operand", args: []string{"-V", "script.ts"}, versionShort: 'V', wantVersion: true},
		{name: "short rune after child-only flag", args: []string{"-n", "-V"}, versionShort: 'V', wantErr: `unknown flag "-V"`},
		{name: "short rune after implicit operand", args: []string{"script.ts", "-V"}, versionShort: 'V', wantErr: `unknown flag "-V"`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app, cli := newVersionSelectionApp(&buffer, test.versionShort, test.args...)

			err := app.Run()

			if test.wantVersion {
				assert.NoError(t, err)
				assert.Equal(t, versionLine, buffer.String())
				assert.Equal(t, 0, app.ExitCode(err))
				assert.False(t, cli.Sub.Get().ran)
				assert.False(t, cli.Cluster.Get().Node.Get().ran)
				assert.False(t, cli.Exec.Get().ran)
			} else {
				assert.Error(t, err)
				assert.Equal(t, test.wantErr, err.Error())
				assert.Zero(t, errlines.Origins(err))
				assert.Equal(t, "", errlines.Note(err))
				assert.Equal(t, "", errlines.Hint(err))
				assertx.ErrorAs[*conga.UsageError](t, err)
				assert.Equal(t, 2, app.ExitCode(err))
				assert.Equal(t, "", buffer.String())
			}
		})
	}
}

func TestVersionFlag_FalseValueBeforeSelectionIsNoRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		args         []string
		versionShort rune
		wantSub      bool
		wantExec     bool
		wantFile     string
	}{
		{name: "long false before explicit name", args: []string{"--version=false", "sub"}, wantSub: true},
		{name: "short zero before explicit name", args: []string{"-V=0", "sub"}, versionShort: 'V', wantSub: true},
		{name: "long false before implicit operand", args: []string{"--version=false", "script.ts"}, wantExec: true, wantFile: "script.ts"},
		{name: "short zero before implicit operand", args: []string{"-V=0", "script.ts"}, versionShort: 'V', wantExec: true, wantFile: "script.ts"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app, cli := newVersionSelectionApp(&buffer, test.versionShort, test.args...)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, "", buffer.String())
			assert.Equal(t, 0, app.ExitCode(err))
			assert.Equal(t, test.wantSub, cli.Sub.Get().ran)
			assert.Equal(t, test.wantExec, cli.Exec.Get().ran)
			assert.Equal(t, test.wantFile, cli.Exec.Get().file)
			assert.False(t, cli.Cluster.Get().Node.Get().ran)
		})
	}
}

func TestVersionFlag_FalseValueBeforeChildFlagEntersChild(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		args         []string
		versionShort rune
	}{
		{name: "long false", args: []string{"--version=false", "-n"}},
		{name: "short zero", args: []string{"-V=0", "-n"}, versionShort: 'V'},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app, cli := newVersionSelectionApp(&buffer, test.versionShort, test.args...)

			err := app.Run()

			assert.Error(t, err)
			assert.Equal(t, "argument <file> is required", err.Error())
			assert.Zero(t, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, "", buffer.String())
			assert.False(t, cli.Exec.Get().ran)

			usage := assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, "tool run", usage.CommandPath())
		})
	}
}

func TestVersionFlag_BeforeBuiltinCommandStaysUnknown(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "help command", args: []string{"--version", "help"}},
		{name: "help command with path", args: []string{"--version", "help", "sub"}},
		{name: "completion command", args: []string{"--version", "completion", "zsh"}},
		{name: "version command with json", args: []string{"--version", "version", "--json"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app, cli := newVersionSelectionApp(&buffer, 0, test.args...)

			err := app.Run()

			assert.Error(t, err)
			assert.Equal(t, `unknown flag "--version"`, err.Error())
			assert.Zero(t, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, "", buffer.String())
			assert.False(t, cli.Exec.Get().ran)
		})
	}
}

func TestVersionFlag_InvalidValueBeforeSelectionFails(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app, cli := newVersionSelectionApp(&buffer, 0, "--version=maybe", "script.ts")

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `invalid boolean value "maybe" for flag --version`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, `expected true or false (or 1 or 0)`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, "", buffer.String())
	assert.False(t, cli.Exec.Get().ran)
}

func TestVersionFlag_InvalidShortValueBeforeSelectionFails(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app, cli := newVersionSelectionApp(&buffer, 'V', "-V=maybe", "script.ts")

	err := app.Run()

	assert.Error(t, err)
	assert.Zero(t, errlines.Origins(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid boolean value "maybe" for flag --version`, err.Error())
	assert.Equal(t, "expected true or false (or 1 or 0)", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, "", buffer.String())
	assert.False(t, cli.Exec.Get().ran)
}

func TestVersionFlag_HelpWinsBeforeSubcommand(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "version before help", args: []string{"--version", "--help", "sub"}},
		{name: "help before version", args: []string{"--help", "--version", "sub"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app, cli := newVersionSelectionApp(&buffer, 0, test.args...)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, 0, app.ExitCode(err))
			assert.Equal(t, "Sub commands\n\nUsage:\n  tool sub [flags]\n\nFlags:\n      --name=STRING  Name to use\n      --help         Show help\n\nGlobal Flags:\n  -v, --verbose\n", buffer.String())
			assert.False(t, cli.Sub.Get().ran)
		})
	}
}

func TestVersionFlag_WinsOverParseErrorsBeforeSelection(t *testing.T) {
	t.Parallel()

	versionLine := fmt.Sprintf("tool has version 1.0.0 built with %s\n", runtime.Version())

	tests := []struct {
		name         string
		args         []string
		versionShort rune
	}{
		{name: "unknown flag after version", args: []string{"--version", "--bogus", "sub"}},
		{name: "missing value after version", args: []string{"--version", "--name", "sub"}},
		{name: "unknown flag after short version", args: []string{"-V", "--bogus", "sub"}, versionShort: 'V'},
		{name: "missing value after short version", args: []string{"-V", "--name", "sub"}, versionShort: 'V'},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app, cli := newVersionSelectionApp(&buffer, test.versionShort, test.args...)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, versionLine, buffer.String())
			assert.Equal(t, 0, app.ExitCode(err))
			assert.False(t, cli.Sub.Get().ran)
		})
	}
}

func TestVersionFlag_DisabledBeforeAndAfterSelectionStaysUnknown(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		args         []string
		versionShort rune
		wantErr      string
	}{
		{name: "long before explicit name", args: []string{"--version", "sub"}, wantErr: `unknown flag "--version"`},
		{name: "long after explicit name", args: []string{"sub", "--version"}, wantErr: `unknown flag "--version"`},
		{name: "long before child-only flag", args: []string{"--version", "-n"}, wantErr: `unknown flag "--version"`},
		{name: "long after child-only flag", args: []string{"-n", "--version"}, wantErr: `unknown flag "--version"`},
		{name: "short before explicit name", args: []string{"-V", "sub"}, versionShort: 'V', wantErr: `unknown flag "-V"`},
		{name: "short after explicit name", args: []string{"sub", "-V"}, versionShort: 'V', wantErr: `unknown flag "-V"`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app, cli := newVersionSelectionApp(&buffer, test.versionShort, test.args...)
			app = app.DisableVersionFlag()

			err := app.Run()

			assert.Error(t, err)
			assert.Equal(t, test.wantErr, err.Error())
			assert.Zero(t, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 2, app.ExitCode(err))
			assert.Equal(t, "", buffer.String())
			assert.False(t, cli.Sub.Get().ran)
			assert.False(t, cli.Exec.Get().ran)
		})
	}
}

type versionOwnFlagRunCmd struct {
	Version conga.OptionalFlag[bool]
	Verbose conga.OptionalFlag[bool] `short:"V"`

	ran     bool
	version bool
	verbose bool
}

func (c *versionOwnFlagRunCmd) Run(_ context.Context, _ *conga.Session) error {
	c.ran = true
	c.version = c.Version.Get()
	c.verbose = c.Verbose.Get()

	return nil
}

type versionOwnFlagCLI struct {
	Sub conga.Command[versionOwnFlagRunCmd] `aliases:"s"`
}

func TestVersionFlag_SubcommandVersionFlagWins(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		args        []string
		wantVersion bool
		wantVerbose bool
	}{
		{name: "long before explicit name", args: []string{"--version", "sub"}, wantVersion: true},
		{name: "long after explicit name", args: []string{"sub", "--version"}, wantVersion: true},
		{name: "long before alias", args: []string{"--version", "s"}, wantVersion: true},
		{name: "short before explicit name", args: []string{"-V", "sub"}, wantVerbose: true},
		{name: "short after explicit name", args: []string{"sub", "-V"}, wantVerbose: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			cli := new(versionOwnFlagCLI)
			app := conga.New(cli).
				Name("tool").
				Version("1.0.0").
				VersionShortFlag('V').
				Stdout(&buffer).
				Args(test.args)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, "", buffer.String())
			assert.Equal(t, 0, app.ExitCode(err))
			assert.True(t, cli.Sub.Get().ran)
			assert.Equal(t, test.wantVersion, cli.Sub.Get().version)
			assert.Equal(t, test.wantVerbose, cli.Sub.Get().verbose)
		})
	}
}

type versionShadowRunCmd struct {
	Version conga.OptionalFlag[string]
	Verbose conga.OptionalFlag[string] `short:"V"`
	File    conga.OptionalArg[string]

	ran bool
}

func (c *versionShadowRunCmd) Run(_ context.Context, _ *conga.Session) error {
	c.ran = true

	return nil
}

type versionShadowCLI struct {
	Exec conga.Command[versionShadowRunCmd] `implicit:"true" name:"run"`
}

func TestVersionFlag_ImplicitChildVersionFlagShadowsBuiltin(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		args        []string
		wantVersion string
		wantVerbose string
	}{
		{name: "long flag", args: []string{"--version", "script.ts"}, wantVersion: "script.ts"},
		{name: "short rune", args: []string{"-V", "script.ts"}, wantVerbose: "script.ts"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			cli := new(versionShadowCLI)
			app := conga.New(cli).
				Name("tool").
				Version("1.0.0").
				VersionShortFlag('V').
				Stdout(&buffer).
				Args(test.args)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, "", buffer.String())
			assert.Equal(t, 0, app.ExitCode(err))
			assert.True(t, cli.Exec.Get().ran)
			assert.Equal(t, test.wantVersion, cli.Exec.Get().Version.Get())
			assert.Equal(t, test.wantVerbose, cli.Exec.Get().Verbose.Get())
			assert.Equal(t, "", cli.Exec.Get().File.Get())
		})
	}
}
