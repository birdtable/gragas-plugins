package main

import (
	"bytes"
	"unicode/utf8"
)

// plain is a tsconfig's text as strict JSON where comments and trailing commas are all that kept it from being so: a
// comment becomes a space and keeps the newlines it held, so each line keeps its number, and a comma with only those before a closing bracket,
// after a value, is dropped. Nothing else is read leniently; a comment that is never closed is left as it stands.
func plain(text []byte) []byte {
	text = bytes.TrimPrefix(text, []byte("\ufeff"))
	out := make([]byte, 0, len(text))
	comma := -1 // where in out the last comma stands, while only blanks and comments follow it
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c == '"':
			end := i + 1
			for ; end < len(text) && text[end] != '"'; end++ {
				if text[end] == '\\' {
					end++
				}
			}
			end = min(end+1, len(text))
			out = append(out, text[i:end]...)
			i, comma = end-1, -1
		case bytes.HasPrefix(text[i:], []byte("//")):
			// tsc ends a line at U+2028 and U+2029 too, which JSON does not take for a blank: each is written as a newline.
			n := bytes.IndexFunc(text[i:], func(r rune) bool { return r == '\r' || r == '\n' || r == '\u2028' || r == '\u2029' })
			if n < 0 {
				n = len(text) - i
			}
			out = append(out, ' ')
			i += n - 1
			if r, size := utf8.DecodeRune(text[i+1:]); r == '\u2028' || r == '\u2029' {
				out = append(out, '\n')
				i += size
			}
		case bytes.HasPrefix(text[i:], []byte("/*")):
			n := bytes.Index(text[i+2:], []byte("*/"))
			if n < 0 {
				return append(out, text[i:]...)
			}
			out = append(out, ' ')
			for range bytes.Count(text[i:i+n+4], []byte("\n")) {
				out = append(out, '\n')
			}
			i += n + 3
		case c == ',':
			comma = len(out)
			if !afterValue(out) {
				comma = -1
			}
			out = append(out, c)
		case c == '}' || c == ']':
			if comma >= 0 {
				out = append(out[:comma], out[comma+1:]...)
				comma = -1
			}
			out = append(out, c)
		default:
			if c != ' ' && c != '\t' && c != '\r' && c != '\n' {
				comma = -1
			}
			out = append(out, c)
		}
	}
	return out
}

// afterValue says whether the last thing written can end a value, so that a comma after it may be a trailing one.
func afterValue(out []byte) bool {
	t := bytes.TrimRight(out, " \t\r\n")
	return len(t) > 0 && !bytes.ContainsRune([]byte("{[,:"), rune(t[len(t)-1]))
}
