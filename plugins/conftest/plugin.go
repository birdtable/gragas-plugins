package main

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Conftest provides plan, entries and findings. It has no rank (a policy rule has no value to compare) and no build or
// compare: its rules are the project's own policy files.
type Conftest struct{ plugin.Unsupported }

const program = "conftest"

// Plan reads the config and the policy files, in rounds, and for a run then runs `conftest test`.
//
//	round 0 (only if conftest.toml came with no bytes): read conftest.toml
//	next round: read each policy folder's .rego files (final for a config read)
//	next round (run only): conftest test, with the policy files placed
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
		steps := make([]wire.Step, 0, len(s.policy))
		for _, p := range s.policy {
			steps = append(steps, wire.Step{Read: &wire.Read{Glob: policyGlob(p)}})
		}
		return wire.PlanResponse{Steps: steps, Final: req.For == wire.ForConfig}, nil
	case req.Round == policyRound+1 && req.For == wire.ForRun:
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

// runPlan is the run: the policy files, placed where the policy flags name them, and the fixtures.
func runPlan(req wire.PlanRequest, s settings) (wire.PlanResponse, error) {
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to test")
	}
	// The run holds each policy file to what Entries holds it to.
	j := judgedBy(s, req.Have)
	for _, r := range req.Have {
		if r.Kind != wire.KindRead {
			continue
		}
		for _, f := range r.Files {
			if !strings.HasSuffix(f.Path, ".rego") {
				continue
			}
			if _, _, err := readPolicy(f.Path, f.Data.Text(), j); err != nil {
				return wire.PlanResponse{}, err
			}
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
	for _, p := range s.policy {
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
		if loadsAsPolicy(f, s.policy) {
			return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/body/fixtures/%d", i), "the fixture %q lies where Conftest loads policy files from", f)
		}
		argv = append(argv, "{scratch}/"+f)
	}
	var place []wire.File
	// A file of the config set is in the scratch folder already, and a step places a file only where none is.
	seen := map[string]bool{}
	for _, c := range req.Config {
		seen[c.Path] = true
	}
	for _, r := range req.Have {
		if r.Kind != wire.KindRead {
			continue
		}
		for _, f := range r.Files {
			if strings.HasSuffix(f.Path, ".rego") && !seen[f.Path] {
				seen[f.Path] = true
				place = append(place, f)
			}
		}
	}
	sort.Slice(place, func(i, j int) bool { return place[i].Path < place[j].Path })
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: &wire.Run{
		Program: program, Argv: argv, Place: place, Level: wire.LevelIsolated,
	}}}}, nil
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
	j := judgedBy(s, req.Have)
	byKey := map[string]wire.Severity{}
	for _, r := range req.Have {
		if r.Kind != wire.KindRead {
			continue
		}
		for _, f := range r.Files {
			if !strings.HasSuffix(f.Path, ".rego") {
				continue
			}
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
	}
	out := make([]wire.Entry, 0, len(byKey))
	for key, sev := range byKey {
		out = append(out, wire.Entry{Key: key, On: true, Severity: sev})
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// judgedBy is the namespaces the run reads: with all-namespaces, the package of each policy file.
func judgedBy(s settings, have []wire.Result) judged {
	j := judged{all: s.allNamespaces, namespaces: s.namespaces}
	if j.all {
		j.namespaces = packagesIn(have)
	}
	return j
}

// packagesIn is the package of each policy file that was read. A file that cannot be read gives none, and readPolicy
// refuses it.
func packagesIn(have []wire.Result) []string {
	var out []string
	for _, r := range have {
		for _, f := range r.Files {
			if r.Kind == wire.KindRead && strings.HasSuffix(f.Path, ".rego") {
				pkg, _ := regoRules(f.Data.Text())
				out = append(out, pkg)
			}
		}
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
	Warnings   []message `json:"warnings"`
	Failures   []message `json:"failures"`
	Exceptions []message `json:"exceptions"`
}

type message struct {
	Msg      string `json:"msg"`
	Metadata struct {
		Query string `json:"query"`
	} `json:"metadata"`
}

// Findings reads the JSON of the run: a failure is an error and a warning a warning, each keyed by the rule that
// raised it (the query of its metadata, data.<package>.<rule>). Conftest exits 1 for findings and for a failure of its
// own, so a run is told by what is on stdout: a JSON list with a result for every file the run named. Conftest 0.71.1
// prints null, and exits 0, where --namespace is a pattern that matches no package (runner/test.go); with combine it
// answers for all the files as one, named Combined (parser/parser.go). An exit of 1 with nothing raised is a failure
// of its own too.
func (Conftest) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	var run *wire.Result
	for i := range req.Have {
		if req.Have[i].Kind == wire.KindRun {
			run = &req.Have[i]
		}
	}
	if run == nil {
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
	var results []result
	exit := -1
	if run.Exit != nil {
		exit = *run.Exit
	}
	if exit != 0 && exit != 1 || json.Unmarshal([]byte(run.Stdout.Text()), &results) != nil {
		why := fmt.Sprintf("conftest exited %d and printed no results", exit)
		if line := firstLine(strings.TrimSpace(run.Stderr.Text())); line != "" {
			why += ": " + scratch.Text(line, req.Scratch)
		}
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	answered := map[string]bool{}
	for _, r := range results {
		answered[scratch.Path(r.Filename, req.Scratch)] = true
	}
	named := req.Fixtures
	if s.combine {
		named = []string{"Combined"}
	}
	for _, f := range named {
		if !answered[f] {
			return notRun(fmt.Sprintf("conftest exited %d and gave no result for %s", exit, f))
		}
	}
	out := []wire.Finding{}
	add := func(r result, ms []message, sev wire.Severity, fallback string) {
		for _, m := range ms {
			key := strings.TrimPrefix(m.Metadata.Query, "data.")
			if key == "" {
				key = r.Ns + "." + fallback
			}
			out = append(out, wire.Finding{Key: key, Message: m.Msg, Path: scratch.Path(r.Filename, req.Scratch), Severity: sev})
		}
	}
	for _, r := range results {
		if len(r.Exceptions) > 0 {
			return notRun(fmt.Sprintf("conftest reported exceptions for %s, so a rule they name did not fire", scratch.Path(r.Filename, req.Scratch)))
		}
		add(r, r.Failures, wire.SeverityError, "deny")
		add(r, r.Warnings, wire.SeverityWarning, "warn")
	}
	if exit == 1 && len(out) == 0 {
		return notRun("conftest exited 1 and raised nothing")
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}
