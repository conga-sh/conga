// Command conga-lint runs CONGA's static schema analyzer over Go packages.
//
// A plain report run (-test and package patterns) prints each
// diagnostic with its file path relative to the working directory, matching
// the paths go vet prints. Every other invocation, including -fix, -diff,
// -json, -c, -debug, -help, and the go vet -vettool protocol, runs the
// standard golang.org/x/tools singlechecker driver unchanged.
//
// Building and running conga-lint requires a Go 1.27+ toolchain so method-level
// generic type parameters are supported at parse time.
package main

import (
	"github.com/conga-sh/conga/internal/analyzer"
	"github.com/conga-sh/conga/internal/analyzer/driver"
)

func main() {
	driver.Main(analyzer.Analyzer)
}
