package predict_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
)

func TestValues(t *testing.T) {
	t.Parallel()

	pred := predict.Values("apple", "banana", "cherry")

	result := pred.Invoke(predict.Context{})

	assertx.Len(t, result.Items, 3)
	assert.Equal(t, "apple", result.Items[0].Value)
	assert.Equal(t, "banana", result.Items[1].Value)
	assert.Equal(t, "cherry", result.Items[2].Value)
	assert.Equal(t, predict.DirectiveNoFileCompletion, result.Directive)
	assert.Equal(t, []string{"apple", "banana", "cherry"}, pred.Raw())
}

func TestItems(t *testing.T) {
	t.Parallel()

	items := []predict.Item{
		predict.NewItem("json", "JavaScript Object Notation").WithStyle("green"),
		predict.NewItem("yaml", "YAML Ain't Markup Language"),
	}
	result := predict.Items(items...).Invoke(predict.Context{})

	assertx.Len(t, result.Items, 2)
	assert.Equal(t, "json", result.Items[0].Value)
	assert.Equal(t, "JavaScript Object Notation", result.Items[0].Description)
	assert.Equal(t, "green", result.Items[0].Style)
	assert.Equal(t, "yaml", result.Items[1].Value)
	assert.Equal(t, "YAML Ain't Markup Language", result.Items[1].Description)
	assert.Equal(t, predict.DirectiveNoFileCompletion, result.Directive)
}

func TestMap(t *testing.T) {
	t.Parallel()

	m := map[string]string{
		"debug": "Enable debug logging",
		"info":  "Informational messages",
		"error": "Error messages only",
	}
	result := predict.Map(m).Invoke(predict.Context{})

	assertx.Len(t, result.Items, 3)
	assert.Equal(t, "debug", result.Items[0].Value)
	assert.Equal(t, "Enable debug logging", result.Items[0].Description)
	assert.Equal(t, "error", result.Items[1].Value)
	assert.Equal(t, "Error messages only", result.Items[1].Description)
	assert.Equal(t, "info", result.Items[2].Value)
	assert.Equal(t, "Informational messages", result.Items[2].Description)
	assert.Equal(t, predict.DirectiveNoFileCompletion, result.Directive)
}

func TestKeyValue(t *testing.T) {
	t.Parallel()

	valuesByKey := map[string][]string{
		"team":  {"core", "frontend", "infra"},
		"tier":  {"frontend", "backend", "database"},
		"owner": {"alice", "bob", "carol"},
	}
	pred := predict.KeyValue(valuesByKey)

	resultKeys := pred.Invoke(predict.Context{})

	assertx.Len(t, resultKeys.Items, 3)
	assert.Equal(t, "owner=", resultKeys.Items[0].Value)
	assert.Equal(t, "team=", resultKeys.Items[1].Value)
	assert.Equal(t, "tier=", resultKeys.Items[2].Value)
	assert.True(t, resultKeys.Directive.Has(predict.DirectiveNoSpace))

	resultValues := pred.Invoke(predict.Context{
		ToComplete: "team=",
	})

	assertx.Len(t, resultValues.Items, 3)
	assert.Equal(t, "team=core", resultValues.Items[0].Value)
	assert.Equal(t, "team=frontend", resultValues.Items[1].Value)
	assert.Equal(t, "team=infra", resultValues.Items[2].Value)

	resultUnknown := pred.Invoke(predict.Context{
		ToComplete: "unknown=",
	})
	assert.Zero(t, resultUnknown.Items)

	resultDeduplicatedKeys := pred.Invoke(predict.Context{
		ParentParts: []string{"owner=alice"},
	})
	assertx.Len(t, resultDeduplicatedKeys.Items, 2)
	assert.Equal(t, "team=", resultDeduplicatedKeys.Items[0].Value)
	assert.Equal(t, "tier=", resultDeduplicatedKeys.Items[1].Value)

	// Value deduplication when key is repeated
	resDeduplicatedValues := pred.Invoke(predict.Context{
		ParentParts: []string{"owner=alice"},
		ToComplete:  "owner=",
	})
	assertx.Len(t, resDeduplicatedValues.Items, 2)
	assert.Equal(t, "owner=bob", resDeduplicatedValues.Items[0].Value)
	assert.Equal(t, "owner=carol", resDeduplicatedValues.Items[1].Value)

	// Multi-flag deduplication from FlagMultiValues
	resMultiFlagKeys := pred.Invoke(predict.Context{
		FlagMultiValues: map[string][]string{
			"labels": {"owner=alice", "team=core"},
		},
	})
	assertx.Len(t, resMultiFlagKeys.Items, 1)
	assert.Equal(t, "tier=", resMultiFlagKeys.Items[0].Value)

	// Nested inside MultiParts(",") deduplicates earlier comma-separated pairs.
	nestedResult := predict.MultiParts(",", func(predict.Context) predict.Predictor {
		return predict.KeyValue(valuesByKey)
	}).Invoke(predict.Context{
		ToComplete: "team=core,",
	})
	assert.Equal(t, []string{"team=core,owner=", "team=core,tier="}, itemValues(nestedResult.Items))
	assert.NotSliceContains(t, itemValues(nestedResult.Items), "team=core,team=")
}

func TestExclude(t *testing.T) {
	t.Parallel()

	pred := predict.Values("apple", "banana", "cherry").Exclude("banana")

	result := pred.Invoke(predict.Context{})

	assertx.Len(t, result.Items, 2)
	assert.Equal(t, "apple", result.Items[0].Value)
	assert.Equal(t, "cherry", result.Items[1].Value)
	assert.Equal(t, []string{"apple", "cherry"}, pred.Raw())
}

func TestExclude_Batch(t *testing.T) {
	t.Parallel()

	pred := predict.Batch(predict.Values("apple", "banana"), predict.Values("cherry")).Exclude("banana", "cherry")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "apple", Display: "apple"}}, result.Items)
}

func TestExclude_Callback(t *testing.T) {
	t.Parallel()

	pred := predict.Callback(func(predict.Context) predict.Predictor {
		return predict.Values("apple", "banana")
	}).Exclude("apple")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "banana", Display: "banana"}}, result.Items)
}

func TestExclude_IgnoresDisplay(t *testing.T) {
	t.Parallel()

	pred := predict.Items(
		predict.Item{Value: "a", Display: "apple"},
		predict.Item{Value: "b", Display: "banana"},
	).Exclude("apple", "b")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "a", Display: "apple"}}, result.Items)
	assert.Equal(t, []string{"a"}, pred.Raw())
}

