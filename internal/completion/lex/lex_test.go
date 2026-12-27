package lex_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/completion/lex"
)

// defaultWordbreaks mirrors bash's documented COMP_WORDBREAKS default.
const defaultWordbreaks = " \t\n\"'><=;|&(:"

// interactiveWordbreaks is the COMP_WORDBREAKS an interactive bash sets, which
// adds '@' to the documented default.
const interactiveWordbreaks = " \t\n\"'@><=;|&(:"

func TestParse_WordsSplitsOnWhitespace(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"cloudctl", "deploy", "staging"}, lex.Parse("cloudctl deploy staging").Words())
}

func TestParse_TrailingWhitespaceYieldsEmptyWord(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"cloudctl", "deploy", "--env", ""}, lex.Parse("cloudctl deploy --env ").Words())
}

func TestParse_EmptyLineYieldsSingleEmptyWord(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{""}, lex.Parse("").Words())
}

func TestParse_NoTrailingWhitespaceOmitsEmptyWord(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"cloudctl", "deploy", "--env="}, lex.Parse("cloudctl deploy --env=").Words())
}

func TestParse_EscapedTrailingSpaceStaysInWord(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"app", "foo "}, lex.Parse(`app foo\ `).Words())
}

func TestParse_TrailingSpaceInsideSingleQuoteStaysInWord(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"app", "--env", "a b "}, lex.Parse(`app --env 'a b `).Words())
}

func TestParse_TrailingSpaceInsideDoubleQuoteStaysInWord(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"app", "--env", "a b "}, lex.Parse(`app --env "a b `).Words())
}

func TestParse_EscapedBackslashThenSpaceYieldsEmptyWord(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"app", `a\`, ""}, lex.Parse(`app a\\ `).Words())
}

func TestParse_UnclosedQuoteRecordsOpenQuote(t *testing.T) {
	t.Parallel()

	line := lex.Parse(`app --env="my`)

	assert.Equal(t, byte('"'), line.Tokens[1].OpenQuote)
}

func TestParse_ClosedQuoteRecordsNoOpenQuote(t *testing.T) {
	t.Parallel()

	line := lex.Parse(`app 'my env'`)

	assert.Equal(t, byte(0), line.Tokens[1].OpenQuote)
}

func TestParse_SingleQuotesResolveAndPreserveRaw(t *testing.T) {
	t.Parallel()

	line := lex.Parse("cloudctl deploy --env 'qa test'")

	assert.Equal(t, []string{"cloudctl", "deploy", "--env", "qa test"}, line.Words())
	assert.Equal(t, "'qa test'", line.Tokens[3].Raw)
}

func TestParse_DoubleQuotesResolveWithEscapes(t *testing.T) {
	t.Parallel()

	line := lex.Parse(`cloudctl "a\"b\$c"`)

	assert.Equal(t, []string{"cloudctl", `a"b$c`}, line.Words())
	assert.Equal(t, `"a\"b\$c"`, line.Tokens[1].Raw)
}

func TestParse_DoubleQuotesEscapedQuotePreservesRawAndValue(t *testing.T) {
	t.Parallel()

	line := lex.Parse(`cloudctl "a\"b"`)

	assert.Equal(t, `a"b`, line.Tokens[1].Value)
	assert.Equal(t, `"a\"b"`, line.Tokens[1].Raw)
}

func TestParse_DoubleQuotesEscapedBackslashPreservesRawAndValue(t *testing.T) {
	t.Parallel()

	line := lex.Parse(`cloudctl "a\\b"`)

	assert.Equal(t, `a\b`, line.Tokens[1].Value)
	assert.Equal(t, `"a\\b"`, line.Tokens[1].Raw)
}

func TestParse_DoubleQuotesBackslashNewlineContinuation(t *testing.T) {
	t.Parallel()

	line := lex.Parse("cloudctl \"a\\\nb\"")

	assert.Equal(t, "ab", line.Tokens[1].Value)
	assert.Equal(t, "\"a\\\nb\"", line.Tokens[1].Raw)
}

func TestParse_UnquotedBackslashEscapesAnyCharacter(t *testing.T) {
	t.Parallel()

	line := lex.Parse(`cloudctl a\ b\"c`)

	assert.Equal(t, []string{"cloudctl", `a b"c`}, line.Words())
	assert.Equal(t, `a\ b\"c`, line.Tokens[1].Raw)
}

