package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// ruleOf is knip's word for a severity of the rulebook.
var ruleOf = map[wire.Severity]string{wire.SeverityError: "error", wire.SeverityWarning: "warn"}

// presetFile is the preset's config: a rule for each entry, and an include list where one of the types knip leaves out
// by default is on, which knip reads as the whole set unless it holds the two namespace types alone.
type presetFile struct {
	Include []string          `json:"include,omitempty"`
	Rules   map[string]string `json:"rules,omitempty"`
}

// Preset writes knip.json from the entries. It holds no comment and no mark: gragas merges the project's own file into
// it, and the merge reads JSON only.
func (Knip) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	hasSubpaths, err := since(req.ToolVersion, subpathsSince)
	if err != nil {
		return wire.PresetResponse{}, err
	}
	rules := map[string]string{}
	at := map[string]string{}
	var added []string
	for i, e := range req.Entries {
		at[e.Key] = fmt.Sprintf("/entries/%d", i)
		switch {
		case !slices.Contains(issueTypes, e.Key):
			return wire.PresetResponse{}, plugin.Refusedf(at[e.Key]+"/key", "%q is no issue type of knip", e.Key)
		case given(e.Options):
			return wire.PresetResponse{}, plugin.Refusedf(at[e.Key]+"/options", "knip has no options for an issue type, and the plugin writes none of %s", e.Key)
		case given(e.Value):
			return wire.PresetResponse{}, plugin.Refusedf(at[e.Key]+"/value", "knip has no value for an issue type, and the plugin writes none of %s", e.Key)
		}
		if !e.Off && e.Key == "subpaths" && !hasSubpaths {
			return wire.PresetResponse{}, plugin.Refusedf(at[e.Key]+"/key", "knip %s has no subpaths issue type: it is in 6.45.0 and later", req.ToolVersion)
		}
		rule := "off"
		if !e.Off {
			var ok bool
			if rule, ok = ruleOf[e.Severity]; !ok {
				return wire.PresetResponse{}, plugin.Refusedf(at[e.Key]+"/severity", "knip ranks an issue type error or warn, not %q", e.Severity)
			}
			if slices.Contains(offByDefault, e.Key) {
				added = append(added, e.Key)
			}
		}
		rules[e.Key] = rule
	}
	// knip turns the two kinds of dependencies off with it, whatever their own rules and the include list say.
	for _, kind := range []string{"devDependencies", "optionalPeerDependencies"} {
		if rule, said := rules[kind]; said && rule != "off" && rules["dependencies"] == "off" {
			return wire.PresetResponse{}, plugin.Refusedf(at[kind]+"/key", "knip turns %s off with dependencies, so it cannot report %s while dependencies is off", kind, kind)
		}
	}
	// cycles in an include list replaces the default set, so the list then names the whole of it.
	if slices.Contains(added, "cycles") {
		for _, t := range issueTypes {
			if !slices.Contains(offByDefault, t) && (t != "subpaths" || hasSubpaths) {
				added = append(added, t)
			}
		}
	}
	slices.Sort(added)
	text, err := json.MarshalIndent(presetFile{Include: slices.Compact(added), Rules: rules}, "", "  ")
	if err != nil {
		return wire.PresetResponse{}, plugin.Bugf("the preset could not be written: %v", err)
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: presetName, Text: string(text) + "\n"}}}, nil
}

// Merge merges the project's own file into the preset (the SDK's merge: objects member by member, the project winning,
// a list the project writes its own whole). A rule of the preset the project's file weakens is named in a note.
func (Knip) Merge(req wire.MergeRequest) (wire.MergeResponse, error) {
	resp, err := new(declarative.Plugin).Merge(req)
	if err != nil || len(req.Preset) == 0 || len(req.Project) == 0 {
		return resp, err
	}
	var preset, project settings
	if json.Unmarshal(req.Preset[0].Data.Data, &preset) != nil || json.Unmarshal(req.Project[0].Data.Data, &project) != nil {
		return resp, nil
	}
	rank := map[string]int{"off": 0, "warn": 1, "error": 2}
	for _, name := range sortedKeys(preset.Rules) {
		was := preset.Rules[name]
		if now, said := project.Rules[name]; said && rank[now] < rank[was] {
			resp.Notes = append(resp.Notes, fmt.Sprintf("the project's file sets the rule %s to %s, weaker than the preset's %s", name, now, was))
		}
		if rank[was] > 0 && slices.Contains(project.Exclude, name) {
			resp.Notes = append(resp.Notes, fmt.Sprintf("the project's file excludes %s, which the preset reports", name))
		}
	}
	// An include list of the project's own replaces the preset's, or the default set.
	if len(project.Include) > 0 {
		before, after := preset.reported(), settings{Rules: preset.Rules, Include: project.Include}.reported()
		for _, t := range issueTypes {
			_, ruled := preset.Rules[t]
			if ruled && before[t] && !after[t] {
				resp.Notes = append(resp.Notes, fmt.Sprintf("the project's include list leaves out %s, which the preset reports", t))
			}
		}
	}
	return resp, nil
}

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}
