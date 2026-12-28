package main

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const (
	program = "syncpack"
	// presetName is the config the preset op writes, the one the manifest places and its setting names. A placed file's
	// name cannot start with a dot.
	presetName = "syncpackrc.json"
	// manifestName is the file syncpack reads, and probe the one the plan places where no fixture is it.
	manifestName = "package.json"
	probe        = "{\"name\":\"probe\",\"private\":true,\"version\":\"0.0.0\"}\n"
)

// codes are syncpack's status codes of an instance that is not valid, in byte order: the entries of this plugin.
// syncpack has no switch for one code, so each is always on.
// DiffersToNpmRegistry is not one: only `syncpack update` asks a registry, so no run here reports it.
var codes = sorted(
	"CannotInferCatalogFile", "DependsOnInvalidLocalPackage", "DependsOnMissingCatalogDefinition",
	"DependsOnMissingSnapTarget", "DiffersToCatalog", "DiffersToHighestOrLowestSemver",
	"DiffersToHighestOrLowestSemverMinor", "DiffersToLocal", "DiffersToPin",
	"DiffersToSnapTarget", "InvalidLocalVersion", "IsBanned", "MatchConflictsWithHighestOrLowestSemver",
	"MatchConflictsWithLocal", "MatchConflictsWithSnapTarget", "MismatchConflictsWithHighestOrLowestSemver",
	"MismatchConflictsWithLocal", "MismatchConflictsWithSnapTarget", "MissingFromCatalog",
	"MissingFromCatalogAndNonSemverMismatch", "NonSemverMismatch", "NotUsingCatalog",
	"NotUsingCatalogAndCatalogUnknown", "PinOverridesSemverRange", "PinOverridesSemverRangeMismatch",
	"RefuseToBanLocal", "RefuseToCatalogLocal", "RefuseToPinLocal", "RefuseToSnapLocal", "SameMinorHasMajorMismatch",
	"SameMinorMismatch", "SameMinorOverridesSemverRange", "SameMinorOverridesSemverRangeMismatch", "SameRangeMismatch",
	"SemverRangeMismatch",
)

// severities is the rulebook's word for syncpack's: fix is what syncpack can repair, and it fails the run as error does.
var severities = map[string]wire.Severity{"fix": wire.SeverityError, "error": wire.SeverityError, "warn": wire.SeverityWarning}

func sorted(s ...string) []string {
	slices.Sort(s)
	return s
}

// Syncpack is the plugin: a config read and a proof run of `syncpack json`.
type Syncpack struct{ plugin.Unsupported }

func sourceOnly(t wire.Target) error {
	if t != "source" {
		return plugin.Unsupportedf("this plugin serves the source target, not %s", t)
	}
	return nil
}

// Plan is one run of `syncpack json` in the scratch folder with the project's config, or an empty one where it has
// none. Every run is at the isolated level.
func (Syncpack) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if err := sourceOnly(req.Target); err != nil {
		return wire.PlanResponse{}, err
	}
	if _, err := readConfig(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	run := &wire.Run{Program: program, Level: wire.LevelIsolated}
	name := presetName
	if len(req.Config) > 0 {
		name = req.Config[0].Path
	} else {
		run.Place = append(run.Place, wire.File{Path: name, Data: wire.Bytes{Data: []byte("{}\n")}})
	}
	placeManifest := true
	if req.For != wire.ForConfig {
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
			placeManifest = placeManifest && !strings.EqualFold(f, manifestName)
		}
	}
	if placeManifest {
		run.Place = append(run.Place, wire.File{Path: manifestName, Data: wire.Bytes{Data: []byte(probe)}})
	}
	run.Argv = []string{"json", "--no-ansi", "--config", "{scratch}/" + name}
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
}

