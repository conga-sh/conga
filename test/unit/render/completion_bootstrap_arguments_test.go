package render_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/predict"
)

type manifestBeforeSubcommandCLI struct {
	Quiet  conga.OptionalFlag[bool] `short:"q"`
	Deploy conga.Command[manifestBeforeSubcommandDeploy]
}

type manifestBeforeSubcommandDeploy struct {
	Env     conga.OptionalFlag[string] `short:"e"`
	Service conga.OptionalFlag[string] `predictor:"service"`
	File    conga.OptionalArg[string]  `bootstrap:"true"    default:"services.txt"`
	Target  conga.OptionalArg[string]  `predictor:"service"`

	manifest string
	services []string
}

func (c *manifestBeforeSubcommandDeploy) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.manifest = c.File.Get()

	content, err := os.ReadFile(c.manifest)
	if err != nil {
		return err
	}

	c.services = strings.Fields(string(content))

	return nil
}

func (c *manifestBeforeSubcommandDeploy) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func newManifestApp(cli *manifestBeforeSubcommandCLI) *conga.App[manifestBeforeSubcommandCLI] {
	return conga.New(cli).
		EnableCompletion().
		Name("app").
		Predictor("service", predict.Callback(func(_ predict.Context) predict.Predictor {
			return predict.Values(cli.Deploy.Get().services...)
		}))
}

func completeManifestServices(t *testing.T, cli *manifestBeforeSubcommandCLI, words ...string) string {
	t.Helper()

	var buffer bytes.Buffer

	args := append([]string{"__complete", "export"}, words...)
	app := newManifestApp(cli).
		Stdout(&buffer).
		Args(args)

	assert.NoError(t, app.RunContext(t.Context()))

	return buffer.String()
}

