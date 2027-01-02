// Command tsc is the TypeScript compiler plugin of plugin contract 4: tsc's adapter, a flat list of compiler options,
// served by the SDK's declarative package. Built for wasip1 it is plugins/tsc/<version>/plugin.wasm.
package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

//go:embed adapter.yaml
var adapter []byte

// Tsc is the declarative plugin with three things added: a plan refuses a config that is unsafe or reaches beyond its
// one file, a build refuses an entry the pinned TypeScript does not know, and a run with a diagnostic that names no
// file is tsc's own failure.
type Tsc struct{ *declarative.Plugin }

// written is the built file of one package's entries, and what of it is not carried out. An unknown option and an
// entry that cannot be written are refused.
func (t Tsc) written(version, mark string, entries []wire.PresetEntry) (string, []wire.NotDone, error) {
	if err := refuseUnknownOptions(version, entries); err != nil {
		return "", nil, err
	}
	all := []wire.BuildEntry{}
	for _, e := range entries {
		all = append(all, wire.BuildEntry{PresetEntry: e})
	}
	resp, err := t.Plugin.Build(wire.BuildRequest{ToolVersion: version, Mark: mark, Packages: []wire.BuildPackage{{Entries: all}}})
	if err != nil {
		return "", nil, err
	}
	if err := refuseDropped(resp.NotDone); err != nil {
		return "", nil, err
	}
	if len(resp.Files) != 1 {
		return "", nil, plugin.Bugf("build: the writer gave %d files", len(resp.Files))
	}
	return resp.Files[0].Text, resp.NotDone, nil
}

// Plan refuses an unsafe or a reaching config, then is the declarative plan. A config read asks first for the bases the
// config extends in its folder, and for the names of the tsconfig files beside it and of its hidden files.
func (t Tsc) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if err := refuseUnsafeConfig(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	if req.For != wire.ForConfig {
		if err := refuseReachingConfig(req.Config); err != nil {
			return wire.PlanResponse{}, err
		}
		req, err := onProject(req)
		if err != nil {
			return wire.PlanResponse{}, err
		}
		res, err := t.Plugin.Plan(req)
		for _, s := range res.Steps {
			if s.Run != nil {
				// A flag wins over the config's own path, so no build info is written in the project.
				s.Run.Argv = append(s.Run.Argv, "--tsBuildInfoFile", "{scratch}/gragas.tsbuildinfo")
			}
		}
		return res, err
	}
	// The SDK refuses a config without its bytes too, but only after the reads this would ask for.
	for i, c := range req.Config {
		if c.Data == nil {
			return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "%s was sent without its bytes, as a config of more than 1 MiB is, so the plan is refused", c.Path)
		}
	}
	if len(req.Config) > 0 {
		if err := refuseEmptyFiles(req.Config[0].Data.Raw()); err != nil {
			return wire.PlanResponse{}, err
		}
		steps, err := closure(req.Config[0], req.Round, req.Have)
		if err == nil && req.Round == 0 {
			steps = append(steps, nameSteps(req.Config[0], len(steps))...)
		}
		if err != nil || len(steps) > 0 {
			return wire.PlanResponse{Steps: steps}, err
		}
		// The declarative plan is one round: the run it plans comes after the reads, and is asked for as round 0.
		req.Round = 0
	}
	res, err := t.Plugin.Plan(req)
	if err != nil {
		return res, err
	}
	res, err = withoutSources(req, res)
	if err != nil || !native(req.ToolVersion) {
		return res, err
	}
	return withCheck(req, res), nil
}

// gragas reads a config in a folder that holds the config files alone, where an "include" matches nothing and tsc
// stops with TS18003. So the print is of a config of the plugin's own, beside the project's, that extends it and
// names one empty file under "files": the options are the same, and relative paths are read from the same folder.
const (
	readConfig = "gragas-showconfig.json"
	readSource = "gragas-showconfig.ts"
)

// refuseEmptyFiles refuses what tsc refuses with TS18002, which the placed config's own "files" would hide: an empty
// "files" in a config that extends nothing and references nothing. A text that is no object, or holds a key twice, is
// closure's to refuse.
func refuseEmptyFiles(data []byte) error {
	top, twice, err := members(plain(data))
	if err != nil || twice != "" {
		return nil
	}
	var files, references []json.RawMessage
	_, extends := top["extends"]
	_ = json.Unmarshal(top["references"], &references)
	if json.Unmarshal(top["files"], &files) == nil && files != nil && len(files) == 0 && !extends && len(references) == 0 {
		return plugin.Refusedf(refusedAt, "TS18002: the 'files' list in the config file is empty")
	}
	return nil
}

// printedLines is how much of tsc's output a failed config read gives.
const printedLines = 3

