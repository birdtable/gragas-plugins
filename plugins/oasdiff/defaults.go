package main

import (
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// defaultsKey is the one entry that is no rule of oasdiff's: it keeps the levels oasdiff gives its checks by itself.
// Bound at warning, or given a warning, it keeps them and writes an error as a warning. The levels are rules.go's,
// which are held to what the pinned oasdiff prints of itself.
const defaultsKey = "default-levels"

// capped is a check's default as the entry asks it, at level err or warn.
func capped(check, level string) string {
	switch {
	case slices.Contains(errorRules, check):
		return level
	case slices.Contains(warnRules, check):
		return levelWarn
	}
	return "info"
}

// unasked is the level of a rule that nothing switched on.
func (g *gathering) unasked(check string) string {
	level := g.levels[defaultsKey]
	if level == "" || g.named[check] {
		return levelNone
	}
	return capped(check, level)
}

// withDefaults puts in the place of the entry defaultsKey, where it is on, every check no entry names, at its default.
func withDefaults(held map[string]*asked, packages []wire.BuildPackage) map[string]*asked {
	entry := held[defaultsKey]
	delete(held, defaultsKey)
	if entry == nil || entry.level == levelNone {
		return held
	}
	for _, check := range slices.Concat(errorRules, warnRules, infoRules) {
		if held[check] == nil {
			held[check] = &asked{level: capped(check, entry.level), rules: entry.rules, folders: entry.folders, byDefault: true}
		}
	}
	return held
}

// lost names each default a folder with the entry does not get: a check another folder's entry has, which is off in the
// one file, and this folder has no entry of it.
func (g *gathering) lost() {
	rules := slices.Compact(slices.Sorted(slices.Values(g.held[defaultsKey])))
	for _, pkg := range g.req.Packages {
		if !slices.Contains(g.has[defaultsKey], pkg.Folder) {
			continue
		}
		for _, check := range sortedKeys(g.named) {
			if g.levels[check] != "" || !slices.Contains(errorRules, check) && !slices.Contains(warnRules, check) ||
				slices.ContainsFunc(pkg.Entries, func(e wire.BuildEntry) bool { return e.Key == check }) {
				continue
			}
			for _, rule := range rules {
				g.miss(rule, "leave-out-folder", oneFile+", so "+check+" is off in this folder too, as another folder asks", pkg.Folder)
			}
		}
	}
}

// showsDefaults is whether a levels file has the entry on: build then writes a line for every info rule, which it
// otherwise writes only for one asked.
func showsDefaults(levels map[string]string) bool {
	return !slices.ContainsFunc(infoRules, func(check string) bool { return levels[check] == "" })
}

// defaultsSeverity is the level the entry is on at in a file that shows it: error where more of the checks oasdiff has
// as errors stand at err than at warn, as the checks a binding names are few beside the rest.
func defaultsSeverity(levels map[string]string) wire.Severity {
	more := 0
	for _, check := range errorRules {
		switch levels[check] {
		case levelErr:
			more++
		case levelWarn:
			more--
		}
	}
	if more > 0 {
		return wire.SeverityError
	}
	return wire.SeverityWarning
}

// atDefault is whether a check stands at its default or above in a file that has the entry on.
func atDefault(s settings, check string) bool {
	if !showsDefaults(s.levels) || !slices.Contains(errorRules, check) && !slices.Contains(warnRules, check) {
		return false
	}
	level := levelErr
	if defaultsSeverity(s.levels) == wire.SeverityWarning {
		level = levelWarn
	}
	return rank[s.level(check)] >= rank[capped(check, level)]
}
