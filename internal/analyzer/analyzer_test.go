package analyzer_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"
	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/conga-sh/conga/internal/analyzer"
	"github.com/conga-sh/conga/internal/assertx"
)

func TestAnalyzer(t *testing.T) {
	t.Parallel()

	analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "./valid", "./invalid", "./anchorpkg", "./cascading", "./cascadingclean", "./cascadingnoflag", "./cascadingmasked", "./cascadinginnocent", "./cascadingambiguous", "./cascadingoff", "./envprefixambiguous", "./completiondisabled", "./completionenabled", "./completionenabledstmt", "./completionmulti", "./completionescape", "./completionargeak", "./completionforeign", "./completionotherapp", "./completionconstarg", "./featuretypes", "./featurechecks", "./featureenabled", "./featuredisabled", "./featureenvvalid", "./featureenvabsence", "./featureenvconflict", "./featureenvcollision", "./featureimplicit", "./configconflict", "./configenvcollision", "./configenvdecoder", "./configenvnodecoder", "./configenvclean", "./configenvambiguous", "./configenvsubcmd", "./configenvinvalidroot", "./configconflictsiblings", "./bootstrapclean", "./bootstrapnobootstrapper", "./bootstrapfeature", "./bootstrapconfig", "./bootstraptype", "./bootstraprecursive", "./sessionroot", "./shortsambiguous", "./shortsambiguousconflict", "./shortsambiguouspair", "./shortsdisabled", "./shortcollisions", "./shortpaircollision", "./shortsinnocent", "./shortversionlegal", "./shortrepeated", "./shortsnegativerune", "./shortszerorune", "./shortsmaxrune", "./versionchecks", "./enumtarget", "./enumtargetclean", "./rangewidths", "./invalidnames", "./negatable", "./negatedflags", "./plainbytes", "./plainbytesclean", "./embeddedstructs", "./embeddedstructsclean", "./embeddedfeatures", "./embeddedfeaturesclean", "./tagspecsclean", "./tagspecs", "./tagspecsallow", "./shadowalias", "./mutationedges", "./constenvprefix", "./rawargsselfmap")
}

func TestAnalyzer_LeadingZeroBoundReportsNoteAsRelatedLine(t *testing.T) {
	t.Parallel()

	results := analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "./invalid")

	assertx.Len(t, results, 1)

	var related []string

	for _, diagnostic := range results[0].Diagnostics {
		if diagnostic.Message != `struct LeadingZeroRangeApp field Width: range min bound "010" is not a valid int` {
			continue
		}

		for _, information := range diagnostic.Related {
			related = append(related, information.Message)
		}
	}

	assert.Equal(t, []string{
		"note: a leading zero is only valid as part of a base prefix (0b, 0o, 0x)",
	}, related)
}

func TestAnalyzer_BootstrapConfigReportsNoteAsRelatedLine(t *testing.T) {
	t.Parallel()

	results := analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "./bootstrapconfig")

	assertx.Len(t, results, 1)

	var related []string

	for _, diagnostic := range results[0].Diagnostics {
		if diagnostic.Message != `struct BootstrapConfig field Dir: tag "bootstrap" cannot be combined with tag "config"` {
			continue
		}

		for _, information := range diagnostic.Related {
			related = append(related, information.Message)
		}
	}

	assert.Equal(t, []string{
		"note: bootstrap fields are read before config files load",
	}, related)
}

