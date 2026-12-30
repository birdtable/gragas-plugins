package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"

	yaml "go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// audit is what the entries ask of one audit: nothing is on for an audit no entry has.
type audit struct {
	bound    bool
	on       bool
	severity wire.Severity
	paths    []string
	rules    []string
	folders  []string
}

// Compare says how each setting of the project's own file stands against the entries, and which audits of theirs the
// built file does not give with no line of the project's to say why.
func (Zizmor) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	ours, err := asked(req.Packages)
	if err != nil {
		return out, err
	}
	at := slices.IndexFunc(req.Built, func(f wire.File) bool { return path.Base(f.Path) == placedName })
	if at < 0 {
		return out, plugin.Refusedf("/built", "the built files hold no %s", placedName)
	}
	built, err := decode(req.Built[at].Data.Raw())
	if err != nil {
		return out, plugin.Refusedf(fmt.Sprintf("/built/%d", at), "%v", err)
	}
	set := map[string]rule{}
	for _, f := range req.Own {
		theirs, err := decode(f.Data.Raw())
		var doc yaml.Node
		if err == nil {
			err = yaml.Unmarshal(f.Data.Raw(), &doc)
		}
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			continue
		}
		for _, id := range slices.Sorted(maps.Keys(theirs.Rules)) {
			set[id] = theirs.Rules[id]
			compared(&out, f.Path, &doc, id, theirs.Rules[id], built.Rules[id], ours[id])
		}
	}
	for _, id := range slices.Sorted(maps.Keys(ours)) {
		a, b, own := ours[id], built.Rules[id], set[id]
		if !a.on {
			continue
		}
		lower := b.Remap.Severity != "" && rank(severities[b.Remap.Severity]) < rank(a.severity)
		policies, _ := b.Config["policies"].(map[string]any)
		if b.Disable && !own.Disable || lower && own.Remap.Severity == "" || id == unpinned && policies["*"] != "hash-pin" && own.Config["policies"] == nil {
			for _, r := range a.rules {
				out.Missing = append(out.Missing, wire.MissingRule{Rule: r, Folders: a.folders})
			}
		}
	}
	return out, nil
}

// asked is what the entries ask of each audit, over every package.
func asked(packages []wire.BuildPackage) (map[string]audit, error) {
	entries, _, err := joined(packages, nil, nil)
	if err != nil {
		return nil, err
	}
	out := map[string]audit{}
	for _, e := range entries {
		paths, err := listed(e, "/packages")
		if err != nil {
			return nil, err
		}
		a := audit{bound: true, on: !e.Off, severity: e.Severity, paths: paths, rules: e.Rules, folders: []string{}}
		for _, pkg := range packages {
			if slices.ContainsFunc(pkg.Entries, func(o wire.BuildEntry) bool { return o.Key == e.Key && !o.Off }) {
				a.folders = append(a.folders, pkg.Folder)
			}
		}
		out[e.Key] = a
	}
	return out, nil
}

// compared adds the lines of one audit of the project's file. An audit no entry has is the project's own.
func compared(out *wire.CompareResponse, file string, doc *yaml.Node, id string, theirs, merged rule, ours audit) {
	line := func(member string, verdict wire.Verdict, said string) {
		start, end := linesOf(doc, id, member)
		l := wire.CompareLine{File: file, Line: start, EndLine: end, Folders: append([]string{}, ours.folders...), Verdict: verdict, Theirs: text(said)}
		if verdict == wire.VerdictWeaker || verdict == wire.VerdictStricter {
			looser := verdict == wire.VerdictWeaker
			l.Looser = &looser
		}
		if len(ours.rules) == 0 {
			out.Lines = append(out.Lines, l)
		}
		for _, r := range ours.rules {
			l.Rule = r
			out.Lines = append(out.Lines, l)
		}
	}
	if !ours.bound {
		start, end := linesOf(doc, id, "")
		out.Lines = append(out.Lines, wire.CompareLine{File: file, Line: start, EndLine: end, Folders: []string{}, Verdict: wire.VerdictExtra, Theirs: text(id)})
		return
	}
	if !ours.on {
		if !merged.Disable {
			line("", wire.VerdictStricter, id+" is on")
		}
		return
	}
	if theirs.Disable {
		line("disable", wire.VerdictWeaker, "disable: true")
	}
	if len(theirs.Ignore) > 0 {
		line("ignore", wire.VerdictWeaker, "ignore: "+whole(slices.Sorted(slices.Values(theirs.Ignore))))
	}
	if s := theirs.Remap.Severity; s != "" {
		verdict := wire.VerdictCovered
		switch got, want := rank(severities[s]), rank(ours.severity); {
		case got < want:
			verdict = wire.VerdictWeaker
		case got > want:
			verdict = wire.VerdictStricter
		}
		line("remap", verdict, "severity: "+s)
	}
	if len(theirs.Config) == 0 {
		return
	}
	policies, ok := theirs.Config["policies"].(map[string]any)
	if id != unpinned || !ok || len(theirs.Config) > 1 {
		start, _ := linesOf(doc, id, "config")
		out.Unread = append(out.Unread, wire.Unread{File: file, Why: fmt.Sprintf("line %d: whether the config of %s loosens it is not known", start, id)})
		return
	}
	verdict := wire.VerdictCovered
	for _, p := range slices.Sorted(maps.Keys(policies)) {
		// A path by hash is no looser than any entry, and one by ref is held where the entries list it.
		if policies[p] == "hash-pin" || policies[p] == nil || policies[p] == "ref-pin" && slices.Contains(ours.paths, p) {
			continue
		}
		verdict = wire.VerdictWeaker
	}
	line("config", verdict, "policies: "+whole(policies))
}

// linesOf are the first and last line of a member of an audit's rule, of the whole rule for "" or a member the file
// writes by an alias or a merge key, and 1 where the audit itself is written that way.
func linesOf(doc *yaml.Node, id, member string) (int, int) {
	if len(doc.Content) == 0 {
		return 1, 1
	}
	_, rules := at(doc.Content[0], "rules")
	key, value := at(rules, id)
	if key == nil {
		return 1, 1
	}
	if k, v := at(value, member); k != nil {
		key, value = k, v
	}
	return key.Line, max(key.Line, last(value))
}

// at is the key and value of name in a mapping, nil where it has none.
func at(n *yaml.Node, name string) (key, value *yaml.Node) {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == name {
			return n.Content[i], n.Content[i+1]
		}
	}
	return nil, nil
}

func last(n *yaml.Node) int {
	line := n.Line
	for _, c := range n.Content {
		line = max(line, last(c))
	}
	return line
}

// whole is v as JSON, map keys sorted: what a line says of a list or a map, so that it changes with any member.
func whole(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// text is s as a value of an answer: a string always marshals.
func text(s string) wire.Value {
	b, _ := json.Marshal(s)
	return b
}
