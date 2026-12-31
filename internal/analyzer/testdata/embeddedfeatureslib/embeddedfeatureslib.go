// Package embeddedfeatureslib declares feature structs and embeds that the
// embeddedfeatures fixtures reference from outside the analyzed package.
package embeddedfeatureslib

// BadTypeEmbed declares an invalid feature field type in another package.
type BadTypeEmbed struct {
	Name string
}

// ForeignFeatureSet is a feature struct declared wholly in another package.
type ForeignFeatureSet struct {
	First  bool
	Second bool `name:"first"`
}
