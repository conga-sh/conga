package conga_test

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/hcl"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/decoder/yaml"
	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/network"
	"github.com/conga-sh/conga/predict"
)

// The command tree that FuzzAppArgs, FuzzCompletionOffers and
// FuzzCompletionMissing run. A schema that does not build would let every one
// of them pass on nothing, so each fails on a *spec.SchemaError.
type fuzzCLI struct {
	Verbose conga.Counter            `short:"v"`
	Quiet   conga.OptionalFlag[bool] `negatable:"true" short:"q"`
	Num     conga.OptionalFlag[int]  `range:"-5..5"    short:"n"`
	Ptr     conga.OptionalFlag[*conga.ByteSize]
	Tags    conga.OptionalFlag[[]string] `short:"T"`
	Lim     conga.OptionalFlag[map[string]int]
	Env     conga.OptionalFlag[string]   `default:"dev"   enum:"dev,prod" short:"e"`
	Envs    conga.OptionalFlag[[]string] `enum:"dev,prod"`
	Size    conga.OptionalFlag[conga.ByteSize]

	Store conga.Command[fuzzStore] `aliases:"st"`
	Exec  conga.Command[fuzzExec]
	Copy  conga.Command[fuzzCopy]
}

type fuzzStore struct {
	Mid conga.OptionalFlag[string] `enum:"m1,m2" short:"m"`

	Get conga.Command[fuzzGet] `implicit:"true"`
	Put conga.Command[fuzzPut]
}

type fuzzGet struct {
	noopRunner

	Dir conga.OptionalFlag[string]  `enum:"d1,d2" short:"d"`
	Key conga.OptionalArg[[]string] `enum:"f1,f2"`
}

type fuzzPut struct {
	noopRunner

	File   conga.RequiredArg[string] `enum:"f1,f2"`
	Extra  conga.DashArgs
	Method conga.RequiredFlag[network.HTTPMethod]
}

type fuzzExec struct {
	noopRunner

	Tag  conga.OptionalFlag[string] `enum:"t1,t2" short:"t"`
	Rest conga.RawArgs
}

type fuzzCopy struct {
	noopRunner

	Src  conga.RequiredArg[int]
	Rest conga.OptionalArg[map[string]int]
}

// fuzzEnumValues lists every enum value in fuzzCLI.
//
//nolint:gochecknoglobals // static table shared by the targets
var fuzzEnumValues = []string{"dev", "prod", "m1", "m2", "d1", "d2", "f1", "f2", "t1", "t2"}

// fuzzVocabulary holds the words a generated command line is made of. Random
// bytes almost never form the name of a command or flag.
//
//nolint:gochecknoglobals // static table shared by the targets
var fuzzVocabulary = []string{
	"store", "st", "get", "put", "exec", "copy",
	"--verbose", "-v", "-vq", "-vvn",
	"--quiet", "--no-quiet", "-q", "--quiet=false",
	"--num", "--num=3", "-n", "-n=9", "-n-5",
	"--ptr", "--ptr=3KiB", "1h",
	"--tags", "--tags=a,b", "-T", "a,b",
	"--lim", "--lim=a=1", "a=1", "a=x",
	"--env", "--env=prod", "-e", "-edev", "dev", "prod",
	"--envs", "--envs=dev,", "dev,",
	"--size", "1KiB",
	"--dir", "-d", "d1",
	"--mid", "-m", "m1", "f1",
	"--method", "get", "--method=POST",
	"--tag", "-t", "t1",
	"--", "-", "-5", "7", "",
	"--help", "--help=false", "-h", "--why", "--why=json", "--version", "help", "version",
	"--bad", "-Z", "--=", "-=", "---", "=",
	"--completion", "bash",
}

// fuzzCommandLine builds a command line of at most eight words. Each byte of
// program picks a word of the vocabulary, or inserts raw as a word, as a flag
// name or as the value of --num.
func fuzzCommandLine(program []byte, raw string) []string {
	if len(program) > 8 {
		program = program[:8]
	}

	words := make([]string, 0, len(program))

	for _, choice := range program {
		switch {
		case int(choice) < len(fuzzVocabulary):
			words = append(words, fuzzVocabulary[choice])
		case choice%3 == 0:
			words = append(words, "--num="+raw)
		case choice%3 == 1:
			words = append(words, "--"+raw)
		default:
			words = append(words, raw)
		}
	}

	return words
}

