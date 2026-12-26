package config_test

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/netip"
	"net/url"
	"os/user"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder"
	"github.com/conga-sh/conga/decoder/hcl"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/decoder/yaml"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/network"
	"github.com/conga-sh/conga/system"
	"github.com/conga-sh/conga/timezone"
	"github.com/conga-sh/conga/uri"
)

type valueShapeDeployCmd struct {
	Replicas conga.OptionalFlag[int] `name:"replicas"`
}

func (*valueShapeDeployCmd) Run(_ context.Context, _ *conga.Session) error { return nil }

type valueShapeStatusCmd struct{}

func (*valueShapeStatusCmd) Run(_ context.Context, _ *conga.Session) error { return nil }

type valueShapeCLI struct {
	noopRunner

	Name    conga.OptionalFlag[string]
	Tags    conga.OptionalFlag[[]string]
	Semi    conga.OptionalFlag[[]string]          `sep:";"`
	Names   conga.OptionalFlag[[]string]          `sep:"none"`
	Ports   conga.OptionalFlag[[]network.Port]    `name:"ports"`
	Counts  conga.OptionalFlag[[]int]             `name:"counts"`
	Limits  conga.OptionalFlag[map[string]int]    `name:"limits"`
	Labels  conga.OptionalFlag[map[string]string] `name:"labels"`
	Verbose conga.Counter
	Timeout conga.OptionalFlag[time.Duration]
	Size    conga.OptionalFlag[conga.ByteSize]
	When    conga.OptionalFlag[time.Time]
	Secret  conga.OptionalFlag[string] `config:"-"`
	Pool    conga.OptionalFlag[string] `config:"db.pool.size"`
	Host    conga.OptionalFlag[string] `config:"db.host"`

	Deploy conga.Command[valueShapeDeployCmd]
	Status conga.Command[valueShapeStatusCmd]
}

// runShape writes content as a config file named name, decodes it with every
// decoder and runs the app with args.
func runShape(t *testing.T, name, content string, args ...string) (*valueShapeCLI, string, error) {
	t.Helper()

	cfgPath := writeConfigFixture(t, name, []byte(content))
	cli := new(valueShapeCLI)
	err := conga.New(cli).
		Name("shop").
		RegisterDecoder(".json", json.Decode).
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".hcl", hcl.Decode).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args(args).
		Run()

	return cli, cfgPath, err
}

func TestConfigValueShapes_RejectedShapes(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		content string
		message string
		note    string
		key     string
		line    string
	}{
		{"list for string", "name: [alice, bob]\n", `invalid string value for flag --name`, "got a list", "name", ", line 1, column 7"},
		{"map for string", "name: {first: alice}\n", `invalid string value for flag --name`, "got a map", "name", ", line 1, column 7"},
		{"list for subcommand integer", "deploy: {replicas: [1, 2]}\n", `invalid integer value for flag --replicas`, "got a list", "deploy.replicas", ", line 1, column 20"},
		{"nested list in string slice", "tags: [[a], b]\n", `invalid string value for flag --tags`, "item 1 is a list", "tags", ", line 1, column 8"},
		{"nested list in port slice", "ports: [80, [443, 8443]]\n", `invalid port value for flag --ports`, "item 2 is a list", "ports", ", line 1, column 13"},
		{"map item in integer slice", "counts: [1, {a: 2}]\n", `invalid integer value for flag --counts`, "item 2 is a map", "counts", ", line 1, column 13"},
		{"list as map flag entry", "limits: {api: [10, 20]}\n", `invalid integer value for flag --limits`, `entry "api" is a list`, "limits", ", line 1, column 15"},
		{"map as map flag entry", "limits: {api: {a: 1}}\n", `invalid integer value for flag --limits`, `entry "api" is a map`, "limits", ", line 1, column 15"},
		{"map for slice", "tags: {a: 1}\n", `invalid string value for flag --tags`, "got a map", "tags", ", line 1, column 7"},
		{"list for subcommand", "deploy: [eu, us]\n", `subcommand "deploy" takes a section, but got a list`, "", "deploy", ", line 1, column 9"},
		{"scalar for subcommand", "deploy: fast\n", `subcommand "deploy" takes a section, but got a single value`, "", "deploy", ", line 1, column 9"},
		{"scalar for namespace", "db: localhost\n", `namespace "db" takes a section, but got a single value`, "", "db", ", line 1, column 5"},
		{"list for namespace", "db: [a, b]\n", `namespace "db" takes a section, but got a list`, "", "db", ", line 1, column 5"},
		{"list for nested namespace", "db: {pool: [a, b]}\n", `namespace "db.pool" takes a section, but got a list`, "", "db.pool", ", line 1, column 12"},
		{"scalar for nested namespace", "db: {pool: x}\n", `namespace "db.pool" takes a section, but got a single value`, "", "db.pool", ", line 1, column 12"},
		{"map for namespaced flag", "db: {host: {a: b}}\n", `invalid string value for flag --host`, "got a map", "db.host", ", line 1, column 12"},
		{"map item for map flag", "limits: [{api: 10}]\n", `invalid key-value pair for flag --limits`, "item 1 is a map", "limits", ", line 1, column 10"},
		{"list item for map flag", "limits: [[\"a=1\"]]\n", `invalid key-value pair for flag --limits`, "item 1 is a list", "limits", ", line 1, column 10"},
		{"null item for map flag", "limits: [\"a=1\", null]\n", `invalid key-value pair for flag --limits`, "item 2 is null", "limits", ", line 1, column 17"},
		{"null item for slice", "tags: [a, null]\n", `invalid string value for flag --tags`, "item 2 is null", "tags", ", line 1, column 11"},
		{"list for counter", "verbose: [1]\n", `invalid unsigned integer value for flag --verbose`, "got a list", "verbose", ", line 1, column 10"},
		{"list for duration", "timeout: [1s]\n", `invalid duration value for flag --timeout`, "got a list", "timeout", ", line 1, column 10"},
		{"list for byte size", "size: [1kb]\n", `invalid byte size value for flag --size`, "got a list", "size", ", line 1, column 7"},
		{"map for time", "when: {a: b}\n", `invalid time value for flag --when`, "got a map", "when", ", line 1, column 7"},
		{"list for excluded flag", "secret: [a]\n", `key "secret" is excluded from config files in command "shop"`, "", "", ", line 1, column 1"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, cfgPath, err := runShape(t, "shop.yaml", testCase.content, "status")

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))

			want := fmt.Sprintf(`config key %q in config file %q%s`, testCase.key, cfgPath, testCase.line)
			if testCase.key == "" {
				want = fmt.Sprintf(`config file %q%s`, cfgPath, testCase.line)
			}

			assert.Equal(t, []string{want}, errlines.Origins(err))
			assert.Equal(t, "", errlines.Hint(err))
		})
	}
}

func TestConfigValueShapes_NullSectionBindsNothing(t *testing.T) {
	t.Parallel()

	// Empty or null subcommand or namespace sections bind nothing instead of
	// reporting an unknown key.
	for _, key := range []string{"deploy", "db"} {
		_, _, err := runShape(t, "shop.yaml", key+": null\n", "status")

		assert.NoError(t, err, key)
	}
}

func TestConfigValueShapes_ShapeErrorFailsEveryRunButHelp(t *testing.T) {
	t.Parallel()

	content := "deploy: {replicas: [1, 2]}\n"

	_, cfgPath, err := runShape(t, "shop.yaml", content, "status")

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid integer value for flag --replicas`, err.Error())
	assert.Equal(t, "got a list", errlines.Note(err))
	assert.Equal(t, []string{fmt.Sprintf(`config key "deploy.replicas" in config file %q, line 1, column 20`, cfgPath)}, errlines.Origins(err))

	for _, args := range [][]string{{"--help"}, {"status", "--help"}} {
		_, _, err := runShape(t, "shop.yaml", content, args...)

		assert.NoError(t, err, "args %v", args)
	}
}

func TestConfigValueShapes_ListItemsBindAsWritten(t *testing.T) {
	t.Parallel()

	cli, _, err := runShape(t, "shop.yaml", `tags: ["a,b", c]
semi: [a, b, "c;d"]
names: ["Doe, John", "Roe, Jane"]
counts: [1, 2]
ports: [80, 443]
`, "status")

	assert.NoError(t, err)
	assert.Equal(t, []string{"a,b", "c"}, cli.Tags.Get())
	assert.Equal(t, []string{"a", "b", "c;d"}, cli.Semi.Get())
	assert.Equal(t, []string{"Doe, John", "Roe, Jane"}, cli.Names.Get())
	assert.Equal(t, []int{1, 2}, cli.Counts.Get())
	assert.Equal(t, []network.Port{80, 443}, cli.Ports.Get())
}

func TestConfigValueShapes_ListItemsAreNotTrimmed(t *testing.T) {
	t.Parallel()

	cli, _, err := runShape(t, "shop.yaml", "tags: [\" a \", b]\n", "status")

	assert.NoError(t, err)
	assert.Equal(t, []string{" a ", "b"}, cli.Tags.Get())

	_, cfgPath, err := runShape(t, "shop.yaml", "counts: [\" 80 \"]\n", "status")

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid integer value " 80 " for flag --counts`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config key "counts" in config file %q, line 1, column 9`, cfgPath)}, errlines.Origins(err))
}

func TestConfigValueShapes_StringForSliceIsSplitAndTrimmed(t *testing.T) {
	t.Parallel()

	cli, _, err := runShape(t, "shop.yaml", "tags: \" a , b \"\n", "status")

	assert.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, cli.Tags.Get())
}

func TestConfigValueShapes_EmptyStringItemIsAValue(t *testing.T) {
	t.Parallel()

	cli, _, err := runShape(t, "shop.yaml", "tags: [\"\"]\n", "status")

	assert.NoError(t, err)
	assert.Equal(t, []string{""}, cli.Tags.Get())

	_, cfgPath, err := runShape(t, "shop.yaml", "ports: [\"80\", \"\"]\n", "status")

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid port "" for flag --ports`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config key "ports" in config file %q, line 1, column 8`, cfgPath)}, errlines.Origins(err))
}

func TestConfigValueShapes_EmptyListIsAValue(t *testing.T) {
	t.Parallel()

	cli, _, err := runShape(t, "shop.yaml", "tags: []\n", "status")

	assert.NoError(t, err)
	assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
	assert.Equal(t, []string{}, cli.Tags.Get())

	cli, _, err = runShape(t, "shop.json", `{"tags": []}`, "status")

	assert.NoError(t, err)
	assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
	assert.Equal(t, []string{}, cli.Tags.Get())

	cli, _, err = runShape(t, "shop.hcl", "tags = []\n", "status")

	assert.NoError(t, err)
	assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
	assert.Equal(t, []string{}, cli.Tags.Get())

	cli, _, err = runShape(t, "shop.toml", "tags = []\n", "status")

	assert.NoError(t, err)
	assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
	assert.Equal(t, []string{}, cli.Tags.Get())
}

func TestConfigValueShapes_NullItemFailsInEveryFormat(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct{ content, line string }{
		"shop.yaml": {"tags: [a, null]\n", ", line 1, column 11"},
		"shop.json": {`{"tags": ["a", null]}`, ", line 1, column 16"},
		"shop.hcl":  {"tags = [\"a\", null]\n", ", line 1, column 14"},
	} {
		_, cfgPath, err := runShape(t, name, testCase.content, "status")

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid string value for flag --tags`, err.Error(), name)
		assert.Equal(t, "item 2 is null", errlines.Note(err), name)
		assert.Equal(t, []string{fmt.Sprintf(`config key "tags" in config file %q%s`, cfgPath, testCase.line)}, errlines.Origins(err), name)
	}
}

