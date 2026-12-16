package spec

import (
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/conga-sh/conga/internal/assertx"

	"github.com/conga-sh/conga/internal/tokenizer"
)

// rawProbeRoot builds a root whose implicit leaf declares --env and RawArgs
// behind one required positional (requiredArgs 1: probe cannot fall back) or
// none (requiredArgs 0: the probe's replay enters raw mode).
func rawProbeRoot(requiredArgs int) (*Command, *Command) {
	leaf := &Command{
		Name:     "run",
		Implicit: true,
		Flags:    []*Flag{{Name: "env", Short: 'e'}},
		RawArgs:  &RawArgs{},
	}

	for range requiredArgs {
		leaf.Args = append(leaf.Args, &Arg{Name: "file"})
	}

	root := &Command{Name: "tool", Subcommands: []*Command{leaf}}

	return root, leaf
}

func snapshotWalker(w *astCompletionWalker) *astCompletionWalker {
	return w.cloneForProbe()
}

func assertWalkerUnchanged(t *testing.T, before, walker *astCompletionWalker) {
	t.Helper()

	assert.Equal(t, before.currentCmd, walker.currentCmd)
	assert.Equal(t, commandNamesForTest(walker.cmdChain), commandNamesForTest(before.cmdChain))
	assert.Equal(t, before.posArgs, walker.posArgs)
	assert.Equal(t, before.deferredTokens, walker.deferredTokens)
	assert.Equal(t, before.flagsSet, walker.flagsSet)
	assert.Equal(t, before.nonRepeatableSet, walker.nonRepeatableSet)
	assert.Equal(t, before.xorGroupsSet, walker.xorGroupsSet)
	assert.Equal(t, before.oneOfGroupsSet, walker.oneOfGroupsSet)
	assert.Equal(t, before.pendingFlagValue, walker.pendingFlagValue)
	assert.Equal(t, before.rawActive, walker.rawActive)
}

func commandNamesForTest(commands []*Command) []string {
	names := make([]string, 0, len(commands))
	for _, cmd := range commands {
		names = append(names, cmd.Name)
	}

	return names
}

// The selected-implicit probe replays deferred tokens; whether it decides
// raw mode or not, the probed walker must come through untouched.
func TestSelectedImplicitRawCommand_ProbeLeavesWalkerUnchanged(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		requiredArgs int
		expectLeaf   bool
	}{
		{name: "probe does not take the raw branch", requiredArgs: 1, expectLeaf: false},
		{name: "probe takes the raw branch", requiredArgs: 0, expectLeaf: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			root, leaf := rawProbeRoot(testCase.requiredArgs)
			walker := newASTCompletionWalker(root, CompleteOptions{})
			tokens := tokenizer.Tokenize([]string{"--env", "prod", "--unknown"})
			walker.walkTokens(tokens)

			// --unknown fell back where the root cannot take RawArgs, so it
			// stays deferred while the walker is still at the root.
			assert.Equal(t, 1, len(walker.deferredTokens))
			assert.Equal(t, root, walker.currentCmd)

			before := snapshotWalker(walker)
			got := walker.selectedImplicitRawCommand()

			if testCase.expectLeaf {
				assert.Equal(t, leaf, got)
			} else {
				assertx.Nil(t, got)
			}

			assertWalkerUnchanged(t, before, walker)
		})
	}
}
