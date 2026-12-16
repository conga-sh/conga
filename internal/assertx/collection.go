package assertx

import (
	"slices"
	"testing"
)

// SliceContainsFunc asserts that at least one element of slice satisfies match.
func SliceContainsFunc[S ~[]E, E any](tb testing.TB, slice S, match func(E) bool, msgAndArgs ...any) {
	tb.Helper()

	if match == nil {
		failf(tb, msgAndArgs, "Expected slice to contain matching element:\nMatch predicate is nil")

		return
	}

	if slices.ContainsFunc(slice, match) {
		return
	}

	failf(tb, msgAndArgs, "Expected slice to contain matching element:\nSlice: %s", formatValue(slice))
}

// NotSliceContainsFunc asserts that no element of slice satisfies match.
func NotSliceContainsFunc[S ~[]E, E any](tb testing.TB, slice S, match func(E) bool, msgAndArgs ...any) {
	tb.Helper()

	if match == nil {
		failf(tb, msgAndArgs, "Expected slice not to contain matching element:\nMatch predicate is nil")

		return
	}

	if !slices.ContainsFunc(slice, match) {
		return
	}

	failf(tb, msgAndArgs, "Expected slice not to contain matching element:\nSlice: %s", formatValue(slice))
}

// MapContainsKey asserts that mapping contains key.
func MapContainsKey[M ~map[K]V, K comparable, V any](tb testing.TB, mapping M, key K, msgAndArgs ...any) {
	tb.Helper()

	if _, ok := mapping[key]; ok {
		return
	}

	failf(tb, msgAndArgs, "Expected map to contain key:\nKey: %s\nMap: %s", formatValue(key), formatValue(mapping))
}

// NotMapContainsKey asserts that mapping does not contain key.
func NotMapContainsKey[M ~map[K]V, K comparable, V any](tb testing.TB, mapping M, key K, msgAndArgs ...any) {
	tb.Helper()

	if _, ok := mapping[key]; !ok {
		return
	}

	failf(tb, msgAndArgs, "Expected map not to contain key:\nKey: %s\nMap: %s", formatValue(key), formatValue(mapping))
}
