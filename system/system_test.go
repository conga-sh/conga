package system_test

import (
	"context"
	"encoding"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
	"github.com/conga-sh/conga/system"
)

func TestEnvVars_FallsBackToProcessEnvironment(t *testing.T) {
	t.Parallel()

	result := system.EnvVars().Invoke(predict.Context{})

	assert.SliceContains(t, itemValues(result.Items), "PATH")
}

func TestEnvVars_WindowsDriveEntrySkipped(t *testing.T) {
	t.Parallel()

	result := system.EnvVars().Invoke(predict.Context{
		Env: map[string]string{
			"=C:":      `C:\dir`,
			"CONGA_OK": "yes",
		},
	})

	assert.Equal(t, []predict.Item{
		{
			Value:       "CONGA_OK",
			Display:     "CONGA_OK",
			Description: "yes",
			Style:       "yellow",
			Tag:         "environment variables",
		},
	}, result.Items)
}

func TestEnvVars_ContextEnv(t *testing.T) {
	t.Parallel()

	result := system.EnvVars().Invoke(predict.Context{
		Env: map[string]string{
			"CONGA_TEST_ENV":  "production",
			"CONGA_TEST_PORT": "8080",
		},
	})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "CONGA_TEST_ENV")
	assert.SliceContains(t, values, "CONGA_TEST_PORT")

	for _, item := range result.Items {
		switch item.Value {
		case "CONGA_TEST_ENV":
			assert.Equal(t, "production", item.Description)
			assert.Equal(t, "environment variables", item.Tag)
			assert.Equal(t, "yellow", item.Style)
		case "CONGA_TEST_PORT":
			assert.Equal(t, "8080", item.Description)
		}
	}
}

func TestEnvVars_DollarPrefix(t *testing.T) {
	t.Parallel()

	result := system.EnvVars().Invoke(predict.Context{
		ToComplete: "$CONGA_",
		Env: map[string]string{
			"CONGA_MODE": "testing",
		},
	})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "$CONGA_MODE")
	assert.NotSliceContains(t, values, "CONGA_MODE")
}

func TestEnvVars_TruncateDescription(t *testing.T) {
	t.Parallel()

	result := system.EnvVars().Invoke(predict.Context{
		Env: map[string]string{
			"CONGA_LONG": strings.Repeat("A", 100),
		},
	})

	assert.SliceContains(t, itemValues(result.Items), "CONGA_LONG", "env var candidate must be present")

	for _, item := range result.Items {
		if item.Value == "CONGA_LONG" {
			assert.HasSuffix(t, item.Description, "...")
			assertx.Len(t, item.Description, 40)
		}
	}
}

func TestEnvVars_MultiByteUTF8Truncation(t *testing.T) {
	t.Parallel()

	result := system.EnvVars().Invoke(predict.Context{
		Env: map[string]string{
			"CONGA_UTF8": strings.Repeat("a", 36) + "€€€€€",
		},
	})

	assert.SliceContains(t, itemValues(result.Items), "CONGA_UTF8", "env var candidate must be present")

	for _, item := range result.Items {
		if item.Value == "CONGA_UTF8" {
			assertx.ValidUTF8(t, item.Description, "description must be valid UTF-8 and not split multi-byte runes")
			assert.Equal(t, strings.Repeat("a", 36)+"€...", item.Description)
		}
	}
}

func TestEnvVars_FortyRuneValueIsWhole(t *testing.T) {
	t.Parallel()

	value := strings.Repeat("€", 40)

	result := system.EnvVars().Invoke(predict.Context{
		Env: map[string]string{
			"CONGA_FORTY": value,
		},
	})

	assert.Equal(t, []predict.Item{
		{
			Value:       "CONGA_FORTY",
			Display:     "CONGA_FORTY",
			Description: value,
			Style:       "yellow",
			Tag:         "environment variables",
		},
	}, result.Items)
}

