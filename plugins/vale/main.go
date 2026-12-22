// Command vale is the Vale plugin of plugin contract 3, written on the SDK's plugin package: Vale prints no list of
// the rules a config runs, so the plugin reads the config and the rule files of its styles itself. Built for wasip1
// it is plugins/vale/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions: one minor release, whose built-in rules and config keys config.go
// lists. A test holds it to the manifest's.
const toolVersions = ">=3.31.0 <3.32.0"

// New is the plugin: Vale, behind the guard of the tool version range.
func New() (plugin.Plugin, error) {
	return declarative.Guard(Vale{}, "vale", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "vale: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
