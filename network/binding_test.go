package network_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"net"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/network"
)

func TestInterface(t *testing.T) {
	t.Parallel()

	ifaces, err := net.Interfaces()
	assert.NoError(t, err)

	if len(ifaces) == 0 {
		t.Skip("no network interfaces available")
	}

	targetName := ifaces[0].Name

	cli := new(netTestCLI)
	app := conga.New(cli).
		Args([]string{"-i", targetName}).
		Use(network.RegisterInterface)

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, targetName, cli.Iface.Get().Name)
}

func TestInterface_UnknownName(t *testing.T) {
	t.Parallel()

	app := conga.New[netTestCLI]().
		Args([]string{"-i", "no-such-interface-conga-test"}).
		Use(network.RegisterInterface)

	err := app.Run()

	assert.Error(t, err)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Equal(t, `unknown network interface "no-such-interface-conga-test" for flag --iface`, err.Error())
	assertx.ErrorAs[*net.OpError](t, err)
}

func TestInterface_TrimmingAndEmptyInput(t *testing.T) {
	t.Parallel()

	ifaces, err := net.Interfaces()
	assert.NoError(t, err)

	if len(ifaces) == 0 {
		t.Skip("no network interfaces available")
	}

	targetName := ifaces[0].Name

	for _, reg := range []struct {
		name string
		use  func(*conga.App[netTestCLI])
	}{
		{name: "RegisterInterface", use: network.RegisterInterface[netTestCLI]},
		{name: "RegisterNetInterface", use: network.RegisterNetInterface[netTestCLI]},
	} {
		t.Run(reg.name, func(t *testing.T) {
			t.Parallel()

			t.Run("trimmed valid name", func(t *testing.T) {
				t.Parallel()

				cli := new(netTestCLI)
				app := conga.New(cli).
					Args([]string{"-i", "  " + targetName + "  "}).
					Use(reg.use)

				err := app.Run()

				assert.NoError(t, err)
				assert.Equal(t, targetName, cli.Iface.Get().Name)
			})

			t.Run("padded unknown name quotes trimmed", func(t *testing.T) {
				t.Parallel()

				app := conga.New[netTestCLI]().
					Args([]string{"-i", " no-such-interface-conga-test "}).
					Use(reg.use)

				err := app.Run()

				assert.Error(t, err)
				assertx.ErrorAs[*conga.UsageError](t, err)
				assert.Equal(t, 2, app.ExitCode(err))
				assert.Equal(t, `unknown network interface "no-such-interface-conga-test" for flag --iface`, err.Error())
				assertx.ErrorAs[*net.OpError](t, err)
			})

			for _, blank := range []string{"", "   "} {
				t.Run("blank "+blank, func(t *testing.T) {
					t.Parallel()

					app := conga.New[netTestCLI]().
						Args([]string{"-i", blank}).
						Use(reg.use)

					err := app.Run()

					assert.Error(t, err)
					assertx.ErrorAs[*conga.UsageError](t, err)
					assert.Equal(t, 2, app.ExitCode(err))
					assert.Equal(t, `invalid network interface "" for flag --iface`, err.Error())
				})
			}
		})
	}
}

func TestInterface_Completion(t *testing.T) {
	t.Parallel()

	ifaces, err := net.Interfaces()
	assert.NoError(t, err)

	if len(ifaces) == 0 {
		t.Skip("no network interfaces available")
	}

	var buffer bytes.Buffer

	app := conga.New[netTestCLI]().
		EnableCompletion().
		Stdout(&buffer).
		Use(network.RegisterInterface).
		Args([]string{"__complete", "export", "--iface", ""})

	err = app.Run()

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

	index := slices.IndexFunc(result.Candidates, func(candidate exportCandidate) bool {
		return candidate.Value == ifaces[0].Name
	})
	assertx.GreaterOrEqual(t, index, 0)
	assert.Equal(t, expectedInterfaceCandidate(ifaces[0]), result.Candidates[index])
}

func TestDefaultTypeHelp(t *testing.T) {
	t.Parallel()

	var buffer bytes.Buffer

	app := conga.New[netHelpCLI]().
		Args([]string{"--help"}).
		Stdout(&buffer)

	err := app.Run()
	assert.NoError(t, err)

	output := buffer.String()

	for _, testCase := range []struct {
		name string
		want string
	}{
		{"Host", "Host (hostname, domain, or IP address)"},
		{"HTTPMethod", "HTTP method (GET, POST, PUT, DELETE, ...)"},
		{"HTTPStatus", "HTTP status code (100-599, e.g. 200, 404)"},
		{"MIMEType", "MIME type (e.g. application/json)"},
		{"NetInterface", "Network interface (e.g. eth0, lo)"},
		{"Port", `Port (1-65535, or a service name like "http")`},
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

func expectedInterfaceCandidate(iface net.Interface) exportCandidate {
	var flagParts []string

	itemStyle := "yellow"

	if iface.Flags&net.FlagUp != 0 {
		flagParts = append(flagParts, "up")
		itemStyle = "green"
	} else {
		flagParts = append(flagParts, "down")
	}

	if iface.Flags&net.FlagLoopback != 0 {
		flagParts = append(flagParts, "loopback")
		itemStyle = "blue"
	}

	if iface.Flags&net.FlagBroadcast != 0 {
		flagParts = append(flagParts, "broadcast")
	}

	if iface.Flags&net.FlagMulticast != 0 {
		flagParts = append(flagParts, "multicast")
	}

	description := strings.Join(flagParts, ", ")
	if len(iface.HardwareAddr) > 0 {
		description += " [" + iface.HardwareAddr.String() + "]"
	}

	return exportCandidate{
		Value:       iface.Name,
		Display:     iface.Name,
		Description: description,
		Style:       itemStyle,
		Tag:         "network interfaces",
	}
}

type netHelpCLI struct {
	Host      conga.OptionalFlag[network.Host]
	Method    conga.OptionalFlag[network.HTTPMethod]
	Status    conga.OptionalFlag[network.HTTPStatus]
	MIME      conga.OptionalFlag[network.MIMEType]
	Interface conga.OptionalFlag[network.NetInterface]
	Port      conga.OptionalFlag[network.Port]
}

func (c *netHelpCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

type netTestCLI struct {
	Iface conga.OptionalFlag[*net.Interface] `short:"i"`
}

func (c *netTestCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}
