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

// Zizmor provides plan, entries, findings, preset and merge. It has no rank.
type Zizmor struct{ plugin.Unsupported }

const (
	program = "zizmor"
	// placedName is the config the plan places when the project names none, so the run never discovers one.
	placedName = "zizmor.yml"
	placed     = "rules: {}\n"
	// probe is the workflow a config round audits, so zizmor has an input and loads the config.
	probeName = ".github/workflows/gragas-probe.yml"
	probe     = "name: probe\non: push\npermissions: {}\njobs: {}\n"
)

// Plan is one round: zizmor, offline, with the config named by path, over the fixtures, or over a probe workflow to
// load the config alone.
func (Zizmor) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	name, _, err := readConfig(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	run := &wire.Run{Program: program, Level: wire.LevelIsolated}
	if name == "" {
		name = placedName
		run.Place = append(run.Place, wire.File{Path: placedName, Data: wire.Bytes{Data: []byte(placed)}})
	}
	// Without --strict-collection zizmor only warns on a file it cannot parse, and that file reads as clean. The
	// pedantic persona is for the findings of shown's audits, which zizmor's default persona leaves out. Without
	// --no-exit-codes a hidden pedantic finding alone would set the exit code, and a run that shows nothing and exits
	// non-zero is not counted as clean.
	run.Argv = []string{"--offline", "--no-progress", "--strict-collection", "--persona=pedantic", "--format=json", "--no-exit-codes", "--config", "{scratch}/" + name}
	if req.For == wire.ForConfig {
		run.Place = append(run.Place, wire.File{Path: probeName, Data: wire.Bytes{Data: []byte(probe)}})
		run.Argv = append(run.Argv, "{scratch}/"+probeName)
		return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to audit")
	}
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		if err := plugin.RefuseUnsafePath(0, f); err != nil {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		}
		// In any case: on a file system that folds case, the fixture and the config would be one file.
		if strings.EqualFold(f, name) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is the config the run names", f)
		}
		run.Argv = append(run.Argv, "{scratch}/"+f)
	}
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
}

