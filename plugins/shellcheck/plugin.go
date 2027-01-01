package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Shellcheck provides plan, entries, findings, build and compare.
type Shellcheck struct{ plugin.Unsupported }

const (
	program = "shellcheck"
	target  = "source"
)

// defaults is what an example is linted with where no built file is given: every finding from warnings up.
var defaults = rules{severityKey: {level: wire.SeverityError, from: "warning"}}

// settings are what the built script has set, from the config and from what a read of it answered.
func settings(config []wire.Config, have []wire.Result) (rules, error) {
	out := rules{}
	add := func(at, name string, data []byte) error {
		if path.Base(name) != scriptName {
			return nil
		}
		set, err := scriptRules(at, name, string(data))
		maps.Copy(out, set)
		return err
	}
	for i, c := range config {
		if c.Data != nil {
			if err := add(fmt.Sprintf("/config/%d/data", i), c.Path, c.Data.Raw()); err != nil {
				return nil, err
			}
		}
	}
	for i, r := range have {
		if r.Kind != wire.KindRead {
			continue
		}
		for j, f := range r.Files {
			if err := add(fmt.Sprintf("/have/%d/files/%d", i, j), f.Path, f.Data.Raw()); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// calls are the flags of the calls of shellcheck a set of rules makes.
func calls(set rules) [][]string {
	if len(set) == 0 {
		set = defaults
	}
	both := flags(set)
	return slices.DeleteFunc(both[:], func(c []string) bool { return len(c) == 0 })
}

// Plan lints the example files with the flags of the project's run, and for the config reads a built file that came
// without its bytes and refuses one given that build does not write. It does not run the script: which files a
// project's run takes is not proven by an example.
func (Shellcheck) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != target {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the %s target, not %s", target, req.Target)
	}
	if err := plugin.RefuseUnsafePaths(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	if req.For == wire.ForConfig {
		out := wire.PlanResponse{Steps: []wire.Step{}, Final: true}
		for i, c := range req.Config {
			if c.Data == nil {
				out.Steps = append(out.Steps, wire.Step{Read: &wire.Read{Glob: c.Path}})
				continue
			}
			if path.Base(c.Path) != scriptName {
				continue
			}
			at := fmt.Sprintf("/config/%d/data", i)
			if _, err := scriptRules(at, c.Path, string(c.Data.Raw())); err != nil {
				return wire.PlanResponse{}, plugin.Refusedf(at, "%s is not the script build writes", c.Path)
			}
		}
		return out, nil
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to lint")
	}
	files := make([]string, 0, len(req.Fixtures))
	for i, f := range req.Fixtures {
		if plugin.RefuseUnsafePath(0, f) != nil {
			return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/body/fixtures/%d", i), "the fixture %q is not a plain relative path inside the project", f)
		}
		files = append(files, "{scratch}/"+f)
	}
	set, err := settings(req.Config, req.Have)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	out := wire.PlanResponse{Steps: []wire.Step{}, Final: true}
	for _, call := range calls(set) {
		argv := append(append(slices.Clone(call), "--format=json1", "--"), files...)
		out.Steps = append(out.Steps, wire.Step{Run: &wire.Run{Program: program, Argv: argv, Level: wire.LevelIsolated}})
	}
	return out, nil
}

// Entries are what the built script has set.
func (Shellcheck) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	set, err := settings(req.Config, req.Have)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	out := wire.EntriesResponse{Entries: []wire.Entry{}}
	for _, key := range slices.Sorted(maps.Keys(set)) {
		s := set[key]
		e := wire.Entry{Key: key, On: s.level != "", Severity: s.level}
		if s.from != "" {
			e.Value = wire.Value(strconv.Quote(s.from))
		}
		out.Entries = append(out.Entries, e)
	}
	return out, nil
}

// comment is one finding of shellcheck's json1 report.
type comment struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// report is a run's findings, or why it is not a lint that finished: shellcheck exits 1 with findings and 0 with none,
// and higher where a file was not read or a flag not taken.
func report(run wire.Result) ([]comment, string) {
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	if run.Cut != nil && *run.Cut {
		return nil, "shellcheck's report was cut short"
	}
	var out struct {
		Comments []comment `json:"comments"`
	}
	if (exit == 0 || exit == 1) && run.Stdout != nil && json.Unmarshal([]byte(run.Stdout.Text()), &out) == nil && out.Comments != nil && (exit == 0) == (len(out.Comments) == 0) {
		return out.Comments, ""
	}
	return nil, "shellcheck exited " + strconv.Itoa(exit) + " with no report of it"
}

// Findings reads the report of each call, a finding once. Its key is the entry of its code, or else the severity
// entry, by whose level it is an error or a warning.
func (Shellcheck) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	set, err := settings(req.Config, req.Have)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	if len(set) == 0 {
		set = defaults
	}
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	out := []wire.Finding{}
	ran := 0
	for _, run := range req.Have {
		if run.Kind != wire.KindRun {
			continue
		}
		ran++
		comments, why := report(run)
		if why != "" {
			return notRun(why)
		}
		for _, c := range comments {
			file, in := inScratch(c.File, req.Scratch)
			if !in || !slices.Contains(req.Fixtures, file) {
				return notRun(fmt.Sprintf("shellcheck reported %s, which is not a fixture", scratch.Text(c.File, req.Scratch)))
			}
			key := fmt.Sprintf("SC%04d", c.Code)
			if set[key].level == "" {
				key = severityKey
			}
			if set[key].level == "" {
				return notRun("shellcheck reported " + fmt.Sprintf("SC%04d", c.Code) + ", which nothing asked for")
			}
			f := wire.Finding{Key: key, Message: fmt.Sprintf("SC%04d: %s", c.Code, c.Message), Path: file, Line: c.Line, Column: c.Column, Severity: set[key].level}
			if !slices.Contains(out, f) {
				out = append(out, f)
			}
		}
	}
	if ran != len(calls(set)) {
		return notRun(fmt.Sprintf("%d runs of shellcheck were gathered, and the rules make %d", ran, len(calls(set))))
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// inScratch is a reported path relative to the scratch folder, slash-separated, and whether it is inside it.
func inScratch(file, dir string) (string, bool) {
	f := strings.ReplaceAll(file, `\`, "/")
	d := strings.TrimRight(strings.ReplaceAll(dir, `\`, "/"), "/")
	rest, ok := strings.CutPrefix(f, d+"/")
	if d == "" || !ok || rest == "" {
		return f, false
	}
	if rest = path.Clean(rest); rest == ".." || strings.HasPrefix(rest, "../") {
		return f, false
	}
	return rest, true
}
