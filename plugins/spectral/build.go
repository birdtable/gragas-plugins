package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const (
	whatEntry  = "the entry"
	whatWarn   = "the warning level"
	whatChange = "change"
	shownName  = "shown.json"
	// ownName is the file of a project's own lines, the manifest's build.own.
	ownName    = "project.yaml"
	oneRuleset = "a run names one ruleset, and it is the root's"
)

// setting is what the built ruleset says of one entry: a severity or "off" for a rule of spectral:oas, the definition
// for one the ruleset declares. A nil setting writes nothing: the rule is off already, or spectral reports it itself.
func setting(e wire.PresetEntry, at string) (any, error) {
	_, builtIn := oasRules[e.Key]
	_, reported := always[e.Key]
	severity, ok := severityNames[e.Severity]
	if ok && e.Trial {
		severity = severityNames[wire.SeverityWarning] // a rule on trial warns
	}
	switch {
	case plugin.Given(e.Options) && (builtIn || reported):
		return nil, plugin.Refusedf(at, "spectral's own rules take no options here, and %s holds some", e.Key)
	case !e.Off && !ok:
		return nil, plugin.Refusedf(at+"/severity", "%s is on with no severity spectral has", e.Key)
	case reported:
		if e.Off || plugin.Given(e.Value) || wireSeverity(always[e.Key]) != e.Severity {
			return nil, plugin.Refusedf(at, "spectral reports %s of its own, at its own severity, and the built ruleset cannot set it", e.Key)
		}
		return nil, nil
	case builtIn:
		if plugin.Given(e.Value) {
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
	if plugin.Given(e.Options) {
		if err := optioned(def, e.Options); err != nil {
			return nil, plugin.Refusedf(at+"/options", "the options of %s %v", e.Key, err)
		}
	}
	def["severity"] = severity
	return def, nil
}

// casings are the words the type of Spectral's casing takes.
var casings = []string{"flat", "camel", "pascal", "kebab", "cobol", "snake", "macro"}

// optioned writes an entry's options as the functionOptions of its definition's one step.
func optioned(def map[string]any, options wire.Value) error {
	step, one := def["then"].(map[string]any)
	if !one {
		return errors.New("belong to one step, and it has a then of several steps")
	}
	if _, has := step["functionOptions"]; has {
		return errors.New("would take the place of others: its definition holds functionOptions already")
	}
	var theirs map[string]any
	if json.Unmarshal([]byte(options), &theirs) != nil || theirs == nil {
		return errors.New("are no mapping")
	}
	if err := keys(theirs); err != nil {
		return fmt.Errorf("are refused: %w", err)
	}
	if word, _ := theirs["type"].(string); step["function"] == "casing" && !slices.Contains(casings, word) {
		return fmt.Errorf("name no casing of Spectral's as type: it takes %s", strings.Join(casings, ", "))
	}
	step["functionOptions"] = theirs
	return nil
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
			if ok && r.Off == e.Off && r.Severity == e.Severity && r.Trial == e.Trial && string(r.Value) == string(e.Value) && string(r.Options) == string(e.Options) || !ok && e.Off {
				continue
			}
			missed.add(e.Rules, whatEntry, []string{pkg.Folder}, oneRuleset)
		}
	}

	doc, err := withOwn(base(rules), req.Own)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	optioned := map[string]bool{}
	for k, e := range root {
		optioned[k] = plugin.Given(e.Options)
	}
	text, err := ruleset(req.Mark, doc, optioned)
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

// base is the ruleset of the rulebook's rules: spectral:oas with every rule off, then the rules over it.
func base(rules map[string]any) map[string]any {
	return map[string]any{"extends": []any{[]string{oas, "off"}}, "rules": rules}
}

// withOwn is doc with the project's own lines over it: its value wins key by key, and a list it writes is its own
// whole. What comes of it is held to what a ruleset of the project's is held to.
func withOwn(doc map[string]any, own []wire.File) (map[string]any, error) {
	if len(own) > 1 {
		return nil, plugin.Refusedf("/own/1", "the plugin reads one file of the project's own lines, %s", ownName)
	}
	for _, f := range own {
		theirs, err := readYAML(f.Data.Text())
		if err == nil {
			doc, err = laid(doc, theirs)
		}
		if err != nil {
			return nil, plugin.Refusedf("/own/0", "%s: %v", f.Path, err)
		}
	}
	return doc, nil
}

// laid is theirs over doc, read back as a ruleset.
func laid(doc, theirs map[string]any) (map[string]any, error) {
	out := maps.Clone(doc)
	for k, v := range theirs {
		// A key left empty, its lines commented out, says nothing.
		if v == nil {
			continue
		}
		rules, ok := v.(map[string]any)
		if k != "rules" || !ok {
			out[k] = v
			continue
		}
		merged, _ := out[k].(map[string]any)
		merged = maps.Clone(merged)
		for name, r := range rules {
			merged[name] = over(merged[name], r)
		}
		out[k] = merged
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("it holds what is no JSON: %w", err)
	}
	if _, err := parse(string(b)); err != nil {
		return nil, err
	}
	return out, nil
}

// over is one rule of the project's over the rulebook's. A severity, or false, over a definition changes its severity
// alone, as spectral reads it over a rule it extends.
func over(ours, theirs any) any {
	o, defined := ours.(map[string]any)
	if !defined {
		return theirs
	}
	if _, ok := theirs.(map[string]any); ok {
		return below(o, theirs)
	}
	out := maps.Clone(o)
	if on, ok := theirs.(bool); ok {
		if !on {
			out["severity"] = "off"
		}
		return out
	}
	if _, ok := severityOf(theirs); ok {
		out["severity"] = theirs
		return out
	}
	return theirs
}

// below is one value inside a rule over the rulebook's: mappings merge member by member, and anything else is the
// project's as written.
func below(ours, theirs any) any {
	o, defined := ours.(map[string]any)
	t, mapping := theirs.(map[string]any)
	if !defined || !mapping {
		return theirs
	}
	out := maps.Clone(o)
	for k, v := range t {
		out[k] = below(out[k], v)
	}
	return out
}

// ruleset is the built file: the mark as a comment, then the ruleset.
func ruleset(mark string, doc map[string]any, optioned map[string]bool) (string, error) {
	if mark == "" {
		mark = markGenerated
	}
	// The mark is a YAML comment, which a line break ends.
	for _, r := range mark {
		if (r < 0x20 && r != '\t') || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029 {
			return "", plugin.Refusedf("/mark", "the mark is written as a comment on one line, and holds the control character %U", r)
		}
	}
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", plugin.Bugf("the ruleset is no JSON: %v", err)
	}
	// What is written is read back as a project's ruleset would be: an entry's own key, or a number that was rounded on
	// the way, can make a text the plugin would refuse.
	text := fmt.Sprintf("# %s\n%s\n", mark, body)
	rules, err := parse(text)
	if err != nil {
		return "", plugin.Refusedf("/packages", "the ruleset as written does not read back: %v", err)
	}
	// Named are the rules that stand in the file with their entry's options, which the project's own lines may have
	// switched off.
	var names []string
	for _, k := range slices.Sorted(maps.Keys(optioned)) {
		if _, _, ok := functionOptions(k, rules[k]); ok && optioned[k] {
			names = append(names, k)
		}
	}
	if len(names) == 0 {
		return text, nil
	}
	line, err := json.Marshal(names)
	if err != nil {
		return "", plugin.Bugf("the names of the optioned rules do not marshal: %v", err)
	}
	return fmt.Sprintf("# %s\n%s%s\n%s\n", mark, optionsLine, line, body), nil
}

