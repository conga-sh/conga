package decoder_test

import (
	"bytes"
	"encoding/json/jsontext"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/alecthomas/assert/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"

	jsonv1 "encoding/json" //nolint:depguard // the reference decoder that keeps a number's text
	jsonv2 "encoding/json/v2"
	hclv2 "github.com/hashicorp/hcl/v2"

	"github.com/conga-sh/conga/decoder"
	"github.com/conga-sh/conga/decoder/hcl"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/decoder/toml"
	"github.com/conga-sh/conga/decoder/yaml"
)

// errorPosition matches the position at the start of a decoder's error.
var errorPosition = regexp.MustCompile(`^line (\d+)(?:, column (\d+))?`)

// largeExponent matches text that holds an exponent of four or more digits.
var largeExponent = regexp.MustCompile(`[eEpP][+-]?\d{4}`)

// splitExponent matches text that ends part way through a number's exponent.
var splitExponent = regexp.MustCompile(`[\d.][eEpP][+-]?\d*$`)

// FuzzJSON checks that Decode accepts and rejects what encoding/json/v2 does,
// apart from an input of only whitespace, which gives an empty object, and that
// an accepted tree equals encoding/json's decoding with UseNumber. Errors are
// one line, and every position lies inside the input.
func FuzzJSON(f *testing.F) {
	for _, seed := range []string{
		`{"a":1.10,"b":[true,null,"x"],"c":{"d":1e500}}`,
		`{"a":1,"a":2}`,
		`null`,
		`{"\u00e9":"\ud83d\ude80"}`,
		"{\n \"a\" : -0\n}",
		"{\"é\": \"東京\", }",
		`{} x`,
		`[1]`,
		" \n",
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		object, err := decodeChecked(t, json.Decode, data, false)

		if len(bytes.Trim(data, " \t\r\n")) == 0 {
			assert.NoError(t, err, "%q", data)
			assert.Equal(t, 0, object.Len(), "%q", data)

			return
		}

		// Raw member values check the syntax alone: a number too large for
		// float64 is valid.
		var members map[string]jsontext.Value

		referenceErr := jsonv2.Unmarshal(data, &members)
		if referenceErr != nil {
			assert.Error(t, err, "accepted %q, encoding/json/v2: %v", data, referenceErr)

			return
		}

		assert.NoError(t, err, "%q", data)

		reference := jsonv1.NewDecoder(bytes.NewReader(data))
		reference.UseNumber()

		var want map[string]any

		assert.NoError(t, reference.Decode(&want), "%q", data)

		if want == nil {
			want = map[string]any{}
		}

		assert.Equal(t, want, plainObject(object), "%q", data)
	})
}

// FuzzYAML checks that Decode never panics, that its errors are one line, and
// that every position lies inside the input.
func FuzzYAML(f *testing.F) {
	for _, seed := range []string{
		"a: 1\nb: [x, y]\n",
		"a: &x {b: 1}\nc:\n  <<: *x\n  d: 2\n",
		"? [a]\n: 1\n",
		"a: !!int 1",
		"a: 'x\n  y'\n",
		"~: 1\na: {~: 2}\n",
		"a: |\n  x\n",
		"a: 1\n---\nb: 2",
		"- 1",
		"é: ü",
		// The library reports the line after the last one.
		"0: \n00",
		// An empty value sits one past the end of its line.
		"a:",
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = decodeChecked(t, yaml.Decode, data, true)
	})
}

// FuzzTOML checks that Decode never panics, that its errors are one line, and
// that the position of an error lies inside the input. TOML trees carry no
// positions.
func FuzzTOML(f *testing.F) {
	for _, seed := range []string{
		"a = 1979-05-27",
		"a = 1979-05-27T07:32:00",
		"a=1\n[b]\nc=1979-05-27T07:32:00Z\nd=[1,2]\n",
		"a='''x\ny'''\n",
		"[[t]]\na=1.5\n",
		"a=07:32:00\nb=inf\n",
		"é=1",
		"a = 1 b",
		"\"é\" = x",
		"name = \"café",
		"name = \"東京",
		"a = [1, # é",
		// The error sits one past the end of its line.
		"a\n",
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = decodeChecked(t, toml.Decode, data, false)
	})
}

