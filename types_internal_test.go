package conga

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/container"
	"github.com/conga-sh/conga/internal/errlines"
)

func TestClassifyContainer(t *testing.T) {
	t.Parallel()

	var target resolverCLI

	assertClassifiedAs(t, target, "OptionalFlag", container.KindFlag, false)
	assertClassifiedAs(t, target, "RequiredFlag", container.KindFlag, true)
	assertClassifiedAs(t, target, "OptionalArg", container.KindArg, false)
	assertClassifiedAs(t, target, "RequiredArg", container.KindArg, true)
	assertClassifiedAs(t, target, "Config", container.KindConfigFile, false)
	assertClassifiedAs(t, target, "Count", container.KindCounter, false)
	assertClassifiedAs(t, target, "Subcommand", container.KindCommand, false)
	assertClassifiedAs(t, target, "Dash", container.KindDashArgs, false)
	assertClassifiedAs(t, target, "Raw", container.KindRawArgs, false)
	assertClassifiedAs(t, target, "HelpCmd", container.KindHelpCommand, false)
	assertClassifiedAs(t, target, "VersionCmd", container.KindVersionCommand, false)
	assertClassifiedAs(t, target, "Completion", container.KindCompletionCommand, false)

	assert.Equal(t, container.Classification{}, classifyContainer(&target.Plain))
}

func TestClassifyContainerCommandTarget(t *testing.T) {
	t.Parallel()

	var target resolverCLI

	assert.Equal(t, any(&target.Subcommand.value), classifyContainer(&target.Subcommand).Target)
	assert.Equal(t, any(&target.HelpCmd), classifyContainer(&target.HelpCmd).Target)
	assert.Equal(t, any(&target.VersionCmd), classifyContainer(&target.VersionCmd).Target)
	assert.Equal(t, any(&target.Completion), classifyContainer(&target.Completion).Target)
}

func TestPathKindError(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		path     string
		kind     pathKind
		expected string
	}{
		{name: "expect file", path: "/tmp", kind: pathKindExpectFile, expected: `"/tmp" is a directory, but a file was expected`},
		{name: "expect directory", path: "/tmp/data.txt", kind: pathKindExpectDir, expected: `"/tmp/data.txt" is a file, but a directory was expected`},
		{name: "expect executable file", path: "/tmp", kind: pathKindExpectExecutableFile, expected: `"/tmp" is a directory, but an executable file was expected`},
		{name: "expect symlink", path: "/tmp/data.txt", kind: pathKindExpectSymlink, expected: `"/tmp/data.txt" is not a symbolic link`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := &pathKindError{path: testCase.path, kind: testCase.kind}

			assert.Equal(t, testCase.expected, err.Error())
			assert.Equal(t, nil, errors.Unwrap(err))
			assert.Equal(t, nil, errors.Unwrap(err))
		})
	}
}

func TestPathKindErrorUnknownKind(t *testing.T) {
	t.Parallel()

	err := &pathKindError{path: "/tmp", kind: pathKind(255)}

	assert.Equal(t, `invalid path "/tmp"`, err.Error())
}

func TestExecutableError(t *testing.T) {
	t.Parallel()

	err := &executableError{path: "/opt/bin/tool"}

	assert.Equal(t, `"/opt/bin/tool" is not executable`, err.Error())
	assert.Equal(t, nil, errors.Unwrap(err))
}

