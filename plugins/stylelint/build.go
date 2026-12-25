package main

import (
	"encoding/json"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// build writes, for each package, the config the package's own Stylelint config extends: the rule book's entries, then
// what a project decided for some folders as overrides. gragas settles everything before the call, so no plugin decides
// who wins, and the same call gives the same bytes.

const (
	builtName  = "stylelint.config.mjs"
	shownName  = "stylelint.shown.json"
	presetsDir = ".gragas/presets/stylelint"
	ownName    = ".stylelintrc.json"

	levelReport = "report"
	levelWarn   = "warn"
)

type packageEntry struct {
	wire.PresetEntry
	Files  []string `json:"files"`
	Exempt []string `json:"exempt"`
}

type packageEntries struct {
	Folder  string         `json:"folder"`
	Entries []packageEntry `json:"entries"`
}

type decision struct {
	Rule    string   `json:"rule"`
	Folders []string `json:"folders"`
}

type levelled struct {
	Rule    string   `json:"rule"`
	Level   string   `json:"level"`
	Folders []string `json:"folders"`
}

type changedValue struct {
	Rule    string      `json:"rule"`
	Key     string      `json:"key"`
	Target  wire.Target `json:"target"`
	Value   wire.Value  `json:"value"`
	Folders []string    `json:"folders"`
}

type buildRequest struct {
	ToolVersion string
	Mark        string
	Packages    []packageEntries
	Own         []wire.File
	LeftOut     []decision
	Level       []levelled
	Changed     []changedValue
	Shown       []changedValue
}

type builtFile struct {
	Path   string `json:"path"`
	Text   string `json:"text"`
	Role   string `json:"role"`
	Folder string `json:"folder"`
}

type addedLine struct {
	Folder string `json:"folder"`
	File   string `json:"file"`
	At     string `json:"at"`
	Form   string `json:"form"`
	Target string `json:"target"`
}

type notDone struct {
	Rule    string   `json:"rule"`
	What    string   `json:"what"`
	Folders []string `json:"folders"`
	Why     string   `json:"why"`
}

type buildResponse struct {
	Files    []builtFile `json:"files"`
	Requires []struct{}  `json:"requires"`
	Lines    []addedLine `json:"lines"`
	NotDone  []notDone   `json:"not_done"`
}

func under(folder, above string) bool {
	return above == "" || folder == above || strings.HasPrefix(folder, above+"/")
}

// holds reports whether a decision over folders holds in all of folder. No folder named is the whole project.
func holds(folders []string, folder string) bool {
	return len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return under(folder, f) })
}

