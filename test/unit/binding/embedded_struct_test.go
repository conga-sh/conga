package binding_test

import (
	"bytes"
	"context"
	"errors"
	"runtime"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
)

var (
	// Help screens of commands whose flags come from embedded structs.
	//go:embed testdata/help/embedded_commands_deploy.golden
	goldenHelpEmbeddedCommandsDeploy string

	//go:embed testdata/help/embedded_values.golden
	goldenHelpEmbeddedValues string

	//go:embed testdata/help/two_containers.golden
	goldenHelpTwoContainers string

	//go:embed testdata/help/unexported_builtins.golden
	goldenHelpUnexportedBuiltins string
)

type EmbeddedValueFlags struct {
	Region  conga.RequiredFlag[string]   `env:"CONGA_TEST_EMBED_REGION"  short:"r"`
	Profile conga.OptionalFlag[string]   `default:"dev"                  env:"CONGA_TEST_EMBED_PROFILE"`
	Tags    conga.OptionalFlag[[]string] `env:"CONGA_TEST_EMBED_TAGS"`
	Verbose conga.Counter                `env:"CONGA_TEST_EMBED_VERBOSE" short:"v"`
}

type embeddedValuesCLI struct {
	noopRunner

	Config             conga.ConfigFile
	First              conga.OptionalFlag[string]
	EmbeddedValueFlags //nolint:embeddedstructfieldcheck // the help subtest pins declaration order
	Last               conga.OptionalFlag[bool]
}

func TestEmbeddedStruct_BindsFlags(t *testing.T) {
	t.Parallel()

	t.Run("from the command line", func(t *testing.T) {
		t.Parallel()

		cli := new(embeddedValuesCLI)
		app := conga.New(cli).
			Args([]string{
				"--region", "eu",
				"--profile", "prod",
				"--tags", "a,b",
				"-vv",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "eu", cli.Region.Get())
		assert.Equal(t, "prod", cli.Profile.Get())
		assert.Equal(t, []string{"a", "b"}, cli.Tags.Get())
		assert.Equal(t, 2, cli.Verbose.Get())
		assert.Equal(t, conga.SourceCLI, cli.Region.Source())
	})

	t.Run("from a config file", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, `{"region":"us","profile":"staging","tags":["c"],"verbose":3}`)

		cli := new(embeddedValuesCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "us", cli.Region.Get())
		assert.Equal(t, "staging", cli.Profile.Get())
		assert.Equal(t, []string{"c"}, cli.Tags.Get())
		assert.Equal(t, 3, cli.Verbose.Get())
		assert.Equal(t, conga.SourceConfig, cli.Region.Source())
	})

	t.Run("from the default", func(t *testing.T) {
		t.Parallel()

		cli := new(embeddedValuesCLI)
		app := conga.New(cli).
			Args([]string{"--region", "eu"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "dev", cli.Profile.Get())
		assert.Equal(t, conga.SourceDefault, cli.Profile.Source())
	})

	t.Run("rejects the missing required flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[embeddedValuesCLI]().
			Args([]string{})

		err := app.RunContext(t.Context())

		assertUsageError(t, err, "flag --region is required")
	})

	t.Run("lists the flags in declaration order", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[embeddedValuesCLI]().
			Name("app").
			Stdout(&buffer).
			Args([]string{"--help"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpEmbeddedValues, buffer.String())
	})
}

func TestEmbeddedStruct_BindsFlagsFromEnvironment(t *testing.T) {
	t.Setenv("CONGA_TEST_EMBED_REGION", "ap")
	t.Setenv("CONGA_TEST_EMBED_PROFILE", "stage")
	t.Setenv("CONGA_TEST_EMBED_VERBOSE", "4")
	t.Setenv("CONGA_TEST_EMBED_TAGS", "x,y")

	cli := new(embeddedValuesCLI)
	app := conga.New(cli).
		Args([]string{})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "ap", cli.Region.Get())
	assert.Equal(t, "stage", cli.Profile.Get())
	assert.Equal(t, []string{"x", "y"}, cli.Tags.Get())
	assert.Equal(t, 4, cli.Verbose.Get())
	assert.Equal(t, conga.SourceEnv, cli.Region.Source())
	assert.Equal(t, conga.SourceEnv, cli.Profile.Source())
	assert.Equal(t, conga.SourceEnv, cli.Verbose.Source())
}

type EmbeddedPositionals struct {
	Source conga.RequiredArg[string]
	Target conga.OptionalArg[string]
}

