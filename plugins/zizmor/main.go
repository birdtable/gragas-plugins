// Command zizmor is the zizmor plugin of plugin contract 3, written on the SDK's plugin package: one entry for each
// audit of the pinned release, its config's ignores as the entry's value. Built for wasip1 it is
// plugins/zizmor/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is manifest.json's tool_versions: one release, since a patch can add an audit.
const toolVersions = ">=1.32.0 <1.33.0"

// New is the plugin: zizmor, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Zizmor{}, "zizmor", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "zizmor: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
