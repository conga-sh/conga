package configengine

import (
	"fmt"
	"maps"
	"net/url"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/decoder"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/configdata"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/spec"
)

func TestValidateCommandConfig_ExcludedFlagByName(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "token", ConfigKey: "-", Aliases: []string{"auth-token"}}},
	}

	dest := configdata.New()
	err := validateMap(map[string]any{"token": "secret"}, cmd, dest, "config.yaml")

	assert.Equal(t, `key "token" is excluded from config files in command "app"`, err.Error())

	assert.Equal(t, []string{`config file "config.yaml"`}, errlines.Origins(err))

	assert.Equal(t, ``, errlines.Hint(err))
}

// Aliases are not config keys, so an excluded flag's alias is simply unknown.
func TestValidateCommandConfig_ExcludedFlagAliasIsUnknown(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "token", ConfigKey: "-", Aliases: []string{"auth-token"}}},
	}

	dest := configdata.New()
	err := validateMap(map[string]any{"auth-token": "secret"}, cmd, dest, "config.yaml")

	assert.Equal(t, `unknown key "auth-token" in command "app"`, err.Error())

	assert.Equal(t, []string{`config file "config.yaml"`}, errlines.Origins(err))

	assert.Equal(t, ``, errlines.Hint(err))
}

func TestValidateCommandConfig_UnknownSection(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "port"}},
	}

	dest := configdata.New()
	err := validateMap(map[string]any{"cache": map[string]any{"ttl": "30"}}, cmd, dest, "config.yaml")

	assert.Error(t, err)
	assert.Equal(t, `unknown section "cache" in command "app"`, err.Error())
	assert.Equal(t, []string{`config file "config.yaml"`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestValidateCommandConfig_UnknownKeyInNamespace(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "ttl", ConfigKey: "cache.ttl"}},
	}

	dest := configdata.New()
	err := validateMap(map[string]any{"cache": map[string]any{"port": "80"}}, cmd, dest, "config.yaml")

	assert.Error(t, err)
	assert.Equal(t, `unknown key "port" in namespace "cache"`, err.Error())
	assert.Equal(t, []string{`config file "config.yaml"`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestValidateCommandConfig_MapMergesAcrossFiles(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "tags", IsMap: true}},
	}

	dest := configdata.New()

	err := validateMap(map[string]any{"tags": map[string]any{"shared": "sys", "a": "1"}}, cmd, dest, "sys.toml")
	assert.NoError(t, err)

	err = validateMap(map[string]any{"tags": map[string]any{"shared": "local", "b": "2"}}, cmd, dest, "local.toml")
	assert.NoError(t, err)

	entries := dest.Map("tags")

	assertx.Len(t, entries, 3)
	assert.Equal(t, configdata.Value{Raw: "1", Origin: "sys.toml"}, entries["a"])
	assert.Equal(t, configdata.Value{Raw: "local", Origin: "local.toml"}, entries["shared"])
	assert.Equal(t, configdata.Value{Raw: "2", Origin: "local.toml"}, entries["b"])
}

func TestValidateCommandConfig_MapSharedAcrossAllAliasKeys(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "pairs", ConfigKey: "remote.pairs", IsMap: true},
			{Name: "tags", ConfigKey: "tags", IsMap: true},
		},
	}

	dest := configdata.New()

	err := validateMap(map[string]any{
		"remote": map[string]any{
			"pairs": map[string]any{"shared": "low", "onlyLow": "1"},
		},
		"tags": map[string]any{"b": "2"},
	}, cmd, dest, "low.toml")
	assert.NoError(t, err)

	err = validateMap(map[string]any{
		"remote": map[string]any{
			"pairs": map[string]any{"shared": "high", "onlyHigh": "2"},
		},
	}, cmd, dest, "high.toml")
	assert.NoError(t, err)

	for _, aliasKey := range []string{"remote.pairs", "pairs"} {
		entries := dest.Map(aliasKey)

		assertx.Len(t, entries, 3, aliasKey)
		assert.Equal(t, configdata.Value{Raw: "1", Origin: "low.toml"}, entries["onlyLow"], aliasKey)
		assert.Equal(t, configdata.Value{Raw: "high", Origin: "high.toml"}, entries["shared"], aliasKey)
		assert.Equal(t, configdata.Value{Raw: "2", Origin: "high.toml"}, entries["onlyHigh"], aliasKey)
	}

	tags := dest.Map("tags")

	assertx.Len(t, tags, 1)
	assert.Equal(t, configdata.Value{Raw: "2", Origin: "low.toml"}, tags["b"])
}

func TestValidateCommandConfig_FlatStringFormStoresEntries(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "tags", IsMap: true, Sep: ","}},
	}

	dest := configdata.New()

	err := validateMap(map[string]any{"tags": "a=1,b=2"}, cmd, dest, "app.toml")
	assert.NoError(t, err)

	entries := dest.Map("tags")

	assertx.Len(t, entries, 2)
	assert.Equal(t, configdata.Value{Raw: "1", Origin: "app.toml"}, entries["a"])
	assert.Equal(t, configdata.Value{Raw: "2", Origin: "app.toml"}, entries["b"])
}

func TestValidateCommandConfig_ListFormStoresEntries(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "tags", IsMap: true}},
	}

	dest := configdata.New()

	err := validateMap(map[string]any{"tags": []any{"a=1", "b=2"}}, cmd, dest, "app.toml")
	assert.NoError(t, err)

	entries := dest.Map("tags")

	assertx.Len(t, entries, 2)
	assert.Equal(t, configdata.Value{Raw: "1", Origin: "app.toml"}, entries["a"])
	assert.Equal(t, configdata.Value{Raw: "2", Origin: "app.toml"}, entries["b"])
}

func TestValidateCommandConfig_EmptyMapSectionStoresEmptyMap(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "tags", IsMap: true}},
	}

	dest := configdata.New()

	err := validateMap(map[string]any{"tags": map[string]any{}}, cmd, dest, "app.toml")

	// An empty map fails because it contributes nothing.
	assert.EqualError(t, err, "empty value for flag --tags")
	assert.Equal(t, []string{`config key "tags" in config file "app.toml"`}, errlines.Origins(err))
	assert.Equal(t, "a map merges with lower sources, so an empty map changes nothing", errlines.Note(err))
}

func TestValidateNamespaceConfig_MapFlagAtDottedConfigKey(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "insecure", ConfigKey: "remote.insecure"},
			{Name: "pairs", ConfigKey: "remote.pairs", IsMap: true},
		},
	}

	dest := configdata.New()

	err := validateMap(map[string]any{
		"remote": map[string]any{
			"insecure": true,
			"pairs":    map[string]any{"a": "1"},
		},
	}, cmd, dest, "remote.yaml")

	assert.NoError(t, err)

	scalarValue, hasScalar := dest.ScalarValue("remote.insecure")

	assert.True(t, hasScalar)
	assert.Equal(t, "true", scalarValue.Raw)

	entries := dest.Map("remote.pairs")

	assertx.Len(t, entries, 1)
	assert.Equal(t, configdata.Value{Raw: "1", Origin: "remote.yaml"}, entries["a"])
}

func TestValidateNamespaceConfig_NonMapFlagWithNestedValueStillErrors(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "tags", ConfigKey: "remote.tags", IsSlice: true, TargetType: reflect.TypeFor[[]string]()}},
	}

	dest := configdata.New()

	err := validateMap(map[string]any{
		"remote": map[string]any{
			"tags": map[string]any{"a": "1"},
		},
	}, cmd, dest, "remote.yaml")

	assert.Equal(t, `invalid string value for flag --tags`, err.Error())
	assert.Equal(t, "got a map", errlines.Note(err))

	assert.Equal(t, []string{`config key "remote.tags" in config file "remote.yaml"`}, errlines.Origins(err))

	assert.Equal(t, ``, errlines.Hint(err))
}

func TestValidateNamespaceConfig_UnknownNestedSectionRejected(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "host", ConfigKey: "db.host"}},
	}

	dest := configdata.New()

	err := validateMap(map[string]any{
		"db": map[string]any{
			"hots": map[string]any{"a": "1"},
		},
	}, cmd, dest, "config.toml")

	assert.Equal(t, `unknown section "hots" in namespace "db"`, err.Error())

	assert.Equal(t, []string{`config file "config.toml"`}, errlines.Origins(err))

	assert.Equal(t, `did you mean "host"?`, errlines.Hint(err))
}

