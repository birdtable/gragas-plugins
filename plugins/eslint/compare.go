package main

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare holds the config ESLint prints for each package's folder against the rule book's entries for it. A
// project's config is a program, so what is compared is what is in effect and no line of a file is named: a line is 0.
// What a project sets twice does not show there, so no line is twice.

const (
	verdictCovered  = "covered"
	verdictStricter = "stricter"
	verdictWeaker   = "weaker"
	verdictExtra    = "extra"
)

type packageEntry struct {
	wire.PresetEntry
	Files  []string `json:"files"`
	Exempt []string `json:"exempt"`
}

type packageEntries struct {
	Folder  string         `json:"folder"`
	Entries []packageEntry `json:"entries"`
}

type compareRequest struct {
	ToolVersion string
	Config      []wire.Config
	Packages    []packageEntries
	Own         []wire.File
	// Printed is, by package folder, the prints of the config in effect there: one, or one for a JavaScript file and
	// one for a TypeScript file.
	Printed map[string][]wire.Result
}

type comparedLine struct {
	File    string   `json:"file"`
	Line    int      `json:"line"`
	EndLine int      `json:"end_line"`
	Rule    string   `json:"rule"`
	Folders []string `json:"folders"`
	Verdict string   `json:"verdict"`
	Ours    any      `json:"ours,omitempty"`
	Theirs  any      `json:"theirs,omitempty"`
	Looser  *bool    `json:"looser,omitempty"`
}

type missingRule struct {
	Rule    string   `json:"rule"`
	Folders []string `json:"folders"`
}

type unreadFile struct {
	File string `json:"file"`
	Why  string `json:"why"`
}

type compareResponse struct {
	Lines   []comparedLine `json:"lines"`
	Missing []missingRule  `json:"missing"`
	Unread  []unreadFile   `json:"unread"`
}

// inEffect is the entries of a folder's prints, by key.
func (e Eslint) inEffect(r compareRequest, prints []wire.Result) (map[string]wire.Entry, error) {
	req := wire.EntriesRequest{Gathered: wire.Gathered{ToolVersion: r.ToolVersion, Config: r.Config, Have: prints[:1]}, Target: "source"}
	out, err := e.printed(req)
	if err != nil {
		return nil, err
	}
	if len(prints) > 1 {
		req.Have = prints[:2]
		ts, err := e.printed(req)
		if err != nil {
			return nil, err
		}
		if out, err = merged(out, ts); err != nil {
			return nil, err
		}
	}
	byKey := map[string]wire.Entry{}
	for _, entry := range out.Entries {
		byKey[entry.Key] = entry
	}
	return byKey, nil
}

func (e Eslint) compare(r compareRequest) compareResponse {
	out := compareResponse{Lines: []comparedLine{}, Missing: []missingRule{}, Unread: []unreadFile{}}
	file := ""
	if len(r.Own) == 1 {
		file = r.Own[0].Path
	}
	for _, pkg := range r.Packages {
		folders := []string{pkg.Folder}
		unread := func(why string) {
			out.Unread = append(out.Unread, unreadFile{File: file, Why: pkg.Folder + ": " + why})
		}
		prints := r.Printed[pkg.Folder]
		if len(prints) == 0 {
			unread("no config was printed")
			continue
		}
		have, err := e.inEffect(r, prints)
		if err != nil {
			unread(err.Error())
			continue
		}
		asked := map[string]bool{}
		for _, ours := range pkg.Entries {
			asked[ours.Key] = true
			if ours.Off {
				continue
			}
			theirs, held := have[ours.Key]
			if !held || !theirs.On {
				if len(ours.Files) > 0 {
					unread("the config printed is for one file, and " + ours.Key + " holds in some files only")
					continue
				}
				for _, rule := range ours.Rules {
					out.Missing = append(out.Missing, missingRule{Rule: rule, Folders: folders})
				}
				continue
			}
			// A rule's one option reads back as its options, and the rule book writes it as its value.
			if len(ours.Value) > 0 && len(theirs.Value) == 0 && isScalar(theirs.Options) {
				theirs.Value, theirs.Options = theirs.Options, nil
			}
			side, known := compareEntry(ours.PresetEntry, theirs)
			if !known {
				unread("the value of " + ours.Key + " cannot be compared")
				continue
			}
			line := comparedLine{File: file, Folders: folders, Verdict: verdictCovered, Ours: shownEntry(ours.Severity, ours.Value, ours.Options), Theirs: shownEntry(theirs.Severity, theirs.Value, theirs.Options)}
			if side != 0 {
				looser := side < 0
				line.Looser = &looser
				line.Verdict = verdictStricter
				if looser {
					line.Verdict = verdictWeaker
				}
			}
			for _, rule := range ours.Rules {
				line.Rule = rule
				out.Lines = append(out.Lines, line)
			}
		}
		for _, key := range slices.Sorted(maps.Keys(have)) {
			if theirs := have[key]; theirs.On && !asked[key] {
				out.Lines = append(out.Lines, comparedLine{File: file, Folders: folders, Verdict: verdictExtra, Theirs: shownEntry(theirs.Severity, theirs.Value, theirs.Options)})
			}
		}
	}
	return out
}

func shownEntry(severity wire.Severity, value, options wire.Value) map[string]any {
	out := map[string]any{"severity": severity}
	if len(value) > 0 {
		out["value"] = json.RawMessage(value)
	}
	if len(options) > 0 {
		out["options"] = json.RawMessage(options)
	}
	return out
}

// compareEntry is where the project's entry stands against the rule book's: below 0 it is looser in some way, above
// 0 stricter in some way and looser in none, 0 the same. False is a difference with no direction.
func compareEntry(ours wire.PresetEntry, theirs wire.Entry) (int, bool) {
	sides := []int{}
	if ours.Severity != theirs.Severity {
		side := 1
		if theirs.Severity == wire.SeverityWarning {
			side = -1
		}
		sides = append(sides, side)
	}
	// ESLint prints a rule's default options beside what was set, so only what the rule book sets is held to.
	for _, pair := range [][2]wire.Value{{ours.Value, theirs.Value}, {ours.Options, theirs.Options}} {
		if len(pair[0]) == 0 {
			continue
		}
		var a, b any
		if json.Unmarshal(pair[0], &a) != nil || json.Unmarshal(pair[1], &b) != nil {
			return 0, false
		}
		side, known := compareValue(ours.Key, "", a, b)
		if !known {
			return 0, false
		}
		sides = append(sides, side)
	}
	if len(sides) == 0 {
		return 0, true
	}
	if slices.Min(sides) < 0 {
		return -1, true
	}
	return slices.Max(sides), true
}

// compareValue is the same of one value. A direction is known of a number that is a limit: a lower one is stricter.
func compareValue(key, name string, ours, theirs any) (int, bool) {
	if a, ok := ours.(map[string]any); ok {
		b, ok := theirs.(map[string]any)
		if !ok {
			return 0, false
		}
		side := 0
		for _, member := range slices.Sorted(maps.Keys(a)) {
			got, known := compareValue(key, member, a[member], b[member])
			if !known {
				return 0, false
			}
			if got < 0 || side == 0 {
				side = got
			}
			if side < 0 {
				break
			}
		}
		return side, true
	}
	if reflect.DeepEqual(ours, theirs) {
		return 0, true
	}
	a, aok := ours.(float64)
	b, bok := theirs.(float64)
	limit := key == "complexity" || strings.HasPrefix(key, "max-") && (name == "" || name == "max")
	if !aok || !bok || !limit {
		return 0, false
	}
	if b > a {
		return -1, true
	}
	return 1, true
}
