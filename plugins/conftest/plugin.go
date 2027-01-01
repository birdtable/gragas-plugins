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

// Conftest provides plan, entries, findings, build and compare. It has no rank: a policy rule has no value to compare.
// Its rules are the project's own policy files, and the rulebook's, which build writes and rulebook.go runs apart.
type Conftest struct{ plugin.Unsupported }

const program = "conftest"

// Plan reads the config and the policy files, in rounds, and for a run then runs `conftest test`.
//
//	round 0 (only if conftest.toml came with no bytes): read conftest.toml
//	next round: read each policy folder's .rego files (final for a config read)
//	next round (run only): conftest test, over the policy files where they were read
func (Conftest) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "config" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the config target, not %s", req.Target)
	}
	for i, f := range req.Config {
		if !plain(f.Path) {
			return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "the config path %q is not a plain relative path inside the project", f.Path)
		}
	}
	loc, ok, need := findConfig(req.Config, req.Have)
	policyRound := 0
	if need {
		if req.Round == 0 {
			return wire.PlanResponse{Steps: []wire.Step{{Read: &wire.Read{Glob: configFile}}}}, nil
		}
		return wire.PlanResponse{}, plugin.Unreadablef("/have", "%s was asked for and not given", configFile)
	}
	if bareConfig(req.Config) {
		policyRound = 1
	}
	s, err := readSettings(loc, ok)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	switch {
	case req.Round == policyRound:
		steps := []wire.Step{}
		for _, p := range own(s.policy) {
			steps = append(steps, wire.Step{Read: &wire.Read{Glob: policyGlob(p)}})
		}
		steps = append(steps, wire.Step{Read: &wire.Read{Glob: policyGlob(presetsDir)}})
		return wire.PlanResponse{Steps: steps, Final: req.For == wire.ForConfig}, nil
	case req.Round == policyRound+1 && req.For == wire.ForRun:
		_, ours, err := rulebooks(req.Config, req.Have, req.Fixtures)
		if err != nil {
			return wire.PlanResponse{}, err
		}
		if !slices.ContainsFunc(ours, readsLines) {
			return runPlan(req, s)
		}
		// A round is left for the run only where conftest.toml came with its bytes.
		if policyRound > 0 {
			return wire.PlanResponse{}, plugin.Refusedf("/config", "%s came with no bytes, and a policy that reads lines needs the round that reading it takes", configFile)
		}
		steps, err := fixtureReads(req.Fixtures)
		return wire.PlanResponse{Steps: steps}, err
	case req.Round == 2 && policyRound == 0 && req.For == wire.ForRun:
		return runPlan(req, s)
	}
	return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round %d", req.Round, policyRound)
}

// bareConfig is true when the engine named conftest.toml with no bytes, so the plan spends round 0 reading it.
func bareConfig(config []wire.Config) bool {
	for _, c := range config {
		if c.Path == configFile && c.Data == nil {
			return true
		}
	}
	return false
}

func policyGlob(p string) string {
	if strings.HasSuffix(p, ".rego") {
		return p
	}
	return p + "/**/*.rego"
}

// runPlan is the run: the policy files, which the policy flags name in the folder they were read in, and the fixtures.
// No file is placed: a step places a file only where none is.
func runPlan(req wire.PlanRequest, s settings) (wire.PlanResponse, error) {
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to test")
	}
	theirs, ours, err := rulebooks(req.Config, req.Have, req.Fixtures)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	// The run holds each policy file of the project to what Entries holds it to.
	j := judgedBy(s, theirs)
	for _, f := range theirs {
		if _, _, err := readPolicy(f.Path, f.Data.Text(), j); err != nil {
			return wire.PlanResponse{}, err
		}
	}
	argv := []string{"test", "--output", "json", "--no-color"}
	// Conftest reads conftest.<ext> from the folder it runs in when no config file is named to it. The run names
	// conftest.toml when the project has one, so the tool reads the file the plan read; with none, a file it would find
	// by itself is refused, since the plan never read it.
	if slices.ContainsFunc(req.Config, func(c wire.Config) bool { return c.Path == configFile }) {
		argv = append(argv, "--config-file", "{scratch}/"+configFile)
	} else {
		for i, c := range req.Config {
			if searched(c.Path) {
				return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "%q is a file Conftest would read for its config, and the plan reads only %s", c.Path, configFile)
			}
		}
		for i, f := range req.Fixtures {
			if searched(f) {
				return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/body/fixtures/%d", i), "the fixture %q is a file Conftest would read for its config, and the plan reads only %s", f, configFile)
			}
		}
	}
	for _, p := range own(s.policy) {
		argv = append(argv, "--policy", "{scratch}/"+p)
	}
	if s.allNamespaces {
		argv = append(argv, "--all-namespaces")
	} else {
		for _, n := range s.namespaces {
			argv = append(argv, "--namespace", n)
		}
	}
	for i, f := range req.Fixtures {
		if !plain(f) {
			return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/body/fixtures/%d", i), "the fixture %q is not a plain relative path inside the project", f)
		}
		// gragas refuses a fixture with the name of a config file before it asks; this is the second wall, since the
		// handed policy's own text would be judged in the fixture's place.
		from := append(slices.Clone(s.policy), presetsDir)
		for _, p := range ours {
			from = append(from, p.path)
		}
		if loadsAsPolicy(f, from) {
			return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/body/fixtures/%d", i), "the fixture %q lies where Conftest loads policy files from", f)
		}
		argv = append(argv, "{scratch}/"+f)
	}
	steps := []wire.Step{}
	if projectRuns(theirs, ours) {
		steps = append(steps, wire.Step{Run: &wire.Run{Program: program, Argv: argv, Level: wire.LevelIsolated}})
	}
	rulebook, err := rulebookSteps(ours, req.Fixtures, req.Have)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	return wire.PlanResponse{Final: true, Steps: append(steps, rulebook...)}, nil
}

