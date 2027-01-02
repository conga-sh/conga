package spec_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/internal/tokenizer"
	"github.com/conga-sh/conga/predict"
)

type completionImplicitLeaf struct {
	DryRun mockFlag[bool]     `short:"n"`
	File   mockReqArg[string] `enum:"a.ts,b.ts"`
}

type completionImplicitRoot struct {
	Exec  mockCmd[completionImplicitLeaf] `implicit:"true" name:"run"`
	Build mockCmd[completionImplicitLeaf] `name:"build"`
}

type completionRunnableImplicitRoot struct {
	Exec mockCmd[completionImplicitLeaf] `implicit:"true" name:"run"`
}

type completionDeepLeaf struct {
	Deep mockFlag[string] `name:"deep"`
}

type completionDeepMid struct {
	JSON mockCmd[completionDeepLeaf] `name:"json"`
	Run  mockCmd[completionDeepLeaf] `implicit:"true" name:"run"`
}

type completionDeepRoot struct {
	Mid mockCmd[completionDeepMid] `implicit:"true" name:"mid"`
}

type completionHiddenImplicitLeaf struct {
	SecretFlag mockFlag[string]   `name:"hidden-flag"`
	File       mockReqArg[string] `enum:"secret-a.ts,secret-b.ts"`
}

type completionHiddenImplicitRoot struct {
	Verbose mockFlag[bool]                        `name:"verbose" short:"v"`
	Exec    mockCmd[completionHiddenImplicitLeaf] `hidden:"true"  implicit:"true" name:"run"`
	Build   mockCmd[completionImplicitLeaf]       `name:"build"`
}

type completionDeprecatedImplicitLeaf struct {
	OldFlag mockFlag[string]   `name:"old-flag"`
	File    mockReqArg[string] `enum:"old-a.ts,old-b.ts"`
}

type completionDeprecatedImplicitRoot struct {
	Exec  mockCmd[completionDeprecatedImplicitLeaf] `deprecated:"use build instead" implicit:"true" name:"run"`
	Build mockCmd[completionImplicitLeaf]           `name:"build"`
}

type completionSiblingLeaf struct {
	Frozen mockFlag[bool] `name:"frozen"`
}

type completionRunnableSiblingRoot struct {
	Exec  mockCmd[completionImplicitLeaf] `implicit:"true" name:"run"`
	Build mockCmd[completionSiblingLeaf]  `name:"build"`
}

type completionSiblingValueLeaf struct {
	Env mockFlag[string] `name:"env"`
}

type completionSiblingValueRoot struct {
	Exec   mockCmd[completionImplicitLeaf]     `implicit:"true" name:"run"`
	Deploy mockCmd[completionSiblingValueLeaf] `name:"deploy"`
}

type completionDeepRunnableMid struct {
	MidFlag mockFlag[bool]              `name:"mid-flag"`
	JSON    mockCmd[completionDeepLeaf] `name:"json"`
	Run     mockCmd[completionDeepLeaf] `implicit:"true" name:"run"`
}

type completionDeepRunnableRoot struct {
	Mid mockCmd[completionDeepRunnableMid] `implicit:"true" name:"mid"`
}

type completionDeepFlagLeaf struct {
	Deep mockFlag[bool]     `name:"deep"`
	File mockReqArg[string] `enum:"deep-a.ts,deep-b.ts"`
}

type completionDeepFlagMid struct {
	JSON mockCmd[completionDeepLeaf]     `name:"json"`
	Run  mockCmd[completionDeepFlagLeaf] `implicit:"true" name:"run"`
}

type completionDeepFlagRoot struct {
	Mid mockCmd[completionDeepFlagMid] `implicit:"true" name:"mid"`
}

type completionDeepBranchLeaf struct {
	File mockReqArg[string] `enum:"branch-a.ts,branch-b.ts"`
}

type completionDeepBranchMid struct {
	MidFlag mockFlag[bool]                    `name:"mid-flag"`
	JSON    mockCmd[completionDeepLeaf]       `name:"json"`
	Run     mockCmd[completionDeepBranchLeaf] `implicit:"true" name:"run"`
}

type completionDeepBranchRoot struct {
	Mid mockCmd[completionDeepBranchMid] `implicit:"true" name:"mid"`
}

type completionExplicitTask struct{}

type completionExplicitRunBranch struct {
	Deep mockFlag[bool]                  `name:"deep"`
	Task mockCmd[completionExplicitTask] `name:"task"`
}

type completionExplicitMid struct {
	JSON mockCmd[completionExplicitTask]      `name:"json"`
	Run  mockCmd[completionExplicitRunBranch] `implicit:"true" name:"run"`
}

type completionExplicitRoot struct {
	Mid mockCmd[completionExplicitMid] `name:"mid"`
}

type completionVersionShortShadowLeaf struct {
	Verbose mockFlag[bool] `short:"V"`
}