func TestValidateNamespaceConfig_SubcommandScalarFlagReportsGotAMap(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		Subcommands: []*spec.Command{
			{
				Name:  "deploy",
				Flags: []*spec.Flag{{Name: "port", ConfigKey: "cache.port", TargetType: reflect.TypeFor[int]()}},
			},
		},
	}

	dest := configdata.New()

	err := validateMap(map[string]any{
		"deploy": map[string]any{
			"cache": map[string]any{
				"port": map[string]any{"http": 8080},
			},
		},
	}, root, dest, "app.toml")

	assert.Equal(t, `invalid integer value for flag --port`, err.Error())
	assert.Equal(t, "got a map", errlines.Note(err))

	assert.Equal(t, []string{`config key "deploy.cache.port" in config file "app.toml"`}, errlines.Origins(err))

	assert.Equal(t, ``, errlines.Hint(err))
}

func TestValidateCommandConfig_SubcommandNamespaceErrorLabel(t *testing.T) {
	t.Parallel()

	root := &spec.Command{
		Name: "app",
		Subcommands: []*spec.Command{
			{
				Name:  "deploy",
				Flags: []*spec.Flag{{Name: "port", ConfigKey: "cache.port", TargetType: reflect.TypeFor[int]()}},
			},
		},
	}

	dest := configdata.New()

	err := validateMap(map[string]any{
		"deploy": map[string]any{
			"cache": map[string]any{"bogus": "1"},
		},
	}, root, dest, "app.toml")

	assert.Error(t, err)
	assert.Equal(t, `unknown key "bogus" in namespace "deploy.cache"`, err.Error())
	assert.Equal(t, []string{`config file "app.toml"`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestValidateCommandConfig_ExcludedMapSectionRejected(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "tags", ConfigKey: "-", IsMap: true}},
	}

	dest := configdata.New()

	err := validateMap(map[string]any{"tags": map[string]any{"a": "1"}}, cmd, dest, "app.toml")

	assert.Error(t, err)
	assert.Equal(t, `key "tags" is excluded from config files in command "app"`, err.Error())
	assert.Equal(t, []string{`config file "app.toml"`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assert.False(t, dest.HasKey("tags"))
}

func TestValidateCommandConfig_ArrayFormSplitsPerElement(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "tags", IsMap: true, Sep: ";"}},
	}

	dest := configdata.New()

	err := validateMap(map[string]any{"tags": []any{"a=1", "b=2"}}, cmd, dest, "app.toml")

	assert.NoError(t, err)

	entries := dest.Map("tags")

	assertx.Len(t, entries, 2)
	assert.Equal(t, configdata.Value{Raw: "1", Origin: "app.toml"}, entries["a"])
	assert.Equal(t, configdata.Value{Raw: "2", Origin: "app.toml"}, entries["b"])
}

func TestValidateDocument_ScalarStoresOrigin(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "host"}},
	}

	dest := configdata.New()
	err := validateDocumentMap(map[string]any{"host": "doc.example.com"}, cmd, dest, "embedded defaults", "")

	assert.NoError(t, err)

	value, exists := dest.ScalarValue("host")

	assert.True(t, exists)
	assert.Equal(t, configdata.Value{Raw: "doc.example.com", Origin: "embedded defaults", Document: true}, value)
}

func TestValidateDocument_StringMapSectionStoresOrigin(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "headers", IsMap: true}},
	}

	dest := configdata.New()
	err := validateDocumentMap(map[string]any{"headers": map[string]string{"Region": "eu"}}, cmd, dest, "taskrc", "")

	assert.NoError(t, err)

	entries := dest.Map("headers")

	assertx.Len(t, entries, 1)
	assert.Equal(t, configdata.Value{Raw: "eu", Origin: "taskrc", Document: true}, entries["Region"])
}

func TestValidateDocument_UnknownKeyAttributesOrigin(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "host"}},
	}

	err := validateDocumentMap(map[string]any{"hots": "x"}, cmd, configdata.New(), "taskrc", "")

	assert.Error(t, err)
	assert.Equal(t, `unknown key "hots" in command "app"`, err.Error())
	assert.Equal(t, []string{`set by taskrc`}, errlines.Origins(err))
	assert.Equal(t, `did you mean "host"?`, errlines.Hint(err))
}

func TestValidateDocument_ScopedOriginNamesLabelAndScope(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "host"}},
	}

	err := validateDocumentMap(map[string]any{"hots": "x"}, cmd, configdata.New(), "profiles.yaml", "dev")

	assert.Error(t, err)
	assert.Equal(t, `unknown key "hots" in command "app"`, err.Error())
	assert.Equal(t, []string{`set by profiles.yaml › dev`}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `did you mean "host"?`, errlines.Hint(err))
}

func TestValidateDocument_EmptyOriginHasNoOriginLine(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "host"}},
	}

	err := validateDocumentMap(map[string]any{"hots": "x"}, cmd, configdata.New(), "", "dev")

	assert.Error(t, err)
	assert.Equal(t, `unknown key "hots" in command "app"`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, `did you mean "host"?`, errlines.Hint(err))
}

func TestValidateDocument_StoresOriginAndScope(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "host"}, {Name: "headers", IsMap: true}},
	}

	dest := configdata.New()
	err := validateDocumentMap(map[string]any{
		"host":    "doc.example.com",
		"headers": map[string]any{"Region": "eu"},
	}, cmd, dest, "pipeline.yaml", "jobs/deploy")

	assert.NoError(t, err)

	scalar, exists := dest.ScalarValue("host")

	assert.True(t, exists)
	assert.Equal(t, configdata.Value{Raw: "doc.example.com", Origin: "pipeline.yaml", Scope: "jobs/deploy", Document: true}, scalar)
	assert.Equal(t, "pipeline.yaml › jobs/deploy", scalar.SourceDetail())
	assert.Equal(t, configdata.Value{Raw: "eu", Origin: "pipeline.yaml", Scope: "jobs/deploy", Document: true}, dest.Map("headers")["Region"])
}

func TestValidateDocument_EmptyOriginIgnoresScope(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "host"}},
	}

	dest := configdata.New()
	err := validateDocumentMap(map[string]any{"host": "localhost"}, cmd, dest, "", "jobs/deploy")

	assert.NoError(t, err)

	value, exists := dest.ScalarValue("host")

	assert.True(t, exists)
	assert.Equal(t, configdata.Value{Raw: "localhost", Document: true}, value)
}

func TestHandleNestedSection_ScalarFlagReportsGotAMap(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "port", TargetType: reflect.TypeFor[int]()}},
	}

	dest := configdata.New()
	err := validateMap(map[string]any{"port": map[string]any{"http": 8080}}, cmd, dest, "taskrc")

	assert.Error(t, err)
	assert.Equal(t, `invalid integer value for flag --port`, err.Error())
	assert.Equal(t, "got a map", errlines.Note(err))
	assert.Equal(t, []string{`config key "port" in config file "taskrc"`}, errlines.Origins(err))
	assert.Equal(t, ``, errlines.Hint(err))
}

func TestValidateCommandConfig_OtherSpellingsRejected(t *testing.T) {
	t.Parallel()

	messages := map[string]string{
		"dry_run": `unknown key "dry_run" in command "app"`,
		"dryRun":  `unknown key "dryRun" in command "app"`,
		"Dry-Run": `unknown key "Dry-Run" in command "app"`,
		"n":       `unknown key "n" in command "app"`,
	}

	for key, message := range messages {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			cmd := &spec.Command{
				Name:  "app",
				Flags: []*spec.Flag{{Name: "dry-run", Aliases: []string{"n"}}},
			}

			dest := configdata.New()
			err := validateMap(map[string]any{key: "true"}, cmd, dest, "config.yaml")

			assert.Equal(t, message, err.Error())
		})
	}
}

func TestValidateCommandConfig_FlagNameBinds(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "dry-run"}},
	}

	dest := configdata.New()
	err := validateMap(map[string]any{"dry-run": "true"}, cmd, dest, "config.yaml")

	assert.NoError(t, err)

	value, exists := dest.ScalarValue("dry-run")

	assert.True(t, exists)
	assert.Equal(t, configdata.Value{Raw: "true", Origin: "config.yaml"}, value)
}

// With every other spelling rejected, the first error for a document with
// several bad keys must not depend on map iteration order.
func TestValidateCommandConfig_FirstErrorIsStable(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "dry-run"}},
	}

	for range 50 {
		dest := configdata.New()
		err := validateMap(map[string]any{"dry-run": "true", "dry_run": "false", "dryRun": "x"}, cmd, dest, "config.yaml")

		assert.Equal(t, `unknown key "dryRun" in command "app"`, err.Error())

		assert.Equal(t, []string{`config file "config.yaml"`}, errlines.Origins(err))

		assert.Equal(t, `did you mean "dry-run"?`, errlines.Hint(err))
	}
}

