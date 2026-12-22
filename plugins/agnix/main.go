// Command agnix is the agnix plugin of plugin contract 3, written on the SDK's plugin package: agnix prints no list
// of the rules a config runs, so the plugin holds the list of one release and reads the config itself. Built for
// wasip1 it is plugins/agnix/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions: the one release whose rules rules.txt lists.
const toolVersions = ">=0.62.0 <0.62.1"

// New is the plugin: Agnix, behind the guard of the tool version range.
func New() (plugin.Plugin, error) {
	return declarative.Guard(Agnix{}, "agnix", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "agnix: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
