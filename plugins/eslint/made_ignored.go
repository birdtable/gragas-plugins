package main

import (
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A made folder that the config ignores as a whole is not told at all, so its two prints change nothing: ESLint prints
// undefined for both. They are left out only where the text shows that and nothing else about the folder, and any doubt
// keeps them.

// unprobed are the folders whose prints can be left out.
var unprobed = []string{"dist/", "coverage/", ".cache/"}

var (
	// exportedAt is where the config's own list starts.
	exportedAt = regexp.MustCompile(`\bexport\s+default\b|\bmodule\s*\.\s*exports\s*=`)
	// listCall is a call that hands its objects to the list as they are.
	listCall = regexp.MustCompile(`(?:\bdefineConfig|\btseslint\s*\.\s*config)\s*$`)
	// ignoreSource is a helper that takes ignore patterns from a file, which can bring a part of a folder back.
	ignoreSource = regexp.MustCompile(`(?i)ignorefile|gitignore|ignorepattern`)
	objectKey    = regexp.MustCompile(`^\s*(?:ignores|name|"ignores"|"name"|'ignores'|'name')\s*:`)
)

// probedFolders is folders, without each made folder that the config ignores as a whole.
func probedFolders(config []wire.Config) []string {
	return slices.DeleteFunc(folders(config), func(dir string) bool {
		return slices.Contains(unprobed, dir) && ignoredAsAWhole(config, strings.TrimSuffix(dir, "/"))
	})
}

// ignoredAsAWhole says whether the one config's text ignores the folder of that name as a whole in a global ignore, and
// names it nowhere else.
func ignoredAsAWhole(config []wire.Config, name string) bool {
	if len(config) != 1 || config[0].Data == nil {
		return false
	}
	text := written(config[0])
	code := masked(text)
	if basePath.MatchString(text) || shorthand.MatchString(code) || ignoreSource.MatchString(code) ||
		len(unfollowedKeys(text)) > 0 || len(htmlComments(text)) > 0 {
		return false
	}
	// global are the spans of the lists of patterns of the global ignores
	var global [][2]int
	for _, at := range scopeAt.FindAllStringIndex(text, -1) {
		if strings.HasPrefix(text[at[0]:], "files") {
			continue
		}
		list := listed(text[at[1]:])
		// an ignore that is not written out as a list or a text may hold anything
		if list == "" || strings.Trim(overLexemes(list, unbuilt), "[], \t\r\n") != "" {
			return false
		}
		after := strings.TrimLeft(text[at[1]+len(list):], " \t\r\n")
		if after != "" && !strings.ContainsRune(",})]", rune(after[0])) {
			return false
		}
		if strings.HasPrefix(text[at[0]:], "globalIgnores") {
			if inList(code, at[0]) {
				global = append(global, [2]int{at[1], at[1] + len(list)})
			}
			continue
		}
		from, to, ok := enclosing(code, at[0])
		if ok && inList(code, from) && onlyIgnores(code, text, from, to) {
			global = append(global, [2]int{at[1], at[1] + len(list)})
		}
	}
	mention := regexp.MustCompile(`(?:^|[/!{,(|])` + regexp.QuoteMeta(name) + `(?:$|[/},)|])`)
	whole := regexp.MustCompile(`^(?:\./)?(?:\*\*/)?` + regexp.QuoteMeta(name) + `(?:/(?:\*\*)?)?$`)
	found := false
	for _, at := range quoted.FindAllStringSubmatchIndex(text, -1) {
		s := text[at[0]+1 : at[1]-1]
		if strings.HasPrefix(s, "!") {
			return false
		}
		if !mention.MatchString(s) {
			continue
		}
		in := slices.ContainsFunc(global, func(g [2]int) bool { return g[0] <= at[0] && at[1] <= g[1] })
		if !in || !whole.MatchString(s) {
			return false
		}
		found = true
	}
	return found
}

// inList says whether what stands at at is an item of the config's own list: after the export, inside nothing but
// brackets and the calls that hand their objects on.
func inList(code string, at int) bool {
	export := exportedAt.FindStringIndex(code)
	if export == nil || at < export[1] {
		return false
	}
	var open []int
	for i := export[1]; i < at; i++ {
		switch code[i] {
		case '{', '[', '(':
			open = append(open, i)
		case '}', ']', ')':
			if len(open) == 0 {
				return false
			}
			open = open[:len(open)-1]
		}
	}
	return !slices.ContainsFunc(open, func(i int) bool {
		return code[i] == '{' || code[i] == '(' && !listCall.MatchString(code[:i])
	})
}

// onlyIgnores says whether the object between from and to holds ignores and at most a name, each written as a key.
func onlyIgnores(code, text string, from, to int) bool {
	depth, start := 0, from+1
	for i := from + 1; i <= to; i++ {
		switch c := code[i]; {
		case i < to && strings.IndexByte("{[(", c) >= 0:
			depth++
		case i < to && strings.IndexByte("}])", c) >= 0:
			depth--
		case depth == 0 && (i == to || c == ','):
			if item := text[start:i]; strings.TrimSpace(item) != "" && !objectKey.MatchString(item) {
				return false
			}
			start = i + 1
		}
	}
	return true
}
