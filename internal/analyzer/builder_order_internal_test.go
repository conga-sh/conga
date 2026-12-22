package analyzer

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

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

func TestParseBuilderCallOrder(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		specValue string
		wantOrder []string
		wantErr   error
		wantMsg   string
	}{
		{name: "empty selects the default order", specValue: "", wantOrder: defaultBuilderCallOrder()},
		{name: "comma separated", specValue: "Version, Name", wantOrder: []string{"Version", "Name"}},
		{name: "newlines and comments", specValue: "# identity\nName\nVersion # order\n", wantOrder: []string{"Name", "Version"}},
		{
			name:      "unknown method",
			specValue: "Nope",
			wantErr:   errBuilderOrderSpec,
			wantMsg:   fmt.Sprintf(`invalid builder order spec: unknown App method "Nope" (known methods: %s)`, strings.Join(defaultBuilderCallOrder(), ", ")),
		},
		{
			name:      "duplicate method",
			specValue: "Name,Name",
			wantErr:   errBuilderOrderSpec,
			wantMsg:   `invalid builder order spec: duplicate App method "Name"`,
		},
		{
			name:      "comments only",
			specValue: "# nothing here",
			wantErr:   errBuilderOrderSpec,
			wantMsg:   "invalid builder order spec: no method names listed",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			order, err := parseBuilderCallOrder(testCase.specValue)

			if testCase.wantErr != nil {
				assert.Error(t, err)
				assert.IsError(t, err, testCase.wantErr)
				assert.Equal(t, testCase.wantMsg, err.Error())

				return
			}

			assert.NoError(t, err)
			assert.Equal(t, testCase.wantOrder, order)
		})
	}
}

func TestParseBuilderCallOrderFile(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	filename := filepath.Join(directory, "order.txt")
	missing := filepath.Join(directory, "missing.txt")

	assert.NoError(t, os.WriteFile(filename, []byte("# custom order\nVersion\n\nName\n"), 0o600))

	order, err := parseBuilderCallOrder("@" + filename)

	assert.NoError(t, err)
	assert.Equal(t, []string{"Version", "Name"}, order)

	_, readErr := os.ReadFile(missing)

	_, err = parseBuilderCallOrder("@" + missing)

	assert.Error(t, err)
	assert.IsError(t, err, errBuilderOrderSpec)
	assert.IsError(t, err, os.ErrNotExist)
	assert.Equal(t, fmt.Sprintf("invalid builder order spec: reading order file: %v", readErr), err.Error())
}

func TestBuilderOrderSpecSet(t *testing.T) {
	t.Parallel()

	spec := &builderOrderSpec{}

	assert.NoError(t, spec.Set("Version, Name"))
	assert.Equal(t, "Version,Name", spec.String())

	assert.Error(t, spec.Set("Nope"))
	assert.Equal(t, "Version,Name", spec.String())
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
}