func addCommandLineSeeds(f *testing.F) {
	f.Helper()

	// The bytes pick words of fuzzVocabulary. A byte past its end inserts raw.
	f.Add([]byte{0, 2, 41, 43}, "x")              // store get --dir d1
	f.Add([]byte{0, 3, 47, 48, 49, 54, 200}, "é") // store put f1 --method get -- é
	f.Add([]byte{4, 51, 53, 255}, "a b")          // exec --tag t1 "--num=a b"
	f.Add([]byte{14, 60}, "")                     // --num --help=false
	f.Add([]byte{5, 57, 28}, "\n")                // copy 7 a=1
	f.Add([]byte{0, 44, 46, 2}, "x")              // store --mid m1 get
	f.Add([]byte{66}, "\"")                       // version
	f.Add([]byte{71}, "\x00")                     // ---
}

func newFuzzApp(args []string) *conga.App[fuzzCLI] {
	var buffer bytes.Buffer

	return conga.New[fuzzCLI]().
		Name("app").
		Version("1").
		HelpShortFlag('h').
		EnableCompletion().
		EnableWhy().
		Stdin(strings.NewReader("in")).
		Stdout(&buffer).
		Stderr(&buffer).
		ExitFunc(func(int) {}).
		Args(args)
}

// runFuzzLine runs args and fails when the schema does not build.
func runFuzzLine(t *testing.T, args []string) error {
	t.Helper()

	app := newFuzzApp(args)

	err := app.RunContext(t.Context())
	assert.False(t, spec.IsSchemaError(err), "%v", err)

	return err
}

// printsScript reports whether args ask for a completion script, which the
// built-in prints instead of running the line.
func printsScript(args []string) bool {
	return slices.ContainsFunc(args, func(word string) bool {
		return strings.HasPrefix(word, "--completion")
	})
}

// lineHolds reports whether value already appears in a word of args.
func lineHolds(args []string, value string) bool {
	return value != "" && slices.ContainsFunc(args, func(word string) bool {
		return strings.Contains(word, value)
	})
}

// joinedErrors counts the errors that err joins, and 1 for a single error.
func joinedErrors(err error) int {
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return 1
	}

	count := 0
	for _, member := range joined.Unwrap() {
		count += joinedErrors(member)
	}

	return count
}

func TestFuzzSchema_OffersEnumValues(t *testing.T) {
	t.Parallel()

	t.Run("the command line runs", func(t *testing.T) {
		t.Parallel()

		app := newFuzzApp([]string{"store", "get"})

		err := app.Run()

		assert.NoError(t, err)
	})

	t.Run("a flag value completes to its enum values", func(t *testing.T) {
		t.Parallel()

		app := newFuzzApp(nil)

		result, _ := app.CompleteForShell("export", []string{"store", "--mid", ""})

		offered := make([]string, 0, len(result.Items))
		for _, item := range result.Items {
			offered = append(offered, item.Value)
		}

		assert.Equal(t, []string{"m1", "m2"}, offered)
	})
}

// FuzzAppArgs checks that Run never panics, and that a failure has a non-empty
// line 1 with no carriage return and one line per joined error, exit code 2,
// and can be printed.
func FuzzAppArgs(f *testing.F) {
	addCommandLineSeeds(f)
	f.Add([]byte{54, 60}, "") // -- --help=false: an unexpected argument
	f.Add([]byte{69}, "")     // --=

	f.Fuzz(func(t *testing.T, program []byte, raw string) {
		args := fuzzCommandLine(program, raw)
		app := newFuzzApp(args)

		err := app.RunContext(t.Context())
		if err == nil {
			return
		}

		assert.False(t, spec.IsSchemaError(err), "%q: %v", args, err)

		message := err.Error()
		assert.NotEqual(t, "", message, "%q", args)
		assert.NotContains(t, message, "\r", "%q", args)
		assert.Equal(t, joinedErrors(err), strings.Count(message, "\n")+1, "%q: %q", args, message)
		assert.Equal(t, 2, app.ExitCode(err), "%q: %v", args, err)

		app.Exit(err)

		diagnostic := conga.DiagnosticOf(err)
		_ = diagnostic.Render()
	})
}

