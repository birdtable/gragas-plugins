package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	yaml "go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const (
	// anyRef is the one option of the plugin, of unpinned-uses: the paths a workflow may use at any ref.
	anyRef   = "any-ref"
	unpinned = "unpinned-uses"
)

// remapped is the severity the config writes for an entry's. An error is what a finding is without one.
var remapped = map[wire.Severity]string{wire.SeverityError: "", wire.SeverityWarning: "low", wire.SeverityInfo: "informational"}

// Build writes zizmor.yml from the entries of every package, with the project's own file merged over it: an entry off
// disables its audit, a severity under error remaps it, and the any-ref list of unpinned-uses becomes its policies.
// zizmor reads one config for the whole repository, so what is decided of one folder alone is not done.
func (Zizmor) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	// A rule at report is one left out: of the whole project its audit is off, of one folder it is not done.
	left := slices.Clone(req.LeftOut)
	for _, l := range req.Level {
		if l.Level == wire.SetReport {
			left = append(left, wire.RuleLeftOut{Rule: l.Rule, Folders: l.Folders})
		}
	}
	entries, notDone, err := joined(req.Packages, left, req.Level)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	for _, c := range req.Changed {
		if slices.ContainsFunc(entries, func(e wire.PresetEntry) bool { return slices.Contains(e.Rules, c.Rule) }) {
			notDone = append(notDone, wire.NotDone{Rule: c.Rule, What: "value", Folders: append([]string{}, c.Folders...), Why: "a zizmor audit takes no value from a project"})
		}
	}
	rules := map[string]any{}
	for _, e := range entries {
		r, err := written(e, "/packages")
		if err != nil {
			return wire.BuildResponse{}, err
		}
		rules[e.Key] = r
	}
	under, err := encoded(map[string]any{"rules": rules})
	if err != nil {
		return wire.BuildResponse{}, err
	}
	over, err := projectConfig(req.Own)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	out, err := declarative.Merge([]byte(under), over, nil)
	if err != nil {
		return wire.BuildResponse{}, plugin.Refusedf("/own/0", "%v", err)
	}
	if _, err := decode(out); err != nil {
		return wire.BuildResponse{}, plugin.Refusedf("/own/0", "zizmor would not load the config: %v", err)
	}
	return wire.BuildResponse{Files: []wire.BuiltFile{{Path: placedName, Text: string(out), Role: wire.RoleBuilt}},
		Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: notDone}, nil
}

// use is one package's entry of an audit, with its rules that are not left out of the folder.
type use struct {
	at, folder string
	entry      wire.BuildEntry
	live       []string
	severity   wire.Severity
}

