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

// syncpack runs once over a whole workspace and has no switch for one status code. So the built file is one, at the
// root, every code is on in it, and what would turn one off or lower it is in not_done.

const shownName = "shown.json"

// builtFile is all a rulebook can say to syncpack: that the suspect codes fail a run.
type builtFile struct {
	Strict bool `json:"strict,omitempty"`
}

func under(folder, above string) bool {
	return above == "" || folder == above || strings.HasPrefix(folder, above+"/")
}

// everywhere is whether the folders of a decision cover the whole of folder.
func everywhere(folders []string, folder string) bool {
	return len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return under(folder, f) })
}

// Build writes syncpackrc.json with the project's own file in it, and apart from it what is at report or waits for a
// person.
func (Syncpack) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: []wire.NotDone{}}
	miss := func(rule, what, why string, folders ...string) {
		out.NotDone = append(out.NotDone, wire.NotDone{Rule: rule, What: what, Folders: append([]string{}, folders...), Why: why})
	}
	const noSwitch = "syncpack has no switch for a status code"

	var file builtFile
	for i, pkg := range req.Packages {
		for j, e := range pkg.Entries {
			at := fmt.Sprintf("/packages/%d/entries/%d", i, j)
			switch {
			case !slices.Contains(codes, e.Key):
				return wire.BuildResponse{}, plugin.Refusedf(at+"/key", "%q is no status code of syncpack", e.Key)
			case given(e.Options):
				return wire.BuildResponse{}, plugin.Refusedf(at+"/options", "syncpack has no options for a status code, and the plugin writes none of %s", e.Key)
			case given(e.Value):
				return wire.BuildResponse{}, plugin.Refusedf(at+"/value", "syncpack has no value for a status code, and the plugin writes none of %s", e.Key)
			case e.Off:
				continue
			case e.Severity != wire.SeverityError && e.Severity != wire.SeverityWarning:
				return wire.BuildResponse{}, plugin.Refusedf(at+"/severity", "a status code fails a run or warns, error or warn, not %q", e.Severity)
			}
			if e.Trial {
				e.Severity = wire.SeverityWarning // a rule on trial warns
			}
			suspect := slices.Contains(suspects, e.Key)
			if suspect && e.Severity == wire.SeverityError {
				file.Strict = true
			}
			for _, rule := range e.Rules {
				// decided lists rule where a decision on it bears on this folder: the whole of it, or folders below.
				decided := func(what, why string, folders []string) {
					if everywhere(folders, pkg.Folder) {
						miss(rule, what, why, pkg.Folder)
						return
					}
					for _, f := range folders {
						if under(f, pkg.Folder) {
							miss(rule, "leave-out-folder", why, f)
						}
					}
				}
				for _, d := range req.LeftOut {
					if d.Rule == rule {
						decided("leave-out", noSwitch+", so "+e.Key+" stays on", d.Folders)
					}
				}
				for _, l := range req.Level {
					if l.Rule != rule {
						continue
					}
					what := "level-warn"
					if l.Level == wire.SetReport {
						what = "leave-out"
					}
					decided(what, noSwitch+" and none that lowers one, so "+e.Key+" is reported as before", l.Folders)
				}
				if e.Severity == wire.SeverityWarning && !suspect {
					miss(rule, "level-warn", "syncpack fails a run on "+e.Key, pkg.Folder)
				}
				if len(e.Files) > 0 {
					miss(rule, "files", "syncpack reads whole package.json files", pkg.Folder)
				}
				if len(e.Exempt) > 0 {
					miss(rule, "exempt", "syncpack exempts no path from one status code", pkg.Folder)
				}
			}
		}
	}
	// What one package gets and did not ask for, or asked for less of: the file is one for them all, so each such code
	// has a line of its own for each folder, with the rule that asked for it.
	asking := map[string][]string{}
	for _, pkg := range req.Packages {
		for _, e := range pkg.Entries {
			if !e.Off {
				asking[e.Key] = append(asking[e.Key], e.Rules...)
			}
		}
	}
	for key, rules := range asking {
		slices.Sort(rules)
		asking[key] = slices.Compact(rules)
	}
	for _, pkg := range req.Packages {
		for _, code := range codes {
			i := slices.IndexFunc(pkg.Entries, func(e wire.BuildEntry) bool { return e.Key == code })
			switch {
			case i < 0:
				for _, rule := range asking[code] {
					miss(rule, "exempt", noSwitch+", so "+code+" is reported in this folder too", pkg.Folder)
				}
			case pkg.Entries[i].Off:
				rules := asking[code]
				if len(rules) == 0 {
					rules = pkg.Entries[i].Rules
				}
				for _, rule := range rules {
					miss(rule, "leave-out", noSwitch+", so "+code+" stays on", pkg.Folder)
				}
			case file.Strict && pkg.Entries[i].Severity == wire.SeverityWarning && slices.Contains(suspects, code):
				for _, rule := range pkg.Entries[i].Rules {
					miss(rule, "level-warn", "strict covers every suspect code, so a run fails on "+code, pkg.Folder)
				}
			}
		}
	}
	for _, c := range req.Changed {
		miss(c.Rule, "change", "syncpack has no value for a status code", c.Folders...)
	}

	text, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return wire.BuildResponse{}, err
	}
	if text, err = withOwn(append(text, '\n'), req.Own); err != nil {
		return wire.BuildResponse{}, err
	}
	out.Files = append(out.Files, wire.BuiltFile{Path: presetName, Text: string(text), Role: wire.RoleBuilt})

	var report []wire.RuleLevel
	for _, l := range req.Level {
		if l.Level == wire.SetReport {
			report = append(report, l)
		}
	}
	if len(report)+len(req.Shown) > 0 {
		b, err := json.MarshalIndent(struct {
			Report []wire.RuleLevel  `json:"report"`
			Shown  []wire.RuleChange `json:"shown"`
		}{report, req.Shown}, "", "  ")
		if err != nil {
			return wire.BuildResponse{}, err
		}
		out.Files = append(out.Files, wire.BuiltFile{Path: shownName, Text: string(b) + "\n", Role: wire.RoleShown})
	}
	return out, nil
}

// withOwn is the file with the project's own in it, which wins over the rulebook's. It is held to the same allowlist
// as a config, so a line that weakens a check builds nothing, and compare names it.
func withOwn(base []byte, own []wire.File) ([]byte, error) {
	if len(own) > 1 {
		return nil, plugin.Refusedf("/own/1", "the project's own lines are one file")
	}
	if len(own) == 0 {
		return base, nil
	}
	if _, err := read("/own/0/data/text", own[0].Path, own[0].Data.Raw()); err != nil {
		return nil, err
	}
	out, err := declarative.Merge(base, own[0].Data.Raw(), nil)
	if err != nil {
		return nil, plugin.Refusedf("/own/0", "%v", err)
	}
	return out, nil
}

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}