type completionVersionShortShadowRoot struct {
	Exec mockCmd[completionVersionShortShadowLeaf] `implicit:"true" name:"run"`
}

type completionVersionLongShadowLeaf struct {
	Version mockFlag[bool]
}

type completionVersionLongShadowRoot struct {
	Exec mockCmd[completionVersionLongShadowLeaf] `implicit:"true" name:"run"`
}

type completionDashLeaf struct {
	Rest mockDashArgs
}

type completionDashMid struct {
	MidFlag mockFlag[bool]              `name:"mid-flag"`
	Run     mockCmd[completionDashLeaf] `implicit:"true" name:"run"`
}

type completionDashRoot struct {
	Rest mockDashArgs
	Mid  mockCmd[completionDashMid] `implicit:"true" name:"mid"`
}

type completionDashPredictLeaf struct {
	Rest mockDashArgs `predictor:"leaf-dash"`
}

type completionDashPredictMid struct {
	MidFlag mockFlag[bool]                     `name:"mid-flag"`
	Run     mockCmd[completionDashPredictLeaf] `implicit:"true" name:"run"`
}

type completionDashPredictRoot struct {
	Rest mockDashArgs                      `predictor:"root-dash"`
	Mid  mockCmd[completionDashPredictMid] `implicit:"true"       name:"mid"`
}

type completionRawImplicitLeaf struct {
	DryRun mockFlag[bool] `short:"n"`
	Raw    mockRawArgs    `predictor:"leaf-raw"`
}

type completionRawSiblingLeaf struct {
	Raw mockRawArgs `predictor:"sibling-raw"`
}

type completionRawImplicitRoot struct {
	Exec    mockCmd[completionRawImplicitLeaf] `implicit:"true" name:"run"`
	Install mockCmd[completionRawSiblingLeaf]  `name:"install"`
}

type completionVersionBoundaryRoot struct {
	Verbose mockFlag[bool]                     `short:"v"`
	Exec    mockCmd[completionRawImplicitLeaf] `implicit:"true" name:"run"`
}

func buildCompletionImplicitRoot(t *testing.T, root any) *spec.Command {
	t.Helper()

	cmd, err := spec.Build(root, "tool", spec.Options{ClassifyContainer: classifyTestContainer})
	assert.NoError(t, err)

	return cmd
}

func buildCompletionRunnableImplicitRoot(t *testing.T) *spec.Command {
	t.Helper()

	cmd, err := spec.Build(&completionRunnableImplicitRoot{}, "tool", spec.Options{
		ClassifyContainer: classifyTestContainer,
		HelpShort:         'h',
		IsRunner: func(target any) bool {
			_, ok := target.(*completionRunnableImplicitRoot)

			return ok
		},
	})
	assert.NoError(t, err)

	return cmd
}

func buildCompletionRunnableSiblingRoot(t *testing.T) *spec.Command {
	t.Helper()

	cmd, err := spec.Build(&completionRunnableSiblingRoot{}, "tool", spec.Options{
		ClassifyContainer: classifyTestContainer,
		IsRunner: func(target any) bool {
			_, ok := target.(*completionRunnableSiblingRoot)

			return ok
		},
	})
	assert.NoError(t, err)

	return cmd
}

func buildCompletionDeepRunnableRoot(t *testing.T) *spec.Command {
	t.Helper()

	cmd, err := spec.Build(&completionDeepRunnableRoot{}, "tool", spec.Options{
		ClassifyContainer: classifyTestContainer,
		IsRunner: func(target any) bool {
			_, ok := target.(*completionDeepRunnableMid)

			return ok
		},
	})
	assert.NoError(t, err)

	return cmd
}

func buildCompletionExplicitRoot(t *testing.T) *spec.Command {
	t.Helper()

	cmd, err := spec.Build(&completionExplicitRoot{}, "tool", spec.Options{
		ClassifyContainer: classifyTestContainer,
		IsRunner: func(target any) bool {
			_, ok := target.(*completionExplicitMid)

			return ok
		},
	})
	assert.NoError(t, err)

	return cmd
}

func buildCompletionDashRoot(t *testing.T) *spec.Command {
	t.Helper()

	cmd, err := spec.Build(&completionDashRoot{}, "tool", spec.Options{
		ClassifyContainer: classifyTestContainer,
		IsRunner: func(any) bool {
			return true
		},
	})
	assert.NoError(t, err)

	return cmd
}

func TestComplete_ImplicitCommandCandidates(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

	result := spec.Complete(root, []string{""}, spec.CompleteOptions{})

	values := make([]string, 0, len(result.Items))
	for _, item := range result.Items {
		values = append(values, item.Value)
	}

	assert.SliceContains(t, values, "run")
	assert.SliceContains(t, values, "build")
	assert.SliceContains(t, values, "a.ts")
	assert.SliceContains(t, values, "b.ts")
}