func TestConfigValueShapes_CommaItemsInEveryFormat(t *testing.T) {
	t.Parallel()

	for name, content := range map[string]string{
		"shop.yaml": "tags: [\"a,b\", c]\n",
		"shop.json": `{"tags": ["a,b", "c"]}`,
		"shop.hcl":  "tags = [\"a,b\", \"c\"]\n",
		"shop.toml": "tags = [\"a,b\", \"c\"]\n",
	} {
		cli, _, err := runShape(t, name, content, "status")

		assert.NoError(t, err, name)
		assert.Equal(t, []string{"a,b", "c"}, cli.Tags.Get(), name)
	}
}

func TestConfigValueShapes_MapFlagStillTakesKeyValueTokens(t *testing.T) {
	t.Parallel()

	cli, _, err := runShape(t, "shop.yaml", "labels: [\"a=b\", \"c=d,e\"]\nlimits: {api: 10}\n", "status")

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"a": "b", "c": "d,e"}, cli.Labels.Get())
	assert.Equal(t, map[string]int{"api": 10}, cli.Limits.Get())
}

func TestConfigValueShapes_SnakeCaseKeyPaths(t *testing.T) {
	t.Parallel()

	for key, testCase := range map[string]struct{ content, message, from, line, note string }{
		"subcommand flag": {"dry_run: {max_retries: [1, 2]}\n", `invalid integer value for flag --max-retries`, `dry_run.max_retries`, ", line 1, column 24", "got a list"},
		"subcommand":      {"dry_run: [a]\n", `subcommand "dry-run" takes a section, but got a list`, `dry_run`, ", line 1, column 10", ""},
		"namespace":       {"dry_run: {db: {pool: [a]}}\n", `namespace "dry-run.db.pool" takes a section, but got a list`, `dry_run.db.pool`, ", line 1, column 22", ""},
		"namespace flag":  {"dry_run: {db: {host: [a]}}\n", `invalid string value for flag --host`, `dry_run.db.host`, ", line 1, column 22", "got a list"},
	} {
		cfgPath := writeConfigFixture(t, "shop.yaml", []byte(testCase.content))
		app := conga.New[snakeValueShapeCLI]().
			Name("shop").
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath), conga.ConfigKeyCase(conga.SnakeCase)).
			Args([]string{"dry-run"})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, testCase.message, err.Error(), key)
		assert.Equal(t, []string{fmt.Sprintf(`config key %q in config file %q%s`, testCase.from, cfgPath, testCase.line)}, errlines.Origins(err), key)
		assert.Equal(t, testCase.note, errlines.Note(err), key)
		assert.Equal(t, "", errlines.Hint(err), key)
		assert.Equal(t, 1, app.ExitCode(err), key)
	}
}

type snakeValueShapeDryRunCmd struct {
	MaxRetries conga.OptionalFlag[int]    `name:"max-retries"`
	Host       conga.OptionalFlag[string] `config:"db.host"      name:"host"`
	Pool       conga.OptionalFlag[string] `config:"db.pool.size" name:"pool"`
}

func (*snakeValueShapeDryRunCmd) Run(_ context.Context, _ *conga.Session) error { return nil }

type snakeValueShapeCLI struct {
	noopRunner

	DryRun conga.Command[snakeValueShapeDryRunCmd] `name:"dry-run"`
}

type shapeFeatureSet struct {
	Tracing bool
	Rollout int  `enum:"1,2"`
	Quota   uint `enum:"1,2"`
}

type shapeFeaturesCLI struct {
	noopRunner

	Features conga.Features[shapeFeatureSet] `config:"features" env:"-"`
}

func TestConfigValueShapes_FeatureEntries(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		content string
		message string
		note    string
		key     string
		line    string
	}{
		{"list for boolean", "features: {tracing: [true, false]}\n", `invalid boolean value for feature "tracing"`, "got a list", "features.tracing", ", line 1, column 21"},
		{"null for boolean", "features: {tracing: null}\n", `invalid boolean value for feature "tracing"`, "got null", "features.tracing", ", line 1, column 21"},
		{"list for signed", "features: {rollout: [1, 2]}\n", `invalid integer value for feature "rollout"`, "got a list", "features.rollout", ", line 1, column 21"},
		{"map for unsigned", "features: {quota: {a: 1}}\n", `invalid unsigned integer value for feature "quota"`, "got a map", "features.quota", ", line 1, column 19"},
		{"map token", "features: [{tracing: true}]\n", `invalid key-value pair for section "features"`, "item 1 is a map", "features", ", line 1, column 12"},
		{"list token", "features: [[\"tracing=true\"]]\n", `invalid key-value pair for section "features"`, "item 1 is a list", "features", ", line 1, column 12"},
		{"null token", "features: [null]\n", `invalid key-value pair for section "features"`, "item 1 is null", "features", ", line 1, column 12"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, "shop.yaml", []byte(testCase.content))
			app := conga.New[shapeFeaturesCLI]().
				Name("shop").
				EnableFeatures().
				RegisterDecoder(".yaml", yaml.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{})

			err := app.Run()

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, []string{fmt.Sprintf(`config key %q in config file %q%s`, testCase.key, cfgPath, testCase.line)}, errlines.Origins(err))
		})
	}
}

func TestConfigValueShapes_UnknownFeatureWithListReportsUnknownFeature(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("features: {bogus: [1, 2]}\n"))
	app := conga.New[shapeFeaturesCLI]().
		Name("shop").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown feature "bogus" in section "features"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q, line 1, column 12", cfgPath)}, errlines.Origins(err))
}

type shapeRequiredCLI struct {
	noopRunner

	Tags conga.RequiredFlag[[]string]
}

func TestConfigValueShapes_EmptyListRejectsRequiredFlag(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("tags: []\n"))
	app := conga.New[shapeRequiredCLI]().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "empty value for flag --tags", err.Error())
	diagnostic := conga.DiagnosticOf(err)
	assert.Equal(t, []string{fmt.Sprintf("config key %q in config file %q, line 1, column 7", "tags", cfgPath)}, diagnostic.Origins())
	assert.Equal(t, "", diagnostic.Note())
	assert.Equal(t, "", diagnostic.Hint())
	assert.Equal(t, 1, app.ExitCode(err))
}

type shapeGroupCLI struct {
	noopRunner

	Tags conga.OptionalFlag[[]string] `xor:"choice"`
	Name conga.OptionalFlag[string]   `xor:"choice"`
}

type shapeOneOfCLI struct {
	noopRunner

	Tags conga.OptionalFlag[[]string] `oneof:"choice"`
	Name conga.OptionalFlag[string]   `oneof:"choice"`
}

func TestConfigValueShapes_EmptyListCountsAsSuppliedInGroups(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("tags: []\nname: x\n"))
	app := conga.New[shapeGroupCLI]().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.Equal(t, "flags --tags and --name are mutually exclusive", err.Error())
	assert.Equal(t, []string{
		fmt.Sprintf(`--tags: config key "tags" in config file %q, line 1, column 7`, cfgPath),
		fmt.Sprintf(`--name: config key "name" in config file %q, line 2, column 7`, cfgPath),
	}, errlines.Origins(err))

	oneOfPath := writeConfigFixture(t, "shop.yaml", []byte("tags: []\n"))
	oneOf := new(shapeOneOfCLI)
	oneOfApp := conga.New(oneOf).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(oneOfPath)).
		Args([]string{})

	err = oneOfApp.Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{}, oneOf.Tags.Get())
}

type shapeDefaultCLI struct {
	noopRunner

	Tags conga.OptionalFlag[[]string] `default:"x,y"`
}

func TestConfigValueShapes_EmptyListReplacesDefaultAndLowerFile(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("tags: []\n"))
	cli := new(shapeDefaultCLI)
	app := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{}, cli.Tags.Get())
	assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
}

type shapeCascadeCLI struct {
	noopRunner

	Config conga.ConfigFile `multi:"true"`
	Tags   conga.OptionalFlag[[]string]
}

