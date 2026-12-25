package network_test

import (
	"context"
	"encoding"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/network"
	"github.com/conga-sh/conga/predict"
)

var (
	// System file payloads in the formats the network predictors parse.
	//go:embed testdata/fixtures/known_hosts
	fixtureKnownHosts []byte

	//go:embed testdata/fixtures/ssh_config
	fixtureSSHConfig []byte
)

func TestNetInterfaces_Execution(t *testing.T) {
	t.Parallel()

	interfaces, err := net.Interfaces()
	assert.NoError(t, err)

	byName := make(map[string]net.Interface, len(interfaces))
	for _, iface := range interfaces {
		byName[iface.Name] = iface
	}

	result := network.NetInterfaces().Invoke(predict.Context{})

	assert.NotZero(t, result.Items, "expected at least one network interface")

	sawHardwareAddr := false

	for _, item := range result.Items {
		assert.Equal(t, "network interfaces", item.Tag)
		assert.True(t, item.Style == "green" || item.Style == "blue" || item.Style == "yellow")
		assert.Equal(t, item.Value, item.Display)
		assert.True(
			t,
			strings.HasPrefix(item.Description, "up") || strings.HasPrefix(item.Description, "down"),
			"unexpected description %q",
			item.Description,
		)

		if iface, ok := byName[item.Value]; ok && len(iface.HardwareAddr) > 0 {
			sawHardwareAddr = true

			assert.HasSuffix(t, item.Description, " ["+iface.HardwareAddr.String()+"]")
		}
	}

	if !sawHardwareAddr {
		t.Log("no network interface with a hardware address available; hardware address suffix not exercised")
	}
}

func TestHosts_SSHConfigHostsOffered(t *testing.T) {
	t.Parallel()

	values := sshHostValues(t)

	assert.SliceContains(t, values, "bastion", "expected SSH config host bastion")
	assert.SliceContains(t, values, "prod-api", "expected SSH config host prod-api")
	assert.SliceContains(t, values, "prod-web", "expected SSH config host prod-web")
}

func TestHosts_SSHConfigPatternsExcluded(t *testing.T) {
	t.Parallel()

	values := sshHostValues(t)

	assert.NotSliceContains(t, values, "*", "wildcard Host patterns must be excluded")
	assert.NotSliceContains(t, values, "*.internal", "wildcard Host patterns must be excluded")
}

func TestHosts_KnownHostsOffered(t *testing.T) {
	t.Parallel()

	values := sshHostValues(t)

	assert.SliceContains(t, values, "github.com", "expected SSH known_host github.com")
	assert.SliceContains(t, values, "gitlab.com", "expected SSH known_host gitlab.com")
	assert.SliceContains(t, values, "ssh.dev.local", "expected unbracketed SSH host ssh.dev.local")
	assert.SliceContains(t, values, "good.example.com", "expected the plain host next to patterns")
}

func TestHosts_KnownHostsMarkersExcluded(t *testing.T) {
	t.Parallel()

	values := sshHostValues(t)

	assert.NotSliceContains(t, values, "@cert-authority", "marker token must not be emitted as host")
	assert.NotSliceContains(t, values, "@revoked", "marker token must not be emitted as host")
	assert.NotSliceContains(t, values, "revoked.example.com", "@revoked host must not be emitted")
}

func TestHosts_KnownHostsPatternsExcluded(t *testing.T) {
	t.Parallel()

	values := sshHostValues(t)

	assert.NotSliceContains(t, values, "*.example.com", "wildcard pattern from @cert-authority must be excluded")
	assert.NotSliceContains(t, values, "!bad.example.com", "negated pattern must be excluded")
	assert.NotSliceContains(t, values, "h?st", "single-character wildcard pattern must be excluded")
}

func TestHosts_HostInTwoSourcesOfferedOnce(t *testing.T) {
	t.Parallel()

	values := sshHostValues(t)

	assertx.Len(t, slices.DeleteFunc(slices.Clone(values), func(value string) bool { return value != "bastion" }), 1)
}

