// Package tagspecs verifies diagnostics for custom TagSpecs methods on flags
// and positional arguments, including cross-package providers.
package tagspecs

import (
	"context"
	"regexp"

	"github.com/conga-sh/conga"

	"congalint.test/fixtures/tagspecslib"
)

const localConstTag = "pattern"

type localSpecs = []conga.TagSpec

type localSlug string

func (s *localSlug) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{
		{
			Name: "pattern",
			Kind: conga.TagKindString,
			Validate: func(raw string) error {
				_, err := regexp.Compile(raw)

				return err
			},
		},
	}
}

type localValueSlug string

func (localValueSlug) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "pattern", Kind: conga.TagKindString}}
}

type localAliasSlug string

func (localAliasSlug) TagSpecs() localSpecs {
	return localSpecs{{Name: "pattern", Kind: conga.TagKindString}}
}

type localConstSlug string

func (localConstSlug) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: localConstTag, Kind: conga.TagKindString}}
}

type localGeneric[T any] string

func (localGeneric[T]) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "pattern", Kind: conga.TagKindString}}
}

type localEmbedded struct {
	localSlug
}

type localSlice []string

func (s *localSlice) UnmarshalText(text []byte) error { return nil }

func (localSlice) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "pattern", Kind: conga.TagKindString}}
}

type localExisting string

func (localExisting) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "existing"}}
}

