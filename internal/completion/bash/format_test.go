package bash //nolint:testpackage // exercises the unexported session presentation state

import (
	"strconv"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/conga-sh/conga/internal/assertx"

	"github.com/conga-sh/conga/internal/completion/wire"
)

func TestFormat_DirectiveHeaderAlwaysFirst(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "D\t\nC\tdeploy", NewSession().Format("", wire.Directives{}, []wire.Candidate{{Value: "deploy"}}))
}

func TestFormat_RedirectTargetEmitsDefaultDirective(t *testing.T) {
	t.Parallel()

	for _, line := range []string{
		"cloudctl deploy > ",
		"cloudctl deploy >",
		"cloudctl deploy >> ",
		"cloudctl deploy 2> ",
		"cloudctl deploy < ",
		"cloudctl deploy &> ",
		"cloudctl deploy >out",
		"cloudctl deploy 2>out",
	} {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			session := NewSessionWithEnv(func(key string) (string, bool) {
				switch key {
				case wire.EnvCompLine:
					return line, true
				case wire.EnvCompPoint:
					return strconv.Itoa(len(line)), true
				default:
					return "", false
				}
			})
			_, err := session.Patch(nil)
			assert.Error(t, err)

			formatted := session.Format("", wire.Directives{}, []wire.Candidate{{Value: "deploy"}, {Value: "logs"}})

			assert.Equal(t, "D\tdefault", formatted)
		})
	}
}

func TestFormat_MessageLinesFollowHeader(t *testing.T) {
	t.Parallel()

	directives := wire.Directives{Messages: []string{"usage: app <command>"}}
	assert.Equal(t, "D\t\nM\tusage: app <command>", NewSession().Format("", directives, nil))
}

func TestFormat_KeepOrderToken(t *testing.T) {
	t.Parallel()

	directives := wire.Directives{KeepOrder: true}
	formatted := NewSession().Format("", directives, []wire.Candidate{{Value: "deploy"}})

	assert.Equal(t, "D\tkeeporder\nC\tdeploy", formatted)
}

func TestFormat_NospaceTokenForValueSuffixes(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{{Value: "owner="}, {Value: "team="}}
	assert.Equal(t, "D\tnospace\nC\towner=\nC\tteam=", NewSession().Format("", wire.Directives{}, candidates))
}

func TestFormat_NospaceTokenForDirectorySuffix(t *testing.T) {
	t.Parallel()

	formatted := NewSession().Format("", wire.Directives{}, []wire.Candidate{{Value: "build/"}})

	assert.Equal(t, "D\tnospace\nC\tbuild/", formatted)
}

func TestFormat_NospaceTokenFromEngineSet(t *testing.T) {
	t.Parallel()

	directives := wire.Directives{NoSpace: wire.SuffixSet{}}
	directives.NoSpace.Add('*')

	assert.Equal(t, "D\tnospace\nC\tdeploy", NewSession().Format("", directives, []wire.Candidate{{Value: "deploy"}}))
}

func TestFormat_NoprefixTokenForAttachedValues(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{
		{Value: "--env=staging", Display: "staging"},
		{Value: "--env=production", Display: "production"},
	}

	formatted := NewSession().Format("--env=", wire.Directives{}, candidates)

	assert.Equal(t, "D\tnoprefix\nC\tstaging\nC\tproduction", formatted)
}