func TestConfigValueShapes_EmptyListReplacesLowerConfigLayer(t *testing.T) {
	t.Parallel()

	lower := writeConfigFixture(t, "lower.yaml", []byte("tags: [a, b]\n"))
	higher := writeConfigFixture(t, "higher.yaml", []byte("tags: []\n"))
	cli := new(shapeCascadeCLI)
	app := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{}, cli.Tags.Get())
}

type shapeDocumentCLI struct {
	noopRunner

	Tags conga.OptionalFlag[[]string]
}

func (c *shapeDocumentCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	document := &conga.ConfigDocument{}
	document.From("override").List("tags", nil)
	handle.SetConfig(document)

	return nil
}

func TestConfigValueShapes_TypedNilSliceFromDocumentReplacesFileList(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("tags: [a, b]\n"))
	cli := new(shapeDocumentCLI)
	app := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{}, cli.Tags.Get())
	assert.Equal(t, conga.SourceConfig, cli.Tags.Source())
}

type shapeLevelCLI struct {
	noopRunner

	Level conga.OptionalFlag[level]
}

type shapeIntCLI struct {
	noopRunner

	Count conga.OptionalFlag[int]
}

func TestConfigValueShapes_RegisteredParserNamesItsType(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("level: [debug, info]\n"))

	app := conga.New[shapeLevelCLI]().
		RegisterType(parseLevel).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid level value for flag --level`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config key "level" in config file %q, line 1, column 8`, cfgPath)}, errlines.Origins(err))
	assert.Equal(t, "got a list", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))

	plainApp := conga.New[shapeLevelCLI]().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err = plainApp.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid integer value for flag --level`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config key "level" in config file %q, line 1, column 8`, cfgPath)}, errlines.Origins(err))
	assert.Equal(t, "got a list", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, plainApp.ExitCode(err))
}

func TestConfigValueShapes_RegisteredPredeclaredTypeKeepsItsKindWord(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("count: [1, 2]\n"))
	app := conga.New[shapeIntCLI]().
		RegisterType(func(text string) (int, error) { return len(text), nil }).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid integer value for flag --count`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config key "count" in config file %q, line 1, column 8`, cfgPath)}, errlines.Origins(err))
	assert.Equal(t, "got a list", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, app.ExitCode(err))
}

type shapeStdinCLI struct {
	noopRunner

	Inputs conga.OptionalFlag[[]conga.File]          `stdin:"true"`
	Named  conga.OptionalFlag[map[string]conga.File] `stdin:"true"`
}

func TestConfigValueShapes_DashItemIsNotSplitOrTrimmed(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("inputs: [\" - \"]\n"))
	cli := new(shapeStdinCLI)
	app := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assertx.Len(t, cli.Inputs.Get(), 1)
	assert.Equal(t, " - ", cli.Inputs.Get()[0].String())
	assert.False(t, cli.Inputs.Get()[0].IsStdio())
}

type shapeEnumCLI struct {
	noopRunner

	Picks conga.OptionalFlag[[]int8] `enum:"1,2,3"`
}

func TestConfigValueShapes_IntegerEnumSliceFromList(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("picks: [1, 3]\n"))
	cli := new(shapeEnumCLI)
	app := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []int8{1, 3}, cli.Picks.Get())

	badPath := writeConfigFixture(t, "bad.yaml", []byte("picks: [1, 4]\n"))
	badApp := conga.New[shapeEnumCLI]().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(badPath)).
		Args([]string{})

	err = badApp.Run()

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid value "4" for flag --picks`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config key "picks" in config file %q, line 1, column 8`, badPath)}, errlines.Origins(err))
	assert.Equal(t, "accepted values: 1, 2, 3", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.Equal(t, 1, badApp.ExitCode(err))
}

func TestConfigValueShapes_CamelCaseKeyPaths(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		content string
		message string
		key     string
		line    string
		note    string
	}{
		{"subcommand flag", "dryRun: {maxRetries: [1]}\n", `invalid integer value for flag --max-retries`, `dryRun.maxRetries`, ", line 1, column 22", "got a list"},
		{"namespace", "dryRun: {db: {pool: [a]}}\n", `namespace "dry-run.db.pool" takes a section, but got a list`, `dryRun.db.pool`, ", line 1, column 21", ""},
		{"subcommand", "dryRun: [1]\n", `subcommand "dry-run" takes a section, but got a list`, `dryRun`, ", line 1, column 9", ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, "shop.yaml", []byte(testCase.content))
			app := conga.New[snakeValueShapeCLI]().
				Name("shop").
				RegisterDecoder(".yaml", yaml.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath), conga.ConfigKeyCase(conga.CamelCase)).
				Args([]string{"dry-run"})

			err := app.Run()

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, []string{fmt.Sprintf(`config key %q in config file %q%s`, testCase.key, cfgPath, testCase.line)}, errlines.Origins(err))
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Equal(t, 1, app.ExitCode(err))
		})
	}
}

type shapeKindsCLI struct {
	noopRunner

	Unsigned conga.OptionalFlag[uint]
	Ratio    conga.OptionalFlag[float64]
	Enabled  conga.OptionalFlag[bool]
	Zone     conga.OptionalFlag[*time.Location]
	Moment   conga.OptionalFlag[*time.Time]
	Link     conga.OptionalFlag[*url.URL]
	Month    conga.OptionalFlag[time.Month]
	Card     conga.OptionalFlag[*net.Interface]
	Account  conga.OptionalFlag[*user.User]
}

func TestConfigValueShapes_TargetKinds(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		content string
		message string
		note    string
		key     string
		line    string
	}{
		{"unsigned", "unsigned: [1]\n", `invalid unsigned integer value for flag --unsigned`, "got a list", "unsigned", ", line 1, column 11"},
		{"float", "ratio: [1.5]\n", `invalid float value for flag --ratio`, "got a list", "ratio", ", line 1, column 8"},
		{"boolean", "enabled: [true]\n", `invalid boolean value for flag --enabled`, "got a list", "enabled", ", line 1, column 10"},
		{"location", "zone: [UTC]\n", `invalid location value for flag --zone`, "got a list", "zone", ", line 1, column 7"},
		{"time pointer map", "moment: {a: b}\n", `invalid time value for flag --moment`, "got a map", "moment", ", line 1, column 9"},
		{"url", "link: [\"http://a\"]\n", `invalid URL value for flag --link`, "got a list", "link", ", line 1, column 7"},
		{"named int without parser", "month: [1]\n", `invalid integer value for flag --month`, "got a list", "month", ", line 1, column 8"},
		{"net interface", "card: [eth0]\n", `invalid interface value for flag --card`, "got a list", "card", ", line 1, column 7"},
		{"user", "account: [root]\n", `invalid user value for flag --account`, "got a list", "account", ", line 1, column 10"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, "shop.yaml", []byte(testCase.content))
			app := conga.New[shapeKindsCLI]().
				Name("shop").
				Use(timezone.RegisterLocation).
				Use(network.RegisterInterface).
				Use(system.RegisterUser).
				Use(uri.RegisterURL).
				RegisterDecoder(".yaml", yaml.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{})

			err := app.Run()

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, []string{fmt.Sprintf(`config key %q in config file %q%s`, testCase.key, cfgPath, testCase.line)}, errlines.Origins(err))
		})
	}
}

func TestConfigValueShapes_StdinItemFromListBindsStdin(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("inputs: ['-', a]\n"))
	cli := new(shapeStdinCLI)
	app := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Stdin(strings.NewReader("")).
		Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assertx.Len(t, cli.Inputs.Get(), 2)
	assert.True(t, cli.Inputs.Get()[0].IsStdio())
	assert.False(t, cli.Inputs.Get()[1].IsStdio())
	assert.Equal(t, "a", cli.Inputs.Get()[1].String())
}

func TestConfigValueShapes_StdinTwiceFails(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		file    string
		content string
		note    string
	}{
		{"list in yaml", "shop.yaml", "inputs: ['-', '-']\n", `--inputs uses "-" twice`},
		{"list in json", "shop.json", `{"inputs": ["-", "-"]}`, `--inputs uses "-" twice`},
		{"list in toml", "shop.toml", "inputs = [\"-\", \"-\"]\n", `--inputs uses "-" twice`},
		{"list in hcl", "shop.hcl", "inputs = [\"-\", \"-\"]\n", `--inputs uses "-" twice`},
		{"map in yaml", "shop.yaml", "named: {a: '-', b: '-'}\n", `--named uses "-" twice`},
		{"map in json", "shop.json", `{"named": {"a": "-", "b": "-"}}`, `--named uses "-" twice`},
		{"map in toml", "shop.toml", "[named]\na = \"-\"\nb = \"-\"\n", `--named uses "-" twice`},
		{"map in hcl", "shop.hcl", "named = {a = \"-\", b = \"-\"}\n", `--named uses "-" twice`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, testCase.file, []byte(testCase.content))
			stdin := strings.NewReader("payload")
			app := conga.New[shapeStdinCLI]().
				RegisterDecoder(".yaml", yaml.Decode).
				RegisterDecoder(".json", json.Decode).
				RegisterDecoder(".toml", toml.Decode).
				RegisterDecoder(".hcl", hcl.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Stdin(stdin).
				Args([]string{})

			err := app.Run()

			assert.Error(t, err)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `stdin can only be read once`, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Equal(t, []string(nil), errlines.Origins(err))
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, "", app.UsageBlock(err))
			assert.Equal(t, len("payload"), stdin.Len())
		})
	}
}

// mapStringFixtures spells one map-flag value in every decoder's syntax:
// {"labels": V} (value at column 12), labels: V (column 9), labels = V in HCL
// (column 10) and TOML (no position).
func mapStringFixtures(quoted string) []struct{ file, content, position string } {
	return []struct{ file, content, position string }{
		{"shop.json", `{"labels": ` + quoted + `}`, ", line 1, column 12"},
		{"shop.yaml", "labels: " + quoted + "\n", ", line 1, column 9"},
		{"shop.hcl", "labels = " + quoted + "\n", ", line 1, column 10"},
		{"shop.toml", "labels = " + quoted + "\n", ""},
	}
}

