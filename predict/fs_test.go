package predict_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
)

var (
	// Text-file payloads consumed by the file-line and file-content predictors.
	//go:embed testdata/fixtures/pairs.txt
	fixturePairs []byte

	//go:embed testdata/fixtures/shells
	fixtureShells []byte
)

func TestFiles_Extensions(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "app.yaml"), []byte("name: app"))
	writeFile(t, filepath.Join(tmpDir, "config.yml"), []byte("port: 8080"))
	writeFile(t, filepath.Join(tmpDir, "readme.md"), []byte("# Readme"))
	writeFile(t, filepath.Join(tmpDir, "data.json"), []byte("{}"))
	writeFile(t, filepath.Join(tmpDir, "archive.tar.gz"), []byte("data"))
	writeFile(t, filepath.Join(tmpDir, "main.go"), []byte("package main"))

	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "build"), 0755))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "dist"), 0755))

	result := predict.Files("*.yaml", "*.yml").Invoke(predict.Context{Dir: tmpDir})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "app.yaml", "expected app.yaml")
	assert.SliceContains(t, values, "config.yml", "expected config.yml")
	assert.SliceContains(t, values, "build/", "expected build/")
	assert.SliceContains(t, values, "dist/", "expected dist/")

	assert.NotSliceContains(t, values, "readme.md", "should not contain readme.md")
	assert.NotSliceContains(t, values, "data.json", "should not contain data.json")
	assert.NotSliceContains(t, values, "archive.tar.gz", "should not contain archive.tar.gz")
	assert.NotSliceContains(t, values, "main.go", "should not contain main.go")
	assert.NotSliceContains(t, values, "*.yaml", "must not contain literal glob")

	for _, item := range result.Items {
		switch item.Value {
		case "build/", "dist/":
			assert.Equal(t, "directories", item.Tag)
			assert.Equal(t, "bold blue", item.Style)
		case "app.yaml", "config.yml":
			assert.Equal(t, "files", item.Tag)
			assert.Equal(t, "yellow", item.Style)
		}
	}
}

func TestFiles_NoExtensions(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "app.yaml"), []byte("name: app"))
	writeFile(t, filepath.Join(tmpDir, "readme.md"), []byte("# Readme"))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "build"), 0755))

	for _, testCase := range []struct {
		name string
		pred predict.Predictor
	}{
		{name: "no arguments", pred: predict.Files()},
		{name: "star", pred: predict.Files("*")},
		{name: "star dot star", pred: predict.Files("*.*")},
		{name: "empty string", pred: predict.Files("")},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			result := testCase.pred.Invoke(predict.Context{Dir: tmpDir})
			values := itemValues(result.Items)

			assert.SliceContains(t, values, "app.yaml")
			assert.SliceContains(t, values, "readme.md")
			assert.SliceContains(t, values, "build/")
		})
	}
}

func TestFiles_MultiDotExtension(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "bundle.tar.gz"), []byte("data"))
	writeFile(t, filepath.Join(tmpDir, "app.yaml"), []byte("name: app"))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "src"), 0755))

	result := predict.Files("*.tar.gz").Invoke(predict.Context{Dir: tmpDir})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "bundle.tar.gz")
	assert.SliceContains(t, values, "src/")
	assert.NotSliceContains(t, values, "app.yaml")
}

