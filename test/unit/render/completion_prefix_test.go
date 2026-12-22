package render_test

import (
	"bytes"
	"os"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/predict"
)

// prefixedFileCLI declares a flag that takes a file name behind an '@'.
type prefixedFileCLI struct {
	noopRunner

	Data conga.OptionalFlag[string] `help:"Request body" predictor:"body"`
}

// TestCompletion_PrefixedFiles completes a partly typed "@" word through the
// App. It runs in the files' directory because the engine leaves Context.Dir
// empty.
func TestCompletion_PrefixedFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	assert.NoError(t, os.WriteFile("body.json", []byte("{}"), 0o600))
	assert.NoError(t, os.WriteFile("other.json", []byte("{}"), 0o600))

	var buffer bytes.Buffer

	app := conga.New[prefixedFileCLI]().
		EnableCompletion().
		Predictor("body", predict.Files().Prefix("@")).
		Stdout(&buffer).
		Args([]string{"__complete", "export", "--data", "@b"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)

	expected := `{"candidates":[{"value":"@body.json","display":"body.json","style":"yellow","tag":"files"}],` +
		`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"Request body"}`

	assert.Equal(t, expected, buffer.String())
}
