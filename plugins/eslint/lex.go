package main

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// lineEnds is every sign JavaScript ends a line at, and so a comment to the line's end and a regular expression.
// textEnds is those that end a text in quotes too: JavaScript lets a text hold the other two.
const (
	lineEnds = "\n\r\u2028\u2029"
	textEnds = "\n\r"
)

// isBlank says whether JavaScript reads r as blank or as a line's end.
func isBlank(r rune) bool { return r == '\ufeff' || r != 0x85 && unicode.IsSpace(r) }

// blank is the length of the blank or line end that opens code, or 0.
func blank(code string) int {
	if r, n := utf8.DecodeRuneInString(code); isBlank(r) {
		return n
	}
	return 0
}

// afterWord is a word that a regular expression can follow and a division cannot.
var afterWord = regexp.MustCompile(`(?:^|[^.\w$])(?:await|case|delete|do|else|in|instanceof|new|of|return|throw|typeof|void|yield)$`)

// lex.go tells a config's comments, texts and regular expressions from its code. A comment sign that stands in a text or
// in a regular expression starts no comment.

// lexeme is the length of the comment, text or regular expression that opens at i of code, or 0. last is the last byte of
// code before i that is neither blank nor in a comment, or 0 at the start: it says whether "/" can be a division.
func lexeme(code string, i int, last byte) int {
	switch rest := code[i:]; {
	// "#!" is a comment on the first line alone.
	case strings.HasPrefix(rest, "//"), strings.HasPrefix(rest, "#!") && (i == 0 || code[:i] == "\ufeff"):
		if end := strings.IndexAny(rest, lineEnds); end >= 0 {
			return end
		}
		return len(rest)
	case strings.HasPrefix(rest, "/*"):
		if end := strings.Index(rest[2:], "*/"); end >= 0 {
			return end + 4
		}
	case rest[0] == '"' || rest[0] == '\'':
		for j := 1; j < len(rest) && strings.IndexByte(textEnds, rest[j]) < 0; j++ {
			switch rest[j] {
			case '\\':
				// A "\" carries the text over a line's end, and "\r\n" is one end.
				if strings.HasPrefix(rest[j+1:], "\r\n") {
					j++
				}
				j++
			case rest[0]:
				return j + 1
			}
		}
	case rest[0] == '`':
		return templateLength(rest)
	case rest[0] == '/' && (last == 0 || strings.IndexByte("(,=:[!&|?{};>", last) >= 0 || followsWord(code[:i])):
		if end := strings.IndexAny(rest, lineEnds); end >= 0 {
			rest = rest[:end]
		}
		class := false
		for j := 1; j < len(rest); j++ {
			switch c := rest[j]; {
			case c == '\\':
				j++
			case c == '[':
				class = true
			case c == ']':
				class = false
			case c == '/' && !class:
				return j + 1
			}
		}
	}
	return 0
}

// followsWord says whether code ends in a word of afterWord, whatever blank stands after it.
func followsWord(code string) bool {
	code = strings.TrimRightFunc(code, isBlank)
	return afterWord.MatchString(code[max(0, len(code)-12):])
}

// templateLength is the length of the template text that opens code, with what its "${" hold, or 0 where it does not end.
func templateLength(code string) int {
	for i := 1; i < len(code); i++ {
		switch {
		case code[i] == '\\':
			i++
		case code[i] == '`':
			return i + 1
		case strings.HasPrefix(code[i:], "${"):
			depth, last := 0, byte('{')
			for i += 2; i < len(code) && (depth > 0 || code[i] != '}'); i++ {
				if n := lexeme(code, i, last); n > 0 {
					if !comment(code[i : i+n]) {
						last = code[i]
					}
					i += n - 1
					continue
				}
				if skip := blank(code[i:]); skip > 0 {
					i += skip - 1
					continue
				}
				switch c := code[i]; c {
				case '{':
					depth++
					last = c
				case '}':
					depth--
					last = c
				default:
					last = c
				}
			}
		}
	}
	return 0
}

// lexed is the bytes of text lexed so far in this process: what a call costs in gragas, which interprets the module,
// grows with it, and a test holds the plan of a large config to a few reads of its text.
var lexed int

// comment says whether a lexeme is a comment.
func comment(s string) bool {
	return strings.HasPrefix(s, "//") || strings.HasPrefix(s, "/*") || strings.HasPrefix(s, "#!")
}

// overLexemes is code with each comment, text and regular expression replaced by what with returns for it.
func overLexemes(code string, with func(string) string) string {
	return overParts(code, with, func(s string) string { return s })
}

// overParts is overLexemes, with what stands between two of them replaced by what between returns for it.
func overParts(code string, with, between func(string) string) string {
	lexed += len(code)
	var b strings.Builder
	var last byte
	from := 0
	for i := 0; i < len(code); i++ {
		n := lexeme(code, i, last)
		if n == 0 {
			if skip := blank(code[i:]); skip > 0 {
				i += skip - 1
			} else {
				last = code[i]
			}
			continue
		}
		s := code[i : i+n]
		b.WriteString(between(code[from:i]))
		b.WriteString(with(s))
		// after a text or a regular expression "/" divides, as its closing byte says
		if !comment(s) {
			last = s[n-1]
		}
		from = i + n
		i = from - 1
	}
	b.WriteString(between(code[from:]))
	return b.String()
}
