// Package plainbytes covers the plain []byte / []uint8 refusal checks shared
// with runtime schema build, including nested shapes, named types from another
// package, type aliases, and ordering relative to later flag/length guards.
package plainbytes

import (
	"context"

	"github.com/conga-sh/conga"

	"congalint.test/fixtures/bar"
)

type Alias = []byte

type RefusedFlags struct {
	Bytes      conga.OptionalFlag[[]byte]              // want `^struct RefusedFlags field Bytes: unsupported type \[\]byte$`
	Uint8s     conga.OptionalFlag[[]uint8]             // want `^struct RefusedFlags field Uint8s: unsupported type \[\]byte$`
	Aliased    conga.OptionalFlag[Alias]               // want `^struct RefusedFlags field Aliased: unsupported type \[\]byte$`
	Named      conga.RequiredFlag[bar.Blob]            // want `^struct RefusedFlags field Named: unsupported type bar\.Blob$`
	Arg        conga.OptionalArg[[]byte]               // want `^struct RefusedFlags field Arg: unsupported type \[\]byte$`
	Nested     conga.OptionalFlag[[][]byte]            // want `^struct RefusedFlags field Nested: unsupported element type \[\]byte$`
	NestedBlob conga.OptionalFlag[[]bar.Blob]          // want `^struct RefusedFlags field NestedBlob: unsupported element type bar\.Blob$`
	MapBytes   conga.OptionalFlag[map[string][]byte]   // want `^struct RefusedFlags field MapBytes: unsupported map value type \[\]byte$`
	MapBlob    conga.OptionalFlag[map[string]bar.Blob] // want `^struct RefusedFlags field MapBlob: unsupported map value type bar\.Blob$`
}

func (r *RefusedFlags) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[RefusedFlags]()

type OrderingFlags struct {
	LenOverflow     conga.OptionalFlag[[]byte] `len:"99999999999999999999"` // want `^struct OrderingFlags field LenOverflow: unsupported type \[\]byte$`
	RequiredDefault conga.RequiredFlag[[]byte] `default:"x"`                  // want `^struct OrderingFlags field RequiredDefault: unsupported type \[\]byte$`
}

func (o *OrderingFlags) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[OrderingFlags]()
