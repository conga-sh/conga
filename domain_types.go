package conga

import (
	"bytes"
	"context"
	"encoding"
	"errors"
	"fmt"
	"io"
	"math"
	"math/bits"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/conga-sh/conga/internal/cond"
	"github.com/conga-sh/conga/internal/filex"
	"github.com/conga-sh/conga/internal/intx"
	"github.com/conga-sh/conga/internal/pathx"
	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/predict"
)

const maxFileContentSize int64 = 16 * 1024 * 1024

const (
	pathKindExpectFile           pathKind = iota // path is a directory, but a file was expected
	pathKindExpectDir                            // path is a file, but a directory was expected
	pathKindExpectExecutableFile                 // path is a directory, but an executable file was expected
	pathKindExpectSymlink                        // path is not a symbolic link
)

const (
	byteSizeErrorEmpty           byteSizeErrorKind = iota // empty input
	byteSizeErrorInvalid                                  // malformed numeric prefix
	byteSizeErrorInvalidNumber                            // numeric prefix does not parse
	byteSizeErrorLeadingZero                              // leading zero in bare count or whole-number part
	byteSizeErrorBasePrefix                               // base prefix combined with a unit
	byteSizeErrorOutOfRange                               // value exceeds the int64 byte count
	byteSizeErrorInexactFraction                          // fraction does not resolve to whole bytes
	byteSizeErrorUnknownUnit                              // unrecognized unit suffix
	byteSizeErrorUnitNotAllowed                           // unit excluded by the field's units tag
	byteSizeErrorAmbiguousUnit                            // ambiguous casing (KB)
)

const (
	byteSizeFamilyUnset   byteSizeFamily = iota // zero value: canonical IEC integer model
	byteSizeFamilyBytes                         // parsed exact bytes (B suffix or bare count)
	byteSizeFamilyBinary                        // KiB..EiB
	byteSizeFamilyDecimal                       // kB..EB
)

var (
	_ fmt.Stringer                = File{}
	_ encoding.TextMarshaler      = File{}
	_ encoding.TextUnmarshaler    = (*File)(nil)
	_ ContextAwareTextUnmarshaler = (*File)(nil)

	_ fmt.Stringer                = Dir{}
	_ encoding.TextMarshaler      = Dir{}
	_ encoding.TextUnmarshaler    = (*Dir)(nil)
	_ ContextAwareTextUnmarshaler = (*Dir)(nil)

	_ fmt.Stringer                = ByteSize{}
	_ Canonicalizer               = ByteSize{}
	_ encoding.TextMarshaler      = ByteSize{}
	_ encoding.TextUnmarshaler    = (*ByteSize)(nil)
	_ ContextAwareTextUnmarshaler = (*ByteSize)(nil)
	_ TagSpecProvider             = (*ByteSize)(nil)
	_ TagAwareHelpProvider        = ByteSize{}

	_ fmt.Stringer                = FileContent("")
	_ encoding.TextMarshaler      = FileContent("")
	_ encoding.TextUnmarshaler    = (*FileContent)(nil)
	_ ContextAwareTextUnmarshaler = (*FileContent)(nil)

	_ fmt.Stringer             = Bytes{}
	_ encoding.TextMarshaler   = Bytes{}
	_ encoding.TextUnmarshaler = (*Bytes)(nil)
)

// File represents a filesystem path with optional capability constraints declared
// through struct tags on command fields:
//   - existing: requires the path to exist and not be a directory.
//   - stdin: permits - to bind to standard input ([App.Stdin] or [os.Stdin]).
//   - stdout: permits - to bind to standard output ([App.Stdout] or [os.Stdout]).
//   - executable: requires the path to exist, not be a directory, and have execute
//     permission. The path is absolute after decoding: a bare name (no path
//     separator, so "./tool" is not bare) is looked up on $PATH, and any other
//     path resolves against the working directory.
//   - symlink: requires the path to be a symbolic link.
//   - glob: shell autocompletion filter using comma-separated glob patterns (for
//     example *.yaml,*.yml or Dockerfile*).
//
// The tags are partly mutually exclusive because they constrain the same path in
// incompatible ways. Declaring a conflicting pair fails schema compilation:
//
//	existing   conflicts with stdout, executable, symlink
//	stdin      conflicts with stdout, executable, symlink
//	stdout     conflicts with stdin, existing, executable, symlink
//	executable conflicts with existing, stdin, stdout, symlink, glob
//	symlink    conflicts with existing, stdin, stdout, glob, executable
//	glob       conflicts with executable, symlink
//
// File paths automatically expand tilde prefixes (~ to the user's home directory)
// and environment variables ($VAR or ${VAR}) during value decoding.
//
// Only the literal text "-" means stdin or stdout. Any other text that names the
// path "-", such as "./-" or a variable expanding to "-", is a file of that name.
//
// In command handlers, call [File.Reader] to open the file (or stdin if -) or
// [File.Writer] to create/truncate the file (or stdout if -):
//
//	type TransformCLI struct {
//		Input  conga.RequiredFlag[conga.File] `short:"i" stdin:"true" help:"Input file or - for stdin"`
//		Output conga.RequiredFlag[conga.File] `short:"o" stdout:"true" help:"Output file or - for stdout"`
//	}
//
//	func (t *TransformCLI) Run(ctx context.Context, session *conga.Session) error {
//		reader, err := t.Input.Get().Reader()
//		if err != nil {
//			return err
//		}
//		defer reader.Close()
//		// Process reader...
//		return nil
//	}
//
// See https://docs.conga.sh/reference/domain-types/.
//
//nolint:recvcheck // Inspection hooks (String/MarshalText/Help/Predict/IsStdio/Reader/Writer/Stat) use value receivers for value semantics; mutating and decoding hooks (UnmarshalText/UnmarshalTextWithContext/Validate/TagSpecs) use pointer receivers.
type File struct {
	path        string
	typed       string // path text as typed, for messages
	existing    bool
	stdin       bool
	stdout      bool
	executable  bool
	symlink     bool
	stdinSource io.Reader // engine-configured stdin (App.Stdin); nil falls back to os.Stdin
	stdoutSink  io.Writer // engine-configured stdout (App.Stdout); nil falls back to os.Stdout
}

// TagSpecs registers the custom struct tags accepted by [File] fields.
func (f *File) TagSpecs() []TagSpec {
	return []TagSpec{
		{Name: "existing", Kind: TagKindBool, Excludes: []string{"stdout", "executable", "symlink"}},
		{Name: "stdin", Kind: TagKindBool, Excludes: []string{"stdout", "executable", "symlink"}},
		{Name: "stdout", Kind: TagKindBool, Excludes: []string{"stdin", "existing", "executable", "symlink"}},
		{Name: "executable", Kind: TagKindBool, Excludes: []string{"existing", "stdin", "stdout", "symlink", "glob"}},
		{Name: "symlink", Kind: TagKindBool, Excludes: []string{"existing", "stdin", "stdout", "executable", "glob"}},
		{Name: "glob", Kind: TagKindString, Excludes: []string{"executable", "symlink"}, Validate: validateGlobTagValue},
	}
}

