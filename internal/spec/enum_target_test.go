package spec_test

import (
	"os"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/predict"
)

// enumFileFilter implements predict.FileFilterable with a value receiver.
type enumFileFilter string

func (enumFileFilter) MatchFile(string, os.DirEntry) bool { return true }

func (f *enumFileFilter) UnmarshalText(text []byte) error {
	*f = enumFileFilter(text)

	return nil
}

// enumDirFilter implements predict.DirFilterable with a pointer receiver.
type enumDirFilter string

func (*enumDirFilter) MatchDir(string, os.DirEntry) bool { return true }

func (f *enumDirFilter) UnmarshalText(text []byte) error {
	*f = enumDirFilter(text)

	return nil
}

// enumPathFilter implements predict.PathFilterable.
type enumPathFilter string

func (enumPathFilter) MatchPath(string, os.DirEntry) bool { return true }

func (f *enumPathFilter) UnmarshalText(text []byte) error {
	*f = enumPathFilter(text)

	return nil
}

func TestBuild_EnumOnFilterableTypeRejected(t *testing.T) {
	t.Parallel()

	assertRejected := func(t *testing.T, err error, expected string) {
		t.Helper()

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, expected, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, `use a string field with tag "enum" to accept a fixed set of names`, errlines.Hint(err))
	}

	t.Run("FileFilterable value receiver", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Env mockFlag[enumFileFilter] `enum:"dev,prod"`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, `struct CLI field Env: tag "enum" is not supported on spec_test.enumFileFilter`)
	})

	t.Run("DirFilterable pointer receiver", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Env mockArg[enumDirFilter] `enum:"dev,prod"`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, `struct CLI field Env: tag "enum" is not supported on spec_test.enumDirFilter`)
	})

	t.Run("PathFilterable slice", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Env mockFlag[[]enumPathFilter] `enum:"dev,prod"`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, `struct CLI field Env: tag "enum" is not supported on spec_test.enumPathFilter`)
	})
}

func TestBuild_EnumWithPathPredictorRejected(t *testing.T) {
	t.Parallel()

	const (
		fileMessage = `struct CLI field Env: tag "enum" cannot be combined with predictor:"file"`
		fileHint    = `drop tag "enum" and use predictor:"file:<patterns>" to filter completion candidates`
	)

	assertRejected := func(t *testing.T, err error, expected, hint string) {
		t.Helper()

		assert.True(t, spec.IsSchemaError(err))
		assert.Equal(t, expected, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, hint, errlines.Hint(err))
	}

	t.Run("file", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Env mockFlag[string] `enum:"dev,prod" predictor:"file"`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, fileMessage, fileHint)
	})

	t.Run("file with patterns", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Env mockFlag[string] `enum:"dev,prod" predictor:"file:*.yaml"`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, fileMessage, fileHint)
	})

	t.Run("file with surrounding spaces", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Env mockArg[string] `enum:"dev,prod" predictor:" file "`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, fileMessage, fileHint)
	})

	t.Run("dir", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Env mockFlag[string] `enum:"dev,prod" predictor:"dir"`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, `struct CLI field Env: tag "enum" cannot be combined with predictor:"dir"`, "")
	})

	t.Run("exec", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Env mockFlag[string] `enum:"dev,prod" predictor:"exec"`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, `struct CLI field Env: tag "enum" cannot be combined with predictor:"exec"`, "")
	})

	t.Run("executable names exec", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Env mockFlag[string] `enum:"dev,prod" predictor:"executable"`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, `struct CLI field Env: tag "enum" cannot be combined with predictor:"exec"`, "")
	})

	t.Run("symlink", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Env mockFlag[string] `enum:"dev,prod" predictor:"symlink"`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, `struct CLI field Env: tag "enum" cannot be combined with predictor:"symlink"`, "")
	})

	t.Run("symlinks names symlink", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Env mockFlag[string] `enum:"dev,prod" predictor:"symlinks"`
		}

		_, err := buildSchema(&CLI{}, "app", spec.Options{})

		assertRejected(t, err, `struct CLI field Env: tag "enum" cannot be combined with predictor:"symlink"`, "")
	})
}

func TestBuild_EnumWithMalformedFilePredictorReportsSyntax(t *testing.T) {
	t.Parallel()

	type CLI struct {
		Env mockFlag[string] `enum:"dev,prod" predictor:"file:"`
	}

	_, err := buildSchema(&CLI{}, "app", spec.Options{})

	assert.True(t, spec.IsSchemaError(err))
	assert.Equal(t, `struct CLI field Env: invalid predictor syntax "file:": file filter pattern cannot be empty`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
}

func TestBuild_EnumWithNonPathPredictorBuilds(t *testing.T) {
	t.Parallel()

	assertBuilt := func(t *testing.T, cmdSpec *spec.Command, err error) {
		t.Helper()

		assert.NoError(t, err)
		assert.Equal(t, []string{"dev", "prod"}, cmdSpec.Flags[0].Enum)
	}

	t.Run("none", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Env mockFlag[string] `enum:"dev,prod" predictor:"none"`
		}

		cmdSpec, err := buildSchema(&CLI{}, "app", spec.Options{
			RegisteredPredictors: map[string]predict.Predictor{"envs": predict.Values("dev", "prod")},
		})

		assertBuilt(t, cmdSpec, err)
	})

	t.Run("off", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Env mockFlag[string] `enum:"dev,prod" predictor:"off"`
		}

		cmdSpec, err := buildSchema(&CLI{}, "app", spec.Options{
			RegisteredPredictors: map[string]predict.Predictor{"envs": predict.Values("dev", "prod")},
		})

		assertBuilt(t, cmdSpec, err)
	})

	t.Run("registered", func(t *testing.T) {
		t.Parallel()

		type CLI struct {
			Env mockFlag[string] `enum:"dev,prod" predictor:"envs"`
		}

		cmdSpec, err := buildSchema(&CLI{}, "app", spec.Options{
			RegisteredPredictors: map[string]predict.Predictor{"envs": predict.Values("dev", "prod")},
		})

		assertBuilt(t, cmdSpec, err)
	})
}
