package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Report counts the matches of the project's own `ast-grep scan --json` by rule and file. A match counts under each
// rule of the entries of its rule id that hold its file, in the deepest package that holds it.
func (merger) Report(r wire.ReportRequest) (wire.ReportResponse, error) {
	var out wire.ReportResponse
	matched, err := matchesOf(r.Report.Data.Raw())
	if err != nil {
		return out, plugin.Unreadablef("/report", "%v", err)
	}
	type counted struct{ rule, path string }
	counts, unknown := map[counted]int{}, map[string]bool{}
	for _, m := range matched {
		file, ok := belowRoot(m.File, r.Root)
		if !ok {
			return out, plugin.Unreadablef("/report", "%s is not below the project's folder %s", m.File, r.Root)
		}
		rules, known, err := rulesAt(r.Packages, m.RuleID, file)
		if err != nil {
			return out, plugin.Unreadablef("/packages", "%v", err)
		}
		if !known {
			unknown[m.RuleID] = true
		}
		for _, rule := range rules {
			counts[counted{rule, file}]++
		}
	}
	for c, n := range counts {
		out.Counts = append(out.Counts, wire.RuleCount{Rule: c.rule, Path: c.path, Count: n})
	}
	out.Unknown = slices.Collect(maps.Keys(unknown))
	return out, nil
}

type reported struct {
	RuleID string `json:"ruleId"`
	File   string `json:"file"`
}

// matchesOf reads the report: one JSON list with nothing after it, each match with its rule and file.
func matchesOf(data []byte) ([]reported, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var out []reported
	if err := dec.Decode(&out); err != nil || out == nil {
		return nil, errors.New("the report is not the one JSON list of `ast-grep scan --json`")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("the report holds more than one list")
	}
	for _, m := range out {
		if m.RuleID == "" || m.File == "" {
			return nil, errors.New("a match of the report names no rule or no file")
		}
	}
	return out, nil
}

// belowRoot is the file's path from the project's folder, which the report may write before it.
func belowRoot(file, root string) (string, bool) {
	file = path.Clean(strings.ReplaceAll(file, `\`, "/"))
	if root != "" {
		file = strings.TrimPrefix(file, strings.TrimSuffix(strings.ReplaceAll(root, `\`, "/"), "/")+"/")
	}
	drive, _, ok := strings.Cut(file, ":")
	outside := ok && len(drive) == 1 || path.IsAbs(file) || file == "." || file == ".." || strings.HasPrefix(file, "../")
	return file, !outside
}

// rulesAt are the rules a match of one id at a file counts under. known is whether any entry of the file's package
// has the id for a key.
func rulesAt(packages []wire.BuildPackage, key, file string) (rules []string, known bool, err error) {
	var deepest *wire.BuildPackage
	for i, pkg := range packages {
		below := pkg.Folder == "" || strings.HasPrefix(file, pkg.Folder+"/")
		if below && (deepest == nil || len(pkg.Folder) > len(deepest.Folder)) {
			deepest = &packages[i]
		}
	}
	if deepest == nil {
		return nil, false, nil
	}
	for _, e := range deepest.Entries {
		if e.Key != key {
			continue
		}
		known = true
		if e.Off {
			continue
		}
		held, err := anyMatches(e.Files, file)
		if err != nil {
			return nil, false, err
		}
		exempt, err := anyMatches(e.Exempt, file)
		if err != nil {
			return nil, false, err
		}
		if (held || len(e.Files) == 0) && !exempt {
			rules = append(rules, e.Rules...)
		}
	}
	slices.Sort(rules)
	return slices.Compact(rules), known, nil
}

// anyMatches is whether any of the globs, counted from the repository's root, matches the file. `**/` is any run of
// folders, none included, a trailing `**` is everything below, `*` and `?` stay within one name, and `{a,b}` is
// either. A character class is not read.
func anyMatches(globs []string, file string) (bool, error) {
	for _, glob := range globs {
		var b strings.Builder
		depth := 0
		for i := 0; i < len(glob); i++ {
			switch c := glob[i]; {
			case strings.HasPrefix(glob[i:], "**/"):
				b.WriteString("(?:[^/]*/)*")
				i += 2
			case strings.HasPrefix(glob[i:], "**"):
				b.WriteString(".*")
				i++
			case c == '*':
				b.WriteString("[^/]*")
			case c == '?':
				b.WriteString("[^/]")
			case c == '{':
				depth++
				b.WriteString("(?:")
			case c == '}' && depth > 0:
				depth--
				b.WriteByte(')')
			case c == ',' && depth > 0:
				b.WriteByte('|')
			case c == '[' || c == ']' || c == '\\':
				return false, errors.New("the glob " + glob + " holds " + string(c) + ", which is not read")
			default:
				b.WriteString(regexp.QuoteMeta(string(c)))
			}
		}
		re, err := regexp.Compile("^(?:" + b.String() + ")$")
		if err != nil || depth != 0 {
			return false, errors.New("the glob " + glob + " does not close its {")
		}
		if re.MatchString(file) {
			return true, nil
		}
	}
	return false, nil
}
