package main

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Leaving out: what a project decided is not to run. A compiler option holds for every file of one tsconfig, so a rule
// is left out of a package or not at all, and an option is left out by setting it the other way: strict is on where no
// config names it.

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
// could not be left out.
func leaveOut(packages []wire.BuildPackage, left []wire.RuleLeftOut) ([]wire.BuildPackage, []offOption, []wire.NotDone) {
	var kept []wire.BuildPackage
	var offs []offOption
	missed := []wire.NotDone{}
	for _, pkg := range packages {
		out := wire.BuildPackage{Folder: pkg.Folder}
		whole := func(rule string) bool {
			return slices.ContainsFunc(left, func(d wire.RuleLeftOut) bool {
				return d.Rule == rule && (len(d.Folders) == 0 || slices.ContainsFunc(d.Folders, func(f string) bool { return under(pkg.Folder, f) }))
			})
		}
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
			if held[e.Key] {
				for _, rule := range e.Rules {
					missed = append(missed, wire.NotDone{Rule: rule, What: "leave-out-folder", Folders: []string{pkg.Folder}, Why: e.Key + " stays on there for another rule"})
				}
			} else if strict, known := stricterWhen[e.Key]; known && e.Key != "alwaysStrict" {
				if off := (offOption{Folder: pkg.Folder, Key: e.Key, Value: !strict}); !slices.Contains(offs, off) {
					offs = append(offs, off)
				}
			} else {
				// alwaysStrict false is deprecated in TypeScript 6, which reports it.
				for _, rule := range e.Rules {
					missed = append(missed, wire.NotDone{Rule: rule, What: "leave-out", Folders: []string{pkg.Folder}, Why: e.Key + " has no value that turns it off"})
				}
			}
		}
		kept = append(kept, out)
	}
	return kept, offs, missed
}
