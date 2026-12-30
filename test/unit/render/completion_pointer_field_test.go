package render_test

import (
	"bytes"
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/jsonwire"
	"github.com/conga-sh/conga/predict"
)

// cloudRegion offers the regions a service can run in. Its Predict has a value
// receiver.
type cloudRegion string

func (cloudRegion) Predict() predict.Predictor {
	return predict.Values("eu-west", "us-east")
}

func (r *cloudRegion) UnmarshalText(text []byte) error {
	*r = cloudRegion(text)

	return nil
}

// regionCLI declares pointer fields of a self-completing type.
type regionCLI struct {
	noopRunner

	Region    conga.OptionalFlag[*cloudRegion]            `help:"Primary region"`
	Replicas  conga.OptionalFlag[[]*cloudRegion]          `help:"Replica regions"`
	Overrides conga.OptionalFlag[map[string]*cloudRegion] `help:"Region per service"`
	Backup    conga.OptionalFlag[*cloudRegion]            `enum:"us-east,ap-south"   help:"Backup region"`
	Home      conga.RequiredArg[*cloudRegion]             `help:"Home region"`
}

func TestCompletion_PointerField(t *testing.T) {
	t.Parallel()

	t.Run("flag", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[regionCLI]().
			EnableCompletion().
			Stdout(&buffer).
			Args([]string{"__complete", "export", "--region", ""})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		expected := `{"candidates":[` +
			`{"value":"eu-west","display":"eu-west","tag":"values"},` +
			`{"value":"us-east","display":"us-east","tag":"values"}],` +
			`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"Primary region"}`

		assert.Equal(t, expected, buffer.String())
	})

	t.Run("slice flag", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[regionCLI]().
			EnableCompletion().
			Stdout(&buffer).
			Args([]string{"__complete", "export", "--replicas", ""})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		expected := `{"candidates":[` +
			`{"value":"eu-west","display":"eu-west","tag":"values"},` +
			`{"value":"us-east","display":"us-east","tag":"values"}],` +
			`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"Replica regions"}`

		assert.Equal(t, expected, buffer.String())
	})

	t.Run("map flag value", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[regionCLI]().
			EnableCompletion().
			Stdout(&buffer).
			Args([]string{"__complete", "export", "--overrides", "api="})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		expected := `{"candidates":[` +
			`{"value":"api=eu-west","display":"eu-west","tag":"values"},` +
			`{"value":"api=us-east","display":"us-east","tag":"values"}],` +
			`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"Region per service"}`

		assert.Equal(t, expected, buffer.String())
	})

	t.Run("flag with enum", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[regionCLI]().
			EnableCompletion().
			Stdout(&buffer).
			Args([]string{"__complete", "export", "--backup", ""})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		expected := `{"candidates":[` +
			`{"value":"us-east","display":"us-east","tag":"values"}],` +
			`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"Backup region"}`

		assert.Equal(t, expected, buffer.String())
	})

	t.Run("required positional", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[regionCLI]().
			EnableCompletion().
			Stdout(&buffer).
			Args([]string{"__complete", "export", ""})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		expected := `{"candidates":[` +
			`{"value":"eu-west","display":"eu-west","tag":"arguments"},` +
			`{"value":"us-east","display":"us-east","tag":"arguments"}],` +
			`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":""}`

		assert.Equal(t, expected, buffer.String())
	})
}

type manifestCLI struct {
	noopRunner

	Manifest conga.OptionalFlag[*conga.File] `glob:"*.yaml" help:"Manifest to apply"`
}

func TestCompletion_PointerFieldReceivesTags(t *testing.T) {
	t.Parallel()

	dir := t.TempDir() + string(filepath.Separator)
	assert.NoError(t, os.WriteFile(dir+"deploy.yaml", nil, 0o600))
	assert.NoError(t, os.WriteFile(dir+"notes.txt", nil, 0o600))

	var buffer bytes.Buffer

	app := conga.New[manifestCLI]().
		EnableCompletion().
		Stdout(&buffer).
		Args([]string{"__complete", "export", "--manifest", dir})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)

	expected := `{"candidates":[` +
		`{"value":` + string(jsonwire.AppendString(nil, dir+"deploy.yaml")) + `,"display":"deploy.yaml","style":"yellow","tag":"files"}],` +
		`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"Manifest to apply"}`

	assert.Equal(t, expected, buffer.String())
}

// releaseFile offers only release manifests.
type releaseFile string

func (releaseFile) MatchFile(path string, _ fs.DirEntry) bool {
	return strings.HasSuffix(path, ".release")
}

func (f *releaseFile) UnmarshalText(text []byte) error {
	*f = releaseFile(text)

	return nil
}

// chartDir offers only chart directories.
type chartDir string

