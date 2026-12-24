package spec

import (
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/container"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/intx"
)

// ByteSize is a Bytes() int64 text dialect: its own UnmarshalText grammar
// supplies bound parsing while Bytes() supplies the ordered projection.
type ByteSize int64

func (b *ByteSize) UnmarshalText(text []byte) error {
	parsed, err := strconv.ParseInt(string(text), 10, 64)
	if err != nil {
		return err
	}

	*b = ByteSize(parsed)

	return nil
}

func (b *ByteSize) Bytes() int64 {
	return int64(*b)
}

// Celsius is a signed text dialect without a Bytes() projection: bounds parse
// through its own grammar and compare as int64.
type Celsius int64

func (c *Celsius) UnmarshalText(text []byte) error {
	parsed, err := strconv.ParseInt(strings.TrimSuffix(string(text), "C"), 10, 64)
	if err != nil {
		return err
	}

	*c = Celsius(parsed)

	return nil
}

// Count is an unsigned text dialect: bounds compare as uint64, so values above
// math.MaxInt64 keep their exact ordering.
type Count uint64

func (c *Count) UnmarshalText(text []byte) error {
	parsed, err := strconv.ParseUint(strings.TrimSuffix(string(text), "x"), 10, 64)
	if err != nil {
		return err
	}

	*c = Count(parsed)

	return nil
}

// Ratio is a float text dialect: bounds compare as float64.
type Ratio float64

func (r *Ratio) UnmarshalText(text []byte) error {
	parsed, err := strconv.ParseFloat(strings.TrimSuffix(string(text), "%"), 64)
	if err != nil {
		return err
	}

	*r = Ratio(parsed)

	return nil
}

// Opaque implements encoding.TextUnmarshaler on a struct underlying kind
// without a Bytes() projection, so it is not rangeable.
type Opaque struct{}

func (o *Opaque) UnmarshalText(text []byte) error { return nil }

// Plain is a numeric type without its own text grammar: it keeps the built-in
// integer bound parsing.
type Plain int64

type selfReferentialSlice []selfReferentialSlice

type selfReferentialMap map[string]selfReferentialMap

func TestTextRangeDomain(t *testing.T) {
	t.Parallel()

	t.Run("Bytes projection is signed with byte size bound kind", func(t *testing.T) {
		t.Parallel()

		domain, boundKind, ok := TextRangeDomain(reflect.TypeFor[ByteSize]())

		assert.True(t, ok)
		assert.Equal(t, RangeSigned, domain)
		assert.Equal(t, "byte size", boundKind)
	})

	t.Run("signed dialect is signed with value bound kind", func(t *testing.T) {
		t.Parallel()

		domain, boundKind, ok := TextRangeDomain(reflect.TypeFor[Celsius]())

		assert.True(t, ok)
		assert.Equal(t, RangeSigned, domain)
		assert.Equal(t, "value", boundKind)
	})

	t.Run("unsigned dialect compares as uint64", func(t *testing.T) {
		t.Parallel()

		domain, boundKind, ok := TextRangeDomain(reflect.TypeFor[Count]())

		assert.True(t, ok)
		assert.Equal(t, RangeUnsigned, domain)
		assert.Equal(t, "value", boundKind)
	})

	t.Run("float dialect compares as float64", func(t *testing.T) {
		t.Parallel()

		domain, boundKind, ok := TextRangeDomain(reflect.TypeFor[Ratio]())

		assert.True(t, ok)
		assert.Equal(t, RangeFloat, domain)
		assert.Equal(t, "value", boundKind)
	})

	t.Run("pointer element type rejected", func(t *testing.T) {
		t.Parallel()

		_, _, ok := TextRangeDomain(reflect.TypeFor[*ByteSize]())

		assert.False(t, ok)
	})

	t.Run("text unmarshaler without ordered projection rejected", func(t *testing.T) {
		t.Parallel()

		_, _, ok := TextRangeDomain(reflect.TypeFor[Opaque]())

		assert.False(t, ok)
	})

	t.Run("numeric type without text grammar rejected", func(t *testing.T) {
		t.Parallel()

		_, _, ok := TextRangeDomain(reflect.TypeFor[Plain]())

		assert.False(t, ok)
	})

	t.Run("non-numeric type without text grammar rejected", func(t *testing.T) {
		t.Parallel()

		_, _, ok := TextRangeDomain(reflect.TypeFor[string]())

		assert.False(t, ok)
	})

	t.Run("nil type rejected", func(t *testing.T) {
		t.Parallel()

		_, _, ok := TextRangeDomain(nil)

		assert.False(t, ok)
	})
}

func TestValidateRangeSpec_TextDialects(t *testing.T) {
	t.Parallel()

	t.Run("valid byte size range accepted", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{MinStr: "100", MaxStr: "200", HasMin: true, HasMax: true}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[ByteSize](), nil, nil)

		assert.NoError(t, err)
	})

	t.Run("inverted byte size range rejected with exact message", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{MinStr: "200", MaxStr: "100", HasMin: true, HasMax: true}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[ByteSize](), nil, nil)

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `min bound "200" cannot be greater than max bound "100"`, err.Error())
	})

	t.Run("unparseable byte size bound rejected with exact message", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{MinStr: "banana", HasMin: true}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[ByteSize](), nil, nil)

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `invalid byte size min bound "banana"`, err.Error())
	})

	t.Run("a bound its parser rejects without a note reports the parser's message as the note", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{MinStr: "5XB", HasMin: true}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[ByteSize](), nil, nil)

		assert.Equal(t, `invalid byte size min bound "5XB"`, err.Error())
		assert.Equal(t, `strconv.ParseInt: parsing "5XB": invalid syntax`, errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.IsError(t, err, strconv.ErrSyntax)
	})

	t.Run("signed dialect bounds parse with its own grammar", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{MinStr: "10C", MaxStr: "30C", HasMin: true, HasMax: true}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[Celsius](), nil, nil)

		assert.NoError(t, err)
	})

	t.Run("signed dialect unparseable bound rejected with value kind", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{MinStr: "bananaC", HasMin: true}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[Celsius](), nil, nil)

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `invalid value min bound "bananaC"`, err.Error())
		assert.Equal(t, `strconv.ParseInt: parsing "banana": invalid syntax`, errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.IsError(t, err, strconv.ErrSyntax)
	})

	t.Run("unsigned dialect bounds above int64 max compare exactly", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{
			MinStr: "9223372036854775808x",
			MaxStr: "9223372036854775809x",
			HasMin: true,
			HasMax: true,
		}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[Count](), nil, nil)

		assert.NoError(t, err)
	})

	t.Run("unsigned dialect inversion above int64 max detected", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{
			MinStr: "9223372036854775809x",
			MaxStr: "9223372036854775808x",
			HasMin: true,
			HasMax: true,
		}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[Count](), nil, nil)

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `min bound "9223372036854775809x" cannot be greater than max bound "9223372036854775808x"`, err.Error())
	})

	t.Run("float dialect bounds parse with its own grammar", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{MinStr: "10%", MaxStr: "90%", HasMin: true, HasMax: true}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[Ratio](), nil, nil)

		assert.NoError(t, err)
	})

	t.Run("float dialect inversion detected", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{MinStr: "90%", MaxStr: "10%", HasMin: true, HasMax: true}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[Ratio](), nil, nil)

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `min bound "90%" cannot be greater than max bound "10%"`, err.Error())
	})

	t.Run("text dialect without ordered projection rejected with exact message", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{MinStr: "1", MaxStr: "2", HasMin: true, HasMax: true}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[Opaque](), nil, nil)

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `range tag is not supported on type spec.Opaque`, err.Error())
	})

	t.Run("numeric type without text grammar keeps integer parsing", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{MinStr: "1", MaxStr: "10", HasMin: true, HasMax: true}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[Plain](), nil, nil)

		assert.NoError(t, err)
	})

	t.Run("numeric type without text grammar rejects non-integer bound", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{MinStr: "banana", HasMin: true}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[Plain](), nil, nil)

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `range min bound "banana" is not a valid int64`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.IsError(t, err, strconv.ErrSyntax)
	})

	t.Run("byte-size-named struct without text grammar rejected", func(t *testing.T) {
		t.Parallel()

		type ByteSize struct{}

		rangeSpec := &Range{MinStr: "1", MaxStr: "2", HasMin: true, HasMax: true}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[ByteSize](), nil, nil)

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `range tag is not supported on type spec.ByteSize`, err.Error())
	})
}

