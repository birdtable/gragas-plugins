package main

import (
	"encoding/json"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// configOnly is the options tsc 6.0.3 takes in a config file and not on its command line, save where the value turns
// one off.
var configOnly = map[string]bool{"composite": true, "disableReferencedProjectLoad": true, "disableSolutionSearching": true,
	"disableSourceOfProjectReferenceRedirect": true, "paths": true, "plugins": true, "rootDirs": true}

// writing is the options the second run sets itself, so that it writes no file: no entry can set them in it.
var writing = map[string]bool{"noEmit": true, "incremental": true, "composite": true}

// acting is the options a tsconfig may hold to no effect, which act when they stand on a command line: init writes a
// file, version and all print and check nothing, and project reads another project.
var acting = []string{"all", "init", "project", "version"}

// shownFiles is the second file of each package that has a rule at report or a value that waits: a response file, which
// `tsc @<file>` reads. It names the package's own tsconfig.json, so that the run reads the files its own run reads, and
// sets the options over it. tsc has no way to run some options alone, so what the config asks for is reported too. A
// rule left out of a whole package asks for nothing here.
func shownFiles(req wire.BuildRequest) ([]wire.BuiltFile, []wire.NotDone) {
	// A value that waits is read as a change, after the changes in effect, so it is the one that holds.
	second := req
	second.Changed = slices.Concat(req.Changed, req.Shown)
	packages, _ := changed(second, req.Packages, req.LeftOut)

	var files []wire.BuiltFile
	var missed []wire.NotDone
	for _, pkg := range packages {
		options := map[string]string{}
		for _, e := range pkg.Entries {
			live := slices.DeleteFunc(slices.Clone(e.Rules), func(rule string) bool {
				return slices.ContainsFunc(req.LeftOut, func(d wire.RuleLeftOut) bool {
					whole, _ := decided(d.Folders, pkg.Folder)
					return d.Rule == rule && whole
				})
			})
			// a compiler option holds for a whole tsconfig, so a rule at report below the package is shown for all of it
			report := slices.DeleteFunc(slices.Clone(live), func(rule string) bool {
				return !slices.ContainsFunc(req.Level, func(l wire.RuleLevel) bool {
					whole, below := decided(l.Folders, pkg.Folder)
					return l.Level == wire.SetReport && l.Rule == rule && (whole || len(below) > 0)
				})
			})
			var waits []string
			for _, c := range req.Shown {
				if whole, _ := decided(c.Folders, pkg.Folder); whole && c.Key == e.Key && c.Target == e.Target && slices.Contains(live, c.Rule) {
					waits = append(waits, c.Rule)
				}
			}
			if len(report)+len(waits) == 0 {
				continue
			}
			value, ok := onCommandLine(kinds[e.Key], e.Value)
			if !ok || slices.Contains(acting, e.Key) || slices.Contains(hiding, e.Key) || writing[e.Key] || configOnly[e.Key] && value != "false" {
				// a value that only waits is said as the second file's too: the built file holds the one in force
				rules := slices.Concat(report, waits)
				slices.Sort(rules)
				for _, rule := range slices.Compact(rules) {
					missed = append(missed, wire.NotDone{Rule: rule, What: "level-report", Folders: []string{pkg.Folder},
						Why: "the second run cannot set " + e.Key + " on tsc's command line"})
				}
				continue
			}
			options[e.Key] = value
			// a rule at report for the whole package is none leaveOut looks at, so the folders below it is left out in are
			// said here
			for _, rule := range report {
				everywhere := slices.ContainsFunc(req.Level, func(l wire.RuleLevel) bool {
					whole, _ := decided(l.Folders, pkg.Folder)
					return l.Level == wire.SetReport && l.Rule == rule && whole
				})
				var folders []string
				for _, d := range req.LeftOut {
					if d.Rule == rule {
						_, below := decided(d.Folders, pkg.Folder)
						folders = append(folders, below...)
					}
				}
				if everywhere && len(folders) > 0 {
					missed = append(missed, wire.NotDone{Rule: rule, What: "leave-out-folder", Folders: folders, Why: "a compiler option holds for every file of one tsconfig"})
				}
			}
		}
		if len(options) == 0 {
			continue
		}
		line := []string{"-p", strconv.Quote(path.Join(pkg.Folder, builtName))}
		keys := make([]string, 0, len(options))
		for key := range options {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			line = append(line, "--"+key, options[key])
		}
		line = append(line, "--incremental", "false", "--composite", "false")
		files = append(files, wire.BuiltFile{Path: path.Join(pkg.Folder, shownName), Text: strings.Join(line, " ") + "\n",
			Role: wire.RoleShown, Folder: pkg.Folder})
	}
	return files, missed
}

// onCommandLine is the value of an option of kind as one word of a response file: a list is joined by commas, and a
// word with a space is quoted. False where there is no such word, or tsc would read it as anything but that value: it
// splits an unquoted word at every character up to a space, gives a boolean option no word but true or false, gives a
// list option no word that begins with "-", and reads the word null as the option unset.
func onCommandLine(kind string, value wire.Value) (string, bool) {
	var v any
	if json.Unmarshal(value, &v) != nil {
		return "", false
	}
	word := ""
	switch v := v.(type) {
	case bool:
		if kind != "boolean" {
			return "", false
		}
		word = strconv.FormatBool(v)
	case float64:
		if kind != "number" {
			return "", false
		}
		word = strconv.FormatFloat(v, 'f', -1, 64)
	case string:
		if kind != "string" && kind != "enum" || !plainWord(v) {
			return "", false
		}
		word = v
	case []any:
		if kind != "list" {
			return "", false
		}
		var parts []string
		for _, one := range v {
			s, ok := one.(string)
			if !ok || strings.Contains(s, ",") || !plainWord(s) {
				return "", false
			}
			parts = append(parts, s)
		}
		word = strings.Join(parts, ",")
	default:
		return "", false
	}
	if word == "" || strings.ContainsFunc(word, func(r rune) bool { return r < ' ' || r == '"' }) {
		return "", false
	}
	if strings.Contains(word, " ") {
		word = `"` + word + `"`
	}
	return word, true
}

// plainWord says whether a string is a value on a command line: not an option, and not the word that unsets one.
func plainWord(s string) bool {
	s = strings.TrimSpace(s)
	return s != "null" && !strings.HasPrefix(s, "-")
}
