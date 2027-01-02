package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const (
	target  = "source"
	program = "biome"
)

// globMeta are the characters Biome reads in a path argument as a pattern, so a fixture holding one is refused.
const globMeta = "*?[]{}"

// Plan is one round:
//
//	config: a read of rules.json where it came without its bytes
//	run:    Biome with rules.json over the fixtures
func (Biome) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != target {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the %s target, not %s", target, req.Target)
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	if err := plugin.RefuseUnsafePaths(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	out := wire.PlanResponse{Steps: []wire.Step{}, Final: true}
	var placed []wire.File
	found := 0
	for i, c := range req.Config {
		switch {
		case c.Data == nil:
			out.Steps = append(out.Steps, wire.Step{Read: &wire.Read{Glob: c.Path}})
		case path.Base(c.Path) == scriptName && !isScript(string(c.Data.Raw())):
			return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/config/%d/data", i), "%s is not the script build writes", c.Path)
		case path.Base(c.Path) == configName:
			found++
			// A proof lays the config set down first, and a step writes over no file.
			if c.Path != configName {
				placed = append(placed, wire.File{Path: configName, Data: *c.Data})
			}
		}
	}
	if req.For == wire.ForConfig {
		return out, nil
	}
	if found != 1 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/config", "a run needs one %s", configName)
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to lint")
	}
	argv := []string{"lint", "--config-path", "{scratch}/" + configName, "--error-on-warnings", "--reporter=json"}
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		switch {
		case plugin.RefuseUnsafePath(0, f) != nil:
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		case strings.ContainsAny(f, globMeta):
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q holds one of %s, which Biome reads as a pattern", f, globMeta)
		case !slices.Contains(commented, path.Ext(f)):
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q has none of the endings the run lints", f)
		case strings.EqualFold(f, configName):
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is the config the run names", f)
		}
		argv = append(argv, "{scratch}/"+f)
	}
	out.Steps = append(out.Steps, wire.Step{Run: &wire.Run{Program: program, Level: wire.LevelIsolated, Place: placed, Argv: argv}})
	return out, nil
}

// Entries are the rules rules.json turns on or off for every file.
func (Biome) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != target {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the %s target, not %s", target, req.Target)
	}
	var files []wire.File
	for _, c := range req.Config {
		if c.Data != nil {
			files = append(files, wire.File{Path: c.Path, Data: *c.Data})
		}
	}
	for _, r := range req.Have {
		if r.Kind == wire.KindRead {
			files = append(files, r.Files...)
		}
	}
	i := slices.IndexFunc(files, func(f wire.File) bool { return path.Base(f.Path) == configName })
	if i < 0 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no %s in what was gathered", configName)
	}
	var c config
	if err := json.Unmarshal(files[i].Data.Raw(), &c); err != nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "%s is not the config build writes: %v", files[i].Path, err)
	}
	// The override of the whole project comes first and names every rule; one for files of its own adds to it.
	set := map[string]setting{}
	for _, o := range c.Overrides {
		whole := slices.Equal(o.Includes, []string{"**"})
		for group, rules := range o.Linter.Rules {
			for name, s := range rules {
				key := group + "/" + name
				if whole || set[key].Level == "" || set[key].Level == off {
					set[key] = s
				}
			}
		}
	}
	out := wire.EntriesResponse{Entries: []wire.Entry{}}
	for _, key := range slices.Sorted(maps.Keys(set)) {
		s := set[key]
		e := wire.Entry{Key: key, On: s.Level != off}
		if e.On {
			e.Severity = wire.SeverityWarning
			if s.Level == fails {
				e.Severity = wire.SeverityError
			}
			var options map[string]json.RawMessage
			if key == complexity && json.Unmarshal(s.Options, &options) == nil {
				e.Value = wire.Value(options[maxOption])
			}
		}
		out.Entries = append(out.Entries, e)
	}
	return out, nil
}
