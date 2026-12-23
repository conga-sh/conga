package analyzer_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/conga-sh/conga/internal/analyzer"
)

// TestCodeStyleAnalyzer runs the repository code-style check on valid,
// invalid, and anchorless fixtures.
func TestCodeStyleAnalyzer(t *testing.T) {
	t.Parallel()

	analysistest.Run(t, analysistest.TestData(), analyzer.CodeStyle, "./codestylevalid", "./codestyleinvalid", "./codestylenoanchor")
}

// TestCodeStyleAnalyzer_DecoderPackage verifies that package decoder is exempt
// from the constant-choice rule, because it may not import internal/cond.
func TestCodeStyleAnalyzer_DecoderPackage(t *testing.T) {
	t.Parallel()

	analysistest.Run(t, analysistest.TestData(), analyzer.CodeStyle, "github.com/conga-sh/conga/decoder")
}