func TestProjectTextValue(t *testing.T) {
	t.Parallel()

	t.Run("Bytes projection wins over numeric kind", func(t *testing.T) {
		t.Parallel()

		projected, ok := ProjectTextValue[int64](reflect.TypeFor[ByteSize](), reflect.ValueOf(ByteSize(4096)))

		assert.True(t, ok)
		assert.Equal(t, int64(4096), projected)
	})

	t.Run("signed underlying projects as int64", func(t *testing.T) {
		t.Parallel()

		projected, ok := ProjectTextValue[int64](reflect.TypeFor[Celsius](), reflect.ValueOf(Celsius(-7)))

		assert.True(t, ok)
		assert.Equal(t, int64(-7), projected)
	})

	t.Run("unsigned underlying projects without clamping", func(t *testing.T) {
		t.Parallel()

		projected, ok := ProjectTextValue[uint64](reflect.TypeFor[Count](), reflect.ValueOf(Count(math.MaxUint64)))

		assert.True(t, ok)
		assert.Equal(t, uint64(math.MaxUint64), projected)
	})

	t.Run("float underlying projects as float64", func(t *testing.T) {
		t.Parallel()

		projected, ok := ProjectTextValue[float64](reflect.TypeFor[Ratio](), reflect.ValueOf(Ratio(0.5)))

		assert.True(t, ok)
		assert.Equal(t, 0.5, projected)
	})

	t.Run("pointer value accepted", func(t *testing.T) {
		t.Parallel()

		value := ByteSize(7)

		projected, ok := ProjectTextValue[int64](reflect.TypeFor[ByteSize](), reflect.ValueOf(&value))

		assert.True(t, ok)
		assert.Equal(t, int64(7), projected)
	})

	t.Run("mismatched domain returns false", func(t *testing.T) {
		t.Parallel()

		_, ok := ProjectTextValue[uint64](reflect.TypeFor[ByteSize](), reflect.ValueOf(ByteSize(1)))

		assert.False(t, ok)
	})

	t.Run("numeric type without text grammar returns false", func(t *testing.T) {
		t.Parallel()

		_, ok := ProjectTextValue[int64](reflect.TypeFor[Plain](), reflect.ValueOf(Plain(1)))

		assert.False(t, ok)
	})

	t.Run("typed nil pointer returns false", func(t *testing.T) {
		t.Parallel()

		_, ok := ProjectTextValue[int64](reflect.TypeFor[ByteSize](), reflect.ValueOf((*ByteSize)(nil)))

		assert.False(t, ok)
	})

	t.Run("TextRangeParser rejects non-text type even for signed int64 domain", func(t *testing.T) {
		t.Parallel()

		parser, ok := TextRangeParser[int64](reflect.TypeFor[int]())

		assert.False(t, ok)
		assertx.Nil(t, parser)
	})

	t.Run("projectTextBound rejects non-float value under RangeFloat", func(t *testing.T) {
		t.Parallel()

		nonFloat := 7

		_, ok := projectTextBound(reflect.ValueOf(&nonFloat), RangeFloat)

		assert.False(t, ok)
	})
}

func TestParseRangeSpec_Valid(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		tag      string
		expected Range
	}{
		{
			tag: "1..10",
			expected: Range{
				MinStr: "1",
				MaxStr: "10",
				HasMin: true,
				HasMax: true,
				Exact:  false,
			},
		},
		{
			tag: "-5..5",
			expected: Range{
				MinStr: "-5",
				MaxStr: "5",
				HasMin: true,
				HasMax: true,
				Exact:  false,
			},
		},
		{
			tag: "100ms..5s",
			expected: Range{
				MinStr: "100ms",
				MaxStr: "5s",
				HasMin: true,
				HasMax: true,
				Exact:  false,
			},
		},
		{
			tag: "1MB..10GB",
			expected: Range{
				MinStr: "1MB",
				MaxStr: "10GB",
				HasMin: true,
				HasMax: true,
				Exact:  false,
			},
		},
		{
			tag: "1..",
			expected: Range{
				MinStr: "1",
				MaxStr: "",
				HasMin: true,
				HasMax: false,
				Exact:  false,
			},
		},
		{
			tag: "0..",
			expected: Range{
				MinStr: "0",
				MaxStr: "",
				HasMin: true,
				HasMax: false,
				Exact:  false,
			},
		},
		{
			tag: "..100",
			expected: Range{
				MinStr: "",
				MaxStr: "100",
				HasMin: false,
				HasMax: true,
				Exact:  false,
			},
		},
		{
			tag: "..500MB",
			expected: Range{
				MinStr: "",
				MaxStr: "500MB",
				HasMin: false,
				HasMax: true,
				Exact:  false,
			},
		},
		{
			tag: "5",
			expected: Range{
				MinStr: "5",
				MaxStr: "5",
				HasMin: true,
				HasMax: true,
				Exact:  true,
			},
		},
		{
			tag: " 1 .. 10 ",
			expected: Range{
				MinStr: "1",
				MaxStr: "10",
				HasMin: true,
				HasMax: true,
				Exact:  false,
			},
		},
		{
			tag: "-10..-1",
			expected: Range{
				MinStr: "-10",
				MaxStr: "-1",
				HasMin: true,
				HasMax: true,
				Exact:  false,
			},
		},
		{
			tag: "-9223372036854775808..9223372036854775807",
			expected: Range{
				MinStr: "-9223372036854775808",
				MaxStr: "9223372036854775807",
				HasMin: true,
				HasMax: true,
				Exact:  false,
			},
		},
		{
			tag: "8080",
			expected: Range{
				MinStr: "8080",
				MaxStr: "8080",
				HasMin: true,
				HasMax: true,
				Exact:  true,
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.tag, func(t *testing.T) {
			t.Parallel()

			result, err := ParseRangeSpec(testCase.tag)

			assert.NoError(t, err)
			assert.Equal(t, testCase.expected.MinStr, result.MinStr)
			assert.Equal(t, testCase.expected.MaxStr, result.MaxStr)
			assert.Equal(t, testCase.expected.HasMin, result.HasMin)
			assert.Equal(t, testCase.expected.HasMax, result.HasMax)
			assert.Equal(t, testCase.expected.Exact, result.Exact)
		})
	}
}

