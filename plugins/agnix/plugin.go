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

// Agnix provides plan, entries, findings and preset. It has no rank: a rule has nothing to order but its severity.
type Agnix struct{ plugin.Unsupported }

const (
	program = "agnix"
	// presetName is the file the preset op writes, the one the manifest places and its setting names.
	presetName = "shared.agnix.toml"
	// emptyName is the config a run of a project with none places and names, so that agnix finds no other.
	emptyName = "gragas.agnix.toml"
	// readBeside is the one file of a pair's folder that agnix reads for a rule and checks none of: CC-MEM-004
	// reads the package.json of a CLAUDE.md's folder. named says which one stands in the run unnamed.
	readBeside = "package.json"
)

func target(t wire.Target) error {
	if t != "prose" {
		return plugin.Unsupportedf("this plugin serves the prose target, not %s", t)
	}
	return nil
}

// Plan is one run. For the config it has agnix load the config and check the config file itself, which is no file
// its rules read, and for a run it checks the fixtures.
func (Agnix) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if err := target(req.Target); err != nil {
		return wire.PlanResponse{}, err
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	run := &wire.Run{Program: program, Level: wire.LevelIsolated, Argv: []string{}}
	if s.name != "" {
		run.Argv = append(run.Argv, "--config", s.name)
	}
	done := wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}
	if req.For == wire.ForConfig {
		if s.name == "" {
			run.Argv = []string{"--version"}
		} else {
			run.Argv = append(run.Argv, "--format", "json", s.name)
		}
		return done, nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to check")
	}
	if s.name == "" {
		run.Argv = append(run.Argv, "--config", emptyName)
		run.Place = []wire.File{{Path: emptyName, Data: wire.Bytes{Data: []byte{}}}}
	}
	run.Argv = append(run.Argv, "--format", "json")
	for i, f := range req.Fixtures {
		if err := plugin.RefuseUnsafePath(0, f); err != nil || strings.HasPrefix(f, "-") {
			return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/body/fixtures/%d", i), "the fixture %q is not a plain relative path inside the project", f)
		}
		if strings.EqualFold(f, emptyName) {
			return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/body/fixtures/%d", i), "the fixture %q has the name of the plugin's config file", f)
		}
	}
	run.Argv = append(run.Argv, named(req.Fixtures)...)
	return done, nil
}

// named is the fixtures a run names to agnix, which are the files it checks: all but a package.json that agnix
// reads for one of them. That is the one in the folder of a CLAUDE.md or CLAUDE.local.md, or above its .claude
// folder. Any other is named, agnix skips it, and the run did not run.
func named(fixtures []string) []string {
	read := map[string]bool{}
	for _, f := range fixtures {
		if base := path.Base(f); base != "CLAUDE.md" && base != "CLAUDE.local.md" {
			continue
		}
		dir := path.Dir(f)
		if path.Base(dir) == ".claude" {
			dir = path.Dir(dir)
		}
		read[path.Join(dir, readBeside)] = true
	}
	return slices.DeleteFunc(slices.Clone(fixtures), func(f string) bool { return read[f] })
}