type EmbeddedDash struct {
	Extra conga.DashArgs
}

type EmbeddedRaw struct {
	Rest conga.RawArgs
}

type EmbeddedCommands struct {
	Deploy     conga.Command[embeddedLeaf]
	Help       conga.HelpCommand
	Version    conga.VersionCommand
	Completion conga.CompletionCommand
}

type EmbeddedConfigFile struct {
	Config conga.ConfigFile
}

type embeddedFeatureSet struct {
	Fast bool
}

type EmbeddedFeatures struct {
	Features conga.Features[embeddedFeatureSet] `flag:"feature-gates"`
}

type embeddedLeaf struct {
	noopRunner

	Name conga.OptionalFlag[string]
}

type embeddedPositionalsCLI struct {
	noopRunner
	EmbeddedPositionals
	EmbeddedDash
}

type embeddedRawCLI struct {
	noopRunner
	EmbeddedRaw
}

type embeddedCommandsCLI struct {
	EmbeddedCommands
}

type embeddedConfigCLI struct {
	noopRunner
	EmbeddedConfigFile

	Name conga.OptionalFlag[string]
}

type embeddedFeaturesCLI struct {
	noopRunner
	EmbeddedFeatures
}

func TestEmbeddedStruct_BindsOtherContainers(t *testing.T) {
	t.Parallel()

	t.Run("positionals and dash args", func(t *testing.T) {
		t.Parallel()

		cli := new(embeddedPositionalsCLI)
		app := conga.New(cli).
			Args([]string{
				"in",
				"out",
				"--",
				"-x",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "in", cli.Source.Get())
		assert.Equal(t, "out", cli.Target.Get())
		assert.Equal(t, []string{"-x"}, cli.Extra.Get())
	})

	t.Run("raw args", func(t *testing.T) {
		t.Parallel()

		cli := new(embeddedRawCLI)
		app := conga.New(cli).
			Args([]string{
				"ls",
				"-l",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"ls", "-l"}, cli.Rest.Get())
	})

	t.Run("subcommand", func(t *testing.T) {
		t.Parallel()

		cli := new(embeddedCommandsCLI)
		app := conga.New(cli).
			EnableCompletion().
			Args([]string{
				"deploy",
				"--name", "web",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Deploy.IsSelected())
		assert.Equal(t, "web", cli.Deploy.Get().Name.Get())
	})

	t.Run("version command", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[embeddedCommandsCLI]().
			Name("app").
			Version("1.2.3").
			EnableCompletion().
			Stdout(&buffer).
			Args([]string{"version"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		expected := "app:\n" +
			" Version:    1.2.3\n" +
			" Go version: " + runtime.Version() + "\n" +
			" OS/Arch:    " + runtime.GOOS + "/" + runtime.GOARCH + "\n"
		assert.Equal(t, expected, buffer.String())
	})

	t.Run("help command", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[embeddedCommandsCLI]().
			Name("app").
			EnableCompletion().
			Stdout(&buffer).
			Args([]string{"help", "deploy"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpEmbeddedCommandsDeploy, buffer.String())
	})

	t.Run("completion command", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[embeddedCommandsCLI]().
			Name("app").
			EnableCompletion().
			Stdout(&buffer).
			Args([]string{"completion", "bash"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Contains(t, buffer.String(), "__complete")
		assert.NotContains(t, buffer.String(), "Usage:")
	})

	t.Run("config file", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFile(t, `{"name":"from-file"}`)

		cli := new(embeddedConfigCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			Args([]string{"--config-file", path})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, path, cli.Config.Path())
		assert.Equal(t, "from-file", cli.Name.Get())
	})

	t.Run("features", func(t *testing.T) {
		t.Parallel()

		cli := new(embeddedFeaturesCLI)
		app := conga.New(cli).
			EnableFeatures().
			Args([]string{"--feature-gates", "fast=true"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.Features.Get().Fast)
	})
}

type unexportedEmbed struct {
	Region conga.OptionalFlag[string]
}

type TwoLevelsOuter struct {
	TwoLevelsInner
}

type TwoLevelsInner struct {
	Region conga.OptionalFlag[string]
}

type GenericEmbed[T any] struct {
	Value conga.OptionalFlag[T]
}

type SharedByTwoCommands struct {
	Region conga.OptionalFlag[string]
}

type Extra struct {
	conga.HelpCommand

	Region conga.RequiredFlag[string]
}

type unexportedBuiltins struct {
	conga.HelpCommand
}

type Zone struct {
	conga.OptionalFlag[string]
}

type Common struct {
	Zone
}

type Shared struct{ Extra }

type Cluster struct {
	conga.OptionalFlag[string]
}

// Placement embeds two wrappers, so Go promotes no container marker.
type Placement struct {
	Zone
	Cluster
}

type placementCLI struct {
	noopRunner
	Placement
}

type PlainBesideFlag struct {
	Port int `default:"8080" env:"PORT"`

	Region conga.OptionalFlag[string]
}

type unexportedEmbedCLI struct {
	noopRunner
	unexportedEmbed
}

type twoLevelsCLI struct {
	noopRunner
	TwoLevelsOuter
}

type genericEmbedCLI struct {
	noopRunner
	GenericEmbed[int]
}

type siblingLeaf struct {
	noopRunner
	SharedByTwoCommands
}

type siblingsCLI struct {
	Deploy conga.Command[siblingLeaf]
	Status conga.Command[siblingLeaf]
}

type extraCLI struct {
	noopRunner
	Extra
}

type builtinsCLI struct {
	noopRunner
	unexportedBuiltins
}

type zoneCLI struct {
	noopRunner
	Zone
}

type commonCLI struct {
	noopRunner
	Common
}

type sharedCLI struct {
	noopRunner
	Shared
}

type plainBesideFlagCLI struct {
	noopRunner
	PlainBesideFlag
}

func TestEmbeddedStruct_Shapes(t *testing.T) {
	t.Parallel()

	t.Run("unexported type", func(t *testing.T) {
		t.Parallel()

		cli := new(unexportedEmbedCLI)
		app := conga.New(cli).Args([]string{"--region", "eu"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "eu", cli.Region.Get())
	})

	t.Run("two levels deep", func(t *testing.T) {
		t.Parallel()

		cli := new(twoLevelsCLI)
		app := conga.New(cli).Args([]string{"--region", "eu"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "eu", cli.Region.Get())
	})

	t.Run("generic type", func(t *testing.T) {
		t.Parallel()

		cli := new(genericEmbedCLI)
		app := conga.New(cli).Args([]string{"--value", "7"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 7, cli.Value.Get())
	})

	t.Run("one struct shared by sibling commands", func(t *testing.T) {
		t.Parallel()

		cli := new(siblingsCLI)
		app := conga.New(cli).
			Args([]string{
				"status",
				"--region", "eu",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "eu", cli.Status.Get().Region.Get())
		assert.False(t, cli.Deploy.Get().Region.IsSet())
	})

	t.Run("two containers in an embed both bind", func(t *testing.T) {
		t.Parallel()

		cli := new(extraCLI)
		app := conga.New(cli).Args([]string{"--region", "eu"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "eu", cli.Region.Get())
	})

	t.Run("two containers in an embed are both listed", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[extraCLI]().Name("app").Stdout(&buffer).Args([]string{"help"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpTwoContainers, buffer.String())
	})

	t.Run("two embedded wrappers each keep their type name", func(t *testing.T) {
		t.Parallel()

		cli := new(placementCLI)
		app := conga.New(cli).
			Args([]string{
				"--zone", "a",
				"--cluster", "b",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "a", cli.Zone.Get())
		assert.Equal(t, "b", cli.Cluster.Get())
	})

	t.Run("unexported embed of a built-in command", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[builtinsCLI]().Name("app").Stdout(&buffer).Args([]string{"help"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, goldenHelpUnexportedBuiltins, buffer.String())
	})

	t.Run("exported embed of one container keeps its type name", func(t *testing.T) {
		t.Parallel()

		cli := new(zoneCLI)
		app := conga.New(cli).Args([]string{"--zone", "a"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "a", cli.Get())
	})

	t.Run("embed of an embed of one container keeps the outer name", func(t *testing.T) {
		t.Parallel()

		cli := new(commonCLI)
		app := conga.New(cli).Args([]string{"--common", "a"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "a", cli.Get())
	})

	t.Run("embed of an embed with two containers enforces the required flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[sharedCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertUsageError(t, err, "flag --region is required")
	})

	t.Run("env tag on a plain field beside a flag is ignored", func(t *testing.T) {
		t.Parallel()

		cli := new(plainBesideFlagCLI)
		app := conga.New(cli).Args([]string{"--region", "eu"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "eu", cli.Region.Get())
		assert.Zero(t, cli.Port)
	})
}

type ValidatingFlags struct {
	Region conga.OptionalFlag[string]
}

var errBadRegion = errors.New("bad region")

func (v *ValidatingFlags) Validate(_ context.Context, _ *conga.Session) error {
	if v.Region.Get() == "bad" {
		return errBadRegion
	}

	return nil
}

type validatingCLI struct {
	noopRunner
	ValidatingFlags
}

func TestEmbeddedStruct_HooksReadFlags(t *testing.T) {
	t.Parallel()

	t.Run("accepts a good value", func(t *testing.T) {
		t.Parallel()

		cli := new(validatingCLI)
		app := conga.New(cli).Args([]string{"--region", "eu"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "eu", cli.Region.Get())
	})

	t.Run("rejects a bad value", func(t *testing.T) {
		t.Parallel()

		app := conga.New[validatingCLI]().Args([]string{"--region", "bad"})

		err := app.RunContext(t.Context())

		assert.EqualError(t, err, "bad region")
		assert.IsError(t, err, errBadRegion)
	})
}

type EmbeddedGroupMember struct {
	JSON conga.OptionalFlag[bool] `xor:"format"`
}

type groupedCLI struct {
	noopRunner
	EmbeddedGroupMember

	YAML conga.OptionalFlag[bool] `xor:"format"`
}

func TestEmbeddedStruct_Groups(t *testing.T) {
	t.Parallel()

	t.Run("accepts the embedded member alone", func(t *testing.T) {
		t.Parallel()

		cli := new(groupedCLI)
		app := conga.New(cli).Args([]string{"--json"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, cli.JSON.Get())
	})

	t.Run("rejects both members", func(t *testing.T) {
		t.Parallel()

		app := conga.New[groupedCLI]().
			Args([]string{
				"--json",
				"--yaml",
			})

		err := app.RunContext(t.Context())

		assertUsageError(t, err, "flags --json and --yaml are mutually exclusive")
	})
}

type ConflictFlags struct {
	Region conga.OptionalFlag[string]
}

type ConflictTwice struct {
	Region conga.OptionalFlag[string]
	Other  conga.OptionalFlag[string] `name:"region"`
}

type ConflictBase struct {
	Region conga.OptionalFlag[string]
}

type ConflictLeft struct{ ConflictBase }

type ConflictRight struct{ ConflictBase }

type redeclaredCLI struct {
	noopRunner
	ConflictFlags

	Region conga.OptionalFlag[string]
}

type ConflictLeaf struct {
	noopRunner
	ConflictFlags
}

type ancestorConflictCLI struct {
	ConflictFlags

	Deploy conga.Command[ConflictLeaf]
}

type twiceCLI struct {
	noopRunner
	ConflictTwice
}

type diamondCLI struct {
	noopRunner
	ConflictLeft
	ConflictRight
}

type branchConflictCLI struct {
	EmbeddedPositionals

	Deploy conga.Command[ConflictLeaf]
}

func TestEmbeddedStruct_Conflicts(t *testing.T) {
	t.Parallel()

	t.Run("field redeclared beside the embed", func(t *testing.T) {
		t.Parallel()

		app := conga.New[redeclaredCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct redeclaredCLI field Region: duplicate flag --region",
			"already declared by field ConflictFlags.Region",
			"",
		)
	})

	t.Run("root and subcommand embed one struct", func(t *testing.T) {
		t.Parallel()

		app := conga.New[ancestorConflictCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct ConflictLeaf field ConflictFlags.Region: duplicate flag --region",
			"already declared by struct ancestorConflictCLI field ConflictFlags.Region on an ancestor command",
			"",
		)
	})

	t.Run("two fields inside one embed", func(t *testing.T) {
		t.Parallel()

		app := conga.New[twiceCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct twiceCLI field ConflictTwice.Other: duplicate flag --region",
			"already declared by field ConflictTwice.Region",
			"",
		)
	})

	t.Run("one struct embedded through two embeds", func(t *testing.T) {
		t.Parallel()

		app := conga.New[diamondCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct diamondCLI field ConflictRight.ConflictBase.Region: duplicate flag --region",
			"already declared by field ConflictLeft.ConflictBase.Region",
			"",
		)
	})

	t.Run("positionals in an embed beside a subcommand", func(t *testing.T) {
		t.Parallel()

		app := conga.New[branchConflictCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct branchConflictCLI field Deploy: positional argument EmbeddedPositionals.Source cannot be combined with subcommand Deploy",
			"",
			"move EmbeddedPositionals.Source into a leaf subcommand or pass the value through a flag",
		)
	})
}