func TestByteSizeError(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		err      *byteSizeError
		expected string
		cause    error
	}{
		{name: "empty", err: &byteSizeError{kind: byteSizeErrorEmpty}, expected: "empty byte size"},
		{name: "invalid", err: &byteSizeError{raw: "10G", kind: byteSizeErrorInvalid}, expected: `invalid byte size "10G"`},
		{name: "invalid number", err: &byteSizeError{raw: "1.2.3", kind: byteSizeErrorInvalidNumber}, expected: `invalid byte size number "1.2.3"`},
		{name: "leading zero bare count", err: &byteSizeError{raw: "0755", kind: byteSizeErrorLeadingZero}, expected: "invalid byte size \"0755\"\n  note: a leading zero is only valid as part of a base prefix (0b, 0o, 0x)"},
		{name: "leading zero unit", err: &byteSizeError{raw: "010MB", unit: "MB", kind: byteSizeErrorLeadingZero}, expected: "invalid byte size \"010MB\"\n  note: a leading zero is not allowed"},
		{name: "base prefix with unit", err: &byteSizeError{raw: "0x10MB", kind: byteSizeErrorBasePrefix}, expected: "invalid byte size \"0x10MB\"\n  note: a base prefix (0b, 0o, 0x) is only valid for a byte count without a unit"},
		{name: "inexact fraction", err: &byteSizeError{raw: "0.5B", kind: byteSizeErrorInexactFraction}, expected: `byte size "0.5B" is not a whole number of bytes`},
		{name: "out of range", err: &byteSizeError{raw: "10000PB", kind: byteSizeErrorOutOfRange}, expected: "byte size \"10000PB\" is out of range\n  note: max 9223372036854775807B (under 8EiB)", cause: strconv.ErrRange},
		{name: "out of range decimal units", err: &byteSizeError{raw: "10000PB", decimal: true, kind: byteSizeErrorOutOfRange}, expected: "byte size \"10000PB\" is out of range\n  note: max 9223372036854775807B (~9.22EB)", cause: strconv.ErrRange},
		{name: "unknown unit", err: &byteSizeError{raw: "10ZB", unit: "ZB", accepted: "B, KiB", kind: byteSizeErrorUnknownUnit}, expected: "unknown byte size unit \"ZB\" in \"10ZB\"\n  note: accepted units: B, KiB"},
		{name: "ambiguous unit", err: &byteSizeError{raw: "5KB", unit: "KB", kind: byteSizeErrorAmbiguousUnit}, expected: "ambiguous byte size unit \"KB\" in \"5KB\"\n  hint: use kB (1000) or KiB (1024)"},
		{name: "unknown kind", err: &byteSizeError{raw: "10", kind: byteSizeErrorKind(255)}, expected: `invalid byte size "10"`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.expected, errlines.Plain([]error{testCase.err}))
			assert.Equal(t, testCase.cause, errors.Unwrap(testCase.err))
		})
	}
}

func TestByteSizeError_BareCountOverflowUnwrapsToErrRange(t *testing.T) {
	t.Parallel()

	var size ByteSize

	err := size.UnmarshalText([]byte("99999999999999999999"))

	assert.Error(t, err)
	assert.Equal(t, `byte size "99999999999999999999" is out of range`, err.Error())
	assert.Equal(t, "max 9223372036854775807B (under 8EiB)", errlines.Note(err))
	assert.IsError(t, err, strconv.ErrRange)
}

// TestByteSizeStringIECFormatting pins the canonical IEC integer model for values
// with the unset render family (the zero value and internal constructions).
func TestByteSizeStringIECFormatting(t *testing.T) {
	t.Parallel()

	formatCases := []struct {
		name     string
		bytes    int64
		expected string
	}{
		{name: "zero bytes", bytes: 0, expected: "0B"},
		{name: "sub-kibibyte bytes", bytes: 512, expected: "512B"},
		{name: "kibibyte boundary", bytes: 1024, expected: "1KiB"},
		{name: "fractional kibibytes", bytes: 1536, expected: "1536B"},
		{name: "mebibyte boundary", bytes: 1024 * 1024, expected: "1MiB"},
		{name: "512 mebibytes", bytes: 512 * 1024 * 1024, expected: "512MiB"},
		{name: "gibibyte boundary", bytes: 1024 * 1024 * 1024, expected: "1GiB"},
		{name: "2 gibibytes", bytes: 2 * 1024 * 1024 * 1024, expected: "2GiB"},
		{name: "tebibyte boundary", bytes: 1024 * 1024 * 1024 * 1024, expected: "1TiB"},
		{name: "pebibyte boundary", bytes: 1024 * 1024 * 1024 * 1024 * 1024, expected: "1PiB"},
		{name: "indivisible remainder", bytes: 1048577, expected: "1048577B"},
		{name: "boundary minus one", bytes: 1048575, expected: "1048575B"},
	}

	for _, formatCase := range formatCases {
		t.Run(formatCase.name, func(t *testing.T) {
			t.Parallel()

			byteSize := ByteSize{bytes: formatCase.bytes}

			assert.Equal(t, formatCase.expected, byteSize.String())
		})
	}
}