// Entries are one for each status code of an instance that is not valid, all on, each at the severity syncpack gives it
// under the config. The config round's run must have loaded the config.
func (Syncpack) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if err := sourceOnly(req.Target); err != nil {
		return wire.EntriesResponse{}, err
	}
	config, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of syncpack with the config in what was gathered")
	}
	instances, why := report(run, req.Scratch)
	if why != "" {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "syncpack did not load the config: %s", why)
	}
	// syncpack reports valid instances too, so a run that read the probe has its line.
	// gragas plugin test reads a preset back without naming the run's folder, so the probe's own line is then the proof.
	read := func(in instance) bool {
		if req.Scratch == "" {
			return in.Dependency == "probe" && path.Base(slashed(in.Package)) == manifestName
		}
		file, under := placed(in, req.Scratch)
		return under && file == manifestName
	}
	if !slices.ContainsFunc(instances, read) {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "syncpack reported nothing of %s, so it did not read what the run placed", manifestName)
	}
	out := make([]wire.Entry, len(codes))
	for i, c := range codes {
		out[i] = wire.Entry{Key: c, On: true, Severity: config.severity(c)}
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// instance is one line of the report: a dependency at one place of one package.json.
type instance struct {
	Dependency string `json:"dependency"`
	Package    string `json:"package"`
	StatusCode string `json:"statusCode"`
	StatusType string `json:"statusType"`
	Severity   string `json:"severity"`
	Actual     struct {
		Raw string `json:"raw"`
	} `json:"actual"`
	Expected *struct {
		Raw string `json:"raw"`
	} `json:"expected"`
}

// Findings reads the run's report: each instance that is not valid, keyed by its status code, at its package.json. The
// report gives no line. An instance of the manifest the plan placed for itself is not one. One anywhere else is not
// dropped: the run did not read what the plan placed, so it did not run.
func (Syncpack) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	if _, err := readConfig(req.Config); err != nil {
		return wire.FindingsResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/have", "no run in what was gathered")
	}
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	instances, why := report(run, req.Scratch)
	if why != "" {
		return notRun(why)
	}
	read := map[string]bool{}
	out := []wire.Finding{}
	for _, in := range instances {
		file, under := placed(in, req.Scratch)
		read[file] = read[file] || under
		if in.StatusType == "Valid" {
			continue
		}
		severity, known := severities[in.Severity]
		if !known || !slices.Contains(codes, in.StatusCode) {
			return notRun(fmt.Sprintf("syncpack reported %q at severity %q, which this plugin does not know", in.StatusCode, in.Severity))
		}
		if !under || !slices.Contains(req.Fixtures, file) {
			if under && file == manifestName {
				continue
			}
			return notRun(fmt.Sprintf("syncpack reported an issue at %s, which is neither a fixture nor a file the plan placed, so the run is not of what was placed", scratch.Text(in.Package, req.Scratch)))
		}
		msg := in.Dependency + " " + in.Actual.Raw
		if in.Expected != nil && in.Expected.Raw != "" {
			msg += " -> expected " + in.Expected.Raw
		}
		out = append(out, wire.Finding{Key: in.StatusCode, Message: msg, Path: file, Severity: severity})
	}
	// A file that syncpack left out, by the config's source or an ignore file above the run, reads as clean.
	for _, f := range req.Fixtures {
		if !read[f] {
			return notRun(fmt.Sprintf("syncpack reported nothing of %s, so it did not read it", f))
		}
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

func slashed(p string) string { return strings.ReplaceAll(p, `\`, "/") }

// placed is an instance's file as a path in the scratch folder, and whether it is under it.
func placed(in instance, dir string) (string, bool) {
	file, under := strings.CutPrefix(slashed(in.Package), strings.TrimSuffix(slashed(dir), "/")+"/")
	return path.Clean(file), under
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

// report reads a run: its instances, or why it is not a run that finished. syncpack exits 0 or 1 with one JSON object a
// line on stdout, and 1 with nothing there when it cannot do its work, a config it cannot load among them. A run that
// exits 1 for what it found says so on stderr; the npm launcher also exits 1 for a binary that a signal killed.
func report(run *wire.Result, dir string) ([]instance, string) {
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	if run.Cut != nil && *run.Cut {
		return nil, "syncpack's report was cut short, so it is not the whole run"
	}
	text := ""
	if run.Stdout != nil {
		text = strings.TrimSpace(run.Stdout.Text())
	}
	said := ""
	if run.Stderr != nil {
		said = strings.Join(strings.Fields(run.Stderr.Text()), " ")
	}
	// A run that exits 0 may print no line; one that exits 1 reports what failed it.
	if exit == 0 || exit == 1 && text != "" && strings.Contains(said, "Issues found") {
		var out []instance
		for line := range strings.SplitSeq(text, "\n") {
			if line == "" {
				continue
			}
			var in instance
			if err := json.Unmarshal([]byte(line), &in); err != nil || in.StatusCode == "" || in.StatusType == "" {
				return nil, fmt.Sprintf("syncpack exited %d and printed a line that is no report", exit)
			}
			out = append(out, in)
		}
		return out, ""
	}
	why := fmt.Sprintf("syncpack exited %d and printed no report", exit)
	if exit == 1 && text != "" {
		why = "syncpack exited 1 and never said it had finished, so its report may be part of one"
	}
	if said != "" {
		why += ": " + scratch.Text(said, dir)
	}
	return nil, why
}
