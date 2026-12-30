package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// Commitlint provides plan, entries, findings and build.
type Commitlint struct{ plugin.Unsupported }

// formatter is the one program the plugin places: commitlint 21 has no report of its own that a program reads. The
// wasm holds its bytes, so the bundle's digest covers them.
//
//go:embed formatter.mjs
var formatter []byte

const (
	program       = "commitlint"
	entry         = "body-empty"
	presetName    = ".commitlintrc.json"
	formatterName = "gragas-commitlint-formatter.mjs"
)

// imported matches an import, a dynamic import or a require of a file by a relative or an absolute specifier.
var imported = regexp.MustCompile(`(?:\bfrom|\bimport|\brequire)\s*\(?\s*["']((?:\.{1,2}/|/)[^"']*)["']`)

// scripts are the endings of the config files commitlint runs as code.
var scripts = []string{".js", ".cjs", ".mjs", ".ts", ".cts", ".mts"}

// named is whether a value of a data config names a file and no package.
func named(s string) bool {
	return strings.HasPrefix(s, ".") || strings.HasPrefix(s, "/") || strings.HasPrefix(s, "file:") || strings.Contains(s, `\`)
}

// fileIn is the first file a value of a data config names: the value itself, one of its list, or the path or name
// of an object.
func fileIn(v any) string {
	switch v := v.(type) {
	case string:
		if named(v) && strings.TrimPrefix(v, "./") != builtPath {
			return v
		}
	case []any:
		for _, one := range v {
			if f := fileIn(one); f != "" {
				return f
			}
		}
	case map[string]any:
		for _, key := range []string{"path", "name"} {
			if f := fileIn(v[key]); f != "" {
				return f
			}
		}
	}
	return ""
}

// mapping is a data file as one mapping.
func mapping(data []byte) (map[string]any, bool) {
	var doc map[string]any
	return doc, yaml.Unmarshal(data, &doc) == nil
}

// namesBuilt reports whether a config names the file build writes: a script anywhere in its text, since it is not run,
// and a data config under extends.
func namesBuilt(name string, data []byte) bool {
	if slices.Contains(scripts, path.Ext(name)) {
		return strings.Contains(string(data), builtPath)
	}
	doc, _ := mapping(data)
	if base := path.Base(name); base == "package.json" || base == "package.yaml" {
		doc, _ = doc["commitlint"].(map[string]any)
	}
	under, list := doc["extends"].([]any)
	if !list {
		under = []any{doc["extends"]}
	}
	return slices.ContainsFunc(under, func(v any) bool {
		s, ok := v.(string)
		return ok && strings.TrimPrefix(s, "./") == builtPath
	})
}

// elsewhere says why a config file cannot be read from the one file the plan places, empty where it can. A config
// that is code is run behind gragas's block, so only an import of another file of the project stops it. A data
// config is JSON or YAML, and names another file through extends, plugins, parserPreset, formatter or $import.
func elsewhere(name string, data []byte) string {
	if slices.Contains(scripts, path.Ext(name)) {
		if m := imported.FindSubmatch(data); m != nil {
			return fmt.Sprintf("it imports %q, and the run places the config files alone", m[1])
		}
		return ""
	}
	doc, ok := mapping(data)
	if !ok {
		return "it is not one JSON or YAML mapping"
	}
	switch path.Base(name) {
	case "package.json", "package.yaml":
		own, ok := doc["commitlint"]
		if !ok {
			return ""
		}
		if doc, ok = own.(map[string]any); !ok {
			return "its commitlint key is not a mapping"
		}
	}
	for _, key := range []string{"extends", "plugins", "parserPreset", "formatter", "$import"} {
		if f := fileIn(doc[key]); f != "" {
			return fmt.Sprintf("%s names the file %q, and the run places the config files alone", key, f)
		}
	}
	return ""
}

// placed are the config files as a run places them. One with no bytes, one at a path that leaves the project, and
// one that needs another file are refused: a config that is not read is never taken for no config.
func placed(config []wire.Config, refuse func(string, string, ...any) error) ([]wire.File, error) {
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return nil, refuse("/config", "%v", err)
	}
	files := []wire.File{}
	for i, c := range config {
		at := fmt.Sprintf("/config/%d", i)
		if c.Data == nil {
			return nil, refuse(at, "%s came with no bytes, so the config is not read", c.Path)
		}
		if why := elsewhere(c.Path, c.Data.Raw()); why != "" {
			return nil, refuse(at+"/data", "%s: %s", c.Path, why)
		}
		files = append(files, wire.File{Path: c.Path, Data: *c.Data})
	}
	return files, nil
}

// commitlint is one run of the tool. gragas has the config files in the scratch folder already and lets no step
// place a file where one is, so place holds the plugin's own files alone. The built file alone, as a run of cases is
// given it, lies where commitlint looks for no config, so it is named.
func commitlint(config, place []wire.File, argv ...string) *wire.Run {
	if len(config) > 0 && config[0].Path == builtPath {
		argv = append(argv, "--config", "{scratch}/"+builtPath)
	}
	return &wire.Run{
		Program: program, Level: wire.LevelIsolated, Place: place,
		Argv: append(argv, "--cwd", "{scratch}"),
	}
}

// Plan asks commitlint for the config it resolves, for the entries. For a run it reads each commit message in
// round 0; round 1 asks for the resolved config, then lints each message on stdin. No git history is read.
func (Commitlint) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	// A plan may refuse and may not answer unreadable.
	files, err := placed(req.Config, plugin.Refusedf)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	built := slices.ContainsFunc(files, func(f wire.File) bool { return namesBuilt(f.Path, f.Data.Raw()) })
	if req.For == wire.ForConfig {
		if req.Round != 0 {
			return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
		}
		steps := []wire.Step{{Run: printConfig(files)}}
		// The print resolves extends, so a config that names the built file needs it beside it: gragas places what a
		// read step found.
		if built {
			steps = append([]wire.Step{{Read: &wire.Read{Glob: builtPath}}}, steps...)
		}
		return wire.PlanResponse{Final: true, Steps: steps}, nil
	}
	if built {
		return wire.PlanResponse{}, plugin.Refusedf("/body/config", "the config extends a file under %s/, and a findings run is given the config and its messages alone, "+
			"so those rules are not there: run it with the built file as the config, or check the project with commitlint itself", presetsDir)
	}
	return messages(req, files)
}

func printConfig(config []wire.File) *wire.Run { return commitlint(config, nil, "--print-config=json") }

// messages is the plan of a run over the commit message files.
func messages(req wire.PlanRequest, files []wire.File) (wire.PlanResponse, error) {
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a commit message to check")
	}
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		if plugin.RefuseUnsafePath(0, f) != nil || strings.ContainsAny(f, `*?[]{}\`) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the file %q is not a plain relative path inside the project", f)
		}
		if strings.EqualFold(f, formatterName) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the message %q has the name of a file the run uses", f)
		}
	}
	for i, c := range files {
		if strings.EqualFold(c.Path, formatterName) {
			return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/body/config/%d", i), "the config %q has the name of a file the run uses", c.Path)
		}
	}
	steps := []wire.Step{}
	switch req.Round {
	case 0:
		for _, f := range req.Fixtures {
			steps = append(steps, wire.Step{Read: &wire.Read{Glob: f}})
		}
		return wire.PlanResponse{Steps: steps}, nil
	case 1:
		// A config can pass a message before any rule sees it, so a run asks what it resolves to as well.
		steps = append(steps, wire.Step{Run: printConfig(files)})
		// Every step of a run has one scratch folder, so the first message's step places the formatter for them all.
		place := []wire.File{{Path: formatterName, Data: wire.Bytes{Data: formatter}}}
		for _, f := range req.Fixtures {
			message, ok := read(req.Have, f)
			if !ok {
				return wire.PlanResponse{}, plugin.Unreadablef("/have", "the file %s was asked for and not given", f)
			}
			run := commitlint(files, place, "--format", "{scratch}/"+formatterName)
			place = nil
			run.Stdin = &wire.Bytes{Data: message}
			steps = append(steps, wire.Step{Run: run})
		}
		return wire.PlanResponse{Final: true, Steps: steps}, nil
	}
	return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 1", req.Round)
}

func read(have []wire.Result, file string) ([]byte, bool) {
	for _, r := range have {
		if r.Kind != wire.KindRead {
			continue
		}
		for _, f := range r.Files {
			if f.Path == file {
				return f.Data.Raw(), true
			}
		}
	}
	return nil, false
}

func runsOf(have []wire.Result) []wire.Result {
	runs := []wire.Result{}
	for _, r := range have {
		if r.Kind == wire.KindRun {
			runs = append(runs, r)
		}
	}
	return runs
}

func complete(run wire.Result) bool {
	return run.Exit != nil && run.Stdout != nil && (run.Cut == nil || !*run.Cut)
}

// resolved reads the config commitlint printed: its rules, name to [level, "always" or "never", value], the last
// two optional. A config that sets ignores is refused: a message they match is linted by no rule, and no entry
// says so.
func resolved(out []byte) (map[string][]json.RawMessage, error) {
	var doc struct {
		Rules   map[string][]json.RawMessage `json:"rules"`
		Ignores []json.RawMessage            `json:"ignores"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		return nil, err
	}
	if doc.Rules == nil {
		return nil, fmt.Errorf("the document holds no rules")
	}
	if len(doc.Ignores) > 0 {
		return nil, fmt.Errorf("the config sets ignores, which let a message pass every rule")
	}
	return doc.Rules, nil
}

