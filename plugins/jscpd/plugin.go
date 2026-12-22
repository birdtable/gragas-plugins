package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/sarif"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Jscpd provides plan, entries, findings and preset.
type Jscpd struct{ plugin.Unsupported }

const (
	program = "jscpd"
	// entryKey is the one rule jscpd has, as its SARIF report names it.
	entryKey = "jscpd/duplicate-code"
	// emptyName is the config a run places and names when the request has none or two, so that jscpd reads no other,
	// package.json's included.
	emptyName = "gragas.jscpd.json"
	// presetName is the file the preset op writes, the one the manifest places and its setting names.
	presetName = "shared.jscpd.json"
	reportDir  = "gragas-report"
	reportPath = reportDir + "/jscpd.sarif"
	// maxSize is over any source file: jscpd leaves a file past its own limit of 1 MiB out without a word.
	maxSize = "1gb"
)

// Plan is:
//
//	config: jscpd prints the config it merged and checks no file, so a config it will not load is told apart
//	run:    jscpd over the fixtures, with its SARIF report in a file, then the counting runs, in as many rounds as
//	        they need
func (Jscpd) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if req.For == wire.ForConfig && req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	run := &wire.Run{Program: program, Level: wire.LevelIsolated, Argv: []string{"--config", s.name}}
	if s.name == "" {
		placed, err := json.Marshal(s.options)
		if err != nil {
			return wire.PlanResponse{}, plugin.Refusedf("/config", "the settings are not JSON")
		}
		run.Argv[1] = emptyName
		run.Place = []wire.File{{Path: emptyName, Data: wire.Bytes{Data: placed}}}
	}
	if req.For == wire.ForConfig {
		run.Argv = append(run.Argv, "--debug")
		return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to check")
	}
	run.Argv = append(run.Argv, "--no-gitignore", "--no-tips", "--silent", "--reporters", "sarif",
		"--output", reportDir, "--report-name", "jscpd",
		"--max-size", maxSize, "--")
	run.Collect = []string{reportPath}
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		if err := plugin.RefuseUnsafePath(0, f); err != nil {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		}
		if strings.ContainsAny(f, "*?[{") {
			return wire.PlanResponse{}, plugin.Refusedf(at, "jscpd would read the fixture %q as a pattern, not as one file", f)
		}
		if strings.EqualFold(f, emptyName) || strings.EqualFold(f, s.name) || strings.EqualFold(f, reportPath) ||
			strings.HasPrefix(strings.ToLower(f), "gragas-count-") {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q has the name of a file of the run", f)
		}
		run.Argv = append(run.Argv, f)
	}
	steps := []wire.Step{{Run: run}}
	for i, files := range counted(s, req.Fixtures) {
		steps = append(steps, wire.Step{Run: countRun(i, run.Argv[1], files)})
	}
	if len(steps) > rounds*roundSteps {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "jscpd counts each markdown or component file in a run of its own, and %d runs are more than one check holds, which is %d", len(steps), rounds*roundSteps)
	}
	from := req.Round * roundSteps
	if from >= len(steps) {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round %d", req.Round, (len(steps)-1)/roundSteps)
	}
	to := min(from+roundSteps, len(steps))
	return wire.PlanResponse{Final: to == len(steps), Steps: steps[from:to]}, nil
}

// Entries is the one rule, with the settings that shape what counts as a clone. The config round's run must have
// loaded the config, or the entries are unreadable.
func (Jscpd) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of jscpd with the config in what was gathered")
	}
	if exit := exitOf(run); exit != 0 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "jscpd did not load the config: %s", failure(run, exit, req.Scratch))
	}
	e := wire.Entry{Key: entryKey, On: true, Severity: wire.SeverityError}
	if len(s.options) > 0 {
		if e.Options, err = json.Marshal(s.options); err != nil {
			return wire.EntriesResponse{}, plugin.Refusedf("/config", "the settings are not JSON")
		}
	}
	return wire.EntriesResponse{Entries: []wire.Entry{e}}, nil
}

