package codestyleflagoff

type item struct {
	first  int
	second int
	third  int
}

func packedWhenFlagOff() {
	it := item{first: 1, second: 2, third: 3}
	_ = it
}
