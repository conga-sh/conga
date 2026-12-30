package conga_test

import (
	"context"
	"encoding"
	"encoding/json/v2"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/container"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/predict"
)

func TestGenericContainers(t *testing.T) {
	t.Parallel()

	t.Run("OptionalFlag[int] uninitialized default state", func(t *testing.T) {
		t.Parallel()

		var intFlag conga.OptionalFlag[int]

		assert.False(t, intFlag.IsSet())
		assert.Equal(t, 8080, intFlag.GetOr(8080))
	})

	t.Run("OptionalFlag[int] set value and source detail", func(t *testing.T) {
		t.Parallel()

		var intFlag conga.OptionalFlag[int]

		conga.OptionalFlagContainer(&intFlag).SetValue(9000, conga.SourceCLI, "--port")

		assert.True(t, intFlag.IsSet())
		assert.Equal(t, 9000, intFlag.Get())
		assert.Equal(t, conga.SourceCLI, intFlag.Source())
		assert.Equal(t, "--port", intFlag.SourceDetail())
	})

	t.Run("RequiredFlag[string] set value and source", func(t *testing.T) {
		t.Parallel()

		var requiredFlag conga.RequiredFlag[string]

		conga.RequiredFlagContainer(&requiredFlag).SetValue("admin", conga.SourceEnv, "ROLE")

		assert.Equal(t, "admin", requiredFlag.Get())
		assert.Equal(t, conga.SourceEnv, requiredFlag.Source())
	})

	t.Run("RequiredArg[string] set value", func(t *testing.T) {
		t.Parallel()

		var stringArg conga.RequiredArg[string]

		conga.RequiredArgContainer(&stringArg).SetValue("source.txt", conga.SourceCLI, "")

		assert.Equal(t, "source.txt", stringArg.Get())
	})

	t.Run("OptionalArg[string]", func(t *testing.T) {
		t.Parallel()

		var optionalArg conga.OptionalArg[string]

		assert.Equal(t, "default.txt", optionalArg.GetOr("default.txt"))
	})

	t.Run("DashArgs uninitialized", func(t *testing.T) {
		t.Parallel()

		var dashArgs conga.DashArgs

		assert.False(t, dashArgs.IsSet())
		assert.Equal(t, 0, dashArgs.Len())
	})

	t.Run("DashArgs set", func(t *testing.T) {
		t.Parallel()

		var dashArgs conga.DashArgs

		conga.DashArgsContainer(&dashArgs).SetArgs([]string{"-v", "-run", "TestFoo"})

		assert.True(t, dashArgs.IsSet())
		assert.Equal(t, 3, dashArgs.Len())
		assert.Equal(t, "-v -run TestFoo", dashArgs.String())
	})

	t.Run("Counter uninitialized", func(t *testing.T) {
		t.Parallel()

		var counter conga.Counter

		assert.False(t, counter.IsSet())
		assert.Equal(t, 0, counter.Get())
		assert.Equal(t, 5, counter.GetOr(5))
	})

	t.Run("Counter set", func(t *testing.T) {
		t.Parallel()

		var counter conga.Counter

		conga.CounterContainer(&counter).SetValue(3, conga.SourceCLI, "-vvv")

		assert.True(t, counter.IsSet())
		assert.Equal(t, 3, counter.Get())
		assert.Equal(t, conga.SourceCLI, counter.Source())
		assert.Equal(t, "-vvv", counter.SourceDetail())
		assert.Equal(t, "3", counter.String())
	})

	t.Run("OptionalFlag[map[string]string] uninitialized", func(t *testing.T) {
		t.Parallel()

		var mapContainer conga.OptionalFlag[map[string]string]

		assert.False(t, mapContainer.IsSet())
		assert.Equal(t, map[string]string(nil), mapContainer.Get())
		assert.Equal(t, map[string]string{"default": "1"}, mapContainer.GetOr(map[string]string{"default": "1"}))
	})

	t.Run("OptionalFlag[map[string]string] set", func(t *testing.T) {
		t.Parallel()

		var mapContainer conga.OptionalFlag[map[string]string]

		conga.OptionalFlagContainer(&mapContainer).SetValue(map[string]string{"env": "prod", "tier": "backend"}, conga.SourceCLI, "--tag")

		assert.True(t, mapContainer.IsSet())
		assertx.Len(t, mapContainer.Get(), 2)
		assert.Equal(t, "prod", mapContainer.Get()["env"])
		assert.Equal(t, "backend", mapContainer.Get()["tier"])
		assert.Equal(t, conga.SourceCLI, mapContainer.Source())
		assert.Equal(t, "--tag", mapContainer.SourceDetail())
	})

	t.Run("RawArgs uninitialized", func(t *testing.T) {
		t.Parallel()

		var rawArgs conga.RawArgs

		assert.False(t, rawArgs.IsSet())
		assert.Equal(t, 0, rawArgs.Len())
	})

	t.Run("RawArgs set", func(t *testing.T) {
		t.Parallel()

		var rawArgs conga.RawArgs

		conga.RawArgsContainer(&rawArgs).SetArgs([]string{"ls", "-la", "/tmp"})

		assert.True(t, rawArgs.IsSet())
		assert.Equal(t, 3, rawArgs.Len())
		assert.Equal(t, "ls -la /tmp", rawArgs.String())
	})

	t.Run("Container nil safety", func(t *testing.T) {
		t.Parallel()

		var (
			nilOptFlag  *conga.OptionalFlag[string]
			nilReqFlag  *conga.RequiredFlag[int]
			nilOptArg   *conga.OptionalArg[bool]
			nilReqArg   *conga.RequiredArg[float64]
			nilCfgFile  *conga.ConfigFile
			nilCounter  *conga.Counter
			nilDashArgs *conga.DashArgs
			nilRawArgs  *conga.RawArgs
		)

		assert.Equal(t, "", nilOptFlag.String())
		assert.Equal(t, "", nilReqFlag.String())
		assert.Equal(t, "", nilOptArg.String())
		assert.Equal(t, "", nilReqArg.String())
		assert.Equal(t, "", nilCfgFile.String())
		assert.Equal(t, "0", nilCounter.String())
		assert.Equal(t, "", nilDashArgs.String())
		assert.Equal(t, "", nilRawArgs.String())
	})
}

type dummyCmd struct {
	executed bool
}

func (d *dummyCmd) Run(ctx context.Context) error {
	d.executed = true

	return nil
}

func TestCommandContainer(t *testing.T) {
	t.Parallel()

	var cmd conga.Command[dummyCmd]

	assert.False(t, cmd.IsSelected())

	cmdContainer := conga.CommandContainer(&cmd)
	cmdContainer.MarkSelected()

	assert.True(t, cmd.IsSelected())
	assert.Equal(t, any(cmd.Get()), cmdContainer.InnerValue())
}

