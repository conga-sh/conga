package builderorderinvalid

import "github.com/conga-sh/conga"

// want +4 `^builder call order violation: Name \(rank 1\) called after Version \(rank 3\); use -fix to reorder$`
func commentOnLaterLine() {
	app := conga.New[CLI]().
		Version("1.0.0").
		Name("fixable-despite-later-comment")

	_ = app
}

// This comment sits on a later line and must not pin commentOnLaterLine.
func afterLaterComment() {}
