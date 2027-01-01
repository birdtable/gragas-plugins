package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// golangci-lint takes one file for the whole repository: a linter is on or off everywhere and holds one block of
// settings. What differs from folder to folder is written as exclusion and severity rows by path, and what cannot be
// written so is answered in not_done, never dropped.

// shownFile is the second file: a config that runs the rules at report and the values that wait, and no other linter.
// gragas prints the line that runs it, and no run of the project loads it.
const shownFile = "shown.yml"

// builtPathMode counts the built file's paths from the repository's root, wherever below it the file stands and the
// linter starts. A fixture run's folder is no repository, so its copy of the file counts from the working folder, which
// is that run's root.
const builtPathMode = "gitroot"

// use is one entry of one package, with the rules of it that are in the built file.
type use struct {
	// at is the entry's pointer in the request.
	at     string
	folder string
	entry  wire.BuildEntry
	live   []string
}

// everywhere is whether the folders of d cover the whole of folder.
func everywhere(folders []string, folder string) bool {
	return len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return under(folder, f) })
}

// off is whether the project decided that rule is not in the built file anywhere in folder.
func off(r wire.BuildRequest, rule, folder string) bool {
	covers := func(of string, folders []string) bool { return of == rule && everywhere(folders, folder) }
	return slices.ContainsFunc(r.LeftOut, func(d wire.RuleLeftOut) bool { return covers(d.Rule, d.Folders) }) ||
		slices.ContainsFunc(r.Level, func(d wire.RuleLevel) bool { return d.Level == wire.SetReport && covers(d.Rule, d.Folders) })
}

