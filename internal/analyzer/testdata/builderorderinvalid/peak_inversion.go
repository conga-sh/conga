package builderorderinvalid

import "github.com/conga-sh/conga"

// want +5 `^builder call order violation: Description \(rank 2\) called after Version \(rank 3\); use -fix to reorder$`
func peakInversion() {
	app := conga.New[CLI]().
		Name("ok-first").
		Version("1.0.0").
		Description("bad-after-peak")

	_ = app
}
