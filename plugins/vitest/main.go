// Command vitest is the Vitest plugin of plugin contract 4. A Vitest config is a program, so the plugin builds a
// reference file Vitest does not read, and reads the project's own config as text, running nothing. Built for wasip1
// it is plugins/vitest/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is plugin.json's tool_versions.
const toolVersions = ">=3.0.0 <6.0.0"

// New is the plugin: Vitest, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Vitest{}, "vitest", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "vitest: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
