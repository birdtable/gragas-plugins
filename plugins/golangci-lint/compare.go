package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare reads the project's own file beside the built one and answers each line of it. What it cannot judge is in
// unread, and is never counted as held.

// comparison is one reading of one own file. ours is what the entries say, never what the built file holds: the
// built file has the project's own lines in it, and a value of theirs would be compared with itself.
type comparison struct {
	ours     *yaml.Node
	file     string
	on       []string
	rules    map[string][]string
	severity map[string]wire.Severity
	seen     map[string]bool
	folders  []string
	resp     *wire.CompareResponse
	// added are the depguard rules that are the project's own (ownRules).
	added map[string]bool
}

// entryValues are the settings the entries give each linter, joined as build joins them, and each linter's level.
func entryValues(packages []wire.BuildPackage) (*yaml.Node, map[string]wire.Severity, error) {
	uses := map[string][]use{}
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			uses[e.Key] = append(uses[e.Key], use{folder: pkg.Folder, entry: e, live: e.Rules})
		}
	}
	settings := map[string]any{}
	severity := map[string]wire.Severity{}
	for key, of := range uses {
		if len(of[0].live) == 0 {
			return nil, nil, fmt.Errorf("the entry of %s names no rule", key)
		}
		joined, _ := joinUses(wire.BuildRequest{}, key, of)
		severity[key] = joined.Severity
		if len(joined.Options) > 0 {
			settings[key] = json.RawMessage(joined.Options)
		}
	}
	b, err := json.Marshal(map[string]any{"linters": map[string]any{"settings": settings}})
	if err != nil {
		return nil, nil, err
	}
	doc, err := document(b)
	return doc, severity, err
}

