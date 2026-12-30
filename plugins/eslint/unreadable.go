package main

import (
	"regexp"
	"strings"
)

// unreadable.go is which of the objects the read cannot follow also hold rules that are not written out in them.

var (
	rulesWord   = regexp.MustCompile(`\brules\b`)
	rulesOpen   = regexp.MustCompile(`^["']?\s*:\s*\{`)
	extendsWord = regexp.MustCompile(`\bextends\b["']?\s*:?\s*`)
	computedKey = regexp.MustCompile(`[{,]\s*\[[^\[\]]*\]\s*:`)
)

// hidesRules says whether an object, or code its masked text, may set a rule that quietIn does not see. top is the
// code with what the objects inside it hold blanked.
func hidesRules(code, top string) bool {
	if strings.Contains(top, "...") {
		return true
	}
	for _, at := range rulesWord.FindAllStringIndex(code, -1) {
		rest := code[at[1]:]
		open := rulesOpen.FindStringIndex(rest)
		if open == nil {
			return true
		}
		end := closing(code, at[1]+open[1]-1)
		if end < 0 {
			return true
		}
		if block := code[at[1]+open[1]-1 : end+1]; strings.Contains(block, "...") || computedKey.MatchString(block) {
			return true
		}
	}
	for _, at := range extendsWord.FindAllStringIndex(code, -1) {
		if !writtenOut(code[at[1]:], code, at[1]) {
			return true
		}
	}
	return false
}

// writtenOut says whether the value at from is an object written in place, or a list of such.
func writtenOut(rest, code string, from int) bool {
	if strings.HasPrefix(rest, "{") {
		return true
	}
	if !strings.HasPrefix(rest, "[") {
		return false
	}
	end := closing(code, from)
	if end < 0 {
		return false
	}
	for i := from + 1; i < end; i++ {
		switch {
		case code[i] == '{':
			if i = closing(code, i); i < 0 {
				return false
			}
		case strings.IndexByte(", \t\r\n", code[i]) < 0:
			return false
		}
	}
	return true
}
