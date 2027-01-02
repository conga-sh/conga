//go:build sizetest

package size_test

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/alecthomas/assert/v2"
)

const (
	minimalExamplePath       = "../../_examples/01-minimal-hello"
	validationExamplePath    = "../../_examples/07-dynamic-validation"
	versionExamplePath       = "../../_examples/10-builtins-help-version"
	whyExamplePath           = "../../_examples/13-twelve-factor-precedence"
	dotenvExamplePath        = "../../_examples/14-multiformat-and-dotenv"
	completionExamplePath    = "../../_examples/19-shell-completion"
	featureExamplePath       = "../../_examples/29-feature-toggles"
	bootstrapperExamplePath  = "../../_examples/30-bootstrapper"
	kitchenSinkExamplePath   = "../../_examples/99-kitchen-sink"
	bytesControlPath         = "./testdata/bytes"
	diagnosticControlPath    = "./testdata/diagnostic"
	dynamicMethodControlPath = "./testdata/dynamicmethod"
)

type symbolCacheEntry struct {
	once    sync.Once
	symbols map[string]bool
	err     error
}

//nolint:gochecknoglobals // caches compiled symbol tables across parallel size tests
var (
	symbolCacheMu sync.Mutex
	symbolCache   map[string]*symbolCacheEntry
)

func TestMinimalHello_DotenvPayloadEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(
		t,
		minimalExamplePath,
		dotenvExamplePath,
		"github.com/conga-sh/conga/internal/dotenv.LoadWithOrigins",
		"github.com/conga-sh/conga/internal/dotenv.loadDefaultHierarchy",
		"github.com/conga-sh/conga/internal/dotenv.loadSingleFile",
	)
}

func TestMinimalHello_ConfigResolverEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(
		t,
		minimalExamplePath,
		dotenvExamplePath,
		"internal/configengine.Resolver.",
		"ConfigKeyOverlaps",
		"commandConfigSections",
	)
}

// Every interface type compiles its own copy of reflect.TypeAssert, so linked
// code asserts on Value.Interface() instead (see assertValueOrPointer in
// internal/spec).
func TestMinimalHello_TypeAssertEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(t, minimalExamplePath, kitchenSinkExamplePath, "reflect..dict.TypeAssert[")
}

// url.URL support is opt-in through uri.RegisterURL, so the minimal example
// links none of net/url, net/netip and unique.
func TestMinimalHello_URLEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(
		t,
		minimalExamplePath,
		kitchenSinkExamplePath,
		"net/url.",
		"net/netip.",
		"unique.",
	)
}

// The decoder package has no package-level initializers and the registry stores
// decoders as any, so the minimal example links none of its symbols.
func TestMinimalHello_DecoderPackageEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(t, minimalExamplePath, dotenvExamplePath, "github.com/conga-sh/conga/decoder.")
}

func TestMinimalHello_BootstrapDocumentEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(
		t,
		minimalExamplePath,
		bootstrapperExamplePath,
		"ConfigDocument).validate",
		"ConfigBuilder",
	)
}

func TestMinimalHello_WhyEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(
		t,
		minimalExamplePath,
		whyExamplePath,
		"internal/why.",
		"github.com/conga-sh/conga/internal/why.Report.Format",
		"github.com/conga-sh/conga.(*appCore).handleWhyRequest",
		"github.com/conga-sh/conga.(*appCore).checkBuiltinOperands",
		"github.com/conga-sh/conga.rejectUnusedArguments",
	)
}

func TestMinimalHello_BytesAndEncodedEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(
		t,
		minimalExamplePath,
		bytesControlPath,
		"conga.Bytes.",
		"conga.(*Bytes).",
		"encoding/hex.",
		"encoding/base64.",
	)
}

func TestMinimalHello_DiagnosticEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(
		t,
		minimalExamplePath,
		diagnosticControlPath,
		"conga.Diagnostic",
		"errlines.Plain",
		"errlines.AppendJSON",
		"errlines.AppendText",
	)
}

func TestMinimalHello_ErrorBuilderEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(t, minimalExamplePath, validationExamplePath, "conga.ErrorBuilder")
}

