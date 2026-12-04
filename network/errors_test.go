package network_test

import (
	"encoding"
	"errors"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/network"
)

// decodeInto returns a function that decodes text into target.
func decodeInto(target encoding.TextUnmarshaler, text string) func() error {
	return func() error {
		return target.UnmarshalText([]byte(text))
	}
}

func TestUnmarshalText_RejectionsAreRootErrors(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		decode  func() error
		message string
		note    string
	}{
		{
			name:    "HTTP method",
			decode:  decodeInto(new(network.HTTPMethod), "FETCH"),
			message: `unrecognized HTTP method "FETCH"`,
		},
		{
			name:    "HTTP method trimmed uppercase",
			decode:  decodeInto(new(network.HTTPMethod), " FOO "),
			message: `unrecognized HTTP method "FOO"`,
		},
		{
			name:    "HTTP method trimmed lowercase",
			decode:  decodeInto(new(network.HTTPMethod), " foo "),
			message: `unrecognized HTTP method "foo"`,
		},
		{
			name:    "HTTP status out of range",
			decode:  decodeInto(new(network.HTTPStatus), "99"),
			message: `invalid HTTP status "99"`,
			note:    "must be between 100 and 599",
		},
		{
			name:    "HTTP status out of range hex",
			decode:  decodeInto(new(network.HTTPStatus), "0x258"),
			message: `invalid HTTP status "0x258"`,
			note:    "must be between 100 and 599",
		},
		{
			name:    "HTTP status negative",
			decode:  decodeInto(new(network.HTTPStatus), "-1"),
			message: `invalid HTTP status "-1"`,
			note:    "must be between 100 and 599",
		},
		{
			name:    "HTTP status leading zero",
			decode:  decodeInto(new(network.HTTPStatus), "0404"),
			message: `invalid HTTP status "0404"`,
			note:    "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)",
		},
		{
			name:    "HTTP status numeric syntax",
			decode:  decodeInto(new(network.HTTPStatus), "80abc"),
			message: `invalid HTTP status "80abc"`,
		},
		{
			name:    "HTTP status signed numeric syntax",
			decode:  decodeInto(new(network.HTTPStatus), "-80abc"),
			message: `invalid HTTP status "-80abc"`,
		},
		{
			name:    "HTTP status plus numeric syntax",
			decode:  decodeInto(new(network.HTTPStatus), "+80abc"),
			message: `invalid HTTP status "+80abc"`,
		},
		{
			name:    "HTTP status negative prefix syntax",
			decode:  decodeInto(new(network.HTTPStatus), "-0x"),
			message: `invalid HTTP status "-0x"`,
		},
		{
			name:    "HTTP status text",
			decode:  decodeInto(new(network.HTTPStatus), "No Such Status"),
			message: `invalid HTTP status: unknown HTTP status text "No Such Status"`,
		},
		{
			name:    "MIME type",
			decode:  decodeInto(new(network.MIMEType), "json"),
			message: `invalid MIME type "json"`,
			note:    "expected format type/subtype, e.g. application/json",
		},
		{
			name:    "port out of range",
			decode:  decodeInto(new(network.Port), "70000"),
			message: `invalid port "70000"`,
			note:    "must be between 1 and 65535",
		},
		{
			name:    "port out of range hex",
			decode:  decodeInto(new(network.Port), "0x10000"),
			message: `invalid port "0x10000"`,
			note:    "must be between 1 and 65535",
		},
		{
			name:    "port negative",
			decode:  decodeInto(new(network.Port), "-1"),
			message: `invalid port "-1"`,
			note:    "must be between 1 and 65535",
		},
		{
			name:    "port leading zero",
			decode:  decodeInto(new(network.Port), "08080"),
			message: `invalid port "08080"`,
			note:    "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)",
		},
		{
			name:    "port negative leading zero",
			decode:  decodeInto(new(network.Port), "-080"),
			message: `invalid port "-080"`,
			note:    "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)",
		},
		{
			name:    "port numeric syntax",
			decode:  decodeInto(new(network.Port), "80abc"),
			message: `invalid port "80abc"`,
		},
		{
			name:    "port signed numeric syntax",
			decode:  decodeInto(new(network.Port), "-80abc"),
			message: `invalid port "-80abc"`,
		},
		{
			name:    "port plus numeric syntax",
			decode:  decodeInto(new(network.Port), "+80abc"),
			message: `invalid port "+80abc"`,
		},
		{
			name:    "port negative prefix syntax",
			decode:  decodeInto(new(network.Port), "-0x"),
			message: `invalid port "-0x"`,
		},
		{
			name:    "port service name",
			decode:  decodeInto(new(network.Port), "no-such-service"),
			message: `invalid port: unknown service name "no-such-service"`,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := testCase.decode()

			assert.Error(t, err)
			assert.Equal(t, testCase.message, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Equal(t, nil, errors.Unwrap(err))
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
