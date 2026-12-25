package codestylenoanchor

type item struct {
	first  int
	second int
	third  int
}

func noAnchorPacked() {
	it := item{first: 1, second: 2, third: 3} // want `^struct literal with 3 keyed fields: put one field per line$`
	_ = it
}