func TestFiles_Prefix(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "body.json"), []byte("{}"))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "conf"), 0755))
	writeFile(t, filepath.Join(tmpDir, "conf", "a.json"), []byte("{}"))

	pred := predict.Files().Prefix("@")

	empty := pred.Invoke(predict.Context{Dir: tmpDir})
	assert.Equal(t, []string{"@body.json", "@conf/"}, itemValues(empty.Items))
	assert.Equal(t, predict.DirectiveNoFileCompletion, empty.Directive)

	atSign := pred.Invoke(predict.Context{Dir: tmpDir, ToComplete: "@"})
	assert.Equal(t, []string{"@body.json", "@conf/"}, itemValues(atSign.Items))
	assert.Equal(t, predict.DirectiveNoFileCompletion, atSign.Directive)

	partial := pred.Invoke(predict.Context{Dir: tmpDir, ToComplete: "@b"})
	assert.Equal(t, []string{"@body.json"}, itemValues(partial.Items))
	assert.Equal(t, predict.DirectiveNoFileCompletion, partial.Directive)

	nested := pred.Invoke(predict.Context{Dir: tmpDir, ToComplete: "@conf/"})
	assert.Equal(t, []string{"@conf/a.json"}, itemValues(nested.Items))
	assert.Equal(t, predict.DirectiveNoFileCompletion, nested.Directive)

	unmatched := pred.Invoke(predict.Context{Dir: tmpDir, ToComplete: "@zz"})
	assertx.Len(t, unmatched.Items, 0)
	assert.Equal(t, predict.DirectiveNoFileCompletion, unmatched.Directive)

	unprefixed := pred.Invoke(predict.Context{Dir: tmpDir, ToComplete: "b"})
	assertx.Len(t, unprefixed.Items, 0)
	assert.Equal(t, predict.DirectiveNoFileCompletion, unprefixed.Directive)
}

func TestDirs_Prefix(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "body.json"), []byte("{}"))
	assert.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "conf", "sub"), 0755))

	pred := predict.Dirs().Prefix("@")

	empty := pred.Invoke(predict.Context{Dir: tmpDir})
	assert.Equal(t, []string{"@conf/"}, itemValues(empty.Items))
	assert.Equal(t, predict.DirectiveNoFileCompletion|predict.DirectiveNoSpace, empty.Directive)

	atSign := pred.Invoke(predict.Context{Dir: tmpDir, ToComplete: "@"})
	assert.Equal(t, []string{"@conf/"}, itemValues(atSign.Items))
	assert.Equal(t, predict.DirectiveNoFileCompletion|predict.DirectiveNoSpace, atSign.Directive)

	nested := pred.Invoke(predict.Context{Dir: tmpDir, ToComplete: "@conf/"})
	assert.Equal(t, []string{"@conf/sub/"}, itemValues(nested.Items))
	assert.Equal(t, predict.DirectiveNoFileCompletion|predict.DirectiveNoSpace, nested.Directive)

	partial := pred.Invoke(predict.Context{Dir: tmpDir, ToComplete: "@co"})
	assert.Equal(t, []string{"@conf/"}, itemValues(partial.Items))
	assert.Equal(t, predict.DirectiveNoFileCompletion|predict.DirectiveNoSpace, partial.Directive)

	unmatched := pred.Invoke(predict.Context{Dir: tmpDir, ToComplete: "@b"})
	assertx.Len(t, unmatched.Items, 0)
	assert.Equal(t, predict.DirectiveNoFileCompletion|predict.DirectiveNoSpace, unmatched.Directive)
}

func TestFiles_CaseInsensitivity(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "MANIFEST.YAML"), []byte("name: app"))

	result := predict.Files("*.yaml").Invoke(predict.Context{Dir: tmpDir})

	assert.SliceContains(t, itemValues(result.Items), "MANIFEST.YAML")
}

func TestDirs(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "app.go"), []byte("package main"))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "build"), 0755))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "dist"), 0755))

	result := predict.Dirs().Invoke(predict.Context{Dir: tmpDir})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "build/")
	assert.SliceContains(t, values, "dist/")
	assert.NotSliceContains(t, values, "app.go")
	assert.True(t, result.Directive.Has(predict.DirectiveNoSpace))
	assert.True(t, result.Directive.Has(predict.DirectiveNoFileCompletion))

	for _, item := range result.Items {
		assert.Equal(t, item.Value, item.Display)
	}
}

