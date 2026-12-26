package why

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"
)

func TestEnrichJSONReport_IgnoresInvalidPWD(t *testing.T) {
	t.Setenv("PWD", "/definitely/not/the/cwd")

	report := Report{}

	enrichJSONReport(&report)

	workingDirectory, err := os.Getwd()
	assert.NoError(t, err)
	assert.Equal(t, workingDirectory, report.WorkingDirectory)
}

func TestBuildConfigPaths_FirstHitSkipsLaterTiers(t *testing.T) {
	t.Parallel()

	localDir := t.TempDir()
	userDir := t.TempDir()
	systemDir := t.TempDir()
	loadedFile := filepath.Join(localDir, "config.json")
	configProbed := map[string][]string{
		localDir:  nil,
		userDir:   {filepath.Join(userDir, "config.json")},
		systemDir: {filepath.Join(systemDir, "config.json")},
	}

	paths := BuildConfigPaths(ConfigPathsInput{
		Candidates: []string{localDir, userDir, systemDir},
		Loaded:     map[string]string{localDir: loadedFile},
		Probed:     configProbed,
		FirstHit:   true,
	})

	assert.Equal(t, []ConfigPath{
		{Path: localDir, Status: statusLoaded, Loaded: loadedFile},
		{Path: userDir, Status: statusSkipped},
		{Path: systemDir, Status: statusSkipped},
	}, paths)
}

func TestBuildConfigPaths_CascadingReportsAbsentTiers(t *testing.T) {
	t.Parallel()

	localDir := t.TempDir()
	userDir := t.TempDir()
	loadedFile := filepath.Join(localDir, "config.json")
	userProbes := []string{filepath.Join(userDir, "config.json")}
	configProbed := map[string][]string{localDir: nil, userDir: userProbes}

	paths := BuildConfigPaths(ConfigPathsInput{
		Candidates: []string{localDir, userDir},
		Loaded:     map[string]string{localDir: loadedFile},
		Probed:     configProbed,
	})

	assert.Equal(t, []ConfigPath{
		{Path: localDir, Status: statusLoaded, Loaded: loadedFile},
		{Path: userDir, Status: statusNoConfigFile, ProbedFiles: userProbes},
	}, paths)
}

func TestBuildConfigPaths_BootstrapOriginDoesNotSkipTiers(t *testing.T) {
	t.Parallel()

	localProbes := []string{"config.json"}
	configProbed := map[string][]string{".": localProbes}

	paths := BuildConfigPaths(ConfigPathsInput{
		DocumentOrigins: []string{"bootstrap document"},
		Candidates:      []string{"."},
		Probed:          configProbed,
		FirstHit:        true,
	})

	assert.Equal(t, []ConfigPath{
		{Path: "bootstrap document", Status: statusLoaded},
		{Path: ".", Status: statusNoConfigFile, ProbedFiles: localProbes},
	}, paths)
}

func TestNormalizeStatusEnum_Skipped(t *testing.T) {
	t.Parallel()

	status := normalizeStatusEnum(statusSkipped)

	assert.Equal(t, "skipped", status)
}

func TestBuildConfigPaths_SkippedNamedTargetsFollowCandidates(t *testing.T) {
	t.Parallel()

	paths := BuildConfigPaths(ConfigPathsInput{
		Candidates: []string{"/work/ci.json"},
		Skipped:    []string{"/work/team.json", "/etc/app.json"},
		Loaded:     map[string]string{"/work/ci.json": "/work/ci.json"},
		FirstHit:   true,
	})

	assert.Equal(t, []ConfigPath{
		{Path: "/work/ci.json", Status: statusLoaded},
		{Path: "/work/team.json", Status: statusSkippedNamed},
		{Path: "/etc/app.json", Status: statusSkippedNamed},
	}, paths)
}

func TestBuildConfigPaths_SkippedTargetAlsoLoadedListedOnce(t *testing.T) {
	t.Parallel()

	paths := BuildConfigPaths(ConfigPathsInput{
		Candidates: []string{"/etc/app.json"},
		Skipped:    []string{"/etc/app.json"},
		Loaded:     map[string]string{"/etc/app.json": "/etc/app.json"},
		FirstHit:   true,
	})

	assert.Equal(t, []ConfigPath{
		{Path: "/etc/app.json", Status: statusLoaded},
	}, paths)
}

func TestNormalizeStatusEnum_SkippedNamedTargetIsSkipped(t *testing.T) {
	t.Parallel()

	status := normalizeStatusEnum(statusSkippedNamed)

	assert.Equal(t, "skipped", status)
}