func TestDomainTypes(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	err := os.WriteFile(testFile, []byte("hello"), 0644)
	assert.NoError(t, err)

	t.Run("File with existing tag", func(t *testing.T) {
		t.Parallel()

		t.Run("valid file", func(t *testing.T) {
			t.Parallel()

			var file conga.File

			decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"existing": "true"}}

			assert.NoError(t, file.UnmarshalTextWithContext([]byte(testFile), decodeContext))

			err := file.Validate(t.Context())

			assert.NoError(t, err)
			assert.Equal(t, testFile, file.String())
		})

		t.Run("nonexistent file", func(t *testing.T) {
			t.Parallel()

			missingPath := filepath.Join(tmpDir, "nonexistent.txt")

			var file conga.File

			decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"existing": "true"}}

			assert.NoError(t, file.UnmarshalTextWithContext([]byte(missingPath), decodeContext))

			err := file.Validate(t.Context())

			assert.Error(t, err)
			assert.IsError(t, err, fs.ErrNotExist)
		})

		t.Run("directory rejected", func(t *testing.T) {
			t.Parallel()

			var file conga.File

			decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"existing": "true"}}

			assert.NoError(t, file.UnmarshalTextWithContext([]byte(tmpDir), decodeContext))

			err := file.Validate(t.Context())

			assert.Error(t, err)
			assert.Equal(t, `"`+tmpDir+`" is a directory, but a file was expected`, err.Error())
		})

		t.Run("existing tag absent skips stat", func(t *testing.T) {
			t.Parallel()

			missingPath := filepath.Join(tmpDir, "nonexistent.txt")

			var file conga.File

			decodeContext := conga.DecodeContext{}

			assert.NoError(t, file.UnmarshalTextWithContext([]byte(missingPath), decodeContext))

			err := file.Validate(t.Context())

			assert.NoError(t, err)
		})

		t.Run("dash without capability tag rejected", func(t *testing.T) {
			t.Parallel()

			var file conga.File

			decodeContext := conga.DecodeContext{}

			assert.NoError(t, file.UnmarshalTextWithContext([]byte("-"), decodeContext))

			err := file.Validate(t.Context())

			assert.Error(t, err)
			assert.Equal(t, `"-" is not allowed`, err.Error())
		})

		t.Run("dash accepted with stdin tag", func(t *testing.T) {
			t.Parallel()

			var file conga.File

			decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"stdin": "true", "existing": "true"}}

			assert.NoError(t, file.UnmarshalTextWithContext([]byte("-"), decodeContext))

			err := file.Validate(t.Context())

			assert.NoError(t, err)
		})
	})

	t.Run("Dir with existing tag", func(t *testing.T) {
		t.Parallel()

		t.Run("valid directory", func(t *testing.T) {
			t.Parallel()

			var dir conga.Dir

			decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"existing": "true"}}

			assert.NoError(t, dir.UnmarshalTextWithContext([]byte(tmpDir), decodeContext))

			err := dir.Validate(t.Context())

			assert.NoError(t, err)
		})

		t.Run("regular file rejected", func(t *testing.T) {
			t.Parallel()

			var dir conga.Dir

			decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"existing": "true"}}

			assert.NoError(t, dir.UnmarshalTextWithContext([]byte(testFile), decodeContext))

			err := dir.Validate(t.Context())

			assert.Error(t, err)
			assert.Equal(t, `"`+testFile+`" is a file, but a directory was expected`, err.Error())
		})

		t.Run("existing tag absent skips stat", func(t *testing.T) {
			t.Parallel()

			var dir conga.Dir

			decodeContext := conga.DecodeContext{}

			assert.NoError(t, dir.UnmarshalTextWithContext([]byte("/tmp/nonexistent-dir"), decodeContext))

			err := dir.Validate(t.Context())

			assert.NoError(t, err)
		})
	})

	t.Run("File", func(t *testing.T) {
		t.Parallel()

		var file conga.File

		err := file.UnmarshalText([]byte("/tmp/nonexistent-file.txt"))

		assert.NoError(t, err)
		assert.Equal(t, filepath.FromSlash("/tmp/nonexistent-file.txt"), file.String())

		var _ conga.TagAwarePredictable = &file

		assert.NotZero(t, file.Predict(nil))
	})

	t.Run("Dir", func(t *testing.T) {
		t.Parallel()

		var dir conga.Dir

		err := dir.UnmarshalText([]byte("/tmp/nonexistent-dir"))

		assert.NoError(t, err)
		assert.Equal(t, filepath.FromSlash("/tmp/nonexistent-dir"), dir.String())

		var _ conga.Predictable = &dir

		assert.NotZero(t, dir.Predict())
	})

	t.Run("TagSpecProvider interface conformance", func(t *testing.T) {
		t.Parallel()

		var (
			file conga.File
			dir  conga.Dir

			_ conga.TagSpecProvider = &file
			_ conga.TagSpecProvider = &dir
		)

		fileSpecs := file.TagSpecs()

		// Validate hooks are function values and cannot be compared
		// structurally; the glob hook's behavior is asserted in
		// TestFileGlobPredict.
		for index := range fileSpecs {
			fileSpecs[index].Validate = nil
		}

		assert.Equal(t, []conga.TagSpec{
			{Name: "existing", Kind: conga.TagKindBool, Excludes: []string{"stdout", "executable", "symlink"}},
			{Name: "stdin", Kind: conga.TagKindBool, Excludes: []string{"stdout", "executable", "symlink"}},
			{Name: "stdout", Kind: conga.TagKindBool, Excludes: []string{"stdin", "existing", "executable", "symlink"}},
			{Name: "executable", Kind: conga.TagKindBool, Excludes: []string{"existing", "stdin", "stdout", "symlink", "glob"}},
			{Name: "symlink", Kind: conga.TagKindBool, Excludes: []string{"existing", "stdin", "stdout", "executable", "glob"}},
			{Name: "glob", Kind: conga.TagKindString, Excludes: []string{"executable", "symlink"}},
		}, fileSpecs)

		assert.Equal(t, []conga.TagSpec{{Name: "existing", Kind: conga.TagKindBool}}, dir.TagSpecs())
	})

	t.Run("zero value on domain types", func(t *testing.T) {
		t.Parallel()

		var (
			zeroFile     conga.File
			zeroDir      conga.Dir
			zeroByteSize conga.ByteSize
			zeroContent  conga.FileContent
		)

		assert.Equal(t, "", zeroFile.String())
		assert.Equal(t, "", zeroDir.String())
		assert.Equal(t, "0B", zeroByteSize.String())
		assert.Equal(t, int64(0), zeroByteSize.Bytes())
		assert.Equal(t, "", zeroContent.String())
	})

	t.Run("File with executable tag unmarshal stores paths without probing", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		binPath := filepath.Join(tmpDir, "myexec")
		assert.NoError(t, os.WriteFile(binPath, []byte("#!/bin/sh\n"), 0755))

		decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"executable": "true"}}

		var exec conga.File

		err := exec.UnmarshalTextWithContext([]byte(binPath), decodeContext)

		assert.NoError(t, err)
		assert.Equal(t, binPath, exec.String())

		nonExistentPath := filepath.Join(tmpDir, "does-not-exist")

		var nonExistent conga.File

		err = nonExistent.UnmarshalTextWithContext([]byte(nonExistentPath), decodeContext)

		assert.NoError(t, err)
		assert.Equal(t, nonExistentPath, nonExistent.String())
	})

	t.Run("File with executable tag validate existing regular file", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		binPath := filepath.Join(tmpDir, "myexec")
		assert.NoError(t, os.WriteFile(binPath, []byte("#!/bin/sh\n"), 0755))

		decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"executable": "true"}}

		var exec conga.File

		assert.NoError(t, exec.UnmarshalTextWithContext([]byte(binPath), decodeContext))

		err := exec.Validate(t.Context())

		assert.NoError(t, err)
	})

	t.Run("File with executable tag validate missing path", func(t *testing.T) {
		t.Parallel()

		missingPath := filepath.Join(t.TempDir(), "does-not-exist")

		decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"executable": "true"}}

		var exec conga.File

		assert.NoError(t, exec.UnmarshalTextWithContext([]byte(missingPath), decodeContext))

		err := exec.Validate(t.Context())

		assert.Error(t, err)
		assert.IsError(t, err, fs.ErrNotExist)
	})

	t.Run("File with executable tag validate directory rejected", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()

		decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"executable": "true"}}

		var exec conga.File

		assert.NoError(t, exec.UnmarshalTextWithContext([]byte(tmpDir), decodeContext))

		err := exec.Validate(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `"`+tmpDir+`" is a directory, but an executable file was expected`, err.Error())
	})

	t.Run("File with symlink tag unmarshal stores expanded paths without probing", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		regularPath := filepath.Join(tmpDir, "regular.txt")
		assert.NoError(t, os.WriteFile(regularPath, []byte("data"), 0600))

		decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"symlink": "true"}}

		var symlink conga.File

		err := symlink.UnmarshalTextWithContext([]byte(regularPath), decodeContext)

		assert.NoError(t, err)
		assert.Equal(t, regularPath, symlink.String())
	})

	t.Run("File with symlink tag validate symbolic link accepted", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		target := filepath.Join(tmpDir, "target.txt")
		assert.NoError(t, os.WriteFile(target, []byte("data"), 0600))

		symlinkPath := filepath.Join(tmpDir, "link.txt")
		if err := os.Symlink(target, symlinkPath); err != nil {
			t.Skip("symlinks not supported")
		}

		decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"symlink": "true"}}

		var symlink conga.File

		assert.NoError(t, symlink.UnmarshalTextWithContext([]byte(symlinkPath), decodeContext))

		err := symlink.Validate(t.Context())

		assert.NoError(t, err)
	})

	t.Run("File with symlink tag validate non-symlink rejected", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		target := filepath.Join(tmpDir, "target.txt")
		assert.NoError(t, os.WriteFile(target, []byte("data"), 0600))

		decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"symlink": "true"}}

		var symlink conga.File

		assert.NoError(t, symlink.UnmarshalTextWithContext([]byte(target), decodeContext))

		err := symlink.Validate(t.Context())

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `"`+target+`" is not a symbolic link`, err.Error())
	})

	t.Run("ByteSize table-driven test cases", func(t *testing.T) {
		t.Parallel()

		const acceptedUnits = "B, kB, MB, GB, TB, PB, EB, KiB, MiB, GiB, TiB, PiB, EiB"

		testCases := []struct {
			name         string
			input        string
			expected     int64
			errorMessage string
		}{
			{name: "pure integer without unit", input: "1024", expected: 1024},
			{name: "zero integer", input: "0", expected: 0},
			{name: "exact bytes B unit", input: "500B", expected: 500},
			{name: "SI kilobytes lowercase k", input: "1kB", expected: 1000},
			{name: "SI kilobytes uppercase K rejected as ambiguous", input: "2KB", errorMessage: `ambiguous byte size unit "KB" in "2KB"` + "\n  hint: use kB (1000) or KiB (1024)"},
			{name: "IEC kibibytes", input: "1KiB", expected: 1024},
			{name: "SI megabytes", input: "10MB", expected: 10 * 1000 * 1000},
			{name: "IEC mebibytes", input: "1MiB", expected: 1024 * 1024},
			{name: "SI gigabytes", input: "2GB", expected: 2 * 1000 * 1000 * 1000},
			{name: "IEC gibibytes", input: "1GiB", expected: 1024 * 1024 * 1024},
			{name: "SI terabytes", input: "1TB", expected: 1000 * 1000 * 1000 * 1000},
			{name: "IEC tebibytes", input: "1TiB", expected: 1024 * 1024 * 1024 * 1024},
			{name: "SI petabytes", input: "1PB", expected: 1000 * 1000 * 1000 * 1000 * 1000},
			{name: "IEC pebibytes", input: "1PiB", expected: 1024 * 1024 * 1024 * 1024 * 1024},
			{name: "SI exabytes", input: "1EB", expected: 1000 * 1000 * 1000 * 1000 * 1000 * 1000},
			{name: "IEC exbibytes", input: "1EiB", expected: 1024 * 1024 * 1024 * 1024 * 1024 * 1024},
			{name: "largest IEC exbibytes that fit", input: "7EiB", expected: 7 * 1024 * 1024 * 1024 * 1024 * 1024 * 1024},
			{name: "largest SI exabytes that fit", input: "9EB", expected: 9 * 1000 * 1000 * 1000 * 1000 * 1000 * 1000},
			{name: "largest exact byte count", input: "9223372036854775807", expected: math.MaxInt64},
			{name: "exact byte count past int64 is out of range", input: "9223372036854775808", errorMessage: `byte size "9223372036854775808" is out of range` + "\n  note: max 9223372036854775807B (under 8EiB)"},
			{name: "valid number with overflowing unit is out of range", input: "10000PB", errorMessage: `byte size "10000PB" is out of range` + "\n  note: max 9223372036854775807B (under 8EiB)"},
			{name: "8EiB is one byte past the maximum", input: "8EiB", errorMessage: `byte size "8EiB" is out of range` + "\n  note: max 9223372036854775807B (under 8EiB)"},
			{name: "10EB is out of range", input: "10EB", errorMessage: `byte size "10EB" is out of range` + "\n  note: max 9223372036854775807B (under 8EiB)"},
			{name: "fractional SI megabytes", input: "1.5MB", expected: int64(1.5 * 1000 * 1000)},
			{name: "fractional IEC gibibytes", input: "0.5GiB", expected: int64(0.5 * 1024 * 1024 * 1024)},
			{name: "fractional trailing zeros resolve exactly", input: "1.500GB", expected: 1500 * 1000 * 1000},
			{name: "outer whitespace trimmed", input: "  256MiB  ", expected: 256 * 1024 * 1024},
			{name: "512 mebibytes", input: "512MiB", expected: 512 * 1024 * 1024},
			{name: "2 gibibytes", input: "2GiB", expected: 2 * 1024 * 1024 * 1024},
			{name: "empty input rejected", input: "", errorMessage: `empty byte size`},
			{name: "raw fractional integer rejected", input: "1.5", errorMessage: `invalid byte size number "1.5"`},
			{name: "leading dot without digits rejected", input: ".B", errorMessage: `invalid byte size ".B"`},
			{name: "leading dot fraction rejected", input: ".5MiB", errorMessage: `invalid byte size ".5MiB"`},
			{name: "trailing dot rejected", input: "1.", errorMessage: `invalid byte size number "1."`},
			{name: "multiple dots rejected", input: "1.2.3B", errorMessage: `invalid byte size number "1.2.3B"`},
			{name: "fractional byte below one rejected", input: "0.5B", errorMessage: `byte size "0.5B" is not a whole number of bytes`},
			{name: "fractional byte above one rejected", input: "1.5B", errorMessage: `byte size "1.5B" is not a whole number of bytes`},
			{name: "inexact binary fraction rejected", input: "0.1GiB", errorMessage: `byte size "0.1GiB" is not a whole number of bytes`},
			{name: "inexact decimal sub-byte fraction rejected", input: "0.0000001MB", errorMessage: `byte size "0.0000001MB" is not a whole number of bytes`},
			{name: "lowercase byte unit rejected", input: "500b", errorMessage: `unknown byte size unit "b" in "500b"` + "\n  note: accepted units: " + acceptedUnits},
			{name: "naked K prefix rejected", input: "4K", errorMessage: `unknown byte size unit "K" in "4K"` + "\n  note: accepted units: " + acceptedUnits},
			{name: "naked M prefix rejected", input: "10M", errorMessage: `unknown byte size unit "M" in "10M"` + "\n  note: accepted units: " + acceptedUnits},
			{name: "naked G prefix rejected", input: "1G", errorMessage: `unknown byte size unit "G" in "1G"` + "\n  note: accepted units: " + acceptedUnits},
			{name: "naked Gi prefix rejected", input: "10Gi", errorMessage: `unknown byte size unit "Gi" in "10Gi"` + "\n  note: accepted units: " + acceptedUnits},
			{name: "lowercase kib rejected", input: "100kib", errorMessage: `unknown byte size unit "kib" in "100kib"` + "\n  note: accepted units: " + acceptedUnits},
			{name: "uppercase MIB rejected", input: "512MIB", errorMessage: `unknown byte size unit "MIB" in "512MIB"` + "\n  note: accepted units: " + acceptedUnits},
			{name: "megabit casing rejected", input: "10Mb", errorMessage: `unknown byte size unit "Mb" in "10Mb"` + "\n  note: accepted units: " + acceptedUnits},
			{name: "lowercase megabyte rejected", input: "10mb", errorMessage: `unknown byte size unit "mb" in "10mb"` + "\n  note: accepted units: " + acceptedUnits},
			{name: "lowercase gigabyte rejected", input: "1gb", errorMessage: `unknown byte size unit "gb" in "1gb"` + "\n  note: accepted units: " + acceptedUnits},
			{name: "internal whitespace rejected", input: "256 MiB", errorMessage: `unknown byte size unit " MiB" in "256 MiB"` + "\n  note: accepted units: " + acceptedUnits},
			{name: "invalid number", input: "abcMB", errorMessage: `invalid byte size "abcMB"`},
			{name: "invalid unit", input: "100XYZ", errorMessage: `unknown byte size unit "XYZ" in "100XYZ"` + "\n  note: accepted units: " + acceptedUnits},
			{name: "negative value", input: "-5MB", errorMessage: `invalid byte size "-5MB"`},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				var byteSize conga.ByteSize

				err := byteSize.UnmarshalText([]byte(testCase.input))

				if testCase.errorMessage != "" {
					assertx.NotErrorAs[*conga.UsageError](t, err)
					assert.Equal(t, testCase.errorMessage, errlines.Plain([]error{err}))
					assert.Equal(t, int64(0), byteSize.Bytes())

					return
				}

				assert.NoError(t, err)
				assert.Equal(t, testCase.expected, byteSize.Bytes())
			})
		}
	})
}

