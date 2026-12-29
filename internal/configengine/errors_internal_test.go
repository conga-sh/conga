package configengine

import (
	"errors"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/configdata"
	"github.com/conga-sh/conga/internal/errlines"
)

// pieceCauseError is a decoder error that supplies origins and a hint.
type pieceCauseError struct {
	origins []string
	hint    string
}

func (e *pieceCauseError) Error() string     { return "decode failed" }
func (e *pieceCauseError) Origins() []string { return e.origins }
func (e *pieceCauseError) Hint() string      { return e.hint }

// originsHinter mirrors conga.Originer and conga.Hinter, which this package
// cannot import.
type originsHinter interface {
	error
	Origins() []string
	Hint() string
}

func TestConfigError_PiecesReachTheCause(t *testing.T) {
	t.Parallel()

	cause := &pieceCauseError{origins: []string{"config.hcl"}, hint: "use an unlabeled block"}

	tests := []struct {
		name        string
		err         *configError
		wantOrigins []string
		wantHint    string
	}{
		{
			name:        "own values win",
			err:         &configError{msg: "load failed", origin: "config file \"own.hcl\"", hint: "own hint", cause: cause},
			wantOrigins: []string{`config file "own.hcl"`},
			wantHint:    "own hint",
		},
		{
			name:        "own empty, the cause supplies them",
			err:         &configError{msg: "load failed", cause: cause},
			wantOrigins: []string{"config.hcl"},
			wantHint:    "use an unlabeled block",
		},
		{
			name:        "own origin only, the cause supplies the hint",
			err:         &configError{msg: "load failed", origin: "file", cause: cause},
			wantOrigins: []string{"file"},
			wantHint:    "use an unlabeled block",
		},
		{
			name: "both empty",
			err:  &configError{msg: "load failed", cause: errors.New("plain")},
		},
		{
			name: "no cause",
			err:  &configError{msg: "load failed"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, "load failed", test.err.Error())
			assert.Equal(t, test.wantOrigins, test.err.Origins())
			assert.Equal(t, "", errlines.Note(test.err))
			assert.Equal(t, test.wantHint, test.err.Hint())

			found := assertx.ErrorAs[originsHinter](t, test.err)
			assert.Equal(t, test.wantOrigins, found.Origins())
			assert.Equal(t, test.wantHint, found.Hint())

			assert.Equal(t, test.wantOrigins, errlines.Origins(test.err))
			assert.Equal(t, test.wantHint, errlines.Hint(test.err))
		})
	}
}

func TestConfigError_Error(t *testing.T) {
	t.Parallel()

	t.Run("explicit msg takes precedence", func(t *testing.T) {
		t.Parallel()

		err := &configError{
			path:  "config.yaml",
			msg:   "custom error message",
			cause: errors.New("underlying cause"),
		}

		msg := err.Error()

		assert.Equal(t, "custom error message", msg)
	})

	t.Run("formats path and cause when msg is empty", func(t *testing.T) {
		t.Parallel()

		err := &configError{
			path:  "app.json",
			cause: errors.New("permission denied"),
		}

		msg := err.Error()

		assert.Equal(t, `config file "app.json": permission denied`, msg)
	})

	t.Run("formats backslash path and cause when msg is empty", func(t *testing.T) {
		t.Parallel()

		err := &configError{
			path:  `C:\Users\me\app.json`,
			cause: errors.New("permission denied"),
		}

		msg := err.Error()

		assert.Equal(t, `config file "C:\Users\me\app.json": permission denied`, msg)
	})

	t.Run("formats path when only path provided", func(t *testing.T) {
		t.Parallel()

		err := &configError{
			path: "app.json",
		}

		msg := err.Error()

		assert.Equal(t, `config file "app.json" error`, msg)
	})

	t.Run("formats backslash path when only path provided", func(t *testing.T) {
		t.Parallel()

		err := &configError{
			path: `C:\Users\me\app.json`,
		}

		msg := err.Error()

		assert.Equal(t, `config file "C:\Users\me\app.json" error`, msg)
	})

	t.Run("returns cause error when only cause provided", func(t *testing.T) {
		t.Parallel()

		err := &configError{
			cause: errors.New("read failed"),
		}

		msg := err.Error()

		assert.Equal(t, "read failed", msg)
	})

	t.Run("returns generic error when all fields empty", func(t *testing.T) {
		t.Parallel()

		err := &configError{}

		msg := err.Error()

		assert.Equal(t, "config error", msg)
	})
}

func TestConfigError_Unwrap(t *testing.T) {
	t.Parallel()

	cause := errors.New("read failed")

	assertx.ErrorCause(t, &configError{path: "app.json", cause: cause}, cause)
	assertx.NoErrorCause(t, &configError{path: "app.json"})
}

func TestConfigError_NoteOwnWinsAndCauseFills(t *testing.T) {
	t.Parallel()

	cause := &noteCauseError{note: "from the cause"}

	assert.Equal(t, "own note", (&configError{msg: "m", cause: cause}).withNote("own note").Note())
	assert.Equal(t, "from the cause", (&configError{msg: "m", cause: cause}).Note())
	assert.Equal(t, "", (&configError{msg: "m", cause: errors.New("plain")}).Note())
	assert.Equal(t, "", (&configError{msg: "m"}).Note())
	assert.Equal(t, "own note", errlines.Note((&configError{msg: "m"}).withNote("own note")))
}

// noteCauseError is a decoder error that supplies a note.
type noteCauseError struct {
	note string
}

func (e *noteCauseError) Error() string { return "decode failed" }
func (e *noteCauseError) Note() string  { return e.note }

func TestFailureOf(t *testing.T) {
	t.Parallel()

	t.Run("returns false for non-configError", func(t *testing.T) {
		t.Parallel()

		got, ok := FailureOf(errors.New("plain"))

		assert.False(t, ok)
		assert.Equal(t, Failure{}, got)
	})

	t.Run("returns false when path is empty", func(t *testing.T) {
		t.Parallel()

		got, ok := FailureOf(&configError{msg: "bad", kind: FailureInvalid})

		assert.False(t, ok)
		assert.Equal(t, Failure{}, got)
	})

	t.Run("returns record when path is set", func(t *testing.T) {
		t.Parallel()

		err := &configError{
			path:       "app.toml",
			searchPath: "app.toml",
			kind:       FailureMissing,
			branch:     FailureBranchEnv,
			envKey:     "APP_CONFIG",
			unread:     []configdata.File{{Path: "next.toml", SearchPath: "next.toml"}},
			conflicts:  []string{"both2"},
		}

		got, ok := FailureOf(err)

		assert.True(t, ok)
		assert.Equal(t, Failure{
			Path:       "app.toml",
			SearchPath: "app.toml",
			Kind:       FailureMissing,
			Branch:     FailureBranchEnv,
			EnvKey:     "APP_CONFIG",
			Unread:     []configdata.File{{Path: "next.toml", SearchPath: "next.toml"}},
			Conflicts:  []string{"both2"},
		}, got)
	})
}
