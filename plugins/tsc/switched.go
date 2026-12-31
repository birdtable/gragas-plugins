package main

import (
	"bytes"
	"encoding/binary"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// space is what JavaScript's `\s` takes, which is more than Go's.
const space = `[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`

// The forms TypeScript 6.0.3 reads: a directive opens a `//` comment, or stands on the last line of a `/* */` one;
// ts-nocheck and ts-check count in the `//` comments before the file's first statement, in any letter case. A run of
// more slashes is listed too: what a slash is part of is not told here.
var (
	lineDirective  = regexp.MustCompile(`^//+` + space + `*@(ts-expect-error|ts-ignore)`)
	blockDirective = regexp.MustCompile(`^(?:/|\*)*` + space + `*@(ts-expect-error|ts-ignore)`)
	checkPragma    = regexp.MustCompile(`(?i)^(//+)` + space + `*@(ts-check|ts-nocheck)(?:(?:` + space + `|:).*)?$`)
)

// textBound is the most a comment's text holds in the contract: past it the answer for every file is refused.
const textBound = 4096

// lineEnds are what ends a line for tsc.
const lineEnds = "\n\r\u2028\u2029"

// commented are the extensions of the files whose comments tsc reads.
var commented = []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"}

// Comments lists the directives by which source files silence tsc.
func (Tsc) Comments(r wire.CommentsRequest) (wire.CommentsResponse, error) {
	var out wire.CommentsResponse
	for _, f := range r.Files {
		if slices.Contains(commented, strings.ToLower(path.Ext(f.Path))) {
			out.Comments = append(out.Comments, directivesOf(f.Path, decoded(f.Data.Raw()))...)
		}
	}
	return out, nil
}

// decoded is a file's text as tsc reads it: without its byte order mark, and from UTF-16 where the mark says so.
func decoded(b []byte) string {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(b, []byte{0xff, 0xfe}):
		order = binary.LittleEndian
	case bytes.HasPrefix(b, []byte{0xfe, 0xff}):
		order = binary.BigEndian
	default:
		// A byte that is no UTF-8 is written as U+FFFD, three bytes: a text is measured after that.
		return strings.ToValidUTF8(strings.TrimPrefix(string(b), "\ufeff"), "\ufffd")
	}
	units := make([]uint16, 0, len(b)/2)
	for i := 2; i+1 < len(b); i += 2 {
		units = append(units, order.Uint16(b[i:]))
	}
	return string(utf16.Decode(units))
}

// blank is whether r is white space to tsc.
func blank(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' || r == '\u200b' }

// directivesOf are one file's: a directive covers the lines below it down to the first that is neither blank nor a
// `//` comment, which is the line whose diagnostics it silences. A directive is read wherever it stands, inside a
// string too: a quote that opens no string would otherwise hide every directive after it. Of a `/* */` comment tsc
// reads the last line alone, so that line is what is listed, once: a `/*` inside a string opens none that tsc knows.
//
// Each end is looked for once, not from every opener before it: a call's time is for all its files together.
func directivesOf(name, src string) []wire.Comment {
	lines := linesOf(src)
	var out []wire.Comment
	add := func(from, to, endLine int) {
		line := lines.at(from)
		out = append(out, wire.Comment{Path: name, Line: line, EndLine: max(endLine, line), Text: cut(strings.TrimRight(src[from:to], "\r"))})
	}
	if c, ok := unchecked(src); ok {
		add(c[0], c[1], len(lines.code))
	}
	// lineStop is where the line comments opened before it end, closing the `*/` of the block comments opened before
	// it, and last where the last line of those begins.
	lineStop, closing, last := -1, -1, 0
	listed := map[int]bool{}
	for from := 0; from+1 < len(src); from++ {
		start, to := from, 0
		switch src[from : from+2] {
		case "//":
			if from >= lineStop {
				lineStop = commentEnd(src, from)
			}
			to = lineStop
			matched := lineDirective.MatchString(src[from:to])
			// What the first slash of a run does not take no later one does. The last one may open a `/*`.
			for from+2 < len(src) && src[from+2] == '/' {
				from++
			}
			if !matched {
				continue
			}
		case "/*":
			if from+2 > closing {
				to = commentEnd(src, from)
				closing, last = to-2, from
				if i := strings.LastIndexAny(src[from:to], lineEnds); i >= 0 {
					_, n := utf8.DecodeRuneInString(src[from+i:])
					last = from + i + n
				}
				if !strings.HasSuffix(src[from+2:to], "*/") {
					closing = len(src)
				}
			} else if from < last {
				// Every opener above the last line reads that line, which the first of them has read.
				continue
			}
			to = min(closing+2, len(src))
			start = max(from, last)
			start = to - len(strings.TrimLeftFunc(src[start:to], blank))
			if !blockDirective.MatchString(src[start:to]) {
				continue
			}
		default:
			continue
		}
		if !listed[to] {
			listed[to] = true
			add(start, to, lines.silenced(to))
		}
	}
	return out
}

// lines is where a file's lines end, and for each line the first at or below it that holds code.
type lines struct {
	ends []int
	code []int
}

func linesOf(src string) lines {
	all := strings.Split(strings.TrimSuffix(src, "\n"), "\n")
	l := lines{code: make([]int, len(all))}
	for at := 0; ; {
		i := strings.IndexByte(src[at:], '\n')
		if i < 0 {
			break
		}
		l.ends = append(l.ends, at+i)
		at += i + 1
	}
	next := len(all)
	for i := len(all) - 1; i >= 0; i-- {
		if t := strings.TrimFunc(all[i], blank); t != "" && !strings.HasPrefix(t, "//") {
			next = i
		}
		l.code[i] = next
	}
	return l
}

// at is the line, from 1, of the byte at off.
func (l lines) at(off int) int { return sort.SearchInts(l.ends, off) + 1 }

// silenced is the last line a directive ending at off covers: the first below it that holds code, or the file's last.
func (l lines) silenced(off int) int {
	below := l.at(off)
	if below >= len(l.code) {
		return below
	}
	return min(l.code[below]+1, len(l.code))
}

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

// commentEnd is where the comment that begins at from ends.
func commentEnd(src string, from int) int {
	if strings.HasPrefix(src[from:], "/*") {
		if end := strings.Index(src[from+2:], "*/"); end >= 0 {
			return from + end + 4
		}
	} else if end := strings.IndexAny(src[from:], lineEnds); end >= 0 {
		return from + end
	}
	return len(src)
}

// unchecked is the bounds of the ts-nocheck that holds for the file: the last of the pragmas in the `//` comments
// before its first statement, where no ts-check follows it.
func unchecked(src string) ([2]int, bool) {
	at, found, off := 0, [2]int{}, false
	if strings.HasPrefix(src, "#!") {
		at = commentEnd(src, 0)
	}
	for {
		at = len(src) - len(strings.TrimLeftFunc(src[at:], blank))
		if !strings.HasPrefix(src[at:], "//") && !strings.HasPrefix(src[at:], "/*") {
			return found, off
		}
		to := commentEnd(src, at)
		// tsc takes no ts-check behind more than three slashes, so one there ends no ts-nocheck.
		if m := checkPragma.FindStringSubmatch(src[at:to]); m != nil && (len(m[1]) <= 3 || strings.EqualFold(m[2], "ts-nocheck")) {
			found, off = [2]int{at, to}, strings.EqualFold(m[2], "ts-nocheck")
		}
		at = to
	}
}
