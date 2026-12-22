// Command osv-scanner is the osv-scanner plugin of plugin contract 3, written on the SDK's plugin package:
// osv-scanner has no rules, only advisories a package matches, so the one entry is `vulnerability`, and its config
// (osv-scanner.toml) holds exemptions the plugin lists and never lets pass without a reason. Built for wasip1 it is
// plugins/osv-scanner/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is manifest.json's tool_versions: a request for a tool version outside it answers unsupported (check
// C16). A test holds it to the manifest's.
const toolVersions = ">=2.7.1 <2.8.0"

// New is the plugin: osv-scanner, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(OSV{}, "osv-scanner", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "osv-scanner: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
