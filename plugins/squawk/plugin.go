package main

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Squawk provides plan, entries, findings and preset. It has no rank: a rule is on or off.
type Squawk struct{ plugin.Unsupported }

const program = "squawk"

// A run collects at most 16 files, and a round takes at most 16 steps.
const perRun, maxRuns = 16, 16

// globMeta are the characters squawk reads in a path argument as a pattern, so a fixture holding one is refused.
const globMeta = "*?[]{}"

// The empty file a config round lints: squawk keeps a path only when the system can stat it, which the null device
// may not be on every system.
const probeName = "gragas-squawk-probe.sql"

func argv(s settings, paths ...string) []string {
	return append([]string{"--reporter", "json", "--config", "{scratch}/" + s.name}, paths...)
}

// Plan is one round:
//
//	config: squawk with the config over an empty file, so a config the tool will not load is told apart
//	run:    squawk with the config over each fixture, named one by one
func (Squawk) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "migration" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the migration target, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	run := &wire.Run{Program: program, Level: wire.LevelIsolated}
	if s.text != "" {
		run.Place = []wire.File{{Path: s.name, Data: wire.Bytes{Data: []byte(s.text)}}}
	}
	if req.For == wire.ForConfig {
		run.Place = append(run.Place, wire.File{Path: probeName, Data: wire.Bytes{Data: []byte{}}})
		run.Argv = argv(s, "{scratch}/"+probeName)
		return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to lint")
	}
	if len(req.Fixtures) > perRun*maxRuns {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "%d files are more than the %d one squawk check takes", len(req.Fixtures), perRun*maxRuns)
	}
	paths := make([]string, len(req.Fixtures))
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		switch {
		case plugin.RefuseUnsafePath(0, f) != nil:
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		case strings.ContainsAny(f, globMeta):
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q holds one of %s, which squawk reads as a pattern", f, globMeta)
		case strings.EqualFold(f, probeName):
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is the empty file the config round places", f)
		case strings.EqualFold(f, s.name):
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is the config the run names", f)
		}
		paths[i] = "{scratch}/" + f
	}
	// Of several paths squawk drops the one it cannot find, lints the rest and can exit 0. So each run collects the files
	// it names, and Findings holds them to the plan. The first run places the config for all of them.
	var steps []wire.Step
	for i := 0; i < len(paths); i += perRun {
		end := min(i+perRun, len(paths))
		one := *run
		one.Argv = argv(s, paths[i:end]...)
		one.Collect = req.Fixtures[i:end]
		if i > 0 {
			one.Place = nil
		}
		steps = append(steps, wire.Step{Run: &one})
	}
	return wire.PlanResponse{Final: true, Steps: steps}, nil
}

// on is whether s turns a rule on: an exclusion wins over an inclusion.
func (s settings) on(rule string, byDefault bool) bool {
	return !s.excluded[rule] && (byDefault || s.included[rule])
}

// Entries are the rules squawk has, each on or off as the config leaves it. Every rule that is on is an error, since
// one violation fails squawk's exit status. syntax-error and unused-ignore are always on. require-timeout-settings is no entry: no
// finding carries it, and a config that names it names the two rules it stands for.
func (Squawk) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "migration" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the migration target, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of squawk with the config in what was gathered")
	}
	if _, why := report(run, req.Scratch); why != "" {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "squawk did not load the config: %s", why)
	}
	out := []wire.Entry{{Key: syntaxError, On: true, Severity: wire.SeverityError}, {Key: unusedIgnore, On: true, Severity: wire.SeverityError}}
	for _, list := range []struct {
		names     []string
		byDefault bool
	}{{defaultRules, true}, {optInRules, false}} {
		for _, r := range list.names {
			e := wire.Entry{Key: r, On: s.on(r, list.byDefault)}
			if e.On {
				e.Severity = wire.SeverityError
			}
			out = append(out, e)
		}
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// violation is one item of squawk's JSON report: the fields the plugin reads. line and column count from 0.
type violation struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Rule    string `json:"rule_name"`
	Message string `json:"message"`
}

