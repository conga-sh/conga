package bash //nolint:testpackage // exercises the unexported session presentation state

import (
	"strconv"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/completion/wire"
	"github.com/conga-sh/conga/internal/sentinel"
)

func TestPatch_StashesWordbreakPrefixFromRawLine(t *testing.T) {
	line := `cloudctl deploy --env="pro`
	t.Setenv("COMP_LINE", line)
	t.Setenv("COMP_POINT", strconv.Itoa(len(line)))

	session := NewSession()

	patched, err := session.Patch([]string{"deploy", "--env=pro"})

	assert.NoError(t, err)
	assert.Equal(t, []string{"deploy", "--env=pro"}, patched)
	assert.True(t, session.active)
	assert.Equal(t, `--env=`, session.wordbreakPrefix)
	assert.Equal(t, byte('"'), session.openQuote)
	assert.Equal(t, "", session.compType, "unset COMP_TYPE must stash the empty raw value")
}

func TestPatch_StashesCompType(t *testing.T) {
	line := "cloudctl deploy --labels team="
	t.Setenv("COMP_LINE", line)
	t.Setenv("COMP_POINT", strconv.Itoa(len(line)))
	t.Setenv("COMP_TYPE", "63")

	session := NewSession()

	patched, err := session.Patch([]string{"deploy", "--labels", "team="})

	assert.NoError(t, err)
	assert.Equal(t, []string{"deploy", "--labels", "team="}, patched)
	assert.Equal(t, "63", session.compType)
	assert.Equal(t, "team=", session.wordbreakPrefix)
}

func TestPatch_UnparseableCompPointFallsBackToLineEnd(t *testing.T) {
	t.Setenv("COMP_LINE", "cloudctl deploy --env ")
	t.Setenv("COMP_POINT", "not-a-number")

	session := NewSession()

	patched, err := session.Patch(nil)

	assert.NoError(t, err)
	assert.Equal(t, []string{"deploy", "--env", ""}, patched)
}

func TestPatch_MultibyteTextBeforeByteCompPoint(t *testing.T) {
	line := "cloudctl deploy --label héé --env pr"
	t.Setenv("COMP_LINE", line)
	t.Setenv("COMP_POINT", strconv.Itoa(len(line)))

	session := NewSession()

	patched, err := session.Patch(nil)

	assert.NoError(t, err)
	assert.Equal(t, []string{"deploy", "--label", "héé", "--env", "pr"}, patched)
}

func TestPatch_EmptyLinePassesThrough(t *testing.T) {
	t.Setenv("COMP_LINE", "")
	t.Setenv("COMP_POINT", "0")

	session := NewSession()

	args := []string{"deploy"}

	patched, err := session.Patch(args)

	assert.NoError(t, err)
	assert.Equal(t, args, patched)
	assert.False(t, session.active)
}

func TestPatch_MissingPointPassesThrough(t *testing.T) {
	t.Setenv("COMP_LINE", "cloudctl deploy ")

	session := NewSession()

	args := []string{"deploy", ""}

	patched, err := session.Patch(args)

	assert.NoError(t, err)
	assert.Equal(t, args, patched)
	assert.False(t, session.active)
}

func TestPatch_RedirectPositionLeavesSessionInactive(t *testing.T) {
	line := "cloudctl deploy > "
	t.Setenv("COMP_LINE", line)
	t.Setenv("COMP_POINT", strconv.Itoa(len(line)))

	session := NewSession()

	patched, err := session.Patch([]string{"deploy", ">", ""})

	assert.Error(t, err)
	assert.IsError(t, err, sentinel.ErrRedirectTarget)
	assert.Zero(t, patched)
	assert.False(t, session.active)
}

func TestPatch_RedirectPositionWithoutTrailingSpace(t *testing.T) {
	line := "cloudctl deploy >"
	t.Setenv("COMP_LINE", line)
	t.Setenv("COMP_POINT", strconv.Itoa(len(line)))

	session := NewSession()

	patched, err := session.Patch([]string{"deploy", ">"})

	assert.Error(t, err)
	assert.IsError(t, err, sentinel.ErrRedirectTarget)
	assert.Zero(t, patched)
	assert.False(t, session.active)
}

