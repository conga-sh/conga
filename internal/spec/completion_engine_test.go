package spec_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/predict"
)

type SubcommandTestCLI struct {
	Deploy mockCmd[DeployCmd] `aliases:"d"            summary:"Deploy application"`
	Status mockCmd[StatusCmd] `summary:"Check status"`
	Secret mockCmd[SecretCmd] `hidden:"true"          summary:"Secret subcommand"`
}

type DeployCmd struct {
	Env mockFlag[string] `enum:"staging,production" help:"Target environment"`
}

func (d *DeployCmd) Run(ctx context.Context) error { return nil }

type StatusCmd struct {
	Details mockFlag[bool] `help:"Show details"`
}

func (s *StatusCmd) Run(ctx context.Context) error { return nil }

type SecretCmd struct {
	Key mockFlag[string] `help:"Secret key"`
}

func (s *SecretCmd) Run(ctx context.Context) error { return nil }

type FlagsTestCLI struct {
	Port    mockFlag[int]      `aliases:"p"       help:"Port number" short:"p"`
	Debug   mockFlag[bool]     `help:"Debug mode" negatable:"true"   short:"d"`
	Format  mockFlag[string]   `default:"json"    enum:"json,yaml"   help:"Output format"`
	Private mockFlag[string]   `help:"Internal"   hidden:"true"`
	Tags    mockFlag[[]string] `help:"Tags"`
	Verbose mockFlag[int]      `help:"Verbosity"  short:"v"`
}

type RegionFlags struct {
	Region mockFlag[string] `help:"Region"`
}

type EmbeddedFlagsCLI struct {
	RegionFlags
}

type NegatableImplicitLeafCLI struct {
	Force  mockFlag[bool]     `help:"Force"   negatable:"true"`
	DryRun mockFlag[bool]     `help:"Dry run"`
	File   mockReqArg[string] `help:"File"`
}

type NegatableImplicitRootCLI struct {
	Exec  mockCmd[NegatableImplicitLeafCLI] `implicit:"true" name:"run"`
	Build mockCmd[NegatableImplicitLeafCLI] `name:"build"`
}

type XorGroupCLI struct {
	JSON mockFlag[bool] `help:"Output JSON" xor:"format"`
	YAML mockFlag[bool] `help:"Output YAML" xor:"format"`
	Text mockFlag[bool] `help:"Output Text" xor:"format"`
	Port mockFlag[int]  `help:"Port"`
}

type OneOfGroupCLI struct {
	JSON mockFlag[bool] `help:"Output JSON" oneof:"format"`
	YAML mockFlag[bool] `help:"Output YAML" oneof:"format"`
	Text mockFlag[bool] `help:"Output Text" oneof:"format"`
	Port mockFlag[int]  `help:"Port"`
}

type EnvOneOfGroupCLI struct {
	JSON mockFlag[bool] `env:"CONGA_TEST_COMPLETION_JSON" help:"Output JSON" oneof:"format"`
	YAML mockFlag[bool] `help:"Output YAML"               oneof:"format"`
}

type ScopedGroupLeaf struct {
	JSON mockFlag[bool] `name:"json" oneof:"choice" xor:"transport"`
	YAML mockFlag[bool] `name:"yaml" oneof:"choice" xor:"transport"`
}

type ScopedGroupCLI struct {
	JSON mockFlag[bool]           `name:"root-json" oneof:"choice" xor:"transport"`
	YAML mockFlag[bool]           `name:"root-yaml" oneof:"choice" xor:"transport"`
	Sub  mockCmd[ScopedGroupLeaf] `name:"sub"`
}

type RepeatableFlagsCLI struct {
	Port    mockFlag[int]      `help:"Port"`
	Tag     mockFlag[[]string] `help:"Tags"`
	Verbose mockCounter        `help:"Verbosity"`
}

type FlagValueCLI struct {
	Format mockFlag[string]   `enum:"json,yaml,xml" help:"Output format"`
	Config mockFlag[string]   `help:"Config file"   predictor:"file:*.json,*.yaml"`
	OutDir mockFlag[string]   `help:"Output dir"    predictor:"dir"`
	Quiet  mockFlag[string]   `help:"Quiet"         predictor:"none"`
	Custom mockFlag[string]   `help:"Custom"        predictor:"custom-branches"`
	Tags   mockFlag[[]string] `enum:"api,cli,docs"  help:"Tags"`
	ShortF mockFlag[string]   `enum:"json,yaml"     help:"Short format"            short:"f"`
	Plain  mockFlag[string]   `help:"Plain string"`
}

// flagValueOptions registers FlagValueCLI's custom predictor so schema build
// accepts the predictor:"custom-branches" tag.
func flagValueOptions() spec.Options {
	return spec.Options{
		RegisteredPredictors: map[string]predict.Predictor{"custom-branches": predict.Values("main")},
	}
}

type PositionalArgsCLI struct {
	Environment mockArg[string]   `enum:"staging,production" help:"Target environment"`
	Directory   mockArg[string]   `help:"Target directory"   predictor:"dir"`
	ExtraFiles  mockArg[[]string] `help:"Extra files"        predictor:"file:*.go"`
}

type PredictableDomainCLI struct {
	Branch   mockFlag[customBranchType]   `help:"Target branch"`
	Branches mockFlag[[]customBranchType] `help:"Branch list"`
	Override mockFlag[customBranchType]   `help:"Override predictor" predictor:"none"`
	PosArg   mockArg[customBranchType]    `help:"Positional branch"`
}

// customTaggedPredictable demonstrates that declared custom field tags reach
// the TagAwarePredictable hook when the field is completed.
type customTaggedPredictable string

// Predict returns tag-dependent candidates: "tagged" when the field declares customcap.
func (c customTaggedPredictable) Predict(tags spec.FieldTags) predict.Predictor {
	if tags.Bool("customcap") {
		return predict.Values("tagged")
	}

	return predict.Values("plain")
}

// TagSpecs registers the customcap tag accepted by customTaggedPredictable.
func (c customTaggedPredictable) TagSpecs() []spec.TagSpec {
	return []spec.TagSpec{{Name: "customcap", Kind: spec.TagKindBool}}
}

type TaggedPredictableCLI struct {
	Mode mockFlag[customTaggedPredictable] `customcap:"true"     help:"Tag-driven mode"`
	Bare mockFlag[customTaggedPredictable] `help:"Untagged mode"`
}

type PredictableDualFormCLI struct {
	Plain  mockFlag[customBranchType]        `help:"Parameterless form"`
	Tagged mockFlag[customTaggedPredictable] `customcap:"true"          help:"Tag-aware form"`
}

type FileTagDomainCLI struct {
	Tool     mockFlag[conga.File] `executable:"true"      help:"Converter binary"`
	Hooks    mockFlag[conga.File] `help:"Hook scripts"    symlink:"true"`
	Plain    mockFlag[conga.File] `help:"Plain file"`
	Manifest mockFlag[conga.File] `glob:"*.yaml,Makefile" help:"Manifest file"`
	Override mockFlag[conga.File] `executable:"true"      help:"Override"         predictor:"dir"`
}

type FilteringDomainCLI struct {
	ComposeFile mockFlag[customComposeFileType] `help:"Compose file"`
	RepoDir     mockFlag[customRepoDirType]     `help:"Repo dir"`
	DataPath    mockFlag[customDatasetPathType] `help:"Dataset path"`
	ExecBinary  mockFlag[string]                `help:"Exec binary"  predictor:"exec"`
	SymlinkPath mockFlag[string]                `help:"Symlink"      predictor:"symlink"`
}

type DeprecatedCLI struct {
	Legacy mockFlag[string] `deprecated:"use --modern instead" help:"Legacy flag"`
	Modern mockFlag[string] `help:"Modern flag"`
	Old    mockCmd[OldCmd]  `deprecated:"use new instead"      summary:"Old command"`
	New    mockCmd[NewCmd]  `summary:"New command"`
}

type OldCmd struct {
	Value mockArg[string] `help:"Old value"`
}

func (o *OldCmd) Run(ctx context.Context) error { return nil }

type NewCmd struct {
	Value mockArg[string] `help:"New value"`
}

func (n *NewCmd) Run(ctx context.Context) error { return nil }

type DeprecatedSectionCLI struct {
	Legacy mockCmd[LegacyCmd] `deprecated:"removed"     section:"legacy" summary:"Legacy command"`
	Modern mockCmd[ModernCmd] `summary:"Modern command"`
}

type LegacyCmd struct{}

func (l *LegacyCmd) Run(ctx context.Context) error { return nil }

type ModernCmd struct{}

func (m *ModernCmd) Run(ctx context.Context) error { return nil }

func TestCompletion_Subcommands(t *testing.T) {
	t.Parallel()

	t.Run("suggests all non-hidden subcommands on empty input", func(t *testing.T) {
		t.Parallel()

		var cli SubcommandTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{""}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"deploy", "d", "status"}, values)
	})

	t.Run("filters subcommands by prefix", func(t *testing.T) {
		t.Parallel()

		var cli SubcommandTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"dep"}, spec.CompleteOptions{})

		assertx.Len(t, invoked.Items, 1)
		assert.Equal(t, "deploy", invoked.Items[0].Value)
		assert.Equal(t, "Deploy application", invoked.Items[0].Description)
	})

	t.Run("completes flags inside routed subcommand", func(t *testing.T) {
		t.Parallel()

		var cli SubcommandTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"deploy", "--"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--env", "--help", "--why"}, values)
	})
}

