package binding_test

import (
	"errors"
	"io"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/errlines"
)

type silentText string

func (s *silentText) UnmarshalText(text []byte) error {
	if string(text) == "bad" {
		return errors.New("")
	}

	*s = silentText(text)

	return nil
}

type verbatimText string

func (v *verbatimText) UnmarshalText(text []byte) error {
	*v = verbatimText("[" + string(text) + "]")

	return nil
}

type parsedLevel int

type stringMapTiersCLI struct {
	noopRunner

	M conga.OptionalFlag[map[string]string] `env:"CONGA_TEST_TIERS"`
}

type stringMapDefaultTiersCLI struct {
	noopRunner

	M conga.OptionalFlag[map[string]string] `default:"junk0" env:"CONGA_TEST_TIERS_DEFAULT"`
}

type intMapTiersCLI struct {
	noopRunner

	M conga.OptionalFlag[map[string]int] `env:"CONGA_TEST_TIERS"`
}

type tierGates struct {
	Alpha bool `default:"false"`
}

type featureTiersCLI struct {
	noopRunner

	Features conga.Features[tierGates] `env:"CONGA_TEST_TIERS" flag:"m"`
}

func TestBinder_MalformedMapTiersReportTheHighest(t *testing.T) {
	t.Run("string map environment over default", func(t *testing.T) {
		t.Setenv("CONGA_TEST_TIERS_DEFAULT", "junk2")

		app := conga.New[stringMapDefaultTiersCLI]().Args(nil)

		err := app.RunContext(t.Context())

		assert.EqualError(t, err, `invalid key-value pair "junk2" for flag --m`)
		assert.Equal(t, []string{"environment variable CONGA_TEST_TIERS_DEFAULT"}, errlines.Origins(err))
		assert.Equal(t, "expected KEY=VALUE", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		_, isUsage := errors.AsType[*conga.UsageError](err)
		assert.False(t, isUsage)
		assert.Equal(t, 1, app.ExitCode(err))
	})

	t.Run("string map", func(t *testing.T) {
		t.Setenv("CONGA_TEST_TIERS", "junk2")

		app := conga.New[stringMapTiersCLI]().Args([]string{"--m=junk"})

		err := app.RunContext(t.Context())

		assertUsageTierError(t, err, app.ExitCode(err))
	})

	t.Run("typed map", func(t *testing.T) {
		t.Setenv("CONGA_TEST_TIERS", "junk2")

		app := conga.New[intMapTiersCLI]().Args([]string{"--m=junk"})

		err := app.RunContext(t.Context())

		assertUsageTierError(t, err, app.ExitCode(err))
	})

	t.Run("feature map", func(t *testing.T) {
		t.Setenv("CONGA_TEST_TIERS", "junk2")

		app := conga.New[featureTiersCLI]().EnableFeatures().Args([]string{"--m=junk"})

		err := app.RunContext(t.Context())

		assertUsageTierError(t, err, app.ExitCode(err))
	})
}

type silentSliceArgCLI struct {
	noopRunner

	A conga.OptionalArg[[]silentText] `name:"A"`
}

type silentParsedArgCLI struct {
	noopRunner

	A conga.OptionalArg[parsedLevel] `name:"A"`
}

func TestBinder_SilentArgumentErrorNamesTheValueType(t *testing.T) {
	t.Parallel()

	t.Run("slice argument names its element type", func(t *testing.T) {
		t.Parallel()

		app := conga.New[silentSliceArgCLI]().Args([]string{"bad"})

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `invalid silent text value "bad" for argument A`)
	})

	t.Run("argument with a registered parser names the parsed type", func(t *testing.T) {
		t.Parallel()

		app := conga.New[silentParsedArgCLI]().
			RegisterType(func(string) (parsedLevel, error) { return 0, errors.New("") }).
			Args([]string{"q"})

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `invalid parsed level value "q" for argument A`)
	})
}

type sharedKeyConfigFileCLI struct {
	noopRunner

	ConfigFile conga.ConfigFile
	A          conga.OptionalFlag[string] `config:"k"`
	B          conga.OptionalFlag[string] `config:"k"`
}

func TestBuild_ConfigFileWithoutDecoderRejectsSharedKey(t *testing.T) {
	t.Parallel()

	app := conga.New[sharedKeyConfigFileCLI]().Name("app").Args(nil)

	err := app.RunContext(t.Context())

	assertSchemaErrorContract(t, err, app.ExitCode(err),
		`command "app": flag --b collides with flag --a: both read config key "k"`,
		"ambiguous in config files",
		`use another config tag, or config:"-" to keep it out of config files`)
}