func TestParse_UnquotedBackslashSpacePreservesRawAndValue(t *testing.T) {
	t.Parallel()

	line := lex.Parse(`cloudctl a\ b`)

	assert.Equal(t, "a b", line.Tokens[1].Value)
	assert.Equal(t, `a\ b`, line.Tokens[1].Raw)
}

func TestParse_UnquotedBackslashNewlineContinuation(t *testing.T) {
	t.Parallel()

	line := lex.Parse("cloudctl a\\\nb")

	assert.Equal(t, "ab", line.Tokens[1].Value)
	assert.Equal(t, "a\\\nb", line.Tokens[1].Raw)
}

func TestParse_TrailingBackslash(t *testing.T) {
	t.Parallel()

	t.Run("unquoted", func(t *testing.T) {
		t.Parallel()

		line := lex.Parse(`app a\`)

		assert.Equal(t, []string{"app", `a\`}, line.Words())
		assert.Equal(t, `a\`, line.Tokens[1].Raw)
		assert.Equal(t, byte(0), line.Tokens[1].OpenQuote)
	})

	t.Run("inside double quotes", func(t *testing.T) {
		t.Parallel()

		line := lex.Parse(`app "a\`)

		assert.Equal(t, []string{"app", `a\`}, line.Words())
		assert.Equal(t, `"a\`, line.Tokens[1].Raw)
		assert.Equal(t, byte('"'), line.Tokens[1].OpenQuote)
	})
}

func TestParse_DoubleQuotesKeepOtherBackslashes(t *testing.T) {
	t.Parallel()

	line := lex.Parse(`app "a\xb`)

	assert.Equal(t, []string{"app", `a\xb`}, line.Words())
	assert.Equal(t, `"a\xb`, line.Tokens[1].Raw)
	assert.Equal(t, byte('"'), line.Tokens[1].OpenQuote)
}

func TestParse_UnclosedDoubleQuoteToleratesToEnd(t *testing.T) {
	t.Parallel()

	line := lex.Parse(`cloudctl deploy --env="pro`)

	assert.Equal(t, []string{"cloudctl", "deploy", "--env=pro"}, line.Words())
	assert.Equal(t, `--env="pro`, line.Tokens[2].Raw)
}

func TestParse_UnclosedSingleQuoteToleratesToEnd(t *testing.T) {
	t.Parallel()

	line := lex.Parse("cloudctl deploy --env='pro")

	assert.Equal(t, []string{"cloudctl", "deploy", "--env=pro"}, line.Words())
	assert.Equal(t, "--env='pro", line.Tokens[2].Raw)
}

func TestParse_MidWordQuoteOpensQuotedRegion(t *testing.T) {
	t.Parallel()

	line := lex.Parse(`cloudctl deploy --env="pro"duction`)

	assert.Equal(t, []string{"cloudctl", "deploy", `--env=production`}, line.Words())
	assert.Equal(t, `--env="pro"duction`, line.Tokens[2].Raw)
}

func TestParse_RedirectAndTargetAreClassified(t *testing.T) {
	t.Parallel()

	line := lex.Parse("cloudctl deploy > /tmp/out.log")

	redirect := line.Tokens[2]
	assert.Equal(t, lex.Redirect, redirect.Kind)
	assert.Equal(t, ">", redirect.Value)
	assert.Equal(t, []string{"cloudctl", "deploy", "/tmp/out.log"}, line.Words())
}

func TestParse_RedirectFormsLongestMatch(t *testing.T) {
	t.Parallel()

	for command, expected := range map[string]string{
		"cloudctl a > /tmp/f":   ">",
		"cloudctl a >> /tmp/f":  ">>",
		"cloudctl a <> /tmp/f":  "<>",
		"cloudctl a <<< w":      "<<<",
		"cloudctl a <& 2":       "<&",
		"cloudctl a &> /tmp/f":  "&>",
		"cloudctl a >& /tmp/f":  ">&",
		"cloudctl a &>> /tmp/f": "&>>",
	} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()

			redirects := []lex.Token{}

			for _, token := range lex.Parse(command).Tokens {
				if token.Kind == lex.Redirect {
					redirects = append(redirects, token)
				}
			}

			assertx.Len(t, redirects, 1, "expected exactly one redirect in %q", command)
			assert.Equal(t, expected, redirects[0].Value)
		})
	}
}