// Validate verifies that the resolved path satisfies the capability tags declared
// on the owning field. The glob tag is a completion filter and is not validated.
//
// Enforced rules:
//   - If the value is -, the field must declare either the stdin or the stdout tag.
//   - If the existing tag is declared, the path must exist and cannot be a directory.
//   - If the executable tag is declared, the file must exist, cannot be a directory,
//     and must have execute permissions.
//   - If the symlink tag is declared, the path must be a symbolic link.
func (f *File) Validate(ctx context.Context) error {
	if f == nil {
		return nil
	}

	if f.path == "-" {
		if f.stdin || f.stdout {
			return nil
		}

		return errStdioCapabilityRequired
	}

	if f.symlink {
		info, err := os.Lstat(f.path)
		if err != nil {
			return filex.DescribePathError("symbolic link", f.typed, err)
		}

		if info.Mode()&os.ModeSymlink == 0 {
			return &pathKindError{path: f.typed, kind: pathKindExpectSymlink}
		}

		return nil
	}

	if f.executable {
		return validateExecutablePath(f.path, f.typed)
	}

	if f.existing {
		info, err := os.Stat(f.path)
		if err != nil {
			return filex.DescribePathError("file", f.typed, err)
		}

		if info.IsDir() {
			return &pathKindError{path: f.typed, kind: pathKindExpectFile}
		}
	}

	return nil
}

// Predict returns shell autocompletion candidates tailored to the field's declared tags.
//
// Generates executable candidates from $PATH (or at the typed path when the word has a
// separator) for executable-tagged fields, symlinks for symlink-tagged fields,
// glob-filtered filenames for glob-tagged fields, and standard filesystem files otherwise.
func (f File) Predict(tags FieldTags) predict.Predictor {
	switch {
	case tags.Bool("executable"):
		return predict.Executables()
	case tags.Bool("symlink"):
		return predict.Symlinks()
	case tags.Has("glob"):
		return predict.FilesGlob(fileGlobPatterns(tags)...)
	default:
		return predict.Files()
	}
}

// String returns the resolved filesystem path string.
func (f File) String() string {
	return f.path
}

// MarshalText returns the resolved filesystem path as UTF-8 bytes.
func (f File) MarshalText() ([]byte, error) {
	return []byte(f.path), nil
}

// UnmarshalText unmarshals a raw path string via [File.UnmarshalTextWithContext]
// with a zero [DecodeContext].
func (f *File) UnmarshalText(text []byte) error {
	return f.UnmarshalTextWithContext(text, DecodeContext{})
}

// UnmarshalTextWithContext decodes a path string using ambient field tags and configured
// standard streams ([App.Stdin] / [App.Stdout]).
//
// Expands environment variables and tilde prefixes and captures declared capability tags
// for [File.Validate]. An empty path, or one that expands to blank text, fails before any
// tag applies. When the executable tag is declared, the path is always absolute:
// a bare name (no path separator, judged before the path is cleaned, so "./tool" is not
// bare) is looked up on $PATH, and any other path resolves against the working directory.
//
// Only the literal text "-" means stdin or stdout. Any other text that cleans to
// "-", such as "./-" or a variable expanding to "-", names a file and, unless the
// executable tag makes it absolute, is kept as "./-".
func (f *File) UnmarshalTextWithContext(text []byte, decodeContext DecodeContext) error {
	executable := decodeContext.Tags.Bool("executable")

	source := string(text)
	if executable {
		source = strings.TrimSpace(source)
	}

	expanded, err := expandPathUncleaned(source)
	if err != nil {
		return err
	}

	path := filepath.Clean(expanded)
	// Only the literal text "-" means a standard stream. "./-" names a file.
	if path == "-" && source != "-" {
		path = "." + string(filepath.Separator) + path
	}

	if executable {
		path, err = resolveExecutablePath(expanded)
		if err != nil {
			return filex.DescribePathError("executable", source, err)
		}
	}

	f.path = path
	f.typed = source
	f.applyTags(decodeContext.Tags)
	f.stdinSource = decodeContext.Stdin
	f.stdoutSink = decodeContext.Stdout

	return nil
}

// Help returns the default value syntax description for file flags, tailored to
// declared capability tags.
//
// The engine renders this text in the flag's help column when the field
// declares no help tag; a field with a help tag shows that text instead.
// Shells also show it as the description of the flag's completion candidates.
//
//	Field                  Rendered text
//	conga.File             Path to a file
//	existing:"true"        Path to an existing file
//	existing:"true" with   Path to an existing file or '-' for stdin
//	stdin:"true"
//	Path to a file or '-' for stdin
//	stdout:"true"          Path to a file or '-' for stdout
//	glob:"*.log"           Path to a file matching '*.log'
//	existing:"true" with   Path to an existing file matching '*.log'
//	glob:"*.log"
//	executable:"true"      Path to an executable
//	symlink:"true"         Path to a symbolic link
//
// The clauses compose in a fixed order:
//
//	glob       appends " matching '<patterns>'" to the file or existing base text,
//	           with the patterns comma-joined into one quoted list; it combines
//	           with existing and the stdin/stdout suffix.
//	executable returns its fixed text unconditionally, never combining with glob,
//	           existing, or the stdin/stdout suffix.
//	symlink    returns its fixed text unconditionally, never combining with glob,
//	           existing, or the stdin/stdout suffix.
//
// The stdin/stdout suffix (" or '-' for stdin" / " or '-' for stdout") is appended
// last, after any glob clause (see [File] for the tag grammar).
func (f File) Help(tags FieldTags) string {
	switch {
	case tags.Bool("executable"):
		return "Path to an executable"
	case tags.Bool("symlink"):
		return "Path to a symbolic link"
	}

	helpText := cond.If(tags.Bool("existing"), "Path to an existing file", "Path to a file")

	if patterns := fileGlobPatterns(tags); len(patterns) > 0 {
		helpText += " matching '" + strings.Join(patterns, ",") + "'"
	}

	switch {
	case tags.Bool("stdin"):
		return helpText + " or '-' for stdin"
	case tags.Bool("stdout"):
		return helpText + " or '-' for stdout"
	default:
		return helpText
	}
}

// IsStdio reports whether the file path is "-" (representing standard input or standard output).
func (f File) IsStdio() bool {
	return f.path == "-"
}

// Reader opens the file for reading.
//
// If the path is "-", Reader returns a non-closing wrapper around [App.Stdin] (or
// [os.Stdin] if unconfigured). Callers can safely call Close() on the returned
// [io.ReadCloser] without closing the underlying process standard input stream.
func (f File) Reader() (io.ReadCloser, error) {
	if f.IsStdio() {
		if f.stdinSource != nil {
			return io.NopCloser(f.stdinSource), nil
		}

		return io.NopCloser(os.Stdin), nil
	}

	return os.Open(f.path)
}

