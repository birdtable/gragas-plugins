package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// noConfig is the config that is the tool's defaults: its version alone. The tool answers the same linter set for it
// as when it reads no file. Given a file by name the tool loads none without its version, so a project with no config
// is asked over this one document, written as JSON, which is YAML too.
const noConfig = "{\"version\": \"2\"}\n"

// presetStem is the name of the config a project has none of: the preset's own file, without its extension.
const presetStem = "golangci"

// plug is the declarative plugin of the adapter with the knowledge of the tool that is code: the refusals of a config
// that loads code or is not read as the tool reads it, and the settings blocks of the file in the entries.
type plug struct {
	*declarative.Plugin
}

func newPlugin(adapter []byte) (*plug, error) {
	d, err := declarative.New(adapter)
	if err != nil {
		return nil, err
	}
	return &plug{d}, nil
}

// Plan, for the config read, holds the file to the refusals before anything is run, and asks the run over the tool's
// defaults when the project has no file. Every other plan is planRun's.
func (p *plug) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.For != wire.ForConfig {
		return p.planRun(req)
	}
	if len(req.Config) == 0 {
		step := func(command, name string) wire.Step {
			return wire.Step{Run: &wire.Run{
				Program: "golangci-lint",
				Argv:    []string{command, "--json", "-c", "{scratch}/" + name},
				Place:   []wire.File{{Path: name, Data: wire.Bytes{Data: []byte(noConfig)}}},
			}}
		}
		return wire.PlanResponse{Steps: []wire.Step{step("linters", presetStem+".yml"), step("formatters", presetStem+"-formatters.yml")}, Final: true}, nil
	}
	c := req.Config[0]
	data, ok := configData(req.Gathered, c)
	if !ok {
		// Over 1 MiB the engine sends no bytes: they are read in round 0, and the file is judged in the next.
		if req.Round == 0 {
			return wire.PlanResponse{Steps: []wire.Step{{Read: &wire.Read{Glob: c.Path}}}}, nil
		}
		return wire.PlanResponse{}, plugin.Unreadablef("/have", "the file %s was asked for and not given", c.Path)
	}
	if _, why := settingsOf(c.Path, data); why != "" {
		// The path is a JSON pointer into the request: the config entry for a format refused by its name, and its data
		// for a refusal by its content (C20).
		at := "/config/0/data"
		if !mappingFormat(path.Ext(c.Path)) {
			at = "/config/0"
		}
		return wire.PlanResponse{}, plugin.Refusedf(at, "%s", why)
	}
	if req.Round != 0 {
		// The declarative plan is one round: the run it plans is the second step of a read, so it is asked for as round 0.
		req.Round = 0
	}
	plan, err := p.Plugin.Plan(req)
	if err != nil {
		return plan, err
	}
	// `linters --json` prints no formatter, so a second run asks for them.
	if len(plan.Steps) == 1 && plan.Steps[0].Run != nil {
		second := *plan.Steps[0].Run
		second.Argv = append([]string{"formatters"}, second.Argv[1:]...)
		second.Place = slices.Clone(second.Place)
		plan.Steps = append(plan.Steps, wire.Step{Run: &second})
	}
	// The config is read in the engine's scratch folder, which is no repository, so the mode that counts from one is read
	// on a copy that counts from the working folder. The linters printed are the same.
	return plan, ownCopies(plan.Steps, 0, req.Gathered, true, true)
}

// oldNames are golangci-lint 1's names of linters, each with its name now, as convertAlternativeNames and
// convertStaticcheckLinterNames of golangci-lint 2.15.0 (pkg/commands/internal/migrate) rename them. The tool refuses
// a config that enables an old one as an unknown linter.
var oldNames = map[string]string{
	"gas": "gosec", "goerr113": "err113", "gomnd": "mnd", "gosimple": "staticcheck", "logrlint": "loggercheck",
	"megacheck": "staticcheck", "stylecheck": "staticcheck", "vet": "govet", "vetshadow": "govet",
}

