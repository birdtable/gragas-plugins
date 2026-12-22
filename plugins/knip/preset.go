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

// Preset writes knip.json from the entries, with every type knip reports by default and no entry names set to off, so
// only a bound type is reported. It holds no comment and no mark: gragas merges the project's own file into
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
	for _, t := range issueTypes {
		if _, named := rules[t]; !named && !slices.Contains(offByDefault, t) && (t != "subpaths" || hasSubpaths) {
			rules[t] = "off"
		}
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
// a list the project writes its own whole). The project's file is held to the same allowlist as a config. What the
// merged file reports is compared with what the preset reports, and each type it drops or ranks lower is named.
func (Knip) Merge(req wire.MergeRequest) (wire.MergeResponse, error) {
	// The engine sends the project's file at the path of merge.file; one at another path was never the project's.
	for i, f := range req.Project {
		if f.Path != presetName {
			return wire.MergeResponse{}, plugin.Refusedf(fmt.Sprintf("/project/%d", i), "the project's file is sent at %s, the path of the merge's file, not at %s", presetName, f.Path)
		}
	}
	resp, err := new(declarative.Plugin).Merge(req)
	if err != nil {
		return resp, err
	}
	for i, f := range req.Project {
		if _, err := read(fmt.Sprintf("/project/%d/data/text", i), f.Path, f.Data.Data); err != nil {
			return wire.MergeResponse{}, err
		}
	}
	if len(req.Preset) == 0 || len(req.Project) == 0 || len(resp.Files) == 0 {
		return resp, nil
	}
	var preset, merged settings
	if err := json.Unmarshal(req.Preset[0].Data.Data, &preset); err != nil {
		return wire.MergeResponse{}, plugin.Refusedf("/preset/0/data/text", "the preset's file is not read: %v", err)
	}
	if err := json.Unmarshal([]byte(resp.Files[0].Text), &merged); err != nil {
		return wire.MergeResponse{}, plugin.Bugf("the merged file is not read: %v", err)
	}
	hasSubpaths, err := since(req.ToolVersion, subpathsSince)
	if err != nil {
		return wire.MergeResponse{}, err
	}
	before, after := preset.reported(), merged.reported()
	for _, t := range issueTypes {
		switch {
		case !before[t] || (t == "subpaths" && !hasSubpaths):
		case !after[t]:
			resp.Notes = append(resp.Notes, fmt.Sprintf("the project's file turns off %s, which the preset reports", t))
		case preset.severity(t) == wire.SeverityError && merged.severity(t) == wire.SeverityWarning:
			resp.Notes = append(resp.Notes, fmt.Sprintf("the project's file lowers %s from error to warn", t))
		}
	}
	return resp, nil
}

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}