type sharedConfigKeyCLI struct {
	noopRunner

	A conga.OptionalFlag[string] `config:"k"`
	B conga.OptionalFlag[string] `config:"k"`
}

func TestBuild_SharedConfigKeyNeedsConfig(t *testing.T) {
	t.Parallel()

	t.Run("a registered decoder rejects the shared key", func(t *testing.T) {
		t.Parallel()

		app := conga.New[sharedConfigKeyCLI]().
			Name("app").
			RegisterDecoder(".json", json.Decode).
			Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaErrorContract(t, err, app.ExitCode(err),
			`command "app": flag --b collides with flag --a: both read config key "k"`,
			"ambiguous in config files",
			`use another config tag, or config:"-" to keep it out of config files`)
	})

	t.Run("config options without a decoder reject the shared key", func(t *testing.T) {
		t.Parallel()

		configPath := writeConfigFile(t, `{"k": "v"}`)
		app := conga.New[sharedConfigKeyCLI]().
			Name("app").
			ConfigOptions(conga.ConfigExplicit(configPath)).
			Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaErrorContract(t, err, app.ExitCode(err),
			`command "app": flag --b collides with flag --a: both read config key "k"`,
			"ambiguous in config files",
			`use another config tag, or config:"-" to keep it out of config files`)
	})

	t.Run("an app without config accepts the shared key", func(t *testing.T) {
		t.Parallel()

		cli := new(sharedConfigKeyCLI)
		app := conga.New(cli).Name("app").Args([]string{"--a=x", "--b=y"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "x", cli.A.Get())
		assert.Equal(t, "y", cli.B.Get())
	})
}

type scalarDefaultArgCLI struct {
	noopRunner

	A conga.OptionalArg[string] `default:"x"`
}

type sliceDefaultArgCLI struct {
	noopRunner

	A conga.OptionalArg[[]string] `default:"a,b"`
}

type mapDefaultArgCLI struct {
	noopRunner

	A conga.OptionalArg[map[string]string] `default:"k=v"`
}

func TestBinder_DefaultedArgumentSourceDetail(t *testing.T) {
	t.Parallel()

	t.Run("scalar", func(t *testing.T) {
		t.Parallel()

		cli := new(scalarDefaultArgCLI)
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "x", cli.A.Get())
		assert.Equal(t, conga.SourceDefault, cli.A.Source())
		assert.Equal(t, "x", cli.A.SourceDetail())
	})

	t.Run("slice", func(t *testing.T) {
		t.Parallel()

		cli := new(sliceDefaultArgCLI)
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"a", "b"}, cli.A.Get())
		assert.Equal(t, conga.SourceDefault, cli.A.Source())
		assert.Equal(t, "a,b", cli.A.SourceDetail())
	})

	t.Run("map", func(t *testing.T) {
		t.Parallel()

		cli := new(mapDefaultArgCLI)
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"k": "v"}, cli.A.Get())
		assert.Equal(t, conga.SourceDefault, cli.A.Source())
		assert.Equal(t, "k=v", cli.A.SourceDetail())
	})
}

