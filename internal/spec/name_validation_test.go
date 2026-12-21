package spec_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/spec"
)

type invalidFlagNameSpaceCLI struct {
	Value mockFlag[string] `name:"foo bar"`
}

type invalidFlagNameDashCLI struct {
	Value mockFlag[string] `name:"--foo"`
}

type invalidFlagNameEqualsCLI struct {
	Value mockFlag[string] `name:"foo=bar"`
}

type invalidFlagNameLeadingSpaceCLI struct {
	Value mockFlag[string] `name:" foo"`
}

type invalidFlagAliasCLI struct {
	Value mockFlag[string] `aliases:"-x"`
}

type invalidShortMultiCLI struct {
	Value mockFlag[string] `short:"ab"`
}

type invalidShortDashCLI struct {
	Value mockFlag[string] `short:"-"`
}

type invalidShortEqualsCLI struct {
	Value mockFlag[string] `short:"="`
}

type invalidShortSpaceCLI struct {
	Value mockFlag[string] `short:" "`
}

type invalidShortLeadingSpaceCLI struct {
	Value mockFlag[string] `short:" a"`
}

type invalidShortEmptyCLI struct {
	Value mockFlag[string] `short:""`
}

type invalidShortInvalidUTF8CLI struct {
	Value mockFlag[string] `short:"\x80"`
}

type invalidSubcommandNameCLI struct {
	Child mockCmd[LeafTestCmd] `name:"de ploy"`
}

// The tag values below use Go escapes, which struct tag lookup unquotes, so
// each one holds a real tab or control character.
type invalidFlagNameTabCLI struct {
	Value mockFlag[string] `name:"foo\tbar"`
}

type invalidFlagNameControlCLI struct {
	Value mockFlag[string] `name:"foo\x01bar"`
}

type invalidFlagAliasControlCLI struct {
	Value mockFlag[string] `aliases:"foo\x7fbar"`
}

type invalidShortTabCLI struct {
	Value mockFlag[string] `short:"\t"`
}

type invalidShortControlCLI struct {
	Value mockFlag[string] `short:"\x01"`
}

type invalidSubcommandNameControlCLI struct {
	Child mockCmd[LeafTestCmd] `name:"de\x01ploy"`
}

type invalidSubcommandAliasTabCLI struct {
	Child mockCmd[LeafTestCmd] `aliases:"de\tploy"`
}

type invalidSubcommandAliasCLI struct {
	Child mockCmd[LeafTestCmd] `aliases:"-c"`
}

type invalidConfigNameCLI struct {
	Config mockConfigFile `name:"bad name"`
}

type invalidConfigShortCLI struct {
	Config mockConfigFile `short:"ab"`
}

type invalidConfigAliasCLI struct {
	Config mockConfigFile `aliases:"-x"`
}

type invalidHelpNameCLI struct {
	Help mockHelpCmd `name:"bad name"`
}

type invalidVersionAliasCLI struct {
	Version mockVersionCmd `aliases:"-v"`
}

type invalidCompletionNameCLI struct {
	Completion mockCompletionCmd `name:"-complete"`
}

type invalidFeaturesFlagCLI struct {
	Features mockFeatures[featureDeclSet] `flag:"bad name"`
}

type featuresEmptyFlagCLI struct {
	Features mockFeatures[featureDeclSet] `flag:""`
}

type featuresDashFlagCLI struct {
	Features mockFeatures[featureDeclSet] `flag:"-"`
}

// noCLIReservationCLI pairs a negatable flag with a NoCLI Features container
// whose derived name is the negatable flag's reserved negation spelling: the
// NoCLI container reserves nothing, so the schema builds.
type noCLIReservationCLI struct {
	Color   mockFlag[bool]               `name:"color" negatable:"true"`
	NoColor mockFeatures[featureDeclSet] `flag:""`
}

type validDeclaredNamesCLI struct {
	DryRun   mockFlag[bool]       `name:"dry-run"`
	IPv6     mockFlag[string]     `name:"IPv6"`
	Verbose  mockFlag[bool]       `name:"Verbose"`
	Question mockFlag[bool]       `name:"question" short:"?"`
	EAcute   mockFlag[bool]       `name:"e-acute"  short:"é"`
	One      mockFlag[bool]       `name:"one"      short:"1"`
	Absent   mockFlag[bool]       `name:"absent"`
	Child    mockCmd[LeafTestCmd] `name:"a=b"`
}

