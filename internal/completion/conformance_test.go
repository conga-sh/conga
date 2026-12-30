package completion_test

import (
	"cmp"
	"embed"
	"encoding/json/v2"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/completion"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
)

//go:embed testdata/corpus/*.json
var corpusFixtures embed.FS

//go:embed testdata/golden
var conformanceGoldenFixtures embed.FS

// updateGolden rewrites the golden snapshots from the current formatter
// output when the suite runs with -update. Review regenerated snapshots
// manually; the shells themselves are exercised end-to-end by test/shell.
//
//nolint:gochecknoglobals // standard -update golden-refresh flag seam
var updateGolden = flag.Bool("update", false, "rewrite conformance golden files from current formatter output")

// goldenModes enumerates every framing replayed by the conformance suite:
// the shell passed to NewSession plus the sideband environment the
// mode pins. The suite runs sequentially because t.Setenv pins the
// process-wide environment.
//
//nolint:gochecknoglobals // immutable mode matrix shared by the conformance tests
var goldenModes = []struct {
	name  string
	shell string
	env   map[string]string
}{
	{name: "bash", shell: "bash"},
	{name: "bash_successive_tabs", shell: "bash", env: map[string]string{"COMP_TYPE": "63"}},
	{name: "fish", shell: "fish"},
	{name: "elvish", shell: "elvish"},
	{name: "nushell", shell: "nushell"},
	{name: "export", shell: "export"},
	{name: "powershell", shell: "powershell", env: map[string]string{"CONGA_COLOR": "0"}},
	{name: "powershell_styled", shell: "powershell", env: map[string]string{"CONGA_COLOR": "1"}},
	{name: "powershell_tooltip", shell: "powershell", env: map[string]string{"CONGA_COLOR": "0", "CONGA_TOOLTIP": "1"}},
	{name: "zsh", shell: "zsh", env: map[string]string{"CONGA_COLOR": "0"}},
	{name: "zsh_styled", shell: "zsh", env: map[string]string{"CONGA_COLOR": "1"}},
}

// singleLineFramings lists the JSON framings whose documents must never span
// multiple lines.
//
//nolint:gochecknoglobals // immutable framing classification shared by the conformance tests
var singleLineFramings = map[string]bool{
	"export":     true,
	"powershell": true,
	"elvish":     true,
	"nushell":    true,
}

type conformanceItem struct {
	Value       string `json:"value"`
	Display     string `json:"display"`
	Description string `json:"description,omitempty"`
	Style       string `json:"style,omitempty"`
	Tag         string `json:"tag,omitempty"`
}

type conformanceDirectives struct {
	Error      bool `json:"error"`
	KeepOrder  bool `json:"keeporder"`
	NoFileComp bool `json:"nofilecomp"`
	NoSpace    bool `json:"nospace"`
}

type conformanceFixture struct {
	Words      []string              `json:"words"`
	CompLine   string                `json:"compline"`
	Items      []conformanceItem     `json:"items"`
	Directives conformanceDirectives `json:"directives"`
	Usage      string                `json:"usage"`
}

// TestConformance_GoldenReplay replays every corpus fixture through every
// framing mode via the dispatch seam and compares the formatted output
// byte-for-byte against the golden snapshots in
// testdata/golden/<mode>/<fixture>.golden. Structural invariants that a
// snapshot cannot express (the export round-trip, field-presence rules) are
// covered separately.
func TestConformance_GoldenReplay(t *testing.T) {
	fixtures := loadCorpusFixtures(t)
	produced := make(map[string]bool, len(goldenModes)*len(fixtures))

	for _, mode := range goldenModes {
		for fixtureName := range fixtures {
			produced["testdata/golden/"+mode.name+"/"+fixtureName+".golden"] = true
		}
	}

	for _, mode := range goldenModes {
		for fixtureName, fixture := range fixtures {
			t.Run(mode.name+"/"+fixtureName, func(t *testing.T) {
				for _, key := range driverEnvVars {
					t.Setenv(key, "")
				}

				for key, value := range mode.env {
					t.Setenv(key, value)
				}

				formatted := replayFixture(t, mode.shell, fixture)

				if singleLineFramings[mode.shell] {
					assert.NotContains(t, formatted, "\n", mode.name+" framing must be a single line")
				}

				relativePath := "testdata/golden/" + mode.name + "/" + fixtureName + ".golden"

				if *updateGolden {
					diskPath := filepath.FromSlash(relativePath)
					assert.NoError(t, os.MkdirAll(filepath.Dir(diskPath), 0o755))
					assert.NoError(t, os.WriteFile(diskPath, []byte(formatted), 0o644))

					return
				}

				expected, err := conformanceGoldenFixtures.ReadFile(relativePath)
				assert.NoError(t, err)

				assert.Equal(t, string(expected), formatted)
			})
		}
	}

	if *updateGolden {
		err := filepath.WalkDir(filepath.Join("testdata", "golden"), func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}

			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".golden") && !produced[filepath.ToSlash(path)] {
				return os.Remove(path)
			}

			return nil
		})
		assert.NoError(t, err)

		dirs, err := os.ReadDir(filepath.Join("testdata", "golden"))
		assert.NoError(t, err)

		for _, dir := range dirs {
			if !dir.IsDir() {
				continue
			}

			dirPath := filepath.Join("testdata", "golden", dir.Name())

			children, err := os.ReadDir(dirPath)
			assert.NoError(t, err)

			if len(children) == 0 {
				assert.NoError(t, os.Remove(dirPath))
			}
		}

		return
	}

	err := fs.WalkDir(conformanceGoldenFixtures, "testdata/golden", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if !entry.IsDir() {
			assert.True(t, produced[path], "stray conformance golden %s; regenerate with task generate", path)
		}

		return nil
	})
	assert.NoError(t, err)
}

