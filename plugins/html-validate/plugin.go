package main

import (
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

// HTMLValidate provides plan, entries, findings and build. It has no rank: a rule's options name no scale.
type HTMLValidate struct{ plugin.Unsupported }

// configNames are the files of a project root html-validate reads a config from and this plugin takes. A flat config
// (html-validate.config.*) is another format, and is not taken.
var configNames = []string{".htmlvalidate.json", ".htmlvalidate.js", ".htmlvalidate.mjs", ".htmlvalidate.cjs"}

const (
	probeName = "gragas-probe.html"
	rootName  = "gragas-htmlvalidate.json"
	// builtName is the file build writes for a package.
	builtName = ".htmlvalidate.mjs"
)

// rootConfig is the config every run names: it takes of, the project's own config or the recommended preset, and says
// root, so html-validate searches no folder for another. A project's config named as it is would be searched past.
func rootConfig(of string) (wire.File, error) {
	body, err := json.Marshal(map[string]any{"root": true, "extends": []string{of}})
	if err != nil {
		return wire.File{}, plugin.Bugf("the config to name did not encode: %v", err)
	}
	return wire.File{Path: rootName, Data: wire.Bytes{Data: body}}, nil
}

// beyond matches an import or a require of a file by a relative or absolute specifier. The plan places the one config,
// so such a specifier names a file that is not there.
var beyond = regexp.MustCompile(`(?:\bfrom|\bimport|\brequire)\s*\(?\s*["']((?:\.{1,2}/|/)[^"']*)["']`)

// configPath is the path of the one config of the request, "" where it has none. A package.json beside it is placed
// for Node's reading of the config's module type and is no config of html-validate's.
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
			return "", plugin.Refusedf(at, "this plugin does not read %s as html-validate's config", c.Path)
		case name != "":
			return "", plugin.Refusedf(at, "this plugin reads one config, and %s is a second", c.Path)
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

// ownData is where the config name stands in the request, and its text.
func ownData(config []wire.Config, name string) (string, string) {
	i := slices.IndexFunc(config, func(c wire.Config) bool { return c.Path == name })
	if i < 0 {
		return "/config", ""
	}
	return fmt.Sprintf("/config/%d/data", i), config[i].Data.Text()
}

// namesBuilt reports whether a project's config extends a built file: of JSON by a text under `extends`, of JavaScript
// by the folder anywhere in it, since the code is not run.
func namesBuilt(config []wire.Config, name string) bool {
	if name == "" {
		return false
	}
	_, text := ownData(config, name)
	if path.Ext(name) != ".json" {
		return strings.Contains(text, presetsDir+"/")
	}
	var doc struct {
		Extends []string `json:"extends"`
	}
	return json.Unmarshal([]byte(text), &doc) == nil &&
		slices.ContainsFunc(doc.Extends, func(one string) bool { return strings.Contains(one, presetsDir+"/") })
}

func source(target wire.Target) error {
	if target != "source" {
		return plugin.Unsupportedf("this plugin serves the source target, not %s", target)
	}
	return nil
}

// Plan prints the config of a probe file, or checks the fixtures. A check of a project's config takes two rounds: the
// config is printed first and judged, and the check takes the printed one. With no config the check takes
// html-validate's recommended preset, in one round.
func (HTMLValidate) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if err := source(req.Target); err != nil {
		return wire.PlanResponse{}, err
	}
	read := configPath
	notBuilt := func(one wire.Config) bool { return !strings.HasPrefix(one.Path, presetsDir+"/") }
	if req.For == wire.ForConfig && len(req.Config) > 0 && !slices.ContainsFunc(req.Config, notBuilt) {
		// gragas plans compare's print of the built files with all of them: the first, the root's, is printed.
		req.Config, read = req.Config[:1], func(config []wire.Config) (string, error) { return configAt(config, builtOrRoot) }
	}
	name, err := read(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	last := 0
	if req.For != wire.ForConfig && name != "" {
		last = 1
	}
	if req.Round > last {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round %d", req.Round, last)
	}
	of := "html-validate:recommended"
	var own []wire.File
	if name != "" {
		of = "./" + name
		if req.For != wire.ForConfig {
			of, own = "./"+wrapperName, []wire.File{wrapped(name)}
		}
	}
	root, err := rootConfig(of)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	place := append([]wire.File{root}, own...)
	printing := &wire.Run{Program: "html-validate", Level: wire.LevelIsolated, Place: append(slices.Clone(place), wire.File{Path: probeName, Data: wire.Bytes{Data: []byte{}}})}
	printing.Argv = []string{"--config", "{scratch}/" + rootName, "--print-config", "{scratch}/" + probeName}
	if req.For == wire.ForConfig {
		steps := []wire.Step{{Run: printing}}
		// The print resolves extends, so a config that names the built file needs it beside it: gragas places what a
		// read step found.
		if namesBuilt(req.Config, name) {
			steps = append([]wire.Step{{Read: &wire.Read{Glob: builtPath}}}, steps...)
		}
		return wire.PlanResponse{Final: true, Steps: steps}, nil
	}
	if namesBuilt(req.Config, name) {
		at, _ := ownData(req.Config, name)
		return wire.PlanResponse{}, plugin.Refusedf(at, "%s extends a file under %s/, and a findings run is given the config and its fixtures alone, "+
			"so those rules are not there: check the project with html-validate itself", name, presetsDir)
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs an HTML file to check")
	}
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		if err := plugin.RefuseUnsafePath(0, f); err != nil {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		}
		if slices.ContainsFunc([]string{name, rootName, wrapperName, printedName}, func(taken string) bool { return strings.EqualFold(f, taken) }) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is a config the run reads", f)
		}
		if asPattern(f) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q has a name that html-validate reads as a pattern, so it would not check that file", f)
		}
		if base := path.Base(f); slices.ContainsFunc(ownFiles, func(own string) bool { return strings.EqualFold(base, own) }) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is named like a config or ignore file of html-validate, which would change the run", f)
		}
	}
	if last == 0 {
		return wire.PlanResponse{Final: true, Steps: checks(rootName, req.Fixtures, []wire.File{root})}, nil
	}
	if req.Round == 0 {
		return wire.PlanResponse{Steps: []wire.Step{{Run: printing}}}, nil
	}
	print := lastRun(req.Have)
	if print == nil {
		return wire.PlanResponse{}, plugin.Unreadablef("/have", "no run of html-validate in what was gathered")
	}
	printed, err := reprinted(print, req.Scratch)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	return wire.PlanResponse{Final: true, Steps: checks(printedName, req.Fixtures, []wire.File{printed})}, nil
}

