package configdata

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

func TestNew_EmptyDataCarriesNoValues(t *testing.T) {
	t.Parallel()

	data := New()

	_, hasScalar := data.ScalarValue("port")

	assert.False(t, hasScalar)
	assert.Zero(t, data.Map("tags"))
	assert.False(t, data.HasKey("port"))
	assert.False(t, data.HasKey("tags"))
}

func TestSetScalar_ReadsBackStoredValue(t *testing.T) {
	t.Parallel()

	data := New()

	data.SetScalar("port", "8080", "app.yaml")

	scalarVal, hasVal := data.ScalarValue("port")

	assert.True(t, hasVal)
	assert.Equal(t, Value{Raw: "8080", Origin: "app.yaml"}, scalarVal)
	assert.True(t, data.HasKey("port"))
}

func TestSetScalar_LaterStoreReplacesEarlierValue(t *testing.T) {
	t.Parallel()

	data := New()
	data.SetScalar("port", "8000", "low.yaml")
	data.SetScalar("port", "9500", "high.yaml")

	scalarVal, hasVal := data.ScalarValue("port")

	assert.True(t, hasVal)
	assert.Equal(t, Value{Raw: "9500", Origin: "high.yaml"}, scalarVal)
}

func TestEnsureMap_SharedAcrossAliasKeys(t *testing.T) {
	t.Parallel()

	data := New()

	aliases := []string{"remote.pairs", "pairs"}
	entries := data.EnsureMap(aliases)
	entries["a"] = Value{Raw: "1", Origin: "sys.toml"}

	remote := data.Map("remote.pairs")
	bare := data.Map("pairs")

	assertx.Len(t, remote, 1)
	assertx.Len(t, bare, 1)
	assert.Equal(t, Value{Raw: "1", Origin: "sys.toml"}, remote["a"])
	assert.Equal(t, Value{Raw: "1", Origin: "sys.toml"}, bare["a"])

	// Later write through one alias mutates the shared map seen by all aliases.
	entries2 := data.EnsureMap(aliases)
	entries2["b"] = Value{Raw: "2", Origin: "local.toml"}

	assertx.Len(t, data.Map("remote.pairs"), 2)
	assertx.Len(t, data.Map("pairs"), 2)
}

func TestEnsureMap_LaterKeysOverwriteEarlierInPlace(t *testing.T) {
	t.Parallel()

	data := New()

	aliases := []string{"tags"}
	entries := data.EnsureMap(aliases)
	entries["shared"] = Value{Raw: "sys", Origin: "sys.toml"}
	entries["onlyLow"] = Value{Raw: "1", Origin: "sys.toml"}

	// Overwrite shared key with higher-precedence file.
	entries["shared"] = Value{Raw: "local", Origin: "local.toml"}
	entries["onlyHigh"] = Value{Raw: "2", Origin: "local.toml"}

	tags := data.Map("tags")

	assertx.Len(t, tags, 3)
	assert.Equal(t, Value{Raw: "1", Origin: "sys.toml"}, tags["onlyLow"])
	assert.Equal(t, Value{Raw: "local", Origin: "local.toml"}, tags["shared"])
	assert.Equal(t, Value{Raw: "2", Origin: "local.toml"}, tags["onlyHigh"])
}

func TestEnsureMap_EmptyMapSectionSetsHasKeyTrue(t *testing.T) {
	t.Parallel()

	data := New()

	data.EnsureMap([]string{"tags"})

	assert.True(t, data.HasKey("tags"))
	assert.Zero(t, data.Map("tags"))
}

func TestSetScalarScoped_ReadsBackOriginAndScope(t *testing.T) {
	t.Parallel()

	data := New()

	data.SetScalarScoped("port", "8080", "pipeline.yaml", "jobs/deploy")

	scalar, exists := data.ScalarValue("port")

	assert.True(t, exists)
	assert.Equal(t, Value{Raw: "8080", Origin: "pipeline.yaml", Scope: "jobs/deploy"}, scalar)
	assert.Equal(t, "pipeline.yaml › jobs/deploy", scalar.SourceDetail())
}