// FuzzCompletionOffers checks that no word completion offers is itself rejected
// when typed: the run with that word does not report it as an unknown command,
// an unexpected argument, an unknown flag or an invalid value.
func FuzzCompletionOffers(f *testing.F) {
	addCommandLineSeeds(f)

	// The bytes pick words of fuzzVocabulary, and the last word is the one
	// completed. 200 picks raw itself.
	f.Add([]byte{58}, "")           // <Tab>: commands
	f.Add([]byte{36, 38}, "")       // --envs dev,<Tab>: the second item of a list
	f.Add([]byte{55}, "")           // -<Tab>: flags
	f.Add([]byte{200}, "--env=")    // --env=<Tab>: attached enum values
	f.Add([]byte{0, 44, 58}, "")    // store --mid <Tab>: enum values
	f.Add([]byte{0, 3, 58}, "")     // store put <Tab>: --method stays missing
	f.Add([]byte{0, 3, 55}, "")     // store put -<Tab>: flags on a failing line
	f.Add([]byte{0, 3, 44, 58}, "") // store put --mid <Tab>: the argument stays missing

	f.Fuzz(func(t *testing.T, program []byte, raw string) {
		args := fuzzCommandLine(program, raw)
		if len(args) == 0 {
			return
		}

		// The last word is the one being completed.
		before := args[:len(args)-1]

		// Exclusion: a line holding --completion prints a script.
		if printsScript(before) {
			return
		}

		beforeErr := runFuzzLine(t, before)

		completer := newFuzzApp(nil)

		result, _ := completer.CompleteForShell("export", args)
		if result.Directive.Has(predict.DirectiveError) {
			return
		}

		for _, item := range result.Items {
			candidate := item.Value
			if candidate == "" {
				continue
			}

			typed := append(slices.Clone(before), candidate)

			err := runFuzzLine(t, typed)
			if err == nil {
				continue
			}

			// Exclusion: the line had already failed with the same error
			// without the candidate.
			if beforeErr != nil && beforeErr.Error() == err.Error() {
				continue
			}

			value := candidate
			if _, attached, found := strings.Cut(candidate, "="); found {
				value = attached
			}

			// Exclusion: the message can't tell the candidate from the same
			// value earlier on the line.
			if lineHolds(before, value) {
				continue
			}

			name, _, _ := strings.Cut(candidate, "=")
			message := err.Error()
			rejections := []string{
				"unknown command " + strconv.Quote(candidate),
				"unexpected argument " + strconv.Quote(candidate),
				"unknown flag " + strconv.Quote(name),
			}

			if value != "" {
				rejections = append(rejections, "value "+strconv.Quote(value))
			}

			// A list is rejected by item, and completion offers the last one.
			lastItem := value[strings.LastIndex(value, ",")+1:]
			if lastItem != "" && !lineHolds(before, lastItem) {
				rejections = append(rejections, "value "+strconv.Quote(lastItem))
			}

			for _, rejection := range rejections {
				assert.NotContains(t, message, rejection, "completion offers %q after %q (before: %v)", candidate, before, beforeErr)
			}
		}
	})
}

// FuzzCompletionMissing checks the reverse of FuzzCompletionOffers: where the
// run rejects "zz" as an invalid value and takes an enum word, completion
// offers that word.
func FuzzCompletionMissing(f *testing.F) {
	addCommandLineSeeds(f)
	f.Add([]byte("\x00\x80"), "zz") // store zz
	f.Add([]byte{41, 0, 2}, "")     // --dir store get <Tab>
	f.Add([]byte{0, 54}, "")        // store -- <Tab>

	f.Fuzz(func(t *testing.T, program []byte, raw string) {
		before := fuzzCommandLine(program, raw)

		// Exclusion: a line holding --completion prints a script.
		if printsScript(before) {
			return
		}

		// Exclusion: with "zz" already on the line, the invalid value error can
		// be about that earlier word rather than the one typed after it.
		if lineHolds(before, "zz") {
			return
		}

		failure := func(word string) string {
			typed := append(slices.Clone(before), word)

			if err := runFuzzLine(t, typed); err != nil {
				return err.Error()
			}

			return ""
		}

		if !strings.Contains(failure("zz"), `invalid value "zz"`) {
			return
		}

		completer := newFuzzApp(nil)

		result, _ := completer.CompleteForShell("export", append(slices.Clone(before), ""))

		var offered []string
		for _, item := range result.Items {
			offered = append(offered, item.Value)
		}

		for _, word := range fuzzEnumValues {
			// Words already on the line are left out: completion does not
			// offer a value twice.
			if lineHolds(before, word) || strings.Contains(failure(word), "value "+strconv.Quote(word)) {
				continue
			}

			assert.SliceContains(t, offered, word, "the run takes %q after %q", word, before)
		}
	})
}

