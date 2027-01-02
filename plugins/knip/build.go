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

// knip has one set of rules for a whole run: a workspace takes no rules. So the built file is one, at the root, and
// an issue type is on everywhere or nowhere. What differs from folder to folder is in not_done.

const (
	builtName = "knip.json"
	shownName = "shown.json"
)

// ruleOf is knip's word for a severity of the rulebook.
var ruleOf = map[wire.Severity]string{wire.SeverityError: "error", wire.SeverityWarning: "warn"}

// builtFile is a rule for each issue type, and an include list where one of the types knip leaves out by default is
// on, which knip reads as the whole set unless it holds the two namespace types alone.
type builtFile struct {
	Include      []string            `json:"include,omitempty"`
	Rules        map[string]string   `json:"rules"`
	IgnoreIssues map[string][]string `json:"ignoreIssues"`
}

func under(folder, above string) bool {
	return above == "" || folder == above || strings.HasPrefix(folder, above+"/")
}

// everywhere is whether the folders of a decision cover the whole of folder.
func everywhere(folders []string, folder string) bool {
	return len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return under(folder, f) })
}

// below are the folders under folder that a decision names, where it does not cover folder whole.
func below(folders []string, folder string) []string {
	out := []string{}
	if everywhere(folders, folder) {
		return out
	}
	for _, f := range folders {
		if under(f, folder) {
			out = append(out, f)
		}
	}
	return out
}

// off is whether rule is in no built file anywhere in folder: left out, or at report.
func off(req wire.BuildRequest, rule, folder string) bool {
	return slices.ContainsFunc(req.LeftOut, func(d wire.RuleLeftOut) bool { return d.Rule == rule && everywhere(d.Folders, folder) }) ||
		slices.ContainsFunc(req.Level, func(l wire.RuleLevel) bool {
			return l.Rule == rule && l.Level == wire.SetReport && everywhere(l.Folders, folder)
		})
}

// Build writes knip.json with the project's own file in it, and apart from it what is at report or waits for a
// person.
func (Knip) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: []wire.NotDone{}}
	miss := func(rule, what, why string, folders ...string) {
		out.NotDone = append(out.NotDone, wire.NotDone{Rule: rule, What: what, Folders: append([]string{}, folders...), Why: why})
	}
	const oneSet = "knip has one set of rules for a whole run"

	types := typesOf(req.ToolVersion)
	on := map[string]wire.Severity{}
	// held are the rules that ask for a type, and has the folders a live entry of the type is in.
	held, has := map[string][]string{}, map[string][]string{}
	for i, pkg := range req.Packages {
		for j, e := range pkg.Entries {
			at := fmt.Sprintf("/packages/%d/entries/%d", i, j)
			switch {
			case !slices.Contains(issueTypes, e.Key):
				return wire.BuildResponse{}, plugin.Refusedf(at+"/key", "%q is no issue type of knip", e.Key)
			case plugin.Given(e.Options):
				return wire.BuildResponse{}, plugin.Refusedf(at+"/options", "knip has no options for an issue type, and the plugin writes none of %s", e.Key)
			case plugin.Given(e.Value):
				return wire.BuildResponse{}, plugin.Refusedf(at+"/value", "knip has no value for an issue type, and the plugin writes none of %s", e.Key)
			case e.Off:
				continue
			case !slices.Contains(types, e.Key):
				for _, rule := range e.Rules {
					if !off(req, rule, pkg.Folder) {
						miss(rule, "version", "knip "+req.ToolVersion+" has no issue type "+e.Key+", which is there from "+subpathsSince+", so the rule is not held", pkg.Folder)
					}
				}
				continue
			}
			if _, ok := ruleOf[e.Severity]; !ok {
				return wire.BuildResponse{}, plugin.Refusedf(at+"/severity", "knip ranks an issue type error or warn, not %q", e.Severity)
			}
			if e.Trial {
				e.Severity = wire.SeverityWarning // a rule on trial warns
			}
			var live []string
			for _, rule := range e.Rules {
				if !off(req, rule, pkg.Folder) {
					live = append(live, rule)
				}
			}
			if len(live) == 0 {
				continue
			}
			severity := wire.SeverityWarning
			for _, rule := range e.Rules {
				if !slices.Contains(live, rule) {
					miss(rule, "leave-out", e.Key+" stays on for another rule", pkg.Folder)
					continue
				}
				warned := false
				for _, l := range req.Level {
					if l.Rule != rule || l.Level != wire.SetWarn {
						continue
					}
					warned = warned || everywhere(l.Folders, pkg.Folder)
					if f := below(l.Folders, pkg.Folder); len(f) > 0 {
						miss(rule, "level-warn", oneSet, f...)
					}
				}
				if !warned {
					severity = e.Severity
				}
				for _, d := range req.LeftOut {
					if f := below(d.Folders, pkg.Folder); d.Rule == rule && len(f) > 0 {
						miss(rule, "leave-out-folder", oneSet, f...)
					}
				}
			}
			if on[e.Key] != wire.SeverityError {
				on[e.Key] = severity
			}
			held[e.Key] = append(held[e.Key], live...)
			has[e.Key] = append(has[e.Key], pkg.Folder)
			if len(e.Files) > 0 {
				for _, rule := range live {
					miss(rule, "files", oneSet, pkg.Folder)
				}
			}
			if len(e.Exempt) > 0 {
				for _, rule := range live {
					miss(rule, "exempt", oneSet, pkg.Folder)
				}
			}
		}
	}
	// A type on for one package is reported in the others too.
	for _, key := range sortedKeys(held) {
		rules := slices.Clone(held[key])
		slices.Sort(rules)
		for _, pkg := range req.Packages {
			if slices.Contains(has[key], pkg.Folder) {
				continue
			}
			for _, rule := range slices.Compact(rules) {
				miss(rule, "exempt", oneSet+", so "+key+" is reported in this folder too", pkg.Folder)
			}
		}
	}
	// knip has one rule set, so a package that asks a warning beside one that asks an error gets the error.
	for _, pkg := range req.Packages {
		for _, e := range pkg.Entries {
			if e.Off || !e.Trial && e.Severity != wire.SeverityWarning || on[e.Key] != wire.SeverityError {
				continue
			}
			for _, rule := range e.Rules {
				if !off(req, rule, pkg.Folder) {
					miss(rule, "level-warn", oneSet, pkg.Folder)
				}
			}
		}
	}
	// knip turns the two kinds of dependencies off with it, so it is on where one of them is.
	for _, kind := range []string{"devDependencies", "optionalPeerDependencies"} {
		if severity, ok := on[kind]; ok && on["dependencies"] == "" {
			on["dependencies"] = severity
		}
	}
	for _, c := range req.Changed {
		miss(c.Rule, "change", "knip has no value for an issue type", c.Folders...)
	}

	text, err := write(on, types)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	text, production, err := withOwn(text, req.Own)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	out.Files = append(out.Files, wire.BuiltFile{Path: builtName, Text: string(text), Role: wire.RoleBuilt},
		wire.BuiltFile{Path: scriptName, Text: started(production), Role: wire.RoleBuilt})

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