func TestComplete_ImplicitCommandFlagBeforeOperand(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

	result := spec.Complete(root, []string{"--dry"}, spec.CompleteOptions{})

	values := make([]string, 0, len(result.Items))
	for _, item := range result.Items {
		values = append(values, item.Value)
	}

	assert.SliceContains(t, values, "--dry-run")
}

func TestParseTokens_ImplicitCommandChain(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

	route, _ := parseTyped(root, []string{""})

	assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
}

func TestParseTokens_RunnableParentKeepsChain(t *testing.T) {
	t.Parallel()

	root := buildCompletionRunnableImplicitRoot(t)

	route, _ := parseTyped(root, []string{""})

	assert.Equal(t, []string{"tool"}, commandNames(route.Chain))
}

func TestParseTokens_FlagSelectsRunnableImplicit(t *testing.T) {
	t.Parallel()

	root := buildCompletionRunnableImplicitRoot(t)

	route, _ := parseTyped(root, []string{"-n", ""})

	assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
}

func TestParseTokens_ChildFlagBeforeHelpSelectsImplicit(t *testing.T) {
	t.Parallel()

	root := buildCompletionRunnableImplicitRoot(t)

	route, _ := parseTyped(root, []string{"-n", "--help", ""})

	assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
}

func TestParseTokens_SiblingFlagDoesNotSelectImplicit(t *testing.T) {
	t.Parallel()

	root := buildCompletionRunnableSiblingRoot(t)

	route, _ := parseTyped(root, []string{"--frozen", ""})

	assert.Equal(t, []string{"tool"}, commandNames(route.Chain))
}

func TestParseTokens_SiblingValueFlagBeforeNameRoutesToImplicit(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionSiblingValueRoot{})

	route, _ := parseTyped(root, []string{"--env", "prod", "deploy", ""})

	assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
}

func TestParseTokens_DeepChainFlagSelectsNeededDepth(t *testing.T) {
	t.Parallel()

	t.Run("mid flag stops at the runnable intermediate", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionDeepRunnableRoot(t)

		route, _ := parseTyped(root, []string{"--mid-flag", ""})

		assert.Equal(t, []string{"tool", "mid"}, commandNames(route.Chain))
	})

	t.Run("leaf flag descends to the implicit leaf", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionDeepRunnableRoot(t)

		route, _ := parseTyped(root, []string{"--deep", ""})

		assert.Equal(t, []string{"tool", "mid", "run"}, commandNames(route.Chain))
	})
}

func TestParseTokens_FlagBeforeExplicitNameRoutesToChild(t *testing.T) {
	t.Parallel()

	root := buildCompletionExplicitRoot(t)

	route, _ := parseTyped(root, []string{"--deep", "mid", ""})

	assert.Equal(t, []string{"tool", "mid", "run"}, commandNames(route.Chain))
}

func TestComplete_FlagBeforeExplicitNameSelectsChild(t *testing.T) {
	t.Parallel()

	root := buildCompletionExplicitRoot(t)

	result := spec.Complete(root, []string{"--deep", "mid", ""}, spec.CompleteOptions{})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "task")
	assert.NotSliceContains(t, values, "run")
}

func TestParseTokens_PendingFlagBeforeTerminatorRoutesToChild(t *testing.T) {
	t.Parallel()

	root := buildCompletionDeepRunnableRoot(t)

	route, _ := parseTyped(root, []string{"--deep", "--", ""})

	assert.Equal(t, []string{"tool", "mid", "run"}, commandNames(route.Chain))
}

func TestParseTokens_BuiltinShortInClusterSelectsImplicit(t *testing.T) {
	t.Parallel()

	root := buildCompletionRunnableImplicitRoot(t)

	route, _ := parseTyped(root, []string{"-hn", ""})

	assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
}

func TestParseTokens_ChildFlagBeforeVersionRoutesToChild(t *testing.T) {
	t.Parallel()

	root := buildCompletionRunnableImplicitRoot(t)

	route, _ := parseTyped(root, []string{"-n", "--version", ""})

	assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
}

func TestParseTokens_TerminatorOperandsFollowFlagSelectedChain(t *testing.T) {
	t.Parallel()

	root := buildCompletionDashRoot(t)

	route, line := parseTyped(root, []string{"--mid-flag", "--", "x", ""})

	assert.Equal(t, []string{"tool", "mid", "run"}, commandNames(route.Chain))
	assert.Equal(t, []string{"x"}, line.Dash)
}

func TestParseTokens_BuiltinRequestKeepsChain(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

	route, _ := parseTyped(root, []string{"--help", ""})

	assert.Equal(t, []string{"tool"}, commandNames(route.Chain))
}

func TestParseTokens_ImplicitCommandPositionals(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

	route, line := parseTyped(root, []string{"script.ts", ""})

	assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
	assert.Equal(t, []string{"script.ts"}, line.Positionals)
}

func TestComplete_ImplicitCommandTerminatorCandidates(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

	result := spec.Complete(root, []string{"--", ""}, spec.CompleteOptions{})

	assert.Equal(t, []string{"a.ts", "b.ts"}, itemValues(result.Items))
}