// loadsAsPolicy is whether Conftest would load the file at f as a policy: a .rego file that a policy path names, or
// that lies in a folder one names or below it. Case is folded, since a file system may not tell cases apart.
func loadsAsPolicy(f string, policy []string) bool {
	if !strings.EqualFold(path.Ext(f), ".rego") {
		return false
	}
	parts := strings.Split(f, "/")
	return slices.ContainsFunc(policy, func(p string) bool {
		under := strings.Split(p, "/")
		return len(under) <= len(parts) && slices.EqualFunc(parts[:len(under)], under, strings.EqualFold)
	})
}

// Entries are the rules of the policy files: each deny, violation or warn rule, as Conftest names it in a result.
func (Conftest) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "config" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the config target, not %s", req.Target)
	}
	loc, ok, need := findConfig(req.Config, req.Have)
	if need {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "%s was named and not read", configFile)
	}
	s, err := readSettings(loc, ok)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	theirs, ours, err := rulebooks(req.Config, req.Have, nil)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	j := judgedBy(s, theirs)
	byKey, options := map[string]wire.Severity{}, map[string]wire.Value{}
	for _, f := range theirs {
		pkg, rules, err := readPolicy(f.Path, f.Data.Text(), j)
		if err != nil {
			return wire.EntriesResponse{}, err
		}
		if !j.has(pkg) || strings.HasSuffix(f.Path, "_test.rego") {
			continue
		}
		for _, rule := range rules {
			key := pkg + "." + rule.name
			// A rule written twice, or in two files, is one entry: the stricter word stands.
			if old, dup := byKey[key]; !dup || rule.severity == wire.SeverityError && old != wire.SeverityError {
				byKey[key] = rule.severity
			}
		}
	}
	for _, p := range ours {
		byKey[p.name] = p.severity
		options[p.name] = p.options
	}
	out := make([]wire.Entry, 0, len(byKey))
	for key, sev := range byKey {
		// A policy of the project's own has no options: none of its keys is a name of ours.
		out = append(out, wire.Entry{Key: key, On: true, Severity: sev, Options: options[key]})
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// judgedBy is the namespaces the run reads: with all-namespaces, the package of each policy file.
func judgedBy(s settings, files []wire.File) judged {
	j := judged{all: s.allNamespaces, namespaces: s.namespaces}
	if j.all {
		j.namespaces = packagesIn(files)
	}
	return j
}

// packagesIn is the package of each policy file that was read. A file that cannot be read gives none, and readPolicy
// refuses it.
func packagesIn(files []wire.File) []string {
	var out []string
	for _, f := range files {
		pkg, _ := regoRules(f.Data.Text())
		out = append(out, pkg)
	}
	return out
}

// readPolicy is the package and the rules of the policy file at name. It refuses a file that keeps the plugin from
// saying which rules fire: Conftest takes a rule's failures out where an exception rule of its namespace names it
// (policy/engine.go), so a rule of a policy with exceptions may never fire. A test file is held to this too.
func readPolicy(name, text string, j judged) (string, []rule, error) {
	blanked, line, why := blank(text)
	if why != "" {
		return "", nil, plugin.Refusedf("/have", "%s line %d: %s", name, line, why)
	}
	pkg := regoPackage(blanked)
	switch {
	case pkg == "":
		return "", nil, plugin.Refusedf("/have", "%s: its package line is not read", name)
	case pkg == "gragas" || strings.HasPrefix(pkg, "gragas."):
		return "", nil, plugin.Refusedf("/have", "%s: its package %s is the rulebook's, and a policy of the project's takes another", name, pkg)
	case j.isException(pkg):
		return "", nil, plugin.Refusedf("/have", "%s: its package %s holds exceptions, and a rule they name never fires", name, pkg)
	}
	if n := wordLine(blanked); n > 0 && j.has(pkg) {
		return "", nil, plugin.Refusedf("/have", "%s line %d: a policy with exceptions is not read, since a rule may never fire", name, n)
	}
	if n, part := partLine(withoutPackage(blanked), j.below(pkg)); n > 0 {
		return "", nil, plugin.Refusedf("/have", "%s line %d: a rule that reaches into the package below, %s.%s, is not read, since a rule there may never fire", name, n, pkg, part)
	}
	return pkg, heads(blanked), nil
}

// result is one file's result in the JSON `conftest test --output json` prints.
type result struct {
	Filename   string    `json:"filename"`
	Ns         string    `json:"namespace"`
	Successes  int       `json:"successes"`
	Warnings   []message `json:"warnings"`
	Failures   []message `json:"failures"`
	Exceptions []message `json:"exceptions"`
}

type message struct {
	Msg      string `json:"msg"`
	Metadata struct {
		Query string `json:"query"`
		// File is what a policy of the rulebook says it is about: its input is every file at once.
		File string `json:"file"`
	} `json:"metadata"`
}

// Findings reads the JSON of the run: a failure is an error and a warning a warning, each keyed by the rule that
// raised it (the query of its metadata, data.<package>.<rule>). Conftest exits 1 for findings and for a failure of its
// own, so a run is told by what is on stdout: a JSON list with a result for every file the run named. Conftest 0.71.1
// prints null, and exits 0, where --namespace is a pattern that matches no package (runner/test.go); with combine it
// answers for all the files as one, named Combined (parser/parser.go). An exit of 1 with nothing raised is a failure
// of its own too.
func (Conftest) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	var runs []wire.Result
	for _, r := range req.Have {
		if r.Kind == wire.KindRun {
			runs = append(runs, r)
		}
	}
	if len(runs) == 0 {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	loc, ok, need := findConfig(req.Config, req.Have)
	if need {
		return wire.FindingsResponse{}, plugin.Unreadablef("/have", "%s was named and not read", configFile)
	}
	s, err := readSettings(loc, ok)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	theirs, ours, err := rulebooks(req.Config, req.Have, req.Fixtures)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	out := []wire.Finding{}
	if projectRuns(theirs, ours) {
		named := req.Fixtures
		if s.combine {
			named = []string{"Combined"}
		}
		found, why := readRun(runs[0], req.Scratch, named)
		if why != "" {
			return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
		}
		out, runs = found, runs[1:]
	}
	found, why := rulebookFindings(ours, runs, req.Scratch, req.Fixtures)
	if why != "" {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	return wire.FindingsResponse{Ran: true, Findings: append(out, found...)}, nil
}

// printed is a run's results, or why it did not run.
func printed(run wire.Result, dir string) ([]result, int, string) {
	var results []result
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	if exit != 0 && exit != 1 || json.Unmarshal([]byte(run.Stdout.Text()), &results) != nil {
		why := fmt.Sprintf("conftest exited %d and printed no results", exit)
		if line := firstLine(strings.TrimSpace(run.Stderr.Text())); line != "" {
			why += ": " + scratch.Text(line, dir)
		}
		return nil, exit, why
	}
	return results, exit, ""
}

// readRun is the findings of the project's own run, over the files it named, or why it did not run.
func readRun(run wire.Result, dir string, named []string) ([]wire.Finding, string) {
	results, exit, why := printed(run, dir)
	if why != "" {
		return nil, why
	}
	answered := map[string]bool{}
	for _, r := range results {
		answered[scratch.Path(r.Filename, dir)] = true
	}
	for _, f := range named {
		if !answered[f] {
			return nil, fmt.Sprintf("conftest exited %d and gave no result for %s", exit, f)
		}
	}
	out := []wire.Finding{}
	add := func(r result, ms []message, sev wire.Severity, fallback string) {
		for _, m := range ms {
			key := strings.TrimPrefix(m.Metadata.Query, "data.")
			if key == "" {
				key = r.Ns + "." + fallback
			}
			out = append(out, wire.Finding{Key: key, Message: m.Msg, Path: scratch.Path(r.Filename, dir), Severity: sev})
		}
	}
	for _, r := range results {
		if len(r.Exceptions) > 0 {
			return nil, fmt.Sprintf("conftest reported exceptions for %s, so a rule they name did not fire", scratch.Path(r.Filename, dir))
		}
		add(r, r.Failures, wire.SeverityError, "deny")
		add(r, r.Warnings, wire.SeverityWarning, "warn")
	}
	if exit == 1 && len(out) == 0 {
		return nil, "conftest exited 1 and raised nothing"
	}
	return out, ""
}
