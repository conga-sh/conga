package initdynamic

import "github.com/conga-sh/conga/internal/sentinel"

// ErrReexported re-exports an imported sentinel variable, which requires a
// dynamic package-level initializer.
var ErrReexported = sentinel.ErrRedirectTarget