// TestFileExecutableTagResolvesPathRelativeNames verifies that $PATH-relative
// names resolve to their absolute location at parse time for fields declaring
// the executable capability. It mutates process-wide PATH state via t.Setenv,
// so it does not run in parallel.
func TestFileExecutableTagResolvesPathRelativeNames(t *testing.T) {
	tmpDir := t.TempDir()

	toolName := "pathtool"
	if runtime.GOOS == "windows" {
		toolName = "pathtool.exe"
	}

	binPath := filepath.Join(tmpDir, toolName)
	assert.NoError(t, os.WriteFile(binPath, []byte("#!/bin/sh\n"), 0755))
	t.Setenv("PATH", tmpDir)

	decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"executable": "true"}}

	var exec conga.File

	err := exec.UnmarshalTextWithContext([]byte(toolName), decodeContext)

	assert.NoError(t, err)
	assert.Equal(t, binPath, exec.String())
}

// The executable tests below change the working directory or PATH, so they
// don't run in parallel.

func TestFileExecutableTagDotSlashResolvesInWorkingDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("execute-bit setup is Unix-specific")
	}

	workDir := t.TempDir()
	pathDir := t.TempDir()
	localTool := filepath.Join(workDir, "tool")
	assert.NoError(t, os.WriteFile(localTool, []byte("#!/bin/sh\n"), 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(pathDir, "tool"), []byte("#!/bin/sh\n"), 0o755))
	t.Setenv("PATH", pathDir)
	t.Chdir(workDir)

	decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"executable": "true"}}

	var tool conga.File

	err := tool.UnmarshalTextWithContext([]byte("./tool"), decodeContext)

	assert.NoError(t, err)
	assert.Equal(t, localTool, tool.String())
	assert.NoError(t, tool.Validate(t.Context()))
}

func TestFileExecutableTagDotSlashNotExecutableFailsValidation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("execute-bit check is not enforced on Windows")
	}

	workDir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(workDir, "noexec"), []byte("#!/bin/sh\n"), 0o644))
	t.Setenv("PATH", t.TempDir())
	t.Chdir(workDir)

	decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"executable": "true"}}

	var tool conga.File

	assert.NoError(t, tool.UnmarshalTextWithContext([]byte("./noexec"), decodeContext))

	err := tool.Validate(t.Context())

	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, `"./noexec" is not executable`, err.Error())
}

func TestFileExecutableTagSubdirectoryPathBecomesAbsolute(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)

	decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"executable": "true"}}

	var tool conga.File

	err := tool.UnmarshalTextWithContext([]byte("sub/tool"), decodeContext)

	assert.NoError(t, err)
	assert.Equal(t, filepath.Join(workDir, "sub", "tool"), tool.String())
}

func TestFileExecutableTagAbsolutePathUnchanged(t *testing.T) {
	t.Parallel()

	absolute := filepath.Join(t.TempDir(), "tool")
	decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"executable": "true"}}

	var tool conga.File

	err := tool.UnmarshalTextWithContext([]byte(absolute), decodeContext)

	assert.NoError(t, err)
	assert.Equal(t, absolute, tool.String())
}

func TestFileExecutableTagTildePathExpanded(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"executable": "true"}}

	var tool conga.File

	err := tool.UnmarshalTextWithContext([]byte("~/bin/tool"), decodeContext)

	assert.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "bin", "tool"), tool.String())
}

func TestFileExecutableTagRelativePathEntryResultIsAbsolute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("execute-bit setup is Unix-specific")
	}

	workDir := t.TempDir()
	assert.NoError(t, os.Mkdir(filepath.Join(workDir, "bin"), 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(workDir, "bin", "reltool"), []byte("#!/bin/sh\n"), 0o755))
	t.Chdir(workDir)
	t.Setenv("PATH", "bin")
	t.Setenv("GODEBUG", "execerrdot=0")

	decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"executable": "true"}}

	var tool conga.File

	err := tool.UnmarshalTextWithContext([]byte("reltool"), decodeContext)

	assert.NoError(t, err)
	assert.Equal(t, filepath.Join(workDir, "bin", "reltool"), tool.String())
}

func TestFileExecutableTagValidateNotExecutable(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("execute-bit check is not enforced on Windows")
	}

	progPath := filepath.Join(t.TempDir(), "prog")
	assert.NoError(t, os.WriteFile(progPath, []byte("#!/bin/sh\n"), 0o644))

	decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"executable": "true"}}

	var prog conga.File

	assert.NoError(t, prog.UnmarshalTextWithContext([]byte(progPath), decodeContext))

	err := prog.Validate(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `"`+progPath+`" is not executable`, err.Error())
	assertx.NotErrorAs[*conga.UsageError](t, err)
}

// TestDomainTypeHelp verifies that every built-in domain type contributes a
// default help description via Help(tags), and that File/Dir tailor the
// description to the field's declared tags.
func TestDomainTypeHelp(t *testing.T) {
	t.Parallel()

	var (
		file     conga.File
		dir      conga.Dir
		byteSize conga.ByteSize

		_ conga.TagAwareHelpProvider = &file
		_ conga.TagAwareHelpProvider = &dir
		_ conga.TagAwareHelpProvider = &byteSize
	)

	t.Run("static descriptions", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "Path to a file", file.Help(nil))
		assert.Equal(t, "Path to a directory", dir.Help(nil))
		assert.Equal(t, "Byte size (e.g., 10MiB, 1.5GB, 500KiB)", byteSize.Help(nil))
	})

	t.Run("File with executable and symlink tags", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "Path to an executable", file.Help(conga.FieldTags{"executable": "true"}))
		assert.Equal(t, "Path to a symbolic link", file.Help(conga.FieldTags{"symlink": "true"}))
	})

	t.Run("File composes from declared tags", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name     string
			tags     conga.FieldTags
			expected string
		}{
			{name: "no tags", tags: nil, expected: "Path to a file"},
			{name: "existing", tags: conga.FieldTags{"existing": "true"}, expected: "Path to an existing file"},
			{name: "stdin", tags: conga.FieldTags{"stdin": "true"}, expected: "Path to a file or '-' for stdin"},
			{name: "stdout", tags: conga.FieldTags{"stdout": "true"}, expected: "Path to a file or '-' for stdout"},
			{name: "existing and stdin", tags: conga.FieldTags{"existing": "true", "stdin": "true"}, expected: "Path to an existing file or '-' for stdin"},
			{name: "explicit false", tags: conga.FieldTags{"existing": "false"}, expected: "Path to a file"},
			{name: "stdin false", tags: conga.FieldTags{"stdin": "false"}, expected: "Path to a file"},
			{name: "stdout false", tags: conga.FieldTags{"stdout": "false"}, expected: "Path to a file"},
			{name: "glob", tags: conga.FieldTags{"glob": "Makefile,Dockerfile"}, expected: "Path to a file matching 'Makefile,Dockerfile'"},
			{name: "existing and glob", tags: conga.FieldTags{"existing": "true", "glob": "*.yaml"}, expected: "Path to an existing file matching '*.yaml'"},
			{name: "glob and stdin", tags: conga.FieldTags{"glob": "*.yaml", "stdin": "true"}, expected: "Path to a file matching '*.yaml' or '-' for stdin"},
			{name: "glob trims pattern elements", tags: conga.FieldTags{"glob": " *.yaml , Dockerfile "}, expected: "Path to a file matching '*.yaml,Dockerfile'"},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				assert.Equal(t, testCase.expected, file.Help(testCase.tags))
			})
		}
	})

	t.Run("Dir composes from declared tags", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "Path to a directory", dir.Help(nil))
		assert.Equal(t, "Path to an existing directory", dir.Help(conga.FieldTags{"existing": "true"}))
	})
}

