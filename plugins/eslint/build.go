package main

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// build writes the config file the project's own config imports: the rule book's entries of each package in the files
// they hold in, then what a project decided for some folders. gragas settles everything before the call, so no plugin
// decides who wins, and the same call gives the same bytes.

const (
	builtPath   = "eslint.config.mjs"
	shownPath   = "eslint.shown.json"
	builtTarget = "./.gragas/presets/eslint/" + builtPath

	levelReport = wire.SetReport
	levelWarn   = wire.SetWarn
)

// The shapes of a build are the wire's own.
type (
	levelled     = wire.RuleLevel
	changedValue = wire.RuleChange
)

// group is the entries that hold in the same files, written by the preset writer as one run of objects.
type group struct {
	at      scope
	entries []wire.PresetEntry
}

type groups struct {
	byScope map[string]*group
	order   []string
}

func (g *groups) add(at scope, e wire.PresetEntry) {
	key, _ := json.Marshal([]any{at.within, at.exempt})
	if g.byScope == nil {
		g.byScope = map[string]*group{}
	}
	found := g.byScope[string(key)]
	if found == nil {
		found = &group{at: at}
		g.byScope[string(key)] = found
		g.order = append(g.order, string(key))
	}
	found.entries = append(found.entries, e)
}

// fromConfig is a glob from the repository's root as the config in stands reads it: ESLint counts the globs of an
// imported object from the folder of the project's own config. False where no file it names is below that folder.
func fromConfig(stands, glob string) (string, bool) {
	if stands == "" || strings.HasPrefix(glob, "**/") {
		return glob, true
	}
	return strings.CutPrefix(glob, globbed(stands)+"/")
}

// allOf is every file of a folder as the config in stands names it, "" where that is every file the config reads. The
// folder is cut before it is escaped. False where the folder is not below the config's.
func allOf(stands, folder string) (string, bool) {
	if under(stands, folder) {
		return "", true
	}
	if stands != "" {
		rest, ok := strings.CutPrefix(folder, stands+"/")
		if !ok {
			return "", false
		}
		folder = rest
	}
	return globbed(folder) + "/**", true
}

// scopeOf is where an entry of a package holds: its files, or the package's folder, and below folder where one is named.
// False where it holds in nothing the config in stands reads.
func scopeOf(stands, pkg string, e packageEntry, folder string) (scope, bool) {
	var at scope
	for _, g := range e.Exempt {
		if rel, ok := fromConfig(stands, g); ok {
			at.exempt = append(at.exempt, rel)
		}
	}
	for _, g := range e.Files {
		if rel, ok := fromConfig(stands, g); ok {
			at.within = append(at.within, []string{rel})
		}
	}
	if len(e.Files) > 0 && len(at.within) == 0 {
		return at, false
	}
	narrowed := folder
	if narrowed == "" && len(e.Files) == 0 {
		narrowed = pkg
	}
	if narrowed == "" || (narrowed == pkg && len(e.Files) > 0) {
		return at, true
	}
	all, ok := allOf(stands, narrowed)
	if !ok || all == "" {
		return at, ok
	}
	if len(at.within) == 0 {
		at.within = [][]string{{}}
	}
	for i := range at.within {
		at.within[i] = append([]string{all}, at.within[i]...)
	}
	return at, true
}

// unglobbed is the folder a glob of leaveOut names.
func unglobbed(glob string) string {
	var b strings.Builder
	escaped := false
	for _, c := range strings.TrimSuffix(glob, "/**") {
		if c == '\\' && !escaped {
			escaped = true
			continue
		}
		escaped = false
		b.WriteRune(c)
	}
	return b.String()
}

// reached is the folders of a package a decision holds in: the package's own where the decision is of it or of a folder
// above it, else the folders below it the decision names.
func reached(folders []string, pkg string) []string {
	if len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return under(pkg, f) }) {
		return []string{pkg}
	}
	var out []string
	for _, f := range folders {
		if under(f, pkg) {
			out = append(out, f)
		}
	}
	return out
}

