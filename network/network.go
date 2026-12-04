// Package network provides domain types and autocompletion predictors for
// network interfaces, hosts, ports, HTTP status codes, MIME types, and HTTP
// methods, plus an optional standard library binding for *net.Interface fields.
//
// Every exported domain type implements encoding.TextUnmarshaler and Predict:
// fields declared with these types coerce automatically and complete from
// package tables or live system state. An invalid command-line value is
// reported as a *conga.UsageError that names the flag and the reason. Host.LookupIP
// and NetInterface.Interface report a blank receiver as an error naming the
// failed lookup.
//
// Mount [RegisterInterface] to register *net.Interface (trimming input,
// rejecting empty values, and wrapping net.InterfaceByName so lookup failures
// name the interface while keeping the standard library error as the cause) and
// enable interface completion on fields typed with the standard library type:
//
//	type CLI struct {
//		Iface conga.OptionalFlag[network.NetInterface] `short:"i" help:"Network interface"`
//		Peer  conga.OptionalFlag[*net.Interface]       `short:"p" help:"Peer interface"`
//	}
//
//	app := conga.New[CLI]().Use(network.RegisterInterface)
//
// See https://docs.conga.sh/reference/domain-types/ for the domain type
// reference.
package network

import (
	"context"
	"encoding"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/intx"
	"github.com/conga-sh/conga/predict"
)

var (
	_ fmt.Stringer             = Host("")
	_ encoding.TextMarshaler   = Host("")
	_ encoding.TextUnmarshaler = (*Host)(nil)
	_ conga.HelpProvider       = Host("")
	_ conga.Predictable        = Host("")

	_ fmt.Stringer             = HTTPMethod("")
	_ encoding.TextMarshaler   = HTTPMethod("")
	_ encoding.TextUnmarshaler = (*HTTPMethod)(nil)
	_ conga.HelpProvider       = HTTPMethod("")
	_ conga.Predictable        = HTTPMethod("")

	_ fmt.Stringer             = HTTPStatus(0)
	_ encoding.TextMarshaler   = HTTPStatus(0)
	_ encoding.TextUnmarshaler = (*HTTPStatus)(nil)
	_ conga.HelpProvider       = HTTPStatus(0)
	_ conga.Predictable        = HTTPStatus(0)

	_ fmt.Stringer             = MIMEType("")
	_ encoding.TextMarshaler   = MIMEType("")
	_ encoding.TextUnmarshaler = (*MIMEType)(nil)
	_ conga.HelpProvider       = MIMEType("")
	_ conga.Predictable        = MIMEType("")

	_ fmt.Stringer             = NetInterface("")
	_ encoding.TextMarshaler   = NetInterface("")
	_ encoding.TextUnmarshaler = (*NetInterface)(nil)
	_ conga.HelpProvider       = NetInterface("")
	_ conga.Predictable        = NetInterface("")

	_ fmt.Stringer             = Port(0)
	_ encoding.TextMarshaler   = Port(0)
	_ encoding.TextUnmarshaler = (*Port)(nil)
	_ conga.HelpProvider       = Port(0)
	_ conga.Predictable        = Port(0)
)

var (
	errEmptyHost      error = rejectedError{message: "lookup host: empty host name"}
	errEmptyInterface error = rejectedError{message: "network interface: empty interface name"}
)

// Host represents a hostname, domain name, or IP address with automatic host completion.
type Host string

// Predict returns host autocompletion candidates from /etc/hosts, SSH config, and known_hosts.
func (h Host) Predict() predict.Predictor {
	return Hosts()
}

// Help returns the default value syntax description for host flags. The engine
// renders this text in the flag's help column when the field declares no help
// tag; a field with a help tag shows that text instead. Shells also show it as
// the description of the flag's completion candidates.
func (h Host) Help() string {
	return "Host (hostname, domain, or IP address)"
}

// String returns the hostname or IP string.
func (h Host) String() string {
	return string(h)
}

// MarshalText encodes the host into UTF-8 text bytes.
func (h Host) MarshalText() ([]byte, error) {
	return []byte(h), nil
}

// LookupIP queries DNS for the IP addresses associated with the host, honoring
// ctx for cancellation and deadlines.
func (h Host) LookupIP(ctx context.Context) ([]net.IP, error) {
	if h == "" {
		return nil, errEmptyHost
	}

	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", string(h))
	if err != nil {
		return nil, fmt.Errorf("lookup host %q: %w", string(h), err)
	}

	return ips, nil
}

