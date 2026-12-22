// Command shellcheck is the ShellCheck plugin of plugin contract 3, written on the SDK's plugin package: ShellCheck
// prints no effective config and no list of its codes. Built for wasip1 it is plugins/shellcheck/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions. It is one release, 0.12.0: the codes the entries list (codes.go) are
// read from that release's source, and a later one may add a code. A test holds it to the manifest's.
const toolVersions = ">=0.12.0 <0.12.1"

// New is the plugin: ShellCheck, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(ShellCheck{}, "shellcheck", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "shellcheck: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