// oneRule reports whether an entry is written as a rule of its own, which a later object can set again. A ban is merged
// with others into one rule, and the settings of linterOptions are no rule.
func oneRule(key string) bool {
	_, _, ban := splitBan(key)
	return !ban && key != directivesKey && key != noInlineKey
}

// leftOutBy is the rules of the entries of a key that the request leaves out in folder, in the request's order.
func leftOutBy(req wire.BuildRequest, key, folder string) []string {
	var out []string
	for _, pkg := range req.Packages {
		for _, e := range pkg.Entries {
			if e.Key != key {
				continue
			}
			for _, rule := range e.Rules {
				left := slices.ContainsFunc(req.LeftOut, func(d wire.RuleLeftOut) bool {
					return d.Rule == rule && slices.ContainsFunc(d.Folders, func(f string) bool { return under(folder, f) })
				})
				if left && !slices.Contains(out, rule) {
					out = append(out, rule)
				}
			}
		}
	}
	return out
}

// Build writes the config file the project's own config imports, and beside it what is only shown.
func (e Eslint) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: []wire.NotDone{}}

	// each package's entries are written once as they were sent, so that a refusal points at the entry it is of
	for i, pkg := range req.Packages {
		var sent []wire.PresetEntry
		for _, entry := range pkg.Entries {
			sent = append(sent, entry.PresetEntry)
		}
		if _, _, err := e.written(req.ToolVersion, req.Mark, sent, scope{}); err != nil {
			var refused *wire.Error
			if errors.As(err, &refused) && strings.HasPrefix(refused.Path, "/entries/") {
				moved := *refused
				moved.Path = "/packages/" + strconv.Itoa(i) + refused.Path
				return wire.BuildResponse{}, &moved
			}
			return wire.BuildResponse{}, err
		}
	}

	// a rule at report is in no built file, as a rule left out is
	left := slices.Clone(req.LeftOut)
	for _, l := range req.Level {
		if l.Level == levelReport {
			left = append(left, wire.RuleLeftOut{Rule: l.Rule, Folders: l.Folders})
		}
	}
	packages, offs, missed := leaveOut(req.Packages, left)
	out.NotDone = append(out.NotDone, missed...)

	var base, changed, warned groups
	for _, pkg := range packages {
		for _, entry := range pkg.Entries {
			if at, ok := scopeOf(req.StandsAt, pkg.Folder, entry, ""); ok {
				base.add(at, entry.PresetEntry)
			}
		}
	}
	for _, pkg := range packages {
		for _, c := range req.Changed {
			at := slices.IndexFunc(pkg.Entries, func(p packageEntry) bool { return p.Key == c.Key && p.Target == c.Target })
			if at < 0 {
				continue
			}
			for _, folder := range reached(c.Folders, pkg.Folder) {
				if !oneRule(c.Key) {
					out.NotDone = append(out.NotDone, wire.NotDone{Rule: c.Rule, What: "change-folder", Folders: []string{folder}, Why: c.Key + " is not written as a rule of its own"})
					continue
				}
				entry := pkg.Entries[at].PresetEntry
				entry.Value = c.Value
				if held, ok := scopeOf(req.StandsAt, pkg.Folder, pkg.Entries[at], folder); ok {
					changed.add(held, entry)
				}
			}
		}
		for _, l := range req.Level {
			if l.Level != levelWarn {
				continue
			}
			for _, entry := range pkg.Entries {
				if !slices.Contains(entry.Rules, l.Rule) {
					continue
				}
				for _, folder := range reached(l.Folders, pkg.Folder) {
					if !oneRule(entry.Key) {
						out.NotDone = append(out.NotDone, wire.NotDone{Rule: l.Rule, What: "level-warn", Folders: []string{folder}, Why: entry.Key + " is not written as a rule of its own"})
						continue
					}
					if held, ok := scopeOf(req.StandsAt, pkg.Folder, entry, folder); ok {
						warned.add(held, wire.PresetEntry{Key: entry.Key})
					}
				}
			}
		}
	}

	config := flatConfig{}
	imported := map[string][]string{} // a package to the rules that need it
	write := func(g *group) error {
		parts, notWritten, err := e.written(req.ToolVersion, req.Mark, g.entries, g.at)
		if err != nil {
			return err
		}
		for _, n := range notWritten {
			n.Folders = []string{}
			out.NotDone = append(out.NotDone, n)
		}
		if len(parts) != 1 {
			return plugin.Bugf("build: the preset writer gave %d files", len(parts))
		}
		config.head = parts[0].head
		for _, line := range parts[0].imports {
			if !slices.Contains(config.imports, line) {
				config.imports = append(config.imports, line)
			}
		}
		for _, object := range parts[0].objects {
			if !slices.Contains(config.objects, object) {
				config.objects = append(config.objects, object)
			}
		}
		for _, entry := range g.entries {
			i := strings.LastIndex(entry.Key, "/")
			if i < 0 {
				continue
			}
			if r, ok := registry[entry.Key[:i]]; ok {
				imported[r.pkg] = append(imported[r.pkg], entry.Rules...)
			}
		}
		return nil
	}
	for _, list := range []groups{base, changed} {
		for _, key := range list.order {
			if err := write(list.byScope[key]); err != nil {
				return wire.BuildResponse{}, err
			}
		}
	}
	// a build with no entry to write still answers its file, which the line the project adds imports
	if len(base.order)+len(changed.order) == 0 {
		if err := write(&group{}); err != nil {
			return wire.BuildResponse{}, err
		}
	}
	// a level and a rule switched off set one rule again, after the object that wrote it
	for _, key := range warned.order {
		g := warned.byScope[key]
		var rules []string
		for _, entry := range g.entries {
			rules = append(rules, "      "+quote(entry.Key)+": \"warn\"")
		}
		slices.Sort(rules)
		config.objects = append(config.objects, "  {\n"+g.at.head([]string{flatFiles})+"    \"rules\": {\n"+strings.Join(slices.Compact(rules), ",\n")+"\n    }\n  }")
	}
	for _, off := range offs {
		folder := unglobbed(off.Files)
		if !oneRule(off.Key) {
			for _, rule := range leftOutBy(req, off.Key, folder) {
				out.NotDone = append(out.NotDone, wire.NotDone{Rule: rule, What: "leave-out-folder", Folders: []string{folder}, Why: off.Key + " is not written as a rule of its own"})
			}
			continue
		}
		files, ok := allOf(req.StandsAt, folder)
		if !ok {
			continue
		}
		if files == "" {
			files = "**/*"
		}
		config.objects = append(config.objects, "  {\n"+scope{}.head([]string{files})+"    \"rules\": {\n      "+quote(off.Key)+": \"off\"\n    }\n  }")
	}

	// without a tsconfig.json the typed rules stop the tool, and the file is where its reader learns why
	if slices.ContainsFunc(config.objects, func(o string) bool { return strings.Contains(o, projectService) }) {
		config.head += "// " + tsconfigNote + "\n"
	}
	out.Files = append(out.Files, wire.BuiltFile{Path: builtPath, Text: config.assemble(), Role: wire.RoleBuilt})
	if len(config.objects) > 0 {
		file := builtPath
		if len(req.Own) == 1 {
			file = req.Own[0].Path
		}
		target := builtTarget
		if req.StandsAt != "" {
			target = strings.Repeat("../", strings.Count(req.StandsAt, "/")+1) + strings.TrimPrefix(builtTarget, "./")
		}
		out.Lines = append(out.Lines, wire.AddLine{Folder: req.StandsAt, File: file, Form: wire.FormModule, Target: target})
	}
	shown, err := shownFile(req)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	if shown != "" {
		out.Files = append(out.Files, wire.BuiltFile{Path: shownPath, Text: shown, Role: wire.RoleShown})
	}
	for _, name := range slices.Sorted(maps.Keys(imported)) {
		rules := imported[name]
		slices.Sort(rules)
		out.Requires = append(out.Requires, wire.Requirement{Name: name, Rules: slices.Compact(rules)})
	}
	return out, nil
}

// shownFile is the second file, which the build never loads: the rules at report, and the values that wait for a person.
func shownFile(req wire.BuildRequest) (string, error) {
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
