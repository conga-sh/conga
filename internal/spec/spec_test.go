package spec_test

import (
	"context"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/container"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/spec"
)

type mockFlag[T any] struct {
	//nolint:unused // read reflectively by spec.extractGenericType
	value T
}

func (m *mockFlag[T]) testClassification() container.Classification {
	return container.Classification{Kind: container.KindFlag}
}

type mockReqFlag[T any] struct {
	//nolint:unused // read reflectively by spec.extractGenericType
	value T
}

func (m *mockReqFlag[T]) testClassification() container.Classification {
	return container.Classification{Kind: container.KindFlag, Required: true}
}

type mockConfigFile struct{}

func (m *mockConfigFile) testClassification() container.Classification {
	return container.Classification{Kind: container.KindConfigFile}
}

type mockMultiConfigFile struct{}

func (m *mockMultiConfigFile) testClassification() container.Classification {
	return container.Classification{Kind: container.KindConfigFile}
}

type mockCounter struct {
	//nolint:unused // read reflectively by spec.extractGenericType
	value int
}

func (m *mockCounter) testClassification() container.Classification {
	return container.Classification{Kind: container.KindCounter}
}

type mockArg[T any] struct {
	//nolint:unused // read reflectively by spec.extractGenericType
	value    T
	required bool
}

func (m *mockArg[T]) testClassification() container.Classification {
	return container.Classification{Kind: container.KindArg, Required: m.required}
}

type mockReqArg[T any] struct {
	//nolint:unused // read reflectively by spec.extractGenericType
	value T
}

func (m *mockReqArg[T]) testClassification() container.Classification {
	return container.Classification{Kind: container.KindArg, Required: true}
}

type mockCmd[T any] struct {
	inner T
}

func (m *mockCmd[T]) testClassification() container.Classification {
	return container.Classification{Kind: container.KindCommand, Target: &m.inner}
}

type mockFeatures[T any] struct {
	inner T
}

func (m *mockFeatures[T]) testClassification() container.Classification {
	return container.Classification{Kind: container.KindFeatures, Target: &m.inner}
}

// classifiedMock is implemented by the test container doubles to surface the
// engine classification their real counterparts declare.
type classifiedMock interface {
	testClassification() container.Classification
}

// classifyTestContainer is the test-side container classifier wiring the mock
// containers into the schema builder.
func classifyTestContainer(fieldAddress any) container.Classification {
	classified, ok := fieldAddress.(classifiedMock)
	if !ok {
		return container.Classification{}
	}

	return classified.testClassification()
}

// buildSchema builds a schema with the test container classifier and
// type-based predictor inference attached, matching the completion-enabled
// production path the spec tests exercise. Tests that assert the bare default
// (no inference without a hook) call spec.Build directly.
func buildSchema(target any, name string, opts spec.Options) (*spec.Command, error) {
	opts.ClassifyContainer = classifyTestContainer
	opts.InferPredictor = spec.InferPredictorFromType

	if opts.ProcessFeatures == nil {
		opts.ProcessFeatures = spec.ProcessFeaturesField
		opts.ValidateFeatureReferences = spec.ValidateFeatureReferences
		opts.ParseFeatureTag = spec.ParseFeatureTag
	}

	return spec.Build(target, name, opts)
}

type SchemaTestCLI struct {
	ServerPort mockFlag[int]       `default:"8080"    help:"Port"      short:"p"`
	DebugMode  mockFlag[bool]      `help:"Debug mode" short:"d"`
	Format     mockFlag[string]    `default:"json"    enum:"json,yaml"`
	SecretKey  mockReqFlag[string] `name:"key"`

	Config mockArg[string]   `name:"[config]"`
	Files  mockArg[[]string] `name:"<files...>"`
}

type LeafCommand struct {
	Value mockArg[string]
}

func (l *LeafCommand) Run(ctx context.Context) error {
	return nil
}

type WhitespaceSubcommand struct{}

func (w *WhitespaceSubcommand) Description() string {
	return "\n  detailed description  \n"
}

func (w *WhitespaceSubcommand) Examples() string {
	return "\n  myapp deploy\n"
}

func (w *WhitespaceSubcommand) Run(ctx context.Context) error {
	return nil
}

type whitespaceOnlyDescCmd struct{}

func (w *whitespaceOnlyDescCmd) Description() string {
	return "   \n\t  \n"
}

func (w *whitespaceOnlyDescCmd) Run(ctx context.Context) error {
	return nil
}

