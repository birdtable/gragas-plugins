package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare holds the project's own jscpd config to the entry the built file is written from. It reads the text alone.

// spellings are the second names jscpd takes its keys under.
var spellings = map[string]string{
	"min-tokens": "minTokens", "min-lines": "minLines", "max-lines": "maxLines", "max-size": "maxSize",
	"ignore-pattern": "ignorePattern", "skip-local": "skipLocal", "skip-isolated": "skipIsolated", "formats": "format",
}

// narrowing are the keys that are known to leave files or clones unreported when they hold anything.
var narrowing = []string{"format", "ignore", "ignorePattern", "maxLines", "maxSize", "pattern", "skipIsolated", "skipLocal"}

// spelled is a key's one name.
func spelled(key string) string {
	if name, ok := spellings[key]; ok {
		return name
	}
	return key
}

// ownKeys is the members of one own config, of package.json those of its jscpd key, and where in the text that
// object starts.
func ownKeys(f wire.File) (obj map[string]json.RawMessage, at int, err error) {
	raw := f.Data.Raw()
	if path.Base(f.Path) == "package.json" {
		var all map[string]json.RawMessage
		if err := json.Unmarshal(raw, &all); err != nil {
			return nil, 0, err
		}
		if _, ok := all["jscpd"]; !ok {
			return nil, 0, nil
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		if _, err := dec.Token(); err != nil {
			return nil, 0, err
		}
		var own json.RawMessage
		for dec.More() {
			name, err := dec.Token()
			if err != nil {
				return nil, 0, err
			}
			var value json.RawMessage
			if err := dec.Decode(&value); err != nil {
				return nil, 0, err
			}
			// The last of two keys is the one a parser keeps.
			if name == "jscpd" {
				own, at = value, int(dec.InputOffset())-len(value)
			}
		}
		raw = own
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, 0, err
	}
	if obj == nil {
		return nil, 0, errors.New("its config is null")
	}
	return obj, at, nil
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
		keys, at, err := ownKeys(f)
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: "it is not a JSON object: " + err.Error()})
			continue
		}
		// keys is nil where package.json holds no jscpd key.
		if keys == nil {
			continue
		}
		hold(&out, f.Path, f.Data.Text(), at, held, keys)
	}
	if held == nil {
		return out, nil
	}
	for _, f := range req.Built {
		// The shown file is no config of jscpd's.
		if path.Base(f.Path) != builtName {
			continue
		}
		keys, _, err := ownKeys(f)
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

// hold adds to out how each line of one own config stands against the entry. at is where the config's object starts.
func hold(out *wire.CompareResponse, file, text string, at int, held *asked, keys map[string]json.RawMessage) {
	// say adds a line once, or for each rule of the entry where it is held to one.
	say := func(l wire.CompareLine) {
		if held == nil || l.Verdict == wire.VerdictExtra {
			out.Lines = append(out.Lines, l)
			return
		}
		for _, rule := range held.rules {
			l.Rule = rule
			out.Lines = append(out.Lines, l)
		}
	}
	line := func(key string) wire.CompareLine {
		n := strings.Count(text[:at], "\n") + lineOf(text[at:], key)
		return wire.CompareLine{File: file, Line: n, EndLine: n, Folders: []string{}, Verdict: wire.VerdictExtra}
	}
	ours := map[string]int{}
	if held != nil {
		ours = map[string]int{"minTokens": held.held.MinTokens, "minLines": held.held.MinLines}
	}
	given := map[string]string{}
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		name := spelled(key)
		if other, ok := given[name]; ok {
			out.Unread = append(out.Unread, wire.Unread{File: file, Why: fmt.Sprintf("it gives one key twice, as %s and %s", other, key)})
			continue
		}
		given[name] = key
		number := name == "minTokens" || name == "minLines"
		if slices.Contains(harmless, name) && !number {
			continue
		}
		var theirs bytes.Buffer
		if json.Compact(&theirs, keys[key]) != nil {
			continue
		}
		l := line(key)
		l.Theirs = theirs.Bytes()
		// A key that nothing here knows to hide nothing is weaker, with no direction unless one is known.
		if held != nil && !(slices.Contains(narrowing, name) && !narrows(theirs.String())) {
			looser := true
			l.Folders, l.Verdict = held.folders, wire.VerdictWeaker
			switch {
			case number:
				l.Ours = wire.Value(strconv.Itoa(ours[name]))
				switch n, err := strconv.Atoi(theirs.String()); {
				case err != nil || n < 1:
				case n == ours[name]:
					l.Verdict = wire.VerdictCovered
				default:
					// A higher number finds fewer clones.
					looser = n > ours[name]
					l.Looser = &looser
					if !looser {
						l.Verdict = wire.VerdictStricter
					}
				}
			case slices.Contains(narrowing, name), name == "exitCode" && theirs.String() == "0":
				l.Looser = &looser
			}
		}
		say(l)
	}
	// A number the file leaves out is jscpd's own, which may find fewer clones than the entry asks.
	for _, d := range []struct {
		name string
		n    int
	}{{"minLines", defaultLines}, {"minTokens", defaultTokens}} {
		if _, ok := given[d.name]; ok || held == nil || d.n <= ours[d.name] {
			continue
		}
		looser := true
		l := line("jscpd")
		l.Folders, l.Verdict, l.Looser = held.folders, wire.VerdictWeaker, &looser
		l.Ours, l.Theirs = wire.Value(strconv.Itoa(ours[d.name])), wire.Value(strconv.Itoa(d.n))
		say(l)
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