func TestDirsFiltered(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "2023-01"), 0755))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "2024-06"), 0755))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "archive"), 0755))
	writeFile(t, filepath.Join(tmpDir, "notes.txt"), []byte("notes"))
	writeFile(t, filepath.Join(tmpDir, "app.go"), []byte("package main"))

	pred := predict.DirsFiltered(func(path string, entry os.DirEntry) bool {
		return strings.HasPrefix(entry.Name(), "202")
	})
	result := pred.Invoke(predict.Context{Dir: tmpDir})

	assert.Equal(t, []string{"2023-01/", "2024-06/"}, itemValues(result.Items))
	assert.True(t, result.Directive.Has(predict.DirectiveNoSpace))
	assert.True(t, result.Directive.Has(predict.DirectiveNoFileCompletion))
}

func TestDirsFiltered_SymlinkedDir(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "real"), 0755))

	symlinkPath := filepath.Join(tmpDir, "link")
	if err := os.Symlink(filepath.Join(tmpDir, "real"), symlinkPath); err != nil {
		t.Skip("symlinks not supported on this platform")
	}

	pred := predict.DirsFiltered(func(path string, entry os.DirEntry) bool {
		return entry.Name() == "link"
	})
	result := pred.Invoke(predict.Context{Dir: tmpDir})

	assert.Equal(t, []string{"link/"}, itemValues(result.Items))
	assert.True(t, result.Directive.Has(predict.DirectiveNoSpace))
	assert.True(t, result.Directive.Has(predict.DirectiveNoFileCompletion))
}

func TestDirsGlob(t *testing.T) {
	t.Parallel()

	t.Run("literal pattern matches exact directory name", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "build"), 0755))
		assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "dist"), 0755))
		writeFile(t, filepath.Join(tmpDir, "Makefile"), []byte("all:"))

		pred := predict.DirsGlob("build")
		result := pred.Invoke(predict.Context{Dir: tmpDir})

		assert.Equal(t, []string{"build/"}, itemValues(result.Items))
		assert.True(t, result.Directive.Has(predict.DirectiveNoSpace))
		assert.True(t, result.Directive.Has(predict.DirectiveNoFileCompletion))
	})

	t.Run("multiple patterns union", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "env-prod"), 0755))
		assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "env-staging"), 0755))
		assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "archive"), 0755))

		pred := predict.DirsGlob("env-*", "archive")
		result := pred.Invoke(predict.Context{Dir: tmpDir})

		assert.Equal(t, []string{"archive/", "env-prod/", "env-staging/"}, itemValues(result.Items))
	})

	t.Run("malformed pattern matches nothing", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "build"), 0755))

		pred := predict.DirsGlob("[")
		result := pred.Invoke(predict.Context{Dir: tmpDir})

		assert.Zero(t, result.Items)
	})
}

func TestFiles_NestedTraversal(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	subDir := filepath.Join(tmpDir, "nested", "sub")
	assert.NoError(t, os.MkdirAll(filepath.Join(subDir, "child"), 0755))
	writeFile(t, filepath.Join(subDir, "file.yaml"), []byte("key: val"))
	writeFile(t, filepath.Join(subDir, "data.json"), []byte("{}"))

	pred := predict.Files("*.yaml")

	t.Run("traverse into subfolder", func(t *testing.T) {
		t.Parallel()

		result := pred.Invoke(predict.Context{
			Dir:        tmpDir,
			ToComplete: "nested/sub/",
		})

		values := itemValues(result.Items)

		assert.SliceContains(t, values, "nested/sub/file.yaml")
		assert.SliceContains(t, values, "nested/sub/child/")
		assert.NotSliceContains(t, values, "nested/sub/data.json")
	})

	t.Run("filter by filename prefix in subfolder", func(t *testing.T) {
		t.Parallel()

		result := pred.Invoke(predict.Context{
			Dir:        tmpDir,
			ToComplete: "nested/sub/fi",
		})

		values := itemValues(result.Items)

		assert.SliceContains(t, values, "nested/sub/file.yaml")
		assert.NotSliceContains(t, values, "nested/sub/child/")
		assert.NotSliceContains(t, values, "nested/sub/data.json")
	})
}