func TestCompletion_BootstrapArgumentAfterEarlyFlag(t *testing.T) {
	t.Parallel()

	t.Run("long flag before subcommand", func(t *testing.T) {
		t.Parallel()

		manifest := filepath.Join(t.TempDir(), "shop.txt")
		assert.NoError(t, os.WriteFile(manifest, []byte("api\nworker\n"), 0o600))

		var completeCLI manifestBeforeSubcommandCLI

		got := completeManifestServices(t, &completeCLI, "--env", "prod", "deploy", manifest, "--service", "")

		assert.Equal(t, `{"candidates":[{"value":"api","display":"api","tag":"values"},{"value":"worker","display":"worker","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
		assert.Equal(t, manifest, completeCLI.Deploy.Get().manifest)

		var runCLI manifestBeforeSubcommandCLI

		app := newManifestApp(&runCLI).
			Args([]string{
				"--env", "prod",
				"deploy",
				manifest,
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "prod", runCLI.Deploy.Get().Env.Get())
		assert.Equal(t, manifest, runCLI.Deploy.Get().File.Get())
		assert.Equal(t, manifest, runCLI.Deploy.Get().manifest)
	})

	t.Run("short flag before subcommand", func(t *testing.T) {
		t.Parallel()

		manifest := filepath.Join(t.TempDir(), "billing.txt")
		assert.NoError(t, os.WriteFile(manifest, []byte("invoices\nledger\n"), 0o600))

		var completeCLI manifestBeforeSubcommandCLI

		got := completeManifestServices(t, &completeCLI, "-e", "prod", "deploy", manifest, "--service", "")

		assert.Equal(t, `{"candidates":[{"value":"invoices","display":"invoices","tag":"values"},{"value":"ledger","display":"ledger","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
		assert.Equal(t, manifest, completeCLI.Deploy.Get().manifest)

		var runCLI manifestBeforeSubcommandCLI

		app := newManifestApp(&runCLI).
			Args([]string{
				"-e", "prod",
				"deploy",
				manifest,
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "prod", runCLI.Deploy.Get().Env.Get())
		assert.Equal(t, manifest, runCLI.Deploy.Get().File.Get())
		assert.Equal(t, manifest, runCLI.Deploy.Get().manifest)
	})

	t.Run("flag in a cluster before subcommand", func(t *testing.T) {
		t.Parallel()

		manifest := filepath.Join(t.TempDir(), "media.txt")
		assert.NoError(t, os.WriteFile(manifest, []byte("encoder\nthumbnails\n"), 0o600))

		var completeCLI manifestBeforeSubcommandCLI

		got := completeManifestServices(t, &completeCLI, "-qe", "prod", "deploy", manifest, "--service", "")

		assert.Equal(t, `{"candidates":[{"value":"encoder","display":"encoder","tag":"values"},{"value":"thumbnails","display":"thumbnails","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
		assert.Equal(t, manifest, completeCLI.Deploy.Get().manifest)

		var runCLI manifestBeforeSubcommandCLI

		app := newManifestApp(&runCLI).
			Args([]string{
				"-qe", "prod",
				"deploy",
				manifest,
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, runCLI.Quiet.Get())
		assert.Equal(t, "prod", runCLI.Deploy.Get().Env.Get())
		assert.Equal(t, manifest, runCLI.Deploy.Get().File.Get())
		assert.Equal(t, manifest, runCLI.Deploy.Get().manifest)
	})

	t.Run("second argument after the terminator", func(t *testing.T) {
		t.Parallel()

		manifest := filepath.Join(t.TempDir(), "search.txt")
		assert.NoError(t, os.WriteFile(manifest, []byte("indexer\nranker\n"), 0o600))

		var completeCLI manifestBeforeSubcommandCLI

		got := completeManifestServices(t, &completeCLI, "--env", "prod", "deploy", "--", manifest, "")

		assert.Equal(t, `{"candidates":[{"value":"indexer","display":"indexer","tag":"arguments"},{"value":"ranker","display":"ranker","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
		assert.Equal(t, manifest, completeCLI.Deploy.Get().manifest)

		var runCLI manifestBeforeSubcommandCLI

		app := newManifestApp(&runCLI).
			Args([]string{
				"--env", "prod",
				"deploy",
				"--",
				manifest,
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "prod", runCLI.Deploy.Get().Env.Get())
		assert.Equal(t, manifest, runCLI.Deploy.Get().File.Get())
		assert.Equal(t, manifest, runCLI.Deploy.Get().manifest)
	})

	t.Run("flag with equals value before subcommand", func(t *testing.T) {
		t.Parallel()

		manifest := filepath.Join(t.TempDir(), "mail.txt")
		assert.NoError(t, os.WriteFile(manifest, []byte("relay\nbounces\n"), 0o600))

		var completeCLI manifestBeforeSubcommandCLI

		got := completeManifestServices(t, &completeCLI, "--env=prod", "deploy", manifest, "--service", "")

		assert.Equal(t, `{"candidates":[{"value":"relay","display":"relay","tag":"values"},{"value":"bounces","display":"bounces","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
		assert.Equal(t, manifest, completeCLI.Deploy.Get().manifest)

		var runCLI manifestBeforeSubcommandCLI

		app := newManifestApp(&runCLI).
			Args([]string{
				"--env=prod",
				"deploy",
				manifest,
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "prod", runCLI.Deploy.Get().Env.Get())
		assert.Equal(t, manifest, runCLI.Deploy.Get().File.Get())
		assert.Equal(t, manifest, runCLI.Deploy.Get().manifest)
	})
}

// The default manifest path is relative, so this test changes the working
// directory and cannot run in parallel.
func TestCompletion_BootstrapArgumentUnsetAfterEarlyFlag(t *testing.T) {
	t.Chdir(t.TempDir())
	assert.NoError(t, os.WriteFile("services.txt", []byte("gateway\nscheduler\n"), 0o600))

	var completeCLI manifestBeforeSubcommandCLI

	got := completeManifestServices(t, &completeCLI, "--env", "prod", "deploy", "--service", "")

	assert.Equal(t, `{"candidates":[{"value":"gateway","display":"gateway","tag":"values"},{"value":"scheduler","display":"scheduler","tag":"values"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	assert.Equal(t, "services.txt", completeCLI.Deploy.Get().manifest)

	var runCLI manifestBeforeSubcommandCLI

	app := newManifestApp(&runCLI).
		Args([]string{
			"--env", "prod",
			"deploy",
		})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "prod", runCLI.Deploy.Get().Env.Get())
	assert.Equal(t, "services.txt", runCLI.Deploy.Get().File.Get())
	assert.Equal(t, "services.txt", runCLI.Deploy.Get().manifest)
}

type rawManifestsBeforeSubcommandCLI struct {
	Deploy conga.Command[rawManifestsBeforeSubcommandDeploy]
}

type rawManifestsBeforeSubcommandDeploy struct {
	Env       conga.OptionalFlag[string]
	Force     conga.OptionalFlag[bool] `negatable:"true"`
	Manifests conga.RawArgs            `bootstrap:"true" predictor:"service"`

	manifests []string
	services  []string
}

func (c *rawManifestsBeforeSubcommandDeploy) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.manifests = c.Manifests.Get()
	c.services = nil

	for _, manifest := range c.manifests {
		content, err := os.ReadFile(manifest)
		if err != nil {
			return err
		}

		c.services = append(c.services, strings.Fields(string(content))...)
	}

	return nil
}

func (c *rawManifestsBeforeSubcommandDeploy) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func newRawManifestsApp(cli *rawManifestsBeforeSubcommandCLI) *conga.App[rawManifestsBeforeSubcommandCLI] {
	return conga.New(cli).
		EnableCompletion().
		Name("app").
		Predictor("service", predict.Callback(func(_ predict.Context) predict.Predictor {
			return predict.Values(cli.Deploy.Get().services...)
		}))
}

func completeRawManifestServices(t *testing.T, cli *rawManifestsBeforeSubcommandCLI, words ...string) string {
	t.Helper()

	var buffer bytes.Buffer

	args := append([]string{"__complete", "export"}, words...)
	app := newRawManifestsApp(cli).
		Stdout(&buffer).
		Args(args)

	assert.NoError(t, app.RunContext(t.Context()))

	return buffer.String()
}

func TestCompletion_BootstrapRawArgsAfterEarlyFlag(t *testing.T) {
	t.Parallel()

	t.Run("flag with separate value before subcommand", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		frontend := filepath.Join(dir, "frontend.txt")
		backend := filepath.Join(dir, "backend.txt")

		assert.NoError(t, os.WriteFile(frontend, []byte("web\n"), 0o600))
		assert.NoError(t, os.WriteFile(backend, []byte("api\n"), 0o600))

		var completeCLI rawManifestsBeforeSubcommandCLI

		got := completeRawManifestServices(t, &completeCLI, "--env", "prod", "deploy", frontend, backend, "")

		assert.Equal(t, `{"candidates":[{"value":"web","display":"web","tag":"arguments"},{"value":"api","display":"api","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
		assert.Equal(t, []string{frontend, backend}, completeCLI.Deploy.Get().manifests)

		var runCLI rawManifestsBeforeSubcommandCLI

		app := newRawManifestsApp(&runCLI).
			Args([]string{
				"--env", "prod",
				"deploy",
				frontend,
				backend,
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "prod", runCLI.Deploy.Get().Env.Get())
		assert.Equal(t, []string{frontend, backend}, runCLI.Deploy.Get().Manifests.Get())
		assert.Equal(t, []string{frontend, backend}, runCLI.Deploy.Get().manifests)
	})

	t.Run("bool flag before subcommand", func(t *testing.T) {
		t.Parallel()

		manifest := filepath.Join(t.TempDir(), "reports.txt")
		assert.NoError(t, os.WriteFile(manifest, []byte("exporter\n"), 0o600))

		var completeCLI rawManifestsBeforeSubcommandCLI

		got := completeRawManifestServices(t, &completeCLI, "--force", "deploy", manifest, "")

		assert.Equal(t, `{"candidates":[{"value":"exporter","display":"exporter","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
		assert.Equal(t, []string{manifest}, completeCLI.Deploy.Get().manifests)

		var runCLI rawManifestsBeforeSubcommandCLI

		app := newRawManifestsApp(&runCLI).
			Args([]string{
				"--force",
				"deploy",
				manifest,
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.True(t, runCLI.Deploy.Get().Force.Get())
		assert.Equal(t, []string{manifest}, runCLI.Deploy.Get().Manifests.Get())
		assert.Equal(t, []string{manifest}, runCLI.Deploy.Get().manifests)
	})

	t.Run("negated flag before subcommand", func(t *testing.T) {
		t.Parallel()

		manifest := filepath.Join(t.TempDir(), "cache.txt")
		assert.NoError(t, os.WriteFile(manifest, []byte("evictor\n"), 0o600))

		var completeCLI rawManifestsBeforeSubcommandCLI

		got := completeRawManifestServices(t, &completeCLI, "--no-force", "deploy", manifest, "")

		assert.Equal(t, `{"candidates":[{"value":"evictor","display":"evictor","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
		assert.Equal(t, []string{manifest}, completeCLI.Deploy.Get().manifests)

		var runCLI rawManifestsBeforeSubcommandCLI

		app := newRawManifestsApp(&runCLI).
			Args([]string{
				"--no-force",
				"deploy",
				manifest,
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.False(t, runCLI.Deploy.Get().Force.Get())
		assert.Equal(t, conga.SourceCLI, runCLI.Deploy.Get().Force.Source())
		assert.Equal(t, []string{manifest}, runCLI.Deploy.Get().Manifests.Get())
		assert.Equal(t, []string{manifest}, runCLI.Deploy.Get().manifests)
	})

	t.Run("flag with equals value before subcommand", func(t *testing.T) {
		t.Parallel()

		manifest := filepath.Join(t.TempDir(), "auth.txt")
		assert.NoError(t, os.WriteFile(manifest, []byte("sessions\n"), 0o600))

		var completeCLI rawManifestsBeforeSubcommandCLI

		got := completeRawManifestServices(t, &completeCLI, "--env=prod", "deploy", manifest, "")

		assert.Equal(t, `{"candidates":[{"value":"sessions","display":"sessions","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
		assert.Equal(t, []string{manifest}, completeCLI.Deploy.Get().manifests)

		var runCLI rawManifestsBeforeSubcommandCLI

		app := newRawManifestsApp(&runCLI).
			Args([]string{
				"--env=prod",
				"deploy",
				manifest,
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "prod", runCLI.Deploy.Get().Env.Get())
		assert.Equal(t, []string{manifest}, runCLI.Deploy.Get().Manifests.Get())
		assert.Equal(t, []string{manifest}, runCLI.Deploy.Get().manifests)
	})
}

type rawBesideImplicitSiblingCLI struct {
	Deploy conga.Command[rawBesideImplicitSiblingDeploy] `implicit:"true"`
	Exec   conga.Command[rawBesideImplicitSiblingExec]
}

type rawBesideImplicitSiblingDeploy struct {
	Env conga.OptionalFlag[string]
}

func (c *rawBesideImplicitSiblingDeploy) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type rawBesideImplicitSiblingExec struct {
	Words conga.RawArgs `bootstrap:"true"`

	words []string
}

func (c *rawBesideImplicitSiblingExec) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.words = c.Words.Get()

	return nil
}

func (c *rawBesideImplicitSiblingExec) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

// --env is typed before exec, which does not declare it, so the run rejects the
// line and exec's RawArgs never receive the flag or its value.
func TestCompletion_ImplicitSiblingFlagBeforeRawCommand(t *testing.T) {
	t.Parallel()

	var completeCLI rawBesideImplicitSiblingCLI

	got := runCompleteExport(t, &completeCLI, "--env", "x", "exec", "y", "")

	assert.Equal(t, `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
	assert.Equal(t, []string{"y"}, completeCLI.Exec.Get().words)

	var runCLI rawBesideImplicitSiblingCLI

	app := conga.New(&runCLI).
		EnableCompletion().
		Name("app").
		Args([]string{
			"--env", "x",
			"exec",
			"y",
		})

	err := app.RunContext(t.Context())

	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown flag "--env"`, err.Error())
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, "", errlines.Note(err))
}

func TestCompletion_ShortFlagWithoutLetterStartsRawArgs(t *testing.T) {
	t.Parallel()

	t.Run("run", func(t *testing.T) {
		t.Parallel()

		var cli rawBesideImplicitSiblingCLI

		app := conga.New(&cli).
			EnableCompletion().
			Name("app").
			Args([]string{"exec", "-=v", "x"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"-=v", "x"}, cli.Exec.Get().words)
	})

	t.Run("completing the word after it", func(t *testing.T) {
		t.Parallel()

		var cli rawBesideImplicitSiblingCLI

		got := runCompleteExport(t, &cli, "exec", "-=v", "x", "")

		assert.Equal(t, `{"candidates":[],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, got)
		assert.Equal(t, []string{"-=v", "x"}, cli.Exec.Get().words)
	})
}

type dashManifestCLI struct {
	Deploy conga.Command[dashManifestDeploy]
}

type dashManifestDeploy struct {
	Env   conga.OptionalFlag[string]
	File  conga.OptionalArg[string] `bootstrap:"true"`
	Extra conga.DashArgs            `bootstrap:"true" predictor:"service"`

	manifest string
	extra    []string
	services []string
}

func (c *dashManifestDeploy) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.manifest = c.File.Get()
	c.extra = c.Extra.Get()

	content, err := os.ReadFile(c.manifest)
	if err != nil {
		return err
	}

	c.services = strings.Fields(string(content))

	return nil
}

func (c *dashManifestDeploy) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func newDashManifestApp(cli *dashManifestCLI) *conga.App[dashManifestCLI] {
	return conga.New(cli).
		EnableCompletion().
		Name("app").
		Predictor("service", predict.Callback(func(_ predict.Context) predict.Predictor {
			return predict.Values(cli.Deploy.Get().services...)
		}))
}

func TestCompletion_BootstrapDashArgsAfterEarlyFlag(t *testing.T) {
	t.Parallel()

	manifest := filepath.Join(t.TempDir(), "queue.txt")
	assert.NoError(t, os.WriteFile(manifest, []byte("producer\nconsumer\n"), 0o600))

	var (
		buffer      bytes.Buffer
		completeCLI dashManifestCLI
	)

	completeApp := newDashManifestApp(&completeCLI).
		Stdout(&buffer).
		Args([]string{
			"__complete", "export",
			"--env", "prod",
			"deploy",
			manifest,
			"--",
			"a",
			"b",
			"",
		})

	completeErr := completeApp.RunContext(t.Context())

	assert.NoError(t, completeErr)
	assert.Equal(t, `{"candidates":[{"value":"producer","display":"producer","tag":"arguments"},{"value":"consumer","display":"consumer","tag":"arguments"}],"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`, buffer.String())
	assert.Equal(t, manifest, completeCLI.Deploy.Get().manifest)
	assert.Equal(t, []string{"a", "b"}, completeCLI.Deploy.Get().extra)

	var runCLI dashManifestCLI

	app := newDashManifestApp(&runCLI).
		Args([]string{
			"--env", "prod",
			"deploy",
			manifest,
			"--",
			"a",
			"b",
		})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, "prod", runCLI.Deploy.Get().Env.Get())
	assert.Equal(t, manifest, runCLI.Deploy.Get().File.Get())
	assert.Equal(t, []string{"a", "b"}, runCLI.Deploy.Get().Extra.Get())
	assert.Equal(t, manifest, runCLI.Deploy.Get().manifest)
	assert.Equal(t, []string{"a", "b"}, runCLI.Deploy.Get().extra)
}
