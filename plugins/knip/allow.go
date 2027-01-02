package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The config is read by an allowlist. Each key the plugin knows is carried in the entries or known not to weaken a
// check, and says which here. Any other key is refused by name, so a key that a later knip adds is refused and not
// passed over: every ignore key, tags, cycles, a key of a knip plugin and the keys that load a file are such keys. No
// key known here makes knip reach the network.
var (
	// layout says where the project's files are and how its imports resolve. No knip project runs without them; each is
	// held inside the project, and project takes no file back out.
	layout = []string{"entry", "project", "paths"}
	// additive are the keys that leave the report as it is or add to it.
	additive = []string{"includeEntryExports", "includeSubpathExports"}
	// rootOnly are the keys a workspace does not take.
	rootOnly = []string{
		// An editor's schema address: knip reads and drops it.
		"$schema",
		// Carried: the entries are what these three report.
		"rules", "include", "exclude",
		// Each turns a hint into a failure.
		"treatConfigHintsAsErrors", "treatTagHintsAsErrors",
		// Taken with the value build writes alone.
		"ignoreIssues",
	}
)

// placedUnused is the one ignoreIssues the plugin takes, and build writes it. A script placed under .gragas/presets is
// started by a line knip does not count in every run, so knip would report the file as one nothing uses.
func placedUnused() map[string][]string { return map[string][]string{".gragas/presets/**": {"files"}} }

// isPlacedUnused says whether v is that value and no other.
func isPlacedUnused(v any) bool {
	got, err := json.Marshal(v)
	want, _ := json.Marshal(placedUnused())
	return err == nil && bytes.Equal(got, want)
}

// allowed is why a config is refused by the allowlist, "" when every key is taken.
func allowed(root map[string]any) string {
	for _, key := range sortedKeys(root) {
		switch {
		case key == "ignoreIssues":
			if !isPlacedUnused(root[key]) {
				want, _ := json.Marshal(placedUnused())
				return "has an ignoreIssues other than " + string(want) + ", which is the one this plugin writes"
			}
		case key == "workspaces":
			workspaces, ok := root[key].(map[string]any)
			if !ok {
				return "has a workspaces that is not a mapping"
			}
			for _, name := range sortedKeys(workspaces) {
				if leaves(name) {
					return "reaches beyond the project: workspaces names " + strconv.Quote(name)
				}
				at := "workspaces." + name
				w, ok := workspaces[name].(map[string]any)
				if !ok {
					return "has a " + at + " that is not a mapping"
				}
				for _, k := range sortedKeys(w) {
					if !slices.Contains(layout, k) && !slices.Contains(additive, k) {
						return "has the key " + unknown(at+"."+k)
					}
				}
				if why := patterns(w, at+"."); why != "" {
					return why
				}
			}
		case !slices.Contains(layout, key) && !slices.Contains(additive, key) && !slices.Contains(rootOnly, key):
			return "has the key " + unknown(key)
		}
	}
	return patterns(root, "")
}

func unknown(key string) string {
	return fmt.Sprintf("%q, which this plugin does not know to leave the checks as they are", key)
}

// everything matches a pattern that names every file, or every file of some extensions, at any depth. A leading ! is a
// negation and is not matched; a trailing one is knip's production mark.
var everything = regexp.MustCompile(`^(\./)?(\*\*/)*(\*\*|\*\*/\*(\.(\w+|\{[\w,]+\}))?)!?$`)

// patterns holds the entry, project and paths patterns of one mapping inside the project.
func patterns(m map[string]any, at string) string {
	for _, key := range layout {
		for _, s := range texts(m[key]) {
			if key == "entry" && everything.MatchString(s) {
				return "makes every file an entry, so no file or export is reported: " + at + key + " names " + strconv.Quote(s)
			}
			if leaves(s) {
				return "reaches beyond the project: " + at + key + " names " + strconv.Quote(s)
			}
			if key == "project" && strings.HasPrefix(s, "!") {
				return "leaves files out of the run: " + at + key + " names " + strconv.Quote(s)
			}
		}
	}
	return ""
}

// leaves is whether a pattern can name a file above or away from the folder of the run.
func leaves(p string) bool {
	p = strings.ReplaceAll(strings.TrimPrefix(p, "!"), `\`, "/")
	// A drive letter is an absolute path on some systems.
	return strings.HasPrefix(p, "/") || (len(p) > 1 && p[1] == ':') || slices.Contains(strings.FieldsFunc(p, func(r rune) bool {
		return strings.ContainsRune("/{},", r)
	}), "..")
}