// Preset is the declarative preset: the SDK's writer is asked once, for each entry as it was sent. An entry the tool
// cannot switch on is refused (enable.go). A refusal of the writer points into the one package it was given, whose
// entries are the request's, in order.
func (p *plug) preset(req presetRequest) (presetResponse, error) {
	each := req
	each.Entries = nil
	for i, e := range req.Entries {
		if now, old := oldNames[strings.ToLower(e.Key)]; old {
			return presetResponse{}, plugin.Refusedf(fmt.Sprintf("/entries/%d/key", i), "%q is a linter's name of golangci-lint 1: name %s", e.Key, now)
		}
		if len(e.Rules) == 0 {
			return presetResponse{}, plugin.Refusedf(fmt.Sprintf("/entries/%d/rules", i), "the entry of %s names no rule", e.Key)
		}
		// The options are written into the settings below and true is the linter switched on, so the list is
		// not the place for either and the SDK is not to say they are lost.
		e.Options = nil
		if string(e.Value) == "true" {
			e.Value = nil
		}
		each.Entries = append(each.Entries, e)
	}
	if err := refuseUnknown(req.Entries); err != nil {
		return presetResponse{}, err
	}
	s, err := readSettings(req.Inputs)
	if err != nil {
		return presetResponse{}, err
	}
	if s, err = s.withOptions(req.Entries); err != nil {
		return presetResponse{}, err
	}
	if err := s.refuseUnlisted(req.Entries); err != nil {
		return presetResponse{}, err
	}
	resp, err := p.written(each)
	var we *wire.Error
	if errors.As(err, &we) {
		we.Path = strings.TrimPrefix(we.Path, "/packages/0")
	}
	for i := range resp.Files {
		joined, notes, werr := s.joined(withoutMark(resp.Files[i].Text))
		if werr != nil {
			return presetResponse{}, werr
		}
		resp.Notes = append(resp.Notes, notes...)
		if joined, werr = formattersOn(joined); werr != nil {
			return presetResponse{}, werr
		}
		if werr = s.runnable(joined); werr != nil {
			return presetResponse{}, werr
		}
		if resp.Files[i].Text, werr = withFixedKeys(joined); werr != nil {
			return presetResponse{}, werr
		}
		if breaksLine([]byte(resp.Files[i].Text)) {
			return presetResponse{}, plugin.Refusedf("/inputs/0/data", "%s holds %s", settingsInput, lineBreakWhy)
		}
	}
	return resp, err
}

// written is the SDK's build of one package at the root, which is how the declarative file is written.
func (p *plug) written(req presetRequest) (presetResponse, error) {
	pkg := wire.BuildPackage{Tags: []string{}}
	for _, e := range req.Entries {
		pkg.Entries = append(pkg.Entries, wire.BuildEntry{PresetEntry: e, Files: []string{}, Exempt: []string{}})
	}
	built, err := p.Plugin.Build(wire.BuildRequest{ToolVersion: req.ToolVersion, Mark: req.Mark, Inputs: req.Inputs,
		Packages: []wire.BuildPackage{pkg}})
	if err != nil {
		return presetResponse{}, err
	}
	var resp presetResponse
	for _, f := range built.Files {
		resp.Files = append(resp.Files, presetFile{Path: f.Path, Text: f.Text})
	}
	for _, n := range built.NotDone {
		n.Folders = []string{}
		resp.NotDone = append(resp.NotDone, n)
	}
	return resp, nil
}

// withoutMark is the preset file with the mark line the SDK writes first taken off. The manifest says mark false: the
// file is strict JSON, since gragas merges the project's own project.yml into it and the merge refuses a comment.
func withoutMark(text string) string {
	if first, rest, ok := strings.Cut(text, "\n"); ok && strings.HasPrefix(first, "//") {
		return rest
	}
	return text
}

// configData is the bytes of a config: those the engine gave, or those a read step found.
func configData(g wire.Gathered, c wire.Config) ([]byte, bool) {
	if c.Data != nil {
		return c.Data.Raw(), true
	}
	for _, r := range g.Have {
		if r.Kind != wire.KindRead {
			continue
		}
		for _, f := range r.Files {
			if f.Path == c.Path {
				return f.Data.Raw(), true
			}
		}
	}
	return nil, false
}

// settingsOf is the folded view of the config, or the words of why it is not given to the tool: its format, that it is
// no mapping, that two keys of it are one key to the tool or one is outside ASCII, or that it names a custom linter.
func settingsOf(file string, data []byte) (folded, string) {
	if ext := path.Ext(file); !mappingFormat(ext) {
		return nil, fmt.Sprintf("%s is read by golangci-lint as %s, a format this check does not read", file, strings.TrimPrefix(ext, "."))
	}
	root, err := document(data)
	if err != nil {
		return nil, fmt.Sprintf("%s cannot be read as a mapping: %v", file, err)
	}
	f, err := fold(root)
	if err != nil {
		return nil, err.Error()
	}
	return f, customLinters(f)
}

// mappingFormat is whether ext is the extension of a config whose document is parsed as the tool does: YAML, and JSON,
// which the YAML parser reads. The tool reads a file in other formats too (TOML, HCL, INI and more); one of those is
// not given to the tool.
func mappingFormat(ext string) bool { return ext == ".yml" || ext == ".yaml" || ext == ".json" }

