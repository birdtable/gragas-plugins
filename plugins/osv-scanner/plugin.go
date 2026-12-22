package main

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// OSV provides plan, entries and findings. It has no rank and no preset: it has one entry, with no order to rank.
type OSV struct{ plugin.Unsupported }

const (
	program = "osv-scanner"
	// entryKey is the one entry. osv-scanner has no rule ids: a finding is an advisory a package matches, and the
	// advisory set changes daily, so a binding is to this key, never to an advisory id.
	entryKey = "vulnerability"
	// placed is the config the plan places when the project names none, so the run always names its config. A
	// project's own is in the scratch folder already, so the plan places nothing over it.
	placed = "# Placed by the plugin: the project names no osv-scanner config.\n"
	// noSources is what osv-scanner 2.7 says when its walk found no lockfile.
	noSources = "No package sources found"
	// sandboxLimit is added to that for a project with a config: the config takes the run to the sandboxed level, and
	// osv-scanner walks from the root folder, which that level does not let it open. It drops the refusal silently.
	sandboxLimit = " (with an " + configName + " the run is sandboxed, where osv-scanner cannot open the root folder it walks from, so such a project is not scanned)"
	// makeSnapshot is the command that makes the offline database a run needs, named when a run has none.
	makeSnapshot = "osv-scanner scan source --offline-vulnerabilities --download-offline-databases --local-db-path osv-db <project>"
)

// snapshot is a fixture that is an offline database of one ecosystem: osv-db/osv-scalibr/<Ecosystem>/all.zip.
var snapshot = regexp.MustCompile(`^osv-db/osv-scalibr/[^/]+/all\.zip$`)

// argv is the run, but for what it scans and --allow-no-lockfiles: offline (no network, no transitive resolution),
// the database the pair carries, the config named by path, subfolders and ignored files scanned too, the report as JSON on stdout.
// All call analysis is off: osv-scanner turns Go's on by default, and it runs the project's toolchain.
func argv(target string, empty bool) []string {
	a := []string{"scan", "source", "--offline", "--no-call-analysis=all", "--no-ignore", "--recursive", "--format", "json", "--verbosity", "error",
		"--config", "{scratch}/" + configName, "--local-db-path", "{scratch}/osv-db"}
	if empty {
		a = append(a, "--allow-no-lockfiles")
	}
	return append(a, target)
}

// Plan is one round, for the config and for a run alike:
//
//	config: osv-scanner over a folder holding only the config, so a config the tool will not load is told apart
//	run:    osv-scanner over the scratch folder, which holds the fixtures and the database
//
// A run with no database is refused, naming the command that makes one: the plugin never downloads a snapshot.
func (OSV) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	if _, err := readConfig(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	run := &wire.Run{Program: program, Level: wire.LevelIsolated}
	if len(req.Config) == 0 {
		run.Place = []wire.File{{Path: configName, Data: wire.Bytes{Data: []byte(placed)}}}
	}
	if req.For == wire.ForConfig {
		run.Argv = argv("{scratch}", true)
		return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to scan")
	}
	have := false
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		if err := plugin.RefuseUnsafePath(0, f); err != nil {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		}
		// In any case: on a file system that folds case, the fixture and the config would be one file.
		if strings.EqualFold(f, configName) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is the config the run names", f)
		}
		have = have || snapshot.MatchString(f)
	}
	if !have {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run is offline and needs a snapshot among the fixtures, at osv-db/osv-scalibr/<Ecosystem>/all.zip; one is made by: %s", makeSnapshot)
	}
	run.Argv = argv("{scratch}", false)
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
}

// Entries is the one entry, `vulnerability`: always on, an error, and its value what the config exempts and sets. The
// config round's run must have loaded the config, or the exemptions are unreadable.
func (OSV) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	ex, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of osv-scanner with the config in what was gathered")
	}
	if _, why := report(run, req.Scratch); why != "" {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "osv-scanner did not load the config: %s", why)
	}
	value, err := json.Marshal(ex)
	if err != nil {
		return wire.EntriesResponse{}, plugin.Bugf("the config's settings did not encode: %v", err)
	}
	return wire.EntriesResponse{Entries: []wire.Entry{{Key: entryKey, On: true, Severity: wire.SeverityError, Value: value}}}, nil
}

// results is the JSON report of osv-scanner 2.7: the fields the plugin reads.
type results struct {
	Results []struct {
		Source struct {
			Path string `json:"path"`
		} `json:"source"`
		Packages []struct {
			Package struct {
				Name      string `json:"name"`
				Version   string `json:"version"`
				Ecosystem string `json:"ecosystem"`
			} `json:"package"`
			Vulnerabilities []struct {
				ID      string `json:"id"`
				Summary string `json:"summary"`
			} `json:"vulnerabilities"`
			Groups []struct {
				IDs     []string `json:"ids"`
				Aliases []string `json:"aliases"`
			} `json:"groups"`
		} `json:"packages"`
	} `json:"results"`
}

