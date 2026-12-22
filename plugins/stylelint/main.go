// Command stylelint is the Stylelint plugin of plugin contract 3: one entry for each rule of the printed config.
// Built for wasip1 it is plugins/stylelint/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is manifest.json's tool_versions.
const toolVersions = ">=18.2.0 <19.0.0"

// New is the plugin: Stylelint, behind the guard of the tool version range.
func New() (plugin.Plugin, error) {
	return declarative.Guard(Stylelint{}, "stylelint", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "stylelint: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
