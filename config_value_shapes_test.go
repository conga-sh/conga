package conga_test

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os/user"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/hcl"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/yaml"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/network"
	"github.com/conga-sh/conga/system"
	"github.com/conga-sh/conga/timezone"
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
		key     string
	}{
		{"list for string", "name: [alice, bob]\n", `flag --name takes one string, but got a list`, "name"},
		{"map for string", "name: {first: alice}\n", `flag --name takes one string, but got a map`, "name"},
		{"list for subcommand integer", "deploy: {replicas: [1, 2]}\n", `flag --replicas takes one integer, but got a list`, "deploy.replicas"},
		{"nested list in string slice", "tags: [[a], b]\n", `flag --tags takes one string per item, but item 1 is a list`, "tags"},
		{"nested list in port slice", "ports: [80, [443, 8443]]\n", `flag --ports takes one port per item, but item 2 is a list`, "ports"},
		{"map item in integer slice", "counts: [1, {a: 2}]\n", `flag --counts takes one integer per item, but item 2 is a map`, "counts"},
		{"list as map flag entry", "limits: {api: [10, 20]}\n", `flag --limits takes one integer per entry, but entry "api" is a list`, "limits"},
		{"map as map flag entry", "limits: {api: {a: 1}}\n", `flag --limits takes one integer per entry, but entry "api" is a map`, "limits"},
		{"map for slice", "tags: {a: 1}\n", `flag --tags takes a list, but got a map`, "tags"},
		{"list for subcommand", "deploy: [eu, us]\n", `subcommand "deploy" takes a section, but got a list`, "deploy"},
		{"scalar for subcommand", "deploy: fast\n", `subcommand "deploy" takes a section, but got a single value`, "deploy"},
		{"scalar for namespace", "db: localhost\n", `namespace "db" takes a section, but got a single value`, "db"},
		{"list for namespace", "db: [a, b]\n", `namespace "db" takes a section, but got a list`, "db"},
		{"list for nested namespace", "db: {pool: [a, b]}\n", `namespace "db.pool" takes a section, but got a list`, "db.pool"},
		{"scalar for nested namespace", "db: {pool: x}\n", `namespace "db.pool" takes a section, but got a single value`, "db.pool"},
		{"map for namespaced flag", "db: {host: {a: b}}\n", `flag --host takes one string, but got a map`, "db.host"},
		{"map item for map flag", "limits: [{api: 10}]\n", `flag --limits takes KEY=VALUE items, but item 1 is a map`, "limits"},
		{"list item for map flag", "limits: [[\"a=1\"]]\n", `flag --limits takes KEY=VALUE items, but item 1 is a list`, "limits"},
		{"null item for map flag", "limits: [\"a=1\", null]\n", `flag --limits item 2 is null`, "limits"},
		{"null item for slice", "tags: [a, null]\n", `flag --tags item 2 is null`, "tags"},
		{"list for counter", "verbose: [1]\n", `flag --verbose takes one unsigned integer, but got a list`, "verbose"},
		{"list for duration", "timeout: [1s]\n", `flag --timeout takes one duration, but got a list`, "timeout"},
		{"list for byte size", "size: [1kb]\n", `flag --size takes one byte size, but got a list`, "size"},
		{"map for time", "when: {a: b}\n", `flag --when takes one time, but got a map`, "when"},
		{"list for excluded flag", "secret: [a]\n", `key "secret" is excluded from config files in command "shop"`, ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, cfgPath, err := runShape(t, "shop.yaml", testCase.content, "status")

			assertNotUsageError(t, err)
			assert.Equal(t, testCase.message, err.Error())

			want := fmt.Sprintf(`config key %q in config file %q`, testCase.key, cfgPath)
			if testCase.key == "" {
				want = fmt.Sprintf(`config file %q`, cfgPath)
			}

			assert.Equal(t, []string{want}, errlines.Origins(err))
			assert.Equal(t, "", errlines.Hint(err))
		})
	}
}

