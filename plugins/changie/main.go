// Command changie is the changie plugin of plugin contract 4. A changie config can include no other file, so the
// plugin builds a reference file changie does not read, and compares the project's own config with the entry. Built
// for wasip1 it is plugins/changie/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is plugin.json's tool_versions.
const toolVersions = ">=1.0.0 <2.0.0"

// New is the plugin: changie, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Changie{}, "changie", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "changie: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