// FuzzHCL checks that Decode never panics, that its errors are one line, and
// that every position lies inside the input.
func FuzzHCL(f *testing.F) {
	for _, seed := range []string{
		"a = 1\nb { c = [1,\"x\"] }\n",
		"a = { x = 1, \"y\" = 2 }",
		"a = <<E\nx\nE\n",
		"a = \"${1+2}\"",
		"a = [for x in [1] : x]",
		"b \"l\" {}",
		"a = null",
		"a = 1.10",
		"a = {(1)=2}",
		"a = true ? 1 : \"x\"",
		"a = -1e400",
		"a = 1 \xe5卍",
		"a = 1e8888888",
		"a = \"x${1e8888888}\"",
		"a = 1.5e-8888888 == 2.5",
		"a = 88*8888E88881",
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		// Exclusion: arithmetic on a quoted number with a large exponent, such
		// as "1e8888888" * 1, does not finish in the HCL library.
		if quotesLargeExponent(data) {
			t.Skip()
		}

		// Exclusion: the HCL library miscounts columns when an invalid byte
		// comes directly before a multi-byte character, so positions are
		// checked only for UTF-8 input.
		if !utf8.Valid(data) {
			if _, err := hcl.Decode(data); err != nil {
				checkMessage(t, data, err)
			}

			return
		}

		_, _ = decodeChecked(t, hcl.Decode, data, false)
	})
}

// FuzzDocumentTree writes a tree the program chooses as JSON, YAML, TOML and
// HCL, and checks that each decodes to the same keys, kinds and text in order,
// with every key and value at the line and column where it was written. TOML
// trees carry no positions.
func FuzzDocumentTree(f *testing.F) {
	// A list of scalars, then an object, with line breaks and padding.
	f.Add([]byte{2, 0, 0, 5, 3, 1, 1, 3, 2, 0, 3, 1, 1, 6, 2, 1, 2, 4, 3, 1, 4})
	// A string, a list that holds an object, and another string.
	f.Add([]byte{3, 1, 2, 4, 2, 1, 5, 2, 0, 6, 1, 0, 0, 1, 3, 2, 1, 1, 0})

	// The YAML decoder keeps the text of a scalar, so its scalars are strings,
	// and JSON has one kind of number.
	syntaxes := []documentSyntax{
		{
			name:      "json",
			decode:    json.Decode,
			braces:    true,
			assign:    ":",
			newlines:  true,
			integer:   decoder.KindNumber,
			float:     decoder.KindNumber,
			boolean:   decoder.KindBool,
			positions: true,
		},
		{
			name:      "yaml",
			decode:    yaml.Decode,
			braces:    true,
			assign:    ": ",
			newlines:  true,
			integer:   decoder.KindString,
			float:     decoder.KindString,
			boolean:   decoder.KindString,
			positions: true,
		},
		{
			name:    "toml",
			decode:  toml.Decode,
			assign:  "=",
			integer: decoder.KindInt,
			float:   decoder.KindFloat,
			boolean: decoder.KindBool,
		},
		{
			name:      "hcl",
			decode:    hcl.Decode,
			assign:    "=",
			newlines:  true,
			integer:   decoder.KindInt,
			float:     decoder.KindFloat,
			boolean:   decoder.KindBool,
			positions: true,
		},
	}

	f.Fuzz(func(t *testing.T, program []byte) {
		for _, syntax := range syntaxes {
			writer := &documentWriter{documentSyntax: syntax, program: program}
			writer.document()
			document := writer.text.String()

			object, err := syntax.decode([]byte(document))

			assert.NoError(t, err, "%s rejects %q", syntax.name, document)

			var outline strings.Builder

			outlineObject(&outline, object)

			assert.Equal(t, writer.outline.String(), outline.String(), "%s %q", syntax.name, document)
		}
	})
}

// decodeChecked decodes data and checks what holds for any input: an error is
// one non-empty line, and every position, in the tree or at the start of the
// error, lies inside the input.
func decodeChecked(t *testing.T, decode decoder.Func, data []byte, isYAML bool) (*decoder.Object, error) {
	t.Helper()

	object, err := decode(data)
	if err == nil {
		checkObjectPositions(t, data, object, isYAML)

		return object, nil
	}

	message := checkMessage(t, data, err)

	if match := errorPosition.FindStringSubmatch(message); match != nil {
		position := decoder.Pos{}
		position.Line, _ = strconv.Atoi(match[1])
		position.Column = 1

		if match[2] != "" {
			position.Column, _ = strconv.Atoi(match[2])
		}

		checkPosition(t, data, position, isYAML, message)
	}

	return nil, err
}

