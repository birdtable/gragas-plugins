package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// build writes one rules.yml for every package, which the project's sgconfig.yml names by its folder in ruleDirs. A
// rule is held to the folders that have it by its own files and ignores, which ast-grep counts from sgconfig.yml's
// folder, so the file's own place does not matter. The project's own rules are not merged in: ast-grep reads them from
// their own folders, and compare says what they do to the rulebook's. gragas settles everything before the call.

const (
	shownName  = "shown.json"
	presetsDir = ".gragas/presets/ast-grep"
)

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

// everything is the glob of every file of a folder.
func everything(folder string) string {
	if folder == "" {
		return "**"
	}
	return plain.Replace(folder) + "/**"
}

// inside is a glob of an entry, counted from the root, as it holds in a package's folder: one that names the folder
// first, or one at any depth. It answers false for any other.
func inside(glob, folder string) (string, bool) {
	switch {
	case folder == "" || strings.HasPrefix(glob, folder+"/"):
		return glob, true
	case strings.HasPrefix(glob, "**/"):
		return plain.Replace(folder) + "/" + glob, true
	}
	return "", false
}

// held is one rule of the built file: the entry as it is written, and where it holds.
type held struct {
	entry   wire.BuildEntry
	folders []string
	files   []string
	ignores []string
}

