package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"github.com/conga-sh/conga/_examples/internal/testutil"
)

func TestMain(m *testing.M) {
	testutil.Main(m, map[string]func(){
		"shell-completion": main,
	})
}

func TestScripts(t *testing.T) {
	t.Parallel()

	editorDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(editorDir, "fake-editor.exe"), []byte("fake"), 0o755); err != nil {
		t.Fatal(err)
	}

	testscript.Run(t, testscript.Params{
		Dir:  "testdata",
		Cmds: testutil.Commands(),
		Setup: func(env *testscript.Env) error {
			parts := filepath.SplitList(env.Getenv("PATH"))
			if len(parts) > 0 {
				env.Setenv("PATH", parts[0]+string(os.PathListSeparator)+editorDir)
			} else {
				env.Setenv("PATH", editorDir)
			}

			return nil
		},
	})
}
