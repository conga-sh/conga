package builderorderinvalid

import "github.com/conga-sh/conga"

// want +4 `^builder call order violation: Name \(rank 1\) called after Version \(rank 3\); reorder manually \(not auto-fixable\)$`
func leadingCommentPinned() {
	app := conga.New[CLI]()
	/* keep pinned */ app.Version("1.0.0")
	app.Name("bad-leading-comment")

	_ = app
}
