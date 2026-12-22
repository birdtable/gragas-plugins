package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// An exclusion or a setting can switch off what the rulebook holds without touching one of its lists. The project's
// file may exclude a linter of the rulebook where the exclusion names a path that is not every path, and may add a
// setting the rulebook's file does not hold.

// probes are four unlike paths of a module: a regexp that matches all four is taken to match every path. A wide one
// that misses one of them is taken, and check lists it as the project's own.
var probes = []string{"a.go", "Z/9.go", "cmd/tool/main.go", "internal/x/y_test.go"}

// bounded is whether n is a regexp that does not match every path.
func bounded(n *yaml.Node) bool { return narrows(n, probes) }

// narrows is whether n is a regexp that misses one of the probes.
func narrows(n *yaml.Node, probes []string) bool {
	if n == nil || n.Kind != yaml.ScalarNode || n.Tag != "!!str" {
		return false
	}
	re, err := regexp.Compile(n.Value)
	return err == nil && slices.ContainsFunc(probes, func(p string) bool { return !re.MatchString(p) })
}

// rulebookLinters are the linters the preset has on: those it enables, and the standard ones it does not disable where
// it names no linters.default.
func rulebookLinters(preset *yaml.Node, f folded) []string {
	var out []string
	for _, e := range staticEntries(preset, f) {
		if e.On {
			out = append(out, e.Key)
		}
	}
	if valueAt(preset, []string{"linters", "default"}) == nil {
		off := valueAt(preset, []string{"linters", "disable"})
		for _, name := range standardLinters() {
			if off == nil || !slices.ContainsFunc(off.Content, func(n *yaml.Node) bool { return n.Value == name }) {
				out = append(out, name)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// added are the rows of the project's list at the folded path that the preset's list does not hold. A value that is
// no list is refused.
func (l *lists) added(preset, theirs *yaml.Node, at string) []*yaml.Node {
	path := strings.Split(at, ".")
	now := valueAt(theirs, path)
	if now == nil || now.Tag == "!!null" {
		return nil
	}
	if now.Kind != yaml.SequenceNode {
		l.lost = append(l.lost, at+" is no list")
		return nil
	}
	var had []*yaml.Node
	if was := valueAt(preset, path); was != nil {
		had = was.Content
	}
	var out []*yaml.Node
	for _, row := range now.Content {
		if !slices.ContainsFunc(had, func(h *yaml.Node) bool { return text(h) == text(row) }) {
			out = append(out, row)
		}
	}
	return out
}

// excluded refuses what the project's file adds to linters.exclusions that covers every path of a linter of the
// rulebook.
func (l *lists) excluded(preset, theirs *yaml.Node, rulebook []string) {
	if len(rulebook) == 0 {
		return
	}
	for _, row := range l.added(preset, theirs, "linters.exclusions.rules") {
		if row.Kind != yaml.MappingNode {
			l.lost = append(l.lost, "linters.exclusions.rules holds a row that is no mapping: "+text(row))
			continue
		}
		named := valueAt(row, []string{"linters"})
		if named != nil && named.Kind != yaml.SequenceNode {
			l.lost = append(l.lost, "linters.exclusions.rules holds a row whose linters is no list: "+text(row))
			continue
		}
		none := named == nil || len(named.Content) == 0
		if bounded(valueAt(row, []string{"path"})) {
			if none {
				l.lost = append(l.lost, "linters.exclusions.rules holds a row that names no linter: name in linters each one it spares ("+text(row)+")")
			} else {
				l.named(preset, row, named)
			}
			continue
		}
		var off []string
		for _, name := range rulebook {
			// A row that names no linter holds for every one.
			if none || slices.ContainsFunc(named.Content, func(n *yaml.Node) bool { return linterName(n.Value) == strings.ToLower(name) }) {
				off = append(off, name)
			}
		}
		if len(off) == 0 {
			l.lost = append(l.lost, "linters.exclusions.rules holds a row with no path, or one that matches every path: "+text(row))
			continue
		}
		l.lost = append(l.lost, fmt.Sprintf("linters.exclusions.rules excludes %s on every path: give the row a path that does not match everything (%s)", strings.Join(off, ", "), text(row)))
	}
	for _, row := range l.added(preset, theirs, "linters.exclusions.paths") {
		if !bounded(row) {
			l.lost = append(l.lost, "linters.exclusions.paths excludes every path with "+text(row))
		}
	}
	// paths-except excludes all but what it names, and each of the tool's presets excludes by its words on every path.
	for _, at := range []string{"linters.exclusions.paths-except", "linters.exclusions.presets"} {
		for _, row := range l.added(preset, theirs, at) {
			l.lost = append(l.lost, fmt.Sprintf("%s excludes on every path: %s", at, text(row)))
		}
	}
}

// held refuses a setting of the rulebook's file that the project's file writes as another value, under any spelling
// the tool takes. had is the preset's mapping at the path at. A list is joined or held to its start (lists.go).
func (l *lists) held(had, theirs *yaml.Node, at []string) {
	for i := 0; i+1 < len(had.Content); i += 2 {
		segs, err := keySegments(had.Content[i].Value)
		if err != nil {
			continue
		}
		path, was := append(slices.Clone(at), segs...), had.Content[i+1]
		if was.Kind == yaml.MappingNode {
			l.held(was, theirs, path)
			continue
		}
		if now := valueAt(theirs, path); now != nil && was.Kind != yaml.SequenceNode && text(now) != text(was) {
			l.lost = append(l.lost, fmt.Sprintf("%s is %s in the rulebook's file, and the project's file writes it as %s", strings.Join(path, "."), text(was), text(now)))
		}
	}
}

// hidden refuses what hides findings of the rulebook's linters, or turns linters off by their default: the keys that
// report new code alone, run.tests false, and a linters.default of none or fast. Each is taken where the preset says
// the same.
func (l *lists) hidden(preset, theirs *yaml.Node) {
	said := func(path ...string) (now, was string) {
		if n := valueAt(theirs, path); n != nil && n.Tag != "!!null" {
			now = text(n)
		}
		if n := valueAt(preset, path); n != nil && n.Tag != "!!null" {
			was = text(n)
		}
		return now, was
	}
	for _, key := range []string{"new", "new-from-merge-base", "new-from-patch", "new-from-rev"} {
		// new false and an empty new-from hide nothing.
		if now, was := said("issues", key); now != "" && now != "false" && now != `""` && now != was {
			l.lost = append(l.lost, "issues."+key+" hides findings of the rulebook's linters: an exemption in gragas is the way")
		}
	}
	if now, was := said("run", "tests"); now != "" && now != "true" && now != was {
		l.lost = append(l.lost, "run.tests false hides what the rulebook's linters find in tests: an exemption in gragas is the way")
	}
	// The preset never says either (settings.runnable), so there is no "the same as the preset" here.
	l.lost = append(l.lost, writes(theirs)...)
	now, was := said("linters", "default")
	now, was = strings.ToLower(now), strings.ToLower(was)
	if was == "" {
		was = `"standard"`
	}
	if (now == `"none"` || now == `"fast"`) && now != was {
		l.lost = append(l.lost, fmt.Sprintf("linters.default %s turns off linters the rulebook has on", now))
	}
}

// severalKinds are the linters that hold rules of several kinds in one settings block, so a row that names one by the
// linter alone would spare them all.
var severalKinds = []string{"depguard", "forbidigo", "gomodguard_v2", "revive"}

// lines are unlike messages and lines of code: a regexp that matches all of them is taken to match every finding.
var lines = []string{"}", "x := 1", "import 'os' is not allowed from list 'a': b", "Z9"}

// named refuses a row of the project's, over a bounded path, that spares all a linter of severalKinds finds there.
func (l *lists) named(preset, row, linters *yaml.Node) {
	if narrows(valueAt(row, []string{"text"}), lines) || narrows(valueAt(row, []string{"source"}), lines) {
		return
	}
	for _, n := range linters.Content {
		name := linterName(n.Value)
		if !slices.Contains(severalKinds, name) || valueAt(preset, []string{"linters", "settings", name}) == nil {
			continue
		}
		message := "a part of the finding's message"
		if name == "depguard" {
			message = "from list 'cli-flags'"
		}
		l.lost = append(l.lost, fmt.Sprintf(`linters.exclusions.rules spares every rule of %s under a path: give the row a text or source that names the finding, as in {"path":"^cmd/tool/","linters":["%s"],"text":"%s"} (%s)`, name, name, message, text(row)))
	}
}