type fuzzSourceCLI[T any] struct {
	noopRunner

	Value conga.OptionalFlag[T] `env:"CONGA_FUZZ_VALUE"`

	document *conga.ConfigDocument
}

func (c *fuzzSourceCLI[T]) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	if c.document != nil {
		handle.SetConfig(c.document)
	}

	return nil
}

// fuzzOutcome is what one source gave a field: a value, or line 1 of an error.
type fuzzOutcome struct {
	value   any
	failure string
}

// quoteForConfig quotes text so that JSON, YAML, TOML and HCL read it alike:
// every character other than an ASCII letter, digit or space, and those outside
// the basic plane, is a \uXXXX escape.
func quoteForConfig(text string) string {
	var builder strings.Builder

	builder.WriteByte('"')

	for _, character := range text {
		plain := character < utf8.RuneSelf && (unicode.IsLetter(character) || unicode.IsDigit(character) || character == ' ')
		if plain || character > 0xffff {
			builder.WriteRune(character)

			continue
		}

		digits := strconv.FormatInt(int64(character), 16)
		builder.WriteString(`\u` + strings.Repeat("0", 4-len(digits)) + digits)
	}

	builder.WriteByte('"')

	return builder.String()
}

// bindFromSource gives text to the field from one source: "attached" (--f=v),
// "separate" (--f v), "environment", "document" or a config file extension.
func bindFromSource[T any](t *testing.T, dir, source, text string) fuzzOutcome {
	t.Helper()

	cli := new(fuzzSourceCLI[T])
	// A decoder is registered only for a file source. An app with a decoder and
	// no config path reads the developer's own config file.
	app := conga.New(cli).Name("app")
	args := []string{}

	switch source {
	case "attached":
		args = []string{"--value=" + text}
	case "separate":
		args = []string{"--value", text}
	case "environment":
		t.Setenv("CONGA_FUZZ_VALUE", text)
	case "document":
		cli.document = &conga.ConfigDocument{}
		cli.document.From("fuzz").String("value", text)
	default:
		body := "value = " + quoteForConfig(text) + "\n"
		if source == ".json" || source == ".yaml" {
			body = `{"value": ` + quoteForConfig(text) + `}`
		}

		path := filepath.Join(dir, "config"+source)
		assert.NoError(t, os.WriteFile(path, []byte(body), 0o600))

		decoders := map[string]conga.ConfigDecoder{
			".json": json.Decode,
			".yaml": yaml.Decode,
			".toml": toml.Decode,
			".hcl":  hcl.Decode,
		}
		app.RegisterDecoder(source, decoders[source]).ConfigOptions(conga.ConfigExplicit(path))
	}

	app.Args(args)

	err := app.RunContext(t.Context())

	// The next source must not see the value.
	assert.NoError(t, os.Unsetenv("CONGA_FUZZ_VALUE"))
	assert.False(t, spec.IsSchemaError(err), "%v", err)

	if err != nil {
		return fuzzOutcome{failure: err.Error()}
	}

	return fuzzOutcome{value: cli.Value.Get()}
}