// UnmarshalText sets the host string, trimming surrounding whitespace; empty
// input is rejected. It performs no other validation: a non-empty host is
// checked only when it is used (e.g. LookupIP resolves it).
func (h *Host) UnmarshalText(text []byte) error {
	raw := strings.TrimSpace(string(text))
	if raw == "" {
		return emptyValueError("host")
	}

	*h = Host(raw)

	return nil
}

// HTTPMethod represents a standard HTTP request verb (GET, POST, PUT, DELETE, etc.).
type HTTPMethod string

// Predict returns HTTP method autocompletion candidates.
func (m HTTPMethod) Predict() predict.Predictor {
	return HTTPMethods()
}

// Help returns the default value syntax description for HTTP method flags. The
// engine renders this text in the flag's help column when the field declares no
// help tag; a field with a help tag shows that text instead. Shells also show
// it as the description of the flag's completion candidates.
func (m HTTPMethod) Help() string {
	return "HTTP method (GET, POST, PUT, DELETE, ...)"
}

// String returns the HTTP method in uppercase.
func (m HTTPMethod) String() string {
	return string(m)
}

// MarshalText encodes the HTTP method into UTF-8 text bytes.
func (m HTTPMethod) MarshalText() ([]byte, error) {
	return []byte(m), nil
}

// UnmarshalText parses and validates a standard HTTP method verb.
func (m *HTTPMethod) UnmarshalText(text []byte) error {
	trimmed := strings.TrimSpace(string(text))
	if trimmed == "" {
		return emptyValueError("HTTP method")
	}

	upper := strings.ToUpper(trimmed)

	switch upper {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "TRACE", "CONNECT":
		*m = HTTPMethod(upper)

		return nil
	default:
		return rejectedError{message: fmt.Sprintf("unrecognized HTTP method %q", trimmed)}
	}
}

// HTTPStatus represents an HTTP response status code (100–599).
type HTTPStatus int

// Predict returns HTTP status code autocompletion candidates.
func (s HTTPStatus) Predict() predict.Predictor {
	return HTTPStatusCodes()
}

// Help returns the default value syntax description for HTTP status flags. The
// engine renders this text in the flag's help column when the field declares no
// help tag; a field with a help tag shows that text instead. Shells also show
// it as the description of the flag's completion candidates.
func (s HTTPStatus) Help() string {
	return "HTTP status code (100-599, e.g. 200, 404)"
}

// Code returns the HTTP status code as an integer.
func (s HTTPStatus) Code() int {
	return int(s)
}

// Text returns the standard HTTP status reason text (e.g. OK, Not Found).
func (s HTTPStatus) Text() string {
	return httpStatusText(int(s))
}

// IsSuccess returns true if the status code represents a 2xx success response.
func (s HTTPStatus) IsSuccess() bool {
	return s >= 200 && s < 300
}

// IsClientError returns true if the status code represents a 4xx client error response.
func (s HTTPStatus) IsClientError() bool {
	return s >= 400 && s < 500
}

// IsServerError returns true if the status code represents a 5xx server error response.
func (s HTTPStatus) IsServerError() bool {
	return s >= 500 && s < 600
}

// String returns the HTTP status code formatted as a string.
func (s HTTPStatus) String() string {
	return strconv.Itoa(int(s))
}

// MarshalText encodes the HTTP status code into UTF-8 text bytes.
func (s HTTPStatus) MarshalText() ([]byte, error) {
	return []byte(strconv.Itoa(int(s))), nil
}

// UnmarshalText parses a numeric HTTP status code (100–599) or standard status text.
func (s *HTTPStatus) UnmarshalText(text []byte) error {
	raw := strings.TrimSpace(string(text))
	if raw == "" {
		return emptyValueError("HTTP status")
	}

	if looksNumeric(raw) {
		code, err := parseIntInRange(raw, "HTTP status", 100, 599, "must be between 100 and 599")
		if err != nil {
			return err
		}

		*s = HTTPStatus(code)

		return nil
	}

	code, err := parseHTTPStatusText(raw)
	if err != nil {
		return err
	}

	*s = HTTPStatus(code)

	return nil
}

// MIMEType represents an IANA media type string (e.g. application/json).
type MIMEType string

// Predict returns media type autocompletion candidates.
func (m MIMEType) Predict() predict.Predictor {
	return MIMETypes()
}

// Help returns the default value syntax description for MIME type flags. The
// engine renders this text in the flag's help column when the field declares no
// help tag; a field with a help tag shows that text instead. Shells also show
// it as the description of the flag's completion candidates.
func (m MIMEType) Help() string {
	return "MIME type (e.g. application/json)"
}

