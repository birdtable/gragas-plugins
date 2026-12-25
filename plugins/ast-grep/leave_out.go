package main

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Leaving out: what a project decided is not to run. A rule document takes its own ignores, so a rule is left out of a
// folder by naming the folder there.

type decision struct {
	Rule    string   `json:"rule"`
	Folders []string `json:"folders"`
}

type notDone struct {
	Rule    string   `json:"rule"`
	What    string   `json:"what"`
	Folders []string `json:"folders"`
	Why     string   `json:"why"`
}

func under(folder, above string) bool {
	return above == "" || folder == above || strings.HasPrefix(folder, above+"/")
}

// leaveOut is the packages without the entries no rule needs there, the ignores each remaining id takes, and what
// could not be left out. The built file is one for every package, so an entry gone from one package and kept in another
// is ignored in the first.
func leaveOut(packages []packageEntries, left []decision) ([]packageEntries, map[string][]string, []notDone) {
	var kept []packageEntries
	ignores := map[string][]string{}
	missed := []notDone{}
	ignore := func(key, folder string) {
		glob := "**"
		if folder != "" {
			glob = folder + "/**"
		}
		if !slices.Contains(ignores[key], glob) {
			ignores[key] = append(ignores[key], glob)
		}
	}
	for _, pkg := range packages {
		out := packageEntries{Folder: pkg.Folder}
		whole := func(rule string) bool {
			return slices.ContainsFunc(left, func(d decision) bool {
				return d.Rule == rule && (len(d.Folders) == 0 || slices.ContainsFunc(d.Folders, func(f string) bool { return under(pkg.Folder, f) }))
			})
		}
		// within are the folders below this package a rule is left out of.
		within := func(rule string) []string {
			var folders []string
			for _, d := range left {
				for _, f := range d.Folders {
					if d.Rule == rule && f != pkg.Folder && under(f, pkg.Folder) {
						folders = append(folders, f)
					}
				}
			}
			return folders
		}
		for _, e := range pkg.Entries {
			if !slices.ContainsFunc(e.Rules, func(rule string) bool { return !whole(rule) }) {
				ignore(e.Key, pkg.Folder)
				continue
			}
			out.Entries = append(out.Entries, e)
			for _, rule := range e.Rules {
				switch {
				case whole(rule):
					missed = append(missed, notDone{Rule: rule, What: "leave-out-folder", Folders: []string{pkg.Folder}, Why: e.Key + " stays on there for another rule"})
				case len(within(rule)) > 0 && len(e.Rules) > 1:
					missed = append(missed, notDone{Rule: rule, What: "leave-out-folder", Folders: within(rule), Why: e.Key + " stays on there for another rule"})
				default:
					for _, f := range within(rule) {
						ignore(e.Key, f)
					}
				}
			}
		}
		kept = append(kept, out)
	}
	// An id no package keeps is not built at all, and takes no ignores.
	for key := range ignores {
		if !slices.ContainsFunc(kept, func(p packageEntries) bool {
			return slices.ContainsFunc(p.Entries, func(e wire.PresetEntry) bool { return e.Key == key })
		}) {
			delete(ignores, key)
		}
	}
	return kept, ignores, missed
}