func TestParseRangeSpec_Invalid(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		tag      string
		expected string
		note     string
	}{
		{
			name:     "empty",
			tag:      "",
			expected: "range tag cannot be empty",
		},
		{
			name:     "whitespace only",
			tag:      "   ",
			expected: "range tag cannot be empty",
		},
		{
			name:     "double dot without bounds",
			tag:      "..",
			expected: `invalid range syntax ".."`,
			note:     "at least one bound required",
		},
		{
			name:     "three bounds",
			tag:      "1..2..3",
			expected: `invalid range syntax "1..2..3"`,
			note:     "expected min..max, min.., or ..max",
		},
		{
			name:     "quadruple dot",
			tag:      "1....10",
			expected: `invalid range syntax "1....10"`,
			note:     "expected min..max, min.., or ..max",
		},
		{
			name:     "trailing double dot",
			tag:      "1..10..",
			expected: `invalid range syntax "1..10.."`,
			note:     "expected min..max, min.., or ..max",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := ParseRangeSpec(testCase.tag)

			assert.Error(t, err)
			assert.True(t, IsSchemaError(err))
			assert.Equal(t, testCase.expected, err.Error())
			assert.Equal(t, testCase.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
		})
	}
}

// A triple dot is a syntax error, not a min bound "1" with max bound ".5".
func TestParseRangeSpec_TripleDotRejected(t *testing.T) {
	t.Parallel()

	_, err := ParseRangeSpec("1...5")

	assert.True(t, IsSchemaError(err))
	assert.Equal(t, `invalid range syntax "1...5"`, err.Error())
	assert.Equal(t, `expected min..max, min.., or ..max`, errlines.Note(err))
}

func TestSplitTagList(t *testing.T) {
	t.Parallel()

	t.Run("tag missing returns nil", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, []string(nil), SplitTagList(reflect.StructTag(`other:"val"`), "env"))
	})

	t.Run("empty tag returns nil", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, []string(nil), SplitTagList(reflect.StructTag(`env:""`), "env"))
	})

	t.Run("single item", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, []string{"APP_PORT"}, SplitTagList(reflect.StructTag(`env:"APP_PORT"`), "env"))
	})

	t.Run("multiple items trimmed", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, []string{"HOST", "PORT", "ADDR"}, SplitTagList(reflect.StructTag(`env:" HOST , PORT , ADDR "`), "env"))
	})
}

func TestParseStructTagKeys(t *testing.T) {
	t.Parallel()

	t.Run("multiple keys parsed in order", func(t *testing.T) {
		t.Parallel()

		keys, err := parseStructTagKeys(reflect.StructTag(`default:"8080" name:"port" range:"1..10"`))

		assert.NoError(t, err)
		assert.Equal(t, []string{"default", "name", "range"}, keys)
	})

	t.Run("escaped quotes inside value", func(t *testing.T) {
		t.Parallel()

		keys, err := parseStructTagKeys(reflect.StructTag(`help:"say \"hi\" now" name:"port"`))

		assert.NoError(t, err)
		assert.Equal(t, []string{"help", "name"}, keys)
	})

	t.Run("missing colon rejected", func(t *testing.T) {
		t.Parallel()

		_, err := parseStructTagKeys(reflect.StructTag(`keywithoutcolon name:"port"`))

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `malformed struct tag "keywithoutcolon name:\"port\""`, err.Error())
	})

	t.Run("missing value rejected", func(t *testing.T) {
		t.Parallel()

		_, err := parseStructTagKeys(reflect.StructTag(`name`))

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `malformed struct tag "name"`, err.Error())
	})

	t.Run("unterminated quote rejected", func(t *testing.T) {
		t.Parallel()

		_, err := parseStructTagKeys(reflect.StructTag(`name:"unterminated`))

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `malformed struct tag "name:\"unterminated"`, err.Error())
	})

	t.Run("unquoted value rejected", func(t *testing.T) {
		t.Parallel()

		_, err := parseStructTagKeys(reflect.StructTag(`name:bare`))

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `malformed struct tag "name:bare"`, err.Error())
	})

	t.Run("empty tag returns nil", func(t *testing.T) {
		t.Parallel()

		keys, err := parseStructTagKeys(reflect.StructTag(``))

		assert.NoError(t, err)
		assert.Equal(t, []string(nil), keys)
	})
}