// joined is one entry for each audit of the packages: on where a package has it on, at the strictest severity of
// those, and with the any-ref paths all of them allow. A rule on trial, or set to warn, is a warning.
func joined(packages []wire.BuildPackage, left []wire.RuleLeftOut, level []wire.RuleLevel) ([]wire.PresetEntry, []wire.NotDone, error) {
	uses := map[string][]use{}
	notDone := []wire.NotDone{}
	for i, pkg := range packages {
		in := func(folders []string) bool { return len(folders) == 0 || slices.Contains(folders, pkg.Folder) }
		for j, e := range pkg.Entries {
			u := use{at: fmt.Sprintf("/packages/%d/entries/%d", i, j), folder: pkg.Folder, entry: e, severity: e.Severity}
			if _, err := written(e.PresetEntry, u.at); err != nil {
				return nil, nil, err
			}
			warned := 0
			for _, rule := range e.Rules {
				if slices.ContainsFunc(left, func(d wire.RuleLeftOut) bool { return d.Rule == rule && in(d.Folders) }) {
					continue
				}
				u.live = append(u.live, rule)
				if slices.ContainsFunc(level, func(l wire.RuleLevel) bool { return l.Rule == rule && l.Level == wire.SetWarn && in(l.Folders) }) {
					warned++
				}
			}
			lower := e.Trial || warned > 0 && warned == len(u.live)
			if lower && rank(u.severity) > rank(wire.SeverityWarning) {
				u.severity = wire.SeverityWarning
			}
			if warned > 0 && !lower {
				notDone = append(notDone, forRules(u.live, "level", pkg.Folder, e.Key+" has one severity, and another of its rules keeps it")...)
			}
			if len(e.Exempt) > 0 {
				notDone = append(notDone, forRules(u.live, "exempt", pkg.Folder, "zizmor's config exempts no files of "+e.Key+" by a pattern")...)
			}
			uses[e.Key] = append(uses[e.Key], u)
		}
	}
	entries := []wire.PresetEntry{}
	for _, key := range slices.Sorted(maps.Keys(uses)) {
		out := wire.PresetEntry{Key: key, Target: "source", Off: true}
		var paths []string
		first := true
		differ := false
		for _, u := range uses[key] {
			out.Rules = append(out.Rules, u.entry.Rules...)
			if u.entry.Off || len(u.live) == 0 {
				continue
			}
			if out.Off || rank(u.severity) > rank(out.Severity) {
				out.Off, out.Severity = false, u.severity
			}
			theirs, err := listed(u.entry.PresetEntry, u.at+"/options")
			if err != nil {
				return nil, nil, err
			}
			if first {
				paths, first = theirs, false
				continue
			}
			kept := slices.DeleteFunc(slices.Clone(paths), func(p string) bool { return !slices.Contains(theirs, p) })
			differ = differ || len(kept) != len(paths) || len(kept) != len(theirs)
			paths = kept
		}
		slices.Sort(out.Rules)
		out.Rules = slices.Compact(out.Rules)
		if !out.Off {
			for _, u := range uses[key] {
				if u.entry.Off || len(u.live) == 0 {
					notDone = append(notDone, forRules(u.entry.Rules, "leave-out", u.folder, "zizmor has one config for the repository, and "+key+" stays on for another folder or rule")...)
				}
				if differ && !u.entry.Off {
					notDone = append(notDone, forRules(u.live, "value", u.folder, "the folders list different paths for "+key+", and the config allows those all of them list")...)
				}
			}
		}
		if len(paths) > 0 {
			options, err := json.Marshal(map[string][]string{anyRef: paths})
			if err != nil {
				return nil, nil, plugin.Bugf("the options of %s did not encode: %v", key, err)
			}
			out.Options = options
		}
		entries = append(entries, out)
	}
	return entries, notDone, nil
}

func forRules(rules []string, what, folder, why string) []wire.NotDone {
	var out []wire.NotDone
	for _, r := range rules {
		out = append(out, wire.NotDone{Rule: r, What: what, Folders: []string{folder}, Why: why})
	}
	return out
}

// written is the config's rule of one entry.
func written(e wire.PresetEntry, at string) (map[string]any, error) {
	if _, ok := slices.BinarySearch(audits, e.Key); !ok {
		return nil, plugin.Refusedf(at+"/key", "zizmor 1.32.0 has no audit %q", e.Key)
	}
	if given(e.Value) {
		return nil, plugin.Refusedf(at+"/value", "a zizmor entry takes no value: an ignore is the project's own, and %s has one", e.Key)
	}
	paths, err := listed(e, at+"/options")
	if err != nil {
		return nil, err
	}
	r := map[string]any{}
	if e.Off {
		r["disable"] = true
		return r, nil
	}
	severity, ok := remapped[e.Severity]
	if !ok {
		return nil, plugin.Refusedf(at+"/severity", "%q is not a severity", e.Severity)
	}
	if severity != "" {
		r["remap"] = map[string]any{"severity": severity}
	}
	// The strict form is written too, so that it is not left to the tool's default.
	if e.Key == unpinned {
		policies := map[string]string{"*": "hash-pin"}
		for _, p := range paths {
			policies[p] = "ref-pin"
		}
		r["config"] = map[string]any{"policies": policies}
	}
	return r, nil
}