// partly are the folders below folder in which the project decided rule is not in the built file.
func partly(r wire.BuildRequest, rule, folder string) []string {
	var out []string
	add := func(of string, folders []string) {
		if of != rule || everywhere(folders, folder) {
			return
		}
		for _, f := range folders {
			if under(f, folder) {
				out = append(out, f)
			}
		}
	}
	for _, d := range r.LeftOut {
		add(d.Rule, d.Folders)
	}
	for _, d := range r.Level {
		if d.Level == "report" {
			add(d.Rule, d.Folders)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Build is the call build.
func (p *plug) Build(r wire.BuildRequest) (wire.BuildResponse, error) {
	resp := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: []wire.NotDone{}}
	uses := map[string][]use{}
	var gone []use
	for i, pkg := range r.Packages {
		for j, e := range pkg.Entries {
			u := use{at: fmt.Sprintf("/packages/%d/entries/%d", i, j), folder: pkg.Folder, entry: e}
			var options map[string]any
			if len(e.Options) > 0 && decodeObject(e.Options, &options) != nil {
				return wire.BuildResponse{}, plugin.Refusedf(u.at+"/options", "the options of %s are not an object, which this plugin writes", e.Key)
			}
			for _, rule := range e.Rules {
				if !off(r, rule, pkg.Folder) {
					u.live = append(u.live, rule)
				}
			}
			switch {
			case len(u.live) == 0:
				gone = append(gone, u)
				continue
			case len(u.live) < len(e.Rules):
				for _, rule := range e.Rules {
					if !slices.Contains(u.live, rule) {
						resp.NotDone = append(resp.NotDone, wire.NotDone{
							Rule: rule, What: "leave-out", Folders: []string{pkg.Folder},
							Why: fmt.Sprintf("%s stays on for %s, and golangci-lint cannot leave out one rule of it", e.Key, strings.Join(u.live, ", ")),
						})
					}
				}
			}
			uses[e.Key] = append(uses[e.Key], u)
		}
	}
	// A use whose every rule is out has no row to itself where another of the same folder holds the linter on.
	for _, u := range gone {
		if i := slices.IndexFunc(uses[u.entry.Key], func(o use) bool { return o.folder == u.folder }); i >= 0 {
			why := fmt.Sprintf("%s stays on for %s, and golangci-lint cannot leave out one rule of it", u.entry.Key, strings.Join(uses[u.entry.Key][i].live, ", "))
			resp.NotDone = append(resp.NotDone, forEach(u.entry.Rules, wire.NotDone{What: "leave-out", Folders: []string{u.folder}, Why: why})...)
		}
	}
	var entries []wire.PresetEntry
	var exclusions, severities []map[string]any
	var from []string
	for _, key := range slices.Sorted(maps.Keys(uses)) {
		entry, more := joinUses(r, key, uses[key])
		resp.NotDone = append(resp.NotDone, more...)
		entries = append(entries, entry)
		from = append(from, uses[key][0].at)
		resp.NotDone = append(resp.NotDone, otherFiles(key, uses[key])...)
		rows, more := excludedPaths(r, key, uses[key])
		resp.NotDone = append(resp.NotDone, more...)
		exclusions = append(exclusions, rows...)
		warn, more := warnedPaths(r, key, uses[key], entry)
		resp.NotDone = append(resp.NotDone, more...)
		severities = append(severities, warn...)
	}
	resp.NotDone = append(resp.NotDone, unheld(r)...)
	written, err := p.preset(presetRequest{ToolVersion: r.ToolVersion, Inputs: r.Inputs, Entries: entries})
	if err != nil {
		return wire.BuildResponse{}, asked(err, from)
	}
	resp.NotDone = append(resp.NotDone, written.NotDone...)
	// A standard linter runs without being enabled, so one the project left out everywhere is disabled by name.
	var disabled []string
	for _, u := range gone {
		key := u.entry.Key
		if _, on := uses[key]; !on && slices.Contains(standardLinters(), key) {
			disabled = append(disabled, key)
		}
	}
	// The file is read into one tree, each step works on it, and it is written once, at the end.
	root, err := document([]byte(written.Files[0].Text))
	if err != nil {
		return wire.BuildResponse{}, plugin.Refusedf("/packages", "%v", err)
	}
	if err := scoped(root, exclusions, severities, disabled); err != nil {
		return wire.BuildResponse{}, plugin.Refusedf("/packages", "%v", err)
	}
	if root, err = withOwn(root, r.Own); err != nil {
		return wire.BuildResponse{}, err
	}
	leaveOutInstalled(root)
	text, err := rootPaths(root, builtPathMode)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	resp.Files = append(resp.Files, wire.BuiltFile{Path: mergeFile, Text: string(text), Role: wire.RoleBuilt})
	shown, unshown, err := p.shownText(r)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	if shown != "" {
		resp.Files = append(resp.Files, wire.BuiltFile{Path: shownFile, Text: shown, Role: wire.RoleShown})
	}
	resp.NotDone = append(resp.NotDone, ofShown(r, resp.NotDone, unshown)...)
	return resp, nil
}

// asked is an error of preset with its pointer into the entries preset was given turned into the pointer of the
// request: entry n is the join of a linter's uses, and the first of them stands for it.
func asked(err error, from []string) error {
	var we *wire.Error
	if !errors.As(err, &we) {
		return err
	}
	rest, ok := strings.CutPrefix(we.Path, "/entries/")
	if !ok {
		return err
	}
	n, below, deeper := strings.Cut(rest, "/")
	i, bad := strconv.Atoi(n)
	if bad != nil || i < 0 || i >= len(from) {
		return err
	}
	out := *we
	out.Path = from[i]
	if deeper {
		out.Path += "/" + below
	}
	return &out
}

// joinUses is the one entry of a linter. It is at error where any use is, and its options are those of every use: two
// that do not join keep the stricter value where the direction is known and the first where it is not, and not_done
// names both rules either way.
func joinUses(r wire.BuildRequest, key string, uses []use) (wire.PresetEntry, []wire.NotDone) {
	out := uses[0].entry.PresetEntry
	out.Rules, out.Options = nil, nil
	var missed []wire.NotDone
	options := map[string]any{}
	from := map[string]use{}
	owns := make([]map[string]any, len(uses))
	for i, u := range uses {
		if u.entry.Severity == "error" {
			out.Severity = "error"
		}
		out.Trial = out.Trial && u.entry.Trial
		out.Rules = append(out.Rules, u.live...)
		var own map[string]any
		if len(u.entry.Options) > 0 && decodeObject(u.entry.Options, &own) != nil {
			missed = append(missed, forEach(u.live, wire.NotDone{What: "change", Folders: []string{u.folder}, Why: "the options of " + key + " are not an object"})...)
			continue
		}
		for _, d := range r.Changed {
			if d.Key != key || !slices.Contains(u.live, d.Rule) {
				continue
			}
			var value map[string]any
			switch {
			case !everywhere(d.Folders, u.folder):
				missed = append(missed, wire.NotDone{Rule: d.Rule, What: "change-folder", Folders: d.Folders, Why: "golangci-lint holds one value of " + key + " for every file"})
			case decodeObject(d.Value, &value) != nil:
				missed = append(missed, wire.NotDone{Rule: d.Rule, What: "change", Folders: d.Folders, Why: "a value of " + key + " is an object of its settings"})
			default:
				if own == nil {
					own = map[string]any{}
				}
				maps.Copy(own, value)
				missed = append(missed, reached(r, key, u, d)...)
			}
		}
		owns[i] = own
		for _, name := range slices.Sorted(maps.Keys(own)) {
			have, held := options[name]
			if !held {
				options[name], from[name] = own[name], u
				continue
			}
			if reflect.DeepEqual(have, own[name]) {
				continue
			}
			first := from[name]
			why := fmt.Sprintf("golangci-lint holds one %s.%s for every file, and %s and %s want different ones", key, name, strings.Join(first.live, ", "), strings.Join(u.live, ", "))
			for _, one := range []use{first, u} {
				missed = append(missed, forEach(one.live, wire.NotDone{What: "change-folder", Folders: []string{one.folder}, Why: why})...)
			}
			if side, known := stricter(key+"."+name, own[name], have); known && side < 0 {
				options[name], from[name] = own[name], u
			}
		}
	}
	// A setting one use has and another does not holds for the files of both.
	for _, name := range slices.Sorted(maps.Keys(options)) {
		for i, u := range uses {
			if _, has := owns[i][name]; !has {
				why := fmt.Sprintf("golangci-lint holds one %s.%s for every file, so the one %s set holds for this rule too", key, name, strings.Join(from[name].live, ", "))
				missed = append(missed, forEach(u.live, wire.NotDone{What: "change-folder", Folders: []string{u.folder}, Why: why})...)
			}
		}
	}
	for _, u := range uses {
		if u.entry.Trial && !out.Trial && out.Severity == "error" {
			missed = append(missed, forEach(u.live, wire.NotDone{What: "level-warn", Folders: []string{u.folder}, Why: key + " is an error for another rule, so this trial fails too"})...)
		}
	}
	slices.Sort(out.Rules)
	out.Rules = slices.Compact(out.Rules)
	if len(options) > 0 {
		out.Options, _ = json.Marshal(options)
	}
	return out, missed
}

// reached names the other rules of a use a change is taken for: the linter has one value for all of them.
func reached(r wire.BuildRequest, key string, u use, d wire.RuleChange) []wire.NotDone {
	others := slices.DeleteFunc(slices.Clone(u.live), func(rule string) bool {
		return slices.ContainsFunc(r.Changed, func(o wire.RuleChange) bool {
			return o.Rule == rule && o.Key == key && string(o.Value) == string(d.Value)
		})
	})
	return forEach(others, wire.NotDone{What: "change", Folders: []string{u.folder}, Why: "golangci-lint holds one value of " + key + ", so the change for " + d.Rule + " holds for this rule too"})
}

// unheld names the changes for a rule that no entry of their key holds.
func unheld(r wire.BuildRequest) []wire.NotDone {
	var missed []wire.NotDone
	for _, d := range r.Changed {
		if !slices.ContainsFunc(r.Packages, func(pkg wire.BuildPackage) bool {
			return slices.ContainsFunc(pkg.Entries, func(e wire.BuildEntry) bool {
				return e.Key == d.Key && e.Target == d.Target && slices.Contains(e.Rules, d.Rule)
			})
		}) {
			missed = append(missed, wire.NotDone{Rule: d.Rule, What: "change-folder", Folders: append([]string{}, d.Folders...), Why: "no entry of " + d.Key + " holds the rule"})
		}
	}
	return missed
}

func everyGoFile(glob string) bool { return glob == "**" || glob == "**/*" || glob == "**/*.go" }

// otherFiles names the uses of one folder that have their own files: golangci-lint holds the linter once, so each
// also reports on the files of the others.
func otherFiles(key string, uses []use) []wire.NotDone {
	var missed []wire.NotDone
	for i, u := range uses {
		if len(u.entry.Files) == 0 || slices.ContainsFunc(u.entry.Files, everyGoFile) {
			continue
		}
		for j, o := range uses {
			if i != j && o.folder == u.folder && (len(o.entry.Files) == 0 || slices.ContainsFunc(o.entry.Files, func(g string) bool { return !slices.Contains(u.entry.Files, g) })) {
				why := fmt.Sprintf("golangci-lint holds %s once, so it also reports this rule on the files of %s", key, strings.Join(o.live, ", "))
				missed = append(missed, forEach(u.live, wire.NotDone{What: "files", Folders: []string{u.folder}, Why: why})...)
				break
			}
		}
	}
	return missed
}

// forEach is one line of not_done for every rule, each under its own.
func forEach(rules []string, n wire.NotDone) []wire.NotDone {
	out := make([]wire.NotDone, len(rules))
	for i, rule := range rules {
		n.Rule = rule
		out[i] = n
	}
	return out
}

// unbound is, for the packages below one that has the linter and that lack it themselves, the paths to leave it out
// on: a file belongs to its deepest package. Where a row would take a folder below that has it, the rules are named.
func unbound(r wire.BuildRequest, key string, uses []use) ([]string, []wire.NotDone) {
	var silent []string
	var missed []wire.NotDone
	nested := plugin.Nested(r.Packages)
	var bindsBelow func(folder string) bool
	bindsBelow = func(folder string) bool {
		return slices.ContainsFunc(nested[folder], func(n string) bool {
			return slices.ContainsFunc(uses, func(u use) bool { return u.folder == n }) || bindsBelow(n)
		})
	}
	for _, pkg := range r.Packages {
		var above []string
		at := false
		for _, u := range uses {
			switch {
			case u.folder == pkg.Folder:
				at = true
			case under(pkg.Folder, u.folder):
				above = append(above, u.live...)
			}
		}
		switch {
		case at || len(above) == 0:
		case bindsBelow(pkg.Folder):
			missed = append(missed, forEach(above, wire.NotDone{What: "leave-out", Folders: []string{pkg.Folder}, Why: key + " is not bound here, and a row for this folder would take the folders below that bind it"})...)
		default:
			silent = append(silent, folderRegexp(pkg.Folder))
		}
	}
	return silent, missed
}

// excludedPaths are the exclusion rows of a linter: the paths none of its uses holds it on, those a use exempts, and
// those where the project left out every rule of a use.
func excludedPaths(r wire.BuildRequest, key string, uses []use) ([]map[string]any, []wire.NotDone) {
	var rows []map[string]any
	var missed []wire.NotDone
	var held []string
	all := false
	for _, u := range uses {
		if len(u.entry.Files) == 0 {
			held = append(held, folderRegexp(u.folder))
			all = all || u.folder == ""
			continue
		}
		for _, g := range u.entry.Files {
			re, ok := within(g, u.folder)
			if !ok {
				// The linter then runs on the whole folder, which is said and not left silent.
				re = folderRegexp(u.folder)
				missed = append(missed, forEach(u.live, wire.NotDone{What: "files", Folders: []string{u.folder}, Why: "the glob " + g + " cannot be held to the package's folder"})...)
			}
			held = append(held, re)
			all = all || (u.folder == "" && everyGoFile(g))
		}
	}
	if !all {
		// A path that walks up from the root is in none of these folders, and its finding is shown.
		rows = append(rows, map[string]any{"path-except": anyOf(append(held, `\.\./.*`)), "linters": []string{key}})
	}
	silent, unsaid := unbound(r, key, uses)
	if len(silent) > 0 {
		rows = append(rows, map[string]any{"path": anyOf(silent), "linters": []string{key}})
	}
	missed = append(missed, unsaid...)
	var out []string
	for i, u := range uses {
		// shared is whether another use holds the linter somewhere in folder, so a row for it would take that one's too.
		shared := func(folder string) bool {
			for j, other := range uses {
				if i != j && overlaps(folder, other.folder) {
					return true
				}
			}
			return false
		}
		for _, g := range u.entry.Exempt {
			re, ok := within(g, u.folder)
			if !ok || shared(u.folder) {
				missed = append(missed, forEach(u.live, wire.NotDone{What: "exempt", Folders: []string{u.folder}, Why: "golangci-lint cannot exempt " + g + " from " + key + " without exempting it from another rule's files"})...)
				continue
			}
			out = append(out, re)
		}
		// A folder is excluded where every rule of the use is out of the built file there.
		var common []string
		for n, rule := range u.live {
			folders := partly(r, rule, u.folder)
			if n == 0 {
				common = folders
				continue
			}
			common = slices.DeleteFunc(common, func(f string) bool { return !slices.Contains(folders, f) })
		}
		for _, rule := range u.live {
			for _, f := range partly(r, rule, u.folder) {
				if !slices.Contains(common, f) || shared(f) {
					missed = append(missed, wire.NotDone{Rule: rule, What: "leave-out-folder", Folders: []string{f}, Why: key + " stays on there for another rule"})
				}
			}
		}
		for _, f := range common {
			if !shared(f) {
				out = append(out, folderRegexp(f))
			}
		}
	}
	if len(out) > 0 {
		rows = append(rows, map[string]any{"path": anyOf(out), "linters": []string{key}})
	}
	return rows, missed
}

// warnedPaths are the severity rows of a linter whose uses differ: the paths where it is a warning while elsewhere it
// is an error. joined is the linter's one entry. Wherever the built file holds the linter at warning, not_done says
// that it fails the run all the same.
func warnedPaths(r wire.BuildRequest, key string, uses []use, joined wire.PresetEntry) ([]map[string]any, []wire.NotDone) {
	strictest := joined.Severity
	var folders, above []string // where it is a warning, and the packages below those where it stays an error
	var missed []wire.NotDone
	said := map[[2]string]bool{}
	// fails says of each of rules that its warning in folder fails a run. A trial linter has its row already.
	fails := func(rules []string, folder string) {
		for _, rule := range rules {
			if !joined.Trial && !said[[2]string{rule, folder}] {
				said[[2]string{rule, folder}] = true
				missed = append(missed, wire.NotDone{Rule: rule, What: "the warning level", Folders: []string{folder}, Why: key + ": golangci-lint has one exit code for any finding, so a warning fails the run as an error does"})
			}
		}
	}
	// warnedToo is whether the project set every rule of the use to warn in folder.
	warnedToo := func(u use, folder string) bool {
		return !slices.ContainsFunc(u.live, func(rule string) bool {
			return !slices.ContainsFunc(r.Level, func(d wire.RuleLevel) bool {
				return d.Rule == rule && d.Level == wire.SetWarn && everywhere(d.Folders, folder)
			})
		})
	}
	row := func(own int, rules []string, folder string) {
		clash := false
		// what holds in folder is what its deepest package at or above it binds, and what is bound below it
		holds := ""
		for _, u := range uses {
			if under(folder, u.folder) && len(u.folder) > len(holds) {
				holds = u.folder
			}
		}
		var below []string
		for i, u := range uses {
			if i == own || u.entry.Severity != "error" {
				continue
			}
			switch {
			case u.folder == holds:
				clash = clash || !warnedToo(u, folder)
			case under(u.folder, folder) && !warnedToo(u, u.folder):
				below = append(below, u.folder)
			}
		}
		if clash {
			missed = append(missed, forEach(rules, wire.NotDone{What: "level-warn", Folders: []string{folder}, Why: key + " is an error for another rule on the same files"})...)
			return
		}
		folders = append(folders, folder)
		above = append(above, below...)
		fails(rules, folder)
	}
	for i, u := range uses {
		if strictest == "warning" {
			fails(u.live, u.folder)
		}
		if strictest == "error" && u.entry.Severity == "warning" {
			row(i, u.live, u.folder)
		}
		for _, d := range r.Level {
			if d.Level != "warn" || !slices.Contains(u.live, d.Rule) {
				continue
			}
			if len(u.live) > 1 {
				missed = append(missed, wire.NotDone{Rule: d.Rule, What: "level-warn", Folders: d.Folders, Why: key + " holds other rules at their own level"})
				continue
			}
			if everywhere(d.Folders, u.folder) {
				row(i, []string{d.Rule}, u.folder)
				continue
			}
			for _, f := range d.Folders {
				if under(f, u.folder) {
					row(i, []string{d.Rule}, f)
				}
			}
		}
	}
	return severityRows(key, folders, above), missed
}

// severityRows are a linter's rows for the folders where it is a warning and those below where it stays an error. The
// first row that matches wins, so where there are both, a deeper folder's row stands before a higher one's.
func severityRows(key string, warnings, errors []string) []map[string]any {
	type at struct{ folder, severity string }
	var list []at
	for _, f := range warnings {
		list = append(list, at{f, "warning"})
	}
	for _, f := range errors {
		if !slices.Contains(warnings, f) {
			list = append(list, at{f, "error"})
		}
	}
	if len(errors) > 0 {
		slices.SortStableFunc(list, func(a, b at) int { return len(b.folder) - len(a.folder) })
		list = slices.Compact(list)
	}
	var rows []map[string]any
	for i := 0; i < len(list); {
		var paths []string
		severity := list[i].severity
		for ; i < len(list) && list[i].severity == severity; i++ {
			paths = append(paths, folderRegexp(list[i].folder))
		}
		rows = append(rows, map[string]any{"linters": []string{key}, "path": anyOf(paths), "severity": severity})
	}
	return rows
}

// installedPackages matches what is below a node_modules folder at any depth. A package from npm may carry Go files.
const installedPackages = `(^|/)node_modules/`

// leaveOutInstalled adds installedPackages to the excluded paths of the linters and of the formatters. It runs after
// the project's lines are merged, since a list of the project's replaces the file's.
func leaveOutInstalled(root *yaml.Node) {
	// The formatters' row is written where none is on too: gragas counts exclusions by their text, and the release's
	// file, built with no project.yml, has to hold as many as the project's.
	for _, block := range []string{"linters", "formatters"} {
		paths := listMade(root, block, "exclusions", "paths")
		if !slices.ContainsFunc(paths.Content, func(n *yaml.Node) bool { return n.Value == installedPackages }) {
			paths.Content = append(paths.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: installedPackages})
		}
	}
}

// listMade is the list at path of the file, made where there is none.
func listMade(root *yaml.Node, path ...string) *yaml.Node {
	// The project may have written the list under a dotted key, and a second spelling of one key is refused.
	list := valueAt(root, path)
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		at := root
		for _, key := range path[:len(path)-1] {
			at = foldedAt(at, key)
		}
		put(at, path[len(path)-1], list)
	}
	if list.Kind != yaml.SequenceNode {
		// The tool reads one string as rows parted by commas, and null as no row.
		row := *list
		*list = yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		if row.Tag == "!!str" && row.Value != "" {
			for _, v := range strings.Split(row.Value, ",") {
				list.Content = append(list.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v})
			}
		}
	}
	return list
}

