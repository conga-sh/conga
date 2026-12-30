package builderorderinvalid

import "github.com/conga-sh/conga"

// want +4 `^builder call order violation: Description \(rank 2\) called after Version \(rank 3\); 1 more violation; reorder manually \(not auto-fixable\)$`
func barrierWithFixablePair() {
	app := conga.New[CLI]().
		Version("1.0.0").
		Description("bad-before-barrier").
		Use().
		Name("bad-after-barrier")

	_ = app
}
