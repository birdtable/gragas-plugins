// Command shellcheck is the ShellCheck plugin of plugin contract 4, written on the SDK's plugin package: build writes
// the script that finds a project's shell files, by their ending or their first line, and lints them. Built for wasip1
// it is plugins/shellcheck/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions: one minor, since a release can add a check.
const toolVersions = ">=0.12.0 <0.13.0"

// New is the plugin: ShellCheck, behind the guard of the tool version range.
func New() (plugin.Plugin, error) {
	return declarative.Guard(Shellcheck{}, "shellcheck", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "shellcheck: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
