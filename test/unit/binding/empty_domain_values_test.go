package binding_test

import (
	"net"
	"os/user"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/network"
	"github.com/conga-sh/conga/system"
	"github.com/conga-sh/conga/timezone"
)

func TestEmptyDomainRequiredFlags(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		run  func(value string) error
		want string
	}{
		{
			name: "network.Port",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[network.Port] `name:"x"`
				}

				return conga.New[cli]().Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid port "" for flag --x`,
		},
		{
			name: "network.HTTPStatus",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[network.HTTPStatus] `name:"x"`
				}

				return conga.New[cli]().Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid HTTP status "" for flag --x`,
		},
		{
			name: "network.HTTPMethod",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[network.HTTPMethod] `name:"x"`
				}

				return conga.New[cli]().Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid HTTP method "" for flag --x`,
		},
		{
			name: "network.MIMEType",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[network.MIMEType] `name:"x"`
				}

				return conga.New[cli]().Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid MIME type "" for flag --x`,
		},
		{
			name: "network.Host",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[network.Host] `name:"x"`
				}

				return conga.New[cli]().Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid host "" for flag --x`,
		},
		{
			name: "network.NetInterface",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[network.NetInterface] `name:"x"`
				}

				return conga.New[cli]().Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid network interface "" for flag --x`,
		},
		{
			name: "*net.Interface",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[*net.Interface] `name:"x"`
				}

				return conga.New[cli]().Use(network.RegisterInterface).Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid network interface "" for flag --x`,
		},
		{
			name: "system.PID",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[system.PID] `name:"x"`
				}

				return conga.New[cli]().Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid PID "" for flag --x`,
		},
		{
			name: "system.Signal",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[system.Signal] `name:"x"`
				}

				return conga.New[cli]().Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid signal "" for flag --x`,
		},
		{
			name: "syscall.Signal",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[syscall.Signal] `name:"x"`
				}

				return conga.New[cli]().Use(system.RegisterSignal).Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid signal "" for flag --x`,
		},
		{
			name: "system.User",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[system.User] `name:"x"`
				}

				return conga.New[cli]().Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid user "" for flag --x`,
		},
		{
			name: "*user.User",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[*user.User] `name:"x"`
				}

				return conga.New[cli]().Use(system.RegisterUser).Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid user "" for flag --x`,
		},
		{
			name: "system.Group",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[system.Group] `name:"x"`
				}

				return conga.New[cli]().Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid group "" for flag --x`,
		},
		{
			name: "*user.Group",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[*user.Group] `name:"x"`
				}

				return conga.New[cli]().Use(system.RegisterGroup).Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid group "" for flag --x`,
		},
		{
			name: "system.Locale",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[system.Locale] `name:"x"`
				}

				return conga.New[cli]().Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid locale "" for flag --x`,
		},
		{
			name: "system.Process",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[system.Process] `name:"x"`
				}

				return conga.New[cli]().Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid process "" for flag --x`,
		},
		{
			name: "system.EnvVar",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[system.EnvVar] `name:"x"`
				}

				return conga.New[cli]().Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid environment variable name "" for flag --x`,
		},
		{
			name: "*time.Location",
			run: func(value string) error {
				type cli struct {
					noopRunner

					X conga.RequiredFlag[*time.Location] `name:"x"`
				}

				return conga.New[cli]().Use(timezone.RegisterLocation).Args([]string{"--x=" + value}).RunContext(t.Context())
			},
			want: `invalid time zone "" for flag --x`,
		},
	}

	appForExit := conga.New[emptyPlainStringCLI]()

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			for _, blank := range []string{"", "   "} {
				err := testCase.run(blank)

				assert.Error(t, err)
				assertx.ErrorAs[*conga.UsageError](t, err)
				assert.Equal(t, 2, appForExit.ExitCode(err))
				assert.Equal(t, testCase.want, err.Error())
			}
		})
	}

	t.Run("plain string accepts empty", func(t *testing.T) {
		t.Parallel()

		cli := new(emptyPlainStringCLI)
		app := conga.New(cli).Args([]string{"--x="})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "", cli.X.Get())
		assert.Equal(t, conga.SourceCLI, cli.X.Source())
	})
}

type emptyPlainStringCLI struct {
	noopRunner

	X conga.OptionalFlag[string] `name:"x"`
}

func TestEmptyDomainSlicesMapsAndPositionals(t *testing.T) {
	t.Parallel()

	type sliceMapCLI struct {
		noopRunner

		Ports conga.OptionalFlag[[]network.Port]          `name:"ports"`
		Hosts conga.OptionalFlag[map[string]network.Host] `name:"hosts"`
	}

	type positionalCLI struct {
		noopRunner

		Port conga.RequiredArg[network.Port] `name:"<port>"`
	}

	t.Run("CLI slice element empty", func(t *testing.T) {
		t.Parallel()

		for arg, message := range map[string]string{
			"--ports=80,,81": `empty item in "80,,81" for flag --ports`,
			"--ports=":       "empty value for flag --ports",
		} {
			app := conga.New[sliceMapCLI]().Args([]string{arg})

			result := runClassification(t, app)

			assertx.ErrorAs[*conga.UsageError](t, result.err)
			assert.Equal(t, 2, result.exitCode)
			assert.Equal(t, message, result.err.Error())
		}
	})

	t.Run("config slice trailing empty element", func(t *testing.T) {
		t.Parallel()

		app := conga.New[sliceMapCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"ports": ["80", ""]}`))).
			Args(nil)

		result := runClassification(t, app)

		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, 1, result.exitCode)
		assert.Equal(t, `invalid port "" for flag --ports`, result.err.Error())
	})

	t.Run("CLI map value empty", func(t *testing.T) {
		t.Parallel()

		app := conga.New[sliceMapCLI]().Args([]string{"--hosts", "a="})

		result := runClassification(t, app)

		assertx.ErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, 2, result.exitCode)
		assert.Equal(t, `value for key "a": invalid host "" for flag --hosts`, result.err.Error())
	})

	t.Run("config map value empty", func(t *testing.T) {
		t.Parallel()

		app := conga.New[sliceMapCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"hosts": {"a": ""}}`))).
			Args(nil)

		result := runClassification(t, app)

		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, 1, result.exitCode)
		assert.Equal(t, `value for key "a": invalid host "" for flag --hosts`, result.err.Error())
	})

	t.Run("positional RequiredArg empty", func(t *testing.T) {
		t.Parallel()

		app := conga.New[positionalCLI]().Args([]string{""})

		result := runClassification(t, app)

		assertx.ErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, 2, result.exitCode)
		assert.Equal(t, `invalid port "" for argument <port>`, result.err.Error())
	})
}

func TestEmptyDomainConfig(t *testing.T) {
	t.Parallel()

	type cfgCLI struct {
		noopRunner

		User conga.OptionalFlag[system.User]  `name:"user"`
		Port conga.OptionalFlag[network.Port] `default:"9000" name:"port"`
	}

	t.Run("interim config empty string string-kind fails", func(t *testing.T) {
		t.Parallel()

		appUser := conga.New[cfgCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"user": ""}`))).
			Args(nil)

		result := runClassification(t, appUser)

		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, 1, result.exitCode)
		assert.Equal(t, `invalid user "" for flag --user`, result.err.Error())
		assert.Equal(t, "", appUser.UsageBlock(result.err))
	})

	t.Run("interim config empty string non-string reaches the parser", func(t *testing.T) {
		t.Parallel()

		cli := new(cfgCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"port": ""}`))).
			Args(nil)

		err := app.RunContext(t.Context())

		// The empty string reaches the field's parser, which rejects it,
		// instead of skipping silently to the default.
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, `invalid port "" for flag --port`, err.Error())
		assert.Equal(t, network.Port(0), cli.Port.Get())
	})
}

func TestEmptyDomainEnvironment(t *testing.T) {
	t.Run("env slice trailing empty element", func(t *testing.T) {
		type sliceCLI struct {
			noopRunner

			Ports conga.OptionalFlag[[]network.Port] `env:"EMPTY_SLICE_PORTS" name:"ports"`
		}

		t.Setenv("EMPTY_SLICE_PORTS", "80,")

		app := conga.New[sliceCLI]().Args(nil)

		result := runClassification(t, app)

		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, 1, result.exitCode)
		assert.Equal(t, `empty item in "80," for flag --ports`, result.err.Error())
	})

	t.Run("empty env is unset for covered types", func(t *testing.T) {
		type envDefaultCLI struct {
			noopRunner

			Port   conga.OptionalFlag[network.Port]   `default:"8080"    env:"EMPTY_ENV_PORT"`
			User   conga.OptionalFlag[system.User]    `default:"root"    env:"EMPTY_ENV_USER"`
			Size   conga.OptionalFlag[conga.ByteSize] `default:"1MiB"    env:"EMPTY_ENV_SIZE"`
			Signal conga.OptionalFlag[system.Signal]  `default:"SIGTERM" env:"EMPTY_ENV_SIG"`
		}

		t.Setenv("EMPTY_ENV_PORT", "")
		t.Setenv("EMPTY_ENV_USER", "")
		t.Setenv("EMPTY_ENV_SIZE", "")
		t.Setenv("EMPTY_ENV_SIG", "")

		cli := new(envDefaultCLI)
		app := conga.New(cli).Args(nil)

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, network.Port(8080), cli.Port.Get())
		assert.Equal(t, system.User("root"), cli.User.Get())
		assert.Equal(t, int64(1024*1024), cli.Size.Get().Bytes())
		assert.Equal(t, system.Signal("SIGTERM"), cli.Signal.Get())
	})

	t.Run("empty env is unset for required flag", func(t *testing.T) {
		type envRequiredCLI struct {
			noopRunner

			Port conga.RequiredFlag[network.Port] `env:"EMPTY_REQ_PORT" name:"port"`
		}

		t.Setenv("EMPTY_REQ_PORT", "")

		app := conga.New[envRequiredCLI]().Args(nil)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "flag --port is required", err.Error())
	})

	t.Run("whitespace-only env fails with domain error", func(t *testing.T) {
		type envWhitespaceCLI struct {
			noopRunner

			Port conga.OptionalFlag[network.Port] `env:"P_PORT" name:"port"`
		}

		t.Setenv("P_PORT", "  ")

		app := conga.New[envWhitespaceCLI]().Args(nil)

		result := runClassification(t, app)

		assertx.NotErrorAs[*conga.UsageError](t, result.err)
		assert.Equal(t, 1, result.exitCode)
		assert.Equal(t, `invalid port "" for flag --port`, result.err.Error())
		assert.Equal(t, []string{"environment variable P_PORT"}, conga.DiagnosticOf(result.err).Origins())
		assert.Equal(t, "", app.UsageBlock(result.err))
	})
}

func TestPort_RangeTagIntegerSyntax(t *testing.T) {
	t.Parallel()

	t.Run("leading zero bound fails schema build with note", func(t *testing.T) {
		t.Parallel()

		type badRangeCLI struct {
			noopRunner

			Port conga.OptionalFlag[network.Port] `name:"port" range:"01024.."`
		}

		app := conga.New[badRangeCLI]().Args(nil)

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct badRangeCLI field Port: invalid value min bound "01024"`, err.Error())
		assert.Equal(t, "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", conga.DiagnosticOf(err).Note())
	})

	t.Run("hex bound and open-min bound succeed", func(t *testing.T) {
		t.Parallel()

		type goodRangeCLI struct {
			noopRunner

			MinHex conga.OptionalFlag[network.Port] `name:"min-hex" range:"0x400.."`
			MaxDec conga.OptionalFlag[network.Port] `name:"max-dec" range:"..65535"`
		}

		cli := new(goodRangeCLI)
		app := conga.New(cli).Args([]string{"--min-hex", "1024", "--max-dec", "80"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, network.Port(1024), cli.MinHex.Get())
		assert.Equal(t, network.Port(80), cli.MaxDec.Get())
	})
}

