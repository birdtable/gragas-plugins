// Command spectral is the Spectral plugin of plugin contract 3, written on the SDK's plugin package: spectral prints no
// effective ruleset and no list of its rules. Built for wasip1 it is plugins/spectral/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions, of @stoplight/spectral-cli. It is one minor release, 6.17, and a test
// holds it to the manifest's. The rules listed are not tied to it: guard.go asks the program that runs for them.
const toolVersions = ">=6.17.1 <6.18.0"

// New is the plugin: spectral, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Spectral{}, "spectral", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "spectral: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
