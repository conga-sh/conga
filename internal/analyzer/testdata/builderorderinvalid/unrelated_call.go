package builderorderinvalid

import "github.com/conga-sh/conga"

func unrelatedHelper() {}

// want +5 `^builder call order violation: Name \(rank 1\) called after Version \(rank 3\); use -fix to reorder$`
func unrelatedCallBetweenStatements() {
	app := conga.New[CLI]()
	unrelatedHelper()
	app.Version("1.0.0")
	app.Name("bad-after-unrelated")

	_ = app
}
