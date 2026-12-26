package main

import (
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// build writes one tsconfig file for each package's folder, which the package's own tsconfig.json extends. A compiler
// option holds for every file of one tsconfig, so an entry's files and exemptions do not narrow it, nor do the packages
// below the folder, and what a project decided for a folder below a package's is not done. Each of these is in not_done. gragas settles everything before the call.

const (
	builtName  = "tsconfig.json"
	shownName  = "tsc.shown.json"
	presetsDir = ".gragas/presets/tsc"
)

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

// unnarrowed is what no line of a built file can narrow: an entry's files and exemptions, and the files of a package
// below another, which the tsconfig.json above takes in with its own options.
func unnarrowed(packages []wire.BuildPackage) []wire.NotDone {
	var missed []wire.NotDone
	say := func(e wire.BuildEntry, what, folder, why string) {
		for _, rule := range e.Rules {
			missed = append(missed, wire.NotDone{Rule: rule, What: what, Folders: []string{folder}, Why: why})
		}
	}
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			if len(e.Files) > 0 {
				say(e, "files", pkg.Folder, "a compiler option holds for every file of one tsconfig")
			}
			if len(e.Exempt) > 0 {
				say(e, "exempt", pkg.Folder, "a compiler option holds for every file of one tsconfig")
			}
			for _, inner := range packages {
				if inner.Folder == pkg.Folder || !under(inner.Folder, pkg.Folder) {
					continue
				}
				same := slices.ContainsFunc(inner.Entries, func(o wire.BuildEntry) bool {
					return o.Key == e.Key && string(o.Value) == string(e.Value)
				})
				if !same {
					say(e, "exempt", inner.Folder, "the tsconfig.json above takes in this folder's files, so the option is reported there too")
				}
			}
		}
	}
	return missed
}

// changed gives the packages with each changed value on the entries of its key and target that hold its rule, and by
// package what of a change no line of a built file can do.
func changed(req wire.BuildRequest, packages []wire.BuildPackage, left []wire.RuleLeftOut) ([]wire.BuildPackage, [][]wire.NotDone) {
	out, missed := slices.Clone(packages), make([][]wire.NotDone, len(packages))
	for i, pkg := range out {
		out[i].Entries = slices.Clone(pkg.Entries)
		// a rule left out stays in the ids of an entry another rule keeps
		gone := func(rule string) bool {
			return slices.ContainsFunc(left, func(d wire.RuleLeftOut) bool {
				whole, _ := decided(d.Folders, pkg.Folder)
				return d.Rule == rule && whole
			})
		}
		for j, e := range pkg.Entries {
			for _, c := range req.Changed {
				if c.Key != e.Key || c.Target != e.Target || !slices.Contains(e.Rules, c.Rule) || gone(c.Rule) {
					continue
				}
				whole, below := decided(c.Folders, pkg.Folder)
				if !whole {
					if len(below) > 0 {
						missed[i] = append(missed[i], wire.NotDone{Rule: c.Rule, What: "change-folder", Folders: below, Why: "a compiler option holds for every file of one tsconfig"})
					}
					continue
				}
				out[i].Entries[j].Value = c.Value
				for _, rule := range e.Rules {
					asked := slices.ContainsFunc(req.Changed, func(o wire.RuleChange) bool {
						here, _ := decided(o.Folders, pkg.Folder)
						return o.Rule == rule && o.Key == c.Key && o.Target == c.Target && string(o.Value) == string(c.Value) && here
					})
					if !asked && !gone(rule) {
						missed[i] = append(missed[i], wire.NotDone{Rule: rule, What: "change", Folders: []string{pkg.Folder}, Why: "tsc has one value of " + c.Key + ", so the change for " + c.Rule + " holds for this rule too"})
					}
				}
			}
		}
	}
	return out, missed
}

