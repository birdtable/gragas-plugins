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
	shownPath   = "eslint.shown.mjs"
	builtTarget = "./.gragas/presets/eslint/" + builtPath

	levelReport = wire.SetReport
	levelWarn   = wire.SetWarn
)

// What the built file says of files that are not the project's source. ESLint reads a config by its default export
// alone, so the one rule against that export cannot hold in a config file, and gragas's placed files are not the
// project's to mend. The read takes these two objects out of the built text before it scans it: see builtText.
const (
	defaultExportRule = "import-x/no-default-export"
	configFiles       = "eslint.config.{js,mjs,cjs,ts,mts,cts}"
	placedFiles       = ".gragas/presets/**"
	// no vendored code and no Python environment is the project's source either, and ESLint itself leaves out neither
	vendorFiles  = "**/vendor/**"
	venvFiles    = "**/.venv/**"
	ignorePlaced = "  {\n    \"ignores\": [\n      \"" + placedFiles + "\",\n      \"" + vendorFiles + "\",\n      \"" + venvFiles + "\"\n    ]\n  }"
)

// configsOff switches the rule off in ESLint's own config file, at the root and in each package's folder.
func configsOff(packages []packageEntries) string {
	files := []string{quote(configFiles)}
	for _, pkg := range packages {
		if pkg.Folder != "" {
			files = append(files, quote(globbed(pkg.Folder)+"/"+configFiles))
		}
	}
	slices.Sort(files)
	return "  {\n    \"files\": [\n      " + strings.Join(slices.Compact(files), ",\n      ") + "\n    ],\n    \"rules\": {\n      " + quote(defaultExportRule) + ": \"off\"\n    }\n  }"
}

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

// allOf is every file of a folder, "" where that is every file there is. Every glob counts from the repository's
// root: gragas sends a project's folders as its config counts them.
func allOf(folder string) string {
	if folder == "" {
		return ""
	}
	return globbed(folder) + "/**"
}

// scopeOf is where an entry of a package holds: its files, or the package's folder, and below folder where one is named.
func scopeOf(pkg string, e packageEntry, folder string) scope {
	at := scope{exempt: slices.Clone(e.Exempt)}
	for _, g := range e.Files {
		at.within = append(at.within, []string{g})
	}
	narrowed := folder
	if narrowed == "" && len(e.Files) == 0 {
		narrowed = pkg
	}
	if narrowed == "" || (narrowed == pkg && len(e.Files) > 0) {
		return at
	}
	if len(at.within) == 0 {
		at.within = [][]string{{}}
	}
	for i := range at.within {
		at.within[i] = append([]string{allOf(narrowed)}, at.within[i]...)
	}
	return at
}

