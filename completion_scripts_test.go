package conga_test

import (
	"bytes"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/completion"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
)

var (
	// Expected completion script output, one golden per supported shell.
	//go:embed testdata/completion/bash.golden
	goldenCompletionBash string

	//go:embed testdata/completion/elvish.golden
	goldenCompletionElvish string

	//go:embed testdata/completion/fish.golden
	goldenCompletionFish string

	//go:embed testdata/completion/nushell.golden
	goldenCompletionNushell string

	//go:embed testdata/completion/powershell.golden
	goldenCompletionPowershell string

	//go:embed testdata/completion/zsh.golden
	goldenCompletionZsh string
)

type StructCompletionCLI struct {
	Completion conga.CompletionCommand  `summary:"Generate shell completion scripts"`
	Verbose    conga.OptionalFlag[bool] `help:"Verbose output"                       short:"v"`
}

type CustomNamedCompletionCLI struct {
	Completion conga.CompletionCommand `aliases:"completion" name:"comp" summary:"Custom completion helper"`
}

type PlainAppCLI struct {
	Name conga.OptionalFlag[string] `help:"App name" short:"n"`
}

type DomainDemoCLI struct {
	ConfigFile conga.OptionalFlag[conga.File]     `existing:"true"                    help:"Path to existing config file" short:"c"`
	OutputDir  conga.OptionalFlag[conga.Dir]      `existing:"true"                    help:"Path to existing directory"   short:"o"`
	MaxMemory  conga.OptionalFlag[conga.ByteSize] `default:"512MB"                    help:"Maximum memory limit"         short:"m"`
	Ports      conga.OptionalFlag[string]         `help:"Port range (e.g. 8000-8080)" short:"p"`
}

type RequiredFlagsCLI struct {
	APIKey   conga.RequiredFlag[string]   `help:"API key for authentication" short:"k"`
	Username conga.OptionalFlag[string]   `and:"auth"                        help:"Username"`
	Password conga.OptionalFlag[string]   `and:"auth"                        help:"Password"`
	JSON     conga.OptionalFlag[bool]     `help:"JSON"                       xor:"format"`
	YAML     conga.OptionalFlag[bool]     `help:"YAML"                       xor:"format"`
	Table    conga.OptionalFlag[bool]     `help:"Table"                      xor:"format"`
	Zones    conga.OptionalFlag[[]string] `help:"Zones"                      items:"2..3"`
	Port     conga.OptionalFlag[int]      `default:"8080"                    help:"Port"             range:"1..65535"`
	Env      conga.OptionalFlag[string]   `default:"dev"                     enum:"dev,staging,prod" help:"Env"`
}

type HierarchicalAppCLI struct {
	Deploy conga.Command[PlainAppCLI] `summary:"Deploy command"`
}

type TwoPositionalArgsCLI struct {
	First  conga.RequiredArg[string] `help:"First arg"`
	Second conga.RequiredArg[string] `enum:"red,green,blue" help:"Second arg"`
}

func TestCompletionScriptGeneration_AllShells(t *testing.T) {
	t.Parallel()

	opts := completion.DriverOptions{
		CommandName: "myapp",
		Aliases:     []string{"ma", "app"},
		EnvPrefix:   "MYAPP_",
	}

	goldens := map[completion.Shell]string{
		completion.ShellBash:       goldenCompletionBash,
		completion.ShellZsh:        goldenCompletionZsh,
		completion.ShellFish:       goldenCompletionFish,
		completion.ShellPowerShell: goldenCompletionPowershell,
		completion.ShellElvish:     goldenCompletionElvish,
		completion.ShellNushell:    goldenCompletionNushell,
	}

	for _, shellName := range completion.SupportedShells() {
		shell := completion.Shell(shellName)

		t.Run(shellName+" script generation", func(t *testing.T) {
			t.Parallel()

			assertx.MapContainsKey(t, goldens, shell, "missing golden for shell %s", shellName)

			expected := goldens[shell]
			if shell == completion.ShellPowerShell && runtime.GOOS == "windows" {
				expected = strings.ReplaceAll(expected, "-CommandName 'myapp' # 'myapp.exe'", "-CommandName 'myapp', 'myapp.exe'")
				expected = strings.ReplaceAll(expected, "-CommandName 'ma' # 'ma.exe'", "-CommandName 'ma', 'ma.exe'")
				expected = strings.ReplaceAll(expected, "-CommandName 'app' # 'app.exe'", "-CommandName 'app', 'app.exe'")
			}

			output, err := completion.Generate(shell, opts)

			assert.NoError(t, err)
			assertGolden(t, "testdata/completion/"+shellName+".golden", expected, output)
		})
	}
}

