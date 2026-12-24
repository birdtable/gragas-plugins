package main

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Gitleaks provides plan, entries, findings and preset. It has no rank (a rule's value is a regex, which no order
// ranks).
type Gitleaks struct{ plugin.Unsupported }

const program = "gitleaks"

// argv is the run, but for what it scans: the config named by path, no banner, no colour, every match redacted, the
// report as JSON on stdout, and exit 0 for a scan that found leaks, so that any other exit is gitleaks failing. Every
// line with an allow comment is reported, and the plugin says which are waived (waive.go). The log is at debug level,
// which is where gitleaks says it skipped a file (unread.go); it is never handed on.
func argv(s settings, target string) []string {
	return []string{"dir", "--no-banner", "--no-color", "--redact", "--ignore-gitleaks-allow", "--report-format", "json",
		"--report-path", "-", "--exit-code", "0", "--log-level", "debug", "--config", "{scratch}/" + s.name, target}
}

// Plan is one round for the config and two for a run:
//
//	config: gitleaks with the config over the null device, so a config the tool will not load is told apart
//	run:    gitleaks with the config over the scratch folder, which holds the fixtures
//	        then, for the fixtures the report names, gitleaks's version with those files collected, so that the line each
//	        finding starts on can be read (waive.go). A file no step hands back waives nothing, and a file over 1 MiB,
//	        or more than 8 MiB in one run, ends the run in an error.
func (Gitleaks) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if req.Round == 1 && req.For == wire.ForRun {
		return linesPlan(req.Gathered, req.Fixtures), nil
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done before it", req.Round)
	}
	run := &wire.Run{Program: program, Level: wire.LevelIsolated}
	if s.text != "" {
		run.Place = []wire.File{{Path: s.name, Data: wire.Bytes{Data: []byte(s.text)}}}
	}
	if req.For == wire.ForConfig {
		run.Argv = argv(s, "{null}")
		return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to scan")
	}
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		if err := plugin.RefuseUnsafePath(0, f); err != nil {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		}
		if strings.EqualFold(path.Base(f), ignoreName) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is gitleaks's ignore file, which the run would read and the plugin serves none of", f)
		}
		// In any case: on a file system that folds case, the fixture and the config would be one file.
		if strings.EqualFold(f, s.name) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is the config the run names", f)
		}
		if s.base != "" && strings.EqualFold(f, s.base) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is the file the config extends", f)
		}
	}
	run.Argv = argv(s, "{scratch}")
	return wire.PlanResponse{Steps: []wire.Step{{Run: run}}}, nil
}

// The most files one run collects, and the most steps one round holds: the contract's.
const (
	perRun   = 16
	maxSteps = 16
)

// linesPlan is the second round of a run: it collects the fixtures the scan's report names. A scan that did not finish,
// or found nothing in a fixture, needs no step. Files past what one round collects are left, and their findings stand.
func linesPlan(g wire.Gathered, fixtures []string) wire.PlanResponse {
	done := wire.PlanResponse{Final: true, Steps: []wire.Step{}}
	scan := scanRun(g.Have)
	if scan == nil {
		return done
	}
	leaks, _ := report(scan, g.Scratch)
	var files []string
	for _, l := range leaks {
		if p, in := inScratch(l.File, g.Scratch); in && slices.Contains(fixtures, p) {
			files = append(files, p)
		}
	}
	slices.Sort(files)
	files = slices.Compact(files)
	for chunk := range slices.Chunk(files[:min(len(files), perRun*maxSteps)], perRun) {
		done.Steps = append(done.Steps, wire.Step{Run: &wire.Run{Program: program, Argv: []string{"version"}, Collect: chunk, Level: wire.LevelIsolated}})
	}
	return done
}

