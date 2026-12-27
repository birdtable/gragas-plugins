package main

import (
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// net.go is what check hears of an object the read cannot follow: no print shows what its rules do in its files, so a
// rule of the entries that it sets below error is not judged.

// quietRules is each rule that such an object sets to anything but "error" or 2, by its key in the object's rules.
func quietRules(config []wire.Config) map[string]bool {
	out := map[string]bool{}
	whole := unseen(config)
	for _, f := range config {
		if f.Data == nil {
			continue
		}
		text := written(f)
		code := masked(text)
		for from := range len(code) {
			if code[from] != '{' {
				continue
			}
			end := closing(code, from)
			if end < 0 {
				continue
			}
			object := text[from : end+1]
			alone := []wire.Config{{Path: f.Path, Data: &wire.Bytes{Data: []byte(withoutObjects(object, code[from:end+1]))}}}
			if slices.ContainsFunc(unseen(alone), func(s string) bool { return slices.Contains(whole, s) }) {
				quietIn(object, code[from:end+1], out)
			}
		}
	}
	return out
}

// withoutObjects is an object's text with what the objects inside it hold blanked, so that only its own keys are read.
func withoutObjects(object, code string) string {
	out := []byte(object)
	depth := 0
	for i := range len(code) {
		if code[i] == '}' {
			depth--
		}
		if depth > 1 {
			out[i] = ' '
		}
		if code[i] == '{' {
			depth++
		}
	}
	return string(out)
}

// quietIn adds to out each rule that a written out rules object within object sets below error.
func quietIn(object, code string, out map[string]bool) {
	for _, open := range rulesAt.FindAllStringIndex(object, -1) {
		end := closing(code, open[1]-1)
		if end < 0 {
			continue
		}
		depth, start := 0, open[1]
		for i := open[1]; i <= end; i++ {
			switch c := code[i]; {
			case i < end && strings.IndexByte("{[(", c) >= 0:
				depth++
			case i < end && strings.IndexByte("}])", c) >= 0:
				depth--
			case depth == 0 && (i == end || c == ','):
				key, value, ok := strings.Cut(strings.TrimSpace(object[start:i]), ":")
				if ok && !atError.MatchString(strings.TrimSpace(value)) {
					out[strings.Trim(strings.TrimSpace(key), "\"'`")] = true
				}
				start = i + 1
			}
		}
	}
}

// netted adds a line for each rule of the entries that is on and that quietRules names, with no looser: check says it is
// not judged. A rule that has a weaker line already needs none.
func netted(r compareRequest, file string, out compareResponse) compareResponse {
	quiet := quietRules(r.Config)
	folders := map[string][]string{}
	for _, pkg := range r.Packages {
		for _, ours := range pkg.Entries {
			key := ours.Key
			if rule, _, ban := splitBan(key); ban {
				key = rule
			}
			if ours.Off || !quiet[key] {
				continue
			}
			for _, rule := range ours.Rules {
				if !slices.Contains(folders[rule], pkg.Folder) {
					folders[rule] = append(folders[rule], pkg.Folder)
				}
			}
		}
	}
	for _, line := range out.Lines {
		if line.Verdict == verdictWeaker {
			delete(folders, line.Rule)
		}
	}
	for _, rule := range slices.Sorted(maps.Keys(folders)) {
		out.Lines = append(out.Lines, comparedLine{File: file, Rule: rule, Folders: folders[rule], Verdict: verdictStricter})
	}
	return out
}
