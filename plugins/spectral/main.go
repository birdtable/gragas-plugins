// Command spectral is the Spectral plugin of plugin contract 3, written on the SDK's plugin package: spectral prints no
// effective ruleset and no list of its rules. Built for wasip1 it is plugins/spectral/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions, of @stoplight/spectral-cli. It is one minor release, 6.17: the rules
// the entries list (rules.go) are read from the ruleset package that release is locked with. A test holds it to the
// manifest's.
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
