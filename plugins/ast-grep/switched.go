package main

import (
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// ignoreWord is ast-grep's: a comment whose first letters are it switches rules off.
const ignoreWord = "ast-grep-ignore"

// Comments lists the ast-grep-ignore comments of source files, as ast-grep 0.51.0 reads them: one alone on its line
// covers the next line, one after code its own, and one on the first line with an empty line below it the whole file.
func (merger) Comments(r wire.CommentsRequest) (wire.CommentsResponse, error) {
	var out wire.CommentsResponse
	for _, f := range r.Files {
		out.Comments = append(out.Comments, ignoresOf(f.Path, string(f.Data.Raw()))...)
	}
	return out, nil
}

// syntax is how a language opens its comments.
type syntax struct {
	line  []string
	block [][2]string
}

var (
	cLike  = syntax{line: []string{"//"}, block: [][2]string{{"/*", "*/"}}}
	hashed = syntax{line: []string{"#"}}
	marked = syntax{block: [][2]string{{"<!--", "-->"}}}
	html   = syntax{line: []string{"//"}, block: [][2]string{{"<!--", "-->"}, {"/*", "*/"}}}
	hcl    = syntax{line: []string{"#", "//"}, block: [][2]string{{"/*", "*/"}}}
)

// syntaxes are the comments of each extension ast-grep 0.51.0 scans.
var syntaxes = func() map[string]syntax {
	out := map[string]syntax{}
	for _, one := range []struct {
		syntax     syntax
		extensions string
	}{
		{cLike, "js jsx mjs cjs ts tsx mts cts c h cc cpp c++ hh hpp cxx cu ino cs dart go java json kt ktm kts rs scala sc sbt sol swift scss"},
		{hashed, "py py3 pyi bzl bazel rb rbw gemspec sh bash bats cgi command fcgi ksh tmux tool zsh yml yaml ex exs"},
		{hcl, "hcl nomad tf tfvars workflow"},
		{html, "htm html xhtml"},
		{marked, "md markdown"},
		{syntax{line: []string{"//", "#"}, block: cLike.block}, "php"},
		{syntax{block: cLike.block}, "css"},
		{syntax{line: []string{"#"}, block: cLike.block}, "nix"},
		{syntax{line: []string{"--"}, block: [][2]string{{"--[[", "]]"}}}, "lua"},
		{syntax{line: []string{"--"}, block: [][2]string{{"{-", "-}"}}}, "hs"},
		{syntax{line: []string{"//"}}, "zig"},
	} {
		for ext := range strings.FieldsSeq(one.extensions) {
			out["."+ext] = one.syntax
		}
	}
	return out
}()

// ends is where each closer was last found. Each is looked for once, not from every mark before it: a call's time is for
// all its files together.
type ends map[string]int

// next is where closer first stands at or after from, or the length of src where it does not. from never goes back.
func (e ends) next(src, closer string, from int) int {
	at, ok := e[closer]
	if !ok || at < from {
		at = len(src)
		if i := strings.Index(src[from:], closer); i >= 0 {
			at = from + i
		}
		e[closer] = at
	}
	return at
}

// comment is where the comment that begins at from ends.
func (s syntax) comment(src string, from int, e ends) (int, bool) {
	for _, b := range s.block {
		if strings.HasPrefix(src[from:], b[0]) {
			return min(e.next(src, b[1], from+len(b[0]))+len(b[1]), len(src)), true
		}
	}
	for _, l := range s.line {
		if strings.HasPrefix(src[from:], l) {
			return e.next(src, "\n", from), true
		}
	}
	return 0, false
}

// ignoreMark is the bounds of a comment whose first letters are the word.
type ignoreMark struct{ from, to int }

// marks are the comments of src whose first letters are word, in order. Strings are not told from code: a mark that
// opens none would hide every comment after it, so one inside a string is found too.
func (s syntax) marks(src, word string) []ignoreMark {
	var out []ignoreMark
	e := ends{}
	for at := 0; ; at += len(word) {
		next := strings.Index(src[at:], word)
		if next < 0 {
			return out
		}
		at += next
		// The mark stands before the word with no letter between, and the comment it opens reaches the word.
		start := at
		for start > 0 {
			r, n := utf8.DecodeLastRuneInString(src[:start])
			if unicode.IsLetter(r) {
				break
			}
			start -= n
		}
		for from := start; from < at; from++ {
			if to, ok := s.comment(src, from, e); ok && to > at {
				out = append(out, ignoreMark{from, to})
				break
			}
		}
	}
}

// mostKeys and keyBound are the most keys a comment holds in the contract, and the most bytes of one.
const (
	mostKeys = 1024
	keyBound = 512
)

// textBound is the most a comment's text holds in the contract: past it the answer for every file is refused.
const textBound = 4096

// cut is text within the contract's bound, ending at a whole character.
func cut(text string) string {
	if len(text) <= textBound {
		return text
	}
	n := textBound
	for n > 0 && !utf8.RuneStart(text[n]) {
		n--
	}
	return text[:n]
}

func ignoresOf(name, src string) []wire.Comment {
	// The tool reads past a byte order mark, which would stand as code before a comment of the first line.
	src = strings.TrimPrefix(src, "\ufeff")
	// A byte that is no UTF-8 is written as U+FFFD, three bytes: texts and keys are measured after that.
	src = strings.ToValidUTF8(src, "\ufffd")
	s, ok := syntaxes[strings.ToLower(path.Ext(name))]
	if !ok {
		return nil
	}
	last := strings.Count(strings.TrimSuffix(src, "\n"), "\n") + 1
	var out []wire.Comment
	// line is the line of the byte at seen, which begins at lineStart. commas is the last comma of each comment.
	line, lineStart, seen := 1, 0, 0
	commas := map[int]int{}
	marks := s.marks(src, ignoreWord)
	for i, m := range marks {
		if n := strings.LastIndexByte(src[seen:m.from], '\n'); n >= 0 {
			line += strings.Count(src[seen:m.from], "\n")
			lineStart = seen + n + 1
		}
		// A mark before this one on its line is no blank, so a line is read once for its blanks.
		alone := seen <= lineStart && strings.TrimSpace(src[lineStart:m.from]) == ""
		seen = m.from
		// A mark's text ends where the next one starts, so all of a file's together are no longer than the file.
		to := m.to
		if i+1 < len(marks) {
			to = min(to, marks[i+1].from)
		}
		text := src[m.from:to]
		keys, ok := ignoredKeys(text)
		if to < m.to {
			comma, known := commas[m.to]
			if !known {
				comma = m.from + strings.LastIndexByte(src[m.from:m.to], ',')
				commas[m.to] = comma
			}
			// A list that runs on into the next mark is not read to its end: the mark is listed for every rule.
			if !ok || len(keys) > 0 && comma >= to {
				keys, ok = nil, true
			}
		}
		if !ok {
			continue
		}
		c := wire.Comment{Path: name, Line: line, EndLine: line, Keys: keys, Text: cut(strings.TrimRight(text, "\r"))}
		if alone {
			c.EndLine = line + 1
			if line == 1 {
				after := strings.TrimLeft(src[m.to:], " \t\r\n")
				if after == "" || strings.Count(src[:len(src)-len(after)], "\n") >= 2 {
					c.EndLine = last
				}
			}
		}
		out = append(out, c)
	}
	return out
}

// ignoredKeys are the rule ids a comment names, none for every rule. It answers false for a list with no id, which
// switches nothing off.
func ignoredKeys(text string) ([]string, bool) {
	_, after, _ := strings.Cut(strings.TrimSpace(text), ignoreWord)
	_, list, named := strings.Cut(strings.TrimSpace(after), ":")
	if !named {
		return nil, true
	}
	var keys []string
	for item := range strings.SplitSeq(list, ",") {
		id, _, _ := strings.Cut(strings.TrimLeft(item, " \t\r\n"), " ")
		if id != "" {
			keys = append(keys, id)
		}
	}
	// Past a bound of the contract's keys the comment is listed for every rule, which only lists wider.
	if len(keys) > mostKeys || slices.ContainsFunc(keys, func(k string) bool { return len(k) > keyBound }) {
		return nil, true
	}
	return keys, len(keys) > 0
}