func TestCompletion_BareSpaceFlagSuppression(t *testing.T) {
	t.Parallel()

	t.Run("command without subcommands or arguments keeps flags at a bare space", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{""}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--port", "--p", "--debug", "--no-debug", "--format", "--tags", "--verbose", "--help", "--version", "--why", "--completion", "-p", "-d", "-v"}, values)
	})
}

func TestCompletion_BareSpaceFlagsSideband(t *testing.T) {
	var cli SubcommandTestCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
	assert.NoError(t, err)

	cmdSpec.CompletionEnvPrefix = "APP_"

	t.Setenv("APP_COMPLETION_BARE_SPACE_FLAGS", "1")

	invoked := spec.Complete(cmdSpec, []string{""}, spec.CompleteOptions{})

	values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
	assert.Equal(t, []string{"deploy", "d", "status", "--help", "--version", "--why"}, values)
}

func TestCompletion_FlagNames(t *testing.T) {
	t.Parallel()

	t.Run("completes long, short, alias, and negatable flags", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--port", "--p", "--debug", "--no-debug", "--format", "--tags", "--verbose", "--help", "--version", "--why", "--completion"}, values)
	})

	t.Run("filters flags matching prefix", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--no"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--no-debug"}, values)
	})

	t.Run("completes a flag declared in an embedded struct", func(t *testing.T) {
		t.Parallel()

		var cli EmbeddedFlagsCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--reg"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--region"}, values)
	})

	t.Run("completes short flags with dash prefix", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"-"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--port", "--p", "--debug", "--no-debug", "--format", "--tags", "--verbose", "--help", "--version", "--why", "--completion", "-p", "-d", "-v"}, values)
	})
}

// TestCompletion_BuiltinShortFlags verifies that the runes assigned to the
// built-in --help/--version flags through app.HelpShortFlag/app.VersionShortFlag join
// the shorthand candidates, matching the runes the binder parses.
func TestCompletion_BuiltinShortFlags(t *testing.T) {
	t.Parallel()

	t.Run("configured built-in runes are offered", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{HelpShort: 'h', VersionShort: 'V'})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"-"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--port", "--p", "--debug", "--no-debug", "--format", "--tags", "--verbose", "--help", "--version", "--why", "--completion", "-p", "-d", "-v", "-h", "-V"}, values)
	})

	t.Run("unassigned built-in runes stay absent", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"-"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--port", "--p", "--debug", "--no-debug", "--format", "--tags", "--verbose", "--help", "--version", "--why", "--completion", "-p", "-d", "-v"}, values)
	})

	t.Run("built-in shorthand is not offered for a longhand prefix", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{HelpShort: 'h', VersionShort: 'V'})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--port", "--p", "--debug", "--no-debug", "--format", "--tags", "--verbose", "--help", "--version", "--why", "--completion"}, values)
	})
}

func TestCompletion_AliasCandidatesAreMarked(t *testing.T) {
	t.Parallel()

	t.Run("subcommand alias", func(t *testing.T) {
		t.Parallel()

		var cli SubcommandTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{""}, spec.CompleteOptions{})

		aliasItem, found := findItem(invoked.Items, "d")
		assert.True(t, found, "completion item %q not found", "d")
		assert.True(t, aliasItem.Alias)

		commandItem, found := findItem(invoked.Items, "deploy")
		assert.True(t, found, "completion item %q not found", "deploy")
		assert.False(t, commandItem.Alias)
	})

	t.Run("flag alias and negation", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--"}, spec.CompleteOptions{})

		aliasItem, found := findItem(invoked.Items, "--p")
		assert.True(t, found, "completion item %q not found", "--p")
		assert.True(t, aliasItem.Alias)

		portItem, found := findItem(invoked.Items, "--port")
		assert.True(t, found, "completion item %q not found", "--port")
		assert.False(t, portItem.Alias)

		negationItem, found := findItem(invoked.Items, "--no-debug")
		assert.True(t, found, "completion item %q not found", "--no-debug")
		assert.False(t, negationItem.Alias)
	})
}

func TestCompletion_NegationGuard(t *testing.T) {
	t.Parallel()

	t.Run("no-prefixed token does not consume non-negatable flags", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		// Verbose is a value-taking int flag without the negatable tag: the
		// --no-verbose token must be ignored entirely, leaving --verbose
		// available for later completion.
		invoked := spec.Complete(cmdSpec, []string{"--no-verbose", "--"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "--verbose")
		assert.SliceContains(t, values, "--no-debug")
	})

	t.Run("negated token consumes its negatable bool flag", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--no-debug", "--"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.NotSliceContains(t, values, "--debug")
		assert.NotSliceContains(t, values, "--no-debug")
		assert.SliceContains(t, values, "--verbose")
	})

	t.Run("negated token consumes a negatable bool on an unentered implicit command", func(t *testing.T) {
		t.Parallel()

		var cli NegatableImplicitRootCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--no-force", "--"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.NotSliceContains(t, values, "--force")
		assert.NotSliceContains(t, values, "--no-force")
		assert.SliceContains(t, values, "--dry-run")
	})
}

func TestCompletion_ShortClusterBindsResolvedPrefix(t *testing.T) {
	t.Parallel()

	var cli FlagsTestCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
	assert.NoError(t, err)

	// -dz: d (debug) resolves and z is undeclared. The tolerant walk binds the
	// resolved prefix before the unresolved rune, so debug counts as consumed.
	invoked := spec.Complete(cmdSpec, []string{"-dz", "--"}, spec.CompleteOptions{})

	values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

	assert.NotSliceContains(t, values, "--debug")
	assert.NotSliceContains(t, values, "--no-debug")
	assert.SliceContains(t, values, "--verbose")
}

func TestCompletion_WhyFormats(t *testing.T) {
	t.Parallel()

	t.Run("json disabled offers the plain flag", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--why"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--why"}, values)
	})

	t.Run("json disabled offers nothing for the attached flag", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--why="}, spec.CompleteOptions{})

		assert.Zero(t, invoked.Items)
		assert.Equal(t, "", invoked.Usage)
	})

	t.Run("json enabled replaces the plain flag with format candidates", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{WhyJSONEnabled: true})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--why"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--why=text", "--why=json"}, values)
		assert.Equal(t, "Show resolved values and where they came from", invoked.Items[0].Description)
	})

	t.Run("json enabled offers both formats for the attached flag", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{WhyJSONEnabled: true})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--why="}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--why=text", "--why=json"}, values)
	})

	t.Run("json enabled filters formats by value prefix", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{WhyJSONEnabled: true})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--why=j"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--why=json"}, values)
	})

	t.Run("synthesized subcommand inherits root formats for flag names", func(t *testing.T) {
		t.Parallel()

		var cli BuiltinTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{WhyJSONEnabled: true})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"completion", "--why"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--why=text", "--why=json"}, values)
	})

	t.Run("synthesized subcommand inherits root formats for attached values", func(t *testing.T) {
		t.Parallel()

		var cli BuiltinTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{WhyJSONEnabled: true})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"completion", "--why="}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--why=text", "--why=json"}, values)
	})

	t.Run("disabled why hides the flag from synthesized subcommand names", func(t *testing.T) {
		t.Parallel()

		var cli BuiltinTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{DisableWhy: true})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"completion", "--"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--help"}, values)
	})

	t.Run("disabled why yields no attached value candidates on synthesized subcommand", func(t *testing.T) {
		t.Parallel()

		var cli BuiltinTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{DisableWhy: true})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"completion", "--why="}, spec.CompleteOptions{})

		assert.Zero(t, invoked.Items)
		assert.Equal(t, "", invoked.Usage)
	})
}

func TestCompletion_OneOfSuppression(t *testing.T) {
	t.Parallel()

	t.Run("shows all oneof options before selection", func(t *testing.T) {
		t.Parallel()

		var cli OneOfGroupCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--json", "--yaml", "--text", "--port", "--help", "--version", "--why", "--completion"}, values)
	})

	t.Run("suppresses conflicting oneof flags when one is supplied", func(t *testing.T) {
		t.Parallel()

		var cli OneOfGroupCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--json", "--"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--port", "--help", "--version", "--why", "--completion"}, values)
	})
}

func TestCompletion_EnvSatisfiedOneOfDoesNotSuppress(t *testing.T) {
	t.Setenv("CONGA_TEST_COMPLETION_JSON", "true")

	var cli EnvOneOfGroupCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)

	invoked := spec.Complete(cmdSpec, []string{"--"}, spec.CompleteOptions{})

	values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
	assert.Equal(t, []string{"--json", "--yaml", "--help", "--version", "--why", "--completion"}, values)
}