// compareSources binds text to a field of type T from every source and compares
// each outcome with that of --f=v. With manyErrors, two failures need not have
// the same message.
func compareSources[T any](t *testing.T, dir, text string, manyErrors bool) {
	t.Helper()

	want := bindFromSource[T](t, dir, "attached", text)
	hasNonASCII := strings.ContainsFunc(text, func(character rune) bool { return character >= utf8.RuneSelf })

	for _, source := range []string{"separate", "environment", ".json", ".yaml", ".toml", ".hcl", "document"} {
		// Exclusion: HCL normalizes strings to Unicode NFC, so it is compared
		// for ASCII values only.
		if source == ".hcl" && hasNonASCII {
			continue
		}

		// Exclusion: --f v does not take a value that starts with "-".
		if source == "separate" && strings.HasPrefix(text, "-") {
			continue
		}

		got := bindFromSource[T](t, dir, source, text)

		// Exclusion: config uses the last value of a repeated map key and ignores
		// the earlier ones, while the command line and the environment check every
		// value. A config source is compared with the last entries alone.
		configSource := source != "separate" && source != "environment"
		isMap := reflect.TypeFor[T]().Kind() == reflect.Map

		if configSource && isMap && repeatsExactKey(text) && want.failure != "" && got.failure == "" {
			last := bindFromSource[T](t, dir, "attached", lastEntries(text))
			assert.Equal(t, last, got, "%T %q from %s", *new(T), text, source)

			continue
		}

		// Exclusion: with two bad map entries, config reports the first in
		// sorted order and the command line the first typed.
		if manyErrors && got.failure != "" && want.failure != "" {
			continue
		}

		assert.Equal(t, want, got, "%T %q from %s", *new(T), text, source)
	}
}

// repeatsKey reports whether two entries of a map value name one HTTP method in
// different spellings. Spaces around a key are not part of its spelling.
func repeatsKey(text string) bool {
	seen := map[string]string{}

	for entry := range strings.SplitSeq(text, ",") {
		key, _, _ := strings.Cut(entry, "=")
		key = strings.TrimSpace(key)
		canonical := strings.ToUpper(key)

		if spelling, ok := seen[canonical]; ok && spelling != key {
			return true
		}

		seen[canonical] = key
	}

	return false
}

// repeatsExactKey reports whether two entries of a map value have the same key.
// Spaces around a key are not part of its spelling.
func repeatsExactKey(text string) bool {
	return lastEntries(text) != text
}

// lastEntries keeps only the last entry of a map value for each key, in order.
// Spaces around a key are not part of its spelling.
func lastEntries(text string) string {
	entries := strings.Split(text, ",")
	last := map[string]int{}

	key := func(entry string) string {
		name, _, _ := strings.Cut(entry, "=")

		return strings.TrimSpace(name)
	}

	for index, entry := range entries {
		last[key(entry)] = index
	}

	var kept []string

	for index, entry := range entries {
		if last[key(entry)] == index {
			kept = append(kept, entry)
		}
	}

	return strings.Join(kept, ",")
}

// FuzzSourceAgreement checks that one value for one field gives the same value,
// or the same line 1, from --f=v, --f v, the environment, JSON, YAML, TOML, HCL
// and ConfigDocument.
func FuzzSourceAgreement(f *testing.F) {
	for _, seed := range []string{
		"a", "5", "0755", "a,b", "a=1,b=2", "get=1", " x ", "é", "\"q\"", "a=1,", "true", "1.10",
		"get=1,PUT=2", " get = 1 , put=2", "get=1,get=2", "get=x,get=1", "get=,get= 1",
		"get=1,get=2,put=x",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, text string) {
		// Exclusion: not every source can carry an empty value, a NUL byte or
		// invalid UTF-8. Long values add nothing.
		if text == "" || len(text) > 200 || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			t.Skip()
		}

		// Restored to unset when the test ends.
		t.Setenv("CONGA_FUZZ_VALUE", "")
		assert.NoError(t, os.Unsetenv("CONGA_FUZZ_VALUE"))

		dir := t.TempDir()
		manyEntries := strings.Contains(text, ",")

		compareSources[string](t, dir, text, false)
		compareSources[int](t, dir, text, false)
		compareSources[[]string](t, dir, text, false)
		compareSources[map[string]string](t, dir, text, manyEntries)

		// Exclusion: two spellings of one map key bind from the command line
		// and fail from a file.
		if !repeatsKey(text) {
			compareSources[map[network.HTTPMethod]int](t, dir, text, manyEntries)
		}
	})
}

