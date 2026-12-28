package main

import (
	"bytes"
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
)

// Stylelint provides plan, entries, findings and build. It has no rank: a rule's options name no scale.
type Stylelint struct{ plugin.Unsupported }

// configNames are the files of a project root Stylelint reads a config from and this plugin takes. A TypeScript
// config and package.json's "stylelint" key are not taken.
var configNames = []string{
	".stylelintrc", ".stylelintrc.json", ".stylelintrc.yaml", ".stylelintrc.yml",
	".stylelintrc.js", ".stylelintrc.mjs", ".stylelintrc.cjs",
	"stylelint.config.js", "stylelint.config.mjs", "stylelint.config.cjs",
}

const (
	probeName  = "gragas-probe.css"
	reportName = "gragas-report.json"
	// builtName is the file build writes for a package, and builtPath where the root's lies in the project.
	builtName  = "stylelint.config.mjs"
	presetsDir = ".gragas/presets/stylelint"
	builtPath  = presetsDir + "/" + builtName
)

// beyond matches an import or a require of a file by a relative or absolute specifier. The plan places the one config,
// so such a specifier names a file that is not there.
var beyond = regexp.MustCompile(`(?:\bfrom|\bimport|\brequire)\s*\(?\s*["']((?:\.{1,2}/|/)[^"']*)["']`)

// configPath is the path of the one config of the request, "" where it has none. A package.json beside it is placed
// for Node's reading of the config's module type and is no config of Stylelint's here.
func configPath(config []wire.Config) (string, error) {
	return configAt(config, func(p string) bool { return slices.Contains(configNames, p) })
}

// builtOrRoot takes a config of the project root, and the file build writes at any depth: the built files are read
// back each at its package's path.
func builtOrRoot(p string) bool { return slices.Contains(configNames, p) || path.Base(p) == builtName }

// configAt is configPath with the paths that are taken as a config.
func configAt(config []wire.Config, takes func(string) bool) (string, error) {
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return "", err
	}
	name := ""
	for i, c := range config {
		at := fmt.Sprintf("/config/%d/path", i)
		switch {
		case c.Path == "package.json":
			continue
		case !takes(c.Path):
			return "", plugin.Refusedf(at, "this plugin does not read %s as Stylelint's config", c.Path)
		case name != "":
			return "", plugin.Refusedf(at, "Stylelint reads one config, and %s is a second", c.Path)
		case c.Data == nil:
			return "", plugin.Refusedf(at, "%s came with no bytes (a file over 1 MiB)", c.Path)
		}
		if m := beyond.FindStringSubmatch(c.Data.Text()); m != nil {
			return "", plugin.Refusedf(fmt.Sprintf("/config/%d/data", i), "the config %s imports %q, and the plan places only the config", c.Path, m[1])
		}
		name = c.Path
	}
	return name, nil
}

func source(target wire.Target) error {
	if target != "source" {
		return plugin.Unsupportedf("this plugin serves the source target, not %s", target)
	}
	return nil
}