func TestConfigMapString_Errors(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		quoted  string
		message string
		note    string
	}{
		{"empty string", `""`, "empty value for flag --labels", ""},
		{"blank string", `"  "`, "empty value for flag --labels", ""},
		{"trailing separator", `"a=1,"`, `empty item in "a=1," for flag --labels`, ""},
		{"middle separator", `"a=1,,b=2"`, `empty item in "a=1,,b=2" for flag --labels`, ""},
		{"token without equals sign", `"x"`, `invalid key-value pair "x" for flag --labels`, "expected KEY=VALUE"},
		{"token without key", `"=x"`, `empty key in key-value pair "=x" for flag --labels`, ""},
	}

	for _, testCase := range testCases {
		for _, fixture := range mapStringFixtures(testCase.quoted) {
			t.Run(testCase.name+" "+fixture.file, func(t *testing.T) {
				t.Parallel()

				_, cfgPath, err := runShape(t, fixture.file, fixture.content, "status")

				assert.Error(t, err)
				assertx.NotErrorAs[*conga.UsageError](t, err)
				assert.Equal(t, testCase.message, err.Error())
				assert.Equal(t, []string{fmt.Sprintf(`config key "labels" in config file %q%s`, cfgPath, fixture.position)}, errlines.Origins(err))
				assert.Equal(t, testCase.note, errlines.Note(err))
				assert.Equal(t, "", errlines.Hint(err))
				assert.Equal(t, 1, conga.New[struct{}]().ExitCode(err))
			})
		}
	}
}

func TestConfigMapString_ListItems(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		file    string
		content string
		message string
		note    string
		column  string
	}{
		{"json empty item", "shop.json", `{"labels": ["a=1", ""]}`, "invalid key-value pair for flag --labels", "item 2 is empty", ", line 1, column 20"},
		{"yaml empty item", "shop.yaml", `labels: ["a=1", ""]`, "invalid key-value pair for flag --labels", "item 2 is empty", ", line 1, column 17"},
		{"hcl empty item", "shop.hcl", `labels = ["a=1", ""]`, "invalid key-value pair for flag --labels", "item 2 is empty", ", line 1, column 18"},
		{"toml empty item", "shop.toml", `labels = ["a=1", ""]`, "invalid key-value pair for flag --labels", "item 2 is empty", ""},
		{"json blank item", "shop.json", `{"labels": ["a=1", "  "]}`, "invalid key-value pair for flag --labels", "item 2 is empty", ", line 1, column 20"},
		{"json bad item", "shop.json", `{"labels": ["a=1", "x"]}`, `invalid key-value pair "x" for flag --labels`, "expected KEY=VALUE", ", line 1, column 20"},
		{"yaml bad item", "shop.yaml", `labels: ["a=1", "x"]`, `invalid key-value pair "x" for flag --labels`, "expected KEY=VALUE", ", line 1, column 17"},
		{"hcl bad item", "shop.hcl", `labels = ["a=1", "x"]`, `invalid key-value pair "x" for flag --labels`, "expected KEY=VALUE", ", line 1, column 18"},
		{"toml bad item", "shop.toml", `labels = ["a=1", "x"]`, `invalid key-value pair "x" for flag --labels`, "expected KEY=VALUE", ""},
		{"json item is not re-split", "shop.json", `{"labels": ["a=1,,b=2"]}`, "", "", ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cli, cfgPath, err := runShape(t, testCase.file, testCase.content, "status")

			if testCase.message == "" {
				assert.NoError(t, err)
				assert.Equal(t, map[string]string{"a": "1,,b=2"}, cli.Labels.Get())

				return
			}

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, []string{fmt.Sprintf(`config key "labels" in config file %q%s`, cfgPath, testCase.column)}, errlines.Origins(err))
		})
	}
}

func TestConfigMapString_NestedKeys(t *testing.T) {
	t.Parallel()

	// An empty map key is named in the key frame with its own note.
	_, cfgPath, err := runShape(t, "shop.json", "{\n  \"labels\": {\n    \"\": \"x\"\n  }\n}\n", "status")

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `invalid string key for flag --labels`, err.Error())
	assert.Equal(t, "key is empty", errlines.Note(err))
	assert.Equal(t, []string{fmt.Sprintf(`config key "labels" in config file %q, line 3, column 5`, cfgPath)}, errlines.Origins(err))

	_, cfgPath, err = runShape(t, "shop.json", `{"labels": {"   ": "x"}}`, "status")

	assert.Equal(t, `invalid string key for flag --labels`, err.Error())
	assert.Equal(t, "key is empty", errlines.Note(err))
	assert.Equal(t, []string{fmt.Sprintf(`config key "labels" in config file %q, line 1, column 13`, cfgPath)}, errlines.Origins(err))

	_, cfgPath, err = runShape(t, "shop.json", `{"limits": {"   ": "1"}}`, "status")

	assert.Equal(t, `invalid string key for flag --limits`, err.Error())
	assert.Equal(t, "key is empty", errlines.Note(err))
	assert.Equal(t, []string{fmt.Sprintf(`config key "limits" in config file %q, line 1, column 13`, cfgPath)}, errlines.Origins(err))
}

func TestConfigMapString_Null(t *testing.T) {
	t.Parallel()

	// A null map fails with "empty value for flag --labels".
	for file, content := range map[string]string{"shop.json": `{"labels": null}`, "shop.yaml": "labels:\n"} {
		_, cfgPath, err := runShape(t, file, content, "status")

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "empty value for flag --labels", err.Error())
		assert.Equal(t, "got null", errlines.Note(err))

		if file == "shop.json" {
			assert.Equal(t, []string{fmt.Sprintf(`config key "labels" in config file %q, line 1, column 12`, cfgPath)}, errlines.Origins(err))
		}
	}
}

func TestConfigMapString_CascadeReportsTheBadFile(t *testing.T) {
	t.Parallel()

	good := writeConfigFixture(t, "good.json", []byte(`{"labels": "a=1"}`))
	bad := writeConfigFixture(t, "bad.json", []byte(`{"labels": "b=2,"}`))

	app := conga.New[cascadeShapeCLI]().
		Name("shop").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigPaths(good, bad), conga.ConfigCascading()).
		Args(nil)

	err := app.Run()

	assert.Equal(t, `empty item in "b=2," for flag --labels`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config key "labels" in config file %q, line 1, column 12`, bad)}, errlines.Origins(err))
}

type cascadeShapeCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile `multi:"true"`
	Labels     conga.OptionalFlag[map[string]string]
}

type mapSepCLI struct {
	noopRunner

	Dash  conga.OptionalFlag[map[string]string] `sep:"-"`
	None  conga.OptionalFlag[map[string]string] `sep:"none"`
	Semi  conga.OptionalFlag[map[string]string] `sep:";"`
	Blank conga.OptionalFlag[map[string]string] `sep:""`
}

func TestConfigMapString_Sep(t *testing.T) {
	t.Parallel()

	path := writeConfigFixture(t, "shop.json", []byte(`{
		"dash": "a=my-value",
		"none": "k=nonesuch",
		"semi": "a=1;b=2",
		"blank": "a=1,b=2"
	}`))
	cli := new(mapSepCLI)
	app := conga.New(cli).
		Name("shop").
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(path)).
		Args(nil)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"a": "my-value"}, cli.Dash.Get())
	assert.Equal(t, map[string]string{"k": "nonesuch"}, cli.None.Get())
	assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.Semi.Get())
	assert.Equal(t, map[string]string{"a": "1,b=2"}, cli.Blank.Get())
}

type mapOrderCLI struct {
	noopRunner

	Limits conga.OptionalFlag[map[string]int]
	Labels conga.OptionalFlag[map[string]string]
}

func TestConfigMapString_DeclarationOrder(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		file    string
		content string
		message string
		key     string
		origin  string
	}{
		{"shop.json", `{"limits": "", "labels": "a=1,"}`, "empty value for flag --limits", "limits", ", line 1, column 12"},
		{"shop.yaml", "limits: \"\"\nlabels: \"a=1,\"\n", "empty value for flag --limits", "limits", ", line 1, column 9"},
		{"shop.hcl", "limits = \"\"\nlabels = \"a=1,\"\n", "empty value for flag --limits", "limits", ", line 1, column 10"},
		// TOML keeps sorted order, so labels is validated first, and records no position.
		{"shop.toml", "limits = \"\"\nlabels = \"a=1,\"\n", `empty item in "a=1," for flag --labels`, "labels", ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.file, func(t *testing.T) {
			t.Parallel()

			path := writeConfigFixture(t, testCase.file, []byte(testCase.content))
			app := conga.New[mapOrderCLI]().
				Name("shop").
				RegisterDecoder(".json", json.Decode).
				RegisterDecoder(".yaml", yaml.Decode).
				RegisterDecoder(".hcl", hcl.Decode).
				RegisterDecoder(".toml", toml.Decode).
				ConfigOptions(conga.ConfigExplicit(path)).
				Args(nil)

			err := app.Run()

			assertCollectionExit1(t, err, testCase.message, fmt.Sprintf("config key %q in config file %q", testCase.key, path)+testCase.origin)
		})
	}

	nestedRows := []struct {
		file    string
		content string
		origin  string
	}{
		{"shop.json", "{\"labels\": {\n \" \": \"1\",\n \"\": \"2\"}}", "line 2, column 2"},
		{"shop.yaml", "labels:\n  \" \": \"1\"\n  \"\": \"2\"\n", "line 2, column 3"},
		{"shop.hcl", "labels = {\n  \" \" = \"1\"\n  \"\" = \"2\"\n}\n", "line 2, column 3"},
	}

	for _, row := range nestedRows {
		t.Run("nested map reports the first written bad key "+row.file, func(t *testing.T) {
			t.Parallel()

			_, cfgPath, err := runShape(t, row.file, row.content, "status")

			// An empty structured key reports "key is empty".
			assert.Equal(t, `invalid string key for flag --labels`, err.Error())
			assert.Equal(t, "key is empty", errlines.Note(err))
			assert.Equal(t, fmt.Sprintf(`config key "labels" in config file %q, `, cfgPath)+row.origin, errlines.Origins(err)[0])
		})
	}
}

type mapSubcommandCLI struct {
	noopRunner

	Deploy conga.Command[mapDeployCmd]
	Status conga.Command[valueShapeStatusCmd]
}

type mapDeployCmd struct {
	Labels conga.OptionalFlag[map[string]string] `name:"dlabels"`
}

func (*mapDeployCmd) Run(_ context.Context, _ *conga.Session) error { return nil }

func TestConfigMapString_InactiveSubcommandSectionFailsAtLoad(t *testing.T) {
	t.Parallel()

	path := writeConfigFixture(t, "shop.json", []byte(`{"deploy": {"dlabels": "x"}}`))

	for _, args := range [][]string{{"status"}, {"deploy"}} {
		app := conga.New[mapSubcommandCLI]().
			Name("shop").
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args(args)

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid key-value pair "x" for flag --dlabels`, err.Error())
		assert.Equal(t, []string{fmt.Sprintf(`config key "deploy.dlabels" in config file %q, line 1, column 24`, path)}, errlines.Origins(err))
		assert.Equal(t, "expected KEY=VALUE", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, 1, app.ExitCode(err))
	}
}

