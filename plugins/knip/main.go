// Command knip is the knip plugin of plugin contract 4: it builds knip's config, holds a project's own to it, and reads knip's JSON report.
// Built for wasip1 it is plugins/knip/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is plugin.json's tool_versions: a request for a tool version outside it answers unsupported (check
// C16). A test holds it to the manifest's.
const toolVersions = ">=6.44.1 <7.0.0"

// New is the plugin, behind the tool version guard.
func New() (plugin.Plugin, error) {
	return declarative.Guard(Knip{}, "knip", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "knip: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