// inside is a glob from the repository's root as the config in folder reads it: Stylelint resolves the globs of an
// extended file against the folder of the config that extends it.
func inside(folder, glob string) string {
	if folder == "" || strings.HasPrefix(glob, "**/") {
		return glob
	}
	if rest, ok := strings.CutPrefix(glob, folder+"/"); ok {
		return rest
	}
	return strings.Repeat("../", strings.Count(folder, "/")+1) + glob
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

// folderGlob is all of a folder below the package, as the package's config reads it. The names are escaped after the
// package's part is cut off, so an escaped name never has to be matched against a plain one.
func folderGlob(pkg, folder string) string {
	if pkg != "" {
		folder = strings.TrimPrefix(folder, pkg+"/")
	}
	return globbed(folder) + "/**"
}

func target(folder string) string {
	to := path.Join(presetsDir, folder, builtName)
	if folder == "" {
		return "./" + to
	}
	return strings.Repeat("../", strings.Count(folder, "/")+1) + to
}

// ownFile is the project's config in a folder, the one a line is added to.
func ownFile(own []wire.File, folder string) string {
	for _, f := range own {
		dir := path.Dir(f.Path)
		if dir == "." {
			dir = ""
		}
		if dir == folder {
			return f.Path
		}
	}
	return path.Join(folder, ownName)
}

// at is a package's entries as they hold in folder: without the rules left out there, with the values changed and the
// levels set there. An entry two rules share stays while one of them needs it.
func at(req buildRequest, entries []packageEntry, folder string) []wire.PresetEntry {
	out := []wire.PresetEntry{}
	for _, entry := range entries {
		live := slices.DeleteFunc(slices.Clone(entry.Rules), func(rule string) bool {
			return slices.ContainsFunc(req.LeftOut, func(d decision) bool { return d.Rule == rule && holds(d.Folders, folder) }) ||
				slices.ContainsFunc(req.Level, func(l levelled) bool {
					return l.Level == levelReport && l.Rule == rule && holds(l.Folders, folder)
				})
		})
		if len(entry.Rules) > 0 && len(live) == 0 {
			continue
		}
		e := entry.PresetEntry
		for _, c := range req.Changed {
			if c.Key == e.Key && c.Target == e.Target && holds(c.Folders, folder) {
				e.Value = c.Value
			}
		}
		if _, _, part := splitPart(e.Key); !part && e.Key != directives {
			for _, l := range req.Level {
				if l.Level == levelWarn && slices.Contains(e.Rules, l.Rule) && holds(l.Folders, folder) {
					e.Severity = wire.SeverityWarning
				}
			}
		}
		out = append(out, e)
	}
	return out
}

// decidedBelow is the folders below a package that a decision names, the shallow ones first, so a deeper one is set
// last.
func decidedBelow(req buildRequest, pkg string) []string {
	var all [][]string
	for _, d := range req.LeftOut {
		all = append(all, d.Folders)
	}
	for _, l := range req.Level {
		all = append(all, l.Folders)
	}
	for _, c := range req.Changed {
		all = append(all, c.Folders)
	}
	var out []string
	for _, folders := range all {
		for _, f := range folders {
			if f != pkg && under(f, pkg) {
				out = append(out, f)
			}
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		if n := strings.Count(a, "/") - strings.Count(b, "/"); n != 0 {
			return n
		}
		return strings.Compare(a, b)
	})
	return slices.Compact(out)
}

// differing is the rules of here that are not as in base, a rule gone being null.
func differing(base, here map[string]any) map[string]any {
	a, b := base["rules"].(map[string]any), here["rules"].(map[string]any)
	rules := map[string]any{}
	for key := range a {
		if _, ok := b[key]; !ok {
			rules[key] = nil
		}
	}
	for key, value := range b {
		if was, ok := a[key]; !ok || !reflect.DeepEqual(was, value) {
			rules[key] = value
		}
	}
	out := map[string]any{}
	if len(rules) > 0 {
		out["rules"] = rules
	}
	if !reflect.DeepEqual(base[directives], here[directives]) {
		out[directives] = here[directives]
		if here[directives] == nil {
			out[directives] = false
		}
	}
	return out
}

// onePackage is the config of one package, nil where no rule of it runs anywhere in it.
func onePackage(req buildRequest, pkg packageEntries) (map[string]any, []notDone, error) {
	var plain []packageEntry
	var scopes []string
	scoped := map[string][]packageEntry{}
	for _, e := range pkg.Entries {
		if len(e.Files)+len(e.Exempt) == 0 {
			plain = append(plain, e)
			continue
		}
		key, _ := json.Marshal([][]string{e.Files, e.Exempt})
		if scoped[string(key)] == nil {
			scopes = append(scopes, string(key))
		}
		scoped[string(key)] = append(scoped[string(key)], e)
	}
	config, _, err := settings(at(req, plain, pkg.Folder))
	if err != nil {
		return nil, nil, err
	}
	var overrides []map[string]any
	var missed []notDone
	globs := func(list []string) []string {
		out := []string{}
		for _, g := range list {
			out = append(out, inside(pkg.Folder, g))
		}
		return out
	}
	for _, key := range scopes {
		entries := scoped[key]
		here, _, err := settings(at(req, entries, pkg.Folder))
		if err != nil {
			return nil, nil, err
		}
		files := []string{"**/*"}
		if len(entries[0].Files) > 0 {
			files = globs(entries[0].Files)
		}
		rules := here["rules"].(map[string]any)
		if len(rules) == 0 && here[directives] == nil {
			continue
		}
		here["files"] = files
		overrides = append(overrides, here)
		// Stylelint's overrides have no exclusion, so the exempt files take a later object that switches the rules off
		if len(entries[0].Exempt) > 0 {
			off := map[string]any{}
			for rule := range rules {
				off[rule] = nil
			}
			overrides = append(overrides, map[string]any{"files": globs(entries[0].Exempt), "rules": off})
		}
	}
	below := decidedBelow(req, pkg.Folder)
	// Of a scoped entry, a folder can only switch a rule off: a later override does that, and the project's own setting
	// still wins over it. Another value would need "these files within that folder", which Stylelint cannot name.
	for _, key := range scopes {
		entries := scoped[key]
		was, _, err := settings(at(req, entries, pkg.Folder))
		if err != nil {
			return nil, nil, err
		}
		for _, f := range below {
			here, _, err := settings(at(req, entries, f))
			if err != nil {
				return nil, nil, err
			}
			plainHere, _, err := settings(at(req, plain, f))
			if err != nil {
				return nil, nil, err
			}
			off := map[string]any{}
			changed := !reflect.DeepEqual(was[directives], here[directives])
			for rule, value := range was["rules"].(map[string]any) {
				now, ok := here["rules"].(map[string]any)[rule]
				switch {
				case !ok || now == nil && value != nil:
					if plainHere["rules"].(map[string]any)[rule] == nil {
						off[rule] = nil
					}
				case !reflect.DeepEqual(now, value):
					changed = true
				}
			}
			if len(off) > 0 {
				overrides = append(overrides, map[string]any{"files": []string{folderGlob(pkg.Folder, f)}, "rules": off})
			}
			if !changed {
				continue
			}
			for _, e := range entries {
				for _, rule := range e.Rules {
					missed = append(missed, notDone{Rule: rule, What: "change-folder", Folders: []string{f}, Why: e.Key + " holds in some files only, and Stylelint cannot name those files within a folder"})
				}
			}
		}
	}
	for _, f := range below {
		here, _, err := settings(at(req, plain, f))
		if err != nil {
			return nil, nil, err
		}
		// against the folder above it that is written, else the package
		above := pkg.Folder
		for _, o := range below {
			if o != f && under(f, o) {
				above = o
			}
		}
		base, _, err := settings(at(req, plain, above))
		if err != nil {
			return nil, nil, err
		}
		if diff := differing(base, here); len(diff) > 0 {
			diff["files"] = []string{folderGlob(pkg.Folder, f)}
			overrides = append(overrides, diff)
		}
	}
	if len(overrides) > 0 {
		config["overrides"] = overrides
	}
	if len(config["rules"].(map[string]any)) == 0 && config[directives] == nil && len(overrides) == 0 {
		return nil, missed, nil
	}
	return config, missed, nil
}

// unwarned is a level warn on a part of a shared setting, which has one severity for all its parts.
func unwarned(req buildRequest) []notDone {
	var out []notDone
	for _, l := range req.Level {
		if l.Level != levelWarn {
			continue
		}
		for _, pkg := range req.Packages {
			for _, e := range pkg.Entries {
				if _, _, part := splitPart(e.Key); (part || e.Key == directives) && slices.Contains(e.Rules, l.Rule) {
					out = append(out, notDone{Rule: l.Rule, What: "level-warn", Folders: l.Folders, Why: e.Key + " has no severity of its own"})
				}
			}
		}
	}
	return out
}

// shownFile is the second file, which Stylelint never loads: the rules at report, and the values that wait for a person.
func shownFile(req buildRequest) (string, error) {
	var report []levelled
	for _, l := range req.Level {
		if l.Level == levelReport {
			report = append(report, l)
		}
	}
	if len(report)+len(req.Shown) == 0 {
		return "", nil
	}
	b, err := json.MarshalIndent(struct {
		Report []levelled     `json:"report"`
		Shown  []changedValue `json:"shown"`
	}{report, req.Shown}, "", "  ")
	return string(b) + "\n", err
}

func (Stylelint) build(req buildRequest) (buildResponse, error) {
	out := buildResponse{Files: []builtFile{}, Requires: []struct{}{}, Lines: []addedLine{}, NotDone: []notDone{}}
	out.NotDone = append(out.NotDone, unwarned(req)...)
	packages := slices.SortedFunc(slices.Values(req.Packages), func(a, b packageEntries) int { return strings.Compare(a.Folder, b.Folder) })
	for _, pkg := range packages {
		config, missed, err := onePackage(req, pkg)
		if err != nil {
			return buildResponse{}, err
		}
		out.NotDone = append(out.NotDone, missed...)
		if config == nil {
			continue
		}
		text, err := written(req.Mark, maps.Clone(config))
		if err != nil {
			return buildResponse{}, err
		}
		out.Files = append(out.Files, builtFile{Path: path.Join(pkg.Folder, builtName), Text: text, Role: "built", Folder: pkg.Folder})
		out.Lines = append(out.Lines, addedLine{Folder: pkg.Folder, File: ownFile(req.Own, pkg.Folder), At: "/extends", Form: "list", Target: target(pkg.Folder)})
	}
	shown, err := shownFile(req)
	if err != nil {
		return buildResponse{}, err
	}
	if shown != "" {
		out.Files = append(out.Files, builtFile{Path: shownName, Text: shown, Role: "shown"})
	}
	return out, nil
}