// formattersOn is the preset with each formatter it has under linters.enable moved to formatters.enable, beside
// those settings.yml turns on: the tool refuses a file with a formatter among the linters.
func formattersOn(preset string) (string, error) {
	root, err := document([]byte(preset))
	if err != nil {
		return "", err
	}
	enabled := valueAt(root, []string{"linters", "enable"})
	if enabled == nil {
		return preset, nil
	}
	var moved []*yaml.Node
	enabled.Content = slices.DeleteFunc(enabled.Content, func(n *yaml.Node) bool {
		is := slices.Contains(formatterNames, n.Value)
		if is {
			moved = append(moved, n)
		}
		return is
	})
	if len(moved) == 0 {
		return preset, nil
	}
	list := listMade(root, "formatters", "enable")
	for _, f := range moved {
		if !slices.ContainsFunc(list.Content, func(n *yaml.Node) bool { return n.Value == f.Value }) {
			list.Content = append(list.Content, f)
		}
	}
	var b bytes.Buffer
	writeJSON(&b, root)
	return b.String(), nil
}

// foldedAt is mappingAt for a key the project may have written in other capitals: the tool reads both as one.
func foldedAt(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if strings.EqualFold(m.Content[i].Value, key) {
			return mappingAt(m, m.Content[i].Value)
		}
	}
	return mappingAt(m, key)
}