func TestEnvVars_EmptyValueIsOffered(t *testing.T) {
	t.Parallel()

	result := system.EnvVars().Invoke(predict.Context{
		Env: map[string]string{
			"CONGA_EMPTY": "",
		},
	})

	assert.Equal(t, []predict.Item{
		{
			Value:       "CONGA_EMPTY",
			Display:     "CONGA_EMPTY",
			Description: "",
			Style:       "yellow",
			Tag:         "environment variables",
		},
	}, result.Items)
}

func TestUsers_Execution(t *testing.T) {
	t.Parallel()

	result := system.Users().Invoke(predict.Context{})

	assert.NotZero(t, result.Items, "expected at least one user candidate")

	for _, item := range result.Items {
		assert.Equal(t, "users", item.Tag)
		assert.Equal(t, "blue", item.Style)
		assert.NotZero(t, item.Value)
	}
}

func TestGroups_Execution(t *testing.T) {
	t.Parallel()

	result := system.Groups().Invoke(predict.Context{})

	assert.NotZero(t, result.Items, "expected at least one group candidate")

	for _, item := range result.Items {
		assert.Equal(t, "user groups", item.Tag)
		assert.Equal(t, "cyan", item.Style)
		assert.NotZero(t, item.Value)
	}
}

func TestSignals_FullAndShortNames(t *testing.T) {
	t.Parallel()

	result := system.Signals().Invoke(predict.Context{})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "SIGTERM")
	assert.SliceContains(t, values, "TERM")
	assert.SliceContains(t, values, "15")
	assert.SliceContains(t, values, "SIGKILL")
	assert.SliceContains(t, values, "KILL")
	assert.SliceContains(t, values, "9")
	assert.SliceContains(t, values, "SIGINT")
	assert.SliceContains(t, values, "INT")
	assert.SliceContains(t, values, "2")
}