func TestValidateCommandConfig_SubcommandAliasSectionRejected(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "app",
		Subcommands: []*spec.Command{{
			Name:    "deploy",
			Aliases: []string{"d"},
			Flags:   []*spec.Flag{{Name: "region"}},
		}},
	}

	dest := configdata.New()
	err := validateMap(map[string]any{"d": map[string]any{"region": "eu"}}, cmd, dest, "config.yaml")

	assert.Equal(t, `unknown section "d" in command "app"`, err.Error())

	assert.Equal(t, []string{`config file "config.yaml"`}, errlines.Origins(err))

	assert.Equal(t, ``, errlines.Hint(err))
}

func TestValidateCommandConfig_SubcommandSectionOtherSpellingRejected(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "app",
		Subcommands: []*spec.Command{{
			Name:  "deploy-app",
			Flags: []*spec.Flag{{Name: "region"}},
		}},
	}

	dest := configdata.New()
	err := validateMap(map[string]any{"deploy_app": map[string]any{"region": "eu"}}, cmd, dest, "config.yaml")

	assert.Equal(t, `unknown section "deploy_app" in command "app"`, err.Error())

	assert.Equal(t, []string{`config file "config.yaml"`}, errlines.Origins(err))

	assert.Equal(t, `did you mean "deploy-app"?`, errlines.Hint(err))
}

func TestValidateNamespaceConfig_RootFlagNameRejectedInSection(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "host", ConfigKey: "db.host"}, {Name: "port"}},
	}

	dest := configdata.New()
	err := validateMap(map[string]any{"db": map[string]any{"host": "h", "port": 99}}, cmd, dest, "config.toml")

	assert.Equal(t, `unknown key "port" in namespace "db"`, err.Error())

	assert.Equal(t, []string{`config file "config.toml"`}, errlines.Origins(err))

	assert.Equal(t, `did you mean "host"?`, errlines.Hint(err))
}

func TestValidateNamespaceConfig_ExcludedRootFlagReportedUnknown(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "host", ConfigKey: "db.host"}, {Name: "port", ConfigKey: "-"}},
	}

	dest := configdata.New()
	err := validateMap(map[string]any{"db": map[string]any{"port": 99}}, cmd, dest, "config.toml")

	assert.Equal(t, `unknown key "port" in namespace "db"`, err.Error())

	assert.Equal(t, []string{`config file "config.toml"`}, errlines.Origins(err))

	assert.Equal(t, `did you mean "host"?`, errlines.Hint(err))
}

func TestValidateNamespaceConfig_SuggestsKeyInSection(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "host", ConfigKey: "db.host"}},
	}

	dest := configdata.New()
	err := validateMap(map[string]any{"db": map[string]any{"hots": "h"}}, cmd, dest, "config.toml")

	assert.Equal(t, `unknown key "hots" in namespace "db"`, err.Error())

	assert.Equal(t, []string{`config file "config.toml"`}, errlines.Origins(err))

	assert.Equal(t, `did you mean "host"?`, errlines.Hint(err))
}

func TestValidateCommandConfig_DottedTagOnlyMatchesNestedSections(t *testing.T) {
	t.Parallel()

	messages := map[string]string{
		"db.host": `unknown key "db.host" in command "app"`,
		"dbhost":  `unknown key "dbhost" in command "app"`,
		"host":    `unknown key "host" in command "app"`,
	}

	for key, message := range messages {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			cmd := &spec.Command{
				Name:  "app",
				Flags: []*spec.Flag{{Name: "host", ConfigKey: "db.host"}},
			}

			dest := configdata.New()
			err := validateMap(map[string]any{key: "x"}, cmd, dest, "config.toml")

			assert.Equal(t, message, err.Error())
		})
	}
}

func TestValidateCommandConfig_DottedTagBindsAsNestedSections(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "host", ConfigKey: "db.host"}},
	}

	dest := configdata.New()
	err := validateMap(map[string]any{"db": map[string]any{"host": "h"}}, cmd, dest, "config.toml")

	assert.NoError(t, err)

	value, exists := dest.ScalarValue("db.host")

	assert.True(t, exists)
	assert.Equal(t, configdata.Value{Raw: "h", Origin: "config.toml"}, value)
}

func TestValidateCommandConfig_ConfigTagReplacesFlagName(t *testing.T) {
	t.Parallel()

	messages := map[string]string{
		"api-endpoint": `unknown key "api-endpoint" in command "app"`,
		"Endpoint":     `unknown key "Endpoint" in command "app"`,
	}

	for key, message := range messages {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			cmd := &spec.Command{
				Name:  "app",
				Flags: []*spec.Flag{{Name: "api-endpoint", ConfigKey: "endpoint"}},
			}

			dest := configdata.New()
			err := validateMap(map[string]any{key: "x"}, cmd, dest, "config.toml")

			assert.Equal(t, message, err.Error())
		})
	}
}

func TestValidateCommandConfig_ConfigTagBinds(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "api-endpoint", ConfigKey: "endpoint"}},
	}

	dest := configdata.New()
	err := validateMap(map[string]any{"endpoint": "x"}, cmd, dest, "config.toml")

	assert.NoError(t, err)

	value, exists := dest.ScalarValue("endpoint")

	assert.True(t, exists)
	assert.Equal(t, configdata.Value{Raw: "x", Origin: "config.toml"}, value)
}

func featureMapCommand(keyCase spec.KeyCase) *spec.Command {
	featureFlag := &spec.Flag{Name: "feature-gates", ConfigKey: "experiments", IsMap: true}

	return &spec.Command{
		Name:           "app",
		Flags:          []*spec.Flag{featureFlag},
		FeatureFlag:    featureFlag,
		FeatureFields:  []*spec.FeatureField{{Name: "gentle-force"}},
		ConfigSettings: spec.ConfigSettings{KeyCase: keyCase},
	}
}

func TestValidateCommandConfig_FeatureKeyOtherSpellingRejected(t *testing.T) {
	t.Parallel()

	documents := map[string]any{
		"nested map": map[string]any{"gentle_force": true},
		"flat list":  []any{"gentle_force=true"},
		"flat text":  "gentle_force=true",
	}

	for name, section := range documents {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dest := configdata.New()
			err := validateMap(map[string]any{"experiments": section}, featureMapCommand(spec.KeyCaseKebab), dest, "config.yaml")

			assert.Equal(t, `unknown key "gentle_force" in section "experiments"`, err.Error())

			assert.Equal(t, []string{`config file "config.yaml"`}, errlines.Origins(err))

			assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
		})
	}
}

