package main

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Prettier provides plan, entries, findings, build and compare. Its one entry is "format".
type Prettier struct{ plugin.Unsupported }

const program, entry = "prettier", "format"

// A run checks at most 16 files, and a round takes at most 16 steps.
const perRun, maxRuns = 16, 16

// ignoreName is the empty ignore file the plan places: --ignore-path replaces .gitignore and .prettierignore.
const ignoreName = "gragas-prettier-ignore"

// probeName is the file a config round checks, so a config Prettier will not load is told apart.
const probeName = "gragas-prettier-probe.js"

// checked are the extensions of the files a run names: TypeScript, JavaScript and JSON.
var checked = []string{".cjs", ".cts", ".js", ".json", ".jsx", ".mjs", ".mts", ".ts", ".tsx"}

// skipped are the folders Prettier passes over even for a file named to it.
var skipped = []string{".git", ".hg", ".jj", ".sl", ".svn", "node_modules"}

// beside are the files that stand in a run unnamed: the ignore lists, which the run sets aside.
func beside(f string) bool {
	base := path.Base(f)
	return base == ".gitignore" || base == ".prettierignore"
}

func named(fixtures []string) []string {
	return slices.DeleteFunc(slices.Clone(fixtures), beside)
}

func argv(config string, files ...string) []string {
	a := []string{"--check", "--no-editorconfig", "--ignore-path", "{scratch}/" + ignoreName}
	if config == "" {
		a = append(a, "--no-config")
	} else {
		a = append(a, "--config", "{scratch}/"+configName)
	}
	// A name that starts with ! would take files out and one with - would be a flag: both are refused, and the names
	// stand after -- and ./ besides.
	a = append(a, "--")
	for _, f := range files {
		a = append(a, "./"+f)
	}
	return a
}

func (Prettier) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	config, err := readConfig(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	place := []wire.File{{Path: ignoreName, Data: wire.Bytes{Data: []byte{}}}}
	if config != "" {
		place = append(place, wire.File{Path: configName, Data: wire.Bytes{Data: []byte(config)}})
	}
	run := func(files []string) *wire.Run {
		return &wire.Run{Program: program, Level: wire.LevelIsolated, Argv: argv(config, files...)}
	}
	if req.For == wire.ForConfig {
		one := run([]string{probeName})
		one.Place = append(place, wire.File{Path: probeName, Data: wire.Bytes{Data: []byte{}}})
		return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: one}}}, nil
	}
	for i, f := range req.Fixtures {
		if why := refused(f); why != "" {
			return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/body/fixtures/%d", i), "the fixture %q %s", f, why)
		}
	}
	files := named(req.Fixtures)
	if len(files) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to check")
	}
	if len(files) > perRun*maxRuns {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "%d files are more than the %d one check takes", len(files), perRun*maxRuns)
	}
	var steps []wire.Step
	for batch := range slices.Chunk(files, perRun) {
		one := run(batch)
		one.Collect = batch // read for the ignore comments
		if len(steps) == 0 {
			one.Place = place
		}
		steps = append(steps, wire.Step{Run: one})
	}
	return wire.PlanResponse{Final: true, Steps: steps}, nil
}

// refused is why a fixture cannot be checked, empty when it can.
func refused(f string) string {
	switch {
	case plugin.RefuseUnsafePath(0, f) != nil:
		return "is not a plain relative path inside the project"
	case strings.ContainsAny(f, "\r\n"):
		return "holds a line break, and findings are read by line"
	case slices.ContainsFunc(strings.Split(f, "/"), func(s string) bool { return slices.Contains(skipped, strings.ToLower(s)) }):
		return "is in a folder Prettier passes over"
	case strings.ContainsAny(f, "*?[]{}()"):
		return "holds a character Prettier may read as a pattern"
	case strings.HasPrefix(path.Base(f), "!") || strings.HasPrefix(path.Base(f), "-"):
		return "starts with a ! or a -, which Prettier reads as taking files out or as a flag"
	case beside(f):
		return ""
	}
	base := strings.ToLower(path.Base(f))
	switch {
	case base == "package.yaml" || strings.HasPrefix(base, ".prettierrc") || strings.HasPrefix(base, "prettier.config."):
		return "is a Prettier config, and the plugin serves one config at the root"
	case base == configName || base == probeName:
		return "has the name of a file the plugin places"
	case !slices.Contains(checked, path.Ext(base)):
		return "is no TypeScript, JavaScript or JSON file"
	}
	return ""
}

// Entries is the one entry, on once Prettier has loaded the config the plugin judged.
func (Prettier) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	if _, err := readConfig(req.Config); err != nil {
		return wire.EntriesResponse{}, err
	}
	var last *wire.Result
	for i := range req.Have {
		if req.Have[i].Kind == wire.KindRun {
			last = &req.Have[i]
		}
	}
	if last == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of Prettier with the config in what was gathered")
	}
	if differ, why := report(last, []string{probeName}); why != "" || len(differ) > 0 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "Prettier did not load the config")
	}
	return wire.EntriesResponse{Entries: []wire.Entry{{Key: entry, On: true, Severity: wire.SeverityError}}}, nil
}

