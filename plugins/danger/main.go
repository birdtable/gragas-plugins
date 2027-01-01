// Command danger is the Danger plugin of plugin contract 4, written on the SDK's plugin package: one example file
// holds a manifest before and after a change, and the plugin writes the two commits Danger judges. Built for wasip1
// it is plugins/danger/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions: 14.2.2, the one release whose reading of git and of files was read.
const toolVersions = ">=14.2.2 <14.2.3"

// New is the plugin: Danger, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Danger{}, "danger", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "danger: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
