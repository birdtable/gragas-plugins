package main

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Leaving out: what a project decided is not to run. ESLint takes a later object with `files` and a rule off, so a rule
// is left out of any folder; an entry that two rules share stays on while one of them needs it.

// offBlock is a config object after the rule book's: in the files of one folder, one rule of the tool is off.
type offBlock struct {
	// Package is the folder of the package the object is for: it does not hold in the packages below that one.
	Package string
	Files   string
	Key     string
}

func under(folder, above string) bool {
	return above == "" || folder == above || strings.HasPrefix(folder, above+"/")
}

// globbed is the folder as a glob of itself alone: a folder's name can hold what a glob reads as its own.
func globbed(folder string) string {
	var b strings.Builder
	for _, c := range folder {
		if strings.ContainsRune(`*?[]{}()!+@|\`, c) {
			b.WriteByte('\\')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// kept is an entry of a package as the decisions leave it: the rules that still need it, and the folders below in which
// none of them does.
type kept struct {
	folder string
	entry  packageEntry
	live   []string
	off    []string
}

// apart is the folders that are in no package below, a file belonging to its deepest package alone.
func apart(folders, nested []string) []string {
	return slices.DeleteFunc(slices.Clone(folders), func(f string) bool {
		return slices.ContainsFunc(nested, func(n string) bool { return under(f, n) })
	})
}

// leaveOut is the packages without the entries no rule needs any more, the objects that switch a rule off below a
// package's folder, and what could not be left out. An object switches off a key, whichever entry wrote it, so a key is
// off in a folder only where no entry of it is needed there.
func leaveOut(packages []packageEntries, left []wire.RuleLeftOut) ([]packageEntries, []offBlock, []wire.NotDone) {
	nested := plugin.Nested(packages)
	whole := func(rule, folder string) bool {
		return slices.ContainsFunc(left, func(d wire.RuleLeftOut) bool {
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
		return apart(out, nested[folder])
	}
	var all []kept
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			k := kept{folder: pkg.Folder, entry: e}
			k.live = slices.DeleteFunc(slices.Clone(e.Rules), func(rule string) bool { return whole(rule, pkg.Folder) })
			for n, rule := range k.live {
				folders := below(rule, pkg.Folder)
				if n == 0 {
					k.off = folders
					continue
				}
				k.off = slices.DeleteFunc(k.off, func(f string) bool { return !slices.Contains(folders, f) })
			}
			all = append(all, k)
		}
	}
	// needed is whether another entry of the key in the same package still holds it somewhere in folder.
	needed := func(i int, folder string) bool {
		for j, other := range all {
			if i == j || other.folder != all[i].folder || other.entry.Key != all[i].entry.Key || len(other.live) == 0 {
				continue
			}
			if (under(folder, other.folder) || under(other.folder, folder)) && !slices.ContainsFunc(other.off, func(f string) bool { return under(folder, f) }) {
				return true
			}
		}
		return false
	}
	missed := []wire.NotDone{}
	stays := func(e packageEntry, rule, folder string) {
		missed = append(missed, wire.NotDone{Rule: rule, What: "leave-out-folder", Folders: []string{folder}, Why: e.Key + " stays on there for another rule"})
	}
	var blocks []offBlock
	for i, k := range all {
		if len(k.live) == 0 {
			if needed(i, k.folder) {
				for _, rule := range k.entry.Rules {
					stays(k.entry, rule, k.folder)
				}
			}
			continue
		}
		for _, rule := range k.entry.Rules {
			if !slices.Contains(k.live, rule) {
				stays(k.entry, rule, k.folder)
			}
		}
		for _, rule := range k.live {
			for _, f := range below(rule, k.folder) {
				if !slices.Contains(k.off, f) || needed(i, f) {
					stays(k.entry, rule, f)
				}
			}
		}
		for _, f := range k.off {
			if block := (offBlock{Package: k.folder, Files: globbed(f) + "/**", Key: k.entry.Key}); !needed(i, f) && !slices.Contains(blocks, block) {
				blocks = append(blocks, block)
			}
		}
	}
	var out []packageEntries
	i := 0
	for _, pkg := range packages {
		one := packageEntries{Folder: pkg.Folder}
		for range pkg.Entries {
			if len(all[i].live) > 0 {
				one.Entries = append(one.Entries, all[i].entry)
			}
			i++
		}
		out = append(out, one)
	}
	return out, blocks, missed
}
