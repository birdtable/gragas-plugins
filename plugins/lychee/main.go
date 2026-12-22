// Command lychee is the lychee plugin of plugin contract 3, written on the SDK's plugin package: lychee prints no
// effective config, so the plugin reads its TOML config itself. Built for wasip1 it is
// plugins/lychee/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions. A test holds it to the manifest's.
const toolVersions = ">=0.24.2 <0.25.0"

// New is the plugin: lychee, behind the guard of the tool version range.
func New() (plugin.Plugin, error) {
	return declarative.Guard(Lychee{}, "lychee", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "lychee: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
