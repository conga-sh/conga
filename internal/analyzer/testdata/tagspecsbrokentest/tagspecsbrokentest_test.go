package tagspecsbrokentest

// Intentional compile error: conga-lint on an importer must filter out this
// test variant and still report only the importer's finding with exit 3.
var _ int = "not an int"