func TestValidateCommandConfig_UnknownFeatureRejected(t *testing.T) {
	t.Parallel()

	documents := map[string]any{
		"nested map": map[string]any{"gntle-force": true},
		"flat list":  []any{"gntle-force=true"},
		"flat text":  "gntle-force=true",
	}

	for name, section := range documents {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			document := map[string]any{"experiments": section}
			dest := configdata.New()

			err := validateMap(document, featureMapCommand(spec.KeyCaseKebab), dest, "config.yaml")

			assert.Error(t, err)
			assertx.ErrorAs[*configError](t, err)
			assert.Equal(t, `unknown feature "gntle-force" in section "experiments"`, err.Error())
			assert.Equal(t, []string{`config file "config.yaml"`}, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, `did you mean "gentle-force"?`, errlines.Hint(err))
		})
	}

	t.Run("hint follows the key case", func(t *testing.T) {
		t.Parallel()

		document := map[string]any{"experiments": map[string]any{"gntle_force": true}}

		err := validateMap(document, featureMapCommand(spec.KeyCaseSnake), configdata.New(), "config.yaml")

		assert.Error(t, err)
		assertx.ErrorAs[*configError](t, err)
		assert.Equal(t, `unknown feature "gntle_force" in section "experiments"`, err.Error())
		assert.Equal(t, []string{`config file "config.yaml"`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `did you mean "gentle_force"?`, errlines.Hint(err))
	})

	t.Run("no near match has no hint", func(t *testing.T) {
		t.Parallel()

		document := map[string]any{"experiments": map[string]any{"zzzzzzzz": true}}

		err := validateMap(document, featureMapCommand(spec.KeyCaseKebab), configdata.New(), "config.yaml")

		assert.Error(t, err)
		assertx.ErrorAs[*configError](t, err)
		assert.Equal(t, `unknown feature "zzzzzzzz" in section "experiments"`, err.Error())
		assert.Equal(t, []string{`config file "config.yaml"`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("hint compares the kebab form of the key", func(t *testing.T) {
		t.Parallel()

		cmd := featureMapCommand(spec.KeyCaseSnake)
		cmd.FeatureFields = []*spec.FeatureField{{Name: "use-new-api"}}

		document := map[string]any{"experiments": map[string]any{"use_nw_ap": true}}

		err := validateMap(document, cmd, configdata.New(), "config.yaml")

		assert.Error(t, err)
		assertx.ErrorAs[*configError](t, err)
		assert.Equal(t, `unknown feature "use_nw_ap" in section "experiments"`, err.Error())
		assert.Equal(t, []string{`config file "config.yaml"`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `did you mean "use_new_api"?`, errlines.Hint(err))
	})
}

func TestValidateCommandConfig_FeatureKeyExactNameBinds(t *testing.T) {
	t.Parallel()

	dest := configdata.New()
	err := validateMap(map[string]any{"experiments": map[string]any{"gentle-force": true}}, featureMapCommand(spec.KeyCaseKebab), dest, "config.yaml")

	assert.NoError(t, err)

	entries := dest.Map("experiments")

	assert.Equal(t, map[string]configdata.Value{"gentle-force": {Raw: "true", Origin: "config.yaml"}}, entries)
}

func TestValidateCommandConfig_KeyCaseSpellsDerivedKeys(t *testing.T) {
	t.Parallel()

	cases := map[spec.KeyCase]map[string]any{
		spec.KeyCaseKebab: {"dry-run": "true", "deploy-app": map[string]any{"max-retries": "3"}},
		spec.KeyCaseSnake: {"dry_run": "true", "deploy_app": map[string]any{"max_retries": "3"}},
		spec.KeyCaseCamel: {"dryRun": "true", "deployApp": map[string]any{"maxRetries": "3"}},
	}

	for keyCase, document := range cases {
		t.Run(keyCase.Apply("key-case"), func(t *testing.T) {
			t.Parallel()

			cmd := &spec.Command{
				Name:  "app",
				Flags: []*spec.Flag{{Name: "dry-run"}},
				Subcommands: []*spec.Command{{
					Name:  "deploy-app",
					Flags: []*spec.Flag{{Name: "max-retries"}},
				}},
				ConfigSettings: spec.ConfigSettings{KeyCase: keyCase},
			}

			dest := configdata.New()
			err := validateMap(document, cmd, dest, "config.yaml")

			assert.NoError(t, err)

			dryRun, dryRunExists := dest.ScalarValue("dry-run")
			retries, retriesExists := dest.ScalarValue("deploy-app.max-retries")

			assert.True(t, dryRunExists)
			assert.Equal(t, configdata.Value{Raw: "true", Origin: "config.yaml"}, dryRun)
			assert.True(t, retriesExists)
			assert.Equal(t, configdata.Value{Raw: "3", Origin: "config.yaml"}, retries)
		})
	}
}

func TestValidateCommandConfig_KeyCaseRejectsOtherCasings(t *testing.T) {
	t.Parallel()

	messages := map[string]string{
		"dry-run": `unknown key "dry-run" in command "app"`,
		"dryRun":  `unknown key "dryRun" in command "app"`,
	}

	for key, message := range messages {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			cmd := &spec.Command{
				Name:           "app",
				Flags:          []*spec.Flag{{Name: "dry-run"}},
				ConfigSettings: spec.ConfigSettings{KeyCase: spec.KeyCaseSnake},
			}

			dest := configdata.New()
			err := validateMap(map[string]any{key: "true"}, cmd, dest, "config.yaml")

			assert.Equal(t, message, err.Error())
		})
	}
}

func TestValidateCommandConfig_KeyCaseLeavesConfigTagAsWritten(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:           "app",
		Flags:          []*spec.Flag{{Name: "api-endpoint", ConfigKey: "api-url"}},
		ConfigSettings: spec.ConfigSettings{KeyCase: spec.KeyCaseSnake},
	}

	dest := configdata.New()
	errTag := validateMap(map[string]any{"api-url": "x"}, cmd, dest, "config.yaml")
	errCased := validateMap(map[string]any{"api_url": "x"}, cmd, dest, "config.yaml")

	assert.NoError(t, errTag)
	assert.Equal(t, `unknown key "api_url" in command "app"`, errCased.Error())
	assert.Equal(t, []string{`config file "config.yaml"`}, errlines.Origins(errCased))
	assert.Equal(t, `did you mean "api-url"?`, errlines.Hint(errCased))
}

func TestValidateCommandConfig_KeyCaseSpellsFeatureKeys(t *testing.T) {
	t.Parallel()

	dest := configdata.New()
	err := validateMap(map[string]any{"experiments": map[string]any{"gentle_force": true}}, featureMapCommand(spec.KeyCaseSnake), dest, "config.yaml")

	assert.NoError(t, err)

	entries := dest.Map("experiments")

	assert.Equal(t, map[string]configdata.Value{"gentle-force": {Raw: "true", Origin: "config.yaml"}}, entries)
}

func TestValidateCommandConfig_KeyCaseRejectsKebabFeatureKey(t *testing.T) {
	t.Parallel()

	dest := configdata.New()
	err := validateMap(map[string]any{"experiments": map[string]any{"gentle-force": true}}, featureMapCommand(spec.KeyCaseCamel), dest, "config.yaml")

	assert.Equal(t, `unknown key "gentle-force" in section "experiments"`, err.Error())

	assert.Equal(t, []string{`config file "config.yaml"`}, errlines.Origins(err))

	assert.Equal(t, `did you mean "gentleForce"?`, errlines.Hint(err))
}

// object converts a test document written as Go values to the decoder's
// typed tree. Strings, bools, ints, nil, nested maps, and lists convert.
func object(document map[string]any) *decoder.Object {
	result := decoder.NewObject()

	for _, key := range slices.Sorted(maps.Keys(document)) {
		result.Set(key).Value(objectValue(document[key]))
	}

	return result
}

func objectValue(value any) decoder.Value {
	switch typed := value.(type) {
	case nil:
		return decoder.Null()
	case string:
		return decoder.String(typed)
	case bool:
		return decoder.Bool(typed)
	case int:
		return decoder.Int(typed)
	case []any:
		items := make([]decoder.Value, len(typed))
		for i, item := range typed {
			items[i] = objectValue(item)
		}

		return decoder.List(items...)
	case map[string]any:
		return decoder.ObjectValue(object(typed))
	case map[string]string:
		nested := decoder.NewObject()

		for _, key := range slices.Sorted(maps.Keys(typed)) {
			nested.Set(key).String(typed[key])
		}

		return decoder.ObjectValue(nested)
	default:
		panic(fmt.Sprintf("unsupported test value %T", value))
	}
}

func validateMap(document map[string]any, cmd *spec.Command, dest *configdata.Data, origin string) error {
	return validateCommandConfig(object(document), cmd, dest, origin)
}

func validateDocumentMap(document map[string]any, cmd *spec.Command, dest *configdata.Data, origin, scope string) error {
	return ValidateDocument(object(document), cmd, dest, origin, scope)
}

func at(line, column int) decoder.Pos {
	return decoder.Pos{Line: line, Column: column}
}

func TestValidateCommandConfig_EntriesAreVisitedInDeclarationOrder(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{Name: "app", Flags: []*spec.Flag{{Name: "port"}}}

	document := decoder.NewObject()
	document.At(at(1, 1)).Set("zeta").At(at(1, 7)).String("1")
	document.At(at(2, 1)).Set("alpha").At(at(2, 8)).String("2")

	err := validateCommandConfig(document, cmd, configdata.New(), "app.yaml")

	assert.Equal(t, `unknown key "zeta" in command "app"`, err.Error())
	assert.Equal(t, []string{`config file "app.yaml", line 1, column 1`}, errlines.Origins(err))
}

func TestValidateCommandConfig_NilObjectIsEmpty(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{Name: "app", Flags: []*spec.Flag{{Name: "port"}}}
	dest := configdata.New()

	assert.NoError(t, validateCommandConfig(nil, cmd, dest, "app.yaml"))
	assert.False(t, dest.HasKey("port"))
}

func TestValidateCommandConfig_StoredValuesCarryTheirPositions(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{Name: "app", Flags: []*spec.Flag{{Name: "port"}, {Name: "tags", IsSlice: true}, {Name: "host"}}}
	dest := configdata.New()

	document := decoder.NewObject()
	document.At(at(1, 1)).Set("port").At(at(1, 7)).String("80")
	document.At(at(2, 1)).Set("tags").At(at(2, 7)).List(decoder.String("a").At(at(2, 8)))
	document.At(at(3, 1)).Set("host").String("h")

	assert.NoError(t, validateCommandConfig(document, cmd, dest, "app.yaml"))

	port, _ := dest.ScalarValue("port")
	assert.Equal(t, configdata.Value{Raw: "80", Origin: "app.yaml", Line: 1, Column: 7, KeyLine: 1, KeyColumn: 1}, port)

	tags, _ := dest.ScalarValue("tags")
	assert.Equal(t, configdata.Value{List: true, Items: []string{"a"}, Origin: "app.yaml", Line: 2, Column: 7, KeyLine: 2, KeyColumn: 1}, tags)

	host, _ := dest.ScalarValue("host")
	assert.Equal(t, configdata.Value{Raw: "h", Origin: "app.yaml", Line: 3, Column: 1, KeyLine: 3, KeyColumn: 1}, host)
}

func TestValidateCommandConfig_ErrorPositions(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "port"}, {Name: "tags", IsSlice: true}, {Name: "token", ConfigKey: "-"}},
		Subcommands: []*spec.Command{
			{Name: "deploy", Flags: []*spec.Flag{{Name: "replicas"}}},
		},
	}

	assertError := func(t *testing.T, err error, message, note, origin string) {
		t.Helper()

		assert.Equal(t, message, err.Error())
		assert.Equal(t, note, errlines.Note(err))
		assert.Equal(t, []string{origin}, errlines.Origins(err))
	}

	t.Run("an unknown key names the key", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		document.At(at(4, 3)).Set("bogus").At(at(4, 11)).String("x")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.yaml")

		assertError(t, err, `unknown key "bogus" in command "app"`, "", `config file "app.yaml", line 4, column 3`)
	})

	t.Run("an excluded key names the key", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		document.At(at(2, 1)).Set("token").At(at(2, 8)).String("x")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.yaml")

		assertError(t, err, `key "token" is excluded from config files in command "app"`, "", `config file "app.yaml", line 2, column 1`)
	})

	t.Run("a shape error names the value", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		document.At(at(3, 1)).Set("port").At(at(3, 7)).List(decoder.String("1"))

		err := validateCommandConfig(document, cmd, configdata.New(), "app.yaml")

		assertError(t, err, `invalid type value for flag --port`, "got a list", `config key "port" in config file "app.yaml", line 3, column 7`)
	})

	t.Run("a shape error falls back to the key when the value has no position", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		document.At(at(3, 1)).Set("port").List(decoder.String("1"))

		err := validateCommandConfig(document, cmd, configdata.New(), "app.yaml")

		assertError(t, err, `invalid type value for flag --port`, "got a list", `config key "port" in config file "app.yaml", line 3, column 1`)
	})

	t.Run("a null item names the item", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		document.At(at(5, 1)).Set("tags").At(at(5, 7)).List(decoder.String("a").At(at(5, 8)), decoder.Null().At(at(5, 13)))

		err := validateCommandConfig(document, cmd, configdata.New(), "app.yaml")

		assertError(t, err, `invalid type value for flag --tags`, "item 2 is null", `config key "tags" in config file "app.yaml", line 5, column 13`)
	})

	t.Run("an item without a position falls back to the list", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		document.At(at(5, 1)).Set("tags").At(at(5, 7)).List(decoder.Null())

		err := validateCommandConfig(document, cmd, configdata.New(), "app.yaml")

		assertError(t, err, `invalid type value for flag --tags`, "item 1 is null", `config key "tags" in config file "app.yaml", line 5, column 7`)
	})

	t.Run("a section shape error names the value", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		document.At(at(6, 1)).Set("deploy").At(at(6, 9)).String("fast")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.yaml")

		assertError(t, err, `subcommand "deploy" takes a section, but got a single value`, "", `config key "deploy" in config file "app.yaml", line 6, column 9`)
	})

	t.Run("a nested key reports its own line", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		document.At(at(1, 1)).Set("deploy").At(at(2, 3)).Object(decoder.NewObject())
		document.Section("deploy").At(at(2, 3)).Set("bogus").At(at(2, 10)).String("x")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.yaml")

		assertError(t, err, `unknown key "bogus" in command "deploy"`, "", `config file "app.yaml", line 2, column 3`)
	})

	t.Run("no position names the file only", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		document.Set("bogus").String("x")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.yaml")

		assertError(t, err, `unknown key "bogus" in command "app"`, "", `config file "app.yaml"`)
	})

	t.Run("a line without a column", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		document.At(at(9, 0)).Set("bogus").String("x")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.yaml")

		assertError(t, err, `unknown key "bogus" in command "app"`, "", `config file "app.yaml", line 9`)
	})
}

