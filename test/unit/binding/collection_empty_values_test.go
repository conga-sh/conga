package binding_test

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/hcl"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/decoder/yaml"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/network"
)

type collectionCLI struct {
	noopRunner

	Tags   conga.OptionalFlag[[]string]
	Ints   conga.OptionalFlag[[]int]
	Ports  conga.OptionalFlag[[]network.Port]
	Semi   conga.OptionalFlag[[]string] `sep:";"`
	None   conga.OptionalFlag[[]string] `sep:"none"`
	Dash   conga.OptionalFlag[[]string] `sep:"-"`
	Off    conga.OptionalFlag[[]string] `sep:"off"`
	Blank  conga.OptionalFlag[[]string] `sep:""`
	NoneIn conga.OptionalFlag[[]int]    `sep:"none"`
	Labels conga.OptionalFlag[map[string]string]
	Limits conga.OptionalFlag[map[string]int]
	Files  conga.OptionalFlag[[]conga.FileContent]
}

type collectionTagsDefaultCLI struct {
	noopRunner

	Tags conga.OptionalFlag[[]string] `default:"a"`
}

// The matrix commands each hold one flag, Value, and differ only in their tags: the separator (comma by
// default, then ";", "none", "-", "off" and "") and the default (none, a blank
// one, one with an empty item). `default:""` is the same as no default, so the
// default rows use `default:" "` and `default:"a,"` (`default:"a;"` where the
// separator is ";").
type (
	collectionCommaPlain[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V]
	}
	collectionCommaBlank[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `default:" "`
	}
	collectionCommaItems[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `default:"a,"`
	}
	collectionSemiPlain[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `sep:";"`
	}
	collectionSemiBlank[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `default:" " sep:";"`
	}
	collectionSemiItems[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `default:"a;" sep:";"`
	}
	collectionNonePlain[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `sep:"none"`
	}
	collectionNoneBlank[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `default:" " sep:"none"`
	}
	collectionNoneItems[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `default:"a," sep:"none"`
	}
	collectionDashPlain[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `sep:"-"`
	}
	collectionDashBlank[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `default:" " sep:"-"`
	}
	collectionDashItems[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `default:"a," sep:"-"`
	}
	collectionOffPlain[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `sep:"off"`
	}
	collectionOffBlank[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `default:" " sep:"off"`
	}
	collectionOffItems[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `default:"a," sep:"off"`
	}
	collectionEmptyPlain[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `sep:""`
	}
	collectionEmptyBlank[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `default:" " sep:""`
	}
	collectionEmptyItems[V any] struct {
		noopRunner

		Value conga.OptionalFlag[V] `default:"a," sep:""`
	}
)

// collectionRoot holds one command per value kind, so an app instantiates once
// per separator and default instead of once per kind: only the selected
// command's flag is resolved, so a bad default in one kind never masks another.
type collectionRoot[Strings, Ints, Ports, Labels, Limits any] struct {
	document *conga.ConfigDocument

	Strings conga.Command[Strings]
	Ints    conga.Command[Ints]
	Ports   conga.Command[Ports]
	Labels  conga.Command[Labels]
	Limits  conga.Command[Limits]
}

type (
	collectionCommaPlainRoot = collectionRoot[collectionCommaPlain[[]string], collectionCommaPlain[[]int], collectionCommaPlain[[]network.Port], collectionCommaPlain[map[string]string], collectionCommaPlain[map[string]int]]
	collectionCommaBlankRoot = collectionRoot[collectionCommaBlank[[]string], collectionCommaBlank[[]int], collectionCommaBlank[[]network.Port], collectionCommaBlank[map[string]string], collectionCommaBlank[map[string]int]]
	collectionCommaItemsRoot = collectionRoot[collectionCommaItems[[]string], collectionCommaItems[[]int], collectionCommaItems[[]network.Port], collectionCommaItems[map[string]string], collectionCommaItems[map[string]int]]
	collectionSemiPlainRoot  = collectionRoot[collectionSemiPlain[[]string], collectionSemiPlain[[]int], collectionSemiPlain[[]network.Port], collectionSemiPlain[map[string]string], collectionSemiPlain[map[string]int]]
	collectionSemiBlankRoot  = collectionRoot[collectionSemiBlank[[]string], collectionSemiBlank[[]int], collectionSemiBlank[[]network.Port], collectionSemiBlank[map[string]string], collectionSemiBlank[map[string]int]]
	collectionSemiItemsRoot  = collectionRoot[collectionSemiItems[[]string], collectionSemiItems[[]int], collectionSemiItems[[]network.Port], collectionSemiItems[map[string]string], collectionSemiItems[map[string]int]]
	collectionNonePlainRoot  = collectionRoot[collectionNonePlain[[]string], collectionNonePlain[[]int], collectionNonePlain[[]network.Port], collectionNonePlain[map[string]string], collectionNonePlain[map[string]int]]
	collectionNoneBlankRoot  = collectionRoot[collectionNoneBlank[[]string], collectionNoneBlank[[]int], collectionNoneBlank[[]network.Port], collectionNoneBlank[map[string]string], collectionNoneBlank[map[string]int]]
	collectionNoneItemsRoot  = collectionRoot[collectionNoneItems[[]string], collectionNoneItems[[]int], collectionNoneItems[[]network.Port], collectionNoneItems[map[string]string], collectionNoneItems[map[string]int]]
	collectionDashPlainRoot  = collectionRoot[collectionDashPlain[[]string], collectionDashPlain[[]int], collectionDashPlain[[]network.Port], collectionDashPlain[map[string]string], collectionDashPlain[map[string]int]]
	collectionDashBlankRoot  = collectionRoot[collectionDashBlank[[]string], collectionDashBlank[[]int], collectionDashBlank[[]network.Port], collectionDashBlank[map[string]string], collectionDashBlank[map[string]int]]
	collectionDashItemsRoot  = collectionRoot[collectionDashItems[[]string], collectionDashItems[[]int], collectionDashItems[[]network.Port], collectionDashItems[map[string]string], collectionDashItems[map[string]int]]
	collectionOffPlainRoot   = collectionRoot[collectionOffPlain[[]string], collectionOffPlain[[]int], collectionOffPlain[[]network.Port], collectionOffPlain[map[string]string], collectionOffPlain[map[string]int]]
	collectionOffBlankRoot   = collectionRoot[collectionOffBlank[[]string], collectionOffBlank[[]int], collectionOffBlank[[]network.Port], collectionOffBlank[map[string]string], collectionOffBlank[map[string]int]]
	collectionOffItemsRoot   = collectionRoot[collectionOffItems[[]string], collectionOffItems[[]int], collectionOffItems[[]network.Port], collectionOffItems[map[string]string], collectionOffItems[map[string]int]]
	collectionEmptyPlainRoot = collectionRoot[collectionEmptyPlain[[]string], collectionEmptyPlain[[]int], collectionEmptyPlain[[]network.Port], collectionEmptyPlain[map[string]string], collectionEmptyPlain[map[string]int]]
	collectionEmptyBlankRoot = collectionRoot[collectionEmptyBlank[[]string], collectionEmptyBlank[[]int], collectionEmptyBlank[[]network.Port], collectionEmptyBlank[map[string]string], collectionEmptyBlank[map[string]int]]
	collectionEmptyItemsRoot = collectionRoot[collectionEmptyItems[[]string], collectionEmptyItems[[]int], collectionEmptyItems[[]network.Port], collectionEmptyItems[map[string]string], collectionEmptyItems[map[string]int]]
)