func TestCompletion_GroupsScopedPerCommand(t *testing.T) {
	t.Parallel()

	var cli ScopedGroupCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
	assert.NoError(t, err)

	t.Run("root member leaves leaf group candidates visible", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--root-json", "sub", "--"}, spec.CompleteOptions{})
		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "--json")
		assert.SliceContains(t, values, "--yaml")
		assert.NotSliceContains(t, values, "--root-yaml")
	})

	t.Run("leaf member leaves root group candidates visible", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"sub", "--json", "--"}, spec.CompleteOptions{})
		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "--root-json")
		assert.SliceContains(t, values, "--root-yaml")
		assert.NotSliceContains(t, values, "--yaml")
	})
}

func TestCompletion_XorSuppression(t *testing.T) {
	t.Parallel()

	t.Run("shows all XOR options before selection", func(t *testing.T) {
		t.Parallel()

		var cli XorGroupCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--json", "--yaml", "--text", "--port", "--help", "--version", "--why", "--completion"}, values)
	})

	t.Run("suppresses conflicting XOR flags when one is supplied", func(t *testing.T) {
		t.Parallel()

		var cli XorGroupCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--json", "--"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--port", "--help", "--version", "--why", "--completion"}, values)
	})
}

func TestCompletion_NonRepeatableSuppression(t *testing.T) {
	t.Parallel()

	t.Run("suppresses scalar flag but preserves slice and counter flags", func(t *testing.T) {
		t.Parallel()

		var cli RepeatableFlagsCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--port", "8080", "--tag", "api", "--verbose", "--"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--tag", "--verbose", "--help", "--version", "--why", "--completion"}, values)
	})
}

func TestCompletion_CounterAttachedValue(t *testing.T) {
	t.Parallel()

	t.Run("long counter offers no value and no usage line", func(t *testing.T) {
		t.Parallel()

		var cli RepeatableFlagsCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--verbose="}, spec.CompleteOptions{})

		assert.Zero(t, invoked.Items)
		assert.Equal(t, "", invoked.Usage)
	})

	t.Run("short counter offers no value and no usage line", func(t *testing.T) {
		t.Parallel()

		var cli analysisCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"-v="}, spec.CompleteOptions{})

		assert.Zero(t, invoked.Items)
		assert.Equal(t, "", invoked.Usage)
	})

	t.Run("value flag keeps its usage line", func(t *testing.T) {
		t.Parallel()

		var cli RepeatableFlagsCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--port="}, spec.CompleteOptions{})

		assert.Zero(t, invoked.Items)
		assert.Equal(t, "Port", invoked.Usage)
	})
}

func TestCompletion_NegatedBoolAttachedValue(t *testing.T) {
	t.Parallel()

	t.Run("negated bool offers no value and no usage line", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--no-debug="}, spec.CompleteOptions{})

		assert.Zero(t, invoked.Items)
		assert.Equal(t, "", invoked.Usage)
	})

	t.Run("positive bool offers true and false", func(t *testing.T) {
		t.Parallel()

		var cli FlagsTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--debug="}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--debug=true", "--debug=false"}, values)
		assert.Equal(t, "Debug mode", invoked.Usage)
	})
}

func TestCompletion_DeprecatedFiltering(t *testing.T) {
	t.Parallel()

	t.Run("excludes deprecated flags from flag name suggestions", func(t *testing.T) {
		t.Parallel()

		var cli DeprecatedCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--modern", "--help", "--version", "--why"}, values)
	})

	t.Run("excludes deprecated subcommands from suggestions", func(t *testing.T) {
		t.Parallel()

		var cli DeprecatedCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{""}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"new"}, values)
	})

	t.Run("deprecated sectioned subcommand does not skew sibling tags", func(t *testing.T) {
		t.Parallel()

		var cli DeprecatedSectionCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{""}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"modern"}, values)

		for _, item := range invoked.Items {
			if item.Value == "modern" {
				assert.Equal(t, "commands", item.Tag)
			}
		}
	})
}

func TestCompletion_FlagValues(t *testing.T) {
	t.Parallel()

	t.Run("completes enum values after separate flag", func(t *testing.T) {
		t.Parallel()

		var cli FlagValueCLI

		cmdSpec, err := buildSchema(&cli, "app", flagValueOptions())
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--format", ""}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"json", "yaml", "xml"}, values)
	})

	t.Run("completes attached enum values with prefix", func(t *testing.T) {
		t.Parallel()

		var cli FlagValueCLI

		cmdSpec, err := buildSchema(&cli, "app", flagValueOptions())
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--format=y"}, spec.CompleteOptions{})

		assertx.Len(t, invoked.Items, 1)
		assert.Equal(t, "--format=yaml", invoked.Items[0].Value)
	})

	t.Run("completes short attached enum values with prefix", func(t *testing.T) {
		t.Parallel()

		var cli FlagValueCLI

		cmdSpec, err := buildSchema(&cli, "app", flagValueOptions())
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"-f=j"}, spec.CompleteOptions{})

		assertx.Len(t, invoked.Items, 1)
		assert.Equal(t, "-f=json", invoked.Items[0].Value)
	})

	t.Run("accesses multi-value flag slices in CompletionContext", func(t *testing.T) {
		t.Parallel()

		var cli FlagValueCLI

		var recordedTags []string

		customAction := predict.Callback(func(c predict.Context) predict.Predictor {
			recordedTags = c.FlagValues("tags")

			return predict.Values("done")
		})

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{
			RegisteredPredictors: map[string]predict.Predictor{"custom-branches": customAction},
		})
		assert.NoError(t, err)

		_ = spec.Complete(cmdSpec, []string{"--tags", "api", "--tags", "cli", "--custom", ""}, spec.CompleteOptions{
			RegisteredPredictors: map[string]predict.Predictor{"custom-branches": customAction},
		})

		assert.Equal(t, []string{"api", "cli"}, recordedTags)
	})

	t.Run("accesses short flags and aliases in CompletionContext", func(t *testing.T) {
		t.Parallel()

		type AliasCLI struct {
			Env    mockFlag[string] `aliases:"environment,target-env" help:"Env"             short:"e"`
			Custom mockFlag[string] `help:"Custom"                    predictor:"custom-act"`
		}

		var cli AliasCLI

		var (
			envByCanonical string
			envByAlias     string
			envByShort     string
			hasShort       bool
			hasAlias       bool
		)

		customAction := predict.Callback(func(c predict.Context) predict.Predictor {
			envByCanonical = c.FlagValue("env", "")
			envByAlias = c.FlagValue("target-env", "")
			envByShort = c.FlagValue("e", "")
			hasShort = c.HasFlag("e")
			hasAlias = c.HasFlag("environment")

			return predict.Values("ok")
		})

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{
			RegisteredPredictors: map[string]predict.Predictor{"custom-act": customAction},
		})
		assert.NoError(t, err)

		_ = spec.Complete(cmdSpec, []string{"-e", "staging", "--custom", ""}, spec.CompleteOptions{
			RegisteredPredictors: map[string]predict.Predictor{"custom-act": customAction},
		})

		assert.Equal(t, "staging", envByCanonical)
		assert.Equal(t, "staging", envByAlias)
		assert.Equal(t, "staging", envByShort)
		assert.True(t, hasShort)
		assert.True(t, hasAlias)
	})

	t.Run("completes built-in file filter directive", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "config.json"), []byte("{}"), 0600))
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.yaml"), []byte("name: app"), 0600))
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "readme.md"), []byte("# Readme"), 0600))

		var cli FlagValueCLI

		cmdSpec, err := buildSchema(&cli, "app", flagValueOptions())
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--config", ""}, spec.CompleteOptions{Dir: tmpDir})

		assert.True(t, invoked.Directive.Has(predict.DirectiveNoFileCompletion))

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "config.json")
		assert.SliceContains(t, values, "app.yaml")
		assert.NotSliceContains(t, values, "readme.md")
	})

	t.Run("completes built-in directory directive", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "output-build"), 0755))
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "file.txt"), []byte("data"), 0600))

		var cli FlagValueCLI

		cmdSpec, err := buildSchema(&cli, "app", flagValueOptions())
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--out-dir", ""}, spec.CompleteOptions{Dir: tmpDir})

		assert.True(t, invoked.Directive.Has(predict.DirectiveNoSpace))

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "output-build/")
		assert.NotSliceContains(t, values, "file.txt")
	})

	t.Run("completes built-in none directive", func(t *testing.T) {
		t.Parallel()

		var cli FlagValueCLI

		cmdSpec, err := buildSchema(&cli, "app", flagValueOptions())
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--quiet", ""}, spec.CompleteOptions{})

		assert.Equal(t, predict.DirectiveNoFileCompletion, invoked.Directive)
		assert.Zero(t, invoked.Items)
	})

	t.Run("unannotated flag defaults to none without file completion", func(t *testing.T) {
		t.Parallel()

		var cli FlagValueCLI

		cmdSpec, err := buildSchema(&cli, "app", flagValueOptions())
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--plain", ""}, spec.CompleteOptions{})

		assert.Equal(t, predict.DirectiveNoFileCompletion, invoked.Directive)
		assert.Zero(t, invoked.Items)
	})

	t.Run("invokes custom dynamic predictor with context", func(t *testing.T) {
		t.Parallel()

		var cli FlagValueCLI

		customAction := predict.Callback(func(c predict.Context) predict.Predictor {
			return predict.Values("main", "feature-"+c.FlagValue("format", "default"))
		})

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{
			RegisteredPredictors: map[string]predict.Predictor{"custom-branches": customAction},
		})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--format", "json", "--custom", ""}, spec.CompleteOptions{
			RegisteredPredictors: map[string]predict.Predictor{"custom-branches": customAction},
		})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"main", "feature-json"}, values)
	})

	t.Run("incrementally completes comma-separated slice flag values", func(t *testing.T) {
		t.Parallel()

		var cli FlagValueCLI

		cmdSpec, err := buildSchema(&cli, "app", flagValueOptions())
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--tags", "api,"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"api,cli", "api,docs"}, values)
		assert.False(t, invoked.Directive.Has(predict.DirectiveNoSpace))
	})

	t.Run("deduplicates repeated slice flag invocations", func(t *testing.T) {
		t.Parallel()

		var cli FlagValueCLI

		cmdSpec, err := buildSchema(&cli, "app", flagValueOptions())
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--tags", "api", "--tags", ""}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"cli", "docs"}, values)
	})
}