// TestByteSizeMarshalTextRoundTrip verifies MarshalText/UnmarshalText preserve the
// exact byte count for values with the unset render family.
func TestByteSizeMarshalTextRoundTrip(t *testing.T) {
	t.Parallel()

	for _, value := range []int64{0, 1, 1023, 1024, 1536, 1048576, 1048577, 536870912, 1500000000, 1 << 40} {
		byteSize := ByteSize{bytes: value}

		text, err := byteSize.MarshalText()
		assert.NoError(t, err)

		var reparsed ByteSize
		assert.NoError(t, reparsed.UnmarshalText(text))
		assert.Equal(t, value, reparsed.Bytes())
	}
}

// resolverDummyCmd is the inner command struct for classifier tests.
type resolverDummyCmd struct{}

// resolverCLI declares every public container type to pin the classifier mapping.
type resolverCLI struct {
	OptionalFlag OptionalFlag[string]
	RequiredFlag RequiredFlag[int]
	OptionalArg  OptionalArg[string]
	RequiredArg  RequiredArg[bool]
	Config       ConfigFile
	Count        Counter
	Subcommand   Command[resolverDummyCmd]
	Dash         DashArgs
	Raw          RawArgs
	HelpCmd      HelpCommand
	VersionCmd   VersionCommand
	Completion   CompletionCommand
	Plain        string
}

// assertClassifiedAs classifies a field address through the engine classifier
// and asserts the resulting kind and required flag.
func assertClassifiedAs(t *testing.T, target resolverCLI, fieldName string, expectedKind container.Kind, expectedRequired bool) {
	t.Helper()

	fieldValue := reflect.ValueOf(&target).Elem().FieldByName(fieldName)

	classification := classifyContainer(fieldValue.Addr().Interface())

	assert.Equal(t, expectedKind, classification.Kind, "%s must classify as %v", fieldName, expectedKind)
	assert.Equal(t, expectedRequired, classification.Required, "%s required flag", fieldName)
}

// TestByteSizeUnknownUnitAcceptedUnits pins the accepted-unit list of the
// unknown-unit error for every units tag value: the binary and decimal
// families narrow it, and both (or no tag) lists every unit.
func TestByteSizeUnknownUnitAcceptedUnits(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		tags     FieldTags
		expected string
	}{
		{name: "no units tag", tags: nil, expected: "unknown byte size unit \"G\" in \"10G\"\n  note: accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB"},
		{name: "units both", tags: FieldTags{"units": "both"}, expected: "unknown byte size unit \"G\" in \"10G\"\n  note: accepted units: B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB"},
		{name: "units binary", tags: FieldTags{"units": "binary"}, expected: "unknown byte size unit \"G\" in \"10G\"\n  note: accepted units: B, KiB, MiB, GiB, TiB, PiB, EiB"},
		{name: "units decimal", tags: FieldTags{"units": "decimal"}, expected: "unknown byte size unit \"G\" in \"10G\"\n  note: accepted units: B, kB, MB, GB, TB, PB, EB"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var size ByteSize

			err := size.UnmarshalTextWithContext([]byte("10G"), DecodeContext{Tags: testCase.tags})

			assert.Equal(t, nil, errors.Unwrap(err))
			assert.Equal(t, testCase.expected, errlines.Plain([]error{err}))
			assert.Equal(t, int64(0), size.Bytes())
		})
	}
}
