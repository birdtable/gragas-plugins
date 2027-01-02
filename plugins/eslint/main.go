// Command eslint is the ESLint plugin of plugin contract 4: ESLint's adapter, a flat list of rules, served by the
// SDK's declarative package. Built for wasip1 it is plugins/eslint/<version>/plugin.wasm.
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

// Eslint is the declarative plugin with what ESLint adds: the probe files a config read asks for, and the
// isolated level, the level of the embedded adapter today.
type Eslint struct{ *declarative.Plugin }

// Plan is the declarative plan, with a print for each probe in a config read and the isolated level on every run.
func (e Eslint) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if err := refuseUnsafeConfig(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	// a config read takes in what the config imports beside it, and no other run does: see sourcesOf
	if req.For == wire.ForConfig {
		return e.printSteps(req)
	}
	if err := refuseReachingConfig(req.Config); err != nil {
		return wire.PlanResponse{}, err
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
			s.Run.Place = append(s.Run.Place, placedPackage(req.Config, req.Fixtures)...)
			if err := whereBuiltStands(s.Run, req.Config); err != nil {
				return wire.PlanResponse{}, err
			}
		}
	}
	return resp, nil
}

// toolVersions is plugin.json's tool_versions: a request for a tool version outside it answers unsupported. Check
// C16 of `gragas plugin test` holds it to the manifest's.
const toolVersions = ">=10.13.0 <11.0.0"

// New reads the adapter embedded here.
func New() (plugin.Plugin, error) {
	p, err := declarative.New(adapter)
	if err != nil {
		return nil, err
	}
	return declarative.Guard(judged{Eslint{p}}, "eslint", toolVersions)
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
		fmt.Fprintln(os.Stderr, "eslint: the embedded adapter is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
