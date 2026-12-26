// Package tagspecsclean covers custom TagSpecs shapes that conga-lint must
// accept and whose programs all run cleanly.
package tagspecsclean

import (
	"context"

	"github.com/conga-sh/conga"

	"congalint.test/fixtures/tagspecslib"
)

const localPatternTag = "pattern"

type localSpecs = []conga.TagSpec

type localSlug string

func (s *localSlug) UnmarshalText(text []byte) error {
	*s = localSlug(text)

	return nil
}

func (s *localSlug) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: localPatternTag, Kind: conga.TagKindString}}
}

type localValueSlug string

func (localValueSlug) TagSpecs() localSpecs {
	return localSpecs{{Name: "pattern", Kind: conga.TagKindString}}
}

type localEmbedded struct {
	localSlug
}

type localEmbeddedFile struct {
	conga.File
}

type localUnrelated struct {
	Name int
}

type localUnrelatedProvider string

func (localUnrelatedProvider) TagSpecs() []localUnrelated {
	return []localUnrelated{{Name: 1}}
}

type FlagApp struct {
	PtrRecv      conga.OptionalFlag[tagspecslib.Slug]           `help:"Ptr receiver" pattern:"^[a-z]+$"`
	PtrType      conga.OptionalFlag[*tagspecslib.Slug]          `help:"Ptr type" pattern:"^[a-z]+$"`
	ValRecv      conga.OptionalFlag[tagspecslib.ValueSlug]      `help:"Val receiver" pattern:"^[a-z]+$"`
	ValPtrType   conga.OptionalFlag[*tagspecslib.ValueSlug]     `help:"Val ptr type" pattern:"^[a-z]+$"`
	Slice        conga.OptionalFlag[[]tagspecslib.Slug]         `help:"Slice" pattern:"^[a-z]+$"`
	MapPtr       conga.OptionalFlag[map[string]*tagspecslib.Slug] `help:"Map ptr" pattern:"^[a-z]+$"`
	SelfSlice    conga.OptionalFlag[tagspecslib.SelfSlice]      `help:"Self slice" pattern:"^[a-z]+$"`
	Required     conga.RequiredFlag[tagspecslib.Slug]           `help:"Required" pattern:"^[a-z]+$"`
	EmbeddedFile conga.OptionalFlag[tagspecslib.EmbeddedFile]   `help:"Embedded file" existing:"true"`
	Embedded     conga.OptionalFlag[tagspecslib.Embedded]       `help:"Embedded" pattern:"^[a-z]+$"`
	Generic      conga.OptionalFlag[tagspecslib.Generic[int]]   `help:"Generic" pattern:"^[a-z]+$"`
	Existing     conga.OptionalFlag[tagspecslib.Existing]       `help:"Existing" existing:"true"`
	Alias        conga.OptionalFlag[tagspecslib.AliasReturn]    `help:"Alias" pattern:"^[a-z]+$"`
	Const        conga.OptionalFlag[tagspecslib.ConstTag]       `help:"Const" pattern:"^[a-z]+$"`
	Computed     conga.OptionalFlag[tagspecslib.ComputedAppend] `help:"Computed" computed:"true"`
	Unrelated    conga.OptionalFlag[tagspecslib.BadSpecMethod]  `help:"Unrelated"`
	LocalPtr     conga.OptionalFlag[localSlug]                  `help:"Local ptr" pattern:"^[a-z]+$"`
	LocalVal     conga.OptionalFlag[localValueSlug]             `help:"Local val" pattern:"^[a-z]+$"`
	LocalEmbed   conga.OptionalFlag[localEmbedded]              `help:"Local embed" pattern:"^[a-z]+$"`
	LocalFile    conga.OptionalFlag[localEmbeddedFile]          `help:"Local file" existing:"true"`
	LocalBad     conga.OptionalFlag[localUnrelatedProvider]     `help:"Local bad"`
}

func (a *FlagApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[FlagApp]()

type ArgApp struct {
	Route conga.OptionalArg[tagspecslib.Slug]     `help:"Route" pattern:"^[a-z]+$"`
	Short conga.OptionalArg[tagspecslib.ShortArg] `help:"Short" short:"true"`
}

func (a *ArgApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[ArgApp]()

type ShortArgApp struct {
	Route conga.OptionalArg[tagspecslib.ShortArg] `help:"Route" short:"true"`
}

func (a *ShortArgApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[ShortArgApp]()
