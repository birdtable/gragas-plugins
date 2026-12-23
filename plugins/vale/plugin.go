package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Vale provides plan, entries, findings and preset. It has no rank: a rule has nothing to order but its severity.
type Vale struct{ plugin.Unsupported }

const (
	program = "vale"
	// presetName is the file the preset op writes, the one the manifest places and its setting names.
	presetName = "shared.vale.ini"
)

func target(t wire.Target) error {
	if t != "prose" {
		return plugin.Unsupportedf("this plugin serves the prose target, not %s", t)
	}
	return nil
}

// wantsReads is whether the entries need the rule files or the vocabularies of StylesPath.
func (s settings) wantsReads() bool {
	if s.styles == "" {
		return false
	}
	for key, c := range s.checks {
		if c.on && !strings.HasPrefix(key, builtin+".") {
			return true
		}
	}
	return s.needsStyles()
}

// Plan is one round. For the config it reads the rule files and vocabularies of StylesPath and has Vale load the
// config, and for a run it runs Vale over the fixtures. --no-global keeps the user's own config out, and
// --minAlertLevel asks for every level, whatever the config says.
func (Vale) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if err := target(req.Target); err != nil {
		return wire.PlanResponse{}, err
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if s.name == "" {
		return wire.PlanResponse{}, plugin.Refusedf("/config", "there is no Vale config, and Vale runs nothing without one")
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	run := &wire.Run{Program: program, Level: wire.LevelIsolated, Argv: []string{"--no-global", "--config", s.name}}
	if req.For == wire.ForConfig {
		run.Argv = append(run.Argv, "ls-config")
		// Vale merges every file of .vale-config, below StylesPath or, with none, below the working folder.
		globs := []string{".vale-config/*"}
		if s.wantsReads() {
			globs = append(globs, "**/*.yml", "**/*.yaml", "config/vocabularies/**/*")
		}
		steps := []wire.Step{}
		for _, g := range globs {
			steps = append(steps, wire.Step{Read: &wire.Read{Glob: path.Join(s.styles, g)}})
		}
		return wire.PlanResponse{Final: true, Steps: append(steps, wire.Step{Run: run})}, nil
	}
	if s.section == "" {
		return wire.PlanResponse{}, plugin.Refusedf("/config/0/data", "the config has no section, so Vale checks no file")
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to check")
	}
	run.Argv = append(run.Argv, "--output=JSON", "--minAlertLevel=suggestion")
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		if err := plugin.RefuseUnsafePath(0, f); err != nil || strings.HasPrefix(f, "-") {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		}
		if !slices.Contains(sections[s.section], path.Ext(f)) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a file the section [%s] checks as text: %s", f, s.section, strings.Join(sections[s.section], ", "))
		}
		run.Argv = append(run.Argv, f)
	}
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
}

// Entries are the rules the config runs or turns off, each keyed Style.Rule: every rule of a BasedOnStyles style,
// and each rule with a line of its own. Vale must have loaded the config, or the entries are unreadable.
func (Vale) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	out, err := entries(req)
	// The contract has no refusal in entries: a config or a style the plugin refuses cannot be read.
	var fault *wire.Error
	if errors.As(err, &fault) && fault.Code == wire.CodeRefused {
		err = plugin.Unreadablef(fault.Path, "%s", fault.Message)
	}
	return out, err
}

func entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if err := target(req.Target); err != nil {
		return wire.EntriesResponse{}, err
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of vale with the config in what was gathered")
	}
	if exit := exitOf(run); exit != 0 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "vale did not load the config: %s", failure(run, exit, req.Scratch))
	}
	files := readFiles(req.Have)
	found, err := rules(s, files)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	out := make([]wire.Entry, 0, len(found))
	for _, key := range slices.Sorted(maps.Keys(found)) {
		e := wire.Entry{Key: key, On: found[key] != ""}
		if e.On {
			e.Severity = severity(found[key])
			if e.Options, err = shown(files, s, key); err != nil {
				return wire.EntriesResponse{}, err
			}
		}
		out = append(out, e)
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// severity is the contract's word for Vale's level: a suggestion is a warning.
func severity(level string) wire.Severity {
	if level == "error" {
		return wire.SeverityError
	}
	return wire.SeverityWarning
}

// alert is one finding of the JSON output: the fields the plugin reads.
type alert struct {
	Check    string `json:"Check"`
	Message  string `json:"Message"`
	Link     string `json:"Link"`
	Severity string `json:"Severity"`
	Line     int    `json:"Line"`
	Span     []int  `json:"Span"`
}

// Findings reads the run's JSON output, a file's name to its alerts: each is keyed by its Check. A run that did not
// exit 0 or 1 with that object did not run, and neither did one that reports a file that is no fixture.
func (Vale) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	run := lastRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	if run.Cut != nil && *run.Cut {
		return notRun("vale's output was cut short, so it is not the whole run")
	}
	exit := exitOf(run)
	var files map[string][]alert
	if (exit != 0 && exit != 1) || run.Stdout == nil || json.Unmarshal(run.Stdout.Data, &files) != nil || files == nil {
		return notRun(failure(run, exit, req.Scratch))
	}
	out := []wire.Finding{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !slices.Contains(req.Fixtures, name) {
			return notRun(fmt.Sprintf("vale reported a finding at %s, which is no fixture", scratch.Text(name, req.Scratch)))
		}
		for _, a := range files[name] {
			if a.Check == "" {
				return notRun("vale reported a finding with no Check")
			}
			f := wire.Finding{Key: a.Check, Message: a.Message, Path: name, Line: max(a.Line, 0), Severity: severity(a.Severity), URL: a.Link}
			if len(a.Span) > 0 {
				f.Column = max(a.Span[0], 0)
			}
			out = append(out, f)
		}
	}
	slices.SortStableFunc(out, func(a, b wire.Finding) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return strings.Compare(a.Key, b.Key)
	})
	if exit == 1 && len(out) == 0 {
		why := "vale exited 1 and its report lists no alert"
		if run.Stderr != nil {
			if line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n"); line != "" {
				why += ": " + scratch.Text(line, req.Scratch)
			}
		}
		return notRun(why)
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

