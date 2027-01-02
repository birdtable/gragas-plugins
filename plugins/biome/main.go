// Command biome is the Biome plugin of plugin contract 4: build writes the config of a lint run and the script that
// runs it. Built for wasip1 it is plugins/biome/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions: one release, whose report and config the script and build are written
// against.
const toolVersions = ">=2.6.12 <2.6.13"

// Biome provides build.
type Biome struct{ plugin.Unsupported }

// New is the plugin: Biome, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Biome{}, "biome", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "biome: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