// checkMessage checks that an error is one non-empty line, and returns it.
func checkMessage(t *testing.T, data []byte, err error) string {
	t.Helper()

	message := err.Error()
	assert.NotEqual(t, "", message, "%q", data)
	assert.NotContains(t, message, "\n", "%q", data)

	return message
}

// quotesLargeExponent reports whether a quoted string or heredoc in data writes
// a number with an exponent of four or more digits, either in its own text or
// with the rest of the exponent interpolated, as "1e${8888888}" does. Numbers
// outside quoted text do not count.
func quotesLargeExponent(data []byte) bool {
	tokens, _ := hclsyntax.LexConfig(data, "", hclv2.Pos{Line: 1, Column: 1})

	for index, token := range tokens {
		if token.Type != hclsyntax.TokenQuotedLit && token.Type != hclsyntax.TokenStringLit {
			continue
		}

		if largeExponent.Match(token.Bytes) {
			return true
		}

		if !splitExponent.Match(token.Bytes) ||
			index+2 >= len(tokens) ||
			tokens[index+1].Type != hclsyntax.TokenTemplateInterp {
			continue
		}

		if next := tokens[index+2].Type; next == hclsyntax.TokenNumberLit || next == hclsyntax.TokenOQuote {
			return true
		}
	}

	return false
}

func checkObjectPositions(t *testing.T, data []byte, object *decoder.Object, isYAML bool) {
	t.Helper()

	for _, entry := range object.Entries() {
		checkPosition(t, data, entry.KeyPos, isYAML, "key "+entry.Key)
		checkValuePositions(t, data, entry.Value, isYAML)
	}
}

func checkValuePositions(t *testing.T, data []byte, value decoder.Value, isYAML bool) {
	t.Helper()

	checkPosition(t, data, value.Pos(), isYAML, "value "+value.Text())

	if value.Kind() == decoder.KindList {
		for _, item := range value.Items() {
			checkValuePositions(t, data, item, isYAML)
		}
	} else if value.Kind() == decoder.KindObject {
		checkObjectPositions(t, data, value.Object(), isYAML)
	}
}

// checkPosition checks that a position names a line of data and a column, in
// characters, no further than one past the end of that line.
func checkPosition(t *testing.T, data []byte, position decoder.Pos, isYAML bool, subject string) {
	t.Helper()

	if !position.Valid() {
		return
	}

	text := string(data)

	if isYAML {
		// Exclusion: the YAML library also reads UTF-16 and counts lines after
		// decoding it, so positions are checked only for UTF-8 input.
		if !utf8.Valid(data) {
			return
		}

		// Every line break YAML knows counts as "\n".
		lineBreaks := strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u0085", "\n", "\u2028", "\n", "\u2029", "\n")
		text = lineBreaks.Replace(text)
	}

	lines := strings.Split(text, "\n")

	// Exclusion: the YAML library puts an error or an empty value at the end of
	// the input on the line after the last one, in column 1.
	if isYAML && position.Line == len(lines)+1 && position.Column == 1 {
		return
	}

	assert.True(t, position.Line <= len(lines), "%s at %s is outside %q", subject, position, data)

	width := utf8.RuneCountInString(lines[position.Line-1])
	assert.True(t, position.Column >= 1 && position.Column <= width+1, "%s at %s is outside %q", subject, position, data)
}

// plainObject returns object as encoding/json decodes it with UseNumber.
func plainObject(object *decoder.Object) map[string]any {
	result := map[string]any{}

	for _, entry := range object.Entries() {
		result[entry.Key] = plainValue(entry.Value)
	}

	return result
}

func plainValue(value decoder.Value) any {
	switch value.Kind() {
	case decoder.KindNull:
		return nil
	case decoder.KindBool:
		return value.Text() == "true"
	case decoder.KindNumber:
		return jsonv1.Number(value.Text())
	case decoder.KindString:
		return value.Text()
	case decoder.KindList:
		items := []any{}
		for _, item := range value.Items() {
			items = append(items, plainValue(item))
		}

		return items
	case decoder.KindObject:
		return plainObject(value.Object())
	default:
		// JSON decodes to no other kind, so this fails the comparison.
		return value.Kind()
	}
}

// documentSyntax is how one format writes a tree, and what its decoder gives.
type documentSyntax struct {
	name      string
	decode    decoder.Func
	braces    bool   // the document is one object in braces, not "key = value" lines
	assign    string // between a key and its value
	newlines  bool   // a line break may stand between two members of a nested object
	integer   decoder.Kind
	float     decoder.Kind
	boolean   decoder.Kind
	positions bool
}