func TestFileGlobPredict(t *testing.T) {
	t.Parallel()

	t.Run("glob tag filters predicted files by base name", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "Makefile"), []byte("all:"), 0o600))
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.go"), []byte("package main"), 0o600))
		assert.NoError(t, os.Mkdir(filepath.Join(tmpDir, "deploy"), 0o755))

		var file conga.File

		pred := file.Predict(conga.FieldTags{"glob": "Makefile,*.yaml"})
		result := pred.Invoke(predict.Context{Dir: tmpDir})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "Makefile")
		assert.SliceContains(t, values, "deploy/", "directories must be kept for traversal")
		assert.NotSliceContains(t, values, "app.go")
	})

	t.Run("absent glob tag predicts all files", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.go"), []byte("package main"), 0o600))

		var file conga.File

		pred := file.Predict(nil)
		result := pred.Invoke(predict.Context{Dir: tmpDir})

		values := slicex.Map(result.Items, func(item predict.Item) string { return item.Value })

		assert.SliceContains(t, values, "app.go")
	})

	t.Run("malformed glob value yields no file candidates", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "app.go"), []byte("package main"), 0o600))

		var file conga.File

		pred := file.Predict(conga.FieldTags{"glob": "["})
		result := pred.Invoke(predict.Context{Dir: tmpDir})

		assert.Zero(t, result.Items)
	})

	t.Run("glob hook rejects malformed pattern", func(t *testing.T) {
		t.Parallel()

		var file conga.File

		tagSpecs := file.TagSpecs()
		globSpecIndex := slices.IndexFunc(tagSpecs, func(tagSpec conga.TagSpec) bool {
			return tagSpec.Name == "glob"
		})

		assertx.GreaterOrEqual(t, globSpecIndex, 0)

		err := tagSpecs[globSpecIndex].Validate("[")

		assert.Error(t, err)
		assert.Equal(t, fmt.Sprintf(`glob pattern "[" is malformed: %s`, filepath.ErrBadPattern), err.Error())
		assert.IsError(t, err, filepath.ErrBadPattern)
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.NoError(t, tagSpecs[globSpecIndex].Validate("Makefile,*.yaml"))
	})
}

func TestContainerAccessors(t *testing.T) {
	t.Parallel()

	t.Run("OptionalFlag accessors", func(t *testing.T) {
		t.Parallel()

		var boolFlag conga.OptionalFlag[bool]

		assert.False(t, boolFlag.IsSet())
		assert.Equal(t, "false", boolFlag.String())

		conga.OptionalFlagContainer(&boolFlag).SetValue(true, conga.SourceCLI, "--verbose")

		assert.True(t, boolFlag.IsSet())
		assert.Equal(t, "true", boolFlag.String())

		var stringFlag conga.OptionalFlag[string]

		assert.False(t, stringFlag.IsSet())
		assert.Equal(t, "", stringFlag.String())

		conga.OptionalFlagContainer(&stringFlag).SetValue("hello", conga.SourceCLI, "--name")

		assert.True(t, stringFlag.IsSet())
		assert.Equal(t, "hello", stringFlag.String())
	})

	t.Run("RequiredFlag accessors", func(t *testing.T) {
		t.Parallel()

		var reqFlag conga.RequiredFlag[int]

		assert.False(t, reqFlag.IsSet())
		assert.Equal(t, "0", reqFlag.String())

		conga.RequiredFlagContainer(&reqFlag).SetValue(42, conga.SourceCLI, "--port")

		assert.True(t, reqFlag.IsSet())
		assert.True(t, reqFlag.Changed())
		assert.Equal(t, 42, reqFlag.Get())
		assert.Equal(t, conga.SourceCLI, reqFlag.Source())
		assert.Equal(t, "--port", reqFlag.SourceDetail())
		assert.Equal(t, "42", reqFlag.String())
	})

	t.Run("Arg accessors", func(t *testing.T) {
		t.Parallel()

		var arg conga.RequiredArg[string]

		assert.False(t, arg.IsSet())
		assert.Equal(t, "", arg.String())

		conga.RequiredArgContainer(&arg).SetValue("hello", conga.SourceCLI, "arg0")

		assert.True(t, arg.IsSet())
		assert.True(t, arg.Changed())
		assert.Equal(t, "hello", arg.Get())
		assert.Equal(t, conga.SourceCLI, arg.Source())
		assert.Equal(t, "arg0", arg.SourceDetail())
		assert.Equal(t, "hello", arg.String())
	})

	t.Run("OptionalArg accessors", func(t *testing.T) {
		t.Parallel()

		var optArg conga.OptionalArg[string]

		assert.False(t, optArg.IsSet())
		assert.Equal(t, "fallback", optArg.GetOr("fallback"))
		assert.Equal(t, "", optArg.String())

		conga.OptionalArgContainer(&optArg).SetValue("world", conga.SourceDefault, "")

		assert.True(t, optArg.IsSet())
		assert.False(t, optArg.Changed())
		assert.Equal(t, "world", optArg.Get())
		assert.Equal(t, "world", optArg.GetOr("fallback"))
		assert.Equal(t, conga.SourceDefault, optArg.Source())
		assert.Equal(t, "", optArg.SourceDetail())
		assert.Equal(t, "world", optArg.String())
	})

	t.Run("Counter accessors", func(t *testing.T) {
		t.Parallel()

		var counter conga.Counter

		assert.False(t, counter.IsSet())
		assert.Equal(t, 5, counter.GetOr(5))
		assert.Equal(t, "0", counter.String())

		conga.CounterContainer(&counter).SetValue(3, conga.SourceCLI, "-vvv")

		assert.True(t, counter.IsSet())
		assert.True(t, counter.Changed())
		assert.Equal(t, 3, counter.Get())
		assert.Equal(t, 3, counter.GetOr(5))
		assert.Equal(t, conga.SourceCLI, counter.Source())
		assert.Equal(t, "-vvv", counter.SourceDetail())
		assert.Equal(t, "3", counter.String())
	})

	t.Run("ConfigFile accessors", func(t *testing.T) {
		t.Parallel()

		var cfg conga.ConfigFile

		assert.False(t, cfg.IsSet())
		assert.Zero(t, cfg.Paths())
		assert.Equal(t, "", cfg.Path())
		assert.Equal(t, "", cfg.String())

		conga.ConfigFileContainer(&cfg).SetValue("custom.json", conga.SourceEnv, "CONFIG_FILE")

		assert.True(t, cfg.IsSet())
		assert.True(t, cfg.Changed())
		assert.Equal(t, "custom.json", cfg.Path())
		assert.Equal(t, []string{"custom.json"}, cfg.Paths())
		assert.Equal(t, conga.SourceEnv, cfg.Source())
		assert.Equal(t, "CONFIG_FILE", cfg.SourceDetail())
		assert.Equal(t, "custom.json", cfg.String())
	})

	t.Run("ConfigFile multi-value accessors", func(t *testing.T) {
		t.Parallel()

		var cfgs conga.ConfigFile

		assert.False(t, cfgs.IsSet())
		assert.Zero(t, cfgs.Paths())

		conga.ConfigFileContainer(&cfgs).SetValue([]string{"a.json", "b.json"}, conga.SourceCLI, "--config")

		assert.True(t, cfgs.IsSet())
		assert.True(t, cfgs.Changed())
		assert.Equal(t, "b.json", cfgs.Path())
		assert.Equal(t, []string{"a.json", "b.json"}, cfgs.Paths())
		assert.Equal(t, conga.SourceCLI, cfgs.Source())
		assert.Equal(t, "--config", cfgs.SourceDetail())
		assert.Equal(t, "a.json, b.json", cfgs.String())
	})

	t.Run("ConfigFile Paths returns a copy", func(t *testing.T) {
		t.Parallel()

		var cfg conga.ConfigFile

		conga.ConfigFileContainer(&cfg).SetValue([]string{"a.json", "b.json"}, conga.SourceCLI, "--config")

		paths := cfg.Paths()
		paths[0] = "mutated.json"

		assert.Equal(t, []string{"a.json", "b.json"}, cfg.Paths())
	})
}

func TestFileHelpers(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "readme.txt")
	err := os.WriteFile(testFile, []byte("hello world"), 0644)
	assert.NoError(t, err)

	var file conga.File
	assert.NoError(t, file.UnmarshalText([]byte(testFile)))

	t.Run("Reader", func(t *testing.T) {
		t.Parallel()

		reader, err := file.Reader()
		assert.NoError(t, err)

		defer func() { _ = reader.Close() }()

		data, err := io.ReadAll(reader)

		assert.NoError(t, err)
		assert.Equal(t, "hello world", string(data))
	})

	t.Run("Stat", func(t *testing.T) {
		t.Parallel()

		info, err := file.Stat()

		assert.NoError(t, err)
		assert.Equal(t, int64(len("hello world")), info.Size())
		assert.False(t, info.IsDir())
	})

	missingPath := filepath.Join(tmpDir, "missing.txt")

	var missingFile conga.File
	assert.NoError(t, missingFile.UnmarshalText([]byte(missingPath)))

	t.Run("Reader nonexistent", func(t *testing.T) {
		t.Parallel()

		_, wantErr := os.Open(missingPath)

		_, err := missingFile.Reader()

		assert.Error(t, err)
		assert.IsError(t, err, os.ErrNotExist)
		assert.Equal(t, wantErr.Error(), err.Error())

		pathErr := assertx.ErrorAs[*os.PathError](t, err)
		assert.Equal(t, "open", pathErr.Op)
		assert.Equal(t, missingPath, pathErr.Path)
	})

	t.Run("Stat nonexistent", func(t *testing.T) {
		t.Parallel()

		_, wantErr := os.Stat(missingPath)

		_, err := missingFile.Stat()

		assert.Error(t, err)
		assert.IsError(t, err, os.ErrNotExist)
		assert.Equal(t, wantErr.Error(), err.Error())

		pathErr := assertx.ErrorAs[*os.PathError](t, err)

		wantOp := "stat"
		if runtime.GOOS == "windows" {
			wantOp = "GetFileAttributesEx"
		}

		assert.Equal(t, wantOp, pathErr.Op)
		assert.Equal(t, missingPath, pathErr.Path)
	})
}