// rootPaths sets the path mode of the built file or of a fixture run's copy of it and writes it, last: the project's
// lines are checked against the file as preset writes it.
func rootPaths(root *yaml.Node, mode string) ([]byte, error) {
	put(mappingAt(root, "run"), "relative-path-mode", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: mode})
	// People read the built file, so it is indented.
	var out bytes.Buffer
	writeIndented(&out, root, 0)
	out.WriteByte('\n')
	return out.Bytes(), nil
}

// scoped is the file with the rows added: exclusions after those settings.yml holds, severity rows first, since the
// first row that matches a finding wins.
func scoped(root *yaml.Node, exclusions, severities []map[string]any, disabled []string) error {
	if len(exclusions) == 0 && len(severities) == 0 && len(disabled) == 0 {
		return nil
	}
	rows := func(values any) ([]*yaml.Node, error) {
		b, err := json.Marshal(values)
		if err != nil {
			return nil, err
		}
		m, err := document([]byte(`{"rows":` + string(b) + `}`))
		if err != nil {
			return nil, err
		}
		return child(m, "rows").Content, nil
	}
	list := func(m *yaml.Node, key string) *yaml.Node {
		if v := child(m, key); v != nil && v.Kind == yaml.SequenceNode {
			return v
		}
		v := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		put(m, key, v)
		return v
	}
	linters := mappingAt(root, "linters")
	if len(exclusions) > 0 {
		add, err := rows(exclusions)
		if err != nil {
			return err
		}
		at := list(mappingAt(linters, "exclusions"), "rules")
		at.Content = append(at.Content, add...)
	}
	if len(severities) > 0 {
		add, err := rows(severities)
		if err != nil {
			return err
		}
		severity := mappingAt(root, "severity")
		if child(severity, "default") == nil {
			put(severity, "default", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: defaultSeverity})
		}
		at := list(severity, "rules")
		at.Content = append(add, at.Content...)
	}
	if len(disabled) > 0 {
		add, err := rows(disabled)
		if err != nil {
			return err
		}
		at := list(linters, "disable")
		at.Content = append(at.Content, add...)
	}
	return nil
}

