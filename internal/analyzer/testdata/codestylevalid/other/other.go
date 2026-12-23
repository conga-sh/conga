package other

// If returns whenTrue if condition is true, otherwise whenFalse.
func If[T any](condition bool, whenTrue, whenFalse T) T {
	if condition {
		return whenTrue
	}

	return whenFalse
}
