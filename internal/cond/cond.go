// Package cond provides lightweight generic conditional assignment and fallback
// helpers (If and SetOrDefaultFunc).
//
// Choose the value in one cmp.Or or cond.If call instead of declaring a default
// and overwriting it, and do not nest cond calls.
//
// Because Go evaluates function arguments eagerly before invoking the callee,
// avoid passing slice-indexing or formatting expressions, or a field of a
// pointer that the condition compares with nil, to [If] when the condition
// guards against panics or allocations; for example,
// cond.If(root.ConfigFileFlag != nil, root.ConfigFileFlag.Name, "") panics when
// the pointer is nil. Use a standard if statement instead:
//
//	var shell string
//	if len(args) > 1 {
//		shell = args[1]
//	}
package cond

// SetOrDefaultFunc returns value if it is not the zero value of T, otherwise invokes
// defaultFn() and returns its result. Use this when the default computation is expensive
// or invokes a system lookup that should only run if value is unset.
//
// Example:
//
//	shell := cond.SetOrDefaultFunc(targetShell, ps.DetermineShell)
//	appName := cond.SetOrDefaultFunc(a.name, getAppName)
func SetOrDefaultFunc[T comparable](value T, defaultFn func() T) T {
	var zero T
	if value != zero {
		return value
	}

	return defaultFn()
}

// If returns whenTrue if condition is true, otherwise whenFalse.
//
// Note: Both whenTrue and whenFalse are evaluated eagerly. For conditional
// operations involving potential panics or expensive allocations, use standard
// Go if statements.
//
// Example:
//
//	a.usageMode = cond.If(silence, UsageSilence, UsageSummary)
//	prefix := cond.If(isNegatable, "--[no-]", "--")
func If[T any](condition bool, whenTrue, whenFalse T) T {
	if condition {
		return whenTrue
	}

	return whenFalse
}