// documentWriter writes a document in one syntax, along with the outline its
// decoded tree must have. Each choice takes the next byte of program, and zero
// once the program runs out.
type documentWriter struct {
	documentSyntax

	program []byte
	text    strings.Builder
	outline strings.Builder
}

func (w *documentWriter) document() {
	if !w.braces {
		w.members(0, "\n", false)
		w.text.WriteByte('\n')

		return
	}

	w.text.WriteByte('{')
	w.members(0, ",", true)
	w.text.WriteByte('}')
}

// members writes up to three "key = value" pairs.
func (w *documentWriter) members(depth int, separator string, quoted bool) {
	for index := range w.next() % 4 {
		if index > 0 {
			w.text.WriteString(separator)
		}

		w.space(w.newlines && depth > 0)

		key := "k" + strconv.Itoa(index)
		fmt.Fprintf(&w.outline, "%s key %s\n", w.position(), key)

		if quoted {
			key = strconv.Quote(key)
		}

		w.text.WriteString(key + w.assign)
		w.space(false)
		w.value(depth)
	}
}

// value writes a scalar, or a list or object nested at most three deep.
func (w *documentWriter) value(depth int) {
	switch choice := w.next() % 7; {
	case choice == 1:
		w.scalar(w.integer, "12", "12")
	case choice == 2:
		w.scalar(w.float, "1.5", "1.5")
	case choice == 3:
		w.scalar(w.boolean, "true", "true")
	case choice == 4:
		w.scalar(decoder.KindString, `"é\n\"x"`, "é\n\"x")
	case choice == 5 && depth < 3:
		w.list(depth)
	case choice == 6 && depth < 3:
		fmt.Fprintf(&w.outline, "%s object\n", w.position())
		w.text.WriteByte('{')
		w.members(depth+1, ",", true)
		w.text.WriteByte('}')
		w.outline.WriteString("end\n")
	default:
		w.scalar(decoder.KindString, `"a b"`, "a b")
	}
}

func (w *documentWriter) list(depth int) {
	fmt.Fprintf(&w.outline, "%s list\n", w.position())
	w.text.WriteByte('[')

	for index := range w.next() % 4 {
		if index > 0 {
			w.text.WriteByte(',')
		}

		w.space(true)
		w.value(depth + 1)
	}

	w.text.WriteByte(']')
	w.outline.WriteString("end\n")
}

func (w *documentWriter) scalar(kind decoder.Kind, literal, text string) {
	fmt.Fprintf(&w.outline, "%s %s %q\n", w.position(), kind, text)
	w.text.WriteString(literal)
}

// space writes up to two spaces, after a line break when newlines allows one.
func (w *documentWriter) space(newlines bool) {
	choice := w.next()
	if newlines && choice%4 == 3 {
		w.text.WriteByte('\n')
	}

	w.text.WriteString(strings.Repeat(" ", choice%3))
}

// position is where the next byte of the document goes.
func (w *documentWriter) position() string {
	if !w.positions {
		return ""
	}

	written := w.text.String()
	line := strings.Count(written, "\n") + 1
	lineStart := strings.LastIndexByte(written, '\n') + 1
	column := utf8.RuneCountInString(written[lineStart:]) + 1

	return decoder.Pos{Line: line, Column: column}.String()
}

func (w *documentWriter) next() int {
	if len(w.program) == 0 {
		return 0
	}

	choice := int(w.program[0])
	w.program = w.program[1:]

	return choice
}

func outlineObject(builder *strings.Builder, object *decoder.Object) {
	for _, entry := range object.Entries() {
		fmt.Fprintf(builder, "%s key %s\n", entry.KeyPos, entry.Key)
		outlineValue(builder, entry.Value)
	}
}

func outlineValue(builder *strings.Builder, value decoder.Value) {
	switch value.Kind() {
	case decoder.KindList:
		fmt.Fprintf(builder, "%s list\n", value.Pos())

		for _, item := range value.Items() {
			outlineValue(builder, item)
		}

		builder.WriteString("end\n")
	case decoder.KindObject:
		fmt.Fprintf(builder, "%s object\n", value.Pos())
		outlineObject(builder, value.Object())
		builder.WriteString("end\n")
	default:
		fmt.Fprintf(builder, "%s %s %q\n", value.Pos(), value.Kind(), value.Text())
	}
}
