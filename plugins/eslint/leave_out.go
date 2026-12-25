package main

import (
	"slices"
	"strings"
)

// Leaving out: what a project decided is not to run. ESLint takes a later object with `files` and a rule off, so a rule
// is left out of any folder; an entry that two rules share stays on while one of them needs it.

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

// offBlock is a config object after the rule book's: in the files of one folder, one rule of the tool is off.
type offBlock struct {
	Files string
	Key   string
}

func under(folder, above string) bool {
	return above == "" || folder == above || strings.HasPrefix(folder, above+"/")
}

// leaveOut is the packages without the entries no rule needs any more, the objects that switch a rule off below a
// package's folder, and what could not be left out.
func leaveOut(packages []packageEntries, left []decision) ([]packageEntries, []offBlock, []notDone) {
	whole := func(rule, folder string) bool {
		return slices.ContainsFunc(left, func(d decision) bool {
			return d.Rule == rule && (len(d.Folders) == 0 || slices.ContainsFunc(d.Folders, func(f string) bool { return under(folder, f) }))
		})
	}
	below := func(rule, folder string) []string {
		var out []string
		for _, d := range left {
			if d.Rule != rule || whole(rule, folder) {
				continue
			}
			for _, f := range d.Folders {
				if under(f, folder) {
					out = append(out, f)
				}
			}
		}
		return out
	}
	var kept []packageEntries
	var blocks []offBlock
	missed := []notDone{}
	for _, pkg := range packages {
		out := packageEntries{Folder: pkg.Folder}
		for _, e := range pkg.Entries {
			live := slices.DeleteFunc(slices.Clone(e.Rules), func(rule string) bool { return whole(rule, pkg.Folder) })
			if len(live) == 0 {
				continue
			}
			stays := func(rule string, folders []string) {
				missed = append(missed, notDone{Rule: rule, What: "leave-out-folder", Folders: folders, Why: e.Key + " stays on there for another rule"})
			}
			for _, rule := range e.Rules {
				if !slices.Contains(live, rule) && len(live) > 0 {
					stays(rule, []string{pkg.Folder})
				}
			}
			// A folder is off where every rule that needs the entry is left out of it.
			var common []string
			for n, rule := range live {
				folders := below(rule, pkg.Folder)
				if n == 0 {
					common = folders
					continue
				}
				common = slices.DeleteFunc(common, func(f string) bool { return !slices.Contains(folders, f) })
			}
			for _, rule := range live {
				for _, f := range below(rule, pkg.Folder) {
					if !slices.Contains(common, f) {
						stays(rule, []string{f})
					}
				}
			}
			for _, f := range common {
				blocks = append(blocks, offBlock{Files: f + "/**", Key: e.Key})
			}
			out.Entries = append(out.Entries, e)
		}
		kept = append(kept, out)
	}
	return kept, blocks, missed
}
