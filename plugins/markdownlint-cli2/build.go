package main

import (
	"encoding/json"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Build writes one shared rules file, which the project's own config names by extends. markdownlint holds one setting
// of a rule for every file, so what is asked for some folders only is not done, and said. gragas settles everything
// before the call.

const (
	shownName  = "shown.json"
	presetsDir = ".gragas/presets/markdownlint-cli2"
	// builtPath is where the built file lies in the project.
	builtPath = presetsDir + "/" + presetName
	// whatEntry, whatWarn and whatChange are the parts of a rule that may not be done.
	whatEntry        = "the entry"
	whatWarn         = "the warning level"
	whatChange       = "change"
	whatChangeFolder = "change-folder"
)

// everywhere is whether a decision is of the whole project.
func everywhere(folders []string) bool {
	return len(folders) == 0 || slices.Contains(folders, "")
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

// Build is the shared rules file of the root package's entries, the line that names it and what is only shown.
func (Markdownlint) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}}
	missed := &notDone{list: []wire.NotDone{}}

	// a rule at report is in no built file, as a rule left out is
	var left []string
	var report []wire.RuleLevel
	for _, l := range req.LeftOut {
		if everywhere(l.Folders) {
			left = append(left, l.Rule)
		} else {
			missed.add([]string{l.Rule}, "leaving out", l.Folders, "markdownlint reads one config for every file")
		}
	}
	for _, l := range req.Level {
		if l.Level != wire.SetReport {
			continue
		}
		report = append(report, l)
		if everywhere(l.Folders) {
			left = append(left, l.Rule)
		} else {
			missed.add([]string{l.Rule}, "the report level", l.Folders, "markdownlint reads one config for every file")
		}
	}

	// each package's entries are rendered once as they were sent, so that a refusal points at the entry it is of
	root := map[string]wire.BuildEntry{}
	var keys []string
	for i, pkg := range req.Packages {
		if _, err := rulesFile(req.Mark, plainEntries(pkg.Entries)); err != nil {
			return wire.BuildResponse{}, ofPackage(i, err)
		}
		if pkg.Folder != "" {
			continue
		}
		for _, e := range pkg.Entries {
			// one key is an entry for each set of files its rules hold in, and the file has one setting for them all
			if held, has := root[e.Key]; has {
				root[e.Key] = joined(held, e, missed)
			} else {
				keys = append(keys, e.Key)
				root[e.Key] = e
			}
			if len(e.Files) > 0 {
				missed.add(e.Rules, "files", nil, "markdownlint has no files of a rule, so it holds in every file")
			}
			if len(e.Exempt) > 0 {
				missed.add(e.Rules, "exempt", nil, "markdownlint has no exempt files of a rule, so it holds in every file")
			}
		}
	}
	for _, pkg := range req.Packages {
		if pkg.Folder == "" {
			continue
		}
		has := map[string]bool{}
		for _, e := range pkg.Entries {
			has[e.Key] = true
			if !slices.ContainsFunc(rootEntries(req.Packages), func(r wire.BuildEntry) bool { return reflect.DeepEqual(r, e) }) {
				missed.add(e.Rules, whatEntry, []string{pkg.Folder}, "one shared file holds for the whole project, and it is the root's")
			}
		}
		for _, key := range keys {
			if !has[key] && !allLeft(root[key].Rules, left) {
				missed.add(root[key].Rules, "exempt", []string{pkg.Folder}, "the root's rule holds in this folder too")
			}
		}
	}

	for _, c := range req.Changed {
		if !slices.ContainsFunc(req.Packages, func(pkg wire.BuildPackage) bool {
			return slices.ContainsFunc(pkg.Entries, func(e wire.BuildEntry) bool {
				return e.Key == c.Key && e.Target == c.Target && slices.Contains(e.Rules, c.Rule)
			})
		}) {
			missed.add([]string{c.Rule}, whatChangeFolder, c.Folders, "no entry of "+c.Key+" holds the rule")
		}
	}

	var entries []wire.PresetEntry
	for _, key := range keys {
		e := root[key]
		var out []string
		for _, rule := range e.Rules {
			if slices.Contains(left, rule) {
				out = append(out, rule)
			}
		}
		if allLeft(e.Rules, left) {
			continue
		}
		missed.add(out, "leaving out", nil, key+" stays for another rule that needs it")
		var warned []string
		for _, l := range req.Level {
			if l.Level != wire.SetWarn || !slices.Contains(e.Rules, l.Rule) {
				continue
			}
			if everywhere(l.Folders) {
				warned = append(warned, l.Rule)
			} else {
				missed.add([]string{l.Rule}, whatWarn, l.Folders, "markdownlint reads one config for every file")
			}
		}
		// an entry has one level: it goes to warning where every rule that needs it does
		others := slices.DeleteFunc(slices.Clone(e.Rules), func(rule string) bool {
			return slices.Contains(warned, rule) || slices.Contains(left, rule)
		})
		switch {
		case len(warned) == 0 || e.Severity == wire.SeverityWarning:
		case len(others) == 0:
			e.Severity = wire.SeverityWarning
		default:
			missed.add(warned, whatWarn, nil, key+" stays an error for another rule")
		}
		for _, c := range req.Changed {
			if c.Key == key && c.Target == e.Target && slices.Contains(e.Rules, c.Rule) {
				missed.add([]string{c.Rule}, whatChange, c.Folders, "a markdownlint rule has no value beside its options")
			}
		}
		entries = append(entries, e.PresetEntry)
	}

	text, err := rulesFile(req.Mark, entries)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	out.Files = append(out.Files, wire.BuiltFile{Path: presetName, Text: text, Role: wire.RoleBuilt})

	line, why := extendsLine(req.Own)
	if why == "" {
		out.Lines = append(out.Lines, line)
	} else {
		for _, e := range entries {
			i := slices.Index(keys, e.Key)
			missed.add(root[keys[i]].Rules, whatEntry, nil, why)
		}
	}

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