func TestSignals_TypedWord(t *testing.T) {
	t.Parallel()

	cases := []struct {
		toComplete string
		want       []string
	}{
		{toComplete: "SIGTE", want: []string{"SIGTERM"}},
		{toComplete: "sigte", want: []string{"SIGTERM"}},
		{toComplete: "TER", want: []string{"TERM"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.toComplete, func(t *testing.T) {
			t.Parallel()

			result := system.Signals().Invoke(predict.Context{ToComplete: testCase.toComplete})

			assert.Equal(t, testCase.want, itemValues(result.Items))
		})
	}
}

func TestSignals_SeverityStyles(t *testing.T) {
	t.Parallel()

	result := system.Signals().Invoke(predict.Context{})

	for _, item := range result.Items {
		assert.Equal(t, "signals", item.Tag)

		switch item.Value {
		case "SIGKILL", "KILL", "9", "SIGQUIT", "SIGABRT", "SIGSEGV":
			assert.Equal(t, "red", item.Style)
		case "SIGTERM", "TERM", "15", "SIGINT", "INT", "2", "SIGHUP":
			assert.Equal(t, "yellow", item.Style)
		case "SIGSTOP", "STOP", "SIGTSTP":
			assert.Equal(t, "magenta", item.Style)
		case "SIGCONT", "CONT":
			assert.Equal(t, "green", item.Style)
		case "SIGUSR1", "USR1", "SIGUSR2", "USR2":
			assert.Equal(t, "blue", item.Style)
		}
	}
}

func TestProcessNames_Scanning(t *testing.T) {
	t.Parallel()

	result := system.ProcessNames().Invoke(predict.Context{})

	assert.NotZero(t, result.Items, "expected active processes to be returned")

	for _, item := range result.Items {
		assert.Equal(t, "processes", item.Tag)
		assert.Equal(t, "green", item.Style)
		assert.NotZero(t, item.Value)
		assert.Contains(t, item.Description, "instance")
	}
}

func TestProcessIDs_Scanning(t *testing.T) {
	t.Parallel()

	result := system.ProcessIDs().Invoke(predict.Context{})

	assert.NotZero(t, result.Items, "expected active process IDs to be returned")

	currentPid := strconv.Itoa(os.Getpid())

	assert.SliceContains(t, itemValues(result.Items), currentPid, "expected current process PID")

	for _, item := range result.Items {
		assert.Equal(t, "pids", item.Tag)
		assert.Equal(t, "magenta", item.Style)
		assert.NotZero(t, item.Value)
	}
}

func TestPIDs_Execution(t *testing.T) {
	t.Parallel()

	result := system.PIDs().Invoke(predict.Context{})

	assert.NotZero(t, result.Items, "expected active process IDs to be returned")

	for _, item := range result.Items {
		assert.Equal(t, "pids", item.Tag)
		assert.Equal(t, "magenta", item.Style)
		assert.NotZero(t, item.Value)
	}
}

func TestProcesses_Execution(t *testing.T) {
	t.Parallel()

	result := system.Processes().Invoke(predict.Context{})

	assert.NotZero(t, result.Items, "expected active processes to be returned")

	for _, item := range result.Items {
		assert.Equal(t, "processes", item.Tag)
		assert.Equal(t, "green", item.Style)
		assert.NotZero(t, item.Value)
	}
}

func TestLocales_Fallback(t *testing.T) {
	t.Parallel()

	result := system.Locales().Invoke(predict.Context{})

	values := itemValues(result.Items)

	assert.True(t, slices.Contains(values, "C") || slices.Contains(values, "en_US.UTF-8"))

	for _, item := range result.Items {
		assert.Equal(t, "locales", item.Tag)
		assert.Equal(t, "cyan", item.Style)
	}
}

func TestLocale_POSIXSyntax(t *testing.T) {
	t.Parallel()

	valid := []string{
		"C", "POSIX", "C.UTF-8", "POSIX.UTF-8", "POSIX@latin", "C@mod",
		"en", "fil", "en_US", "az_AZ", "es_419", "de_DE.UTF-8", "en_US.ISO-8859-1",
		"en_US.ISO-8859-10", "sr_RS@latin", "ca_ES.UTF-8@valencia",
	}

	for _, value := range valid {
		var locale system.Locale

		err := locale.UnmarshalText([]byte(value))

		assert.NoError(t, err, "value %q", value)
		assert.Equal(t, system.Locale(value), locale)
	}

	invalidValues := []string{
		"5", "true", "e", "english", "en-US", "c", "posix", "C_US", "C.", "POSIX.",
		"en_USA", "en_U1", "en_1A3", "es_41", "es_4190", "en_US.", "en_US@", "en US",
		"en_US.UTF 8",
	}

	for _, value := range invalidValues {
		var locale system.Locale

		err := locale.UnmarshalText([]byte(value))

		assert.Error(t, err, "value %q", value)
		assert.Equal(t, `invalid locale "`+value+`"`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	}
}

func TestDomainTypes(t *testing.T) {
	t.Parallel()

	t.Run("EnvVar domain type", func(t *testing.T) {
		t.Parallel()

		var envVar system.EnvVar

		err := envVar.UnmarshalText([]byte("PATH"))

		assert.NoError(t, err)
		assert.Equal(t, "PATH", envVar.String())
		assert.NotZero(t, envVar.Value())

		value, ok := envVar.Lookup()

		assert.True(t, ok)
		assert.NotZero(t, value)
		assert.NotZero(t, envVar.Predict())
	})

	t.Run("User domain type", func(t *testing.T) {
		t.Parallel()

		var testUser system.User

		err := testUser.UnmarshalText([]byte("root"))

		assert.NoError(t, err)
		assert.Equal(t, "root", testUser.String())
		assert.NotZero(t, testUser.Predict())
	})

	t.Run("Group domain type", func(t *testing.T) {
		t.Parallel()

		var testGroup system.Group

		err := testGroup.UnmarshalText([]byte("root"))

		assert.NoError(t, err)
		assert.Equal(t, "root", testGroup.String())
		assert.NotZero(t, testGroup.Predict())
	})

	t.Run("Process domain type", func(t *testing.T) {
		t.Parallel()

		var testProcess system.Process

		err := testProcess.UnmarshalText([]byte("nginx"))

		assert.NoError(t, err)
		assert.Equal(t, "nginx", testProcess.String())
		assert.NotZero(t, testProcess.Predict())
	})

	t.Run("PID domain type", func(t *testing.T) {
		t.Parallel()

		var testPID system.PID

		err := testPID.UnmarshalText([]byte("1234"))

		assert.NoError(t, err)
		assert.Equal(t, 1234, testPID.Int())
		assert.Equal(t, "1234", testPID.String())
		assert.NotZero(t, testPID.Predict())
	})

	t.Run("Signal domain type", func(t *testing.T) {
		t.Parallel()

		var testSignal system.Signal

		err := testSignal.UnmarshalText([]byte("SIGTERM"))

		assert.NoError(t, err)
		assert.Equal(t, "SIGTERM", testSignal.String())
		assert.Equal(t, syscall.SIGTERM, testSignal.Signal())
		assert.NotZero(t, testSignal.Predict())

		var killSig system.Signal = "9"
		assert.Equal(t, syscall.SIGKILL, killSig.Signal())

		var emptySig system.Signal
		assert.Equal(t, syscall.Signal(0), emptySig.Signal())

		var unknownSig system.Signal = "BOGUS"
		assert.Equal(t, syscall.Signal(0), unknownSig.Signal())
	})

	t.Run("Locale domain type", func(t *testing.T) {
		t.Parallel()

		var testLocale system.Locale

		err := testLocale.UnmarshalText([]byte("en_US.UTF-8"))

		assert.NoError(t, err)
		assert.Equal(t, "en_US.UTF-8", testLocale.String())
		assert.NotZero(t, testLocale.Predict())
	})
}

func TestDomainTypes_MarshalText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    any
		expected string
	}{
		{"EnvVar", system.EnvVar("PATH"), "PATH"},
		{"Group", system.Group("wheel"), "wheel"},
		{"Locale", system.Locale("en_US.UTF-8"), "en_US.UTF-8"},
		{"PID", system.PID(1234), "1234"},
		{"Process", system.Process("nginx"), "nginx"},
		{"Signal", system.Signal("SIGTERM"), "SIGTERM"},
		{"User", system.User("root"), "root"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			marshaler := assertx.TypeAs[interface{ MarshalText() ([]byte, error) }](t, testCase.input)

			encoded, err := marshaler.MarshalText()
			assert.NoError(t, err)
			assert.Equal(t, testCase.expected, string(encoded))
		})
	}
}