// apartFrom is a scope that is not held in the packages below its own. False where nothing is left of it.
func apartFrom(at scope, nested []string) (scope, bool) {
	for _, folder := range nested {
		all := allOf(folder)
		if all == "" {
			return at, false
		}
		at.exempt = append(at.exempt, all)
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
func leftOutBy(packages []packageEntries, left []wire.RuleLeftOut, pkgFolder, key, folder string) []string {
	var out []string
	for _, pkg := range packages {
		if pkg.Folder != pkgFolder {
			continue
		}
		for _, e := range pkg.Entries {
			if e.Key != key {
				continue
			}
			for _, rule := range e.Rules {
				if leftIn(left, rule, folder) && !slices.Contains(out, rule) {
					out = append(out, rule)
				}
			}
		}
	}
	return out
}

// leftIn is whether a decision leaves the rule out of the whole folder.
func leftIn(left []wire.RuleLeftOut, rule, folder string) bool {
	return slices.ContainsFunc(left, func(d wire.RuleLeftOut) bool {
		return d.Rule == rule && (len(d.Folders) == 0 || slices.ContainsFunc(d.Folders, func(f string) bool { return under(folder, f) }))
	})
}

// sharing names each rule of an entry that a changed value reaches and that has no such change of its own in folder:
// the same value for the same target, asked for this folder or one above it.
func sharing(changes []changedValue, c changedValue, rules []string, pkg, folder string) []wire.NotDone {
	var out []wire.NotDone
	for _, rule := range rules {
		if !slices.ContainsFunc(changes, func(o changedValue) bool {
			return o.Rule == rule && o.Key == c.Key && o.Target == c.Target && string(o.Value) == string(c.Value) &&
				slices.ContainsFunc(reached(o.Folders, pkg), func(f string) bool { return under(folder, f) })
		}) {
			out = append(out, wire.NotDone{Rule: rule, What: "change", Folders: []string{folder}, Why: "ESLint holds one value of " + c.Key + " for a file, so the change for " + c.Rule + " holds for this rule too"})
		}
	}
	return out
}

// mayMeet is whether two entries' files can hold one file. Only two lists whose every pair of globs starts in folders
// apart are sure not to; anything else is taken to meet.
func mayMeet(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return true
	}
	start := func(glob string) string {
		if i := strings.IndexAny(glob, "*?[{(!\\"); i >= 0 {
			glob = glob[:i]
		}
		return glob[:strings.LastIndex(glob, "/")+1]
	}
	return slices.ContainsFunc(a, func(x string) bool {
		return slices.ContainsFunc(b, func(y string) bool {
			return strings.HasPrefix(start(x), start(y)) || strings.HasPrefix(start(y), start(x))
		})
	})
}

// unheld names each changed value whose rule no entry of its key and target holds.
func unheld(req wire.BuildRequest) []wire.NotDone {
	var out []wire.NotDone
	for _, c := range req.Changed {
		if !slices.ContainsFunc(req.Packages, func(pkg packageEntries) bool {
			return slices.ContainsFunc(pkg.Entries, func(e packageEntry) bool {
				return e.Key == c.Key && e.Target == c.Target && slices.Contains(e.Rules, c.Rule)
			})
		}) {
			out = append(out, wire.NotDone{Rule: c.Rule, What: "change-folder", Folders: append([]string{}, c.Folders...), Why: "no entry of " + c.Key + " holds the rule"})
		}
	}
	return out
}

// keptError is whether an entry of the key in the package still holds it as an error where it is asked to warn: a rule
// of it that is neither left out nor at warn there.
func keptError(pkg packageEntries, key, folder string, left []wire.RuleLeftOut, levels []levelled) bool {
	return slices.ContainsFunc(pkg.Entries, func(e packageEntry) bool {
		return e.Key == key && e.Severity == wire.SeverityError && slices.ContainsFunc(e.Rules, func(rule string) bool {
			return !leftIn(left, rule, folder) && !slices.ContainsFunc(levels, func(l levelled) bool {
				return l.Rule == rule && l.Level == levelWarn && (len(l.Folders) == 0 || slices.ContainsFunc(l.Folders, func(f string) bool { return under(folder, f) }))
			})
		})
	})
}

// Build writes the config file the project's own config imports, and beside it what is only shown.
func (e Eslint) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	return e.build(req, nil)
}

// unusedQuiet keeps the second run from reporting a disable comment as unused where its rule is one the second file does
// not hold. It stands first, so that the setting, where it is at report or waits, holds over it.
const unusedQuiet = "  {\n    \"linterOptions\": {\n      \"reportUnusedDisableDirectives\": \"off\"\n    }\n  }"

