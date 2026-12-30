package cond

// If returns whenTrue if condition is true, otherwise whenFalse.
func If[T any](condition bool, whenTrue, whenFalse T) T {
	if condition {
		return whenTrue
	}

	return whenFalse
}

// Other is a 3-argument helper not named If, verifying checkCondArguments
// ignores non-If functions in internal/cond.
func Other[T any](condition bool, whenTrue, whenFalse T) T {
	return whenFalse
}
