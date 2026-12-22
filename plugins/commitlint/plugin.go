package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Commitlint provides plan, entries and findings. It has no rank and no preset.
type Commitlint struct{ plugin.Unsupported }

// formatter is the one program the plugin places: the wasm holds its bytes, so the bundle's digest covers them.
//
//go:embed formatter.mjs
var formatter []byte

const (
	configName    = ".commitlintrc.json"
	formatterName = "gragas-commitlint-formatter.mjs"
)

// known is every rule commitlint 21.3.0 ships, sorted.
var known = strings.Fields(`body-case body-empty body-full-stop body-leading-blank body-max-length
body-max-line-length body-min-length breaking-change-exclamation-mark footer-empty footer-leading-blank
footer-max-length footer-max-line-length footer-min-length header-breaking-change header-case header-full-stop
header-max-length header-min-length header-trim references-empty scope-case scope-delimiter-style scope-empty
scope-enum scope-max-length scope-min-length signed-off-by subject-case subject-empty subject-exclamation-mark
subject-full-stop subject-max-length subject-min-length trailer-exists type-case type-empty type-enum
type-max-length type-min-length`)

// checkConfig holds the request's one config to what this plugin runs: strict JSON with rules of its own and
// nothing that makes commitlint load code.
func checkConfig(config []wire.Config) error {
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return err
	}
	if len(config) == 0 {
		return plugin.Refusedf("/config", "commitlint checks nothing without rules, and there is no %s", configName)
	}
	for i, c := range config {
		at := fmt.Sprintf("/config/%d/path", i)
		switch {
		case c.Path != configName:
			return plugin.Refusedf(at, "this plugin reads %s only, not %s", configName, c.Path)
		case i > 0:
			return plugin.Refusedf(at, "commitlint reads one config, and %s is a second", c.Path)
		case c.Data == nil:
			return plugin.Refusedf(at, "%s came with no bytes (a file over 1 MiB)", c.Path)
		}
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(config[0].Data.Data, &keys); err != nil {
		return plugin.Refusedf("/config/0/data", "%s is not a JSON object: %v", configName, err)
	}
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		switch k {
		case "$schema", "rules", "defaultIgnores", "helpUrl":
		case "extends", "plugins":
			return plugin.Refusedf("/config/0/data", "%s is refused: it makes commitlint load code and run it", k)
		default:
			return plugin.Refusedf("/config/0/data", "the key %q is not one this plugin runs", k)
		}
	}
	var rules map[string]json.RawMessage
	if json.Unmarshal(keys["rules"], &rules) != nil || len(rules) == 0 {
		return plugin.Refusedf("/config/0/data", "%s has no rules of its own", configName)
	}
	return nil
}

func commitlint(argv ...string) *wire.Run {
	return &wire.Run{
		Program: "commitlint", Level: wire.LevelIsolated,
		Argv: append([]string{"--config", "{scratch}/" + configName}, argv...),
	}
}

