// Package tagspecsbrokentest provides a readable TagSpecs type while carrying
// a test file that intentionally fails to compile. Only tagspecsbrokenapp
// imports it, so no other test loads the broken test file.
package tagspecsbrokentest

import "github.com/conga-sh/conga"

// BrokenTestSlug declares pattern for tagspecsbrokenapp.
type BrokenTestSlug string

func (BrokenTestSlug) TagSpecs() []conga.TagSpec {
	return []conga.TagSpec{{Name: "pattern", Kind: conga.TagKindString}}
}
