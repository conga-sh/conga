package powershell_test

import (
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/completion/powershell"
	"github.com/conga-sh/conga/internal/completion/wire"
)

func plainCandidates() []wire.Candidate {
	return []wire.Candidate{
		{Value: "deploy", Display: "deploy", Description: "Deploy service to a cluster", Style: "blue", Tag: "commands"},
		{Value: "logs", Display: "logs"},
	}
}

func TestFormat_PlainPayload(t *testing.T) {
	t.Setenv("CONGA_COLOR", "0")

	output := powershell.Format("", wire.Directives{}, plainCandidates())

	assert.Equal(t,
		`{"candidates":[`+
			`{"value":"deploy ","display":"deploy (Deploy service to a cluster)","description":" ","style":"blue","tag":"commands"},`+
			`{"value":"logs ","display":"logs","description":" "}],`+
			`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		output)
}

func TestFormat_TrailingSpace(t *testing.T) {
	t.Run("appended by default", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		output := powershell.Format("", wire.Directives{}, []wire.Candidate{{Value: "deploy", Display: "deploy"}})

		assert.Contains(t, output, `"value":"deploy "`)
	})

	t.Run("suppressed for slash suffix", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		output := powershell.Format("", wire.Directives{}, []wire.Candidate{{Value: "dir/", Display: "dir/"}})

		assert.Contains(t, output, `"value":"dir/"`)
	})

	t.Run("suppressed for equals suffix", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		output := powershell.Format("", wire.Directives{}, []wire.Candidate{{Value: "team=", Display: "team="}})

		assert.Contains(t, output, `"value":"team="`)
	})

	t.Run("suppressed by the nospace directive", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		var directives wire.Directives
		directives.NoSpace.Add('*')

		output := powershell.Format("", directives, []wire.Candidate{{Value: "deploy", Display: "deploy"}})

		assert.Contains(t, output, `"value":"deploy"`)
	})
}

func TestFormat_MetaValueQuoting(t *testing.T) {
	t.Setenv("CONGA_COLOR", "0")

	candidates := []wire.Candidate{
		{Value: "plain", Display: "plain"},
		{Value: "foo bar", Display: "foo bar"},
		{Value: "it's", Display: "it's"},
		{Value: "a,b", Display: "a,b"},
		{Value: "it\u2019s", Display: "it\u2019s"},
		{Value: "\u2018x\u2019", Display: "\u2018x\u2019"},
		{Value: "\u201cx\u201d", Display: "\u201cx\u201d"},
		{Value: "@all", Display: "@all"},
		{Value: "\u2013x", Display: "\u2013x"},
		{Value: "\u2014x", Display: "\u2014x"},
		{Value: "\u2015x", Display: "\u2015x"},
		{Value: "a@b", Display: "a@b"},
		{Value: "a\u2013b", Display: "a\u2013b"},
	}

	output := powershell.Format("", wire.Directives{}, candidates)

	assert.Contains(t, output, `"value":"plain "`)
	assert.Contains(t, output, `"value":"'foo bar' "`)
	assert.Contains(t, output, `"value":"'it''s' "`)
	assert.Contains(t, output, `"value":"'a,b' "`)
	assert.Contains(t, output, "\"value\":\"'it\u2019\u2019s' \"")
	assert.Contains(t, output, "\"value\":\"'\u2018\u2018x\u2019\u2019' \"")
	assert.Contains(t, output, "\"value\":\"'\u201cx\u201d' \"")
	assert.Contains(t, output, `"value":"'@all' "`)
	assert.Contains(t, output, "\"value\":\"'\u2013x' \"")
	assert.Contains(t, output, "\"value\":\"'\u2014x' \"")
	assert.Contains(t, output, "\"value\":\"'\u2015x' \"")
	assert.Contains(t, output, `"value":"a@b "`)
	assert.Contains(t, output, "\"value\":\"a\u2013b \"")
}

func TestFormat_SanitizesFramingCharacters(t *testing.T) {
	t.Setenv("CONGA_COLOR", "0")

	candidates := []wire.Candidate{
		{Value: "a\nb\tc", Display: "x\ny", Description: "First\tline\nSecond"},
	}

	output := powershell.Format("", wire.Directives{}, candidates)

	assert.Contains(t, output, `"value":"'a b c' "`)
	assert.Contains(t, output, `"display":"x y (First line)"`)
}

func TestFormat_TrailingCarriageReturnRemovedFromValue(t *testing.T) {
	t.Setenv("CONGA_COLOR", "0")

	output := powershell.Format("", wire.Directives{}, []wire.Candidate{{Value: "prod\r", Display: "prod\r"}})

	assert.Contains(t, output, `"value":"prod "`)
	assert.Contains(t, output, `"display":"prod"`)
}

func TestFormat_TrailingNewlineAfterSlashKeepsNospace(t *testing.T) {
	t.Setenv("CONGA_COLOR", "0")

	output := powershell.Format("", wire.Directives{}, []wire.Candidate{{Value: "dir/\n", Display: "dir/\n"}})

	assert.Contains(t, output, `"value":"dir/"`)
}

func TestFormat_EmptyDisplayFallsBackToSpace(t *testing.T) {
	t.Setenv("CONGA_COLOR", "0")

	assert.Contains(t, powershell.Format("", wire.Directives{}, []wire.Candidate{{Value: "deploy"}}), `"display":" "`)
}

func TestFormat_DescriptionClampedToDefaultLength(t *testing.T) {
	t.Setenv("CONGA_COLOR", "0")

	long := strings.Repeat("x", 100)

	output := powershell.Format("", wire.Directives{}, []wire.Candidate{{Value: "item", Display: "item", Description: long}})

	assert.Contains(t, output, `"display":"item (`+strings.Repeat("x", 77)+`...)"`)
}

func TestFormat_IgnoresToComplete(t *testing.T) {
	t.Setenv("CONGA_COLOR", "0")

	bare := powershell.Format("", wire.Directives{}, plainCandidates())
	prefixed := powershell.Format("de", wire.Directives{}, plainCandidates())

	assert.Equal(t, bare, prefixed)
}

func TestFormat_CarriesDirectivesAndUsage(t *testing.T) {
	t.Setenv("CONGA_COLOR", "0")

	var directives wire.Directives

	directives.KeepOrder = true
	directives.Messages = []string{"usage: app <command>"}
	directives.Usage = "usage: app <command>"

	output := powershell.Format("", directives, nil)

	assert.Equal(t,
		`{"candidates":[],"directives":{"keeporder":true,"messages":["usage: app <command>"],"noprefix":false,"nospace":false},"usage":"usage: app <command>"}`,
		output)
}

func TestFormat_ColorEnabled(t *testing.T) {
	t.Setenv("CONGA_COLOR", "1")

	output := powershell.Format("", wire.Directives{}, plainCandidates())

	assert.Contains(t, output, `"display":"`+"`e[34mdeploy`e[2m (Deploy service to a cluster)`e[0m\"")
	assert.Contains(t, output, `"display":"logs"`)
	assert.Contains(t, output, `"sgr":"34"`)
}

func TestFormat_ColorEnabledUnstyledCandidate(t *testing.T) {
	t.Setenv("CONGA_COLOR", "1")

	output := powershell.Format("", wire.Directives{}, []wire.Candidate{{Value: "logs", Display: "logs", Description: "Stream logs"}})

	assert.Contains(t, output, `"display":"logs`+"`e[2m (Stream logs)`e[0m\"")
	_, hasSgr := extractCandidateField(t, output, "sgr")
	assert.False(t, hasSgr, "unstyled candidates must not carry an sgr field")
}

func TestFormat_ColorDisabledVariants(t *testing.T) {
	t.Setenv("CONGA_COLOR", "")
	t.Setenv("NO_COLOR", "")
	t.Setenv("CLICOLOR", "")

	const expected = `{"candidates":[` +
		`{"value":"deploy ","display":"deploy (Deploy service to a cluster)","description":" ","style":"blue","tag":"commands"},` +
		`{"value":"logs ","display":"logs","description":" "}],` +
		`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`

	t.Run("NO_COLOR", func(t *testing.T) {
		t.Setenv("NO_COLOR", "1")

		output := powershell.Format("", wire.Directives{}, plainCandidates())

		assert.Equal(t, expected, output)
	})

	t.Run("CLICOLOR=0", func(t *testing.T) {
		t.Setenv("CLICOLOR", "0")

		output := powershell.Format("", wire.Directives{}, plainCandidates())

		assert.Equal(t, expected, output)
	})
}

func TestFormat_TooltipMode(t *testing.T) {
	t.Run("color disabled", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")
		t.Setenv("CONGA_TOOLTIP", "1")

		output := powershell.Format("", wire.Directives{}, plainCandidates())

		assert.Contains(t, output, `"display":"deploy"`)
		assert.Contains(t, output, `"description":"Deploy service to a cluster"`)
		assert.Contains(t, output, `"display":"logs"`)
		assert.Contains(t, output, `"description":" "`)
	})

	t.Run("color enabled", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "1")
		t.Setenv("CONGA_TOOLTIP", "1")

		output := powershell.Format("", wire.Directives{}, plainCandidates())

		assert.Contains(t, output, `"display":"`+"`e[34mdeploy`e[0m\"")
		assert.Contains(t, output, `"description":"`+"`e[2mDeploy service to a cluster`e[0m\"")
	})
}