func TestAnalyzer_RangeBoundDiagnosticsCarryNoteAndHint(t *testing.T) {
	t.Parallel()

	results := analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "./rangenotes")

	assertx.Len(t, results, 1)

	related := map[string][]string{}

	for _, diagnostic := range results[0].Diagnostics {
		lines := make([]string, 0, len(diagnostic.Related))

		for _, information := range diagnostic.Related {
			lines = append(lines, information.Message)
		}

		related[diagnostic.Message] = lines
	}

	assert.Equal(t, map[string][]string{
		`struct RangeNotesApp field Syntax: range min bound "banana" is not a valid int`: {},
		`struct RangeNotesApp field Float: range min bound "abc" is not a valid float64`: {},
		`struct RangeNotesApp field Duration: invalid duration min bound "1x"`:           {},
		`struct RangeNotesApp field Zero: range min bound "07" is not a valid int`: {
			"note: a leading zero is only valid as part of a base prefix (0b, 0o, 0x)",
		},
		`struct RangeNotesApp field Huge: range min bound "99999999999999999999" is out of range for int`: {},
		`struct RangeNotesApp field Narrow: range max bound "1e39" is out of range for float32`:           {},
		`struct RangeNotesApp field Size: invalid byte size min bound "5XB"`: {
			"note: accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB",
		},
		`struct RangeNotesApp field LeadingZeroSize: invalid byte size min bound "010MB"`: {
			"note: a leading zero is not allowed",
		},
		`struct RangeNotesApp field Ambiguous: invalid byte size min bound "5KB"`: {
			`note: ambiguous byte size unit "KB" in "5KB"`,
			"hint: use kB (1000) or KiB (1024)",
		},
		`struct RangeNotesApp field Wide: range max bound "300" is out of range for int8`:     {},
		`struct RangeNotesApp field Negative: range min bound "-1" is not a valid uint16`:     {},
		`struct RangeNotesApp field Port: range max bound "70000" is out of range for uint16`: {},
		`struct RangeNotesApp field Late: duration max bound "9999999999h" is out of range`: {
			"note: max 2562047h47m16.854775807s",
		},
		`struct RangeNotesApp field Early: duration min bound "-9999999999h" is out of range`: {
			"note: min -2562047h47m16.854775808s",
		},
		`struct RangeNotesApp field Plenty: byte size max bound "99999999PB" is out of range`: {
			"note: max 9223372036854775807B (under 8EiB)",
		},
		`struct RangeNotesApp field Unit: invalid duration max bound "99999999999999999999x"`:                {},
		`struct RangeNotesApp field Countless: len max bound "99999999999999999999" is out of range for int`: {},
		`struct RangeNotesApp field NaN: range min bound "NaN" is not a number`:                              {},
	}, related)
}

func TestAnalyzer_AlreadyDeclaredNotesPointAtEarlierDeclaration(t *testing.T) {
	t.Parallel()

	results := analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "./earlierdeclaration", "./shadowanchor")

	assertx.Len(t, results, 2)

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

func TestAnalyzer_PlainByteSliceDiagnosticsCarryNoteAndHint(t *testing.T) {
	t.Parallel()

	results := analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "./plainbytes")

	assertx.Len(t, results, 1)

	related := map[string][]string{}

	for _, diagnostic := range results[0].Diagnostics {
		lines := make([]string, 0, len(diagnostic.Related))

		for _, information := range diagnostic.Related {
			lines = append(lines, information.Message)
		}

		related[diagnostic.Message] = lines
	}

	const (
		note = "note: a []byte value could be text, a list of numbers, or encoded bytes"
		docs = " (see https://docs.conga.sh/reference/domain-types/)"

		topUnnamedHint    = "hint: use conga.Bytes, encoded.Hex, encoded.Base64, conga.FileContent, or a named uint8 element type (type Octet uint8)" + docs
		topNamedHint      = "hint: implement encoding.TextUnmarshaler on the named type, or use conga.Bytes, encoded.Hex, encoded.Base64, conga.FileContent, or a named uint8 element type (type Octet uint8)" + docs
		nestedUnnamedHint = "hint: use conga.Bytes, encoded.Hex, encoded.Base64, conga.FileContent, or a named type implementing encoding.TextUnmarshaler" + docs
		nestedNamedHint   = "hint: implement encoding.TextUnmarshaler on the named type, or use conga.Bytes, encoded.Hex, encoded.Base64, or conga.FileContent" + docs
	)

	assert.Equal(t, map[string][]string{
		"struct RefusedFlags field Bytes: unsupported type []byte":                {note, topUnnamedHint},
		"struct RefusedFlags field Uint8s: unsupported type []byte":               {note, topUnnamedHint},
		"struct RefusedFlags field Aliased: unsupported type []byte":              {note, topUnnamedHint},
		"struct RefusedFlags field Named: unsupported type bar.Blob":              {note, topNamedHint},
		"struct RefusedFlags field Arg: unsupported type []byte":                  {note, topUnnamedHint},
		"struct RefusedFlags field Nested: unsupported element type []byte":       {note, nestedUnnamedHint},
		"struct RefusedFlags field NestedBlob: unsupported element type bar.Blob": {note, nestedNamedHint},
		"struct RefusedFlags field MapBytes: unsupported map value type []byte":   {note, nestedUnnamedHint},
		"struct RefusedFlags field MapBlob: unsupported map value type bar.Blob":  {note, nestedNamedHint},
		"struct OrderingFlags field LenOverflow: unsupported type []byte":         {note, topUnnamedHint},
		"struct OrderingFlags field RequiredDefault: unsupported type []byte":     {note, topUnnamedHint},
	}, related)
}