type configDocumentMapCLI struct {
	noopRunner

	document *conga.ConfigDocument

	Headers conga.OptionalFlag[map[string]string]
}

func (c *configDocumentMapCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func TestConfigMapString_DocumentEntries(t *testing.T) {
	t.Parallel()

	t.Run("string", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("doc").String("headers", "x")

		cli := new(configDocumentMapCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		err := app.Run()

		assert.EqualError(t, err, `invalid key-value pair "x" for flag --headers`)
		assert.Equal(t, "expected KEY=VALUE", errlines.Note(err))
		assert.Equal(t, []string{`config key "headers" set by doc`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("list item", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("doc").List("headers", []string{"a=1", "x"})

		cli := new(configDocumentMapCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		err := app.Run()

		assert.EqualError(t, err, `invalid key-value pair "x" for flag --headers`)
		assert.Equal(t, "expected KEY=VALUE", errlines.Note(err))
		assert.Equal(t, []string{`config key "headers" set by doc`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
	})
}

// parsingArray is a self-parsing array type: a [16]byte with UnmarshalText, as
// uuid.UUID is.
type parsingArray [16]byte

func (a *parsingArray) UnmarshalText(text []byte) error {
	for i := range a {
		a[i] = 0
	}

	if len(text) == 0 {
		return nil
	}

	a[0] = text[0]

	return nil
}

// textKindCLI holds one flag per text value type checked at load time: string
// kind (plain, named, and readers), struct kind (path and time types,
// pointers), a self-parsing array, and the slice, pointer and map shapes of
// the readers.
type textKindCLI struct {
	noopRunner

	Name       conga.OptionalFlag[string]
	HostName   conga.OptionalFlag[network.Host]
	Signal     conga.OptionalFlag[system.Signal]
	File       conga.OptionalFlag[conga.File]
	Dir        conga.OptionalFlag[conga.Dir]
	Content    conga.OptionalFlag[conga.FileContent]
	PtrContent conga.OptionalFlag[*conga.FileContent]
	SliceFiles conga.OptionalFlag[[]conga.FileContent]
	PtrFiles   conga.OptionalFlag[[]*conga.FileContent]
	MapFiles   conga.OptionalFlag[map[string]conga.FileContent]
	When       conga.OptionalFlag[time.Time]
	Moment     conga.OptionalFlag[*time.Time]
	Whens      conga.OptionalFlag[[]time.Time]
	WhenM      conga.OptionalFlag[map[string]time.Time] `name:"whenm"`
	Link       conga.OptionalFlag[*url.URL]
	Address    conga.OptionalFlag[netip.Addr]
	IP         conga.OptionalFlag[net.IP]
	Array      conga.OptionalFlag[parsingArray]
	Tags       conga.OptionalFlag[[]string]
	Hosts      conga.OptionalFlag[[]network.Host]
	Labels     conga.OptionalFlag[map[string]string]
	Limits     conga.OptionalFlag[map[string]int]
	Mime       conga.OptionalFlag[network.MIMEType]
	Method     conga.OptionalFlag[network.HTTPMethod]
	MapMethods conga.OptionalFlag[map[string]network.HTTPMethod] `name:"map-methods"`
	Big        conga.OptionalFlag[*big.Int]
	Ratio      conga.OptionalFlag[*big.Float]
}

// runTextKind writes content as a config file named name and runs the app. It
// registers every decoder, like runShape, without command-line arguments. It
// returns the app and the bound CLI so tests can assert the exit code and the
// bound values, not only the error.
func runTextKind(t *testing.T, name, content string) (*conga.App[textKindCLI], *textKindCLI, string, error) {
	t.Helper()

	cfgPath := writeConfigFixture(t, name, []byte(content))
	cli := new(textKindCLI)
	app := conga.New(cli).
		Name("shop").
		Use(uri.RegisterURL).
		RegisterDecoder(".json", json.Decode).
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".hcl", hcl.Decode).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	return app, cli, cfgPath, err
}

// TestConfigValueShapes_NumberForTextFieldFails covers the typed-scalar error messages:
// a number, boolean or date for a plain string field, and a decoder-interpreted
// TOML or HCL number or date for a field whose type has its own parser, fail
// at load time with the CLI's frame, the kind on the note, and a hint to quote
// the value. A type with its own parser adds what the setting takes.
func TestConfigValueShapes_NumberForTextFieldFails(t *testing.T) {
	t.Parallel()

	quoteValue := "quote the value"
	quoteTime := `quote an RFC 3339 time, e.g. "2006-01-02T15:04:05Z"`

	testCases := []struct {
		name    string
		file    string
		content string
		message string
		note    string
		hint    string
		key     string
		line    string
	}{
		{"toml float for string", "shop.toml", "name = 1.10\n", `invalid string value for flag --name`, "got a float", quoteValue, "name", ""},
		{"hcl float for string", "shop.hcl", "name = 1.10\n", `invalid string value for flag --name`, "got a float", quoteValue, "name", ", line 1, column 8"},
		{"hcl computed integer for string", "shop.hcl", "name = 1 + 1\n", `invalid string value for flag --name`, "got an integer", quoteValue, "name", ", line 1, column 8"},
		{"hcl integer for string", "shop.hcl", "name = 5\n", `invalid string value for flag --name`, "got an integer", quoteValue, "name", ", line 1, column 8"},
		{"hcl uint64 above int64 for string", "shop.hcl", "name = 9223372036854775808\n", `invalid string value for flag --name`, "got an integer", quoteValue, "name", ", line 1, column 8"},
		{"hcl boolean for string", "shop.hcl", "name = true\n", `invalid string value for flag --name`, "got a boolean", quoteValue, "name", ", line 1, column 8"},
		{"json number for string", "shop.json", `{"name": 1.10}`, `invalid string value for flag --name`, "got a number", quoteValue, "name", ", line 1, column 10"},
		{"json boolean for string", "shop.json", `{"name": true}`, `invalid string value for flag --name`, "got a boolean", quoteValue, "name", ", line 1, column 10"},
		{"json number for map entry", "shop.json", `{"labels": {"a": 1}}`, `invalid string value for flag --labels`, `entry "a" is a number`, quoteValue, "labels", ", line 1, column 18"},
		{"toml float for slice scalar", "shop.toml", "tags = 1.10\n", `invalid string value for flag --tags`, "got a float", quoteValue, "tags", ""},
		{"toml integer for slice item", "shop.toml", "tags = [\"a\", 5]\n", `invalid string value for flag --tags`, "item 2 is an integer", quoteValue, "tags", ""},
		{"toml integer for host slice item", "shop.toml", "hosts = [\"a\", 5]\n", `invalid host value for flag --hosts`, "item 2 is an integer, but this setting takes strings", quoteValue, "hosts", ""},
		{"toml float for map scalar", "shop.toml", "labels = 1.10\n", `invalid key-value pair for flag --labels`, "got a float", "", "labels", ""},
		{"toml float for map list item", "shop.toml", "labels = [1.10]\n", `invalid key-value pair for flag --labels`, "item 1 is a float", "", "labels", ""},
		{"toml boolean for map entry", "shop.toml", "labels = {a = true}\n", `invalid string value for flag --labels`, `entry "a" is a boolean`, quoteValue, "labels", ""},
		{"toml integer for named string", "shop.toml", "host-name = 5\n", `invalid host value for flag --host-name`, "got an integer, but this setting takes a string", quoteValue, "host-name", ""},
		{"toml integer for signal", "shop.toml", "signal = 15\n", `invalid signal value for flag --signal`, "got an integer, but this setting takes a string", quoteValue, "signal", ""},
		{"toml date for string", "shop.toml", "name = 2026-01-02\n", `invalid string value for flag --name`, "got a date or time", quoteValue, "name", ""},
		{"toml integer for net IP", "shop.toml", "ip = 5\n", `invalid IP value for flag --ip`, "got an integer, but this setting takes a string", quoteValue, "ip", ""},
		{"toml integer for netip addr", "shop.toml", "address = 5\n", `invalid addr value for flag --address`, "got an integer, but this setting takes a string", quoteValue, "address", ""},
		{"toml integer for url pointer", "shop.toml", "link = 5\n", `invalid URL value for flag --link`, "got an integer, but this setting takes a string", quoteValue, "link", ""},
		{"toml integer for file", "shop.toml", "file = 5\n", `invalid file value for flag --file`, "got an integer, but this setting takes a string", quoteValue, "file", ""},
		{"toml integer for dir", "shop.toml", "dir = 5\n", `invalid dir value for flag --dir`, "got an integer, but this setting takes a string", quoteValue, "dir", ""},
		{"toml integer for file content", "shop.toml", "content = 5\n", `invalid file content value for flag --content`, "got an integer, but this setting takes a string", quoteValue, "content", ""},
		{"toml integer for file content pointer", "shop.toml", "ptr-content = 5\n", `invalid file content value for flag --ptr-content`, "got an integer, but this setting takes a string", quoteValue, "ptr-content", ""},
		{"toml integer for file content slice", "shop.toml", "slice-files = 5\n", `invalid file content value for flag --slice-files`, "got an integer, but this setting takes a string", quoteValue, "slice-files", ""},
		{"toml integer for file content pointers", "shop.toml", "ptr-files = 5\n", `invalid file content value for flag --ptr-files`, "got an integer, but this setting takes a string", quoteValue, "ptr-files", ""},
		{"toml integer for file content map entry", "shop.toml", "map-files = {a = 5}\n", `invalid file content value for flag --map-files`, `entry "a" is an integer, but this setting takes a string`, quoteValue, "map-files", ""},
		{"toml integer for self-parsing array", "shop.toml", "array = 5\n", `invalid parsing array value for flag --array`, "got an integer, but this setting takes a string", quoteValue, "array", ""},
		{"toml offset datetime for time", "shop.toml", "when = 2026-01-02T03:04:05Z\n", `invalid time value for flag --when`, "got a date or time, but this setting takes a string", quoteTime, "when", ""},
		{"toml space datetime for time pointer", "shop.toml", "moment = 2026-01-02 03:04:05z\n", `invalid time value for flag --moment`, "got a date or time, but this setting takes a string", quoteTime, "moment", ""},
		{"toml local date for time", "shop.toml", "when = 2026-01-02\n", `invalid time value for flag --when`, "got a date or time, but this setting takes a string", quoteTime, "when", ""},
		{"toml local datetime for time", "shop.toml", "when = 2026-01-02T03:04:05\n", `invalid time value for flag --when`, "got a date or time, but this setting takes a string", quoteTime, "when", ""},
		{"toml local time for time", "shop.toml", "when = 03:04:05\n", `invalid time value for flag --when`, "got a date or time, but this setting takes a string", quoteTime, "when", ""},
		{"toml integer for time", "shop.toml", "when = 5\n", `invalid time value for flag --when`, "got an integer, but this setting takes a string", quoteTime, "when", ""},
		{"toml datetime for time slice item", "shop.toml", "whens = [2026-01-02T03:04:05Z]\n", `invalid time value for flag --whens`, "item 1 is a date or time, but this setting takes strings", quoteTime, "whens", ""},
		{"toml datetime for time map entry", "shop.toml", "whenm = {a = 2026-01-02T03:04:05Z}\n", `invalid time value for flag --whenm`, `entry "a" is a date or time, but this setting takes a string`, quoteTime, "whenm", ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			app, _, cfgPath, err := runTextKind(t, testCase.file, testCase.content)

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, testCase.hint, errlines.Hint(err))

			want := fmt.Sprintf(`config key %q in config file %q%s`, testCase.key, cfgPath, testCase.line)
			assert.Equal(t, []string{want}, errlines.Origins(err))
		})
	}
}

func TestConfigValueShapes_YAMLNumbersBindAsText(t *testing.T) {
	t.Parallel()

	// YAML scalars arrive as text as written, so the number keeps its spelling
	// and the date reaches the time parser.
	_, cli, _, err := runTextKind(t, "shop.yaml", "name: 1.10\nsignal: 15\nwhen: 2026-01-02T03:04:05Z\n")

	assert.NoError(t, err)
	assert.Equal(t, "1.10", cli.Name.Get())
	assert.Equal(t, conga.SourceConfig, cli.Name.Source())
	assert.Equal(t, system.Signal("15"), cli.Signal.Get())
	assert.Equal(t, time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC), cli.When.Get())
}

// registeredText is a registered non-numeric type (struct kind).
type registeredText struct {
	value string
}

func parseRegisteredText(text string) (registeredText, error) {
	return registeredText{value: text}, nil
}

// registeredCode is a registered string-kind type without UnmarshalText.
type registeredCode string

func parseRegisteredCode(text string) (registeredCode, error) {
	return registeredCode(text), nil
}

func runRegistered(t *testing.T, name, content string) (*registeredTextCLI, *conga.App[registeredTextCLI], string, error) {
	t.Helper()

	cfgPath := writeConfigFixture(t, name, []byte(content))
	cli := new(registeredTextCLI)
	app := conga.New(cli).
		Name("shop").
		RegisterType(parseRegisteredText).
		RegisterType(parseRegisteredCode).
		RegisterDecoder(".json", json.Decode).
		RegisterDecoder(".hcl", hcl.Decode).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{})

	err := app.Run()

	return cli, app, cfgPath, err
}

func TestConfigValueShapes_NumberForRegisteredStructTypeFails(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		file    string
		content string
		message string
		note    string
		key     string
		line    string
	}{
		{"toml custom", "shop.toml", "custom = 5\n", `invalid registered text value for flag --custom`, "got an integer, but this setting takes a string", "custom", ""},
		{"hcl custom", "shop.hcl", "custom = 5\n", `invalid registered text value for flag --custom`, "got an integer, but this setting takes a string", "custom", ", line 1, column 10"},
		{"toml pointer custom", "shop.toml", "ptr-custom = 5\n", `invalid registered text value for flag --ptr-custom`, "got an integer, but this setting takes a string", "ptr-custom", ""},
		{"toml pointer custom list item", "shop.toml", "ptr-customs = [5]\n", `invalid registered text value for flag --ptr-customs`, "item 1 is an integer, but this setting takes strings", "ptr-customs", ""},
		{"toml pointer registered string kind", "shop.toml", "ptr-code = 5\n", `invalid registered code value for flag --ptr-code`, "got an integer, but this setting takes a string", "ptr-code", ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, app, cfgPath, err := runRegistered(t, testCase.file, testCase.content)

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, "quote the value", errlines.Hint(err))
			assert.Equal(t, []string{fmt.Sprintf(`config key %q in config file %q%s`, testCase.key, cfgPath, testCase.line)}, errlines.Origins(err))
			assert.Equal(t, 1, app.ExitCode(err))
		})
	}
}