func TestPorts_StandardEntries(t *testing.T) {
	t.Parallel()

	result := network.Ports().Invoke(predict.Context{})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "80")
	assert.SliceContains(t, values, "443")
	assert.SliceContains(t, values, "22")
	assert.SliceContains(t, values, "5432")
	assert.SliceContains(t, values, "6379")
	assert.SliceContains(t, values, "8080")

	for _, item := range result.Items {
		assert.Equal(t, "ports", item.Tag)

		switch item.Value {
		case "80":
			assert.Equal(t, "http (Hypertext Transfer Protocol)", item.Description)
			assert.Equal(t, "blue", item.Style)
		case "443":
			assert.Equal(t, "https (HTTP over TLS/SSL)", item.Description)
			assert.Equal(t, "blue", item.Style)
		case "5432":
			assert.Equal(t, "postgresql (PostgreSQL Database)", item.Description)
			assert.Equal(t, "green", item.Style)
		}
	}
}

func TestHTTPStatusCodes_Execution(t *testing.T) {
	t.Parallel()

	result := network.HTTPStatusCodes().Invoke(predict.Context{})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "200")
	assert.SliceContains(t, values, "201")
	assert.SliceContains(t, values, "400")
	assert.SliceContains(t, values, "404")
	assert.SliceContains(t, values, "500")

	for _, item := range result.Items {
		assert.Equal(t, "http status codes", item.Tag)

		switch item.Value {
		case "200":
			assert.Equal(t, "OK", item.Description)
			assert.Equal(t, "green", item.Style)
		case "404":
			assert.Equal(t, "Not Found", item.Description)
			assert.Equal(t, "red", item.Style)
		case "500":
			assert.Equal(t, "Internal Server Error", item.Description)
			assert.Equal(t, "red", item.Style)
		}
	}
}

func TestMIMETypes_Execution(t *testing.T) {
	t.Parallel()

	result := network.MIMETypes().Invoke(predict.Context{})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "application/json")
	assert.SliceContains(t, values, "text/html")
	assert.SliceContains(t, values, "image/png")
	assert.SliceContains(t, values, "multipart/form-data")

	for _, item := range result.Items {
		assert.Equal(t, "media types", item.Tag)

		if item.Value == "application/json" {
			assert.Equal(t, "JavaScript Object Notation", item.Description)
		}
	}
}

func TestHTTPMethods_Execution(t *testing.T) {
	t.Parallel()

	result := network.HTTPMethods().Invoke(predict.Context{})

	values := itemValues(result.Items)

	assert.SliceContains(t, values, "GET")
	assert.SliceContains(t, values, "POST")
	assert.SliceContains(t, values, "PUT")
	assert.SliceContains(t, values, "PATCH")
	assert.SliceContains(t, values, "DELETE")
	assert.SliceContains(t, values, "HEAD")
	assert.SliceContains(t, values, "OPTIONS")

	for _, item := range result.Items {
		assert.Equal(t, "http methods", item.Tag)

		switch item.Value {
		case "GET":
			assert.Equal(t, "green", item.Style)
		case "POST":
			assert.Equal(t, "blue", item.Style)
		case "PUT":
			assert.Equal(t, "yellow", item.Style)
		case "PATCH":
			assert.Equal(t, "magenta", item.Style)
		case "DELETE":
			assert.Equal(t, "red", item.Style)
		}
	}
}