// Plan prints the config for a probe file, and a run then checks with what was printed (printed.go). The run writes the
// JSON report to a file: the command line writes a report to stderr, where anything else Node prints would be mixed
// into it.
func (Stylelint) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if err := source(req.Target); err != nil {
		return wire.PlanResponse{}, err
	}
	// A config read is of a built file below the root too; a run takes the project's root config alone.
	read := configPath
	if req.For == wire.ForConfig {
		read = func(config []wire.Config) (string, error) { return configAt(config, builtOrRoot) }
		// gragas plans compare's print of the built files with all of them: the first, the root's, is printed.
		notBuilt := func(one wire.Config) bool { return !strings.HasPrefix(one.Path, presetsDir+"/") }
		if len(req.Config) > 0 && !slices.ContainsFunc(req.Config, notBuilt) {
			req.Config = req.Config[:1]
		}
	}
	name, err := read(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if req.Round < 0 || req.Round > 2 || (req.Round > 0 && (req.For != wire.ForRun || name == "")) {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done", req.Round)
	}
	if name == "" {
		// Stylelint has no rule on without a config, and refuses to run without one.
		if req.For == wire.ForConfig {
			return wire.PlanResponse{Final: true, Steps: []wire.Step{}}, nil
		}
		return wire.PlanResponse{}, plugin.Refusedf("/body/config", "Stylelint has no config to run with")
	}
	if req.For == wire.ForConfig {
		run := &wire.Run{Program: "stylelint", Level: wire.LevelIsolated}
		// The probe lies beside the config, as a package's stylesheet does.
		probe := path.Join(path.Dir(name), probeName)
		run.Place = []wire.File{{Path: probe, Data: wire.Bytes{Data: []byte{}}}}
		run.Argv = []string{"--print-config", "{scratch}/" + probe, "--config", "{scratch}/" + name}
		steps := []wire.Step{{Run: run}}
		// The print resolves extends, so a config that names the built file needs it beside it: gragas places what a
		// read step found.
		if _, text := ownData(req.Config, name); strings.Contains(text, builtPath) {
			steps = append([]wire.Step{{Read: &wire.Read{Glob: builtPath}}}, steps...)
		}
		return wire.PlanResponse{Final: true, Steps: steps}, nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a stylesheet to check")
	}
	at, text := ownData(req.Config, name)
	built := isBuilt(name, text)
	if !built {
		if namesBuilt(name, text) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "%s extends a file under %s/, and a findings run is given the config and its fixtures alone, "+
				"so those rules are not there: run it with the built file as the config, or check the project with Stylelint itself", name, presetsDir)
		}
		if err := overridden(name, text, at); err != nil {
			return wire.PlanResponse{}, err
		}
	}
	own := []string{name, reportName, probeName, wrapperName, printedName}
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		if err := plugin.RefuseUnsafePath(0, f); err != nil {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		}
		if slices.ContainsFunc(own, func(o string) bool { return strings.EqualFold(f, o) }) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is a file of the run's own", f)
		}
		if strings.ContainsAny(f, "{}") {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q holds a brace, which no word of a command may hold", f)
		}
	}
	if built {
		if req.Round != 0 {
			return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done", req.Round)
		}
		return checked(name, nil, req.Fixtures), nil
	}
	// The config is printed first, and round 1 checks with what was printed.
	if req.Round == 0 {
		return wire.PlanResponse{Steps: []wire.Step{{Run: printing(name)}}}, nil
	}
	return checking(req, name), nil
}

// printed is what `--print-config` writes: Stylelint has resolved extends and made each rule null, or a list of its
// primary option and its secondary ones.
type printed struct {
	Rules           map[string]json.RawMessage `json:"rules"`
	DefaultSeverity string                     `json:"defaultSeverity"`
	Directives      json.RawMessage            `json:"reportDescriptionlessDisables"`
}

// Entries is one entry for each rule the printed config names: off where it is null, and otherwise its primary option
// as the value, the secondary ones but severity as the options.
func (Stylelint) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if err := source(req.Target); err != nil {
		return wire.EntriesResponse{}, err
	}
	name, err := configAt(req.Config, builtOrRoot)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	out := wire.EntriesResponse{Entries: []wire.Entry{}}
	if name == "" {
		return out, nil
	}
	at, text := ownData(req.Config, name)
	// A built file's overrides are read from the file; of any other config they must set no rule.
	every, overrides, err := builtLayers(name, text)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	if !isBuilt(name, text) {
		if err := overridden(name, text, at); err != nil {
			return wire.EntriesResponse{}, err
		}
	}
	// `entries` has no wrapper, so of a JavaScript config there is nothing to walk.
	if !javascript(name) {
		if _, why := underExtends(nil, req.Config, name); why != "" {
			return wire.EntriesResponse{}, plugin.Refusedf(at, "%s", why)
		}
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of Stylelint with the config in what was gathered")
	}
	if run.Exit == nil || *run.Exit != 0 || run.Stdout == nil || (run.Cut != nil && *run.Cut) {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "Stylelint did not print the config: %s", said(run, req.Scratch))
	}
	var doc printed
	if err := json.Unmarshal(run.Stdout.Raw(), &doc); err != nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "Stylelint printed no config: %v", err)
	}
	if err := hiding(run.Stdout.Raw(), at); err != nil {
		return wire.EntriesResponse{}, err
	}
	// Where the file has overrides, the print holds those the probe is among, so what holds in every file is the file's own.
	if len(overrides) > 0 {
		doc.Rules, doc.Directives = every.Rules, every.Directives
	}
	entries, err := readEntries(doc.Rules, doc.Directives, doc.DefaultSeverity)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	out.Entries, err = excepted(entries, overrides, doc.DefaultSeverity)
	return out, err
}