// Entries says why where tsc did not print the config, in tsc's own words, which it writes to stdout; else it is the
// declarative read.
func (t Tsc) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if native(req.ToolVersion) {
		have, err := checked(req)
		if err != nil {
			return wire.EntriesResponse{}, err
		}
		req.Have = have
	}
	for i, r := range req.Have {
		if r.Kind != wire.KindRun || r.Exit == nil || *r.Exit == 0 || r.Stdout == nil {
			continue
		}
		if strings.TrimSpace(string(r.Stdout.Raw())) != "" {
			return wire.EntriesResponse{}, unread(req, i, r)
		}
	}
	res, err := t.Plugin.Entries(req)
	if err != nil {
		return res, err
	}
	except, err := leftOut(req)
	if err != nil {
		return res, err
	}
	for i := range res.Entries {
		res.Entries[i].Except = except
	}
	return res, nil
}

// withoutSources is res with each print of the project's config taken through readConfig.
func withoutSources(req wire.PlanRequest, res wire.PlanResponse) (wire.PlanResponse, error) {
	if len(req.Config) == 0 {
		return res, nil
	}
	project := req.Config[0].Path
	dir := path.Dir(project)
	config, source := path.Join(dir, readConfig), path.Join(dir, readSource)
	held := []string{}
	for _, c := range req.Config {
		held = append(held, c.Path)
	}
	for _, r := range req.Have {
		for _, f := range r.Files {
			held = append(held, f.Path)
		}
	}
	for _, name := range held {
		if name == config || name == source {
			return wire.PlanResponse{}, plugin.Refusedf("/config/0/path", "%q is a name the config read writes itself: rename the file", name)
		}
	}
	extends, err := json.Marshal(map[string]any{"extends": "./" + path.Base(project), "files": []string{readSource}})
	if err != nil {
		return wire.PlanResponse{}, err
	}
	for _, s := range res.Steps {
		if s.Run == nil {
			continue
		}
		i := slices.Index(s.Run.Argv, "{scratch}/"+project)
		if i < 0 {
			return wire.PlanResponse{}, plugin.Bugf("the config read's arguments do not name %s: %q", project, s.Run.Argv)
		}
		s.Run.Argv[i] = "{scratch}/" + config
		s.Run.Place = append(s.Run.Place,
			wire.File{Path: config, Data: wire.Bytes{Data: extends}},
			wire.File{Path: source, Data: wire.Bytes{Data: []byte{}}})
	}
	return res, nil
}

// native says whether version is of the TypeScript compiler written in Go, 7 and later.
func native(version string) bool { return strings.HasPrefix(version, "7.") }

// withCheck is res with a second step for the config read. The compiler of 7 prints a config it does not take, with
// what is wrong left out and exit 0: a base that is gone, text that is no JSON, an option unknown or of a wrong type, an
// extends that goes round. Listing the files of the same config says each of these, and exits 1. It places nothing:
// gragas places no file over one that is there. The installed types are not in the folder, which "--types null" keeps
// from being a fault, and "--rootDir" keeps the read's own empty file from being outside the config's rootDir. Listing
// makes a program, which writes the trace of a config's generateTrace wherever that leads: "--generateTrace null" stops it.
func withCheck(req wire.PlanRequest, res wire.PlanResponse) wire.PlanResponse {
	if len(req.Config) == 0 {
		return res
	}
	dir := path.Dir(req.Config[0].Path)
	checks := []wire.Step{}
	for _, s := range res.Steps {
		if s.Run == nil {
			continue
		}
		checks = append(checks, wire.Step{Run: &wire.Run{Program: s.Run.Program, Level: s.Run.Level, Argv: []string{
			"-p", "{scratch}/" + path.Join(dir, readConfig), "--noEmit", "--listFilesOnly", "--pretty", "false",
			"--types", "null", "--rootDir", path.Join("{scratch}", dir), "--generateTrace", "null",
		}}})
	}
	res.Steps = append(res.Steps, checks...)
	return res
}

// checked is what a config read of 7 has without the run of withCheck, the last run, and an error where that run says
// the config is at fault.
func checked(req wire.EntriesRequest) ([]wire.Result, error) {
	runs, last := 0, 0
	for i, r := range req.Have {
		if r.Kind == wire.KindRun {
			runs, last = runs+1, i
		}
	}
	if runs < 2 {
		return nil, plugin.Unreadablef("/have", "the config read of TypeScript %s is two runs, and %d came", req.ToolVersion, runs)
	}
	if r := req.Have[last]; r.Exit == nil || *r.Exit != 0 {
		return nil, unread(req, last, r)
	}
	return slices.Delete(slices.Clone(req.Have), last, last+1), nil
}