func TestCompletionCommand_Shell(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	cli := new(StructCompletionCLI)
	app := conga.New(cli).
		EnableCompletion().
		Name("myapp").
		Stdout(&buffer).
		Args([]string{"completion", "bash"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "bash", cli.Completion.Shell())
}

func TestCompletionCommand_ShellNilReceiver(t *testing.T) {
	t.Parallel()

	var command *conga.CompletionCommand

	assert.Zero(t, command.Shell())
}

func TestCompletionCommand_StructBased(t *testing.T) {
	t.Parallel()

	t.Run("execute completion bash", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[StructCompletionCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"completion", "bash"})

		err := app.Run()

		assert.NoError(t, err)
		assertGolden(t, "testdata/completion/command_bash.golden", goldenCompletionCommandBash, buffer.String())
	})

	t.Run("execute completion zsh", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[StructCompletionCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"completion", "zsh"})

		err := app.Run()

		assert.NoError(t, err)
		assertGolden(t, "testdata/completion/command_zsh.golden", goldenCompletionCommandZsh, buffer.String())
	})

	t.Run("execute completion powershell", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[StructCompletionCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"completion", "powershell"})

		err := app.Run()

		expected := goldenCompletionCommandPowershell
		if runtime.GOOS == "windows" {
			expected = strings.ReplaceAll(expected, "-CommandName 'myapp' # 'myapp.exe'", "-CommandName 'myapp', 'myapp.exe'")
		}

		assert.NoError(t, err)
		assertGolden(t, "testdata/completion/command_powershell.golden", expected, buffer.String())
	})
}

//nolint:paralleltest // Mutates global os.Args for invocation name testing.
func TestCompletionCommand_Argv0(t *testing.T) {
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	os.Args = []string{"/usr/local/bin/foobar", "completion", "zsh"}

	var buffer bytes.Buffer

	app := conga.New[StructCompletionCLI]().
		EnableCompletion().
		Name("myapp").
		Stdout(&buffer).
		Args([]string{"completion", "zsh"})

	err := app.Run()

	assert.NoError(t, err)

	expected, err := completion.Generate(completion.ShellZsh, completion.DriverOptions{CommandName: "foobar", EnvPrefix: "MYAPP_"})
	assert.NoError(t, err)
	assert.Equal(t, expected, buffer.String())
}

func TestCompletionCommand_StructTags(t *testing.T) {
	t.Parallel()

	t.Run("execute customized comp subcommand name", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[CustomNamedCompletionCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"comp", "fish"})

		err := app.Run()

		assert.NoError(t, err)

		expected, err := completion.Generate(completion.ShellFish, completion.DriverOptions{CommandName: "myapp"})
		assert.NoError(t, err)
		assert.Equal(t, expected, buffer.String())
	})

	t.Run("execute customized comp subcommand via alias", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[CustomNamedCompletionCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"completion", "fish"})

		err := app.Run()

		assert.NoError(t, err)

		expected, err := completion.Generate(completion.ShellFish, completion.DriverOptions{CommandName: "myapp"})
		assert.NoError(t, err)
		assert.Equal(t, expected, buffer.String())
	})
}

func TestApp_Completion_Fluent(t *testing.T) {
	t.Parallel()

	t.Run("mounts completion subcommand when enabled on multi-command app", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[HierarchicalAppCLI]().
			EnableCompletion().
			Name("cloudapp").
			Stdout(&buffer).
			Args([]string{"completion", "bash"})

		err := app.Run()

		assert.NoError(t, err)

		expected, err := completion.Generate(completion.ShellBash, completion.DriverOptions{CommandName: "cloudapp"})
		assert.NoError(t, err)
		assert.Equal(t, expected, buffer.String())
	})

	t.Run("flat app uses completion flag when enabled", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[PlainAppCLI]().
			EnableCompletion().
			Name("plainapp").
			Stdout(&buffer).
			Args([]string{"--completion", "bash"})

		err := app.Run()

		assert.NoError(t, err)

		expected, err := completion.Generate(completion.ShellBash, completion.DriverOptions{CommandName: "plainapp"})
		assert.NoError(t, err)
		assert.Equal(t, expected, buffer.String())
	})

	t.Run("flat app rejects completion subcommand when not enabled", func(t *testing.T) {
		t.Parallel()

		app := conga.New[PlainAppCLI]().
			Name("plainapp").
			Args([]string{"completion", "bash"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `unexpected argument "completion"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
	})

	t.Run("unknown flag when completion is not enabled", func(t *testing.T) {
		t.Parallel()

		app := conga.New[PlainAppCLI]().
			Name("plainapp").
			Args([]string{"--completion", "bash"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `unknown flag "--completion"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
	})
}

func TestCompletionScript_EnvPrefix(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		name       string
		options    []conga.CompletionOption
		wantPrefix string
	}{
		"derives from application name":       {name: "myapp", wantPrefix: "MYAPP_"},
		"normalizes the application name":     {name: "my-app", wantPrefix: "MY_APP_"},
		"punctuation-only name falls back":    {name: "!!!", wantPrefix: "APP_"},
		"digit-leading name gains underscore": {name: "7z", wantPrefix: "_7Z_"},
		"zero-leading name gains underscore":  {name: "0app", wantPrefix: "_0APP_"},
		"nine-leading name gains underscore":  {name: "9app", wantPrefix: "_9APP_"},
		"digits 0 and 9 in name":              {name: "app09", wantPrefix: "APP09_"},
		"digit-leading separated name":        {name: "2fa-tool", wantPrefix: "_2FA_TOOL_"},
		"explicit prefix overrides the name":  {name: "myapp", options: []conga.CompletionOption{conga.CompletionEnvPrefix("taskctl")}, wantPrefix: "TASKCTL_"},
		"normalizes the explicit prefix":      {name: "myapp", options: []conga.CompletionOption{conga.CompletionEnvPrefix("task-ctl")}, wantPrefix: "TASK_CTL_"},
		"empty prefix keeps derivation":       {name: "myapp", options: []conga.CompletionOption{conga.CompletionEnvPrefix("")}, wantPrefix: "MYAPP_"},
		"nil option is skipped":               {name: "myapp", options: []conga.CompletionOption{nil}, wantPrefix: "MYAPP_"},
	}

	for label, testCase := range tests {
		t.Run(label, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[PlainAppCLI]().
				Name(testCase.name).
				EnableCompletion(testCase.options...).
				Stdout(&buffer).
				Args([]string{"--completion", "zsh"})

			err := app.Run()

			assert.NoError(t, err)

			expected, err := completion.Generate(completion.ShellZsh, completion.DriverOptions{CommandName: testCase.name, EnvPrefix: testCase.wantPrefix})
			assert.NoError(t, err)
			assert.Equal(t, expected, buffer.String())
		})
	}
}

