package configengine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/decoder"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/configdata"
	"github.com/conga-sh/conga/internal/container"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/spec"
)

func TestIsConfigCandidate(t *testing.T) {
	t.Parallel()

	t.Run("generic config stem matches case-insensitively", func(t *testing.T) {
		t.Parallel()

		assert.True(t, isConfigCandidate("config", "server-precedence"))
		assert.True(t, isConfigCandidate("CONFIG", "server-precedence"))
	})

	t.Run("app-name stem matches case-insensitively", func(t *testing.T) {
		t.Parallel()

		assert.True(t, isConfigCandidate("server-precedence", "server-precedence"))
		assert.True(t, isConfigCandidate("Server-Precedence", "server-precedence"))
		assert.True(t, isConfigCandidate("cascading-app", "Cascading-App"))
	})

	t.Run("dot-prefixed stems are rejected", func(t *testing.T) {
		t.Parallel()

		assert.False(t, isConfigCandidate(".config", "server-precedence"))
		assert.False(t, isConfigCandidate(".server-precedence", "server-precedence"))
	})

	t.Run("rc-style stems are rejected", func(t *testing.T) {
		t.Parallel()

		assert.False(t, isConfigCandidate("server-precedencerc", "server-precedence"))
		assert.False(t, isConfigCandidate(".server-precedencerc", "server-precedence"))
	})

	t.Run("unrelated stems are rejected", func(t *testing.T) {
		t.Parallel()

		assert.False(t, isConfigCandidate("notes", "server-precedence"))
		assert.False(t, isConfigCandidate("config-backup", "server-precedence"))
	})

	t.Run("empty app name only matches the generic config stem", func(t *testing.T) {
		t.Parallel()

		assert.True(t, isConfigCandidate("config", ""))
		assert.False(t, isConfigCandidate("server-precedence", ""))
	})
}

func TestEnvCandidates_SingleValueKeepsSeparator(t *testing.T) {
	t.Setenv("CANDIDATE_SINGLE_CONFIG", "/tmp/x/a,b.json")

	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{EnvVars: []string{"CANDIDATE_SINGLE_CONFIG"}}}

	candidates := EnvCandidates("CANDIDATE_SINGLE_", cmd, true)

	assert.Equal(t, []string{filepath.FromSlash("/tmp/x/a,b.json")}, candidates)
}

func TestEnvCandidates_MultiValueSplitsOnSeparator(t *testing.T) {
	t.Setenv("CANDIDATE_MULTI_CONFIG", "/tmp/x/a.json, /tmp/x/b.json")

	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{IsSlice: true, Sep: ",", EnvVars: []string{"CANDIDATE_MULTI_CONFIG"}}}

	candidates := EnvCandidates("CANDIDATE_MULTI_", cmd, true)

	assert.Equal(t, []string{filepath.FromSlash("/tmp/x/a.json"), filepath.FromSlash("/tmp/x/b.json")}, candidates)
}

func TestEnvCandidates_ExpandsPaths(t *testing.T) {
	t.Setenv("CANDIDATE_CLEAN_CONFIG", "/tmp/./x/../a.json")

	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{EnvVars: []string{"CANDIDATE_CLEAN_CONFIG"}}}

	candidates := EnvCandidates("CANDIDATE_CLEAN_", cmd, true)

	assert.Equal(t, []string{filepath.FromSlash("/tmp/a.json")}, candidates)
}

func TestEnvCandidates_UnsetReturnsNil(t *testing.T) {
	t.Setenv("CANDIDATE_UNSET_CONFIG", "")

	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{EnvVars: []string{"CANDIDATE_UNSET_CONFIG"}}}

	candidates := EnvCandidates("CANDIDATE_UNSET_", cmd, true)

	assert.Equal(t, []string(nil), candidates)
}

func TestSkippedTargets_FlagSkipsEnvAndExplicit(t *testing.T) {
	t.Setenv("SKIPPED_FLAG_CONFIG", "/work/team.json")

	resolver := Resolver{EnvPrefix: "SKIPPED_FLAG_", Settings: spec.ConfigSettings{Explicit: "/etc/app.json"}}
	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{EnvVars: []string{"SKIPPED_FLAG_CONFIG"}}}

	skipped := resolver.SkippedTargets([]string{"/work/ci.json"}, cmd)

	assert.Equal(t, []string{filepath.FromSlash("/work/team.json"), filepath.FromSlash("/etc/app.json")}, skipped)
}

func TestSkippedTargets_EnvSkipsExplicit(t *testing.T) {
	t.Setenv("SKIPPED_ENV_CONFIG", "/work/team.json")

	resolver := Resolver{EnvPrefix: "SKIPPED_ENV_", Settings: spec.ConfigSettings{Explicit: "/etc/app.json"}}
	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{EnvVars: []string{"SKIPPED_ENV_CONFIG"}}}

	skipped := resolver.SkippedTargets(nil, cmd)

	assert.Equal(t, []string{filepath.FromSlash("/etc/app.json")}, skipped)
}

