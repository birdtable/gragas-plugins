package main

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const (
	program = "knip"
	// presetName is the config the preset op writes, the one the manifest places and its setting names.
	presetName = "knip.json"
	// manifestName is the file knip cannot run without, and probe the one the plan places where no fixture is it.
	manifestName = "package.json"
	probe        = "{\"name\":\"probe\",\"private\":true,\"version\":\"0.0.0\"}\n"
	// suppressions is the file of hidden issues knip reads by default.
	suppressions = ".knip-suppressions.json"
)

// Knip is the plugin: a config read and a proof run of knip's JSON report.
type Knip struct{ plugin.Unsupported }

func sourceOnly(t wire.Target) error {
	if t != "source" {
		return plugin.Unsupportedf("this plugin serves the source target, not %s", t)
	}
	return nil
}

// Plan is one run of knip in the scratch folder with the project's config, or an empty one where it has none. A config
// read shows the config loads. It first reads the project's package.json, which places the tracked file in the folder,
// so its run is planned in the next round: beside that file, once it holds no knip member, or beside a probe package
// where there is none. A proof run is over the fixtures and collects the package.json it ran beside. No run heeds a
// .gitignore: one in the scratch folder or above it would take the placed files out of the run. Every
// run is at the isolated level: knip loads the config files of the tools a package uses, which are code.
func (Knip) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if err := sourceOnly(req.Target); err != nil {
		return wire.PlanResponse{}, err
	}
	if _, err := readConfig(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	last := 0
	if req.For == wire.ForConfig {
		last = 1
	}
	if req.Round > last {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round %d", req.Round, last)
	}
	if req.Round < last {
		return wire.PlanResponse{Steps: []wire.Step{{Read: &wire.Read{Glob: manifestName}}}}, nil
	}
	run := &wire.Run{Program: program, Level: wire.LevelIsolated}
	name := presetName
	if len(req.Config) > 0 {
		name = req.Config[0].Path
	} else {
		run.Place = append(run.Place, wire.File{Path: name, Data: wire.Bytes{Data: []byte("{}\n")}})
	}
	placeManifest := true
	if req.For == wire.ForConfig {
		given, err := projectManifest(req.Have)
		if err != nil {
			return wire.PlanResponse{}, err
		}
		placeManifest = !given
	} else {
		if len(req.Fixtures) == 0 {
			return wire.PlanResponse{}, plugin.Refusedf("/fixtures", "a run needs a file to read")
		}
		for i, f := range req.Fixtures {
			at := fmt.Sprintf("/fixtures/%d", i)
			if err := plugin.RefuseUnsafePath(0, f); err != nil {
				return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
			}
			// In any case: on a file system that folds case, the fixture and the config would be one file.
			if strings.EqualFold(f, name) {
				return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is the config the run names", f)
			}
			// knip reads this file from the folder it runs in and hides the issues it lists.
			if strings.EqualFold(path.Base(f), suppressions) {
				return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is a list of issues knip hides", f)
			}
			if strings.EqualFold(path.Base(f), ".gitignore") {
				return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is a list of files knip leaves out", f)
			}
			placeManifest = placeManifest && !strings.EqualFold(f, manifestName)
		}
	}
	if placeManifest {
		run.Place = append(run.Place, wire.File{Path: manifestName, Data: wire.Bytes{Data: []byte(probe)}})
	}
	run.Argv = []string{"--config", "{scratch}/" + name, "--reporter", "json", "--no-progress", "--no-config-hints", "--no-gitignore"}
	// A release without the flag has no suppressions file either.
	suppresses, err := since(req.ToolVersion, noSuppressionsSince)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if suppresses {
		run.Argv = append(run.Argv, "--no-suppressions")
	}
	if req.For != wire.ForConfig {
		run.Collect = []string{manifestName}
	}
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
}

// projectManifest is whether the read of package.json gave the project's file, which must then hold no knip member. A
// round with no read at all cannot say whether there is one.
func projectManifest(have []wire.Result) (bool, error) {
	i := slices.IndexFunc(have, func(r wire.Result) bool { return r.Kind == wire.KindRead })
	if i < 0 {
		return false, plugin.Unreadablef("/have", "%s was asked for and not given", manifestName)
	}
	if err := ownMember(have); err != nil {
		return false, err
	}
	return slices.ContainsFunc(have[i].Files, func(f wire.File) bool { return f.Path == manifestName }), nil
}