func TestValidateDocument_EntriesCarryNoPositions(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{Name: "app", Flags: []*spec.Flag{{Name: "host"}}}
	dest := configdata.New()

	assert.NoError(t, validateDocumentMap(map[string]any{"host": "doc.example.com"}, cmd, dest, "embedded defaults", ""))

	host, _ := dest.ScalarValue("host")
	assert.Equal(t, configdata.Value{Raw: "doc.example.com", Origin: "embedded defaults", Document: true}, host)

	err := validateDocumentMap(map[string]any{"hots": "x"}, cmd, dest, "embedded defaults", "")

	assert.Equal(t, []string{"set by embedded defaults"}, errlines.Origins(err))
}

func TestValidateCommandConfig_RepeatedKeys(t *testing.T) {
	t.Parallel()

	namespaced := &spec.Flag{Name: "host", ConfigKey: "db.host"}
	mapFlag := &spec.Flag{Name: "tags", IsMap: true}

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "port"}, mapFlag, namespaced},
		Subcommands: []*spec.Command{
			{Name: "deploy", Flags: []*spec.Flag{{Name: "replicas"}}},
		},
	}

	assertRepeatedKey := func(t *testing.T, err error, message, origin, note string) {
		t.Helper()

		assert.Equal(t, message, err.Error())
		assert.Equal(t, []string{origin}, errlines.Origins(err))
		assert.Equal(t, note, errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	}

	t.Run("at the root", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		document.At(at(1, 1)).Set("port").String("1")
		document.At(at(2, 1)).Set("port").String("2")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertRepeatedKey(t, err, `duplicate key "port"`, `config file "app.conf", line 2, column 1`, "first declared at line 1, column 1")
	})

	t.Run("in a subcommand section", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		deploy := document.At(at(1, 1)).Section("deploy")
		deploy.At(at(2, 3)).Set("replicas").String("1")
		deploy.At(at(3, 3)).Set("replicas").String("2")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertRepeatedKey(t, err, `duplicate key "deploy.replicas"`, `config file "app.conf", line 3, column 3`, "first declared at line 2, column 3")
	})

	t.Run("in a namespace section", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		db := document.At(at(1, 1)).Section("db")
		db.At(at(2, 3)).Set("host").String("a")
		db.At(at(3, 3)).Set("host").String("b")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertRepeatedKey(t, err, `duplicate key "db.host"`, `config file "app.conf", line 3, column 3`, "first declared at line 2, column 3")
	})

	t.Run("in a map flag section", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		tags := document.At(at(1, 1)).Section("tags")
		tags.At(at(2, 3)).Set("a").String("1")
		tags.At(at(3, 3)).Set("a").String("2")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertRepeatedKey(t, err, `duplicate key "tags.a"`, `config file "app.conf", line 3, column 3`, "first declared at line 2, column 3")
	})

	t.Run("a key declared again as a section", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		document.At(at(1, 1)).Set("port").String("1")
		document.At(at(2, 1)).Section("port")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertRepeatedKey(t, err, `duplicate key "port"`, `config file "app.conf", line 2, column 1`, "first declared at line 1, column 1")
	})

	t.Run("without positions the origin names the file and there is no note", func(t *testing.T) {
		t.Parallel()

		document := decoder.NewObject()
		document.Set("port").String("1")
		document.Set("port").String("2")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertRepeatedKey(t, err, `duplicate key "port"`, `config file "app.conf"`, "")
	})
}

// A hand-built spec without a target type skips the text-value check: the nil
// guard in spec.FlagValueType returns no type, so no value fails type checks and
// nothing panics.
func TestValidateCommandConfig_NilTargetTypeSkipsTheTextCheck(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name:  "app",
		Flags: []*spec.Flag{{Name: "port"}, {Name: "tags", IsSlice: true}, {Name: "labels", IsMap: true}},
	}

	document := decoder.NewObject()
	document.At(at(1, 1)).Set("port").At(at(1, 7)).Int(8080)
	document.At(at(2, 1)).Set("tags").At(at(2, 7)).Bool(true)
	labels := document.At(at(3, 1)).Section("labels")
	labels.At(at(3, 3)).Set("a").Int(1)

	dest := configdata.New()

	assert.NoError(t, validateCommandConfig(document, cmd, dest, "app.conf"))

	port, _ := dest.ScalarValue("port")
	assert.Equal(t, "8080", port.Raw)

	tags, _ := dest.ScalarValue("tags")
	assert.Equal(t, "true", tags.Raw)

	entries := dest.Map("labels")
	assert.Equal(t, "1", entries["a"].Raw)
}