func TestDomainTypes(t *testing.T) {
	t.Parallel()

	t.Run("NetInterface domain type", func(t *testing.T) {
		t.Parallel()

		var netif network.NetInterface

		err := netif.UnmarshalText([]byte("lo"))

		assert.NoError(t, err)
		assert.Equal(t, "lo", netif.String())
		assert.NotZero(t, netif.Predict())

		var emptyNetif network.NetInterface

		_, err = emptyNetif.Interface()

		assert.Error(t, err)
		assert.Equal(t, "network interface: empty interface name", err.Error())

		ifaces, err := net.Interfaces()
		if err == nil && len(ifaces) > 0 {
			realNetif := network.NetInterface(ifaces[0].Name)
			realIface, err := realNetif.Interface()

			assert.NoError(t, err)
			assert.Equal(t, ifaces[0].Name, realIface.Name)

			addrs, err := realNetif.Addrs()

			assert.NoError(t, err)
			assert.NotZero(t, addrs)
		}
	})

	t.Run("Host domain type", func(t *testing.T) {
		t.Parallel()

		var host network.Host

		err := host.UnmarshalText([]byte("localhost"))

		assert.NoError(t, err)
		assert.Equal(t, "localhost", host.String())
		assert.NotZero(t, host.Predict())

		var emptyHost network.Host

		_, err = emptyHost.LookupIP(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "lookup host: empty host name", err.Error())

		var ipHost network.Host = "127.0.0.1"

		ips, err := ipHost.LookupIP(t.Context())

		assert.NoError(t, err)
		assert.NotZero(t, ips)
	})

	t.Run("Port domain type", func(t *testing.T) {
		t.Parallel()

		var port network.Port

		err := port.UnmarshalText([]byte("80"))

		assert.NoError(t, err)
		assert.Equal(t, 80, port.Int())
		assert.True(t, port.IsPrivileged())
		assert.Equal(t, "80", port.String())
		assert.NotZero(t, port.Predict())

		var httpPort network.Port

		err = httpPort.UnmarshalText([]byte("http"))

		assert.NoError(t, err)
		assert.Equal(t, 80, httpPort.Int())

		var unprivPort network.Port

		err = unprivPort.UnmarshalText([]byte("8080"))

		assert.NoError(t, err)
		assert.False(t, unprivPort.IsPrivileged())
	})

	t.Run("HTTPStatus domain type", func(t *testing.T) {
		t.Parallel()

		var status network.HTTPStatus

		err := status.UnmarshalText([]byte("200"))

		assert.NoError(t, err)
		assert.Equal(t, 200, status.Code())
		assert.Equal(t, "OK", status.Text())
		assert.True(t, status.IsSuccess())
		assert.False(t, status.IsClientError())
		assert.False(t, status.IsServerError())
		assert.Equal(t, "200", status.String())
		assert.NotZero(t, status.Predict())

		var clientStatus network.HTTPStatus

		err = clientStatus.UnmarshalText([]byte("404"))

		assert.NoError(t, err)
		assert.True(t, clientStatus.IsClientError())
		assert.Equal(t, "Not Found", clientStatus.Text())

		var serverStatus network.HTTPStatus

		err = serverStatus.UnmarshalText([]byte("500"))

		assert.NoError(t, err)
		assert.True(t, serverStatus.IsServerError())
		assert.Equal(t, "Internal Server Error", serverStatus.Text())

		var namedStatus network.HTTPStatus

		err = namedStatus.UnmarshalText([]byte("Created"))

		assert.NoError(t, err)
		assert.Equal(t, 201, namedStatus.Code())
	})

	t.Run("MIMEType domain type", func(t *testing.T) {
		t.Parallel()

		var mime network.MIMEType

		err := mime.UnmarshalText([]byte("application/json; charset=utf-8"))

		assert.NoError(t, err)
		assert.Equal(t, "application", mime.Type())
		assert.Equal(t, "json", mime.Subtype())
		assert.Equal(t, "application/json; charset=utf-8", mime.String())
		assert.NotZero(t, mime.Predict())
	})

	t.Run("HTTPMethod domain type", func(t *testing.T) {
		t.Parallel()

		var method network.HTTPMethod

		err := method.UnmarshalText([]byte("post"))

		assert.NoError(t, err)
		assert.Equal(t, "POST", method.String())
		assert.NotZero(t, method.Predict())
	})
}

func TestNetInterface_UnknownName(t *testing.T) {
	t.Parallel()

	const name = "nonexistent_iface_999"

	_, stdErr := net.InterfaceByName(name)
	assert.Error(t, stdErr)

	wantMessage := `network interface "` + name + `": ` + stdErr.Error()
	badNetif := network.NetInterface(name)

	t.Run("Interface", func(t *testing.T) {
		t.Parallel()

		_, err := badNetif.Interface()

		assert.Error(t, err)
		assert.Equal(t, wantMessage, err.Error())
		assert.Equal(t, stdErr.Error(), errors.Unwrap(err).Error())
	})

	t.Run("Addrs", func(t *testing.T) {
		t.Parallel()

		_, err := badNetif.Addrs()

		assert.Error(t, err)
		assert.Equal(t, wantMessage, err.Error())
		assert.Equal(t, stdErr.Error(), errors.Unwrap(err).Error())
	})
}

