package main

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const (
	shownName  = "shown.json"
	presetsDir = ".gragas/presets/commitlint"
	builtPath  = presetsDir + "/" + presetName
	extendLine = "./" + builtPath
)

// configNames are the files commitlint reads a project's config from, in the order it looks for them.
var configNames = []string{
	"package.json", "package.yaml", ".commitlintrc", ".commitlintrc.json", ".commitlintrc.yaml", ".commitlintrc.yml",
	".commitlintrc.js", ".commitlintrc.cjs", ".commitlintrc.mjs", "commitlint.config.js", "commitlint.config.cjs",
	"commitlint.config.mjs", ".commitlintrc.ts", ".commitlintrc.cts", ".commitlintrc.mts", "commitlint.config.ts",
	"commitlint.config.cts", "commitlint.config.mts",
}

// ownLine is the line that names the built file: in the config the project has at its root, the first commitlint
// looks for, and in .commitlintrc.json where it has none. A package.json or package.yaml counts with its key alone.
func ownLine(own []wire.File) wire.AddLine {
	line := wire.AddLine{File: presetName, At: "/extends", Form: wire.FormList, Target: extendLine}
	for _, name := range configNames {
		i := slices.IndexFunc(own, func(f wire.File) bool { return f.Path == name })
		if i < 0 {
			continue
		}
		if base := path.Base(name); base == "package.json" || base == "package.yaml" {
			if doc, ok := mapping(own[i].Data.Raw()); !ok || doc["commitlint"] == nil {
				continue
			}
			line.At = "/commitlint/extends"
		}
		line.File = name
		return line
	}
	return line
}

// commitlint judges a commit message, which lies in no folder: one file at the root holds the rule where any package
// asks it, at the strongest level asked, and what a decision of a folder or a file list asks is in not_done.
type rule struct {
	level int
	value string
}

func everywhere(folders []string) bool { return len(folders) == 0 || slices.Contains(folders, "") }

// Build writes .commitlintrc.json with body-empty, its level from the entry's severity and the rest of the rule from
// the entry's value, the line that names it, and apart from it what is at report or waits for a person.
func (Commitlint) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: []wire.NotDone{}}
	miss := func(id, what, why string, folders []string) {
		d := wire.NotDone{Rule: id, What: what, Folders: append([]string{}, folders...), Why: why}
		if !slices.ContainsFunc(out.NotDone, func(o wire.NotDone) bool {
			return o.Rule == d.Rule && o.What == d.What && slices.Equal(o.Folders, d.Folders)
		}) {
			out.NotDone = append(out.NotDone, d)
		}
	}
	var held rule
	for i, pkg := range req.Packages {
		for j, e := range pkg.Entries {
			one, err := entryRule(req, e, fmt.Sprintf("/packages/%d/entries/%d", i, j), miss)
			if err != nil {
				return wire.BuildResponse{}, err
			}
			if one.level == 0 {
				continue
			}
			if held.value != "" && held.value != one.value {
				return wire.BuildResponse{}, plugin.Refusedf(fmt.Sprintf("/packages/%d/entries/%d/value", i, j), "%s is bound twice with two values", e.Key)
			}
			held = rule{level: max(held.level, one.level), value: one.value}
		}
	}
	// The built file is written where no rule is held too: a config of the project's own may still extend it.
	text := "{\n  \"rules\": {}\n}\n"
	if held.level > 0 {
		text = fmt.Sprintf("{\n  \"rules\": {\n    %q: [%d, %s\n  }\n}\n", entry, held.level, held.value[1:])
		out.Lines = append(out.Lines, ownLine(req.Own))
	}
	out.Files = append(out.Files, wire.BuiltFile{Path: presetName, Text: text, Role: wire.RoleBuilt})
	shown, err := shownFile(req)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	if shown != "" {
		out.Files = append(out.Files, wire.BuiltFile{Path: shownName, Text: shown, Role: wire.RoleShown})
	}
	return out, nil
}

