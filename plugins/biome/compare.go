package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// biomeNumber is the number Biome takes for the complexity rule where a config names none.
const biomeNumber = 15

// ask is what the entries ask of one rule.
type ask struct {
	rules   []string
	folders []string
	number  int
}

func asks(packages []wire.BuildPackage) map[string]ask {
	out := map[string]ask{}
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			if e.Off || e.Trial || e.Severity != wire.SeverityError {
				continue
			}
			a := out[e.Key]
			a.rules = append(a.rules, e.Rules...)
			a.folders = append(a.folders, pkg.Folder)
			if e.Key == complexity {
				n, ok := number(e.Value)
				if !ok {
					n = biomeNumber
				}
				if a.number == 0 || n < a.number {
					a.number = n
				}
			}
			out[e.Key] = a
		}
	}
	for key, a := range out {
		slices.Sort(a.rules)
		a.rules = slices.Compact(a.rules)
		slices.Sort(a.folders)
		a.folders = slices.Compact(a.folders)
		// The root takes in every folder.
		if slices.Contains(a.folders, "") {
			a.folders = []string{}
		}
		out[key] = a
	}
	return out
}

func isConfig(file string) bool { return slices.Contains(ownConfigs, path.Base(file)) }

// Compare says how a project's own Biome file stands against the rules bound to Biome. The run reads the built config
// alone, so nothing in such a file changes what the run checks.
func (Biome) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	asked := asks(req.Packages)
	keys := slices.Sorted(maps.Keys(asked))
	for _, f := range req.Own {
		if path.Base(f.Path) == ownName {
			compareOwn(&out, f, asked[complexity])
			continue
		}
		if !isConfig(f.Path) {
			continue
		}
		text := f.Data.Text()
		doc, err := parseJSONC(text)
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: "it is no JSON with comments: " + err.Error()})
			continue
		}
		for _, member := range []string{"extends", "overrides"} {
			if _, ok := doc[member]; ok {
				out.Unseen = append(out.Unseen, wire.Unread{File: f.Path, Why: "its " + member + " are not compared"})
			}
		}
		linter, _ := doc["linter"].(map[string]any)
		rules, _ := linter["rules"].(map[string]any)
		for _, key := range keys {
			if line, ok := against(f.Path, text, key, asked[key], linter, rules); ok {
				for _, rule := range asked[key].rules {
					line.Rule = rule
					out.Lines = append(out.Lines, line)
				}
			}
		}
	}
	// The built config is what the run reads: a rule it does not turn on is missing.
	var built config
	for _, f := range req.Built {
		if path.Base(f.Path) != configName {
			continue
		}
		if err := json.Unmarshal([]byte(f.Data.Text()), &built); err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: "it is not the config the plugin builds: " + err.Error()})
			return out, nil
		}
	}
	for _, key := range keys {
		group, name, _ := strings.Cut(key, "/")
		on := slices.ContainsFunc(built.Overrides, func(o override) bool { return o.Linter.Rules[group][name].Level == fails })
		if on {
			continue
		}
		for _, rule := range asked[key].rules {
			if !slices.ContainsFunc(out.Missing, func(m wire.MissingRule) bool { return m.Rule == rule }) {
				out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: asked[key].folders})
			}
		}
	}
	return out, nil
}

// compareOwn names each line of the project's own file as weaker than the rules: the number and the file it holds
// for, on the line of the number, so that a raised number or another file is a new line. A line is said for no folder:
// one said for the folders of the packages would change with them.
func compareOwn(out *wire.CompareResponse, f wire.File, a ask) {
	lines, err := ownLines(f.Data.Text())
	if err != nil {
		out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
		return
	}
	for _, l := range lines {
		for _, rule := range a.rules {
			looser := true
			out.Lines = append(out.Lines, wire.CompareLine{
				File: f.Path, Line: l.At, EndLine: l.At, Rule: rule, Folders: []string{}, Verdict: wire.VerdictWeaker, Looser: &looser,
				Ours: wire.Value(strconv.Itoa(a.number)), Theirs: word(fmt.Sprintf("%d for %s", l.Number, l.Path)),
			})
		}
	}
}

// against is what an own file says of one rule, where it says anything of it.
func against(file, text, key string, a ask, linter, rules map[string]any) (wire.CompareLine, bool) {
	group, name, _ := strings.Cut(key, "/")
	level, theirs, at := "", 0, name
	if enabled, ok := linter["enabled"].(bool); ok && !enabled {
		level, at = off, "enabled"
	}
	if level == "" {
		members, _ := rules[group].(map[string]any)
		switch v := members[name].(type) {
		case string:
			level = v
		case map[string]any:
			level, _ = v["level"].(string)
			options, _ := v["options"].(map[string]any)
			if n, ok := options[maxOption].(json.Number); ok {
				theirs, _ = strconv.Atoi(n.String())
			}
		default:
			return wire.CompareLine{}, false
		}
	}
	line := wire.CompareLine{File: file, Line: lineOf(text, at), Folders: a.folders, Verdict: wire.VerdictCovered, Ours: word(fails), Theirs: word(level)}
	line.EndLine = line.Line
	if key == complexity && level == fails {
		if theirs == 0 {
			theirs = biomeNumber
		}
		line.Ours, line.Theirs = wire.Value(strconv.Itoa(a.number)), wire.Value(strconv.Itoa(theirs))
	}
	switch looser := level != fails || theirs > a.number; {
	case looser:
		line.Verdict, line.Looser = wire.VerdictWeaker, &looser
	case key == complexity && theirs < a.number:
		line.Verdict, line.Looser = wire.VerdictStricter, &looser
	}
	return line, true
}

func word(s string) wire.Value {
	data, _ := json.Marshal(s)
	return wire.Value(data)
}

// lineOf is the first line that writes the name as a member, and 1 where none does.
func lineOf(text, name string) int {
	at := strings.Index(text, strconv.Quote(name))
	if at < 0 {
		return 1
	}
	return 1 + strings.Count(text[:at], "\n")
}
