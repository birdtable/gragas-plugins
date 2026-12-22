// Command cspell is the cspell plugin of plugin contract 3, written on the SDK's plugin package: cspell prints no
// effective config, so the plugin reads its data configs itself. Built for wasip1 it is
// plugins/cspell/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions. A test holds it to the manifest's.
const toolVersions = ">=10.4.0 <11.0.0"

// New is the plugin: cspell, behind the guard of the tool version range.
func New() (plugin.Plugin, error) {
	return declarative.Guard(Cspell{}, "cspell", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "cspell: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
