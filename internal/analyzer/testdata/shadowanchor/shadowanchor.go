// Package shadowanchor anchors a CLI whose ancestor-shadowing collision lives
// in shadowlib: the diagnostic sits at the anchor and its note at the
// ancestor's field in shadowlib.
package shadowanchor

import (
	"github.com/conga-sh/conga"

	"congalint.test/fixtures/shadowlib"
)

var _ = conga.New[shadowlib.Root]() // want `^struct Child field Verbose: duplicate flag --verbose$`
