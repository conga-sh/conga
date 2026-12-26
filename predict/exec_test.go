package predict_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/predict"
)

func TestExecutables_PathScanning(t *testing.T) {
	t.Parallel()

	tmpDir1 := t.TempDir()
	tmpDir2 := t.TempDir()

	bin1 := filepath.Join(tmpDir1, "mytool")
	bin2 := filepath.Join(tmpDir2, "othertool")
	nonExec := filepath.Join(tmpDir1, "readme.txt")

	if runtime.GOOS == "windows" {
		bin1 += ".exe"
		bin2 += ".bat"
	}

	writeExecutableFile(t, bin1, []byte("#!/bin/sh\necho hi"))
	writeExecutableFile(t, bin2, []byte("#!/bin/sh\necho other"))
	writeFile(t, nonExec, []byte("docs"))

	pathList := tmpDir1 + string(filepath.ListSeparator) + tmpDir2

	result := predict.Executables().Invoke(predict.Context{
		Env: map[string]string{
			"PATH": pathList,
		},
	})

	values := itemValues(result.Items)
	expected1 := filepath.Base(bin1)
	expected2 := filepath.Base(bin2)

	assert.SliceContains(t, values, expected1, "expected "+expected1)
	assert.SliceContains(t, values, expected2, "expected "+expected2)
	assert.NotSliceContains(t, values, "readme.txt", "non-executables must not be suggested")
}

func TestExecutables_Deduplication(t *testing.T) {
	t.Parallel()

	tmpDir1 := t.TempDir()
	tmpDir2 := t.TempDir()

	name := "sharedtool"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}

	bin1 := filepath.Join(tmpDir1, name)
	bin2 := filepath.Join(tmpDir2, name)

	writeExecutableFile(t, bin1, []byte("#!/bin/sh\n# version 1"))
	writeExecutableFile(t, bin2, []byte("#!/bin/sh\n# version 2"))

	pathList := tmpDir1 + string(filepath.ListSeparator) + tmpDir2

	result := predict.Executables().Invoke(predict.Context{
		Env: map[string]string{
			"PATH": pathList,
		},
	})

	count := 0

	for _, item := range result.Items {
		if item.Value == name {
			count++
		}
	}

	assert.Equal(t, 1, count, "duplicate names across PATH directories must be deduplicated")
}

func TestExecutables_RelativePath(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	bin := filepath.Join(tmpDir, "localrun")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}

	writeExecutableFile(t, bin, []byte("#!/bin/sh\necho local"))
	writeFile(t, filepath.Join(tmpDir, "notes.md"), []byte("notes"))

	result := predict.Executables().Invoke(predict.Context{
		Dir:        tmpDir,
		ToComplete: "./",
	})

	values := itemValues(result.Items)
	expected := "./" + filepath.Base(bin)

	assert.SliceContains(t, values, expected, "expected relative binary "+expected)
	assert.NotSliceContains(t, values, "./notes.md", "non-executable must be omitted")
}

func TestExecutables_DirectoryDecoration(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "node_modules"), 0755))

	result := predict.Executables().Invoke(predict.Context{
		Dir:        tmpDir,
		ToComplete: "./",
	})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "./node_modules/", "directories must keep the trailing slash")

	for _, item := range result.Items {
		if item.Value == "./node_modules/" {
			assert.Equal(t, "directories", item.Tag)
			assert.Equal(t, "bold blue", item.Style)
		}
	}
}

func TestExecutables_PathScanning_ExecutableEntryBeatsSuffixEntry(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeExecutableFile(t, filepath.Join(tmpDir, "plain.exe"), []byte("#!/bin/sh\necho hi"))

	result := predict.Executables().Invoke(predict.Context{
		Env: map[string]string{"PATH": tmpDir, "PATHEXT": ".EXE"},
	})

	assert.Equal(t, []string{"plain.exe"}, itemValues(result.Items))
	assert.Equal(t, "underlined green", result.Items[0].Style, "the ex entry must outrank the *.exe entry")
}