type negatableFirstCLI struct {
	Color   mockFlag[bool] `name:"color"    negatable:"true"`
	NoColor mockFlag[bool] `name:"no-color"`
}

type literalNoFirstCLI struct {
	NoColor mockFlag[bool] `name:"no-color"`
	Color   mockFlag[bool] `name:"color"    negatable:"true"`
}

type negatableAliasCLI struct {
	Color    mockFlag[bool] `aliases:"colour" name:"color" negatable:"true"`
	NoColour mockFlag[bool] `name:"no-colour"`
}

type nonNegatableNoPrefixCLI struct {
	Color   mockFlag[bool] `name:"color"`
	NoColor mockFlag[bool] `name:"no-color"`
}

type negatableFalseCLI struct {
	Color   mockFlag[bool] `name:"color"    negatable:"false"`
	NoColor mockFlag[bool] `name:"no-color"`
}

type negatableSelfCollisionCLI struct {
	Force mockFlag[bool] `aliases:"no-force" name:"force" negatable:"true"`
}

type featureGatedNegatableCLI struct {
	Features mockFeatures[featureDeclSet] `config:"experiments" envprefix:"APP_X_" flag:"feature-gates"`

	Color   mockFlag[bool] `feature:"gentle-force" name:"color" negatable:"true"`
	NoColor mockFlag[bool] `name:"no-color"`
}

type ancestorNegatableRootCLI struct {
	Color mockFlag[bool]           `name:"color" negatable:"true"`
	Child mockCmd[noColorChildCLI] `name:"child"`
}

type noColorChildCLI struct {
	NoColor mockFlag[bool] `name:"no-color"`
}

type ancestorLiteralRootCLI struct {
	NoColor mockFlag[bool]             `name:"no-color"`
	Child   mockCmd[negatableChildCLI] `name:"child"`
}

type negatableChildCLI struct {
	Color mockFlag[bool] `name:"color" negatable:"true"`
}

