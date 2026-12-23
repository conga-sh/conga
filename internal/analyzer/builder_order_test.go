package analyzer_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/conga-sh/conga/internal/analyzer"
)

// TestBuilderOrderAnalyzer runs the canonical builder call order check.
func TestBuilderOrderAnalyzer(t *testing.T) {
	t.Parallel()

	testData := analysistest.TestData()
	analysistest.Run(t, testData, analyzer.BuilderOrder, "./builderordervalid", "./builderorderinvalid")
}

// TestBuilderOrderAnalyzerFixes applies the suggested reorderings and compares
// the results against the golden files.
func TestBuilderOrderAnalyzerFixes(t *testing.T) {
	t.Parallel()

	analysistest.RunWithSuggestedFixes(t, analysistest.TestData(), analyzer.BuilderOrder, "./builderorderfix")
}