// Writer creates or truncates the file for writing.
//
// If the path is "-", Writer returns a non-closing wrapper around [App.Stdout] (or
// [os.Stdout] if unconfigured). Callers can safely call Close() on the returned
// [io.WriteCloser] without closing the underlying process standard output stream.
func (f File) Writer() (io.WriteCloser, error) {
	if f.IsStdio() {
		if f.stdoutSink != nil {
			return nopWriteCloser{Writer: f.stdoutSink}, nil
		}

		return nopWriteCloser{Writer: os.Stdout}, nil
	}

	return os.Create(f.path)
}

// Stat returns [os.FileInfo] for the resolved file path.
func (f File) Stat() (os.FileInfo, error) {
	return os.Stat(f.path)
}

// FileContent represents the in-memory contents of a file read during argument decoding.
//
// If the value is "-", the content is read into memory from [App.Stdin] (or [os.Stdin]).
// A "-" value is accepted only on a field declaring stdin:"true".
// FileContent enforces a strict 16MB file size limit to prevent out-of-memory DoS
// vulnerabilities:
//
//	type ConfigCLI struct {
//		Cert conga.RequiredFlag[conga.FileContent] `short:"c" stdin:"true" help:"TLS certificate file or - for stdin"`
//	}
//
//	func (c *ConfigCLI) Run(ctx context.Context, session *conga.Session) error {
//		certBytes := c.Cert.Get().Bytes()
//		return loadCertificate(certBytes)
//	}
//
// See https://docs.conga.sh/reference/domain-types/.
type FileContent string

// Bytes returns the raw bytes of the loaded file content.
func (f FileContent) Bytes() []byte {
	return []byte(f)
}

// MarshalText returns the loaded file content as UTF-8 bytes.
func (f FileContent) MarshalText() ([]byte, error) {
	return []byte(f), nil
}

// String returns the loaded file content.
func (f FileContent) String() string {
	return string(f)
}

// TagSpecs registers the custom struct tags accepted by [FileContent] fields.
func (f *FileContent) TagSpecs() []TagSpec {
	return []TagSpec{{Name: "stdin", Kind: TagKindBool}}
}

// Help returns the default value syntax description for file content flags,
// tailored to the stdin tag.
//
// The engine renders this text in the flag's help column when the field
// declares no help tag; a field with a help tag shows that text instead.
// Shells also show it as the description of the flag's completion candidates.
// The rendered text is "Path to a file or '-' for stdin" when the field declares
// stdin:"true", and "Path to a file" otherwise.
func (f FileContent) Help(tags FieldTags) string {
	return cond.If(tags.Bool("stdin"), "Path to a file or '-' for stdin", "Path to a file")
}

// Predict returns filesystem file autocompletion candidates.
func (f FileContent) Predict() predict.Predictor {
	return predict.Files()
}

// UnmarshalText loads the file at path into memory via
// [FileContent.UnmarshalTextWithContext] with a zero [DecodeContext]. Without
// field tags it refuses "-".
func (f *FileContent) UnmarshalText(text []byte) error {
	return f.UnmarshalTextWithContext(text, DecodeContext{})
}

// UnmarshalTextWithContext loads the file at path into memory, enforcing a strict
// 16MB file size limit. When path is "-", the field must declare stdin:"true", and
// content is read from the engine-configured standard input ([App.Stdin]), falling
// back to [os.Stdin] for unconfigured values. Without the tag, "-" is refused and
// nothing is read.
// An empty path, or one that expands to blank text, fails without reading anything.
func (f *FileContent) UnmarshalTextWithContext(text []byte, decodeContext DecodeContext) error {
	raw := string(text)
	if raw == "-" {
		if !decodeContext.Tags.Bool("stdin") {
			return errStdioCapabilityRequired
		}

		stdin := decodeContext.Stdin
		if stdin == nil {
			stdin = os.Stdin
		}

		data, err := filex.ReadLimitedReader(stdin, maxFileContentSize)
		if err != nil {
			return err
		}

		*f = FileContent(data)

		return nil
	}

	path, err := expandPath(raw)
	if err != nil {
		return err
	}

	info, err := os.Stat(path)
	if err != nil {
		return filex.DescribePathError("file", raw, err)
	}

	if info.IsDir() {
		return &pathKindError{path: raw, kind: pathKindExpectFile}
	}

	data, err := filex.ReadLimited(path, maxFileContentSize)
	if err != nil {
		if errors.Is(err, filex.ErrFileSizeLimitExceeded) {
			return err
		}

		return filex.DescribePathError("file", raw, err)
	}

	*f = FileContent(data)

	return nil
}

// Bytes represents raw bytes decoded directly from text as written.
//
// Unlike plain []byte (which schema build refuses because Go cannot distinguish
// text from a list of uint8 numbers), Bytes states that the input is raw text
// bytes. For hex- or base64-encoded bytes, use encoded.Hex or encoded.Base64;
// for bytes read from a file, use [FileContent].
//
//	type SignCLI struct {
//		Key conga.OptionalFlag[conga.Bytes] `help:"Raw signing key"`
//	}
//
//	func (s *SignCLI) Run(ctx context.Context, session *conga.Session) error {
//		raw := s.Key.Get()
//		return sign(raw)
//	}
//
// See https://docs.conga.sh/reference/domain-types/.
type Bytes []byte

// UnmarshalText copies text into the receiver.
func (b *Bytes) UnmarshalText(text []byte) error {
	*b = bytes.Clone(text)

	return nil
}

// MarshalText returns a copy of the bytes as text.
func (b Bytes) MarshalText() ([]byte, error) {
	return bytes.Clone(b), nil
}

// String returns the bytes as a string.
func (b Bytes) String() string {
	return string(b)
}

// Dir represents a filesystem directory path with an optional existence constraint
// declared via the existing struct tag.
//
// Directory paths automatically expand tilde prefixes (~ to the user's home directory)
// and environment variables ($VAR or ${VAR}) during value decoding.
//
//	type OutputCLI struct {
//		OutputDir conga.RequiredFlag[conga.Dir] `short:"o" existing:"true" help:"Output directory"`
//	}
//
//	func (o *OutputCLI) Run(ctx context.Context, session *conga.Session) error {
//		dir := o.OutputDir.Get()
//		return os.WriteFile(filepath.Join(dir.String(), "result.json"), []byte("{}\n"), 0o644)
//	}
//
// See https://docs.conga.sh/reference/domain-types/.
type Dir struct {
	path     string
	typed    string // path text as typed, for messages
	existing bool
}

// TagSpecs registers the custom struct tags accepted by [Dir] fields (existing).
func (d *Dir) TagSpecs() []TagSpec {
	return []TagSpec{
		{Name: "existing", Kind: TagKindBool},
	}
}

// Validate enforces the declared directory tags. With the existing tag, the path
// must exist and be a directory; without it, Validate always succeeds.
func (d *Dir) Validate(ctx context.Context) error {
	if d == nil {
		return nil
	}

	if !d.existing {
		return nil
	}

	info, err := os.Stat(d.path)
	if err != nil {
		return filex.DescribePathError("directory", d.typed, err)
	}

	if !info.IsDir() {
		return &pathKindError{path: d.typed, kind: pathKindExpectDir}
	}

	return nil
}