// optionsLine opens the comment below the mark that names the rules whose functionOptions are their entry's options,
// as the body looks the same where a definition holds its own. The options are read from the body.
const optionsLine = "# options of the entry: "

// functionOptions are a declared rule's definition without them, and they, where the rule is on and its one step
// holds a mapping of them.
func functionOptions(key string, r rule) (without, options map[string]any, ok bool) {
	_, builtIn := oasRules[key]
	_, reported := always[key]
	step, _ := r.value["then"].(map[string]any)
	options, ok = step["functionOptions"].(map[string]any)
	if !ok || !r.on || builtIn || reported {
		return nil, nil, false
	}
	without, step = maps.Clone(r.value), maps.Clone(step)
	delete(step, "functionOptions")
	without["then"] = step
	return without, options, true
}

// optionedRules are the rules the line below the mark of a ruleset names; a ruleset without that line names none.
func optionedRules(text string, rules map[string]rule) (map[string]bool, error) {
	lines := strings.SplitN(text, "\n", 3)
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "#") {
		return nil, nil
	}
	list, ok := strings.CutPrefix(strings.TrimSuffix(lines[1], "\r"), optionsLine)
	if !ok {
		return nil, nil
	}
	var names []string
	if err := json.Unmarshal([]byte(list), &names); err != nil {
		return nil, fmt.Errorf("the line of the optioned rules is no list of names: %w", err)
	}
	out := map[string]bool{}
	for _, k := range names {
		if _, _, ok := functionOptions(k, rules[k]); !ok || out[k] {
			return nil, fmt.Errorf("the line of the optioned rules names %q, which is no declared rule with functionOptions in one step, named once", k)
		}
		out[k] = true
	}
	return out, nil
}