// TestConformance_ExportReplay replays every corpus fixture through the
// native export formatter via the dispatch seam: the JSON document must
// round-trip to the recorded candidates and directives modulo the §7.1 schema.
//
//nolint:paralleltest // the replay reads fixture state shared with the golden suite
func TestConformance_ExportReplay(t *testing.T) {
	for name, fixture := range loadCorpusFixtures(t) {
		t.Run(name, func(t *testing.T) {
			assertExportFraming(t, fixture, completion.NewSession("export", "").Format("", resultFromFixture(fixture)))
		})
	}
}

// TestConformance_MergeFlags guards the per-shell merge-flags contract on one
// fixture: shells without a tag channel render identical output for merge
// disabled and enabled, while zsh merges flag tags by default and keeps the
// engine's separate tags under CONGA_MERGE_FLAGS=false
// (docs/completion-wire-protocol.md §4.2).
func TestConformance_MergeFlags(t *testing.T) {
	fixtures := loadCorpusFixtures(t)
	assertx.MapContainsKey(t, fixtures, "deploy_bare")

	fixture := fixtures["deploy_bare"]

	result := resultFromFixture(fixture)

	for _, mergeCase := range []struct {
		shell string
		env   map[string]string
	}{
		{shell: "bash"},
		{shell: "fish"},
		{shell: "powershell", env: map[string]string{"CONGA_COLOR": "0"}},
		{shell: "elvish"},
		{shell: "nushell"},
	} {
		t.Run(mergeCase.shell, func(t *testing.T) {
			for key, value := range mergeCase.env {
				t.Setenv(key, value)
			}

			baseline := completion.NewSession(mergeCase.shell, "").Format("", result)

			t.Setenv("CONGA_MERGE_FLAGS", "false")

			unmerged := completion.NewSession(mergeCase.shell, "").Format("", result)

			t.Setenv("CONGA_MERGE_FLAGS", "true")

			merged := completion.NewSession(mergeCase.shell, "").Format("", result)

			assert.Equal(t, baseline, unmerged)
			assert.Equal(t, baseline, merged)
		})
	}

	t.Run("zsh", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		baseline := completion.NewSession("zsh", "").Format("", result)
		assert.Contains(t, baseline, "\x1fflags\x1f", "merging is default-on for zsh")

		t.Setenv("CONGA_MERGE_FLAGS", "false")

		unmerged := completion.NewSession("zsh", "").Format("", result)
		assert.Contains(t, unmerged, "\x1flonghand flags\x1f")
		assert.Contains(t, unmerged, "\x1fshorthand flags\x1f")
		assert.NotContains(t, unmerged, "\x1fflags\x1f")

		t.Setenv("CONGA_MERGE_FLAGS", "true")

		merged := completion.NewSession("zsh", "").Format("", result)

		assert.Equal(t, baseline, merged)
	})
}

// TestConformance_BashInsertion pins the bash insertion strings produced by
// replayFixture for representative fixtures so -update cannot freeze a broken
// golden when COMP_LINE replay regresses.
func TestConformance_BashInsertion(t *testing.T) {
	fixtures := loadCorpusFixtures(t)

	cases := []struct {
		fixture  string
		expected []string
	}{
		{
			fixture:  "deploy_enum_attached_filtered",
			expected: []string{"C\tproduction"},
		},
		{
			fixture:  "deploy_attached_quoted_enum",
			expected: []string{"C\tproduction\""},
		},
		{
			fixture:  "exec_single_quoted_prefix",
			expected: []string{"C\tsh'"},
		},
		{
			fixture:  "map_values_separate",
			expected: []string{"C\tcore", "C\tfrontend", "C\tinfra"},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.fixture, func(t *testing.T) {
			for _, key := range driverEnvVars {
				t.Setenv(key, "")
			}

			assertx.MapContainsKey(t, fixtures, testCase.fixture)
			formatted := replayFixture(t, "bash", fixtures[testCase.fixture])

			var candidates []string

			for line := range strings.SplitSeq(formatted, "\n") {
				if strings.HasPrefix(line, "C\t") {
					candidates = append(candidates, line)
				}
			}

			assert.Equal(t, testCase.expected, candidates)
		})
	}
}

