// Command oasdiff is the oasdiff plugin of plugin contract 3, written on the SDK's plugin package: oasdiff compares
// two documents, and one example file holds both. Built for wasip1 it is plugins/oasdiff/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions. It is one release, 1.45.0: the rules the entries list (rules.go) are
// that release's, and a later one adds rules. A test holds it to the manifest's.
const toolVersions = ">=1.45.0 <1.45.1"

// New is the plugin: oasdiff, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Oasdiff{}, "oasdiff", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "oasdiff: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
