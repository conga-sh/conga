// Package encoded provides byte-slice domain types that decode hex and base64
// text into raw bytes.
//
// Both [Hex] and [Base64] implement encoding.TextUnmarshaler,
// encoding.TextMarshaler, fmt.Stringer, and the engine's default-help hook, so
// command fields declared with them coerce, validate, and document their
// encoding without extra registration:
//
//	type VerifyCLI struct {
//		Digest conga.OptionalFlag[encoded.Hex]    `help:"Expected SHA-256 digest"`
//		Token  conga.OptionalFlag[encoded.Base64] `help:"Encoded bearer token"`
//	}
//
// For raw text bytes without decoding, use conga.Bytes; for file contents, use
// conga.FileContent.
//
// See https://docs.conga.sh/reference/domain-types/.
package encoded

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

// Hex represents bytes decoded from hexadecimal text.
//
// Input accepts lower-case and upper-case hex digits with an optional single
// leading 0x or 0X prefix. A bare "0x" or "0X" is rejected, while empty input
// decodes to empty bytes. String and MarshalText format lower-case hex without
// a 0x prefix.
//
// See https://docs.conga.sh/reference/domain-types/.
type Hex []byte

// UnmarshalText decodes hexadecimal text into the receiver, leaving the
// receiver unchanged on error.
func (h *Hex) UnmarshalText(text []byte) error {
	raw := string(text)

	trimmed := raw
	if strings.HasPrefix(trimmed, "0x") || strings.HasPrefix(trimmed, "0X") {
		trimmed = trimmed[2:]
		if trimmed == "" {
			return &decodeError{
				message: fmt.Sprintf("invalid hex value %q", raw),
			}
		}
	}

	decoded, err := hex.DecodeString(trimmed)
	if err != nil {
		return &decodeError{
			message: fmt.Sprintf("invalid hex value %q", raw),
			cause:   err,
		}
	}

	*h = decoded

	return nil
}

// MarshalText encodes the bytes as lower-case hexadecimal text without a 0x
// prefix.
func (h Hex) MarshalText() ([]byte, error) {
	dst := make([]byte, hex.EncodedLen(len(h)))
	hex.Encode(dst, h)

	return dst, nil
}

// String returns the bytes formatted as lower-case hexadecimal text without a
// 0x prefix.
func (h Hex) String() string {
	return hex.EncodeToString(h)
}

// Help returns the default value syntax description for hex flags.
func (h Hex) Help() string {
	return "Hex-encoded bytes (e.g. deadbeef, optional 0x prefix)"
}

// Base64 represents bytes decoded from Base64 text.
//
// Input strips \r and \n characters first, then accepts either standard or
// URL-safe alphabets, with or without = padding, and accepts non-canonical
// trailing bits leniently. Mixing standard (+, /) and URL-safe (-, _)
// alphabet characters is rejected. String and MarshalText format standard
// padded Base64.
//
// See https://docs.conga.sh/reference/domain-types/.
type Base64 []byte

// UnmarshalText decodes Base64 text into the receiver, leaving the receiver
// unchanged on error.
func (b *Base64) UnmarshalText(text []byte) error {
	raw := string(text)
	cleaned := stripLineBreaks(raw)

	urlSafe := strings.ContainsAny(cleaned, "-_")
	padded := strings.HasSuffix(cleaned, "=")

	var encoding *base64.Encoding

	switch {
	case urlSafe && padded:
		encoding = base64.URLEncoding
	case urlSafe:
		encoding = base64.RawURLEncoding
	case padded:
		encoding = base64.StdEncoding
	default:
		encoding = base64.RawStdEncoding
	}

	decoded, err := encoding.DecodeString(cleaned)
	if err != nil {
		return &decodeError{
			message: fmt.Sprintf("invalid base64 value %q", raw),
			cause:   err,
		}
	}

	*b = decoded

	return nil
}

// MarshalText encodes the bytes as standard padded Base64 text.
func (b Base64) MarshalText() ([]byte, error) {
	dst := make([]byte, base64.StdEncoding.EncodedLen(len(b)))
	base64.StdEncoding.Encode(dst, b)

	return dst, nil
}

// String returns the bytes formatted as standard padded Base64 text.
func (b Base64) String() string {
	return base64.StdEncoding.EncodeToString(b)
}

// Help returns the default value syntax description for Base64 flags.
func (b Base64) Help() string {
	return "Base64-encoded bytes (standard or URL-safe)"
}

type decodeError struct {
	message string
	cause   error
}

func (e *decodeError) Error() string {
	return e.message
}

func (e *decodeError) Note() string {
	if e.cause == nil {
		return ""
	}

	return e.cause.Error()
}

func (e *decodeError) Unwrap() error {
	return e.cause
}

func stripLineBreaks(raw string) string {
	if !strings.ContainsAny(raw, "\r\n") {
		return raw
	}

	var builder strings.Builder
	builder.Grow(len(raw))

	for i := range len(raw) {
		ch := raw[i]
		if ch != '\r' && ch != '\n' {
			builder.WriteByte(ch)
		}
	}

	return builder.String()
}
