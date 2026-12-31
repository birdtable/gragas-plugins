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

// shownFiles is the second file of each package that has a rule at report or a value that waits: a response file, which
// `tsc @<file>` reads. It names the package's own tsconfig.json, so that the run reads the files its own run reads, and
// sets the options over it. tsc has no way to run some options alone, so what the config asks for is reported too.
func shownFiles(req wire.BuildRequest) ([]wire.BuiltFile, []wire.NotDone) {
	// A value that waits is read as a change, after the changes in effect, so it is the one that holds.
	second := req
	second.Changed = slices.Concat(req.Changed, req.Shown)
	packages, _ := changed(second, req.Packages, nil)

	var files []wire.BuiltFile
	var missed []wire.NotDone
	for _, pkg := range packages {
		options := map[string]string{}
		for _, e := range pkg.Entries {
			// a compiler option holds for a whole tsconfig, so a rule at report below the package is shown for all of it
			report := slices.DeleteFunc(slices.Clone(e.Rules), func(rule string) bool {
				return !slices.ContainsFunc(req.Level, func(l wire.RuleLevel) bool {
					whole, below := decided(l.Folders, pkg.Folder)
					return l.Level == wire.SetReport && l.Rule == rule && (whole || len(below) > 0)
				})
			})
			var waits []string
			for _, c := range req.Shown {
				if whole, _ := decided(c.Folders, pkg.Folder); whole && c.Key == e.Key && c.Target == e.Target && slices.Contains(e.Rules, c.Rule) {
					waits = append(waits, c.Rule)
				}
			}
			if len(report)+len(waits) == 0 {
				continue
			}
			value, ok := onCommandLine(e.Value)
			if !ok || writing[e.Key] || configOnly[e.Key] && value != "false" {
				say := func(rules []string, what string) {
					for _, rule := range rules {
						missed = append(missed, wire.NotDone{Rule: rule, What: what, Folders: []string{pkg.Folder},
							Why: "the second run cannot set " + e.Key + " on tsc's command line"})
					}
				}
				say(report, "level-report")
				say(waits, "change")
				continue
			}
			options[e.Key] = value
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

// onCommandLine is an option's value as one word of a response file: a list is joined by commas, and a word with a
// space is quoted. False where there is no such word.
func onCommandLine(value wire.Value) (string, bool) {
	var v any
	if json.Unmarshal(value, &v) != nil {
		return "", false
	}
	word := ""
	switch v := v.(type) {
	case bool:
		word = strconv.FormatBool(v)
	case float64:
		word = strconv.FormatFloat(v, 'f', -1, 64)
	case string:
		word = v
	case []any:
		var parts []string
		for _, one := range v {
			s, ok := one.(string)
			if !ok || strings.Contains(s, ",") {
				return "", false
			}
			parts = append(parts, s)
		}
		word = strings.Join(parts, ",")
	default:
		return "", false
	}
	if word == "" || strings.ContainsAny(word, "\"\n\r") {
		return "", false
	}
	if strings.ContainsAny(word, " \t") {
		word = `"` + word + `"`
	}
	return word, true
}