func TestParse_FdNumberFoldsIntoRedirect(t *testing.T) {
	t.Parallel()

	line := lex.Parse("cloudctl deploy 2> /tmp/err.log")

	redirect := line.Tokens[2]
	assert.Equal(t, lex.Redirect, redirect.Kind)
	assert.Equal(t, "2>", redirect.Raw)
	assert.Equal(t, []string{"cloudctl", "deploy", "/tmp/err.log"}, line.Words())

	assert.Equal(t, "0>", lex.Parse("app 0> /tmp/in").Tokens[1].Raw)
	assert.Equal(t, "9>", lex.Parse("app 9> /tmp/fd9").Tokens[1].Raw)
}

func TestParse_MidWordRedirectSplitsWord(t *testing.T) {
	t.Parallel()

	line := lex.Parse("cloudctl deploy>log")

	assert.Equal(t, []string{"cloudctl", "deploy", "log"}, line.Words())
	assert.Equal(t, lex.Redirect, line.Tokens[2].Kind)
}

func TestParse_NonDigitPrefixFlushesWordBeforeRedirect(t *testing.T) {
	t.Parallel()

	line := lex.Parse("cloudctl deploy>x")

	assert.Equal(t, lex.Redirect, line.Tokens[2].Kind)
	assert.Equal(t, []string{"cloudctl", "deploy", "x"}, line.Words())
}

func TestParse_PipesAndSeparatorsClassify(t *testing.T) {
	t.Parallel()

	line := lex.Parse("echo foo | cloudctl dep && echo done")

	assert.Equal(t, lex.Pipe, line.Tokens[2].Kind)
	assert.Equal(t, lex.Separator, line.Tokens[5].Kind)
	assert.Equal(t, "|&", lex.Parse("a |& b").Tokens[1].Value)
	assert.Equal(t, "&&", lex.Parse("a && b").Tokens[1].Value)
	assert.Equal(t, "||", lex.Parse("a || b").Tokens[1].Value)
}

func TestParse_CommentConsumesRestOfLine(t *testing.T) {
	t.Parallel()

	line := lex.Parse("cloudctl deploy # trailing comment > redirect")

	assert.Equal(t, []string{"cloudctl", "deploy"}, line.Words())
	assert.False(t, line.RedirectAtEnd())
}

func TestParse_HashMidWordIsLiteral(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"cloudctl", "deploy", "--tag", "a#b"}, lex.Parse("cloudctl deploy --tag a#b").Words())
}

func TestCurrentPipeline_IsolatesLastSegment(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"cloudctl", "dep"}, lex.Parse("echo foo | cloudctl dep").CurrentPipeline().Words())
}

func TestCurrentPipeline_SeparatorSegments(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"cd", "/tmp"}, lex.Parse("echo foo; cloudctl dep && cd /tmp").CurrentPipeline().Words())
}

func TestCurrentPipeline_WithoutDelimiterReturnsAll(t *testing.T) {
	t.Parallel()

	line := lex.Parse("cloudctl deploy --env production")

	assert.Equal(t, []string{"cloudctl", "deploy", "--env", "production"}, line.CurrentPipeline().Words())
}

func TestWithoutRedirects_DropsOperatorAndTarget(t *testing.T) {
	t.Parallel()

	line := lex.Parse("corpusctl deploy > /tmp/output.log --env ")

	assert.Equal(t, []string{"corpusctl", "deploy", "--env", ""}, line.WithoutRedirects().Words())
}

func TestWithoutRedirects_DropsAttachedTarget(t *testing.T) {
	t.Parallel()

	line := lex.Parse("cloudctl deploy >/tmp/out.log --env st")

	assert.Equal(t, []string{"cloudctl", "deploy", "--env", "st"}, filteredWords(line))
}

func TestWithoutRedirects_KeepsLaterRedirectTargetAfterEarlierRedirect(t *testing.T) {
	t.Parallel()

	line := lex.Parse("cloudctl > /tmp/a.log deploy > /tmp/b.log --env ")

	assert.Equal(t, []string{"cloudctl", "deploy", "--env", ""}, filteredWords(line))
}

func TestRedirectAtEnd_TrueWhenCursorFollowsRedirect(t *testing.T) {
	t.Parallel()

	assert.True(t, lex.Parse("cloudctl deploy > ").RedirectAtEnd())
	assert.True(t, lex.Parse("cloudctl deploy >").RedirectAtEnd())
	assert.True(t, lex.Parse("> ").RedirectAtEnd())
}

func TestRedirectAtEnd_FalseForWordCompletion(t *testing.T) {
	t.Parallel()

	assert.False(t, lex.Parse("cloudctl deploy --env ").RedirectAtEnd())
	assert.False(t, lex.Parse("cloudctl deploy > /tmp/out --env ").RedirectAtEnd())
	assert.False(t, lex.Parse("echo > /tmp/a | cloudctl dep").RedirectAtEnd())
}