func TestMinimalHello_UnusedReachableMethodsEliminated(t *testing.T) {
	t.Parallel()

	// Calling reflect.Type.MethodByName, reflect.Value.MethodByName, or Method
	// with a non-constant name disables Go's linker method pruning across every
	// reachable type (+~2 MB). Assert unused exported methods on reachable
	// types (*Session and *App[main.CLI]) stay pruned.
	assertEliminated(
		t,
		minimalExamplePath,
		dynamicMethodControlPath,
		"github.com/conga-sh/conga.(*Session).Why",
		"github.com/conga-sh/conga.(*Session).WhyJSON",
		"github.com/conga-sh/conga.(*Session).UsageError",
		"github.com/conga-sh/conga.(*Session).Error",
		").ConfigOptions",
		").EnableFeatures",
	)
}

func TestMinimalHello_ScanBuiltinRequestInlined(t *testing.T) {
	t.Parallel()

	const symbolName = "github.com/conga-sh/conga.scanBuiltinRequest"

	symbols := buildAndListSymbols(t, minimalExamplePath)

	// scanBuiltinRequest must stay within the compiler's inlining budget (<= 80)
	// so it inlines into appCore.bindInvocation and avoids emitting a standalone symbol.
	assert.False(t, symbols[symbolName], "absence check failed: scanBuiltinRequest must stay inlined")

	archivePath := packageArchivePath(t, "github.com/conga-sh/conga")
	nmCommand := exec.CommandContext(t.Context(), "go", "tool", "nm", "-size", archivePath)

	output, err := nmCommand.Output()
	if err != nil {
		t.Fatalf("go tool nm -size %s failed: %v\nStderr: %s", archivePath, err, commandStderr(err))
	}

	definedInArchive := false

	for line := range strings.Lines(string(output)) {
		fields := strings.Fields(line)
		if len(fields) == 4 && fields[2] != "U" && fields[3] == symbolName {
			definedInArchive = true

			break
		}
	}

	assert.True(t, definedInArchive, "control check failed: %s must be defined in root package archive", symbolName)
}

func TestMinimalHello_CompletionEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(
		t,
		minimalExamplePath,
		completionExamplePath,
		"github.com/conga-sh/conga/internal/completion.(*Session).Format",
		"github.com/conga-sh/conga/internal/completion.Generate",
		"github.com/conga-sh/conga/internal/completion.NewSession",
		"github.com/conga-sh/conga/internal/completion.ParseShell",
		"github.com/conga-sh/conga/internal/completion/bash.(*Session).Format",
		"github.com/conga-sh/conga/internal/completion/bash.(*Session).Patch",
		"github.com/conga-sh/conga/internal/completion/zsh.Format",
		"github.com/conga-sh/conga/internal/spec.Complete",
	)
}

func TestMinimalHello_PredictorInferenceEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(
		t,
		minimalExamplePath,
		completionExamplePath,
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
	)
}

// A live DescribePathError would keep the os/exec error text in the minimal
// binary; asserting both symbols absent catches that, where an os/exec.LookPath
// assertion would stay green precisely then.
func TestMinimalHello_FileErrorDescriptionEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(
		t,
		minimalExamplePath,
		completionExamplePath,
		"github.com/conga-sh/conga/internal/filex.DescribePathError",
		"os/exec.ErrNotFound",
	)
}

func TestMinimalHello_FeatureResolutionPayloadEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(
		t,
		minimalExamplePath,
		featureExamplePath,
		"github.com/conga-sh/conga.featureValues",
		"github.com/conga-sh/conga.collectFeatureValues",
		"github.com/conga-sh/conga.bindFeatureValues",
		"github.com/conga-sh/conga.bindFeatureMap",
		"github.com/conga-sh/conga.resolveFeatureGates",
		"github.com/conga-sh/conga.completionFeatureGates",
		"github.com/conga-sh/conga.pruneFeaturesForCompletion",
		"github.com/conga-sh/conga.materializeFeatureValues",
		"github.com/conga-sh/conga.unknownFeatureError",
		"github.com/conga-sh/conga.pruneInactiveFeatures",
		"github.com/conga-sh/conga.collectPrunedSubtree",
		"github.com/conga-sh/conga.validateSubcommandFeatures",
		"gatedOffBeforeBootstrap",
		"github.com/conga-sh/conga.checkFeatureFlagCLIRestrictions",
		"github.com/conga-sh/conga.checkFeatureConfigRestrictions",
		"github.com/conga-sh/conga/internal/spec.MatchFeature",
		"github.com/conga-sh/conga/internal/help.RenderFeatures",
		"resolveFeatures",
		"rejectPrunedConfig",
		"pruneForCompletion",
	)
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