func TestConfigValueShapes_NullSectionStaysUnknownKeyWithoutSelfSuggestion(t *testing.T) {
	t.Parallel()

	for key, message := range map[string]string{
		"deploy": `unknown key "deploy" in command "shop"`,
		"db":     `unknown key "db" in command "shop"`,
	} {
		_, cfgPath, err := runShape(t, "shop.yaml", key+": null\n", "status")

		assertNotUsageError(t, err)
		assert.Equal(t, message, err.Error())
		assert.Equal(t, []string{fmt.Sprintf(`config file %q`, cfgPath)}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Hint(err))
	}
}

func TestConfigValueShapes_ShapeErrorFailsEveryRunButHelp(t *testing.T) {
	t.Parallel()

	content := "deploy: {replicas: [1, 2]}\n"

	_, cfgPath, err := runShape(t, "shop.yaml", content, "status")

	assertNotUsageError(t, err)
	assert.Equal(t, `flag --replicas takes one integer, but got a list`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config key "deploy.replicas" in config file %q`, cfgPath)}, errlines.Origins(err))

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

	assertNotUsageError(t, err)
	assert.Equal(t, `invalid integer value " 80 " for flag --counts`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config key "counts" in config file %q`, cfgPath)}, errlines.Origins(err))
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

	assertNotUsageError(t, err)
	assert.Equal(t, `invalid port "" for flag --ports`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf(`config key "ports" in config file %q`, cfgPath)}, errlines.Origins(err))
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
}

func TestConfigValueShapes_NullItemFailsInEveryFormat(t *testing.T) {
	t.Parallel()

	for name, content := range map[string]string{
		"shop.yaml": "tags: [a, null]\n",
		"shop.json": `{"tags": ["a", null]}`,
		"shop.hcl":  "tags = [\"a\", null]\n",
	} {
		_, cfgPath, err := runShape(t, name, content, "status")

		assertNotUsageError(t, err)
		assert.Equal(t, `flag --tags item 2 is null`, err.Error(), name)
		assert.Equal(t, []string{fmt.Sprintf(`config key "tags" in config file %q`, cfgPath)}, errlines.Origins(err), name)
	}
}

func TestConfigValueShapes_CommaItemsInEveryFormat(t *testing.T) {
	t.Parallel()

	for name, content := range map[string]string{
		"shop.yaml": "tags: [\"a,b\", c]\n",
		"shop.json": `{"tags": ["a,b", "c"]}`,
		"shop.hcl":  "tags = [\"a,b\", \"c\"]\n",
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

	for key, testCase := range map[string]struct{ content, message, from string }{
		"subcommand flag": {"dry_run: {max_retries: [1, 2]}\n", `flag --max-retries takes one integer, but got a list`, `dry_run.max_retries`},
		"subcommand":      {"dry_run: [a]\n", `subcommand "dry-run" takes a section, but got a list`, `dry_run`},
		"namespace":       {"dry_run: {db: {pool: [a]}}\n", `namespace "dry-run.db.pool" takes a section, but got a list`, `dry_run.db.pool`},
		"namespace flag":  {"dry_run: {db: {host: [a]}}\n", `flag --host takes one string, but got a list`, `dry_run.db.host`},
	} {
		cfgPath := writeConfigFixture(t, "shop.yaml", []byte(testCase.content))
		err := conga.New[snakeValueShapeCLI]().
			Name("shop").
			RegisterDecoder(".yaml", yaml.Decode).
			ConfigOptions(conga.ConfigExplicit(cfgPath), conga.ConfigKeyCase(conga.SnakeCase)).
			Args([]string{"dry-run"}).
			Run()

		assertNotUsageError(t, err)
		assert.Equal(t, testCase.message, err.Error(), key)
		assert.Equal(t, []string{fmt.Sprintf(`config key %q in config file %q`, testCase.from, cfgPath)}, errlines.Origins(err), key)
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
		key     string
	}{
		{"list for boolean", "features: {tracing: [true, false]}\n", `feature "tracing" takes one boolean, but got a list`, "features.tracing"},
		{"list for signed", "features: {rollout: [1, 2]}\n", `feature "rollout" takes one integer, but got a list`, "features.rollout"},
		{"map for unsigned", "features: {quota: {a: 1}}\n", `feature "quota" takes one unsigned integer, but got a map`, "features.quota"},
		{"map token", "features: [{tracing: true}]\n", `section "features" takes KEY=VALUE items, but item 1 is a map`, "features"},
		{"list token", "features: [[\"tracing=true\"]]\n", `section "features" takes KEY=VALUE items, but item 1 is a list`, "features"},
		{"null token", "features: [null]\n", `section "features" item 1 is null`, "features"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, "shop.yaml", []byte(testCase.content))
			err := conga.New[shapeFeaturesCLI]().
				Name("shop").
				EnableFeatures().
				RegisterDecoder(".yaml", yaml.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{}).
				Run()

			assertNotUsageError(t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, []string{fmt.Sprintf(`config key %q in config file %q`, testCase.key, cfgPath)}, errlines.Origins(err))
		})
	}
}