// Predict returns filesystem directory autocompletion candidates.
func (d Dir) Predict() predict.Predictor {
	return predict.Dirs()
}

// String returns the resolved directory path string.
func (d Dir) String() string {
	return d.path
}

// MarshalText returns the resolved directory path as UTF-8 bytes.
func (d Dir) MarshalText() ([]byte, error) {
	return []byte(d.path), nil
}

// UnmarshalText unmarshals a directory path via [Dir.UnmarshalTextWithContext]
// with a zero [DecodeContext].
func (d *Dir) UnmarshalText(text []byte) error {
	return d.UnmarshalTextWithContext(text, DecodeContext{})
}

// UnmarshalTextWithContext decodes a directory path, expanding environment variables
// and tilde prefixes, and captures declared capability tags from [DecodeContext].
// An empty path, or one that expands to blank text, fails before any tag applies.
func (d *Dir) UnmarshalTextWithContext(text []byte, decodeContext DecodeContext) error {
	path, err := expandPath(string(text))
	if err != nil {
		return err
	}

	d.path = path
	d.typed = string(text)
	d.existing = decodeContext.Tags.Bool("existing")

	return nil
}

// Help returns the default value syntax description for directory flags,
// tailored to the declared existing tag.
//
// The engine renders this text in the flag's help column when the field
// declares no help tag; a field with a help tag shows that text instead.
// Shells also show it as the description of the flag's completion candidates:
//
//	Field            Rendered text
//	conga.Dir        Path to a directory
//	existing:"true"  Path to an existing directory
func (d Dir) Help(tags FieldTags) string {
	if tags.Bool("existing") {
		return "Path to an existing directory"
	}

	return "Path to a directory"
}

// ByteSize represents human-readable data volumes.
//
// # Accepted formats
//
// Input is strict and case-sensitive. Exact byte counts, SI metric units ending in B,
// and IEC binary units are accepted:
//
//	1024, 0x400, 0o755, 0b101  exact bytes
//	500B                       exact bytes
//	kB MB GB TB PB EB          powers of 1000
//	KiB MiB GiB TiB PiB EiB    powers of 1024
//
// Bare byte counts follow CONGA's unsigned integer syntax (0x, 0o, 0b accepted; leading-zero
// decimals such as 0755 rejected). Values with a unit are decimal quantities with an
// optional fraction whose contribution resolves exactly to bytes (1.5GB, 0.5GiB). They take no base
// prefix (0x10MB is rejected) and reject a leading zero in their whole-number
// part (010MB is rejected, while 0B and 0.5GiB stay valid). A sub-byte
// remainder such as 0.1GiB is rejected. Naked unit suffixes without B (10G, 512Mi)
// and lowercase casings (mb, kib) are rejected to prevent ambiguity. KB is rejected
// as ambiguous: it denotes 1000 bytes in SI usage and 1024 bytes in legacy usage.
// kB is always 1000 bytes; KiB is always 1024. Text input is non-negative.
//
// # Rendering
//
// A value renders in its display family: a display field tag of binary or
// decimal forces that family, and input (the default) uses the family of the
// unit the value was decoded from. [ByteSize.String] is deterministic and
// lossless, and shows the full input-to-output mapping.
//
// # Comparison
//
// The byte count is available through [ByteSize.Bytes]. ByteSize values are deliberately
// non-comparable and cannot be used as map keys: the captured render family is not part
// of a size's identity. Express equality and ordering through [ByteSize.Equal],
// [ByteSize.Compare], or [ByteSize.Bytes]. An enum check compares values through
// [ByteSize.Canonical], so 1MB, 1000kB and 1000000 are the same value. A struct
// that embeds ByteSize and adds fields must declare its own Canonical (see
// [Canonicalizer]).
//
// # Field tags
//
// Fields may declare the units tag to restrict the accepted unit families and the
// display tag to force the render family:
//
//	units:"binary"    accept only IEC binary units (KiB..EiB)
//	units:"decimal"   accept only SI metric units (kB..EB)
//	units:"both"      accept every unit family (default)
//	display:"binary"  render in binary units
//	display:"decimal" render in decimal units
//	display:"input"   render in the unit family the input used (default)
//
// Exact byte counts (a bare count or the B suffix) are family-neutral and accepted
// under either units value. A parsed unit outside the allowed family is a coercion
// error, and an unrecognized tag value is a schema error. The tags reach the type
// through field binding, tailor the default help text, and select the grammar used to
// parse range bounds (a decimal bound on a units:"binary" field is a schema error).
//
//	type Cache struct {
//		Memory conga.OptionalFlag[conga.ByteSize] `units:"binary" display:"input"`
//	}
//
// See https://docs.conga.sh/reference/domain-types/.
type ByteSize struct {
	bytes  int64
	family byteSizeFamily

	// The blank field makes the struct non-comparable, so == between two
	// ByteSize values is a compile error.
	_ [0]func()
}

// Equal reports whether b and other represent the same number of bytes,
// independent of the unit family used to render them.
func (b ByteSize) Equal(other ByteSize) bool {
	return b.bytes == other.bytes
}

// Compare compares b and other by byte count and returns -1, 0, or +1.
func (b ByteSize) Compare(other ByteSize) int {
	switch {
	case b.bytes < other.bytes:
		return -1
	case b.bytes > other.bytes:
		return 1
	default:
		return 0
	}
}

// TagSpecs registers the custom struct tags accepted by [ByteSize] fields:
// units and display.
func (b *ByteSize) TagSpecs() []TagSpec {
	return []TagSpec{
		{Name: "units", Kind: TagKindString, Validate: validateByteSizeUnitsTag},
		{Name: "display", Kind: TagKindString, Validate: validateByteSizeDisplayTag},
	}
}

// Bytes returns the size in bytes.
func (b ByteSize) Bytes() int64 {
	return b.bytes
}

// Canonical returns the exact byte count, such as 1000000B, so that equal sizes
// written in different units compare as equal (see [Canonicalizer]).
func (b ByteSize) Canonical() string {
	return strconv.FormatInt(b.bytes, 10) + "B"
}

// String formats the byte size into a deterministic, lossless human-readable string.
//
// Rendering picks the largest unit of the value's family that divides the byte
// count exactly, formatting it as an integer without spaces or decimal points;
// a count no unit divides is emitted as exact bytes. The input-to-output
// mapping, including the display tag families:
//
//	input             display tag   output
//	1.5GB             input         1500MB
//	0.5GiB            input         512MiB
//	1024              input         1024B
//	1.000000001GB     input         1000000001B
//	1.5GB             binary        1500000000B
//	1024kB            binary        1000KiB
//	1000KiB           decimal       1024kB
//	1073741824        binary        1GiB
//	zero value        any           0B
//
// Parsed exact-byte input (a B suffix or a bare count) always echoes as exact
// bytes, and String returns 0B for zero.
func (b ByteSize) String() string {
	if b.bytes == 0 {
		return "0B"
	}

	abs := uint64(b.bytes) //nolint:gosec // G115: byte counts are non-negative by construction; text input rejects negative values and no public constructor exists.

	for _, unit := range byteSizeUnits(b.family) {
		whole := abs / unit.multiplier

		if abs%unit.multiplier == 0 {
			return fmt.Sprintf("%d%s", whole, unit.name)
		}
	}

	return fmt.Sprintf("%dB", abs)
}

