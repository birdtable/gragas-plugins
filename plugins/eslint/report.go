package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// report.go counts the messages of the project's own run, written with --format json.

// Report counts them by rule and file. A message counts under each rule of the entries of its key that hold its file,
// in the deepest package that holds it.
func (e Eslint) Report(req wire.ReportRequest) (wire.ReportResponse, error) {
	out := wire.ReportResponse{Counts: []wire.RuleCount{}, Unknown: []string{}}
	results, err := resultsOf(req.Report.Data.Raw())
	if err != nil {
		return wire.ReportResponse{}, plugin.Unreadablef("/report", "%v", err)
	}
	type counted struct{ rule, path string }
	counts, unknown := map[counted]int{}, map[string]bool{}
	for _, r := range results {
		file := strings.ReplaceAll(cut(r.FilePath, req.Root), `\`, "/")
		file = strings.TrimPrefix(file, "./")
		if strings.HasPrefix(file, "/") || file == ".." || strings.HasPrefix(file, "../") || len(file) > 1 && file[1] == ':' {
			return wire.ReportResponse{}, plugin.Unreadablef("/report", "%s is not below the project's folder %s", r.FilePath, req.Root)
		}
		for _, m := range r.Messages {
			// a file that did not parse and an unused disable comment are no rule's message
			if m.RuleID == "" {
				continue
			}
			key := m.RuleID
			if mark := foundMark.FindStringSubmatch(m.Message); mark != nil && slices.Contains(banRules, coreRule(key)) {
				key = coreRule(key) + ":" + mark[1]
			}
			rules, known := countedRules(req.Packages, key, file)
			if !known {
				unknown[key] = true
			}
			for _, rule := range rules {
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

type linted struct {
	FilePath string `json:"filePath"`
	Messages []struct {
		RuleID  string `json:"ruleId"`
		Message string `json:"message"`
	} `json:"messages"`
}

// resultsOf reads the report: one JSON list of results with nothing after it.
func resultsOf(data []byte) ([]linted, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var out []linted
	if err := dec.Decode(&out); err != nil || out == nil {
		return nil, errors.New("the report is not the JSON list --format json writes")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("the report holds more than one document")
	}
	for _, r := range out {
		if r.FilePath == "" || r.Messages == nil {
			return nil, errors.New("a result of the report names no file or has no messages")
		}
	}
	return out, nil
}

// countedRules are the rules a message of key at a file counts under. known is whether any entry of the file's package has
// the key.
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
	slices.Sort(rules)
	return slices.Compact(rules), known
}
