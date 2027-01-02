package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/sarif"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Cspell provides plan, entries, findings, build and compare. It has no rank: dictionaries are not ordered.
type Cspell struct{ plugin.Unsupported }

const (
	program = "cspell"
	// entryKey is the one entry: cspell has no id for a check, so the key is the setting that picks the dictionary.
	entryKey = "language"
	// defaultLanguage is what cspell checks against when no config says.
	defaultLanguage = "en"
	// presetName is the file build writes, the one the manifest places and a project's config imports.
	presetName = "shared.cspell.jsonc"
	// builtPath is where the built file lies in the project.
	builtPath = ".gragas/presets/cspell/" + presetName
	// noFile is a glob that matches nothing, for the round that only loads the config.
	noFile = "gragas-none-*.md"
	// reporterName is the file every run places and names as its reporter: see reporter.mjs.
	reporterName = "gragas-reporter.mjs"
	// besideBuilt is where build writes it in a project.
	besideBuilt = ".gragas/presets/cspell/" + reporterName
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
	}}
	// A step writes over no file, and a proof lays the built files down first: a reporter the config set holds at a path
	// is not placed there again. Its bytes are those, below a comment.
	place := func(at string) {
		if !slices.ContainsFunc(req.Config, func(c wire.Config) bool { return path.Clean(c.Path) == at && ownReporter(c) }) {
			run.Place = append(run.Place, wire.File{Path: at, Data: wire.Bytes{Data: reporter}})
		}
	}
	place(reporterName)
	// A built file with lists names the reporter beside it, and cspell loads what a config names even where the command
	// names another.
	if s.unlisted || len(s.lists) > 0 {
		place(besideBuilt)
	}
	if s.main != "" {
		run.Argv = append(run.Argv, "--config", s.main)
	}
	if req.For == wire.ForConfig {
		run.Argv = append(run.Argv, noFile)
		return s.planned(run), nil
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
		if strings.EqualFold(f, reporterName) || strings.EqualFold(f, besideBuilt) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is the reporter the run places", f)
		}
		run.Argv = append(run.Argv, f)
	}
	return s.planned(run), nil
}

// planned is the plan of a run, with the built file read before it where the config imports that file and it was not
// given: the read hands entries its text, and gragas puts it beside the config for the run.
func (s settings) planned(run *wire.Run) wire.PlanResponse {
	steps := []wire.Step{{Run: run}}
	if s.unlisted {
		steps = append([]wire.Step{{Read: &wire.Read{Glob: builtPath}}}, steps...)
	}
	return wire.PlanResponse{Final: true, Steps: steps}
}

// withBuilt is the settings of a config that imports the built file, with the text a read found of it.
func withBuilt(config []wire.Config, have []wire.Result) (settings, error) {
	for _, r := range have {
		if r.Kind != wire.KindRead || len(r.Files) == 0 {
			continue
		}
		return readConfig(append(slices.Clone(config), wire.Config{Path: builtPath, Data: &r.Files[0].Data}))
	}
	return settings{}, plugin.Unreadablef("/config", "the config imports %s, which is not among the tracked files of its folder: add it to git", builtPath)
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
	// Hides is a comment the placed reporter found, not a word cspell did.
	Hides bool `json:"hides"`
}

// Entries is the one entry, the language the words are checked against, with the settings that shape the check. The
// config round's run must have loaded the config, or the entries are unreadable.
func (Cspell) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" && req.Target != "prose" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source and prose targets, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err == nil && s.unlisted {
		s, err = withBuilt(req.Config, req.Have)
	}
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	_, run := plugin.LastRun(req.Have)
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
	entries := []wire.Entry{e}
	for _, l := range s.lists {
		le, err := l.entry(e.On)
		if err != nil {
			return wire.EntriesResponse{}, err
		}
		entries = append(entries, le)
	}
	return wire.EntriesResponse{Entries: entries}, nil
}

// Findings reads the run's JSON report: each issue is a word, keyed by the one entry. A run that did not exit 0 or 1
// with a report free of errors did not run, and neither did one that reports a file that is no fixture.
func (Cspell) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	_, run := plugin.LastRun(req.Have)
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
	s, err := readConfig(req.Config)
	if err == nil && s.unlisted {
		s, err = withBuilt(req.Config, req.Have)
	}
	if err != nil {
		return wire.FindingsResponse{}, err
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
		var keys []string
		for _, l := range s.lists {
			switch {
			case !l.covers(file):
			case is.Hides:
				keys = append(keys, listedPrefix+l.Name)
				message = "a cspell comment hides words in a file that has listed words: take it out"
			case is.IsFlagged && l.holds(is.Text):
				keys = append(keys, listedPrefix+l.Name)
			}
		}
		// A comment in a file with no listed words is the project's to write.
		if len(keys) == 0 && !is.Hides {
			keys = []string{entryKey}
		}
		for _, key := range keys {
			out = append(out, wire.Finding{Key: key, Message: message, Path: file, Line: max(is.Row, 0),
				Column: max(is.Col, 0), Severity: wire.SeverityError})
		}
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
