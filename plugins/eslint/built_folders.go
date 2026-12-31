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

// builtText is the built file as a read step of have gave it, or nil, with an empty object on two lines for each that ownObjects
// takes, so what stands on either side does not join, and a "//" before it ends with its first line. Those objects name no file of the project's source, so no probe is placed
// for them and no pattern of theirs is named as not followed.
func builtText(have []wire.Result) []byte {
	for _, r := range have {
		if r.Kind == wire.KindRead && len(r.Files) > 0 {
			return ownObjects.ReplaceAll(r.Files[0].Data.Data, []byte("{\n}"))
		}
	}
	return nil
}

// reading is what a read prints: the probes in the order of the plan's steps, the probes at the root, the folders
// probed, and what the built file names that no probe is left for.
type reading struct {
	issued, root, dirs, left []string
}

// readingOf is the reading of a config, with the built file's text where the config imports it and it is read. reads is
// how many read steps stand before the probes.
func readingOf(config []wire.Config, built []byte, reads int) reading {
	return withAstroProbes(plainReading(config, built, reads), config, built, reads)
}

// plainReading is the reading of the JavaScript and TypeScript probes, and storybook's.
func plainReading(config []wire.Config, built []byte, reads int) reading {
	out := reading{issued: probed(config), root: rootProbes(config), dirs: probedFolders(config)}
	if built == nil {
		return out
	}
	named := []wire.Config{{Path: builtRead, Data: &wire.Bytes{Data: built}}}
	view := append(slices.Clone(config), named...)
	// the first round holds no more than what was known without the built file
	room := min(reads+len(out.issued), stepsInARound) + stepsInARound*(rounds-1) - reads - len(out.issued)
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