func TestConfigValueShapes_NumberBindsForRegisteredTypes(t *testing.T) {
	t.Parallel()

	t.Run("json number reaches the registered parser as written", func(t *testing.T) {
		t.Parallel()

		cli, _, _, err := runRegistered(t, "shop.json", `{"custom": 1.10, "ptr-custom": 5, "ptr-customs": [5], "ptr-code": 7}`)

		assert.NoError(t, err)
		assert.Equal(t, registeredText{value: "1.10"}, cli.Custom.Get())
		assert.Equal(t, registeredText{value: "5"}, *cli.PtrCustom.Get())
		assert.Equal(t, []*registeredText{{value: "5"}}, cli.PtrCustoms.Get())
		assert.Equal(t, registeredCode("7"), *cli.PtrCode.Get())
		assert.Equal(t, conga.SourceConfig, cli.Custom.Source())
	})

	t.Run("json integer reaches the parser", func(t *testing.T) {
		t.Parallel()

		cli, _, _, err := runRegistered(t, "shop.json", `{"custom": 5}`)

		assert.NoError(t, err)
		assert.Equal(t, registeredText{value: "5"}, cli.Custom.Get())
	})

	t.Run("toml boolean reaches the parser", func(t *testing.T) {
		t.Parallel()

		cli, _, _, err := runRegistered(t, "shop.toml", "custom = true\n")

		assert.NoError(t, err)
		assert.Equal(t, registeredText{value: "true"}, cli.Custom.Get())
	})
}

type registeredTextCLI struct {
	noopRunner

	Custom     conga.OptionalFlag[registeredText]    `name:"custom"`
	PtrCustom  conga.OptionalFlag[*registeredText]   `name:"ptr-custom"`
	PtrCustoms conga.OptionalFlag[[]*registeredText] `name:"ptr-customs"`
	PtrCode    conga.OptionalFlag[*registeredCode]   `name:"ptr-code"`
}

// trustedTagCLI holds fields whose own parser, tag or Validate decides a
// trusted scalar, apart from textKindCLI so the required field does not fail
// its other rows.
type trustedTagCLI struct {
	noopRunner

	Signal conga.RequiredFlag[system.Signal]
	Loose  conga.OptionalFlag[looseText] `enum:"a,b"`
	Even   conga.OptionalFlag[evenText]
}

// looseText is a self-parsing string kind that accepts any text, so its enum
// tag decides.
type looseText string

func (l *looseText) UnmarshalText(text []byte) error {
	*l = looseText(text)

	return nil
}

// evenText is a self-parsing string kind whose Validate accepts only text of
// even length.
type evenText string

func (e *evenText) UnmarshalText(text []byte) error {
	*e = evenText(text)

	return nil
}

func (e *evenText) Validate(_ context.Context) error {
	if len(*e)%2 != 0 {
		return errors.New("length must be even")
	}

	return nil
}

func runTrustedTag(t *testing.T, args []string, name, content string) (*conga.App[trustedTagCLI], *trustedTagCLI, string, error) {
	t.Helper()

	cfgPath := writeConfigFixture(t, name, []byte(content))
	cli := new(trustedTagCLI)
	app := conga.New(cli).
		Name("shop").
		RegisterDecoder(".json", json.Decode).
		RegisterDecoder(".hcl", hcl.Decode).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args(args)

	err := app.Run()

	return app, cli, cfgPath, err
}