func TestFileContent(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "payload.txt")
	err := os.WriteFile(testFile, []byte("payload"), 0600)
	assert.NoError(t, err)

	var content conga.FileContent

	err = content.UnmarshalText([]byte(testFile))

	assert.NoError(t, err)
	assert.Equal(t, "payload", content.String())
	assert.Equal(t, []byte("payload"), content.Bytes())
	assert.NotZero(t, content.Predict())

	t.Run("help follows the stdin tag", func(t *testing.T) {
		t.Parallel()

		var untyped conga.FileContent

		assert.Equal(t, "Path to a file", untyped.Help(nil))
		assert.Equal(t, "Path to a file", untyped.Help(conga.FieldTags{"stdin": "false"}))
		assert.Equal(t, "Path to a file or '-' for stdin", untyped.Help(conga.FieldTags{"stdin": "true"}))
	})

	t.Run("dash without field tags", func(t *testing.T) {
		t.Parallel()

		var refused conga.FileContent

		err := refused.UnmarshalText([]byte("-"))

		assert.Error(t, err)
		assert.Equal(t, `"-" is not allowed`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, conga.FileContent(""), refused)
	})

	t.Run("nonexistent file", func(t *testing.T) {
		t.Parallel()

		missingPath := filepath.Join(tmpDir, "missing.txt")

		var missing conga.FileContent

		err := missing.UnmarshalText([]byte(missingPath))

		assert.Error(t, err)
		assert.IsError(t, err, os.ErrNotExist)
		assert.Equal(t, `file "`+missingPath+`" does not exist`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
	})

	t.Run("directory rejected", func(t *testing.T) {
		t.Parallel()

		var dir conga.FileContent

		err := dir.UnmarshalText([]byte(tmpDir))

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `"`+tmpDir+`" is a directory, but a file was expected`, err.Error())
	})
}

func TestFileContentSizeLimit(t *testing.T) {
	t.Parallel()

	largeFile := filepath.Join(t.TempDir(), "large.txt")
	file, err := os.Create(largeFile)
	assert.NoError(t, err)

	err = file.Truncate(16*1024*1024 + 1)
	assert.NoError(t, err)
	assert.NoError(t, file.Close())

	var content conga.FileContent

	err = content.UnmarshalText([]byte(largeFile))

	assert.Error(t, err)
	assert.Equal(t, "file size limit exceeded: file size 16777217 bytes exceeds maximum limit of 16777216 bytes", err.Error())
	assert.Equal(t, "", errlines.Note(err))
}

//nolint:paralleltest // Swaps os.Stdin process-wide.
func TestFileContentStdin(t *testing.T) {
	originalStdin := os.Stdin

	pipeRead, pipeWrite, err := os.Pipe()
	assert.NoError(t, err)

	os.Stdin = pipeRead

	t.Cleanup(func() {
		os.Stdin = originalStdin
		_ = pipeRead.Close()
		_ = pipeWrite.Close()
	})

	_, err = pipeWrite.WriteString("stdin payload")
	assert.NoError(t, err)
	assert.NoError(t, pipeWrite.Close())

	var content conga.FileContent

	err = content.UnmarshalTextWithContext([]byte("-"), conga.DecodeContext{Tags: conga.FieldTags{"stdin": "true"}})

	assert.NoError(t, err)
	assert.Equal(t, "stdin payload", content.String())
	assert.Equal(t, []byte("stdin payload"), content.Bytes())
}

//nolint:paralleltest // Swaps os.Stdin process-wide.
func TestFileContentStdinLimitExceeded(t *testing.T) {
	originalStdin := os.Stdin

	pipeRead, pipeWrite, err := os.Pipe()
	assert.NoError(t, err)

	os.Stdin = pipeRead

	t.Cleanup(func() {
		os.Stdin = originalStdin
		_ = pipeRead.Close()
		_ = pipeWrite.Close()
	})

	go func() {
		chunk := make([]byte, 64*1024)
		for range 257 {
			_, _ = pipeWrite.Write(chunk)
		}

		_ = pipeWrite.Close()
	}()

	var content conga.FileContent

	err = content.UnmarshalTextWithContext([]byte("-"), conga.DecodeContext{Tags: conga.FieldTags{"stdin": "true"}})

	assert.Error(t, err)
	assert.Equal(t, "file size limit exceeded: exceeds maximum limit of 16777216 bytes", err.Error())
	assert.Equal(t, "", errlines.Note(err))
}

func TestFileStdio(t *testing.T) {
	t.Parallel()

	t.Run("dash value", func(t *testing.T) {
		t.Parallel()

		var file conga.File

		err := file.UnmarshalText([]byte("-"))

		assert.NoError(t, err)
		assert.True(t, file.IsStdio())
		assert.Equal(t, "-", file.String())
		assert.Equal(t, "Path to a file", file.Help(nil))
		assert.NotZero(t, file.Predict(nil))
	})

	t.Run("disk value", func(t *testing.T) {
		t.Parallel()

		var file conga.File

		err := file.UnmarshalText([]byte("/tmp/input.bin"))

		assert.NoError(t, err)
		assert.False(t, file.IsStdio())
		assert.Equal(t, filepath.FromSlash("/tmp/input.bin"), file.String())
	})
}

//nolint:paralleltest // Swaps os.Stdin process-wide.
func TestFileReaderStdinNoClose(t *testing.T) {
	originalStdin := os.Stdin

	pipeRead, pipeWrite, err := os.Pipe()
	assert.NoError(t, err)

	os.Stdin = pipeRead

	t.Cleanup(func() {
		os.Stdin = originalStdin
		_ = pipeRead.Close()
		_ = pipeWrite.Close()
	})

	_, err = pipeWrite.WriteString("abc")
	assert.NoError(t, err)

	var file conga.File
	assert.NoError(t, file.UnmarshalText([]byte("-")))

	reader, err := file.Reader()
	assert.NoError(t, err)

	assert.NoError(t, reader.Close())

	buffer := make([]byte, 3)
	_, err = io.ReadFull(reader, buffer)

	assert.NoError(t, err)
	assert.Equal(t, "abc", string(buffer))
}

func TestFileWriter(t *testing.T) {
	t.Parallel()

	t.Run("Writer writes file", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "out.txt")

		var file conga.File
		assert.NoError(t, file.UnmarshalText([]byte(path)))

		writer, err := file.Writer()
		assert.NoError(t, err)

		_, err = writer.Write([]byte("first"))
		assert.NoError(t, err)
		assert.NoError(t, writer.Close())

		data, err := os.ReadFile(path)

		assert.NoError(t, err)
		assert.Equal(t, "first", string(data))
	})

	t.Run("Writer truncates existing file", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "out.txt")
		assert.NoError(t, os.WriteFile(path, []byte("previous content"), 0600))

		var file conga.File
		assert.NoError(t, file.UnmarshalText([]byte(path)))

		writer, err := file.Writer()
		assert.NoError(t, err)

		_, err = writer.Write([]byte("new"))
		assert.NoError(t, err)
		assert.NoError(t, writer.Close())

		data, err := os.ReadFile(path)

		assert.NoError(t, err)
		assert.Equal(t, "new", string(data))
	})
}

//nolint:paralleltest // Swaps os.Stdout process-wide.
func TestFileWriterStdoutNoClose(t *testing.T) {
	originalStdout := os.Stdout

	pipeRead, pipeWrite, err := os.Pipe()
	assert.NoError(t, err)

	os.Stdout = pipeWrite

	t.Cleanup(func() {
		os.Stdout = originalStdout
		_ = pipeRead.Close()
		_ = pipeWrite.Close()
	})

	var file conga.File
	assert.NoError(t, file.UnmarshalText([]byte("-")))

	writer, err := file.Writer()
	assert.NoError(t, err)

	_, err = writer.Write([]byte("hello"))
	assert.NoError(t, err)
	assert.NoError(t, writer.Close())

	_, err = os.Stdout.WriteString(" world")
	assert.NoError(t, err)
	assert.NoError(t, pipeWrite.Close())

	data, err := io.ReadAll(pipeRead)

	assert.NoError(t, err)
	assert.Equal(t, "hello world", string(data))
}

func TestFileTypesEndToEnd(t *testing.T) {
	t.Parallel()

	type CLI struct {
		noopRunner

		Content conga.OptionalFlag[conga.FileContent] `help:"File content flag"`
		Input   conga.OptionalFlag[conga.File]        `existing:"true"          help:"Input file flag" stdin:"true"`
		Output  conga.OptionalFlag[conga.File]        `help:"Output file flag"  stdout:"true"`
	}

	tmpDir := t.TempDir()
	inputPath := filepath.Join(tmpDir, "data.txt")
	err := os.WriteFile(inputPath, []byte("cli payload"), 0600)
	assert.NoError(t, err)

	outputPath := filepath.Join(tmpDir, "result.txt")

	cli := new(CLI)
	app := conga.New(cli).
		Args([]string{"--content", inputPath, "--input", inputPath, "--output", outputPath})

	err = app.Run()

	assert.NoError(t, err)
	assert.Equal(t, "cli payload", cli.Content.Get().String())
	assert.Equal(t, []byte("cli payload"), cli.Content.Get().Bytes())
	assert.Equal(t, inputPath, cli.Input.Get().String())
	assert.Equal(t, outputPath, cli.Output.Get().String())
}

func TestContainer_Flag_Source(t *testing.T) {
	t.Parallel()

	sources := []container.Source{
		container.SourceCLI,
		container.SourceEnv,
		container.SourceConfig,
		container.SourceDefault,
	}

	for _, src := range sources {
		t.Run(src.String(), func(t *testing.T) {
			t.Parallel()

			optionalFlag := conga.OptionalFlag[string]{}
			requiredFlag := conga.RequiredFlag[string]{}
			configFile := conga.ConfigFile{}
			counter := conga.Counter{}

			// The engine state views carry the value binding and provenance
			// contract for every public flag container.
			flags := []struct {
				container interface {
					SetValue(value any, source conga.ValueSource, detail string)
					Source() conga.ValueSource
				}
				value any
			}{
				{conga.OptionalFlagContainer(&optionalFlag), "value"},
				{conga.RequiredFlagContainer(&requiredFlag), "value"},
				{conga.ConfigFileContainer(&configFile), []string{"config.json"}},
				{conga.CounterContainer(&counter), 1},
			}

			for _, flag := range flags {
				flag.container.SetValue(flag.value, src, "detail")

				assert.Equal(t, src, flag.container.Source())
			}
		})
	}
}