func TestSkippedTargets_MultiValueEnvSkippedPerPath(t *testing.T) {
	t.Setenv("SKIPPED_MULTI_CONFIG", "/work/a.json,/work/b.json")

	resolver := Resolver{EnvPrefix: "SKIPPED_MULTI_"}
	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{IsSlice: true, Sep: ",", EnvVars: []string{"SKIPPED_MULTI_CONFIG"}}}

	skipped := resolver.SkippedTargets([]string{"/work/ci.json"}, cmd)

	assert.Equal(t, []string{filepath.FromSlash("/work/a.json"), filepath.FromSlash("/work/b.json")}, skipped)
}

func TestSkippedTargets_ExplicitAloneSkipsNothing(t *testing.T) {
	t.Setenv("SKIPPED_EXPLICIT_CONFIG", "")

	resolver := Resolver{EnvPrefix: "SKIPPED_EXPLICIT_", Settings: spec.ConfigSettings{Explicit: "/etc/app.json"}}
	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{EnvVars: []string{"SKIPPED_EXPLICIT_CONFIG"}}}

	skipped := resolver.SkippedTargets(nil, cmd)

	assert.Equal(t, []string(nil), skipped)
}

func TestSkippedTargets_SearchTierNeverReported(t *testing.T) {
	t.Setenv("SKIPPED_TIER_CONFIG", "")

	resolver := Resolver{EnvPrefix: "SKIPPED_TIER_", Settings: spec.ConfigSettings{Tier: []string{"/etc/app"}}}
	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{EnvVars: []string{"SKIPPED_TIER_CONFIG"}}}

	skipped := resolver.SkippedTargets([]string{"/work/ci.json"}, cmd)

	assert.Equal(t, []string(nil), skipped)
}

func TestEnvKeys(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name              string
		cmd               *spec.Command
		decoderRegistered bool
		want              []string
	}{
		{name: "ConfigFile with env tag", cmd: &spec.Command{ConfigFileFlag: &spec.Flag{EnvVars: []string{"APP_CFG"}}}, decoderRegistered: true, want: []string{"APP_CFG"}},
		{name: "ConfigFile with derived variable", cmd: &spec.Command{ConfigFileFlag: &spec.Flag{EnvVars: []string{"PC_CONFIG"}}}, decoderRegistered: true, want: []string{"PC_CONFIG"}},
		{name: "ConfigFile with env excluded", cmd: &spec.Command{ConfigFileFlag: &spec.Flag{}}, decoderRegistered: true, want: nil},
		{name: "ConfigFile without decoder", cmd: &spec.Command{ConfigFileFlag: &spec.Flag{EnvVars: []string{"PC_CONFIG"}}}, decoderRegistered: false, want: []string{"PC_CONFIG"}},
		{name: "no ConfigFile, decoder registered", cmd: &spec.Command{}, decoderRegistered: true, want: []string{"PC_CONFIG"}},
		{name: "no ConfigFile, no decoder", cmd: &spec.Command{}, decoderRegistered: false, want: nil},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			keys := EnvKeys("PC_", testCase.cmd, testCase.decoderRegistered)

			assert.Equal(t, testCase.want, keys)
		})
	}
}

func TestEnvTargets(t *testing.T) {
	multi := func(name string) *spec.Command {
		return &spec.Command{ConfigFileFlag: &spec.Flag{IsSlice: true, Sep: ",", EnvVars: []string{name}}}
	}
	single := func(name string) *spec.Command {
		return &spec.Command{ConfigFileFlag: &spec.Flag{EnvVars: []string{name}}}
	}

	testCases := []struct {
		name        string
		cmd         *spec.Command
		prefix      string
		value       string
		want        []string
		wantKey     string
		wantMessage string
	}{
		{name: "multi trailing comma", cmd: multi("P_CONFIG"), value: "a,", wantKey: "P_CONFIG", wantMessage: `empty item in "a,"`},
		{name: "multi lone comma", cmd: multi("P_CONFIG"), value: ",", wantKey: "P_CONFIG", wantMessage: `empty item in ","`},
		{name: "multi blank", cmd: multi("P_CONFIG"), value: " ", wantKey: "P_CONFIG", wantMessage: "empty value"},
		{name: "multi splits and trims", cmd: multi("P_CONFIG"), value: "a.json, b.json", want: []string{"a.json", "b.json"}, wantKey: "P_CONFIG"},
		{name: "single blank", cmd: single("P_CONFIG"), value: " ", wantKey: "P_CONFIG", wantMessage: "empty value"},
		{name: "single reads comma as one path", cmd: single("P_CONFIG"), value: "a,", want: []string{"a,"}, wantKey: "P_CONFIG"},
		{name: "single trims", cmd: single("P_CONFIG"), value: " a.json", want: []string{"a.json"}, wantKey: "P_CONFIG"},
		{name: "no config-file field blank", cmd: &spec.Command{}, prefix: "P_", value: " ", wantKey: "P_CONFIG", wantMessage: "empty value"},
		{name: "empty variable is skipped", cmd: multi("P_CONFIG"), value: ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv("P_CONFIG", testCase.value)

			targets, envKey, err := EnvTargets(testCase.prefix, testCase.cmd, true)

			assert.Equal(t, testCase.want, targets)
			assert.Equal(t, testCase.wantKey, envKey)

			if testCase.wantMessage == "" {
				assert.NoError(t, err)

				return
			}

			assert.EqualError(t, err, testCase.wantMessage)

			assertx.NotErrorAs[*configError](t, err)

			resolverTargets, resolverKey, resolverErr := Resolver{EnvPrefix: testCase.prefix}.EnvTargets(testCase.cmd)
			if testCase.cmd.ConfigFileFlag != nil {
				assert.Equal(t, targets, resolverTargets)
				assert.Equal(t, envKey, resolverKey)
				assert.EqualError(t, resolverErr, testCase.wantMessage)
			}
		})
	}
}