// unread is the error of the run at i, which did not read the config, in tsc's own words.
func unread(req wire.EntriesRequest, i int, r wire.Result) error {
	text, exit := "", -1
	if r.Stdout != nil {
		text = strings.TrimSpace(string(r.Stdout.Raw()))
	}
	if r.Exit != nil {
		exit = *r.Exit
	}
	lines := strings.Split(text, "\n")
	// A list of files has them after the faults: only the faults are said.
	if said := slices.DeleteFunc(slices.Clone(lines), func(l string) bool { return !diagnostic.MatchString(l) }); len(said) > 0 {
		lines = said
	}
	text = strings.Join(lines[:min(len(lines), printedLines)], "\n")
	// The placed names are the plugin's, so the message names the project's config.
	if len(req.Config) > 0 {
		text = strings.ReplaceAll(text, readConfig, path.Base(req.Config[0].Path))
	}
	why := fmt.Sprintf("the tool exited %d printing its config: %s", exit, text)
	return plugin.Unreadablef(fmt.Sprintf("/have/%d/stdout", i), "%s", strings.ToValidUTF8(scratch.Text(why, req.Scratch), "?"))
}

// sources are the endings of a file tsc compiles.
var sources = []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"}

// onProject is req with the sent config as its one fixture where a fixture is a source file, as the example pairs of
// gragas prove are: `tsc -p <file>` reads the file as its project. A folder or a tsconfig stays as it was sent, and
// one beside a source file is refused: the config would take its place and it would read as clean.
func onProject(req wire.PlanRequest) (wire.PlanRequest, error) {
	source := func(f string) bool { return slices.Contains(sources, path.Ext(f)) }
	if !slices.ContainsFunc(req.Fixtures, source) {
		return req, nil
	}
	if i := slices.IndexFunc(req.Fixtures, func(f string) bool { return !source(f) }); i >= 0 {
		return req, plugin.Refusedf("/fixtures", "%q is sent beside source files, and one run takes one kind: send it apart", req.Fixtures[i])
	}
	if len(req.Config) == 0 {
		return req, plugin.Refusedf("/config", "the examples are source files and no config was sent: tsc runs them as a project, so send its tsconfig.json")
	}
	if len(req.Config) > 1 {
		return req, plugin.Refusedf("/config", "more than one config file was sent with source files, and their order does not say which is the project: send one tsconfig.json")
	}
	req.Fixtures = []string{req.Config[0].Path}
	return req, nil
}

// finding is the adapter's pattern, of a line the SDK reads as a finding; a test holds it to adapter.yaml's.
var finding = regexp.MustCompile(`^(?P<path>.+?)\((?P<line>\d+),(?P<column>\d+)\): (?P<severity>error) (?P<key>TS\d+): (?P<message>.*)$`)

var (
	// diagnostic is what every diagnostic tsc prints holds.
	diagnostic = regexp.MustCompile(`error TS\d+:`)
	// noFile is a diagnostic tsc prints with no file and position: its project or its options are at fault.
	noFile = regexp.MustCompile(`^error TS\d+:`)
)

// longest is the length of a line over which the SDK reads no finding.
const longest = 64 << 10

// Findings is the declarative findings, and no run where the last run's print was not read whole: a line with a
// diagnostic that is no finding, or an exit that reports diagnostics with none read.
func (t Tsc) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	res, err := t.Plugin.Findings(req)
	if err != nil || !res.Ran {
		return res, err
	}
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: strings.ToValidUTF8(scratch.Text(why, req.Scratch), "?"), Findings: []wire.Finding{}}, nil
	}
	for i := len(req.Have) - 1; i >= 0; i-- {
		run := req.Have[i]
		if run.Kind != wire.KindRun {
			continue
		}
		stdout := string(run.Stdout.Raw())
		for line := range strings.SplitSeq(stdout, "\n") {
			line = strings.TrimSuffix(line, "\r")
			if diagnostic.MatchString(line) && (len(line) > longest || noFile.MatchString(line) || !finding.MatchString(line)) {
				return notRun(line)
			}
		}
		if *run.Exit != 0 && len(res.Findings) == 0 {
			said := strings.TrimSpace(string(run.Stderr.Raw()))
			if said == "" {
				said = strings.TrimSpace(stdout)
			}
			first, _, _ := strings.Cut(said, "\n")
			return notRun(fmt.Sprintf("tsc exited %d with no diagnostic: %s", *run.Exit, strings.TrimSpace(first)))
		}
		break
	}
	return res, nil
}

// toolVersions is plugin.json's tool_versions: a request for a tool version outside it answers unsupported (check
// C16). A test holds it to the adapter's and the manifest's.
const toolVersions = ">=6.0.3 <7.1.0"

// New is the plugin: the adapter, read by the SDK.
func New() (plugin.Plugin, error) {
	p, err := declarative.New(adapter)
	if err != nil {
		return nil, err
	}
	return declarative.Guard(Tsc{p}, "tsc", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "tsc: the embedded adapter is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