func TestWordbreakPrefix_AttachedSeparator(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "--env=", lex.Parse("cloudctl deploy --env=").WordbreakPrefix(defaultWordbreaks))
}

func TestWordbreakPrefix_UnclosedQuoteStartsReplacement(t *testing.T) {
	t.Parallel()

	assert.Equal(t, `--env=`, lex.Parse(`cloudctl deploy --env="pro`).WordbreakPrefix(defaultWordbreaks))
}

func TestWordbreakPrefix_QuotedWordbreakIgnored(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "", lex.Parse(`cloudctl --kubeconfig "My Dir/in`).WordbreakPrefix(defaultWordbreaks))
}

func TestWordbreakPrefix_EscapedWordbreakIgnored(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "", lex.Parse(`cloudctl --kubeconfig My\ Dir/in`).WordbreakPrefix(defaultWordbreaks))
}

func TestWordbreakPrefix_ClosedQuoteThenWordbreak(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "a b=", lex.Parse(`cloudctl --labels 'a b'=x`).WordbreakPrefix(defaultWordbreaks))
}

func TestWordbreakPrefix_EscapedNewlineIsLineContinuation(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "--env=ab=", lex.Parse("cloudctl --env=a\\\nb=x").WordbreakPrefix(defaultWordbreaks))
}

func TestWordbreakPrefix_DoubleQuotedEscapedNewlineIsLineContinuation(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "ab=", lex.Parse("cloudctl --labels \"a\\\nb\"=x").WordbreakPrefix(defaultWordbreaks))
}

func TestWordbreakPrefix_EscapedQuote(t *testing.T) {
	t.Parallel()

	line := lex.Parse(`cloudctl deploy --env=\"pro`)

	assert.Equal(t, `--env=\"pro`, line.Tokens[2].Raw)
	assert.Equal(t, `--env=`, line.WordbreakPrefix(defaultWordbreaks))
}

func TestWordbreakPrefix_MapKeySeparator(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "team=", lex.Parse("cloudctl deploy --labels team=").WordbreakPrefix(defaultWordbreaks))
}

func TestWordbreakPrefix_NoneWithoutWordbreakRune(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "", lex.Parse("cloudctl deploy prod-").WordbreakPrefix(defaultWordbreaks))
	assert.Equal(t, "", lex.Parse("cloudctl ").WordbreakPrefix(defaultWordbreaks))
}

func TestWordbreakPrefix_EmptyAfterOperator(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "", lex.Parse("cloudctl deploy >").WordbreakPrefix(defaultWordbreaks))
}

func TestWordbreakPrefix_SingleQuoteInsideDoubleQuoteStaysQuoted(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "--env=", lex.Parse(`app --env="a'b=c`).WordbreakPrefix(defaultWordbreaks))
}

func TestWordbreakPrefix_UnclosedSingleQuoteKeepsWordbreakQuoted(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "--env=", lex.Parse(`app --env='a=b`).WordbreakPrefix(defaultWordbreaks))
}

func TestWordbreakPrefix_TrailingBackslash(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "", lex.Parse(`app a\`).WordbreakPrefix(defaultWordbreaks))
	assert.Equal(t, "--env=", lex.Parse(`app --env="a\`).WordbreakPrefix(defaultWordbreaks))
}

func TestWordbreakPrefix_FirstWordbreakRune(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "--env=", lex.Parse("app --env=pro").WordbreakPrefix("=:"))
}

// The '@' cases cover, for both WordbreakPrefix and LastWordbreakPrefix, its
// position in the last word (first, inside, after '='), a later break, and '@'
// not in the set. An open quote and a quoted or escaped '@' apply only to
// WordbreakPrefix, because LastWordbreakPrefix takes a word with quotes
// already resolved.
func TestWordbreakPrefix_AtSignIsReplaced(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "", lex.Parse("cloudctl --data @b").WordbreakPrefix(interactiveWordbreaks))
	assert.Equal(t, "@types/node", lex.Parse("cloudctl add @types/node@1").WordbreakPrefix(interactiveWordbreaks))
	assert.Equal(t, "--data=", lex.Parse("cloudctl --data=@b").WordbreakPrefix(interactiveWordbreaks))
}