func (c *collectionRoot[Strings, Ints, Ports, Labels, Limits]) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	if c.document != nil {
		handle.SetConfig(c.document)
	}

	return nil
}

func (c *collectionRoot[Strings, Ints, Ports, Labels, Limits]) setDocument(document *conga.ConfigDocument) {
	c.document = document
}

// collectionInvocation is one run of a matrix field type: the command-line
// arguments, plus the config file path or the document the row supplies.
type collectionInvocation struct {
	args       []string
	configPath string
	document   *conga.ConfigDocument
}

// collectionOutcome is what a matrix run left behind.
type collectionOutcome struct {
	err      error
	exitCode int
	value    any
	set      bool
	source   conga.ValueSource
}

func runCollectionApp[T any](kind collectionKind, invocation collectionInvocation) collectionOutcome {
	cli := new(T)

	if invocation.document != nil {
		setter, ok := any(cli).(interface {
			setDocument(document *conga.ConfigDocument)
		})
		if !ok {
			panic("matrix type has no setDocument")
		}

		setter.setDocument(invocation.document)
	}

	app := conga.New(cli).EnvPrefix("COLL_").Args(append([]string{kind.command}, invocation.args...))

	if invocation.configPath != "" {
		app = app.
			RegisterDecoder(".json", json.Decode).
			RegisterDecoder(".yaml", yaml.Decode).
			RegisterDecoder(".toml", toml.Decode).
			RegisterDecoder(".hcl", hcl.Decode).
			ConfigOptions(conga.ConfigExplicit(invocation.configPath))
	}

	err := app.Run()
	command := reflect.ValueOf(cli).Elem().FieldByName(kind.field).Addr().MethodByName("Get").Call(nil)[0].Elem()
	field := command.FieldByName("Value").Addr()

	source, ok := reflect.TypeAssert[conga.ValueSource](field.MethodByName("Source").Call(nil)[0])
	if !ok {
		panic("matrix type has no ValueSource")
	}

	return collectionOutcome{
		err:      err,
		exitCode: app.ExitCode(err),
		value:    field.MethodByName("Get").Call(nil)[0].Interface(),
		set:      field.MethodByName("IsSet").Call(nil)[0].Bool(),
		source:   source,
	}
}

// collectionWant is the expected result of one input: either the bound value
// or the error message (line 1).
type collectionWant struct {
	message string
	bound   any
	note    string
}

// collectionInput is one input of a kind, written with ",", plus what a field
// with splitting disabled does with it.
type collectionInput struct {
	name     string
	text     string
	disabled collectionWant
}

// collectionKind is one field value type: its inputs, the result of the
// `default:"a,"` text with splitting disabled, and the command that holds it.
type collectionKind struct {
	name            string
	mapKind         bool
	inputs          []collectionInput
	itemsDefaultOff collectionWant
	command         string
	field           string
}

const (
	collectionEmptyValue = "empty value for flag --value"
	collectionCaseEmpty  = "empty"
	collectionCaseBlank  = "blank"
)

