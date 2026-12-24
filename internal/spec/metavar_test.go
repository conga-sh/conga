package spec_test

import (
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/network"
)

type genericID[T any] string

type genericPair[K, V any] struct{}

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
		{name: "generic type", flagSpec: &spec.Flag{TargetType: reflect.TypeFor[genericID[url.URL]]()}, expected: "GENERIC-ID"},
		{name: "pointer to a generic type", flagSpec: &spec.Flag{TargetType: reflect.TypeFor[*genericID[url.URL]]()}, expected: "GENERIC-ID"},
		{name: "slice of a generic type", flagSpec: &spec.Flag{IsSlice: true, TargetType: reflect.TypeFor[[]genericID[url.URL]]()}, expected: "GENERIC-ID"},
		{name: "generic type with two arguments", flagSpec: &spec.Flag{TargetType: reflect.TypeFor[genericPair[string, url.URL]]()}, expected: "GENERIC-PAIR"},
		{name: "nested generic type", flagSpec: &spec.Flag{TargetType: reflect.TypeFor[genericID[genericID[url.URL]]]()}, expected: "GENERIC-ID"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.expected, spec.FlagMetavar(testCase.flagSpec))
		})
	}
}

type noParserLevel int

type registeredLevel int

type parsingLevel int

func (*parsingLevel) UnmarshalText([]byte) error { return nil }

func TestFlagTypeNoun(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		flagSpec *spec.Flag
		expected string
	}{
		{"counter", &spec.Flag{IsCounter: true, TargetType: reflect.TypeFor[int]()}, "unsigned integer"},
		{"scalar", &spec.Flag{TargetType: reflect.TypeFor[string]()}, "string"},
		{"slice names its element", &spec.Flag{IsSlice: true, TargetType: reflect.TypeFor[[]time.Duration]()}, "duration"},
		{"map names its value", &spec.Flag{IsMap: true, TargetType: reflect.TypeFor[map[string]int]()}, "integer"},
		{"slice of a CONGA domain type", &spec.Flag{IsSlice: true, TargetType: reflect.TypeFor[[]network.Port]()}, "port"},
		{"named int without a parser", &spec.Flag{TargetType: reflect.TypeFor[noParserLevel]()}, "integer"},
		{"named int with a registered parser", &spec.Flag{TargetType: reflect.TypeFor[registeredLevel](), RegisteredParser: true}, "registered level"},
		{"named int with UnmarshalText", &spec.Flag{TargetType: reflect.TypeFor[parsingLevel]()}, "parsing level"},
		{"generic type with a registered parser", &spec.Flag{TargetType: reflect.TypeFor[genericID[url.URL]](), RegisteredParser: true}, "generic ID"},
		{"no type", &spec.Flag{IsSlice: true}, "type"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.expected, spec.FlagTypeNoun(testCase.flagSpec))
		})
	}
}

func TestFlagValueType(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		flagSpec *spec.Flag
		expected reflect.Type
	}{
		{name: "scalar", flagSpec: &spec.Flag{TargetType: reflect.TypeFor[string]()}, expected: reflect.TypeFor[string]()},
		{name: "slice element", flagSpec: &spec.Flag{IsSlice: true, TargetType: reflect.TypeFor[[]string]()}, expected: reflect.TypeFor[string]()},
		{name: "map value", flagSpec: &spec.Flag{IsMap: true, TargetType: reflect.TypeFor[map[string]int]()}, expected: reflect.TypeFor[int]()},
		{name: "counter", flagSpec: &spec.Flag{IsCounter: true, TargetType: reflect.TypeFor[int]()}, expected: reflect.TypeFor[int]()},
		{name: "no type", flagSpec: &spec.Flag{}},
		{name: "no type on a slice", flagSpec: &spec.Flag{IsSlice: true}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.expected, spec.FlagValueType(testCase.flagSpec))
		})
	}
}

func TestDerefType(t *testing.T) {
	t.Parallel()

	type target struct{}

	assertx.Nil(t, spec.DerefType(nil))
	assert.Equal(t, reflect.TypeFor[target](), spec.DerefType(reflect.TypeFor[target]()))
	assert.Equal(t, reflect.TypeFor[target](), spec.DerefType(reflect.TypeFor[*target]()))
	assert.Equal(t, reflect.TypeFor[target](), spec.DerefType(reflect.TypeFor[**target]()))
}
