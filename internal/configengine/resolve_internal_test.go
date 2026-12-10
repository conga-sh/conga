package configengine

import (
	"errors"
	"testing"

	"github.com/alecthomas/assert/v2"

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

	assert.Equal(t, []string{"/tmp/x/a,b.json"}, candidates)
}

func TestEnvCandidates_MultiValueSplitsOnSeparator(t *testing.T) {
	t.Setenv("CANDIDATE_MULTI_CONFIG", "/tmp/x/a.json, /tmp/x/b.json")

	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{IsSlice: true, Sep: ",", EnvVars: []string{"CANDIDATE_MULTI_CONFIG"}}}

	candidates := EnvCandidates("CANDIDATE_MULTI_", cmd, true)

	assert.Equal(t, []string{"/tmp/x/a.json", "/tmp/x/b.json"}, candidates)
}

func TestEnvCandidates_ExpandsPaths(t *testing.T) {
	t.Setenv("CANDIDATE_CLEAN_CONFIG", "/tmp/./x/../a.json")

	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{EnvVars: []string{"CANDIDATE_CLEAN_CONFIG"}}}

	candidates := EnvCandidates("CANDIDATE_CLEAN_", cmd, true)

	assert.Equal(t, []string{"/tmp/a.json"}, candidates)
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

	assert.Equal(t, []string{"/work/team.json", "/etc/app.json"}, skipped)
}

func TestSkippedTargets_EnvSkipsExplicit(t *testing.T) {
	t.Setenv("SKIPPED_ENV_CONFIG", "/work/team.json")

	resolver := Resolver{EnvPrefix: "SKIPPED_ENV_", Settings: spec.ConfigSettings{Explicit: "/etc/app.json"}}
	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{EnvVars: []string{"SKIPPED_ENV_CONFIG"}}}

	skipped := resolver.SkippedTargets(nil, cmd)

	assert.Equal(t, []string{"/etc/app.json"}, skipped)
}

func TestSkippedTargets_MultiValueEnvSkippedPerPath(t *testing.T) {
	t.Setenv("SKIPPED_MULTI_CONFIG", "/work/a.json,/work/b.json")

	resolver := Resolver{EnvPrefix: "SKIPPED_MULTI_"}
	cmd := &spec.Command{ConfigFileFlag: &spec.Flag{IsSlice: true, Sep: ",", EnvVars: []string{"SKIPPED_MULTI_CONFIG"}}}

	skipped := resolver.SkippedTargets([]string{"/work/ci.json"}, cmd)

	assert.Equal(t, []string{"/work/a.json", "/work/b.json"}, skipped)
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

			var configErr *configError

			assert.False(t, errors.As(err, &configErr))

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

	var configErr *configError

	assert.False(t, errors.As(err, &configErr))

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
