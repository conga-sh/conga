package analyzer

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/alecthomas/assert/v2"
	"golang.org/x/tools/go/analysis"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
)

func TestDefaultBuilderCallOrderCoversAllAppMethods(t *testing.T) {
	t.Parallel()

	order := defaultBuilderCallOrder()

	appType := reflect.TypeFor[*conga.App[int]]()

	methodNames := make([]string, 0, appType.NumMethod()+1)

	for method := range appType.Methods() {
		methodNames = append(methodNames, method.Name)
	}

	// Reflection omits method-level generic methods (RegisterType[U]), so the
	// expected set adds it explicitly.
	methodNames = append(methodNames, "RegisterType")

	slices.Sort(methodNames)

	sortedOrder := slices.Sorted(slices.Values(order))
	uniqueCount := len(slices.Compact(slices.Clone(sortedOrder)))

	assert.Equal(t, len(sortedOrder), uniqueCount)
	assert.Equal(t, methodNames, sortedOrder)
}

func TestBuilderOrderGroupSwaps(t *testing.T) {
	t.Parallel()

	t.Run("sorts participants by rank", func(t *testing.T) {
		t.Parallel()

		slots := []builderOrderSlot{
			{name: "Version", rank: 3, start: 10},
			{name: "Name", rank: 1, start: 20},
			{name: "Description", rank: 2, start: 30},
		}

		swaps := builderOrderGroupSwaps(slots)

		assertx.Len(t, swaps, 3)
		assert.Equal(t, "Version", swaps[0].slot.name)
		assert.Equal(t, "Name", swaps[0].source.name)
		assert.Equal(t, "Name", swaps[1].slot.name)
		assert.Equal(t, "Description", swaps[1].source.name)
		assert.Equal(t, "Description", swaps[2].slot.name)
		assert.Equal(t, "Version", swaps[2].source.name)
	})

	t.Run("barriers pin partitions", func(t *testing.T) {
		t.Parallel()

		slots := []builderOrderSlot{
			{name: "Version", rank: 3, start: 10},
			{name: "Name", rank: 1, start: 20},
			{name: "Use", rank: 20, start: 30, barrier: true},
			{name: "Args", rank: 22, start: 40},
		}

		swaps := builderOrderGroupSwaps(slots)

		assertx.Len(t, swaps, 2)
		assert.Equal(t, "Version", swaps[0].slot.name)
		assert.Equal(t, "Name", swaps[0].source.name)
		assert.Equal(t, "Name", swaps[1].slot.name)
		assert.Equal(t, "Version", swaps[1].source.name)
	})

	t.Run("ordered group needs no swaps", func(t *testing.T) {
		t.Parallel()

		slots := []builderOrderSlot{
			{name: "Name", rank: 1, start: 10},
			{name: "Version", rank: 3, start: 20},
		}

		swaps := builderOrderGroupSwaps(slots)

		assert.Zero(t, swaps)
	})

	t.Run("leading barrier does not join following partition", func(t *testing.T) {
		t.Parallel()

		slots := []builderOrderSlot{
			{name: "Use", rank: 20, start: 10, barrier: true},
			{name: "Version", rank: 3, start: 20},
			{name: "Name", rank: 1, start: 30},
		}

		swaps := builderOrderGroupSwaps(slots)

		assertx.Len(t, swaps, 2)
		assert.Equal(t, "Version", swaps[0].slot.name)
		assert.Equal(t, "Name", swaps[0].source.name)
		assert.Equal(t, "Name", swaps[1].slot.name)
		assert.Equal(t, "Version", swaps[1].source.name)
	})
}

func TestBuilderOrderSource(t *testing.T) {
	t.Parallel()

	diskFile := filepath.Join(t.TempDir(), "sample.go")
	diskBytes := []byte("package sample\n")
	assert.NoError(t, os.WriteFile(diskFile, diskBytes, 0o600))

	missingFile := filepath.Join(t.TempDir(), "missing.go")
	driverBytes := []byte("package driver\n")

	t.Run("prefers pass.ReadFile when it succeeds", func(t *testing.T) {
		t.Parallel()

		pass := &analysis.Pass{
			ReadFile: func(_ string) ([]byte, error) {
				return driverBytes, nil
			},
		}

		source, ok := builderOrderSource(pass, diskFile)

		assert.True(t, ok)
		assert.Equal(t, driverBytes, source)
	})

	t.Run("falls back to os.ReadFile when pass.ReadFile is nil", func(t *testing.T) {
		t.Parallel()

		pass := &analysis.Pass{}

		source, ok := builderOrderSource(pass, diskFile)

		assert.True(t, ok)
		assert.Equal(t, diskBytes, source)
	})

	t.Run("falls back to os.ReadFile when pass.ReadFile fails", func(t *testing.T) {
		t.Parallel()

		pass := &analysis.Pass{
			ReadFile: func(_ string) ([]byte, error) {
				return nil, os.ErrNotExist
			},
		}

		source, ok := builderOrderSource(pass, diskFile)

		assert.True(t, ok)
		assert.Equal(t, diskBytes, source)
	})

	t.Run("returns false when both readers fail", func(t *testing.T) {
		t.Parallel()

		pass := &analysis.Pass{
			ReadFile: func(_ string) ([]byte, error) {
				return nil, os.ErrNotExist
			},
		}

		source, ok := builderOrderSource(pass, missingFile)

		assert.False(t, ok)
		assert.Zero(t, source)
	})
}
