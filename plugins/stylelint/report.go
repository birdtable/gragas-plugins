package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// report.go counts the warnings of the project's own run, written with --formatter json.

// Report counts them by rule and file. A warning counts under each rule of the entries of its key that hold its file,
// in the deepest package that holds it. A rule Stylelint doesn't know judged nothing: it is unknown and never counted.
func (Stylelint) Report(req wire.ReportRequest) (wire.ReportResponse, error) {
	out := wire.ReportResponse{Counts: []wire.RuleCount{}, Unknown: []string{}}
	results, err := resultsOf(req.Report.Data.Raw())
	if err != nil {
		return wire.ReportResponse{}, plugin.Unreadablef("/report", "%v", err)
	}
	type counted struct{ rule, path string }
	counts, unknown := map[counted]int{}, map[string]bool{}
	for _, r := range results {
		file, ok := belowRoot(r.Source, req.Root)
		if !ok {
			return wire.ReportResponse{}, plugin.Unreadablef("/report", "%s is not below the project's folder %s", r.Source, req.Root)
		}
		for _, w := range r.Warnings {
			// a file that did not parse is no rule's message
			if w.Rule == "" || w.Rule == "CssSyntaxError" {
				continue
			}
			if strings.HasPrefix(w.Text, "Unknown rule "+w.Rule+".") {
				unknown[w.Rule] = true
				continue
			}
			var rules []string
			known := false
			for _, key := range keys(w.Rule, w.Text) {
				held, named := countedRules(req.Packages, key, file)
				rules, known = append(rules, held...), known || named
			}
			if !known {
				unknown[w.Rule] = true
			}
			slices.Sort(rules)
			for _, rule := range slices.Compact(rules) {
				counts[counted{rule, file}]++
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

// resultsOf reads the report: one JSON list of results with nothing after it.
func resultsOf(data []byte) ([]result, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var out []result
	if err := dec.Decode(&out); err != nil || len(out) == 0 {
		return nil, errors.New("the report is not a list of results as --formatter json writes it")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("the report holds more than one document")
	}
	for _, r := range out {
		if r.Source == "" || r.Warnings == nil {
			return nil, errors.New("a result of the report names no file or has no warnings")
		}
		// a rule whose option was refused judged nothing, and the report does not say which: no count of it is a zero
		if len(r.InvalidOptionWarnings) > 0 {
			return nil, errors.New("Stylelint refused an option of the config, so a rule of the run judged nothing")
		}
	}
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

// countedRules are the rules a warning of key at a file counts under. known is whether any entry of the file's package
// has the key.
func countedRules(packages []wire.BuildPackage, key, file string) (rules []string, known bool) {
	var deepest *wire.BuildPackage
	for i, pkg := range packages {
		if under(file, pkg.Folder) && (deepest == nil || len(pkg.Folder) > len(deepest.Folder)) {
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
	return rules, known
}
