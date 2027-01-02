package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// jscpd reads one config for a run and has no warning level. So the built file is one, at the root, with the numbers
// of one entry: the root's, or the first folder's where the root has none. What another folder or the project asks
// otherwise is in not_done.

const (
	builtName = "jscpd.json"
	shownName = "shown.json"
)

const (
	oneConfig = "jscpd has one config for a whole run"
	noOff     = "the built config cannot turn the check off for part of a run"
	noWarning = "jscpd reports every clone as an error"
)

// asked is one folder's entry: its numbers, the rules that ask for it and, once chosen, the folders that ask the same.
type asked struct {
	folder  string
	held    thresholds
	rules   []string
	folders []string
}

// entries is the entry of each package that has it on, checked, in the order of the packages.
func entries(packages []wire.BuildPackage) ([]asked, error) {
	out := []asked{}
	for i, pkg := range packages {
		seen := false
		for j, e := range pkg.Entries {
			at := fmt.Sprintf("/packages/%d/entries/%d", i, j)
			switch {
			case e.Target != "source":
				return nil, plugin.Refusedf(at+"/target", "jscpd reads source alone, and %s is an entry of the %s target", e.Key, e.Target)
			case e.Key != entry:
				return nil, plugin.Refusedf(at+"/key", "%q is no entry of this plugin, which has %s alone", e.Key, entry)
			case plugin.Given(e.Value):
				return nil, plugin.Refusedf(at+"/value", "%s takes its numbers as options, not as a value", e.Key)
			case e.Off:
				continue
			case seen:
				return nil, plugin.Refusedf(at+"/key", "%s is given twice", entry)
			}
			seen = true
			t, err := entryNumbers(at, e.Options)
			if err != nil {
				return nil, err
			}
			out = append(out, asked{folder: pkg.Folder, held: t, rules: e.Rules})
		}
	}
	return out, nil
}

// entryNumbers is the two numbers an entry's options give, each needed.
func entryNumbers(at string, options wire.Value) (thresholds, error) {
	var t thresholds
	var obj map[string]json.RawMessage
	if json.Unmarshal([]byte(options), &obj) != nil {
		return t, plugin.Refusedf(at+"/options", "%s needs the options minTokens and minLines", entry)
	}
	if err := numbers(obj, []string{"minTokens", "minLines"}, &t); err != nil {
		return t, plugin.Refusedf(at+"/options", "%v", err)
	}
	if t.MinTokens == 0 || t.MinLines == 0 {
		return t, plugin.Refusedf(at+"/options", "%s needs both minTokens and minLines", entry)
	}
	return t, nil
}

// chosen is the entry the built file holds, with the rules and folders of every package that asks the same; nil where
// no package has one.
func chosen(all []asked) *asked {
	if len(all) == 0 {
		return nil
	}
	first := all[0]
	if i := slices.IndexFunc(all, func(a asked) bool { return a.folder == "" }); i >= 0 {
		first = all[i]
	}
	out := &asked{held: first.held, folders: []string{}}
	for _, a := range all {
		if a.held == out.held {
			out.rules = append(out.rules, a.rules...)
			out.folders = append(out.folders, a.folder)
		}
	}
	slices.Sort(out.rules)
	out.rules = slices.Compact(out.rules)
	// The root takes in every folder.
	if slices.Contains(out.folders, "") {
		out.folders = []string{}
	}
	return out
}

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

// notDone is what the one built file does not carry out of what each package and the project ask.
func notDone(req wire.BuildRequest, held *asked) []wire.NotDone {
	out := []wire.NotDone{}
	miss := func(rule, what, why string, folders ...string) {
		out = append(out, wire.NotDone{Rule: rule, What: what, Folders: append([]string{}, folders...), Why: why})
	}
	for _, pkg := range req.Packages {
		on := false
		for _, e := range pkg.Entries {
			if e.Off {
				continue
			}
			on = true
			// entries has checked the options.
			t, _ := entryNumbers("", e.Options)
			for _, rule := range e.Rules {
				if t != held.held {
					miss(rule, "change", oneConfig, pkg.Folder)
				}
				if e.Severity == wire.SeverityWarning || e.Trial {
					miss(rule, "level-warn", noWarning, pkg.Folder)
				}
				if len(e.Files) > 0 {
					miss(rule, "files", oneConfig, pkg.Folder)
				}
				if len(e.Exempt) > 0 {
					miss(rule, "exempt", oneConfig, pkg.Folder)
				}
				for _, d := range req.LeftOut {
					if whole, f := within(d.Folders, pkg.Folder); d.Rule == rule && len(f) > 0 {
						what := "leave-out-folder"
						if whole {
							what = "leave-out"
						}
						miss(rule, what, noOff, f...)
					}
				}
				for _, l := range req.Level {
					if _, f := within(l.Folders, pkg.Folder); l.Rule == rule && len(f) > 0 {
						what, why := "level-warn", noWarning
						if l.Level == wire.SetReport {
							what, why = "level-report", noOff
						}
						miss(rule, what, why, f...)
					}
				}
			}
		}
		// A folder with no entry is read all the same.
		if !on {
			for _, rule := range held.rules {
				miss(rule, "exempt", oneConfig+", so clones are reported in this folder too", pkg.Folder)
			}
		}
	}
	for _, c := range req.Changed {
		miss(c.Rule, "change", "jscpd's numbers come from the entry's options", c.Folders...)
	}
	return out
}

// Build writes jscpd.json with the numbers of the chosen entry, and apart from it what is at report or waits for a
// person. JSON holds no comment, so the file carries no mark.
func (Jscpd) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: []wire.NotDone{}}
	if len(req.Own) > 0 {
		return out, plugin.Refusedf("/own/0", "the built config takes no lines of the project's own: delete project.json")
	}
	all, err := entries(req.Packages)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	held := chosen(all)
	if held != nil {
		out.NotDone = notDone(req, held)
		out.Files = append(out.Files, wire.BuiltFile{Path: builtName, Text: string(held.held.text()), Role: wire.RoleBuilt})
	}

	report := []wire.RuleLevel{}
	for _, l := range req.Level {
		if l.Level == wire.SetReport {
			report = append(report, l)
		}
	}
	// A build answers at least one file, so with no entry on it is the shown one.
	if held == nil || len(report)+len(req.Shown) > 0 {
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
