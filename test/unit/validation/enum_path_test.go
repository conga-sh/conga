package validation_test

import (
	"context"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/network"
	"github.com/conga-sh/conga/predict"
)

type enumFileCLI struct {
	Env conga.OptionalFlag[conga.File] `enum:"dev.yaml,prod.yaml"`
}

func (c *enumFileCLI) Run(context.Context, *conga.Session) error { return nil }

type enumDirArgCLI struct {
	Env conga.RequiredArg[conga.Dir] `enum:"dev,prod"`
}

func (c *enumDirArgCLI) Run(context.Context, *conga.Session) error { return nil }

type enumFileContentCLI struct {
	Env conga.OptionalFlag[conga.FileContent] `enum:"dev.yaml,prod.yaml"`
}

func (c *enumFileContentCLI) Run(context.Context, *conga.Session) error { return nil }

type enumFileSliceCLI struct {
	Env conga.OptionalFlag[[]conga.File] `enum:"dev.yaml,prod.yaml"`
}

func (c *enumFileSliceCLI) Run(context.Context, *conga.Session) error { return nil }

type enumFilePointerCLI struct {
	Env conga.OptionalFlag[*conga.File] `enum:"dev.yaml,prod.yaml"`
}

func (c *enumFilePointerCLI) Run(context.Context, *conga.Session) error { return nil }

type enumFilePointerSliceCLI struct {
	Env conga.OptionalFlag[[]*conga.File] `enum:"dev.yaml,prod.yaml"`
}

func (c *enumFilePointerSliceCLI) Run(context.Context, *conga.Session) error { return nil }

type enumFileNoPredictorCLI struct {
	Env conga.OptionalFlag[conga.File] `enum:"dev.yaml,prod.yaml" predictor:"none"`
}

func (c *enumFileNoPredictorCLI) Run(context.Context, *conga.Session) error { return nil }

type enumFileExecutableCLI struct {
	Tool conga.OptionalFlag[conga.File] `enum:"make,go" executable:"true"`
}

func (c *enumFileExecutableCLI) Run(context.Context, *conga.Session) error { return nil }

type enumFileExecutableFalseCLI struct {
	Tool conga.OptionalFlag[conga.File] `enum:"make,go" executable:"false"`
}

func (c *enumFileExecutableFalseCLI) Run(context.Context, *conga.Session) error { return nil }

type enumFileSymlinkCLI struct {
	Link conga.OptionalFlag[conga.File] `enum:"current,previous" symlink:"true"`
}

func (c *enumFileSymlinkCLI) Run(context.Context, *conga.Session) error { return nil }

type globFileCLI struct {
	Env conga.OptionalFlag[conga.File] `glob:"*.yaml"`
}

func (c *globFileCLI) Run(context.Context, *conga.Session) error { return nil }

type pointerFileExistingCLI struct {
	Manifest conga.OptionalFlag[*conga.File] `existing:"true"`
}

func (c *pointerFileExistingCLI) Run(context.Context, *conga.Session) error { return nil }

type enumRegisteredPredictorCLI struct {
	Env conga.OptionalFlag[string] `enum:"dev,prod" predictor:"envs"`
}

func (c *enumRegisteredPredictorCLI) Run(context.Context, *conga.Session) error { return nil }

type enumHTTPMethodCLI struct {
	Method conga.OptionalFlag[network.HTTPMethod] `enum:"GET,POST"`
}

func (c *enumHTTPMethodCLI) Run(context.Context, *conga.Session) error { return nil }

func TestSchema_EnumOnPathTypeRejected(t *testing.T) {
	t.Parallel()

	const (
		fileHint   = `use tag "glob" to filter completion candidates, or a string field with tag "enum" to accept a fixed set of names`
		stringHint = `use a string field with tag "enum" to accept a fixed set of names`
	)

	t.Run("File flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumFileCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct enumFileCLI field Env: tag "enum" is not supported on conga.File`, "", fileHint)
	})

	t.Run("Dir argument", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumDirArgCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct enumDirArgCLI field Env: tag "enum" is not supported on conga.Dir`, "", stringHint)
	})

	t.Run("FileContent flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumFileContentCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct enumFileContentCLI field Env: tag "enum" is not supported on conga.FileContent`, "", stringHint)
	})

	t.Run("File slice flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumFileSliceCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct enumFileSliceCLI field Env: tag "enum" is not supported on conga.File`, "", fileHint)
	})

	t.Run("File pointer flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumFilePointerCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct enumFilePointerCLI field Env: tag "enum" is not supported on conga.File`, "", fileHint)
	})

	t.Run("File pointer slice flag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumFilePointerSliceCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct enumFilePointerSliceCLI field Env: tag "enum" is not supported on conga.File`, "", fileHint)
	})

	t.Run("File with predictor none", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumFileNoPredictorCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct enumFileNoPredictorCLI field Env: tag "enum" is not supported on conga.File`, "", fileHint)
	})

	t.Run("File with executable", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumFileExecutableCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct enumFileExecutableCLI field Tool: tag "enum" is not supported on conga.File`, "", stringHint)
	})

	t.Run("File with executable false", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumFileExecutableFalseCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct enumFileExecutableFalseCLI field Tool: tag "enum" is not supported on conga.File`, "", stringHint)
	})

	t.Run("File with symlink", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumFileSymlinkCLI]().Args(nil)

		err := app.Run()

		assertSchemaRejected(t, err, `struct enumFileSymlinkCLI field Link: tag "enum" is not supported on conga.File`, "", stringHint)
	})
}

func TestSchema_EnumNextToPathRulesBuilds(t *testing.T) {
	t.Parallel()

	t.Run("File with glob and no enum", func(t *testing.T) {
		t.Parallel()

		app := conga.New[globFileCLI]().Args(nil)

		err := app.Run()

		assert.NoError(t, err)
	})

	t.Run("File pointer with a domain tag", func(t *testing.T) {
		t.Parallel()

		app := conga.New[pointerFileExistingCLI]().Args(nil)

		err := app.Run()

		assert.NoError(t, err)
	})

	t.Run("string with enum and a registered predictor", func(t *testing.T) {
		t.Parallel()

		app := conga.New[enumRegisteredPredictorCLI]().
			Predictor("envs", predict.Values("dev", "prod")).
			Args(nil)

		err := app.Run()

		assert.NoError(t, err)
	})

	t.Run("predictable domain type with enum", func(t *testing.T) {
		t.Parallel()

		cli := new(enumHTTPMethodCLI)
		app := conga.New(cli).Args([]string{"--method", "POST"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, network.HTTPMethod("POST"), cli.Method.Get())
	})
}
