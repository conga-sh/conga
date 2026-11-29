package spec_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/spec"
)

type OneOfSchemaCLI struct {
	JSON mockFlag[bool] `name:"json" oneof:"format"`
	YAML mockFlag[bool] `name:"yaml" oneof:"format"`
}

type OneOfRequiredCLI struct {
	Format mockReqFlag[string] `name:"format" oneof:"format"`
}

type XorRequiredCLI struct {
	Format mockReqFlag[string] `name:"format" xor:"format"`
}

type DefaultRequiredCLI struct {
	Format mockReqFlag[string] `default:"json" name:"format"`
}

type DefaultOneOfCLI struct {
	Format mockFlag[string] `default:"json" name:"format" oneof:"format"`
}

type EmptyOneOfCLI struct {
	Format mockFlag[string] `name:"format" oneof:""`
}

type EmptyXorCLI struct {
	Format mockFlag[string] `name:"format" xor:""`
}

type EmptyAndCLI struct {
	Format mockFlag[string] `and:"" name:"format"`
}

type WhitespaceOneOfCLI struct {
	Format mockFlag[string] `name:"format" oneof:" format"`
}

type CounterOneOfCLI struct {
	Mode mockCounter `name:"mode" oneof:"mode"`
}

type OneOfSingleOptionalCLI struct {
	Format mockFlag[string] `name:"format" oneof:"format"`
}

type XorSingleCLI struct {
	Format mockFlag[string] `name:"format" xor:"format"`
}

type AndSingleCLI struct {
	Format mockFlag[string] `and:"format" name:"format"`
}

type SplitOneOfCLI struct {
	JSON mockFlag[bool] `name:"json" oneof:"format"`
	YAML mockFlag[bool] `name:"yaml" oneof:"fromat"`
}

type SplitOneOfSuggestionCLI struct {
	JSON mockFlag[bool] `name:"json" oneof:"format"`
	YAML mockFlag[bool] `name:"yaml" oneof:"format"`
	Text mockFlag[bool] `name:"text" oneof:"fromat"`
}

type SplitXorSuggestionCLI struct {
	JSON mockFlag[bool] `name:"json" xor:"format"`
	YAML mockFlag[bool] `name:"yaml" xor:"format"`
	Text mockFlag[bool] `name:"text" xor:"fromat"`
}

type SplitAndSuggestionCLI struct {
	JSON mockFlag[bool] `and:"format" name:"json"`
	YAML mockFlag[bool] `and:"format" name:"yaml"`
	Text mockFlag[bool] `and:"fromat" name:"text"`
}

type CoexistingGroupCLI struct {
	JSON  mockFlag[bool] `and:"auth"  name:"json"    oneof:"format"  xor:"transport"`
	YAML  mockFlag[bool] `name:"yaml" oneof:"format" xor:"transport"`
	Plain mockFlag[bool] `and:"auth"  name:"plain"`
}

type OneOfAndOverlapCLI struct {
	JSON mockFlag[bool] `and:"auth" name:"json" oneof:"format"`
	YAML mockFlag[bool] `and:"auth" name:"yaml" oneof:"format"`
}

type XorAndOverlapCLI struct {
	JSON mockFlag[bool] `and:"auth" name:"json" xor:"format"`
	YAML mockFlag[bool] `and:"auth" name:"yaml" xor:"format"`
}

type OneOfAndPartnerCLI struct {
	JSON mockFlag[bool]   `and:"auth"  name:"json"    oneof:"format"`
	Key  mockFlag[string] `and:"auth"  name:"key"`
	YAML mockFlag[bool]   `name:"yaml" oneof:"format"`
}

type XorAndPartnerCLI struct {
	Cert     mockFlag[string] `and:"inline-cert" name:"cert"       xor:"cert-source"`
	CertFile mockFlag[string] `name:"cert-file"  xor:"cert-source"`
	CertKey  mockFlag[string] `and:"inline-cert" name:"cert-key"`
}

