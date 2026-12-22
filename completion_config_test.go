package conga_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/hcl"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
)

type ConfigCompleteSingleCLI struct {
	ConfigFile conga.ConfigFile        `help:"Config file path" short:"c"`
	Port       conga.OptionalFlag[int] `default:"8080"`
}

type ConfigCompleteMultiCLI struct {
	ConfigFiles conga.ConfigFile        `help:"Config files to merge" multi:"true" short:"c"`
	Port        conga.OptionalFlag[int] `default:"8080"`
}

func TestConfigFile_Completion_RestrictedToSingleDecoder(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.toml"), []byte("port = 8080\n"), 0o600))
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.json"), []byte("{\"port\": 8080}\n"), 0o600))
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.txt"), []byte("hello\n"), 0o600))
	assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "subdir"), 0o755))

	app := conga.New[ConfigCompleteSingleCLI]().
		EnableCompletion().
		RegisterDecoder(".toml", toml.Decode)

	result, _ := app.CompleteForShell("fish", []string{"--config-file", filepath.Join(tmpDir, "") + string(filepath.Separator)})

	values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })

	assert.Equal(t, []string{
		filepath.Join(tmpDir, "app.toml"),
		filepath.Join(tmpDir, "subdir") + string(filepath.Separator),
	}, values)
}

func TestConfigFile_Completion_MultipleDecoders(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.toml"), []byte("port = 8080\n"), 0o600))
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.json"), []byte("{\"port\": 8080}\n"), 0o600))
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.hcl"), []byte("port = 8080\n"), 0o600))
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.txt"), []byte("hello\n"), 0o600))

	app := conga.New[ConfigCompleteSingleCLI]().
		EnableCompletion().
		RegisterDecoder(".toml", toml.Decode).
		RegisterDecoder(".hcl", hcl.Decode)

	result, _ := app.CompleteForShell("fish", []string{"--config-file", filepath.Join(tmpDir, "") + string(filepath.Separator)})

	values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })

	assert.Equal(t, []string{
		filepath.Join(tmpDir, "app.hcl"),
		filepath.Join(tmpDir, "app.toml"),
	}, values)
}

func TestConfigFile_Completion_UnconstrainedWhenNoDecoders(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.toml"), []byte("port = 8080\n"), 0o600))
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.json"), []byte("{\"port\": 8080}\n"), 0o600))
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.txt"), []byte("hello\n"), 0o600))

	app := conga.New[ConfigCompleteSingleCLI]().EnableCompletion()

	result, _ := app.CompleteForShell("fish", []string{"--config-file", filepath.Join(tmpDir, "") + string(filepath.Separator)})

	values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })

	assert.Equal(t, []string{
		filepath.Join(tmpDir, "app.json"),
		filepath.Join(tmpDir, "app.toml"),
		filepath.Join(tmpDir, "app.txt"),
	}, values)
}

func TestConfigFile_Completion_ConfigFilesMulti(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.toml"), []byte("port = 8080\n"), 0o600))
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.txt"), []byte("hello\n"), 0o600))

	app := conga.New[ConfigCompleteMultiCLI]().
		EnableCompletion().
		RegisterDecoder(".toml", toml.Decode)

	result, _ := app.CompleteForShell("fish", []string{"--config-file", filepath.Join(tmpDir, "") + string(filepath.Separator)})

	values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })

	assert.Equal(t, []string{filepath.Join(tmpDir, "app.toml")}, values)
}

func TestCompletion_ShellDetectionUnified(t *testing.T) {
	t.Setenv("CONGA_SHELL", "fish")

	app := conga.New[ConfigCompleteSingleCLI]().EnableCompletion()

	_, formatted := app.CompleteForShell("", []string{"--"})

	assert.Equal(t,
		"--config-file\tConfig file path (no configuration decoder registered)\n"+
			"--port\n"+
			"--help\tShow help\n"+
			"--version\tShow version\n"+
			"--completion\tGenerate shell completion script",
		formatted)
}

type completionLabelsCLI struct {
	noopRunner

	Labels conga.OptionalFlag[map[string]string]
	Port   conga.OptionalFlag[int]
}

func TestCompletion_EmptyCollectionValuesStayLenient(t *testing.T) {
	t.Parallel()

	t.Run("feature gates with a trailing comma on the word being completed", func(t *testing.T) {
		t.Parallel()

		var cli featureTestCLI

		app := conga.New(&cli).Name("task").EnableCompletion().EnableFeatures()

		result, _ := app.CompleteForShell("bash", []string{"--feature-gates", "gentle-force=true,"})
		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"gentle-force=true,packages=", "gentle-force=true,syntax="}, values)
	})

	t.Run("a finished empty gates word completes the next word", func(t *testing.T) {
		t.Parallel()

		var cli featureTestCLI

		app := conga.New(&cli).Name("task").EnableCompletion().EnableFeatures()

		result, _ := app.CompleteForShell("bash", []string{"--feature-gates=", ""})
		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })

		assert.Equal(t, []string{"--feature-gates", "--force", "--legacy", "--help", "--version", "-f"}, values)
	})

	t.Run("a finished gates word ending in a comma falls back to the default gates", func(t *testing.T) {
		t.Parallel()

		var cli featureTestCLI

		app := conga.New(&cli).Name("task").EnableCompletion().EnableFeatures()

		enabledResult, _ := app.CompleteForShell("bash", []string{"--feature-gates", "packages=true", ""})
		malformedResult, _ := app.CompleteForShell("bash", []string{"--feature-gates", "packages=true,", ""})

		assert.Equal(t, []string{"package", "completion"}, slicex.Map(enabledResult.Items, func(item predict.Item) string { return item.Value }))
		assert.Equal(t, []string{"--feature-gates", "--force", "--legacy", "--help", "--version", "-f"}, slicex.Map(malformedResult.Items, func(item predict.Item) string { return item.Value }))
	})

	t.Run("a config map string with an empty item completes silently", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "app.toml")
		assert.NoError(t, os.WriteFile(path, []byte("labels = \"a=1,\"\n"), 0o600))

		app := conga.New[completionLabelsCLI]().
			EnableCompletion().
			RegisterDecoder(".toml", toml.Decode).
			ConfigOptions(conga.ConfigExplicit(path))

		result, _ := app.CompleteForShell("bash", []string{"--"})

		assert.Equal(t, []string{"--labels", "--port", "--help", "--version", "--completion"}, slicex.Map(result.Items, func(item predict.Item) string { return item.Value }))
	})
}