func TestCompletion_DigitLeadingDerivedPrefixDescriptionsToggle(t *testing.T) {
	t.Parallel()

	t.Run("unset shows descriptions", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[PlainAppCLI]().
			Name("7z").
			EnableCompletion().
			Stdout(&buffer).
			Args([]string{"__complete", "fish", "--"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t,
			"--name\tApp name\n"+
				"--help\tShow help\n"+
				"--version\tShow version\n"+
				"--completion\tGenerate shell completion script",
			buffer.String())
	})
}

func TestCompletion_DigitLeadingDerivedPrefixDescriptionsToggle_Sequential(t *testing.T) {
	t.Run("underscore-led variable hides descriptions", func(t *testing.T) {
		t.Setenv("_7Z_COMPLETION_DESCRIPTIONS", "0")

		var buffer bytes.Buffer

		app := conga.New[PlainAppCLI]().
			Name("7z").
			EnableCompletion().
			Stdout(&buffer).
			Args([]string{"__complete", "fish", "--"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "--name\n--help\n--version\n--completion", buffer.String())
	})
}

func TestCompletionScript_DigitLeadingExplicitEnvPrefixRejected(t *testing.T) {
	t.Parallel()

	app := conga.New[PlainAppCLI]().
		Name("myapp").
		EnableCompletion(conga.CompletionEnvPrefix("2fa")).
		Args([]string{"--completion", "zsh"})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `completion environment prefix "2FA_" begins with a digit`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestCompletionScript_EnvPrefixResolvedAfterBuilderChain(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[PlainAppCLI]().
		EnableCompletion().
		Name("lateapp").
		Stdout(&buffer).
		Args([]string{"--completion", "zsh"})

	err := app.Run()

	assert.NoError(t, err)

	expected, err := completion.Generate(completion.ShellZsh, completion.DriverOptions{CommandName: "lateapp", EnvPrefix: "LATEAPP_"})
	assert.NoError(t, err)
	assert.Equal(t, expected, buffer.String())
}

type completionCommandWithConfigCLI struct {
	Config     conga.OptionalFlag[string] `help:"Config path"`
	Completion conga.CompletionCommand    `summary:"Generate shell completion scripts"`
}

type nestedCompletionRootCLI struct {
	Tool conga.Command[nestedCompletionToolCLI] `summary:"Tool command"`
}

type nestedCompletionToolCLI struct {
	noopRunner

	Completion conga.CompletionCommand `summary:"Generate shell completion scripts"`
}

func TestCompletionCommand_Errors(t *testing.T) {
	t.Parallel()

	const supportedShellsNote = "supported shells: bash, elvish, fish, nushell, powershell, zsh"

	tests := []struct {
		name      string
		args      []string
		wantError string
		wantNote  string
		wantUsage string
		nested    bool
	}{
		{
			name:      "unknown shell argument",
			args:      []string{"completion", "unknownshell"},
			wantError: `unknown shell "unknownshell"`,
			wantNote:  supportedShellsNote,
			wantUsage: "Usage:\n  myapp completion [<shell>]\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "unknown shell after terminator",
			args:      []string{"completion", "--", "nope"},
			wantError: `unknown shell "nope"`,
			wantNote:  supportedShellsNote,
			wantUsage: "Usage:\n  myapp completion [<shell>]\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "negative number as shell",
			args:      []string{"completion", "-5"},
			wantError: `unknown shell "-5"`,
			wantNote:  supportedShellsNote,
			wantUsage: "Usage:\n  myapp completion [<shell>]\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "unknown mixed-case shell before valid shell reports as typed",
			args:      []string{"completion", "Nope", "bash"},
			wantError: `unknown shell "Nope"`,
			wantNote:  supportedShellsNote,
			wantUsage: "Usage:\n  myapp completion [<shell>]\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "second valid shell rejected",
			args:      []string{"completion", "bash", "zsh"},
			wantError: `unexpected argument "zsh"`,
			wantUsage: "Usage:\n  myapp completion bash\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "unknown second word after valid shell rejected",
			args:      []string{"completion", "bash", "nope"},
			wantError: `unexpected argument "nope"`,
			wantUsage: "Usage:\n  myapp completion bash\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "second word after terminator rejected",
			args:      []string{"completion", "bash", "--", "nope"},
			wantError: `unexpected argument "nope"`,
			wantUsage: "Usage:\n  myapp completion bash\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "empty second word after valid shell rejected",
			args:      []string{"completion", "bash", ""},
			wantError: `unexpected argument ""`,
			wantUsage: "Usage:\n  myapp completion bash\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "second word after empty shell rejected",
			args:      []string{"completion", "", "bash"},
			wantError: `unexpected argument "bash"`,
			wantUsage: "Usage:\n  myapp completion [<shell>]\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "unknown flag after unknown shell omits unknown shell from usage",
			args:      []string{"completion", "unknownshell", "--bogus"},
			wantError: `unknown flag "--bogus"`,
			wantUsage: "Usage:\n  myapp completion [<shell>]\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "unknown flag after valid shell keeps shell in usage",
			args:      []string{"completion", "bash", "--bogus"},
			wantError: `unknown flag "--bogus"`,
			wantUsage: "Usage:\n  myapp completion bash\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "unknown flag before valid shell keeps shell in usage",
			args:      []string{"completion", "--bogus", "bash"},
			wantError: `unknown flag "--bogus"`,
			wantUsage: "Usage:\n  myapp completion bash\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "unknown flag before unknown shell omits unknown shell from usage",
			args:      []string{"completion", "--bogus", "unknownshell"},
			wantError: `unknown flag "--bogus"`,
			wantUsage: "Usage:\n  myapp completion [<shell>]\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "invalid help flag value prints error without usage block",
			args:      []string{"completion", "bash", "--help=maybe"},
			wantError: `invalid boolean value "maybe" for flag --help`,
			wantNote:  "expected true or false (or 1 or 0)",
			wantUsage: "",
		},
		{
			name:      "unknown flag before invalid help flag value reports unknown flag with shell usage",
			args:      []string{"completion", "bash", "--bogus", "--help=maybe"},
			wantError: `unknown flag "--bogus"`,
			wantUsage: "Usage:\n  myapp completion bash\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "shell word before completion with shell after",
			args:      []string{"fish", "completion", "zsh"},
			wantError: `unexpected argument "fish"`,
			wantUsage: "Usage:\n  myapp completion zsh\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "operand before completion with shell after",
			args:      []string{"foo", "completion", "bash"},
			wantError: `unexpected argument "foo"`,
			wantUsage: "Usage:\n  myapp completion bash\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "operand before completion without shell",
			args:      []string{"foo", "completion"},
			wantError: `unexpected argument "foo"`,
			wantUsage: "Usage:\n  myapp completion [<shell>]\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "shell word before completion without shell",
			args:      []string{"bash", "completion"},
			wantError: `unexpected argument "bash"`,
			wantUsage: "Usage:\n  myapp completion [<shell>]\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "negative number before completion with shell after",
			args:      []string{"-5", "completion", "bash"},
			wantError: `unexpected argument "-5"`,
			wantUsage: "Usage:\n  myapp completion bash\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "unknown flag before completion keeps trailing shell in usage",
			args:      []string{"fish", "--bogus", "completion", "zsh"},
			wantError: `unknown flag "--bogus"`,
			wantUsage: "Usage:\n  myapp completion zsh\n\nRun 'myapp completion --help' for more information.",
		},
		{
			name:      "operand between parent command and completion",
			args:      []string{"tool", "foo", "completion", "bash"},
			wantError: `unexpected argument "foo"`,
			wantUsage: "Usage:\n  myapp tool completion bash\n\nRun 'myapp tool completion --help' for more information.",
			nested:    true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				err  error
				code int
				used string
			)

			if testCase.nested {
				app := conga.New[nestedCompletionRootCLI]().
					EnableCompletion().
					Name("myapp").
					Args(testCase.args)

				err = app.Run()
				code = app.ExitCode(err)
				used = app.UsageBlock(err)
			} else {
				app := conga.New[completionCommandWithConfigCLI]().
					EnableCompletion().
					Name("myapp").
					Args(testCase.args)

				err = app.Run()
				code = app.ExitCode(err)
				used = app.UsageBlock(err)
			}

			assert.Error(t, err)
			assert.Equal(t, testCase.wantError, err.Error())
			assert.Equal(t, []string(nil), errlines.Origins(err))
			assert.Equal(t, testCase.wantNote, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 2, code)
			assert.Equal(t, testCase.wantUsage, used)
		})
	}

	t.Run("unknown shell with UsageFull renders generic completion help", func(t *testing.T) {
		t.Parallel()

		app := conga.New[completionCommandWithConfigCLI]().
			EnableCompletion().
			Name("myapp").
			UsageOnError(conga.UsageFull).
			Args([]string{"completion", "unknownshell"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `unknown shell "unknownshell"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, supportedShellsNote, errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))

		usageBlock := app.UsageBlock(err)
		assert.Equal(t, goldenHelpSectionUsageMyappCompletion, helpSection(usageBlock, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, helpSection(usageBlock, "Supported shells"))
	})

	t.Run("shell after terminator prints script", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[completionCommandWithConfigCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"completion", "--", "bash"})

		err := app.Run()

		assert.NoError(t, err)

		expected, err := completion.Generate(completion.ShellBash, completion.DriverOptions{CommandName: "myapp"})
		assert.NoError(t, err)
		assert.Equal(t, expected, buffer.String())
	})

	t.Run("shell after root flag prints script", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[completionCommandWithConfigCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"completion", "--config", "x", "bash"})

		err := app.Run()

		assert.NoError(t, err)

		expected, err := completion.Generate(completion.ShellBash, completion.DriverOptions{CommandName: "myapp"})
		assert.NoError(t, err)
		assert.Equal(t, expected, buffer.String())
	})
}

func TestCompletionCommand_Help(t *testing.T) {
	t.Parallel()

	genericCases := []struct {
		name string
		args []string
	}{
		{name: "empty shell", args: []string{"completion", ""}},
		{name: "root flag with non-shell value", args: []string{"completion", "--config", "x"}},
		{name: "root flag with shell-like value", args: []string{"completion", "--config", "bash"}},
		{name: "unknown shell with help", args: []string{"completion", "unknownshell", "--help"}},
		{name: "help before unknown shell", args: []string{"completion", "--help", "unknownshell"}},
		{name: "unknown shell before valid shell with help", args: []string{"completion", "nope", "bash", "--help"}},
		{name: "operand before completion with help", args: []string{"foo", "completion", "--help"}},
	}

	for _, testCase := range genericCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[completionCommandWithConfigCLI]().
				EnableCompletion().
				Name("myapp").
				Stdout(&buffer).
				Args(testCase.args)

			err := app.Run()

			assert.NoError(t, err)

			output := buffer.String()
			assert.Equal(t, goldenHelpSectionUsageMyappCompletion, helpSection(output, "Usage"))
			assert.Equal(t, goldenHelpSectionSupportedShells, helpSection(output, "Supported shells"))
		})
	}

	shellHelpCases := []struct {
		name      string
		args      []string
		reference []string
		wantUsage string
	}{
		{
			name:      "padded uppercase shell with help",
			args:      []string{"completion", " BASH ", "--help"},
			reference: []string{"completion", "bash", "--help"},
			wantUsage: "Usage:\n  myapp completion bash\n",
		},
		{
			name:      "help before valid shell",
			args:      []string{"completion", "--help", "bash"},
			reference: []string{"completion", "bash", "--help"},
			wantUsage: "Usage:\n  myapp completion bash\n",
		},
		{
			name:      "valid shell before unknown word with help",
			args:      []string{"completion", "bash", "nope", "--help"},
			reference: []string{"completion", "bash", "--help"},
			wantUsage: "Usage:\n  myapp completion bash\n",
		},
		{
			name:      "operand before completion with shell and help",
			args:      []string{"fish", "completion", "zsh", "--help"},
			reference: []string{"completion", "zsh", "--help"},
			wantUsage: "Usage:\n  myapp completion zsh\n",
		},
	}

	for _, testCase := range shellHelpCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				buffer    bytes.Buffer
				refBuffer bytes.Buffer
			)

			app := conga.New[completionCommandWithConfigCLI]().
				EnableCompletion().
				Name("myapp").
				Stdout(&buffer).
				Args(testCase.args)

			refApp := conga.New[completionCommandWithConfigCLI]().
				EnableCompletion().
				Name("myapp").
				Stdout(&refBuffer).
				Args(testCase.reference)

			err := app.Run()
			refErr := refApp.Run()

			assert.NoError(t, err)
			assert.NoError(t, refErr)

			output := buffer.String()
			assert.Equal(t, refBuffer.String(), output)
			assert.Equal(t, testCase.wantUsage, helpSection(output, "Usage"))
		})
	}
}

func TestCompletionCommand_NoShellShowsHelp(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[StructCompletionCLI]().
		EnableCompletion().
		Name("myapp").
		Stdout(&buffer).
		Args([]string{"completion"})

	err := app.Run()

	assert.NoError(t, err)

	// Bare `completion` renders its help screen (supported shells plus
	// current-shell enable hints) instead of failing. The enable hint is
	// derived from the live process chain, so only the static sections are pinned.
	output := buffer.String()
	assert.Equal(t, goldenHelpSectionUsageMyappCompletion, helpSection(output, "Usage"))
	assert.Equal(t, goldenHelpSectionArgumentsShell, helpSection(output, "Arguments"))
	assert.Equal(t, goldenHelpSectionSupportedShells, helpSection(output, "Supported shells"))
	assert.Equal(t, goldenHelpSectionFlagsHelp, helpSection(output, "Flags"))
}

func TestCompletionCommand_InteractiveTAB(t *testing.T) {
	t.Parallel()

	t.Run("complete shells after completion subcommand", func(t *testing.T) {
		t.Parallel()

		app := conga.New[StructCompletionCLI]().
			EnableCompletion().
			Name("myapp")

		invoked, formatted := app.CompleteForShell("fish", []string{"completion", ""})

		assertx.Len(t, invoked.Items, 6)
		assert.Equal(t, "bash\tBourne Again SHell\nelvish\tElvish shell\nfish\tFriendly interactive shell\nnushell\tNushell shell\npowershell\tPowerShell / pwsh\nzsh\tZ shell", formatted)
	})

	t.Run("complete shell prefix", func(t *testing.T) {
		t.Parallel()

		app := conga.New[StructCompletionCLI]().
			EnableCompletion().
			Name("myapp")

		invoked, formatted := app.CompleteForShell("fish", []string{"completion", "ba"})

		assertx.Len(t, invoked.Items, 1)
		assert.Equal(t, "bash", invoked.Items[0].Value)
		assert.Equal(t, "bash\tBourne Again SHell", formatted)
	})

	t.Run("simulate TAB for flags including built-in help", func(t *testing.T) {
		t.Parallel()

		app := conga.New[StructCompletionCLI]().
			EnableCompletion().
			Name("myapp")

		_, formatted := app.CompleteForShell("fish", []string{"--"})

		assert.Equal(t,
			"--verbose\tVerbose output\n"+
				"--help\tShow help\n"+
				"--version\tShow version",
			formatted)
	})

	t.Run("simulate TAB prefix filter on flags", func(t *testing.T) {
		t.Parallel()

		app := conga.New[StructCompletionCLI]().
			EnableCompletion().
			Name("myapp")

		invoked, formatted := app.CompleteForShell("fish", []string{"--he"})

		assertx.Len(t, invoked.Items, 1)
		assert.Equal(t, "--help", invoked.Items[0].Value)
		assert.Equal(t, "--help\tShow help", formatted)
	})
}

func TestCompletionCommand_InteractiveTAB_Sequential(t *testing.T) {
	t.Run("mismatched executable name", func(t *testing.T) {
		// Binary invoked as ./bin/custom-cli instead of "myapp".
		compLine := "./bin/custom-cli completion ba"
		t.Setenv("COMP_LINE", compLine)
		t.Setenv("COMP_POINT", strconv.Itoa(len(compLine)))

		app := conga.New[StructCompletionCLI]().
			EnableCompletion().
			Name("myapp")

		invoked, formatted := app.CompleteForShell("bash", nil)

		assertx.Len(t, invoked.Items, 1)
		assert.Equal(t, "bash", invoked.Items[0].Value)
		assert.Equal(t, "D\t\nC\tbash", formatted)
	})
}

func TestSingleCommand_InteractiveTAB(t *testing.T) {
	t.Parallel()

	t.Run("root TAB on single command expands flags and hides completion subcommand", func(t *testing.T) {
		t.Parallel()

		app := conga.New[DomainDemoCLI]().
			EnableCompletion().
			Name("domain-demo")

		invoked, _ := app.CompleteForShell("fish", []string{""})

		assert.Equal(t, []string{
			"--config-file",
			"--output-dir",
			"--max-memory",
			"--ports",
			"--help",
			"--version",
			"--completion",
			"-c",
			"-o",
			"-m",
			"-p",
		}, slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value }))

		for _, item := range invoked.Items {
			assert.NotEqual(t, "commands", item.Tag)
		}
	})

	t.Run("typing 'c' on single command does not complete completion", func(t *testing.T) {
		t.Parallel()

		app := conga.New[DomainDemoCLI]().
			EnableCompletion().
			Name("domain-demo")

		invoked, _ := app.CompleteForShell("fish", []string{"c"})

		assert.Zero(t, invoked.Items)
	})

	t.Run("flag prefix filter on single command matches config-file and completion", func(t *testing.T) {
		t.Parallel()

		app := conga.New[DomainDemoCLI]().
			EnableCompletion().
			Name("domain-demo")

		invoked, _ := app.CompleteForShell("fish", []string{"--co"})

		assertx.Len(t, invoked.Items, 2)
		assert.Equal(t, "--config-file", invoked.Items[0].Value)
		assert.Equal(t, "--completion", invoked.Items[1].Value)
	})
}

func TestCompletion_PureFlagsCommandWithRequiredFlag(t *testing.T) {
	t.Parallel()

	shells := []string{"bash", "zsh", "fish", "powershell", "elvish", "nushell"}

	for _, shell := range shells {
		t.Run("generate completion script for "+shell, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			app := conga.New[RequiredFlagsCLI]().
				EnableCompletion().
				Name("constraints-demo").
				Stdout(&buffer).
				Args([]string{"--completion", shell})

			err := app.Run()

			assert.NoError(t, err)

			expected, err := completion.Generate(completion.Shell(shell), completion.DriverOptions{CommandName: "constraints-demo", EnvPrefix: "CONSTRAINTS_DEMO_"})
			assert.NoError(t, err)
			assert.Equal(t, expected, buffer.String())
		})
	}

	t.Run("--help displays completion flag alongside declared flags", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[RequiredFlagsCLI]().
			EnableCompletion().
			Name("constraints-demo").
			Stdout(&buffer).
			Args([]string{"--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpCompletionRequiredFlags, buffer.String())
	})

	t.Run("interactive completion discovers all flags without required flag error", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RequiredFlagsCLI]().
			EnableCompletion().
			Name("constraints-demo")

		invoked, _ := app.CompleteForShell("zsh", []string{"--"})

		assert.Equal(t, []string{
			"--api-key",
			"--username",
			"--password",
			"--json",
			"--yaml",
			"--table",
			"--zones",
			"--port",
			"--env",
			"--help",
			"--version",
			"--completion",
		}, slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value }))
	})

	t.Run("missing required flag is still strictly enforced during standard execution", func(t *testing.T) {
		t.Parallel()

		app := conga.New[RequiredFlagsCLI]().
			EnableCompletion().
			Name("constraints-demo").
			Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, "flag --api-key is required", err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 2, app.ExitCode(err))
	})
}

//nolint:paralleltest // t.Setenv cannot be used with t.Parallel
func TestCompletionHelp_PerShell_Sequential(t *testing.T) {
	// The zsh setup steps depend on HOMEBREW_PREFIX.
	t.Setenv("HOMEBREW_PREFIX", "")

	cases := []struct {
		shell  string
		golden string
	}{
		{shell: "bash", golden: goldenHelpCompletionCommandBash},
		{shell: "zsh", golden: goldenHelpCompletionCommandZsh},
		{shell: "fish", golden: goldenHelpCompletionCommandFish},
		{shell: "powershell", golden: goldenHelpCompletionCommandPowershell},
		{shell: "elvish", golden: goldenHelpCompletionCommandElvish},
		{shell: "nushell", golden: goldenHelpCompletionCommandNushell},
	}

	for _, testCase := range cases {
		t.Run(testCase.shell+" enable instructions", func(t *testing.T) {
			var buffer bytes.Buffer

			app := conga.New[StructCompletionCLI]().
				EnableCompletion().
				Name("myapp").
				Stdout(&buffer).
				Args([]string{"completion", testCase.shell, "--help"})

			err := app.Run()

			expected := testCase.golden
			if testCase.shell == "bash" {
				if current, ok := completion.DetectCurrentShell(); ok && completion.ShouldWarnBash(current) {
					expected = strings.Replace(
						expected,
						"To load completions in your current shell session, run:",
						"Bash completion requires bash 4.4+. macOS's bundled /bin/bash is still 3.2.57,\n"+
							"so install a newer bash via Homebrew (or use zsh, the default since Catalina).\n\n"+
							"To load completions in your current shell session, run:",
						1,
					)
				}
			}

			assert.NoError(t, err)
			assert.Equal(t, expected, buffer.String())
		})
	}
}

func TestCompletionHelp_Generic(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[StructCompletionCLI]().
		EnableCompletion().
		Name("myapp").
		Stdout(&buffer).
		Args([]string{"completion", "--help"})

	err := app.Run()

	assert.NoError(t, err)

	output := buffer.String()
	assert.Equal(t, goldenHelpSectionUsageMyappCompletion, helpSection(output, "Usage"))
	assert.Equal(t, goldenHelpSectionArgumentsShell, helpSection(output, "Arguments"))
	assert.Equal(t, goldenHelpSectionSupportedShells, helpSection(output, "Supported shells"))
	assert.Equal(t, goldenHelpSectionFlagsHelp, helpSection(output, "Flags"))

	// Negative invariant: the generic completion screen inherits no root flags.
	assert.NotContains(t, output, "Global Flags")
	assert.NotContains(t, output, "--verbose")
}

func TestCompletionFlag_FlatCLI(t *testing.T) {
	t.Parallel()

	t.Run("bare completion flag with help renders generic completion help", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[PlainAppCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"--completion", "--help"})

		err := app.Run()

		assert.NoError(t, err)

		output := buffer.String()
		assert.Equal(t, goldenHelpSectionUsageMyappCompletionFlag, helpSection(output, "Usage"))
		assert.Equal(t, goldenHelpSectionSupportedShells, helpSection(output, "Supported shells"))
		assert.Equal(t, goldenHelpSectionFlagsHelp, helpSection(output, "Flags"))
	})

	t.Run("attached completion flag with valid shell outputs completion script", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[PlainAppCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"--completion=zsh"})

		err := app.Run()

		assert.NoError(t, err)

		expected, err := completion.Generate(completion.ShellZsh, completion.DriverOptions{CommandName: "myapp", EnvPrefix: "MYAPP_"})
		assert.NoError(t, err)
		assert.Equal(t, expected, buffer.String())
	})

	t.Run("completion flag ignores trailing word", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[PlainAppCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"--completion", "bash", "extra"})

		err := app.Run()

		assert.NoError(t, err)

		expected, err := completion.Generate(
			completion.ShellBash,
			completion.DriverOptions{CommandName: "myapp", EnvPrefix: "MYAPP_"},
		)
		assert.NoError(t, err)
		assert.Equal(t, expected, buffer.String())
	})

	t.Run("repeated completion flag selects last value", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[PlainAppCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"--completion=bash", "--completion=zsh"})

		err := app.Run()

		assert.NoError(t, err)

		expected, err := completion.Generate(completion.ShellZsh, completion.DriverOptions{CommandName: "myapp", EnvPrefix: "MYAPP_"})
		assert.NoError(t, err)
		assert.Equal(t, expected, buffer.String())
	})

	t.Run("separated completion flag predicts supported shells", func(t *testing.T) {
		t.Parallel()

		app := conga.New[PlainAppCLI]().
			EnableCompletion()

		_, formatted := app.CompleteForShell("fish", []string{"--completion", ""})

		assert.Equal(t,
			"bash\tBourne Again SHell\n"+
				"elvish\tElvish shell\n"+
				"fish\tFriendly interactive shell\n"+
				"nushell\tNushell shell\n"+
				"powershell\tPowerShell / pwsh\n"+
				"zsh\tZ shell",
			formatted)
	})

	t.Run("separated completion flag value filters shells by prefix", func(t *testing.T) {
		t.Parallel()

		app := conga.New[PlainAppCLI]().
			EnableCompletion()

		invoked, formatted := app.CompleteForShell("fish", []string{"--completion", "z"})

		assertx.Len(t, invoked.Items, 1)
		assert.Equal(t, "zsh", invoked.Items[0].Value)
		assert.Equal(t, "zsh\tZ shell", formatted)
	})

	t.Run("attached completion flag predicts supported shells", func(t *testing.T) {
		t.Parallel()

		app := conga.New[PlainAppCLI]().
			EnableCompletion()

		invoked, _ := app.CompleteForShell("fish", []string{"--completion=z"})

		assertx.Len(t, invoked.Items, 1)
		assert.Equal(t, "--completion=zsh", invoked.Items[0].Value)
	})

	t.Run("completion flag with invalid shell returns exit code 2", func(t *testing.T) {
		t.Parallel()

		var (
			buffer   bytes.Buffer
			exitCode int
		)

		app := conga.New[PlainAppCLI]().
			EnableCompletion().
			Stderr(&buffer).
			ExitFunc(func(code int) {
				exitCode = code
			}).
			Args([]string{"--completion", "invalidshell"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `unknown shell "invalidshell"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "supported shells: bash, elvish, fish, nushell, powershell, zsh", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)

		app.Exit(err)

		assert.Equal(t, 2, exitCode)
		assert.Equal(t, goldenErrorsUnknownShell, buffer.String())
	})

	t.Run("completion flag with invalid shell and help returns exit code 2", func(t *testing.T) {
		t.Parallel()

		var (
			buffer   bytes.Buffer
			exitCode int
		)

		app := conga.New[PlainAppCLI]().
			EnableCompletion().
			Stderr(&buffer).
			ExitFunc(func(code int) {
				exitCode = code
			}).
			Args([]string{"--completion", "invalidshell", "--help"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `unknown shell "invalidshell"`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "supported shells: bash, elvish, fish, nushell, powershell, zsh", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.ErrorAs[*conga.UsageError](t, err)

		app.Exit(err)

		assert.Equal(t, 2, exitCode)
		assert.Equal(t, goldenErrorsUnknownShell, buffer.String())
	})
}

func TestCompletionFlag_FlatCLI_Sequential(t *testing.T) {
	t.Run("attached completion flag with help renders per-shell help", func(t *testing.T) {
		// The zsh setup steps depend on HOMEBREW_PREFIX.
		t.Setenv("HOMEBREW_PREFIX", "")

		var buffer bytes.Buffer

		app := conga.New[PlainAppCLI]().
			EnableCompletion().
			Name("myapp").
			Stdout(&buffer).
			Args([]string{"--completion=zsh", "--help"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpCompletionZsh, buffer.String())
	})
}

//nolint:paralleltest // t.Setenv cannot be used with t.Parallel
func TestCompletion_FirstPositionalPathPreserved_Sequential(t *testing.T) {
	t.Setenv("CONGA_COLOR", "0")

	shells := []struct {
		name string
		want string
	}{
		{name: "bash", want: "D\t\nC\tred"},
		{name: "zsh", want: "D\x1f\x1f\nC\x1farguments\x1fred\x1f\x1fred \x1f"},
		{name: "fish", want: "red"},
		{name: "powershell", want: `{"candidates":[{"value":"red ","display":"red","description":" ","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`},
	}
	firstArgs := []string{"/x/one", "./rel/path", "tool.exe", "myapp"}

	for _, shell := range shells {
		for _, firstArg := range firstArgs {
			t.Run(shell.name+"_"+firstArg, func(t *testing.T) {
				var buffer bytes.Buffer

				app := conga.New[TwoPositionalArgsCLI]().
					EnableCompletion().
					Name("myapp").
					Stdout(&buffer).
					Args([]string{"__complete", shell.name, firstArg, "r"})

				err := app.Run()

				assert.NoError(t, err)
				assert.Equal(t, shell.want, buffer.String())
			})
		}
	}
}
