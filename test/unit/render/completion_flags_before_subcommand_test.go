package render_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/predict"
)

type clusterBeforeSubcommandCLI struct {
	Quiet  conga.OptionalFlag[bool]   `short:"q"`
	Group  conga.OptionalFlag[string] `short:"g"`
	Deploy conga.Command[clusterBeforeSubcommandDeploy]
}

type clusterBeforeSubcommandDeploy struct {
	Env   conga.OptionalFlag[string] `short:"e"`
	Force conga.OptionalFlag[bool]   `short:"f"`
}

func (c *clusterBeforeSubcommandDeploy) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type clusterAcrossLevelsCLI struct {
	Quiet conga.OptionalFlag[bool] `short:"q"`
	Store conga.Command[clusterAcrossLevelsStore]
}

type clusterAcrossLevelsStore struct {
	Brief conga.OptionalFlag[bool]   `short:"b"`
	Mid   conga.OptionalFlag[string] `enum:"m1,m2" short:"m"`
	Get   conga.Command[clusterAcrossLevelsGet]
}

type clusterAcrossLevelsGet struct {
	Dir  conga.OptionalFlag[string] `enum:"d1,d2"   short:"d"`
	Item conga.RequiredArg[string]  `enum:"one,two"`
}

func (c *clusterAcrossLevelsGet) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type flagBeforeImplicitBranchCLI struct {
	Store conga.Command[flagBeforeImplicitBranchStore] `implicit:"true"`
}

type flagBeforeImplicitBranchStore struct {
	Mid conga.OptionalFlag[string] `enum:"m1,m2" short:"m"`
	Get conga.Command[flagBeforeImplicitBranchGet]
}

type flagBeforeImplicitBranchGet struct {
	Dir  conga.OptionalFlag[string] `enum:"d1,d2"   short:"d"`
	Item conga.RequiredArg[string]  `enum:"one,two"`
}

func (c *flagBeforeImplicitBranchGet) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type clusterEndsInParentFlagCLI struct {
	Quiet  conga.OptionalFlag[bool]   `short:"q"`
	Group  conga.OptionalFlag[string] `short:"g"`
	Other  conga.OptionalFlag[string] `short:"o"`
	Deploy conga.Command[clusterEndsInParentFlagDeploy]
}

type clusterEndsInParentFlagDeploy struct {
	Env   conga.OptionalFlag[string] `short:"e"`
	Force conga.OptionalFlag[bool]   `short:"f"`
}

func (c *clusterEndsInParentFlagDeploy) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type clusterHidesGroupCLI struct {
	Quiet  conga.OptionalFlag[bool] `short:"q"`
	Deploy conga.Command[clusterHidesGroupDeploy]
}

type clusterHidesGroupDeploy struct {
	Force  conga.OptionalFlag[bool] `short:"f"  xor:"mode"`
	DryRun conga.OptionalFlag[bool] `xor:"mode"`
}

func (c *clusterHidesGroupDeploy) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type clusterReachesBootstrapCLI struct {
	Quiet  conga.OptionalFlag[bool] `short:"q"`
	Deploy conga.Command[clusterReachesBootstrapDeploy]
}

type clusterReachesBootstrapDeploy struct {
	Env conga.OptionalFlag[string] `bootstrap:"true" short:"e"`
	Svc conga.OptionalFlag[string] `predictor:"svc"`

	seenEnv string
}

func (c *clusterReachesBootstrapDeploy) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.seenEnv = c.Env.Get()

	return nil
}

func (c *clusterReachesBootstrapDeploy) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func runCompleteExport[T any](t *testing.T, cli *T, words ...string) string {
	t.Helper()

	var buffer bytes.Buffer

	args := append([]string{"__complete", "export"}, words...)
	app := conga.New(cli).
		EnableCompletion().
		Name("app").
		Stdout(&buffer).
		Args(args)

	assert.NoError(t, app.RunContext(t.Context()))

	return buffer.String()
}

