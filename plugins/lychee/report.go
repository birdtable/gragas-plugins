package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// report.go counts the dead links of the project's own run, written with --format json.

// Report counts them by rule and file, the links that timed out among them. A link counts under each rule of the
// entries that hold its file, in the deepest package that holds it. Two dead links of one file are one count of two.
func (Lychee) Report(req wire.ReportRequest) (wire.ReportResponse, error) {
	out := wire.ReportResponse{Counts: []wire.RuleCount{}, Unknown: []string{}}
	var got struct {
		report
		Total    *int `json:"total"`
		Timeouts int  `json:"timeouts"`
	}
	if err := json.Unmarshal(req.Report.Data.Raw(), &got); err != nil || got.Total == nil || got.Errors == nil || got.Failed == nil || got.TimedOut == nil {
		return wire.ReportResponse{}, plugin.Unreadablef("/report", "%s", "no whole JSON report of lychee")
	}
	if *got.Total == 0 {
		return wire.ReportResponse{}, plugin.Unreadablef("/report", "%s", "lychee checked no link, so its report says nothing of the files")
	}
	// A report that counts a failure it does not place is not a clean run.
	if *got.Errors > 0 && len(got.Failed) == 0 || got.Timeouts > 0 && len(got.TimedOut) == 0 {
		return wire.ReportResponse{}, plugin.Unreadablef("/report", "%s", "lychee's report counts a failure and names no link")
	}
	type counted struct{ rule, path string }
	counts, unknown := map[counted]int{}, map[string]bool{}
	for _, failed := range []map[string][]link{got.Failed, got.TimedOut} {
		for _, name := range slices.Sorted(maps.Keys(failed)) {
			file, ok := belowRoot(name, req.Root)
			if !ok || strings.Contains(name, "://") {
				return wire.ReportResponse{}, plugin.Unreadablef("/report", "%s", fmt.Sprintf("%s is no file below the project's folder %s", name, req.Root))
			}
			rules, known := countedRules(req.Packages, entryKey, file)
			if !known && len(failed[name]) > 0 {
				unknown[entryKey] = true
			}
			for _, rule := range rules {
				if n := len(failed[name]); n > 0 {
					counts[counted{rule, file}] += n
				}
			}
		}
	}
	for c, n := range counts {
		out.Counts = append(out.Counts, wire.RuleCount{Rule: c.rule, Path: c.path, Count: n})
	}
	slices.SortFunc(out.Counts, func(a, b wire.RuleCount) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return strings.Compare(a.Rule, b.Rule)
	})
	out.Unknown = append(out.Unknown, slices.Sorted(maps.Keys(unknown))...)
	return out, nil
}

// belowRoot is the file's path from the project's folder, which the report may write before it.
func belowRoot(file, root string) (string, bool) {
	file = path.Clean(strings.ReplaceAll(file, `\`, "/"))
	if root != "" {
		file = strings.TrimPrefix(file, strings.TrimSuffix(strings.ReplaceAll(root, `\`, "/"), "/")+"/")
	}
	outside := path.IsAbs(file) || file == "." || file == ".." || strings.HasPrefix(file, "../") || len(file) > 1 && file[1] == ':'
	return file, !outside
}

// countedRules are the rules an issue of key at a file counts under. known is whether any entry of the file's
// package has the key.
func countedRules(packages []wire.BuildPackage, key, file string) (rules []string, known bool) {
	var deepest *wire.BuildPackage
	for i, pkg := range packages {
		holds := pkg.Folder == "" || strings.HasPrefix(file, pkg.Folder+"/")
		if holds && (deepest == nil || len(pkg.Folder) > len(deepest.Folder)) {
			deepest = &packages[i]
		}
	}
	if deepest == nil {
		return nil, false
	}
	for _, entry := range deepest.Entries {
		if entry.Key != key {
			continue
		}
		known = true
		if !entry.Off && inScope(entry.Files, entry.Exempt, file) {
			rules = append(rules, entry.Rules...)
		}
	}
	slices.Sort(rules)
	return slices.Compact(rules), known
}

// inScope is whether the entry's globs, counted from the repository's root, hold the file.
func inScope(files, exempt []string, file string) bool {
	within := func(globs []string) bool {
		return slices.ContainsFunc(globs, func(glob string) bool { return globPattern(glob).MatchString(file) })
	}
	return (len(files) == 0 || within(files)) && !within(exempt)
}

// braces is a list in braces, as QuoteMeta writes it.
var braces = regexp.MustCompile(`\\\{[^{}\\]*(?:\\[^{}][^{}\\]*)*\\\}`)

// globPattern is a glob as a pattern: **, *, ? and a list in braces. Every other character is quoted.
func globPattern(glob string) *regexp.Regexp {
	said := strings.NewReplacer(`\*\*/`, `(?:.*/)?`, `\*\*`, `.*`, `\*`, `[^/]*`, `\?`, `[^/]`).Replace(regexp.QuoteMeta(strings.ReplaceAll(strings.TrimPrefix(glob, "./"), `\`, "")))
	said = braces.ReplaceAllStringFunc(said, func(list string) string {
		return "(?:" + strings.ReplaceAll(list[2:len(list)-2], ",", "|") + ")"
	})
	return regexp.MustCompile("^" + said + "$")
}
