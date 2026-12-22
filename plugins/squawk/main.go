// Command squawk is the Squawk plugin of plugin contract 3, written on the SDK's plugin package: squawk prints no
// effective config and no list of its rules. Built for wasip1 it is plugins/squawk/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions. It is one release, 2.75.0: the rules the entries list (rules.go) are
// read from that release's source, and a later one may add a rule. A test holds it to the manifest's.
const toolVersions = ">=2.75.0 <2.76.0"

// New is the plugin: squawk, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Squawk{}, "squawk", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "squawk: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