// withOwn is the file with the project's own lines, which win over the rulebook's: what they weaken, compare answers.
// What would make the file load code, write, or read paths from elsewhere is still refused.
func withOwn(base *yaml.Node, own []wire.File) (*yaml.Node, error) {
	return layOver(base, own, document)
}

// layOver is withOwn with the reader of the project's file, which may hand on a tree already read. The tree it gives is
// changed here.
func layOver(base *yaml.Node, own []wire.File, read func([]byte) (*yaml.Node, error)) (*yaml.Node, error) {
	for i, f := range own {
		at := fmt.Sprintf("/own/%d", i)
		if len(own) > 1 {
			return nil, plugin.Refusedf("/own/1", "the project's own lines are one file")
		}
		if bytes.ContainsAny(f.Data.Raw(), lineBreaks) {
			return nil, plugin.Refusedf(at, "the file holds %s", lineBreakWhy)
		}
		root, err := read(f.Data.Raw())
		if err != nil {
			return nil, plugin.Refusedf(at, "%v", err)
		}
		theirs, over, err := asRead(root)
		if err != nil {
			return nil, plugin.Refusedf(at, "%v", err)
		}
		var from bytes.Buffer
		writeJSON(&from, base)
		from.WriteByte('\n')
		out, err := declarative.Merge(from.Bytes(), over, nil)
		if err != nil {
			return nil, plugin.Refusedf(at, "%v", err)
		}
		// An escaped one is in the JSON as written, and reading it as YAML below would fold it away.
		if mayBreak(out) && breaksLine(out) {
			return nil, plugin.Refusedf(at, "the file holds %s", lineBreakWhy)
		}
		merged, err := readMerged(out)
		if err != nil {
			return nil, plugin.Refusedf(at, "%v", err)
		}
		// Only the reading can fail: what asRead took is written as JSON.
		if err := readInto(map[string]any{}, theirs); err != nil {
			return nil, plugin.Refusedf(at, "%v", err)
		}
		if movesPaths(theirs, "") {
			return nil, plugin.Refusedf(at, "%s is the plugin's to set: the project's file cannot say otherwise", pathModeKey)
		}
		if why := writes(theirs); len(why) > 0 {
			return nil, plugin.Refusedf(at, "%s", strings.Join(why, "; "))
		}
		walk(base, theirs, merged, nil)
		// golangci-lint takes no linter that is in both lists, and the project's word is the one that stays.
		drop(merged, theirs, "enable", "disable")
		drop(merged, theirs, "disable", "enable")
		folded, err := fold(merged)
		if err != nil {
			return nil, plugin.Refusedf(at, "%v", err)
		}
		if why := customLinters(folded); why != "" {
			return nil, plugin.Refusedf(at, "%s", why)
		}
		if why := runOnly(merged, folded); why != "" {
			return nil, plugin.Refusedf(at, "%s", why)
		}
		var b bytes.Buffer
		writeJSON(&b, merged)
		b.WriteByte('\n')
		if mayBreak(b.Bytes()) && breaksLine(b.Bytes()) {
			return nil, plugin.Refusedf(at, "the file holds %s", lineBreakWhy)
		}
		base = merged
	}
	return base, nil
}

