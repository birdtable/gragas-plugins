package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Goreleaser provides build and compare.
type Goreleaser struct{ plugin.Unsupported }

// The two entries: the files each archive holds, and whether GoReleaser's own changelog is turned off.
const (
	archivesKey  = "archives"
	changelogKey = "changelog.disable"
)

// builtName is the reference file Build writes.
const builtName = "goreleaser.yaml"

const header = "# GoReleaser does not read this file. It holds what the rules ask of the project's own config, which\n" +
	"# gragas compares with it.\n"

// wanted is what the entries that are on ask: the files each archive holds and the value of changelog.disable, each
// with the rules that ask it and the folders they hold in. disable is nil where no entry gives a value.
type wanted struct {
	files                map[string]bool
	disable              *bool
	filesBy, changelogBy bindings
}

// bindings is rules, each with its folders.
type bindings map[string][]string

func (b bindings) add(rules []string, folder string) {
	for _, r := range rules {
		if !slices.Contains(b[r], folder) {
			b[r] = append(b[r], folder)
		}
	}
}

// read is what the entries ask. An entry that is off asks nothing, and one with no value is listed in blank.
func read(packages []wire.BuildPackage) (w wanted, blank []wire.NotDone, err error) {
	w = wanted{files: map[string]bool{}, filesBy: bindings{}, changelogBy: bindings{}}
	for i, pkg := range packages {
		for j, e := range pkg.Entries {
			at := fmt.Sprintf("/packages/%d/entries/%d", i, j)
			if e.Key != archivesKey && e.Key != changelogKey {
				return w, nil, plugin.Refusedf(at+"/key", "the goreleaser plugin has the entries %s and %s, not %q", archivesKey, changelogKey, e.Key)
			}
			if o := strings.TrimSpace(string(e.Options)); o != "" && o != "null" {
				return w, nil, plugin.Refusedf(at+"/options", "%s has no options", e.Key)
			}
			if e.Off {
				continue
			}
			if v := strings.TrimSpace(string(e.Value)); v == "" || v == "null" {
				for _, r := range e.Rules {
					blank = append(blank, wire.NotDone{Rule: r, What: "value", Folders: []string{pkg.Folder}, Why: "the entry " + e.Key + " has no value, so nothing is compared"})
				}
				continue
			}
			if e.Key == archivesKey {
				var files []string
				if json.Unmarshal(e.Value, &files) != nil || len(files) == 0 || slices.ContainsFunc(files, func(f string) bool { return f == "" || strings.ContainsAny(f, "*?[\\\n") }) {
					return w, nil, plugin.Refusedf(at+"/value", "%s takes a list of file names", archivesKey)
				}
				for _, f := range files {
					w.files[f] = true
				}
				w.filesBy.add(e.Rules, pkg.Folder)
				continue
			}
			var disable bool
			if json.Unmarshal(e.Value, &disable) != nil {
				return w, nil, plugin.Refusedf(at+"/value", "%s takes true or false", changelogKey)
			}
			if w.disable != nil && *w.disable != disable {
				return w, nil, plugin.Refusedf(at+"/value", "%s is given both true and false", changelogKey)
			}
			w.disable = &disable
			w.changelogBy.add(e.Rules, pkg.Folder)
		}
	}
	return w, blank, nil
}

// Build writes the reference file. It judges no run, which each rule's not_done says.
func (Goreleaser) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	// gragas sends the file build.own names. To build without it would drop the project's lines and say nothing.
	if len(req.Own) > 0 {
		return wire.BuildResponse{}, plugin.Refusedf("/own/0", "the plugin takes no lines of a project's own yet: delete project.yaml")
	}
	w, notDone, err := read(req.Packages)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	ref := struct {
		Files     []string `json:"archive_files,omitempty"`
		Changelog *struct {
			Disable bool `json:"disable"`
		} `json:"changelog,omitempty"`
	}{Files: slices.Sorted(maps.Keys(w.files))}
	if w.disable != nil {
		ref.Changelog = &struct {
			Disable bool `json:"disable"`
		}{*w.disable}
	}
	text, err := json.Marshal(ref)
	if err != nil {
		return wire.BuildResponse{}, plugin.Bugf("the reference file did not encode: %v", err)
	}
	all := bindings{}
	for _, b := range []bindings{w.filesBy, w.changelogBy} {
		for r, folders := range b {
			for _, f := range folders {
				all.add([]string{r}, f)
			}
		}
	}
	for _, r := range slices.Sorted(maps.Keys(all)) {
		notDone = append(notDone, wire.NotDone{Rule: r, What: "run", Folders: all[r], Why: "no run of goreleaser is judged: the project's own config is compared"})
		if slices.ContainsFunc(req.Changed, func(c wire.RuleChange) bool { return c.Rule == r }) {
			notDone = append(notDone, wire.NotDone{Rule: r, What: "value", Folders: all[r], Why: "the plugin takes no value from a project"})
		}
	}
	if notDone == nil {
		notDone = []wire.NotDone{}
	}
	return wire.BuildResponse{Files: []wire.BuiltFile{{Path: builtName, Text: header + string(text) + "\n", Role: wire.RoleBuilt}},
		Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: notDone}, nil
}

// matches reports whether an archive's file, a path or a pattern of path.Match, takes the root's file of that name.
func matches(src, name string) bool {
	src = strings.TrimPrefix(src, "./")
	ok, err := path.Match(src, name)
	return src == name || err == nil && ok
}
