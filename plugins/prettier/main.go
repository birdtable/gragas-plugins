// Command prettier is the Prettier plugin of plugin contract 3, written on the SDK's plugin package: the plugin reads
// the config itself, so no config is run, and Prettier only checks. Built for wasip1 it is
// plugins/prettier/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions: the output the findings are read from is 3.9's. A test holds it to the
// manifest's.
const toolVersions = ">=3.9.10 <3.10.0"

// New is the plugin: Prettier, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Prettier{}, "prettier", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "prettier: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
