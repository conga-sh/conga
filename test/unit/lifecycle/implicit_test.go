package lifecycle_test

import (
	"bytes"
	"context"
	"fmt"
	"runtime"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

type implicitRunCmd struct {
	DryRun conga.OptionalFlag[bool] `help:"Print what would run" short:"n"`
	File   conga.RequiredArg[string]
	Args   conga.RawArgs

	executed bool
	path     string
}

func (c *implicitRunCmd) Run(_ context.Context, session *conga.Session) error {
	c.executed = true
	c.path = session.Path()

	return nil
}

type implicitInstallCmd struct {
	Frozen conga.OptionalFlag[bool] `help:"Skip network access"`

	executed bool
}

func (c *implicitInstallCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

type implicitRootCLI struct {
	Exec    conga.Command[implicitRunCmd]     `implicit:"true"                name:"run" summary:"Execute a file"`
	Install conga.Command[implicitInstallCmd] `summary:"Install dependencies"`
}

type implicitSiblingValueCmd struct {
	Env    conga.OptionalFlag[string] `name:"env"`
	Frozen conga.OptionalFlag[bool]   `name:"frozen"`

	executed bool
	env      string
	frozen   bool
}

func (c *implicitSiblingValueCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true
	c.env = c.Env.Get()
	c.frozen = c.Frozen.Get()

	return nil
}

type implicitSiblingValueRootCLI struct {
	Exec   conga.Command[implicitRunCmd]          `implicit:"true" name:"run"`
	Deploy conga.Command[implicitSiblingValueCmd] `name:"deploy"`
}

type implicitSiblingRawRunCmd struct {
	Args conga.RawArgs

	executed bool
	raw      []string
}

func (c *implicitSiblingRawRunCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true
	c.raw = c.Args.Get()

	return nil
}

type implicitSiblingRawRootCLI struct {
	Exec   conga.Command[implicitSiblingRawRunCmd] `implicit:"true" name:"run"`
	Deploy conga.Command[implicitSiblingValueCmd]  `name:"deploy"`
}

type implicitRunnableRootCLI struct {
	Exec    conga.Command[implicitRunCmd]     `implicit:"true"                name:"run" summary:"Execute a file"`
	Install conga.Command[implicitInstallCmd] `summary:"Install dependencies"`

	executed bool
	path     string
}

func (c *implicitRunnableRootCLI) Run(_ context.Context, session *conga.Session) error {
	c.executed = true
	c.path = session.Path()

	return nil
}

type implicitShortClusterCLI struct {
	Verbose conga.Counter                     `help:"Increase verbosity" short:"v"`
	Output  conga.OptionalFlag[string]        `short:"o"`
	Exec    conga.Command[implicitInstallCmd] `implicit:"true"           name:"run"`
}

type implicitRootValueFlagCLI struct {
	Output conga.OptionalFlag[string]        `short:"o"`
	Exec   conga.Command[implicitInstallCmd] `implicit:"true" name:"run"`

	executed bool
}

func (c *implicitRootValueFlagCLI) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

type implicitDeepJSONCmd struct {
	executed bool
}

func (c *implicitDeepJSONCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

type implicitDeepLeafCmd struct {
	Format conga.OptionalFlag[string]
	File   conga.RequiredArg[string]

	executed bool
	format   string
	file     string
}

func (c *implicitDeepLeafCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true
	c.format = c.Format.Get()
	c.file = c.File.Get()

	return nil
}

type implicitDeepMidCmd struct {
	JSON conga.Command[implicitDeepJSONCmd] `name:"json"`
	Run  conga.Command[implicitDeepLeafCmd] `implicit:"true" name:"run"`
}

type implicitDeepRootCLI struct {
	Mid conga.Command[implicitDeepMidCmd] `implicit:"true" name:"mid"`
}

type implicitVersionRawLeafCmd struct {
	Args     conga.RawArgs
	executed bool
	raw      []string
}

func (c *implicitVersionRawLeafCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true
	c.raw = c.Args.Get()

	return nil
}

type implicitVersionMidCmd struct {
	MidFlag conga.OptionalFlag[bool]                 `name:"mid-flag"`
	Exec    conga.Command[implicitVersionRawLeafCmd] `implicit:"true" name:"run"`
}

type implicitVersionRootCLI struct {
	Mid conga.Command[implicitVersionMidCmd] `implicit:"true" name:"mid"`
}

type implicitNumericRunCmd struct {
	Value conga.RequiredArg[int]

	executed bool
	value    int
}

func (c *implicitNumericRunCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true
	c.value = c.Value.Get()

	return nil
}

type implicitNumericRootCLI struct {
	Exec conga.Command[implicitNumericRunCmd] `implicit:"true" name:"run"`

	executed bool
}

func (c *implicitNumericRootCLI) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

type implicitNumericShortRootCLI struct {
	Level conga.OptionalFlag[bool]             `short:"5"`
	Exec  conga.Command[implicitNumericRunCmd] `implicit:"true" name:"run"`

	executed bool
}

func (c *implicitNumericShortRootCLI) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

type implicitNumericValueLeafCmd struct {
	executed bool
}

func (c *implicitNumericValueLeafCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

type implicitNumericValueRootCLI struct {
	Level conga.OptionalFlag[string]                 `short:"5"`
	Exec  conga.Command[implicitNumericValueLeafCmd] `implicit:"true" name:"run"`

	executed bool
	level    string
}

func (c *implicitNumericValueRootCLI) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true
	c.level = c.Level.Get()

	return nil
}

type implicitRunnableFlagsCmd struct {
	DryRun conga.OptionalFlag[bool]   `short:"n"`
	Output conga.OptionalFlag[string] `short:"o"`
	Args   conga.RawArgs

	executed bool
	dryRun   bool
	output   string
}

func (c *implicitRunnableFlagsCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true
	c.dryRun = c.DryRun.Get()
	c.output = c.Output.Get()

	return nil
}

type implicitRunnableFlagsRoot struct {
	Verbose conga.Counter                           `short:"v"`
	Exec    conga.Command[implicitRunnableFlagsCmd] `implicit:"true" name:"run"`
	Install conga.Command[implicitInstallCmd]       `name:"install"`

	executed bool
}

func (c *implicitRunnableFlagsRoot) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

type implicitDeepRunnableMidCmd struct {
	MidFlag conga.OptionalFlag[bool]           `name:"mid-flag"`
	JSON    conga.Command[implicitDeepJSONCmd] `name:"json"`
	Exec    conga.Command[implicitDeepLeafCmd] `implicit:"true" name:"run"`

	executed bool
}

func (c *implicitDeepRunnableMidCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

type implicitDeepRunnableRootCLI struct {
	Mid conga.Command[implicitDeepRunnableMidCmd] `implicit:"true" name:"mid"`
}

type implicitVersionShortShadowCmd struct {
	DryRun  conga.OptionalFlag[bool] `short:"n"`
	Verbose conga.OptionalFlag[bool] `short:"V"`

	executed bool
}

func (c *implicitVersionShortShadowCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

type implicitVersionShortShadowRoot struct {
	Exec conga.Command[implicitVersionShortShadowCmd] `implicit:"true" name:"run"`
}

type implicitVersionLongShadowCmd struct {
	Version conga.OptionalFlag[bool]

	executed bool
}

func (c *implicitVersionLongShadowCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

type implicitVersionLongShadowRoot struct {
	Exec conga.Command[implicitVersionLongShadowCmd] `implicit:"true" name:"run"`
}

type implicitVersionValueShadowCmd struct {
	Version conga.OptionalFlag[string]
	File    conga.OptionalArg[string]

	executed bool
}

func (c *implicitVersionValueShadowCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

type implicitVersionValueShadowRoot struct {
	Exec conga.Command[implicitVersionValueShadowCmd] `implicit:"true" name:"run"`
}

type implicitVersionShortValueShadowCmd struct {
	Verbose conga.OptionalFlag[string] `short:"V"`
	File    conga.OptionalArg[string]

	executed bool
}

func (c *implicitVersionShortValueShadowCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

type implicitVersionShortValueShadowRoot struct {
	Exec conga.Command[implicitVersionShortValueShadowCmd] `implicit:"true" name:"run"`
}

type implicitFormatRunCmd struct {
	Format conga.OptionalFlag[string]
	File   conga.OptionalArg[string]
}

func (c *implicitFormatRunCmd) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type implicitAdminPurgeCmd struct{}

func (c *implicitAdminPurgeCmd) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type implicitAdminCmd struct {
	Purge conga.Command[implicitAdminPurgeCmd] `name:"purge"`
}

type implicitSiblingBranchRoot struct {
	Exec  conga.Command[implicitFormatRunCmd] `implicit:"true" name:"run"`
	Admin conga.Command[implicitAdminCmd]     `name:"admin"`
}

type implicitExplicitRunCmd struct {
	Format conga.OptionalFlag[string]

	executed bool
	format   string
}

func (c *implicitExplicitRunCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true
	c.format = c.Format.Get()

	return nil
}

type implicitExplicitMidCmd struct {
	Run conga.Command[implicitExplicitRunCmd] `implicit:"true" name:"run"`
}

type implicitExplicitRootCLI struct {
	Mid conga.Command[implicitExplicitMidCmd] `name:"mid"`
}

type implicitClusterValueLeafCmd struct {
	Five conga.OptionalFlag[bool] `short:"5"`

	executed bool
}

func (c *implicitClusterValueLeafCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

type implicitClusterValueMidCmd struct {
	DryRun conga.OptionalFlag[bool]                   `short:"n"`
	Output conga.OptionalFlag[string]                 `short:"o"`
	Exec   conga.Command[implicitClusterValueLeafCmd] `implicit:"true" name:"run"`

	executed bool
	dryRun   bool
	output   string
}

func (c *implicitClusterValueMidCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true
	c.dryRun = c.DryRun.Get()
	c.output = c.Output.Get()

	return nil
}

type implicitClusterValueRootCLI struct {
	Mid conga.Command[implicitClusterValueMidCmd] `implicit:"true" name:"mid"`
}

type implicitDashLeafCmd struct {
	Rest conga.DashArgs

	executed bool
	path     string
	rest     []string
}

func (c *implicitDashLeafCmd) Run(_ context.Context, session *conga.Session) error {
	c.executed = true
	c.path = session.Path()
	c.rest = c.Rest.Get()

	return nil
}

type implicitDashMidCmd struct {
	MidFlag conga.OptionalFlag[bool]           `name:"mid-flag"`
	Exec    conga.Command[implicitDashLeafCmd] `implicit:"true" name:"run"`

	executed bool
}

func (c *implicitDashMidCmd) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

type implicitDashRootCLI struct {
	Rest conga.DashArgs
	Mid  conga.Command[implicitDashMidCmd] `implicit:"true" name:"mid"`

	executed bool
}

func (c *implicitDashRootCLI) Run(_ context.Context, _ *conga.Session) error {
	c.executed = true

	return nil
}

func TestImplicitCommand_OperandRoutesToImplicit(t *testing.T) {
	t.Parallel()

	cli := new(implicitRootCLI)
	app := conga.New(cli).Name("tool").Args([]string{"script.ts", "one", "two"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Exec.Get().executed)
	assert.Equal(t, "script.ts", cli.Exec.Get().File.Get())
	assert.Equal(t, []string{"one", "two"}, cli.Exec.Get().Args.Get())
	assert.Equal(t, "tool run", cli.Exec.Get().path)
	assert.False(t, cli.Install.Get().executed)
	assert.True(t, cli.Exec.IsSelected())
	assert.False(t, cli.Install.IsSelected())
}

func TestImplicitCommand_ExplicitSiblingWins(t *testing.T) {
	t.Parallel()

	cli := new(implicitRootCLI)
	app := conga.New(cli).Args([]string{"install"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Install.Get().executed)
	assert.False(t, cli.Exec.Get().executed)
	assert.True(t, cli.Install.IsSelected())
	assert.False(t, cli.Exec.IsSelected())
}

func TestImplicitCommand_SiblingTypoRoutesToImplicit(t *testing.T) {
	t.Parallel()

	cli := new(implicitRootCLI)
	app := conga.New(cli).Name("tool").Args([]string{"instal"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Exec.Get().executed)
	assert.Equal(t, "instal", cli.Exec.Get().File.Get())
	assert.False(t, cli.Install.Get().executed)
}

func TestImplicitCommand_ExplicitNameIsEquivalent(t *testing.T) {
	t.Parallel()

	cli := new(implicitRootCLI)
	app := conga.New(cli).Args([]string{"run", "script.ts"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Exec.Get().executed)
	assert.Equal(t, "script.ts", cli.Exec.Get().File.Get())
}

func TestImplicitCommand_ChildFlagBindsBeforeOperand(t *testing.T) {
	t.Parallel()

	cli := new(implicitRootCLI)
	app := conga.New(cli).Args([]string{"--dry-run", "script.ts"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Exec.Get().DryRun.Get())
	assert.Equal(t, "script.ts", cli.Exec.Get().File.Get())
}

func TestImplicitCommand_ChildFlagOnExplicitSiblingIsUnknown(t *testing.T) {
	t.Parallel()

	cli := new(implicitRootCLI)
	app := conga.New(cli).Args([]string{"--dry-run", "install"})

	err := app.Run()

	assert.Error(t, err)
	assert.Equal(t, `unknown flag "--dry-run"`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.False(t, cli.Install.Get().executed)
}

func TestImplicitCommand_RunnableParentWinsAtEndOfTokens(t *testing.T) {
	t.Parallel()

	cli := new(implicitRunnableRootCLI)
	app := conga.New(cli).Name("tool").Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.executed)
	assert.Equal(t, "tool", cli.path)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_TerminatorRoutesToImplicit(t *testing.T) {
	t.Parallel()

	cli := new(implicitRootCLI)
	app := conga.New(cli).Args([]string{"--", "script.ts", "-x"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Exec.Get().executed)
	assert.Equal(t, "script.ts", cli.Exec.Get().File.Get())
	assert.Equal(t, []string{"-x"}, cli.Exec.Get().Args.Get())
}

func TestImplicitCommand_HelpStaysAtParentAndMarksDefault(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	app := conga.New[implicitRootCLI]().Name("tool").Stdout(&stdoutBuffer).Args([]string{"--help"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenLifecycleImplicitRootHelp, stdoutBuffer.String())
}

func TestImplicitCommand_HelpAfterOperandShowsImplicitChild(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	app := conga.New[implicitRootCLI]().Name("tool").Stdout(&stdoutBuffer).Args([]string{"script.ts", "--help"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenLifecycleImplicitRunHelp, stdoutBuffer.String())
}

func TestImplicitCommand_TerminatorRoutesRunnableParentOperand(t *testing.T) {
	t.Parallel()

	cli := new(implicitRunnableRootCLI)
	app := conga.New(cli).Name("tool").Args([]string{"--", "script.ts"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Exec.Get().executed)
	assert.Equal(t, "script.ts", cli.Exec.Get().File.Get())
	assert.Equal(t, "tool run", cli.Exec.Get().path)
	assert.False(t, cli.executed)
}

func TestImplicitCommand_BuiltinBeforeTerminatorKeepsParentHelp(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	app := conga.New[implicitRunnableRootCLI]().Name("tool").Stdout(&stdoutBuffer).Args([]string{"--help", "--", "script.ts"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenLifecycleImplicitRootHelp, stdoutBuffer.String())
}

func TestImplicitCommand_ShortClusterBuiltinRequestsParentHelp(t *testing.T) {
	t.Parallel()

	t.Run("bool and counter runes reach help", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		app := conga.New[implicitShortClusterCLI]().
			Name("tool").
			HelpShortFlag('h').
			Stdout(&stdoutBuffer).
			Args([]string{"-vvh"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, goldenLifecycleImplicitShortClusterParentHelp, stdoutBuffer.String())
	})

	t.Run("value-taking rune consumes help rune", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		cli := new(implicitShortClusterCLI)
		app := conga.New(cli).
			Name("tool").
			HelpShortFlag('h').
			Stdout(&stdoutBuffer).
			Args([]string{"-oh"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "h", cli.Output.Get())
		assert.True(t, cli.Exec.Get().executed)
		assert.Equal(t, "", stdoutBuffer.String())
	})
}

func TestImplicitCommand_DeepChainFlagValueBeforeOperand(t *testing.T) {
	t.Parallel()

	cli := new(implicitDeepRootCLI)
	app := conga.New(cli).Name("tool").Args([]string{"--format", "json", "script.ts"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Mid.Get().Run.Get().executed)
	assert.Equal(t, "json", cli.Mid.Get().Run.Get().format)
	assert.Equal(t, "script.ts", cli.Mid.Get().Run.Get().file)
	assert.False(t, cli.Mid.Get().JSON.Get().executed)
}

func TestImplicitCommand_NegativeNumberOperandRoutesToImplicit(t *testing.T) {
	t.Parallel()

	cli := new(implicitNumericRootCLI)
	app := conga.New(cli).Name("tool").Args([]string{"-5"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Exec.Get().executed)
	assert.Equal(t, -5, cli.Exec.Get().value)
	assert.False(t, cli.executed)
}

func TestImplicitCommand_RegisteredNegativeShortBindsAsFlag(t *testing.T) {
	t.Parallel()

	cli := new(implicitNumericShortRootCLI)
	app := conga.New(cli).Name("tool").Args([]string{"-5"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.executed)
	assert.True(t, cli.Level.Get())
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_RegisteredLeadingNegativeShorthandBindsAsFlag(t *testing.T) {
	t.Parallel()

	cli := new(implicitNumericValueRootCLI)
	app := conga.New(cli).Name("tool").Args([]string{"-50"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.executed)
	assert.Equal(t, "0", cli.level)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_MultiDigitNegativeOperandRoutesToImplicit(t *testing.T) {
	t.Parallel()

	cli := new(implicitNumericRootCLI)
	app := conga.New(cli).Name("tool").Args([]string{"-50"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Exec.Get().executed)
	assert.Equal(t, -50, cli.Exec.Get().value)
	assert.False(t, cli.executed)
}

func TestImplicitCommand_ShortClusterValueBeforeExplicitSubcommand(t *testing.T) {
	t.Parallel()

	t.Run("root shorthand", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitRunnableFlagsRoot)
		app := conga.New(cli).Name("tool").Args([]string{"-vo", "install"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Exec.Get().executed)
		assert.Equal(t, "install", cli.Exec.Get().output)
		assert.Equal(t, 1, cli.Verbose.Get())
		assert.False(t, cli.Install.Get().executed)
		assert.False(t, cli.executed)
	})

	t.Run("implicit shorthand", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitRunnableFlagsRoot)
		app := conga.New(cli).Name("tool").Args([]string{"-no", "install"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Exec.Get().executed)
		assert.True(t, cli.Exec.Get().dryRun)
		assert.Equal(t, "install", cli.Exec.Get().output)
		assert.False(t, cli.Install.Get().executed)
	})
}

func TestImplicitCommand_ChildFlagSelectsRunnableImplicit(t *testing.T) {
	t.Parallel()

	t.Run("short flag", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitRunnableFlagsRoot)
		app := conga.New(cli).Name("tool").Args([]string{"-n"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Exec.Get().executed)
		assert.True(t, cli.Exec.Get().dryRun)
		assert.False(t, cli.executed)
		assert.True(t, cli.Exec.IsSelected())
	})

	t.Run("long flag", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitRunnableFlagsRoot)
		app := conga.New(cli).Name("tool").Args([]string{"--dry-run"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Exec.Get().executed)
		assert.True(t, cli.Exec.Get().dryRun)
		assert.False(t, cli.executed)
	})
}

func TestImplicitCommand_ChildFlagMissingRequiredArgument(t *testing.T) {
	t.Parallel()

	cli := new(implicitRunnableRootCLI)
	app := conga.New(cli).Name("tool").Args([]string{"-n"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "argument <file> is required", err.Error())

	usage := assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "tool run", usage.CommandPath())
	assert.False(t, cli.executed)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_ChildFlagWithValueSelectsImplicit(t *testing.T) {
	t.Parallel()

	cli := new(implicitRunnableFlagsRoot)
	app := conga.New(cli).Name("tool").Args([]string{"-o", "report.txt"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Exec.Get().executed)
	assert.Equal(t, "report.txt", cli.Exec.Get().output)
	assert.False(t, cli.executed)
}

func TestImplicitCommand_RootFlagKeepsRunnableParent(t *testing.T) {
	t.Parallel()

	cli := new(implicitRunnableFlagsRoot)
	app := conga.New(cli).Name("tool").Args([]string{"-v"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.executed)
	assert.Equal(t, 1, cli.Verbose.Get())
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_FlagBeforeExplicitNameSelectsImplicitChild(t *testing.T) {
	t.Parallel()

	t.Run("flag before the explicit name", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitExplicitRootCLI)
		app := conga.New(cli).Name("tool").Args([]string{"--format", "json", "mid"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Mid.Get().Run.Get().executed)
		assert.Equal(t, "json", cli.Mid.Get().Run.Get().format)
	})

	t.Run("flag after the explicit name", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitExplicitRootCLI)
		app := conga.New(cli).Name("tool").Args([]string{"mid", "--format", "json"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Mid.Get().Run.Get().executed)
		assert.Equal(t, "json", cli.Mid.Get().Run.Get().format)
	})
}

func TestImplicitCommand_ShortClusterChildFlagSelectsImplicit(t *testing.T) {
	t.Parallel()

	cli := new(implicitRunnableFlagsRoot)
	app := conga.New(cli).Name("tool").Args([]string{"-vn"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Exec.Get().executed)
	assert.True(t, cli.Exec.Get().dryRun)
	assert.Equal(t, 1, cli.Verbose.Get())
	assert.False(t, cli.executed)
}

func TestImplicitCommand_SiblingFlagDoesNotSelectImplicit(t *testing.T) {
	t.Parallel()

	cli := new(implicitRunnableFlagsRoot)
	app := conga.New(cli).Name("tool").Args([]string{"--frozen"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--frozen"`, err.Error())
	assert.False(t, cli.executed)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_SiblingValueFlagBeforeNameSelectsImplicitChild(t *testing.T) {
	t.Parallel()

	t.Run("separate value selects the implicit child", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitSiblingValueRootCLI)
		app := conga.New(cli).Name("tool").Args([]string{"--env", "prod", "deploy"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown flag "--env"`, err.Error())

		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "tool run", usage.CommandPath())
		assert.False(t, cli.Deploy.Get().executed)
		assert.False(t, cli.Exec.Get().executed)
	})

	t.Run("name before the flag routes to the sibling", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitSiblingValueRootCLI)
		app := conga.New(cli).Name("tool").Args([]string{"deploy", "--env", "prod"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Deploy.Get().executed)
		assert.Equal(t, "prod", cli.Deploy.Get().env)
		assert.False(t, cli.Exec.Get().executed)
	})

	t.Run("attached value routes to the sibling", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitSiblingValueRootCLI)
		app := conga.New(cli).Name("tool").Args([]string{"--env=prod", "deploy"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Deploy.Get().executed)
		assert.Equal(t, "prod", cli.Deploy.Get().env)
		assert.False(t, cli.Exec.Get().executed)
	})

	t.Run("bool flag before the name routes to the sibling", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitSiblingValueRootCLI)
		app := conga.New(cli).Name("tool").Args([]string{"--frozen", "deploy"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Deploy.Get().executed)
		assert.True(t, cli.Deploy.Get().frozen)
		assert.False(t, cli.Exec.Get().executed)
	})
}

func TestImplicitCommand_SiblingValueFlagBeforeNameForwardsRawArgs(t *testing.T) {
	t.Parallel()

	// The routing rule selects the implicit child at the separate value token;
	// a child with RawArgs then forwards the whole tail instead of failing.
	cli := new(implicitSiblingRawRootCLI)
	app := conga.New(cli).Name("tool").Args([]string{"--env", "prod", "deploy"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Exec.Get().executed)
	assert.Equal(t, []string{"--env", "prod", "deploy"}, cli.Exec.Get().raw)
	assert.False(t, cli.Deploy.Get().executed)
}

func TestImplicitCommand_ChildFlagBeforeHelpSelectsImplicit(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	app := conga.New[implicitRunnableFlagsRoot]().
		Name("tool").
		Stdout(&stdoutBuffer).
		Args([]string{"-n", "--help"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenLifecycleImplicitChildFlagHelp, stdoutBuffer.String())
}

func TestImplicitCommand_ChildFlagBeforeVersionStaysUnknown(t *testing.T) {
	t.Parallel()

	cli := new(implicitRunnableRootCLI)
	app := conga.New(cli).Name("tool").Version("1.0.0").Args([]string{"-n", "--version"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--version"`, err.Error())
	assert.False(t, cli.executed)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_MidFlagVersionReachesRunnableLeaf(t *testing.T) {
	t.Parallel()

	t.Run("long flag implicit route", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		cli := new(implicitVersionRootCLI)
		app := conga.New(cli).
			Name("tool").
			Version("1.0.0").
			Stdout(&stdoutBuffer).
			Args([]string{"--mid-flag", "--version"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "", stdoutBuffer.String())
		assert.True(t, cli.Mid.Get().Exec.Get().executed)
		assert.Equal(t, []string{"--version"}, cli.Mid.Get().Exec.Get().raw)
	})

	t.Run("long flag explicit route", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		cli := new(implicitVersionRootCLI)
		app := conga.New(cli).
			Name("tool").
			Version("1.0.0").
			Stdout(&stdoutBuffer).
			Args([]string{"mid", "--version"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "", stdoutBuffer.String())
		assert.True(t, cli.Mid.Get().Exec.Get().executed)
		assert.Equal(t, []string{"--version"}, cli.Mid.Get().Exec.Get().raw)
	})

	t.Run("short flag implicit route", func(t *testing.T) {
		t.Parallel()

		var stdoutBuffer bytes.Buffer

		cli := new(implicitVersionRootCLI)
		app := conga.New(cli).
			Name("tool").
			Version("1.0.0").
			VersionShortFlag('V').
			Stdout(&stdoutBuffer).
			Args([]string{"--mid-flag", "-V"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, "", stdoutBuffer.String())
		assert.True(t, cli.Mid.Get().Exec.Get().executed)
		assert.Equal(t, []string{"-V"}, cli.Mid.Get().Exec.Get().raw)
	})
}

func TestImplicitCommand_VersionBeforeChildFlagStaysUnknown(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitRunnableRootCLI)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		Stdout(&stdoutBuffer).
		Args([]string{"--version", "-n"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 0, app.ExitCode(err))
	assert.Equal(t, fmt.Sprintf("tool has version 1.0.0 built with %s\n", runtime.Version()), stdoutBuffer.String())
	assert.False(t, cli.executed)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_VersionBeforeOperandStaysInactive(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitRunnableRootCLI)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		Stdout(&stdoutBuffer).
		Args([]string{"--version", "script.ts"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 0, app.ExitCode(err))
	assert.Equal(t, fmt.Sprintf("tool has version 1.0.0 built with %s\n", runtime.Version()), stdoutBuffer.String())
	assert.False(t, cli.executed)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_ChildFlagVersionShortInClusterStaysUnknown(t *testing.T) {
	t.Parallel()

	cli := new(implicitRunnableRootCLI)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		VersionShortFlag('V').
		Args([]string{"-Vn"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown shorthand flag 'V' in "-Vn"`, err.Error())
	assert.False(t, cli.executed)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_ChildFlagVersionShortStaysUnknown(t *testing.T) {
	t.Parallel()

	cli := new(implicitRunnableRootCLI)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		VersionShortFlag('V').
		Args([]string{"-n", "-V"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "-V"`, err.Error())
	assert.False(t, cli.executed)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_ChildFlagVersionShortBindsImplicitChild(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitVersionShortShadowRoot)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		VersionShortFlag('V').
		Stdout(&stdoutBuffer).
		Args([]string{"-n", "-V"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "", stdoutBuffer.String())
	assert.True(t, cli.Exec.Get().executed)
	assert.True(t, cli.Exec.Get().Verbose.Get())
}

func TestImplicitCommand_RootVersionRendersVersion(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitRunnableRootCLI)
	app := conga.New(cli).Name("tool").Version("1.0.0").Stdout(&stdoutBuffer).Args([]string{"--version"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("tool has version 1.0.0 built with %s\n", runtime.Version()), stdoutBuffer.String())
	assert.False(t, cli.executed)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_ConfiguredVersionShortWinsOverImplicitChild(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitVersionShortShadowRoot)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		VersionShortFlag('V').
		Stdout(&stdoutBuffer).
		Args([]string{"-V"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("tool has version 1.0.0 built with %s\n", runtime.Version()), stdoutBuffer.String())
	assert.False(t, cli.Exec.Get().executed)
	assert.False(t, cli.Exec.Get().Verbose.Get())
}

func TestImplicitCommand_ImplicitChildVersionLongFlagDoesNotShadowRootBuiltin(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitVersionLongShadowRoot)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		Stdout(&stdoutBuffer).
		Args([]string{"--version"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("tool has version 1.0.0 built with %s\n", runtime.Version()), stdoutBuffer.String())
	assert.False(t, cli.Exec.Get().executed)
	assert.False(t, cli.Exec.Get().Version.Get())
}

func TestImplicitCommand_ExplicitNameBindsImplicitChildVersionShadow(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitVersionShortShadowRoot)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		VersionShortFlag('V').
		Stdout(&stdoutBuffer).
		Args([]string{"run", "-V"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "", stdoutBuffer.String())
	assert.True(t, cli.Exec.Get().executed)
	assert.True(t, cli.Exec.Get().Verbose.Get())
}

func TestImplicitCommand_DisabledVersionStaysUnknown(t *testing.T) {
	t.Parallel()

	cli := new(implicitRunnableRootCLI)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		DisableVersionFlag().
		Args([]string{"-n", "--version"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--version"`, err.Error())
	assert.False(t, cli.executed)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_OperandBeforeVersionStaysUnknown(t *testing.T) {
	t.Parallel()

	cli := new(implicitDeepRootCLI)
	app := conga.New(cli).Name("tool").Version("1.0.0").Args([]string{"script.ts", "--version"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)

	usage := assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "tool mid run", usage.CommandPath())
	assert.Equal(t, `unknown flag "--version"`, err.Error())
	assert.False(t, cli.Mid.Get().Run.Get().executed)
}

func TestImplicitCommand_OperandVersionForwardsToRawArgs(t *testing.T) {
	t.Parallel()

	t.Run("implicit operand", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitRunnableRootCLI)
		app := conga.New(cli).Name("tool").Version("1.0.0").Args([]string{"script.ts", "--version"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Exec.Get().executed)
		assert.Equal(t, "script.ts", cli.Exec.Get().File.Get())
		assert.Equal(t, []string{"--version"}, cli.Exec.Get().Args.Get())
		assert.False(t, cli.executed)
	})

	t.Run("explicit name", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitRunnableRootCLI)
		app := conga.New(cli).Name("tool").Version("1.0.0").Args([]string{"run", "script.ts", "--version"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Exec.Get().executed)
		assert.Equal(t, "script.ts", cli.Exec.Get().File.Get())
		assert.Equal(t, []string{"--version"}, cli.Exec.Get().Args.Get())
		assert.False(t, cli.executed)
	})
}

func TestImplicitCommand_ExplicitNameBeforeVersionStaysUnknown(t *testing.T) {
	t.Parallel()

	cli := new(implicitRunnableRootCLI)
	app := conga.New(cli).Name("tool").Version("1.0.0").Args([]string{"run", "--version"})

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--version"`, err.Error())
	assert.False(t, cli.executed)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_ChildFlagBeforeWhyRendersProvenance(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitRunnableFlagsRoot)
	app := conga.New(cli).Name("tool").EnableWhy().Stdout(&stdoutBuffer).Args([]string{"-n", "--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenLifecycleWhyImplicitChildFlag, stdoutBuffer.String())
	assert.False(t, cli.executed)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_HelpShortInClusterSelectsImplicit(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitRunnableFlagsRoot)
	app := conga.New(cli).Name("tool").HelpShortFlag('h').Stdout(&stdoutBuffer).Args([]string{"-hn"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenLifecycleImplicitHelpShortClusterHelp, stdoutBuffer.String())
	assert.False(t, cli.executed)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_HelpShortValueClusterKeepsParentHelp(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitRootValueFlagCLI)
	app := conga.New(cli).Name("tool").HelpShortFlag('h').Stdout(&stdoutBuffer).Args([]string{"-ho", "json"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenLifecycleImplicitHelpShortValueParentHelp, stdoutBuffer.String())
	assert.False(t, cli.executed)
}

func TestImplicitCommand_TerminatorOperandsFollowFlagSelectedChain(t *testing.T) {
	t.Parallel()

	cli := new(implicitDashRootCLI)
	app := conga.New(cli).Name("tool").Args([]string{"--mid-flag", "--", "x"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Mid.Get().Exec.Get().executed)
	assert.Equal(t, "tool mid run", cli.Mid.Get().Exec.Get().path)
	assert.Equal(t, []string{"x"}, cli.Mid.Get().Exec.Get().rest)
	assert.False(t, cli.Mid.Get().executed)
	assert.False(t, cli.executed)
}

func TestImplicitCommand_DeepChainFlagSelectsNeededDepth(t *testing.T) {
	t.Parallel()

	t.Run("mid flag stops at the runnable intermediate", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitDeepRunnableRootCLI)
		app := conga.New(cli).Name("tool").Args([]string{"--mid-flag"})

		err := app.Run()

		assert.NoError(t, err)
		assert.True(t, cli.Mid.Get().executed)
		assert.False(t, cli.Mid.Get().Exec.Get().executed)
	})

	t.Run("leaf flag descends to the implicit leaf", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitDeepRunnableRootCLI)
		app := conga.New(cli).Name("tool").Args([]string{"--format", "json"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "argument <file> is required", err.Error())

		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "tool mid run", usage.CommandPath())
		assert.False(t, cli.Mid.Get().executed)
	})

	t.Run("attached value descends to the implicit leaf", func(t *testing.T) {
		t.Parallel()

		cli := new(implicitDeepRunnableRootCLI)
		app := conga.New(cli).Name("tool").Args([]string{"--format=json"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "argument <file> is required", err.Error())

		usage := assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "tool mid run", usage.CommandPath())
		assert.False(t, cli.Mid.Get().executed)
	})
}

func TestImplicitCommand_ShortClusterValueSkipsFlagLikeValue(t *testing.T) {
	t.Parallel()

	cli := new(implicitClusterValueRootCLI)
	app := conga.New(cli).Name("tool").Args([]string{"-no", "-5"})

	err := app.Run()

	assert.NoError(t, err)
	assert.True(t, cli.Mid.Get().executed)
	assert.True(t, cli.Mid.Get().dryRun)
	assert.Equal(t, "-5", cli.Mid.Get().output)
	assert.False(t, cli.Mid.Get().Exec.Get().executed)
}

func TestImplicitCommand_RootHelpListsVersion(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	app := conga.New[implicitRunnableRootCLI]().Name("tool").Version("1.0.0").Stdout(&stdoutBuffer).Args([]string{"--help"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenLifecycleImplicitRootHelp, stdoutBuffer.String())
}

func TestImplicitCommand_ImplicitHelpOmitsRootVersion(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	app := conga.New[implicitRunnableRootCLI]().Name("tool").Version("1.0.0").Stdout(&stdoutBuffer).Args([]string{"-n", "--help"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, goldenLifecycleImplicitRunHelp, stdoutBuffer.String())
}

func TestImplicitCommand_VersionBeforeExplicitNameStaysUnknown(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitRunnableRootCLI)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		Stdout(&stdoutBuffer).
		Args([]string{"--version", "run"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, 0, app.ExitCode(err))
	assert.Equal(t, fmt.Sprintf("tool has version 1.0.0 built with %s\n", runtime.Version()), stdoutBuffer.String())
	assert.False(t, cli.executed)
	assert.False(t, cli.Exec.Get().executed)
}

func TestImplicitCommand_OperandAfterVersionValueShadowMatchesExplicitForm(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitVersionValueShadowRoot)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		Stdout(&stdoutBuffer).
		Args([]string{"--version", "script.ts"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "", stdoutBuffer.String())
	assert.True(t, cli.Exec.Get().executed)
	assert.Equal(t, "script.ts", cli.Exec.Get().Version.Get())
	assert.Equal(t, "", cli.Exec.Get().File.Get())
}

func TestImplicitCommand_ExplicitNameBindsVersionValueShadow(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitVersionValueShadowRoot)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		Stdout(&stdoutBuffer).
		Args([]string{"run", "--version", "script.ts"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "", stdoutBuffer.String())
	assert.True(t, cli.Exec.Get().executed)
	assert.Equal(t, "script.ts", cli.Exec.Get().Version.Get())
	assert.Equal(t, "", cli.Exec.Get().File.Get())
}

func TestImplicitCommand_BareVersionWinsOverImplicitVersionValueShadow(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitVersionValueShadowRoot)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		Stdout(&stdoutBuffer).
		Args([]string{"--version"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("tool has version 1.0.0 built with %s\n", runtime.Version()), stdoutBuffer.String())
	assert.False(t, cli.Exec.Get().executed)
	assert.Equal(t, "", cli.Exec.Get().Version.Get())
}

func TestImplicitCommand_OperandAfterVersionShortValueShadowMatchesExplicitForm(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitVersionShortValueShadowRoot)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		VersionShortFlag('V').
		Stdout(&stdoutBuffer).
		Args([]string{"-V", "script.ts"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "", stdoutBuffer.String())
	assert.True(t, cli.Exec.Get().executed)
	assert.Equal(t, "script.ts", cli.Exec.Get().Verbose.Get())
	assert.Equal(t, "", cli.Exec.Get().File.Get())
}

func TestImplicitCommand_BareVersionShortWinsOverImplicitValueShadow(t *testing.T) {
	t.Parallel()

	var stdoutBuffer bytes.Buffer

	cli := new(implicitVersionShortValueShadowRoot)
	app := conga.New(cli).
		Name("tool").
		Version("1.0.0").
		VersionShortFlag('V').
		Stdout(&stdoutBuffer).
		Args([]string{"-V"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("tool has version 1.0.0 built with %s\n", runtime.Version()), stdoutBuffer.String())
	assert.False(t, cli.Exec.Get().executed)
	assert.Equal(t, "", cli.Exec.Get().Verbose.Get())
}

func TestImplicitCommand_ExplicitSiblingRoutingIgnoresImplicitFlagArity(t *testing.T) {
	t.Parallel()

	app := conga.New[implicitSiblingBranchRoot]().
		Name("tool").
		Args([]string{"admin", "--format", "purge"})

	err := app.Run()

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--format"`, err.Error())

	usage := assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "tool admin purge", usage.CommandPath())
}

// TestImplicit_FalseHelpRoutesAsIfAbsent pins that a false --help is no
// built-in request during terminal routing: operands after -- enter the
// implicit child exactly as they do without the flag.
func TestImplicit_FalseHelpRoutesAsIfAbsent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "without help", args: []string{"--", "./script.ts"}},
		{name: "false help", args: []string{"--help=false", "--", "./script.ts"}},
		{name: "help switched off by a later value", args: []string{"--help", "--help=false", "--", "./script.ts"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			cli := new(implicitRunnableRootCLI)
			app := conga.New(cli).
				Name("tool").
				Args(test.args).
				Stdout(&buffer)

			err := app.Run()

			assert.NoError(t, err)
			assert.False(t, cli.executed)
			assert.True(t, cli.Exec.Get().executed)
			assert.Equal(t, "./script.ts", cli.Exec.Get().File.Get())
			assert.Equal(t, "", buffer.String())
		})
	}
}

type implicitHelpParentCLI struct {
	Exec    conga.Command[implicitRunCmd]     `implicit:"true"                name:"run" summary:"Execute a file"`
	Install conga.Command[implicitInstallCmd] `summary:"Install dependencies"`
	Help    conga.HelpCommand
}

func TestImplicitCommand_HelpUnknownSubcommandSuggests(t *testing.T) {
	t.Parallel()

	app := conga.New[implicitHelpParentCLI]().
		Name("tool").
		Args([]string{"help", "instal"})

	err := app.Run()

	usage := assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown command "instal"`, err.Error())
	assert.Equal(t, `did you mean "install"?`, usage.Hint())
	assert.Equal(t, 2, usage.ExitCode())
}

type implicitVersionHookRunCmd struct {
	DryRun conga.OptionalFlag[bool] `help:"Dry run" short:"n"`
	File   conga.RequiredArg[string]

	calls []string
}

func (c *implicitVersionHookRunCmd) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.record("Bootstrap")

	return nil
}

func (c *implicitVersionHookRunCmd) Validate(_ context.Context, _ *conga.Session) error {
	c.record("Validate")

	return nil
}

func (c *implicitVersionHookRunCmd) PreRun(_ context.Context, _ *conga.Session) error {
	c.record("PreRun")

	return nil
}

func (c *implicitVersionHookRunCmd) Run(_ context.Context, _ *conga.Session) error {
	c.record("Run")

	return nil
}

func (c *implicitVersionHookRunCmd) PostRun(_ context.Context, _ *conga.Session) error {
	c.record("PostRun")

	return nil
}

func (c *implicitVersionHookRunCmd) Finally(_ context.Context, _ *conga.Session, _ error) error {
	c.record("Finally")

	return nil
}

func (c *implicitVersionHookRunCmd) record(call string) {
	c.calls = append(c.calls, call)
}

type implicitVersionHookRootCLI struct {
	Exec conga.Command[implicitVersionHookRunCmd] `implicit:"true" name:"run"`
}

func TestImplicitCommand_VersionBeforeSelectionSkipsChildLifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "before explicit name", args: []string{"--version", "run"}},
		{name: "before implicit operand", args: []string{"--version", "script.ts"}},
		{name: "before implicit child-only flag", args: []string{"--version", "-n"}},
		{name: "before negative operand", args: []string{"--version", "-5"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var stdoutBuffer bytes.Buffer

			cli := new(implicitVersionHookRootCLI)
			app := conga.New(cli).
				Name("tool").
				Version("1.0.0").
				Stdout(&stdoutBuffer).
				Args(test.args)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, fmt.Sprintf("tool has version 1.0.0 built with %s\n", runtime.Version()), stdoutBuffer.String())
			assert.Zero(t, cli.Exec.Get().calls)
		})
	}
}