func (p *plug) Compare(r wire.CompareRequest) (wire.CompareResponse, error) {
	resp := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	at := slices.IndexFunc(r.Built, func(f wire.File) bool { return path.Base(f.Path) == mergeFile })
	if at < 0 {
		return resp, plugin.Refusedf("/built", "the built files hold no %s", mergeFile)
	}
	built, err := document(r.Built[at].Data.Raw())
	if err != nil {
		return resp, plugin.Refusedf(fmt.Sprintf("/built/%d", at), "%v", err)
	}
	ours, severity, err := entryValues(r.Packages)
	if err != nil {
		return resp, plugin.Refusedf("/packages", "%v", err)
	}
	rules := map[string][]string{}
	for _, pkg := range r.Packages {
		for _, e := range pkg.Entries {
			rules[e.Key] = append(rules[e.Key], e.Rules...)
		}
	}
	on := slices.Sorted(maps.Keys(rules))
	var own []*yaml.Node
	var read []wire.File
	for _, f := range r.Own {
		theirs, err := document(f.Data.Raw())
		if err != nil {
			resp.Unread = append(resp.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			continue
		}
		own, read = append(own, theirs), append(read, f)
	}
	added := ownRules(built, ours, own)
	for i, theirs := range own {
		// Each own file is in force where it stands, so a line is twice only within its own.
		c := comparison{ours: ours, file: read[i].Path, on: on, rules: rules, severity: severity, seen: map[string]bool{}, resp: &resp, added: added}
		c.walk(theirs, nil)
	}
	resp.Missing = append(resp.Missing, missingFrom(built, ours, own, r.Packages)...)
	return resp, nil
}

// said is s as a value of an answer.
func said(s string) wire.Value {
	b, _ := json.Marshal(s) // a string always marshals
	return b
}

// line answers one line of the own file: a finding for each rule of linter, and one with no rule where it names none.
func (c comparison) line(n *yaml.Node, linter string, verdict wire.Verdict, ours, theirs, looser string) {
	// A line with no verdict is one that cannot be judged, and it is never counted as held.
	if verdict == "" {
		c.resp.Unread = append(c.resp.Unread, wire.Unread{File: c.file, Why: fmt.Sprintf("line %d: whether %s is looser than the rulebook's is not known", n.Line, theirs)})
		return
	}
	out := wire.CompareLine{File: c.file, Line: n.Line, EndLine: lastLine(n), Folders: append([]string{}, c.folders...), Verdict: verdict, Theirs: said(theirs)}
	if ours != "" {
		out.Ours = said(ours)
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

// missingFrom are the rules whose linter does not get what the entry says from the built file: it does not run, or a
// setting of it is not there, or is neither the entry's value nor the project's. The built file answers this alone.
func missingFrom(built, ours *yaml.Node, own []*yaml.Node, packages []wire.BuildPackage) []wire.MissingRule {
	names := func(path ...string) []string {
		var out []string
		if n := valueAt(built, path); n != nil {
			for _, item := range n.Content {
				out = append(out, linterName(item.Value))
			}
		}
		return out
	}
	enabled, disabled := names("linters", "enable"), names("linters", "disable")
	byDefault := valueAt(built, []string{"linters", "default"})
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
	var got func(want *yaml.Node, path []string) bool
	got = func(want *yaml.Node, path []string) bool {
		if want.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(want.Content); i += 2 {
				if !got(want.Content[i+1], append(slices.Clone(path), strings.ToLower(want.Content[i].Value))) {
					return false
				}
			}
			return true
		}
		have := valueAt(built, path)
		if have == nil {
			return false
		}
		if want.Kind == yaml.SequenceNode {
			return !slices.ContainsFunc(want.Content, func(w *yaml.Node) bool {
				return !slices.ContainsFunc(have.Content, func(h *yaml.Node) bool { return text(h) == text(w) })
			})
		}
		return text(have) == text(want) || slices.ContainsFunc(own, func(o *yaml.Node) bool {
			said := valueAt(o, path)
			return said != nil && text(said) == text(have)
		})
	}
	var out []wire.MissingRule
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			path := []string{"linters", "settings", strings.ToLower(e.Key)}
			want := valueAt(ours, path)
			if runs(e.Key) && (want == nil || got(want, path)) {
				continue
			}
			for _, rule := range e.Rules {
				i := slices.IndexFunc(out, func(m wire.MissingRule) bool { return m.Rule == rule })
				if i < 0 {
					out = append(out, wire.MissingRule{Rule: rule, Folders: []string{pkg.Folder}})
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

// lists are the folded paths that hold a list and take findings out or linters off.
var lists = []string{"linters.enable", "linters.disable", "linters.exclusions.rules", "linters.exclusions.paths", "linters.exclusions.paths-except", "linters.exclusions.presets", "severity.rules"}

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
		// A list written as something else is not one the tool reads as the list: a string at disable is split on commas.
		if v.Kind != yaml.SequenceNode && slices.Contains(lists, strings.Join(path, ".")) {
			c.line(key, "", "", "", strings.Join(path, "."), "")
			continue
		}
		switch v.Kind {
		case yaml.MappingNode:
			c.walk(v, path)
		case yaml.SequenceNode:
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
		c.line(n, linter, wire.VerdictTwice, "", text(n), "")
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
			c.line(n, name, wire.VerdictCovered, name, name, "")
			return
		}
		c.line(n, name, wire.VerdictExtra, "", name, "")
	case "linters.disable":
		name := linterName(n.Value)
		if c.held(name) {
			c.line(n, name, wire.VerdictWeaker, "on", "off", "theirs")
			return
		}
		c.line(n, name, wire.VerdictExtra, "", text(n), "")
	case "linters.exclusions.rules", "severity.rules":
		c.row(n, at)
	case "linters.exclusions.paths", "linters.exclusions.paths-except", "linters.exclusions.presets":
		// The build leaves installed packages out itself (project_build.go).
		if at == "linters.exclusions.paths" && n.Value == installedPackages {
			c.line(n, "", wire.VerdictCovered, n.Value, n.Value, "")
			return
		}
		c.line(n, "", wire.VerdictWeaker, "", text(n), "theirs")
	case "formatters.exclusions.paths":
		if n.Value == installedPackages {
			c.line(n, "", wire.VerdictCovered, n.Value, n.Value, "")
			return
		}
		c.line(n, "", wire.VerdictExtra, "", text(n), "")
	default:
		if linter == "" {
			c.line(n, "", wire.VerdictExtra, "", text(n), "")
			return
		}
		had := valueAt(c.ours, path)
		switch {
		case c.newRule(path):
			c.line(n, linter, wire.VerdictExtra, "", text(n), "")
		case had == nil && (denies(at) || !c.held(linter)):
			c.line(n, linter, wire.VerdictExtra, "", text(n), "")
		case had == nil:
			// The list may take findings out, and the entries say nothing of it.
			c.line(n, linter, "", "", text(n), "")
		case slices.ContainsFunc(had.Content, func(h *yaml.Node) bool { return text(h) == text(n) }):
			c.line(n, linter, wire.VerdictCovered, text(n), text(n), "")
		case denies(at):
			// Another thing forbidden takes nothing from what the rulebook forbids.
			c.line(n, linter, wire.VerdictExtra, "", text(n), "")
		default:
			c.line(n, linter, "", "", text(n), "")
		}
	}
}

// newRule is whether path lies in a depguard rule that is the project's own. depguard judges a file by every rule that
// matches it (OpenPeeDeeP/depguard v2.2.1, whichLists), so such a rule only forbids more.
func (c comparison) newRule(path []string) bool {
	return len(path) >= 5 && strings.Join(path[:4], ".") == depguardRules && c.added[path[4]]
}

const depguardRules = "linters.settings.depguard.rules"

// ownRules are the names of the built file's depguard rules that are the project's own. settings.yml's rules are in no
// request, and build joins them to the entries' name by name, so the built file is asked: a name is the project's own
// where no entry has it, the built rule of it holds nothing the own files don't say, and every name the built file holds
// is an entry's or an own file's. With no rule of the entries', none is: depguard's list may be settings.yml's alone.
func ownRules(built, ours *yaml.Node, own []*yaml.Node) map[string]bool {
	entries := depguardValues(ours)
	if len(entries) == 0 {
		return nil
	}
	said := map[string]map[string]bool{}
	for _, o := range own {
		for name, values := range depguardValues(o) {
			if said[name] == nil {
				said[name] = map[string]bool{}
			}
			maps.Copy(said[name], values)
		}
	}
	out := map[string]bool{}
	for name, values := range depguardValues(built) {
		if entries[name] != nil {
			continue
		}
		if said[name] == nil {
			return nil
		}
		out[name] = true
		for v := range values {
			if !said[name][v] {
				delete(out, name)
			}
		}
	}
	return out
}

// depguardValues are what each depguard rule of a config holds, by the rule's folded name: each value and list row,
// with the folded path it stands at.
func depguardValues(doc *yaml.Node) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	add := func(path []string, v *yaml.Node) {
		if len(path) < 5 || strings.Join(path[:4], ".") != depguardRules {
			return
		}
		if out[path[4]] == nil {
			out[path[4]] = map[string]bool{}
		}
		out[path[4]][strings.Join(path[5:], ".")+"\x00"+text(v)] = true
	}
	var walk func(n *yaml.Node, path []string)
	walk = func(n *yaml.Node, path []string) {
		switch n.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				if segs, err := keySegments(n.Content[i].Value); err == nil {
					walk(n.Content[i+1], append(slices.Clone(path), segs...))
				}
			}
		case yaml.SequenceNode:
			for _, item := range n.Content {
				add(path, item)
			}
		default:
			add(path, n)
		}
	}
	walk(doc, nil)
	return out
}