func TestBuildSchema(t *testing.T) {
	t.Parallel()

	t.Run("valid schema", func(t *testing.T) {
		t.Parallel()

		var cli SchemaTestCLI

		cmdSpec, err := buildSchema(&cli, "myapp", spec.Options{EnvPrefix: "TESTAPP_"})

		assert.NoError(t, err)
		assert.Equal(t, "myapp", cmdSpec.Name)
		assert.Equal(t, "TESTAPP_", cmdSpec.EnvPrefix)
		assertx.Len(t, cmdSpec.Flags, 4)
		assertx.Len(t, cmdSpec.Args, 2)
		assert.False(t, cmdSpec.Args[0].IsSlice)
		assert.True(t, cmdSpec.Args[1].IsSlice)
		assert.Zero(t, cmdSpec.Subcommands)
	})

	t.Run("invalid non-struct target fails", func(t *testing.T) {
		t.Parallel()

		_, err := buildSchema("not-a-struct", "app", spec.Options{})

		assert.Error(t, err)
		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, "target must be a pointer to a struct, got string", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("duplicate flag names reject", func(t *testing.T) {
		t.Parallel()

		type DuplicateFlagCLI struct {
			Port1 mockFlag[int] `name:"port"`
			Port2 mockFlag[int] `name:"port"`
		}

		var cli DuplicateFlagCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, "struct DuplicateFlagCLI field Port2: duplicate flag --port", err.Error())
		assert.Equal(t, "already declared by field Port1", errlines.Note(err))
	})

	t.Run("duplicate short flag reject", func(t *testing.T) {
		t.Parallel()

		type DuplicateShortFlagCLI struct {
			Port1 mockFlag[int] `short:"p"`
			Port2 mockFlag[int] `short:"p"`
		}

		var cli DuplicateShortFlagCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, "struct DuplicateShortFlagCLI field Port2: duplicate short flag -p", err.Error())
		assert.Equal(t, "already declared by field Port1", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("duplicate subcommand names reject", func(t *testing.T) {
		t.Parallel()

		type DuplicateSubCLI struct {
			Subcommand1 mockCmd[LeafCommand] `name:"run"`
			Subcommand2 mockCmd[LeafCommand] `name:"run"`
		}

		var cli DuplicateSubCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct DuplicateSubCLI field Subcommand2: duplicate subcommand "run"`, err.Error())
		assert.Equal(t, `already declared by field Subcommand1`, errlines.Note(err))
	})

	t.Run("child command flags collision with parent flags", func(t *testing.T) {
		t.Parallel()

		type ChildCLI struct {
			Port mockFlag[int]
		}

		type ParentCLI struct {
			Port  mockFlag[int]
			Child mockCmd[ChildCLI]
		}

		var cli ParentCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, "struct ChildCLI field Port: duplicate flag --port", err.Error())
		assert.Equal(t, "already declared by struct ParentCLI field Port on an ancestor command", errlines.Note(err))
	})

	t.Run("built-in commands recognized", func(t *testing.T) {
		t.Parallel()

		var cli BuiltinTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
		assertx.Len(t, cmdSpec.Subcommands, 3)

		helpCmd := cmdSpec.FindSubcommand("help")
		assert.True(t, helpCmd.IsHelpCmd)
		assertx.Len(t, helpCmd.Args, 1)
		assert.True(t, cmdSpec.FindSubcommand("version").IsVersionCmd)
		assert.True(t, cmdSpec.FindSubcommand("completion").IsCompletionCmd)
	})

	t.Run("declared completion command without completion enabled rejected", func(t *testing.T) {
		t.Parallel()

		var cli BuiltinTestCLI

		_, err := buildSchema(&cli, "app", spec.Options{DisableCompletion: true})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, "struct BuiltinTestCLI field Completion: completion command declared without completion enabled", err.Error())
		assert.Equal(t, "call app.EnableCompletion()", errlines.Hint(err))
	})

	t.Run("range on int with invalid bound rejected at build time", func(t *testing.T) {
		t.Parallel()

		type InvalidRangeBoundCLI struct {
			Port mockFlag[int] `range:"abc..10"`
		}

		var cli InvalidRangeBoundCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct InvalidRangeBoundCLI field Port: range min bound "abc" is not a valid int`, err.Error())
	})

	t.Run("range on int with min greater than max rejected at build time", func(t *testing.T) {
		t.Parallel()

		type InvertedRangeCLI struct {
			Port mockFlag[int] `range:"10..1"`
		}

		var cli InvertedRangeCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct InvertedRangeCLI field Port: min bound "10" cannot be greater than max bound "1"`, err.Error())
	})

	t.Run("range on duration with invalid bound rejected at build time", func(t *testing.T) {
		t.Parallel()

		type InvalidDurationRangeCLI struct {
			Timeout mockFlag[time.Duration] `range:"1s..invalid"`
		}

		var cli InvalidDurationRangeCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct InvalidDurationRangeCLI field Timeout: invalid duration max bound "invalid"`, err.Error())
	})

	t.Run("range on string flag rejected at build time", func(t *testing.T) {
		t.Parallel()

		type StringRangeCLI struct {
			Name mockFlag[string] `range:"1..10"`
		}

		var cli StringRangeCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct StringRangeCLI field Name: range tag is not supported on type string`, err.Error())
	})

	t.Run("len with invalid bound rejected at build time", func(t *testing.T) {
		t.Parallel()

		type InvalidLenCLI struct {
			Name mockFlag[string] `len:"abc..10"`
		}

		var cli InvalidLenCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct InvalidLenCLI field Name: invalid len min bound "abc"`, err.Error())
		assert.Equal(t, `must be a non-negative integer`, errlines.Note(err))
	})

	t.Run("items with negative bound rejected at build time", func(t *testing.T) {
		t.Parallel()

		type InvalidItemsCLI struct {
			Items mockFlag[[]string] `items:"-1..5"`
		}

		var cli InvalidItemsCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct InvalidItemsCLI field Items: invalid items min bound "-1"`, err.Error())
		assert.Equal(t, `must be a non-negative integer`, errlines.Note(err))
	})
}

func TestUintRangeValidation(t *testing.T) {
	t.Parallel()

	t.Run("valid uint range accepted at build time", func(t *testing.T) {
		t.Parallel()

		type ValidUintRangeCLI struct {
			Port mockFlag[uint] `range:"1..65535"`
		}

		var cli ValidUintRangeCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
	})

	t.Run("valid range on slice of uint8 accepted at build time", func(t *testing.T) {
		t.Parallel()

		type octet uint8

		type ValidUintSliceRangeCLI struct {
			Octets mockFlag[[]octet] `range:"0..255"`
		}

		var cli ValidUintSliceRangeCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
	})

	t.Run("inverted uint range rejected with exact message", func(t *testing.T) {
		t.Parallel()

		type InvertedUintRangeCLI struct {
			Port mockFlag[uint] `range:"100..1"`
		}

		var cli InvertedUintRangeCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct InvertedUintRangeCLI field Port: min bound "100" cannot be greater than max bound "1"`, err.Error())
	})

	t.Run("non-numeric uint min bound rejected with exact message", func(t *testing.T) {
		t.Parallel()

		type InvalidUintBoundCLI struct {
			Port mockFlag[uint] `range:"abc..10"`
		}

		var cli InvalidUintBoundCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct InvalidUintBoundCLI field Port: range min bound "abc" is not a valid uint`, err.Error())
	})

	t.Run("negative uint bound rejected with exact message", func(t *testing.T) {
		t.Parallel()

		type NegativeUintBoundCLI struct {
			Port mockFlag[uint] `range:"-5..10"`
		}

		var cli NegativeUintBoundCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct NegativeUintBoundCLI field Port: range min bound "-5" is not a valid uint`, err.Error())
	})

	t.Run("uint64 overflow bound rejected with exact message", func(t *testing.T) {
		t.Parallel()

		type OverflowUintBoundCLI struct {
			Port mockFlag[uint64] `range:"1..99999999999999999999999"`
		}

		var cli OverflowUintBoundCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct OverflowUintBoundCLI field Port: range max bound "99999999999999999999999" is out of range for uint64`, err.Error())
	})
}

type mockHelpCmd struct{}

func (m *mockHelpCmd) testClassification() container.Classification {
	return container.Classification{Kind: container.KindHelpCommand, Target: m}
}

type mockVersionCmd struct{}

func (m *mockVersionCmd) testClassification() container.Classification {
	return container.Classification{Kind: container.KindVersionCommand, Target: m}
}

type mockCompletionCmd struct{}

func (m *mockCompletionCmd) testClassification() container.Classification {
	return container.Classification{Kind: container.KindCompletionCommand, Target: m}
}

type BuiltinTestCLI struct {
	Help       mockHelpCmd       `summary:"Help screen"`
	Version    mockVersionCmd    `summary:"Show version"`
	Completion mockCompletionCmd `summary:"Shell completion"`
}

func TestFindSubcommandAndFlag(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "root",
		Flags: []*spec.Flag{
			{Name: "port", Short: 'p', Aliases: []string{"pt"}},
			{Name: "host"},
		},
		Subcommands: []*spec.Command{
			{Name: "deploy", Aliases: []string{"dp"}},
			{Name: "build"},
		},
	}

	t.Run("find subcommand by name and alias", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "deploy", cmd.FindSubcommand("deploy").Name)
		assert.Equal(t, "deploy", cmd.FindSubcommand("dp").Name)
		assert.Equal(t, "build", cmd.FindSubcommand("build").Name)
		assertx.Nil(t, cmd.FindSubcommand("nonexistent"))
	})

	t.Run("find flag by name, alias, and short", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "port", cmd.FindFlag("port").Name)
		assert.Equal(t, "port", cmd.FindFlag("pt").Name)
		assert.Equal(t, 'p', cmd.FindShortFlag('p').Short)
		assertx.Nil(t, cmd.FindFlag("missing"))
		assertx.Nil(t, cmd.FindShortFlag('x'))
	})
}

func TestFindFlagInChain(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "root",
		Flags: []*spec.Flag{
			{Name: "global", Short: 'g'},
			{Name: "shadowed", Help: "root"},
		},
	}
	subcommand := &spec.Command{
		Name: "sub",
		Flags: []*spec.Flag{
			{Name: "local", Short: 'l'},
			{Name: "shadowed", Help: "sub"},
		},
	}
	chain := []*spec.Command{root, subcommand}

	t.Run("finds leaf flag first on collision", func(t *testing.T) {
		t.Parallel()

		flag := spec.FindFlagInChain(chain, "shadowed")
		assert.Equal(t, "sub", flag.Help)
	})

	t.Run("finds parent flag", func(t *testing.T) {
		t.Parallel()

		flag := spec.FindFlagInChain(chain, "global")
		assert.Equal(t, "global", flag.Name)
		assert.Equal(t, "global", spec.FindShortFlagInChain(chain, 'g').Name)
	})

	t.Run("user short wins over the built-in rune", func(t *testing.T) {
		t.Parallel()

		conflicting := []*spec.Command{
			{Name: "root", HelpShort: 'h', Flags: []*spec.Flag{{Name: "host", Short: 'h'}}},
		}

		assert.Equal(t, "host", spec.FindShortFlagInChain(conflicting, 'h').Name)
	})

	t.Run("declared help name suppresses the synthesized short", func(t *testing.T) {
		t.Parallel()

		shadowedChain := []*spec.Command{{
			Name:      "root",
			HelpShort: 'h',
			Flags:     []*spec.Flag{{Name: "help"}},
		}}

		assertx.Nil(t, spec.FindShortFlagInChain(shadowedChain, 'h'))
	})

	t.Run("declared help alias suppresses the synthesized short", func(t *testing.T) {
		t.Parallel()

		shadowedChain := []*spec.Command{{
			Name:      "root",
			HelpShort: 'h',
			Flags:     []*spec.Flag{{Name: "assist", Aliases: []string{"help"}}},
		}}

		assertx.Nil(t, spec.FindShortFlagInChain(shadowedChain, 'h'))
	})

	t.Run("declared leaf help suppresses the synthesized short", func(t *testing.T) {
		t.Parallel()

		shadowedChain := []*spec.Command{
			{Name: "root", HelpShort: 'h'},
			{Name: "sub", Flags: []*spec.Flag{{Name: "help"}}},
		}

		assertx.Nil(t, spec.FindShortFlagInChain(shadowedChain, 'h'))
	})

	t.Run("declared version name suppresses the synthesized short", func(t *testing.T) {
		t.Parallel()

		shadowedChain := []*spec.Command{{
			Name:         "root",
			VersionShort: 'V',
			Flags:        []*spec.Flag{{Name: "version"}},
		}}

		assertx.Nil(t, spec.FindShortFlagInChain(shadowedChain, 'V'))
	})

	t.Run("declared version alias suppresses the synthesized short", func(t *testing.T) {
		t.Parallel()

		shadowedChain := []*spec.Command{{
			Name:         "root",
			VersionShort: 'V',
			Flags:        []*spec.Flag{{Name: "release", Aliases: []string{"version"}}},
		}}

		assertx.Nil(t, spec.FindShortFlagInChain(shadowedChain, 'V'))
	})

	t.Run("NoCLI help flag does not suppress the synthesized short", func(t *testing.T) {
		t.Parallel()

		hiddenChain := []*spec.Command{{
			Name:      "root",
			HelpShort: 'h',
			Flags:     []*spec.Flag{{Name: "help", NoCLI: true}},
		}}

		assert.Equal(t, spec.BuiltinHelpFlag, spec.FindShortFlagInChain(hiddenChain, 'h'))
	})

	t.Run("synthesizes the help short from the root", func(t *testing.T) {
		t.Parallel()

		helpShortChain := []*spec.Command{{Name: "root", HelpShort: 'h'}}

		assert.Equal(t, spec.BuiltinHelpFlag, spec.FindShortFlagInChain(helpShortChain, 'h'))
	})

	t.Run("leaf-disabled help is not synthesized by short", func(t *testing.T) {
		t.Parallel()

		disabledLeaf := []*spec.Command{{Name: "root", HelpShort: 'h'}, {Name: "sub", DisableHelp: true}}

		assertx.Nil(t, spec.FindShortFlagInChain(disabledLeaf, 'h'))
	})

	t.Run("synthesizes the version short on the root chain", func(t *testing.T) {
		t.Parallel()

		versionShortChain := []*spec.Command{{Name: "root", VersionShort: 'V'}}

		assert.Equal(t, spec.BuiltinVersionFlag, spec.FindShortFlagInChain(versionShortChain, 'V'))
	})

	t.Run("does not synthesize the version short on subcommands", func(t *testing.T) {
		t.Parallel()

		subcommandChain := []*spec.Command{{Name: "root", VersionShort: 'V'}, {Name: "sub"}}

		assertx.Nil(t, spec.FindShortFlagInChain(subcommandChain, 'V'))
	})

	t.Run("zero rune does not synthesize an unassigned built-in rune", func(t *testing.T) {
		t.Parallel()

		unassignedChain := []*spec.Command{{Name: "root"}}

		assertx.Nil(t, spec.FindShortFlagInChain(unassignedChain, 0))
	})

	t.Run("empty chain stays unresolved", func(t *testing.T) {
		t.Parallel()

		assertx.Nil(t, spec.FindShortFlagInChain(nil, 'g'))
	})

	t.Run("synthesizes help flag when not declared", func(t *testing.T) {
		t.Parallel()

		helpFlag := spec.FindFlagInChain(chain, "help")
		assert.Equal(t, "help", helpFlag.Name)
		assert.Equal(t, spec.DefaultHelpFlagHelp, helpFlag.Help)
	})

	t.Run("synthesizes why flag from the leaf visibility", func(t *testing.T) {
		t.Parallel()

		visibleChain := []*spec.Command{{Name: "root"}, {Name: "sub"}}

		flag := spec.FindFlagInChain(visibleChain, "why")

		assert.Equal(t, spec.BuiltinWhyFlag, flag)
	})

	t.Run("leaf-disabled why is not synthesized even when root is visible", func(t *testing.T) {
		t.Parallel()

		disabledLeaf := []*spec.Command{{Name: "root"}, {Name: "completion", DisableWhy: true}}

		flag := spec.FindFlagInChain(disabledLeaf, "why")

		assertx.Nil(t, flag)
	})
}

func TestNewCompletionCommand(t *testing.T) {
	t.Parallel()

	cmd := spec.NewCompletionCommand("completion", spec.DefaultCompletionCommandHelp, nil, []string{"comp"}, false, []string{"bash", "zsh"})

	assert.Equal(t, "completion", cmd.Name)
	assert.Equal(t, []string{"comp"}, cmd.Aliases)
	assert.Equal(t, spec.DefaultCompletionCommandHelp, cmd.Summary)
	assert.True(t, cmd.IsCompletionCmd)
	assertx.Len(t, cmd.Args, 1)
	assert.Equal(t, "<shell>", cmd.Args[0].Name)
	assert.False(t, cmd.Args[0].Required)
	assert.Equal(t, []string{"bash", "zsh"}, cmd.Args[0].Enum)
}

type BuiltinAliasCLI struct {
	Help       mockHelpCmd       `aliases:"h"`
	Version    mockVersionCmd    `aliases:"v"`
	Completion mockCompletionCmd `aliases:"comp"`
}

type builtinAliasCollisionCLI struct {
	Help mockHelpCmd       `aliases:"h"`
	Sub  mockCmd[struct{}] `name:"h"`
}

type builtinAliasCollisionReversedCLI struct {
	Sub  mockCmd[struct{}] `name:"h"`
	Help mockHelpCmd       `aliases:"h"`
}

type BuiltinSectionCLI struct {
	Help       mockHelpCmd       `section:"Meta"`
	Version    mockVersionCmd    `section:"Meta"`
	Completion mockCompletionCmd `section:"Meta"`
}

func TestBuiltinSubcommandAliases(t *testing.T) {
	t.Parallel()

	var cli BuiltinAliasCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assert.Equal(t, []string{"h"}, cmd.FindSubcommand("h").Aliases)
	assert.Equal(t, []string{"v"}, cmd.FindSubcommand("v").Aliases)
	assert.Equal(t, []string{"comp"}, cmd.FindSubcommand("comp").Aliases)
	assert.Equal(t, "help", cmd.FindSubcommand("h").Name)
	assert.Equal(t, "version", cmd.FindSubcommand("v").Name)
	assert.Equal(t, "completion", cmd.FindSubcommand("comp").Name)
}

func TestBuiltinSubcommandAliasCollision(t *testing.T) {
	t.Parallel()

	t.Run("subcommand name collides with earlier builtin alias", func(t *testing.T) {
		t.Parallel()

		var cli builtinAliasCollisionCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct builtinAliasCollisionCLI field Sub: duplicate subcommand "h"`, err.Error())
		assert.Equal(t, `already declared by field Help`, errlines.Note(err))
	})

	t.Run("builtin alias collides with earlier subcommand name", func(t *testing.T) {
		t.Parallel()

		var cli builtinAliasCollisionReversedCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct builtinAliasCollisionReversedCLI field Help: duplicate subcommand alias "h"`, err.Error())
		assert.Equal(t, `already declared by field Sub`, errlines.Note(err))
	})
}

func TestBuiltinSubcommandSection(t *testing.T) {
	t.Parallel()

	t.Run("section tag propagates to every builtin", func(t *testing.T) {
		t.Parallel()

		var cli BuiltinSectionCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
		assert.Equal(t, "Meta", cmd.FindSubcommand("help").Section)
		assert.Equal(t, "Meta", cmd.FindSubcommand("version").Section)
		assert.Equal(t, "Meta", cmd.FindSubcommand("completion").Section)
	})

	t.Run("absent section tag stays empty", func(t *testing.T) {
		t.Parallel()

		var cli BuiltinTestCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
		assert.Equal(t, "", cmd.FindSubcommand("help").Section)
		assert.Equal(t, "", cmd.FindSubcommand("version").Section)
		assert.Equal(t, "", cmd.FindSubcommand("completion").Section)
	})
}

func TestBuiltinSubcommandsInheritVisibility(t *testing.T) {
	t.Parallel()

	t.Run("disabled why hides the flag on every synthesized command", func(t *testing.T) {
		t.Parallel()

		var cli BuiltinTestCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{DisableWhy: true})

		assert.NoError(t, err)
		assert.False(t, cmd.FindSubcommand("help").WhyFlagVisible())
		assert.False(t, cmd.FindSubcommand("version").WhyFlagVisible())
		assert.False(t, cmd.FindSubcommand("completion").WhyFlagVisible())
	})

	t.Run("enabled why without json returns nil formats on root and synthesized commands", func(t *testing.T) {
		t.Parallel()

		var cli BuiltinTestCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
		assert.Zero(t, cmd.WhyFormats())
		assert.True(t, cmd.FindSubcommand("help").WhyFlagVisible())
		assert.Zero(t, cmd.FindSubcommand("help").WhyFormats())
		assert.True(t, cmd.FindSubcommand("version").WhyFlagVisible())
		assert.Zero(t, cmd.FindSubcommand("version").WhyFormats())
		assert.True(t, cmd.FindSubcommand("completion").WhyFlagVisible())
		assert.Zero(t, cmd.FindSubcommand("completion").WhyFormats())
	})

	t.Run("enabled why advertises the flag and JSON formats", func(t *testing.T) {
		t.Parallel()

		var cli BuiltinTestCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{WhyJSONEnabled: true})

		assert.NoError(t, err)
		assert.Equal(t, []string{spec.WhyFormatText, spec.WhyFormatJSON}, cmd.WhyFormats())
		assert.True(t, cmd.FindSubcommand("help").WhyFlagVisible())
		assert.Equal(t, []string{spec.WhyFormatText, spec.WhyFormatJSON}, cmd.FindSubcommand("help").WhyFormats())
		assert.True(t, cmd.FindSubcommand("version").WhyFlagVisible())
		assert.Equal(t, []string{spec.WhyFormatText, spec.WhyFormatJSON}, cmd.FindSubcommand("version").WhyFormats())
		assert.True(t, cmd.FindSubcommand("completion").WhyFlagVisible())
		assert.Equal(t, []string{spec.WhyFormatText, spec.WhyFormatJSON}, cmd.FindSubcommand("completion").WhyFormats())
	})

	t.Run("disabled help propagates to synthesized commands", func(t *testing.T) {
		t.Parallel()

		var cli BuiltinTestCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{DisableHelp: true})

		assert.NoError(t, err)
		assert.True(t, cmd.FindSubcommand("help").DisableHelp)
		assert.True(t, cmd.FindSubcommand("version").DisableHelp)
		assert.True(t, cmd.FindSubcommand("completion").DisableHelp)
	})

	t.Run("disabled version propagates to synthesized commands", func(t *testing.T) {
		t.Parallel()

		var cli BuiltinTestCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{DisableVersion: true})

		assert.NoError(t, err)
		assert.True(t, cmd.FindSubcommand("help").DisableVersion)
		assert.True(t, cmd.FindSubcommand("version").DisableVersion)
		assert.True(t, cmd.FindSubcommand("completion").DisableVersion)
	})
}

func TestBuiltinSubcommandsReportRunnable(t *testing.T) {
	t.Parallel()

	var cli BuiltinTestCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{IsRunner: func(any) bool { return true }})

	assert.NoError(t, err)
	assert.True(t, cmd.IsRunnable)
	assert.True(t, cmd.FindSubcommand("help").IsRunnable)
	assert.True(t, cmd.FindSubcommand("version").IsRunnable)
	assert.True(t, cmd.FindSubcommand("completion").IsRunnable)
}

// TestCommand_InheritBuiltinVisibilityFrom pins that every app-wide toggle,
// including DisableCompletion (which no buildSchema fixture can carry alongside
// a synthesized completion command), is copied from a source command.
func TestCommand_InheritBuiltinVisibilityFrom(t *testing.T) {
	t.Parallel()

	src := &spec.Command{
		DisableHelp:       true,
		DisableVersion:    true,
		DisableWhy:        true,
		WhyJSONEnabled:    true,
		DisableCompletion: true,
	}
	dst := new(spec.Command)

	dst.InheritBuiltinVisibilityFrom(src)

	assert.True(t, dst.DisableHelp)
	assert.True(t, dst.DisableVersion)
	assert.True(t, dst.DisableWhy)
	assert.True(t, dst.WhyJSONEnabled)
	assert.True(t, dst.DisableCompletion)
}

func TestSubcommand_SummaryTag(t *testing.T) {
	t.Parallel()

	t.Run("optional when omitted", func(t *testing.T) {
		t.Parallel()

		type SubCmd struct{}

		type RootCLI struct {
			Deploy mockCmd[SubCmd]
		}

		var cli RootCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
		assertx.Len(t, cmd.Subcommands, 1)
		assert.Equal(t, "", cmd.Subcommands[0].Summary)
	})

	t.Run("valid single-line summary is populated", func(t *testing.T) {
		t.Parallel()

		type SubCmd struct{}

		type RootCLI struct {
			Deploy mockCmd[SubCmd] `summary:"Deploy the service"`
		}

		var cli RootCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
		assertx.Len(t, cmd.Subcommands, 1)
		assert.Equal(t, "Deploy the service", cmd.Subcommands[0].Summary)
	})

	t.Run("empty summary is rejected", func(t *testing.T) {
		t.Parallel()

		type SubCmd struct{}

		type RootCLI struct {
			Deploy mockCmd[SubCmd] `summary:""`
		}

		var cli RootCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct RootCLI field Deploy: tag "summary" cannot be empty`, err.Error())
	})

	t.Run("whitespace-only summary is rejected", func(t *testing.T) {
		t.Parallel()

		type SubCmd struct{}

		type RootCLI struct {
			Deploy mockCmd[SubCmd] `summary:"   "`
		}

		var cli RootCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct RootCLI field Deploy: tag "summary" cannot be empty`, err.Error())
	})

	t.Run("newline in summary is rejected", func(t *testing.T) {
		t.Parallel()

		type SubCmd struct{}

		type RootCLI struct {
			Deploy mockCmd[SubCmd] `summary:"line1\nline2"`
		}

		var cli RootCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct RootCLI field Deploy: tag "summary" must be a single line without newlines`, err.Error())
	})

	t.Run("help tag on subcommand is rejected", func(t *testing.T) {
		t.Parallel()

		type SubCmd struct{}

		type RootCLI struct {
			Deploy mockCmd[SubCmd] `help:"Deploy service"`
		}

		var cli RootCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct RootCLI field Deploy: tag "help" is not supported on Command[T]`, err.Error())
		assert.Equal(t, `use "summary" for the 1-line synopsis`, errlines.Hint(err))
	})

	t.Run("builtin command defaults to standard summary", func(t *testing.T) {
		t.Parallel()

		type RootCLI struct {
			Help mockHelpCmd
		}

		var cli RootCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
		assertx.Len(t, cmd.Subcommands, 1)
		assert.Equal(t, spec.DefaultHelpCommandHelp, cmd.Subcommands[0].Summary)
	})

	t.Run("builtin command custom summary overrides default", func(t *testing.T) {
		t.Parallel()

		type RootCLI struct {
			Help mockHelpCmd `summary:"Custom help synopsis"`
		}

		var cli RootCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
		assertx.Len(t, cmd.Subcommands, 1)
		assert.Equal(t, "Custom help synopsis", cmd.Subcommands[0].Summary)
	})

	t.Run("builtin command empty summary is rejected", func(t *testing.T) {
		t.Parallel()

		type RootCLI struct {
			Help mockHelpCmd `summary:"  "`
		}

		var cli RootCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct RootCLI field Help: tag "summary" cannot be empty`, err.Error())
	})

	t.Run("builtin command newline summary is rejected", func(t *testing.T) {
		t.Parallel()

		type RootCLI struct {
			Help mockHelpCmd `summary:"line1\nline2"`
		}

		var cli RootCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct RootCLI field Help: tag "summary" must be a single line without newlines`, err.Error())
	})

	t.Run("builtin command help tag is rejected", func(t *testing.T) {
		t.Parallel()

		type RootCLI struct {
			Help mockHelpCmd `help:"Help text"`
		}

		var cli RootCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct RootCLI field Help: tag "help" is not supported on built-in command fields`, err.Error())
		assert.Equal(t, `use "summary" for the 1-line synopsis`, errlines.Hint(err))
	})
}