func TestExclude_Accumulates(t *testing.T) {
	t.Parallel()

	pred := predict.Values("apple", "banana", "cherry").Exclude("apple").Exclude("cherry")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "banana", Display: "banana"}}, result.Items)
	assert.Equal(t, []string{"banana"}, pred.Raw())
}

func TestExclude_AfterPrefix(t *testing.T) {
	t.Parallel()

	pred := predict.Values("apple", "banana").Prefix("x-").Exclude("x-apple", "banana")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "x-banana", Display: "banana"}}, result.Items)
	assert.Equal(t, []string{"banana"}, pred.Raw())
}

func TestExclude_FileInAnotherDirectoryStays(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	assert.NoError(t, os.Mkdir(filepath.Join(dir, "envs"), 0o750))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "dev.yaml"), nil, 0o600))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "envs", "dev.yaml"), nil, 0o600))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "envs", "prod.yaml"), nil, 0o600))

	pred := predict.Files().Exclude("dev.yaml", "envs/prod.yaml")

	result := pred.Invoke(predict.Context{Dir: dir, ToComplete: "envs/"})

	values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })
	assert.Equal(t, []string{"envs/dev.yaml"}, values)
}

func TestExclude_TimeoutAlternative(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})

	t.Cleanup(func() { close(release) })

	slow := predict.Callback(func(predict.Context) predict.Predictor {
		<-release

		return predict.None()
	})
	pred := slow.Timeout(time.Millisecond, predict.Values("apple", "banana")).Exclude("apple")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "banana", Display: "banana"}}, result.Items)
}

func TestUsage_CallbackHintWins(t *testing.T) {
	t.Parallel()

	pred := predict.Callback(func(predict.Context) predict.Predictor {
		return predict.None().Usage("Type the service first")
	}).Usage("Image name")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, "Type the service first", result.Usage)
}

func TestUsage_FallbackWhenCallbackHasNone(t *testing.T) {
	t.Parallel()

	pred := predict.Callback(func(predict.Context) predict.Predictor {
		return predict.Values("nginx")
	}).Usage("Image name")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, "Image name", result.Usage)
}

func TestUsage_BatchMemberHintWins(t *testing.T) {
	t.Parallel()

	pred := predict.Batch(predict.Values("a"), predict.None().Usage("member hint")).Usage("outer hint")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, "member hint", result.Usage)
}

func TestNone(t *testing.T) {
	t.Parallel()

	result := predict.None().Invoke(predict.Context{})

	assert.Zero(t, result.Items)
	assert.Equal(t, predict.DirectiveNoFileCompletion, result.Directive)
}

func TestCallback(t *testing.T) {
	t.Parallel()

	pred := predict.Callback(func(c predict.Context) predict.Predictor {
		if c.FlagValue("env", "") == "production" {
			return predict.Values("prod-cluster-1", "prod-cluster-2")
		}

		return predict.Values("dev-cluster", "local-cluster")
	})

	prodRes := pred.Invoke(predict.Context{
		Flags: map[string]string{"env": "production"},
	})
	assertx.Len(t, prodRes.Items, 2)
	assert.Equal(t, "prod-cluster-1", prodRes.Items[0].Value)

	devRes := pred.Invoke(predict.Context{
		Flags: map[string]string{"env": "staging"},
	})
	assertx.Len(t, devRes.Items, 2)
	assert.Equal(t, "dev-cluster", devRes.Items[0].Value)
}

func TestMultiParts(t *testing.T) {
	t.Parallel()

	t.Run("first segment completion", func(t *testing.T) {
		t.Parallel()

		pred := predict.MultiParts(",", func(c predict.Context) predict.Predictor {
			return predict.Values("apple", "apricot", "banana")
		})

		result := pred.Invoke(predict.Context{
			ToComplete: "ap",
		})

		assertx.Len(t, result.Items, 2)
		assert.Equal(t, "apple", result.Items[0].Value)
		assert.Equal(t, "apricot", result.Items[1].Value)
	})

	t.Run("second segment completion with prefix retention", func(t *testing.T) {
		t.Parallel()

		pred := predict.MultiParts(",", func(c predict.Context) predict.Predictor {
			assert.Equal(t, []string{"apple"}, c.Parts)

			return predict.Values("banana", "berry", "cherry")
		})

		result := pred.Invoke(predict.Context{
			ToComplete: "apple,b",
		})

		assertx.Len(t, result.Items, 2)
		assert.Equal(t, "apple,banana", result.Items[0].Value)
		assert.Equal(t, "apple,berry", result.Items[1].Value)
		assert.False(t, result.Directive.Has(predict.DirectiveNoSpace))
	})

	t.Run("key value pair with equals delimiter", func(t *testing.T) {
		t.Parallel()

		pred := predict.MultiParts("=", func(c predict.Context) predict.Predictor {
			if len(c.Parts) == 0 {
				return predict.Values("port", "host", "timeout")
			}

			if c.Parts[0] == "port" {
				return predict.Values("8080", "9090", "3000")
			}

			return predict.Values("default")
		})

		result := pred.Invoke(predict.Context{
			ToComplete: "port=",
		})

		assertx.Len(t, result.Items, 3)
		assert.Equal(t, "port=8080", result.Items[0].Value)
		assert.Equal(t, "port=9090", result.Items[1].Value)
		assert.Equal(t, "port=3000", result.Items[2].Value)
		assert.False(t, result.Directive.Has(predict.DirectiveNoSpace))
	})

	t.Run("leading delimiter is preserved", func(t *testing.T) {
		t.Parallel()

		pred := predict.MultiParts("/", func(predict.Context) predict.Predictor {
			return predict.Values("etc", "var")
		})

		result := pred.Invoke(predict.Context{
			ToComplete: "/et",
		})

		assert.Equal(t, []string{"/etc"}, itemValues(result.Items))
	})
}

func TestMultiParts_PartialCandidatesGetNoSpace(t *testing.T) {
	t.Parallel()

	pred := predict.MultiParts(":", func(predict.Context) predict.Predictor {
		return predict.Values("api:", "web:")
	})

	result := pred.Invoke(predict.Context{})

	assert.True(t, result.Directive.Has(predict.DirectiveNoSpace))
}

func TestMultiParts_MiddlePartialCandidatesGetNoSpace(t *testing.T) {
	t.Parallel()

	pred := threePartPredictor()

	result := pred.Invoke(predict.Context{ToComplete: "eu:"})

	assert.Equal(t, []string{"eu:c1:", "eu:c2:"}, itemValues(result.Items))
	assert.True(t, result.Directive.Has(predict.DirectiveNoSpace))
}

