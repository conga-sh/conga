package analyzer_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"
	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/conga-sh/conga/internal/analyzer"
)

func TestAnalyzer(t *testing.T) {
	t.Parallel()

	analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "./valid", "./invalid", "./anchorpkg", "./cascading", "./cascadingclean", "./cascadingnoflag", "./cascadingmasked", "./cascadinginnocent", "./cascadingambiguous", "./envprefixambiguous", "./completiondisabled", "./completionenabled", "./completionenabledstmt", "./completionmulti", "./completionescape", "./completionargeak", "./completionforeign", "./featuretypes", "./featurechecks", "./featureenabled", "./featuredisabled", "./featureenvvalid", "./featureenvabsence", "./featureenvconflict", "./featureenvcollision", "./featureimplicit", "./configconflict", "./configenvcollision", "./configenvdecoder", "./configenvnodecoder", "./configenvclean", "./configconflictsiblings", "./bootstrapclean", "./bootstrapnobootstrapper", "./bootstrapfeature", "./bootstraptype", "./bootstraprecursive", "./sessionroot", "./shortsambiguous", "./shortsdisabled", "./shortcollisions", "./shortpaircollision", "./shortsinnocent", "./shortversionlegal", "./versionchecks", "./enumtarget", "./enumtargetclean")
}

func TestAnalyzer_LeadingZeroBoundReportsNoteAndHintAsRelatedLines(t *testing.T) {
	t.Parallel()

	results := analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "./invalid")

	assert.Equal(t, 1, len(results))

	var related []string

	for _, diagnostic := range results[0].Diagnostics {
		if diagnostic.Message != `struct LeadingZeroRangeApp field Width: invalid integer min bound "010"` {
			continue
		}

		for _, information := range diagnostic.Related {
			related = append(related, information.Message)
		}
	}

	assert.Equal(t, []string{
		"note: a leading zero is ambiguous",
		"hint: write 0o10 for octal or 10 for decimal",
	}, related)
}

func TestAnalyzer_RangeBoundDiagnosticsCarryNoteAndHint(t *testing.T) {
	t.Parallel()

	results := analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "./rangenotes")

	assert.Equal(t, 1, len(results))

	related := map[string][]string{}

	for _, diagnostic := range results[0].Diagnostics {
		lines := make([]string, 0, len(diagnostic.Related))

		for _, information := range diagnostic.Related {
			lines = append(lines, information.Message)
		}

		related[diagnostic.Message] = lines
	}

	assert.Equal(t, map[string][]string{
		`struct RangeNotesApp field Syntax: invalid integer min bound "banana"`: {},
		`struct RangeNotesApp field Float: invalid float min bound "abc"`:       {},
		`struct RangeNotesApp field Duration: invalid duration min bound "1x"`:  {},
		`struct RangeNotesApp field Zero: invalid integer min bound "07"`: {
			"note: a leading zero is ambiguous",
			"hint: write 0o7 for octal or 7 for decimal",
		},
		`struct RangeNotesApp field Huge: invalid integer min bound "99999999999999999999"`: {
			"note: is out of range",
		},
		`struct RangeNotesApp field Narrow: invalid float max bound "1e39"`: {
			"note: is out of range",
		},
		`struct RangeNotesApp field Size: invalid byte size min bound "5XB"`: {
			"note: accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB",
		},
	}, related)
}

func TestAnalyzer_AlreadyDeclaredNotesPointAtEarlierDeclaration(t *testing.T) {
	t.Parallel()

	results := analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "./earlierdeclaration", "./shadowanchor")

	assert.Equal(t, 2, len(results))

	related := map[string][]string{}

	for _, result := range results {
		for _, diagnostic := range result.Diagnostics {
			lines := make([]string, 0, len(diagnostic.Related))

			for _, information := range diagnostic.Related {
				position := result.Pass.Fset.Position(information.Pos)

				lines = append(lines, fmt.Sprintf("%s:%d:%d %s", filepath.Base(position.Filename), position.Line, position.Column, information.Message))
			}

			related[diagnostic.Message] = lines
		}
	}

	assert.Equal(t, map[string][]string{
		"struct AncestorChild field Verbose: duplicate flag --verbose": {
			"earlierdeclaration.go:14:2 note: already declared by struct AncestorApp field Verbose on an ancestor command",
		},
		"struct SameCommandApp field Second: duplicate flag --mode": {
			"earlierdeclaration.go:30:2 note: already declared by field First",
		},
		"struct VersionJSONApp field Version: duplicate flag --json": {
			"earlierdeclaration.go:41:2 note: already declared by struct VersionJSONApp field JSON on an ancestor command; the built-in version command owns --json",
			"earlierdeclaration.go:42:2 hint: rename the ancestor flag or remove the VersionCommand field",
		},
		"struct DashArgsApp field Second: duplicate DashArgs field": {
			"earlierdeclaration.go:52:2 note: already declared by field First",
		},
		"struct RawArgsApp field Second: duplicate RawArgs field": {
			"earlierdeclaration.go:63:2 note: already declared by field First",
		},
		"struct ConfigFileApp field Secondary: duplicate ConfigFile field": {
			"earlierdeclaration.go:74:2 note: already declared by field Primary",
		},
		"struct ImplicitApp field Second: only one implicit command is allowed per command": {
			"earlierdeclaration.go:85:2 note: already declared by field First",
		},
		"struct FeaturesApp field Again: duplicate Features container": {
			"earlierdeclaration.go:104:2 note: already declared by gates",
		},
		`struct DuplicateFeatureSet field Alias: duplicate feature "name"`: {
			"earlierdeclaration.go:115:2 note: already declared by field Name",
		},
		"struct Child field Verbose: duplicate flag --verbose": {
			"shadowlib.go:14:2 note: already declared by struct Root field Verbose on an ancestor command",
		},
	}, related)
}
