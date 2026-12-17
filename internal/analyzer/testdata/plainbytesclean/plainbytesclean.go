// Package plainbytesclean covers byte-slice shapes that stay accepted by
// schema build and conga-lint.
package plainbytesclean

import (
	"context"
	"net"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/encoded"
)

type Octet uint8

type Key []byte

func (k *Key) UnmarshalText(text []byte) error {
	*k = append([]byte(nil), text...)

	return nil
}

type KeyAlias = Key

type ContextKey []byte

func (k *ContextKey) UnmarshalTextWithContext(text []byte, _ conga.DecodeContext) error {
	*k = append([]byte(nil), text...)

	return nil
}

type Matrix [][]byte

func (m *Matrix) UnmarshalText(text []byte) error { return nil }

type Lookup map[string][]byte

func (l *Lookup) UnmarshalText(text []byte) error { return nil }

type Accepted struct {
	Octets     conga.OptionalFlag[[]Octet]
	IP         conga.OptionalFlag[net.IP]
	File       conga.OptionalFlag[conga.FileContent]
	Bytes      conga.OptionalFlag[conga.Bytes]
	BytesSlice conga.OptionalFlag[[]conga.Bytes]
	BytesMap   conga.OptionalFlag[map[string]conga.Bytes]
	Hex        conga.OptionalFlag[encoded.Hex]
	HexSlice   conga.OptionalFlag[[]encoded.Hex]
	Base64     conga.OptionalFlag[encoded.Base64]
	Key        conga.OptionalFlag[Key]
	KeyAlias   conga.OptionalFlag[KeyAlias]
	ContextKey conga.OptionalFlag[ContextKey]
	Matrix     conga.OptionalFlag[Matrix]
	Lookup     conga.OptionalFlag[Lookup]
}

func (a *Accepted) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[Accepted]()