// build is Build. builtLoads is nil for the built file and its second file; for the second file it is the plugins the
// built file loads, which the second registers too, with no rule of them: ESLint reports a disable comment that names a
// rule of a plugin it does not have as an error under that rule.
func (e Eslint) build(req wire.BuildRequest, builtLoads map[string]loaded) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: []wire.NotDone{}}

	if err := refuseCheckers(req.Packages); err != nil {
		return wire.BuildResponse{}, err
	}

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

	nested := plugin.Nested(req.Packages)
	var base, changed, warned groups
	var overlaps []*group
	for _, pkg := range packages {
		var bans banScopes
		for _, entry := range pkg.Entries {
			at, ok := apartFrom(scopeOf(pkg.Folder, entry, ""), nested[pkg.Folder])
			if ok {
				base.add(at, entry.PresetEntry)
				bans.add(at, entry.PresetEntry)
			}
		}
		both, lost := bans.overlaps(pkg.Folder)
		overlaps = append(overlaps, both...)
		out.NotDone = append(out.NotDone, lost...)
	}
	out.NotDone = append(out.NotDone, unheld(req)...)
	for _, pkg := range packages {
		for _, c := range req.Changed {
			// one key is an entry for each set of files its rules hold in, so each entry of the rule takes the value
			for _, held := range pkg.Entries {
				if held.Key != c.Key || held.Target != c.Target || !slices.Contains(held.Rules, c.Rule) {
					continue
				}
				for _, folder := range apart(reached(c.Folders, pkg.Folder), nested[pkg.Folder]) {
					// a rule that is left out there takes no change, to itself or to the rules beside it
					if leftIn(left, c.Rule, folder) {
						continue
					}
					if !oneRule(c.Key) {
						out.NotDone = append(out.NotDone, wire.NotDone{Rule: c.Rule, What: "change-folder", Folders: []string{folder}, Why: c.Key + " is not written as a rule of its own"})
						continue
					}
					entry := held.PresetEntry
					// where the entry has options and no value, the change takes their place, as gragas puts it
					// A string or a number is written as the value, at the options' own place, since the writer takes
					// only an object as options.
					switch {
					case len(entry.Value) == 0 && len(entry.Options) > 0 && !isScalar(c.Value):
						entry.Options = c.Value
					case len(entry.Value) == 0:
						entry.Value, entry.Options = c.Value, nil
					default:
						entry.Value = c.Value
					}
					if at, ok := apartFrom(scopeOf(pkg.Folder, held, folder), nested[pkg.Folder]); ok {
						changed.add(at, entry)
						// the other rules of this entry, and those of each entry of the key whose files can be the same
						var others []string
						for _, o := range pkg.Entries {
							if o.Key == c.Key && o.Target == c.Target && (slices.Equal(o.Rules, held.Rules) || !slices.Contains(o.Rules, c.Rule) && mayMeet(held.Files, o.Files)) {
								others = append(others, o.Rules...)
							}
						}
						others = slices.DeleteFunc(others, func(rule string) bool { return leftIn(left, rule, folder) })
						slices.Sort(others)
						out.NotDone = append(out.NotDone, sharing(req.Changed, c, slices.Compact(others), pkg.Folder, folder)...)
					}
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
				for _, folder := range apart(reached(l.Folders, pkg.Folder), nested[pkg.Folder]) {
					if !oneRule(entry.Key) {
						out.NotDone = append(out.NotDone, wire.NotDone{Rule: l.Rule, What: "level-warn", Folders: []string{folder}, Why: entry.Key + " is not written as a rule of its own"})
						continue
					}
					if keptError(pkg, entry.Key, folder, left, req.Level) {
						out.NotDone = append(out.NotDone, wire.NotDone{Rule: l.Rule, What: "level-warn", Folders: []string{folder}, Why: entry.Key + " stays an error there for another rule"})
						continue
					}
					if held, ok := apartFrom(scopeOf(pkg.Folder, entry, folder), nested[pkg.Folder]); ok {
						warned.add(held, wire.PresetEntry{Key: entry.Key})
					}
				}
			}
		}
	}

	config := flatConfig{}
	imported := map[string][]string{} // a package to the rules that need it
	defaultExport := false
	plugins := map[string]loaded{}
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
		maps.Copy(plugins, parts[0].plugins)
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
		linted, _, err := untypedIn(g.entries, g.at)
		if err != nil {
			return plugin.Bugf("build: %v", err)
		}
		if some, _ := g.at.astro(); some {
			for _, entry := range linted {
				imported[astroPackage] = append(imported[astroPackage], entry.Rules...)
			}
		}
		for _, entry := range linted {
			if entry.Key == zonesRule {
				imported[resolverPackage] = append(imported[resolverPackage], entry.Rules...)
			}
			defaultExport = defaultExport || entry.Key == defaultExportRule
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
	// after the objects of each group, so that they are the ones in effect where the groups meet
	for _, g := range overlaps {
		if err := write(g); err != nil {
			var refused *wire.Error
			if !errors.As(err, &refused) {
				return wire.BuildResponse{}, err
			}
			for _, entry := range g.entries {
				for _, rule := range entry.Rules {
					out.NotDone = append(out.NotDone, wire.NotDone{Rule: rule, What: "ban-overlap", Folders: []string{}, Why: refused.Message})
				}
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
		// a rule is set again on the files its own object has, so a warning reaches no file the rule stops on
		rules := map[string][]string{}
		files := map[string][]string{}
		for _, entry := range g.entries {
			on, err := filesOf(entry.Key, g.at)
			if err != nil {
				return wire.BuildResponse{}, err
			}
			at := strings.Join(on, " ")
			files[at] = on
			rules[at] = append(rules[at], "      "+quote(entry.Key)+": \"warn\"")
		}
		for _, at := range slices.Sorted(maps.Keys(files)) {
			slices.Sort(rules[at])
			config.objects = append(config.objects, "  {\n"+g.at.head(files[at])+"    \"rules\": {\n"+strings.Join(slices.Compact(rules[at]), ",\n")+"\n    }\n  }")
		}
	}
	for _, off := range offs {
		folder := unglobbed(off.Files)
		if !oneRule(off.Key) {
			for _, rule := range leftOutBy(req.Packages, left, off.Package, off.Key, folder) {
				out.NotDone = append(out.NotDone, wire.NotDone{Rule: rule, What: "leave-out-folder", Folders: []string{folder}, Why: off.Key + " is not written as a rule of its own"})
			}
			continue
		}
		files := allOf(folder)
		if files == "" {
			files = "**/*"
		}
		at, ok := apartFrom(scope{}, nested[off.Package])
		if !ok {
			continue
		}
		config.objects = append(config.objects, "  {\n"+at.head([]string{files})+"    \"rules\": {\n      "+quote(off.Key)+": \"off\"\n    }\n  }")
	}

	// after every object that sets the rule
	if defaultExport {
		config.objects = append(config.objects, configsOff(req.Packages))
	}
	// a build of no object stays empty
	if len(config.objects) > 0 {
		first := []string{ignorePlaced}
		if builtLoads != nil {
			first = append(first, unusedQuiet)
			var members []string
			for _, prefix := range slices.Sorted(maps.Keys(builtLoads)) {
				p := builtLoads[prefix]
				if !slices.Contains(config.imports, p.line) {
					config.imports = append(config.imports, p.line)
				}
				members = append(members, "      "+quote(prefix)+": "+p.ref)
			}
			if len(members) > 0 {
				first = append(first, "  {\n    \"plugins\": {\n"+strings.Join(members, ",\n")+"\n    }\n  }")
			}
		}
		config.objects = append(first, config.objects...)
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
	shown, needed, unshown, err := e.shownConfig(req, plugins)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	if shown != "" {
		out.Files = append(out.Files, wire.BuiltFile{Path: shownPath, Text: shown, Role: wire.RoleShown})
	}
	out.NotDone = append(out.NotDone, ofShown(req, out.NotDone, unshown)...)
	// the second file imports what its rules are of, which the built file may not
	for _, n := range needed {
		imported[n.Name] = append(imported[n.Name], n.Rules...)
	}
	for _, name := range slices.Sorted(maps.Keys(imported)) {
		rules := imported[name]
		slices.Sort(rules)
		out.Requires = append(out.Requires, wire.Requirement{Name: name, Rules: slices.Compact(rules)})
	}
	return out, nil
}

// shownConfig is the second file: a config of the rules at report and of the values that wait, and no other rule, as
// the build writes it, with what it imports and what that build could not do. The project's own config is no part of it.
// "" is none.
func (e Eslint) shownConfig(req wire.BuildRequest, builtLoads map[string]loaded) (string, []wire.Requirement, []wire.NotDone, error) {
	second := req
	second.Level, second.Shown, second.Own = nil, nil, nil
	// A value that waits is read as a change, after the changes in effect, so it is the one that holds.
	second.Changed = slices.Concat(req.Changed, req.Shown)
	second.Packages = make([]packageEntries, len(req.Packages))
	held := false
	for i, pkg := range req.Packages {
		var entries []packageEntry
		for _, entry := range pkg.Entries {
			var rules []string
			for _, rule := range entry.Rules {
				if slices.ContainsFunc(req.Level, func(l levelled) bool {
					return l.Level == levelReport && l.Rule == rule && meets(l.Folders, pkg.Folder)
				}) {
					rules = append(rules, rule)
				}
			}
			for _, c := range req.Shown {
				if c.Key == entry.Key && c.Target == entry.Target && slices.Contains(entry.Rules, c.Rule) && meets(c.Folders, pkg.Folder) {
					rules = append(rules, c.Rule)
				}
			}
			if len(rules) > 0 {
				slices.Sort(rules)
				entry.Rules = slices.Compact(rules)
				entries = append(entries, entry)
				held = true
			}
		}
		// a package with nothing left stays one, so that the rules above it stay held apart from its folder
		pkg.Entries = entries
		second.Packages[i] = pkg
	}
	if !held {
		return "", nil, nil, nil
	}
	built, err := e.build(second, builtLoads)
	if err != nil {
		return "", nil, nil, err
	}
	return built.Files[0].Text, built.Requires, built.NotDone, nil
}

// ofShown is what the second build could not do for a rule at report or a value that waits, less what said holds
// already. It is said of the second file alone, never of the built one.
func ofShown(req wire.BuildRequest, said, second []wire.NotDone) []wire.NotDone {
	var out []wire.NotDone
	for _, n := range second {
		asked := slices.ContainsFunc(req.Level, func(l levelled) bool { return l.Level == levelReport && l.Rule == n.Rule }) ||
			slices.ContainsFunc(req.Shown, func(c changedValue) bool { return c.Rule == n.Rule })
		if asked && !slices.ContainsFunc(said, func(o wire.NotDone) bool {
			return o.Rule == n.Rule && o.Why == n.Why && slices.Equal(o.Folders, n.Folders)
		}) {
			n.What = "level-report"
			out = append(out, n)
		}
	}
	return out
}

// meets is whether a decision for folders reaches into folder: none named is everywhere.
func meets(folders []string, folder string) bool {
	return len(folders) == 0 || len(reached(folders, folder)) > 0
}