func TestMultiParts_FinishedValueGetsSpace(t *testing.T) {
	t.Parallel()

	pred := imagePredictor()

	result := pred.Invoke(predict.Context{ToComplete: "api-gateway:"})

	assert.Equal(t, []string{"api-gateway:v1", "api-gateway:v10", "api-gateway:latest"}, itemValues(result.Items))
	assert.False(t, result.Directive.Has(predict.DirectiveNoSpace))
}

func TestMultiParts_MixedCandidatesFollowSegmentDirective(t *testing.T) {
	t.Parallel()

	pred := predict.MultiParts(":", func(predict.Context) predict.Predictor {
		return predict.Values("api:", "local")
	})

	result := pred.Invoke(predict.Context{})

	assert.False(t, result.Directive.Has(predict.DirectiveNoSpace))
}

func TestMultiParts_MixedCandidatesNarrowedByIncludeGetNoSpace(t *testing.T) {
	t.Parallel()

	pred := predict.MultiParts(":", func(predict.Context) predict.Predictor {
		return predict.Values("api:", "local")
	}).Include("api:latest")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []string{"api:"}, itemValues(result.Items))
	assert.True(t, result.Directive.Has(predict.DirectiveNoSpace))
}

func TestMultiParts_MixedCandidatesNarrowedByTypingGetNoSpace(t *testing.T) {
	t.Parallel()

	pred := predict.MultiParts(":", func(predict.Context) predict.Predictor {
		return predict.Values("api:", "local")
	})

	result := pred.Invoke(predict.Context{ToComplete: "a"})

	assert.Equal(t, []string{"api:"}, itemValues(result.Items))
	assert.True(t, result.Directive.Has(predict.DirectiveNoSpace))
}

func TestMultiParts_NoCandidatesAddNoSpace(t *testing.T) {
	t.Parallel()

	pred := imagePredictor()

	result := pred.Invoke(predict.Context{ToComplete: "api-gateway:x"})

	assert.Zero(t, result.Items)
	assert.False(t, result.Directive.Has(predict.DirectiveNoSpace))
}

func TestBatch(t *testing.T) {
	t.Parallel()

	t.Run("items and directives aggregation", func(t *testing.T) {
		t.Parallel()

		pred1 := predict.Values("apple", "banana")
		pred2 := predict.Values("banana", "cherry").NoSpace()

		result := predict.Batch(pred1, pred2).Invoke(predict.Context{})

		assertx.Len(t, result.Items, 3)
		assert.Equal(t, "apple", result.Items[0].Value)
		assert.Equal(t, "banana", result.Items[1].Value)
		assert.Equal(t, "cherry", result.Items[2].Value)
		assert.True(t, result.Directive.Has(predict.DirectiveNoFileCompletion))
		assert.True(t, result.Directive.Has(predict.DirectiveNoSpace))
	})

	t.Run("first member usage hint wins", func(t *testing.T) {
		t.Parallel()

		pred := predict.Batch(
			predict.Values("a").Usage("first hint"),
			predict.Values("b").Usage("second hint"),
		)

		result := pred.Invoke(predict.Context{})

		assert.Equal(t, "first hint", result.Usage)
	})

	t.Run("NoSpace on first member survives second", func(t *testing.T) {
		t.Parallel()

		pred := predict.Batch(
			predict.Values("a").NoSpace(),
			predict.Values("b"),
		)

		result := pred.Invoke(predict.Context{})

		assert.Equal(t, predict.DirectiveNoFileCompletion|predict.DirectiveNoSpace, result.Directive)
	})
}

func TestCombinators(t *testing.T) {
	t.Parallel()

	t.Run("prefix modifier", func(t *testing.T) {
		t.Parallel()

		pred := predict.Values("v1.0", "v2.0").Prefix("release-")

		result := pred.Invoke(predict.Context{})

		assertx.Len(t, result.Items, 2)
		assert.Equal(t, "release-v1.0", result.Items[0].Value)
		assert.Equal(t, "release-v2.0", result.Items[1].Value)
	})

	t.Run("suffix modifier", func(t *testing.T) {
		t.Parallel()

		pred := predict.Values("usr", "etc", "var").Suffix("/")

		result := pred.Invoke(predict.Context{})

		assertx.Len(t, result.Items, 3)
		assert.Equal(t, "usr/", result.Items[0].Value)
		assert.Equal(t, "etc/", result.Items[1].Value)
		assert.Equal(t, "var/", result.Items[2].Value)
	})

	t.Run("repeated suffix appends in order", func(t *testing.T) {
		t.Parallel()

		pred := predict.Values("x").Suffix("a").Suffix("b")

		result := pred.Invoke(predict.Context{})

		assert.Equal(t, []string{"xab"}, itemValues(result.Items))
	})

	t.Run("repeated prefix prepends in order", func(t *testing.T) {
		t.Parallel()

		pred := predict.Values("x").Prefix("b").Prefix("a")

		result := pred.Invoke(predict.Context{})

		assert.Equal(t, []string{"abx"}, itemValues(result.Items))
	})

	t.Run("usage message", func(t *testing.T) {
		t.Parallel()

		pred := predict.Values("main", "staging").Usage("Select deployment branch")

		result := pred.Invoke(predict.Context{})

		assert.Equal(t, "Select deployment branch", result.Usage)
	})

	t.Run("usagef message with formatting", func(t *testing.T) {
		t.Parallel()

		pred := predict.Values("main", "staging").Usagef("target cluster in %s (%d total)", "production", 2)

		result := pred.Invoke(predict.Context{})

		assert.Equal(t, "target cluster in production (2 total)", result.Usage)
	})

	t.Run("usagef message", func(t *testing.T) {
		t.Parallel()

		pred := predict.Values("main", "staging").Usagef("target pod in %s/%s", "staging", "backend")

		result := pred.Invoke(predict.Context{})

		assert.Equal(t, "target pod in staging/backend", result.Usage)
	})

	t.Run("style modifier", func(t *testing.T) {
		t.Parallel()

		pred := predict.Values("feat", "fix").Style("yellow")

		result := pred.Invoke(predict.Context{})

		assert.Equal(t, "yellow", result.Items[0].Style)
		assert.Equal(t, "yellow", result.Items[1].Style)
	})

	t.Run("directive modifiers NoSpace and KeepOrder", func(t *testing.T) {
		t.Parallel()

		pred := predict.Values("a", "b").NoSpace().KeepOrder()

		result := pred.Invoke(predict.Context{})

		assert.True(t, result.Directive.Has(predict.DirectiveNoSpace))
		assert.True(t, result.Directive.Has(predict.DirectiveKeepOrder))
		assert.True(t, result.Directive.Has(predict.DirectiveNoFileCompletion))
	})

	t.Run("NoSpace keeps DirectiveNoFileCompletion", func(t *testing.T) {
		t.Parallel()

		result := predict.Values("a", "b").NoSpace().Invoke(predict.Context{})

		assert.Equal(t, predict.DirectiveNoFileCompletion|predict.DirectiveNoSpace, result.Directive)
	})

	t.Run("filter matching smart case", func(t *testing.T) {
		t.Parallel()

		pred := predict.Values("PostgreSQL", "postgres-dev", "MySQL", "mongo")

		resLower := pred.FilterText("post").Invoke(predict.Context{})

		assertx.Len(t, resLower.Items, 2)
		assert.Equal(t, "PostgreSQL", resLower.Items[0].Value)
		assert.Equal(t, "postgres-dev", resLower.Items[1].Value)

		// Uppercase matches case-sensitively
		resUpper := pred.FilterText("Post").Invoke(predict.Context{})

		assertx.Len(t, resUpper.Items, 1)
		assert.Equal(t, "PostgreSQL", resUpper.Items[0].Value)
	})

	t.Run("filter modifier explicit query", func(t *testing.T) {
		t.Parallel()

		pred := predict.Values("cat", "caterpillar", "dog").FilterText("cat")

		result := pred.Invoke(predict.Context{})

		assertx.Len(t, result.Items, 2)
		assert.Equal(t, "cat", result.Items[0].Value)
		assert.Equal(t, "caterpillar", result.Items[1].Value)
	})

	t.Run("static items bypass timeout machinery", func(t *testing.T) {
		t.Parallel()

		pred := predict.Values("a", "b").Timeout(time.Millisecond)

		result := pred.Invoke(predict.Context{})

		assertx.Len(t, result.Items, 2)
		assert.Equal(t, "a", result.Items[0].Value)
		assert.Equal(t, "b", result.Items[1].Value)
	})
}

