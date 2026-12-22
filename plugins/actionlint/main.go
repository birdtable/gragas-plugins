// Command actionlint is the actionlint plugin of plugin contract 3: one entry for each kind of problem the pinned
// release reports, its config's ignore patterns as the entry's value. Built for wasip1 it is
// plugins/actionlint/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is manifest.json's tool_versions: one release, since a release can add a kind.
const toolVersions = ">=1.7.12 <1.7.13"

// New is the plugin: actionlint, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Actionlint{}, "actionlint", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "actionlint: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
