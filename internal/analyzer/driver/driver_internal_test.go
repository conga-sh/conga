package driver

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"
	"golang.org/x/tools/go/analysis"
)

func TestRelativePath_FileBelowDirectory(t *testing.T) {
	t.Parallel()

	relative := relativePath(filepath.FromSlash("/work/app"), filepath.FromSlash("/work/app/cmd/main.go"))

	assert.Equal(t, filepath.FromSlash("cmd/main.go"), relative)
}

func TestRelativePath_FileOutsideDirectory(t *testing.T) {
	t.Parallel()

	relative := relativePath(filepath.FromSlash("/work/app"), filepath.FromSlash("/work/other/main.go"))

	assert.Equal(t, filepath.FromSlash("/work/other/main.go"), relative)
}

func TestRelativePath_SiblingSharingNamePrefix(t *testing.T) {
	t.Parallel()

	relative := relativePath(filepath.FromSlash("/work/app"), filepath.FromSlash("/work/application/main.go"))

	assert.Equal(t, filepath.FromSlash("/work/application/main.go"), relative)
}

func TestRunRelative_PrintsRelatedInformation(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	cwd, err := os.Getwd()
	assert.NoError(t, err)

	filePath := relativePath(cwd, filepath.Join(cwd, "..", "..", "cond", "cond.go"))
	position := filePath + ":18:1: "
	want := position + "stub diagnostic\n" + position + "\tstub related note\n"

	exitCode, handled := runRelative(newStubAnalyzer(), []string{"-test=false", "github.com/conga-sh/conga/internal/cond"}, &buffer)

	assert.True(t, handled)
	assert.Equal(t, 3, exitCode)
	assert.Equal(t, want, buffer.String())
}

// newStubAnalyzer returns an analyzer reporting one diagnostic, with one
// related note, at the first file of every package it runs on.
func newStubAnalyzer() *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "stub",
		Doc:  "reports one diagnostic with related information per package",
		Run: func(pass *analysis.Pass) (any, error) {
			if len(pass.Files) == 0 {
				return nil, nil
			}

			position := pass.Files[0].Package
			pass.Report(analysis.Diagnostic{
				Pos:     position,
				Message: "stub diagnostic",
				Related: []analysis.RelatedInformation{{Pos: position, Message: "stub related note"}},
			})

			return nil, nil
		},
	}
}