func TestIssue22DomainTypeValueStringer(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "config.yaml")
	assert.NoError(t, os.WriteFile(filePath, []byte("key: value\n"), 0o600))

	var (
		fileFlag     conga.OptionalFlag[conga.File]
		dirFlag      conga.OptionalFlag[conga.Dir]
		byteSizeFlag conga.OptionalFlag[conga.ByteSize]
		contentFlag  conga.OptionalFlag[conga.FileContent]
	)

	var file conga.File
	assert.NoError(t, file.UnmarshalText([]byte(filePath)))
	conga.OptionalFlagContainer(&fileFlag).SetValue(file, conga.SourceCLI, "--file")

	var dir conga.Dir
	assert.NoError(t, dir.UnmarshalText([]byte(tmpDir)))
	conga.OptionalFlagContainer(&dirFlag).SetValue(dir, conga.SourceCLI, "--dir")

	var byteSize conga.ByteSize
	assert.NoError(t, byteSize.UnmarshalText([]byte("1KiB")))
	conga.OptionalFlagContainer(&byteSizeFlag).SetValue(byteSize, conga.SourceCLI, "--size")

	conga.OptionalFlagContainer(&contentFlag).SetValue(conga.FileContent("payload-data"), conga.SourceCLI, "--content")

	t.Run("File value Stringer output avoids struct dump and pointer leakage", func(t *testing.T) {
		t.Parallel()

		fileValue := fileFlag.Get()
		formattedPercentV := fmt.Sprintf("%v", fileValue)
		formattedSprint := fmt.Sprint(fileValue)

		assert.Equal(t, filePath, formattedPercentV)
		assert.Equal(t, filePath, formattedSprint)
		assert.NotSliceContains(t, []byte(formattedPercentV), '{')
		assert.NotSliceContains(t, []byte(formattedPercentV), '}')

		// Inline chaining on unaddressable temporary
		assert.Equal(t, filePath, fileFlag.Get().String())
	})

	t.Run("Dir value Stringer output avoids struct dump", func(t *testing.T) {
		t.Parallel()

		dirValue := dirFlag.Get()
		formattedPercentV := fmt.Sprintf("%v", dirValue)
		formattedSprint := fmt.Sprint(dirValue)

		assert.Equal(t, tmpDir, formattedPercentV)
		assert.Equal(t, tmpDir, formattedSprint)

		// Inline chaining on unaddressable temporary
		assert.Equal(t, tmpDir, dirFlag.Get().String())
	})

	t.Run("ByteSize value Stringer output avoids raw integer", func(t *testing.T) {
		t.Parallel()

		sizeValue := byteSizeFlag.Get()
		formattedPercentV := fmt.Sprintf("%v", sizeValue)
		formattedSprint := fmt.Sprint(sizeValue)

		assert.Equal(t, "1KiB", formattedPercentV)
		assert.Equal(t, "1KiB", formattedSprint)

		// Inline chaining on unaddressable temporary
		assert.Equal(t, "1KiB", byteSizeFlag.Get().String())
		assert.Equal(t, int64(1024), byteSizeFlag.Get().Bytes())
	})

	t.Run("FileContent value Stringer output", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "payload-data", fmt.Sprintf("%v", contentFlag.Get()))
		assert.Equal(t, "payload-data", contentFlag.Get().String())
		assert.Equal(t, []byte("payload-data"), contentFlag.Get().Bytes())
	})
}

func TestDomainTypesTextMarshaler(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "sample.txt")
	assert.NoError(t, os.WriteFile(filePath, []byte("content"), 0o600))

	var file conga.File
	assert.NoError(t, file.UnmarshalText([]byte(filePath)))

	var dir conga.Dir
	assert.NoError(t, dir.UnmarshalText([]byte(tmpDir)))

	var byteSize conga.ByteSize
	assert.NoError(t, byteSize.UnmarshalText([]byte("1MiB")))

	content := conga.FileContent("sample content")

	t.Run("MarshalText outputs expected bytes", func(t *testing.T) {
		t.Parallel()

		fileBytes, fileErr := file.MarshalText()
		assert.NoError(t, fileErr)
		assert.Equal(t, []byte(filePath), fileBytes)

		dirBytes, dirErr := dir.MarshalText()
		assert.NoError(t, dirErr)
		assert.Equal(t, []byte(tmpDir), dirBytes)

		sizeBytes, sizeErr := byteSize.MarshalText()
		assert.NoError(t, sizeErr)
		assert.Equal(t, []byte("1MiB"), sizeBytes)

		contentBytes, contentErr := content.MarshalText()
		assert.NoError(t, contentErr)
		assert.Equal(t, []byte("sample content"), contentBytes)
	})

	t.Run("MarshalText to UnmarshalText roundtrip", func(t *testing.T) {
		t.Parallel()

		var roundtripFile conga.File

		fileBytes, _ := file.MarshalText()
		assert.NoError(t, roundtripFile.UnmarshalText(fileBytes))
		assert.Equal(t, file.String(), roundtripFile.String())

		var roundtripDir conga.Dir

		dirBytes, _ := dir.MarshalText()
		assert.NoError(t, roundtripDir.UnmarshalText(dirBytes))
		assert.Equal(t, dir.String(), roundtripDir.String())

		var roundtripSize conga.ByteSize

		sizeBytes, _ := byteSize.MarshalText()
		assert.NoError(t, roundtripSize.UnmarshalText(sizeBytes))
		assert.Equal(t, byteSize.Bytes(), roundtripSize.Bytes())
	})
}

func TestDomainTypesJSONSerializationRoundtrip(t *testing.T) {
	t.Parallel()

	type domainConfig struct {
		Input  conga.File     `json:"input"`
		Output conga.Dir      `json:"output"`
		Memory conga.ByteSize `json:"memory"`
	}

	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "file.txt")
	assert.NoError(t, os.WriteFile(filePath, []byte("payload"), 0o600))

	var file conga.File
	assert.NoError(t, file.UnmarshalText([]byte(filePath)))

	var dir conga.Dir
	assert.NoError(t, dir.UnmarshalText([]byte(tmpDir)))

	var memory conga.ByteSize
	assert.NoError(t, memory.UnmarshalText([]byte("1MiB")))

	initial := domainConfig{
		Input:  file,
		Output: dir,
		Memory: memory,
	}

	encoded, err := json.Marshal(initial)
	assert.NoError(t, err)

	// Ensure File and Dir do not serialize to empty object "{}"
	jsonString := string(encoded)
	assert.Contains(t, jsonString, fmt.Sprintf(`"input":%q`, filePath))
	assert.Contains(t, jsonString, fmt.Sprintf(`"output":%q`, tmpDir))
	assert.Contains(t, jsonString, `"memory":"1MiB"`)

	var decoded domainConfig

	err = json.Unmarshal(encoded, &decoded)
	assert.NoError(t, err)

	assert.Equal(t, initial.Input.String(), decoded.Input.String())
	assert.Equal(t, initial.Output.String(), decoded.Output.String())
	assert.Equal(t, initial.Memory.Bytes(), decoded.Memory.Bytes())

	// FileContent: Marshal outputs text rather than base64; Unmarshal loads file path from JSON
	encodedContent, err := json.Marshal(conga.FileContent("inline payload"))
	assert.NoError(t, err)
	assert.Equal(t, `"inline payload"`, string(encodedContent))

	var decodedContent conga.FileContent

	err = json.Unmarshal(fmt.Appendf(nil, "%q", filePath), &decodedContent)
	assert.NoError(t, err)
	assert.Equal(t, "payload", decodedContent.String())

	// Bytes: Marshal outputs text rather than base64; Unmarshal copies text as written
	encodedBytes, err := json.Marshal(conga.Bytes("raw text"))
	assert.NoError(t, err)
	assert.Equal(t, `"raw text"`, string(encodedBytes))

	var decodedBytes conga.Bytes

	err = json.Unmarshal([]byte(`"raw text"`), &decodedBytes)
	assert.NoError(t, err)
	assert.Equal(t, conga.Bytes("raw text"), decodedBytes)
	assert.Equal(t, "raw text", decodedBytes.String())
}

func TestDomainTypesInterfaceAssertions(t *testing.T) {
	t.Parallel()

	// Assert value types satisfy fmt.Stringer and encoding.TextMarshaler
	var (
		_ fmt.Stringer           = conga.File{}
		_ encoding.TextMarshaler = conga.File{}

		_ fmt.Stringer           = conga.Dir{}
		_ encoding.TextMarshaler = conga.Dir{}

		_ fmt.Stringer           = conga.ByteSize{}
		_ encoding.TextMarshaler = conga.ByteSize{}

		_ fmt.Stringer           = conga.FileContent("")
		_ encoding.TextMarshaler = conga.FileContent("")

		_ fmt.Stringer           = conga.Bytes(nil)
		_ encoding.TextMarshaler = conga.Bytes(nil)
	)

	// Assert pointer types satisfy encoding.TextUnmarshaler
	var (
		_ encoding.TextUnmarshaler = (*conga.File)(nil)
		_ encoding.TextUnmarshaler = (*conga.Dir)(nil)
		_ encoding.TextUnmarshaler = (*conga.ByteSize)(nil)
		_ encoding.TextUnmarshaler = (*conga.FileContent)(nil)
		_ encoding.TextUnmarshaler = (*conga.Bytes)(nil)
	)
}

func TestBytes(t *testing.T) {
	t.Parallel()

	t.Run("round trip and String", func(t *testing.T) {
		t.Parallel()

		var value conga.Bytes
		assert.NoError(t, value.UnmarshalText([]byte("hello\x00world")))
		assert.Equal(t, "hello\x00world", value.String())

		text, err := value.MarshalText()
		assert.NoError(t, err)
		assert.Equal(t, []byte("hello\x00world"), text)
	})

	t.Run("copy on decode", func(t *testing.T) {
		t.Parallel()

		input := []byte("secret")

		var value conga.Bytes
		assert.NoError(t, value.UnmarshalText(input))

		input[0] = 'X'

		assert.Equal(t, conga.Bytes("secret"), value)
	})

	t.Run("copy on marshal", func(t *testing.T) {
		t.Parallel()

		value := conga.Bytes("secret")

		text, err := value.MarshalText()
		assert.NoError(t, err)

		text[0] = 'X'

		assert.Equal(t, conga.Bytes("secret"), value)
	})

	t.Run("zero and nil behaviour", func(t *testing.T) {
		t.Parallel()

		var nilBytes conga.Bytes

		text, err := nilBytes.MarshalText()
		assert.NoError(t, err)
		assert.Equal(t, "", string(text))
		assert.Equal(t, "", nilBytes.String())

		var target conga.Bytes
		assert.NoError(t, target.UnmarshalText([]byte("")))
		assert.Zero(t, target)

		assert.NoError(t, target.UnmarshalText(nil))
		assert.Zero(t, target)
	})
}

type invalidByteSizeUnitsCLI struct {
	noopRunner

	Memory conga.OptionalFlag[conga.ByteSize] `units:"hex"`
}

type invalidByteSizeDisplayCLI struct {
	noopRunner

	Memory conga.OptionalFlag[conga.ByteSize] `display:"hex"`
}