func TestParseGlobPatterns(t *testing.T) {
	t.Parallel()

	t.Run("splits and trims comma-separated patterns", func(t *testing.T) {
		t.Parallel()

		patterns, err := ParseGlobPatterns(" *.yaml , Dockerfile ")

		assert.NoError(t, err)
		assert.Equal(t, []string{"*.yaml", "Dockerfile"}, patterns)
	})

	t.Run("wildcard-free pattern is valid", func(t *testing.T) {
		t.Parallel()

		patterns, err := ParseGlobPatterns("Makefile,Dockerfile")

		assert.NoError(t, err)
		assert.Equal(t, []string{"Makefile", "Dockerfile"}, patterns)
	})

	t.Run("character class pattern is valid", func(t *testing.T) {
		t.Parallel()

		patterns, err := ParseGlobPatterns("test[0-9].go")

		assert.NoError(t, err)
		assert.Equal(t, []string{"test[0-9].go"}, patterns)
	})

	t.Run("empty element rejected with exact message", func(t *testing.T) {
		t.Parallel()

		for _, value := range []string{",", "*.yaml,", ",*.yaml", "*.yaml,,Dockerfile", "*.yaml, ,Dockerfile"} {
			_, err := ParseGlobPatterns(value)

			assert.Error(t, err)
			assert.True(t, IsSchemaError(err))
			assert.Equal(t, `empty glob pattern element`, err.Error())
			assert.Equal(t, `expected comma-separated patterns like "Makefile,Dockerfile" or "*.yaml"`, errlines.Note(err))
		}
	})

	t.Run("forward path separator rejected with exact message", func(t *testing.T) {
		t.Parallel()

		_, err := ParseGlobPatterns("src/*.go")

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `glob pattern "src/*.go" must not contain path separators`, err.Error())
		assert.Equal(t, `patterns match file names during completion traversal`, errlines.Note(err))
	})

	t.Run("backslash path separator rejected with exact message", func(t *testing.T) {
		t.Parallel()

		_, err := ParseGlobPatterns(`Make\file`)

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, "glob pattern \"Make\\\\file\" must not contain path separators", err.Error())
		assert.Equal(t, "patterns match file names during completion traversal", errlines.Note(err))
	})

	t.Run("malformed pattern rejected with exact message", func(t *testing.T) {
		t.Parallel()

		for _, value := range []string{"[", "a[b", "*[a-"} {
			_, err := ParseGlobPatterns(value)

			assert.Error(t, err)
			assert.True(t, IsSchemaError(err))
			assert.IsError(t, err, filepath.ErrBadPattern)
			assert.Equal(t, `glob pattern "`+value+`" is malformed: syntax error in pattern`, err.Error())
		}
	})
}

func TestValidateConfigFileConfigTag(t *testing.T) {
	t.Parallel()

	t.Run("config dash tag accepted", func(t *testing.T) {
		t.Parallel()

		err := ValidateConfigFileConfigTag(reflect.StructTag(`config:"-"`))

		assert.NoError(t, err)
	})

	t.Run("multi tag accepted", func(t *testing.T) {
		t.Parallel()

		err := ValidateConfigFileConfigTag(reflect.StructTag(`multi:"true"`))

		assert.NoError(t, err)
	})

	t.Run("non-dash value rejected with exact message", func(t *testing.T) {
		t.Parallel()

		err := ValidateConfigFileConfigTag(reflect.StructTag(`config:"server"`))

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `tag "config" on config file flag must be "-", got "server"`, err.Error())
	})
}

func TestParseBootstrapTag(t *testing.T) {
	t.Parallel()

	t.Run("absent", func(t *testing.T) {
		t.Parallel()

		bootstrap, err := parseBootstrapTag(reflect.StructTag(``), "", &Options{})

		assert.NoError(t, err)
		assert.False(t, bootstrap)
	})

	t.Run("requires Bootstrapper", func(t *testing.T) {
		t.Parallel()

		_, err := parseBootstrapTag(reflect.StructTag(`bootstrap:"true"`), "", &Options{})

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `tag "bootstrap" requires the command or an ancestor command to implement conga.Bootstrapper`, err.Error())
		assert.Equal(t, `implement Bootstrap(ctx context.Context, b *conga.Bootstrap) error`, errlines.Hint(err))
	})

	t.Run("rejects feature combination", func(t *testing.T) {
		t.Parallel()

		_, err := parseBootstrapTag(reflect.StructTag(`bootstrap:"true"`), "strict", &Options{HasBootstrapper: true})

		assert.Error(t, err)
		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `tag "bootstrap" cannot be combined with tag "feature"`, err.Error())
		assert.Equal(t, `the bootstrap phase runs before feature gates are resolved`, errlines.Note(err))
	})

	t.Run("accepted with Bootstrapper", func(t *testing.T) {
		t.Parallel()

		bootstrap, err := parseBootstrapTag(reflect.StructTag(`bootstrap:""`), "", &Options{HasBootstrapper: true})

		assert.NoError(t, err)
		assert.True(t, bootstrap)
	})
}

func TestDefaultArgName(t *testing.T) {
	t.Parallel()

	t.Run("name tag wins", func(t *testing.T) {
		t.Parallel()

		name := DefaultArgName("TargetFile", reflect.StructTag(`name:"target"`))

		assert.Equal(t, "target", name)
	})

	t.Run("absent name tag yields kebab case placeholder", func(t *testing.T) {
		t.Parallel()

		name := DefaultArgName("TargetFile", reflect.StructTag(``))

		assert.Equal(t, "<target-file>", name)
	})
}

func TestIsBootstrapType(t *testing.T) {
	t.Parallel()

	allowed := []reflect.Type{
		reflect.TypeFor[string](),
		reflect.TypeFor[bool](),
		reflect.TypeFor[int](),
		reflect.TypeFor[uint64](),
		reflect.TypeFor[float64](),
		reflect.TypeFor[[]string](),
		reflect.TypeFor[map[string]string](),
		reflect.TypeFor[map[int][]bool](),
	}
	for _, targetType := range allowed {
		assert.True(t, isBootstrapType(targetType), targetType.String())
	}

	rejected := []reflect.Type{
		reflect.TypeFor[*string](),
		reflect.TypeFor[struct{}](),
		reflect.TypeFor[[]struct{}](),
		reflect.TypeFor[map[string]struct{}](),
		reflect.TypeFor[selfReferentialSlice](),
		reflect.TypeFor[selfReferentialMap](),
	}
	for _, targetType := range rejected {
		assert.False(t, isBootstrapType(targetType), targetType.String())
	}
}

