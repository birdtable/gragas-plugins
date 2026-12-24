// Command commitlint is the commitlint plugin of plugin contract 3, written on the SDK's plugin package. The
// config may be code and may extend another, so the entries are read from what commitlint itself resolves. Built
// for wasip1 it is plugins/commitlint/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions: the minor release whose --print-config this is read from. A test
// holds it to the manifest's.
const toolVersions = ">=21.3.0 <21.4.0"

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