func TestConfigValueShapes_TrustedScalarReachesTheTypesParser(t *testing.T) {
	t.Parallel()

	t.Run("binds", func(t *testing.T) {
		t.Parallel()

		_, cli, _, err := runTextKind(t, "shop.json", `{"signal": 15, "big": 5, "ratio": 1.10, "file": 5, "dir": 6, "hosts": ["a", 5]}`)

		assert.NoError(t, err)
		assert.Equal(t, system.Signal("15"), cli.Signal.Get())
		assert.Equal(t, conga.SourceConfig, cli.Signal.Source())
		assert.Equal(t, "5", cli.Big.Get().String())
		assert.Equal(t, conga.SourceConfig, cli.Big.Source())
		assert.Equal(t, "1.1", cli.Ratio.Get().Text('g', -1))
		assert.Equal(t, conga.SourceConfig, cli.Ratio.Source())
		assert.Equal(t, "5", cli.File.Get().String())
		assert.Equal(t, conga.SourceConfig, cli.File.Source())
		assert.Equal(t, "6", cli.Dir.Get().String())
		assert.Equal(t, conga.SourceConfig, cli.Dir.Source())
		assert.Equal(t, []network.Host{"a", "5"}, cli.Hosts.Get())
		assert.Equal(t, conga.SourceConfig, cli.Hosts.Source())
	})

	testCases := []struct {
		name    string
		file    string
		content string
		message string
		note    string
		key     string
		line    string
	}{
		{"json mime", "shop.json", `{"mime": 5}`, `invalid MIME type "5" for flag --mime`, "", "mime", ", line 1, column 10"},
		{"json method", "shop.json", `{"method": true}`, `unrecognized HTTP method "true" for flag --method`, "", "method", ", line 1, column 12"},
		{"toml method", "shop.toml", "method = true\n", `unrecognized HTTP method "true" for flag --method`, "", "method", ""},
		{"hcl method", "shop.hcl", "method = true\n", `unrecognized HTTP method "true" for flag --method`, "", "method", ", line 1, column 10"},
		{"json url", "shop.json", `{"link": 5}`, `invalid URL "5" for flag --link`, "missing scheme, e.g. https://", "link", ", line 1, column 10"},
		{"json time", "shop.json", `{"moment": 5}`, `invalid time "5" for flag --moment`, "expected RFC 3339, e.g. 2006-01-02T15:04:05Z", "moment", ", line 1, column 12"},
		{"json file content", "shop.json", `{"content": 5}`, `file "5" does not exist for flag --content`, "", "content", ", line 1, column 13"},
		{"json net IP", "shop.json", `{"ip": 5}`, `invalid IP address: 5 for flag --ip`, "", "ip", ", line 1, column 8"},
		{"json netip addr", "shop.json", `{"address": 5}`, `ParseAddr("5"): unable to parse IP for flag --address`, "", "address", ", line 1, column 13"},
		{"json map entry", "shop.json", `{"map-methods": {"a": true}}`, `value for key "a": unrecognized HTTP method "true" for flag --map-methods`, "", "map-methods", ", line 1, column 23"},
		{"json map file entry", "shop.json", `{"map-files": {"a": 5}}`, `value for key "a": file "5" does not exist for flag --map-files`, "", "map-files", ", line 1, column 21"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			app, _, cfgPath, err := runTextKind(t, testCase.file, testCase.content)

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))

			want := fmt.Sprintf(`config key %q in config file %q%s`, testCase.key, cfgPath, testCase.line)
			assert.Equal(t, []string{want}, errlines.Origins(err))
		})
	}

	t.Run("a lower tier value the command line overrides never fails", func(t *testing.T) {
		t.Parallel()

		cfgPath := writeConfigFixture(t, "shop.json", []byte(`{"mime": 5}`))
		cli := new(textKindCLI)
		app := conga.New(cli).
			Name("shop").
			Use(uri.RegisterURL).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{"--mime=text/plain"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, network.MIMEType("text/plain"), cli.Mime.Get())
		assert.Equal(t, conga.SourceCLI, cli.Mime.Source())
	})

	t.Run("required flag binds a json number", func(t *testing.T) {
		t.Parallel()

		_, cli, _, err := runTrustedTag(t, nil, "shop.json", `{"signal": 15}`)

		assert.NoError(t, err)
		assert.Equal(t, system.Signal("15"), cli.Signal.Get())
	})

	tagCases := []struct {
		name    string
		file    string
		content string
		args    []string
		message string
		note    string
		key     string
		line    string
	}{
		{"enum json number", "shop.json", `{"signal": 15, "loose": 5}`, nil, `invalid value "5" for flag --loose`, "accepted values: a, b", "loose", ", line 1, column 25"},
		{"enum toml boolean", "shop.toml", "loose = true\n", []string{"--signal=15"}, `invalid value "true" for flag --loose`, "accepted values: a, b", "loose", ""},
		{"validate json number", "shop.json", `{"signal": 15, "even": 123}`, nil, "length must be even for flag --even", "", "even", ", line 1, column 24"},
		{"validate hcl boolean", "shop.hcl", "even = false\n", []string{"--signal=15"}, "length must be even for flag --even", "", "even", ", line 1, column 8"},
	}

	for _, testCase := range tagCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			app, _, cfgPath, err := runTrustedTag(t, testCase.args, testCase.file, testCase.content)

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))

			want := fmt.Sprintf(`config key %q in config file %q%s`, testCase.key, cfgPath, testCase.line)
			assert.Equal(t, []string{want}, errlines.Origins(err))
		})
	}
}

func TestConfigValueShapes_CustomDecoderNumberReachesTheTypesParser(t *testing.T) {
	t.Parallel()

	run := func(t *testing.T, value decoder.Value) (*conga.App[textKindCLI], *textKindCLI, string, error) {
		t.Helper()

		cfgPath := writeConfigFixture(t, "shop.conf", []byte("ignored"))
		cli := new(textKindCLI)
		app := conga.New(cli).
			Name("shop").
			Use(uri.RegisterURL).
			RegisterDecoder(".conf", customDecode(func() *decoder.Object {
				object := decoder.NewObject()
				object.Set("host-name").Value(value)

				return object
			})).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})

		err := app.Run()

		return app, cli, cfgPath, err
	}

	t.Run("number keeps its spelling", func(t *testing.T) {
		t.Parallel()

		_, cli, _, err := run(t, decoder.Number("1.10"))

		assert.NoError(t, err)
		assert.Equal(t, network.Host("1.10"), cli.HostName.Get())
	})

	testCases := []struct {
		name  string
		value decoder.Value
		note  string
	}{
		{"float", decoder.Float(1.10), "got a float, but this setting takes a string"},
		{"int", decoder.Int(5), "got an integer, but this setting takes a string"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name+" is rejected at load time", func(t *testing.T) {
			t.Parallel()

			app, _, cfgPath, err := run(t, testCase.value)

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `invalid host value for flag --host-name`, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, "quote the value", errlines.Hint(err))
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, []string{`config key "host-name" in config file "` + cfgPath + `"`}, errlines.Origins(err))
		})
	}
}

// numericKindCLI holds one flag per numeric value type that accepts a
// number from every format.
type numericKindCLI struct {
	noopRunner

	Ports   conga.OptionalFlag[[]int]            `name:"ports"`
	On      conga.OptionalFlag[bool]             `name:"on"`
	Port    conga.OptionalFlag[network.Port]     `name:"port"`
	PtrPort conga.OptionalFlag[*network.Port]    `name:"ptr-port"`
	Size    conga.OptionalFlag[conga.ByteSize]   `name:"size"`
	Sizes   conga.OptionalFlag[[]conga.ByteSize] `name:"sizes"`
	Ratio   conga.OptionalFlag[float64]          `name:"ratio"`
}

func runNumericKind(t *testing.T, name, content string) (*numericKindCLI, error) {
	t.Helper()

	cfgPath := writeConfigFixture(t, name, []byte(content))
	cli := new(numericKindCLI)
	err := conga.New(cli).
		Name("shop").
		RegisterDecoder(".json", json.Decode).
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".hcl", hcl.Decode).
		RegisterDecoder(".toml", toml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{}).
		Run()

	return cli, err
}

func TestConfigValueShapes_NumbersStillBindOnNumericFields(t *testing.T) {
	t.Parallel()

	t.Run("toml numbers and booleans bind", func(t *testing.T) {
		t.Parallel()

		cli, err := runNumericKind(t, "shop.toml", "ports = 80\non = 1\nport = 8080\nptr-port = 8080\nsize = 1024\nsizes = [1024]\nratio = 1.5\n")

		assert.NoError(t, err)
		assert.Equal(t, []int{80}, cli.Ports.Get())
		assert.True(t, cli.On.Get())
		assert.Equal(t, network.Port(8080), cli.Port.Get())
		assert.Equal(t, network.Port(8080), *cli.PtrPort.Get())
		assert.Equal(t, "1024B", cli.Size.Get().String())
		assert.Equal(t, "1024B", cli.Sizes.Get()[0].String())
		assert.Equal(t, 1.5, cli.Ratio.Get())
	})

	t.Run("json numbers bind on numeric fields", func(t *testing.T) {
		t.Parallel()

		cli, err := runNumericKind(t, "shop.json", `{"ports": [80], "port": 8080, "size": 1024}`)

		assert.NoError(t, err)
		assert.Equal(t, []int{80}, cli.Ports.Get())
		assert.Equal(t, network.Port(8080), cli.Port.Get())
		assert.Equal(t, "1024B", cli.Size.Get().String())
	})

	t.Run("hcl numbers bind on numeric fields", func(t *testing.T) {
		t.Parallel()

		cli, err := runNumericKind(t, "shop.hcl", "ports = [80]\nport = 8080\nsize = 1024\n")

		assert.NoError(t, err)
		assert.Equal(t, []int{80}, cli.Ports.Get())
		assert.Equal(t, network.Port(8080), cli.Port.Get())
		assert.Equal(t, "1024B", cli.Size.Get().String())
	})
}

