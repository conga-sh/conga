// Package uri provides an optional standard library binding for url.URL and
// *url.URL fields. Values may use any scheme, such as https:, file: or mailto:.
//
// Mount [RegisterURL] to register both types. The parser trims input, rejects
// empty and whitespace-only values, and requires a scheme:
//
//	type CLI struct {
//		Endpoint conga.OptionalFlag[*url.URL] `help:"API endpoint"`
//	}
//
//	app := conga.New[CLI]().Use(uri.RegisterURL)
//
// See https://docs.conga.sh/reference/domain-types/ for the domain type
// reference.
package uri

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/conga-sh/conga"
)

// RegisterURL mounts url.URL and *url.URL support onto the app builder: the
// parser trims input, rejects empty and whitespace-only values, and rejects
// values that don't parse or have no scheme. URLs can't be enumerated, so no
// completion predictor is attached. Apply with app.Use.
func RegisterURL[T any](app *conga.App[T]) {
	app.RegisterType(parseURL)
}

// rejectedError reports a value that is not a usable URL.
type rejectedError struct {
	message string
	note    string
}

func (e rejectedError) Error() string {
	return e.message
}

// Note returns the detail on the rejection, or "".
func (e rejectedError) Note() string {
	return e.note
}

func parseURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)

	parsedURL, err := url.Parse(trimmed)
	if trimmed == "" || err != nil {
		return nil, rejectURL(trimmed)
	}

	if parsedURL.Scheme == "" {
		rejection := rejectURL(trimmed)
		rejection.note = "missing scheme, e.g. https://"

		return nil, rejection
	}

	return parsedURL, nil
}

func rejectURL(value string) rejectedError {
	return rejectedError{message: fmt.Sprintf("invalid URL %q", value)}
}
