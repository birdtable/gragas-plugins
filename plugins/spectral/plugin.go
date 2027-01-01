package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Spectral provides plan, entries, findings, build and compare. It has no rank.
type Spectral struct{ plugin.Unsupported }

const program = "spectral"

// globMeta are the characters spectral reads in a document argument as a pattern, so a fixture holding one is refused.
const globMeta = "*?[]{}()!|"

// The document a config round lints: spectral has no call that only loads a ruleset.
const (
	probeName = "gragas-spectral-probe.json"
	probeText = `{"openapi": "3.1.0", "info": {"title": "probe", "version": "1"}, "paths": {}}` + "\n"
)

// argv is a lint of paths under the ruleset. Spectral drops a document it cannot find from a run of several and
// lints the rest, unless it is told to fail on it.
func argv(s settings, paths ...string) []string {
	return append([]string{"lint", "--format", "json", "--quiet", "--fail-on-unmatched-globs", "--ruleset", "{scratch}/" + s.name}, paths...)
}

// Plan is one round:
//
//	config: the guard (guard.go), then spectral with the ruleset over a probe document, so a ruleset the tool
//	        will not load is told apart
//	run:    the guard, then spectral with the ruleset over each fixture, named one by one
func (Spectral) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "api-spec" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the api-spec target, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	// Sandboxed, as the manifest's config_loads_code says of every ruleset of this tool.
	run := &wire.Run{Program: program, Level: wire.LevelSandboxed}
	if s.text != "" {
		run.Place = []wire.File{{Path: s.name, Data: wire.Bytes{Data: []byte(s.text)}}}
	}
	if req.For == wire.ForConfig {
		run.Place = append(run.Place, wire.File{Path: probeName, Data: wire.Bytes{Data: []byte(probeText)}})
		run.Argv = argv(s, "{scratch}/"+probeName)
		return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: guardRun()}, {Run: run}}}, nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a document to lint")
	}
	paths := make([]string, len(req.Fixtures))
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		switch {
		case plugin.RefuseUnsafePath(0, f) != nil:
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		case strings.ContainsAny(f, globMeta):
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q holds one of %s, which spectral reads as a pattern", f, globMeta)
		case strings.EqualFold(f, guardName) || strings.EqualFold(f, guardDocName):
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is a file the plugin places for itself", f)
		case strings.EqualFold(f, s.name):
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is the ruleset the run names", f)
		}
		paths[i] = "{scratch}/" + f
	}
	run.Argv = argv(s, paths...)
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: guardRun()}, {Run: run}}}, nil
}

func wireSeverity(n int) wire.Severity {
	switch n {
	case 0:
		return wire.SeverityError
	case 1:
		return wire.SeverityWarning
	}
	return wire.SeverityInfo
}

// Entries are the rules the ruleset holds, each on or off as it leaves it, and the three codes spectral reports of
// its own, unrecognized-format only for a ruleset that holds a format. A hint is an info.
func (Spectral) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "api-spec" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the api-spec target, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	guard, run := runs(req.Have)
	if why := guarded(guard, req.Scratch); why != "" && (guard != nil || run != nil) {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "%s", why)
	}
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of spectral with the ruleset in what was gathered")
	}
	if _, why := report(run, req.Scratch); why != "" {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "spectral did not load the ruleset: %s", why)
	}
	var text string
	if len(req.Config) == 1 {
		text = req.Config[0].Data.Text()
	}
	optioned, err := optionedRules(text, s.rules)
	if err != nil {
		return wire.EntriesResponse{}, plugin.Refusedf("/config/0/data", "%s: %v", s.name, err)
	}
	out := []wire.Entry{}
	for _, k := range slices.Sorted(maps.Keys(always)) {
		e := wire.Entry{Key: k, On: k != unrecognized || holdsFormat(s.rules)}
		if e.On {
			e.Severity = wireSeverity(always[k])
		}
		out = append(out, e)
	}
	for _, k := range slices.Sorted(maps.Keys(s.rules)) {
		r := s.rules[k]
		e := wire.Entry{Key: k, On: r.on}
		if r.on {
			e.Severity = wireSeverity(r.severity)
			def := r.value
			if optioned[k] {
				without, options, _ := functionOptions(k, r)
				def = without
				if e.Options, err = value(options); err != nil {
					return wire.EntriesResponse{}, plugin.Refusedf("/config/0/data", "rule %q holds %v", k, err)
				}
			}
			if e.Value, err = value(def); err != nil {
				return wire.EntriesResponse{}, plugin.Refusedf("/config/0/data", "rule %q holds %v", k, err)
			}
		}
		out = append(out, e)
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// result is one item of spectral's JSON report: the fields the plugin reads. line and character count from 0. code is
// a rule's name.
type result struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Severity int    `json:"severity"`
	Source   string `json:"source"`
	Range    struct {
		Start struct {
			Line      int `json:"line"`
			Character int `json:"character"`
		} `json:"start"`
	} `json:"range"`
}