func TestResolverResolve_EnvTargetsErrorIsRaw(t *testing.T) {
	t.Setenv("RAW_CONFIG", "a.json,")

	resolver := Resolver{EnvPrefix: "RAW_", Registry: NewRegistry()}
	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{IsSlice: true, Sep: ",", EnvVars: []string{"RAW_CONFIG"}}}

	_, _, _, err := resolver.Resolve(nil, cmd) //nolint:dogsled // only the raw error is asserted

	assert.EqualError(t, err, `empty item in "a.json,"`)

	assertx.NotErrorAs[*configError](t, err)

	assert.Equal(t, []string(nil), EnvCandidates("RAW_", cmd, true))
	assert.Equal(t, []string(nil), resolver.SkippedTargets(nil, cmd))
}

func TestSkippedTargets_MalformedEnvIsNotListedWhenFlagOverrides(t *testing.T) {
	t.Setenv("SKIPMAL_CONFIG", "a.json,")

	resolver := Resolver{EnvPrefix: "SKIPMAL_", Settings: spec.ConfigSettings{}}
	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{IsSlice: true, Sep: ",", EnvVars: []string{"SKIPMAL_CONFIG"}}}

	skipped := resolver.SkippedTargets([]string{"/work/ci.json"}, cmd)

	assert.Equal(t, []string(nil), skipped)
}

func testJSONRegistry(t *testing.T) *Registry {
	t.Helper()

	registry := NewRegistry()
	registry.Register(".json", func(data []byte) (*decoder.Object, error) {
		object := decoder.NewObject()

		text := strings.TrimSpace(string(data))
		if text == "INVALID" {
			return nil, errors.New("bad syntax")
		}

		if text != "" {
			for pair := range strings.SplitSeq(text, "\n") {
				key, value, ok := strings.Cut(pair, "=")
				if !ok {
					continue
				}

				object.Set(strings.TrimSpace(key)).String(strings.TrimSpace(value))
			}
		}

		return object, nil
	})

	return registry
}

func writeResolveFixture(t *testing.T, dir, name, content string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	assert.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	return path
}

func TestResolver_EffectiveSearchPaths(t *testing.T) {
	t.Parallel()

	t.Run("author tier wins", func(t *testing.T) {
		t.Parallel()

		resolver := Resolver{
			AppName:  "demo",
			Settings: spec.ConfigSettings{Tier: []string{"/custom"}},
			Registry: testJSONRegistry(t),
		}

		assert.Equal(t, []string{"/custom"}, resolver.EffectiveSearchPaths())
	})

	t.Run("nil when app name empty or no decoder registered", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, []string(nil), Resolver{Registry: testJSONRegistry(t)}.EffectiveSearchPaths())
		assert.Equal(t, []string(nil), Resolver{AppName: "demo", Registry: NewRegistry()}.EffectiveSearchPaths())
		assert.Equal(t, []string(nil), Resolver{AppName: "demo"}.EffectiveSearchPaths())
	})
}

func TestResolver_EffectiveSearchPaths_Sequential(t *testing.T) {
	t.Run("default XDG tier when decoder registered and app name set", func(t *testing.T) {
		xdgHome := filepath.Join(t.TempDir(), "xdg")
		t.Setenv("XDG_CONFIG_HOME", xdgHome)

		resolver := Resolver{
			AppName:  "demo",
			Registry: testJSONRegistry(t),
		}

		got := resolver.EffectiveSearchPaths()

		assert.Equal(t, []string{filepath.Join(xdgHome, "demo")}, got)
	})
}

func TestResolver_DecoderRegistered(t *testing.T) {
	t.Parallel()

	assert.False(t, Resolver{}.decoderRegistered())
	assert.False(t, Resolver{Registry: NewRegistry()}.decoderRegistered())
	assert.True(t, Resolver{Registry: testJSONRegistry(t)}.decoderRegistered())
}

func TestResolver_CandidatePaths(t *testing.T) {
	t.Parallel()

	t.Run("flag paths win", func(t *testing.T) {
		t.Parallel()

		resolver := Resolver{
			AppName:  "demo",
			Settings: spec.ConfigSettings{Explicit: "/explicit/app.json", Tier: []string{"", "/tier", "/tier"}},
			Registry: testJSONRegistry(t),
		}

		assert.Equal(t, []string{filepath.FromSlash("/flag/a.json")}, resolver.CandidatePaths([]string{"/flag/a.json"}, &spec.Command{}))
	})

	t.Run("explicit path wins when no flag or env target is set", func(t *testing.T) {
		t.Parallel()

		explicitOnly := Resolver{
			AppName:  "demo",
			Settings: spec.ConfigSettings{Explicit: "/explicit/app.json", Tier: []string{"", "/tier", "/tier"}},
			Registry: testJSONRegistry(t),
		}

		assert.Equal(t, []string{filepath.FromSlash("/explicit/app.json")}, explicitOnly.CandidatePaths(nil, &spec.Command{}))
	})

	t.Run("tier paths skip empty entries and deduplicate", func(t *testing.T) {
		t.Parallel()

		tierOnly := Resolver{
			AppName:  "demo",
			Settings: spec.ConfigSettings{Tier: []string{"", "/tier", "/tier"}},
			Registry: testJSONRegistry(t),
		}

		assert.Equal(t, []string{filepath.FromSlash("/tier")}, tierOnly.CandidatePaths(nil, &spec.Command{}))
	})
}

