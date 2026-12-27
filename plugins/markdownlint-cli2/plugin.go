package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Markdownlint provides plan, entries, findings, build and compare. It has no rank: a rule's options are not ordered.
type Markdownlint struct{ plugin.Unsupported }

const (
	program = "markdownlint-cli2"
	// runName is the config the plan places and names by --config: it turns the JSON formatter on, and names the
	// project's main config when the tool would not find it by its name. The project's own config merges over it.
	runName = "run.gragas.markdownlint-cli2.jsonc"
	// report is the file markdownlint-cli2-formatter-json writes in the folder the tool runs in.
	reportName = "markdownlint-cli2-results.json"
	// presetName is the file build writes, the one the manifest places and its setting names.
	presetName = "shared.markdownlint.jsonc"
	// noFile is a glob that matches nothing, for the round that only loads the config.
	noFile = "gragas-none-*.md"
)

// runConfig is the text of runName.
func runConfig(file string) string {
	run := map[string]any{"outputFormatters": [][]string{{"markdownlint-cli2-formatter-json"}}}
	if file != "" {
		run["config"] = map[string]string{"extends": "./" + file}
	}
	b, _ := json.Marshal(run)
	return string(b) + "\n"
}

// Plan is one round:
//
//	config: markdownlint-cli2 over no file, so a config the tool will not load is told apart
//	run:    markdownlint-cli2 over each fixture, named literally, collecting its JSON report
//
// --no-globs keeps a config's own globs from adding files to the run. Where the config extends the built file and it
// was not given, the config's plan reads it first; gragas hands a run no read, so a run of such a config is refused.
func (Markdownlint) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	run := &wire.Run{Program: program, Level: wire.LevelIsolated,
		Argv:  []string{"--config", "{scratch}/" + runName, "--no-globs"},
		Place: []wire.File{{Path: runName, Data: wire.Bytes{Data: []byte(runConfig(s.file))}}}}
	if req.For == wire.ForConfig {
		run.Argv = append(run.Argv, noFile)
		return s.planned(run), nil
	}
	if s.unlisted != nil {
		return wire.PlanResponse{}, s.unlisted
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to check")
	}
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		if err := plugin.RefuseUnsafePath(0, f); err != nil {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		}
		base := strings.ToLower(path.Base(f))
		if slices.Contains(discovered, base) || base == "package.json" || strings.EqualFold(f, runName) || strings.EqualFold(f, reportName) ||
			slices.ContainsFunc(s.names, func(n string) bool { return strings.EqualFold(n, f) }) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q has the name of a file markdownlint reads as config or the run writes", f)
		}
		// A leading colon tells markdownlint-cli2 the argument is a file's name, not a glob.
		run.Argv = append(run.Argv, ":"+f)
	}
	run.Collect = []string{reportName}
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
}

// planned is the plan of the config's run, with the built file read before it where the config extends that file and it
// was not given: the read hands entries its text, and gragas puts it beside the config for the run.
func (s settings) planned(run *wire.Run) wire.PlanResponse {
	steps := []wire.Step{{Run: run}}
	if s.unlisted != nil {
		steps = append([]wire.Step{{Read: &wire.Read{Glob: builtPath}}}, steps...)
	}
	return wire.PlanResponse{Final: true, Steps: steps}
}

// withBuilt is the settings of a config that extends the built file, with the text a read found of it under the
// project's own.
func withBuilt(config []wire.Config, have []wire.Result) (settings, error) {
	for _, r := range have {
		if r.Kind != wire.KindRead || len(r.Files) == 0 {
			continue
		}
		s, err := readConfig(append(slices.Clone(config), wire.Config{Path: builtPath, Data: &r.Files[0].Data}))
		if err != nil {
			return s, plugin.Unreadablef("/config/0/data", "the config extends %s, which is not read: %s", builtPath, why(err))
		}
		return s, nil
	}
	return settings{}, plugin.Unreadablef("/config/0/data", "the config extends %s, which is not among the tracked files of its folder: add it to git", builtPath)
}

// Entries are markdownlint's rules, each keyed by its MD number, as the config leaves them: all on unless "default"
// or a key turns one off. A rule's options are the rest of its object. The config round's run must have loaded the
// config, or the entries are unreadable.
func (Markdownlint) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err == nil && s.unlisted != nil {
		s, err = withBuilt(req.Config, req.Have)
	}
	if err != nil {
		// entries has no refusal: a config the plugin does not take is one it cannot read
		var refused *wire.Error
		if errors.As(err, &refused) && refused.Code == wire.CodeRefused {
			err = plugin.Unreadablef(refused.Path, "%s", refused.Message)
		}
		return wire.EntriesResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of markdownlint-cli2 with the config in what was gathered")
	}
	if exit := exitOf(run); exit != 0 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "markdownlint-cli2 did not load the config: %s", failure(run, exit, req.Scratch))
	}
	states := effective(s.rules)
	out := make([]wire.Entry, 0, len(states))
	for id, st := range states {
		e := wire.Entry{Key: id, On: st.on}
		if st.on {
			e.Severity = severity(st.warning)
			if len(st.options) > 0 {
				b, err := json.Marshal(st.options)
				if err != nil {
					return wire.EntriesResponse{}, plugin.Refusedf("/config", "the options of %s are not JSON", id)
				}
				e.Options = b
			}
		}
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b wire.Entry) int { return strings.Compare(a.Key, b.Key) })
	return wire.EntriesResponse{Entries: out}, nil
}

func severity(warning bool) wire.Severity {
	if warning {
		return wire.SeverityWarning
	}
	return wire.SeverityError
}

