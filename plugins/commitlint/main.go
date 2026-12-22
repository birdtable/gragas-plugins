// Command commitlint is the commitlint plugin of plugin contract 3: one entry for each rule, its condition and value
// as the entry's value. Built for wasip1 it is plugins/commitlint/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is manifest.json's tool_versions: the formatter reads the report form of commitlint 21.
const toolVersions = ">=21.3.0 <22.0.0"

// New is the plugin: commitlint, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Commitlint{}, "commitlint", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "commitlint: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