func TestParseTokens_ImplicitTerminatorChain(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

	route, line := parseTyped(root, []string{"--", "script.ts", ""})

	assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
	assert.Equal(t, []string{"script.ts"}, line.Positionals)
}

func TestParseTokens_BuiltinVersionKeepsRootChain(t *testing.T) {
	t.Parallel()

	t.Run("long flag", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

		route, _ := parseTyped(root, []string{"--version", ""})

		assert.Equal(t, []string{"tool"}, commandNames(route.Chain))
	})

	t.Run("short flag", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})
		root.VersionShort = 'V'

		route, _ := parseTyped(root, []string{"-V", ""})

		assert.Equal(t, []string{"tool"}, commandNames(route.Chain))
	})
}

func TestParseTokens_HelpBeforeTerminatorStopsAtRequiredDepth(t *testing.T) {
	t.Parallel()

	root := buildCompletionDeepRunnableRoot(t)

	route, line := parseTyped(root, []string{"--mid-flag", "--help", "--", "x", ""})

	assert.Equal(t, []string{"tool", "mid"}, commandNames(route.Chain))
	assert.Equal(t, []string{"x"}, line.Positionals)
}

func TestParseTokens_RootOnlyVersionDoesNotStopAtRequiredDepth(t *testing.T) {
	t.Parallel()

	t.Run("long flag", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionDeepRunnableRoot(t)

		route, line := parseTyped(root, []string{"--mid-flag", "--version", "--", "x", ""})

		assert.Equal(t, []string{"tool", "mid", "run"}, commandNames(route.Chain))
		assert.Equal(t, []string{"x"}, line.Positionals)
	})

	t.Run("short flag", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionDeepRunnableRoot(t)
		root.VersionShort = 'V'

		route, line := parseTyped(root, []string{"--mid-flag", "-V", "--", "x", ""})

		assert.Equal(t, []string{"tool", "mid", "run"}, commandNames(route.Chain))
		assert.Equal(t, []string{"x"}, line.Positionals)
	})
}

func TestParseTokens_VersionBuiltinNotShadowedByImplicitCommand(t *testing.T) {
	t.Parallel()

	t.Run("short flag", func(t *testing.T) {
		t.Parallel()

		root, err := spec.Build(&completionVersionShortShadowRoot{}, "tool", spec.Options{
			ClassifyContainer: classifyTestContainer,
			VersionShort:      'V',
		})
		assert.NoError(t, err)

		route, _ := parseTyped(root, []string{"-V", ""})

		assert.Equal(t, []string{"tool"}, commandNames(route.Chain))
	})

	t.Run("long flag", func(t *testing.T) {
		t.Parallel()

		root, err := spec.Build(&completionVersionLongShadowRoot{}, "tool", spec.Options{
			ClassifyContainer: classifyTestContainer,
		})
		assert.NoError(t, err)

		route, _ := parseTyped(root, []string{"--version", ""})

		assert.Equal(t, []string{"tool"}, commandNames(route.Chain))
	})
}

func TestParseTokens_VersionBeforeSelectionBindsBuiltin(t *testing.T) {
	t.Parallel()

	t.Run("bare root version accepts at root", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

		route, line := parseTyped(root, []string{"--version", ""})

		assert.Equal(t, []string{"tool"}, commandNames(route.Chain))
		assert.Equal(t, 1, route.SelectionIndex)
		assert.Equal(t, []string{"true"}, line.Flags[spec.BuiltinVersionFlag])
	})

	t.Run("before child-only flag", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionRunnableImplicitRoot(t)

		route, line := parseTyped(root, []string{"--version", "-n", ""})

		assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
		assert.Equal(t, 1, route.SelectionIndex)
		assert.Equal(t, []string{"true"}, line.Flags[spec.BuiltinVersionFlag])
		assert.Equal(t, []string{"true"}, line.Flags[spec.FindFlagInChain(route.Chain, "dry-run")])
	})

	t.Run("before implicit operand", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

		route, line := parseTyped(root, []string{"--version", "script.ts", ""})

		assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
		assert.Equal(t, 1, route.SelectionIndex)
		assert.Equal(t, []string{"true"}, line.Flags[spec.BuiltinVersionFlag])
		assert.Equal(t, []string{"script.ts"}, line.Positionals)
	})

	t.Run("before explicit name", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

		route, line := parseTyped(root, []string{"--version", "run", ""})

		assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
		assert.Equal(t, 1, route.SelectionIndex)
		assert.Equal(t, []string{"true"}, line.Flags[spec.BuiltinVersionFlag])
		assert.Zero(t, line.Positionals)
	})

	t.Run("short rune before explicit name", func(t *testing.T) {
		t.Parallel()

		root, err := spec.Build(&completionImplicitRoot{}, "tool", spec.Options{
			ClassifyContainer: classifyTestContainer,
			VersionShort:      'V',
		})
		assert.NoError(t, err)

		route, line := parseTyped(root, []string{"-V", "run", ""})

		assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
		assert.Equal(t, []string{"true"}, line.Flags[spec.BuiltinVersionFlag])
	})

	t.Run("short rune before child-only flag", func(t *testing.T) {
		t.Parallel()

		root, err := spec.Build(&completionRunnableImplicitRoot{}, "tool", spec.Options{
			ClassifyContainer: classifyTestContainer,
			VersionShort:      'V',
			IsRunner: func(target any) bool {
				_, ok := target.(*completionRunnableImplicitRoot)

				return ok
			},
		})
		assert.NoError(t, err)

		route, line := parseTyped(root, []string{"-V", "-n", ""})

		assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
		assert.Equal(t, []string{"true"}, line.Flags[spec.BuiltinVersionFlag])
		assert.Equal(t, []string{"true"}, line.Flags[spec.FindFlagInChain(route.Chain, "dry-run")])
	})

	t.Run("attached false value before implicit operand", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

		route, line := parseTyped(root, []string{"--version=false", "script.ts", ""})

		assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
		assert.Equal(t, []string{"false"}, line.Flags[spec.BuiltinVersionFlag])
		assert.Equal(t, []string{"script.ts"}, line.Positionals)
	})

	t.Run("short zero value before explicit name", func(t *testing.T) {
		t.Parallel()

		root, err := spec.Build(&completionImplicitRoot{}, "tool", spec.Options{
			ClassifyContainer: classifyTestContainer,
			VersionShort:      'V',
		})
		assert.NoError(t, err)

		route, line := parseTyped(root, []string{"-V=0", "run", ""})

		assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
		assert.Equal(t, []string{"0"}, line.Flags[spec.BuiltinVersionFlag])
	})
}