// Findings reads the run's report: each result in a fixture is keyed by its code, its line and column counted from 1. A
// result anywhere else makes the run one that did not run, never a clean one.
func (Spectral) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	guard, run := runs(req.Have)
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	if why := guarded(guard, req.Scratch); why != "" && (guard != nil || run != nil) {
		return notRun(why)
	}
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	got, why := report(run, req.Scratch)
	if why != "" {
		return notRun(why)
	}
	dir := strings.TrimRight(strings.ReplaceAll(req.Scratch, `\`, "/"), "/") + "/"
	out := []wire.Finding{}
	for _, v := range got {
		p, in := strings.CutPrefix(strings.ReplaceAll(v.Source, `\`, "/"), dir)
		if p = path.Clean(p); !in || !slices.Contains(req.Fixtures, p) {
			return notRun(fmt.Sprintf("spectral reported %s at %s, which is no fixture, so the run is not of what was placed", v.Code, scratch.Text(v.Source, req.Scratch)))
		}
		if v.Code == unrecognized && (isBuilt(req.Config) || !readsAny(s.rules)) {
			return notRun(fmt.Sprintf("spectral knows no format of %s, so no rule judged it", p))
		}
		out = append(out, wire.Finding{Key: v.Code, Message: v.Message, Path: p, Line: v.Range.Start.Line + 1, Column: v.Range.Start.Character + 1, Severity: wireSeverity(v.Severity)})
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// isBuilt is whether the ruleset is one of the shape Build writes: its name, a comment line, then JSON that
// extends spectral:oas with every rule off. A project's own of that shape is judged as strictly.
func isBuilt(config []wire.Config) bool {
	if len(config) != 1 || config[0].Path != builtName || config[0].Data == nil {
		return false
	}
	first, body, _ := strings.Cut(config[0].Data.Text(), "\n")
	var doc struct {
		Extends [][]string
	}
	return strings.HasPrefix(first, "# ") && json.Unmarshal([]byte(body), &doc) == nil &&
		len(doc.Extends) == 1 && slices.Equal(doc.Extends[0], []string{oas, "off"})
}

// runs are the plan's two runs among the results, by their step: the guard's and the lint's, each nil when it
// was not handed over.
func runs(have []wire.Result) (guard, lint *wire.Result) {
	for i := range have {
		switch {
		case have[i].Kind != wire.KindRun:
		case have[i].Step == 0:
			guard = &have[i]
		case have[i].Step == 1:
			lint = &have[i]
		}
	}
	return guard, lint
}

// report reads a run: its results, or why it is not a lint that finished. spectral exits 1 when a result is an error
// and 0 when none is; it exits 2 with no list for a ruleset it cannot load or a document it cannot find.
func report(run *wire.Result, dir string) ([]result, string) {
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	if run.Cut != nil && *run.Cut {
		return nil, "spectral's report was cut short, so it is not the whole run"
	}
	var got []result
	if run.Stdout != nil && json.Unmarshal([]byte(run.Stdout.Text()), &got) == nil && got != nil {
		errors := slices.ContainsFunc(got, func(r result) bool { return r.Severity == 0 })
		if (exit == 0 && !errors) || (exit == 1 && errors) {
			return got, ""
		}
	}
	why := fmt.Sprintf("spectral exited %d and printed no report that goes with it", exit)
	if run.Stderr != nil {
		if line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n"); line != "" {
			why += ": " + scratch.Text(line, dir)
		}
	}
	return nil, why
}

const builtName = "spectral.yaml"

const markGenerated = "Generated by gragas from the rulebook. Regenerate it, never change it by hand."

var severityNames = map[wire.Severity]string{wire.SeverityError: "error", wire.SeverityWarning: "warn", wire.SeverityInfo: "info"}