// Type returns the top-level media type component (e.g. application in application/json).
func (m MIMEType) Type() string {
	topType, _, _ := strings.Cut(string(m), "/")

	return strings.TrimSpace(topType)
}

// Subtype returns the subtype component (e.g. json in application/json; charset=utf-8).
func (m MIMEType) Subtype() string {
	_, subtype, found := strings.Cut(string(m), "/")
	if !found {
		return ""
	}

	subtypePart, _, _ := strings.Cut(subtype, ";")

	return strings.TrimSpace(subtypePart)
}

// String returns the media type string.
func (m MIMEType) String() string {
	return string(m)
}

// MarshalText encodes the media type into UTF-8 text bytes.
func (m MIMEType) MarshalText() ([]byte, error) {
	return []byte(m), nil
}

// UnmarshalText parses and validates that the text is a valid MIME media type with a slash.
func (m *MIMEType) UnmarshalText(text []byte) error {
	raw := strings.TrimSpace(string(text))
	if raw == "" {
		return emptyValueError("MIME type")
	}

	topType, subtype, found := strings.Cut(raw, "/")
	if !found || strings.TrimSpace(topType) == "" || strings.TrimSpace(subtype) == "" {
		return rejectedError{message: fmt.Sprintf("invalid MIME type %q", raw), note: "expected format type/subtype, e.g. application/json"}
	}

	*m = MIMEType(raw)

	return nil
}

// NetInterface represents a system network interface name.
type NetInterface string

// Predict returns network interface autocompletion candidates.
func (n NetInterface) Predict() predict.Predictor {
	return NetInterfaces()
}

// Help returns the default value syntax description for network interface
// flags. The engine renders this text in the flag's help column when the field
// declares no help tag; a field with a help tag shows that text instead. Shells
// also show it as the description of the flag's completion candidates.
func (n NetInterface) Help() string {
	return "Network interface (e.g. eth0, lo)"
}

// String returns the network interface name.
func (n NetInterface) String() string {
	return string(n)
}

// MarshalText encodes the network interface name into UTF-8 text bytes.
func (n NetInterface) MarshalText() ([]byte, error) {
	return []byte(n), nil
}

// Interface queries the system for the underlying net.Interface.
func (n NetInterface) Interface() (*net.Interface, error) {
	if n == "" {
		return nil, errEmptyInterface
	}

	iface, err := net.InterfaceByName(string(n))
	if err != nil {
		return nil, fmt.Errorf("network interface %q: %w", string(n), err)
	}

	return iface, nil
}

// Addrs returns the unicast interface addresses for the network interface.
func (n NetInterface) Addrs() ([]net.Addr, error) {
	iface, err := n.Interface()
	if err != nil {
		return nil, err
	}

	addrs, err := iface.Addrs()
	if err != nil {
		return nil, fmt.Errorf("interface %q addrs: %w", string(n), err)
	}

	return addrs, nil
}

// UnmarshalText sets the network interface name.
func (n *NetInterface) UnmarshalText(text []byte) error {
	raw := strings.TrimSpace(string(text))
	if raw == "" {
		return emptyValueError("network interface")
	}

	*n = NetInterface(raw)

	return nil
}

// Port represents a network service port (1–65535).
type Port uint16

// Predict returns service port autocompletion candidates.
func (p Port) Predict() predict.Predictor {
	return Ports()
}

// Help returns the default value syntax description for port flags. The engine
// renders this text in the flag's help column when the field declares no help
// tag; a field with a help tag shows that text instead. Shells also show it as
// the description of the flag's completion candidates.
func (p Port) Help() string {
	return `Port (1-65535, or a service name like "http")`
}

// Int returns the port number as an integer.
func (p Port) Int() int {
	return int(p)
}

// IsPrivileged returns true if the port is a system/privileged port (< 1024).
func (p Port) IsPrivileged() bool {
	return p < 1024
}

// String returns the port number formatted as a string.
func (p Port) String() string {
	return strconv.Itoa(int(p))
}

// MarshalText encodes the port number into UTF-8 text bytes.
func (p Port) MarshalText() ([]byte, error) {
	return []byte(strconv.Itoa(int(p))), nil
}