// customLinters is the reason a config names a custom linter, "" when it names none. Anything under
// linters.settings.custom but an empty mapping or a null counts, so a shape the tool might still read as a linter is
// never passed to it.
func customLinters(f folded) string {
	const at = "linters.settings.custom"
	if below := f.firstBelow(at); below != "" {
		return "the config loads custom linters (" + below + ")"
	}
	switch f[at] {
	case nullLeaf, emptyLeaf:
		return ""
	}
	if !f.has(at) {
		return ""
	}
	return "the config has a " + at + " that is not an empty mapping"
}

// writes is each key of a config by which a run would write the project's files: issues.fix rewrites the sources and
// reports only what it could not fix, and go's -mod=mod rewrites go.mod and go.sum. Only a value that says neither is
// taken.
func writes(root *yaml.Node) []string {
	var out []string
	said := func(path ...string) *yaml.Node {
		if n := valueAt(root, path); n != nil && n.Tag != "!!null" {
			return n
		}
		return nil
	}
	if n := said("issues", "fix"); n != nil && (n.Tag != "!!bool" || !strings.EqualFold(n.Value, "false")) {
		out = append(out, "issues.fix makes a run rewrite the sources and leave what it fixed out of the report")
	}
	if n := said("run", "modules-download-mode"); n != nil && (n.Kind != yaml.ScalarNode || !slices.Contains([]string{"", "readonly", "vendor"}, n.Value)) {
		out = append(out, "run.modules-download-mode other than readonly or vendor lets a run write go.mod and go.sum")
	}
	return out
}

// runOnly is the reason a run is not given a config that a read accepts, "" for none: gocritic's ruleguard opens the
// rule files the config names, goheader reads its template's file while the tool's cache holds the path and not the text,
// output.formats writes a file where the config says, and see writes and hides. A list or a scalar
// where a mapping stands on the way to one of these is refused too, since the tool may still read it as one.
func runOnly(root *yaml.Node, f folded) string {
	const ruleguard = "linters.settings.gocritic.settings.ruleguard"
	for _, at := range []string{"linters.settings.gocritic", "linters.settings.gocritic.settings", "linters.settings.goheader", "output", "output.formats", "issues", "run"} {
		if f[at] == otherLeaf {
			return "the config has a " + at + " that is not a mapping"
		}
	}
	if why := append(writes(root), hides(root)...); len(why) > 0 {
		return why[0]
	}
	if below := f.firstBelow(ruleguard); below != "" {
		return "the config names ruleguard rules, which a run does not open (" + below + ")"
	}
	if f[ruleguard] == otherLeaf {
		return "the config has a " + ruleguard + " that is not an empty mapping"
	}
	if at := "linters.settings.goheader.template-path"; f.has(at) {
		return "the config names a header template's file (" + at + "), whose change the tool's kept cache would not see"
	}
	for _, name := range f.under("output.formats") {
		at := "output.formats." + name
		if f[at] == otherLeaf {
			return "the config has a " + at + " that is not a mapping"
		}
		if f.has(at + ".path") {
			return "the config says where a run writes a file (" + at + ".path)"
		}
	}
	return ""
}

// Entries are one for each linter the tool prints, on or off, and one, on, for each settings block of the file that is
// no linter's. An entry holds its settings block in its options, and the entries of a config with no run follow the
// same rule.
func (p *plug) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	var out wire.EntriesResponse
	// Each run's answer is told by its step: linters at 0, formatters at 1.
	var printed []byte
	var second *wire.Result
	ran, said := false, ""
	for _, r := range req.Have {
		switch {
		case r.Kind != wire.KindRun:
		case r.Step == 0:
			printed, ran, said = r.Stdout.Raw(), true, saidBy(r, req.Scratch)
		case r.Step == 1:
			second = &r
		}
	}
	if !ran && second == nil && len(req.Config) > 0 {
		return p.staticEntries(req)
	}
	lin, err := lintersOf(printed, "linters")
	if err != nil {
		return out, plugin.Unreadablef("/have", "%v%s", err, said)
	}
	if second != nil && second.Exit != nil && *second.Exit != 0 {
		return out, plugin.Unreadablef("/have", "golangci-lint formatters failed%s", saidBy(*second, req.Scratch))
	}
	if second == nil || second.Stdout == nil {
		return out, plugin.Unreadablef("/have", "the run of golangci-lint formatters was not given")
	}
	formatters, err := lintersOf(second.Stdout.Raw(), "formatters")
	if err != nil {
		return out, plugin.Unreadablef("/have", "%v%s", err, saidBy(*second, req.Scratch))
	}
	out.Entries = append(slices.Clone(lin), formatters...)
	if len(req.Config) == 0 {
		return out, nil
	}
	data, ok := configData(req.Gathered, req.Config[0])
	if !ok {
		return out, plugin.Unreadablef("/config/0", "the file %s was not given", req.Config[0].Path)
	}
	f, why := settingsOf(req.Config[0].Path, data)
	if why != "" {
		return out, plugin.Unreadablef("/config/0", "%s", why)
	}
	root, err := document(data)
	if err != nil {
		return out, plugin.Unreadablef("/config/0", "%v", err)
	}
	if out.Entries, err = withSettings(lin, root, f); err != nil {
		return out, plugin.Unreadablef("/config/0", "%v", err)
	}
	out.Entries = append(out.Entries, formatters...)
	return out, nil
}

