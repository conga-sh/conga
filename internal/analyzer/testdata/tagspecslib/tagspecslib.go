// Package tagspecslib declares exported TagSpecProvider types used by
// tagspecs, tagspecsclean, and tagspecsallow fixtures to test cross-package
// fact passing and the driver reload.
package tagspecslib

import (
	"regexp"

	"github.com/conga-sh/conga"
)

const PatternTag = "pattern"

// Specs is an alias of []conga.TagSpec; unaliasing must keep it a provider.
type Specs = []conga.TagSpec

// NamedSpecs is a defined slice type; it is not a TagSpecProvider.
type NamedSpecs []conga.TagSpec

// UnrelatedSpec mimics TagSpec with an integer Name field.
type UnrelatedSpec struct {
	Name int
}

// Slug declares pattern with a closure Validate hook (the docs Slug shape).
type Slug string

func (s *Slug) UnmarshalText(text []byte) error {
	*s = Slug(text)

	return nil
}

func (s *Slug) TagSpecs() []conga.TagSpec {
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

// ValueSlug declares its TagSpecs on a value receiver.
type ValueSlug string

func (s *ValueSlug) UnmarshalText(text []byte) error {
	*s = ValueSlug(text)

	return nil
}

func (ValueSlug) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "pattern", Kind: conga.TagKindString}}
}

// SelfSlice is a slice type that parses itself, so its own TagSpecs apply.
type SelfSlice []string

func (s *SelfSlice) UnmarshalText(text []byte) error {
	*s = append(*s, string(text))

	return nil
}

func (SelfSlice) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "pattern", Kind: conga.TagKindString}}
}

// Generic is a generic TagSpecProvider; Origin() must locate its fact.
type Generic[T any] string

func (Generic[T]) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "pattern", Kind: conga.TagKindString}}
}

// Embedded embeds a custom TagSpecProvider.
type Embedded struct {
	Slug
}

// EmbeddedFile embeds conga.File and must keep its compiled-in Validate hook.
type EmbeddedFile struct {
	conga.File
}

// Existing declares a bool tag with an omitted Kind (zero value is TagKindBool).
type Existing string

func (Existing) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "existing"}}
}

// ShortArg declares a bool tag named "short" (accepted on positional args of this type).
type ShortArg string

func (ShortArg) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "short", Kind: conga.TagKindBool}}
}

// AliasReturn returns an alias of []conga.TagSpec.
type AliasReturn string

func (AliasReturn) TagSpecs() Specs {
	return Specs{{Name: "pattern", Kind: conga.TagKindString}}
}

// ConstTag declares its tag name from a named constant.
type ConstTag string

func (ConstTag) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: PatternTag, Kind: conga.TagKindString}}
}

// ExcludePair declares two mutually exclusive bool tags.
type ExcludePair string

func (ExcludePair) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{
		{Name: "alpha", Kind: conga.TagKindBool, Excludes: []string{"beta"}},
		{Name: "beta", Kind: conga.TagKindBool},
	}
}

// IntProvider is an integer provider without UnmarshalText.
type IntProvider int

func (IntProvider) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "unit", Kind: conga.TagKindString}}
}

// MapKey has TagSpecs that must not be applied when used as a map key.
type MapKey string

func (MapKey) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "keytag", Kind: conga.TagKindBool}}
}

// StringReturn has the wrong return type and is not a provider.
type StringReturn string

func (StringReturn) TagSpecs() []string {
	return []string{"pattern"}
}

// NamedReturn returns a named slice type and is not a provider.
type NamedReturn string

func (NamedReturn) TagSpecs() NamedSpecs {
	return NamedSpecs{{Name: "pattern", Kind: conga.TagKindString}}
}

// ParamMethod takes a parameter and is not a provider.
type ParamMethod string

func (ParamMethod) TagSpecs(int) []conga.TagSpec {
	return []conga.TagSpec{{Name: "pattern", Kind: conga.TagKindString}}
}

// BadSpecMethod returns a slice of an unrelated struct with an int Name field.
type BadSpecMethod string

func (BadSpecMethod) TagSpecs() []UnrelatedSpec {
	return []UnrelatedSpec{{Name: 1}}
}

// ComputedAppend builds its specs with append (unreadable).
type ComputedAppend string

func (ComputedAppend) TagSpecs() []conga.TagSpec {
	return append([]conga.TagSpec(nil), conga.TagSpec{Name: "computed", Kind: conga.TagKindBool})
}

// ComputedVar returns a package variable (unreadable).
type ComputedVar string

var varSpecs = []conga.TagSpec{{Name: "computed", Kind: conga.TagKindBool}}

func (ComputedVar) TagSpecs() []conga.TagSpec {
	return varSpecs
}

// ComputedCall returns a helper call (unreadable).
type ComputedCall string

func makeSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "computed", Kind: conga.TagKindBool}}
}

func (ComputedCall) TagSpecs() []conga.TagSpec {
	return makeSpecs()
}

// UnkeyedLiteral uses an unkeyed TagSpec literal (unreadable).
type UnkeyedLiteral string

func (UnkeyedLiteral) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{"computed", conga.TagKindBool, nil, nil}}
}

// NonConstName uses a non-constant Name value (unreadable).
type NonConstName string

var dynamicName = "computed"

func (NonConstName) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: dynamicName, Kind: conga.TagKindBool}}
}

// NonLitExcludes uses a non-literal Excludes value (unreadable).
type NonLitExcludes string

var dynamicExcludes = []string{"other"}

func (NonLitExcludes) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "computed", Kind: conga.TagKindBool, Excludes: dynamicExcludes}}
}

// MultiStmt has more than one statement starting with a return (unreadable).
type MultiStmt string

func (MultiStmt) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "computed", Kind: conga.TagKindBool}}
	return nil
}

// ComputedLocalVar assigns a local slice before returning (unreadable).
type ComputedLocalVar string

func (ComputedLocalVar) TagSpecs() []conga.TagSpec {
	specs := []conga.TagSpec{{Name: "computed", Kind: conga.TagKindBool}}

	return specs
}

// NonConstKind uses a non-constant Kind value (unreadable).
type NonConstKind string

var dynamicKind = conga.TagKindBool

func (NonConstKind) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "computed", Kind: dynamicKind}}
}

// NonConstExcludeElem uses a non-constant element in Excludes (unreadable).
type NonConstExcludeElem string

func (NonConstExcludeElem) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "computed", Kind: conga.TagKindBool, Excludes: []string{dynamicName}}}
}

// PanicBody has a single non-return statement (unreadable).
type PanicBody string

func (PanicBody) TagSpecs() []conga.TagSpec {
	panic("unimplemented")
}

// VoidTagSpecs has no return values and is not a provider.
type VoidTagSpecs string

func (VoidTagSpecs) TagSpecs() {}

// TagSpec mimics spec.TagSpec in another package.
type TagSpec struct {
	Name string
}

// ForeignTagSpec returns a slice of this package's TagSpec, not internal/spec.TagSpec.
type ForeignTagSpec string

func (ForeignTagSpec) TagSpecs() []TagSpec {
	return []TagSpec{{Name: "foreign"}}
}

// OtherMethod declares a readable method not named TagSpecs.
type OtherMethod string

func (OtherMethod) OtherSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "other", Kind: conga.TagKindBool}}
}
