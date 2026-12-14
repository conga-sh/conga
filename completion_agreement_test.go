package conga_test

import (
	"context"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
)

type completionAgreementDeployCmd struct {
	Env conga.OptionalFlag[string] `enum:"prod,dev" short:"e"`
}

func (*completionAgreementDeployCmd) Run(context.Context, *conga.Session) error { return nil }

type completionAgreementCLI struct {
	Deploy conga.Command[completionAgreementDeployCmd] `name:"deploy"`
}

func TestCompletionAgreement_EnvFlagBeforeDeployBinds(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string
	}{
		{name: "separate value", args: []string{"--env", "prod", "deploy"}},
		{name: "attached value", args: []string{"--env=prod", "deploy"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cli := new(completionAgreementCLI)
			app := conga.New(cli).Args(tc.args)

			assert.NoError(t, app.Run())
			assert.Equal(t, "prod", cli.Deploy.Get().Env.Get())
		})
	}
}

type completionAgreementHiddenLeaf struct {
	HiddenFlag conga.OptionalFlag[string] `name:"hidden-flag"`
	File       conga.RequiredArg[string]  `enum:"secret-a.ts,secret-b.ts"`
}

func (*completionAgreementHiddenLeaf) Run(context.Context, *conga.Session) error { return nil }

type completionAgreementBuildLeaf struct{}

func (*completionAgreementBuildLeaf) Run(context.Context, *conga.Session) error { return nil }

type completionAgreementHiddenCLI struct {
	Exec  conga.Command[completionAgreementHiddenLeaf] `hidden:"true" implicit:"true" name:"run"`
	Build conga.Command[completionAgreementBuildLeaf]  `name:"build"`
}

func TestCompletionAgreement_HiddenImplicitFlagBindsOperand(t *testing.T) {
	t.Parallel()

	cli := new(completionAgreementHiddenCLI)
	app := conga.New(cli).Args([]string{"--hidden-flag=v", "secret-a.ts"})

	assert.NoError(t, app.Run())
	assert.Equal(t, "v", cli.Exec.Get().HiddenFlag.Get())
	assert.Equal(t, "secret-a.ts", cli.Exec.Get().File.Get())
}

type completionAgreementClusterCLI struct {
	Debug conga.OptionalFlag[bool]   `short:"d"`
	Group conga.OptionalFlag[string] `enum:"x,y" short:"g"`
}

func (*completionAgreementClusterCLI) Run(context.Context, *conga.Session) error { return nil }

type completionAgreementTagsDeployCmd struct {
	Env     conga.OptionalFlag[string] `enum:"prod,dev"        short:"e"`
	Cluster conga.OptionalFlag[string] `predictor:"tags-check"`
}

func (*completionAgreementTagsDeployCmd) Run(context.Context, *conga.Session) error { return nil }

type completionAgreementTagsCLI struct {
	Tags   conga.OptionalFlag[[]string]                    `name:"tags"`
	Deploy conga.Command[completionAgreementTagsDeployCmd] `name:"deploy"`
}

// A root slice flag typed after a deferred leaf flag and before the
// subcommand name reaches predictors exactly once, as the run binds it.
func TestCompletionAgreement_ChainSliceFlagNotDuplicatedForPredictor(t *testing.T) {
	t.Parallel()

	app := conga.New[completionAgreementTagsCLI]().
		EnableCompletion().
		Predictor("tags-check", predict.Callback(func(ctx predict.Context) predict.Predictor {
			return predict.Values(strings.Join(ctx.FlagValues("tags"), ","))
		}))

	result, _ := app.CompleteForShell("bash", []string{"--env", "prod", "--tags", "a", "--tags", "b", "deploy", "--cluster", ""})

	values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
	assert.Equal(t, []string{"a,b"}, values)
}

func TestCompletionAgreement_ShortClusterAttachedValueBinds(t *testing.T) {
	t.Parallel()

	cli := new(completionAgreementClusterCLI)
	app := conga.New(cli).Args([]string{"-dg=x"})

	assert.NoError(t, app.Run())
	assert.True(t, cli.Debug.Get())
	assert.Equal(t, "x", cli.Group.Get())
}