func TestConfigValueShapes_UnknownFeatureWithListPassesThrough(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("features: {bogus: [1, 2]}\n"))
	err := conga.New[shapeFeaturesCLI]().
		Name("shop").
		EnableFeatures().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{}).
		Run()

	assertNotUsageError(t, err)
	assert.Equal(t, `unknown feature "bogus" in section "features"`, err.Error())
	assert.Equal(t, []string{fmt.Sprintf("config file %q", cfgPath)}, errlines.Origins(err))
}

type shapeRequiredCLI struct {
	noopRunner

	Tags conga.RequiredFlag[[]string]
}

func TestConfigValueShapes_EmptyListSatisfiesRequiredFlag(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("tags: []\n"))
	cli := new(shapeRequiredCLI)
	err := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{}).
		Run()

	assert.NoError(t, err)
	assert.True(t, cli.Tags.IsSet())
	assert.Equal(t, []string{}, cli.Tags.Get())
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
	err := conga.New[shapeGroupCLI]().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{}).
		Run()

	assert.Equal(t, "flags --tags and --name are mutually exclusive", err.Error())
	assert.Equal(t, []string{
		fmt.Sprintf(`--tags: config key "tags" in config file %q`, cfgPath),
		fmt.Sprintf(`--name: config key "name" in config file %q`, cfgPath),
	}, errlines.Origins(err))

	oneOfPath := writeConfigFixture(t, "shop.yaml", []byte("tags: []\n"))
	oneOf := new(shapeOneOfCLI)
	err = conga.New(oneOf).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(oneOfPath)).
		Args([]string{}).
		Run()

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
	err := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{}).
		Run()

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
	err := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigPaths(higher, lower), conga.ConfigCascading()).
		Args([]string{}).
		Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{}, cli.Tags.Get())
}

type shapeDocumentCLI struct {
	noopRunner
	documentBootstrapper

	Tags conga.OptionalFlag[[]string]
}

func TestConfigValueShapes_TypedNilSliceFromDocumentReplacesFileList(t *testing.T) {
	t.Parallel()

	var document conga.ConfigDocument

	document.Set("tags", []string(nil), "override")

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("tags: [a, b]\n"))
	cli := new(shapeDocumentCLI)
	cli.doc = &document
	err := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{}).
		Run()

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

	err := conga.New[shapeLevelCLI]().
		RegisterType(parseLevel).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{}).
		Run()

	assertNotUsageError(t, err)
	assert.Equal(t, `flag --level takes one level, but got a list`, err.Error())

	err = conga.New[shapeLevelCLI]().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{}).
		Run()

	assertNotUsageError(t, err)
	assert.Equal(t, `flag --level takes one integer, but got a list`, err.Error())
}

func TestConfigValueShapes_RegisteredPredeclaredTypeKeepsItsKindWord(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("count: [1, 2]\n"))
	err := conga.New[shapeIntCLI]().
		RegisterType(func(text string) (int, error) { return len(text), nil }).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{}).
		Run()

	assertNotUsageError(t, err)
	assert.Equal(t, `flag --count takes one integer, but got a list`, err.Error())
}

type shapeStdinCLI struct {
	noopRunner

	Inputs conga.OptionalFlag[[]conga.File] `stdin:"true"`
}

func TestConfigValueShapes_DashItemIsNotSplitOrTrimmed(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("inputs: [\" - \"]\n"))
	cli := new(shapeStdinCLI)
	err := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{}).
		Run()

	assert.NoError(t, err)
	assert.Equal(t, 1, len(cli.Inputs.Get()))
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
	err := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Args([]string{}).
		Run()

	assert.NoError(t, err)
	assert.Equal(t, []int8{1, 3}, cli.Picks.Get())

	badPath := writeConfigFixture(t, "bad.yaml", []byte("picks: [1, 4]\n"))
	err = conga.New[shapeEnumCLI]().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(badPath)).
		Args([]string{}).
		Run()

	assertNotUsageError(t, err)
	assert.Equal(t, `invalid value "4" for flag --picks`, err.Error())
}