// UnmarshalText parses a numeric port (1–65535) or a well-known service name.
func (p *Port) UnmarshalText(text []byte) error {
	raw := strings.TrimSpace(string(text))
	if raw == "" {
		return emptyValueError("port")
	}

	if looksNumeric(raw) {
		value, err := parseIntInRange(raw, "port", 1, 65535, "must be between 1 and 65535")
		if err != nil {
			return err
		}

		*p = Port(uint16(value)) //nolint:gosec // G115: value is validated in 1..65535.

		return nil
	}

	resolvedPort, err := lookupPortByName(raw)
	if err != nil {
		return err
	}

	if resolvedPort < 1 || resolvedPort > 65535 {
		return rejectedError{message: fmt.Sprintf("invalid port: resolved %d", resolvedPort)}
	}

	*p = Port(uint16(resolvedPort))

	return nil
}

// RegisterInterface mounts *net.Interface support onto the app builder: the
// parser trims input, rejects empty values, and resolves interface names (e.g.
// lo, eth0) with net.InterfaceByName (lookup failures name the interface and
// keep the standard library error as the cause), while completion offers the
// host's interfaces. Apply with app.Use.
func RegisterInterface[T any](app *conga.App[T]) {
	app.RegisterType(parseNetInterface, conga.WithPredictor(NetInterfaces()))
}

// RegisterNetInterface mounts *net.Interface support onto the app builder, aliasing
// [RegisterInterface]. Apply with app.Use.
func RegisterNetInterface[T any](app *conga.App[T]) {
	RegisterInterface(app)
}

// Hosts configures completion of hostnames from /etc/hosts, SSH known_hosts, and SSH config.
// Patterns and negations (entries containing "*", "?", or "!") are not offered.
func Hosts() predict.Predictor {
	return predict.Callback(actionHosts)
}

// HTTPMethods configures completion of standard HTTP request methods (GET, POST, PUT, DELETE, etc.).
func HTTPMethods() predict.Predictor {
	return predict.Callback(actionHTTPMethods)
}

// HTTPStatusCodes configures completion of standard HTTP status codes with human-readable descriptions.
func HTTPStatusCodes() predict.Predictor {
	return predict.Callback(actionHTTPStatusCodes)
}

// MIMETypes configures completion of standard IANA MIME / media types.
func MIMETypes() predict.Predictor {
	return predict.Callback(actionMIMETypes)
}

// NetInterfaces configures completion of network interface names discovered on the system.
func NetInterfaces() predict.Predictor {
	return predict.Callback(actionNetInterfaces)
}

// Ports configures completion of well-known TCP/UDP service ports with descriptive annotations.
func Ports() predict.Predictor {
	return predict.Callback(actionPorts)
}

// rejectedError reports a value a network type rejects, with the message the
// user sees. The type found the problem itself, so it has no cause.
type rejectedError struct {
	message string
	note    string
}

func (e rejectedError) Error() string {
	return e.message
}

// Note returns the detail on the rejection, such as the accepted range, or "".
func (e rejectedError) Note() string {
	return e.note
}

// lookupError reports a failed standard-library lookup while keeping the
// underlying lookup error as its cause.
type lookupError struct {
	message string
	cause   error
}

func (e *lookupError) Error() string {
	return e.message
}

func (e *lookupError) Unwrap() error {
	return e.cause
}

func emptyValueError(noun string) error {
	return rejectedError{message: `invalid ` + noun + ` ""`}
}

func looksNumeric(raw string) bool {
	if raw != "" && (raw[0] == '+' || raw[0] == '-') {
		raw = raw[1:]
	}

	return raw != "" && raw[0] >= '0' && raw[0] <= '9'
}

func parseIntInRange(raw, noun string, minValue, maxValue int, rangeNote string) (int, error) {
	value, err := intx.ParseInt(raw, 0)
	if err != nil {
		note := ""
		if intErr, ok := errors.AsType[*intx.Error](err); ok {
			note = intErr.Note()
			if intErr.Kind == intx.KindRange {
				note = rangeNote
			}
		}

		return 0, rejectedError{message: fmt.Sprintf("invalid %s %q", noun, raw), note: note}
	}

	if value < int64(minValue) || value > int64(maxValue) {
		return 0, rejectedError{message: fmt.Sprintf("invalid %s %q", noun, raw), note: rangeNote}
	}

	return int(value), nil
}

func parseNetInterface(raw string) (*net.Interface, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, emptyValueError("network interface")
	}

	iface, err := net.InterfaceByName(raw)
	if err != nil {
		return nil, &lookupError{
			message: fmt.Sprintf("unknown network interface %q", raw),
			cause:   err,
		}
	}

	return iface, nil
}