// Entries are one for each issue type of the release, on when knip reports it under the config's rules, include and
// exclude, and ranked warning or error by its rule. The config round's run must have loaded the config.
func (Knip) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if err := sourceOnly(req.Target); err != nil {
		return wire.EntriesResponse{}, err
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	if err := ownMember(req.Have); err != nil {
		return wire.EntriesResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of knip with the config in what was gathered")
	}
	if _, why := report(run, req.Scratch); why != "" {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "knip did not load the config: %s", why)
	}
	hasSubpaths, err := since(req.ToolVersion, subpathsSince)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	reported := s.reported()
	var out []wire.Entry
	for _, t := range issueTypes {
		if t == "subpaths" && !hasSubpaths {
			continue
		}
		e := wire.Entry{Key: t, On: reported[t], Options: s.narrows}
		if e.On {
			e.Severity = s.severity(t)
		}
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b wire.Entry) int { return strings.Compare(a.Key, b.Key) })
	return wire.EntriesResponse{Entries: out}, nil
}

// noSuppressionsSince holds the releases whose source was read and takes --no-suppressions.
const noSuppressionsSince = ">=6.56.0 <7.0.0"

// ownMember refuses a package.json, read or collected, that holds a knip member: knip merges it under the config the
// run names, so what it turns off or ignores would not be in the entries.
func ownMember(have []wire.Result) error {
	for _, r := range have {
		for _, f := range r.Files {
			if f.Path != manifestName {
				continue
			}
			root, err := object(f.Data.Data)
			if err != nil {
				return plugin.Refusedf("/have", "%s is not one JSON object, so a knip member cannot be ruled out: %v", manifestName, err)
			}
			if _, ok := root["knip"]; ok {
				return plugin.Refusedf("/have", "%s has a knip member, which knip merges under the config the run names: move it into knip.json", manifestName)
			}
		}
	}
	return nil
}

// subpathsSince holds the releases with the subpaths issue type.
const subpathsSince = ">=6.45.0 <7.0.0"

func since(version, versions string) (bool, error) {
	r, err := declarative.ParseRange(versions)
	if err != nil {
		return false, err
	}
	return declarative.InRange(r, version)
}

