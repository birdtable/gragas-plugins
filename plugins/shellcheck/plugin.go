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

// ShellCheck provides plan, entries, findings and preset. It has no rank: a code is on or off.
type ShellCheck struct{ plugin.Unsupported }

const program = "shellcheck"

func argv(s settings, paths ...string) []string {
	return append([]string{"--format=json1", "--rcfile", "{scratch}/" + s.name}, paths...)
}

// Plan is one round:
//
//	config: shellcheck with the config over the null device as a sh script, so the run that loads the config is seen
//	run:    shellcheck with the config over each fixture, named one by one
func (ShellCheck) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	run := &wire.Run{Program: program, Level: wire.LevelIsolated, Place: []wire.File{{Path: editorName, Data: wire.Bytes{Data: []byte(editorText)}}}}
	if s.text != "" {
		run.Place = append(run.Place, wire.File{Path: s.name, Data: wire.Bytes{Data: []byte(s.text)}})
	}
	if req.For == wire.ForConfig {
		run.Argv = argv(s, "--shell=sh", "{null}")
		return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to lint")
	}
	paths := make([]string, len(req.Fixtures))
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		switch {
		case plugin.RefuseUnsafePath(0, f) != nil:
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		case strings.EqualFold(f, s.name):
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is the config the run names", f)
		case strings.EqualFold(path.Base(f), editorName):
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is a file shellcheck reads as config", f)
		}
		paths[i] = "{scratch}/" + f
	}
	run.Argv = argv(s, paths...)
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
}

func entry(key string, on bool, severity wire.Severity) wire.Entry {
	if !on {
		return wire.Entry{Key: key}
	}
	return wire.Entry{Key: key, On: true, Severity: severity}
}

// Entries are every code of ShellCheck, each on or off as the config leaves it, and the one optional check that has no
// code of its own.
func (ShellCheck) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of shellcheck with the config in what was gathered")
	}
	said, why := report(run, req.Scratch)
	if why != "" {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "shellcheck did not load the config: %s", why)
	}
	// The script of this run is the null device, so whatever it reports is about the config.
	if len(said) > 0 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "shellcheck did not take the config: SC%d: %s", said[0].Code, scratch.Text(said[0].Message, req.Scratch))
	}
	out := []wire.Entry{entry(uppercase, s.enables(uppercase), wire.SeverityWarning)}
	for _, c := range defaultCodes {
		out = append(out, entry(c.key(), !s.off(c.n), c.severity))
	}
	for _, o := range optional {
		for _, c := range o.codes {
			out = append(out, entry(c.key(), s.enables(o.name) && !s.off(c.n), c.severity))
		}
	}
	slices.SortFunc(out, func(a, b wire.Entry) int { return strings.Compare(a.Key, b.Key) })
	return wire.EntriesResponse{Entries: out}, nil
}

// comment is one item of ShellCheck's json1 report: the fields the plugin reads. line and column count from 1.
type comment struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Level   string `json:"level"`
	Code    int    `json:"code"`
	Message string `json:"message"`
}

var levels = map[string]wire.Severity{
	"error":   wire.SeverityError,
	"warning": wire.SeverityWarning,
	"info":    wire.SeverityInfo,
	"style":   wire.SeverityInfo,
}

