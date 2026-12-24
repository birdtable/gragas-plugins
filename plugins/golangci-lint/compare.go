package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare reads the project's own file beside the built one and answers each line of it. What it cannot judge is in
// unread, and is never counted as held.

// comparison is one reading of one own file.
type comparison struct {
	ours  *yaml.Node
	file  string
	on    []string
	rules map[string][]string
	seen  map[string]int
	resp  *compareResponse
}

func (p *plug) compare(r compareRequest) (compareResponse, error) {
	resp := compareResponse{Lines: []comparedLine{}, Unread: []comparedLine{}}
	at := slices.IndexFunc(r.Built, func(f wire.File) bool { return f.Path == mergeFile })
	if at < 0 {
		return resp, plugin.Refusedf("/built", "the built files hold no %s", mergeFile)
	}
	ours, err := document(r.Built[at].Data.Raw())
	if err != nil {
		return resp, plugin.Refusedf(fmt.Sprintf("/built/%d", at), "%v", err)
	}
	folded, err := fold(ours)
	if err != nil {
		return resp, plugin.Refusedf(fmt.Sprintf("/built/%d", at), "%v", err)
	}
	rules := map[string][]string{}
	for _, pkg := range r.Packages {
		for _, e := range pkg.Entries {
			rules[e.Key] = append(rules[e.Key], e.Rules...)
		}
	}
	seen := map[string]int{}
	for _, f := range r.Own {
		theirs, err := document(f.Data.Raw())
		if err != nil {
			resp.Unread = append(resp.Unread, comparedLine{File: f.Path, Line: 1, EndLine: 1, Folders: []string{}, Theirs: err.Error()})
			continue
		}
		c := comparison{ours: ours, file: f.Path, on: rulebookLinters(ours, folded), rules: rules, seen: seen, resp: &resp}
		c.walk(theirs, nil)
	}
	return resp, nil
}

// line answers one line of the own file: a finding for each rule of linter, and one with no rule where it names none.
func (c comparison) line(n *yaml.Node, linter, verdict, ours, theirs, looser string) {
	out := comparedLine{File: c.file, Line: n.Line, EndLine: lastLine(n), Folders: []string{}, Verdict: verdict, Ours: ours, Theirs: theirs, Looser: looser}
	add := func(to *[]comparedLine) {
		rules := slices.Clone(c.rules[linter])
		slices.Sort(rules)
		if len(rules) == 0 {
			*to = append(*to, out)
			return
		}
		for _, r := range slices.Compact(rules) {
			one := out
			one.Rule = r
			*to = append(*to, one)
		}
	}
	if verdict == "" {
		add(&c.resp.Unread)
		return
	}
	add(&c.resp.Lines)
}

func lastLine(n *yaml.Node) int {
	last := n.Line
	for _, c := range n.Content {
		last = max(last, lastLine(c))
	}
	return last
}

func (c comparison) held(linter string) bool {
	return slices.ContainsFunc(c.on, func(on string) bool { return strings.EqualFold(on, linter) })
}

// walk goes down the own file, at the folded path at.
func (c comparison) walk(n *yaml.Node, at []string) {
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, v := n.Content[i], n.Content[i+1]
		segs, err := keySegments(key.Value)
		if err != nil {
			c.line(key, "", "", "", err.Error(), "")
			continue
		}
		path := append(slices.Clone(at), segs...)
		switch {
		case v.Kind == yaml.MappingNode:
			c.walk(v, path)
		case v.Kind == yaml.SequenceNode:
			for _, item := range v.Content {
				c.item(item, path)
			}
		default:
			c.value(key, v, path)
		}
	}
}

// twice is whether the own files have said this already.
func (c comparison) twice(n *yaml.Node, linter, said string) bool {
	if first, ok := c.seen[said]; ok {
		c.line(n, linter, verdictTwice, "first at line "+strconv.Itoa(first), text(n), "")
		return true
	}
	c.seen[said] = n.Line
	return false
}

// linterOf is the linter a settings path is of.
func linterOf(path []string) string {
	if len(path) > 2 && path[0] == "linters" && path[1] == "settings" {
		return path[2]
	}
	return ""
}