// write is the config that reports the types of on and no other: every type of types that knip reports by default
// and on does not name is set to off.
func write(on map[string]wire.Severity, types []string) ([]byte, error) {
	file := builtFile{Rules: map[string]string{}, IgnoreIssues: placedUnused()}
	for _, t := range types {
		severity, asked := on[t]
		switch {
		case asked:
			file.Rules[t] = ruleOf[severity]
			if slices.Contains(offByDefault, t) {
				file.Include = append(file.Include, t)
			}
		case !slices.Contains(offByDefault, t):
			file.Rules[t] = "off"
		}
	}
	// cycles in an include list replaces the default set, so the list then names the whole of it.
	if slices.Contains(file.Include, "cycles") {
		for _, t := range types {
			if !slices.Contains(offByDefault, t) {
				file.Include = append(file.Include, t)
			}
		}
	}
	slices.Sort(file.Include)
	text, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return nil, plugin.Bugf("the config could not be written: %v", err)
	}
	return append(text, '\n'), nil
}

// withOwn is the file with the project's own in it, which wins over the rulebook's: what it weakens, compare
// answers. It is held to the same allowlist as a config. It also says whether the project asks for the production run.
func withOwn(base []byte, own []wire.File) ([]byte, bool, error) {
	if len(own) > 1 {
		return nil, false, plugin.Refusedf("/own/1", "the project's own lines are one file")
	}
	if len(own) == 0 {
		return base, false, nil
	}
	data, production, err := asksProduction(own[0].Data.Raw())
	if err != nil {
		return nil, false, plugin.Refusedf("/own/0/data/text", "%v", err)
	}
	if _, err := read("/own/0/data/text", own[0].Path, data); err != nil {
		return nil, false, err
	}
	out, err := declarative.Merge(base, data, nil)
	if err != nil {
		return nil, false, plugin.Refusedf("/own/0", "%v", err)
	}
	if production {
		if why := unmarked(out); why != "" {
			return nil, false, plugin.Refusedf("/own/0/data/text", "%s", why)
		}
	}
	return out, production, nil
}