func collectionKinds() []collectionKind {
	emptyValue := collectionWant{message: collectionEmptyValue}

	return []collectionKind{
		{
			name:    "strings",
			command: "strings",
			field:   "Strings",
			inputs: []collectionInput{
				{collectionCaseEmpty, "", emptyValue},
				{collectionCaseBlank, " ", collectionWant{bound: []string{" "}}},
				{"leading", ",a", collectionWant{bound: []string{",a"}}},
				{"middle", "a,,b", collectionWant{bound: []string{"a,,b"}}},
				{"trailing", "a,", collectionWant{bound: []string{"a,"}}},
				{"blank middle", "a, ,b", collectionWant{bound: []string{"a, ,b"}}},
			},
			itemsDefaultOff: collectionWant{bound: []string{"a,"}},
		},
		{
			name:    "ints",
			command: "ints",
			field:   "Ints",
			inputs: []collectionInput{
				{collectionCaseEmpty, "", emptyValue},
				{collectionCaseBlank, " ", emptyValue},
				{"leading", ",1", collectionWant{message: `invalid integer value ",1" for flag --value`}},
				{"middle", "1,,2", collectionWant{message: `invalid integer value "1,,2" for flag --value`}},
				{"trailing", "1,", collectionWant{message: `invalid integer value "1," for flag --value`}},
				{"blank middle", "1, ,2", collectionWant{message: `invalid integer value "1, ,2" for flag --value`}},
			},
			itemsDefaultOff: collectionWant{message: `invalid integer value "a," for flag --value`},
		},
		{
			name:    "ports",
			command: "ports",
			field:   "Ports",
			inputs: []collectionInput{
				{collectionCaseEmpty, "", emptyValue},
				{collectionCaseBlank, " ", emptyValue},
				{"leading", ",80", collectionWant{message: `invalid port: unknown service name ",80" for flag --value`}},
				{"middle", "80,,81", collectionWant{message: `invalid port "80,,81" for flag --value`}},
				{"trailing", "80,", collectionWant{message: `invalid port "80," for flag --value`}},
				{"blank middle", "80, ,81", collectionWant{message: `invalid port "80, ,81" for flag --value`}},
			},
			itemsDefaultOff: collectionWant{message: `invalid port: unknown service name "a," for flag --value`},
		},
		{
			name:    "string map",
			command: "labels",
			field:   "Labels",
			mapKind: true,
			inputs: []collectionInput{
				{collectionCaseEmpty, "", emptyValue},
				{collectionCaseBlank, " ", emptyValue},
				{"leading", ",a=1", collectionWant{bound: map[string]string{",a": "1"}}},
				{"middle", "a=1,,b=2", collectionWant{bound: map[string]string{"a": "1,,b=2"}}},
				{"trailing", "a=1,", collectionWant{bound: map[string]string{"a": "1,"}}},
				{"blank middle", "a=1, ,b=2", collectionWant{bound: map[string]string{"a": "1, ,b=2"}}},
			},
			itemsDefaultOff: collectionWant{message: `invalid key-value pair "a," for flag --value`, note: "expected KEY=VALUE"},
		},
		{
			name:    "int map",
			command: "limits",
			field:   "Limits",
			mapKind: true,
			inputs: []collectionInput{
				{collectionCaseEmpty, "", emptyValue},
				{collectionCaseBlank, " ", emptyValue},
				{"leading", ",a=1", collectionWant{bound: map[string]int{",a": 1}}},
				{"middle", "a=1,,b=2", collectionWant{message: `value for key "a": invalid integer value "1,,b=2" for flag --value`}},
				{"trailing", "a=1,", collectionWant{message: `value for key "a": invalid integer value "1," for flag --value`}},
				{"blank middle", "a=1, ,b=2", collectionWant{message: `value for key "a": invalid integer value "1, ,b=2" for flag --value`}},
			},
			itemsDefaultOff: collectionWant{message: `invalid key-value pair "a," for flag --value`, note: "expected KEY=VALUE"},
		},
	}
}

type collectionSeparator struct {
	name     string
	disabled bool
}

// collectionSource renders an input for one source and names where an error
// from it points.
type collectionSource struct {
	name string
	// env is true for the environment source.
	env bool
	// file is the config file name, when the source is a file.
	file string
	// format formats the file content with command and quoted input.
	format string
	// position is the ", line N, column N" the error carries.
	position string
	// document is true for a ConfigDocument String.
	document bool
	// arg is the CLI flag spelling; a trailing "=" attaches the input.
	arg string
}

func (source collectionSource) cliArgs(input string) []string {
	if strings.HasSuffix(source.arg, "=") {
		return []string{source.arg + input}
	}

	return []string{source.arg, input}
}

func collectionSources() []collectionSource {
	return []collectionSource{
		{name: "cli equals", arg: "--value="},
		{name: "cli separate", arg: "--value"},
		{name: "env", env: true},
		{name: "json", file: "c.json", format: "{\n  %q: {\n    \"value\": %s\n  }\n}\n", position: ", line 3, column 14"},
		{name: "yaml", file: "c.yaml", format: "%s:\n  value: %s\n", position: ", line 2, column 10"},
		{name: "toml", file: "c.toml", format: "[%s]\nvalue = %s\n"},
		{name: "hcl", file: "c.hcl", format: "%s {\n  value = %s\n}\n", position: ", line 2, column 11"},
		{name: "document", document: true},
	}
}

// wantFor resolves the expected result of an input for a kind and separator.
func (kind collectionKind) wantFor(input collectionInput, separator collectionSeparator) collectionWant {
	if separator.disabled {
		return input.disabled
	}

	if strings.TrimSpace(input.text) == "" {
		return collectionWant{message: collectionEmptyValue}
	}

	return collectionWant{message: fmt.Sprintf("empty item in %q for flag --value", input.text)}
}

// skipped reports whether the source skips the empty whole value: the
// environment variable for every kind. A config string for a list reaches the
// collection check and fails.
func (kind collectionKind) skipped(source collectionSource, input collectionInput) bool {
	if input.text != "" || source.arg != "" {
		return false
	}

	return source.env
}

func TestCollectionEmptyValue_Matrix(t *testing.T) {
	t.Parallel()

	runCollectionMatrix[collectionCommaPlainRoot](t, collectionSeparator{"comma", false})
	runCollectionMatrix[collectionSemiPlainRoot](t, collectionSeparator{"semi", false})
	runCollectionMatrix[collectionNonePlainRoot](t, collectionSeparator{"none", true})
	runCollectionMatrix[collectionDashPlainRoot](t, collectionSeparator{"dash", true})
	runCollectionMatrix[collectionOffPlainRoot](t, collectionSeparator{"off", true})
	runCollectionMatrix[collectionEmptyPlainRoot](t, collectionSeparator{"empty", true})
}

func runCollectionMatrix[T any](t *testing.T, separator collectionSeparator) {
	t.Helper()

	for _, source := range collectionSources() {
		if source.env {
			continue
		}

		for _, kind := range collectionKinds() {
			for _, input := range kind.inputs {
				text := input.text
				if !separator.disabled {
					text = strings.ReplaceAll(text, ",", collectionSeparatorChar(separator))
				}

				name := fmt.Sprintf("%s/%s/%s/%s", source.name, kind.name, separator.name, input.name)

				t.Run(name, func(t *testing.T) {
					t.Parallel()

					input.text = text
					assertCollectionRow[T](t, kind, separator, source, input)
				})
			}
		}
	}
}

