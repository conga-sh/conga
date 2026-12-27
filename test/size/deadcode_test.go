//go:build sizetest

package size_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

const (
	minimalExamplePath    = "../../_examples/01-minimal-hello"
	versionExamplePath    = "../../_examples/10-builtins-help-version"
	whyExamplePath        = "../../_examples/13-twelve-factor-precedence"
	completionExamplePath = "../../_examples/19-shell-completion"
)

func TestMinimalHello_DotenvPayloadEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for _, symbol := range []string{
		"github.com/conga-sh/conga/internal/dotenv.LoadWithOrigins",
		"github.com/conga-sh/conga/internal/dotenv.loadDefaultHierarchy",
		"github.com/conga-sh/conga/internal/dotenv.loadSingleFile",
	} {
		assert.False(t, symbols[symbol], "linker must drop the dotenv loader payload: "+symbol)
	}
}

func TestMinimalHello_ConfigResolverEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for symbol := range symbols {
		assert.NotContains(t, symbol, "internal/configengine.Resolver.", "linker must drop the config resolver: "+symbol)
		assert.NotContains(t, symbol, "ConfigKeyOverlaps", "linker must drop the config key overlap check: "+symbol)
		assert.NotContains(t, symbol, "commandConfigSections", "linker must drop the config key overlap check: "+symbol)
	}
}

// Every interface type compiles its own copy of reflect.TypeAssert, so linked
// code asserts on Value.Interface() instead (see assertValueOrPointer in
// internal/spec).
func TestMinimalHello_TypeAssertEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for symbol := range symbols {
		assert.NotContains(t, symbol, "reflect..dict.TypeAssert[", "linker must drop reflect.TypeAssert: "+symbol)
	}
}

// url.URL support is opt-in through uri.RegisterURL, so the minimal example
// links none of net/url, net/netip and unique.
func TestMinimalHello_URLEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for symbol := range symbols {
		for _, prefix := range []string{"net/url.", "net/netip.", "unique."} {
			assertx.NotHasPrefix(t, symbol, prefix, "linker must drop URL support: %s", symbol)
		}
	}
}

// The decoder package has no package-level initializers and the registry stores
// decoders as any, so the minimal example links none of its symbols.
func TestMinimalHello_DecoderPackageEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for symbol := range symbols {
		assertx.NotHasPrefix(
			t,
			symbol,
			"github.com/conga-sh/conga/decoder.",
			"linker must drop the decoder package: %s",
			symbol,
		)
	}
}

func TestMinimalHello_BootstrapDocumentEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for symbol := range symbols {
		assert.NotContains(t, symbol, "ConfigDocument).validate", "linker must drop bootstrap document validation: "+symbol)
		assert.NotContains(t, symbol, "ConfigBuilder", "linker must drop the bootstrap document builder: "+symbol)
	}
}

func TestMinimalHello_WhyEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for symbol := range symbols {
		assert.NotContains(t, symbol, "internal/why.", "linker must drop the why report: "+symbol)
		assert.NotContains(t, symbol, "lookupMapProvenance", "linker must drop the map provenance lookup: "+symbol)
	}
}

func TestMinimalHello_BytesAndEncodedEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for symbol := range symbols {
		assert.NotContains(t, symbol, "conga.Bytes.", "linker must drop conga.Bytes value methods: "+symbol)
		assert.NotContains(t, symbol, "conga.(*Bytes).", "linker must drop conga.Bytes pointer methods: "+symbol)
		assertx.NotHasPrefix(t, symbol, "encoding/hex.", "linker must drop encoding/hex: %s", symbol)
		assertx.NotHasPrefix(t, symbol, "encoding/base64.", "linker must drop encoding/base64: %s", symbol)
	}
}

