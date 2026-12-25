package main

import (
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// build writes, for each package, the config the package's own html-validate config extends. html-validate's config
// has no overrides for folders or files, so what holds in part of a package only is not done and is said.

const (
	builtName  = ".htmlvalidate.mjs"
	shownName  = "htmlvalidate.shown.json"
	presetsDir = ".gragas/presets/html-validate"
	ownName    = ".htmlvalidate.json"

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

// decided is whether a decision holds in the whole of a package, and else the folders below it that it names.
func decided(folders []string, pkg string) (whole bool, below []string) {
	if len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return under(pkg, f) }) {
		return true, nil
	}
	for _, f := range folders {
		if under(f, pkg) {
			below = append(below, f)
		}
	}
	return false, below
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

// onePackage is a package's entries as the decisions leave them, and what could not be done in it.
func onePackage(req buildRequest, pkg packageEntries) ([]wire.PresetEntry, []notDone) {
	entries := []wire.PresetEntry{}
	var missed []notDone
	miss := func(rule, what string, folders []string, why string) {
		missed = append(missed, notDone{Rule: rule, What: what, Folders: folders, Why: why})
	}
	const narrow = "html-validate's config names no folder below its own"
	// off reports whether a rule is out of the whole package, and says where it could only be out of a part
	off := func(rule string, folders []string, what string) bool {
		whole, below := decided(folders, pkg.Folder)
		if len(below) > 0 {
			miss(rule, what, below, narrow)
		}
		return whole
	}
	for _, entry := range pkg.Entries {
		if len(entry.Files)+len(entry.Exempt) > 0 {
			for _, rule := range entry.Rules {
				miss(rule, "leave-out-folder", []string{pkg.Folder}, entry.Key+" holds in some files only, and html-validate's config names none: it is not written")
			}
			continue
		}
		live := slices.DeleteFunc(slices.Clone(entry.Rules), func(rule string) bool {
			out := false
			for _, d := range req.LeftOut {
				if d.Rule == rule {
					out = off(rule, d.Folders, "leave-out-folder") || out
				}
			}
			for _, l := range req.Level {
				if l.Rule == rule && l.Level == levelReport {
					out = off(rule, l.Folders, "level-report") || out
				}
			}
			return out
		})
		if len(entry.Rules) > 0 && len(live) == 0 {
			continue
		}
		e := entry.PresetEntry
		for _, c := range req.Changed {
			if c.Key != e.Key || c.Target != e.Target {
				continue
			}
			// an entry of html-validate holds options where another tool's holds a value
			if off(c.Rule, c.Folders, "change-folder") {
				e.Options = c.Value
			}
		}
		for _, l := range req.Level {
			if l.Level == levelWarn && slices.Contains(e.Rules, l.Rule) && off(l.Rule, l.Folders, "level-warn") {
				e.Severity = wire.SeverityWarning
			}
		}
		entries = append(entries, e)
	}
	return entries, missed
}

func (HTMLValidate) build(req buildRequest) (buildResponse, error) {
	out := buildResponse{Files: []builtFile{}, Requires: []struct{}{}, Lines: []addedLine{}, NotDone: []notDone{}}
	packages := slices.SortedFunc(slices.Values(req.Packages), func(a, b packageEntries) int { return strings.Compare(a.Folder, b.Folder) })
	for _, pkg := range packages {
		entries, missed := onePackage(req, pkg)
		out.NotDone = append(out.NotDone, missed...)
		rules, err := settings(entries)
		if err != nil {
			return buildResponse{}, err
		}
		// no root here: it would stop the project's own config inheriting from the folders above it
		text, err := written(req.Mark, map[string]any{"rules": rules})
		if err != nil {
			return buildResponse{}, err
		}
		out.Files = append(out.Files, builtFile{Path: path.Join(pkg.Folder, builtName), Text: text, Role: "built", Folder: pkg.Folder})
		out.Lines = append(out.Lines, addedLine{Folder: pkg.Folder, File: ownFile(req.Own, pkg.Folder), At: "/extends", Form: "list", Target: target(pkg.Folder)})
	}
	var report []levelled
	for _, l := range req.Level {
		if l.Level == levelReport {
			report = append(report, l)
		}
	}
	if len(report)+len(req.Shown) > 0 {
		b, err := json.MarshalIndent(struct {
			Report []levelled     `json:"report"`
			Shown  []changedValue `json:"shown"`
		}{report, req.Shown}, "", "  ")
		if err != nil {
			return buildResponse{}, err
		}
		out.Files = append(out.Files, builtFile{Path: shownName, Text: string(b) + "\n", Role: "shown"})
	}
	return out, nil
}
