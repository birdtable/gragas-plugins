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

// Spectral provides plan, entries, findings and preset. It has no rank.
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
			if e.Value, err = value(r.value); err != nil {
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
		if v.Code == unrecognized && (isPreset(req.Config) || !readsAny(s.rules)) {
			return notRun(fmt.Sprintf("spectral knows no format of %s, so no rule judged it", p))
		}
		out = append(out, wire.Finding{Key: v.Code, Message: v.Message, Path: p, Line: v.Range.Start.Line + 1, Column: v.Range.Start.Character + 1, Severity: wireSeverity(v.Severity)})
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// isPreset is whether the ruleset is one of the shape Preset writes: its name, a comment line, then JSON that
// extends spectral:oas with every rule off. A project's own of that shape is judged as strictly.
func isPreset(config []wire.Config) bool {
	if len(config) != 1 || config[0].Path != presetName || config[0].Data == nil {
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

const presetName = "spectral.yaml"

const markGenerated = "Generated by gragas from the rulebook. Regenerate it, never change it by hand."

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}

var severityNames = map[wire.Severity]string{wire.SeverityError: "error", wire.SeverityWarning: "warn", wire.SeverityInfo: "info"}

// Preset writes spectral.yaml: the mark in its first line, then a ruleset that extends spectral:oas with every rule off,
// names each entry's severity (which turns the rule on) or switches it off, and declares each entry that is no rule of
// spectral:oas by the definition in its value. A rule the entries do not name stays off. The body is JSON, which is YAML.
func (Spectral) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	rules, seen := map[string]any{}, map[string]bool{}
	for i, e := range req.Entries {
		at := fmt.Sprintf("/entries/%d", i)
		if seen[e.Key] {
			return wire.PresetResponse{}, plugin.Refusedf(at, "%s has two entries, and a ruleset holds one of a rule", e.Key)
		}
		seen[e.Key] = true
		_, builtIn := oasRules[e.Key]
		_, reported := always[e.Key]
		severity, ok := severityNames[e.Severity]
		switch {
		case given(e.Options):
			return wire.PresetResponse{}, plugin.Refusedf(at, "a spectral rule has no options apart from its definition, and %s holds some", e.Key)
		case !e.Off && !ok:
			return wire.PresetResponse{}, plugin.Refusedf(at+"/severity", "%s is on with no severity spectral has", e.Key)
		case reported:
			if e.Off || given(e.Value) || wireSeverity(always[e.Key]) != e.Severity {
				return wire.PresetResponse{}, plugin.Refusedf(at, "spectral reports %s of its own, at its own severity, and the preset's ruleset cannot set it", e.Key)
			}
		case builtIn:
			if given(e.Value) {
				return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "%s is a rule of %s, which the plugin does not redefine", e.Key, oas)
			}
			if e.Off {
				severity = "off"
			}
			rules[e.Key] = severity
		case e.Off:
			// A rule no ruleset declares is off already, and spectral refuses one that only switches it off.
		default:
			var def map[string]any
			if json.Unmarshal([]byte(e.Value), &def) != nil || def["given"] == nil || def["then"] == nil {
				return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "%q is no rule of %s, so its value is its definition, with given and then", e.Key, oas)
			}
			if err := keys(def); err != nil {
				return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "the definition of %s: %v", e.Key, err)
			}
			if err := coreOnly(def["then"]); err != nil {
				return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "the definition of %s %v", e.Key, err)
			}
			givens, list := def["given"].([]any)
			if !list {
				givens = []any{def["given"]}
			}
			for _, g := range givens {
				if s, _ := g.(string); strings.HasPrefix(s, "#") {
					return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "the definition of %s is given %s, an alias the preset does not write", e.Key, s)
				}
			}
			for _, k := range []string{"severity", "recommended"} {
				if _, ok := def[k]; ok {
					return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "the definition of %s holds %s, which the entry itself says", e.Key, k)
				}
			}
			def["severity"] = severity
			rules[e.Key] = def
		}
	}
	mark := req.Mark
	if mark == "" {
		mark = markGenerated
	}
	// The mark is a YAML comment, which a line break ends.
	for _, r := range mark {
		if (r < 0x20 && r != '\t') || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029 {
			return wire.PresetResponse{}, plugin.Refusedf("/mark", "the mark is written as a comment on one line, and holds the control character %U", r)
		}
	}
	body, err := json.MarshalIndent(map[string]any{"extends": []any{[]string{oas, "off"}}, "rules": rules}, "", "  ")
	if err != nil {
		return wire.PresetResponse{}, plugin.Bugf("the ruleset is no JSON: %v", err)
	}
	// What is written is read back as a project's ruleset would be: an entry's own key, or a number that was rounded on
	// the way, can make a text the plugin would refuse.
	text := "# " + mark + "\n" + string(body) + "\n"
	if _, err := parse(text); err != nil {
		return wire.PresetResponse{}, plugin.Refusedf("/entries", "the ruleset as written does not read back: %v", err)
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: presetName, Text: text}}}, nil
}