// denies is whether a row of the list at the folded path only forbids more.
func denies(at string) bool {
	return strings.HasSuffix(at, ".deny") || at == "linters.settings.forbidigo.forbid" || at == "linters.settings.gomodguard_v2.blocked"
}

// rowFolder is the folder a row's path names, where it names one folder and no more.
var rowFolder = regexp.MustCompile(`^\^([A-Za-z0-9_-]+(?:/[A-Za-z0-9_-]+)*)/(?:\.\*)?$`)

// row is one row of exclusions or severities.
func (c comparison) row(n *yaml.Node, at string) {
	named := valueAt(n, []string{"linters"})
	if named == nil || named.Kind != yaml.SequenceNode || len(named.Content) == 0 {
		c.line(n, "", wire.VerdictWeaker, "", text(n), "theirs")
		return
	}
	// A row of another path is answered for everywhere, which says more than it does and never less.
	if p := valueAt(n, []string{"path"}); p != nil {
		if m := rowFolder.FindStringSubmatch(p.Value); m != nil {
			c.folders = []string{m[1]}
		}
	}
	any := false
	for _, l := range named.Content {
		name := linterName(l.Value)
		if !c.held(name) {
			continue
		}
		any = true
		if sev := valueAt(n, []string{"severity"}); at == "severity.rules" && sev != nil && sev.Value == defaultSeverity {
			if c.severity[name] == "error" {
				c.line(n, name, wire.VerdictCovered, defaultSeverity, text(n), "")
			} else {
				c.line(n, name, wire.VerdictStricter, "", text(n), "ours")
			}
			continue
		}
		c.line(n, name, wire.VerdictWeaker, "", text(n), "theirs")
	}
	if !any {
		c.line(n, "", wire.VerdictExtra, "", text(n), "")
	}
}

