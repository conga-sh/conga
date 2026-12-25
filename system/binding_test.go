package system_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"os/user"
	"runtime"
	"syscall"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/signals"
	"github.com/conga-sh/conga/system"
)

func TestSignal(t *testing.T) {
	t.Parallel()

	cli := new(sysTestCLI)
	app := conga.New(cli).
		Args([]string{"-s", "SIGHUP"}).
		Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, syscall.SIGHUP, cli.Sig.Get())
}

func TestSignal_InvalidName(t *testing.T) {
	t.Parallel()

	app := conga.New[sysTestCLI]().
		Args([]string{"-s", "NOTASIGNAL"}).
		Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `unknown or invalid signal "NOTASIGNAL" for flag --sig`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestSignal_Completion(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[sysTestCLI]().
		EnableCompletion().
		Stdout(&buffer).
		Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup).
		Args([]string{"__complete", "export", "--sig", ""})

	err := app.Run()

	assert.NoError(t, err)

	var result exportResult

	assert.NoError(t, json.Unmarshal(buffer.Bytes(), &result))
	assert.Equal(t, exportDirectives{
		KeepOrder: false,
		Messages:  []string{},
		NoPrefix:  false,
		NoSpace:   false,
	}, result.Directives)
	assert.Equal(t, "", result.Usage)
	assert.SliceContains(t, result.Candidates, exportCandidate{
		Value:       "SIGTERM",
		Display:     "SIGTERM",
		Description: "Termination signal (graceful shutdown request)",
		Style:       "yellow",
		Tag:         "signals",
	})
}

func TestSignal_EnumNarrowsCompletion(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[enumSignalCLI]().
		EnableCompletion().
		Stdout(&buffer).
		Args([]string{"__complete", "export", "--signal", ""})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, `{"candidates":[`+
		`{"value":"HUP","display":"HUP","description":"Hangup detected on controlling terminal","style":"yellow","tag":"signals"},`+
		`{"value":"INT","display":"INT","description":"Interrupt from keyboard (Ctrl+C)","style":"yellow","tag":"signals"},`+
		`{"value":"TERM","display":"TERM","description":"Termination signal (graceful shutdown request)","style":"yellow","tag":"signals"}],`+
		`"directives":{"keeporder":false,"messages":[],"noprefix":false,"nospace":false},`+
		`"usage":"Signal name or number (e.g. SIGTERM, 9)"}`, buffer.String())
}

func TestSignal_WithoutEnumCompletesEverySignal(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[enumSignalCLI]().
		EnableCompletion().
		Stdout(&buffer).
		Args([]string{"__complete", "export", "--any-signal", ""})

	err := app.Run()

	assert.NoError(t, err)

	var result exportResult

	assert.NoError(t, json.Unmarshal(buffer.Bytes(), &result))
	assert.Equal(t, exportDirectives{
		KeepOrder: false,
		Messages:  []string{},
		NoPrefix:  false,
		NoSpace:   false,
	}, result.Directives)
	assert.Equal(t, "Signal name or number (e.g. SIGTERM, 9)", result.Usage)
	assert.SliceContains(t, result.Candidates, exportCandidate{
		Value:       "SIGTERM",
		Display:     "SIGTERM",
		Description: "Termination signal (graceful shutdown request)",
		Style:       "yellow",
		Tag:         "signals",
	})
	assert.SliceContains(t, result.Candidates, exportCandidate{
		Value:       "KILL",
		Display:     "KILL",
		Description: "Kill signal (cannot be caught or ignored)",
		Style:       "red",
		Tag:         "signals",
	})
}

func TestUser(t *testing.T) {
	t.Parallel()

	curr, err := user.Current()
	assert.NoError(t, err)

	cli := new(sysTestCLI)
	app := conga.New(cli).
		Args([]string{"-u", curr.Username}).
		Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, curr.Username, cli.Usr.Get().Username)
	assert.Equal(t, curr.Uid, cli.Usr.Get().Uid)
}

