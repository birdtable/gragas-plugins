package main

import (
	"cmp"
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

// Jscpd provides plan, entries, findings, build and compare.
type Jscpd struct{ plugin.Unsupported }

const (
	program = "jscpd"
	// Where the built file is placed. The project's own .config/jscpd.json has the same base name.
	builtPath = ".gragas/presets/jscpd/" + builtName
	// The one entry, under the rule book's key: a block that stands twice.
	entry = "jscpd/duplicate-code"
	// jscpd's own thresholds, where a config names none.
	defaultTokens, defaultLines = 50, 5
	// jscpd skips a file over its size limit with a warning alone, 1mb by default.
	maxSize = "100mb"
	// The config the run names. jscpd reads the first config it finds, and a named one comes first.
	ownConfig  = "gragas-jscpd.json"
	reportDir  = "gragas-jscpd-report"
	reportFile = reportDir + "/jscpd-report.json"
	// One argument list holds every file, since a clone is found across files of one run alone.
	maxFiles = 4096
	// globMeta are the characters that may be read in a path argument as a pattern.
	globMeta = "*?[]{}"
)

// thresholds are what a clone must reach, as a config or an entry's options give them.
type thresholds struct {
	MinTokens int `json:"minTokens"`
	MinLines  int `json:"minLines"`
}

func (t thresholds) text() []byte {
	return []byte(fmt.Sprintf("{\n  \"minTokens\": %d,\n  \"minLines\": %d\n}\n", t.MinTokens, t.MinLines))
}

// configs are the files jscpd reads a config from, the first that is there.
var configs = []string{".jscpd.json", ".config/jscpd.json", ".config/.jscpd.json", "package.json"}

// harmless are the keys that change neither which files are read nor what counts as a clone. Every other key is
// refused, never passed over.
// jscpd passes over the last seven without a word.
var harmless = []string{"$schema", "minTokens", "minLines", "reporters", "output", "silent", "gitignore", "debug", "verbose", "config", "xslHref", "//", ""}

// numbers reads the two thresholds of obj, each whole and above 0; a key in no allowed set is refused. A missing
// threshold is left at what t holds.
func numbers(obj map[string]json.RawMessage, allowed []string, t *thresholds) error {
	for _, key := range slices.Sorted(maps.Keys(obj)) {
		if !slices.Contains(allowed, key) {
			return fmt.Errorf("the key %q is not read by this plugin, and it may narrow what jscpd looks at", key)
		}
	}
	for key, to := range map[string]*int{"minTokens": &t.MinTokens, "minLines": &t.MinLines} {
		raw, ok := obj[key]
		if !ok {
			continue
		}
		var n int
		if json.Unmarshal(raw, &n) != nil || n < 1 {
			return fmt.Errorf("%s is not a whole number above 0", key)
		}
		*to = n
	}
	return nil
}

// readConfig is the thresholds the project's config gives: of the first file jscpd would read, its own defaults
// for what it does not name. A file that cannot be read is an error, never no config.
func readConfig(files []wire.Config) (thresholds, error) {
	t := thresholds{defaultTokens, defaultLines}
	// The built file is the config the run named: at the place it is put, or under the name build gives it, which a
	// proof hands it over by, as a config read alone is by its base name.
	built := func(c wire.Config) bool { return c.Path == builtPath || c.Path == builtName }
	for i, f := range files {
		if !built(f) && !slices.Contains(configs, f.Path) {
			return t, plugin.Unreadablef(fmt.Sprintf("/config/%d/path", i), "%s is no config of jscpd", f.Path)
		}
	}
	for i, f := range files {
		if f.Data == nil {
			return t, plugin.Unreadablef(fmt.Sprintf("/config/%d", i), "%s came with no bytes, so the config is not read", f.Path)
		}
	}
	names := configs
	if i := slices.IndexFunc(files, built); i >= 0 {
		names = []string{files[i].Path}
	}
	for _, name := range names {
		at := slices.IndexFunc(files, func(c wire.Config) bool { return c.Path == name })
		if at < 0 {
			continue
		}
		data := fmt.Sprintf("/config/%d/data", at)
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(files[at].Data.Data, &obj); err != nil || obj == nil {
			return t, plugin.Unreadablef(data, "%s is not a JSON object", name)
		}
		if name == "package.json" {
			own, ok := obj["jscpd"]
			if !ok {
				return t, nil
			}
			obj = nil
			if err := json.Unmarshal(own, &obj); err != nil || obj == nil {
				return t, plugin.Unreadablef(data, "the jscpd key of package.json is not a JSON object")
			}
		}
		if err := numbers(obj, harmless, &t); err != nil {
			return t, plugin.Unreadablef(data, "%s: %v", name, err)
		}
		return t, nil
	}
	return t, nil
}

// Plan is one round: jscpd over every fixture at once, its report written below scratch and collected.
func (Jscpd) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	t, err := readConfig(req.Config)
	if err != nil {
		// A plan refuses, at the file's place: unreadable is no answer of this call.
		at := "/config"
		if fault := (*wire.Error)(nil); errors.As(err, &fault) && fault.Path != "" {
			at = fault.Path
		}
		return wire.PlanResponse{}, plugin.Refusedf(at, "%v", err)
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	// The config is data this plugin reads itself, so asking for it runs nothing.
	if req.For == wire.ForConfig {
		return wire.PlanResponse{Final: true, Steps: []wire.Step{}}, nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/fixtures", "a run needs a file to read")
	}
	if len(req.Fixtures) > maxFiles {
		return wire.PlanResponse{}, plugin.Refusedf("/fixtures", "%d files are more than the %d one jscpd run is handed", len(req.Fixtures), maxFiles)
	}
	argv := []string{
		"--config", "{scratch}/" + ownConfig,
		"--max-size", maxSize,
		"--reporters", "json", "--output", "{scratch}/" + reportDir, "--absolute", "--no-gitignore", "--exit-code", "0", "--silent",
	}
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/fixtures/%d", i)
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
		Place:   []wire.File{{Path: ownConfig, Data: wire.Bytes{Data: t.text()}}},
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
		return wire.FindingsResponse{}, plugin.Unreadablef("/have", "no run in what was gathered")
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

// Entries tells the one check, on with the thresholds the config gives.
func (Jscpd) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	t, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	options := fmt.Sprintf(`{"minLines":%d,"minTokens":%d}`, t.MinLines, t.MinTokens)
	return wire.EntriesResponse{Entries: []wire.Entry{{Key: entry, On: true, Severity: wire.SeverityError, Options: wire.Value(options)}}}, nil
}