// Plan loads the config alone for the entries. For a run it reads each message in round 0 and lints each, on stdin,
// in round 1.
func (Commitlint) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	if err := checkConfig(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	if req.For == wire.ForConfig {
		if req.Round != 0 {
			return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
		}
		return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: commitlint("--print-config", "json")}}}, nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a commit message to check")
	}
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		if plugin.RefuseUnsafePath(0, f) != nil || strings.ContainsAny(f, `*?[]{}\`) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		}
		if strings.EqualFold(f, configName) || strings.EqualFold(f, formatterName) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q has the name of a file the run uses", f)
		}
	}
	steps := []wire.Step{}
	switch req.Round {
	case 0:
		for _, f := range req.Fixtures {
			steps = append(steps, wire.Step{Read: &wire.Read{Glob: f}})
		}
		return wire.PlanResponse{Steps: steps}, nil
	case 1:
		for _, f := range req.Fixtures {
			message, ok := read(req.Have, f)
			if !ok {
				return wire.PlanResponse{}, plugin.Unreadablef("/have", "the file %s was asked for and not given", f)
			}
			run := commitlint("--format", "{scratch}/"+formatterName)
			run.Stdin = &wire.Bytes{Data: message}
			run.Place = []wire.File{{Path: formatterName, Data: wire.Bytes{Data: formatter}}}
			steps = append(steps, wire.Step{Run: run})
		}
		return wire.PlanResponse{Final: true, Steps: steps}, nil
	}
	return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 1", req.Round)
}

func read(have []wire.Result, file string) ([]byte, bool) {
	for _, r := range have {
		if r.Kind != wire.KindRead {
			continue
		}
		for _, f := range r.Files {
			if f.Path == file {
				return f.Data.Raw(), true
			}
		}
	}
	return nil, false
}

// Entries is one entry for each rule, as commitlint printed the config it loaded: on at level 1 (a warning) or 2
// (an error), its value the rule's condition and value.
func (Commitlint) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	if err := checkConfig(req.Config); err != nil {
		return wire.EntriesResponse{}, err
	}
	runs := runsOf(req.Have)
	if len(runs) == 0 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of commitlint with the config in what was gathered")
	}
	run := runs[len(runs)-1]
	var loaded struct {
		Rules map[string][]json.RawMessage `json:"rules"`
	}
	if run.Exit == nil || *run.Exit != 0 || run.Stdout == nil || json.Unmarshal(run.Stdout.Raw(), &loaded) != nil || loaded.Rules == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "commitlint did not load the config: %s", said(run, req.Scratch))
	}
	keys := slices.Concat(known, slices.Collect(maps.Keys(loaded.Rules)))
	slices.Sort(keys)
	out := []wire.Entry{}
	for _, k := range slices.Compact(keys) {
		e := wire.Entry{Key: k}
		if rule := loaded.Rules[k]; len(rule) > 0 {
			var level int
			if json.Unmarshal(rule[0], &level) != nil || level < 0 || level > 2 {
				return wire.EntriesResponse{}, plugin.Unreadablef("/have", "the level of the rule %s is not 0, 1 or 2", k)
			}
			value, err := json.Marshal(rule[1:])
			if err != nil {
				return wire.EntriesResponse{}, plugin.Bugf("the rule %s did not encode: %v", k, err)
			}
			e.Value = value
			if level > 0 {
				e.On, e.Severity = true, severity(level)
			}
		}
		out = append(out, e)
	}
	return wire.EntriesResponse{Entries: out}, nil
}

func severity(level int) wire.Severity {
	if level == 1 {
		return wire.SeverityWarning
	}
	return wire.SeverityError
}

// report is commitlint 21's report object, as the placed formatter prints it.
type report struct {
	Valid   *bool `json:"valid"`
	Results []struct {
		Errors   []problem `json:"errors"`
		Warnings []problem `json:"warnings"`
	} `json:"results"`
}

type problem struct {
	Level   int    `json:"level"`
	Name    string `json:"name"`
	Message string `json:"message"`
}

// Findings reads one report for each fixture, in the fixtures' order. A run whose output is not the report is a
// check that did not run, never a clean one.
func (Commitlint) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	if err := checkConfig(req.Config); err != nil {
		return wire.FindingsResponse{}, err
	}
	runs := runsOf(req.Have)
	if len(runs) == 0 || len(runs) != len(req.Fixtures) {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "not one run for each message in what was gathered")
	}
	out := []wire.Finding{}
	for i, run := range runs {
		var r report
		ok := run.Exit != nil && (run.Cut == nil || !*run.Cut) && run.Stdout != nil &&
			json.Unmarshal(run.Stdout.Raw(), &r) == nil && r.Valid != nil && len(r.Results) == 1
		// commitlint exits 0 for a valid message and 1 for one with errors.
		if ok {
			ok = (*run.Exit == 0 && *r.Valid) || (*run.Exit == 1 && !*r.Valid && len(r.Results[0].Errors) > 0)
		}
		if !ok {
			return wire.FindingsResponse{Why: said(run, req.Scratch), Findings: []wire.Finding{}}, nil
		}
		for _, p := range slices.Concat(r.Results[0].Errors, r.Results[0].Warnings) {
			out = append(out, wire.Finding{Key: p.Name, Message: p.Message, Path: req.Fixtures[i], Severity: severity(p.Level)})
		}
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

func runsOf(have []wire.Result) []wire.Result {
	runs := []wire.Result{}
	for _, r := range have {
		if r.Kind == wire.KindRun {
			runs = append(runs, r)
		}
	}
	return runs
}

// said is why a run gave no report: its exit and the first line of the tool's own text.
func said(run wire.Result, dir string) string {
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	why := fmt.Sprintf("commitlint exited %d without its report", exit)
	for _, b := range []*wire.Bytes{run.Stderr, run.Stdout} {
		if b == nil {
			continue
		}
		if line, _, _ := strings.Cut(strings.TrimSpace(b.Text()), "\n"); line != "" {
			return why + ": " + scratch.Text(line, dir)
		}
	}
	return why
}