func TestEnvPrefix_SubcommandAndBuiltin(t *testing.T) {
	t.Parallel()

	t.Run("subcommand envprefix configures child without mutating root", func(t *testing.T) {
		t.Parallel()

		type SubCmd struct {
			Port mockFlag[int]
		}

		type RootCLI struct {
			Deploy mockCmd[SubCmd] `envprefix:"DEPLOY_"`
		}

		var cli RootCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{EnvPrefix: "ROOT_"})

		assert.NoError(t, err)
		assert.Equal(t, "ROOT_", cmd.EnvPrefix)
		assertx.Len(t, cmd.Subcommands, 1)
		assert.Equal(t, "DEPLOY_", cmd.Subcommands[0].EnvPrefix)
	})

	t.Run("builtin command envprefix is rejected with clarified error", func(t *testing.T) {
		t.Parallel()

		type RootCLI struct {
			Help mockHelpCmd `envprefix:"APP_"`
		}

		var cli RootCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct RootCLI field Help: tag "envprefix" is invalid on help command`, err.Error())
		assert.Equal(t, `tag "envprefix" is only valid on subcommands and Features containers`, errlines.Note(err))
	})

	t.Run("builtin command deprecated tag is rejected with clarified error", func(t *testing.T) {
		t.Parallel()

		type RootCLI struct {
			Help mockHelpCmd `deprecated:"legacy"`
		}

		var cli RootCLI

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct RootCLI field Help: tag "deprecated" is invalid on help command`, err.Error())
		assert.Equal(t, `tag "deprecated" is only valid on flags, subcommands, and config file flags`, errlines.Note(err))
	})
}

func TestEnvPrefix_FlagDerivation(t *testing.T) {
	t.Parallel()

	type CLI struct {
		Config mockConfigFile
		Port   mockFlag[int] `env:"PORT"`
		Host   mockFlag[string]
		Secret mockFlag[string] `env:"-"`
	}

	var cli CLI

	cmd, err := buildSchema(&cli, "app", spec.Options{
		EnvPrefix: "APP",
	})

	assert.NoError(t, err)
	assert.Equal(t, "APP_", cmd.EnvPrefix)

	assert.Equal(t, []string{"APP_CONFIG"}, cmd.ConfigFileFlag.EnvVars)

	portFlag := cmd.Flags[1]
	assert.Equal(t, "port", portFlag.Name)
	assert.Equal(t, []string{"PORT"}, portFlag.EnvVars)

	hostFlag := cmd.Flags[2]
	assert.Equal(t, "host", hostFlag.Name)
	assert.Equal(t, []string{"APP_HOST"}, hostFlag.EnvVars)

	secretFlag := cmd.Flags[3]
	assert.Equal(t, "secret", secretFlag.Name)
	assert.Zero(t, secretFlag.EnvVars)
}

func TestConfigFile_EnvExcluded(t *testing.T) {
	t.Parallel()

	type SingleCLI struct {
		Config mockConfigFile `env:"-"`
	}

	type MultiCLI struct {
		Config mockMultiConfigFile `env:"-" multi:"true"`
	}

	type DefaultCLI struct {
		Config mockConfigFile
	}

	var single SingleCLI

	singleCmd, err := buildSchema(&single, "app", spec.Options{EnvPrefix: "APP"})

	assert.NoError(t, err)
	assert.Zero(t, singleCmd.ConfigFileFlag.EnvVars)

	var multi MultiCLI

	multiCmd, err := buildSchema(&multi, "app", spec.Options{EnvPrefix: "APP"})

	assert.NoError(t, err)
	assert.True(t, multiCmd.ConfigFileFlag.IsSlice)
	assert.Zero(t, multiCmd.ConfigFileFlag.EnvVars)

	var derived DefaultCLI

	derivedCmd, err := buildSchema(&derived, "app", spec.Options{EnvPrefix: "APP"})

	assert.NoError(t, err)
	assert.Equal(t, []string{"APP_CONFIG"}, derivedCmd.ConfigFileFlag.EnvVars)
}

