package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const shownName = "shown.json"

// Build writes, at the root, the script that judges the pack of every package of the repository. A rule left out
// everywhere is off, and a folder whose rules a decision all leaves out is left out and said by each run. The script has
// one level for each key, so only the root package lowers one. What would narrow a rule otherwise is not carried out and
// is named: the rule checks more, never less.
func (Publint) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	if len(req.Own) > 0 {
		return wire.BuildResponse{}, plugin.Refusedf("/own/0", "the plugin takes no lines of a project's own")
	}
	missed := []wire.NotDone{}
	miss := func(rule, what, why string, folders []string) {
		missed = append(missed, wire.NotDone{Rule: rule, What: what, Why: why, Folders: append([]string{}, folders...)})
	}
	// A rule left out with no folder is left out everywhere.
	gone := map[string]bool{}
	for _, l := range req.LeftOut {
		if len(l.Folders) == 0 {
			gone[l.Rule] = true
		}
	}
	// set is what the script holds of a key. lower are the entries that ask less of it than a package below the root
	// may ask, and stops the keys every one of whose entries is left out.
	set := map[string]string{}
	stops := map[string]bool{}
	type ask struct {
		key, said, folder string
		rules             []string
	}
	var lower []ask
	all := map[string]bool{}
	bare := false
	for p, pkg := range req.Packages {
		for i, e := range pkg.Entries {
			if err := asked(e.PresetEntry, fmt.Sprintf("/packages/%d/entries/%d", p, i)); err != nil {
				return wire.BuildResponse{}, err
			}
			for _, r := range e.Rules {
				all[r] = true
			}
			said := string(e.Severity)
			switch {
			case e.Off:
				said = "off"
			case e.Trial:
				said = string(wire.SeverityWarning)
			}
			if !level(said) {
				return wire.BuildResponse{}, plugin.Refusedf(fmt.Sprintf("/packages/%d/entries/%d/severity", p, i), "%q has the severity %q", e.Key, e.Severity)
			}
			live := slices.DeleteFunc(slices.Clone(e.Rules), func(r string) bool { return gone[r] })
			if len(e.Rules) > 0 && len(live) == 0 {
				stops[e.Key] = true
				continue
			}
			bare = bare || !e.Off && len(e.Rules) == 0
			if said != "off" {
				for _, r := range e.Rules {
					if gone[r] {
						miss(r, "leave-out", e.Key+" stays on for another rule", []string{pkg.Folder})
					}
				}
				if pkg.Folder != "" || len(e.Exempt) > 0 || slices.ContainsFunc(e.Files, func(f string) bool { return f != "repository" }) {
					for _, r := range live {
						miss(r, "files", "every package of the repository is judged alike", []string{pkg.Folder})
					}
				}
			}
			switch {
			case said == string(wire.SeverityError):
				set[e.Key] = said
			case pkg.Folder != "":
				lower = append(lower, ask{e.Key, said, pkg.Folder, live})
			case set[e.Key] != string(wire.SeverityError) && (set[e.Key] != string(wire.SeverityWarning) || said != "off"):
				set[e.Key] = said
			}
		}
	}
	for key := range stops {
		if _, ok := set[key]; !ok && !slices.ContainsFunc(lower, func(a ask) bool { return a.key == key }) {
			set[key] = "off"
		}
	}
	for _, a := range lower {
		if set[a.key] == a.said {
			continue
		}
		what := "level-warn"
		if a.said == "off" {
			what = "leave-out"
		}
		for _, r := range a.rules {
			miss(r, what, "only the root package lowers a level: every package of the repository is judged alike", []string{a.folder})
		}
	}
	leftOut := []string{}
	if !bare {
		leftOut = foldersLeftOut(req.LeftOut, all, gone)
	}
	for _, l := range req.LeftOut {
		// The root is no folder the script can leave out: every package is below it.
		var kept []string
		for _, f := range l.Folders {
			if !slices.Contains(leftOut, f) {
				kept = append(kept, f)
			}
		}
		if len(kept) > 0 {
			miss(l.Rule, "leave-out", "the rule is not taken out of the built file", kept)
		}
	}
	for _, l := range req.Level {
		what := "level-warn"
		if l.Level == wire.SetReport {
			what = "level-report"
		}
		miss(l.Rule, what, "the rule is not lowered in the built file", l.Folders)
	}
	for _, c := range req.Changed {
		miss(c.Rule, "change", "a project's value changes no rule of this plugin", c.Folders)
	}
	out := wire.BuildResponse{
		Files:    []wire.BuiltFile{{Path: scriptName, Text: script(built{Rules: set, LeftOut: leftOut}), Role: wire.RoleBuilt}},
		Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: missed,
	}
	if len(req.Shown) > 0 {
		text, err := json.Marshal(struct {
			Shown []wire.RuleChange `json:"shown"`
		}{req.Shown})
		if err != nil {
			return wire.BuildResponse{}, plugin.Bugf("the shown rules did not encode: %v", err)
		}
		out.Files = append(out.Files, wire.BuiltFile{Path: shownName, Text: string(text) + "\n", Role: wire.RoleShown})
	}
	return out, nil
}

// foldersLeftOut are the folders below the root that every rule of the request is left out of, each there or gone
// everywhere.
func foldersLeftOut(said []wire.RuleLeftOut, all, gone map[string]bool) []string {
	by := map[string]map[string]bool{}
	for _, l := range said {
		for _, f := range l.Folders {
			if by[f] == nil {
				by[f] = map[string]bool{}
			}
			by[f][l.Rule] = true
		}
	}
	out := []string{}
	for _, f := range slices.Sorted(maps.Keys(by)) {
		every := f != ""
		for r := range all {
			every = every && (by[f][r] || gone[r])
		}
		if every {
			out = append(out, f)
		}
	}
	return out
}

// asked checks one entry.
func asked(e wire.PresetEntry, at string) error {
	switch {
	case !known(e.Key):
		return plugin.Refusedf(at+"/key", "%q is neither %q nor a message code of publint", e.Key, targetsKey)
	case plugin.Given(e.Value):
		return plugin.Refusedf(at+"/value", "%q takes no value", e.Key)
	case plugin.Given(e.Options) && string(e.Options) != "{}":
		return plugin.Refusedf(at+"/options", "%q takes no option", e.Key)
	}
	return nil
}