type fuzzPrecedenceCLI struct {
	noopRunner

	Limits  conga.OptionalFlag[map[network.HTTPMethod]int] `default:"get=90,PATCH=91" env:"CONGA_FUZZ_LIMITS"`
	Retries conga.OptionalFlag[int]                        `default:"92"              env:"CONGA_FUZZ_RETRIES"`

	document *conga.ConfigDocument
}

func (c *fuzzPrecedenceCLI) Bootstrap(_ context.Context, handle *conga.Bootstrap) error {
	if c.document != nil {
		handle.SetConfig(c.document)
	}

	return nil
}

// fuzzTier is what one source sets.
type fuzzTier struct {
	limits     map[string]int
	retries    int
	hasRetries bool
}

// limitsText writes limits as the command line and environment take them.
func (tier fuzzTier) limitsText() string {
	entries := make([]string, 0, len(tier.limits))
	for _, key := range slices.Sorted(maps.Keys(tier.limits)) {
		entries = append(entries, key+"="+strconv.Itoa(tier.limits[key]))
	}

	return strings.Join(entries, ",")
}

// fileText writes the tier as a config file with the given extension.
func (tier fuzzTier) fileText(extension string) string {
	braced := extension == ".json" || extension == ".yaml"

	assign, separator := "=", "\n"
	if braced {
		assign, separator = ":", ","
	}

	name := func(key string) string {
		if braced {
			return strconv.Quote(key)
		}

		return key
	}

	var members []string

	if len(tier.limits) > 0 {
		entries := make([]string, 0, len(tier.limits))
		for _, key := range slices.Sorted(maps.Keys(tier.limits)) {
			entries = append(entries, strconv.Quote(key)+assign+" "+strconv.Itoa(tier.limits[key]))
		}

		members = append(members, name("limits")+assign+" {"+strings.Join(entries, ", ")+"}")
	}

	if tier.hasRetries {
		members = append(members, name("retries")+assign+" "+strconv.Itoa(tier.retries))
	}

	body := strings.Join(members, separator)
	if braced {
		return "{" + body + "}"
	}

	return body + "\n"
}

// spellKey writes a method name in one of the spellings that name it.
func spellKey(key string, spelling byte) string {
	switch spelling % 4 {
	case 0:
		return key
	case 1:
		return strings.ToUpper(key)
	case 2:
		return strings.ToUpper(key[:1]) + key[1:]
	default:
		return " " + key
	}
}

// resolveTiers is the reference resolver: for each map key and for the int, the
// first tier that sets it wins, and the defaults fill what no tier set.
func resolveTiers(tiers []fuzzTier) (map[network.HTTPMethod]int, int) {
	limits := map[network.HTTPMethod]int{}
	retries := 92
	hasRetries := false

	for _, tier := range tiers {
		for key, value := range tier.limits {
			method := network.HTTPMethod(strings.ToUpper(strings.TrimSpace(key)))
			if _, set := limits[method]; !set {
				limits[method] = value
			}
		}

		if tier.hasRetries && !hasRetries {
			retries = tier.retries
			hasRetries = true
		}
	}

	for method, value := range map[network.HTTPMethod]int{"GET": 90, "PATCH": 91} {
		if _, set := limits[method]; !set {
			limits[method] = value
		}
	}

	return limits, retries
}

// setOrUnset sets name to value when present, and unsets it otherwise. The
// variable is restored when the test ends.
func setOrUnset(t *testing.T, name, value string, present bool) {
	t.Helper()

	t.Setenv(name, value)

	if !present {
		assert.NoError(t, os.Unsetenv(name))
	}
}