func TestParseTokens_VersionAfterSelectionStaysUnresolved(t *testing.T) {
	t.Parallel()

	t.Run("after child-only flag", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionRunnableImplicitRoot(t)

		route, line := parseTyped(root, []string{"-n", "--version", ""})

		assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
		assert.Equal(t, 0, route.SelectionIndex)
		assert.Zero(t, line.Flags[spec.BuiltinVersionFlag])
		assert.Equal(t, []string{"true"}, line.Flags[spec.FindFlagInChain(route.Chain, "dry-run")])
		assert.Equal(t, []string{"--version"}, unresolvedRaw(line))
	})

	t.Run("after implicit operand", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

		route, line := parseTyped(root, []string{"script.ts", "--version", ""})

		assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
		assert.Equal(t, 0, route.SelectionIndex)
		assert.Zero(t, line.Flags[spec.BuiltinVersionFlag])
		assert.Equal(t, []string{"script.ts"}, line.Positionals)
		assert.Equal(t, []string{"--version"}, unresolvedRaw(line))
	})

	t.Run("after explicit name", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

		route, line := parseTyped(root, []string{"run", "--version", ""})

		assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
		assert.Equal(t, 0, route.SelectionIndex)
		assert.Zero(t, line.Flags[spec.BuiltinVersionFlag])
		assert.Equal(t, []string{"--version"}, unresolvedRaw(line))
	})

	t.Run("short rune after explicit name", func(t *testing.T) {
		t.Parallel()

		root, err := spec.Build(&completionImplicitRoot{}, "tool", spec.Options{
			ClassifyContainer: classifyTestContainer,
			VersionShort:      'V',
		})
		assert.NoError(t, err)

		route, line := parseTyped(root, []string{"run", "-V", ""})

		assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
		assert.Zero(t, line.Flags[spec.BuiltinVersionFlag])
		assert.Equal(t, []string{"-V"}, unresolvedRaw(line))
	})
}

func TestParseTokens_SelectionIndexKeepsEarliestChildFlag(t *testing.T) {
	t.Parallel()

	root := buildCompletionRunnableSiblingRoot(t)

	route, line := parseTyped(root, []string{"-n", "--version", "build", ""})

	assert.Equal(t, []string{"tool", "build"}, commandNames(route.Chain))
	assert.Equal(t, 0, route.SelectionIndex)
	assert.Zero(t, line.Flags[spec.BuiltinVersionFlag])
	assert.Equal(t, []string{"-n", "--version"}, unresolvedRaw(line))
}

func TestComplete_VersionBeforeSelectionBindsVersionFlag(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		versionShort rune
		args         []string
	}{
		{name: "long flag before explicit name", args: []string{"-v", "--version", "run", ""}},
		{name: "short rune before explicit name", versionShort: 'V', args: []string{"-v", "-V", "run", ""}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var captured predict.Context

			predictors := map[string]predict.Predictor{
				"leaf-raw": predict.Callback(func(ctx predict.Context) predict.Predictor {
					captured = ctx

					return predict.Values("RAW")
				}),
			}

			root, err := spec.Build(&completionVersionBoundaryRoot{}, "tool", spec.Options{
				ClassifyContainer:    classifyTestContainer,
				RegisteredPredictors: predictors,
				VersionShort:         test.versionShort,
			})
			assert.NoError(t, err)

			result := spec.Complete(root, test.args, spec.CompleteOptions{RegisteredPredictors: predictors})

			assert.Equal(t, []string{"RAW"}, itemValues(result.Items))
			assert.Equal(t, map[string]string{"verbose": "true", "v": "true", "version": "true"}, captured.Flags)
		})
	}
}

