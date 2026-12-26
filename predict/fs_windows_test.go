package predict_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/predict"
)

func TestFiles_WindowsPaths_Sequential(t *testing.T) {
	rootDir := t.TempDir()
	homeDir := t.TempDir()
	otherDir := t.TempDir()

	volume := filepath.VolumeName(rootDir)
	assert.NotZero(t, volume, "expected temp dir on a drive volume")

	subDir := filepath.Join(rootDir, "sub")
	assert.NoError(t, os.Mkdir(subDir, 0o755))
	writeFile(t, filepath.Join(subDir, "app.txt"), []byte("app"))
	writeFile(t, filepath.Join(subDir, "other.txt"), []byte("other"))

	homeSub := filepath.Join(homeDir, "sub")
	assert.NoError(t, os.Mkdir(homeSub, 0o755))
	writeFile(t, filepath.Join(homeSub, "app.txt"), []byte("app"))
	writeFile(t, filepath.Join(homeSub, "other.txt"), []byte("other"))

	// Created before t.Chdir so cleanup leaves rootDir before removing it.
	t.Chdir(rootDir)

	rooted := strings.TrimPrefix(rootDir, volume)
	slashRooted := filepath.ToSlash(rooted)
	env := map[string]string{"HOME": homeDir}

	for _, testCase := range []struct {
		name       string
		toComplete string
		want       []string
	}{
		{
			name:       "tilde backslash path",
			toComplete: `~\sub\ap`,
			want:       []string{`~\sub\app.txt`},
		},
		{
			name:       "rooted path without drive",
			toComplete: rooted + `\sub\ap`,
			want:       []string{rooted + `\sub\app.txt`},
		},
		{
			name:       "forward slash rooted path without drive",
			toComplete: slashRooted + `/sub/ap`,
			want:       []string{slashRooted + `/sub/app.txt`},
		},
		{
			name:       "drive relative nested path",
			toComplete: volume + `sub\ap`,
			want:       []string{volume + `sub\app.txt`},
		},
		{
			name:       "drive relative root entry",
			toComplete: volume + `su`,
			want:       []string{volume + `sub/`},
		},
		{
			name:       "bare drive offers root",
			toComplete: volume,
			want:       []string{volume + `/`},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			result := predict.Files().Invoke(predict.Context{
				Dir:        otherDir,
				Env:        env,
				ToComplete: testCase.toComplete,
			})

			assert.Equal(t, testCase.want, itemValues(result.Items))
			if testCase.name == "bare drive offers root" {
				assert.Equal(t, "directories", result.Items[0].Tag)
				assert.Equal(t, "bold blue", result.Items[0].Style)
			}
		})
	}

	t.Run("missing drive offers nothing", func(t *testing.T) {
		missingDrive := findUnusedDrive(t)

		result := predict.Files().Invoke(predict.Context{
			Dir:        otherDir,
			ToComplete: missingDrive,
		})

		assert.Zero(t, result.Items)
		assert.Equal(t, predict.DirectiveNoFileCompletion, result.Directive)
	})
}

func TestExecutables_WindowsDrivePaths_Sequential(t *testing.T) {
	rootDir := t.TempDir()
	otherDir := t.TempDir()

	volume := filepath.VolumeName(rootDir)
	assert.NotZero(t, volume, "expected temp dir on a drive volume")

	subDir := filepath.Join(rootDir, "sub")
	assert.NoError(t, os.Mkdir(subDir, 0o755))
	writeExecutableFile(t, filepath.Join(rootDir, "top.exe"), []byte("top"))
	writeFile(t, filepath.Join(rootDir, "notes.txt"), []byte("notes"))
	writeExecutableFile(t, filepath.Join(subDir, "tool.exe"), []byte("tool"))
	writeFile(t, filepath.Join(subDir, "other.txt"), []byte("other"))

	// Created before t.Chdir so cleanup leaves rootDir before removing it.
	t.Chdir(rootDir)

	env := map[string]string{"PATHEXT": ".EXE"}

	for _, testCase := range []struct {
		name       string
		toComplete string
		want       []string
	}{
		{
			name:       "bare drive offers root",
			toComplete: volume,
			want:       []string{volume + `/`},
		},
		{
			name:       "drive relative executable without separator",
			toComplete: volume + `to`,
			want:       []string{volume + `top.exe`},
		},
		{
			name:       "drive relative nested executable",
			toComplete: volume + `sub\to`,
			want:       []string{volume + `sub\tool.exe`},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			result := predict.Executables().Invoke(predict.Context{
				Dir:        otherDir,
				Env:        env,
				ToComplete: testCase.toComplete,
			})

			assert.Equal(t, testCase.want, itemValues(result.Items))
			if testCase.name == "bare drive offers root" {
				assert.Equal(t, "directories", result.Items[0].Tag)
				assert.Equal(t, "bold blue", result.Items[0].Style)
			}
		})
	}
}

func TestFileLines_WindowsTildeBackslash(t *testing.T) {
	t.Parallel()

	homeDir := t.TempDir()
	otherDir := t.TempDir()
	writeFile(t, filepath.Join(homeDir, "shells"), fixtureShells)

	result := predict.FileLines(`~\shells`).Invoke(predict.Context{
		Dir: otherDir,
		Env: map[string]string{"HOME": homeDir},
	})

	assert.Equal(t, []string{"/bin/bash", "/usr/bin/zsh", "/bin/sh"}, itemValues(result.Items))
}

func findUnusedDrive(t *testing.T) string {
	t.Helper()

	for letter := 'Z'; letter >= 'D'; letter-- {
		drive := string(letter) + ":"
		if _, err := os.Stat(drive + `/`); err != nil {
			return drive
		}
	}

	t.Skip("no unused drive letter found")

	return ""
}