// item is one issue of the report: the name knip gives it and where it is.
type item struct {
	Name string `json:"name"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
}

// found is one issue of one file, with its type.
type found struct {
	file, kind string
	item       item
}

// titles are knip's own names for its issue types.
var titles = map[string]string{
	"files": "Unused files", "subpaths": "Unused subpaths", "dependencies": "Unused dependencies",
	"devDependencies": "Unused devDependencies", "optionalPeerDependencies": "Referenced optional peerDependencies",
	"unlisted": "Unlisted dependencies", "binaries": "Unlisted binaries", "unresolved": "Unresolved imports",
	"exports": "Unused exports", "nsExports": "Exports in used namespace", "types": "Unused exported types",
	"nsTypes": "Exported types in used namespace", "enumMembers": "Unused exported enum members",
	"namespaceMembers": "Unused exported namespace members", "duplicates": "Duplicate exports",
	"catalog": "Unused catalog entries", "catalogReferences": "Unresolved catalog references", "cycles": "Circular dependencies",
}

// Findings reads the run's report: each issue in a fixture, keyed by its issue type, at its line and column, ranked by
// the config's rule. An issue of a file the plan placed for itself is not one. An issue anywhere else is not dropped:
// the run did not read what the plan placed, so it did not run, and an issue is never read as clean.
func (Knip) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	if err := ownMember(req.Have); err != nil {
		return wire.FindingsResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/have", "no run in what was gathered")
	}
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	issues, why := report(run, req.Scratch)
	if why != "" {
		return notRun(why)
	}
	// An issue is what exit 1 is for: with none listed, knip failed for another reason.
	if len(issues) == 0 && run.Exit != nil && *run.Exit == 1 {
		return notRun("knip exited 1 and its report lists no issue" + said(run, req.Scratch))
	}
	placed := []string{presetName, manifestName}
	if len(req.Config) > 0 {
		placed = append(placed, req.Config[0].Path)
	}
	out := []wire.Finding{}
	for _, f := range issues {
		if !slices.Contains(req.Fixtures, f.file) {
			if slices.Contains(placed, f.file) {
				continue
			}
			return notRun(fmt.Sprintf("knip reported an issue at %s, which is neither a fixture nor a file the plan placed, so the run is not of what was placed", scratch.Text(f.file, req.Scratch)))
		}
		msg := titles[f.kind]
		if f.item.Name != "" {
			msg += ": " + f.item.Name
		}
		out = append(out, wire.Finding{Key: f.kind, Message: msg, Path: f.file, Line: max(f.item.Line, 0), Column: max(f.item.Col, 0), Severity: s.severity(f.kind)})
	}
	// The report names the files with issues, not the files read. A fixture that knip does not read by itself, and has
	// no issue, was not shown to be read, so it is never read as clean.
	for _, f := range req.Fixtures {
		if !readsByItself(f) && !slices.ContainsFunc(issues, func(i found) bool { return i.file == f }) {
			return notRun(fmt.Sprintf("knip does not read the fixture %q by itself, and its report does not say which files it read", f))
		}
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// sourceExtensions are the files knip reads with no compiler of another tool: its DEFAULT_EXTENSIONS.
var sourceExtensions = []string{".js", ".mjs", ".cjs", ".jsx", ".ts", ".tsx", ".mts", ".cts"}

// readsByItself is whether knip reads a file of the project on its own: a source file or a package.json, outside
// node_modules and .yarn, which it does not look below.
func readsByItself(f string) bool {
	parts := strings.Split(f, "/")
	if slices.Contains(parts, "node_modules") || slices.Contains(parts, ".yarn") {
		return false
	}
	return path.Base(f) == manifestName || slices.Contains(sourceExtensions, path.Ext(f))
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

// report reads a run: its issues, or why it is not a run that finished. knip exits 0 with no issue and 1 with some,
// with its whole report on stdout, and 2 when it cannot do its work, a config it cannot load among them.
func report(run *wire.Result, dir string) ([]found, string) {
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	if run.Cut != nil && *run.Cut {
		return nil, "knip's report was cut short, so it is not the whole run"
	}
	if (exit == 0 || exit == 1) && run.Stdout != nil {
		issues, why := parse([]byte(run.Stdout.Text()))
		if why != "" {
			return nil, fmt.Sprintf("knip exited %d and %s", exit, why)
		}
		return issues, ""
	}
	return nil, fmt.Sprintf("knip exited %d and printed no report", exit) + said(run, dir)
}

// said is the first line of a run's stderr, to follow a reason; nothing when it printed none.
func said(run *wire.Result, dir string) string {
	if run.Stderr == nil {
		return ""
	}
	line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n")
	if line == "" {
		return ""
	}
	return ": " + scratch.Text(line, dir)
}

// parse reads knip's JSON report: a list of issues by file, each with one member per issue type holding a list. A
// duplicate or a cycle is a list of names, reported once, at its first.
func parse(data []byte) ([]found, string) {
	var doc struct {
		Issues     *[]map[string]json.RawMessage `json:"issues"`
		Suppressed []json.RawMessage             `json:"suppressed"`
	}
	if err := json.Unmarshal(data, &doc); err != nil || doc.Issues == nil {
		return nil, "printed no report"
	}
	// A report with hidden issues must never read as clean.
	if len(doc.Suppressed) > 0 {
		return nil, fmt.Sprintf("its report hides issues of %d files as suppressed, so it is not the whole run", len(doc.Suppressed))
	}
	var out []found
	for _, issue := range *doc.Issues {
		var file string
		if err := json.Unmarshal(issue["file"], &file); err != nil || file == "" {
			return nil, "its report names no file for an issue"
		}
		file = path.Clean(strings.ReplaceAll(file, `\`, "/"))
		for _, kind := range sortedKeys(issue) {
			if kind == "file" || kind == "owners" {
				continue
			}
			var list []json.RawMessage
			if !slices.Contains(issueTypes, kind) || json.Unmarshal(issue[kind], &list) != nil {
				return nil, fmt.Sprintf("its report holds %q, which is no list of an issue type this plugin knows", kind)
			}
			for _, raw := range list {
				it, ok := one(raw)
				if !ok {
					return nil, fmt.Sprintf("its report holds an issue of %s that names nothing", kind)
				}
				out = append(out, found{file, kind, it})
			}
		}
	}
	return out, ""
}

// one is an issue of a list: a name with its place, or a list of them, named together at the first one's place.
func one(raw json.RawMessage) (item, bool) {
	var group []item
	if json.Unmarshal(raw, &group) == nil && len(group) > 0 {
		names := make([]string, len(group))
		for i, g := range group {
			names[i] = g.Name
		}
		first := group[0]
		first.Name = strings.Join(names, ", ")
		return first, true
	}
	var it item
	if err := json.Unmarshal(raw, &it); err != nil || it.Name == "" {
		return item{}, false
	}
	return it, true
}