func TestTimeout(t *testing.T) {
	t.Parallel()

	t.Run("default timeout applies to slow callback", func(t *testing.T) {
		t.Parallel()

		pred := predict.Callback(func(c predict.Context) predict.Predictor {
			time.Sleep(350 * time.Millisecond)

			return predict.Values("delayed-item")
		})

		start := time.Now()
		result := pred.Invoke(predict.Context{})
		elapsed := time.Since(start)

		assertx.GreaterOrEqual(t, elapsed, 200*time.Millisecond, "expected to wait at least default timeout")
		assertx.Less(t, elapsed, 400*time.Millisecond, "expected not to wait for full sleep duration")
		assert.Zero(t, result.Items)
		assert.Equal(t, predict.DirectiveNoFileCompletion, result.Directive)
	})

	t.Run("custom timeout with fallback predictor", func(t *testing.T) {
		t.Parallel()

		pred := predict.Callback(func(c predict.Context) predict.Predictor {
			time.Sleep(200 * time.Millisecond)

			return predict.Values("slow-remote-item")
		}).Timeout(30*time.Millisecond, predict.Values("fallback-item"))

		start := time.Now()
		result := pred.Invoke(predict.Context{})
		elapsed := time.Since(start)

		assertx.GreaterOrEqual(t, elapsed, 25*time.Millisecond, "expected to wait for custom timeout")
		assertx.Less(t, elapsed, 150*time.Millisecond, "expected to return before callback completes")
		assertx.Len(t, result.Items, 1)
		assert.Equal(t, "fallback-item", result.Items[0].Value)
	})

	t.Run("custom timeout without fallback returns empty items", func(t *testing.T) {
		t.Parallel()

		pred := predict.Callback(func(c predict.Context) predict.Predictor {
			time.Sleep(200 * time.Millisecond)

			return predict.Values("slow-remote-item")
		}).Timeout(30 * time.Millisecond)

		start := time.Now()
		result := pred.Invoke(predict.Context{})
		elapsed := time.Since(start)

		assertx.GreaterOrEqual(t, elapsed, 25*time.Millisecond, "expected to wait for custom timeout")
		assertx.Less(t, elapsed, 150*time.Millisecond, "expected to return before callback completes")
		assert.Zero(t, result.Items)
		assert.Equal(t, predict.DirectiveNoFileCompletion, result.Directive)
	})

	t.Run("disabled timeout allows slow execution", func(t *testing.T) {
		t.Parallel()

		pred := predict.Callback(func(c predict.Context) predict.Predictor {
			time.Sleep(280 * time.Millisecond)

			return predict.Values("unbounded-item")
		}).Timeout(-1)

		result := pred.Invoke(predict.Context{})

		assertx.Len(t, result.Items, 1)
		assert.Equal(t, "unbounded-item", result.Items[0].Value)
	})

	t.Run("fast callback finishes before timeout", func(t *testing.T) {
		t.Parallel()

		pred := predict.Callback(func(c predict.Context) predict.Predictor {
			return predict.Values("instant-item")
		})

		start := time.Now()
		result := pred.Invoke(predict.Context{})
		elapsed := time.Since(start)

		assertx.Less(t, elapsed, 50*time.Millisecond, "expected instant execution")
		assertx.Len(t, result.Items, 1)
		assert.Equal(t, "instant-item", result.Items[0].Value)
	})

	t.Run("panics on multiple alternative predictors", func(t *testing.T) {
		t.Parallel()

		pred := predict.Values("base")

		assertx.PanicsWithValue(t, "predict: Timeout accepts at most 1 alternative predictor", func() {
			pred.Timeout(50*time.Millisecond, predict.Values("alt1"), predict.Values("alt2"))
		})
	})

	t.Run("slow batch falls back to alternative", func(t *testing.T) {
		t.Parallel()

		pred := predict.Batch(blockingCallback(t)).Timeout(time.Millisecond, predict.Values("fallback"))

		result := pred.Invoke(predict.Context{})

		assert.Equal(t, []string{"fallback"}, itemValues(result.Items))
	})

	t.Run("slow MultiParts falls back to alternative", func(t *testing.T) {
		t.Parallel()

		slow := blockingCallback(t)
		pred := predict.MultiParts(",", func(predict.Context) predict.Predictor {
			return slow
		}).Timeout(time.Millisecond, predict.Values("fallback"))

		result := pred.Invoke(predict.Context{})

		assert.Equal(t, []string{"fallback"}, itemValues(result.Items))
	})

	t.Run("panicking callback re-panics with same value", func(t *testing.T) {
		t.Parallel()

		pred := predict.Callback(func(predict.Context) predict.Predictor {
			panic("callback boom")
		})

		assertx.PanicsWithValue(t, "callback boom", func() {
			pred.Invoke(predict.Context{})
		})
	})
}

