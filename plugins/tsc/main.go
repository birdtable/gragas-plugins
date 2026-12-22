// Command tsc is the TypeScript compiler plugin of plugin contract 3: tsc's adapter, a flat list of compiler options,
// served by the SDK's declarative package. Built for wasip1 it is plugins/tsc/<version>/plugin.wasm.
package main

import (
	_ "embed"
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

//go:embed adapter.yaml
var adapter []byte

// Tsc is the declarative plugin with two refusals added: a plan refuses a config that is unsafe or reaches beyond its
// one file, and a preset refuses an entry the pinned TypeScript does not know.
type Tsc struct{ *declarative.Plugin }

// Preset refuses an unknown option, then is the declarative preset.
func (t Tsc) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	if err := refuseUnknownOptions(req.Entries); err != nil {
		return wire.PresetResponse{}, err
	}
	return t.Plugin.Preset(req)
}

// Plan refuses an unsafe config path, then is the declarative plan.
func (t Tsc) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if err := refuseUnsafeConfig(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	if err := refuseReachingConfig(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	return t.Plugin.Plan(req)
}

// toolVersions is manifest.json's tool_versions: a request for a tool version outside it answers unsupported (check
// C16). A test holds it to the adapter's and the manifest's.
const toolVersions = ">=6.0.3 <7.0.0"

// New is the plugin: the adapter, read by the SDK.
func New() (plugin.Plugin, error) {
	p, err := declarative.New(adapter)
	if err != nil {
		return nil, err
	}
	return declarative.Guard(Tsc{p}, "tsc", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "tsc: the embedded adapter is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
