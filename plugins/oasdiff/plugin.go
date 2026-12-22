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

// Oasdiff provides plan, entries, findings and preset. It has no rank.
type Oasdiff struct{ plugin.Unsupported }

const (
	program    = "oasdiff"
	target     = "api-spec"
	presetName = "oasdiff-severity-levels.txt"

	// The files the plugin places. The run always names its config, so oasdiff never looks one up.
	baseName     = "oasdiff-base.yaml"
	revisionName = "oasdiff-revision.yaml"
	neutralName  = "oasdiff-plugin.yaml"

	// globMeta are the characters a read reads as a pattern, so a fixture holding one is refused.
	globMeta = "*?[]{}"
	// probe is the description both sides are when the run only shows that the config loads.
	probe = "openapi: 3.0.3\ninfo: {title: probe, version: \"1\"}\npaths: {}\n"
)

func file(name, text string) wire.File {
	return wire.File{Path: name, Data: wire.Bytes{Data: []byte(text)}}
}

// run is the comparison of base and revision under s.
func run(s settings, base, revision string) wire.Step {
	r := &wire.Run{
		Program: program,
		Level:   wire.LevelIsolated,
		Argv: []string{
			"breaking", "{scratch}/" + baseName, "{scratch}/" + revisionName,
			"--config", "{scratch}/" + neutralName, "--format", "json", "--allow-external-refs=false",
		},
		Place: []wire.File{file(baseName, base), file(revisionName, revision), file(neutralName, "{}\n")},
	}
	if s.name != "" {
		// A levels file is always a project's config, which the engine has in the scratch folder already.
		r.Argv = append(r.Argv, "--severity-levels", "{scratch}/"+s.name)
	}
	return wire.Step{Run: r}
}

// listing is oasdiff's own list of its rules, which Entries holds rules.go to. It follows run in one round, so the
// neutral config is in the scratch folder already.
func listing() wire.Step {
	return wire.Step{Run: &wire.Run{
		Program: program,
		Level:   wire.LevelIsolated,
		Argv:    []string{"checks", "changelog", "--config", "{scratch}/" + neutralName, "--format", "json"},
	}}
}

// fixture is the one example file of a run.
func fixture(fixtures []string) (string, error) {
	if len(fixtures) != 1 {
		return "", plugin.Refusedf("/body/fixtures", "a run compares one file of two documents, and %d were given", len(fixtures))
	}
	f := fixtures[0]
	switch {
	case plugin.RefuseUnsafePath(0, f) != nil:
		return "", plugin.Refusedf("/body/fixtures/0", "the fixture %q is not a plain relative path inside the project", f)
	case strings.ContainsAny(f, globMeta):
		return "", plugin.Refusedf("/body/fixtures/0", "the fixture %q holds one of %s, which a read takes as a pattern", f, globMeta)
	case slices.Contains([]string{baseName, revisionName, neutralName}, strings.ToLower(path.Clean(f))):
		return "", plugin.Refusedf("/body/fixtures/0", "the fixture %q has the name of a file the plugin places", f)
	}
	return f, nil
}

// sides is the base and the revision the read of the example file gave. why is set, with no error, when a side is no
// API description.
func sides(have []wire.Result, name string) (base, revision document, why string, err error) {
	for _, h := range have {
		if h.Kind != wire.KindRead {
			continue
		}
		for _, f := range h.Files {
			if f.Path != name {
				continue
			}
			docs := split(string(f.Data.Data))
			if len(docs) != 2 {
				return base, revision, "", plugin.Refusedf("/body/have", "%s holds %d documents, and a run compares two: the base, a --- line, then the revision", name, len(docs))
			}
			why = fault("base", docs[0].text)
			if why == "" {
				why = fault("revision", docs[1].text)
			}
			return docs[0], docs[1], why, nil
		}
	}
	return base, revision, "", plugin.Unreadablef("/body/have", "the example file %s was not read", name)
}

