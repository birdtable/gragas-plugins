package main

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Compare says where the project's conftest.toml keeps a policy of the rulebook from running: its policy list is
// without the rulebook's folder, or its namespace list leaves the policy's package out. A config the plugin does not
// serve is unread. It sees no flag of a command line, no file that command is given and no CONFTEST_ variable.
func (Conftest) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	folders, names := map[string][]string{}, map[string]string{}
	var rules []string
	for _, pkg := range req.Packages {
		for _, e := range pkg.Entries {
			for _, rule := range e.Rules {
				if _, ok := names[rule]; !ok {
					names[rule] = e.Key
					rules = append(rules, rule)
				}
				if !slices.Contains(folders[rule], pkg.Folder) {
					folders[rule] = append(folders[rule], pkg.Folder)
				}
			}
		}
	}
	var loc located
	found := false
	for _, f := range req.Own {
		if f.Path == configFile {
			loc, found = located{f.Data.Text(), ""}, true
		}
	}
	s, err := readSettings(loc, found)
	if err != nil {
		out.Unread = append(out.Unread, wire.Unread{File: configFile, Why: err.Error()})
		return out, nil
	}
	line := keyLine(loc.text, "namespace")
	for _, rule := range rules {
		switch {
		case !slices.Contains(s.policy, presetsDir):
			out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: folders[rule]})
		// With no namespace key the run line's --all-namespaces is all that decides.
		case line > 0 && !s.allNamespaces && !slices.Contains(s.namespaces, "gragas."+names[rule]):
			looser := true
			out.Lines = append(out.Lines, wire.CompareLine{File: configFile, Line: line, EndLine: line, Rule: rule, Folders: folders[rule], Verdict: wire.VerdictWeaker, Looser: &looser})
		}
	}
	return out, nil
}

// keyLine is the line of the config that sets key, and 0 where none does.
func keyLine(text, key string) int {
	n := 0
	for l := range strings.Lines(text) {
		n++
		name, _, ok := strings.Cut(l, "=")
		if ok && strings.EqualFold(strings.Trim(name, " \t\"'"), key) {
			return n
		}
	}
	return 0
}