func TestMinimalHello_DiagnosticEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for symbol := range symbols {
		assert.NotContains(t, symbol, "conga.Diagnostic", "linker must drop the Diagnostic methods: "+symbol)
		assert.NotContains(t, symbol, "errlines.Plain", "linker must drop the plain error renderer: "+symbol)
		assert.NotContains(t, symbol, "errlines.AppendJSON", "linker must drop the JSON error marshaler: "+symbol)
		assert.NotContains(t, symbol, "errlines.AppendText", "linker must drop the text error marshaler: "+symbol)
	}
}

func TestMinimalHello_ErrorBuilderEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	// lookupMapProvenance is guarded in TestMinimalHello_WhyEliminated above.
	for symbol := range symbols {
		assert.NotContains(t, symbol, "conga.ErrorBuilder", "linker must drop ErrorBuilder: "+symbol)
		assert.NotContains(t, symbol, "inputValue", "linker must drop Input markers: "+symbol)
	}
}

func TestMinimalHello_UnusedReachableMethodsEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	// Calling reflect.Type.MethodByName, reflect.Value.MethodByName, or Method
	// with a non-constant name disables Go's linker method pruning across every
	// reachable type (+~2 MB). Assert unused exported methods on reachable
	// types (*Session and *App[main.CLI]) stay pruned.
	for _, symbol := range []string{
		"github.com/conga-sh/conga.(*Session).Why",
		"github.com/conga-sh/conga.(*Session).WhyJSON",
		"github.com/conga-sh/conga.(*Session).UsageError",
		"github.com/conga-sh/conga.(*Session).Error",
	} {
		assert.False(t, symbols[symbol], "linker must prune unused exported method on reachable type (check for dynamic reflect MethodByName/Method): "+symbol)
	}

	for symbol := range symbols {
		assert.NotContains(t, symbol, ").ConfigOptions", "linker must prune unused App.ConfigOptions: "+symbol)
		assert.NotContains(t, symbol, ").EnableFeatures", "linker must prune unused App.EnableFeatures: "+symbol)
	}
}

func TestMinimalHello_ScanBuiltinRequestInlined(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")
	// scanBuiltinRequest must stay within the compiler's inlining budget (<= 80)
	// so it inlines into App.execute and avoids emitting a standalone symbol.
	assert.False(t, symbols["github.com/conga-sh/conga.scanBuiltinRequest"], "scanBuiltinRequest must stay inlined")
}

func TestMinimalHello_CompletionEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for _, symbol := range []string{
		"github.com/conga-sh/conga/internal/completion.(*Session).Format",
		"github.com/conga-sh/conga/internal/completion.(*Session).Patch",
		"github.com/conga-sh/conga/internal/completion.Generate",
		"github.com/conga-sh/conga/internal/completion.NewSession",
		"github.com/conga-sh/conga/internal/completion.ParseShell",
		"github.com/conga-sh/conga/internal/completion.ShellDescriptions",
		"github.com/conga-sh/conga/internal/completion.SupportedShells",
		"github.com/conga-sh/conga/internal/completion/bash.(*Session).Format",
		"github.com/conga-sh/conga/internal/completion/bash.(*Session).Patch",
		"github.com/conga-sh/conga/internal/completion/zsh.Format",
		"github.com/conga-sh/conga/internal/spec.Complete",
	} {
		assert.False(t, symbols[symbol], "linker must drop the completion payload: "+symbol)
	}
}

func TestMinimalHello_PredictorInferenceEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for _, symbol := range []string{
		"github.com/conga-sh/conga/internal/spec.InferPredictorFromType",
		"github.com/conga-sh/conga/internal/spec.inferFilterablePredictor",
		"github.com/conga-sh/conga/internal/spec.isDirectoryEntry",
		"github.com/conga-sh/conga/predict.FilesFiltered",
		"github.com/conga-sh/conga/predict.(*fsScan).candidateItem",
		"github.com/conga-sh/conga/predict.scanFilesystem",
		"github.com/conga-sh/conga/internal/spec..dict.assertValueOrPointer[github.com/conga-sh/conga/predict.FileFilterable]",
		"github.com/conga-sh/conga/internal/spec..dict.assertValueOrPointer[github.com/conga-sh/conga/predict.DirFilterable]",
		"github.com/conga-sh/conga/internal/spec..dict.assertValueOrPointer[github.com/conga-sh/conga/predict.PathFilterable]",
		"os.Stat",
		"os.Lstat",
	} {
		assert.False(t, symbols[symbol], "linker must drop completion-only predictor inference: "+symbol)
	}
}

