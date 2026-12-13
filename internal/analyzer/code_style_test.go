package analyzer_test

import (
	"flag"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/conga-sh/conga/internal/analyzer"
)

// TestCodeStyleAnalyzer runs the opt-in -code-style check on valid, invalid,
// and anchorless fixtures.
func TestCodeStyleAnalyzer(t *testing.T) {
	t.Parallel()

	analysistest.Run(t, analysistest.TestData(), newCodeStyleAnalyzer(), "./codestylevalid", "./codestyleinvalid", "./codestylenoanchor")
}

// TestCodeStyleAnalyzer_FlagOff verifies that -code-style is opt-in and emits
// nothing when the flag is disabled.
func TestCodeStyleAnalyzer_FlagOff(t *testing.T) {
	t.Parallel()

	analysistest.Run(t, analysistest.TestData(), analyzer.Analyzer, "./codestyleflagoff")
}

func newCodeStyleAnalyzer() *analysis.Analyzer {
	var flags flag.FlagSet
	flags.Bool("code-style", true, "check repository code-style rules")

	return &analysis.Analyzer{
		Name:     analyzer.Analyzer.Name,
		Doc:      analyzer.Analyzer.Doc,
		Run:      analyzer.Analyzer.Run,
		Requires: analyzer.Analyzer.Requires,
		Flags:    flags,
	}
}
