package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Jscpd provides plan, findings and preset.
type Jscpd struct{ plugin.Unsupported }

const (
	program = "jscpd"
	// The one entry: a block that stands twice.
	entry = "duplicate-code"
	// The thresholds a clone must reach. They are the rule's, so no file and no flag of the project's moves them.
	minTokens, minLines = 80, 10
	// jscpd skips a file over its size limit with a warning alone, 1mb by default.
	maxSize = "100mb"
	// The config the run names. jscpd reads the first config it finds, and a named one comes first, so the
	// project's own is not read.
	ownConfig  = "gragas-jscpd.json"
	reportDir  = "gragas-jscpd-report"
	reportFile = reportDir + "/jscpd-report.json"
	presetName = ".jscpd.json"
	// One argument list holds every file, since a clone is found across files of one run alone.
	maxFiles = 4096
	// globMeta are the characters that may be read in a path argument as a pattern.
	globMeta = "*?[]{}"
)

func thresholds() []byte {
	return []byte(fmt.Sprintf("{\n  \"minTokens\": %d,\n  \"minLines\": %d\n}\n", minTokens, minLines))
}

// Plan is one round: jscpd over every fixture at once, its report written below scratch and collected.
func (Jscpd) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	if req.For == wire.ForConfig {
		return wire.PlanResponse{}, plugin.Unsupportedf("jscpd's thresholds are the rule's, so this plugin reads no config")
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to read")
	}
	if len(req.Fixtures) > maxFiles {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "%d files are more than the %d one jscpd run is handed", len(req.Fixtures), maxFiles)
	}
	argv := []string{
		"--config", "{scratch}/" + ownConfig,
		"--min-tokens", strconv.Itoa(minTokens), "--min-lines", strconv.Itoa(minLines), "--max-size", maxSize,
		"--reporters", "json", "--output", "{scratch}/" + reportDir, "--absolute", "--no-gitignore", "--exit-code", "0", "--silent",
	}
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		switch {
		case plugin.RefuseUnsafePath(0, f) != nil:
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		case strings.ContainsAny(f, globMeta):
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q holds one of %s, which may be read as a pattern", f, globMeta)
		case strings.EqualFold(f, ownConfig) || strings.EqualFold(f, reportFile):
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is a file of the run", f)
		}
		argv = append(argv, "{scratch}/"+f)
	}
	run := &wire.Run{
		Program: program, Level: wire.LevelIsolated, Argv: argv,
		Place:   []wire.File{{Path: ownConfig, Data: wire.Bytes{Data: thresholds()}}},
		Collect: []string{reportFile},
	}
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
}

// side is one of a clone's two places, the fields the plugin reads.
type side struct {
	Name  string `json:"name"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

type report struct {
	// Statistics is held to be there, so that another JSON document is not taken for a clean run.
	Statistics json.RawMessage `json:"statistics"`
	Duplicates []struct {
		First  side `json:"firstFile"`
		Second side `json:"secondFile"`
	} `json:"duplicates"`
}

// Findings reads the report: each clone is one error at its first place, the message naming the second. A run that
// did not exit 0, a missing or unread report, or a clone outside the fixtures makes the whole one that did not run,
// never a clean one.
func (Jscpd) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	var run *wire.Result
	for i := range req.Have {
		if req.Have[i].Kind == wire.KindRun {
			run = &req.Have[i]
		}
	}
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	if run.Exit == nil || *run.Exit != 0 {
		why := "jscpd did not exit 0"
		if run.Stderr != nil {
			if line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n"); line != "" {
				why += ": " + scratch.Text(line, req.Scratch)
			}
		}
		return notRun(why)
	}
	at := slices.IndexFunc(run.Files, func(f wire.File) bool { return f.Path == reportFile })
	if at < 0 {
		return notRun("jscpd wrote no report")
	}
	var got report
	if json.Unmarshal(run.Files[at].Data.Data, &got) != nil || got.Statistics == nil || got.Duplicates == nil {
		return notRun("jscpd's report is not the JSON document this plugin reads")
	}
	dir := strings.TrimRight(strings.ReplaceAll(req.Scratch, `\`, "/"), "/") + "/"
	rel := func(name string) (string, bool) {
		p, in := strings.CutPrefix(strings.ReplaceAll(name, `\`, "/"), dir)
		p = path.Clean(p)
		return p, in && slices.Contains(req.Fixtures, p)
	}
	out := []wire.Finding{}
	for _, d := range got.Duplicates {
		first, ok := rel(d.First.Name)
		second, ok2 := rel(d.Second.Name)
		if !ok || !ok2 {
			return notRun("jscpd reported a clone in a file it was not handed, so the run is not of what was placed")
		}
		out = append(out, wire.Finding{
			Key:     entry,
			Message: fmt.Sprintf("lines %d to %d stand again in %s at lines %d to %d", d.First.Start, d.First.End, second, d.Second.Start, d.Second.End),
			Path:    first, Line: d.First.Start, Severity: wire.SeverityError,
		})
	}
	slices.SortFunc(out, func(a, b wire.Finding) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), strings.Compare(a.Message, b.Message))
	})
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}

// Preset writes .jscpd.json with the thresholds, for a run of jscpd outside gragas. An entry is on or off and takes
// no value: a number here would not reach the run.
func (Jscpd) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	var on bool
	for i, e := range req.Entries {
		at := fmt.Sprintf("/entries/%d", i)
		switch {
		case e.Target != "source":
			return wire.PresetResponse{}, plugin.Refusedf(at+"/target", "jscpd reads source alone, and %s is an entry of the %s target", e.Key, e.Target)
		case e.Key != entry:
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%q is no entry of this plugin, which has %s alone", e.Key, entry)
		case given(e.Options) || given(e.Value):
			return wire.PresetResponse{}, plugin.Refusedf(at, "the thresholds are fixed at %d tokens and %d lines, and %s takes no value", minTokens, minLines, e.Key)
		}
		on = on || !e.Off
	}
	if !on {
		return wire.PresetResponse{Files: []wire.PresetFile{}}, nil
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: presetName, Text: string(thresholds())}}}, nil
}
