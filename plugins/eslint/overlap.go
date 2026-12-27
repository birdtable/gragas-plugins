package main

import (
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// ESLint holds one setting of a rule, and a later object replaces it. So where two groups of one package's bans of a rule
// meet, an object of their own holds both lists on the files of both.

// maxBanGroups is how many groups of one rule's bans get an object for each way they meet: four give eleven.
const maxBanGroups = 4

// banScopes is the bans of one package, by rule and by the scope they are written in.
type banScopes struct {
	rules  []string
	byRule map[string]*groups
}

func (b *banScopes) add(at scope, e wire.PresetEntry) {
	rule, _, ok := splitBan(e.Key)
	if !ok || e.Off {
		return
	}
	if b.byRule == nil {
		b.byRule = map[string]*groups{}
	}
	if b.byRule[rule] == nil {
		b.byRule[rule] = &groups{}
		b.rules = append(b.rules, rule)
	}
	b.byRule[rule].add(at, e)
}

// overlaps is the groups to write after the package's own, smallest first, and what is lost where they are too many.
func (b *banScopes) overlaps(folder string) ([]*group, []wire.NotDone) {
	var out []*group
	var lost []wire.NotDone
	for _, rule := range b.rules {
		list := b.byRule[rule]
		n := len(list.order)
		if n < 2 {
			continue
		}
		if n > maxBanGroups {
			for _, key := range list.order[:n-1] {
				for _, e := range list.byScope[key].entries {
					for _, id := range e.Rules {
						lost = append(lost, wire.NotDone{Rule: id, What: "ban-overlap", Folders: []string{folder}, Why: rule + " is banned in more groups of files than are written together"})
					}
				}
			}
			continue
		}
		for size := 2; size <= n; size++ {
			for mask := 1; mask < 1<<n; mask++ {
				var picked []*group
				for i, key := range list.order {
					if mask&(1<<i) != 0 {
						picked = append(picked, list.byScope[key])
					}
				}
				if len(picked) != size {
					continue
				}
				both := &group{at: picked[0].at, entries: slices.Clone(picked[0].entries)}
				for _, g := range picked[1:] {
					both.at = meet(both.at, g.at)
					both.entries = append(both.entries, g.entries...)
				}
				out = append(out, both)
			}
		}
	}
	return out, lost
}

// meet is the scope of the files that both scopes hold.
func meet(a, b scope) scope {
	out := scope{exempt: slices.Clone(a.exempt)}
	for _, g := range b.exempt {
		if !slices.Contains(out.exempt, g) {
			out.exempt = append(out.exempt, g)
		}
	}
	switch {
	case len(a.within) == 0:
		out.within = b.within
	case len(b.within) == 0:
		out.within = a.within
	default:
		for _, x := range a.within {
			for _, y := range b.within {
				all := slices.Clone(x)
				for _, g := range y {
					if !slices.Contains(all, g) {
						all = append(all, g)
					}
				}
				out.within = append(out.within, all)
			}
		}
	}
	return out
}