// unheld names each changed value whose rule no entry of its key and target holds.
func unheld(req wire.BuildRequest) []wire.NotDone {
	var out []wire.NotDone
	for _, c := range req.Changed {
		if !slices.ContainsFunc(req.Packages, func(pkg wire.BuildPackage) bool {
			return slices.ContainsFunc(pkg.Entries, func(e wire.BuildEntry) bool {
				return e.Key == c.Key && e.Target == c.Target && slices.Contains(e.Rules, c.Rule)
			})
		}) {
			out = append(out, wire.NotDone{Rule: c.Rule, What: "change-folder", Folders: append([]string{}, c.Folders...), Why: "no entry of " + c.Key + " holds the rule"})
		}
	}
	return out
}

// Build is the built files of every package.
func (t Tsc) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: []wire.NotDone{}}
	// each package's entries are written once as they were sent, so that a refusal points at the entry it is of
	for i, pkg := range req.Packages {
		sent := []wire.PresetEntry{}
		for _, e := range pkg.Entries {
			sent = append(sent, e.PresetEntry)
		}
		if _, _, err := t.written(req.ToolVersion, req.Mark, sent); err != nil {
			return wire.BuildResponse{}, ofPackage(i, err)
		}
	}

	// a rule at report is in no built file, as a rule left out is
	left := slices.Clone(req.LeftOut)
	var report []wire.RuleLevel
	for _, l := range req.Level {
		if l.Level == wire.SetReport {
			left = append(left, wire.RuleLeftOut{Rule: l.Rule, Folders: l.Folders})
			report = append(report, l)
		}
	}
	packages, offs, missed := leaveOut(req.Packages, left)
	out.NotDone = append(out.NotDone, missed...)

	// the changes come first: what cannot be narrowed is judged on the values the files will hold
	packages, changes := changed(req, packages, left)
	out.NotDone = append(out.NotDone, unheld(req)...)
	out.NotDone = append(out.NotDone, unnarrowed(packages)...)

	for at, pkg := range packages {
		out.NotDone = append(out.NotDone, changes[at]...)
		entries := []wire.PresetEntry{}
		for _, e := range pkg.Entries {
			entries = append(entries, e.PresetEntry)
		}
		for _, e := range entries {
			for _, l := range req.Level {
				if l.Level != wire.SetWarn || !slices.Contains(e.Rules, l.Rule) {
					continue
				}
				whole, below := decided(l.Folders, pkg.Folder)
				if whole {
					below = []string{pkg.Folder}
				}
				if len(below) > 0 {
					out.NotDone = append(out.NotDone, wire.NotDone{Rule: l.Rule, What: "level-warn", Folders: below, Why: "tsc has no warning level"})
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
		text, notes, err := t.written(req.ToolVersion, req.Mark, entries)
		if err != nil {
			return wire.BuildResponse{}, err
		}
		// what the writer still says of an entry it wrote is of its level: a trial entry fails as an error
		for _, n := range notes {
			n.What, n.Folders = "level-warn", []string{pkg.Folder}
			out.NotDone = append(out.NotDone, n)
		}
		// a file is written for a package with no entry left too: the project's line names it
		file := path.Join(pkg.Folder, builtName)
		out.Files = append(out.Files, wire.BuiltFile{Path: file, Text: text, Role: wire.RoleBuilt, Folder: pkg.Folder})
		out.Lines = append(out.Lines, wire.AddLine{Folder: pkg.Folder, File: file, At: "/extends", Form: "string", Target: targetFrom(pkg.Folder)})
	}

	if len(report)+len(req.Shown) > 0 {
		b, err := json.MarshalIndent(struct {
			Report []wire.RuleLevel  `json:"report"`
			Shown  []wire.RuleChange `json:"shown"`
		}{report, req.Shown}, "", "  ")
		if err != nil {
			return wire.BuildResponse{}, err
		}
		out.Files = append(out.Files, wire.BuiltFile{Path: shownName, Text: string(b) + "\n", Role: wire.RoleShown})
	}
	return out, nil
}

// ofPackage moves a refusal of one package's entries to where they stand in the request.
func ofPackage(i int, err error) error {
	var refused *wire.Error
	if !errors.As(err, &refused) {
		return err
	}
	at := strings.TrimPrefix(refused.Path, "/packages/0")
	if !strings.HasPrefix(at, "/entries") {
		return err
	}
	moved := *refused
	moved.Path = "/packages/" + strconv.Itoa(i) + at
	return &moved
}
