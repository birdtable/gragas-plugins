package main

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// report.go counts the diagnostics of the project's own run, written with --pretty false --extendedDiagnostics.

// countedUnder is the one entry every diagnostic counts under: a diagnostic does not say which option found it.
const countedUnder = "strict"

var (
	// filesRead and totalTime are the first and the last line of the block tsc writes after its diagnostics, clean
	// or not (TypeScript 6.0.3, executeCommandLine.ts, reportStatistics).
	filesRead = regexp.MustCompile(`^Files:\s+(\d+)$`)
	totalTime = regexp.MustCompile(`^Total time:\s+\d+\.\d+s$`)
	// checkTime is the line of the block that is there only where tsc checked types: it lists the times it measured
	// (executeCommandLine.ts), and asks for no type error where there is a syntax, option or global error (watch.ts).
	checkTime = regexp.MustCompile(`^Check time:\s+\d+\.\d+s$`)
)

// Report counts them by rule and file, under each rule of the entries of strict that hold the file, in the deepest
// package that holds it. Files below .sst/ and node_modules/ are not counted.
func (Tsc) Report(req wire.ReportRequest) (wire.ReportResponse, error) {
	out := wire.ReportResponse{Counts: []wire.RuleCount{}, Unknown: []string{}}
	no := func(why string, said ...any) (wire.ReportResponse, error) {
		return wire.ReportResponse{}, plugin.Unreadablef("/report", why, said...)
	}
	text := strings.ReplaceAll(string(req.Report.Data.Raw()), "\r\n", "\n")
	if strings.ContainsRune(text, '\x1b') {
		return no("the report holds colour codes: run tsc with --pretty false")
	}
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	read, ends := 0, 0
	for _, line := range lines {
		if m := filesRead.FindStringSubmatch(line); m != nil {
			read, _ = strconv.Atoi(m[1])
		}
		if totalTime.MatchString(line) {
			ends++
		}
	}
	if ends != 1 || !totalTime.MatchString(lines[len(lines)-1]) {
		return no("the report does not end in the one block of --extendedDiagnostics, so tsc did not run, the report is cut or it holds more than one run")
	}
	if read == 0 {
		return no("the report says tsc read no file")
	}
	type counted struct{ rule, path string }
	counts, unknown := map[counted]int{}, map[string]bool{}
	for _, line := range lines {
		if !diagnostic.MatchString(line) {
			continue
		}
		m := finding.FindStringSubmatch(line)
		if m == nil {
			return no("a diagnostic with no file and position: %s", line)
		}
		name, code := m[finding.SubexpIndex("path")], m[finding.SubexpIndex("key")]
		// A fault of the config or of its options stops tsc before it checks the types, so the others are not there.
		if code == "TS6379" || path.Ext(name) == ".json" {
			return no("a fault of the config, which hides the other diagnostics: %s", line)
		}
		file, ok := belowRoot(name, req.Root)
		parts := strings.Split(file, "/")
		if slices.Contains(parts, ".sst") || slices.Contains(parts, "node_modules") {
			continue
		}
		if !ok {
			return no("%s is not below the project's folder %s", name, req.Root)
		}
		rules, known := countedRules(req.Packages, countedUnder, file)
		if !known {
			unknown[countedUnder] = true
		}
		for _, rule := range rules {
			counts[counted{rule, file}]++
		}
	}
	// After the diagnostics, so a fault that has a message of its own is said first.
	if !slices.ContainsFunc(lines, checkTime.MatchString) {
		return no("the report has no Check time line, so tsc checked no types: it holds a syntax, option or global error, or an incremental run answered from its .tsbuildinfo (run it with --incremental false, with composite also --composite false)")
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