//nolint:paralleltest // uses t.Setenv
func TestCollectionEmptyValue_Matrix_Sequential(t *testing.T) {
	runCollectionMatrixSequential[collectionCommaPlainRoot](t, collectionSeparator{"comma", false})
	runCollectionMatrixSequential[collectionSemiPlainRoot](t, collectionSeparator{"semi", false})
	runCollectionMatrixSequential[collectionNonePlainRoot](t, collectionSeparator{"none", true})
	runCollectionMatrixSequential[collectionDashPlainRoot](t, collectionSeparator{"dash", true})
	runCollectionMatrixSequential[collectionOffPlainRoot](t, collectionSeparator{"off", true})
	runCollectionMatrixSequential[collectionEmptyPlainRoot](t, collectionSeparator{"empty", true})
}

func runCollectionMatrixSequential[T any](t *testing.T, separator collectionSeparator) {
	t.Helper()

	for _, source := range collectionSources() {
		if !source.env {
			continue
		}

		for _, kind := range collectionKinds() {
			for _, input := range kind.inputs {
				text := input.text
				if !separator.disabled {
					text = strings.ReplaceAll(text, ",", collectionSeparatorChar(separator))
				}

				name := fmt.Sprintf("%s/%s/%s/%s", source.name, kind.name, separator.name, input.name)

				t.Run(name, func(t *testing.T) {
					input.text = text
					assertCollectionRow[T](t, kind, separator, source, input)
				})
			}
		}
	}
}

func collectionSeparatorChar(separator collectionSeparator) string {
	if separator.name == "semi" {
		return ";"
	}

	return ","
}

func assertCollectionRow[T any](
	t *testing.T,
	kind collectionKind,
	separator collectionSeparator,
	source collectionSource,
	input collectionInput,
) {
	t.Helper()

	invocation := collectionInvocation{}
	origin := ""

	switch {
	case source.env:
		t.Setenv("COLL_VALUE", input.text)

		origin = "environment variable COLL_VALUE"
	case source.document:
		invocation.document = &conga.ConfigDocument{}
		invocation.document.From("doc").Section(kind.command).String("value", input.text)
		origin = `config key "` + kind.command + `.value" set by doc`
	case source.file != "":
		content := fmt.Sprintf(source.format, kind.command, strconv.Quote(input.text))
		path := writeConfigFixture(t, source.file, []byte(content))
		invocation.configPath = path
		origin = `config key "` + kind.command + `.value" in config file "` + path + `"` + source.position
	default:
		invocation.args = source.cliArgs(input.text)
	}

	outcome := runCollectionApp[T](kind, invocation)

	if kind.skipped(source, input) {
		assert.NoError(t, outcome.err)
		assert.False(t, outcome.set)
		assert.Equal(t, conga.SourceNone, outcome.source)

		return
	}

	want := kind.wantFor(input, separator)
	assertCollectionOutcome(t, outcome, want, source, origin)
}

func assertCollectionOutcome(
	t *testing.T,
	outcome collectionOutcome,
	want collectionWant,
	source collectionSource,
	origin string,
) {
	t.Helper()

	if want.message == "" {
		assert.NoError(t, outcome.err)
		assert.True(t, outcome.set)
		assert.Equal(t, want.bound, outcome.value)
		assert.Equal(t, collectionBoundSource(source), outcome.source)

		return
	}

	assert.EqualError(t, outcome.err, want.message)

	diagnostic := conga.DiagnosticOf(outcome.err)

	assert.Equal(t, want.note, diagnostic.Note())
	assert.Equal(t, "", diagnostic.Hint())

	if source.arg != "" {
		assertx.ErrorAs[*conga.UsageError](t, outcome.err)
		assert.Equal(t, 2, outcome.exitCode)
		assert.Equal(t, []string(nil), diagnostic.Origins())

		return
	}

	assertx.NotErrorAs[*conga.UsageError](t, outcome.err)
	assert.Equal(t, 1, outcome.exitCode)
	assert.Equal(t, []string{origin}, diagnostic.Origins())
}

func collectionBoundSource(source collectionSource) conga.ValueSource {
	switch {
	case source.env:
		return conga.SourceEnv
	case source.arg != "":
		return conga.SourceCLI
	default:
		return conga.SourceConfig
	}
}

func TestCollectionEmptyValue_MatrixDefaults(t *testing.T) {
	t.Parallel()

	runCollectionDefaults[collectionCommaBlankRoot](t, collectionSeparator{"comma", false}, "blank")
	runCollectionDefaults[collectionCommaItemsRoot](t, collectionSeparator{"comma", false}, "items")
	runCollectionDefaults[collectionSemiBlankRoot](t, collectionSeparator{"semi", false}, "blank")
	runCollectionDefaults[collectionSemiItemsRoot](t, collectionSeparator{"semi", false}, "items")
	runCollectionDefaults[collectionNoneBlankRoot](t, collectionSeparator{"none", true}, "blank")
	runCollectionDefaults[collectionNoneItemsRoot](t, collectionSeparator{"none", true}, "items")
	runCollectionDefaults[collectionDashBlankRoot](t, collectionSeparator{"dash", true}, "blank")
	runCollectionDefaults[collectionDashItemsRoot](t, collectionSeparator{"dash", true}, "items")
	runCollectionDefaults[collectionOffBlankRoot](t, collectionSeparator{"off", true}, "blank")
	runCollectionDefaults[collectionOffItemsRoot](t, collectionSeparator{"off", true}, "items")
	runCollectionDefaults[collectionEmptyBlankRoot](t, collectionSeparator{"empty", true}, "blank")
	runCollectionDefaults[collectionEmptyItemsRoot](t, collectionSeparator{"empty", true}, "items")
}