func TestSchemaError_FormattingAndUnwrap(t *testing.T) {
	t.Parallel()

	t.Run("owner prefixes the message and the hint stays separate", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "bad schema", schemaError("bad schema").Error())
		assert.Equal(t, "bad schema", schemaError("bad schema").withHint("fix it").Error())
		assert.Equal(t, "fix it", schemaError("bad schema").withHint("fix it").Hint())
		assert.Equal(t, "struct CLI: runner not implemented", schemaError("runner not implemented").
			ownedBy("CLI", "").
			withHint("implement Run").Error())
		assert.Equal(t, "struct CLI field Port: bad flag", schemaError("bad flag").ownedBy("CLI", "Port").withHint("try this").Error())
	})

	t.Run("note and hint stay separate from the message", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "bad schema", schemaError("bad schema").withNote("why it fails").Error())
		assert.Equal(t, "why it fails", schemaError("bad schema").withNote("why it fails").Note())

		err := schemaError("bad flag").
			ownedBy("CLI", "Port").
			withHint("fix it").
			withNote("why it fails")

		assert.Equal(t, "struct CLI field Port: bad flag", err.Error())
		assert.Equal(t, "why it fails", err.Note())
		assert.Equal(t, "fix it", err.Hint())
	})

	t.Run("accessors split the message, note, and hint", func(t *testing.T) {
		t.Parallel()

		err := schemaError("bad flag").ownedBy("CLI", "Port").withNote("why it fails").withHint("fix it")

		assert.Equal(t, "struct CLI field Port: bad flag", err.Message())
		assert.Equal(t, "why it fails", err.Note())
		assert.Equal(t, "fix it", err.Hint())
	})

	t.Run("WithOwner sets owner once and leaves owned error unchanged", func(t *testing.T) {
		t.Parallel()

		assertx.Nil(t, WithOwner(nil, "CLI", "Port"))

		unowned := schemaError("bad flag").withHint("fix it")
		owned := WithOwner(unowned, "CLI", "Port")
		assert.Equal(t, "struct CLI field Port: bad flag", owned.Error())
		assert.Equal(t, "fix it", errlines.Hint(owned))
		assert.Equal(t, "bad flag", unowned.Error())
		assert.Equal(t, "fix it", errlines.Hint(unowned))

		stillOwned := WithOwner(owned, "Other", "Field")
		assert.Equal(t, "struct CLI field Port: bad flag", stillOwned.Error())
		assert.Equal(t, "fix it", errlines.Hint(stillOwned))

		plainCause := errors.New("raw error")
		wrapped := WithOwner(plainCause, "CLI", "Port")
		assert.True(t, IsSchemaError(wrapped))
		assert.IsError(t, wrapped, plainCause)
		assert.Equal(t, "struct CLI field Port: raw error", wrapped.Error())
	})

	t.Run("Unwrap returns nil when there is no cause", func(t *testing.T) {
		t.Parallel()

		err := schemaError("bad flag").ownedBy("CLI", "Port").withHint("fix it")
		assertx.NoErrorCause(t, err)
	})

	t.Run("feature default and enum preserve real cause through Unwrap", func(t *testing.T) {
		t.Parallel()

		badDefault := ValidateFeatureFieldTags(&FeatureField{Name: "depth", IsInt: true, Enum: []string{"1"}}, reflect.StructTag(`enum:"1" default:"02"`))
		assert.True(t, IsSchemaError(badDefault))
		assertx.ErrorAs[*intx.Error](t, badDefault)
		assert.Equal(t, `invalid default "02" for feature "depth"`, badDefault.Error())
		assert.Equal(t, `a leading zero is only valid as part of a base prefix (0b, 0o, 0x)`, errlines.Note(badDefault))
		assert.Equal(t, "", errlines.Hint(badDefault))

		badEnum := ValidateFeatureFieldTags(&FeatureField{Name: "depth", IsInt: true}, reflect.StructTag(`enum:"abc"`))
		assert.True(t, IsSchemaError(badEnum))
		assertx.ErrorAs[*intx.Error](t, badEnum)
		assert.Equal(t, `invalid feature enum value "abc"`, badEnum.Error())
		assert.Equal(t, "must be an integer", errlines.Note(badEnum))
	})
}

type tagPiecesError struct {
	message string
	note    string
	hint    string
}

func (e *tagPiecesError) Error() string { return e.message }
func (e *tagPiecesError) Note() string  { return e.note }
func (e *tagPiecesError) Hint() string  { return e.hint }

func TestParseStrictStringTag_PreservesNoteAndHint(t *testing.T) {
	t.Parallel()

	cause := &tagPiecesError{
		message: "unknown unit",
		note:    "accepted units: B, kB",
		hint:    "use B or kB",
	}

	_, _, err := ParseStrictStringTag(reflect.StructTag(`units:"bad"`), TagSpec{
		Name: "units",
		Kind: TagKindString,
		Validate: func(string) error {
			return cause
		},
	})

	assert.True(t, IsSchemaError(err))
	assert.IsError(t, err, cause)
	assert.Equal(t, `tag "units": unknown unit`, err.Error())

	schemaErr := assertx.ErrorAs[*SchemaError](t, err)
	assert.Equal(t, "accepted units: B, kB", schemaErr.Note())
	assert.Equal(t, "use B or kB", schemaErr.Hint())
}

func TestValidateScalarRange_BoundErrors(t *testing.T) {
	t.Parallel()

	type Float32 float32

	tests := []struct {
		name     string
		elemType reflect.Type
		raw      string
		message  string
		cause    error
	}{
		{
			name:     "integer syntax",
			elemType: reflect.TypeFor[int](),
			raw:      "banana",
			message:  `range min bound "banana" is not a valid int`,
			cause:    strconv.ErrSyntax,
		},
		{
			name:     "float syntax",
			elemType: reflect.TypeFor[float64](),
			raw:      "abc",
			message:  `range min bound "abc" is not a valid float64`,
			cause:    strconv.ErrSyntax,
		},
		{
			name:     "integer out of range",
			elemType: reflect.TypeFor[int](),
			raw:      "99999999999999999999",
			message:  `range min bound "99999999999999999999" is out of range for int`,
			cause:    strconv.ErrRange,
		},
		{
			name:     "float32 out of range",
			elemType: reflect.TypeFor[Float32](),
			raw:      "1e39",
			message:  `range min bound "1e39" is out of range for float32`,
			cause:    strconv.ErrRange,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rangeSpec := &Range{MinStr: test.raw, HasMin: true}

			err := validateRangeSpec(rangeSpec, test.elemType, nil, nil)

			assert.True(t, IsSchemaError(err))
			assert.Equal(t, test.message, err.Error())
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.IsError(t, err, test.cause)
		})
	}

	t.Run("duration unit", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{MinStr: "1x", HasMin: true}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[time.Duration](), nil, nil)

		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `invalid duration min bound "1x"`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.Equal(t, `time: unknown unit "x" in duration "1x"`, errors.Unwrap(err).Error())
	})

	t.Run("integer leading zero", func(t *testing.T) {
		t.Parallel()

		rangeSpec := &Range{MinStr: "07", HasMin: true}

		err := validateRangeSpec(rangeSpec, reflect.TypeFor[int](), nil, nil)

		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `range min bound "07" is not a valid int`, err.Error())
		assert.Equal(t, "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		cause := assertx.ErrorAs[*intx.Error](t, err)
		assert.Equal(t, intx.KindLeadingZero, cause.Kind)
	})
}

func TestBoundError_TextDialectNotes(t *testing.T) {
	t.Parallel()

	t.Run("the parser's note and hint show through", func(t *testing.T) {
		t.Parallel()

		cause := noteHintCauseError{}
		err := boundError("byte size", "min", "5XB", cause)

		assert.Equal(t, `invalid byte size min bound "5XB"`, err.Error())
		assert.Equal(t, "cause note", err.Note())
		assert.Equal(t, "cause hint", err.Hint())
		assert.IsError(t, err, cause)
	})

	t.Run("a parser with no note supplies its message", func(t *testing.T) {
		t.Parallel()

		cause := errors.New("not a temperature")
		err := boundError("value", "max", "hot", cause)

		assert.Equal(t, `invalid value max bound "hot"`, err.Error())
		assert.Equal(t, "not a temperature", err.Note())
		assert.Equal(t, "", err.Hint())
		assert.IsError(t, err, cause)
	})
}