func TestSubcommand_MetadataWhitespaceTrimmed(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Subcommand mockCmd[WhitespaceSubcommand] `summary:"Sub command"`
	}

	var cli RootCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assertx.Len(t, cmd.Subcommands, 1)
	assert.Equal(t, "detailed description", cmd.Subcommands[0].Description)
	assert.Equal(t, "myapp deploy", cmd.Subcommands[0].Examples)
}

func TestSubcommand_WhitespaceOnlyDescriptionIgnored(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Subcommand mockCmd[whitespaceOnlyDescCmd] `summary:"Fallback summary"`
	}

	var cli RootCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assertx.Len(t, cmd.Subcommands, 1)
	assert.Equal(t, "", cmd.Subcommands[0].Description)
	assert.Equal(t, "Fallback summary", cmd.Subcommands[0].Summary)
}

func TestFlag_DeprecatedRequiredRejected(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Key mockReqFlag[string] `deprecated:"use --token instead"`
	}

	var cli RootCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct RootCLI field Key: tag "deprecated" cannot be used on required flags`, err.Error())
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFlag_HelpVariablesExpanded(t *testing.T) {
	t.Parallel()

	t.Run("range variable expanded", func(t *testing.T) {
		t.Parallel()

		type RootCLI struct {
			Port mockFlag[int] `help:"Port ({{range}})" range:"1..10"`
		}

		var cli RootCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
		assert.Equal(t, "Port (1..10)", cmd.Flags[0].Help)
		assert.True(t, cmd.Flags[0].HelpVars.Range)
		assert.False(t, cmd.Flags[0].HelpVars.Enum)
	})

	t.Run("enum variable expanded", func(t *testing.T) {
		t.Parallel()

		type RootCLI struct {
			Env mockFlag[string] `enum:"dev,prod" help:"Env ({{enum}})"`
		}

		var cli RootCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
		assert.Equal(t, "Env (dev, prod)", cmd.Flags[0].Help)
		assert.True(t, cmd.Flags[0].HelpVars.Enum)
		assert.False(t, cmd.Flags[0].HelpVars.Range)
	})
}

func TestFlag_HelpUndeclaredVariableRejected(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Port mockFlag[int] `help:"Port ({{range}})"`
	}

	var cli RootCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct RootCLI field Port: tag "help" references {{range}}, but the field provides no value for that variable`, err.Error())
}

func TestArg_HelpEnvVariableRejected(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Target mockArg[string] `help:"Target ({{env}})"`
	}

	var cli RootCLI

	_, err := buildSchema(&cli, "app", spec.Options{EnvPrefix: "APP_"})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct RootCLI field Target: tag "help" references {{env}}, but the field provides no value for that variable`, err.Error())
}

func TestFlag_HelpEnvVariableDerivedFromPrefix(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Port mockFlag[int] `help:"Port from {{env}}"`
	}

	var cli RootCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{EnvPrefix: "APP_"})

	assert.NoError(t, err)
	assert.Equal(t, "Port from APP_PORT", cmd.Flags[0].Help)
	assert.True(t, cmd.Flags[0].HelpVars.Env)
}

func TestFlag_HelpUnknownVariableRejected(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Port mockFlag[int] `help:"Port ({{rnage}})" range:"1..10"`
	}

	var cli RootCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct RootCLI field Port: tag "help" references unknown variable {{rnage}}`, err.Error())
	assert.Equal(t, `supported variables are {{range}}, {{len}}, {{items}}, {{enum}}, {{default}}, {{env}}`, errlines.Note(err))
}

func TestArg_HelpUnknownVariableRejected(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Channel mockArg[string] `enum:"slack,email" help:"Channel ({{enums}})"`
	}

	var cli RootCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct RootCLI field Channel: tag "help" references unknown variable {{enums}}`, err.Error())
	assert.Equal(t, `supported variables are {{range}}, {{len}}, {{items}}, {{enum}}, {{default}}, {{env}}`, errlines.Note(err))
}

func TestConfigFile_HelpEnvVariableExpanded(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Config mockConfigFile `env:"APP_CONFIG" help:"Load ({{env}})"`
	}

	var cli RootCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{ConfigFilePatterns: []string{"*.yaml"}})

	assert.NoError(t, err)
	assert.Equal(t, "Load (APP_CONFIG)", cmd.ConfigFileFlag.Help)
	assert.True(t, cmd.ConfigFileFlag.HelpVars.Env)
}

func TestConfigFile_HelpEnvVariableRejected(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Config mockConfigFile `help:"Load ({{env}})"`
	}

	var cli RootCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct RootCLI field Config: tag "help" references {{env}}, but the field provides no value for that variable`, err.Error())
}

func TestConfigFile_HelpUnknownVariableRejected(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Config mockConfigFile `help:"Config ({{rnage}})"`
	}

	var cli RootCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct RootCLI field Config: tag "help" references unknown variable {{rnage}}`, err.Error())
	assert.Equal(t, `supported variables are {{range}}, {{len}}, {{items}}, {{enum}}, {{default}}, {{env}}`, errlines.Note(err))
}

func TestConfigFile_ConfigTagRejected(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Config mockConfigFile `config:"server"`
	}

	var cli RootCLI

	_, err := spec.Build(&cli, "app", spec.Options{ClassifyContainer: classifyTestContainer})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct RootCLI field Config: tag "config" on config file flag must be "-", got "server"`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFlag_EmptyConstraintTagRejected(t *testing.T) {
	t.Parallel()

	assertRejected := func(t *testing.T, err error, expected string) {
		t.Helper()

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, expected, err.Error())
	}

	t.Run("empty range", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Port mockFlag[int] `range:""`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, `struct CLI field Port: tag "range" cannot be empty`)
	})

	t.Run("empty len", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Port mockFlag[string] `len:""`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, `struct CLI field Port: tag "len" cannot be empty`)
	})

	t.Run("empty items", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Port mockFlag[[]string] `items:""`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, `struct CLI field Port: tag "items" cannot be empty`)
	})

	t.Run("empty enum", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Port mockFlag[string] `enum:""`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, `struct CLI field Port: tag "enum" cannot be empty`)
	})

	t.Run("comma-only enum", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Port mockFlag[string] `enum:","`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, `struct CLI field Port: tag "enum" cannot be empty`)
	})
}

func TestRootCommand_NamePreservedWithoutKebab(t *testing.T) {
	t.Parallel()

	type RootCLI struct{}

	var cli RootCLI

	cmd, err := buildSchema(&cli, "my_custom_tool", spec.Options{})

	assert.NoError(t, err)
	assert.Equal(t, "my_custom_tool", cmd.Name)
}

type summaryMethodCmd struct{}

func (summaryMethodCmd) Summary() string { return "unused" }

type deprecatedMethodCmd struct{}

func (deprecatedMethodCmd) Deprecated() string { return "unused" }

type helpFooterMethodCmd struct{}

func (helpFooterMethodCmd) HelpFooter() string { return "unused" }

type rootSummaryCLI struct{}

func (rootSummaryCLI) Summary() string { return "unused" }

type rootDescriptionCLI struct{}

func (rootDescriptionCLI) Description() string { return "unused" }

type rootHelpFooterCLI struct{}

func (rootHelpFooterCLI) HelpFooter() string { return "unused" }

type rootDeprecatedCLI struct{}

func (rootDeprecatedCLI) Deprecated() string { return "unused" }

type rootExamplesCLI struct{}

func (rootExamplesCLI) Examples() string { return "unused" }

func TestSubcommand_MethodRejection_Summary(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Subcommand mockCmd[summaryMethodCmd] `summary:"Sub command"`
	}

	var cli RootCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `subcommand struct summaryMethodCmd must not implement Summary()`, err.Error())
	assert.Equal(t, `declare the 1-line synopsis via the summary:"..." struct tag`, errlines.Hint(err))
}

func TestSubcommand_MethodRejection_Deprecated(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Subcommand mockCmd[deprecatedMethodCmd] `summary:"Sub command"`
	}

	var cli RootCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `subcommand struct deprecatedMethodCmd must not implement Deprecated()`, err.Error())
	assert.Equal(t, `declare the deprecation notice via the deprecated:"..." struct tag`, errlines.Hint(err))
}

func TestSubcommand_MethodRejection_HelpFooter(t *testing.T) {
	t.Parallel()

	type RootCLI struct {
		Subcommand mockCmd[helpFooterMethodCmd] `summary:"Sub command"`
	}

	var cli RootCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `subcommand struct helpFooterMethodCmd must not implement HelpFooter()`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `configure the footer via app.HelpFooter()`, errlines.Hint(err))
}

func TestRootCommand_MethodRejection_Summary(t *testing.T) {
	t.Parallel()

	var cli rootSummaryCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `root command struct rootSummaryCLI must not implement Summary()`, err.Error())
	assert.Equal(t, `configure application description via app.Description()`, errlines.Hint(err))
}

func TestRootCommand_MethodRejection_Description(t *testing.T) {
	t.Parallel()

	var cli rootDescriptionCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `root command struct rootDescriptionCLI must not implement Description()`, err.Error())
	assert.Equal(t, `configure application description via app.Description()`, errlines.Hint(err))
}

func TestRootCommand_MethodRejection_HelpFooter(t *testing.T) {
	t.Parallel()

	var cli rootHelpFooterCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `root command struct rootHelpFooterCLI must not implement HelpFooter()`, err.Error())
	assert.Equal(t, `configure global help footer via app.HelpFooter()`, errlines.Hint(err))
}

func TestRootCommand_MethodRejection_Deprecated(t *testing.T) {
	t.Parallel()

	var cli rootDeprecatedCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `root command struct rootDeprecatedCLI must not implement Deprecated()`, err.Error())
	assert.Equal(t, `use app.Deprecated()`, errlines.Hint(err))
}

func TestRootCommand_MethodRejection_Examples(t *testing.T) {
	t.Parallel()

	var cli rootExamplesCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `root command struct rootExamplesCLI must not implement Examples()`, err.Error())
	assert.Equal(t, `configure root examples via app.Examples()`, errlines.Hint(err))
}

type featureSet struct {
	GentleForce  bool
	Experimental bool
	V2           bool
}

type featureFlagCLI struct {
	Features mockFeatures[featureSet]

	ForceAll mockFlag[bool]         `feature:"gentle-force" help:"Forces all tasks"`
	Sub      mockCmd[featureSubCLI] `feature:"experimental" name:"lab"`
}

type featureSubCLI struct {
	Beta mockFlag[string] `feature:"v2"`
}

type featureRequiredCLI struct {
	Features mockFeatures[featureSet]

	Req mockReqFlag[string] `feature:"preview"`
}

type undeclaredFeatureCLI struct {
	Force mockFlag[bool] `feature:"missing"`
}

type featureValueCLI struct {
	Features mockFeatures[featureValueSet]

	Mode mockFlag[string] `feature:"parallel=3"`
}

type featureValueSet struct {
	Parallel int `enum:"1,2"`
}

type featureUnsignedSet struct {
	Workers uint `enum:"1,2" help:"Workers"`
}

type featureUnsignedCLI struct {
	Features mockFeatures[featureUnsignedSet]

	Force mockFlag[bool] `feature:"workers"`
}

type featureUnsignedNegativeEnumSet struct {
	Level uint `enum:"-1" help:"Level"`
}

type featureSignedNegativeEnumFirstSet struct {
	Level int `enum:"-1,1" help:"Level"`
}

type featureSignedNegativeEnumLaterSet struct {
	Level int `enum:"1,-2" help:"Level"`
}

type featureSignedNegativeEnumPrefixedSet struct {
	Level int `enum:"1,-0x2" help:"Level"`
}

type featureWidthSet struct {
	Level int8 `enum:"300" help:"Level"`
}

type featureNoEnumSet struct {
	Level int `help:"Level"`
}

type featureZeroEnumSet struct {
	Level int `enum:"0,1" help:"Level"`
}

type featureUnsignedNegativeDefaultSet struct {
	Level uint `default:"-1" enum:"1,2" help:"Level"`
}

type featureSignedNegativeDefaultSet struct {
	Level int `default:"-1" enum:"1" help:"Level"`
}

type featureWidthDefaultSet struct {
	Level int8 `default:"300" enum:"1,2" help:"Level"`
}

type featureSignedInvalidDefaultSet struct {
	Level int `default:"abc" enum:"1,2" help:"Level"`
}

type featureBoolInvalidDefaultSet struct {
	Flag bool `default:"maybe" help:"Flag"`
}

type featureSchemaCLI[T any] struct {
	Features mockFeatures[T]
}