func TestCompletion_PositionalArguments(t *testing.T) {
	t.Parallel()

	t.Run("completes first positional argument from enum", func(t *testing.T) {
		t.Parallel()

		var cli PositionalArgsCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{""}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"staging", "production"}, values)
	})

	t.Run("completes second positional argument with directory predictor", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "target-dir"), 0755))

		var cli PositionalArgsCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"staging", ""}, spec.CompleteOptions{Dir: tmpDir})

		assert.True(t, invoked.Directive.Has(predict.DirectiveNoSpace))

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "target-dir/")
	})

	t.Run("completes variadic trailing slice positional arguments", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "extra1.go"), []byte("package main"), 0600))
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "extra2.go"), []byte("package main"), 0600))
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "data.txt"), []byte("data"), 0600))

		var cli PositionalArgsCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"staging", "/tmp", "extra1.go", ""}, spec.CompleteOptions{Dir: tmpDir})

		assert.True(t, invoked.Directive.Has(predict.DirectiveNoFileCompletion))

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "extra1.go")
		assert.SliceContains(t, values, "extra2.go")
		assert.NotSliceContains(t, values, "data.txt")
	})

	t.Run("completes unconstrained positional argument with active help hint", func(t *testing.T) {
		t.Parallel()

		type FreeArgCLI struct {
			Env     mockFlag[string] `help:"Environment"            short:"e"`
			Service mockArg[string]  `help:"Service name to deploy"`
		}

		var cli FreeArgCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{""}, spec.CompleteOptions{})

		assert.Equal(t, "<service>: Service name to deploy", invoked.Usage)
		assert.Zero(t, invoked.Items)
	})

	t.Run("completes subcommand positional argument evaluating both root and subcommand flags", func(t *testing.T) {
		t.Parallel()

		type SubCmd struct {
			Namespace mockFlag[string] `default:"backend" help:"Namespace" short:"n"`
			Target    mockArg[string]  `help:"Target pod" predictor:"pods"`
		}

		type RootCLI struct {
			Profile mockFlag[string] `default:"staging"      help:"Profile" short:"p"`
			Exec    mockCmd[SubCmd]  `summary:"Exec command"`
		}

		podRegistry := map[string]map[string][]string{
			"production": {
				"frontend": {"web-prod-1", "web-prod-2"},
				"backend":  {"api-prod-8a", "auth-prod-7c"},
				"database": {"pg-primary-0", "redis-prod-node-1"},
			},
			"staging": {
				"frontend": {"web-stage-1", "web-stage-2"},
				"backend":  {"api-stage-alpha", "auth-stage-beta"},
				"database": {"pg-stage-0", "redis-stage-0"},
			},
		}

		opts := spec.CompleteOptions{
			RegisteredPredictors: map[string]predict.Predictor{
				"pods": predict.Callback(func(c predict.Context) predict.Predictor {
					prof := c.FlagValue("profile", "staging")
					ns := c.FlagValue("namespace", "backend")

					if nsMap, ok := podRegistry[prof]; ok {
						if pods, ok := nsMap[ns]; ok {
							return predict.Values(pods...)
						}
					}

					return predict.None()
				}),
			},
		}

		var cli RootCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{
			RegisteredPredictors: opts.RegisteredPredictors,
		})
		assert.NoError(t, err)

		// Default flags (staging + backend)
		invoked := spec.Complete(cmdSpec, []string{"exec", ""}, opts)

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "api-stage-alpha")
		assert.SliceContains(t, values, "auth-stage-beta")
		assert.NotSliceContains(t, values, "api-prod-8a")

		// Overridden subcommand flag (--namespace frontend)
		invoked = spec.Complete(cmdSpec, []string{"exec", "--namespace", "frontend", ""}, opts)

		values = slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "web-stage-1")
		assert.SliceContains(t, values, "web-stage-2")
		assert.NotSliceContains(t, values, "api-stage-alpha")

		// Overridden root flag before subcommand (--profile production)
		invoked = spec.Complete(cmdSpec, []string{"--profile", "production", "exec", ""}, opts)

		values = slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "api-prod-8a")
		assert.SliceContains(t, values, "auth-prod-7c")
		assert.NotSliceContains(t, values, "api-stage-alpha")

		// Overridden root and subcommand flags together
		invoked = spec.Complete(cmdSpec, []string{"exec", "--namespace", "database", "--profile", "production", ""}, opts)

		values = slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "pg-primary-0")
		assert.SliceContains(t, values, "redis-prod-node-1")
		assert.NotSliceContains(t, values, "pg-stage-0")
	})
}

func TestCompletion_PredictableDomainTypes(t *testing.T) {
	t.Parallel()

	var cli PredictableDomainCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
	assert.NoError(t, err)

	t.Run("flag with Predictable type completes candidates", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--branch", ""}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"main", "feature/login", "bugfix/123"}, values)
	})

	t.Run("slice flag with Predictable type completes comma-separated candidates", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--branches", "main,"}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"main,feature/login", "main,bugfix/123"}, values)
	})

	t.Run("explicit predictor tag overrides Predictable interface", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--override", ""}, spec.CompleteOptions{})

		assert.Equal(t, predict.DirectiveNoFileCompletion, invoked.Directive)
		assert.Zero(t, invoked.Items)
	})

	t.Run("positional argument with Predictable type completes candidates", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{""}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "main")
		assert.SliceContains(t, values, "feature/login")
	})
}

// TestCompletion_FileCapabilityTagsTailorPredictor verifies that File fields
// complete according to their declared capability tags: executables for
// executable fields, symlinks for symlink fields, glob-filtered file paths
// for glob fields, and file paths otherwise, with explicit predictor tags
// keeping precedence.
func TestCompletion_FileCapabilityTagsTailorPredictor(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "tool.sh"), []byte("#!/bin/sh\n"), 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "plain.txt"), []byte("x"), 0o644))
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "deploy.yaml"), []byte("x"), 0o644))
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "Makefile"), []byte("all:"), 0o644))
	assert.NoError(t, os.Symlink("plain.txt", filepath.Join(tmpDir, "link.txt")))
	assert.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "subdir"), 0o755))

	var cli FileTagDomainCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
	assert.NoError(t, err)

	dirPrefix := tmpDir + "/"

	t.Run("executable tag completes executables", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--tool", dirPrefix}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, dirPrefix+"tool.sh")
		assert.NotSliceContains(t, values, dirPrefix+"plain.txt")
	})

	t.Run("symlink tag completes symlinks", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--hooks", dirPrefix}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, dirPrefix+"link.txt")
		assert.NotSliceContains(t, values, dirPrefix+"plain.txt")
	})

	t.Run("plain file tag completes files", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--plain", dirPrefix}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, dirPrefix+"plain.txt")
	})

	t.Run("glob tag filters file candidates and keeps directories", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--manifest", dirPrefix}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, dirPrefix+"deploy.yaml")
		assert.SliceContains(t, values, dirPrefix+"Makefile")
		assert.SliceContains(t, values, dirPrefix+"subdir/", "directories must be kept for traversal")
		assert.NotSliceContains(t, values, dirPrefix+"plain.txt")
		assert.NotSliceContains(t, values, dirPrefix+"tool.sh")
		assert.NotSliceContains(t, values, dirPrefix+"link.txt")
	})

	t.Run("explicit predictor tag keeps precedence over capability tags", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--override", dirPrefix}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, dirPrefix+"subdir/")
		assert.NotSliceContains(t, values, dirPrefix+"tool.sh")
	})
}

// TestCompletion_TaggedPredictableReceivesFieldTags verifies that declared
// custom field tags reach the TagAwarePredictable hook when the field is
// completed, so custom types can tailor completion to their registered
// capabilities.
func TestCompletion_TaggedPredictableReceivesFieldTags(t *testing.T) {
	t.Parallel()

	var cli TaggedPredictableCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
	assert.NoError(t, err)

	t.Run("field declaring the custom tag receives it", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--mode", ""}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"tagged"}, values)
	})

	t.Run("field without the tag receives empty tags", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--bare", ""}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"plain"}, values)
	})
}