func TestTimeout_AlternativeKeepsItsModifiers(t *testing.T) {
	t.Parallel()

	alternative := predict.Values("a1", "b1").Tag("alt").Usage("alt usage").Prefix("x-").Exclude("x-b1")
	pred := blockingCallback(t).Timeout(time.Millisecond, alternative)

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "x-a1", Display: "a1", Tag: "alt"}}, result.Items)
	assert.Equal(t, "alt usage", result.Usage)
}

func TestTimeout_OuterModifiersApplyOnTopOfAlternative(t *testing.T) {
	t.Parallel()

	pred := blockingCallback(t).Timeout(time.Millisecond, predict.Values("a").Prefix("in-")).Prefix("out-")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "out-in-a", Display: "a"}}, result.Items)
}

func TestTimeout_MultiPartsAlternativeIsNotFilteredAgain(t *testing.T) {
	t.Parallel()

	alternative := predict.MultiParts(":", func(predict.Context) predict.Predictor {
		return predict.Values("aa", "zz").FilterText("z")
	})
	pred := blockingCallback(t).Timeout(time.Millisecond, alternative)

	result := pred.Invoke(predict.Context{ToComplete: "k:a"})

	assert.Equal(t, []predict.Item{{Value: "k:zz", Display: "zz"}}, result.Items)
}

func TestInclude(t *testing.T) {
	t.Parallel()

	pred := predict.Values("apple", "banana", "cherry").Include("cherry", "apple")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "apple", Display: "apple"}, {Value: "cherry", Display: "cherry"}}, result.Items)
	assert.Equal(t, []string{"apple", "cherry"}, pred.Raw())
}

func TestInclude_IgnoresDisplay(t *testing.T) {
	t.Parallel()

	pred := predict.Items(
		predict.Item{Value: "a", Display: "apple", Description: "fruit"},
		predict.Item{Value: "b", Display: "banana"},
	).Include("apple", "b")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "b", Display: "banana"}}, result.Items)
	assert.Equal(t, []string{"b"}, pred.Raw())
}

func TestInclude_Callback(t *testing.T) {
	t.Parallel()

	pred := predict.Callback(func(predict.Context) predict.Predictor {
		return predict.Values("apple", "banana")
	}).Include("banana")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "banana", Display: "banana"}}, result.Items)
}

func TestInclude_Batch(t *testing.T) {
	t.Parallel()

	pred := predict.Batch(predict.Values("apple", "banana"), predict.Values("cherry")).Include("banana", "cherry")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "banana", Display: "banana"}, {Value: "cherry", Display: "cherry"}}, result.Items)
}

func TestInclude_MultiParts(t *testing.T) {
	t.Parallel()

	pred := predict.MultiParts(",", func(predict.Context) predict.Predictor {
		return predict.Values("apple", "banana")
	}).Include("banana")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "banana", Display: "banana"}}, result.Items)
}

func TestInclude_TimeoutAlternative(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})

	t.Cleanup(func() { close(release) })

	slow := predict.Callback(func(predict.Context) predict.Predictor {
		<-release

		return predict.None()
	})
	pred := slow.Timeout(time.Millisecond, predict.Values("apple", "banana")).Include("apple")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "apple", Display: "apple"}}, result.Items)
}

func TestInclude_CallsNarrow(t *testing.T) {
	t.Parallel()

	pred := predict.Values("apple", "banana", "cherry").Include("apple", "banana").Include("banana", "cherry")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "banana", Display: "banana"}}, result.Items)
	assert.Equal(t, []string{"banana"}, pred.Raw())
}

func TestInclude_NoValuesKeepsNothing(t *testing.T) {
	t.Parallel()

	pred := predict.Values("apple", "banana").Include()

	result := pred.Invoke(predict.Context{})

	assert.Zero(t, result.Items)
	assert.Equal(t, []string{}, pred.Raw())
}

func TestInclude_NilSliceKeepsNothing(t *testing.T) {
	t.Parallel()

	var allowed []string

	pred := predict.Values("apple", "banana").Include(allowed...)

	result := pred.Invoke(predict.Context{})

	assert.Zero(t, result.Items)
}

func TestInclude_WithExclude(t *testing.T) {
	t.Parallel()

	pred := predict.Values("apple", "banana", "cherry").Include("apple", "banana").Exclude("apple")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "banana", Display: "banana"}}, result.Items)
	assert.Equal(t, []string{"banana"}, pred.Raw())
}

func TestInclude_AfterPrefix(t *testing.T) {
	t.Parallel()

	pred := predict.Values("1", "2").Prefix("v").Include("v1", "2")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "v1", Display: "1"}}, result.Items)
	assert.Equal(t, []string{"1"}, pred.Raw())
}

func TestInclude_MultiPartsMatchesWholeValue(t *testing.T) {
	t.Parallel()

	pred := predict.MultiParts(":", func(predict.Context) predict.Predictor {
		return predict.Values("latest", "v1")
	}).Include("api:latest", "v1")

	result := pred.Invoke(predict.Context{ToComplete: "api:"})

	assert.Equal(t, []predict.Item{{Value: "api:latest", Display: "latest"}}, result.Items)
}

func TestInclude_ValueNotProducedIsNotOffered(t *testing.T) {
	t.Parallel()

	pred := predict.Values("apple", "banana").Include("banana", "durian")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "banana", Display: "banana"}}, result.Items)
	assert.Equal(t, []string{"banana"}, pred.Raw())
}

func TestInclude_NoneProducedOffersNothing(t *testing.T) {
	t.Parallel()

	pred := predict.Values("apple", "banana").Include("durian")

	result := pred.Invoke(predict.Context{})

	assert.Zero(t, result.Items)
	assert.Equal(t, []string{}, pred.Raw())
}

func TestInclude_MultiPartsKeepsPartialLeadingToValue(t *testing.T) {
	t.Parallel()

	pred := imagePredictor().Include("api-gateway:v10")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "api-gateway:", Display: "api-gateway:"}}, result.Items)
	assert.True(t, result.Directive.Has(predict.DirectiveNoSpace))
}