type featureDeclSet struct {
	GentleForce bool `default:"true" help:"Force all"`
	Parallel    int  `enum:"1,2"     help:"Workers"   name:"parallelism"`
}

type featureDeclCLI struct {
	Features mockFeatures[featureDeclSet] `config:"experiments" envprefix:"APP_X_" flag:"feature-gates"`

	Force mockFlag[bool] `feature:"gentle-force"`
}

func TestFeaturesContainer_Parsing(t *testing.T) {
	t.Parallel()

	var cli featureDeclCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)

	assert.Equal(t, []string{"gentle-force", "parallelism"}, cmd.FeatureNames())

	gentle := cmd.FindFeature("gentle-force")
	assertx.NotNil(t, gentle)
	assert.False(t, gentle.IsInt)
	assert.Equal(t, "true", gentle.Default)

	parallel := cmd.FindFeature("parallelism")
	assertx.NotNil(t, parallel)
	assert.True(t, parallel.IsInt)
	assert.Equal(t, []string{"1", "2"}, parallel.Enum)

	assertx.NotNil(t, cmd.FeatureFlag)
	assert.Equal(t, "feature-gates", cmd.FeatureFlag.Name)
	assert.True(t, cmd.FeatureFlag.IsMap)
	assert.Equal(t, "experiments", cmd.FeatureFlag.ConfigKey)
	// envprefix on the container derives per-feature variables; the combined
	// map flag itself binds no environment variable.
	assert.Zero(t, cmd.FeatureFlag.EnvVars)
	assert.Equal(t, []string{"APP_X_GENTLE_FORCE"}, gentle.EnvVars)
	assert.Equal(t, []string{"APP_X_PARALLELISM"}, parallel.EnvVars)
	assert.Equal(t, []string{"gentle-force", "parallelism"}, cmd.FeatureFlag.Enum)
}

func TestFeaturesContainer_EnvSurfaces(t *testing.T) {
	t.Parallel()

	t.Run("explicit container env names bind the map flag", func(t *testing.T) {
		t.Parallel()

		var cli struct {
			Features mockFeatures[featureDeclSet] `config:"experiments" env:"APP_FEATURES" flag:"feature-gates"`
		}

		cmd, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
		assert.Equal(t, []string{"APP_FEATURES"}, cmd.FeatureFlag.EnvVars)
		assert.Zero(t, cmd.FindFeature("gentle-force").EnvVars)
	})

	t.Run("container without env is excluded", func(t *testing.T) {
		t.Parallel()

		var cli struct {
			Features mockFeatures[featureDeclSet] `config:"experiments" flag:"feature-gates"`
		}

		cmd, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
		assert.Zero(t, cmd.FeatureFlag.EnvVars)
	})

	t.Run("field env tags resolve against the container prefix", func(t *testing.T) {
		t.Parallel()

		var cli struct {
			Features mockFeatures[struct {
				Explicit bool `env:"CUSTOM_FORCE"`
				Skipped  bool `env:"-"`
				Derived  bool
			}] `envprefix:"TASK_X" flag:"feature-gates"`
		}

		cmd, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)

		explicit := cmd.FindFeature("explicit")
		assertx.NotNil(t, explicit)
		assert.Equal(t, []string{"CUSTOM_FORCE"}, explicit.EnvVars)

		skipped := cmd.FindFeature("skipped")
		assertx.NotNil(t, skipped)
		assert.Zero(t, skipped.EnvVars)

		derived := cmd.FindFeature("derived")
		assertx.NotNil(t, derived)
		assert.Equal(t, []string{"TASK_X_DERIVED"}, derived.EnvVars)
	})

	t.Run("env and envprefix conflict", func(t *testing.T) {
		t.Parallel()

		var cli struct {
			Features mockFeatures[featureDeclSet] `env:"APP_FEATURES" envprefix:"APP_"`
		}

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct (root) field Features: tag "env" and tag "envprefix" cannot both be declared on a conga.Features container`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("field env under container env conflict", func(t *testing.T) {
		t.Parallel()

		var cli struct {
			Features mockFeatures[struct {
				Enabled bool `env:"TASK_X_ENABLED"`
			}] `env:"APP_FEATURES"`
		}

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct (root) field Features: feature field Enabled tag "env" conflicts with the Features container's "env" tag`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `use "envprefix" on the Features container for per-feature variables`, errlines.Hint(err))
	})

	t.Run("field env absence under container env is accepted", func(t *testing.T) {
		t.Parallel()

		var cli struct {
			Features mockFeatures[struct {
				Excluded bool `env:"-"`
				Empty    bool `env:""`
			}] `env:"APP_FEATURES"`
		}

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
	})
}

func TestFeaturesContainer_EnvCollisions(t *testing.T) {
	t.Parallel()

	t.Run("duplicate field variables", func(t *testing.T) {
		t.Parallel()

		var cli struct {
			Features mockFeatures[struct {
				First  bool `env:"SHARED_VAR"`
				Second bool `env:"SHARED_VAR"`
			}]
		}

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct (root) field Features: environment variable "SHARED_VAR" is bound by both feature "first" and feature "second"`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("field variable collides with a flag variable", func(t *testing.T) {
		t.Parallel()

		var cli struct {
			Features mockFeatures[struct {
				Enabled bool `env:"SHARED_VAR"`
			}]

			Port mockFlag[int] `env:"SHARED_VAR" help:"Port"`
		}

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `struct (root) field Features: environment variable "SHARED_VAR" is bound by both feature "enabled" and flag --port`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("no collision across distinct variables", func(t *testing.T) {
		t.Parallel()

		var cli struct {
			Features mockFeatures[struct {
				Enabled bool `env:"TASK_X_ENABLED"`
			}]

			Port mockFlag[int] `env:"APP_PORT" help:"Port"`
		}

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
	})

	t.Run("flag variables do not collide with each other", func(t *testing.T) {
		t.Parallel()

		var cli struct {
			Features mockFeatures[struct{}]

			First  mockFlag[int] `env:"SHARED_FLAG" help:"First"`
			Second mockFlag[int] `env:"SHARED_FLAG" help:"Second"`
		}

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
	})

	t.Run("flag variables do not collide beside a feature variable", func(t *testing.T) {
		t.Parallel()

		var cli struct {
			Features mockFeatures[struct {
				Enabled bool `env:"FEATURE_VAR"`
			}]

			First  mockFlag[int] `env:"SHARED_FLAG" help:"First"`
			Second mockFlag[int] `env:"SHARED_FLAG" help:"Second"`
		}

		_, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
	})
}

type featureOrderCollisionSet struct {
	First  bool `env:"FLAG_A_VAR"`
	Second bool `env:"FLAG_B_VAR"`
}

type featureOrderCollisionCLI struct {
	Features mockFeatures[featureOrderCollisionSet]

	FlagOne mockFlag[int] `env:"FLAG_B_VAR" help:"Flag one"`
	FlagTwo mockFlag[int] `env:"FLAG_A_VAR" help:"Flag two"`
}

func TestFeaturesContainer_EnvCollisionReportsFirstFlag(t *testing.T) {
	t.Parallel()

	var cli featureOrderCollisionCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.Error(t, err)
	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureOrderCollisionCLI field Features: environment variable "FLAG_B_VAR" is bound by both feature "second" and flag --flag-one`, err.Error())
}

type featureDuplicateCLI struct {
	First  mockFeatures[struct{}]       `flag:"gates-a"`
	Second mockFeatures[featureDeclSet] `flag:"gates-b"`
}

type featurePredictorCLI struct {
	Features mockFeatures[featureDeclSet] `flag:"gates"`
}

func TestFeaturesContainer_DuplicateDeclaration_EmptyInnerStruct(t *testing.T) {
	t.Parallel()

	var cli featureDuplicateCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, "struct featureDuplicateCLI field Second: duplicate Features container", err.Error())
	assert.Equal(t, "already declared by gates-a", errlines.Note(err))
}

type featureNoCLINameAfterCLI struct {
	Features mockFeatures[featureDeclSet]

	Legacy mockFlag[string] `help:"Legacy features flag" name:"features"`
}

type featureNoCLINameBeforeCLI struct {
	Legacy mockFlag[string] `help:"Legacy features flag" name:"features"`

	Features mockFeatures[featureDeclSet]
}

type featureTaggedCollisionCLI struct {
	Features mockFeatures[featureDeclSet] `flag:"gates"`

	Gates mockFlag[string] `help:"User gates" name:"gates"`
}

// hasRoutableFlag reports whether cmd declares a CLI-routable flag with the
// given name (ignoring the hidden NoCLI synthesized feature flag).
func hasRoutableFlag(cmd *spec.Command, name string) bool {
	for _, flag := range cmd.Flags {
		if flag.Name == name && !flag.NoCLI {
			return true
		}
	}

	return false
}

func TestFeaturesContainer_NoCLINameSharedWithUserFlag(t *testing.T) {
	t.Parallel()

	t.Run("user flag declared after the container", func(t *testing.T) {
		t.Parallel()

		var cli featureNoCLINameAfterCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
		assertx.NotNil(t, cmd.FeatureFlag)
		assert.True(t, cmd.FeatureFlag.NoCLI)
		assert.True(t, hasRoutableFlag(cmd, "features"))
	})

	t.Run("user flag declared before the container", func(t *testing.T) {
		t.Parallel()

		var cli featureNoCLINameBeforeCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{})

		assert.NoError(t, err)
		assertx.NotNil(t, cmd.FeatureFlag)
		assert.True(t, cmd.FeatureFlag.NoCLI)
		assert.True(t, hasRoutableFlag(cmd, "features"))
	})
}

func TestFeaturesContainer_TaggedNameCollidesWithUserFlag(t *testing.T) {
	t.Parallel()

	var cli featureTaggedCollisionCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, "struct featureTaggedCollisionCLI field Gates: duplicate flag --gates", err.Error())
	assert.Equal(t, "already declared by field Features", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeaturesContainer_PredictorReceivesFlagName(t *testing.T) {
	t.Parallel()

	capture := func(name string, values map[string][]string, descriptions map[string]string) *spec.PredictorSpec {
		return &spec.PredictorSpec{Kind: spec.PredictorKindCustom, Name: name}
	}

	t.Run("explicit flag name", func(t *testing.T) {
		t.Parallel()

		var cli featureDeclCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{FeaturePredictor: capture})

		assert.NoError(t, err)
		assert.Equal(t, "feature-gates", cmd.FeatureFlag.Predictor.Name)
	})

	t.Run("derived flag name", func(t *testing.T) {
		t.Parallel()

		var cli featurePredictorCLI

		cmd, err := buildSchema(&cli, "app", spec.Options{FeaturePredictor: capture})

		assert.NoError(t, err)
		assert.Equal(t, "gates", cmd.FeatureFlag.Predictor.Name)
	})
}

type featureStageSet struct {
	HTTP3  bool `help:"HTTP/3" stage:"alpha"`
	Syntax int  `default:"2"   enum:"1,2"    help:"Syntax" stage:"beta"`
}

type featureStageCLI struct {
	Features mockFeatures[featureStageSet]
}

func TestFeatureField_StageParsed(t *testing.T) {
	t.Parallel()

	var cli featureStageCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)

	http3 := cmd.FindFeature("http3")
	assertx.NotNil(t, http3)
	assert.Equal(t, spec.FeatureStageAlpha, http3.Stage)

	syntax := cmd.FindFeature("syntax")
	assertx.NotNil(t, syntax)
	assert.Equal(t, spec.FeatureStageBeta, syntax.Stage)
}

type featurePartialStageSet struct {
	First  bool `help:"First"  stage:"alpha"`
	Second bool `help:"Second"`
}

type featurePartialStageCLI struct {
	Features mockFeatures[featurePartialStageSet]
}

func TestFeatureField_StageAllOrNothing(t *testing.T) {
	t.Parallel()

	var cli featurePartialStageCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, "struct featurePartialStageSet field Second: feature field second does not declare the stage tag", err.Error())
	assert.Equal(t, "declare stage on every feature field or on none", errlines.Hint(err))
}

type featureFullyStagedSet struct {
	First  bool `help:"First"  stage:"alpha"`
	Second bool `help:"Second" stage:"beta"`
}

type featureFullyStagedCLI struct {
	Features mockFeatures[featureFullyStagedSet]
}

func TestFeatureField_StageAllOrNothingSatisfied(t *testing.T) {
	t.Parallel()

	var cli featureFullyStagedCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
}

