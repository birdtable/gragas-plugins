// Command goreleaser is the goreleaser plugin of plugin contract 4. GoReleaser can include no other file, so the
// plugin builds a reference file GoReleaser does not read, and compares the project's own config with the entries.
// Built for wasip1 it is plugins/goreleaser/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is plugin.json's tool_versions: the releases that read the config's version 2.
const toolVersions = ">=2.0.0 <3.0.0"

// New is the plugin: goreleaser, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Goreleaser{}, "goreleaser", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "goreleaser: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
