// Command golangci-lint is the plugin for golangci-lint v2, built for wasip1 as plugin.wasm: one request on stdin,
// one answer on stdout, of plugin contract 4.
package main

import (
	_ "embed"
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

//go:embed adapter.yaml
var adapter []byte

// toolVersions is plugin.json's tool_versions: a request for a tool version outside it answers unsupported (check
// C16). A test holds it to the adapter's and the manifest's.
const toolVersions = ">=2.15.0 <3.0.0"

func main() {
	p, err := newPlugin(adapter)
	if err != nil {
		fmt.Fprintln(os.Stderr, "golangci-lint plugin: the adapter is refused:", err)
		os.Exit(2)
	}
	g, err := declarative.Guard(p, "golangci-lint", toolVersions)
	if err != nil {
		fmt.Fprintln(os.Stderr, "golangci-lint plugin: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(g)
}
