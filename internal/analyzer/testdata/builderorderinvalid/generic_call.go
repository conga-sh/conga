package builderorderinvalid

import "github.com/conga-sh/conga"

// want +4 `^builder call order violation: Name \(rank 1\) called after RegisterType \(rank 20\); use -fix to reorder$`
func explicitGenericCall() {
	app := conga.New[CLI]().
		RegisterType[int](func(raw string) (int, error) { return 0, nil }).
		Name("bad-generic")

	_ = app
}