func TestInclude_MultiPartsKeepsPartialWhileTyping(t *testing.T) {
	t.Parallel()

	pred := imagePredictor().Include("api-gateway:v10")

	result := pred.Invoke(predict.Context{ToComplete: "a"})

	assert.Equal(t, []predict.Item{{Value: "api-gateway:", Display: "api-gateway:"}}, result.Items)
}

func TestInclude_MultiPartsLastSegmentDropsValuePrefix(t *testing.T) {
	t.Parallel()

	pred := imagePredictor().Include("api-gateway:v10")

	result := pred.Invoke(predict.Context{ToComplete: "api-gateway:v1"})

	assert.Equal(t, []predict.Item{{Value: "api-gateway:v10", Display: "v10"}}, result.Items)
	assert.False(t, result.Directive.Has(predict.DirectiveNoSpace))
}

func TestInclude_MultiPartsMiddleSegmentKeepsPartial(t *testing.T) {
	t.Parallel()

	pred := threePartPredictor().Include("eu:c2:n1")

	result := pred.Invoke(predict.Context{ToComplete: "eu:"})

	assert.Equal(t, []predict.Item{{Value: "eu:c2:", Display: "c2:"}}, result.Items)
	assert.True(t, result.Directive.Has(predict.DirectiveNoSpace))
}

func TestInclude_MultiPartsListsWithoutCommonValueKeepNoPartial(t *testing.T) {
	t.Parallel()

	pred := imagePredictor().Include("api-gateway:v1").Include("api-gateway:latest")

	result := pred.Invoke(predict.Context{})

	assert.Zero(t, result.Items)
}

func TestInclude_MultiPartsListsWithCommonValueKeepPartial(t *testing.T) {
	t.Parallel()

	pred := imagePredictor().Include("api-gateway:v1", "auth:latest").Include("auth:latest")

	result := pred.Invoke(predict.Context{})

	assert.Equal(t, []predict.Item{{Value: "auth:", Display: "auth:"}}, result.Items)
}

func TestInclude_MultiPartsValueNotProducedDeadEnds(t *testing.T) {
	t.Parallel()

	pred := imagePredictor().Include("api-gateway:v9")

	result := pred.Invoke(predict.Context{ToComplete: "api-gateway:"})

	assert.Zero(t, result.Items)
}

func TestInclude_MultiPartsExcludedPartialIsRemoved(t *testing.T) {
	t.Parallel()

	pred := imagePredictor().Include("api-gateway:v1").Exclude("api-gateway:")

	result := pred.Invoke(predict.Context{})

	assert.Zero(t, result.Items)
}

func TestInclude_WrappedMultiPartsMatchesWholeValues(t *testing.T) {
	t.Parallel()

	pred := predict.Callback(func(predict.Context) predict.Predictor {
		return imagePredictor()
	}).Include("api-gateway:v1")

	result := pred.Invoke(predict.Context{})

	assert.Zero(t, result.Items)
}

func TestInclude_MultiPartsRawIsEmpty(t *testing.T) {
	t.Parallel()

	pred := imagePredictor().Include("api-gateway:v1")

	values := pred.Raw()

	assert.Zero(t, values)
}

func TestPredictor_RawAndTag(t *testing.T) {
	t.Parallel()

	t.Run("Predictor Tag sets default group tag", func(t *testing.T) {
		t.Parallel()

		pred := predict.Values("val1", "val2").Tag("my-tag")
		result := pred.Invoke(predict.Context{})

		assertx.Len(t, result.Items, 2)
		assert.Equal(t, "my-tag", result.Items[0].Tag)
		assert.Equal(t, "my-tag", result.Items[1].Tag)
	})

	t.Run("Predictor Raw returns items values when raw slice empty", func(t *testing.T) {
		t.Parallel()

		pred := predict.Items(predict.NewItem("item1", "d1"), predict.NewItem("item2", "d2"))

		assert.Equal(t, []string{"item1", "item2"}, pred.Raw())
	})
}

func TestKeyValueDescribed(t *testing.T) {
	t.Parallel()

	valuesByKey := map[string][]string{
		"http3": {"true", "false"},
		"admin": {"true", "false"},
	}
	descriptions := map[string]string{
		"http3": "Experimental HTTP/3 listener",
		"admin": "Experimental admin API",
	}
	pred := predict.KeyValueDescribed(valuesByKey, descriptions)

	resKeys := pred.Invoke(predict.Context{})

	assertx.Len(t, resKeys.Items, 2)
	assert.Equal(t, "admin=", resKeys.Items[0].Value)
	assert.Equal(t, "Experimental admin API", resKeys.Items[0].Description)
	assert.Equal(t, "http3=", resKeys.Items[1].Value)
	assert.Equal(t, "Experimental HTTP/3 listener", resKeys.Items[1].Description)
	assert.True(t, resKeys.Directive.Has(predict.DirectiveNoSpace))

	resValues := pred.Invoke(predict.Context{
		ToComplete: "http3=",
	})

	assertx.Len(t, resValues.Items, 2)
	assert.Equal(t, "http3=true", resValues.Items[0].Value)
	assert.Equal(t, "http3=false", resValues.Items[1].Value)
}

func TestKeyValueDescribed_EmptyDescriptionsMatchesKeyValue(t *testing.T) {
	t.Parallel()

	valuesByKey := map[string][]string{
		"team": {"core", "infra"},
	}

	resKeys := predict.KeyValueDescribed(valuesByKey, nil).Invoke(predict.Context{})

	assertx.Len(t, resKeys.Items, 1)
	assert.Equal(t, "team=", resKeys.Items[0].Value)
	assert.Equal(t, "", resKeys.Items[0].Description)
	assert.True(t, resKeys.Directive.Has(predict.DirectiveNoSpace))
}

// branchPredictor computes its two candidates in a callback.
func branchPredictor() predict.Predictor {
	return predict.Callback(func(predict.Context) predict.Predictor {
		return predict.Values("main", "next")
	})
}

// tagPredictor completes name:tag values.
func tagPredictor() predict.Predictor {
	return predict.MultiParts(":", func(predictContext predict.Context) predict.Predictor {
		if len(predictContext.Parts) == 0 {
			return predict.Values("web:")
		}

		return predict.Values("v1", "v2")
	})
}

func invokeWord(pred predict.Predictor, word string) predict.Result {
	return pred.Invoke(predict.Context{ToComplete: word})
}

