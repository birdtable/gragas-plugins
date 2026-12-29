package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const (
	whatEntry  = "the entry"
	whatWarn   = "the warning level"
	whatChange = "the changed value"
	shownName  = "shown.json"
	oneRuleset = "a run names one ruleset, and it is the root's"
)

// setting is what the built ruleset says of one entry: a severity or "off" for a rule of spectral:oas, the definition
// for one the ruleset declares. A nil setting writes nothing: the rule is off already, or spectral reports it itself.
func setting(e wire.PresetEntry, at string) (any, error) {
	_, builtIn := oasRules[e.Key]
	_, reported := always[e.Key]
	severity, ok := severityNames[e.Severity]
	switch {
	case given(e.Options):
		return nil, plugin.Refusedf(at, "a spectral rule has no options apart from its definition, and %s holds some", e.Key)
	case !e.Off && !ok:
		return nil, plugin.Refusedf(at+"/severity", "%s is on with no severity spectral has", e.Key)
	case reported:
		if e.Off || given(e.Value) || wireSeverity(always[e.Key]) != e.Severity {
			return nil, plugin.Refusedf(at, "spectral reports %s of its own, at its own severity, and the built ruleset cannot set it", e.Key)
		}
		return nil, nil
	case builtIn:
		if given(e.Value) {
			return nil, plugin.Refusedf(at+"/value", "%s is a rule of %s, which the plugin does not redefine", e.Key, oas)
		}
		if e.Off {
			return "off", nil
		}
		return severity, nil
	case e.Off:
		// A rule no ruleset declares is off already, and spectral refuses one that only switches it off.
		return nil, nil
	}
	var def map[string]any
	if json.Unmarshal([]byte(e.Value), &def) != nil || def["given"] == nil || def["then"] == nil {
		return nil, plugin.Refusedf(at+"/value", "%q is no rule of %s, so its value is its definition, with given and then", e.Key, oas)
	}
	if err := keys(def); err != nil {
		return nil, plugin.Refusedf(at+"/value", "the definition of %s: %v", e.Key, err)
	}
	if err := coreOnly(def["then"]); err != nil {
		return nil, plugin.Refusedf(at+"/value", "the definition of %s %v", e.Key, err)
	}
	givens, list := def["given"].([]any)
	if !list {
		givens = []any{def["given"]}
	}
	for _, g := range givens {
		if s, _ := g.(string); strings.HasPrefix(s, "#") {
			return nil, plugin.Refusedf(at+"/value", "the definition of %s is given %s, an alias the built ruleset does not write", e.Key, s)
		}
	}
	for _, k := range []string{"severity", "recommended"} {
		if _, ok := def[k]; ok {
			return nil, plugin.Refusedf(at+"/value", "the definition of %s holds %s, which the entry itself says", e.Key, k)
		}
	}
	def["severity"] = severity
	return def, nil
}

// notDone gathers what is not done, each thing once.
type notDone struct{ list []wire.NotDone }

func (n *notDone) add(rules []string, what string, folders []string, why string) {
	folders = append([]string{}, folders...)
	for _, r := range rules {
		d := wire.NotDone{Rule: r, What: what, Folders: folders, Why: why}
		if !slices.ContainsFunc(n.list, func(o wire.NotDone) bool {
			return o.Rule == r && o.What == what && slices.Equal(o.Folders, folders) && o.Why == why
		}) {
			n.list = append(n.list, d)
		}
	}
}

func everywhere(folders []string) bool {
	return len(folders) == 0 || slices.Contains(folders, "")
}

