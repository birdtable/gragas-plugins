// Command dependency-cruiser is the dependency-cruiser plugin of plugin contract 2: the adapter of its forbidden rules,
// served by the SDK's declarative package. Built for wasip1 it is plugins/dependency-cruiser/<version>/plugin.wasm.
package main

import (
	_ "embed"
	"fmt"
	"os"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

//go:embed adapter.yaml
var adapter []byte

// probe is the one file a config read cruises: an empty module the plan places in the scratch folder. The report of a
// cruise over it carries the rule set the config resolves to, and it imports nothing, so it breaks no rule but one on
// orphans, whose violation the config read does not read.
const probe = "probe.js"

// Cruiser is the declarative plugin with what dependency-cruiser adds: the refusals of a config the plan cannot place
// whole, the probe a config read cruises, the isolated level on every run, and the refusal of a preset rule with no from.
type Cruiser struct{ *declarative.Plugin }

// Plan refuses a config it cannot place whole, then is the declarative plan, with the probe placed for a config read and
// the isolated level on every run.
func (c Cruiser) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if err := refuseUnsafeConfig(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	if err := refuseReachingConfig(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	if err := refuseUnsupportedOption(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	if req.For == wire.ForConfig {
		req.Fixtures = []string{probe}
	}
	resp, err := c.Plugin.Plan(req)
	if err != nil {
		return resp, err
	}
	for _, s := range resp.Steps {
		if s.Run == nil {
			continue
		}
		// A .dependency-cruiser.js config is a module the tool loads, so every run is at the isolated level, as the
		// ESLint plugin's are; the sandbox of this build reaches isolated only.
		s.Run.Level = wire.LevelIsolated
		if req.For == wire.ForConfig {
			s.Run.Place = []wire.File{{Path: probe, Data: wire.Bytes{Data: []byte{}}}}
		}
	}
	if req.For == wire.ForRun {
		resp.Steps = withInfo(resp.Steps)
	}
	return resp, nil
}

// withInfo puts a run of --info before the first run, for the extensions the tool can read there: the cruise stays
// the last run, which the declarative read takes.
func withInfo(steps []wire.Step) []wire.Step {
	for i, s := range steps {
		if s.Run == nil {
			continue
		}
		info := *s.Run
		info.Argv = []string{"--info"}
		return slices.Insert(steps, i, wire.Step{Run: &info})
	}
	return steps
}

// Preset refuses a binding with no options, then is the declarative preset, with each rule written whole in place of
// its bare name (writeRules).
func (c Cruiser) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	if err := refuseRuleWithNoFrom(req.Entries); err != nil {
		return wire.PresetResponse{}, err
	}
	resp, err := c.Plugin.Preset(req)
	if err != nil {
		return resp, err
	}
	if err := refuseDropped(resp); err != nil {
		return wire.PresetResponse{}, err
	}
	for i, f := range resp.Files {
		text, err := writeRules(f.Text, req.Entries)
		if err != nil {
			return wire.PresetResponse{}, err
		}
		resp.Files[i].Text = text
	}
	return resp, nil
}

// toolVersions is plugin.yaml's tool_versions: a request for a tool version outside it answers unsupported (check
// C16). A test holds it to the adapter's and the manifest's.
const toolVersions = ">=18.7.2 <19.0.0"

// New reads the adapter embedded here.
func New() (plugin.Plugin, error) {
	p, err := declarative.New(adapter)
	if err != nil {
		return nil, err
	}
	g, err := declarative.Guard(Cruiser{p}, "dependency-cruiser", toolVersions)
	if err != nil {
		return nil, err
	}
	return ranksNothing{g}, nil
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "dependency-cruiser: the embedded adapter is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
