package config_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

type keyCaseDeployCmd struct {
	noopRunner

	MaxConns conga.OptionalFlag[int] `safe:"true"`
}

type keyCaseCLI struct {
	noopRunner

	APIEndpoint conga.OptionalFlag[string] `safe:"true"`
	APIURL      conga.OptionalFlag[string] `config:"api-url" name:"api-url" safe:"true"`

	DeployApp conga.Command[keyCaseDeployCmd]
}

func TestConfigKeyCase_SnakeCaseBindsDerivedKeys(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFile(t, `{"api_endpoint": "https://a.example", "api-url": "https://b.example", "deploy_app": {"max_conns": 5}}`)

	cli := new(keyCaseCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath), conga.ConfigKeyCase(conga.SnakeCase)).
		Args([]string{"deploy-app"})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "https://a.example", cli.APIEndpoint.Get())
	assert.Equal(t, "https://b.example", cli.APIURL.Get())
	assert.Equal(t, 5, cli.DeployApp.Get().MaxConns.Get())
}

func TestConfigKeyCase_CamelCaseRejectsKebabKey(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFile(t, `{"api-endpoint": "https://a.example"}`)

	cli := new(keyCaseCLI)
	app := conga.New(cli).
		Name("app").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath), conga.ConfigKeyCase(conga.CamelCase)).
		Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown key "api-endpoint" in command "app"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 2", cfgPath)}, errlines.Origins(err))
	assert.Equal(t, `did you mean "apiEndpoint"?`, errlines.Hint(err))
	assert.Equal(t, conga.SourceNone, cli.APIEndpoint.Source())
	assert.Equal(t, "", cli.APIEndpoint.Get())
}

func TestConfigKeyCase_CoercionErrorNamesCasedKey(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFile(t, `{"deploy_app": {"max_conns": "many"}}`)

	cli := new(keyCaseCLI)
	app := conga.New(cli).
		Name("app").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath), conga.ConfigKeyCase(conga.SnakeCase)).
		Args([]string{"deploy-app"})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid integer value "many" for flag --max-conns`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config key "deploy_app.max_conns" in config file %q, line 1, column 30`, cfgPath)}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
	assert.Equal(t, conga.SourceNone, cli.DeployApp.Get().MaxConns.Source())
	assert.Equal(t, 0, cli.DeployApp.Get().MaxConns.Get())
}

func TestConfigKeyCase_WhyShowsCasedConfigPath(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[keyCaseCLI]().
		Name("app").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{}`)), conga.ConfigKeyCase(conga.SnakeCase)).
		EnableWhy().
		Stdout(&buffer).
		Args([]string{"deploy-app", "--why"})

	err := app.Run()

	assert.NoError(t, err)

	rows := map[string]string{}

	for line := range strings.SplitSeq(buffer.String(), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 1 && strings.HasPrefix(fields[0], "--") {
			rows[fields[0]] = fields[len(fields)-1]
		}
	}

	assert.Equal(t, "deploy_app.max_conns", rows["--max-conns"])
	assert.Equal(t, "api_endpoint", rows["--api-endpoint"])
	assert.Equal(t, "api-url", rows["--api-url"])
}

func TestConfigKeyCase_UnknownKeyCasePanics(t *testing.T) {
	t.Parallel()

	assertx.PanicsWithValue(t, "conga: app.ConfigOptions(conga.ConfigKeyCase(...)): unknown key case", func() {
		conga.ConfigKeyCase(conga.KeyCase(9))
	})
}