type CounterGroupTagsCLI struct {
	Mode       mockCounter `and:"auth"         name:"mode"      oneof:"format" xor:"transport"`
	OtherOneOf mockCounter `name:"other-oneof" oneof:"format"`
	OtherXor   mockCounter `name:"other-xor"   xor:"transport"`
	OtherAnd   mockCounter `and:"auth"         name:"other-and"`
}

func TestBuild_OneOfGroupParsed(t *testing.T) {
	t.Parallel()

	var cli OneOfSchemaCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assert.Equal(t, 2, len(cmdSpec.Flags))
	assert.Equal(t, "format", cmdSpec.Flags[0].OneOfGroup)
	assert.Equal(t, "format", cmdSpec.Flags[1].OneOfGroup)
}

func TestBuild_OneOfSingleMemberOnCounterAllowed(t *testing.T) {
	t.Parallel()

	var cli CounterOneOfCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assert.Equal(t, "mode", cmdSpec.Flags[0].OneOfGroup)
}

func TestBuild_OneOfCoexistsWithXorAnd(t *testing.T) {
	t.Parallel()

	var cli CoexistingGroupCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assert.Equal(t, "format", cmdSpec.Flags[0].OneOfGroup)
	assert.Equal(t, "transport", cmdSpec.Flags[0].XorGroup)
	assert.Equal(t, "auth", cmdSpec.Flags[0].AndGroup)
}

func TestBuild_OneOfAndPartnerAllowed(t *testing.T) {
	t.Parallel()

	var cli OneOfAndPartnerCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assert.Equal(t, 3, len(cmdSpec.Flags))
	assert.Equal(t, "auth", cmdSpec.Flags[0].AndGroup)
	assert.Equal(t, "format", cmdSpec.Flags[0].OneOfGroup)
}

func TestBuild_XorAndPartnerAllowed(t *testing.T) {
	t.Parallel()

	var cli XorAndPartnerCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assert.Equal(t, 3, len(cmdSpec.Flags))
	assert.Equal(t, "cert-source", cmdSpec.Flags[0].XorGroup)
	assert.Equal(t, "inline-cert", cmdSpec.Flags[0].AndGroup)
	assert.Equal(t, "cert-source", cmdSpec.Flags[1].XorGroup)
	assert.Equal(t, "inline-cert", cmdSpec.Flags[2].AndGroup)
}

func TestBuild_CounterAcceptsGroupTags(t *testing.T) {
	t.Parallel()

	var cli CounterGroupTagsCLI

	cmdSpec, err := buildSchema(&cli, "app", spec.Options{})

	assert.NoError(t, err)
	assert.Equal(t, "format", cmdSpec.Flags[0].OneOfGroup)
	assert.Equal(t, "transport", cmdSpec.Flags[0].XorGroup)
	assert.Equal(t, "auth", cmdSpec.Flags[0].AndGroup)
}

