// Command conftest is the Conftest plugin of plugin contract 3, written on the SDK's plugin package: declarative reads
// JSON and YAML config and a printed config, and Conftest's config is TOML whose entries are rule names in Rego policy
// files (docs in the pull request). Built for wasip1 it is plugins/conftest/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is manifest.json's tool_versions: a request for a tool version outside it answers unsupported (check
// C16). A test holds it to the manifest's.
const toolVersions = ">=0.71.1 <0.72.0"

// New is the plugin: Conftest, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Conftest{}, "conftest", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "conftest: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