// ownFiles are the names html-validate looks for in a checked file's folder and every one above it.
var ownFiles = []string{".htmlvalidate.json", ".htmlvalidate.js", ".htmlvalidate.cjs", ".htmlvalidate.mjs", ".htmlvalidateignore"}

// asPattern is true for a name Node's fs.globSync, which html-validate expands every argument with, does not read as
// that name alone (createMatcher in Node's lib/internal/fs/glob.js keeps braces and extglobs on). A brace is also a
// word gragas refuses in a command.
func asPattern(name string) bool {
	return strings.ContainsAny(name, "*?[]{}") ||
		strings.Contains(name, "@(") || strings.Contains(name, "!(") || strings.Contains(name, "+(")
}

// Entries is one entry for each rule of the printed config: its severity, and its options where it has them.
func (HTMLValidate) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if err := source(req.Target); err != nil {
		return wire.EntriesResponse{}, err
	}
	if _, err := configAt(req.Config, builtOrRoot); err != nil {
		return wire.EntriesResponse{}, err
	}
	printed, err := printedConfig(req.Have, req.Scratch)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	var doc struct {
		Rules map[string]json.RawMessage `json:"rules"`
	}
	if err := json.Unmarshal(printed, &doc); err != nil || doc.Rules == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "html-validate printed no config with rules")
	}
	shown, err := configWide(printed)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	out := wire.EntriesResponse{Entries: []wire.Entry{}}
	for _, key := range slices.Sorted(maps.Keys(doc.Rules)) {
		e, err := entry(key, doc.Rules[key])
		if err != nil {
			return wire.EntriesResponse{}, err
		}
		if err := show(&e, shown); err != nil {
			return wire.EntriesResponse{}, err
		}
		out.Entries = append(out.Entries, e)
	}
	return out, nil
}

