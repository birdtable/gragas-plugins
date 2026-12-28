package main

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// rank orders agnix's levels.
var rank = map[string]int{"Info": 1, levelWarning: 2, levelError: 3}

// Compare says how each setting of the project's own file stands against the entries. A file with a key the plugin
// does not take is not judged.
func (Agnix) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	ours, _, err := joined(req.Packages, nil, nil)
	if err != nil {
		return out, err
	}
	for _, f := range req.Own {
		theirs, _, err := project([]wire.File{f})
		var fault *wire.Error
		if errors.As(err, &fault) && fault.Code == wire.CodeRefused {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: fault.Message})
			continue
		}
		if err != nil {
			return out, err
		}
		text := strings.Split(f.Data.Text(), "\n")
		for _, id := range slices.Sorted(maps.Keys(ours)) {
			a := ours[id]
			if a.level == "" {
				continue
			}
			line := func(at int, verdict wire.Verdict, said string) {
				quoted, _ := json.Marshal(said)
				l := wire.CompareLine{File: f.Path, Line: at, EndLine: at, Folders: append([]string{}, a.folders...), Verdict: verdict, Theirs: quoted}
				if verdict == wire.VerdictWeaker || verdict == wire.VerdictStricter {
					looser := verdict == wire.VerdictWeaker
					l.Looser = &looser
				}
				if len(a.rules) == 0 {
					l.Verdict, l.Looser = wire.VerdictExtra, nil
					out.Lines = append(out.Lines, l)
				}
				for _, r := range a.rules {
					l.Rule = r
					out.Lines = append(out.Lines, l)
				}
			}
			if theirs.disabled[id] {
				line(lineOf(text, `"`+id+`"`, `'`+id+`'`), wire.VerdictWeaker, id+" is disabled")
			}
			for _, c := range rules[id].categories {
				if theirs.off[c] {
					line(lineOf(text, c), wire.VerdictWeaker, c+" = false")
				}
			}
			if level := theirs.severity[id]; level != "" {
				verdict := wire.VerdictCovered
				switch {
				case rank[level] < rank[a.level]:
					verdict = wire.VerdictWeaker
				case rank[level] > rank[a.level]:
					verdict = wire.VerdictStricter
				}
				line(lineOf(text, `"`+id+`" =`, id+` =`, `'`+id+`' =`, `"`+id+`"=`, id+`=`), verdict, id+" = "+level)
			}
		}
	}
	return out, nil
}

// lineOf is the first line, counted from 1, that holds one of words outside a comment, and 1 where none does.
func lineOf(lines []string, words ...string) int {
	for i, l := range lines {
		l, _, _ = strings.Cut(l, "#")
		if slices.ContainsFunc(words, func(w string) bool { return strings.Contains(l, w) }) {
			return i + 1
		}
	}
	return 1
}
