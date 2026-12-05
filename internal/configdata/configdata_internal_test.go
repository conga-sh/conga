package configdata

import (
	"testing"

	"github.com/alecthomas/assert/v2"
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

	assert.Equal(t, 1, len(remote))
	assert.Equal(t, 1, len(bare))
	assert.Equal(t, Value{Raw: "1", Origin: "sys.toml"}, remote["a"])
	assert.Equal(t, Value{Raw: "1", Origin: "sys.toml"}, bare["a"])

	// Later write through one alias mutates the shared map seen by all aliases.
	entries2 := data.EnsureMap(aliases)
	entries2["b"] = Value{Raw: "2", Origin: "local.toml"}

	assert.Equal(t, 2, len(data.Map("remote.pairs")))
	assert.Equal(t, 2, len(data.Map("pairs")))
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

	assert.Equal(t, 3, len(tags))
	assert.Equal(t, Value{Raw: "1", Origin: "sys.toml"}, tags["onlyLow"])
	assert.Equal(t, Value{Raw: "local", Origin: "local.toml"}, tags["shared"])
	assert.Equal(t, Value{Raw: "2", Origin: "local.toml"}, tags["onlyHigh"])
}

func TestEnsureMap_EmptyMapSectionSetsHasKeyTrue(t *testing.T) {
	t.Parallel()

	data := New()

	data.EnsureMap([]string{"tags"})

	assert.True(t, data.HasKey("tags"))
	assert.Equal(t, 0, len(data.Map("tags")))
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