func (m merger) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: []wire.NotDone{}}
	// each package's entries are written once as they were sent, so that a refusal points at the entry it is of
	for i, pkg := range req.Packages {
		if _, err := m.written(req.ToolVersion, req.Mark, pkg.Entries); err != nil {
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
	packages, ignores, missed := leaveOut(req.Packages, left)
	out.NotDone = append(out.NotDone, missed...)

	rules := map[string]*held{}
	var keys []string
	for i, pkg := range packages {
		for _, e := range pkg.Entries {
			r, ok := rules[e.Key]
			if !ok {
				r = &held{entry: e, ignores: ignores[e.Key]}
				rules[e.Key] = r
				keys = append(keys, e.Key)
			} else if !sameRule(r.entry, e) {
				return wire.BuildResponse{}, plugin.Refusedf(fmt.Sprintf("/packages/%d/entries", i), "%s differs between two packages, and one rules.yml holds one rule of an id", e.Key)
			}
			r.folders = append(r.folders, pkg.Folder)
			if len(e.Files) == 0 {
				r.files = append(r.files, everything(pkg.Folder))
			}
			for _, g := range e.Files {
				if in, ok := inside(g, pkg.Folder); ok {
					r.files = append(r.files, in)
					continue
				}
				// held to the whole package, which is wider than asked
				r.files = append(r.files, everything(pkg.Folder))
				for _, rule := range e.Rules {
					out.NotDone = append(out.NotDone, wire.NotDone{Rule: rule, What: "files", Folders: []string{pkg.Folder}, Why: g + " cannot be held to the package's folder"})
				}
			}
			for _, g := range e.Exempt {
				if in, ok := inside(g, pkg.Folder); ok {
					r.ignores = append(r.ignores, in)
					continue
				}
				for _, rule := range e.Rules {
					out.NotDone = append(out.NotDone, wire.NotDone{Rule: rule, What: "exempt", Folders: []string{pkg.Folder}, Why: g + " cannot be held to the package's folder"})
				}
			}
		}
	}
	// a package that lacks a rule is not held to it by the package above it
	for _, key := range keys {
		r := rules[key]
		for _, pkg := range req.Packages {
			above := slices.ContainsFunc(r.folders, func(f string) bool { return f != pkg.Folder && under(pkg.Folder, f) })
			has := slices.ContainsFunc(pkg.Entries, func(e wire.BuildEntry) bool { return e.Key == key })
			if above && !has {
				r.ignores = append(r.ignores, everything(pkg.Folder))
			}
		}
	}

	for _, key := range keys {
		r := rules[key]
		for _, c := range req.Changed {
			if c.Key != key || c.Target != r.entry.Target {
				continue
			}
			whole, part := reaches(c.Folders, r.folders)
			if whole {
				r.entry.Value = c.Value
			} else if len(part) > 0 {
				out.NotDone = append(out.NotDone, wire.NotDone{Rule: c.Rule, What: "change-folder", Folders: part, Why: "one rules.yml holds one rule of an id"})
			}
		}
		for _, l := range req.Level {
			if l.Level != wire.SetWarn || !slices.Contains(r.entry.Rules, l.Rule) {
				continue
			}
			whole, part := reaches(l.Folders, r.folders)
			if whole {
				r.entry.Severity = wire.SeverityWarning
			} else if len(part) > 0 {
				out.NotDone = append(out.NotDone, wire.NotDone{Rule: l.Rule, What: "level-warn", Folders: part, Why: "one rules.yml holds one rule of an id"})
			}
		}
	}

	entries := []wire.BuildEntry{}
	for _, key := range keys {
		entries = append(entries, rules[key].entry)
	}
	resp, err := m.written(req.ToolVersion, req.Mark, entries)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	out.NotDone = append(out.NotDone, resp.NotDone...)
	for _, f := range resp.Files {
		if f.Text, err = narrowed(f.Text, rules); err != nil {
			return wire.BuildResponse{}, err
		}
		out.Files = append(out.Files, f)
	}
	out.Lines = append(out.Lines, wire.AddLine{Folder: "", File: "sgconfig.yml", At: "/ruleDirs", Form: "list", Target: presetsDir})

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

// written is the SDK's build of entries as one package at the root, which writes rules.yml. Where an entry holds is
// put on its rule afterwards (narrowed).
func (m merger) written(toolVersion, mark string, entries []wire.BuildEntry) (wire.BuildResponse, error) {
	whole := []wire.BuildEntry{}
	for _, e := range entries {
		whole = append(whole, wire.BuildEntry{PresetEntry: e.PresetEntry})
	}
	return m.Plugin.Build(wire.BuildRequest{ToolVersion: toolVersion, Mark: mark, Packages: []wire.BuildPackage{{Entries: whole}}})
}

// sameRule is whether two entries write the same rule document.
func sameRule(a, b wire.BuildEntry) bool {
	x, _ := json.Marshal(a.PresetEntry)
	y, _ := json.Marshal(b.PresetEntry)
	return string(x) == string(y)
}

// reaches is whether a decision is of every folder that has the rule, and else the folders it is of.
func reaches(decision, folders []string) (whole bool, part []string) {
	whole = true
	for _, f := range folders {
		all, below := decided(decision, f)
		if all {
			part = append(part, f)
		} else {
			whole = false
			part = append(part, below...)
		}
	}
	return whole, part
}

// narrowed is the built text with each rule's files and ignores on its document.
func narrowed(text string, rules map[string]*held) (string, error) {
	head, read, ok := jsonDocuments(text)
	if !ok {
		var err error
		if head, read, err = readDocuments(text); err != nil {
			return "", err
		}
	}
	var doc struct {
		Rules []json.RawMessage `json:"rules"`
	}
	if err := json.Unmarshal(read, &doc); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(head)
	for i, raw := range doc.Rules {
		if i > 0 {
			b.WriteString("---\n")
		}
		var members map[string]json.RawMessage
		if err := json.Unmarshal(raw, &members); err != nil {
			return "", err
		}
		var id string
		if err := json.Unmarshal(members["id"], &id); err != nil {
			return "", errors.New("a written rule has no id")
		}
		r := rules[id]
		if r == nil {
			return "", fmt.Errorf("a written rule has the id %s, which no entry has", strconv.Quote(id))
		}
		files := r.files
		if slices.Contains(files, "**") {
			files = nil
		}
		changedRule := false
		for name, globs := range map[string][]string{"files": files, "ignores": r.ignores} {
			if len(globs) == 0 {
				continue
			}
			if _, own := members[name]; own {
				return "", plugin.Refusedf("/packages", "%s has its own %s, which this plugin does not narrow", id, name)
			}
			slices.Sort(globs)
			v, err := json.Marshal(slices.Compact(globs))
			if err != nil {
				return "", err
			}
			members[name], changedRule = v, true
		}
		if changedRule {
			var err error
			if raw, err = json.Marshal(members); err != nil {
				return "", err
			}
		}
		b.Write(raw)
		b.WriteString("\n")
	}
	return b.String(), nil
}

// ofPackage moves a refusal of one package's entries to where they stand in the request.
func ofPackage(i int, err error) error {
	var refused *wire.Error
	if !errors.As(err, &refused) {
		return err
	}
	at, ok := strings.CutPrefix(refused.Path, "/packages/0/")
	if !ok {
		return err
	}
	moved := *refused
	moved.Path = "/packages/" + strconv.Itoa(i) + "/" + at
	return &moved
}