// failure says why a run is not one that finished, with the first lines it printed.
func failure(run *wire.Result, exit int, dir string) string {
	why := fmt.Sprintf("vale exited %d and gave no result", exit)
	// Vale prints an error of its own as a JSON object when the output is JSON.
	var fault struct{ Text string }
	for _, out := range []*wire.Bytes{run.Stderr, run.Stdout} {
		if out == nil {
			continue
		}
		if json.Unmarshal(out.Data, &fault) == nil && fault.Text != "" {
			line, _, _ := strings.Cut(fault.Text, "\n")
			return why + ": " + scratch.Text(line, dir)
		}
	}
	if run.Stderr != nil {
		if line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n"); line != "" {
			why += ": " + scratch.Text(line, dir)
		}
	}
	return why
}

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}

// markGenerated is the mark when the request names none.
const markGenerated = "Generated by gragas from the rulebook. Regenerate it, never change it by hand."

// Preset writes the shared config: the mark in its first line, then a line for each entry under [*.md]. It names no
// BasedOnStyles, so it runs the entries' rules and no other. A style other than Vale's own comes from the styles
// folder beside the file, which the preset does not write.
func (Vale) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	lines := map[string]string{}
	styles := false
	for i, e := range req.Entries {
		at := fmt.Sprintf("/entries/%d", i)
		if e.Target != "prose" {
			continue
		}
		if !ruleKey.MatchString(e.Key) {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%s is no Vale rule: a key is Style.Rule", e.Key)
		}
		if given(e.Value) || given(e.Options) {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "a Vale rule's definition is its style's file, and the preset writes no value or options of %s", e.Key)
		}
		var line string
		switch {
		case e.Off:
			line = "NO"
		case e.Severity != wire.SeverityError && e.Severity != wire.SeverityWarning:
			return wire.PresetResponse{}, plugin.Refusedf(at+"/severity", "Vale's preset writes error or warning, and %s asks %q", e.Key, e.Severity)
		case e.Key == builtin+".Terms" || e.Key == builtin+".Avoid":
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%s runs from a vocabulary, which is the project's and which the preset does not write", e.Key)
		case strings.HasPrefix(e.Key, builtin+".") && e.Key != builtin+".Repetition" && e.Key != builtin+".Spelling":
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%s is no rule of Vale's own", e.Key)
		case e.Trial:
			line = string(wire.SeverityWarning)
		default:
			line = string(e.Severity)
		}
		if prior, ok := lines[e.Key]; ok && prior != line {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "two entries of %s differ, and the preset writes one line", e.Key)
		}
		lines[e.Key] = line
		styles = styles || !strings.HasPrefix(e.Key, builtin+".")
	}
	mark := req.Mark
	if mark == "" {
		mark = markGenerated
	}
	// The mark is a line comment, which a line break would end.
	if strings.ContainsFunc(mark, func(r rune) bool { return r < 0x20 || r == 0x7f || r == 0x2028 || r == 0x2029 }) {
		return wire.PresetResponse{}, plugin.Refusedf("/mark", "the mark is written as a comment on one line, and holds a control character")
	}
	var b strings.Builder
	b.WriteString("# " + mark + "\n")
	if styles {
		b.WriteString("StylesPath = styles\n")
	}
	b.WriteString("\n[*.md]\n")
	for _, key := range slices.Sorted(maps.Keys(lines)) {
		b.WriteString(key + " = " + lines[key] + "\n")
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: presetName, Text: b.String()}}}, nil
}