func TestResolver_CandidatePaths_Sequential(t *testing.T) {
	t.Run("env path wins over explicit and tier", func(t *testing.T) {
		t.Setenv("CAND_PATHS_CONFIG", "/env/a.json")

		cmd := &spec.Command{ConfigFileFlag: &spec.Flag{EnvVars: []string{"CAND_PATHS_CONFIG"}}}
		resolver := Resolver{
			AppName:   "demo",
			EnvPrefix: "CAND_PATHS_",
			Settings:  spec.ConfigSettings{Explicit: "/explicit/app.json", Tier: []string{"", "/tier", "/tier"}},
			Registry:  testJSONRegistry(t),
		}

		assert.Equal(t, []string{filepath.FromSlash("/env/a.json")}, resolver.CandidatePaths(nil, cmd))
	})
}

func TestResolver_ProbedFilesAndConfigExamples(t *testing.T) {
	t.Parallel()

	extensions := []string{".json"}

	t.Run("probed files for missing stem", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		missingStem := filepath.Join(dir, "missing")
		resolver := Resolver{AppName: "demo", Registry: testJSONRegistry(t)}

		assert.Equal(t, []string{missingStem + ".json"}, resolver.ProbedFiles(missingStem, extensions))
	})

	t.Run("probed files for existing file returns nil", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		existingFile := writeResolveFixture(t, dir, "config.json", "host=a\n")
		resolver := Resolver{AppName: "demo", Registry: testJSONRegistry(t)}

		assert.Equal(t, []string(nil), resolver.ProbedFiles(existingFile, extensions))
	})

	t.Run("probed files for directory lists config and app-name candidates", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		resolver := Resolver{AppName: "demo", Registry: testJSONRegistry(t)}

		assert.Equal(t, []string{
			filepath.Join(dir, "config.json"),
			filepath.Join(dir, "demo.json"),
		}, resolver.ProbedFiles(dir, extensions))
	})

	t.Run("config examples returns nil when no tier matches", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		resolver := Resolver{AppName: "demo", Registry: testJSONRegistry(t)}

		assert.Equal(t, []string(nil), resolver.ConfigExamples([]string{"/other"}, []string{dir}, extensions))
	})

	t.Run("config examples for existing directory", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		resolver := Resolver{AppName: "demo", Registry: testJSONRegistry(t)}

		assert.Equal(t, []string{
			filepath.Join(dir, "config.json"),
			filepath.Join(dir, "demo.json"),
		}, resolver.ConfigExamples([]string{dir}, []string{dir}, extensions))
	})

	t.Run("config examples for missing tier includes stem sibling", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		missingStem := filepath.Join(dir, "missing")
		resolver := Resolver{AppName: "demo", Registry: testJSONRegistry(t)}

		assert.Equal(t, []string{
			filepath.Join(missingStem, "config.json"),
			filepath.Join(missingStem, "demo.json"),
			missingStem + ".json",
		}, resolver.ConfigExamples([]string{missingStem}, []string{missingStem}, extensions))
	})
}

