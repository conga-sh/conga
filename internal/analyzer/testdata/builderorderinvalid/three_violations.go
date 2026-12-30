package builderorderinvalid

import "github.com/conga-sh/conga"

// want +4 `^builder call order violation: Version \(rank 3\) called after EnableCompletion \(rank 9\); 2 more violations; use -fix to reorder$`
func threeInversions() {
	app := conga.New[CLI]().
		EnableCompletion().
		Version("1.0.0").
		Description("bad-three").
		Name("bad-three")

	_ = app
}
