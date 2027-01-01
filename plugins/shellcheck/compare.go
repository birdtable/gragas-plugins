package main

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// asks is what the entries ask of one key: its rules, and the folders that have it on.
type asks struct {
	rules   []string
	folders []string
}

// pair is one key=value of an rc file, the value without its quotes.
var pair = regexp.MustCompile(`([A-Za-z-]+)=("[^"]*"|'[^']*'|[^\s#]*)`)

// Compare says how each line of the project's own rc files stands against the entries. The project's run reads none of
// them, so what they loosen is loose for a run of shellcheck by hand or by an editor.
func (Shellcheck) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	ours := map[string]*asks{}
	for p, pkg := range req.Packages {
		for i, e := range pkg.Entries {
			if _, err := asked(e.PresetEntry, fmt.Sprintf("/packages/%d/entries/%d", p, i)); err != nil {
				return out, err
			}
			if e.Off {
				continue
			}
			a := ours[e.Key]
			if a == nil {
				a = &asks{}
				ours[e.Key] = a
			}
			a.rules = append(a.rules, e.Rules...)
			if !slices.Contains(a.folders, pkg.Folder) {
				a.folders = append(a.folders, pkg.Folder)
			}
		}
	}
	for _, f := range req.Own {
		compared(&out, f, ours)
	}
	return out, nil
}

// compared adds the lines of one rc file.
func compared(out *wire.CompareResponse, f wire.File, ours map[string]*asks) {
	var enabled []string
	for n, text := range strings.Split(string(f.Data.Raw()), "\n") {
		text = strings.TrimSpace(text)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		found := pair.FindAllStringSubmatch(text, -1)
		if len(found) == 0 {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: fmt.Sprintf("line %d is no key=value", n+1)})
		}
		for _, m := range found {
			key, value := m[1], strings.Trim(m[2], `"'`)
			line := func(verdict wire.Verdict, keys []string) {
				said := strconv.Quote(key + "=" + value)
				l := wire.CompareLine{File: f.Path, Line: n + 1, EndLine: n + 1, Folders: []string{}, Verdict: verdict, Theirs: wire.Value(said)}
				if verdict == wire.VerdictWeaker {
					looser := true
					l.Looser = &looser
				}
				if len(keys) == 0 {
					out.Lines = append(out.Lines, l)
				}
				for _, k := range keys {
					l.Folders = append([]string{}, ours[k].folders...)
					for _, r := range ours[k].rules {
						l.Rule = r
						out.Lines = append(out.Lines, l)
					}
				}
			}
			switch key {
			case "disable":
				if keys := disabled(value, ours); len(keys) > 0 {
					line(wire.VerdictWeaker, keys)
				} else {
					line(wire.VerdictExtra, nil)
				}
			case "enable":
				enabled = append(enabled, strings.Split(value, ",")...)
				line(wire.VerdictExtra, nil)
			case "extended-analysis":
				if value == "full" || value == "true" {
					line(wire.VerdictCovered, nil)
				} else {
					line(wire.VerdictWeaker, slices.Sorted(maps.Keys(ours)))
				}
			case "source-path", "external-sources", "source":
				line(wire.VerdictExtra, nil)
			default:
				out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: fmt.Sprintf("line %d: whether %s loosens a check is not known", n+1, key)})
			}
		}
	}
	for _, code := range slices.Sorted(maps.Keys(ours)) {
		if name := optional[code]; name != "" && !slices.Contains(enabled, name) && !slices.Contains(enabled, "all") {
			for _, r := range ours[code].rules {
				out.Missing = append(out.Missing, wire.MissingRule{Rule: r, Folders: ours[code].folders})
			}
		}
	}
}

// disabled is the keys of ours a disable value takes something from. With the severity entry on, any code may be one it
// holds: which level a code has is not known here.
func disabled(value string, ours map[string]*asks) []string {
	var keys []string
	for _, code := range strings.Split(value, ",") {
		if code == "all" || strings.Contains(code, "-") {
			return slices.Sorted(maps.Keys(ours))
		}
		if !strings.HasPrefix(code, "SC") {
			code = "SC" + code
		}
		for _, k := range []string{code, severityKey} {
			if ours[k] != nil && !slices.Contains(keys, k) {
				keys = append(keys, k)
				break
			}
		}
	}
	return keys
}