// Entries are the rules the config gives gitleaks: the default rules of the tool's release (defaults.go) but those
// disabledRules names, and its own [[rules]]. A rule with skipReport is off: it never reports. Every rule that reports is
// an error, since gitleaks has no levels: a leak fails the scan. The config round's run must have loaded the config, or the
// entries are unreadable.
func (Gitleaks) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of gitleaks with the config in what was gathered")
	}
	if _, why := report(run, req.Scratch); why != "" {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "gitleaks did not load the config: %s", why)
	}
	on := map[string]bool{}
	for _, id := range defaultRules() {
		on[id] = !s.disabled[id]
	}
	for _, r := range s.rules {
		on[r.id] = !r.skip
	}
	on[defaultSetKey] = len(s.disabled) == 0
	out := make([]wire.Entry, 0, len(on))
	for id, isOn := range on {
		e := wire.Entry{Key: id, On: isOn}
		if isOn {
			e.Severity = wire.SeverityError
		}
		out = append(out, e)
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// leak is one finding of gitleaks's JSON report: the fields the plugin reads. Match and Secret are not among them, so
// the text a rule matched never reaches an answer, whatever --redact did.
type leak struct {
	RuleID      string `json:"RuleID"`
	Description string `json:"Description"`
	File        string `json:"File"`
	StartLine   int    `json:"StartLine"`
	StartColumn int    `json:"StartColumn"`
}

// Findings reads the run's report: each leak in a fixture is an error keyed by its rule's id, at its line and column,
// with the rule's description for its message, unless the line it starts on is waived. A run that left a fixture
// unread did not run, and its why says the leaks it found and then each such file. A leak in the config, which sits in the folder scanned, is not one. A
// leak anywhere else is not dropped: the run did not scan what the plan placed, so it did not run, and a leak is
// never read as clean. A run that did not exit 0 with a JSON list on stdout did not run.
func (Gitleaks) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	run := scanRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	leaks, why := report(run, req.Scratch)
	if why != "" {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	out := []wire.Finding{}
	for _, l := range leaks {
		p, in := inScratch(l.File, req.Scratch)
		switch {
		case in && (p == s.name || (s.base != "" && p == s.base)):
			continue
		case !in || !slices.ContainsFunc(req.Fixtures, func(f string) bool { return p == f || strings.HasPrefix(p, f+"/") }):
			return wire.FindingsResponse{Ran: false, Why: fmt.Sprintf("gitleaks reported a leak at %s, which is neither a fixture nor the config, so the scan is not of what was placed", scratch.Text(l.File, req.Scratch)), Findings: []wire.Finding{}}, nil
		}
		if waived(collected(req.Have), p, l.StartLine) {
			continue
		}
		msg := l.Description
		if msg == "" {
			msg = "gitleaks rule " + l.RuleID + " matched"
		}
		out = append(out, wire.Finding{Key: l.RuleID, Message: msg, Path: p, Line: max(l.StartLine, 0), Column: max(l.StartColumn, 0), Severity: wire.SeverityError})
	}
	if files := unread(run, req.Fixtures, req.Scratch, s.name, s.base); len(files) > 0 {
		return wire.FindingsResponse{Ran: false, Why: notChecked(out, files), Findings: []wire.Finding{}}, nil
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// inScratch is a reported path relative to the scratch folder, slash-separated, and whether it is inside it. Both are
// compared with every backslash read as a slash: gragas names the scratch folder in the system's own form, and
// gitleaks reports a path with filepath.ToSlash, so on Windows the two differ only in their separators.
func inScratch(file, dir string) (string, bool) {
	f := strings.ReplaceAll(file, `\`, "/")
	d := strings.TrimRight(strings.ReplaceAll(dir, `\`, "/"), "/")
	if d == "" {
		return f, false
	}
	rest, ok := strings.CutPrefix(f, d+"/")
	if !ok || rest == "" {
		return f, false
	}
	if rest = path.Clean(rest); rest == ".." || strings.HasPrefix(rest, "../") {
		return f, false
	}
	return rest, true
}

// scanRun is the run that scanned, the first round's, nil when there is none.
func scanRun(have []wire.Result) *wire.Result {
	for i := range have {
		if have[i].Kind == wire.KindRun && have[i].Round == 0 {
			return &have[i]
		}
	}
	return nil
}

// collected is the files the runs handed back.
func collected(have []wire.Result) []wire.File {
	var files []wire.File
	for _, r := range have {
		files = append(files, r.Files...)
	}
	return files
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

// report reads a run: its leaks, or why it is not a scan that finished. A scan that finished exits 0 (--exit-code 0)
// with its whole report, a JSON list, on stdout; gitleaks exits 1 for a config it cannot load and 2 for a regex that
// does not compile.
func report(run *wire.Result, dir string) ([]leak, string) {
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	var leaks []leak
	switch {
	case run.Cut != nil && *run.Cut:
		return nil, "gitleaks's report was cut short, so it is not the whole scan"
	case exit == 0 && run.Stdout != nil && json.Unmarshal([]byte(run.Stdout.Text()), &leaks) == nil && leaks != nil:
		return leaks, ""
	}
	// Nothing of stderr: a line of it may quote the config or a file.
	return nil, fmt.Sprintf("gitleaks exited %d and printed no report", exit)
}

// colour is a terminal colour code: gitleaks's fatal line carries them even with --no-color.
var colour = regexp.MustCompile("\x1b\\[[0-9;]*m")

// presetName is the file the preset op writes, the one the manifest places and its setting names.
const presetName = "gitleaks.toml"

// presetText is the preset's body: gitleaks's default rules, with any entry switched off listed in disabledRules.
func presetText(entries []wire.PresetEntry) string {
	var off []string
	for _, e := range entries {
		if e.Off {
			off = append(off, e.Key)
		}
	}
	slices.Sort(off)
	text := "[extend]\nuseDefault = true\n"
	if len(off) > 0 {
		text += "disabledRules = [" + strings.Join(quoted(off), ", ") + "]\n"
	}
	return text
}

func quoted(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		b, _ := json.Marshal(id)
		out[i] = string(b)
	}
	return out
}

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}

// markGenerated is the mark when the request names none.
const markGenerated = "Generated by gragas from the rulebook. Regenerate it, never change it by hand."

// Preset writes gitleaks.toml: the mark in its first line, then [extend] useDefault = true, so the placed file reads the
// release's default rules. Its note states the working folder (cwdLine).
func (Gitleaks) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	for i, e := range req.Entries {
		if e.Target != "source" {
			return wire.PresetResponse{}, plugin.Refusedf(fmt.Sprintf("/entries/%d/target", i), "gitleaks checks source alone, and %s is an entry of the %s target", e.Key, e.Target)
		}
		if e.Key == defaultSetKey && e.Off {
			return wire.PresetResponse{}, plugin.Refusedf(fmt.Sprintf("/entries/%d", i), "%s is no rule of gitleaks, so there is nothing to switch off: switch off a rule by its own id", e.Key)
		}
		if given(e.Options) {
			return wire.PresetResponse{}, plugin.Refusedf(fmt.Sprintf("/entries/%d/options", i), "gitleaks has no options for a rule, and the plugin writes none of %s", e.Key)
		}
		if given(e.Value) {
			return wire.PresetResponse{}, plugin.Refusedf(fmt.Sprintf("/entries/%d/value", i), "a gitleaks rule's value is its own regex in the project's config, and the plugin writes none of %s", e.Key)
		}
	}
	mark := req.Mark
	if mark == "" {
		mark = markGenerated
	}
	// The mark is written as a TOML comment, which a line break ends: whatever follows it would be read as TOML. TOML
	// allows no control character but the tab in a comment either, so a mark holding one is refused.
	for _, r := range mark {
		if (r < 0x20 && r != '\t') || r == 0x7f {
			return wire.PresetResponse{}, plugin.Refusedf("/mark", "the mark is written as a comment on one line, and holds the control character %U", r)
		}
	}
	return wire.PresetResponse{
		Files: []wire.PresetFile{{Path: presetName, Text: "# " + mark + "\n" + presetText(req.Entries)}},
		Notes: []string{cwdLine},
	}, nil
}