// Build writes spectral.yaml: the mark in its first line, then a ruleset that extends spectral:oas with every rule off,
// names each of the root's entries' severity (which turns the rule on) or switches it off, and declares each entry that
// is no rule of spectral:oas by the definition in its value. A rule the entries do not name stays off. The body is
// JSON, which is YAML.
func (Spectral) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	// gragas sends the file build.own names. To build without it would drop the project's lines and say nothing.
	if len(req.Own) > 0 {
		return wire.BuildResponse{}, plugin.Refusedf("/own/0", "the plugin takes no lines of a project's own yet: delete project.yaml")
	}
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}}
	missed := &notDone{list: []wire.NotDone{}}

	// The rules left out everywhere and those at report are not on; those at warning are on no higher than it.
	var off, warns []string
	var report []wire.RuleLevel
	for _, l := range req.LeftOut {
		if everywhere(l.Folders) {
			off = append(off, l.Rule)
		} else {
			missed.add([]string{l.Rule}, "leaving out", l.Folders, oneRuleset)
		}
	}
	for _, l := range req.Level {
		if l.Level == wire.SetReport {
			report = append(report, l)
		}
		switch {
		case !everywhere(l.Folders) && l.Level == wire.SetReport:
			missed.add([]string{l.Rule}, "the report level", l.Folders, oneRuleset)
		case !everywhere(l.Folders):
			missed.add([]string{l.Rule}, whatWarn, l.Folders, oneRuleset)
		case l.Level == wire.SetReport:
			off = append(off, l.Rule)
		case l.Level == wire.SetWarn:
			warns = append(warns, l.Rule)
		}
	}
	for _, c := range req.Changed {
		missed.add([]string{c.Rule}, whatChange, c.Folders, "the built file holds the rulebook's value")
	}

	rules, root := map[string]any{}, map[string]wire.PresetEntry{}
	for i, pkg := range req.Packages {
		seen := map[string]bool{}
		for j, e := range pkg.Entries {
			at := "/packages/" + strconv.Itoa(i) + "/entries/" + strconv.Itoa(j)
			if seen[e.Key] {
				return wire.BuildResponse{}, plugin.Refusedf(at, "%s has two entries, and a ruleset holds one of a rule", e.Key)
			}
			seen[e.Key] = true
			v, err := setting(e.PresetEntry, at)
			if err != nil {
				return wire.BuildResponse{}, err
			}
			if pkg.Folder != "" {
				continue
			}
			root[e.Key] = e.PresetEntry
			if len(e.Files) > 0 {
				missed.add(e.Rules, "files", nil, "the built file names no files of a rule, so it holds in every document")
			}
			if len(e.Exempt) > 0 {
				missed.add(e.Rules, "exempt", nil, "the built file names no exempt files of a rule, so it holds in every document")
			}
			left := slices.DeleteFunc(slices.Clone(e.Rules), func(r string) bool { return !slices.Contains(off, r) })
			kept := slices.DeleteFunc(slices.Clone(e.Rules), func(r string) bool { return slices.Contains(off, r) })
			warned := len(kept) > 0 && !slices.ContainsFunc(kept, func(r string) bool { return !slices.Contains(warns, r) })
			// What spectral reports of its own is not written, so no level changes it.
			if _, reported := always[e.Key]; reported {
				if len(left) > 0 || warned {
					missed.add(e.Rules, whatEntry, nil, "spectral reports "+e.Key+" of its own, at its own severity")
				}
				continue
			}
			if len(left) > 0 && len(kept) > 0 {
				missed.add(left, "leaving out", nil, "the rule stays for another rule that needs it")
			}
			switch {
			case len(left) > 0 && len(kept) == 0:
				p := e.PresetEntry
				p.Off, p.Value = true, nil
				v, err = setting(p, at)
			case warned && !e.Off && e.Severity == wire.SeverityError:
				p := e.PresetEntry
				p.Severity = wire.SeverityWarning
				v, err = setting(p, at)
			}
			if err != nil {
				return wire.BuildResponse{}, err
			}
			if v != nil {
				rules[e.Key] = v
			}
		}
	}
	for _, pkg := range req.Packages {
		if pkg.Folder == "" {
			continue
		}
		for _, e := range pkg.Entries {
			r, ok := root[e.Key]
			if ok && r.Off == e.Off && r.Severity == e.Severity && string(r.Value) == string(e.Value) || !ok && e.Off {
				continue
			}
			missed.add(e.Rules, whatEntry, []string{pkg.Folder}, oneRuleset)
		}
	}

	text, err := ruleset(req.Mark, rules)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	out.Files = append(out.Files, wire.BuiltFile{Path: builtName, Text: text, Role: wire.RoleBuilt})
	if len(report)+len(req.Shown) > 0 {
		b, err := json.MarshalIndent(struct {
			Report []wire.RuleLevel  `json:"report"`
			Shown  []wire.RuleChange `json:"shown"`
		}{report, req.Shown}, "", "  ")
		if err != nil {
			return wire.BuildResponse{}, plugin.Bugf("the shown file does not marshal: %v", err)
		}
		out.Files = append(out.Files, wire.BuiltFile{Path: shownName, Text: string(b) + "\n", Role: wire.RoleShown})
	}
	out.NotDone = missed.list
	return out, nil
}

// ruleset is the built file: the mark as a comment, then the ruleset.
func ruleset(mark string, rules map[string]any) (string, error) {
	if mark == "" {
		mark = markGenerated
	}
	// The mark is a YAML comment, which a line break ends.
	for _, r := range mark {
		if (r < 0x20 && r != '\t') || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029 {
			return "", plugin.Refusedf("/mark", "the mark is written as a comment on one line, and holds the control character %U", r)
		}
	}
	body, err := json.MarshalIndent(map[string]any{"extends": []any{[]string{oas, "off"}}, "rules": rules}, "", "  ")
	if err != nil {
		return "", plugin.Bugf("the ruleset is no JSON: %v", err)
	}
	// What is written is read back as a project's ruleset would be: an entry's own key, or a number that was rounded on
	// the way, can make a text the plugin would refuse.
	text := fmt.Sprintf("# %s\n%s\n", mark, body)
	if _, err := parse(text); err != nil {
		return "", plugin.Refusedf("/packages", "the ruleset as written does not read back: %v", err)
	}
	return text, nil
}
