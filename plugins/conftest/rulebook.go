package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The rulebook's policies run apart from the project's own, with every setting as a flag, and with a config file and a
// capabilities file the plugin places itself, so the project's conftest.toml changes nothing there.

// capabilities is what a policy of the rulebook may call: OPA 1.21.1's list, without what reaches the network, the
// process, the clock or chance, and with none of Conftest's own functions, two of which read any file.
//
//go:embed capabilities.json
var capabilities []byte

const (
	placedCapabilities = ".gragas-conftest/capabilities.json"
	placedConfig       = ".gragas-conftest/conftest.toml"
)

// run is how a policy's files are read: one run serves the policies that share it.
type run struct {
	Parser  string `json:"parser,omitempty"`
	Combine bool   `json:"combine,omitempty"`
}

// said is what build writes above a policy, for the run and the findings to read.
type said struct {
	run
	Severity wire.Severity `json:"severity"`
}

const headerStart = "# gragas-run: "

func header(r run, severity wire.Severity) string {
	text, _ := json.Marshal(said{r, severity})
	return headerStart + string(text) + "\n"
}

// built is a policy file of the rulebook, as it stands in the project.
type built struct {
	path, name string
	run        run
	severity   wire.Severity
}

// split is the policy files that were read: the project's own, and the rulebook's. It refuses a file of the rulebook's
// folder that is not what build writes there, since every file of a package is one policy.
func split(have []wire.Result) ([]wire.File, []built, error) {
	var theirs []wire.File
	var ours []built
	seen := map[string]bool{}
	for _, r := range have {
		if r.Kind != wire.KindRead {
			continue
		}
		for _, f := range r.Files {
			if !strings.HasSuffix(f.Path, ".rego") || seen[f.Path] {
				continue
			}
			seen[f.Path] = true
			if !strings.HasPrefix(f.Path, presetsDir+"/") {
				theirs = append(theirs, f)
				continue
			}
			p, err := readBuilt(f.Path, f.Data.Text())
			if err != nil {
				return nil, nil, err
			}
			ours = append(ours, p)
		}
	}
	slices.SortFunc(ours, func(a, b built) int { return strings.Compare(a.name, b.name) })
	return theirs, ours, nil
}

func readBuilt(name, text string) (built, error) {
	p := built{path: name, name: strings.TrimSuffix(path.Base(name), ".rego")}
	blanked, line, why := blank(text)
	if why != "" {
		return p, plugin.Refusedf("/have", "%s line %d: %s", name, line, why)
	}
	var h said
	found := false
	for l := range strings.Lines(text) {
		if rest, ok := strings.CutPrefix(l, headerStart); ok {
			found = json.Unmarshal([]byte(rest), &h) == nil
			break
		}
	}
	if !found || name != presetsDir+"/"+p.name+".rego" || !policyName.MatchString(p.name) || regoPackage(blanked) != "gragas."+p.name {
		return p, plugin.Refusedf("/have", "%s is not a policy the rulebook wrote; gragas preset --apply writes its files again", name)
	}
	p.run, p.severity = h.run, h.Severity
	return p, nil
}

// own is the policy paths of the config that are the project's.
func own(policy []string) []string {
	var out []string
	for _, p := range policy {
		if p != presetsDir && !strings.HasPrefix(p, presetsDir+"/") {
			out = append(out, p)
		}
	}
	return out
}

// projectRuns is false only where the rulebook's policies are the only ones: Conftest fails a run with none.
func projectRuns(theirs []wire.File, ours []built) bool { return len(theirs) > 0 || len(ours) == 0 }

// groups is the policies by how their files are read, in the order of their names.
func groups(ours []built) [][]built {
	var order []run
	by := map[run][]built{}
	for _, p := range ours {
		if _, ok := by[p.run]; !ok {
			order = append(order, p.run)
		}
		by[p.run] = append(by[p.run], p)
	}
	out := make([][]built, 0, len(order))
	for _, r := range order {
		out = append(out, by[r])
	}
	return out
}

func rulebookSteps(ours []built, fixtures []string) []wire.Step {
	var steps []wire.Step
	for _, group := range groups(ours) {
		argv := []string{"test", "--config-file", "{scratch}/" + placedConfig, "--capabilities", "{scratch}/" + placedCapabilities,
			"--output", "json", "--no-color", "--show-builtin-errors", "--no-fail=false", "--suppress-exceptions=false",
			"--quiet=false", "--ignore=", "--all-namespaces=false",
			"--parser=" + group[0].run.Parser, fmt.Sprintf("--combine=%t", group[0].run.Combine)}
		// Each policy file is named, so no other file of the folder is loaded.
		for _, p := range group {
			argv = append(argv, "--policy", "{scratch}/"+p.path, "--namespace", "gragas."+p.name)
		}
		for _, f := range fixtures {
			argv = append(argv, "{scratch}/"+f)
		}
		steps = append(steps, wire.Step{Run: &wire.Run{Program: program, Argv: argv, Level: wire.LevelIsolated,
			Place: []wire.File{
				{Path: placedCapabilities, Data: wire.Bytes{Data: capabilities}},
				{Path: placedConfig, Data: wire.Bytes{Data: []byte{}}},
			}}})
	}
	return steps
}

// rulebookFindings is the findings of the rulebook's runs, or why they did not run. Every file and policy of a run has
// a result with something checked: a result of nothing is a policy that never fired.
func rulebookFindings(ours []built, runs []wire.Result, dir string, fixtures []string) ([]wire.Finding, string) {
	all := groups(ours)
	if len(runs) != len(all) {
		return nil, fmt.Sprintf("the rulebook's policies need %d runs, and %d were gathered", len(all), len(runs))
	}
	out := []wire.Finding{}
	for i, group := range all {
		results, _, why := printed(runs[i], dir)
		if why != "" {
			return nil, why
		}
		checked := map[[2]string]bool{}
		for _, r := range results {
			file := scratch.Path(r.Filename, dir)
			if len(r.Exceptions) > 0 {
				return nil, fmt.Sprintf("conftest reported exceptions for %s, so a rule they name did not fire", file)
			}
			at := slices.IndexFunc(group, func(p built) bool { return "gragas."+p.name == r.Ns })
			if at < 0 {
				continue
			}
			if r.Successes+len(r.Failures)+len(r.Warnings) > 0 {
				checked[[2]string{file, r.Ns}] = true
			}
			for _, m := range slices.Concat(r.Failures, r.Warnings) {
				out = append(out, wire.Finding{Key: group[at].name, Message: m.Msg, Path: file, Severity: group[at].severity})
			}
		}
		named := fixtures
		if group[0].run.Combine {
			named = []string{"Combined"}
		}
		for _, p := range group {
			for _, f := range named {
				if !checked[[2]string{f, "gragas." + p.name}] {
					return nil, fmt.Sprintf("conftest checked nothing of the policy %s in %s", p.name, f)
				}
			}
		}
	}
	return out, ""
}
