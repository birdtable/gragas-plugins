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

// report.go counts the results of the project's own run, written with --format json.

// Report counts them by rule and file. A result counts under each rule of the entries of its code that hold its
// file, in the deepest package that holds it.
func (Spectral) Report(req wire.ReportRequest) (wire.ReportResponse, error) {
	out := wire.ReportResponse{Counts: []wire.RuleCount{}, Unknown: []string{}}
	var got []result
	if err := json.Unmarshal(req.Report.Data.Raw(), &got); err != nil || got == nil {
		return wire.ReportResponse{}, plugin.Unreadablef("/report", "%s", "spectral's report is no whole list of results")
	}
	type counted struct{ rule, path string }
	counts, unknown := map[counted]int{}, map[string]bool{}
	for _, r := range got {
		if r.Code == "" || r.Source == "" {
			return wire.ReportResponse{}, plugin.Unreadablef("/report", "%s", "a result of spectral's report has no code or no source")
		}
		file, ok := belowRoot(r.Source, req.Root)
		if !ok {
			return wire.ReportResponse{}, plugin.Unreadablef("/report", "%s", fmt.Sprintf("%s is not below the project's folder %s", r.Source, req.Root))
		}
		rules, known := countedRules(req.Packages, r.Code, file)
		if !known {
			unknown[r.Code] = true
		}
		for _, rule := range rules {
			counts[counted{rule, file}]++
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
