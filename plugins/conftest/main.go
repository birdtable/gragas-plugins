// Command conftest is the Conftest plugin of plugin contract 1, written on the SDK's plugin package: declarative reads
// JSON and YAML config and a printed config, and Conftest's config is TOML whose entries are rule names in Rego policy
// files (docs in the pull request). Built for wasip1 it is plugins/conftest/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// New is the plugin: Conftest, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return newGuard(Conftest{}) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "conftest: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
