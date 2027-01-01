package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// presetsDir is where the rulebook's policies stand in a project. conftest.toml names it in policy.
const presetsDir = ".gragas/presets/conftest"

// policyName is what an entry's key may be: one step of a package name, which is also the policy file's name. Two keys
// never give one package or one file, also where a file system does not tell cases apart.
var policyName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

var parserName = regexp.MustCompile(`^[a-z0-9]+$`)

// policy is an entry's options: the policy's text, and how its files are read.
type policy struct {
	Rego    string `json:"rego"`
	Parser  string `json:"parser,omitempty"`
	Combine bool   `json:"combine,omitempty"`
}

// Build writes one policy file for each entry that runs. A rule at report, and a rule left out everywhere, is in no
// file. One left out of some folders alone runs there too, and is said as not done.
func (Conftest) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: []wire.NotDone{}}
	gone := map[string]bool{}
	leave := func(rule string, folders []string) {
		if len(folders) == 0 {
			gone[rule] = true
			return
		}
		out.NotDone = append(out.NotDone, wire.NotDone{Rule: rule, What: "folders", Folders: folders, Why: "a policy judges every file it is given, so it runs in these folders too"})
	}
	for _, l := range req.LeftOut {
		leave(l.Rule, l.Folders)
	}
	for _, l := range req.Level {
		if l.Level == wire.SetReport {
			leave(l.Rule, l.Folders)
		}
	}
	warned := map[string]bool{}
	for _, l := range req.Level {
		if l.Level != wire.SetWarn {
			continue
		}
		if len(l.Folders) == 0 {
			warned[l.Rule] = true
			continue
		}
		out.NotDone = append(out.NotDone, wire.NotDone{Rule: l.Rule, What: "level-warn", Folders: l.Folders, Why: "a policy has one level for the whole project"})
	}
	built := map[string]policy{}
	severity := map[string]wire.Severity{}
	for i, pkg := range req.Packages {
		for j, e := range pkg.Entries {
			if !slices.ContainsFunc(e.Rules, func(r string) bool { return !gone[r] }) {
				continue
			}
			p, err := readEntry(e, fmt.Sprintf("/packages/%d/entries/%d", i, j))
			if err != nil {
				return wire.BuildResponse{}, err
			}
			if first, ok := built[e.Key]; ok && first != p {
				return wire.BuildResponse{}, plugin.Refusedf(fmt.Sprintf("/packages/%d/entries/%d/options", i, j), "the policy %q has two texts or two ways to read its files, and one project holds one", e.Key)
			}
			built[e.Key] = p
			// A policy is a warning where its entry is, or where every rule of it is set to warn.
			sev := wire.SeverityError
			if e.Severity == wire.SeverityWarning || !slices.ContainsFunc(e.Rules, func(r string) bool { return !warned[r] && !gone[r] }) {
				sev = wire.SeverityWarning
			}
			if severity[e.Key] != wire.SeverityError {
				severity[e.Key] = sev
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(built)) {
		p := built[key]
		text := p.Rego
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		head := header(run{Parser: p.Parser, Combine: p.Combine}, severity[key])
		if req.Mark != "" {
			head = "# " + req.Mark + "\n" + head
		}
		out.Files = append(out.Files, wire.BuiltFile{Path: key + ".rego", Text: head + text, Role: wire.RoleBuilt})
	}
	if len(out.Files) > 0 {
		out.Lines = append(out.Lines, wire.AddLine{Folder: "", File: configFile, At: "/policy", Form: wire.FormList, Target: presetsDir})
	}
	return out, nil
}

// readEntry is an entry's policy. It refuses what would make a policy of ours pass in silence: a package that is not
// its own, an exception, which takes failures out, and a text with no rule Conftest runs, which gives a result with
// nothing checked and no error.
func readEntry(e wire.BuildEntry, at string) (policy, error) {
	var p policy
	if !policyName.MatchString(e.Key) {
		return p, plugin.Refusedf(at+"/key", "the policy name %q is not lower-case letters, digits and underscores, starting with a letter", e.Key)
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(e.Options)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil || p.Rego == "" {
		return p, plugin.Refusedf(at+"/options", "the policy %q needs its options to hold rego, and may hold parser and combine", e.Key)
	}
	if p.Parser != "" && !parserName.MatchString(p.Parser) {
		return p, plugin.Refusedf(at+"/options", "the policy %q names %q, which is not a parser's name", e.Key, p.Parser)
	}
	blanked, line, why := blank(p.Rego)
	if why != "" {
		return p, plugin.Refusedf(at+"/options", "the policy %q, line %d: %s", e.Key, line, why)
	}
	if want := "gragas." + e.Key; regoPackage(blanked) != want {
		return p, plugin.Refusedf(at+"/options", "the policy %q does not start with the line package %s", e.Key, want)
	}
	if n := wordLine(blanked); n > 0 {
		return p, plugin.Refusedf(at+"/options", "the policy %q, line %d: a policy with exceptions may never fire", e.Key, n)
	}
	if len(heads(blanked)) == 0 {
		return p, plugin.Refusedf(at+"/options", "the policy %q has no deny, violation or warn rule, so it would check nothing", e.Key)
	}
	return p, nil
}