// Entries are every rule of the release, each keyed by its id, as the config leaves it: all on unless a category or
// disabled_rules turns one off. A rule that needs a walked folder reads off. agnix must have loaded the config, or the entries are unreadable.
func (Agnix) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if err := target(req.Target); err != nil {
		return wire.EntriesResponse{}, err
	}
	s, err := readConfig(req.Config)
	// The contract has no refusal in entries: a config the plugin refuses cannot be read.
	var fault *wire.Error
	if errors.As(err, &fault) && fault.Code == wire.CodeRefused {
		return wire.EntriesResponse{}, plugin.Unreadablef(fault.Path, "%s", fault.Message)
	}
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of agnix with the config in what was gathered")
	}
	if exit := exitOf(run); exit != 0 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "agnix did not load the config: %s", failure(run, exit, req.Scratch))
	}
	out := make([]wire.Entry, 0, len(rules))
	for _, id := range slices.Sorted(maps.Keys(rules)) {
		e := wire.Entry{Key: id, On: s.enabled(id) && !wholeFolder[id]}
		if e.On {
			level := s.severity[id]
			if level == "" {
				level = rules[id].level
			}
			e.Severity = severity(level)
		}
		out = append(out, e)
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// severity is the contract's word for agnix's level: info is a warning.
func severity(level string) wire.Severity {
	if strings.EqualFold(level, "error") {
		return wire.SeverityError
	}
	return wire.SeverityWarning
}

// report is the JSON output: the fields the plugin reads.
type report struct {
	FilesChecked *int `json:"files_checked"`
	Diagnostics  []struct {
		Level   string `json:"level"`
		Rule    string `json:"rule"`
		File    string `json:"file"`
		Line    int    `json:"line"`
		Column  int    `json:"column"`
		Message string `json:"message"`
	} `json:"diagnostics"`
}

// Findings reads the run's JSON output: each diagnostic is keyed by its rule id. A run did not run where agnix did
// not exit 0 or 1 with a report, where it did not check every fixture (it skips a file it does not know by name), or
// where it reports something that is no rule of the release, as it does for a file it cannot read.
func (Agnix) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	run := lastRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	if run.Cut != nil && *run.Cut {
		return notRun("agnix's output was cut short, so it is not the whole run")
	}
	exit := exitOf(run)
	var r report
	if (exit != 0 && exit != 1) || run.Stdout == nil || json.Unmarshal(run.Stdout.Data, &r) != nil || r.FilesChecked == nil {
		return notRun(failure(run, exit, req.Scratch))
	}
	files := len(named(req.Fixtures))
	if *r.FilesChecked > files {
		return notRun(fmt.Sprintf("agnix checked %d files for %d named: it read a file it was not given", *r.FilesChecked, files))
	}
	if *r.FilesChecked < files {
		return notRun(fmt.Sprintf("agnix checked %d of %d files: it skips a file it does not know by name", *r.FilesChecked, files))
	}
	out := []wire.Finding{}
	for _, d := range r.Diagnostics {
		if _, known := rules[d.Rule]; !known {
			return notRun(fmt.Sprintf("agnix reported %s, which is no rule: %s", scratch.Text(d.Rule, req.Scratch), scratch.Text(d.Message, req.Scratch)))
		}
		if d.File != "" && !slices.Contains(req.Fixtures, d.File) {
			return notRun(fmt.Sprintf("agnix reported a finding at %s, which is no fixture", scratch.Text(d.File, req.Scratch)))
		}
		f := wire.Finding{Key: d.Rule, Message: scratch.Text(d.Message, req.Scratch), Path: d.File, Severity: severity(d.Level)}
		if d.File != "" {
			f.Line, f.Column = max(d.Line, 0), max(d.Column, 0)
		}
		out = append(out, f)
	}
	slices.SortStableFunc(out, func(a, b wire.Finding) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		if a.Column != b.Column {
			return a.Column - b.Column
		}
		if c := strings.Compare(a.Key, b.Key); c != 0 {
			return c
		}
		return strings.Compare(a.Message, b.Message)
	})
	if exit == 1 && len(out) == 0 {
		why := "agnix exited 1 and its report lists no diagnostic"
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

// failure says why a run is not one that finished, with the first line it printed.
func failure(run *wire.Result, exit int, dir string) string {
	why := fmt.Sprintf("agnix exited %d and gave no report", exit)
	for _, out := range []*wire.Bytes{run.Stderr, run.Stdout} {
		if line, _, _ := strings.Cut(strings.TrimSpace(out.Text()), "\n"); line != "" {
			return why + ": " + scratch.Text(line, dir)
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

// Preset writes the shared config: the mark in its first line, then the rules that are off and a level for each of
// the others. agnix has every rule on by default, so a rule with no entry is turned off too.
func (Agnix) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	lines := map[string]string{} // id to level, "" for off
	for i, e := range req.Entries {
		at := fmt.Sprintf("/entries/%d", i)
		if err := target(e.Target); err != nil {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/target", "agnix checks prose alone, and %s is an entry of the %s target", e.Key, e.Target)
		}
		if _, known := rules[e.Key]; !known {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%s is no rule of agnix 0.62.0", e.Key)
		}
		if wholeFolder[e.Key] && !e.Off {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "agnix runs %s only when it walks a folder, and this run names files, so it cannot be turned on", e.Key)
		}
		if given(e.Value) || given(e.Options) {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "an agnix rule takes no value or options, and %s has some", e.Key)
		}
		var line string
		switch {
		case e.Off:
		case e.Severity != wire.SeverityError && e.Severity != wire.SeverityWarning:
			return wire.PresetResponse{}, plugin.Refusedf(at+"/severity", "agnix's preset writes error or warning, and %s asks %q", e.Key, e.Severity)
		case e.Trial || e.Severity == wire.SeverityWarning:
			line = "Warning"
		default:
			line = "Error"
		}
		if prior, ok := lines[e.Key]; ok && prior != line {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "two entries of %s differ, and the preset writes one line", e.Key)
		}
		lines[e.Key] = line
	}
	mark := req.Mark
	if mark == "" {
		mark = markGenerated
	}
	// The mark is a line comment, which a line break would end.
	if strings.ContainsFunc(mark, func(r rune) bool { return r < 0x20 || r == 0x7f || r == 0x2028 || r == 0x2029 }) {
		return wire.PresetResponse{}, plugin.Refusedf("/mark", "the mark is written as a comment on one line, and holds a control character")
	}
	var off, levels []string
	for _, id := range slices.Sorted(maps.Keys(rules)) {
		if lines[id] == "" {
			off = append(off, `"`+id+`"`)
		} else {
			levels = append(levels, `"`+id+`" = "`+lines[id]+`"`+"\n")
		}
	}
	text := "# " + mark + "\n\n[rules]\ndisabled_rules = [" + strings.Join(off, ", ") + "]\n"
	if len(levels) > 0 {
		text += "\n[rules.severity]\n" + strings.Join(levels, "")
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: presetName, Text: text}}}, nil
}
