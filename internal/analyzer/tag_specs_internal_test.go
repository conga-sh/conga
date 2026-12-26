package analyzer

import (
	"go/types"
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/checker"
	"golang.org/x/tools/go/packages"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/spec"
)

func TestTagSpecsAnalyzer_FiltersNonProviderAndUnreadableMethods(t *testing.T) {
	t.Parallel()

	testdataDir, err := filepath.Abs("testdata")
	assert.NoError(t, err)

	config := &packages.Config{
		Mode:  packages.LoadSyntax | packages.NeedModule,
		Dir:   testdataDir,
		Env:   append(os.Environ(), "GOWORK=off"),
		Tests: false,
	}

	loaded, err := packages.Load(config, "./tagspecslib")
	assert.NoError(t, err)
	assertx.Len(t, loaded, 1)
	assert.Zero(t, loaded[0].Errors)

	graph, err := checker.Analyze([]*analysis.Analyzer{tagSpecsAnalyzer}, loaded, nil)
	assert.NoError(t, err)

	var specsByMethod tagSpecsByMethod

	for action := range graph.All() {
		if action.IsRoot && action.Analyzer == tagSpecsAnalyzer {
			assert.NoError(t, action.Err)

			specsByMethod = assertx.TypeAs[tagSpecsByMethod](t, action.Result)
		}
	}

	assertx.NotNil(t, specsByMethod)

	found := make(map[string][]spec.TagSpec, len(specsByMethod))

	for object, specs := range specsByMethod {
		method, ok := object.(*types.Func)
		if !ok {
			continue
		}

		receiver := methodReceiverNamed(method)
		if receiver == nil {
			continue
		}

		found[receiver.Obj().Name()+"."+method.Name()] = specs
	}

	assert.Equal(t, []spec.TagSpec{{Name: "pattern", Kind: spec.TagKindString}}, found["Slug.TagSpecs"])
	assert.Equal(t, []spec.TagSpec{{Name: "pattern", Kind: spec.TagKindString}}, found["Generic.TagSpecs"])
	assert.Equal(t, []spec.TagSpec{{Name: "existing", Kind: spec.TagKindBool}}, found["Existing.TagSpecs"])

	for _, absent := range []string{
		"OtherMethod.OtherSpecs",
		"ParamMethod.TagSpecs",
		"VoidTagSpecs.TagSpecs",
		"ForeignTagSpec.TagSpecs",
		"StringReturn.TagSpecs",
		"NamedReturn.TagSpecs",
		"BadSpecMethod.TagSpecs",
		"ComputedAppend.TagSpecs",
		"MultiStmt.TagSpecs",
		"PanicBody.TagSpecs",
		"NonConstKind.TagSpecs",
		"NonConstExcludeElem.TagSpecs",
	} {
		_, exists := found[absent]
		assert.False(t, exists, "unexpected TagSpecs fact exported for %s", absent)
	}
}