func TestCompletion_ClusterBeforeSubcommand(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		words     []string
		expected  string
		runArgs   []string
		wantForce bool
	}{
		{
			name:     "value flag at end of cluster offers nothing",
			words:    []string{"-qe", ""},
			expected: `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "value flag with separate value still offers deploy",
			words:    []string{"-qe", "prod", ""},
			expected: `{"candidates":[{"value":"deploy","display":"deploy","tag":"commands"},{"value":"completion","display":"completion","description":"Generate shell completion scripts","tag":"commands"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "value flag with separate value drops env on deploy",
			words:    []string{"-qe", "prod", "deploy", "-"},
			expected: `{"candidates":[{"value":"--force","display":"--force","tag":"longhand flags"},{"value":"--group","display":"--group","style":"blue","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"-f","display":"-f","tag":"shorthand flags"},{"value":"-g","display":"-g","style":"blue","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:  []string{"-qe", "prod", "deploy"},
		},
		{
			name:     "value flag with equals value drops env on deploy",
			words:    []string{"-qe=prod", "deploy", "-"},
			expected: `{"candidates":[{"value":"--force","display":"--force","tag":"longhand flags"},{"value":"--group","display":"--group","style":"blue","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"-f","display":"-f","tag":"shorthand flags"},{"value":"-g","display":"-g","style":"blue","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:  []string{"-qe=prod", "deploy"},
		},
		{
			name:     "value flag with attached value drops env on deploy",
			words:    []string{"-qeprod", "deploy", "-"},
			expected: `{"candidates":[{"value":"--force","display":"--force","tag":"longhand flags"},{"value":"--group","display":"--group","style":"blue","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"-f","display":"-f","tag":"shorthand flags"},{"value":"-g","display":"-g","style":"blue","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:  []string{"-qeprod", "deploy"},
		},
		{
			name:     "bool flag at end of cluster still offers deploy",
			words:    []string{"-qf", ""},
			expected: `{"candidates":[{"value":"deploy","display":"deploy","tag":"commands"},{"value":"completion","display":"completion","description":"Generate shell completion scripts","tag":"commands"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:      "bool and value flags in cluster drop both on deploy",
			words:     []string{"-qfe", "prod", "deploy", "-"},
			expected:  `{"candidates":[{"value":"--group","display":"--group","style":"blue","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"-g","display":"-g","style":"blue","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:   []string{"-qfe", "prod", "deploy"},
			wantForce: true,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var completeCLI clusterBeforeSubcommandCLI

			got := runCompleteExport(t, &completeCLI, testCase.words...)

			assert.Equal(t, testCase.expected, got)

			if testCase.runArgs != nil {
				var runCLI clusterBeforeSubcommandCLI

				app := conga.New(&runCLI).
					EnableCompletion().
					Name("app").
					Args(testCase.runArgs)

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.True(t, runCLI.Quiet.Get())
				assert.Equal(t, "prod", runCLI.Deploy.Get().Env.Get())
				assert.Equal(t, testCase.wantForce, runCLI.Deploy.Get().Force.Get())
			}
		})
	}
}

func TestCompletion_ClusterAcrossSubcommandLevels(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		words     []string
		expected  string
		runArgs   []string
		wantQuiet bool
		wantBrief bool
		wantMid   string
		wantDir   string
	}{
		{
			name:      "cluster spanning store and get offers get argument values",
			words:     []string{"-bd", "d1", "store", "get", ""},
			expected:  `{"candidates":[{"value":"one","display":"one","tag":"arguments"},{"value":"two","display":"two","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:   []string{"-bd", "d1", "store", "get", "one"},
			wantBrief: true,
			wantDir:   "d1",
		},
		{
			name:     "cluster spanning store and get drops dir flag",
			words:    []string{"-bd", "d1", "store", "get", "-"},
			expected: `{"candidates":[{"value":"--mid","display":"--mid","style":"blue","tag":"longhand flags"},{"value":"--quiet","display":"--quiet","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"-m","display":"-m","style":"blue","tag":"shorthand flags"},{"value":"-q","display":"-q","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "root-prefixed get flag before store flag drops mid on store",
			words:    []string{"-qd", "d1", "-m", "m1", "store", "-"},
			expected: `{"candidates":[{"value":"--brief","display":"--brief","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"-b","display":"-b","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "get flag before store flag drops mid on store",
			words:    []string{"-d", "d1", "-m", "m1", "store", "-"},
			expected: `{"candidates":[{"value":"--brief","display":"--brief","tag":"longhand flags"},{"value":"--quiet","display":"--quiet","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"-b","display":"-b","tag":"shorthand flags"},{"value":"-q","display":"-q","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:  []string{"-d", "d1", "-m", "m1", "store", "get", "one"},
			wantMid:  "m1",
			wantDir:  "d1",
		},
		{
			name:      "root-prefixed get flag before store flag offers get argument values",
			words:     []string{"-qd", "d1", "-m", "m1", "store", "get", ""},
			expected:  `{"candidates":[{"value":"one","display":"one","tag":"arguments"},{"value":"two","display":"two","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:   []string{"-qd", "d1", "-m", "m1", "store", "get", "one"},
			wantQuiet: true,
			wantMid:   "m1",
			wantDir:   "d1",
		},
		{
			name:      "cluster spanning root store and get offers get argument values",
			words:     []string{"-qbd", "d1", "store", "get", ""},
			expected:  `{"candidates":[{"value":"one","display":"one","tag":"arguments"},{"value":"two","display":"two","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:   []string{"-qbd", "d1", "store", "get", "one"},
			wantQuiet: true,
			wantBrief: true,
			wantDir:   "d1",
		},
		{
			name:     "cluster spanning root store and get drops all three flags",
			words:    []string{"-qbd", "d1", "store", "get", "-"},
			expected: `{"candidates":[{"value":"--mid","display":"--mid","style":"blue","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"-m","display":"-m","style":"blue","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var completeCLI clusterAcrossLevelsCLI

			got := runCompleteExport(t, &completeCLI, testCase.words...)

			assert.Equal(t, testCase.expected, got)

			if testCase.runArgs != nil {
				var runCLI clusterAcrossLevelsCLI

				app := conga.New(&runCLI).
					EnableCompletion().
					Name("app").
					Args(testCase.runArgs)

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, testCase.wantQuiet, runCLI.Quiet.Get())
				assert.Equal(t, testCase.wantBrief, runCLI.Store.Get().Brief.Get())
				assert.Equal(t, testCase.wantMid, runCLI.Store.Get().Mid.Get())
				assert.Equal(t, testCase.wantDir, runCLI.Store.Get().Get.Get().Dir.Get())
			}
		})
	}
}

func TestCompletion_FlagBeforeImplicitBranch(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		words    []string
		expected string
		runArgs  []string
		wantMid  string
		wantDir  string
	}{
		{
			name:     "get flag before implicit branch offers get",
			words:    []string{"-d", "d1", ""},
			expected: `{"candidates":[{"value":"get","display":"get","tag":"commands"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "get flag before implicit branch offers argument values after get",
			words:    []string{"-d", "d1", "get", ""},
			expected: `{"candidates":[{"value":"one","display":"one","tag":"arguments"},{"value":"two","display":"two","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:  []string{"-d", "d1", "get", "one"},
			wantDir:  "d1",
		},
		{
			name:     "get flag before implicit branch drops dir on get",
			words:    []string{"-d", "d1", "get", "-"},
			expected: `{"candidates":[{"value":"--mid","display":"--mid","style":"blue","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"-m","display":"-m","style":"blue","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:     "store flag and get flag before implicit branch offer argument values",
			words:    []string{"-m", "m1", "-d", "d1", "get", ""},
			expected: `{"candidates":[{"value":"one","display":"one","tag":"arguments"},{"value":"two","display":"two","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:  []string{"-m", "m1", "-d", "d1", "get", "one"},
			wantMid:  "m1",
			wantDir:  "d1",
		},
		{
			name:     "get on implicit branch offers argument values",
			words:    []string{"get", ""},
			expected: `{"candidates":[{"value":"one","display":"one","tag":"arguments"},{"value":"two","display":"two","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:  []string{"get", "one"},
		},
		{
			name:     "get with dir flag on implicit branch offers argument values",
			words:    []string{"get", "-d", "d1", ""},
			expected: `{"candidates":[{"value":"one","display":"one","tag":"arguments"},{"value":"two","display":"two","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:  []string{"get", "-d", "d1", "one"},
			wantDir:  "d1",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var completeCLI flagBeforeImplicitBranchCLI

			got := runCompleteExport(t, &completeCLI, testCase.words...)

			assert.Equal(t, testCase.expected, got)

			if testCase.runArgs != nil {
				var runCLI flagBeforeImplicitBranchCLI

				app := conga.New(&runCLI).
					EnableCompletion().
					Name("app").
					Args(testCase.runArgs)

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, testCase.wantMid, runCLI.Store.Get().Mid.Get())
				assert.Equal(t, testCase.wantDir, runCLI.Store.Get().Get.Get().Dir.Get())
			}
		})
	}
}

func TestCompletion_ClusterEndsInParentFlag(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		words     []string
		expected  string
		runArgs   []string
		wantGroup string
		wantEnv   string
		wantForce bool
	}{
		{
			name:     "cluster ending in parent value flag offers nothing",
			words:    []string{"-fg", ""},
			expected: `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
		{
			name:      "cluster ending in parent value flag followed by value offers deploy",
			words:     []string{"-fg", "x", ""},
			expected:  `{"candidates":[{"value":"deploy","display":"deploy","tag":"commands"},{"value":"completion","display":"completion","description":"Generate shell completion scripts","tag":"commands"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:   []string{"-fg", "x", "deploy"},
			wantGroup: "x",
			wantForce: true,
		},
		{
			name:      "cluster with attached value to parent flag offers deploy",
			words:     []string{"-fgx", ""},
			expected:  `{"candidates":[{"value":"deploy","display":"deploy","tag":"commands"},{"value":"completion","display":"completion","description":"Generate shell completion scripts","tag":"commands"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:   []string{"-fgx", "deploy"},
			wantGroup: "x",
			wantForce: true,
		},
		{
			name:     "cluster where parent rune is value of child flag offers deploy",
			words:    []string{"-eg", ""},
			expected: `{"candidates":[{"value":"deploy","display":"deploy","tag":"commands"},{"value":"completion","display":"completion","description":"Generate shell completion scripts","tag":"commands"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:  []string{"-eg", "deploy"},
			wantEnv:  "g",
		},
		{
			name:      "cluster where earlier parent value flag consumes child rune offers deploy",
			words:     []string{"-fge", ""},
			expected:  `{"candidates":[{"value":"deploy","display":"deploy","tag":"commands"},{"value":"completion","display":"completion","description":"Generate shell completion scripts","tag":"commands"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:   []string{"-fge", "deploy"},
			wantGroup: "e",
			wantForce: true,
		},
		{
			name:      "cluster where earlier parent value flag consumes second parent rune offers deploy",
			words:     []string{"-fgo", ""},
			expected:  `{"candidates":[{"value":"deploy","display":"deploy","tag":"commands"},{"value":"completion","display":"completion","description":"Generate shell completion scripts","tag":"commands"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
			runArgs:   []string{"-fgo", "deploy"},
			wantGroup: "o",
			wantForce: true,
		},
		{
			name:     "cluster with parent bool before parent value flag offers nothing",
			words:    []string{"-fqg", ""},
			expected: `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var completeCLI clusterEndsInParentFlagCLI

			got := runCompleteExport(t, &completeCLI, testCase.words...)

			assert.Equal(t, testCase.expected, got)

			if testCase.runArgs != nil {
				var runCLI clusterEndsInParentFlagCLI

				app := conga.New(&runCLI).
					EnableCompletion().
					Name("app").
					Args(testCase.runArgs)

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, testCase.wantGroup, runCLI.Group.Get())
				assert.Equal(t, testCase.wantEnv, runCLI.Deploy.Get().Env.Get())
				assert.Equal(t, testCase.wantForce, runCLI.Deploy.Get().Force.Get())
			}
		})
	}
}

func TestCompletion_ClusterBeforeSubcommandHidesGroup(t *testing.T) {
	t.Parallel()

	var completeCLI clusterHidesGroupCLI

	got := runCompleteExport(t, &completeCLI, "-qf", "deploy", "-")

	assert.Equal(t, `{"candidates":[{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)

	var runCLI clusterHidesGroupCLI

	app := conga.New(&runCLI).
		EnableCompletion().
		Name("app").
		Args([]string{"-qf", "deploy"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.True(t, runCLI.Quiet.Get())
	assert.True(t, runCLI.Deploy.Get().Force.Get())
}

func TestCompletion_ClusterBeforeSubcommandReachesBootstrap(t *testing.T) {
	t.Parallel()

	var (
		buffer bytes.Buffer
		cli    clusterReachesBootstrapCLI
	)

	app := conga.New(&cli).
		EnableCompletion().
		Name("app").
		Predictor("svc", predict.Callback(func(_ predict.Context) predict.Predictor {
			return predict.Values("env=" + cli.Deploy.Get().seenEnv)
		})).
		Stdout(&buffer).
		Args([]string{"__complete", "export", "-qe", "prod", "deploy", "--svc", ""})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "prod", cli.Deploy.Get().seenEnv)
	assert.Equal(t, `{"candidates":[{"value":"env=prod","display":"env=prod","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, buffer.String())
}

type clusterDigitFlagCLI struct {
	Quiet  conga.OptionalFlag[bool] `short:"q"`
	Deploy conga.Command[clusterDigitFlagDeploy]
}

type clusterDigitFlagDeploy struct {
	Item conga.RequiredArg[string] `enum:"one,two"`
}

func (c *clusterDigitFlagDeploy) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

// TestCompletion_ClusterPreservesRawForDigitFlag guards that -q5 typed before
// the command name stays one shorthand cluster and is not re-read as the
// negative-number operand -5.
func TestCompletion_ClusterPreservesRawForDigitFlag(t *testing.T) {
	t.Parallel()

	var completeCLI clusterDigitFlagCLI

	got := runCompleteExport(t, &completeCLI, "-q5", "deploy", "")

	assert.Equal(t, `{"candidates":[{"value":"one","display":"one","tag":"arguments"},{"value":"two","display":"two","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
}

type clusterNegativeValueCLI struct {
	Quiet  conga.OptionalFlag[bool] `short:"q"`
	Deploy conga.Command[clusterNegativeValueDeploy]
}

type clusterNegativeValueDeploy struct {
	Num conga.OptionalFlag[int] `short:"n"`
}

func (c *clusterNegativeValueDeploy) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func TestCompletion_ClusterWithNegativeNumberValue(t *testing.T) {
	t.Parallel()

	var completeCLI clusterNegativeValueCLI

	got := runCompleteExport(t, &completeCLI, "-qn", "-5", "deploy", "-")

	assert.Equal(t, `{"candidates":[{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)

	var runCLI clusterNegativeValueCLI

	app := conga.New(&runCLI).
		EnableCompletion().
		Name("app").
		Args([]string{"-qn", "-5", "deploy"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.True(t, runCLI.Quiet.Get())
	assert.Equal(t, -5, runCLI.Deploy.Get().Num.Get())
}

type clusterSiblingArityCLI struct {
	Group  conga.OptionalFlag[string] `short:"g"`
	Deploy conga.Command[clusterSiblingArityDeploy]
	Other  conga.Command[clusterSiblingArityOther]
}

type clusterSiblingArityDeploy struct {
	Flag conga.OptionalFlag[bool] `short:"a"`
}

func (c *clusterSiblingArityDeploy) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type clusterSiblingArityOther struct {
	Flag conga.OptionalFlag[string] `short:"a"`
}

func (c *clusterSiblingArityOther) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func TestCompletion_ClusterWithConflictingSiblingArity(t *testing.T) {
	t.Parallel()

	var completeCLI clusterSiblingArityCLI

	got := runCompleteExport(t, &completeCLI, "-ag", "")

	assert.Equal(t, `{"candidates":[{"value":"deploy","display":"deploy","tag":"commands"},{"value":"other","display":"other","tag":"commands"},{"value":"completion","display":"completion","description":"Generate shell completion scripts","tag":"commands"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)

	var runCLI clusterSiblingArityCLI

	app := conga.New(&runCLI).
		EnableCompletion().
		Name("app").
		Args([]string{"-ag", "other"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "", runCLI.Group.Get())
	assert.Equal(t, "g", runCLI.Other.Get().Flag.Get())
}

type clusterImplicitSiblingCLI struct {
	Store conga.Command[clusterImplicitSiblingStore] `implicit:"true"`
	Other conga.Command[clusterImplicitSiblingOther]
}

type clusterImplicitSiblingStore struct {
	Group conga.OptionalFlag[string] `short:"g"`
}

func (c *clusterImplicitSiblingStore) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type clusterImplicitSiblingOther struct {
	Force conga.OptionalFlag[bool] `short:"f"`
	Good  conga.OptionalFlag[bool] `short:"g"`
}

func (c *clusterImplicitSiblingOther) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

// TestCompletion_ClusterWithImplicitSiblingConflictingArity guards that an
// unentered implicit sibling declaring a short flag as value-taking does not
// hide explicit siblings declaring the same rune as a bool.
func TestCompletion_ClusterWithImplicitSiblingConflictingArity(t *testing.T) {
	t.Parallel()

	var completeCLI clusterImplicitSiblingCLI

	got := runCompleteExport(t, &completeCLI, "-fg", "")

	assert.Equal(t, `{"candidates":[{"value":"store","display":"store","tag":"commands"},{"value":"other","display":"other","tag":"commands"},{"value":"completion","display":"completion","description":"Generate shell completion scripts","tag":"commands"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)

	var runCLI clusterImplicitSiblingCLI

	app := conga.New(&runCLI).
		EnableCompletion().
		Name("app").
		Args([]string{"-fg", "other"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.True(t, runCLI.Other.IsSelected())
	assert.True(t, runCLI.Other.Get().Force.Get())
	assert.True(t, runCLI.Other.Get().Good.Get())
}

type afterCommandWordsCLI struct {
	Quiet  conga.OptionalFlag[bool] `short:"q"`
	Loud   conga.OptionalFlag[bool] `short:"l"`
	Deploy conga.Command[afterCommandWordsDeploy]
	Store  conga.Command[afterCommandWordsStore]
}

type afterCommandWordsDeploy struct {
	Env  conga.OptionalFlag[string] `enum:"dev,prod" short:"e"`
	File conga.OptionalArg[string]  `enum:"f1,f2"`
}

func (c *afterCommandWordsDeploy) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type afterCommandWordsStore struct {
	Mid conga.OptionalFlag[string] `bootstrap:"true" enum:"m1,m2" short:"m"`
	Get conga.Command[afterCommandWordsGet]
}

func (c *afterCommandWordsStore) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	return nil
}

type afterCommandWordsGet struct {
	Dir  conga.OptionalFlag[string]
	Item conga.OptionalArg[string] `enum:"f1,f2"`

	mid     *conga.OptionalFlag[string]
	seenMid []string
}

func (c *afterCommandWordsGet) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.seenMid = append(c.seenMid, c.mid.Get())

	return nil
}

func (c *afterCommandWordsGet) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func newAfterCommandWordsCLI() *afterCommandWordsCLI {
	cli := &afterCommandWordsCLI{}
	cli.Store.Get().Get.Get().mid = &cli.Store.Get().Mid

	return cli
}

func TestCompletion_FlagValueAfterCommandWords(t *testing.T) {
	t.Parallel()

	t.Run("flag waits for its value", func(t *testing.T) {
		t.Parallel()

		got := runCompleteExport(t, newAfterCommandWordsCLI(), "-m", "store", "get", "")

		assert.Equal(t, `{"candidates":[{"value":"m1","display":"m1","tag":"values"},{"value":"m2","display":"m2","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	})

	t.Run("argument after the value", func(t *testing.T) {
		t.Parallel()

		completeCLI := newAfterCommandWordsCLI()

		got := runCompleteExport(t, completeCLI, "-m", "store", "get", "m1", "")

		assert.Equal(t, `{"candidates":[{"value":"f1","display":"f1","tag":"arguments"},{"value":"f2","display":"f2","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
		assert.Equal(t, []string{"m1"}, completeCLI.Store.Get().Get.Get().seenMid)

		runCLI := newAfterCommandWordsCLI()

		app := conga.New(runCLI).Name("app").Args([]string{"-m", "store", "get", "m1"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "m1", runCLI.Store.Get().Mid.Get())
		assert.Equal(t, []string{"m1"}, runCLI.Store.Get().Get.Get().seenMid)
	})

	t.Run("flag names after the value", func(t *testing.T) {
		t.Parallel()

		got := runCompleteExport(t, newAfterCommandWordsCLI(), "-m", "store", "get", "m1", "-")

		assert.Equal(t, `{"candidates":[{"value":"--dir","display":"--dir","style":"blue","tag":"longhand flags"},{"value":"--quiet","display":"--quiet","tag":"longhand flags"},{"value":"--loud","display":"--loud","tag":"longhand flags"},{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"},{"value":"-q","display":"-q","tag":"shorthand flags"},{"value":"-l","display":"-l","tag":"shorthand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	})
}

func TestCompletion_LineTheRunRejects(t *testing.T) {
	t.Parallel()

	t.Run("stray word fills the argument", func(t *testing.T) {
		t.Parallel()

		got := runCompleteExport(t, newAfterCommandWordsCLI(), "x", "deploy", "")

		assert.Equal(t, `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)

		app := conga.New(newAfterCommandWordsCLI()).Name("app").Args([]string{"x", "deploy"})

		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown command "x"`, err.Error())
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, "", errlines.Note(err))
	})

	t.Run("earlier flag without its value", func(t *testing.T) {
		t.Parallel()

		got := runCompleteExport(t, newAfterCommandWordsCLI(), "--env", "--loud", "")

		assert.Equal(t, `{"candidates":[{"value":"deploy","display":"deploy","tag":"commands"},{"value":"store","display":"store","tag":"commands"},{"value":"completion","display":"completion","description":"Generate shell completion scripts","tag":"commands"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)

		app := conga.New(newAfterCommandWordsCLI()).Name("app").Args([]string{"--env", "--loud", "deploy"})

		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `flag --env=STRING requires a value`, err.Error())
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, "", errlines.Note(err))
	})
}

type sharedWithImplicitSiblingCLI struct {
	Serve  conga.Command[sharedWithImplicitSiblingServe] `implicit:"true"`
	Deploy conga.Command[sharedWithImplicitSiblingDeploy]
}

type sharedWithImplicitSiblingServe struct {
	Env conga.OptionalFlag[string]
}

func (c *sharedWithImplicitSiblingServe) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type sharedWithImplicitSiblingDeploy struct {
	Env conga.OptionalFlag[string] `bootstrap:"true"`

	seenEnv []string
}

func (c *sharedWithImplicitSiblingDeploy) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.seenEnv = append(c.seenEnv, c.Env.Get())

	return nil
}

func (c *sharedWithImplicitSiblingDeploy) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func TestCompletion_FlagSharedWithImplicitSibling(t *testing.T) {
	t.Parallel()

	t.Run("attached value", func(t *testing.T) {
		t.Parallel()

		var cli sharedWithImplicitSiblingCLI

		got := runCompleteExport(t, &cli, "--env=prod", "deploy", "-")

		assert.Equal(t, `{"candidates":[{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
		assert.Equal(t, []string{"prod"}, cli.Deploy.Get().seenEnv)
	})

	t.Run("separate value", func(t *testing.T) {
		t.Parallel()

		var cli sharedWithImplicitSiblingCLI

		got := runCompleteExport(t, &cli, "--env", "prod", "deploy", "-")

		assert.Equal(t, `{"candidates":[{"value":"--help","display":"--help","description":"Show help","tag":"longhand flags"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
		assert.Equal(t, []string{"prod"}, cli.Deploy.Get().seenEnv)
	})
}