func TestUser_UnknownUser(t *testing.T) {
	t.Parallel()

	app := conga.New[sysTestCLI]().
		Args([]string{"-u", "no-such-user-conga-test"}).
		Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `unknown user "no-such-user-conga-test" for flag --usr`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.ErrorAs[user.UnknownUserError](t, err)
}

func TestGroup(t *testing.T) {
	t.Parallel()

	curr, err := user.Current()
	assert.NoError(t, err)

	grp, err := user.LookupGroupId(curr.Gid)
	assert.NoError(t, err)

	cli := new(sysTestCLI)
	app := conga.New(cli).
		Args([]string{"-g", grp.Name}).
		Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, grp.Name, cli.Grp.Get().Name)
	assert.Equal(t, grp.Gid, cli.Grp.Get().Gid)
}

func TestGroup_UnknownGroup(t *testing.T) {
	t.Parallel()

	app := conga.New[sysTestCLI]().
		Args([]string{"-g", "no-such-group-conga-test"}).
		Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `unknown group "no-such-group-conga-test" for flag --grp`, err.Error())
	assert.Zero(t, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.ErrorAs[user.UnknownGroupError](t, err)
}

func TestDefaultTypeHelp(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[sysHelpCLI]().
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()
	assert.NoError(t, err)

	output := buffer.String()

	for _, testCase := range []struct {
		name string
		want string
	}{
		{"EnvVar", "Environment variable name (e.g. PATH)"},
		{"Group", "System group name"},
		{"Locale", "Locale identifier (e.g. en_US.UTF-8)"},
		{"PID", "Process ID (a positive integer)"},
		{"Process", "Process executable name (e.g. postgres)"},
		{"Signal", "Signal name or number (e.g. SIGTERM, 9)"},
		{"User", "System username"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Contains(t, output, testCase.want)
		})
	}
}

type exportCandidate struct {
	Value       string `json:"value"`
	Display     string `json:"display"`
	Description string `json:"description"`
	Style       string `json:"style"`
	Tag         string `json:"tag"`
	Alias       bool   `json:"alias"`
}

type exportDirectives struct {
	KeepOrder bool     `json:"keeporder"`
	Messages  []string `json:"messages"`
	NoPrefix  bool     `json:"noprefix"`
	NoSpace   bool     `json:"nospace"`
}

type exportResult struct {
	Candidates []exportCandidate `json:"candidates"`
	Directives exportDirectives  `json:"directives"`
	Usage      string            `json:"usage"`
}

type sysHelpCLI struct {
	Env     conga.OptionalFlag[system.EnvVar]
	Group   conga.OptionalFlag[system.Group]
	Locale  conga.OptionalFlag[system.Locale]
	PID     conga.OptionalFlag[system.PID]
	Process conga.OptionalFlag[system.Process]
	Signal  conga.OptionalFlag[system.Signal]
	User    conga.OptionalFlag[system.User]
}

