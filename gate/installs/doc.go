// Package installs holds the install words of every plugin bundle, and of every plugin's embedded adapter, to one
// exact release of each package they name (supply.age.1): an npm package by its row in plugins/installs.yaml, past the
// release-age window, and a Go module by its exact tag. Its test is the whole of it.
package installs
