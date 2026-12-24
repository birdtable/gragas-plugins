package main

import (
	"fmt"
	"slices"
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
	seen  map[string]bool
	resp  *compareResponse
}

func (p *plug) compare(r compareRequest) (compareResponse, error) {
	resp := compareResponse{Lines: []comparedLine{}, Missing: []missingRule{}, Unread: []unreadFile{}}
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
	seen := map[string]bool{}
	for _, f := range r.Own {
		theirs, err := document(f.Data.Raw())
		if err != nil {
			resp.Unread = append(resp.Unread, unreadFile{File: f.Path, Why: err.Error()})
			continue
		}
		c := comparison{ours: ours, file: f.Path, on: rulebookLinters(ours, folded), rules: rules, seen: seen, resp: &resp}
		c.walk(theirs, nil)
		resp.Missing = append(resp.Missing, missingFrom(theirs, r.Packages, c.on)...)
	}
	return resp, nil
}

// line answers one line of the own file: a finding for each rule of linter, and one with no rule where it names none.
func (c comparison) line(n *yaml.Node, linter, verdict, ours, theirs, looser string) {
	// A line with no verdict is one that cannot be judged, and it is never counted as held.
	if verdict == "" {
		c.resp.Unread = append(c.resp.Unread, unreadFile{File: c.file, Why: fmt.Sprintf("line %d: whether %s is looser than the rulebook's is not known", n.Line, theirs)})
		return
	}
	out := comparedLine{File: c.file, Line: n.Line, EndLine: lastLine(n), Folders: []string{}, Verdict: verdict, Theirs: theirs}
	if ours != "" {
		out.Ours = ours
	}
	if looser != "" {
		its := looser == "theirs"
		out.Looser = &its
	}
	rules := slices.Clone(c.rules[linter])
	slices.Sort(rules)
	if len(rules) == 0 {
		c.resp.Lines = append(c.resp.Lines, out)
		return
	}
	for _, r := range slices.Compact(rules) {
		one := out
		one.Rule = r
		c.resp.Lines = append(c.resp.Lines, one)
	}
}

// missingFrom are the rules whose linter the own file does not run: one it disables, or one it does not enable and
// that golangci-lint does not run by itself.
func missingFrom(theirs *yaml.Node, packages []packageEntries, on []string) []missingRule {
	names := func(path ...string) []string {
		var out []string
		if n := valueAt(theirs, path); n != nil {
			for _, item := range n.Content {
				out = append(out, linterName(item.Value))
			}
		}
		return out
	}
	enabled, disabled := names("linters", "enable"), names("linters", "disable")
	byDefault := valueAt(theirs, []string{"linters", "default"})
	runs := func(key string) bool {
		name := linterName(key)
		switch {
		case slices.Contains(disabled, name):
			return false
		case slices.Contains(enabled, name):
			return true
		case byDefault != nil && strings.EqualFold(byDefault.Value, "all"):
			return true
		case byDefault != nil && !strings.EqualFold(byDefault.Value, "standard"):
			return false
		}
		return slices.Contains(standardLinters(), name)
	}
	var out []missingRule
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			if runs(e.Key) || !slices.ContainsFunc(on, func(l string) bool { return strings.EqualFold(l, e.Key) }) {
				continue
			}
			for _, rule := range e.Rules {
				i := slices.IndexFunc(out, func(m missingRule) bool { return m.Rule == rule })
				if i < 0 {
					out = append(out, missingRule{Rule: rule, Folders: []string{pkg.Folder}})
				} else if !slices.Contains(out[i].Folders, pkg.Folder) {
					out[i].Folders = append(out[i].Folders, pkg.Folder)
				}
			}
		}
	}
	return out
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
	if c.seen[said] {
		c.line(n, linter, verdictTwice, "", text(n), "")
		return true
	}
	c.seen[said] = true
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
	named := linter
	if at == "linters.enable" || at == "linters.disable" {
		named = linterName(n.Value)
	}
	if c.twice(n, named, at+"\x00"+text(n)) {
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
	if c.twice(key, linter, at+"\x00"+text(n)) {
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
