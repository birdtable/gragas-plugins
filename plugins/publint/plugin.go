package main

import (
	"fmt"
	"maps"
	"path"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Publint provides plan, entries and build.
type Publint struct{ plugin.Unsupported }

const target = "config"

// Plan reads a built file that came without its bytes, and refuses one given that build does not write. There is no run on an example: the script judges a project's
// packs, and gragas starts only the program a manifest names.
func (Publint) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.For != wire.ForConfig {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin lints no example: its run judges a project's packs")
	}
	if err := plugin.RefuseUnsafePaths(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	out := wire.PlanResponse{Steps: []wire.Step{}, Final: true}
	for i, c := range req.Config {
		if c.Data == nil {
			out.Steps = append(out.Steps, wire.Step{Read: &wire.Read{Glob: c.Path}})
			continue
		}
		if path.Base(c.Path) != scriptName {
			continue
		}
		at := fmt.Sprintf("/config/%d/data", i)
		if _, err := scriptBuilt(at, c.Path, string(c.Data.Raw())); err != nil {
			return wire.PlanResponse{}, plugin.Refusedf(at, "%s is not the script build writes", c.Path)
		}
	}
	return out, nil
}

// Entries are what the built script has set.
func (Publint) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	set := map[string]string{}
	add := func(at, name string, data []byte) error {
		if path.Base(name) != scriptName {
			return nil
		}
		b, err := scriptBuilt(at, name, string(data))
		maps.Copy(set, b.Rules)
		return err
	}
	for i, c := range req.Config {
		if c.Data != nil {
			if err := add(fmt.Sprintf("/config/%d/data", i), c.Path, c.Data.Raw()); err != nil {
				return wire.EntriesResponse{}, err
			}
		}
	}
	for i, r := range req.Have {
		if r.Kind != wire.KindRead {
			continue
		}
		for j, f := range r.Files {
			if err := add(fmt.Sprintf("/have/%d/files/%d", i, j), f.Path, f.Data.Raw()); err != nil {
				return wire.EntriesResponse{}, err
			}
		}
	}
	out := wire.EntriesResponse{Entries: []wire.Entry{}}
	for _, key := range slices.Sorted(maps.Keys(set)) {
		e := wire.Entry{Key: key, On: set[key] != "off"}
		if e.On {
			e.Severity = wire.Severity(set[key])
		}
		out.Entries = append(out.Entries, e)
	}
	return out, nil
}
