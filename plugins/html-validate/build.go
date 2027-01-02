package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Build writes, for each package, the config the package's own html-validate config extends. A classic config of
// html-validate names no files and has no overrides, so a package has one setting of a rule, and what is asked for some
// files or some folders below a package only is named as not done. gragas settles everything before the call.

const (
	presetsDir = ".gragas/presets/html-validate"
	builtPath  = presetsDir + "/" + builtName
	shownName  = "htmlvalidate.shown.json"
	// ownName is the config a line is added to in a folder that has none.
	ownName = ".htmlvalidate.json"
	// the parts of a rule that may not be done.
	whatEntry  = "the entry"
	whatFiles  = "files"
	whatExempt = "exempt"
	whatWarn   = "the warning level"
	whatReport = "the report level"
	// gragas knows a change that was not made by these two words: nowhere in the project, and not in a folder
	whatChange       = "change"
	whatChangeFolder = "change-folder"
	whatLeft         = "leaving out"

	oneConfig = "html-validate's config names no files, and build writes one config for a package"
)

// precedence is the classic configs of one folder, the one html-validate lets win first.
var precedence = []string{".htmlvalidate.json", ".htmlvalidate.mjs", ".htmlvalidate.cjs", ".htmlvalidate.js"}

func under(folder, above string) bool {
	return above == "" || folder == above || strings.HasPrefix(folder, above+"/")
}

// holds reports whether a decision over folders holds in all of folder. No folder named is the whole project.
func holds(folders []string, folder string) bool {
	return len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return under(folder, f) })
}

// target is the built file of a package as the config in its folder names it.
func target(folder string) string {
	to := path.Join(presetsDir, folder, builtName)
	if folder == "" {
		return "./" + to
	}
	return strings.Repeat("../", strings.Count(folder, "/")+1) + to
}

// ownFile is the project's config in a folder that the line is added to: the one of the highest precedence.
func ownFile(own []wire.File, folder string) string {
	for _, name := range precedence {
		file := path.Join(folder, name)
		if slices.ContainsFunc(own, func(f wire.File) bool { return f.Path == file }) {
			return file
		}
	}
	return path.Join(folder, ownName)
}

// notDone gathers what is not done, each thing once.
type notDone struct{ list []wire.NotDone }

func (n *notDone) add(rules []string, what string, folders []string, why string) {
	if folders == nil {
		folders = []string{}
	}
	for _, rule := range rules {
		d := wire.NotDone{Rule: rule, What: what, Folders: folders, Why: why}
		if !slices.ContainsFunc(n.list, func(o wire.NotDone) bool { return reflect.DeepEqual(o, d) }) {
			n.list = append(n.list, d)
		}
	}
}

// named is a folder as what is not done names it: none is the whole project.
func named(folder string) []string {
	if folder == "" {
		return []string{}
	}
	return []string{folder}
}

// ruleSetting is an entry as the config holds it: "off", or its severity, with its options where it has them.
func ruleSetting(e wire.PresetEntry, at string) (any, error) {
	if err := source(e.Target); err != nil {
		return nil, err
	}
	if e.Off {
		return "off", nil
	}
	if len(e.Value) > 0 {
		return nil, plugin.Refusedf(at+"/value", "html-validate's rules take options and no value, and %s has one", e.Key)
	}
	severity := "error"
	switch e.Severity {
	case "", wire.SeverityError:
	case wire.SeverityWarning:
		severity = "warn"
	default:
		return nil, plugin.Refusedf(at+"/severity", "html-validate has no severity %q", e.Severity)
	}
	// a rule on trial warns
	if e.Trial {
		severity = "warn"
	}
	if err := ownOptions(e, at); err != nil {
		return nil, err
	}
	if len(e.Options) == 0 {
		return severity, nil
	}
	var given any
	if err := json.Unmarshal(e.Options, &given); err != nil {
		return nil, plugin.Refusedf(at+"/options", "the options of %s are no JSON: %v", e.Key, err)
	}
	if hasProto(given) {
		return nil, plugin.Refusedf(at+"/options", noProto)
	}
	return []any{severity, json.RawMessage(e.Options)}, nil
}

// refused refuses an entry as it was sent, before any decision of the project takes it away.
func refused(pkg int, entries []wire.BuildEntry) error {
	seen := []wire.BuildEntry{}
	for i, e := range entries {
		at := fmt.Sprintf("/packages/%d/entries/%d", pkg, i)
		if slices.ContainsFunc(seen, func(o wire.BuildEntry) bool {
			return o.Key == e.Key && slices.Equal(o.Files, e.Files) && slices.Equal(o.Exempt, e.Exempt)
		}) {
			return plugin.Refusedf(at+"/key", "the rule %q is set twice", e.Key)
		}
		seen = append(seen, e)
		if _, err := ruleSetting(e.PresetEntry, at); err != nil {
			return err
		}
	}
	return nil
}

