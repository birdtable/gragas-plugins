package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Report counts the issues of the project's own run, written with --output.json.path, by rule and file. An issue
// counts under each rule of the entries of its linter that hold its file, in the deepest package that holds it.
func (p *plug) Report(r wire.ReportRequest) (wire.ReportResponse, error) {
	var out wire.ReportResponse
	issues, err := issuesOf(r.Report.Data.Raw())
	if err != nil {
		return out, plugin.Unreadablef("/report", "%v", err)
	}
	type counted struct{ rule, path string }
	counts, unknown := map[counted]int{}, map[string]bool{}
	for _, is := range issues {
		file, ok := belowRoot(is.Pos.Filename, r.Root)
		if !ok {
			return out, plugin.Unreadablef("/report", "%s is not below the project's folder %s", is.Pos.Filename, r.Root)
		}
		rules, known, err := rulesAt(r.Packages, is.FromLinter, file)
		if err != nil {
			return out, plugin.Unreadablef("/packages", "%v", err)
		}
		if !known {
			unknown[is.FromLinter] = true
		}
		for _, rule := range rules {
			counts[counted{rule, file}]++
		}
	}
	for c, n := range counts {
		out.Counts = append(out.Counts, wire.RuleCount{Rule: c.rule, Path: c.path, Count: n})
	}
	out.Unknown = slices.Collect(maps.Keys(unknown))
	return out, nil
}

type reported struct {
	FromLinter string
	Pos        struct{ Filename string }
}

// issuesOf reads the report: one JSON document with nothing after it and an Issues key.
func issuesOf(data []byte) ([]reported, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var doc map[string]json.RawMessage
	if err := dec.Decode(&doc); err != nil {
		return nil, errors.New("the report is not one JSON document")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("the report holds more than one document")
	}
	raw, ok := doc["Issues"]
	if !ok {
		return nil, errors.New("the report has no Issues: it is not one of --output.json.path")
	}
	var out []reported
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("the report's Issues are not a list of issues")
	}
	for _, is := range out {
		if is.FromLinter == "" || is.Pos.Filename == "" {
			return nil, errors.New("an issue of the report names no linter or no file")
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
	return file, file != "." && !leaves(wire.Finding{Path: file})
}

// rulesAt are the rules a linter's report at a file counts under. known is whether any entry of the file's package
// has the linter for a key.
func rulesAt(packages []wire.BuildPackage, key, file string) (rules []string, known bool, err error) {
	var deepest *wire.BuildPackage
	for i, pkg := range packages {
		if under(file, pkg.Folder) && (deepest == nil || len(pkg.Folder) > len(deepest.Folder)) {
			deepest = &packages[i]
		}
	}
	if deepest == nil {
		return nil, false, nil
	}
	for _, e := range deepest.Entries {
		if e.Key != key {
			continue
		}
		known = true
		if e.Off {
			continue
		}
		held, err := matches(e.Files, file)
		if err != nil {
			return nil, false, err
		}
		exempt, err := matches(e.Exempt, file)
		if err != nil {
			return nil, false, err
		}
		if (held || len(e.Files) == 0) && !exempt {
			rules = append(rules, e.Rules...)
		}
	}
	slices.Sort(rules)
	return slices.Compact(rules), known, nil
}

// matches is whether any of the globs, counted from the repository's root, matches the file.
func matches(globs []string, file string) (bool, error) {
	for _, g := range globs {
		re, err := globRegexp(g)
		if err != nil {
			return false, err
		}
		if regexp.MustCompile("^(?:" + re + ")$").MatchString(file) {
			return true, nil
		}
	}
	return false, nil
}