// MarshalText returns the byte size formatted as UTF-8 text using [ByteSize.String].
func (b ByteSize) MarshalText() ([]byte, error) {
	return []byte(b.String()), nil
}

// UnmarshalText parses a strict, case-sensitive byte size string without field
// tags, via [ByteSize.UnmarshalTextWithContext] with a zero [DecodeContext].
// The input's unit suffix fixes the value's render family; the accepted formats
// are listed on [ByteSize].
func (b *ByteSize) UnmarshalText(text []byte) error {
	return b.UnmarshalTextWithContext(text, DecodeContext{})
}

// UnmarshalTextWithContext parses a strict, case-sensitive byte size string using the
// field's declared tags: units restricts the accepted unit family (binary, decimal, or
// both) and display forces the render family (binary, decimal, or input).
//
// The value captures the parsed unit's family so it renders back in the family the
// input used (Kubernetes-Quantity style). Bare counts and the B suffix capture the
// exact-bytes family and echo as exact bytes. Absent tags accept every unit and echo
// the input family.
func (b *ByteSize) UnmarshalTextWithContext(text []byte, decodeContext DecodeContext) error {
	rawText := strings.TrimSpace(string(text))
	if rawText == "" {
		return &byteSizeError{kind: byteSizeErrorEmpty}
	}

	var (
		byteCount int64
		family    byteSizeFamily
		err       error
	)

	if base, ok := byteSizeBasePrefix(rawText); ok {
		byteCount, family, err = byteSizeParsePrefixed(rawText, base, decodeContext.Tags)
	} else {
		byteCount, family, err = byteSizeParseUnprefixed(rawText, decodeContext.Tags)
	}

	if err != nil {
		return err
	}

	*b = ByteSize{
		bytes:  byteCount,
		family: byteSizeResolveFamily(family, decodeContext.Tags),
	}

	return nil
}

// Help returns the default value syntax description for byte size flags,
// tailored to the declared units and display tags.
//
// The engine renders this text in the flag's help column when the field
// declares no help tag; a field with a help tag shows that text instead.
// Shells also show it as the description of the flag's completion candidates.
//
//	Field            Rendered text
//	conga.ByteSize   Byte size (e.g., 10MiB, 1.5GB, 500KiB)
//	units:"binary"   Byte size in binary units (e.g., 10KiB, 512MiB)
//	units:"decimal"  Byte size in decimal units (e.g., 10kB, 512MB)
//
// The display tag appends a clause to the base text selected by units:
//
//	display:"binary"   Byte size ..., shown in binary units
//	display:"decimal"  Byte size ..., shown in decimal units
//	display:"input"    Byte size ..., shown in the entered unit family
//
// The "..." stands for whichever base text units selected, so every units value
// pairs with every display value; for example units:"binary" with display:"input"
// renders "Byte size in binary units (e.g., 10KiB, 512MiB), shown in the entered
// unit family". An absent or unrecognized display value appends nothing.
func (b ByteSize) Help(tags FieldTags) string {
	helpText := "Byte size (e.g., 10MiB, 1.5GB, 500KiB)"

	switch tags.String("units") {
	case "binary":
		helpText = "Byte size in binary units (e.g., 10KiB, 512MiB)"
	case "decimal":
		helpText = "Byte size in decimal units (e.g., 10kB, 512MB)"
	}

	switch tags.String("display") {
	case "binary":
		helpText += ", shown in binary units"
	case "decimal":
		helpText += ", shown in decimal units"
	case "input":
		helpText += ", shown in the entered unit family"
	}

	return helpText
}

// pathKind identifies the filesystem expectation violated by a path value.
type pathKind uint8

// pathKindError is the root cause for path-kind mismatches: path and kind are
// the structured payload and Error composes the user-facing prose.
type pathKindError struct {
	path string
	kind pathKind
}

func (e *pathKindError) Error() string {
	switch e.kind {
	case pathKindExpectFile:
		return fmt.Sprintf("%q is a directory, but a file was expected", e.path)
	case pathKindExpectDir:
		return fmt.Sprintf("%q is a file, but a directory was expected", e.path)
	case pathKindExpectExecutableFile:
		return fmt.Sprintf("%q is a directory, but an executable file was expected", e.path)
	case pathKindExpectSymlink:
		return fmt.Sprintf("%q is not a symbolic link", e.path)
	default:
		return fmt.Sprintf("invalid path %q", e.path)
	}
}

// stdioCapabilityError reports a "-" value on a File or FileContent field that
// declared no tag permitting it: stdin or stdout on File, stdin on FileContent.
type stdioCapabilityError struct{}

func (stdioCapabilityError) Error() string {
	return `"-" is not allowed`
}

// emptyPathError reports a File, Dir, or FileContent value whose path is empty
// or expands to blank text.
type emptyPathError struct{}

func (emptyPathError) Error() string { return "empty path" }

// executableError is the root cause for permission deficits on regular files
// (correct path kind, missing execute bit).
type executableError struct {
	path string
}

func (e *executableError) Error() string {
	return fmt.Sprintf("%q is not executable", e.path)
}

// byteSizeFamily identifies the unit family a ByteSize renders in: the family
// captured from the parsed input, or the family forced by the field's display tag.
type byteSizeFamily uint8

// byteSizeUnit is one abbreviation in a render family's unit ladder.
type byteSizeUnit struct {
	name       string
	multiplier uint64
}

// byteSizeErrorKind identifies the byte-size parse failure mode.
type byteSizeErrorKind uint8

// byteSizeError is the root cause for byte-size parse failures.
type byteSizeError struct {
	raw      string // full input (invalid/leadingZero/basePrefix/inexactFraction/outOfRange/unknownUnit/unitNotAllowed/ambiguousUnit) or numeric prefix (invalidNumber)
	unit     string // offending unit (unknownUnit/unitNotAllowed/ambiguousUnit/leadingZero only)
	allowed  string // unit family the field restricts to (unitNotAllowed only)
	accepted string // units the field accepts, comma-separated (unknownUnit only)
	decimal  bool   // field restricts to decimal units (outOfRange only)
	kind     byteSizeErrorKind
}

// Unwrap returns strconv.ErrRange for an out-of-range byte size (bare count or
// scaled value), so every out-of-range byte size matches
// errors.Is(err, strconv.ErrRange). Other failures return nil.
func (e *byteSizeError) Unwrap() error {
	if e.kind != byteSizeErrorOutOfRange {
		return nil
	}

	return strconv.ErrRange
}