// Plan is one round for the config, a comparison of two empty descriptions that shows oasdiff loads it and then its
// list of rules, and two rounds for a run:
//
//	read: the example file
//	run:  oasdiff breaking over its two documents, none when a side is no API description
func (Oasdiff) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != target {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the %s target, not %s", target, req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if req.For == wire.ForConfig {
		if req.Round != 0 {
			return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
		}
		return wire.PlanResponse{Final: true, Steps: []wire.Step{run(s, probe, probe), listing()}}, nil
	}
	name, err := fixture(req.Fixtures)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	switch req.Round {
	case 0:
		return wire.PlanResponse{Steps: []wire.Step{{Read: &wire.Read{Glob: name}}}}, nil
	case 1:
		base, revision, why, err := sides(req.Have, name)
		if err != nil {
			return wire.PlanResponse{}, err
		}
		if why != "" {
			return wire.PlanResponse{Final: true, Steps: []wire.Step{}}, nil
		}
		return wire.PlanResponse{Final: true, Steps: []wire.Step{run(s, base.text, revision.text)}}, nil
	}
	return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 1", req.Round)
}

// Entries are the rules oasdiff has, each on or off as the severity levels leave it: breaking reports a rule at err or
// warn, and no other. They are answered only when the tool's own list is rules.go's, because the preset switches off
// only the rules named there.
func (Oasdiff) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != target {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the %s target, not %s", target, req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	var runs []wire.Result
	for _, h := range req.Have {
		if h.Kind == wire.KindRun {
			runs = append(runs, h)
		}
	}
	if len(runs) != 2 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "the config round is two runs of oasdiff, and %d were gathered", len(runs))
	}
	if _, why := report(&runs[0], req.Scratch); why != "" {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "oasdiff did not load the config: %s", why)
	}
	if why := unlisted(&runs[1]); why != "" {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "oasdiff did not load the rules the plugin knows: %s", why)
	}
	var out []wire.Entry
	for _, r := range slices.Sorted(slices.Values(slices.Concat(errorRules, warnRules, infoRules))) {
		e := wire.Entry{Key: r}
		switch s.level(r) {
		case "err":
			e.On, e.Severity = true, wire.SeverityError
		case "warn":
			e.On, e.Severity = true, wire.SeverityWarning
		}
		out = append(out, e)
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// source is where oasdiff places a change in one of the two documents. line and column count from 1.
type source struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

// change is one item of oasdiff's JSON report: the fields the plugin reads. level is 3 for err and 2 for warn.
type change struct {
	ID       string  `json:"id"`
	Text     string  `json:"text"`
	Level    int     `json:"level"`
	Base     *source `json:"baseSource"`
	Revision *source `json:"revisionSource"`
}

// Findings reads the run's report: each change is a finding of the example file keyed by its rule's id. A change
// oasdiff places in the revision is at that line of the example file; one it places only in the base has no line.
func (Oasdiff) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	if _, err := readConfig(req.Config); err != nil {
		return wire.FindingsResponse{}, err
	}
	name, err := fixture(req.Fixtures)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	_, revision, why, err := sides(req.Have, name)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	if why != "" {
		return notRun(why + ", so nothing was compared")
	}
	last := lastRun(req.Have)
	if last == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	got, why := report(last, req.Scratch)
	if why != "" {
		return notRun(why)
	}
	dir := strings.TrimRight(strings.ReplaceAll(req.Scratch, `\`, "/"), "/") + "/"
	out := []wire.Finding{}
	for _, c := range got {
		f := wire.Finding{Key: c.ID, Message: c.Text, Path: name}
		switch c.Level {
		case 3:
			f.Severity = wire.SeverityError
		case 2:
			f.Severity = wire.SeverityWarning
		default:
			return notRun(fmt.Sprintf("oasdiff reported %s at level %d, which breaking does not report", c.ID, c.Level))
		}
		for _, at := range []struct {
			source *source
			placed string
		}{{c.Base, baseName}, {c.Revision, revisionName}} {
			if at.source != nil && at.source.File != "" && strings.ReplaceAll(at.source.File, `\`, "/") != dir+at.placed {
				return notRun(fmt.Sprintf("oasdiff reported %s in %s, which is not the %s it was given", c.ID, scratch.Text(at.source.File, req.Scratch), at.placed))
			}
		}
		if c.Revision != nil && c.Revision.Line > 0 {
			f.Line, f.Column = c.Revision.Line+revision.offset, c.Revision.Column
		}
		out = append(out, f)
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

// report reads a run: its changes, or why it is not a comparison that finished. With no --fail-on, oasdiff exits 0
// with a list; anything else is a document or a config it did not load.
func report(r *wire.Result, dir string) ([]change, string) {
	exit := -1
	if r.Exit != nil {
		exit = *r.Exit
	}
	if r.Cut != nil && *r.Cut {
		return nil, "oasdiff's report was cut short, so it is not the whole run"
	}
	var got []change
	if exit == 0 && r.Stdout != nil && json.Unmarshal([]byte(r.Stdout.Text()), &got) == nil && got != nil {
		return got, ""
	}
	why := fmt.Sprintf("oasdiff exited %d and printed no report", exit)
	if r.Stderr != nil {
		if line, _, _ := strings.Cut(strings.TrimSpace(r.Stderr.Text()), "\n"); line != "" {
			why += ": " + scratch.Text(line, dir)
		}
	}
	return nil, why
}

// unlisted is how the tool's list of rules differs from rules.go, "" when the ids and their levels are the same.
func unlisted(r *wire.Result) string {
	var got []struct {
		ID    string `json:"id"`
		Level string `json:"level"`
	}
	if r.Exit == nil || *r.Exit != 0 || r.Stdout == nil || (r.Cut != nil && *r.Cut) || json.Unmarshal([]byte(r.Stdout.Text()), &got) != nil {
		return "it printed no whole list"
	}
	want := map[string]string{}
	for level, ids := range map[string][]string{"error": errorRules, "warning": warnRules, "info": infoRules} {
		for _, id := range ids {
			want[id] = level
		}
	}
	var differ []string
	for _, c := range got {
		level, ok := want[c.ID]
		switch {
		case !ok:
			differ = append(differ, c.ID+" is not known")
		case level != c.Level:
			differ = append(differ, fmt.Sprintf("%s is %s, not %s", c.ID, c.Level, level))
		}
		delete(want, c.ID)
	}
	for id := range want {
		differ = append(differ, id+" is not listed")
	}
	if len(differ) == 0 {
		return ""
	}
	slices.Sort(differ)
	return fmt.Sprintf("%d rules differ, the first: %s", len(differ), differ[0])
}

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}

// Preset writes the severity levels file: each bound rule at its severity, and none for each entry switched off and
// for every err or warn rule that no entry turns on, so only a bound rule runs. The file holds no mark, because
// oasdiff reads no comment in it.
func (Oasdiff) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	levels := map[string]string{}
	for _, r := range slices.Concat(errorRules, warnRules) {
		levels[r] = "none"
	}
	off := map[string]bool{}
	for i, e := range req.Entries {
		at := fmt.Sprintf("/entries/%d", i)
		switch {
		case given(e.Options) || given(e.Value):
			return wire.PresetResponse{}, plugin.Refusedf(at, "an oasdiff rule has a level and no value or option, as given for %s", e.Key)
		case (settings{}).level(e.Key) == "":
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%q is no rule of oasdiff 1.45.0", e.Key)
		case e.Off:
			off[e.Key], levels[e.Key] = true, "none"
		case off[e.Key]:
		// Of two bindings of one rule, the stricter holds.
		case e.Severity == wire.SeverityWarning && levels[e.Key] == "err":
		case e.Severity == wire.SeverityError:
			levels[e.Key] = "err"
		case e.Severity == wire.SeverityWarning:
			levels[e.Key] = "warn"
		default:
			return wire.PresetResponse{}, plugin.Refusedf(at+"/severity", "oasdiff breaking reports error and warning, not %q, so %s would report nothing", e.Severity, e.Key)
		}
	}
	var text strings.Builder
	for _, r := range slices.Sorted(slices.Values(slices.Concat(errorRules, warnRules, infoRules))) {
		if v, ok := levels[r]; ok {
			text.WriteString(r + " " + v + "\n")
		}
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: presetName, Text: text.String()}}}, nil
}