// removed is what takes a rule out of a folder, "" where nothing does.
func removed(req wire.BuildRequest, rule, folder string) string {
	if slices.ContainsFunc(req.LeftOut, func(d wire.RuleLeftOut) bool { return d.Rule == rule && holds(d.Folders, folder) }) {
		return whatLeft
	}
	if levelled(req, rule, wire.SetReport, folder) {
		return whatReport
	}
	return ""
}

func levelled(req wire.BuildRequest, rule string, level wire.RuleSetting, folder string) bool {
	return slices.ContainsFunc(req.Level, func(l wire.RuleLevel) bool {
		return l.Level == level && l.Rule == rule && holds(l.Folders, folder)
	})
}

// standing is the entries of a package as the project's decisions leave them in its folder, and of each key the rules
// that a decision took away, by what took them.
func standing(req wire.BuildRequest, pkg wire.BuildPackage, missed *notDone) ([]wire.BuildEntry, map[string]map[string][]string) {
	var out []wire.BuildEntry
	gone := map[string]map[string][]string{}
	for _, e := range pkg.Entries {
		var live []string
		for _, rule := range e.Rules {
			what := removed(req, rule, pkg.Folder)
			if what == "" {
				live = append(live, rule)
				continue
			}
			if gone[e.Key] == nil {
				gone[e.Key] = map[string][]string{}
			}
			gone[e.Key][what] = append(gone[e.Key][what], rule)
		}
		if len(e.Rules) > 0 && len(live) == 0 {
			continue
		}
		for _, c := range req.Changed {
			if c.Key != e.Key || c.Target != e.Target || !slices.Contains(live, c.Rule) || !holds(c.Folders, pkg.Folder) {
				continue
			}
			// compare gives the options object as the value of a line, so a changed object is the rule's options
			if !bytes.HasPrefix(bytes.TrimSpace(c.Value), []byte("{")) {
				missed.add([]string{c.Rule}, whatChange, named(pkg.Folder), "an html-validate rule has no value beside its options")
				continue
			}
			e.Options = json.RawMessage(c.Value)
		}
		// an entry goes to warning where every rule that needs it does
		quiet := slices.DeleteFunc(slices.Clone(live), func(rule string) bool { return !levelled(req, rule, wire.SetWarn, pkg.Folder) })
		switch {
		case len(quiet) == 0 || e.Off || e.Trial || e.Severity == wire.SeverityWarning:
		case len(quiet) == len(live):
			e.Severity = wire.SeverityWarning
		default:
			missed.add(quiet, whatWarn, named(pkg.Folder), e.Key+" stays an error for another rule")
		}
		e.Rules = live
		out = append(out, e)
	}
	return out, gone
}

func warns(e wire.BuildEntry) bool { return e.Trial || e.Severity == wire.SeverityWarning }

func sameJSON(a, b []byte) bool {
	var x, y any
	if len(a) == 0 || len(b) == 0 || json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return bytes.Equal(a, b)
	}
	return reflect.DeepEqual(x, y)
}

// joined is the one setting of a key that two or more sets of files hold: on wins over off, an error over a warning,
// and options over none. What one of them asked differently is named.
func joined(entries []wire.BuildEntry, folder string, missed *notDone) wire.BuildEntry {
	on := slices.DeleteFunc(slices.Clone(entries), func(e wire.BuildEntry) bool { return e.Off })
	if len(on) == 0 {
		return entries[0]
	}
	out := on[0]
	if i := slices.IndexFunc(on, func(e wire.BuildEntry) bool { return len(e.Options) > 0 }); i >= 0 {
		out = on[i]
	}
	for _, e := range entries {
		if e.Off {
			missed.add(e.Rules, whatEntry, named(folder), e.Key+" stays on for another rule")
		} else if !sameJSON(e.Options, out.Options) {
			missed.add(e.Rules, whatEntry, named(folder), "html-validate holds one setting of "+e.Key+" here, and it is another rule's")
		}
	}
	if i := slices.IndexFunc(on, func(e wire.BuildEntry) bool { return !warns(e) }); i >= 0 {
		out.Trial, out.Severity = false, wire.SeverityError
		for _, e := range on {
			if warns(e) {
				missed.add(e.Rules, whatWarn, named(folder), e.Key+" stays an error for another rule")
			}
		}
	}
	return out
}

// held is a key as html-validate holds it in a package: its setting, and every rule behind it.
type held struct {
	setting any
	rules   []string
}

// union is a with what b holds besides.
func union(a, b []string) []string {
	for _, one := range b {
		if !slices.Contains(a, one) {
			a = append(a, one)
		}
	}
	return a
}