func TestBuild_InvalidDeclaredNames(t *testing.T) {
	t.Parallel()

	const (
		flagNameNote = `a flag name cannot start with "-", contain whitespace, a control character or "="`
		shortNote    = `a short flag is one character other than "-", "=", whitespace or a control character`
	)

	tests := []struct {
		name   string
		target any
		want   string
		note   string
	}{
		{
			name:   "flag name with space",
			target: new(invalidFlagNameSpaceCLI),
			want:   `struct invalidFlagNameSpaceCLI field Value: invalid flag name "foo bar"`,
			note:   flagNameNote,
		},
		{
			name:   "flag name with leading dash",
			target: new(invalidFlagNameDashCLI),
			want:   `struct invalidFlagNameDashCLI field Value: invalid flag name "--foo"`,
			note:   flagNameNote,
		},
		{
			name:   "flag name with equals",
			target: new(invalidFlagNameEqualsCLI),
			want:   `struct invalidFlagNameEqualsCLI field Value: invalid flag name "foo=bar"`,
			note:   flagNameNote,
		},
		{
			name:   "flag name with leading space",
			target: new(invalidFlagNameLeadingSpaceCLI),
			want:   `struct invalidFlagNameLeadingSpaceCLI field Value: invalid flag name " foo"`,
			note:   flagNameNote,
		},
		{
			name:   "flag alias",
			target: new(invalidFlagAliasCLI),
			want:   `struct invalidFlagAliasCLI field Value: invalid flag alias "-x"`,
			note:   `a flag alias cannot start with "-", contain whitespace, a control character or "="`,
		},
		{
			name:   "short multi-rune",
			target: new(invalidShortMultiCLI),
			want:   `struct invalidShortMultiCLI field Value: invalid short flag "ab"`,
			note:   shortNote,
		},
		{
			name:   "short dash",
			target: new(invalidShortDashCLI),
			want:   `struct invalidShortDashCLI field Value: invalid short flag "-"`,
			note:   shortNote,
		},
		{
			name:   "short equals",
			target: new(invalidShortEqualsCLI),
			want:   `struct invalidShortEqualsCLI field Value: invalid short flag "="`,
			note:   shortNote,
		},
		{
			name:   "short space",
			target: new(invalidShortSpaceCLI),
			want:   `struct invalidShortSpaceCLI field Value: invalid short flag " "`,
			note:   shortNote,
		},
		{
			name:   "short leading space is two runes",
			target: new(invalidShortLeadingSpaceCLI),
			want:   `struct invalidShortLeadingSpaceCLI field Value: invalid short flag " a"`,
			note:   shortNote,
		},
		{
			name:   "short present empty",
			target: new(invalidShortEmptyCLI),
			want:   `struct invalidShortEmptyCLI field Value: invalid short flag ""`,
			note:   shortNote,
		},
		{
			name:   "short invalid UTF-8 byte",
			target: new(invalidShortInvalidUTF8CLI),
			want:   `struct invalidShortInvalidUTF8CLI field Value: invalid short flag "\x80"`,
			note:   shortNote,
		},
		{
			name:   "subcommand name",
			target: new(invalidSubcommandNameCLI),
			want:   `struct invalidSubcommandNameCLI field Child: invalid subcommand name "de ploy"`,
			note:   `a subcommand name cannot start with "-", contain whitespace or a control character`,
		},
		{
			name:   "subcommand alias",
			target: new(invalidSubcommandAliasCLI),
			want:   `struct invalidSubcommandAliasCLI field Child: invalid subcommand alias "-c"`,
			note:   `a subcommand alias cannot start with "-", contain whitespace or a control character`,
		},
		{
			name:   "flag name with tab",
			target: new(invalidFlagNameTabCLI),
			want:   `struct invalidFlagNameTabCLI field Value: invalid flag name "foo\tbar"`,
			note:   flagNameNote,
		},
		{
			name:   "flag name with control character",
			target: new(invalidFlagNameControlCLI),
			want:   `struct invalidFlagNameControlCLI field Value: invalid flag name "foo\x01bar"`,
			note:   flagNameNote,
		},
		{
			name:   "flag alias with control character",
			target: new(invalidFlagAliasControlCLI),
			want:   `struct invalidFlagAliasControlCLI field Value: invalid flag alias "foo\x7fbar"`,
			note:   `a flag alias cannot start with "-", contain whitespace, a control character or "="`,
		},
		{
			name:   "short tab",
			target: new(invalidShortTabCLI),
			want:   `struct invalidShortTabCLI field Value: invalid short flag "\t"`,
			note:   shortNote,
		},
		{
			name:   "short control character",
			target: new(invalidShortControlCLI),
			want:   `struct invalidShortControlCLI field Value: invalid short flag "\x01"`,
			note:   shortNote,
		},
		{
			name:   "subcommand name with control character",
			target: new(invalidSubcommandNameControlCLI),
			want:   `struct invalidSubcommandNameControlCLI field Child: invalid subcommand name "de\x01ploy"`,
			note:   `a subcommand name cannot start with "-", contain whitespace or a control character`,
		},
		{
			name:   "subcommand alias with tab",
			target: new(invalidSubcommandAliasTabCLI),
			want:   `struct invalidSubcommandAliasTabCLI field Child: invalid subcommand alias "de\tploy"`,
			note:   `a subcommand alias cannot start with "-", contain whitespace or a control character`,
		},
		{
			name:   "config file name",
			target: new(invalidConfigNameCLI),
			want:   `struct invalidConfigNameCLI field Config: invalid flag name "bad name"`,
			note:   flagNameNote,
		},
		{
			name:   "config file short",
			target: new(invalidConfigShortCLI),
			want:   `struct invalidConfigShortCLI field Config: invalid short flag "ab"`,
			note:   shortNote,
		},
		{
			name:   "config file alias",
			target: new(invalidConfigAliasCLI),
			want:   `struct invalidConfigAliasCLI field Config: invalid flag alias "-x"`,
			note:   `a flag alias cannot start with "-", contain whitespace, a control character or "="`,
		},
		{
			name:   "help command name",
			target: new(invalidHelpNameCLI),
			want:   `struct invalidHelpNameCLI field Help: invalid subcommand name "bad name"`,
			note:   `a subcommand name cannot start with "-", contain whitespace or a control character`,
		},
		{
			name:   "version command alias",
			target: new(invalidVersionAliasCLI),
			want:   `struct invalidVersionAliasCLI field Version: invalid subcommand alias "-v"`,
			note:   `a subcommand alias cannot start with "-", contain whitespace or a control character`,
		},
		{
			name:   "completion command name",
			target: new(invalidCompletionNameCLI),
			want:   `struct invalidCompletionNameCLI field Completion: invalid subcommand name "-complete"`,
			note:   `a subcommand name cannot start with "-", contain whitespace or a control character`,
		},
		{
			name:   "features flag",
			target: new(invalidFeaturesFlagCLI),
			want:   `struct invalidFeaturesFlagCLI field Features: invalid flag name "bad name"`,
			note:   flagNameNote,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := buildSchema(test.target, "app", spec.Options{})

			assert.Error(t, err)
			assert.Equal(t, test.want, err.Error())
			assert.Equal(t, test.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.True(t, spec.IsSchemaError(err))
		})
	}
}