func TestSetScalarScoped_EmptyOriginIgnoresScope(t *testing.T) {
	t.Parallel()

	data := New()

	data.SetScalarScoped("port", "8080", "", "jobs/deploy")

	scalar, exists := data.ScalarValue("port")

	assert.True(t, exists)
	assert.Equal(t, Value{Raw: "8080"}, scalar)
	assert.Equal(t, "", scalar.SourceDetail())
}

func TestValue_OriginText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "", Value{}.OriginText())
	assert.Equal(t, "", Value{Scope: "dev", Document: true}.OriginText())
	assert.Equal(t, `config file "tool.yaml"`, Value{Origin: "tool.yaml"}.OriginText())
	assert.Equal(t, "set by profile dev", Value{Origin: "profile dev", Document: true}.OriginText())
	assert.Equal(t, "set by profiles.yaml › dev", Value{Origin: "profiles.yaml", Scope: "dev", Document: true}.OriginText())
}

func TestValue_KeyOriginText(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		value    Value
		expected string
	}{
		{"file", Value{Origin: "shop.yaml"}, `config key "deploy.replicas" in config file "shop.yaml"`},
		{"file with scope", Value{Origin: "shop.yaml", Scope: "dev"}, `config key "deploy.replicas" in config file "shop.yaml › dev"`},
		{"document", Value{Origin: "taskrc", Document: true}, `config key "deploy.replicas" set by taskrc`},
		{"document with scope", Value{Origin: "pipeline.yaml", Scope: "deploy", Document: true}, `config key "deploy.replicas" set by pipeline.yaml › deploy`},
		{"no origin", Value{Document: true}, `config key "deploy.replicas"`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.expected, testCase.value.KeyOriginText("deploy.replicas"))
		})
	}
}

func TestValue_OriginTextWithPositions(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		value     Value
		origin    string
		keyOrigin string
	}{
		{
			name:      "no position",
			value:     Value{Origin: "app.yaml"},
			origin:    `config file "app.yaml"`,
			keyOrigin: `config key "port" in config file "app.yaml"`,
		},
		{
			name:      "the key position names the file, the value position names the key",
			value:     Value{Origin: "app.yaml", KeyLine: 2, KeyColumn: 3, Line: 2, Column: 9},
			origin:    `config file "app.yaml", line 2, column 3`,
			keyOrigin: `config key "port" in config file "app.yaml", line 2, column 9`,
		},
		{
			name:      "the value position stands in for a missing key position",
			value:     Value{Origin: "app.yaml", Line: 4, Column: 7},
			origin:    `config file "app.yaml", line 4, column 7`,
			keyOrigin: `config key "port" in config file "app.yaml", line 4, column 7`,
		},
		{
			name:      "a key position alone leaves the key origin bare",
			value:     Value{Origin: "app.yaml", KeyLine: 2, KeyColumn: 3},
			origin:    `config file "app.yaml", line 2, column 3`,
			keyOrigin: `config key "port" in config file "app.yaml"`,
		},
		{
			name:      "a line without a column",
			value:     Value{Origin: "app.yaml", KeyLine: 2, Line: 5},
			origin:    `config file "app.yaml", line 2`,
			keyOrigin: `config key "port" in config file "app.yaml", line 5`,
		},
		{
			name:      "a document ignores positions",
			value:     Value{Origin: "defaults", Scope: "dev", Document: true, KeyLine: 2, KeyColumn: 3, Line: 2, Column: 9},
			origin:    "set by defaults › dev",
			keyOrigin: `config key "port" set by defaults › dev`,
		},
		{
			name:      "no origin ignores positions",
			value:     Value{KeyLine: 2, KeyColumn: 3, Line: 2, Column: 9},
			origin:    "",
			keyOrigin: `config key "port"`,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.origin, testCase.value.OriginText())
			assert.Equal(t, testCase.keyOrigin, testCase.value.KeyOriginText("port"))
		})
	}
}

func TestValue_ProvenanceKeepsOnlyAttribution(t *testing.T) {
	t.Parallel()

	value := Value{Raw: "x", List: true, Items: []string{"a"}, Origin: "o", Scope: "s", Document: true, Line: 1, Column: 2, KeyLine: 3, KeyColumn: 4}

	assert.Equal(t, Value{Origin: "o", Scope: "s", Document: true, Line: 1, Column: 2, KeyLine: 3, KeyColumn: 4}, value.Provenance())
}