// TestCompletion_PredictableDualForms verifies that the engine honors both
// Predictable hook shapes in one schema: the parameterless conga.Predictable
// form and the tags-tailored conga.TagAwarePredictable form.
func TestCompletion_PredictableDualForms(t *testing.T) {
	t.Parallel()

	var cli PredictableDualFormCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
	assert.NoError(t, err)

	t.Run("parameterless Predictable form completes candidates", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--plain", ""}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"main", "feature/login", "bugfix/123"}, values)
	})

	t.Run("tag-aware TagAwarePredictable form completes candidates", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--tagged", ""}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"tagged"}, values)
	})
}

func TestCompletion_FilteringInterfacesAndBuiltinPredictors(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "compose.yaml"), []byte("services: {}"), 0600))
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "other.txt"), []byte("txt"), 0600))
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "table.csv"), []byte("a,b"), 0600))

	gitDir := filepath.Join(tmpDir, "myrepo")
	assert.NoError(t, os.MkdirAll(filepath.Join(gitDir, ".git"), 0755))

	assert.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "plaindir"), 0755))

	assert.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "dataset"), 0755))

	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "runner.sh"), []byte("#!/bin/sh\n"), 0755))

	if err := os.Symlink(filepath.Join(tmpDir, "compose.yaml"), filepath.Join(tmpDir, "link.yaml")); err != nil {
		t.Skip("symlinks not supported")
	}

	if err := os.Symlink(gitDir, filepath.Join(tmpDir, "repo-link")); err != nil {
		t.Skip("symlinks not supported")
	}

	var cli FilteringDomainCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
	assert.NoError(t, err)

	opts := spec.CompleteOptions{
		Dir: tmpDir,
	}

	t.Run("FileFilterable completes matching files and keeps directories", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--compose-file", ""}, opts)

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "compose.yaml")
		assert.SliceContains(t, values, "myrepo/")
		assert.NotSliceContains(t, values, "other.txt")
	})

	t.Run("DirFilterable completes matching directories only", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--repo-dir", ""}, opts)

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "myrepo/")
		assert.SliceContains(t, values, "repo-link/", "symlinked directories must be followed")
		assert.NotSliceContains(t, values, "plaindir/")
		assert.NotSliceContains(t, values, "compose.yaml")
		assert.True(t, invoked.Directive.Has(predict.DirectiveNoFileCompletion))
		assert.True(t, invoked.Directive.Has(predict.DirectiveNoSpace))
	})

	t.Run("PathFilterable completes evaluated files and directories", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--data-path", ""}, opts)

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "table.csv")
		assert.SliceContains(t, values, "dataset/")
		assert.NotSliceContains(t, values, "plaindir/")
		assert.NotSliceContains(t, values, "compose.yaml")
	})

	t.Run("predictor:symlink completes symlinks", func(t *testing.T) {
		t.Parallel()

		invoked := spec.Complete(cmdSpec, []string{"--symlink-path", ""}, opts)

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "link.yaml")
		assert.NotSliceContains(t, values, "other.txt")
	})

	t.Run("built-in predictors cannot be shadowed by registered predictors", func(t *testing.T) {
		t.Parallel()

		optsWithShadow := spec.CompleteOptions{
			Dir: tmpDir,
			RegisteredPredictors: map[string]predict.Predictor{
				"dir":     predict.Values("shadowed_dir"),
				"symlink": predict.Values("shadowed_symlink"),
			},
		}

		invoked := spec.Complete(cmdSpec, []string{"--repo-dir", ""}, optsWithShadow)

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.NotSliceContains(t, values, "shadowed_dir")
		assert.SliceContains(t, values, "myrepo/")
	})
}

func TestCompletion_FilteringInterfacesAndBuiltinPredictors_Sequential(t *testing.T) {
	t.Run("predictor:exec completes executables from PATH", func(t *testing.T) {
		tmpDir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "runner.sh"), []byte("#!/bin/sh\n"), 0755))
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "other.txt"), []byte("txt"), 0600))
		t.Setenv("PATH", tmpDir)

		var cli FilteringDomainCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--exec-binary", ""}, spec.CompleteOptions{})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"runner.sh"}, values)
	})
}

type customBranchType string

func (c customBranchType) Predict() predict.Predictor {
	return predict.Values("main", "feature/login", "bugfix/123")
}

type customComposeFileType string

func (c *customComposeFileType) MatchFile(path string, entry os.DirEntry) bool {
	return strings.HasPrefix(entry.Name(), "compose") && strings.HasSuffix(entry.Name(), ".yaml")
}

type customRepoDirType string

func (r *customRepoDirType) MatchDir(path string, entry os.DirEntry) bool {
	_, err := os.Stat(filepath.Join(path, ".git"))

	return err == nil
}

type customDatasetPathType string

func (d *customDatasetPathType) MatchPath(path string, entry os.DirEntry) bool {
	return strings.HasSuffix(entry.Name(), ".csv") || (entry.IsDir() && entry.Name() == "dataset")
}

type analysisCLI struct {
	A       mockFlag[bool]   `name:"alpha"   short:"a"`
	Dir     mockFlag[string] `name:"dir"     short:"d"`
	Verbose mockCounter      `name:"verbose" short:"v"`
	Control mockFlag[string] `name:"control"`
	Trail   mockDashArgs     `name:"trail"`

	Deploy mockCmd[analysisDeployCLI] `summary:"Deploy"`
}

type analysisDeployCLI struct {
	Env mockFlag[string] `name:"env"`
}

type analysisRawCLI struct {
	First mockReqArg[string]
	Raw   mockRawArgs
}

type analysisOverflowCLI struct {
	Verbose mockFlag[bool] `name:"verbose"`
	Raw     mockRawArgs
}

type analysisLeafRawCLI struct {
	Deploy mockCmd[analysisLeafRawDeployCLI]
}

type analysisLeafRawDeployCLI struct {
	Raw mockRawArgs
}

func analysisFlagValues(t *testing.T, values map[*spec.Flag][]string, name string) []string {
	t.Helper()

	for flag, flagValues := range values {
		if flag.Name == name {
			return flagValues
		}
	}

	return nil
}