func (e *byteSizeError) Error() string {
	switch e.kind {
	case byteSizeErrorEmpty:
		return "empty byte size"
	case byteSizeErrorInvalid, byteSizeErrorLeadingZero, byteSizeErrorBasePrefix:
		return fmt.Sprintf("invalid byte size %q", e.raw)
	case byteSizeErrorInvalidNumber:
		return fmt.Sprintf("invalid byte size number %q", e.raw)
	case byteSizeErrorInexactFraction:
		return fmt.Sprintf("byte size %q is not a whole number of bytes", e.raw)
	case byteSizeErrorOutOfRange:
		return fmt.Sprintf("byte size %q is out of range", e.raw)
	case byteSizeErrorUnknownUnit:
		return fmt.Sprintf("unknown byte size unit %q in %q", e.unit, e.raw)
	case byteSizeErrorUnitNotAllowed:
		return fmt.Sprintf("byte size unit %q in %q is not allowed", e.unit, e.raw)
	case byteSizeErrorAmbiguousUnit:
		return fmt.Sprintf("ambiguous byte size unit %q in %q", e.unit, e.raw)
	default:
		return fmt.Sprintf("invalid byte size %q", e.raw)
	}
}

// Note returns the detail on the failure: the limit, the accepted units, the
// unit family the field restricts to, or the leading-zero/base-prefix rule.
// Other failures have none.
func (e *byteSizeError) Note() string {
	switch e.kind {
	case byteSizeErrorLeadingZero:
		if e.unit == "" {
			return (&intx.Error{Kind: intx.KindLeadingZero}).Note()
		}

		return "a leading zero is not allowed"
	case byteSizeErrorBasePrefix:
		return "a base prefix (0b, 0o, 0x) is only valid for a byte count without a unit"
	case byteSizeErrorOutOfRange:
		suffix := cond.If(e.decimal, "~9.22EB", "under 8EiB")

		return fmt.Sprintf("max %dB (%s)", int64(math.MaxInt64), suffix)
	case byteSizeErrorUnknownUnit:
		return "accepted units: " + e.accepted
	case byteSizeErrorUnitNotAllowed:
		return fmt.Sprintf("the field accepts %s units only", e.allowed)
	default:
		return ""
	}
}

// Hint returns the correction for an ambiguous unit, or "".
func (e *byteSizeError) Hint() string {
	if e.kind == byteSizeErrorAmbiguousUnit {
		return "use kB (1000) or KiB (1024)"
	}

	return ""
}

// byteSizeTagError reports a units or display tag value on a ByteSize field
// that names no supported family.
type byteSizeTagError struct {
	tag   string
	value string
	want  string
}

func (e *byteSizeTagError) Error() string {
	return fmt.Sprintf("unknown %s value %q (want %s)", e.tag, e.value, e.want)
}

type nopWriteCloser struct {
	io.Writer
}

func (nopWriteCloser) Close() error {
	return nil
}

// dashReadsStdin marks File as reading standard input for "-" on a field
// declaring stdin:"true"; see the binder's stdinDashReader.
func (File) dashReadsStdin() {}

// pathValue marks File as a path type; see the binder's pathValue.
func (File) pathValue() {}

// applyTags captures the declared capability tags on the value.
func (f *File) applyTags(tags FieldTags) {
	f.existing = tags.Bool("existing")
	f.stdin = tags.Bool("stdin")
	f.stdout = tags.Bool("stdout")
	f.executable = tags.Bool("executable")
	f.symlink = tags.Bool("symlink")
}

// pathValue marks FileContent as a path type; see the binder's pathValue.
func (FileContent) pathValue() {}

// readsWhileParsing marks FileContent as reading its input during coercion;
// see the binder's parseTimeReader.
func (FileContent) readsWhileParsing() {}

// dashReadsStdin marks FileContent as reading standard input for "-" on a field
// declaring stdin:"true"; see the binder's stdinDashReader.
func (FileContent) dashReadsStdin() {}

// pathValue marks Dir as a path type; see the binder's pathValue.
func (Dir) pathValue() {}

// expandPath expands environment variables and a tilde prefix in text and
// cleans the result. It returns errEmptyPath when the expansion is blank (see
// expandPathUncleaned).
func expandPath(text string) (string, error) {
	expanded, err := expandPathUncleaned(text)
	if err != nil {
		return "", err
	}

	return filepath.Clean(expanded), nil
}

// expandPathUncleaned expands environment variables and a tilde prefix in
// text without cleaning the result. It returns errEmptyPath when the expansion
// is blank, which covers empty text, whitespace, and variables that expand to
// nothing ("$UNSET" would otherwise clean to ".").
func expandPathUncleaned(text string) (string, error) {
	expanded := pathx.ExpandUncleaned(text)
	if strings.TrimSpace(expanded) == "" {
		return "", errEmptyPath
	}

	return expanded, nil
}

// resolveExecutablePath turns an expanded executable-tagged path into an
// absolute path. A bare name (no path separator, judged before the path is
// cleaned) is looked up on $PATH; any other path resolves against the working
// directory.
func resolveExecutablePath(expanded string) (string, error) {
	if !strings.ContainsAny(expanded, "/\\") && !filepath.IsAbs(expanded) {
		foundPath, err := exec.LookPath(expanded)
		if err != nil {
			return "", err
		}

		expanded = foundPath
	}

	// A relative LookPath result (a relative $PATH entry under
	// GODEBUG=execerrdot=0) and a typed relative path both become absolute,
	// so the value doesn't drift with exec.Cmd.Dir or os.Chdir.
	return filepath.Abs(expanded)
}

// byteSizeBasePrefix reports whether rawText begins with a base prefix (0x, 0o,
// 0b in either case) and returns its numeric base. "0B" is excluded so zero
// bytes in ByteSize's canonical string form parse through the unit grammar.
func byteSizeBasePrefix(rawText string) (int, bool) {
	if len(rawText) < 2 || rawText[0] != '0' || rawText == "0B" {
		return 0, false
	}

	switch rawText[1] {
	case 'x', 'X':
		return 16, true
	case 'o', 'O':
		return 8, true
	case 'b', 'B':
		return 2, true
	default:
		return 0, false
	}
}

func isBaseDigit(character byte, base int) bool {
	switch base {
	case 2:
		return character == '0' || character == '1'
	case 8:
		return character >= '0' && character <= '7'
	case 16:
		return (character >= '0' && character <= '9') ||
			(character >= 'a' && character <= 'f') ||
			(character >= 'A' && character <= 'F')
	default:
		return false
	}
}

