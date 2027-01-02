package main

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Danger provides plan, entries, findings and build.
type Danger struct{ plugin.Unsupported }

const (
	program = "danger"
	target  = "config"
)

// fixture is the one example file of a run: a manifest, by a plain path.
func fixture(fixtures []string) (string, error) {
	if len(fixtures) != 1 {
		return "", plugin.Refusedf("/body/fixtures", "a run judges one file of a manifest before and after, and %d were given", len(fixtures))
	}
	f := fixtures[0]
	if plugin.RefuseUnsafePath(0, f) != nil || path.Clean(f) != f || strings.ContainsAny(f, "*?[]{}") {
		return "", plugin.Refusedf("/body/fixtures/0", "the fixture %q is not a plain relative path inside the project", f)
	}
	parts := strings.Split(strings.ToLower(f), "/")
	if slices.Contains(parts, "node_modules") {
		return "", plugin.Refusedf("/body/fixtures/0", "the fixture %q lies below node_modules, which holds the project's packages", f)
	}
	if parts[0] == ruleFolder {
		return "", plugin.Refusedf("/body/fixtures/0", "the fixture %q lies below %s, where the plugin places its rule file", f, ruleFolder)
	}
	// Another name could be one Babel looks for in the run's folder, such as babel.config.js, and run as code.
	if base := path.Base(f); base != "package.json" && base != "go.mod" {
		return "", plugin.Refusedf("/body/fixtures/0", "the fixture %q is not named package.json or go.mod, the manifests the rule reads", f)
	}
	return f, refusePath("/body/fixtures/0", f)
}

// sides are the two documents of the example file that was read, before and after a --- line.
func sides(have []wire.Result, name string) (before, after string, err error) {
	for _, h := range have {
		if h.Kind != wire.KindRead {
			continue
		}
		for _, f := range h.Files {
			if f.Path != name {
				continue
			}
			parts := strings.Split(string(f.Data.Data), "\n---\n")
			if len(parts) != 2 {
				return "", "", plugin.Refusedf("/body/have", "%s holds %d documents, and a run judges two: the manifest before, a --- line, then after", name, len(parts))
			}
			return parts[0] + "\n", parts[1], nil
		}
	}
	return "", "", plugin.Unreadablef("/body/have", "the example file %s was not read", name)
}

// Plan is three rounds for a run, and for the config a read of a built file that came without its bytes:
//
//	read: the example file
//	git:  the repository of the two commits the plugin writes from it
//	run:  danger local over them, and no step where git did not make them
func (Danger) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != target {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the %s target, not %s", target, req.Target)
	}
	if err := plugin.RefuseUnsafePaths(req.Config); err != nil {
		return wire.PlanResponse{}, err
	}
	if req.For == wire.ForConfig {
		out := wire.PlanResponse{Steps: []wire.Step{}, Final: true}
		for i, c := range req.Config {
			if c.Data == nil {
				out.Steps = append(out.Steps, wire.Step{Read: &wire.Read{Glob: c.Path}})
			} else if _, err := settings([]wire.Config{c}, nil); err != nil {
				return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/config/%d/data", i), "%s is not a file build writes", c.Path)
			}
		}
		return out, nil
	}
	name, err := fixture(req.Fixtures)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if req.Round == 0 {
		return wire.PlanResponse{Steps: []wire.Step{{Read: &wire.Read{Glob: name}}}}, nil
	}
	stream, base, head, err := example(req.Have, name)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	switch req.Round {
	case 1:
		return wire.PlanResponse{Steps: gitSteps(stream)}, nil
	case 2:
		if notMade(req.Have, req.Scratch, base, head) != "" {
			return wire.PlanResponse{Final: true, Steps: []wire.Step{}}, nil
		}
		return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: &wire.Run{
			Program: program, Level: wire.LevelIsolated,
			Place: []wire.File{
				{Path: rulePath, Data: wire.Bytes{Data: ruleFile}},
				{Path: packagePath, Data: wire.Bytes{Data: []byte(packageText)}},
			},
			Argv: []string{"local", "--base", base, "--failOnErrors", "--outputJSON", "--dangerfile", rulePath},
		}}}}, nil
	}
	return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 2", req.Round)
}

// Findings reads the run's report: each line a rule failed or warned about is a finding of the example file, at the
// level the built file gives the rule. A rule that file has off gives none.
func (Danger) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	name, err := fixture(req.Fixtures)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	set, err := settings(req.Config, nil)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	last := runAt(req.Have, dangerRound, 0)
	if last == nil {
		_, base, head, err := example(req.Have, name)
		if err != nil {
			return wire.FindingsResponse{}, err
		}
		why := notMade(req.Have, req.Scratch, base, head)
		if why == "" {
			why = "Danger was not run"
		}
		return wire.FindingsResponse{Why: why, Findings: []wire.Finding{}}, nil
	}
	got, why := findings(last, req.Scratch, ruleIDs, []string{name})
	if why != "" {
		return wire.FindingsResponse{Why: why, Findings: []wire.Finding{}}, nil
	}
	out := []wire.Finding{}
	for _, f := range got {
		// With no built file, as in a proof of the rule file alone, every rule is on as it says.
		if len(set) > 0 {
			level, on := set[f.Key]
			if !on {
				continue
			}
			f.Severity = level
		}
		out = append(out, f)
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}
