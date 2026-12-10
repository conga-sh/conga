package conga_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
)

type noopRunner struct{}

func (*noopRunner) Run(_ context.Context, _ *conga.Session) error { return nil }

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	assert.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))

	return cfgPath
}

// assertUsageError fails the test unless err carries a *conga.UsageError, and
// returns it.
func assertUsageError(t *testing.T, err error) *conga.UsageError {
	t.Helper()

	assert.Error(t, err)

	usage, ok := errors.AsType[*conga.UsageError](err)
	assert.True(t, ok, "expected a *conga.UsageError, got %T: %v", err, err)

	return usage
}

// assertNotUsageError fails the test unless err is non-nil and carries no
// *conga.UsageError.
func assertNotUsageError(t *testing.T, err error) {
	t.Helper()

	assert.Error(t, err)

	_, ok := errors.AsType[*conga.UsageError](err)
	assert.False(t, ok, "expected no *conga.UsageError, got %T: %v", err, err)
}

type XorDefaultCLI struct {
	noopRunner

	Graceful  conga.OptionalFlag[bool] `default:"true"   name:"graceful"  xor:"drain-mode"`
	Immediate conga.OptionalFlag[bool] `name:"immediate" xor:"drain-mode"`
}

type FullServerCLI struct {
	noopRunner

	Port     conga.OptionalFlag[int]           `config:"server.port" default:"8080"           env:"CONGA_TEST_PORT" name:"port" short:"p"`
	Timeout  conga.OptionalFlag[time.Duration] `default:"30s"        name:"timeout"`
	Verbose  conga.OptionalFlag[bool]          `name:"verbose"       short:"v"`
	Format   conga.OptionalFlag[string]        `default:"json"       enum:"json,yaml,table"   name:"format"`
	TCP      conga.OptionalFlag[bool]          `name:"tcp"           xor:"transport"`
	UDP      conga.OptionalFlag[bool]          `name:"udp"           xor:"transport"`
	User     conga.OptionalFlag[string]        `and:"auth"           name:"user"`
	Password conga.OptionalFlag[string]        `and:"auth"           env:"CONGA_TEST_RT_PASS" name:"pass"`
	Tags     conga.OptionalFlag[[]string]      `name:"tag"           short:"t"`
	Required conga.RequiredFlag[string]        `name:"api-key"`
	Source   conga.RequiredArg[string]         `name:"<source>"`
	Outputs  conga.OptionalArg[string]         `name:"[output]"`
}

type CustomPort int

func (p *CustomPort) UnmarshalText(text []byte) error {
	value, err := strconv.Atoi(string(text))
	if err != nil {
		return fmt.Errorf("invalid port %q: %w", text, err)
	}

	if value < 1 || value > 65535 {
		return fmt.Errorf("port %d out of range [1..65535]", value)
	}

	*p = CustomPort(value)

	return nil
}

type CustomUsername string

func (u *CustomUsername) UnmarshalText(text []byte) error {
	rawString := string(text)
	if len(rawString) < 3 || len(rawString) > 16 {
		return fmt.Errorf("username %q length must be between 3 and 16", rawString)
	}

	if strings.Contains(rawString, " ") {
		return fmt.Errorf("username %q cannot contain spaces", rawString)
	}

	*u = CustomUsername(rawString)

	return nil
}

type SelfValidatingScore int

func (s SelfValidatingScore) Validate(_ context.Context) error {
	if s < 0 || s > 100 {
		return fmt.Errorf("score %d must be between 0 and 100", s)
	}

	return nil
}

type SelfValidatingSlug string

func (s SelfValidatingSlug) Validate(_ context.Context) error {
	slug := string(s)
	if strings.ToLower(slug) != slug {
		return fmt.Errorf("slug %q must be all lowercase", slug)
	}

	return nil
}

type AliasInt = int
type AliasString = string

type CustomTypesCLI struct {
	Port     conga.OptionalFlag[CustomPort]
	User     conga.OptionalFlag[CustomUsername]
	Score    conga.OptionalFlag[SelfValidatingScore]
	Slug     conga.OptionalFlag[SelfValidatingSlug]
	AliasNum conga.OptionalFlag[AliasInt]    `range:"1..100"`
	AliasStr conga.OptionalFlag[AliasString] `len:"3..10"`
	Negative conga.OptionalFlag[AliasInt]    `name:"neg-alias" range:"-50..-1"`
}

func (c *CustomTypesCLI) Run(_ context.Context, _ *conga.Session) error { return nil }