// entry is one rule of the printed config. An empty list is what Stylelint writes for a rule it does not have.
func entry(key string, raw json.RawMessage, def string) (wire.Entry, error) {
	if string(bytes.TrimSpace(raw)) == "null" {
		return wire.Entry{Key: key}, nil
	}
	var setting []json.RawMessage
	if err := json.Unmarshal(raw, &setting); err != nil || len(setting) == 0 || len(setting) > 2 {
		return wire.Entry{}, plugin.Unreadablef("/have", "the rule %s is not one Stylelint has, or its setting is not a list of one or two", key)
	}
	e := wire.Entry{Key: key, On: true, Value: setting[0]}
	severity := def
	if len(setting) == 2 && string(setting[1]) != "null" {
		var secondary map[string]json.RawMessage
		if err := json.Unmarshal(setting[1], &secondary); err != nil {
			return wire.Entry{}, plugin.Unreadablef("/have", "the secondary options of %s are no object", key)
		}
		if s, ok := secondary["severity"]; ok {
			if err := json.Unmarshal(s, &severity); err != nil {
				return wire.Entry{}, plugin.Unreadablef("/have", "the severity of %s is no word", key)
			}
			delete(secondary, "severity")
		}
		if len(secondary) > 0 {
			options, err := json.Marshal(secondary)
			if err != nil {
				return wire.Entry{}, plugin.Bugf("the options of %s did not encode: %v", key, err)
			}
			e.Options = options
		}
	}
	switch severity {
	case "", "error":
		e.Severity = wire.SeverityError
	case "warning":
		e.Severity = wire.SeverityWarning
	default:
		return wire.Entry{}, plugin.Unreadablef("/have", "the severity %q of %s is neither error nor warning", severity, key)
	}
	return e, nil
}

// result is one file's object of the JSON formatter.
type result struct {
	Source                string            `json:"source"`
	Ignored               bool              `json:"ignored"`
	InvalidOptionWarnings []json.RawMessage `json:"invalidOptionWarnings"`
	ParseErrors           []json.RawMessage `json:"parseErrors"`
	Warnings              []struct {
		Line     int    `json:"line"`
		Column   int    `json:"column"`
		Rule     string `json:"rule"`
		Severity string `json:"severity"`
		Text     string `json:"text"`
	} `json:"warnings"`
}