// packageRules is the rules of the config of one package.
func packageRules(req wire.BuildRequest, pkg wire.BuildPackage, missed *notDone) (map[string]held, error) {
	entries, gone := standing(req, pkg, missed)
	var keys []string
	byKey := map[string][]wire.BuildEntry{}
	for _, e := range entries {
		if _, ok := byKey[e.Key]; !ok {
			keys = append(keys, e.Key)
		}
		byKey[e.Key] = append(byKey[e.Key], e)
		// there is no setting for some files: the entry holds in every file of the package, and that is said
		if len(e.Files) > 0 {
			missed.add(e.Rules, whatFiles, named(pkg.Folder), oneConfig+", so it holds in every file")
		}
		if len(e.Exempt) > 0 {
			missed.add(e.Rules, whatExempt, named(pkg.Folder), oneConfig+", so it holds in the exempt files too")
		}
	}
	rules := map[string]held{}
	for _, key := range keys {
		e := joined(byKey[key], pkg.Folder, missed)
		if !e.Off {
			for what, out := range gone[key] {
				missed.add(out, what, named(pkg.Folder), key+" stays on for another rule that needs it")
			}
		}
		setting, err := ruleSetting(e.PresetEntry, "/entries")
		if err != nil {
			return nil, err
		}
		var behind []string
		for _, one := range byKey[key] {
			if !one.Off {
				behind = union(behind, one.Rules)
			}
		}
		rules[key] = held{setting, behind}
	}
	return rules, nil
}

// keptOn is the rules behind a key that a package sets on over the folders above, which hold it on too. A rule of
// theirs that a decision takes out of the package cannot go, and is named.
func keptOn(req wire.BuildRequest, key string, mine, above []string, folder string, missed *notDone) []string {
	for _, rule := range above {
		if what := removed(req, rule, folder); what != "" {
			missed.add([]string{rule}, what, named(folder), key+" stays on for another rule that needs it")
		}
	}
	return union(mine, above)
}

// inherit is a key the folders above hold and a package does not ask. Where decisions take every rule of it out of the
// package it is switched off; else it stays, and what was to go is named.
func inherit(req wire.BuildRequest, key string, rules []string, folder string, mine map[string]held, missed *notDone) {
	gone := map[string]string{}
	for _, rule := range rules {
		if what := removed(req, rule, folder); what != "" {
			gone[rule] = what
		}
	}
	if len(gone) > 0 && len(gone) == len(rules) {
		mine[key] = held{setting: "off"}
		return
	}
	for _, rule := range rules {
		if what, ok := gone[rule]; ok {
			missed.add([]string{rule}, what, named(folder), key+" stays on for another rule that needs it")
			continue
		}
		missed.add([]string{rule}, whatExempt, named(folder), "html-validate reads the config of the folder above too, so its "+key+" holds here")
	}
}

// decidedBelow names each decision of a folder below a package that is no package itself: the package's one config
// holds there as above it.
func decidedBelow(req wire.BuildRequest, missed *notDone) {
	say := func(rule, what string, folders []string) {
		for _, f := range folders {
			var in *wire.BuildPackage
			for i, pkg := range req.Packages {
				if under(f, pkg.Folder) && (in == nil || len(pkg.Folder) > len(in.Folder)) {
					in = &req.Packages[i]
				}
			}
			if in == nil || in.Folder == f {
				continue
			}
			if slices.ContainsFunc(in.Entries, func(e wire.BuildEntry) bool { return !e.Off && slices.Contains(e.Rules, rule) }) {
				missed.add([]string{rule}, what, []string{f}, oneConfig+", so the rule holds here as above")
			}
		}
	}
	for _, d := range req.LeftOut {
		say(d.Rule, whatLeft, d.Folders)
	}
	for _, l := range req.Level {
		switch l.Level {
		case wire.SetReport:
			say(l.Rule, whatReport, l.Folders)
		case wire.SetWarn:
			say(l.Rule, whatWarn, l.Folders)
		}
	}
	for _, c := range req.Changed {
		say(c.Rule, whatChangeFolder, c.Folders)
	}
}

// written is the text of a built file: the mark on the first line, then the config as a module.
func written(mark string, config map[string]any) (string, error) {
	// each of these ends a line of JavaScript, and what follows the mark would be code
	if strings.ContainsAny(mark, "\r\n\u2028\u2029") {
		return "", plugin.Refusedf("/mark", "the mark is one line")
	}
	body, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return "", plugin.Refusedf("/packages", "an entry's options are no JSON: %v", err)
	}
	if err := refuseProto(body); err != nil {
		return "", err
	}
	head := ""
	if mark != "" {
		head = "// " + mark + "\n"
	}
	return head + "export default " + string(body) + ";\n", nil
}