// drop takes out of merged's linters.<from> each linter that theirs names in linters.<named>.
func drop(merged, theirs *yaml.Node, named, from string) {
	list := func(root *yaml.Node, key string) *yaml.Node {
		if linters := child(root, "linters"); linters != nil {
			return child(linters, key)
		}
		return nil
	}
	said, at := list(theirs, named), list(merged, from)
	if said == nil || at == nil {
		return
	}
	at.Content = slices.DeleteFunc(at.Content, func(n *yaml.Node) bool {
		return slices.ContainsFunc(said.Content, func(t *yaml.Node) bool { return linterName(t.Value) == linterName(n.Value) })
	})
}

// shownText is the second file: the build of the rules at report and of the values that wait, with every other linter
// off, and what that build could not do. The project's own lines are no part of it. "" is none.
func (p *plug) shownText(r wire.BuildRequest) (string, []wire.NotDone, error) {
	second := r
	second.Level, second.Shown, second.Own = nil, nil, nil
	// A value that waits is read as a change, after the changes in effect, so it is the one that holds.
	second.Changed = slices.Concat(r.Changed, r.Shown)
	second.Packages = nil
	for _, pkg := range r.Packages {
		var entries []wire.BuildEntry
		for _, e := range pkg.Entries {
			var rules []string
			for _, rule := range e.Rules {
				if slices.ContainsFunc(r.Level, func(d wire.RuleLevel) bool {
					return d.Level == wire.SetReport && d.Rule == rule && meets(d.Folders, pkg.Folder)
				}) {
					rules = append(rules, rule)
				}
			}
			for _, c := range r.Shown {
				if c.Key == e.Key && c.Target == e.Target && slices.Contains(e.Rules, c.Rule) && meets(c.Folders, pkg.Folder) {
					rules = append(rules, c.Rule)
				}
			}
			if len(rules) > 0 {
				slices.Sort(rules)
				e.Rules = slices.Compact(rules)
				entries = append(entries, e)
			}
		}
		if len(entries) > 0 {
			pkg.Entries = entries
			second.Packages = append(second.Packages, pkg)
		}
	}
	if len(second.Packages) == 0 {
		return "", nil, nil
	}
	built, err := p.Build(second)
	if err != nil {
		return "", nil, err
	}
	root, err := document([]byte(built.Files[0].Text))
	if err != nil {
		return "", nil, plugin.Refusedf("/shown", "%v", err)
	}
	put(mappingAt(root, "linters"), "default", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "none"})
	// default: none turns no formatter off, so one that settings.yml turns on and no entry here binds is taken out.
	// The key may hold a string, which the tool reads as rows: listMade makes the list of it.
	if valueAt(root, []string{"formatters", "enable"}) != nil {
		on := listMade(root, "formatters", "enable")
		on.Content = slices.DeleteFunc(on.Content, func(n *yaml.Node) bool { return !bindsOn(second, n.Value) })
	}
	text, err := rootPaths(root, builtPathMode)
	return string(text), built.NotDone, err
}

// bindsOn is whether an entry of r holds key on: one of its rules is not left out of its folder.
func bindsOn(r wire.BuildRequest, key string) bool {
	return slices.ContainsFunc(r.Packages, func(pkg wire.BuildPackage) bool {
		return slices.ContainsFunc(pkg.Entries, func(e wire.BuildEntry) bool {
			return e.Key == key && slices.ContainsFunc(e.Rules, func(rule string) bool { return !off(r, rule, pkg.Folder) })
		})
	})
}

// ofShown is what the second build could not do for a rule at report or a value that waits, less what said holds
// already. It is said of the second file alone, never of the built one.
func ofShown(req wire.BuildRequest, said, second []wire.NotDone) []wire.NotDone {
	var out []wire.NotDone
	for _, n := range second {
		asked := slices.ContainsFunc(req.Level, func(l wire.RuleLevel) bool { return l.Level == wire.SetReport && l.Rule == n.Rule }) ||
			slices.ContainsFunc(req.Shown, func(c wire.RuleChange) bool { return c.Rule == n.Rule })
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
	return len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return under(folder, f) || under(f, folder) })
}