func TestPatch_RedirectPositionResetsSessionState(t *testing.T) {
	line := `cloudctl deploy --env="pro`
	t.Setenv("COMP_LINE", line)
	t.Setenv("COMP_POINT", strconv.Itoa(len(line)))
	t.Setenv("COMP_TYPE", "63")

	session := NewSession()
	_, err := session.Patch([]string{"deploy", "--env=pro"})
	assert.NoError(t, err)
	assert.True(t, session.active)
	assert.Equal(t, "63", session.compType)
	assert.Equal(t, "--env=", session.wordbreakPrefix)
	assert.Equal(t, byte('"'), session.openQuote)

	line = "cloudctl deploy > "
	t.Setenv("COMP_LINE", line)
	t.Setenv("COMP_POINT", strconv.Itoa(len(line)))

	patched, err := session.Patch([]string{"deploy", ">", ""})

	assert.Error(t, err)
	assert.IsError(t, err, sentinel.ErrRedirectTarget)
	assert.Zero(t, patched)
	assert.False(t, session.active, "session.active must be false after redirect error")
	assert.Equal(t, "", session.compType, "session.compType must be empty after redirect error")
	assert.Equal(t, "", session.wordbreakPrefix, "session.wordbreakPrefix must be empty after redirect error")
	assert.Equal(t, byte(0), session.openQuote, "session.openQuote must be empty after redirect error")
}

func TestPatch_RedirectPositionMarksRedirectTarget(t *testing.T) {
	line := "cloudctl deploy > "
	t.Setenv("COMP_LINE", line)
	t.Setenv("COMP_POINT", strconv.Itoa(len(line)))

	session := NewSession()

	_, err := session.Patch([]string{"deploy", ">", ""})

	assert.IsError(t, err, sentinel.ErrRedirectTarget)
	assert.True(t, session.redirectTarget)
}

func TestPatch_WordPositionClearsRedirectTarget(t *testing.T) {
	line := "cloudctl deploy > "
	t.Setenv("COMP_LINE", line)
	t.Setenv("COMP_POINT", strconv.Itoa(len(line)))

	session := NewSession()
	_, err := session.Patch([]string{"deploy", ">", ""})
	assert.IsError(t, err, sentinel.ErrRedirectTarget)

	line = "cloudctl deploy > out.log "
	t.Setenv("COMP_LINE", line)
	t.Setenv("COMP_POINT", strconv.Itoa(len(line)))

	patched, err := session.Patch([]string{"deploy", ">", "out.log", ""})

	assert.NoError(t, err)
	assert.Equal(t, []string{"deploy", ""}, patched)
	assert.False(t, session.redirectTarget)
}

func TestPatch_CustomCompWordbreaksWithoutEquals(t *testing.T) {
	line := "cloudctl deploy --env=pro"
	t.Setenv("COMP_LINE", line)
	t.Setenv("COMP_POINT", strconv.Itoa(len(line)))
	t.Setenv("COMP_WORDBREAKS", " \t\n\"'><;|&(:")

	session := NewSession()

	patched, err := session.Patch([]string{"deploy", "--env=pro"})

	assert.NoError(t, err)
	assert.Equal(t, []string{"deploy", "--env=pro"}, patched)
	assert.Equal(t, "", session.wordbreakPrefix, "prefix should be empty when '=' is not in COMP_WORDBREAKS")

	output := session.Format("--env=pro", wire.Directives{}, []wire.Candidate{{Value: "--env=production"}})

	assert.Equal(t, "D\t\nC\t--env=production", output, "candidate should retain full flag when '=' is not a wordbreak")
}

func TestPatch_EmptyCompWordbreaksUsesDefault(t *testing.T) {
	line := "cloudctl deploy --env=pro"
	t.Setenv("COMP_LINE", line)
	t.Setenv("COMP_POINT", strconv.Itoa(len(line)))
	t.Setenv("COMP_WORDBREAKS", "")

	session := NewSession()

	patched, err := session.Patch([]string{"deploy", "--env=pro"})

	assert.NoError(t, err)
	assert.Equal(t, []string{"deploy", "--env=pro"}, patched)
	assert.Equal(t, "--env=", session.wordbreakPrefix)

	output := session.Format("--env=pro", wire.Directives{}, []wire.Candidate{{Value: "--env=production"}})

	assert.Equal(t, "D\t\nC\tproduction", output)
}

