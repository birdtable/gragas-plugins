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

// presetsDir is where the rulebook's policies stand in a project. The run line names it.
const presetsDir = ".gragas/presets/conftest"

// shownName is the file build answers where it writes no policy.
const shownName = "shown.json"

// policyName is what an entry's key may be: one step of a package name, which is also the policy file's name. Two keys
// never give one package or one file, also where a file system does not tell cases apart.
var policyName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// policy is an entry's options: the policy's text, what the script makes or fetches for it, if anything (a list, a test
// or link report, today's date), and "lines" where it reads its files by their lines.
type policy struct {
	Rego   string `json:"rego"`
	List   string `json:"list"`
	Report string `json:"report"`
	Today  bool   `json:"today"`
	Read   string `json:"read"`
}

// Build writes one policy file for each entry that runs, and beside them the config, the capabilities file and the
// start script of the run line. A rule at report, and a rule left out everywhere, is in no file. One left out of some folders alone runs there too, and is said as not done.
func (Conftest) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: []wire.NotDone{}}
	// The mark is the one foreign text in the start script.
	if strings.ContainsAny(req.Mark, "\r\n") {
		return wire.BuildResponse{}, plugin.Refusedf("/mark", "the mark is not one line")
	}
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
	built := map[string]policy{}
	beside := map[string]map[string]json.RawMessage{}
	patterns := map[string][]string{}
	atRoot := map[string]bool{}
	for _, pkg := range req.Packages {
		for _, e := range pkg.Entries {
			if pkg.Folder == "" && !e.Off {
				atRoot[e.Key] = true
			}
		}
	}
	severity := map[string]wire.Severity{}
	// denies is the rules of an entry at error: its policy ends the gate red.
	denies := map[string]bool{}
	for i, pkg := range req.Packages {
		for j, e := range pkg.Entries {
			if e.Off || !slices.ContainsFunc(e.Rules, func(r string) bool { return !gone[r] }) {
				continue
			}
			p, err := readEntry(e, fmt.Sprintf("/packages/%d/entries/%d", i, j))
			if err != nil {
				return wire.BuildResponse{}, err
			}
			if first, ok := built[e.Key]; ok && first != p {
				return wire.BuildResponse{}, plugin.Refusedf(fmt.Sprintf("/packages/%d/entries/%d/options", i, j), "the policy %q has two texts, and one project holds one", e.Key)
			}
			built[e.Key] = p
			beside[e.Key] = besideRego(e)
			// A run hands every policy the files of all the patterns, whatever one entry narrows.
			where := []string{}
			if pkg.Folder != "" {
				where = []string{pkg.Folder}
			}
			said := func(what, why string) {
				for _, r := range e.Rules {
					if !gone[r] {
						out.NotDone = append(out.NotDone, wire.NotDone{Rule: r, What: what, Folders: where, Why: why})
					}
				}
			}
			for _, f := range e.Files {
				in, ok := inside(f, pkg.Folder)
				if !ok {
					said("files", f+" cannot be held to the package's folder, and names files outside it too")
				}
				if !patterned(in) {
					return wire.BuildResponse{}, plugin.Refusedf(fmt.Sprintf("/packages/%d/entries/%d/files", i, j), "the policy %q has the pattern %q: a pattern holds letters, digits and / . _ - * alone, and no empty part, . or ..", e.Key, in)
				}
				patterns[e.Key] = append(patterns[e.Key], in)
			}
			if len(e.Exempt) > 0 {
				said("exempt", "a policy judges every file of the run, the exempt ones too")
			}
			if pkg.Folder != "" && !atRoot[e.Key] {
				said("entry", "one run holds for the whole project, so the policy of this folder judges every folder")
			}
			severity[e.Key] = wire.SeverityError
			if e.Severity == wire.SeverityWarning {
				severity[e.Key] = wire.SeverityWarning
				continue
			}
			for _, r := range e.Rules {
				denies[r] = true
				if e.Trial && !gone[r] {
					out.NotDone = append(out.NotDone, wire.NotDone{Rule: r, What: "level", Folders: []string{pkg.Folder}, Why: "the policy's deny rule ends the run red, also for a rule on trial"})
				}
			}
		}
	}
	// The run line's exit code comes from the rule's word in the policy, so no level the project sets makes a deny pass.
	for _, l := range req.Level {
		if l.Level == wire.SetWarn && denies[l.Rule] {
			out.NotDone = append(out.NotDone, wire.NotDone{Rule: l.Rule, What: "level-warn", Folders: l.Folders, Why: "the policy's deny rule ends the run red whatever level the project sets"})
		}
	}
	var ours []scripted
	for _, key := range slices.Sorted(maps.Keys(built)) {
		ours = append(ours, scripted{key, patterns[key], built[key].List, built[key].Report, built[key].Today, built[key].Read == readLines})
		p := built[key]
		text := p.Rego
		added := !strings.HasSuffix(text, "\n")
		if added {
			text += "\n"
		}
		head := header(said{Severity: severity[key], Options: beside[key], Added: added})
		if req.Mark != "" {
			head = "# " + req.Mark + "\n" + head
		}
		out.Files = append(out.Files, wire.BuiltFile{Path: key + ".rego", Text: head + text, Role: wire.RoleBuilt})
	}
	if len(out.Files) > 0 {
		config := ""
		if req.Mark != "" {
			config = "# " + req.Mark + "\n"
		}
		out.Files = append(out.Files,
			wire.BuiltFile{Path: builtConfig, Text: config, Role: wire.RoleBuilt},
			wire.BuiltFile{Path: builtCapabilities, Text: marked(req.Mark), Role: wire.RoleBuilt},
			wire.BuiltFile{Path: builtScript, Text: script(req.Mark, ours), Role: wire.RoleBuilt})
		return out, nil
	}
	// A build answers at least one file: with no policy it is one the run never reads.
	report := []wire.RuleLevel{}
	for _, l := range req.Level {
		if l.Level == wire.SetReport {
			report = append(report, l)
		}
	}
	shown, err := json.MarshalIndent(struct {
		Report []wire.RuleLevel  `json:"report"`
		Shown  []wire.RuleChange `json:"shown"`
	}{report, append([]wire.RuleChange{}, req.Shown...)}, "", "  ")
	if err != nil {
		return wire.BuildResponse{}, plugin.Bugf("the shown file does not marshal: %v", err)
	}
	out.Files = append(out.Files, wire.BuiltFile{Path: shownName, Text: string(shown) + "\n", Role: wire.RoleShown})
	return out, nil
}