// Entries is one entry for each audit: on unless disabled or unable to report in this run, an error unless remapped,
// its value the ignores and the audit's own config, as the config lists them. The config round's run must have loaded
// the config.
func (Zizmor) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	_, f, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of zizmor with the config in what was gathered")
	}
	if _, why := report(run, req.Scratch); why != "" {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "zizmor did not load the config: %s", why)
	}
	out := make([]wire.Entry, 0, len(audits))
	for _, id := range audits {
		r := f.Rules[id]
		value, options, err := shownAs(id, r)
		if err != nil {
			return wire.EntriesResponse{}, err
		}
		e := wire.Entry{Key: id, On: !r.Disable && reports(id, r), Value: value, Options: options}
		if e.On {
			e.Severity = wire.SeverityError
			if s, ok := severities[r.Remap.Severity]; ok {
				e.Severity = s
			}
		}
		out = append(out, e)
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// shownAs is an entry's value and options: the policies Preset writes are read back as the any-ref list, and the
// ignores and any other config are the value. With neither there is none, as in a preset's entry.
func shownAs(id string, r rule) (value, options wire.Value, err error) {
	config := r.Config
	if paths, ok := anyRefOf(config); ok && id == unpinned {
		// "*" alone is the strict form, which an entry says with no option.
		if len(paths) > 0 {
			if options, err = json.Marshal(map[string][]string{anyRef: paths}); err != nil {
				return nil, nil, plugin.Bugf("the options of %s did not encode: %v", id, err)
			}
		}
		config = maps.Clone(config)
		delete(config, "policies")
	}
	if len(r.Ignore) == 0 && len(config) == 0 {
		return nil, options, nil
	}
	ignore := r.Ignore
	if ignore == nil {
		ignore = []string{}
	}
	value, err = json.Marshal(struct {
		Ignore []string       `json:"ignore"`
		Config map[string]any `json:"config,omitempty"`
	}{ignore, config})
	if err != nil {
		// YAML takes a key that is no string, and JSON does not.
		return nil, nil, plugin.Refusedf("/config/0/data", "%s: its config cannot be shown in the entry: %v", id, err)
	}
	return value, options, nil
}

// anyRefOf is the list a policies map says when it is one Preset writes: everything by hash, and exact paths by ref.
func anyRefOf(config map[string]any) ([]string, bool) {
	policies, ok := config["policies"].(map[string]any)
	if !ok || policies["*"] != "hash-pin" {
		return nil, false
	}
	var paths []string
	for _, p := range slices.Sorted(maps.Keys(policies)) {
		if p == "*" {
			continue
		}
		if policies[p] != "ref-pin" || noExactPath(p) != "" {
			return nil, false
		}
		paths = append(paths, p)
	}
	return paths, true
}

// finding is one row of zizmor's JSON report: the fields the plugin reads.
type finding struct {
	Ident          string `json:"ident"`
	Desc           string `json:"desc"`
	URL            string `json:"url"`
	Ignored        bool   `json:"ignored"`
	Determinations struct {
		Severity string `json:"severity"`
		Persona  string `json:"persona"`
	} `json:"determinations"`
	Locations []struct {
		Symbolic struct {
			Kind string `json:"kind"`
			Key  struct {
				Local struct {
					GivenPath    string `json:"given_path"`
					VerbatimPath string `json:"verbatim_path"`
				} `json:"Local"`
			} `json:"key"`
		} `json:"symbolic"`
		Concrete struct {
			Location struct {
				StartPoint struct {
					Row    int `json:"row"`
					Column int `json:"column"`
				} `json:"start_point"`
			} `json:"location"`
		} `json:"concrete"`
	} `json:"locations"`
}

// shown says whether a finding is one the run reports: every finding of zizmor's default persona, and of the
// pedantic persona those of excessive-permissions alone, which ranks a wide permissions block of a workflow with one
// job, or of one only called, below its default.
func shown(row finding) bool {
	return row.Determinations.Persona != "Pedantic" || row.Ident == "excessive-permissions"
}

// Findings reads the run's report: each finding shown and not ignored, at its primary location (zizmor counts from 0). A path
// that is not a fixture means the run did not audit what the plan placed, so it did not run.
func (Zizmor) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	_, f, err := readConfig(req.Config)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	rows, why := report(run, req.Scratch)
	if why != "" {
		return notRun(why), nil
	}
	out := []wire.Finding{}
	for _, row := range rows {
		if row.Ignored || !shown(row) {
			continue
		}
		primary := -1
		for i, l := range row.Locations {
			if l.Symbolic.Kind == "Primary" {
				primary = i
				break
			}
		}
		if primary < 0 {
			return notRun(fmt.Sprintf("zizmor's finding of %s has no primary location", row.Ident)), nil
		}
		loc := row.Locations[primary]
		given := loc.Symbolic.Key.Local.GivenPath
		if given == "" {
			given = loc.Symbolic.Key.Local.VerbatimPath
		}
		p, in := inScratch(given, req.Scratch)
		if !in || !slices.Contains(req.Fixtures, p) {
			return notRun(fmt.Sprintf("zizmor reported %s, which is not a fixture", scratch.Text(given, req.Scratch))), nil
		}
		severity := wire.SeverityError
		if s, ok := severities[f.Rules[row.Ident].Remap.Severity]; ok {
			severity = s
		}
		at := loc.Concrete.Location.StartPoint
		out = append(out, wire.Finding{Key: row.Ident, Message: row.Desc, Path: p, Line: at.Row + 1, Column: at.Column + 1, Severity: severity, URL: row.URL})
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

func notRun(why string) wire.FindingsResponse {
	return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}
}

// inScratch is a reported path relative to the scratch folder, slash-separated, and whether it is inside it.
func inScratch(file, dir string) (string, bool) {
	f := strings.ReplaceAll(file, `\`, "/")
	d := strings.TrimRight(strings.ReplaceAll(dir, `\`, "/"), "/")
	rest, ok := strings.CutPrefix(f, d+"/")
	if d == "" || !ok || rest == "" {
		return f, false
	}
	if rest = path.Clean(rest); rest == ".." || strings.HasPrefix(rest, "../") {
		return f, false
	}
	return rest, true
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

// report reads a run: its rows, or why it is not an audit that finished. The plan turns off the codes by severity,
// so zizmor exits 0 with a JSON array on stdout; 10 to 14 are read the same way, and any other exit did not run.
func report(run *wire.Result, dir string) ([]finding, string) {
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	if run.Cut != nil && *run.Cut {
		return nil, "zizmor's report was cut short, so it is not the whole audit"
	}
	if (exit == 0 || (exit >= 10 && exit <= 14)) && run.Stdout != nil {
		var rows []finding
		if json.Unmarshal([]byte(run.Stdout.Text()), &rows) == nil && rows != nil {
			if exit != 0 && len(rows) == 0 {
				return nil, said(run, dir, fmt.Sprintf("zizmor exited %d and its report lists no finding", exit))
			}
			return rows, ""
		}
	}
	return nil, said(run, dir, fmt.Sprintf("zizmor exited %d and printed no report", exit))
}

// said is why with the first line the run printed to stderr, if any.
func said(run *wire.Result, dir, why string) string {
	if run.Stderr != nil {
		if line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n"); line != "" {
			why += ": " + scratch.Text(line, dir)
		}
	}
	return why
}
