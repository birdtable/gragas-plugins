// Command eslint is the ESLint plugin of plugin contract 3: ESLint's adapter, a flat list of rules, served by the
// SDK's declarative package. Built for wasip1 it is plugins/eslint/<version>/plugin.wasm.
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

// probe is the one file a config read prints the config for: an empty file the plan places in the scratch folder. A
// config scoped to other paths prints none of those entries.
const probe = "probe.js"

// Eslint is the declarative plugin with the two things ESLint adds: the probe file a config read asks for, and the
// isolated level, the level of the embedded adapter today.
type Eslint struct{ *declarative.Plugin }

// Plan is the declarative plan, with the probe placed for a config read and the isolated level on every run.
func (e Eslint) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if err := refuseUnsafeConfig(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	if err := refuseReachingConfig(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	if req.For == wire.ForConfig {
		req.Fixtures = []string{probe}
	}
	resp, err := e.Plugin.Plan(req)
	if err != nil {
		return resp, err
	}
	for _, s := range resp.Steps {
		if s.Run == nil {
			continue
		}
		// Isolated is the level gragas runs the embedded eslint adapter at today (release-1,
		// internal/host/assets/adapters/eslint/1.1.0.yaml: config_loads_code: false). It is raised
		// once an adapter exists; the sandbox of this build reaches isolated only.
		s.Run.Level = wire.LevelIsolated
		if req.For == wire.ForRun {
			s.Run.Place = append(s.Run.Place, placedTsconfig(req.Config)...)
		}
		if req.For == wire.ForConfig {
			s.Run.Place = []wire.File{{Path: probe, Data: wire.Bytes{Data: []byte{}}}}
		}
	}
	return resp, nil
}

// Entries is the declarative read of the printed rules, with the one setting the preset writes outside them.
func (e Eslint) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	resp, err := e.Plugin.Entries(req)
	if err != nil {
		return resp, err
	}
	return withDirectives(resp, req.Have)
}

// toolVersions is manifest.json's tool_versions: a request for a tool version outside it answers unsupported (check
// C16). A test holds it to the adapter's and the manifest's.
const toolVersions = ">=10.13.0 <11.0.0"

// New reads the adapter embedded here.
func New() (plugin.Plugin, error) {
	p, err := declarative.New(adapter)
	if err != nil {
		return nil, err
	}
	return declarative.Guard(Eslint{p}, "eslint", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "eslint: the embedded adapter is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