func replayFixture(t *testing.T, targetShell string, fixture conformanceFixture) string {
	t.Helper()

	t.Setenv("COMP_LINE", fixture.CompLine)
	t.Setenv("COMP_POINT", strconv.Itoa(len(fixture.CompLine)))

	session := completion.NewSession(targetShell, "")

	patched, err := session.Patch(fixture.Words)
	assert.NoError(t, err)

	toComplete := ""
	if len(patched) > 0 {
		toComplete = patched[len(patched)-1]
	}

	return session.Format(toComplete, resultFromFixture(fixture))
}

// loadCorpusFixtures reads every snapshot fixture from the embedded corpus.
func loadCorpusFixtures(t *testing.T) map[string]conformanceFixture {
	t.Helper()

	entries, err := fs.ReadDir(corpusFixtures, "testdata/corpus")
	assert.NoError(t, err)

	fixtures := make(map[string]conformanceFixture, len(entries))
	for _, entry := range entries {
		data, err := corpusFixtures.ReadFile("testdata/corpus/" + entry.Name())
		assert.NoError(t, err)

		var fixture conformanceFixture
		assert.NoError(t, json.Unmarshal(data, &fixture))

		fixtures[strings.TrimSuffix(entry.Name(), ".json")] = fixture
	}

	return fixtures
}

// resultFromFixture reconstructs the recorded engine result, mapping the
// fixture's directive bits back onto the engine vocabulary.
func resultFromFixture(fixture conformanceFixture) predict.Result {
	items := slicex.Map(fixture.Items, func(item conformanceItem) predict.Item {
		return predict.Item{
			Value:       item.Value,
			Display:     item.Display,
			Description: item.Description,
			Style:       item.Style,
			Tag:         item.Tag,
		}
	})

	var directive predict.Directive
	if fixture.Directives.Error {
		directive |= predict.DirectiveError
	}

	if fixture.Directives.KeepOrder {
		directive |= predict.DirectiveKeepOrder
	}

	if fixture.Directives.NoFileComp {
		directive |= predict.DirectiveNoFileCompletion
	}

	if fixture.Directives.NoSpace {
		directive |= predict.DirectiveNoSpace
	}

	return predict.Result{Items: items, Directive: directive, Usage: fixture.Usage}
}

// assertExportFraming verifies one export rendering against its fixture:
// single line, candidate field presence per §7.1 (value/display always,
// description/style/tag omitted when empty, display defaulted), and the
// always-complete directives object plus usage.
func assertExportFraming(t *testing.T, fixture conformanceFixture, formatted string) {
	t.Helper()

	assert.NotContains(t, formatted, "\n", "export framing must be a single line")
	assertx.NotHasSuffix(t, formatted, "\n", "export framing must not end with a newline")

	var decoded struct {
		Candidates []map[string]any `json:"candidates"`
		Directives struct {
			KeepOrder bool     `json:"keeporder"`
			Messages  []string `json:"messages"`
			NoPrefix  bool     `json:"noprefix"`
			NoSpace   bool     `json:"nospace"`
		} `json:"directives"`
		Usage string `json:"usage"`
	}

	assert.NoError(t, json.Unmarshal([]byte(formatted), &decoded))
	assert.Equal(t, len(fixture.Items), len(decoded.Candidates))

	for i, item := range fixture.Items {
		candidate := decoded.Candidates[i]

		assert.Equal(t, any(item.Value), candidate["value"])

		expectedDisplay := item.Display
		if expectedDisplay == "" {
			expectedDisplay = item.Value
		}

		assert.Equal(t, any(expectedDisplay), candidate["display"])

		assertOptionalJSONField(t, candidate, "description", item.Description)
		assertOptionalJSONField(t, candidate, "style", item.Style)
		assertOptionalJSONField(t, candidate, "tag", item.Tag)
	}

	assert.Equal(t, fixture.Directives.KeepOrder, decoded.Directives.KeepOrder)
	assert.Equal(t, fixture.Directives.NoSpace, decoded.Directives.NoSpace)
	assert.False(t, decoded.Directives.NoPrefix)

	expectedMessages := []string{}
	if fixture.Directives.Error {
		expectedMessages = append(expectedMessages, cmp.Or(fixture.Usage, "ERROR"))
	}

	assert.Equal(t, expectedMessages, decoded.Directives.Messages)
	assert.Equal(t, fixture.Usage, decoded.Usage)
}

// assertOptionalJSONField verifies the §7.1 field-presence rule for one
// optional candidate field: omitted when empty, equal to the value otherwise.
func assertOptionalJSONField(t *testing.T, candidate map[string]any, field string, value string) {
	t.Helper()

	if value == "" {
		assertx.NotMapContainsKey(t, candidate, field, "field %q must be omitted when empty", field)

		return
	}

	assert.Equal(t, any(value), candidate[field])
}
