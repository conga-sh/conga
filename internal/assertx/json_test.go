package assertx_test

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/assertx"
)

var (
	errTimestampCheck = errors.New("timestamp must be 2026-12-21T12:00:00Z")
	errWorkdirCheck   = errors.New("working directory must be /tmp/é")
)

func jsonTestChecks() map[string]func(value string) error {
	return map[string]func(value string) error{
		"<TIMESTAMP>": func(value string) error {
			if value != "2026-12-21T12:00:00Z" {
				return errTimestampCheck
			}

			return nil
		},
		"<WORKDIR>": func(value string) error {
			if value != "/tmp/é" {
				return errWorkdirCheck
			}

			return nil
		},
	}
}

func jsonFormatError(t *testing.T, text string) string {
	t.Helper()

	value := jsontext.Value(text)
	err := value.Format(
		jsontext.PreserveRawStrings(true),
		jsontext.Multiline(true),
		jsontext.WithIndent("  "),
	)
	assert.Error(t, err)

	return err.Error()
}

func TestEqualJSON(t *testing.T) {
	t.Parallel()

	invalidExpected := jsonFormatError(t, `{bad`)
	emptyExpected := jsonFormatError(t, ``)
	twoDocsExpected := jsonFormatError(t, `{}{}`)
	duplicateExpected := jsonFormatError(t, `{"a":1,"a":2}`)
	invalidUTF8ExpectedText := "{\"a\":\"\xff\"}"
	invalidUTF8Expected := jsonFormatError(t, invalidUTF8ExpectedText)
	invalidActual := jsonFormatError(t, `{bad`)
	emptyActual := jsonFormatError(t, ``)
	twoDocsActual := jsonFormatError(t, `{}{}`)
	duplicateActualText := `{"timestamp":"2026-12-21T12:00:00Z","dir":"/tmp/é","dir":"/tmp/é"}`
	duplicateActual := jsonFormatError(t, duplicateActualText)
	invalidUTF8ActualText := "{\"timestamp\":\"\xff\",\"dir\":\"/tmp/é\"}"
	invalidUTF8Actual := jsonFormatError(t, invalidUTF8ActualText)

	const bothPlaceholders = `{"timestamp":"<TIMESTAMP>","dir":"<WORKDIR>"}`

	checks := jsonTestChecks()

	cases := []struct {
		name     string
		expected string
		actual   string
		want     []string
	}{
		{
			name:     "identical text passes",
			expected: bothPlaceholders,
			actual:   `{"timestamp":"2026-12-21T12:00:00Z","dir":"/tmp/é"}`,
		},
		{
			name:     "placeholder in nested object passes",
			expected: `{"when":{"at":"<TIMESTAMP>"},"dir":"<WORKDIR>"}`,
			actual:   `{"when":{"at":"2026-12-21T12:00:00Z"},"dir":"/tmp/é"}`,
		},
		{
			name:     "placeholder in an object nested in an array passes",
			expected: `{"rows":[{"when":"<TIMESTAMP>","dir":"<WORKDIR>"}]}`,
			actual:   `{"rows":[{"when":"2026-12-21T12:00:00Z","dir":"/tmp/é"}]}`,
		},
		{
			name:     "placeholders in two array elements pass",
			expected: `{"when":["<TIMESTAMP>","<TIMESTAMP>"],"dir":"<WORKDIR>"}`,
			actual:   `{"when":["2026-12-21T12:00:00Z","2026-12-21T12:00:00Z"],"dir":"/tmp/é"}`,
		},
		{
			name:     "escaped actual value passes the decoded check",
			expected: `{"timestamp":"<TIMESTAMP>","dir":"<WORKDIR>"}`,
			actual:   `{"timestamp":"2026-12-21T12:00:00Z","dir":"/tmp/\u00e9"}`,
		},
		{
			name:     "placeholder text as a member name is ordinary",
			expected: `{"<WORKDIR>":"x","timestamp":"<TIMESTAMP>","dir":"<WORKDIR>"}`,
			actual:   `{"<WORKDIR>":"x","timestamp":"2026-12-21T12:00:00Z","dir":"/tmp/é"}`,
		},
		{
			name:     "placeholder text as a nested member name is ordinary",
			expected: `{"rows":[{"<WORKDIR>":"x","when":"<TIMESTAMP>","dir":"<WORKDIR>"}]}`,
			actual:   `{"rows":[{"<WORKDIR>":"x","when":"2026-12-21T12:00:00Z","dir":"/tmp/é"}]}`,
		},
		{
			name:     "expected is invalid",
			expected: `{bad`,
			actual:   `{}`,
			want:     []string{"Expected JSON is not valid:\nError: " + invalidExpected},
		},
		{
			name:     "expected is empty",
			expected: ``,
			actual:   `{}`,
			want:     []string{"Expected JSON is not valid:\nError: " + emptyExpected},
		},
		{
			name:     "expected holds two documents",
			expected: `{}{}`,
			actual:   `{}`,
			want:     []string{"Expected JSON is not valid:\nError: " + twoDocsExpected},
		},
		{
			name:     "expected holds a duplicate key",
			expected: `{"a":1,"a":2}`,
			actual:   `{"a":1}`,
			want:     []string{"Expected JSON is not valid:\nError: " + duplicateExpected},
		},
		{
			name:     "expected holds invalid UTF-8",
			expected: invalidUTF8ExpectedText,
			actual:   `{}`,
			want:     []string{"Expected JSON is not valid:\nError: " + invalidUTF8Expected},
		},
		{
			name:     "actual is invalid",
			expected: bothPlaceholders,
			actual:   `{bad`,
			want:     []string{fmt.Sprintf("Actual JSON is not valid:\nError:  %s\nActual: %q", invalidActual, `{bad`)},
		},
		{
			name:     "actual is empty",
			expected: bothPlaceholders,
			actual:   ``,
			want:     []string{fmt.Sprintf("Actual JSON is not valid:\nError:  %s\nActual: %q", emptyActual, ``)},
		},
		{
			name:     "actual holds two documents",
			expected: bothPlaceholders,
			actual:   `{}{}`,
			want:     []string{fmt.Sprintf("Actual JSON is not valid:\nError:  %s\nActual: %q", twoDocsActual, `{}{}`)},
		},
		{
			name:     "actual holds a duplicate key",
			expected: bothPlaceholders,
			actual:   duplicateActualText,
			want: []string{
				fmt.Sprintf("Actual JSON is not valid:\nError:  %s\nActual: %q", duplicateActual, duplicateActualText),
			},
		},
		{
			name:     "actual holds invalid UTF-8",
			expected: bothPlaceholders,
			actual:   invalidUTF8ActualText,
			want: []string{
				fmt.Sprintf(
					"Actual JSON is not valid:\nError:  %s\nActual: %q",
					invalidUTF8Actual,
					invalidUTF8ActualText,
				),
			},
		},
		{
			name:     "one placeholder is missing from expected",
			expected: `{"timestamp":"<TIMESTAMP>"}`,
			actual:   `{"timestamp":"2026-12-21T12:00:00Z"}`,
			want:     []string{`Placeholder "<WORKDIR>" is not in the expected JSON`},
		},
		{
			name:     "two placeholders are missing from expected",
			expected: `{}`,
			actual:   `{}`,
			want:     []string{`Placeholder "<TIMESTAMP>" is not in the expected JSON`},
		},
		{
			name:     "check fails on timestamp",
			expected: bothPlaceholders,
			actual:   `{"timestamp":"2000-01-01T00:00:00Z","dir":"/tmp/é"}`,
			want: []string{
				fmt.Sprintf(
					"Unexpected value for <TIMESTAMP> at /timestamp:\nValue: %q\nError: %v",
					"2000-01-01T00:00:00Z",
					errTimestampCheck,
				),
			},
		},
		{
			name:     "check fails on workdir",
			expected: bothPlaceholders,
			actual:   `{"timestamp":"2026-12-21T12:00:00Z","dir":"relative"}`,
			want: []string{
				fmt.Sprintf(
					"Unexpected value for <WORKDIR> at /dir:\nValue: %q\nError: %v",
					"relative",
					errWorkdirCheck,
				),
			},
		},
		{
			name:     "actual holds the placeholder text itself",
			expected: bothPlaceholders,
			actual:   `{"timestamp":"<TIMESTAMP>","dir":"/tmp/é"}`,
			want: []string{
				fmt.Sprintf(
					"Unexpected value for <TIMESTAMP> at /timestamp:\nValue: %q\nError: %v",
					"<TIMESTAMP>",
					errTimestampCheck,
				),
			},
		},
		{
			name:     "missing key differs",
			expected: bothPlaceholders,
			actual:   `{"timestamp":"2026-12-21T12:00:00Z"}`,
			want: []string{`Expected JSON documents to be equal:
 {
-  "timestamp": "<TIMESTAMP>",
-  "dir": "<WORKDIR>"
+  "timestamp": "<TIMESTAMP>"
 }`},
		},
		{
			name:     "null at placeholder differs",
			expected: bothPlaceholders,
			actual:   `{"timestamp":null,"dir":"/tmp/é"}`,
			want: []string{`Expected JSON documents to be equal:
 {
-  "timestamp": "<TIMESTAMP>",
+  "timestamp": null,
   "dir": "<WORKDIR>"
 }`},
		},
		{
			name:     "swapped keys differ",
			expected: bothPlaceholders,
			actual:   `{"dir":"/tmp/é","timestamp":"2026-12-21T12:00:00Z"}`,
			want: []string{`Expected JSON documents to be equal:
 {
-  "timestamp": "<TIMESTAMP>",
-  "dir": "<WORKDIR>"
+  "dir": "<WORKDIR>",
+  "timestamp": "<TIMESTAMP>"
 }`},
		},
		{
			name:     "number spelling differs",
			expected: `{"timestamp":"<TIMESTAMP>","dir":"<WORKDIR>","n":1}`,
			actual:   `{"timestamp":"2026-12-21T12:00:00Z","dir":"/tmp/é","n":1.0}`,
			want: []string{`Expected JSON documents to be equal:
 {
   "timestamp": "<TIMESTAMP>",
   "dir": "<WORKDIR>",
-  "n": 1
+  "n": 1.0
 }`},
		},
		{
			name:     "escaped spelling of the same character differs",
			expected: `{"label":"é","timestamp":"<TIMESTAMP>","dir":"<WORKDIR>"}`,
			actual:   `{"label":"\u00e9","timestamp":"2026-12-21T12:00:00Z","dir":"/tmp/é"}`,
			want: []string{`Expected JSON documents to be equal:
 {
-  "label": "é",
+  "label": "\u00e9",
   "timestamp": "<TIMESTAMP>",
   "dir": "<WORKDIR>"
 }`},
		},
		{
			name:     "extra final newline differs only in whitespace",
			expected: bothPlaceholders,
			actual:   `{"timestamp":"2026-12-21T12:00:00Z","dir":"/tmp/é"}` + "\n",
			want: []string{
				fmt.Sprintf(
					"Expected JSON documents to have the same whitespace:\nExpected: %q\nActual:   %q",
					bothPlaceholders,
					bothPlaceholders+"\n",
				),
			},
		},
		{
			name:     "pretty whitespace differs only in whitespace",
			expected: bothPlaceholders,
			actual:   "{\n  \"timestamp\" : \"2026-12-21T12:00:00Z\",\n  \"dir\": \"/tmp/é\"\n}",
			want: []string{
				fmt.Sprintf(
					"Expected JSON documents to have the same whitespace:\nExpected: %q\nActual:   %q",
					bothPlaceholders,
					"{\n  \"timestamp\" : \"<TIMESTAMP>\",\n  \"dir\": \"<WORKDIR>\"\n}",
				),
			},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.EqualJSON(mock, testCase.expected, testCase.actual, checks)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}

func TestEqualJSON_WithoutChecks(t *testing.T) {
	t.Parallel()

	mock := &mockTB{}

	assertx.EqualJSON(mock, `{"key":"value"}`, `{"key":"value"}`, nil)

	assert.Equal(t, []string(nil), mock.messages)
}

func TestValidJSON(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		data []byte
		want []string
	}{
		{name: "object passes", data: []byte(`{"key": "value"}`)},
		{name: "scalar passes", data: []byte(`1`)},
		{name: "surrounding whitespace passes", data: []byte(" null \n")},
		{name: "syntax error fails", data: []byte(`{bad`), want: []string{"Expected valid JSON:\nData: \"{bad\""}},
		{name: "nil fails", data: nil, want: []string{"Expected valid JSON:\nData: \"\""}},
		{name: "trailing data fails", data: []byte(`{} {}`), want: []string{"Expected valid JSON:\nData: \"{} {}\""}},
		{name: "repeated key fails", data: []byte(`{"a":1,"a":2}`), want: []string{"Expected valid JSON:\nData: \"{\\\"a\\\":1,\\\"a\\\":2}\""}},
		{name: "invalid UTF-8 fails", data: []byte("\"bad\xff\""), want: []string{"Expected valid JSON:\nData: \"\\\"bad\\xff\\\"\""}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mock := &mockTB{}

			assertx.ValidJSON(mock, testCase.data)

			assert.Equal(t, testCase.want, mock.messages)
		})
	}
}
