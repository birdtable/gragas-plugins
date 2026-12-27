package main

import (
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The preset writes patterns that no probe answers whole: JSX's parser option, and storybook's files, whose probes are
// read for storybook's rules alone. Such a pattern passes without a name only where the object under it switches off
// and weakens nothing that the read would not see.
const jsxPattern = "**/*.{jsx,tsx}"

var (
	rulesKey = regexp.MustCompile(`\brules\b`)
	// rulesAt is rules as it is written out: the key and the brace that opens them.
	rulesAt = regexp.MustCompile(`\brules["']?\s*:\s*\{`)
	// atError is a rule's value that switches off and weakens nothing.
	atError = regexp.MustCompile(`^(?:(?:"error"|'error'|2)|\[\s*(?:"error"|'error'|2)\s*(?:,\s*(?:\{\s*\}\s*)?)?\])(?:\s+(?:as|satisfies)\s.*)?$`)
)

// ofPreset says whether a pattern is one of those.
func ofPreset(pattern string, stories bool) bool {
	p := strings.TrimPrefix(strings.TrimPrefix(pattern, "./"), "/")
	if p == jsxPattern {
		return true
	}
	for strings.HasPrefix(p, "**/") {
		p = p[3:]
	}
	return stories && (storyPattern.MatchString(p) || mainPattern.MatchString(p))
}

// masked is the text with its comments blanked and the inside of its texts filled, byte for byte, so that brackets and
// commas are the code's own.
func masked(text string) string {
	return overLexemes(text, func(s string) string {
		if comment(s) {
			return strings.Repeat(" ", len(s))
		}
		return s[:1] + strings.Repeat("x", len(s)-2) + s[len(s)-1:]
	})
}

// enclosing is the span of the braces around at, and false where there is none.
func enclosing(code string, at int) (from, to int, ok bool) {
	depth := 0
	for from = at - 1; from >= 0; from-- {
		if code[from] == '}' {
			depth++
		} else if code[from] == '{' {
			if depth == 0 {
				break
			}
			depth--
		}
	}
	if from < 0 {
		return 0, 0, false
	}
	to = closing(code, from)
	return from, to, to > from
}

// closing is where the bracket that opens at from closes, or -1.
func closing(code string, from int) int {
	depth := 0
	for i := from; i < len(code); i++ {
		switch code[i] {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// harmless says whether the config object around at, where pattern stands among patterns, holds nothing that the read
// misses: no spread, and rules that are written out, each at error. Storybook's rules may stand at any severity where
// the object also names the story files that are probed, since the read takes them from those.
func harmless(text string, at int, pattern string, among []string, flat, stories bool) bool {
	code := masked(text)
	from, to, ok := enclosing(code, at)
	if !ok || strings.Contains(code[from:to], "...") || strings.Contains(text[from:to], "extends") {
		return false
	}
	object, plain := text[from:to], code[from:to]
	keys := rulesKey.FindAllStringIndex(object, -1)
	if len(keys) == 0 {
		return true
	}
	open := rulesAt.FindStringIndex(object)
	if len(keys) != 1 || open == nil {
		return false
	}
	end := closing(plain, open[1]-1)
	if end < 0 {
		return false
	}
	seen := stories && probedFor(pattern, among, flat)
	depth, start := 0, open[1]
	for i := open[1]; i <= end; i++ {
		switch plain[i] {
		case '{', '[', '(':
			depth++
			continue
		case ']', ')':
			depth--
			continue
		case '}':
			if i < end {
				depth--
				continue
			}
		case ',':
			if depth > 0 {
				continue
			}
		default:
			continue
		}
		member := strings.TrimSpace(overLexemes(object[start:i], func(s string) string {
			if comment(s) {
				return ""
			}
			return s
		}))
		start = i + 1
		if member == "" {
			continue
		}
		key, value, ok := strings.Cut(member, ":")
		if !ok {
			return false
		}
		key = strings.Trim(strings.TrimSpace(key), "\"'")
		if seen && strings.HasPrefix(key, storyPrefix) {
			continue
		}
		if !atError.MatchString(strings.TrimSpace(value)) {
			return false
		}
	}
	return true
}

// probedFor says whether the read takes storybook's rules from what a pattern names: the main file where the pattern
// takes main.js, and else the stories, where the pattern has no folder in front and stands in a flat list that holds the
// probed stories pattern.
func probedFor(pattern string, among []string, flat bool) bool {
	p := strings.TrimPrefix(strings.TrimPrefix(pattern, "./"), "/")
	for strings.HasPrefix(p, "**/") {
		p = p[3:]
	}
	if mainPattern.MatchString(p) {
		_, list, many := strings.Cut(strings.TrimSuffix(p, ")"), "@(")
		return !many || slices.Contains(strings.Split(list, "|"), "js")
	}
	return flat && !strings.Contains(p, "/") && slices.Contains(among, storyFiles[0])
}

// presetPasses is the preset's patterns that every place naming them leaves harmless.
func presetPasses(config []wire.Config, stories bool) map[string]bool {
	passes := map[string]bool{}
	for _, f := range config {
		if f.Data == nil {
			continue
		}
		text := written(f)
		for _, at := range scopeAt.FindAllStringIndex(text, -1) {
			var among []string
			list := listed(text[at[1]:])
			flat := strings.Count(masked(list), "[") <= 1
			for _, m := range quoted.FindAllStringSubmatch(list, -1) {
				among = append(among, m[1]+m[2]+m[3])
			}
			files := strings.HasPrefix(text[at[0]:], "files")
			for _, p := range among {
				if !ofPreset(p, stories) {
					continue
				}
				ok := files && harmless(text, at[0], p, among, flat, stories)
				if before, said := passes[p]; said {
					ok = ok && before
				}
				passes[p] = ok
			}
		}
	}
	return passes
}