func TestExecutables_RelativePath_ExecutableEntryBeatsSuffixEntry(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeExecutableFile(t, filepath.Join(tmpDir, "plain.exe"), []byte("#!/bin/sh\necho hi"))

	result := predict.Executables().Invoke(predict.Context{
		Dir:        tmpDir,
		Env:        map[string]string{"PATHEXT": ".EXE"},
		ToComplete: "./",
	})

	assert.Equal(t, []string{"./plain.exe"}, itemValues(result.Items))
	assert.Equal(t, "underlined green", result.Items[0].Style, "the ex entry must outrank the *.exe entry")
}

func TestExecutables_RelativePath_DotDotOffersParentDirectory(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	result := predict.Executables().Invoke(predict.Context{Dir: tmpDir, ToComplete: "./.."})

	assert.Equal(t, []string{"./../"}, itemValues(result.Items))
}

func TestExecutables_PathWithoutDotSlash(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	subDir := filepath.Join(tmpDir, "sub")
	assert.NoError(t, os.MkdirAll(filepath.Join(subDir, "deep"), 0o755))
	writeExecutableFile(t, filepath.Join(subDir, "tool.exe"), []byte("#!/bin/sh\necho tool"))
	writeFile(t, filepath.Join(subDir, "notes.txt"), []byte("notes"))

	env := map[string]string{"PATHEXT": ".EXE"}

	t.Run("trailing slash lists dirs and executables", func(t *testing.T) {
		t.Parallel()

		result := predict.Executables().Invoke(predict.Context{
			Dir:        tmpDir,
			Env:        env,
			ToComplete: "sub/",
		})

		assert.Equal(t, []string{"sub/deep/", "sub/tool.exe"}, itemValues(result.Items))
	})

	t.Run("partial name completes matching executable", func(t *testing.T) {
		t.Parallel()

		result := predict.Executables().Invoke(predict.Context{
			Dir:        tmpDir,
			Env:        env,
			ToComplete: "sub/to",
		})

		assert.Equal(t, []string{"sub/tool.exe"}, itemValues(result.Items))
	})
}

func TestExecutables_HomePath(t *testing.T) {
	t.Parallel()

	homeDir := t.TempDir()
	otherDir := t.TempDir()
	binDir := filepath.Join(homeDir, "bin")
	assert.NoError(t, os.MkdirAll(binDir, 0o755))
	writeExecutableFile(t, filepath.Join(binDir, "mine.exe"), []byte("#!/bin/sh\necho mine"))

	result := predict.Executables().Invoke(predict.Context{
		Dir:        otherDir,
		Env:        map[string]string{"HOME": homeDir, "PATHEXT": ".EXE"},
		ToComplete: "~/bin/mi",
	})

	assert.Equal(t, []string{"~/bin/mine.exe"}, itemValues(result.Items))
}

func TestExecutables_BareWordSearchesPathOnly(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	pathDir := t.TempDir()
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "sub"), 0o755))
	writeExecutableFile(t, filepath.Join(pathDir, "ontool.exe"), []byte("#!/bin/sh\necho on"))

	env := map[string]string{"PATH": pathDir, "PATHEXT": ".EXE"}

	t.Run("matches executable in PATH", func(t *testing.T) {
		t.Parallel()

		result := predict.Executables().Invoke(predict.Context{
			Dir:        tmpDir,
			Env:        env,
			ToComplete: "on",
		})

		assert.Equal(t, []string{"ontool.exe"}, itemValues(result.Items))
	})

	t.Run("ignores local directory for bare word", func(t *testing.T) {
		t.Parallel()

		result := predict.Executables().Invoke(predict.Context{
			Dir:        tmpDir,
			Env:        env,
			ToComplete: "sub",
		})

		assert.Zero(t, result.Items)
		assert.Equal(t, predict.DirectiveNoFileCompletion, result.Directive)
	})
}

func writeExecutableFile(t *testing.T, path string, data []byte) {
	t.Helper()

	assert.NoError(t, os.WriteFile(path, data, 0755))
}
