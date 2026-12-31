// Command go-vet is the go vet plugin of plugin contract 4, written on the SDK's plugin package: the Go analyzers run
// as their own tool under `go vet -vettool=<the installed build>`, and the plugin owns the file that says which of them
// run, the install line and the run. Built for wasip1 it is plugins/go/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is plugin.json's tool_versions: the go that runs the analyzers. `go get -tool` and `go tool -n` come with
// go 1.24, so no earlier go is served. A test holds it to the manifest's.
const toolVersions = ">=1.24.0 <2.0.0"

// New is the plugin: go vet, behind the guard of the tool version range.
func New() (plugin.Plugin, error) { return declarative.Guard(GoVet{}, "go", toolVersions) }

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "go-vet: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
