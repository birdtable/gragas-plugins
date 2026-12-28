package main

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// An override's setting of a shared rule takes the place of the whole of it: Stylelint merges nothing. So an override
// holds the parts of every file beside its own. Its `files` is a list of which one has to match, so no override names
// the files that two groups both hold, or those of a group within a folder.

// sets is the shared rule an entry sets, "" for any other, and whether it sets a part of it.
func sets(key string) (rule string, isPart bool) {
	rule, _, isPart = strings.Cut(key, ":")
	if sharedRules[rule] == "" {
		return "", false
	}
	return rule, isPart
}

// entriesOf is the entries of a group that set a shared rule, whole or a part of it.
func entriesOf(g group, rule string) []wire.PresetEntry {
	return slices.DeleteFunc(slices.Clone(g.entries), func(e wire.PresetEntry) bool { r, _ := sets(e.Key); return r != rule })
}

// parted is the shared rules that the groups set a part of.
func parted(groups ...group) []string {
	var out []string
	for _, g := range groups {
		for _, e := range g.entries {
			if rule, isPart := sets(e.Key); isPart {
				out = append(out, rule)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// clash reports whether two parts cannot be one setting: two severities, or one property with two values. A part that is
// off, or on trial beside one that is not, is in no setting.
func clash(a, b wire.PresetEntry) bool {
	if a.Off || b.Off || a.Trial != b.Trial {
		return false
	}
	if !a.Trial && (a.Severity == wire.SeverityWarning) != (b.Severity == wire.SeverityWarning) {
		return true
	}
	var x, y map[string]any
	// a value that is no object is refused where it is written
	if json.Unmarshal(a.Value, &x) != nil || json.Unmarshal(b.Value, &y) != nil {
		return false
	}
	for property, value := range x {
		if other, ok := y[property]; ok && !reflect.DeepEqual(value, other) {
			return true
		}
	}
	return false
}

// joined is a group of some files with the parts of every file that its override takes the place of. An entry of one key
// in both is the group's, which states the same rules too where the value is the same.
func (b built) joined(plain, g group) group {
	out := group{files: g.files, exempt: g.exempt}
	folder := b.named(b.req.Packages[b.pkg].Folder)
	mine := parted(g)
	var every []int
	for i, e := range plain.entries {
		rule, isPart := sets(e.Key)
		switch {
		case rule == "":
		case isPart && slices.Contains(mine, rule):
			every = append(every, i)
		case isPart || slices.Contains(mine, rule):
			if len(entriesOf(g, rule)) > 0 {
				b.missed.add(e.Rules, whatEntry, folder, e.Key+" holds in every file, and the setting of "+rule+" for some files takes its place there")
			}
		}
	}
	for i, e := range g.entries {
		_, isPart := sets(e.Key)
		n := slices.IndexFunc(every, func(n int) bool {
			one := plain.entries[n]
			a, _ := sets(one.Key)
			c, _ := sets(e.Key)
			return isPart && a == c && one.Key != e.Key && clash(one, e)
		})
		if n >= 0 {
			b.missed.add(e.Rules, whatEntry, folder, e.Key+" cannot stand in one setting with "+plain.entries[every[n]].Key+", which holds in every file")
			continue
		}
		out.entries, out.at = append(out.entries, e), append(out.at, g.at[i])
	}
	for _, n := range every {
		e := plain.entries[n]
		i := slices.IndexFunc(out.entries, func(o wire.PresetEntry) bool { return o.Key == e.Key })
		if i < 0 {
			out.entries, out.at = append(out.entries, e), append(out.at, plain.at[n])
			continue
		}
		o := out.entries[i]
		missing := slices.DeleteFunc(slices.Clone(e.Rules), func(rule string) bool { return slices.Contains(o.Rules, rule) })
		if o.Off == e.Off && string(o.Value) == string(e.Value) {
			out.entries[i].Rules = append(slices.Clone(o.Rules), missing...)
			continue
		}
		b.missed.add(missing, whatEntry, folder, e.Key+" is stated again for some files, and the setting there is that one")
	}
	return out
}

// overlapping says what is not done where two groups of some files set one shared rule: the later override holds
// where their files meet.
func (b built) overlapping(scoped []group) {
	folder := b.named(b.req.Packages[b.pkg].Folder)
	for _, rule := range parted(scoped...) {
		var holding []group
		for _, g := range scoped {
			if len(entriesOf(g, rule)) > 0 {
				holding = append(holding, g)
			}
		}
		for _, g := range holding[:len(holding)-1] {
			for _, e := range entriesOf(g, rule) {
				if !e.Off {
					b.missed.add(e.Rules, whatEntry, folder, e.Key+" holds in files that may also be those of another setting of "+rule+
						", which takes its place there, and Stylelint cannot name the files of both")
				}
			}
		}
	}
}

// sharedIn sets what the override of a folder below says of the shared rules with parts in some files. Where no such
// part holds there any more, the setting is that of every file. Where one does, the folder cannot have a setting of its
// own without taking the place of it, and a part cannot be changed within it.
func (b built) sharedIn(diff, here map[string]any, scoped []group, above, folder string) error {
	for _, rule := range parted(scoped...) {
		var held, changed []group
		was := false
		for _, g := range scoped {
			if len(entriesOf(g, rule)) == 0 {
				continue
			}
			before, err := b.in(g, above)
			if err != nil {
				return err
			}
			now, err := b.in(g, folder)
			if err != nil {
				return err
			}
			was = was || rulesOf(before)[rule] != nil
			if rulesOf(now)[rule] != nil {
				held = append(held, g)
			}
			if !reflect.DeepEqual(rulesOf(before)[rule], rulesOf(now)[rule]) {
				changed = append(changed, g)
			}
		}
		rules, ok := diff["rules"].(map[string]any)
		if !ok {
			rules = map[string]any{}
		}
		_, set := rules[rule]
		switch {
		case len(held) == 0:
			if was {
				rules[rule], diff["rules"] = rulesOf(here)[rule], rules
			}
		case set:
			for _, g := range held {
				for _, e := range entriesOf(g, rule) {
					if !e.Off {
						b.missed.add(e.Rules, whatEntry, []string{folder}, e.Key+" holds in some files only, and the folder's setting of "+rule+" takes its place there")
					}
				}
			}
		default:
			for _, g := range changed {
				for _, e := range entriesOf(g, rule) {
					what := whatChange
					if !slices.ContainsFunc(e.Rules, func(r string) bool { return !without(b.req, r, folder) }) {
						what = whatLeft
					} else if !slices.ContainsFunc(b.req.Changed, func(c wire.RuleChange) bool {
						return c.Key == e.Key && slices.Contains(e.Rules, c.Rule) && holds(c.Folders, folder)
					}) {
						continue
					}
					b.missed.add(e.Rules, what, []string{folder}, e.Key+" holds in some files only, and Stylelint cannot name those files within a folder")
				}
			}
		}
	}
	return nil
}