func runCollectionDefaults[T any](t *testing.T, separator collectionSeparator, variant string) {
	t.Helper()

	for _, kind := range collectionKinds() {
		input := collectionInput{collectionCaseBlank, " ", kind.inputs[1].disabled}
		if variant == "items" {
			input = collectionInput{"items", "a,", kind.itemsDefaultOff}
			if separator.name == "semi" {
				input.text = "a;"
			}
		}

		t.Run(fmt.Sprintf("%s/%s/%s", kind.name, separator.name, variant), func(t *testing.T) {
			t.Parallel()

			outcome := runCollectionApp[T](kind, collectionInvocation{})
			want := kind.wantFor(input, separator)

			if want.message == "" {
				assert.NoError(t, outcome.err)
				assert.Equal(t, want.bound, outcome.value)
				assert.Equal(t, conga.SourceDefault, outcome.source)

				return
			}

			assert.EqualError(t, outcome.err, want.message)
			assertx.NotErrorAs[*conga.UsageError](t, outcome.err)
			assert.Equal(t, 1, outcome.exitCode)
			assert.Equal(t, []string{"default value"}, conga.DiagnosticOf(outcome.err).Origins())
			assert.Equal(t, want.note, conga.DiagnosticOf(outcome.err).Note())
			assert.Equal(t, "", conga.DiagnosticOf(outcome.err).Hint())
		})
	}
}

func TestCollectionEmptyValue_RepeatedFlags(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		args    []string
		message string
	}{
		{"slice empty last", []string{"--tags", "a", "--tags", ""}, "empty value for flag --tags"},
		{"slice empty first", []string{"--tags", "", "--tags", "a"}, "empty value for flag --tags"},
		{"map empty last", []string{"--labels", "a=1", "--labels", ""}, "empty value for flag --labels"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			app := conga.New[collectionCLI]().Args(testCase.args)

			err := app.Run()

			assert.EqualError(t, err, testCase.message)
			assertx.ErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 2, conga.New[collectionCLI]().ExitCode(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
		})
	}
}

func TestCollectionEmptyValue_Bound(t *testing.T) {
	t.Parallel()

	cli := new(collectionCLI)
	app := conga.New(cli).Args([]string{
		"--semi=a,b;c",
		"--none= a , b ",
		"--blank", " a ",
		"--dash=a,b",
		"--labels=a=1, b=2",
		"--limits=x=1",
	})

	err := app.Run()

	assert.NoError(t, err)
	assert.Equal(t, []string{"a,b", "c"}, cli.Semi.Get())
	assert.Equal(t, []string{" a , b "}, cli.None.Get())
	assert.Equal(t, []string{" a "}, cli.Blank.Get())
	assert.Equal(t, []string{"a,b"}, cli.Dash.Get())
	assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cli.Labels.Get())
	assert.Equal(t, map[string]int{"x": 1}, cli.Limits.Get())
}

type collectionDocumentMapCLI struct {
	noopRunner

	document *conga.ConfigDocument

	Headers conga.OptionalFlag[map[string]string]
}

func (c *collectionDocumentMapCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	handle.SetConfig(c.document)

	return nil
}

func TestCollectionEmptyValue_Document(t *testing.T) {
	t.Parallel()

	t.Run("list with empty item", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("doc").List("headers", []string{"a=1", ""})

		cli := new(collectionDocumentMapCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		err := app.Run()

		assert.EqualError(t, err, "invalid key-value pair for flag --headers")
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, []string{`config key "headers" set by doc`}, errlines.Origins(err))
		assert.Equal(t, "item 2 is empty", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("section with blank key", func(t *testing.T) {
		t.Parallel()

		document := &conga.ConfigDocument{}
		document.From("doc").Section("headers").String("   ", "x")

		cli := new(collectionDocumentMapCLI)
		cli.document = document
		app := conga.New(cli).Args(nil)

		err := app.Run()

		assert.EqualError(t, err, "invalid string key for flag --headers")
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, 1, app.ExitCode(err))
		assert.Equal(t, []string{`config key "headers" set by doc`}, errlines.Origins(err))
		assert.Equal(t, "key is empty", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})
}

func TestCollectionEmptyValue_ConfigListString(t *testing.T) {
	t.Parallel()

	// The columns are those of the value in each fixture.
	testCases := []struct {
		name     string
		file     string
		content  string
		message  string
		position string
	}{
		{"json trailing", "c.json", `{"tags": "a,"}`, `empty item in "a," for flag --tags`, ", line 1, column 10"},
		{"yaml trailing", "c.yaml", "tags: \"a,\"\n", `empty item in "a," for flag --tags`, ", line 1, column 7"},
		{"toml trailing", "c.toml", "tags = \"a,\"\n", `empty item in "a," for flag --tags`, ""},
		{"hcl trailing", "c.hcl", "tags = \"a,\"\n", `empty item in "a," for flag --tags`, ", line 1, column 8"},
		{"json blank", "c.json", `{"tags": " "}`, "empty value for flag --tags", ", line 1, column 10"},
		{"yaml blank", "c.yaml", "tags: \" \"\n", "empty value for flag --tags", ", line 1, column 7"},
		{"toml blank", "c.toml", "tags = \" \"\n", "empty value for flag --tags", ""},
		{"hcl blank", "c.hcl", "tags = \" \"\n", "empty value for flag --tags", ", line 1, column 8"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			path := writeConfigFixture(t, testCase.file, []byte(testCase.content))
			app := conga.New[collectionCLI]().
				RegisterDecoder(".json", json.Decode).
				RegisterDecoder(".yaml", yaml.Decode).
				RegisterDecoder(".toml", toml.Decode).
				RegisterDecoder(".hcl", hcl.Decode).
				ConfigOptions(conga.ConfigExplicit(path)).
				Args(nil)
			err := app.Run()

			assert.EqualError(t, err, testCase.message)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, []string{`config key "tags" in config file "` + path + `"` + testCase.position}, errlines.Origins(err))
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
		})
	}

	// An empty string for a list reaches the collection check and fails in
	// every format.
	emptyRows := []struct {
		file     string
		content  string
		position string
	}{
		{"c.json", `{"tags": ""}`, ", line 1, column 10"},
		{"c.yaml", "tags: \"\"\n", ", line 1, column 7"},
		{"c.toml", "tags = \"\"\n", ""},
		{"c.hcl", "tags = \"\"\n", ", line 1, column 8"},
	}

	for _, row := range emptyRows {
		t.Run("empty "+row.file, func(t *testing.T) {
			t.Parallel()

			path := writeConfigFixture(t, row.file, []byte(row.content))
			app := conga.New[collectionCLI]().
				RegisterDecoder(".json", json.Decode).
				RegisterDecoder(".yaml", yaml.Decode).
				RegisterDecoder(".toml", toml.Decode).
				RegisterDecoder(".hcl", hcl.Decode).
				ConfigOptions(conga.ConfigExplicit(path)).
				Args(nil)

			err := app.Run()

			assertCollectionExit1(t, err, "empty value for flag --tags", `config key "tags" in config file "`+path+`"`+row.position)
		})
	}
}

