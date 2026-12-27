// Command markdownlint is the markdownlint-cli2 plugin of plugin contract 4, written on the SDK's plugin package:
// markdownlint prints no effective config, so the plugin reads its data configs itself. Built for wasip1 it is
// plugins/markdownlint-cli2/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is the manifest's tool_versions: one release, whose library's rules rules.txt lists, since a later
// one may add a rule. A test holds it to the manifest's.
const toolVersions = ">=0.24.0 <0.24.1"

// New is the plugin: markdownlint-cli2, behind the guard of the tool version range.
func New() (plugin.Plugin, error) {
	return declarative.Guard(Markdownlint{}, "markdownlint-cli2", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "markdownlint: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
