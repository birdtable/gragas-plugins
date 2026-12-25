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

// plain are the characters of a folder's name that a glob would read, each in a class of its own.
var plain = strings.NewReplacer("*", "[*]", "?", "[?]", "[", "[[]", "]", "[]]", "{", "[{]", "}", "[}]")

// leaveOut is the packages without the entries no rule needs there, the ignores each remaining id takes, and what
// could not be left out. The built file is one for every package and an ignore is by id, so a folder is ignored only
// where no rule that is still in needs the id there.
func leaveOut(packages []packageEntries, left []decision) ([]packageEntries, map[string][]string, []notDone) {
	var kept []packageEntries
	ignores := map[string][]string{}
	missed := []notDone{}
	off := func(rule, folder string) bool {
		return slices.ContainsFunc(left, func(d decision) bool {
			return d.Rule == rule && (len(d.Folders) == 0 || slices.ContainsFunc(d.Folders, func(f string) bool { return under(folder, f) }))
		})
	}
	// needed is whether the id has to run on a file of the folder: of the package the folder is in, or of one below it.
	needed := func(key, folder string) bool {
		owner := ""
		for _, p := range packages {
			if under(folder, p.Folder) && len(p.Folder) > len(owner) {
				owner = p.Folder
			}
		}
		return slices.ContainsFunc(packages, func(p packageEntries) bool {
			at := folder
			switch {
			case under(p.Folder, folder):
				at = p.Folder
			case p.Folder != owner:
				return false
			}
			return slices.ContainsFunc(p.Entries, func(e wire.PresetEntry) bool {
				return e.Key == key && slices.ContainsFunc(e.Rules, func(rule string) bool { return !off(rule, at) })
			})
		})
	}
	for _, pkg := range packages {
		out := packageEntries{Folder: pkg.Folder}
		for _, e := range pkg.Entries {
			if slices.ContainsFunc(e.Rules, func(rule string) bool { return !off(rule, pkg.Folder) }) {
				out.Entries = append(out.Entries, e)
			}
			for _, rule := range e.Rules {
				// the folders the rule is left out of here: the package's own, or those below it that a decision names
				var folders []string
				if off(rule, pkg.Folder) {
					folders = []string{pkg.Folder}
				} else {
					for _, d := range left {
						for _, f := range d.Folders {
							if d.Rule == rule && under(f, pkg.Folder) {
								folders = append(folders, f)
							}
						}
					}
				}
				for _, f := range folders {
					if needed(e.Key, f) {
						missed = append(missed, notDone{Rule: rule, What: "leave-out-folder", Folders: []string{f}, Why: e.Key + " stays on there for another rule or package"})
						continue
					}
					glob := "**"
					if f != "" {
						glob = plain.Replace(f) + "/**"
					}
					if !slices.Contains(ignores[e.Key], glob) {
						ignores[e.Key] = append(ignores[e.Key], glob)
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