// Findings reads the report file. Every fixture must be in it, checked, with no parse error and no option of the
// config refused: a rule that did not run reports nothing, so its silence would read as a clean file.
func (Stylelint) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	if _, err := configPath(req.Config); err != nil {
		return wire.FindingsResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	if why := configHides(req); why != "" {
		return notRun(why), nil
	}
	// 0 is a clean run and 2 one with problems; 1, 64 and 78 are a run that did not check.
	if run.Exit == nil || (*run.Exit != 0 && *run.Exit != 2) {
		return notRun("Stylelint did not check: " + said(run, req.Scratch)), nil
	}
	if run.Cut != nil && *run.Cut {
		return notRun("Stylelint's report was cut short, so it is not the whole check"), nil
	}
	var results []result
	if len(run.Files) != 1 || json.Unmarshal(run.Files[0].Data.Data, &results) != nil {
		return notRun("Stylelint wrote no report: " + said(run, req.Scratch)), nil
	}
	seen := map[string]bool{}
	out := []wire.Finding{}
	for _, r := range results {
		p, ok := relative(r.Source, req.Scratch)
		if !ok || !slices.Contains(req.Fixtures, p) {
			return notRun(fmt.Sprintf("Stylelint reported %s, which is not a fixture", scratch.Text(r.Source, req.Scratch))), nil
		}
		if r.Ignored {
			return notRun(fmt.Sprintf("the config has Stylelint ignore %s", p)), nil
		}
		if len(r.InvalidOptionWarnings) > 0 {
			return notRun("Stylelint refused an option of the config, so that rule did not run"), nil
		}
		if len(r.ParseErrors) > 0 {
			return notRun(fmt.Sprintf("Stylelint reported a parse error, so part of %s was not checked", p)), nil
		}
		seen[p] = true
		for _, w := range r.Warnings {
			severity := wire.SeverityError
			if w.Severity == "warning" {
				severity = wire.SeverityWarning
			}
			for _, key := range keys(w.Rule, w.Text) {
				out = append(out, wire.Finding{Key: key, Message: w.Text, Path: p, Line: w.Line, Column: w.Column, Severity: severity})
			}
		}
	}
	for _, f := range req.Fixtures {
		if !seen[f] {
			return notRun(fmt.Sprintf("Stylelint's report does not hold %s", f)), nil
		}
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// configHides says why the run is not to be taken, "" where the printed config holds the project's and was run.
func configHides(req wire.FindingsRequest) string {
	runs := runsOf(req.Have)
	if name, err := configPath(req.Config); err == nil && name != "" && len(runs) == 1 {
		if _, text := ownData(req.Config, name); isBuilt(name, text) {
			return ""
		}
	}
	if len(runs) == 0 {
		return unchecked(nil, req.Config, req.Scratch)
	}
	if why := unchecked(&runs[0], req.Config, req.Scratch); why != "" {
		return why
	}
	want := 2
	if namesPackage(&runs[0], req.Config) {
		if len(req.Fixtures) > mostPrints {
			return tooMany(len(req.Fixtures))
		}
		prints := runs[1:min(len(runs), 1+len(req.Fixtures))]
		if why := differs(&runs[0], prints, req.Fixtures, req.Scratch); why != "" {
			return why
		}
		want += len(req.Fixtures)
	}
	if len(runs) != want {
		return "Stylelint did not check with the printed config"
	}
	return ""
}

// settings is the config of entries that all hold in the same files: a rule off is null, and a rule on is its value
// (true where the entry has none) with its options and severity. A plugin's rule, whose key holds a slash, is refused:
// no install covers its package. It answers the parts on trial that the config does not hold, too.
func settings(entries []wire.PresetEntry) (map[string]any, []wire.NotDone, error) {
	rules := map[string]any{}
	config := map[string]any{"rules": rules}
	shared := map[string][]part{}
	plain := map[string]bool{}
	seen := map[string]bool{}
	for i, e := range entries {
		at := fmt.Sprintf("/entries/%d", i)
		if err := source(e.Target); err != nil {
			return nil, nil, err
		}
		if strings.Contains(e.Key, "/") {
			return nil, nil, plugin.Refusedf(at+"/key", "the rule %q is a Stylelint plugin's, and the built file loads none", e.Key)
		}
		if seen[e.Key] {
			return nil, nil, plugin.Refusedf(at+"/key", "the rule %q is set twice", e.Key)
		}
		seen[e.Key] = true
		if e.Key == directives {
			if e.Trial {
				e.Severity = wire.SeverityWarning
			}
			setting, err := writeDirectives(i, e)
			if err != nil {
				return nil, nil, err
			}
			config[directives] = setting
			continue
		}
		if rule, _, ok := splitPart(e.Key); ok {
			p, err := readPart(i, e)
			if err != nil {
				return nil, nil, err
			}
			shared[rule] = append(shared[rule], p)
			continue
		}
		if strings.Contains(e.Key, ":") {
			return nil, nil, plugin.Refusedf(at+"/key", "%q takes no name: the rules set one part at a time are %v", e.Key, slices.Sorted(maps.Keys(sharedRules)))
		}
		plain[e.Key] = true
		if e.Off {
			rules[e.Key] = nil
			continue
		}
		value := e.Value
		if len(value) == 0 {
			value = wire.Value("true")
		}
		if string(value) == "null" {
			return nil, nil, plugin.Refusedf(at+"/value", "the value null switches %s off, and the entry is on", e.Key)
		}
		secondary := map[string]json.RawMessage{}
		if len(e.Options) > 0 {
			if err := json.Unmarshal(e.Options, &secondary); err != nil || secondary == nil {
				return nil, nil, plugin.Refusedf(at+"/options", "the options of %s are Stylelint's secondary options, an object", e.Key)
			}
		}
		if _, ok := secondary["severity"]; ok {
			return nil, nil, plugin.Refusedf(at+"/options/severity", "the severity of %s is the entry's, not an option", e.Key)
		}
		severity := e.Severity
		// a rule on trial warns
		if e.Trial {
			severity = wire.SeverityWarning
		}
		switch severity {
		case "":
		case wire.SeverityError, wire.SeverityWarning:
			secondary["severity"] = json.RawMessage(`"` + string(severity) + `"`)
		default:
			return nil, nil, plugin.Refusedf(at+"/severity", "Stylelint has no severity %q", severity)
		}
		if len(secondary) == 0 {
			rules[e.Key] = []any{json.RawMessage(value)}
		} else {
			rules[e.Key] = []any{json.RawMessage(value), secondary}
		}
	}
	merged, missed, err := writeShared(shared)
	if err != nil {
		return nil, nil, err
	}
	for _, rule := range slices.Sorted(maps.Keys(merged)) {
		if plain[rule] {
			return nil, nil, plugin.Refusedf("/entries", "%s is set whole and by named parts, and one setting cannot be both", rule)
		}
		rules[rule] = merged[rule]
	}
	return config, missed, nil
}

// written is the text of a built file: the mark on the first line, then the config as a module.
func written(mark string, config map[string]any) (string, error) {
	if strings.ContainsAny(mark, "\r\n\u2028\u2029") {
		return "", plugin.Refusedf("/mark", "the mark is one line")
	}
	body, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return "", plugin.Refusedf("/packages", "an entry's value is no JSON: %v", err)
	}
	if err := refuseProto(body); err != nil {
		return "", err
	}
	head := ""
	if mark != "" {
		head = "// " + mark + "\n"
	}
	return head + "export default " + string(body) + ";\n", nil
}

// refuseProto refuses the key __proto__ anywhere in the config to write: in a JavaScript object literal it sets the
// object's prototype and is no key.
func refuseProto(body []byte) error {
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return plugin.Bugf("the config to write did not decode: %v", err)
	}
	if hasProto(v) {
		return plugin.Refusedf("/packages", "no key may be __proto__: the written JavaScript would read it as the object's prototype")
	}
	return nil
}

func hasProto(v any) bool {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			if k == "__proto__" || hasProto(x) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(t, hasProto)
	}
	return false
}

func notRun(why string) wire.FindingsResponse {
	return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}
}

// said is how a run ended: its exit code and the first line it wrote to stderr.
func said(run *wire.Result, dir string) string {
	why := "no exit code"
	if run.Exit != nil {
		why = fmt.Sprintf("exit %d", *run.Exit)
	}
	if run.Stderr != nil {
		if line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n"); line != "" {
			why += ": " + scratch.Text(line, dir)
		}
	}
	return why
}

// relative is a reported path relative to the scratch folder, and false for one that leaves it.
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
