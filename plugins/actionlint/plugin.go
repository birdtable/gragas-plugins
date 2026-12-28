package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	yaml "go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Actionlint provides plan, entries, findings, build and compare. It has no rank.
type Actionlint struct{ plugin.Unsupported }

// kinds is every kind actionlint 1.7.12 reports, sorted.
var kinds = strings.Fields(`action credentials deprecated-commands env-var events expression glob id if-cond
job-needs matrix permissions pyflakes runner-label shell-name shellcheck syntax-check workflow-call`)

// external are the kinds of the two programs the run turns off.
var external = []string{"pyflakes", "shellcheck"}

// configNames are the two files actionlint reads, and each by its base name, which is how gragas hands a plugin a
// project's config.
var configNames = []string{".github/actionlint.yaml", ".github/actionlint.yml", "actionlint.yaml", "actionlint.yml"}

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
	f, err := decodeConfig(config[0].Data.Text())
	if err != nil {
		return "", shown{}, plugin.Refusedf("/config/0/data", "actionlint would not load the config: %v", err)
	}
	for _, glob := range slices.Sorted(maps.Keys(f.Paths)) {
		for _, p := range f.Paths[glob].Ignore {
			ignores = append(ignores, glob+": "+p)
		}
	}
	return config[0].Path, shown{ignores, f.SelfHostedRunner.Labels, f.ConfigVariables}, nil
}

// decodeConfig reads a config as actionlint does: a key it does not know is refused, with the first line of why.
func decodeConfig(text string) (file, error) {
	var f file
	dec := yaml.NewDecoder(strings.NewReader(text))
	dec.KnownFields(true)
	err := dec.Decode(&f)
	var wrong *yaml.TypeError
	switch {
	case errors.As(err, &wrong) && len(wrong.Errors) > 0:
		return f, errors.New(wrong.Errors[0])
	case err != nil && !errors.Is(err, io.EOF):
		line, _, _ := strings.Cut(err.Error(), "\n")
		return f, errors.New(line)
	}
	return f, nil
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
	run.Argv = []string{"-shellcheck=", "-pyflakes=", "-oneline", "-config-file", "{scratch}/" + name}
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
	if _, why := report(run, req.Scratch, []string{probeName}); why != "" {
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
		e := wire.Entry{Key: k, On: !slices.Contains(external, k)}
		// With nothing set the value is none, as in a preset entry.
		if len(v.Ignore) > 0 || len(v.Labels) > 0 || v.Variables != nil {
			value, err := json.Marshal(v)
			if err != nil {
				return wire.EntriesResponse{}, plugin.Bugf("the value of %s did not encode: %v", k, err)
			}
			e.Value = value
		}
		if e.On {
			e.Severity = wire.SeverityError
		}
		out = append(out, e)
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// problem is one line of actionlint's -oneline output. Its line and column count from 1.
type problem struct {
	message      string
	path         string
	line, column int
	kind         string
}

// afterPath is what follows the path and its colon in a -oneline line: "line:column: message [kind]".
var afterPath = regexp.MustCompile(`^([0-9]+):([0-9]+): (.+) \[([a-z][a-z-]*)\]$`)

// Findings reads the run's report. A path that is not a fixture means the run did not check what the plan placed.
func (Actionlint) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	if _, _, err := readConfig(req.Config); err != nil {
		return wire.FindingsResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	rows, why := report(run, req.Scratch, req.Fixtures)
	if why != "" {
		return notRun(why), nil
	}
	out := []wire.Finding{}
	for _, row := range rows {
		out = append(out, wire.Finding{Key: row.kind, Message: row.message, Path: row.path, Line: row.line, Column: row.column, Severity: wire.SeverityError})
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

func notRun(why string) wire.FindingsResponse {
	return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}
}

func lastRun(have []wire.Result) *wire.Result {
	for i := len(have) - 1; i >= 0; i-- {
		if have[i].Kind == wire.KindRun {
			return &have[i]
		}
	}
	return nil
}

// report reads a run over files: its problems, or why it did not finish. actionlint exits 0 when clean and 1 with
// problems; 2 is a bad option and 3 any other failure.
func report(run *wire.Result, dir string, files []string) ([]problem, string) {
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	if run.Cut != nil && *run.Cut {
		return nil, "actionlint's report was cut short, so it is not the whole check"
	}
	if exit != 0 && exit != 1 {
		why := fmt.Sprintf("actionlint exited %d and printed no report", exit)
		if run.Stderr != nil {
			if line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n"); line != "" {
				why += ": " + scratch.Text(line, dir)
			}
		}
		return nil, why
	}
	text := ""
	if run.Stdout != nil {
		text = strings.TrimSuffix(run.Stdout.Text(), "\n")
	}
	rows := []problem{}
	if text != "" {
		for _, line := range strings.Split(text, "\n") {
			row, ok := read(line, dir, files)
			if !ok {
				return nil, "actionlint printed a line that is no problem of a file it was given: " + scratch.Text(line, dir)
			}
			rows = append(rows, row)
		}
	}
	if (exit == 1) != (len(rows) > 0) {
		return nil, fmt.Sprintf("actionlint exited %d and listed %d problems", exit, len(rows))
	}
	return rows, ""
}

// read reads one line as a problem of one of files. The path is matched against the files and never searched for,
// since a path may hold a colon; actionlint writes it relative to its working folder, or whole.
func read(line, dir string, files []string) (problem, bool) {
	slashed := strings.ReplaceAll(line, `\`, "/")
	d := strings.TrimRight(strings.ReplaceAll(dir, `\`, "/"), "/")
	at := 0
	if d != "" && strings.HasPrefix(slashed, d+"/") {
		at = len(d) + 1
	}
	// The longest first: one file's name and a colon can begin another's.
	byLength := slices.SortedFunc(slices.Values(files), func(a, b string) int { return len(b) - len(a) })
	for _, f := range byLength {
		if !strings.HasPrefix(slashed[at:], f+":") {
			continue
		}
		m := afterPath.FindStringSubmatch(line[at+len(f)+1:])
		if m == nil {
			return problem{}, false
		}
		l, lerr := strconv.Atoi(m[1])
		c, cerr := strconv.Atoi(m[2])
		if lerr != nil || cerr != nil {
			return problem{}, false
		}
		return problem{message: m[3], path: f, line: l, column: c, kind: m[4]}, true
	}
	return problem{}, false
}
