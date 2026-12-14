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

	paths := BuildConfigPaths([]string{localDir, userDir, systemDir}, nil, []string{loadedFile}, configProbed, true, nil)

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

	paths := BuildConfigPaths([]string{localDir, userDir}, nil, []string{loadedFile}, configProbed, false, nil)

	assert.Equal(t, []ConfigPath{
		{Path: localDir, Status: statusLoaded, Loaded: loadedFile},
		{Path: userDir, Status: statusNoConfigFile, ProbedFiles: userProbes},
	}, paths)
}

func TestBuildConfigPaths_BootstrapOriginDoesNotSkipTiers(t *testing.T) {
	t.Parallel()

	localDir := t.TempDir()
	localProbes := []string{filepath.Join(localDir, "config.json")}
	configProbed := map[string][]string{localDir: localProbes}

	paths := BuildConfigPaths([]string{"bootstrap document", localDir}, nil, []string{"bootstrap document"}, configProbed, true, nil)

	assert.Equal(t, []ConfigPath{
		{Path: "bootstrap document", Status: statusLoaded},
		{Path: localDir, Status: statusNoConfigFile, ProbedFiles: localProbes},
	}, paths)
}

func TestNormalizeStatusEnum_Skipped(t *testing.T) {
	t.Parallel()

	status := normalizeStatusEnum(statusSkipped)

	assert.Equal(t, "skipped", status)
}

func TestBuildConfigPaths_SkippedNamedTargetsFollowCandidates(t *testing.T) {
	t.Parallel()

	paths := BuildConfigPaths([]string{"/work/ci.json"}, []string{"/work/team.json", "/etc/app.json"}, []string{"/work/ci.json"}, nil, true, nil)

	assert.Equal(t, []ConfigPath{
		{Path: "/work/ci.json", Status: statusLoaded},
		{Path: "/work/team.json", Status: statusSkippedNamed},
		{Path: "/etc/app.json", Status: statusSkippedNamed},
	}, paths)
}

func TestBuildConfigPaths_SkippedTargetAlsoLoadedListedOnce(t *testing.T) {
	t.Parallel()

	paths := BuildConfigPaths([]string{"/etc/app.json"}, []string{"/etc/app.json"}, []string{"/etc/app.json"}, nil, true, nil)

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
		name         string
		candidates   []string
		skipped      []string
		loaded       []string
		configProbed map[string][]string
		firstHit     bool
		failure      *Failure
		want         []ConfigPath
	}{
		{
			name:         "failing tier counts as the first hit",
			candidates:   []string{"/first", "/second"},
			configProbed: map[string][]string{"/first": nil, "/second": nil},
			firstHit:     true,
			failure:      &Failure{File: "/first/config.json", Loaded: "/first/config.json", Kind: FailureInvalid},
			want: []ConfigPath{
				{Path: "/first", Status: statusInvalid, Loaded: "/first/config.json"},
				{Path: "/second", Status: statusSkipped},
			},
		},
		{
			name:    "failure with no matching candidate is appended",
			failure: &Failure{File: "/etc/app.json", Loaded: "/etc/app.json", Kind: FailureMissing, NamedBy: "--config-file"},
			want: []ConfigPath{
				{Path: "/etc/app.json", Status: statusDoesNotExist, Loaded: "/etc/app.json", NamedBy: "--config-file"},
			},
		},
		{
			name:       "unread named file under a failure reads skipped",
			candidates: []string{"/work/a.json", "/work/b.json", "/work/c.json"},
			skipped:    []string{"/work/c.json"},
			loaded:     []string{"/work/a.json"},
			failure:    &Failure{File: "/work/b.json", Loaded: "/work/b.json", Kind: FailureUnreadable, NamedBy: "APP_CONFIG"},
			want: []ConfigPath{
				{Path: "/work/a.json", Status: statusLoaded},
				{Path: "/work/b.json", Status: statusCannotBeRead, Loaded: "/work/b.json", NamedBy: "APP_CONFIG"},
				{Path: "/work/c.json", Status: statusSkippedNamed, Loaded: "/work/c.json"},
			},
		},
		{
			name:         "conflict carries no loaded file",
			candidates:   []string{"/tier"},
			configProbed: map[string][]string{"/tier": nil},
			firstHit:     true,
			failure:      &Failure{File: "/tier", Kind: FailureInvalid},
			want: []ConfigPath{
				{Path: "/tier", Status: statusInvalid},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			paths := BuildConfigPaths(test.candidates, test.skipped, test.loaded, test.configProbed, test.firstHit, test.failure)

			assert.Equal(t, test.want, paths)
		})
	}
}