type collectionPositionalSliceCLI struct {
	noopRunner

	Files conga.OptionalArg[[]string]
}

type collectionRequiredSliceCLI struct {
	noopRunner

	Files conga.RequiredArg[[]string]
}

type collectionIntSliceCLI struct {
	noopRunner

	Files conga.OptionalArg[[]int]
}

type collectionNamedSliceCLI struct {
	noopRunner

	Files conga.OptionalArg[[]string] `name:"[files]"`
}

type collectionPositionalMapCLI struct {
	noopRunner

	Labels conga.OptionalArg[map[string]string]
}

type collectionRequiredMapCLI struct {
	noopRunner

	Labels conga.RequiredArg[map[string]string]
}

type collectionIntMapCLI struct {
	noopRunner

	Labels conga.OptionalArg[map[string]int]
}

type collectionDefaultSliceCLI struct {
	noopRunner

	Files conga.OptionalArg[[]string] `default:"a,"`
}

type collectionDefaultMapCLI struct {
	noopRunner

	Labels conga.OptionalArg[map[string]string] `default:"a=1,"`
}

func runPositional[T any](cli *T, args ...string) error {
	return conga.New(cli).Args(args).Run()
}

// assertCollectionUsage checks a command-line value failure: the exact line 1,
// a *conga.UsageError, exit 2, and no origin, note or hint.
func assertCollectionUsage(t *testing.T, err error, message string) {
	t.Helper()

	assert.EqualError(t, err, message)
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, conga.New[collectionCLI]().ExitCode(err))
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

// assertCollectionExit1 checks a failure from the environment or a config
// file: the exact line 1, no *conga.UsageError, exit 1, the one origin, and no
// note or hint.
func assertCollectionExit1(t *testing.T, err error, message, origin string) {
	t.Helper()

	assert.EqualError(t, err, message)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, conga.New[collectionCLI]().ExitCode(err))
	assert.Equal(t, []string{origin}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

// assertCollectionDefault checks a default tag failure: the exact line 1, no
// *conga.UsageError, exit 1, and the default as the only origin.
func assertCollectionDefault(t *testing.T, err error, message string) {
	t.Helper()

	assert.EqualError(t, err, message)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, conga.New[collectionCLI]().ExitCode(err))
	assert.Equal(t, []string{"default value"}, errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestCollectionEmptyValue_Positional(t *testing.T) {
	t.Parallel()

	sliceRows := []struct {
		name    string
		args    []string
		message string
	}{
		{"trailing item", []string{"a,"}, `empty item in "a," for argument <files>`},
		{"middle item", []string{"a,,b"}, `empty item in "a,,b" for argument <files>`},
		{"empty token between", []string{"a", "", "b"}, "empty value for argument <files>"},
		{"empty token alone", []string{""}, "empty value for argument <files>"},
		{"blank token alone", []string{" "}, "empty value for argument <files>"},
	}

	for _, row := range sliceRows {
		t.Run("optional string slice "+row.name, func(t *testing.T) {
			t.Parallel()

			err := runPositional(new(collectionPositionalSliceCLI), row.args...)

			assertCollectionUsage(t, err, row.message)
		})

		t.Run("required string slice "+row.name, func(t *testing.T) {
			t.Parallel()

			err := runPositional(new(collectionRequiredSliceCLI), row.args...)

			assertCollectionUsage(t, err, row.message)
		})
	}

	t.Run("optional int slice empty token", func(t *testing.T) {
		t.Parallel()

		err := runPositional(new(collectionIntSliceCLI), "")

		assertCollectionUsage(t, err, "empty value for argument <files>")
	})

	t.Run("optional int slice blank token", func(t *testing.T) {
		t.Parallel()

		err := runPositional(new(collectionIntSliceCLI), " ")

		assertCollectionUsage(t, err, "empty value for argument <files>")
	})

	t.Run("optional int slice empty token between", func(t *testing.T) {
		t.Parallel()

		err := runPositional(new(collectionIntSliceCLI), "1", "", "2")

		assertCollectionUsage(t, err, "empty value for argument <files>")
	})

	t.Run("optional int slice empty item", func(t *testing.T) {
		t.Parallel()

		err := runPositional(new(collectionIntSliceCLI), "1,,2")

		assertCollectionUsage(t, err, `empty item in "1,,2" for argument <files>`)
	})

	t.Run("explicit name tag names the argument", func(t *testing.T) {
		t.Parallel()

		err := runPositional(new(collectionNamedSliceCLI), "")

		assertCollectionUsage(t, err, "empty value for argument [files]")
	})

	t.Run("slice default with trailing separator", func(t *testing.T) {
		t.Parallel()

		err := runPositional(new(collectionDefaultSliceCLI))

		assertCollectionDefault(t, err, `empty item in "a," for argument <files>`)
	})

	mapRows := []struct {
		name    string
		args    []string
		message string
	}{
		{"empty token", []string{""}, "empty value for argument <labels>"},
		{"blank token", []string{" "}, "empty value for argument <labels>"},
		{"empty token after a pair", []string{"a=1", "", "b=2"}, "empty value for argument <labels>"},
		{"trailing item", []string{"a=1,"}, `empty item in "a=1," for argument <labels>`},
	}

	for _, row := range mapRows {
		t.Run("optional string map "+row.name, func(t *testing.T) {
			t.Parallel()

			err := runPositional(new(collectionPositionalMapCLI), row.args...)

			assertCollectionUsage(t, err, row.message)
		})

		t.Run("required string map "+row.name, func(t *testing.T) {
			t.Parallel()

			err := runPositional(new(collectionRequiredMapCLI), row.args...)

			assertCollectionUsage(t, err, row.message)
		})

		t.Run("optional int map "+row.name, func(t *testing.T) {
			t.Parallel()

			err := runPositional(new(collectionIntMapCLI), row.args...)

			assertCollectionUsage(t, err, row.message)
		})
	}

	t.Run("map default with trailing separator", func(t *testing.T) {
		t.Parallel()

		err := runPositional(new(collectionDefaultMapCLI))

		assertCollectionDefault(t, err, `empty item in "a=1," for argument <labels>`)
	})
}

type collectionStdinSliceCLI struct {
	noopRunner

	Files conga.OptionalArg[[]conga.FileContent]
}

func TestCollectionEmptyValue_StdinOrder(t *testing.T) {
	t.Parallel()

	t.Run("flag item", func(t *testing.T) {
		t.Parallel()

		app := conga.New[collectionCLI]().Args([]string{"--files=-,"})

		err := app.Run()

		assertCollectionUsage(t, err, `empty item in "-," for flag --files`)
	})

	t.Run("positional token", func(t *testing.T) {
		t.Parallel()

		err := runPositional(new(collectionStdinSliceCLI), "-", "")

		assertCollectionUsage(t, err, "empty value for argument <files>")
	})
}

func TestCollectionEmptyValue_Unchanged(t *testing.T) {
	t.Parallel()

	t.Run("empty config list over a default binds an empty list", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFixture(t, "c.json", []byte(`{"tags": []}`))
		cli := new(collectionTagsDefaultCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args(nil)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []string{}, cli.Tags.Get())
	})

	t.Run("empty string item in a config list stays a value", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFixture(t, "c.json", []byte(`{"tags": ["a", ""]}`))
		cli := new(collectionCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args(nil)

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, []string{"a", ""}, cli.Tags.Get())
	})

	t.Run("empty entry values stay values", func(t *testing.T) {
		t.Parallel()

		path := writeConfigFixture(t, "c.json", []byte(`{"labels": {"a": ""}}`))
		cli := new(collectionCLI)
		app := conga.New(cli).
			RegisterDecoder(".json", json.Decode).
			ConfigOptions(conga.ConfigExplicit(path)).
			Args([]string{"--limits", "k=2"})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": ""}, cli.Labels.Get())

		cli = new(collectionCLI)
		cliApp := conga.New(cli).Args([]string{"--labels", "a="})

		err = cliApp.Run()

		assert.NoError(t, err)
		assert.Equal(t, map[string]string{"a": ""}, cli.Labels.Get())
	})

	t.Run("config null for a map flag fails", func(t *testing.T) {
		t.Parallel()

		// A null map fails with "empty value for flag --labels".
		for name, content := range map[string]string{"c.json": `{"labels": null}`, "c.yaml": "labels:\n"} {
			path := writeConfigFixture(t, name, []byte(content))
			cli := new(collectionCLI)
			app := conga.New(cli).
				RegisterDecoder(".json", json.Decode).
				RegisterDecoder(".yaml", yaml.Decode).
				ConfigOptions(conga.ConfigExplicit(path)).
				Args(nil)

			err := app.Run()

			assert.EqualError(t, err, "empty value for flag --labels", name)
			assert.Equal(t, "got null", errlines.Note(err), name)
			assert.False(t, cli.Labels.IsSet(), name)
		}
	})
}