func TestFiles_HiddenFiles(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, ".env"), []byte("SECRET=1"))
	writeFile(t, filepath.Join(tmpDir, "normal.txt"), []byte("hello"))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, ".github"), 0755))

	pred := predict.Files()

	t.Run("omits hidden files by default", func(t *testing.T) {
		t.Parallel()

		result := pred.Invoke(predict.Context{Dir: tmpDir, ToComplete: ""})
		values := itemValues(result.Items)

		assert.SliceContains(t, values, "normal.txt")
		assert.NotSliceContains(t, values, ".env")
		assert.NotSliceContains(t, values, ".github/")
	})

	t.Run("includes hidden files when query starts with dot", func(t *testing.T) {
		t.Parallel()

		result := pred.Invoke(predict.Context{Dir: tmpDir, ToComplete: "."})
		values := itemValues(result.Items)

		assert.SliceContains(t, values, ".env")
		assert.SliceContains(t, values, ".github/")
	})
}

func TestFiles_DotDotOffersParentDirectory(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, ".env"), []byte("SECRET=1"))

	result := predict.Files().Invoke(predict.Context{Dir: tmpDir, ToComplete: ".."})

	assert.Equal(t, []predict.Item{{Value: "../", Display: "../", Style: "bold blue", Tag: "directories"}}, result.Items)
}

func TestFiles_DotDotAfterDirectoryPrefix(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "src"), 0755))

	result := predict.Files().Invoke(predict.Context{Dir: tmpDir, ToComplete: "src/.."})

	assert.Equal(t, []string{"src/../"}, itemValues(result.Items))
}

func TestDirs_DotDotOffersParentDirectory(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	result := predict.Dirs().Invoke(predict.Context{Dir: tmpDir, ToComplete: ".."})

	assert.Equal(t, []string{"../"}, itemValues(result.Items))
}

func TestPaths_DotDotOffersParentDirectory(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	result := predict.PathsFiltered(nil).Invoke(predict.Context{Dir: tmpDir, ToComplete: ".."})

	assert.Equal(t, []string{"../"}, itemValues(result.Items))
}

func TestFiles_DotOffersHiddenEntriesOnly(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, ".env"), []byte("SECRET=1"))
	writeFile(t, filepath.Join(tmpDir, "normal.txt"), []byte("hello"))

	result := predict.Files().Invoke(predict.Context{Dir: tmpDir, ToComplete: "."})

	assert.Equal(t, []string{".env"}, itemValues(result.Items))
}

func TestFiles_DotWithoutHiddenEntriesOffersNothing(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "normal.txt"), []byte("hello"))

	result := predict.Files().Invoke(predict.Context{Dir: tmpDir, ToComplete: "."})

	assert.Zero(t, result.Items)
	assert.True(t, result.Directive.Has(predict.DirectiveNoFileCompletion), "the shell must not fall back to its own file completion")
}

func TestFiles_DotDotSlashListsParentEntries(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "notes.txt"), []byte("hello"))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "work"), 0755))

	result := predict.Files().Invoke(predict.Context{Dir: filepath.Join(tmpDir, "work"), ToComplete: "../"})

	assert.Equal(t, []string{"../notes.txt", "../work/"}, itemValues(result.Items))
}