func TestCountBoundError_KeepsItsCause(t *testing.T) {
	t.Parallel()

	t.Run("a leading zero takes the integer syntax's note", func(t *testing.T) {
		t.Parallel()

		err := ValidateCountRangeSpec(&Range{MinStr: "07", HasMin: true}, "len")

		assert.Equal(t, `invalid len min bound "07"`, err.Error())
		assert.Equal(t, "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		assertx.ErrorAs[*intx.Error](t, err)
	})

	t.Run("any other failure says what a bound must be", func(t *testing.T) {
		t.Parallel()

		err := ValidateCountRangeSpec(&Range{MaxStr: "-1", HasMax: true}, "items")

		assert.Equal(t, `invalid items max bound "-1"`, err.Error())
		assert.Equal(t, "must be a non-negative integer", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))
		assert.IsError(t, err, strconv.ErrSyntax)
	})
}

func TestIntegerEnumDecimal_KeepsItsCause(t *testing.T) {
	t.Parallel()

	t.Run("out of range", func(t *testing.T) {
		t.Parallel()

		_, err := integerEnumDecimal("300", reflect.TypeFor[uint8]())

		assert.Equal(t, "enum value \"300\" is out of range for uint8", err.Error())
		assert.IsError(t, err, strconv.ErrRange)
	})

	t.Run("syntax", func(t *testing.T) {
		t.Parallel()

		_, err := integerEnumDecimal("07", reflect.TypeFor[int]())

		assert.Equal(t, "enum value \"07\" is not a valid int", err.Error())
		assert.Equal(t, "a leading zero is only valid as part of a base prefix (0b, 0o, 0x)", errlines.Note(err))
		assert.Equal(t, "", errlines.Hint(err))

		assertx.ErrorAs[*intx.Error](t, err)
	})
}

// noteHintCauseError is an error that supplies a note and a hint.
type noteHintCauseError struct{}

func (noteHintCauseError) Error() string { return "cause" }
func (noteHintCauseError) Note() string  { return "cause note" }
func (noteHintCauseError) Hint() string  { return "cause hint" }

// noteHinter mirrors conga.Noter and conga.Hinter, which this package cannot
// import.
type noteHinter interface {
	error
	Note() string
	Hint() string
}

func TestSchemaError_PiecesReachTheCause(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		err      *SchemaError
		wantNote string
		wantHint string
	}{
		{
			name:     "own values win",
			err:      schemaError("bad").withNote("own note").withHint("own hint").withCause(noteHintCauseError{}),
			wantNote: "own note",
			wantHint: "own hint",
		},
		{
			name:     "own empty, the cause supplies them",
			err:      schemaError("bad").withCause(noteHintCauseError{}),
			wantNote: "cause note",
			wantHint: "cause hint",
		},
		{
			name:     "own note only, the cause supplies the hint",
			err:      schemaError("bad").withNote("own note").withCause(noteHintCauseError{}),
			wantNote: "own note",
			wantHint: "cause hint",
		},
		{
			name: "both empty",
			err:  schemaError("bad").withCause(errors.New("plain")),
		},
		{
			name: "no cause",
			err:  schemaError("bad"),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, "bad", test.err.Error())
			assert.Equal(t, test.wantNote, test.err.Note())
			assert.Equal(t, test.wantHint, test.err.Hint())

			found := assertx.ErrorAs[noteHinter](t, test.err)
			assert.Equal(t, test.wantNote, found.Note())
			assert.Equal(t, test.wantHint, found.Hint())

			assert.Equal(t, test.wantNote, errlines.Note(test.err))
			assert.Equal(t, test.wantHint, errlines.Hint(test.err))
		})
	}
}

func TestWithOwner_KeepsTheCausesPieces(t *testing.T) {
	t.Parallel()

	err := WithOwner(noteHintCauseError{}, "CLI", "Port")

	assert.Equal(t, "struct CLI field Port: cause", err.Error())
	assert.Equal(t, "cause note", errlines.Note(err))
	assert.Equal(t, "cause hint", errlines.Hint(err))
	assert.IsError(t, err, noteHintCauseError{})
}

type namedPort uint16

type namedPortText uint16

func (p *namedPortText) UnmarshalText(text []byte) error {
	parsed, err := strconv.ParseUint(string(text), 10, 16)
	if err != nil {
		return err
	}

	*p = namedPortText(parsed)

	return nil
}

func TestValidateRangeSpec_NumericBoundMessages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		typeName string
		elemType reflect.Type
		width    string // first bound above the type's width
	}{
		{typeName: "int", elemType: reflect.TypeFor[int](), width: "9223372036854775808"},
		{typeName: "int8", elemType: reflect.TypeFor[int8](), width: "128"},
		{typeName: "int16", elemType: reflect.TypeFor[int16](), width: "32768"},
		{typeName: "int32", elemType: reflect.TypeFor[int32](), width: "2147483648"},
		{typeName: "int64", elemType: reflect.TypeFor[int64](), width: "9223372036854775808"},
		{typeName: "uint", elemType: reflect.TypeFor[uint](), width: "18446744073709551616"},
		{typeName: "uint8", elemType: reflect.TypeFor[uint8](), width: "256"},
		{typeName: "uint16", elemType: reflect.TypeFor[uint16](), width: "65536"},
		{typeName: "uint32", elemType: reflect.TypeFor[uint32](), width: "4294967296"},
		{typeName: "uint64", elemType: reflect.TypeFor[uint64](), width: "18446744073709551616"},
		{typeName: "float32", elemType: reflect.TypeFor[float32](), width: "1e39"},
		{typeName: "float64", elemType: reflect.TypeFor[float64](), width: "1e309"},
		{typeName: "uint16", elemType: reflect.TypeFor[namedPort](), width: "70000"},
	}

	for _, test := range tests {
		for _, side := range []string{"min", "max"} {
			rangeFor := func(raw string) *Range {
				if side == "min" {
					return &Range{MinStr: raw, HasMin: true}
				}

				return &Range{MaxStr: raw, HasMax: true}
			}

			t.Run(test.typeName+"/"+test.elemType.Name()+"/"+side+"/width only", func(t *testing.T) {
				t.Parallel()

				err := validateRangeSpec(rangeFor(test.width), test.elemType, nil, nil)

				assert.True(t, IsSchemaError(err))
				assert.Equal(t, `range `+side+` bound "`+test.width+`" is out of range for `+test.typeName, err.Error())
				assert.Equal(t, "", errlines.Note(err))
				assert.Equal(t, "", errlines.Hint(err))
				assert.IsError(t, err, strconv.ErrRange)
			})

			t.Run(test.typeName+"/"+test.elemType.Name()+"/"+side+"/beyond 64 bits", func(t *testing.T) {
				t.Parallel()

				err := validateRangeSpec(rangeFor("1e999999"), test.elemType, nil, nil)

				assert.True(t, IsSchemaError(err))

				if strings.HasPrefix(test.typeName, "float") {
					assert.Equal(t, `range `+side+` bound "1e999999" is out of range for `+test.typeName, err.Error())
					assert.IsError(t, err, strconv.ErrRange)

					return
				}

				assert.Equal(t, `range `+side+` bound "1e999999" is not a valid `+test.typeName, err.Error())
				assert.IsError(t, err, strconv.ErrSyntax)
			})

			t.Run(test.typeName+"/"+test.elemType.Name()+"/"+side+"/invalid", func(t *testing.T) {
				t.Parallel()

				err := validateRangeSpec(rangeFor("abc"), test.elemType, nil, nil)

				assert.True(t, IsSchemaError(err))
				assert.Equal(t, `range `+side+` bound "abc" is not a valid `+test.typeName, err.Error())
				assert.Equal(t, "", errlines.Note(err))
				assert.IsError(t, err, strconv.ErrSyntax)
			})
		}
	}
}