// rootEntries is the entries of the root package.
func rootEntries(packages []wire.BuildPackage) []wire.BuildEntry {
	var out []wire.BuildEntry
	for _, pkg := range packages {
		if pkg.Folder == "" {
			out = append(out, pkg.Entries...)
		}
	}
	return out
}

// joined is two entries of one key as the one setting the file holds, with the rules of both. An entry that is on wins
// over one that is off, and it is the stricter of the two levels; what one of them asked differently is named.
func joined(a, b wire.BuildEntry, missed *notDone) wire.BuildEntry {
	if a.Off != b.Off {
		on, off := a, b
		if a.Off {
			on, off = b, a
		}
		missed.add(off.Rules, whatEntry, nil, a.Key+" stays on for another rule")
		return on
	}
	if !reflect.DeepEqual(a.Value, b.Value) || !reflect.DeepEqual(a.Options, b.Options) {
		missed.add(b.Rules, whatEntry, nil, "markdownlint holds one setting of "+a.Key+", and it is another rule's")
	}
	out := a
	warns := func(e wire.BuildEntry) bool { return e.Trial || e.Severity == wire.SeverityWarning }
	out.Trial = a.Trial && b.Trial
	switch {
	case warns(a) != warns(b):
		softer := a
		if warns(b) {
			softer = b
		}
		missed.add(softer.Rules, whatWarn, nil, a.Key+" stays an error for another rule")
		out.Severity = wire.SeverityError
	case warns(a) && !out.Trial && a.Severity != b.Severity:
		out.Severity = wire.SeverityWarning
	}
	out.Rules = slices.Concat(a.Rules, b.Rules)
	slices.Sort(out.Rules)
	out.Rules = slices.Compact(out.Rules)
	return out
}

// extendsLine is the line that names the built file in the config that wins, or why no line can be added.
func extendsLine(own []wire.File) (wire.AddLine, string) {
	line := wire.AddLine{File: ".markdownlint.jsonc", At: "/extends", Form: wire.FormString, Target: builtPath}
	f, i, found := winningConfig(own, "")
	if !found {
		return line, ""
	}
	line.File = f.Path
	if strings.Contains(f.Path, ".markdownlint-cli2.") {
		line.At = "/config/extends"
	}
	p, err := parseConfig(wire.Config{Path: f.Path, Data: &f.Data}, i, "")
	switch {
	case err != nil:
		return line, f.Path + " is not read, so no line is added to it"
	case p.extends != "" && !namesBuilt(p):
		return line, f.Path + " already extends " + p.extends + ", and a config extends one file"
	}
	return line, ""
}

// winningConfig is the own file whose rules count in folder ("" is the root), and where it stands among the own files: a
// .markdownlint.* file overrides the config object of a .markdownlint-cli2.* file beside it, and of each kind the
// tool reads the first it finds.
func winningConfig(own []wire.File, folder string) (wire.File, int, bool) {
	for _, name := range slices.Concat(discovered[cli2Names:], discovered[:cli2Names]) {
		if i := slices.IndexFunc(own, func(f wire.File) bool { return f.Path == path.Join(folder, name) }); i >= 0 {
			return own[i], i, true
		}
	}
	return wire.File{}, 0, false
}

// namesBuilt is whether a config's extends names the built file.
func namesBuilt(p parsed) bool {
	return p.extends != "" && strings.TrimPrefix(p.extends, "./") == builtPath
}

func plainEntries(entries []wire.BuildEntry) []wire.PresetEntry {
	var out []wire.PresetEntry
	for _, e := range entries {
		out = append(out, e.PresetEntry)
	}
	return out
}

// allLeft is whether every rule of an entry is left out, so that it is not written.
func allLeft(rules, left []string) bool {
	return len(rules) > 0 && !slices.ContainsFunc(rules, func(r string) bool { return !slices.Contains(left, r) })
}

// ofPackage moves a refusal of one package's entries to where they stand in the request.
func ofPackage(i int, err error) error {
	if refused, ok := err.(*wire.Error); ok {
		if at, under := strings.CutPrefix(refused.Path, "/entries/"); under {
			moved := *refused
			moved.Path = "/packages/" + strconv.Itoa(i) + "/entries/" + at
			return &moved
		}
	}
	return err
}