func TestByteSize_IntegerSyntaxAndBasePrefix(t *testing.T) {
	t.Parallel()

	t.Run("bare count valid and rejected forms", func(t *testing.T) {
		t.Parallel()

		type bsCLI struct {
			noopRunner

			Size   conga.OptionalFlag[conga.ByteSize] `name:"size"`
			Binary conga.OptionalFlag[conga.ByteSize] `display:"binary" name:"binary"`
		}

		cli := new(bsCLI)
		app := conga.New(cli).Args([]string{"--size", "0x400", "--binary", "0x400"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, int64(1024), cli.Size.Get().Bytes())
		assert.Equal(t, "1024B", cli.Size.Get().String())
		assert.Equal(t, "1KiB", cli.Binary.Get().String())

		for _, testCase := range []struct {
			input string
			bytes int64
		}{
			{"0o17", 15},
			{"0b11", 3},
			{"0B11", 3},
			{"0x1B", 27},
			{"0", 0},
			{"0B", 0},
			{"1024", 1024},
			{"0.5MB", 500_000},
			{"1.5MB", 1_500_000},
			{"0MB", 0},
			{"10MB", 10_000_000},
		} {
			var size conga.ByteSize

			assert.NoError(t, size.UnmarshalText([]byte(testCase.input)), "input %q", testCase.input)
			assert.Equal(t, testCase.bytes, size.Bytes(), "input %q", testCase.input)
		}

		var size conga.ByteSize
		assert.NoError(t, size.UnmarshalText([]byte("0B")))
		text, marshalErr := size.MarshalText()
		assert.NoError(t, marshalErr)
		assert.Equal(t, "0B", string(text))

		var roundTrip conga.ByteSize
		assert.NoError(t, roundTrip.UnmarshalText(text))
		assert.Equal(t, int64(0), roundTrip.Bytes())
	})

	t.Run("leading zero bare count", func(t *testing.T) {
		t.Parallel()

		var size conga.ByteSize

		err := size.UnmarshalText([]byte("0755"))
		assert.Error(t, err)
		assert.Equal(t, `invalid byte size "0755"`, err.Error())
		diag := conga.DiagnosticOf(err)
		assert.Equal(t, "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", diag.Note())
		assert.Equal(t, "", diag.Hint())
	})

	t.Run("leading zero with unit", func(t *testing.T) {
		t.Parallel()

		for _, input := range []string{"010MB", "0089MB", "010.5MB", "00MB", "010MiB"} {
			var size conga.ByteSize

			err := size.UnmarshalText([]byte(input))
			assert.Error(t, err)
			assert.Equal(t, `invalid byte size "`+input+`"`, err.Error())
			diag := conga.DiagnosticOf(err)
			assert.Equal(t, "a leading zero is not allowed", diag.Note())
			assert.Equal(t, "", diag.Hint())
		}
	})

	t.Run("base prefix with unit rejected", func(t *testing.T) {
		t.Parallel()

		for _, input := range []string{"0x10MB", "0X10MB", "0o17MB", "0b11KiB", "0x400KiB", "0x10KB"} {
			var size conga.ByteSize

			err := size.UnmarshalText([]byte(input))
			assert.Error(t, err)
			assert.Equal(t, `invalid byte size "`+input+`"`, err.Error())
			diag := conga.DiagnosticOf(err)
			assert.Equal(t, "a base prefix (0b, 0o, 0x) is only valid for a byte count without a unit", diag.Note())
			assert.Equal(t, "", diag.Hint())
		}

		for _, input := range []string{"0x", "0xZZ", "0b", "0xMB", "0oMB", "0bB", "0x10EiB", "-0x10MB", "-1"} {
			var size conga.ByteSize

			err := size.UnmarshalText([]byte(input))
			assert.Error(t, err)
			assert.Equal(t, `invalid byte size "`+input+`"`, err.Error())
			diag := conga.DiagnosticOf(err)
			assert.Equal(t, "", diag.Note())
			assert.Equal(t, "", diag.Hint())
		}
	})

	t.Run("hex bare count overflow", func(t *testing.T) {
		t.Parallel()

		type overflowCLI struct {
			noopRunner

			Plain   conga.OptionalFlag[conga.ByteSize] `name:"plain"`
			Decimal conga.OptionalFlag[conga.ByteSize] `name:"decimal" units:"decimal"`
		}

		plainApp := conga.New[overflowCLI]().Args([]string{"--plain", "0x8000000000000000"})

		err := plainApp.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `byte size "0x8000000000000000" is out of range for flag --plain`, err.Error())
		assert.Equal(t, "max 9223372036854775807B (under 8EiB)", conga.DiagnosticOf(err).Note())
		assert.IsError(t, err, strconv.ErrRange)

		decimalApp := conga.New[overflowCLI]().Args([]string{"--decimal", "0x8000000000000000"})

		err = decimalApp.RunContext(t.Context())
		assert.Error(t, err)
		assert.Equal(t, `byte size "0x8000000000000000" is out of range for flag --decimal`, err.Error())
		assert.Equal(t, "max 9223372036854775807B (~9.22EB)", conga.DiagnosticOf(err).Note())
		assert.IsError(t, err, strconv.ErrRange)
	})

	t.Run("range bound leading zero fails schema build", func(t *testing.T) {
		t.Parallel()

		type rangeCLI struct {
			noopRunner

			Size conga.OptionalFlag[conga.ByteSize] `name:"size" range:"010MB.."`
		}

		app := conga.New[rangeCLI]().Args(nil)

		err := app.RunContext(t.Context())
		assert.Error(t, err)
		assert.Equal(t, `struct rangeCLI field Size: invalid byte size min bound "010MB"`, err.Error())
		assert.Equal(t, "a leading zero is not allowed", conga.DiagnosticOf(err).Note())
	})

	t.Run("flag source leading zero with unit", func(t *testing.T) {
		t.Parallel()

		type flagCLI struct {
			noopRunner

			Size conga.OptionalFlag[conga.ByteSize] `name:"size"`
		}

		app := conga.New[flagCLI]().Args([]string{"--size", "010MB"})

		err := app.RunContext(t.Context())

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid byte size "010MB" for flag --size`, err.Error())
		assert.Equal(t, "a leading zero is not allowed", conga.DiagnosticOf(err).Note())
	})
}

func TestByteSize_FlagEnvConfigSources(t *testing.T) {
	type sourceCLI struct {
		noopRunner

		Size conga.OptionalFlag[conga.ByteSize] `env:"BS_TEST_SIZE" name:"size"`
	}

	t.Run("env source", func(t *testing.T) {
		t.Setenv("BS_TEST_SIZE", "0x10MB")

		app := conga.New[sourceCLI]().Args(nil)

		err := app.RunContext(t.Context())

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid byte size "0x10MB" for flag --size`, err.Error())
		assert.Equal(t, "a base prefix (0b, 0o, 0x) is only valid for a byte count without a unit", conga.DiagnosticOf(err).Note())
	})

	t.Run("config source", func(t *testing.T) {
		t.Setenv("BS_TEST_SIZE", "")

		app := conga.New[sourceCLI]().
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(writeConfigFile(t, `{"size": "0755"}`))).
			Args(nil)

		err := app.RunContext(t.Context())

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `invalid byte size "0755" for flag --size`, err.Error())
		assert.Equal(t, "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", conga.DiagnosticOf(err).Note())
	})
}