type collectionBootstrapHooks struct {
	bootstrapped bool
}

func (c *collectionBootstrapHooks) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.bootstrapped = true

	return nil
}

func (*collectionBootstrapHooks) Run(_ context.Context, _ *conga.Session) error { return nil }

type collectionBootstrapSliceCLI struct {
	collectionBootstrapHooks

	Files conga.OptionalArg[[]string] `bootstrap:"true"`
}

type collectionBootstrapDefaultCLI struct {
	collectionBootstrapHooks

	Files conga.OptionalArg[[]string] `bootstrap:"true" default:"a,"`
}

type collectionBootstrapMapCLI struct {
	collectionBootstrapHooks

	Labels conga.OptionalArg[map[string]string] `bootstrap:"true"`
}

type collectionBootstrapMapDefaultCLI struct {
	collectionBootstrapHooks

	Labels conga.OptionalArg[map[string]string] `bootstrap:"true" default:"a=1,"`
}

type collectionBootstrapStdinCLI struct {
	collectionBootstrapHooks

	Files conga.OptionalArg[[]conga.File] `bootstrap:"true" default:"-" stdin:"true"`
}

func TestCollectionEmptyValue_Bootstrap(t *testing.T) {
	t.Parallel()

	// A bootstrap field is bound before Bootstrap runs, so the failure is
	// reported before the hook and the hook never runs.
	t.Run("empty token", func(t *testing.T) {
		t.Parallel()

		cli := new(collectionBootstrapSliceCLI)
		err := runPositional(cli, "")

		assertCollectionUsage(t, err, "empty value for argument <files>")
		assert.False(t, cli.bootstrapped)
	})

	t.Run("trailing separator", func(t *testing.T) {
		t.Parallel()

		cli := new(collectionBootstrapSliceCLI)
		err := runPositional(cli, "a,")

		assertCollectionUsage(t, err, `empty item in "a," for argument <files>`)
		assert.False(t, cli.bootstrapped)
	})

	t.Run("default with trailing separator", func(t *testing.T) {
		t.Parallel()

		cli := new(collectionBootstrapDefaultCLI)
		err := runPositional(cli)

		assertCollectionDefault(t, err, `empty item in "a," for argument <files>`)
		assert.False(t, cli.bootstrapped)
	})

	t.Run("map empty token", func(t *testing.T) {
		t.Parallel()

		cli := new(collectionBootstrapMapCLI)
		err := runPositional(cli, "")

		assertCollectionUsage(t, err, "empty value for argument <labels>")
		assert.False(t, cli.bootstrapped)
	})

	t.Run("map trailing separator", func(t *testing.T) {
		t.Parallel()

		cli := new(collectionBootstrapMapCLI)
		err := runPositional(cli, "a=1,")

		assertCollectionUsage(t, err, `empty item in "a=1," for argument <labels>`)
		assert.False(t, cli.bootstrapped)
	})

	t.Run("map default with trailing separator", func(t *testing.T) {
		t.Parallel()

		cli := new(collectionBootstrapMapDefaultCLI)
		err := runPositional(cli)

		assertCollectionDefault(t, err, `empty item in "a=1," for argument <labels>`)
		assert.False(t, cli.bootstrapped)
	})

	// The default path claims stdin in the bootstrap pass only for a type that
	// reads it ([conga.File] or [conga.FileContent] with stdin:"true"), and schema
	// build rejects both as bootstrap fields, so no bootstrap field claims stdin
	// against its own pass.
	t.Run("a stdin type cannot be a bootstrap field", func(t *testing.T) {
		t.Parallel()

		cli := new(collectionBootstrapStdinCLI)
		app := conga.New(cli).Stdin(strings.NewReader("")).Args(nil)

		err := app.Run()

		assert.EqualError(t, err, "struct collectionBootstrapStdinCLI field Files: bootstrap fields must be scalars, slices of scalars, or maps of scalars")
		assert.False(t, cli.bootstrapped)
	})

	// A help request tolerates the bootstrap pass's failure (bootstrapPass.tolerateError).
	t.Run("help tolerates the failure", func(t *testing.T) {
		t.Parallel()

		var buffer bytes.Buffer

		app := conga.New[collectionBootstrapSliceCLI]().Name("app").Stdout(&buffer).Args([]string{"--help", ""})

		err := app.Run()

		assert.NoError(t, err)
		assert.Equal(t,
			"Usage:\n"+
				"  app [<files...>]\n\n"+
				"Arguments:\n"+
				"  [<files...>]\n\n"+
				"Flags:\n"+
				"      --help     Show help\n"+
				"      --version  Show version\n",
			buffer.String(),
		)
	})
}