// entryOf is one rule as an entry. Level 0 is off, 1 a warning, 2 an error; the value is "always" or "never".
func entryOf(name string, rule []json.RawMessage) (wire.Entry, error) {
	e := wire.Entry{Key: name}
	var level int
	if len(rule) == 0 || json.Unmarshal(rule[0], &level) != nil || level < 0 || level > 2 {
		return e, fmt.Errorf("the rule %s has no level of 0, 1 or 2", name)
	}
	if level == 0 {
		return e, nil
	}
	e.On, e.Severity = true, severity(level)
	// The value is the rest of the rule, as the book writes it: ["never"], or ["always", 72].
	rest := rule[1:]
	if len(rest) == 0 {
		rest = []json.RawMessage{json.RawMessage(`"always"`)}
	}
	value, err := json.Marshal(rest)
	e.Value = wire.Value(value)
	return e, err
}

func severity(level int) wire.Severity {
	if level == 1 {
		return wire.SeverityWarning
	}
	return wire.SeverityError
}

// printed is the rules of the config a --print-config run printed. A run that did not exit 0 or printed something
// else is an error, never a config with every rule off.
func printed(run wire.Result) (map[string][]json.RawMessage, error) {
	if !complete(run) || *run.Exit != 0 {
		return nil, fmt.Errorf("commitlint did not print its config")
	}
	rules, err := resolved([]byte(strings.TrimSpace(run.Stdout.Text())))
	if err != nil {
		return nil, fmt.Errorf("commitlint's printed config is not read: %w", err)
	}
	return rules, nil
}