// byteSizeParsePrefixed parses a complete base-prefixed bare byte count or
// rejects prefixed input combined with a unit or malformed digits.
func byteSizeParsePrefixed(rawText string, base int, tags FieldTags) (int64, byteSizeFamily, error) {
	if intx.IsSignedLiteral(rawText) {
		parsed, err := intx.ParseInt(rawText, 64)
		if err == nil {
			return parsed, byteSizeFamilyBytes, nil
		}

		if intErr, ok := errors.AsType[*intx.Error](err); ok && intErr.Kind == intx.KindRange {
			return 0, byteSizeFamilyUnset, &byteSizeError{
				raw:     rawText,
				decimal: tags.String("units") == "decimal",
				kind:    byteSizeErrorOutOfRange,
			}
		}

		return 0, byteSizeFamilyUnset, &byteSizeError{raw: rawText, kind: byteSizeErrorInvalid}
	}

	digitEnd := 2
	for digitEnd < len(rawText) && isBaseDigit(rawText[digitEnd], base) {
		digitEnd++
	}

	if digitEnd > 2 {
		suffix := rawText[digitEnd:]
		if _, _, ok := byteSizeUnitMultiplier(suffix); ok || suffix == "KB" {
			return 0, byteSizeFamilyUnset, &byteSizeError{raw: rawText, kind: byteSizeErrorBasePrefix}
		}
	}

	return 0, byteSizeFamilyUnset, &byteSizeError{raw: rawText, kind: byteSizeErrorInvalid}
}

func byteSizeParseUnprefixed(rawText string, tags FieldTags) (int64, byteSizeFamily, error) {
	numStr, unitStr, err := byteSizeSplitNumber(rawText)
	if err != nil {
		return 0, byteSizeFamilyUnset, err
	}

	return byteSizeParseParts(numStr, unitStr, rawText, tags)
}

// byteSizeParseParts converts the split numeric prefix and unit suffix into a
// byte count and input family, enforcing the field's declared units tag. A bare
// count and the "B" suffix capture the exact-bytes family.
func byteSizeParseParts(numStr, unitStr, rawText string, tags FieldTags) (int64, byteSizeFamily, error) {
	units := tags.String("units")

	if unitStr == "" {
		parsed, err := intx.ParseInt(numStr, 64)
		if err != nil {
			if intErr, ok := errors.AsType[*intx.Error](err); ok {
				switch intErr.Kind {
				case intx.KindRange:
					return 0, byteSizeFamilyUnset, &byteSizeError{
						raw:     rawText,
						decimal: units == "decimal",
						kind:    byteSizeErrorOutOfRange,
					}
				case intx.KindLeadingZero:
					return 0, byteSizeFamilyUnset, &byteSizeError{raw: rawText, kind: byteSizeErrorLeadingZero}
				case intx.KindSyntax:
					return 0, byteSizeFamilyUnset, &byteSizeError{raw: numStr, kind: byteSizeErrorInvalidNumber}
				}
			}

			return 0, byteSizeFamilyUnset, &byteSizeError{raw: numStr, kind: byteSizeErrorInvalidNumber}
		}

		if parsed < 0 {
			return 0, byteSizeFamilyUnset, &byteSizeError{raw: numStr, kind: byteSizeErrorInvalidNumber}
		}

		return parsed, byteSizeFamilyBytes, nil
	}

	wholeStr, _, _ := strings.Cut(numStr, ".")
	if len(wholeStr) > 1 && wholeStr[0] == '0' {
		return 0, byteSizeFamilyUnset, &byteSizeError{
			raw:  rawText,
			unit: unitStr,
			kind: byteSizeErrorLeadingZero,
		}
	}

	if unitStr == "KB" {
		return 0, byteSizeFamilyUnset, &byteSizeError{
			raw:  rawText,
			unit: unitStr,
			kind: byteSizeErrorAmbiguousUnit,
		}
	}

	multiplier, family, ok := byteSizeUnitMultiplier(unitStr)
	if !ok {
		return 0, byteSizeFamilyUnset, &byteSizeError{
			raw:      rawText,
			unit:     unitStr,
			accepted: byteSizeAcceptedUnits(units),
			kind:     byteSizeErrorUnknownUnit,
		}
	}

	if err := byteSizeCheckUnitFamily(rawText, unitStr, family, units); err != nil {
		return 0, byteSizeFamilyUnset, err
	}

	// byteSizeSplitNumber has already validated the digits, so a failed
	// scale means the byte count overflows int64.
	scaled, exact, ok := byteSizeScaleBytes(numStr, multiplier)
	if !ok {
		return 0, byteSizeFamilyUnset, &byteSizeError{
			raw:     rawText,
			decimal: units == "decimal",
			kind:    byteSizeErrorOutOfRange,
		}
	}

	if !exact {
		return 0, byteSizeFamilyUnset, &byteSizeError{raw: rawText, kind: byteSizeErrorInexactFraction}
	}

	return scaled, family, nil
}

// validateGlobTagValue adapts spec.ParseGlobPatterns to the TagSpec.Validate
// hook; ParseGlobPatterns returns a *spec.SchemaError which ParseFieldTags
// propagates unchanged.
func validateGlobTagValue(value string) error {
	_, err := spec.ParseGlobPatterns(value)

	return err
}

// fileGlobPatterns parses the glob tag value declared on the field. Nil is
// returned for absent or schema-invalid values (schema build rejects those
// before execution; hand-built tag maps yield no file candidates, since an
// invalid glob can never match).
func fileGlobPatterns(tags FieldTags) []string {
	patterns, err := spec.ParseGlobPatterns(tags.String("glob"))
	if err != nil {
		return nil
	}

	return patterns
}

func validateExecutablePath(path, typed string) error {
	info, err := os.Stat(path)
	if err != nil {
		return filex.DescribePathError("executable", typed, err)
	}

	if info.IsDir() {
		return &pathKindError{path: typed, kind: pathKindExpectExecutableFile}
	}

	if runtime.GOOS != "windows" && info.Mode()&0111 == 0 {
		return &executableError{path: typed}
	}

	return nil
}

func byteSizeUnitMultiplier(unit string) (uint64, byteSizeFamily, bool) {
	switch unit {
	case "B":
		return 1, byteSizeFamilyBytes, true
	case "kB":
		return 1000, byteSizeFamilyDecimal, true
	case "MB":
		return 1000 * 1000, byteSizeFamilyDecimal, true
	case "GB":
		return 1000 * 1000 * 1000, byteSizeFamilyDecimal, true
	case "TB":
		return 1000 * 1000 * 1000 * 1000, byteSizeFamilyDecimal, true
	case "PB":
		return 1000 * 1000 * 1000 * 1000 * 1000, byteSizeFamilyDecimal, true
	case "EB":
		return 1000 * 1000 * 1000 * 1000 * 1000 * 1000, byteSizeFamilyDecimal, true
	case "KiB":
		return 1024, byteSizeFamilyBinary, true
	case "MiB":
		return 1024 * 1024, byteSizeFamilyBinary, true
	case "GiB":
		return 1024 * 1024 * 1024, byteSizeFamilyBinary, true
	case "TiB":
		return 1024 * 1024 * 1024 * 1024, byteSizeFamilyBinary, true
	case "PiB":
		return 1024 * 1024 * 1024 * 1024 * 1024, byteSizeFamilyBinary, true
	case "EiB":
		return 1024 * 1024 * 1024 * 1024 * 1024 * 1024, byteSizeFamilyBinary, true
	default:
		return 0, byteSizeFamilyUnset, false
	}
}

