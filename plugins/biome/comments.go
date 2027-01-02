package main

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// commented are the endings of the files the run lints.
var commented = []string{".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".vue", ".svelte", ".astro"}

// The longest key gragas takes, the most keys of one comment, and the longest text of one, in bytes.
const (
	keyLimit  = 512
	keysLimit = 1024
	textLimit = 4096
)

// ignore is a comment that switches Biome's diagnostics off, at the opening of either kind of comment.
var ignore = regexp.MustCompile(`^(?://|/\*)[/*!\s]*biome-ignore(-all|-start|-end)?\b`)

// Comments lists the biome-ignore comments that reach a lint rule. A comment is read wherever it stands, inside a
// string too: a quote that opens no string would otherwise hide every comment after it. One with no rule named, or
// with a group named, is every rule.
func (Biome) Comments(req wire.CommentsRequest) (wire.CommentsResponse, error) {
	out := wire.CommentsResponse{Comments: []wire.Comment{}}
	for _, f := range req.Files {
		if slices.Contains(commented, strings.ToLower(path.Ext(f.Path))) {
			out.Comments = append(out.Comments, commentsOf(f.Path, strings.ToValidUTF8(string(f.Data.Raw()), "\uFFFD"))...)
		}
	}
	return out, nil
}

type suppression struct {
	at    int
	form  string
	keys  []string
	text  string
	close bool
}

// commentsOf are a file's. One covers the next line that holds code, "-start" up to the next "-end" and "-all" the
// rest of the file.
func commentsOf(name, src string) []wire.Comment {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var found []suppression
	for at, line := range lines {
		for i := 0; i+1 < len(line); i++ {
			if line[i] != '/' || line[i+1] != '/' && line[i+1] != '*' {
				continue
			}
			m := ignore.FindStringSubmatchIndex(line[i:])
			if m == nil {
				continue
			}
			form := ""
			if m[2] >= 0 {
				form = line[i+m[2] : i+m[3]]
			}
			rest := line[i+m[1]:]
			named, _, _ := strings.Cut(rest, ":")
			named, _, _ = strings.Cut(named, "*/")
			keys, lint := lintKeys(named)
			if form == "-end" {
				found = append(found, suppression{at: at, close: true})
			} else if lint {
				found = append(found, suppression{at: at, form: form, keys: keys, text: cutAt(line[i:], textLimit)})
			}
			i += m[1] - 1
		}
	}
	var out []wire.Comment
	for n, s := range found {
		if s.close {
			continue
		}
		end := len(lines) - 1
		switch s.form {
		case "":
			for end = s.at + 1; end < len(lines)-1 && blankOrComment(lines[end]); end++ {
			}
		case "-start":
			if i := slices.IndexFunc(found[n+1:], func(s suppression) bool { return s.close }); i >= 0 {
				end = found[n+1+i].at
			}
		}
		out = append(out, wire.Comment{Path: name, Line: s.at + 1, EndLine: max(min(end, len(lines)-1), s.at) + 1, Keys: s.keys, Text: s.text})
	}
	return out
}

// lintKeys are the rules the words of a comment name, and whether the comment reaches a lint rule at all: one of
// format, assist or syntax alone does not. No keys is every rule, which a word that names none or a group is.
func lintKeys(named string) ([]string, bool) {
	words := strings.Fields(named)
	if len(words) == 0 {
		return nil, true
	}
	var keys []string
	every, lint := false, false
	for _, word := range words {
		// A rule's option stands in brackets after it.
		word, _, _ = strings.Cut(word, "(")
		rest, ok := strings.CutPrefix(word, "lint")
		if !ok || rest != "" && !strings.HasPrefix(rest, "/") {
			continue
		}
		lint = true
		if key := strings.TrimPrefix(rest, "/"); keyed.MatchString(key) {
			keys = append(keys, cutAt(key, keyLimit))
		} else {
			every = true
		}
	}
	if every || len(keys) > keysLimit {
		keys = nil
	}
	return keys, lint
}

func blankOrComment(line string) bool {
	t := strings.TrimSpace(line)
	return t == "" || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "/*") && strings.HasSuffix(t, "*/")
}

// cutAt is s, no longer than limit bytes, cut between runes.
func cutAt(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit]
}
