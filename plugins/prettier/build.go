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

// Prettier checks a whole project in one run and has no severity, so the built file is one, at the root, and what a
// rulebook or a decision asks of one folder alone, or asks to be off or lower, is in not_done.

const shownName = "shown.json"

const (
	oneRun    = "Prettier checks the project in one run with one config"
	noWarning = "Prettier fails a run on every file it would write otherwise, and has no warning"
)

func under(folder, above string) bool {
	return above == "" || folder == above || strings.HasPrefix(folder, above+"/")
}

// within is the folders of a decision as far as they reach into folder: folder itself where one covers it whole.
func within(folders []string, folder string) (whole bool, below []string) {
	if len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return under(folder, f) }) {
		return true, []string{folder}
	}
	below = []string{}
	for _, f := range folders {
		if under(f, folder) {
			below = append(below, f)
		}
	}
	return false, below
}

// asked is whether a package asks for the format check. It refuses what no entry of this plugin holds.
func asked(packages []wire.BuildPackage) (bool, error) {
	on := false
	for i, pkg := range packages {
		for j, e := range pkg.Entries {
			at := fmt.Sprintf("/packages/%d/entries/%d", i, j)
			switch {
			case e.Key != entry:
				return false, plugin.Refusedf(at+"/key", "%q is no entry of this plugin, which has %s alone", e.Key, entry)
			case plugin.Given(e.Options):
				return false, plugin.Refusedf(at+"/options", "%s takes no options: the project's own stand in project.json", entry)
			case plugin.Given(e.Value):
				return false, plugin.Refusedf(at+"/value", "%s takes no value", entry)
			}
			on = on || !e.Off
		}
	}
	return on, nil
}

// notDone is what the one built file does not carry out of what each package and the project ask.
func notDone(req wire.BuildRequest) []wire.NotDone {
	out := []wire.NotDone{}
	miss := func(rule, what, why string, folders ...string) {
		out = append(out, wire.NotDone{Rule: rule, What: what, Folders: append([]string{}, folders...), Why: why})
	}
	var all []string
	for _, pkg := range req.Packages {
		for _, e := range pkg.Entries {
			if !e.Off {
				all = append(all, e.Rules...)
			}
		}
	}
	slices.Sort(all)
	all = slices.Compact(all)
	for _, pkg := range req.Packages {
		on := false
		for _, e := range pkg.Entries {
			if e.Off {
				continue
			}
			on = true
			for _, rule := range e.Rules {
				if e.Severity == wire.SeverityWarning || e.Trial {
					miss(rule, "level-warn", noWarning, pkg.Folder)
				}
				if len(e.Files) > 0 {
					miss(rule, "files", oneRun, pkg.Folder)
				}
				if len(e.Exempt) > 0 {
					miss(rule, "exempt", oneRun, pkg.Folder)
				}
				for _, d := range req.LeftOut {
					if whole, f := within(d.Folders, pkg.Folder); d.Rule == rule && len(f) > 0 {
						what := "leave-out-folder"
						if whole {
							what = "leave-out"
						}
						miss(rule, what, oneRun, f...)
					}
				}
				for _, l := range req.Level {
					if _, f := within(l.Folders, pkg.Folder); l.Rule == rule && len(f) > 0 {
						what, why := "level-warn", noWarning
						if l.Level == wire.SetReport {
							what, why = "level-report", oneRun
						}
						miss(rule, what, why, f...)
					}
				}
			}
		}
		// A folder that does not ask is checked all the same.
		if !on {
			for _, rule := range all {
				miss(rule, "exempt", oneRun+", so this folder is checked too", pkg.Folder)
			}
		}
	}
	for _, c := range req.Changed {
		miss(c.Rule, "change", "the format check takes no value", c.Folders...)
	}
	return out
}

// Build writes prettier.json with the project's own options in it, and apart from it what is at report or waits for a
// person. JSON holds no comment, so the file carries no mark.
func (Prettier) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: []wire.NotDone{}}
	on, err := asked(req.Packages)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	// The project's lines are judged with the check off too, so a wrong one is not found later.
	text, err := withOwn([]byte("{}\n"), req.Own)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	if on {
		out.NotDone = notDone(req)
		out.Files = append(out.Files,
			wire.BuiltFile{Path: scriptName, Text: script, Role: wire.RoleBuilt},
			wire.BuiltFile{Path: presetName, Text: string(text), Role: wire.RoleBuilt})
	}

	report := []wire.RuleLevel{}
	for _, l := range req.Level {
		if l.Level == wire.SetReport {
			report = append(report, l)
		}
	}
	// A build answers at least one file, so with the check off it is the shown one.
	if !on || len(report)+len(req.Shown) > 0 {
		s, err := json.MarshalIndent(struct {
			Report []wire.RuleLevel  `json:"report"`
			Shown  []wire.RuleChange `json:"shown"`
		}{report, append([]wire.RuleChange{}, req.Shown...)}, "", "  ")
		if err != nil {
			return wire.BuildResponse{}, err
		}
		out.Files = append(out.Files, wire.BuiltFile{Path: shownName, Text: string(s) + "\n", Role: wire.RoleShown})
	}
	return out, nil
}

// withOwn is the file with the project's own options in it, held to the keys a config may set.
func withOwn(base []byte, own []wire.File) ([]byte, error) {
	if len(own) > 1 {
		return nil, plugin.Refusedf("/own/1", "the project's own lines are one file")
	}
	if len(own) == 0 {
		return base, nil
	}
	if err := ownLines("/own/0/data/text", own[0].Path, own[0].Data.Raw()); err != nil {
		return nil, err
	}
	out, err := declarative.Merge(base, own[0].Data.Raw(), nil)
	if err != nil {
		return nil, plugin.Refusedf("/own/0", "%v", err)
	}
	return out, nil
}

// ownLines is project.json against the served keys, and against where the built file stands: Prettier reads a pattern
// with a slash from the config's own folder, which is not the project's.
func ownLines(at, name string, data []byte) error {
	var keys map[string]any
	if err := json.Unmarshal(data, &keys); err != nil || keys == nil {
		return plugin.Refusedf(at, "%s is not one JSON object", name)
	}
	if err := judge(at, name, keys); err != nil {
		return err
	}
	list, _ := keys["overrides"].([]any)
	for _, e := range list {
		m, _ := e.(map[string]any)
		for _, key := range []string{"files", "excludeFiles"} {
			for _, p := range patterns(m[key]) {
				if !strings.Contains(p, "/") {
					continue
				}
				hint := ""
				if base, ok := strings.CutPrefix(p, "**/"); ok && base != "" && !strings.Contains(base, "/") {
					hint = fmt.Sprintf(": write %q, which takes the same files", base)
				}
				return plugin.Refusedf(at, "%s: overrides %s %q holds a slash, and the built file stands in another folder than the project's%s", name, key, p, hint)
			}
		}
	}
	return nil
}

// patterns is the strings of files or excludeFiles, which is one or a list.
func patterns(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