// byteSizeSplitNumber splits a trimmed byte size into its numeric prefix and
// unit suffix. The prefix grammar is digits with an optional fractional part;
// malformed prefixes are reported as byte-size errors so the parser and the
// range-bound validator phrase failures identically.
func byteSizeSplitNumber(rawText string) (string, string, error) {
	numberEnd := 0
	for numberEnd < len(rawText) && rawText[numberEnd] >= '0' && rawText[numberEnd] <= '9' {
		numberEnd++
	}

	if numberEnd == 0 {
		return "", "", &byteSizeError{raw: rawText, kind: byteSizeErrorInvalid}
	}

	if numberEnd < len(rawText) && rawText[numberEnd] == '.' {
		numberEnd++
		fractionStart := numberEnd

		for numberEnd < len(rawText) && rawText[numberEnd] >= '0' && rawText[numberEnd] <= '9' {
			numberEnd++
		}

		if numberEnd == fractionStart {
			return "", "", &byteSizeError{raw: rawText, kind: byteSizeErrorInvalidNumber}
		}
	}

	numStr := rawText[:numberEnd]
	unitStr := rawText[numberEnd:]

	if strings.Contains(unitStr, ".") {
		return "", "", &byteSizeError{raw: rawText, kind: byteSizeErrorInvalidNumber}
	}

	return numStr, unitStr, nil
}

// byteSizeScaleBytes converts a numeric prefix (digits with an optional
// fractional part) into a byte count for multiplier using exact integer
// arithmetic. ok is false for malformed prefixes or byte counts that overflow
// int64; exact is false when the fractional contribution does not resolve to a
// whole number of bytes, so callers can reject lossy input. Every decimal value
// the renderer can emit is exact, so a rendered size always reparses to the
// identical byte count.
func byteSizeScaleBytes(numStr string, multiplier uint64) (int64, bool, bool) {
	wholeStr, fractionStr, _ := strings.Cut(numStr, ".")

	var whole uint64

	if wholeStr != "" {
		parsed, err := strconv.ParseUint(wholeStr, 10, 64)
		if err != nil || parsed > uint64(math.MaxInt64)/multiplier {
			return 0, false, false
		}

		whole = parsed
	}

	scaled := whole * multiplier

	fractionStr = strings.TrimRight(fractionStr, "0")
	if fractionStr == "" {
		return int64(scaled), true, true //nolint:gosec // G115: scaled is bounded by math.MaxInt64 above.
	}

	// Truncating a fraction longer than 19 significant digits would silently
	// drop information; no supported multiplier can render such a fraction
	// exactly, so it is reported as inexact.
	if len(fractionStr) > 19 {
		return 0, false, true
	}

	fraction, err := strconv.ParseUint(fractionStr, 10, 64)
	if err != nil {
		return 0, false, false
	}

	power := uint64(1)
	for range len(fractionStr) {
		power *= 10
	}

	high, low := bits.Mul64(fraction, multiplier)
	contribution, remainder := bits.Div64(high, low, power)

	if scaled > uint64(math.MaxInt64)-contribution {
		return 0, false, false
	}

	return int64(scaled + contribution), remainder == 0, true //nolint:gosec // G115: the sum is bounded by math.MaxInt64 above.
}

// byteSizeUnits returns the abbreviation units of a render family, ordered from
// largest to smallest. The unset and binary families share the IEC ladder. The
// bytes family has no ladder, so String emits exact bytes for it.
func byteSizeUnits(family byteSizeFamily) []byteSizeUnit {
	switch family {
	case byteSizeFamilyBytes:
		return nil
	case byteSizeFamilyDecimal:
		return []byteSizeUnit{
			{name: "EB", multiplier: 1000 * 1000 * 1000 * 1000 * 1000 * 1000},
			{name: "PB", multiplier: 1000 * 1000 * 1000 * 1000 * 1000},
			{name: "TB", multiplier: 1000 * 1000 * 1000 * 1000},
			{name: "GB", multiplier: 1000 * 1000 * 1000},
			{name: "MB", multiplier: 1000 * 1000},
			{name: "kB", multiplier: 1000},
		}
	default:
		return []byteSizeUnit{
			{name: "EiB", multiplier: 1024 * 1024 * 1024 * 1024 * 1024 * 1024},
			{name: "PiB", multiplier: 1024 * 1024 * 1024 * 1024 * 1024},
			{name: "TiB", multiplier: 1024 * 1024 * 1024 * 1024},
			{name: "GiB", multiplier: 1024 * 1024 * 1024},
			{name: "MiB", multiplier: 1024 * 1024},
			{name: "KiB", multiplier: 1024},
		}
	}
}

// byteSizeResolveFamily applies the display tag to the input-derived family:
// "binary" and "decimal" force a family, "input" (or absence) keeps the input's.
func byteSizeResolveFamily(inputFamily byteSizeFamily, tags FieldTags) byteSizeFamily {
	switch tags.String("display") {
	case "binary":
		return byteSizeFamilyBinary
	case "decimal":
		return byteSizeFamilyDecimal
	default:
		return inputFamily
	}
}

// byteSizeAcceptedUnits lists the unit suffixes a field accepts under its
// units tag, for the unknown-unit error: exact bytes plus the SI and IEC
// ladders, narrowed to one family by units:"decimal" or units:"binary".
func byteSizeAcceptedUnits(unitsTag string) string {
	const (
		decimal = "kB, MB, GB, TB, PB, EB"
		binary  = "KiB, MiB, GiB, TiB, PiB, EiB"
	)

	switch unitsTag {
	case "decimal":
		return "B, " + decimal
	case "binary":
		return "B, " + binary
	default:
		return "B, " + decimal + ", " + binary
	}
}

// byteSizeCheckUnitFamily rejects a parsed unit the field's units tag excludes.
func byteSizeCheckUnitFamily(rawText, unit string, family byteSizeFamily, unitsTag string) error {
	switch unitsTag {
	case "binary":
		if family == byteSizeFamilyDecimal {
			return &byteSizeError{
				raw:     rawText,
				unit:    unit,
				allowed: "binary",
				kind:    byteSizeErrorUnitNotAllowed,
			}
		}
	case "decimal":
		if family == byteSizeFamilyBinary {
			return &byteSizeError{
				raw:     rawText,
				unit:    unit,
				allowed: "decimal",
				kind:    byteSizeErrorUnitNotAllowed,
			}
		}
	}

	return nil
}

// validateByteSizeUnitsTag restricts the units tag to the supported unit families.
func validateByteSizeUnitsTag(value string) error {
	switch value {
	case "binary", "decimal", "both":
		return nil
	default:
		return &byteSizeTagError{
			tag:   "units",
			value: value,
			want:  `"binary", "decimal", or "both"`,
		}
	}
}

// validateByteSizeDisplayTag restricts the display tag to the supported render families.
func validateByteSizeDisplayTag(value string) error {
	switch value {
	case "binary", "decimal", "input":
		return nil
	default:
		return &byteSizeTagError{
			tag:   "display",
			value: value,
			want:  `"binary", "decimal", or "input"`,
		}
	}
}
