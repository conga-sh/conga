// Package featurelib declares a feature struct that embeds an unexported
// struct from outside the test package.
package featurelib

// CrossPkgFeatures embeds an unexported struct declared in another package.
type CrossPkgFeatures struct {
	innerFeatures

	Cache bool `help:"Cache results"`
}

type innerFeatures struct {
	Fast bool `help:"Fast path"`
}
