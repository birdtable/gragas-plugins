package main

import (
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// build writes one tsconfig file for each package's folder, which the package's own tsconfig.json extends. A compiler
// option holds for every file of one tsconfig, so an entry's files and exemptions do not narrow it, and what a project
// decided for a folder below a package's is not done. gragas settles everything before the call.

const (
	builtName  = "tsconfig.json"
	shownName  = "tsc.shown.json"
	presetsDir = ".gragas/presets/tsc"

	levelReport = "report"
	levelWarn   = "warn"
)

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

type buildResponse struct {
	Files    []builtFile `json:"files"`
	Requires []struct{}  `json:"requires"`
	Lines    []addedLine `json:"lines"`
	NotDone  []notDone   `json:"not_done"`
}

// targetFrom is the built file of a package's folder, as that folder's tsconfig.json names it.
func targetFrom(folder string) string {
	up := "./"
	if folder != "" {
		up = strings.Repeat("../", strings.Count(folder, "/")+1)
	}
	return up + path.Join(presetsDir, folder, builtName)
}

// decided is the folders of a package a decision is of: the package's own where the decision is of it or of a folder
// above it, and apart from it the folders below it the decision names.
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

func (t Tsc) build(req buildRequest) (buildResponse, error) {
	out := buildResponse{Files: []builtFile{}, Requires: []struct{}{}, Lines: []addedLine{}, NotDone: []notDone{}}
	tooNarrow := func(rule, what string, folders []string) {
		out.NotDone = append(out.NotDone, notDone{Rule: rule, What: what, Folders: folders, Why: "a compiler option holds for every file of one tsconfig"})
	}

	// a rule at report is in no built file, as a rule left out is
	left := slices.Clone(req.LeftOut)
	var report []levelled
	for _, l := range req.Level {
		if l.Level == levelReport {
			left = append(left, decision{Rule: l.Rule, Folders: l.Folders})
			report = append(report, l)
		}
	}
	packages, offs, missed := leaveOut(req.Packages, left)
	out.NotDone = append(out.NotDone, missed...)

	for _, pkg := range packages {
		entries := slices.Clone(pkg.Entries)
		for i, e := range entries {
			for _, c := range req.Changed {
				if c.Key != e.Key || c.Target != e.Target {
					continue
				}
				whole, below := decided(c.Folders, pkg.Folder)
				if whole {
					entries[i].Value = c.Value
				} else if len(below) > 0 {
					tooNarrow(c.Rule, "change-folder", below)
				}
			}
			for _, l := range req.Level {
				if l.Level != levelWarn || !slices.Contains(e.Rules, l.Rule) {
					continue
				}
				whole, below := decided(l.Folders, pkg.Folder)
				if whole {
					below = []string{pkg.Folder}
				}
				if len(below) > 0 {
					out.NotDone = append(out.NotDone, notDone{Rule: l.Rule, What: "level-warn", Folders: below, Why: "tsc has no warning level"})
				}
			}
		}
		for _, off := range offs {
			if off.Folder != pkg.Folder {
				continue
			}
			value := wire.Value("false")
			if off.Value {
				value = wire.Value("true")
			}
			entries = append(entries, wire.PresetEntry{Key: off.Key, Target: "source", Severity: wire.SeverityError, Value: value, Rules: []string{off.Key}})
		}
		if entries == nil {
			entries = []wire.PresetEntry{}
		}
		resp, err := t.Preset(wire.PresetRequest{ToolVersion: req.ToolVersion, Mark: req.Mark, Entries: entries})
		if err != nil {
			return buildResponse{}, err
		}
		if len(resp.Files) != 1 {
			return buildResponse{}, plugin.Bugf("build: the preset writer gave %d files", len(resp.Files))
		}
		// a file is written for a package with no entry left too: the project's line names it
		out.Files = append(out.Files, builtFile{Path: path.Join(pkg.Folder, builtName), Text: resp.Files[0].Text, Role: "built", Folder: pkg.Folder})
		out.Lines = append(out.Lines, addedLine{Folder: pkg.Folder, File: path.Join(pkg.Folder, builtName), At: "/extends", Form: "string", Target: targetFrom(pkg.Folder)})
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