func TestPort_Boundaries(t *testing.T) {
	t.Parallel()

	accepted := []struct {
		text       string
		want       network.Port
		privileged bool
	}{
		{text: "1", want: 1, privileged: true},
		{text: "1023", want: 1023, privileged: true},
		{text: "1024", want: 1024, privileged: false},
		{text: "65535", want: 65535, privileged: false},
	}

	for _, testCase := range accepted {
		t.Run("accepts "+testCase.text, func(t *testing.T) {
			t.Parallel()

			var port network.Port

			err := port.UnmarshalText([]byte(testCase.text))

			assert.NoError(t, err)
			assert.Equal(t, testCase.want, port)
			assert.Equal(t, testCase.privileged, port.IsPrivileged())
		})
	}

	t.Run("rejects 65536", func(t *testing.T) {
		t.Parallel()

		var port network.Port

		err := port.UnmarshalText([]byte("65536"))

		assert.Error(t, err)
		assert.Equal(t, `invalid port "65536"`, err.Error())
		assert.Equal(t, "must be between 1 and 65535", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assertx.NoErrorCause(t, err)
	})
}

func TestHTTPStatus_Boundaries(t *testing.T) {
	t.Parallel()

	t.Run("accepts 100", func(t *testing.T) {
		t.Parallel()

		var status network.HTTPStatus

		err := status.UnmarshalText([]byte("100"))

		assert.NoError(t, err)
		assert.Equal(t, network.HTTPStatus(100), status)
		assert.Equal(t, "Continue", status.Text())
	})

	t.Run("accepts 599", func(t *testing.T) {
		t.Parallel()

		var status network.HTTPStatus

		err := status.UnmarshalText([]byte("599"))

		assert.NoError(t, err)
		assert.Equal(t, network.HTTPStatus(599), status)
	})

	t.Run("Text returns empty for unassigned code", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "", network.HTTPStatus(299).Text())
	})
}

func TestHTTPStatus_Classes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		code        network.HTTPStatus
		success     bool
		clientError bool
		serverError bool
	}{
		{code: 199, success: false, clientError: false, serverError: false},
		{code: 200, success: true, clientError: false, serverError: false},
		{code: 299, success: true, clientError: false, serverError: false},
		{code: 300, success: false, clientError: false, serverError: false},
		{code: 399, success: false, clientError: false, serverError: false},
		{code: 400, success: false, clientError: true, serverError: false},
		{code: 499, success: false, clientError: true, serverError: false},
		{code: 500, success: false, clientError: false, serverError: true},
		{code: 599, success: false, clientError: false, serverError: true},
		{code: 600, success: false, clientError: false, serverError: false},
	}

	for _, testCase := range cases {
		t.Run(testCase.code.String(), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.success, testCase.code.IsSuccess())
			assert.Equal(t, testCase.clientError, testCase.code.IsClientError())
			assert.Equal(t, testCase.serverError, testCase.code.IsServerError())
		})
	}
}

func TestHTTPMethod_AcceptsEveryMethod(t *testing.T) {
	t.Parallel()

	methods := []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "TRACE", "CONNECT"}

	for _, raw := range methods {
		t.Run(raw, func(t *testing.T) {
			t.Parallel()

			var method network.HTTPMethod

			err := method.UnmarshalText([]byte(raw))

			assert.NoError(t, err)
			assert.Equal(t, network.HTTPMethod(raw), method)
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
		{name: "Host", target: new(network.Host), text: " example.com ", want: network.Host("example.com")},
		{name: "HTTPMethod", target: new(network.HTTPMethod), text: " get ", want: network.HTTPMethod("GET")},
		{name: "HTTPStatus", target: new(network.HTTPStatus), text: " 200 ", want: network.HTTPStatus(200)},
		{name: "MIMEType", target: new(network.MIMEType), text: " text/plain ", want: network.MIMEType("text/plain")},
		{name: "NetInterface", target: new(network.NetInterface), text: " lo ", want: network.NetInterface("lo")},
		{name: "Port", target: new(network.Port), text: " 80 ", want: network.Port(80)},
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

func TestDomainTypes_MarshalText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    encoding.TextMarshaler
		expected string
	}{
		{"Host", network.Host("example.com"), "example.com"},
		{"HTTPMethod", network.HTTPMethod("POST"), "POST"},
		{"HTTPStatus", network.HTTPStatus(200), "200"},
		{"MIMEType", network.MIMEType("application/json"), "application/json"},
		{"NetInterface", network.NetInterface("lo"), "lo"},
		{"Port", network.Port(8080), "8080"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			encoded, err := testCase.input.MarshalText()

			assert.NoError(t, err)
			assert.Equal(t, testCase.expected, string(encoded))
		})
	}
}