func (c *sysHelpCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type enumSignalCLI struct {
	Signal    conga.OptionalFlag[system.Signal] `enum:"TERM,INT,HUP"`
	AnySignal conga.OptionalFlag[system.Signal]
}

func (c *enumSignalCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type sysTestCLI struct {
	Sig conga.OptionalFlag[syscall.Signal] `short:"s"`
	Usr conga.OptionalFlag[*user.User]     `short:"u"`
	Grp conga.OptionalFlag[*user.Group]    `short:"g"`
}

func (c *sysTestCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func TestPID_UnmarshalText_Errors(t *testing.T) {
	t.Parallel()

	t.Run("not an integer is a root error", func(t *testing.T) {
		t.Parallel()

		var pid system.PID

		err := pid.UnmarshalText([]byte("abc"))

		assert.Equal(t, `invalid PID "abc"`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NoErrorCause(t, err)
	})

	t.Run("not positive is a root error", func(t *testing.T) {
		t.Parallel()

		var pid system.PID

		err := pid.UnmarshalText([]byte("-4"))

		assert.Equal(t, `invalid PID "-4"`, err.Error())
		assert.Equal(t, "must be a positive integer", errlines.Note(err))
		assertx.NoErrorCause(t, err)
	})

	t.Run("leading zero is rejected", func(t *testing.T) {
		t.Parallel()

		for _, input := range []string{"080", "-080"} {
			var pid system.PID

			err := pid.UnmarshalText([]byte(input))

			assert.Equal(t, `invalid PID "`+input+`"`, err.Error())
			assert.Equal(t, "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assertx.NoErrorCause(t, err)
		}
	})

	t.Run("hexadecimal literal is accepted", func(t *testing.T) {
		t.Parallel()

		var pid system.PID

		assert.NoError(t, pid.UnmarshalText([]byte("0x50")))
		assert.Equal(t, system.PID(80), pid)
	})
}

func TestRegisterBindings_EmptyTrimmingAndLookupErrors(t *testing.T) {
	t.Parallel()

	curr, err := user.Current()
	assert.NoError(t, err)

	grp, err := user.LookupGroupId(curr.Gid)
	assert.NoError(t, err)

	t.Run("empty and whitespace inputs", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name string
			flag string
			want string
		}{
			{name: "signal", flag: "-s", want: `invalid signal "" for flag --sig`},
			{name: "user", flag: "-u", want: `invalid user "" for flag --usr`},
			{name: "group", flag: "-g", want: `invalid group "" for flag --grp`},
		}

		for _, testCase := range cases {
			for _, blank := range []string{"", "   "} {
				app := conga.New[sysTestCLI]().
					Args([]string{testCase.flag, blank}).
					Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

				runErr := app.Run()

				assert.Error(t, runErr)
				assertx.ErrorAs[*conga.UsageError](t, runErr)
				assert.Equal(t, 2, app.ExitCode(runErr))
				assert.Equal(t, testCase.want, runErr.Error())
			}
		}
	})

	t.Run("trimmed valid inputs", func(t *testing.T) {
		t.Parallel()

		cli := new(sysTestCLI)
		app := conga.New(cli).
			Args([]string{"-s", " 0x9 ", "-u", " " + curr.Username + " ", "-g", " " + grp.Name + " "}).
			Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, syscall.SIGKILL, cli.Sig.Get())
		assert.Equal(t, curr.Username, cli.Usr.Get().Username)
		assert.Equal(t, grp.Name, cli.Grp.Get().Name)
	})

	t.Run("trimmed invalid signal", func(t *testing.T) {
		t.Parallel()

		app := conga.New[sysTestCLI]().
			Args([]string{"-s", " SIGFOO "}).
			Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

		runErr := app.Run()

		assert.Error(t, runErr)
		assertx.ErrorAs[*conga.UsageError](t, runErr)
		assert.Equal(t, 2, app.ExitCode(runErr))
		assert.Equal(t, `unknown or invalid signal "SIGFOO" for flag --sig`, runErr.Error())
	})

	t.Run("unknown user keeps cause", func(t *testing.T) {
		t.Parallel()

		app := conga.New[sysTestCLI]().
			Args([]string{"-u", " no-such-user-conga-test "}).
			Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

		runErr := app.Run()

		assert.Error(t, runErr)
		assertx.ErrorAs[*conga.UsageError](t, runErr)
		assert.Equal(t, 2, app.ExitCode(runErr))
		assert.Equal(t, `unknown user "no-such-user-conga-test" for flag --usr`, runErr.Error())
		assertx.ErrorAs[user.UnknownUserError](t, runErr)
	})

	t.Run("unknown group keeps cause", func(t *testing.T) {
		t.Parallel()

		app := conga.New[sysTestCLI]().
			Args([]string{"-g", " no-such-group-conga-test "}).
			Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

		runErr := app.Run()

		assert.Error(t, runErr)
		assertx.ErrorAs[*conga.UsageError](t, runErr)
		assert.Equal(t, 2, app.ExitCode(runErr))
		assert.Equal(t, `unknown group "no-such-group-conga-test" for flag --grp`, runErr.Error())
		assertx.ErrorAs[user.UnknownGroupError](t, runErr)
	})
}

type sigFlagCLI struct {
	Signal conga.OptionalFlag[system.Signal] `name:"signal"`
}

func (c *sigFlagCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

func TestSignal_IntegerSyntax(t *testing.T) {
	t.Parallel()

	t.Run("leading zero rejected on Signal UnmarshalText", func(t *testing.T) {
		t.Parallel()

		var sig system.Signal

		err := sig.UnmarshalText([]byte("015"))

		assert.Error(t, err)
		assert.Equal(t, `invalid signal "015"`, err.Error())
		assert.Equal(t, "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("leading zero rejected on Signal CLI", func(t *testing.T) {
		t.Parallel()

		app := conga.New[sigFlagCLI]().Args([]string{"--signal=015"})

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid signal "015" for flag --signal`, err.Error())
		assert.Equal(t, "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("leading zero rejected on RegisterSignal CLI", func(t *testing.T) {
		t.Parallel()

		app := conga.New[sysTestCLI]().
			Args([]string{"-s", "015"}).
			Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

		err := app.Run()

		assert.Error(t, err)
		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid signal "015" for flag --sig`, err.Error())
		assert.Equal(t, "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("hex accepted on Signal UnmarshalText", func(t *testing.T) {
		t.Parallel()

		var sig system.Signal

		err := sig.UnmarshalText([]byte("0x9"))

		assert.NoError(t, err)
		assert.Equal(t, "0x9", sig.String())
		assert.Equal(t, syscall.Signal(9), sig.Signal())
	})

	t.Run("hex accepted on Signal CLI", func(t *testing.T) {
		t.Parallel()

		sigCLI := new(sigFlagCLI)
		app := conga.New(sigCLI).Args([]string{"--signal=0x9"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, system.Signal("0x9"), sigCLI.Signal.Get())
		assert.Equal(t, syscall.Signal(9), sigCLI.Signal.Get().Signal())
	})

	t.Run("hex accepted on RegisterSignal CLI", func(t *testing.T) {
		t.Parallel()

		regCLI := new(sysTestCLI)
		app := conga.New(regCLI).
			Args([]string{"-s", "0x9"}).
			Use(system.RegisterSignal, system.RegisterUser, system.RegisterGroup)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, syscall.Signal(9), regCLI.Sig.Get())
	})

	t.Run("zero negative and out of range numbers fail with range note", func(t *testing.T) {
		t.Parallel()

		wantNote := fmt.Sprintf("must be between 1 and %d", signals.Max())

		for _, input := range []string{"0", "-9", "65", "99", "1000", "0x41"} {
			var sig system.Signal

			err := sig.UnmarshalText([]byte(input))

			assert.Error(t, err)
			assert.Equal(t, `invalid signal "`+input+`"`, err.Error())
			assert.Equal(t, wantNote, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
		}
	})

	t.Run("unknown name keeps unknown or invalid signal", func(t *testing.T) {
		t.Parallel()

		var sig system.Signal

		err := sig.UnmarshalText([]byte("SIGFOO"))

		assert.Error(t, err)
		assert.Equal(t, `unknown or invalid signal "SIGFOO"`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
	})

	t.Run("bare minus sign is not treated as numeric", func(t *testing.T) {
		t.Parallel()

		var sig system.Signal

		err := sig.UnmarshalText([]byte("-"))

		assert.Error(t, err)
		assert.Equal(t, `unknown or invalid signal "-"`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NoErrorCause(t, err)
	})

	t.Run("in range numbers bind", func(t *testing.T) {
		t.Parallel()

		for _, input := range []string{"1", "15", "0xf"} {
			var sig system.Signal

			err := sig.UnmarshalText([]byte(input))

			assert.NoError(t, err)
			assert.Equal(t, system.Signal(input), sig)
		}

		if runtime.GOOS == "linux" {
			var sig system.Signal

			err := sig.UnmarshalText([]byte("64"))

			assert.NoError(t, err)
			assert.Equal(t, system.Signal("64"), sig)
			assert.Equal(t, syscall.Signal(64), sig.Signal())
		}
	})

	t.Run("out of range numbers convert to zero signal", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, syscall.Signal(0), system.Signal("99").Signal())
		assert.Equal(t, syscall.Signal(0), system.Signal("0").Signal())
	})
}