// inside is a pattern of an entry, counted from the root, as it holds in a package's folder: one that names the folder
// first, or one at any depth, which the folder is put before. It answers false for any other, and gives it as it is.
func inside(pattern, folder string) (string, bool) {
	switch {
	case folder == "" || strings.HasPrefix(pattern, folder+"/"):
		return pattern, true
	case strings.HasPrefix(pattern, "**/"):
		return folder + "/" + pattern, true
	}
	return pattern, false
}

// unserved says what of a policy's options the script does not serve, "" where it serves them all. build asks it of an
// entry's options, and readBuilt of those a placed policy states.
func unserved(p policy) string {
	switch {
	case p.Read != "" && p.Read != readLines:
		return fmt.Sprintf("says read %q, and the one word is %q", p.Read, readLines)
	case p.List != "" && p.List != pnpmLicences:
		return fmt.Sprintf("asks for the list %q, and the script makes %q alone", p.List, pnpmLicences)
	case p.Report != "" && reportFiles[p.Report] == "":
		return fmt.Sprintf("asks for the report %q, and the script reads those of %s alone", p.Report, strings.Join(slices.Sorted(maps.Keys(reportFiles)), ", "))
	}
	return ""
}

// besideRego is the entry's options but for the policy's text, as given: the header holds them, and the text stands
// below it, so that a placed policy reads back with the options it was built from. readEntry has read them.
func besideRego(e wire.BuildEntry) map[string]json.RawMessage {
	var options map[string]json.RawMessage
	_ = json.Unmarshal([]byte(e.Options), &options)
	delete(options, "rego")
	return options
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
		return p, plugin.Refusedf(at+"/options", "the policy %q needs its options to hold rego, and beside it list, report, today and read alone", e.Key)
	}
	// The decoder takes a key in any casing, and entries reads back the exact words alone.
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(e.Options), &keys); err != nil || slices.ContainsFunc(slices.Collect(maps.Keys(keys)), func(k string) bool {
		return k != "rego" && !slices.Contains(statedKeys, k)
	}) {
		return p, plugin.Refusedf(at+"/options", "the policy %q needs its options to hold rego, and beside it list, report, today and read alone", e.Key)
	}
	if why := unserved(p); why != "" {
		return p, plugin.Refusedf(at+"/options", "the policy %q %s", e.Key, why)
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
	// Conftest exits 0 where there are warnings alone, so the rule's word is the entry's severity.
	if len(e.Files) == 0 {
		return p, plugin.Refusedf(at+"/files", "the policy %q names no files, and it is run over the files its entry names alone", e.Key)
	}
	// Conftest runs such a rule wherever it stands, so the word is refused anywhere after the package line.
	switch rest := withoutPackage(blanked); {
	case e.Severity == wire.SeverityWarning && denyRe.MatchString(rest):
		return p, plugin.Refusedf(at+"/options", "the policy %q has a deny rule, which ends the run red, in an entry at warning", e.Key)
	case e.Severity != wire.SeverityWarning && warnRe.MatchString(rest):
		return p, plugin.Refusedf(at+"/options", "the policy %q has a warn rule, which never ends the run red, in an entry at error", e.Key)
	}
	return p, nil
}