// assertOffers asserts the exact candidate values and directive for word.
func assertOffers(t *testing.T, pred predict.Predictor, word string, directive predict.Directive, values ...string) {
	t.Helper()

	result := invokeWord(pred, word)

	offered := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })

	assert.Equal(t, values, offered, "word %q", word)
	assert.Equal(t, directive, result.Directive, "word %q", word)
}

// assertOffersNothing asserts that word gets no candidates, with directive.
func assertOffersNothing(t *testing.T, pred predict.Predictor, word string, directive predict.Directive) {
	t.Helper()

	result := invokeWord(pred, word)

	assertx.Len(t, result.Items, 0, "word %q", word)
	assert.Equal(t, directive, result.Directive, "word %q", word)
}

// assertHeads checks a predictor of main and next under Prefix("heads/").
func assertHeads(t *testing.T, pred predict.Predictor) {
	t.Helper()

	noFile := predict.DirectiveNoFileCompletion

	assertOffers(t, pred, "", noFile, "heads/main", "heads/next")
	assertOffers(t, pred, "he", noFile, "heads/main", "heads/next")
	assertOffers(t, pred, "heads/", noFile, "heads/main", "heads/next")
	assertOffers(t, pred, "heads/m", noFile, "heads/main")
	assertOffersNothing(t, pred, "zz", noFile)
}

// assertTags checks a name:tag predictor under Prefix("x/").
func assertTags(t *testing.T, pred predict.Predictor) {
	t.Helper()

	noFile := predict.DirectiveNoFileCompletion
	partial := noFile | predict.DirectiveNoSpace

	assertOffers(t, pred, "", partial, "x/web:")
	assertOffers(t, pred, "x", partial, "x/web:")
	assertOffers(t, pred, "x/", partial, "x/web:")
	assertOffers(t, pred, "x/w", partial, "x/web:")
	assertOffers(t, pred, "x/web:", noFile, "x/web:v1", "x/web:v2")
	assertOffersNothing(t, pred, "web:", noFile)
}

// TestPrefix_TypedWord covers predictor × typed word.
//   - predictor: callback, batch, Timeout alternative, MultiParts, Timeout with
//     a MultiParts alternative, callback returning a MultiParts, nested
//     prefixes, repeated prefixes, Timeout alternative with its own prefix
//     (file predictors are in TestFiles_Prefix and TestDirs_Prefix)
//   - typed word: empty, part of the prefix, the whole prefix, prefix and
//     value, no match, a bare quote (MultiParts), the inner prefix alone
//     (repeated prefixes)
func TestPrefix_TypedWord(t *testing.T) {
	t.Parallel()

	noFile := predict.DirectiveNoFileCompletion

	t.Run("callback", func(t *testing.T) {
		t.Parallel()

		assertHeads(t, branchPredictor().Prefix("heads/"))
	})

	t.Run("batch", func(t *testing.T) {
		t.Parallel()

		pred := predict.Batch(predict.Values("main"), predict.Values("next")).Prefix("heads/")

		assertHeads(t, pred)
	})

	t.Run("timeout alternative", func(t *testing.T) {
		t.Parallel()

		pred := blockingCallback(t).Timeout(time.Millisecond, predict.Values("main", "next")).Prefix("heads/")

		assertHeads(t, pred)
	})

	t.Run("multiparts", func(t *testing.T) {
		t.Parallel()

		assertTags(t, tagPredictor().Prefix("x/"))
		assertOffers(t, tagPredictor().Prefix("x/"), `"`, noFile|predict.DirectiveNoSpace, "x/web:")
		assertOffers(t, tagPredictor().Prefix("x/"), `'`, noFile|predict.DirectiveNoSpace, "x/web:")
		assertOffersNothing(t, tagPredictor().Prefix("x/"), "w", noFile)
	})

	t.Run("timeout with a multiparts alternative", func(t *testing.T) {
		t.Parallel()

		pred := blockingCallback(t).Timeout(time.Millisecond, tagPredictor()).Prefix("x/")

		assertTags(t, pred)
		// The alternative saw only partial candidates for "w", and its
		// directive is kept when the outer prefix drops them.
		assertOffersNothing(t, pred, "w", noFile|predict.DirectiveNoSpace)
	})

	t.Run("callback returning a multiparts", func(t *testing.T) {
		t.Parallel()

		pred := predict.Callback(func(predict.Context) predict.Predictor {
			return tagPredictor()
		}).Prefix("x/")

		assertTags(t, pred)
		assertOffersNothing(t, pred, "w", noFile|predict.DirectiveNoSpace)
	})

	t.Run("multiparts with a usage hint keeps it on no match", func(t *testing.T) {
		t.Parallel()

		pred := predict.MultiParts(":", func(predict.Context) predict.Predictor {
			return predict.Values("v1").Usage("Image tag")
		}).Prefix("x/")

		result := invokeWord(pred, "web:")

		assertx.Len(t, result.Items, 0)
		assert.Equal(t, noFile, result.Directive)
		assert.Equal(t, "Image tag", result.Usage)
	})

	t.Run("multiparts with an include list", func(t *testing.T) {
		t.Parallel()

		pred := tagPredictor().Prefix("x/").Include("x/web:v1")

		assertOffers(t, pred, "x/w", noFile|predict.DirectiveNoSpace, "x/web:")
		assertOffers(t, pred, "x/web:", noFile, "x/web:v1")
	})

	t.Run("nested prefixes", func(t *testing.T) {
		t.Parallel()

		pred := predict.Callback(func(predict.Context) predict.Predictor {
			return predict.Values("main", "next").Prefix("b/")
		}).Prefix("a/")

		assertOffers(t, pred, "", noFile, "a/b/main", "a/b/next")
		assertOffers(t, pred, "a", noFile, "a/b/main", "a/b/next")
		assertOffers(t, pred, "a/", noFile, "a/b/main", "a/b/next")
		assertOffers(t, pred, "a/b/", noFile, "a/b/main", "a/b/next")
		assertOffers(t, pred, "a/b/n", noFile, "a/b/next")
		assertOffersNothing(t, pred, "zz", noFile)
	})

	t.Run("repeated prefixes", func(t *testing.T) {
		t.Parallel()

		pred := branchPredictor().Prefix("b/").Prefix("a/")

		assertOffers(t, pred, "", noFile, "a/b/main", "a/b/next")
		assertOffers(t, pred, "a", noFile, "a/b/main", "a/b/next")
		assertOffers(t, pred, "a/", noFile, "a/b/main", "a/b/next")
		assertOffers(t, pred, "a/b/", noFile, "a/b/main", "a/b/next")
		assertOffers(t, pred, "a/b/n", noFile, "a/b/next")
		assertOffersNothing(t, pred, "b/", noFile)
	})

	t.Run("timeout alternative with its own prefix", func(t *testing.T) {
		t.Parallel()

		alternative := predict.Callback(func(predictContext predict.Context) predict.Predictor {
			return predict.Values("main", "next", "got-"+predictContext.ToComplete)
		}).Prefix("in-")
		pred := blockingCallback(t).Timeout(time.Millisecond, alternative).Prefix("out-")

		assertOffers(t, pred, "", noFile, "out-in-main", "out-in-next", "out-in-got-")
		assertOffers(t, pred, "out", noFile, "out-in-main", "out-in-next", "out-in-got-")
		assertOffers(t, pred, "out-in-", noFile, "out-in-main", "out-in-next", "out-in-got-")
		assertOffersNothing(t, pred, "zz", noFile)
		assertOffers(t, pred, "out-in-m", noFile, "out-in-main")
		assertOffers(t, pred, "out-in-got-", noFile, "out-in-got-got-")
	})
}

