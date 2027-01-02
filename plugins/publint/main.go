// Command publint is the publint plugin of plugin contract 4, written on the SDK's plugin package: build writes the
// script that judges the pack a project's build step made of each of its packages. Built for wasip1 it is
// plugins/publint/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions: one release, since the script runs at no other.
const toolVersions = ">=0.3.25 <0.3.26"

// New is the plugin: publint, behind the guard of the tool version range.
func New() (plugin.Plugin, error) {
	return declarative.Guard(Publint{}, "publint", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "publint: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