// printedConfig is what the last run printed as the config.
func printedConfig(have []wire.Result, dir string) ([]byte, error) {
	run := lastRun(have)
	if run == nil {
		return nil, plugin.Unreadablef("/have", "no run of html-validate in what was gathered")
	}
	if run.Exit == nil || *run.Exit != 0 || run.Stdout == nil || (run.Cut != nil && *run.Cut) {
		return nil, plugin.Unreadablef("/have", "html-validate did not print the config: %s", said(run, dir))
	}
	return run.Stdout.Raw(), nil
}

// entry is one rule of the printed config, which holds it as its severity alone or as a list of the severity and its
// options.
func entry(key string, raw json.RawMessage) (wire.Entry, error) {
	var setting []json.RawMessage
	if err := json.Unmarshal(raw, &setting); err != nil {
		setting = []json.RawMessage{raw}
	}
	if len(setting) == 0 || len(setting) > 2 {
		return wire.Entry{}, plugin.Unreadablef("/have", "the setting of %s is not a severity with its options", key)
	}
	e := wire.Entry{Key: key, On: true}
	switch string(setting[0]) {
	case `0`, `"off"`:
		e.On = false
	case `1`, `"warn"`:
		e.Severity = wire.SeverityWarning
	case `2`, `"error"`:
		e.Severity = wire.SeverityError
	default:
		return wire.Entry{}, plugin.Unreadablef("/have", "the severity %s of %s is none of html-validate's", setting[0], key)
	}
	if len(setting) == 2 {
		e.Options = setting[1]
	}
	return e, nil
}

// result is one file's object of the JSON formatter, which names only the files it has a message for.
type result struct {
	FilePath string `json:"filePath"`
	Messages []struct {
		RuleID   string `json:"ruleId"`
		Severity int    `json:"severity"`
		Message  string `json:"message"`
		Line     int    `json:"line"`
		Column   int    `json:"column"`
		RuleURL  string `json:"ruleUrl"`
	} `json:"messages"`
}

// Findings reads the dumps of the tokens and then the report of the check. A clean run prints an empty list.
func (HTMLValidate) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	name, err := configPath(req.Config)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	shown, why := read(req, name)
	if why != "" {
		return notRun(why), nil
	}
	// 1 is a run with errors and also one that failed: the report tells them apart.
	if run.Exit == nil || (*run.Exit != 0 && *run.Exit != 1) {
		return notRun("html-validate did not check: " + said(run, req.Scratch)), nil
	}
	if run.Cut != nil && *run.Cut {
		return notRun("html-validate's report was cut short, so it is not the whole check"), nil
	}
	var results []result
	if run.Stdout == nil || json.Unmarshal(run.Stdout.Raw(), &results) != nil || results == nil {
		return notRun("html-validate printed no report: " + said(run, req.Scratch)), nil
	}
	out := []wire.Finding{}
	for _, r := range results {
		p, ok := relative(r.FilePath, req.Scratch)
		if !ok || !slices.Contains(req.Fixtures, p) {
			return notRun(fmt.Sprintf("html-validate reported %s, which is not a fixture", scratch.Text(r.FilePath, req.Scratch))), nil
		}
		for _, m := range r.Messages {
			// html-validate stops reading a file it cannot parse.
			if m.RuleID == "parser-error" {
				return notRun(fmt.Sprintf("html-validate could not parse %s, so it did not check it: %s", p, m.Message)), nil
			}
			severity := wire.SeverityError
			if m.Severity == 1 {
				severity = wire.SeverityWarning
			}
			out = append(out, wire.Finding{Key: m.RuleID, Message: m.Message, Path: p, Line: m.Line, Column: m.Column, URL: m.RuleURL, Severity: severity})
		}
	}
	if *run.Exit == 1 && len(out) == 0 {
		return notRun("html-validate failed and reported nothing: " + said(run, req.Scratch)), nil
	}
	if shown.why != "" {
		return notRun(shown.why), nil
	}
	return wire.FindingsResponse{Ran: true, Findings: sorted(append(out, shown.comments...))}, nil
}

const noProto = "no key may be __proto__: the written JavaScript would read it as the object's prototype"

// refuseProto refuses the key __proto__ anywhere in the config to write: in a JavaScript object literal it sets the
// object's prototype and is no key.
func refuseProto(body []byte) error {
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return plugin.Bugf("the config to write did not decode: %v", err)
	}
	if hasProto(v) {
		return plugin.Refusedf("/entries", noProto)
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
