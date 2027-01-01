package main

import (
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A project that takes build's line names the built file's folders nowhere in its own config. A read of it therefore
// takes them from the built file's text, once that is read, and prints the ones no probe of the first round covers in
// the rounds after it.

// configsPrefix is what build can write before configFiles in a line of the file: nothing, or folders that each end in
// "/", as globbed and then quote write them. A glob sign stands there only escaped and a backslash only as globbed's own,
// so no line negates or widens, by a sign or by an escape of JavaScript's.
const configsPrefix = `(?:(?:[^"\\\n/!*?\[\]{}()+@|#]|\\\\(?:[!*?\[\]{}()+@|]|\\\\))+/)*`

// ownObjects is the two objects build writes for files that are not the project's source: the ignore byte for byte, and
// the rule off in ESLint's own config files of any folders configsPrefix takes. Anything else is read as any object is.
var ownObjects = regexp.MustCompile(regexp.QuoteMeta(ignorePlaced) + `|  \{\n    "files": \[\n(?:      "` + configsPrefix +
	regexp.QuoteMeta(configFiles) + `",?\n)+    \],\n    "rules": \{\n      "` + regexp.QuoteMeta(defaultExportRule) + `": "off"\n    \}\n  \}`)

// reading is what a read prints: the probes in the order of the plan's steps, the probes at the root, the folders
// probed, and what the built file names that no probe is left for.
type reading struct {
	issued, root, dirs, left []string
}

// readingOf is the reading of a config with what is read of the files it takes in, and held how many prints the plan's
// rounds hold. What a file read in the last round names is known once every print is asked for, so it gets none and is
// listed as not looked at.
func readingOf(config []wire.Config, in sources, held int) reading {
	named, late := in.files, []wire.Config(nil)
	if len(in.levels) == rounds {
		if early := len(in.asks) - in.levels[rounds-1]; len(named) > early {
			named, late = named[:early], named[early:]
		}
	}
	out := plainReading(config, named, held)
	for _, dir := range folders(late) {
		if !slices.Contains(out.dirs, dir) {
			out.left = append(out.left, "not printed: "+dir)
		}
	}
	out = withAstroProbes(out, config, named, held)
	// where a file read last is the first to name astro, its probes are left too
	if !namesAstroIn(config, named) && namesAstroIn(late, nil) {
		for _, dir := range append([]string{""}, out.dirs...) {
			out.left = append(out.left, "not printed: "+dir+astroProbe)
		}
	}
	return out
}

// plainReading is the reading of the JavaScript and TypeScript probes, and storybook's.
func plainReading(config, named []wire.Config, held int) reading {
	out := reading{issued: probed(config), root: rootProbes(config), dirs: probedFolders(config)}
	if len(named) == 0 {
		return out
	}
	view := append(slices.Clone(config), named...)
	room := held - len(out.issued)
	var more []string
	for _, probe := range rootProbes(view) {
		if !slices.Contains(out.root, probe) {
			more = append(more, probe)
		}
	}
	switch {
	case len(more) == 0:
	case len(more) <= room:
		out.issued, out.root, room = append(out.issued, more...), rootProbes(view), room-len(more)
	default:
		out.left = append(out.left, more...)
	}
	for _, dir := range folders(named) {
		switch {
		case slices.Contains(out.dirs, dir):
		case room < len(probes):
			out.left = append(out.left, "not printed: "+dir)
		default:
			for _, probe := range probes {
				out.issued = append(out.issued, dir+probe)
			}
			out.dirs, room = append(out.dirs, dir), room-len(probes)
		}
	}
	slices.Sort(out.dirs)
	// a folder of the built file that no probe can be placed in is named too
	for _, p := range patterns(named) {
		p = strings.TrimPrefix(p, "!")
		if strings.HasSuffix(p, "/**") && !strings.HasPrefix(p, "**/") && folder(p) == "" {
			out.left = append(out.left, "not printed: "+p)
		}
	}
	return out
}

// ordered is runs, which stand in the order of the steps, in the order of the root's probes and then each folder's.
func (r reading) ordered(runs []int) []int {
	at := map[string]int{}
	for i, name := range r.issued {
		at[name] = runs[i]
	}
	var out []int
	for _, name := range r.root {
		out = append(out, at[name])
	}
	for _, dir := range r.dirs {
		for _, probe := range probes {
			out = append(out, at[dir+probe])
		}
	}
	return out
}
