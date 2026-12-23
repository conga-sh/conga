// Command conga-lint-internal-style runs CONGA's repository-only code-style
// analyzer over Go packages.
package main

import (
	"github.com/conga-sh/conga/internal/analyzer"
	"github.com/conga-sh/conga/internal/analyzer/driver"
)

func main() {
	driver.Main(analyzer.CodeStyle)
}
