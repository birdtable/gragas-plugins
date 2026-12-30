package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const (
	configName = "checks.json"
	shownName  = "shown.json"
)

// key is an entry's name: the check and its part.
var key = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[a-z0-9][a-z0-9-]*$`)

// own are the members of an entry that are not one of its options.
var own = []string{"rules", "level", "files", "exempt"}

// Checks is the plugin. It runs nothing: the checkers are started by CI, so it only reads and builds their config.
type Checks struct{ plugin.Unsupported }

// Plan asks for the bytes of a config that came without them. A config that came with bytes the runner's form does
// not hold is refused here, before any step.
func (Checks) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if err := plugin.RefuseUnsafePaths(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	out := wire.PlanResponse{Steps: []wire.Step{}, Final: true}
	found := map[string]wire.Entry{}
	for i, c := range req.Config {
		if c.Data == nil {
			out.Steps = append(out.Steps, wire.Step{Read: &wire.Read{Glob: c.Path}})
			continue
		}
		at := fmt.Sprintf("/config/%d/data", i)
		if err := read(found, at, c.Path, c.Data.Raw()); err != nil {
			// A plan refuses: unreadable is no answer of this call.
			return wire.PlanResponse{}, plugin.Refusedf(at, "%v", err)
		}
	}
	return out, nil
}

// Entries reads the entries of checks.json, from the config or from what a read of it answered.
func (Checks) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	found := map[string]wire.Entry{}
	for i, c := range req.Config {
		if c.Data != nil {
			if err := read(found, fmt.Sprintf("/config/%d/data", i), c.Path, c.Data.Raw()); err != nil {
				return wire.EntriesResponse{}, err
			}
		}
	}
	for i, r := range req.Have {
		for j, f := range r.Files {
			if err := read(found, fmt.Sprintf("/have/%d/files/%d", i, j), f.Path, f.Data.Raw()); err != nil {
				return wire.EntriesResponse{}, err
			}
		}
	}
	out := wire.EntriesResponse{Entries: []wire.Entry{}}
	for _, k := range slices.Sorted(maps.Keys(found)) {
		out.Entries = append(out.Entries, found[k])
	}
	return out, nil
}

// read adds the entries of one checks.json. It holds the file to the runner's form, but for the globs.
func read(found map[string]wire.Entry, at, path string, data []byte) error {
	var file struct {
		Checks map[string]map[string]jsontext.Value `json:"checks"`
	}
	if err := json.Unmarshal(data, &file, json.RejectUnknownMembers(true)); err != nil {
		return plugin.Unreadablef(at, "%s is not a checks config: it holds a checks mapping and no other member", path)
	}
	if len(file.Checks) == 0 {
		return plugin.Unreadablef(at, "%s holds no check", path)
	}
	for _, k := range slices.Sorted(maps.Keys(file.Checks)) {
		members := file.Checks[k]
		if !key.MatchString(k) {
			return plugin.Unreadablef(at, "%s: %q is not check/part", path, k)
		}
		if _, ok := found[k]; ok {
			return plugin.Unreadablef(at, "%s: %q is set twice", path, k)
		}
		var rules, files, exempt []string
		var level wire.Severity
		for name, to := range map[string]any{"rules": &rules, "level": &level, "files": &files, "exempt": &exempt} {
			v, ok := members[name]
			if !ok || v.Kind() == 'n' || json.Unmarshal(v, to) != nil {
				return plugin.Unreadablef(at, "%s: %q has no %s, or one of another type", path, k, name)
			}
		}
		if len(rules) == 0 {
			return plugin.Unreadablef(at, "%s: %q names no rule", path, k)
		}
		if level != wire.SeverityError && level != wire.SeverityWarning && level != wire.SeverityInfo {
			return plugin.Unreadablef(at, "%s: %q has the level %q", path, k, level)
		}
		options := maps.Clone(members)
		for _, name := range own {
			delete(options, name)
		}
		e := wire.Entry{Key: k, On: true, Severity: level}
		if len(options) > 0 {
			text, err := json.Marshal(options, json.Deterministic(true))
			if err != nil {
				return err
			}
			e.Options = wire.Value(text)
		}
		found[k] = e
	}
	return nil
}
