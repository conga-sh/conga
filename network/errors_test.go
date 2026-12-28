package network_test

import (
	"encoding"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/network"
)

func TestUnmarshalText_RejectionsAreRootErrors(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		target  encoding.TextUnmarshaler
		text    string
		message string
		note    string
	}{
		{
			name:    "HTTP method",
			target:  new(network.HTTPMethod),
			text:    "FETCH",
			message: `unrecognized HTTP method "FETCH"`,
		},
		{
			name:    "HTTP method trimmed uppercase",
			target:  new(network.HTTPMethod),
			text:    " FOO ",
			message: `unrecognized HTTP method "FOO"`,
		},
		{
			name:    "HTTP method trimmed lowercase",
			target:  new(network.HTTPMethod),
			text:    " foo ",
			message: `unrecognized HTTP method "foo"`,
		},
		{
			name:    "HTTP status out of range",
			target:  new(network.HTTPStatus),
			text:    "99",
			message: `invalid HTTP status "99"`,
			note:    "must be between 100 and 599",
		},
		{
			name:    "HTTP status out of range hex",
			target:  new(network.HTTPStatus),
			text:    "0x258",
			message: `invalid HTTP status "0x258"`,
			note:    "must be between 100 and 599",
		},
		{
			name:    "HTTP status negative",
			target:  new(network.HTTPStatus),
			text:    "-1",
			message: `invalid HTTP status "-1"`,
			note:    "must be between 100 and 599",
		},
		{
			name:    "HTTP status leading zero",
			target:  new(network.HTTPStatus),
			text:    "0404",
			message: `invalid HTTP status "0404"`,
			note:    "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)",
		},
		{
			name:    "HTTP status numeric syntax",
			target:  new(network.HTTPStatus),
			text:    "80abc",
			message: `invalid HTTP status "80abc"`,
		},
		{
			name:    "HTTP status signed numeric syntax",
			target:  new(network.HTTPStatus),
			text:    "-80abc",
			message: `invalid HTTP status "-80abc"`,
		},
		{
			name:    "HTTP status plus numeric syntax",
			target:  new(network.HTTPStatus),
			text:    "+80abc",
			message: `invalid HTTP status "+80abc"`,
		},
		{
			name:    "HTTP status negative prefix syntax",
			target:  new(network.HTTPStatus),
			text:    "-0x",
			message: `invalid HTTP status "-0x"`,
		},
		{
			name:    "HTTP status numeric syntax after overflow",
			target:  new(network.HTTPStatus),
			text:    "99999999999999999999x",
			message: `invalid HTTP status "99999999999999999999x"`,
		},
		{
			name:    "HTTP status text",
			target:  new(network.HTTPStatus),
			text:    "No Such Status",
			message: `invalid HTTP status: unknown HTTP status text "No Such Status"`,
		},
		{
			name:    "MIME type",
			target:  new(network.MIMEType),
			text:    "json",
			message: `invalid MIME type "json"`,
		},
		{
			name:    "MIME type missing type",
			target:  new(network.MIMEType),
			text:    "/json",
			message: `invalid MIME type "/json"`,
		},
		{
			name:    "MIME type missing subtype",
			target:  new(network.MIMEType),
			text:    "text/",
			message: `invalid MIME type "text/"`,
		},
		{
			name:    "port out of range",
			target:  new(network.Port),
			text:    "70000",
			message: `invalid port "70000"`,
			note:    "must be between 1 and 65535",
		},
		{
			name:    "port out of range hex",
			target:  new(network.Port),
			text:    "0x10000",
			message: `invalid port "0x10000"`,
			note:    "must be between 1 and 65535",
		},
		{
			name:    "port negative",
			target:  new(network.Port),
			text:    "-1",
			message: `invalid port "-1"`,
			note:    "must be between 1 and 65535",
		},
		{
			name:    "port leading zero",
			target:  new(network.Port),
			text:    "08080",
			message: `invalid port "08080"`,
			note:    "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)",
		},
		{
			name:    "port negative leading zero",
			target:  new(network.Port),
			text:    "-080",
			message: `invalid port "-080"`,
			note:    "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)",
		},
		{
			name:    "port numeric syntax",
			target:  new(network.Port),
			text:    "80abc",
			message: `invalid port "80abc"`,
		},
		{
			name:    "port signed numeric syntax",
			target:  new(network.Port),
			text:    "-80abc",
			message: `invalid port "-80abc"`,
		},
		{
			name:    "port plus numeric syntax",
			target:  new(network.Port),
			text:    "+80abc",
			message: `invalid port "+80abc"`,
		},
		{
			name:    "port negative prefix syntax",
			target:  new(network.Port),
			text:    "-0x",
			message: `invalid port "-0x"`,
		},
		{
			name:    "port numeric syntax after overflow",
			target:  new(network.Port),
			text:    "99999999999999999999x",
			message: `invalid port "99999999999999999999x"`,
		},
		{
			name:    "port service name",
			target:  new(network.Port),
			text:    "no-such-service",
			message: `invalid port: unknown service name "no-such-service"`,
		},
		{
			name:    "port bare minus sign",
			target:  new(network.Port),
			text:    "-",
			message: `invalid port: unknown service name "-"`,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := testCase.target.UnmarshalText([]byte(testCase.text))

			assert.Error(t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assertx.NoErrorCause(t, err)
		})
	}
}

func TestIntegerLiteralHexAccepted(t *testing.T) {
	t.Parallel()

	var port network.Port
	assert.NoError(t, port.UnmarshalText([]byte("0x50")))
	assert.Equal(t, network.Port(80), port)

	var status network.HTTPStatus
	assert.NoError(t, status.UnmarshalText([]byte("0xC8")))
	assert.Equal(t, network.HTTPStatus(200), status)
}
