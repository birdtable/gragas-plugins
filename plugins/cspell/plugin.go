package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/sarif"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Cspell provides plan, entries, findings and preset. It has no rank: dictionaries are not ordered.
type Cspell struct{ plugin.Unsupported }

const (
	program = "cspell"
	// entryKey is the one entry: cspell has no id for a check, so the key is the setting that picks the dictionary.
	entryKey = "language"
	// defaultLanguage is what cspell checks against when no config says.
	defaultLanguage = "en"
	// presetName is the file the preset op writes, the one the manifest places and its setting names.
	presetName = "shared.cspell.jsonc"
	// noFile is a glob that matches nothing, for the round that only loads the config.
	noFile = "gragas-none-*.md"
	// reporterName is the file every run places and names as its reporter: see reporter.mjs.
	reporterName = "gragas-reporter.mjs"
)

//go:embed reporter.mjs
var reporter []byte

// Plan is one round, for the config and for a run alike:
//
//	config: cspell over no file, so a config the tool will not load is told apart
//	run:    cspell over each fixture, named by --file, with its JSON report on stdout
//
// --no-config-search keeps a config in a parent or a subfolder from changing what was read.
func (Cspell) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" && req.Target != "prose" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source and prose targets, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	run := &wire.Run{Program: program, Level: wire.LevelIsolated, Argv: []string{
		"lint", "--reporter", "{scratch}/" + reporterName, "--no-progress", "--no-cache", "--no-config-search",
		"--no-gitignore", "--no-must-find-files", "--dot",
	}, Place: []wire.File{{Path: reporterName, Data: wire.Bytes{Data: reporter}}}}
	if s.main != "" {
		run.Argv = append(run.Argv, "--config", s.main)
	}
	if req.For == wire.ForConfig {
		run.Argv = append(run.Argv, noFile)
		return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to check")
	}
	run.Argv = append(run.Argv, "--file")
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		if err := plugin.RefuseUnsafePath(0, f); err != nil {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		}
		if strings.HasPrefix(f, "-") || strings.HasPrefix(f, "!") || strings.ContainsAny(f, "*?{}") {
			return wire.PlanResponse{}, plugin.Refusedf(at, "cspell would read the fixture %q as an option or a pattern, not as one file", f)
		}
		if slices.ContainsFunc(s.names, func(n string) bool { return strings.EqualFold(n, f) }) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is one of the config files", f)
		}
		// In any case: on a file system that folds case, the fixture and the placed reporter would be one file.
		if strings.EqualFold(f, reporterName) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is the reporter the run places", f)
		}
		run.Argv = append(run.Argv, f)
	}
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
}

// report is the JSON reporter's document: the fields the plugin reads.
type report struct {
	Issues []issue           `json:"issues"`
	Error  []json.RawMessage `json:"error"`
	Result *struct {
		Files        *int `json:"files"`
		SkippedFiles int  `json:"skippedFiles"`
	} `json:"result"`
}

type issue struct {
	Text      string `json:"text"`
	URI       string `json:"uri"`
	Row       int    `json:"row"`
	Col       int    `json:"col"`
	IsFlagged bool   `json:"isFlagged"`
}

// Entries is the one entry, the language the words are checked against, with the settings that shape the check. The
// config round's run must have loaded the config, or the entries are unreadable.
func (Cspell) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" && req.Target != "prose" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source and prose targets, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of cspell with the config in what was gathered")
	}
	var r report
	if exit := exitOf(run); exit != 0 || json.Unmarshal([]byte(run.Stdout.Text()), &r) != nil || len(r.Error) > 0 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "cspell did not load the config: %s", failure(run, exit, req.Scratch))
	}
	language := defaultLanguage
	if v, set := s.keys[entryKey]; set {
		text, ok := v.(string)
		if !ok {
			return wire.EntriesResponse{}, plugin.Refusedf("/config", "language is not text")
		}
		language = text
	}
	e := wire.Entry{Key: entryKey, On: s.keys["enabled"] != false}
	if e.On {
		e.Severity = wire.SeverityError
		e.Value, err = json.Marshal(language)
		if err != nil {
			return wire.EntriesResponse{}, plugin.Bugf("the language does not marshal: %v", err)
		}
		options := map[string]any{}
		for _, k := range optionKeys {
			if v, set := s.keys[k]; set {
				options[k] = v
			}
		}
		if len(s.dictionaries) > 0 {
			options[importKey] = s.dictionaries
		}
		if len(options) > 0 {
			e.Options, err = json.Marshal(options)
			if err != nil {
				return wire.EntriesResponse{}, plugin.Refusedf("/config", "the settings are not JSON")
			}
		}
	}
	return wire.EntriesResponse{Entries: []wire.Entry{e}}, nil
}