type systemChainingCLI struct {
	PID     conga.OptionalFlag[system.PID]     `short:"p"`
	Env     conga.OptionalFlag[system.EnvVar]  `short:"e"`
	Signal  conga.OptionalFlag[system.Signal]  `short:"s"`
	User    conga.OptionalFlag[system.User]    `short:"u"`
	Group   conga.OptionalFlag[system.Group]   `short:"g"`
	Locale  conga.OptionalFlag[system.Locale]  `short:"l"`
	Process conga.OptionalFlag[system.Process] `short:"r"`
}

func (c *systemChainingCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

func TestDomainTypes_ValueReceiverChaining(t *testing.T) {
	t.Parallel()

	cli := &systemChainingCLI{}
	app := conga.New(cli).Args([]string{
		"-p", "1234",
		"-e", "PATH",
		"-s", "SIGTERM",
		"-u", "root",
		"-g", "wheel",
		"-l", "en_US.UTF-8",
		"-r", "nginx",
	})

	err := app.Run()

	assert.NoError(t, err)

	assert.Equal(t, 1234, cli.PID.Get().Int())
	assert.Equal(t, "1234", cli.PID.Get().String())
	assert.Equal(t, "PATH", cli.Env.Get().String())
	assert.NotZero(t, cli.Env.Get().Value())
	assert.Equal(t, "SIGTERM", cli.Signal.Get().String())
	assert.Equal(t, syscall.SIGTERM, cli.Signal.Get().Signal())
	assert.Equal(t, "root", cli.User.Get().String())
	assert.Equal(t, "wheel", cli.Group.Get().String())
	assert.Equal(t, "en_US.UTF-8", cli.Locale.Get().String())
	assert.Equal(t, "nginx", cli.Process.Get().String())
}

func itemValues(items []predict.Item) []string {
	return slicex.Map(items, func(item predict.Item) string { return item.Value })
}

func TestDomainTypes_EmptyAndWhitespace(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		target   encoding.TextUnmarshaler
		valid    string
		emptyMsg string
		zeroText string
		zeroMsg  string
		zeroNote string
	}{
		{
			name:     "EnvVar",
			target:   new(system.EnvVar),
			valid:    "PATH",
			emptyMsg: `invalid environment variable name ""`,
		},
		{
			name:     "Group",
			target:   new(system.Group),
			valid:    "wheel",
			emptyMsg: `invalid group ""`,
		},
		{
			name:     "Locale",
			target:   new(system.Locale),
			valid:    "en_US.UTF-8",
			emptyMsg: `invalid locale ""`,
		},
		{
			name:     "PID",
			target:   new(system.PID),
			valid:    "123",
			emptyMsg: `invalid PID ""`,
			zeroText: "0",
			zeroMsg:  `invalid PID "0"`,
			zeroNote: "must be a positive integer",
		},
		{
			name:     "Process",
			target:   new(system.Process),
			valid:    "nginx",
			emptyMsg: `invalid process ""`,
		},
		{
			name:     "Signal",
			target:   new(system.Signal),
			valid:    "SIGTERM",
			emptyMsg: `invalid signal ""`,
		},
		{
			name:     "User",
			target:   new(system.User),
			valid:    "root",
			emptyMsg: `invalid user ""`,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.NoError(t, testCase.target.UnmarshalText([]byte(testCase.valid)))

			for _, blank := range []string{"", "   ", "\t\n"} {
				err := testCase.target.UnmarshalText([]byte(blank))

				assert.Error(t, err)
				assert.Equal(t, testCase.emptyMsg, err.Error())
				assert.Equal(t, "", errlines.Note(err))
				assert.Equal(t, "", errlines.Hint(err))
				assertx.NoErrorCause(t, err)
			}

			if testCase.zeroText != "" {
				err := testCase.target.UnmarshalText([]byte(testCase.zeroText))

				assert.Error(t, err)
				assert.Equal(t, testCase.zeroMsg, err.Error())
				assert.Equal(t, testCase.zeroNote, errlines.Note(err))
				assertx.NoErrorCause(t, err)
			}
		})
	}
}

func TestDomainTypes_TrimInput(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		target encoding.TextUnmarshaler
		text   string
		want   any
	}{
		{name: "EnvVar", target: new(system.EnvVar), text: " PATH ", want: system.EnvVar("PATH")},
		{name: "Group", target: new(system.Group), text: " wheel ", want: system.Group("wheel")},
		{name: "Locale", target: new(system.Locale), text: " en_US.UTF-8 ", want: system.Locale("en_US.UTF-8")},
		{name: "PID", target: new(system.PID), text: " 1 ", want: system.PID(1)},
		{name: "Process", target: new(system.Process), text: " nginx ", want: system.Process("nginx")},
		{name: "Signal", target: new(system.Signal), text: " SIGTERM ", want: system.Signal("SIGTERM")},
		{name: "User", target: new(system.User), text: " root ", want: system.User("root")},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := testCase.target.UnmarshalText([]byte(testCase.text))

			assert.NoError(t, err)
			assert.Equal(t, testCase.want, reflect.ValueOf(testCase.target).Elem().Interface())
		})
	}
}