// TestByteSizeEchoesInputFamily verifies the default (untagged) render model:
// parsed values echo the unit family they were written in, exact-byte input
// included, while constructed values keep the canonical IEC integer model.
func TestByteSizeEchoesInputFamily(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "decimal fraction renders as integer decimal", input: "1.5GB", expected: "1500MB"},
		{name: "binary fraction renders as integer binary", input: "0.5GiB", expected: "512MiB"},
		{name: "decimal integer preserved", input: "10MB", expected: "10MB"},
		{name: "decimal kilo renders kB", input: "2kB", expected: "2kB"},
		{name: "binary integer preserved", input: "2GiB", expected: "2GiB"},
		{name: "bare integer echoes exact bytes", input: "1024", expected: "1024B"},
		{name: "bare indivisible integer emits bytes", input: "1536", expected: "1536B"},
		{name: "bare large integer emits bytes", input: "1048577", expected: "1048577B"},
		{name: "byte suffix emits bytes", input: "512B", expected: "512B"},
		{name: "byte suffix does not abbreviate", input: "1048576B", expected: "1048576B"},
		{name: "byte suffix below kibibyte stays bytes", input: "2048B", expected: "2048B"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var byteSize conga.ByteSize

			assert.NoError(t, byteSize.UnmarshalText([]byte(testCase.input)))
			assert.Equal(t, testCase.expected, byteSize.String())
		})
	}
}

// TestByteSizeDisplayTagForcesFamily verifies that the display tag overrides the
// family captured from the input, falling back to exact bytes when no unit of the
// forced family divides the value.
func TestByteSizeDisplayTagForcesFamily(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		input    string
		display  string
		expected string
	}{
		{name: "decimal input forced binary falls back to bytes", input: "10MB", display: "binary", expected: "10000000B"},
		{name: "binary input forced decimal falls back to bytes", input: "1GiB", display: "decimal", expected: "1073741824B"},
		{name: "decimal megabyte forced binary falls back to bytes", input: "1MB", display: "binary", expected: "1000000B"},
		{name: "binary exact bytes forced binary abbreviates", input: "2048B", display: "binary", expected: "2KiB"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var byteSize conga.ByteSize

			decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"display": testCase.display}}

			assert.NoError(t, byteSize.UnmarshalTextWithContext([]byte(testCase.input), decodeContext))
			assert.Equal(t, testCase.expected, byteSize.String())
		})
	}
}

// TestByteSizeUnitsTagRestrictsAcceptedFamilies verifies the units tag accepts or
// rejects a parsed unit family and that absent/both accepts every unit.
func TestByteSizeUnitsTagRestrictsAcceptedFamilies(t *testing.T) {
	t.Parallel()

	t.Run("binary only rejects decimal", func(t *testing.T) {
		t.Parallel()

		var byteSize conga.ByteSize

		err := byteSize.UnmarshalTextWithContext([]byte("10MB"), conga.DecodeContext{Tags: conga.FieldTags{"units": "binary"}})

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `byte size unit "MB" in "10MB" is not allowed`, err.Error())
		assert.Equal(t, `the field accepts binary units only`, errlines.Note(err))
	})

	t.Run("decimal only rejects binary", func(t *testing.T) {
		t.Parallel()

		var byteSize conga.ByteSize

		err := byteSize.UnmarshalTextWithContext([]byte("10MiB"), conga.DecodeContext{Tags: conga.FieldTags{"units": "decimal"}})

		assert.Error(t, err)
		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `byte size unit "MiB" in "10MiB" is not allowed`, err.Error())
		assert.Equal(t, `the field accepts decimal units only`, errlines.Note(err))
	})

	t.Run("binary accepts binary", func(t *testing.T) {
		t.Parallel()

		var byteSize conga.ByteSize

		assert.NoError(t, byteSize.UnmarshalTextWithContext([]byte("10MiB"), conga.DecodeContext{Tags: conga.FieldTags{"units": "binary"}}))
		assert.Equal(t, "10MiB", byteSize.String())
	})

	t.Run("both accepts decimal", func(t *testing.T) {
		t.Parallel()

		var byteSize conga.ByteSize

		assert.NoError(t, byteSize.UnmarshalTextWithContext([]byte("10MB"), conga.DecodeContext{Tags: conga.FieldTags{"units": "both"}}))
		assert.Equal(t, "10MB", byteSize.String())
	})

	t.Run("decimal only renders neutral input as exact bytes", func(t *testing.T) {
		t.Parallel()

		decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"units": "decimal"}}

		var suffixed conga.ByteSize

		assert.NoError(t, suffixed.UnmarshalTextWithContext([]byte("1024B"), decodeContext))
		assert.Equal(t, "1024B", suffixed.String())

		var bare conga.ByteSize

		assert.NoError(t, bare.UnmarshalTextWithContext([]byte("1024"), decodeContext))
		assert.Equal(t, "1024B", bare.String())
	})

	t.Run("binary only renders neutral input as exact bytes", func(t *testing.T) {
		t.Parallel()

		decodeContext := conga.DecodeContext{Tags: conga.FieldTags{"units": "binary"}}

		var suffixed conga.ByteSize

		assert.NoError(t, suffixed.UnmarshalTextWithContext([]byte("1000B"), decodeContext))
		assert.Equal(t, "1000B", suffixed.String())

		var bare conga.ByteSize

		assert.NoError(t, bare.UnmarshalTextWithContext([]byte("1000"), decodeContext))
		assert.Equal(t, "1000B", bare.String())
	})
}

// TestByteSizeTagSchemaErrors verifies that invalid tag values fail schema build
// with a self-describing message.
func TestByteSizeTagSchemaErrors(t *testing.T) {
	t.Parallel()

	t.Run("units", func(t *testing.T) {
		t.Parallel()

		app := conga.New[invalidByteSizeUnitsCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct invalidByteSizeUnitsCLI field Memory: tag "units": unknown units value "hex" (want "binary", "decimal", or "both")`, err.Error())
	})

	t.Run("display", func(t *testing.T) {
		t.Parallel()

		app := conga.New[invalidByteSizeDisplayCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `struct invalidByteSizeDisplayCLI field Memory: tag "display": unknown display value "hex" (want "binary", "decimal", or "input")`, err.Error())
	})
}

// TestByteSizeHelpTailorsToTags verifies the type-derived help description adapts
// to the declared units/display tags.
func TestByteSizeHelpTailorsToTags(t *testing.T) {
	t.Parallel()

	var byteSize conga.ByteSize

	assert.Equal(t, "Byte size (e.g., 10MiB, 1.5GB, 500KiB)", byteSize.Help(nil))
	assert.Equal(t, "Byte size in binary units (e.g., 10KiB, 512MiB)", byteSize.Help(conga.FieldTags{"units": "binary"}))
	assert.Equal(t, "Byte size in decimal units (e.g., 10kB, 512MB)", byteSize.Help(conga.FieldTags{"units": "decimal"}))
	assert.Equal(t, "Byte size (e.g., 10MiB, 1.5GB, 500KiB), shown in the entered unit family", byteSize.Help(conga.FieldTags{"display": "input"}))
}

// TestByteSizeRendersLosslessly verifies that every value in the sweep reparses
// to the identical byte count, for both render families.
func TestByteSizeRendersLosslessly(t *testing.T) {
	t.Parallel()

	var mismatch string

	for _, display := range []string{"binary", "decimal"} {
		tags := conga.FieldTags{"display": display}

		for value := range 1 << 16 {
			var byteSize conga.ByteSize

			if err := byteSize.UnmarshalTextWithContext([]byte(strconv.Itoa(value)), conga.DecodeContext{Tags: tags}); err != nil {
				mismatch = fmt.Sprintf("decode %d (%s): %v", value, display, err)

				break
			}

			rendered := byteSize.String()

			var reparsed conga.ByteSize

			if err := reparsed.UnmarshalText([]byte(rendered)); err != nil {
				mismatch = fmt.Sprintf("reparse %q (%s): %v", rendered, display, err)

				break
			}

			if reparsed.Bytes() != int64(value) {
				mismatch = fmt.Sprintf("value %d rendered %q and reparsed as %d (%s)", value, rendered, reparsed.Bytes(), display)

				break
			}
		}

		if mismatch != "" {
			break
		}
	}

	assert.Equal(t, "", mismatch)
}

// TestByteSizeNotComparable verifies that ByteSize deliberately rejects == and
// map keys: the render family is not part of a size's identity, so callers
// compare through Equal, Compare, or Bytes.
func TestByteSizeNotComparable(t *testing.T) {
	t.Parallel()

	assert.False(t, reflect.TypeFor[conga.ByteSize]().Comparable())
}

func TestByteSize_Canonical(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"1MB", "1000kB", "1000000", "1000000B"} {
		t.Run(raw, func(t *testing.T) {
			t.Parallel()

			var size conga.ByteSize

			err := size.UnmarshalText([]byte(raw))

			assert.NoError(t, err)
			assert.Equal(t, "1000000B", size.Canonical())
		})
	}

	t.Run("zero value", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "0B", conga.ByteSize{}.Canonical())
	})
}

// TestByteSizeEqualAndCompare verifies that quantity equality and ordering
// ignore the captured render family.
func TestByteSizeEqualAndCompare(t *testing.T) {
	t.Parallel()

	var parsedMiB conga.ByteSize
	assert.NoError(t, parsedMiB.UnmarshalText([]byte("1MiB")))

	var parsedBytes conga.ByteSize
	assert.NoError(t, parsedBytes.UnmarshalText([]byte("1048576B")))

	assert.True(t, parsedMiB.Equal(parsedBytes))
	assert.True(t, parsedBytes.Equal(parsedMiB))
	assert.Equal(t, 0, parsedBytes.Compare(parsedMiB))

	var parsedKiB conga.ByteSize
	assert.NoError(t, parsedKiB.UnmarshalText([]byte("1024")))

	assert.Equal(t, -1, parsedKiB.Compare(parsedBytes))
	assert.Equal(t, 1, parsedBytes.Compare(parsedKiB))
}

type byteSizeUnitsHintCLI struct {
	noopRunner

	Both    conga.OptionalFlag[conga.ByteSize] `name:"both"    units:"both"`
	Plain   conga.OptionalFlag[conga.ByteSize] `name:"plain"`
	Binary  conga.OptionalFlag[conga.ByteSize] `name:"binary"  units:"binary"`
	Decimal conga.OptionalFlag[conga.ByteSize] `name:"decimal" units:"decimal"`
}

func TestByteSize_UnknownUnitHintFollowsUnitsTag(t *testing.T) {
	t.Parallel()

	t.Run("binary field lists binary units", func(t *testing.T) {
		t.Parallel()

		app := conga.New[byteSizeUnitsHintCLI]().Args([]string{"--binary", "10G"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown byte size unit "G" in "10G" for flag --binary`, err.Error())
		assert.Equal(t, `accepted units: B, KiB, MiB, GiB, TiB, PiB, EiB`, errlines.Note(err))
	})

	t.Run("decimal field lists decimal units", func(t *testing.T) {
		t.Parallel()

		app := conga.New[byteSizeUnitsHintCLI]().Args([]string{"--decimal", "10G"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `unknown byte size unit "G" in "10G" for flag --decimal`, err.Error())
		assert.Equal(t, `accepted units: B, kB, MB, GB, TB, PB, EB`, errlines.Note(err))
	})
}

func TestByteSize_OutOfRangeNoteFollowsUnitsTag(t *testing.T) {
	t.Parallel()

	t.Run("binary field names the binary ceiling", func(t *testing.T) {
		t.Parallel()

		app := conga.New[byteSizeUnitsHintCLI]().Args([]string{"--binary", "10000PiB"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `byte size "10000PiB" is out of range for flag --binary`, err.Error())
		assert.Equal(t, `max 9223372036854775807B (under 8EiB)`, errlines.Note(err))
	})

	t.Run("decimal field names the decimal ceiling", func(t *testing.T) {
		t.Parallel()

		app := conga.New[byteSizeUnitsHintCLI]().Args([]string{"--decimal", "10000PB"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `byte size "10000PB" is out of range for flag --decimal`, err.Error())
		assert.Equal(t, `max 9223372036854775807B (~9.22EB)`, errlines.Note(err))
	})

	t.Run("unitless count past int64 on a decimal field names the decimal ceiling", func(t *testing.T) {
		t.Parallel()

		app := conga.New[byteSizeUnitsHintCLI]().Args([]string{"--decimal", "9223372036854775808"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `byte size "9223372036854775808" is out of range for flag --decimal`, err.Error())
		assert.Equal(t, `max 9223372036854775807B (~9.22EB)`, errlines.Note(err))
	})

	t.Run("unitless count past int64 on a binary field names the binary ceiling", func(t *testing.T) {
		t.Parallel()

		app := conga.New[byteSizeUnitsHintCLI]().Args([]string{"--binary", "9223372036854775808"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `byte size "9223372036854775808" is out of range for flag --binary`, err.Error())
		assert.Equal(t, `max 9223372036854775807B (under 8EiB)`, errlines.Note(err))
	})

	t.Run("units both field names the binary ceiling", func(t *testing.T) {
		t.Parallel()

		app := conga.New[byteSizeUnitsHintCLI]().Args([]string{"--both", "10000PB"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `byte size "10000PB" is out of range for flag --both`, err.Error())
		assert.Equal(t, `max 9223372036854775807B (under 8EiB)`, errlines.Note(err))
	})

	t.Run("field without a units tag names the binary ceiling", func(t *testing.T) {
		t.Parallel()

		app := conga.New[byteSizeUnitsHintCLI]().Args([]string{"--plain", "9223372036854775808"})

		err := app.Run()

		assertx.ErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, `byte size "9223372036854775808" is out of range for flag --plain`, err.Error())
		assert.Equal(t, `max 9223372036854775807B (under 8EiB)`, errlines.Note(err))
	})
}

func TestByteSize_ExaUnitsRenderAndRoundTrip(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		input    string
		rendered string
	}{
		{name: "1024PiB renders as 1EiB", input: "1024PiB", rendered: "1EiB"},
		{name: "7EiB renders as 7EiB", input: "7EiB", rendered: "7EiB"},
		{name: "1000PB renders as 1EB", input: "1000PB", rendered: "1EB"},
		{name: "8191PiB stays in PiB", input: "8191PiB", rendered: "8191PiB"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var parsed conga.ByteSize

			err := parsed.UnmarshalText([]byte(testCase.input))

			assert.NoError(t, err)
			assert.Equal(t, testCase.rendered, parsed.String())

			var reparsed conga.ByteSize

			err = reparsed.UnmarshalText([]byte(parsed.String()))

			assert.NoError(t, err)
			assert.Equal(t, parsed.Bytes(), reparsed.Bytes())
		})
	}
}

func TestDomainTypePermissionMessages(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("file mode permissions are Unix-specific")
	}

	t.Run("File existing with unreadable parent", func(t *testing.T) {
		t.Parallel()

		parent := t.TempDir()
		path := filepath.Join(parent, "file.txt")
		assert.NoError(t, os.WriteFile(path, []byte("x"), 0o600))
		assert.NoError(t, os.Chmod(parent, 0o000))

		t.Cleanup(func() { _ = os.Chmod(parent, 0o700) })

		skipIfFileModesBypassed(t, path)

		var file conga.File

		assert.NoError(t, file.UnmarshalTextWithContext([]byte(path), conga.DecodeContext{Tags: conga.FieldTags{"existing": "true"}}))

		err := file.Validate(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `cannot access file "`+path+`"`, err.Error())
		assert.Equal(t, "permission denied", conga.DiagnosticOf(err).Note())
	})

	t.Run("FileContent with unreadable file", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "secret.txt")
		assert.NoError(t, os.WriteFile(path, []byte("secret"), 0o600))
		assert.NoError(t, os.Chmod(path, 0o000))

		t.Cleanup(func() { _ = os.Chmod(path, 0o600) })

		skipIfFileModesBypassed(t, path)

		var content conga.FileContent

		err := content.UnmarshalText([]byte(path))

		assert.Error(t, err)
		assert.Equal(t, `cannot read file "`+path+`"`, err.Error())
		assert.Equal(t, "permission denied", conga.DiagnosticOf(err).Note())
	})
}