// Findings reads the run's JSON report: each issue is a word, keyed by the one entry. A run that did not exit 0 or 1
// with a report free of errors did not run, and neither did one that reports a file that is no fixture.
func (Cspell) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	run := lastRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	if run.Cut != nil && *run.Cut {
		return notRun("cspell's output was cut short, so it is not the whole run")
	}
	exit := exitOf(run)
	var r report
	if (exit != 0 && exit != 1) || json.Unmarshal([]byte(run.Stdout.Text()), &r) != nil || r.Issues == nil || len(r.Error) > 0 {
		return notRun(failure(run, exit, req.Scratch))
	}
	// cspell leaves an ignored path out of its count without calling it skipped, so both numbers are held.
	if r.Result == nil || r.Result.Files == nil || *r.Result.Files != len(req.Fixtures) || r.Result.SkippedFiles > 0 {
		return notRun("cspell did not read every fixture: ignorePaths, files, maxFileSize or enabled in the config can do that")
	}
	out := []wire.Finding{}
	for _, is := range r.Issues {
		file := sarif.Path(is.URI, req.Scratch)
		if !slices.Contains(req.Fixtures, file) {
			return notRun(fmt.Sprintf("cspell reported a finding at %s, which is no fixture", scratch.Text(file, req.Scratch)))
		}
		message := fmt.Sprintf("%q is in no dictionary in use", is.Text)
		if is.IsFlagged {
			message = fmt.Sprintf("%q is a flagged word", is.Text)
		}
		out = append(out, wire.Finding{Key: entryKey, Message: message, Path: file, Line: max(is.Row, 0),
			Column: max(is.Col, 0), Severity: wire.SeverityError})
	}
	slices.SortStableFunc(out, func(a, b wire.Finding) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return a.Column - b.Column
	})
	if exit == 1 && len(out) == 0 {
		why := "cspell exited 1 and its report lists no issue"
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

// failure says why a run is not one that finished, with the first line it printed on stderr.
func failure(run *wire.Result, exit int, dir string) string {
	why := fmt.Sprintf("cspell exited %d and gave no whole report", exit)
	line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n")
	if line != "" {
		why += ": " + scratch.Text(line, dir)
	}
	return why
}

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}

// importKey is the one option that is no setting: the dictionary packages imported.
const importKey = "import"

// dictionaryImports is whether v is a list of published dictionaries' settings files.
func dictionaryImports(v any) bool {
	list, ok := v.([]any)
	return ok && !slices.ContainsFunc(list, func(x any) bool {
		name, text := x.(string)
		return !text || !dictionaryPackage(name)
	})
}

// markGenerated is the mark when the request names none.
const markGenerated = "Generated by gragas from the rulebook. Regenerate it, never change it by hand."

// Preset writes the shared settings file: the mark in its first line, then the language and its settings. A
// project's own config names it by import and adds its own words.
func (Cspell) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	keys := map[string]any{"version": "0.2"}
	for i, e := range req.Entries {
		at := fmt.Sprintf("/entries/%d", i)
		if e.Key != entryKey {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%s is no key of cspell: the one key is %s", e.Key, entryKey)
		}
		if i > 0 {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%s is given twice", entryKey)
		}
		if e.Off {
			keys["enabled"] = false
			continue
		}
		if e.Severity != wire.SeverityError {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/severity", "cspell reports every word as an error, and %s asks %q", e.Key, e.Severity)
		}
		var language string
		if !given(e.Value) || json.Unmarshal(e.Value, &language) != nil || language == "" {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "the value of %s is a language, such as en-GB", e.Key)
		}
		keys[entryKey] = language
		if !given(e.Options) {
			continue
		}
		var options map[string]any
		if err := json.Unmarshal(e.Options, &options); err != nil {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/options", "the options of %s are not a mapping", e.Key)
		}
		for k, v := range options {
			if k == importKey {
				if !dictionaryImports(v) {
					return wire.PresetResponse{}, plugin.Refusedf(at+"/options", "import is a list of @cspell/dict- packages' cspell-ext.json files")
				}
				keys[k] = v
				continue
			}
			if !slices.Contains(optionKeys, k) {
				return wire.PresetResponse{}, plugin.Refusedf(at+"/options", "%s is no setting the preset writes, which are %s", k, strings.Join(optionKeys, ", "))
			}
			keys[k] = v
		}
	}
	mark := req.Mark
	if mark == "" {
		mark = markGenerated
	}
	// The mark is a line comment, which a line break would end.
	if strings.ContainsFunc(mark, func(r rune) bool { return r < 0x20 || r == 0x7f || r == 0x2028 || r == 0x2029 }) {
		return wire.PresetResponse{}, plugin.Refusedf("/mark", "the mark is written as a comment on one line, and holds a control character")
	}
	b, err := json.MarshalIndent(keys, "", "  ")
	if err != nil {
		return wire.PresetResponse{}, plugin.Bugf("the preset does not marshal: %v", err)
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: presetName, Text: "// " + mark + "\n" + string(b) + "\n"}}}, nil
}