func TestMinimalHello_OptInInitializersEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for _, symbol := range []string{
		"github.com/conga-sh/conga/internal/dotenv.init",
		"github.com/conga-sh/conga/internal/configengine.init",
		"github.com/conga-sh/conga/decoder.init",
		"github.com/conga-sh/conga/internal/style.init",
		"github.com/conga-sh/conga/internal/why.init",
		"github.com/conga-sh/conga/internal/filex.init",
		"github.com/conga-sh/conga/predict.init",
		"github.com/conga-sh/conga/internal/completion.init",
		"github.com/conga-sh/conga/internal/completion/wire.init",
		"github.com/conga-sh/conga/internal/completion/bash.init",
		"github.com/conga-sh/conga/internal/completion/elvish.init",
		"github.com/conga-sh/conga/internal/completion/fish.init",
		"github.com/conga-sh/conga/internal/completion/nushell.init",
		"github.com/conga-sh/conga/internal/completion/powershell.init",
		"github.com/conga-sh/conga/internal/completion/zsh.init",
	} {
		assert.False(t, symbols[symbol], "linker must drop opt-in package initializers: "+symbol)
	}
}

// A live DescribePathError would keep the os/exec error text in the minimal
// binary; asserting both symbols absent catches that, where an os/exec.LookPath
// assertion would stay green precisely then.
func TestMinimalHello_FileErrorDescriptionEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for _, symbol := range []string{
		"github.com/conga-sh/conga/internal/filex.DescribePathError",
		"os/exec.ErrNotFound",
	} {
		assert.False(t, symbols[symbol], "linker must drop the file error description: "+symbol)
	}
}

func TestMinimalHello_FeatureResolutionPayloadEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for _, symbol := range []string{
		"github.com/conga-sh/conga.featureValues",
		"github.com/conga-sh/conga.featureValuesLenient",
		"github.com/conga-sh/conga.collectFeatureValues",
		"github.com/conga-sh/conga.bindFeatureValues",
		"github.com/conga-sh/conga.bindFeatureMap",
		"github.com/conga-sh/conga.resolveFeatureGates",
		"github.com/conga-sh/conga.completionFeatureGates",
		"github.com/conga-sh/conga.pruneFeaturesForCompletion",
		"github.com/conga-sh/conga.materializeFeatureValues",
		"github.com/conga-sh/conga.unknownFeatureError",
		"github.com/conga-sh/conga.invalidFeatureValueError",
		"github.com/conga-sh/conga.pruneInactiveFeatures",
		"github.com/conga-sh/conga.collectPrunedSubtree",
		"github.com/conga-sh/conga.validateSubcommandFeatures",
		"github.com/conga-sh/conga.checkFeatureFlagCLIRestrictions",
		"github.com/conga-sh/conga.checkFeatureConfigRestrictions",
		"github.com/conga-sh/conga/internal/spec.MatchFeature",
		"github.com/conga-sh/conga.featureDefaults",
		"github.com/conga-sh/conga/internal/help.RenderFeatures",
		"github.com/conga-sh/conga/internal/spec.(*FeatureField).ListedInHelp",
	} {
		assert.False(t, symbols[symbol], "linker must drop feature runtime payload: "+symbol)
	}

	for symbol := range symbols {
		assert.NotContains(t, symbol, "resolveFeatures", "linker must drop resolveFeatures: "+symbol)
		assert.NotContains(t, symbol, "rejectPrunedConfig", "linker must drop rejectPrunedConfig: "+symbol)
		assert.NotContains(t, symbol, "pruneForCompletion", "linker must drop pruneForCompletion: "+symbol)
	}
}