// fixed are the values the preset writes outside the linters' settings (paths.go), where any other shows less.
var fixed = map[string]string{
	"severity.default":             `"` + defaultSeverity + `"`,
	"issues.max-issues-per-linter": "0",
	"issues.max-same-issues":       "0",
	"issues.uniq-by-line":          "false",
}

// value is one scalar of the own file.
func (c comparison) value(key, n *yaml.Node, path []string) {
	at := strings.Join(path, ".")
	linter := linterOf(path)
	if c.twice(key, linter, at+"\x00"+text(n)) {
		return
	}
	// The version of the file's own format is no rule.
	if at == "version" {
		return
	}
	now := text(n)
	had := valueAt(c.ours, path)
	switch {
	case had != nil && text(had) == now:
		c.line(key, linter, wire.VerdictCovered, now, now, "")
	case at == "linters.default" && (strings.EqualFold(n.Value, "none") || strings.EqualFold(n.Value, "fast")):
		c.line(key, "", wire.VerdictWeaker, "standard", now, "theirs")
	case len(path) == 2 && path[0] == "issues" && strings.HasPrefix(path[1], "new") && now != "false" && now != `""`:
		c.line(key, "", wire.VerdictWeaker, "", now, "theirs")
	case at == "run.tests" && now == "false", at == "linters.fast-only" && now != "false":
		c.line(key, "", wire.VerdictWeaker, "", now, "theirs")
	case fixed[at] == now:
		c.line(key, "", wire.VerdictCovered, now, now, "")
	case fixed[at] != "":
		c.line(key, "", wire.VerdictWeaker, fixed[at], now, "theirs")
	case at == "linters.exclusions.generated" && strings.EqualFold(n.Value, "lax"):
		c.line(key, "", wire.VerdictWeaker, "", now, "theirs")
	case at == "linters.exclusions.generated" && had == nil && !strings.EqualFold(n.Value, "disable"):
		// strict is the tool's own default, and is looser only where the rulebook says disable, which is not known here.
		c.line(key, "", "", "", now, "")
	case linter == "":
		c.line(key, "", wire.VerdictExtra, "", now, "")
	case c.newRule(path):
		c.line(key, linter, wire.VerdictExtra, "", now, "")
	case had == nil && !c.held(linter):
		c.line(key, linter, wire.VerdictExtra, "", now, "")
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
			c.line(key, linter, wire.VerdictStricter, text(had), now, "ours")
		case side > 0:
			c.line(key, linter, wire.VerdictWeaker, text(had), now, "theirs")
		default:
			c.line(key, linter, wire.VerdictCovered, text(had), now, "")
		}
	}
}