func TestFormat_EscapesValuesWithMetacharacters(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{{Value: "two words"}, {Value: `a"b$c\`}}
	formatted := NewSession().Format("", wire.Directives{}, candidates)

	assert.Equal(t, "D\t\nC\t"+`two\ words`+"\nC\t"+`a\"b\$c\\`, formatted)
}

func TestFormat_EscapesMidWordMetacharacters(t *testing.T) {
	t.Parallel()

	formatted := NewSession().Format("", wire.Directives{}, []wire.Candidate{{Value: "a;b|c&d"}})

	assert.Equal(t, "D\t\nC\t"+`a\;b\|c\&d`, formatted)
}

func TestFormat_EscapesHistoryBang(t *testing.T) {
	t.Parallel()

	formatted := NewSession().Format("a", wire.Directives{}, []wire.Candidate{{Value: "a!b"}})

	assert.Equal(t, "D\t\nC\t"+`a\!b`, formatted)
}

func TestFormat_EscapesCollapsedPrefixWithSpace(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{{Value: "My Dir/"}, {Value: "My File.yaml"}}

	assert.Equal(t, "D\tnospace\nC\t"+`My\ `, NewSession().Format("My", wire.Directives{}, candidates))
}

func TestFormat_ContinuesOpenDoubleQuote(t *testing.T) {
	t.Parallel()

	session := sessionWithEnvironment(map[string]string{"COMP_LINE": `app --env="my`, "COMP_POINT": "13"})
	_, err := session.Patch(nil)

	formatted := session.Format("--env=my", wire.Directives{}, []wire.Candidate{{Value: `--env=my $env`, Display: `my $env`}})

	assert.NoError(t, err)
	assert.Equal(t, "D\tnoprefix\nC\t"+`my \$env"`, formatted)
}

func TestFormat_OpenDoubleQuoteClosesAroundBang(t *testing.T) {
	t.Parallel()

	session := sessionWithEnvironment(map[string]string{"COMP_LINE": `app --env "a`, "COMP_POINT": "12"})
	_, err := session.Patch(nil)

	formatted := session.Format("a", wire.Directives{}, []wire.Candidate{{Value: "a!b"}})

	assert.NoError(t, err)
	assert.Equal(t, "D\t\nC\t"+`a"\!"b"`, formatted)
}

func TestFormat_ContinuesOpenSingleQuote(t *testing.T) {
	t.Parallel()

	session := sessionWithEnvironment(map[string]string{"COMP_LINE": `app --env 'it`, "COMP_POINT": "13"})
	_, err := session.Patch(nil)

	formatted := session.Format("it", wire.Directives{}, []wire.Candidate{{Value: "it's here"}})

	assert.NoError(t, err)
	assert.Equal(t, "D\t\nC\t"+`it'\''s here'`, formatted)
}

func TestFormat_OpenQuoteLeftOpenForDirectory(t *testing.T) {
	t.Parallel()

	session := sessionWithEnvironment(map[string]string{"COMP_LINE": `app --kubeconfig "My D`, "COMP_POINT": "22"})
	_, err := session.Patch(nil)

	formatted := session.Format("My D", wire.Directives{}, []wire.Candidate{{Value: "My Dir/"}})

	assert.NoError(t, err)
	assert.Equal(t, "D\tnospace\nC\tMy Dir/", formatted)
}

func TestFormat_KeepsQuotedDirectoryOnTraversal(t *testing.T) {
	t.Parallel()

	session := sessionWithEnvironment(map[string]string{"COMP_LINE": `app --kubeconfig "My Dir/i`, "COMP_POINT": "26"})
	_, err := session.Patch(nil)

	formatted := session.Format("My Dir/i", wire.Directives{}, []wire.Candidate{{Value: "My Dir/inner.yaml", Display: "inner.yaml"}})

	assert.NoError(t, err)
	assert.Equal(t, "D\tnoprefix\nC\t"+`My Dir/inner.yaml"`, formatted)
}

func TestFormat_BackslashEscapesTildeLeadingValues(t *testing.T) {
	t.Parallel()

	formatted := NewSession().Format("", wire.Directives{}, []wire.Candidate{{Value: "~/my dir/config"}})

	assert.Equal(t, "D\t\nC\t~/my\\ dir/config", formatted)
}

func TestFormat_SanitizesFramingCharactersInValues(t *testing.T) {
	t.Parallel()

	formatted := NewSession().Format("", wire.Directives{}, []wire.Candidate{{Value: "with\ttab\nnewline"}})

	assert.Equal(t, "D\t\nC\t"+`with\ tab\ newline`, formatted)
}

func TestFormat_TrailingCarriageReturnRemovedFromValue(t *testing.T) {
	t.Parallel()

	formatted := NewSession().Format("", wire.Directives{}, []wire.Candidate{{Value: "prod\r"}})

	assert.Equal(t, "D\t\nC\tprod", formatted)
}

func TestFormat_TrailingNewlineAfterSlashKeepsNospace(t *testing.T) {
	t.Parallel()

	formatted := NewSession().Format("", wire.Directives{}, []wire.Candidate{{Value: "dir/\n"}})

	assert.Equal(t, "D\tnospace\nC\tdir/", formatted)
}

func TestFormat_StripsWordbreakPrefixDerivedFromToComplete(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{{Value: "team=core", Display: "core"}}

	assert.Equal(t, "D\tnoprefix\nC\tcore", NewSession().Format("team=", wire.Directives{}, candidates))
}

func TestFormat_DisplayFallbackWhenPrefixDoesNotMatchValue(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{{Value: "--env=production", Display: "production"}}

	assert.Equal(t, "D\tnoprefix\nC\tproduction", NewSession().Format(`--env="pro`, wire.Directives{}, candidates))
}

func TestFormat_CollapsesSharedNonFlagPrefix(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{
		{Value: "prod-us-east-1", Display: "prod-us-east-1"},
		{Value: "prod-eu-west-1", Display: "prod-eu-west-1"},
		{Value: "prod-ap-southeast-1", Display: "prod-ap-southeast-1"},
	}

	assert.Equal(t, "D\tnospace\nC\tprod-", NewSession().Format("", wire.Directives{}, candidates))
}

// Note: common-prefix collapsing is bash-only today (zsh manages its own insertion),
// so no cross-shell duplication is required for this behavior.
func TestFormat_CollapsesMultibyteRunePrefix(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{{Value: "café-1"}, {Value: "cafè-2"}}

	assert.Equal(t, "D\tnospace\nC\tcaf", NewSession().Format("", wire.Directives{}, candidates))
}

func TestFormat_CommonValuePrefixAlwaysValidUTF8(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		toComplete string
		candidates []wire.Candidate
		expected   string
	}{
		{
			name:       "latin multi-byte split rune",
			toComplete: "",
			candidates: []wire.Candidate{{Value: "café-1"}, {Value: "cafè-2"}},
			expected:   "D\tnospace\nC\tcaf",
		},
		{
			name:       "latin multi-byte shared rune",
			toComplete: "",
			candidates: []wire.Candidate{{Value: "café-alpha"}, {Value: "café-beta"}},
			expected:   "D\tnospace\nC\tcafé-",
		},
		{
			name:       "cjk shared rune stem",
			toComplete: "",
			candidates: []wire.Candidate{{Value: "東京-east"}, {Value: "東京-west"}},
			expected:   "D\tnospace\nC\t東京-",
		},
		{
			name:       "cjk split rune stem",
			toComplete: "",
			candidates: []wire.Candidate{{Value: "東京1"}, {Value: "東洋2"}},
			expected:   "D\tnospace\nC\t東",
		},
		{
			name:       "emoji shared stem",
			toComplete: "",
			candidates: []wire.Candidate{{Value: "🚀-launch"}, {Value: "🚀-orbit"}},
			expected:   "D\tnospace\nC\t🚀-",
		},
		{
			name:       "umlaut partial match",
			toComplete: "",
			candidates: []wire.Candidate{{Value: "über-1"}, {Value: "übung-2"}},
			expected:   "D\tnospace\nC\tüb",
		},
		{
			name:       "no common stem beyond typed",
			toComplete: "caf",
			candidates: []wire.Candidate{{Value: "café-1"}, {Value: "cafè-2"}},
			expected:   "D\t\nC\tcafé-1\nC\tcafè-2",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			formatted := NewSession().Format(testCase.toComplete, wire.Directives{}, testCase.candidates)

			assert.Equal(t, testCase.expected, formatted)
			assertx.ValidUTF8(t, formatted, "formatted output must be valid UTF-8")
		})
	}
}