// Findings reads the run's report: each comment on a fixture is a finding keyed by its code. A comment anywhere else
// (the config, which is SC1134) makes the run one that did not run, never a clean one.
func (ShellCheck) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	if _, err := readConfig(req.Config); err != nil {
		return wire.FindingsResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	got, why := report(run, req.Scratch)
	if why != "" {
		return notRun(why)
	}
	dir := strings.TrimRight(strings.ReplaceAll(req.Scratch, `\`, "/"), "/") + "/"
	out := []wire.Finding{}
	for _, c := range got {
		p, in := strings.CutPrefix(strings.ReplaceAll(c.File, `\`, "/"), dir)
		if p = path.Clean(p); !in || !slices.Contains(req.Fixtures, p) {
			return notRun(fmt.Sprintf("shellcheck reported SC%d at %s, which is no fixture, so the run is not of what was placed", c.Code, scratch.Text(c.File, req.Scratch)))
		}
		severity, ok := levels[c.Level]
		if !ok {
			return notRun(fmt.Sprintf("shellcheck reported SC%d at the level %q, which the plugin does not know", c.Code, c.Level))
		}
		out = append(out, wire.Finding{Key: code{n: c.Code}.key(), Message: c.Message, Path: p, Line: c.Line, Column: c.Column, Severity: severity})
	}
	slices.SortFunc(out, compareFindings)
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// compareFindings is the contract's order: path, line, column, key, message.
func compareFindings(a, b wire.Finding) int {
	for _, c := range []int{strings.Compare(a.Path, b.Path), a.Line - b.Line, a.Column - b.Column, strings.Compare(a.Key, b.Key)} {
		if c != 0 {
			return c
		}
	}
	return strings.Compare(a.Message, b.Message)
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

// report reads a run: its comments, or why it is not a lint that finished. ShellCheck exits 0 with no comment and 1
// with some; it exits 2 for a file it cannot read, with a report of the others.
func report(run *wire.Result, dir string) ([]comment, string) {
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	if run.Cut != nil && *run.Cut {
		return nil, "shellcheck's report was cut short, so it is not the whole run"
	}
	var got struct {
		Comments []comment `json:"comments"`
	}
	if run.Stdout != nil && json.Unmarshal([]byte(run.Stdout.Text()), &got) == nil && got.Comments != nil {
		if (exit == 0 && len(got.Comments) == 0) || (exit == 1 && len(got.Comments) > 0) {
			return got.Comments, ""
		}
	}
	why := fmt.Sprintf("shellcheck exited %d and printed no report that goes with it", exit)
	if run.Stderr != nil {
		if line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n"); line != "" {
			why += ": " + scratch.Text(line, dir)
		}
	}
	return nil, why
}

// presetName is the placed preset's name: the engine takes none that starts with a dot, and --rcfile reads any name.
const presetName = "shellcheckrc"

const markGenerated = "Generated by gragas from the rulebook. Regenerate it, never change it by hand."

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}

// Preset writes shellcheckrc: the mark in its first line, then the optional checks the entries need as enable and
// the codes switched off as disable. A default code the entries do not name stays on. A check that raises two codes
// turns both on, so the one the entries do not name is disabled. A config holds no severity, so none is written.
func (ShellCheck) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	on, off := map[string]bool{}, map[string]bool{}
	for i, e := range req.Entries {
		at := fmt.Sprintf("/entries/%d", i)
		switch {
		case given(e.Options) || given(e.Value):
			return wire.PresetResponse{}, plugin.Refusedf(at, "a shellcheck code is on or off, and the plugin writes no value or option of %s", e.Key)
		case !known(e.Key):
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%q is no code of shellcheck 0.12.0", e.Key)
		case e.Off:
			off[e.Key] = true
		default:
			on[e.Key] = true
		}
	}
	mark := req.Mark
	if mark == "" {
		mark = markGenerated
	}
	// The mark is a comment, which a line break ends.
	for _, r := range mark {
		if (r < 0x20 && r != '\t') || r == 0x7f {
			return wire.PresetResponse{}, plugin.Refusedf("/mark", "the mark is written as a comment on one line, and holds the control character %U", r)
		}
	}
	var enabled []string
	if on[uppercase] {
		enabled = append(enabled, uppercase)
	}
	for _, o := range optional {
		if !slices.ContainsFunc(o.codes, func(c code) bool { return on[c.key()] }) {
			continue
		}
		enabled = append(enabled, o.name)
		for _, c := range o.codes {
			if !on[c.key()] {
				off[c.key()] = true
			}
		}
	}
	// uppercase switched off is its absence from enable: no code of its own to disable.
	delete(off, uppercase)
	text := "# " + mark + "\n"
	for _, list := range []struct {
		key   string
		names []string
	}{{"enable", enabled}, {"disable", keys(off)}} {
		if len(list.names) > 0 {
			slices.Sort(list.names)
			text += list.key + "=" + strings.Join(list.names, ",") + "\n"
		}
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: presetName, Text: text}}}, nil
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// known is whether key is an entry.
func known(key string) bool {
	if key == uppercase || slices.ContainsFunc(defaultCodes, func(c code) bool { return c.key() == key }) {
		return true
	}
	for _, o := range optional {
		if slices.ContainsFunc(o.codes, func(c code) bool { return c.key() == key }) {
			return true
		}
	}
	return false
}