// TestPrefix_SmartCase covers dynamic predictor (callback, MultiParts) × the
// case of the typed word and of the prefix. A lower-case word matches in any
// case, and a word with capitals matches only exactly.
func TestPrefix_SmartCase(t *testing.T) {
	t.Parallel()

	noFile := predict.DirectiveNoFileCompletion

	t.Run("callback", func(t *testing.T) {
		t.Parallel()

		pred := branchPredictor().Prefix("Heads/")

		assertOffers(t, pred, "heads/m", noFile, "Heads/main")
		assertOffers(t, pred, "Heads/m", noFile, "Heads/main")
		assertOffersNothing(t, pred, "HEADS/m", noFile)
	})

	t.Run("multiparts", func(t *testing.T) {
		t.Parallel()

		assertOffersNothing(t, tagPredictor().Prefix("x/"), "X/web:", noFile)
		assertOffers(t, tagPredictor().Prefix("X/"), "x/web:", noFile, "X/web:v1", "X/web:v2")
		assertOffers(t, tagPredictor().Prefix("X/"), "X/web:", noFile, "X/web:v1", "X/web:v2")
		assertOffersNothing(t, tagPredictor().Prefix("X/"), "x/Web:", noFile)
	})
}

// TestPrefix_CallbackContext covers what a callback reads in
// Context.ToComplete for each typed word: part of the prefix, the whole prefix,
// prefix and value (lower-case and exact capitals), no match, rejected case.
func TestPrefix_CallbackContext(t *testing.T) {
	t.Parallel()

	seen := func(prefix, word string) string {
		var toComplete string

		pred := predict.Callback(func(predictContext predict.Context) predict.Predictor {
			toComplete = predictContext.ToComplete

			return predict.None()
		}).Prefix(prefix)
		invokeWord(pred, word)

		return toComplete
	}

	assert.Equal(t, "m", seen("heads/", "heads/m"))
	assert.Equal(t, "m", seen("Heads/", "Heads/m"))
	assert.Equal(t, "", seen("heads/", "he"))
	assert.Equal(t, "", seen("heads/", "heads/"))
	assert.Equal(t, "zz", seen("heads/", "zz"))
	assert.Equal(t, "HEADS/m", seen("heads/", "HEADS/m"))
}

// assertServices checks a predictor of main and next under Suffix(".service").
func assertServices(t *testing.T, pred predict.Predictor) {
	t.Helper()

	noFile := predict.DirectiveNoFileCompletion

	assertOffers(t, pred, "", noFile, "main.service", "next.service")
	assertOffers(t, pred, "ma", noFile, "main.service")
	assertOffers(t, pred, "main.ser", noFile, "main.service")
	assertOffers(t, pred, "main.service", noFile, "main.service")
	assertOffersNothing(t, pred, "main.x", noFile)
}

// TestSuffix_TypedWord covers predictor (callback, batch, Timeout alternative)
// × typed word: empty, part of the value, value and part of the suffix, the
// whole candidate, no match.
func TestSuffix_TypedWord(t *testing.T) {
	t.Parallel()

	t.Run("callback", func(t *testing.T) {
		t.Parallel()

		assertServices(t, branchPredictor().Suffix(".service"))
	})

	t.Run("batch", func(t *testing.T) {
		t.Parallel()

		pred := predict.Batch(predict.Values("main"), predict.Values("next")).Suffix(".service")

		assertServices(t, pred)
	})

	t.Run("timeout alternative", func(t *testing.T) {
		t.Parallel()

		pred := blockingCallback(t).Timeout(time.Millisecond, predict.Values("main", "next")).Suffix(".service")

		assertServices(t, pred)
	})
}

func TestFilterText_Callback(t *testing.T) {
	t.Parallel()

	noFile := predict.DirectiveNoFileCompletion

	assertOffers(t, branchPredictor().FilterText("n"), "m", noFile, "next")
	assertOffersNothing(t, branchPredictor().FilterText("zz"), "m", noFile)
}

// imagePredictor completes repository:tag values. Its first segment offers
// repositories without NoSpace, so the trailing-space rule is MultiParts' own.
func imagePredictor() predict.Predictor {
	return predict.MultiParts(":", func(predictContext predict.Context) predict.Predictor {
		if len(predictContext.Parts) == 0 {
			return predict.Values("api:", "api-gateway:", "auth:")
		}

		if predictContext.Parts[0] == "api-gateway" {
			return predict.Values("v1", "v10", "latest")
		}

		return predict.Values("latest")
	})
}

// threePartPredictor completes region:cluster:node values.
func threePartPredictor() predict.Predictor {
	return predict.MultiParts(":", func(predictContext predict.Context) predict.Predictor {
		switch len(predictContext.Parts) {
		case 0:
			return predict.Values("eu:", "us:")
		case 1:
			return predict.Values("c1:", "c2:")
		default:
			return predict.Values("n1", "n2")
		}
	})
}

// blockingCallback returns a callback that blocks until the test ends, so a
// Timeout on it always falls back to its alternative.
func blockingCallback(t *testing.T) predict.Predictor {
	t.Helper()

	release := make(chan struct{})

	t.Cleanup(func() { close(release) })

	return predict.Callback(func(predict.Context) predict.Predictor {
		<-release

		return predict.None()
	})
}
