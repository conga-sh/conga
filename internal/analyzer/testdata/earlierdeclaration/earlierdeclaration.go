// Package earlierdeclaration exercises the "already declared by" notes: every
// duplicate-declaration diagnostic points its note at the earlier
// declaration.
package earlierdeclaration

import (
	"context"

	"github.com/conga-sh/conga"
)

// AncestorApp declares a flag its child redeclares.
type AncestorApp struct {
	Verbose conga.OptionalFlag[bool]     `help:"Verbose output"`
	Child   conga.Command[AncestorChild] `summary:"Child"`
}

// AncestorChild redeclares the parent's flag.
type AncestorChild struct {
	Verbose conga.OptionalFlag[bool] `help:"Shadowed"` // want `^struct AncestorChild field Verbose: duplicate flag --verbose$`
}

// Run executes the child.
func (a *AncestorChild) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[AncestorApp]()

// SameCommandApp declares one flag name on two fields.
type SameCommandApp struct {
	First  conga.OptionalFlag[bool] `name:"mode" help:"First"`
	Second conga.OptionalFlag[bool] `name:"mode" help:"Second"` // want `^struct SameCommandApp field Second: duplicate flag --mode$`
}

// Run executes the app.
func (s *SameCommandApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[SameCommandApp]()

// VersionJSONApp declares a --json flag next to the built-in version command.
type VersionJSONApp struct {
	JSON    conga.OptionalFlag[bool] `help:"Output JSON"`
	Version conga.VersionCommand     // want `^struct VersionJSONApp field Version: duplicate flag --json$`
}

// Run executes the app.
func (v *VersionJSONApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[VersionJSONApp]()

// DashArgsApp declares two '--' collectors.
type DashArgsApp struct {
	First  conga.DashArgs
	Second conga.DashArgs // want `^struct DashArgsApp field Second: duplicate DashArgs field$`
}

// Run executes the app.
func (d *DashArgsApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[DashArgsApp]()

// RawArgsApp declares two raw collectors.
type RawArgsApp struct {
	First  conga.RawArgs
	Second conga.RawArgs // want `^struct RawArgsApp field Second: duplicate RawArgs field$`
}

// Run executes the app.
func (r *RawArgsApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[RawArgsApp]()

// ConfigFileApp declares two ConfigFile containers.
type ConfigFileApp struct {
	Primary   conga.ConfigFile `name:"config"`
	Secondary conga.ConfigFile `name:"settings"` // want `^struct ConfigFileApp field Secondary: duplicate ConfigFile field$`
}

// Run executes the app.
func (c *ConfigFileApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[ConfigFileApp]()

// ImplicitApp declares two implicit commands.
type ImplicitApp struct {
	First  conga.Command[ImplicitLeaf] `implicit:"true"`
	Second conga.Command[ImplicitLeaf] `implicit:"true"` // want `^struct ImplicitApp field Second: only one implicit command is allowed per command$`
}

// ImplicitLeaf is the implicit command.
type ImplicitLeaf struct{}

// Run executes the leaf.
func (i *ImplicitLeaf) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[ImplicitApp]()

// FeatureSet declares one feature.
type FeatureSet struct {
	Beta bool
}

// FeaturesApp declares two Features containers.
type FeaturesApp struct {
	Features conga.Features[FeatureSet] `flag:"gates"`
	Again    conga.Features[FeatureSet] // want `^struct FeaturesApp field Again: duplicate Features container$`
}

// Run executes the app.
func (f *FeaturesApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[FeaturesApp]().EnableFeatures()

// DuplicateFeatureSet declares one feature name on two fields.
type DuplicateFeatureSet struct {
	Name  bool
	Alias bool `name:"name"` // want `^struct DuplicateFeatureSet field Alias: duplicate feature "name"$`
}

// DuplicateFeatureApp declares the duplicate feature set.
type DuplicateFeatureApp struct {
	Features conga.Features[DuplicateFeatureSet]
}

// Run executes the app.
func (d *DuplicateFeatureApp) Run(ctx context.Context, session *conga.Session) error { return nil }

var _ = conga.New[DuplicateFeatureApp]().EnableFeatures()