// shownFile is the second file, which html-validate never loads: the rules at report, and the values that wait for a
// person.
func shownFile(req wire.BuildRequest, alone bool) (string, error) {
	report := []wire.RuleLevel{}
	for _, l := range req.Level {
		if l.Level == wire.SetReport {
			report = append(report, l)
		}
	}
	// alone: no config is written, and a build answers at least one file.
	if !alone && len(report)+len(req.Shown) == 0 {
		return "", nil
	}
	b, err := json.MarshalIndent(struct {
		Report []wire.RuleLevel  `json:"report"`
		Shown  []wire.RuleChange `json:"shown"`
	}{report, append([]wire.RuleChange{}, req.Shown...)}, "", "  ")
	if err != nil {
		return "", plugin.Bugf("the shown file does not marshal: %v", err)
	}
	return string(b) + "\n", nil
}

// flatConfig is a flat config among the project's own files, "" where there is none. html-validate then reads no
// .htmlvalidate.* file.
func flatConfig(own []wire.File) string {
	for _, f := range own {
		if strings.HasPrefix(path.Base(f.Path), "html-validate.config.") {
			return f.Path
		}
	}
	return ""
}

// Build is the config of each package, the line that names it and what is only shown.
func (HTMLValidate) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}}
	missed := &notDone{list: []wire.NotDone{}}
	for _, c := range req.Changed {
		if !slices.ContainsFunc(req.Packages, func(pkg wire.BuildPackage) bool {
			return slices.ContainsFunc(pkg.Entries, func(e wire.BuildEntry) bool {
				return e.Key == c.Key && e.Target == c.Target && slices.Contains(e.Rules, c.Rule)
			})
		}) {
			missed.add([]string{c.Rule}, whatChangeFolder, c.Folders, "no entry of "+c.Key+" holds the rule")
		}
	}
	order := make([]int, len(req.Packages))
	for i, pkg := range req.Packages {
		order[i] = i
		if err := refused(i, pkg.Entries); err != nil {
			return wire.BuildResponse{}, err
		}
	}
	// a folder's parents sort before it
	slices.SortFunc(order, func(a, b int) int { return strings.Compare(req.Packages[a].Folder, req.Packages[b].Folder) })
	// what html-validate holds in each package written so far: its config over those of the folders above
	effective := map[string]map[string]held{}
	flat := flatConfig(req.Own)
	for _, i := range order {
		pkg := req.Packages[i]
		mine, err := packageRules(req, pkg, missed)
		if err != nil {
			return wire.BuildResponse{}, err
		}
		above, inherits := "", false
		for folder := range effective {
			if folder != pkg.Folder && under(pkg.Folder, folder) && (!inherits || len(folder) > len(above)) {
				above, inherits = folder, true
			}
		}
		// html-validate merges the configs of the folders above. What a decision takes out of this package is switched
		// off here; what the package does not ask stays as above, and is said.
		here := map[string]held{}
		if inherits {
			maps.Copy(here, effective[above])
		}
		for _, key := range slices.Sorted(maps.Keys(here)) {
			if here[key].setting == "off" {
				continue
			}
			if one, asked := mine[key]; asked {
				if one.setting != "off" {
					mine[key] = held{one.setting, keptOn(req, key, one.rules, here[key].rules, pkg.Folder, missed)}
				}
				continue
			}
			inherit(req, key, here[key].rules, pkg.Folder, mine, missed)
		}
		if len(mine) == 0 {
			continue
		}
		maps.Copy(here, mine)
		effective[pkg.Folder] = here
		rules := map[string]any{}
		for key, one := range mine {
			rules[key] = one.setting
		}
		config := map[string]any{"rules": rules}
		// root stops html-validate taking a config from a folder above the project's
		if pkg.Folder == "" {
			config["root"] = true
		}
		text, err := written(req.Mark, config)
		if err != nil {
			return wire.BuildResponse{}, err
		}
		out.Files = append(out.Files, wire.BuiltFile{Path: path.Join(pkg.Folder, builtName), Text: text, Role: wire.RoleBuilt, Folder: pkg.Folder})
		if flat == "" {
			out.Lines = append(out.Lines, wire.AddLine{Folder: pkg.Folder, File: ownFile(req.Own, pkg.Folder), At: "/extends", Form: wire.FormList, Target: target(pkg.Folder)})
			continue
		}
		for _, e := range pkg.Entries {
			missed.add(e.Rules, whatEntry, named(pkg.Folder), "html-validate reads the flat config "+flat+" and no .htmlvalidate.* file, so no line is added")
		}
	}
	decidedBelow(req, missed)
	shown, err := shownFile(req, len(out.Files) == 0)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	if shown != "" {
		out.Files = append(out.Files, wire.BuiltFile{Path: shownName, Text: shown, Role: wire.RoleShown})
	}
	out.NotDone = missed.list
	return out, nil
}