func TestAnalyzeCompletion(t *testing.T) {
	t.Parallel()

	t.Run("short cluster attached value", func(t *testing.T) {
		t.Parallel()

		var cli analysisCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"-vd./service", "deploy", ""})

		assert.Equal(t, []string{"1"}, analysisFlagValues(t, analysis.FlagValues, "verbose"))
		assert.Equal(t, []string{"./service"}, analysisFlagValues(t, analysis.FlagValues, "dir"))
		assert.Equal(t, "deploy", analysis.CommandChain[len(analysis.CommandChain)-1].Name)
		assert.Zero(t, analysis.PositionalArgs)
	})

	t.Run("counter attached value counts as one occurrence", func(t *testing.T) {
		t.Parallel()

		var cli analysisCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"--verbose=2", "deploy", ""})

		assert.Equal(t, []string{"1"}, analysisFlagValues(t, analysis.FlagValues, "verbose"))
		assert.Equal(t, "deploy", analysis.CommandChain[len(analysis.CommandChain)-1].Name)
	})

	t.Run("counter cluster with attached value counts each rune once", func(t *testing.T) {
		t.Parallel()

		var cli analysisCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"-vv=2", "deploy", ""})

		assert.Equal(t, []string{"1", "1"}, analysisFlagValues(t, analysis.FlagValues, "verbose"))
		assert.Equal(t, "deploy", analysis.CommandChain[len(analysis.CommandChain)-1].Name)
	})

	t.Run("bool does not consume positional", func(t *testing.T) {
		t.Parallel()

		var cli analysisCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"-a", "deploy", "--env", "dev", ""})

		assert.Equal(t, []string{"true"}, analysisFlagValues(t, analysis.FlagValues, "alpha"))
		assert.Equal(t, []string{"dev"}, analysisFlagValues(t, analysis.FlagValues, "env"))
		assert.Equal(t, "deploy", analysis.CommandChain[len(analysis.CommandChain)-1].Name)
	})

	t.Run("unknown flag is ignored", func(t *testing.T) {
		t.Parallel()

		var cli analysisCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"--no-aliases", "deploy", ""})

		assert.Equal(t, "deploy", analysis.CommandChain[len(analysis.CommandChain)-1].Name)
		assert.Zero(t, analysis.FlagValues)
	})

	t.Run("terminator separates dash args", func(t *testing.T) {
		t.Parallel()

		var cli analysisCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"--dir", "/tmp", "build", "--", "one", "two", ""})

		assert.Equal(t, []string{"build"}, analysis.PositionalArgs)
		assert.Equal(t, []string{"one", "two"}, analysis.DashArgs)
		assert.Equal(t, []string{"/tmp"}, analysisFlagValues(t, analysis.FlagValues, "dir"))
	})

	t.Run("terminator with no words after it leaves dash args empty", func(t *testing.T) {
		t.Parallel()

		var cli analysisCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"build", "--", ""})

		assert.Equal(t, []string{"build"}, analysis.PositionalArgs)
		assert.Equal(t, []string{}, analysis.DashArgs)
	})

	t.Run("raw args absorb positional overflow", func(t *testing.T) {
		t.Parallel()

		var cli analysisOverflowCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"run", "extra", ""})

		assert.Zero(t, analysis.PositionalArgs)
		assert.Equal(t, []string{"run", "extra"}, analysis.RawArgs)
	})

	t.Run("raw fallback captures later flags", func(t *testing.T) {
		t.Parallel()

		var cli analysisOverflowCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"run", "--verbose", ""})

		assert.Equal(t, []string{"run", "--verbose"}, analysis.RawArgs)
	})

	t.Run("declared arguments fill before raw overflow", func(t *testing.T) {
		t.Parallel()

		var cli analysisRawCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"one", "two", "three", ""})

		assert.Equal(t, []string{"one"}, analysis.PositionalArgs)
		assert.Equal(t, []string{"two", "three"}, analysis.RawArgs)
	})

	t.Run("terminator fills declared arguments before raw overflow", func(t *testing.T) {
		t.Parallel()

		var cli analysisRawCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"--", "one", "two", "three", ""})

		assert.Equal(t, []string{"one"}, analysis.PositionalArgs)
		assert.Equal(t, []string{"two", "three"}, analysis.RawArgs)
	})

	t.Run("negative number binds as positional value", func(t *testing.T) {
		t.Parallel()

		var cli analysisRawCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"-10", ""})

		assert.Equal(t, []string{"-10"}, analysis.PositionalArgs)
		assert.Zero(t, analysis.RawArgs)
	})

	t.Run("negative number overflows to raw args", func(t *testing.T) {
		t.Parallel()

		var cli analysisOverflowCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"-10", ""})

		assert.Zero(t, analysis.PositionalArgs)
		assert.Equal(t, []string{"-10"}, analysis.RawArgs)
	})

	t.Run("unknown shorthand overflows to raw args", func(t *testing.T) {
		t.Parallel()

		var cli analysisOverflowCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"-x", ""})

		assert.Equal(t, []string{"-x"}, analysis.RawArgs)
	})

	t.Run("configured built-in shorthands resolve as flags", func(t *testing.T) {
		t.Parallel()

		var cli analysisOverflowCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{HelpShort: 'h', VersionShort: 'V'})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"-h", "-V", ""})

		assert.Zero(t, analysis.RawArgs)
		assert.Equal(t, []string{"true"}, analysisFlagValues(t, analysis.FlagValues, "help"))
		assert.Equal(t, []string{"true"}, analysisFlagValues(t, analysis.FlagValues, "version"))
	})

	t.Run("raw fallback uses routed leaf", func(t *testing.T) {
		t.Parallel()

		var cli analysisLeafRawCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"--unknown-flag", "deploy", ""})

		assert.Equal(t, "deploy", analysis.CommandChain[len(analysis.CommandChain)-1].Name)
		assert.Equal(t, []string{"--unknown-flag"}, analysis.RawArgs)
		assert.Zero(t, analysis.PositionalArgs)
	})
}

// TestAnalyzeCompletion_ShadowedBuiltinShorts pins that a declared --help or
// --version flag keeps the configured built-in rune unregistered, so the
// completion walker routes -h/-V into RawArgs exactly like the binder. The
// commands are built directly because schema build rejects a shadow while the
// corresponding built-in remains enabled.
func TestAnalyzeCompletion_ShadowedBuiltinShorts(t *testing.T) {
	t.Parallel()

	t.Run("help short", func(t *testing.T) {
		t.Parallel()

		rootCmd := &spec.Command{
			Name:      "app",
			HelpShort: 'h',
			Flags:     []*spec.Flag{{Name: "help", IsBool: true}},
			RawArgs:   &spec.RawArgs{Name: "raw"},
		}

		analysis := spec.AnalyzeCompletion(rootCmd, []string{"-h", ""})

		assert.Equal(t, []string{"-h"}, analysis.RawArgs)
		assert.Zero(t, analysis.FlagValues)
	})

	t.Run("version short", func(t *testing.T) {
		t.Parallel()

		rootCmd := &spec.Command{
			Name:         "app",
			VersionShort: 'V',
			Flags:        []*spec.Flag{{Name: "version", IsBool: true}},
			RawArgs:      &spec.RawArgs{Name: "raw"},
		}

		analysis := spec.AnalyzeCompletion(rootCmd, []string{"-V", ""})

		assert.Equal(t, []string{"-V"}, analysis.RawArgs)
		assert.Zero(t, analysis.FlagValues)
	})
}

// trailingPredictors returns the registered custom predictors shared by the
// trailing-collector completion fixtures.
func trailingPredictors() map[string]predict.Predictor {
	return map[string]predict.Predictor{
		"tasks":       predict.Values("build", "deploy"),
		"trailing":    predict.Values("forwarded-one", "forwarded-two"),
		"dash-values": predict.Values("dash-one"),
		"raw-values":  predict.Values("raw-one"),
	}
}

type trailingDashTaggedCLI struct {
	Tasks mockArg[[]string] `name:"task"          predictor:"tasks" sep:"none"`
	Dash  mockDashArgs      `predictor:"trailing"`
}

type trailingDashCLI struct {
	Tasks mockArg[[]string] `name:"task" predictor:"tasks" sep:"none"`
	Dash  mockDashArgs
}

type trailingDashNoneCLI struct {
	Tasks mockArg[[]string] `name:"task"      predictor:"tasks" sep:"none"`
	Dash  mockDashArgs      `predictor:"none"`
}

type trailingRawCLI struct {
	Image   mockReqArg[string] `name:"image"`
	Verbose mockFlag[bool]     `short:"v"`
	Raw     mockRawArgs        `predictor:"trailing"`
}

type trailingBothCLI struct {
	First mockReqArg[string] `name:"first"`
	Dash  mockDashArgs       `predictor:"dash-values"`
	Raw   mockRawArgs        `predictor:"raw-values"`
}

type trailingRawAttachedCLI struct {
	Image   mockReqArg[string] `name:"image"`
	Profile mockFlag[string]   `name:"profile"         predictor:"tasks"`
	Raw     mockRawArgs        `predictor:"raw-values"`
}

type trailingDashAttachedCLI struct {
	Target mockReqArg[string] `name:"target"`
	Tag    mockFlag[string]   `name:"tag"              predictor:"tasks"`
	Dash   mockDashArgs       `predictor:"dash-values"`
}

type trailingPendingValueCLI struct {
	Target mockReqArg[string] `name:"target"`
	Tag    mockFlag[string]   `name:"tag"              predictor:"tasks"`
	Group  mockFlag[string]   `name:"group"            predictor:"dash-values"`
	Dash   mockDashArgs       `predictor:"dash-values"`
}

func TestCompletion_TrailingArgsPrediction(t *testing.T) {
	t.Parallel()

	t.Run("declared positional completes while no terminator is present", func(t *testing.T) {
		t.Parallel()

		var cli trailingDashTaggedCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"bu"}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"build"}, values)
	})

	t.Run("dash args use their own predictor instead of the positional predictor", func(t *testing.T) {
		t.Parallel()

		var cli trailingDashTaggedCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"build", "--", ""}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"forwarded-one", "forwarded-two"}, values)
		assert.NotSliceContains(t, values, "deploy")
	})

	t.Run("untagged dash args offer no candidates", func(t *testing.T) {
		t.Parallel()

		var cli trailingDashCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"build", "--", ""}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		assert.Zero(t, invoked.Items)
	})

	t.Run("dash args predictor none offers no candidates", func(t *testing.T) {
		t.Parallel()

		var cli trailingDashNoneCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"build", "--", ""}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		assert.Zero(t, invoked.Items)
	})

	t.Run("dash args win over raw args at the terminator", func(t *testing.T) {
		t.Parallel()

		var cli trailingBothCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"a", "--", ""}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"dash-one"}, values)
	})

	t.Run("raw args take over once declared arguments are full", func(t *testing.T) {
		t.Parallel()

		var cli trailingRawCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"img", ""}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"forwarded-one", "forwarded-two"}, values)
	})

	t.Run("known flags stay available before raw mode starts", func(t *testing.T) {
		t.Parallel()

		var cli trailingRawCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"img", "-"}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.SliceContains(t, values, "--verbose")
		assert.SliceContains(t, values, "-v")
	})

	t.Run("host flags are suppressed once raw mode is active", func(t *testing.T) {
		t.Parallel()

		var cli trailingRawCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"img", "extra", "-"}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		assert.Zero(t, invoked.Items)
	})

	t.Run("an unknown flag starts raw mode", func(t *testing.T) {
		t.Parallel()

		var cli trailingRawCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"img", "--unknown", ""}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"forwarded-one", "forwarded-two"}, values)
	})

	t.Run("raw mode swallows a later terminator", func(t *testing.T) {
		t.Parallel()

		var cli trailingBothCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"a", "extra", "--", ""}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"raw-one"}, values)
	})

	t.Run("attached flag values stay hidden in raw mode", func(t *testing.T) {
		t.Parallel()

		var cli trailingRawAttachedCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"img", "extra", "--profile=bu"}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		assert.Zero(t, invoked.Items)
	})

	t.Run("attached flag values stay hidden after the terminator", func(t *testing.T) {
		t.Parallel()

		var cli trailingDashAttachedCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"target", "--", "--tag=bu"}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		assert.Zero(t, invoked.Items)
	})

	t.Run("attached flag values complete before raw mode starts", func(t *testing.T) {
		t.Parallel()

		var cli trailingRawAttachedCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--profile=bu"}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--profile=build"}, values)
	})

	t.Run("attached flag values complete before the terminator", func(t *testing.T) {
		t.Parallel()

		var cli trailingDashAttachedCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"target", "--tag=bu"}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"--tag=build"}, values)
	})
}

