package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Vitest provides build and compare.
type Vitest struct{ plugin.Unsupported }

// The entries, each a setting of the config's test object.
const (
	passKey     = "passWithNoTests"
	providerKey = "coverage.provider"
	globalsKey  = "globals"
)

// defaults are what Vitest takes for a setting a config does not name, the same in 3, 4 and 5.
var defaults = map[string]any{passKey: false, providerKey: "v8", globalsKey: false}

// builtName is the reference file Build writes.
const builtName = "vitest.yaml"

const header = "# Vitest does not read this file. It holds what the rules ask of the project's own config, which gragas\n" +
	"# reads as text and compares with it.\n"

// setting is the value an entry asks, and the rules that ask it, each with the folders it holds in.
type setting struct {
	value any
	rules map[string][]string
}

func add(rules map[string][]string, rule, folder string) {
	if !slices.Contains(rules[rule], folder) {
		rules[rule] = append(rules[rule], folder)
	}
}

// read is what the entries ask. An entry that is off asks nothing, and one with no value is listed in blank.
func read(packages []wire.BuildPackage) (w map[string]*setting, blank []wire.NotDone, err error) {
	w = map[string]*setting{}
	for i, pkg := range packages {
		for j, e := range pkg.Entries {
			at := fmt.Sprintf("/packages/%d/entries/%d", i, j)
			if _, ok := defaults[e.Key]; !ok {
				return nil, nil, plugin.Refusedf(at+"/key", "the vitest plugin has the entries %s, not %q", strings.Join(slices.Sorted(maps.Keys(defaults)), ", "), e.Key)
			}
			if o := strings.TrimSpace(string(e.Options)); o != "" && o != "null" {
				return nil, nil, plugin.Refusedf(at+"/options", "%s has no options", e.Key)
			}
			if e.Off {
				continue
			}
			if v := strings.TrimSpace(string(e.Value)); v == "" || v == "null" {
				for _, r := range e.Rules {
					blank = append(blank, wire.NotDone{Rule: r, What: "value", Folders: []string{pkg.Folder}, Why: "the entry " + e.Key + " has no value, so nothing is compared"})
				}
				continue
			}
			var v any
			err := json.Unmarshal(e.Value, &v)
			_, isBool := v.(bool)
			name, _ := v.(string)
			if e.Key == providerKey && (err != nil || name == "") {
				return nil, nil, plugin.Refusedf(at+"/value", "%s takes a provider's name", e.Key)
			}
			if e.Key != providerKey && (err != nil || !isBool) {
				return nil, nil, plugin.Refusedf(at+"/value", "%s takes true or false", e.Key)
			}
			s := w[e.Key]
			if s == nil {
				s = &setting{value: v, rules: map[string][]string{}}
				w[e.Key] = s
			}
			if s.value != v {
				return nil, nil, plugin.Refusedf(at+"/value", "%s is given two values", e.Key)
			}
			for _, r := range e.Rules {
				add(s.rules, r, pkg.Folder)
			}
		}
	}
	return w, blank, nil
}

// asked is every rule of the settings, with its folders.
func asked(w map[string]*setting) map[string][]string {
	out := map[string][]string{}
	for _, key := range slices.Sorted(maps.Keys(w)) {
		for r, folders := range w[key].rules {
			for _, f := range folders {
				add(out, r, f)
			}
		}
	}
	return out
}

// Build writes the reference file. It judges no run, which each rule's not_done says.
func (Vitest) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	// gragas sends the file build.own names. To build without it would drop the project's lines and say nothing.
	if len(req.Own) > 0 {
		return wire.BuildResponse{}, plugin.Refusedf("/own/0", "the plugin takes no lines of a project's own yet: delete project.yaml")
	}
	w, notDone, err := read(req.Packages)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	values := map[string]any{}
	for key, s := range w {
		values["test."+key] = s.value
	}
	text, err := json.Marshal(values)
	if err != nil {
		return wire.BuildResponse{}, plugin.Bugf("the reference file did not encode: %v", err)
	}
	rules := asked(w)
	for _, r := range slices.Sorted(maps.Keys(rules)) {
		notDone = append(notDone, wire.NotDone{Rule: r, What: "run", Folders: rules[r], Why: "no run of Vitest is judged: the project's config is read as text; a flag on the command and the config of a project or a workspace are not seen"})
		if slices.ContainsFunc(req.Changed, func(c wire.RuleChange) bool { return c.Rule == r }) {
			notDone = append(notDone, wire.NotDone{Rule: r, What: "value", Folders: rules[r], Why: "the plugin takes no value from a project"})
		}
	}
	if notDone == nil {
		notDone = []wire.NotDone{}
	}
	return wire.BuildResponse{Files: []wire.BuiltFile{{Path: builtName, Text: header + string(text) + "\n", Role: wire.RoleBuilt}},
		Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: notDone}, nil
}