// Findings reads the runs' reports: each violation in a fixture is an error keyed by its rule's name, its line and
// column counted from 1. Fewer or more runs than the plan makes, a run with no report or without one of its files, or
// a violation anywhere else makes the whole one that did not run, never a clean one.
func (Squawk) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	if _, err := readConfig(req.Config); err != nil {
		return wire.FindingsResponse{}, err
	}
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	var runs []*wire.Result
	for i := range req.Have {
		if req.Have[i].Kind == wire.KindRun {
			runs = append(runs, &req.Have[i])
		}
	}
	if len(runs) == 0 {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	batches := slices.Collect(slices.Chunk(req.Fixtures, perRun))
	if len(runs) != len(batches) {
		return notRun(fmt.Sprintf("squawk ran %d times where %d files take %d runs", len(runs), len(req.Fixtures), len(batches)))
	}
	var got []violation
	for i, run := range runs {
		one, why := report(run, req.Scratch)
		if why != "" {
			return notRun(why)
		}
		for _, f := range batches[i] {
			if !slices.ContainsFunc(run.Files, func(had wire.File) bool { return had.Path == f }) {
				return notRun(fmt.Sprintf("the file %s was not there after squawk's run, so it was not linted", scratch.Text(f, req.Scratch)))
			}
		}
		got = append(got, one...)
	}
	dir := strings.TrimRight(strings.ReplaceAll(req.Scratch, `\`, "/"), "/") + "/"
	out := []wire.Finding{}
	for _, v := range got {
		p, in := strings.CutPrefix(strings.ReplaceAll(v.File, `\`, "/"), dir)
		if p = path.Clean(p); !in || !slices.Contains(req.Fixtures, p) {
			return notRun(fmt.Sprintf("squawk reported %s at %s, which is no fixture, so the run is not of what was placed", v.Rule, scratch.Text(v.File, req.Scratch)))
		}
		out = append(out, wire.Finding{Key: v.Rule, Message: v.Message, Path: p, Line: v.Line + 1, Column: v.Column + 1, Severity: wire.SeverityError})
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// lastRun is the last run among the results, nil when there is none.
func lastRun(have []wire.Result) *wire.Result {
	for i := len(have) - 1; i >= 0; i-- {
		if have[i].Kind == wire.KindRun {
			return &have[i]
		}
	}
	return nil
}

// report reads a run: its violations, or why it is not a lint that finished. squawk exits 0 with an empty list and 1
// with a list of violations; it exits 1 with no list for a config it cannot load or a file it cannot find.
func report(run *wire.Result, dir string) ([]violation, string) {
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	if run.Cut != nil && *run.Cut {
		return nil, "squawk's report was cut short, so it is not the whole run"
	}
	var got []violation
	if run.Stdout != nil && json.Unmarshal([]byte(run.Stdout.Text()), &got) == nil && got != nil {
		if (exit == 0 && len(got) == 0) || (exit == 1 && len(got) > 0) {
			return got, ""
		}
	}
	why := fmt.Sprintf("squawk exited %d and printed no report that goes with it", exit)
	if run.Stderr != nil {
		if line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n"); line != "" {
			why += ": " + scratch.Text(line, dir)
		}
	}
	return nil, why
}

const presetName = "squawk.toml"

const markGenerated = "Generated by gragas from the rulebook. Regenerate it, never change it by hand."

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}

// Preset writes squawk.toml: the mark in its first line, then the opt-in rules the entries name as included_rules and
// every default rule no entry turns on, with the entries switched off, as excluded_rules, so only a bound rule runs.
func (Squawk) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	var included, excluded []string
	for i, e := range req.Entries {
		if e.Target != "migration" {
			return wire.PresetResponse{}, plugin.Refusedf(fmt.Sprintf("/entries/%d/target", i), "squawk checks migrations alone, and %s is an entry of the %s target", e.Key, e.Target)
		}
		at := fmt.Sprintf("/entries/%d", i)
		name := canonical(e.Key)
		switch {
		case given(e.Options) || given(e.Value):
			return wire.PresetResponse{}, plugin.Refusedf(at, "a squawk rule is on or off, and the plugin writes no value or option of %s", e.Key)
		case (name == syntaxError || name == unusedIgnore) && !e.Off:
			continue
		case name == alias:
			// The config would read back as the two rules, never as this entry.
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%q is a name for %s, and no finding carries it: name those rules", e.Key, strings.Join(aliased, " and "))
		case !known(name):
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%q is no rule of squawk 2.75.0 that a config can set", e.Key)
		}
		if e.Off {
			excluded = append(excluded, name)
		} else if slices.Contains(optInRules, name) {
			included = append(included, name)
		}
	}
	on := map[string]bool{}
	for _, e := range req.Entries {
		if !e.Off {
			on[canonical(e.Key)] = true
		}
	}
	for _, r := range defaultRules {
		if !on[r] {
			excluded = append(excluded, r)
		}
	}
	mark := req.Mark
	if mark == "" {
		mark = markGenerated
	}
	// The mark is a TOML comment, which a line break ends.
	for _, r := range mark {
		if (r < 0x20 && r != '\t') || r == 0x7f {
			return wire.PresetResponse{}, plugin.Refusedf("/mark", "the mark is written as a comment on one line, and holds the control character %U", r)
		}
	}
	text := "# " + mark + "\n"
	for _, list := range []struct {
		key   string
		names []string
	}{{"included_rules", included}, {"excluded_rules", excluded}} {
		if len(list.names) > 0 {
			slices.Sort(list.names)
			text += list.key + " = " + array(slices.Compact(list.names)) + "\n"
		}
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: presetName, Text: text}}}, nil
}
