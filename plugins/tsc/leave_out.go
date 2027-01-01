package main

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Leaving out: what a project decided is not to run. A compiler option holds for every file of one tsconfig, so a rule
// is left out of a package or not at all, and an option is left out by setting it the other way: strict is on where no
// config names it. A rule at report is not run from the built file either, but its option is said neither on nor off:
// the project's own build answers as it did.

// offOption is an option the config of a package's folder sets the other way.
type offOption struct {
	Folder string
	Key    string
	Value  bool
}

func under(folder, above string) bool {
	return above == "" || folder == above || strings.HasPrefix(folder, above+"/")
}

// leaveOut is the packages without the entries no rule needs any more, the options to set the other way, and what
// could not be left out. left is the rules in no built file, those at report among them; skipped is the rules a
// project decided are not to run, and only their options are set the other way.
func leaveOut(packages []wire.BuildPackage, left, skipped []wire.RuleLeftOut) ([]wire.BuildPackage, []offOption, []wire.NotDone) {
	var kept []wire.BuildPackage
	var offs []offOption
	missed := []wire.NotDone{}
	for _, pkg := range packages {
		out := wire.BuildPackage{Folder: pkg.Folder}
		among := func(decisions []wire.RuleLeftOut, rule string) bool {
			return slices.ContainsFunc(decisions, func(d wire.RuleLeftOut) bool {
				whole, _ := decided(d.Folders, pkg.Folder)
				return d.Rule == rule && whole
			})
		}
		whole := func(rule string) bool { return among(left, rule) }
		// An option stays where an entry of it still has a rule, strict holds each of its family, and
		// verbatimModuleSyntax holds isolatedModules: TypeScript 6 keeps it on whatever a config says of it.
		held := map[string]bool{}
		for _, e := range pkg.Entries {
			if !slices.ContainsFunc(e.Rules, func(rule string) bool { return !whole(rule) }) {
				continue
			}
			held[e.Key] = true
			if e.Key == "strict" && string(e.Value) == "true" {
				for _, member := range strictFamily {
					held[member] = true
				}
			}
			if e.Key == "verbatimModuleSyntax" && string(e.Value) == "true" {
				held["isolatedModules"] = true
			}
		}
		for _, e := range pkg.Entries {
			live := slices.DeleteFunc(slices.Clone(e.Rules), whole)
			for _, rule := range e.Rules {
				if !whole(rule) {
					continue
				}
				if len(live) > 0 {
					missed = append(missed, wire.NotDone{Rule: rule, What: "leave-out-folder", Folders: []string{pkg.Folder}, Why: e.Key + " stays on there for another rule"})
				}
			}
			for _, rule := range live {
				for _, d := range left {
					for _, f := range d.Folders {
						if d.Rule == rule && !whole(rule) && under(f, pkg.Folder) {
							missed = append(missed, wire.NotDone{Rule: rule, What: "leave-out-folder", Folders: []string{f}, Why: "a compiler option holds for every file of one tsconfig"})
						}
					}
				}
			}
			if len(live) > 0 {
				out.Entries = append(out.Entries, e)
				continue
			}
			off := slices.DeleteFunc(slices.Clone(e.Rules), func(rule string) bool { return !among(skipped, rule) })
			if held[e.Key] {
				for _, rule := range e.Rules {
					missed = append(missed, wire.NotDone{Rule: rule, What: "leave-out-folder", Folders: []string{pkg.Folder}, Why: e.Key + " stays on there for another rule"})
				}
			} else if len(off) == 0 {
				continue // at report alone
			} else if strict, known := stricterWhen[e.Key]; known && e.Key != "alwaysStrict" {
				if other := (offOption{Folder: pkg.Folder, Key: e.Key, Value: !strict}); !slices.Contains(offs, other) {
					offs = append(offs, other)
				}
			} else {
				// alwaysStrict false is deprecated in TypeScript 6, which reports it.
				for _, rule := range off {
					missed = append(missed, wire.NotDone{Rule: rule, What: "leave-out", Folders: []string{pkg.Folder}, Why: e.Key + " has no value that turns it off"})
				}
			}
		}
		// A skip can turn off the option of a rule at report, by its own key or as a member of strict: that is said.
		turned := func(key string) bool {
			return slices.ContainsFunc(offs, func(o offOption) bool { return o.Folder == pkg.Folder && o.Key == key })
		}
		for _, e := range pkg.Entries {
			member := slices.Contains(strictFamily, e.Key) && string(e.Value) == "true"
			if off := turned(e.Key) || member && turned("strict"); !off || held[e.Key] {
				continue
			}
			for _, rule := range e.Rules {
				if whole(rule) && !among(skipped, rule) {
					missed = append(missed, wire.NotDone{Rule: rule, What: "level-report", Folders: []string{pkg.Folder}, Why: e.Key + " is turned off here by a rule left out"})
				}
			}
		}
		kept = append(kept, out)
	}
	return kept, offs, missed
}
