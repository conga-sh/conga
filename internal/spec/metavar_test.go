package spec_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/spec"
)

func TestFlagMetavar(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		flagSpec *spec.Flag
		expected string
	}{
		{name: "placeholder wins", flagSpec: &spec.Flag{Placeholder: "COUNT", IsMap: true, TargetType: reflect.TypeFor[int]()}, expected: "COUNT"},
		{name: "map", flagSpec: &spec.Flag{IsMap: true, TargetType: reflect.TypeFor[map[string]string]()}, expected: "KEY=VALUE"},
		{name: "config file", flagSpec: &spec.Flag{IsConfigFile: true, TargetType: reflect.TypeFor[string]()}, expected: "PATH"},
		{name: "default is ignored", flagSpec: &spec.Flag{Default: "8080", TargetType: reflect.TypeFor[int]()}, expected: "INT"},
		{name: "slice element", flagSpec: &spec.Flag{IsSlice: true, TargetType: reflect.TypeFor[[]string]()}, expected: "STRING"},
		{name: "named type", flagSpec: &spec.Flag{TargetType: reflect.TypeFor[time.Duration]()}, expected: "DURATION"},
		{name: "pointer", flagSpec: &spec.Flag{TargetType: reflect.TypeFor[*float64]()}, expected: "FLOAT64"},
		{name: "no type", flagSpec: &spec.Flag{}, expected: "VALUE"},
		{name: "struct", flagSpec: &spec.Flag{TargetType: reflect.TypeFor[struct{}]()}, expected: "VALUE"},
		{name: "bool", flagSpec: &spec.Flag{TargetType: reflect.TypeFor[bool]()}, expected: "BOOL"},
		{name: "sized integer", flagSpec: &spec.Flag{TargetType: reflect.TypeFor[uint16]()}, expected: "UINT16"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.expected, spec.FlagMetavar(testCase.flagSpec))
		})
	}
}