type featureBadStageSet struct {
	Level bool `help:"Level" stage:"stable"`
}

type featureBadStageCLI struct {
	Features mockFeatures[featureBadStageSet]
}

func TestFeatureField_StageInvalidValue(t *testing.T) {
	t.Parallel()

	var cli featureBadStageCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureBadStageSet field Level: invalid value "stable" for tag "stage"`, err.Error())
	assert.Equal(t, `accepted values: alpha, beta, ga, deprecated`, errlines.Note(err))
}

type featureEmptyStageSet struct {
	Level bool `help:"Level" stage:""`
}

type featureEmptyStageCLI struct {
	Features mockFeatures[featureEmptyStageSet]
}

func TestFeatureField_StageEmptyValue(t *testing.T) {
	t.Parallel()

	var cli featureEmptyStageCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureEmptyStageSet field Level: tag "stage" cannot be empty`, err.Error())
}

func TestFeaturesContainer_DefaultHelpSuppressesEnumHint(t *testing.T) {
	t.Parallel()

	var cli featureDeclCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assert.Equal(t, "Enable or disable features (name=value)", cmd.FeatureFlag.Help)
	assert.True(t, cmd.FeatureFlag.HelpVars.Enum)
}

type featureHiddenStagesSet struct {
	Done   bool `help:"Done"   stage:"ga"`
	Legacy bool `help:"Legacy" stage:"deprecated"`
}

type featureHiddenStagesCLI struct {
	Features mockFeatures[featureHiddenStagesSet]
}

func TestFeaturesContainer_AllFeaturesHiddenKeepsEnumHint(t *testing.T) {
	t.Parallel()

	var cli featureHiddenStagesCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assert.Equal(t, "Enable or disable features (name=value)", cmd.FeatureFlag.Help)
	assert.False(t, cmd.FeatureFlag.HelpVars.Enum)
	assert.Equal(t, []string{"done", "legacy"}, cmd.FeatureFlag.Enum)
}

type featureEnumHelpCLI struct {
	Features mockFeatures[featureDeclSet] `help:"Gates ({{enum}})"`
}

func TestFeaturesContainer_EnumVariableSubstitution(t *testing.T) {
	t.Parallel()

	var cli featureEnumHelpCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assert.Equal(t, "Gates (gentle-force, parallelism)", cmd.FeatureFlag.Help)
	assert.True(t, cmd.FeatureFlag.HelpVars.Enum)
}

type featureEnvHelpCLI struct {
	Features mockFeatures[featureDeclSet] `env:"APP_GATES" help:"Gates via {{env}}"`
}

func TestFeaturesContainer_EnvVariableSubstitution(t *testing.T) {
	t.Parallel()

	var cli featureEnvHelpCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assert.Equal(t, "Gates via APP_GATES", cmd.FeatureFlag.Help)
	assert.True(t, cmd.FeatureFlag.HelpVars.Env)
}

type featureEnvPrefixHelpCLI struct {
	Features mockFeatures[featureDeclSet] `envprefix:"APP_X_" help:"Gates via {{env}}"`
}

func TestFeaturesContainer_EnvVariableRejectedUnderEnvPrefix(t *testing.T) {
	t.Parallel()

	var cli featureEnvPrefixHelpCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureEnvPrefixHelpCLI field Features: tag "help" references {{env}}, but the Features container declares no combined-map env tag`, err.Error())
	assert.Equal(t, `per-feature variables are rendered in the Features section`, errlines.Note(err))
}

type featureFieldEnvSet struct {
	GentleForce bool `env:"GENTLE_FORCE" help:"Force all"`
}

type featureFieldEnvHelpCLI struct {
	Features mockFeatures[featureFieldEnvSet] `help:"Gates via {{env}}"`
}

func TestFeaturesContainer_EnvVariableRejectedUnderFieldEnv(t *testing.T) {
	t.Parallel()

	var cli featureFieldEnvHelpCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureFieldEnvHelpCLI field Features: tag "help" references {{env}}, but the Features container declares no combined-map env tag`, err.Error())
	assert.Equal(t, `per-feature variables are rendered in the Features section`, errlines.Note(err))
}

type featureDefaultHelpCLI struct {
	Features mockFeatures[featureDeclSet] `help:"Gates {{default}}"`
}

func TestFeaturesContainer_DefaultVariableRejected(t *testing.T) {
	t.Parallel()

	var cli featureDefaultHelpCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureDefaultHelpCLI field Features: tag "help" references {{default}}, but the field provides no value for that variable`, err.Error())
}

type featureEnumHintRedundantCLI struct {
	Features mockFeatures[featureDeclSet] `enumhint:"-" help:"Gates ({{enum}})"`
}

func TestFeaturesContainer_EnumHintRedundantWithEnumReference(t *testing.T) {
	t.Parallel()

	var cli featureEnumHintRedundantCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureEnumHintRedundantCLI field Features: tag "enumhint" is redundant: the help tag already references {{enum}}`, err.Error())
}

type enumHintMissingEnumCLI struct {
	Format mockFlag[string] `enumhint:"-" help:"Format"`
}

func TestFlag_EnumHintWithoutEnumValues(t *testing.T) {
	t.Parallel()

	var cli enumHintMissingEnumCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct enumHintMissingEnumCLI field Format: tag "enumhint" suppresses the enum hint, but the field declares no enum values`, err.Error())
}

type enumHintRedundantCLI struct {
	Format mockFlag[string] `enum:"json,yaml" enumhint:"-" help:"Format ({{enum}})"`
}

func TestFlag_EnumHintRedundantWithEnumReference(t *testing.T) {
	t.Parallel()

	var cli enumHintRedundantCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct enumHintRedundantCLI field Format: tag "enumhint" is redundant: the help tag already references {{enum}}`, err.Error())
}

type enumHintInvalidValueCLI struct {
	Format mockFlag[string] `enum:"json,yaml" enumhint:"true" help:"Format"`
}

func TestFlag_EnumHintInvalidValue(t *testing.T) {
	t.Parallel()

	var cli enumHintInvalidValueCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct enumHintInvalidValueCLI field Format: tag "enumhint" must be "-"`, err.Error())
}

type enumHintParsedCLI struct {
	Format mockFlag[string] `enum:"json,yaml" enumhint:"-" help:"Format"`
}

func TestFlag_EnumHintParsed(t *testing.T) {
	t.Parallel()

	var cli enumHintParsedCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assert.True(t, cmd.Flags[0].EnumHintHidden)
}

type enumHintArgCLI struct {
	Verb mockArg[string] `enum:"get,post" enumhint:"-" help:"Verb"`
}

func TestArg_EnumHintParsed(t *testing.T) {
	t.Parallel()

	var cli enumHintArgCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assert.True(t, cmd.Args[0].EnumHintHidden)
}

type featureSubcommandTagCLI struct {
	Lab mockCmd[LeafCommand] `feature:"="`
}

func TestSubcommandFeatureTag_InvalidSyntax(t *testing.T) {
	t.Parallel()

	var cli featureSubcommandTagCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureSubcommandTagCLI field Lab: invalid feature tag syntax "="`, err.Error())
}

func TestFeaturesContainer_UnsignedField(t *testing.T) {
	t.Parallel()

	var cli featureUnsignedCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)

	workers := cmd.FindFeature("workers")
	assertx.NotNil(t, workers)
	assert.True(t, workers.IsInt)
	assert.True(t, workers.IsUnsigned)
	assert.Equal(t, strconv.IntSize, workers.BitSize)
}

func TestFeaturesContainer_NoConfigTagExcludedFromConfig(t *testing.T) {
	t.Parallel()

	var cli featureUnsignedCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assertx.NotNil(t, cmd.FeatureFlag)
	assert.Equal(t, "-", cmd.FeatureFlag.ConfigKey)
}

type featureInvalidTypeSet struct {
	Label string `help:"Label"`
}

type featureInvalidTypeCLI struct {
	Features mockFeatures[featureInvalidTypeSet]
}

func TestFeaturesContainer_InvalidFieldType(t *testing.T) {
	t.Parallel()

	var cli featureInvalidTypeCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, "struct featureInvalidTypeSet field Label: feature fields must be a bool or an integer, got string", err.Error())
}

type featureDuplicateNameSet struct {
	Name  bool
	Alias bool `name:"name"`
}

type featureDuplicateNameCLI struct {
	Features mockFeatures[featureDuplicateNameSet]
}

func TestFeaturesContainer_DuplicateFeatureName(t *testing.T) {
	t.Parallel()

	var cli featureDuplicateNameCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureDuplicateNameSet field Alias: duplicate feature "name"`, err.Error())
	assert.Equal(t, `already declared by field Name`, errlines.Note(err))
}

type featureAnonymousDuplicateNameCLI struct {
	Features mockFeatures[struct {
		Name  bool
		Alias bool `name:"name"`
	}]
}

func TestFeaturesContainer_DuplicateFeatureNameAnonymousSet(t *testing.T) {
	t.Parallel()

	var cli featureAnonymousDuplicateNameCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureAnonymousDuplicateNameCLI.Features field Alias: duplicate feature "name"`, err.Error())
	assert.Equal(t, `already declared by field Name`, errlines.Note(err))
}

func TestFeatureTag_UnsignedComparison(t *testing.T) {
	t.Parallel()

	var cli featureUnsignedCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
}

func TestFeatureTag_NegativeUnsignedEnum(t *testing.T) {
	t.Parallel()

	var cli featureSchemaCLI[featureUnsignedNegativeEnumSet]

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureUnsignedNegativeEnumSet field Level: invalid feature enum value "-1"`, err.Error())
	assert.Equal(t, `must be a non-negative integer`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeatureTag_ZeroEnumRejected(t *testing.T) {
	t.Parallel()

	var cli featureSchemaCLI[featureZeroEnumSet]

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureZeroEnumSet field Level: feature "level" enum value "0" is the reserved off level`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeatureTag_NegativeSignedEnumRejected(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target any
		want   string
	}{
		{
			name:   "first level negative",
			target: new(featureSchemaCLI[featureSignedNegativeEnumFirstSet]),
			want:   `struct featureSignedNegativeEnumFirstSet field Level: feature "level" enum value "-1" is below the off level 0`,
		},
		{
			name:   "later level negative",
			target: new(featureSchemaCLI[featureSignedNegativeEnumLaterSet]),
			want:   `struct featureSignedNegativeEnumLaterSet field Level: feature "level" enum value "-2" is below the off level 0`,
		},
		{
			name:   "prefixed negative quotes raw tag text",
			target: new(featureSchemaCLI[featureSignedNegativeEnumPrefixedSet]),
			want:   `struct featureSignedNegativeEnumPrefixedSet field Level: feature "level" enum value "-0x2" is below the off level 0`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := buildSchema(test.target, "app", spec.Options{})

			assert.True(t, spec.IsSchemaError(err))
			assert.Equal(t, test.want, err.Error())
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
		})
	}
}

