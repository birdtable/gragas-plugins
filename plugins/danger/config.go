package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"path"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const (
	configName = "rules.json"
	shownName  = "shown.json"
)

// ruleSetting is what the built file says of one rule that is on.
type ruleSetting struct {
	Level wire.Severity `json:"level"`
}

// built is the form of the built file.
type built struct {
	Rules map[string]ruleSetting `json:"rules"`
}

// settings are the rules the built file has on, by their level, from the config and from what a read of it answered.
func settings(config []wire.Config, have []wire.Result) (map[string]wire.Severity, error) {
	out := map[string]wire.Severity{}
	add := func(at, name string, data []byte) error {
		var file built
		switch path.Base(name) {
		case rulesName: // the rule file says no setting
			return nil
		case scriptName:
			rules, err := scriptRules(at, name, string(data))
			if err != nil {
				return err
			}
			file.Rules = rules
		default:
			if err := json.Unmarshal(data, &file, json.RejectUnknownMembers(true)); err != nil || len(file.Rules) == 0 {
				return plugin.Unreadablef(at, "%s is not a built file of rules: it holds a rules mapping with a rule in it", name)
			}
		}
		for _, id := range slices.Sorted(maps.Keys(file.Rules)) {
			level := file.Rules[id].Level
			if !slices.Contains(ruleIDs, id) || (level != wire.SeverityError && level != wire.SeverityWarning) {
				return plugin.Unreadablef(at, "%s: %q is no rule of this plugin at error or warning", name, id)
			}
			out[id] = level
		}
		return nil
	}
	for i, c := range config {
		if c.Data != nil {
			if err := add(fmt.Sprintf("/config/%d/data", i), c.Path, c.Data.Raw()); err != nil {
				return nil, err
			}
		}
	}
	for i, r := range have {
		if r.Kind != wire.KindRead {
			continue
		}
		for j, f := range r.Files {
			if err := add(fmt.Sprintf("/have/%d/files/%d", i, j), f.Path, f.Data.Raw()); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// Entries are the rules of the built file.
func (Danger) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	set, err := settings(req.Config, req.Have)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	out := wire.EntriesResponse{Entries: []wire.Entry{}}
	for _, id := range slices.Sorted(maps.Keys(set)) {
		out.Entries = append(out.Entries, wire.Entry{Key: id, On: true, Severity: set[id]})
	}
	return out, nil
}

// Build writes, at the root, the file that lists the rules that are on, and with it the rule file and the start script. The rule file judges the whole change, so what
// would narrow a rule to some folders or files is not carried out and is named: the rule checks more, never less.
func (Danger) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	if len(req.Own) > 0 {
		return wire.BuildResponse{}, plugin.Refusedf("/own/0", "the plugin takes no lines of a project's own")
	}
	missed := []wire.NotDone{}
	miss := func(rule, what, why string, folders []string) {
		missed = append(missed, wire.NotDone{Rule: rule, What: what, Why: why, Folders: append([]string{}, folders...)})
	}
	rules := map[string]ruleSetting{}
	for p, pkg := range req.Packages {
		for i, e := range pkg.Entries {
			at := fmt.Sprintf("/packages/%d/entries/%d", p, i)
			if !slices.Contains(ruleIDs, e.Key) {
				return wire.BuildResponse{}, plugin.Refusedf(at+"/key", "%q is no rule of this plugin", e.Key)
			}
			if len(e.Value) > 0 || (len(e.Options) > 0 && jsontext.Value(e.Options).Kind() != 'n' && string(e.Options) != "{}") {
				return wire.BuildResponse{}, plugin.Refusedf(at, "%q takes no value and no option", e.Key)
			}
			if e.Off {
				// A project's run judges the rule all the same. One the request lists as left out is named below.
				for _, r := range e.Rules {
					if !slices.ContainsFunc(req.LeftOut, func(l wire.RuleLeftOut) bool { return l.Rule == r }) {
						miss(r, "leave-out", "a project's run judges this rule though it is off", []string{pkg.Folder})
					}
				}
				continue
			}
			level := e.Severity
			if e.Trial {
				level = wire.SeverityWarning
			}
			if level != wire.SeverityError && level != wire.SeverityWarning {
				return wire.BuildResponse{}, plugin.Refusedf(at+"/severity", "%q has the severity %q", e.Key, e.Severity)
			}
			if pkg.Folder != "" || len(e.Exempt) > 0 || slices.ContainsFunc(e.Files, func(f string) bool { return f != "repository" }) {
				for _, r := range e.Rules {
					miss(r, "files", "the rule judges the whole change, so every folder and file is checked", []string{pkg.Folder})
				}
			}
			// The rule file does not read the built file, so in a project's run a warning fails as an error does. A rule
			// the request lists as lowered is named below.
			if level == wire.SeverityWarning && !slices.ContainsFunc(req.Level, func(l wire.RuleLevel) bool { return slices.Contains(e.Rules, l.Rule) }) {
				for _, r := range e.Rules {
					miss(r, "level", "a project's run fails on this rule as on an error", []string{pkg.Folder})
				}
			}
			if was, ok := rules[e.Key]; !ok || was.Level == wire.SeverityWarning {
				rules[e.Key] = ruleSetting{Level: level}
			}
		}
	}
	for _, l := range req.LeftOut {
		miss(l.Rule, "leave-out", "the rule is not taken out of the built file", l.Folders)
	}
	for _, l := range req.Level {
		miss(l.Rule, "level", "the rule is not lowered in the built file", l.Folders)
	}
	for _, c := range req.Changed {
		miss(c.Rule, "change", "the rule has no setting a project's value can change", c.Folders)
	}
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: missed}
	add := func(name string, role wire.Role, v any) error {
		text, err := json.Marshal(v, json.Deterministic(true), jsontext.WithIndent("  "))
		if err != nil {
			return err
		}
		out.Files = append(out.Files, wire.BuiltFile{Path: name, Text: string(text) + "\n", Role: role})
		return nil
	}
	if len(rules) > 0 {
		if err := add(configName, wire.RoleBuilt, built{Rules: rules}); err != nil {
			return wire.BuildResponse{}, err
		}
		// The rule file is the bytes a proof runs.
		out.Files = append(out.Files,
			wire.BuiltFile{Path: rulesName, Text: string(ruleFile), Role: wire.RoleBuilt},
			wire.BuiltFile{Path: scriptName, Text: script(rules), Role: wire.RoleBuilt})
	}
	// A build answers a file at least: with no rule on, the shown one says so.
	if len(req.Shown) > 0 || len(rules) == 0 {
		shown := struct {
			Shown []wire.RuleChange `json:"shown"`
		}{append([]wire.RuleChange{}, req.Shown...)}
		if err := add(shownName, wire.RoleShown, shown); err != nil {
			return wire.BuildResponse{}, err
		}
	}
	return out, nil
}