func TestConfigValueShapes_CamelCaseKeyPaths(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		content string
		message string
		key     string
	}{
		{"subcommand flag", "dryRun: {maxRetries: [1]}\n", `flag --max-retries takes one integer, but got a list`, `dryRun.maxRetries`},
		{"namespace", "dryRun: {db: {pool: [a]}}\n", `namespace "dry-run.db.pool" takes a section, but got a list`, `dryRun.db.pool`},
		{"subcommand", "dryRun: [1]\n", `subcommand "dry-run" takes a section, but got a list`, `dryRun`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, "shop.yaml", []byte(testCase.content))
			err := conga.New[snakeValueShapeCLI]().
				Name("shop").
				RegisterDecoder(".yaml", yaml.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath), conga.ConfigKeyCase(conga.CamelCase)).
				Args([]string{"dry-run"}).
				Run()

			assertNotUsageError(t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, []string{fmt.Sprintf(`config key %q in config file %q`, testCase.key, cfgPath)}, errlines.Origins(err))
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
		key     string
	}{
		{"unsigned", "unsigned: [1]\n", `flag --unsigned takes one unsigned integer, but got a list`, "unsigned"},
		{"float", "ratio: [1.5]\n", `flag --ratio takes one float, but got a list`, "ratio"},
		{"boolean", "enabled: [true]\n", `flag --enabled takes one boolean, but got a list`, "enabled"},
		{"location", "zone: [UTC]\n", `flag --zone takes one location, but got a list`, "zone"},
		{"time pointer map", "moment: {a: b}\n", `flag --moment takes one time, but got a map`, "moment"},
		{"url", "link: [\"http://a\"]\n", `flag --link takes one URL, but got a list`, "link"},
		{"named int without parser", "month: [1]\n", `flag --month takes one integer, but got a list`, "month"},
		{"net interface", "card: [eth0]\n", `flag --card takes one interface, but got a list`, "card"},
		{"user", "account: [root]\n", `flag --account takes one user, but got a list`, "account"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfgPath := writeConfigFixture(t, "shop.yaml", []byte(testCase.content))
			err := conga.New[shapeKindsCLI]().
				Name("shop").
				Use(timezone.RegisterLocation).
				Use(network.RegisterInterface).
				Use(system.RegisterUser).
				RegisterDecoder(".yaml", yaml.Decode).
				ConfigOptions(conga.ConfigExplicit(cfgPath)).
				Args([]string{}).
				Run()

			assertNotUsageError(t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, []string{fmt.Sprintf(`config key %q in config file %q`, testCase.key, cfgPath)}, errlines.Origins(err))
		})
	}
}

func TestConfigValueShapes_StdinItemFromListBindsStdin(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("inputs: ['-', a]\n"))
	cli := new(shapeStdinCLI)
	err := conga.New(cli).
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Stdin(strings.NewReader("")).
		Args([]string{}).
		Run()

	assert.NoError(t, err)
	assert.Equal(t, 2, len(cli.Inputs.Get()))
	assert.True(t, cli.Inputs.Get()[0].IsStdio())
	assert.False(t, cli.Inputs.Get()[1].IsStdio())
	assert.Equal(t, "a", cli.Inputs.Get()[1].String())
}

func TestConfigValueShapes_StdinTwiceInListFails(t *testing.T) {
	t.Parallel()

	cfgPath := writeConfigFixture(t, "shop.yaml", []byte("inputs: ['-', '-']\n"))
	err := conga.New[shapeStdinCLI]().
		RegisterDecoder(".yaml", yaml.Decode).
		ConfigOptions(conga.ConfigExplicit(cfgPath)).
		Stdin(strings.NewReader("")).
		Args([]string{}).
		Run()

	assert.Equal(t, `stdin can only be read once`, err.Error())
	assert.Equal(t, `--inputs uses "-" twice`, errlines.Note(err))
}