// issue is one finding of the JSON report: the fields the plugin reads.
type issue struct {
	FileName        string   `json:"fileName"`
	LineNumber      int      `json:"lineNumber"`
	RuleNames       []string `json:"ruleNames"`
	RuleDescription string   `json:"ruleDescription"`
	RuleInformation string   `json:"ruleInformation"`
	ErrorDetail     string   `json:"errorDetail"`
	ErrorRange      []int    `json:"errorRange"`
	Severity        string   `json:"severity"`
}

// Findings reads the run's JSON report: each issue is keyed by its rule's MD number. A run that did not exit 0 or
// 1 with a report did not run, and neither did one that reports a file that is no fixture.
func (Markdownlint) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	run := lastRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	if run.Cut != nil && *run.Cut {
		return notRun("markdownlint-cli2's output was cut short, so it is not the whole run")
	}
	exit := exitOf(run)
	i := slices.IndexFunc(run.Files, func(f wire.File) bool { return f.Path == reportName })
	if (exit != 0 && exit != 1) || i < 0 {
		return notRun(failure(run, exit, req.Scratch))
	}
	var issues []issue
	if err := json.Unmarshal(run.Files[i].Data.Data, &issues); err != nil || issues == nil {
		return notRun("markdownlint-cli2's report is not a JSON list")
	}
	if !linted(run, len(req.Fixtures)) {
		return notRun(fmt.Sprintf("markdownlint-cli2 did not say it linted %d files, the number named", len(req.Fixtures)))
	}
	out := []wire.Finding{}
	for _, is := range issues {
		if len(is.RuleNames) == 0 || !slices.Contains(req.Fixtures, is.FileName) {
			return notRun(fmt.Sprintf("markdownlint-cli2 reported a finding at %s, which is no fixture, or one with no rule", scratch.Text(is.FileName, req.Scratch)))
		}
		f := wire.Finding{Key: is.RuleNames[0], Message: is.RuleDescription, Path: is.FileName, Line: max(is.LineNumber, 0),
			Severity: severity(is.Severity == "warning"), URL: is.RuleInformation}
		if is.ErrorDetail != "" {
			f.Message += ": " + is.ErrorDetail
		}
		if len(is.ErrorRange) > 0 {
			f.Column = max(is.ErrorRange[0], 0)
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
		return strings.Compare(a.Key, b.Key)
	})
	if exit == 1 && len(out) == 0 {
		why := "markdownlint-cli2 exited 1 and its report lists no issue"
		if run.Stderr != nil {
			if line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n"); line != "" {
				why += ": " + scratch.Text(line, req.Scratch)
			}
		}
		return notRun(why)
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// linted reports whether the run printed that it linted exactly that many files.
func linted(run *wire.Result, files int) bool {
	if run.Stdout == nil {
		return false
	}
	want := fmt.Sprintf("Linting: %d files", files)
	if files == 1 {
		want = "Linting: 1 file"
	}
	return slices.Contains(strings.Split(string(run.Stdout.Data), "\n"), want)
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
	why := fmt.Sprintf("markdownlint-cli2 exited %d and gave no report", exit)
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

// markGenerated is the mark when the request names none.
const markGenerated = "Generated by gragas from the rulebook. Regenerate it, never change it by hand."

// rulesFile is the text of the shared rules file: the mark in its first line, then "default": false and each entry, so
// it turns on what an entry names and no other rule. A project's own config names it by extends and holds its own
// changes alone.
func rulesFile(mark string, entries []wire.PresetEntry) (string, error) {
	ids, _ := ruleTable()
	rules := map[string]any{"default": false}
	for i, e := range entries {
		at := fmt.Sprintf("/entries/%d", i)
		if !slices.Contains(ids, e.Key) {
			return "", plugin.Refusedf(at+"/key", "%s is no rule of markdownlint 0.42.0: a key is an MD number", e.Key)
		}
		if given(e.Value) {
			return "", plugin.Refusedf(at+"/value", "a markdownlint rule has no value beside its options, and the plugin writes none of %s", e.Key)
		}
		options := map[string]any{}
		if given(e.Options) {
			if err := json.Unmarshal(e.Options, &options); err != nil {
				return "", plugin.Refusedf(at+"/options", "the options of %s are not a mapping", e.Key)
			}
			for _, k := range []string{"enabled", "severity"} {
				if _, set := options[k]; set {
					return "", plugin.Refusedf(at+"/options", "%s of %s is the entry's to set, not an option's", k, e.Key)
				}
			}
		}
		// A trial entry reports and does not block.
		if e.Trial && e.Severity == wire.SeverityError {
			e.Severity = wire.SeverityWarning
		}
		switch {
		case e.Off:
			rules[e.Key] = false
		case e.Severity == wire.SeverityWarning && len(options) > 0:
			options["severity"] = "warning"
			rules[e.Key] = options
		case e.Severity == wire.SeverityWarning:
			rules[e.Key] = "warning"
		case e.Severity != wire.SeverityError:
			return "", plugin.Refusedf(at+"/severity", "markdownlint has error and warning, and %s asks %q", e.Key, e.Severity)
		case len(options) > 0:
			rules[e.Key] = options
		default:
			rules[e.Key] = true
		}
	}
	if mark == "" {
		mark = markGenerated
	}
	// The mark is a line comment, which a line break would end.
	if strings.ContainsFunc(mark, func(r rune) bool { return r < 0x20 || r == 0x7f || r == 0x2028 || r == 0x2029 }) {
		return "", plugin.Refusedf("/mark", "the mark is written as a comment on one line, and holds a control character")
	}
	b, err := json.MarshalIndent(rules, "", "  ")
	if err != nil {
		return "", plugin.Bugf("the preset does not marshal: %v", err)
	}
	return "// " + mark + "\n" + string(b) + "\n", nil
}