func TestResolver_Resolve(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "host"},
			{Name: "port"},
		},
	}

	t.Run("explicit branch loads file", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		explicit := writeResolveFixture(t, dir, "explicit.json", "host=exp\n")
		resolver := Resolver{
			Settings: spec.ConfigSettings{Explicit: explicit},
			Registry: testJSONRegistry(t),
		}

		loaded, data, source, err := resolver.Resolve(nil, cmd)

		assert.NoError(t, err)
		assert.Equal(t, []configdata.File{{Path: explicit, SearchPath: explicit}}, loaded)
		assert.Equal(t, container.SourceConfig, source)

		value, ok := data.ScalarValue("host")
		assert.True(t, ok)
		assert.Equal(t, "exp", value.Raw)
	})

	t.Run("partial failure returns loaded prefix and unread suffix", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		explicit := writeResolveFixture(t, dir, "explicit.json", "host=exp\n")
		bad := writeResolveFixture(t, dir, "bad.json", "unknown=1\n")
		after := writeResolveFixture(t, dir, "after.json", "port=9\n")
		resolver := Resolver{
			Registry: testJSONRegistry(t),
		}

		loaded, partial, source, err := resolver.Resolve([]string{explicit, bad, after}, cmd)

		assert.Equal(t, []configdata.File{{Path: explicit, SearchPath: explicit}}, loaded)
		assert.Equal(t, container.SourceCLI, source)
		assert.EqualError(t, err, `unknown key "unknown" in command "app"`)
		assert.Equal(t, []string{`config file "` + bad + `"`}, errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		value, ok := partial.ScalarValue("host")
		assert.True(t, ok)
		assert.Equal(t, "exp", value.Raw)

		failure, ok := FailureOf(err)
		assert.True(t, ok)
		assert.Equal(t, Failure{
			Path:       bad,
			SearchPath: bad,
			Kind:       FailureInvalid,
			Branch:     FailureBranchCLI,
			Unread:     []configdata.File{{Path: after, SearchPath: after}},
		}, failure)
	})

	t.Run("first-hit tier ignores lower file and unrelated entries", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		highDir := filepath.Join(dir, "high")
		lowDir := filepath.Join(dir, "low")

		assert.NoError(t, os.MkdirAll(highDir, 0o700))
		assert.NoError(t, os.MkdirAll(lowDir, 0o700))
		highFile := writeResolveFixture(t, highDir, "config.json", "host=high\n")
		writeResolveFixture(t, lowDir, "demo.json", "host=low\nport=8080\n")
		// Ignored entries: nested directory, extensionless file, unregistered ext, unrelated stem.
		assert.NoError(t, os.MkdirAll(filepath.Join(highDir, "sub.json"), 0o700))
		writeResolveFixture(t, highDir, "config", "ignored")
		writeResolveFixture(t, highDir, "config.xml", "ignored")
		writeResolveFixture(t, highDir, "notes.json", "ignored")

		firstHit := Resolver{
			AppName:  "demo",
			Settings: spec.ConfigSettings{Tier: []string{highDir, lowDir}},
			Registry: testJSONRegistry(t),
		}

		loaded, data, source, err := firstHit.Resolve(nil, cmd)

		assert.NoError(t, err)
		assert.Equal(t, []configdata.File{{Path: highFile, SearchPath: highDir}}, loaded)
		assert.Equal(t, container.SourceConfig, source)

		_, hasPort := data.ScalarValue("port")
		assert.False(t, hasPort)
	})

	t.Run("cascading tier merges files lowest to highest", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		highDir := filepath.Join(dir, "high")
		lowDir := filepath.Join(dir, "low")

		assert.NoError(t, os.MkdirAll(highDir, 0o700))
		assert.NoError(t, os.MkdirAll(lowDir, 0o700))
		highFile := writeResolveFixture(t, highDir, "config.json", "host=high\n")
		lowFile := writeResolveFixture(t, lowDir, "demo.json", "host=low\nport=8080\n")

		cascading := Resolver{
			AppName:  "demo",
			Settings: spec.ConfigSettings{Tier: []string{highDir, lowDir}, Cascading: true},
			Registry: testJSONRegistry(t),
		}

		loaded, data, source, err := cascading.Resolve(nil, cmd)

		assert.NoError(t, err)
		assert.Equal(t, []configdata.File{
			{Path: lowFile, SearchPath: lowDir},
			{Path: highFile, SearchPath: highDir},
		}, loaded)
		assert.Equal(t, container.SourceConfig, source)

		host, _ := data.ScalarValue("host")
		port, _ := data.ScalarValue("port")

		assert.Equal(t, "high", host.Raw)
		assert.Equal(t, "8080", port.Raw)
	})

	t.Run("missing tier returns SourceNone", func(t *testing.T) {
		t.Parallel()

		missingDir := filepath.Join(t.TempDir(), "absent")
		resolver := Resolver{
			AppName:  "demo",
			Settings: spec.ConfigSettings{Tier: []string{missingDir}},
			Registry: testJSONRegistry(t),
		}

		loaded, data, source, err := resolver.Resolve(nil, cmd)

		assert.NoError(t, err)
		assert.Equal(t, []configdata.File(nil), loaded)
		assert.Equal(t, (*configdata.Data)(nil), data)
		assert.Equal(t, container.SourceNone, source)
	})

	t.Run("stem probing resolves matching file", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		stemDir := filepath.Join(dir, "app")
		stemFile := writeResolveFixture(t, dir, "app.json", "host=stem\n")
		resolver := Resolver{
			AppName:  "demo",
			Settings: spec.ConfigSettings{Tier: []string{stemDir}},
			Registry: testJSONRegistry(t),
		}

		loaded, _, source, err := resolver.Resolve(nil, cmd)

		assert.NoError(t, err)
		assert.Equal(t, []configdata.File{{Path: stemFile, SearchPath: stemDir}}, loaded)
		assert.Equal(t, container.SourceConfig, source)
	})

	t.Run("first-hit tier conflict fails with FailureConflict", func(t *testing.T) {
		t.Parallel()

		conflictDir := t.TempDir()
		writeResolveFixture(t, conflictDir, "config.json", "host=a\n")
		writeResolveFixture(t, conflictDir, "demo.json", "host=b\n")

		conflictResolver := Resolver{
			AppName:  "demo",
			Settings: spec.ConfigSettings{Tier: []string{conflictDir}},
			Registry: testJSONRegistry(t),
		}

		_, _, source, err := conflictResolver.Resolve(nil, cmd)

		assert.Equal(t, container.SourceConfig, source)
		assert.EqualError(t, err, `multiple conflicting config files found in directory "`+conflictDir+`": config.json, demo.json`)
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		failure, ok := FailureOf(err)
		assert.True(t, ok)
		assert.Equal(t, FailureConflict, failure.Kind)
		assert.Equal(t, FailureBranchTier, failure.Branch)
	})

	t.Run("direct file tier loads file", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		directFile := writeResolveFixture(t, dir, "direct.json", "host=direct\n")
		directResolver := Resolver{
			Settings: spec.ConfigSettings{Tier: []string{directFile}},
			Registry: testJSONRegistry(t),
		}

		loaded, _, _, err := directResolver.Resolve(nil, cmd)

		assert.NoError(t, err)
		assert.Equal(t, []configdata.File{{Path: directFile, SearchPath: directFile}}, loaded)
	})

	t.Run("cascading tier conflict fails", func(t *testing.T) {
		t.Parallel()

		conflictDir := t.TempDir()
		writeResolveFixture(t, conflictDir, "config.json", "host=a\n")
		writeResolveFixture(t, conflictDir, "demo.json", "host=b\n")
		cascadingErr := Resolver{
			AppName:  "demo",
			Settings: spec.ConfigSettings{Tier: []string{conflictDir}, Cascading: true},
			Registry: testJSONRegistry(t),
		}

		_, _, _, err := cascadingErr.Resolve(nil, cmd)

		assert.Error(t, err)
		assert.Equal(t, `multiple conflicting config files found in directory "`+conflictDir+`": config.json, demo.json`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		failure, ok := FailureOf(err)
		assert.True(t, ok)
		assert.Equal(t, Failure{
			Path:       conflictDir,
			SearchPath: conflictDir,
			Kind:       FailureConflict,
			Branch:     FailureBranchTier,
		}, failure)
	})

	t.Run("unsupported extension fails", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		unsupported := writeResolveFixture(t, dir, "app.xml", "host=x\n")
		resolver := Resolver{Registry: testJSONRegistry(t)}

		_, _, _, err := resolver.Resolve([]string{unsupported}, cmd)

		assert.EqualError(t, err, fmt.Sprintf("unsupported config file format %q for %s", ".xml", `"`+unsupported+`"`))
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("parse error fails", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		invalid := writeResolveFixture(t, dir, "invalid.json", "INVALID")
		resolver := Resolver{Registry: testJSONRegistry(t)}

		_, _, _, err := resolver.Resolve([]string{invalid}, cmd)

		assert.EqualError(t, err, `cannot parse config file "`+invalid+`": bad syntax`)
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("directory target fails as unreadable", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		resolver := Resolver{Registry: testJSONRegistry(t)}

		_, _, _, err := resolver.Resolve([]string{dir}, cmd)

		assert.EqualError(t, err, `cannot read config file "`+dir+`"`)
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "is a directory", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		failure, ok := FailureOf(err)
		assert.True(t, ok)
		assert.Equal(t, FailureUnreadable, failure.Kind)
	})

	t.Run("oversized file fails with 16 MiB limit", func(t *testing.T) {
		t.Parallel()

		const limit = 16 * 1024 * 1024

		dir := t.TempDir()
		oversized := filepath.Join(dir, "huge.json")
		file, createErr := os.Create(oversized)
		assert.NoError(t, createErr)
		assert.NoError(t, file.Truncate(limit+1))
		assert.NoError(t, file.Close())

		resolver := Resolver{Registry: testJSONRegistry(t)}

		_, _, _, err := resolver.Resolve([]string{oversized}, cmd)

		assert.EqualError(t, err, `cannot read config file "`+oversized+`": file size limit exceeded: file size 16777217 bytes exceeds maximum limit of 16777216 bytes`)
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		failure, ok := FailureOf(err)
		assert.True(t, ok)
		assert.Equal(t, FailureUnreadable, failure.Kind)
	})

	t.Run("attachFailure leaves non-configError unchanged", func(t *testing.T) {
		t.Parallel()

		plain := errors.New("plain")

		attachFailure(plain, FailureBranchCLI, "X", nil)

		_, ok := FailureOf(plain)
		assert.False(t, ok)
		assert.EqualError(t, plain, "plain")
	})
}

func TestResolver_Resolve_Sequential(t *testing.T) {
	cmd := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "host"},
			{Name: "port"},
		},
	}

	t.Run("flag overrides malformed env var", func(t *testing.T) {
		t.Setenv("RES_FLAG_CONFIG", "a.json,")

		dir := t.TempDir()
		flagFile := writeResolveFixture(t, dir, "flag.json", "host=cli\n")
		flagCmd := &spec.Command{
			Name:           "app",
			Flags:          cmd.Flags,
			ConfigFileFlag: &spec.Flag{IsSlice: true, Sep: ",", EnvVars: []string{"RES_FLAG_CONFIG"}},
		}
		resolver := Resolver{EnvPrefix: "RES_FLAG_", Registry: testJSONRegistry(t)}

		loaded, data, source, err := resolver.Resolve([]string{flagFile}, flagCmd)

		assert.NoError(t, err)
		assert.Equal(t, []configdata.File{{Path: flagFile, SearchPath: flagFile}}, loaded)
		assert.Equal(t, container.SourceCLI, source)

		value, ok := data.ScalarValue("host")
		assert.True(t, ok)
		assert.Equal(t, "cli", value.Raw)
	})

	t.Run("missing named file reports unread siblings and branch", func(t *testing.T) {
		dir := t.TempDir()
		first := writeResolveFixture(t, dir, "first.json", "host=one\n")
		missing := filepath.Join(dir, "missing.json")
		later := filepath.Join(dir, "later.json")
		t.Setenv("RES_ENV_CONFIG", first+","+missing+","+later)

		envCmd := &spec.Command{
			Name:           "app",
			Flags:          cmd.Flags,
			ConfigFileFlag: &spec.Flag{IsSlice: true, Sep: ",", EnvVars: []string{"RES_ENV_CONFIG"}},
		}
		resolver := Resolver{EnvPrefix: "RES_ENV_", Registry: testJSONRegistry(t)}

		loaded, _, source, err := resolver.Resolve(nil, envCmd)

		assert.Equal(t, []configdata.File(nil), loaded)
		assert.Equal(t, container.SourceEnv, source)
		assert.EqualError(t, err, `config file "`+missing+`" does not exist`)
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		failure, ok := FailureOf(err)
		assert.True(t, ok)
		assert.Equal(t, Failure{
			Path:       missing,
			SearchPath: missing,
			Kind:       FailureMissing,
			Branch:     FailureBranchEnv,
			EnvKey:     "RES_ENV_CONFIG",
			Unread: []configdata.File{
				{Path: first, SearchPath: first},
				{Path: later, SearchPath: later},
			},
		}, failure)
	})

	t.Run("named target with dollar in expanded value is expanded once", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("SUB", "a$b")
		assert.NoError(t, os.MkdirAll("a$b", 0o700))

		appPath := writeResolveFixture(t, "a$b", "app.json", "host=dollar\n")
		resolver := Resolver{Registry: testJSONRegistry(t)}

		loaded, data, source, err := resolver.Resolve([]string{"$SUB/app.json"}, cmd)

		assert.NoError(t, err)
		assert.Equal(t, []configdata.File{{Path: appPath, SearchPath: appPath}}, loaded)
		assert.Equal(t, container.SourceCLI, source)

		value, ok := data.ScalarValue("host")
		assert.True(t, ok)
		assert.Equal(t, "dollar", value.Raw)
	})

	t.Run("malformed named target with dollar in expanded value is expanded once", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("SUB", "a$b")
		assert.NoError(t, os.MkdirAll("a$b", 0o700))

		badPath := writeResolveFixture(t, "a$b", "bad.json", "INVALID")
		resolver := Resolver{Registry: testJSONRegistry(t)}

		_, _, _, err := resolver.Resolve([]string{"$SUB/bad.json"}, cmd)

		assert.Error(t, err)
		assert.Equal(t, `cannot parse config file "`+badPath+`": bad syntax`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		failure, ok := FailureOf(err)
		assert.True(t, ok)
		assert.Equal(t, Failure{
			Path:       badPath,
			SearchPath: badPath,
			Kind:       FailureInvalid,
			Branch:     FailureBranchCLI,
		}, failure)
	})

	t.Run("missing named target with dollar in expanded value is expanded once", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("SUB", "a$b")

		resolver := Resolver{Registry: testJSONRegistry(t)}
		missingPath := filepath.Join("a$b", "missing.json")

		_, _, _, err := resolver.Resolve([]string{"$SUB/missing.json"}, cmd)

		assert.Error(t, err)
		assert.Equal(t, `config file "$SUB/missing.json" does not exist`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		failure, ok := FailureOf(err)
		assert.True(t, ok)
		assert.Equal(t, Failure{
			Path:       missingPath,
			SearchPath: missingPath,
			Kind:       FailureMissing,
			Branch:     FailureBranchCLI,
		}, failure)
	})
}