// Findings reads the runs' output: a file Prettier names differs from how it writes it, and a prettier-ignore in a
// file's text keeps code from it. A run that says anything else, or lacks one of its files, did not run.
func (Prettier) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	if _, err := readConfig(req.Config); err != nil {
		return wire.FindingsResponse{}, err
	}
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	var runs []*wire.Result
	for i := range req.Have {
		if req.Have[i].Kind == wire.KindRun {
			runs = append(runs, &req.Have[i])
		}
	}
	files := named(req.Fixtures)
	batches := slices.Collect(slices.Chunk(files, perRun))
	if len(runs) == 0 || len(runs) != len(batches) {
		return notRun(fmt.Sprintf("Prettier ran %d times where %d files take %d runs", len(runs), len(files), len(batches)))
	}
	out := []wire.Finding{}
	for i, run := range runs {
		differ, why := report(run, batches[i])
		if why != "" {
			return notRun(why)
		}
		for _, f := range batches[i] {
			at := slices.IndexFunc(run.Files, func(had wire.File) bool { return had.Path == f })
			if at < 0 {
				return notRun(fmt.Sprintf("the file %s was not there after Prettier's run, so it was not checked", scratch.Text(f, req.Scratch)))
			}
			// Prettier takes a package.json's "prettier" key for the config of its folder; the run holds the root's.
			isConfig := slices.ContainsFunc(req.Config, func(c wire.Config) bool { return c.Path == f })
			if path.Base(f) == "package.json" && !isConfig && mayConfigure(run.Files[at].Data.Text()) {
				return notRun(fmt.Sprintf("the file %s may hold a Prettier config of its own, which this check does not take, so it was not checked", scratch.Text(f, req.Scratch)))
			}
			for n, line := range strings.Split(run.Files[at].Data.Text(), "\n") {
				if c := strings.Index(line, "prettier-ignore"); c >= 0 {
					out = append(out, wire.Finding{Key: entry, Message: "prettier-ignore keeps code from the format check", Path: f, Line: n + 1, Column: c + 1, Severity: wire.SeverityError})
				}
			}
		}
		for _, f := range differ {
			out = append(out, wire.Finding{Key: entry, Message: "the file is not formatted as Prettier writes it", Path: f, Severity: wire.SeverityError})
		}
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// mayConfigure is whether a package.json has a "prettier" key, or is not an object this plugin can read.
func mayConfigure(text string) bool {
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(strings.TrimPrefix(text, "\ufeff")), &top); err != nil {
		return true
	}
	_, has := top["prettier"]
	return has
}

const (
	startLine = "Checking formatting..."
	cleanLine = "All matched files use Prettier code style!"
	warnMark  = "[warn] "
	summary   = "Code style issues found in "
)

// report reads one run over files: the files that differ, or why it is not a check that finished. The exit alone is
// never taken: a clean run says so, and a run with differences names each and counts them. No line of stderr is handed
// on, since an error prints lines of the source.
func report(run *wire.Result, files []string) (differ []string, why string) {
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	unread := fmt.Sprintf("Prettier exited %d and printed no report that goes with it, so %s was not checked", exit, strings.Join(files, ", "))
	if run.Cut != nil && *run.Cut {
		return nil, "Prettier's output was cut short, so it is not the whole run"
	}
	lines := func(b *wire.Bytes) []string {
		if b == nil {
			return nil
		}
		return strings.FieldsFunc(b.Text(), func(r rune) bool { return r == '\n' || r == '\r' })
	}
	count := -1
	for _, line := range lines(run.Stderr) {
		name, ok := strings.CutPrefix(line, warnMark)
		if !ok || count >= 0 {
			return nil, unread
		}
		if rest, ok := strings.CutPrefix(name, summary); ok {
			switch n, _, _ := strings.Cut(rest, " "); n {
			case "the":
				count = 1
			default:
				count, _ = strconv.Atoi(n)
			}
			continue
		}
		f := path.Clean(strings.ReplaceAll(name, `\`, "/"))
		if !slices.Contains(files, f) || slices.Contains(differ, f) {
			return nil, unread
		}
		differ = append(differ, f)
	}
	// Stdout is these lines and no other: another form of the output is not read as clean.
	out := lines(run.Stdout)
	clean := slices.Equal(out, []string{startLine, cleanLine})
	if !clean && !slices.Equal(out, []string{startLine}) {
		return nil, unread
	}
	switch {
	case exit == 0 && clean && len(differ) == 0 && count < 0:
		return nil, ""
	case exit == 1 && !clean && len(differ) > 0 && count == len(differ):
		return differ, ""
	}
	return nil, unread
}