type MisspellApp struct {
	Imported    conga.OptionalFlag[tagspecslib.Slug]           `help:"Imported" patern:"^[a-z]+$"`       // want `^struct MisspellApp field Imported: unknown struct tag "patern"$`
	Generic     conga.OptionalFlag[tagspecslib.Generic[int]]   `help:"Generic" patern:"^[a-z]+$"`        // want `^struct MisspellApp field Generic: unknown struct tag "patern"$`
	Embedded    conga.OptionalFlag[tagspecslib.Embedded]       `help:"Embedded" patern:"^[a-z]+$"`       // want `^struct MisspellApp field Embedded: unknown struct tag "patern"$`
	Slice       conga.OptionalFlag[[]tagspecslib.Slug]         `help:"Slice" patern:"^[a-z]+$"`          // want `^struct MisspellApp field Slice: unknown struct tag "patern"$`
	MapPtr      conga.OptionalFlag[map[string]*tagspecslib.Slug] `help:"MapPtr" patern:"^[a-z]+$"`       // want `^struct MisspellApp field MapPtr: unknown struct tag "patern"$`
	SelfSlice   conga.OptionalFlag[tagspecslib.SelfSlice]      `help:"SelfSlice" patern:"^[a-z]+$"`      // want `^struct MisspellApp field SelfSlice: unknown struct tag "patern"$`
	ValueRecv   conga.OptionalFlag[tagspecslib.ValueSlug]      `help:"ValueRecv" patern:"^[a-z]+$"`      // want `^struct MisspellApp field ValueRecv: unknown struct tag "patern"$`
	AliasReturn conga.OptionalFlag[tagspecslib.AliasReturn]    `help:"AliasReturn" patern:"^[a-z]+$"`    // want `^struct MisspellApp field AliasReturn: unknown struct tag "patern"$`
	ConstTag    conga.OptionalFlag[tagspecslib.ConstTag]       `help:"ConstTag" patern:"^[a-z]+$"`       // want `^struct MisspellApp field ConstTag: unknown struct tag "patern"$`
	Required    conga.RequiredFlag[tagspecslib.Slug]           `help:"Required" patern:"^[a-z]+$"`       // want `^struct MisspellApp field Required: unknown struct tag "patern"$`
	LocalClose  conga.OptionalFlag[localSlug]                  `help:"LocalClose" patern:"^[a-z]+$"`     // want `^struct MisspellApp field LocalClose: unknown struct tag "patern"$`
	LocalGen    conga.OptionalFlag[localGeneric[string]]       `help:"LocalGen" patern:"^[a-z]+$"`       // want `^struct MisspellApp field LocalGen: unknown struct tag "patern"$`
	LocalEmbed  conga.OptionalFlag[localEmbedded]              `help:"LocalEmbed" patern:"^[a-z]+$"`     // want `^struct MisspellApp field LocalEmbed: unknown struct tag "patern"$`
	LocalSlice  conga.OptionalFlag[localSlice]                 `help:"LocalSlice" patern:"^[a-z]+$"`     // want `^struct MisspellApp field LocalSlice: unknown struct tag "patern"$`
	LocalVal    conga.OptionalFlag[localValueSlug]             `help:"LocalVal" patern:"^[a-z]+$"`       // want `^struct MisspellApp field LocalVal: unknown struct tag "patern"$`
	LocalAlias  conga.OptionalFlag[localAliasSlug]             `help:"LocalAlias" patern:"^[a-z]+$"`     // want `^struct MisspellApp field LocalAlias: unknown struct tag "patern"$`
	LocalConst  conga.OptionalFlag[localConstSlug]             `help:"LocalConst" patern:"^[a-z]+$"`     // want `^struct MisspellApp field LocalConst: unknown struct tag "patern"$`
	BadHelp     conga.OptionalFlag[tagspecslib.Slug]           `hlep:"Bad" pattern:"^[a-z]+$"`           // want `^struct MisspellApp field BadHelp: unknown struct tag "hlep"$`
	BadBool     conga.OptionalFlag[tagspecslib.Existing]       `help:"BadBool" existing:"maybe"`         // want `^struct MisspellApp field BadBool: tag "existing" expects "true" or "false", got "maybe"$`
	LocalBool   conga.OptionalFlag[localExisting]              `help:"LocalBool" existing:"maybe"`       // want `^struct MisspellApp field LocalBool: tag "existing" expects "true" or "false", got "maybe"$`
	Excluded    conga.OptionalFlag[tagspecslib.ExcludePair]    `help:"Excluded" alpha:"true" beta:"true"` // want `^struct MisspellApp field Excluded: tag "alpha" cannot be combined with tag "beta"$`
	EmptyStr    conga.OptionalFlag[tagspecslib.Slug]           `help:"Empty" pattern:"  "`               // want `^struct MisspellApp field EmptyStr: tag "pattern" cannot be empty$`
	EmbedGlob   conga.OptionalFlag[tagspecslib.EmbeddedFile]   `help:"EmbedGlob" glob:"["`               // want `^struct MisspellApp field EmbedGlob: glob pattern "\[" is malformed: syntax error in pattern$`
	SummaryFlag conga.OptionalFlag[tagspecslib.Slug]           `help:"Summary" summary:"nope"`           // want `^struct MisspellApp field SummaryFlag: tag "summary" is invalid on flag$`
	StrReturn   conga.OptionalFlag[tagspecslib.StringReturn]   `help:"StrReturn" pattern:"x"`            // want `^struct MisspellApp field StrReturn: unknown struct tag "pattern"$`
	NamedReturn conga.OptionalFlag[tagspecslib.NamedReturn]    `help:"NamedReturn" pattern:"x"`          // want `^struct MisspellApp field NamedReturn: unknown struct tag "pattern"$`
	ParamMethod conga.OptionalFlag[tagspecslib.ParamMethod]    `help:"ParamMethod" pattern:"x"`          // want `^struct MisspellApp field ParamMethod: unknown struct tag "pattern"$`
	MapKey      conga.OptionalFlag[map[tagspecslib.MapKey]string] `help:"MapKey" keytag:"true"`          // want `^struct MisspellApp field MapKey: unknown struct tag "keytag"$`
	RequiredTag conga.OptionalFlag[tagspecslib.Slug]           `help:"Req" required:"true"`              // want `^struct MisspellApp field RequiredTag: tag "required" is not supported$`
	FileTypo    conga.OptionalFlag[conga.File]                 `help:"File" hlep:"x"`                    // want `^struct MisspellApp field FileTypo: unknown struct tag "hlep"$`
	IntRange    conga.OptionalFlag[tagspecslib.IntProvider]    `help:"Range" unit:"ms" range:"5..1"`     // want `^struct MisspellApp field IntRange: min bound "5" cannot be greater than max bound "1"$`

	// Plain field with a custom tag of a readable provider is not reported.
	PlainCustom tagspecslib.Slug `pattern:"^[a-z]+$"`

	// Plain field with a CONGA tag on a type with unreadable TagSpecs stays reported.
	PlainUnreadable tagspecslib.ComputedAppend `help:"still reported"` // want `^struct MisspellApp field PlainUnreadable: tag "help" is not valid on a plain field$`

	// Unreadable TagSpecs stay quiet on flags.
	UnreadableAppend   conga.OptionalFlag[tagspecslib.ComputedAppend] `help:"Append" unknown:"x"`
	UnreadableVar      conga.OptionalFlag[tagspecslib.ComputedVar]    `help:"Var" unknown:"x"`
	UnreadableCall     conga.OptionalFlag[tagspecslib.ComputedCall]   `help:"Call" unknown:"x"`
	UnreadableUnkeyed  conga.OptionalFlag[tagspecslib.UnkeyedLiteral] `help:"Unkeyed" unknown:"x"`
	UnreadableName     conga.OptionalFlag[tagspecslib.NonConstName]   `help:"Name" unknown:"x"`
	UnreadableExcludes    conga.OptionalFlag[tagspecslib.NonLitExcludes]      `help:"Excludes" unknown:"x"`
	UnreadableMultiStmt   conga.OptionalFlag[tagspecslib.MultiStmt]           `help:"MultiStmt" unknown:"x"`
	UnreadableLocalVar    conga.OptionalFlag[tagspecslib.ComputedLocalVar]    `help:"LocalVar" unknown:"x"`
	UnreadableKind        conga.OptionalFlag[tagspecslib.NonConstKind]        `help:"Kind" unknown:"x"`
	UnreadableExcludeElem conga.OptionalFlag[tagspecslib.NonConstExcludeElem] `help:"ExcludeElem" unknown:"x"`
	UnreadablePanicBody   conga.OptionalFlag[tagspecslib.PanicBody]           `help:"PanicBody" unknown:"x"`
}

func (a *MisspellApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[MisspellApp]()

type ArgApp struct {
	ShortArg   conga.OptionalArg[tagspecslib.ShortArg] `help:"Short" short:"s"`        // want `^struct ArgApp field ShortArg: tag "short" expects "true" or "false", got "s"$`
	ShortOnArg conga.OptionalArg[tagspecslib.Slug]     `help:"Short" short:"s"`        // want `^struct ArgApp field ShortOnArg: tag "short" is invalid on positional argument$`
	TypoArg    conga.OptionalArg[tagspecslib.Slug]     `help:"Typo" patern:"^[a-z]+$"` // want `^struct ArgApp field TypoArg: unknown struct tag "patern"$`
}

func (a *ArgApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[ArgApp]()