func TestCommonValuePrefix_AlwaysValidUTF8(t *testing.T) {
	t.Parallel()

	candidatePairs := [][]wire.Candidate{
		{{Value: "café-1"}, {Value: "cafè-2"}},
		{{Value: "café-alpha"}, {Value: "café-beta"}},
		{{Value: "東京-east"}, {Value: "東京-west"}},
		{{Value: "東京1"}, {Value: "東洋2"}},
		{{Value: "🚀-launch"}, {Value: "🚀-land"}},
		{{Value: "über-1"}, {Value: "übel-2"}},
		{{Value: "naïve-1"}, {Value: "naïve-2"}},
		{{Value: "naïve"}, {Value: "naïf"}},
		{{Value: "résumé-draft"}, {Value: "résumé-final"}},
	}

	for _, pair := range candidatePairs {
		assertx.ValidUTF8(t, commonValuePrefix(pair, ""), "commonValuePrefix must be valid UTF-8")
	}
}

func TestFormat_DoesNotCollapseFlags(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{{Value: "--env"}, {Value: "--env-vars"}}

	assert.Equal(t, "D\t\nC\t--env\nC\t--env-vars", NewSession().Format("--e", wire.Directives{}, candidates))
}

func TestFormat_DoesNotCollapseWhenPrefixFullyTyped(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{{Value: "prod-east"}, {Value: "prod-west"}}

	assert.Equal(t, "D\t\nC\tprod-east\nC\tprod-west", NewSession().Format("prod-", wire.Directives{}, candidates))
}

