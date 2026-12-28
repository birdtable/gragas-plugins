package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare holds the project's own jscpd config to the entry the built file is written from. It reads the text alone.

// narrowing are the keys that leave files or clones unreported.
var narrowing = []string{"format", "ignore", "ignorePattern", "maxLines", "maxSize", "pattern", "skipIsolated", "skipLocal"}

// ownKeys is the members of one own config: of package.json, those of its jscpd key.
func ownKeys(f wire.File) (map[string]json.RawMessage, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(f.Data.Raw(), &obj); err != nil {
		return nil, err
	}
	if path.Base(f.Path) != "package.json" {
		return obj, nil
	}
	own, ok := obj["jscpd"]
	if !ok {
		return nil, nil
	}
	obj = nil
	err := json.Unmarshal(own, &obj)
	return obj, err
}

// Compare is the call compare.
func (Jscpd) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	all, err := entries(req.Packages)
	if err != nil {
		return wire.CompareResponse{}, err
	}
	held := chosen(all)
	for _, f := range req.Own {
		keys, err := ownKeys(f)
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: "it is not a JSON object: " + err.Error()})
			continue
		}
		hold(&out, f.Path, f.Data.Text(), held, keys)
	}
	if held == nil {
		return out, nil
	}
	for _, f := range req.Built {
		// The shown file is no config of jscpd's.
		if path.Base(f.Path) != builtName {
			continue
		}
		keys, err := ownKeys(f)
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			return out, nil
		}
		built := thresholds{}
		if numbers(keys, []string{"minTokens", "minLines"}, &built) == nil && built == held.held {
			return out, nil
		}
		break
	}
	for _, rule := range held.rules {
		out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: held.folders})
	}
	return out, nil
}

// hold adds to out how each line of one own config stands against the entry.
func hold(out *wire.CompareResponse, file, text string, held *asked, keys map[string]json.RawMessage) {
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		if slices.Contains(harmless, key) && key != "minTokens" && key != "minLines" {
			continue
		}
		var theirs bytes.Buffer
		if json.Compact(&theirs, keys[key]) != nil {
			continue
		}
		line := lineOf(text, key)
		l := wire.CompareLine{File: file, Line: line, EndLine: line, Folders: []string{}, Theirs: theirs.Bytes(), Verdict: wire.VerdictExtra}
		if held != nil {
			ours, number := map[string]int{"minTokens": held.held.MinTokens, "minLines": held.held.MinLines}[key]
			switch {
			case number:
				l.Folders, l.Ours = held.folders, wire.Value(strconv.Itoa(ours))
				n, err := strconv.Atoi(theirs.String())
				switch {
				case err != nil:
					out.Unread = append(out.Unread, wire.Unread{File: file, Why: key + " is not a whole number"})
					continue
				case n == ours:
					l.Verdict = wire.VerdictCovered
				default:
					// A higher number finds fewer clones.
					looser := n > ours
					l.Looser, l.Verdict = &looser, wire.VerdictStricter
					if looser {
						l.Verdict = wire.VerdictWeaker
					}
				}
			case slices.Contains(narrowing, key) && narrows(theirs.String()):
				looser := true
				l.Folders, l.Looser, l.Verdict = held.folders, &looser, wire.VerdictWeaker
			}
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

// narrows is whether a narrowing key holds anything: not an empty list, an empty string or a switch that is off.
func narrows(v string) bool {
	return !slices.Contains([]string{"[]", `""`, "false", "null", "{}"}, v)
}

// lineOf is the first line that names the key, or 1.
func lineOf(text, key string) int {
	n := 0
	for l := range strings.Lines(text) {
		n++
		if strings.Contains(l, strconv.Quote(key)) {
			return n
		}
	}
	return 1
}
