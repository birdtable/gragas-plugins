// Command gitleaks is the gitleaks plugin of plugin contract 1, written on the SDK's plugin package: gitleaks prints
// no effective config, its config is TOML whose rules may extend the default set compiled into the tool, and a finding
// carries the text it matched, which no answer may hold. Built for wasip1 it is plugins/gitleaks/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is plugin.yaml's tool_versions: a request for a tool version outside it answers unsupported (check
// C16). It is one release, 8.30.1: the default rules the entries list (default-rules.txt) are held by digest to that
// release's config/gitleaks.toml, and a patch release may add one. A test holds it to the manifest's.
const toolVersions = ">=8.30.1 <8.30.2"

// New is the plugin: gitleaks, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(Gitleaks{}, "gitleaks", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "gitleaks: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