type chainingCLI struct {
	Port   conga.OptionalFlag[network.Port]       `short:"p"`
	Status conga.OptionalFlag[network.HTTPStatus] `short:"s"`
	Method conga.OptionalFlag[network.HTTPMethod] `short:"m"`
}

func (c *chainingCLI) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

func TestDomainTypes_ValueReceiverChaining(t *testing.T) {
	t.Parallel()

	cli := &chainingCLI{}
	app := conga.New(cli).Args([]string{"--port", "80", "--status", "204", "--method", "get"})

	err := app.Run()

	assert.NoError(t, err)

	assert.True(t, cli.Port.Get().IsPrivileged())
	assert.Equal(t, 80, cli.Port.Get().Int())
	assert.Equal(t, "80", cli.Port.Get().String())

	assert.True(t, cli.Status.Get().IsSuccess())
	assert.False(t, cli.Status.Get().IsClientError())
	assert.False(t, cli.Status.Get().IsServerError())
	assert.Equal(t, 204, cli.Status.Get().Code())
	assert.Equal(t, "No Content", cli.Status.Get().Text())

	assert.Equal(t, "GET", cli.Method.Get().String())
}

func TestRegisterNetInterface_CoercesInterface(t *testing.T) {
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
		Use(network.RegisterNetInterface)

	err = app.Run()

	assert.NoError(t, err)

	iface := cli.Iface.Get()
	assertx.NotNil(t, iface)
	assert.Equal(t, targetName, iface.Name)
}

func itemValues(items []predict.Item) []string {
	return slicex.Map(items, func(item predict.Item) string { return item.Value })
}

// sshHostValues completes Hosts with the known_hosts and ssh_config fixtures
// installed under a temporary HOME and returns the candidate values.
func sshHostValues(t *testing.T) []string {
	t.Helper()

	tmpDir := t.TempDir()
	sshDir := filepath.Join(tmpDir, ".ssh")
	assert.NoError(t, os.MkdirAll(sshDir, 0700))
	assert.NoError(t, os.WriteFile(filepath.Join(sshDir, "known_hosts"), fixtureKnownHosts, 0600))
	assert.NoError(t, os.WriteFile(filepath.Join(sshDir, "config"), fixtureSSHConfig, 0600))

	result := network.Hosts().Invoke(predict.Context{Env: map[string]string{"HOME": tmpDir}})

	return itemValues(result.Items)
}

func TestDomainTypes_EmptyAndWhitespace(t *testing.T) {
	t.Parallel()

	typeCase := []struct {
		name     string
		target   encoding.TextUnmarshaler
		valid    string
		emptyMsg string
		zeroText string
		zeroMsg  string
		zeroNote string
	}{
		{
			name:     "Host",
			target:   new(network.Host),
			valid:    "example.com",
			emptyMsg: `invalid host ""`,
		},
		{
			name:     "HTTPMethod",
			target:   new(network.HTTPMethod),
			valid:    "get",
			emptyMsg: `invalid HTTP method ""`,
		},
		{
			name:     "HTTPStatus",
			target:   new(network.HTTPStatus),
			valid:    "200",
			emptyMsg: `invalid HTTP status ""`,
		},
		{
			name:     "MIMEType",
			target:   new(network.MIMEType),
			valid:    "text/plain",
			emptyMsg: `invalid MIME type ""`,
		},
		{
			name:     "NetInterface",
			target:   new(network.NetInterface),
			valid:    "lo",
			emptyMsg: `invalid network interface ""`,
		},
		{
			name:     "Port",
			target:   new(network.Port),
			valid:    "80",
			emptyMsg: `invalid port ""`,
			zeroText: "0",
			zeroMsg:  `invalid port "0"`,
			zeroNote: "must be between 1 and 65535",
		},
	}

	for _, testCase := range typeCase {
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
