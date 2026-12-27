// Command ast-grep is the plugin for ast-grep, built for wasip1 as plugin.wasm: one request on stdin, one answer on
// stdout. It is the declarative plugin of adapter.yaml: the config read is one file of YAML documents, rules.yml, a rule
// to a document, and the run is `ast-grep scan --rule rules.yml`, with a project config of its own (merge.go). Its build
// and compare are its own (build.go, compare.go).
package main

import (
	_ "embed"
	"fmt"
	"os"
	"runtime/debug"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

//go:embed adapter.yaml
var adapter []byte

// toolVersions is plugin.json's tool_versions: a request for a tool version outside it answers unsupported (check
// C16). A test holds it to the adapter's and the manifest's.
const toolVersions = ">=0.51.0 <0.52.0"

// ranksNothing answers rank before the version guard does: a rule file's value is a rule, a mapping no order ranks, and
// the adapter holds no scale, so the only answers would be same and unknown. An operation the manifest does not provide
// answers unsupported, whatever tool version the request names.
type ranksNothing struct{ plugin.Plugin }

func (ranksNothing) Rank(wire.RankRequest) (wire.RankResponse, error) {
	return wire.RankResponse{}, plugin.Unsupportedf("this plugin ranks no values: a rule file's value is a rule, which no order ranks")
}

// New is the plugin: the adapter read by the SDK, the version guard, and the merge by id.
func New() (plugin.Plugin, error) {
	p, err := declarative.New(adapter)
	if err != nil {
		return nil, fmt.Errorf("the adapter is refused: %w", err)
	}
	g, err := declarative.Guard(merger{ranksNothing{p}}, "ast-grep", toolVersions)
	if err != nil {
		return nil, fmt.Errorf("the tool version range is refused: %w", err)
	}
	return g, nil
}

// memoryLimit is the heap at which the collector runs, half of the 256 MiB a call may hold.
const memoryLimit = 128 << 20

func main() {
	// A module is one call and then gone, and gragas interprets it, so what the collector does is time taken from the
	// call. It stays off until the memory held comes near the limit.
	debug.SetGCPercent(-1)
	debug.SetMemoryLimit(memoryLimit)
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "ast-grep plugin:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