// entryRule is one entry of one package as the file holds it, level 0 where it holds nothing of it.
func entryRule(req wire.BuildRequest, e wire.BuildEntry, at string, miss func(id, what, why string, folders []string)) (rule, error) {
	if e.Key != entry {
		return rule{}, plugin.Refusedf(at+"/key", "%q is no rule this plugin writes: it writes %s alone", e.Key, entry)
	}
	if plugin.Given(e.Options) {
		return rule{}, plugin.Refusedf(at+"/options", "%s takes no option", e.Key)
	}
	if e.Off {
		return rule{}, nil
	}
	const noFolder = "a commit message lies in no folder and is no file of the project"
	value := e.Value
	for _, c := range req.Changed {
		if c.Key != e.Key || c.Target != e.Target || !slices.Contains(e.Rules, c.Rule) {
			continue
		}
		if everywhere(c.Folders) {
			value = c.Value
		} else {
			miss(c.Rule, "change", noFolder, c.Folders)
		}
	}
	var list []any
	if json.Unmarshal(value, &list) != nil || len(list) == 0 || (list[0] != "never" && list[0] != "always") {
		return rule{}, plugin.Refusedf(at+"/value", "%s needs a value as [\"never\"] or [\"always\"]", e.Key)
	}
	written, err := json.Marshal(list)
	if err != nil {
		return rule{}, plugin.Bugf("the value of %s: %v", e.Key, err)
	}
	left, warned := 0, 0
	for _, id := range e.Rules {
		if len(e.Files) > 0 {
			miss(id, "files", noFolder, nil)
		}
		if len(e.Exempt) > 0 {
			miss(id, "exempt", noFolder, nil)
		}
		out, warn := false, false
		for _, d := range req.LeftOut {
			if d.Rule != id {
				continue
			}
			if everywhere(d.Folders) {
				out = true
			} else {
				miss(id, "leave-out-folder", noFolder, d.Folders)
			}
		}
		for _, l := range req.Level {
			switch {
			case l.Rule != id:
			case !everywhere(l.Folders):
				what := "level-warn"
				if l.Level == wire.SetReport {
					what = "leave-out-folder"
				}
				miss(id, what, noFolder, l.Folders)
			case l.Level == wire.SetReport:
				out = true
			default:
				warn = true
			}
		}
		if out {
			left++
		} else if warn {
			warned++
		}
	}
	// an entry stays while one rule needs it, and warns where every one that needs it does
	needed := len(e.Rules) - left
	switch {
	case len(e.Rules) > 0 && needed == 0:
		return rule{}, nil
	case e.Trial || e.Severity == wire.SeverityWarning || (needed > 0 && warned == needed):
		return rule{level: 1, value: string(written)}, nil
	}
	if warned > 0 {
		for _, l := range req.Level {
			if l.Level == wire.SetWarn && everywhere(l.Folders) && slices.Contains(e.Rules, l.Rule) {
				miss(l.Rule, "level-warn", e.Key+" stays an error for another rule that needs it", nil)
			}
		}
	}
	return rule{level: 2, value: string(written)}, nil
}

// shownFile holds what is only shown: the rules at report and the values that wait for a person.
func shownFile(req wire.BuildRequest) (string, error) {
	var report []wire.RuleLevel
	for _, l := range req.Level {
		if l.Level == wire.SetReport {
			report = append(report, l)
		}
	}
	if len(report)+len(req.Shown) == 0 {
		return "", nil
	}
	b, err := json.MarshalIndent(struct {
		Report []wire.RuleLevel  `json:"report"`
		Shown  []wire.RuleChange `json:"shown"`
	}{report, req.Shown}, "", "  ")
	if err != nil {
		return "", plugin.Bugf("the shown file does not marshal: %v", err)
	}
	return string(b) + "\n", nil
}
