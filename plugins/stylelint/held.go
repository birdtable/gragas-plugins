package main

import (
	"reflect"
	"slices"
)

// A key can stand in several sets of files, for another rule in each. An override takes the place of the key's setting
// in all the files it names, and Stylelint cannot name the files of one set without those of another. So a key is
// switched off only where no set holds it, and a setting that goes is in what is not done.

// setting is what a config says of a key, the directives' own included.
func setting(config map[string]any, key string) any {
	if key == directives {
		return config[directives]
	}
	return rulesOf(config)[key]
}

// rulesFor is the rules that a group's entries set a key for, the parts of a shared setting included.
func rulesFor(g group, key string) []string {
	var out []string
	for _, e := range g.entries {
		if rule, _ := sets(e.Key); !e.Off && (e.Key == key || rule == key) {
			out = append(out, e.Rules...)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// held reports whether a set of some files, other than the one at skip, holds a key in folder.
func (b built) held(scoped []group, skip int, key, folder string) (bool, error) {
	for i, g := range scoped {
		if i == skip {
			continue
		}
		config, err := b.in(g, folder)
		if err != nil {
			return false, err
		}
		if setting(config, key) != nil {
			return true, nil
		}
	}
	return false, nil
}

// stays says of the rules that wanted a key off in folder that it is still on there.
func (b built) stays(g group, key, folder string) {
	rules := slices.DeleteFunc(rulesFor(g, key), func(rule string) bool { return !without(b.req, rule, folder) })
	b.missed.add(rules, whatLeft, []string{folder}, key+" stays on there for another rule")
}

// keep puts back into here, what holds in every file of folder, each key of base that would be switched off there while
// a set of some files still holds it.
func (b built) keep(base, here map[string]any, plain group, scoped []group, folder string) error {
	keys := []string{directives}
	for key := range rulesOf(base) {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		if setting(base, key) == nil || setting(here, key) != nil {
			continue
		}
		held, err := b.held(scoped, -1, key, folder)
		if err != nil {
			return err
		}
		if !held {
			continue
		}
		if key == directives {
			here[directives] = base[directives]
		} else {
			rulesOf(here)[key] = rulesOf(base)[key]
		}
		b.stays(plain, key, folder)
	}
	return nil
}

// lost names the rules of one set whose setting of a key another object takes the place of. A shared setting with parts
// is seen to by overlapping and sharedIn.
func (b built) lost(g group, scoped []group, key string, folders []string) {
	if slices.Contains(parted(scoped...), key) {
		return
	}
	b.missed.add(rulesFor(g, key), whatEntry, folders, key+" holds in some files only, and another setting of it takes its place there")
}

// taken says which sets of some files a later one takes the setting of: its override comes after, and holds in the files
// of both, which may be any.
func (b built) taken(scoped []group) error {
	folder := b.req.Packages[b.pkg].Folder
	configs := make([]map[string]any, len(scoped))
	for i, g := range scoped {
		config, err := b.in(g, folder)
		if err != nil {
			return err
		}
		configs[i] = config
	}
	for i, g := range scoped {
		keys := []string{directives}
		for key := range rulesOf(configs[i]) {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, later := range configs[i+1:] {
			for _, key := range keys {
				was, then := setting(configs[i], key), setting(later, key)
				if was != nil && then != nil && !reflect.DeepEqual(was, then) {
					b.lost(g, scoped, key, b.named(folder))
				}
			}
		}
	}
	return nil
}

// replaced says which sets of some files the override of a folder takes the setting of.
func (b built) replaced(diff map[string]any, scoped []group, folder string) error {
	keys := []string{directives}
	for key := range rulesOf(diff) {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, g := range scoped {
		config, err := b.in(g, folder)
		if err != nil {
			return err
		}
		for _, key := range keys {
			// the directives' setting is false where it is switched off, which keep leaves to no set
			now, to := setting(config, key), setting(diff, key)
			if now != nil && to != nil && to != false && !reflect.DeepEqual(now, to) {
				b.lost(g, scoped, key, []string{folder})
			}
		}
	}
	return nil
}

// back is the object for the exempt files of the set at i: Stylelint's overrides have no exclusion, so it puts back what
// holds in every file, and switches off the rest. What another set holds is not switched off: those files may be its.
func (b built) back(config, here map[string]any, scoped []group, i int) (map[string]any, error) {
	pkg := b.req.Packages[b.pkg].Folder
	keys := []string{}
	for key := range rulesOf(here) {
		keys = append(keys, key)
	}
	if here[directives] != nil {
		keys = append(keys, directives)
	}
	slices.Sort(keys)
	rules := map[string]any{}
	out := map[string]any{"rules": rules}
	for _, key := range keys {
		every := setting(config, key)
		keep := false
		for j, g := range scoped {
			if j == i {
				continue
			}
			other, err := b.in(g, pkg)
			if err != nil {
				return nil, err
			}
			switch theirs := setting(other, key); {
			case theirs == nil:
			case every == nil:
				keep = true
			// a later set's override comes after this object, and holds
			case j < i && !reflect.DeepEqual(theirs, every):
				b.lost(g, scoped, key, b.named(pkg))
			}
		}
		switch {
		case keep:
			mine := slices.DeleteFunc(rulesFor(scoped[i], key), func(rule string) bool { return without(b.req, rule, pkg) })
			b.missed.add(mine, whatEntry, b.named(pkg), key+" stays on there for another rule")
		case key != directives:
			rules[key] = every
		case every != nil:
			out[directives] = every
		default:
			out[directives] = false
		}
	}
	if len(rules) == 0 && out[directives] == nil {
		return nil, nil
	}
	return out, nil
}