func TestBuildConfigPaths_FailureRows(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input ConfigPathsInput
		want  []ConfigPath
	}{
		{
			name: "failing tier counts as the first hit",
			input: ConfigPathsInput{
				Candidates: []string{"/first", "/second"},
				Probed:     map[string][]string{"/first": nil, "/second": nil},
				FirstHit:   true,
				Failure:    &Failure{SearchPath: "/first", Loaded: "/first/config.json", Kind: FailureInvalid},
			},
			want: []ConfigPath{
				{Path: "/first", Status: statusInvalid, Loaded: "/first/config.json"},
				{Path: "/second", Status: statusSkipped},
			},
		},
		{
			name: "tier after an unreadable directory reads plain skipped",
			input: ConfigPathsInput{
				Candidates: []string{"/first", "/second"},
				Probed:     map[string][]string{"/first": nil, "/second": nil},
				FirstHit:   true,
				Failure:    &Failure{SearchPath: "/first", Kind: FailureUnreadableDirectory},
			},
			want: []ConfigPath{
				{Path: "/first", Status: statusCannotBeRead},
				{Path: "/second", Status: statusSkippedNamed},
			},
		},
		{
			name: "tier after an unreadable file names the earlier config file",
			input: ConfigPathsInput{
				Candidates: []string{"/first", "/second"},
				Probed:     map[string][]string{"/first": nil, "/second": nil},
				FirstHit:   true,
				Failure:    &Failure{SearchPath: "/first", Loaded: "/first/config.json", Kind: FailureUnreadable},
			},
			want: []ConfigPath{
				{Path: "/first", Status: statusCannotBeRead, Loaded: "/first/config.json"},
				{Path: "/second", Status: statusSkipped},
			},
		},
		{
			name: "unread named file under a failure reads skipped",
			input: ConfigPathsInput{
				Candidates: []string{"/work/a.json", "/work/b.json", "/work/c.json"},
				Loaded:     map[string]string{"/work/a.json": "/work/a.json"},
				Unread:     map[string]string{"/work/c.json": "/work/c.json"},
				Failure:    &Failure{SearchPath: "/work/b.json", Loaded: "/work/b.json", Kind: FailureUnreadable, NamedBy: "APP_CONFIG"},
			},
			want: []ConfigPath{
				{Path: "/work/a.json", Status: statusLoaded},
				{Path: "/work/b.json", Status: statusCannotBeRead, Loaded: "/work/b.json", NamedBy: "APP_CONFIG"},
				{Path: "/work/c.json", Status: statusSkippedNamed, Loaded: "/work/c.json"},
			},
		},
		{
			name: "conflict carries no loaded file",
			input: ConfigPathsInput{
				Candidates: []string{"/tier"},
				Probed:     map[string][]string{"/tier": nil},
				FirstHit:   true,
				Failure:    &Failure{SearchPath: "/tier", Kind: FailureInvalid},
			},
			want: []ConfigPath{
				{Path: "/tier", Status: statusInvalid},
			},
		},
		{
			name: "additional conflict search paths render invalid",
			input: ConfigPathsInput{
				Candidates: []string{"/both", "/far", "/both2"},
				Unread:     map[string]string{"/far": "/far/app.json"},
				Conflicts:  []string{"/both2"},
				Probed:     map[string][]string{"/both": nil, "/far": nil, "/both2": nil},
				Failure:    &Failure{SearchPath: "/both", Kind: FailureInvalid},
			},
			want: []ConfigPath{
				{Path: "/both", Status: statusInvalid},
				{Path: "/far", Status: statusSkippedNamed, Loaded: "/far/app.json"},
				{Path: "/both2", Status: statusInvalid},
			},
		},
		{
			name: "additional conflict marks later tier skipped in first-hit mode",
			input: ConfigPathsInput{
				Candidates: []string{"/both2", "/third"},
				Conflicts:  []string{"/both2"},
				Probed:     map[string][]string{"/both2": nil, "/third": nil},
				FirstHit:   true,
				Failure:    &Failure{SearchPath: "/cli.json", Kind: FailureInvalid},
			},
			want: []ConfigPath{
				{Path: "/both2", Status: statusInvalid},
				{Path: "/third", Status: statusSkipped},
			},
		},
		{
			name: "absent tier under cascading failure reports directory does not exist",
			input: ConfigPathsInput{
				Candidates: []string{"/both", "/empty"},
				Probed:     map[string][]string{"/both": nil, "/empty": {"/empty/config.json"}},
				Failure:    &Failure{SearchPath: "/both", Kind: FailureInvalid},
			},
			want: []ConfigPath{
				{Path: "/both", Status: statusInvalid},
				{Path: "/empty", Status: statusDirectoryMissing, ProbedFiles: []string{"/empty/config.json"}},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			paths := BuildConfigPaths(test.input)

			assert.Equal(t, test.want, paths)
		})
	}
}
