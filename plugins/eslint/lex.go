package main

import (
	"regexp"
	"strings"
)

// afterWord is a word that a regular expression can follow and a division cannot.
var afterWord = regexp.MustCompile(`(?:^|[^.\w$])(?:await|case|delete|do|else|in|instanceof|new|of|return|throw|typeof|void|yield)\s*$`)

// lex.go tells a config's comments, texts and regular expressions from its code. A comment sign that stands in a text or
// in a regular expression starts no comment.

// lexeme is the length of the comment, text or regular expression that opens at i of code, or 0. last is the last byte of
// code before i that is neither blank nor in a comment, or 0 at the start: it says whether "/" can be a division.
func lexeme(code string, i int, last byte) int {
	switch rest := code[i:]; {
	case strings.HasPrefix(rest, "//"):
		if end := strings.IndexByte(rest, '\n'); end >= 0 {
			return end
		}
		return len(rest)
	case strings.HasPrefix(rest, "/*"):
		if end := strings.Index(rest[2:], "*/"); end >= 0 {
			return end + 4
		}
	case rest[0] == '"' || rest[0] == '\'':
		for j := 1; j < len(rest) && rest[j] != '\n'; j++ {
			switch rest[j] {
			case '\\':
				j++
			case rest[0]:
				return j + 1
			}
		}
	case rest[0] == '`':
		return templateLength(rest)
	case rest[0] == '/' && (last == 0 || strings.IndexByte("(,=:[!&|?{};>", last) >= 0 || afterWord.MatchString(code[max(0, i-12):i])):
		class := false
		for j := 1; j < len(rest) && rest[j] != '\n'; j++ {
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
					if code[i] != '/' || n < 2 || (code[i+1] != '/' && code[i+1] != '*') {
						last = code[i]
					}
					i += n - 1
					continue
				}
				switch c := code[i]; c {
				case '{':
					depth++
					last = c
				case '}':
					depth--
					last = c
				case ' ', '\t', '\r', '\n':
				default:
					last = c
				}
			}
		}
	}
	return 0
}

// comment says whether a lexeme is a comment.
func comment(s string) bool { return strings.HasPrefix(s, "//") || strings.HasPrefix(s, "/*") }

// overLexemes is code with each comment, text and regular expression replaced by what with returns for it.
func overLexemes(code string, with func(string) string) string {
	var b strings.Builder
	var last byte
	from := 0
	for i := 0; i < len(code); i++ {
		n := lexeme(code, i, last)
		if n == 0 {
			if c := code[i]; c != ' ' && c != '\t' && c != '\r' && c != '\n' {
				last = c
			}
			continue
		}
		s := code[i : i+n]
		b.WriteString(code[from:i])
		b.WriteString(with(s))
		// after a text or a regular expression "/" divides, as its closing byte says
		if !comment(s) {
			last = s[n-1]
		}
		from = i + n
		i = from - 1
	}
	b.WriteString(code[from:])
	return b.String()
}