func TestBuild_OneOfSchemaErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target func() any
		want   string
		note   string
		hint   string
	}{
		{
			name:   "oneof on required flag",
			target: func() any { return new(OneOfRequiredCLI) },
			want:   `struct OneOfRequiredCLI field Format: tag "oneof" cannot be used on required flags`,
			hint:   `use OptionalFlag[T] for xor/oneof groups`,
		},
		{
			name:   "xor on required flag",
			target: func() any { return new(XorRequiredCLI) },
			want:   `struct XorRequiredCLI field Format: tag "xor" cannot be used on required flags`,
			hint:   `use OptionalFlag[T] for xor/oneof groups`,
		},
		{
			name:   "default on required flag",
			target: func() any { return new(DefaultRequiredCLI) },
			want:   `struct DefaultRequiredCLI field Format: tag "default" cannot be used on required flags`,
			note:   `the requirement must be satisfied by CLI, environment, or configuration input`,
		},
		{
			name:   "default on oneof flag",
			target: func() any { return new(DefaultOneOfCLI) },
			want:   `struct DefaultOneOfCLI field Format: tag "default" cannot be used on oneof flags`,
			note:   `a default value does not satisfy a oneof group`,
		},
		{
			name:   "single-member oneof on optional flag",
			target: func() any { return new(OneOfSingleOptionalCLI) },
			want:   `struct OneOfSingleOptionalCLI field Format: oneof group "format" has only one member (--format)`,
			hint:   `use RequiredFlag for a single mandatory flag`,
		},
		{
			name:   "single-member xor group",
			target: func() any { return new(XorSingleCLI) },
			want:   `struct XorSingleCLI field Format: xor group "format" has only one member (--format)`,
		},
		{
			name:   "single-member and group",
			target: func() any { return new(AndSingleCLI) },
			want:   `struct AndSingleCLI field Format: and group "format" has only one member (--format)`,
		},
		{
			name:   "single-member group suggests the populated group",
			target: func() any { return new(SplitOneOfSuggestionCLI) },
			want:   `struct SplitOneOfSuggestionCLI field Text: oneof group "fromat" has only one member (--text)`,
			hint:   `did you mean "format"?`,
		},
		{
			name:   "single-member xor group suggests the populated group",
			target: func() any { return new(SplitXorSuggestionCLI) },
			want:   `struct SplitXorSuggestionCLI field Text: xor group "fromat" has only one member (--text)`,
			hint:   `did you mean "format"?`,
		},
		{
			name:   "single-member and group suggests the populated group",
			target: func() any { return new(SplitAndSuggestionCLI) },
			want:   `struct SplitAndSuggestionCLI field Text: and group "fromat" has only one member (--text)`,
			hint:   `did you mean "format"?`,
		},
		{
			name:   "single-member split has no arbitrary suggestion",
			target: func() any { return new(SplitOneOfCLI) },
			want:   `struct SplitOneOfCLI field JSON: oneof group "format" has only one member (--json)`,
			hint:   `use RequiredFlag for a single mandatory flag`,
		},
		{
			name:   "oneof member sharing an and group",
			target: func() any { return new(OneOfAndOverlapCLI) },
			want:   `struct OneOfAndOverlapCLI field YAML: flags --json and --yaml belong to oneof group "format" and share "and" group "auth"`,
			note:   `selecting either flag forces the other, so the exactly-one group can never be satisfied`,
		},
		{
			name:   "xor member sharing an and group",
			target: func() any { return new(XorAndOverlapCLI) },
			want:   `struct XorAndOverlapCLI field YAML: flags --json and --yaml belong to xor group "format" and share "and" group "auth"`,
			note:   `supplying either flag forces the other, so the mutually-exclusive group can never be satisfied`,
		},
		{
			name:   "empty oneof group",
			target: func() any { return new(EmptyOneOfCLI) },
			want:   `struct EmptyOneOfCLI field Format: tag "oneof" cannot be empty`,
		},
		{
			name:   "empty xor group",
			target: func() any { return new(EmptyXorCLI) },
			want:   `struct EmptyXorCLI field Format: tag "xor" cannot be empty`,
		},
		{
			name:   "empty and group",
			target: func() any { return new(EmptyAndCLI) },
			want:   `struct EmptyAndCLI field Format: tag "and" cannot be empty`,
		},
		{
			name:   "whitespace oneof group",
			target: func() any { return new(WhitespaceOneOfCLI) },
			want:   `struct WhitespaceOneOfCLI field Format: tag "oneof" cannot have leading or trailing whitespace`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := buildSchema(test.target(), "app", spec.Options{})

			assert.Error(t, err)
			assert.Equal(t, test.want, err.Error())
			assert.Equal(t, test.note, errlines.Note(err))
			assert.Equal(t, test.hint, errlines.Hint(err))
			assert.True(t, spec.IsSchemaError(err))
		})
	}
}