type collectionFeatureSet struct {
	HTTP3   bool `name:"http3"`
	Metrics bool
}

type collectionFeaturesTaggedCLI struct {
	noopRunner

	Features conga.Features[collectionFeatureSet] `config:"features" env:"COLL_FEATURES" flag:"feature-gates"`
}

type collectionFeaturesPlainCLI struct {
	noopRunner

	Features conga.Features[collectionFeatureSet] `config:"features" env:"COLL_FEATURES"`
}

func TestCollectionEmptyValue_Features(t *testing.T) {
	t.Parallel()

	t.Run("command line", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			args    []string
			message string
		}{
			{[]string{"--feature-gates="}, "empty value for flag --feature-gates"},
			{[]string{"--feature-gates=http3=true,"}, `empty item in "http3=true," for flag --feature-gates`},
			{[]string{"--feature-gates=http3=true,,metrics=true"}, `empty item in "http3=true,,metrics=true" for flag --feature-gates`},
		}

		for _, testCase := range testCases {
			app := conga.New[collectionFeaturesTaggedCLI]().EnableFeatures().Args(testCase.args)

			err := app.Run()

			assertCollectionUsage(t, err, testCase.message)
		}
	})

	configRows := []collectionFeatureConfigRow{
		{"string trailing", "app.yaml", "features: \"http3=true,\"\n", `empty item in "http3=true," for section "features"`, "", `, line 1, column 11`},
		{"string without key", "app.yaml", "features: \"=true\"\n", `empty key in key-value pair "=true" for section "features"`, "", `, line 1, column 11`},
		{"empty key", "app.json", `{"features": {"": "true"}}`, `invalid string key for section "features"`, "key is empty", `, line 1, column 15`},
		{"list empty item", "app.json", `{"features": ["http3=true", ""]}`, `invalid key-value pair for section "features"`, "item 2 is empty", `, line 1, column 29`},
	}

	runCollectionFeatureConfigRows[collectionFeaturesTaggedCLI](t, "with a flag tag", configRows)
	runCollectionFeatureConfigRows[collectionFeaturesPlainCLI](t, "without a flag tag", configRows)
}

type collectionFeatureConfigRow struct {
	name    string
	file    string
	content string
	message string
	note    string
	origin  string
}

func runCollectionFeatureConfigRows[T any](t *testing.T, label string, rows []collectionFeatureConfigRow) {
	t.Helper()

	for _, row := range rows {
		t.Run("config "+row.name+" "+label, func(t *testing.T) {
			t.Parallel()

			path := writeConfigFixture(t, row.file, []byte(row.content))
			app := conga.New[T]().
				Name("app").
				EnableFeatures().
				RegisterDecoder(".yaml", yaml.Decode).
				RegisterDecoder(".json", json.Decode).
				ConfigOptions(conga.ConfigExplicit(path)).
				Args(nil)

			err := app.Run()

			assert.EqualError(t, err, row.message)
			assertx.NotErrorAs[*conga.UsageError](t, err)
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, []string{`config key "features" in config file "` + path + `"` + row.origin}, errlines.Origins(err))
			assert.Equal(t, row.note, errlines.Note(err))
		})
	}
}

func TestCollectionEmptyValue_Features_Sequential(t *testing.T) {
	t.Run("environment with a flag tag", func(t *testing.T) {
		t.Setenv("COLL_FEATURES", "http3=true,")

		app := conga.New[collectionFeaturesTaggedCLI]().EnableFeatures().Args(nil)

		err := app.Run()

		assertCollectionExit1(t, err, `empty item in "http3=true," for flag --feature-gates`, "environment variable COLL_FEATURES")

		t.Setenv("COLL_FEATURES", "=true")

		secondApp := conga.New[collectionFeaturesTaggedCLI]().EnableFeatures().Args(nil)

		err = secondApp.Run()

		assertCollectionExit1(t, err, `empty key in key-value pair "=true" for flag --feature-gates`, "environment variable COLL_FEATURES")
	})

	t.Run("environment without a flag tag has no subject", func(t *testing.T) {
		t.Setenv("COLL_FEATURES", "=true")

		app := conga.New[collectionFeaturesPlainCLI]().EnableFeatures().Args(nil)

		err := app.Run()

		assertCollectionExit1(t, err, `empty key in key-value pair "=true"`, "environment variable COLL_FEATURES")
	})
}
