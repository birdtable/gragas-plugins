// Command biome is the Biome plugin of plugin contract 3: one entry for each rule Biome has on or the config switches
// off. Built for wasip1 it is plugins/biome/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is manifest.json's tool_versions.
const toolVersions = ">=2.6.11 <2.7.0"

// New is the plugin: Biome, behind the guard of the tool version range.
func New() (plugin.Plugin, error) {
	return declarative.Guard(Biome{}, "biome", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "biome: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
