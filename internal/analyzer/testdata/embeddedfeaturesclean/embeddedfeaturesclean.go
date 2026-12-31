// Package embeddedfeaturesclean exercises valid feature structs with embedded
// structs, including both embed kinds, json:",inline", and an exported embed
// under envprefix next to a flag that shares the name the embed would derive.
package embeddedfeaturesclean

import (
	"context"

	"github.com/conga-sh/conga"
)

type leaf struct{}

func (l *leaf) Run(ctx context.Context, session *conga.Session) error { return nil }

type unexportedExtra struct {
	Fast bool `help:"Fast path"`
}

type ExportedExtra struct {
	Cache bool `help:"Cache results"`
}

type stateOnly struct {
	count int
}

type featureSet struct {
	unexportedExtra `json:",inline"`
	ExportedExtra
	stateOnly
}

type CleanApp struct {
	leaf

	Features conga.Features[featureSet] `envprefix:"F_" flag:"feature"`
	// Extra must not collide with an invented F_EXPORTED_EXTRA binding.
	ExportedExtra conga.OptionalFlag[string] `env:"F_EXPORTED_EXTRA"`
}

var _ = conga.New[CleanApp]().EnableFeatures()