func TestWordbreakPrefix_AtSignKept(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "a@b:", lex.Parse("cloudctl a@b:").WordbreakPrefix(interactiveWordbreaks))
	assert.Equal(t, "@", lex.Parse(`cloudctl @"b`).WordbreakPrefix(interactiveWordbreaks))
	assert.Equal(t, "", lex.Parse(`cloudctl "pkg@1`).WordbreakPrefix(interactiveWordbreaks))
	assert.Equal(t, "", lex.Parse(`cloudctl pkg\@1`).WordbreakPrefix(interactiveWordbreaks))
	assert.Equal(t, "", lex.Parse("cloudctl --image pkg@1").WordbreakPrefix(defaultWordbreaks))
}

func TestLastWordbreakPrefix_AtSignIsReplaced(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "@types/node", lex.LastWordbreakPrefix("@types/node@1", interactiveWordbreaks))
	assert.Equal(t, "", lex.LastWordbreakPrefix("@b", interactiveWordbreaks))
	assert.Equal(t, "--data=", lex.LastWordbreakPrefix("--data=@b", interactiveWordbreaks))
}

func TestLastWordbreakPrefix_AtSignKept(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "a@b:", lex.LastWordbreakPrefix("a@b:", interactiveWordbreaks))
	assert.Equal(t, "", lex.LastWordbreakPrefix("pkg@1", defaultWordbreaks))
}

func TestWords_PreservesEngineOrderForAliasAndFlagRuns(t *testing.T) {
	t.Parallel()

	line := lex.Parse("cloudctl d --env production --cluster prod-")

	assert.Equal(t, []string{"cloudctl", "d", "--env", "production", "--cluster", "prod-"}, line.Words())
}

// filteredWords restates the patch pipeline: isolate, filter, extract.
func filteredWords(line lex.Line) []string {
	return line.CurrentPipeline().WithoutRedirects().Words()
}

func TestWordsUpTo(t *testing.T) {
	t.Parallel()

	t.Run("empty line", func(t *testing.T) {
		t.Parallel()

		words := lex.WordsUpTo("", 0)

		assert.Equal(t, []string{""}, words)
	})

	t.Run("cursor at end of single word", func(t *testing.T) {
		t.Parallel()

		line := "myapp"

		words := lex.WordsUpTo(line, len(line))

		assert.Equal(t, []string{"myapp"}, words)
	})

	t.Run("cursor after space following word", func(t *testing.T) {
		t.Parallel()

		line := "myapp "

		words := lex.WordsUpTo(line, len(line))

		assert.Equal(t, []string{"myapp", ""}, words)
	})

	t.Run("cursor in middle of last word", func(t *testing.T) {
		t.Parallel()

		line := "myapp deploy --env=prod"

		words := lex.WordsUpTo(line, len("myapp deploy --en"))

		assert.Equal(t, []string{"myapp", "deploy", "--en"}, words)
	})

	t.Run("multiple consecutive spaces", func(t *testing.T) {
		t.Parallel()

		line := "myapp   deploy   "

		words := lex.WordsUpTo(line, len(line))

		assert.Equal(t, []string{"myapp", "deploy", ""}, words)
	})

	t.Run("single quoted string with spaces", func(t *testing.T) {
		t.Parallel()

		line := "myapp 'hello world' "

		words := lex.WordsUpTo(line, len(line))

		assert.Equal(t, []string{"myapp", "hello world", ""}, words)
	})

	t.Run("double quoted string with escaped quotes", func(t *testing.T) {
		t.Parallel()

		line := `myapp "say \"hi\"" `

		words := lex.WordsUpTo(line, len(line))

		assert.Equal(t, []string{"myapp", `say "hi"`, ""}, words)
	})

	t.Run("backslash escaped space outside quotes", func(t *testing.T) {
		t.Parallel()

		line := `myapp hello\ world `

		words := lex.WordsUpTo(line, len(line))

		assert.Equal(t, []string{"myapp", "hello world", ""}, words)
	})

	t.Run("cursor clamped when point is negative", func(t *testing.T) {
		t.Parallel()

		line := "myapp deploy"

		words := lex.WordsUpTo(line, -5)

		assert.Equal(t, []string{""}, words)
	})

	t.Run("cursor clamped when point exceeds length", func(t *testing.T) {
		t.Parallel()

		line := "myapp deploy"

		words := lex.WordsUpTo(line, 100)

		assert.Equal(t, []string{"myapp", "deploy"}, words)
	})

	t.Run("attached flag with equal sign", func(t *testing.T) {
		t.Parallel()

		line := "myapp --format="

		words := lex.WordsUpTo(line, len(line))

		assert.Equal(t, []string{"myapp", "--format="}, words)
	})
}
