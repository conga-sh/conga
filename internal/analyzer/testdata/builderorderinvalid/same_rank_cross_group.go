package builderorderinvalid

import "github.com/conga-sh/conga"

// want +4 `^builder call order violation: Name \(rank 1\) called after Description \(rank 2\); reorder manually \(not auto-fixable\)$`
func sameRankCrossGroup() {
	app := conga.New[CLI]().Description("first")
	app.Description("second")
	app.Name("bad-cross-group-same-rank")

	_ = app
}