func TestSession_InterleavedInvocationsDoNotShareState(t *testing.T) {
	flagLine := "cloudctl deploy --env=pro"
	t.Setenv("COMP_LINE", flagLine)
	t.Setenv("COMP_POINT", strconv.Itoa(len(flagLine)))

	flagSession := NewSession()
	_, err := flagSession.Patch([]string{"deploy", "--env=pro"})
	assert.NoError(t, err)

	colonLine := "cloudctl deploy user:al"
	t.Setenv("COMP_LINE", colonLine)
	t.Setenv("COMP_POINT", strconv.Itoa(len(colonLine)))

	colonSession := NewSession()
	_, err = colonSession.Patch([]string{"deploy", "user:al"})
	assert.NoError(t, err)

	redirectLine := "cloudctl deploy > "
	t.Setenv("COMP_LINE", redirectLine)
	t.Setenv("COMP_POINT", strconv.Itoa(len(redirectLine)))

	redirectSession := NewSession()
	_, err = redirectSession.Patch([]string{"deploy", ">", ""})
	assert.IsError(t, err, sentinel.ErrRedirectTarget)

	tabsLine := "cloudctl deploy team="
	t.Setenv("COMP_LINE", tabsLine)
	t.Setenv("COMP_POINT", strconv.Itoa(len(tabsLine)))
	t.Setenv("COMP_TYPE", "63")

	tabsSession := NewSession()
	_, err = tabsSession.Patch([]string{"deploy", "team="})
	assert.NoError(t, err)

	flagOutput := flagSession.Format("--env=pro", wire.Directives{}, []wire.Candidate{{Value: "--env=production"}})
	assert.Equal(t, "D\t\nC\tproduction", flagOutput)

	colonOutput := colonSession.Format("user:al", wire.Directives{}, []wire.Candidate{{Value: "user:alice"}})
	assert.Equal(t, "D\t\nC\talice", colonOutput)

	redirectOutput := redirectSession.Format("", wire.Directives{}, []wire.Candidate{{Value: "deploy"}})
	assert.Equal(t, "D\tdefault", redirectOutput)

	tabsCandidates := []wire.Candidate{
		{Value: "team=core", Display: "core", Description: "Core team"},
		{Value: "team=ops", Display: "ops"},
	}
	tabsOutput := tabsSession.Format("team=", wire.Directives{}, tabsCandidates)
	assert.Equal(t, "D\tnoprefix nospace\nC\tcore\tteam=core\tCore team\nC\tops\tteam=ops\t", tabsOutput)
}

func TestPatch_TrailingPipeDoesNotPanic(t *testing.T) {
	line := "app |"
	t.Setenv("COMP_LINE", line)
	t.Setenv("COMP_POINT", strconv.Itoa(len(line)))

	session := NewSession()

	patched, err := session.Patch([]string{"--env", ""})

	assert.NoError(t, err)
	assert.Zero(t, patched)
	assert.True(t, session.active)
	assert.Equal(t, byte(0), session.openQuote)
}

func TestPatch_CompPointTruncatesLine(t *testing.T) {
	t.Run("mid-word point truncates to prefix", func(t *testing.T) {
		t.Setenv("COMP_LINE", "app deploy")
		t.Setenv("COMP_POINT", "7")

		session := NewSession()

		patched, err := session.Patch(nil)

		assert.NoError(t, err)
		assert.Equal(t, []string{"dep"}, patched)
	})

	t.Run("zero point yields empty line", func(t *testing.T) {
		t.Setenv("COMP_LINE", "app deploy")
		t.Setenv("COMP_POINT", "0")

		session := NewSession()

		patched, err := session.Patch([]string{"deploy"})

		assert.NoError(t, err)
		assert.Equal(t, []string{"deploy"}, patched)
		assert.False(t, session.active)
	})
}