func TestStoreMapEntries(t *testing.T) {
	t.Parallel()

	mapCmd := func() *spec.Command {
		flag := &spec.Flag{Name: "labels", IsMap: true, Sep: ",", TargetType: reflect.TypeFor[map[string]string]()}

		return &spec.Command{Name: "app", Flags: []*spec.Flag{flag}}
	}

	assertStoreError := func(t *testing.T, err error, message, origin, note string) {
		t.Helper()

		assert.EqualError(t, err, message)
		assert.Equal(t, []string{origin}, errlines.Origins(err))
		assert.Equal(t, note, errlines.Note(err))

		assertx.ErrorAs[*configError](t, err)
	}

	t.Run("separated string", func(t *testing.T) {
		t.Parallel()

		cmd := mapCmd()
		document := decoder.NewObject()
		document.At(at(2, 1)).Set("labels").At(at(2, 9)).String("a=1, b=2")

		dest := configdata.New()

		err := validateCommandConfig(document, cmd, dest, "app.conf")

		assert.NoError(t, err)

		entries := dest.Map("labels")

		got := make(map[string]string, len(entries))
		for key, entry := range entries {
			got[key] = entry.Raw
		}

		assert.Equal(t, map[string]string{"a": "1", "b": "2"}, got)
		assertx.NotMapContainsKey(t, entries, "")
	})

	t.Run("empty string at the value", func(t *testing.T) {
		t.Parallel()

		cmd := mapCmd()
		document := decoder.NewObject()
		document.At(at(2, 1)).Set("labels").At(at(2, 9)).String("")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertStoreError(t, err, "empty value for flag --labels", `config key "labels" in config file "app.conf", line 2, column 9`, "")
	})

	t.Run("trailing item at the value", func(t *testing.T) {
		t.Parallel()

		cmd := mapCmd()
		document := decoder.NewObject()
		document.At(at(2, 1)).Set("labels").At(at(2, 9)).String("a=1,")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertStoreError(t, err, `empty item in "a=1," for flag --labels`, `config key "labels" in config file "app.conf", line 2, column 9`, "")
	})

	t.Run("value without a position falls back to the key", func(t *testing.T) {
		t.Parallel()

		cmd := mapCmd()
		document := decoder.NewObject()
		document.At(at(2, 1)).Set("labels").String("x")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertStoreError(t, err, `invalid key-value pair "x" for flag --labels`, `config key "labels" in config file "app.conf", line 2, column 1`, "expected KEY=VALUE")
	})

	t.Run("list item is one pair", func(t *testing.T) {
		t.Parallel()

		cmd := mapCmd()
		document := decoder.NewObject()
		document.At(at(1, 1)).Set("labels").At(at(1, 9)).List(decoder.String("a=1,,x").At(at(1, 10)))

		dest := configdata.New()

		err := validateCommandConfig(document, cmd, dest, "app.conf")

		assert.NoError(t, err)

		entries := dest.Map("labels")

		got := make(map[string]string, len(entries))
		for key, entry := range entries {
			got[key] = entry.Raw
		}

		// An item is one pair, never re-split: "a=1,,x" is key a, value "1,,x".
		assert.Equal(t, map[string]string{"a": "1,,x"}, got)
		assertx.NotMapContainsKey(t, entries, "")
	})

	t.Run("empty list item at the item", func(t *testing.T) {
		t.Parallel()

		cmd := mapCmd()
		document := decoder.NewObject()
		document.At(at(1, 1)).Set("labels").At(at(1, 9)).List(decoder.String("a=1").At(at(1, 10)), decoder.String("").At(at(1, 17)))

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertStoreError(t, err, "invalid key-value pair for flag --labels", `config key "labels" in config file "app.conf", line 1, column 17`, "item 2 is empty")
	})

	t.Run("bad list item at the item", func(t *testing.T) {
		t.Parallel()

		cmd := mapCmd()
		document := decoder.NewObject()
		document.At(at(1, 1)).Set("labels").At(at(1, 9)).List(decoder.String("a=1").At(at(1, 10)), decoder.String("x").At(at(1, 17)))

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertStoreError(t, err, `invalid key-value pair "x" for flag --labels`, `config key "labels" in config file "app.conf", line 1, column 17`, "expected KEY=VALUE")
	})

	t.Run("nested map", func(t *testing.T) {
		t.Parallel()

		cmd := mapCmd()
		document := decoder.NewObject()
		nested := document.At(at(1, 1)).Section("labels")
		nested.At(at(2, 3)).Set("a").At(at(2, 8)).String("1")

		dest := configdata.New()

		err := validateCommandConfig(document, cmd, dest, "app.conf")

		assert.NoError(t, err)

		entries := dest.Map("labels")

		got := make(map[string]string, len(entries))
		for key, entry := range entries {
			got[key] = entry.Raw
		}

		assert.Equal(t, map[string]string{"a": "1"}, got)
		assertx.NotMapContainsKey(t, entries, "")
	})

	t.Run("nested empty key at the key", func(t *testing.T) {
		t.Parallel()

		cmd := mapCmd()
		document := decoder.NewObject()
		nested := document.At(at(1, 1)).Section("labels")
		nested.At(at(3, 5)).Set("").At(at(3, 9)).String("x")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertStoreError(t, err, `invalid string key for flag --labels`, `config key "labels" in config file "app.conf", line 3, column 5`, "key is empty")
	})

	t.Run("nested blank key at the key", func(t *testing.T) {
		t.Parallel()

		cmd := mapCmd()
		document := decoder.NewObject()
		nested := document.At(at(1, 1)).Section("labels")
		nested.At(at(3, 5)).Set("   ").At(at(3, 12)).String("x")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertStoreError(t, err, `invalid string key for flag --labels`, `config key "labels" in config file "app.conf", line 3, column 5`, "key is empty")
	})

	t.Run("nested map reports the first written bad key", func(t *testing.T) {
		t.Parallel()

		cmd := mapCmd()
		document := decoder.NewObject()
		nested := document.At(at(1, 1)).Section("labels")
		nested.At(at(2, 3)).Set(" ").String("1")
		nested.At(at(3, 3)).Set("").String("2")

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertStoreError(t, err, `invalid string key for flag --labels`, `config key "labels" in config file "app.conf", line 2, column 3`, "key is empty")
	})

	t.Run("null is an empty value", func(t *testing.T) {
		t.Parallel()

		cmd := mapCmd()
		document := decoder.NewObject()
		document.At(at(1, 1)).Set("labels").Null()

		err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

		assertStoreError(t, err, "empty value for flag --labels", `config key "labels" in config file "app.conf", line 1, column 1`, "got null")
	})
}

func TestStoreMapEntries_FeaturesSubject(t *testing.T) {
	t.Parallel()

	flag := &spec.Flag{Name: "feature-gates", ConfigKey: "features", IsMap: true, Sep: ","}
	cmd := &spec.Command{Name: "app", Flags: []*spec.Flag{flag}, FeatureFlag: flag}

	document := decoder.NewObject()
	document.At(at(1, 1)).Set("features").At(at(1, 11)).String("http3=true,")

	err := validateCommandConfig(document, cmd, configdata.New(), "app.conf")

	assert.EqualError(t, err, `empty item in "http3=true," for section "features"`)
	assert.Equal(t, []string{`config key "features" in config file "app.conf", line 1, column 11`}, errlines.Origins(err))
}

// plainName is a named string with no parser of its own.
type plainName string

// parsingName is a self-parsing string kind.
type parsingName string

func (p *parsingName) UnmarshalText(text []byte) error {
	*p = parsingName(text)

	return nil
}

// parsingRecord is a self-parsing struct.
type parsingRecord struct{ text string }

func (p *parsingRecord) UnmarshalText(text []byte) error {
	p.text = string(text)

	return nil
}

// parsingLevel is a self-parsing numeric kind.
type parsingLevel int

func (p *parsingLevel) UnmarshalText(text []byte) error {
	*p = parsingLevel(len(text))

	return nil
}

func ownParserFlag(targetType reflect.Type, registered bool, shape string) *spec.Flag {
	return &spec.Flag{
		Name:             "x",
		TargetType:       targetType,
		RegisteredParser: registered,
		IsSlice:          shape == "slice",
		IsMap:            shape == "map",
	}
}

