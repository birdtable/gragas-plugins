package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"

	yaml "go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Actionlint provides plan, entries and findings. It has no rank and no preset.
type Actionlint struct{ plugin.Unsupported }

// kinds is every kind actionlint 1.7.12 reports, sorted.
var kinds = strings.Fields(`action credentials deprecated-commands env-var events expression glob id if-cond
job-needs matrix permissions pyflakes runner-label shell-name shellcheck syntax-check workflow-call`)

// external are the kinds of the two programs the run turns off.
var external = []string{"pyflakes", "shellcheck"}

var configNames = []string{".github/actionlint.yaml", ".github/actionlint.yml"}

const (
	placedName = ".github/actionlint.yaml"
	placed     = "paths: {}\n"
	probeName  = ".github/workflows/gragas-probe.yml"
	probe      = "name: probe\non: push\njobs:\n  probe:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo\n"
)

type file struct {
	SelfHostedRunner struct {
		Labels []string `yaml:"labels"`
	} `yaml:"self-hosted-runner"`
	ConfigVariables []string `yaml:"config-variables"`
	Paths           map[string]struct {
		Ignore []string `yaml:"ignore"`
	} `yaml:"paths"`
}

// shown is what of a config the entries show: the ignores, each as "<glob>: <pattern>", the labels of self-hosted
// runners, and the config variables, nil when the config lists none (an empty list allows none).
type shown struct {
	ignores, labels, variables []string
}

// readConfig finds the one config of the request and reads what the entries show of it.
// No config is the empty one, with path "".
func readConfig(config []wire.Config) (string, shown, error) {
	ignores := []string{}
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return "", shown{}, err
	}
	for i, c := range config {
		at := fmt.Sprintf("/config/%d/path", i)
		switch {
		case !slices.Contains(configNames, c.Path):
			return "", shown{}, plugin.Refusedf(at, "actionlint does not read %s as its config", c.Path)
		case i > 0:
			return "", shown{}, plugin.Refusedf(at, "actionlint reads one config, and %s is a second", c.Path)
		case c.Data == nil:
			return "", shown{}, plugin.Refusedf(at, "%s came with no bytes (a file over 1 MiB)", c.Path)
		}
	}
	if len(config) == 0 {
		return "", shown{ignores: ignores}, nil
	}
	var f file
	dec := yaml.NewDecoder(strings.NewReader(config[0].Data.Text()))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		line, _, _ := strings.Cut(err.Error(), "\n")
		return "", shown{}, plugin.Refusedf("/config/0/data", "actionlint would not load the config: %s", line)
	}
	for _, glob := range slices.Sorted(maps.Keys(f.Paths)) {
		for _, p := range f.Paths[glob].Ignore {
			ignores = append(ignores, glob+": "+p)
		}
	}
	return config[0].Path, shown{ignores, f.SelfHostedRunner.Labels, f.ConfigVariables}, nil
}

// Plan is one round: actionlint with its two external programs off and the config named by path, over the fixtures,
// or over a probe workflow to load the config alone.
func (Actionlint) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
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
	run := &wire.Run{Program: "actionlint", Level: wire.LevelIsolated}
	if name == "" {
		name = placedName
		run.Place = append(run.Place, wire.File{Path: placedName, Data: wire.Bytes{Data: []byte(placed)}})
	}
	run.Argv = []string{"-shellcheck=", "-pyflakes=", "-format", "{{json .}}", "-config-file", "{scratch}/" + name}
	if req.For == wire.ForConfig {
		run.Place = append(run.Place, wire.File{Path: probeName, Data: wire.Bytes{Data: []byte(probe)}})
		run.Argv = append(run.Argv, "{scratch}/"+probeName)
		return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a workflow to check")
	}
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		if err := plugin.RefuseUnsafePath(0, f); err != nil {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		}
		if strings.EqualFold(f, name) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is the config the run names", f)
		}
		run.Argv = append(run.Argv, "{scratch}/"+f)
	}
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
}

// Entries is one entry for each kind: an error, on but for the two external programs' kinds, its value the ignore
// patterns the config holds, which apply to a message of any kind. runner-label shows the runner labels too, and
// expression the config variables, since each changes what its kind reports.
func (Actionlint) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	_, s, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of actionlint with the config in what was gathered")
	}
	if _, why := report(run, req.Scratch); why != "" {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "actionlint did not load the config: %s", why)
	}
	out := make([]wire.Entry, 0, len(kinds))
	for _, k := range kinds {
		v := struct {
			Ignore    []string  `json:"ignore"`
			Labels    []string  `json:"labels,omitempty"`
			Variables *[]string `json:"config_variables,omitempty"`
		}{Ignore: s.ignores}
		if k == "runner-label" {
			v.Labels = s.labels
		}
		if k == "expression" && s.variables != nil {
			v.Variables = &s.variables
		}
		value, err := json.Marshal(v)
		if err != nil {
			return wire.EntriesResponse{}, plugin.Bugf("the value of %s did not encode: %v", k, err)
		}
		e := wire.Entry{Key: k, On: !slices.Contains(external, k), Value: value}
		if e.On {
			e.Severity = wire.SeverityError
		}
		out = append(out, e)
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// problem is one row of actionlint's {{json .}} output. Its line and column count from 1.
type problem struct {
	Message  string `json:"message"`
	Filepath string `json:"filepath"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Kind     string `json:"kind"`
}

// Findings reads the run's report. A path that is not a fixture means the run did not check what the plan placed.
func (Actionlint) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	if _, _, err := readConfig(req.Config); err != nil {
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
		p, ok := relative(row.Filepath, req.Scratch)
		if !ok || !slices.Contains(req.Fixtures, p) {
			return notRun(fmt.Sprintf("actionlint reported %s, which is not a fixture", scratch.Text(row.Filepath, req.Scratch))), nil
		}
		out = append(out, wire.Finding{Key: row.Kind, Message: row.Message, Path: p, Line: row.Line, Column: row.Column, Severity: wire.SeverityError})
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

func notRun(why string) wire.FindingsResponse {
	return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}
}

// relative is a reported path relative to the scratch folder. actionlint writes a path below its working folder as a
// relative one, so both forms are read, and one that leaves the folder is not.
func relative(file, dir string) (string, bool) {
	f := strings.ReplaceAll(file, `\`, "/")
	d := strings.TrimRight(strings.ReplaceAll(dir, `\`, "/"), "/")
	if rest, ok := strings.CutPrefix(f, d+"/"); ok && d != "" {
		f = rest
	}
	f = path.Clean(f)
	return f, !path.IsAbs(f) && f != "." && f != ".." && !strings.HasPrefix(f, "../")
}

func lastRun(have []wire.Result) *wire.Result {
	for i := len(have) - 1; i >= 0; i-- {
		if have[i].Kind == wire.KindRun {
			return &have[i]
		}
	}
	return nil
}

// report reads a run: its rows, or why it did not finish. actionlint exits 0 when clean and 1 with problems; 2 is a
// bad option and 3 any other failure.
func report(run *wire.Result, dir string) ([]problem, string) {
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	if run.Cut != nil && *run.Cut {
		return nil, "actionlint's report was cut short, so it is not the whole check"
	}
	if (exit == 0 || exit == 1) && run.Stdout != nil {
		var rows []problem
		if json.Unmarshal([]byte(run.Stdout.Text()), &rows) == nil && rows != nil {
			return rows, ""
		}
	}
	why := fmt.Sprintf("actionlint exited %d and printed no report", exit)
	if run.Stderr != nil {
		if line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n"); line != "" {
			why += ": " + scratch.Text(line, dir)
		}
	}
	return nil, why
}
