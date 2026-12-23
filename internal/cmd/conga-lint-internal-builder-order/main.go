// Command conga-lint-internal-builder-order runs CONGA's repository-only
// canonical builder call order analyzer over Go packages.
package main

import (
	"github.com/conga-sh/conga/internal/analyzer"
	"github.com/conga-sh/conga/internal/analyzer/driver"
)

func main() {
	driver.Main(analyzer.BuilderOrder)
}