func TestFiles_BackslashIsPartOfTheNameOnUnix(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("backslash is a path separator on Windows")
	}

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, `a\b`), []byte("data")) //nolint:gocritic // literal backslash filename on Unix; test skips on Windows

	result := predict.Files().Invoke(predict.Context{
		Dir:        tmpDir,
		ToComplete: `a\`,
	})

	assert.Equal(t, []string{`a\b`}, itemValues(result.Items))
}

func TestFiles_AbsolutePath(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "abs-test.yaml"), []byte("data"))

	absPrefix := filepath.ToSlash(tmpDir) + "/"

	result := predict.Files("*.yaml").Invoke(predict.Context{
		ToComplete: absPrefix,
	})

	values := itemValues(result.Items)
	expectedValue := absPrefix + "abs-test.yaml"

	assert.SliceContains(t, values, expectedValue, "expected "+expectedValue)
}

func TestFiles_TildePath(t *testing.T) {
	t.Parallel()

	homeDir := t.TempDir()
	writeFile(t, filepath.Join(homeDir, "home.yaml"), []byte("home"))

	pred := predict.Files("*.yaml")

	t.Run("tilde slash prefix", func(t *testing.T) {
		t.Parallel()

		result := pred.Invoke(predict.Context{
			Env:        map[string]string{"HOME": homeDir},
			ToComplete: "~/",
		})

		values := itemValues(result.Items)
		assert.SliceContains(t, values, "~/home.yaml")
	})

	t.Run("bare tilde completion", func(t *testing.T) {
		t.Parallel()

		result := pred.Invoke(predict.Context{
			Env:        map[string]string{"HOME": homeDir},
			ToComplete: "~",
		})

		values := itemValues(result.Items)
		assert.SliceContains(t, values, "~/")
	})
}

func TestDirs_TildePath(t *testing.T) {
	t.Parallel()

	homeDir := t.TempDir()
	assert.NoError(t, os.Mkdir(filepath.Join(homeDir, "homework"), 0755))

	pred := predict.Dirs()

	t.Run("tilde slash prefix lists home directories", func(t *testing.T) {
		t.Parallel()

		result := pred.Invoke(predict.Context{
			Env:        map[string]string{"HOME": homeDir},
			ToComplete: "~/",
		})

		values := itemValues(result.Items)
		assert.SliceContains(t, values, "~/homework/")
	})

	t.Run("bare tilde offers tilde slash", func(t *testing.T) {
		t.Parallel()

		result := pred.Invoke(predict.Context{
			Env:        map[string]string{"HOME": homeDir},
			ToComplete: "~",
		})

		values := itemValues(result.Items)
		assert.SliceContains(t, values, "~/")
	})
}

func TestFiles_NonExistentDir(t *testing.T) {
	t.Parallel()

	result := predict.Files("*.yaml").Invoke(predict.Context{
		Dir: filepath.Join(t.TempDir(), "nonexistent", "subfolder"),
	})

	assert.Zero(t, result.Items)
}

func TestFiles_Symlink(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	targetDir := filepath.Join(tmpDir, "real-target")
	assert.NoError(t, os.Mkdir(targetDir, 0755))
	writeFile(t, filepath.Join(targetDir, "data.yaml"), []byte("real"))

	symlinkPath := filepath.Join(tmpDir, "symlink-dir")
	if err := os.Symlink(targetDir, symlinkPath); err != nil {
		t.Skip("symlinks not supported on this platform")
	}

	result := predict.Files("*.yaml").Invoke(predict.Context{Dir: tmpDir})

	values := itemValues(result.Items)
	assert.SliceContains(t, values, "symlink-dir/", "expected directory symlink to have trailing slash")
}

func TestFilesFiltered(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "docker-compose.yml"), []byte("services: {}"))
	writeFile(t, filepath.Join(tmpDir, "docker-compose.prod.yaml"), []byte("services: {}"))
	writeFile(t, filepath.Join(tmpDir, "app.go"), []byte("package main"))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "deploy"), 0755))

	pred := predict.FilesFiltered(func(path string, entry os.DirEntry) bool {
		name := entry.Name()

		return strings.HasPrefix(name, "docker-compose") && (strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml"))
	})
	result := pred.Invoke(predict.Context{Dir: tmpDir})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "docker-compose.yml")
	assert.SliceContains(t, values, "docker-compose.prod.yaml")
	assert.SliceContains(t, values, "deploy/", "directories must be kept for traversal")
	assert.NotSliceContains(t, values, "app.go")
}

func TestFilesGlob(t *testing.T) {
	t.Parallel()

	t.Run("literal pattern matches exact file name", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		writeFile(t, filepath.Join(tmpDir, "Makefile"), []byte("all:"))
		writeFile(t, filepath.Join(tmpDir, "makefile.txt"), []byte("noise"))

		pred := predict.FilesGlob("Makefile")
		result := pred.Invoke(predict.Context{Dir: tmpDir})

		assert.Equal(t, []string{"Makefile"}, itemValues(result.Items))
	})

	t.Run("multiple patterns match any alternative", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		writeFile(t, filepath.Join(tmpDir, "Makefile"), []byte("all:"))
		writeFile(t, filepath.Join(tmpDir, "config.yaml"), []byte("key: value"))
		writeFile(t, filepath.Join(tmpDir, "config.yml"), []byte("key: value"))
		writeFile(t, filepath.Join(tmpDir, "app.go"), []byte("package main"))

		pred := predict.FilesGlob("Makefile", "*.yaml")
		result := pred.Invoke(predict.Context{Dir: tmpDir})

		values := itemValues(result.Items)

		assert.SliceContains(t, values, "Makefile")
		assert.SliceContains(t, values, "config.yaml")
		assert.NotSliceContains(t, values, "config.yml")
		assert.NotSliceContains(t, values, "app.go")
	})

	t.Run("directories are retained for traversal", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		writeFile(t, filepath.Join(tmpDir, "app.go"), []byte("package main"))
		assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "deploy"), 0755))

		pred := predict.FilesGlob("*.yaml")
		result := pred.Invoke(predict.Context{Dir: tmpDir})

		assert.Equal(t, []string{"deploy/"}, itemValues(result.Items))
	})

	t.Run("pattern filters nested traversal entries by base name", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		assert.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "deploy"), 0755))
		writeFile(t, filepath.Join(tmpDir, "deploy", "ingress.yaml"), []byte("x"))
		writeFile(t, filepath.Join(tmpDir, "deploy", "notes.md"), []byte("x"))

		pred := predict.FilesGlob("*.yaml")
		result := pred.Invoke(predict.Context{Dir: tmpDir, ToComplete: "deploy/"})

		assert.Equal(t, []string{"deploy/ingress.yaml"}, itemValues(result.Items))
	})

	t.Run("character class pattern matches", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		writeFile(t, filepath.Join(tmpDir, "test1.go"), []byte("x"))
		writeFile(t, filepath.Join(tmpDir, "test2.go"), []byte("x"))
		writeFile(t, filepath.Join(tmpDir, "testX.go"), []byte("x"))

		pred := predict.FilesGlob("test[0-9].go")
		result := pred.Invoke(predict.Context{Dir: tmpDir})

		values := itemValues(result.Items)

		assert.SliceContains(t, values, "test1.go")
		assert.SliceContains(t, values, "test2.go")
		assert.NotSliceContains(t, values, "testX.go")
	})

	t.Run("no matching files yields only directories", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		writeFile(t, filepath.Join(tmpDir, "app.go"), []byte("package main"))
		assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "assets"), 0755))

		pred := predict.FilesGlob("*.yaml")
		result := pred.Invoke(predict.Context{Dir: tmpDir})

		assert.Equal(t, []string{"assets/"}, itemValues(result.Items))
	})

	t.Run("malformed pattern matches nothing", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		writeFile(t, filepath.Join(tmpDir, "app.go"), []byte("package main"))

		pred := predict.FilesGlob("[")
		result := pred.Invoke(predict.Context{Dir: tmpDir})

		assert.Zero(t, result.Items)
	})
}

func TestPathsFiltered(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "data.csv"), []byte("a,b"))
	writeFile(t, filepath.Join(tmpDir, "ignore.txt"), []byte("ignore"))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "node_modules"), 0755))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "valid_dir"), 0755))

	pred := predict.PathsFiltered(func(path string, entry os.DirEntry) bool {
		if entry.Name() == "node_modules" {
			return false
		}

		if entry.IsDir() {
			return true
		}

		return strings.HasSuffix(entry.Name(), ".csv")
	})
	result := pred.Invoke(predict.Context{Dir: tmpDir})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "data.csv")
	assert.SliceContains(t, values, "valid_dir/")
	assert.NotSliceContains(t, values, "node_modules/")
	assert.NotSliceContains(t, values, "ignore.txt")
}

func TestSymlinks(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	targetFile := filepath.Join(tmpDir, "actual.txt")
	writeFile(t, targetFile, []byte("target"))
	writeFile(t, filepath.Join(tmpDir, "regular.txt"), []byte("regular"))

	symlinkPath := filepath.Join(tmpDir, "link.txt")
	if err := os.Symlink(targetFile, symlinkPath); err != nil {
		t.Skip("symlinks not supported on this platform")
	}

	result := predict.Symlinks().Invoke(predict.Context{Dir: tmpDir})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "link.txt")
	assert.NotSliceContains(t, values, "regular.txt")
	assert.NotSliceContains(t, values, "actual.txt")

	for _, item := range result.Items {
		if item.Value == "link.txt" {
			assert.Equal(t, "symlinks", item.Tag)
			assert.HasPrefix(t, item.Description, "-> ")
		}
	}
}

func TestFiles_ExecutableFileTakesExecutableStyle(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeExecutableFile(t, filepath.Join(tmpDir, "run.exe"), []byte("#!/bin/sh\necho hi"))
	writeFile(t, filepath.Join(tmpDir, "notes.yaml"), []byte("a: 1"))

	t.Run("empty query", func(t *testing.T) {
		t.Parallel()

		result := predict.Files().Invoke(predict.Context{Dir: tmpDir})
		styles := itemStyles(result.Items)

		assert.Equal(t, "underlined green", styles["run.exe"], "the ex entry must outrank the *.exe entry")
		assert.Equal(t, "yellow", styles["notes.yaml"])
	})

	t.Run("matching prefix keeps executable style", func(t *testing.T) {
		t.Parallel()

		result := predict.Files().Invoke(predict.Context{Dir: tmpDir, ToComplete: "ru"})
		styles := itemStyles(result.Items)

		assert.Equal(t, map[string]string{"run.exe": "underlined green"}, styles)
	})
}

func TestFiles_LinkStyledAsTarget(t *testing.T) {
	t.Parallel()

	const targetLSColors = "ln=target:ex=04;32"

	if os.Getenv(envLSColorsChild) != targetLSColors {
		executable, err := os.Executable()
		assert.NoError(t, err)

		cmd := exec.CommandContext(t.Context(), executable, "-test.v", "-test.run=^TestFiles_LinkStyledAsTarget$")

		cmd.Env = append(os.Environ(), envLSColorsChild+"="+targetLSColors)

		output, err := cmd.CombinedOutput()

		assert.NoError(t, err, "%s", output)

		if strings.Contains(string(output), "--- SKIP: TestFiles_LinkStyledAsTarget") {
			t.Skip("symlinks not supported on this platform")
		}

		assert.Contains(t, string(output), "--- PASS: TestFiles_LinkStyledAsTarget")

		return
	}

	tmpDir := t.TempDir()
	realDir := filepath.Join(tmpDir, "realdir")
	realExec := filepath.Join(tmpDir, "run.exe")
	realNotes := filepath.Join(tmpDir, "notes.yaml")

	assert.NoError(t, os.Mkdir(realDir, 0o755))
	writeExecutableFile(t, realExec, []byte("#!/bin/sh\necho hi"))
	writeFile(t, realNotes, []byte("a: 1"))

	if err := os.Symlink(realDir, filepath.Join(tmpDir, "ldir")); err != nil {
		t.Skip("symlinks not supported on this platform")
	}

	assert.NoError(t, os.Symlink(realExec, filepath.Join(tmpDir, "lrun")))
	assert.NoError(t, os.Symlink(realNotes, filepath.Join(tmpDir, "lnotes")))

	result := predict.Files().Invoke(predict.Context{Dir: tmpDir})
	styles := itemStyles(result.Items)

	assert.Equal(t, "bold blue", styles["ldir/"])
	assert.Equal(t, "underlined green", styles["lrun"])
	assert.Equal(t, "yellow", styles["lnotes"])
}

func TestFiles_SymlinkStyles(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "actual.txt"), []byte("target"))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "dir"), 0o755))

	if err := os.Symlink(filepath.Join(tmpDir, "actual.txt"), filepath.Join(tmpDir, "link.txt")); err != nil {
		t.Skip("symlinks not supported on this platform")
	}

	assert.NoError(t, os.Symlink(filepath.Join(tmpDir, "missing"), filepath.Join(tmpDir, "orphan")))

	result := predict.Files().Invoke(predict.Context{Dir: tmpDir})

	styles := itemStyles(result.Items)

	assert.Equal(t, "cyan", styles["link.txt"], "a link with a live target takes the default link style")
	assert.Equal(t, "bg-red", styles["orphan"], "a link with a missing target takes the or entry")
	assert.Equal(t, "bold blue", styles["dir/"])
}

func TestFileLines(t *testing.T) {
	t.Parallel()

	t.Run("absolute path", func(t *testing.T) {
		t.Parallel()

		shellsFile := filepath.Join(t.TempDir(), "shells")
		writeFile(t, shellsFile, fixtureShells)

		result := predict.FileLines(shellsFile).Invoke(predict.Context{})
		values := itemValues(result.Items)

		assertx.Len(t, values, 3)
		assert.SliceContains(t, values, "/bin/bash")
		assert.SliceContains(t, values, "/usr/bin/zsh")
		assert.SliceContains(t, values, "/bin/sh")
		assert.NotSliceContains(t, values, "# Valid shells")
	})

	t.Run("tilde path from context env", func(t *testing.T) {
		t.Parallel()

		homeDir := t.TempDir()
		writeFile(t, filepath.Join(homeDir, "shells"), fixtureShells)

		result := predict.FileLines("~/shells").Invoke(predict.Context{
			Env: map[string]string{"HOME": homeDir},
		})
		values := itemValues(result.Items)

		assert.Equal(t, []string{"/bin/bash", "/usr/bin/zsh", "/bin/sh"}, values)
	})
}

func TestFileContents(t *testing.T) {
	t.Parallel()

	t.Run("parses existing file", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		writeFile(t, filepath.Join(tmpDir, "pairs.txt"), fixturePairs)

		pred := predict.FileContents("pairs.txt", func(content []byte) []predict.Item {
			var items []predict.Item

			for line := range strings.SplitSeq(string(content), "\n") {
				line = strings.TrimSpace(line)
				if key, value, found := strings.Cut(line, ":"); found {
					items = append(items, predict.Item{
						Value:       key,
						Description: value,
					})
				}
			}

			return items
		})

		result := pred.Invoke(predict.Context{Dir: tmpDir})

		values := itemValues(result.Items)
		assert.SliceContains(t, values, "alpha")
		assert.SliceContains(t, values, "beta")
	})

	t.Run("missing file offers nothing", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		pred := predict.FileContents("missing.txt", func(_ []byte) []predict.Item {
			return []predict.Item{predict.NewItem("should-not-appear", "")}
		})

		result := pred.Invoke(predict.Context{Dir: tmpDir})

		assert.Zero(t, result.Items)
		assert.Equal(t, predict.DirectiveNoFileCompletion, result.Directive)
	})

	t.Run("nil parser offers nothing", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		writeFile(t, filepath.Join(tmpDir, "pairs.txt"), fixturePairs)

		pred := predict.FileContents("pairs.txt", nil)

		result := pred.Invoke(predict.Context{Dir: tmpDir})

		assert.Zero(t, result.Items)
		assert.Equal(t, predict.DirectiveNoFileCompletion, result.Directive)
	})
}

func itemStyles(items []predict.Item) map[string]string {
	styles := make(map[string]string, len(items))
	for _, item := range items {
		styles[item.Value] = item.Style
	}

	return styles
}

func itemValues(items []predict.Item) []string {
	return slicex.Map(items, func(item predict.Item) string { return item.Value })
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()

	assert.NoError(t, os.WriteFile(path, data, 0600))
}