// saidBy is how a run that failed ended and the tool's own error, cut of the scratch folder, short enough for a message.
func saidBy(r wire.Result, dir string) string {
	said := ""
	if r.Exit != nil {
		said = fmt.Sprintf(": it exited %d", *r.Exit)
	}
	if r.Stderr == nil {
		return said
	}
	text := strings.ToValidUTF8(string(r.Stderr.Raw()), "?")
	if dir != "" {
		// A Mac's temporary folder is a link: the tool may print the folder behind it, which holds the name it was given.
		text = scratch.Text(text, "/private"+dir)
	}
	text = errorText(scratch.Text(text, dir))
	if len(text) > mostSaid {
		text = wholeWords(text[:mostSaid+1])
	}
	if text == "" {
		return said
	}
	return said + "; " + text
}

// mostSaid is the most bytes of the tool's error a message about an unread print holds.
const mostSaid = 400

// withSettings gives each entry its linter's settings block, adds an entry, on, for a block that has none, and one for
// each list of linters.exclusions.
func withSettings(entries []wire.Entry, root *yaml.Node, f folded) ([]wire.Entry, error) {
	blocks, excluded, err := settingsBlocks(root)
	if err != nil {
		return nil, err
	}
	linter := map[string]bool{}
	for i, e := range entries {
		linter[e.Key] = true
		entries[i].Options = blocks[e.Key]
	}
	for _, name := range f.under("linters.settings") {
		if !linter[name] {
			entries = append(entries, wire.Entry{Key: name, On: true, Options: blocks[name]})
		}
	}
	for _, key := range slices.Sorted(maps.Keys(excluded)) {
		entries = append(entries, wire.Entry{Key: key, On: true, Options: excluded[key]})
	}
	return entries, nil
}

// lintersOf reads what `golangci-lint linters --json`, or `formatters --json`, printed: one JSON document with nothing after it, an Enabled
// list, and no linter without a name.
func lintersOf(printed []byte, of string) ([]wire.Entry, error) {
	dec := json.NewDecoder(bytes.NewReader(printed))
	var doc struct {
		Enabled  json.RawMessage
		Disabled []struct{ Name string }
	}
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("the %s print is not one JSON document: %v", of, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("the %s print holds more than one document", of)
	}
	var enabled []struct{ Name string }
	if len(doc.Enabled) == 0 || json.Unmarshal(doc.Enabled, &enabled) != nil {
		return nil, fmt.Errorf("the %s print has no Enabled list", of)
	}
	// With no formatter on the tool prints null, and with no linter on an empty list.
	if enabled == nil && of == "linters" {
		return nil, fmt.Errorf("the %s print has no Enabled list", of)
	}
	var out []wire.Entry
	for _, l := range enabled {
		if l.Name == "" {
			return nil, fmt.Errorf("the %s print names one of them with no name", of)
		}
		out = append(out, wire.Entry{Key: l.Name, On: true})
	}
	for _, l := range doc.Disabled {
		if l.Name == "" {
			return nil, fmt.Errorf("the %s print names one of them with no name", of)
		}
		out = append(out, wire.Entry{Key: l.Name, On: false})
	}
	return out, nil
}

// staticEntries answers entries over a config alone, with no run of the tool (the entries of a preset file).
func (p *plug) staticEntries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	var out wire.EntriesResponse
	c := req.Config[0]
	data, ok := configData(req.Gathered, c)
	if !ok {
		return out, plugin.Unreadablef("/config/0", "the file %s was not given", c.Path)
	}
	f, why := settingsOf(c.Path, data)
	if why != "" {
		return out, plugin.Unreadablef("/config/0", "%s", why)
	}
	root, err := document(data)
	if err != nil {
		return out, plugin.Unreadablef("/config/0", "%v", err)
	}
	if out.Entries, err = withSettings(staticEntries(root, f), root, f); err != nil {
		return out, plugin.Unreadablef("/config/0", "%v", err)
	}
	return out, nil
}