// nullPortCLI holds one typed flag for the null spellings.
type nullPortCLI struct {
	noopRunner

	Port conga.OptionalFlag[int] `name:"port"`
}

func TestConfigValueShapes_NullSpellingsFailPerDecoder(t *testing.T) {
	t.Parallel()

	// Every spelling of null reaches the engine as KindNull and fails at the
	// position the decoder recorded.
	testCases := []struct {
		name    string
		file    string
		content string
		line    string
	}{
		{"json null", "shop.json", `{"port": null}`, ", line 1, column 10"},
		{"yaml null", "shop.yaml", "port: null\n", ", line 1, column 7"},
		{"yaml Null", "shop.yaml", "port: Null\n", ", line 1, column 7"},
		{"yaml tilde", "shop.yaml", "port: ~\n", ", line 1, column 7"},
		{"yaml bare key", "shop.yaml", "port:\n", ", line 1, column 6"},
		{"hcl null", "shop.hcl", "port = null\n", ", line 1, column 8"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, testCase.file, []byte(testCase.content))
			app := conga.New[nullPortCLI]().
				Name("shop").
				RegisterDecoder(".json", json.Decode).
				RegisterDecoder(".yaml", yaml.Decode).
				RegisterDecoder(".hcl", hcl.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{})

			err := app.Run()

			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, `invalid integer value for flag --port`, err.Error())
			assert.Equal(t, "got null", errlines.Note(err))
			assert.Equal(t, []string{fmt.Sprintf(`config key "port" in config file %q%s`, cfgPath, testCase.line)}, errlines.Origins(err))
		})
	}
}

func TestConfigValueShapes_EmptySectionsBindNothingInEveryFormat(t *testing.T) {
	t.Parallel()

	// An empty or null subcommand or namespace section contributes nothing and
	// is accepted, including a section whose last key is commented out.
	testCases := []struct {
		name    string
		file    string
		content string
	}{
		{"toml empty table", "shop.toml", "[deploy]\n"},
		{"toml commented-out key", "shop.toml", "[deploy]\n# replicas = 1\n"},
		{"hcl empty block", "shop.hcl", "deploy {}\n"},
		{"hcl commented-out key", "shop.hcl", "deploy {\n  // replicas = 1\n}\n"},
		{"yaml empty map", "shop.yaml", "deploy: {}\n"},
		{"yaml bare key", "shop.yaml", "deploy:\n"},
		{"yaml commented-out key", "shop.yaml", "deploy:\n  # replicas: 1\n"},
		{"yaml empty namespace", "shop.yaml", "db: {}\n"},
		{"yaml null namespace", "shop.yaml", "db:\n"},
		{"json empty object", "shop.json", `{"deploy": {}}`},
		{"json empty namespace", "shop.json", `{"db": {}}`},
		{"json null section", "shop.json", `{"deploy": null}`},
		{"json null namespace", "shop.json", `{"db": null}`},
		{"hcl null section", "shop.hcl", "deploy = null\n"},
		{"hcl null namespace", "shop.hcl", "db = null\n"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cli, _, err := runShape(t, testCase.file, testCase.content, "status")

			assert.NoError(t, err)
			assert.Equal(t, conga.SourceNone, cli.Deploy.Get().Replicas.Source())
			assert.Equal(t, conga.SourceNone, cli.Host.Source())
			assert.Equal(t, conga.SourceNone, cli.Pool.Source())
		})
	}
}

func TestConfigValueShapes_MisspeltEmptySectionStaysUnknown(t *testing.T) {
	t.Parallel()

	_, cfgPath, err := runShape(t, "shop.toml", "[deplyo]\n", "status")

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown section "deplyo" in command "shop"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config file %q`, cfgPath)}, errlines.Origins(err))
	assert.Equal(t, `did you mean "deploy"?`, errlines.Hint(err))
}

func TestConfigValueShapes_NullNamespaceKeyKeepsSiblingKeysValidated(t *testing.T) {
	t.Parallel()

	_, cfgPath, err := runShape(t, "shop.yaml", "db: {pool: null, bogus: 1}\n", "status")

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `unknown key "bogus" in namespace "db"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config file %q, line 1, column 18`, cfgPath)}, errlines.Origins(err))
}

func TestConfigValueShapes_FeatureSectionEmptyAndNull(t *testing.T) {
	t.Parallel()

	runFeatures := func(name, content string) (string, *conga.App[shapeFeaturesCLI], *shapeFeaturesCLI, error) {
		t.Helper()

		cfgPath := writeConfigFixture(t, name, []byte(content))
		cli := new(shapeFeaturesCLI)
		app := conga.New(cli).
			Name("shop").
			EnableFeatures().
			RegisterDecoder(".json", json.Decode).
			RegisterDecoder(".yaml", yaml.Decode).
			RegisterDecoder(".toml", toml.Decode).
			RegisterDecoder(".hcl", hcl.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})

		err := app.Run()

		return cfgPath, app, cli, err
	}

	t.Run("yaml null section", func(t *testing.T) {
		t.Parallel()

		// A features section whose lines are all commented out is null and fails at
		// the null's position.
		cfgPath := writeConfigFixture(t, "shop.yaml", []byte("features:\n  # tracing: true\n"))
		app := conga.New[shapeFeaturesCLI]().
			Name("shop").
			EnableFeatures().
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath)).
			Args([]string{})

		err := app.Run()

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `empty value for section "features"`, err.Error())
		assert.Equal(t, "got null", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, []string{fmt.Sprintf(`config key "features" in config file %q, line 1, column 10`, cfgPath)}, errlines.Origins(err))
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("empty and null forms fail", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name    string
			file    string
			content string
			note    string
			line    string
		}{
			{"json null", "shop.json", `{"features": null}`, "got null", ", line 1, column 14"},
			{"json empty map", "shop.json", `{"features": {}}`, "a map merges with lower sources, so an empty map changes nothing", ", line 1, column 14"},
			{"json empty list", "shop.json", `{"features": []}`, "a map merges with lower sources, so [] changes nothing", ", line 1, column 14"},
			{"yaml null", "shop.yaml", "features: null\n", "got null", ", line 1, column 11"},
			{"yaml empty map", "shop.yaml", "features: {}\n", "a map merges with lower sources, so an empty map changes nothing", ", line 1, column 11"},
			{"yaml empty list", "shop.yaml", "features: []\n", "a map merges with lower sources, so [] changes nothing", ", line 1, column 11"},
			{"toml empty table", "shop.toml", "[features]\n", "a map merges with lower sources, so an empty map changes nothing", ""},
			{"hcl empty block", "shop.hcl", "features {}\n", "a map merges with lower sources, so an empty map changes nothing", ", line 1, column 1"},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				cfgPath, app, _, err := runFeatures(testCase.file, testCase.content)

				assert.Error(t, err)
				assertx.NotErrorAs[*conga.UsageError](t, err)
				assert.Equal(t, 1, app.ExitCode(err))
				assert.Equal(t, `empty value for section "features"`, err.Error())
				assert.Equal(t, testCase.note, errlines.Note(err))
				assert.Equal(t, "", errlines.Hint(err))
				assert.Equal(t, []string{fmt.Sprintf(`config key "features" in config file %q%s`, cfgPath, testCase.line)}, errlines.Origins(err))
			})
		}
	})

	t.Run("unknown feature names stay unknown", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name    string
			file    string
			content string
			line    string
		}{
			{"yaml null value", "shop.yaml", "features: {typo: null}\n", ", line 1, column 12"},
			{"toml number value", "shop.toml", "features = {typo = 5}\n", ""},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				cfgPath, app, _, err := runFeatures(testCase.file, testCase.content)

				assert.Error(t, err)
				assertx.NotErrorAs[*conga.UsageError](t, err)
				assert.Equal(t, 1, app.ExitCode(err))
				assert.Equal(t, `unknown feature "typo" in section "features"`, err.Error())
				assert.Equal(t, []string{fmt.Sprintf("config file %q%s", cfgPath, testCase.line)}, errlines.Origins(err))
				assert.Equal(t, "", errlines.Note(err))
				assert.Equal(t, "", errlines.Hint(err))
			})
		}
	})

	t.Run("feature values still bind from typed formats", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name    string
			file    string
			content string
			rollout int
		}{
			{"toml map", "shop.toml", "features = {tracing = true, rollout = 2}\n", 2},
			{"hcl map", "shop.hcl", "features = {tracing = true}\n", 0},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				_, _, cli, err := runFeatures(testCase.file, testCase.content)

				assert.NoError(t, err)
				assert.True(t, cli.Features.Get().Tracing)
				assert.Equal(t, testCase.rollout, cli.Features.Get().Rollout)
			})
		}
	})

	t.Run("typed scalars and list items fail on map-form features", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name    string
			content string
			note    string
		}{
			{"toml scalar float", "features = 1.10\n", "got a float"},
			{"toml list float item", "features = [1.10]\n", "item 1 is a float"},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				cfgPath, app, _, err := runFeatures("shop.toml", testCase.content)

				assert.Error(t, err)
				assertx.NotErrorAs[*conga.UsageError](t, err)
				assert.Equal(t, 1, app.ExitCode(err))
				assert.Equal(t, `invalid key-value pair for section "features"`, err.Error())
				assert.Equal(t, testCase.note, errlines.Note(err))
				assert.Equal(t, "", errlines.Hint(err))
				assert.Equal(t, []string{fmt.Sprintf(`config key "features" in config file %q`, cfgPath)}, errlines.Origins(err))
			})
		}
	})
}
