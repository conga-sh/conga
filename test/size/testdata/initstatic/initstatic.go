package initstatic

import "github.com/conga-sh/conga/internal/sentinel"

// IsRedirectTarget uses the imported sentinel only inside a function, so the
// package needs no dynamic initializer.
func IsRedirectTarget(err error) bool {
	return err == sentinel.ErrRedirectTarget
}