func TestCompletion_TerminatorWithoutCollector(t *testing.T) {
	t.Parallel()

	t.Run("branch command offers no candidates after the terminator", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "manifest.yaml"), []byte("x"), 0o600))

		var cli SubcommandTestCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--", ""}, spec.CompleteOptions{Dir: tmpDir})

		assert.Zero(t, invoked.Items)
		assert.True(t, invoked.Directive.Has(predict.DirectiveNoFileCompletion))
	})

	t.Run("leaf with exhausted positionals offers no candidates after the terminator", func(t *testing.T) {
		t.Parallel()

		type LeafCLI struct {
			First  mockReqArg[string]
			Second mockReqArg[string]
		}

		tmpDir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "manifest.yaml"), []byte("x"), 0o600))

		var cli LeafCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"one", "two", "--", ""}, spec.CompleteOptions{Dir: tmpDir})

		assert.Zero(t, invoked.Items)
		assert.True(t, invoked.Directive.Has(predict.DirectiveNoFileCompletion))
	})
}

func TestCompletion_PendingFlagValueBoundary(t *testing.T) {
	t.Parallel()

	t.Run("terminator abandons the pending flag value and starts the trailing section", func(t *testing.T) {
		t.Parallel()

		var cli trailingPendingValueCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"target", "--tag", "--", ""}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"dash-one"}, values)
	})

	t.Run("flag-shaped token abandons the pending flag value", func(t *testing.T) {
		t.Parallel()

		var cli trailingPendingValueCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"target", "--tag", "--group", ""}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"dash-one"}, values)
	})

	t.Run("built-in completion flag takes an empty value at the terminator", func(t *testing.T) {
		t.Parallel()

		var cli trailingPendingValueCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--completion", "--", ""}, spec.CompleteOptions{RegisteredPredictors: trailingPredictors()})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"dash-one"}, values)
	})

	t.Run("terminator and flag-shaped tokens are not bound as flag values", func(t *testing.T) {
		t.Parallel()

		var cli trailingPendingValueCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"target", "--tag", "--", "forwarded", ""})

		assert.Zero(t, analysisFlagValues(t, analysis.FlagValues, "tag"))
		assert.Equal(t, []string{"forwarded"}, analysis.DashArgs)
		assert.Equal(t, []string{"target"}, analysis.PositionalArgs)
	})

	t.Run("built-in completion flag records an empty value in the analysis", func(t *testing.T) {
		t.Parallel()

		var cli trailingPendingValueCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"--completion", "--", "forwarded", ""})

		assert.Equal(t, []string{""}, analysisFlagValues(t, analysis.FlagValues, "completion"))
		assert.Equal(t, []string{"forwarded"}, analysis.DashArgs)
	})

	t.Run("negative number still binds as the flag value", func(t *testing.T) {
		t.Parallel()

		var cli trailingPendingValueCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: trailingPredictors()})
		assert.NoError(t, err)

		analysis := spec.AnalyzeCompletion(cmdSpec, []string{"target", "--tag", "-5", ""})

		assert.Equal(t, []string{"-5"}, analysisFlagValues(t, analysis.FlagValues, "tag"))
		assert.Equal(t, []string{"target"}, analysis.PositionalArgs)
	})
}

// findItem returns the completion item with the given value and reports
// whether it was found.
func findItem(items []predict.Item, value string) (predict.Item, bool) {
	for _, item := range items {
		if item.Value == value {
			return item, true
		}
	}

	return predict.Item{}, false
}

type BatchSliceCLI struct {
	Repeated mockFlag[[]string] `help:"Repeated tags" predictor:"batch-tags" sep:"none"`
	Joined   mockFlag[[]string] `help:"Joined tags"   predictor:"batch-tags"`
}

func batchSlicePredictors() map[string]predict.Predictor {
	return map[string]predict.Predictor{
		"batch-tags": predict.Batch(predict.Values("api", "cli"), predict.Values("docs")),
	}
}

func TestCompletion_SliceFlagExcludesBatchValues(t *testing.T) {
	t.Parallel()

	t.Run("repeated flag drops values already given", func(t *testing.T) {
		t.Parallel()

		var cli BatchSliceCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: batchSlicePredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--repeated", "api", "--repeated", ""}, spec.CompleteOptions{
			RegisteredPredictors: batchSlicePredictors(),
		})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"cli", "docs"}, values)
	})

	t.Run("joined flag drops parts already typed", func(t *testing.T) {
		t.Parallel()

		var cli BatchSliceCLI

		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: batchSlicePredictors()})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--joined", "docs,"}, spec.CompleteOptions{
			RegisteredPredictors: batchSlicePredictors(),
		})

		values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
		assert.Equal(t, []string{"docs,api", "docs,cli"}, values)
	})
}

type UsageHintCLI struct {
	Image mockFlag[string] `help:"Image name" predictor:"images"`
}

func TestCompletion_FlagPredictorUsageOutranksHelp(t *testing.T) {
	t.Parallel()

	t.Run("predictor hint wins over flag help", func(t *testing.T) {
		t.Parallel()

		var cli UsageHintCLI

		predictors := map[string]predict.Predictor{
			"images": predict.Callback(func(predict.Context) predict.Predictor {
				return predict.None().Usage("Type the service first")
			}),
		}
		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: predictors})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--image", ""}, spec.CompleteOptions{
			RegisteredPredictors: predictors,
		})

		assert.Equal(t, "Type the service first", invoked.Usage)
	})

	t.Run("flag help is the fallback", func(t *testing.T) {
		t.Parallel()

		var cli UsageHintCLI

		predictors := map[string]predict.Predictor{"images": predict.Values("nginx")}
		cmdSpec, err := buildSchema(&cli, "app", spec.Options{RegisteredPredictors: predictors})
		assert.NoError(t, err)

		invoked := spec.Complete(cmdSpec, []string{"--image", ""}, spec.CompleteOptions{
			RegisteredPredictors: predictors,
		})

		assert.Equal(t, "Image name", invoked.Usage)
	})
}

type deferredFlagDeployCmd struct {
	Env   mockFlag[string] `enum:"prod,dev" short:"e"`
	Force mockFlag[bool]   `short:"f"`
}

type deferredFlagExecCmd struct {
	Env   mockFlag[string]   `enum:"prod,dev" short:"e"`
	Force mockFlag[bool]     `short:"f"`
	Cmd   mockReqArg[string] `name:"cmd"`
	Rest  mockRawArgs
}

type deferredFlagExec0Cmd struct {
	Env   mockFlag[string] `enum:"prod,dev" short:"e"`
	Force mockFlag[bool]   `short:"f"`
	Rest  mockRawArgs
}

type deferredFlagLeafCmd struct {
	Debug   mockFlag[bool]   `short:"d"`
	Group   mockFlag[string] `enum:"x,y"  short:"g"`
	Verbose mockCounter      `short:"v"`
	Port    mockFlag[string] `enum:"1,2"`
	JSON    mockFlag[bool]   `oneof:"fmt"`
	YAML    mockFlag[bool]   `oneof:"fmt"`
	Raw     mockRawArgs
}

type deferredFlagNestedLeaf struct {
	LeafFlag mockFlag[bool] `name:"leaf-flag"`
	Other    mockFlag[bool] `name:"other"`
}

type deferredFlagParentCmd struct {
	Child mockCmd[deferredFlagNestedLeaf] `name:"child"`
}

type deferredFlagRoot struct {
	Deploy mockCmd[deferredFlagDeployCmd] `name:"deploy"`
	Exec   mockCmd[deferredFlagExecCmd]   `name:"exec"`
	Exec0  mockCmd[deferredFlagExec0Cmd]  `name:"exec0"`
	Leaf   mockCmd[deferredFlagLeafCmd]   `name:"leaf"`
	Parent mockCmd[deferredFlagParentCmd] `name:"parent"`
}

func completeDeferredFlag(t *testing.T, root any, words []string) []string {
	t.Helper()

	cmdSpec, err := buildSchema(root, "app", spec.Options{})
	assert.NoError(t, err)

	invoked := spec.Complete(cmdSpec, words, spec.CompleteOptions{})

	return slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
}