func TestHasOwnParser(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		targetType reflect.Type
		registered bool
		shape      string
		want       bool
	}{
		{"string", reflect.TypeFor[string](), false, "", false},
		{"named string", reflect.TypeFor[plainName](), false, "", false},
		{"pointer to named string", reflect.TypeFor[*plainName](), false, "", false},
		{"self-parsing string kind", reflect.TypeFor[parsingName](), false, "", true},
		{"self-parsing struct", reflect.TypeFor[parsingRecord](), false, "", true},
		{"time.Time", reflect.TypeFor[time.Time](), false, "", true},
		{"url.URL", reflect.TypeFor[url.URL](), false, "", true},
		{"pointer to url.URL", reflect.TypeFor[*url.URL](), false, "", true},
		{"registered string kind", reflect.TypeFor[plainName](), true, "", true},
		{"registered pointer to string kind", reflect.TypeFor[*plainName](), true, "", true},
		{"registered list of pointers", reflect.TypeFor[[]*plainName](), true, "slice", true},
		{"registered map of pointers", reflect.TypeFor[map[string]*plainName](), true, "map", true},
		{"self-parsing numeric kind", reflect.TypeFor[parsingLevel](), false, "", true},
		{"slice of self-parsing string kind", reflect.TypeFor[[]parsingName](), false, "slice", true},
		{"slice of strings", reflect.TypeFor[[]string](), false, "slice", false},
		{"map of self-parsing structs", reflect.TypeFor[map[string]parsingRecord](), false, "map", true},
		{"map of strings", reflect.TypeFor[map[string]string](), false, "map", false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			flag := ownParserFlag(testCase.targetType, testCase.registered, testCase.shape)

			assert.Equal(t, testCase.want, hasOwnParser(flag))
		})
	}

	assert.False(t, hasOwnParser(&spec.Flag{Name: "x"}))
}

func TestTextValueNoun(t *testing.T) {
	t.Parallel()

	values := map[string]decoder.Value{
		"string": decoder.String("5"),
		"bool":   decoder.Bool(true),
		"number": decoder.Number("1.10"),
		"int":    decoder.Int(5),
		"uint":   decoder.Uint(uint64(5)),
		"float":  decoder.Float(1.5),
		"time":   decoder.Time("2026-01-02"),
		"null":   decoder.Null(),
	}

	// plain rejects every typed scalar with the bare kind noun.
	plain := map[string]string{
		"string": "", "bool": "a boolean", "number": "a number", "int": "an integer",
		"uint": "an integer", "float": "a float", "time": "a date or time", "null": "",
	}
	// own passes the trusted kinds and adds what the setting takes to the rest.
	own := map[string]string{
		"string": "", "bool": "", "number": "",
		"int": "an integer, but this setting takes a string", "uint": "an integer, but this setting takes a string",
		"float": "a float, but this setting takes a string", "time": "a date or time, but this setting takes a string", "null": "",
	}
	numeric := map[string]string{
		"string": "", "bool": "", "number": "", "int": "", "uint": "", "float": "", "time": "", "null": "",
	}

	testCases := []struct {
		name string
		flag *spec.Flag
		want map[string]string
	}{
		{"string", ownParserFlag(reflect.TypeFor[string](), false, ""), plain},
		{"named string", ownParserFlag(reflect.TypeFor[plainName](), false, ""), plain},
		{"slice of strings", ownParserFlag(reflect.TypeFor[[]string](), false, "slice"), plain},
		{"map of strings", ownParserFlag(reflect.TypeFor[map[string]string](), false, "map"), plain},
		{"self-parsing string kind", ownParserFlag(reflect.TypeFor[parsingName](), false, ""), own},
		{"self-parsing struct", ownParserFlag(reflect.TypeFor[parsingRecord](), false, ""), own},
		{"time.Time", ownParserFlag(reflect.TypeFor[time.Time](), false, ""), own},
		{"pointer to url.URL", ownParserFlag(reflect.TypeFor[*url.URL](), false, ""), own},
		{"registered string kind", ownParserFlag(reflect.TypeFor[plainName](), true, ""), own},
		{"registered pointer", ownParserFlag(reflect.TypeFor[*plainName](), true, ""), own},
		{"registered list of pointers", ownParserFlag(reflect.TypeFor[[]*plainName](), true, "slice"), own},
		{"slice of self-parsing string kind", ownParserFlag(reflect.TypeFor[[]parsingName](), false, "slice"), own},
		{"map of self-parsing structs", ownParserFlag(reflect.TypeFor[map[string]parsingRecord](), false, "map"), own},
		{"numeric kind", ownParserFlag(reflect.TypeFor[int](), false, ""), numeric},
		{"self-parsing numeric kind", ownParserFlag(reflect.TypeFor[parsingLevel](), false, ""), numeric},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			for kind, value := range values {
				assert.Equal(t, testCase.want[kind], textValueNoun(testCase.flag, value, "a string"), kind)
			}
		})
	}

	t.Run("takes names what the setting accepts", func(t *testing.T) {
		t.Parallel()

		flag := ownParserFlag(reflect.TypeFor[[]parsingName](), false, "slice")

		assert.Equal(t, "an integer, but this setting takes strings", textValueNoun(flag, decoder.Int(5), "strings"))
	})
}

func TestTextValueHint(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		flag *spec.Flag
		want string
	}{
		{"string", ownParserFlag(reflect.TypeFor[string](), false, ""), "quote the value"},
		{"self-parsing struct", ownParserFlag(reflect.TypeFor[parsingRecord](), false, ""), "quote the value"},
		{"pointer to url.URL", ownParserFlag(reflect.TypeFor[*url.URL](), false, ""), "quote the value"},
		{"time.Time", ownParserFlag(reflect.TypeFor[time.Time](), false, ""), `quote an RFC 3339 time, e.g. "2006-01-02T15:04:05Z"`},
		{"pointer to time.Time", ownParserFlag(reflect.TypeFor[*time.Time](), false, ""), `quote an RFC 3339 time, e.g. "2006-01-02T15:04:05Z"`},
		{"list of time.Time", ownParserFlag(reflect.TypeFor[[]time.Time](), false, "slice"), `quote an RFC 3339 time, e.g. "2006-01-02T15:04:05Z"`},
		{"reads while parsing", &spec.Flag{Name: "x", TargetType: reflect.TypeFor[parsingName](), ReadsWhileParsing: true}, "quote the value"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.want, textValueHint(testCase.flag))
		})
	}
}

