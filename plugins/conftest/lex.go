package main

import (
	"regexp"
	"slices"
	"strings"
)

// The plugin reads a policy without Rego's parser. blank is what lets it match lines: what a comment or a string
// holds is not code, so it is blanked, and every line end is kept, so a line has the number it has in the file.

var exceptionRe = regexp.MustCompile(`\bexception\b`)

// blank is text with each comment, and the inside of each "..." and `...` string, turned to spaces. why is "" when the
// text was read to its end, and else says what stopped it, at line.
func blank(text string) (out string, line int, why string) {
	b := []byte(text)
	line = 1
	for i := 0; i < len(b); i++ {
		switch b[i] {
		case '\n':
			line++
		case '#':
			for ; i < len(b) && b[i] != '\n'; i++ {
				b[i] = ' '
			}
			i--
		case '$':
			// A template string holds expressions, and those may hold strings of their own.
			if i+1 < len(b) && (b[i+1] == '"' || b[i+1] == '`') {
				return "", line, "a template string is not read"
			}
		case '"', '`':
			end, lines := closing(b, i)
			if end < 0 {
				return "", line, "a string does not end"
			}
			i, line = end, line+lines
		}
	}
	return string(b), 0, ""
}

// closing blanks the string that opens at b[from] and returns where its closing sign stands and how many line ends it
// holds, or -1 when it does not end. A "..." string has escapes and ends on its line; a `...` string has neither.
func closing(b []byte, from int) (end, lines int) {
	quote := b[from]
	for i := from + 1; i < len(b); i++ {
		switch c := b[i]; {
		case c == quote:
			return i, lines
		case c == '\n':
			if quote == '"' {
				return -1, 0
			}
			lines++
		case c == '\\' && quote == '"' && i+1 < len(b) && b[i+1] != '\n':
			b[i], b[i+1] = ' ', ' '
			i++
		case c != '\r':
			b[i] = ' '
		}
	}
	return -1, 0
}

// wordLine is the first line of blanked text that holds the word exception, or 0.
func wordLine(blanked string) int {
	for i, l := range strings.Split(blanked, "\n") {
		if exceptionRe.MatchString(l) {
			return i + 1
		}
	}
	return 0
}

// judged is the namespaces whose rules are read, every one when all is set.
type judged struct {
	all        bool
	namespaces []string
}

func (j judged) has(pkg string) bool { return j.all || slices.Contains(j.namespaces, pkg) }

// canExcept is whether a file of pkg can define an exception rule of a judged namespace: it is of one, or of a package
// above one, from which a rule's head can reach into it.
func (j judged) canExcept(pkg string) bool {
	return j.has(pkg) || slices.ContainsFunc(j.namespaces, func(n string) bool { return strings.HasPrefix(n, pkg+".") })
}

// isException is whether pkg is the exception package of a judged namespace, or below it.
func (j judged) isException(pkg string) bool {
	if j.all {
		return slices.Contains(strings.Split(pkg, ".")[1:], "exception")
	}
	return slices.ContainsFunc(j.namespaces, func(n string) bool {
		return pkg == n+".exception" || strings.HasPrefix(pkg, n+".exception.")
	})
}