// FuzzPrecedence sets random entries, in random key spellings, on the command
// line, in the environment, a ConfigDocument and three cascading files in any
// of the four formats, and checks that the run binds what a reference resolver
// gives.
func FuzzPrecedence(f *testing.F) {
	// get and post in the first four tiers, in every spelling, and get in the
	// middle file. Every file is JSON.
	f.Add([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18})
	// post and retries in the environment, and get in the ConfigDocument.
	f.Add([]byte{0, 0, 0, 8, 16, 24, 1, 9, 17})
	// get and post in every tier, with YAML, TOML and JSON files from near to far.
	f.Add([]byte("abcdefghijklmnopqrstuvwxyz"))
	// Four bytes per tier (get, put, post, retries), where an odd byte sets the
	// entry, then one format per file: 0 JSON, 1 YAML, 2 TOML, 3 HCL. For a
	// key, 1 spells it "get", 3 "GET", 5 "Get" and 7 " get".
	f.Add([]byte{
		1, 0, 0, 0, // command line: get
		0, 1, 0, 0, // environment: put
		0, 0, 0, 0, // ConfigDocument: nothing
		0, 0, 1, 0, // near file: post
		1, 1, 1, 1, // middle file: all
		1, 1, 1, 1, // far file: all
		3, 2, 1, // HCL, TOML, YAML
	})
	f.Add([]byte{
		0, 0, 0, 0, // command line: nothing
		0, 0, 0, 0, // environment: nothing
		0, 0, 0, 0, // ConfigDocument: nothing
		0, 3, 0, 1, // near file: PUT, retries
		1, 1, 0, 1, // middle file: get, put, retries
		5, 7, 1, 0, // far file: Get, " put", post
		3, 0, 2, // HCL, JSON, TOML
	})

	f.Fuzz(func(t *testing.T, program []byte) {
		next := func() byte {
			if len(program) == 0 {
				return 0
			}

			choice := program[0]
			program = program[1:]

			return choice
		}

		// The tiers from strongest to weakest: command line, environment,
		// ConfigDocument, then the files from near to far. An odd byte sets an
		// entry, and every value set is different.
		tiers := make([]fuzzTier, 6)
		value := 0

		for index := range tiers {
			tiers[index].limits = map[string]int{}

			// Exclusion: one tier spells each key once, because two spellings
			// of one map key fail from a file.
			for _, key := range []string{"get", "put", "post"} {
				if choice := next(); choice%2 == 1 {
					value++
					tiers[index].limits[spellKey(key, choice>>1)] = value
				}
			}

			if next()%2 == 1 {
				value++
				tiers[index].retries = value
				tiers[index].hasRetries = true
			}
		}

		commandLine, environment, document, files := tiers[0], tiers[1], tiers[2], tiers[3:]
		cli := new(fuzzPrecedenceCLI)
		args := []string{}

		if len(commandLine.limits) > 0 {
			args = append(args, "--limits="+commandLine.limitsText())
		}

		if commandLine.hasRetries {
			args = append(args, "--retries="+strconv.Itoa(commandLine.retries))
		}

		setOrUnset(t, "CONGA_FUZZ_LIMITS", environment.limitsText(), len(environment.limits) > 0)
		setOrUnset(t, "CONGA_FUZZ_RETRIES", strconv.Itoa(environment.retries), environment.hasRetries)

		if len(document.limits) > 0 || document.hasRetries {
			cli.document = &conga.ConfigDocument{}
			builder := cli.document.From("fuzz")

			for key, limit := range document.limits {
				builder.Section("limits").Int(key, limit)
			}

			if document.hasRetries {
				builder.Int("retries", document.retries)
			}
		}

		dir := t.TempDir()

		paths := make([]string, 0, len(files))

		for index, tier := range files {
			extension := []string{".json", ".yaml", ".toml", ".hcl"}[next()%4]
			path := filepath.Join(dir, strconv.Itoa(index)+extension)
			assert.NoError(t, os.WriteFile(path, []byte(tier.fileText(extension)), 0o600))
			paths = append(paths, path)
		}

		app := conga.New(cli).
			Name("app").
			RegisterDecoder(".json", json.Decode).
			RegisterDecoder(".yaml", yaml.Decode).
			RegisterDecoder(".toml", toml.Decode).
			RegisterDecoder(".hcl", hcl.Decode).
			ConfigOptions(conga.ConfigCascading(), conga.ConfigPaths(paths...)).
			Args(args)

		err := app.RunContext(t.Context())

		assert.NoError(t, err, "%+v", tiers)

		limits, retries := resolveTiers(tiers)
		assert.Equal(t, limits, cli.Limits.Get(), "%+v", tiers)
		assert.Equal(t, retries, cli.Retries.Get(), "%+v", tiers)
	})
}