func TestFeatureTag_OutOfWidthEnum(t *testing.T) {
	t.Parallel()

	var cli featureSchemaCLI[featureWidthSet]

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureWidthSet field Level: invalid feature enum value "300"`, err.Error())
	assert.Equal(t, `is out of range for the feature's integer type`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeatureTag_NegativeUnsignedDefault(t *testing.T) {
	t.Parallel()

	var cli featureSchemaCLI[featureUnsignedNegativeDefaultSet]

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureUnsignedNegativeDefaultSet field Level: invalid default "-1" for feature "level"`, err.Error())
	assert.Equal(t, `must be a non-negative integer`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeatureTag_NegativeSignedDefault(t *testing.T) {
	t.Parallel()

	var cli featureSchemaCLI[featureSignedNegativeDefaultSet]

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureSignedNegativeDefaultSet field Level: invalid default "-1" for feature "level"`, err.Error())
	assert.Equal(t, `accepted values: 0, 1`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeatureTag_OutOfWidthDefault(t *testing.T) {
	t.Parallel()

	var cli featureSchemaCLI[featureWidthDefaultSet]

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureWidthDefaultSet field Level: invalid default "300" for feature "level"`, err.Error())
	assert.Equal(t, `accepted values: 0, 1, 2`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeatureTag_SignedSyntaxDefault(t *testing.T) {
	t.Parallel()

	var cli featureSchemaCLI[featureSignedInvalidDefaultSet]

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureSignedInvalidDefaultSet field Level: invalid default "abc" for feature "level"`, err.Error())
	assert.Equal(t, `must be an integer`, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeatureTag_BoolSyntaxDefault(t *testing.T) {
	t.Parallel()

	var cli featureSchemaCLI[featureBoolInvalidDefaultSet]

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureBoolInvalidDefaultSet field Flag: invalid default "maybe" for feature "flag"`, err.Error())
	assert.Equal(t, spec.BooleanSpellingsNote, errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestFeatureTag_IntegerWithoutEnum(t *testing.T) {
	t.Parallel()

	var cli featureSchemaCLI[featureNoEnumSet]

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureNoEnumSet field Level: feature "level" is an integer feature and requires an enum tag listing its positive levels`, err.Error())
}

func TestFeatureTag_Parsing(t *testing.T) {
	t.Parallel()

	var cli featureFlagCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)

	flag := cmd.FindFlag("force-all")
	assertx.NotNil(t, flag)
	assert.Equal(t, "gentle-force", flag.Feature)

	subcommand := cmd.FindSubcommand("lab")
	assertx.NotNil(t, subcommand)
	assert.Equal(t, "experimental", subcommand.Feature)

	subcommandFlag := subcommand.FindFlag("beta")
	assertx.NotNil(t, subcommandFlag)
	assert.Equal(t, "v2", subcommandFlag.Feature)

	assert.Equal(t, []string{"gentle-force", "experimental", "v2"}, cmd.FeatureNames())
}

type featureNormalizedCLI struct {
	Features mockFeatures[featureSet]

	ForceAll mockFlag[bool] `feature:"gentle-force, experimental" help:"Forces all"`
}

func TestFeatureTag_ExpressionNormalized(t *testing.T) {
	t.Parallel()

	var cli featureNormalizedCLI

	cmd, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)

	flag := cmd.FindFlag("force-all")
	assertx.NotNil(t, flag)
	assert.Equal(t, "gentle-force,experimental", flag.Feature)
}

