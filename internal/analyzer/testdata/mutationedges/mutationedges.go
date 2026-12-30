// Package mutationedges covers analyzer edge cases for ranges, ordered
// projections, malformed UnmarshalTextWithContext signatures, xor+and overlaps
// with defaults, non-named conga.New type arguments, caller-owned roots,
// function-typed struct fields, and universe error fields.
package mutationedges

import (
	"context"
	"time"

	"github.com/conga-sh/conga"
)

// ValidTextRange has a Bytes() int64 ordered projection.
type ValidTextRange struct{}

func (v *ValidTextRange) UnmarshalText(text []byte) error { return nil }
func (v *ValidTextRange) Bytes() int64                    { return 0 }

// WrongBytesParams has a Bytes method taking a parameter.
type WrongBytesParams struct{}

func (v *WrongBytesParams) UnmarshalText(text []byte) error { return nil }
func (v *WrongBytesParams) Bytes(extra int) int64           { return 0 }

// WrongBytesResults has a Bytes method returning two values.
type WrongBytesResults struct{}

func (v *WrongBytesResults) UnmarshalText(text []byte) error { return nil }
func (v *WrongBytesResults) Bytes() (int64, error)           { return 0, nil }

// SelfParsingRange is a slice implementing both TextUnmarshaler and Bytes() int64.
type SelfParsingRange []byte

func (s *SelfParsingRange) UnmarshalText(text []byte) error { return nil }
func (s *SelfParsingRange) Bytes() int64                    { return 0 }

// BadCtxOneParam has only one parameter on UnmarshalTextWithContext.
type BadCtxOneParam []byte

func (b *BadCtxOneParam) UnmarshalTextWithContext(text []byte) error { return nil }

// BadCtxStringParam uses string instead of []byte on UnmarshalTextWithContext.
type BadCtxStringParam []byte

func (b *BadCtxStringParam) UnmarshalTextWithContext(text string, ctx conga.DecodeContext) error {
	return nil
}

// BadCtxErrorSecond uses universe error (nil Pkg) as the second parameter.
type BadCtxErrorSecond []byte

func (b *BadCtxErrorSecond) UnmarshalTextWithContext(text []byte, ctx error) error { return nil }

// BadCtxIntSecond uses a non-named type as the second parameter.
type BadCtxIntSecond []byte

func (b *BadCtxIntSecond) UnmarshalTextWithContext(text []byte, ctx int) error { return nil }

// BadCtxFieldTags uses conga.FieldTags (an alias for internal/spec.FieldTags) instead of DecodeContext.
type BadCtxFieldTags []byte

func (b *BadCtxFieldTags) UnmarshalTextWithContext(text []byte, tags conga.FieldTags) error {
	return nil
}

type myErr struct{}

func (*myErr) Error() string { return "" }

type App struct {
	ErrField          error                                // no-op plain field of universe error type
	ValidText         conga.OptionalFlag[ValidTextRange]   `range:"1..5"`
	SelfSlice         conga.OptionalFlag[SelfParsingRange] `range:"-1..5"`
	InvertedByteSize  conga.OptionalFlag[conga.ByteSize]   `range:"10MB..5MB"` // want `^struct App field InvertedByteSize: min bound "10MB" cannot be greater than max bound "5MB"$`
	FileRange         conga.OptionalFlag[conga.File]       `range:"1..5"`      // want `^struct App field FileRange: range tag is not supported on type conga\.File$`
	TimeRange         conga.OptionalFlag[time.Time]        `range:"1..5"`      // want `^struct App field TimeRange: range tag is not supported on type time\.Time$`
	ErrorRange        conga.OptionalFlag[error]            `range:"1..5"`      // want `^struct App field ErrorRange: range tag is not supported on type error$`
	BadBytesParams    conga.OptionalFlag[WrongBytesParams] `range:"1..5"`      // want `^struct App field BadBytesParams: range tag is not supported on type mutationedges\.WrongBytesParams$`
	BadBytesResults   conga.OptionalFlag[WrongBytesResults] `range:"1..5"`     // want `^struct App field BadBytesResults: range tag is not supported on type mutationedges\.WrongBytesResults$`
	XorFirst          conga.OptionalFlag[string]           `xor:"auth" and:"pair" default:"a"`
	XorSecond         conga.OptionalFlag[string]           `xor:"auth" and:"pair"` // want `^struct App field XorSecond: flags --xor-first and --xor-second belong to xor group "auth" and share "and" group "pair"$`
	BadCtxOne         conga.OptionalFlag[BadCtxOneParam]   // want `^struct App field BadCtxOne: unsupported type mutationedges\.BadCtxOneParam$`
	BadCtxStr         conga.OptionalFlag[BadCtxStringParam] // want `^struct App field BadCtxStr: unsupported type mutationedges\.BadCtxStringParam$`
	BadCtxErr         conga.OptionalFlag[BadCtxErrorSecond] // want `^struct App field BadCtxErr: unsupported type mutationedges\.BadCtxErrorSecond$`
	BadCtxInt         conga.OptionalFlag[BadCtxIntSecond]   // want `^struct App field BadCtxInt: unsupported type mutationedges\.BadCtxIntSecond$`
	BadCtxTags        conga.OptionalFlag[BadCtxFieldTags]   // want `^struct App field BadCtxTags: unsupported type mutationedges\.BadCtxFieldTags$`
}

func (a *App) Run(ctx context.Context, session *conga.Session) error { return nil }

func makeRoot() *App { return &App{} }

type fieldCallers struct {
	fn  func()
	opt func() conga.ConfigOption
}

func exerciseEdges(callers fieldCallers) {
	callers.fn()

	root := App{}
	_ = conga.New(&root).ConfigOptions(callers.opt())
	_ = conga.New(makeRoot())
	_ = conga.New[int]()

	var n int
	_ = conga.New(&n)

	var err error
	if err != nil {
		_ = err.Error()
	}

	_ = conga.DiagnosticOf(&myErr{})
}
