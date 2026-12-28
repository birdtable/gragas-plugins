package main

import (
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare holds the mode and settings of the project's own config to the entry the built file is written from. It
// reads the text alone.

// loosening are the settings that can make a link pass unchecked or a broken one pass: a list the project adds to, or
// a switch it turns on.
var loosening = []string{"accept", "accept_timeouts", "exclude", "exclude_all_private", "exclude_link_local",
	"exclude_loopback", "exclude_path", "exclude_private", "insecure", "skip_missing"}

// Compare is the call compare.
func (Lychee) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	all, err := entries(req.Packages)
	if err != nil {
		return wire.CompareResponse{}, err
	}
	held := chosen(all)
	for _, f := range req.Own {
		s, err := readConfig([]wire.Config{{Path: f.Path, Data: &f.Data}})
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			continue
		}
		hold(&out, f.Path, f.Data.Text(), held, s)
	}
	if held == nil {
		return out, nil
	}
	for _, f := range req.Built {
		// The shown file is no config of lychee's.
		if path.Base(f.Path) != builtName {
			continue
		}
		if _, err := readConfig([]wire.Config{{Path: f.Path, Data: &f.Data}}); err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
		}
		return out, nil
	}
	for _, rule := range held.rules {
		out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: held.folders})
	}
	return out, nil
}

// hold adds to out how each line of one own config stands against the entry.
func hold(out *wire.CompareResponse, file, text string, held *asked, s settings) {
	for _, key := range slices.Sorted(maps.Keys(s.keys)) {
		if key != entryKey && !slices.Contains(optionKeys, key) {
			continue
		}
		theirs, err := json.Marshal(s.keys[key])
		if err != nil {
			continue
		}
		line := lineOf(text, key)
		l := wire.CompareLine{File: file, Line: line, EndLine: line, Folders: []string{}, Theirs: theirs, Verdict: wire.VerdictExtra}
		var ours any
		set := false
		if held != nil {
			l.Folders = held.folders
			ours, set = held.keys[key]
		}
		if set {
			l.Ours, _ = json.Marshal(ours)
		}
		switch {
		case set && same(ours, s.keys[key]):
			l.Verdict = wire.VerdictCovered
		case key == entryKey && set:
			// Offline checks fewer links than online.
			looser := s.keys[key] == true
			l.Looser, l.Verdict = &looser, wire.VerdictStricter
			if looser {
				l.Verdict = wire.VerdictWeaker
			}
		case held != nil && slices.Contains(loosening, key) && adds(s.keys[key]):
			looser := true
			l.Looser, l.Verdict = &looser, wire.VerdictWeaker
		case set:
			// Which of the two values checks more is not known.
			l.Verdict = wire.VerdictWeaker
		}
		if held == nil || l.Verdict == wire.VerdictExtra {
			out.Lines = append(out.Lines, l)
			continue
		}
		for _, rule := range held.rules {
			l.Rule = rule
			out.Lines = append(out.Lines, l)
		}
	}
}

// adds is whether a loosening setting holds anything: a list with a member, or a switch that is on.
func adds(v any) bool {
	list, ok := v.([]any)
	if ok {
		return len(list) > 0
	}
	return v != false
}

// lineOf is the line that sets the key, or 1.
func lineOf(text, key string) int {
	n := 0
	for l := range strings.Lines(text) {
		n++
		name, _, found := strings.Cut(strings.TrimSpace(l), "=")
		if found && strings.Trim(strings.TrimSpace(name), `"'`) == key || strings.HasPrefix(strings.TrimSpace(l), "["+key) {
			return n
		}
	}
	return 1
}