// listed is the entry's any-ref list. No options, no list and an empty list are the strict form.
func listed(e wire.PresetEntry, at string) ([]string, error) {
	if !given(e.Options) {
		return nil, nil
	}
	var options map[string][]*string
	if err := json.Unmarshal([]byte(e.Options), &options); err != nil {
		return nil, plugin.Refusedf(at, "the options of %s are an object that holds a list of paths under %s", e.Key, anyRef)
	}
	for name := range options {
		if name != anyRef || e.Key != unpinned {
			return nil, plugin.Refusedf(at, "%s has no option %q", e.Key, name)
		}
	}
	out := []string{}
	seen := map[string]bool{}
	for i, p := range options[anyRef] {
		at := fmt.Sprintf("%s/%s/%d", at, anyRef, i)
		if p == nil {
			return nil, plugin.Refusedf(at, "a path is empty")
		}
		if why := noExactPath(*p); why != "" {
			return nil, plugin.Refusedf(at, "%q %s: a path is owner/repository/path to one workflow or action", *p, why)
		}
		// GitHub reads an owner and a repository in any case.
		if folded := strings.ToLower(*p); seen[folded] {
			return nil, plugin.Refusedf(at, "%q is listed twice", *p)
		} else {
			seen[folded] = true
		}
		out = append(out, *p)
	}
	return out, nil
}

// noExactPath is why a line is not the path of one workflow or action, or "".
func noExactPath(p string) string {
	switch {
	case p == "":
		return "is empty"
	case strings.Contains(p, "*"):
		return "has a wildcard"
	case strings.Contains(p, "@"):
		return "names a ref"
	case strings.ContainsFunc(p, func(r rune) bool { return r <= ' ' || r > '~' || r == '\\' }):
		return "has a character no such path has"
	}
	parts := strings.Split(p, "/")
	switch {
	case slices.ContainsFunc(parts, func(s string) bool { return s == "" || s == "." || s == ".." }):
		return "has an empty or a dot segment"
	case len(parts) == 1:
		return "is an owner alone"
	case len(parts) == 2:
		return "is a repository alone"
	}
	return ""
}

// projectConfig is the project's own config as JSON, {} for none.
func projectConfig(own []wire.File) ([]byte, error) {
	if len(own) == 0 {
		return []byte("{}"), nil
	}
	if len(own) > 1 {
		return nil, plugin.Refusedf("/own", "zizmor reads one config, and %d files of the project's own were sent", len(own))
	}
	raw := own[0].Data.Raw()
	if _, err := decode(raw); err != nil {
		return nil, plugin.Refusedf("/own/0", "zizmor would not load the config: %v", err)
	}
	var tree map[string]any
	if err := yaml.NewDecoder(bytes.NewReader(raw)).Decode(&tree); err != nil && !errors.Is(err, io.EOF) {
		return nil, plugin.Refusedf("/own/0", "the file did not read")
	}
	if tree == nil {
		return []byte("{}"), nil
	}
	dropNulls(tree)
	out, err := encoded(tree)
	if err != nil {
		return nil, err
	}
	return []byte(out), nil
}

// dropNulls takes out each member that says null, which would else take the built member away without a word.
func dropNulls(m map[string]any) {
	for k, v := range m {
		if v == nil {
			delete(m, k)
		} else if under, ok := v.(map[string]any); ok {
			dropNulls(under)
		}
	}
}

func rank(s wire.Severity) int {
	return slices.Index([]wire.Severity{wire.SeverityInfo, wire.SeverityWarning, wire.SeverityError}, s)
}

func encoded(v any) (string, error) {
	out, err := json.Marshal(v)
	if err != nil {
		return "", plugin.Refusedf("/own/0", "the file cannot be written as JSON: %v", err)
	}
	return string(out) + "\n", nil
}

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}