func TestFormat_TooltipDisabledKeepsDescriptionInListItemText(t *testing.T) {
	t.Setenv("CONGA_COLOR", "0")
	t.Setenv("CONGA_TOOLTIP", "0")

	output := powershell.Format("", wire.Directives{}, plainCandidates())

	assert.Contains(t, output, `"display":"deploy (Deploy service to a cluster)"`)
	assert.Contains(t, output, `"description":" "`)
}

func TestFormat_SgrVocabulary(t *testing.T) {
	t.Setenv("CONGA_COLOR", "1")

	candidates := []wire.Candidate{
		{Value: "a", Display: "a", Style: "bold red"},
		{Value: "b", Display: "b", Style: "#ff0000"},
		{Value: "c", Display: "c", Style: "bogus"},
	}

	output := powershell.Format("", wire.Directives{}, candidates)

	assert.Contains(t, output, `"sgr":"1;31"`)
	assert.Contains(t, output, `"sgr":"38;2;255;0;0"`)
	assert.NotContains(t, output, `"sgr":""`, "untranslatable styles must omit the sgr field")
}

func TestFormat_MixedSetTrailingSpaces(t *testing.T) {
	t.Run("mixed plain and quoted", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "data.csv", Display: "data.csv"},
			{Value: "data set.csv", Display: "data set.csv"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"data.csv ","display":"data.csv","description":" "},`+
				`{"value":"'data set.csv'","display":"data set.csv","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("mixed plain and quoted with flag prefix", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "--file=data.csv", Display: "data.csv"},
			{Value: "--file=data set.csv", Display: "data set.csv"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"--file=data.csv ","display":"data.csv","description":" "},`+
				`{"value":"'--file=data set.csv'","display":"data set.csv","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("mixed case folding", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "Data set.csv", Display: "Data set.csv"},
			{Value: "data.csv", Display: "data.csv"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"'Data set.csv'","display":"Data set.csv","description":" "},`+
				`{"value":"data.csv ","display":"data.csv","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("plain value continued with space", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "README", Display: "README"},
			{Value: "README (copy)", Display: "README (copy)"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"README","display":"README","description":" "},`+
				`{"value":"'README (copy)'","display":"README (copy)","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("plain value continued with space and flag prefix", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "--file=README", Display: "README"},
			{Value: "--file=README (copy)", Display: "README (copy)"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"--file=README","display":"README","description":" "},`+
				`{"value":"'--file=README (copy)'","display":"README (copy)","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("plain value continued with space case folding", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "readme", Display: "readme"},
			{Value: "README (copy)", Display: "README (copy)"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"readme","display":"readme","description":" "},`+
				`{"value":"'README (copy)'","display":"README (copy)","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})
}

func TestFormat_AllQuotedSet(t *testing.T) {
	t.Run("directory and file both quoted", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "My Dir/", Display: "My Dir/"},
			{Value: "My File.yaml", Display: "My File.yaml"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"'My Dir/'","display":"My Dir/","description":" "},`+
				`{"value":"'My File.yaml'","display":"My File.yaml","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("all quoted values that take a space keep it", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "My File.yaml", Display: "My File.yaml"},
			{Value: "My Other.yaml", Display: "My Other.yaml"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"'My File.yaml' ","display":"My File.yaml","description":" "},`+
				`{"value":"'My Other.yaml' ","display":"My Other.yaml","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("all quoted with nospace suffix directive", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		var directives wire.Directives
		directives.NoSpace.Add(':')

		candidates := []wire.Candidate{
			{Value: "My Tag:", Display: "My Tag:"},
			{Value: "My File.yaml", Display: "My File.yaml"},
		}

		output := powershell.Format("", directives, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"'My Tag:'","display":"My Tag:","description":" "},`+
				`{"value":"'My File.yaml'","display":"My File.yaml","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":true},"usage":""}`,
			output)
	})
}

func TestFormat_OtherSetsKeepTheirValues(t *testing.T) {
	t.Run("nothing quoted", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "datadir/", Display: "datadir/"},
			{Value: "data.csv", Display: "data.csv"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"datadir/","display":"datadir/","description":" "},`+
				`{"value":"data.csv ","display":"data.csv","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("no shared first character", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "a.yaml", Display: "a.yaml"},
			{Value: "c d.json", Display: "c d.json"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"a.yaml ","display":"a.yaml","description":" "},`+
				`{"value":"'c d.json' ","display":"c d.json","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("single quoted candidate", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "data set.csv", Display: "data set.csv"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"'data set.csv' ","display":"data set.csv","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})
}

func TestFormat_ListTextsNeverSharePrefix(t *testing.T) {
	t.Run("color enabled shared escape prefix", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "1")

		candidates := []wire.Candidate{
			{Value: "a.yaml", Display: "a.yaml", Style: "yellow"},
			{Value: "b.yaml", Display: "b.yaml", Style: "yellow"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"a.yaml ","display":" `+"`e[33ma.yaml`e[0m"+`","description":" ","style":"yellow","sgr":"33"},`+
				`{"value":"b.yaml ","display":"`+"`e[33mb.yaml`e[0m"+`","description":" ","style":"yellow","sgr":"33"}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("tooltip mode with color enabled shared escape prefix", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "1")
		t.Setenv("CONGA_TOOLTIP", "1")

		candidates := []wire.Candidate{
			{Value: "a.yaml", Display: "a.yaml", Description: "First", Style: "yellow"},
			{Value: "b.yaml", Display: "b.yaml", Description: "Second", Style: "yellow"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"a.yaml ","display":" `+"`e[33ma.yaml`e[0m"+`","description":"`+"`e[2mFirst`e[0m"+`","style":"yellow","sgr":"33"},`+
				`{"value":"b.yaml ","display":"`+"`e[33mb.yaml`e[0m"+`","description":"`+"`e[2mSecond`e[0m"+`","style":"yellow","sgr":"33"}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("color enabled styled and unstyled distinct prefixes", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "1")

		candidates := []wire.Candidate{
			{Value: "a.yaml", Display: "a.yaml", Style: "yellow"},
			{Value: "b.yaml", Display: "b.yaml"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"a.yaml ","display":"`+"`e[33ma.yaml`e[0m"+`","description":" ","style":"yellow","sgr":"33"},`+
				`{"value":"b.yaml ","display":"b.yaml","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("color disabled shared display prefix", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "eu", Display: "Region Europe"},
			{Value: "us", Display: "Region US"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"eu ","display":" Region Europe","description":" "},`+
				`{"value":"us ","display":"Region US","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("color disabled shared display prefix case folding", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "a", Display: "Region A"},
			{Value: "b", Display: "region B"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"a ","display":" Region A","description":" "},`+
				`{"value":"b ","display":"region B","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("color disabled shared utf16 high surrogate", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "up", Display: "🟢 up"},
			{Value: "down", Display: "🔴 down"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"up ","display":" 🟢 up","description":" "},`+
				`{"value":"down ","display":"🔴 down","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("color disabled distinct display prefixes", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "0")

		candidates := []wire.Candidate{
			{Value: "a.yaml", Display: "a.yaml"},
			{Value: "b.yaml", Display: "b.yaml"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"a.yaml ","display":"a.yaml","description":" "},`+
				`{"value":"b.yaml ","display":"b.yaml","description":" "}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})

	t.Run("single candidate unchanged with color", func(t *testing.T) {
		t.Setenv("CONGA_COLOR", "1")

		candidates := []wire.Candidate{
			{Value: "a.yaml", Display: "a.yaml", Style: "yellow"},
		}

		output := powershell.Format("", wire.Directives{}, candidates)

		assert.Equal(t,
			`{"candidates":[`+
				`{"value":"a.yaml ","display":"`+"`e[33ma.yaml`e[0m"+`","description":" ","style":"yellow","sgr":"33"}],`+
				`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			output)
	})
}

// extractCandidateField reports whether any candidate object in the payload
// carries the named field.
func extractCandidateField(t *testing.T, payload string, field string) (string, bool) {
	t.Helper()

	marker := `"` + field + `":`

	_, after, ok := strings.Cut(payload, marker)
	if !ok {
		return "", false
	}

	rest := after
	end := strings.IndexAny(rest, ",}!")

	if end == -1 {
		return rest, true
	}

	return strings.Trim(rest[:end], `"`), true
}
