package main

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const shownName = "shown.json"

// Build writes, at the root, the script that finds and lints every shell file of the repository. The run judges them
// all, so what would narrow a rule to some folders or files is not carried out and is named: the rule checks more,
// never less.
func (Shellcheck) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	if len(req.Own) > 0 {
		return wire.BuildResponse{}, plugin.Refusedf("/own/0", "the plugin takes no lines of a project's own")
	}
	missed := []wire.NotDone{}
	miss := func(rule, what, why string, folders []string) {
		missed = append(missed, wire.NotDone{Rule: rule, What: what, Why: why, Folders: append([]string{}, folders...)})
	}
	set := rules{}
	for p, pkg := range req.Packages {
		for i, e := range pkg.Entries {
			at := fmt.Sprintf("/packages/%d/entries/%d", p, i)
			from, err := asked(e.PresetEntry, at)
			if err != nil {
				return wire.BuildResponse{}, err
			}
			if e.Off {
				// One the request lists as left out is named below.
				for _, r := range e.Rules {
					if !slices.ContainsFunc(req.LeftOut, func(l wire.RuleLeftOut) bool { return l.Rule == r }) {
						miss(r, "leave-out", "a project's run lints every shell file of the repository", []string{pkg.Folder})
					}
				}
				if _, ok := set[e.Key]; !ok && e.Key != severityKey {
					set[e.Key] = setting{}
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
					miss(r, "files", "every shell file of the repository is linted alike", []string{pkg.Folder})
				}
			}
			// shellcheck's exit does not tell a warning from an error. A rule the request lists as lowered is named below.
			if level == wire.SeverityWarning && !slices.ContainsFunc(req.Level, func(l wire.RuleLevel) bool { return slices.Contains(e.Rules, l.Rule) }) {
				for _, r := range e.Rules {
					miss(r, "level", "a project's run fails on this rule as on an error", []string{pkg.Folder})
				}
			}
			was := set[e.Key]
			if was.level != wire.SeverityError {
				was.level = level
			}
			// The level that reports most holds.
			if slices.Index(levels, from) > slices.Index(levels, was.from) || was.from == "" {
				was.from = from
			}
			set[e.Key] = was
		}
	}
	for _, l := range req.LeftOut {
		miss(l.Rule, "leave-out", "the rule is not taken out of the built file", l.Folders)
	}
	for _, l := range req.Level {
		miss(l.Rule, "level", "the rule is not lowered in the built file", l.Folders)
	}
	for _, c := range req.Changed {
		miss(c.Rule, "change", "a project's value changes no rule of this plugin", c.Folders)
	}
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: missed}
	calls := flags(set)
	runs := len(calls[0])+len(calls[1]) > 0
	if runs {
		out.Files = append(out.Files, wire.BuiltFile{Path: scriptName, Text: script(set), Role: wire.RoleBuilt})
	}
	// A build answers a file at least: with no rule on, the shown one says so.
	if len(req.Shown) > 0 || !runs {
		text, err := json.Marshal(struct {
			Shown []wire.RuleChange `json:"shown"`
		}{append([]wire.RuleChange{}, req.Shown...)})
		if err != nil {
			return wire.BuildResponse{}, plugin.Bugf("the shown rules did not encode: %v", err)
		}
		out.Files = append(out.Files, wire.BuiltFile{Path: shownName, Text: string(text) + "\n", Role: wire.RoleShown})
	}
	return out, nil
}

// asked checks one entry, and is the level the severity entry asks findings from, "" for a code.
func asked(e wire.PresetEntry, at string) (string, error) {
	if plugin.Given(e.Options) && string(e.Options) != "{}" {
		return "", plugin.Refusedf(at+"/options", "%q takes no option", e.Key)
	}
	if e.Key != severityKey {
		switch {
		case !codeForm.MatchString(e.Key):
			return "", plugin.Refusedf(at+"/key", "%q is neither %q nor a code as SC2086", e.Key, severityKey)
		case plugin.Given(e.Value):
			return "", plugin.Refusedf(at+"/value", "a code takes no value, and %s has one", e.Key)
		case e.Off && slices.Contains(unread, e.Key):
			return "", plugin.Refusedf(at+"/key", "%s cannot be off: it says a script was not read, and the run would pass it", e.Key)
		}
		return "", nil
	}
	if e.Off && !plugin.Given(e.Value) {
		return "", nil
	}
	var from string
	if err := json.Unmarshal([]byte(e.Value), &from); err != nil || !slices.Contains(levels, from) {
		return "", plugin.Refusedf(at+"/value", "%s takes one of error, warning, info and style", severityKey)
	}
	return from, nil
}
