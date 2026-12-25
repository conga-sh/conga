package network

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/style"
	"github.com/conga-sh/conga/predict"
)

var (
	//go:embed testdata/fixtures/hosts
	fixtureHosts []byte

	//go:embed testdata/fixtures/known_hosts_entries
	fixtureKnownHostsEntries []byte

	//go:embed testdata/fixtures/ssh_config_comments
	fixtureSSHConfigComments []byte
)

func TestParseHostsReader(t *testing.T) {
	t.Parallel()

	items := parseHostsReader(bytes.NewReader(fixtureHosts))

	byValue := map[string][]string{}
	for _, item := range items {
		byValue[item.Value] = append(byValue[item.Value], item.Description)
	}

	assertx.Len(t, items, 10)
	assert.Equal(t, map[string][]string{
		"localhost":             {"127.0.0.1", "::1"},
		"localhost.localdomain": {"127.0.0.1"},
		"ip6-localhost":         {"::1"},
		"ip6-loopback":          {"::1"},
		"devbox.local":          {"192.168.1.100"},
		"devbox":                {"192.168.1.100"},
		"db-master.prod":        {"10.0.0.50"},
		"db-replica.prod":       {"10.0.0.51"},
		"db-slave":              {"10.0.0.51"},
	}, byValue)

	assert.Equal(t, "hosts", items[0].Tag)
	assert.Equal(t, "blue", items[0].Style)
}

func TestParseSSHConfigReader(t *testing.T) {
	t.Parallel()

	items := parseSSHConfigReader(bytes.NewReader(fixtureSSHConfigComments))

	wantHost := func(name string) predict.Item {
		return predict.Item{
			Value:       name,
			Display:     name,
			Description: "SSH config host",
			Style:       style.Default,
			Tag:         "hosts",
		}
	}

	assert.Equal(t, []predict.Item{
		wantHost("web-1"),
		wantHost("api-1"),
		wantHost("api-2"),
		wantHost("db-1"),
		wantHost("web#1"),
		wantHost("solo"),
	}, items)
}

func TestParseSSHKnownHostsReader_EdgeEntries(t *testing.T) {
	t.Parallel()

	items := parseSSHKnownHostsReader(bytes.NewReader(fixtureKnownHostsEntries))

	wantHost := func(name string) predict.Item {
		return predict.Item{
			Value:       name,
			Display:     name,
			Description: "SSH known host",
			Style:       style.Default,
			Tag:         "hosts",
		}
	}

	assert.Equal(t, []predict.Item{
		wantHost("ca.example.com"),
		wantHost("::1"),
	}, items)
}

func TestScanHostsFile(t *testing.T) {
	t.Parallel()

	t.Run("reads hosts fixture items", func(t *testing.T) {
		t.Parallel()

		hostsPath := filepath.Join(t.TempDir(), "hosts")
		assert.NoError(t, os.WriteFile(hostsPath, fixtureHosts, 0o600))

		items := scanHostsFile(hostsPath)

		wantItem := func(host, ip string) predict.Item {
			return predict.Item{
				Value:       host,
				Display:     host,
				Description: ip,
				Style:       style.Blue,
				Tag:         "hosts",
			}
		}

		assert.Equal(t, []predict.Item{
			wantItem("localhost", "127.0.0.1"),
			wantItem("localhost.localdomain", "127.0.0.1"),
			wantItem("localhost", "::1"),
			wantItem("ip6-localhost", "::1"),
			wantItem("ip6-loopback", "::1"),
			wantItem("devbox.local", "192.168.1.100"),
			wantItem("devbox", "192.168.1.100"),
			wantItem("db-master.prod", "10.0.0.50"),
			wantItem("db-replica.prod", "10.0.0.51"),
			wantItem("db-slave", "10.0.0.51"),
		}, items)
	})

	t.Run("missing path returns no items", func(t *testing.T) {
		t.Parallel()

		items := scanHostsFile(filepath.Join(t.TempDir(), "missing"))

		assert.Zero(t, items)
	})
}

func TestHostsFilePath(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("Windows hosts path uses SystemRoot")
	}

	assert.Equal(t, "/etc/hosts", hostsFilePath(predict.Context{}))
}
