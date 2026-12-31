package main

import (
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// comments.go is the comments by which a file switches ESLint off, in the forms ESLint 10.16.0 reads them.

// commented are the extensions of the files whose comments ESLint reads with the built config.
var commented = []string{".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".astro"}

// The longest key gragas takes, the most keys of one comment, and the longest text of one, in bytes.
const (
	keyLimit  = 512
	keysLimit = 1024
	textLimit = 4096
)

// Comments lists the eslint-disable comments of source files, and the comments that set a rule or a global. A comment
// is read wherever it stands, inside a string too: a quote that opens no string would otherwise hide every comment
// after it.
func (e Eslint) Comments(req wire.CommentsRequest) (wire.CommentsResponse, error) {
	out := wire.CommentsResponse{Comments: []wire.Comment{}}
	for _, f := range req.Files {
		if slices.Contains(commented, strings.ToLower(path.Ext(f.Path))) {
			out.Comments = append(out.Comments, commentsOf(f.Path, strings.ToValidUTF8(string(f.Data.Raw()), "\uFFFD"))...)
		}
	}
	return out, nil
}

// directive is one comment ESLint obeys, at src[from:to].
type directive struct {
	from, to     int
	label, value string
}

var (
	// label is ESLint's own list, less eslint-env, which it no longer reads, with the bare eslint of a rule's setting.
	labels = regexp.MustCompile(`^(eslint|eslint-enable|eslint-disable|eslint-disable-line|eslint-disable-next-line|exported|globals?)$`)
	// justified is where a comment's reason begins.
	justified = regexp.MustCompile(`[\s\v\p{Z}\x{feff}]-{2,}[\s\v\p{Z}\x{feff}]`)
	// lineEnd ends a line of a JavaScript file.
	lineEnd = regexp.MustCompile("\r\n|\n|\r|\u2028|\u2029")
)

// space is a blank of JavaScript's: U+0085 is none there.
func space(r rune) bool { return unicode.IsSpace(r) && r != 0x85 || r == '\ufeff' }

// enableLimit is the most eslint-enable comments one disable looks at for one that names all of its rules, so that a
// file of many of both is not walked again for each. One further off ends nothing, and the listed range is longer.
const enableLimit = 64

// labelLimit is more bytes than the longest label has, so that no more of a comment is read to tell its label.
const labelLimit = 32

// ahead is where something next stands in a file. It is looked for again only once a place has passed the last one
// found, so that a file is searched once however many comments it opens. The places asked about never go back.
type ahead struct {
	find     func(string) []int
	from, to int
	looked   bool
}

// after is the first from pos on, len(src) twice where there is none.
func (a *ahead) after(src string, pos int) (from, to int) {
	if !a.looked || a.from < pos {
		a.looked, a.from, a.to = true, len(src), len(src)
		if m := a.find(src[pos:]); m != nil {
			a.from, a.to = pos+m[0], pos+m[1]
		}
	}
	return a.from, a.to
}

// directives are the file's, in the order they stand.
func directives(src string) []directive {
	var out []directive
	ends := ahead{find: lineEnd.FindStringIndex}
	reasons := ahead{find: justified.FindStringIndex}
	closes := ahead{find: func(s string) []int {
		at := strings.Index(s, "*/")
		if at < 0 {
			return nil
		}
		return []int{at, at + 2}
	}}
	// trimmed is, for a place a comment ends at, where the file before it ends without its last blanks: many comments
	// can share one end, a line's and a block's in turn, and the blanks before it are passed once
	trimmed := map[int]int{}
	for from := 0; from+1 < len(src); from++ {
		if src[from] != '/' || src[from+1] != '/' && src[from+1] != '*' {
			continue
		}
		line := src[from+1] == '/'
		start := from + 2
		var end, to int
		if line {
			to, _ = ends.after(src, start)
			end = to
		} else {
			end, to = closes.after(src, start)
			// a block comment with no end is no comment: the file does not parse
			if end == len(src) {
				continue
			}
		}
		// the label first: the reason is looked for only where the label is one of these
		rest := strings.TrimLeftFunc(src[start:end], space)
		label := rest[:min(len(rest), labelLimit)]
		if at := strings.IndexFunc(label, space); at >= 0 {
			label = label[:at]
		}
		if !labels.MatchString(label) || line && label != "eslint-disable-line" && label != "eslint-disable-next-line" {
			continue
		}
		after := end - len(rest) + len(label)
		if at, stop := reasons.after(src, after); at < end && stop <= end {
			end = at
		}
		cut, ok := trimmed[end]
		if !ok {
			cut = len(strings.TrimRightFunc(src[:end], space))
			trimmed[end] = cut
		}
		value := strings.TrimLeftFunc(src[after:max(after, cut)], space)
		out = append(out, directive{from: from, to: to, label: label, value: value})
	}
	return out
}

// commentsOf are one file's. eslint-disable runs to the eslint-enable that ends it or to the file's last line, the
// two line forms cover their line, and a rule's setting, a global and an export hold in the whole file.
func commentsOf(name, src string) []wire.Comment {
	var starts []int
	for _, at := range lineEnd.FindAllStringIndex(src, -1) {
		starts = append(starts, at[1])
	}
	lineOf := func(at int) int { return sort.SearchInts(starts, at+1) + 1 }
	last := lineOf(max(len(src)-1, 0))
	all := directives(src)
	var unread [][]int
	if strings.HasSuffix(name, ".astro") {
		unread = astroUnread.FindAllStringIndex(src, -1)
	}
	ending := enablesOf(src, all, unread, lineOf)
	var out []wire.Comment
	for i, d := range all {
		line, end := lineOf(d.from), lineOf(d.to-1)
		// Where the next comment starts before this one ends, one of the two is no comment, and which is not told
		// here. This one's text stops at that start, so that all texts together are no longer than the file, and it
		// is listed as one of every rule.
		stop, shared := d.to, i+1 < len(all) && all[i+1].from < d.to
		if shared {
			stop = all[i+1].from
		}
		value := d.value
		// a value this long, or one that runs into the next comment, is not read, and the comment is listed as one of
		// every rule: many comments can share one end, and each would read the same tail again
		if (shared || len(d.value) > textLimit) && d.label != "eslint-enable" {
			d.value = ""
			if d.label == "eslint" {
				d.value = "*"
			}
		}
		var keys []string
		to := last
		switch d.label {
		case "eslint-disable":
			if keys = namedRules(d.value); len(keys) > keysLimit {
				keys = nil
			}
			to = ending.after(d.from, keys, last)
		case "eslint-disable-line":
			// ESLint obeys it on one line alone
			if end != line {
				continue
			}
			keys, to = namedRules(d.value), line
		case "eslint-disable-next-line":
			keys, to = namedRules(d.value), min(end+1, last)
		case "eslint":
			if d.value == "" {
				continue
			}
			keys = configured(d.value)
		case "global", "globals":
			if value == "" {
				continue
			}
			keys = []string{"no-undef"}
		case "exported":
			if value == "" {
				continue
			}
			keys = []string{"no-unused-vars"}
		default: // eslint-enable switches nothing off
			continue
		}
		// more keys than gragas takes: none is given, which means every rule
		if shared || len(keys) > keysLimit {
			keys = nil
		}
		for j, key := range keys {
			keys[j] = cutAt(key, keyLimit)
		}
		out = append(out, wire.Comment{Path: name, Line: line, EndLine: max(to, line), Keys: keys, Text: cutAt(src[d.from:stop], textLimit)})
	}
	return out
}

// astroUnread are the parts of an .astro file where ESLint obeys no comment: HTML comments and style blocks. A part
// found where there is none only lengthens a range.
var astroUnread = regexp.MustCompile(`(?s)<!--.*?(?:-->|\z)|<style[\s>].*?(?:</style>|\z)`)

// enable is one eslint-enable that counts: where it starts, its line and the rules it names.
type enable struct {
	at, line int
	names    map[string]bool
}

// enables are a file's, those that name no rule apart from those of each rule, each list in the order they stand.
type enables struct {
	bare []enable
	of   map[string][]enable
}

// enablesOf works out each eslint-enable once. One counts only where nothing but blanks and a { stands before it on
// its line, so that one written in a string cuts no range short.
func enablesOf(src string, all []directive, unread [][]int, lineOf func(int) int) enables {
	out := enables{of: map[string][]enable{}}
	for _, d := range all {
		if d.label != "eslint-enable" {
			continue
		}
		if i := sort.Search(len(unread), func(i int) bool { return unread[i][1] > d.from }); i < len(unread) && unread[i][0] <= d.from {
			continue
		}
		at := d.from
		for at > 0 && strings.IndexByte(" \t{", src[at-1]) >= 0 {
			at--
		}
		if at > 0 && src[at-1] != '\n' && src[at-1] != '\r' {
			continue
		}
		var named []string
		if len(d.value) <= textLimit {
			named = namedRules(d.value)
		} else {
			continue
		}
		one := enable{at: d.from, line: lineOf(d.from), names: map[string]bool{}}
		if len(named) == 0 {
			out.bare = append(out.bare, one)
			continue
		}
		for _, name := range named {
			if !one.names[name] {
				one.names[name] = true
				out.of[name] = append(out.of[name], one)
			}
		}
	}
	return out
}

// later is the place in list of the first that starts after from.
func later(list []enable, from int) int {
	return sort.Search(len(list), func(i int) bool { return list[i].at > from })
}

// after is the line of the eslint-enable that ends a disable of keys standing at from: the first later one that names
// no rule, or every rule of the disable. last where there is none.
func (e enables) after(from int, keys []string, last int) int {
	to := last
	if i := later(e.bare, from); i < len(e.bare) {
		to = e.bare[i].line
	}
	if len(keys) == 0 {
		return to
	}
	// only those of the rule that the fewest enables name can name them all
	fewest := e.of[keys[0]]
	for _, k := range keys[1:] {
		if list := e.of[k]; len(list) < len(fewest) {
			fewest = list
		}
	}
	behind := fewest[later(fewest, from):]
	for _, one := range behind[:min(len(behind), enableLimit)] {
		if one.line >= to {
			break
		}
		if !slices.ContainsFunc(keys, func(k string) bool { return !one.names[k] }) {
			return one.line
		}
	}
	return to
}

// namedRules are the rules a disable or enable comment names, none for every rule.
func namedRules(value string) []string {
	var keys []string
	for item := range strings.SplitSeq(value, ",") {
		name := strings.TrimFunc(item, func(r rune) bool { return space(r) || r == '"' || r == '\'' })
		if name != "" {
			keys = append(keys, name)
		}
	}
	return keys
}

// configured are the rules an eslint comment sets: each name before a colon that is inside no list and no object,
// with the braces around the whole value taken off, as ESLint takes them. None means every rule, and is the answer
// wherever the value is in doubt: no name, a quote or a bracket without its other, or a form this does not read (a
// quote inside a word, a regexp, a date, two backslashes).
func configured(value string) []string {
	if strings.HasPrefix(value, "{") && strings.HasSuffix(value, "}") {
		value = value[1 : len(value)-1]
	}
	if strings.Contains(value, `\\`) {
		return nil
	}
	var keys []string
	depth, quote, escaped := 0, rune(0), false
	last := ',' // the last rune that is no blank
	// the present name, value[from:to], kept as it goes by so that no colon looks back for it
	from, to, inName := 0, 0, false
	for at, r := range value {
		switch {
		case space(r) || r == '"' || r == '\'':
			inName = false
		case strings.ContainsRune(",:[]{}()", r):
			// a colon takes the name before it, below; the others end it
			if r != ':' {
				to, inName = 0, false
			}
		default:
			if !inName {
				from, inName = at, true
			}
			to = at + utf8.RuneLen(r)
		}
		switch {
		case escaped:
			escaped = false
		case quote != 0:
			escaped = r == '\\'
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			// ESLint begins a text only where a word could begin: elsewhere the quote is part of a word
			if !strings.ContainsRune(",:[]{}()", last) {
				return nil
			}
			quote = r
		case r == '#' || r == '/' && strings.ContainsRune(",:[]{}()\"'", last):
			return nil
		case r == '[' || r == '{' || r == '(':
			depth++
		case r == ']' || r == '}' || r == ')':
			if depth--; depth < 0 {
				return nil
			}
		case r == ':' && depth == 0 && to > 0:
			name := value[from:to]
			if strings.ContainsRune(name, '\\') {
				return nil
			}
			keys = append(keys, name)
		}
		if r == ':' {
			to, inName = 0, false
		}
		if !space(r) {
			last = r
		}
	}
	if depth != 0 || quote != 0 {
		return nil
	}
	return keys
}

// cutAt is s at no more than limit bytes, cut at a whole letter.
func cutAt(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit]
}