func TestValidate_MutationGuards(t *testing.T) {
	t.Parallel()

	t.Run("null command entries for subcommand and namespace bind nothing", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name:        "app",
			Flags:       []*spec.Flag{{Name: "host", ConfigKey: "db.host"}},
			Subcommands: []*spec.Command{{Name: "deploy"}},
		}

		object := decoder.NewObject()
		object.Set("deploy").Null()
		object.Set("db").Null()

		err := validateCommandConfig(object, cmd, configdata.New(), "config.json")

		assert.NoError(t, err)
	})

	t.Run("null command entry for unknown key fails", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name:        "app",
			Flags:       []*spec.Flag{{Name: "host", ConfigKey: "db.host"}},
			Subcommands: []*spec.Command{{Name: "deploy"}},
		}

		bad := decoder.NewObject()
		bad.Set("bogus").Null()

		err := validateCommandConfig(bad, cmd, configdata.New(), "config.json")

		assert.EqualError(t, err, `unknown key "bogus" in command "app"`)
		assert.Equal(t, []string{`config file "config.json"`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("namespace map flag binds valid entries", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name:  "app",
			Flags: []*spec.Flag{{Name: "labels", ConfigKey: "db.labels", IsMap: true, TargetType: reflect.TypeFor[map[string]string]()}},
		}

		okObj := decoder.NewObject()
		okObj.Section("db").Section("labels").Set("env").String("prod")

		err := validateCommandConfig(okObj, cmd, configdata.New(), "config.json")

		assert.NoError(t, err)
	})

	t.Run("namespace map flag rejects null value", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name:  "app",
			Flags: []*spec.Flag{{Name: "labels", ConfigKey: "db.labels", IsMap: true, TargetType: reflect.TypeFor[map[string]string]()}},
		}

		badObj := decoder.NewObject()
		badObj.Section("db").Set("labels").Null()

		err := validateCommandConfig(badObj, cmd, configdata.New(), "config.json")

		assert.EqualError(t, err, "empty value for flag --labels")
		assert.Equal(t, []string{`config key "db.labels" in config file "config.json"`}, errlines.Origins(err))
		assert.Equal(t, "got null", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("namespace map flag rejects list entry", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name:  "app",
			Flags: []*spec.Flag{{Name: "labels", ConfigKey: "db.labels", IsMap: true, TargetType: reflect.TypeFor[map[string]string]()}},
		}

		badEntry := decoder.NewObject()
		badEntry.Section("db").Section("labels").Set("env").List(decoder.String("x"))

		err := validateCommandConfig(badEntry, cmd, configdata.New(), "config.json")

		assert.EqualError(t, err, "invalid string value for flag --labels")
		assert.Equal(t, []string{`config key "db.labels" in config file "config.json"`}, errlines.Origins(err))
		assert.Equal(t, `entry "env" is a list`, errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("nested namespace null skips cleanly", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name:  "app",
			Flags: []*spec.Flag{{Name: "pool-size", ConfigKey: "db.pool.size"}},
		}

		okObj := decoder.NewObject()
		okObj.Section("db").Set("pool").Null()

		err := validateCommandConfig(okObj, cmd, configdata.New(), "config.json")

		assert.NoError(t, err)
	})

	t.Run("nested namespace scalar fails", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name:  "app",
			Flags: []*spec.Flag{{Name: "pool-size", ConfigKey: "db.pool.size"}},
		}

		badObj := decoder.NewObject()
		badObj.Section("db").Set("pool").String("nope")

		err := validateCommandConfig(badObj, cmd, configdata.New(), "config.json")

		assert.EqualError(t, err, `namespace "db.pool" takes a section, but got a single value`)
		assert.Equal(t, []string{`config key "db.pool" in config file "config.json"`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("slice list rejects nested list item", func(t *testing.T) {
		t.Parallel()

		sliceFlag := &spec.Flag{Name: "tags", IsSlice: true, TargetType: reflect.TypeFor[[]string]()}
		cmd := &spec.Command{Name: "app", Flags: []*spec.Flag{sliceFlag}}

		listNested := decoder.NewObject()
		listNested.Set("tags").List(decoder.List(decoder.String("a")))

		err := validateCommandConfig(listNested, cmd, configdata.New(), "config.json")

		assert.EqualError(t, err, "invalid string value for flag --tags")
		assert.Equal(t, []string{`config key "tags" in config file "config.json"`}, errlines.Origins(err))
		assert.Equal(t, "item 1 is a list", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("map token list rejects null item", func(t *testing.T) {
		t.Parallel()

		mapFlag := &spec.Flag{Name: "labels", IsMap: true, TargetType: reflect.TypeFor[map[string]string]()}
		cmd := &spec.Command{Name: "app", Flags: []*spec.Flag{mapFlag}}

		mapNull := decoder.NewObject()
		mapNull.Set("labels").List(decoder.Null())

		err := validateCommandConfig(mapNull, cmd, configdata.New(), "config.json")

		assert.EqualError(t, err, "invalid key-value pair for flag --labels")
		assert.Equal(t, []string{`config key "labels" in config file "config.json"`}, errlines.Origins(err))
		assert.Equal(t, "item 1 is null", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("map token list rejects list item", func(t *testing.T) {
		t.Parallel()

		mapFlag := &spec.Flag{Name: "labels", IsMap: true, TargetType: reflect.TypeFor[map[string]string]()}
		cmd := &spec.Command{Name: "app", Flags: []*spec.Flag{mapFlag}}

		mapList := decoder.NewObject()
		mapList.Set("labels").List(decoder.List(decoder.String("a=1")))

		err := validateCommandConfig(mapList, cmd, configdata.New(), "config.json")

		assert.EqualError(t, err, "invalid key-value pair for flag --labels")
		assert.Equal(t, []string{`config key "labels" in config file "config.json"`}, errlines.Origins(err))
		assert.Equal(t, "item 1 is a list", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("map entry rejects null value", func(t *testing.T) {
		t.Parallel()

		mapFlag := &spec.Flag{Name: "labels", IsMap: true, TargetType: reflect.TypeFor[map[string]string]()}
		cmd := &spec.Command{Name: "app", Flags: []*spec.Flag{mapFlag}}

		mapEntryNull := decoder.NewObject()
		mapEntryNull.Section("labels").Set("a").Null()

		err := validateCommandConfig(mapEntryNull, cmd, configdata.New(), "config.json")

		assert.EqualError(t, err, "invalid string value for flag --labels")
		assert.Equal(t, []string{`config key "labels" in config file "config.json"`}, errlines.Origins(err))
		assert.Equal(t, `entry "a" is null`, errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("featureNoun returns type noun", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "integer", featureNoun(&spec.FeatureField{Name: "count", IsInt: true, IsUnsigned: false}))
		assert.Equal(t, "unsigned integer", featureNoun(&spec.FeatureField{Name: "limit", IsInt: true, IsUnsigned: true}))
		assert.Equal(t, "boolean", featureNoun(&spec.FeatureField{Name: "debug", IsInt: false, IsUnsigned: false}))
	})

	t.Run("feature entry rejects list shape", func(t *testing.T) {
		t.Parallel()

		featureFlag := &spec.Flag{Name: "features", ConfigKey: "features", IsMap: true, TargetType: reflect.TypeFor[map[string]string]()}
		cmd := &spec.Command{
			Name:          "app",
			Flags:         []*spec.Flag{featureFlag},
			FeatureFlag:   featureFlag,
			FeatureFields: []*spec.FeatureField{{Name: "count", IsInt: true, IsUnsigned: false}},
		}

		shapeObj := decoder.NewObject()
		shapeObj.Section("features").Set("count").List(decoder.String("1"))

		err := validateCommandConfig(shapeObj, cmd, configdata.New(), "config.json")

		assert.EqualError(t, err, `invalid integer value for feature "count"`)
		assert.Equal(t, []string{`config key "features.count" in config file "config.json"`}, errlines.Origins(err))
		assert.Equal(t, "got a list", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("feature entry rejects null value", func(t *testing.T) {
		t.Parallel()

		featureFlag := &spec.Flag{Name: "features", ConfigKey: "features", IsMap: true, TargetType: reflect.TypeFor[map[string]string]()}
		cmd := &spec.Command{
			Name:          "app",
			Flags:         []*spec.Flag{featureFlag},
			FeatureFlag:   featureFlag,
			FeatureFields: []*spec.FeatureField{{Name: "debug", IsInt: false, IsUnsigned: false}},
		}

		nullObj := decoder.NewObject()
		nullObj.Section("features").Set("debug").Null()

		err := validateCommandConfig(nullObj, cmd, configdata.New(), "config.json")

		assert.EqualError(t, err, `invalid boolean value for feature "debug"`)
		assert.Equal(t, []string{`config key "features.debug" in config file "config.json"`}, errlines.Origins(err))
		assert.Equal(t, "got null", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("relativeConfigPath trims command prefix", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, []string{"host"}, relativeConfigPath("db", &spec.Flag{Name: "host", ConfigKey: "db.host"}))
		assert.Equal(t, []string{"host"}, relativeConfigPath("", &spec.Flag{Name: "host", ConfigKey: "host"}))
	})

	t.Run("flagConfigKeys omits empty and excluded config tags", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, []string{"port"}, flagConfigKeys("", &spec.Flag{Name: "port"}))
		assert.Equal(t, []string{"secret"}, flagConfigKeys("", &spec.Flag{Name: "secret", ConfigKey: "-"}))
	})

	t.Run("findClosestSuggestion skips excluded and config-file flags and matches namespace keys", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name: "app",
			Flags: []*spec.Flag{
				{Name: "secret", ConfigKey: "-"},
				{Name: "config-file", IsConfigFile: true},
				{Name: "db", ConfigKey: "db"},
				{Name: "host", ConfigKey: "db.host"},
			},
		}

		assert.Equal(t, "", findClosestSuggestion(cmd, "", nil, "secrt", spec.KeyCase(0)))
		assert.Equal(t, "", findClosestSuggestion(cmd, "", nil, "config-fil", spec.KeyCase(0)))
		assert.Equal(t, "host", findClosestSuggestion(cmd, "", []string{"db"}, "hsto", spec.KeyCase(0)))
	})

	t.Run("two-level root namespace validates cleanly", func(t *testing.T) {
		t.Parallel()

		cmd := &spec.Command{
			Name:  "app",
			Flags: []*spec.Flag{{Name: "pool-size", ConfigKey: "db.pool.size"}},
		}

		object := decoder.NewObject()
		object.Section("db").Section("pool").Set("size").String("4")

		dest := configdata.New()
		err := validateCommandConfig(object, cmd, dest, "config.json")

		assert.NoError(t, err)

		value, ok := dest.ScalarValue("db.pool.size")
		assert.True(t, ok)
		assert.Equal(t, "4", value.Raw)
	})
}
