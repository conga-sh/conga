package config_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/decoder/yaml"
)

type TestAppCLI struct {
	ConfigFile  conga.ConfigFile           `help:"Config file path"`
	Port        conga.OptionalFlag[int]    `default:"8080"          env:"CONGA_TEST_APP_PORT" name:"port" short:"p"`
	Host        conga.OptionalFlag[string] `default:"127.0.0.1"     env:"CONGA_TEST_APP_HOST" name:"host" short:"h"`
	Environment conga.OptionalFlag[string] `default:"dev"           name:"env"`
	Debug       conga.OptionalFlag[bool]   `name:"debug"            short:"d"`
	Server      conga.Command[ServerCmd]   `name:"server"`
}

type ServerCmd struct {
	WorkerCount conga.OptionalFlag[int]    `default:"4"         name:"workers" short:"w"`
	Zone        conga.OptionalFlag[string] `default:"us-east-1" name:"zone"`
}

func (s *ServerCmd) Run(_ context.Context, _ *conga.Session) error {
	fmt.Printf("server running: workers=%d zone=%s\n", s.WorkerCount.Get(), s.Zone.Get())

	return nil
}

func (a *TestAppCLI) Run(_ context.Context, _ *conga.Session) error {
	fmt.Printf("app running: port=%d host=%s env=%s debug=%t (config=%s source=%s)\n",
		a.Port.Get(), a.Host.Get(), a.Environment.Get(), a.Debug.Get(), a.ConfigFile.Path(), a.ConfigFile.Source())

	return nil
}

func mainTestApp() {
	app := conga.New[TestAppCLI]().
		Name("test-app").
		RegisterDecoder(".yaml", yaml.Decode).
		RegisterDecoder(".yml", yaml.Decode).
		RegisterDecoder(".toml", toml.Decode).
		RegisterDecoder(".json", json.Decode)

	if err := app.Run(); err != nil {
		app.Exit(err)
	}
}

func TestMain(m *testing.M) {
	// Keep golden help screens at the engine default width: an exported
	// COLUMNS would otherwise wrap every fixture at the developer's terminal
	// width.
	os.Unsetenv("COLUMNS")

	// Keep error output plain: an exported color variable would add escape
	// codes to every App.Exit test. Color tests set what they need.
	for _, name := range []string{"CONGA_COLOR", "NO_COLOR", "CLICOLOR", "TERM"} {
		os.Unsetenv(name)
	}

	testscript.Main(m, map[string]func(){
		"test-app": mainTestApp,
	})
}

func TestScripts(t *testing.T) {
	t.Parallel()

	testscript.Run(t, testscript.Params{
		Dir: "testdata/config",
		Cmds: map[string]func(testScript *testscript.TestScript, neg bool, args []string){
			"exit-status": exitStatusCmd,
		},
	})
}

func exitStatusCmd(testScript *testscript.TestScript, neg bool, args []string) {
	if len(args) < 2 {
		testScript.Fatalf("usage: exit-status <code> <program> [args...]")
	}

	expected, err := strconv.Atoi(args[0])
	if err != nil {
		testScript.Fatalf("invalid exit code %q: %v", args[0], err)
	}

	err = testScript.Exec(args[1], args[2:]...)

	actual := 0

	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		actual = exitErr.ExitCode()
	} else if err != nil {
		testScript.Fatalf("exec %s: %v", args[1], err)
	}

	if neg {
		if actual == expected {
			testScript.Fatalf("unexpected exit status %d from %s", actual, args[1])
		}

		return
	}

	if actual != expected {
		testScript.Fatalf("expected exit status %d from %s, got %d", expected, args[1], actual)
	}
}