// Entries are the rules of the resolved config, sorted by name, and body-empty as off where no config names it,
// which is commitlint's own default. A config that was not printed or cannot be read is unreadable.
func (Commitlint) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	if _, err := placed(req.Config, plugin.Unreadablef); err != nil {
		return wire.EntriesResponse{}, err
	}
	runs := runsOf(req.Have)
	if len(runs) == 0 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "commitlint did not print its config")
	}
	rules, err := printed(runs[len(runs)-1])
	if err != nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "%v", err)
	}
	if _, ok := rules[entry]; !ok {
		rules[entry] = []json.RawMessage{json.RawMessage("0")}
	}
	out := []wire.Entry{}
	for _, name := range slices.Sorted(maps.Keys(rules)) {
		e, err := entryOf(name, rules[name])
		if err != nil {
			return wire.EntriesResponse{}, plugin.Unreadablef("/have", "%v", err)
		}
		out = append(out, e)
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// report is commitlint 21's report object, as the placed formatter prints it.
type report struct {
	Valid   *bool `json:"valid"`
	Results []struct {
		Errors   []problem `json:"errors"`
		Warnings []problem `json:"warnings"`
	} `json:"results"`
}

type problem struct {
	Level   int    `json:"level"`
	Name    string `json:"name"`
	Message string `json:"message"`
}

// reportOf is the report of a run, and whether the run is one that linted: commitlint exits 0 for a message with no
// error and 1 for one with errors.
func reportOf(run wire.Result) (report, bool) {
	var r report
	if !complete(run) || json.Unmarshal(run.Stdout.Raw(), &r) != nil || r.Valid == nil || len(r.Results) != 1 {
		return r, false
	}
	return r, (*run.Exit == 0 && *r.Valid) || (*run.Exit == 1 && !*r.Valid && len(r.Results[0].Errors) > 0)
}

// Findings reads the resolved config, then one report for each commit message, in the messages' order. A config
// that cannot be read, and a run whose output is not the report, are a check that did not run, never a clean one.
func (Commitlint) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	if _, err := placed(req.Config, plugin.Unreadablef); err != nil {
		return wire.FindingsResponse{}, err
	}
	runs := runsOf(req.Have)
	if len(runs) != 1+len(req.Fixtures) {
		return wire.FindingsResponse{}, plugin.Unreadablef("/have", "not the config's run and one run for each message in what was gathered")
	}
	if _, err := printed(runs[0]); err != nil {
		why := err.Error()
		if !complete(runs[0]) || *runs[0].Exit != 0 {
			why = said(runs[0], req.Scratch)
		}
		return wire.FindingsResponse{Why: why, Findings: []wire.Finding{}}, nil
	}
	out := []wire.Finding{}
	for i, run := range runs[1:] {
		r, ok := reportOf(run)
		if !ok {
			return wire.FindingsResponse{Why: said(run, req.Scratch), Findings: []wire.Finding{}}, nil
		}
		for _, p := range slices.Concat(r.Results[0].Errors, r.Results[0].Warnings) {
			out = append(out, wire.Finding{Key: p.Name, Message: p.Message, Path: req.Fixtures[i], Severity: severity(p.Level)})
		}
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// said is why a run gave no report: its exit and the first line of the tool's own text.
func said(run wire.Result, dir string) string {
	why := "commitlint gave no exit and no report"
	if run.Exit != nil {
		why = fmt.Sprintf("commitlint exited %d without its report", *run.Exit)
	}
	for _, b := range []*wire.Bytes{run.Stderr, run.Stdout} {
		if b == nil {
			continue
		}
		if line, _, _ := strings.Cut(strings.TrimSpace(b.Text()), "\n"); line != "" {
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