// Findings reads the check's SARIF report: each clone is a finding at its first place. A check that did not exit 0 with
// a report did not run, neither did one that reports a file that is no fixture, and neither did one whose counting runs
// do not show that every file was read.
func (Jscpd) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	var runs []wire.Result
	for _, r := range req.Have {
		if r.Kind == wire.KindRun {
			runs = append(runs, r)
		}
	}
	if len(runs) == 0 {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	run := &runs[0]
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	if run.Cut != nil && *run.Cut {
		return notRun("jscpd's output was cut short, so it is not the whole run")
	}
	exit := exitOf(run)
	i := slices.IndexFunc(run.Files, func(f wire.File) bool { return f.Path == reportPath })
	if exit != 0 || i < 0 {
		return notRun(failure(run, exit, req.Scratch))
	}
	log, err := sarif.Parse(anchored(run.Files[i].Data.Data, req.Scratch))
	if err != nil {
		return notRun("jscpd's report is not SARIF")
	}
	out, err := log.Findings(req.Scratch)
	if err != nil {
		return notRun("jscpd's report does not read as findings")
	}
	for i := range out {
		if out[i].Key != entryKey {
			return notRun("jscpd reported a rule the plugin does not know")
		}
		if !slices.Contains(req.Fixtures, out[i].Path) {
			return notRun(fmt.Sprintf("jscpd reported a finding at %s, which is no fixture", scratch.Text(out[i].Path, req.Scratch)))
		}
		out[i].Severity = wire.SeverityError
	}
	if why := unreadFiles(s, req.Fixtures, runs[1:], req.Scratch); why != "" {
		return notRun(why)
	}
	if out == nil {
		out = []wire.Finding{}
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

func exitOf(run *wire.Result) int {
	if run.Exit == nil {
		return -1
	}
	return *run.Exit
}

// failure says why a run is not one that finished, with a line it printed on stderr: the first of the launcher's,
// which names the package it could not run, else the last, where jscpd puts its error.
func failure(run *wire.Result, exit int, dir string) string {
	why := fmt.Sprintf("jscpd exited %d and gave no whole report", exit)
	lines := strings.Split(strings.TrimSpace(run.Stderr.Text()), "\n")
	line := lines[len(lines)-1]
	if i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "jscpd: ") }); i >= 0 {
		line = lines[i]
	}
	if line != "" {
		why += ": " + scratch.Text(line, dir)
	}
	return why
}

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}

// Preset writes the shared config: the settings of the one rule. It carries no mark, since jscpd reads plain JSON and
// warns about a key it does not know.
func (Jscpd) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	keys := map[string]any{}
	for i, e := range req.Entries {
		at := fmt.Sprintf("/entries/%d", i)
		if e.Key != entryKey {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%s is no key of jscpd: the one key is %s", e.Key, entryKey)
		}
		if i > 0 {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%s is given twice", entryKey)
		}
		if e.Off {
			return wire.PresetResponse{}, plugin.Refusedf(at, "jscpd has no setting that turns its clone check off")
		}
		if e.Severity != wire.SeverityError {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/severity", "a clone is reported as an error, and %s asks %q", e.Key, e.Severity)
		}
		if given(e.Value) {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "%s takes no value: its settings are its options", e.Key)
		}
		if !given(e.Options) {
			continue
		}
		options, ok := object(e.Options)
		if !ok {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/options", "the options of %s are not a mapping", e.Key)
		}
		for k, v := range options {
			if !slices.Contains(optionKeys, k) {
				return wire.PresetResponse{}, plugin.Refusedf(at+"/options", "%s is no setting the preset writes, which are %s", k, strings.Join(optionKeys, ", "))
			}
			keys[k] = v
		}
	}
	b, err := json.MarshalIndent(keys, "", "  ")
	if err != nil {
		return wire.PresetResponse{}, plugin.Bugf("the preset does not marshal: %v", err)
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: presetName, Text: string(b) + "\n"}}}, nil
}