func TestDomainTypeMessagesKeepTypedPath(t *testing.T) {
	t.Parallel()

	t.Run("File keeps the dot-slash prefix", func(t *testing.T) {
		t.Parallel()

		var file conga.File

		assert.NoError(t, file.UnmarshalTextWithContext([]byte("./missing.txt"), conga.DecodeContext{Tags: conga.FieldTags{"existing": "true"}}))

		err := file.Validate(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `file "./missing.txt" does not exist`, err.Error())
	})

	t.Run("Dir keeps the dot-slash prefix", func(t *testing.T) {
		t.Parallel()

		var dir conga.Dir

		assert.NoError(t, dir.UnmarshalTextWithContext([]byte("./missing-dir"), conga.DecodeContext{Tags: conga.FieldTags{"existing": "true"}}))

		err := dir.Validate(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `directory "./missing-dir" does not exist`, err.Error())
	})

	t.Run("FileContent keeps the dot-slash prefix", func(t *testing.T) {
		t.Parallel()

		var content conga.FileContent

		err := content.UnmarshalText([]byte("./missing.txt"))

		assert.Error(t, err)
		assert.Equal(t, `file "./missing.txt" does not exist`, err.Error())
	})
}

func TestDomainTypeMessagesKeepExpandedPath(t *testing.T) {
	t.Run("File keeps the tilde prefix", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		var file conga.File

		assert.NoError(t, file.UnmarshalTextWithContext([]byte("~/missing.txt"), conga.DecodeContext{Tags: conga.FieldTags{"existing": "true"}}))

		err := file.Validate(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `file "~/missing.txt" does not exist`, err.Error())
	})

	t.Run("Dir keeps the environment variable prefix", func(t *testing.T) {
		t.Setenv("CONGA_TEST_TYPED_DIR", t.TempDir())

		var dir conga.Dir

		assert.NoError(t, dir.UnmarshalTextWithContext([]byte("$CONGA_TEST_TYPED_DIR/missing"), conga.DecodeContext{Tags: conga.FieldTags{"existing": "true"}}))

		err := dir.Validate(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `directory "$CONGA_TEST_TYPED_DIR/missing" does not exist`, err.Error())
	})

	t.Run("Dir keeps the tilde prefix", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		var dir conga.Dir

		assert.NoError(t, dir.UnmarshalTextWithContext([]byte("~/missing-dir"), conga.DecodeContext{Tags: conga.FieldTags{"existing": "true"}}))

		err := dir.Validate(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `directory "~/missing-dir" does not exist`, err.Error())
	})

	t.Run("FileContent keeps the tilde prefix", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		var content conga.FileContent

		err := content.UnmarshalText([]byte("~/missing.txt"))

		assert.Error(t, err)
		assert.Equal(t, `file "~/missing.txt" does not exist`, err.Error())
	})

	t.Run("File keeps the environment variable prefix", func(t *testing.T) {
		t.Setenv("CONGA_TEST_TYPED_DIR", t.TempDir())

		var file conga.File

		assert.NoError(t, file.UnmarshalTextWithContext([]byte("$CONGA_TEST_TYPED_DIR/missing.txt"), conga.DecodeContext{Tags: conga.FieldTags{"existing": "true"}}))

		err := file.Validate(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `file "$CONGA_TEST_TYPED_DIR/missing.txt" does not exist`, err.Error())
	})

	t.Run("FileContent keeps the environment variable prefix", func(t *testing.T) {
		t.Setenv("CONGA_TEST_TYPED_DIR", t.TempDir())

		var content conga.FileContent

		err := content.UnmarshalText([]byte("$CONGA_TEST_TYPED_DIR/missing.txt"))

		assert.Error(t, err)
		assert.Equal(t, `file "$CONGA_TEST_TYPED_DIR/missing.txt" does not exist`, err.Error())
	})
}

func TestDomainTypeMissingSymlinkMessage(t *testing.T) {
	t.Parallel()

	var link conga.File

	assert.NoError(t, link.UnmarshalTextWithContext([]byte("./missing-link"), conga.DecodeContext{Tags: conga.FieldTags{"symlink": "true"}}))

	err := link.Validate(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `symbolic link "./missing-link" does not exist`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
}

func TestDomainTypeDirPermissionMessage(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("file mode permissions are Unix-specific")
	}

	parent := t.TempDir()
	path := filepath.Join(parent, "sub")
	assert.NoError(t, os.Mkdir(path, 0o700))
	assert.NoError(t, os.Chmod(parent, 0o000))

	t.Cleanup(func() { _ = os.Chmod(parent, 0o700) })

	skipIfFileModesBypassed(t, path)

	var dir conga.Dir

	assert.NoError(t, dir.UnmarshalTextWithContext([]byte(path), conga.DecodeContext{Tags: conga.FieldTags{"existing": "true"}}))

	err := dir.Validate(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `cannot access directory "`+path+`"`, err.Error())
	assert.Equal(t, "permission denied", errlines.Note(err))
}

func TestDomainTypeExecutableMessagesKeepTypedPath(t *testing.T) {
	t.Run("File executable keeps the tilde prefix", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		var tool conga.File

		assert.NoError(t, tool.UnmarshalTextWithContext([]byte("~/missing-tool"), conga.DecodeContext{Tags: conga.FieldTags{"executable": "true"}}))

		err := tool.Validate(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `executable "~/missing-tool" does not exist`, err.Error())
	})

	t.Run("File executable keeps the environment variable prefix", func(t *testing.T) {
		t.Setenv("CONGA_TEST_TYPED_EXE", t.TempDir())

		var tool conga.File

		assert.NoError(t, tool.UnmarshalTextWithContext([]byte("$CONGA_TEST_TYPED_EXE/missing-tool"), conga.DecodeContext{Tags: conga.FieldTags{"executable": "true"}}))

		err := tool.Validate(t.Context())

		assert.Error(t, err)
		assert.Equal(t, `executable "$CONGA_TEST_TYPED_EXE/missing-tool" does not exist`, err.Error())
	})
}
