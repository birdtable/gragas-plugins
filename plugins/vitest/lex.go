package main

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The limits of a config the plugin reads: past one, the file is unread.
const (
	maxSize  = 256 << 10
	maxDepth = 64
)

type kind int

const (
	punct kind = iota
	word       // a name or a keyword
	str        // a string in quotes; text is what stands between them
	other      // a number, a template or a regular expression
)

type token struct {
	kind kind
	text string
	line int
}

func (t token) is(s string) bool { return (t.kind == punct || t.kind == word) && t.text == s }

// lexer splits JavaScript or TypeScript into tokens, leaving comments out. What it cannot tell for certain is an
// error, never a guess.
type lexer struct {
	src    string
	at     int
	line   int
	tokens []token
}

func lex(src string) ([]token, error) {
	if len(src) > maxSize {
		return nil, errors.New("the file is past the size the plugin reads")
	}
	l := &lexer{src: src, line: 1}
	if err := l.run(0); err != nil {
		return nil, fmt.Errorf("line %d: %w", l.line, err)
	}
	return l.tokens, nil
}

func isName(r rune) bool { return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// run reads to the end of the source, or, inside a template's ${, to the brace that closes it.
func (l *lexer) run(depth int) error {
	if depth > maxDepth {
		return errors.New("nested too deep")
	}
	open := 0
	for l.at < len(l.src) {
		rest := l.src[l.at:]
		r, size := utf8.DecodeRuneInString(rest)
		switch {
		case r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029':
			if r != '\r' || !strings.HasPrefix(rest, "\r\n") {
				l.line++
			}
			l.at += size
		case unicode.IsSpace(r) || r == '\ufeff':
			l.at += size
		case strings.HasPrefix(rest, "//"):
			if i := strings.IndexAny(rest, "\n\r\u2028\u2029"); i >= 0 {
				l.at += i
			} else {
				l.at = len(l.src)
			}
		case strings.HasPrefix(rest, "/*"):
			i := strings.Index(rest[2:], "*/")
			if i < 0 {
				return errors.New("a comment that does not end")
			}
			l.line += strings.Count(rest[:i+4], "\n")
			l.at += i + 4
		case r == '"' || r == '\'':
			if err := l.quoted(byte(r)); err != nil {
				return err
			}
		case r == '`':
			if err := l.template(depth); err != nil {
				return err
			}
		case r == '/':
			if err := l.regex(); err != nil {
				return err
			}
		case isName(r):
			n := strings.IndexFunc(rest, func(r rune) bool { return !isName(r) })
			if n < 0 {
				n = len(rest)
			}
			k := word
			if unicode.IsDigit(r) {
				k = other
			}
			l.add(k, rest[:n])
			l.at += n
		case r == '\\':
			return errors.New("an escape outside a string")
		case strings.HasPrefix(rest, "..."):
			l.add(punct, "...")
			l.at += 3
		default:
			if r == '{' {
				open++
			}
			if r == '}' {
				if open == 0 && depth > 0 {
					l.at++
					return nil
				}
				open--
			}
			l.add(punct, rest[:size])
			l.at += size
		}
	}
	if depth > 0 {
		return errors.New("a template that does not end")
	}
	return nil
}

func (l *lexer) add(k kind, text string) {
	l.tokens = append(l.tokens, token{kind: k, text: text, line: l.line})
}

// end is the index after the closing byte, escapes skipped; -1 where a line or the source ends first.
func (l *lexer) quoted(quote byte) error {
	for i := l.at + 1; i < len(l.src); i++ {
		switch l.src[i] {
		case '\\':
			i++
		case '\n', '\r':
			return errors.New("a string that does not end")
		case quote:
			l.add(str, l.src[l.at+1:i])
			l.at = i + 1
			return nil
		}
	}
	return errors.New("a string that does not end")
}

// template reads a template literal as one token, with what its ${ } hold.
func (l *lexer) template(depth int) error {
	line, n := l.line, len(l.tokens)
	for l.at++; l.at < len(l.src); l.at++ {
		switch c := l.src[l.at]; {
		case c == '\\':
			l.at++
		case c == '\n':
			l.line++
		case c == '`':
			l.at++
			l.tokens = append(l.tokens[:n], token{kind: other, text: "`", line: line})
			return nil
		case c == '$' && strings.HasPrefix(l.src[l.at:], "${"):
			l.at += 2
			if err := l.run(depth + 1); err != nil {
				return err
			}
			l.at--
		}
	}
	return errors.New("a template that does not end")
}

// regex reads a regular expression where a value starts. A slash anywhere else is a division or a regular
// expression, which only a parser tells apart, so it is not read.
func (l *lexer) regex() error {
	if len(l.tokens) > 0 {
		last := l.tokens[len(l.tokens)-1]
		if last.kind != punct || !strings.Contains(":[,(=!&|?", last.text) {
			return errors.New("a slash the plugin cannot tell apart")
		}
	}
	class := false
	for i := l.at + 1; i < len(l.src); i++ {
		switch c := l.src[i]; {
		case c == '\\':
			i++
		case c == '\n' || c == '\r':
			return errors.New("a regular expression that does not end")
		case c == '[':
			class = true
		case c == ']':
			class = false
		case c == '/' && !class:
			l.add(other, "/")
			l.at = i + 1
			return nil
		}
	}
	return errors.New("a regular expression that does not end")
}
