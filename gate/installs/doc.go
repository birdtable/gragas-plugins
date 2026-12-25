// Package installs holds the install words of every plugin bundle, and of every plugin's embedded adapter, to one
// exact release of each package they name (supply.age.1): an npm package by its row in plugins/installs.yaml, past the
// release-age window, and a Go module by its exact tag. The one `go get -tool` it reads is the project's own tool, exactly
// `go get -modfile=tools/go.mod -tool` of the go plugin's analyzers at `@v{version}`, the placeholder unfilled, and it has no
// row. Its test is the whole of it.
// answers_test.go holds one more thing of every bundle: no stored answer wants the plugin's own fault.
package installs