func TestFormat_DoesNotCollapseUnsharedValues(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{{Value: "staging"}, {Value: "production"}, {Value: "qa"}}

	assert.Equal(t, "D\t\nC\tstaging\nC\tproduction\nC\tqa", NewSession().Format("", wire.Directives{}, candidates))
}

func TestFormat_DoesNotCollapseValuesThatDifferOnlyInControlCharacters(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{{Value: "prod\r\n"}, {Value: "prod\r\t"}}

	assert.Equal(t, "D\t\nC\tprod\nC\tprod", NewSession().Format("prod", wire.Directives{}, candidates))
}

func TestFormat_CollapsesPrefixSharedAfterCleaning(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{{Value: "a\tb"}, {Value: "a\nc"}}

	assert.Equal(t, "D\tnospace\nC\ta\\ ", NewSession().Format("a", wire.Directives{}, candidates))
}

func TestFormat_SuccessiveTabsRenderTriplets(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{
		{Value: "deploy", Display: "deploy", Description: "Deploy service to a cluster"},
		{Value: "logs", Display: "logs", Description: "Stream service logs"},
		{Value: "cp", Display: "cp"},
	}

	session := sessionWithEnvironment(map[string]string{"COMP_TYPE": "63"})
	formatted := session.Format("", wire.Directives{}, candidates)

	assert.Equal(t,
		"D\tnospace\nC\tdeploy\tdeploy\tDeploy service to a cluster\nC\tlogs\tlogs\tStream service logs\nC\tcp\tcp\t", //nolint:dupword // the bash candidate triplet legitimately repeats display and value fields
		formatted)
}

func TestFormat_SuccessiveTabsRequireMultipleCandidates(t *testing.T) {
	t.Parallel()

	session := sessionWithEnvironment(map[string]string{"COMP_TYPE": "63"})
	formatted := session.Format("", wire.Directives{}, []wire.Candidate{{Value: "deploy", Description: "Deploy"}})

	assert.Equal(t, "D\t\nC\tdeploy", formatted)
}

func TestFormat_SuccessiveTabsIgnoreNormalModeWithoutCompType(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{{Value: "deploy"}, {Value: "logs"}}
	session := sessionWithEnvironment(map[string]string{"COMP_TYPE": "9"})
	assert.Equal(t, "D\t\nC\tdeploy\nC\tlogs", session.Format("", wire.Directives{}, candidates))
}

func TestFormat_UsesSessionCompType(t *testing.T) {
	t.Parallel()

	line := "cloudctl deploy --labels "
	session := sessionWithEnvironment(map[string]string{
		"COMP_TYPE":  "63",
		"COMP_LINE":  line,
		"COMP_POINT": strconv.Itoa(len(line)),
	})

	_, err := session.Patch(nil)
	assert.NoError(t, err)
	assert.Equal(t, "63", session.compType)

	assert.True(t, session.isSuccessiveTabs(2), "a Patch pass must feed Format the readline COMP_TYPE")

	directSession := sessionWithEnvironment(map[string]string{"COMP_TYPE": "63"})
	assert.True(t, directSession.isSuccessiveTabs(2), "without a Patch pass Format reads COMP_TYPE from the environment")
}

func TestFormat_CollapseForcesNospaceBeyondSuffixes(t *testing.T) {
	t.Parallel()

	candidates := []wire.Candidate{{Value: "prod-east"}, {Value: "prod-west"}}

	assert.Equal(t, "D\tnospace\nC\tprod-", NewSession().Format("", wire.Directives{}, candidates))
}
