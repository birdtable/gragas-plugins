// Command jscpd is the jscpd plugin of plugin contract 3, written on the SDK's plugin package. jscpd looks for
// copied blocks across the files it is handed, so it gives findings; it has no rules of its own to list. Built for
// wasip1 it is plugins/jscpd/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions: the minor release whose flags and report this is read from. A test
// holds it to the manifest's.
const toolVersions = ">=5.4.4 <5.5.0"

// New is the plugin: jscpd, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Jscpd{}, "jscpd", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "jscpd: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