func TestValidateRangeSpec_UnsignedNegativeBound(t *testing.T) {
	t.Parallel()

	err := validateRangeSpec(&Range{MinStr: "-1", HasMin: true}, reflect.TypeFor[uint16](), nil, nil)

	assert.True(t, IsSchemaError(err))
	assert.Equal(t, `range min bound "-1" is not a valid uint16`, err.Error())
	assert.IsError(t, err, strconv.ErrSyntax)
}

func TestValidateRangeSpec_BoundBeyondFieldWidthIsRejected(t *testing.T) {
	t.Parallel()

	err := validateRangeSpec(&Range{MinStr: "0", MaxStr: "300", HasMin: true, HasMax: true}, reflect.TypeFor[int8](), nil, nil)

	assert.True(t, IsSchemaError(err))
	assert.Equal(t, `range max bound "300" is out of range for int8`, err.Error())

	err = validateRangeSpec(&Range{MinStr: "0", MaxStr: "127", HasMin: true, HasMax: true}, reflect.TypeFor[int8](), nil, nil)

	assert.NoError(t, err)
}

func TestValidateRangeSpec_DurationBounds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		rawMin  string
		rawMax  string
		message string
		note    string
		isRange bool
	}{
		{name: "max overflow", rawMax: "9999999999h", message: `duration max bound "9999999999h" is out of range`, note: "max 2562047h47m16.854775807s", isRange: true},
		{name: "min overflow", rawMin: "-9999999999h", message: `duration min bound "-9999999999h" is out of range`, note: "min -2562047h47m16.854775808s", isRange: true},
		{name: "several components", rawMax: "9999999999h30m", message: `duration max bound "9999999999h30m" is out of range`, note: "max 2562047h47m16.854775807s", isRange: true},
		{name: "unit error", rawMin: "1x", message: `invalid duration min bound "1x"`},
		{name: "missing unit", rawMax: "30", message: `invalid duration max bound "30"`},
		{name: "invalid", rawMax: "invalid", message: `invalid duration max bound "invalid"`},
		{name: "unknown unit wins over overflow", rawMax: "99999999999999999999x", message: `invalid duration max bound "99999999999999999999x"`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rangeSpec := &Range{MinStr: test.rawMin, MaxStr: test.rawMax, HasMin: test.rawMin != "", HasMax: test.rawMax != ""}

			err := validateRangeSpec(rangeSpec, reflect.TypeFor[time.Duration](), nil, nil)

			assert.True(t, IsSchemaError(err))
			assert.Equal(t, test.message, err.Error())
			assert.Equal(t, test.note, errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Equal(t, test.isRange, errors.Is(err, strconv.ErrRange))
		})
	}
}

func TestValidateRangeSpec_CustomTextBoundOverflow(t *testing.T) {
	t.Parallel()

	t.Run("a parser error that overflows is out of range", func(t *testing.T) {
		t.Parallel()

		err := validateRangeSpec(&Range{MaxStr: "70000", HasMax: true}, reflect.TypeFor[namedPortText](), nil, nil)

		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `value max bound "70000" is out of range`, err.Error())
		assert.Equal(t, "", errlines.Note(err))
		assert.IsError(t, err, strconv.ErrRange)
	})

	t.Run("a syntax failure keeps the invalid wording", func(t *testing.T) {
		t.Parallel()

		err := validateRangeSpec(&Range{MaxStr: "x", HasMax: true}, reflect.TypeFor[namedPortText](), nil, nil)

		assert.True(t, IsSchemaError(err))
		assert.Equal(t, `invalid value max bound "x"`, err.Error())
		assert.Equal(t, `strconv.ParseUint: parsing "x": invalid syntax`, errlines.Note(err))
	})
}

func TestValidateCountRangeSpec_OverflowNamesInt(t *testing.T) {
	t.Parallel()

	for _, tagName := range []string{"len", "items"} {
		t.Run(tagName, func(t *testing.T) {
			t.Parallel()

			err := ValidateCountRangeSpec(&Range{MaxStr: "99999999999999999999", HasMax: true}, tagName)

			assert.True(t, IsSchemaError(err))
			assert.Equal(t, tagName+` max bound "99999999999999999999" is out of range for int`, err.Error())
			assert.Equal(t, "", errlines.Note(err))
			assert.IsError(t, err, strconv.ErrRange)
		})
	}

	t.Run("other failures keep the note", func(t *testing.T) {
		t.Parallel()

		err := ValidateCountRangeSpec(&Range{MaxStr: "-1", HasMax: true}, "len")

		assert.Equal(t, `invalid len max bound "-1"`, err.Error())
		assert.Equal(t, "must be a non-negative integer", errlines.Note(err))
	})
}

func TestIntegerEnumDecimal_NamesTheBasicType(t *testing.T) {
	t.Parallel()

	_, err := integerEnumDecimal("70000", reflect.TypeFor[namedPort]())

	assert.True(t, IsSchemaError(err))
	assert.Equal(t, `enum value "70000" is out of range for uint16`, err.Error())
	assert.IsError(t, err, strconv.ErrRange)

	_, err = integerEnumDecimal("abc", reflect.TypeFor[namedPort]())

	assert.Equal(t, `enum value "abc" is not a valid uint16`, err.Error())
}