func TestOptedInWhyExample_FeaturePayloadEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(
		t,
		whyExamplePath,
		featureExamplePath,
		"github.com/conga-sh/conga.collectFeatureValues",
	)
}

func TestOptedInWhyExample_JSONReportEliminated(t *testing.T) {
	t.Parallel()

	assertEliminated(
		t,
		whyExamplePath,
		kitchenSinkExamplePath,
		"github.com/conga-sh/conga/internal/why.Report.FormatJSON",
	)
}

// assertEliminated asserts that no symbol of the program at subjectPath contains any of the
// patterns, and that the program at controlPath links a match for each one. The control keeps
// a renamed or always-inlined symbol from passing as eliminated.
func assertEliminated(t *testing.T, subjectPath, controlPath string, patterns ...string) {
	t.Helper()

	subjectSymbols := buildAndListSymbols(t, subjectPath)
	controlSymbols := buildAndListSymbols(t, controlPath)

	var (
		leakedPatterns  []string
		missingPatterns []string
	)

	for _, pattern := range patterns {
		var leaked []string

		for symbol := range subjectSymbols {
			if strings.Contains(symbol, pattern) {
				leaked = append(leaked, symbol)
			}
		}

		if len(leaked) > 0 {
			slices.Sort(leaked)
			leakedPatterns = append(leakedPatterns, pattern+" ("+strings.Join(leaked, ", ")+")")
		}

		controlMatched := false

		for symbol := range controlSymbols {
			if strings.Contains(symbol, pattern) {
				controlMatched = true

				break
			}
		}

		if !controlMatched {
			missingPatterns = append(missingPatterns, pattern)
		}
	}

	if len(leakedPatterns) > 0 {
		t.Errorf("absence check failed in %s: %s", subjectPath, strings.Join(leakedPatterns, "; "))
	}

	if len(missingPatterns) > 0 {
		t.Errorf("control check failed in %s: %s", controlPath, strings.Join(missingPatterns, "; "))
	}
}

// buildAndListSymbols compiles packagePath without stripping flags and returns the
// set of symbol names in the resulting executable. The linker eliminates
// unreferenced builder methods and their package references, so absence of a
// symbol here proves the subsystem was dead-code eliminated.
func buildAndListSymbols(t *testing.T, packagePath string) map[string]bool {
	t.Helper()

	symbolCacheMu.Lock()
	if symbolCache == nil {
		symbolCache = make(map[string]*symbolCacheEntry)
	}

	entry, ok := symbolCache[packagePath]
	if !ok {
		entry = &symbolCacheEntry{}
		symbolCache[packagePath] = entry
	}
	symbolCacheMu.Unlock()

	entry.once.Do(func() {
		binaryPath := filepath.Join(t.TempDir(), "analysis-binary")

		buildCommand := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-o", binaryPath, packagePath)
		if output, err := buildCommand.CombinedOutput(); err != nil {
			entry.err = fmt.Errorf("failed to build %s: %w\nOutput: %s", packagePath, err, string(output))

			return
		}

		nmCommand := exec.CommandContext(t.Context(), "go", "tool", "nm", binaryPath)

		output, err := nmCommand.Output()
		if err != nil {
			entry.err = fmt.Errorf("failed to list symbols for %s: %w", binaryPath, err)

			return
		}

		symbols := make(map[string]bool)

		for line := range strings.Lines(string(output)) {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				symbols[fields[len(fields)-1]] = true
			}
		}

		entry.symbols = symbols
	})

	if entry.err != nil {
		t.Fatalf("%s", entry.err.Error())
	}

	return entry.symbols
}