func TestComplete_DeepImplicitChainFlag(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionDeepRoot{})

	result := spec.Complete(root, []string{"--de"}, spec.CompleteOptions{})

	values := make([]string, 0, len(result.Items))
	for _, item := range result.Items {
		values = append(values, item.Value)
	}

	assert.SliceContains(t, values, "--deep")
}

func TestComplete_FlagSelectedDeepImplicitPositionals(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionDeepFlagRoot{})

	result := spec.Complete(root, []string{"--deep", ""}, spec.CompleteOptions{})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "deep-a.ts")
	assert.SliceContains(t, values, "deep-b.ts")
}

func TestComplete_FlagSelectedNonRunnableImplicitBranchKeepsChildren(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionDeepBranchRoot{})

	result := spec.Complete(root, []string{"--mid-flag", ""}, spec.CompleteOptions{})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "json")
	assert.SliceContains(t, values, "branch-a.ts")
	assert.SliceContains(t, values, "branch-b.ts")
}

func TestComplete_FlagSelectedImplicitNarrowsSiblingSurface(t *testing.T) {
	t.Parallel()

	root := buildCompletionRunnableSiblingRoot(t)

	result := spec.Complete(root, []string{"-n", ""}, spec.CompleteOptions{})

	assert.Equal(t, []string{"a.ts", "b.ts"}, itemValues(result.Items))
}

func TestComplete_FlagSelectedHiddenImplicitOffersOperands(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionHiddenImplicitRoot{})

	t.Run("attached value form", func(t *testing.T) {
		t.Parallel()

		result := spec.Complete(root, []string{"--hidden-flag=value", ""}, spec.CompleteOptions{})

		assert.Equal(t, []string{"secret-a.ts", "secret-b.ts"}, itemValues(result.Items))
	})

	t.Run("separate value form", func(t *testing.T) {
		t.Parallel()

		result := spec.Complete(root, []string{"--hidden-flag", "value", ""}, spec.CompleteOptions{})

		assert.Equal(t, []string{"secret-a.ts", "secret-b.ts"}, itemValues(result.Items))
	})
}

func TestComplete_FlagSelectedDeprecatedImplicitOffersOperands(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionDeprecatedImplicitRoot{})

	t.Run("attached value form", func(t *testing.T) {
		t.Parallel()

		result := spec.Complete(root, []string{"--old-flag=value", ""}, spec.CompleteOptions{})

		assert.Equal(t, []string{"old-a.ts", "old-b.ts"}, itemValues(result.Items))
	})

	t.Run("separate value form", func(t *testing.T) {
		t.Parallel()

		result := spec.Complete(root, []string{"--old-flag", "value", ""}, spec.CompleteOptions{})

		assert.Equal(t, []string{"old-a.ts", "old-b.ts"}, itemValues(result.Items))
	})
}

func TestParseTokens_BuiltinBeforeTerminatorKeepsChain(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

	route, _ := parseTyped(root, []string{"--help", "--", ""})

	assert.Equal(t, []string{"tool"}, commandNames(route.Chain))
}

// A false --help is no built-in request, so routing follows the implicit
// child into the operands after -- as it does without the flag.
func TestParseTokens_FalseBuiltinBeforeTerminatorFollowsImplicit(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

	route, _ := parseTyped(root, []string{"--help=false", "--", ""})

	assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
}

func TestComplete_BuiltinBeforeTerminatorOmitsImplicitOperands(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionImplicitRoot{})

	result := spec.Complete(root, []string{"--help", "--", ""}, spec.CompleteOptions{})

	assert.Zero(t, result.Items)
}

func TestParseTokens_BareTerminatorKeepsRunnableChain(t *testing.T) {
	t.Parallel()

	t.Run("no operand follows", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionRunnableImplicitRoot(t)

		route, _ := parseTyped(root, []string{"--", ""})

		assert.Equal(t, []string{"tool"}, commandNames(route.Chain))
	})

	t.Run("operand follows", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionRunnableImplicitRoot(t)

		route, _ := parseTyped(root, []string{"--", "x", ""})

		assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
	})
}

func TestComplete_BareTerminatorTreatsFragmentAsOperand(t *testing.T) {
	t.Parallel()

	root := buildCompletionRunnableImplicitRoot(t)

	result := spec.Complete(root, []string{"--", ""}, spec.CompleteOptions{})

	assert.Equal(t, []string{"a.ts", "b.ts"}, itemValues(result.Items))
}