func (chartDir) MatchDir(_ string, entry fs.DirEntry) bool {
	return strings.HasPrefix(entry.Name(), "chart-")
}

func (d *chartDir) UnmarshalText(text []byte) error {
	*d = chartDir(text)

	return nil
}

// backupPath offers only backups, whether files or directories.
type backupPath string

func (backupPath) MatchPath(_ string, entry fs.DirEntry) bool {
	return strings.HasPrefix(entry.Name(), "backup-")
}

func (p *backupPath) UnmarshalText(text []byte) error {
	*p = backupPath(text)

	return nil
}

type restoreCLI struct {
	noopRunner

	Release conga.OptionalFlag[*releaseFile] `help:"Release manifest"`
	Chart   conga.OptionalFlag[*chartDir]    `help:"Chart directory"`
	Backup  conga.OptionalFlag[*backupPath]  `help:"Backup to restore"`
}

func TestCompletion_PointerFieldFilters(t *testing.T) {
	t.Parallel()

	t.Run("file filter", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir() + string(filepath.Separator)
		assert.NoError(t, os.WriteFile(dir+"api.release", nil, 0o600))
		assert.NoError(t, os.WriteFile(dir+"notes.txt", nil, 0o600))

		var buffer bytes.Buffer

		app := conga.New[restoreCLI]().
			EnableCompletion().
			Stdout(&buffer).
			Args([]string{"__complete", "export", "--release", dir})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		expected := `{"candidates":[` +
			`{"value":` + string(jsonwire.AppendString(nil, dir+"api.release")) + `,"display":"api.release","tag":"files"}],` +
			`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"Release manifest"}`

		assert.Equal(t, expected, buffer.String())
	})

	t.Run("directory filter", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir() + string(filepath.Separator)
		assert.NoError(t, os.Mkdir(dir+"chart-api", 0o700))
		assert.NoError(t, os.Mkdir(dir+"docs", 0o700))
		assert.NoError(t, os.WriteFile(dir+"chart-notes.txt", nil, 0o600))

		var buffer bytes.Buffer

		app := conga.New[restoreCLI]().
			EnableCompletion().
			Stdout(&buffer).
			Args([]string{"__complete", "export", "--chart", dir})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		expected := `{"candidates":[` +
			`{"value":` + string(jsonwire.AppendString(nil, dir+"chart-api/")) + `,"display":"chart-api/","style":"bold blue","tag":"directories"}],` +
			`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":true},"usage":"Chart directory"}`

		assert.Equal(t, expected, buffer.String())
	})

	t.Run("path filter", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir() + string(filepath.Separator)
		assert.NoError(t, os.Mkdir(dir+"backup-daily", 0o700))
		assert.NoError(t, os.Mkdir(dir+"docs", 0o700))
		assert.NoError(t, os.WriteFile(dir+"backup-db.dump", nil, 0o600))
		assert.NoError(t, os.WriteFile(dir+"notes.txt", nil, 0o600))

		var buffer bytes.Buffer

		app := conga.New[restoreCLI]().
			EnableCompletion().
			Stdout(&buffer).
			Args([]string{"__complete", "export", "--backup", dir})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)

		expected := `{"candidates":[` +
			`{"value":` + string(jsonwire.AppendString(nil, dir+"backup-daily/")) + `,"display":"backup-daily/","style":"bold blue","tag":"directories"},` +
			`{"value":` + string(jsonwire.AppendString(nil, dir+"backup-db.dump")) + `,"display":"backup-db.dump","tag":"files"}],` +
			`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"Backup to restore"}`

		assert.Equal(t, expected, buffer.String())
	})
}

// imageRef names a container image. Its Predict has a pointer receiver and
// reads the registry it holds.
type imageRef struct {
	registry string
	name     string
}

func (r *imageRef) UnmarshalText(text []byte) error {
	r.registry, r.name, _ = strings.Cut(string(text), "/")

	return nil
}

func (r *imageRef) Predict() predict.Predictor {
	registry := cmp.Or(r.registry, "ghcr.io")

	return predict.Values(registry+"/api", registry+"/web")
}

type imageCLI struct {
	noopRunner

	Image conga.OptionalFlag[*imageRef] `help:"Image to deploy"`
}

func TestCompletion_PointerReceiverPredictReadsReceiver(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[imageCLI]().
		EnableCompletion().
		Stdout(&buffer).
		Args([]string{"__complete", "export", "--image", ""})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)

	expected := `{"candidates":[` +
		`{"value":"ghcr.io/api","display":"ghcr.io/api","tag":"values"},` +
		`{"value":"ghcr.io/web","display":"ghcr.io/web","tag":"values"}],` +
		`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},"usage":"Image to deploy"}`

	assert.Equal(t, expected, buffer.String())
}