// item is one row of a list of the own file.
func (c comparison) item(n *yaml.Node, path []string) {
	at := strings.Join(path, ".")
	linter := linterOf(path)
	if c.twice(n, linter, at+"\x00"+text(n)) {
		return
	}
	switch at {
	case "linters.enable":
		name := linterName(n.Value)
		if c.held(name) {
			c.line(n, name, verdictCovered, name, name, "")
			return
		}
		c.line(n, name, verdictExtra, "", name, "")
	case "linters.disable":
		name := linterName(n.Value)
		if c.held(name) {
			c.line(n, name, verdictWeaker, "on", "off", "theirs")
			return
		}
		c.line(n, name, verdictExtra, "", text(n), "")
	case "linters.exclusions.rules", "severity.rules":
		c.row(n, at)
	case "linters.exclusions.paths", "linters.exclusions.paths-except", "linters.exclusions.presets":
		c.line(n, "", verdictWeaker, "", text(n), "theirs")
	default:
		if linter == "" {
			c.line(n, "", verdictExtra, "", text(n), "")
			return
		}
		had := valueAt(c.ours, path)
		switch {
		case had == nil:
			c.line(n, linter, verdictExtra, "", text(n), "")
		case slices.ContainsFunc(had.Content, func(h *yaml.Node) bool { return text(h) == text(n) }):
			c.line(n, linter, verdictCovered, text(n), text(n), "")
		case denies(at):
			// Another thing forbidden takes nothing from what the rulebook forbids.
			c.line(n, linter, verdictExtra, "", text(n), "")
		default:
			c.line(n, linter, "", "", text(n), "")
		}
	}
}

// denies is whether a row of the list at the folded path only forbids more.
func denies(at string) bool {
	return strings.HasSuffix(at, ".deny") || at == "linters.settings.forbidigo.forbid" || at == "linters.settings.gomodguard_v2.blocked"
}

// row is one row of exclusions or severities.
func (c comparison) row(n *yaml.Node, at string) {
	named := valueAt(n, []string{"linters"})
	if named == nil || named.Kind != yaml.SequenceNode || len(named.Content) == 0 {
		c.line(n, "", verdictWeaker, "", text(n), "theirs")
		return
	}
	any := false
	for _, l := range named.Content {
		name := linterName(l.Value)
		if !c.held(name) {
			continue
		}
		any = true
		if sev := valueAt(n, []string{"severity"}); at == "severity.rules" && sev != nil && sev.Value == defaultSeverity {
			c.line(n, name, verdictStricter, "", text(n), "ours")
			continue
		}
		c.line(n, name, verdictWeaker, "", text(n), "theirs")
	}
	if !any {
		c.line(n, "", verdictExtra, "", text(n), "")
	}
}

// value is one scalar of the own file.
func (c comparison) value(key, n *yaml.Node, path []string) {
	at := strings.Join(path, ".")
	linter := linterOf(path)
	if c.twice(key, linter, at) {
		return
	}
	now := text(n)
	had := valueAt(c.ours, path)
	switch {
	case had != nil && text(had) == now:
		c.line(key, linter, verdictCovered, now, now, "")
	case at == "linters.default" && (strings.EqualFold(n.Value, "none") || strings.EqualFold(n.Value, "fast")):
		c.line(key, "", verdictWeaker, "standard", now, "theirs")
	case len(path) == 2 && path[0] == "issues" && strings.HasPrefix(path[1], "new") && now != "false" && now != `""`:
		c.line(key, "", verdictWeaker, "", now, "theirs")
	case at == "run.tests" && now == "false", at == "linters.fast-only" && now != "false":
		c.line(key, "", verdictWeaker, "", now, "theirs")
	case at == "severity.default" && now != `"`+defaultSeverity+`"`:
		c.line(key, "", verdictWeaker, `"`+defaultSeverity+`"`, now, "theirs")
	case linter == "":
		c.line(key, "", verdictExtra, "", now, "")
	case had == nil && !c.held(linter):
		c.line(key, linter, verdictExtra, "", now, "")
	case had == nil:
		// The linter's own default stands where the built file writes nothing, and it is not known here.
		c.line(key, linter, "", "", now, "")
	default:
		var a, b any
		if n.Decode(&a) != nil || had.Decode(&b) != nil {
			c.line(key, linter, "", text(had), now, "")
			return
		}
		switch side, known := stricter(linter+"."+strings.Join(path[3:], "."), a, b); {
		case !known:
			c.line(key, linter, "", text(had), now, "")
		case side < 0:
			c.line(key, linter, verdictStricter, text(had), now, "ours")
		case side > 0:
			c.line(key, linter, verdictWeaker, text(had), now, "theirs")
		default:
			c.line(key, linter, verdictCovered, text(had), now, "")
		}
	}
}