func TestDurationOverflow(t *testing.T) {
	t.Parallel()

	overflowing := []string{"9999999999h", "-9999999999h", "+9999999999h", "9999999999h30m", "1h9999999999h", "9223372036854775808ns", "99999999999999999999.s", "99999999999999999999µs", "99999999999999999999μs", "9999999999.5h", "10000000.12345678h"}
	for _, raw := range overflowing {
		t.Run("overflow "+raw, func(t *testing.T) {
			t.Parallel()

			overflow := DurationOverflow(raw)

			assertx.NotNil(t, overflow)
			assert.Equal(t, `value `+strconv.Quote(raw)+` is out of range`, overflow.Error())
			assert.IsError(t, overflow, strconv.ErrRange)
		})
	}

	notOverflowing := []string{"", "-", "+", ".", "1x", "30", "invalid", "99999999999999999999x", "99999999999999999999", "1h30", ".s", "1h 30m", "1h-30m", "9999999999h x", "5s", "1h30m", ".5s", "1.s", "1µs", "1μs", "0"}
	for _, raw := range notOverflowing {
		t.Run("not overflow "+raw, func(t *testing.T) {
			t.Parallel()

			assertx.Nil(t, DurationOverflow(raw))
		})
	}

	assert.Equal(t, "max 2562047h47m16.854775807s", DurationOverflow("9999999999h").Note())
	assert.Equal(t, "min -2562047h47m16.854775808s", DurationOverflow("-9999999999h").Note())
	assert.Equal(t, "max "+time.Duration(math.MaxInt64).String(), DurationOverflow("9999999999h").Note())
}

// registeredStub is a string-kind type with no UnmarshalText, standing in for
// a type the app registered a parser for.
type registeredStub string

// stubFlag is a flag container double for Build in this package.
type stubFlag[T any] struct {
	//nolint:unused // read reflectively by extractGenericType
	value T
}

func (s *stubFlag[T]) stubClassification() container.Classification {
	return container.Classification{Kind: container.KindFlag}
}

type stubClassified interface {
	stubClassification() container.Classification
}

func classifyStub(fieldAddress any) container.Classification {
	classified, ok := fieldAddress.(stubClassified)
	if !ok {
		return container.Classification{}
	}

	return classified.stubClassification()
}

type registeredPointerRoot struct {
	Value   stubFlag[registeredStub]
	Pointer stubFlag[*registeredStub]
	List    stubFlag[[]*registeredStub]
	Mapped  stubFlag[map[string]*registeredStub]
}

func TestBuild_RegisteredParserSeesThroughPointers(t *testing.T) {
	t.Parallel()

	registeredType := reflect.TypeFor[registeredStub]()

	assertPointerFlags := func(t *testing.T, root *Command, want bool, noun string) {
		t.Helper()

		for _, name := range []string{"value", "pointer", "list", "mapped"} {
			flag := findFlag(root, name)

			assertx.NotNil(t, flag, "flag %s", name)
			assert.Equal(t, want, flag.RegisteredParser, name)
			assert.Equal(t, noun, FlagTypeNoun(flag), name)
		}
	}

	t.Run("registered value type", func(t *testing.T) {
		t.Parallel()

		// Like the app lookup, the stub knows the registered type itself only.
		options := Options{
			ClassifyContainer: classifyStub,
			HasTypeParser:     func(candidate reflect.Type) bool { return candidate == registeredType },
		}

		root, err := Build(&registeredPointerRoot{}, "app", options)

		assert.NoError(t, err)
		assertPointerFlags(t, root, true, "registered stub")
	})

	t.Run("nothing registered", func(t *testing.T) {
		t.Parallel()

		options := Options{
			ClassifyContainer: classifyStub,
			HasTypeParser:     func(reflect.Type) bool { return false },
		}

		root, err := Build(&registeredPointerRoot{}, "app", options)

		assert.NoError(t, err)
		assertPointerFlags(t, root, false, "string")
	})
}

func findFlag(command *Command, name string) *Flag {
	for _, flag := range command.Flags {
		if flag.Name == name {
			return flag
		}
	}

	return nil
}

func TestValidateRangeSpec_EqualBoundsAndNilTarget(t *testing.T) {
	t.Parallel()

	t.Run("equal min and max bounds accepted", func(t *testing.T) {
		t.Parallel()

		err := validateRangeSpec(&Range{MinStr: "5", MaxStr: "5", HasMin: true, HasMax: true}, reflect.TypeFor[int](), nil, nil)

		assert.NoError(t, err)
	})

	t.Run("nil target type returns nil", func(t *testing.T) {
		t.Parallel()

		err := validateRangeSpec(&Range{MinStr: "1", HasMin: true}, nil, nil, nil)

		assert.NoError(t, err)
	})
}

func TestParseStructTagKeys_MissingValueQuote(t *testing.T) {
	t.Parallel()

	_, err := parseStructTagKeys(reflect.StructTag("name:"))

	assert.Error(t, err)
	assert.True(t, IsSchemaError(err))
	assert.Equal(t, `malformed struct tag "name:"`, err.Error())
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
}

func TestValidateRangeSpec_NaNBound(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		elemType reflect.Type
		side     string
		raw      string
		expected string
	}{
		{"float64 min", reflect.TypeFor[float64](), "min", "NaN", `range min bound "NaN" is not a number`},
		{"float64 max", reflect.TypeFor[float64](), "max", "nan", `range max bound "nan" is not a number`},
		{"float64 exact", reflect.TypeFor[float64](), "exact", "NaN", `range min bound "NaN" is not a number`},
		{"float32 min", reflect.TypeFor[float32](), "min", "NaN", `range min bound "NaN" is not a number`},
		{"float32 max", reflect.TypeFor[float32](), "max", "nan", `range max bound "nan" is not a number`},
		{"float32 exact", reflect.TypeFor[float32](), "exact", "NaN", `range min bound "NaN" is not a number`},
		{"Ratio min", reflect.TypeFor[Ratio](), "min", "NaN%", `range min bound "NaN%" is not a number`},
		{"Ratio max", reflect.TypeFor[Ratio](), "max", "NaN%", `range max bound "NaN%" is not a number`},
		{"Ratio exact", reflect.TypeFor[Ratio](), "exact", "NaN%", `range min bound "NaN%" is not a number`},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var rangeSpec *Range

			switch test.side {
			case "min":
				rangeSpec = &Range{MinStr: test.raw, HasMin: true}
			case "max":
				rangeSpec = &Range{MaxStr: test.raw, HasMax: true}
			default:
				rangeSpec = &Range{MinStr: test.raw, MaxStr: test.raw, HasMin: true, HasMax: true}
			}

			err := validateRangeSpec(rangeSpec, test.elemType, nil, nil)

			assert.True(t, IsSchemaError(err))
			assert.Equal(t, test.expected, err.Error())
			assert.Equal(t, "", errlines.Note(err))
			assert.Equal(t, "", errlines.Hint(err))
			assert.Zero(t, errlines.Origins(err))
		})
	}
}