// Findings reads the run's report: each group of advisories one package matches is an error keyed `vulnerability`, at
// the manifest or lockfile the package was read from, with the package, its version and ecosystem, the group's ids and
// aliases and a summary for its message, and the osv.dev page of the group's first id for its url. A source that is not
// a fixture is never dropped: the run did not scan what the plan placed, so it did not run. Nor is an advisory: a
// report with a group of no id, an advisory in no group, or exit 1 and no finding did not run. A run that finished exits
// 0 (clean) or 1 (advisories found) with a JSON report on stdout; any other exit did not run.
func (OSV) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	if _, err := readConfig(req.Config); err != nil {
		return wire.FindingsResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	res, why := report(run, req.Scratch)
	if why != "" {
		if len(req.Config) > 0 && strings.Contains(why, noSources) {
			why += sandboxLimit
		}
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	notRead := func(format string, args ...any) wire.FindingsResponse {
		return wire.FindingsResponse{Ran: false, Why: fmt.Sprintf(format, args...) + ", so the report is not read whole", Findings: []wire.Finding{}}
	}
	out := []wire.Finding{}
	for _, src := range res.Results {
		p, in := inScratch(src.Source.Path, req.Scratch)
		if !in || !slices.ContainsFunc(req.Fixtures, func(f string) bool { return p == f || strings.HasPrefix(p, f+"/") }) {
			return wire.FindingsResponse{Ran: false, Why: fmt.Sprintf("osv-scanner reported a source at %s, which is not a fixture, so the scan is not of what was placed", scratch.Text(src.Source.Path, req.Scratch)), Findings: []wire.Finding{}}, nil
		}
		for _, pkg := range src.Packages {
			summary := map[string]string{}
			for _, v := range pkg.Vulnerabilities {
				summary[v.ID] = v.Summary
			}
			grouped := map[string]bool{}
			for _, g := range pkg.Groups {
				if len(g.IDs) == 0 {
					return notRead("osv-scanner's report has a group of advisories with no id for %s", scratch.Text(pkg.Package.Name, req.Scratch)), nil
				}
				for _, id := range g.IDs {
					grouped[id] = true
				}
				names := slices.Clone(g.IDs)
				for _, a := range slices.Sorted(slices.Values(g.Aliases)) {
					if !slices.Contains(names, a) {
						names = append(names, a)
					}
				}
				msg := fmt.Sprintf("%s %s (%s) matches %s", pkg.Package.Name, pkg.Package.Version, pkg.Package.Ecosystem, strings.Join(names, ", "))
				if s := firstLine(strings.TrimSpace(summary[g.IDs[0]])); s != "" {
					msg += ": " + s
				}
				out = append(out, wire.Finding{Key: entryKey, Message: msg, Path: p, Severity: wire.SeverityError, URL: "https://osv.dev/" + g.IDs[0]})
			}
			for _, v := range pkg.Vulnerabilities {
				if !grouped[v.ID] {
					return notRead("osv-scanner's report lists advisory %s for %s in no group", scratch.Text(v.ID, req.Scratch), scratch.Text(pkg.Package.Name, req.Scratch)), nil
				}
			}
		}
	}
	if run.Exit != nil && *run.Exit == 1 && len(out) == 0 {
		return notRead("osv-scanner exited 1, for advisories, and its report lists none for any package"), nil
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// inScratch is a reported path relative to the scratch folder, slash-separated, and whether it is inside it. Both are
// compared with every backslash read as a slash, as gragas names the scratch folder in the system's own form.
func inScratch(file, dir string) (string, bool) {
	f := strings.ReplaceAll(file, `\`, "/")
	d := strings.TrimRight(strings.ReplaceAll(dir, `\`, "/"), "/")
	if d == "" {
		return f, false
	}
	rest, ok := strings.CutPrefix(f, d+"/")
	if !ok || rest == "" {
		return f, false
	}
	if rest = path.Clean(rest); rest == ".." || strings.HasPrefix(rest, "../") {
		return f, false
	}
	return rest, true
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

// report reads a run: its results, or why it is not a scan that finished. A scan that finished exits 0 or 1 with the
// whole report on stdout; 128 is no lockfile found, 130 a config it would not load, 127 any other failure.
func report(run *wire.Result, dir string) (results, string) {
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	var res results
	if run.Cut != nil && *run.Cut {
		return res, "osv-scanner's report was cut short, so it is not the whole scan"
	}
	// An error beside advisories: a clean scan that logs one exits 127, but exit 1 wins over it, and the report says
	// nothing of what was left out, such as an ecosystem whose database did not load.
	stderr := ""
	if run.Stderr != nil {
		stderr = strings.TrimSpace(run.Stderr.Text())
	}
	if exit == 1 && stderr != "" {
		return res, "osv-scanner reported an error beside its advisories, so it is not the whole scan: " + scratch.Text(firstLine(stderr), dir)
	}
	if (exit == 0 || exit == 1) && run.Stdout != nil {
		// A clean scan may print "results": null, so the key is what shows the report is whole.
		var keys map[string]json.RawMessage
		text := []byte(run.Stdout.Text())
		if json.Unmarshal(text, &keys) == nil && keys["results"] != nil && json.Unmarshal(text, &res) == nil {
			return res, ""
		}
	}
	why := fmt.Sprintf("osv-scanner exited %d and printed no report", exit)
	if line := firstLine(stderr); line != "" {
		why += ": " + scratch.Text(line, dir)
	}
	return res, why
}