func TestParseTokens_NegativeNumberRoutesToImplicit(t *testing.T) {
	t.Parallel()

	root := buildCompletionRunnableImplicitRoot(t)

	route, line := parseTyped(root, []string{"-5", ""})

	assert.Equal(t, []string{"tool", "run"}, commandNames(route.Chain))
	assert.Equal(t, []string{"-5"}, line.Positionals)
}

func TestParseTokens_NoCLIHelpShadowDoesNotEnterImplicit(t *testing.T) {
	t.Parallel()

	leaf := &spec.Command{Name: "run", Implicit: true, IsRunnable: true}
	root := &spec.Command{
		Name: "tool",
		Flags: []*spec.Flag{
			{Name: "help", NoCLI: true, Hidden: true},
		},
		Subcommands: []*spec.Command{leaf},
	}

	route, _ := parseTyped(root, []string{"--help", ""})

	assert.Equal(t, []string{"tool"}, commandNames(route.Chain))
}

func TestComplete_HiddenImplicitCommandSurfaceSuppressed(t *testing.T) {
	t.Parallel()

	t.Run("operand candidates", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionImplicitRoot(t, &completionHiddenImplicitRoot{})

		result := spec.Complete(root, []string{""}, spec.CompleteOptions{})

		assert.Equal(t, []string{"build"}, itemValues(result.Items))
	})

	t.Run("flag candidates", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionImplicitRoot(t, &completionHiddenImplicitRoot{})

		hiddenResult := spec.Complete(root, []string{"--hidden"}, spec.CompleteOptions{})

		assert.Zero(t, hiddenResult.Items)

		visibleResult := spec.Complete(root, []string{"--verb"}, spec.CompleteOptions{})

		assert.Equal(t, []string{"--verbose"}, itemValues(visibleResult.Items))
	})
}

func TestComplete_DeprecatedImplicitCommandSurfaceSuppressed(t *testing.T) {
	t.Parallel()

	root := buildCompletionImplicitRoot(t, &completionDeprecatedImplicitRoot{})

	result := spec.Complete(root, []string{""}, spec.CompleteOptions{})

	assert.Equal(t, []string{"build"}, itemValues(result.Items))
}

func TestComplete_VersionFlagLiteralRootOnly(t *testing.T) {
	t.Parallel()

	t.Run("child-only flag removes the root-only candidate", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionRunnableImplicitRoot(t)

		result := spec.Complete(root, []string{"-n", "-"}, spec.CompleteOptions{})

		assert.Equal(t, []string{"--help", "--why", "-h"}, itemValues(result.Items))
	})

	t.Run("root flag keeps the root-only candidate", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionImplicitRoot(t, &completionHiddenImplicitRoot{})

		result := spec.Complete(root, []string{"-v", "-"}, spec.CompleteOptions{})

		assert.Equal(t, []string{"--help", "--version", "--why"}, itemValues(result.Items))
	})

	t.Run("implicit operand enters the child", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionRunnableImplicitRoot(t)

		result := spec.Complete(root, []string{"script.ts", "-"}, spec.CompleteOptions{})

		assert.Equal(t, []string{"--dry-run", "--help", "--why", "-n", "-h"}, itemValues(result.Items))
	})

	t.Run("explicit name enters the child", func(t *testing.T) {
		t.Parallel()

		root := buildCompletionRunnableImplicitRoot(t)

		result := spec.Complete(root, []string{"run", "-"}, spec.CompleteOptions{})

		assert.Equal(t, []string{"--dry-run", "--help", "--why", "-n", "-h"}, itemValues(result.Items))
	})
}

func TestComplete_TerminatorFollowsFlagSelectedChain(t *testing.T) {
	t.Parallel()

	predictors := map[string]predict.Predictor{
		"root-dash": predict.Items(predict.Item{Value: "ROOT-DASH"}),
		"leaf-dash": predict.Items(predict.Item{Value: "LEAF-DASH"}),
	}

	root, err := spec.Build(&completionDashPredictRoot{}, "tool", spec.Options{
		ClassifyContainer:    classifyTestContainer,
		RegisteredPredictors: predictors,
		IsRunner: func(target any) bool {
			_, ok := target.(*completionDashPredictRoot)

			return ok
		},
	})
	assert.NoError(t, err)

	result := spec.Complete(root, []string{"--mid-flag", "--", "x", ""}, spec.CompleteOptions{RegisteredPredictors: predictors})

	assert.Equal(t, []string{"LEAF-DASH"}, itemValues(result.Items))
}

func completionRawPredictors() map[string]predict.Predictor {
	return map[string]predict.Predictor{
		"leaf-raw":    predict.Values("-LEAF-RAW", "LEAF-RAW"),
		"sibling-raw": predict.Values("-SIBLING-RAW", "SIBLING-RAW"),
	}
}