func TestAnalyzer_EmbeddedConflictsReportAtLaterFieldWithNoteAtEarlier(t *testing.T) {
	t.Parallel()

	results := analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "./embeddedstructs")

	assertx.Len(t, results, 1)

	conflicts := map[string][]string{}

	for _, result := range results {
		for _, diagnostic := range result.Diagnostics {
			switch diagnostic.Message {
			case "struct AncestorLeaf field CloudFlags.Region: duplicate flag --region",
				"struct TwiceApp field Twice.Other: duplicate flag --region",
				"struct Diamond field Right.Base.Region: duplicate flag --region",
				"struct DeployCmd field Zone: duplicate flag --zone":
			default:
				continue
			}

			position := result.Pass.Fset.Position(diagnostic.Pos)
			lines := make([]string, 0, 1+len(diagnostic.Related))
			lines = append(lines, fmt.Sprintf("%d:%d", position.Line, position.Column))

			for _, information := range diagnostic.Related {
				notePosition := result.Pass.Fset.Position(information.Pos)

				lines = append(lines, fmt.Sprintf("%d:%d %s", notePosition.Line, notePosition.Column, information.Message))
			}

			conflicts[diagnostic.Message] = lines
		}
	}

	assert.Equal(t, map[string][]string{
		// A root and a subcommand embed one struct.
		"struct AncestorLeaf field CloudFlags.Region: duplicate flag --region": {
			"32:2",
			"36:2 note: already declared by struct AncestorRoot field CloudFlags.Region on an ancestor command",
		},
		// Two fields inside one embedded struct.
		"struct TwiceApp field Twice.Other: duplicate flag --region": {
			"45:2",
			"44:2 note: already declared by field Twice.Region",
		},
		// One struct embedded through two embeds.
		"struct Diamond field Right.Base.Region: duplicate flag --region": {
			"66:2",
			"65:2 note: already declared by field Left.Base.Region",
		},
		// A struct embedded in the root and used as a subcommand.
		"struct DeployCmd field Zone: duplicate flag --zone": {
			"74:2",
			"78:2 note: already declared by struct Reused field DeployCmd.Zone on an ancestor command",
		},
	}, conflicts)
}

func TestAnalyzer_EmbeddedFeaturePositionsReportExpectedLocations(t *testing.T) {
	t.Parallel()

	results := analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "./embeddedfeatures")

	assertx.Len(t, results, 1)

	conflicts := map[string][]string{}

	for _, result := range results {
		for _, diagnostic := range result.Diagnostics {
			switch diagnostic.Message {
			case `struct diamond field secondEmbed.sharedBase.Fast: duplicate feature "fast"`,
				`struct foreignEmbedSet field BadTypeEmbed.Name: feature fields must be a bool or an integer, got string`,
				`struct ForeignFeatureSet field Second: duplicate feature "first"`:
			default:
				continue
			}

			position := result.Pass.Fset.Position(diagnostic.Pos)
			lines := make([]string, 0, 1+len(diagnostic.Related))
			lines = append(lines, fmt.Sprintf("%s:%d:%d", filepath.Base(position.Filename), position.Line, position.Column))

			for _, information := range diagnostic.Related {
				notePosition := result.Pass.Fset.Position(information.Pos)

				lines = append(lines, fmt.Sprintf("%s:%d:%d %s", filepath.Base(notePosition.Filename), notePosition.Line, notePosition.Column, information.Message))
			}

			conflicts[diagnostic.Message] = lines
		}
	}

	assert.Equal(t, map[string][]string{
		`struct diamond field secondEmbed.sharedBase.Fast: duplicate feature "fast"`: {
			"embeddedfeatures.go:44:2",
			"embeddedfeatures.go:43:2 note: already declared by field firstEmbed.sharedBase.Fast",
		},
		`struct foreignEmbedSet field BadTypeEmbed.Name: feature fields must be a bool or an integer, got string`: {
			"embeddedfeatures.go:200:22",
		},
		`struct ForeignFeatureSet field Second: duplicate feature "first"`: {
			"embeddedfeatures.go:217:9",
			"embeddedfeatureslib.go:12:2 note: already declared by field First",
		},
	}, conflicts)
}

func TestAnalyzer_TagSpecsMisspellingReportsHintAsRelatedLine(t *testing.T) {
	t.Parallel()

	results := analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "./tagspecs")

	assertx.Len(t, results, 1)

	var related []string

	for _, diagnostic := range results[0].Diagnostics {
		if diagnostic.Message != `struct MisspellApp field Imported: unknown struct tag "patern"` {
			continue
		}

		for _, information := range diagnostic.Related {
			related = append(related, information.Message)
		}
	}

	assert.Equal(t, []string{
		`hint: did you mean "pattern"?`,
	}, related)
}