func TestComplete_LeafFlagBeforeLeafNameCountsAsGiven(t *testing.T) {
	t.Parallel()

	builtins := []string{"--help", "--why"}
	remainingAfterEnv := append([]string{"--force"}, builtins...)
	remainingAfterEnv = append(remainingAfterEnv, "-f")
	remainingAfterForce := append([]string{"--env"}, builtins...)
	remainingAfterForce = append(remainingAfterForce, "-e")

	cases := []struct {
		name     string
		words    []string
		expected []string
	}{
		{name: "bool flag before the leaf name", words: []string{"--force", "deploy", "-"}, expected: remainingAfterForce},
		{name: "attached value flag before the leaf name", words: []string{"--env=prod", "deploy", "-"}, expected: remainingAfterEnv},
		{name: "separate value flag before the leaf name", words: []string{"--env", "prod", "deploy", "-"}, expected: remainingAfterEnv},
		{name: "bool and value flags before the leaf name", words: []string{"--force", "--env", "prod", "deploy", "-"}, expected: builtins},
		{name: "short flag before the leaf name", words: []string{"-f", "deploy", "-"}, expected: remainingAfterForce},
		{name: "short flag with attached cluster value before the leaf name", words: []string{"-eprod", "deploy", "-"}, expected: remainingAfterEnv},
		{name: "short flag with attached equals value before the leaf name", words: []string{"-e=prod", "deploy", "-"}, expected: remainingAfterEnv},
		{name: "zero positional raw leaf binds its deferred flag", words: []string{"--env=prod", "exec0", "-"}, expected: remainingAfterEnv},
		{name: "one positional raw leaf binds its deferred flag", words: []string{"--env=prod", "exec", "ls", "-"}, expected: remainingAfterEnv},
		{name: "nested leaf flag before both names", words: []string{"--leaf-flag", "parent", "child", "-"}, expected: append([]string{"--other"}, builtins...)},
		{
			name:  "oneof partner before the leaf name hides its siblings",
			words: []string{"--json", "leaf", "-"},
			expected: []string{
				"--debug", "--group", "--verbose", "--port",
				"--help", "--why",
				"-d", "-g", "-v",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.expected, completeDeferredFlag(t, &deferredFlagRoot{}, tc.words))
		})
	}
}

func TestComplete_ShortClusterAttachedValue(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		toComplete string
		expected   []string
	}{
		{name: "cluster ending in a value flag", toComplete: "-dg=", expected: []string{"-dg=x", "-dg=y"}},
		{name: "cluster ending in a bool flag", toComplete: "-dd=", expected: []string{"-dd=true", "-dd=false"}},
		{name: "earlier value flag consumed the rest of the cluster", toComplete: "-gv=", expected: []string{}},
		{name: "cluster ending in a counter", toComplete: "-dv=", expected: []string{}},
		{name: "cluster with an unresolved rune", toComplete: "-xg=", expected: []string{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.expected, completeDeferredFlag(t, &deferredFlagRoot{}, []string{"leaf", tc.toComplete}))
		})
	}
}

type attachedRawExecCmd struct {
	Verbose mockFlag[bool] `short:"v"`
	Raw     mockRawArgs    `predictor:"attached"`
}

type attachedRawTargetCmd struct {
	Target  mockReqArg[string] `name:"target"`
	Verbose mockFlag[bool]     `short:"v"`
	Raw     mockRawArgs        `predictor:"attached"`
}

type attachedPlainCmd struct {
	Verbose mockFlag[bool] `short:"v"`
}

type attachedRawRoot struct {
	Exec   mockCmd[attachedRawExecCmd]   `name:"exec"`
	Target mockCmd[attachedRawTargetCmd] `name:"target"`
	Plain  mockCmd[attachedPlainCmd]     `name:"plain"`
}

func TestComplete_AttachedShortValueOnRawArgs(t *testing.T) {
	t.Parallel()

	// Candidates are filtered by the typed word, so each typed word has one.
	predictors := map[string]predict.Predictor{
		"attached": predict.Values("-x=a", "-x=vv", "-xv=b", "-vx=c", "-=vd"),
	}

	cases := []struct {
		name     string
		words    []string
		expected []string
	}{
		{name: "unknown letter", words: []string{"exec", "-x="}, expected: []string{"-x=a", "-x=vv"}},
		{name: "unknown letter with a partial value", words: []string{"exec", "-x=v"}, expected: []string{"-x=vv"}},
		{name: "unknown letter leading a cluster", words: []string{"exec", "-xv="}, expected: []string{"-xv=b"}},
		{name: "unknown letter after a declared one", words: []string{"exec", "-vx="}, expected: []string{}},
		{name: "no letter", words: []string{"exec", "-=v"}, expected: []string{}},
		{name: "required argument filled", words: []string{"target", "host", "-x="}, expected: []string{"-x=a", "-x=vv"}},
		{name: "required argument filled with a partial value", words: []string{"target", "host", "-x=v"}, expected: []string{"-x=vv"}},
		{name: "required argument filled before a cluster", words: []string{"target", "host", "-xv="}, expected: []string{"-xv=b"}},
		{name: "required argument missing", words: []string{"target", "-x="}, expected: []string{}},
		{name: "command without raw args", words: []string{"plain", "-x="}, expected: []string{}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cmdSpec, err := buildSchema(&attachedRawRoot{}, "app", spec.Options{RegisteredPredictors: predictors})
			assert.NoError(t, err)

			invoked := spec.Complete(cmdSpec, testCase.words, spec.CompleteOptions{RegisteredPredictors: predictors})

			values := slicex.Map(invoked.Items, func(item predict.Item) string { return item.Value })
			assert.Equal(t, testCase.expected, values)
		})
	}
}

func TestComplete_RepeatedScalarFlagValuesStillOffered(t *testing.T) {
	t.Parallel()

	t.Run("attached form", func(t *testing.T) {
		t.Parallel()

		values := completeDeferredFlag(t, &deferredFlagRoot{}, []string{"leaf", "--group=x", "--group="})

		assert.Equal(t, []string{"--group=x", "--group=y"}, values)
	})

	t.Run("separate form", func(t *testing.T) {
		t.Parallel()

		values := completeDeferredFlag(t, &deferredFlagRoot{}, []string{"leaf", "--group", "x", "--group", ""})

		assert.Equal(t, []string{"x", "y"}, values)
	})

	t.Run("given scalar flag name stays hidden", func(t *testing.T) {
		t.Parallel()

		values := completeDeferredFlag(t, &deferredFlagRoot{}, []string{"leaf", "--port", "1", "--"})

		assert.Equal(t, []string{
			"--debug", "--group", "--verbose", "--json", "--yaml",
			"--help", "--why",
		}, values)
	})
}

type deferredChainDeployCmd struct {
	Env     mockFlag[string] `enum:"prod,dev" short:"e"`
	Cluster mockFlag[string] `name:"cluster"`
}

type deferredChainRoot struct {
	Tags   mockFlag[[]string]              `name:"tags"`
	Deploy mockCmd[deferredChainDeployCmd] `name:"deploy"`
}

// A chain flag typed between a deferred leaf flag and the subcommand name
// binds once at the current level; replaying the deferred segment at the
// leaf must not bind it a second time.
func TestAnalyzeCompletion_ChainFlagAfterDeferredLeafFlagNotDuplicated(t *testing.T) {
	t.Parallel()

	var cli deferredChainRoot

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})
	assert.NoError(t, err)

	analysis := spec.AnalyzeCompletion(cmdSpec, []string{"--env", "prod", "--tags", "a", "--tags", "b", "deploy", "--cluster", ""})

	assert.Equal(t, []string{"a", "b"}, analysisFlagValues(t, analysis.FlagValues, "tags"))
	assert.Equal(t, []string{"prod"}, analysisFlagValues(t, analysis.FlagValues, "env"))
}

type descendantFlagDeployCmd struct {
	Env    mockFlag[string] `enum:"prod,dev" short:"e"`
	Force  mockFlag[bool]   `short:"f"`
	Switch mockFlag[string] `name:"switch"`
}

type descendantFlagExecCmd struct {
	Env    mockFlag[string] `enum:"prod,dev" short:"e"`
	Switch mockFlag[bool]   `name:"switch"`
}

type descendantFlagRoot struct {
	Deploy mockCmd[descendantFlagDeployCmd] `name:"deploy"`
	Exec   mockCmd[descendantFlagExecCmd]   `name:"exec"`
}

func TestComplete_DescendantOnlyFlagValueOffersNothing(t *testing.T) {
	t.Parallel()

	commandNames := []string{"deploy", "exec"}

	cases := []struct {
		name     string
		words    []string
		expected []string
	}{
		{name: "long flag awaiting its value", words: []string{"--env", ""}, expected: []string{}},
		{name: "short flag awaiting its value", words: []string{"-e", ""}, expected: []string{}},
		{name: "long flag with an attached empty value", words: []string{"--env="}, expected: []string{}},
		{name: "short flag with an attached empty value", words: []string{"-e="}, expected: []string{}},
		{name: "value already given", words: []string{"--env", "prod", ""}, expected: commandNames},
		{name: "descendant bool long flag", words: []string{"--force", ""}, expected: commandNames},
		{name: "descendant bool short flag", words: []string{"-f", ""}, expected: commandNames},
		{name: "mixed arity flag", words: []string{"--switch", ""}, expected: commandNames},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.expected, completeDeferredFlag(t, &descendantFlagRoot{}, tc.words))
		})
	}
}