func TestResolver_CascadingTierErrors(t *testing.T) {
	t.Parallel()

	cmd := &spec.Command{
		Name: "app",
		Flags: []*spec.Flag{
			{Name: "host"},
			{Name: "port"},
		},
	}

	t.Run("multiple conflicts keep first error and record later conflicts and unread files", func(t *testing.T) {
		t.Parallel()

		bothDir := t.TempDir()
		farDir := t.TempDir()
		both2Dir := t.TempDir()
		writeResolveFixture(t, bothDir, "config.json", "host=a\n")
		writeResolveFixture(t, bothDir, "demo.json", "host=b\n")
		farFile := writeResolveFixture(t, farDir, "demo.json", "host=far\n")
		writeResolveFixture(t, both2Dir, "config.json", "host=c\n")
		writeResolveFixture(t, both2Dir, "demo.json", "host=d\n")

		resolver := Resolver{
			AppName:  "demo",
			Settings: spec.ConfigSettings{Tier: []string{bothDir, farDir, both2Dir}, Cascading: true},
			Registry: testJSONRegistry(t),
		}

		_, _, _, err := resolver.Resolve(nil, cmd)

		assert.Error(t, err)
		assert.Equal(t, `multiple conflicting config files found in directory "`+bothDir+`": config.json, demo.json`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		failure, ok := FailureOf(err)
		assert.True(t, ok)
		assert.Equal(t, Failure{
			Path:       bothDir,
			SearchPath: bothDir,
			Kind:       FailureConflict,
			Branch:     FailureBranchTier,
			Unread:     []configdata.File{{Path: farFile, SearchPath: farDir}},
			Conflicts:  []string{both2Dir},
		}, failure)
	})

	t.Run("unreadable directory fails the search and keeps probing", func(t *testing.T) {
		t.Parallel()

		unreadableDir := t.TempDir()
		assert.NoError(t, os.Chmod(unreadableDir, 0o000))
		t.Cleanup(func() { _ = os.Chmod(unreadableDir, 0o700) })

		_, readErr := os.ReadDir(unreadableDir)
		if readErr == nil {
			t.Skip("running with privileges or platform that bypasses directory modes")
		}

		beforeDir := t.TempDir()
		beforeFile := writeResolveFixture(t, beforeDir, "demo.json", "host=before\n")
		afterDir := t.TempDir()
		afterFile := writeResolveFixture(t, afterDir, "demo.json", "host=after\n")
		bothDir := t.TempDir()
		writeResolveFixture(t, bothDir, "config.json", "host=a\n")
		writeResolveFixture(t, bothDir, "demo.json", "host=b\n")

		resolver := Resolver{
			AppName:  "demo",
			Settings: spec.ConfigSettings{Tier: []string{beforeDir, unreadableDir, afterDir, bothDir}, Cascading: true},
			Registry: testJSONRegistry(t),
		}

		_, _, _, err := resolver.Resolve(nil, cmd)

		assert.Error(t, err)
		assert.Equal(t, fmt.Sprintf("read dir %s: %v", `"`+unreadableDir+`"`, readErr), err.Error())
		assert.IsError(t, err, os.ErrPermission)
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		failure, ok := FailureOf(err)
		assert.True(t, ok)
		assert.Equal(t, Failure{
			Path:       unreadableDir,
			SearchPath: unreadableDir,
			Kind:       FailureUnreadableDirectory,
			Branch:     FailureBranchTier,
			Unread: []configdata.File{
				{Path: beforeFile, SearchPath: beforeDir},
				{Path: afterFile, SearchPath: afterDir},
			},
			Conflicts: []string{bothDir},
		}, failure)
	})

	t.Run("conflict before unreadable directory keeps conflict error", func(t *testing.T) {
		t.Parallel()

		unreadableDir := t.TempDir()
		assert.NoError(t, os.Chmod(unreadableDir, 0o000))
		t.Cleanup(func() { _ = os.Chmod(unreadableDir, 0o700) })

		_, readErr := os.ReadDir(unreadableDir)
		if readErr == nil {
			t.Skip("running with privileges or platform that bypasses directory modes")
		}

		bothDir := t.TempDir()
		writeResolveFixture(t, bothDir, "config.json", "host=a\n")
		writeResolveFixture(t, bothDir, "demo.json", "host=b\n")

		resolver := Resolver{
			AppName:  "demo",
			Settings: spec.ConfigSettings{Tier: []string{bothDir, unreadableDir}, Cascading: true},
			Registry: testJSONRegistry(t),
		}

		_, _, _, err := resolver.Resolve(nil, cmd)

		assert.Error(t, err)
		assert.Equal(t, `multiple conflicting config files found in directory "`+bothDir+`": config.json, demo.json`, err.Error())
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		failure, ok := FailureOf(err)
		assert.True(t, ok)
		assert.Equal(t, Failure{
			Path:       bothDir,
			SearchPath: bothDir,
			Kind:       FailureConflict,
			Branch:     FailureBranchTier,
		}, failure)
	})
}

func TestProbeStemConfigFile_UnregisteredDirectoryFilterAndMissingStem(t *testing.T) {
	t.Parallel()

	t.Run("empty decoder list matches any extension inside directory", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		writeResolveFixture(t, dir, "config.json", "host=a\n")

		matched, err := probeDirectoryConfigFile(dir, "demo", nil)

		assert.NoError(t, err)
		assert.Equal(t, configdata.File{
			Path:       filepath.Join(dir, "config.json"),
			SearchPath: dir,
		}, matched)
	})

	t.Run("missing directory returns not-exist error", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()

		_, err := probeDirectoryConfigFile(filepath.Join(dir, "missing-dir"), "demo", []string{".json"})

		assert.IsError(t, err, os.ErrNotExist)
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("read dir", func(t *testing.T) {
		t.Parallel()

		missing := filepath.Join(t.TempDir(), `conf\d`) //nolint:gocritic // literal backslash name
		_, readErr := os.ReadDir(missing)
		assert.Error(t, readErr)

		_, err := probeDirectoryConfigFile(missing, "demo", []string{".json"})

		assert.EqualError(t, err, `read dir "`+missing+`": `+readErr.Error())
		assert.IsError(t, err, os.ErrNotExist)
		assert.Equal(t, []string(nil), errlines.Origins(err))
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("missing stem with no matching files returns empty", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()

		matched, err := probeStemConfigFile(filepath.Join(dir, "nope"), []string{".json"})

		assert.NoError(t, err)
		assert.Equal(t, configdata.File{}, matched)
	})
}

func TestDirectoryProbes_EmptyAppName(t *testing.T) {
	t.Parallel()

	dir := string(filepath.Separator) + "dir"

	t.Run("blank app name probes only generic config stem", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, []string{filepath.Join(dir, "config.json")}, directoryProbes(dir, "  ", []string{".json"}))
	})

	t.Run("nil extensions returns empty slice", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, []string{}, directoryProbes(dir, "app", nil))
	})

	t.Run("stemProbes appends each extension", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, []string{"/stem.json"}, stemProbes("/stem", []string{".json"}))
	})
}