func TestBinder_FeatureMapIgnoresStringParser(t *testing.T) {
	t.Parallel()

	cli := new(featureTiersCLI)
	app := conga.New(cli).
		EnableFeatures().
		RegisterType(func(raw string) (string, error) { return "parsed " + raw, nil }).
		Args([]string{"--m=alpha=true"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.True(t, cli.Features.Get().Alpha)
}

type selfAliasCLI struct {
	noopRunner

	Port conga.OptionalFlag[int] `aliases:"port"`
}

type shadowingLeaf struct {
	noopRunner

	X conga.OptionalFlag[string]
}

type commandAboveFlagCLI struct {
	Sub conga.Command[shadowingLeaf]
	X   conga.OptionalFlag[string]
}

type spellingSiblingLeaf struct {
	noopRunner
}

type spellingSiblingUsers struct {
	Limit conga.OptionalFlag[int] `short:"l"`
	List  conga.Command[spellingSiblingLeaf]
}

type spellingSiblingTeams struct {
	Limit conga.OptionalFlag[int] `short:"l"`
	List  conga.Command[spellingSiblingLeaf]
}

type spellingSiblingCLI struct {
	Users conga.Command[spellingSiblingUsers]
	Teams conga.Command[spellingSiblingTeams]
}

func TestBuild_FlagSpellingScopes(t *testing.T) {
	t.Parallel()

	t.Run("an alias cannot repeat its own name", func(t *testing.T) {
		t.Parallel()

		app := conga.New[selfAliasCLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaErrorContract(t, err, app.ExitCode(err),
			"struct selfAliasCLI field Port: duplicate flag alias --port",
			"already declared by field Port",
			"")
	})

	t.Run("a command declared above a parent flag cannot repeat it", func(t *testing.T) {
		t.Parallel()

		app := conga.New[commandAboveFlagCLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertSchemaErrorContract(t, err, app.ExitCode(err),
			"struct shadowingLeaf field X: duplicate flag --x",
			"already declared by struct commandAboveFlagCLI field X on an ancestor command",
			"")
	})

	t.Run("sibling commands share no spellings", func(t *testing.T) {
		t.Parallel()

		cli := new(spellingSiblingCLI)
		app := conga.New(cli).
			Args([]string{
				"teams",
				"--limit=3",
				"list",
			})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, 3, cli.Teams.Get().Limit.Get())
	})
}

type trimmedConfigMapCLI struct {
	noopRunner

	Labels conga.OptionalFlag[map[string]verbatimText]
}

func TestBinder_ParsedConfigMapTrimsValueSpaces(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"labels": {"team": " core "}}`)
	cli := new(trimmedConfigMapCLI)
	app := conga.New(cli).
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Args(nil)

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.Equal(t, map[string]verbatimText{"team": "[core]"}, cli.Labels.Get())
}

type configFeatureGates struct {
	Alpha bool `default:"false"`
}

type configFeaturesCLI struct {
	noopRunner

	Features conga.Features[configFeatureGates] `config:"features"`
}

// --help tolerates config errors, so the rejected empty features map still
// reaches the binder, which must not report it as the features' source.
func TestBinder_EmptyConfigFeatureMapLeavesNoSource(t *testing.T) {
	t.Parallel()

	configPath := writeConfigFile(t, `{"features": {}}`)
	cli := new(configFeaturesCLI)
	app := conga.New(cli).
		EnableFeatures().
		RegisterDecoder(".json", json.Decode).
		ConfigOptions(conga.ConfigExplicit(configPath)).
		Stdout(io.Discard).
		Args([]string{"--help"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)
	assert.False(t, cli.Features.Get().Alpha)
	assert.Equal(t, conga.SourceNone, cli.Features.Source())
	assert.Equal(t, "", cli.Features.SourceDetail())
}

type unsignedRangeCLI struct {
	noopRunner

	Limit conga.OptionalFlag[uint64] `range:"..9223372036854775808"`
}

func TestBinder_UnsignedRangeAboveMaxInt64Rejects(t *testing.T) {
	t.Parallel()

	app := conga.New[unsignedRangeCLI]().Args([]string{"--limit=9223372036854775809"})

	err := app.RunContext(t.Context())

	assertUsageError(t, err, "value 9223372036854775809 must be <= 9223372036854775808 for flag --limit")
}

type jsonShadowLeaf struct {
	noopRunner

	JSON conga.OptionalFlag[bool]
}

type jsonShadowCLI struct {
	noopRunner

	JSON   conga.OptionalFlag[bool]
	Export conga.Command[jsonShadowLeaf]
}

// Only the built-in version command's --json gets the message about that
// command owning the flag.
func TestBuild_SubcommandJSONFlagShadowsAncestor(t *testing.T) {
	t.Parallel()

	app := conga.New[jsonShadowCLI]().Args(nil)

	err := app.RunContext(t.Context())

	assertSchemaErrorContract(t, err, app.ExitCode(err),
		"struct jsonShadowLeaf field JSON: duplicate flag --json",
		"already declared by struct jsonShadowCLI field JSON on an ancestor command",
		"")
}

func assertUsageTierError(t *testing.T, err error, exitCode int) {
	t.Helper()

	assert.EqualError(t, err, `invalid key-value pair "junk" for flag --m`)

	_, isUsage := errors.AsType[*conga.UsageError](err)
	assert.True(t, isUsage)
	assert.Equal(t, 2, exitCode)
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "expected KEY=VALUE", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

// assertSchemaErrorContract adds the origins, type and exit code to what
// assertSchemaError checks.
func assertSchemaErrorContract(t *testing.T, err error, exitCode int, message, note, hint string) {
	t.Helper()

	assertSchemaError(t, err, message, note, hint)
	assert.Equal(t, []string(nil), errlines.Origins(err))

	_, isUsage := errors.AsType[*conga.UsageError](err)
	assert.False(t, isUsage)
	assert.Equal(t, 1, exitCode)
}
