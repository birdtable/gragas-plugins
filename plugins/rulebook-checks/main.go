// Command rulebook-checks is the plugin for the checkers of the rulebook-checks package, built for wasip1 as
// plugin.wasm: one request on stdin, one answer on stdout.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is plugin.json's tool_versions: a request for a tool version outside it answers unsupported (check
// C16). A test holds it to the manifest's.
const toolVersions = ">=7.0.0 <9.0.0"

// New is the plugin, refusing a tool version outside toolVersions.
func New() (plugin.Plugin, error) {
	return declarative.Guard(Checks{}, "rulebook-checks", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "rulebook-checks plugin: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