func TestMinimalHello_VersionPayloadRetained(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, minimalExamplePath)

	assert.True(t, symbols["main.main"], "sanity check: the analysis build must expose symbols")

	for _, symbol := range []string{
		"runtime/debug.ParseBuildInfo",
		"runtime/debug.ReadBuildInfo",
		"github.com/conga-sh/conga/internal/help.GetBuildInfo",
		"github.com/conga-sh/conga/internal/help.VersionSummary",
	} {
		assert.True(t, symbols[symbol], "the default-on --version flag must link the version payload: "+symbol)
	}
}

func TestVersionExample_RetainsVersionPayload(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, versionExamplePath)

	assert.True(t, symbols["github.com/conga-sh/conga/internal/help.VersionSummary"], "the version flag must link the version summary")
	assert.True(t, symbols["runtime/debug.ReadBuildInfo"], "the version flag must link the build-info probe")
}

func TestOptedInWhyExample_RetainsReport(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, whyExamplePath)

	assert.True(t, symbols["github.com/conga-sh/conga/internal/why.Report.Format"], "app.EnableWhy() must link the why report")

	for _, symbol := range []string{
		"github.com/conga-sh/conga.collectFeatureValues",
		"github.com/conga-sh/conga.featureDefaults",
	} {
		assert.False(t, symbols[symbol], "bare EnableWhy() must not link the feature resolution payload: "+symbol)
	}
}

func TestOptedInWhyExample_JSONReportEliminated(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, whyExamplePath)

	assert.False(t, symbols["github.com/conga-sh/conga/internal/why.Report.FormatJSON"], "bare app.EnableWhy() must drop the JSON format payload")
}

func TestOptedInCompletionExample_RetainsDriver(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, completionExamplePath)

	assert.True(t, symbols["github.com/conga-sh/conga/internal/completion.Generate"], "app.EnableCompletion() must link the completion driver")
	assert.True(t, symbols["github.com/conga-sh/conga/internal/completion/bash.(*Session).Format"], "app.EnableCompletion() must link the bash driver")
}

func TestOptedInCompletionExample_RetainsInference(t *testing.T) {
	t.Parallel()

	symbols := buildAndListSymbols(t, completionExamplePath)

	assert.True(t, symbols["github.com/conga-sh/conga/internal/spec.InferPredictorFromType"], "app.EnableCompletion() must link predictor inference")
	assert.True(t, symbols["os.Stat"], "app.EnableCompletion() must link the filesystem probes predictor inference composes")
}

// buildAndListSymbols compiles pkgPath without stripping flags and returns the
// set of symbol names in the resulting executable. The linker eliminates
// unreferenced builder methods and their package references, so absence of a
// symbol here proves the subsystem was dead-code eliminated.
func buildAndListSymbols(t *testing.T, pkgPath string) map[string]bool {
	t.Helper()

	binaryPath := filepath.Join(t.TempDir(), "analysis-binary")

	buildCommand := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-o", binaryPath, pkgPath)
	if output, err := buildCommand.CombinedOutput(); err != nil {
		t.Fatalf("failed to build %s: %v\nOutput: %s", pkgPath, err, string(output))
	}

	nmCommand := exec.CommandContext(t.Context(), "go", "tool", "nm", binaryPath)

	output, err := nmCommand.Output()
	if err != nil {
		t.Fatalf("failed to list symbols for %s: %v", binaryPath, err)
	}

	symbols := make(map[string]bool)

	for line := range strings.Lines(string(output)) {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			symbols[fields[len(fields)-1]] = true
		}
	}

	return symbols
}