func completeRawImplicit(t *testing.T, words []string) []string {
	t.Helper()

	predictors := completionRawPredictors()

	root, err := spec.Build(&completionRawImplicitRoot{}, "tool", spec.Options{
		ClassifyContainer:    classifyTestContainer,
		RegisteredPredictors: predictors,
	})
	assert.NoError(t, err)

	result := spec.Complete(root, words, spec.CompleteOptions{RegisteredPredictors: predictors})

	return itemValues(result.Items)
}

func TestComplete_ExplicitRawLeafDashWordOffersRawArgs(t *testing.T) {
	t.Parallel()

	values := completeRawImplicit(t, []string{"run", "-n", "-"})

	assert.Equal(t, []string{"--help", "--why", "-LEAF-RAW"}, values)
}

func TestComplete_FlagSelectedRawLeafDashWordOffersRawArgs(t *testing.T) {
	t.Parallel()

	values := completeRawImplicit(t, []string{"-n", "-"})

	assert.Equal(t, []string{"--help", "--why", "-LEAF-RAW"}, values)
}

func TestComplete_ExplicitRawLeafUnknownFlagEntersRawMode(t *testing.T) {
	t.Parallel()

	values := completeRawImplicit(t, []string{"run", "-n", "--unknown-flag", "-"})

	assert.Equal(t, []string{"-LEAF-RAW"}, values)
}

func TestComplete_FlagSelectedRawLeafUnknownFlagEntersRawMode(t *testing.T) {
	t.Parallel()

	values := completeRawImplicit(t, []string{"-n", "--unknown-flag", "-"})

	assert.Equal(t, []string{"-LEAF-RAW"}, values)
}

func TestComplete_FlagSelectedRawLeafUnknownShorthandEntersRawMode(t *testing.T) {
	t.Parallel()

	values := completeRawImplicit(t, []string{"-n", "-x", "-"})

	assert.Equal(t, []string{"-LEAF-RAW"}, values)
}

func TestComplete_FlagSelectedRawLeafUnknownFlagBeforeTerminatorStaysRaw(t *testing.T) {
	t.Parallel()

	values := completeRawImplicit(t, []string{"-n", "--unknown-flag", "--", ""})

	assert.Equal(t, []string{"-LEAF-RAW", "LEAF-RAW"}, values)
}

func TestComplete_UnknownFlagWithoutSelectionKeepsSiblingCandidates(t *testing.T) {
	t.Parallel()

	values := completeRawImplicit(t, []string{"--unknown-flag", "inst"})

	assert.Equal(t, []string{"install"}, values)
}

// A flag typed before the command name never starts its RawArgs, so the word
// offers the sibling's flags beside the raw candidates a dash word may start.
func TestComplete_UnknownFlagBeforeExplicitRawSiblingDoesNotStartRawMode(t *testing.T) {
	t.Parallel()

	values := completeRawImplicit(t, []string{"--unknown-flag", "install", "-"})

	assert.Equal(t, []string{"--help", "--why", "-SIBLING-RAW"}, values)
}

func TestComplete_VersionBeforeImplicitRawLeafDoesNotStartRawMode(t *testing.T) {
	t.Parallel()

	type rawLeaf struct {
		Child mockFlag[string] `name:"child"`
		Extra mockFlag[bool]   `name:"extra"`
		Raw   mockRawArgs      `predictor:"raw"`
	}

	type rootCLI struct {
		Run mockCmd[rawLeaf] `implicit:"true" name:"run"`
	}

	predictors := map[string]predict.Predictor{
		"raw": predict.Values("raw-candidate"),
	}

	root, err := spec.Build(&rootCLI{}, "tool", spec.Options{
		ClassifyContainer:    classifyTestContainer,
		RegisteredPredictors: predictors,
	})
	assert.NoError(t, err)

	result := spec.Complete(root, []string{"--version", "--child", "a", "--"}, spec.CompleteOptions{
		RegisteredPredictors: predictors,
	})
	values := itemValues(result.Items)

	assert.SliceContains(t, values, "--extra")
	assert.NotSliceContains(t, values, "raw-candidate")
	assert.NotSliceContains(t, values, "--version")
}

func commandNames(commands []*spec.Command) []string {
	names := make([]string, 0, len(commands))
	for _, cmd := range commands {
		names = append(names, cmd.Name)
	}

	return names
}

func itemValues(items []predict.Item) []string {
	values := make([]string, 0, len(items))
	for _, item := range items {
		values = append(values, item.Value)
	}

	return values
}

func unresolvedRaw(line spec.Line) []string {
	raws := make([]string, 0, len(line.Unresolved))
	for _, tok := range line.Unresolved {
		raws = append(raws, tok.Raw)
	}

	return raws
}

// parseTyped reads every word but the last, the word at the cursor, as the run
// reads a command line.
func parseTyped(root *spec.Command, words []string) (spec.Route, spec.Line) {
	return spec.ParseTokens(root, tokenizer.Tokenize(words[:len(words)-1]))
}