func TestFeatureTag_RequiredFlagRejection(t *testing.T) {
	t.Parallel()

	var cli featureRequiredCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.Error(t, err)
	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureRequiredCLI field Req: tag "feature" cannot be used on required flags`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

type collisionSub struct{}

type overlapFeatureSet struct {
	Fast bool
}

type flagSubcommandCollisionCLI struct {
	Build mockFlag[bool]        `name:"build"`
	Sub   mockCmd[collisionSub] `name:"build"`
}

type flagSubcommandAliasCollisionCLI struct {
	Ship mockFlag[bool]        `name:"ship"`
	Sub  mockCmd[collisionSub] `aliases:"ship" name:"deploy"`
}

type flagSubcommandExcludedCLI struct {
	Build mockFlag[bool]        `config:"-"   name:"build"`
	Sub   mockCmd[collisionSub] `name:"build"`
}

type overlapNestedMapCLI struct {
	DB   mockFlag[map[string]string]
	Host mockFlag[string] `config:"db.host"`
}

type overlapNestedSingleCLI struct {
	DB   mockFlag[string]
	Host mockFlag[string] `config:"db.host"`
}

type overlapNestedMapReversedCLI struct {
	Host mockFlag[string] `config:"db.host"`
	DB   mockFlag[map[string]string]
}

type overlapIdenticalTagsCLI struct {
	A mockFlag[string] `config:"k"`
	B mockFlag[string] `config:"k"`
}

type overlapTagMatchesNameCLI struct {
	Host  mockFlag[string]
	Other mockFlag[string] `config:"host"`
}

type overlapTagMatchesNameReversedCLI struct {
	Other mockFlag[string] `config:"host"`
	Host  mockFlag[string]
}

type overlapSectionWithFlagCLI struct {
	Reg    mockFlag[string] `config:"deploy.region"`
	Deploy mockCmd[struct {
		Region mockFlag[string]
	}]
}

type overlapSectionWithoutFlagCLI struct {
	Zone   mockFlag[string] `config:"deploy.zone"`
	Deploy mockCmd[collisionSub]
}

type overlapDeepNestedFlagsCLI struct {
	Deploy mockCmd[struct {
		Worker mockCmd[struct {
			Pool mockFlag[string]
			Size mockFlag[string] `config:"pool.size"`
		}]
	}]
}

type overlapNestedCommandSectionCLI struct {
	Deploy mockCmd[struct {
		Zone   mockFlag[string] `config:"worker.zone"`
		Worker mockCmd[collisionSub]
	}]
}

type overlapSubcommandSameKeyCLI struct {
	Deploy mockCmd[struct {
		A mockFlag[string] `config:"deploy.a"`
		B mockFlag[string] `config:"a"`
	}]
}

type overlapOppositeFeaturesIdenticalCLI struct {
	Features mockFeatures[overlapFeatureSet]
	Old      mockFlag[string] `config:"mode" feature:"!fast"`
	New      mockFlag[string] `config:"mode" feature:"fast"`
}

type overlapOppositeFeaturesNestedCLI struct {
	Features mockFeatures[overlapFeatureSet]
	DB       mockFlag[string] `feature:"!fast"`
	Host     mockFlag[string] `config:"db.host" feature:"fast"`
}

type overlapSnakeCaseSectionCLI struct {
	Dry    mockFlag[string] `config:"dry_run"`
	DryRun mockCmd[collisionSub]
}

type overlapFeaturesNoFlagCLI struct {
	Features mockFeatures[overlapFeatureSet] `config:"features"`
	Dir      mockFlag[string]                `config:"features.dir"`
}

type overlapFeaturesWithFlagCLI struct {
	Features mockFeatures[overlapFeatureSet] `config:"features"     flag:"gates"`
	Dir      mockFlag[string]                `config:"features.dir"`
}

type overlapFeaturesInSectionCLI struct {
	Features mockFeatures[overlapFeatureSet] `config:"deploy.features"`
	Deploy   mockCmd[collisionSub]
}

type overlapFeaturesAfterFlagCLI struct {
	Dir      mockFlag[string]                `config:"features.dir"`
	Features mockFeatures[overlapFeatureSet] `config:"features"`
}

type overlapUntaggedDottedAncestorCLI struct {
	Zone   mockFlag[string] `name:"deploy.zone"`
	Deploy mockCmd[struct {
		Zone mockFlag[string]
	}]
}

type overlapUntaggedDottedDeepCLI struct {
	Pool   mockFlag[string] `name:"deploy.worker.pool"`
	Deploy mockCmd[struct {
		Worker mockCmd[struct {
			Pool mockFlag[string]
		}]
	}]
}

type overlapCompletionSectionCLI struct {
	Model  mockFlag[string] `config:"completion.model"`
	Deploy mockCmd[collisionSub]
}

type overlapCompletionExactCLI struct {
	Completion mockFlag[string]
	Deploy     mockCmd[collisionSub]
}

type overlapFeaturesDashFlagSameKeyCLI struct {
	Features mockFeatures[overlapFeatureSet] `config:"features" flag:"-"`
	Other    mockFlag[string]                `config:"features"`
}

type overlapUntaggedAncestorTaggedChildCLI struct {
	DB     mockFlag[string] `name:"deploy.db"`
	Deploy mockCmd[struct {
		Host mockFlag[string] `config:"db.host"`
	}]
}

type overlapKeyCaseCLI struct {
	Max     mockFlag[string] `config:"maxWait"`
	MaxWait mockFlag[string]
}

func TestBuild_ConfigKeyOverlap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target any
		opts   spec.Options
		want   string
	}{
		{
			name:   "nested under a map flag",
			target: new(overlapNestedMapCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --host (config key "db.host") collides with flag --db (config key "db")`,
		},
		{
			name:   "nested under a single-value flag",
			target: new(overlapNestedSingleCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --host (config key "db.host") collides with flag --db (config key "db")`,
		},
		{
			name:   "identical config tags",
			target: new(overlapIdenticalTagsCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --b collides with flag --a: both read config key "k"`,
		},
		{
			name:   "config tag matches another flag name",
			target: new(overlapTagMatchesNameCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --other collides with flag --host: both read config key "host"`,
		},
		{
			name:   "nested under a map flag reversed order",
			target: new(overlapNestedMapReversedCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --db (config key "db") collides with flag --host (config key "db.host")`,
		},
		{
			name:   "config tag matches another flag name reversed order",
			target: new(overlapTagMatchesNameReversedCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --host collides with flag --other: both read config key "host"`,
		},
		{
			name:   "inside a subcommand section that declares the flag",
			target: new(overlapSectionWithFlagCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --reg (config key "deploy.region") collides with subcommand "deploy"`,
		},
		{
			name:   "inside a subcommand section without the flag",
			target: new(overlapSectionWithoutFlagCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --zone (config key "deploy.zone") collides with subcommand "deploy"`,
		},
		{
			name:   "nested flags two levels down",
			target: new(overlapDeepNestedFlagsCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "worker": flag --size (config key "deploy.worker.pool.size") collides with flag --pool (config key "deploy.worker.pool")`,
		},
		{
			name:   "inside a nested subcommand section",
			target: new(overlapNestedCommandSectionCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "deploy": flag --zone (config key "deploy.worker.zone") collides with subcommand "worker"`,
		},
		{
			name:   "subcommand tag with and without command prefix",
			target: new(overlapSubcommandSameKeyCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "deploy": flag --b collides with flag --a: both read config key "deploy.a"`,
		},
		{
			name:   "identical keys behind opposite features",
			target: new(overlapOppositeFeaturesIdenticalCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --new collides with flag --old: both read config key "mode"`,
		},
		{
			name:   "nested keys behind opposite features",
			target: new(overlapOppositeFeaturesNestedCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --host (config key "db.host") collides with flag --db (config key "db")`,
		},
		{
			name:   "section tag in snake case",
			target: new(overlapSnakeCaseSectionCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps, ConfigSettings: spec.ConfigSettings{KeyCase: spec.KeyCaseSnake}},
			want:   `command "app": flag --dry (config key "dry_run") collides with subcommand "dry-run"`,
		},
		{
			name:   "Features container without flag tag beside nested flag",
			target: new(overlapFeaturesNoFlagCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --dir (config key "features.dir") collides with the Features container (config key "features")`,
		},
		{
			name:   "Features container with flag tag beside nested flag",
			target: new(overlapFeaturesWithFlagCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --dir (config key "features.dir") collides with flag --gates (config key "features")`,
		},
		{
			name:   "Features container without flag tag inside subcommand section",
			target: new(overlapFeaturesInSectionCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": the Features container (config key "deploy.features") collides with subcommand "deploy"`,
		},
		{
			name:   "Features container without flag tag declared after nested flag",
			target: new(overlapFeaturesAfterFlagCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": the Features container (config key "features") collides with flag --dir (config key "features.dir")`,
		},
		{
			name:   "untagged dotted root flag matching subcommand flag",
			target: new(overlapUntaggedDottedAncestorCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "deploy": flag --zone collides with flag --deploy.zone: both read config key "deploy.zone"`,
		},
		{
			name:   "untagged dotted root flag matching nested subcommand flag",
			target: new(overlapUntaggedDottedDeepCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "worker": flag --pool collides with flag --deploy.worker.pool: both read config key "deploy.worker.pool"`,
		},
		{
			name:   "inside implicit completion section beside user subcommand",
			target: new(overlapCompletionSectionCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --model (config key "completion.model") collides with subcommand "completion"`,
		},
		{
			name:   "equals implicit completion section beside user subcommand",
			target: new(overlapCompletionExactCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --completion (config key "completion") collides with subcommand "completion"`,
		},
		{
			name:   "Features container with flag dash sharing config key",
			target: new(overlapFeaturesDashFlagSameKeyCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --other collides with the Features container: both read config key "features"`,
		},
		{
			name:   "untagged dotted root flag beside nested tagged subcommand flag",
			target: new(overlapUntaggedAncestorTaggedChildCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "deploy": flag --host (config key "deploy.db.host") collides with flag --deploy.db (config key "deploy.db")`,
		},
		{
			name:   "flag collides with a subcommand name",
			target: new(flagSubcommandCollisionCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
			want:   `command "app": flag --build (config key "build") collides with subcommand "build"`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := buildSchema(test.target, "app", test.opts)

			assert.Error(t, err)
			assert.True(t, spec.IsSchemaError(err))
			assert.Equal(t, test.want, err.Error())
			assert.Equal(t, "ambiguous in config files", errlines.Note(err))
			assert.Equal(t, `use another config tag, or config:"-" to keep it out of config files`, errlines.Hint(err))
		})
	}
}

func TestBuild_ConfigKeyOverlapAccepted(t *testing.T) {
	t.Parallel()

	type siblingKeysCLI struct {
		Host mockFlag[string] `config:"db.host"`
		Port mockFlag[int]    `config:"db.port"`
	}

	type prefixNotSegmentCLI struct {
		DB  mockFlag[string]
		DBX mockFlag[string]
	}

	type untaggedDottedBothCLI struct {
		Retention mockFlag[string] `name:"storage.retention"`
		Time      mockFlag[string] `name:"storage.retention.time"`
	}

	type untaggedDottedBothReversedCLI struct {
		Time      mockFlag[string] `name:"storage.retention.time"`
		Retention mockFlag[string] `name:"storage.retention"`
	}

	type siblingCommandsCLI struct {
		Alpha mockCmd[struct {
			Port mockFlag[int]
		}]
		Beta mockCmd[struct {
			Port mockFlag[int]
		}]
	}

	type excludedDBCLI struct {
		DB   mockFlag[map[string]string] `config:"-"`
		Host mockFlag[string]            `config:"db.host"`
	}

	type excludedHostCLI struct {
		DB   mockFlag[map[string]string]
		Host mockFlag[string] `config:"-"`
	}

	type completionWithoutSubcommandsCLI struct {
		Model mockFlag[string] `config:"completion.model"`
	}

	type subcommandCompletionSectionCLI struct {
		Deploy mockCmd[struct {
			Model  mockFlag[string] `config:"completion.model"`
			Worker mockCmd[collisionSub]
		}]
	}

	type renamedCompletionCmdCLI struct {
		Comp   mockCompletionCmd `name:"comp"`
		Model  mockFlag[string]  `config:"completion.model"`
		Deploy mockCmd[collisionSub]
	}

	type untaggedDottedInSectionCLI struct {
		Listen mockFlag[string] `name:"web.listen-address"`
		Web    mockCmd[collisionSub]
	}

	type taggedOuterUntaggedInnerCLI struct {
		DB   mockFlag[string] `config:"db"`
		Host mockFlag[string] `name:"db.host"`
	}

	type flagAliasMatchesSubcommandCLI struct {
		Run    mockFlag[bool] `aliases:"deploy"`
		Deploy mockCmd[collisionSub]
	}

	type snakeCaseKebabTagCLI struct {
		Dry    mockFlag[string] `config:"dry-run"`
		DryRun mockCmd[collisionSub]
	}

	tests := []struct {
		name   string
		target any
		opts   spec.Options
	}{
		{
			name:   "sibling keys under same prefix",
			target: new(siblingKeysCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
		{
			name:   "prefix without segment boundary",
			target: new(prefixNotSegmentCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
		{
			name:   "untagged dotted names in forward order",
			target: new(untaggedDottedBothCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
		{
			name:   "untagged dotted names in reverse order",
			target: new(untaggedDottedBothReversedCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
		{
			name:   "same flag name in sibling commands",
			target: new(siblingCommandsCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
		{
			name:   "outer flag excluded with config dash",
			target: new(excludedDBCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
		{
			name:   "inner flag excluded with config dash",
			target: new(excludedHostCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
		{
			name:   "overlapping flags in app without config support",
			target: new(overlapNestedMapCLI),
			opts:   spec.Options{},
		},
		{
			name:   "completion.model with completion disabled",
			target: new(overlapCompletionSectionCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps, DisableCompletion: true},
		},
		{
			name:   "completion.model without user subcommands",
			target: new(completionWithoutSubcommandsCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
		{
			name:   "non-root subcommand flag inside completion section beside its own subcommand",
			target: new(subcommandCompletionSectionCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
		{
			name:   "completion.model with renamed CompletionCommand",
			target: new(renamedCompletionCmdCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
		{
			name:   "untagged dotted flag inside subcommand section without matching flag",
			target: new(untaggedDottedInSectionCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
		{
			name:   "tagged outer beside untagged dotted inner",
			target: new(taggedOuterUntaggedInnerCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
		{
			name:   "flag alias matches subcommand name",
			target: new(flagAliasMatchesSubcommandCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
		{
			name:   "kebab config tag beside kebab subcommand under SnakeCase",
			target: new(snakeCaseKebabTagCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps, ConfigSettings: spec.ConfigSettings{KeyCase: spec.KeyCaseSnake}},
		},
		{
			name:   "flag named like a subcommand alias",
			target: new(flagSubcommandAliasCollisionCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
		{
			name:   "config dash excludes flag named like a subcommand",
			target: new(flagSubcommandExcludedCLI),
			opts:   spec.Options{ValidateConfigKeys: spec.ValidateConfigKeyOverlaps},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := buildSchema(test.target, "app", test.opts)

			assert.NoError(t, err)
		})
	}
}

func TestBuild_ConfigKeyOverlapKeyCase(t *testing.T) {
	t.Parallel()

	t.Run("kebab case accepted", func(t *testing.T) {
		t.Parallel()

		_, err := buildSchema(new(overlapKeyCaseCLI), "app", spec.Options{
			ValidateConfigKeys: spec.ValidateConfigKeyOverlaps,
			ConfigSettings:     spec.ConfigSettings{KeyCase: spec.KeyCaseKebab},
		})

		assert.NoError(t, err)
	})

	t.Run("snake case accepted", func(t *testing.T) {
		t.Parallel()

		_, err := buildSchema(new(overlapKeyCaseCLI), "app", spec.Options{
			ValidateConfigKeys: spec.ValidateConfigKeyOverlaps,
			ConfigSettings:     spec.ConfigSettings{KeyCase: spec.KeyCaseSnake},
		})

		assert.NoError(t, err)
	})

	t.Run("camel case rejected", func(t *testing.T) {
		t.Parallel()

		_, err := buildSchema(new(overlapKeyCaseCLI), "app", spec.Options{
			ValidateConfigKeys: spec.ValidateConfigKeyOverlaps,
			ConfigSettings:     spec.ConfigSettings{KeyCase: spec.KeyCaseCamel},
		})

		assert.Error(t, err)
		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, `command "app": flag --max-wait collides with flag --max: both read config key "maxWait"`, err.Error())
		assert.Equal(t, "ambiguous in config files", errlines.Note(err))
		assert.Equal(t, `use another config tag, or config:"-" to keep it out of config files`, errlines.Hint(err))
	})
}

func TestFeatureTag_UndeclaredReference(t *testing.T) {
	t.Parallel()

	var cli undeclaredFeatureCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `flag --force references undeclared feature "missing"`, err.Error())
	assert.Equal(t, `declare it in the root conga.Features container`, errlines.Hint(err))
}

func TestFeatureTag_ValueComparisonSyntaxRejected(t *testing.T) {
	t.Parallel()

	var cli featureValueCLI

	_, err := buildSchema(&cli, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct featureValueCLI field Mode: invalid feature tag syntax "parallel=3"`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestMatchFeature(t *testing.T) {
	t.Parallel()

	active := map[string]bool{
		"gentle-force": true,
		"preview":      true,
		"version":      true,
		"parallel":     true,
		"stage":        false,
		"disabled":     false,
	}

	t.Run("truthiness", func(t *testing.T) {
		t.Parallel()

		assert.True(t, spec.MatchFeature("gentle-force", active))
		assert.True(t, spec.MatchFeature("preview", active))
		assert.True(t, spec.MatchFeature("version", active))
		assert.False(t, spec.MatchFeature("disabled", active))
		assert.False(t, spec.MatchFeature("missing", active))
	})

	t.Run("integer levels", func(t *testing.T) {
		t.Parallel()

		// Integer features are on at any non-zero level and off at zero.
		assert.True(t, spec.MatchFeature("parallel", active))
		assert.False(t, spec.MatchFeature("stage", active))
	})

	t.Run("negation", func(t *testing.T) {
		t.Parallel()

		assert.True(t, spec.MatchFeature("!missing", active))
		assert.True(t, spec.MatchFeature("!disabled", active))
		assert.False(t, spec.MatchFeature("!preview", active))
	})

	t.Run("AND of multiple terms", func(t *testing.T) {
		t.Parallel()

		assert.True(t, spec.MatchFeature("gentle-force,preview,!disabled", active))
		assert.False(t, spec.MatchFeature("gentle-force,missing", active))
	})

	t.Run("empty expression", func(t *testing.T) {
		t.Parallel()

		assert.True(t, spec.MatchFeature("", active))
	})
}

func TestFeatureTag_InvalidSyntaxRejection(t *testing.T) {
	t.Parallel()

	invalidTags := []string{"=", "!", "foo=", "=bar", ",,", "foo!= ", " ! ", "foo,,bar"}

	for _, invalidTag := range invalidTags {
		t.Run(invalidTag, func(t *testing.T) {
			t.Parallel()

			err := spec.ValidateFeatureExpression(invalidTag)

			assert.True(t, spec.IsSchemaError(err))
			assert.Equal(t, `invalid feature tag syntax "`+invalidTag+`"`, err.Error())
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
		})
	}
}

type featureDisabledContainerCLI struct {
	Features mockFeatures[featureDeclSet]
}

type featureDisabledTagCLI struct {
	Verbose mockFlag[bool] `feature:"preview"`
}

func TestFeatures_DisabledWithoutEnableFeatures(t *testing.T) {
	t.Parallel()

	t.Run("Features container rejected", func(t *testing.T) {
		t.Parallel()

		var cli featureDisabledContainerCLI

		_, err := spec.Build(&cli, "app", spec.Options{ClassifyContainer: classifyTestContainer})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, "struct featureDisabledContainerCLI field Features: conga.Features declared on root command requires app.EnableFeatures()", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("feature struct tag rejected", func(t *testing.T) {
		t.Parallel()

		var cli featureDisabledTagCLI

		_, err := spec.Build(&cli, "app", spec.Options{ClassifyContainer: classifyTestContainer})

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, "struct featureDisabledTagCLI field Verbose: feature struct tag requires app.EnableFeatures()", err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})
}

type readsWhileParsingReader struct{}

type readsWhileParsingPlain struct{}

type readsWhileParsingCLI struct {
	Reader        mockFlag[readsWhileParsingReader]
	ReaderPointer mockFlag[*readsWhileParsingReader]
	ReaderSlice   mockFlag[[]readsWhileParsingReader]
	ReaderPtrs    mockFlag[[]*readsWhileParsingReader]
	ReaderMap     mockFlag[map[string]readsWhileParsingReader]
	ReaderMapPtrs mockFlag[map[string]*readsWhileParsingReader]
	PlainString   mockFlag[string]
	PlainStruct   mockFlag[readsWhileParsingPlain]
}

func TestFlag_ReadsWhileParsingDereferencesAtEveryLevel(t *testing.T) {
	t.Parallel()

	var cli readsWhileParsingCLI

	cmdSpec, err := spec.Build(&cli, "app", spec.Options{
		ClassifyContainer: classifyTestContainer,
		ReadsWhileParsing: func(targetType reflect.Type) bool {
			return targetType == reflect.TypeFor[readsWhileParsingReader]()
		},
	})

	assert.NoError(t, err)

	flags := make(map[string]*spec.Flag, len(cmdSpec.Flags))
	for _, flagSpec := range cmdSpec.Flags {
		flags[flagSpec.Name] = flagSpec
	}

	for _, name := range []string{"reader", "reader-pointer", "reader-slice", "reader-ptrs", "reader-map", "reader-map-ptrs"} {
		assertx.MapContainsKey(t, flags, name, name)
		flagSpec := flags[name]
		assert.True(t, flagSpec.ReadsWhileParsing, name)
	}

	for _, name := range []string{"plain-string", "plain-struct"} {
		assertx.MapContainsKey(t, flags, name, name)
		flagSpec := flags[name]
		assert.False(t, flagSpec.ReadsWhileParsing, name)
	}

	var bare readsWhileParsingCLI

	bareSpec, err := spec.Build(&bare, "app", spec.Options{ClassifyContainer: classifyTestContainer})

	assert.NoError(t, err)

	for _, flagSpec := range bareSpec.Flags {
		assert.False(t, flagSpec.ReadsWhileParsing, flagSpec.Name)
	}
}