func TestBuild_ValidDeclaredNames(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target any
	}{
		{name: "valid spellings", target: new(validDeclaredNamesCLI)},
		{name: "non-negatable next to literal no- flag", target: new(nonNegatableNoPrefixCLI)},
		{name: "negatable false next to literal no- flag", target: new(negatableFalseCLI)},
		{name: "features empty flag is NoCLI", target: new(featuresEmptyFlagCLI)},
		{name: "NoCLI features flag reserves no negation spelling", target: new(noCLIReservationCLI)},
		{name: "features dash flag is NoCLI", target: new(featuresDashFlagCLI)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := buildSchema(test.target, "app", spec.Options{})

			assert.NoError(t, err)
		})
	}
}

func TestBuild_NegatedFlagReservations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target any
		want   string
		note   string
	}{
		{
			name:   "negatable first reserves its negation",
			target: new(negatableFirstCLI),
			want:   `struct negatableFirstCLI field NoColor: duplicate flag --no-color`,
			note:   `already declared by field Color as the negation of --color`,
		},
		{
			name:   "literal first keeps the literal note",
			target: new(literalNoFirstCLI),
			want:   `struct literalNoFirstCLI field Color: duplicate flag --no-color`,
			note:   `already declared by field NoColor`,
		},
		{
			name:   "negatable alias reserves its negation",
			target: new(negatableAliasCLI),
			want:   `struct negatableAliasCLI field NoColour: duplicate flag --no-colour`,
			note:   `already declared by field Color as the negation of --colour`,
		},
		{
			name:   "self collision names the literal owner",
			target: new(negatableSelfCollisionCLI),
			want:   `struct negatableSelfCollisionCLI field Force: duplicate flag --no-force`,
			note:   `already declared by field Force`,
		},
		{
			name:   "feature gated negatable reserves unconditionally",
			target: new(featureGatedNegatableCLI),
			want:   `struct featureGatedNegatableCLI field NoColor: duplicate flag --no-color`,
			note:   `already declared by field Color as the negation of --color`,
		},
		{
			name:   "ancestor negatable reserves for descendants",
			target: new(ancestorNegatableRootCLI),
			want:   `struct noColorChildCLI field NoColor: duplicate flag --no-color`,
			note:   `already declared by struct ancestorNegatableRootCLI field Color on an ancestor command as the negation of --color`,
		},
		{
			name:   "descendant negatable against ancestor literal",
			target: new(ancestorLiteralRootCLI),
			want:   `struct negatableChildCLI field Color: duplicate flag --no-color`,
			note:   `already declared by struct ancestorLiteralRootCLI field NoColor on an ancestor command`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := buildSchema(test.target, "app", spec.Options{})

			assert.Error(t, err)
			assert.Equal(t, test.want, err.Error())
			assert.Equal(t, test.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.True(t, spec.IsSchemaError(err))
		})
	}
}
